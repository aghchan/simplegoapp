# simplegoapp

Go DI framework + template for spec-first JSON APIs. Full conventions:
docs/BEST_PRACTICES.md. Design specs: docs/superpowers/specs/.

The dev standard lives in `plugins/standard/` (plugin `standard@simplegoapp`).
Owner's one-time setup: claude.ai → Customize → Plugins → Add → Add marketplace
`aghchan/simplegoapp`, Sync automatically on.

`kit/` is the TypeScript package apps build their Expo screens from: see
kit/CLAUDE.md. Reusable Go packages go in `pkg/`; the TypeScript package is
`kit/`.

## Commands

- `make api` — regenerate api/v1/gen.go from openapi.yml (required after any spec edit)
- `make check-api` — fail on codegen drift (CI runs this)
- `make check-kit` — install, type-check, lint and test `kit/` (CI runs this;
  needs Node and pnpm)
- `pnpm --dir kit/fixture run e2e` — the browser tests; needs Chromium, Postgres, a `local.yml`, `AUTH_WEB_SECRET` and `pnpm --dir kit/fixture run export:web` first (kit/fixture/CLAUDE.md)
- `go test ./... -count=1` — datastore integration tests self-skip without their
  Docker containers (start commands are printed in the skip messages)

## The four golden flows

- **New public endpoint:** edit `api/v1/openapi.yml` → `make api` → implement
  the generated `ServerInterface` on a controller → register with `app.Spec`
  in main.go. Never hand-register public API routes; pages use `app.Page`.
  The framework's own routes under `/auth/` and the web app (`app.WebApp`)
  are exceptions. See api/CLAUDE.md.
- **New service:** `Service` interface + unexported `service` struct +
  `NewService` constructor whose params declare its dependencies → add the
  constructor to the service slice in main.go. See domain/CLAUDE.md.
- **New connector tool:** a tool set in `app/tool/<name>/` → `mcp.NewTool`
  per tool → register with `app.MCP` in main.go's routes, with
  `auth.NewService` in the service slice. Never import the SDK. See
  app/tool/CLAUDE.md.
- **New screen:** a route in client/src/app/ over the kit's components and DataView → its queries through the kit's client → a jest test per state, and a Playwright flow when it writes. Never call fetch, style a screen or copy a kit file. See docs/BEST_PRACTICES.md §10.

## Architecture rules

Go style is not restated here — `~/.claude/go-style-CLAUDE.md` owns it,
receivers and comment policy included.

- Errors to API clients are always RFC 9457 problem+json via `apierror` —
  never hand-rolled JSON or `http.Error`; a page renders its own HTML screens
  with `RenderPage`, and errors around it stay problem+json.
- main.go is the only composition root: routes, service constructors, config
  struct, DB models all declared there. The exception: a library's gorm model
  types live in its package; `main.go` registers them.
- Sign-in is `auth.NewService` in the service slice. Public are then `/health`,
  the metadata paths, the pages (`app.Page`), `/auth/web/callback`; with
  `app.WebApp`, `GET /auth/web/start` and `GET`/`HEAD` on a path no route serves
  outside `app.ReservedPaths`; and, with `app.AppSignIn`, `GET /auth/app/start`,
  `GET /auth/app/callback` and `POST /auth/app/token`. Every other route needs a
  caller: it accepts a connector's bearer token; with `app.WebApp`, a session
  cookie; or, with `app.AppSignIn`, an app session token. The connector's own
  path accepts the connector's token only. Handlers read the caller with
  `auth.FromContext` (`ok == false` means no verified caller: refuse).
  **Ownership rule:** sign-up is open, so a valid token only says who the caller
  is, and every record a handler reads or writes is checked against
  `Identity.Subject`. See pkg/auth/CLAUDE.md.
- Pages (server-rendered HTML, `app.Page`) and web sign-in
  (`app.WebSignIn`): see app/page/CLAUDE.md.
- Every directory embodying a distinct pattern carries a CLAUDE.md with the
  context needed to extend it; adding a new pattern includes writing one.
