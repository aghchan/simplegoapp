# pkg/mcp

Serves an app's declared tools as an MCP endpoint over `modelcontextprotocol/go-sdk`.

## Imports

- Only this package imports the SDK; app code, `mcptest` and `internal/*`
  never do (a test may use the SDK as a client).
- `google/jsonschema-go` is imported here, by `internal/shape` and by
  `mcptest`.
- Non-test code imports `internal/measure` and `internal/shape`, never
  `internal/wire`; tests build every well-formed request body with `wire`
  (malformed ones are written by hand).

## Expected flow

`app.MCP` → `NewHandler(logger, Info, tools)` → the SDK's stateless JSON
handler. `NewHandler` checks every tool and panics at startup on a mistake
(`checkTools`); each tool is registered through the SDK's low-level
`AddTool`, so this package owns validation and the result. `app` sends the
connector's requests past `TimeoutMW` (`skipConnector`): this package cuts and
buffers them itself, inside the reader place.

## The `Spec` rules

- `Name` matches `^[a-z][a-z0-9_]{0,63}$` and is unique; at most 64 tools.
- `Title` and `Description` are required.
- `Destructive` and `Idempotent` are set only without `ReadOnly`.
- `In` and `Out` are structs, and `In` must be describable by jsonschema-go
  (`app.MCP tool <name> In has no JSON schema: <err>`: no recursive types,
  `map[int]…`, `func` or `chan` fields).

## The `In` rules

`shape.Check` holds them (one copy, which startup and `mcptest.Heaviest` both
run; see internal/shape/CLAUDE.md). A `json` tag names a field and a
`jsonschema` tag describes it. A pointer field is optional (dropped from
`required` at every level). Unknown fields are refused at every level, and
arguments are validated before the handler runs, so a handler never sees a
bad shape. There are no length or range limits; a handler checks them.

The seven shape checks, each a startup panic where the schema and
encoding/json would read `In` differently:

1. an embedded field tagged with a name or `-`
   (`... In embeds <field> in <struct> with json tag "<tag>"`);
2. an embedded field that is not a struct or a pointer to one
   (`... In embeds <field> in <struct>, which is not a struct`);
3. the `string` option
   (`... In field <field> in <struct> has the json option string`);
4. two fields of one struct with one JSON name
   (`... In has two fields named <json> in <struct>: <field> and <field>`);
5. a field the two field lists disagree on, two messages
   (`... In field <field> in <struct> is hidden by a field with the same Go name`,
   `... In field <field> in <struct> is dropped by encoding/json`);
6. an embedded pointer to an unexported struct
   (`... In embeds *<type> in <struct>, which is unexported`);
7. a struct that decodes itself only through a promoted method
   (`... In embeds <field> in <struct>, which decodes itself with <method>`).

Each message starts `app.MCP tool <name>`; `<struct>` and `<type>` print as
`reflect.Type` prints them.

A type that decodes itself (it declares `UnmarshalJSON` or `UnmarshalText`
itself) is the app's. Inside a struct that decodes itself the walk makes no
shape check; it only drops pointer fields from `required`. A slice, array or
map type that decodes itself is still walked into. `mcptest.Heaviest` refuses
to write a value of such a type, where its rule would write one: a map key, a
slice's or map's element, or a required field, read through pointers and
arrays. It fails with
`mcptest: tool <name> In <path> holds <type>, which decodes itself; pass the bodies for it as given`,
and the app then passes that tool's bodies as `given`. An optional field of
such a type is left out of `Heaviest`'s bodies without a failure, so it is not
measured unless the app passes a body that fills it as `given`.

**Element sizes.** Each JSON value in the arguments can fill a whole element
of a slice or map: `{}` decodes into a whole struct element. Keep a slice's or
map's element small, and put optional parts behind a pointer field. A slice of
pointers does not help, since `{}` still makes a whole element. An app
measures its tools with `mcptest` before it deploys (pkg/mcp/mcptest/CLAUDE.md).

## The context

A handler gets the request's context, with the cut's deadline: `callDeadline`,
10 s, counted from when the request's reader place is taken. The SDK drops the
deadline in stateless JSON mode, so `serve` carries the request's context
under `requestContextKey{}` and the tool call derives from it. A handler must
return when `ctx` is done.

## Transport

Stateless with JSON responses, no `outputSchema`, and the SDK's DNS-rebinding
(localhost) check off: every connector needs a bearer token behind `pkg/auth`,
and a request for a foreign Host is answered like any other.

## Requests

`ServeHTTP`, in this order:

1. **Identity.** No `auth.FromContext` identity: `500` problem `internal`,
   detail `internal server error`, logged at Error as
   `mcp: request with no signed-in caller` with `request_id`. `app.MCP`
   always has sign-in in front, so only a hand-wired `NewHandler` can fail
   this, and it takes no reader place.
2. **A reader place:** 40 per instance, 8 per subject. Every request takes
   one, `initialize`, `ping` and `tools/list` included. None free: `503`
   problem `unavailable`, detail `connector busy`, header `Retry-After: 1`,
   before any of the body is read.
3. **The cut.** The rest runs inside `pkghttp.Buffered(callDeadline, log)`,
   on the goroutine `Buffered` starts (`serve`), into `Buffered`'s buffer.

`serve`, on that goroutine, in this order:

1. **The body,** read whole, at most 256 KiB (262,144 bytes). A declared
   `Content-Length` over that is refused unread; a chunked body stops at
   256 KiB + 1 byte. Either way: `413` problem `payload_too_large`, detail
   `request body too large`. Any other read failure is written as `400`
   problem `invalid`, detail `request body could not be read`, but a read
   that fails because the server's read timed out or the client went away
   has its context cancelled by net/http, so `Buffered` answers it as the
   cut (`504`).
2. **The scan** (`scan.go`): one pass that allocates nothing. Over 8,192 JSON
   values or deeper than 32 levels (objects and arrays), whatever the syntax:
   `413` problem `payload_too_large`, detail `request body too complex`. A
   byte other than whitespace after the first value (a message followed by
   `,,,` or by a second message): `400` problem `invalid`, detail
   `request body is not one JSON value`. A body under both caps that is not
   JSON passes; the SDK refuses it.
3. **Batches.** A body whose first byte other than whitespace is `[`: `400`
   problem `invalid`, detail `batches are not supported`.
4. If the cut has passed, nothing more is done. Otherwise the SDK gets the
   body, then the test hook `afterSDK` runs.

The SDK never sees a body refused at steps 1-3, and no tool call is logged
for it. The refusals that leave the body unread or read in part (no identity,
no place, the body read) set `Connection: close` (`refuse`); without it
net/http tries to discard up to 256 KiB of the unread body before it sends the
answer, so a slow sender would hold back its own `503`. In an app,
`pkghttp.BodyGrace` is outside this package's handler, and there the answer
waits up to 250 ms for the rest of the body with the header or without it.

The SDK then answers in plain text, not problem+json: `400` for a body that
is not JSON-RPC, an `Accept` without both `application/json` and
`text/event-stream`, or an unsupported `MCP-Protocol-Version`; `415` for a
`Content-Type` other than `application/json`. These are the transport's
answers, not this package's contract.

## Reader places and their two holds

- A place is taken in `ServeHTTP`, before `Buffered` runs, with two holds:
  `ServeHTTP`'s (dropped when it returns) and the goroutine's (dropped when
  `serve` returns). It is freed when both are dropped, so it covers the
  whole request: the body read, the SDK and the tool, and the answer's write.
- A body still being read at the cut, a client that does not read its
  answer, a handler that ignores `ctx`: each keeps its place. After a client
  disconnects mid-answer, the goroutine's hold can outlive `ServeHTTP`.
- `limits` deletes a subject's count at zero, so its maps do not grow with
  the number of subjects seen.

## The cut and the answer

- `Buffered` answers `504` problem `timeout`, detail `request timed out`, at
  `callDeadline`, and copies the buffered answer out otherwise. A context
  already done when the goroutine returns counts as the cut, so a body read
  that failed because its context was cancelled (the server's read timed out
  or the client went away) is answered `504` and its place freed. A read that
  fails with the context live, such as a malformed chunked body, keeps its
  `400 request body could not be read`.
- On a real server the `504` carries `Connection: close` (`closeOnTimeout`):
  otherwise net/http holds the answer back until a slow body ends.
- The cut answers the client; it does not stop the handler. The slot and the
  place stay held until the handler returns.
- A panic on `Buffered`'s goroutine outside the tool wrapper (a fault here or
  in the SDK) is `Buffered`'s: logged `panic before timeout` with a `500`
  problem `internal`, or `panic after timeout` (pkg/http/CLAUDE.md).
- `callDeadline` is a package variable; a test sets it (`withCallDeadline`,
  100 ms) and restores it. `afterSDK` is nil in production and written only
  by the package's `TestMain`, once, before `m.Run()`; a test never sets it,
  it registers a run (`newRun`) and tags its request with it.

## Running calls

- Only `tools/call` holds a slot: 32 per instance, 8 per subject.
  `initialize`, `ping` and `tools/list` never take one.
- The slot is taken after the arguments pass the schema and the decode into
  `In`, so an invalid call takes none, and is released when the handler
  returns, errors or panics, before the result is marshalled: it is held only
  while the handler runs, even past the cut.
- A full set of slots gives `connector busy, try again` (outcome `busy`,
  Info) and the handler does not run.

## Bounds

| Bound | Value |
|---|---|
| Connector request body | 256 KiB (262,144 bytes) |
| JSON values in a body | 8,192 |
| Nesting (objects and arrays) | 32 levels |
| Tool result JSON | 256 KiB |
| Running tool calls (slots) | 32 per instance, 8 per subject |
| Requests in progress (reader places) | 40 per instance, 8 per subject |
| The cut (`callDeadline`) | 10 s from the place being taken |
| Tools per endpoint | 64 |
| `mcp.Errorf` message | 1 KiB |
| Schema refusal text | 1 KiB |
| `error_types` | 8 types, 512 bytes |
| Stack in a panic line | 32 frames |
| Bearer token | 8 KiB |
| Key-set response | 64 KiB |
| Key fetches | 1 started per 10 s per instance |

The two 1 KiB cuts are on the text before the SDK escapes it for JSON: it
writes `<`, `>` and `&` as six bytes each, so the answer on the wire can reach
about 6 KiB.

The last three are `pkg/auth`'s. The counts are per handler, so per
instance; `limits` holds them under one mutex.

## Errors

- **Decode texts.** Arguments that fail to decode, into `any` before the
  schema check or into `In` after it, get a text this package writes
  (`decodeText`), never the decoder's own, which quotes the literal and
  names Go types: from a `*json.UnmarshalTypeError` on the chain,
  `invalid arguments: <path> must be <type>`, `<path>` its `Field` and
  `<type>` one of `an integer`, `a number`, `a string`, `a boolean`,
  `an array`, `an object`; `invalid arguments` when `Field` is empty (every
  decode into `any`) or the type has none; an `mcp.Errorf` on the chain
  (from an `In` field's own `UnmarshalJSON`) cut at 1 KiB; anything else
  `invalid arguments`. A schema refusal sends the validator's message, cut at
  1 KiB on a rune boundary. All are logged with outcome `invalid arguments`;
  no slot is taken.
- `mcp.Errorf` is for a mistake in the caller's request. Its text reaches
  Claude, cut at 1 KiB on a rune boundary. `%w` wraps, and a wrapped
  `Errorf` is found along the `Unwrap` tree (at most 64 errors are visited,
  so a self-wrapping error cannot hang a call), so only its own message is
  sent. A non-constant message goes through `"%s"`.
- Any other error, a failed marshal of `Out`, or a panic reaches Claude as
  `internal error`. A value returned beside an error is dropped. A result
  over 256 KiB is `result too large`.
- Panics in a call are recovered at exactly two sites: `decode` (into `any`,
  the schema check, into `In`) and `run` (the handler and the marshal of
  `Out`). Both answer `internal error` as a tool result and log `tool panic`;
  a panic outside them on `Buffered`'s goroutine is `Buffered`'s (above).

## Logs

- One line per call. `tool call`: `tool`, `subject`, `outcome`,
  `duration_ms` (int64) and `request_id`. `error_types` joins
  `outcome=error`. Outcomes: `ok`, `invalid arguments`, `busy`,
  `caller error` (Info); `error`, `result too large` (Error).
- A call that panicked logs one `tool panic` line in its place, never both:
  Error, the same five keys with `outcome` `panic`, then `panic_type` (`%T`)
  and `stack`.
- `error_types` and `panic_type` carry types only, and the stack carries
  function, file and line, no argument words. No line holds a token, header,
  argument, result, error text or panic value.
- An app that wants an error's text logs it in its own code, under its own
  rules.

## Tests

- They run behind `pkg/auth`'s middleware with `authtest` tokens
  (`newConnector`, `post`), and build bodies with `rpc` and `toolCall`, one-line
  calls of `wire`. Waits poll `limits.snapshot()` with `eventually`.
- Slow bodies and clients that do not read go through a real
  `httptest.NewServer` (`slowPost`, `nonReader`), since only a listener shows
  how net/http ends a read and holds an answer.
- No `t.Parallel`: `RequestHeap` runs in this package (B2 and M1), and while
  it runs every connector in the process is measured.
