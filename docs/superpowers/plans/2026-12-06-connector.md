# Connector Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An app declares tool sets in `main.go` with `app.MCP`, and the framework serves them to Claude as a stateless MCP endpoint behind sign-in. Input is validated, bodies, results and concurrency are bounded, and errors are masked. An app that declares tools without sign-in does not start.

**Architecture:** `pkg/mcp` hides go-sdk v1.8.0. `NewTool` records a typed handler with its `In` and `Out` types. `NewHandler` checks the tools, infers each input schema with jsonschema-go, and registers every tool through the SDK's low-level `Server.AddTool` behind one wrapper. The wrapper validates, takes a slot, runs the handler under `recover` with the request's context, masks errors, bounds the result and logs one line. In front of the SDK's stateless JSON handler, `pkg/mcp`'s own `ServeHTTP` refuses a request with no identity, takes a reader place, reads at most 256 KiB, and carries the request's context through to the tool. In `app/router.go`, `takeMCP` takes the `app.MCP` entry out of the routes slice before anything is built, and `mountConnector` runs the registration checks, injects the tool sets and adds `POST <path>` to the router, before `mount`.

**Tech Stack:** Go 1.25 (`go 1.25.0`, unchanged), `github.com/modelcontextprotocol/go-sdk` v1.8.0, `github.com/google/jsonschema-go` v0.4.3, gorilla/mux v1.8.1, `net/http/httptest`.

**Spec:** `docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md` §3 as merged on main at 3eeac61

The binding text is in these parts of the design:
- API contract: "Go surface", "Registration mistakes", **`takeMCP`**, **`mountConnector`**, "Routes", "Connector endpoint", "Running tool calls", "Bodies being read" and the connector's response table.
- Fit with existing features: the `app.NewApp`, `router.go`, `injectFields` and `pkg/http/apierror` rows, "Unchanged and relied on", "New".
- Scaling (bounds table, "Concurrency"), Infrastructure ("Libraries"), Security ("Logs and errors", "One caller's share", "DNS-rebinding check off"), Failure and rollback.
- How we'll know it works: "Test setup", M1–M16, R1, L2, A18, B1, C1. Decisions; "Left to the builder".

§1 and §2 are merged at 3eeac61. This plan uses `Handler()`, `mount`, `auth.FromContext` and `PublicPaths()` as they are. Tagging v0.6.0 and the recruiter bump (C2) wait on the owner and are not steps here.

## Global Constraints

- **Worktree:** `/home/user/sga-connector`, branch `claude/sleepy-babbage-yagb39-connector`, from origin/main 3eeac61. The controller commits this plan file before Task 1.
- **Do not change:**
  - the design file, and any plan file already on main;
  - any existing line of a test file on origin/main (C1). New functions in an existing test file are fine;
  - `mount(router *mux.Router, signIn auth.Service) http.Handler`, signature and body;
  - `main.go`, `config.yml`, `.basetobase/ci/local.yml` and `api/`. The design adds no `app.MCP` entry, config key or contract.
- **Modules.** Run `go get github.com/modelcontextprotocol/go-sdk@v1.8.0`, then `go mod tidy` once code imports it. `go list -m -versions` and `go mod download` reached it from this environment on 2026-12-06 (v1.8.0 sum `h1:KIvahhYqwtbeniWVPs3TcXEA7b8jEtwfBpOTAI+Urx4=`; v1.9.0 exists and is not taken). `go.mod` gains exactly these lines, and nothing else in it changes:
  - first block: `github.com/google/jsonschema-go v0.4.3`, `github.com/modelcontextprotocol/go-sdk v1.8.0`;
  - second block: `github.com/segmentio/asm v1.1.3 // indirect`, `github.com/segmentio/encoding v0.5.4 // indirect`, `github.com/yosida95/uritemplate/v3 v3.0.2 // indirect`.

  `golang-jwt/jwt/v5 v5.3.1` and `MicahParks/jwkset v0.11.4` are already required.
- **Imports.** Outside tests, only `pkg/mcp` imports `github.com/modelcontextprotocol/go-sdk/mcp` (alias `sdk`) and `github.com/google/jsonschema-go/jsonschema`. `pkg/mcp` may import `pkg/auth`, `pkg/http`, `pkg/http/apierror` and `pkg/logger`. `app` imports `pkg/mcp`.
- **SDK setup:**
  - `sdk.NewServer(&sdk.Implementation{Name: info.Name, Version: info.Version}, nil)`.
  - Every tool goes through the low-level `server.AddTool(*sdk.Tool, sdk.ToolHandler)`, so `pkg/mcp` owns validation, masking and the result.
  - `sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true, DisableLocalhostProtection: true})`.
  - No SDK logger, no `CrossOriginProtection`, no `outputSchema`.
- **The request's context.** A tool handler gets the request's context, with the 10 s deadline. The SDK does not pass it on. Checked against v1.8.0 here: in stateless JSON mode the tool's context keeps the request's values but loses its deadline and cancellation. A tool waiting on `ctx.Done()` behind a 100 ms request context was still waiting after 2 s, and `ServeHTTP` blocked until it returned. So `pkg/mcp` carries `r.Context()` to the tool.
- **Bounds:**
  - body and result JSON: 262,144 bytes (256 KiB) each;
  - slots: 32 per handler, 8 per subject. Reader places: 64 per handler, 8 per subject;
  - 64 tools; `mcp.Errorf` text 1,024 bytes; `error_types` 8 types and 512 bytes; stack 32 frames.
- **Annotations:**
  - Top-level `title` and `annotations.title` are `Spec.Title`. `readOnlyHint` is `Spec.ReadOnly`. `openWorldHint` is `false`.
  - With `ReadOnly` false, `destructiveHint` is `Spec.Destructive` and `idempotentHint` is `Spec.Idempotent`.
  - With `ReadOnly` true, `destructiveHint` is absent. v1.8.0 always writes `idempotentHint`, so it reads `false`.
- **Schema.** The input schema is `jsonschema.ForType` of `In`: structs refuse unknown fields at every level, a `json` tag names a field and a `jsonschema` tag describes it. jsonschema-go marks every field without `omitempty` required, pointers included, so `pkg/mcp` drops pointer fields from `required` at every level.
- **Exact text,** verbatim from the design unless marked *(plan)*:
  - Registration panics:
    - `app.MCP requires auth.NewService in the service list`
    - `app.MCP registered twice`
    - `app.MCP path <path> must start with /`, `app.MCP path <path> is a public path`, `app.MCP path <path> is already answered by a route on the router`
    - `app.MCP has no tool set`, `app.MCP Info.Name is empty`, `app.MCP Info.Version is empty`
    - `app.MCP tool set <type> is not a pointer to a struct` (`<type>` is `%T`)
    - `field <Name> of <Type> is unexported; injected fields must be exported` (`<Type>` printed as `injectFields` prints `controller.Type()` today)
    - `app.MCP tool name <name> does not match ^[a-z][a-z0-9_]{0,63}$`, `app.MCP tool name <name> is used twice`
    - `app.MCP tool <name> has an empty Title`, `app.MCP tool <name> has an empty Description`
    - `app.MCP tool <name> is ReadOnly and Destructive`, `app.MCP tool <name> is ReadOnly and Idempotent`
    - `app.MCP tool <name> has a nil handler`
    - `app.MCP has <n> tools; at most 64 are allowed`
    - `app.MCP tool <name> In is not a struct`, `app.MCP tool <name> Out is not a struct`
    - *(plan)* `app.MCP tool <name> In has no JSON schema: <err>`
  - Tool results with `isError: true`: `connector busy, try again`, `internal error`, `result too large`, the validator's message, or an `mcp.Errorf` message cut at 1,024 bytes.
  - HTTP:
    - `413` problem `payload_too_large`, detail `request body too large`;
    - `503` problem `unavailable`, detail `connector busy`, header `Retry-After: 1`;
    - `500` problem `internal`, detail `internal server error`, logged as `mcp: request with no signed-in caller`;
    - *(plan)* any other body-read failure: `400` problem `invalid`, detail `request body could not be read`.
  - Logs. One line per `tools/call` that reaches the wrapper, message `tool call` *(plan)*.
    - Keys: `tool`, `subject`, `outcome`, `duration_ms` (int64 ms) and `request_id` (`ctx.Value(pkghttp.RequestIDKey)`) *(plan)*. Then `error_types` for outcome `error`, and `panic_type` and `stack` for outcome `panic`.
    - Outcomes: `ok`, `invalid arguments`, `busy`, `caller error`, `error`, `panic`, `result too large` *(plan, except `caller error`)*.
    - `ok`, `invalid arguments`, `busy` and `caller error` are logged at Info, the rest at Error. No line holds a token, header, argument, result or error text.
- **`error_types`.** Take the `%T` names of at most the first 8 errors along `errors.Unwrap`, starting with the returned error, and join them with `, ` in walk order. When a 9th error exists, append `, ...`. Never call `Unwrap` past the 9th. If the value is over 512 bytes, cut it to its first 509 bytes, back off to a UTF-8 boundary, and append `...`.
- **Stack.** Take `runtime.Callers`, then `runtime.CallersFrames`, at most 32 frames, one per line as `<function> <file>:<line>`. Never use `runtime/debug.Stack`.
- **Names and lint.**
  - Test names start with the spec ID and an upper-case letter (`TestM10Slots`). Tests with no ID have no prefix. Receivers are `this` (staticcheck.conf disables ST1006).
  - A test fixture's unexported field is read somewhere (`_ = this.svc`), or staticcheck's U1000 fails CI.
  - A non-constant `mcp.Errorf` message goes through `"%s"`, or `go vet`'s printf check fails.
  - Package-level test counters are `atomic.Int32`, reset with `Store(0)`. Fixtures cannot hold counters, because `injectFields` fills every field.
- **Commit form.** Every commit is `git commit -F - <<'EOF'`, a subject line, a blank line, and these two trailer lines, exactly:
  ```
  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
  ```
- **CI** (.github/workflows/ci.yml):
  - job `verify`: `go build ./...`, `go vet ./...`, `test -z "$(gofmt -l $(git ls-files '*.go'))"`, `go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...`, `make check-api`, `go test ./... -count=1 -race`;
  - job `plugin`: `npx -y @anthropic-ai/claude-code@2.1.311 plugin validate . --strict`, and the same for `plugins/standard`.

## Review Focus

The design implies these five failure modes, but no M, R, L or A test names them. Most likely first:

1. **An `Out` that cannot be marshalled.** The response table lists this row, but no test covers it. For example, a `float64` field holding `NaN`. The caller must get `isError: true`, `internal error`, never a JSON-RPC protocol error. The log has outcome `error` and `error_types` `*json.UnsupportedValueError`. Test: Task 2, `TestOutMarshalFailure`.
2. **A handler that returns a value and an error.** `return out, err` is the common Go shape. The error's row applies: `mcp.Errorf` text, or `internal error`, with no `structuredContent` and the value never sent. Test: Task 2, `TestValueAndError`.
3. **A wrapped `mcp.Errorf`.** For `fmt.Errorf("lookup: %w", mcp.Errorf("trip not found"))`, the caller gets `trip not found`, the caller error's own message found with `errors.As`, and the log has `caller error`. The wrapper's text, which may quote internals, is never sent. Test: Task 2, `TestWrappedErrorf`.
4. **An `mcp.Errorf` message whose multi-byte character straddles byte 1,024.** The cut backs off to a rune boundary, so the text is valid UTF-8 of at most 1,024 bytes. Test: Task 2, `TestErrorfCutAtRuneBoundary`.
5. **An `In` jsonschema-go cannot describe,** such as a recursive struct, a `map[int]…` field, or a `func` or `chan` field. Startup must stop with a named panic, not the SDK's `missing input schema` and not a failure at request time. Test: Task 1, `TestNewHandlerInWithoutSchema`.

---

### Task 1: `pkg/mcp` — tools over the SDK (M1, M2, M3, M6, M9, M12)

Model tier: standard. Multi-file integration against a pinned SDK, whose calls Global Constraints already settles.

**Files:**
- Create:
  - `pkg/mcp/tool.go`: the types, `NewTool` and `inputSchema`;
  - `pkg/mcp/handler.go`: `NewHandler`, `checkTools`, `annotations` and `ServeHTTP`;
  - `pkg/mcp/call.go`: the tool wrapper;
  - `pkg/mcp/CLAUDE.md`.
- Test: `pkg/mcp/helpers_test.go`, `pkg/mcp/tools_test.go`, `pkg/mcp/transport_test.go`.
- Modify: `go.mod`, `go.sum`, and `docs/BEST_PRACTICES.md` §6 (its bullet list, `:397-410`).

**Interfaces:**
- Produces, exported (the design's Go surface):
  - `type Info struct{ Name, Version string }`
  - `type Spec struct { Name, Title, Description string; ReadOnly, Destructive, Idempotent bool }`
  - `type Tool struct { spec Spec; in, out reflect.Type; prepare func(args json.RawMessage) (func(ctx context.Context) (any, error), error) }`. `prepare` is nil when the handler is nil. Otherwise it decodes `args` into `In` with `encoding/json` (skipping the decode when `args` is empty) and returns a call that runs the handler and returns its `Out` as `any`.
  - `type ToolSet interface{ Tools() []Tool }`
  - `func NewTool[In, Out any](spec Spec, handler func(ctx context.Context, in In) (Out, error)) Tool`. It never panics.
  - `func NewHandler(logger logger.Logger, info Info, tools []Tool) http.Handler`. It returns a `*handler`.
- Produces, unexported:
  - `type handler struct { log logger.Logger; sdk http.Handler }`, with `func (this *handler) ServeHTTP(w http.ResponseWriter, r *http.Request)`.
  - `func checkTools(tools []Tool) []*jsonschema.Schema`. It panics at the first mistake, in this order:
    1. more than 64 tools;
    2. then, per tool in slice order: name pattern; name repeated; empty Title; empty Description; ReadOnly with Destructive; ReadOnly with Idempotent; nil handler; `In` not of kind struct; `Out` not of kind struct; no `In` schema.

    It returns each tool's input schema.
  - `func inputSchema(t reflect.Type) (*jsonschema.Schema, error)`.
  - `func annotations(spec Spec) *sdk.ToolAnnotations`.
  - `func (this *handler) toolHandler(tool Tool, resolved *jsonschema.Resolved) sdk.ToolHandler`.
  - `type requestContextKey struct{}`, and `func requestContext(ctx context.Context) context.Context`, which returns the carried request context, or `ctx` when there is none.
  - `func toolError(text string) *sdk.CallToolResult`: `IsError: true` and one `*sdk.TextContent`.
- Produces, test helpers in `pkg/mcp/helpers_test.go` (package `mcp`), used by Tasks 2–4:
  - `const testResource = "https://a.example/mcp"`.
  - `type logLine struct { level, msg string; kv map[string]any }`, and `recordingLogger` with Info, Warn, Error and Fatal methods under a mutex, plus:
    - `lines() []logLine`;
    - `find(msg string) []logLine`;
    - `text() string`: every level, message, key and `%v` value, one log line per text line.
  - `type connector struct { h http.Handler; inner *handler; iss *authtest.Issuer; log *recordingLogger }`.
  - `newConnector(t *testing.T, tools ...Tool) *connector`. `inner` is `NewHandler(log, Info{Name: "test", Version: "1.0.0"}, tools).(*handler)`, and `h` is `auth.NewService(iss.Config(testResource), logger.NewService()).Middleware()(inner)`.
  - `(this *connector) token(subject string) string`: an RS256 `iss.Token` of `iss.Claims(subject, testResource, time.Now())`.
  - `mcpRequest(token, body string) *http.Request`: `POST /mcp` with `Content-Type: application/json`, `Accept: application/json, text/event-stream`, and `Authorization: Bearer <token>` when the token is not empty.
  - `(this *connector) post(subject, body string) *httptest.ResponseRecorder`. An empty subject sends no token.
  - `rpc(method, params string) string` gives `{"jsonrpc":"2.0","id":1,"method":"<method>"}`, plus `"params":<params>` when `params` is not empty. `toolCall(name, args string) string` is `rpc("tools/call", …)`, with `"arguments":<args>` only when `args` is not empty.
  - `type callResult struct { IsError bool; Text string; Structured json.RawMessage; ErrCode int }`, and `decodeCall(t, w) callResult`. It requires `200` and reads `result.isError`, `result.content[0].text`, `result.structuredContent` and `error.code`.
  - `eventually(t *testing.T, what string, cond func() bool)`: polls every 1 ms for up to 2 s, then fails naming `what`.
  - Fixtures:
    - `echoIn{Text string `json:"text" jsonschema:"the text to echo"`; Count *int `json:"count"`; Nested nestedIn `json:"nested"`}`, with `nestedIn{Flag bool `json:"flag"`}`;
    - `echoOut{Text string `json:"text"`; Subject string `json:"subject"`}`;
    - `var echoRuns atomic.Int32`;
    - `echoTool() Tool`: `Spec{Name: "echo", Title: "Echo", Description: "Echoes the text back", ReadOnly: true}`. It adds 1 to `echoRuns` and returns the text and `auth.FromContext(ctx)`'s subject;
    - `writeNoteTool() Tool`: `Spec{Name: "write_note", Title: "Write note", Description: "Writes a note", Destructive: true, Idempotent: true}`, `In{Note string `json:"note"`}`, `Out{Saved bool `json:"saved"`}`.

- [ ] **Step 1: Write the helpers** listed above in `pkg/mcp/helpers_test.go`.

- [ ] **Step 2: Write the failing tests.**

  `tools_test.go`:
  - `TestM1ListTools`, with `newConnector(t, echoTool(), writeNoteTool())`:
    - `initialize` (params `{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}`) gives `200`, and `result.serverInfo` is `{"name":"test","version":"1.0.0"}`.
    - `ping` gives `200`, `result` `{}`.
    - `tools/list` gives `200`. `t.Log` the body. `result.tools`, decoded as `[]map[string]any`, deep-equals these two objects, in this order:
      - `{"name":"echo","title":"Echo","description":"Echoes the text back","annotations":{"title":"Echo","readOnlyHint":true,"idempotentHint":false,"openWorldHint":false},"inputSchema":{"type":"object","additionalProperties":false,"required":["text","nested"],"properties":{"text":{"type":"string","description":"the text to echo"},"count":{"type":["null","integer"]},"nested":{"type":"object","additionalProperties":false,"required":["flag"],"properties":{"flag":{"type":"boolean"}}}}}}`
      - `{"name":"write_note","title":"Write note","description":"Writes a note","annotations":{"title":"Write note","readOnlyHint":false,"destructiveHint":true,"idempotentHint":true,"openWorldHint":false},"inputSchema":{"type":"object","additionalProperties":false,"required":["note"],"properties":{"note":{"type":"string"}}}}`
  - `TestM2CallTool`. As `user-1`, `toolCall("echo", `{"text":"hi","nested":{"flag":true}}`)` gives `IsError` false, `Structured` decoding to `{"text":"hi","subject":"user-1"}`, and `Text` equal to `json.Marshal(echoOut{"hi", "user-1"})`. The same call with `"count":null`, and with `"count":3`, also succeeds.
  - `TestM3SchemaFailures`. With `echoRuns.Store(0)`, each of these gives `IsError` true with non-empty `Text`, and afterwards `echoRuns == 0`:
    - `text` missing;
    - `"text":5`;
    - an unknown top-level `"extra":1`;
    - an unknown `"extra":1` inside `nested`;
    - no `arguments`;
    - `"Text":"hi"` in place of `text`, which `encoding/json` alone would accept.
  - `TestM6ProtocolAnswers`:
    - `toolCall("nope", "{}")` gives `ErrCode == -32602`;
    - the body `not json-rpc` gives `400`;
    - `rpc("resources/list", "")` gives `result.resources`, an empty JSON array.
  - `TestM9HandlerSeesDeadline`:
    - A tool `wait` (`In`, `Out` empty structs) blocks on `<-ctx.Done()`, adds 1 to `waitReturned`, and returns.
    - Through `pkghttp.TimeoutMW(100 * time.Millisecond)(c.h)`, `toolCall("wait", "{}")` gives `504`, problem code `timeout`.
    - Then `eventually` `waitReturned == 1`.
  - `TestNewHandlerPanics`: one subtest per row. Each calls `NewHandler(logger.NewService(), Info{"test", "1.0.0"}, tools)`, and the recovered value equals the string exactly.

    | tools | panic |
    |---|---|
    | 65 valid tools `t0`…`t64` | `app.MCP has 65 tools; at most 64 are allowed` |
    | name `Bad-Name` | `app.MCP tool name Bad-Name does not match ^[a-z][a-z0-9_]{0,63}$` |
    | a 65-byte name `a`+64×`b` | that message, for that name |
    | `echo` twice | `app.MCP tool name echo is used twice` |
    | empty Title / empty Description | `app.MCP tool echo has an empty Title` / `… has an empty Description` |
    | ReadOnly+Destructive / ReadOnly+Idempotent | `app.MCP tool echo is ReadOnly and Destructive` / `… is ReadOnly and Idempotent` |
    | `NewTool[echoIn, echoOut](spec, nil)` | `app.MCP tool echo has a nil handler` |
    | `In` `string` / `In` `*echoIn` / `Out` `string` | `app.MCP tool echo In is not a struct` (twice) / `app.MCP tool echo Out is not a struct` |

    Controls: 64 valid tools, and a 64-byte name, build without a panic.
  - `TestNewHandlerInWithoutSchema` (Review Focus 5). `type treeIn struct{ Children []treeIn `json:"children"` }` as a tool named `tree` panics with a string that starts `app.MCP tool tree In has no JSON schema: `.

  `transport_test.go`, `TestM12RealListener`. `srv := httptest.NewServer(c.h)`. Each request is a `ping` from `user-1` built by `mcpRequest`, then changed as listed:
  - `Accept` removed: `400`.
  - `Content-Type: text/plain`: `415`.
  - `MCP-Protocol-Version: 1999-01-01`: `400`. With `2025-11-25`: `200`.
  - `req.Host = "thetraveler.example.com"`: `200`. The control is the same request to `httptest.NewServer` of an SDK handler built with `Stateless` and `JSONResponse` but not `DisableLocalhostProtection`, and it gets `403`.
  - `Origin: https://claude.ai`: `200`.
  - Unchanged: `200`, `Content-Type: application/json`, and no `Mcp-Session-Id` header.

- [ ] **Step 3: Run the tests and confirm they fail.**

  Run: `go test ./pkg/mcp -count=1`

  Expected: FAIL to build, with `no required module provides package github.com/modelcontextprotocol/go-sdk/mcp` or `undefined: NewTool`.

- [ ] **Step 4: Add the SDK.** Run `go get github.com/modelcontextprotocol/go-sdk@v1.8.0`.

- [ ] **Step 5: Implement**, using the signatures under Interfaces.
  - `inputSchema`:
    - Start from `jsonschema.ForType(t, nil)`.
    - Walk the Go type beside the schema. Follow struct fields as jsonschema-go does: `reflect.VisibleFields`, exported, the JSON name from the `json` tag, `-` skipped. Go through pointers, slices, arrays and map values. Remove each pointer-typed field's name from that level's `Required`, and set `Required` to nil when it is empty.
  - `checkTools`. A failed `inputSchema` or `Resolve(nil)` gives the *(plan)* message with the error's text.
  - `NewHandler`:
    - Calls `checkTools`.
    - Builds the server, and for each tool calls `server.AddTool(&sdk.Tool{Name, Title, Description, InputSchema: schema, Annotations: annotations(spec)}, this.toolHandler(tool, resolved))`.
    - Builds the streamable handler with the options in Global Constraints.
  - `ServeHTTP` calls `this.sdk.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestContextKey{}, r.Context())))`.
  - `toolHandler`'s closure:
    1. `args := req.Params.Arguments`, with an empty value read as `{}`.
    2. Decode `args` into `any` and run `resolved.Validate(&v)`. On failure, return `toolError(err.Error())`.
    3. `call, err := tool.prepare(args)`. On failure, return `toolError(err.Error())`.
    4. `callCtx, cancel := context.WithCancel(requestContext(ctx))`. `defer cancel()`. `defer context.AfterFunc(ctx, cancel)()`.
    5. `out, err := call(callCtx)`. On `err`, return `toolError("internal error")`; Task 2 refines this.
    6. `b, _ := json.Marshal(out)`. Return `&sdk.CallToolResult{StructuredContent: json.RawMessage(b), Content: []sdk.Content{&sdk.TextContent{Text: string(b)}}}`.

- [ ] **Step 6: Tidy.**

  Run `go mod tidy`, then `git diff go.mod`.

  Expected: exactly the five added lines in Global Constraints.

- [ ] **Step 7: Run the tests and confirm they pass.**

  Run: `go test ./pkg/mcp -count=1 -race && go build ./... && go vet ./pkg/mcp`

  Expected: PASS.

- [ ] **Step 8: Write the docs.**
  - `pkg/mcp/CLAUDE.md`, created. It says:
    - **Expected flow:** `app.MCP` → `NewHandler` → the SDK's stateless JSON handler.
    - **The `Spec` rules:** the name pattern, `Title` and `Description` required, and `Destructive`/`Idempotent` only without `ReadOnly`.
    - **The schema rules:** a `json` tag names a field, a `jsonschema` tag describes it, a pointer field is optional, and unknown fields are refused at every level. There are no length or range limits, so a handler checks them.
    - **The context:** a handler gets the request's context with its 10 s deadline, which `pkg/mcp` carries because the SDK drops it, and must return when it is done.
    - **Transport:** stateless with JSON responses, no `outputSchema`, and the DNS-rebinding check off. Say why it is off: every connector needs a bearer token.
    - **Tests:** they run behind `pkg/auth`'s middleware with `authtest` tokens.
  - `docs/BEST_PRACTICES.md` §6 gains a bullet: "`modelcontextprotocol/go-sdk` and `google/jsonschema-go` → `pkg/mcp` — `NewTool`, `NewHandler`, `Errorf`; app code never imports the SDK."

- [ ] **Step 9: Commit.**

  ```bash
  git add go.mod go.sum pkg/mcp docs/BEST_PRACTICES.md
  git commit -F - <<'EOF'
  mcp: serve declared tools over the SDK's stateless handler

  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
  EOF
  ```

### Task 2: `pkg/mcp` — masked errors, panics and the call log (M4, M5, M8 result)

Model tier: standard. The algorithms are fixed in Global Constraints. The work is one wrapper and its helpers.

**Files:**
- Create: `pkg/mcp/errors.go`.
- Modify: `pkg/mcp/call.go`.
- Test: `pkg/mcp/errors_test.go`.
- Docs: `pkg/mcp/CLAUDE.md`.

**Interfaces:**
- Consumes: `toolHandler`, `toolError`, `requestContext` and the test helpers (Task 1).
- Produces:
  - `func Errorf(format string, args ...any) error` returns `&callerError{err: fmt.Errorf(format, args...)}`, so `%w` wraps.
  - `type callerError struct{ err error }` with `Error()` (the inner text) and `Unwrap()`.
  - `func cut(s string, max int) string`: the longest prefix of at most `max` bytes that ends on a rune boundary.
  - `func errorTypes(err error) string` and `func panicStack() string`, as Global Constraints states.
  - `func (this *handler) logCall(ctx context.Context, tool, subject, outcome string, start time.Time, extra ...any)`.

- [ ] **Step 1: Write the failing tests** in `errors_test.go`. Each tool is a named package function, so its name shows in a stack. Each test reads `c.log.find("tool call")`.
  - `TestM4CallerAndHandlerErrors`:
    - `Errorf("trip not found")` gives `Text` `trip not found`, and the log line has outcome `caller error`.
    - `Errorf("%s", m)`, where `m` is `M4CALLER` padded with `x` to 1,500 bytes, gives `Text == m[:1024]`. `c.log.text()` has no `M4CALLER`.
    - `errors.New` of `M4INTERNAL` padded to 2,000 bytes gives `Text` `internal error`, outcome `error` and `error_types` `*errors.errorString`. The log has no `M4INTERNAL`.
    - `fmt.Errorf("x: %w", io.EOF)` gives `error_types` `*fmt.wrapError, *errors.errorString`.
  - `TestM5Panics`. Four tools panic:
    - `panic("MARKER-q7z1")`;
    - `panic(errors.New("MARKER-q7z1"))`;
    - `panic(nil)`;
    - `[]int{1, 2, 3}[in.Index]`, called with `{"index":987654}`.

    Each gives `Text` `internal error`, and the next `echo` call succeeds. The log line has `tool`, outcome `panic` and `panic_type` exactly `string`, `*errors.errorString`, `*runtime.PanicNilError` and `runtime.boundsError`. Its `stack` is non-empty, every line matches `^.+ .+:\d+$`, and it contains the panicking function's name. `c.log.text()` contains none of `MARKER-q7z1`, `987654`, `f1206` or `0xf1206`.
  - `TestM8ResultSize`. Tool `big`, `In{N int}`, `Out{Data string `json:"data"`}`, returns `N` bytes of `a`. With `N` = 262,133, `Structured` is exactly 262,144 bytes. With `N` = 262,134, it gives `Text` `result too large`.
  - `TestToolCallLogLine`. Through `pkghttp.RequestID(c.h)` with `X-Request-Id: req-1`, an `echo` call logs one `tool call` line with exactly these keys: `tool` `echo`, `subject` `user-1`, `outcome` `ok`, `duration_ms` an `int64`, and `request_id` `req-1`.
  - `TestErrorTypesBounds`, on `errorTypes` directly:
    - A 1,000-deep `fmt.Errorf("w: %w", …)` chain gives eight `*fmt.wrapError` joined by `, `, then `, ...`.
    - A `*selfError` whose `Unwrap` returns itself gives eight `*mcp.selfError`, then `, ...`, and returns.
    - `errors.Join(a, b)` gives `*errors.joinError`.
    - Eight chained errors of one ASCII type whose `%T` name is over 64 bytes give a value of exactly 512 bytes ending `...`.
    - The same with a type whose name is non-ASCII (for example `ошибкаСОченьДлиннымИменемТипа…`) gives valid UTF-8 of at most 512 bytes, ending `...`.
  - `TestPanicStackDepth`. A panic raised 40 recursive calls deep logs a `stack` of exactly 32 lines.
  - Review Focus:
    - `TestOutMarshalFailure`. `Out{V float64}` holding `math.NaN()` gives `IsError`, `internal error`, no `structuredContent`, outcome `error` and `error_types` `*json.UnsupportedValueError`.
    - `TestValueAndError`. `(Out{"RFRESULT"}, Errorf("bad input"))` gives `Text` `bad input`. `(Out{"RFRESULT"}, errors.New("x"))` gives `internal error`. Neither response body contains `RFRESULT`.
    - `TestWrappedErrorf`. `fmt.Errorf("lookup RFINNER: %w", Errorf("trip not found"))` gives `Text` exactly `trip not found` and outcome `caller error`.
    - `TestErrorfCutAtRuneBoundary`. `Errorf("%s", strings.Repeat("a", 1023)+"é"+strings.Repeat("b", 100))` gives `Text == strings.Repeat("a", 1023)`, which is valid UTF-8.

- [ ] **Step 2: Run the tests and confirm they fail.**

  Run: `go test ./pkg/mcp -run 'TestM4|TestM5|TestM8|TestToolCallLogLine|TestErrorTypes|TestPanicStack|TestOutMarshal|TestValueAndError|TestWrappedErrorf|TestErrorfCut' -count=1`

  Expected: FAIL to build, with `undefined: Errorf` and `undefined: errorTypes`.

- [ ] **Step 3: Implement** `errors.go`, then extend the wrapper's steps 5 and 6:
  - One deferred `recover` covers the handler call and the marshal of its `Out`. A recovered value gives outcome `panic`, with `panic_type` `fmt.Sprintf("%T", v)` and `stack` `panicStack()`, and `toolError("internal error")`.
  - A non-nil `err` ignores `out`:
    - when `errors.As(err, &ce)` finds a `*callerError`, return `toolError(cut(ce.Error(), 1024))`, outcome `caller error`;
    - otherwise return `internal error`, outcome `error`, with `error_types`.
  - A marshal error gives `internal error`, outcome `error`, with `error_types` of the marshal error.
  - `len(b) > 262144` gives `toolError("result too large")`, outcome `result too large`.
  - Every path through the closure, schema failure included (`invalid arguments`), calls `logCall` once. `subject` comes from `auth.FromContext(requestContext(ctx))`, and `request_id` from the same context.

- [ ] **Step 4: Run the tests and confirm they pass.**

  Run: `go test ./pkg/mcp -count=1 -race`

  Expected: PASS, Task 1's tests included.

- [ ] **Step 5: Write the docs.** `pkg/mcp/CLAUDE.md` gains "Errors and logs":
  - `mcp.Errorf` is for a mistake in the caller's request. Its text reaches Claude, cut at 1 KiB.
  - Any other error, a failed marshal, or a panic reaches Claude as `internal error`.
  - The log line's keys and outcomes.
  - `error_types` and `panic_type` carry types only, and the stack carries no argument words.
  - An app that wants an error's text logs it in its own code, under its own rules.

- [ ] **Step 6: Commit.**

  ```bash
  git add pkg/mcp
  git commit -F - <<'EOF'
  mcp: mask tool errors and panics, bound the result, log each call

  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
  EOF
  ```

### Task 3: `pkg/mcp` — running-call slots (M3 slots, M5 slots, M10, M11, M13)

Model tier: standard. The code is a mutex-guarded counter. The work is in concurrent tests, whose sequences are spelled out below.

**Files:**
- Create: `pkg/mcp/limits.go`.
- Modify: `pkg/mcp/handler.go` (`handler` gains `limits *limits`, set by `NewHandler`) and `pkg/mcp/call.go`.
- Test: `pkg/mcp/slots_test.go`.
- Docs: `pkg/mcp/CLAUDE.md`.

**Interfaces:**
- Consumes: the wrapper and `logCall` (Task 2).
- Produces:
  - `type limits struct { mu sync.Mutex; slots int; slotsBy map[string]int; readers int; readersBy map[string]int }` and `func newLimits() *limits`.
  - `func (this *limits) takeSlot(subject string) bool`. It is false when 32 slots are held or `subject` holds 8.
  - `func (this *limits) releaseSlot(subject string)`. It deletes the subject's entry at zero.
  - `func (this *limits) snapshot() (slots int, slotsBy map[string]int, readers int, readersBy map[string]int)`. It returns copies.

- [ ] **Step 1: Write the failing tests** in `slots_test.go`.

  Tools:
  - `block` ignores its context and waits on the package channel `release`, which each test makes fresh;
  - `echo`;
  - `fail` returns `errors.New("x")`;
  - `boom` panics.

  `startBlocked(c, subject, n)` starts `n` `block` calls in goroutines, sending each recorder on a channel, then waits with `eventually` until `snapshot().slotsBy[subject] == n`.
  - `TestM10Slots`:
    1. A starts 8 blocked calls. A's 9th `echo` gives `Text` `connector busy, try again`, and `echoRuns` does not move.
    2. B's `echo` succeeds.
    3. B, C and D start 8 blocked calls each, so `slots == 32`. E's `echo` is `connector busy, try again`.
    4. While all 32 are held, `initialize`, `ping` and `tools/list` from E each give `200`.
    5. `release <- struct{}{}` frees one call. Wait for `slots == 31`. E's `echo` succeeds.
    6. `close(release)`. Run `fail` and `boom` once each. Then `slots == 0`, and `slotsBy` and `readersBy` are empty.
  - `TestM3SchemaFailureTakesNoSlot`. With A's 8 slots blocked, A's `echo` with `text` missing gives the validator's message, not `connector busy, try again`, and `slotsBy["A"]` stays 8.
  - `TestM5PanicsReleaseSlots`. After Task 2's four M5 panics and `fail`, `slots == 0` and `slotsBy` is empty.
  - `TestM11SlotOutlivesCut`. Through `pkghttp.TimeoutMW(100 * time.Millisecond)(c.h)`:
    - A's 8 `block` calls each get `504`.
    - `slotsBy["A"]` is still 8, and A's next `echo` is `connector busy, try again`.
    - `close(release)`. Then `eventually` `slots == 0`, and A's `echo` succeeds.
  - `TestM13Concurrent`. Under `-race`, `echo` returns after `time.Sleep(20 * time.Millisecond)` and counts its runs.
    - 30 concurrent calls, 3 from each of 10 subjects, all return the handler's output.
    - Then 50, 5 from each of 10 subjects, each return the output or `connector busy, try again`. The run count equals the number of outputs.

- [ ] **Step 2: Run the tests and confirm they fail.**

  Run: `go test ./pkg/mcp -run 'TestM10Slots|TestM3SchemaFailureTakesNoSlot|TestM5PanicsReleaseSlots|TestM11|TestM13' -count=1`

  Expected: FAIL to build, with `c.inner.limits undefined`.

- [ ] **Step 3: Implement.**
  - The wrapper takes the slot after the arguments pass the schema and `prepare`, and before the call. Without one, it returns `toolError("connector busy, try again")`, with outcome `busy`.
  - The release is deferred right around the handler call, so it runs when the handler returns, errors or panics, and before the marshal.
  - `initialize`, `ping` and `tools/list` never reach the wrapper.

- [ ] **Step 4: Run the tests and confirm they pass.**

  Run: `go test ./pkg/mcp -count=1 -race`

  Expected: PASS.

- [ ] **Step 5: Write the docs.** `pkg/mcp/CLAUDE.md` gains "Running calls":
  - Only `tools/call` holds a slot: 32 per handler, 8 per subject.
  - A slot is held until the handler returns, even past the 10 s cut.
  - A full set of slots gives `connector busy, try again`.
  - A subject's count is deleted at zero.

- [ ] **Step 6: Commit.**

  ```bash
  git add pkg/mcp
  git commit -F - <<'EOF'
  mcp: running tool calls hold a slot, 32 per instance and 8 per subject

  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
  EOF
  ```

### Task 4: `pkg/mcp` — the request front: identity, reader places, body cap (M8 body, M10 no identity, M16, B1)

Model tier: most capable. Slow-body tests over real listeners depend on how `net/http` ends a body read: timeouts, disconnects and the response cut. The tests must prove where each place is freed.

**Files:**
- Modify:
  - `pkg/http/apierror/apierror.go`: add `TooLarge`;
  - `pkg/mcp/handler.go`: `ServeHTTP`;
  - `pkg/mcp/limits.go`: add the reader half.
- Test:
  - `pkg/http/apierror/apierror_test.go`: a new function;
  - `pkg/mcp/front_test.go`, `pkg/mcp/bench_test.go`.
- Docs: `pkg/mcp/CLAUDE.md`, `pkg/http/CLAUDE.md`.

**Interfaces:**
- Consumes: `limits`, `snapshot` (Task 3), and `apierror.Internal`, `Unavailable` and `Invalid`.
- Produces:
  - `func TooLarge(detail string) *Error` in `apierror`: `{Status: 413, Code: "payload_too_large", Detail: detail}`.
  - `func (this *limits) takeReader(subject string) bool`. It is false when 64 places are held or `subject` holds 8.
  - `func (this *limits) releaseReader(subject string)`.

- [ ] **Step 1: Write the failing tests.**
  - `apierror_test.go`, `TestTooLarge`: `TooLarge("x")` is `{413, "payload_too_large", "x"}`. Written, it gives `413` with `"code":"payload_too_large"`.
  - `front_test.go`:
    - `TestM8BodySize`. A `tools/call` of `echo`, its `text` padded so the body is exactly 262,144 bytes, gives `200` and `IsError` false. One byte more gives `413`, problem code `payload_too_large`, detail `request body too large`. Run both sizes twice: once with `Content-Length`, once with `req.ContentLength = -1` (chunked).
    - `TestM10NoIdentity`. `NewHandler` served directly, with no sign-in in front, answers a `ping` with `500`, problem `internal`, detail `internal server error`. The log has exactly one `mcp: request with no signed-in caller` line, and `readers` stayed 0.
    - `TestM16ReaderPlaces`:
      - Setup:
        - Slow requests go to `httptest.NewServer(c.h)`. `slowPost(t, srv, subject) (w *io.PipeWriter, resp <-chan *http.Response)` sends a chunked body from an `io.Pipe`, and `t.Cleanup` closes every writer.
        - Waits use `eventually` on `snapshot()`.
      - Subtests:
        - `per subject`. A holds 8 slow requests (`readersBy["A"] == 8`). A's 9th gets `503`, code `unavailable`, detail `connector busy`, `Retry-After: 1`, before any of its body is sent. B's complete `ping` gets `200`.
        - `per instance`. Subjects `s1`…`s8` hold 8 each (`readers == 64`). `s9`'s request gets `503`. One writer gets a complete `ping` body and is closed, and that request gets `200`. Then `s9`'s next request is read and gets `200`.
        - `freed however the read ends`. Afterwards `readers == 0` and `readersBy` is empty, for each of:
          - a 262,145-byte body (`413`);
          - a writer closed with `CloseWithError` mid-body;
          - a body stalled past a 100 ms read timeout (`httptest.NewUnstartedServer`, `Config.ReadTimeout = 100 * time.Millisecond`);
          - the body `not json-rpc` (`400`);
          - `initialize`, `ping` and `tools/list`.
        - `held past the cut`. Use `pkghttp.TimeoutMW(100 * time.Millisecond)(c.h)` with an `httptest.NewRecorder` request whose body is a pipe. Serving it gives `504`, and `readersBy["A"]` is still 1. After `w.Close()`, `eventually` `readers == 0`. A recorder is used because a real server closes the body when its handler returns.
        - `no identity takes no place`. `NewHandler` served directly, with a slow body: `500`, and `readers` never leaves 0.
  - `bench_test.go`, `BenchmarkToolCall`. Sub-benchmarks `RS256` and `ES256`. Each signs one token outside the loop, then posts an `echo` `tools/call` through `newConnector`'s `h` into an `httptest.NewRecorder` every iteration, and fails on a status other than `200`. It calls `b.ReportAllocs()`.

- [ ] **Step 2: Run the tests and confirm they fail.**

  Run: `go test ./pkg/http/apierror ./pkg/mcp -run 'TestTooLarge|TestM8Body|TestM10NoIdentity|TestM16' -count=1`

  Expected: FAIL to build, with `undefined: TooLarge` and `undefined: takeReader`.

- [ ] **Step 3: Implement `ServeHTTP`'s front,** in this order:
  1. If `auth.FromContext(r.Context())` is not ok, log Error `mcp: request with no signed-in caller` with `request_id`, write `apierror.Internal("internal server error")`, and return.
  2. If `takeReader(subject)` fails, set `Retry-After: 1`, write `apierror.Unavailable("connector busy")`, and return.
  3. Read inside a function that defers `releaseReader`, so the place is freed when the read ends, however it ends:
     - a declared `Content-Length` over 262,144 gives the `413` without reading;
     - otherwise read `io.ReadAll(http.MaxBytesReader(w, r.Body, 262144))`. An `*http.MaxBytesError` gives `apierror.TooLarge("request body too large")`, and any other error the `400` *(plan)*.
  4. Set `r.Body = io.NopCloser(bytes.NewReader(body))` and `r.ContentLength = int64(len(body))`. Carry the context as in Task 1, and call the SDK.

- [ ] **Step 4: Run the tests and confirm they pass.**

  Run: `go test ./pkg/http/... ./pkg/mcp -count=1 -race && go test ./pkg/mcp -run '^$' -bench '^BenchmarkToolCall$' -benchmem -count=1`

  Expected:
  - PASS, with every test from Tasks 1–3;
  - two benchmark lines, `BenchmarkToolCall/RS256` and `BenchmarkToolCall/ES256`.

- [ ] **Step 5: Write the docs.**
  - `pkg/mcp/CLAUDE.md` gains "Requests":
    - the identity check (only a hand-wired `NewHandler` can fail it);
    - reader places: 64 per handler, 8 per subject, held from the token check until the read ends;
    - the 256 KiB cap;
    - the HTTP answers, and the SDK's plain-text `400` and `415`.
  - `pkg/mcp/CLAUDE.md` also gains the design's bounds table.
  - `pkg/http/CLAUDE.md` names `apierror.TooLarge` beside `Unavailable`.

- [ ] **Step 6: Commit.**

  ```bash
  git add pkg/http/apierror pkg/http/CLAUDE.md pkg/mcp
  git commit -F - <<'EOF'
  mcp: refuse callers with no identity, cap bodies, bound readers per subject

  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
  EOF
  ```

### Task 5: `app` — the `app.MCP` entry, `takeMCP`, `mountConnector` and the named `injectFields` panic (R1, M7, M14, M15, A18, L2)

Model tier: most capable. Router semantics (the clash probe's two arms and its documented limit), every registration panic, end-to-end proofs through `Handler()` and four docs.

**Files:**
- Modify:
  - `app/router.go`: `injectFields` (`:51-83`); add `mcpRoute`, `MCP`, `takeMCP` and `mountConnector`;
  - `app/app.go` (`NewApp`, `:35-88`).
- Test:
  - `app/router_test.go`: a new function;
  - create `app/connector_test.go`.
- Docs:
  - `app/CLAUDE.md`;
  - create `app/tool/CLAUDE.md`;
  - `CLAUDE.md`;
  - `docs/BEST_PRACTICES.md` §1, §5 and §9.

**Interfaces:**
- Consumes: `mcp.Info`, `mcp.Spec`, `mcp.Tool`, `mcp.ToolSet`, `mcp.NewTool`, `mcp.NewHandler` (Tasks 1–4), `auth.Service.PublicPaths()`, and the `app` test helpers in `signin_test.go` and `dispatch_test.go`:
  - `do`, `bearer`, `validToken`, `problemCode`, `expectStatus`, `wellKnown`;
  - `a16Resource`, `hit`, `appHits`, `getHitController`, `specMount`, `want405`, `specCtrl`.
- Produces:
  - `type mcpRoute struct { path string; info mcp.Info; toolSets []mcp.ToolSet }`
  - `func MCP(path string, info mcp.Info, toolSets ...mcp.ToolSet) interface{}`. It returns a `mcpRoute` value and checks nothing.
  - `func takeMCP(routes []interface{}) (*mcpRoute, []interface{})`. It returns a new slice without the entry, in order. A second entry panics `app.MCP registered twice`.
  - `func mountConnector(router *mux.Router, entry *mcpRoute, signIn auth.Service, log logger.Logger, singletons map[reflect.Type]reflect.Value)`.
- Test helpers, in `connector_test.go`:
  - `kvLogger`, recording level, message and a key/value map, with `find(msg)` and `text()` (as in Task 1);
  - `buildConnectorApp(t, iss, routes []interface{}, services ...interface{}) (http.Handler, *kvLogger)`. It is `buildAppWithServices` with resource `a16Resource` and the `kvLogger`;
  - `mcpPost(h, target, body, token string) *httptest.ResponseRecorder`, which sets the two MCP headers.

- [ ] **Step 1: Write the R1 test** in `app/router_test.go`: `TestR1UnexportedFieldPanics`. Use `type hiddenFieldController struct{ http.Controller; svc alpha }` with a `GET` that reads `_ = this.svc`. `newRouter` with `alpha` provided panics with exactly `field svc of app.hiddenFieldController is unexported; injected fields must be exported`.

- [ ] **Step 2: Write the connector tests** in `app/connector_test.go`.

  Fixtures:
  - `var testInfo = mcp.Info{Name: "test-connector", Version: "1.0.0"}` and `var toolHits atomic.Int32`;
  - `whoamiTools{ Log logger.Logger }`, whose pointer `Tools()` returns the `whoami` tool. Its spec is ReadOnly, Title `Who am I`, Description `Returns the caller's subject`. It takes `In struct{}`, adds 1 to `toolHits`, and returns `{"subject": auth.FromContext(ctx).Subject}`;
  - `valueTools` (value-receiver `Tools`);
  - `hiddenTools{ svc alpha }` and `exportedTools{ Svc alpha }`, which return `whoami`;
  - `caseToolSet{}`, whose `Tools()` returns the package variable `caseTools`.

  `TestTakeMCP`:
  - a slice with no entry comes back equal, with a nil entry;
  - an entry between `"/a", ctrl` and a `Spec` comes back as the entry, and the other three elements stay in order.

  `TestM14RegistrationPanics`, one subtest per row. Every row uses `auth.NewService` and the path `/mcp` unless stated. The panic equals the message exactly, and the "fixed" app starts.

  | Mistake | Registration | Panic | Fixed |
  |---|---|---|---|
  | no sign-in | `MCP("/mcp", testInfo, &whoamiTools{})`, no `auth.NewService` | `app.MCP requires auth.NewService in the service list` | add `auth.NewService` |
  | second entry | entries at `/mcp` and `/mcp2` | `app.MCP registered twice` | one entry |
  | no `/` | path `mcp` | `app.MCP path mcp must start with /` | `/mcp` |
  | public path (3 rows) | `/health`, `wellKnown`, `wellKnown+"/v1/mcp"` | `app.MCP path <that path> is a public path` | `/mcp` |
  | clash, `app.Spec` | `specMount(r.HandleFunc("/mcp", hit).Methods("POST"))` | `app.MCP path /mcp is already answered by a route on the router` | route on `/other` |
  | clash, `GET` pair | `"/mcp", &getHitController{}` | same | `"/other", …` |
  | clash, nil 405 handler | `specMount`: `r.MethodNotAllowedHandler = nil; r.HandleFunc("/mcp", hit).Methods("GET")` | same | route on `/other` |
  | no tool set | `MCP("/mcp", testInfo)` | `app.MCP has no tool set` | `&whoamiTools{}` |
  | empty Name / Version | `mcp.Info{Version: "1.0.0"}` / `mcp.Info{Name: "test-connector"}` | `app.MCP Info.Name is empty` / `app.MCP Info.Version is empty` | `testInfo` |
  | struct value | `valueTools{}` | `app.MCP tool set app.valueTools is not a pointer to a struct` | `&valueTools{}` |
  | typed nil | `(*whoamiTools)(nil)` | `app.MCP tool set *app.whoamiTools is not a pointer to a struct` | `&whoamiTools{}` |
  | unexported field | `&hiddenTools{}`, `func() alpha { return &alphaImpl{} }` registered | `field svc of app.hiddenTools is unexported; injected fields must be exported` | `&exportedTools{}`; its `Svc` is non-nil after start |
  | bad name | `caseTools` = one tool `Bad-Name` | `app.MCP tool name Bad-Name does not match ^[a-z][a-z0-9_]{0,63}$` | `bad_name` |
  | used twice | two `&caseToolSet{}`, `caseTools` = one `echo` | `app.MCP tool name echo is used twice` | one set |
  | Title / Description / ReadOnly+Destructive / ReadOnly+Idempotent / nil handler / 65 tools / `In` `string` / `Out` `string` | `caseTools` as in Task 1's table | Task 1's messages, word for word | the valid tool, or 64 tools |

  `TestM14ClashCheckLimit`:
  - Registration: `specMount(r.HandleFunc("/mcp", hit).Methods("POST").Host("a.example"))` beside `MCP("/mcp", testInfo, &whoamiTools{})`. The app starts.
  - With a valid token, `mcpPost` to `http://a.example/mcp` gives `200` and `appHits == 1`. A `whoami` `tools/call` to `/mcp` gives `200` and `toolHits == 1`.

  `TestM15ConnectorEndToEnd`, with routes `"/pair", &pairController{}` and `MCP("/mcp", testInfo, tools)`, where `tools := &whoamiTools{}`:
  - No token: `401`, code `unauthorized`, detail `authentication required`, and `WWW-Authenticate` exactly `Bearer resource_metadata="https://a.example/.well-known/oauth-protected-resource/v1/mcp"`.
  - `OPTIONS /mcp` with `Origin` and `Access-Control-Request-Method: POST`, no token: `204`.
  - `tools.Log` is non-nil.
  - Through `httptest.NewServer(h)`, the SDK's client: `sdk.NewClient`, then `Connect` with a `StreamableClientTransport` whose `HTTPClient` adds `Authorization: Bearer <validToken>`.
    - `ListTools` lists `whoami`.
    - `CallTool` of `whoami` with `map[string]any{}` returns `StructuredContent` equal to `{"subject":"user-1"}`.
    - Ignore `Close`'s error.

  `TestM15RoutesPassedOnInOrder`. `pairXController.GET` sets `X-Route: pair`, and the `Spec` handler on `GET /x/other` sets `X-Route: spec`.
  - Routes `"/x/{slug}", &pairXController{}`, then `MCP("/mcp", …)`, then that `Spec`: `GET /x/other` with a token has `X-Route: pair`.
  - The two routes swapped, the entry still between them: `X-Route: spec`.
  - In both apps, a `whoami` `tools/call` to `/mcp` reaches the connector.

  `TestM7WrongMethod`. With a valid token, `GET /mcp` and `DELETE /mcp` each pass `want405`.

  `TestA18ConnectorOnlyApp`. The only registration is `MCP("/{x}", testInfo, &whoamiTools{})`, with sign-in. With no token:
  - `GET /health` gives `200` and an empty body;
  - `GET` on both metadata paths gives the document;
  - `POST` on each of the three public paths, carrying a `whoami` `tools/call` body and the MCP headers, passes `want405`;
  - `HEAD /health` and a non-preflight `OPTIONS /health` pass `want405`.

  Then `toolHits == 0`, and the log has no `mcp: request with no signed-in caller`. `POST /abc` with a valid token and a `whoami` call gives `200` and `toolHits == 1`.

  `TestL2NoMarkerInLogsOrBodies`. Use `buildConnectorApp`, and give every request `X-Request-Id: l2-request`, because random ids could spell `f1206`. The tool set `markerTools` takes `In{Marker string `json:"marker"`; Index int `json:"index"`}`, sent as `{"marker":"L2ARGMARK","index":1}` unless stated. Its tools:
  - `marker_ok` returns `{"result":"L2RESULTMARK"}`;
  - a schema failure: `marker_ok` with an added `"extra":"L2ARGMARK"`. The validator names only the key, `extra`;
  - `marker_fail` returns `errors.New("failed " + in.Marker)`;
  - `marker_panic` panics with `"panic " + in.Marker`;
  - `marker_index` indexes `[]int{1, 2, 3}` with `index` 987654;
  - `marker_lookup` returns `fmt.Errorf("lookup %s: %w", in.Marker, errNotFound)`;
  - `marker_driver` returns `driverError{Message: in.Marker}`, whose value-receiver `Error()` returns `ERROR: invalid input syntax for type uuid: "<Message>"`.

  Assertions:
  - `kvLogger.text()` contains none of `L2ARGMARK`, `L2RESULTMARK`, `987654`, `f1206` or `0xf1206`;
  - no response body except `marker_ok`'s contains a marker;
  - `marker_lookup`'s `error_types` is `*fmt.wrapError, *errors.errorString`, and `marker_driver`'s is `app.driverError`;
  - the test imports no pgx package.

  `TestL2ErrorTypesBounds`, through `Handler()` with tools returning:
  - a 1,000-deep chain: eight `*fmt.wrapError` then `, ...`;
  - a self-unwrapping `*app.selfError`: eight names then `, ...`, and the call returns;
  - `errors.Join(a, b)`: `*errors.joinError`;
  - eight chained errors of one ASCII type with a 70-byte name: exactly 512 bytes, ending `...`;
  - a panic 40 calls deep: a 32-line `stack`.

- [ ] **Step 3: Run the tests and confirm they fail.**

  Run: `go test ./app -count=1`

  Expected: FAIL to build, with `undefined: MCP`.

  Run `go test ./app -run TestR1 -count=1` after a stub `MCP` exists, or after Step 4. Before the `injectFields` change it fails with reflect's `reflect.Value.Set using value obtained using unexported field`, or with the provider message.

- [ ] **Step 4: Implement.**
  - `injectFields`: first in the loop, if `!field.CanSet()`, panic `fmt.Sprintf("field %s of %s is unexported; injected fields must be exported", fieldName, controller.Type())`. The existing messages are unchanged.
  - `NewApp`:
    - its first statement is `entry, routes := takeMCP(routes)`;
    - after `router := newRouter(…)`, it calls `mountConnector(router, entry, signIn, log, singletons)`;
    - then `mount` as today.
  - `mountConnector`. A nil `entry` returns. Otherwise it panics, in this order:
    1. a nil `signIn` gives the requires-auth message;
    2. a path without the `/` prefix;
    3. a path equal to an entry of `signIn.PublicPaths()`;
    4. the clash. `probe := &http.Request{Method: http.MethodPost, URL: &url.URL{Path: entry.path}, Header: http.Header{}}`, then `var m mux.RouteMatch`. It is a clash when `(router.Match(probe, &m) && m.MatchErr == nil) || m.MatchErr == mux.ErrMethodMismatch`;
    5. no tool sets;
    6. an empty `Info.Name`, then an empty `Info.Version`;
    7. per set, a value that is not a non-nil pointer to a struct;
    8. `injectFields(log, singletons, reflect.ValueOf(set).Elem())`.

    Then it collects every set's `Tools()` in order, and builds `h := mcp.NewHandler(log, entry.info, tools)`, which raises the tool-level panics. It logs `route: ` with `path` and `method` `POST`, as `newRouter` does, and calls `router.Handle(entry.path, h).Methods(http.MethodPost)`.

- [ ] **Step 5: Run the tests and confirm they pass.**

  Run: `go test ./app ./pkg/... . -count=1 -race`

  Expected: PASS, including every A, C1 and dispatch test, unchanged.

- [ ] **Step 6: Write the docs.**
  - `app/CLAUDE.md`:
    - In the Expected flow: `takeMCP` first takes the `app.MCP` entry out of the routes slice; after the router is built, `mountConnector` checks the entry, injects its tool sets, and adds `POST <path>` serving `mcp.NewHandler`; then `mount`.
    - Router rules gain a third entry kind. `app.MCP(path, info, toolSets...)`, at most one, requires `auth.NewService`. Its path starts with `/` and is never a public path. Tool sets are pointers to structs, injected like controllers. Its mistakes panic at startup, in `router.go`, or in `mcp.NewHandler` for per-tool mistakes.
    - Router rules also gain the clash check's limit. The check probes the router with a `POST` carrying only the path, so it sees only routes such a request meets. A route with a `Host`, `Headers`, `Queries`, `Schemes` or `MatcherFunc` condition is not seen, and it answers the requests that meet it instead of the connector, with sign-in still applied.
    - Injected fields must be exported. Give the panic.
  - `app/tool/CLAUDE.md`, created, with the design's five rules (Fit, "New"):
    - a tool set injects `domain/` services by field;
    - it never imports `api/`, `pkg/http` or `apierror`;
    - it checks argument lengths and ranges itself;
    - it returns `mcp.Errorf` for a mistake in the caller's request, and a plain error otherwise;
    - it checks that each record belongs to `auth.FromContext(ctx)`'s `Subject`, and refuses when `ok` is false.

    Also its shape: `app/tool/<name>/`, a pointer to a struct with exported fields, `Tools()` returning `mcp.NewTool(mcp.Spec{…}, this.method)`, `In` and `Out` structs, and a handler that returns when `ctx` is done. Its registration is `app.MCP(path, info, &<name>.Tools{})` in main.go. The directory holds only this guide until an app adds a set.
  - `CLAUDE.md`: "The two golden flows" becomes "The three golden flows". The new bullet is **New connector tool:** a tool set in `app/tool/<name>/` → `mcp.NewTool` per tool → register with `app.MCP` in main.go's routes, beside `auth.NewService`. Never import the SDK. See app/tool/CLAUDE.md.
  - `docs/BEST_PRACTICES.md`:
    - §1's tree gains `app/tool/<name>/` and `pkg/mcp/`.
    - §5 gains a "Connector tools (pkg/mcp, app.MCP)" subsection after Sign-in: registration, the five rules, the schema and context rules, the ownership rule for tools, and the bounds callers can hit (`connector busy`, `result too large`).
    - §9 gains a "**A new connector tool**" checklist.

- [ ] **Step 7: Commit.**

  ```bash
  git add app CLAUDE.md docs/BEST_PRACTICES.md
  git commit -F - <<'EOF'
  app: app.MCP mounts the connector behind sign-in, with named registration panics

  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
  EOF
  ```

### Task 6: Verification — the CI list, C1, and every §3 test by name

Model tier: cheap. Every command and its passing output are written out below.

**Files:** none, unless a check needs a fix.

- [ ] **Step 1: Run the CI list.** Run each command in Global Constraints "CI" from the repo root.

  Expected: each exits 0, and `gofmt -l` prints nothing. If `npx` cannot reach its registry, record the `plugin` job as not run, with the reason.

- [ ] **Step 2: Check C1.**

  Run: `git diff origin/main -- '*_test.go' | grep -E '^-([^-]|$)'`

  Expected: no output, so no line of a test file on main changed. `go test ./app -run '^TestC1' -count=1 -v` shows `--- PASS: TestC1AppWithoutSignInUnchanged`.

- [ ] **Step 3: Check go.mod.**

  Run: `git diff origin/main -- go.mod`

  Expected: exactly the five lines in Global Constraints.

- [ ] **Step 4: Run every §3 test by name.**

  ```bash
  OUT="$(mktemp)"
  go test ./pkg/http/apierror ./pkg/mcp ./app -count=1 -race -v 2>&1 | tee "$OUT" | grep -E '^(ok|FAIL)'
  for id in M1 M2 M3 M4 M5 M6 M7 M8 M9 M10 M11 M12 M13 M14 M15 M16 R1 L2 A18 C1; do
    grep -qE -- "--- PASS: Test${id}[A-Z]" "$OUT" || echo "missing $id"
  done
  grep -c -- '--- FAIL' "$OUT"
  go test ./pkg/mcp -run '^$' -bench '^BenchmarkToolCall$' -benchmem -count=1 | tee -a "$OUT"
  ```

  Expected:
  - three `ok` lines, and no `missing` line;
  - a FAIL count of `0`;
  - `BenchmarkToolCall/RS256` and `BenchmarkToolCall/ES256` lines.

  Keep `$OUT` for the PR description. It holds the named PASS lines, M1's logged `tools/list` response, and B1's output.

- [ ] **Step 5: Commit any fix** that Steps 1–4 needed. If nothing needed fixing, this task makes no commit.

  ```bash
  git commit -F - <<'EOF'
  connector: CI fixes

  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
  EOF
  ```
