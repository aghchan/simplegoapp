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
field is optional (`shape.Check` drops it from `required` at every level;
the `In` rules live in `internal/shape`, see its CLAUDE.md).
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

## Requests

`ServeHTTP` runs in front of the SDK, in this order:

1. **Identity.** No `auth.FromContext` identity: `500` problem `internal`,
   detail `internal server error`, logged at Error as
   `mcp: request with no signed-in caller` with `request_id`. `app.MCP`
   always has sign-in in front, so only a hand-wired `NewHandler` can fail
   this, and it takes no reader place.
2. **A reader place:** 64 per handler, 8 per subject. Every request takes
   one, `initialize`, `ping` and `tools/list` included. None free: `503`
   problem `unavailable`, detail `connector busy`, header `Retry-After: 1`,
   before any of the body is read. The place is held from the token check
   until the body read ends, however it ends (complete, too large, client
   gone, the server's read timeout, a panic), even past the 10 s cut. It is
   never held while the SDK or a tool runs.
3. **The body,** read whole, at most 256 KiB (262,144 bytes). A declared
   `Content-Length` over that is refused unread; a chunked body stops at
   256 KiB + 1 byte. Either way: `413` problem `payload_too_large`, detail
   `request body too large`. Any other read failure: `400` problem
   `invalid`, detail `request body could not be read`.

These refusals set `Connection: close` (`refuse`). Without it net/http tries
to discard up to 256 KiB of the unread body before it sends the answer, so a
slow sender would hold back its own `503`.

The SDK then answers in plain text, not problem+json: `400` for a body that
is not JSON-RPC, an `Accept` without both `application/json` and
`text/event-stream`, or an unsupported `MCP-Protocol-Version`; `415` for a
`Content-Type` other than `application/json`. These are the transport's
answers, not this package's contract.

## Bounds

| Bound | Value |
|---|---|
| Connector request body | 256 KiB |
| Tool result JSON | 256 KiB |
| Running tool calls | 32 per instance, 8 per subject |
| Connector bodies being read | 64 per instance, 8 per subject |
| Tools per endpoint | 64 |
| `mcp.Errorf` message | 1 KiB |
| Bearer token | 8 KiB |
| Key-set response | 64 KiB |
| Key fetches | 1 started per 10 s per instance |

The last three are `pkg/auth`'s. The counts are per handler, so per
instance; `limits` holds them under one mutex.

## Tests

They run behind `pkg/auth`'s middleware with `authtest` tokens
(`newConnector`, `post`). Counters are package-level `atomic.Int32`.
Slow bodies go through a real `httptest.NewServer` (`slowPost`, a pipe per
request), since only a listener shows how net/http ends a read; waits poll
`limits.snapshot()` with `eventually`. The cut is tested with a recorder,
because a real server closes the body when its handler returns.

## Errors and logs

- `mcp.Errorf` is for a mistake in the caller's request. Its text reaches
  Claude, cut at 1 KiB on a rune boundary. `%w` wraps, and a wrapped
  `Errorf` is found along the `Unwrap` tree (at most 64 errors are visited, so a
  self-wrapping error cannot hang a call), so only its own message is sent.
- Any other error, a failed marshal of `Out`, or a panic (decoding the
  arguments included) reaches Claude as `internal error`. A value returned beside an error is dropped. A result
  over 256 KiB is `result too large`.
- One `tool call` line per call: `tool`, `subject`, `outcome`, `duration_ms`
  (int64) and `request_id`. `error_types` joins `outcome=error`;
  `panic_type` and `stack` join `outcome=panic`. Outcomes: `ok`,
  `invalid arguments`, `busy`, `caller error`, `error`, `panic`,
  `result too large`. `ok`, `invalid arguments`, `busy` and `caller error` are
  logged at Info; `error`, `panic` and `result too large` at Error.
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
