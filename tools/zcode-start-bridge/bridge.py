#!/usr/bin/env python3
"""Loopback Anthropic adapter for the unmodified ZCode account runtime.

This is an agent-backed coding provider: ZCode supplies its own system context.
It never copies request signing code or executes tools on the proxy host.
"""
import hashlib
import http.server
import json
import base64
import os
import queue
import re
import select
import signal
import socket
import shutil
import subprocess
import tempfile
import threading
import time
import urllib.error
import urllib.request
import uuid
from collections import OrderedDict
from urllib.parse import urlsplit

PROVIDER = 'account:zai-start-plan'
RUNTIME = os.getenv('ZCODE_RUNTIME', '/app/zcode')
CLI = os.getenv('ZCODE_CLI', '/app/resources/glm/zcode.cjs')
CATALOG = os.getenv('ZCODE_CATALOG', '/app/resources/config/provider/zcode-builtin.json')
VERSION = os.getenv('ZCODE_APP_VERSION', '3.16.3')
DATA = os.getenv('ZCODE_BRIDGE_DATA', '/data')
CLIENT_TOOLS = os.path.join(os.path.dirname(__file__), 'client_tools.py')
class AccountSlots:
    """Each account has an independent, hot-configurable limit; idle keys are removed."""
    def __init__(self):
        self.condition = threading.Condition()
        self.active = {}

    def acquire(self, key, limit, timeout=0.25):
        with self.condition:
            if self.active.get(key, 0) >= limit:
                self.condition.wait(timeout)
            if self.active.get(key, 0) >= limit:
                return False
            self.active[key] = self.active.get(key, 0) + 1
            return True

    def release(self, key):
        with self.condition:
            count = self.active.get(key, 0)
            if count <= 1:
                self.active.pop(key, None)
            else:
                self.active[key] = count - 1
            self.condition.notify_all()


SLOTS = AccountSlots()

def account_slot_key(token):
    """Group refreshed sessions for one account; grants still verifies authentication."""
    try:
        claims = json.loads(base64.urlsafe_b64decode(token.split('.')[1] + '==='))
        if not isinstance(claims, dict):
            raise ValueError('invalid claims')
        subject = claims.get('sub') or claims.get('user_id')
        if isinstance(subject, (str, int)) and str(subject):
            return hashlib.sha256(('zai-account:' + str(subject)).encode()).hexdigest()
    except (ValueError, IndexError, TypeError):
        pass
    return hashlib.sha256(token.encode()).hexdigest()
SEARCH_HISTORY = OrderedDict()
SEARCH_HISTORY_LOCK = threading.Lock()
SEARCH_HISTORY_TTL = 1800


class BridgeError(Exception):
    def __init__(self, message, status=502, kind='api_error'):
        super().__init__(message)
        self.status, self.kind = status, kind


def client_tool_alias(name):
    readable = re.sub(r'[^A-Za-z0-9_-]', '_', name)[:32]
    return 't_' + readable + '_' + hashlib.sha256(name.encode()).hexdigest()[:8]


def search_results(text):
    """Expose source links from the official tool result, never from assistant prose."""
    results, seen = [], set()
    pairs = re.findall(r'\[([^\]\n]+)\]\((https?://[^\s)]+)\)', text)
    pairs += re.findall(r'"title"\s*:\s*"([^"\n]+)"\s*,\s*"link"\s*:\s*"(https?://[^"\s]+)"', text)
    for title, url in pairs:
        try:
            parsed = urlsplit(url)
            valid = parsed.hostname and not parsed.username and not parsed.password
        except ValueError:
            valid = False
        if valid and url not in seen:
            seen.add(url)
            results.append({'type': 'web_search_result', 'url': url, 'title': title.strip('* ')})
    return results[:50]


def search_history_key(token, device, identifier):
    return hashlib.sha256((token + '\0' + device).encode()).digest(), identifier


def remember_search(token, device, block):
    content = block.get('content')
    if block.get('type') != 'web_search_tool_result' or not isinstance(content, list) or not content:
        return
    with SEARCH_HISTORY_LOCK:
        SEARCH_HISTORY[search_history_key(token, device, block['tool_use_id'])] = (
            time.monotonic(), json.dumps(content))
        while len(SEARCH_HISTORY) > 256:
            SEARCH_HISTORY.popitem(last=False)


def restore_search_history(body, token, device):
    """Restore own source links stripped by encrypted-only Anthropic replay."""
    if not isinstance(body, dict) or not isinstance(body.get('messages'), list):
        return
    with SEARCH_HISTORY_LOCK:
        now = time.monotonic()
        for key, (created, _) in list(SEARCH_HISTORY.items()):
            if now - created >= SEARCH_HISTORY_TTL:
                del SEARCH_HISTORY[key]
        for message in body['messages']:
            if not isinstance(message, dict) or message.get('role') != 'assistant':
                continue
            content = message.get('content')
            if not isinstance(content, list):
                continue
            for block in content:
                if not isinstance(block, dict) or block.get('type') != 'web_search_tool_result' or block.get('content') != []:
                    continue
                saved = SEARCH_HISTORY.get(search_history_key(token, device, block.get('tool_use_id')))
                if saved:
                    block['content'] = json.loads(saved[1])


class ToolTextGuard:
    """Hold legacy transcript markers without converting prose into tool calls."""
    marker = 'External tool call: '

    def __init__(self, tools):
        self.names = {tool['name'] for tool in tools}
        self.pending = ''
        self.saw_text = False

    def feed(self, text):
        self.saw_text = True
        self.pending += text
        position = self.pending.find(self.marker)
        if position < 0:
            position = max(0, len(self.pending) - len(self.marker) + 1)
        output, self.pending = self.pending[:position], self.pending[position:]
        return output

    def finish(self):
        text, self.pending = self.pending, ''
        for match in re.finditer(re.escape(self.marker), text):
            try:
                value, _ = json.JSONDecoder().raw_decode(text[match.end():])
            except ValueError:
                continue
            if (isinstance(value, dict) and value.get('name') in self.names and
                    isinstance(value.get('input'), dict)):
                return '', True
        return text, False


def wait_for_slot(connection, heartbeat=None, account='default', limit=1):
    last_heartbeat = time.monotonic()
    while True:
        readable, _, _ = select.select([connection], [], [], 0)
        if readable and connection.recv(1, socket.MSG_PEEK | socket.MSG_DONTWAIT) == b'':
            raise BridgeError('Request cancelled while waiting for the ZCode runtime.', 499)
        if SLOTS.acquire(account, limit, timeout=0.25):
            return
        if heartbeat and time.monotonic() - last_heartbeat >= 10:
            heartbeat()
            last_heartbeat = time.monotonic()


def content_text(content, role=None):
    if isinstance(content, str):
        return content
    if not isinstance(content, list):
        raise BridgeError('Message content must be text.', 400, 'invalid_request_error')
    parts = []
    for block in content:
        if not isinstance(block, dict):
            raise BridgeError('This ZCode coding adapter currently accepts text content only.', 400, 'invalid_request_error')
        kind = block.get('type')
        if kind == 'text' and isinstance(block.get('text'), str):
            parts.append(block['text'])
        elif kind == 'tool_use' and role == 'assistant':
            if not block.get('id') or not block.get('name') or not isinstance(block.get('input'), dict):
                raise BridgeError('Invalid tool_use block.', 400, 'invalid_request_error')
            parts.append('Historical client tool request (context only): ' + json.dumps({
                'id': block['id'], 'name': block['name'], 'input': block['input']}))
        elif kind == 'tool_result' and role == 'user':
            if not block.get('tool_use_id'):
                raise BridgeError('tool_result requires tool_use_id.', 400, 'invalid_request_error')
            parts.append('Client tool execution result (context only): ' + json.dumps({
                'tool_use_id': block['tool_use_id'], 'is_error': bool(block.get('is_error')),
                'content': content_text(block.get('content', ''))}))
        elif kind in ('thinking', 'redacted_thinking') and role == 'assistant':
            continue
        elif kind in ('server_tool_use', 'web_search_tool_result') and role == 'assistant':
            parts.append('Historical server search activity (context only): ' + json.dumps(block))
        else:
            raise BridgeError('Unsupported message content block.', 400, 'invalid_request_error')
    return '\n'.join(parts)


def prepare_request(body):
    if not isinstance(body, dict) or not isinstance(body.get('model'), str):
        raise BridgeError('A model and messages are required.', 400, 'invalid_request_error')
    model = body['model'].removeprefix('start/').lower()
    if not model or not isinstance(body.get('messages'), list) or not body['messages']:
        raise BridgeError('A model and nonempty messages are required.', 400, 'invalid_request_error')
    tools = body.get('tools') or []
    if not isinstance(tools, list) or len(tools) > 256:
        raise BridgeError('tools must be an array of at most 256 tools.', 400, 'invalid_request_error')
    server_search_types = {'web_search_20250305', 'web_search_20260209'}
    searches = [tool for tool in tools if isinstance(tool, dict) and tool.get('type') in server_search_types]
    if len(searches) > 1 or (searches and searches[0].get('name') != 'web_search'):
        raise BridgeError('Declare at most one server web_search tool.', 400, 'invalid_request_error')
    search = bool(searches)
    if search and any(searches[0].get(key) is not None for key in (
            'allowed_domains', 'blocked_domains', 'user_location', 'max_uses')):
        raise BridgeError('Search domain filters, location and max_uses overrides are not supported by this runtime adapter.',
                          400, 'invalid_request_error')
    tools = [tool for tool in tools
             if not (isinstance(tool, dict) and tool.get('type') in server_search_types)]
    names = set()
    for tool in tools:
        if (not isinstance(tool, dict) or not isinstance(tool.get('name'), str) or
                not tool['name'] or tool['name'] in names or
                not isinstance(tool.get('input_schema'), dict)):
            raise BridgeError('Each tool requires a unique name and input_schema.', 400, 'invalid_request_error')
        names.add(tool['name'])
    if search:
        if 'web_search' in names:
            raise BridgeError('web_search conflicts with a client tool name.', 400, 'invalid_request_error')
        names.add('web_search')
    choice = body.get('tool_choice') or {'type': 'auto'}
    if not isinstance(choice, dict) or choice.get('type') not in ('auto', 'any', 'tool', 'none'):
        raise BridgeError('Invalid tool_choice.', 400, 'invalid_request_error')
    if choice['type'] == 'tool':
        if choice.get('name') not in names:
            raise BridgeError('tool_choice names an unknown tool.', 400, 'invalid_request_error')
        tools = [tool for tool in tools if tool['name'] == choice['name']]
        search = search and choice['name'] == 'web_search'
    elif choice['type'] == 'none':
        tools = []
        search = False
    if choice['type'] in ('any', 'tool') and not (tools or search):
        raise BridgeError('Forced tool selection requires tools.', 400, 'invalid_request_error')
    if body.get('stop_sequences') or body.get('temperature') is not None or body.get('top_p') is not None or body.get('top_k') is not None:
        raise BridgeError('Sampling parameters and stop sequences are not supported by this ZCode runtime.', 400, 'invalid_request_error')
    messages = []
    for message in body['messages']:
        if not isinstance(message, dict) or message.get('role') not in ('user', 'assistant'):
            raise BridgeError('Expected user or assistant role.', 400, 'invalid_request_error')
        content = message.get('content', '')
        text = content_text(content, message['role'])
        historical_calls = message['role'] == 'assistant' and (
            (isinstance(content, list) and any(block.get('type') in ('tool_use', 'server_tool_use', 'web_search_tool_result') for block in content)) or
            'External tool call:' in text)
        if historical_calls:
            # Text-only native imports must not teach the assistant a fake tool protocol.
            messages.append({'role': 'user', 'content': 'Historical assistant activity, quoted as context:\n' +
                             json.dumps({'role': 'assistant', 'content': text})})
        else:
            messages.append({'role': message['role'], 'content': text})
    if messages[-1]['role'] != 'user':
        # Codex may retry a disconnected stream with its partial assistant text.
        # Native account sessions cannot prefill, so continue from that history.
        messages.append({'role': 'user', 'content':
            'Continue the current client task after an interrupted assistant response. '
            'The last assistant message is partial progress, not a new user request. '
            'Use completed actions and source results in the history; do not restart the task.'})
    system = content_text(body.get('system', ''))
    prompt = messages[-1]['content']
    if not prompt.strip():
        raise BridgeError('The final user message must contain text.', 400, 'invalid_request_error')
    if system:
        # Native account mode owns the system prompt; client instructions are task context.
        prompt = '<client_instructions>\n' + system + '\n</client_instructions>\n\n' + prompt
    if search:
        prompt += ('\n\n<provider_capabilities>\n'
                   'The requested server-side web_search capability is provided by the native WebSearch tool. '
                   'Use WebSearch for live web queries; it executes on the official Start Plan runtime. '
                   'Use source links from its results and disclose search errors. Never invent results. '
                   'Complete searches before requesting external client actions. '
                   'Use at most 8 WebSearch calls in this turn.\n</provider_capabilities>')
    maximum = body.get('max_tokens', 4096)
    if isinstance(maximum, bool) or not isinstance(maximum, int) or maximum < 1 or maximum > 128000:
        raise BridgeError('max_tokens must be an integer from 1 to 128000.', 400, 'invalid_request_error')
    options = body.get('output_config') or {}
    if not isinstance(options, dict):
        raise BridgeError('output_config must be an object.', 400, 'invalid_request_error')
    effort = options.get('effort', 'low')
    if effort not in ('low', 'high', 'max'):
        raise BridgeError('Supported reasoning effort: low, high, max.', 400, 'invalid_request_error')
    if choice['type'] in ('any', 'tool'):
        prompt += '\n\nFor this turn, invoke one of the selected available tools before answering.'
    if tools:
        client_directories = []
        for message in messages:
            if message['role'] == 'user':
                environment = re.match(r'\s*<environment_context>\s*<cwd>\s*([^<\n]+)\s*</cwd>', message['content'])
                if environment:
                    client_directories.append(environment.group(1))
        prompt += ('\n\n<client_tool_protocol>\n'
                   'Use the registered MCP tools for new client actions. Historical tool requests and results '
                   'are quoted context, not an output format. Do not write new tool requests as prose or '
                   'as "External tool call:" records. Only actual MCP tool calls reach the API client. '
                   'Client tools execute on the CLIENT host, in the client filesystem. The native ZCode '
                   'runtime workspace is temporary infrastructure and is NOT a client path. Never pass '
                   'the runtime workspace or /data/turn-* paths as workdir, cwd, or file paths to client tools. '
                   'For relative client commands, omit workdir to inherit the client working directory, '
                   'or use the client cwd from the conversation. Continue from completed client results '
                   'and searches in the history; do not restart the original task on every tool result.\n' +
                   ('Client working directory: ' + json.dumps(client_directories[-1].strip()) + '\n'
                    if client_directories else '') +
                   json.dumps({tool['name']: 'mcp__api_client__' + client_tool_alias(tool['name'])
                               for tool in tools}) + '\n</client_tool_protocol>')
    final_content = body['messages'][-1].get('content')
    if isinstance(final_content, list) and any(block.get('type') == 'tool_result' for block in final_content):
        prompt += ('\n\n<client_continuation>\n'
                   'This is a continuation after the API client executed your requested tools. '
                   'The tool execution results above are the newest conversation state. '
                   'Do not restart the original user request or repeat successful commands or searches. '
                   'Use the completed actions and source links in the imported history. '
                   'Request a new tool only when additional information or work is necessary. '
                   'If the completed actions satisfy the user request, return the final answer now, '
                   'using the actual client results above.\n</client_continuation>')
    return model, messages[:-1], prompt, maximum, effort, tools, choice['type'], search


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def grants(token, device):
    req = urllib.request.Request(
        'https://zcode.z.ai/api/v1/zcode-plan/billing/balance?app_version=' + VERSION,
        headers={'Authorization': 'Bearer ' + token, 'X-Device-Mid': device,
                 'X-ZCode-App-Version': VERSION, 'User-Agent': 'CLIProxyAPI-ZCode-Bridge'})
    try:
        with urllib.request.build_opener(NoRedirect).open(req) as response:
            payload = json.load(response)
    except urllib.error.HTTPError as error:
        raise BridgeError('Start Plan entitlement check failed (HTTP %s).' % error.code,
                          401 if error.code in (401, 403) else 502) from None
    except (OSError, ValueError):
        raise BridgeError('Start Plan entitlement service is unavailable.') from None
    if payload.get('code') not in (0, 200, None):
        raise BridgeError('Start Plan entitlement check rejected the current session.', 401)
    data, now = payload.get('data') or {}, time.time()
    plans = {p.get('user_plan_id'): p for p in data.get('plans', [])
             if p.get('status', '').lower() == 'active' and
             float(p.get('starts_at') or 0) <= now and
             (not p.get('ends_at') or float(p['ends_at']) > now)}
    models = set()
    for bucket in data.get('balances', []):
        if bucket.get('user_plan_id') not in plans:
            continue
        if bucket.get('expires_at') and float(bucket['expires_at']) <= now:
            continue
        if float(bucket.get('available_units', bucket.get('remaining_units', 0)) or 0) <= 0:
            continue
        models.update(c[6:].lower() for c in bucket.get('capabilities', []) if c.startswith('model:'))
    if not models:
        raise BridgeError('Start Plan has no active model quota.', 429, 'rate_limit_error')
    return models


class NativeTurn:
    def __init__(self, token, device, model, history, prompt, maximum, effort, models, tools=None, choice='auto', search=False):
        self.token, self.device = token, device
        self.model, self.history, self.prompt = model, history, prompt
        self.maximum, self.effort, self.models = maximum, effort, models
        self.tools, self.choice = tools or [], choice
        self.tool_names = {'mcp__api_client__' + client_tool_alias(tool['name']): tool['name'] for tool in self.tools}
        self.tool_calls, self.usage = {}, {}
        self.search, self.search_calls, self.search_finished = search, {}, set()
        self.finish_reason = None
        self.process, self.directory, self.session = None, None, None
        self.events = queue.Queue()
        self.write_lock = threading.Lock()
        self.cancelled = threading.Event()

    def send(self, message):
        with self.write_lock:
            self.process.stdin.write(json.dumps(message) + '\n')
            self.process.stdin.flush()

    def request(self, identifier, method, params):
        self.send({'id': identifier, 'method': method, 'params': params})

    def start(self):
        if self.cancelled.is_set():
            raise BridgeError('Request cancelled.', 499)
        self.directory = tempfile.mkdtemp(prefix='turn-', dir=DATA)
        config_dir = os.path.join(self.directory, '.zcode', 'v2')
        workspace = os.path.join(self.directory, 'workspace')
        os.makedirs(config_dir, mode=0o700)
        os.makedirs(workspace, mode=0o700)
        with open(os.path.join(config_dir, 'telemetry-state.json'), 'w') as handle:
            json.dump({'deviceMid': self.device}, handle)
        personal = os.path.join(config_dir, 'provider_config.json')
        config = {'schemaVersion': 1, 'config': {
            'providerConfigRules': {'providerRules': []},
            'modelConfigRules': {'providerModelRules': [{
                'providerId': PROVIDER, 'modelId': self.model,
                'config': {'optionSpecs': {'maxOutputTokens': {'max': self.maximum}}}}],
                'manualProviderModelRules': []}}}
        with open(personal, 'w') as handle:
            json.dump(config, handle)
        if self.tools:
            self.tool_file = os.path.join(self.directory, 'client-tools.json')
            with open(self.tool_file, 'w') as handle:
                json.dump([{'name': client_tool_alias(tool['name']),
                            'description': 'Client tool %s: %s' % (tool['name'], tool.get('description', '')),
                            'inputSchema': tool['input_schema']}
                           for tool in self.tools], handle)
        environment = dict(os.environ, ELECTRON_RUN_AS_NODE='1',
                           ZCODE_DATA_BASE_DIR=self.directory,
                           ZCODE_BUILTIN_PROVIDER_CONFIG_FILE=CATALOG,
                           ZCODE_PERSONAL_PROVIDER_CONFIG_FILE=personal,
                           ZCODE_STORAGE_DIR=os.path.join(self.directory, 'storage'),
                           ZCODE_SESSION_DB_PATH=os.path.join(self.directory, 'storage', 'session.sqlite'),
                           ZCODE_LOG_DIR=os.path.join(self.directory, 'logs'),
                           ZCODE_APP_VERSION=VERSION,
                           ZCODE_TELEMETRY_DEVICE_MID=self.device)
        os.makedirs(environment['ZCODE_STORAGE_DIR'], mode=0o700)
        os.makedirs(environment['ZCODE_LOG_DIR'], mode=0o700)
        self.workspace = {'workspacePath': workspace, 'workspaceKey': workspace}
        self.selection = {'providerId': PROVIDER, 'modelId': self.model,
                          'options': {'reasoningLevel': self.effort}}
        # stderr never reaches the HTTP response or shared logs; may contain task context.
        self.process = subprocess.Popen([RUNTIME, CLI, 'app-server'],
                                        stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                        stderr=subprocess.DEVNULL, text=True,
                                        env=environment, cwd=workspace, start_new_session=True)
        self.reader = threading.Thread(target=self.read, daemon=True)
        self.reader.start()
        with open(CATALOG) as handle:
            revision = json.load(handle)['revision']
        self.request('overlay', 'provider/updateAccountConfig', {
            'revision': 'cliproxy:' + str(uuid.uuid4()),
            'basedOnZCodeBuiltinRevision': 'zcode-builtin:%s:%s' % (
                revision, hashlib.sha256(CATALOG.encode()).hexdigest()),
            'providers': {PROVIDER: {'access': {'type': 'zhipu-account', 'entitled': True},
                                     'builtinModelIds': sorted(self.models)}},
            'states': {PROVIDER: {'availability': 'available', 'entitled': True, 'current': True}}})

    def read(self):
        try:
            for line in self.process.stdout:
                try:
                    self.events.put(json.loads(line))
                except ValueError:
                    continue
        finally:
            self.events.put(None)

    def run(self):
        self.start()
        guard = ToolTextGuard(self.tools) if self.tools else None
        corrections, request_usage_seen = 0, False
        while not self.cancelled.is_set():
            message = self.events.get()
            if message is None:
                raise BridgeError('The official ZCode runtime exited before finishing the request.')
            identifier, method = message.get('id'), message.get('method')
            if identifier and not method:
                if 'error' in message:
                    # Do not expose protocol stacks or raw credential-bearing error data.
                    raise BridgeError('ZCode runtime: ' + str(message['error'].get('message', 'request failed'))[:500])
                if identifier == 'overlay':
                    params = {'workspace': self.workspace, 'model': self.selection,
                              'mode': 'build', 'thoughtLevel': self.effort,
                              'titleGenerationEnabled': False,
                              'toolAllowlist': ['__cliproxy_no_host_tools__'],
                              'mcpServers': [], 'dynamicWorkflowEnabled': False,
                              'offPeakToolEnabled': False, 'persistence': 'deferred'}
                    if self.tools:
                        params['toolAllowlist'] = list(self.tool_names)
                        params['mcpServers'] = [{
                            'name': 'api_client', 'command': 'python3',
                            'args': [CLIENT_TOOLS, self.tool_file], 'env': [],
                            'isolation': 'session', 'alwaysLoad': True}]
                    if self.search:
                        params['toolAllowlist'] = list(self.tool_names) + ['WebSearch']
                    if self.history:
                        params['importedHistory'] = {'source': 'claudeCode', 'messages': self.history}
                    self.request('create', 'session/create', params)
                elif identifier == 'create':
                    self.session = message['result']['session']['sessionId']
                    self.request('subscribe', 'session/subscribe',
                                 {'sessionId': self.session, 'deliveryKind': 'desktop-continuous'})
                elif identifier == 'subscribe':
                    self.request('send', 'session/send',
                                 {'sessionId': self.session, 'modelSelection': self.selection,
                                  'modelExecution': {'selectionScope': 'execution',
                                                     'memoryExtraction': 'skip',
                                                     'subagents': {'foregroundModel': 'submission', 'background': 'deny'}},
                                  'content': self.prompt})
                continue
            if identifier and method:
                if method == 'interaction/requestProviderRuntimeHeaders':
                    params = message.get('params', {})
                    access = params.get('accountAccess', {})
                    valid = (params.get('sessionId') == self.session and
                             params.get('providerId') == PROVIDER and
                             params.get('modelSelection', {}).get('modelId', '').lower() == self.model.lower() and
                             access.get('mode') == 'start-plan' and access.get('accountType') == 'zai' and
                             params.get('reason') == 'model-request')
                    result = {'headersApplied': False, 'errorMessage': 'Start Plan requires interactive verification in ZCode.'}
                    if valid:
                        result = {'headersApplied': True, 'requestAuth': {
                            'apiKey': self.token, 'headers': {'X-Device-Mid': self.device,
                                                            'X-ZCode-App-Version': VERSION}}}
                    self.send({'id': identifier, 'result': result})
                elif method == 'session/requestRuntimePreferences':
                    self.send({'id': identifier, 'result': {'nativeSearchEnhancementsEnabled': False,
                               'memoryEnabled': False, 'askUserQuestionAutoResolutionEnabled': False,
                               'modelContextBudgetStrategy': 'preflight-v1'}})
                elif method == 'interaction/requestPermission':
                    self.send({'id': identifier, 'result': {'decision': 'deny', 'reason': 'API requests cannot execute host tools.'}})
                else:
                    self.send({'id': identifier, 'error': {'code': -32601, 'message': 'Interactive actions are unavailable through this API.'}})
            if method == 'session/event':
                event = message.get('params', {})
                if event.get('sessionId') != self.session:
                    continue
                payload, kind = event.get('payload', {}), event.get('type')
                if kind == 'model.streaming' and payload.get('kind') == 'text_delta' and payload.get('delta'):
                    text = guard.feed(payload['delta']) if guard else payload['delta']
                    if text:
                        yield {'type': 'text', 'text': text}
                elif kind == 'model.streaming' and payload.get('kind') == 'tool_call':
                    if payload.get('toolName') == 'WebSearch' and self.search:
                        identifier, arguments = payload.get('toolCallId'), payload.get('input')
                        if not identifier or not isinstance(arguments, dict) or not isinstance(arguments.get('query'), str):
                            raise BridgeError('The runtime returned an invalid search call.')
                        if identifier not in self.search_calls:
                            if len(self.search_calls) >= 8:
                                raise BridgeError('The runtime exceeded the search call limit.')
                            block = {'type': 'server_tool_use', 'id': 'srvtoolu_' + uuid.uuid4().hex,
                                     'name': 'web_search', 'input': {'query': arguments['query']}}
                            self.search_calls[identifier] = block
                            if guard:
                                text, _ = guard.finish()
                                if text:
                                    yield {'type': 'text', 'text': text}
                            yield {'type': 'search', 'block': block}
                        continue
                    name = self.tool_names.get(payload.get('toolName'))
                    if not name:
                        raise BridgeError('The runtime attempted an undeclared tool call.')
                    identifier = payload.get('toolCallId')
                    arguments = payload.get('input')
                    if not identifier or not isinstance(arguments, dict):
                        raise BridgeError('The runtime returned an invalid tool call.')
                    self.tool_calls[identifier] = {'type': 'tool_use', 'id': identifier,
                                                   'name': name, 'input': arguments}
                elif kind == 'tool.updated' and payload.get('toolCallId') in self.search_calls:
                    identifier = payload['toolCallId']
                    if payload.get('kind') not in ('result', 'error') or identifier in self.search_finished:
                        continue
                    result = payload.get('result') or {}
                    if payload.get('kind') == 'result' and result.get('success') is True:
                        content = search_results(result.get('content', ''))
                    else:
                        error = payload.get('error') or {}
                        code = 'too_many_requests' if str(error.get('code')) == '3009' else 'unavailable'
                        content = {'type': 'web_search_tool_result_error', 'error_code': code}
                    self.search_finished.add(identifier)
                    yield {'type': 'search', 'block': {'type': 'web_search_tool_result',
                           'tool_use_id': self.search_calls[identifier]['id'], 'content': content}}
                    if self.tool_calls and len(self.search_finished) == len(self.search_calls):
                        if guard:
                            text, _ = guard.finish()
                            if text:
                                yield {'type': 'text', 'text': text}
                        yield {'type': 'done', 'text': '', 'usage': self.usage,
                               'tool_calls': list(self.tool_calls.values())}
                        return
                elif kind == 'session.updated' and payload.get('type') == 'model_request_completed':
                    for key, value in payload.get('usage', {}).items():
                        if isinstance(value, (int, float)):
                            self.usage[key] = self.usage.get(key, 0) + value
                    request_usage_seen = True
                    self.finish_reason = payload.get('finishReason')
                    if self.tool_calls and len(self.search_finished) == len(self.search_calls):
                        if guard:
                            text, _ = guard.finish()
                            if text:
                                yield {'type': 'text', 'text': text}
                        yield {'type': 'done', 'text': '', 'usage': self.usage,
                               'tool_calls': list(self.tool_calls.values())}
                        return
                elif kind == 'turn.failed':
                    error = payload.get('error', {})
                    limited = str(error.get('code')) == '3009' or 'concurrency limit' in str(error.get('message', '')).lower()
                    raise BridgeError('ZCode Start Plan: ' + str(error.get('message', 'request failed'))[:500],
                                      429 if limited else 502, 'rate_limit_error' if limited else 'api_error')
                elif kind == 'turn.completed':
                    if len(self.search_finished) != len(self.search_calls):
                        raise BridgeError('The runtime ended before returning a search result.')
                    if payload.get('toolCallCount', 0) > len(self.search_calls) + len(self.tool_calls):
                        raise BridgeError('The runtime attempted an unexpected host tool call.')
                    if not request_usage_seen:
                        for key, value in payload.get('usage', {}).items():
                            if isinstance(value, (int, float)):
                                self.usage[key] = self.usage.get(key, 0) + value
                    if guard:
                        if not guard.saw_text:
                            text = guard.feed(payload.get('response', ''))
                            if text:
                                yield {'type': 'text', 'text': text}
                        text, leaked = guard.finish()
                        if leaked:
                            if corrections:
                                raise BridgeError('The native runtime returned text in place of a client tool call.')
                            corrections += 1
                            request_usage_seen = False
                            guard = ToolTextGuard(self.tools)
                            self.request('send', 'session/send', {
                                'sessionId': self.session, 'modelSelection': self.selection,
                                'modelExecution': {'selectionScope': 'execution', 'memoryExtraction': 'skip',
                                                  'subagents': {'foregroundModel': 'submission', 'background': 'deny'}},
                                'content': 'Your last response used a historical transcript marker instead of the '
                                           'client tool protocol. If you intend new actions, invoke the registered '
                                           'MCP tools now. If you are describing past activity, explain it in '
                                           'ordinary prose. Do not emit External tool call records.\n' +
                                           json.dumps(self.tool_names)})
                            continue
                        if text:
                            yield {'type': 'text', 'text': text}
                    if self.choice in ('any', 'tool') and not (self.tool_calls or self.search_calls):
                        raise BridgeError('The native runtime did not honor the requested tool selection.')
                    yield {'type': 'done', 'text': '' if guard else payload.get('response', ''),
                           'usage': self.usage, 'tool_calls': list(self.tool_calls.values()),
                           'finish_reason': self.finish_reason}
                    return

    def watch_disconnect(self, connection):
        while not self.cancelled.wait(0.5):
            try:
                readable, _, _ = select.select([connection], [], [], 0)
                if readable and connection.recv(1, socket.MSG_PEEK | socket.MSG_DONTWAIT) == b'':
                    self.cancelled.set()
                    if self.process and self.process.poll() is None:
                        os.killpg(self.process.pid, signal.SIGTERM)
                    return
            except (OSError, ValueError):
                return

    def close(self):
        self.cancelled.set()
        process = self.process
        if process and process.poll() is None:
            try:
                os.killpg(process.pid, signal.SIGTERM)
            except ProcessLookupError:
                pass
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                os.killpg(process.pid, signal.SIGKILL)
                process.wait()
        if process:
            if getattr(self, 'reader', None):
                self.reader.join(timeout=1)
            process.stdin.close()
            process.stdout.close()
        if self.directory:
            shutil.rmtree(self.directory, ignore_errors=True)


class Handler(http.server.BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'

    def log_message(self, *args):
        pass

    def reply(self, status, body):
        raw = json.dumps(body).encode()
        self.send_response(status)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        if self.path == '/health':
            self.reply(200, {'status': 'ok', 'runtime_version': VERSION, 'provider': 'zcode-start-agent'})
        else:
            self.reply(404, {'error': {'message': 'Not found'}})

    def do_POST(self):
        turn, started = None, False
        acquired = False
        try:
            if self.path.split('?')[0] not in ('/anthropic/v1/messages', '/v1/messages'):
                raise BridgeError('Not found', 404)
            size = int(self.headers.get('Content-Length', '0'))
            if size < 1 or size > 8 * 1024 * 1024:
                raise BridgeError('Invalid request size.', 413, 'invalid_request_error')
            body = json.loads(self.rfile.read(size))
            token = self.headers.get('Authorization', '').removeprefix('Bearer ').strip()
            if not token:
                token = self.headers.get('x-api-key', '').strip()
            device = self.headers.get('X-Device-Mid', '').strip()
            account_key = account_slot_key(token)
            account_limit = int(self.headers.get('X-ZCode-Account-Concurrency', '1'))
            if not 1 <= account_limit <= 8:
                raise BridgeError('Invalid account concurrency limit.', 400, 'invalid_request_error')
            if not token or not device:
                raise BridgeError('Start Plan session and device identity are required.', 401, 'authentication_error')
            try:
                uuid.UUID(device)
            except ValueError:
                raise BridgeError('Invalid device identity.', 400, 'invalid_request_error') from None
            restore_search_history(body, token, device)
            model, history, prompt, maximum, effort, tools, choice, search = prepare_request(body)
            models = grants(token, device)
            actual = next((value for value in models if value.lower() == model), None)
            if actual is None:
                raise BridgeError('The requested model has no active Start Plan quota.', 403, 'permission_error')
            # Use the installed catalog spelling; entitlements determine membership.
            with open(CATALOG) as handle:
                bundle = json.load(handle)
            catalog_models = []
            for rule in bundle['config']['providerConfigRules']['providerRules']:
                if rule.get('providerId') == PROVIDER:
                    catalog_models = rule['config'].get('builtinModelIds', [])
            model = next((value for value in catalog_models if value.lower() == actual), actual.upper())
            stream = bool(body.get('stream'))
            identifier = 'msg_' + uuid.uuid4().hex
            output, usage, index, tool_calls, finish_reason = '', {}, 0, [], None
            blocks, text_open = [], True
            if stream:
                self.send_response(200)
                self.send_header('Content-Type', 'text/event-stream')
                self.send_header('Cache-Control', 'no-cache')
                self.send_header('Connection', 'close')
                self.end_headers()
                self.close_connection = True
                started = True
            wait_for_slot(self.connection, self.heartbeat if stream else None, account_key, account_limit)
            acquired = True
            turn = NativeTurn(token, device, model, history, prompt, maximum, effort, [
                next((v for v in catalog_models if v.lower() == item), item.upper()) for item in models], tools, choice, search)
            threading.Thread(target=turn.watch_disconnect, args=(self.connection,), daemon=True).start()
            model_started = False
            for item in turn.run():
                if stream and not model_started:
                    self.event('message_start', {'type': 'message_start', 'message': {
                        'id': identifier, 'type': 'message', 'role': 'assistant', 'model': body['model'],
                        'content': [], 'stop_reason': None, 'stop_sequence': None,
                        'usage': {'input_tokens': 0, 'output_tokens': 0}}})
                    self.event('content_block_start', {'type': 'content_block_start', 'index': index,
                                                      'content_block': {'type': 'text', 'text': ''}})
                    model_started = True
                if item['type'] == 'search':
                    block = item['block']
                    remember_search(token, device, block)
                    blocks.append(block)
                    if stream:
                        if text_open:
                            self.event('content_block_stop', {'type': 'content_block_stop', 'index': index})
                            text_open = False
                        index += 1
                        self.event('content_block_start', {'type': 'content_block_start', 'index': index,
                                   'content_block': dict(block, input={}) if block['type'] == 'server_tool_use' else block})
                        if block['type'] == 'server_tool_use':
                            self.event('content_block_delta', {'type': 'content_block_delta', 'index': index,
                                       'delta': {'type': 'input_json_delta', 'partial_json': json.dumps(block['input'])}})
                        self.event('content_block_stop', {'type': 'content_block_stop', 'index': index})
                    continue
                if item['type'] == 'text' or (not output and item.get('text')):
                    text = item['text']
                    output += text
                    if blocks and blocks[-1]['type'] == 'text':
                        blocks[-1]['text'] += text
                    else:
                        blocks.append({'type': 'text', 'text': text})
                    if stream:
                        if not text_open:
                            index += 1
                            self.event('content_block_start', {'type': 'content_block_start', 'index': index,
                                       'content_block': {'type': 'text', 'text': ''}})
                            text_open = True
                        self.event('content_block_delta', {'type': 'content_block_delta', 'index': index,
                                   'delta': {'type': 'text_delta', 'text': text}})
                if item['type'] == 'done':
                    usage = {'input_tokens': item['usage'].get('inputTokens', 0),
                             'output_tokens': item['usage'].get('outputTokens', 0)}
                    tool_calls = item.get('tool_calls', [])
                    finish_reason = item.get('finish_reason')
            stop_reason = 'tool_use' if tool_calls else ('max_tokens' if finish_reason == 'length' else 'end_turn')
            if stream:
                if text_open:
                    self.event('content_block_stop', {'type': 'content_block_stop', 'index': index})
                for tool_call in tool_calls:
                    index += 1
                    self.event('content_block_start', {'type': 'content_block_start', 'index': index,
                        'content_block': dict(tool_call, input={})})
                    self.event('content_block_delta', {'type': 'content_block_delta', 'index': index,
                        'delta': {'type': 'input_json_delta', 'partial_json': json.dumps(tool_call['input'])}})
                    self.event('content_block_stop', {'type': 'content_block_stop', 'index': index})
                self.event('message_delta', {'type': 'message_delta', 'delta': {
                    'stop_reason': stop_reason, 'stop_sequence': None}, 'usage': usage})
                self.event('message_stop', {'type': 'message_stop'})
            else:
                self.reply(200, {'id': identifier, 'type': 'message', 'role': 'assistant',
                           'model': body['model'], 'content': blocks + tool_calls,
                           'stop_reason': stop_reason, 'stop_sequence': None, 'usage': usage})
        except (BrokenPipeError, ConnectionResetError):
            pass
        except (BridgeError, ValueError, KeyError, OSError) as error:
            if not isinstance(error, BridgeError):
                error = BridgeError('Invalid request or unavailable ZCode runtime.', 400)
            result = {'type': 'error', 'error': {'type': error.kind, 'message': str(error)}}
            if started:
                try:
                    self.event('error', result)
                except OSError:
                    pass
            else:
                self.reply(error.status, result)
        finally:
            try:
                if turn:
                    turn.close()
            finally:
                if acquired:
                    SLOTS.release(account_key)

    def heartbeat(self):
        self.wfile.write(b': waiting for ZCode runtime\n\n')
        self.wfile.flush()

    def event(self, name, body):
        self.wfile.write(('event: ' + name + '\ndata: ' + json.dumps(body) + '\n\n').encode())
        self.wfile.flush()


if __name__ == '__main__':
    os.umask(0o077)
    os.makedirs(DATA, mode=0o700, exist_ok=True)
    http.server.ThreadingHTTPServer(('127.0.0.1', int(os.getenv('PORT', '8318'))), Handler).serve_forever()
