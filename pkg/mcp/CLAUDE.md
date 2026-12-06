# pkg/mcp

Serves an app's declared tools as an MCP endpoint over `modelcontextprotocol/go-sdk`.
Only this package imports the SDK and `google/jsonschema-go`.

## Expected flow

`app.MCP` → `NewHandler(logger, Info, tools)` → the SDK's stateless JSON
handler. `NewHandler` checks every tool and panics at startup on a mistake
(`checkTools`); each tool is registered through the SDK's low-level
`AddTool`, so this package owns validation and the result.

## The `Spec` rules

- `Name` matches `^[a-z][a-z0-9_]{0,63}$` and is unique; at most 64 tools.
- `Title` and `Description` are required.
- `Destructive` and `Idempotent` are set only without `ReadOnly`.
- `In` and `Out` are structs, and `In` must be describable by jsonschema-go
  (no recursive types, `map[int]…`, `func` or `chan` fields).

## The schema rules

A `json` tag names a field and a `jsonschema` tag describes it. A pointer
field is optional (`inputSchema` drops it from `required` at every level).
Unknown fields are refused at every level, and arguments are validated before
the handler runs, so a handler never sees a bad shape. There are no length or
range limits; a handler checks them.

## The context

A handler gets the request's context with its 10 s deadline. The SDK drops
the deadline in stateless JSON mode, so `ServeHTTP` carries `r.Context()`
under `requestContextKey{}` and the tool call derives from it. A handler must
return when `ctx` is done.

## Transport

Stateless with JSON responses, no `outputSchema`, and the SDK's DNS-rebinding
(localhost) check off: every connector needs a bearer token behind `pkg/auth`,
and a request for a foreign Host is answered like any other.

## Tests

They run behind `pkg/auth`'s middleware with `authtest` tokens
(`newConnector`, `post`). Counters are package-level `atomic.Int32`.

## Errors and logs

- `mcp.Errorf` is for a mistake in the caller's request. Its text reaches
  Claude, cut at 1 KiB on a rune boundary. `%w` wraps, and a wrapped
  `Errorf` is found along the `Unwrap` tree (at most 64 errors are visited, so a
  self-wrapping error cannot hang a call), so only its own message is sent.
- Any other error, a failed marshal of `Out`, or a panic reaches Claude as
  `internal error`. A value returned beside an error is dropped. A result
  over 256 KiB is `result too large`.
- One `tool call` line per call: `tool`, `subject`, `outcome`, `duration_ms`
  (int64) and `request_id`. `error_types` joins `outcome=error`;
  `panic_type` and `stack` join `outcome=panic`. Outcomes: `ok`,
  `invalid arguments`, `busy`, `caller error` (Info), `error`, `panic`,
  `result too large` (Error).
- `error_types` and `panic_type` carry types only, and the stack carries
  function, file and line, no argument words. No line holds a token, header,
  argument, result or error text.
- An app that wants an error's text logs it in its own code, under its own
  rules.

## Running calls

- Only `tools/call` holds a slot: 32 per handler, 8 per subject. `initialize`,
  `ping` and `tools/list` never take one.
- The slot is taken after the arguments pass the schema and `prepare`, so an
  invalid call takes none, and is released when the handler returns, errors or
  panics, before the result is marshalled. It is held even past the 10 s cut:
  the cut answers the client, it does not stop the handler.
- A full set of slots gives `connector busy, try again` (outcome `busy`, Info)
  and the handler does not run.
- `limits` deletes a subject's count at zero, so the maps do not grow with the
  number of subjects seen.
