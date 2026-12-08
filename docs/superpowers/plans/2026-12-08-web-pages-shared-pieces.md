# Web sign-in and pages §1, PostBytes and pkg/pagectx Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship the design's §1: the leaf package `pkg/pagectx`, `Complete`'s page guard in `pkg/llm`, and `pkghttp.PostBytes`.

**Architecture:** `pkg/pagectx` keeps two context values, the page mark and the logged path, and one sentinel, `ErrFromPage`, which `Guard` returns on any context derived from a marked one. `pkg/llm` aliases that sentinel, and `Complete` calls `Guard` before anything else. `PostBytes` sits beside `GetBytes` in `pkg/http`. It uses the same transport and no-redirect rule but no fixed client timeout. It watches `httptrace`'s `WroteRequest` to tell "nothing was sent" apart from a failure after the write.

**Tech Stack:** Go 1.25 (`go 1.25.0` in go.mod), `net/http`, `net/http/httptrace`, `net/http/httptest`. No module changes.

**Spec:** `docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md` §1 (approved 2026-11-30, as on main at 3eeac61)

The binding text is in these parts of the design:
- API contract: the Go surface block's `package http` and `package pagectx` parts, and "Errors without a status".
- Fit with existing features: the `pkg/http`, `pkg/pagectx` and `pkg/llm` rows.
- Failure and rollback: the "A page request reaches a paid call" row.
- How we'll know it works: the replaced-fields list, `pagectx.Guard`'s cases in W24, W28, W29 and C1.
- Decisions: the `PostBytes`, `ErrFromPage` and `Complete` page-guard entries.
- Delivery: §1.

## Global Constraints

- **Branch:** `claude/sleepy-babbage-yagb39-web-pages-1`, from origin/main 3eeac61. Line citations below are at 3eeac61.
- **Files you must not change:**
  - Any file under `docs/superpowers/specs/`.
  - Any line of a test file that exists on origin/main. This makes C1 checkable: new tests go in new files.
  - `go.mod` and `go.sum`.
- **Signatures, exactly as the design gives them:**
  ```go
  // package pagectx
  func Mark(ctx context.Context) context.Context
  func IsPage(ctx context.Context) bool
  func WithLogPath(ctx context.Context, path string) context.Context
  func LogPath(ctx context.Context) (path string, ok bool)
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
- **`PostBytes`'s errors**, told apart with `errors.Is`:
  - `ErrNotSent` when no byte of the request was written: a refused or failed dial, TLS, or `ctx` ending first;
  - `ErrTooLarge` when the body or its `Content-Length` passes `maxBytes`;
  - `ctx.Err()` when `ctx` ends after the request was written;
  - a plain error for any other failure after the write.
- **`PostBytes`'s deadline:** no fixed client timeout. The call ends at `ctx`'s deadline, and after 10 s only when `ctx` has none. The 10 s is an unexported package variable that tests set to 100 ms.
- **Out of scope (§2):**
  - `app.Page`, `app.WebSignIn` and `router.go`;
  - `pkg/auth` web sign-in;
  - every reader of the logged path: `RequestLogger`, `Controller`'s log lines, `Problem`, `apierror.Write` and `Recover`;
  - `RenderPage` and `NewPage`;
  - the dialer seam and the rewritten rules.
- **Commit form:** every commit ends with the two trailer lines:
  ```
  git commit -F - <<'EOF'
  <subject>

  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
  EOF
  ```
- **CI** (.github/workflows/ci.yml):
  - job `verify`: `go build ./...`, `go vet ./...`, `test -z "$(gofmt -l $(git ls-files '*.go'))"`, `go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...`, `make check-api`, `go test ./... -count=1 -race`;
  - job `plugin`: `npx -y @anthropic-ai/claude-code@2.1.311 plugin validate . --strict`, and the same for `plugins/standard`.

## Review Focus

The design implies these five failure modes, but none of W24, W28, W29 or C1 names them. Most likely first:

1. **A response cut off mid-body after a `200`.** The decisions design retries only `ErrNotSent`. If this case came back as `ErrNotSent`, a paid call would be sent twice. The caller must get a plain error, not `ErrNotSent` and not `ErrTooLarge`, with the status. Test: Task 3, `TestPostBytesBodyCutMidway`.
2. **A context cancelled before the call.** Nothing reaches the server. Both `errors.Is(err, ErrNotSent)` and `errors.Is(err, context.Canceled)` hold, so a caller can test for either. Test: Task 3, `TestPostBytesCancelledBeforeSend`.
3. **The caller's header and body.** The server sees `POST`, the caller's `Content-Type` and the exact body bytes. A `nil` header works. The caller's header map is never shared with the request, so it is unchanged after the call. Test: Task 3, `TestPostBytesSendsHeaderAndBody` and `TestPostBytesNilHeader`.
4. **`ErrTooLarge` keeps the status and headers,** so a caller can still log what the server answered. Test: Task 3, the assertions in `TestW28BodyOverLimit` and `TestW28ContentLengthOverLimit`.
5. **The mark and the logged path are independent.** `WithLogPath` on a marked context keeps the mark, and `Mark` on a context with a logged path keeps the path. Both survive `context.WithoutCancel`, which §2's `SignedIn` context is built from. Test: Task 1, `TestMarkAndLogPathIndependent`.

---

### Task 1: `pkg/pagectx` (W24's `Guard` cases)

**Files:**
- Create: `pkg/pagectx/pagectx.go`
- Create: `pkg/pagectx/pagectx_test.go`
- Create: `pkg/pagectx/CLAUDE.md`

**Interfaces:**
- Consumes: nothing.
- Produces: the `package pagectx` surface in Global Constraints. Tasks 2 and 3 of this plan, §2, and the weather, planning loop and decisions designs build on it.

- [ ] **Step 1: Write the failing tests** in `pkg/pagectx/pagectx_test.go` (package `pagectx`):
  - `TestW24GuardMarked`: for `Mark(context.Background())`, a `context.WithCancel` child of it, and a `context.WithValue` grandchild, `Guard` returns `ErrFromPage` itself (`==`) and `IsPage` is true.
  - `TestW24GuardUnmarked`: for `context.Background()` and a `WithValue` child of it, `Guard` returns nil and `IsPage` is false.
  - `TestLogPath`: `LogPath(context.Background())` returns `("", false)`. `WithLogPath(ctx, "/trips/{id}")` returns `("/trips/{id}", true)`, and so do a `WithCancel` child and a `context.WithoutCancel` child.
  - `TestMarkAndLogPathIndependent`: `WithLogPath(Mark(bg), p)` has `IsPage` true. `Mark(WithLogPath(bg, p))` has `LogPath` `(p, true)`. `context.WithoutCancel` of either keeps both. `Mark` alone leaves `LogPath` `("", false)`.

- [ ] **Step 2: Run them to see them fail.**
  Run: `go test ./pkg/pagectx -count=1`
  Expected: build failure, `undefined: Mark`.

- [ ] **Step 3: Implement the surface in `pkg/pagectx/pagectx.go`.**
  - Use two unexported struct key types.
  - Set `ErrFromPage = errors.New("pagectx: a page request cannot make a paid call")`.
  - `Guard` returns `ErrFromPage` when `IsPage(ctx)`.
  - The package doc comment says what the mark means: this request is a page's or the sign-in callback's, and paid calls refuse it. It also says that `pagectx` stays a leaf.

- [ ] **Step 4: Run the tests and check the imports.**
  Run: `go test ./pkg/pagectx -count=1 -race -v && go list -f '{{join .Imports " "}}' ./pkg/pagectx`
  Expected: four `--- PASS` lines, then exactly `context errors`.

- [ ] **Step 5: Write `pkg/pagectx/CLAUDE.md`.** The wording is yours. It carries three rules:
  - A package that makes a paid call calls `pagectx.Guard(ctx)` before anything else, and declares `var ErrFromPage = pagectx.ErrFromPage`, so one `errors.Is` answers for every such package.
  - `pagectx` imports only `context` and `errors`. `pkg/http`, `apierror` and the paid packages read it without importing each other.
  - Only `router.go` marks a context (§2). Handlers never call `Mark`.

- [ ] **Step 6: Commit** with subject `pagectx: the page mark, the logged path and ErrFromPage`.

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

### Task 3: `pkghttp.PostBytes` (W28)

**Files:**
- Modify: `pkg/http/http.go`:
  - the `var` block at :21-47: add `ErrNotSent`, `ErrTooLarge`, the default timeout and the POST client;
  - the type block at :49-52: add `Header`;
  - add `PostBytes` after `GetBytes` (:125-155).
- Create: `pkg/http/postbytes_test.go`
- Modify: `pkg/http/CLAUDE.md` (beside the `GetBytes` bullet, :18-23)

**Interfaces:**
- Consumes: nothing from Tasks 1-2.
- Produces: `Header`, `PostBytes`, `ErrNotSent` and `ErrTooLarge`, as in Global Constraints. §2's code exchange and the decisions design call them.

- [ ] **Step 1: Write the failing tests** in `pkg/http/postbytes_test.go` (package `http`, so it can set the default timeout). Use `httptest.NewServer` unless a raw `net.Listener` is named. Every server that waits returns on `r.Context().Done()`, so `Close` never hangs. No test calls `t.Parallel`, since one test sets a package variable.
  - `TestW28BodyAtLimit`: a body of exactly `maxBytes` (64) comes back whole, with a nil error.
  - `TestW28BodyOverLimit`: 65 bytes, flushed so no `Content-Length` is sent, give `ErrTooLarge`. The status (200) and `respHeader` still come back.
  - `TestW28ContentLengthOverLimit`: a `Content-Length` of 65 gives `ErrTooLarge`, with the status and `respHeader`.
  - `TestW28RedirectNotFollowed`: a `302` with a `Location` to a second server comes back as status 302, with `respHeader.Get("Location")` set and a nil error. The second server gets no request.
  - `TestW28RetryAfterReturned`: a `429` with `Retry-After: 7` comes back as status 429 with `respHeader.Get("Retry-After") == "7"` and a nil error.
  - `TestW28RefusedConnection`: listen on `127.0.0.1:0`, close the listener, and post to its address. `errors.Is(err, ErrNotSent)`.
  - `TestW28ClosedWithoutAnswer`: a raw listener reads the request through the end of its body, then closes the connection. `err != nil` and `!errors.Is(err, ErrNotSent)`.
  - `TestW28ContextDeadline`: the server waits 2 s. A 100 ms context deadline ends the call within 200 ms, with `errors.Is(err, context.DeadlineExceeded)`.
  - `TestW28DefaultTimeout`: set the default to 100 ms, and restore it with `t.Cleanup`. Then:
    - With a 300 ms context deadline, a server answering at 200 ms succeeds.
    - With `context.Background()`, a server answering at 300 ms fails with `errors.Is(err, context.DeadlineExceeded)` within 200 ms.
  - `TestPostBytesSendsHeaderAndBody`: the server records the method, `Content-Type` and body. A call with `Header{"Content-Type": {"application/json"}}` and `[]byte(`{"a":1}`)`:
    - the server sees `POST`, that type and those exact bytes;
    - the caller's map still has exactly one key afterwards.
  - `TestPostBytesNilHeader`: a nil header posts and returns 200 with a nil error.
  - `TestPostBytesCancelledBeforeSend`: with a context cancelled before the call:
    - `errors.Is(err, ErrNotSent)` and `errors.Is(err, context.Canceled)` both hold;
    - the server's request count is 0.
  - `TestPostBytesBodyCutMidway`: a raw listener answers `HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\n` and 10 bytes, then closes. The call returns:
    - status 200;
    - `err != nil`;
    - `!errors.Is(err, ErrNotSent)` and `!errors.Is(err, ErrTooLarge)`.

- [ ] **Step 2: Run them to see them fail.**
  Run: `go test ./pkg/http -run '^(TestW28|TestPostBytes)' -count=1`
  Expected: build failure, `undefined: PostBytes`.

- [ ] **Step 3: Implement.** Set up the package-level pieces:
  - `ErrTooLarge = errors.New("http: response body too large")`. Make `errBodyTooLarge` the same value, so `GetBytes` and its G1 tests are unchanged. Its doc comment names `ErrTooLarge`.
  - `ErrNotSent = errors.New("http: request not sent")`.
  - An unexported `postDefaultTimeout = 10 * time.Second`.
  - An unexported client with `httpClient.Transport`, the no-redirect `CheckRedirect` and no `Timeout`.

  `PostBytes` runs in this order:
  1. When `ctx` has no deadline, derive one from `postDefaultTimeout`.
  2. Copy `header`'s entries into the request's own header. Never assign the caller's map.
  3. Attach a `httptrace.ClientTrace` whose `WroteRequest` sets an `atomic.Bool`. `WroteRequest` fires whenever a write was attempted on a live connection, whatever its `Err`, so "it never fired" is the safe reading of "nothing was sent".
  4. On a `Do` error:
     - if `WroteRequest` never fired, return `fmt.Errorf("%w: %w", ErrNotSent, err)`;
     - else, if the derived context has ended, return its `Err()`;
     - else return `err`.
  5. Read the response as `GetBytes` does, returning the status and `resp.Header` with every outcome after `Do`. A read error is the derived context's `Err()` when it has ended, else the read error.

- [ ] **Step 4: Run the package.**
  Run: `go test ./pkg/http -count=1 -race -v 2>&1 | grep -E '^(--- (PASS|FAIL)|ok|FAIL)'`
  Expected: a `--- PASS` line for every test named in Step 1, every existing test (G1 included) passing, and `ok`.

- [ ] **Step 5: Add a `PostBytes` bullet to `pkg/http/CLAUDE.md`** beside `GetBytes`'s. It covers:
  - the call ends at `ctx`'s deadline, after 10 s only without one;
  - the four error kinds;
  - only `ErrNotSent` is safe to retry, since nothing reached the server.

- [ ] **Step 6: Commit** with subject `http: PostBytes, a bounded POST that tells unsent from failed`.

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
  for name in W24GuardMarked W24GuardUnmarked LogPath MarkAndLogPathIndependent \
    W29CompleteRefusesMarkedContext W29CompleteUnmarkedUnchanged \
    W28BodyAtLimit W28BodyOverLimit W28ContentLengthOverLimit W28RedirectNotFollowed \
    W28RetryAfterReturned W28RefusedConnection W28ClosedWithoutAnswer W28ContextDeadline \
    W28DefaultTimeout PostBytesSendsHeaderAndBody PostBytesNilHeader \
    PostBytesCancelledBeforeSend PostBytesBodyCutMidway; do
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
