# Web sign-in and pages §2 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship the design's §2: web sign-in and its callback in `pkg/auth`; the entry kinds `app.Page` and `app.WebSignIn` with their startup checks, form parsing, page mark and route order in `router.go`; `Handler()`'s `logPathMW`, `publicSkip` and `uncleanNotFound`, `mountPages`' `StrictSlash` walk and `App.budget`; the logged path in `pkg/pagectx` and its readers in `pkg/http` and `apierror`; `Controller.RenderPage` and `NewPage`; the rewritten rules, the docs and `app/page/CLAUDE.md`; tests W1–W27, G1, C1, and W24's and W29's logged-path cases.

**Architecture:** `NewApp` takes the page and sign-in entries out of the routes slice (`takePages`, beside `takeMCP`), builds the router from the rest, mounts the connector, then `mountPages` mounts each page and last the callback, so the router holds the app's routes, the connector, the pages, then the callback. `mountPages` returns a list of logged routes and an `isPublic` function; with either, `Handler()` adds three wrappers: `logPathMW` outside the whole chain stores the logged path in the request context, `publicSkip` in the auth slot lets a page's or the callback's own request past the auth layer, and `uncleanNotFound` around `App.inner` answers every unclean path with the `404`. Every log site and `apierror.Write` read the logged path from `pkg/pagectx`, a leaf, so no page capability reaches a log line or a problem. `pkg/auth` keeps no session: `BeginWebSignIn` seals `state`, the PKCE verifier and the page's data into one cookie, and `WebCallback` opens it, exchanges the code with `pkghttp.PostBytes` and tells the app's `WebSignInResult` once.

**Tech Stack:** Go 1.25.0 (go.mod, unchanged), gorilla/mux v1.8.1, `golang.org/x/oauth2` v0.36.0 (already direct), standard library `crypto/hkdf`, `crypto/aes`, `crypto/cipher`, `html/template`, `embed`, `net/http/httptest`. No module changes.

**Spec:** `docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md` §2 (revision 36, approved 2026-12-12; "the design" below, cited by line as on main at 10349e4)

Every section of the design binds: Fit with existing features (the "Changed" table, lines 147-158, and "Pages", 160-199); API contract (217-827); Scaling (833-891); Infrastructure and dependencies (893-967); Security (969-1081); Failure and rollback (1083-1097); How we'll know it works (1099-1669); Decisions (1747-2034); Left to the builder (2036-2046); Delivery §2 (1729-1745). Where this plan and the design differ, the design wins: stop and report. The design's own line numbers for code are as at 3eeac61 and have moved; this plan gives today's.

## Global Constraints

- **Base.** Branch `claude/sleepy-babbage-yagb39-web-pages`, worktree `/home/user/sga-wsp2`, at origin/main 10349e4. Work only there. Do not push and do not open a PR until Task 14 passes.
- **Do not change:** any file under `docs/superpowers/specs/`; any plan file on main; any existing line of a test file on main (add new files or new functions; C1); `go.mod`, `go.sum`; `main.go`, `config.yml`, `api/v1/`; the signatures of `newRouter`, `mount`, `mountConnector`, `takeMCP`, `TimeoutMW`, `Buffered`, `GetBytes`, `PostBytes`; `auth.Service.Middleware()`'s behaviour; `pagectx.Mark` and `Guard`.
- **C1.** Every test on main passes unchanged. No test is skipped, disabled or weakened. An app with no page and no `app.WebSignIn` entry behaves as on main: `mountPages` returns a nil list and a nil `isPublic`, leaves the router as it found it, and `Handler()` adds no wrapper.
- **Errors to API clients** are RFC 9457 problem+json through `apierror`, never hand-rolled JSON or `http.Error`. A page renders its own HTML screens with `RenderPage`; errors from before or around the page's code (the router's 404 and 405, the form checks' 400, 413 and 415, the 504 and the 500) stay problem+json on every path.
- **`main.go` is the only composition root.** This part adds no route, service or config key to this repo's `main.go` or `config.yml`.
- **Go style** is owned by `~/.claude/go-style-CLAUDE.md`. That file does not exist in this environment, so follow the code on main: receivers named `this` (staticcheck.conf `-ST1006`); comments say why or state a contract, never restate the code; doc comments on exported names; no unused unexported identifier (U1000), test fixtures included; test names start with the design's id (`TestW11PublicRouting`); errors wrapped with `%w`; no `t.Parallel` in `app` (it swaps `newLogger`, `timeoutBudget` and the auth hook) or in a test that replaces a package seam.
- **CI (must pass at every commit):** `go build ./...`; `go vet ./...`; `test -z "$(gofmt -l $(git ls-files '*.go'))"`; `go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...`; `make check-api`; `go test ./... -count=1 -race`. CI's `plugin` job also runs `npx -y @anthropic-ai/claude-code@2.1.311 plugin validate . --strict` and the same for `plugins/standard`.
- **Commits.** One commit per task, `git commit -F -` with the task's subject, a blank line, and exactly:
  ```
  Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
  ```
- **No secrets.** Tests use made-up keys and markers. No real key, token, cookie or personal data in code, tests, docs or commit messages.
- **Go surface (design 222-263), exact:**
  ```go
  // package app
  func Page(path string, controller interface{}) interface{}
  func WebSignIn(result interface{}) interface{} // a struct pointer implementing auth.WebSignInResult; exported fields injected

  // package auth, added to Service
  BeginWebSignIn(w http.ResponseWriter, r *http.Request, data string) error
  WebSignInOn() bool
  WebCallback(result WebSignInResult, budget time.Duration) http.Handler
  type FailReason string
  const (FailExpired FailReason = "expired"; FailDenied FailReason = "denied"; FailUnavailable FailReason = "unavailable")
  type WebSignInResult interface {
      SignedIn(ctx context.Context, who Identity, data string) (path string, err error)
      Failed(ctx context.Context, reason FailReason, data string) (path string)
  }
  var ErrWebSignInOff, ErrDataTooLarge, ErrCrossSite error

  // package http
  type Page struct{ /* unexported */ }
  func NewPage(fs embed.FS, name string) *Page
  func (this Controller) RenderPage(w ResponseWriter, r *Request, status int, page *Page, data any) // status 200-599, not 204 or 304

  // package pagectx
  func WithLogPath(ctx context.Context, path string) context.Context // path "" returns ctx unchanged
  func LogPath(ctx context.Context) (path string, ok bool)
  ```
- **Imports.** `pkg/pagectx` imports only `context` and `errors`. `package app`'s non-test imports include neither `pkg/llm` nor `pkg/decide`. `pkg/auth` does not import `app`.
- **Bounds (design 840-846 and the flow), each tested at the limit and one past it:** `Begin` data 1,024 bytes; flow cookie `Max-Age=600`, at most 4,096 bytes read and 1,503 written (1,099 before sealing); `state` exactly 43 characters; `code` 1-512 bytes; a logged `error` value 1-64 bytes of `[a-z_]`, else `other`; the exchange answer 65,536 bytes; 4 exchanges in flight and 60 started in any 60 s per instance; page request body 65,536 bytes; rendered page 1,048,576 bytes; `RenderPage` status 200-599 without 204 and 304; callback deadlines 5 s, `budget` − 2 s and `budget` − 1 s, each measured from the callback's start; `WebCallback` budget at least 8 s; `timeoutBudget` 10 s.
- **The flow cookie (design 432-460).** Name `__Host-signin`; `Path=/`, `HttpOnly`, `Secure`, `SameSite=Lax`, `Max-Age=600`. Layout: 1 version byte `1`; 8 bytes expiry, Unix seconds, big-endian; 32 bytes `state`; 32 bytes verifier; 2 bytes length of `data`, big-endian; `data`. Sealed with AES-256-GCM; key `hkdf.Key(sha256.New, secret, nil, "simplegoapp auth web sign-in v1", 32)` from `crypto/hkdf`; a fresh 12-byte nonce before the ciphertext; the cookie name as associated data; the value base64url without padding. Cleared with the same name and attributes and `Max-Age=0`.
- **WorkOS requests.** `302` to `<auth_workos_base_url>/user_management/authorize` with `response_type=code`, `client_id`, `redirect_uri`, `state`, `code_challenge`, `code_challenge_method=S256`, `provider=GoogleOAuth`. Exchange: `PostBytes` to `<auth_workos_base_url>/user_management/authenticate`, headers `Content-Type: application/json` and `Accept: application/json`, body `{"client_id","client_secret","grant_type":"authorization_code","code","code_verifier"}`, at most 65,536 bytes read, only `user.id` decoded. The redirect URI is `auth_resource`'s scheme and host followed by `/auth/web/callback`.
- **Config keys (design 920-939).** `auth_client_id` (absent or empty: web sign-in off), `auth_api_key`, `auth_web_secret` (at least 32 bytes), `auth_workos_base_url` (declared but empty: `https://api.workos.com`).
- **Response headers.** A page: `Content-Type: text/html; charset=utf-8`; `Content-Security-Policy: default-src 'none'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; form-action 'self'; frame-ancestors 'none'; base-uri 'none'`; `X-Content-Type-Options: nosniff`; `Referrer-Policy: no-referrer`; `Cache-Control: no-store`. `Begin`'s `302` and the callback's `303`: `Referrer-Policy: no-referrer`.
- **Problem details (exact):** `413` `request body too large`; `415` `form body must be application/x-www-form-urlencoded`; `400` `malformed form body`; `404` `no such route`; `500` `internal server error`.
- **Log words tests read (exact):** cookie failure reasons `missing`, `too large`, `tampered`, `old version`, `expired`; exchange error classes `not sent`, `ended`, `too large`, `failed`; `other` for an unlisted `error` value; the messages `auth: web sign-in returned an unsafe path`, `auth: web sign-in SignedIn failed`, `auth: web sign-in SignedIn panicked`, `auth: web sign-in Failed panicked`, `auth: web sign-in exchange limit reached`, `page render failed`. Other messages and key names are the builder's (design 2042).
- **Log lines on a request with a logged path (pinned; design 624-626 binds over the "path only" wording at 153).** `Controller`'s five lines (`Upgrade`, `ParseParams`, `ParseBody`, `Respond`, `Problem`) each carry their message, `path` as the logged path, `err_type` (`fmt.Sprintf("%T", err)`) and, for `Problem`, `request_id`, and nothing else: no `err` or `error` text, no `params`, no `body`. So no query value, body byte, response value or error message of such a request reaches a log line. With no logged path set, every line is exactly as on main (C1).
- **Startup panics (messages are this plan's; `<…>` filled as shown):**
  - `auth.NewService`, only when `auth_client_id` is set, in this order: `auth: auth_api_key must be set with auth_client_id`; `auth: auth_web_secret must be set with auth_client_id`; `auth: auth_web_secret must be at least 32 bytes`; in production `auth: in production auth_workos_base_url must start with https://`.
  - `WebCallback`, when it is called to build the handler, which is at startup from `mountPages`, never per request: `auth: WebCallback budget must be at least 8s`; with web sign-in off `auth: WebCallback needs auth_client_id`.
  - `takePages`, per entry in slice order, checks in this order:
    1. `app.Page path <path>: controller must be a non-nil pointer to a struct, got <%T>`
    2. `app.Page path <path> must start with /`
    3. `app.Page path <path> does not parse as a route: <error>` (`splitTemplate`'s error, or the throwaway route's `GetPathRegexp` error)
    4. `app.Page path <path> holds <%q of the character>, which a page path's fixed text cannot hold`
    5. `app.Page path <path> must be a clean path`
    6. `app.Page path <path> has a variable in its first segment`
    7. `app.Page path <path>: <controller type> has neither GET nor POST`
    8. `app.Page path <path>: <controller type> has <PUT|DELETE|SOCKET>; a page has only GET and POST`
    9. `field <Name> of <type> is <pkg>.<Type>, which a page or app.WebSignIn value never holds`
    10. `app.Page paths <earlier> and <later> are the same template`
    - `app.WebSignIn registered twice`; `app.WebSignIn value <%T> must be a non-nil pointer to a struct implementing auth.WebSignInResult`; then message 9 for its fields.
  - `mountPages`, in this order:
    1. `app.WebSignIn requires auth.NewService in the service list`
    2. `app.WebSignIn requires auth_client_id: web sign-in is off`
    3. `auth_client_id is set but the routes have no app.WebSignIn entry`
    4. (only with a page or the callback) `StrictSlash is refused in an app with a page or the callback: route <path regexp>`
    5. per page, in slice order, each page checked, injected and mounted before the next: `app.Page path <path> is a public path`; `app.Page path <path> matches the connector path <connector path>`; `app.Page path <path> is already served by an earlier route for <METHOD>`; then `injectFields`' own messages
    6. `/auth/web/callback is already answered by a route on the router`; then `injectFields`' own messages for the `app.WebSignIn` value.
- **Test seams (unexported, restored with `t.Cleanup`):** `pkg/auth`: `service.now` (exists), `service.rand io.Reader` (`crypto/rand.Reader` in production; read 32 bytes for `state`, then 32 for the verifier, then 12 for each nonce), `service.deadlines *callbackDeadlines` (nil in production; read by `WebCallback` after its 8 s check); `settings.workosBaseURL` through `auth_workos_base_url`. `app`: `var timeoutBudget = 10 * time.Second`, set before `NewApp`, which copies it once into `App.budget`. `pkg/http`: the ones §1 left.
- **Test fakes are test-local.** WorkOS is a fake `httptest` server reached through `auth_workos_base_url`; `pkg/auth` and `app` each keep their own in a `_test.go` file. Tests drive `Begin` and the callback with `httptest.NewRecorder` and a small cookie holder that applies each `Set-Cookie` (a `Max-Age` of 0 or less deletes), because `net/http/cookiejar` returns a `Secure` cookie only to https. Markers are distinct strings such as `MARKER-code-7f3a`.
- **Not in §2:** `llm.ChatService`, `pkg/decide`, `pkg/weather` (W13 checks their names as text only); thetraveler's pages; any host; tagging and the recruiter bump, which follow the merge.

## Review Focus

Five inputs the design's tests do not name, most likely to bite first. Each has a test in its owning task.

1. **`unclean` and `cleanPath` drifting apart.** The `404`, the public check and the logged path all rest on `unclean(p)` meaning "`mux`'s cleaning would change `p`". Test: Task 8, `TestUncleanAgreesWithCleanPath` (a table and a fuzz target: `unclean(p) == (cleanPath(p) != p)` for every `p`).
2. **A page controller whose verb methods have pointer receivers.** Path pairs read methods on the struct value, and pages do too, so `func (this *Invite) GET` is not found. Startup must say so (`… has neither GET nor POST`), not serve nothing. Test: Task 9, `TestTakePagesPointerReceiver`.
3. **A chunked page `POST`.** With no `Content-Length` the `413` cannot come before the read. 65,537 chunked bytes get `413 request body too large`; a chunked empty body reaches the controller with a non-nil, empty `r.PostForm`. Test: Task 10, `TestW20ChunkedForm`.
4. **`auth_resource` with a path or a port.** `https://a.example:8443/v1/mcp` gives the redirect URI `https://a.example:8443/auth/web/callback`: the origin only, port kept, path dropped. Test: Task 4, `TestWebRedirectURI`.
5. **`SignedIn` or `Failed` returning an empty path.** `""` fails the return-path rule: the answer is `303` to `/` with the unsafe-path log line, never a `303` with an empty `Location`. Test: Task 6, `TestW8EmptyPath`.

---

### Task 0: Branch is at origin/main, plan committed

**Files:** `docs/superpowers/plans/2026-12-15-web-sign-in-and-pages-s2.md` (this plan, already committed).

**Interfaces:** none.

- [ ] `git fetch origin && git merge-base --is-ancestor origin/main HEAD && git status --short`: exit 0 and no output. If origin/main has moved past 10349e4, stop and report; do not merge on your own.
- [ ] `git diff --name-only origin/main -- docs/superpowers/plans/` prints exactly this file, and `git log --format=%s origin/main..HEAD` shows `docs: plan for web sign-in and pages §2`.
- [ ] Run the CI list once to record a green base. No commit in this task.

### Task 1: The logged path in `pkg/pagectx` (W24's and W29's logged-path cases)

Design: 155, 256-261, 1556-1562, 1572-1577, 1907-1910.

**Files:** Modify `pkg/pagectx/pagectx.go`, `pkg/pagectx/CLAUDE.md`. Test: create `pkg/pagectx/logpath_test.go`, `pkg/llm/logpath_test.go`.

**Interfaces:**
- Consumes: `pagectx.Mark`, `pagectx.Guard`, `pagectx.ErrFromPage`; `pkg/llm`'s test helpers `newAnthropicServer`, `newServiceAt`, `okReply`.
- Produces: `func WithLogPath(ctx context.Context, path string) context.Context` (`""` returns `ctx` itself); `func LogPath(ctx context.Context) (path string, ok bool)` (`ok` true exactly when a non-empty path was stored on `ctx` or an ancestor). The logged-path key is a second unexported key type, distinct from the mark's.

- [ ] **Failing tests.**
  - `TestW24LogPath`: `LogPath(context.Background())` is `"", false`; `WithLogPath(bg, "")` returns `bg` itself (`==`) and `LogPath` on it is `"", false`; after `WithLogPath(bg, "/invite/{code}")`, `LogPath` on it and on a `WithCancel` child is `"/invite/{code}", true`.
  - `TestW24GuardWithLogPath`: `Guard` is nil on `WithLogPath(bg, "/x")` and on its child; on `Mark(WithLogPath(bg, "/x"))` `Guard` returns `ErrFromPage` and `LogPath` returns `"/x", true`.
  - `TestW29CompleteLogPathOnly` (package `llm`): on `pagectx.WithLogPath(context.Background(), "/invite/{code}")`, `Complete` returns `okReply`'s text with a nil error and the fake provider got one request.
- [ ] Run `go test ./pkg/pagectx ./pkg/llm -run 'TestW24|TestW29' -count=1`: build failure, `undefined: WithLogPath`.
- [ ] Implement. Then `go list -f '{{join .Imports " "}}' ./pkg/pagectx` prints exactly `context errors`.
- [ ] `pkg/pagectx/CLAUDE.md`: the logged path, who sets it (`Handler()`'s `logPathMW` only) and who reads it (`pkg/http`'s log sites and `apierror.Write`); `ok` means a logged path is set; a logged path alone never makes `Guard` refuse.
- [ ] Run the two packages with `-race`: pass. Commit `pagectx: the logged path`.

### Task 2: Every log site and problem reads the logged path

Design: 153 (the "Logged paths in `pkg/http`" row), 197-199, 1028-1031, 1443-1462, 1938-1939. Today's sites: `RequestLogger` pkg/http/middleware.go:118-134; `Recover` :66-90; `Controller`'s five lines pkg/http/http.go:270, 326, 342, 381, 393; `apierror.Write` pkg/http/apierror/apierror.go:54-70.

**Files:** Modify `pkg/http/middleware.go`, `pkg/http/http.go`, `pkg/http/apierror/apierror.go`, `pkg/http/CLAUDE.md`. Test: create `pkg/http/logpath_test.go`, `pkg/http/apierror/logpath_test.go`.

**Interfaces:**
- Consumes: `pagectx.WithLogPath`, `pagectx.LogPath` (Task 1); test helper `levelLogger` (pkg/http/buffered_test.go: `lines()`, `find(msg)`, `text()`).
- Produces (behaviour later tasks rely on; no new exported name). On a request whose context has a logged path:
  - `RequestLogger`'s `path` is the logged path; without one it is `r.URL.Path`, as today.
  - `Controller.Upgrade`, `ParseParams`, `ParseBody`, `Respond` and `Problem` log `path` as the logged path; without one `req.RequestURI`, and the whole line, as today.
  - With a logged path, each of the five lines holds only its message, `path` and `err_type` (`fmt.Sprintf("%T", err)`), plus `request_id` for `Problem`. What that drops, by line: `Upgrade` (http.go:267-271) its `error` text; `ParseParams` (:322-327) `err` and `params`, the query values; `ParseBody` (:338-343) `err` and `body`; `Respond` (:381) `err`, whose text can quote the value being encoded; `Problem` (:390-395), for an error that is not an `*apierror.Error`, `err`. Messages are unchanged (`upgrading to socket`, `parsing query params`, `parsing payload`, `encoding response`, `unhandled error`).
  - `apierror.Write` leaves `instance` out. Without a logged path it is `r.URL.Path`, as today.
  - `Recover`: message `panic recovered`, keys `stack` and `request_id`, and `panic` only when the recovered value is a `runtime.Error`. Without a logged path the line is today's. The `500` problem and the `http.ErrAbortHandler` re-panic are unchanged.

- [ ] **Failing tests** (each also runs the same request with no logged path and asserts today's line, key for key):
  - `TestW22RequestLoggerLogPath`: `/invite/MARKER?q=MARKER` with `WithLogPath(ctx, "/invite/{code}")`: `path` is `/invite/{code}`, and `MARKER` is in no line.
  - `TestW22ControllerLinesLogPath`: `ParseBody` on a bad body, `Respond` with an encoder that fails, and `Problem`, on a request with `RequestURI` `/invite/MARKER?q=1`: each line's `path` is `/invite/{code}` and its keys are exactly `path` and `err_type` (plus `request_id` for `Problem`). Without a logged path each line is today's, key for key, with `RequestURI`.
  - `TestW22ParseLinesTypeOnly`: the request an API route under a templated page's prefix gets (`/invite/a/b?n=MARKER-q`, logged path `/invite/…`), handed to `ParseParams` with a struct whose `n` is an `int`, so decoding fails on the marker; and the same path with body `{"n":"MARKER-b` handed to `ParseBody`. Each logs one line holding `path` `/invite/…` and `err_type` only: no `params`, `body` or `err` key, and neither marker nor `/invite/a/b` in any line. Control, a route outside every page prefix (`/orders?n=MARKER-q`, no logged path): the two lines are exactly main's, with `err`, `params` or `body`, and `path` `RequestURI`.
  - `TestW22ProblemTypeOnly`: `Problem(w, r, errors.New("boom MARKER"))` with a logged path: one `unhandled error` line whose `err_type` is `*errors.errorString`, no `err` key, `MARKER` nowhere; the body is the `500` problem with no `instance` key.
  - `TestW22WriteOmitsInstance` (package `apierror`): the decoded body has no `instance` key with a logged path, and `"instance":"/orders"` without one.
  - `TestW22RecoverLoggedPath`: `Recover(log)(TimeoutMW(time.Second)(h))`, `h` panics with `"boom MARKER"` on a logged-path request: `500` with no `instance`; one `panic recovered` line with a non-empty `stack`, no `panic` key, `MARKER` nowhere. `h` panicking with a nil-map write: the line has `panic` holding the `runtime.Error`. Without a logged path: today's line, with `panic` `"boom MARKER"`.
- [ ] Run `go test ./pkg/http/... -run TestW22 -count=1`: fail. Implement. Run `go test ./pkg/http/... -count=1 -race`: pass, every existing test included.
- [ ] `pkg/http/CLAUDE.md`: one bullet naming the seven sites, what each writes with and without a logged path (the five `Controller` lines keep only `path` and `err_type` with one), and that a route under a page's path loses its address and error text in logs.
- [ ] Commit `http: log sites and problems read the logged path`.

### Task 3: `NewPage` and `Controller.RenderPage` (W15)

Design: 154, 160-177, 250-252, 477-495, 880-885, 1361-1376, 1997-2002, 2044-2046.

**Files:** Create `pkg/http/page.go`, `pkg/http/page_test.go`, `pkg/http/testdata/pages/` (the templates the tests embed). Modify `pkg/http/CLAUDE.md`.

**Interfaces:**
- Consumes: `Controller.Problem`, `apierror.Internal`, `Controller.Logger`.
- Produces:
  - `type Page struct{ name string; tmpl *template.Template }` (`html/template`).
  - `func NewPage(fs embed.FS, name string) *Page`: `template.ParseFS(fs, name)`; a failure panics with a message holding `name`.
  - `func (this Controller) RenderPage(w ResponseWriter, r *Request, status int, page *Page, data any)`: a status outside 200-599, or 204 or 304, panics with a message holding the page's name before anything is written. Else it runs the template into a writer that fails any write past 1,048,576 bytes. On success: the five headers of Global Constraints, `status`, the body. On a template error or an over-size page: `this.Logger.Error("page render failed", "page", name, "request_id", …)`, with no error text, then `this.Problem(w, r, apierror.Internal("internal server error"))`, and no byte of the page.
- Test data method, not a template func: `NewPage` takes no func map, so W15's counting case uses a method on the data value (`{{range .Rounds}}{{$.Chunk}}{{end}}`, `Chunk` counting its calls).

- [ ] **Failing tests:**
  - `TestW15Headers`: statuses 200, 404, 410 and 599 each come back as sent, with the five headers exactly equal to Global Constraints' values.
  - `TestW15StatusPanics`: 0, 99, 199, 204, 304 and 600 each panic with a message holding the page's name; the recorder's body is empty and no header was written.
  - `TestW15Escapes`: data `<script>alert(1)</script>` renders as `&lt;script&gt;alert(1)&lt;/script&gt;`.
  - `TestW15Concurrent`: 200 pairs of goroutines on one package-level `*Page`, each with its own value: each body holds its own value and no other.
  - `TestW15ParsePanics`: a template that does not parse panics at `NewPage` with its name.
  - `TestW15FailureAndSize`: a data method that returns an error holding `MARKER`, and a page of 1,048,577 bytes: the `500` problem, one `page render failed` line holding the template's name, `MARKER` and the error text in no line, none of the page's text in the response. A page of exactly 1,048,576 bytes is sent whole with its status.
  - `TestW15StopsAtBound`: a template whose output would pass 10 MiB in 1 KiB chunks: the `500` problem, and `Chunk`'s call count is at most 1,026.
- [ ] Run `go test ./pkg/http -run TestW15 -count=1`: build failure, `undefined: NewPage`. Implement. Run the package with `-race`: pass.
- [ ] `pkg/http/CLAUDE.md`: "Handler flow" gains the page path: `NewPage` as a package-level variable beside `//go:embed`, `this.RenderPage` for every screen of a page, the headers it sets, the 1 MiB bound, and what a failure logs and answers.
- [ ] Commit `http: NewPage and RenderPage, bounded HTML pages`.

### Task 4: `pkg/auth` web sign-in config and the flow cookie (W10; W21's and W4's sealing cases)

Design: 150, 432-460, 920-950, 1153-1162, 1214-1218, 1440-1442, 1785-1787, 1796-1797.

**Files:** Modify `pkg/auth/config.go`, `pkg/auth/service.go`. Create `pkg/auth/webcookie.go`, `pkg/auth/webcookie_test.go`, `pkg/auth/webconfig_test.go`, `pkg/auth/web_helpers_test.go`.

**Interfaces:**
- Consumes: `readConfig`, `settings`, `service.now`, `authtest.Issuer.Config`, `recordingLogger`, `testClock` (pkg/auth/keyset_test.go:21).
- Produces:
  - `settings` gains `clientID, apiKey string`; `webKey []byte` (the 32-byte HKDF key; nil when web sign-in is off); `workosBaseURL, redirectURI string`. `readConfig` fills them after its existing checks and runs the four web panics of Global Constraints only when `auth_client_id` is non-empty.
  - `service` gains `rand io.Reader`, set to `crypto/rand.Reader` in `NewService`.
  - `const flowCookieName = "__Host-signin"`; `const flowCookieTTL = 10 * time.Minute`; `const maxFlowData = 1024`; `const maxFlowCookie = 4096`.
  - `type flow struct{ expiry time.Time; state, verifier [32]byte; data string }`.
  - `func (this *service) sealFlow(f flow) (string, error)`: the layout and sealing of Global Constraints; an error only when `rand` fails.
  - `func (this *service) openFlow(value string) (flow, string)`: the second result is `""` on success or the reason word: `too large` (over 4,096 bytes), `tampered` (not base64url, too short, GCM refuses, or a body shorter than its layout says), `old version` (opens, version byte not `1`), `expired` (`now` after the expiry; at the expiry exactly it still opens). `missing` is the callback's, when there is no cookie.
  - Test helper `func webConfig(iss *authtest.Issuer, base string) map[string]interface{}`: `iss.Config(testResource)` plus `auth_client_id` `client_TEST`, `auth_api_key` `MARKER-apikey`, a 32-byte `auth_web_secret`, `auth_workos_base_url` `base`. `func newWebService(t *testing.T, base string) (*service, *recordingLogger, *testClock)`.

- [ ] **Failing tests:**
  - `TestW10WebConfig`: by message, `auth_client_id` without `auth_api_key`; without `auth_web_secret`; a 31-byte secret panics and a 32-byte one starts; with `ENV=PRODUCTION` (and https issuer and resource) an `http://` base URL panics, and a declared-but-empty one gives `workosBaseURL == "https://api.workos.com"`. With no `auth_client_id`, a 5-byte `auth_web_secret` starts and `webKey` is nil.
  - `TestWebRedirectURI` (Review Focus 4): resource `https://a.example:8443/v1/mcp` gives `https://a.example:8443/auth/web/callback`; `https://a.example` gives `https://a.example/auth/web/callback`.
  - `TestW21SealNonce`: two seals of one `flow` differ; each decoded value starts with 12 bytes that differ between the two; each opens to the same `flow`. With `data` of 1,024 bytes the value is exactly 1,503 bytes.
  - `TestW4CookieOpen`: a value of 4,097 bytes is `too large`, and 4,096 bytes of `A` is `tampered`; one byte changed is `tampered`; sealed with associated data `__Host-other` is `tampered`; a layout sealed with version byte `2` is `old version`; 10 minutes on the test clock opens, and 10 minutes and 1 s is `expired`.
- [ ] Run `go test ./pkg/auth -run 'TestW10|TestW21|TestW4|TestWebRedirectURI' -count=1`: fail. Implement. Run the package with `-race`: pass, K tests and config tests included.
- [ ] Commit `auth: web sign-in config and the sealed flow cookie`.

### Task 5: `BeginWebSignIn` and `WebSignInOn` (W1, W9, W23, W21's concurrent case)

Design: 232-246, 314-339, 1129-1138, 1209-1213, 1541-1547, 1911-1915, 1926-1927.

**Files:** Create `pkg/auth/websignin.go`, `pkg/auth/websignin_test.go`. Modify `pkg/auth/service.go` (the `Service` interface).

**Interfaces:**
- Consumes: `settings.clientID/webKey/workosBaseURL/redirectURI`, `service.rand`, `sealFlow`, `openFlow`, `flow`, the constants, `webConfig`, `newWebService` (Task 4).
- Produces:
  - On `Service`: `BeginWebSignIn(w http.ResponseWriter, r *http.Request, data string) error` and `WebSignInOn() bool` (true exactly when `auth_client_id` is set). `WebCallback` joins the interface in Task 6.
  - `var ErrWebSignInOff = errors.New("auth: web sign-in is off")`; `ErrDataTooLarge = errors.New("auth: web sign-in data over 1 KiB")`; `ErrCrossSite = errors.New("auth: sign-in must start from a link on the app's own page")`.
  - `type FailReason string` and its three constants; `type WebSignInResult interface` (Global Constraints).
  - `BeginWebSignIn` checks in this order and writes nothing on an error: off → `ErrWebSignInOff`; `len(data) > 1024` → `ErrDataTooLarge`; unless `Sec-Fetch-Site` is `same-origin`, `Sec-Fetch-Mode` `navigate`, `Sec-Fetch-Dest` `document` and `Sec-Fetch-User` `?1` → `ErrCrossSite`. Then it reads 32 bytes of `state` and 32 of verifier from `this.rand`, sets the cookie, and answers `302` with `Referrer-Policy: no-referrer`.
  - The verifier on the wire is `base64.RawURLEncoding` of the 32 bytes, made here and not by `oauth2.GenerateVerifier`, which reads `crypto/rand` directly and cannot be seamed. The URL is `oauth2.Config{ClientID, RedirectURL, Endpoint.AuthURL}.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("provider", "GoogleOAuth"))`, `state` being `RawURLEncoding` of its 32 bytes.
  - Test helper `func clickHeaders(r *http.Request)` setting the four `Sec-Fetch-*` values.

- [ ] **Failing tests:**
  - `TestW1Begin`: with `rand` giving 32 bytes of state then RFC 7636 Appendix B's octets (`116, 24, 223, 180, 151, 153, 224, 37, 79, 250, 96, 125, 216, 173, 187, 186, 22, 212, 37, 77, 105, 214, 191, 240, 91, 88, 5, 88, 83, 132, 141, 121`): status `302`; `Location` starts `<base>/user_management/authorize?`; the query holds `response_type=code`, `client_id=client_TEST`, the redirect URI, a 43-character `state`, `code_challenge=E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM`, `code_challenge_method=S256`, `provider=GoogleOAuth`, and no other key; `Referrer-Policy: no-referrer`; one `Set-Cookie` named `__Host-signin` with `Path=/`, `HttpOnly`, `Secure`, `SameSite=Lax`, `Max-Age=600`; the cookie opens to the verifier `dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk` and the query's `state`.
  - `TestW9BeginData`: 1,024 bytes of `<`, and 1,024 bytes of invalid UTF-8, each open back byte for byte with a cookie value under 1,504 bytes; 1,025 bytes give `ErrDataTooLarge`, no `Set-Cookie`, no `Location`, status unwritten; a service with no `auth_client_id` gives `ErrWebSignInOff` and `WebSignInOn()` false.
  - `TestW23BeginOrigin`: `Sec-Fetch-Site` `cross-site`, `same-site`, `none` and absent each give `ErrCrossSite` with no cookie and no redirect. With `same-origin`: `no-cors` + `image`; `navigate` + `document` without `Sec-Fetch-User`; `Sec-Fetch-Dest: iframe`; and each of `Mode`, `Dest`, `User` missing in turn: `ErrCrossSite`. The four together start a flow.
  - `TestW21ConcurrentBegin`: 400 concurrent calls give 400 distinct nonces, and each cookie opens to the `state` in its own `Location`.
- [ ] Run `go test ./pkg/auth -run 'TestW1Begin|TestW9|TestW23|TestW21' -count=1`: fail. Implement. Run the package with `-race`: pass.
- [ ] Commit `auth: BeginWebSignIn starts a flow from a same-origin click`.

### Task 6: `WebCallback`: the return, the exchange and the answer (W2–W8, W14, W17, W18's deadline cases, W27, G1's `pkg/auth` runs)

Design: 234, 306-312, 342-426, 974-1019, 1087-1095, 1139-1208, 1359-1360, 1381-1407, 1568-1570, 1645-1660, 1798-1806, 1940-1942, 1990-1992.

**Files:** Create `pkg/auth/webcallback.go`, `pkg/auth/webcallback_test.go`, `pkg/auth/webmarkers_test.go`. Modify `pkg/auth/service.go` (`Service` gains `WebCallback`; `service` gains `deadlines`), `pkg/auth/web_helpers_test.go`.

**Interfaces:**
- Consumes: Tasks 4 and 5; `pkghttp.PostBytes(ctx, url, header, body, maxBytes) (status int, respHeader Header, respBody []byte, err error)`, `pkghttp.ErrNotSent`, `pkghttp.ErrTooLarge`, `pkghttp.TimeoutMW`.
- Produces:
  - `WebCallback(result WebSignInResult, budget time.Duration) http.Handler`: panics per Global Constraints, then builds the handler with `this.deadlines` when a test set it, else `webDeadlines(budget)`.
  - `type callbackDeadlines struct{ exchange, signedIn, failed time.Duration }`; `func webDeadlines(budget time.Duration) callbackDeadlines` → `{5 * time.Second, budget - 2*time.Second, budget - time.Second}`.
  - `func (this *service) exchange(ctx context.Context, code, verifier string) (subject string, reason FailReason)`: the one function that calls `PostBytes`, logs the status and class word, and maps the closed list at design 373-387; `reason` is `""` on success. Task 7 puts the limiter in front of and inside it.
  - `func safeReturnPath(p string) bool`: design 410-418, read on the whole returned string, query included: `url.Parse` gives an empty scheme and host; every raw byte is `0x21`-`0x7e`; `url.PathUnescape` succeeds and its result holds no byte below `0x20` and no `0x7f`; both forms start with exactly one `/` and hold no `\`.
  - The handler, in the design's order: (1) cookie → `Failed(expired, "")`, cookie cleared, the reason word logged; (2) exactly one `state`, 43 characters, `subtle.ConstantTimeCompare` → else `Failed(expired, "")`, no `Set-Cookie` at all; (3) an `error` key present, empty included → `Failed(denied, data)`; (4) exactly one `code` of 1-512 bytes → else `Failed(expired, data)`; (5) Task 7; (6) `exchange`; (7) `SignedIn`. Every outcome answers `303`, `Referrer-Policy: no-referrer`, `Location` the app's path or `/`; from (3) on every outcome clears the cookie.
  - Contexts: all three derive from `context.WithoutCancel(r.Context())` with a deadline measured from the callback's start, so the mark and the request's values stay and a browser that leaves cuts none of them. `SignedIn` counts as failed on an error, on a panic, or when its context has ended by the time it returns; each is logged by its fixed message (a panic value only when it is a `runtime.Error`) and handled as `Failed(unavailable, data)`. A panic in `Failed` is logged likewise and answers `/`.
  - Test helpers: `type fakeWorkOS` (an `httptest.Server`; records each exchange's header and decoded body; `single-use` mode answers `400` to a used code; settable status, body, delay, stall, hang-up; `requests() int`); `type resultRecorder` (a `WebSignInResult` recording calls, with settable path, error, panic and wait); `type browser` (the cookie holder of Global Constraints; `begin(t, svc, data) (state string)`, `back(h http.Handler, query string) *httptest.ResponseRecorder`).

- [ ] **Failing tests** (deadlines replaced with 200, 300 and 400 ms wherever a case waits):
  - `TestW2FullReturn`: the fake receives `client_id`, `client_secret` equal to the API key, `grant_type` `authorization_code`, the code, the verifier, with both headers; it checks `BASE64URL(SHA256(verifier))` against the authorize request's `code_challenge` and answers `400` on a mismatch; `SignedIn` gets `Identity{Subject: "user_01TEST"}` and the data; `303` to the returned path with `Referrer-Policy: no-referrer`; cookie cleared. A cookie sealed with another verifier: `Failed(expired, data)`.
  - `TestW14Subject`: `SignedIn`'s `Subject` is exactly `user_01TEST`.
  - `TestW3State`: {a different state, the cookie's state plus one character, its first 42 characters, no state, two states} × {the valid code, no code, a 513-byte code}: each `Failed(expired, "")`, no `Set-Cookie` in the response, zero WorkOS requests.
  - `TestW4Cookie`: no cookie (`missing`); 4,097 bytes (`too large`); 4,096 bytes (`tampered`); one byte changed, and another name as associated data (`tampered`); version 2 (`old version`); 10 min 1 s old (`expired`), 10 min exactly reaches WorkOS. Each failure: `Failed(expired, "")`, cookie cleared, zero requests, the reason word in a log line.
  - `TestW5ErrorParam`: `error=access_denied` → `Failed(denied, data)`, cookie cleared, log holds `access_denied`; 64 bytes of `[a-z_]` logged as sent; `MARKER<>` and 65 bytes logged as `other`; `error=` → `denied`, `other`; `error=access_denied` and `error=` each beside a 1-byte `code` → `denied`; with a wrong state → `Failed(expired, "")`, cookie kept; `error_description=MARKER` in no line. Zero requests throughout.
  - `TestW6Exchange`: each `Failed(unavailable, data)` with the cookie cleared: `500` (log holds `500`); no answer (ends within the exchange deadline plus 100 ms, `ended`); `200` with `not json`, with no `user`, with `"id": ""`; 65,537 bytes (`200` and `too large`) while exactly 65,536 bytes decodes and signs in; `200` headers then a stalled body (`200` and `ended`); the server closed before the return (`not sent`, `SignedIn` not called, no error text in the line); reads the body and hangs up (`failed`); `302` with a `Location` (unfollowed, the second server gets nothing).
  - `TestW6StatusFirst`: `400` with 65,537 bytes → `Failed(expired, data)`, log `400` and `too large`; `400` headers then a stalled body → `Failed(expired, data)`, `400` and `ended`.
  - `TestW6Codes`: 1 byte and 512 bytes each reach WorkOS; missing, empty, 513 bytes and repeated each give `Failed(expired, data)` with zero requests.
  - `TestW7Replay`: through the `browser`, the second return finds no cookie → `Failed(expired, "")`, one request in all; with the original cookie re-sent, the single-use fake answers `400` → `Failed(expired, data)`, two requests in all.
  - `TestW8ReturnPath`: replaced by `/` with the unsafe-path line: `https://evil.example/`, `//evil.example`, `\\evil`, `x`, `/\t/evil.example`, `/\r\n/evil`, `/%09/evil.example`, `/%2F/evil.example`, `/%5Cevil`, `/%zz`, `/%7F`, `/a b`. Kept as `Location`: `/trips/abc?x=1`, `/invite/a%20b`, `/~`. Run for a `SignedIn` path and for a `Failed` path.
  - `TestW8EmptyPath` (Review Focus 5): `SignedIn` returning `""`, and `Failed` returning `""`: `303` to `/` with the unsafe-path line.
  - `TestW17NewestBeginWins`: two `begin`s in one `browser`; the first flow's return gives `Failed(expired, "")`, cookie kept, zero requests; the second's then signs in.
  - `TestW18Deadlines`: `webDeadlines(10s)` is 5 s, 8 s, 9 s; `webDeadlines(8s)` is 5 s, 6 s, 7 s and `WebCallback(result, 8s)` builds; `WebCallback(result, 7s)` panics with its message.
  - `TestW18SignedInFailures`: a `SignedIn` that waits on its context → `303` via `Failed(unavailable, data)` within its deadline plus 100 ms; one that panics with `MARKER` → the same, cookie cleared, `auth: web sign-in SignedIn panicked` logged without `MARKER`; one that returns an error holding `MARKER` → `Failed(unavailable, data)`, `SignedIn` called once, one request, `MARKER` in no line.
  - `TestW18FailedFailures`: a `Failed` that panics with `MARKER` → `303` to `/`, cookie cleared, `auth: web sign-in Failed panicked` without `MARKER`; a `Failed` that waits on its context → `303` to its path within its deadline plus 100 ms.
  - `TestW18Timeout504`: `WebCallback(result, 10s)` with the override, wrapped in `pkghttp.TimeoutMW(500ms)`: a `SignedIn` that ignores its context → `504`, no `Set-Cookie`, `SignedIn` called once; a `Failed` that ignores its context (after a `500` from the fake) → `504`, no `Set-Cookie`, `Failed` called once.
  - `TestW27ConcurrentReturns`: two concurrent returns with one cookie and code against the single-use fake: `SignedIn` runs once, the other gives `Failed(expired, data)`, both clear the cookie.
  - `TestG1AuthMarkers`: markers in the API key, the cookie value, the code, `error_description`, `data`, the fake's `access_token`, `refresh_token` and `user.email`, a `SignedIn` error, a `SignedIn` panic value and a `Failed` panic value. Runs: a successful sign-in; a WorkOS `400`; each row of design 1087-1095 the fake can produce. No marker is in any log line, response header, response body or returned error. `data` reaches `SignedIn` and `Failed` and nowhere else.
- [ ] Run `go test ./pkg/auth -run 'TestW(2|3|4Cookie|5|6|7|8|14|17|18|27)|TestG1' -count=1`: fail (`undefined: WebCallback`). Implement. Run the package with `-race`, then `-count=10` on `TestW6|TestW18|TestW27`: pass.
- [ ] Commit `auth: WebCallback tells the app once who signed in`.

### Task 7: The exchange limit (W19, W18's slot cases) and `pkg/auth/CLAUDE.md`

Design: 357-359, 462-470, 825-827, 888-891, 993-999, 1408-1424, 1936-1937, 1993-1996.

**Files:** Create `pkg/auth/weblimit.go`, `pkg/auth/weblimit_test.go`. Modify `pkg/auth/webcallback.go`, `pkg/auth/service.go`, `pkg/auth/CLAUDE.md`.

**Interfaces:**
- Consumes: `exchange`, `fakeWorkOS`, `resultRecorder`, `browser`, `newWebService`, `testClock` (Tasks 4-6).
- Produces: `type exchangeLimit struct` (one `sync.Mutex`, an in-flight count, the start times of the last 60 exchanges); `func (this *exchangeLimit) start(now time.Time) (release func(), ok bool)`: `ok` only when fewer than 4 are in flight and fewer than 60 started in the past 60 s (a start exactly 60 s old no longer counts); a refusal records nothing. `service.exchanges *exchangeLimit`, made in `NewService`. Step 5 of the handler calls `start(this.now())`; a refusal logs `auth: web sign-in exchange limit reached` at Warn and gives `Failed(unavailable, data)` with no request. `release` is deferred in `exchange`, so it runs on every path when `PostBytes` returns and before `SignedIn` or `Failed`.

- [ ] **Failing tests:**
  - `TestW19ExchangeLimit` (the fake hangs; deadlines 200/300/400 ms): 4 concurrent returns make 4 requests and a fifth gets `Failed(unavailable, data)` at once with no fifth request; after the four end, a sixth makes a request. On the test clock, 60 returns in one minute make 60 requests and the 61st none; with the clock 60 s past the first start, the 61st makes one. With 4 hung, a return with a 513-byte `code` gives `Failed(expired, data)`. 60 returns with a 513-byte `code` in one clock minute each give `Failed(expired, data)` with zero requests, and a valid return then reaches the fake.
  - `TestW18SlotsFreed`: four returns whose `SignedIn` ignores its context, each past its exchange, then a fifth: the fifth reaches the fake. Four returns whose fake answers `500` and whose `Failed` ignores its context, then a fifth: it reaches the fake.
  - `TestExchangeLimitUnit`: `start` at 59, 60 and 61 starts; a refused `start` leaves the count unchanged; `release` twice is harmless.
- [ ] Run: fail. Implement. Run `go test ./pkg/auth -count=1 -race`: pass.
- [ ] `pkg/auth/CLAUDE.md`, a "Web sign-in" section: the four config keys with a config-struct example (`auth_api_key` and `auth_web_secret` under `env:` tags), the construction panics and their order, the secrets table's rotation lines (design 946-950), the flow in the callback's order, the cookie, the exchange limit and what holds a slot, the deadlines and the `deadlines` seam, `rand` and `now`, the redirect URI and the WorkOS Redirects setting, local development (Chrome or Firefox on `http://localhost`; Safari needs https; the log names why a cookie failed), what is never logged, and how to switch off (design 952-958).
- [ ] Commit `auth: the exchange limit, 4 in flight and 60 a minute`.

### Task 8: `router.go`'s path rules: `splitTemplate`, `unclean`, `cleanPath`, `logPath`, the field matcher

Design: 559-633 ("The logged path"), 635-676, 812-819, 1283-1290, 1538-1540, 1848-1863.

**Files:** Create `app/pagepath.go`, `app/pagepath_test.go`. Modify `app/router.go` (`cleanPath` only).

**Interfaces:**
- Consumes: `cleanPath` (app/router.go:290-296).
- Produces, all unexported in package `app`:
  - `func cleanPath(p string) string`, extended to `mux`'s three steps (mux v1.8.1 mux.go:464-479): `""` → `/`; a path with no leading `/` gets one; then `path.Clean`, keeping a trailing slash. `mountConnector`'s use is unchanged, since it checks the leading `/` first.
  - `func unclean(p string) bool`: true when `p` is empty, does not start with `/`, holds `//`, `/./` or `/../`, or ends in `/.` or `/..`. No allocation.
  - `func splitTemplate(t string) (sample, prefix string, err error)`: one brace-depth pass (`{` raises, `}` lowers, a variable runs from depth 1 back to 0); `sample` is `t` with each variable replaced by one `x`; `prefix` is `t` up to and including the last `/` before its first variable, `""` with no variable; an unbalanced brace is `errors.New("unbalanced braces")`.
  - `func pagePathChar(c byte) bool`: true for `A-Z a-z 0-9 - . _ ~ /` and `! $ & ' ( ) * + , ; = : @ [ ]`; false for `%` and everything else.
  - `func probeRaw(t string) string`: `t` with each byte for which `pagePathChar` is false percent-encoded upper-case (`{` → `%7B`).
  - `type loggedRoute struct{ template string; re *regexp.Regexp; prefix, masked string }`, `masked` being `prefix + "…"` built once, `""` when `prefix` is `""`.
  - `func logPath(routes []loggedRoute, path string) string`: on `path` as sent, the first route in order whose `re` matches gives its `template`; else the first route with a non-empty `prefix` that `path` starts with gives its `masked`. When that gets nothing and `unclean(path)`, the same two passes on `cleanPath(path)`, and when those get nothing, `cleanPath(path)` itself. A clean miss is `""`.
  - `func refusedField(pkgPath, typeName string) bool`: true for (`github.com/aghchan/simplegoapp/pkg/llm`, `Service`), (the same path, `ChatService`) and (`github.com/aghchan/simplegoapp/pkg/decide`, `Service`), compared as text.

- [ ] **Failing tests:**
  - `TestW13TemplateRules`: `splitTemplate` on `/invite/{code}` → `/invite/x`, `/invite/`; `/invite/x{code}` → `/invite/xx`, `/invite/`; `/n/{x:[0-9]{3}}/b` → `/n/x/b`, `/n/`; `/about` → `/about`, `""`; `/` → `/`, `""`; `/{slug}` and `/invite-{code}` → prefix `/`; `/a/{x}/.` → sample `/a/x/.`; `/a/{x` and `/a/x}` → an error. `pagePathChar` true for each of `A_b~c-.!$&'()*+,;=:@[]/` and false for `%`, space, `"`, `#`, `<`, `>`, `?`, `\`, `^`, `|`, a backtick, tab, `0x7f` and each byte of `é`. `probeRaw("/q/{x:[^?]+}")` is `/q/%7Bx:[%5E%3F]+%7D`.
  - `TestW22Unclean`: true on `""`, `*`, `//invite/x`, `/a/./b`, `/a/../b`, `/invite/..`, `/invite/.`, `/fetch/http://x/`; false on `/`, `/invite/abc/`, `/a..b/x`, `/.well-known/x`, `/a/.b`.
  - `TestUncleanAgreesWithCleanPath` (Review Focus 1) with `FuzzUnclean` seeded from the table: `unclean(p) == (cleanPath(p) != p)`.
  - `TestW22LogPath`, routes built by hand in mount order (`^/invite/(?P<v0>[^/]+)$` for `/invite/{code}`, then `^/auth/web/callback$`): `/invite/M` → `/invite/{code}`; `/invite/M/`, `/invite/M/x`, `/invite/M/..`, `/invite/M/../x`, `/invite/M/../../orders` → `/invite/…`; `//invite/M`, `/x/../invite/M`, `/./invite/M` → `/invite/{code}`; `//invite/M/..` → `/invite`; `//invite/M/../../orders` → `/orders`; `/nope/M`, `/INVITE/M`, `/invited/M` → `""`; `/auth/web/callback` → itself; `/auth/web/callback/` → `""`; `//auth/web/callback` → `/auth/web/callback`; `""` → `/`; `*` → `/*`; `/fetch/http://x/` → `/fetch/http:/x/`. With `/invite/new` before `/invite/{code}`: `/invite/new` → `/invite/new`. With `/a/{x}` then `/a/b/{y}`: `/a/b/c/d` → `/a/…`. With `/invite/x{code}`: `/invite/M` → `/invite/…`. With only a page at `/`: `/nope` → `""`.
  - `TestW22LogPathAllocs`: `testing.AllocsPerRun` is 0 for `logPath` on `/invite/M`, `/invite/M/` and `/nope/x`, and for `unclean` on those and on `//invite/M/..`.
  - `TestW13FieldMatcher`: the three pairs are refused; (`example.com/other`, `Service`), (`…/pkg/llm`, `Request`) and (`…/pkg/decide`, `ChatService`) are not.
  - `TestW13AppImports`: `go list -deps github.com/aghchan/simplegoapp/app` (run with `os/exec`, the `go` from `runtime.GOROOT()`'s `bin` or `PATH`) lists neither `…/pkg/llm` nor `…/pkg/decide`.
- [ ] Run `go test ./app -run 'TestW13(TemplateRules|FieldMatcher|AppImports)|TestW22(Unclean|LogPath)|TestUnclean' -count=1`: fail. Implement. Run `go test ./app -count=1 -race` and `go test ./app -run '^$' -fuzz FuzzUnclean -fuzztime 20s`: pass, nothing found.
- [ ] Commit `app: page path rules and the logged path`.

### Task 9: `app.Page`, `app.WebSignIn` and `takePages` (W13's slice-only mistakes)

Design: 152 (the `router.go` row), 226-227, 635-647, 718-731, 812-822, 1279-1307, 1319, 1872-1876.

**Files:** Modify `app/router.go`. Test: create `app/pages_take_test.go`.

**Interfaces:**
- Consumes: `splitTemplate`, `unclean`, `pagePathChar`, `refusedField` (Task 8); `auth.WebSignInResult` (Task 5); `takeMCP`'s shape (app/router.go:57-74).
- Produces:
  - `type pageRoute struct{ path string; controller interface{}; prefix string; methods []string }` (`methods` holds `GET` and `POST` as present, in that order); `type webSignInRoute struct{ result interface{} }`.
  - `func Page(path string, controller interface{}) interface{}` and `func WebSignIn(result interface{}) interface{}`: each returns its entry and checks nothing; `NewApp` does.
  - `func takePages(routes []interface{}) ([]*pageRoute, *webSignInRoute, []interface{})`: the pages in order, the `app.WebSignIn` entry or nil, and the other routes in order in a new slice; raises the `takePages` panics of Global Constraints, in that order.
  - Methods are read on the struct value (`reflect.ValueOf(controller).Elem()`), as path pairs' are, so a page's verb methods have value receivers.
  - Duplicates: `mux.NewRouter().NewRoute().Path(t).GetPathRegexp()` per page, compared as strings with each earlier page's; an error from that call is message 3.
- `takePages` is not wired into `NewApp` in this task.

- [ ] **Failing tests:**
  - `TestTakePages`: for `["/a", &c, Page("/invite/{code}", &p), Spec(…), WebSignIn(&r), Page("/about", &q)]` the pages come back in order with prefixes `/invite/` and `""`, the entry holds `&r`, and the rest is the pair then the spec, in a new slice; a slice with neither kind gives `nil, nil` and an equal rest.
  - `TestW13TakePagesPanics`, by exact message: controllers with `PUT`, with `DELETE`, with `SOCKET`, and with no verb; a page controller with an `llm.Service` field; an `app.WebSignIn` value with an `llm.Service` field; an `app.WebSignIn` value that does not implement the interface, and a non-pointer one; two `app.WebSignIn` entries; `/invite/{code}` with `/invite/{id}`, and `/a/{x:[0-9]+}` with `/a/{y:[0-9]+}`; `/{slug}`, `/{kind:[a-z]+}/x`, `/invite-{code}`; `/my%20invites/{code}`, `/my invites/{code}`, `/café/{code}`, `/a|b/{x}`, `/a^b`, `/a"b/{x}`, `/a?b/{x}`, `/a#b/{x}`, `/a<b>/{x}`, `/a\b/{x}`, fixed text with a backtick, a tab and `0x7f`; `/a/{x` and `/a/{x:[}` (message 3); `invite/{code}` (message 2); `//invite/{code}`, `/a/./b`, `/a/../b/{x}`, `/a/{x}/.` (message 5); a nil controller and a non-pointer one (message 1).
  - `TestW13TakePagesAccepts`: none panics: `/invite/{code}` with `/invite/new`, `/invite` and `/invite/{code}/done`; `/n/{x:[0-9]{3}}/b`; `/A_b~c/{x}`; `/a-b/{x}`, `/a@b/{x}`, `/a+b/{x}`, `/$&,:;=/{x}`, `/a!b`, `/'()*[]/{x}`; `/a/{x}/b`; `/a..b/{x}`; `/a/{x:[0-9]+}` with `/a/{y:[a-z]+}`, and with `/a/{y:[0-9a-z]+}` in either order; `/p/{x:[0-9%]+}`; `/s/{x:[a-z ]+}`; `/q/{x:[^?]+}`; `/v1/{id}`; `/.well-known/{x}`; `/auth/{x}`; `/`; a field of a type named `Service` from another package.
  - `TestTakePagesPointerReceiver` (Review Focus 2): a controller whose only verb method is `func (this *T) GET(…)` panics with message 7.
- [ ] Run `go test ./app -run 'TestTakePages|TestW13TakePages' -count=1`: fail. Implement. Run `go test ./app -count=1 -race`: pass.
- [ ] Commit `app: the Page and WebSignIn entry kinds and takePages`.

### Task 10: `mountPages`, the `NewApp` wiring, page requests and `App.budget` (W13's router mistakes, W20, W25, W18's `app` case)

Design: 151 (`timeoutBudget`, `App.budget`), 152, 306-312, 497-520, 555-558, 677-811, 820-823, 1295-1358, 1389-1392, 1425-1439, 1563-1564, 1877-1899, 1920-1925, 2014-2032.

**Files:** Modify `app/router.go`, `app/app.go`. Create `app/pages_mount_test.go`, `app/pages_helpers_test.go`, `app/testdata/pages/` (templates the test pages embed).

**Interfaces:**
- Consumes:
  - Task 8: `loggedRoute`, `unclean`, `probeRaw`. Task 9: `pageRoute`, `webSignInRoute`, `takePages`.
  - `auth.Service`'s `WebSignInOn() bool`, `WebCallback(result auth.WebSignInResult, budget time.Duration) http.Handler`, `PublicPaths() []string` (Tasks 5, 6).
  - `pagectx.Mark`; `apierror.TooLarge`, `apierror.UnsupportedMedia`, `apierror.Invalid`, `apierror.Write`; `pkghttp.NewPage`, `RenderPage` (Task 3).
  - On main: `injectFields(log, singletons, controller reflect.Value)`, `mcpRoute.path`, `takeMCP`, `mountConnector`, `newLogger`, and the test helpers `kvLogger`, `specMount`, `do`, `bearer`, `validToken`, `expectStatus`, `problemCode`, `panicOf`, `fakePostgres`, `reportDeadline`, `a16Resource`.
- Produces:
  - `const webCallbackPath = "/auth/web/callback"`; `const maxPageBody = 64 << 10`.
  - `func notFound(w nethttp.ResponseWriter, r *nethttp.Request)`: writes `apierror.NotFound("no such route")`; `newRouter`'s `NotFoundHandler` becomes `nethttp.HandlerFunc(notFound)`, the same answer as today.
  - `func mountPages(router *mux.Router, pages []*pageRoute, entry *webSignInRoute, connector *mcpRoute, signIn auth.Service, budget time.Duration, log logger.Logger, singletons map[reflect.Type]reflect.Value) ([]loggedRoute, func(*nethttp.Request) bool)`. Its checks and their order are Global Constraints'. With no page and no entry it runs checks 1-3 only, returns `nil, nil` and touches no route.
    - The walk: `router.Walk` over every route, subrouters included; a route whose `GetPathRegexp` errors is skipped; the first whose regexp ends in `[/]?$` is the one named.
    - The page probe, per method of the page: `router.Match(&nethttp.Request{Method: m, URL: &url.URL{Path: page.path, RawPath: probeRaw(page.path)}}, &match)`; a true result with `match.MatchErr == nil` is the clash. A method mismatch is no clash.
    - The connector rule: the page's own regexp (compiled from `mux.NewRouter().NewRoute().Path(page.path).GetPathRegexp()` before the page is mounted, and kept for its `loggedRoute`) matches `connector.path`.
    - The callback probe: `GET /auth/web/callback` with `Path` alone; a match with `MatchErr == nil`, or `MatchErr == mux.ErrMethodMismatch`, is the clash.
    - Each page route is `router.Handle(page.path, pageHandler(…)).Methods(m)`, one route per method, with `log.Info("route: ", "path", path, "method", m)`. The callback is `router.Handle(webCallbackPath, marked(signIn.WebCallback(result, budget))).Methods("GET")`.
    - Each mounted route gives one `loggedRoute` (a page with both methods gives one, from its first route) and one map entry per `*mux.Route` in a `map[*mux.Route]*regexp.Regexp`. A regexp that fails to compile is a startup panic.
    - `isPublic(r)`: `!unclean(r.URL.Path)`, `router.Match(r, &m)` true with `m.MatchErr == nil`, `m.Route` in the map, and that route's regexp matching `r.URL.Path`.
  - `func pageHandler(method string, h func(pkghttp.ResponseWriter, *pkghttp.Request)) nethttp.Handler`: wraps the body in `nethttp.MaxBytesReader` at `maxPageBody` and marks the context with `pagectx.Mark`, for `GET` and `POST` alike. For `POST`, before the controller, in this order: a `Content-Length` over 65,536 → `413` with nothing read; read the whole body, a `*nethttp.MaxBytesError` → `413`, any other read error → `400`; an empty body → the controller, with `r.PostForm` an empty non-nil `url.Values`; `mime.ParseMediaType` of `Content-Type` failing or not `application/x-www-form-urlencoded` → `415`; `url.ParseQuery` failing → `400`; else `r.PostForm` holds the values. Details are Global Constraints', written with `apierror.Write`.
  - `var timeoutBudget = 10 * time.Second` in `app/app.go`; `App` gains `logged []loggedRoute`, `isPublic func(*nethttp.Request) bool`, `budget time.Duration`. `NewApp`: `takePages` right after `takeMCP`; `budget := timeoutBudget` read once; `mountPages(router, pages, entry, mcpEntry, signIn, budget, log, singletons)` right after `mountConnector`; the three fields stored. `Handler()` gives `pkghttp.TimeoutMW(this.budget)`. The three wrappers are Task 11's; until then a page behind sign-in needs a token.
  - Test helpers in `app/pages_helpers_test.go`:
    - `type webSettings struct{ base string }`.
    - `func buildPagesApp(t *testing.T, iss *authtest.Issuer, web *webSettings, routes []interface{}, services ...interface{}) (nethttp.Handler, *kvLogger)`: as `buildConnectorApp`, with a config struct that also declares `auth_client_id`, `auth_api_key`, `auth_web_secret`, `auth_workos_base_url`; a nil `web` leaves them empty; otherwise `client_TEST`, `MARKER-apikey`, a 32-byte secret and `web.base`.
    - `func startPanic(t *testing.T, iss *authtest.Issuer, web *webSettings, routes []interface{}, services ...interface{}) any`: `panicOf` around `buildPagesApp`.
    - `func encodedMount(add func(r *Router)) interface{}`: a `specMount` that calls `r.UseEncodedPath()` then `add`.
    - `type invitePage struct{ pkghttp.Controller }` with value-receiver `GET` and `POST` that render `invite.html` with `mux.Vars(r)["code"]` and record the last `r.PostForm` in a package-level `atomic.Pointer`; `type aboutPage struct{ pkghttp.Controller }` with `GET`; `var pageHits atomic.Int32`.
    - `type fakeWorkOS` and `type browser`, shaped as `pkg/auth`'s (a fake `httptest` WorkOS with `requests() int` and settable answers; a cookie holder with `begin` through a page `GET` and `back`, plus a `token string` field it sends as a bearer token when set).

- [ ] **Failing tests** (apps built with no `auth.Service` unless a case needs sign-in, so pages are reachable without Task 11):
  - `TestW13MountPanics`, by exact message:
    - a `GET` page at `/orders` beside `specMount` `GET /orders`; a `GET` and `POST` page at `/about` beside `POST /about`, found for `POST`; a `GET /about` page beside `GET /{slug}` on `PathPrefix("/").Subrouter()`; `/invite/new` listed after `/invite/{code}`; a page at `/invite/{code}` beside `GET /invite/{id}`;
    - on the default router and under `encodedMount`: `/q/{x:.+}` beside `GET /q/{x:.+}`, and `/invite/{code}` beside `GET /invite/{id:[^/]+}`;
    - under `encodedMount` only: `/a!b/{x}` beside `GET /a!b/{id}`, `/x[1]/{x}` beside `GET /x[1]/{id}`, `/q/{x:[^?]+}` beside `GET /q/{x:[^?]+}`;
    - a page at `/health`; with sign-in, a page at `/.well-known/oauth-protected-resource`; a `GET` page at the connector path `/mcp`; a page at `/api/{x}` beside a connector at `/api/mcp`;
    - with web sign-in on: `specMount` `GET /auth/web/callback`, a path pair with `POST` at `/auth/web/callback`, pages at `/auth/web/{x}` and `/auth/{a}/{b}`;
    - an `app.WebSignIn` entry with no `auth.Service`; one with `WebSignInOn` false; `auth_client_id` set with no entry;
    - a page controller with an unexported field (`injectFields`' message);
    - `StrictSlash(true)` mounts beside a page at `/invite/{code}`, each message naming the regexp: `GET /invite/{id}/` (`^/invite/(?P<v0>[^/]+)[/]?$`), `GET /invite/{id}/status`, `POST /invite/{id}/`, `GET /orders/`, `GET /x/` on a `PathPrefix("/s").Subrouter()` whose own flag is set; a mount that sets the flag and adds no route (`^/health[/]?$`), with and without a connector entry; the `GET /orders/` mount in an app with an `app.WebSignIn` entry and no page.
  - `TestW13NoPanic`: each starts: `/invite/{code}` beside `DELETE /invite/{code}`, `DELETE /{kind}/{id}`, `GET /invites/{id}` and `/v1/orders` routes; with web sign-in on, a page at `/auth/{x}`; with sign-in, a page at `/.well-known/{x}`; `/invite/{code}` beside `GET /invite/{id:[0-9a-f]{32}}`, on both mounts; `/v1/{id}` beside the `/v1/orders` routes; `/a/{x:[0-9]+}` with `/a/{y:[0-9a-z]+}` in either order, on both mounts; `/files/{n:[0-9]+}` beside `GET /files/{id:[0-9]+}` and beside `GET /files/{id:[0-9a-z]+}`, on both mounts; `/p/{x:[0-9%]+}` and `/s/{x:[a-z ]+}`; `/q/{x:[^?]+}` beside `GET /q/{x:[^?]+}` on the default router; with no page and no callback, a `StrictSlash(true)` mount adding `GET /orders/`, whose `GET /orders` still answers `301`.
  - `TestW20PageForms`: a 65,536-byte form reaches the controller in `r.PostForm`; 65,537 bytes → `413` `request body too large`; `application/x-www-form-urlencoded; charset=UTF-8` accepted; a JSON body and a multipart body → `415` with the fixed detail; `a=%zz` → `400` `malformed form body`; a non-empty body with no `Content-Type`, and with `Content-Type: ;;` → `415`; an empty body with `Content-Type: application/json` reaches the controller; `Content-Length: 65537` with a body reader that fails the test if read → `413`; a page `GET` whose handler calls `r.FormValue`, sent a 1 MiB multipart body through a counting reader, reads at most 65,537 bytes; a form value `MARKER` is in no log line and no problem detail.
  - `TestW20ChunkedForm` (Review Focus 3): `ContentLength` −1 with 65,537 bytes → `413`; `ContentLength` −1 with an empty body → the controller, `r.PostForm` non-nil and empty.
  - `TestW25WebSignInInjected`: an `app.WebSignIn` value with an exported field of a registered service type; after a full return through `browser` and `fakeWorkOS` (requests carry a token until Task 11), `SignedIn` called that service.
  - `TestW18Budget`: with `timeoutBudget` set to 9 s before `NewApp` and restored in `t.Cleanup`: a route using `reportDeadline` sees a deadline about 9 s ahead; a `SignedIn` that records its context's deadline sees about 7 s from the callback's start and a `Failed` about 8 s; setting `timeoutBudget` to 20 s after `NewApp` changes none of the three. With `timeoutBudget` 7 s and an `app.WebSignIn` entry, `NewApp` panics with `auth: WebCallback budget must be at least 8s`.
  - `TestPageContextMarked`: a page `GET`, a page `POST` and the callback's `SignedIn` each see `pagectx.Guard(ctx) == pagectx.ErrFromPage`; an `app.Spec` route sees nil.
- [ ] Run `go test ./app -run 'TestW13(MountPanics|NoPanic)|TestW20|TestW25|TestW18Budget|TestPageContextMarked' -count=1`: fail. Implement. Run `go test ./app -count=1 -race`: pass, every test on main included.
- [ ] Commit `app: mountPages mounts pages and the callback last`.

### Task 11: `Handler()`'s `logPathMW`, `publicSkip` and `uncleanNotFound` (W11, W12, W22, C1)

Design: 151 (the `Handler()` row), 522-633, 848-867, 1021-1057, 1219-1278, 1443-1540, 1810-1847, 1916-1917.

**Files:** Modify `app/app.go`, `app/CLAUDE.md`. Test: create `app/pages_routing_test.go`, `app/pages_logpath_test.go`.

**Interfaces:**
- Consumes: `App.logged`, `App.isPublic`, `App.budget`, `App.inner`, `notFound`, `logPath`, `unclean`, `loggedRoute` (Tasks 8, 10); `pagectx.WithLogPath` (Task 1); Task 2's readers; `skipConnector`'s shape (app/app.go:128-139); the helpers of Task 10 (`buildPagesApp`, `webSettings`, `encodedMount`, `invitePage`, `aboutPage`, `pageHits`, `fakeWorkOS`, `browser`).
- Produces, unexported in `app/app.go`, each built only when `this.isPublic != nil`:
  - `func logPathMW(routes []loggedRoute) pkghttp.Middleware`: computes `logPath(routes, r.URL.Path)` once from the unmodified request and passes on `r.WithContext(pagectx.WithLogPath(r.Context(), p))`. It wraps the whole `Chain` result, outside `RequestID`.
  - `func publicSkip(isPublic func(*http.Request) bool, auth pkghttp.Middleware) pkghttp.Middleware`: a public request goes straight to `next`; any other through `auth(next)`. It fills the auth slot around whichever layer the slot holds, `this.signIn.Middleware()` or `pkghttp.Auth()`.
  - `func uncleanNotFound(next http.Handler) http.Handler`: `unclean(r.URL.Path)` → `notFound(w, r)`; else `next`. It wraps `this.inner`.
- With `this.isPublic == nil`, `Handler()` builds exactly today's chain.

- [ ] **Failing tests** (sign-in registered unless stated; "logged X" means the `request` line's `path`; "no marker" means the marker is in no log line, response header or body):
  - `TestW11PublicRouting`:
    - without a token: a page's `GET`, an empty `POST` and a form `POST` answer `200`; `/auth/web/callback` is reached (`303`);
    - without a token, `401`: an `app.Spec` route; `PUT` and `HEAD` on the page path; `POST` and `HEAD` on `/auth/web/callback` (zero WorkOS requests); `/invite/a%2Fb`, `/invite/../x`, `/invite/abc/`, `/invite/..`, `/invite/.`, `/invite/%2E%2E`. With a token the last three get the `404` with no `Location` and no `instance`, logged `/invite/{code}`, and `/invite/abc/` gets it logged `/invite/…`;
    - under `encodedMount`: `/invite/a%2Fb` `401`; `/invite/abc` the page; a page at `/a!b/{x}` answers `/a!b/x`;
    - `GET /invite%2Fabc` reaches the page and `GET /auth/web%2Fcallback?code=M&state=M` the callback on the default router; under `encodedMount` each is `401`, and the `404` with a token, no marker;
    - `GET /auth/web/callback/?code=M&state=M`: `401`, and with a token the `404`, no `Location`, no marker, in an app with a page and in one with only an `app.WebSignIn` entry;
    - web sign-in off and no entry: `/auth/web/callback` `401`;
    - no `auth.Service` and a `SetAuthMiddleware` hook that refuses everything (cleared in `t.Cleanup`): the page's `GET` `200`, an `app.Spec` route the hook's refusal.
  - `TestW12PagePaths`: every bullet of design 1246-1278 with its statuses: `/invite/abc` public, `/invite/abc/x` and `/invite/` `401`; a `GET /about` page with `POST /about` listed after it; the connector at `/mcp` beside the page; the `MatcherFunc` route requiring `X-Test: 1` (`401` with the header and no token, the spec handler with a token, the page without the header); `GET /invite/{id:[0-9a-f]{32}}` beside the page (32 hex `401`, `/invite/abc` the page, both logged `/invite/{code}`); `/a/{x:[0-9]+}` then `/a/{y:[0-9a-z]+}` and the other order, by which page's body answers `/a/12` and `/a/ab`; `/files/{n:[0-9]+}` beside `GET /files/{id:[0-9]+}` (`401`, the spec handler with a token, `pageHits` 0); `GET /{kind:[a-z]+}/{id:[0-9]+}` beside the page (`/invite/123` `401`, `/invite/abc` the page, both logged `/invite/{code}`).
  - `TestW22LoggedPath`, one subtest per bullet of design 1443-1537 except the raw-line and allocation bullets, with a page at `/invite/{code}`, `M` as the code and in a query value, and for each request: the logged path, `instance` present or absent, `Location` absent, and no marker except in the four raw-path cases (`/nope/M`, `/INVITE/M`, `/invited/M`, `/invites/M`). The bullets, in order: a matching `GET`, `HEAD`, `PUT`; a template failure, a plain error with `M` to `this.Problem` (`err_type` only), a panic with `M` (`500`, no `instance`, the `panic recovered` line without `M`); a `POST` of 65,537 bytes; `/invite/M/`; `/nope/M` and a page at `/`; the callback's line reads `/auth/web/callback` and its `504` has no `instance`; a non-page route with a query keeps `RequestURI` and `r.URL.Path`; API routes on `PathPrefix("/").Subrouter()` beside the page; metadata paths with sign-in; `/%69nvite/M`, `/invite%2FM`, `PUT /invite%2FM`, `/invite/M%2Fx`; `//invite/M`, `/x/../invite/M`, `/./invite/M`; `/invite/M/..`, `/invite/M/../../orders`, `/invite/M%2F..`, `/invite/M/../x`; `//invite/M/..`, `//invite/M%2F..`, `//invite/M/../../orders`; the `encodedMount` cases; the two `//auth/web/callback` cases on both mounts; a page at `/t/{trip}/{code}` and `GET /t/../M`; `GET //orders` with a token (`404`, no `Location`); the `SkipClean(true)` mount with `GET /fetch/{rest:.*}` (`/fetch/http://x/` gets the `404`, logged `/fetch/http:/x/`, its handler not run; `//invite/M`, `/invite/..`, `/invite/%2E%2E` `401` then `404`, the page not run); a page at `/invite/x{code}`; `/INVITE/M` and `/invited/M`; `/invite/new` before `/invite/{code}`, and `/a/{x}` then `/a/b/{y}`; `DELETE /invite/{code}`, `GET /invite/a/b`, `GET /invites/{id}`; the `StripPrefix("/invite/", r2)` mount (starts; `401` without a token; with one, `r2`'s answer and a request log of `/invite/{code}`); a `GET /about` page beside `POST /about?x=1`; a page at `/v1/{id}` beside `/v1/orders` routes. One more, from the pinned log rule: beside the page, an `app.Spec` `GET /invite/a/b?n=M` whose handler calls `ParseParams` into an `int` field, and a `POST /invite/a/b` whose handler calls `ParseBody` on a body holding `M`: no marker and no `/invite/a/b` in any line; the same handlers at `/orders/a/b` log as on main.
  - `TestW22RawRequestLines`: `Handler()` on an `httptest.Server`, raw lines written to a `net.Conn` with a token, on the default router and under `encodedMount`: `GET http://<host>?code=M&state=S HTTP/1.1` and `GET * HTTP/1.1` each get the `404` with no `Location`, logged `/` and `/*`, no marker.
  - `TestC1NoPagesUnchanged`: an app with no page and no entry: `GET //orders` with a token answers `mux`'s `301` with `Location: /orders`; the app's `isPublic` and `logged` are nil; a plain error from a route gives a problem with `instance` and a `Problem` line with `err`.
- [ ] Run `go test ./app -run 'TestW11|TestW12|TestW22(LoggedPath|RawRequestLines)|TestC1NoPages' -count=1`: fail. Implement. Run `go test ./app -count=1 -race`: pass, every test on main included.
- [ ] `app/CLAUDE.md`: "Expected flow" gains `takePages` and `mountPages` and the router's order (app routes, connector, pages, callback); "Router rules" gains the two entry kinds, every startup mistake with its message, the `StrictSlash` rule and the unclean-path `404`; the line "All registration mistakes panic at startup" gains its one exception beside the `/health` note (an earlier route, an earlier page included, whose pattern rejects the text the page probe tests is not reported and serves every path it matches in place of the page); the chain paragraph gains the three wrappers, `timeoutBudget` and `App.budget`; "Tests" names `buildPagesApp` and that a test replacing `timeoutBudget` sets it before `NewApp`.
- [ ] Commit `app: pages are public, unclean paths get the 404, logs show the logged path`.

### Task 12: End to end: W2, W16, W24, W26 and G1 in `app/`

Design: 1096, 1126-1128, 1139-1147, 1377-1380, 1548-1556, 1565-1567, 1645-1660.

**Files:** Test only: create `app/pages_e2e_test.go`.

**Interfaces:**
- Consumes: `buildPagesApp`, `webSettings`, `fakeWorkOS`, `browser`, `invitePage`, `kvLogger` (`lines()`, `find(msg)`, `text()`), `validToken`, `bearer`, `mcpPost`, `whoamiTools` (Tasks 10, 11 and main); `auth.FromContext`, `auth.Identity`, `auth.FailReason`; `pagectx.Guard`, `pagectx.ErrFromPage`; `iss.Claims(subject, resource, now)` and `iss.Token("RS256", claims)`.
- Produces: a test domain service `type spendService interface{ Spend(ctx context.Context) error }` whose implementation returns `pagectx.Guard(ctx)`, registered in the service list and injected into a page controller and an `app.WebSignIn` value.

- [ ] **Tests** (each should pass on arrival; to see each fail first, break one line it guards locally, run, and restore):
  - `TestW2EndToEnd`: a page `GET` that calls `BeginWebSignIn` with data `trip=42` on a click-shaped request with no token → `302`; the return through `browser` → the fake sees the body and headers of W2; `SignedIn` gets `Identity{Subject: "user_01TEST"}` and `trip=42`; `303` to its path; cookie cleared. A `GET` without the `Sec-Fetch-*` headers leaves the handler with `ErrCrossSite`, and the page renders its link again with `200`.
  - `TestW16SameSubject`: the `Subject` `SignedIn` got equals `auth.FromContext`'s `Subject` on an `app.Spec` route called with an `authtest` token whose `sub` is `user_01TEST`.
  - `TestW24PageCannotSpend`: a page whose handler calls `Spend` gets `ErrFromPage`. On an `httptest.Server`, a client that cancels its request once the fake WorkOS has received the exchange: with the fake then answering `200`, `SignedIn`'s `Spend` returns `ErrFromPage`; with it answering `500`, `Failed`'s does. An `app.Spec` route's `Spend` returns nil.
  - `TestW26ReferrerPolicy`: with web sign-in on and `app.MCP("/mcp", …)` registered: a page response carries the five headers exactly, and `Begin`'s `302` and the callback's `303` carry `Referrer-Policy: no-referrer`.
  - `TestG1WebSignInAndPages`: markers in the API key, the flow cookie's value, the code, `error_description`, `data`, the fake's `access_token`, `refresh_token` and `user.email`, a `SignedIn` error, a `SignedIn` panic value, a `Failed` panic value, a page handler's panic value, the page path's capability and a template's error text; each handler echoes its markers into its errors. Runs: a successful sign-in; every web sign-in and page row of design 1087-1096 the fakes can produce, a WorkOS `400` included; the page failures of W22 (template failure, plain error, panic, 65,537-byte `POST`, `/invite/M/`). No marker is in any log line, response header, response body or returned error, except the four raw-path cases.
- [ ] Run `go test ./app -run 'TestW2EndToEnd|TestW16|TestW24|TestW26|TestG1' -count=1 -race`, then `-count=10` on `TestW24`: pass.
- [ ] Commit `app: web sign-in and pages end to end, and G1`.

### Task 13: The rewritten rules, the docs and `app/page/CLAUDE.md`

Design: 157-199, 472-475, 497-501, 627-633, 667-669, 786-803, 885, 1024-1063, 1744, 2043.

**Files:** Create `app/page/CLAUDE.md`. Modify `CLAUDE.md` (root), `api/CLAUDE.md`, `docs/BEST_PRACTICES.md`, `plugins/standard/skills/system-design/lenses/corduroy.md`, `plugins/standard/.claude-plugin/plugin.json`.

**Interfaces:** none. The wording is the builder's (design 2043); each line below must be findable in the file it names.

- [ ] Root `CLAUDE.md`: line 35's rule becomes "Errors to API clients are always RFC 9457 problem+json via `apierror` …; a page renders its own HTML screens"; golden flow 1's "Never hand-register public routes" becomes "Never hand-register public API routes; pages use `app.Page`"; the sign-in rule names pages and `/auth/web/callback` as public beside `/health` and the metadata paths; one line points to `app/page/CLAUDE.md`.
- [ ] `api/CLAUDE.md:21`: pages and `/auth/web/callback` join the out-of-contract routes.
- [ ] `docs/BEST_PRACTICES.md`: §1's layout (line 25) gains `page/<name>/` beside `controller/<name>/`; the handlers-only rule (line 44) names `app/page/` too; "Spec-first APIs" (line 264) names the page exception; "9. Checklist: Adding a New Feature" (line 619) gains "A new page" (the package in `app/page/<name>/`, a controller embedding `http.Controller`, templates under `//go:embed` with a package-level `NewPage`, `app.Page(path, &Ctrl{})` in main.go's routes, and for sign-in `auth.NewService`, the four keys and `app.WebSignIn(&signin.Result{})`).
- [ ] `corduroy.md:16-18`: the handlers-only line names `app/page/` beside `app/controller/`; the problem+json line says API clients and that a page renders its own HTML screens; the public-endpoint line excepts pages registered with `app.Page`. One rule per line, at most 40 lines, the `## Go` block keeping `domain/`, `api/`, `pkg/http`, `apierror`, `app/` and `main.go`. `plugin.json` `version` `0.2.0` → `0.3.0`.
- [ ] `app/page/CLAUDE.md`, holding each of these:
  - the layout: `app/page/<name>/`, a controller embedding `pkghttp.Controller` with value-receiver `GET`/`POST`, templates embedded, the `*Page` a package-level variable beside `//go:embed`; the app's `WebSignInResult` in `app/page/signin/`;
  - handlers only: a page and `SignedIn` do HTTP work and call a domain service for every change of state;
  - every screen of a page, "not found" and "expired" included, is `this.RenderPage`; errors around the page stay problem+json;
  - sign-in starts from a link to a path whose `GET` calls `BeginWebSignIn`, never a form; on `ErrCrossSite` the page shows its link again; `SignedIn` must be safe to run twice for one `Subject`;
  - a page never holds `llm.Service`, `llm.ChatService` or `decide.Service`, never starts background work (a `context.Background` escapes the mark), and reads a paid call's `ErrFromPage` as a bug;
  - a capability in a page path holds at least 128 random bits; a page checks each path variable, query value and form field for length and format before use, a capability for its exact length and alphabet first, and shows its own not-found screen for a bad one; under a `UseEncodedPath` mount variables arrive escaped;
  - a page reads query values from `r.URL.Query()` and a `POST`'s fields from `r.PostForm`, never `ParseParams`; bodies stop at 64 KiB, form-encoded only;
  - a page prints no single value over 64 KiB; a rendered page stops at 1 MiB;
  - give each templated page a first segment no API route uses, since every route under a page's prefix is logged masked and loses `instance`;
  - give no earlier route a patterned path that equals or covers a page's, and test that each page's own response comes back without a token on one path of each form its variable takes, among them a path any earlier route can match;
  - a handler the app writes under a page's prefix never echoes its path in a redirect, a body or a log line, sets no `StrictSlash` on a router it builds, and strips a prefix so the leading `/` stays (`StripPrefix("/invite", r2)`);
  - `StrictSlash` stops startup, and every unclean path gets the `404`, a route a `SkipClean(true)` mount serves there included;
  - the links of a page whose path holds one of `! ' ( ) * [ ]` are written by hand, since `net/url` escapes them;
  - local development: `Secure` cookies work on `http://localhost` in Chrome and Firefox, Safari needs https, and the log names why a cookie failed.
- [ ] Run `go test ./plugins/... -count=1` and the two `plugin validate --strict` commands (record "not run" with the reason if `npx` cannot reach its registry); `git diff --stat origin/main -- docs/superpowers/specs/` prints nothing.
- [ ] Commit `docs: pages and web sign-in rules, app/page/CLAUDE.md`.

### Task 14: Verification

**Files:** none, unless a check needs a fix (commit `web pages §2: CI fixes`).

**Interfaces:** none.

- [ ] **CI list.** Run each command of Global Constraints "CI" from the repo root: each exits 0 and `gofmt -l` prints nothing.
- [ ] **C1 and the frozen files.** `git diff origin/main -- '*_test.go' | grep -E '^-([^-]|$)'` prints nothing; `git diff --stat origin/main -- go.mod go.sum main.go config.yml api/v1 docs/superpowers/specs/` prints nothing; `git diff --name-status origin/main -- docs/superpowers/plans/` shows only this file, added; `grep -rn 't.Skip' $(git diff --name-only origin/main -- '*_test.go')` prints nothing.
- [ ] **Every test by id.** Save `go test ./... -count=1 -race -v` to `$OUT` and check a `--- PASS` line for each name; print `missing <name>` for any absent, and `grep -c -- '--- FAIL' "$OUT"` must print `0`:
  ```bash
  for name in W1Begin W2FullReturn W2EndToEnd W3State W4CookieOpen W4Cookie W5ErrorParam \
    W6Exchange W6StatusFirst W6Codes W7Replay W8ReturnPath W8EmptyPath W9BeginData W10WebConfig \
    W11PublicRouting W12PagePaths W13TemplateRules W13FieldMatcher W13AppImports \
    W13TakePagesPanics W13TakePagesAccepts W13MountPanics W13NoPanic W14Subject W15Headers \
    W15StatusPanics W15Escapes W15Concurrent W15ParsePanics W15FailureAndSize W15StopsAtBound \
    W16SameSubject W17NewestBeginWins W18Deadlines W18SignedInFailures W18FailedFailures \
    W18Timeout504 W18SlotsFreed W18Budget W19ExchangeLimit W20PageForms W20ChunkedForm \
    W21SealNonce W21ConcurrentBegin W22RequestLoggerLogPath W22ControllerLinesLogPath \
    W22ProblemTypeOnly W22ParseLinesTypeOnly W22WriteOmitsInstance W22RecoverLoggedPath W22Unclean W22LogPath \
    W22LogPathAllocs W22LoggedPath W22RawRequestLines W23BeginOrigin W24LogPath \
    W24GuardWithLogPath W24PageCannotSpend W25WebSignInInjected W26ReferrerPolicy \
    W27ConcurrentReturns W29CompleteLogPathOnly G1AuthMarkers G1WebSignInAndPages \
    C1NoPagesUnchanged C1AppWithoutSignInUnchanged; do
    grep -qE -- "--- PASS: Test${name}( |$)" "$OUT" || echo "missing $name"
  done
  ```
  `TestG1*` in `pkg/http/http_test.go` are the connector design's `GetBytes` tests, not this design's G1; this design's G1 is `TestG1AuthMarkers` and `TestG1WebSignInAndPages`. C1 is the two `TestC1*` names plus a FAIL count of 0 over the whole suite.
- [ ] **Gap table.** Re-walk the table below against `git log --format=%s origin/main..HEAD` and the diff: every row's task has its commit, and every Delivery item and test id has code or a test in the diff. A row with nothing behind it stops the PR.
- [ ] **The PR description must carry:** exactly one line `Design: docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md §2` and no other `Design:` line; the saved `-v` output's `--- PASS` lines naming every W, G and C test (design 1667-1669), with `TestW22LogPathAllocs`' zero beside Scaling's "allocates nothing" (design 861-863); a note that the tag and recruiter's bump follow the merge as evidence, not a gate (design 1715-1717); the plan-file check `plugins/standard/rules.md` asks for; and a section titled "Where the code departs from the design's text", one entry per item, each with its design line numbers and the reason, so the design gate can read the justification. Its items: the PKCE verifier's source; W15's counting template func; W7's and W17's cookie jar; the five `Controller` log lines on a logged-path request; the startup panic messages and `mountPages`' check order; the form checks' order; the construction checks with `auth_client_id` unset; the exchange's context; a `SignedIn` that returns after its deadline; the return-path rule's reach; `WebCallback` with web sign-in off; the log keys on a logged-path request; the cookie layout's byte order; the plugin version. Do not push or open the PR from this task unless told to.

## Gap table

| Delivery §2 item (design 1729-1745) | Task |
|---|---|
| `pkg/auth` web sign-in: config, cookie, `BeginWebSignIn`, `WebSignInOn` | 4, 5 |
| `pkg/auth` the callback: `WebCallback`, the exchange, the limit, the deadlines | 6, 7 |
| `app.Page`, `app.WebSignIn`, `takePages` | 9 |
| The form parsing and the page mark in `router.go` | 10 |
| The route order: pages and the callback mounted last, `mountPages` | 10 |
| `Handler()`'s `logPathMW`, `publicSkip`, `uncleanNotFound` | 11 |
| `mountPages`' `StrictSlash` walk | 10 |
| `App.budget`, copied from `timeoutBudget`, shared by `TimeoutMW` and `WebCallback` | 10 |
| The logged path in `pagectx` (`WithLogPath`, `LogPath`) | 1 |
| Its readers: the request log, `Controller`'s lines, `Problem`, `apierror.Write`, `Recover` | 2 |
| No query value, body or error text in `Controller`'s five lines on a logged-path request (design 624-626; `TestW22ParseLinesTypeOnly`) | 2, 11 |
| `logPath`, `unclean`, `splitTemplate`, the field matcher | 8 |
| `Controller.RenderPage` and `NewPage` | 3 |
| The rewritten rules (root `CLAUDE.md`, `api/CLAUDE.md`, `BEST_PRACTICES.md`, the lens and its version) | 13 |
| The docs: `pkg/pagectx`, `pkg/http`, `pkg/auth`, `app` `CLAUDE.md` | 1, 2, 3, 7, 11 |
| `app/page/CLAUDE.md` | 13 |

| Test id | Task | Test id | Task |
|---|---|---|---|
| W1 | 5 | W15 | 3 |
| W2 | 6, 12 | W16 | 12 |
| W3 | 6 | W17 | 6 |
| W4 | 4, 6 | W18 | 6, 7, 10 |
| W5 | 6 | W19 | 7 |
| W6 | 6 | W20 | 10 |
| W7 | 6 | W21 | 4, 5 |
| W8 | 6 | W22 | 2, 8, 11 |
| W9 | 5 | W23 | 5 |
| W10 | 4 | W24 (logged path) | 1 |
| W11 | 11 | W24 (end to end) | 12 |
| W12 | 11 | W25 | 10 |
| W13 | 8, 9, 10 | W26 | 12 |
| W14 | 6 | W27 | 6 |
| W29 (logged path) | 1 | G1 | 6, 12 |
| C1 | 11, 14 | | |
