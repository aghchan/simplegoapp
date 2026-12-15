# app/ — DI container + router

## Expected flow

Startup: main.go gets host and port from `app.ListenAddr` (reads `HOST` and
`PORT`), then passes routes and constructors → `takeMCP` first takes the
`app.MCP` entry, if any, out of the routes slice → resolver.go topo-sorts
(Kahn) and calls each constructor once → router.go injects singletons into
controller fields by type → after the router is built, `mountConnector`
checks the entry, injects its tool sets, adds `POST <path>` serving
`mcp.NewHandler` and returns that route, which `connectorMatch` turns into
`App.isConnector` → `mount` returns the router, or, with `auth.NewService`
registered, the public-path dispatch that answers `/health` and the metadata
paths itself → `Handler()` wraps that (`App.inner`) in the middleware chain,
and `Run()` serves it.

## Resolver rules (resolver.go)

- Constructors: non-variadic, exactly one interface/pointer return.
- `logger.Logger` and the config map are builtins — never register providers
  for them (startup error).
- Duplicate providers: last registered wins deterministically; the overridden
  constructor never runs (use to swap fakes in after defaults).
- Init order is registration order among independents — fully deterministic.
- postgres.NewService is mandatory (migrations run at startup).
- `auth.NewService` is optional. When registered, every route except `/health`
  and the metadata paths needs a token, and `NewApp` panics if a
  `SetAuthMiddleware` hook is also set. When not registered, it logs
  `auth: not registered, every route is public`.

## Router rules (router.go)

- Three entry kinds in the routes slice: `app.Spec(ctrl, mount)` for
  generated APIs (exempt from the verb-method rule), `"path", &Ctrl{}`
  pairs whose exported fields are injected and verb-named methods
  (GET/POST/PUT/DELETE/SOCKET) become routes, and `app.MCP(path, info,
  toolSets...)`, the connector.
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
  that way when editing.
- Middleware chain order in app.go Handler() is load-bearing (logging outside
  recovery; CORS outside timeout) — do not reorder without reading the
  rationale in docs/superpowers/specs/2026-07-14-api-standard-design.md §5.
  Its auth slot holds the sign-in service's middleware, or `pkghttp.Auth()`
  when none is registered. Its `TimeoutMW` slot holds
  `pkghttp.TimeoutMW(10*time.Second)`, or, with an `app.MCP` entry,
  `skipConnector(this.isConnector, pkghttp.TimeoutMW(10*time.Second))`: a
  request the router hands the connector (`connectorMatch`: the connector's
  route matches it and `router.Match` picks that route first) goes straight
  on, since `pkg/mcp` cuts and buffers it itself with `pkghttp.Buffered`
  inside its reader place; every other request, an app route that shadows
  the connector path under a condition included, keeps `TimeoutMW`. Under
  `TimeoutMW` a connector answer would leave its place once buffered, so a
  client that does not read would hold memory outside the places.

## Tests

End-to-end tests use `NewApp` with a fake `postgres.Service` and a `local.yml`
written after `t.Chdir`. They swap `newLogger` for a recording logger and call
`Handler()`; tokens come from `authtest`. Connector tests (connector_test.go)
build with `buildConnectorApp`, which records key/value log lines in a
`kvLogger`, and send MCP requests with `mcpPost`. `TestD6MemoryLimit` sets
the process's memory limit and restores it; no test here uses `t.Parallel`.
