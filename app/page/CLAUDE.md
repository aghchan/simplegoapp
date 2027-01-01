# app/page/ — server-rendered pages and web sign-in

A page is an HTML screen served without a token: `app.Page(path, &Ctrl{})`
in main.go's routes. Web sign-in lets a person sign in with Google from a
link on a page: `app.WebSignIn(&signin.Result{})` in the routes and
`auth.NewService` in the service slice, with the four `auth_` keys
(pkg/auth/CLAUDE.md, "Web sign-in"). This directory holds only this guide
until an app adds a page. Design:
docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md §2.

## Layout

- One package per page in `app/page/<name>/`, beside `app/controller/` and
  `app/tool/`.
- The controller embeds `pkghttp.Controller`; its exported fields are
  injected by type. Its `GET` and `POST` have value receivers
  (`func (this Invite) GET`): a pointer-receiver method is not found, and
  startup says `has neither GET nor POST`. A page has no `PUT`, `DELETE` or
  `SOCKET`.
- Templates sit beside it under `//go:embed`. The `*Page` is a package-level
  variable beside that line, `var invitePage = pkghttp.NewPage(fs,
  "invite.html")`, so a template that does not parse stops the program when
  it starts.
- The app's `WebSignInResult` lives in `app/page/signin/`: it returns
  redirect paths, an HTTP concern, so it is not domain code.

## Handlers only

- A page and `SignedIn` do HTTP work only and call a domain service for every
  change of state, as `app/controller/` does.
- Every screen of a page, "not found" and "expired" included, is
  `this.RenderPage(w, r, status, page, data)` with the page's own template.
- Errors from before or around the page's code stay problem+json: the
  router's 404 and 405, the form checks' 400, 413 and 415, the address limit's
  429 and 503, `TimeoutMW`'s 504 and `Recover`'s 500. Never write one of them
  as HTML.

## Web sign-in

- Sign-in starts from a link to a path of the page's own whose `GET` calls
  `this.Auth.BeginWebSignIn(w, r, data)`, never from a form: the page's
  `form-action 'self'` blocks the redirect to WorkOS.
- On `auth.ErrCrossSite` (another site, a typed address, no click, an old
  browser) the page shows its link again.
- With `app.WebApp`, a page's `BeginWebSignIn` from a person who already has a
  session ends inside the page's own request: it calls `SignedIn`, or
  `Failed` after a `SignedIn` that fails, and answers `303` to the path
  returned, without WorkOS. In an app with `app.WebApp` and no `app.WebSignIn`
  it returns `auth.ErrWebSignInOff`, although `WebSignInOn()` is true.
- `SignedIn` must be safe to run twice for the same `Subject`: two returns of
  one code can both reach WorkOS.
- `SignedIn` and `Failed` honour their context's deadline; one that ignores
  it runs into the `504`. A page's and the callback's requests are always
  cut at the budget: an `Upgrade: websocket` header does not lift it.
- `Failed`, like `SignedIn`, runs on a context detached from the client's: it
  keeps running after the client has gone, until `budget` − 1 s from the
  callback's start, and any anonymous `GET` to the callback reaches it. Keep it cheap, and never call a paid
  service from it.

## Never spend

- A page or `app.WebSignIn` value never holds `llm.Service`,
  `llm.ChatService` or `decide.Service`; startup refuses such a field.
- Every page request's context, and the callback's, carries the page mark,
  so a paid call through any domain service returns `ErrFromPage`. Read
  `ErrFromPage` as a bug, never as a case to handle.
- A page never starts background work: a `context.Background` escapes the
  mark.
- Middleware an app adds with `r.Use` on the root router runs on page
  requests outside the page mark and before the form checks: it must never
  call a paid service (`llm`, `decide`) or trust the body. Put per-route work
  in the handler instead.

## Inputs

- A capability in a page path (an invite code) holds at least 128 random
  bits: the address limit alone slows a guesser, and only one address of theirs.
- Check each path variable, query value and form field for length and format
  before use, a capability first for its exact length and alphabet, and show
  the page's own not-found screen for a bad one. Under a `UseEncodedPath`
  mount, variables arrive escaped.
- Read query values from `r.URL.Query()` and a `POST`'s fields from
  `r.PostForm`, which the router fills before the page runs and is never nil.
  Never `ParseParams`: it logs query values.
- A body stops at 64 KiB, `GET` included; a `POST` body is form-encoded only
  (`application/x-www-form-urlencoded`, or empty).

## Output

- A page prints no single value over 64 KiB.
- A rendered page stops at 1 MiB; past it the request gets the `500`.

## Paths and routes

- Give each templated page a first segment no API route uses: every route
  under a page's fixed prefix logs masked (`/invite/…`) and its problems lose
  `instance`.
- Give no earlier route (an `app.Spec` route, a path pair, a page listed
  first) a patterned path that equals or covers a page's. Test that each
  page's own response comes back without a token on one path of each form
  its variable takes, among them a path an earlier route can match: startup
  misses an earlier route whose pattern rejects the template text.
- A handler the app writes under a page's prefix never echoes its path in a
  redirect, a body or a log line, sets no `StrictSlash` on a router it
  builds, and strips a prefix so the leading `/` stays
  (`StripPrefix("/invite", r2)`).
- `StrictSlash` on the router or on any route stops startup in an app with a
  page or a sign-in callback, the phone's included. Every unclean path (`//x`,
  `/./`, `/../`) gets the `404` `no such route`, a route a `SkipClean(true)`
  mount serves there included.
- Write by hand the links of a page whose path holds one of `! ' ( ) * [ ]`:
  `net/url` escapes them.

## Local development

`Secure` cookies work on `http://localhost` in Chrome and Firefox; Safari
needs https. A failed local flow logs why the cookie failed: `missing`,
`too large`, `tampered`, `old version` or `expired`.

## Startup messages

`takePages` (router.go) raises, per entry in slice order and in this order:

1. `app.Page path <path>: controller must be a non-nil pointer to a struct, got <type>`
2. `app.Page path <path> must start with /`
3. `app.Page path <path> does not parse as a route: <error>`
4. `app.Page path <path> holds <character>, which a page path's fixed text cannot hold`
   (only the bytes net/url keeps as sent, and no `%`)
5. `app.Page path <path> must be a clean path`
6. `app.Page path <path> has a variable in its first segment`
7. `app.Page path <path>: <type> has neither GET nor POST`
8. `app.Page path <path>: <type> has <PUT|DELETE|SOCKET>; a page has only GET and POST`
9. `field <Name> of <type> is <pkg>.<Type>, which a page or app.WebSignIn value never holds`
   (`llm.Service`, `llm.ChatService`, `decide.Service`, compared as text so
   `app` imports neither package)
10. `app.Page paths <earlier> and <later> are the same template` (variable
    names do not count, patterns do)

Message 1 prints the value's `%T` (`*invite.Page`, or `<nil>`); messages 7
and 8 print the controller's struct type (`invite.Page`).

Two run before it. `takeWebApp` raises `app.WebApp is registered twice` and,
for a nil `dist`, `app.WebApp needs a dist function that returns a file
system`; then `takeAppSignIn` raises `app.AppSignIn is registered twice`.

For the `app.WebSignIn` entry: `app.WebSignIn registered twice`;
`app.WebSignIn value <%T> must be a non-nil pointer to a struct implementing
auth.WebSignInResult`; then message 9 for its fields.

`mountPages` raises, in this order:

1. `app.WebSignIn requires auth.NewService in the service list`
2. `app.WebSignIn requires auth_client_id: web sign-in is off`
3. `app.WebApp requires auth.NewService in the service list`
4. `app.WebApp requires auth_client_id: web sign-in is off`
5. `app.AppSignIn requires auth.NewService in the service list`
6. `app.AppSignIn requires auth_client_id: web sign-in is off`
7. `auth_client_id is set but the routes have no app.WebSignIn entry`, with
   neither `app.WebSignIn` nor `app.WebApp`, and with no `app.AppSignIn` or
   with an `app.Page`: a page's `BeginWebSignIn` needs `/auth/web/callback`,
   which `app.AppSignIn` does not mount
8. `app.WebApp requires &auth.Session{} in the models`
9. `app.AppSignIn requires &auth.Session{} in the models`
10. `app.AppSignIn requires &auth.Handoff{} in the models`
11. `app.WebApp needs a fixed app.MCP path: <path> holds a variable`, or, with
    `app.AppSignIn` and no `app.WebApp`, `app.AppSignIn needs a fixed app.MCP
    path: <path> holds a variable`
12. With a page or any sign-in entry: `StrictSlash is refused in an app with a
    page or the callback: route <path regexp>`, for the router's flag or any
    route's, subrouters included: its `301` copies the path and the query into
    `Location`. "The callback" is the web's or the phone's.
13. Per page, each checked, injected and mounted before the next: `app.Page
    path <path> is a public path`; `app.Page path <path> matches the
    connector path <connector path>`; `app.Page path <path> is already served
    by an earlier route for <METHOD>`; then `injectFields`' messages.
14. With `app.AppSignIn`, from `auth.EnableAppSignIn`: `app.AppSignIn requires
    auth_app_redirect_uri`.
15. With `app.WebSignIn` or `app.WebApp`, `/auth/web/callback is already
    answered by a route on the router`; then `injectFields`' messages for the
    `app.WebSignIn` value; then `auth.WebCallback`'s own (`auth: WebCallback
    budget must be at least 8s`).
16. `<path> is already answered by a route on the router`, in this order: with
    `app.WebApp`, `/auth/web/start`; with `app.WebApp` or `app.AppSignIn`,
    `/auth/session`, `/auth/signout` and `/auth/signout-all`; with
    `app.AppSignIn`, `/auth/app/start`, `/auth/app/callback` and
    `/auth/app/token`.
17. With `app.WebApp`, `/signin is the web app's sign-in screen and is already
    answered by a route`; then `app.WebApp needs a dist function that returns a
    file system`, for a `dist` that returned nil; then `webapp.New`'s own.
