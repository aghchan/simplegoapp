# app/ — DI container + router

## Expected flow

Startup: main.go gets host and port from `app.ListenAddr` (reads `HOST` and
`PORT`), then passes routes and constructors to `NewApp`:

1. `takeMCP` takes the `app.MCP` entry, if any, out of the routes slice,
   `takeWebApp` the `app.WebApp` entry, `takeAppSignIn` the `app.AppSignIn`
   entry, and `takePages` the `app.Page` entries and the `app.WebSignIn` entry,
   raising the mistakes the slice alone shows.
   The config is loaded and `pkghttp.NewLimits` reads its `limit_*` keys before
   any constructor runs, so a bad limit stops startup first.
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
   `app.WebApp` or `app.AppSignIn` entry), `budget`, `limits` and the one
   `address` and one `subject` limiter, which every `Handler()` shares, then runs
   migrations.

`Handler()` wraps `inner` in the middleware chain, plus the four page
wrappers when `isPublic` is set and `webAppSkip` when `isWebApp` is, and
`Run()` serves it ("Run" below).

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
- Middleware chain order in app.go Handler() is load-bearing — do not reorder
  without reading the rationale in
  docs/superpowers/specs/2026-07-14-api-standard-design.md §5 and "Fit with
  existing features" in 2026-12-25-server-limits-design.md beside it. Outermost
  first:

  | Layer | Why there |
  |---|---|
  | `logPathMW`, with a page or a sign-in entry | every layer reads the logged path from its own request |
  | `BodyGrace` | outside every layer that wraps the writer: inside `statusWriter`, which does not unwrap, it does nothing |
  | `RequestID`, `RequestLogger`, `Recover` | logging outside recovery |
  | `CORS` | outside timeout; it answers a preflight before any limit |
  | `CallerAddress`, the address limiter | ahead of sign-in, outside the timeout slot |
  | `webAppSkip`, with `app.WebApp` | a file meets neither the cut nor a size limit |
  | the timeout slot: `TimeoutMW`, then `LimitSizes` | sizes ahead of sign-in, since a declared length costs nothing to refuse, and inside the slot's wrappers |
  | the auth slot | |
  | the subject limiter | it needs the verified caller |
  | `App.inner` | |

  Its auth slot holds the sign-in service's middleware, or `pkghttp.Auth()`
  when none is registered. With `App.sessions` set (an `app.WebApp` or
  `app.AppSignIn` entry) the slot is chosen per request (`sessionAuth`): a
  request on the connector's path, whatever its method, gets `Middleware()`, so
  neither a session cookie nor an app session token is a caller there, and every
  other request `SessionMiddleware()`, which takes a connector's token, with
  `app.WebApp` the session cookie and with `app.AppSignIn` an app session token.
  The budget is the package variable
  `timeoutBudget` (10 s), which `NewApp` reads once, before `mountPages`,
  into `App.budget`; `Handler()` gives that to `TimeoutMW` and `mountPages`
  to `auth.WebCallback`, so the two cannot disagree. The callback refuses a
  budget under 8 s and ends `SignedIn`'s context at `budget` − 2 s and
  `Failed`'s at `budget` − 1 s, so both end before the `504`. A test that
  replaces `timeoutBudget` after `NewApp` changes neither. Its timeout
  slot holds `pkghttp.TimeoutMW(this.budget)` with `pkghttp.LimitSizes`
  directly inside it, whose buffer it bounds. With an `app.MCP` entry
  `skipConnector(this.isConnector, …)` wraps the two together: a
  request the router hands the connector (`connectorMatch`: the connector's
  route matches it and `router.Match` picks that route first) goes straight
  on, since `pkg/mcp` cuts and buffers it itself with `pkghttp.Buffered`
  inside its reader place; every other request, an app route that shadows
  the connector path under a condition included, keeps both. So the connector
  keeps its own 256 KiB each way, and a page or a sign-in route, which
  `publicTimeout` sends past the slot, its own caps. Under
  `TimeoutMW` a connector answer would leave its place once buffered, so a
  client that does not read would hold memory outside the places.
  Between `CORS` and the timeout slot, in every app, are
  `pkghttp.CallerAddress` and then the address limiter's `Middleware`: ahead
  of sign-in, so a refused request costs no token check and no lookup, and
  outside the timeout slot, so a request keeps its place while its answer is
  written and after its `504` until its handler returns. The limiter's `light`
  is `isWebApp`, nil without `app.WebApp`: a web app request spends from its
  address's rate and takes no place. Places bound database connections and
  buffered answers, and a file uses neither, while a browser fetches a page's
  files together, which 8 places would refuse from the 9th on. The check
  matches the request against every route, so the chain runs it once:
  `storeWebApp`, directly outside the address limiter, stores the answer, and
  `App.isWebApp` (`readWebApp`) returns the stored one to the limiter and to
  `webAppSkip`. The not-found handler, which serves a web app file, matches
  again.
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
  slot outside `publicTimeout`: a web app request goes past `TimeoutMW`,
  `LimitSizes` and `Buffered`, which would copy each file, so one larger than
  `limit_response_bytes` is served whole, with `true` stored under
  `publicKey`, so `publicSkip` sends it past the auth slot. It still passes
  `uncleanNotFound`: an unclean path no route serves, outside the reserved
  ones, is a web app request, so it gets the `404` with or without a caller.
  The not-found handler asks `isWebApp` too, since a miss that is not a web
  app request, a reserved path's among them, also ends there.

## The limits (app.go)

A request meets the refusals in this order:

1. `429` for its address, or `503` with every place held, whatever its body or
   token.
2. `413` for a `Content-Length` over `limit_body_bytes`, signed in or not, with
   no token check and no subject token spent.
3. `401`.
4. `429` for its subject.

A chunked body declares no length, so its `413` comes only when the handler
reads past the limit, after all four. An answer over `limit_response_bytes` is
replaced with the `500`. An `Upgrade: websocket` header lifts the 10 s cut on an
app's own route, and none of these.

### The address limit

One address holds at most `limit_address_in_flight` of the app's
`limit_in_flight` places and spends `limit_address_rate`, with
`limit_address_burst` at once. Over its own share it gets the `429`, and with
every place held anyone gets the `503`, whatever the request's body or token.
pkg/http/CLAUDE.md has the keys, the address rule and the rule for a place.

- Not counted (`notCounted`): `GET /health` exactly, another method or a longer
  path being counted; and a request the router hands the connector
  (`isConnector`), whose callers share the addresses of Claude's servers and
  which has its own places in `pkg/mcp`. `CORS` answers a preflight before the
  limit. Everything else is counted: API routes, the sign-in routes of
  `app.WebApp` and `app.AppSignIn`, pages, the callback, websockets and paths no
  route serves. A web app request is counted in the rate alone.
- A websocket holds its place until its handler returns, so an app with sockets
  sets `limit_in_flight` to the sockets it expects open plus its ordinary
  requests. An app whose handler hands the socket on and returns counts it
  itself.
- Three Warn lines, none with an address or a header's value:
  - `limits: no client address header, callers behind a proxy share one
    allowance`, at startup with `ENV=PRODUCTION` and no
    `limit_client_ip_header`.
  - `limits: no memory limit, set GOMEMLIMIT`, at startup with
    `ENV=PRODUCTION`, no `app.MCP` entry and no memory limit. With an entry the
    connector's panic says it instead.
  - `limits: client address header missing or not an address, callers share one
    allowance`, with `header`, the header's name, once an `App`, on the first
    counted request whose named header gave no address.

### The subject limit

One signed-in person holds at most `limit_subject_in_flight` places and spends
`limit_subject_rate`, with `limit_subject_burst` at once, from whatever addresses
they call. Over either they get the `429`.

- It covers a verified caller on the app's own routes and nothing else. The
  connector's requests pass it by (`skipConnector`); `pkg/mcp` has limits for
  each person of its own. A page, the callback, a public path, an app without
  `auth.NewService` and one with a `SetAuthMiddleware` hook have no verified
  subject, so no subject limit.
- A place is kept until the answer is written, though the limiter runs inside
  `TimeoutMW`'s buffer: the address limiter's `Middleware` drops the last hold.
  So an answer that its client does not read keeps both places.
- The share is always below `limit_in_flight`, so with that key at 2 one person
  has one place. A signed-in websocket keeps its place until its handler
  returns, so an app with sockets raises `limit_subject_in_flight` as well.

## Run (app.go)

`Run()` catches `SIGTERM` and `SIGINT`, listens, and hands the listener to
`serve`, which answers on it until a signal comes. A test that calls
`Handler()` meets none of this section.

- `newServer` sets what a connection may take: `limit_header_seconds` for its
  headers, `limit_header_bytes` for their size (net/http allows 4,096 bytes
  more, then answers a plain-text `431` itself, since no handler has run),
  `limit_idle_seconds` between requests, and 15 s each to read a request and to
  write its answer. A late or idle connection is closed with no answer and no
  log line.
- `newServer` also turns off net/http's own answer to `OPTIONS *`, which would run
  outside `Handler()`: with no body grace, count or log line. `*` is then an
  unclean path: a `404` in an app with a page, a `401` with sign-in and no
  token, and mux's redirect in an app with neither.
- `serve` wraps the listener in `pkghttp.LimitListener`, so at
  `limit_connections` a new connection waits in the kernel.
- The stop, in this order: stop catching signals, so that a second one ends the
  process at once; log Info `stopping server`; `Shutdown`, which refuses new
  connections, closes idle ones and waits for the requests in flight. `Run`
  returns when they are answered, so `main` returns and the process exits 0.
  Past `limit_shutdown_seconds` it logs Warn `requests cut at shutdown` and
  returns: those callers see the connection drop.
- A listener that cannot open, or that fails while serving, logs Fatal
  `server stopped` with `error` and exits 1. Before, the error was dropped and
  the process exited 0.
- The stop covers requests and nothing else. A websocket, a handler still
  running after its `504`, and a goroutine an app started end with the process,
  with no notice. So background work keeps its state in the database and is
  resumable; the host may end the process with no signal at all.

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
Limit tests (limits_test.go) build with `newLimitsApp`, whose config declares
every `limit_*` key, and hold requests with `holdRoutes`. A test that needs
several addresses takes them from `apartAddresses`, and one that needs several
signed-in people from `apartSubjects`: two fixed ones share one of the limiter's
buckets in 1 run of 4,096. Both probe the app's limiters, so call them before
anything is held. A body or an answer of a given size is `/v1/size`'s
(`sizedSpec`). `BodyGrace` does nothing in a test recorder, so a test of it needs
a real server.
Tests of `Run` (run_test.go) serve an app with `startApp`, or with `startServe`
when the test ends the serving itself. A test that must see the process end runs
itself again with `child`, and takes its child branch when `LIMITS_CHILD` is set.
