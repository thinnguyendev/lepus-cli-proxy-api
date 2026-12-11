# MCP Image Studio — Agent Documentation

This server exposes image generation as a standard **Model Context Protocol**
server backed by the CLIProxyAPI deployment's `/v1/images/*` pipeline.

## Endpoint

- **MCP endpoint (streamable HTTP, POST-only):** `POST {base}/mcp`
- **This document:** `GET {base}/mcp` (no auth required)
- Protocol version: `2025-06-18`, JSON-RPC 2.0, `application/json` responses.
  Notifications receive `202 Accepted`. JSON-RPC batching is not supported.

## Authentication

Send the same bearer token you use for the `/v1` API:

```
Authorization: Bearer <your-account-api-key>
```

Keys are per-account user keys created in the management panel (Account → API
keys). Provider/model access limits attached to your account or group apply to
MCP calls exactly as they do to direct API calls, and usage is counted per
account.

## Tools

### list_image_models
No arguments. Returns the image-generation models available to your account as
both text JSON and `structuredContent.image_models`.

### generate_image

| Field   | Type    | Required | Notes |
|---------|---------|----------|-------|
| prompt  | string  | yes      | Text description of the image |
| model   | string  | no       | Image model id from list_image_models; server default otherwise |
| size    | string  | no       | e.g. `1024x1024`, `1024x1536`, `1536x1024` |
| quality | string  | no       | e.g. `low`, `medium`, `high`, `auto` |
| n       | integer | no       | 1-4, default 1 |

Returns inline base64 images (`image/png` content blocks) plus a text summary.

### edit_image
Same as generate_image plus:

| Field  | Type     | Required | Notes |
|--------|----------|----------|-------|
| images | string[] | yes      | Source images as base64 payloads or data URLs (`data:image/png;base64,...`) |

## Client setup

### Claude (remote MCP connector)
Add a connector with:

- URL: `{base}/mcp`
- Header: `Authorization: Bearer <your-account-api-key>`

Or in a client config file:

```json
{
  "mcpServers": {
    "image-studio": {
      "type": "http",
      "url": "{base}/mcp",
      "headers": { "Authorization": "Bearer <your-account-api-key>" }
    }
  }
}
```

### ChatGPT (developer mode / connectors)
Create a connector pointing at `{base}/mcp` with the bearer token above as a
custom `Authorization` header.

## Example session

```
-> {"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"demo","version":"1.0"}}}
<- {"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","capabilities":{"tools":{"listChanged":false}},"serverInfo":{"name":"cliproxyapi-image-studio",...}}}
-> {"jsonrpc":"2.0","method":"notifications/initialized"}
<- 202 Accepted
-> {"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"generate_image","arguments":{"prompt":"a cat astronaut","size":"1024x1024"}}}
<- {"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"Generated 1 image(s)..."},{"type":"image","data":"<base64>","mimeType":"image/png"}],"isError":false}}
```
