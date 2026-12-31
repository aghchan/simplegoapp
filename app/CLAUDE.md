# app/ — DI container + router

## Expected flow

Startup: main.go gets host and port from `app.ListenAddr` (reads `HOST` and
`PORT`), then passes routes and constructors to `NewApp`:

1. `takeMCP` takes the `app.MCP` entry, if any, out of the routes slice,
   `takeWebApp` the `app.WebApp` entry, `takeAppSignIn` the `app.AppSignIn`
   entry, and `takePages` the `app.Page` entries and the `app.WebSignIn` entry,
   raising the mistakes the slice alone shows.
2. resolver.go topo-sorts (Kahn) and calls each constructor once.
3. `newRouter` injects singletons into controller fields by type and mounts
   the app's routes, then `/health`.
4. `mountConnector` checks the `app.MCP` entry, injects its tool sets and adds
   `POST <path>` serving `mcp.NewHandler`, returning that route.
5. `NewApp` copies `timeoutBudget` into `budget`, and `mountPages` checks
   that web sign-in and an `app.WebSignIn`, `app.WebApp` or `app.AppSignIn`
   entry go together, then mounts each page in slice order;
   `GET /auth/web/callback` (built with `budget`), with `app.WebSignIn` or
   `app.WebApp`; `GET /auth/web/start`, with `app.WebApp`; the three session
   routes, with `app.WebApp` or `app.AppSignIn`; and the three `/auth/app/`
   routes, with `app.AppSignIn`. Last, with `app.WebApp`, `mountWebApp` calls
   `dist`, loads the export and makes the web app the router's not-found
   handler. It returns the logged-route list, `isPublic` and `isWebApp`; all
   nil, with the router untouched, when there is no page and no entry, and
   `isWebApp` nil without `app.WebApp`.
6. `App` keeps `mount`'s result as `inner` (the router, or, with
   `auth.NewService` registered, the public-path dispatch that answers
   `/health` and the metadata paths itself), `connectorMatch`'s
   `isConnector`, `logged`, `isPublic`, `isWebApp`, `sessions` (set with an
   `app.WebApp` or `app.AppSignIn` entry) and `budget`, then runs migrations.

`Handler()` wraps `inner` in the middleware chain, plus the four page
wrappers when `isPublic` is set and `webAppSkip` when `isWebApp` is, and
`Run()` serves it.

The router's order is load-bearing: the app's routes, the connector, the pages,
the web callback, `app.WebApp`'s sign-in start, the session routes, then
`app.AppSignIn`'s three. A page never takes a path an earlier route serves, and
a route that wins the match before a page is never public.

## Resolver rules (resolver.go)

- Constructors: non-variadic, exactly one interface/pointer return.
- `logger.Logger` and the config map are builtins — never register providers
  for them (startup error).
- Duplicate providers: last registered wins deterministically; the overridden
  constructor never runs (use to swap fakes in after defaults).
- Init order is registration order among independents — fully deterministic.
- postgres.NewService is mandatory (migrations run at startup).
- `auth.NewService` is optional. When registered, `NewApp` panics if a
  `SetAuthMiddleware` hook is also set, and two rules hold:
  - Public are `/health`, the metadata paths, the pages (`app.Page`),
    `/auth/web/callback`; with `app.WebApp`, `GET /auth/web/start` and
    `GET`/`HEAD` on a path no route serves outside `app.ReservedPaths`; and,
    with `app.AppSignIn`, `GET /auth/app/start`, `GET /auth/app/callback` and
    `POST /auth/app/token`.
  - Every other route needs a caller: it accepts a connector's bearer token; with
    `app.WebApp`, a session cookie; or, with `app.AppSignIn`, an app session
    token. The connector's own path accepts the connector's token only.

  When not registered, it logs
  `auth: not registered, every route is public`.

## Router rules (router.go)

- Seven entry kinds in the routes slice: `app.Spec(ctrl, mount)` for
  generated APIs (exempt from the verb-method rule), `"path", &Ctrl{}`
  pairs whose exported fields are injected and verb-named methods
  (GET/POST/PUT/DELETE/SOCKET) become routes, `app.MCP(path, info,
  toolSets...)`, the connector, `app.Page(path, &Ctrl{})`, a server-rendered
  page, `app.WebSignIn(&result)`, the web sign-in result,
  `app.WebApp(dist)`, the web export with web sessions, and
  `app.AppSignIn()`, a phone app's sign-in with phone sessions.
- `app.WebApp(func() fs.FS)`: at most one entry. It needs `auth.NewService`,
  `auth_client_id` and `&auth.Session{}` in the models, and works with or
  without `app.WebSignIn`. `dist` is called once, at mount, after the config
  is loaded, so it can read the app's config struct. `mountPages` calls
  `EnableWebSessions` and mounts `GET /auth/web/start` (public, under the page
  mark), `GET /auth/session`, `POST /auth/signout` and
  `POST /auth/signout-all` (guarded). Startup refuses an earlier route on any
  of them, or on `/signin`, the web app's own sign-in screen, under any
  method; app/page/CLAUDE.md lists the messages in order. pkg/webapp/CLAUDE.md
  says what the export's answers hold.
- `app.AppSignIn()`: at most one entry. It needs `auth.NewService`,
  `auth_client_id`, `auth_app_redirect_uri` and both `&auth.Session{}` and
  `&auth.Handoff{}` in the models, and works with or without `app.WebApp`.
  `mountPages` calls `EnableAppSignIn` and mounts `GET /auth/app/start`,
  `GET /auth/app/callback` and `POST /auth/app/token` (public, under the page
  mark) and the three guarded session routes above, once when both entries are
  there. A page beside it also needs `app.WebSignIn` or `app.WebApp`, or startup
  stops: a page's `BeginWebSignIn` sends the browser to
  `/auth/web/callback`, which this entry does not mount, and startup cannot see
  whether a page calls it. Startup refuses an earlier route on any of the six
  paths under any method. Read "Phone sign-in" in pkg/auth/CLAUDE.md before
  registering it on a deploy that people use.
- A web app request (`isWebApp`) is a `GET` or `HEAD` outside
  `app.ReservedPaths` on a path no route serves under any method. It needs no
  caller, reads no cookie and gets the web app. Every other miss is today's:
  the auth slot's `401`, then the `404` or `405` problem. Two rules keep it
  narrow:
  - It reads `RouteMatch.MatchErr`, never `Match`'s boolean, which is true for
    a miss and for a method mismatch alike. A miss that names a route is a
    subrouter's, answered by that subrouter's own `NotFoundHandler`, so it
    stays guarded.
  - `routed` asks the router again under every other method, since `mux`
    reports a method mismatch as a plain miss once any one matcher of a later
    route passes (a subrouter repeats its prefix in each of its routes). A path
    it finds served stays guarded and gets the `405` with a caller. With
    `app.WebApp` or `app.AppSignIn`, the startup checks of the web callback and
    the other `/auth/` routes ask the same way, as `/signin`'s does.
  A `NotFoundHandler` a mount sets on the root router is replaced.
- `app.ReservedPaths(routes)` returns, as regular expressions, what the web
  app never answers: `/v<n>`, `/auth/`, `/.well-known/`, `/health` and the
  connector's path, the last quoted. It reads the slice alone and works
  without `app.WebApp`, for a development proxy to share. A new framework
  route outside these goes on the list.
- `app.Page`: the controller is a pointer to a struct whose exported fields
  are injected and whose value-receiver `GET` and `POST` serve the page
  without a token (a pointer-receiver `GET` is not found, as for a path
  pair). The request's context carries the page mark (`pagectx.Mark`), the
  body is capped at 64 KiB, and a `POST`'s form is parsed into `r.PostForm`
  before the controller runs (`413 request body too large`, `415 form body
  must be application/x-www-form-urlencoded`, `400 malformed form body`).
  `takePages` and `mountPages` stop startup on each page or web sign-in
  registration mistake; app/page/CLAUDE.md lists their messages in order.
- The page clash check probes the router with the page's template text as the
  path, once per method the page has; a route of another method is no clash (a
  `GET /about` page beside an API `POST /about`). It tests that one path, so an
  earlier route, an earlier page included, whose pattern rejects the template
  text is not reported and serves every path it matches in place of the page
  (`GET /invite/{id:[0-9a-f]{32}}` beside a page at `/invite/{code}`), with
  sign-in still applied to it. The probe carries no host, header or query and
  goes over plain http, so, as for the connector's, a route whose `Host`,
  `Headers`, `Queries`, `Schemes` or `MatcherFunc` condition it fails is not
  seen either. The web callback's check probes `/auth/web/callback` with the
  same bare request: under every method with `app.WebApp` or `app.AppSignIn`, so
  it counts a route of any; with `app.WebSignIn` alone with one `GET`, which,
  like the connector's probe, can miss a route of another method only. Widening
  that one would stop an app that starts today.
- In an app with a page or a sign-in entry, a path `mux` would clean (`unclean`:
  empty, no leading `/`, `//`, `/./`, `/../`, or ending in `/.` or `/..`)
  gets the `404` `no such route`, with no `Location` and no `instance`, where
  an app without them gets `mux`'s `301`. It holds under a `SkipClean(true)`
  mount too, so a route such a mount serves on an unclean path
  (`/fetch/http://x/`) is not reached.
- `app.MCP`: at most one entry, and it requires `auth.NewService`. With
  `ENV=PRODUCTION` it also requires a memory limit (`app.MCP in production
  requires a memory limit: set GOMEMLIMIT=400MiB`, read with
  `debug.SetMemoryLimit(-1)`). Its path starts with `/`, parses as a mux
  route (`app.MCP path <path> does not parse as a route: <error>`; mux
  records a bad template such as `/mcp{` on the route, which then never
  matches), is clean with no `%` (`app.MCP path <path> must be a clean path
  with no %`: mux redirects a path its `cleanPath` changes, such as `/a//b`,
  and matches the decoded path, so `/mcp%2F` is never reached; `/mcp/` and
  `/{x}` are fine), and is never a public path. `mountConnector` checks in
  that order: sign-in, memory limit, `/`, parse, clean, public, clash.
  Tool sets are pointers to structs, injected like controllers
  (app/tool/CLAUDE.md). Its mistakes
  panic at startup: in router.go (`takeMCP` raises `app.MCP registered
  twice`, `mountConnector` the rest), or in `mcp.NewHandler` for a per-tool
  mistake (pkg/mcp/CLAUDE.md).
- The connector clash check (`app.MCP path <path> is already answered by a
  route on the router`) probes the router with a bare `POST` carrying only
  the path, over plain http, and counts a route that answers it under any
  method. So it sees only the routes whose conditions that probe happens to
  meet. A route is not seen when the probe fails one of its `Host`,
  `Headers`, `Queries`, `Schemes` or `MatcherFunc` conditions, for example
  `Host("a.example")` or `Schemes("https")`, and such a route answers the
  requests that meet it instead of the connector, with sign-in still applied.
  The check can also miss a route that answers under another method only: in
  gorilla/mux v1.8.1 a later route whose path matches the probe clears an
  earlier method mismatch before failing on another condition, so `GET /mcp`
  followed by `/{x}` with `Host("a.example")` is not reported.
- Injected fields, on controllers and tool sets alike, must be exported. An
  unexported one panics with `field <Name> of <Type> is unexported; injected
  fields must be exported`.
- Pass the SAME controller pointer to Spec and to HandlerWithOptions inside
  the mount closure — injection targets the Spec argument.
- While sign-in is registered, an app route on `/health` or a metadata path is
  never reached. The dispatch answers `GET` there with the framework's handler,
  and any other method with the `405` problem. Nothing at startup reports such
  a route.
- All registration mistakes panic at startup with named messages; keep it
  that way when editing. The stated misses, each described above, are not
  reported: an app route on `/health` or a metadata path; a route the
  connector's or the callback's probe does not meet; and an earlier route,
  an earlier page included, that the page probe does not meet, whether its
  pattern rejects the template text (`[0-9]+` or `[0-9a-z]+` before a page
  at `/files/{n:[0-9]+}`) or the probe fails one of its conditions. Each
  serves the paths it matches in place of the framework's route, the
  connector, the page or the callback, with sign-in still applied to it.
- Middleware chain order in app.go Handler() is load-bearing (logging outside
  recovery; CORS outside timeout) — do not reorder without reading the rationale
  in docs/superpowers/specs/2026-07-14-api-standard-design.md §5. Its auth slot
  holds the sign-in service's middleware, or `pkghttp.Auth()` when none is
  registered. With `App.sessions` set (an `app.WebApp` or `app.AppSignIn` entry)
  the slot is chosen per request (`sessionAuth`): a request on the connector's
  path, whatever its method, gets `Middleware()`, so neither a session cookie
  nor an app session token is a caller there, and every other request
  `SessionMiddleware()`, which takes a connector's token, with `app.WebApp` the
  session cookie and with `app.AppSignIn` an app session token. The budget is
  the package variable `timeoutBudget` (10 s), which `NewApp` reads once, before
  `mountPages`, into `App.budget`; `Handler()` gives that to `TimeoutMW` and
  `mountPages` to `auth.WebCallback`, so the two cannot disagree. The callback
  refuses a budget under 8 s and ends `SignedIn`'s context at `budget` − 2 s and
  `Failed`'s at `budget` − 1 s, so both end before the `504`. A test that
  replaces `timeoutBudget` after `NewApp` changes neither. Its `TimeoutMW` slot
  holds `pkghttp.TimeoutMW(this.budget)`, or, with an `app.MCP` entry,
  `skipConnector(this.isConnector, pkghttp.TimeoutMW(this.budget))`: a request
  the router hands the connector (`connectorMatch`: the connector's route
  matches it and `router.Match` picks that route first) goes straight on, since
  `pkg/mcp` cuts and buffers it itself with `pkghttp.Buffered` inside its reader
  place; every other request, an app route that shadows the connector path under
  a condition included, keeps `TimeoutMW`. Under `TimeoutMW` a connector answer
  would leave its place once buffered, so a client that does not read would hold
  memory outside the places.
- With a page or a sign-in entry (`App.isPublic != nil`), `Handler()` adds four
  wrappers, and with none of them it adds none, so the chain is the one above:
  - `publicTimeout(this.isPublic, this.budget, timeout)` wraps the whole
    timeout slot, `skipConnector` included. It runs `isPublic`, the
    request's one public check, and stores the answer on the request's
    context under the unexported key type `publicKey`: a public request
    always goes through `pkghttp.Buffered(this.budget, nil)`, since
    `TimeoutMW` lets an `Upgrade: websocket` request past the cut and a page
    needs no token; every other request meets the slot exactly as above.
    `Buffered` derives its context from the request's, and `skipConnector`
    and `TimeoutMW` hand the request on as it is, so the answer reaches the
    auth slot on every path.
  - `logPathMW(this.logged)` wraps the whole chain, outside `RequestID`. It
    stores `logPath` of the request as it arrived with `pagectx.WithLogPath`.
    It must stay outermost: `RequestLogger` and `Recover` read the logged
    path from their own request, so a wrapper further in would leave their
    lines showing the path as sent. A page's own path logs as its template
    (`/invite/{code}`), a miss under a templated page's fixed prefix as
    `/invite/…`, an unclean path that neither places as its cleaned form,
    and any other path has no logged path and logs as before. The rule reads
    the path, never the route that serves it, so an API route at a page's
    path or under its prefix is masked too (pkg/http/CLAUDE.md lists what
    each log site drops).
  - `publicSkip(this.isPublic, authMW)` fills the auth slot around whichever
    layer it would hold. It reads the answer `publicTimeout` stored and runs
    `isPublic` itself only when none is stored, which `Handler()` never
    produces; a missing answer is never taken as public. A request is public
    when its decoded path is clean, `router.Match` picks one of the routes
    `mountPages` mounted, method included, and that route's regexp matches
    the decoded path too; it goes
    straight on, so a page never sees a verified caller, token or not. Every
    other request goes through the layer unchanged: a wrong method, a
    trailing slash, an encoded slash in a variable under a `UseEncodedPath`
    mount, an earlier route that wins the match.
  - `uncleanNotFound` wraps `App.inner` and answers an unclean path with
    `notFound` (the rule above). It reads only `r.URL.Path`.
- With `app.WebApp` (`App.isWebApp != nil`), `webAppSkip` wraps the timeout
  slot outside `publicTimeout`: a web app request goes past `TimeoutMW` and
  `Buffered`, which would copy each file, with `true` stored under
  `publicKey`, so `publicSkip` sends it past the auth slot. It still passes
  `uncleanNotFound`: an unclean path no route serves, outside the reserved
  ones, is a web app request, so it gets the `404` with or without a caller.
  The not-found handler asks `isWebApp` too, since a miss that is not a web
  app request, a reserved path's among them, also ends there.

## Tests

End-to-end tests use `NewApp` with a fake `postgres.Service` and a `local.yml`
written after `t.Chdir`. They swap `newLogger` for a recording logger and call
`Handler()`; tokens come from `authtest`. Connector tests (connector_test.go)
build with `buildConnectorApp`, which records key/value log lines in a
`kvLogger`, and send MCP requests with `mcpPost`. Page tests build with
`buildPagesApp` (pages_helpers_test.go), which also declares the web sign-in
keys, with a nil `webSettings` for web sign-in off and a nil issuer for an app
with no `auth.Service`; `newPagesBed` (pages_routing_test.go) adds a token and
returns each answer with the log lines its request wrote. Web app tests build
with `newWebApp` (webapp_helpers_test.go), over a `countingPostgres` or, for a
live session, `newSessionDB` and `newSessionCookie` (real Postgres,
pkg/postgres/postgrestest). A test of whole sign-ins uses `newWebAppBed`:
`authtest`'s fake WorkOS behind it, and a check at its end that no secret left
its carrier and every session answer is `no-store`; name a new secret with
`secret`. `webAppOptions.phone` adds `app.AppSignIn`, and the bed's
`phoneSignIn` runs a whole phone sign-in and returns its token. A test that
replaces `timeoutBudget` sets it before `NewApp` and restores it in `t.Cleanup`.
`TestD6MemoryLimit` sets the process's memory limit and restores it; no test
here uses `t.Parallel`.
