# ZCode Start Plan API Bridge

This local provider lets CLIProxyAPI use Z.ai Start Plan through the unmodified
official ZCode account runtime. It uses ZCode Desktop 3.16.3's bundled CLI 0.17.0.
Direct requests to the Start Plan inference endpoint returned business error
3012 even with a fresh authorized session. Native account-mode turns succeeded.
The bridge does not extract or reproduce request signing or verification code.

## API behavior

CLIProxyAPI's existing Anthropic executor translates Chat Completions, Responses
and Anthropic requests to the local bridge. Explicit Start Plan aliases are
`start/glm-5.3` and `start/glm-5.3-flash`, subject to current account grants.
Use those aliases to avoid selecting a paid provider with the same model name.

The bridge supports text requests, text streaming, conversation history and
external function calls, including a subsequent client-provided tool result.
It reports provider token usage. MCP declares only the tools present in the API
request; their original names and arguments are returned to the API caller.
The proxy never executes those functions. When the API request advertises
server-side web search, only ZCode's native read-only `WebSearch` tool is also
enabled. File, shell and other built-in host tools, memory,
background subagents and workflows are disabled. Every request has an isolated
workspace, database and official runtime process; disconnection stops the turn.
Native sessions use `build` mode so the agent can request file creation and edits
through the client tools. The client applies its own execution permissions.
Native turns have independent per-account queues (default one concurrent turn
per account, configurable from Auth Files). Additional requests wait for capacity
instead of receiving a local quota error. Streaming requests start immediately
and send comment heartbeats while queued; disconnecting cancels the wait without
starting a runtime. A slot is released after native process cleanup finishes.

This is an agent-backed coding provider. ZCode supplies its own system context.
Client system instructions become task instructions, and imported tool history
is represented as quoted client activity and result context. It is not an exact raw
model endpoint. Images, sampling parameters and custom stop sequences currently
return an explicit error. Forced tool selection is checked against the observed
tool call; failure to honor it returns an error. Streaming tool arguments are
sent after the runtime has produced a complete tool call.

Codex can advertise server-side web search alongside client functions. The
bridge maps Anthropic `web_search_20250305` and `web_search_20260209` declarations
to the official native `WebSearch` tool, using the same Start Plan account and
model. The standalone Search API and Search Prime MCP reject this OAuth token;
there is no fallback to either service or a paid Coding Plan credential.

Native tool-call and tool-result events become Anthropic `server_tool_use` and
`web_search_tool_result` blocks. The existing proxy translator exposes them as
Responses `web_search_call` items. Sources are extracted from the official
tool's result summary, never from final assistant text. No encrypted result
payloads or citation indices are fabricated. The answer includes source links;
this adapter does not provide Anthropic encrypted citations. Search history is
imported as quoted context. The Responses translator omits unencrypted result
entries on replay. A bounded in-memory cache restores this bridge's own source
links for the same credential, device and server-tool ID, for up to 30 minutes
and 256 results. It stores no raw credentials. It never overwrites supplied
history or reuses another account's results. Restarting the bridge clears it.
Client task context explicitly identifies the client working directory and
distinguishes it from the native runtime's temporary workspace. Tool-result
turns explicitly continue completed client work rather than restarting the
original task in each fresh native session.
Retries ending with partial assistant text are imported as progress and given
an explicit continuation turn. This is continuation, not exact assistant prefill.

`tool_choice: none` disables search. Forced search and mixed search/client
functions are supported; pending search results are returned before handing
client calls back. Search failures produce explicit search error blocks, with
native concurrency error 3009 mapped to `too_many_requests`. Up to eight outer
WebSearch calls are allowed per turn. Each native call may perform multiple
provider searches. Domain filters, location and `max_uses` overrides return an
explicit unsupported-options error. Malformed or duplicate client declarations
remain errors.

On this server, the `zai-start` and `zai-start-flash` Codex profile fragments set
`web_search = "live"`. A direct `codex exec` test needed that explicit setting;
the top-level `--search` flag alone did not expose search in that test. For
another client installation, enable live search in its selected profile or use
`codex exec -p zai-start -c 'web_search="live"' ...`.

Client MCP tool aliases contain a readable name and stable hash, independent of
tool array order. Historical calls are imported as quoted user context rather
than assistant output examples. A streaming guard holds legacy
`External tool call:` records and requests one native corrective turn if they
replace an actual tool call. It never executes or promotes text into a call;
repeated failure returns an explicit upstream error. Corrective-turn usage is
included in the reported token count.

Start Plan grants are checked for every request. Expired, exhausted or unavailable
grants fail closed. No request is redirected to a paid plan. Interactive
verification must be completed in the official application when required.

## Deployment

Extract the official Linux ARM64 AppImage into
`/opt/cli-proxy-api/zcode/3.16.3`, preserving the distribution unchanged. The
directory must contain `zcode`, `resources/glm/zcode.cjs` and
`resources/config/provider/zcode-builtin.json`. A different directory can be
provided through `ZCODE_RUNTIME_DIR`.

```sh
docker compose -f src/tools/zcode-start-bridge/compose.yaml up -d --build
```

The bridge listens only on `127.0.0.1:8318`. Its container filesystem is read-only;
request state lives in temporary memory mounts. No credentials are baked into
the image. CLIProxyAPI supplies the saved Start JWT and device identity for the
specific route. They are delivered to the official runtime through its normal
account authentication callback and are never written to provider configuration.

Set this environment variable on the CLIProxyAPI service:

```ini
[Service]
Environment=ZAI_START_BRIDGE_URL=http://127.0.0.1:8318/anthropic
```

Restart CLIProxyAPI and enable Start routing for the Z.ai account. Routing is
idempotent and selects the local Anthropic base URL with `proxy-url: direct`.
Only loopback HTTP URLs are accepted for this environment override.
The existing quota management interface continues to query Z.ai directly.
Enable proxy SSE heartbeats so queued clients also remain connected through
CLIProxyAPI's protocol translation:

```yaml
streaming:
  keepalive-seconds: 10
```

## Verification

```sh
python3 -W error::ResourceWarning -m unittest discover -s src/tools/zcode-start-bridge -v
go test ./internal/api/handlers/management -run TestZAIStart -count=1
```

The Go command runs from `src` with Go 1.26 or newer. The focused tests cover
route replacement, credential isolation, quota gating, HTTP/SSE translation,
tool calls, tool-result history, process cleanup and client disconnection.
Live evidence from October 24, 2026 is recorded in
`staging/zcode-official-check`, without credentials.

Public HTTPS checks passed for Chat Completions text and streaming, external
tool calls and tool-result continuation, Responses string input and streaming
function calls, and Anthropic system instructions with conversation history.
Responses function-call output was sent back in a subsequent request and
produced the expected final answer. See `proxy-public-tool-roundtrip.json`,
`responses-stream-diagnostic.json` and `proxy-public-api-formats.json` there.
The Responses translator preserves upstream streaming errors as terminal
`response.failed` events rather than hiding the upstream error message.
