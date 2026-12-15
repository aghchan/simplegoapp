# Connector §3 Implementation Plan

**Spec:** `docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md` §3

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Take the connector branch at 4961b6d, written against an old revision, to what design revision 30 requires for §3: `pkghttp.Buffered` and the `RequestID` rule; `pkg/mcp` with 40 reader places held to the end, the body scan, the trailing-value and batch refusals, the cut through `Buffered`, the decode texts and the `tool panic` line; `pkg/mcp/internal/{wire,shape,measure}`; `pkg/mcp/mcptest`; the app's parse, clean-path and memory-limit checks and `skipConnector`; tests T1–T5, M1–M24, H1–H3, L1's `X-Request-Id` cases, L2, A18, D6, R1, B1, B2; and the shipped docs.

**Architecture:** `TimeoutMW`'s body moves into `pkghttp.Buffered(d, log)`; `TimeoutMW` keeps its `Upgrade` check and calls `Buffered(d, nil)`. With an `app.MCP` entry, `Handler()`'s `TimeoutMW` slot sends exactly the requests the router hands the connector straight on (`skipConnector`), and `pkg/mcp`'s `ServeHTTP` takes a reader place (two holds), then runs the read, scan, batch check and SDK inside `Buffered(callDeadline, log)`. The `In` rules live once in `internal/shape`, which startup and `mcptest.Heaviest` both call; the request envelope lives once in `internal/wire`; `internal/measure` carries the one hook `mcptest.RequestHeap` sets.

**Tech Stack:** Go 1.25.0 (go.mod, unchanged), go-sdk v1.8.0, jsonschema-go v0.4.3, gorilla/mux v1.8.1, zap via `pkg/logger`, `runtime/metrics`, `weak` (Go 1.24+).

Binding parts of the design: Fit ("Changed by §3", "Unchanged and relied on", "New"); API contract ("Go surface", "Registration mistakes", **The shape walk**, **`takeMCP`**, **`mountConnector`**, "Connector endpoint" through the response table); Scaling (bounds table, "Concurrency"); Security ("Logs and errors", "Input at the edge"); Failure and rollback; How we'll know it works (Test setup, T, M, H, L1, L2, A18, D6, R1, B1, B2); Delivery §3; "Left to the builder". Where this plan and the design differ, the design wins: stop and report.

## Global Constraints

- **Base.** Work on `claude/sleepy-babbage-yagb39-connector` (worktree `/home/user/sga-connector`, HEAD 4961b6d). Precondition: the design PR carrying revision 30 has merged to main (rules.md: plans only after the design merges). Task 0 merges origin/main into the branch; `git merge-tree` of 396643b and 4961b6d reports no conflict.
- **Do not change:** the design file; any plan file on main; `mount`'s signature (`mount(router *mux.Router, signIn auth.Service) http.Handler`); `TimeoutMW`'s signature, answers, its re-raise before the cut and its dropped late panic; `main.go`, `config.yml`, `.basetobase/ci/local.yml`, `api/`; any existing line of a test file on main (add new functions instead; C1).
- **One plan file.** Delete `docs/superpowers/plans/2026-12-06-connector.md` (branch-only, never on main) and add this file as the only plan file in the PR. The PR description carries `Design: docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md §3`.
- **Modules.** go.mod as at 4961b6d: direct `github.com/google/jsonschema-go v0.4.3`, `github.com/modelcontextprotocol/go-sdk v1.8.0`; indirect `github.com/segmentio/asm v1.1.3`, `github.com/segmentio/encoding v0.5.4`, `github.com/yosida95/uritemplate/v3 v3.0.2`. No other module changes.
- **Imports (one way).** `internal/measure`: `sync`, `sync/atomic` only. `internal/wire`: `encoding/json` only. `internal/shape`: `encoding`, `encoding/json`, `fmt`, `reflect`, `runtime`, `strings`, jsonschema-go; never `pkg/mcp`, `mcptest` or the SDK. `pkg/mcp` non-test code imports `measure` and `shape`, never `wire`. `mcptest` imports `pkg/mcp`, `measure`, `shape`, `wire`, `pkg/auth`, `pkg/auth/authtest`, `pkg/logger`. Only `pkg/mcp` imports the SDK.
- **Bounds:** body 262,144 bytes (one more is `413`); 8,192 JSON values; depth 32 (objects and arrays only); result JSON 262,144 bytes; slots 32 per instance, 8 per subject; reader places 40 per instance, 8 per subject; 64 tools; `mcp.Errorf` 1,024 bytes; `error_types` 8 types and 512 bytes; stacks 32 frames; `callDeadline` 10 s (tests 100 ms); `Retry-After: 1`.
- **Package variables (nil/default in production, written once by the package's `TestMain` before `m.Run()`, never by a test):** `pkg/http`: `var afterBuffered func(*http.Request)`; `pkg/mcp`: `var afterSDK func(*http.Request)`. `callDeadline` is set and restored by tests. `measure.Current` is written only by `RequestHeap`.
- **HTTP answers (exact):**
  - `413` problem `payload_too_large`: `request body too large`; `request body too complex`.
  - `400` problem `invalid`: `request body is not one JSON value`; `batches are not supported`.
  - `503` problem `unavailable`, `connector busy`, header `Retry-After: 1`.
  - `500` problem `internal`, `internal server error` (no identity; `Buffered`'s panic before the cut).
  - `504` problem `timeout`, `request timed out` (`apierror.Timeout()`).
- **Tool results (exact):** `connector busy, try again`; `internal error`; `result too large`; `invalid arguments`; `invalid arguments: <path> must be <type>` with `<type>` one of `an integer`, `a number`, `a string`, `a boolean`, `an array`, `an object`.
- **Log lines (messages and keys exact):**
  - `tool call`: `tool`, `subject`, `outcome`, `duration_ms` (`int64`), `request_id` (`ctx.Value(pkghttp.RequestIDKey)`, nil when absent); Info for `ok`, `invalid arguments`, `busy`, `caller error`; Error for `error` (adds `error_types`) and `result too large`.
  - `tool panic`: Error, same five keys with `outcome` `panic`, then `panic_type` (`%T`) and `stack`. Never also a `tool call` line for that call.
  - `panic before timeout`, `panic after timeout`: Error, `request_id`, `panic_type`, `stack`. Never the panic value.
  - `mcp: request with no signed-in caller`: Error, `request_id`.
- **Registration panics added or moved (exact):**
  - `app.MCP in production requires a memory limit: set GOMEMLIMIT=400MiB` (right after the sign-in check)
  - `app.MCP path <path> does not parse as a route: <error>` (right after the `/` check)
  - `app.MCP path <path> must be a clean path with no %` (right after the parse check)
  - `app.MCP tool <name> In embeds <field> in <struct> with json tag "<tag>"`
  - `app.MCP tool <name> In embeds <field> in <struct>, which is not a struct`
  - `app.MCP tool <name> In field <field> in <struct> has the json option string`
  - `app.MCP tool <name> In has two fields named <json> in <struct>: <field> and <field>`
  - `app.MCP tool <name> In field <field> in <struct> is hidden by a field with the same Go name`
  - `app.MCP tool <name> In field <field> in <struct> is dropped by encoding/json`
  - `app.MCP tool <name> In embeds *<type> in <struct>, which is unexported`
  - `app.MCP tool <name> In embeds <field> in <struct>, which decodes itself with <method>`
  - `<struct>`/`<type>` print as `reflect.Type` prints them.
- **mcptest messages (exact):** `mcptest: tool <name> In has more than 32 slices and maps; pass the bodies for it as given`; `mcptest: tool <name> In <path> holds <type>, which decodes itself; pass the bodies for it as given`; `mcptest: RequestHeap is already running in this process; do not use t.Parallel with it`.
- **Envelope:** `{"jsonrpc":"2.0","id":1,"method":<method>,"params":<params>}`; `tools/call` params `{"name":<name>,"arguments":<args>}`; `params`/`arguments` left out when empty; `<name>` via `json.Marshal`. A tool named `t` costs 81 + `len(Body)` bytes.
- **Style.** No `~/.claude/go-style-CLAUDE.md` exists in this environment; follow the repo: receivers named `this` (staticcheck.conf `-ST1006`), test names start with the design id (`TestM21ValueCap`), every unexported test-fixture field read somewhere (U1000), non-constant `mcp.Errorf` messages through `"%s"`. No `t.Parallel` in `pkg/mcp` or `pkg/mcp/mcptest` (they hold `RequestHeap`); T1, T2 and T5 may use it.
- **CI (must pass at every commit):** `go build ./...`; `go vet ./...`; `test -z "$(gofmt -l $(git ls-files '*.go'))"`; `go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...`; `make check-api`; `go test ./... -count=1 -race`.
- **Commits:** `git commit -F -` with a subject line, a blank line, and exactly:
  ```
  Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
  ```

## Review Focus

Five input classes the design's tests do not name, most likely to bite first; each gets a test in its owning task.

1. **Unmatched closers around the first value.** The scan's depth never goes below zero and a closer counts nothing, but it is still a non-whitespace byte. `{}]` must get `400 request body is not one JSON value`; `]{}` passes the scan (the `]` opens nothing and closes nothing, the first value is `{}`) and gets the SDK's plain `400`, not the batch refusal; `"a""b"` (two strings, no space) gets the not-one-value `400`. Test: Task 10, `TestScanCloserEdges`.
2. **A cut before `Buffered`'s goroutine starts.** With `callDeadline` at 1 ns the deadline has passed when `Buffered` runs. The answer is `504`, the place is freed exactly once, and the counters never read below zero (snapshot polled until zero, then checked for `>= 0` on every read). Test: Task 9, `TestM20DeadlinePassedBeforeStart`.
3. **`X-Request-Id` at the byte boundaries.** 64 × `a` kept, 65 × `a` replaced; `é` (2 bytes, not ASCII), `a b`, `a+b`, `a/b`, `a:b` replaced; `.`, `_`, `-` alone kept; with two `X-Request-Id` headers the first is the one judged (`Header.Get`, today's read). Test: Task 3, `TestRequestIDRule`.
4. **Integer-valued numbers that fail the Go decode.** The schema's `integer` accepts `1e2`, `-1` and `9223372036854775808`; into `int`, `uint8` and `int64` they fail. Each answers `invalid arguments: n must be an integer`, and the literal appears in no result text or log line. Test: Task 8, `TestM18IntegerShapedNumbers`.
5. **`Heaviest` through a map value.** `M map[string]struct{ S []int }` tagged `json:"m"` with `S` tagged `json:"s"`: one `values` body for `m` and one for `m["0"].s`, the second written `{"m":{"0":{"s":[0,…]}}}` with `Path` `m["0"].s`, the outer map holding one entry under key `0`. Test: Task 12, `TestH1MapValuePath`.

---

### Task 0: Branch setup

**Files:** Delete `docs/superpowers/plans/2026-12-06-connector.md`. Create `docs/superpowers/plans/2026-12-15-connector-s3.md` (this plan).

**Interfaces:** none.

- [ ] Fetch origin; confirm the revision-30 design is on origin/main (`git show origin/main:docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md | grep -c 'Buffered'` is non-zero). If not, stop: the plan waits for the design PR.
- [ ] `git merge origin/main` into the branch (expected clean).
- [ ] Delete the old plan file, add this plan, run the CI list, commit `plan: connector §3 at design revision 30`.

### Task 1: T1 and T3's `TimeoutMW` case against today's `TimeoutMW`

Delivery: committed first, against today's `TimeoutMW`, with only the `afterBuffered` call and the `TestMain` added.

**Files:** Modify `pkg/http/middleware.go`. Test: create `pkg/http/buffered_test.go`.

**Interfaces:**
- Produces: `var afterBuffered func(*http.Request)` in `pkg/http`, called in today's goroutine's deferred function after `done <- recover()`, with `r.WithContext(ctx)`, the request the handler got.
- Produces (test file): `func TestMain(m *testing.M)` setting `afterBuffered` once; `type runKey struct{}`; `var runs sync.Map // uint64 → chan struct{} (cap 1)`; `func newRun(t *testing.T) (tag func(*http.Request) *http.Request, fired <-chan struct{})` (stores, deletes in `t.Cleanup`); `type levelLogger` (mutex, keeps level, message and key/values with their Go types; `lines()`, `find(msg)`, `text()`).

- [ ] **Failing test.** `TestT1LatePanicDropped`: `Recover(log)(TimeoutMW(100ms)(h))`, `h` panics with `"T1-MARKER"` 300 ms in. Assert `504`, body equal to `apierror.Write` of `apierror.Timeout()`; wait on `fired` (fail after 2 s); then `len(log.lines()) == 0` and nothing panicked into the test. `TestT3TimeoutMWRaisesBeforeCut`: `TimeoutMW(1s)`, `h` panics at once with `"T3-MARKER"`: `Recover` logs one `panic recovered` whose `panic` value is `"T3-MARKER"`; `h` panicking with `http.ErrAbortHandler`: raised past `Recover` (catch with a test `recover`), no line.
- [ ] Run `go test ./pkg/http -run 'TestT1|TestT3' -count=1 -race`: fails to compile (no `afterBuffered`).
- [ ] Add the variable and the call only.
- [ ] Run: pass. Full CI list.
- [ ] Commit `http: afterBuffered hook and T1/T3 against today's TimeoutMW`.

### Task 2: `pkghttp.Buffered` (T2–T5)

**Files:** Modify `pkg/http/middleware.go`, `pkg/http/CLAUDE.md`. Test: `pkg/http/buffered_test.go`.

**Interfaces:**
- Consumes: `afterBuffered`, `newRun`, `levelLogger` (Task 1).
- Produces: `func Buffered(d time.Duration, log logger.Logger) Middleware`; `TimeoutMW(d)` = `Upgrade` check, then `Buffered(d, nil)`; unexported `func panicStack() string` in `pkg/http` (same form as `pkg/mcp`'s: `runtime.Callers`/`CallersFrames`, ≤ 32 lines `<function> <file>:<line>`; never `debug.Stack`).
- Decisions the design leaves to the builder: the goroutine decides the side of the cut under one `sync.Mutex` shared with the caller, which sets `cut = true` under the same lock before writing the `504`. With a logger, the goroutine itself logs (`panic before timeout` when `cut` is false, `panic after timeout` when true) and hands the caller a "write 500" signal; with nil, it hands the value to be raised before the cut and drops it after. `http.ErrAbortHandler` is handed over to be raised in both modes when before the cut. `afterBuffered` is called last, after the log, the hand-over or the drop.

- [ ] **Failing tests** (`Recover(log)` around each, as `Handler()` puts it):
  - `TestT2LatePanicLogged`: `Buffered(100ms, log)`, T1's handler: `504`; after `fired`, exactly one `panic after timeout`, Error, keys `request_id` (present, nil), `panic_type` `"string"`, `stack` one frame a line; `T2-MARKER` in no line. Second case: panic 40 calls deep after the cut → `stack` has exactly 32 lines.
  - `TestT3BufferedBeforeCut`: `Buffered(1s, log)`, immediate panic: body byte-equal to what `Recover` writes for a panic (`apierror.Internal("internal server error")`), status `500`; one `panic before timeout` line; no `panic recovered`; marker in no line, header or body. `http.ErrAbortHandler`: raised, no line.
  - `TestT4SameAnswers`: handler sets `X-T: 1`, writes `201` and `created`; and a handler that waits past the cut. `TimeoutMW(d)`, `Buffered(d, nil)`, `Buffered(d, log)` give equal status, headers and body; the `504` body equals `apierror.Timeout()`'s.
  - `TestT5PanicAtTheCut`: 1,000 runs, `d` 5 ms, panic after a 5 ms timer, each its own run id. With a logger: exactly one of {`panic before timeout` + `500`, `panic after timeout` + `504`}, nothing at `Recover`. With nil: either raised to `Recover` and no `504`, or `504` and nothing raised. `t.Logf` the counts each side.
- [ ] Run: fail (no `Buffered`).
- [ ] Implement `Buffered`; reduce `TimeoutMW` to its `Upgrade` check plus `Buffered(d, nil)`.
- [ ] Run T1–T5 and `TestTimeout*`: pass. `pkg/http/CLAUDE.md`: `Buffered` and its two panic lines; only `TestMain` writes `afterBuffered`, tests register a run; streaming line (now :59-60) adds that the connector skips `TimeoutMW` and runs `Buffered` inside its place.
- [ ] Commit `http: Buffered, the cut and panic hand-over TimeoutMW now calls`.

### Task 3: The `RequestID` rule (L1's `X-Request-Id` cases)

**Files:** Modify `pkg/http/middleware.go`, `pkg/http/CLAUDE.md`. Test: `pkg/http/middleware_test.go` (new function), `app/signin_test.go` (new function).

**Interfaces:**
- Produces: `RequestID` unchanged in signature; unexported `func validRequestID(id string) bool` (1–64 bytes, each in `A-Z a-z 0-9 . _ -`). Invalid or absent → 16 random hex digits (today's generator) in the response header, the context and the log lines.

- [ ] **Failing tests.** `TestRequestIDRule` (Review Focus 3). `TestL1RequestIDMarkers` in `app/signin_test.go`, through `Handler()` with sign-in and the recording logger, on a `200`, a `401` and a `503` (`authtest` `Down()` with no key held): `X-Request-Id` = a 65-byte marker of allowed bytes, then a short marker holding `:` — no marker in any log line, body or response header, and the response `X-Request-Id` matches `^[0-9a-f]{16}$`. Controls `abc-123_X.y` and 64 allowed bytes come back in the header and in the `request` line's `request_id`.
- [ ] Run: fail. Implement. Run: pass. Add the rule to `pkg/http/CLAUDE.md`.
- [ ] Commit `http: RequestID keeps only 1-64 bytes of [A-Za-z0-9._-]`.

### Task 4: `internal/wire`

**Files:** Create `pkg/mcp/internal/wire/wire.go`, `wire_test.go`, `CLAUDE.md`. Modify `pkg/mcp/helpers_test.go` (`rpc`, `toolCall` become one-line calls), `pkg/mcp/front_test.go` (M8 bodies).

**Interfaces:**
- Produces: `func Request(method, params string) string`; `func ToolCall(name, args string) string`.

- [ ] **Failing test.** `TestToolCallBytes`: `ToolCall("t", `{"s":""}`)` equals `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"t","arguments":{"s":""}}}` and has length 81 + 8; `ToolCall("t", "")` omits `arguments`; `Request("ping", "")` omits `params`; for 64-byte names `^[a-z][a-z0-9_]{0,63}$` the encoded name is the name in quotes. `TestM8BodySize` builds its 262,144- and 262,145-byte bodies with `wire.ToolCall`.
- [ ] Run: fail. Implement. Run: pass (all existing `pkg/mcp` tests unchanged in outcome).
- [ ] `CLAUDE.md`: the one envelope, its byte form under every size rule, tests build with it, imports only `encoding/json`, `pkg/mcp` non-test never imports it.
- [ ] Commit `mcp: internal/wire, the one request envelope`.

### Task 5: `internal/shape` — the move, the struct and schema checks, checks 1, 2, 3 and 6

**Files:** Create `pkg/mcp/internal/shape/shape.go`, `shape_test.go`, `CLAUDE.md`. Modify `pkg/mcp/tool.go` (drop `inputSchema`, `dropPointerRequired`, `jsonName`), `pkg/mcp/handler.go` (`checkTools`). Test: `app/connector_test.go` (new `TestM14ShapeChecks` table, one app per row, each with its fixed control).

**Interfaces:**
- Produces:
  - `func Check(tool string, in reflect.Type) (*jsonschema.Schema, *jsonschema.Resolved, error)` — order: `In` not a struct (`app.MCP tool <name> In is not a struct`); `jsonschema.ForType(in, nil)` then `Resolve(nil)` (`app.MCP tool <name> In has no JSON schema: <err>`); the walk. Returns the schema with pointer fields dropped from `required` at every level.
  - `func JSONName(field reflect.StructField) (name string, ok bool)` — today's `jsonName`.
  - `func Decodes(t reflect.Type) (json, text bool)` — `reflect.PointerTo(t).Implements` of `json.Unmarshaler` / `encoding.TextUnmarshaler`.
  - unexported `checkIn(s *jsonschema.Schema, t reflect.Type, ...) error`, the walk, replacing `dropPointerRequired`; every read of embedded fields keeps a `map[reflect.Type]bool` of structs seen.
- Consumes: `checkTools` keeps its checks and order (count, name, dup, Title, Description, RO+D, RO+I, nil handler, `In` struct, `Out` struct), then `panic(err.Error())` on `Check`'s error.
- Walk order on entering a struct (this task implements steps a, d and f; Tasks 6–7 add b, c, e): (a) embedded non-struct, down every embedded field by `Type.Field` through pointers, at any depth; (b) decodes-itself; (c) the hidden-field comparison; (d) per `VisibleFields` field: embedded tagged name or `-` (check 1), embedded pointer to unexported struct (check 6), then skip non-embedded `-` and unexported non-embedded, then the `string` option (check 3); (e) the two-fields comparison before entering the type; (f) after all fields, the dropped-field comparison. It enters pointers, slices, arrays and map values.

- [ ] **Failing tests.** `shape_test.go`: `TestCheckStructAndSchema` (`int` → not-a-struct with no reflect panic; recursive `Children []treeIn` → `ForType(<type>): computing element schema: cycle detected for type <type>`; `map[int]string` → `ForType(<type>): unsupported map key type int`); `TestCheckPointerRequired` (today's `dropPointerRequired` cases: pointer fields out of `required` at every level, through slices and map values). `TestM14ShapeChecks` rows for: checks 1 (`json:"base"` on `*Base`, `json:"-"` on `Base` — e.g. `app.MCP tool t In embeds Base in <In> with json tag "-"` — and nested under `json:"base"`; control `json:",omitempty"` reaches the handler), 2 (`Page int` untagged, `,omitempty`, `TripID string` under `json:"trip_id"`; `json.Unmarshaler` beside `Name`, via `Inner`, via `*Inner`, via `Inner` beside `Unmarshaler string`; `encoding.TextUnmarshaler`; control `type R struct{ *R; N string }` starts and `{"n":"x"}` reaches the handler), 3 (`N int` tagged `json:"n,string"` at the top and through a slice; control: unexported `n,string` field), 6 (`*base` → `app.MCP tool t In embeds *<base> in <In>, which is unexported`; control `base` by value, `{"x":1}` sets `X`). Plus `TestNewHandlerInWithoutSchema` still passes with the moved text.
- [ ] Run: fail. Implement. Run: pass, including `TestM1ListTools` (schemas unchanged).
- [ ] `shape/CLAUDE.md`: the one copy of the `In` rules for startup and `Heaviest`; a shape-check change is made here only; `Check`'s error text is the startup message; imports one way.
- [ ] Commit `mcp: internal/shape, the In walk with checks 1, 2, 3 and 6`.

### Task 6: `shape` — checks 4 and 5 (names agree)

**Files:** Modify `pkg/mcp/internal/shape/shape.go`. Test: `shape_test.go`, `app/connector_test.go` (`TestM14ShapeChecks` rows).

**Interfaces:**
- Produces: unexported `func jsonFields(t reflect.Type, seen map[reflect.Type]bool) []field` — encoding/json's list by its rule (shallowest wins; at one depth tagged beats untagged; two equal at one depth dropped; `-` no field; reads unexported embedded structs' exported fields), compared both ways with `reflect.VisibleFields`.

- [ ] **Failing tests** (M14 rows, exact messages, `<In>` as `reflect.Type` prints it): two-fields `A`/`B` both `json:"x"` → `... named x in <In>: A and B`; `ID` beside embedded `Ref` both `id` → `ID and Ref`; embedded `TripID`/`StopID` both `id` → `TripID and StopID`. Hidden: `Name` `n` beside `NameBase.Name` `name` → `field Name in <NameBase> is hidden ...`; two embedded `ID`s `a_id`/`b_id` → first named; `InU` → `Name in <UB>`; `InD` → `Name in <DB>`; unexported `nameBase` → `Name in <nameBase>`. Dropped: `InH` → `field Y in <HC> is dropped by encoding/json`. Controls start: two non-embedded `json:"-"`; both `Name`s tagged `n` (`{"n":"x"}` reaches the outer field); `UA`+`UC` and `UB`+`UD` (schema refuses `{"Name":"z"}`, neither field set); `InG` (`{"Y":"v"}` sets `GC.Z`).
- [ ] Run: fail. Implement steps c, e, f. Run: pass.
- [ ] Commit `mcp: shape checks 4 and 5, field names agree with encoding/json`.

### Task 7: `shape` — check 7 (decodes itself) and `Decodes`

**Files:** Modify `pkg/mcp/internal/shape/shape.go`. Test: `shape_test.go`, `app/connector_test.go`.

**Interfaces:**
- Produces: unexported `func declares(t reflect.Type, method string) bool` — `MethodByName` on `t` and `*t`, `runtime.FuncForPC(m.Func.Pointer())` file not `<autogenerated>` for either form; only ever called on structs (step a ran first). Unexported `func declarer(t reflect.Type, method string) (field string)` — down embedded fields one level at a time to the shallowest declaring type; names `t`'s field that leads there. `UnmarshalJSON` is tested before `UnmarshalText`.
- A type that declares its method: the walk does the pointer job alone inside it, no other check.

- [ ] **Failing tests** (M14 rows): `Date` (pointer-receiver `UnmarshalJSON`) embedded beside `Name` → `app.MCP tool t In embeds Date in <In>, which decodes itself with UnmarshalJSON`; `*Date`; `Date` inside a field's struct, naming that struct; via `Mid`, naming `Mid`; `UnmarshalText`-only → `... with UnmarshalText`. Order: `OwnPage` (own `UnmarshalJSON`, embeds `Page int`) → `embeds Page in <OwnPage>, which is not a struct`; `OwnIface` → `embeds Unmarshaler in <OwnIface>, which is not a struct`. Controls start: own `UnmarshalJSON` on pointer receiver holding a `n,string` field and `B *string` (`B` out of `required` in `tools/list`; `{"c":{"n":1}}` reaches the method whole), same with value receiver; ambiguous `D1`+`D2` (`{"a":"x","b":"y"}` sets both, neither method called); own-method struct embedding `D1` (`p` out of `required`; `{"o":{"n":"x"}}` reaches its method). `TestDecodes`: `time.Time` (json true), `netip.Addr` (text true), a string type with only `UnmarshalJSON` on a pointer receiver.
- [ ] Run: fail. Implement step b. Run: pass, plus `go test ./pkg/mcp/internal/shape -race`.
- [ ] Commit `mcp: shape check 7, a promoted decoding method stops startup`.

### Task 8: The tool wrapper — decode texts, `tool panic`, M1's third tool

**Files:** Modify `pkg/mcp/call.go`, `pkg/mcp/errors.go`. Test: `pkg/mcp/errors_test.go`, `pkg/mcp/tools_test.go`.

**Interfaces:**
- Produces: unexported `func decodeText(err error) string` — first `*json.UnmarshalTypeError` on the chain (`errors.As`): `Field` non-empty → `invalid arguments: <Field> must be <jsonType(Type)>`, empty → `invalid arguments`; else `findCallerError` → its text cut at 1,024 bytes; else `invalid arguments`. `func jsonType(t reflect.Type) (string, bool)` through pointers: ints/uints `an integer`, floats `a number`, string `a string`, bool `a boolean`, slice/array `an array`, map/struct `an object`; any other kind → no type → `invalid arguments`. Used for both the decode into `any` and into `In`; outcome `invalid arguments` for both.
- `logCall`: outcome `panic` → `Error("tool panic", …)`; the two recover sites (decode; handler + marshal) stay, no third.

- [ ] **Failing tests.** `TestM5Panics` (branch-only file, edit in place) reads `tool panic` and asserts zero `tool call` lines for those calls. `TestM17DecodePanic`, `TestM19OutMarshal` (panic → `tool panic`; NaN → `*json.UnsupportedValueError`; `MarshalJSON` error holding a marker → `error_types` starting `*json.MarshalerError`, marker in no body or line). `TestM18DecodeTexts`: every case of M18 with its exact text, and no text holding `cannot unmarshal`, `3.0`, `300`, `1e39`, `1e400`, the digit marker or a Go type name; handler counter 0; slots 0. Review Focus 4: `TestM18IntegerShapedNumbers`. M1: add a tool with `ReadOnly`, `Destructive`, `Idempotent` all false; its annotations decode to `{"destructiveHint":false,"idempotentHint":false,"openWorldHint":false,"readOnlyHint":false,"title":"<Title>"}`.
- [ ] Run: fail. Implement. Run: pass.
- [ ] Commit `mcp: decode-failure texts and the tool panic line`.

### Task 9: The front — 40 places, two holds, `Buffered(callDeadline, log)`, `afterSDK`

**Files:** Modify `pkg/mcp/handler.go`, `pkg/mcp/limits.go`. Test: `pkg/mcp/helpers_test.go`, `main_test.go` (new), `front_test.go`, `slots_test.go`, `tools_test.go`, `cut_test.go` (new).

**Interfaces:**
- Consumes: `pkghttp.Buffered` (Task 2).
- Produces:
  - `var callDeadline = 10 * time.Second`; `var afterSDK func(*http.Request)`.
  - `maxReaders = 40`. `func (this *limits) takeReader(subject string) (drop func(), ok bool)` — `drop` is called exactly twice (by `ServeHTTP` after `Buffered` returns, and deferred in the handler `Buffered` runs); the place is released on the second call. `releaseReader` and the read-time release go.
  - `ServeHTTP`: identity (500, no place) → `takeReader` (503 + `Retry-After: 1`) → `defer drop()` → `pkghttp.Buffered(callDeadline, this.log)(this.serve(identity.Subject, drop)).ServeHTTP(w, r)`.
  - `func (this *handler) serve(subject string, drop func()) http.HandlerFunc`: `defer drop()`; read (≤ 262,144); scan and batch (Task 10 inserts them here); if `r.Context().Err() != nil` return (step 6); hand the SDK `r` with the body replaced and `context.WithValue(ctx, requestContextKey{}, ctx)`; then `if afterSDK != nil { afterSDK(r) }`.
  - Test: `TestMain` sets `afterSDK` once to a registry lookup; `type runKey struct{}`; `var runs sync.Map // uint64 → func(*http.Request)`; `func newRun(t *testing.T, f func(*http.Request)) func(*http.Request) *http.Request`. `recordingLogger` also sends each line on a buffered channel; `waitLine(t, msg, 2*time.Second) logLine` and `noLineWithin(t, msg, 100*time.Millisecond)`. `func newConnectorLog(t testing.TB, log logger.Logger, tools ...Tool) *connector` (M24's blocking logger; sign-in keeps `logger.NewService()`).
- Body-read failure other than size (client gone): `400` problem `invalid`, detail `request body could not be read`, as at 4961b6d (the design names no text; the client never sees it).

- [ ] **Failing tests:**
  - M9 with `callDeadline` 100 ms, no `TimeoutMW`.
  - M10: the 9th request of A (call or `tools/list`) `503`; B/C/D to 32, E `connector busy, try again`; release one; E's `initialize`/`ping`/`tools/list` `200`; no identity `500`; counters zero; `afterSDK` panic before the cut (`tools/list`) → `500` from `Buffered`, one `panic before timeout`, no `panic recovered`, readers 0 after `ServeHTTP`, next `200`; after the cut (handler ignores ctx 300 ms) → `504`, then `waitLine("panic after timeout")`, `noLineWithin`, marker absent, counters 0 when the line arrives, next `200`.
  - M11: readers and slots stay 8 after A's eight `504`s; A's next `503`; release → `200`.
  - M16: per subject 8 / per instance 40 (6th subject's 41st `503`); frees for `413`, disconnect, 100 ms read timeout, non-JSON-RPC `400`, `initialize`/`ping`/`tools/list` (batch case lands in Task 10); slow body at the cut gets `504`, holds its place until its read ends, never reaches the SDK; no identity takes no place.
  - M20: 2,000 runs — decode sees (1 reader, 0 slots), handler (1, 1), `afterSDK` (1, 0), after `ServeHTTP` (0, 0); `afterSDK` (1, 0) then 0 for decode panic, schema failure, decode failure, `initialize`, `ping`, `tools/list`; cut case 400 ms: after `504` both 1, `afterSDK` (1, 0), then 0; subject's map entry gone, total never below 0. The `In` field's `UnmarshalJSON` reads counters through a package-level `atomic.Pointer[limits]` the test sets. Review Focus 2: `TestM20DeadlinePassedBeforeStart`.
  - M23 (`pkg/mcp` cases): `Upgrade: websocket` + `Connection: Upgrade` still cut at 100 ms with a deadline seen; `iss.Delay(300ms)` with no key held → handler's deadline ≥ 100 ms after the key set was served, `504` at about 400 ms; real listener, server `SO_SNDBUF` and client `SO_RCVBUF` 16 KiB (via `net.ListenConfig.Control` / `Dialer.Control`), 500 ms write timeout: one non-reading client holds 1 reader until the timeout, then 0; 10 s write timeout: 32 gated calls from 4 subjects open when slots read 32, 8 more, readers 40, the 41st `503`, `/gc/heap/live:bytes` after `runtime.GC()` under 152.8 MiB; close, counters 0.
  - M24: blocking logger; one run counting fires; 40 calls (5 × 8) all `504`; readers 40 (8 each), slots 0; 41st from a 6th subject `503` + `Retry-After: 1`; close the channel → 40 fires within 2 s, counters and maps zero within 2 s (`eventually`); next call `200`.
- [ ] Run: fail. Implement. Run `go test ./pkg/mcp -count=1 -race`: pass.
- [ ] Commit `mcp: reader places held to the end, the cut through pkghttp.Buffered`.

### Task 10: The body scan, the trailing-value and batch refusals

**Files:** Create `pkg/mcp/scan.go`. Modify `pkg/mcp/handler.go` (`serve`). Test: `pkg/mcp/scan_test.go`.

**Interfaces:**
- Produces: `func scan(body []byte, maxValues, maxDepth int) (values, depth int, v verdict)`; `type verdict int` with `scanOK`, `scanTooComplex`, `scanTrailing`. It stops at the first answer, allocates nothing, and with `math.MaxInt` caps returns the full count and deepest level. Rules exactly as "Body shape" (whitespace; strings and key places; runs; openers count and open; closers never below zero; first value closes; any later non-whitespace byte → trailing). `serve` maps `scanTooComplex` → `413 request body too complex`, `scanTrailing` → `400 request body is not one JSON value`; then first non-whitespace byte `[` → `400 batches are not supported`.

- [ ] **Failing tests:** `TestM21ValueCap` (8,192 reaches the handler, 8,193 `413` with no tool call logged and readers 0; extras in `_meta`; the 87,349-empty-object body; batch of two and with leading spaces/LF → batches `400`; 8,193-value batch → `413`; strings with 40 `[`/`{` and a key holding `[` at 8,192/32 deep reach the handler; `"a\\"` followed by an over-deep array and by 8,193 values → `413`; `\"` and `"` one value each; 40 `[` and `]]]]`+33 `[` → `413`; `{"a":1,,,}` and an unclosed string → SDK `400`; `text/plain` over a cap `413`, batch or trailing → problem `400`; trailing `,,,`, second call, `{"a":1}`, `{}{}` → not-one-value `400`, readers 0; trailing whitespace reaches the handler; pretty-printed at 8,192/8,193; `[ ]` one value). `FuzzScanAgrees` seeded with the table: when `json.Valid`, `scan` counts and depth equal those from `json.Decoder.Token` (keys not counted). `TestScanAllocs`: `testing.AllocsPerRun` over 256 KiB is 0. `TestM22DepthCap` (32 deep reaches, also with numbers deepest; 33 `413`, also in `_meta`). M16's batch case, M20's batch case (`afterSDK` never runs, no decode). Review Focus 1: `TestScanCloserEdges`.
- [ ] Run: fail. Implement. Run: pass; `go test ./pkg/mcp -run '^$' -fuzz FuzzScanAgrees -fuzztime 30s` finds nothing.
- [ ] Commit `mcp: body scan, trailing-value and batch refusals`.

### Task 11: `internal/measure` and the hook in the wrapper

**Files:** Create `pkg/mcp/internal/measure/measure.go`, `measure_test.go`, `CLAUDE.md`. Modify `pkg/mcp/handler.go` (`NewHandler`), `pkg/mcp/call.go`.

**Interfaces:**
- Produces (the design names `Current`, `Hook` and `SetReaders`; the rest is this plan's):
  - `var Current atomic.Pointer[Hook]`
  - `type Hook struct{ /* sync.Mutex-guarded */ }`
  - `func (this *Hook) SetReaders(f func() int)` — first registration kept.
  - `func (this *Hook) Readers() int` — 0 before registration.
  - `func (this *Hook) SetStandIn(result []byte)` — nil keeps the handler's result.
  - `func (this *Hook) Hold(n int)` — the next `n` results wait until `n` are in, then go together.
  - `func (this *Hook) Enter()` — the wrapper calls it once the slot is taken, before the handler.
  - `func (this *Hook) Entered() int` — handlers entered so far.
  - `func (this *Hook) Result(b []byte) []byte` — after a successful marshal of `Out`: returns the stand-in when one is set, else `b`, then waits on the hold. Not called for an error or a panic, so a hold is armed only over tools whose calls succeed (`RequestHeap`'s).
- `NewHandler`: `if h := measure.Current.Load(); h != nil { h.SetReaders(this.readerCount) }`. The wrapper loads `Current` once per call; nil → production path unchanged. The stand-in replaces the marshalled `Out` before the 262,144-byte check.

- [ ] **Failing tests.** `measure_test.go`: first `SetReaders` wins; `Hold(3)` releases three concurrent `Result`s together and none before; stand-in replaces; `Entered` counts `Enter`s. In `pkg/mcp`: `TestMeasureHookUnsetIsProduction` (with `Current` nil, M2's result and log line unchanged).
- [ ] Run: fail. Implement. Run: pass with `-race`.
- [ ] `measure/CLAUDE.md`: what `Current` is for; `CompareAndSwap(nil, h)` by `RequestHeap` alone, cleared with `Store(nil)` at zero readers and in `t.Cleanup`; imports one way; production pays one atomic load and a nil check per tool call, so a second hook needs its own design.
- [ ] Commit `mcp: internal/measure, the RequestHeap hook`.

### Task 12: `mcptest.Heaviest` (H1)

**Files:** Create `pkg/mcp/mcptest/mcptest.go` (package doc: test support, `_test.go` only, no `t.Parallel` beside `RequestHeap`), `heaviest.go`, `heaviest_test.go`.

**Interfaces:**
- Produces: `type Args struct{ Tool, Rule, Path string; Body json.RawMessage }`; `func Heaviest[In any](t testing.TB, tool string) []Args`.
- Consumes: `shape.Check`, `shape.JSONName`, `shape.Decodes`, `wire.ToolCall`.
- Decisions: on a `shape.Check` error, `t.Fatalf("%s", err)` before building anything. Values are counted with `json.Decoder.Token` over the built body (valid JSON, which M21's fuzz shows the scan agrees with), bytes as `len(wire.ToolCall(tool, body))`. Fill: add elements while values ≤ 8,192 and bytes ≤ 262,144; map keys are decimal indices zero-padded to one length `L`, then `L` raised to the largest that keeps bytes ≤ 262,144, never below the last index's digits. Paths: JSON names joined by `.`, `[0]` into a slice or array element, `["0"]` into a map value; a type read through arrays is not stepped into in the decodes-itself message path. `string` rule: first string field shallowest first, fill `(262,144 − F) / 2` `\"` rounded down.
- Failures through a `testing.TB`: H1 uses a `fakeTB` (embeds `testing.TB`, records `Fatalf`, then `runtime.Goexit`), driven on its own goroutine.

- [ ] **Failing tests** `TestH1Heaviest`, one subtest per H1 bullet with its exact message, path, body form and numbers (stop struct of 24 optional fields, 320 bytes: `{}` × fill at 8,192 values, body < 262,144 and passes the schema; one required `int` → `{"n":0}`; stop + `[]int` → two bodies with paths; `map[string]` stop → distinct equal-length keys; `IDs`/`Flags` → `0`s and `false`, keys within one key-length step of 262,144; 33 slices → more-than-32; `map[netip.Addr]bool` `m`, `[]time.Time` `at`, required `time.Time` `at`, `rows[0].when`, `map[string]time.Time`, required `[2]time.Time` `a`, `[]*time.Time` `p`, `[][2]time.Time` `x`, `map[string][2]time.Time` `m`, required `[2][2]time.Time` `a` → decodes-itself messages; key control `map[K]bool`; optional `*time.Time` beside `Name` → `{"name":""}`; `S string` tool `t` → 131,027 quotes, 262,143 bytes; `A [1]struct{ S []int }` required and optional → `{"a":[{"s":[0,…]}]}`, `Path` `a[0].s`; `Heaviest[int]` → `app.MCP tool t In is not a struct`; `map[int]string` field → no-schema message; embedded `D` → seventh-check message; neither collection nor string → smallest value; required nested struct → its required fields at smallest values). Each body also decoded through the tool's resolved schema and into `In`. Review Focus 5: `TestH1MapValuePath`.
- [ ] Run: fail. Implement. Run: pass.
- [ ] Commit `mcptest: Heaviest builds each tool's heaviest bodies`.

### Task 13: `mcptest.RequestHeap` (H2, H3)

**Files:** Create `pkg/mcp/mcptest/heap.go`, `heap_test.go`, `heap_internal_test.go`, `pkg/mcp/mcptest/CLAUDE.md`.

**Interfaces:**
- Produces: `type Heap struct{ Worst Args; PeakLive, GoalPeak, OSPeak, Baseline uint64 }`; `func (this Heap) Bound() uint64` (2 × 40 × `PeakLive` + `Baseline`); `func RequestHeap(t testing.TB, info mcp.Info, tools []mcp.Tool, args []Args) Heap` = `return requestHeap(t, discard{}, info, tools, args)`; `func requestHeap(t testing.TB, log logger.Logger, info mcp.Info, tools []mcp.Tool, args []Args) Heap`; `type discard struct{}` (four no-op `logger.Logger` methods).
- Consumes: `measure.Current`/`Hook` (Task 11), `authtest`, `auth.NewService(config, log)`, `mcp.NewHandler(log, info, tools)`.
- Decisions the design does not fix:
  - Order: `CompareAndSwap(nil, h)` (else fail with the already-running message) → `t.Cleanup(Store(nil))` → build the handler (so `SetReaders` binds it) → listener → serve.
  - Listener: server `SO_SNDBUF` 16 KiB on accepted conns, `WriteTimeout` 15 s; non-reading clients dial with `SO_RCVBUF` 16 KiB and write the request raw, never reading. Without small buffers the kernel takes each answer whole and the places empty at once (Scaling "Memory"), so H3's 40 is never reached.
  - Subjects `s1`…`s5`, tokens from `authtest` RS256.
  - Stand-in for a non-`given` body: `{"s":"` + 131,066 × `\"` + `"}`; for `given`, `SetStandIn(nil)`.
  - Per request: `debug.SetGCPercent(1)`, `runtime.GC()`, read `/gc/heap/live:bytes` as the floor, sample it every 100 µs while the request runs; `PeakLive` = max − floor. `Entered()` must rise by one, else `t.Fatalf("mcptest: tool %s %s body did not reach the handler: status %d", …)`. Restore GC percent before the full-places phase.
  - Full places: `Baseline` = `/memory/classes/total:bytes` before the first request (after `runtime.GC()`). Worst shape: 8 non-reading clients from `s5`, wait `Readers() == 8`; `Hold(32)`; 32 reading clients from `s1`–`s4`; sample `/gc/heap/goal:bytes` and `/memory/classes/total:bytes` from the first send; record only once `Readers() == 40` has been seen; wait for the 32 answers; close the 8; wait `Readers() == 0`; `Store(nil)`.

- [ ] **Failing tests.** `TestH2Worst` (stop vs 8-byte tools → `Worst` names the stop's tool, `values`, `PeakLive` within Scaling's 4.17–5.32 MiB; `IDs`/`Flags` → `Worst` is `flags` with `PeakLive` above `ids`'s; a schema-failing body fails the calling test via `fakeTB`). `TestH3FullPlaces` (figures only after readers 40; after return `Readers` 0 and `measure.Current.Load() == nil`; `given` keeps the handler's result, a `Heaviest` body gets the cap result; a second `RequestHeap` while one runs fails with the message and the first completes). Internal: `TestH3RequestHeapUsesLogger` (counting logger, `n` calls → ≥ `n` `tool call` lines); `TestH3DiscardKeepsNothing` (`weak.Make` per method, nil after `runtime.GC()`; an appending logger keeps it).
- [ ] Run: fail. Implement. Run `go test ./pkg/mcp/mcptest -count=1 -race`: pass.
- [ ] `mcptest/CLAUDE.md`: every bullet Delivery lists for it.
- [ ] Commit `mcptest: RequestHeap measures one request and every place full`.

### Task 14: `app` — new registration checks, `skipConnector`, D6, M23's app case

**Files:** Modify `app/router.go`, `app/app.go`, `app/CLAUDE.md`. Test: `app/connector_test.go` (new functions), `app/memlimit_test.go` (new).

**Interfaces:**
- Produces:
  - `func mountConnector(router *mux.Router, entry *mcpRoute, signIn auth.Service, log logger.Logger, singletons map[reflect.Type]reflect.Value) *mux.Route` (nil with no entry).
  - `func connectorMatch(router *mux.Router, route *mux.Route) func(*nethttp.Request) bool` — nil for a nil route; else true when `route.Match` matches and `router.Match` picks `route` first.
  - `App.isConnector func(*http.Request) bool`.
  - `func skipConnector(isConnector func(*http.Request) bool, timeout pkghttp.Middleware) pkghttp.Middleware` in `app/app.go`; `Handler()` uses it only when `isConnector` is non-nil, else today's `pkghttp.TimeoutMW(10*time.Second)`.
- Check order in `mountConnector`: sign-in; memory (`os.Getenv("ENV") == "PRODUCTION"` and `debug.SetMemoryLimit(-1) == math.MaxInt64`); `/`; parse (`mux.NewRouter().Path(p).GetError()` on a throwaway router, `<error>` its text); clean (`strings.Contains(p, "%")` or `cleanPath(p) != p`, `cleanPath` = `path.Clean` keeping a trailing slash); public; clash; then as at 4961b6d.

- [ ] **Failing tests.** `TestM14PathChecks`: `/mcp{` → `app.MCP path /mcp{ does not parse as a route: mux: unbalanced braces in "/mcp{"`; `/a//b`, `/a/../b`, `/mcp%2F` → clean-path message; controls `/mcp/` and `/{x}` start. `TestD6MemoryLimit` (production config in `config.yml`, `t.Setenv("ENV","PRODUCTION")`, https sign-in values, fake postgres; restore the limit `debug.SetMemoryLimit` first returned): no limit → the message; 400 MiB → starts; outside production no limit → starts; production, no limit, no `app.MCP` → starts. `TestM23AppSkipsTimeout`: `Handler()` on a real listener, 10 s write timeout, 16 KiB buffers both ends, connector at `/mcp` whose tool fills the 256 KiB cap once a gate opens; one subject's 8 non-reading clients, counter in the test's own tool reaches 8 → open the gate → 9th `503 connector busy`; wrapping handler counts 8 returns within 5 s after the clients close; then `200`; an `app.Spec` route sees a deadline about 10 s ahead; a `POST /mcp` `Host("a.example")` route asked with that host also sees it; an app without `app.MCP` builds today's chain. Re-run `TestA18ConnectorOnlyApp`, `TestM14ClashCheckLimit`, M15.
- [ ] Run: fail. Implement. Run `go test ./app -count=1 -race`: pass.
- [ ] `app/CLAUDE.md`: third entry kind, the clash check's limit, `skipConnector` in the `TimeoutMW` slot, and the chain paragraph (:27-45).
- [ ] Commit `app: parse, clean-path and memory-limit checks; the connector skips TimeoutMW`.

### Task 15: L2 at revision 30

**Files:** Test: `app/connector_test.go` (new function `TestL2RequestIDAndDecodeMarkers`; keep `TestL2ErrorTypesBounds`).

**Interfaces:** Consumes Tasks 3, 8, 14. Test-local `type driverError struct{ Message string }` whose `Error()` returns `ERROR: invalid input syntax for type uuid: "<marker>"`; no pgx import.

- [ ] **Failing test:** markers in an argument and a result on success, schema failure, handler error and panic, each with `X-Request-Id` set to L1's two markers; `987654321.0` for an `int`; an `UnmarshalJSON` error quoting a marker; `1e400`; a 2,000-digit number starting with a digit marker (`invalid arguments`); `fmt.Errorf("lookup %s: %w", in.Marker, err)` and `driverError` (log holds `app.driverError`'s `%T` name, not the marker); integer marker as an index, absent in decimal and hex; the schema-failure field's marker allowed only in that result's text; walk bounds (1,000-deep → 8 names + `, ...`; self-`Unwrap`; `errors.Join` → `*errors.joinError`; 8 long ASCII type names → exactly 512 bytes ending `...`; panic 40 deep → 32 frames).
- [ ] Run: passes or fails per case; every case must pass once Tasks 3, 8 and 14 are in. If it passes at once, break the decode text locally to see it fail, then restore.
- [ ] Commit `app: L2 covers request ids and decode failures`.

### Task 16: B1 and B2

**Files:** Modify `pkg/mcp/bench_test.go`. Create `pkg/mcp/heap_bench_test.go` (package `mcp_test`).

**Interfaces:** Consumes `mcptest.RequestHeap`, `wire` (Tasks 4, 13).

- [ ] B1 `BenchmarkToolCall` sub-benchmarks: `call_RS256`, `call_ES256`, `tools_list`, `values_8191`, `body256KiB_result256KiB`, `scan_256KiB`; handler and sign-in get `logger.NewService()`. Run: `go test ./pkg/mcp -run '^$' -bench BenchmarkToolCall -benchmem -cpu 1 -count 1`.
- [ ] B2 `BenchmarkRequestHeap`: framework tools for `both`, `result`, `values` (8,191 values: 4,091 one-key objects and a string filling 256 KiB, into `[]*int`; the output says ~8 bytes per value), `args`, as `given`; one `RequestHeap` call whatever `b.N`; `b.Logf` each figure in MiB, `VmHWM` from `/proc/self/status` or `VmHWM unavailable: no /proc/self/status`, and the three comparisons with PASS/FAIL: `PeakLive ≤ 3.82 MiB`, `GoalPeak ≤ 305.6 MiB + Baseline`, `Bound() ≤ 400 MiB`. Run: `go test ./pkg/mcp -run '^$' -bench BenchmarkRequestHeap -benchtime 1x -count 1`.
- [ ] Save both outputs for the PR description. A B2 figure over its bound stops the PR: report, do not tune the bound.
- [ ] Commit `mcp: B1 at the merged code, B2 through mcptest`.

### Task 17: Docs

**Files:** `pkg/mcp/CLAUDE.md` (rewrite in full), `docs/BEST_PRACTICES.md`, `app/tool/CLAUDE.md`, `CLAUDE.md` (root).

**Interfaces:** none.

- [ ] `pkg/mcp/CLAUDE.md` holds every point Delivery lists for it: places and their two holds, slots, batch and trailing-value refusals, the cut through `Buffered` and `callDeadline`, only `TestMain` writes `afterSDK` (tests register a run), decode texts, a self-decoding type is the app's and `Heaviest` refuses it (exact message), the seven shape checks, small elements / optional parts behind pointers, `tool call` vs `tool panic` (never both), an app logs error text itself.
- [ ] `docs/BEST_PRACTICES.md` §4: 512 MiB host, `GOMEMLIMIT=400MiB`, the production startup check; `mcptest.RequestHeap` over `Heaviest`'s bodies before an app with a connector deploys, `Bound()` ≤ 400 MiB; at :259 the connector's timeout is `pkg/mcp`'s.
- [ ] Re-read `app/tool/CLAUDE.md` and the root golden flow against Fit "New" (five tool-set rules; flow names `app.MCP` and `auth.NewService`).
- [ ] Commit `docs: connector at design revision 30`.

### Task 18: Verification

**Files:** none.

- [ ] CI list in full; `go test ./... -count=1 -race -v 2>&1 | grep -E '^(=== RUN|--- (PASS|FAIL))'` names every T, H, M, R, D6, L1, L2, A18 test; C1: every test on main passes unchanged.
- [ ] Gap table re-walked: every Delivery item and test id has a commit.
- [ ] PR description: `Design: docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md §3`; M1's `tools/list` body; B1 beside Scaling's "Hot path" figures; B2 beside its three bounds.
