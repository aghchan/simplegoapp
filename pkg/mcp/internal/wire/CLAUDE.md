# pkg/mcp/internal/wire

The one JSON-RPC request envelope: `Request(method, params)` and
`ToolCall(name, args)`.

- Byte form: `{"jsonrpc":"2.0","id":1,"method":<method>,"params":<params>}`;
  a `tools/call` carries `{"name":<name>,"arguments":<args>}`; `params` and
  `arguments` are left out when empty; the name goes through `json.Marshal`.
  A tool named `t` therefore costs 81 + `len(args)` bytes, which is what every
  size rule (body cap, value cap, depth) is computed from.
- Tests build every body with it (`pkg/mcp`'s `rpc` and `toolCall` helpers are
  one-line calls, `mcptest` uses it), so a size boundary is written once.
- Imports only `encoding/json`. `pkg/mcp` non-test code never imports it.
