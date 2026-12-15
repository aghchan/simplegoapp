# Web sign-in and pages — Design

- Size: full
- Status: approved 2026-12-15
- From: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
- Split from the web sign-in, AI planning and decisions design at its
  revision 5, one design per delivery part (owner, 2026-11-27). Its
  siblings: the weather design (`2026-11-27-weather-design.md`), the planning loop design (`2026-11-27-planning-loop-design.md`), the decisions design (`2026-11-27-decisions-design.md`). Owner rulings made there carry over.
## What we're building

Web sign-in and public pages for the framework module, built on the
approved connector design (docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md, "the connector design"). They serve a developer building
an app on simplegoapp, and through that app a person who opens an invite
link. The first app is thetraveler, whose invite page is its own design.

1. **Pages.** An app serves public HTML pages (`app.Page`), rendered
   safely, with every other path keeping the connector design's default
   deny.
2. **Web sign-in.** A link on a page can send the browser to sign in with
   Google through WorkOS. When the browser comes back, the app is told at
   most once who signed in, along with the data the page started with. No
   browser session is kept.
3. **Two shared pieces, shipped first.** `pkghttp.PostBytes`, a bounded
   POST, and the leaf package `pkg/pagectx`, which marks a page's request
   (§2 adds its logged path). The sign-in exchange uses `PostBytes`; the
   decisions design uses it too, and the planning loop and decisions
   designs read the page mark. `pkg/llm`'s existing `Complete` refuses a
   marked context from this part on.

## Why

**Problem.** The owner decided, for thetraveler's first slice:
- A friend joins a trip from an invite link that opens a web page; joining
  does not need Claude (owner).
- Sign-up and sign-in are with Google (owner).
- Shared pieces are built in the framework, and the framework's LLM
  package is improved rather than replaced (owner). This is the standing
  rule in recruiter/CLAUDE.md, "Where code lives": reusable API clients
  are authored in simplegoapp's `pkg/`.

The framework cannot do it today:

- **No browser sign-in.** The connector design verifies bearer tokens only,
  and lists sign-in for web apps as a non-goal.
- **No public pages.** The connector design leaves only `/health` and the
  metadata paths public. Its non-goal reads "Public paths an app declares.
  None is needed yet (owner); a design adds them when an app needs one"
  (connector design, "Non-goals"). This design is that one.
- **No HTML responses.** Every response is JSON or a problem
  (pkg/http/CLAUDE.md, "Handler flow").

**Why now.** thetraveler's first slice starts with its invite page.

**Success.** Each row is checked by the tests named.

| Requirement | Source | Tests |
|---|---|---|
| A page link starts Google sign-in at WorkOS, and the app learns at most once who signed in | WorkOS AuthKit authorization URL and code exchange | W1, W2, W18, W27 |
| A forged, cross-site or expired start or return is refused before any call to WorkOS; a replayed code is refused by WorkOS | OAuth 2.0 `state` and PKCE (RFC 6749 §10.12, RFC 7636); Fetch Metadata (`Sec-Fetch-Site`, `Sec-Fetch-Mode`, `Sec-Fetch-Dest`, `Sec-Fetch-User`) | W3, W4, W7, W23 |
| The person who signs in on the web is the subject the connector sees for the same WorkOS user | WorkOS user ID in both | W14, W16 |
| Pages are public, everything else stays signed-in only, and a page's capability never reaches a log or a problem, except a path that matches no page route and lies outside every templated page's prefix, which keeps its address (owner) | the connector design's default deny | W11, W12, W22 |
| Existing callers see no change | the framework today | C1, W28 |

The first real sign-in through Google is thetraveler's acceptance (owner).

## Goals, non-goals, anti-goals

**Goals**
1. A page link starts a Google sign-in through WorkOS, and the app gets
   the caller's `Identity` at most once, with the page's own data. Done:
   W1–W10, W14, W16–W19, W21, W23, W25–W27.
2. A page is public, with no setting per page, on every request the
   router sends to it whose decoded path is clean and matches the
   page's own regexp ("Routes", "Public only on an exact match"). The
   sign-in callback, `/auth/web/callback`, is public under the same
   rule (goal 1). Every other path keeps the connector design's default
   deny, among them an unclean path at a page or the callback and one
   whose decoded form the route's regexp does not match
   (`/invite/a%2Fb`). That deny leaves `/health` and the metadata paths
   open, as the connector design does. An earlier route that takes a page's path stops startup
   when the page probe's one request shows it. One the probe does not
   show keeps its own rule on the paths it takes, so those paths answer
   as that route does and nothing becomes public ("Registration
   mistakes"). Done: W11–W13, W20, W22, W24.
3. Pages render HTML safely. Done: W15.
4. `pkghttp.PostBytes` and `pkg/pagectx`: a bounded POST that tells a
   request that never reached the server from one that may have, for the
   decisions design's retries, with the bounded read and `ErrTooLarge` it
   shares with `GetBytes`, and the page mark and `Guard` the sibling
   designs read, with `Complete` refusing a marked context. Done, all in
   §1: W24's `Mark` and `Guard` cases, W28, and W29 but its logged-path
   case. The logged
   path (`WithLogPath`, `LogPath` and `Handler()`'s use of them) is goal
   6's, in §2, where its only readers are (designer's call).
5. Existing callers see no change: a `GetBytes` call with a `maxBytes`
   from 0 to below `math.MaxInt64` behaves as on main, and no caller on
   main passes another (pkg/auth/keys.go:86). Done: C1, W28.
6. No secret, cookie, authorization code, token or page capability
   reaches a framework log line or a response the framework writes, the
   router's included, on success or failure paths, panics included,
   except a path that matches no page route and
   lies outside every templated page's prefix, which keeps its address
   (owner). An app route at a page's path, or under a templated page's
   prefix, is logged masked, as the page is. In an app with a page or
   the callback, an unclean path is never public and gets a `404` with no
   `Location` in place of the router's cleaning `301`, and `StrictSlash`
   on the router or on any route stops startup, so the router sends no
   redirect that copies a page's capability or the callback's code into
   `Location`. What a handler the app writes sends, a router it hides
   inside one included, is the app's (Security, designer's call). Done:
   G1, W11, W13, W22, and W29's logged-path case.

**Non-goals**

- Browser sessions, sign-out and account pages. They belong to the Expo web
  app (part 2 of the standard).
- Sign-in methods other than Google (owner). The authorize request always
  names Google.
- A per-caller rate limit. The framework has none. The connector design
  bounds running tool calls; this design bounds code exchanges per
  instance.
- thetraveler's invite page and its screens.
- A host (see "Hosting").

**Anti-goals**

- A browser finishing, or being sent into, a sign-in that its person did
  not start on the app's own page (login CSRF).
- A redirect, after sign-in, to another site (open redirect).
- A page, redirect or log line that the framework writes, the router it
  builds included, that shows a token, an authorization code, the WorkOS
  API key, the flow cookie's contents or a capability in a page path. A
  handler the app writes is the app's own; `app/page/CLAUDE.md` says it
  never echoes a path under a page's prefix (designer's call).
- A page request spending on AI: `Complete`, `Chat` or `Decide`.
- An anonymous caller lifting the 10 s cut from a page or the callback,
  whatever its headers (W18).
- An existing consumer breaking on upgrade.
- A paid resource appearing without the owner opting in.

## Fit with existing features

This design builds on the connector design, which is approved. Its §1
and §2 are on main (#25, #26): `pkg/auth`, `Handler()`, default deny,
`pkghttp.GetBytes` and the `env:` rule. Its §3, the `router.go` entry
kinds, is not yet built. "Delivery" names the part each of this design's
parts needs. Line numbers in this design are as on main at 3eeac61.

**Changed**
| Thing | Change | What existing callers see |
|---|---|---|
| `pkg/auth` (connector design) | Gains web sign-in, switched on when `auth_client_id` is set (config keys below). New on `auth.Service`: `BeginWebSignIn`, `WebSignInOn` and `WebCallback`. New: the `WebSignInResult` interface. `Middleware()` is unchanged. | Nothing unless the keys are set. |
| `Handler()` (connector design §2) | In an app with a page or the callback, four wrappers join the chain. Each is unexported in `app/app.go` and built only when `mountPages` returned a non-nil `isPublic` (designer's call):<ul><li>`logPathMW`, outside the chain, computes the logged path once from the unmodified request (`logPath`, "The logged path") and stores it with `pagectx.WithLogPath`.</li><li>`publicTimeout` wraps the timeout slot after `skipConnector` is applied, so a public request meets neither `skipConnector` nor `TimeoutMW`. `TimeoutMW` passes a request with `Upgrade: websocket`, in any letter case, on uncut, and a page or the callback needs no token, so without this wrapper any caller could lift the cut from one with that header. On each request it calls `App.isPublic`, the request's one public check, and stores the answer on the request's context under an unexported key of package `app`. A public request goes through `pkghttp.Buffered(App.budget, nil)`, the call `TimeoutMW` makes, whatever its headers: one `Buffered` value, built once per `Handler()` call and reused. With the nil logger, a page's panic before the cut is raised again on the caller's goroutine, where `Recover` logs it. Any other request meets the slot as before. `Buffered` derives its context from the request's, and `skipConnector` and `TimeoutMW`'s websocket pass-through hand the request on as it is, so the stored answer reaches the auth slot on every path. A page cannot have `SOCKET`, so a page loses nothing.</li><li>`publicSkip` fills the auth slot. On each request it reads the answer `publicTimeout` stored, and calls `App.isPublic`, which `mountPages` returned (owner), only when none is stored, which `Handler()` never produces. A request is public when its decoded path is clean (`unclean`, "The logged path"), `mux.Router.Match` returns one of the page and callback routes `mountPages` mounted, method included, found by `*mux.Route` identity in a `map[*mux.Route]*regexp.Regexp`, and that route's regexp, from the map, also matches the decoded `r.URL.Path`. So an encoded slash in a variable (`/invite/a%2Fb`) or a dot segment is never public, whatever flags an `app.Spec` mount set. An escaped byte in the fixed text (`/invite%2Fabc`, `/auth/web%2Fcallback`, `/%69nvite/abc`) decodes to a path the route's regexp matches. On the default router, where `mux` matches the decoded path, it is the page's or the callback's own request and public. Under a `UseEncodedPath` mount no route matches it and it is not public. A public request skips whichever layer the slot would hold, pkg/auth's middleware or the `SetAuthMiddleware` hook (pkg/http/middleware.go:206-219). Any other request goes through that layer unchanged. An earlier route that wins the match is never public, even at a page's path.</li><li>`uncleanNotFound` wraps `this.inner`, the chain's inner end. A request whose decoded path is unclean gets `router.go`'s `notFound`, the `404` problem `no such route` that `newRouter`'s `NotFoundHandler` writes too (app/router.go:94-96), with no `instance`, since such a path always has a logged path, and no `Location`. It reads only `r.URL.Path`, so nothing is carried to it from `logPathMW`. Each literal `/` and `.` of the escaped path stands, in order, in the decoded one, and the escaped path is empty or starts with `/` exactly when the decoded one does, so a path `mux` would clean under `UseEncodedPath` is unclean decoded too. So `mux` never sends its cleaning `301` in such an app, a callback path's query included. Under a mount that set `SkipClean(true)`, where `mux` cleans and redirects nothing, the wrapper still answers every unclean path: a page never runs on one (`/invite/..`), and a route such a mount serves there (`/fetch/http://x/`) gets the `404` too, which `app/page/CLAUDE.md` says (designer's call).</li></ul>`TimeoutMW`'s 10 s becomes an unexported package variable in `app`, `timeoutBudget`. `NewApp` copies it once into `App.budget`, which `Handler()` gives `TimeoutMW` and `publicTimeout` and `mountPages` receives, so they cannot disagree. | Apps with no pages and no web sign-in: unchanged. `mountPages` returns a nil list and a nil `isPublic`, and `Handler()` adds no wrapper. `App` gains three unexported fields: `logged`, `isPublic` and `budget`. In an app with a page or the callback, a token holder's unclean API path (`//orders`) gets the `404` where `mux` gave a `301`, a route that a `SkipClean(true)` mount serves on an unclean path (`/fetch/http://x/`) gets it too (W22), and a mount that turns `StrictSlash` on, or adds a route with it, stops startup (W13). |
| `router.go` | Gains the entry kinds `app.Page(path, controller)` and `app.WebSignIn(result)` (owner). A page controller's exported fields are injected by `injectFields`, as a path pair's are, and its `GET` and `POST` methods become routes. A page controller with `PUT`, `DELETE` or `SOCKET` stops startup (owner). Page routes and the callback are mounted after every other route (owner): as for `app.MCP`, `NewApp` takes the `app.Page` and `app.WebSignIn` entries out of the routes slice and passes the rest to `newRouter` unchanged, so its signature and its callers (app/app.go:74, app/router_test.go) are untouched. `router.go`'s `takePages(routes []interface{}) ([]*pageRoute, *webSignInRoute, []interface{})` takes them out, in order, beside the connector design's `takeMCP` and before `resolve`. After the connector design's `mountConnector`, `NewApp` calls `router.go`'s `mountPages`, which mounts the pages in slice order and then the callback on the router `newRouter` returned, and returns what `NewApp` keeps on `App` for `Handler()`: the logged-path list (`[]loggedRoute`, "The logged path") and `isPublic func(*http.Request) bool`, which closes over the router and a `map[*mux.Route]*regexp.Regexp` of the routes it mounted, each mapped to the regexp its `loggedRoute` holds. With no page and no callback it returns a nil list and a nil `isPublic`, and leaves the router as it found it. Before mounting its first route, page or callback, it walks the router for a route made with `StrictSlash`, a registration mistake in such an app ("Registration mistakes"). `mux` copies the router's flags into each route made later (mux v1.8.1 mux.go:245-247, :281), and `newRouter` makes `/health` after every mount (app/router.go:90, :102), so a mount that left the flag on shows in `/health`'s regexp and stops startup too. Left on, the flag would give each page a `301` from `/invite/<code>/` to `/invite/<code>`, with the code in `Location`, and the callback one from `/auth/web/callback/?code=…`, with the code too. Once the walk passes, the flag is off, so the pages and the callback are made without it and no reset is needed (designer's call). Its parameters, in order: `router *mux.Router`; the pages and the `app.WebSignIn` entry `takePages` returned, nil meaning none; `connector *mcpRoute`, the entry `takeMCP` returned, nil meaning none; `signIn auth.Service`, nil when none is registered; `budget time.Duration`, `App.budget`; `log logger.Logger`; and `singletons map[reflect.Type]reflect.Value`, as `mountConnector`'s. It returns `([]loggedRoute, func(*http.Request) bool)`. The connector design's `mount` is unchanged: with sign-in registered, its dispatch still answers `/health` and the metadata paths before the router. `newRouter`'s path-pair loop is unchanged and pages never go through it: `mountPages` mounts each page with its own short loop, which looks up `GET` and `POST` by name and wraps each in the page mark and, for `POST`, the form parse, at the cost of a second short verb lookup (designer's call). Every page request's context, and the sign-in callback's, is marked with `pagectx.Mark`. For a page `POST`, `router.go` parses the form before the controller runs (below). | `app.Spec` and path pairs unchanged. In an app with pages, a route the app puts at a page's path under another method, or that serves a path under a templated page's fixed prefix, logs the page's logged path; its problems omit `instance` and `Controller`'s log lines log its errors by type only ("The logged path"). app/connector_test.go's test-only type `Page` becomes `PageNo` (C1). |
| Logged paths in `pkg/http` | Each site reads `pagectx.LogPath` first ("Routes"). `RequestLogger` (pkg/http/middleware.go:109-116) falls back to `r.URL.Path` and `Controller`'s five log lines (pkg/http/http.go:165, 221, 237, 276, 288) to `req.RequestURI`, each as today. `apierror.Write` omits `instance` (pkg/http/apierror/apierror.go:64) when a logged path is set, since a template is not a URI. On such a request each of `Controller`'s five lines, `Upgrade`'s, `ParseParams`', `ParseBody`'s, `Respond`'s and `Problem`'s, logs its message, `path` (the logged path) and `err_type` (`fmt.Sprintf("%T", err)`), and `Problem`'s `request_id` too, and nothing else: never the error's text, the query values or the body. With no logged path each line keeps main's keys. `Recover` (pkg/http/middleware.go:61-66), which sees a page's panic after `publicTimeout`'s `Buffered` re-panics it, as `TimeoutMW` does (:168-175), logs a fixed phrase, the request id and the stack on such a request, and the panic value only when it is a `runtime.Error`, as `SignedIn`'s panic is logged. | Apps with no pages: every site as today. |
| `pkg/http` | Gains `Controller.RenderPage(w, r, status, page *Page, data any)` and `NewPage(fs embed.FS, name string) *Page` (owner). Gains `PostBytes(ctx, url string, header Header, body []byte, maxBytes int64) (status int, respHeader Header, respBody []byte, err error)` and the alias `Header = http.Header` beside `ResponseWriter` and `Request` (pkg/http/http.go:50-51). It uses the transport and no-redirect rule of the connector design's `GetBytes`, with no fixed client timeout: the call ends at `ctx`'s deadline, and after 10 s only when `ctx` has none. `GetBytes` and `PostBytes` share one no-redirect `CheckRedirect` func and one bounded read, and nothing else: `GetBytes` keeps its own client with its fixed 10 s timeout (pkg/http/http.go:30-39), which ends a call at 10 s whatever `ctx` says. `GetBytes`'s oversize error becomes the exported `ErrTooLarge`, with the same text, and the unexported `errBodyTooLarge` stays as a second name for it (`errBodyTooLarge = ErrTooLarge`), so pkg/http/http_test.go:58 and :79 pass unedited. The shared read ends `GetBytes`'s `maxBytes+1` overflow at `math.MaxInt64` and counts a `maxBytes` below 0 as 0. Its errors are told apart with `errors.Is` ("Errors", API contract). | `GetBytes` changes in three ways. Its callers can now match `ErrTooLarge`. A `maxBytes` of `math.MaxInt64` returns the whole body, where main returns an empty one with no error (pkg/http/http.go:144). A `maxBytes` below 0 reads only an empty body, where main refuses every body (:140). A call with a `maxBytes` from 0 to below `math.MaxInt64` behaves as on main, and the one caller on main passes 65,536 (pkg/auth/keys.go:20, :86). |
| New `pkg/pagectx` | A leaf package that imports only `context` and `errors`: `Mark`, `WithLogPath` and `LogPath` (§2; `WithLogPath` with an empty path returns its context unchanged, so `LogPath`'s `ok` means a logged path is set), and one shared sentinel `ErrFromPage` with `Guard(ctx) error`, which returns it on a marked context or any context derived from one. `pkg/http`, `apierror`, `pkg/llm`, `pkg/weather` and `pkg/decide` read it without importing each other; each spending package declares `var ErrFromPage = pagectx.ErrFromPage`, so one `errors.Is` answers for all. | New. |
| `pkg/llm` | `Complete` calls `pagectx.Guard` first and, on a marked context, returns `llm.ErrFromPage` (declared here as `var ErrFromPage = pagectx.ErrFromPage`) before any provider request. | Callers that mark no context, recruiter included, see no change. `llm.Service`'s method set is unchanged, so its fake (recruiter's domain/triage/relevance_test.go:20) still compiles. |
| Root `CLAUDE.md`, `api/CLAUDE.md`, `docs/BEST_PRACTICES.md`, the standard's code-quality lens | The rules that pages change are rewritten together (owner): <ul><li>Root `CLAUDE.md`'s "Errors to clients are always RFC 9457 problem+json" becomes "Errors to API clients ...; a page renders its own HTML screens".</li><li>Its golden flow 1's "Never hand-register public routes" becomes "public API routes; pages use `app.Page`".</li><li>`api/CLAUDE.md:21` adds pages and the callback to the out-of-contract routes.</li><li>`docs/BEST_PRACTICES.md`'s "Spec-first APIs" section (line 248) names the page exception; §1's layout (line 24) gains `page/<name>/` beside `controller/<name>/`, its handlers-only rule (line 42) names `app/page/` too, and "9. Checklist: Adding a New Feature" (line 527) gains a step for a new page.</li><li>`plugins/standard/skills/system-design/lenses/corduroy.md:16-18` gains the same exception, and the handlers-only rule for `app/page/` beside `app/controller/`, with the plugin's version bump (plugins/CLAUDE.md).</li></ul>recruiter's copies stay; it has no pages. | Docs only. |
| `pkg/http/CLAUDE.md`, `app/CLAUDE.md`, `pkg/auth/CLAUDE.md`, `pkg/pagectx/CLAUDE.md` | Page and web sign-in patterns, each file gaining the part its own package adds: `pkg/auth/CLAUDE.md` web sign-in (the config keys, the flow, the cookie, the exchange limit) and `pkg/pagectx/CLAUDE.md` the logged path. `app/CLAUDE.md`'s line "All registration mistakes panic at startup" gains one exception, written beside its `/health` note: an earlier route, an earlier page included, whose pattern rejects the text the page probe tests (`[0-9]+` or `[0-9a-z]+` before a page at `/files/{n:[0-9]+}`) is not reported, and it serves every path it matches in place of the page. New: `app/page/CLAUDE.md`. | Docs only. |

**Pages.** A page package lives in `app/page/<name>/`, beside
`app/controller/` and `app/tool/`. It holds a controller that embeds
`pkghttp.Controller`, and its templates, embedded with `embed`. The
`*Page` that `NewPage` returns is a package-level variable beside the
`//go:embed` line, so a template that does not parse stops the program
when it starts. The app's `WebSignInResult` lives in `app/page/signin/`: it
returns redirect paths, which are an HTTP concern, so it is not domain
code.

- **Handlers only.** Page handlers and `SignedIn` do HTTP work and call a
  domain service for every change of state, as `app/controller/` does.
  `app/page/CLAUDE.md` and the code-quality lens say so.
- **A page's own screens are HTML** (owner): a page renders its screens,
  its "invite expired" or "not found" screen included, with
  `this.RenderPage` and its own template.
- **Errors from before or around the page's code stay problem+json on
  every path** (owner): the router's 404 and 405, the form checks' 400,
  413 and 415, the 504 from `publicTimeout`'s cut and the 500 from
  `Recover`.
- **Sign-in starts from a link** (owner): a page links to a path of its
  own whose `GET` calls `BeginWebSignIn`. A link click on the app's own
  page is the only start that works (below). A form cannot start it: the
  page policy's `form-action 'self'` would block the redirect to WorkOS.
- **A page never spends on AI** (owner). Two guards enforce it:
  - `router.go` refuses a page controller or `app.WebSignIn` value with a
    field whose type is `llm.Service`, `llm.ChatService` or
    `decide.Service`. It compares each field's package path and type name
    as text (owner), so `app` imports neither `pkg/llm` nor `pkg/decide`.
  - `Complete`, `Chat` and `Decide` return `ErrFromPage` on a context
    `router.go` has marked: every page request's, and the sign-in
    callback's. `Complete` gains the check in §1; `Chat` and `Decide` have
    it from their own designs. So neither
    `SignedIn`, `Failed`, a page, nor a domain service any of them calls
    can spend. Work a
    page starts from `context.Background` escapes the mark;
    `app/page/CLAUDE.md` says a page never starts background work.
- **A capability in a page path** (an invite code) must hold at least 128
  random bits, since pages have no rate limit. `app/page/CLAUDE.md` says
  so. Every framework log line writes the logged path, and a problem omits
  `instance`, so neither holds the code. Pages never use `Controller.ParseParams`, which logs query values
  (pkg/http/http.go:213-228).

**Not duplicates.**
- `pkg/gmail/authorize.go` runs Google OAuth for this app's own outbound
  Gmail calls. Web sign-in identifies a person to the app, through WorkOS.
- `pkg/http.POST` (pkg/http/http.go:95) has no context, status or size
  bound, and calls `log.Fatal` on a bad request. The code exchange and
  `pkg/decide` need all three, so they use the new `PostBytes`. `POST` is
  unchanged.
- `golang.org/x/oauth2`, already in `go.mod` and used by
  pkg/gmail/authorize.go, builds `Begin`'s PKCE verifier, S256 challenge
  and authorize URL. Its token exchange is not used: WorkOS's exchange body
  is JSON, and only `user.id` is read.

**Consumers.** recruiter (v0.3.1, checked in the connector design) has no
pages and no web sign-in, so it sees no change. Its copies of the rules
this design rewrites stay.

## API contract

None to `api/v1/openapi.yml`. Pages and the callback are out of contract,
as `/health` is (api/CLAUDE.md:21): they serve browsers, not API clients.

**Go surface**

```go
// package app
func Page(path string, controller interface{}) interface{}
func WebSignIn(result interface{}) interface{} // a struct pointer implementing auth.WebSignInResult; exported fields injected

// package auth (adds to the connector design's surface)
type Service interface {
    // ... the connector design's methods ...
    BeginWebSignIn(w http.ResponseWriter, r *http.Request, data string) error
    WebSignInOn() bool
    WebCallback(result WebSignInResult, budget time.Duration) http.Handler
}
type FailReason string
const (
    FailExpired     FailReason = "expired"
    FailDenied      FailReason = "denied"
    FailUnavailable FailReason = "unavailable"
)
type WebSignInResult interface {
    SignedIn(ctx context.Context, who Identity, data string) (path string, err error)
    Failed(ctx context.Context, reason FailReason, data string) (path string)
}
var ErrWebSignInOff, ErrDataTooLarge, ErrCrossSite error

// package http
type Header = http.Header // beside ResponseWriter and Request
type Page struct{ /* unexported */ }
func NewPage(fs embed.FS, name string) *Page
func (this Controller) RenderPage(w ResponseWriter, r *Request, status int, page *Page, data any) // status 200-599, not 204 or 304
func PostBytes(ctx context.Context, url string, header Header, body []byte, maxBytes int64) (status int, respHeader Header, respBody []byte, err error)
var ErrNotSent, ErrTooLarge error

// package pagectx
func Mark(ctx context.Context) context.Context
func WithLogPath(ctx context.Context, path string) context.Context // §2; path "" returns ctx unchanged
func LogPath(ctx context.Context) (path string, ok bool)           // §2
var ErrFromPage error
func Guard(ctx context.Context) error // ErrFromPage on a marked context, else nil

```

**Errors** (designer's call). Once the response headers have arrived,
`status` and `respHeader` come back with every outcome, error or not; a
failure before them returns `0` and a nil header. `ctx` below is the
call's context: the caller's, with the 10 s default added when it has no
deadline, so the default's end is `context.DeadlineExceeded` too.
`maxBytes` is the most body bytes read, by `PostBytes` and `GetBytes`
alike; below 0 it counts as 0, so only an empty body is read. `PostBytes` sends the caller's header as given and
adds no `Content-Type` of its own. The errors, told apart with
`errors.Is`, are decided in this order:
- `ctx.Err()` when `ctx` has ended, whatever else failed. It never also
  matches `ErrNotSent`: a retry on an ended `ctx` cannot succeed.
- `ErrNotSent` when the transport asked for a connection and none was
  made, so no byte of the request was written: a refused or failed dial,
  DNS, or TLS. Two `httptrace` hooks of net/http's `*http.Transport` show
  it. `GetConn` fires in `getConn` once the request has passed the
  transport's own header, scheme and host checks (go1.25.0
  `net/http/transport.go:598-634`, then `:1488-1489`). `GotConn` fires
  before any byte is written, on HTTP/1.1 (`:1520-1533`) and on HTTP/2
  (`h2_bundle.go:7920`). `GetConn` without `GotConn` is `ErrNotSent`.
  The hooks' state belongs to one call: each call adds its own
  `ClientTrace` to its own context, and calls share no state.
  net/http may try more than one connection in one call; a `GotConn` on
  any attempt makes the error plain.
- `ErrTooLarge` when the body or its `Content-Length` passes `maxBytes`.
- Any other error is plain, and a caller does not retry it. That is a
  failure after a connection was made, which may follow a write; a request
  that cannot be built or that the transport refuses before asking for a
  connection (a bad URL, a scheme other than `http` or `https`, no host, a
  bad header), a caller's mistake that a retry repeats; and a transport
  that fires neither hook.

A failure after the connection but before the write is plain, not
`ErrNotSent`: the safe side for a caller that retries only `ErrNotSent`
(Decisions). `ErrNotSent` can repeat on every retry. No caller in this
design retries; the decisions design retries `ErrNotSent` at most twice,
within its `decide_timeout_seconds` (that design, "Errors and retries",
owner). Each caller maps these to its own sentinels. A caller that sets
`Idempotency-Key` or `X-Idempotency-Key` lets net/http replay the request on a new connection
after a reused one failed (go1.25.0 `net/http/request.go:1534-1543`); only
a server that honours the key makes that safe.

**Wiring web sign-in** (owner). An app with web sign-in registers
`auth.NewService` in its service list and adds
`app.WebSignIn(&signin.Result{})` to its routes. `router.go` injects the
value's exported fields, as for a controller, and `mountPages` mounts
`GET /auth/web/callback` with `auth.Service.WebCallback(value, budget)`
after every page, `budget` being `App.budget`. `WebCallback` panics on a budget under 8 s. `WebSignInOn` reports whether
`auth_client_id` is set.

**Web sign-in flow**

1. A page's `GET` handler calls `BeginWebSignIn(w, r, data)`.
   - It returns `ErrWebSignInOff` with web sign-in off.
   - It returns `ErrDataTooLarge` when `data` passes 1 KiB.
   - It returns `ErrCrossSite` unless the request's `Sec-Fetch-Site` is
     `same-origin` (owner), and its `Sec-Fetch-Mode` is `navigate`, its
     `Sec-Fetch-Dest` `document` and its `Sec-Fetch-User` `?1`, which a
     browser sends only on a navigation its person started (designer's
     call). A missing header is refused too; browsers sent all four from
     2023 on (Firefox 90, Safari 16.4, Chrome 80). So only a click on the
     app's own page starts a flow. An image or a stylesheet's `url()` on
     that page, a meta refresh slipped into it, a link on another site, a
     typed address and a bookmark do not.
     The page shows its link again.
   - Otherwise it makes a 32-byte random `state` and a 32-byte PKCE
     verifier, and sets the cookie `__Host-signin` (below). On the wire the
     verifier is the 43-character base64url, without padding, of those 32
     bytes (RFC 7636 §4.1). The challenge is
     BASE64URL-NOPAD(SHA256(that string)) (§4.2), from x/oauth2's
     `S256ChallengeOption`.
   - It answers `302` to `<auth_workos_base_url>/user_management/authorize`,
     with `Referrer-Policy: no-referrer`. x/oauth2's `AuthCodeURL` builds
     the query: `response_type=code`, `client_id`, `redirect_uri`, `state`,
     `code_challenge` and `code_challenge_method=S256`, plus
     `provider=GoogleOAuth`.
2. WorkOS signs the person in with Google, creating the WorkOS user on
   first sign-in, and redirects to `/auth/web/callback`.
3. The callback, in this order (owner):
   1. Reads the cookie. It gives `Failed(expired, "")` when the cookie is
      missing, over 4 KiB, unopenable, of another layout version, or past
      its expiry, and clears the cookie. The log line names which: missing,
      too large, tampered, old version or expired.
   2. The query must hold exactly one `state`, of 43 characters, equal to
      the cookie's in a constant-time compare. Otherwise:
      `Failed(expired, "")`, and the cookie is left as it is. A return
      that does not prove it belongs to this browser cannot end the
      browser's flow, and nothing below runs.
   3. If the query holds an `error` parameter, an empty one included:
      `Failed(denied, data)`. The log line holds the `error` value only
      when it is 1-64 bytes of `[a-z_]`, else `other`. `error_description` is never read.
   4. The query must hold exactly one `code`, of 1-512 bytes. Otherwise:
      `Failed(expired, data)`, with no WorkOS call.
   5. The exchange limit: at most 4 exchanges in flight and 60 started in
      any 60 s per instance (below). Past either:
      `Failed(unavailable, data)`, with no WorkOS call, logged.
   6. Exchanges `code` with a 5 s deadline. This is a `PostBytes` of this
      body, with the API key as `client_secret`, the headers
      `Content-Type: application/json` and `Accept: application/json`, and
      reading at most 64 KiB:

      ```
      <auth_workos_base_url>/user_management/authenticate
      {"client_id","client_secret","grant_type":"authorization_code","code","code_verifier"}
      ```

      - The answer is decoded into a struct that holds only `user.id`
        (owner). The tokens, the email and the rest of the profile are
        never read, kept or logged.
      - The outcome reads the status first, since `PostBytes` returns the
        status beside an error once the headers arrived. The list is
        closed:
        - a `2xx` with no error and a JSON body holding a non-empty
          `user.id`: step 7.
        - a `4xx` (the code is used, expired or unknown), whatever its
          body or an error reading it: `Failed(expired, data)`.
        - anything else: `Failed(unavailable, data)`. That is a `1xx`,
          `3xx` or `5xx`; a `2xx` whose answer is over 64 KiB, cut off,
          not JSON or without a non-empty `user.id`; and every error with
          no status: `ErrNotSent` (WorkOS refused or unreachable), the 5 s
          deadline, and a failure after connecting.
      - The log line holds the status when there is one and the error's
        class when there is one, a fixed word: `not sent`, `ended`,
        `too large` or `failed`. Never the error's text.
   7. Calls `SignedIn(ctx, Identity{Subject: user.id}, data)` with a
      context that ends 8 s after the callback started, built as
      `context.WithoutCancel(r.Context())` plus that deadline. It keeps
      the page mark and the request's values, and a browser that
      disconnects after WorkOS consumed the code does not cut it off. An error, the
      deadline or a panic is logged as a fixed phrase and handled as
      `Failed(unavailable, data)`. The phrase never holds the app's error
      text (owner). A panic value is logged only when it is a
      `runtime.Error`, as the connector design logs one.
4. **The answer.** Every outcome answers `303`, with
   `Referrer-Policy: no-referrer`, to the path the app returned.
   - **The cookie.** Step 3.1 clears it and step 3.2 keeps it. From step
     3.3 on, every outcome clears it.
   - **`Failed`** gets its own context, which ends 9 s after the callback
     started, built the same way from `r.Context()`, so it keeps the mark. A panic in it is logged as a fixed phrase, its value only when
     it is a `runtime.Error`, and the answer goes to `/`.
   - **The deadlines come from `budget`.** The exchange has 5 s, `SignedIn`'s
     context ends at `budget` − 2 s and `Failed`'s at `budget` − 1 s: 8 s
     and 9 s under `TimeoutMW`'s 10 s (app/app.go:109). The 8 s floor is
     checked in the exported `WebCallback`. An unexported field on the
     service, set only by tests in package `auth`, replaces the
     three derived deadlines after that check (BLD-27's seam).
5. **The return path.** It is kept only when all of these hold:
   - It parses with `net/url` to an empty scheme and host.
   - The raw path holds only bytes `0x21`-`0x7e`.
   - Its percent-decoded form decodes, and holds no byte below `0x20` and
     no `0x7f`. A space is allowed.
   - Both forms start with exactly one `/` and hold no `\`.

   Anything else, a path that fails to decode included, is logged as
   `auth: web sign-in returned an unsafe path` and replaced with `/`.

**At most once** (owner). `SignedIn` runs at most once per WorkOS code,
because WorkOS refuses a used code. Two returns of the same code at once
(a double click or a reload) both reach WorkOS. It accepts one, whose
`SignedIn` runs, and refuses the other, which ends as `expired`. If WorkOS
accepted the code and `SignedIn` then fails, the person is sent to the
`Failed` path and the page's link starts a new flow. `SignedIn` must be
safe to run twice for the same `Subject`; `app/page/CLAUDE.md` says so.

The redirect URI is the origin of `auth_resource` followed by
`/auth/web/callback`. It is registered in WorkOS's Redirects settings for
the app.

**The flow cookie.** It is named `__Host-signin`, with `Path=/`,
`HttpOnly`, `Secure`, `SameSite=Lax` and `Max-Age=600`. `Lax` lets the
browser send it on the top-level redirect back from WorkOS. A second
`Begin` in the same browser replaces it, so only the newest flow can
finish.

- **Contents** (owner). A fixed layout:
  - one version byte, `1`; a cookie with any other version ends as
    `expired`
  - the expiry, 10 minutes after `Begin`, as 8 bytes of Unix seconds
  - the 32 bytes of `state`
  - the 32 bytes of the verifier
  - 2 bytes giving the length of `data`
  - `data` itself, any bytes

  At most 1,099 bytes, so 1,503 sealed and encoded. `data` reaches the app
  byte for byte, UTF-8 or not.
- **Sealing** (owner).
  - AES-256-GCM.
  - The key is HKDF-SHA256 of `auth_web_secret`, with no salt and the info
    string `simplegoapp auth web sign-in v1`, 32 bytes, from the standard
    library: `hkdf.Key(sha256.New, secret, nil, info, 32)` in
    `crypto/hkdf` (designer's call).
  - A fresh 12-byte nonce from `crypto/rand` for every seal, sent before
    the ciphertext.
  - The cookie name as associated data.
  - The value is base64url without padding.
- **Rotation.** Rotating `auth_web_secret` has no grace period: flows
  started in the previous 10 minutes end as `expired`.

**The exchange limit.** A counter of exchanges in flight and the start
times of the last 60 exchanges, under one mutex. A return may start an
exchange when fewer than 4 are in flight and fewer than 60 started in the
past 60 s (a sliding window); checking and recording happen under the
lock. The in-flight count covers the `PostBytes` call only: step 5 takes
it, and a deferred call in the function that makes the exchange releases
it when the exchange returns, on every path, before `SignedIn` or `Failed`
runs. A `SignedIn` or `Failed` that ignores its context holds no slot. A
return refused by either bound does not count as started.

**Local development** (owner). `Secure` cookies work on
`http://localhost` in Chrome and Firefox; Safari needs https.
`app/page/CLAUDE.md` says so. A failed local flow logs why the cookie
failed: missing, too large, tampered, old version or expired.

**Pages.** `this.RenderPage` runs the template into a buffer first, a
writer that fails any write past 1 MiB, which ends the template's run
there (designer's call). Its
`status` must be 200-599 and not 204 or 304, which carry no body; any
other value is a programming error and panics with the page's name, as
`NewPage` does (designer's call). On success it writes that status, these
headers and the body:

- `Content-Type: text/html; charset=utf-8`
- `Content-Security-Policy: default-src 'none'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; form-action 'self'; frame-ancestors 'none'; base-uri 'none'`
- `X-Content-Type-Options: nosniff`
- `Referrer-Policy: no-referrer`
- `Cache-Control: no-store`

A template that fails to run, or a page over 1 MiB, is logged as a fixed
phrase with the template's name, never the error text. It is answered with
`this.Problem` given `apierror`'s 500, so `Problem` logs nothing more and
none of the page is sent. `NewPage` parses at startup, so a template that
does not parse panics with its name.

**Page bodies** (designer's call). `router.go` wraps the body of every
page request, `GET` included, in `http.MaxBytesReader` at 64 KiB before the
controller runs, so `r.FormValue` on a `GET` cannot buffer a large
multipart body. `app/page/CLAUDE.md` says a page reads query values from
`r.URL.Query()`.

**Page forms** (owner). For a page `POST`, `router.go` parses the body
before the controller runs, and the controller reads `r.PostForm`. Each
problem's detail is fixed text, never built from the request (designer's
call):

- A body over 64 KiB: `413` (`apierror.TooLarge`, the connector design),
  detail `request body too large`.
- A non-empty body whose media type is not
  `application/x-www-form-urlencoded`: `415`
  (`apierror.UnsupportedMedia`, pkg/http/apierror/apierror.go:27), detail
  `form body must be application/x-www-form-urlencoded`. A `charset`
  parameter is allowed.
- A non-empty body with no `Content-Type`, or one that does not parse
  (`;;`): `415`, the same detail.
- A `Content-Length` over 64 KiB: `413` before any byte is read.
- A body that does not parse: `400`, detail `malformed form body`.
- An empty body is allowed, whatever its `Content-Type`: a button with no
  fields.

**Routes**

| Route | Registered when | Caller |
|---|---|---|
| `GET`/`POST <path>` of an `app.Page` | the entry exists | anonymous |
| `GET /auth/web/callback` | an `app.WebSignIn` entry exists | anonymous |

- **Public only on an exact match** (owner). A request is public only when
  `mux.Router.Match` matches one of these routes, with its method.
  - A wrong method does not match.
  - A path whose decoded form differs from the route (`/invite/a%2Fb`), a
    dot segment (`/invite/../x`) or a trailing slash does not match, in
    every app: the public check also needs the decoded path to match the
    page's regexp, so an `app.Spec` mount that sets `UseEncodedPath`
    cannot make `/invite/a%2Fb` public. A mount that turns `StrictSlash`
    on stops startup ("Registration mistakes"), so no page or callback
    route answers `/invite/<code>/` or `/auth/web/callback/`.
  - An escaped byte in the fixed text (`/invite%2Fabc`,
    `/auth/web%2Fcallback`) leaves the decoded path equal to one the
    route serves. On the default router `mux` matches the decoded path,
    so the request is the page's or the callback's and is public, as
    `/invite/abc` is. Under a mount that sets `UseEncodedPath` no route
    matches it: `401` without a token, the `404` with one (W11).
  - An unclean path is never public, even one whose dot segment fills a
    variable (`/invite/..`, `/invite/%2E%2E`): `Match` does not clean, so
    alone it would give such a path the page.
  - So each of these gets the auth layer's `401` without a token, an
    invite link with a doubled slash (`//invite/<code>`) included. With a
    token, an unclean one gets the `404` (`Handler()` row).
  - Under a mount that sets `UseEncodedPath`, a page's variables arrive
    escaped (`caf%C3%A9`); a page checks its own inputs (Security).
  - With web sign-in off, `/auth/web/callback` is not a route, so it gets
    `401` without a token.
- **Pages go last.** They are mounted after every other route, so a page
  never takes a path that an earlier route serves, and a page that an
  earlier route would serve for its template text stops startup
  ("Registration mistakes").
- **The logged path.** `Handler()` computes it before the chain and
  stores it with `pagectx.WithLogPath`. It reads `r.URL.Path`, the
  decoded path that `mux.Router.Match` and `publicPathDispatch` read.
  `router.go` never sets `UseEncodedPath`; an `app.Spec` mount may (the
  connector design's A16 does), and the rule holds either way. A page's
  fixed text holds no `%` and only characters the server keeps as sent
  ("Registration mistakes"), so a path whose escaped
  form a page matches starts with that page's fixed prefix once decoded
  too. `router.go`'s
  `logPath(routes []loggedRoute, path string) string`
  gives the logged path, `""` for none. A `loggedRoute` is a page route or the callback,
  in mount order, holding its template, its path regexp (the route's own
  `Route.GetPathRegexp`, compiled once by `mountPages`; an error there is
  a startup panic, since every page route has a path), its fixed prefix
  (`splitTemplate`'s, "Registration mistakes"), and its masked form, the prefix followed by `…`, built once. So
  `logPath` returns stored strings, and on a clean path allocates nothing.
  It never asks which route serves the request, so no route can unmask a
  page path. It reads the path as sent first. When that gets none and the
  path is unclean, it reads the
  form `mux` cleans it to for its `301` redirect, by `mux`'s own three
  steps (`cleanPath`, mux v1.8.1 mux.go:464-479): `/` for an empty path,
  `/` put before a path that lacks one, then `path.Clean`, keeping a
  trailing slash. A path is unclean exactly when those steps change it:
  when it is empty, does not start with `/`, holds `//`, `/./` or `/../`,
  or ends in `/.` or `/..`. An absolute-form request line
  (`GET http://host?code=…`) arrives with an empty path, and `GET *` with
  `*`. `router.go`'s `unclean(p string) bool` decides it with no
  allocation, for `logPath`, the public check and the `404` alike. Either form under a page's prefix masks the request:
  `//invite/<code>` cleans into the prefix, and `/invite/<code>/..`, which
  cleans out of it to `/invite`, is under it as sent. Matching is
  case-sensitive, as `mux`'s is. For each form:
  - A path that matches a listed route's regexp, under any method, gets
    the route's template (`/invite/{code}`, `/auth/web/callback`): the
    first such route in mount order, which is the one the router tries
    first (a static `/invite/new` mounted before `/invite/{code}`).
  - A path that matches none and starts with the fixed prefix of a listed
    route that has a variable gets that prefix followed by `…`, from the
    first such route in mount order. A fixed prefix is the template up to
    and including the last `/` before its first `{` (`/invite/` for
    `/invite/{code}` and for `/invite/x{code}`), so it ends at a segment
    boundary and `/invited/x` is not under `/invite/`. So a mistyped
    invite link keeps its shape but not its code.
  - Anything else gets nothing from that form.
  - A route with no variable never masks a miss.

  A clean path that gets nothing has no logged path, and every site logs
  as today, so a 404 keeps its address (owner). An unclean path that gets
  nothing from either form, in an app with a page or the callback, gets
  its cleaned form as its logged path:
  `//invite/<code>/..` is under the prefix in neither form, and its
  cleaned form, `/invite`, has lost the code. So no site logs or returns
  an unclean path as sent, and the cleaned form holds a code only when it
  lies, clean, outside every prefix, the owner's mistyped-link case.
  Every unclean path gets the `404` with no `Location` (`Handler()` row),
  so its address reaches only the log, in that form. Reading the path as
  sent first is what masks `/invite/../<code>`, whose cleaned form,
  `/<code>`, lies outside every prefix.

  The rule masks by path, not by the route that serves it, so a route the
  app puts at a page's path under another method, or under a templated
  page's fixed prefix, is masked too, static pages included. Beside
  `/invite/{code}`, an `app.Spec` `DELETE /invite/{code}` logs
  `/invite/{code}` and a `GET /invite/a/b` logs `/invite/…`; beside a
  `GET /about` page, an `app.Spec` `POST /about` logs `/about`. Each is a
  request with a logged path, so its problems omit `instance` and
  `Controller`'s five log lines, `Problem`'s included, log an error by
  type only. Such a route loses its
  address and its error text in logs, which is the safe side: no route can
  show a page's capability, in its path or its query.
  `app/page/CLAUDE.md` advises giving each templated page a first segment
  that no API route uses. A page's own first segment never holds a
  variable ("Registration mistakes"), so some path always lies outside
  every page prefix and the owner's 404 ruling keeps its meaning. A page
  at a segment the API uses (`/v1/{id}`) still masks every route under it
  (W13, W22): only the advice stops it, since catching it at startup needs
  the walk Decisions rejects.

**Registration mistakes**, each a startup panic with a named message,
raised in `router.go`. `takePages` raises those it can see in the slice
alone: a page path's form, characters and first segment, the methods, the `llm` and
`decide` fields, the `auth.WebSignInResult` type, two pages with one
template and a second `app.WebSignIn` entry. It reads each template once
with `router.go`'s `splitTemplate(t string) (sample, prefix string, err
error)`, the one parse that the character rule, the clean-template rule,
the first-segment rule and the logged path's fixed prefix share. It counts brace depth as `mux`'s own
parser does: a `{` raises it, a `}` lowers it, and a variable runs from
depth 1 back to 0, so `{x:[0-9]{3}}` is one variable. An unbalanced brace
is an error, the path-form mistake. `sample` is the template with each
variable replaced by one `x`. `prefix` is the template up to and including the last
`/` before its first variable, `""` when it has none. `mountPages` raises the rest,
which need the router, the services or the connector entry:

- a page path not starting with `/`, with an unbalanced brace, or whose
  fixed text holds a character that Go's server does not keep as sent
  (the rule reads `sample`, whose `x`s pass). `net/url` keeps a request
  path's escaped form as sent only when each byte is unreserved
  (`A`–`Z`, `a`–`z`, `0`–`9`, `-`, `.`, `_`, `~`), `/`, `%` or one of
  `! $ & ' ( ) * + , ; = : @ [ ]` (`validEncoded`, net/url/url.go:735-756).
  Those pass, except `%`, which would let a page's escaped and decoded
  forms disagree. A `%`, a space, `" # < > ? \ ^ |`, a backtick,
  a control character or a non-ASCII letter stops startup. Under a mount
  that sets `UseEncodedPath`, a route matches that escaped form, and the
  server escapes each refused character whatever the client sent, so a
  page at `/a|b/{x}`, `/café/{code}` or `/my invites/{code}` would match
  nothing there, and a page at `/my%20invites/{code}` would match only
  the raw form while `logPath` reads the decoded one, so its code would
  be logged. A client that escapes an allowed character (`/a%21b`,
  `/%69nvite/x`) misses such a page under that mount, as it misses any
  route there, and `logPath`, reading the decoded path, still masks it.
  A link the app builds with `net/url` escapes `! ' ( ) * [ ]`, so
  `app/page/CLAUDE.md` says to write the links of a page holding one by
  hand. A page that some app cannot reach is a registration mistake this
  check can see, so it stops startup, and the check runs in every
  app, since `mountPages` cannot read that flag
- a page path whose `sample` is unclean (`//invite/{code}`, `/a/./b`,
  `/a/../b/{x}`, `/a/{x}/.`): every path its route matches would be
  unclean, so the page could never be public, and its prefix
  (`//invite/`) would leave the link meant, `/invite/<code>`, outside
  every prefix and logged raw
- a page path equal to `/health` or to a metadata path (from
  `signIn.PublicPaths()`), compared as text. With sign-in registered, the
  dispatch answers every method on those paths before the router, and
  `/health` is a router route that the page probe also finds. So a
  template that would match one (`/.well-known/{x}`) can never serve it,
  and is allowed
- a page whose own path regexp matches the connector path (the
  `connector` entry's), whatever the page's methods. The connector design
  reserves that path for every method, and its clash probe ran before the
  pages existed. Without this rule, `/api/{x}` beside a connector at
  `/api/mcp` would serve `GET /api/mcp` publicly, a method the connector
  does not take
- while web sign-in is on, any route that would serve `/auth/web/callback`:
  after the pages and before mounting the callback, `mountPages` probes
  `GET /auth/web/callback`, and a match with no `MatchErr` or with
  `ErrMethodMismatch` panics, the connector design's clash rule. So an
  `app.Spec` `GET` or `POST /auth/web/callback`, and a page at
  `/auth/web/{x}` or `/auth/{a}/{b}`, stop startup; a page at `/auth/{x}`
  does not, since it cannot serve that path
- in an app with a page or the callback, `StrictSlash` on the router or
  on any route, subrouters included. Before its first route,
  `mountPages` walks the router (`router.Walk`, which enters subrouters,
  mux v1.8.1 mux.go:375-404) for a route whose `GetPathRegexp` ends in
  `[/]?$`, `mux`'s text for the flag on a path (regexp.go:56-58,
  104-105, 113-114). No template writes that suffix, since fixed text is
  quoted and a variable's group closes with `)`. The framework's own
  routes are walked too: `/health`, made after every mount, and the
  connector's route carry a flag a mount left on, so the flag itself is
  refused, not only routes an app wrote. A route with no path, or with
  an error, is skipped: it has no such redirect. The message names the
  first such route's path regexp in `router.Walk`'s order, which enters
  a subrouter before the routes made after it (`^/health[/]?$` when a
  mount set the flag and made no route, since `/health` is made last),
  and says that `StrictSlash` is refused in an app with a page
  or the callback. Such a route answers its path with the slash
  toggled by a `301` whose `Location` copies the path and the query
  (regexp.go:349-359). Under a page's prefix that copies a capability
  (`/invite/<code>/status/` beside `/invite/{code}`), at a page's path
  under another method it copies the invite link itself, and the page
  probe sees neither, since neither route serves the template text under
  the page's methods
- a page controller with neither `GET` nor `POST`, or with `PUT`, `DELETE`
  or `SOCKET`
- an unexported page-controller field (as for controllers)
- a page controller or `app.WebSignIn` value with a field of type
  `llm.Service`, `llm.ChatService` or `decide.Service`
- an `app.WebSignIn` value that does not implement `auth.WebSignInResult`
- two `app.Page` entries whose paths are the same template once variable
  names are ignored (`/invite/{code}` and `/invite/{id}`): `takePages`
  compares the path regexps `mux` builds for each template on a throwaway
  route (`mux.NewRouter().NewRoute().Path(t).GetPathRegexp()`), in which
  names vanish and patterns stay, so `/a/{x:[0-9]+}` and `/a/{y:[0-9]+}`
  clash and `/a/{x:[0-9]+}` and `/a/{y:[a-z]+}` do not. An error from that
  call (a pattern that does not compile) is the path-form mistake, and its
  message names the page's path and the error
- a page that an earlier route would serve: before mounting each page,
  `mountPages` makes the `router.Match` call the connector design's clash
  check makes, for each of the page's methods, with a request built as
  `&http.Request{Method: m, URL: &url.URL{Path: template, RawPath: raw}}`
  so no template fails to parse. `raw` is the template with each byte
  outside the character rule's allowed set percent-encoded, braces
  included. It decodes to the template and is valid, so `EscapedPath`
  returns it, and a route made under `UseEncodedPath`, which matches
  that form, sees the fixed text's `! ' ( ) * [ ]` as written; with
  `Path` alone `net/url` would escape them and an identical earlier
  route would escape the probe. A match with no `MatchErr` panics. So a page whose path
  and method equal an `app.Spec` or path-pair route stops startup when
  the path is static or its variables have no pattern (`/about`,
  `/invite/{code}` beside `GET /invite/{id}`), and so
  does a `GET /about` page beside an API `GET /{slug}`, or a static
  `/invite/new` page listed after `/invite/{code}`, which the router would
  never reach. The rule differs from the connector design's on purpose: a
  method mismatch is no clash, since a page may share its path with an API
  route of another method (W12). The page and callback probes are two
  short calls in `mountPages`, not a helper shared with the connector
  design's probe, which its §3 builds. The probe is not complete. It
  tests one path, so an earlier route clashes exactly when its regexp
  matches that path: the template's own text on the default router
  (`{code}` where the variable is) and the probe's percent-encoded form
  under a `UseEncodedPath` mount (`%7Bcode%7D`). An earlier route whose
  variable has a pattern therefore clashes when the pattern accepts the
  text it is tested against, and escapes when it rejects it:
  - `.+` and `[^/]+` accept both forms, so `GET /q/{x:.+}` before a page
    at `/q/{x:.+}`, and `GET /invite/{id:[^/]+}` before a page at
    `/invite/{code}`, stop startup on both mounts
  - `[0-9a-f]{32}` rejects both forms, so `GET /invite/{id:[0-9a-f]{32}}`
    before a page at `/invite/{code}` escapes on both mounts
  - `[^?]+` rejects the template text `{x:[^?]+}`, which holds a `?`,
    and accepts its encoded form, so `GET /q/{x:[^?]+}` before a page at
    `/q/{x:[^?]+}` escapes on the default router and stops startup
    under a `UseEncodedPath` mount
  - a pattern that rejects the page's template text escapes even when
    it covers every path the page serves. `[0-9]+` and `[0-9a-z]+`
    reject `{n:[0-9]+}` and its encoded form, so
    `GET /files/{id:[0-9]+}`, or `GET /files/{id:[0-9a-z]+}`, before a
    page at `/files/{n:[0-9]+}` starts on both mounts, and the page is
    never reached

  So the probe stops startup for the mistakes one request can show: a
  static path, an unpatterned variable, and a pattern that accepts the
  probe's text. An earlier route whose pattern rejects that text is a
  stated miss, which startup does not report, and `app/CLAUDE.md`'s
  line "All registration mistakes panic at startup" gains that
  exception beside its `/health` one (Fit with existing features). Each
  class has a W12 or W13 case, a row in tables those tests already
  have, so that the limit stated here stays true when `mux` changes. An
  exact comparison of path regexps was weighed
  and left out: it misses the wider pattern, and it refuses a route
  that a `Headers` or `MatcherFunc` call narrows, which the router
  serves correctly. `app/page/CLAUDE.md` says to give no earlier route (an
  `app.Spec` route, a path-pair route or a page listed first) a
  patterned path that equals or covers a page's, and to test that each
  page's own response comes back without a token, on one path of each
  form its variable takes, among them a path that any earlier route
  can match. That is every earlier route whose path can match a path
  the page serves, one with a variable in an earlier segment included:
  `GET /{kind:[a-z]+}/{id:[0-9]+}` shares no fixed prefix with a page
  at `/invite/{code}` and takes `/invite/123` (W12). One request finds a page hidden
  whole: one behind a token-gated route answers `401`, and one behind an
  earlier page answers with that page's body. A page hidden in part
  passes a one-request test and needs the path in the overlap: beside
  `GET /invite/{id:[0-9a-f]{32}}`, a test of `/invite/abc` reaches the
  page while a 32-hex code answers `401` (W12). Startup reports neither
  kind when the earlier route's pattern rejects the probe's text, the
  stated miss above, and stops for every hiding the probe's request
  shows; an earlier route that takes part of a page's paths is also the
  router's ordinary precedence, which an app may intend.
  After an escape the earlier route serves the paths it matches and the
  page serves the rest, which may be nothing; the logged path masks both
  (W12, W13). The
  earlier route keeps its own rule: an `app.Spec` or path-pair route
  still needs its token, so nothing becomes public, and an earlier page
  is public already and serves the overlap in place of the later page
  (pages at `/a/{x:[0-9]+}` then `/a/{y:[0-9a-z]+}`: `/a/12` reaches the
  first, `/a/ab` the second)
- a page path whose first segment, the text between its first and second
  `/`, holds a `{` (`/{slug}`, `/{kind:[a-z]+}/x`, `/invite-{code}`).
  Such a page's prefix would be `/`: every path would lie under it, so no
  404 would keep its address (goal 6, owner) and every route of the app
  would be masked. `takePages` checks each page's own template: a
  `splitTemplate` prefix of `/` is this mistake. The check reads nothing
  else and is complete. It guards `/` only: a page at
  `/v1/{id}` starts and masks what lies under `/v1/` (W13, W22)
- more than one `app.WebSignIn` entry
- an `app.WebSignIn` entry with no `auth.Service` registered, or with
  `WebSignInOn` false
- `WebSignInOn` true with no `app.WebSignIn` entry

**The exchange limiter** is the only limiter: a sliding 60 s window
under a mutex, with the in-flight count held for the `PostBytes` call
only and released by a deferred call on every path.

## Data model and migrations

None. The flow cookie lives in the browser for 10 minutes.

## Scaling

**Load.** thetraveler, with figures from the owner:
- 10 users and 10 web sign-ins a day.
- Page requests follow sign-ins: about 10 invite and sign-in pages a day,
  100 at 10 times.

| Bound | Value |
|---|---|
| `Begin` data | 1 KiB |
| Flow cookie lifetime and size | 10 minutes; 4 KiB read; 1,503 bytes written at most |
| Callback `code` / `state` | 1-512 bytes / exactly 43 characters |
| Code exchanges per instance | 4 in flight; 60 started in any 60 s |
| Page `POST` body / rendered page | 64 KiB / 1 MiB |

**Hot paths.**
- Every request, in an app with a page or the callback, meets four
  steps:
  - `logPathMW`: `logPath` runs each page route's and the callback's
    regexp, then the prefixes, on the path as sent. Only on a miss does it
    run `unclean`. An unclean path then costs one `path.Clean`, which
    allocates two to three times the path's length (its buffer and the
    string, and a third copy to restore a trailing slash), and a second
    pass, so at most two regexps per route.
  - `publicTimeout`: the public check, run once per request: one
    `unclean` scan, one `mux.Router.Match`, one map lookup and, on a page
    match, one regexp. It stores the answer on the request's context.
  - `publicSkip`: one context read.
  - `uncleanNotFound`: one `unclean` scan.

  The regexps are compiled once by `mountPages` before serving and read
  without a lock. `unclean` allocates nothing, and `logPath` allocates only
  on its second pass (W22). On a short path at ten routes each step costs
  microseconds. Near net/http's 1 MiB header cap they cost tens of
  milliseconds. Measured on a 1 MiB path under `/invite/`, `logPath` took
  about 13 ms and the public check about 38 ms, beside the router's own
  27 ms. The stated load never comes near this.
- A page: the match, a form parse of up to 64 KiB, a render into a
  buffer that stops at 1 MiB, and `publicTimeout`'s `Buffered` buffer
  of the response.
- `Begin`: random bytes, one seal, a redirect. No outbound call.
- The callback: one cookie open, at most one WorkOS call with a 5 s
  deadline, one app call within 8 s.

**Concurrency.** The shared state is the exchange limiter, under its own
lock. `Begin`, the callback and pages are safe to call from many
goroutines.

**Memory.**
- A page's buffer holds at most 1 MiB plus one byte, and
  `publicTimeout`'s `Buffered` holds the page sent. While a value prints, `html/template` also holds
  its escaped copy, built whole before the write: up to about 17 times the
  value's length (a 4 MiB value of `"` peaked about 70 MiB in a probe).
  That copy is bounded only by the page's own data, so
  `app/page/CLAUDE.md` says a page prints no single value over 64 KiB.
- The flow cookie is at most 4 KiB read and 1,503 bytes written.

**What breaks first.** The exchange limit: 60 exchanges started in any
60 s per instance. Its 4 in flight bound WorkOS calls only; a hung
`SignedIn` or `Failed` holds no slot. Someone sending made-up codes can fill it, and real
sign-ins in that minute end as `unavailable` (owner, see "Security").

## Infrastructure and dependencies

**Libraries.** None new to the framework. The cookie key comes from the
standard library's `crypto/hkdf` (Go 1.24 and later; go.mod says
`go 1.25.0`), not `golang.org/x/crypto`, which stays an indirect
requirement (go.mod:121) (designer's call). `Begin` uses
`golang.org/x/oauth2` v0.36.0, already a direct requirement (go.mod:19,
used by pkg/gmail/authorize.go), for the PKCE verifier, the S256
challenge and the authorize URL. The exchange is a `PostBytes`.

**Services.**
| Service | Unit price | Limits |
|---|---|---|
| WorkOS AuthKit with Google | $0 for the first 1,000,000 monthly active users (connector design) | 6,000 requests per 60 s per API key; `/user_management/authenticate` 10 per 60 s per email; 500 writes per 10 s per environment (workos.com/docs/reference/rate-limits, read 2026-11-26) |
| Google OAuth client (owner) | $0 | Published In production with only the `openid`, `email` and `profile` scopes, so it needs no Google verification and has no user cap. In Testing, only up to 100 listed test users could sign in. |

**Monthly cost.** $0. thetraveler's 10 users are 0.001% of WorkOS's
free 1,000,000 monthly active users, and 100 at 10 times are 0.01%.
About 300 sign-ins a month (3,000 at 10 times) are one WorkOS exchange
each, and one instance's ceiling of 60 started a minute is 1% of
WorkOS's 6,000 a minute per key. The Google OAuth client costs nothing.
The host is thetraveler's to price (Hosting).

**Hosting** (owner). The host and its https origin are thetraveler's to
choose and price. The constraint this design sets:
- The callback origin must serve https for the `__Host-` cookie.

**Config keys**, read from the flat map; an app declares the ones it uses.
An empty or zero value of a declared key means its default (owner).

| Key | Required | Default | Meaning |
|---|---|---|---|
| `auth_client_id` | for web sign-in | absent (off) | WorkOS client ID. Not a secret; committed. Web sign-in also needs the connector design's required `auth_provider`, `auth_issuer` and `auth_resource`: the redirect URI is `auth_resource`'s origin plus `/auth/web/callback`, so that origin must be the one that serves the pages and the callback. |
| `auth_api_key` | with `auth_client_id` | none | WorkOS API key. Secret. |
| `auth_web_secret` | with `auth_client_id` | none | At least 32 bytes; seals the flow cookie. Secret. |
| `auth_workos_base_url` | no | `https://api.workos.com` | Test seam. |

**Construction checks.** `auth.NewService` returns one value and panics
naming the key, as in the connector design. The resolver registers only
one-value constructors (app/resolver.go:132-133).

- `auth.NewService` panics on any of these:
  - `auth_client_id` set without `auth_api_key` or without
    `auth_web_secret`
  - an `auth_web_secret` under 32 bytes
  - with `ENV=PRODUCTION`, an `auth_workos_base_url` not starting with
    `https://`

**Secrets.** They reach the app through the connector design's `env:` rule
(its "Fit with existing features", config flattening, shipped in its §1).
A variable set for an `env:`-tagged field replaces the YAML value, and
`config.yml` holds the key empty. The holder is the owner.

| Secret | Issued or made by | To rotate |
|---|---|---|
| `auth_api_key` | WorkOS dashboard, API Keys | Make a new key, change the host's variable, restart, then delete the old key. |
| `auth_web_secret` | `openssl rand -base64 48` | Change the host's variable and restart. Flows started in the last 10 minutes end as `expired`. |
| The Google OAuth client secret | Google Cloud Console; held in the WorkOS dashboard | Add a new secret in Google, enter it in WorkOS, then disable the old one. |

**Switching off** (owner).

| Resource | To switch off | Who | What stays |
|---|---|---|---|
| Web sign-in | Remove `auth_client_id` and the `app.WebSignIn` entry, then deploy. | the developer | The redirect URI in WorkOS and the Google OAuth client, both inert. |
| Google OAuth client | Delete it in Google Cloud Console when the app is retired. | the owner | Nothing. |
| WorkOS environment | As the connector design's "Switching off": delete it from the WorkOS dashboard when the app is retired. | the owner | Nothing. |

**Owner tasks, done in thetraveler's setup.**
- A Google OAuth client in Google Cloud Console with only the `openid`,
  `email` and `profile` scopes, published In production, and entered in
  WorkOS. WorkOS provides test credentials in its staging environment.
- The redirect URI in WorkOS's Redirects settings: `auth_resource`'s
  origin plus `/auth/web/callback`, with the pages served from that same
  origin. The client ID, the API key and `auth_issuer`'s AuthKit domain
  all come from the same WorkOS environment.

## Security

**Callers.** Pages and `/auth/web/callback` are anonymous. Everything else
keeps the connector design's rules.

**Web sign-in.**
- **Login CSRF, both ways.**
  - Only a click on the app's own page can start a flow (`Sec-Fetch-Site:
    same-origin`, with `Sec-Fetch-Mode: navigate`, `Sec-Fetch-Dest:
    document` and `Sec-Fetch-User: ?1`). So neither another site nor an
    image, a stylesheet's `url()` or a meta refresh on the app's own pages
    can send a person into a sign-in with data it chose, even when Google
    and WorkOS finish it without a screen.
  - The flow cookie ties a return to the browser that started it. `state`
    must match before anything else is read, and the cookie is `HttpOnly`
    and sealed. So a return can't be finished, or ended as `denied`, from a
    browser that didn't start it.
  - A return with a wrong `state` leaves the cookie alone, so a forged
    return cannot end a real flow.
- **Code interception.** PKCE, and the API key on the exchange.
- **Replay.** The server keeps no record of used flows. A client that
  keeps the old cookie and replays the return reaches WorkOS, which refuses
  the used code: `expired`. So replay protection rests on WorkOS's
  single-use codes.
- **The anonymous exchange.** A same-origin start needs a person's click,
  but a script can still send its own requests with any headers. Each
  return with a made-up code costs one WorkOS call.
  - The exchange limit (4 in flight, 60 a minute per instance) keeps an
    instance far under WorkOS's 6,000 requests a minute per key.
  - The accepted exposure (owner): someone doing this can fill the 60 a
    minute, and real sign-ins in that minute end as `unavailable`.
- **Open redirect.** The return path comes from the app and must pass the
  path rule above. The rule catches a tab, CR or LF that a browser strips,
  a percent-encoded `/` or `\`, and a path that does not decode.
- **The cookie.** AES-256-GCM with a fresh nonce for every seal, and the
  cookie name bound in as associated data.
- **Referrer leaks.** The callback URL holds the code, so `Begin`'s
  redirect, the callback's redirect and every page send
  `Referrer-Policy: no-referrer`.
- **What is trusted.** The `Identity` comes from WorkOS's response over
  TLS, never from the browser.
- **What is never shown.** None of these reaches a response or a log line:
  - the API key and the code
  - `error_description`
  - the WorkOS tokens and profile
  - the app's `SignedIn` error text
  - the cookie's contents

  A WorkOS failure is logged by its status and a fixed class word only.
- **Input bounds.** `code`, `state`, `error`, the cookie and page bodies
  are bounded as in "Scaling".

**Pages.**
- `html/template` escapes every value.
- The policy allows no script, no framing and no third-party loads.
- A page decides for itself what it shows an anonymous visitor. It never
  holds `llm.Service`, `Chat` or `Decide`, and a page request's context
  makes `Complete`, `Chat` and `Decide` refuse (see "Pages").
- A capability in a page path holds at least 128 random bits. It never
  reaches a log line, which writes the logged path, or a problem, which
  omits `instance` on such a request. `Controller`'s five log lines log a
  page's errors by type only, and `Recover` logs a page's panic value only when it is a
  `runtime.Error`. The one exposure left: a mistyped link outside every
  page prefix (`/invited/<code>`, `/INVITE/<code>`) logs its raw path,
  since 404s keep their address (owner). In an app with a page or the
  callback, the router sends no redirect. An unclean path
  (`//invite/<code>`, `//auth/web/callback?code=…`, an absolute-form
  `GET http://host?code=…`) gets a `404` with no `Location`, since
  `mux`'s cleaning `301` would copy the capability, and the query, into
  `Location`. `StrictSlash` on the router or on any route stops startup,
  since its `301` copies the path and the query a token holder sent, and
  under a page's prefix that path holds a capability
  (`/invite/<code>/status/?x=1`) that the design masks everywhere else
  (W13, designer's call). The walk that finds it sees every route the
  router holds, subrouters and the framework's own routes included. What
  a handler the app writes sends is the app's, as for any handler that
  calls `http.Redirect` or writes `r.URL.Path` into a body. A router the
  app builds and hides inside one (`http.StripPrefix("/x", r2)`) is that
  handler: out of the walk's sight, as of the page probe's, and reached
  only by a token holder, since a route that wins the match before a page
  is never public. Such a router also cleans the path it is handed, and
  `http.StripPrefix` can hand it one with no leading `/`, so it may send
  its own cleaning `301` (`POST /invite/<code>` to `/<code>`).
  `app/page/CLAUDE.md` says such a handler, under a page's prefix, never
  echoes its path in a redirect, a body or a log line, sets no
  `StrictSlash` on a router it builds, and strips a prefix so the
  leading `/` stays (`StripPrefix("/invite", r2)`). The redirects
  the framework sends are the flow's own: `Begin`'s to WorkOS and the
  callback's to the app's return path (Open redirect).
- **Page inputs.** Pages are out of contract, so no schema bounds them.
  `app/page/CLAUDE.md` says a page checks each path variable, query value
  and form field for length and format before use, and shows its own
  not-found screen for a bad one; a capability variable is checked for its
  exact length and alphabet first (designer's call). net/http's 1 MiB
  header cap bounds the path itself.

**Where data goes** (owner).

| Data | Sent to | Kept by |
|---|---|---|
| Sign-in | WorkOS | the user's email and profile (connector design); this server reads only the user ID |

**Logs.**
- Web sign-in: outcome, reason and, on a WorkOS failure, the status and
  the error's class word (`not sent`, `ended`, `too large` or `failed`).
- Every request: the logged path, not the raw path, where a page route or
  the callback is involved.
- Never logged: template error text, codes, cookies, tokens,
  `error_description`, the WorkOS profile, the app's `SignedIn` error text,
  page capabilities or keys.

**Rate limiting.** None per caller (non-goal). The exchange limit is per
instance.

## Failure and rollback

| Failure | Behaviour |
|---|---|
| A sign-in start from another site, a typed address, a request that is not a click, or an old browser | `ErrCrossSite`; the page shows its link again. |
| WorkOS down or slow during the exchange | `Failed(unavailable, data)` after at most 5 s; the app's page offers its link again. |
| The exchange limit is reached | `Failed(unavailable, data)` at once. |
| The person cancels at Google | `Failed(denied, data)`. |
| Cookie missing, too large, tampered, of an old version or expired | `Failed(expired, "")`, cookie cleared. |
| `state` wrong | `Failed(expired, "")`, cookie kept. |
| A replayed or used code, or a second return of the same code at once | WorkOS answers `4xx`: `Failed(expired, data)`. |
| `SignedIn` errors, panics or runs past 8 s | Logged as a fixed phrase; `Failed(unavailable, data)`. |
| `SignedIn` or `Failed` ignores its context past 10 s | `publicTimeout`'s cut answers `504` problem+json, whatever the request's `Upgrade` header, and the cookie is kept; the person uses the link again. |
| A page request reaches a paid call through a domain service: `Complete` (W29), or `Chat`, `Decide`, `FindPlace` or `Days` in their own designs | `ErrFromPage`, before anything is sent. G1 runs this row with W24's test domain service. |
| A bad release | An app goes back to the previous tag. Nothing is stored, so there is nothing to undo. |

## How we'll know it works

All tests run in `go test ./... -count=1 -race`. None needs WorkOS, Google
or a network. WorkOS is a fake server reached through the base-URL seam.

Tests replace these unexported fields:
- the clock and randomness in `pkg/auth`, and its unexported override of
  the three callback deadlines, set after `WebCallback`'s 8 s check (200
  ms, 300 ms and 400 ms), used only by tests in package `auth`, since Go
  does not let package `app` set it
- the transport and dialer in `pkghttp`, and `PostBytes`'s 10 s default
  for a `ctx` with no deadline (100 ms in tests), and `GetBytes`'s fixed
  10 s client timeout (100 ms in tests). `PostBytes`'s client is
  unexported. In production its transport is unset, so net/http's
  `http.DefaultTransport`, the one `GetBytes` uses. Each W28 case names
  the transport it sets: a clone of an `httptest` server's, a clone of
  `http.DefaultTransport` (which trusts no test certificate), or a clone
  with its `DialContext` replaced. The one other type is W28's stub
  `RoundTripper`, which shows that a transport firing neither hook gives
  plain errors
- `app`'s `timeoutBudget` package variable, as `newLogger` is: a test
  that replaces it sets it before `NewApp`, which copies it once, restores
  it with `t.Cleanup`, and does not run in parallel
Every bound is tested on both sides: at the limit, accepted, and one past
it, refused (owner). Every declared-but-empty config key is tested to give
its default.

**Web sign-in** (package `auth`, and end to end in `app/` with a page and
an `app.WebSignIn` value defined in the test)

- W1. `Begin` with `Sec-Fetch-Site: same-origin`, `Sec-Fetch-Mode:
  navigate`, `Sec-Fetch-Dest: document` and `Sec-Fetch-User: ?1` answers
  `302` to
  `<base>/user_management/authorize` with every parameter listed under
  "Web sign-in flow", `provider=GoogleOAuth` included, and
  `Referrer-Policy: no-referrer`. It sets `__Host-signin` with `Path=/`,
  `HttpOnly`, `Secure`, `SameSite=Lax` and `Max-Age=600`. With the
  randomness replaced to give RFC 7636 Appendix B's verifier
  `dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk`, the `code_challenge` is
  exactly `E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM`.
- W2. A full return: the fake WorkOS receives JSON with the client ID, the
  API key as `client_secret`, `grant_type`, the code and the PKCE verifier,
  with `Content-Type: application/json` and `Accept: application/json`.
  It checks the verifier against the authorize request's challenge, and
  answers `400` on a mismatch.
  `SignedIn` gets `Identity{Subject: "user_01TEST"}` and the data. The
  answer is `303` to the returned path, with `Referrer-Policy:
  no-referrer`, and the cookie is cleared. A cookie sealed with a different
  verifier gives `Failed(expired, data)`.
- W3. A `state` that differs from the cookie's, the cookie's `state` plus
  one character, its first 42 characters, a missing `state` and two
  `state` values, each sent three times: with the flow's valid `code`,
  with no `code`, and with a 513-byte `code`. Each gives
  `Failed(expired, "")`, with the cookie kept and no WorkOS request.
- W4. Each of these gives `Failed(expired, "")`, with the cookie cleared,
  no WorkOS request, and the log line's reason:
  - no cookie: missing
  - a cookie of 4 KiB plus one byte: too large; exactly 4 KiB is read and
    gives tampered
  - a cookie with one byte changed, or sealed with another name as
    associated data: tampered
  - a cookie of layout version 2: old version
  - a cookie 10 minutes and 1 s old on the test clock: expired; 10 minutes
    exactly still opens
- W5. `error=access_denied` with the right `state`: `Failed(denied, data)`,
  cookie cleared, and the log holds `access_denied`. An `error` of
  64 bytes of `[a-z_]` logs the value; one of `<marker>` or of 65 bytes
  logs `other`; an empty `error=` gives `Failed(denied, data)` and logs
  `other`. `error=access_denied`, and an empty `error=`, each beside a
  valid 1-byte `code`: `Failed(denied, data)`. With a wrong `state`:
  `Failed(expired, "")`, cookie kept. None makes a WorkOS request.
- W6. Each of these gives `Failed(unavailable, data)`, with the cookie
  cleared:
  - the fake WorkOS answers `500`: the log line holds `500`
  - it never answers; the hang ends within the deadline plus 100 ms, and
    the log line holds `ended`
  - it answers `200` with `not json`, with no `user`, or with `"id": ""`
  - it answers 64 KiB plus one byte, and the log line holds `200` and
    `too large`; exactly 64 KiB is decoded
  - it sends `200` headers, then a body that stalls past the exchange
    deadline: the log line holds `200` and `ended`
  - it is closed before the return, so the connection is refused:
    `SignedIn` is not called, and the log line holds `not sent` and no
    error text
  - it reads the exchange body and closes the connection without
    answering: the same outcome, with `failed` in the log line
  - it answers `302` with a `Location`: unfollowed, the same outcome

  Status first, in package `auth` with the replaced deadlines: a `400`
  with 64 KiB plus one byte gives `Failed(expired, data)`, the log line
  holding `400` and `too large`; `400` headers then a body that stalls past
  the exchange deadline give `Failed(expired, data)`, with `400` and
  `ended`.

  Codes:
  - Of 1 byte and of 512 bytes: each reaches WorkOS.
  - Missing, empty, of 513 bytes, or repeated: `Failed(expired, data)`,
    with no request.
- W7. The same return twice, against a fake WorkOS whose codes are
  single-use:
  - Through a cookie jar, the second finds no cookie: `Failed(expired, "")`,
    with no WorkOS request.
  - With the original cookie re-sent, the fake answers `400`:
    `Failed(expired, data)`, with two WorkOS requests in all.
- W8. The return path rule:
  - Replaced by `/`, with the log line: `https://evil.example/`,
    `//evil.example`, `\\evil`, `x`, `/\t/evil.example`, `/\r\n/evil`,
    `/%09/evil.example`, `/%2F/evil.example`, `/%5Cevil`, `/%zz`, `/%7F`
    and `/a b`.
  - Kept: `/trips/abc?x=1`, `/invite/a%20b` and `/~`.
- W9. `Begin` data:
  - 1,024 bytes, all `<`, round-trip into `SignedIn` exactly. So does
    1,024 bytes of invalid UTF-8, and the cookie stays under 1,504 bytes.
  - 1,025 bytes: `ErrDataTooLarge`, no cookie and no redirect.
  - With web sign-in off: `ErrWebSignInOff`.
- W10. Startup panics, by message:
  - `auth_client_id` without `auth_api_key`, and without `auth_web_secret`
  - an `auth_web_secret` of 31 bytes; 32 bytes starts
  - with `ENV=PRODUCTION`, an `http://` `auth_workos_base_url`; a declared
    but empty one uses the default
- W11. Public routing, with sign-in registered and no token:
  - Answering `200`: a page's `GET`, an empty `POST` and a form `POST`.
  - Reached: `/auth/web/callback`.
  - Answering `401`: an `app.Spec` route, `PUT` and `HEAD` on a page path,
    `POST` and `HEAD` on `/auth/web/callback` (with no WorkOS request),
    `/invite/a%2Fb`, `/invite/../x`, `/invite/abc/`, `/invite/..`,
    `/invite/.` and `/invite/%2E%2E`. With a token, the last three get the
    `404`, with no `Location` and no `instance`, logged `/invite/{code}`.
  - Under an `app.Spec` mount that sets `UseEncodedPath`, as A16's does:
    `/invite/a%2Fb` still answers `401`, `/invite/abc` reaches the page,
    and a page at `/a!b/{x}` answers `/a!b/x` sent bare.
  - An escaped slash in the fixed text, without a token. On the default
    router `GET /invite%2Fabc` reaches the page and
    `GET /auth/web%2Fcallback?code=<marker>&state=<marker>` reaches the
    callback. Under the `UseEncodedPath` mount each answers `401`, and
    the `404` with a token, with no marker in a log line or response.
  - With a token, `/invite/abc/` gets the `404`, with no `Location`,
    logged `/invite/…`.
    `GET /auth/web/callback/?code=<marker>&state=<marker>` answers `401`
    without a token and the `404` with one, with no `Location` and no
    marker in a log line or response, in an app with a page and in one
    with an `app.WebSignIn` entry and no page.
  - With web sign-in off and no `app.WebSignIn` entry,
    `/auth/web/callback` answers `401`.
  - With no `auth.Service` and a `SetAuthMiddleware` hook that refuses
    everything, a page's `GET` answers `200` and an `app.Spec` route the
    hook's refusal.
- W12. Page paths:
  - A page at `/invite/{code}`: `/invite/abc` is public, and
    `/invite/abc/x` and `/invite/` answer `401` without a token.
  - A static page at `GET /about` with an `app.Spec` route at
    `POST /about` listed after it: `GET /about` without a token reaches
    the page, and `POST /about` without one answers `401` and with one
    reaches the spec handler.
  - A page at `/invite/{code}` with the connector at `/mcp`: `/mcp`
    reaches the connector, and `/invite/abc` the page.
  - Pages go last: beside a page at `/invite/{code}`, an `app.Spec` mount
    adds a route matched by a `MatcherFunc` that requires the header
    `X-Test: 1`. `GET /invite/abc` with that header and no token answers
    `401`, and with a token reaches the spec handler; without the header
    it reaches the page. Mounted first, the page would serve both.
  - Beside a page at `/invite/{code}`, an `app.Spec`
    `GET /invite/{id:[0-9a-f]{32}}`: `GET /invite/<32 hex>` without a token
    answers `401`, since the earlier route wins the match and is not
    public, and `GET /invite/abc` reaches the page. Both show
    `/invite/{code}`.
  - Pages at `/a/{x:[0-9]+}` then `/a/{y:[0-9a-z]+}` start without a
    panic: `GET /a/12` without a token reaches the first page and
    `GET /a/ab` the second. Listed the other way, `/a/{y:[0-9a-z]+}`
    then `/a/{x:[0-9]+}`, they start too, `GET /a/12` and `GET /a/ab`
    without a token both answer with the first page's body, and the
    second is never reached.
  - Beside a page at `/files/{n:[0-9]+}`, an `app.Spec`
    `GET /files/{id:[0-9]+}`: the app starts, `GET /files/12` without a
    token answers `401` and with one reaches the spec handler, and the
    page is never reached.
  - Beside a page at `/invite/{code}`, an `app.Spec`
    `GET /{kind:[a-z]+}/{id:[0-9]+}`: the app starts,
    `GET /invite/123` without a token answers `401`, and
    `GET /invite/abc` reaches the page. Both show `/invite/{code}`.
- W13. Each registration mistake under "Registration mistakes" panics with
  its message. The cases include:
  - page controllers with `PUT`, `DELETE` and `SOCKET` methods
  - a page controller with an `llm.Service` field
  - the field matcher on its three (package path, type name) pairs, as
    text: `llm.Service`, `llm.ChatService` and `decide.Service` are
    refused, and a type named `Service` in another package is not. The
    end-to-end `llm.ChatService` and `decide.Service` refusals are each
    added by whichever PR merges second: §2, or the PR that adds the type.
  - an `app.WebSignIn` value with an `llm.Service` field
  - a test that `package app`'s imports include neither `pkg/llm` nor
    `pkg/decide` (`go list -deps`)
  - two pages at `/invite/{code}` and `/invite/{id}`, and a page at
    `GET /orders` beside an `app.Spec` `GET /orders`
  - pages at `/{slug}`, `/{kind:[a-z]+}/x` and `/invite-{code}`
  - a page at `/health`; a `GET` page at the connector path; with sign-in
    registered, a page at a metadata path; and with web sign-in on, an
    `app.Spec` `GET /auth/web/callback`, a path pair
    `POST /auth/web/callback`, and pages at `/auth/web/{x}` and
    `/auth/{a}/{b}`
  - a `GET` and `POST` page at `/about` beside an `app.Spec`
    `POST /about`, which only the `POST` probe finds
  - a page at `/api/{x}` beside a connector at `/api/mcp`
  - pages at `/my%20invites/{code}`, `/my invites/{code}`,
    `/café/{code}`, `/a|b/{x}`, `/a^b`, `/a"b/{x}`, `/a?b/{x}`,
    `/a#b/{x}`, `/a<b>/{x}` and `/a\b/{x}`, pages with a backtick, a tab
    and a 0x7f byte in their fixed text, and a page at `/a/{x` (an
    unbalanced brace)
  - pages at `//invite/{code}`, `/a/./b`, `/a/../b/{x}` and `/a/{x}/.`
  - an `app.Spec` mount that sets `StrictSlash(true)` and adds
    `GET /invite/{id}/`, beside a page at `/invite/{code}`
  - beside a page at `/invite/{code}`, an `app.Spec` mount that sets
    `StrictSlash(true)` and adds `GET /invite/{id}/status`, one that adds
    `POST /invite/{id}/`, one that adds `GET /orders/`, and one that adds
    `GET /x/` on a `PathPrefix("/s").Subrouter()` whose own flag it sets,
    each message naming that route's path regexp; a mount that sets
    `StrictSlash(true)` and adds no route, whose message names
    `^/health[/]?$`, with and without a connector entry; and the
    `GET /orders/` mount in an app with an `app.WebSignIn` entry and no
    page
  - pages at `/a/{x:[0-9]+}` and `/a/{y:[0-9]+}`
  - on the default router and under a `UseEncodedPath` mount alike, a
    page at `/q/{x:.+}` beside an `app.Spec` `GET /q/{x:.+}`, and a page
    at `/invite/{code}` beside an `app.Spec` `GET /invite/{id:[^/]+}`,
    whose patterns accept the text the probe sends
  - under an `app.Spec` mount that sets `UseEncodedPath`, a page at
    `/a!b/{x}` beside that mount's `GET /a!b/{id}`, and a page at
    `/x[1]/{x}` beside its `GET /x[1]/{id}`, and a page at
    `/q/{x:[^?]+}` beside its `GET /q/{x:[^?]+}`, whose pattern accepts
    the probe's percent-encoded form
  - a `GET /about` page beside an `app.Spec` `GET /{slug}` mounted on
    `PathPrefix("/").Subrouter()`, as the connector design's A16 does, and
    a static `/invite/new` page listed after a page at `/invite/{code}`
  - none of these panics: a page at `/invite/{code}` beside an `app.Spec`
    `DELETE /invite/{code}`, a route `DELETE /{kind}/{id}`, a route
    `GET /invites/{id}` and the generated routes under `/v1`; a static
    `/invite/new` page listed before it; a static page at `/invite`; a
    page at `/invite/{code}/done`; with web sign-in on, a page at
    `/auth/{x}`; with sign-in registered, a page at `/.well-known/{x}`; a
    page at `/n/{x:[0-9]{3}}/b`, whose pattern nests braces; a page at
    `/A_b~c/{x}`; pages at `/a-b/{x}`, `/a@b/{x}`, `/a+b/{x}`,
    `/$&,:;=/{x}`, `/a!b` and `/'()*[]/{x}`;
    pages at `/a/{x}/b` and `/a..b/{x}`; a page at
    `/invite/{code}` beside an `app.Spec`
    `GET /invite/{id:[0-9a-f]{32}}`, the probe's stated miss, on the
    default router and under a `UseEncodedPath` mount; a page at
    `/v1/{id}` beside the generated routes; pages at `/a/{x:[0-9]+}` and
    `/a/{y:[a-z]+}`; pages at `/a/{x:[0-9]+}` and `/a/{y:[0-9a-z]+}`,
    which overlap without being equal (a stated miss), in either
    order, on the default router and under a `UseEncodedPath` mount; a
    page at
    `/files/{n:[0-9]+}` beside an `app.Spec` `GET /files/{id:[0-9]+}`,
    and that page beside `GET /files/{id:[0-9a-z]+}`, on the default
    router and under a `UseEncodedPath` mount (stated misses); pages at `/p/{x:[0-9%]+}` and `/s/{x:[a-z ]+}`, which
    the stated request form probes without a parse panic; and a page at
    `/q/{x:[^?]+}` beside an `app.Spec` `GET /q/{x:[^?]+}`, which that form
    leaves unclashed on the default router (the stated miss; the same pair
    under a `UseEncodedPath` mount is a panic case above); and, in an app with no page and
    no callback, a mount that sets `StrictSlash(true)` and adds
    `GET /orders/`, whose route still redirects `/orders`
- W14. The fake WorkOS returns user `id` `user_01TEST`; `SignedIn` receives
  that exact string as `Subject`.
- W15. `RenderPage`:
  - It sends the five headers exactly, with the given status: 200, 404,
    410 and 599 each come back as sent.
  - A status of 0, 99, 199, 204, 304 and 600 panics with the page's name, and
    no body is sent.
  - A value of `<script>alert(1)</script>` is rendered escaped.
  - 200 pairs of concurrent calls on one package-level `*Page`, under
    `-race`, each with its own value: each body holds only its own value.
  - A template that does not parse panics at `NewPage` with its name.
  - A template that fails while running, and a page of 1 MiB plus one byte,
    give the `500` problem. The log line holds the template's name and the
    fixed phrase, and no error text. None of the page's text is in the
    response. A page of exactly 1 MiB is sent.
  - A template whose output would pass 10 MiB, through a template func
    that counts its calls: the `500` problem, and the count shows the run
    stopped once 1 MiB plus one byte was written.
- W16. End to end in `app/`, the `Subject` that `SignedIn` received from
  the fake WorkOS's `user_01TEST` equals `auth.FromContext`'s `Subject` on
  an `app.Spec` route called with an `authtest` token whose `sub` is
  `user_01TEST`.
- W17. Two `Begin` calls in one cookie jar:
  - The first flow's return fails the `state` compare:
    `Failed(expired, "")`, the cookie kept and no WorkOS request.
  - The second's then succeeds.
- W18. The callback's deadlines:
  - In package `auth`: `WebCallback` with a budget of 10 s derives 5 s, 8 s
    and 9 s; a budget of exactly 8 s builds and derives 5 s, 6 s and 7 s;
    and a budget of 7 s panics.
  - In package `app`: with `timeoutBudget` set to 9 s before `NewApp`,
    `Handler()` gives `TimeoutMW` 9 s and `mountPages` passes
    `WebCallback` 9 s, so the callback derives 5 s, 7 s and 8 s; setting
    the variable to 20 s after `NewApp` changes neither. That
    `publicTimeout` cuts a page at the budget `NewApp` copied is the
    100 ms page case below.
  - A `SignedIn` that waits on its context: `303` via
    `Failed(unavailable, data)` within the deadline plus 100 ms.
  - A `SignedIn` that panics: `303` via `Failed(unavailable, data)`, the
    cookie cleared, and the panic logged as the fixed phrase.
  - A `SignedIn` that returns an error: `Failed(unavailable, data)`, with
    `SignedIn` called once and one WorkOS request.
  - A `Failed` that panics with a marker in its value: `303` to `/`, the
    cookie cleared, and the fixed phrase logged without the marker.
  - A `Failed` that waits on its context: `303` to its path within its
    deadline plus 100 ms, on the replaced deadlines.
  - In package `auth`, the callback built with a 10 s budget, the auth
    override set to 200, 300 and 400 ms, and wrapped in `pkghttp.TimeoutMW`
    of 500 ms: a `SignedIn` that ignores its context gives `504`, the
    cookie kept and `SignedIn` called once; a `Failed` that ignores its
    context gives `504`, the cookie kept and `Failed` called once.
  - Four returns whose `SignedIn` ignores its context, each past its
    exchange, then a fifth return: the fifth still reaches the fake
    WorkOS.
  - Four returns whose fake WorkOS answers `500` and whose `Failed`
    ignores its context, then a fifth return: the fifth still reaches the
    fake WorkOS.
  - In package `app`, with `timeoutBudget` set to 100 ms before `NewApp`,
    a page whose `GET` outlasts the budget answers `504` before it
    returns with no `Upgrade` header, with `Upgrade: websocket` and with
    `Upgrade: WebSocket`. With `timeoutBudget` set to 8 s, the callback
    with a `SignedIn` that ignores its context and `Upgrade: websocket`
    set answers `504`. In an app with a page, an `app.Spec` route and a
    path pair's `SOCKET` route see a deadline about 10 s ahead without
    the header and none with `Upgrade: websocket`: `TimeoutMW` passes
    them on uncut, as on main.
- W19. The exchange limit, against a fake WorkOS that hangs:
  - 4 concurrent returns make 4 WorkOS requests, and a fifth is
    `Failed(unavailable, data)` at once.
  - After the four reach their deadline, a sixth makes a request.
  - 60 returns in one test-clock minute make 60 requests and the 61st none.
    After the clock moves 60 s past the first start, the 61st makes one.
  - With 4 exchanges hung, a return with a 513-byte `code` gives
    `Failed(expired, data)`.
  - 60 returns with a 513-byte `code` in one test-clock minute each give
    `Failed(expired, data)` with no request; a valid return then reaches
    the fake WorkOS.
- W20. Page forms:
  - A 64 KiB form reaches the controller in `r.PostForm`.
  - 64 KiB plus one byte gives `413` with detail `request body too large`.
  - `application/x-www-form-urlencoded; charset=UTF-8` is accepted.
  - A JSON or multipart body gives `415` with the fixed detail, whatever
    the request's media type.
  - A malformed form gives `400` with detail `malformed form body`.
  - A non-empty body with no `Content-Type`, and one with `Content-Type:
    ;;`, give `415` with the fixed detail.
  - An empty body with `Content-Type: application/json` reaches the
    controller.
  - A `Content-Length` of 64 KiB plus one with no body sent gives `413`.
  - A page `GET` whose handler calls `r.FormValue`, sent a 1 MiB multipart
    body, reads at most 64 KiB plus one byte.
  - No form value appears in a log line or a detail.
- W21. Two seals of the same contents differ, and each holds a 12-byte
  nonce. 400 concurrent `Begin` calls under `-race` give cookies with 400
  distinct nonces, each opening to its own `state`.
- W22. The logged path, with a page at `/invite/{code}` and a marker as `{code}`
  and in a query value. No log line and no problem `instance` holds the
  marker in any of these:
  - a matching `GET`, a `HEAD` and a `PUT` (each shows `/invite/{code}`)
  - a template failure, a page that passes a plain error to
    `this.Problem`, and a page handler that panics with the marker in its
    value (the `500` has no `instance`, and `Recover`'s line,
    `panic recovered`, holds the stack and `request_id`, not the value),
    sent without and with `Upgrade: websocket`
  - a `POST` of 64 KiB plus one byte (the `413`, which has no `instance`)
  - `/invite/<marker>/`, which matches no route and shows `/invite/…`

  Also:
  - An unmatched `/nope/<marker>` shows its raw path, so a 404 keeps its
    address. A page at `/` masks nothing.
  - The plain error passed to `this.Problem` carries the marker, and
    `Problem`'s line holds the error's type only.
  - `Controller`'s five lines on a request with a logged path. Each holds
    only its message, `path` and `err_type`, and `Problem`'s
    `request_id` too, with no marker; each control run, with no logged
    path, keeps main's keys. Beside the page, an `app.Spec` mount adds:
    - `GET /invite/a/b`, whose handler calls `ParseParams` for an
      integer `n`: `?n=<marker>` gives `parsing query params` with
      `path` `/invite/…`. Control: the same handler at `/orders/a/b`
      logs `err`, `params` and `path`.
    - `POST /invite/a/b`, whose handler calls `ParseBody`: the body
      `{"n":"<marker>"`, cut short, gives `parsing payload` with `path`
      `/invite/…`. Control: `/orders/a/b` logs `err`, `body` and `path`.
    - `DELETE /invite/{code}`, whose handler passes a plain error holding
      the marker to `Problem`: `DELETE /invite/<marker>?q=<marker>` gives
      `unhandled error` with `path` `/invite/{code}`. Control:
      `GET /invites/<marker>` logs `err`, `path` and `request_id`.
    - `GET /invite/<marker>/ws?q=<marker>`, whose handler calls
      `Upgrade` on a request with no handshake headers: `upgrading to
      socket` with `path` `/invite/…`. Control: the same handler at
      `/orders/ws` logs `error` and `path`.
    - `GET /invite/<marker>/enc?q=<marker>`, whose handler calls
      `Respond` with a value whose `MarshalJSON` fails with the marker in
      its text: `encoding response` with `path` `/invite/…`. Control:
      `/orders/enc` logs `err` and `path`.

    In package `http`, `Upgrade`, `ParseBody`, `Respond` and `Problem`
    are also called directly on `POST /invite/<marker>?q=1`, with the
    logged path `/invite/{code}` set and without it, and `ParseParams`
    and `ParseBody` on `/invite/a/b` with the marker in the query and the
    body, with `/invite/…` set, and on `/orders` without it.
  - The callback's request line reads `/auth/web/callback`, and its `504`
    has no `instance`.
  - On a non-page route with a query, `Controller`'s lines keep
    `RequestURI` and the request log keeps `r.URL.Path`.
  - Beside the page, API routes `GET /orders` and `GET /v1/orders/{id}`
    mounted on `PathPrefix("/").Subrouter()`, as the connector design's
    A16 does: a plain error from each gives a problem holding `instance`,
    a `Problem` line holding the error text and `RequestURI`, and a
    request log holding `r.URL.Path`; `PUT /orders` logs `/orders`.
    `GET`, `POST`, `HEAD` and `PUT` on `/invite/<marker>` show
    `/invite/{code}`, and `/invite/<marker>/x` shows `/invite/…`. A route
    matched by a `MatcherFunc` alone that serves `/invite/<marker>/x`
    shows `/invite/…` too.
  - With sign-in on, `GET` and `POST` on a metadata path log their own
    path, and the `POST`'s `405` keeps `instance`.
  - `GET /%69nvite/<marker>`, `GET /invite%2F<marker>` and
    `PUT /invite%2F<marker>` show `/invite/{code}` with no `instance`;
    `/invite/<marker>%2Fx` shows `/invite/…`.
  - `//invite/<marker>`, `/x/../invite/<marker>` and `/./invite/<marker>`
    show `/invite/{code}`, on the `401` without a token and, with one, on
    the `404` that replaces the router's `301`, with no `Location` and no
    `instance`.
  - `/invite/<marker>/..`, `/invite/<marker>/../../orders` and
    `/invite/<marker>%2F..` show `/invite/…`, on the `401` and the `404`,
    with no `instance` and no `Location`. `/invite/<marker>/../x` shows
    `/invite/…` too, read as sent first.
  - `//invite/<marker>/..`, `//invite/<marker>%2F..` and
    `//invite/<marker>/../../orders` show their cleaned forms, `/invite`
    and `/orders`, with no `instance` on the `401`. With a token they get
    the `404`, with no `Location` and no `instance`.
  - Under an `app.Spec` mount that sets `UseEncodedPath`, as A16's does,
    `GET /invite/<marker>%2F..` answers `401` without a token and the
    `404` with one, both showing `/invite/…`. `//invite/<marker>%2F..` and
    `/x/..//invite/<marker>%2F..` answer `401` without a token. With one
    they get the `404`, with no `Location`, logged `/invite`.
  - `//auth/web/callback?code=<marker>&state=<marker>` and
    `//auth/web/callback/..?code=<marker>&state=S` answer `401` without a
    token. With one, they get the `404` with no `Location` and no
    `instance`, on the default router and under the `UseEncodedPath`
    mount.
  - With a page at `/t/{trip}/{code}`, `GET /t/../<marker>` answers `401`
    without a token and the `404` with one, with no `Location`.
  - With a token, an API `GET //orders` gets the `404` with no `Location`,
    where an app with no pages gets `mux`'s `301` (C1).
  - Sent as raw request lines with a token, on the default router and
    under the `UseEncodedPath` mount, `GET http://<host>?code=<marker>&state=S`
    and `GET *` get the `404` with no `Location`, logged `/` and `/*`.
    `unclean` is true on `""` and `*`.
  - Under an `app.Spec` mount that sets `SkipClean(true)` and adds
    `GET /fetch/{rest:.*}`: with a token, `GET /fetch/http://x/` gets the
    `404` with no `Location` and no `instance`, logged `/fetch/http:/x/`,
    and its handler does not run. `//invite/<marker>`, `/invite/..` and
    `/invite/%2E%2E` answer `401` without a token and the `404` with one,
    with no `Location`, and the page does not run.
  - With a page at `/invite/x{code}`, `/invite/<marker>` shows
    `/invite/…`.
  - `/INVITE/<marker>` and `/invited/<marker>` keep their raw paths
    (404 paths outside every page prefix, owner).
  - With a static `/invite/new` page mounted before `/invite/{code}`,
    `/invite/new` shows `/invite/new`. With pages at `/a/{x}` and then
    `/a/b/{y}`, `/a/b/c/d` shows `/a/…`.
  - Beside the page, an `app.Spec` `DELETE /invite/{code}` logs
    `/invite/{code}`, and `GET /invite/a/b` logs `/invite/…`, each with no
    `instance`. An `app.Spec` `GET /invites/{id}` keeps its raw path and
    `instance` on `/invites/<marker>`.
  - Beside a `GET` page at `/invite/{code}`, an `app.Spec` mount that adds
    `PathPrefix("/invite/").Methods("POST")` with
    `http.StripPrefix("/invite/", r2)`, where `r2` is a router the test
    builds: startup passes, and `POST /invite/<marker>?x=1` answers `401`
    without a token. With one, `r2`'s own answer reaches the client as the
    app's (its cleaning `301` here), and the request log shows
    `/invite/{code}`.
  - Beside a `GET /about` page, an `app.Spec` `POST /about?x=1` whose
    handler passes a plain error to `this.Problem`: the request log shows
    `/about`, the problem has no `instance`, and `Problem`'s line holds
    the error's type only.
  - With a page at `/v1/{id}` beside the generated routes, `GET /v1/orders`
    shows `/v1/{id}` and `GET /v1/orders/1` shows `/v1/…`, each with no
    `instance`: the masking a page at an API segment costs.
  - `logPath`, called directly, allocates nothing on `/invite/<marker>`,
    `/invite/<marker>/` and `/nope/x` (`testing.AllocsPerRun`). `unclean`
    allocates nothing on any of them or on `//invite/<marker>/..`.
- W23. `Begin` checks the request's origin. With `Sec-Fetch-Site` of
  `cross-site`, `same-site` or `none`, and with no such header, it returns
  `ErrCrossSite`, with no cookie and no redirect. With `same-origin`, so
  do: `Sec-Fetch-Mode: no-cors` with `Sec-Fetch-Dest: image`; `navigate`
  and `document` without `Sec-Fetch-User`; `Sec-Fetch-Dest: iframe`; and
  each of the other three headers missing. The four together start a
  flow (W1).
- W24. End to end, a page whose handler calls a test domain service that
  refuses on `pagectx.Guard` gets `ErrFromPage`. So do a `SignedIn` and a
  `Failed` whose domain service does the same, driven through the real
  callback by a client that disconnects mid-exchange: the mark still
  holds. (That `Complete` refuses a marked context is W29; that `Chat`,
  `Decide` and weather do is their own designs' L22, J12 and F10.) `pagectx.Guard` returns
  `ErrFromPage` on a marked context, a child and a grandchild, and nil on
  an unmarked one, and returns it on a `context.WithoutCancel` child of a
  marked one. Added by §2: `pagectx.LogPath` gives `ok` false on a bare
  context and after `WithLogPath(bare, "")`, which returns its context
  unchanged, and the stored path with `ok` true after `WithLogPath` and
  on its child. On `WithLogPath` of a bare context, and on its child,
  `Guard` is nil; on `Mark(WithLogPath(bare))`, the order `Handler()` and
  `router.go` apply, `Guard` returns `ErrFromPage` and `LogPath` still
  returns the path.
- W25. An `app.WebSignIn` value with an exported field of a registered
  service type: `SignedIn` reaches that service, so the field was injected.
- W26. With web sign-in on and the connector registered, the five page
  headers, the `302` and the `303` each carry `Referrer-Policy:
  no-referrer`.
- W27. Two concurrent returns with the same cookie and code, against a fake
  whose codes are single-use: `SignedIn` runs once. The other return gives
  `Failed(expired, data)`. Both clear the cookie.

- W29. `Complete` (package `llm`), on a context marked by `pagectx.Mark`,
  on a child of one and on a `context.WithoutCancel` child, returns
  `ErrFromPage`, `errors.Is(err, pagectx.ErrFromPage)` holds, and the fake
  provider gets no request. On an unmarked context it calls the provider
  as today; §2 adds the same case on a context that holds only a logged
  path.
- W28 (J10 in the combined design). `PostBytes` (package `http`):
  - exactly `maxBytes` is returned; one byte more, and a `Content-Length`
    over it, give `ErrTooLarge`
  - a `302` comes back as its status and headers, unfollowed; a
    `Retry-After` header comes back in `respHeader`
  - status and `respHeader` come back beside `ErrTooLarge`, beside a
    deadline that ends the body read, and beside a body cut short
  - a refused connection gives `ErrNotSent`; a server that reads the
    request and closes without answering gives an error that is not
    `ErrNotSent`
  - an https server whose certificate the transport does not trust (a
    clone of `http.DefaultTransport`) gives `ErrNotSent`, and its handler
    is never reached
  - a TCP listener that never answers the TLS handshake, with a 100 ms
    deadline, gives `context.DeadlineExceeded` and not `ErrNotSent`
    within 200 ms
  - a context cancelled before the call gives `context.Canceled` and not
    `ErrNotSent`, over HTTP/1.1 and on a warmed HTTP/2 connection, and
    the server is never reached
  - an `ftp://` URL, a URL with no host and a transport that is not
    net/http's (a stub `RoundTripper` that fails, set on the same
    unexported client) each give an error that is not `ErrNotSent`
  - a URL that does not parse (`http://a b/`) and a header value holding
    `\n` each give an error that is not `ErrNotSent`, with `GetConn`
    never fired and the server never reached
  - a nil header and a 3-byte body: the server sees no `Content-Type`
    and a `Content-Length` of 3
  - with `DialContext` replaced: a fresh connection whose first write
    fails with nothing written gives a plain error, with `GotConn` once
    and the handler not reached; on a warmed HTTP/1.1 connection, a POST
    with `Idempotency-Key` that the server reads and hangs up on, then
    every dial refused, gives a plain error and not `ErrNotSent`, the
    handler reached once
  - with the 10 s default replaced by 100 ms and no `ctx` deadline: a TCP
    listener that never answers the handshake, and a server that never
    answers, each end within 200 ms with `context.DeadlineExceeded` and
    not `ErrNotSent`, status `0` and a nil header
  - `GetBytes` with its fixed timeout replaced by 100 ms, against a server
    that never answers: with no `ctx` deadline and with a 1 s one, each
    call ends within 200 ms
  - for `GetBytes` and `PostBytes` alike, `maxBytes` 0 reads an empty
    body and gives `ErrTooLarge` for one byte; -1 does the same
  - `GetBytes` and `PostBytes` with `maxBytes` `math.MaxInt64` each return
    a 100-byte body whole; a `GetBytes` body over `maxBytes`, and a
    `Content-Length` over it, each match `errors.Is(err, ErrTooLarge)`
    with the text `http: response body too large`
  - over HTTP/2 on a warmed connection, a body larger than the server's
    flow-control window (8 MiB) to a handler that never reads, with a
    40 ms deadline that lands mid-write: 50 tries under `-race`, each
    `context.DeadlineExceeded` and not `ErrNotSent`
  - two calls at once, under `-race`: call A goes to a handler that reads
    the body and waits; while it waits, call B to a refused port gives
    `ErrNotSent`; the handler then hangs up, and A gives an error that is
    not `ErrNotSent`
  - the order `GotConn` relies on: a `ClientTrace` added to `ctx` (net/http
    composes it with `PostBytes`'s) whose `GotConn` waits 100 ms sees no
    handler begun, over HTTP/1.1 and HTTP/2, on a new and a reused
    connection
  - each case above names its transport, as "Test seams" lists; a case
    that names none uses a clone of its `httptest` server's
  - a 100 ms context deadline ends the call within 200 ms with
    `context.DeadlineExceeded`; with the 10 s default replaced by 100 ms,
    a 300 ms deadline and a server answering at 200 ms succeeds, and no
    deadline is cut at 100 ms

**Logs**

- G1 (this part). With a recording logger, markers are placed in:
  - the API key and the cookie
  - the code, `error_description` and `data`
  - the fake WorkOS answer's `access_token`, `refresh_token` and
    `user.email`
  - a `SignedIn` error, a `SignedIn` panic value, a `Failed` panic value
    and a page handler's panic value
  - a page path's capability, and a template's error text

  The runs that carry them: a successful web sign-in, every web sign-in
  and page failure row under "Failure and rollback" that the fakes can
  produce, including a WorkOS `400`, and the page failures in W22, each
  echoing the markers. No marker appears in any log line, response or
  returned error, except the W22 cases that keep a raw path by the owner's
  404 ruling (`/nope/<marker>`, `/INVITE/<marker>`, `/invited/<marker>`
  and `/invites/<marker>`).

**Compatibility**

- C1. Every existing test passes, and none is edited, with one
  exception from §2, which adds `app.Page`: app/connector_test.go's test-only type `Page` is renamed
  `PageNo`, since `app.Page` takes the name, and the three expected
  messages that print the type's name follow it; no check changes. An app with no pages and no web sign-in
  behaves as before.

**Evidence a reviewer sees.**
- The test output naming every W, G and C test.
- Recruiter's CI on each bump.

## Approaches

Each element below lists what was considered, with its strongest pros and
cons, and why the pick won. Numbers are the combined design's.
**1. How a browser signs in**

| Option | Pros | Cons |
|---|---|---|
| **One-time server-side flow with a sealed cookie (picked, owner)** | No session to store or expire. The WorkOS key never leaves the server. Pages stay plain HTML with no script. | Each sign-in only tells the app who arrived; there is no "stay signed in" on the web until the Expo app. |
| Browser-side PKCE with a bearer token | One token shape for the web and the Expo app. | Needs JavaScript on pages and a second token audience in `pkg/auth`: part 2's work, early. |
| Full browser sessions | Familiar "remember me". | Sign-out, refresh and a cookie on every request: far more than an invite page needs. |

**2. Starting a sign-in**

| Option | Pros | Cons |
|---|---|---|
| **A link on the app's own page, checked by `Sec-Fetch-Site` (picked, owner)** | Another site cannot start a sign-in with data it chose. The policy's `form-action` needs no exception. | Browsers from before 2023, a typed address or a bookmark cannot start one; the page shows its link again. |
| Any start; each app confirms on screen after the return | Works from any link. | Every app rebuilds the guard, and a forgotten one acts for an attacker. |

**3. The two WorkOS requests**

| Option | Pros | Cons |
|---|---|---|
| **x/oauth2 for the authorize URL and PKCE, `PostBytes` for the exchange (picked)** | Both are already in `go.mod`. x/oauth2's verifier and S256 challenge are tested code, and the exchange stays bounded and redirect-free. | The framework tracks WorkOS's JSON exchange body itself; W2 pins it. |
| `net/url` by hand for the authorize URL | No import in `pkg/auth`. | A hand-written S256 derivation beside a dependency that has one. |
| workos-go v10 | A maintained request shape. | `go-querystring` in every app's build, recruiter's included, for two calls. |

**14. Keeping page capabilities out of logs**

| Option | Pros | Cons |
|---|---|---|
| **A logged path computed before the chain and kept in `pkg/pagectx` (picked, owner on 404s)**: the route template for page and callback paths, a masked prefix for misses under a templated page, otherwise each site as today | No invite code in logs or problems, 404s keep their address, and no import cycle. | A route the app puts at a page's path under another method, or under a templated page's prefix, loses its address and error text in logs and problems. |
| Log `(unmatched)` for every miss | No code ever logged. | 404s lose their address. The owner kept it. |
| Log raw paths | No change. | Invite codes in logs. |

**15. Pages and AI spend**

| Option | Pros | Cons |
|---|---|---|
| **A field check at startup plus a marked page context that `Complete`, `Chat` and `Decide` refuse (picked)** | Closes both direct fields and calls through domain services. | Work a page starts from `context.Background` escapes the mark; a written rule covers it. |
| The field check alone | Simpler. | A domain service a page calls can still spend. |

## Delivery

Two PRs, in this order. After each merges, it is tagged with the next
minor version and recruiter is bumped to the tag (evidence, not a gate, as
in the connector design).

- **§1 `PostBytes` and `pkg/pagectx`.** Needs the connector design's §2
  (`GetBytes` and its no-redirect client). The weather, planning loop and
  decisions designs need this part.
  - `pkghttp.PostBytes`, and `pkg/pagectx`'s mark: `Mark`,
    `ErrFromPage` and `Guard`.
  - The no-redirect rule and bounded read `GetBytes` and `PostBytes`
    share, and `ErrTooLarge` exported.
  - `Complete`'s page guard in `pkg/llm`.
  - Tests W28, W29 but its logged-path case, `pagectx`'s §1 cases in W24
    (`Mark` and `Guard`), and C1.
- **§2 Web sign-in and pages.** Needs the connector design's §3
  (`apierror.TooLarge`, and `takeMCP` and `mountConnector`, which
  `takePages` and `mountPages` sit beside; `mount` is unchanged) and §1. It needs none of the AI or weather designs: thetraveler's invite
  page spends on none of them.
  - `pkg/auth` web sign-in and the callback.
  - `app.Page`, `app.WebSignIn`, the form parsing, the page mark and the
    route order in `router.go`.
  - `Handler()`'s `logPathMW`, `publicTimeout`, `publicSkip` and `uncleanNotFound`,
    `mountPages`' `StrictSlash` walk,
    and `App.budget`, copied from `timeoutBudget`, which `TimeoutMW`,
    `publicTimeout` and `WebCallback` share.
  - The logged path in `pagectx` (`WithLogPath` and `LogPath`, with W24's
    and W29's cases that use them), read by the request log, `Controller`'s log lines,
    `Problem` and `apierror.Write`.
  - `Controller.RenderPage` and `NewPage`.
  - The rewritten rules, the docs (`pkg/http/CLAUDE.md`, `app/CLAUDE.md`,
    `pkg/auth/CLAUDE.md` and `pkg/pagectx/CLAUDE.md` among them) and
    `app/page/CLAUDE.md`.
  - app/connector_test.go's test-only type `Page` renamed `PageNo` (C1).
  - Tests W1–W27, G1, and C1.

## Decisions
- An invite link opens a web page, and joining needs no Claude **(owner)**.
- Sign-up and sign-in are with Google **(owner)**.
- Web sign-in is a one-time server-side flow, built in the framework now
  **(owner)**.
- Sign-in starts only from a link on the app's own page; `Begin` refuses
  any other start **(owner)**.
- Page routes and `/auth/web/callback` are public, as the connector
  design's non-goal foresaw ("a design adds them when an app needs one")
  **(owner)**.
- The public check wraps the auth slot in `Handler()`, by router match with
  the method; `Middleware()` is unchanged **(owner)**.
- `app.WebSignIn(value)` registers the app's result, with injected fields;
  it lives in `app/page/` **(owner)**.
- A page's own screens are HTML; errors from the router and the chain stay
  problem+json on every path. The rules that say otherwise are rewritten
  together in this repo; recruiter's stay **(owner)**.
- Pages never hold `llm.Service`, `llm.ChatService` or `decide.Service`;
  `router.go` refuses such fields by type name, without importing them
  **(owner)**.
- Page controllers may have only `GET` and `POST` **(owner)**.
- `RenderPage` is a `Controller` method **(owner)**.
- Page routes and the callback are mounted after every other route
  **(owner)**.
- Page `POST` bodies: 64 KiB, form-encoded only, parsed by `router.go`
  **(owner)**.
- 404s keep their address in logs **(owner)**.
- Callback bounds: `code` 1-512 bytes, `state` exactly 43 characters, cookie
  4 KiB; exchanges 4 in flight and 60 a minute per instance **(owner)**.
- Callback order: `state` first; a missing or repeated `code` or `state` is
  `expired`; a WorkOS `4xx` is `expired`; a `5xx`, a bad reply or an empty
  user id is `unavailable` **(owner)**.
- Only `user.id` is read from WorkOS's answer; `SignedIn` errors are logged
  as a fixed phrase **(owner)**.
- "Told once" means at most once; `SignedIn` must be safe to repeat
  **(owner)**.
- The same-person row is tested with `authtest`; the live check is
  thetraveler's acceptance **(owner)**.
- Cookie sealing: fresh 12-byte nonce, the cookie name as associated data,
  no salt, no grace period on rotation **(owner)**.
- The cookie's contents use a fixed binary layout **(owner)**.
- Local development: Chrome or Firefox on `http://localhost`; the log
  names why a cookie failed **(owner)**.
- The Google OAuth client is published In production with only basic
  scopes **(owner)**.
- An empty or zero declared config value means its default **(owner)**.
- Every bound is tested at the limit and one past it **(owner)**.
- G1 covers failure paths **(owner)**.
- Switching off, one line per resource **(owner)**.
- The flow cookie is sealed with AES-256-GCM, lives 10 minutes, and is
  `SameSite=Lax` **(designer's call)**.
- Step 3.1 clears the cookie, step 3.2 keeps it, and every later outcome
  clears it **(designer's call)**.
- PKCE together with the API key on the exchange **(designer's call)**.
- Every callback outcome goes to the app as a redirect path; the framework
  renders no page **(designer's call)**.
- The callback's deadlines: 5 s, budget − 2 s and budget − 1 s (8 s and 9
  s under `TimeoutMW`'s 10 s), with an override only package `auth`'s
  tests set **(designer's call)**.
- The return-path rule, raw and percent-decoded **(designer's call)**.
- The page security headers, rendering into a buffer first, a 1 MiB page
  bound, and template failures logged by name only **(designer's call)**.
- Fixed problem details for the page form checks **(designer's call)**.
- A page capability holds 128 random bits. The logged path is computed
  before the chain and kept in `pkg/pagectx`, and masks misses only under a
  templated route. Off page paths each site logs as today. The rule reads
  `r.URL.Path` as sent and then as `mux` cleans it, against the page
  routes alone,
  so no route can unmask a page path, and a route the app puts at a
  page's path or under a templated page's prefix is masked too. A page's
  first segment holds no
  variable, checked from each page's own template, so the owner's 404
  ruling keeps its meaning; a page at `/v1/{id}` still masks `/v1/`, left
  to `app/page/CLAUDE.md`'s advice. In an app with a page or the
  callback, an unclean path is never public and gets a `404` with no
  `Location`, decided on the decoded path alone, and an unclean path that
  matches nothing logs its cleaned form. Over: the route the
  router serves deciding, or a walk of every route, each of which lets a
  route of another method or a prefix subrouter unmask a page; a startup
  walk that refuses other routes under a page's first segment, which
  misses routes matched by `Host`, `Headers`, `Queries`, `Schemes` or a
  `MatcherFunc`, as the connector design says of its own walk, and
  refuses routes the masking already makes safe; reading `EscapedPath` or
  `RequestURI`, which lets `/%69nvite/<code>`, served by the page, log its
  code; reading the cleaned form alone, which lets `/invite/../<code>`
  clean out of the prefix and log its code; no first-segment check, which
  lets a `/{slug}` page mask every 404 and every route; the router's
  `301` on an unclean path, whose `Location` copies the path and the
  query, and so a page's capability or the callback's code (anti-goal 3);
  a `404` only where the logged path came from a page, which needs a flag
  carried across the chain and leaves `mux`'s `301` for the rest, whose
  `Location` holds the code under `UseEncodedPath`; following `mux`'s own
  condition, which needs its unexported `UseEncodedPath` flag or a writer
  wrapper; and one fixed word as the logged path of every unclean path,
  which drops the address of every unclean mistyped link, against the
  owner's 404 ruling. Its cost: in an app with a page or the callback, a
  token holder's unclean API path gets a `404` where `mux` gave a
  `301`, or, under a `SkipClean` mount, where the route served it. A
  problem omits
  `instance` on a page or callback path, and `Controller`'s five log lines
  log a page's errors by type only **(designer's call)**.
- A page path's fixed text holds only characters Go's server keeps as
  sent, and a page path's `sample` is clean. One brace-depth parse,
  `splitTemplate`, serves these two rules, the first-segment rule and
  the logged path's fixed prefix. Over: any text, with `EscapedPath` read
  for such a page, which lets `/%69nvite/<code>` log its code; banning
  only `%`, which leaves `/café/{code}` serving nothing under
  `UseEncodedPath`; and what `net/url` writes, or RFC 3986's unreserved
  characters alone, each of which refuses characters that a browser
  sends bare, that the server keeps and that leak nothing (`! ' ( ) *`,
  and for the second `$ & + , : ; = @` too). Cost: a page path with `%`,
  a space, `" < > \ ^ |`, a backtick or a non-ASCII letter cannot be
  registered, in any app, and a link the app builds with `net/url`
  escapes `! ' ( ) * [ ]`, which `app/page/CLAUDE.md` notes.
  Advice alone would leave a page that passes every test in one app and
  serves nothing in another, where every other registration mistake a
  check can see stops startup **(designer's call)**.
- Reserved paths: a page path equal to `/health` or to a metadata path is
  refused as text. A page whose regexp matches the connector path is
  refused whatever its methods. The callback has its own probe. Over: a
  regexp test against every reserved path, which refuses pages such as
  `/.well-known/{x}` that the dispatch keeps from ever serving one; and
  the text comparison alone, which lets `/api/{x}` serve `GET /api/mcp`
  publicly beside a connector that does not take `GET` **(designer's
  call)**.
- Duplicate page templates are found by comparing the regexps `mux`
  builds for each, on a throwaway route. Over: a hand parser of braces
  and patterns, a second copy of `mux`'s rules. Cost: it reads `mux`'s
  regexp text, fixed by go.mod's v1.8.1 and pinned by W13's pairs
  **(designer's call)**.
- In an app with a page or the callback, `StrictSlash` stops startup:
  before its first route, `mountPages` walks the router for a path
  regexp that ends in `mux`'s strict-slash text. The framework's
  `/health`, made after every mount, shows a flag a mount left on, so the
  flag itself is refused, and the pages are made with it off, with no
  reset. The `404` on an unclean path holds under `SkipClean` too. Over: stating the exposure, a token
  holder's `301` whose `Location` copies a path under a page's prefix,
  capability and query included, which the design masks everywhere else;
  a check under each page's prefix only, which is the page probe's
  problem again; a writer wrapper that turns a router `301` into the
  `404`, a cost on every request, as the bullet above says of `mux`'s own
  condition; skipping the framework's routes and resetting the flag,
  which keeps a flag no route of the app uses and needs a way to tell
  the routes apart; and reading `SkipClean` to leave the `404` out, which
  runs a page on `/invite/..` and adds a branch no app here needs. The
  walk reads one property of each route, set on its path, so the matcher
  gaps of the walk rejected above do not touch it; a router an app's
  handler hides is that handler's (Security). Cost: an app with a page
  or the callback cannot turn `StrictSlash` on, even for routes it never
  adds, and loses the routes a
  `SkipClean` mount serves on unclean paths (`/fetch/http://x/`). No app
  here sets either flag, and the generated routes set neither
  **(designer's call)**.
- Goal 6 and the anti-goal on capabilities cover what the framework
  writes, the router it builds included. A handler the app writes, and a
  router it hides inside one, is the app's, and `app/page/CLAUDE.md`
  says what it must not echo. Over: a promise about every handler, which
  the framework cannot keep, since it cannot see what a handler writes,
  and refusing the handlers it cannot see refuses every handler
  **(designer's call)**.
- `pagectx`'s logged path ships in §2, with its only readers, and
  `pagectx` has no `IsPage`: no design reads it, and `Guard` answers the
  same question. Over: §1, which would tag two functions that nothing
  calls until §2 **(designer's call)**.
- `Begin` checks `Sec-Fetch-Mode`, `Sec-Fetch-Dest` and `Sec-Fetch-User`
  beside the owner's `Sec-Fetch-Site`, so only a click starts a flow, as
  the owner's pick says. Over: `Sec-Fetch-Site` alone, which an image, a
  stylesheet's `url()` or a meta refresh on the app's own page also
  carries **(designer's call)**.
- The public check skips whichever layer fills the auth slot
  **(designer's call)**.
- The callback's request is marked as a page's is, so `SignedIn` and
  `Failed` cannot spend **(designer's call)**.
- The callback's deadlines derive from the budget `TimeoutMW` and
  `publicTimeout` enforce: `NewApp` copies the package variable
  `timeoutBudget` once into `App.budget`, which `Handler()` gives
  `TimeoutMW` and `publicTimeout` and `mountPages` passes to
  `WebCallback`. Over: reading the variable at each use, which
  lets the two disagree. Tests set it before `NewApp` and do not run in
  parallel **(designer's call)**.
- PKCE and the authorize URL come from x/oauth2; the exchange stays on
  `PostBytes` **(designer's call)**.
- Page handlers and `SignedIn` do HTTP work only; a page's `*Page` is a
  package-level variable **(designer's call)**.
- A marked page context makes `Complete`, `Chat` and `Decide` return
  `ErrFromPage` **(designer's call)**.
- The two WorkOS requests are built in the framework, without workos-go;
  the authorize request always names Google **(designer's call)**.
- `pkghttp.PostBytes` and `pkg/pagectx` ship first, with this design,
  since the sign-in exchange is their first user **(designer's call)**.
- The exchange limiter is a sliding 60 s window under a mutex
  **(designer's call)**.
- `Recover` logs a page's panic value only when it is a `runtime.Error`
  **(designer's call)**.
- `SignedIn`'s and `Failed`'s contexts derive from
  `context.WithoutCancel(r.Context())` plus their deadlines
  **(designer's call)**.
- `PostBytes` ends at `ctx`'s deadline, after 10 s only without one,
  returns the status and headers beside any error once they arrived, and
  tells `ErrNotSent` and `ErrTooLarge` apart from a failure after a
  connection was made **(designer's call)**.
- `PostBytes` decides `ErrNotSent` by `httptrace`'s `GetConn` without
  `GotConn`, after `ctx`: an ended `ctx` is `ctx.Err()` alone, a request
  the transport refuses before asking for a connection is plain, and no
  `GotConn` means no byte written. `GotConn` runs on the calling goroutine
  before the request is handed to any writer (go1.25.0
  `net/http/transport.go:1520-1533`; `h2_bundle.go:7920`, before
  `cc.RoundTrip`). Over: `WroteRequest`, which HTTP/2 fires on the stream
  goroutine `RoundTrip` starts (`h2_bundle.go:8616`, `:8821-8836`), with
  no order against `Do`'s return. Under revision 9's rule a deadline that
  lands mid-write read as unsent in 10-17 of 50 tries under `-race`; a
  retry could pay twice. Over: deciding by the dial error's type alone,
  which needs a taxonomy of dial, DNS and TLS errors. Cost: a failure
  after the connection but before the write (an HTTP/2 stream-slot wait,
  `REFUSED_STREAM` or `GOAWAY` on every attempt, a reused connection's
  redial failing) is plain, and a safe retry is lost. W28 pins it with a
  replaced `DialContext`. A `GotConn` on any attempt of the call counts,
  so a request net/http wrote and then retried is never `ErrNotSent`
  **(designer's call)**.
- The 10 s default ends a call as the caller's deadline would:
  `context.DeadlineExceeded`, never `ErrNotSent`. Over: `ErrNotSent` when
  the default ends the dial, which a caller testing `ErrNotSent` first
  would retry against a host that never answered **(designer's call)**.
- The order `PostBytes` relies on is net/http's. CI runs W28 on the Go
  that `go.mod` names (`go-version-file`), and a bump of that line runs
  it again on the new version. A consumer built with a newer Go is
  untested there; if net/http moved `GotConn` past the write, the cost is
  bounded by the decisions design's cap of two retries of a call of
  about $0.005 **(designer's call)**.
- A TLS failure is `ErrNotSent` though a bad certificate is permanent:
  telling it from a handshake reset needs a TLS error taxonomy, and the
  only retrying caller spends at most two retries and 3 s of waits inside
  its own bound **(designer's call)**.
- `GetBytes` and `PostBytes` share one no-redirect rule and one bounded
  read; `ErrTooLarge` is `GetBytes`'s oversize error, exported, and
  `errBodyTooLarge` stays as its unexported second name. Over: a second
  copy of each for `PostBytes`; renaming the error in main's two tests,
  which C1 forbids; and one client for both, which would drop
  `GetBytes`'s fixed 10 s timeout. `GetBytes` keeps its own client
  **(designer's call)**.
- The shared read counts a `maxBytes` below 0 as 0 for both functions,
  so `GetBytes` at -1 reads an empty body where main refuses every
  body. Over: the clamp in `PostBytes` alone, which keeps two reads'
  rules apart for a value no caller passes **(designer's call)**.
- An `error` parameter on the callback, an empty one included, ends the
  flow as `denied`. Over: reading `code` past an empty `error`, which
  WorkOS never sends **(designer's call)**.
- The exchange's in-flight slot covers the `PostBytes` call only, so 4
  bounds WorkOS calls and a hung `SignedIn` holds none. Over: the whole
  callback, where four handlers that ignore their context close web
  sign-in **(designer's call)**.
- `RenderPage` stops the template at 1 MiB plus one byte, so a page's
  buffer holds at most that; a value being printed is escaped whole
  first, so `app/page/CLAUDE.md` caps a printed value at 64 KiB. Over: a
  size check after the run, which leaves the buffer bounded only by the
  page's data; and a walk of `data` before the run to cap each value, more
  code for a bound this load does not need **(designer's call)**.
- One `ErrFromPage` lives in `pkg/pagectx` with `Guard`, which `Complete`,
  `Decide`, `FindPlace`, `Days` and `Chat` call first; each spending
  package aliases the sentinel **(designer's call)**.
- `Complete` gains the page guard in §1, so "a page never spends on AI"
  holds for today's paid call too **(designer's call)**.
- Every page request's body is capped at 64 KiB, `GET` included
  **(designer's call)**.
- §2 ships alone; W13 checks the field matcher's three names as text, and
  each end-to-end `ChatService` and `decide.Service` refusal is added by
  whichever PR merges second, §2 or the one that adds the type
  **(designer's call)**.
- `NewApp` takes page and sign-in entries out with `takePages` before
  `newRouter`, and mounts them with `mountPages` after `mountConnector`:
  the router holds the app's routes, the connector, the pages, then the
  callback, and `mount`'s dispatch answers `/health` and the metadata
  paths before it. The public check compares the matched route by
  identity and also needs the decoded path to match, so a route the router
  serves first, and an encoded slash in a variable (`/invite/a%2Fb`),
  are never public. An escaped byte in the fixed text (`/invite%2Fabc`)
  is the route's own request: public on the default router, and no
  route's under a `UseEncodedPath` mount. Pages are mounted
  by their own loop in `mountPages`, not through `newRouter`'s path-pair
  loop **(designer's call)**.
- `RenderPage`'s status is 200-599 without 204 and 304, else a panic;
  duplicate page templates, a page an earlier route would serve and a
  route that would serve the callback stop startup (`Match` probes on the
  template text, sent decoded and escaped, incomplete for patterned
  variables: a pattern that rejects the text the probe sends escapes,
  and that text differs under a `UseEncodedPath` mount);
  a page checks its own inputs **(designer's call)**.
- `FailReason`'s values are constants; `pkghttp.Header` aliases
  `http.Header` **(designer's call)**.
- `Handler()`'s `publicTimeout` sends a page's or the callback's request
  through `pkghttp.Buffered(App.budget, nil)`, `TimeoutMW`'s own cut,
  whatever its `Upgrade` header, so its `504` holds; every other request
  meets the timeout slot as before. It runs the public check once and
  stores the answer for `publicSkip`. Without it, any anonymous caller
  holds a page's or the callback's handler past the budget with one
  header, so the Failure row's `504` fails for exactly the callers nobody
  vouched for; a token holder doing the same on an API route is a named,
  signed-up caller. Over: no change, with page authors told to honour
  their context, when the Failure row exists because a handler may not;
  `mountPages` wrapping only the page and callback handlers in
  `Buffered`, which cuts and buffers a normal request twice (two buffers
  of up to 1 MiB and two timers), or repeats `TimeoutMW`'s `Upgrade`
  test in a second package, where one copy changing reopens the gap;
  changing `TimeoutMW` to cut a websocket upgrade on a public request,
  which changes `pkg/http` for every app and needs the router's
  knowledge of what is public; refusing `Upgrade` on a public request
  with a `400`, a new error for a header browsers and proxies may send;
  and calling `isPublic` in both wrappers, a second `Match` and scan on
  every request. A page cannot have `SOCKET`, so it loses nothing
  **(designer's call)**.
- On a request with a logged path, each of `Controller`'s five log lines
  holds its message, `path` and `err_type`, and `Problem`'s
  `request_id` too; with no logged path each is as on main. A page
  controller embeds `pkghttp.Controller`, so a page reaches
  `ParseParams`, `ParseBody`, `Respond` and `Problem`, and an `app.Spec`
  or path-pair route at a page's path or under its prefix, logged the
  same way, reaches `Upgrade` too. On main `ParseParams`' line logs the
  query values (pkg/http/http.go:215-220), where a capability may sit,
  and every line logs the error's text, which the app's own error, a
  value's `MarshalJSON` error or a JSON syntax error quoting a byte of
  the body can fill from the request. Over: masking only the path and
  keeping the error text, which keeps more for debugging an API route
  under a page's prefix but lets a page request's query value or form
  field into a log line **(designer's call)**.
- app/connector_test.go's test-only type `Page` is renamed `PageNo`, the
  one exception to C1's unedited tests. Over: another name for
  `app.Page`, which the owner ruled out **(designer's call)**.

## Left to the builder

- File names and unexported names in `pkg/auth`, `pkg/pagectx` and
  `pkg/http`.
- How `app.Page` and `app.WebSignIn` entries are represented inside
  `router.go`.
- Log field names beyond those listed under "Security".
- The wording of the new `CLAUDE.md` files and doc sections.
- Whether the page writer keeps the part of a write that crosses 1 MiB,
  up to 1 MiB plus one byte, or refuses that write whole: either ends the
  run within the bound, and W15 passes either.
## Design review

Panel: BLD, GOAL, QLT, SCL, INF, SEC, FUN. Why: full design; it adds no screen, because pages are each app's.

Rounds 1-5 are the combined design's. Each line kept here concerns this part; a line that concerns several parts is kept in each.

Round 1:
- GOAL-1 Goal 7 is only checked by marker tests on paths the design chose: owner: G1 runs every failure row the fakes can produce
- GOAL-2 First success row is not checkable by the finished PR: owner: W16 proves the same subject with authtest; the live check is thetraveler's acceptance
- GOAL-3 Why now rests on one unbuilt consumer; the cheapest alternative is not weighed: defended: the owner's standing rule puts reusable API clients in the framework, and the owner chose Jev
- GOAL-5 Goal 2 conflicts with the connector design's owner-ruled non-goal: revised Why
- GOAL-6 Delivery ships PostBytes and docs that no goal states; goal-to-part mapping inconsistent: revised Delivery
- GOAL-7 'Told once' has no measure: owner: at most once; SignedIn must be safe to repeat
- SCL-4 Public page routes accept anonymous POST bodies with no size bound: owner: 64 KiB, form-encoded only, parsed by router.go
- INF-1 Secrets are said to come from the host environment through env: tags; app.go does the opposite: revised Infrastructure and dependencies
- INF-4 The callback's cost bound is false: any browser can mint a valid cookie: revised API contract
- INF-6 No way stated to switch off the paid resources: owner: one switch-off line per resource
- INF-7 workos-go is added for two calls PostBytes and the standard library cover: revised Infrastructure and dependencies
- BLD-2 How the callback route is registered and how auth gets the WebSignInResult: owner: app.WebSignIn entry with injected fields; WebCallback mounted by router.go
- BLD-3 How the sign-in middleware asks the router whether a path is a page: owner: Handler() wraps the middleware with a router match, method included
- FUN-1 W7 replay test passes only when the browser honours the cookie clearing: revised How we'll know it works
- FUN-2 'Newest Begin wins' and the web-sign-in-off callback have no test: revised API contract
- FUN-3 Callback with missing or odd parameters, and malformed WorkOS answers, are undefined: owner: state first; listed reasons per case
- FUN-4 Callback runs inside the 10 s buffered timeout chain: revised How we'll know it works
- FUN-5 'Pages answer errors with HTML' has no test and the chain contradicts it: owner: page screens are HTML; chain errors stay problem+json
- FUN-11 G1 covers no failure path; the 512-byte provider-message log is unchecked: revised Security
- FUN-12 Local development and the __Host- Secure cookie: owner: Chrome or Firefox on http://localhost; the log names why a cookie failed
- QLT-1 How pkg/auth's middleware asks the router which paths are pages: owner: Handler() wraps the middleware with a router match, method included
- QLT-2 How auth.Service receives the app's WebSignInResult through the resolver: owner: app.WebSignIn entry in app/page/, fields injected by router.go
- QLT-3 No stated home for mounting /auth/web/callback: owner: the connector design's mount function, from the app.WebSignIn entry
- QLT-4 HTML error pages bypass the problem+json rule: owner: page screens are HTML; chain errors stay problem+json; CLAUDE.md says API clients
- QLT-5 How a page POST reads its form body: owner: router.go parses forms of up to 64 KiB; the controller reads r.PostForm
- QLT-6 app.Page as a new entry kind beside the existing path pair: defended: one parser serves pages and path pairs, and public-ness stays on the route
- SEC-1 Return-path filter passes a tab-prefixed path, an open redirect: revised API contract
- SEC-2 A forged callback fails at the cookie is false: the attacker mints a valid cookie: revised Security
- SEC-3 Replay is claimed from a stateless cookie; the error path skips the state check: revised Security
- SEC-5 Anonymous pages may call paid Chat or Decide: owner: pages never hold Chat or Decide; router.go refuses such fields
- SEC-6 No bounds for callback parameters, the cookie, or page POST bodies: owner: the listed bounds
- SEC-7 Cookie sealing leaves nonce, associated data and key versioning unstated: owner: fresh 12-byte nonce, cookie name as associated data, no grace period
- SEC-12 Public-page matching by method and path form is not stated: owner: router match with the method; the listed forms get 401

Round 2:
- GOAL-10 auth_web_provider 'authkit' is unjustified and is the switch for the non-goal: revised Infrastructure and dependencies
- SCL-10 Place counters and the exchange limiter have no stated lock, release or window: revised API contract
- QLT-10 Reusing the path-pair parser makes a page's PUT, DELETE and SOCKET public: owner: such a page controller stops startup
- QLT-11 RenderPage has no logger: owner: RenderPage is a Controller method
- QLT-13 The rules that pages override change in one file; other copies still forbid them: owner: rewritten together in this repo; recruiter's stay
- INF-10 The Google OAuth client has no price or limits: owner: published In production with only basic scopes
- FUN-13 No test shows a place or exchange slot is freed after a failure: revised API contract
- FUN-14 Config defaults are unreachable for declared keys: owner: empty or zero means the default; llm_zdr is read as text
- FUN-19 Every limit is tested one past only: revised How we'll know it works
- SEC-14 A cross-site link can start a sign-in the IdP finishes silently: owner: sign-in starts only from a link on the app's own page
- SEC-15 CSP form-action 'self' blocks a sign-in form's redirect: owner: sign-in starts from a link, not a form
- SEC-17 What is kept and logged from the exchange response and SignedIn errors: owner: only user.id is read; SignedIn errors are logged as a fixed phrase
- SEC-18 An invite code in a page path is logged and has no guess limit: revised Security
- BLD-9 How router.go recognises the llm and decide field types: owner: by package path and type name as text, with no import
- BLD-10 RenderPage must log a template failure but takes no logger: owner: RenderPage is a Controller method
- BLD-11 A page controller's PUT, DELETE and SOCKET methods: owner: they stop startup
- BLD-14 The flow cookie's plaintext encoding is open: owner: a fixed binary layout
- BLD-15 'Matches a route already registered' is order-dependent for pages: owner: pages are mounted after every other route

Round 3:
- GOAL-13 Goal 8 and the capability anti-goal fail through the request log, Problem's log and every problem's instance: revised Goals, non-goals, anti-goals
- GOAL-15 The anonymous-spending anti-goal is reachable through a domain service: revised Fit with existing features
- SCL-15 Page request rate, the per-request public check and page size are unstated: revised Scaling
- QLT-16 The request log cannot see a page's route template: revised Fit with existing features
- QLT-17 this.Problem and apierror.Write still carry the page path: revised API contract
- QLT-18 Pages under the SetAuthMiddleware hook: the outcome is unstated: revised Fit with existing features
- QLT-20 app/page has no handlers-only rule, and a page's *Page has no legal home: revised Fit with existing features
- SEC-20 Step 4's cookie sentence contradicts step 3.2: revised API contract
- SEC-21 Page-form 400 and 415 details are unstated: revised API contract
- BLD-20 Flow step 4 contradicts step 3.2 on the cookie: revised API contract
- BLD-22 Revision 3's choices are missing from Decisions: revised Decisions
- FUN-20 Seven web sign-in behaviours have no test, and W4's at-limit case cannot fail: revised How we'll know it works

Round 4:
- GOAL-17 The callback's Failed runs for any anonymous request outside the page mark: revised Goals, non-goals, anti-goals
- QLT-21 apierror.Write cannot call pkghttp.LogPath without an import cycle: revised Fit with existing features
- QLT-22 'The raw path, as today' fails for Controller's lines, which log RequestURI: revised Fit with existing features
- QLT-23 W18's deadline test needs two packages' unexported fields: revised How we'll know it works
- QLT-24 x/oauth2, already a dependency, builds PKCE and the authorize URL: revised Approaches
- INF-17 The Google OAuth client secret and the live-check keys have no holder or rotation: revised Infrastructure and dependencies
- SEC-23 A panic in Failed has no log rule for its value: revised API contract
- FUN-27 W1 and W2 pass with any code_challenge: revised How we'll know it works
- BLD-23 LogPath cannot be built as stated: revised Fit with existing features
- BLD-24 Is the callback's context marked?: revised API contract
- BLD-27 W18's order test reads two packages' unexported fields: revised How we'll know it works

Round 5:
- GOAL-18 Goal 8 fails through Recover: a page's panic value, carrying its capability, reaches a framework log line: revised Goals, non-goals, anti-goals
- GOAL-19 Goal 8 and the success row promise 'never', yet the design logs a capability on one path, and W22 and G1 disagree: revised Goals, non-goals, anti-goals
- BLD-29 PostBytes has a fixed 10 s timeout, but decide_timeout_seconds is a setting that may be larger; which one bounds one attempt?: revised API contract
- BLD-30 The Go surface leaves exported identifiers unnamed: FailReason, StopReason and Kind constants, and pkg/http's Header: revised API contract
- QLT-26 Pages are said to be mounted last, but the connector design mounts metadata and connector after newRouter; how Handler() gets the page list is unstated: revised Fit with existing features
- QLT-29 BEST_PRACTICES §1's layout and 'app/controller/ holds HTTP handlers only' rule are not in the list of rewritten rules: revised Fit with existing features
- QLT-30 PostBytes's `Header` is not a type in pkg/http: revised API contract
- QLT-31 Libraries still says web sign-in builds its WorkOS requests with net/url, against flow step 1 and Approaches 3: revised Infrastructure and dependencies
- INF-23 Libraries says web sign-in uses net/url and PostBytes; Fit and Approaches 3 use x/oauth2, which Libraries omits; Eino has no versions: revised Infrastructure and dependencies
- INF-24 Config keys do not say web sign-in also needs the connector's required auth_provider, auth_issuer and auth_resource: revised Infrastructure and dependencies
- SEC-26 Recover logs a page handler's panic value verbatim, so a panic built from `{code}` puts the capability in a framework log line: revised Security
- SEC-28 Page path variables and query values have no stated length or format bound at the edge: revised API contract
- FUN-39 W18 leaves out Failed's own deadline and 504, the budget's 8 s edge, and a marker in a Failed panic under goal 8: revised How we'll know it works
- FUN-40 RenderPage's status argument is untested, and a status outside 100-599 has no outcome: revised API contract
- FUN-41 Callback methods other than GET, and a form POST with no or odd Content-Type, have no test: revised How we'll know it works
- FUN-46 Registration mistakes omit two page routes with the same path and method, and a page path equal to an app.Spec route: revised API contract

Round 6:
- GOAL-20 §2's W13 and W24 need llm.ChatService, pkg/decide, Chat and Decide, which §2 neither ships nor names as a need: revised Delivery
- GOAL-21 pagectx.Guard, added in revision 6, has no caller: Chat, Decide and weather each check pagectx.IsPage: revised Fit with existing features
- BLD-31 W18's end-to-end 504 case panics at mount, and package app cannot set an unexported field of package auth: revised How we'll know it works
- SEC-29 A page GET's body has no bound, and r.FormValue on a GET parses a multipart body: an anonymous request can hold ~42 MiB: revised API contract

Round 7:
- QLT-32 Flow step still says the deadline override is set by tests in package `auth` and `app`: revised Web sign-in flow
- QLT-33 Failure row and G1 still require `Chat` and `Decide`, which §2 no longer ships: revised Failure and rollback
- QLT-34 Decisions says `Chat` calls `Guard` first; the planning loop design's loop step 1 still checks `pagectx.IsPage`: defended: the planning loop design's revision 6 calls pagectx.Guard first, in its loop step 1
- SEC-30 The page mark does not stop Complete: a domain service a page or SignedIn calls can still make paid llm.Service calls: revised Fit with existing features

Round 8:
- QLT-35 Two Decisions lines still name only `Chat` and `Decide` after revision 8 added `Complete`: revised Decisions

Round 9:

Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 9

Round 10:
- BLD-32 Exchange outcome list leaves transport errors and 3xx statuses unmapped: revised API contract
- BLD-33 Test seam for PostBytes must stay a real *http.Transport; design says only 'the transport and dialer': revised How we'll know it works
- GOAL-22 ErrNotSent's not-sent/maybe-sent distinction serves no goal of this design, and revision 10 widens it: revised Goals, non-goals, anti-goals
- GOAL-23 An older Decisions bullet still states the pre-revision-10 meaning of ErrNotSent: revised Decisions
- QLT-36 ErrNotSent now also matches ctx.Err(); how a caller tells a retry from a deadline is unstated: revised API contract
- QLT-37 ErrNotSent is the default when GotConn is silent, so a non-Transport RoundTripper or a test seam turns every failure into a safe retry: revised API contract
- QLT-38 New exported ErrTooLarge beside GetBytes's existing errBodyTooLarge; GetBytes's outcome and the duplicated bounded read are not stated: revised Fit with existing features
- QLT-39 Cited line numbers no longer match main, and the connector design is called "not yet built" though GetBytes is in main: revised Fit with existing features
- QLT-40 An unbuildable request is returned as ErrNotSent, a permanent error that the only retrying caller retries: revised API contract
- SCL-16 The exchange slot's hold is unstated: a deferred release in the callback holds it through SignedIn and Failed, which may not return: revised API contract
- SCL-17 Where RenderPage enforces 1 MiB is unstated; a check after Execute leaves the render buffer, and Scaling's Memory line, unbounded: revised API contract
- INF-25 PostBytes's retry bound is left to each caller, with no number and no owner: revised API contract
- INF-26 The GotConn guarantee depends on stdlib internals, and no toolchain version or guard for consumers is stated: revised Decisions
- FUN-47 W28's HTTP/2 case cannot fail on the rejected WroteRequest implementation; it needs a deadline that lands mid-write: revised How we'll know it works
- FUN-48 A ctx ended before the call gives ErrNotSent only on HTTP/1.1 or a cold pool; a pooled HTTP/2 conn gives ctx.Err() alone: revised API contract
- FUN-49 ErrNotSent's TLS case and a deadline that ends during the dial or handshake have no test: revised How we'll know it works
- FUN-50 'WorkOS down' has no test where no connection is made or WorkOS resets, and step 6 maps no PostBytes error that has no status: revised How we'll know it works
- FUN-51 Whether status and respHeader come back beside an error is unstated; step 6's 4xx-versus-error order depends on it: revised API contract

Round 11:
- BLD-34 The WorkOS exchange request's headers are not stated: revised API contract
- GOAL-24 §1 ships a GetBytes change (exported ErrTooLarge, MaxInt64 overflow fix, shared read) that no goal names and no test measures: revised Goals, non-goals, anti-goals
- QLT-41 BEST_PRACTICES.md line citations in the rewrite row are wrong on main, after revision 11 promised main-accurate lines: revised Fit with existing features
- SCL-18 The 1 MiB writer bounds the output, not the render: html/template escapes and fmt copies each value whole before its write: revised Scaling
- FUN-52 The DialContext seam reaches the GotConn-then-failure case the design calls untestable; a per-attempt rule passes W28: revised API contract
- FUN-53 W28's every-case cloned *http.Transport rule forbids its own stub case and traps the untrusted-certificate case: revised How we'll know it works
- FUN-54 When PostBytes's own 10 s default ends a call, the error is unstated: ctx.Err() names the caller's ctx, which never ends: revised API contract
- FUN-55 Step 6's rule for a 4xx with a body error, and its 'ended' and 'too large' log words, have no test: revised How we'll know it works
- FUN-56 GetBytes's new ErrTooLarge and its MaxInt64 overflow fix change GetBytes, and no test covers either: revised How we'll know it works
- FUN-57 'A Failed that ignores its context holds no slot' has no test; W18's new case hangs only SignedIn: revised How we'll know it works

Round 12:
- GOAL-25 The pkg/http row says nothing of GetBytes changes except ErrTooLarge, yet the same row and W28 change its MaxInt64 and maxBytes<0 behaviour: revised Fit with existing features
- QLT-42 GetBytes's oversize error is renamed, but main's tests match the old name and C1 says every existing test passes: revised Fit with existing features
- QLT-43 The shared read's 'below 0 counts as 0' changes GetBytes for a negative maxBytes, but the Fit row says nothing else of it changes: revised API contract
- FUN-58 W28 has no case for a URL that cannot be built, a bad header or a nil header, which the Errors list names: revised How we'll know it works
- FUN-59 No W28 case runs two PostBytes calls at once; shared trace state passes W28 and marks a written request ErrNotSent: revised API contract
- FUN-60 Five stated bounds are tested on one side only; a 100-599 status check passes W15 though the contract says 200-599: revised How we'll know it works

Round 13:
- FUN-61 Goal 5 says GetBytes behaves as on main; no test holds its fixed 10 s timeout, and a shared client passes C1 and W28: revised Fit with existing features
- FUN-62 pagectx.IsPage ships with no test and no caller; §1's tag also ships WithLogPath and LogPath untested: revised How we'll know it works
- FUN-63 No test runs a page or Begin twice at once; a buffer on the shared *Page or a nonce on the sealer passes W15 and W21: revised How we'll know it works
- FUN-64 Two owner-ruled callback steps are untested out of order: error beside a code, and a bad code while the limit is full: revised How we'll know it works

Round 14:
- FUN-65 W3 never pairs a wrong state with a missing or bad code; a code check run before the state compare passes and ends real flows: revised How we'll know it works
- FUN-66 Under a /{slug} page, every API request gets a logged path: /orders logs /{slug}, /v1/x logs /…, and instance is dropped: revised API contract
- FUN-67 W24 holds IsPage and Guard false only on a bare context; a key-presence IsPage passes and refuses on logged-path-only contexts: revised How we'll know it works
- SEC-31 Sec-Fetch-Site alone admits non-click starts: a same-origin img or CSS url(), or an injected meta refresh, starts a flow: revised API contract

Round 15:
- BLD-35 Path-only logged-path match picks an API route of another method over the page that serves, so a capability is logged: revised API contract
- BLD-36 Logged-path Walk does not say what a route with no path regexp does: revised API contract
- GOAL-26 Goal 6 and the Success row contradict the new logged-path rule and W22: an API route inside a page prefix keeps its path: revised Goals, non-goals, anti-goals
- GOAL-27 Meeting every goal, an API route beside a capability page logs the capability, which is anti-goal 3; only a docs rule prevents it: revised API contract
- QLT-44 Logged-path Walk: GetPathRegexp returns a string and errors on a pathless route; design does not say compile-once or what an error does: revised API contract
- QLT-45 Public paths answered by publicPathDispatch are not router routes; the logged-path rule is silent on them under a templated page: revised API contract
- SCL-19 Per-request route walk: when GetPathRegexp's strings are compiled, and the route count behind 'microseconds', unstated: revised Scaling
- SEC-32 The path-only walk gives a page no logged path when an API route of its shape, under another method, is mounted first: revised API contract
- FUN-68 The path-only walk stops at a PathPrefix subrouter or a same-template route, so a request the page serves logs its code: revised API contract

Round 16:
- GOAL-28 The first-segment startup check serves no goal or Delivery bullet and cannot deliver its property: revised API contract
- GOAL-29 'Starts with that page's first segment' has no stated boundary: revised API contract
- BLD-37 The logged-path match does not say which path string it reads: revised API contract
- BLD-38 Do other page routes count as 'any other route', and which listed route wins when two match: revised API contract
- BLD-39 The startup check names dispatch-answered public paths but reads only mounted routes: revised API contract
- BLD-40 'Fixed text' and 'first segment' undefined for mixed segments, string prefixes and case: revised API contract
- QLT-46 First-segment check: do other pages and a page's own routes count: revised API contract
- QLT-47 Owning the whole first segment is stricter than the masked prefix needs and bans every /v1 route: revised API contract
- QLT-48 The router.go row says the connector design's mount mounts metadata routes and returns the page list: revised Fit with existing features
- QLT-49 The startup check has no named home or mechanism and adopts the walk the connector design rejected: revised API contract
- QLT-50 The router.go row says app.Spec and path pairs are unchanged, yet a new startup panic applies: revised Fit with existing features
- SEC-33 The logged path never names the path form it reads; from RequestURI or EscapedPath a page-served /invite%2F<cap> logs its code: revised API contract
- FUN-69 Pages go last lost its only test: revised How we'll know it works
- FUN-70 An API route at a static page's path under another method gets the page's logged path: revised API contract
- FUN-71 First-segment check: open whether other pages count and whether it compares whole segments: revised API contract

Round 17:
- GOAL-30 The first-segment panic guards only the '/' prefix; a page at /v1/{id} masks the whole API and is allowed: revised API contract
- QLT-51 The Match probe on template text misses a page and an API route that share a constrained variable: revised API contract
- QLT-52 Two named registration mistakes lost their mechanism: a page at the connector path, and another route at the callback: revised API contract
- QLT-53 The page probe is said to be the connector design's clash check but uses the opposite rule on a method mismatch: revised API contract
- QLT-54 The logged-path list and its matcher have no named type, function or home: revised API contract
- QLT-55 The first-segment check stops a page masking '/' but not /v1/{id}; 'never masks the whole app' is too strong: revised API contract
- BLD-41 What mountPages returns for the public check: the logged-path list holds no route identity: revised Fit with existing features
- BLD-42 'Wiring web sign-in' mounts the callback in the connector design's mount function; the router.go row mounts it in mountPages: revised API contract
- BLD-43 The Match probe runs only before each page: the callback, the connector path and a page that shadows the callback are not covered: revised API contract
- BLD-44 The probe claims to stop 'a page an earlier route would serve', but a literal-template probe misses constrained variables: revised API contract
- BLD-45 W18 says router.go passes WebCallback 'the same field'; mountPages' parameter list has no field to read: revised How we'll know it works
- BLD-46 W22's zero-allocation case returns prefix + '…', which allocates unless precomputed: revised API contract
- SEC-34 Cleaning replaces the raw path: /invite/<code>/.. and /invite/<code>%2F.. clean to /invite and log the code: revised API contract
- FUN-72 Cleaning decides the logged path but sites log the raw path: /invite/<code>/.. logs its code: revised API contract
- FUN-73 G1 cannot pass on W22's new cases, and the router's 301 echoes the code in Location: revised Goals, non-goals, anti-goals
- FUN-74 Three revision-17 rules have no test that tells them from simpler ones: revised How we'll know it works
- FUN-75 Does a page whose template serves /auth/web/callback stop startup?: revised API contract

Round 18:
- GOAL-31 The router's 301 puts a page capability in Location, which anti-goal 3 lists; the stated reason reaches only token holders: revised Goals, non-goals, anti-goals
- GOAL-32 Goal 4's Done list includes W22 and W24, which only the second PR can pass: revised Goals, non-goals, anti-goals
- QLT-56 Handler() runs router.Match, but App holds no router: revised Fit with existing features
- QLT-57 The shared path-pair parser helper has no stated signature, yet pages need routes back, a verb filter and wrapping: revised Fit with existing features
- QLT-58 timeoutBudget is a mutable package variable read at NewApp and at Handler(), so the two readers can disagree: revised Fit with existing features
- SCL-20 Hot paths still states revision 17's logged-path cost: revised Scaling
- BLD-47 The 301 is justified by an invitee's doubled-slash link, but an unclean path gets 401 without a token: revised API contract
- BLD-48 Delivery §2 still names a TimeoutMW field; no Decisions line lists the package variable: revised Delivery
- BLD-49 How takePages decides two page paths are the same template is not stated, and patterned variables nest braces: revised API contract
- BLD-50 Only the callback gets a probe for a page template that would serve its path: revised API contract
- SEC-35 Raw-then-cleaned still logs the code when both forms miss: //invite/<code>/..: revised API contract
- SEC-36 Under UseEncodedPath a page written escaped is served, and logPath misses its decoded path: revised API contract
- FUN-76 The 301 carve-out's reason is refuted by W22: an anonymous browser on //invite/<code> gets 401: revised API contract
- FUN-77 Routes promises 401 for /invite/a%2Fb, but pages inherit A16's UseEncodedPath and then serve it publicly: revised API contract
- FUN-78 Raw-first order and the probe's request form have no test that tells them from another reading: revised How we'll know it works

Round 19:
- GOAL-33 Goal 4 says the sibling designs read the logged path; they read only the page mark: revised Goals, non-goals, anti-goals
- GOAL-34 Four unclean-path rules grew on goal 6; one front rule meets the success line: revised API contract
- GOAL-35 The reserved-path panic now reaches templates that cannot shadow anything: revised API contract
- QLT-59 The unclean-path 404 follows mux's redirect condition, which depends on a router flag Handler() cannot read: revised Fit with existing features
- QLT-60 The unclean-path 404 has no named home, no carrier for the page flag, and an open no-pages case: revised Fit with existing features
- QLT-61 The percent-sign check needs a brace-depth scan the design does not name: revised API contract
- SCL-21 Hot paths omits the inner-end 404 check and understates path.Clean's cost: revised Scaling
- BLD-51 The 404's unclean test is mux's condition in one place and a decoded-path scan in another: revised Fit with existing features
- BLD-52 The inner-end 404 needs the page flag, but pagectx carries only the logged path: revised Fit with existing features
- BLD-53 The public-route set is typed map[*mux.Route]struct{} but must yield each route's regexp: revised Fit with existing features
- BLD-54 Three revision-19 startup rules have no Decisions line: revised Decisions
- SEC-37 The 301 kept for page-false paths holds the code under UseEncodedPath and echoes the query: revised Fit with existing features
- FUN-79 Under UseEncodedPath mux tests the escaped path and the 404 rule the decoded one: revised How we'll know it works
- FUN-80 A dot segment filling a variable is public; the stated 401 is wrong: revised API contract
- FUN-81 Under a mount that sets StrictSlash, /invite/<code>/ is public with the code in Location: revised Fit with existing features
- FUN-82 Does an unclean callback path get the 404: page route or listed route?: revised Fit with existing features
- FUN-83 A page whose fixed text holds a space or a non-ASCII letter serves nothing under UseEncodedPath: revised API contract

Round 20:
- GOAL-36 Goal 6 promises no router redirect in an app with pages; W11 keeps one: revised Goals, non-goals, anti-goals
- GOAL-37 The page-path character allowlist refuses pages that leak nothing, in every app: defended: a page that some app can never reach is a registration mistake, and every registration mistake stops startup
- GOAL-38 §1 still ships pagectx.IsPage, which no sibling design reads: revised Delivery
- QLT-62 'No response is a router redirect' is false: StrictSlash routes and a path with no leading slash still get mux's 301: revised Goals, non-goals, anti-goals
- BLD-55 The StrictSlash reset is 'before the first page' in one place and 'before its first route' in another: revised Fit with existing features
- BLD-56 Goal 6 and Security promise no router redirect; W11 expects the mount's own StrictSlash redirect: revised Goals, non-goals, anti-goals
- BLD-57 What logPathMW stores for an empty logged path is not stated: revised Fit with existing features
- SEC-38 unclean omits mux's empty-path rewrite: an absolute-form request still gets mux's 301 with the code: revised API contract
- SEC-39 StrictSlash reset before the first page or the first route: a callback-only app echoes the code: revised Fit with existing features
- FUN-84 unclean() omits two of mux's cleanPath conditions: GET * and absolute-form requests: revised API contract
- FUN-85 A callback-only app keeps the mount's StrictSlash and 301s the code to anyone: revised Fit with existing features
- FUN-86 An unclean page template starts, serves nothing, and its intended link logs the code: revised API contract
- FUN-87 W29 and part of W24 use WithLogPath, which moved to §2, yet stay in §1: revised How we'll know it works
- FUN-88 The character rule is tested on one side only: revised How we'll know it works
- FUN-89 A 404 on every unclean path breaks routes a SkipClean mount serves: revised Fit with existing features

Round 21:
- GOAL-37 The reply defends refusing unreachable pages, but the allowlist also refuses pages that every client can reach: `@ + $ & , : ; =`: revised API contract
- GOAL-39 Goal 6 says an unclean path 'gets a 404 with no Location' in every app with a page; the SkipClean branch serves such paths: revised Goals, non-goals, anti-goals
- GOAL-40 Goal 6 and Security still promise that no Location holds a page capability, then name a redirect that can: revised Goals, non-goals, anti-goals
- GOAL-41 The SkipClean branch (`App.skipClean`, a `mountPages` return value, a conditional wrapper, a W22 case) serves a flag no app here sets: revised Fit with existing features
- GOAL-42 W29's logged-path case ships in §2 and appears in no goal's Done list: revised Goals, non-goals, anti-goals
- QLT-62 Goal 6 still promises a 404 for every unclean path and no capability in any Location; Security and the Handler() row now say otherwise: revised Goals, non-goals, anti-goals
- QLT-63 router.go row says mountPages 'returns nil for both' but it now returns three values; the no-page case of skipClean is not stated: revised Fit with existing features
- QLT-64 Under a SkipClean mount a token holder's unclean page path reaches the page controller; the design does not say whether that is accepted: revised Fit with existing features
- BLD-58 Revision 21's SkipClean carve-out contradicts four unqualified 'every unclean path gets a 404' statements: revised Fit with existing features
- BLD-59 Goal 6 says 'no page or callback route redirects' and 'no `Location` holds a page's capability'; the design builds redirecting routes and names a redirect that can hold one: revised Goals, non-goals, anti-goals
- SEC-40 'Only a patterned variable' is false: unpatterned StrictSlash routes under a page prefix pass the probe and 301 the code: revised API contract
- FUN-90 'Only a patterned variable' can put a kept StrictSlash redirect under a page prefix is false; no W case pins it: revised API contract
- FUN-91 Under SkipClean, goal 6's 404 for every unclean path is false, served routes lose instance, and W22's case cannot fail: revised Fit with existing features

Round 22:
- INF-27 HKDF-SHA256 has no named implementation or version, yet Libraries says 'None new': revised Infrastructure and dependencies
- INF-28 No monthly cost total is computed from the Scaling load and the unit prices: revised Infrastructure and dependencies
- GOAL-37 Allowlist now matches net/url, but still refuses `! ' ( ) *`, which browsers send bare and nothing leaks: revised API contract
- GOAL-43 Anti-goal 'a redirect that shows a capability' has no exception, yet goal 6 and Security accept a hidden-router redirect that can: revised Goals, non-goals, anti-goals
- QLT-65 The StrictSlash walk always finds the framework's own /health route, so W11's 'adds no route' case panics and the reset is dead code: revised Fit with existing features
- BLD-60 The StrictSlash walk panics on `/health` in any app whose mount turns the flag on, so W11's 'adds no route' case cannot start: revised Fit with existing features
- FUN-92 W11's no-route StrictSlash mount cannot start: newRouter makes /health after it, and the walk panics on it: revised How we'll know it works
- FUN-93 A hidden router with no StrictSlash still 301s the invite code into Location; Security names only StrictSlash: revised Security
- FUN-94 W13 tests the character rule's refused side only for %, space, !, ( ) and non-ASCII: ?, #, ', * and controls lack cases: revised How we'll know it works

Round 23:
- QLT-66 The strict-route message is said to name the first route 'in the order routes were made'; Walk is depth-first, so a subrouter's later route is named first: revised API contract
- FUN-95 Under UseEncodedPath the page probe escapes the newly allowed ! ' ( ) * [ ], so an identical earlier route passes startup: revised API contract

Round 24:
- QLT-67 The probe's stated miss for patterned variables now holds only on the default router; under UseEncodedPath the same pair panics, unstated and untested: revised API contract

Round 25:
- QLT-68 'A patterned variable escapes on the default router' is false for patterns that accept the template's braces (`.+`); the pair panics on both mounts and W13 omits it: revised API contract
- FUN-96 'An escape, on either mount, leaves the page behind a token-gated route' is false when the earlier route is a page, and no test pins it: revised API contract

Round 26:
- GOAL-44 Revision 26 spends a rule, three pattern classes and three tests on a probe the design calls incomplete, for a case no app here has: defended: a page no browser can reach is a registration mistake and each one stops startup; the classes are the probe's stated limit, pinned so the text stays true
- FUN-97 An app.Spec route with the same patterned template as a page escapes the probe on both mounts; 'path and method equal … stops startup' is false: revised API contract

Round 27:
- BLD-61 W13's '/about POST page' case says only the POST probe finds it; the exact check now finds it first: revised API contract
- BLD-62 The order of mountPages' checks is unstated, so W13's per-rule messages cannot be written for inputs that trip two rules: revised API contract
- GOAL-45 Delivery section 2 does not list the exact path-regexp and method check revision 27 adds: revised API contract
- QLT-69 'The first is exact and catches the page an earlier route hides whole' is false: a wider earlier pattern hides a page whole and escapes both checks: revised API contract
- QLT-70 The exact check refuses a Headers/Queries/Schemes/MatcherFunc-narrowed route at the page's path and method; the cost is stated, the choice is not justified: revised API contract
- FUN-98 The exact check now catches W13's /a!b and /x[1] pairs first, so no test fails if the probe drops RawPath: revised API contract

Round 28:
- GOAL-46 The probe's reason, 'a hidden page fails Pages are public', applies most to the patterned pages it misses; revision 28 spends a class and three tests documenting them: defended: the miss cases are rows in tables W12 and W13 already have, and they keep the stated limit true
- QLT-71 The probe's stated reason ('each one stops startup') is contradicted by the stated misses beside it, and app/CLAUDE.md's rule is left unreconciled: revised Fit with existing features
- QLT-72 app/page/CLAUDE.md advice 'put no patterned route ahead of a page at the same path' cannot be followed: pages are always mounted last: revised API contract
- QLT-73 Two sentences misstate the probe's reach: 'a static path or an unpatterned variable' and 'or a wider one, escapes on both mounts': revised API contract

Round 29:
- BLD-63 The app/CLAUDE.md exception is worded wider than the probe's miss: 'equals or covers' includes pairs the probe stops: revised Fit with existing features
- QLT-74 The app/CLAUDE.md exception says an earlier route that 'equals or covers' a page's path is not reported; the design's own cases show most such routes are reported: revised Fit with existing features
- QLT-75 Line 653 still cites app/CLAUDE.md as saying every registration mistake stops startup, which the new exception contradicts: revised API contract
- FUN-99 'that test finds every hidden page' is false: a later page that an earlier, wider page hides whole still answers 200 without a token, from the wrong page: revised API contract

Round 30:
- FUN-100 'That test finds every hidden page' holds only for whole hiding: a page partly hidden by a token-gated route passes the one-request test: revised API contract

Round 31:
- GOAL-47 Goal 2 'public by construction' is not what revision 31 delivers: a page can stay hidden with no startup report, and the stated miss rests on an unchecked advice line: revised Goals, non-goals, anti-goals
- QLT-76 The revised test advice selects earlier routes 'under the same fixed prefix', but a route with a variable in the prefix also hides part of a page: revised API contract

Round 32:
- BLD-64 Goal 2 says a page is public on every request the router sends to it; Handler() and Routes make some of those requests non-public: revised Goals, non-goals, anti-goals

Round 33:
- GOAL-48 Goal 2 says every path but a matching page keeps default deny; the callback is public too: revised Goals, non-goals, anti-goals

Round 34:
- FUN-101 Goal 2 denies escaped-slash paths at the callback, but on the default router /auth/web%2Fcallback is public and untested: revised API contract

Round 35:
- BLD-65 Decisions summary still says an encoded slash is never public, against the revision-35 rule: revised Decisions
- GOAL-49 Decisions bullet still says an encoded slash is never public, against revision 35's goal 2: revised Decisions

Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 36

Round 36:
- BLD-66 publicTimeout's Buffered call: logger argument not stated, and it changes panic behaviour: revised Fit with existing features
- BLD-67 Type-only log lines: the field key for the error type is not named: revised Fit with existing features
- BLD-68 Hot paths still lists three per-request steps and one public check; publicTimeout adds a fourth and a second isPublic: revised Scaling
- GOAL-50 publicTimeout is delivered under no goal or anti-goal: revised Goals, non-goals, anti-goals
- GOAL-51 Is a fourth Handler() wrapper worth it against leaving the websocket bypass alone?: revised Decisions
- GOAL-52 Type-only masking widened from Problem's line to all five Controller lines; Why does not justify the extra four: revised Decisions
- GOAL-53 The Page to PageNo fixture rename is in no Delivery part, and C1 carries its exception into §1: revised Delivery
- QLT-77 publicTimeout's call to pkghttp.Buffered leaves its log argument unstated: revised Fit with existing features
- QLT-78 Three passages still describe the pre-revision-37 logging rule and budget sharing: revised Security
- SCL-22 Hot paths still list three per-request steps; publicTimeout adds a second isPublic (Match + scans) that is not costed: revised Scaling
- SCL-23 isPublic is evaluated twice per request on an unchanged path; computing it once is not considered: revised Fit with existing features
- FUN-102 publicTimeout's Buffered logger is unstated; every page panic now skips TimeoutMW, so the Recover claim is unanchored: revised Fit with existing features
- FUN-103 W22's new five-log-line case names no route or request that makes Upgrade, ParseParams, ParseBody or Respond fail: revised How we'll know it works

Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 39
