# Web sign-in and pages §1, PostBytes and pkg/pagectx Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship the design's §1: the leaf package `pkg/pagectx` (the page mark only), `Complete`'s page guard in `pkg/llm`, `pkghttp.PostBytes`, and the no-redirect rule and bounded read that `GetBytes` and `PostBytes` share.

**Architecture:** `pkg/pagectx` keeps one context value, the page mark, and one sentinel, `ErrFromPage`, which `Guard` returns on any context derived from a marked one. `pkg/llm` aliases that sentinel, and `Complete` calls `Guard` before anything else. `PostBytes` sits beside `GetBytes` in `pkg/http`, with its own client and no fixed timeout. The two share one package-level no-redirect `CheckRedirect` func and one bounded read, and nothing else. `PostBytes` puts its own `httptrace.ClientTrace` on its context and reads `GetConn` without `GotConn` as "nothing was sent", after checking `ctx.Err()` first.

**Tech Stack:** Go 1.25 (`go 1.25.0` in go.mod), `net/http`, `net/http/httptrace`, `net/http/httptest`. No module changes.

**Spec:** `docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md` §1 (approved at revision 36, as on main at fa6e293)

The binding text is in these parts of the design:
- API contract: the Go surface block's `package http` and `package pagectx` parts (`WithLogPath` and `LogPath` are marked §2), and "Errors".
- Fit with existing features: the `pkg/http`, `pkg/pagectx` and `pkg/llm` rows.
- Failure and rollback: the "A page request reaches a paid call" row.
- How we'll know it works: the replaced-fields list (test seams), W24's `Mark` and `Guard` cases, W28, W29 without its logged-path case, and C1.
- Decisions: the `PostBytes` entries (deadline, `GetConn`/`GotConn`, the 10 s default, net/http's order, TLS), the shared no-redirect rule and bounded read, the `maxBytes` clamp, `pagectx` without `IsPage` and with the logged path in §2, and the `ErrFromPage` and `Complete` page-guard entries.
- Delivery: §1.

## Global Constraints

- **Branch:** `claude/sleepy-babbage-yagb39-web-pages-1`, from origin/main, with main's revision-36 design merged in (fa6e293).
- **Files you must not change:**
  - Any file under `docs/superpowers/specs/`.
  - Any line of a test file that exists on origin/main (C1). New tests go in new files; pkg/http/http_test.go:58 and :79 keep matching `errBodyTooLarge`.
  - `go.mod` and `go.sum`.
- **Signatures, exactly as the design gives them:**
  ```go
  // package pagectx (§1: no IsPage; WithLogPath and LogPath ship in §2)
  func Mark(ctx context.Context) context.Context
  var ErrFromPage error
  func Guard(ctx context.Context) error // ErrFromPage on a marked context, else nil

  // package http
  type Header = http.Header // beside ResponseWriter and Request
  func PostBytes(ctx context.Context, url string, header Header, body []byte, maxBytes int64) (status int, respHeader Header, respBody []byte, err error)
  var ErrNotSent, ErrTooLarge error

  // package llm
  var ErrFromPage = pagectx.ErrFromPage
  ```
- **`pkg/pagectx` imports only `context` and `errors`.**
- **`PostBytes`'s errors**, told apart with `errors.Is`, decided in this order. `ctx` is the call's context: the caller's, with the 10 s default added when it has no deadline.
  - `ctx.Err()` alone when `ctx` has ended, whatever else failed; never also `ErrNotSent`.
  - `ErrNotSent` when the transport asked for a connection and none was made: `httptrace`'s `GetConn` without `GotConn` (a refused or failed dial, DNS, TLS). A `GotConn` on any attempt of the call makes the error plain. Each call has its own trace and shares no state.
  - `ErrTooLarge` when the body or its `Content-Length` passes `maxBytes`.
  - A plain error otherwise: a failure after the connection, even before the write; a request that cannot be built or that the transport refuses before asking for a connection (a bad URL, a scheme other than `http` or `https`, no host, a bad header); a transport that fires neither hook.
- **`PostBytes`'s response:** once the headers have arrived, `status` and `respHeader` come back with every outcome; a failure before them returns `0` and a nil header. The caller's header is copied, never shared, and no `Content-Type` is added.
- **`PostBytes`'s deadline:** no fixed client timeout. The call ends at `ctx`'s deadline, and after 10 s only when `ctx` has none. The 10 s is an unexported package variable, `postDefaultTimeout`.
- **Shared with `GetBytes`, and nothing else:** one package-level no-redirect `CheckRedirect` func (`noRedirect`) and one bounded read (`readBounded`). `maxBytes` below 0 counts as 0; the read takes `maxBytes` and probes one more byte, so `math.MaxInt64` cannot overflow. `GetBytes` keeps its own client and fixed 10 s timeout; its oversize error is `ErrTooLarge`, and `errBodyTooLarge = ErrTooLarge`. `GetBytes` changes only at `maxBytes` < 0 and `math.MaxInt64`.
- **Test seams** (unexported fields tests replace, restored with `t.Cleanup`, no `t.Parallel`):
  - `postClient.Transport` and `noRedirectClient.Transport`: a clone of the case's `httptest` server's transport (the default when a case names none), a clone of `http.DefaultTransport`, a clone with `DialContext` replaced (the dialer seam), or W28's stub `RoundTripper`. In production both are unset, so `http.DefaultTransport`.
  - `postDefaultTimeout` (100 ms in tests) and `noRedirectClient.Timeout` (100 ms in tests).
- **Out of scope (§2):**
  - `app.Page`, `app.WebSignIn` and `router.go`;
  - `pkg/auth` web sign-in;
  - `pagectx.WithLogPath` and `pagectx.LogPath`, W24's and W29's cases that use them, and every reader of the logged path: `RequestLogger`, `Controller`'s log lines, `Problem`, `apierror.Write` and `Recover`;
  - `RenderPage` and `NewPage`;
  - the rewritten rules.
- **Commit form:** every commit ends with the session's attribution trailers, a `Co-Authored-By:` line and a `Claude-Session:` line:
  ```
  git commit -F - <<'EOF'
  <subject>

  Co-Authored-By: <the session's attribution>
  Claude-Session: <the session's URL>
  EOF
  ```
- **CI** (.github/workflows/ci.yml):
  - job `verify`: `go build ./...`, `go vet ./...`, `test -z "$(gofmt -l $(git ls-files '*.go'))"`, `go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...`, `make check-api`, `go test ./... -count=1 -race`;
  - job `plugin`: `npx -y @anthropic-ai/claude-code@2.1.311 plugin validate . --strict`, and the same for `plugins/standard`.

## Review Focus

The failure modes most likely to slip, most likely first:

1. **An ended `ctx` read as unsent.** A retry on an ended `ctx` cannot succeed, so `ctx.Err()` is checked before any `ErrNotSent` decision, the 10 s default included. Tests: `TestW28CancelledBeforeCall`, `TestW28CancelledWithCause`, `TestW28TLSHandshakeNeverAnswered`, `TestW28DefaultTimeout`, `TestW28HTTP2DeadlineNotErrNotSent`, `TestW28CancelledUnbuildableRequest`, `TestW28CtxEndedBeforeTooLarge`, `TestW28DeadlineCauseInBody`.
2. **A request that may have reached the server read as unsent.** A body cut short after a `200`, a hang-up after the read, a write failing after `GotConn`, and a reused connection whose redial is refused are all plain, never `ErrNotSent`. Tests: `TestW28StatusBesideBodyCutShort`, `TestW28ClosedWithoutAnswer`, `TestW28FirstWriteFails`, `TestW28ReusedConnRedialRefused`, `TestW28ConcurrentCalls`.
3. **A caller's mistake read as unsent.** A bad URL, scheme, host or header, and a transport that fires neither hook, are plain. Tests: `TestW28UnsupportedSchemeAndNoHost`, `TestW28UnparseableURLAndBadHeader`, `TestW28StubRoundTripper`.
4. **The shared read's edges.** `maxBytes` -1 and 0 read only an empty body; `math.MaxInt64` reads the whole body, for `GetBytes` too. Tests: `TestW28MaxBytesZeroAndNegative`, `TestW28MaxInt64`.
5. **The order `GotConn` relies on.** net/http must fire `GotConn` before any byte reaches the server. Test: `TestW28GotConnBeforeHandler`.

---

### Task 1: `pkg/pagectx` (W24's `Mark` and `Guard` cases)

**Files:**
- Create: `pkg/pagectx/pagectx.go`
- Create: `pkg/pagectx/pagectx_test.go`
- Create: `pkg/pagectx/CLAUDE.md`

**Interfaces:**
- Consumes: nothing.
- Produces: the `package pagectx` surface in Global Constraints. Tasks 2 and 3 of this plan, §2, and the weather, planning loop and decisions designs build on it.

- [ ] **Step 1: Write the failing tests** in `pkg/pagectx/pagectx_test.go` (package `pagectx`):
  - `TestW24GuardMarked`: for `Mark(context.Background())`, a `context.WithCancel` child of it, a `context.WithValue` grandchild, and a `context.WithoutCancel` child of the marked context, `Guard` returns `ErrFromPage` itself (`==`).
  - `TestW24GuardUnmarked`: for `context.Background()` and a `WithValue` child of it, `Guard` returns nil.

- [ ] **Step 2: Run them to see them fail.**
  Run: `go test ./pkg/pagectx -count=1`
  Expected: build failure, `undefined: Mark`.

- [ ] **Step 3: Implement the surface in `pkg/pagectx/pagectx.go`.**
  - Use one unexported struct key type.
  - Set `ErrFromPage = errors.New("pagectx: a page request cannot make a paid call")`.
  - `Guard` returns `ErrFromPage` when the key's value is present on `ctx`. There is no `IsPage`.
  - The package doc comment says what the mark means: this request is a page's or the sign-in callback's, and paid calls refuse it. It also says that `pagectx` stays a leaf.

- [ ] **Step 4: Run the tests and check the imports.**
  Run: `go test ./pkg/pagectx -count=1 -race -v && go list -f '{{join .Imports " "}}' ./pkg/pagectx`
  Expected: two `--- PASS` lines, then exactly `context errors`.

- [ ] **Step 5: Write `pkg/pagectx/CLAUDE.md`.** The wording is yours. It describes the mark and `Guard`, and carries three rules:
  - A package that makes a paid call calls `pagectx.Guard(ctx)` before anything else, and declares `var ErrFromPage = pagectx.ErrFromPage`, so one `errors.Is` answers for every such package.
  - `pagectx` imports only `context` and `errors`. `pkg/http`, `apierror` and the paid packages read it without importing each other.
  - Only `router.go` marks a context (§2). Handlers never call `Mark`.

- [ ] **Step 6: Commit** with subject `pagectx: the page mark and ErrFromPage`.

### Task 2: `Complete`'s page guard (W29)

**Files:**
- Modify: `pkg/llm/service.go:150-158` (`Complete`)
- Create: `pkg/llm/pagectx_test.go`
- Modify: `pkg/llm/CLAUDE.md`

**Interfaces:**
- Consumes: `pagectx.Mark`, `pagectx.Guard`, `pagectx.ErrFromPage` (Task 1).
- Produces: `llm.ErrFromPage`. `llm.Service`'s method set is unchanged.

- [ ] **Step 1: Write the failing tests** in `pkg/llm/pagectx_test.go` (package `llm`). Reuse `newAnthropicServer`, `newServiceAt` and `okReply` from service_test.go.
  - `TestW29CompleteRefusesMarkedContext`: run three cases, each through `Complete` with a one-turn `Request`:
    - `pagectx.Mark(context.Background())`;
    - a `WithCancel` child of it;
    - a `context.WithoutCancel` child of it.

    Each returns `""` and an error with `err == ErrFromPage` and `errors.Is(err, pagectx.ErrFromPage)`. The fake server's recorded requests stay at zero.
  - `TestW29CompleteUnmarkedUnchanged`: on `context.Background()`, `Complete` returns `okReply`'s text, and the server got one request.
  - W29's case on a context that holds only a logged path is §2's, with `WithLogPath`.

- [ ] **Step 2: Run them to see them fail.**
  Run: `go test ./pkg/llm -run '^TestW29' -count=1`
  Expected: build failure, `undefined: ErrFromPage`.

- [ ] **Step 3: Implement.**
  - Declare `var ErrFromPage = pagectx.ErrFromPage` in `pkg/llm/service.go`.
  - `Complete`'s first statement returns `"", ErrFromPage` when `pagectx.Guard(ctx)` is non-nil. This comes before the `WithTimeout` and before any log line. The refusal is the caller's to report, and it logs nothing here.

- [ ] **Step 4: Run the package.**
  Run: `go test ./pkg/llm -count=1 -race -v 2>&1 | grep -E '^(--- (PASS|FAIL)|ok|FAIL)'`
  Expected: `--- PASS: TestW29CompleteRefusesMarkedContext`, `--- PASS: TestW29CompleteUnmarkedUnchanged`, every existing test passing, and `ok`.

- [ ] **Step 5: Add one bullet to `pkg/llm/CLAUDE.md`.** `Complete` refuses a page's context with `ErrFromPage` before any provider request, and any new paid method follows `pkg/pagectx/CLAUDE.md`.

- [ ] **Step 6: Commit** with subject `llm: Complete refuses a page's context`.

### Task 3: `pkghttp.PostBytes` and the pieces it shares with `GetBytes` (W28)

**Files:**
- Modify: `pkg/http/http.go`:
  - the `var` block: add `ErrNotSent`, `ErrTooLarge` (and `errBodyTooLarge = ErrTooLarge`), `postDefaultTimeout` and `postClient`; point `noRedirectClient` and `postClient` at one `noRedirect` func;
  - the type block: add `Header`;
  - add `noRedirect` and `readBounded`, switch `GetBytes` to `readBounded`, and add `PostBytes` after it.
- Create: `pkg/http/postbytes_test.go`
- Modify: `pkg/http/CLAUDE.md` (the `GetBytes` bullet, and new bullets beside it)

**Interfaces:**
- Consumes: nothing from Tasks 1-2.
- Produces: `Header`, `PostBytes`, `ErrNotSent` and `ErrTooLarge`, as in Global Constraints. §2's code exchange and the decisions design call them.

- [ ] **Step 1: Write the failing tests** in `pkg/http/postbytes_test.go` (package `http`). Every test is named `TestW28*`. Helpers set `postClient.Transport` / `noRedirectClient.Transport` per "Test seams" and restore them; each case names its transport, and one that names none uses a clone of its `httptest` server's. Every waiting handler returns on `r.Context().Done()`. "No response" below means status `0` and a nil header.
  - `TestW28BodyAtLimit`: exactly `maxBytes` (64) comes back whole, nil error.
  - `TestW28BodyOverLimit`: 65 flushed bytes give `ErrTooLarge`, with status 200 and `respHeader`.
  - `TestW28ContentLengthOverLimit`: a `Content-Length` of 65 gives `ErrTooLarge`, with status and `respHeader`.
  - `TestW28RedirectNotFollowed`: a `302` comes back with its `Location`, nil error; the second server gets no request.
  - `TestW28RetryAfterReturned`: a `429` with `Retry-After: 7` comes back in `respHeader`, nil error.
  - `TestW28StatusBesideDeadlineInBody`: a 100 ms deadline ends the body read: `DeadlineExceeded`, not `ErrNotSent`, status 200 and `respHeader`.
  - `TestW28StatusBesideBodyCutShort` (raw listener, `DefaultTransport` clone): `Content-Length: 100` and 10 bytes, then close: status 200 and `respHeader`, an error neither `ErrNotSent` nor `ErrTooLarge`.
  - `TestW28RefusedConnection` (`DefaultTransport` clone): a closed listener's address gives `ErrNotSent`, no response.
  - `TestW28ClosedWithoutAnswer` (raw listener, `DefaultTransport` clone): read through the body, close: an error, not `ErrNotSent`.
  - `TestW28UntrustedCertificate` (`DefaultTransport` clone): an `httptest` TLS server gives `ErrNotSent`, no response, handler never reached.
  - `TestW28TLSHandshakeNeverAnswered` (`DefaultTransport` clone): a TCP listener that never answers, 100 ms deadline: `DeadlineExceeded`, not `ErrNotSent`, within 200 ms, no response.
  - `TestW28CancelledBeforeCall`: a context cancelled before the call gives `Canceled`, not `ErrNotSent`, no response, server never reached; subtests `http1` and `http2 warmed` (an `EnableHTTP2` TLS server, warmed by one post with `ProtoMajor == 2`).
  - `TestW28CancelledWithCause` (`DefaultTransport` clone): `cancel(errors.New("my cause"))` gives `Canceled`, not `ErrNotSent`.
  - `TestW28UnsupportedSchemeAndNoHost`: `ftp://<server>/x` and `http:///x` each give an error that is not `ErrNotSent`, no response, `GetConn` never fired; the server is never reached.
  - `TestW28StubRoundTripper` (the stub, which fails): an error that is not `ErrNotSent`, no response.
  - `TestW28UnparseableURLAndBadHeader`: `http://a b/` and a header value `"a\nb"` each give an error that is not `ErrNotSent`, `GetConn` never fired, server never reached.
  - `TestW28SendsHeaderAndBody`: the server sees `POST`, the caller's `Content-Type` and the exact bytes. A caller `ClientTrace` whose `GetConn` changes the caller's map (a slice element and a key) does not change what the server sees, so the header was copied; the caller's map gains no key.
  - `TestW28CancelledUnbuildableRequest` (`DefaultTransport` clone): a context cancelled before the call and `http://a b/` give `context.Canceled` alone, not `ErrNotSent`, no response.
  - `TestW28CtxEndedBeforeTooLarge` (a stub `RoundTripper` that cancels `ctx`, then answers 200 with `Content-Length: 100`; `maxBytes` 10): `context.Canceled` alone, not `ErrTooLarge`, with status 200 and `respHeader`.
  - `TestW28DeadlineCauseInBody`: a `context.WithTimeoutCause` 100 ms deadline ends the body read: `DeadlineExceeded`, the error is `ctx.Err()` itself and not the cause, with status 200 and `respHeader`.
  - `TestW28NilHeader`: a nil header and a 3-byte body: the server sees no `Content-Type` and a `Content-Length` of 3.
  - `TestW28FirstWriteFails` (`DialContext` replaced by one whose connections fail every write with nothing written): a plain error (not `ErrNotSent`, not a context error), `GotConn` once, handler not reached.
  - `TestW28ReusedConnRedialRefused` (`DialContext` replaced: the first dial connects, every later one is refused): after a warm-up post, a POST with `Idempotency-Key` that the handler reads and hangs up on gives a plain error, not `ErrNotSent`; the handler is reached once, and at least two dials and two `GetConn`s show net/http redialled.
  - `TestW28ContextDeadline`: a 100 ms deadline against a server that waits 2 s ends within 200 ms with `DeadlineExceeded`, not `ErrNotSent`, no response.
  - `TestW28DefaultTimeout`: `postDefaultTimeout` = 100 ms. A 300 ms deadline and a server answering at 200 ms succeeds. With no deadline, a server that never answers and (`DefaultTransport` clone) a TLS listener that never answers each end within 200 ms with `DeadlineExceeded`, not `ErrNotSent`, no response.
  - `TestW28GetBytesFixedTimeout`: `noRedirectClient.Timeout` = 100 ms against a server that never answers: with no `ctx` deadline and with a 1 s one, `GetBytes` errors within 200 ms.
  - `TestW28MaxBytesZeroAndNegative`: for `GetBytes` and `PostBytes`, at `maxBytes` 0 and -1, an empty body reads as empty with a nil error, and one byte (with and without `Content-Length`) gives `ErrTooLarge`.
  - `TestW28MaxInt64`: `GetBytes` and `PostBytes` at `math.MaxInt64` return a 100-byte body whole (with and without `Content-Length`).
  - `TestW28GetBytesTooLarge`: a `GetBytes` body over `maxBytes`, and a `Content-Length` over it, each match `errors.Is(err, ErrTooLarge)` with the text `http: response body too large`.
  - `TestW28HTTP2DeadlineNotErrNotSent`: over a warmed HTTP/2 connection (one post first, `ProtoMajor == 2`), an 8 MiB body to a handler that never reads, 40 ms deadline, 50 tries: each `DeadlineExceeded`, not `ErrNotSent`.
  - `TestW28ConcurrentCalls`: call A waits at a handler that read its body; call B to a refused port gives `ErrNotSent`; the handler hangs up and A gives an error that is not `ErrNotSent`.
  - `TestW28GotConnBeforeHandler`: a `ClientTrace` on `ctx` whose `GotConn` waits 100 ms sees no handler begun, over HTTP/1.1 and HTTP/2, on a new (`Reused` false) and a reused (`Reused` true) connection.

- [ ] **Step 2: Run them to see them fail.**
  Run: `go test ./pkg/http -run '^TestW28' -count=1`
  Expected: build failure, `undefined: PostBytes`.

- [ ] **Step 3: Implement.**
  - `noRedirect(*http.Request, []*http.Request) error` returns `http.ErrUseLastResponse`; `noRedirectClient` and `postClient` both reference it.
  - `readBounded(resp *http.Response, maxBytes int64) ([]byte, error)`: clamp `maxBytes` < 0 to 0; `Content-Length` over it is `ErrTooLarge`; read `maxBytes` through `io.LimitReader`, then probe one byte: a byte read is `ErrTooLarge`, `io.EOF` is success.
  - `GetBytes` calls `readBounded` and is otherwise unchanged.
  - `PostBytes`, in this order:
    1. When `ctx` has no deadline, derive one from `postDefaultTimeout`.
    2. Put a `ClientTrace` on `ctx` whose `GetConn` and `GotConn` each set an `atomic.Bool`; build the request with it. A build error is `ctx.Err()` when `ctx` has ended, else plain.
    3. Copy `header`'s entries into the request's own header. Never assign the caller's map.
    4. On a `Do` error: `ctx.Err()` when `ctx` has ended; else `fmt.Errorf("%w: %w", ErrNotSent, err)` when `GetConn` fired and `GotConn` did not; else `err`.
    5. `readBounded` the response, returning the status and `resp.Header` with every outcome after `Do`. Any read error, `ErrTooLarge` included, is `ctx.Err()` when `ctx` has ended.

- [ ] **Step 4: Run the package.**
  Run: `go test ./pkg/http -count=1 -race -v 2>&1 | grep -E '^(--- (PASS|FAIL)|ok|FAIL)'`
  Expected: a `--- PASS` line for every test named in Step 1, every existing test (G1 included) passing, and `ok`.

- [ ] **Step 5: Run the timing cases 20 times.**
  Run: `go test ./pkg/http -count=20 -race -run 'TestW28(ContextDeadline|DefaultTimeout|TLSHandshakeNeverAnswered|GetBytesFixedTimeout|HTTP2DeadlineNotErrNotSent|StatusBesideDeadlineInBody|GotConnBeforeHandler|ConcurrentCalls|ReusedConnRedialRefused|FirstWriteFails|CancelledBeforeCall)$'`
  Expected: `ok`.

- [ ] **Step 6: Update `pkg/http/CLAUDE.md`.** The `GetBytes` bullet names `ErrTooLarge` and its own fixed 10 s. New bullets: the shared `noRedirect` and `readBounded` (`maxBytes` < 0 counts as 0, `math.MaxInt64` reads all), and `PostBytes`: the deadline, the error order in Global Constraints, only `ErrNotSent` safe to retry and bounded, `Idempotency-Key` letting net/http replay, and the test seams.

- [ ] **Step 7: Commit** with subject `http: PostBytes, a bounded POST that tells unsent from failed`.

### Task 4: Verification, the CI list, C1 and every test by name

Model tier: cheap. Every command and its passing output are written out below.

**Files:** none, unless a check needs a fix.

- [ ] **Step 1: Run the CI list.** Run each command in Global Constraints "CI" from the repo root.
  Expected: each exits 0, and `gofmt -l` prints nothing. If `npx` cannot reach its registry, record the `plugin` job as not run, with the reason.

- [ ] **Step 2: Check C1, go.mod and the spec files.**
  Run: `git diff origin/main -- '*_test.go' | grep -E '^-([^-]|$)'; git diff --stat origin/main -- go.mod go.sum docs/superpowers/specs/`
  Expected: no output from either.

- [ ] **Step 3: Run every §1 test by name.**
  ```bash
  OUT="$(mktemp)"
  go test ./pkg/pagectx ./pkg/llm ./pkg/http -count=1 -race -v 2>&1 | tee "$OUT" | grep -E '^(ok|FAIL)'
  for name in W24GuardMarked W24GuardUnmarked \
    W29CompleteRefusesMarkedContext W29CompleteUnmarkedUnchanged \
    W28BodyAtLimit W28BodyOverLimit W28ContentLengthOverLimit W28RedirectNotFollowed \
    W28RetryAfterReturned W28StatusBesideDeadlineInBody W28StatusBesideBodyCutShort \
    W28RefusedConnection W28ClosedWithoutAnswer W28UntrustedCertificate \
    W28TLSHandshakeNeverAnswered W28CancelledBeforeCall W28CancelledWithCause \
    W28UnsupportedSchemeAndNoHost W28StubRoundTripper W28UnparseableURLAndBadHeader \
    W28SendsHeaderAndBody W28CancelledUnbuildableRequest W28CtxEndedBeforeTooLarge \
    W28DeadlineCauseInBody W28NilHeader W28FirstWriteFails W28ReusedConnRedialRefused \
    W28ContextDeadline W28DefaultTimeout W28GetBytesFixedTimeout W28MaxBytesZeroAndNegative \
    W28MaxInt64 W28GetBytesTooLarge W28HTTP2DeadlineNotErrNotSent W28ConcurrentCalls \
    W28GotConnBeforeHandler; do
    grep -qE -- "--- PASS: Test${name}( |$)" "$OUT" || echo "missing $name"
  done
  grep -c -- '--- FAIL' "$OUT"
  go test ./... -count=1 -race 2>&1 | grep -E '^(FAIL|ok)' | grep -c '^FAIL'
  ```
  Expected:
  - three `ok` lines and no `missing` line;
  - a FAIL count of `0` from the named run;
  - `0` from the whole suite, which is C1.

  Keep `$OUT` for the PR description.

- [ ] **Step 4: Commit any fix** that Steps 1–3 needed, with subject `web pages §1: CI fixes`. If nothing needed fixing, this task makes no commit.
