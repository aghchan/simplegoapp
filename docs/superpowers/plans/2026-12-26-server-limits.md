# Server-Wide Limits Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every app on the framework is limited, with no code, in what one connection, request, answer and caller may cost it and in how many requests run at once, and stops cleanly on `SIGTERM`. Each limit can be changed by config.

**Architecture:**
- `pkg/http` gains the pieces, each usable alone: `NewLimits` (config), `Limiter` (rate and places), `CallerAddress`/`CallerKey` (the caller's address), `LimitSizes` (body and answer), `LimitListener` (connections) and `BodyGrace` (an unread body). `Buffered`, `bufferedWriter` and `Controller` change a little.
- `app/app.go` reads the limits in `NewApp`, builds one address limiter and one subject limiter, and places the layers in `Handler()`. Outermost first, new layers in bold: `logPathMW` (apps with pages), **`BodyGrace`**, `RequestID`, `RequestLogger`, `Recover`, `CORS`, **caller address**, **address limit**, the timeout slot (`TimeoutMW`, then **`LimitSizes`**), the auth slot, **subject limit**, the inner handler.
- `Run` serves on a `LimitListener` with header and idle times, and ends with `Shutdown`.
- `pkg/auth` gives one address at most 15 of the 60 sign-in exchanges a minute.
- Tasks 1-5 build `pkg/http` with nothing in `app` using it. Tasks 6-7 wire the chain, 8 the sign-in share, 9 `Run`, 10 measures memory, 11 documents, 12 joins the web sessions build.

**Tech Stack:** Go 1.25 standard library (`net/http`, `hash/maphash`, `net/netip`, `syscall`, `os/signal`); `gorilla/mux` v1.8.1 and `gorilla/websocket` v1.5.3, both already used. No new module.

**Spec:** `docs/superpowers/specs/2026-12-25-server-limits-design.md` §1

## Global Constraints

**Branch and files**
- Work only in `/home/user/sga-limits`, branch `claude/sleepy-babbage-yagb39-limits`. Never push, never open a pull request: the coordinator does both.
- Nothing under `docs/superpowers/specs/` changes. No plan file already on main changes. `go.mod` and `go.sum` do not change.
- One commit per task, with the message the task gives, ending with exactly these two lines:
  - `Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>`
  - `Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm`

**Code**
- Receivers are named `this`. Read the CLAUDE.md of each directory you touch first. A comment says why, not what; each exported name gets a doc comment.
- Every refusal is RFC 9457 problem+json through `apierror`. No log line this work adds holds an address, a hash of one, a header's value, a subject, a body or a query.
- `pkg/http` never imports `pkg/auth` or `app`.
- This plan gives signatures, rules and tests. Write the smallest body that satisfies them.

**The refusals**, used by many tests ("the 429", "the 503", "the 413", "the oversize 500"):

| Name | Status | `code` | `detail` | `Retry-After` |
|---|---|---|---|---|
| the 429 | 429 | `too_many_requests` | `too many requests` | `1` |
| the 503 | 503 | `unavailable` | `server busy` | `1` |
| the 413 | 413 | `payload_too_large` | `request body too large` | none |
| the oversize 500 | 500 | `internal` | `internal server error` | none |

A test that names one asserts the status, `Content-Type: application/problem+json`, `code`, `detail` and the header's presence or absence.

**Order of refusals:** the 429 or 503 for an address, whatever the body; then the 413 for a declared length, signed in or not; then the `401`; then the 429 for a subject. A chunked body gets its 413 when the handler reads past the limit.

**The rule for a place** (design, **Limiter**, Does 5; it is fuller than goal 3's sentence and wins over it): either limit's place is held until the handler has returned **and** the answer is written or cut, whichever is later.

**Tests**
- Test functions are named `TestLimits<id><Words>`, `<id>` being the design's test id, so none collides with the existing `TestA1…`, `TestC1…` and `TestD6…`.
- No `t.Parallel`. Never skip, disable or weaken a test. A test that needs Linux is in a `_linux_test.go` file.
- Wait on a condition (channel, or `waitFor`, app/connector_test.go:1778) and never on a bare sleep, except where a test asserts that nothing happens for a time.
- Before each commit: `go build ./... && go vet ./... && gofmt -l .` (prints nothing) and the packages touched with `go test <packages> -count=1`. The full `-race` suite runs once, after the review fixes, with the rest of CI: `go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...`, `make check-api`, `go test ./... -count=1 -race`.
- `TestH2Worst` and `TestH3*` in `pkg/mcp/mcptest` can miss their 10 s bound on a loaded machine: re-run that package alone before calling it a failure.

## Plan rulings

Where the design leaves a choice to the builder:

1. **Files:** `pkg/http/limits.go` (config, `Limiter`, caller address), `sizes.go` (`LimitSizes`), `listener.go` with `listener_linux.go` and `listener_other.go`, `grace.go`. Why: each has one job, and only two functions need Linux.
2. **The caller's address is a middleware of its own, outside the address `Limiter`.** It writes the key to the context; the limiter's key function reads it with `CallerKey`. An exempt request gets no key, so the limiter lets it pass. Why: a `Limiter` that also wrote a key would have to know which of its two uses it is.
3. **The two limiters meet through the place in the context.** The address `Middleware` puts its place there; a `Middleware` that finds a place already in its request's context adds a second hold to its own and gives the outer place the drop to run. When the outer one has already returned, it takes no second hold. Every drop is deferred.
4. **`Buffered` drops its hold just before it reports on `done`,** not in a `defer` that runs after it. Why: otherwise a client that has its whole answer can send its next request while the goroutine still holds the place, and with 1 place it meets a 429. The address `Middleware`'s own hold covers the write that follows.
5. **The missing-header Warn is behind a `sync.Once` on `App`.** There is one `App` a process. A package-level one would let only the first test of a process see the line.
6. **`LimitListener` reads the 15 s wait, a package variable, once when it is made.** N7 sets it to 1 s before that call. The body grace's 250 ms is a constant: no test changes it.
7. **`Run` is `net.Listen` plus an unexported `serve` that takes the listener and a context.** H, D and F tests call `serve` on a loopback listener. D3 runs `Run` itself in the test process. D4, D5, F1, F2 and F3 re-run the test binary: the test starts `os.Args[0]` with `-test.run=^<own name>$` and `LIMITS_CHILD=<id>` set, and takes its child branch when it sees that variable.
8. **A `RemoteAddr` that is no address gives the key `unknown`,** never `""`, which would lift the limit.
9. **`limits_helpers_test.go` in `app` has its own config struct.** `pagesConfig` does not change, so an app built from it shows what an app with no limit key gets.

## Review Focus

1. **A place leaks or is given back early.** A panic unwinds two `Middleware`s; a cut and a return can coincide. Tests: `TestLimitsNestedPlaces`, `TestLimitsS1CutAndReturn` (Task 2), A2 and S1 through an app (Tasks 6, 7).
2. **A layer in the wrong place.** Sizes ahead of auth and inside `TimeoutMW`; pages, the callback and the connector never meet sizes; the connector meets neither limiter. Tests: B1 and P1 (Task 7).
3. **The exemption for `GET /health` widened** by a prefix or by ignoring the method. Test: A4 through an app (Task 6).
4. **An address believed when it should not be.** Only the last value's last part counts, trimmed. Test: A5 (Task 2).
5. **A slot of the listener freed twice or never.** Tests: N1, N4, N7 (Task 4).
6. **Body grace harming an honest connection:** a later request on it starts cancelled, a websocket loses its reads. Tests: N3, N5 (Task 5).
7. **A log line that names a caller.** Tests: A8 (Task 6), E2 (Task 8).
8. **A nil `light` after the web sessions build merges:** it compiles and refuses ordinary page loads. Test: A9's second half (Task 12).

---

### Task 1: The config keys and `TooMany` (C1; the unit part of P1)

**Files:**
- Create: `pkg/http/limits.go`, `pkg/http/limits_test.go`
- Modify: `pkg/http/apierror/apierror.go`, its test file, `pkg/http/CLAUDE.md`

**Interfaces — produces:**

```go
// apierror
func TooMany(detail string) *Error // 429, too_many_requests

// pkg/http
type Limits struct {
	ClientIPHeader  string
	Connections     int
	HeaderBytes     int
	HeaderSeconds   int
	IdleSeconds     int
	BodyBytes       int
	ResponseBytes   int
	InFlight        int
	AddressInFlight int
	AddressRate     int
	AddressBurst    int
	SubjectInFlight int
	SubjectRate     int
	SubjectBurst    int
	ShutdownSeconds int
}
func NewLimits(config map[string]interface{}) Limits
```

| Key | Field | Default | Range |
|---|---|---|---|
| `limit_client_ip_header` | `ClientIPHeader` | `""` | text |
| `limit_connections` | `Connections` | 128 | 1 to 65536 |
| `limit_header_bytes` | `HeaderBytes` | 16384 | 1024 to 1048576 |
| `limit_header_seconds` | `HeaderSeconds` | 5 | 1 to 15 |
| `limit_idle_seconds` | `IdleSeconds` | 120 | 1 to 3600 |
| `limit_body_bytes` | `BodyBytes` | 16384 | 1 to 67108864 |
| `limit_response_bytes` | `ResponseBytes` | 1048576 | 1 to 67108864 |
| `limit_in_flight` | `InFlight` | 20 | 2 to 65536 |
| `limit_address_in_flight` | `AddressInFlight` | the rule below | 1 to 65535 |
| `limit_address_rate` | `AddressRate` | 20 | 1 to 1000000 |
| `limit_address_burst` | `AddressBurst` | 100 | 1 to 1000000 |
| `limit_subject_in_flight` | `SubjectInFlight` | the rule below | 1 to 65535 |
| `limit_subject_rate` | `SubjectRate` | 10 | 1 to 1000000 |
| `limit_subject_burst` | `SubjectBurst` | 40 | 1 to 1000000 |
| `limit_shutdown_seconds` | `ShutdownSeconds` | 20 | 1 to 300 |

**Rules:**
- Absent, `""` and the integer 0 give the default. A value is a whole number, as an integer or as text; the text `"0"` is refused like any other bad value.
- Default of both in-flight shares: 8, or two fifths of `InFlight` rounded down and at least 1 when that is less. The subject's default is this rule, **not** the value of `limit_address_in_flight`.
- A bad value panics with exactly `<key> must be a whole number from <min> to <max>`. Then an address share not below `InFlight` panics with `limit_address_in_flight must be below limit_in_flight`, and after it a subject share with `limit_subject_in_flight must be below limit_in_flight`.
- The numbers print with no thousands separator.

- [ ] **Step 1: Write the failing tests.**
  - `TestTooMany` (apierror): `TooMany("x")` is `Error{429, "too_many_requests", "x"}`; `Write` renders title `Too Many Requests`.
  - `TestLimitsC1Defaults`: `NewLimits(nil)` and `NewLimits(map[string]interface{}{})` equal a `Limits` literal with every default (shares 8 and 8). For each number key, `""` and `0` give the same.
  - `TestLimitsC1Values`: for each number key, its low end, its high end and one value between, as `int` and as text, land in the named field and change no other. For the two shares set `limit_in_flight` to 65536 beside them; for `limit_in_flight` itself leave the shares to the next test but one. `limit_client_ip_header: "CF-Connecting-IP"` lands in `ClientIPHeader`.
  - `TestLimitsC1Panics`: for each number key, `"0"`, `"x"`, `1.5`, one below the range (as text when the range starts at 1) and one above panic with the exact message.
  - `TestLimitsC1Shares`: `limit_in_flight` alone at 14 gives 5 and 5; at 8, 3 and 3; at 2, 1 and 1; at 64, 8 and 8. `limit_address_in_flight` 3 with the rest unset gives a subject share of 8. Address share 20 with 20 places panics with its own name; subject share the same; both bad names the address key.
- [ ] **Step 2: Run them.** `go test ./pkg/http/... -run 'TestLimitsC1|TestTooMany' -count=1`. Expected: undefined `NewLimits`, `TooMany`.
- [ ] **Step 3: Implement.** The struct's doc comment says each `int` is in its key's own unit.
- [ ] **Step 4: Run them again.** Expected: PASS.
- [ ] **Step 5: Document.** `pkg/http/CLAUDE.md` gains a section "Limits (limits.go)": `NewLimits` with the meaning of absent, `""` and 0, the two panics, and `apierror.TooMany` beside `Unavailable` and `TooLarge` (the caller sets `Retry-After`). Tasks 2-5 add to this section.
- [ ] **Step 6: Commit.** `http: config keys for server-wide limits`

---

### Task 2: `Limiter`, `Buffered`'s hold, and the caller's address (A4, A5, A9 first half, A10; the unit parts of A1, A2, S1)

**Files:**
- Modify: `pkg/http/limits.go`, `pkg/http/middleware.go` (`Buffered`), `pkg/http/CLAUDE.md`
- Create: `pkg/http/limiter_test.go`

**Interfaces**
- Consumes: `apierror.TooMany`, `apierror.Unavailable`.
- Produces:

```go
type Limiter struct{ /* one mutex, the count of places, 4,096 buckets */ }
func NewLimiter(total, each, rate, burst int, key func(*http.Request) string, light func(*http.Request) bool) *Limiter
func (this *Limiter) Middleware(next http.Handler) http.Handler
func (this *Limiter) take(key string, light bool, now time.Time) (*place, error) // tests pass times in

func CallerAddress(header string, exempt func(*http.Request) bool, absent func()) Middleware
func CallerKey(ctx context.Context) (key string, named bool)
```

**Rules, `Limiter`:**
- `total` 0 is no server-wide count. Key `""` passes the request on untouched. A nil `light` means none is light.
- The bucket is `maphash` of the key, with a seed made by `NewLimiter`, modulo 4,096. It holds a count, a balance and a time, 40 bytes at most; the array is a field, so memory is fixed.
- Refill at `rate` a second up to `burst`; a new bucket is full. A `now` before the bucket's time adds nothing and does not move it back.
- Refuse, in this order: no whole token, the 429; not light and `each` places held, the 429; not light and `total` places held, the 503. A refusal spends no token and takes no place, and sets `Retry-After: 1`. No log line.
- Else spend a token. Not light: take a place, put it in the request's context and run `next`. Light: run `next` with no place.
- `Middleware`'s own hold is dropped by a `defer`, so a panic, `http.ErrAbortHandler` included, drops it and goes on up. With an outer place in the context, ruling 3 applies.

**Rules, `Buffered`:** takes a hold on the place in its own request's context before it starts its goroutine and drops it per ruling 4, on every way out of the goroutine. With no place in the context (`pkg/mcp`) it behaves as today.

**Rules, `CallerAddress`:**
- `exempt(r)` true: `next` with nothing stored. A nil `exempt` exempts none.
- With `header` non-empty and present: the text after the last comma of its last value, spaces trimmed. If that parses as an IP address it is the key and `named` is true. Otherwise `RemoteAddr`'s address, `named` false, and `absent()` is called when `header` is non-empty; `absent` gets no argument, so it cannot log a value.
- An IPv4 address is the key whole; an IPv4-mapped one as IPv4; an IPv6 one by its first 64 bits, zone dropped. Ruling 8 covers the rest.
- `CallerKey` returns `"", false` where nothing was stored. No other function writes that value.

- [ ] **Step 1: Write the failing tests** in `limiter_test.go`.
  - `TestLimitsA4Rate`: burst 3, rate 1, fixed time `t0`: three takes pass, the fourth and nine more are the 429; at `t0+1s` exactly one passes. At `t0-1s` nothing is gained. Refusals spend nothing: after the ten refusals the `t0+1s` take still passes.
  - `TestLimitsA9Light`: total 2, each 1, rate 1, burst 100, both places held by keys `b` and `c`: 100 light takes for `a` at `t0` pass, the 101st is the 429; `d` still has its 100. A non-light take for `a` before its tokens are gone is the 503.
  - `TestLimitsPlaces`: each 2, total 3: a third for one key is the 429, another key passes, the next key is the 503; freeing one admits one. Key `""` is never refused and takes no place.
  - `TestLimitsRefusal`: through `Middleware`, the 429 and the 503 of the table with `Retry-After: 1`, `next` not called.
  - `TestLimitsA2Holds`: `Middleware` around `TimeoutMW(100 ms)` with a handler that ignores its context: after the `504` the place is still counted; after the handler returns the count is 0. The same when the request's context is cancelled (the client hung up). A handler that panics, and one that raises `http.ErrAbortHandler`: the panic reaches the caller and the count is 0 at once.
  - `TestLimitsNestedPlaces`: `address.Middleware(Buffered(100 ms, nil)(subject.Middleware(h)))`. A request cut at the budget keeps both places until `h` returns, then both are 0. With a `ResponseWriter` whose `Write` blocks, after `h` has returned both are 1; when the write ends both are 0. Five panics in a row with `subject` at 1 place leave both at 0. A light request, and a subject limiter with no outer place, work alone.
  - `TestLimitsS1CutAndReturn`: the same chain with a 2 ms budget and an `h` that returns when its context ends, 500 requests over 8 goroutines: both limiters end at 0 places. It must be clean under `-race`.
  - `TestLimitsA10UnreadAnswer`: a real `http.Server` with `WriteTimeout` 1 s and a listener that sets a small send buffer (`smallSendListener`, app/connector_test.go:1766, shows how), `Limiter` with 1 place each, `TimeoutMW`, a handler that answers 1 MiB; the client sets `SO_RCVBUF` 4096 before it connects and does not read. After the handler has returned a second request is the 429. In one subtest the client reads and then a request is served; in the other it never reads and a request is served once the write has timed out, within 3 s.
  - `TestLimitsA5Address`, a table over `CallerAddress` and `CallerKey`, `RemoteAddr` `192.0.2.7:1234`, header `X-Test-IP`. `absent` is counted.

    | Case | Key | named | `absent` calls |
    |---|---|---|---|
    | header unnamed, sent | `192.0.2.7` | false | 0 |
    | named, absent | `192.0.2.7` | false | 1 |
    | named, empty | `192.0.2.7` | false | 1 |
    | last value `203.0.113.9,` | `192.0.2.7` | false | 1 |
    | one line `198.51.100.1, 203.0.113.9` (with the space) | `203.0.113.9` | true | 0 |
    | two lines `198.51.100.1`, `203.0.113.9` | `203.0.113.9` | true | 0 |
    | `not-an-address` | `192.0.2.7` | false | 1 |
    | `2001:db8:1:2::1` and `2001:db8:1:2:ffff::9` | one key for both | true | 0 |
    | `2001:db8:1:2::1` and `2001:db8:1:3::1` | two keys | true | 0 |
    | `::ffff:203.0.113.9` | `203.0.113.9` | true | 0 |
    | `RemoteAddr` `pipe`, header unnamed | `unknown` | false | 0 |
    | `exempt` true, header good | `""` | false | 0 |

    `CallerKey(context.Background())` is `"", false`.
- [ ] **Step 2: Run them.** `go test ./pkg/http -run 'TestLimits' -count=1`. Expected: undefined names.
- [ ] **Step 3: Implement** the limiter, then `CallerAddress`, then the two changes in `Buffered`.
- [ ] **Step 4: Run** `go test ./pkg/http ./pkg/mcp -count=1 -race`. Expected: PASS. Then remove the second hold in `Middleware`, see `TestLimitsNestedPlaces` fail, and put it back.
- [ ] **Step 5: Document** in `pkg/http/CLAUDE.md`: the rule for a place, quoted as above; that a handler that never returns keeps its place; that `Buffered` holds the place it finds; that `CallerKey` never returns a subject and is empty where the address limit did not apply.
- [ ] **Step 6: Commit.** `http: a limiter of rate and places, and the caller's address`

---

### Task 3: Size limits and the socket writer (B2, B4; the unit parts of B1, B3, A12)

**Files:**
- Create: `pkg/http/sizes.go`, `pkg/http/sizes_test.go`
- Modify: `pkg/http/middleware.go` (`bufferedWriter`), `pkg/http/http.go` (`Bind`, `ParseBody`, `Problem`, `Respond`, `Upgrade`, `ReadSocket`, `writeSocket`), `pkg/http/CLAUDE.md`

**Interfaces — produces:** `func LimitSizes(body, response int, log logger.Logger) Middleware`. `writeSocket(conn *websocket.Conn, out <-chan []byte)` and every `Controller` method keep their signatures.

**Rules:**
- A `Content-Length` over `body`: the 413, `next` not run. Else the body is wrapped in `http.MaxBytesReader`, and `body` goes on the request's context for `Upgrade`.
- The answer limit is a maximum on the `bufferedWriter` the request already has: a `Write` that would pass it is refused whole and the buffer is marked over. When `next` returns, an over answer, its headers included, becomes the oversize 500, with one Error line `response too large` holding `request_id` and `limit`.
- A request whose writer is not a `bufferedWriter` (the websocket bypass) gets a buffer of the same kind that passes `Hijack` through. Once hijacked, nothing is flushed.
- `Bind`, `ParseBody` and `Problem` turn an error that wraps `*http.MaxBytesError` into the 413, before any log line. Their other errors are unchanged.
- `Respond` logs no `encoding response` line for a write the buffer refused.
- `Upgrade` calls `SetReadLimit` with the context's body limit, and sets none when it is absent. `Controller` gains no field.
- `ReadSocket`, on `websocket.ErrReadLimit`, logs one Warn `socket message too large` with no other key in place of its Error line, and returns the error.
- `writeSocket`, once a write has failed, goes on receiving from `out` and discards, until `out` is closed. It logs nothing and sets no deadline.

- [ ] **Step 1: Write the failing tests** in `sizes_test.go`, over `Buffered` and `LimitSizes(100, 1000, log)` unless a case says otherwise.
  - `TestLimitsB1Body`: through `Bind` and `ParseBody`, 100 bytes of JSON decode; 101 declared, and 101 chunked with the last bytes inside the JSON value, are the 413; so is a 101-byte chunked body a handler reads with `io.ReadAll` and passes to `Problem` wrapped by `fmt.Errorf("%w")`. No `parsing payload`, `unhandled error` or Error line, and on a request with a logged path no line holds the body or the query. With `LimitSizes(16384, …)`, 16,384 bytes of `[0,0,…]` bound into a slice of structs give `400` `malformed request body`.
  - `TestLimitsB4NotRun`: a handler that never reads its body does not run for `Content-Length` 101; the caller gets the 413.
  - `TestLimitsB2Answer`: 1,000 bytes arrive whole with the handler's status and headers. 1,001 in one write, and 600 then 600, are the oversize 500 with neither the handler's `Set-Cookie` nor its `X-Test`, and exactly one `response too large` line with `limit` 1000. Through `Respond` that line is the only Error line.
  - `TestLimitsB5Upgrade`: with `Upgrade: websocket` and no handshake, over `TimeoutMW`: both limits hold and an answer under the limit arrives unchanged, status and headers included.
  - `TestLimitsB3Message`: on a real server, a message of 100 bytes is read; one of 101 closes the socket with code 1009, writes one Warn `socket message too large` with no keys and no Error line. A handler that calls `conn.SetReadLimit(200)` after `Upgrade` reads 150. `Upgrade` with no limit in the context reads 100,000.
  - `TestLimitsA12Writer`: `writeSocket` on a goroutine with a client that has gone: 1,000 sends to `out` all complete within 1 s; after `close(out)` the goroutine has ended within 1 s.
- [ ] **Step 2: Run them.** Expected: undefined `LimitSizes`; `TestLimitsA12Writer` times out on the send.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./pkg/http ./pkg/mcp ./app -count=1`. Expected: PASS.
- [ ] **Step 5: Document** in `pkg/http/CLAUDE.md`: where each limit applies and what it answers; that pages keep 64 KiB and 1 MiB and the connector 256 KiB each way; that a handler may call `conn.SetReadLimit(n)` before its first read; that `SendMessage` does not report a lost message, so a socket handler that only sends must also read, in a goroutine of its own, and return when that read fails.
- [ ] **Step 6: Commit.** `http: limits on body, answer and socket message, and a socket writer that drains`

---

### Task 4: The connection limit (N1, N2, N4, N6, N7)

**Files:**
- Create: `pkg/http/listener.go`, `pkg/http/listener_linux.go`, `pkg/http/listener_other.go` (`//go:build !linux`), `pkg/http/listener_test.go`, `pkg/http/listener_linux_test.go`
- Modify: `pkg/http/CLAUDE.md`

**Interfaces — produces:**

```go
func LimitListener(l net.Listener, n int) net.Listener

var closeWait = 15 * time.Second // read once by LimitListener

// listener_linux.go; in listener_other.go the first does nothing, the second returns 0
func shortQueue(l net.Listener)
func unsent(conn *net.TCPConn) int
```

**Rules:**
- At most `n` accepted connections, each counted until it is closed. `Accept` waits for a slot before it accepts, and `Close` of the listener ends that wait with `net.ErrClosed`. An `Accept` that fails gives its slot back. A second `Close` of a connection frees nothing more.
- Each TCP connection gets `SetReadBuffer(64 << 10)` and `SetWriteBuffer(64 << 10)`. The returned connection has `CloseWrite`, passed through.
- `shortQueue` finds the socket through `syscall.Conn`, sets `SO_RCVBUF` to 8 KiB and calls `listen` again with 128. `unsent` reads `TIOCOUTQ` with `syscall` and `unsafe`: `golang.org/x/sys` would change `go.mod`.
- `Close` of a connection with unsent bytes ends the sending side, ends any read or write in progress by a deadline of now, returns, and keeps the slot. A goroutine checks after 5, 10, 20, 40, 80 and then every 100 ms; when the client has the bytes it closes the connection, and at `closeWait` it discards them (`SetLinger(0)`, then `Close`). Either way it then frees the slot.
- A failed buffer, queue or `TIOCOUTQ` call is ignored, and the connection closes at once. Nothing is logged.

- [ ] **Step 1: Write the failing tests.**
  - `TestLimitsN1Cap`: n 2, both held: a third client gets no answer for 300 ms, then one once a connection closes. With the third still waiting, `Close` of the listener makes `Accept` return within 1 s, and `Server.Shutdown` returns.
  - `TestLimitsN1Slots`: n 1, over a listener whose first `Accept` returns an error: the error is passed on and the next `Accept` succeeds. That connection closed twice admits one more and not two.
  - `TestLimitsN4AllFail`: n 1, over a closed `*net.TCPListener` in a wrapper whose `Accept` returns an already closed `*net.TCPConn`: `Accept` returns it with no error; after its `Close` a second `Accept` returns within 1 s.
  - `TestLimitsN2Buffers` (Linux): `getsockopt` on the accepted connection reads 131072 for `SO_SNDBUF` and `SO_RCVBUF`. It logs `TCP_WINDOW_CLAMP` and the kernel's release and asserts nothing about them: kernels differ.
  - `TestLimitsN6Queue` (Linux): `LimitListener(l, 128)` under an `http.Server`, 128 connections held and silent, 1,000 more dialled and writing without pause: 3 s later `/proc/net/tcp` shows at most 130 established rows on the port with inode 0, none with more than 16,384 unread bytes.
  - `TestLimitsN7Closed` (Linux): `closeWait` 1 s (restored in a cleanup), n 4, 20 clients with `SO_RCVBUF` 4096 set before connect, each asking for 60 KiB with `Connection: close` and reading nothing. At 500 ms at least one server-side row, neither listening nor established, has a non-empty send queue; sampled every 5 ms there are never more than 4; all 20 requests reach the handler within 10 s. A client that starts to read before the wait is over gets all 61,440 bytes and a clean end.
  - `TestLimitsN7Prompt` (Linux): with `closeWait` 15 s and n 1, ten requests in turn with `Connection: close`, each read normally, take under 2 s in all.
  - `TestLimitsN7BlockedWrite` (Linux): n 1, `closeWait` 1 s: a server-side `Write` blocked on a client that reads nothing returns an error within 200 ms of `Close`; a second client is not accepted for 500 ms and is within 2 s.
- [ ] **Step 2: Run them.** Expected: undefined `LimitListener`.
- [ ] **Step 3: Implement.** Run N7 once with the unsent check returning 0 and see `TestLimitsN7Closed` fail, so the test is known to bite.
- [ ] **Step 4: Run** `go test ./pkg/http -count=1 -race`, then `GOOS=darwin go vet ./pkg/http ./app`: a consumer builds on macOS, and CI does not. Expected: PASS, and nothing printed.
- [ ] **Step 5: Document** in `pkg/http/CLAUDE.md`: what is counted and until when, what a client that has not taken its answer 15 s after the close loses, what is Linux only, and that `CloseWrite` must stay reachable or a `431` ends in a reset.
- [ ] **Step 6: Commit.** `http: a listener that bounds connections and what the kernel holds for them`

---

### Task 5: Body grace (N3, N5)

The case this layer is for: a proxy that waits for whole headers, reuses idle connections and passes a body on as it arrives. A refused caller then sends its headers and one byte a second, and without this layer net/http waits 15 s for that body, so nine such requests a second hold all 128 connections. N3 and N5 are its proof.

**Files:**
- Create: `pkg/http/grace.go`, `pkg/http/grace_test.go`
- Modify: `pkg/http/CLAUDE.md`

**Interfaces — produces:** `func BodyGrace(next http.Handler) http.Handler`

**Rules.** A request that declares no body and sends none goes on with its own writer. For any other, once, before the first `Write` goes to the server or when `next` returns, whichever is first:
1. A zero-length `Write` to the server's writer; stop on `http.ErrHijacked`.
2. `SetReadDeadline` 250 ms from now through `http.NewResponseController`; stop if it fails.
3. Read and discard at most 256 KiB of the body.
4. Clear the deadline only if that read met the body's end or `http.ErrBodyReadAfterClose`.

Its writer passes `Hijack` through and answers `Unwrap`. It works only as the outermost layer that wraps the writer, since `statusWriter` does not unwrap. Nothing is logged.

- [ ] **Step 1: Write the failing tests** in `grace_test.go`, on a real server with `ReadTimeout` 15 s and the chain `BodyGrace`, `RequestID`, `RequestLogger`, `Recover`, `CORS`, then what the case needs.
  - `TestLimitsN3Unread`: each with a declared 100-byte body of which nothing is sent, answered whole and closed within 1 s: a `POST` refused with the 429 by a `Limiter`; the same on a path of 3,000 bytes; a `GET /health` handler; a preflight (`204`); a handler that answers 9 KB; a `POST` with `Expect: 100-continue` refused 429, and one refused 413, whose first status line read is the final one.
  - `TestLimitsN3NextRequest`: a connection whose body did arrive serves a second request 1 s later. With the answer's last write held 600 ms (a writer below `BodyGrace`), the second request's context is not cancelled 300 ms into its handler: after a `POST` whose handler read the whole body, after one whose handler read none of it and answered 9 KB, and after a chunked one read by `Bind`.
  - `TestLimitsN3AtTheCut`: `TimeoutMW(200 ms)`, a handler blocked reading a stalled body: the `504` arrives between 200 ms and 1 s after the request. The same for a handler under `Buffered(200 ms, log)` with a `Connection: close` set on the `504`, as pkg/mcp/handler.go:180-212 does. Clean under `-race`.
  - `TestLimitsN5Recorder`: a request with a body into an `httptest.ResponseRecorder` gets the handler's status, headers and body unchanged.
  - `TestLimitsN5Websocket`: a socket opened through `Controller.Upgrade` still reads a message 1 s after its handler returned, with and without `Content-Length: 5` in the handshake.
- [ ] **Step 2: Run them.** Expected: undefined `BodyGrace`. With a `BodyGrace` that returns `next`, `TestLimitsN3Unread` fails at 1 s.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./pkg/http -count=1 -race`. Expected: PASS.
- [ ] **Step 5: Document** in `pkg/http/CLAUDE.md`: the case above; that it runs before the first `Write` because net/http itself reads the body once an answer passes 2,048 bytes; that step 4 keeps the next request's context live; what a client still sending loses: it gets its answer and then a closed connection.
- [ ] **Step 6: Commit.** `http: an unread body holds its connection for 250 ms at most`

---

### Task 6: The address limit in the app, and the startup warnings (A1, A2, A3, A4, A6, A7, A8, A11, A12, C2)

**Files:**
- Modify: `app/app.go`, `app/CLAUDE.md`
- Create: `app/limits_helpers_test.go`, `app/limits_test.go`

**Interfaces**
- Consumes: `pkghttp.NewLimits`, `NewLimiter`, `CallerAddress`, `CallerKey`.
- Produces, in `app.go`: `App` gains `limits pkghttp.Limits`, `address *pkghttp.Limiter` and `absent sync.Once`, and

```go
func addressLimiter(limits pkghttp.Limits, light func(*http.Request) bool) *pkghttp.Limiter
func (this *App) notCounted(r *http.Request) bool // GET /health exactly, or the connector's
```

- Produces, in `limits_helpers_test.go`:

```go
// limitsConfig is pagesConfig's auth section and every limit key, the numbers as int.
type limitsConfig struct{ /* Auth, Limits */ }

type limitsOptions struct {
	limits     string // YAML under "limits:", for example "  address_in_flight: 2\n"
	iss        *authtest.Issuer
	web        *webSettings
	routes     []interface{}
	services   []interface{}
	production bool          // ENV=PRODUCTION and config.yml
	log        logger.Logger // nil: a kvLogger
}
func newLimitsApp(t *testing.T, opts limitsOptions) (*App, *kvLogger)

// holdRoutes serves GET /v1/hold, which tells entered, ignores its context and
// answers 200 once released, and GET /v1/ok, which answers 200.
type holdRoutes struct {
	entered  chan struct{}
	returned atomic.Int32
}
func newHoldRoutes() *holdRoutes
func (this *holdRoutes) spec() interface{} // an app.Spec entry
func (this *holdRoutes) release()          // lets every held call go; safe to call twice

const addressHeader = "X-Test-IP"
func from(h nethttp.Handler, address string) nethttp.Handler // sets addressHeader on each request
```

  The YAML key of each limit is its config key without `limit_`. Every test that names addresses sets `client_ip_header: X-Test-IP`.

**Rules:**
- `NewApp` calls `NewLimits(configs)` before any service is built. The address limiter has `InFlight`, `AddressInFlight`, `AddressRate`, `AddressBurst`; its key is `CallerKey`'s; `light` is nil in this task. The limiters are made in `NewApp`, so every `Handler()` of one app shares them.
- `CallerAddress` and the address limiter sit between `CORS` and the timeout slot, in every app.
- With `ENV=PRODUCTION`, `NewApp` logs Warn `limits: no client address header, callers behind a proxy share one allowance` when no header is named, and Warn `limits: no memory limit, set GOMEMLIMIT` when there is no `app.MCP` entry and `debug.SetMemoryLimit(-1)` is `math.MaxInt64`. The connector's startup panic is unchanged.
- The first counted request whose named header is absent or no address logs Warn `limits: client address header missing or not an address, callers share one allowance` with `header` set to the header's **name** and no other key.

- [ ] **Step 1: Write the helpers and the failing tests** in `limits_test.go`.
  - `TestLimitsA1Address`: 2 places an address, two held from `10.0.0.1`: a third is the 429 with `instance` `/v1/hold`; `10.0.0.2` is served; `GET /health` from `10.0.0.1` is 200. On `/invite/MARKER-capability` the 429 has no `instance`, and its `request` line has `path` `/invite/{code}` and `status` 429.
  - `TestLimitsA2Released` (budget 100 ms, 1 place an address): a request cut with a `504`, and one whose client hung up, keep the address refused until the handler returns and not after, with `GET /health` 200 meanwhile; a handler that panics gives its place back at once, five times over.
  - `TestLimitsA3Full` (budget 100 ms, `in_flight: 2`, a connector and sign-in): held from two addresses, a third gets the 503, and still does after both holders have their `504`; `GET /health` is 200, a `tools/call` with a token succeeds, a preflight is `204`; when the handlers return the third is served.
  - `TestLimitsA4Health` (burst 3, rate 1): over its rate, `GET /health` is 200, `POST /health` and `GET /health/x` are the 429.
  - `TestLimitsA6Refused`: with sign-in, a refused request with a valid token reaches neither the auth layer nor the handler. The app's `auth.Service` is wrapped, as dispatch_test.go:289 wraps one, so that its `Middleware` counts the requests it sees.
  - `TestLimitsA7Kinds` (1 place an address, 2 in all): a page, the web callback, a websocket and an unknown path, each held or run: while it runs its address is refused, after it ends the address is served. With both places held by open sockets from two addresses a third gets the 503, and is served once one closes. An unknown path is shown by its token: burst 1, the second is the 429.
  - `TestLimitsA8Lines`: the no-header line once with `ENV=PRODUCTION`, none with a header named or outside production. The memory line by whether a limit is set (`TestD6MemoryLimit` shows how to set and restore it), and none in an app with `app.MCP`. With a header named: `GET /health` without it, and a request with a good address, write nothing; then 8 requests without it at the same instant write the line once. Once more in a fresh app with the value `MARKER-not-an-address`: the line has the header's name, and no line at all holds that value, `10.0.0.1` or `RemoteAddr`'s `192.0.2.1`.
  - `TestLimitsA11Burst` (burst 1, rate 1): a second request with none in flight is the 429.
  - `TestLimitsA12Socket` (`address_in_flight: 1`, `in_flight: 2`, `SocketController` of `app/controller/example`, on `httptest.NewServer`): the client opens a socket, sends up to 200,000 short messages while reading none, under a 2 s write deadline, and disconnects; within 1 s of that a new socket from the same address opens; three times over. A second case sends until its own write blocks for 500 ms and then disconnects. A third uses a handler that only sends on a 10 ms timer and reads in a goroutine of its own, written as `pkg/http/CLAUDE.md` now says: it returns within 1 s of the disconnect.
  - `TestLimitsC2Env`: a config struct with `limit_in_flight` as a string field under `env:"LIMIT_IN_FLIGHT"`. Call `t.Setenv("LIMIT_IN_FLIGHT", "")` first, since `flattenConfig` exports the file's value. With 14 set, over three addresses the 15th request at once is the 503 and 14 are held; without it the file's `"6"` holds: 6 from three addresses, and the 7th, from a fourth, is the 503. A declared `int` field left out of the file gives the default.
- [ ] **Step 2: Run them.** Expected: undefined fields; then, with the helpers compiling, no refusal anywhere.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./app -count=1`. Expected: PASS with no edit to an existing test. Then take the draining out of `writeSocket`, see the first two cases of `TestLimitsA12Socket` fail, and put it back.
- [ ] **Step 5: Document** in `app/CLAUDE.md`: the chain with the two new layers and why they are ahead of sign-in; what is not counted; the three Warn lines; that a websocket is counted until its handler returns, and an app whose handler hands the socket on counts it itself. In the bullet on the middleware chain order write the duty of Delivery §1: the build that adds `app.WebApp` passes the address limiter a `light` function that is true for a web app request (`isWebApp`), and adds the test in the second half of A9: 100 files at once from one address, and two people behind one address with 50 each, meet no `429`, and a file larger than `limit_response_bytes` is served whole.
- [ ] **Step 6: Commit.** `app: one address cannot take every place`

---

### Task 7: The subject limit, the size limits and body grace in the app (S1, B1, B3, B5, A2 signed in, P1 without the listener)

**Files:**
- Modify: `app/app.go`, `app/limits_test.go`, `app/CLAUDE.md`

**Interfaces**
- Consumes: Tasks 2-6.
- Produces: `func subjectLimiter(limits pkghttp.Limits) *pkghttp.Limiter`, and `App` gains `subject *pkghttp.Limiter`, made with it in `NewApp`: total 0, `SubjectInFlight`, `SubjectRate`, `SubjectBurst`, a nil `light` and the key `auth.FromContext(r.Context())`'s `Subject`, `""` without one.

**Rules:**
- `LimitSizes(BodyBytes, ResponseBytes, logger)` is composed with `TimeoutMW` first, and `skipConnector` and `publicTimeout` wrap the result. So pages, the callback and the connector never meet it.
- The subject limiter is the last layer before the inner handler, behind `skipConnector` when there is a connector.
- `BodyGrace` is outside `RequestID` and inside `logPathMW`.

- [ ] **Step 1: Write the failing tests.**
  - `TestLimitsS1Subject` (`subject_in_flight: 2`): one subject holding two requests from two addresses is refused the 429 from a third, while another subject is served. In a second app (`subject_burst: 2`, `subject_rate: 1`) its third request with none held is the 429. Its connector calls do not count toward either. An app without sign-in never refuses for it.
  - `TestLimitsS1Unread`: the same app on an `http.Server` over `pkghttp.LimitListener`, clients with `SO_RCVBUF` 4096 set before connect: two 1 MiB answers to one subject from two addresses, unread, keep both places after both handlers have returned; a third request from a third address is the 429 until one answer is read. Run it once with the subject's second hold taken out and see it fail.
  - `TestLimitsS1Socket` (`subject_in_flight: 1`): a signed-in socket: open, close, open again.
  - `TestLimitsS1CallerKey`: in a signed-in handler `CallerKey` is the address's key and true. Read at `app.inner` (replaced before `Handler()`), on `GET /health` and on a connector call it is `""` and false.
  - `TestLimitsA2SignedIn` (budget 100 ms, `subject_in_flight: 1`, `address_in_flight: 1`): a request cut at the budget keeps both places until its handler returns (the same subject from another address, and another subject from the same address, are refused), and then the same subject is served. After three panics, and after three `http.ErrAbortHandler`s, the same subject is served.
  - `TestLimitsB1App`: at defaults with sign-in, a signed-out `POST` with `Content-Length` 16,385 is the 413 and the auth layer is not reached; a 200 KiB connector call and a 64 KiB page form pass. With `subject_burst: 1`, a signed-in oversize `POST` is the 413 and the same subject's next request is served. From an address over its rate, and from one over its places, an oversize `Content-Length` is the 429.
  - `TestLimitsB3App` (`body_bytes: 100`): on a socket opened through the app 100 bytes are read and 101 close it with 1009.
  - `TestLimitsB5App`: an ordinary JSON route sent `Upgrade: websocket` is the 429 over its address's places, the 413 over the body limit, the oversize 500 over the answer limit, and unchanged under them. `TestW18APIUpgradeSkipsTimeout` still passes.
  - `TestLimitsN3App`: on a real server, a signed-out `POST` whose declared body never comes gets its `401` and a close within 1 s.
  - `TestLimitsP1Defaults`: an app from `pagesConfig`, and one with no config struct, have `limits` equal to the `Limits` literal of Task 1. Through one of them: 16,384 bytes decode and 16,385 are the 413; an answer of 1,048,576 bytes arrives whole and 1,048,577 are the oversize 500; the 9th held request of one address is the 429; the 21st over three addresses is the 503; the 9th of one subject over two addresses is the 429.
- [ ] **Step 2: Run them.** Expected: FAIL, no subject, size or grace layer.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./app ./pkg/http ./pkg/mcp ./pkg/auth -count=1`. Expected: PASS with no edit to an existing test.
- [ ] **Step 5: Document** in `app/CLAUDE.md`: the whole chain, the order of refusals, and why sizes sit ahead of auth (a declared length costs nothing to refuse) and inside the slot's wrappers. State that a subject limit covers a verified caller on the app's routes only.
- [ ] **Step 6: Commit.** `app: limits for one person, for sizes, and for a body that never comes`

---

### Task 8: The exchange share (E1, E2)

**Files:**
- Modify: `pkg/auth/weblimit.go`, `pkg/auth/webcallback.go` (`exchange`), `pkg/auth/weblimit_test.go`, `pkg/auth/CLAUDE.md`
- Create: `app/limits_exchange_test.go`

**Interfaces — produces:** `const maxExchangesPerCaller = 15`; `func (this *exchangeLimit) start(now time.Time, caller string) (release func(), ok bool)`.

**Rules:**
- Caller `""` meets today's limits only. Any other with 15 starts in the last 60 s is refused, and that refusal records nothing. Each start keeps a hash of its caller, seeded once a process, and never the address.
- `exchange` passes `pkghttp.CallerKey(ctx)`'s key when `named`, else `""`. The refusal, its `FailUnavailable` and its Warn line `auth: web sign-in exchange limit reached` are today's, with `request_id` the only key.
- The zero `exchangeLimit{}` still works: the tests build one.

- [ ] **Step 1: Write the failing tests.** Give each existing `start` call the argument `""` and change nothing else in them.
  - `TestLimitsE1Share` (weblimit_test.go), releasing each start unless said: caller `a`: 15 pass and the 16th is refused; then exactly 45 more from `b`, `c` and `d` pass, and one from `e` is refused. 60 s after the first, `a` passes again. With `""`, 60 pass and the 61st is refused. With 4 of `a`'s in flight, `b`'s start is refused, and passes after one release.
  - `TestLimitsE2Callback` (app): an app built as `newE2E` builds it but with `newLimitsApp` and a header named, driven through `from(h, "10.0.0.1")`. 16 callbacks, each with the cookie and `state` of a flow it has just begun and a made-up code: 15 reach the fake WorkOS; the 16th ends `unavailable` with no call. A callback from `10.0.0.2` makes one. The Warn line has `request_id` and no other key, and no log line holds `10.0.0.1`. With no header named, the 16th makes a call.
- [ ] **Step 2: Run them.** `go test ./pkg/auth -run 'TestLimitsE1|TestExchangeLimitUnit' -count=1`. Expected: too many arguments to `start`.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./pkg/auth ./app -count=1`. Expected: PASS.
- [ ] **Step 5: Document.** `exchangeLimit`'s comment and `pkg/auth/CLAUDE.md`: the share, that it holds only where a named header tells callers apart, that the 4 in flight stay shared, and that every new caller of the exchange passes the address key to `start`. The phone callback, when it is built on this limiter, passes it too and adds the test that a caller past 15 ends `unavailable` with no WorkOS call.
- [ ] **Step 6: Commit.** `auth: one address gets 15 of a minute's 60 exchanges`

---

### Task 9: `Run`: server settings and the clean stop (H1, H2, H3, D1-D5, the rest of P1)

**Files:**
- Modify: `app/app.go`, `app/CLAUDE.md`
- Create: `app/run_test.go`

**Interfaces — produces:**

```go
func (this *App) Run() // unchanged
func (this *App) newServer() *http.Server
// serve answers on l until ctx ends. It then calls uncatch, so a second signal
// ends the process, and waits for the requests in flight.
func (this *App) serve(ctx context.Context, uncatch func(), l net.Listener) error
```

  and in `run_test.go` `func startApp(t *testing.T, app *App) (addr string)`, which runs `serve` on `127.0.0.1:0` and stops it in a cleanup, and `func child(t *testing.T, id string) *exec.Cmd` for ruling 7.

**Rules:**
- `newServer`: `ReadTimeout` and `WriteTimeout` 15 s as today, `ReadHeaderTimeout`, `IdleTimeout` and `MaxHeaderBytes` from `limits`.
- `Run` catches `SIGTERM` and `SIGINT` before it listens, logs `Started server` as today, and serves on `LimitListener(l, Connections)`.
- On the signal, in this order: stop catching, log Info `stopping server`, `Shutdown` with `ShutdownSeconds`, return only when it returns. Past the time: Warn `requests cut at shutdown`, then return.
- A listen or serve failure logs Fatal `server stopped` with `error`, which exits 1. `http.ErrServerClosed` after a stop is no failure.

- [ ] **Step 1: Write the failing tests.**
  - `TestLimitsP1Server`: `newServer()` at defaults: 15 s, 15 s, 5 s, 120 s, 16,384. Through `startApp` at defaults, 128 connections that each finished one `GET /health` are held; the 129th gets no answer for 500 ms, and one once a held connection closes.
  - `TestLimitsH1Headers`: headers of 16,000 bytes are 200; of 21,000, the whole `431`, read to `io.EOF` and not a reset, 20 times.
  - `TestLimitsH2Late` (`header_seconds: 1`): half a header block is closed within 2 s with no byte sent; a whole request sent beside it is answered.
  - `TestLimitsH3Idle` (`idle_seconds: 1`): a second request 500 ms after the first is answered on the same connection, which closes between 0.5 s and 2 s after that answer.
  - `TestLimitsD1InFlight`: a held request when the context ends: once `stopping server` is logged a new connection is refused, `serve` has not returned 200 ms later, and after the release the client reads the whole 200 and `serve` returns nil within 1 s.
  - `TestLimitsD2Cut` (`shutdown_seconds: 1`): with a handler that outlasts it, `serve` returns between 1 s and 2 s after the stop, and `requests cut at shutdown` is logged once at Warn.
  - `TestLimitsD3Signals`: `Run` on a free port, once it answers `/health`: `SIGTERM` to the test's own process makes it return within 5 s; the same in a second subtest with `SIGINT`.
  - `TestLimitsD4PortInUse`: a child with the real logger calls `Run` on a port the parent holds: exit status 1, and its output has `"level":"fatal"` and `"msg":"server stopped"`.
  - `TestLimitsD5SecondSignal`: a child holds a request; the parent sends `SIGTERM`, waits for `stopping server` in its output, sends a second one: the child is gone within 1 s, ended by that signal, and the request got no answer.
- [ ] **Step 2: Run them.** Expected: undefined `newServer`, `serve`.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./app -count=1 -race -run 'TestLimits(H|D|P1)'`, then `go test ./app -count=1`. Expected: PASS.
- [ ] **Step 5: Document** in `app/CLAUDE.md`: the settings; the stop; that a failed listen or serve now exits 1 where it exited 0; that websockets, handlers past their `504` and an app's goroutines end with the process, so background work keeps its state in the database and is resumable.
- [ ] **Step 6: Commit.** `app: Run bounds its connections and stops cleanly`

---

### Task 10: The memory figures (F1, F2, F3)

**Files:**
- Create: `app/limits_memory_test.go`

**Rules:** each test runs in a child (ruling 7) with the default limits on `startApp`, reads live heap as `runtime.GC()` twice and then `/gc/heap/live:bytes`, and prints its figures, which the parent repeats with `t.Logf`. If a bound is missed, find what holds the memory: never raise a bound.

- [ ] **Step 1: Write the tests.**
  - `TestLimitsF1HeaderFlood`: 128 connections each send 20,401 bytes of short, whole, unfinished header lines. Live heap grows by at most 44 MiB. A `GET /health` sent while they are held is 200 within 7 s; its wait is logged.
  - `TestLimitsF2FullPlaces`: a header named; 20 requests, from three addresses (8, 8 and 4), all held at once. Each handler has decoded a 16,384-byte `[{},{},…]` through `Bind` into structs of eight strings, and calls `Respond` with 26,880 rows of two strings, distinct in every row and request, that encode to between 1,040,000 and 1,048,576 bytes, on a writer that passes the encoder's write on and then blocks. The body and the rows are kept with `runtime.KeepAlive` after the write. Live heap grows by at most 92 MiB.
  - `TestLimitsF2Rejected`: 20 places each hold what a 16 KiB `[0,0,…]` left in the same slice after `Bind` returned its `400`: the growth is less than the first run's, which this child measures too.
  - `TestLimitsF2Pages`: 20 page `POST`s of 64 KiB of distinct keys, each stopped while it writes a page of nearly 1 MiB: assert that all 20 are held at once and log the growth a place. The design sets no bound for it; Task 11 uses the figure.
  - `TestLimitsF3IdleFlood` (`idle_seconds: 2`): 128 connections each finish one `GET /health` and go silent; a `/health` on a new connection is 200 within 4 s, and its wait is logged.
- [ ] **Step 2: Run** `go test ./app -run 'TestLimitsF' -count=1 -v` and again with `-race`. Expected: PASS both times; the probe had 35.3 and 41.5 MiB for F1, 89.2 and 89.7 for F2, 25.9 for the rejected body. Keep the output of the run without `-race` for the PR's description, since CI prints no passing test's log.
- [ ] **Step 3: Check the sum:** 12.8 + 44 + 92 + 32 + 152.8 = 333.6, under 335.
- [ ] **Step 4: Commit.** `app: tests that full limits stay inside their memory figure`

---

### Task 11: `docs/BEST_PRACTICES.md` §4

**Files:**
- Modify: `docs/BEST_PRACTICES.md`

- [ ] **Step 1: Widen "A host that serves a connector"** (:219-229) to every host: `ENV=PRODUCTION`; `GOMEMLIMIT=400MiB` on every 512 MiB host, with or without a connector; on a larger host at the default limits, its memory less 112 MiB. An app with a connector and no limit panics as today; any other logs `limits: no memory limit, set GOMEMLIMIT`.
- [ ] **Step 2: Add "Limits"**, saying each of these once:
  - The table of Task 1 with each key's meaning and its `env:` name, the key in upper case (`LIMIT_IN_FLIGHT`). An app declares only the keys it changes, a key with an `env:` tag as a string. A value in the file for a key the struct does not declare is ignored with no message.
  - Absent, empty or 0 means the default. No limit is turned off with 0; a rate of 1,000,000 turns that rate off.
  - An app behind a proxy names the header its proxy sets (`limit_client_ip_header`, for example `CF-Connecting-IP`), and only one its proxy overwrites. Until it does, all callers share one address's allowance.
  - The four refusals, and that a 429 or 503 may be retried for any method because the handler did not run.
  - Websockets: each holds a place until its handler returns. Such an app sets `limit_in_flight` to its open sockets plus its ordinary requests, raises `limit_address_in_flight` and, with sign-in, `limit_subject_in_flight`, keeps the total under `limit_connections`, and works its own memory and database sums. A handler that receives messages over the body limit calls `conn.SetReadLimit(n)` before its first read. A handler that only sends must also read. The rates are spent once, at the handshake: an app whose handler does costly work per message limits that itself.
  - The rule for `limit_in_flight` on a 512 MiB host: at most (335 − 12.8 − 35.3 − the web export − the connector's live MiB) / m, m being what one place holds at its worst in MiB: the larger of an accepted body with its rows, their encoding and the buffer, and a rejected body alone. It counts the app's own rows. The connector's live MiB includes 32 times what one tool handler loads, and the PR that gives an app its first connector tool measures 32 calls holding their real rows against the 335. A page's place is its 64 KiB form, about 1.9 MiB, its data and both of its buffers (Task 10's figure); the default of 20 stands for a form alone. A place whose handler outlives its cut also keeps up to 0.28 MiB of headers.
  - Each place may use one database connection when handlers make their calls one after another; an app whose handlers run calls in parallel lowers `limit_in_flight`.
  - A refused request holds a place of its address while its answer is written, so three addresses can fill the 20.
  - An app that raises `limit_body_bytes` for clients it serves directly: on some kernels a connection keeps the queue's 8 KiB receive window, so a large body arrives slowly.
- [ ] **Step 3: Check** each number against `NewLimits` and the design's config table, and that no other passage of the file now says otherwise (`grep -n 'GOMEMLIMIT\|TimeoutMW\|SOCKET\|ReadSocket' docs/BEST_PRACTICES.md`). In §5's websocket section, one sentence points to the rules above.
- [ ] **Step 4: Commit.** `docs: the limits every app has and how to size them`

---

### Task 12: LIVE: join the web sessions build

The coordinator starts this task once the web sessions code is on main and merged into this branch. If it is not merged when this branch is ready, this task is not done, and the duty Task 6 wrote stays in `app/CLAUDE.md`.

**Files:**
- Modify: `app/app.go`, `app/webapp_test.go`, `pkg/auth/session_signin_test.go`, `app/CLAUDE.md`
- Create: `app/limits_webapp_test.go`

**Rules:**
- `Handler()` keeps the order of "Architecture". The timeout slot is built inside out: `TimeoutMW` with `LimitSizes`, `skipConnector`, `publicTimeout`, and `webAppSkip` outermost, so a web app file meets neither the cut nor a size limit. The auth slot is `sessionAuth` inside `publicSkip`. The caller address and address limit stay outside the slot, the subject limit inside the auth slot, behind `skipConnector`.
- `NewApp` passes `isWebApp` to `addressLimiter` as `light`: a file spends a token and takes no place.
- `exchange` passes the caller's key to `start` in the merged code; `session_signin_test.go`'s call gets `""`.

- [ ] **Step 1: Resolve** `app/app.go`, `pkg/auth/webcallback.go` and the CLAUDE.md files to the rules above. `go build ./... && go vet ./...`.
- [ ] **Step 2: Write the failing tests** in `limits_webapp_test.go`, on apps from `newWebApp`. Its config struct has no limit key, so a test that needs another figure sets `app.limits.ClientIPHeader`, `app.address` or `app.subject` (through `addressLimiter` and `subjectLimiter`) before `Handler()`.
  - `TestLimitsA9WebApp`, at the defaults: 100 files at once from one address, and two people behind one address with 50 each, meet no 429 and every answer is the file. With every place held by `/v1/hold` from three addresses, a file is still served. With an address burst of 3 and rate 1, the 4th file at once is the 429: a file does spend a token.
  - `TestLimitsWebAppLargeFile`: a file of 1,048,577 bytes is 200 and whole through `Handler()`.
  - `TestLimitsWebAppRoutes`, one row for each route `app.WebApp` adds (`GET /auth/web/start`, `GET /auth/session`, `POST /auth/signout`, `POST /auth/signout-all`): over its address's rate it is the 429; the three guarded ones with an oversize `Content-Length` are the 413; `GET /auth/session` with one live session cookie from two addresses is the 429 at a subject burst of 1.
- [ ] **Step 3: Run them,** first with a nil `light`: `TestLimitsA9WebApp` must fail. Then pass `isWebApp`. Expected: PASS.
- [ ] **Step 4: Run** `go test ./app ./pkg/auth ./pkg/http ./pkg/webapp -count=1`. `TestV9NoCopy` sends about 150,000 requests in a benchmark from one address, so the rate refuses most: before `Handler()` give that one app `app.address = addressLimiter(l, app.isWebApp)`, with `l` its `limits` and rate and burst 1,000,000. Its assertions do not change. Any other existing test that meets a 429 is a finding: report it, do not edit the test.
- [ ] **Step 5: Document.** In `app/CLAUDE.md` replace the duty with what is there: web app requests are light, and why (places bound database connections and buffered answers, and a file uses neither).
- [ ] **Step 6: Commit.** `app: web app files are light, and the new sign-in routes meet the limits`

---

## Coverage

| Design element | Task | Tests |
|---|---|---|
| Config keys, `NewLimits` | 1, 6 (C2) | C1, C2, P1 |
| **TooMany** | 1 | `TestTooMany`, A1, A11 |
| **Limiter** | 2 | A1, A2, A3, A4, A6, A9, A10 |
| **Address limit** | 2 (address), 6 | A1-A8, A11, A12, S1 |
| **Subject limit** | 7 | S1, A2 |
| **Size limits** | 3, 7 | B1-B5 |
| **Socket writer** | 3, 6 | A12 |
| **Connection limit** | 4, 9 | N1, N2, N4, N6, N7, H1, F1, F3 |
| **Body grace** | 5, 7 | N3, N5 |
| **Exchange share** | 8 | E1, E2 |
| **Server settings** | 9 | H1, H2, H3, F3, P1 |
| **Clean stop** | 9 | D1-D5 |
| **Memory limit warning** | 6 | A8 |
| Memory sum | 10 | F1, F2, F3 |
| Documents | 1-9 (CLAUDE.md), 11 | read |
| Delivery §1's second-build duties | 6 (the text), 12 | A9's second half |
| V1, V2 | not run here | "Live checks" |

## For the pull request's description

The coordinator writes it. Beyond the lines `plugins/standard/rules.md` asks for, it holds:
- The output of Task 10's `-v` run.
- **Body grace** as a choice: the case it is for (Task 5) with N3 and N5 as its proof; over `Connection: close` on a refusal, which lets the answer go at once but keeps the connection waiting for the body, and over net/http's own 15 s. It costs a client that is still sending: it gets its answer and then a closed connection.
- Two choices a handler's author feels: `SendMessage` does not report a lost message, over an error, which its `out chan` signature cannot carry back from the writer; and a closed connection's unsent bytes are discarded after 15 s, over leaving them to the kernel uncounted.
- A failed listen or serve now exits 1, where the error was dropped and the process exited 0.
- V1 and V2 are still to be run on the host.

## Live checks, not run here

V1 and V2 are the design's, run by the session that makes thetraveler's first public deploy and recorded on its deploy issue. V1 holds that deploy. No task here runs or claims them. The review added these steps to V1:
- Record the kernel version and `/sys/fs/cgroup/memory.max` of the running instance. The sum takes 512 MB as 512 MiB; at 488 MiB the binary's pages are read again from disk, which is slow and not a kill.
- Confirm that the socket calls work on that kernel, since `LimitListener` ignores their failure in silence: a throwaway build opens a listener of its own under `pkghttp.LimitListener`, keeps the `*net.TCPConn` it accepts, and logs the read-back buffer sizes and `TIOCOUTQ`, and the queue's length from `/proc/net/tcp`, once.
- (c) The first machine speaks HTTP/1.1, forced in ALPN. Record how many connections it held open in each flood: fewer than 128 is not a pass unless the host's edge refused the rest.
- (c) If closes at about 5 s are seen and stay at 5 s with `limit_header_seconds` at 10, they are the edge's and that condition passes. thetraveler does not declare that key, so the rerun adds the field first.

## Departures from the design

1. **The address is read and stored by `CallerAddress` in `pkg/http`, not in `app/app.go`.** Reason: review item QLT-9, carried to this plan; `CallerKey` reads what it writes.
2. **`Buffered` drops its hold just before it reports, not when its goroutine ends,** and changes by three lines and not two. Reason: ruling 4. What a caller sees is what **Limiter**, Does 5, asks.
3. **The missing-header Warn is once an `App`, not once a process.** Reason: ruling 5. A process has one `App`.
4. **P1 says the existing suites pass with no edit but `start`'s new argument.** With the web sessions build merged that is false for one test: `TestV9NoCopy` sends some 150,000 requests from one address, and Task 12 gives its app a rate that does not refuse them. Reason: the test postdates the design; it measures copying and not refusal, and its assertions stay. A trial merge of both builds in a scratch copy on 2026-12-26, with that one change, passed `app`, `pkg/http`, `pkg/auth`, `pkg/webapp`, `pkg/mcp` and `pkg/postgres`.
5. **The test note on the phone callback has no test here.** Reason: neither main nor the web sessions build has a phone callback; it is a later part of the app-sessions design. Task 8 writes the duty into `pkg/auth/CLAUDE.md`.
6. **A connector's live heap with 32 real tool calls is not measured here.** Reason: this repository has no such tool; Task 11 makes it the duty of the PR that adds an app's first one.
7. **N2's window clamp and F2's page variant are logged and not bounded.** Reason: the design gives neither a figure, and the clamp differs between kernels.
8. **Task 6 writes the second build's duty into `app/CLAUDE.md` and Task 12 replaces it,** though the coordinator expects this build to be the second. Reason: the branch is then right whichever merges first.
9. **`BodyGrace` sets the read deadline before the zero-length `Write`, and learns of a hijack from its own `Hijack`,** where the design first detects a hijack by that `Write`. Reason: in a test recorder even an empty write adds a `Content-Type`, which N5 forbids; the recorder's failed deadline now ends the steps first. What a client sees is the same.
10. **Body grace reaches two kinds of request that no handler sees, by two changes the design does not name.** net/http answers `OPTIONS *` itself, so `newServer` sets `DisableGeneralOptionsHandler`; and it answers an `Expect` other than `100-continue` with its own `417`, so a `LimitListener` connection gives the body 250 ms after such an answer. Reason: the design has Body grace on every request, and each held a connection for the full 15 s. A `417` still meets no rate and has no log line, as a `431`: the design counts what reaches the timeout slot.
