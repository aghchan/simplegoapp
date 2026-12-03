# app/ — DI container + router

## Expected flow

Startup: main.go gets host and port from `app.ListenAddr` (reads `HOST` and
`PORT`), then passes constructors → resolver.go topo-sorts (Kahn) and calls
each once → router.go injects singletons into controller fields by type →
`mount` adds the sign-in metadata routes when `auth.NewService` is registered →
`Handler()` wraps the router in the middleware chain, and `Run()` serves it.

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
  `SetAuthMiddleware` hook is also set, or if an app route matches `/health`
  or a metadata path (`mount` panics: `app: route <template> matches sign-in
  public path <path>`). When not registered, it logs
  `auth: not registered, every route is public`.

## Router rules (router.go)

- Two registration styles in the routes slice: `app.Spec(ctrl, mount)` for
  generated APIs (exempt from the verb-method rule), and `"path", &Ctrl{}`
  pairs whose exported fields are injected and verb-named methods
  (GET/POST/PUT/DELETE/SOCKET) become routes.
- Pass the SAME controller pointer to Spec and to HandlerWithOptions inside
  the mount closure — injection targets the Spec argument.
- All registration mistakes panic at startup with named messages; keep it
  that way when editing.
- Middleware chain order in app.go Handler() is load-bearing (logging outside
  recovery; CORS outside timeout) — do not reorder without reading the
  rationale in docs/superpowers/specs/2026-07-14-api-standard-design.md §5.
  Its auth slot holds the sign-in service's middleware, or `pkghttp.Auth()`
  when none is registered.

## Tests

End-to-end tests use `NewApp` with a fake `postgres.Service` and a `local.yml`
written after `t.Chdir`. They swap `newLogger` for a recording logger and call
`Handler()`; tokens come from `authtest`.
