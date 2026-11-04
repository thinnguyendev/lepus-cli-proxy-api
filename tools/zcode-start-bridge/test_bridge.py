import json
import os
import socket
import sys
import tempfile
import threading
import unittest
import urllib.error
import urllib.request
from unittest.mock import patch

import bridge


FAKE_RUNTIME = r'''
import json, sys
tools = False
bad_scope = False
send_count = 0
legacy = False
repeat = False
tool_name = None
search = False
search_prompt = ''

def send(data):
 print(json.dumps(data), flush=True)

for line in sys.stdin:
 m=json.loads(line);method=m.get('method');identifier=m.get('id')
 if method=='provider/updateAccountConfig':send({'id':identifier,'result':{}})
 elif method=='session/create':
  assert m['params']['mode']=='build'
  tools = bool(m['params']['mcpServers'])
  search = 'WebSearch' in m['params']['toolAllowlist']
  if tools:
   with open(m['params']['mcpServers'][0]['args'][-1]) as handle:
    registered_tools=json.load(handle)
   tool_name='mcp__api_client__'+registered_tools[0]['name']
   assert m['params']['toolAllowlist']==[tool_name]+(['WebSearch'] if search else [])
  else:
   assert m['params']['toolAllowlist']==(['WebSearch'] if search else ['__cliproxy_no_host_tools__'])
  send({'id':identifier,'result':{'session':{'sessionId':'native-test-session'}}})
 elif method=='session/subscribe':send({'id':identifier,'result':{}})
 elif method=='session/send':
  send_count += 1
  search_prompt=m['params']['content']
  if send_count==1:
   legacy=m['params']['content'].startswith('legacy')
   repeat=m['params']['content']=='legacy-repeat'
  if m['params']['content']=='hold':continue
  bad_scope=m['params']['content']=='bad-scope'
  send({'id':identifier,'result':{'accepted':True}})
  send({'id':'auth','method':'interaction/requestProviderRuntimeHeaders','params':{'sessionId':'other-session' if bad_scope else 'native-test-session','providerId':'account:zai-start-plan','modelSelection':{'modelId':'GLM-5.3'},'accountAccess':{'mode':'start-plan','accountType':'zai'},'reason':'model-request'}})
 elif identifier=='auth':
  if bad_scope:
   assert m['result']['headersApplied'] is False
   assert 'requestAuth' not in m['result']
   send({'method':'session/event','params':{'sessionId':'native-test-session','type':'turn.failed','payload':{'error':{'message':'scope refused'}}}})
   continue
  assert m['result']['headersApplied'] is True
  assert m['result']['requestAuth']['apiKey']=='test-token'
  if search_prompt=='rate-limit-fixture':
   send({'method':'session/event','params':{'sessionId':'native-test-session','type':'turn.failed','payload':{'error':{'code':'3009','message':'model concurrency limit exceeded'}}}})
   continue
  if search:
   send({'method':'session/event','params':{'sessionId':'native-test-session','type':'model.streaming','payload':{'kind':'tool_call','toolCallId':'search_1','toolName':'WebSearch','input':{'query':'ZCode official'}}}})
   if tools:
    send({'method':'session/event','params':{'sessionId':'native-test-session','type':'model.streaming','payload':{'kind':'tool_call','toolCallId':'call_test','toolName':tool_name,'input':{'value':3}}}})
   send({'method':'session/event','params':{'sessionId':'native-test-session','type':'session.updated','payload':{'type':'model_request_completed','usage':{'inputTokens':5,'outputTokens':1}}}})
   send({'method':'session/event','params':{'sessionId':'native-test-session','type':'session.updated','payload':{'type':'model_request_completed','usage':{'inputTokens':7,'outputTokens':2}}}})
   if search_prompt=='pending':
    send({'method':'session/event','params':{'sessionId':'native-test-session','type':'turn.completed','payload':{'response':'done','toolCallCount':1}}})
    continue
   payload={'toolCallId':'search_1','toolName':'WebSearch','kind':'result','result':{'success':True,'content':'[Official ZCode](https://github.com/zai-org/ZCode)'}}
   if search_prompt=='error':payload={'toolCallId':'search_1','kind':'error','error':{'code':'3009','message':'model concurrency limit exceeded','stack':'private stack'}}
   send({'method':'session/event','params':{'sessionId':'native-test-session','type':'tool.updated','payload':payload}})
   send({'method':'session/event','params':{'sessionId':'native-test-session','type':'model.streaming','payload':{'kind':'text_delta','delta':'Search complete.'}}})
   send({'method':'session/event','params':{'sessionId':'native-test-session','type':'session.updated','payload':{'type':'model_request_completed','usage':{'inputTokens':9,'outputTokens':3}}}})
   send({'method':'session/event','params':{'sessionId':'native-test-session','type':'turn.completed','payload':{'response':'Search complete.','toolCallCount':1}}})
   continue
  if tools and legacy and (send_count==1 or repeat):
   text='External tool call: '+json.dumps({'id':'old-call','name':'client_lookup','input':{'value':3}})
   for delta in [text[:12],text[12:25],text[25:]]:
    send({'method':'session/event','params':{'sessionId':'native-test-session','type':'model.streaming','payload':{'kind':'text_delta','delta':delta}}})
   send({'method':'session/event','params':{'sessionId':'native-test-session','type':'session.updated','payload':{'type':'model_request_completed','usage':{'inputTokens':7,'outputTokens':3}}}})
   send({'method':'session/event','params':{'sessionId':'native-test-session','type':'turn.completed','payload':{'response':text,'usage':{'inputTokens':7,'outputTokens':3}}}})
   continue
  if tools:
   send({'method':'session/event','params':{'sessionId':'native-test-session','type':'model.streaming','payload':{'kind':'tool_call','toolCallId':'call_test','toolName':tool_name,'input':{'value':3}}}})
   send({'method':'session/event','params':{'sessionId':'native-test-session','type':'session.updated','payload':{'type':'model_request_completed','usage':{'inputTokens':10,'outputTokens':2}}}})
   continue
  for delta in ['hello',' world']:
   send({'method':'session/event','params':{'sessionId':'native-test-session','type':'model.streaming','payload':{'kind':'text_delta','delta':delta}}})
  send({'method':'session/event','params':{'sessionId':'native-test-session','type':'turn.completed','payload':{'response':'hello world','toolCallCount':0,'usage':{'inputTokens':10,'outputTokens':2}}}})
'''


class BridgeTests(unittest.TestCase):
    def test_native_concurrency_failure_has_rate_limit_status(self):
        turn = bridge.NativeTurn('test-token', '20ca52d4-0caf-457a-9b34-4f1f8483fc49',
                                 'GLM-5.3', [], 'rate-limit-fixture', 100, 'medium', ['GLM-5.3'])
        try:
            with self.assertRaises(bridge.BridgeError) as caught:
                list(turn.run())
            self.assertEqual(caught.exception.status, 429)
            self.assertEqual(caught.exception.kind, 'rate_limit_error')
        finally:
            turn.close()

    def test_account_slots_use_full_pool_and_release_idle_accounts(self):
        slots = bridge.AccountSlots()
        for i in range(11):
            self.assertTrue(slots.acquire(str(i), 1, timeout=0))
        self.assertFalse(slots.acquire('0', 1, timeout=0))
        self.assertTrue(slots.acquire('0', 2, timeout=0))
        self.assertFalse(slots.acquire('0', 2, timeout=0))
        slots.release('0')
        for i in range(11):
            slots.release(str(i))
        self.assertEqual(slots.active, {})

    def test_refreshed_sessions_share_account_capacity(self):
        import base64
        def token(subject, version):
            return 'header.' + base64.urlsafe_b64encode(json.dumps({'sub': subject, 'token_version': version}).encode()).decode().rstrip('=') + '.signature'
        self.assertEqual(bridge.account_slot_key(token('same', 1)), bridge.account_slot_key(token('same', 2)))
        self.assertNotEqual(bridge.account_slot_key(token('same', 1)), bridge.account_slot_key(token('other', 1)))
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.catalog = os.path.join(self.temp.name, 'catalog.json')
        self.runtime = os.path.join(self.temp.name, 'fake.py')
        with open(self.runtime, 'w') as handle:
            handle.write(FAKE_RUNTIME)
        with open(self.catalog, 'w') as handle:
            json.dump({'revision': 33, 'config': {'providerConfigRules': {'providerRules': [
                {'providerId': bridge.PROVIDER, 'config': {'builtinModelIds': ['GLM-5.3']}}]}}}, handle)
        for name, value in [('RUNTIME', sys.executable), ('CLI', self.runtime),
                            ('CATALOG', self.catalog), ('DATA', self.temp.name)]:
            patcher = patch.object(bridge, name, value)
            patcher.start()
            self.addCleanup(patcher.stop)

    def test_native_roundtrip_and_cleanup(self):
        turn = bridge.NativeTurn('test-token', 'device', 'GLM-5.3', [], 'hello', 100, 'low', ['GLM-5.3'])
        try:
            items = list(turn.run())
            self.assertEqual(''.join(i.get('text', '') for i in items if i['type'] == 'text'), 'hello world')
            self.assertEqual(items[-1]['usage']['inputTokens'], 10)
        finally:
            turn.close()
        self.assertFalse(os.path.exists(turn.directory))
        self.assertIsNotNone(turn.process.poll())

    def test_messages_and_task_instructions(self):
        model, history, prompt, maximum, effort, tools, choice, search = bridge.prepare_request({
            'model': 'start/glm-5.3', 'system': 'Use Python.', 'max_tokens': 128,
            'messages': [{'role': 'user', 'content': 'Earlier'}, {'role': 'assistant', 'content': 'Yes'},
                         {'role': 'user', 'content': [{'type': 'text', 'text': 'Add'}]}]})
        self.assertEqual(len(history), 2)
        self.assertIn('Use Python.', prompt)
        self.assertEqual(model, 'glm-5.3')
        self.assertEqual(maximum, 128)

    def test_unsupported_features_fail_explicitly(self):
        base = {'model': 'glm-5.3', 'messages': [{'role': 'user', 'content': 'hello'}]}
        for option in [{'tools': [{'name': 'test'}]}, {'temperature': 0}, {'max_tokens': -1},
                       {'messages': [{'role': 'user', 'content': [{'type': 'image'}]}]}]:
            with self.subTest(option=option), self.assertRaises(bridge.BridgeError):
                bridge.prepare_request(dict(base, **option))

    def test_external_tool_call_and_scope(self):
        tool = {'name': 'client_lookup', 'input_schema': {'type': 'object'}}
        turn = bridge.NativeTurn('test-token', 'device', 'GLM-5.3', [], 'hello', 100, 'low',
                                 ['GLM-5.3'], [tool])
        try:
            items = list(turn.run())
            self.assertEqual(items[-1]['tool_calls'], [{
                'type': 'tool_use', 'id': 'call_test', 'name': 'client_lookup', 'input': {'value': 3}}])
        finally:
            turn.close()
        turn = bridge.NativeTurn('test-token', 'device', 'GLM-5.3', [], 'bad-scope', 100, 'low', ['GLM-5.3'])
        try:
            with self.assertRaisesRegex(bridge.BridgeError, 'scope refused'):
                list(turn.run())
        finally:
            turn.close()

    def test_server_web_search_does_not_invalidate_client_tools(self):
        tool = {'name': 'exec_command', 'input_schema': {'type': 'object'}}
        base = {'model': 'glm-5.3', 'messages': [{'role': 'user', 'content': 'Inspect project'}]}
        for kind in ('web_search_20250305', 'web_search_20260209'):
            server_tool = {'type': kind, 'name': 'web_search'}
            with self.subTest(kind=kind):
                result = bridge.prepare_request(dict(base, tools=[tool, server_tool]))
                self.assertEqual(result[5], [tool])
                self.assertIn('native WebSearch tool', result[2])
                self.assertTrue(result[7])
                self.assertEqual(bridge.prepare_request(dict(base, tools=[server_tool]))[5], [])
                selected = bridge.prepare_request(dict(base, tools=[tool, server_tool],
                    tool_choice={'type': 'tool', 'name': 'web_search'}))
                self.assertEqual(selected[5], [])
                self.assertTrue(selected[7])
                self.assertFalse(bridge.prepare_request(dict(base, tools=[server_tool], tool_choice={'type':'none'}))[7])
        for bad in ({'name': 'broken'}, {'type': 'unknown_server_tool', 'name': 'broken'}, tool):
            with self.subTest(bad=bad), self.assertRaises(bridge.BridgeError):
                bridge.prepare_request(dict(base, tools=[tool, bad]))

    def test_search_filters_and_conflicting_names_fail_explicitly(self):
        base = {'model': 'glm-5.3', 'messages': [{'role': 'user', 'content': 'Search'}]}
        tool = {'type': 'web_search_20250305', 'name': 'web_search'}
        for tools in ([tool, tool], [dict(tool, allowed_domains=['example.com'])],
                      [dict(tool, max_uses=1)], [dict(tool, user_location={})],
                      [tool, {'name':'web_search','input_schema':{}}]):
            with self.subTest(tools=tools), self.assertRaises(bridge.BridgeError):
                bridge.prepare_request(dict(base, tools=tools))

    def test_search_sources_come_from_tool_result(self):
        result = bridge.search_results('[A](https://example.com/a) [A2](https://example.com/a) '
            '[secret](https://user:password@example.com) [bad](file:///etc/passwd) '
            '{"title":"B","link":"https://example.com/b"}')
        self.assertEqual([item['url'] for item in result], ['https://example.com/a', 'https://example.com/b'])
        self.assertTrue(all('encrypted_content' not in item for item in result))

    def test_native_search_results_errors_and_client_continuation(self):
        tool = {'name': 'client_lookup', 'input_schema': {'type': 'object'}}
        for prompt, tools in [('search', []), ('error', []), ('mixed', [tool]), ('pending', [])]:
            with self.subTest(prompt=prompt):
                turn = bridge.NativeTurn('test-token', 'device', 'GLM-5.3', [], prompt, 100,
                    'low', ['GLM-5.3'], tools, 'any', True)
                try:
                    if prompt == 'pending':
                        with self.assertRaisesRegex(bridge.BridgeError, 'before returning a search result'):
                            list(turn.run())
                        continue
                    items = list(turn.run())
                    blocks = [item['block'] for item in items if item['type'] == 'search']
                    self.assertEqual([block['type'] for block in blocks], ['server_tool_use','web_search_tool_result'])
                    self.assertEqual(blocks[0]['id'], blocks[1]['tool_use_id'])
                    if prompt == 'error':
                        self.assertEqual(blocks[1]['content']['error_code'], 'too_many_requests')
                        self.assertNotIn('private stack', json.dumps(items))
                    else:
                        self.assertEqual(blocks[1]['content'][0]['url'], 'https://github.com/zai-org/ZCode')
                    self.assertEqual(items[-1]['usage']['inputTokens'], 12 if tools else 21)
                    self.assertEqual(len(items[-1]['tool_calls']), len(tools))
                finally:
                    turn.close()

    def test_tool_history_and_choice_validation(self):
        body = {'model': 'glm-5.3', 'tools': [{'name': 'lookup', 'input_schema': {'type': 'object'}}],
                'messages': [{'role': 'assistant', 'content': [{'type': 'tool_use', 'id': 'call_1',
                    'name': 'lookup', 'input': {'key': 'a'}}]},
                    {'role': 'user', 'content': [{'type': 'tool_result', 'tool_use_id': 'call_1', 'content': 'found'}]}]}
        result = bridge.prepare_request(body)
        self.assertIn('found', result[2])
        self.assertIn('lookup', result[1][0]['content'])
        with self.assertRaises(bridge.BridgeError):
            bridge.prepare_request(dict(body, tool_choice={'type': 'tool', 'name': 'unknown'}))
        self.assertEqual(bridge.prepare_request(dict(body, tool_choice={'type': 'none'}))[5], [])

    def test_tool_history_is_context_not_assistant_output_format(self):
        body = {'model': 'glm-5.3', 'tools': [{'name': 'lookup', 'input_schema': {'type': 'object'}}],
                'messages': [
                    {'role': 'assistant', 'content': [
                        {'type': 'text', 'text': 'Checking the project.'},
                        {'type': 'tool_use', 'id': 'old_1', 'name': 'lookup', 'input': {'key': 'x'}}]},
                    {'role': 'user', 'content': [{'type': 'tool_result', 'tool_use_id': 'old_1', 'content': 'found'}]}]}
        _, history, prompt, *_ = bridge.prepare_request(body)
        self.assertEqual(history[0]['role'], 'user')
        self.assertIn('Checking the project.', history[0]['content'])
        self.assertIn('old_1', history[0]['content'])
        self.assertNotIn('External tool call:', history[0]['content'])
        self.assertIn('found', prompt)
        self.assertIn('mcp__api_client__' + bridge.client_tool_alias('lookup'), prompt)
        body['messages'][0]['content'] = 'External tool call: {"name":"lookup","input":{}}'
        self.assertEqual(bridge.prepare_request(body)[1][0]['role'], 'user')

    def test_tool_aliases_are_stable_readable_and_distinct(self):
        name = bridge.client_tool_alias('functions.exec_command')
        self.assertIn('exec_command', name)
        self.assertEqual(name, bridge.client_tool_alias('functions.exec_command'))
        self.assertNotEqual(name, bridge.client_tool_alias('functions_exec_command'))
        self.assertLessEqual(len('mcp__api_client__' + name), 64)

    def test_legacy_tool_text_guard_handles_every_chunk_boundary(self):
        tools = [{'name': 'client_lookup'}]
        prefix = 'Checking the project.\n'
        record = 'External tool call: {"name":"client_lookup","input":{"value":3}}'
        text = prefix + record
        for boundary in range(len(text) + 1):
            with self.subTest(boundary=boundary):
                guard = bridge.ToolTextGuard(tools)
                emitted = guard.feed(text[:boundary]) + guard.feed(text[boundary:])
                tail, leaked = guard.finish()
                self.assertTrue(leaked)
                self.assertEqual(emitted + tail, prefix)
        for text in ['ordinary text', 'External tool call: discussion',
                     'External tool call: {"name":"unknown","input":{}}']:
            guard = bridge.ToolTextGuard(tools)
            emitted = guard.feed(text)
            tail, leaked = guard.finish()
            self.assertFalse(leaked)
            self.assertEqual(emitted + tail, text)

    def test_native_legacy_tool_text_is_corrected_without_executing_it(self):
        tool = {'name': 'client_lookup', 'input_schema': {'type': 'object'}}
        turn = bridge.NativeTurn('test-token', 'device', 'GLM-5.3', [], 'legacy', 100, 'low',
                                 ['GLM-5.3'], [tool])
        try:
            items = list(turn.run())
            self.assertNotIn('External tool call:', ''.join(i.get('text', '') for i in items))
            self.assertEqual(items[-1]['tool_calls'][0]['id'], 'call_test')
            self.assertEqual(items[-1]['usage'], {'inputTokens': 17, 'outputTokens': 5})
        finally:
            turn.close()
        turn = bridge.NativeTurn('test-token', 'device', 'GLM-5.3', [], 'legacy-repeat', 100, 'low',
                                 ['GLM-5.3'], [tool])
        try:
            with self.assertRaisesRegex(bridge.BridgeError, 'text in place of a client tool call'):
                list(turn.run())
        finally:
            turn.close()

    def test_client_disconnect_stops_native_runtime(self):
        turn = bridge.NativeTurn('test-token', 'device', 'GLM-5.3', [], 'hold', 100, 'low', ['GLM-5.3'])
        client, server = socket.socketpair()
        finished = threading.Event()
        def consume():
            try:
                list(turn.run())
            except bridge.BridgeError:
                pass
            finally:
                finished.set()
        worker = threading.Thread(target=consume)
        worker.start()
        watcher = threading.Thread(target=turn.watch_disconnect, args=(server,), daemon=True)
        watcher.start()
        try:
            client.close()
            self.assertTrue(finished.wait(5), 'native process survived client disconnect')
        finally:
            turn.close()
            server.close()
            worker.join(timeout=5)

    def test_expired_and_exhausted_grants_fail_closed(self):
        payload = {'code': 0, 'data': {'plans': [{'user_plan_id': 'one', 'status': 'expired'}],
                                     'balances': [{'user_plan_id': 'one', 'available_units': 100,
                                                   'capabilities': ['model:glm-5.3']}]}}
        class Opener:
            def open(self, *args, **kwargs):
                import io
                return io.BytesIO(json.dumps(payload).encode())
        with patch.object(bridge.urllib.request, 'build_opener', return_value=Opener()):
            with self.assertRaises(bridge.BridgeError):
                bridge.grants('test-token', 'device')
            payload['data']['plans'][0]['status'] = 'active'
            payload['data']['balances'][0]['available_units'] = 0
            with self.assertRaises(bridge.BridgeError):
                bridge.grants('test-token', 'device')
            payload['data']['balances'][0]['available_units'] = 5
            self.assertEqual(bridge.grants('test-token', 'device'), {'glm-5.3'})

    def test_queued_stream_waits_for_capacity_instead_of_rate_limiting(self):
        slots = threading.BoundedSemaphore(1)
        slots.acquire()
        waiting = threading.Event()

        class ObservedSlots:
            def acquire(self, *args, **kwargs):
                waiting.set()
                return slots.acquire(**kwargs)

            def release(self, *args):
                slots.release()

        server = bridge.http.server.ThreadingHTTPServer(('127.0.0.1', 0), bridge.Handler)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        request = urllib.request.Request('http://127.0.0.1:%s/v1/messages' % server.server_port,
            data=json.dumps({'model': 'GLM-5.3', 'stream': True,
                             'messages': [{'role': 'user', 'content': 'hi'}]}).encode(),
            headers={'Authorization': 'Bearer test-token',
                     'X-Device-Mid': '20ca52d4-0caf-457a-9b34-4f1f8483fc49'})
        with patch.object(bridge, 'SLOTS', ObservedSlots()), \
                patch.object(bridge, 'grants', return_value={'glm-5.3'}):
            with urllib.request.urlopen(request, timeout=10) as response:
                self.assertEqual(response.status, 200)
                self.assertTrue(waiting.wait(5), 'request did not wait for capacity')
                self.assertFalse(any(name.startswith('turn-') for name in os.listdir(self.temp.name)))
                slots.release()
                text = response.read().decode()
                self.assertIn('event: message_start', text)
                self.assertIn('hello', text)
                self.assertIn('event: message_stop', text)

    def test_cancelled_queued_request_does_not_take_a_slot(self):
        slots = bridge.AccountSlots()
        slots.acquire('default', 1)
        client, server = socket.socketpair()
        heartbeats = []

        def heartbeat():
            heartbeats.append(True)
            client.close()

        try:
            with patch.object(bridge, 'SLOTS', slots), \
                    patch.object(bridge.time, 'monotonic', side_effect=[0, 11, 11]):
                with self.assertRaises(bridge.BridgeError) as caught:
                    bridge.wait_for_slot(server, heartbeat)
            self.assertEqual(caught.exception.status, 499)
            self.assertEqual(heartbeats, [True])
            slots.release('default')
            self.assertTrue(slots.acquire('default', 1, timeout=0))
        finally:
            client.close()
            server.close()

    def test_http_json_and_stream(self):
        server = bridge.http.server.ThreadingHTTPServer(('127.0.0.1', 0), bridge.Handler)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        client_tool = {'name': 'client_lookup', 'input_schema': {'type': 'object'}}
        server_tool = {'name': 'web_search', 'type': 'web_search_20250305'}
        for stream, tools in [(False, []), (True, []), (True, [client_tool]),
                              (True, [client_tool, server_tool]), (True, [server_tool]), (False, [server_tool])]:
            with self.subTest(stream=stream, tools=tools), patch.object(bridge, 'grants', return_value={'glm-5.3'}):
                request = urllib.request.Request('http://127.0.0.1:%s/v1/messages' % server.server_port,
                    data=json.dumps({'model': 'GLM-5.3', 'stream': stream, 'tools': tools, 'messages': [{'role': 'user', 'content': 'hi'}]}).encode(),
                    headers={'Authorization': 'Bearer test-token', 'X-Device-Mid': '20ca52d4-0caf-457a-9b34-4f1f8483fc49'})
                with urllib.request.urlopen(request, timeout=10) as response:
                    result = response.read().decode()
                if stream:
                    self.assertIn('event: message_stop', result)
                    tokens = 12 if client_tool in tools else 21
                    self.assertIn('"input_tokens": %s' % (tokens if server_tool in tools else 10), result)
                    if server_tool in tools:
                        self.assertIn('server_tool_use', result)
                        self.assertIn('web_search_tool_result', result)
                        self.assertIn('https://github.com/zai-org/ZCode', result)
                    if client_tool in tools:
                        self.assertIn('"stop_reason": "tool_use"', result)
                        self.assertIn('"name": "client_lookup"', result)
                        self.assertIn('input_json_delta', result)
                    elif server_tool not in tools:
                        self.assertIn('hello', result)
                else:
                    content = json.loads(result)['content']
                    if server_tool in tools:
                        self.assertEqual([block['type'] for block in content], ['server_tool_use','web_search_tool_result','text'])
                    else:
                        self.assertEqual(content[0]['text'], 'hello world')

    def test_search_history_replays_as_quoted_context(self):
        body = {'model':'glm-5.3','messages':[
            {'role':'assistant','content':[
                {'type':'server_tool_use','id':'srvtoolu_one','name':'web_search','input':{'query':'ZCode'}},
                {'type':'web_search_tool_result','tool_use_id':'srvtoolu_one','content':[
                    {'type':'web_search_result','url':'https://example.com','title':'Example'}]}]},
            {'role':'user','content':'Summarize the previous search without searching again.'}]}
        result = bridge.prepare_request(body)
        self.assertEqual(result[1][0]['role'], 'user')
        self.assertIn('https://example.com', result[1][0]['content'])

    def test_partial_assistant_retry_keeps_progress_and_continues(self):
        result = bridge.prepare_request({'model':'glm-5.3','messages':[
            {'role':'user','content':'Search and summarize the sources.'},
            {'role':'assistant','content':'I will search the official repository.'}]})
        self.assertEqual(result[1], [
            {'role':'user','content':'Search and summarize the sources.'},
            {'role':'assistant','content':'I will search the official repository.'}])
        self.assertTrue(result[2].strip())

    def test_search_replay_restores_only_own_recent_sources(self):
        source = [{'type':'web_search_result','url':'https://example.com','title':'Example'}]
        block = {'type':'web_search_tool_result','tool_use_id':'srvtoolu_cached','content':source}
        def request(content=None):
            return {'model':'glm-5.3','messages':[{'role':'assistant','content':[
                dict(block, content=[] if content is None else content)]},
                {'role':'user','content':'Use the sources already found.'}]}
        with patch.object(bridge, 'SEARCH_HISTORY', bridge.OrderedDict()), \
                patch.object(bridge.time, 'monotonic', return_value=100):
            bridge.remember_search('account-one', 'device-one', block)
            for token, device, expected in [('account-one','device-one',source),
                    ('account-two','device-one',[]),('account-one','device-two',[])]:
                body = request()
                bridge.restore_search_history(body, token, device)
                self.assertEqual(body['messages'][0]['content'][0]['content'], expected)
            body = request([{'url':'https://provided.example'}])
            bridge.restore_search_history(body, 'account-one', 'device-one')
            self.assertEqual(body['messages'][0]['content'][0]['content'], [{'url':'https://provided.example'}])
            with patch.object(bridge.time, 'monotonic', return_value=100+bridge.SEARCH_HISTORY_TTL):
                body = request()
                bridge.restore_search_history(body, 'account-one', 'device-one')
                self.assertEqual(body['messages'][0]['content'][0]['content'], [])


if __name__ == '__main__':
    unittest.main()
