# App standard and Expo starter — Design

- Size: full
- Status: in review
- Revision: 2
- From: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
- Part 2 of the development standard. docs/superpowers/specs/2026-10-24-system-design-flow-design.md:6
  named it "the iOS standard and starter". The owner moved it to one Expo
  app for the web and iOS (2026-12-03), so its language rules are
  TypeScript, not Swift.
- Builds on two approved designs, neither built yet:
  - docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md ("the connector design");
  - docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md ("the pages design").
- Research facts come from
  /tmp/claude-0/-home-user/d87bca90-e16a-5146-933c-5cd3d7981a2f/scratchpad/part2-research.md
  ("the research"), read 2026-12-03. A fact marked **(unverified)** has a
  check in the first Delivery part that needs it.

## What we're building

This part serves a developer building an app on simplegoapp: the owner, or a
Claude session. Through that app it serves the people who use it in a
browser and on an iPhone. The first app is thetraveler.

1. **Sessions in `pkg/auth`.** A person signs in with Google, the only
   sign-in method (owner, 2026-12-03), and stays signed in:
   - in a browser, through a cookie;
   - in the iOS app, through a token kept in the iOS keychain.

   One sign-in serves an app's pages and its web app (owner, 2026-12-03;
   **Shared sign-in**). Sign-out ends one session. Sign-out everywhere
   ends all of a person's sessions.
2. **iOS sign-in through the server.** The app signs in with Google through
   the same WorkOS flow and the same server-held key as the web.
3. **Serving the web build (`app.WebApp`).** The Go server serves the Expo
   web export from its own origin, beside the API.
4. **The kit (`kit/`, package `@simplegoapp/kit`).** Shared TypeScript that
   every app depends on by the framework's git tag:
   - the typed API client;
   - sign-in for each platform;
   - the query cache: in memory on the web, and saved on the iPhone for
     offline viewing;
   - the design tokens and base components, as the UI standard (item 7)
     writes them;
   - the sign-in and account screens.
5. **The starter app (`client/`).** One Expo app that builds for the web
   and for iOS. It has sample screens over this repo's orders API,
   including a web-only screen. Clones copy it, as they copy the Go app.
6. **The standard for TypeScript.** CI jobs, TypeScript blocks in the
   lenses, a TypeScript section in docs/BEST_PRACTICES.md, and a guide in
   each new directory.
7. **The UI design standard (`kit/UI_STANDARD.md`).** One written standard
   for every app's screens (owner, 2026-12-03): the tokens for colour,
   type, spacing, radius, elevation and focus; the component inventory and
   each component's states; the layout rules; and the rule that a screen is
   built only from the kit's components and tokens, with no one-off
   styles. The kit and the starter conform to it, and the design lens and
   tests check screens against it.

The owner set the shape of thetraveler's apps, which this standard must
carry (owner, 2026-12-03):
- One Expo app for the web and iOS.
- The web build holds the planner, a day-column board that exists only on
  the web.
- The iOS build is a view-only itinerary that works offline.

thetraveler's own screens are its design, not this one.

## Why

**Problem.**
- The framework cannot keep a person signed in. The pages design signs a
  browser in once, with "no browser session kept"; it left "browser sessions,
  sign-out and account pages" to this part (pages design, "Non-goals"). The
  connector design left "sign-in for the Expo app (web and iOS)" to this part
  (connector design, "Non-goals").
- No app built on the framework has a client. Nothing generates TypeScript
  from `api/v1/openapi.yml`, nothing serves a web build, and no rule in the
  standard covers TypeScript. The repo's one TypeScript tree, `basetobase/`,
  is the owner's CI tool, not an app on the framework: it is its own Go
  module (basetobase/CLAUDE.md:5) and npm package, and ci.yml skips it
  (.github/workflows/ci.yml:5, 7).
- thetraveler's first version includes the web planner (owner, 2026-12-03),
  so it needs every item above.

**Why now.** The owner's order of work (2026-12-03): the framework code,
then this part, then thetraveler's design.

**Success.** Each row is checked by the tests named (see "How we'll know it
works").

| Requirement | Tests |
|---|---|
| A browser that signs in stays signed in across reloads until sign-out, idle expiry or absolute expiry | S4, S9, S11, E1, E2 |
| No script on the page can read the web session | S4 (cookie flags), E6 |
| Another site cannot use the web session | S10 |
| The iPhone app signs in through the server, and only the app that started a sign-in can finish it | N1-N11, I2 |
| Google is the only way to sign in | S1, N1, E1 |
| One sign-in serves the pages and the web app: a page's sign-in starts a web session, and a web session signs a page in without Google | S6, S27 |
| Sign-out ends the session; sign-out everywhere ends every session of the person | S18, S19, E4, E5 |
| The web, iOS and connector callers resolve to the same subject for the same WorkOS user | N13, S9 |
| The iOS app shows what it last loaded with no network, signed in or not | T3, T20, U7, I2 |
| A different person who signs in on the iPhone never sees the last person's saved data | T10, T21 |
| Account shows which Google account is signed in | S17, N6, U5 |
| The API refuses an order outside the form's limits | O1 |
| Every screen is built only from the kit's components and tokens, and the kit matches the written UI standard | UI1-UI4, T14, T18 |
| A web-only screen's code never ships in the iOS build | B2, B3, I3 |
| A clone depends on the kit by the framework's git tag, with no copy | B4, B9 |
| Existing callers see no change unless they opt in | C1, S7, S8 |

The first real sign-in through Google on the web and on an iPhone is
thetraveler's acceptance, as in the pages design.

## Goals, non-goals, anti-goals

**Goals**
1. Web sessions: a server-side session behind a first-party cookie, with
   sign-out and sign-out everywhere. Done: S1-S27, E1-E5.
2. iOS sign-in through the server, ending in a session token in the
   keychain. Done: N1-N17, T4, T5, I2.
3. `app.WebApp` serves the web export from the API's origin, with a strict
   content security policy. Done: V1-V13, E6.
4. The kit: typed API client, sign-in per platform, saved query cache,
   tokens, components and the shared screens. Done: T1-T21.
5. The starter app: sample screens on the web and iOS, with every loading,
   empty, error and offline state. Done: U1-U10, E1-E11, I1-I3.
6. The kit installs into a clone from the framework's git tag. Done: B4, B9.
7. The standard covers TypeScript: CI, lens blocks and docs. Done: B1-B8,
   R1, R2.
8. Existing callers see no change unless they add `app.WebApp` or
   `app.AppSignIn`. Done: C1, S7, S8, M1.
9. No session token, handoff code, PKCE verifier, WorkOS code or sealed
   state reaches a log line or a response body other than the one meant to
   carry it. Done: G1.
10. A written UI design standard that the kit and the starter conform to,
    and that the design lens and tests check screens against (owner,
    2026-12-03). Done: UI1-UI4, R1.
11. One shared sign-in across an app's pages and its web app (owner,
    2026-12-03). Done: S6, S27.

**Non-goals**
- **Universal links, TestFlight, the App Store and the Apple Developer
  account.** They need the paid Apple Developer Program (price under
  "Infrastructure and dependencies") and belong to the iOS slice. Simulator
  builds need no account. The iOS slice binds app sign-in to the app with
  universal links (owner, 2026-12-03; **The custom-scheme hijack**).
- **Android.** The owner named the web and iOS.
- **Push notifications.**
- **A screen listing a person's sessions.** Sign-out everywhere stops a
  lost device loading anything new; it cannot erase what the device already
  saved (Anti-goals). A list would change nothing the person does.
- **Any sign-in method but Google** (owner, 2026-12-03): no email and
  password, emailed link, Apple or other provider. One button, "Continue
  with Google", on every sign-in screen.
- **Showing the person's name or photo.** Account shows the email only
  (owner, 2026-12-03; **Account email**).
- **Keeping web data in the browser between visits** (owner, 2026-12-03).
  The web app holds its data in memory only.
- **Offline writes.** The iOS build is view-only (owner). The web planner
  writes online.
- **Offline start of the web app.** It needs a service worker. The web
  build is the planner and is used online. A tab that is already open
  keeps its data when the network drops (E9).
- **Server rendering and search indexing.** Every screen is behind sign-in.
- **Response compression.** The host's proxy can compress (part 3), and
  repeat visits fetch little ("Scaling", "Web export").
- **thetraveler's screens, the clone tool, reusable CI across repos and
  hosting.** These are thetraveler's design and part 3.
- **Expo Go.** The app uses a development build (`expo-dev-client`), so its
  URL scheme is fixed.
- **EAS Build, EAS Update and EAS Hosting.** These are paid services. Builds
  run in CI.
- **A theme switch.** The app follows the device's light or dark setting.

**Anti-goals**
- A session token that page script can read on the web.
- A session that another site can use (CSRF).
- A handoff code that any app other than the one that started the sign-in
  can redeem.
- A different person who signs in on a device seeing the last person's
  saved data. What is accepted (owner, 2026-12-03): the iPhone keeps
  showing the last person's saved data, signed out, until someone signs out
  on it or a different user signs in; and sign-out everywhere stops a lost
  iPhone loading anything new but cannot erase what it already saved.
- A web-only screen's code in the iOS bundle.
- A clone that copies the kit instead of depending on it.
- A kit version that differs from the Go module version of the same
  release.

## Fit with existing features

**Not duplicates.**
- The pages design's web sign-in is extended, not copied:
  - the code exchange, its limiter and its return-path rules are shared
    by the web and app callbacks;
  - web app flows write flow cookie layout version 2; page flows keep
    version 1 (**Flow cookie v2**).
- `pkg/gmail/authorize.go:16-20` runs a one-time consent flow for an app's
  own Gmail calls. It is unrelated.
- `pkg/auth/authtest` already serves a loopback token issuer for tests
  (pkg/auth/authtest/issuer.go:1-4). The WorkOS fake joins it as a second
  handler, not a new package (**`pkg/auth/authtest/fakeworkos`**).
- `basetobase/` holds a React dashboard, a Playwright suite against a fake
  GitHub (basetobase/e2e/) and its own TypeScript rules
  (basetobase/CLAUDE.md:5-12). It is the owner's CI tool, a separate npm
  package and Go module (basetobase/CLAUDE.md:5) that serves no app on the
  framework; the pnpm workspace below does not include it.
  - It stays outside this standard (owner, 2026-12-03), and its look stays
    its own ("Screens").
  - Why it differs: it is a desktop dashboard for one person over GitHub
    data, built with npm and vitest in its own module and CI job; the
    standard is for phone-first apps on the framework, which share the kit
    through pnpm and test it under jest-expo. Moving it onto the standard
    would change working code that no app on the framework uses.

**Changes to the approved designs.** The pages design added to the
connector design's surface ("adds to the connector design's surface",
pages design "API contract"). This design adds to both in the same way.
Their files are not edited. Each change:

| Approved element | Change | Who sees it |
|---|---|---|
| `auth.NewService(config, logger)` (connector design "API contract") | Becomes `NewService(config map[string]interface{}, logger logger.Logger, db postgres.Service) Service`. | The resolver injects by parameter type (app/resolver.go:149), so `main.go` lists the same function value. Only direct callers in tests change. |
| The auth middleware (connector design) | Resolves a caller from a session cookie or a session bearer token, as well as a connector token (see **Caller resolution**). | Apps without `app.WebApp` or `app.AppSignIn` see only the connector path, as today. |
| The flow cookie `__Host-signin` (pages design "The flow cookie") | The web app's start writes layout version 2, the same fields after a different version byte; page flows keep version 1. With `app.WebApp`, the callback reads both (see **Flow cookie v2**). | Pages-only apps: unchanged, and the pages design's W4 stays as written (S7). An app that adds `app.WebApp` loses no page sign-in in flight (S8). |
| `BeginWebSignIn` (pages design "Web sign-in flow" 1) | With `app.WebApp`, a request carrying a live web session skips Google: `SignedIn` runs at once with the session's subject (**Shared sign-in**). | Pages-only apps: unchanged (S7). |
| The web callback (pages design "Web sign-in flow" 3) | A kind-1 flow starts a web session instead of calling the app's result. A kind-0 flow calls the result as before and, with web sessions on, also starts a web session: one shared sign-in (owner). | Pages-only apps: unchanged (S7). |
| The exchange's answer (pages design 3.6) | Its check is unchanged: a non-empty `user.id`. Where a session or handoff row stores the subject, a `user.id` over 255 bytes, the width of `subject`, is refused (**Start a session**, **`GET /auth/app/callback`**). Those sign-ins also read `user.email` (**Account email**). | Pages-only apps: unchanged; a page sign-in takes any id the pages design takes, and no email is read (S7). A web app or iOS sign-in with a longer id ends `unavailable` (S5, N5). |
| "`WebSignInOn` true with no `app.WebSignIn` entry" panic (pages design "Registration mistakes") | Not raised when an `app.WebApp` entry exists. | Apps with no pages may use web sign-in through the web app. |
| `Handler()`'s public-route check (pages design "Fit") | Also passes the routes under **Routes** marked public. A match on the web app's route goes through the chain without `TimeoutMW` (**`app.WebApp`**). | Additive. |
| "Pages go last" (pages design "Routes") | Pages go after every route except the web app's, which goes last. | Additive. |

**Changed in this repo**

| Thing | Change | What existing callers see |
|---|---|---|
| `postgres.Service` (pkg/postgres/service.go:14-25) | Gains `Update` and `DeleteReturning` (see **postgres.Service additions**). | Additive. No type outside `pkg/postgres` implements it, in this repo or in recruiter at e1bd8d8 (grep for `RunMigrations(` and `Upsert(` implementations, 2026-12-03). |
| `app/router.go` | Two new entry kinds, `app.WebApp` and `app.AppSignIn`, with their registration panics; mounts the routes under **Routes**; web app route last; exports `ReservedPaths` (see **Reserved paths**). | Unchanged for existing entries (C1). |
| `app/app.go` `NewApp` and `Run` | Before it runs migrations (app/app.go:88), `NewApp` panics when an `app.WebApp` or `app.AppSignIn` entry exists and the models list lacks `&auth.Session{}` (and `&auth.Handoff{}` for `app.AppSignIn`). It calls the `app.WebApp` entry's `dist` function after loading the config. `Run` (app/app.go:117-131) starts the **Sweep**. | No change without the entries. |
| `main.go` | The routes literal (main.go:46-56) moves into `func routes(c *config) []interface{}`, so B7 can read it; `main` declares `config` first (today it follows the routes, main.go:57) and passes `routes(&config)`. Registers `auth.NewService`, adds `app.WebApp(func() fs.FS { return os.DirFS(webDir(*c)) })` and `app.AppSignIn()`, adds `&auth.Session{}` and `&auth.Handoff{}` to `models` (main.go:58-60), gains the `Auth` and `Web` config sections (see **Config keys**). | This repo's sample routes (`/v1/orders`, and `/hello` and `/v1/socket` at main.go:54-55) now need a signed-in caller. Nothing outside this repo calls them. |
| `api/v1/openapi.yml` (api/v1/openapi.yml:71-76) | `CreateOrder`'s `sku` gains `minLength: 1` and `maxLength: 64`; `quantity` gains `maximum: 999` (owner, 2026-12-03). `make api` regenerates `api/v1/gen.go` and the TypeScript schema. | A SKU over 64 characters or a quantity over 999, accepted today, now gets `400`. Nothing outside this repo calls the sample. |
| `domain/orders` (domain/orders/service.go:19-23) and `app/controller/orders` | The controller enforces the spec's new limits, as the repo's rule puts validation at the edge (docs/BEST_PRACTICES.md:260-263): `CreateOrder` reads at most 1 KiB of body, answering `413` (`apierror.TooLarge`, connector design) to a `Content-Length` over it, and `400` to a SKU of 0 or over 64 characters (counted as Unicode code points, `utf8.RuneCountInString`) or a quantity outside 1-999 (O1). Each order has an owner. `Create`, `Get` and `List` take `owner string` after `ctx`. The controller passes `auth.FromContext`'s `Subject`; when `FromContext` gives `ok == false`, it refuses with the `401` problem and calls nothing, as the repo's rule says (CLAUDE.md:36-38). `Get` of another owner's order returns `ErrNotFound`. | The API's shape is unchanged. A caller sees only their own orders; another's id answers `404`, as an unknown id does. |
| `config.yml`, `.basetobase/ci/local.yml` | Gain the `auth` and `web` keys (see **Config keys**). `config.yml`'s WorkOS values are placeholders; production sets the real ones in the host's environment (owner, 2026-12-03). Neither file holds a value for `auth.web_secret`; each CI job makes its own (**Config keys**). | `.basetobase/CLAUDE.md:14`: CI's file tracks every key. |
| `Makefile` | `api` (Makefile:3-4) also runs `openapi-typescript` into `client/src/api/schema.d.ts`, and B7 with `-update`, which writes `client/reserved-paths.json`; `check-api` (Makefile:6-7) diffs `client/src/api/` and `client/reserved-paths.json` too. New targets `client-check` and `e2e` (see **CI**). | `make api` now needs Node and pnpm (see **Tools**). |
| `.github/workflows/ci.yml` | Also runs on tag pushes. `verify` installs Node and pnpm for `make check-api`, and gains a Postgres service. New jobs `kit`, `client`, `web-e2e`, `ios` (see **CI**). | Go steps unchanged; Postgres-backed Go tests now run in CI instead of skipping. |
| `.gitignore` | Adds `client/dist/`, `client/ios/`, `client/android/`, `client/.expo/`, `client/test-results/`, `client/playwright-report/`. `node_modules/` is already ignored (.gitignore:1). | None. |
| Root `CLAUDE.md`, `api/CLAUDE.md`, `app/CLAUDE.md`, `pkg/auth/CLAUDE.md`, `docs/BEST_PRACTICES.md` | See §5 and each part's docs. | Docs only. |
| The two rules the framework's sign-in routes and models break, rewritten together in §1 (owner, 2026-12-03), beside the pages design's rewrites of the same lines (pages design "Fit", its line 126) | <ul><li>Routes. Root `CLAUDE.md:21`'s "Never hand-register public routes" gains: "Framework routes that `app` mounts from a framework package, such as `pkg/auth`'s `/auth/` routes, are the exception; each is listed in its design." `api/CLAUDE.md:21` adds the `/auth/` routes and the web app's routes to the out-of-contract routes. `docs/BEST_PRACTICES.md`'s spec-first section (lines 248-264) and `corduroy.md:18` name the same exception.</li><li>Models. Root `CLAUDE.md:33-34`'s "config struct, DB models all declared there" becomes recruiter's wording (recruiter `CLAUDE.md`:70-72): "config struct, and the model registration list all live there. Any gorm model *type* lives with its package; main.go only registers it for AutoMigrate." `docs/BEST_PRACTICES.md:447-448` and `corduroy.md:15` say the same.</li></ul> | Docs and lens text only. The router already mounts framework routes this way (app/router.go:157-173). |
| The lenses `corduroy.md`, `kt-22.md`, `summit-six.md` | Each gains a `## TypeScript` block; they are the three with a `## Go` block (corduroy.md:11, kt-22.md:15, summit-six.md:14, all under plugins/standard/skills/system-design/lenses/). | Lens text only. |
| The lens `bluebird.md` (13 lines today) | Gains a `## UI standard` block (**The design lens block**). | Lens text only. |
| `plugins/standard/.claude-plugin/plugin.json` | `version` 0.1.0 (plugin.json:3) → 0.2.0, per plugins/CLAUDE.md:12. | Account sync pulls the new lenses. |

**New**
- `pnpm-workspace.yaml` and a root `package.json`, which make `client/` and
  `kit/` one pnpm workspace in this repo.
- `kit/`, with `kit/CLAUDE.md`, `kit/UI_STANDARD.md` and `kit/eslint.js`
  (**The UI standard**).
- `client/`, with `client/CLAUDE.md` and `client/reserved-paths.json` (see
  **Reserved paths**).
- `client/go.mod` and `kit/go.mod`: each makes its tree a Go module with no
  Go code, as `basetobase/` does (basetobase/CLAUDE.md:5), so `go ./...`
  and the framework's module zips skip both trees and their
  `node_modules`.
- In `pkg/auth/authtest`, the WorkOS fake's handler, and
  `pkg/auth/authtest/fakeworkos/`, a `main` that serves it for the
  end-to-end tests (**`pkg/auth/authtest/fakeworkos`**).
  `pkg/auth/authtest/CLAUDE.md` gains its section. Apps never import it.
- `pkg/postgres/postgrestest`, the one helper through which every
  Postgres-backed test connects or skips (**How we'll know it works**).

**Consumers.** `aghchan/recruiter` at e1bd8d8 pins simplegoapp v0.3.1
(recruiter go.mod:6).
- It registers no `auth.Service` and has no `client/` (grep for
  `auth.NewService` and a directory listing at e1bd8d8, 2026-12-03).
- Upgrading adds two methods to `postgres.Service`, which nothing in it
  implements.
- It runs nothing new.

## API contract

One change to `api/v1/openapi.yml` (owner, 2026-12-03): the server
enforces the new-order limits the form shows, so a caller who skips the
form meets them too. `CreateOrder` (api/v1/openapi.yml:71-76) becomes:

```yaml
    CreateOrder:
      type: object
      required: [sku, quantity]
      properties:
        sku: { type: string, minLength: 1, maxLength: 64 }
        quantity: { type: integer, minimum: 1, maximum: 999 }
```

Generated code binds but does not validate (docs/BEST_PRACTICES.md:260-263),
so the orders controller checks both and bounds the body ("Fit", "Changed
in this repo"; O1). Its problems: `400` `invalid` with the fixed detail
`sku must be 1 to 64 characters` or `quantity must be 1 to 999`, and `413`
for a body over 1 KiB. Ownership changes which orders a caller sees, and
the `404` it gets for another's id is the one the spec already lists
(api/v1/openapi.yml:38-52).

The framework routes below are out of contract, as `/health` and the
pages are (api/CLAUDE.md:21, with the exception §1 writes into the rules,
owner; "Fit"). The kit is their only client, and T1-T9 pin its calls.

**Go surface** (adds to the connector and pages designs)

```go
// package app
func WebApp(dist func() fs.FS) interface{}
func AppSignIn() interface{}
func ReservedPaths(routes []interface{}) []string

// package auth
func NewService(config map[string]interface{}, logger logger.Logger, db postgres.Service) Service
type Session struct {
    IDHash     []byte    `gorm:"primaryKey;type:bytea"`
    Subject    string    `gorm:"type:varchar(255);not null;index:auth_sessions_subject_seen,priority:1"`
    Kind       string    `gorm:"type:varchar(8);not null;index:auth_sessions_kind_seen,priority:1"`
    Email      string    `gorm:"type:varchar(320);not null;default:''"`
    CreatedAt  time.Time `gorm:"not null"`
    LastSeenAt time.Time `gorm:"not null;index:auth_sessions_subject_seen,priority:2;index:auth_sessions_kind_seen,priority:2"`
    ExpiresAt  time.Time `gorm:"not null;index"`
}
func (Session) TableName() string { return "auth_sessions" }
type Handoff struct {
    CodeHash  []byte    `gorm:"primaryKey;type:bytea"`
    Subject   string    `gorm:"type:varchar(255);not null"`
    Email     string    `gorm:"type:varchar(320);not null;default:''"`
    Challenge string    `gorm:"type:varchar(43);not null"`
    ExpiresAt time.Time `gorm:"not null;index"`
}
func (Handoff) TableName() string { return "auth_handoffs" }

// package postgres
type Service interface {
    // ... existing methods ...
    Update(model interface{}, values map[string]interface{}, conds ...interface{}) (int64, error)
    DeleteReturning(models interface{}, conds ...interface{}) (int64, error)
}
```

**Routes**

| Route | Registered when | Caller | Public |
|---|---|---|---|
| `GET /auth/web/start` | `app.WebApp` | anonymous, from the app's own page | yes |
| `GET /auth/session` | `app.WebApp` or `app.AppSignIn` | signed-in user (any caller kind) | no |
| `POST /auth/signout` | same | signed-in user with a session | no |
| `POST /auth/signout-all` | same | signed-in user with a session | no |
| `GET /auth/app/start` | `app.AppSignIn` | anonymous, the iOS app | yes |
| `GET /auth/app/callback` | `app.AppSignIn` | anonymous, the WorkOS redirect | yes |
| `POST /auth/app/token` | `app.AppSignIn` | anonymous, the iOS app | yes |
| `GET`, `HEAD` any path outside **Reserved paths** | `app.WebApp` | anonymous | yes |
| `GET /auth/web/callback` | as in the pages design, or `app.WebApp` | anonymous | yes |

Another method on a listed path gets the router's `405` problem
(app/router.go:90-92).

**Reserved paths** (in `app/router.go`)
- Is: the paths the web app never answers, as regular expressions, from
  `app.ReservedPaths(routes)`:
  - `^/v[0-9]+(/|$)`: API versions, present and future (api/CLAUDE.md:19);
  - `^/auth/`, `^/\.well-known/` and `^/health(/|$)`;
  - the connector path, `^<path>(/|$)`, when an `app.MCP` entry exists
    (connector design "API contract").

  `client/reserved-paths.json` is generated from that list, so Go is the
  only source: `make api` runs B7 with `-update`, which writes the file as
  a JSON array of the same strings, and `make check-api`'s diff fails when
  the file is stale (Makefile:3-7, extended under "Fit"). The Metro proxy
  (**Development, one origin**) and B5 read it.
- Inputs: the routes slice that `main.go` passes to `NewApp`; B7 reads
  `routes(&config{})`.
- Does:
  - The web app's route skips every reserved path. A reserved path that no
    route matches keeps the router's `404` problem (app/router.go:87-89; V4).
  - `/signin` is the web app's own sign-in screen. No other route may claim
    it (**Registration mistakes**; S24).
- Fails: None at request time, because a miss is the router's ordinary
  `404` (V4). A clashing registration panics (**Registration mistakes**;
  S24).
- Bounds: four fixed patterns, plus one when the connector is mounted.
- Applies: with `app.WebApp`. Without it, nothing is reserved and nothing
  changes.
- Tests: V4, S24, B5, B7.
- Sources: api/CLAUDE.md:19 (a breaking change adds a `v2/` directory);
  app/router.go:87-89 (the `404` handler); connector design "API contract"
  (the connector path).

**Caller resolution** (in `pkg/auth`, the auth slot)
- Is: the middleware's steps for a request that the public-route check did
  not pass.
- Inputs: the `Authorization` header, the `__Host-session` cookie, and
  `Sec-Fetch-Site`.
- Does:
  1. An `Authorization` header is present, even an empty one (any cookie
     is ignored, S15). It is read by the connector design's `bearerToken`
     (pkg/auth/middleware.go:60-70): exactly one header, the scheme
     `Bearer` in any letter case, then a non-empty value with no space.
     - A value of the **App session token**'s form, with sessions on: an
       app session lookup (N12).
     - Any other value: the connector design's token check, unchanged
       (S15, N13).
     - Two headers, an empty value, a space in the value or another
       scheme: `401`, as the connector design answers, with no query
       (N12).
  2. No `Authorization` header, web sessions on, and exactly one
     `__Host-session` cookie: `Sec-Fetch-Site` must be `same-origin`, on
     every method (S10). Then a web session lookup.
  3. Otherwise: `401`, as the connector design answers (S13, S17).
- **The lookup:**
  1. The value must decode as unpadded base64url to exactly 32 bytes.
     Otherwise `401`, with no query (S13, N12). Then the lookup takes a
     slot of **The lookup limit** until its last statement returns; with
     no slot free it answers `503`, with no query (S26).
  2. `First(&Session{}, "id_hash = ?", sha256(bytes))`.
     - Not found: `401` (S18).
     - A row whose `Kind` differs from the path (`web` for the cookie,
       `app` for the bearer): `401` (S14).
  3. The session is valid while both hold: `now < ExpiresAt`, and
     `now < LastSeenAt +` the kind's idle expiry (**Lifetimes**).
     Otherwise it deletes the row and answers `401` (S11).
  4. When `now - LastSeenAt` reaches the **Lifetimes** touch interval:
     `Update(&Session{}, {"last_seen_at": now}, "id_hash = ? AND last_seen_at <= ?", hash, now - <touch interval>)`.
     The second condition makes concurrent requests of one session change
     the row once: the first changes it, the rest change 0 rows. 0 rows
     changed, because another request touched it or because the session
     ended in between, lets the request go on; an ended session gets `401`
     on its next request (S12).
  5. The request goes on with `Identity{Subject}` in the context (the
     connector design's `FromContext`). An unexported context value holds
     the row's `IDHash`, for the sign-out routes, and its `Email`, for
     **`GET /auth/session`** (S9, S17, S18).
- Fails:
  - **`401` problem**: code `unauthorized`, fixed detail `sign-in required`,
    with the connector design's `WWW-Authenticate` header. On the cookie
    path the answer also clears **The session cookie** (S11).
  - **`403` problem**: code `forbidden`, fixed detail `cross-site request
    refused`, when `Sec-Fetch-Site` is not `same-origin`, including when it
    is missing. The cookie is kept (S10).
  - **`503` problem**: `apierror.Unavailable` (connector design), fixed
    detail `sign-in check unavailable`, when Postgres errs. It is logged as
    `auth: session lookup failed`, with no error text that could hold a
    value. Nothing is cleared. None is retried (S16).
  - **`503` problem**, fixed detail `sign-in check busy`, when **The
    lookup limit** is full: no query, nothing cleared (S26).
- Bounds:
  - one primary-key `SELECT` per request, plus at most one row change per
    session per touch interval (working in "Scaling");
  - **The lookup limit**'s slots;
  - a value of any length other than **The session cookie**'s or the
    **App session token**'s is refused before a query.
- Applies: every route that is not public. Not to public routes, which skip
  the auth slot (pages design `Handler()`).
- Tests: S9-S18, S26, N12, N13, G1.
- Sources:
  - The connector design's "API contract" for the middleware and
    `FromContext`; pkg/auth/middleware.go:60-70 for `bearerToken`.
  - pages design "Fit", `Handler()` row, for the public check.
  - `Sec-Fetch-Site` is sent by browsers from 2023 on, per the pages
    design's `Begin` rule.

**The lookup limit** (in `pkg/auth`)
- Is: at most 32 session lookups and token redemptions in flight per
  instance, counted together.
- Inputs: None, because it counts requests.
- Does: a session lookup (**Caller resolution**, from its first statement
  to its last) and a token redemption (**`POST /auth/app/token`**, steps
  1-4) each hold one slot. A request that finds all 32 taken is answered at
  once (S26).
- Fails: `503` `apierror.Unavailable`, fixed detail `sign-in check busy`,
  with no query and nothing cleared, logged as `auth: lookup limit full`
  (S26).
- Bounds: 32, a chosen figure.
  - At the 50 rps design point ("Scaling") it is reached only when a lookup
    takes longer than 32 / 50 = 0.64 s, 640 times the "Scaling" estimate
    of 1 ms. At 10x, 500 rps, only past 32 / 500 = 64 ms.
  - Whatever Postgres's latency, these routes hold at most 32 of its
    connections per instance, so a flood of well-formed values cannot take
    the connections the app's other queries need.
  - A lookup has no deadline of its own: no `postgres.Service` method takes
    a context (pkg/postgres/service.go:14-25). A hung Postgres therefore
    holds all 32 slots, and every later session request gets `503` at once
    instead of waiting.
- Applies: with `app.WebApp` or `app.AppSignIn`. A connector-token check
  takes no slot: it makes no query.
- Tests: S26.
- Sources: None, because it is new; its shape follows the pages design's
  **The exchange limit**.

**Lifetimes** (constants in `pkg/auth`, not config). The values are the
Decisions entry "Lifetimes"; other sections refer to them by these names.

| Constant | Web | App | Working | Used by | Tests |
|---|---|---|---|---|---|
| Idle expiry | 7 days | 30 days | Web: a planning sitting each week stays signed in, and a week away costs one Google click. App: a phone opened once a month during trip season stays signed in. | **Caller resolution** step 3, **Sweep** | S11, S21 |
| Absolute expiry | 30 days | 90 days | Bounds a stolen session. 90 days covers a trip planned three months ahead without a re-sign-in on the road. | **Start a session**, **The session cookie**'s `Max-Age`, **`createCache`**'s `maxAge` | S4, S11, N6, T10 |
| Touch interval | 1 hour | 1 hour | Caps writes at one `UPDATE` per session per hour ("Scaling"). | **Caller resolution** step 4 | S12 |
| Session cap | 20 per subject, web and app together | | A person with a laptop, a phone and a few browsers stays well under it. | **Start a session** | S20 |
| Handoff lifetime | | 60 s | The app redeems the code within a second of the redirect; 60 s leaves room for a slow phone. | **`GET /auth/app/callback`**, **`POST /auth/app/token`** | N3, N9 |
| App state lifetime | | 10 minutes | The pages design's flow cookie lifetime (pages design "The flow cookie"), so both flows give a person the same time at Google. | **App sign-in state** | N4 |

Inputs, Fails, Bounds and Sources: None, because they are constants chosen
here and read from nowhere; each value is its own bound. Applies: only with
`app.WebApp` or `app.AppSignIn`.

Offline viewing on iOS needs no session: only network calls do (T3).

**Flow cookie v2** (pages design "The flow cookie", changed)
- Is: the flow cookie's layout version names the flow's kind:
  - version 1, the pages design's layout, unchanged: a page flow, kind 0
    (`BeginWebSignIn`);
  - version 2, the same fields in the same order after a version byte of
    `2`: a web app flow, kind 1 (`/auth/web/start`), with the return path
    as data.
- Inputs: as in the pages design.
- Does:
  - `BeginWebSignIn` writes version 1, as today, with or without
    `app.WebApp` (S6, S7). The web start writes version 2 (S1).
  - Without an `app.WebApp` entry the callback is the pages design's, and
    reads version 1 only (S7).
  - With one, it reads version 1 as kind 0 and version 2 as kind 1 (S4,
    S6, S8).
- Fails:
  - any other version ends as `expired`, as the pages design ends a wrong
    version (S8);
  - without `app.WebApp`, so does version 2: the pages design's W4 holds
    as written (S7).
- Bounds: version 2 is version 1's size, at most 1,503 base64url
  characters (pages design "Scaling", "Memory").
- Applies: every web sign-in. A pages-only app writes and reads version 1
  only, as today (owner, goal 8).
- Tests: S1, S4, S6-S8.
- Sources: pages design "The flow cookie" and "Sealing".

**`GET /auth/web/start`**
- Is: the web app's sign-in start. The sign-in screen's button is a plain
  link to it.
- Inputs: the query `return`.
  - It must be exactly one value of 1-512 bytes that passes the pages
    design's return-path rules ("The return path").
  - Missing, repeated, over 512 bytes or unsafe: it becomes `/`. An unsafe
    one is logged as `auth: web start got an unsafe return path`.
- Does:
  1. Runs the pages design's `Begin` steps, with kind 1 and the return path
     as data, through an unexported `beginWebSignIn(w, r, kind, data)`,
     which writes layout version 2 for kind 1 and version 1 for kind 0.
     `BeginWebSignIn` calls it with kind 0 (S1, S6).
  2. On success, `302` to WorkOS, as in the pages design (S1).
- Fails:
  - `ErrCrossSite`: `303` to `/signin?error=restart&return=<return,
    percent-encoded>`. No cookie is set (S3).
  - `ErrWebSignInOff` and `ErrDataTooLarge` cannot happen: `app.WebApp`
    needs web sign-in on (S23), and the 512-byte cap is under the pages
    design's 1 KiB `Begin` data limit (pages design "Scaling"; S2's
    512-byte case).
- Bounds: no outbound call and no storage; the cost is one seal.
- Applies: with `app.WebApp`.
- Tests: S1-S3, S23.
- Sources: pages design "Web sign-in flow" 1 and "The return path".

**The web callback, kind 1** (pages design "Web sign-in flow" 3, extended)
- Is: what the callback does with a kind-1 flow cookie.
- Inputs: as in the pages design.
- Does:
  - Steps 3.1-3.6 run as written, with the shared exchange (S4, S5).
  - Instead of step 3.7, it calls **Start a session** (kind `web`) with
    the answer's `user.id` and `user.email` (**Account email**), sets the
    session cookie and answers `303` to the return path (S4).
  - The app's `WebSignInResult` is not called (S4).
- Fails:
  - Each pages-design outcome maps to a reason: `expired`, `denied` or
    `unavailable` (S5).
  - Each gives `303` to `/signin?error=<reason>&return=<return,
    percent-encoded>` (S5).
  - A failure to start the session gives `unavailable` (S5).
- Bounds: the pages design's **The exchange limit**, shared with the app
  callback.
- Applies: kind-1 flows.
- Tests: S4, S5, S22.
- Sources: pages design "Web sign-in flow".

**The web callback, kind 0 with web sessions on** (part of **Shared
sign-in**)
- Is: a page's sign-in, such as thetraveler's invite page, also signs the
  browser into the web app: one shared sign-in (owner, 2026-12-03).
- Inputs: as in the pages design.
- Does:
  1. After the app's `SignedIn` returns a path with no error, the callback
     calls **Start a session** (kind `web`) with the answer's `user.id` and
     `user.email` (S6).
  2. It sets the cookie on the `303` to that path (S6).
- Fails:
  - `SignedIn` returns an error, misses its deadline or panics: no session
    is started; the pages design's `Failed` path runs, as today (S6).
  - The session fails to start after the page's action ran (a Postgres
    error, or a `user.id` over 255 bytes):
    - it is logged as `auth: session not started`;
    - the `303` still goes to `SignedIn`'s path, with no cookie: the
      page's action already happened and is not undone;
    - the person lands there signed out of the web app. A web app path
      shows the sign-in screen with no error line, as any signed-out visit
      does, and one "Continue with Google" signs them in. The page's
      action does not run again: that sign-in is kind 1, which never calls
      `SignedIn` (S6).
- Bounds: one session per successful exchange.
- Applies: kind-0 flows when an `app.WebApp` entry exists. Without one,
  the pages design's behaviour is unchanged (S7).
- Tests: S6, S7.
- Sources: pages design "At most once".

**The session cookie**
- Is: `__Host-session=<value>`, where the value is the 32-byte session id
  as unpadded base64url: ⌈32 × 4 / 3⌉ = 43 characters. Attributes:
  `Path=/`, `Max-Age` = the web absolute expiry (**Lifetimes**) in
  seconds, `HttpOnly`, `Secure` and `SameSite=Strict`. Clearing it sends
  the same name and attributes with an empty value and `Max-Age=0`.
- Inputs: None, because the server makes the value.
- Does:
  - The cookie is set only on a callback's `303` (S4, S6).
  - It is cleared on sign-out (S18), sign-out everywhere (S19) and any
    `401` on the cookie path (S11).
  - The first load after the cross-site redirect from WorkOS arrives
    without the cookie under `Strict`. `index.html` is public (V6), and
    the app's own `fetch` calls then carry it (E1).
- Fails: a browser that refuses it stays signed out; E2's reload proves
  Chromium keeps it.
- Bounds: 43 characters of value.
- Applies: web sessions only.
- Tests: S4, S6, S11, S18, S19, V6, E1, E2.
- Sources: pages design "Local development": `Secure` cookies work on
  `http://localhost` in Chrome and Firefox, and Safari needs https.

**App session token**
- Is: `sgs1_` followed by the 32-byte session id as unpadded base64url
  (43 characters, as **The session cookie**'s value): 5 + 43 = 48
  characters. The app sends it as `Authorization: Bearer <token>`.
- Inputs: None, because the server makes the value.
- Does:
  - It is issued once, in **`POST /auth/app/token`**'s answer (N6).
  - The `sgs1_` prefix lets **Caller resolution** tell it from a connector
    JWT without parsing (N12, S15).
- Fails: a `sgs1_` value of another length is not an app token; it goes to
  the connector check and gets `401`, with no session query (N12).
- Bounds: 48 characters.
- Applies: app sessions only.
- Tests: N6, N12, S14.
- Sources: None, because it is new.

**Start a session** (unexported, shared by web and app)
- Is: `startSession(ctx, subject, email, kind string) (token []byte, row Session, err error)`.
- Inputs:
  - `subject`: 1-255 bytes, from the exchange or a handoff. 255 is the
    width of `subject`, so the cap applies only where a row stores it:
    here and the app callback's handoff (owner, goal 8; S5, S7).
  - `email`: 0-320 bytes (**Account email**).
  - `kind`: `web` or `app`.
- Does:
  1. A `subject` over 255 bytes returns an error before any query (S5).
     Then `Page(&rows, "last_seen_at desc", <session cap>, "subject = ?", subject)`,
     with the session cap from **Lifetimes** (S20).
  2. When a full cap of rows came back, it runs
     `Delete(&Session{}, "subject = ? AND id_hash NOT IN ?", subject, <the IDHash of the newest cap − 1 rows>)`.
     That removes every older row, including one a racing start left
     beyond the read, so one fewer than the cap remain (S20).
  3. It makes 32 random bytes and inserts a `Session` (S4, N6):
     - `IDHash` = SHA-256 of the bytes;
     - `Email` = the email;
     - `CreatedAt` = `LastSeenAt` = now;
     - `ExpiresAt` = now plus the kind's absolute expiry (**Lifetimes**).
- Fails: any Postgres error returns it; the caller maps it as stated (S5,
  S6, N16). None is retried.
- Bounds:
  - one read of at most the session cap, at most one delete and one
    insert;
  - concurrent starts for one subject can leave a row over the cap for
    each start that raced; the subject's next start deletes them, so the
    count returns to the cap; accepted.
- Applies: every successful sign-in.
- Tests: S4, S5, S6, S20, N6, N16.
- Sources: pkg/postgres/service.go:19 (`Page`).

**Session fixation.** The server makes every session id after the exchange,
and never adopts one the client sent. A cookie present on the callback is
not read; under `Strict` the cross-site redirect from WorkOS does not carry
it anyway. Its row idles out (S22).

**Shared sign-in** (owner, 2026-12-03)
- Is: one sign-in for an app's pages and its web app. Either one signs the
  person into both:
  - a page's sign-in starts a web session (**The web callback, kind 0
    with web sessions on**);
  - a live web session signs a page in without Google: `BeginWebSignIn`
    (pages design "Web sign-in flow" 1) calls the page's `SignedIn` at
    once.

  Sign-out ends both: a page keeps no session of its own (pages design
  "Non-goals"), so after sign-out a page's sign-in goes to Google again
  (S27).
- Inputs: the page's `GET` request, with its `__Host-session` cookie, and
  `data`, as `BeginWebSignIn` takes them.
- Does, in `BeginWebSignIn`, after the pages design's three refusals
  (`ErrWebSignInOff`, `ErrDataTooLarge`, `ErrCrossSite`), with an
  `app.WebApp` entry and exactly one `__Host-session` cookie:
  1. Runs **Caller resolution**'s lookup for the `web` kind, with its slot
     of **The lookup limit** and its touch (S27).
  2. A valid session: calls `SignedIn(ctx, Identity{Subject}, data)` with
     the context and deadline of the pages design's callback step 3.7, and
     answers `303` to its path, through the pages design's return-path
     rules (its "Web sign-in flow" 5), with `Referrer-Policy: no-referrer`.
     No flow cookie is set and WorkOS is not called (S27).
  3. Any other outcome, a missing row, an expired session, the `app` kind
     or a `503`: the pages design's `Begin` runs unchanged and goes to
     Google (S27).

  An error, the deadline or a panic in `SignedIn` is handled as the pages
  design's step 3.7 handles one: `Failed(unavailable, data)`, and its path
  (S27).
- Fails: as above. `BeginWebSignIn` returns no new error.
- Bounds: one session lookup per page sign-in start, under **The lookup
  limit**. The request is the same-origin click that `ErrCrossSite`
  already requires, which carries the `SameSite=Strict` cookie, so another
  site cannot set it off.
- Applies: with `app.WebApp`. Without it, `BeginWebSignIn` is the pages
  design's (S7).
- Tests: S6, S27.
- Sources: pages design "Web sign-in flow" 1, 3.7 and 5, and "At most
  once": `SignedIn` must be safe to run twice for the same subject, which a
  repeated click now reaches without WorkOS.

**Account email** (owner, 2026-12-03)
- Is: the email of the Google account behind a session, shown on Account
  so a person can tell which account is signed in.
- Inputs: `user.email` in the exchange's answer (pages design 3.6), beside
  `user.id`.
- Does:
  - Kept when it is a JSON string of 1-320 bytes. Anything else, missing
    included, is kept as the empty string and logged as `auth: sign-in
    answer has no usable email`; the sign-in goes on (S5, N5).
  - Stored on the session row (**Start a session**) and, for app flows, on
    the handoff that leads to it (N3).
  - Answered by **`GET /auth/session`** and **`POST /auth/app/token`** to
    the person themself (S17, N6), and shown by `AccountScreen` (U5).
- Fails: none of its own: an unusable email never ends a sign-in.
- Bounds: 320 bytes, the 64-byte local part, the `@` and a 255-byte domain
  of RFC 5321 §4.5.3.1 (https://www.rfc-editor.org/rfc/rfc5321#section-4.5.3.1;
  not re-read 2026-12-03).
- Applies: web app and app sessions. A pages-only app reads no email (S7).
- Tests: S4, S5, S17, N3, N5, N6, U5, G1.
- Sources: that WorkOS's authenticate answer carries `user.email` is
  **(unverified)**; §2's live staging start records the field, and F1's
  fake answers it.

**`GET /auth/session`**
- Is: who is signed in.
- Inputs: None, because the caller comes from the auth slot.
- Does: answers `200` with `{"subject": "<Subject>", "email": "<Email>"}`,
  `Content-Type: application/json` and `Cache-Control: no-store`. It answers
  connector callers too, with `email` empty (S17).
- Fails: the auth slot's `401` (S17), `403` (S10) or `503` (S16).
- Bounds: the lookup's cost, nothing more.
- Applies: with `app.WebApp` or `app.AppSignIn`.
- Tests: S17.
- Sources: None, because it is new.

**`POST /auth/signout`**
- Is: ends the caller's own session.
- Inputs: none. A body is not read.
- Does:
  1. `Delete(&Session{}, "id_hash = ?", hash)` (S18).
  2. Answers `204` (S18).
  3. On the cookie path, the answer clears the cookie (S18).
- Fails:
  - A connector-token caller: `403` problem `forbidden`, fixed detail
    `sign-out needs a session` (S18).
  - A Postgres error: `503` `apierror.Unavailable`, fixed detail
    `sign-out unavailable`. The cookie is kept, and the kit shows the
    error (S18, T8).
- Bounds: one delete by primary key.
- Applies: as **Routes**.
- Tests: S18.
- Sources: pkg/postgres/service.go:61 (`Delete` requires a condition).

**`POST /auth/signout-all`**
- Is: ends every session of the caller's subject, on every device.
- Inputs: none.
- Does:
  1. `Delete(&Session{}, "subject = ?", subject)` (S19).
  2. Then `Delete(&Handoff{}, "subject = ?", subject)` (S19).
  3. Answers `204`, clearing the cookie on the cookie path (S19, E5).
- Fails:
  - The same `403` as sign-out for a connector caller (S19).
  - A `503`, fixed detail `sign-out unavailable`, when either delete errs
    (S19). The first delete may have run, so the person retries; a repeat
    is harmless.
- Bounds: at most the session cap (**Lifetimes**) plus any starts racing
  it, and the subject's handoffs (bound in "Scaling", "Rows").
- Applies: as **Routes**.
- Tests: S19, E5.
- Sources: None, because it is new.

**`GET /auth/app/start`**
- Is: the iOS app's sign-in start. The app opens it in
  `WebBrowser.openAuthSessionAsync` (`expo-web-browser`, version in
  **TypeScript libraries**).
- Inputs: the query `challenge`, and the `Sec-Fetch-Site` header.
  - `Sec-Fetch-Site` must be `none`: a navigation that the app or the
    person opened, not one that another page set off (owner, 2026-12-03;
    **The custom-scheme hijack**). A missing header is refused too.
  - `challenge` must be exactly one value of 43 characters of `[A-Za-z0-9_-]`: the
    app's S256 PKCE challenge, the unpadded base64url of a 32-byte SHA-256
    (⌈32 × 4 / 3⌉ = 43). RFC 7636 §4.2 defines S256
    (https://www.rfc-editor.org/rfc/rfc7636#section-4.2; not re-read
    2026-12-03, the host was unreachable from this session; the pages
    design cites the same RFC in its "Why").
- Does:
  1. Makes the server's own 32-byte PKCE verifier and its S256 challenge,
     as the pages design's `Begin` does (N1, N3).
  2. Seals the **App sign-in state** (N1).
  3. Answers `302`, with `Referrer-Policy: no-referrer` and no cookie (N1), to
     `<auth_workos_base_url>/user_management/authorize` with:
     - `response_type=code`, `client_id`;
     - `redirect_uri` = `auth_resource`'s origin + `/auth/app/callback`;
     - `state` = the sealed state;
     - `code_challenge` = the server's challenge,
       `code_challenge_method=S256`;
     - `provider=GoogleOAuth`.
- Fails:
  - any `Sec-Fetch-Site` but `none`, or none, gives `303` to
    `<auth_app_redirect_uri>?error=restart`, with nothing sealed and no
    log of the query (N17);
  - a missing, repeated or malformed `challenge` gives `303` to
    `<auth_app_redirect_uri>?error=invalid_request` (N2).
- Bounds: no outbound call and no storage. The `state` is the **App
  sign-in state**'s encoded length.
- Applies: with `app.AppSignIn`.
- Tests: N1, N2, N17.
- Sources: pages design "Web sign-in flow" 1. WorkOS's limit on `state`
  length is **(unverified)**; §2 checks it. That the iOS auth session's
  first load sends `Sec-Fetch-Site: none` is **(unverified)**: §2 records
  the header on the simulator, and I2 passes through the check. If it sends
  another value, §2 stops for an owner ruling.

**App sign-in state**
- Is: the app flow's data, carried in WorkOS's `state` parameter instead of
  a cookie. Its layout:
  - a version byte, `1`;
  - the expiry, the app state lifetime (**Lifetimes**) after the start, as
    8 bytes of Unix seconds;
  - the server's 32-byte verifier;
  - the app's 43-byte challenge, as ASCII.

  1 + 8 + 32 + 43 = 84 bytes in all.
- Inputs: None, because the server builds it.
- Does: seals it as the pages design seals the flow cookie (AES-256-GCM, a
  fresh 12-byte nonce, base64url without padding), with two differences
  (N1, N4):
  - the key is HKDF-SHA256 of `auth_web_secret` with the info string
    `simplegoapp auth app sign-in v1`;
  - the associated data is `app-state`.
- Fails: see **`GET /auth/app/callback`** step 1 (N4, N15).
- Bounds: sealed, 12 + 84 + 16 = 112 bytes; encoded,
  ⌈112 × 4 / 3⌉ = 150 characters.
- Applies: app flows only.
- Tests: N1, N4, N15.
- Sources: pages design "The flow cookie", "Sealing".

The auth browser keeps no cookie for the flow, whichever session type it
uses, so an http `localhost` server works in Safari during development. The
state is a sealed bearer of the server's verifier, but nothing can be done
with it without the app's verifier (**`POST /auth/app/token`**).

**`GET /auth/app/callback`**
- Is: WorkOS's redirect target for app flows.
- Inputs: the query `state`, `code` and `error`.
  - `state`: exactly one value of at most 512 bytes.
  - `code`: exactly one value of 1-512 bytes.
- Does, in order:
  1. Opens `state`. It fails when the value is missing, repeated, over 512
     bytes, unopenable, of another version, or past its expiry: `expired`
     (N4). The log line names which.
  2. WorkOS returned `error`: `denied` (N5). The value is logged as the
     pages design logs it.
  3. `code` is missing or out of bounds: `expired`, with no WorkOS call
     (N5).
  4. The pages design's **The exchange limit** is full: `unavailable`,
     with no WorkOS call (N5).
  5. The shared exchange runs with the server's verifier, mapped as in the
     pages design 3.6: a `4xx` is `expired`; the rest of its failures are
     `unavailable` (N3, N5).
  6. A `user.id` over 255 bytes, the width of `auth_handoffs.subject`, is
     `unavailable`, with no insert (N5). Otherwise it makes a 32-byte
     handoff code and inserts a `Handoff` with (N3):
     - `CodeHash` = SHA-256 of the code;
     - the subject;
     - the email (**Account email**);
     - the app's challenge;
     - `ExpiresAt` = now + the handoff lifetime (**Lifetimes**).

     An insert error is `unavailable` (N5).
  7. Answers `303` to `<auth_app_redirect_uri>?code=<code>`, the code as
     43 unpadded base64url characters (N3).
- Fails: every failure is `303` to `<auth_app_redirect_uri>?error=<reason>`.
  Every answer carries `Referrer-Policy: no-referrer` and
  `Cache-Control: no-store` (N3, N4).
- Bounds:
  - the pages design's **The exchange limit**, one limiter for web and app
    callbacks together (its numbers and working are in "Scaling",
    "Sign-in");
  - the exchange's deadline is the pages design's 5 s (pages design "Web
    sign-in flow" 3.6).
- Applies: with `app.AppSignIn`.
- Tests: N3-N5, N15.
- Sources: pages design "Web sign-in flow" 3.

**`POST /auth/app/token`**
- Is: the iOS app redeems a handoff code for a session token.
- Inputs: a JSON body `{"code": string, "verifier": string}`.
  - `code`: 43 characters of `[A-Za-z0-9_-]`.
  - `verifier`: 43-128 characters of `[A-Za-z0-9._~-]`, the verifier
    alphabet and lengths of RFC 7636 §4.1 (same URL and note as
    **`GET /auth/app/start`**).
  - Unknown fields are refused.
- Does:
  1. Takes a slot of **The lookup limit**; with none free, `503` with no
     query (S26). Then
     `DeleteReturning(&rows, "code_hash = ?", sha256(code))`, which
     removes the code whether or not what follows succeeds (N7, N8, N11).
  2. No row, or `ExpiresAt <= now`: `400` (N7, N9).
  3. BASE64URL-NOPAD(SHA256(verifier)) must equal the row's `Challenge`,
     compared in constant time. Otherwise `400` (N8).
  4. **Start a session** (kind `app`), with the handoff's subject and
     email (N6).
  5. Answers `200` with `Cache-Control: no-store` and (N6):

     ```
     {"token": "<App session token>", "subject": "<id>", "email": "<email>", "expiresAt": "<RFC 3339 UTC>"}
     ```
- Fails:
  - **`413`** (`apierror.TooLarge`): a `Content-Length` or body over 1 KiB
    (N10).
  - **`415`**: a media type other than `application/json`; a `charset`
    parameter is allowed (N10).
  - **`400`** (`apierror.Invalid`), fixed detail `malformed body`: a body
    that does not parse, an unknown field, or a field of the wrong type or
    bounds (N10).
  - **`400`**, fixed detail `code is invalid or used`: steps 2 and 3. One
    attempt burns the code (N7-N9).
  - **`503`**, fixed detail `sign-in unavailable`: a Postgres error (N16).
  - **`503`**, fixed detail `sign-in check busy`: **The lookup limit** is
    full (S26).
- Bounds:
  - one delete with `RETURNING`, then the session start;
  - **The lookup limit**, shared with session lookups: at most 32 in
    flight per instance, so at 500 rps of forged codes the route holds at
    most 32 connections and refuses the rest with no query;
  - no per-caller limit: guessing is not the risk, since a code is 256
    random bits used once.
- Applies: with `app.AppSignIn`.
- Tests: N6-N11, N16, S26.
- Sources: connector design (`apierror.TooLarge`);
  pkg/http/apierror/apierror.go:17, 27.

**The custom-scheme hijack.** Another app that registers the same URL scheme
could receive the handoff code. Without the starting app's verifier, it
cannot redeem it (**`POST /auth/app/token`** step 3, N8). The code also
works only once and only within the handoff lifetime (**Lifetimes**, N9).
`ASWebAuthenticationSession` returns the redirect to the app that opened the
session; that is **(unverified;** Apple's reference,
https://developer.apple.com/documentation/authenticationservices/aswebauthenticationsession,
was not read**)** and does not carry the guarantee.

**Another app starting its own flow** (owner, 2026-12-03). PKCE stops an
app from redeeming someone else's code, not from starting a flow of its
own. Any app on the phone can open `/auth/app/start` with its own
challenge in an auth session. With the auth session shared with Safari, a
person already signed in to Google there can end with a session held by
that app. The owner accepts this until the iOS slice binds sign-in to the
app with universal links. Until then:
- iOS shows its "wants to use … to sign in" prompt before the auth session
  opens **(unverified**, as under **`createAuth`, native**);
- the start refuses any request that another page set off
  (**`GET /auth/app/start`**, N17), so a web site cannot start the flow
  from a link or a script. An app can still start one.

**`app.WebApp(dist func() fs.FS)`**
- Is: a routes-slice entry that serves the Expo web export and turns on web
  sessions.
- Inputs: `dist`, a function that returns the directory
  `npx expo export --platform web` wrote. `NewApp` calls it once, after it
  loads the config (app/app.go:46-49), so a `web_dir` from YAML or
  `WEB_DIR` applies. `main.go` passes
  `func() fs.FS { return os.DirFS(webDir(*c)) }`, where `c` is the config
  pointer that `NewApp` fills (**Config keys**, `web_dir`; M3). The export
  is read at run time, not embedded, so `go build ./...` needs no web
  build.
- Does:
  1. **At startup**, it reads every regular file of `dist` into memory. For
     each inline `<script>` element of `index.html` (one with no `src`), it
     computes the SHA-256 of the element's text, parsed with
     `golang.org/x/net/html` (V1, V9).
  2. It registers one route last, for `GET` and `HEAD`, matching every path
     outside **Reserved paths** (V4, V5, V6).
  3. **For a request:**
     - The path, with its leading `/` removed, names a file: that file, with
       `Content-Type` from `mime.TypeByExtension`
       (`application/octet-stream` when unknown) (V2). It is written by
       `http.ServeContent` from the bytes read at startup, through a
       `bytes.Reader`, so no request copies a file (V12). A path that
       cleans to outside `dist` names no file (V11).
     - `Handler()` sends a request that matches this route through the
       chain without `TimeoutMW`, as `TimeoutMW` already lets websocket
       upgrades through (pkg/http/middleware.go:154-160): its buffer would
       copy every answer (pkg/http/middleware.go:165). The server's 15 s
       `WriteTimeout` (app/app.go:121) still ends a slow reader (V12).
     - It names no file and its last segment holds a `.`: the router's
       `404` problem. A stale asset never gets HTML (V3).
     - Otherwise, a directory included: `index.html`, `200`. This is the
       single-page fallback (V2, V10).
  4. **Headers on every answer** (V1):
     - `Content-Security-Policy: default-src 'self'; script-src 'self' <'sha256-…' for each inline script>; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'`
     - `X-Content-Type-Options: nosniff`
     - `Referrer-Policy: no-referrer`
  5. **`Cache-Control`** (V1, V2):
     - `index.html` and the fallback: `no-cache`;
     - files under `/_expo/static/`: `public, max-age=31536000, immutable`
       (one year, 365 × 86,400 s; safe only for hashed names, B6);
     - any other file: `public, max-age=3600`.
- Fails:
  - With `ENV=PRODUCTION`, a `dist` without `index.html` panics:
    `app.WebApp: index.html missing from the web export` (V7).
  - Outside production, a missing `index.html` logs
    `app.WebApp: no web export; run make client-build` once. A request
    that would get `index.html` gets `503` `apierror.Unavailable`, fixed
    detail `web app not built` (V7).
  - An export over either bound below panics, naming the bound (V8).
- Bounds:
  - 64 MiB and 10,000 files (working in "Scaling", "Web export"): a grown
    app still starts, while a wrong `web_dir`, a home directory say,
    panics instead of filling memory;
  - no per-request copy, whatever a file's size: answers stream from the
    in-memory export outside `TimeoutMW`, and `WriteTimeout` bounds each
    at 15 s (working in "Scaling", "Web export").
- Applies: one entry per app; a second panics (S23).
- Tests: V1-V13, S23, E6, B8, M3.
- Sources:
  - The `single` output writes one `dist/index.html`, and every route must
    be served from it:
    https://github.com/expo/expo/blob/sdk-58/docs/pages/guides/publishing-websites.mdx
    lines 40-48 and 126-136, read 2026-12-03.
  - Why `static` output does not fit: Approaches 6.
  - Whether the export's `index.html` holds inline scripts, and whether
    react-native-web needs `'unsafe-inline'` styles, is **(unverified)**.
    The hashes cover inline scripts either way; E6 fails on any violation.
  - Hashed names under `/_expo/static/` are **(unverified)**; B6 checks
    them.

**`app.AppSignIn()`**
- Is: a routes-slice entry that mounts the three `/auth/app/` routes and
  the session routes.
- Inputs: None, because it takes no arguments.
- Does: registers the routes in the **Routes** table (N1-N17, S17-S19).
- Fails: **Registration mistakes** (S23).
- Bounds: one entry per app.
- Applies: apps with an iOS build.
- Tests: N1-N17, S17-S19, S23.
- Sources: None, because it is new.

**Registration mistakes** (in `app/router.go` and `app/app.go`)
- Is: these startup panics, each with a message naming the mistake:
  - `app.WebApp` or `app.AppSignIn` with no `auth.Service` registered;
  - `app.WebApp` with `WebSignInOn` false (`auth_client_id` empty);
  - `app.AppSignIn` with `auth_client_id` or `auth_app_redirect_uri` empty;
  - a second `app.WebApp` or `app.AppSignIn`;
  - an `app.WebApp` with a nil `dist` function, or one that returns nil;
  - either entry without `&auth.Session{}` in `models`;
  - `app.AppSignIn` without `&auth.Handoff{}` in `models`;
  - an `app.Page` at `/signin` with `app.WebApp`, or at any path under
    `/auth/`;
  - an `app.Spec` mount or path pair that registers `/signin` with
    `app.WebApp`. An `app.Spec` mount is checked after it runs, by walking
    the router.
- Inputs: the routes slice, the service list and the models list that
  `main.go` passes to `NewApp`.
- Does: `router.go` checks the routes when it parses the slice; `NewApp`
  checks the services and models before migrations, as the pages design's
  checks run (S23, S24).
- Fails: each mistake panics at startup; nothing is retried (S23, S24).
- Bounds: None, because the checks run once, at startup.
- Applies: apps with `app.WebApp` or `app.AppSignIn`.
- Tests: S23, S24.
- Sources: pages design "Registration mistakes"; app/app.go:88 (where
  migrations run).

**`postgres.Service` additions**
- Is:
  - `Update(model, values, conds...) (int64, error)` runs
    `db.Model(model).Where(conds...).Updates(values)` and returns
    `RowsAffected`.
  - `DeleteReturning(models, conds...) (int64, error)` runs
    `db.Clauses(clause.Returning{}).Where(conds...).Delete(models)`. It
    fills `models`, a pointer to a slice, with the deleted rows and returns
    the count.
- Inputs: `conds` as `First`'s: a query string and its arguments.
- Does: one statement each (Q1, Q2).
- Fails:
  - No condition: the error `postgres: <method> requires a condition`,
    with no statement run (Q1, Q2). gorm refuses an unscoped delete
    (pkg/postgres/service.go:60), and an unscoped update would change
    every row.
  - A database error is returned. None is retried (Q1).
- Bounds: one statement.
- Applies: any caller; `pkg/auth` is the first.
- Tests: Q1, Q2 (self-skip without Postgres, as the package's other tests
  do at pkg/postgres/service_test.go:23).
- Sources:
  - pkg/postgres/service.go:14-25 and 51-63.
  - gorm v1.31.2 (go.mod:23) supports `clause.Returning` on Postgres
    **(unverified; Q2 checks)**.

**Sweep**
- Is: a goroutine that `App.Run` (app/app.go:117-131) starts before the
  server listens, when `app.WebApp` or `app.AppSignIn` exists. It runs
  every hour and stops with the process. `NewApp` and the router start
  nothing, so a test that builds an `App` starts no goroutine: no test in
  the repo calls `.Run()` on an `App` (grep, 2026-12-03).
- Inputs: None, because it reads the clock.
- Does, in this order (S21):
  1. `Delete(&Session{}, "expires_at <= ?", now)`.
  2. `Delete(&Session{}, "kind = ? AND last_seen_at <= ?", "web", now - <web idle expiry>)`.
  3. `Delete(&Session{}, "kind = ? AND last_seen_at <= ?", "app", now - <app idle expiry>)`.
  4. `Delete(&Handoff{}, "expires_at <= ?", now)`.

  The idle expiries are the **Lifetimes** values.
- Fails: an error is logged as `auth: sweep failed`; the next hour runs
  again (S21). Several instances sweeping at once delete the same rows,
  which is harmless: a second sweep finds nothing (S21).
- Bounds: four statements an hour, each an index range scan over only the
  rows it deletes (`idx_auth_sessions_expires_at`;
  `auth_sessions_kind_seen` for steps 2 and 3, which filter on `kind` and
  `last_seen_at`; `idx_auth_handoffs_expires_at`; "Data model and
  migrations").
- Applies: apps with sessions.
- Tests: S21.
- Sources: None, because it is new.

**`pkg/auth/authtest/fakeworkos`**
- Is: a fake of the two WorkOS endpoints, in two pieces:
  - `authtest.NewWorkOS(clientID, user string) http.Handler`, in
    `pkg/auth/authtest` beside the loopback issuer
    (pkg/auth/authtest/issuer.go:1-4). Go tests serve it with `httptest`.
    The S256 check exists here once.
  - `pkg/auth/authtest/fakeworkos`, a `main` of a few lines that serves the
    same handler for the end-to-end tests:
    `go run ./pkg/auth/authtest/fakeworkos -addr :9100 -client-id client_test -user user_01TEST`.
    It sits beside its handler, not under a `cmd/`: the repo's layout has
    none (docs/BEST_PRACTICES.md:15-34), and it is test tooling that no app
    ships.
- Inputs: the client id and user (flags for the `main`); the request
  bodies are bounded at 64 KiB.
- Does (F1):
  - `GET /user_management/authorize` answers `302` to `redirect_uri`
    with a random `code` and the given `state`. It remembers the code,
    the challenge and the current user.
  - `POST /user_management/authenticate` checks four things:
    - `client_id` matches the flag;
    - `client_secret` is set;
    - the code is known and unused;
    - S256(`code_verifier`) equals the challenge.

    Then it answers `{"user":{"id":"<user>","email":"<user>@example.test"}}`.
    Otherwise it answers `400`.
  - `POST /_fake/user` with `{"id": "..."}`, and an optional `"email"`,
    switches the user, for E3.
- Fails: `400` for any check; it never answers `5xx`, so an end-to-end
  failure is never the fake's (F1).
- Bounds: test only. Codes live in memory for the app state lifetime
  (**Lifetimes**), which equals the pages design's flow cookie lifetime, so
  no flow outlives its code.
- Applies: `make e2e`, `web-e2e` and `ios` CI jobs.
- Tests: F1, against the handler through `httptest`; used by E1-E11, I2.
- Sources: pages design "How we'll know it works": "WorkOS is a fake server
  reached through the base-URL seam".

### Config keys

Read from the flat map; an empty value means the default (pages design).
`main.go` declares each key in its `config` struct with `yaml`, `config`
and, for values set per host, `env` tags, as main.go:17-41 does today.

| Element | Is | Inputs | Does | Fails | Bounds | Applies | Tests | Sources |
|---|---|---|---|---|---|---|---|---|
| `auth_app_redirect_uri` (YAML `auth.app_redirect_uri`; `main.go` `Auth.AppRedirectURI`) | The app's redirect URI, committed in `config.yml` (not a secret); `simplegoapp://auth` in the starter. | A string; empty means off. | `GET /auth/app/start` and `GET /auth/app/callback` redirect to it; `NewService` validates it once at startup. | `NewService` panics, naming the key, unless all hold: it parses as a URL; its scheme matches `^[a-z][a-z0-9+.-]{0,31}$` and is not `http`, `https`, `javascript`, `data`, `file` or `about`; it has no query and no fragment; it is at most 200 bytes. Empty with `app.AppSignIn`: a **Registration mistakes** panic. | 200 bytes, a chosen cap: eleven times the starter's 18-byte value, and short enough to log whole. The scheme pattern is RFC 3986's scheme grammar (https://www.rfc-editor.org/rfc/rfc3986#section-3.1; not re-read 2026-12-03, the host was unreachable), lower case only, capped at 32 characters. | With `app.AppSignIn`. | N14, S23 | None, because it is new. |
| The `Auth` section of `main.go`'s `config` | One struct holding the connector and pages designs' keys, which keep their meaning: `provider`, `issuer`, `resource`, `jwks_url`, `client_id`, `api_key` (`env:"AUTH_API_KEY"`), `web_secret` (`env:"AUTH_WEB_SECRET"`), `workos_base_url`, plus `app_redirect_uri` above. | `config.yml`, `local.yml` and the env variables below. | `config.yml` holds placeholders, committed in a public template, that pass startup's checks (pkg/auth/config.go:20-61) and fail at the first sign-in (owner, 2026-12-03): `provider: workos`, `issuer: https://replace-me.invalid`, `resource: https://replace-me.invalid/mcp` and `client_id: client_REPLACE_ME`, with `jwks_url`, `workos_base_url`, `api_key` and `web_secret` empty. `.invalid` never resolves (RFC 2606 §2, https://www.rfc-editor.org/rfc/rfc2606#section-2, not re-read 2026-12-03). Production sets the real values in the host's environment: `issuer`, `resource`, `jwks_url` and `client_id` gain the `env` tags `AUTH_ISSUER`, `AUTH_RESOURCE`, `AUTH_JWKS_URL` and `AUTH_CLIENT_ID`, beside `AUTH_API_KEY` and `AUTH_WEB_SECRET`, as main.go:23-40 tags its other host values. Development keeps its staging values in the gitignored `local.yml`. `.basetobase/ci/local.yml` holds `provider: workos`, `issuer: http://localhost:9100`, `workos_base_url: http://localhost:9100`, `client_id: client_test`, `api_key: ci-placeholder`, `web_secret: ""`, `resource: http://localhost:8080/mcp` and `app_redirect_uri: simplegoapp://auth`. No sealing key is committed: each CI job that starts the server exports `AUTH_WEB_SECRET=$(openssl rand -base64 48)`, which replaces the empty value (app/config.go:47-48). | As the connector and pages designs state for each key. | None, because each key's bounds are its design's. | Every app that registers `auth.NewService`; this repo from §1. | M1 | main.go:17-41 (the struct); main_test.go:111 and :123 (the config tests M1 extends); .basetobase/CLAUDE.md:14. |
| `web_dir` (YAML `web.dir`; `main.go` `Web.Dir`, `env:"WEB_DIR"`) | Where the web export is. This is the app's key, not the framework's. | A path; empty means `client/dist`. | `main.go`'s `webDir(config)` returns it, or `client/dist` when empty; `main.go` passes `func() fs.FS { return os.DirFS(webDir(*c)) }` to `app.WebApp`, which `NewApp` calls after loading the config. CI's file sets `web.dir: client/dist`. | A path with no export: **`app.WebApp`**'s Fails (V7). | None, because it is one path. | This repo and its clones. | M1-M3, V7 | main_test.go:111 (CI config tracks `config.yml`). |

### The kit (`kit/`, TypeScript)

The package is `@simplegoapp/kit`, at `"version": "0.0.0"`. The git tag is
the version (see **Tag dependency**).

- **Source, not builds.** It ships TypeScript source with
  `"main": "src/index.ts"`. Metro and jest-expo compile it in the app.
- **Platform files.** It splits platforms with Metro's `.web.ts` and
  `.native.ts` extensions.
- **Peer dependencies.** Every library the app also uses is a peer, so the
  app has one copy:
  - `react`, `react-native`, `expo`, `expo-router`;
  - `expo-secure-store`, `expo-web-browser`, `expo-crypto`, `expo-network`;
  - `@react-native-async-storage/async-storage`;
  - `@tanstack/react-query`, `@tanstack/react-query-persist-client`,
    `@tanstack/query-async-storage-persister`.
- **Dependencies.** `openapi-fetch`.

```ts
export type SignInError = 'expired' | 'denied' | 'unavailable' | 'restart' | 'cancelled' | 'invalid_request';
export type AuthState =
  | { status: 'loading' }
  | { status: 'unreachable' }                // web: the first check got no answer
  | { status: 'signedOut'; reason?: SignInError }
  | { status: 'signedIn'; subject: string; email: string };
export interface Auth {
  getState(): AuthState;
  subscribe(listener: () => void): () => void;
  onClear(listener: () => void | Promise<void>): () => void; // saved data must go
  refresh(): Promise<void>;                  // GET /auth/session
  signIn(returnPath?: string): Promise<void>;
  signOut(): Promise<void>;                  // POST /auth/signout
  signOutEverywhere(): Promise<void>;        // POST /auth/signout-all
  middleware: Middleware;                    // openapi-fetch middleware
}
export function createAuth(options: { serverUrl: string; redirectUri: string }): Auth; // auth.web.ts / auth.native.ts
export function createApi<Paths extends {}>(options: { baseUrl: string; auth: Auth }): Client<Paths>;
export function createCache(options: { auth: Auth; buildId: string }): Cache;          // cache.web.ts / cache.native.ts
export function AppProviders(props: { auth: Auth; cache: Cache; children: ReactNode }): React.JSX.Element;
export function useAuth(): AuthState & Pick<Auth, 'signIn' | 'signOut' | 'signOutEverywhere'>;
export function useConnection(): { online: boolean; savedAt: number | null };
export const tokens: { light: Tokens; dark: Tokens };
export function useTokens(): Tokens;
export { Screen, Heading, Text, Button, LinkButton, TextField, Banner, ListRow, ConfirmDialog, EmptyState, ErrorState, LoadingState, Stack, Row };
export { SignInScreen, AccountScreen, WebOnlyScreen };
// @simplegoapp/kit/eslint (kit/eslint.js): export const uiRules: Linter.Config[];
```

**`createAuth`, web** (`auth.web.ts`)
- Is: sign-in through the server's cookie. No token exists in script.
- Inputs: `serverUrl` is ignored on the web, where calls are same-origin.
  `redirectUri` is ignored too.
- Does:
  - `refresh` calls `GET /auth/session` with `credentials: 'same-origin'`.
    A `200` is `signedIn` with its `subject` and `email`, and a `401` is
    `signedOut` (T1).
  - On `/signin`, `refresh` takes `reason` from the query's `error` when it
    is one of `SignInError` (T7).
  - `signIn(p)` calls
    `window.location.assign('/auth/web/start?return=' + encodeURIComponent(p ?? current path))`
    (T6).
  - `signOut` and `signOutEverywhere` `POST` with no body. A `204`, or a
    `401` because the session had already ended, runs the `onClear`
    listeners (**`createCache`**) and sets `signedOut` (T8, T9).
  - `middleware.onResponse`: a `401` sets `signedOut`. The tab's memory
    goes with the navigation to Google that signing in again takes (T3).
- Fails:
  - A `503` or a network error on sign-out throws `SignOutFailed`; the
    state is unchanged (T8).
  - `refresh` with a network error, a `5xx`, or no answer within 10 s:
    from `loading`, `unreachable`; from any other state, the last state is
    kept (T20).
- Bounds: one request per call. `refresh` waits at most 10 s, a chosen
  value: the server's own 10 s `TimeoutMW` answers before it.
- Applies: the web build.
- Tests: T1, T3, T6-T9, T20.
- Sources: None, because it is new.

**`createAuth`, native** (`auth.native.ts`)
- Is: sign-in through **`GET /auth/app/start`**, with the session token in
  `expo-secure-store`.
- Inputs: `serverUrl`, for example `http://localhost:8081` in development
  or the deployed https origin, from `EXPO_PUBLIC_API_URL`; and
  `redirectUri`, for example `simplegoapp://auth`, which must equal the
  server's `auth_app_redirect_uri`.
- Does, for `signIn` (T4):
  1. Makes a 32-byte verifier with `expo-crypto`'s `getRandomBytesAsync`,
     encoded as 43 base64url characters, and its S256 challenge.
  2. Calls `openAuthSessionAsync(serverUrl + '/auth/app/start?challenge=' + challenge, redirectUri)`,
     with the shared, non-ephemeral session (Decisions: "iOS sign-in
     shares Safari's session", owner).
  3. A `success` result reads `code` or `error` from the URL.
     - `code`: `POST /auth/app/token` with `{code, verifier}`.
     - A `200` stores the token under the key `sga.session`, and
       `{subject, email}` as JSON under `sga.user`, both with
       `keychainAccessible: WHEN_UNLOCKED_THIS_DEVICE_ONLY`. When
       `sga.user` held a different subject, it first runs the `onClear`
       listeners, so the last person's saved data is gone before the new
       person's screens render (T21). Then it sets `signedIn`.
- Does, otherwise:
  - `middleware.onRequest` adds `Authorization: Bearer <token>` when a
    token is stored. The token is cached in memory after the first read
    (T2).
  - A `401` answering the current token deletes the token, in the keychain
    and in memory, and sets `signedOut`. It keeps `sga.user` and the saved
    data, so offline viewing goes on (owner, 2026-12-03; T3). A `401`
    answering a token that is no longer current, one sent before a
    sign-out or a new sign-in, is ignored (T3).
  - `refresh`: with no token, `signedOut`, with no request. With a token,
    `GET /auth/session`: a `200` is `signedIn`; a `401` as above; a
    network error, a `5xx`, or no answer within 10 s is `signedIn` as the
    subject and email in `sga.user`, so a phone with no network, or with a
    server it cannot reach, shows its saved data (with no `sga.user`,
    `signedOut`) (T20).
  - `signOut` and `signOutEverywhere`, with a token: `POST` as on the web.
    A `204` or a `401` deletes the token and `sga.user`, runs the
    `onClear` listeners and sets `signedOut` (T8, T9). With no token, the
    state after a `401`, `signOut` sends nothing and does the same local
    clean-up: it is how a person removes the saved data from the phone
    (U5).
- Fails, on sign-out: a `503` or a network error throws `SignOutFailed`,
  with the state, the token and the saved data unchanged (T8).
- Fails, on sign-in (T5):
  - `cancel` or `dismiss`: `signedOut` with `cancelled`.
  - `error=<reason>`: `signedOut` with that reason when it is one of
    `SignInError`, else `unavailable`.
  - A token `400`: `expired`.
  - A network error or `5xx`: `unavailable`.
- Bounds: one auth session and one token request per sign-in; `refresh`
  waits at most 10 s, as on the web.
- Applies: the iOS build.
- Tests: T2-T5, T8, T9, T20, T21, I2.
- Sources:
  - expo-secure-store has no web support: its docs source lists
    `platforms: ['android','ios','tvos','expo-go']`
    (https://github.com/expo/expo/blob/main/docs/pages/versions/unversioned/sdk/securestore.mdx,
    read 2026-12-03, research §4).
  - The shared session is `ASWebAuthenticationSession` with
    `prefersEphemeralWebBrowserSession` false, Apple's default
    (https://developer.apple.com/documentation/authenticationservices/aswebauthenticationsession/prefersephemeralwebbrowsersession,
    read 2026-12-03).
  - Whether the shared session shows iOS's "wants to use … to sign in"
    prompt is **(unverified)**; that page does not say. I2's flow taps
    through it when it appears.

**`createApi`**
- Is: an `openapi-fetch` client (version in **TypeScript libraries**) typed
  by the generated `client/src/api/schema.d.ts`, with `auth.middleware`
  attached.
- Inputs:
  - `baseUrl`: `/v1` on the web, or `<serverUrl>/v1` on iOS. `main.go`
    mounts the API at `BaseURL: "/v1"` (main.go:49).
  - `auth`.
- Does: each call is one `fetch` (T1, T2). A problem body comes back typed
  as `Problem` (T1).
- Fails: as `openapi-fetch` returns errors, unchanged: an error answer is
  `{ error, response }`, never a throw (T1).
- Bounds: None, because it adds no buffering or retry of its own.
- Applies: every API call in an app.
- Tests: T1, T2.
- Sources: the openapi-fetch README calls it "thin wrappers around the
  native fetch API" with "virtually zero runtime"
  (https://github.com/openapi-ts/openapi-typescript/blob/main/packages/openapi-fetch/README.md,
  read 2026-12-03, research §6). That it works on React Native is
  **(unverified)**; T2 runs under the jest-expo ios preset, and I2 runs it
  on the simulator.

**`createCache`**
- Is: a `QueryClient` and a persister for
  `@tanstack/react-query-persist-client` (versions in **TypeScript
  libraries**).
- Inputs: `auth`, and `buildId`, the app's version string.
- Does:
  - **Storage** (T12):
    - native: `createAsyncStoragePersister` over AsyncStorage, key
      `sga.cache`;
    - web: none. The query client holds the data in memory only, for the
      life of the tab (owner, 2026-12-03; Approaches 11).
  - `throttleTime` 1,000 ms, the persister's own default (TanStack's
    createAsyncStoragePersister.md line 118; T12).
  - **Ages** (T10):
    - `maxAge`, on iOS = the app absolute expiry (**Lifetimes**). Saved
      data lasts as long as an app session could.
    - The query client's `gcTime` is `Infinity`. It must be at least
      `maxAge`, and a finite `gcTime` stops working past about 24 days
      (`setTimeout`'s limit), so no finite value fits; `Infinity` turns
      garbage collection off.
    - `staleTime` is 60 s, a chosen value: a screen revisited within a
      minute shows without a refetch, and the planner's writes invalidate
      their own queries.
  - **`buster`**, on iOS = `<subject>:<buildId>`, the subject read from the
    keychain's `sga.user` before the restore. A snapshot saved for another
    subject, or by another build, is thrown away on restore. With no
    `sga.user`, nothing is restored and the snapshot is removed (T10).
  - **Clearing** (T8, T21): `createCache` registers an `onClear` listener
    that calls `queryClient.clear()` and, on iOS, the persister's
    `removeClient()`. `createAuth` runs it on sign-out (`204` or `401`) and
    before a different subject's sign-in. A `401` on any other request
    does not run it (owner, 2026-12-03).
  - **Network on iOS:** `onlineManager.setEventListener` follows
    `expo-network`'s `addNetworkStateListener`, as TanStack's React Native
    guide shows (T13).
- Fails:
  - A snapshot over the bound below is trimmed before it is written: the
    persister's `serialize` drops whole queries, the oldest
    `dataUpdatedAt` first, until the snapshot fits, and `console.warn`
    names how many it dropped (T11). The saved copy then holds the most
    recently loaded data, never a frozen older copy.
  - A storage error is caught and warned; the in-memory cache goes on
    (T19).
- Bounds:
  - 5,000,000 characters per snapshot: 25 times thetraveler's estimated
    itinerary (working in "Scaling", "Device cache"), so normal use never
    reaches it, and a runaway query cannot write an unbounded snapshot.
  - At the bound, a write serialises at most 5,000,000 characters, once
    per `throttleTime` and only after the cache changed.
  - In memory, `gcTime` `Infinity` keeps every query this process loaded
    until a clear or exit; on iOS a restart restores at most one snapshot.
- Applies: every app; saving to the device, on iOS only.
- Tests: T8, T10-T13, T19.
- Sources, all read 2026-12-03 (research §5 for the first two):
  - The persister accepts any storage "that adheres to the `AsyncStorage`
    interface"; `throttleTime = 1000` at line 118:
    https://github.com/TanStack/query/blob/main/docs/framework/react/plugins/createAsyncStoragePersister.md
  - `gcTime` "should be set as the same value or higher than
    persistQueryClient's `maxAge`" (line 20), and its maximum is "about 24
    days" (line 24):
    https://github.com/TanStack/query/blob/main/docs/framework/react/plugins/persistQueryClient.md
  - "Setting it to `Infinity` will disable garbage collection" (line 438):
    https://github.com/TanStack/query/blob/main/docs/framework/react/reference/functions/useQuery.md
  - React Native needs `onlineManager` wired by hand, with an
    `expo-network` example (lines 23-55):
    https://github.com/TanStack/query/blob/main/docs/framework/react/react-native.md

**Tag dependency**
- Is: how a clone depends on the kit.
  - In a clone's `client/package.json`:
    `"@simplegoapp/kit": "github:aghchan/simplegoapp#vX.Y.Z&path:/kit"`.
  - `vX.Y.Z` is the same tag its `go.mod` pins.
  - In this repo, `client/` uses `"workspace:*"`.
- Inputs: the tag.
- Does: pnpm 12 installs the `kit` subdirectory at that tag, and records
  the commit in the lockfile (B4).
- Fails:
  - a tag without `kit/` fails the install; B4 proves a good one;
  - a clone whose kit tag differs from its `go.mod`'s simplegoapp version,
    or that holds a copy of the kit, fails B9, which clones inherit with
    the Go app's `main_test.go`.
- Bounds: one archive or clone per tag.
- Applies: every clone. The clone tool that writes the line is part 3; B9
  holds it on every later bump.
- Tests: B4, B9.
- Sources:
  - https://github.com/pnpm/pnpm.io/blob/main/docs/package-sources.md,
    read 2026-12-03:
    - lines 235-241: `path:` installs a subdirectory;
    - lines 268-276: parameters combine with `&`, as in
      `#beta&path:/packages/simple-react-app`;
    - lines 198-212: a tag is a commit-ish, as in `#v0.0.7`;
    - lines 325-327: a git dependency that ships source is "prepared"
      with the package manager it asks for.
  - The exact form `#vX.Y.Z&path:/kit`, and Metro building the installed
    TypeScript source, are **(unverified)**. B4 checks both: §3's own tag
    push is the first run that resolves a tag (**CI**).

**Hooks, tokens, components and screens** (in `kit/src/`). Sources for
every row: None, because each is new, except where the row names one.

| Element | Is | Inputs | Does | Fails | Bounds | Applies | Tests |
|---|---|---|---|---|---|---|---|
| `AppProviders` | The root provider: on iOS `PersistQueryClientProvider` over **`createCache`**'s client and persister, on the web a plain `QueryClientProvider`, plus the auth context. | `auth`, `cache`, `children`. | On iOS, restores the saved cache after reading `sga.user`, and queries render idle and do not fetch until the restore ends. Calls `auth.refresh()` once on mount. While the state is `loading`, renders `LoadingState` "Checking sign-in…" in place of the screen. Source: persistQueryClient.md lines 181-229 (URL under **`createCache`**). | A restore error calls the persister's `removeClient()` and starts empty (persistQueryClient.md lines 50-55); its `onError` logs `console.warn`. | None, because it holds no data of its own. | Once, in `client/src/app/_layout.tsx`. | T16 |
| `useAuth()` | The current `AuthState` and `signIn`, `signOut`, `signOutEverywhere`. | None, because it reads the context. | Subscribes through `auth.subscribe` and re-renders on each change. | Outside `AppProviders`, it throws `useAuth must be used inside AppProviders`. | None, because it keeps no state of its own. | Every screen that branches on sign-in. | T16 |
| `useConnection()` | `{ online, savedAt }`. | None, because it reads the cache. | `online` follows `onlineManager` (**`createCache`**); `savedAt` is the newest `dataUpdatedAt` of the cache's queries, the time the data on screen was loaded, on both platforms (owner, 2026-12-03); `null` when no query holds data. | None, because it only reads. | None, because it only reads. | Offline banners. | T13 |
| `tokens`, `useTokens()` | **Tokens** as a typed object; the hook returns `tokens.light` or `tokens.dark` by `useColorScheme()`. | The device's colour scheme. | Re-renders when the scheme changes. | A `null` scheme gives light. | The token count of **Tokens**. | Every component. | T14, T17 |
| `Screen` | The page container of **Phone width**; on the web it sets the title to `<title> — <app name>`. | `title`, `children`; the app name from `AppProviders`. | Lays out; sets the title on mount. | None, because it renders props only. | **Phone width**. | Every screen. | T18, E8 |
| `Heading` | The screen title, `heading` type; `tabIndex=-1` on the web. | `children`. | Takes focus after each navigation. | None, because it renders props only. | One per screen. | Every screen. | T18, E7 |
| `Text` | Copy in the type sizes and weights of **Tokens**, in `text` or `muted`. | `variant`, `weight`, `tone`, `children`. | Renders the style. | None, because it renders props only. | The type scale. | All copy. | T18 |
| `Button` | A pressable: `primary`, `secondary` or `danger`. | `label`, `onPress`, `variant`, `disabled`, `disabledReason`, `busy`, `busyLabel`. | Renders **Component states**; `accessibilityLabel` is the label. Disabled: not focusable, `onPress` never runs, the reason shows beside it. Busy: shows `busyLabel`, disabled. | None, because it renders props only. | Touch target at least 44 × 44 px. | Every action. | T18, E7, E8 |
| `LinkButton` | A text link; on the web an `<a href>` through Expo Router's `Link`. | `href`, `label`. | Navigates. | None, because navigation is Expo Router's. | Touch target at least 44 × 44 px. | Header links, "Back to orders". | T18, E7, E8 |
| `TextField` | A labelled input. | `label`, `value`, `onChange`, `error`. | With `error`: shows `Error: <error>` under it, sets `aria-invalid` on the web and the `danger` border. | None, because validation is the screen's. | At least 44 px tall. | Forms. | T18, U3 |
| `Banner` | A status line in `bannerBg` and `bannerText`, `role="status"`. | `word` ("Offline.", "Signed out." or "Couldn't refresh."), `message`, an optional action. | Starts with its word, so meaning never rides on colour alone. | None, because it renders props only. | Wraps at 320 px. | Offline and signed-out states. | T18, U1, U7 |
| `ListRow` | A pressable row. | `title`, `detail`, `onPress`. | Hover and pressed per **Component states**. | None, because it renders props only. | At least 44 px tall. | Lists. | U1, E8 |
| `Stack` | A vertical group: children one under another, a gap apart. | `gap`, one of the spacing scale's values; `children`. | Lays out. Screens arrange content with it and `Row`, never with a style (**The screen rule**). | A gap off the scale is a type error. | The spacing scale. | Every screen's layout. | T18, UI2 |
| `Row` | A horizontal group that wraps at the screen's width. | `gap`, as `Stack`; `align`: `start`, `center` or `between`; `children`. | Lays out; wraps at 320 px. | As `Stack`. | The spacing scale. | The header, button pairs. | T18, E8 |
| `ConfirmDialog` | A modal over React Native's `Modal`, with "Cancel" and a confirm button. | `title`, an optional `message`, `confirmLabel`, `onConfirm`, `onCancel`. | Focus on "Cancel" when it opens; Tab cycles inside; Escape and "Cancel" close it; focus returns to the trigger. | None, because it renders props only. | Two actions. | "Sign out everywhere"; "Sign out" on iOS. | T15, E7 |
| `EmptyState`, `ErrorState`, `LoadingState` | A message with an optional action; `LoadingState` draws skeleton rows with an accessible label. | `message`, an optional `action`. | Renders the **States** text. | None, because they render props only. | One message each. | Every data screen. | U1, U2 |
| `SignInScreen` | "Continue with Google", the only sign-in method (owner, 2026-12-03), the reason line and the busy state. | `useAuth()`. | Calls `signIn(<return path>)`; shows the **States** line for the state's `reason`. | Failures arrive as `reason`. | One action. | `/signin`. | U6, E1, E7 |
| `AccountScreen` | "Sign out", behind a `ConfirmDialog` on iOS, and "Sign out everywhere" behind a `ConfirmDialog`. | `useAuth()`, `useConnection()`. | Shows "Signed in as <email>" above the buttons, or "Signed in." when the email is empty (**Account email**). Calls the action, with "Signing out…" while it runs; both are disabled offline. On iOS, signed out with saved data: "Signed out." in place of the email line; "Sign out" removes the saved data with no request, and "Sign out everywhere" is disabled with the reason "Sign in to sign out everywhere." | `SignOutFailed` shows "Couldn't sign out. Try again." | Two actions. | `/account`. | U5, E4, E5 |
| `WebOnlyScreen` | Says that a screen is on the web, with "Back". | `message`. | Renders the message and a back action. | None, because it renders props only. | One action. | The plain twin of each `.web.tsx` route. | U4, I3 |

### The starter app (`client/`)

Expo SDK 58 with Expo Router 58, in TypeScript. `app.json` sets:
- `web.output: "single"`, `web.bundler: "metro"`;
- `scheme: "simplegoapp"`;
- `ios.bundleIdentifier: "dev.simplegoapp.starter"`;
- `userInterfaceStyle: "automatic"`.

Routes live in `client/src/app/`, as in the SDK 58 default template
(https://github.com/expo/expo/blob/sdk-58/templates/expo-template-default/src/app/_layout.tsx
exists and `app/_layout.tsx` does not, read 2026-12-03).

| Route file | Platform | Screen |
|---|---|---|
| `_layout.tsx` | both | `AppProviders`, the header, and the signed-out guard |
| `signin.tsx` | both | `SignInScreen` from the kit |
| `index.tsx` | both | Orders list |
| `orders/[id].tsx` | both | Order detail |
| `orders/new.web.tsx` | web | New order (web-only sample) |
| `orders/new.tsx` | iOS | `WebOnlyScreen`: "Creating orders is on the web." |
| `account.tsx` | both | `AccountScreen` from the kit |

**Web-only screens**
- Is:
  - A web-only route is `<route>.web.tsx`, beside a `<route>.tsx` that
    renders `WebOnlyScreen`.
  - Code used only by web-only routes lives under `client/src/web/`.
- Inputs: None, because it is a file rule.
- Does:
  - Metro picks the `.web.tsx` file for the web bundle and the plain file
    for iOS (B2). Expo Router requires the plain file, so a deep link
    resolves on both platforms (I3, U4).
  - ESLint's `no-restricted-imports` forbids importing `src/web/**` from
    any file not named `*.web.ts(x)` (B3).
- Fails: lint fails (B3), and the iOS bundle check fails (B2).
- Bounds: None, because it is a rule.
- Applies: every web-only screen. thetraveler's planner board is the first
  real one.
- Tests: B2, B3, I3, U4.
- Sources:
  https://github.com/expo/expo/blob/sdk-58/docs/pages/router/advanced/platform-specific-modules.mdx
  line 18, read 2026-12-03: platform extensions in `src/app` "are
  supported … only if a non-platform version also exists".

**Development, one origin**
- Is:
  - `pnpm --dir client start` runs Metro on `:8081`.
    `client/metro.config.js` proxies every **Reserved paths** pattern, read
    from `client/reserved-paths.json`, to the Go server on `:8080`, with
    `http-proxy-middleware` (version in **TypeScript libraries**).
  - The browser sees one origin, as in production.
  - `local.yml`'s `auth.resource` origin is `http://localhost:8081`, so
    WorkOS returns to Metro, which passes the callback on.
- Inputs: `client/reserved-paths.json`, which B7 writes from
  `app.ReservedPaths(routes(&config{}))`.
- Does: forwards the request and its headers, `Cookie` and
  `Sec-Fetch-Site` included, and passes `Set-Cookie` back (E11).
- Fails: Go down gives the proxy's `502`, and the kit shows `unavailable`
  (E11).
- Bounds: development only. Production serves from Go (**`app.WebApp`**).
- Applies: `client/` development on the web and the iOS simulator.
- Tests: E11, B7.
- Sources:
  - https://github.com/facebook/metro/blob/main/docs/Configuration.md,
    read 2026-12-03:
    - lines 873-885: `enhanceMiddleware` is deprecated but present;
    - lines 889-910: `unstable_middleware` is its replacement.
  - Which one SDK 58's Metro honours is **(unverified)**; E11 fails until
    one works.
  - Fallback if neither works: an unexported dev-only reverse proxy in
    `Handler()`, outside `TimeoutMW`, that sends non-reserved paths to
    Metro when `ENV` is not `PRODUCTION`. E11 then runs against `:8080`.

**Screens.** The kit's tokens and components below are the starter's own
look, and **The UI standard** writes them down for every app on the
framework (owner, 2026-12-03). The other looks in or beside the repo stay
outside it:
- basetobase's dashboard (basetobase/dashboard/src/theme.css), the owner's
  CI tool, not an app on the framework, has its own tokens, Barlow type and
  6 px button radius. It keeps them (owner, 2026-12-03): it is a dense
  desktop tool for one person, and the starter is a phone-first app for
  the public, which needs the phone's own font, 16 px phone margins and a
  dark theme the dashboard lacks;
- the pages design's HTML pages carry no design system;
- recruiter's brief email (recruiter `domain/brief/CLAUDE.md`) is an email,
  not an app.

Every screen uses only the kit's components and tokens (**The screen
rule**; UI2).

| Screen | The one thing it is for | Primary action |
|---|---|---|
| Sign in | Get signed in | "Continue with Google" |
| Orders list | See your orders | Open an order; on the web also "New order" |
| Order detail | See one order | "Back to orders" |
| New order (web) | Create an order | "Create order" |
| Account | End sessions | "Sign out" ("Sign out everywhere" is secondary) |
| Web-only (iOS) | Explain where the screen lives | "Back" |

**Flow.**
1. While the sign-in check runs (`loading`), every route shows
   `LoadingState` "Checking sign-in…". Then:
   - signed in: the route;
   - signed out, on the web: `/signin?return=<path>`;
   - signed out, on iOS: the route from saved data under the signed-out
     banner when saved data exists (`useConnection().savedAt` is not
     `null`), else `SignInScreen`;
   - `unreachable`, on the web: `ErrorState` "Couldn't reach the server."
     with "Try again", which calls `refresh`.
2. "Continue with Google" leads to Google, then back to the return path on
   the web, or to the screen it started from on iOS.
3. A cancel or failure returns to the sign-in screen with its message.
4. From the list, a row opens the detail; "Back to orders" and the
   browser's or iOS's back go back.
5. "New order" on the web opens the form. "Create order" opens the new
   detail. "Cancel" goes back to the list.
6. "Account" is in the header on both platforms, on every screen but
   sign-in. The sign-in screen's header holds the app name only: "Orders"
   and "Account" need a session.
   - "Sign out" goes to the sign-in screen. On iOS it first opens a
     `ConfirmDialog`, "Sign out?", with the message "Your saved orders will
     be removed from this phone." and "Cancel" and "Sign out": sign-out
     clears the saved copy (**`createCache`**), and signing in again needs
     a network.
   - "Sign out everywhere" opens a `ConfirmDialog`, "Sign out
     everywhere?", with "Cancel" and "Sign out everywhere". Confirming
     goes to the sign-in screen.
7. No screen is a dead end: each has the header or a back action.

**States** (each screen; text is exact)

| Screen | Loading | Empty | Error | Offline / signed out with saved data |
|---|---|---|---|---|
| Any route, before the sign-in check ends | `LoadingState` "Checking sign-in…" | — | web, no answer to the first check: `ErrorState` "Couldn't reach the server." with "Try again" | — |
| Sign in | button shows "Signing in…" and is disabled: on iOS while the auth session is open; on the web from the click until the page unloads, and enabled again on a `pageshow` event with `persisted` true, so a page restored by Back from Google is usable | — | one line above the button by reason: `expired` "That sign-in expired. Try again."; `denied` "Sign-in was stopped at Google. Try again."; `unavailable` "Sign-in isn't available right now. Try again in a minute."; `restart` "Sign-in didn't start. Try again."; `cancelled` none; `invalid_request` "Something went wrong. Try again." | — |
| Orders list | three `LoadingState` rows, label "Loading orders…" | `EmptyState` "No orders yet." with "New order" on the web | no saved data: `ErrorState` "Couldn't load orders." with "Try again"; saved data: the saved list stays under `Banner` "Couldn't refresh. Showing orders saved at <time>." with "Try again" | `Banner` (offline) "Offline. Showing orders saved at <time>." above the saved list; signed out with saved data on iOS: `Banner` "Signed out. Sign in to refresh." with "Sign in", which, offline as well, is disabled with the reason "Signing in needs a connection." |
| Order detail | `LoadingState` "Loading order…" | — | `404`: "Order not found." with "Back to orders"; other, no saved copy: "Couldn't load this order." with "Try again" and "Back to orders"; other, with a saved copy: the saved copy under `Banner` "Couldn't refresh. Showing the order saved at <time>." with "Try again" | as the list, from the saved copy; not saved: "This order isn't saved for offline." with "Back to orders" |
| New order | "Create order" shows "Creating…", disabled | — | fields: "Enter a SKU of 1 to 64 characters." / "Enter a quantity from 1 to 999."; request: "Couldn't create the order. Try again." | offline: `Banner` "Offline. Creating needs a connection." and the button disabled with that reason beside it |
| Account | sign-out buttons show "Signing out…", disabled | — | "Couldn't sign out. Try again." | offline: both buttons disabled, `Banner` "Offline. Signing out needs a connection."; signed out with saved data on iOS: "Signed out.", "Sign out" enabled (it sends nothing), "Sign out everywhere" disabled with the reason "Sign in to sign out everywhere." |
| Web-only (iOS) | — | — | — | — |

`<time>` is `useConnection().savedAt` in the device's time zone, formatted
by `Intl.DateTimeFormat` with `timeStyle: 'short'`, and with
`dateStyle: 'medium'` before it when the day is not today: "9:41 AM", or
"Mar 3, 2027, 9:41 AM". "Offline." means the device has no network
(`onlineManager`, **`createCache`**); "Couldn't refresh." means the
network is up and the server failed or timed out.

The list pages by the API's `next_cursor` with "Load more", at the spec's
default `limit` (api/v1/openapi.yml:12). On the web, a successful "Create
order" moves focus to the new detail's heading.

**Keyboard and focus (web).**
- Every action is a `Button`, `LinkButton` or `TextField`. Each renders a
  focusable element: `role="button"` or an `<a>` with `href`.
- The tab order is the visual order: header (app name, "Orders",
  "Account"), then the screen's content top to bottom.
- After a navigation, focus moves to the screen's `Heading`, which has
  `tabIndex=-1`.
- `ConfirmDialog`:
  - focus moves to "Cancel" when it opens;
  - Tab cycles inside it;
  - Escape closes it;
  - focus returns to "Sign out everywhere" on close.
- Enter submits the new-order form from either field.
- A disabled button is not focusable; its reason shows as text beside it.

On iOS, VoiceOver reads in the same order, and each control has an
`accessibilityLabel` equal to its text.

**Phone width (320 px).**
- One column with a 16 px side gutter (the spacing scale's 16). Content is
  at most 720 px wide, centred on the web: a chosen cap that keeps a list
  row's title and detail within one glance on a wide screen.
- The header holds the app name and two text links, which must fit in
  320 − 2 × 16 = 288 px (E8 measures it).
- Long SKUs wrap.
- Every touch target is at least 44 × 44 px.
- There is no horizontal scroll (E8).

**Tokens** (`kit/src/ui/tokens.ts`; light and dark follow the device)

| Token | Light | Dark |
|---|---|---|
| `bg` | `#FFFFFF` | `#0F1115` |
| `surface` | `#F4F5F7` | `#1A1D23` |
| `surfaceHover` | `#E9ECF0` | `#252932` |
| `text` | `#1A1D21` | `#E8EAED` |
| `muted` | `#555E69` | `#A7AFB9` |
| `border` | `#7B848F` | `#6B7480` |
| `primary` | `#1D5BC9` | `#8AB4FF` |
| `primaryHover` | `#174AA6` | `#A9C8FF` |
| `primaryPressed` | `#123B85` | `#C6DAFF` |
| `onPrimary` | `#FFFFFF` | `#0F1115` |
| `danger` | `#B42318` | `#FF8F85` |
| `dangerHover` | `#8F1C13` | `#FFB0A8` |
| `onDanger` | `#FFFFFF` | `#0F1115` |
| `focus` | `#1D5BC9` | `#8AB4FF` |
| `bannerBg` | `#FFF3CD` | `#3B2F00` |
| `bannerText` | `#5C4400` | `#FFE08A` |
| `disabledBg` | `#E4E7EB` | `#2A2E35` |
| `disabledText` | `#5E6772` | `#A7AFB9` |

- Type: the system font. Sizes and line heights in px:
  - caption 13/18;
  - label 14/20;
  - body 16/24;
  - title 20/28;
  - heading 24/32.

  Weights are 400 and 600.
- Spacing: 4, 8, 12, 16, 24, 32, 48.
- Radius: 8.
- Focus ring: 2 px solid `focus`, offset 2 px.
- Elevation, two levels, added for **The UI standard** (owner,
  2026-12-03):
  - `flat`: no shadow. Every surface but an overlay.
  - `overlay`: the `ConfirmDialog` panel. Light: a shadow of `#0F1115` at
    18% opacity, 0 px across, 8 px down, 24 px blur (`boxShadow` on the
    web, the `shadow*` props on iOS). Dark: no shadow, which would not show
    on `bg`, and a 1 px `border` outline instead (`border` on `surface`,
    3.57, in **Contrast pairs**). The panel's fill and the backdrop are not
    set yet (DSN-4, open).

**Contrast pairs** (WCAG 2.x contrast ratio from relative luminance,
computed 2026-12-03; T14 recomputes them). Sources, read 2026-12-03:
- the luminance formula:
  https://github.com/w3c/wcag/blob/main/guidelines/terms/20/relative-luminance.html;
- the 4.5 floor for text and the exemption for inactive components (line
  253): https://github.com/w3c/wcag/blob/main/understanding/20/contrast-minimum.html;
- the 3 floor for borders and focus indicators (line 14):
  https://github.com/w3c/wcag/blob/main/understanding/21/non-text-contrast.html.

| Pair | Floor | Light | Dark |
|---|---|---|---|
| `text` on `bg` / `surface` | 4.5 | 16.91 / 15.50 | 15.68 / 14.01 |
| `text` on `surfaceHover` | 4.5 | 14.27 | 12.08 |
| `muted` on `bg` / `surface` | 4.5 | 6.58 / 6.03 | 8.53 / 7.62 |
| `onPrimary` on `primary` / `primaryHover` / `primaryPressed` | 4.5 | 6.19 / 8.18 / 10.55 | 9.05 / 11.15 / 13.38 |
| `onDanger` on `danger` / `dangerHover` | 4.5 | 6.57 / 8.96 | 8.57 / 10.82 |
| `primary` (links) on `bg` / `surface` | 4.5 | 6.19 / 5.68 | 9.05 / 8.08 |
| `danger` (error text) on `bg` / `surface` | 4.5 | 6.57 / 6.03 | 8.57 / 7.65 |
| `bannerText` on `bannerBg` | 4.5 | 8.31 | 10.22 |
| `disabledText` on `disabledBg` | none (WCAG exempts disabled); kept ≥ 4.5 | 4.63 | 6.15 |
| `border` (inputs, secondary buttons) on `bg` / `surface` | 3 | 3.79 / 3.48 | 3.99 / 3.57 |
| `border` on `surfaceHover` (a hovered or pressed secondary button) | 3 | 3.20 | 3.08 |
| `focus` ring on `bg` / `surface` | 3 | 6.19 / 5.68 | 9.05 / 8.08 |

**Component states**

| Component | Rest | Hover (web) | Pressed | Focus | Disabled |
|---|---|---|---|---|---|
| `Button` primary | `primary` bg, `onPrimary` label | `primaryHover` bg | `primaryPressed` bg | focus ring | `disabledBg`, `disabledText`, not focusable |
| `Button` secondary | `surface` bg, `text` label, 1 px `border` | `surfaceHover` bg | `surfaceHover` bg | focus ring | as primary |
| `Button` danger | `danger` bg, `onDanger` label | `dangerHover` bg | `dangerHover` bg | focus ring | as primary |
| `LinkButton` | `primary` text, underlined | `primaryHover` text | `primaryPressed` text | focus ring | — |
| `TextField` | `bg`, 1 px `border` | — | — | 2 px `focus` border and ring | `disabledBg` |
| `ListRow` | `bg` | `surfaceHover` | `surfaceHover` | focus ring | — |

- **Meaning never rides on colour alone:**
  - an error field shows its message under it, prefixed "Error:";
  - it gets `aria-invalid` and a `danger` border;
  - a banner starts with its word ("Offline.", "Signed out.").
- **Labels** use sentence case: "Sign in", "Sign out", "Sign out
  everywhere", "Continue with Google". The web title of each screen is
  `<Screen> — <app name>`.

### The UI standard (`kit/UI_STANDARD.md`)

The owner ruled (2026-12-03) that every app's screens follow one written
design standard, so that all UI elements are consistent. Three elements
carry it: the document, the screen rule that enforces it in code, and the
design lens block that reviews designs against it.

**`kit/UI_STANDARD.md`**
- Is: the written UI design standard: one Markdown file in the kit, at the
  same git tag as the tokens and components it describes (Decisions: "The
  UI standard lives in the kit"). Its sections, in order:
  1. **Tokens:** the colour table, light and dark; the type scale and
     weights; the spacing scale; the radius; the elevation levels; the
     focus ring. Each is a table of name and value, the values being this
     design's **Tokens**.
  2. **Contrast pairs:** each pair with its floor and ratios, as
     **Contrast pairs** gives them.
  3. **Components:** the inventory, one row per component the kit exports
     (`Screen` through `Row`, and the three shared screens): what it is
     for, its props, and when to use it.
  4. **Component states:** rest, hover, pressed, focus and disabled for
     each interactive component, as **Component states** gives them.
  5. **Layout:** **Phone width**'s rules; one column; `Stack` and `Row`
     for every arrangement, with gaps from the spacing scale; one `Heading`
     and one primary action per screen.
  6. **Words:** sentence case; the banner words ("Offline.", "Signed
     out.", "Couldn't refresh."); "Error:" before a field error; the title
     form `<Screen> — <app name>`.
  7. **The screen rule:** a screen is built only from the kit's components
     and tokens, with no one-off styles (**The screen rule**).
  8. **Changing the standard:** a screen that needs something the kit
     lacks adds the component, token or state to the kit through a design,
     and that design adds its entry here. No screen works around the kit.
- Inputs: the kit's `tokens` and its exported components, which UI1 and
  UI3 compare with the document.
- Does: gives builders and the design lens one place to read the look.
  `kit/CLAUDE.md` and `client/CLAUDE.md` point to it. A clone reads it at
  `node_modules/@simplegoapp/kit/UI_STANDARD.md`, the copy at its kit tag.
- Fails: a token value, a component or a state in the kit that the
  document does not match fails UI1 or UI3.
- Bounds: one file; each value appears once, in its table.
- Applies: every app on the framework, through the kit.
- Tests: UI1, UI3.
- Sources: None, because it is new. Its values are this design's
  **Tokens**, **Contrast pairs**, **Component states** and **Phone
  width**.

**The screen rule** (`kit/eslint.js`, export `uiRules`)
- Is: an ESLint flat config that the kit exports as
  `@simplegoapp/kit/eslint` (`"exports"` in `kit/package.json`) and that
  `client/eslint.config.js` spreads. It turns the standard's rule into lint
  errors.
- Inputs: the files it covers, `client/src/**` and `kit/src/screens/**`.
  `kit/src/ui/**`, where the components are drawn from the tokens, is the
  only place a style is written, and `kit/src/ui/tokens.ts` the only place
  a colour value is.
- Does: in the files it covers, each of these is an error (UI2):
  - a `style` prop, or any prop whose name ends in `Style`
    (`no-restricted-syntax` on `JSXAttribute`);
  - `StyleSheet` from `react-native`, and its drawn primitives `View`,
    `Text`, `Pressable`, `TouchableOpacity`, `TextInput` and `Image`
    (`no-restricted-imports`). `FlatList` and `ScrollView` stay allowed:
    without a style prop they draw nothing of their own;
  - a string that is a colour: `#` and 3, 4, 6 or 8 hex digits, or one
    starting `rgb(`, `rgba(`, `hsl(` or `hsla(` (`no-restricted-syntax` on
    `Literal` and `TemplateElement`).
- Fails: `eslint client` fails the `client` job, and `eslint kit` the
  `kit` job (**CI**).
- Bounds: syntax rules only. A screen that arranges kit components badly
  still passes; the design lens and E10's screenshots catch that.
- Applies: this repo's `client/` and kit screens, and every clone, which
  UI4 holds to the rule.
- Tests: UI2, UI4.
- Sources: ESLint's core rules `no-restricted-syntax` and
  `no-restricted-imports`
  (https://github.com/eslint/eslint/blob/main/docs/src/rules/no-restricted-syntax.md,
  https://github.com/eslint/eslint/blob/main/docs/src/rules/no-restricted-imports.md;
  not re-read 2026-12-03). B3 already relies on `no-restricted-imports`.

**The design lens block** (`bluebird.md`, §5)
- Is: a `## UI standard` block in the design lens, which reviews every
  design that adds or changes a screen:

  ```
  ## UI standard
  - An app that depends on `@simplegoapp/kit` has a written UI standard: `kit/UI_STANDARD.md` in simplegoapp, `node_modules/@simplegoapp/kit/UI_STANDARD.md` in a clone. It is the established look.
  - A screen built from anything but the kit's components and tokens, or with a one-off style → `flaw`.
  - A new component, token or state with no entry added to the standard → `flaw`.
  ```
- Inputs: the design under review, and the standard at the repo's kit tag.
- Does: holds every design to the standard before code exists; UI2 holds
  the code after.
- Fails: a design that breaks it gets the challenge named.
- Bounds: four lines; the lens grows from 13 to 17 non-empty lines, within
  the 40-line cap (plugins/standard/standard_test.go:24).
- Applies: every repo with the standard plugin.
- Tests: R1.
- Sources: plugins/standard/skills/system-design/lenses/bluebird.md (13
  lines, read 2026-12-03).

### CI

| Job | Runner | Steps |
|---|---|---|
| `verify` (changed) | ubuntu-latest, with a Postgres service: the image, port 5434, database and password that pkg/postgres/service_test.go:20-24 names | as today, plus Node and pnpm (**Tools**) through `actions/setup-node@v6`, as the `plugin` job sets up Node (.github/workflows/ci.yml:26-28), before `make check-api`; `REQUIRE_POSTGRES=1`, so a Postgres-backed test fails instead of skipping; its `go test` runs B7, B9, F1, M1-M3, Q1, Q2, Q4, N11 and every S and N case |
| `kit` | ubuntu-latest | `pnpm install --frozen-lockfile`; `tsc --noEmit -p kit`; `eslint kit`; `jest` under the `jest-expo/ios` and `jest-expo/web` presets |
| `client` | ubuntu-latest | `tsc --noEmit -p client`; `eslint client`; `jest` (both presets); `expo export --platform web` and `--platform ios`; B2, B3, B5, B6, B8; `make check-api`; B4 (below) |
| `web-e2e` | ubuntu-latest, Postgres 17 service | `expo export --platform web`; `go build`; run fakeworkos and the server with `.basetobase/ci/local.yml` and a fresh `AUTH_WEB_SECRET` (**Config keys**); `npx playwright install --with-deps chromium`; Playwright E1-E10; then Metro and a second server for E11; screenshots uploaded as an artifact |
| `ios` | `macos-26` **(unverified label; §4 checks, fallback `macos-15`)** | `expo prebuild --platform ios --clean`; `xcodebuild` Release for the simulator (I1); Postgres from Homebrew; fakeworkos and the server, with a fresh `AUTH_WEB_SECRET`; Maestro flows I2, I3 |

The `ios` job runs on pull requests that change `client/`, `kit/` or
`pkg/auth/`, and on `main`.

**Triggers and tags.** ci.yml runs today on pushes to `main` and on pull
requests (.github/workflows/ci.yml:2-7). It gains `push: tags: ['v*']`.
B4 runs three ways:
- on every pull request, with the PR head's SHA as the ref;
- from §4 on, on every pull request also with the newest existing tag that
  holds `kit/`, so pnpm resolves a tag name, as a clone's install does;
- on a tag push, with that tag.

A failing tag run means the part is not done: no clone may name that tag,
and the fix ships as the next patch tag, whose run must pass.

## Data model and migrations

Two new tables, created by AutoMigrate from `main.go`'s `models` list
(main.go:58-60), as every model is. Their model types live in `pkg/auth`
and `main.go` registers them, as the rewritten rule allows (owner,
2026-12-03; "Fit"). Q4 reads the result back.

**`auth_sessions`**

| Column | Type | Null | Default | Note |
|---|---|---|---|---|
| `id_hash` | `bytea` | no | none | primary key; SHA-256 of the 32-byte token |
| `subject` | `varchar(255)` | no | none | WorkOS user id |
| `kind` | `varchar(8)` | no | none | `web` or `app` |
| `email` | `varchar(320)` | no | `''` | the Google account's email (**Account email**) |
| `created_at` | `timestamptz` | no | none | |
| `last_seen_at` | `timestamptz` | no | none | |
| `expires_at` | `timestamptz` | no | none | absolute expiry |

Indexes:
- `auth_sessions_subject_seen (subject, last_seen_at)`, for the cap read
  and sign-out everywhere;
- `auth_sessions_kind_seen (kind, last_seen_at)`, for the sweep's idle
  rules, which filter on both;
- `idx_auth_sessions_expires_at (expires_at)`, for the sweep's absolute
  rule.

**`auth_handoffs`**

| Column | Type | Null | Default | Note |
|---|---|---|---|---|
| `code_hash` | `bytea` | no | none | primary key |
| `subject` | `varchar(255)` | no | none | |
| `email` | `varchar(320)` | no | `''` | passed on to the session |
| `challenge` | `varchar(43)` | no | none | the app's S256 challenge |
| `expires_at` | `timestamptz` | no | none | |

Index: `idx_auth_handoffs_expires_at (expires_at)`. Sign-out everywhere's
delete by `subject` scans this table: up to 3,600 rows per instance between
sweeps, about 2.5 MB (working in "Scaling", "Rows").

**Safety.**
- New tables only: the version still serving neither reads nor writes
  them.
- No backfill.
- Rolling back the code leaves the tables inert. Drop them by hand only
  when the app retires sessions.

## Scaling

**Load.**
- thetraveler, an estimate until its own design sets it: 10 people (the
  owner's figure, pages design "Scaling"), each making up to 200 API
  requests on a planning day (about 100 screen views at two calls each), so
  10 × 200 = 2,000 requests a day; 2,000 / 86,400 s is far under 1 per
  second.
- The design point for this standard, a chosen figure: 50 requests per
  second per instance, 2.5 times thetraveler's busiest plausible second
  (all 10 people loading a two-call screen at once: 10 × 2 = 20 requests).

**Hot path: a signed-in request with a session.**
- One primary-key `SELECT` on `auth_sessions`, returning at most one row.
  - Row size, worst case, from Postgres's storage layout: tuple header 24
    bytes + `id_hash` 33 (32 + a 1-byte length) + `subject` up to 259
    (255 + the 4-byte length a value over 126 bytes takes) + `kind` 4 +
    `email` up to 324 (320 + 4) + three `timestamptz` of 8 = 24, plus up
    to 7 bytes of alignment and a 4-byte line pointer: at most 679 bytes.
  - Time: an estimate of about 1 ms, the basis being one B-tree descent of
    three or four 8 KB pages already in memory plus one round trip to a
    Postgres on the same network. Q3 measures it in §1.
- Touch writes: at most one row change per session per touch interval
  (**Lifetimes**), held by the touch's condition (**Caller resolution**
  step 4).
  - At the "Rows" worst case of 200,000 sessions, all in use:
    200,000 / 3,600 s ≈ 56 updates a second for the whole database.
  - `last_seen_at` is in two indexes, so every touch is a non-HOT update:
    a new row version and two new index entries, the old ones left for
    autovacuum. At 56 a second × 679 bytes, about 38 KB of dead row
    versions a second at worst; accepted.
- At 50 rps: 50 selects per second. At 10x, 500 rps: 500 selects per
  second × 1 ms = 0.5 connections busy on average.
- What breaks first at 10x is Postgres latency, not the query count.
  **The lookup limit** holds session lookups and token redemptions to 32
  connections per instance, and refuses the excess with `503` once a
  lookup takes more than 64 ms at 500 rps (working under **The lookup
  limit**). The pool itself has no limit (pkg/postgres/service.go:115-130,
  `connect`), so the app's other queries, and a Postgres that allows 32
  connections per instance for sign-in on top of them, are the host's to
  size in part 3.
- No session cache: the Decisions entry "No session cache" holds the call.

**Rows.**
- At most the session cap (**Lifetimes**) per subject, plus a row for
  each start that raced, until the subject's next start (**Start a
  session**).
  - thetraveler: an estimate of 10 people × 3 devices = 30 rows.
  - At 10,000 subjects × the session cap = 200,000 rows × 679 bytes =
    about 136 MB at worst. The email is 324 of those bytes, about 65 MB
    (owner, 2026-12-03).
  - Indexes, at worst, with 12 bytes of overhead per entry (an 8-byte
    index tuple header and a 4-byte line pointer): primary key
    200,000 × (33 + 12) = 9 MB; `(subject, last_seen_at)`
    200,000 × (259 + 8 + 12) = 56 MB; `(kind, last_seen_at)`
    200,000 × (4 + 4 of alignment + 8 + 12) = 5.6 MB; `(expires_at)`
    200,000 × (8 + 12) = 4 MB. In all 136 + 9 + 56 + 5.6 + 4 ≈ 211 MB at
    worst.
- The sweep runs hourly, and each of its statements is an index range
  scan over only the rows it deletes ("Data model and migrations").
- Handoffs. A redeemed code is deleted at once. An unredeemed one, from
  an app killed mid-sign-in or a lost redirect, stays until the hourly
  sweep.
  - Each handoff needs an exchange, and the exchange limit starts at most
    60 in any 60 s per instance (below). So between sweeps the table holds
    at most 60 × 60 = 3,600 rows per instance. At most 60 of them are
    live, since the handoff lifetime is no longer than the limit's window.
  - Row size, worst case: tuple header 24 + `code_hash` 33 + `subject` up
    to 259 + `email` up to 324 + `challenge` 44 + `expires_at` 8, plus up
    to 7 bytes of alignment and a 4-byte line pointer: 703 bytes.
    3,600 × 703 bytes ≈ 2.5 MB per instance.
  - Sign-out everywhere's delete by `subject` scans that much, with no
    index on `subject`; accepted, since such an index would add a write to
    every app sign-in to save a scan of about 2.5 MB.

**Sign-in.** The pages design's **The exchange limit**: at most 4 in
flight and 60 started in any 60 s, per instance (pages design "The
exchange limit"). It now covers web and app sign-ins together.

**Web export.**
- B8 caps the starter's export at 16 MiB and its largest file at 4 MiB, a
  chosen budget. `app.WebApp`'s 64 MiB bound is 64 / 16 = 4 times the
  budget, so an app may grow before it must raise the bound. Its 10,000
  files guard against a wrong `web_dir`; they are not a budget, and B8
  records the starter's real count.
- In memory: the export, once: at most the 16 MiB budget for the
  starter, and at most the 64 MiB bound for any app.
- Per request: no copy of the file. The web app's answers stream from the
  in-memory export outside `TimeoutMW`'s buffer (**`app.WebApp`**; V12),
  so a request holds only net/http's own small write buffers, whatever the
  file's size. Were each answer buffered, 500 first visits at once at 10x
  would hold 500 × 4 MiB = 2 GiB for the starter, and 500 × 64 MiB at the
  bound; streamed, they hold the export once.
- A slow reader holds its connection until the server's 15 s
  `WriteTimeout` (app/app.go:121) ends it; a cap on concurrent readers is
  the host's proxy's, with the rest of connection limits (part 3).
- Repeat visits fetch only `index.html`, since hashed assets are
  `immutable` (**`app.WebApp`**); B8 records its size.

**Device cache.**
- On iOS, at most **`createCache`**'s snapshot bound, written at most once
  per `throttleTime`. The web writes nothing to the device (owner,
  2026-12-03): its tab holds what it loaded, in memory.
- thetraveler's itinerary, an estimate: about 200 items × about 1 KB = about
  200 KB. The basis for 200 items is a two-week trip at about 14 places,
  travel legs and notes a day (14 × 14 = 196). The basis for 1 KB is about
  ten text fields (name, address, times, notes, ids) of up to 100
  characters each as JSON.
  `createCache`'s bound is 5,000,000 / 200,000 = 25 times that.
- AsyncStorage on iOS documents no size cap **(unverified)**; T11 keeps
  writes under the bound either way.

**API pages.** The list uses the spec's limit, 20 by default and 100 at
most (api/v1/openapi.yml:12). The controller clamps it, as today
(app/controller/orders/controller.go:54-63).

**CI volume**, an estimate for thetraveler, a private repo: 20 pull
requests a month, two pushes each, each merged. That is 40 pull-request
runs and 20 `main` runs, 60 runs of each job a month, if thetraveler copies
this repo's triggers. Its cost is in "Infrastructure and dependencies",
"Services and cost".

## Infrastructure and dependencies

**Go.** No new module.
- `golang.org/x/net` v0.57.0 is already in the graph (go.mod:124,
  indirect); `app` now imports `x/net/html`, making it direct.
- gorm v1.31.2 (go.mod:23) provides `clause.Returning`.

**Tools.**
- Node 24, already used by the `plugin` job through
  `actions/setup-node@v6` (.github/workflows/ci.yml:26-28). Expo 58.1.1
  declares `"node": "^22.13.0 || ^24.3.0 || ^26.0.0 || >=27.0.0"`
  (https://registry.npmjs.org/expo/58.1.1, `engines`, read 2026-12-03).
- pnpm 12.25.1 (https://registry.npmjs.org/pnpm/latest, read 2026-12-03),
  pinned in the root `package.json`'s `packageManager`.
- Xcode: the runner's default. The minimum Xcode for React Native 0.88.1
  is **(unverified; §4 checks)**.
- Maestro CLI: the newest release on the day §4 is built, pinned by exact
  version in the workflow **(unverified)**.
- Playwright: `@playwright/test` in the table below, with the Chromium it
  installs.

**TypeScript libraries.** Exact versions with a lockfile: see the Decisions
entry "Exact library versions". Every row was read 2026-12-03 from one of
three sources, named in the Source column:
- **SDK**: https://raw.githubusercontent.com/expo/expo/sdk-58/packages/expo/bundledNativeModules.json
- **Template**: https://github.com/expo/expo/blob/sdk-58/templates/expo-template-default/package.json
- **npm**: `https://registry.npmjs.org/<package>/latest`, with the
  package's name in place of `<package>`.

| Package | Version | In | Source |
|---|---|---|---|
| `expo` | 58.1.1 | client (kit peer) | npm |
| `expo-router` | 58.0.34 | client (kit peer) | SDK |
| `react` / `react-dom` | 19.3.0 | client | SDK |
| `react-native` | 0.88.1 | client | SDK |
| `react-native-web` | 0.21.4 | client | SDK |
| `react-native-safe-area-context` | 5.11.1 | client | SDK |
| `react-native-screens` | 4.30.1 | client | SDK |
| `@expo/metro-runtime` | 58.0.18 | client | SDK |
| `expo-secure-store` | 58.0.3 | client (kit peer) | SDK |
| `expo-web-browser` | 58.1.0 | client (kit peer) | SDK |
| `expo-crypto` | 58.0.9 | client (kit peer) | SDK |
| `expo-network` | 58.0.6 | client (kit peer) | SDK |
| `expo-linking` | 58.0.17 | client | SDK |
| `expo-constants` | 58.0.16 | client | SDK |
| `expo-status-bar` | 58.0.5 | client | SDK |
| `expo-dev-client` | 58.0.22 | client | SDK |
| `@react-native-async-storage/async-storage` | 2.2.0 (the SDK's; npm's 3.1.1 is not used) | client (kit peer) | SDK (npm for 3.1.1) |
| `@tanstack/react-query` | 5.108.4 | client (kit peer) | npm |
| `@tanstack/react-query-persist-client` | 5.108.4 | client (kit peer) | npm |
| `@tanstack/query-async-storage-persister` | 5.108.4 | client (kit peer) | npm |
| `openapi-fetch` | 0.17.0 | kit | npm |
| `openapi-typescript` | 7.13.0 | client (dev) | npm |
| `typescript` | 6.0.3 (the template's `~6.0.3`) | dev | Template |
| `@types/react` | 19.3.3 | dev | npm, within the template's `~19.3.0` |
| `jest` | 30.5.2 | dev | npm |
| `jest-expo` | 58.0.16 | dev | SDK |
| `@react-native/jest-preset` | 0.88.1 (jest-expo's peer) | dev | npm (jest-expo 58.0.16's `peerDependencies`) |
| `@testing-library/react-native` | 14.1.1 | dev | npm |
| `eslint` | 10.16.0 | dev | npm |
| `eslint-config-expo` | 58.0.4 (peer `eslint >=8.10`) | dev | SDK |
| `http-proxy-middleware` | 4.2.2 | client (dev) | npm |
| `@playwright/test` | 1.65.2 | client (dev) | npm |

**Services and cost.**

| Item | Unit price | Use | Monthly |
|---|---|---|---|
| WorkOS | $0 for 1,000,000 monthly active users (connector design) | no new users; two more redirect URIs | $0 |
| GitHub Actions, this repo | Standard GitHub-hosted runners, macOS included, are free in public repositories (GitHub docs, https://github.com/github/docs/blob/main/content/billing/concepts/product-billing/github-actions.md lines 127-129, read 2026-12-03) | per pull request, by the **CI minutes** estimate below | $0 |
| GitHub Actions, thetraveler (private) | Included compute each month: $12 on GitHub Free, $18 on Pro (https://github.com/github/docs/blob/main/content/billing/reference/product-usage-included.md lines 36-37, read 2026-12-03). Per minute: Linux 2-core $0.006, macOS $0.062 (https://github.com/github/docs/blob/main/data/reusables/billing/actions-standard-runner-prices.md lines 4 and 8, read 2026-12-03) | at the **CI volume** estimate ("Scaling"), 60 runs of each job (**CI minutes**): the three Linux jobs 60 × (3 + 5 + 6) min × $0.006 = 60 × $0.084 = $5.04; `ios` 60 × 25 min × $0.062 = 60 × $1.55 = $93.00; in all $98.04. The credit left after the Linux jobs covers (12 − 5.04) / 1.55 ≈ 4.5, so 4 `ios` runs on Free, and (18 − 5.04) / 1.55 ≈ 8.4, so 8 on Pro | $0. The account's Actions budget is $0 (owner, 2026-12-03), so paid use stops when the included credit is spent: at this estimate, $98.04 of runs meet a $12 credit on Free or $18 on Pro, and later runs that month do not start. That a $0 budget stops runs, rather than only warning, depends on its "stop usage" setting **(unverified)**; the owner task below sets it. Part 3 sets thetraveler's own triggers within the credit ("reusable CI across repos" is its non-goal here) |
| Apple Developer Program | 99 USD a membership year (https://developer.apple.com/programs/enroll/, read 2026-12-03) | not needed: simulator builds only | $0 until the iOS slice |
| npm registry | $0 | third-party packages only; the kit comes from git | $0 |

**CI minutes**, an estimate, not a measurement: `kit` 3 min, `client`
5 min, `web-e2e` 6 min, `ios` 25 min a run. Basis: each is a cold
`pnpm install` (no cache yet) plus the job's steps; `ios` adds a cold
Xcode build of React Native and every Expo native module, the bulk of its
time, then Maestro's flows. §4's PR records each job's measured minutes,
and part 3 sets thetraveler's schedule from those, not from this
estimate.

**Config keys.** Two new keys, each with its default and where it is set
in **Config keys**: `auth_app_redirect_uri` (committed in `config.yml` as
`simplegoapp://auth`; empty means off) and `web_dir` (`WEB_DIR`; empty
means `client/dist`). The other `auth` keys are the connector and pages
designs'; `config.yml` holds placeholders for them, and four gain `env`
tags so production sets them in the host (**Config keys**; owner,
2026-12-03).

**Secrets.** None new in production.
- Holder and rotation for `auth_api_key` and `auth_web_secret` are the
  pages design's secrets table
  (docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md:576-585):
  the owner holds both in the host's environment variables,
  `AUTH_API_KEY` and `AUTH_WEB_SECRET`, and rotates either by changing the
  variable and restarting. The connector design's rule for every secret
  says the same
  (docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md:628-630).
- `auth_web_secret` now also seals the **App sign-in state**. Rotating it
  ends app flows started within the app state lifetime (**Lifetimes**) as
  `expired`, as it ends web flows. A leaked value forges app states as well
  as flow cookies; the same rotation ends both.
- Sessions survive a rotation: they are database rows, not sealed values.
- CI commits no sealing key: each job that starts the server makes one per
  run (**Config keys**).

**Owner tasks, done in thetraveler's setup.**
- Set the GitHub account's Actions budget to $0, with usage stopped when
  it is reached (owner, 2026-12-03).
- Set `AUTH_ISSUER`, `AUTH_RESOURCE`, `AUTH_JWKS_URL`, `AUTH_CLIENT_ID`,
  `AUTH_API_KEY` and `AUTH_WEB_SECRET` in the host's environment (the host
  is part 3's).
- In WorkOS production Redirects, add `<origin>/auth/app/callback` beside
  the pages design's `/auth/web/callback`.
- In WorkOS staging, add `http://localhost:8081/auth/web/callback` and
  `http://localhost:8081/auth/app/callback` for development.

**Switching off.**

| Resource | To switch off | Who | What stays |
|---|---|---|---|
| Web sessions | Remove `app.WebApp` and deploy. | developer | `auth_sessions` rows, inert; the sweep stops with the entries. |
| App sign-in | Remove `app.AppSignIn` and `auth_app_redirect_uri`, and deploy. | developer | `auth_handoffs`, inert; the WorkOS redirect URI, inert. |
| The `ios` CI job | Delete the job. | developer | Nothing. |

## Security

**Callers.** The **Routes** table names each route's caller. Every route
not marked public needs a session or a connector token.

**Sign-in methods.** Google is the only one (owner, 2026-12-03). Every
authorize URL this design builds names `provider=GoogleOAuth` (S1, N1),
and every sign-in screen has one button, "Continue with Google" (E1). Apple's
App Store rules for apps whose only sign-in is a third party's are
**(unverified**, not read**)**: the iOS slice, which owns App Store
submission, checks them first.

**Input at the edge.** Each route's **Inputs** gives its types, bounds
and formats, and **Caller resolution** checks the cookie and bearer values'
lengths before any lookup. A value outside them is refused before it
reaches the database or WorkOS.

**Web cookie.** **The session cookie** gives its attributes: `HttpOnly`,
so no script reads it; `Secure` with the `__Host-` prefix, so the host and
`Path=/` are fixed; and `SameSite=Strict`.

**CSRF.** Two layers:
1. `SameSite=Strict` keeps the cookie off cross-site requests.
2. Every cookie-authenticated request, `GET` included, must carry
   `Sec-Fetch-Site: same-origin` (S10). Page script cannot set that
   header.

The API's JSON-only binding is not a third layer: a body with no
`Content-Type` binds as JSON (pkg/http/codec.go:33-37), and a cross-site
`fetch` can send one.

`CORS` never sends `Access-Control-Allow-Credentials`
(pkg/http/middleware.go:185-202), so another origin cannot read a
cookie-authenticated answer.

**Login CSRF.**
- On the web, the pages design's `Sec-Fetch-Site` rule on `Begin` holds
  for the start route.
- In the app, a code redeems only with the verifier of the app that
  started the flow (N8).

**Session fixation.** See **Session fixation**.

**Custom-scheme hijack.** See **The custom-scheme hijack**.

**Token storage.**

| Where | What | Protection |
|---|---|---|
| Browser | nothing in script; the cookie only | `HttpOnly`, `Secure`, `__Host-`, `Strict` |
| iOS | the **App session token** (`sga.session`), and the signed-in user's subject and email (`sga.user`), in the keychain | `WHEN_UNLOCKED_THIS_DEVICE_ONLY`: not in backups, not moved to another device |
| Postgres | SHA-256 of each token and code | a database leak gives no usable token |

**Content Security Policy** for the served export: **`app.WebApp`** gives
the header. In short, no inline script runs except one the server hashed
from the export, API calls stay on the origin, and nothing may frame it.

**Personal data.**

| Data | Stored | Logged | Sent | Kept |
|---|---|---|---|---|
| Subject (WorkOS user id) | `auth_sessions`, `auth_handoffs`; the iPhone keychain (`sga.user`) | never by this design's lines | `GET /auth/session` and the token answer, to the person themself | rows: until the session ends or the sweep; the keychain: until sign-out on the phone or a different user's sign-in |
| Email (the Google account's) | `auth_sessions`, `auth_handoffs`; the iPhone keychain (`sga.user`) | never (G1) | `GET /auth/session` and the token answer, to the person themself; shown on Account | as the subject (owner, 2026-12-03; **Account email**) |
| API data (thetraveler: trips, places, people) | on the web, the tab's memory only; on the iPhone, AsyncStorage in the app's sandbox | never | — | web: until the tab closes or reloads. iPhone: until sign-out on the phone, a different user's sign-in, or **`createCache`**'s `maxAge`, 90 days after it was saved; a `401`, or sign-out everywhere from another device, leaves it (owner, 2026-12-03) |

The profile is never read. The email is read for sessions only and shown
to the person themself (owner, 2026-12-03); a pages-only app reads neither
(pages design, owner).

**Logs.**
- The request log holds the method and path only, never the query
  (pkg/http/middleware.go:109-115). So callback codes and states never
  reach it.
- This design's own log lines are fixed phrases. The email is never
  logged; G1 checks it with the tokens.
- Web app paths are logged raw. `client/CLAUDE.md` forbids putting a
  capability in a web app path: a capability link is an `app.Page`
  (pages design).

**Rate limits.**
- The two starts cost one seal each, with no outbound call and no
  storage.
- The callbacks share the pages design's **The exchange limit** (its
  numbers are in "Scaling", "Sign-in").
- Session lookups and the token route share **The lookup limit**: at
  most 32 in flight per instance, the excess refused with `503` and no
  query. A flood of forged values cannot take more Postgres connections
  than that.
- No per-caller limit exists in the framework (connector design
  "Non-goals").

## Failure and rollback

| Failure | What the person sees | Test |
|---|---|---|
| Postgres down | Session callers get `503` `sign-in check unavailable`; the kit shows `ErrorState` with "Try again"; iOS shows its saved data with the error | S16, T3 |
| Postgres slow, or a flood of forged session values | Past **The lookup limit**, session callers get `503` `sign-in check busy` at once, with no query | S26 |
| WorkOS down | New sign-ins end `unavailable`; existing sessions keep working, with no WorkOS call | S5, N5, S25 |
| Network lost on iOS | Saved data with the offline banner | T13, I2 |
| Server unreachable when the app starts | Web: `ErrorState` "Couldn't reach the server." with "Try again". iOS holding a token: its saved data, as the stored user, under "Couldn't refresh." | T20, U7, I2 |
| A page's sign-in succeeds but its web session does not start | The page's action stands; the person lands on its path signed out of the web app, and one more "Continue with Google" signs them in without repeating the action | S6 |
| Network lost in an open web tab | Saved data with the offline banner | E9 |
| Session ended elsewhere | Next call `401`; web goes to sign-in; iOS keeps saved data with "Signed out. Sign in to refresh." (owner, 2026-12-03) | S18, E5, T3, U7 |
| Handoff insert fails | The app shows "Sign-in isn't available right now." | N5 |
| Missing web export in production | Startup panic; the host's health check fails the deploy | V7 |
| Stale tab after a deploy asks for an old asset | `404` problem, never HTML; a reload fetches the new `index.html` | V3 |

**Rollback.**
- Each part ships alone and is undone by reverting its PR.
- Tables are additive and inert after a revert.
- A revert of §1 after it shipped drops web sign-ins back to the pages
  design's behaviour. Version-2 (web app) flow cookies in flight end
  `expired`, which is the pages design's handling of an unknown version;
  page sign-ins in flight, version 1, carry on.
- Re-deploying §1 after a revert revives only rows still within their
  expiries. A sign-out made before the revert deleted its row, so nothing
  that was ended comes back.
- Tests: S8 proves the new code reads a version-1 cookie as a page flow,
  so the deploy ends no page sign-in in flight. The reverse is recorded
  in the PRs, not left to an old suite: §1's PR runs the tree from before
  §1 against the §1 tables with a version-2 flow
  cookie (`expired`) and a `__Host-session` cookie (`401` from the
  connector check, no panic); §2's PR does the same with an `sgs1_` bearer
  (`401`) ("Delivery"). The pages design's W4 as it stood before §1, which
  a revert restores with the code, also holds the version-2 case.

## How we'll know it works

Go tests run in `go test ./... -count=1 -race`. None needs WorkOS, Google
or a network: WorkOS is the fake.

Tests that need Postgres connect through one helper,
`postgrestest.Open(t)` in `pkg/postgres/postgrestest`; the check at
pkg/postgres/service_test.go:20-24 moves into it. Without Postgres on
:5434 it skips, as today, unless `REQUIRE_POSTGRES=1` is set, when it
fails. `verify` sets it and runs Postgres (**CI**), so no Postgres-backed
case passes in CI by skipping.

Tests replace the clock and randomness in `pkg/auth`, as the pages design's
tests do. A case uses a fake `postgres.Service` only where it names the
fake DB; every other S and N case runs against Postgres, so the statements,
conditions and indexes it relies on are executed. Every bound is tested at
the limit and one past it.

**Web sessions (`pkg/auth` and `app/`)**

- **S1.** `GET /auth/web/start?return=/orders/ord_1` with
  `Sec-Fetch-Site: same-origin` answers `302` to the authorize URL with the
  pages design's parameters, `provider=GoogleOAuth` among them.
  `__Host-signin` opens to layout version 2 and data `/orders/ord_1`.
- **S2.** The start's `return`:
  - missing, two values, 513 bytes and `https://evil.example/` each give
    data `/`;
  - the last logs `auth: web start got an unsafe return path`;
  - 512 safe bytes are kept.
- **S3.** `Sec-Fetch-Site` `cross-site`, `same-site`, `none` and missing:
  each answers `303` to `/signin?error=restart&return=%2Forders%2Ford_1`,
  with no `Set-Cookie`.
- **S4.** A kind-1 callback with the fake answering `user_01TEST`:
  - answers `303` to `/orders/ord_1`;
  - sets **The session cookie** with value `v` of its length, with
    `Path=/`, `Max-Age` = the web absolute expiry (**Lifetimes**) in
    seconds, `HttpOnly`, `Secure` and `SameSite=Strict`;
  - stores one row with `id_hash` = sha256(decode(`v`)), `kind` `web`,
    `subject` `user_01TEST`, `email` `user_01TEST@example.test` and
    `expires_at` = now + the web absolute expiry;
  - calls the app's result zero times;
  - clears `__Host-signin`, as the pages design's callback does from its
    step 3.3 on
    (docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md:321-322);
  - replayed with the same `__Host-signin` value and query, answers `303`
    to `/signin?error=expired&return=…` (the fake answers `400` for the
    used code) and adds no row.
- **S5.** A kind-1 callback:
  - for each input of the pages design's W3-W7 (its "How we'll know it
    works", "Web sign-in"), answers `303` to
    `/signin?error=<expired|denied|unavailable>&return=…`, the reason
    mapped from W3-W7's outcome, with no row and no session cookie;
  - with a good exchange and the fake DB failing the insert, answers `303`
    to `/signin?error=unavailable&return=%2Forders%2Ford_1`, with no
    session cookie;
  - with the fake answering a `user.id` of 256 bytes: `303` to
    `/signin?error=unavailable&return=…`, no row; of 255 bytes, and of 1
    byte: a session for that subject;
  - with the fake answering an email of 320 bytes: the row keeps it; of
    321 bytes, a number, or none: the row's email is empty, the log holds
    `auth: sign-in answer has no usable email`, and the session starts.
- **S6.** A kind-0 callback (a version-1 cookie) with `app.WebApp`, the
  shared sign-in:
  - calls `SignedIn` once, then stores a `web` row and sets the cookie on
    the `303` to `SignedIn`'s path; `GET /auth/session` with that cookie
    answers `200` with the same subject;
  - the half-failure, with the fake DB failing the insert: the same `303`,
    no `Set-Cookie`, the log `auth: session not started`, and `SignedIn`
    called once. Following the `303`, `GET /auth/session` answers `401`.
    A kind-1 sign-in after it (S4's steps) stores a row and calls
    `SignedIn` zero more times;
  - with the fake answering a `user.id` of 256 bytes: `SignedIn` runs once
    and the half-failure follows, with no query for the row;
  - with `SignedIn` returning an error: the `303` to `Failed`'s path, with
    no row and no cookie.
- **S7.** With no `app.WebApp`, goal 8's no-web-app test (owner):
  - `BeginWebSignIn` writes a version-1 cookie, byte for byte the pages
    design's layout and length, and answers the `302` to the authorize URL
    even with a `__Host-session` cookie on the request;
  - a kind-0 callback matches the answer the pages design's W2 (its "How
    we'll know it works", "Web sign-in") expects, byte for byte, with no
    session cookie and no session query;
  - with the fake answering a `user.id` of 256 bytes and an email,
    `SignedIn` gets the 256-byte subject, as the pages design gives it,
    and nothing reads the email;
  - a version-2 cookie ends as `expired`, as the pages design's W4 expects.
- **S8.** With `app.WebApp`: a version-1 cookie sealed before the deploy
  runs as a page flow (S6's steps), so adding the web app ends no page
  sign-in in flight; a version-3 cookie ends as `expired`. So does a
  genuine N1 app `state` sent as the `__Host-signin` cookie, with 0 fake
  calls: its key and associated data differ (**App sign-in state**).
- **S9.** `GET /v1/orders` with the S4 cookie and `same-origin` answers
  `200`. The controller sees `Subject` `user_01TEST`.
- **S10.** The S4 cookie with `Sec-Fetch-Site` `same-site`, `cross-site`,
  `none` and missing, on `GET` and `POST`: each answers `403`
  `cross-site request refused`. The handler does not run and the cookie
  is kept.
- **S11.** Expiry, with these edges, the expiries named as in
  **Lifetimes**:

  | Case | Clock | Answer |
  |---|---|---|
  | web absolute | `expires_at` − 1 s | `200` |
  | web absolute | `expires_at` | `401`; cookie cleared; row deleted |
  | web idle | `last_seen_at` + web idle expiry − 1 s | `200` |
  | web idle | `last_seen_at` + web idle expiry | `401` |
  | app idle | `last_seen_at` + app idle expiry − 1 s | `200` |
  | app idle | `last_seen_at` + app idle expiry | `401` |
  | app absolute | a session started the app absolute expiry ago, touched within the idle expiry | `401` |

  Each `401` is the problem `unauthorized` with detail `sign-in required`
  and the connector design's `WWW-Authenticate` header.

- **S12.** Touch, at the **Lifetimes** touch interval:
  - at `last_seen_at` + the interval − 1 min, the fake DB records 0
    `Update` calls;
  - at + the interval, it records 1, setting `last_seen_at` = now, with
    the condition `last_seen_at <= now − interval`;
  - with `Update` returning 0 rows, the answer is `200`;
  - against Postgres, two requests of one session at + the interval, run
    together: both answer `200`, one `Update` returns 1 and the other 0.
- **S13.** Cookie values one char shorter and one longer than **The
  session cookie**'s length, a value with a `+` char, and two
  `__Host-session` cookies: each answers `401`, with 0 queries.
- **S14.**
  - The S4 cookie value sent as `Bearer sgs1_<value>` answers `401` (kind
    `web` on the app path).
  - An **App session token** without its `sgs1_` prefix, sent as the
    cookie, answers `401`.
- **S15.** An `authtest` JWT for `user_A`, with the cookie of `user_B`:
  `Subject` is `user_A`, with 0 session queries.
- **S16.** The fake DB fails `First`:
  - the answer is `503` `sign-in check unavailable`;
  - the log holds `auth: session lookup failed` and no error text;
  - there is no `Set-Cookie`.
- **S17.** `GET /auth/session`:
  - with the cookie: `200` with
    `{"subject":"user_01TEST","email":"user_01TEST@example.test"}` and
    `Cache-Control: no-store`;
  - with an `authtest` JWT: `200` with its `sub` and an empty `email`;
  - with none: `401`.
- **S18.** `POST /auth/signout`:
  - with the cookie: `204`, the row gone, and the cookie cleared; the same
    cookie again gets `401`;
  - with an app bearer: `204`, the row gone;
  - with a JWT: `403` `sign-out needs a session`;
  - with the fake DB failing `Delete`: `503` `sign-out unavailable`, the
    row kept, and no `Set-Cookie`.
- **S19.** `POST /auth/signout-all` by `user_01TEST`, who has 2 web
  sessions, 1 app session and 1 handoff, while `user_02` has 1 session:
  - answers `204`;
  - `user_01TEST`'s four rows are gone and `user_02`'s row remains;
  - with an `authtest` JWT: `403` `sign-out needs a session`;
  - with the fake DB failing the handoff `Delete`: `503`
    `sign-out unavailable`, and a retry with the fake fixed answers `204`.
- **S20.** Sign-ins against the session cap (**Lifetimes**), each
  subject's rows a mix of `web` and `app`:
  - at the cap: afterwards as many rows as the cap, and the oldest
    `last_seen_at` gone, whatever its kind;
  - at the cap plus one, as a race leaves it: afterwards as many rows as
    the cap, and the two oldest gone;
  - one below the cap: nothing deleted, and afterwards as many rows as the
    cap.
- **S21.** One sweep over these rows leaves exactly the valid ones:
  - one session past `expires_at`;
  - a web session idle exactly the web idle expiry, and an app session
    idle exactly the app idle expiry (**Lifetimes**);
  - a web and an app session each idle one hour less than its idle expiry;
  - an expired handoff and a live one.

  A second sweep straight after deletes nothing and logs nothing. A sweep
  whose first `Delete` errors logs `auth: sweep failed`, and the next run
  deletes the rows.
- **S22.** A callback request carrying `__Host-session=<attacker value>`
  sets a cookie with a different value, and no row has
  sha256(attacker value).
- **S23.** Each **Registration mistakes** line panics with its message.
  With `app.WebApp` and web sign-in on, a missing `app.WebSignIn` entry
  does not panic.
- **S24.** `app.Page("/signin", …)` and `app.Page("/auth/x", …)` with
  `app.WebApp` panic.
- **S25.** With the S4 cookie and the N6 app token, and the fake WorkOS
  stopped: `GET /v1/orders` answers `200` on each path, and the fake
  records 0 calls.
- **S26.** **The lookup limit**, with the fake DB's `First` held open:
  - 32 cookie requests hold every slot; the 33rd answers `503`
    `sign-in check busy`, with 0 queries, and its cookie is kept;
  - releasing one lets the next request through;
  - with `DeleteReturning` held instead, the 33rd `POST /auth/app/token`
    answers the same `503`, and its code is not deleted.
- **S27.** **Shared sign-in**: `BeginWebSignIn` from a page's `GET`, with
  `Sec-Fetch-Site: same-origin` and `app.WebApp`:
  - with the S4 cookie: `SignedIn` is called once, with `user_01TEST` and
    the page's `data`; the answer is `303` to its path, with
    `Referrer-Policy: no-referrer`; no `__Host-signin` is set; the fake
    records 0 calls; and the row's `last_seen_at` is touched as **Caller
    resolution** step 4 says;
  - with `SignedIn` returning an error, and with it panicking: `303` to
    `Failed(unavailable)`'s path;
  - with no cookie, an unknown value, an expired session, an `app`
    session's value, and **The lookup limit** full: each answers the pages
    design's `302` to the authorize URL, with a version-1 `__Host-signin`;
  - with `Sec-Fetch-Site: cross-site` and the S4 cookie: `ErrCrossSite`,
    and `SignedIn` is not called;
  - after `POST /auth/signout` with that cookie, the same click answers the
    `302` to the authorize URL.

**App sign-in**

- **N1.** `GET /auth/app/start?challenge=<43 valid chars>`, with
  `Sec-Fetch-Site: none`:
  - answers `302` to the authorize URL with
    `redirect_uri=http://localhost:8080/auth/app/callback` and
    `provider=GoogleOAuth`;
  - its `code_challenge` is not the app's;
  - its `state` is the **App sign-in state**'s encoded length;
  - it carries `Referrer-Policy: no-referrer` and no `Set-Cookie`.
- **N2.** With `Sec-Fetch-Site: none`, a missing `challenge`, two values,
  42 chars, 44 chars, or a `+`: each answers `303` to
  `simplegoapp://auth?error=invalid_request`.
- **N3.** The callback with the fake's code and N1's state:
  - the fake receives `code_verifier` = the server's verifier and a
    `client_secret`;
  - the answer is `303` to `simplegoapp://auth?code=<43 chars>`, with
    `Cache-Control: no-store` and `Referrer-Policy: no-referrer`;
  - one handoff row holds `user_01TEST`, `user_01TEST@example.test`, the
    app's challenge and
    now + the handoff lifetime (**Lifetimes**);
  - replaying the same callback URL answers `?error=expired` (the fake
    answers `400` for the used code) and adds no second handoff row.
- **N4.** `state` missing, given twice, of 513 bytes, with one byte
  flipped, sealed under another secret, of version 2, or with the clock at
  + the app state lifetime (**Lifetimes**): each answers `?error=expired`,
  with 0 fake calls, `Cache-Control: no-store` and
  `Referrer-Policy: no-referrer`. With the clock at the lifetime − 1 s,
  the state opens. A genuine S1 `__Host-signin` value sent as `state` also
  answers `?error=expired`, with 0 fake calls.
- **N5.** Each of these gives the reason shown:

  | Case | Reason |
  |---|---|
  | `error=access_denied` | `denied` |
  | `code` missing | `expired` |
  | `code` of 513 bytes | `expired` |
  | the limiter full | `unavailable`, with 0 fake calls |
  | the fake answers `400` | `expired` |
  | the fake answers `500`, times out, sends 64 KiB + 1, sends non-JSON, or has no `user.id` | `unavailable` |
  | `user.id` of 256 bytes | `unavailable` |
  | `user.id` of 255 bytes, and of 1 byte | none: a handoff for that subject |
  | an email of 321 bytes, or none | none: a handoff with an empty email, and the log `auth: sign-in answer has no usable email` |
  | the handoff insert fails | `unavailable` |

- **N6.** `POST /auth/app/token` with N3's code and the app's verifier:
  - answers `200` with `token` of the **App session token**'s form
    (`^sgs1_[A-Za-z0-9_-]{43}$`), `subject` `user_01TEST`, `email`
    `user_01TEST@example.test`, and
    `expiresAt` = now + the app absolute expiry (**Lifetimes**) in
    RFC 3339 UTC;
  - stores one `app` row;
  - leaves 0 handoff rows.
- **N7.** The same code again answers `400` `code is invalid or used`.
- **N8.** A wrong verifier answers `400`. Then the right verifier also
  answers `400`: the code is gone.
- **N9.** At the handoff lifetime (**Lifetimes**) − 1 s the code redeems
  (`200`); at the lifetime it is refused (`400`).
- **N10.** The body checks:

  | Body | Answer |
  |---|---|
  | 1,025 bytes | `413` |
  | `text/plain` | `415` |
  | `application/json; charset=utf-8` | accepted |
  | `{` | `400` `malformed body` |
  | an extra field | `400` |
  | `code` of 42 chars | `400` |
  | `verifier` of 42 or 129 chars, or containing `+` | `400` |
  | `verifier` of 43 and of 128 chars | accepted when correct |

- **N11.** Two redemptions of one code in parallel, under `-race` against
  Postgres: exactly one gets `200`.
- **N12.**
  - `GET /v1/orders` with `Bearer <N6 token>` answers `200` as
    `user_01TEST`.
  - `Bearer sgs1_` plus 42 chars answers `401` with 0 queries.
  - `Authorization: Basic x` answers `401`, with 0 queries, even with a
    valid session cookie.
  - Two `Authorization` headers, each `Bearer <N6 token>`: `401`, 0
    queries.
  - `bearer <N6 token>`, the scheme in lower case: `200`.
  - `Authorization: Bearer ` with no value, and an empty `Authorization`
    header sent with a valid session cookie: each `401`, with 0 queries.
- **N13.** N6's `subject` equals `FromContext`'s `Subject` on an `app.Spec`
  route called with an `authtest` JWT whose `sub` is `user_01TEST`.
- **N14.** Each of these `auth_app_redirect_uri` values panics, naming the
  key; `simplegoapp://auth` is accepted:
  - `https://x/`, `http://x`, `javascript:x`, `data:x`, `file:///x`;
  - `a://b?x=1`, `a://b#f`;
  - 201 bytes;
  - `A://b`.
- **N15.** A state sealed before `auth_web_secret` changed answers
  `?error=expired`.
- **N16.** `POST /auth/app/token` with the fake DB failing
  `DeleteReturning`: `503` `sign-in unavailable`, with no session row.
- **N17.** `GET /auth/app/start` with a valid `challenge` and
  `Sec-Fetch-Site` `same-origin`, `same-site`, `cross-site` or missing:
  each answers `303` to `simplegoapp://auth?error=restart`, with nothing
  sealed and 0 fake calls.

**Web app serving** (`app/`, with an `fstest.MapFS` export)

- **V1.** `GET /`:
  - answers `200` with `index.html`'s bytes;
  - `Content-Type` is `text/html; charset=utf-8`;
  - the CSP is exact, holding the fixture's two inline-script hashes;
  - `Cache-Control: no-cache`, `X-Content-Type-Options: nosniff` and
    `Referrer-Policy: no-referrer`.
- **V2.**
  - `GET /orders/ord_1` answers `index.html`.
  - `GET /_expo/static/js/web/entry-abc123.js` answers the file with
    `Cache-Control: public, max-age=31536000, immutable`.
  - `GET /favicon.ico` answers with `max-age=3600`.
- **V3.** `GET /_expo/static/js/web/old.js` with no such file answers
  `404` problem.
- **V4.**
  - `GET` `/v1/nope`, `/v2`, `/v12/x`, `/auth/nope`, `/.well-known/nope`
    and `/health/x` each answer `404` problem.
  - `GET /v1/orders` without credentials answers `401`.
  - `/vx` (not reserved) answers `index.html`.
  - With `app.MCP` at `/mcp` as well: `GET /mcp` without credentials
    answers `401`, and `GET /mcp/x` answers a problem
    (`application/problem+json`), never `index.html`. Without `app.MCP`,
    `GET /mcp/x` answers `index.html`.
- **V5.**
  - `POST /orders/ord_1` answers `405` problem.
  - `HEAD /` answers `200` with the headers and no body.
- **V6.** `GET /` and `GET /orders/ord_1` without credentials answer
  `200`: the auth slot is skipped.
- **V7.**
  - With `ENV=PRODUCTION` and no `index.html`: panics with its message.
  - Outside production: one warning line, then `GET /` answers `503`
    `web app not built`.
- **V8.** A 64 MiB + 1 export and a 10,001-file export each panic.
- **V9.** A fixture with two inline scripts, one external one, and one
  external one with a body: the CSP lists exactly the two inline hashes.
- **V10.** `GET /assets/`, a directory, answers `index.html`.
- **V11.** On `os.DirFS` over a temp directory holding the export, with a
  file `secret.txt` beside that directory, through `Handler()`:

  | Probe | Answer |
  |---|---|
  | `GET /..%2fsecret.txt`, `GET /%2e%2e/secret.txt` | `301` to `/secret.txt` |
  | `GET /secret.txt` | `404` problem |
  | `GET /a/../index.html` | `301` to `/index.html` |
  | `GET /..%5csecret.txt`, `GET /index.html%00.js` | `404` problem |

  No answer body holds `secret.txt`'s bytes. The `301`s are the router's
  path cleaning: gorilla/mux v1.8.1 (go.mod:12) redirects to the cleaned
  path (its mux.go:176-192, read 2026-12-03), and app/router.go:86 builds
  the router with `mux.NewRouter()`, which keeps cleaning on.
- **V12.** Through `Handler()`, with a 4 MiB file in the export:
  - serving it allocates under 1 MiB per request (`testing.Benchmark`'s
    `AllocedBytesPerOp`), so no request copies the file;
  - with `app`'s `TimeoutMW` duration set to 100 ms in the test (the pages
    design makes it an unexported duration in `app`, its "Fit",
    `Handler()` row), a client that pauses 200 ms mid-body still receives
    the whole file with `200`;
  - a `/v1/` request still goes through `TimeoutMW`: a handler that blocks
    past the duration gets its timeout problem.
- **V13.** With `app.WebApp` and `app.AppSignIn` both on, every route in
  the **Routes** table but the web app's answers the router's `405`
  problem for each of `GET`, `HEAD`, `POST`, `PUT` and `DELETE` that it
  does not list; none answers `index.html`.

**Postgres** (self-skip without Postgres)

- **Q1.** `Update` returns 1 for a present row and 0 for a deleted one. With
  no condition it returns the error, with no statement run (statement
  counter).
- **Q2.** `DeleteReturning` fills the slice with the deleted rows and returns
  2 for two matches. With no condition it returns the error.
- **Q3.** A Go benchmark of **Caller resolution**'s lookup against
  Postgres, with 200,000 session rows (the "Scaling" worst case). Its
  result is recorded in §1's PR to confirm or replace the "Scaling"
  estimate of about 1 ms. It is evidence, not a gate, run by hand with
  `-bench`.
- **Q4.** AutoMigrate of `&auth.Session{}` and `&auth.Handoff{}` on an empty
  database, read back from `information_schema.columns` and `pg_indexes`:
  - each table's columns, types, nullability and primary key match "Data
    model and migrations";
  - the indexes besides the primary keys are exactly
    `auth_sessions_subject_seen (subject, last_seen_at)`,
    `auth_sessions_kind_seen (kind, last_seen_at)`,
    `idx_auth_sessions_expires_at (expires_at)` and
    `idx_auth_handoffs_expires_at (expires_at)`.

**Orders** (`app/controller/orders`, with a fake domain)

- **O1.** `POST /v1/orders` with a signed-in caller:
  - a SKU of 1 character, of 64 characters, and of 64 two-byte characters
    (128 bytes): `201`;
  - a SKU empty, and of 65 characters: `400`
    `sku must be 1 to 64 characters`, and the domain is not called;
  - a quantity of 1 and of 999: `201`; of 0 and of 1000: `400`
    `quantity must be 1 to 999`;
  - a `Content-Length` of 1,025: `413`, and the domain is not called; a
    valid body padded with spaces to exactly 1,024 bytes: `201`;
  - a body over 1 KiB sent without a `Content-Length`: `400`
    `malformed request body`, and the domain is not called;
  - `make check-api` passes with the regenerated `api/v1/gen.go` and
    schema (B1).

**Main and test tools** (`go test ./...` in `verify`)

- **M1.** `main_test.go`'s `taggedEnv` gains `AUTH_API_KEY`,
  `AUTH_WEB_SECRET` and `WEB_DIR`. `TestConfigEnvTags` and
  `TestCIConfigTracksConfigYML` (main_test.go:123, :111) pass with the
  new `auth` and `web` keys in `config.yml` and `.basetobase/ci/local.yml`.
  `TestConfigYMLHasNoSecrets` (main_test.go:61-72) gains `auth_api_key`
  and `auth_web_secret`, and a case that requires
  `.basetobase/ci/local.yml`'s `auth.web_secret` to be empty.
  `taggedEnv` also gains `AUTH_ISSUER`, `AUTH_RESOURCE`, `AUTH_JWKS_URL`
  and `AUTH_CLIENT_ID`. A new case requires `config.yml`'s `auth.issuer`,
  `auth.resource` and `auth.client_id` to be the placeholders (**Config
  keys**), so no real WorkOS value is committed; clones inherit it and set
  their real values in the host.
- **M2.** `webDir(config{})` returns `client/dist`; a config with
  `Web.Dir` set to `x` returns `x`.
- **M3.** `NewApp` built as `main` builds it, from `routes(&config)`, with
  `WEB_DIR` set to a temp export whose `index.html` holds a marker and
  Postgres from the helper: `GET /` through `Handler()` answers the
  marker. The `dist` function reads the config after it is loaded.
- **F1.** `authtest.NewWorkOS`, through `httptest`:
  - an authorize then an authenticate with the right verifier answers
    `{"user":{"id":"user_01TEST","email":"user_01TEST@example.test"}}`;
  - each of the four checks broken alone (wrong `client_id`, empty
    `client_secret`, unknown or used code, wrong verifier) answers `400`;
  - after `POST /_fake/user` `{"id":"user_02"}`, the next authenticate
    answers `user_02`;
  - malformed JSON, a 64 KiB + 1 body, and an unknown path each answer a
    `4xx`, never a `5xx`.

**Kit** (jest-expo `ios` and `web` presets)

- **T1.**
  - Web `createApi`: `GET /v1/orders` is sent with
    `credentials: 'same-origin'` and no `Authorization`.
  - Web `refresh`: `200` gives `signedIn` with the answer's `subject` and
    `email`; `401` gives `signedOut`.
  - A `404` problem body comes back as `error` typed as `Problem`, with
    `response.status` 404 and code `not_found`, and nothing is thrown.
- **T2.** Native `createApi` sends `Authorization: Bearer <App session
  token>` from SecureStore. Across two requests, `getItemAsync` is called
  once. With no token, no header is sent.
- **T3.** A `401` on an API call:
  - gives `signedOut`;
  - deletes the native token, in SecureStore and in memory: the next
    request carries no `Authorization`;
  - keeps `sga.user` and runs no `onClear` listener: a saved query still
    renders (owner);
  - a `401` answering a token sent before a new sign-in leaves the new
    `signedIn` state and token as they are.
- **T4.** Native `signIn`:
  - `openAuthSessionAsync` gets
    `http://localhost:8081/auth/app/start?challenge=<S256(verifier)>` and
    `simplegoapp://auth`;
  - with `success` `simplegoapp://auth?code=X`, it posts
    `{"code":"X","verifier":<43 chars>}`;
  - SecureStore `setItemAsync` stores `sga.session`, the token, and
    `sga.user`, `{subject, email}` as JSON, each with
    `{keychainAccessible: WHEN_UNLOCKED_THIS_DEVICE_ONLY}`;
  - the state is `signedIn`.
- **T5.** Native failures give these states:

  | Case | State |
  |---|---|
  | `cancel` | `cancelled` |
  | `dismiss` | `cancelled` |
  | `?error=denied` | `denied` |
  | `?error=weird` | `unavailable` |
  | token `400` | `expired` |
  | token network error | `unavailable` |
  | token `503` | `unavailable` |

- **T6.** Web `signIn()` on `/orders/ord_1` assigns
  `/auth/web/start?return=%2Forders%2Ford_1`.
- **T7.** Web `refresh` on `/signin?error=denied` gives `signedOut` with
  `denied`. `?error=evil` gives no reason.
- **T8.** `signOut`:
  - `204`, and `401`: the `onClear` listeners run once, so
    `queryClient.clear` and, on iOS, `removeClient` are each called once;
    the native token and `sga.user` are deleted; the state is `signedOut`;
  - native with no token, after a `401`: no request is sent, and the same
    clean-up runs;
  - `503`, and a network error: each throws `SignOutFailed`, with the
    state, the token and the saved data unchanged.
- **T9.** `signOutEverywhere` posts to `/auth/signout-all`, with T8's
  outcomes.
- **T10.**
  - Under the `ios` preset: a snapshot saved with buster `user_A:1`,
    restored with `sga.user` holding `user_B`, restores no queries; with
    `user_A`, it restores them; with no `sga.user`, it restores nothing
    and calls `removeClient()` once.
  - `maxAge` is the app absolute expiry (**Lifetimes**) under the `ios`
    preset.
  - Under both presets, the query client's `gcTime` is `Infinity`, and its
    `staleTime` is **`createCache`**'s.
- **T11.** With **`createCache`**'s bound:
  - a snapshot exactly at the bound is written whole;
  - one character over, it is written without its oldest query (by
    `dataUpdatedAt`), and `console.warn` names 1 dropped;
  - when dropping the oldest is not enough, the next oldest goes too, and
    the warning names 2;
  - no written snapshot is over the bound.
- **T12.** The native persister calls AsyncStorage
  `setItem('sga.cache', …)`, and two cache changes within one
  `throttleTime` (**`createCache`**) give one write. Under the `web`
  preset `createCache` makes no persister: after a query loads,
  `indexedDB.open`, `localStorage.setItem` and `sessionStorage.setItem`
  are never called.
- **T13.** A mocked `expo-network` event `{isConnected:false}` makes
  `onlineManager.isOnline()` false, and `useConnection().online` false.
  `useConnection().savedAt` is `null` while no query holds data, then
  equals the newest query's `dataUpdatedAt`, under both presets.
- **T14.** Every pair in **Contrast pairs** is recomputed from `tokens` and
  meets its floor, in light and dark. Changing `muted` to `#8A939E` fails
  the test.
- **T15.** `ConfirmDialog`:
  - opens with focus on "Cancel";
  - Escape and "Cancel" close it without calling `onConfirm`;
  - "Sign out everywhere" calls `onConfirm` once.
- **T16.** `AppProviders` and `useAuth`:
  - with a saved cache, a query's fetch function is not called until the
    restore ends;
  - `auth.refresh` is called once on mount;
  - a component using `useAuth()` re-renders when the state changes;
  - `useAuth()` outside `AppProviders` throws `useAuth must be used inside
    AppProviders`;
  - a restore that throws calls `removeClient()` once and logs
    `console.warn`, and the app renders.
- **T17.** `useTokens()` returns `tokens.dark` for `'dark'`, and
  `tokens.light` for `'light'` and `null`; it re-renders when the mocked
  scheme changes.
- **T18.** Components, each against **Component states**:
  - `Screen` sets the web title to `<title> — <app name>`;
  - `Heading` has `tabIndex=-1` on the web and holds focus after a
    navigation;
  - `Text` renders each variant's size and weight from `tokens`;
  - a disabled `Button` is not focusable, never calls `onPress` when
    pressed, and shows its `disabledReason`; a busy one shows `busyLabel`;
    its `accessibilityLabel` is its label;
  - `LinkButton` renders an `<a>` with its `href` on the web;
  - `TextField` with `error` shows `Error: <error>` and sets
    `aria-invalid`;
  - `Banner`'s text starts with its word, and it has `role="status"`;
  - `Stack` and `Row` put each spacing-scale gap between their children,
    and `Row` wraps at 320 px.
- **T19.** A persister whose storage `set` throws: `console.warn` is
  logged once per failed write, and a query still fetches and renders.
- **T20.** `refresh`:
  - web, from `loading`: a network error, a `503`, and no answer within
    10 s each give `unreachable`; from `signedIn` and from `signedOut`,
    each keeps the last state;
  - native with no stored token: `signedOut`, with no request sent;
  - native with a token and `sga.user` holding `user_A`: a network error,
    a `503`, and no answer within 10 s each give `signedIn` as `user_A`,
    with its email;
  - a `200` from `loading` gives `signedIn`, on both.
- **T21.** Native sign-in, with saved data for `user_A` and `sga.user`
  holding `user_A`:
  - as `user_B`: the `onClear` listeners run before the state becomes
    `signedIn`; a screen rendered right after shows none of `user_A`'s
    queries; `sga.user` holds `user_B`;
  - as `user_A` again: no listener runs, and the saved queries stay.

**Starter screens** (React Native Testing Library, with a fake API)

- **U1.** Orders list:
  - **loading:** "Loading orders…";
  - **empty:** "No orders yet.", with "New order" on the web only;
  - **error:** "Couldn't load orders."; "Try again" refetches once;
  - **data:** rows; "Load more" requests `cursor=<next_cursor>`;
  - **offline with saved data:** the banner text with the time;
  - **server failing with saved data:** the saved rows stay under
    "Couldn't refresh. Showing orders saved at <time>."; "Try again"
    refetches once;
  - **end:** with `next_cursor` empty, "Load more" is not shown.
- **U2.** Detail:
  - "Loading order…" while it loads;
  - `404` shows "Order not found." and "Back to orders";
  - a `500` shows "Couldn't load this order." with "Try again"; with a
    saved copy, it shows the copy under "Couldn't refresh. Showing the
    order saved at <time>.";
  - offline, a detail saved earlier renders from the saved copy under the
    offline banner, and one never saved shows "This order isn't saved for
    offline." with "Back to orders".
- **U3.** New order (web):
  - an empty SKU, a 65-char SKU, quantity 0 and 1000 each show their exact
    message;
  - submitting disables the button with "Creating…";
  - a `201` navigates to `/orders/<id>`;
  - a `400` shows "Couldn't create the order. Try again.";
  - Enter in the SKU field and in the quantity field each submits;
  - "Cancel" goes back to the list.
- **U4.** iOS `orders/new` renders "Creating orders is on the web." with
  "Back".
- **U5.** Account:
  - signed in as `user_01TEST@example.test`, it shows "Signed in as
    user_01TEST@example.test"; with an empty email, "Signed in.";
  - on the web, "Sign out" calls `signOut`;
  - on iOS, "Sign out" opens "Sign out?" with "Your saved orders will be
    removed from this phone."; "Cancel" calls nothing, and "Sign out"
    calls `signOut`;
  - "Sign out everywhere" opens the dialog, and confirming calls
    `signOutEverywhere`;
  - a `SignOutFailed` shows "Couldn't sign out. Try again.";
  - on iOS, signed out with saved data: "Signed out."; "Sign out" opens
    the dialog, and confirming calls `signOut`, which sends no request;
    "Sign out everywhere" is disabled with "Sign in to sign out
    everywhere.".
- **U6.** Sign in shows the exact line for each reason in **States**.
- **U7.** The guard:
  - `loading`: every route shows "Checking sign-in…";
  - web: `/orders/ord_1` signed out redirects to
    `/signin?return=%2Forders%2Ford_1`; `unreachable` shows "Couldn't
    reach the server.", and "Try again" calls `refresh` once;
  - iOS with saved data after a `401`: the list shows under "Signed out.
    Sign in to refresh." with "Sign in"; offline as well, "Sign in" is
    disabled with "Signing in needs a connection.";
  - iOS signed out with no saved data: `SignInScreen`;
  - iOS, "Sign in" from the banner on `/orders/ord_1`: once signed in, the
    detail shows, not `/`.
- **U8.** New order offline: `Banner` "Offline. Creating needs a
  connection.", and "Create order" disabled with that reason beside it.
- **U9.** Account: offline, both buttons are disabled under `Banner`
  "Offline. Signing out needs a connection."; while a sign-out runs, its
  button shows "Signing out…" and is disabled.
- **U10.** Sign in:
  - on iOS, "Signing in…" and disabled while `openAuthSessionAsync` is
    pending, enabled again when it returns;
  - on the web, "Signing in…" after the click, enabled again on a
    `pageshow` event with `persisted` true;
  - the header shows the app name, and no "Orders" or "Account".

**Build checks**

- **B1.** `make check-api` fails when `client/src/api/schema.d.ts` differs
  from `openapi-typescript`'s output, and passes when it matches.
- **B2.**
  - `client/src/web/marker.ts` exports `WEB_ONLY_MARKER_7f3a`, imported by
    `orders/new.web.tsx`.
  - After `expo export`, the web bundle contains the string and no file
    of the iOS export does.
- **B3.** A fixture `src/app/bad.tsx` importing `src/web/marker` fails
  `eslint`.
- **B4.** In CI:
  1. Copy `client/` to a temp directory.
  2. Set the kit dependency to
     `github:aghchan/simplegoapp#<ref>&path:/kit`, once for each ref that
     **CI**'s "Triggers and tags" names: the PR head's SHA; from §4 on,
     also the newest existing tag that holds `kit/`; on a tag push, that
     tag.
  3. Run `pnpm install`, `tsc --noEmit`, and
     `expo export --platform web` and `--platform ios`.

  Each step succeeds.
- **B5.** A test lists `client/src/app/` routes and fails on any whose path
  starts with a **Reserved paths** prefix. A fixture `src/app/v2/x.tsx`
  fails it.
- **B6.** After `expo export --platform web`, every file under
  `dist/_expo/static/` has a hex hash of 8 or more chars in its name.
  Otherwise the test fails, and the `immutable` rule must change.
- **B7.** A `main_test.go` golden test. With `-update`, it writes
  `client/reserved-paths.json` as a JSON array of
  `app.ReservedPaths(routes(&config{}))`; `make api` runs it that way.
  Without `-update`, it fails when the file differs, so a pattern added in
  Go without `make api`, or a hand edit of the file, fails it.
- **B8.** After `expo export --platform web`, the export totals at most
  16 MiB and its largest file at most 4 MiB. The check prints the total,
  the largest file, the file count and `index.html`'s size.
- **B9.** A `main_test.go` test, which clones inherit with the Go app:
  - in a clone, whose `client/package.json` names the kit as
    `github:aghchan/simplegoapp#vX.Y.Z&path:/kit`: `vX.Y.Z` must equal
    `go.mod`'s `github.com/aghchan/simplegoapp` version, and no `kit/`
    directory and no other `package.json` named `@simplegoapp/kit` may
    exist outside `node_modules`;
  - in this repo, where the kit is `workspace:*`, it checks only that
    `kit/package.json` names `@simplegoapp/kit`.

  Fixtures in a temp directory: equal versions pass; `v0.9.0` in `go.mod`
  against `v0.8.0` in `package.json` fails; a copied `kit/` fails; a
  `client/package.json` with no kit dependency fails.

**Web end to end** (Playwright, version in **TypeScript libraries**,
Chromium, against `app.WebApp` + Postgres + fakeworkos)

- **E1.** Visit `/` signed out:
  - it lands on `/signin?return=%2F`, whose one button is "Continue with
    Google";
  - clicking "Continue with Google" leads to the fake, which returns to
    `/`;
  - "No orders yet." shows.
- **E2.**
  - "New order" with SKU `A-1` and quantity 2: the detail shows `A-1` and
    `2`.
  - After "Create order", focus is on the new detail's heading.
  - A reload stays signed in.
- **E3.** A second browser context, with the fake switched to `user_02`,
  opens the E2 order's URL and sees "Order not found.".
- **E4.** "Sign out" lands on `/signin`. The browser's back shows the
  sign-in screen again; the API answers `401`.
- **E5.** Context A's "Sign out everywhere" → confirm. Context B, same
  user, gets the sign-in screen on its next action.
- **E6.** Across E1-E5:
  - 0 `securitypolicyviolation` events;
  - 0 console errors;
  - `document.cookie` never contains `__Host-session`.
- **E7.** Keyboard only:
  - the first Tab on `/signin` reaches "Continue with Google", and Enter
    starts sign-in;
  - on `/account`, the Tab order is "Orders", "Account", "Sign out",
    "Sign out everywhere";
  - the dialog traps Tab, closes on Escape, and returns focus;
  - Enter in the new-order form's SKU field submits it;
  - the focus ring is visible in a screenshot.
- **E8.** At 320 × 640, on every screen:
  - `document.documentElement.scrollWidth` ≤ 320;
  - every button and link box is at least 44 × 44.
- **E9.** After the list loads, `context.setOffline(true)` and "Try again":
  the saved list shows with the offline banner.
- **E10.** Screenshots of every screen in light and dark, at 320 px and
  1280 px, uploaded as the job's artifact.
- **E11.** Through **Development, one origin**: Metro on `:8081` with the
  proxy, and the server with `auth.resource`'s origin
  `http://localhost:8081`:
  - sign in through fakeworkos and see "No orders yet.", which needs
    `Cookie`, `Sec-Fetch-Site` and `Set-Cookie` all forwarded;
  - for each pattern in `client/reserved-paths.json`, a sample path
    through `:8081` answers Go's `404` problem, not `index.html`;
  - with Go stopped, the proxy answers `502` and the list shows
    "Couldn't load orders.".

**iOS** (the `ios` job)

- **I1.** `expo prebuild --platform ios --clean` and the `xcodebuild`
  Release build for the simulator succeed.
- **I2.** The Maestro flow:
  1. A Node script seeds one order for `user_01TEST` through the app
     sign-in routes and `POST /v1/orders`.
  2. Launch the app → "Continue with Google" → tap "Continue" on iOS's
     prompt if shown → the list shows the seeded SKU.
  3. Open the detail, then go back.
  4. Stop the server; stop and relaunch the app. The list shows the SKU
     under "Couldn't refresh." (the network is up and the server is not),
     and the detail opens from the saved copy.
- **I3.** `openLink: simplegoapp:///orders/new` shows "Creating orders is on
  the web.".

**The UI standard** (kit jest, the `client` and `kit` jobs' lint,
`main_test.go`)

- **UI1.** A kit test reads `kit/UI_STANDARD.md`'s token tables (colour,
  light and dark; type; spacing; radius; elevation; focus) and finds each
  equal to `tokens`, value for value, with no row missing on either side.
  A fixture standard with `primary`'s light value changed fails it, and so
  does a fixture `tokens` holding a colour the standard lacks.
- **UI2.** ESLint with `uiRules`, over fixtures under `client/src/`: a
  `style` prop, a `contentContainerStyle` prop, `StyleSheet.create`, `View`
  imported from `react-native`, the string `'#1D5BC9'`, and the template
  string `` `rgb(0, 0, 0)` `` each fail. A screen built from `Screen`,
  `Stack`, `Row`, `Heading`, `Text`, `Button` and a `FlatList` with no
  style passes. The `client` and `kit` jobs lint the starter and the kit's
  screens with it, and pass.
- **UI3.** A kit test reads the standard's component inventory and states
  table. The inventory names exactly the components and screens that
  `kit/src/index.ts` exports, and each interactive one (`Button`,
  `LinkButton`, `TextField`, `ListRow`, `ConfirmDialog`) has a states row.
  A fixture export with no inventory row fails it.
- **UI4.** A `main_test.go` test, which clones inherit:
  `client/eslint.config.js` imports `uiRules` from
  `@simplegoapp/kit/eslint` and spreads it. A fixture config without it
  fails.

**The standard**

- **R1.** `go test ./plugins/...`:
  - `corduroy.md`, `kt-22.md` and `summit-six.md` each have a
    `## TypeScript` heading;
  - `bluebird.md` has a `## UI standard` heading, and the block names
    `kit/UI_STANDARD.md`;
  - every lens keeps its head lines and stays within `maxLensLines`
    (plugins/standard/standard_test.go:24).
- **R2.**
  - `plugin.json` `version` is `0.2.0`;
  - `claude plugin validate --strict` passes on the marketplace and the
    plugin (the `plugin` job).

**Shared**

- **C1.**
  - This repo's existing Go tests pass unchanged except `domain/orders`'
    and the orders controller's, which gain the owner argument.
  - recruiter builds and its suite passes against the PR head, through a
    local `go.work` (`go work init . ../simplegoapp`, recruiter
    CLAUDE.md:33-34), recorded in the PR. After the tag, recruiter's bump
    commit repeats it (recruiter CLAUDE.md:29).
- **G1.** A capturing logger and a response recorder run every S and N
  case. No generated session token, handoff code, verifier, WorkOS code,
  sealed state or email appears in a log line. None appears in a response other
  than its own carrier: the cookie, the redirect or the token body.

**Evidence a reviewer sees.**
- The CI jobs' output, with B8's sizes printed.
- E10's screenshots as an artifact.
- The `ios` job's Maestro recording.
- §1's PR records Q3's benchmark.
- §4's PR records each CI job's measured minutes and the checks under
  "Delivery".

## Approaches

Each element lists what was considered, its strongest pros and cons, and
why the pick won.

**1. Keeping a browser signed in**

| Option | Pros | Cons |
|---|---|---|
| **Server sessions behind a first-party cookie (picked)** | No token in script. Revocable, so sign-out everywhere works. Builds on the pages design's server-side exchange. No custom domain. | A Postgres read per request. |
| authkit-js `devMode` | Official SDK, little server code. | It keeps the refresh token in localStorage, where any script on the page can read it. WorkOS documents it for deployments without a custom domain, and it is named dev mode (research §1). |
| AuthKit with a custom authentication domain | An `httpOnly` refresh cookie run by WorkOS. | $99 a month, which the owner does not want. |
| Browser PKCE with a bearer token (pages design's rejected option) | One token shape. | SPA tokens have no `aud`, so `pkg/auth` would check `client_id` against a second issuer and key set (research §2). The token still lives in script. |

**2. Signing the iOS app in**

| Option | Pros | Cons |
|---|---|---|
| **Through the server, ending in a PKCE-bound handoff (picked)** | One exchange, one key holder, one session table, one revocation path. No refresh flow on the device. | The server must be reachable to sign in. That is true of any sign-in. |
| WorkOS public-client PKCE from the app | No server routes. | The refresh-token reference marks `client_secret` Required, so a secretless refresh is undocumented (research §3). `pkg/auth` would need the SPA issuer and key set. |
| An OAuth application on the AuthKit domain | Connector-shaped tokens. | Public-client support for a plain OAuth application was not found (research §2). |

**3. Where sessions live**

| Option | Pros | Cons |
|---|---|---|
| **Postgres rows keyed by a token hash (picked)** | Revocable. A database leak gives no token. Postgres is mandatory already (app/app.go:61-64). | One read per request. |
| A sealed stateless cookie | No read. | No sign-out everywhere without a deny list, which is a table anyway. |
| In memory | Fast. | Lost on restart; wrong across instances. |

**4. Carrying the app flow's state**

| Option | Pros | Cons |
|---|---|---|
| **Sealed in WorkOS's `state` (picked)** | No cookie in the auth browser, so http `localhost` works in Safari during development. | Its length depends on WorkOS's limit **(unverified; §2 checks)**. |
| A flow cookie, as on the web | Same code as the web. | `Secure` cookies fail on http `localhost` in Safari (pages design "Local development"), and the auth browser is Safari. |
| A server row | No length concern. | A write per start, on an anonymous route. It is the fallback if WorkOS limits `state`. |

**5. Serving the web build**

| Option | Pros | Cons |
|---|---|---|
| **From the Go server, same origin (picked)** | First-party cookie, no CORS. One deploy. | The server holds the export in memory. |
| A separate static host | A CDN. | The API is cross-site: the cookie needs `SameSite=None`, and browsers that block third-party cookies drop it (research §1). |
| Expo `server` output | Server rendering. | Needs EAS Hosting or a Node server beside Go: it "requires a deployed server for rendering" (https://github.com/expo/expo/blob/sdk-58/docs/pages/guides/publishing-websites.mdx lines 47-49, read 2026-12-03). |

**6. Expo web output**

| Option | Pros | Cons |
|---|---|---|
| **`single` (picked)** | One `index.html`; the server's fallback serves every route. | No pre-rendered HTML, which signed-in screens do not need. |
| `static` | Per-route HTML. | Dynamic routes "will not arbitrarily work" (https://github.com/expo/expo/blob/sdk-58/docs/pages/router/web/static-rendering.mdx line 77, read 2026-12-03). |
| `server` | See element 5. | See element 5. |

**7. Development across Metro and Go**

| Option | Pros | Cons |
|---|---|---|
| **Metro proxies the reserved paths to Go (picked)** | One origin, as in production. Metro serves bundles unbuffered. | Depends on Metro's middleware option **(unverified; §4 checks)**. |
| Go proxies to Metro | No Metro config. | `TimeoutMW` buffers and cuts at 10 s (pkg/http/middleware.go:154; the 10 s at app/app.go:112), and a first bundle can take longer. It is the fallback, outside the chain. |
| CORS with credentials from `:8081` | No proxy. | Diverges from production: `Sec-Fetch-Site` is `same-site`, and `CORS` sends `*` outside production (pkg/http/middleware.go:187-190). |

**8. Sharing the kit**

| Option | Pros | Cons |
|---|---|---|
| **pnpm git dependency at the framework's tag, `path:/kit` (picked)** | One tag versions Go and TypeScript. No account, token or registry. | Needs pnpm, and the exact form is **(unverified; B4 checks)**. |
| A public scoped npm package | Every package manager. | An owner npm account and a publish token in CI; a second version to keep in step. It is the fallback if B4 fails. |
| GitHub Packages | Beside the repo. | Installing even a public package needs a classic personal access token (research §7). |
| Copying the kit into each clone | No tooling. | Forbidden: recruiter/CLAUDE.md's "no framework copies" rule. |

**9. Package manager**

| Option | Pros | Cons |
|---|---|---|
| **pnpm 12 (picked)** | Git subdirectory dependencies (element 8); workspaces. | One more tool than npm. |
| npm | Ships with Node. | No subdirectory git dependency found (research §7). |
| Yarn Berry | `workspace=` git dependencies (research §7). | Its own linker and config, no gain over pnpm. |

**10. API client**

| Option | Pros | Cons |
|---|---|---|
| **openapi-typescript + openapi-fetch (picked)** | Types only plus a thin `fetch` wrapper, "virtually zero runtime" (research §6). | Hooks are written by hand over TanStack Query. |
| A hook generator (orval, hey-api) | Generated hooks. | A larger runtime and generated code to review on each spec change. |
| Hand-written calls | No tools. | Drifts from the spec; `make check-api` cannot catch it. |

**11. Saving the cache on the web**

| Option | Pros | Cons |
|---|---|---|
| **Not saving on the web (picked, owner 2026-12-03)** | No personal data at rest on a shared computer; no dependency; no goal needs it, since offline start of the web app is a non-goal. | A reload refetches what the tab had. |
| IndexedDB through idb-keyval | Asynchronous, so writes don't block the planner's drag; no 5 MB cap. | One more dependency, and data at rest that no goal uses. |
| localStorage | No dependency. | Synchronous, and smaller: TanStack's IndexedDB example says IndexedDB "stores more than 5MB" compared with the Web Storage API (persistQueryClient.md line 266, URL under **`createCache`**; research §5). |

**12. Directory names**

| Option | Pros | Cons |
|---|---|---|
| **`client/` and `kit/` (picked)** | Each names its role. `app/` is taken by the Go package. | — |
| `expo/` | Names the tool. | The tool can change; the role does not. |
| `apps/web`, `packages/kit` | Monorepo convention. | Deeper paths for two packages; neither is only web. |

**13. Where shared screens live**

| Option | Pros | Cons |
|---|---|---|
| **In the kit (picked)** | Sign-in and account fixes reach every clone with the tag. | A clone restyles them only through tokens. |
| In `client/` | Freely editable per app. | Copied into each clone, so they drift. |

**14. iOS end-to-end tests**

| Option | Pros | Cons |
|---|---|---|
| **Maestro on the simulator (picked)** | YAML flows; handles system prompts; no test build of the app. | macOS minutes. |
| Detox | Grey-box sync. | A test build configuration and a Jest runner of its own. |
| None | Free. | The offline promise, the owner's iOS goal, untested. |

**15. Keeping web-only code off iOS**

| Option | Pros | Cons |
|---|---|---|
| **Platform route files, a lint rule and a bundle check (picked)** | The iOS bundle provably lacks the code (B2). | Two files per web-only route. |
| `Platform.OS` checks in one file | One file. | The web code ships in the iOS bundle. |

## Delivery

Five PRs, in this order. After each merges, it is tagged with the next minor
version, and recruiter is bumped to the tag. That bump is evidence, not a
gate, as in the connector and pages designs.

- **§1 Web sessions and `app.WebApp`.**
  - **Needs:**
    - connector design §2 (`pkg/auth`, its middleware, `FromContext`,
      `GetBytes`);
    - connector design §3 (the mount function, `apierror.TooLarge`);
    - pages design §1 (`PostBytes`, `pkg/pagectx`);
    - pages design §2 (web sign-in, the callback, `Handler()`'s public
      check).
  - **Ships:**
    - `postgres.Service` `Update` and `DeleteReturning`;
    - `auth.Session`, caller resolution for the cookie, the lookup limit,
      the lifetimes;
    - flow cookie v2, both callback kinds, **Shared sign-in** and
      **Account email**;
    - `/auth/web/start`, `/auth/session`, `/auth/signout`,
      `/auth/signout-all`;
    - start a session, the sweep;
    - `app.WebApp`, `app.ReservedPaths` and the registration panics;
    - `client/reserved-paths.json`, the one client file in §1, so B7 can
      hold it to the Go list from the start;
    - `authtest.NewWorkOS` and `fakeworkos`;
    - `pkg/postgres/postgrestest`, and `verify`'s Postgres service with
      `REQUIRE_POSTGRES=1`;
    - `main.go`'s `routes(c *config)`, `auth.NewService`, `app.WebApp`, `webDir`
      and models; the config keys;
    - orders ownership, and the spec's order limits with their controller
      checks;
    - `config.yml`'s placeholders and the four new `env` tags;
    - the rule rewrites for framework routes and model types ("Fit";
      owner);
    - `pkg/auth/CLAUDE.md` and `app/CLAUDE.md` updated.
  - **Tests:** S1-S27 (web cases), V1-V13, Q1-Q4, O1, F1, M1-M3, B7, G1
    (web paths), C1.
  - **Checks:**
    - Q2 proves `clause.Returning`; Q3's benchmark is recorded.
    - The tree from before §1 runs against the §1 tables with a version-2
      flow cookie and a `__Host-session` cookie; the PR records `expired`,
      `401` and no panic ("Failure and rollback").
- **§2 App sign-in.**
  - **Needs:** §1.
  - **Ships:**
    - `auth.Handoff`, caller resolution for the bearer, the `app` kind;
    - `/auth/app/start`, with its `Sec-Fetch-Site` check,
      `/auth/app/callback`, `/auth/app/token`;
    - the app sign-in state;
    - `app.AppSignIn`, `auth_app_redirect_uri`;
    - `main.go`'s entry and model.
  - **Tests:** N1-N17, the app cases of S11, S14, S19 and S23, S26's token
    case, G1 (app paths).
  - **Checks:** the PR records one live start against the owner's WorkOS
    staging environment.
    - Pass: the authorize URL, its `state` of the **App sign-in state**'s
      encoded length, reaches
      WorkOS's sign-in page and returns the same `state` to
      `/auth/app/callback`.
    - It is run by the owner or a session holding the staging keys.
    - If WorkOS refuses that length, the state moves to a server row
      (Approaches 4) before merge.
    - It also records the tree from before §2 answering an `sgs1_` bearer
      with `401` from the connector check ("Failure and rollback").
    - It records that WorkOS's authenticate answer carries `user.email`
      (**Account email**), and the `Sec-Fetch-Site` that the iOS
      simulator's auth session sends to `/auth/app/start`: `none` is
      expected; any other value stops the part for an owner ruling.
- **§3 The kit.**
  - **Needs:** §1 and §2's routes, which T1-T9 fake.
  - **Ships:**
    - `pnpm-workspace.yaml` and the root `package.json`;
    - `kit/`: auth, API, cache, tokens with the elevation levels,
      components with `Stack` and `Row`, the shared screens;
    - `kit/UI_STANDARD.md` and `kit/eslint.js` (**The UI standard**);
    - `kit/go.mod` ("Fit", "New");
    - `kit/CLAUDE.md`, which points to the standard;
    - the `kit` CI job, and ci.yml's tag trigger, which runs B4 on tag
      pushes (**CI**, "Triggers and tags").
  - **Tests:** T1-T21, UI1-UI3.
  - **Checks:**
    - jest-expo compiles the workspace kit under both presets;
    - pnpm 12's linker works for Metro, with `nodeLinker: hoisted` in
      `pnpm-workspace.yaml` if isolated fails;
    - B4 runs here, against a scratch app that imports the kit, since
      `client/` lands in §4, and again on §3's tag push, against the tag;
      the scratch app's ESLint config imports `@simplegoapp/kit/eslint`
      from the installed tag;
    - with the workspace installed, `go build ./...`, `go vet ./...`,
      staticcheck and `go test ./...` still pass: the root `node_modules/`
      sits in the root Go module.
- **§4 The starter app and CI.**
  - **Needs:** §1-§3.
  - **Ships:**
    - `client/` with its routes, generated schema, Metro proxy,
      Playwright and Maestro suites, and `client/go.mod`;
    - `make api`, `check-api`, `client-check`, `e2e`;
    - the `client`, `web-e2e` and `ios` jobs, and the `verify` change;
    - `client/eslint.config.js`, spreading the kit's `uiRules`;
    - `client/CLAUDE.md`, which points to the standard, and `.gitignore`.
  - **Tests:** U1-U10, B1-B6, B8, B9, E1-E11, I1-I3, UI2 (the starter's
    lint), UI4.
  - **Checks,** each recorded in the PR with its fallback if it fails:
    - Metro's middleware option on SDK 58 (fallback: Go's dev proxy);
    - `web.output: "single"`'s `dist/` shape;
    - inline scripts and styles against the CSP (E6);
    - hashed asset names (B6);
    - the `macos-26` label and its Xcode against React Native 0.88.1
      (fallback `macos-15`);
    - Maestro's exact version;
    - whether iOS shows the sign-in prompt;
    - ATS allowing http `localhost` in the E2E build (an
      `NSAllowsLocalNetworking` key set only when `E2E=1`);
    - each CI job's measured minutes, against the **CI minutes**
      estimate.
- **§5 The standard.**
  - **Needs:** §4, since the docs describe what exists.
  - **Ships:**
    - the `## TypeScript` blocks in `corduroy.md`, `kt-22.md` and
      `summit-six.md`, and the `## UI standard` block in `bluebird.md`
      (**The design lens block**), within the 40-line lens cap
      (`maxLensLines`, plugins/standard/standard_test.go:24);
    - `docs/BEST_PRACTICES.md` §10 "TypeScript client";
    - the root `CLAUDE.md`'s commands and a third golden flow, "New
      screen";
    - `api/CLAUDE.md`'s note that `make api` also writes the TypeScript
      types;
    - `plugin.json` 0.2.0.
  - **Tests:** R1, R2.

**The `## TypeScript` blocks** (§5):
- **corduroy:**
  - screens never call `fetch` directly; they use `createApi` and TanStack
    Query;
  - `kit/` never imports `client/`;
  - web-only code lives in `src/web/` and is imported only from `*.web.tsx`;
  - no copy of a kit module in a clone.
- **kt-22:**
  - no token, code or personal data in `localStorage`, `AsyncStorage` or
    logs, except the cache through `createCache`;
  - the session token only through `expo-secure-store`;
  - no `dangerouslySetInnerHTML`;
  - no new origin in `connect-src` without a design.
- **summit-six:**
  - every list query pages with the API's cursor;
  - no query without `staleTime` reasoning;
  - no persisted query over **`createCache`**'s snapshot bound.

## Decisions

- One Expo app for the web and iOS; the web build holds the planner; the
  iOS build is a view-only itinerary that works offline **(owner,
  2026-12-03)**.
- No AuthKit custom domain at $99 a month **(owner)**.
- Never cut scope for schedule **(owner, 2026-12-03)**.
- Google is the only sign-in method: one-tap Google sign-in, one "Continue
  with Google" button on every sign-in screen, and `provider=GoogleOAuth`
  in every authorize URL **(owner, pages design; owner, 2026-12-03)**.
- A pages-only app reads only `user.id` from WorkOS **(owner, pages
  design)**. Sessions also keep `user.email`, and Account shows it **(owner,
  2026-12-03; question 19)**; **Account email** gives the rules.
- On the iPhone, saved data stays after a `401`, so trips stay viewable
  offline **(owner, 2026-12-03; question 1, option b)**. The phone shows
  the last person's saved data until someone signs out on it or a
  different user signs in there. Sign out everywhere stops a lost phone
  loading anything new; it cannot erase what the phone already saved. The
  anti-goal, **`createAuth`**, **`createCache`** and "Security" say so.
- iOS sign-in shares Safari's session, and the risk that any app on the
  phone can start the app flow for the person is named, not closed
  **(owner, 2026-12-03; question 2, options a and c)**.
  `/auth/app/start` refuses a start that a web page set off
  (`Sec-Fetch-Site` must be `none`, N17). Universal links, which tie the
  flow to this app, come in the iOS slice.
- Goal 8 stays strict: an app that adds neither the web app nor app
  sign-in sees no change **(owner, 2026-12-03; question 3, option a)**.
  Version-1 flow cookies still run as page sign-ins, the 255-byte subject
  check runs only where a row stores the subject, and S7 is the no-web-app
  test.
- The web app keeps API data in the tab's memory only: nothing in
  IndexedDB or any browser storage, and "saved at" is when the data loaded
  **(owner, 2026-12-03; question 4, option a)**.
- The server enforces the new-order limits: SKU 1-64 characters and
  quantity 1-999 in `openapi.yml`, a check in the orders controller, a
  1 KiB body cap, and tests on both sides of each edge (O1) **(owner,
  2026-12-03; question 7, option a)**.
- Framework routes that `app` mounts sit outside `openapi.yml` and
  `app.Spec`, and a library's gorm model types live in its package with
  `main.go` registering them; the rule lines are rewritten to say so
  ("Fit") **(owner, 2026-12-03; question 9, option a)**.
- basetobase/ stays outside the TypeScript standard and keeps its own
  look; "Fit" says why it differs **(owner, 2026-12-03; question 10,
  option a)**.
- `config.yml` holds placeholder values that pass startup and fail at the
  first sign-in; production sets the real ones through `AUTH_*`
  environment variables, and CI points at the fake WorkOS **(owner,
  2026-12-03; question 12, option b)**.
- The GitHub account's Actions budget is $0 **(owner, 2026-12-03; part of
  question 14)**. The rest of question 14 (version pins, cancelling
  superseded runs, job time limits, artifact retention, free-tier limits)
  waits for a ruling.
- One shared sign-in across the pages and the web app **(owner,
  2026-12-03; question 18, option b)**. With `app.WebApp`, a page's
  sign-in also signs the person into the web app, and a web app session
  lets a page's sign-in go through without signing in again (**Shared
  sign-in**).
- The starter keeps its own look, not basetobase's dashboard, and that
  look is written down as a UI design standard that every screen follows:
  tokens, the component inventory and each component's states, layout
  rules, and the rule that a screen uses only the kit's components and
  tokens, with no one-off styles **(owner, 2026-12-03; question 20, option
  a, and the owner's added scope)**. The starter and the kit conform to
  it, and the design lens and UI1-UI4 check against it (**The UI
  standard**).
- Web sessions are server-side rows behind an `HttpOnly`, `Secure`,
  `__Host-`, `SameSite=Strict` cookie, with the web export served from the
  API's origin **(designer's call)**.
  - Why: no token in script, revocable, no custom domain, and it builds on
    the server-side exchange the pages design ships.
  - Over: authkit-js `devMode`, which keeps the refresh token in
    localStorage (research §1).
  - Accepts: one Postgres read per signed-in request.
- iOS signs in through the server, which hands back a code bound to the
  app's PKCE challenge, redeemed for an opaque token kept in the keychain
  **(designer's call)**.
  - Why: one exchange and one revocation path for every client.
  - Over: direct WorkOS public-client PKCE, whose secretless refresh is
    undocumented (research §3).
  - Accepts: the server must be reachable to sign in.
- The app flow's state rides sealed in WorkOS's `state` **(designer's
  call)**.
  - Why: Safari's auth browser refuses `Secure` cookies on http
    `localhost` (pages design "Local development").
  - Over: a flow cookie as on the web.
  - Accepts: WorkOS's `state` length limit is unverified until §2's check.
- Lifetimes: the values in the **Lifetimes** table **(designer's call)**.
  - Why: the reasons in its Working column.
  - Over: OWASP's common idle timeouts, "15-30 minutes for low risk
    applications"
    (https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html;
    its source,
    https://github.com/OWASP/CheatSheetSeries/blob/master/cheatsheets/Session_Management_Cheat_Sheet.md
    line 311, read 2026-12-03), which would send a person to Google on
    most visits to a planner opened weekly.
  - Accepts: a stolen app token works until the app absolute expiry unless
    signed out everywhere.
- Every cookie-authenticated request, `GET` included, must carry
  `Sec-Fetch-Site: same-origin` **(designer's call)**.
  - Why: the header cannot be set by script, and only the app's own
    `fetch` uses the cookie.
  - Over: checking only unsafe methods.
  - Accepts: an API URL typed into the address bar gets `403`.
- A page's sign-in with a live web session skips Google: `BeginWebSignIn`
  calls `SignedIn` with the session's subject at once (**Shared sign-in**)
  **(designer's call)**, within the owner's one shared sign-in.
  - Why: the ruling is one sign-in in both directions, and the server
    already knows who the person is.
  - Over: always going to Google, which signs the same person in again
    through two redirects and a WorkOS call.
  - Accepts: a page trusts the session as every API call does, up to its
    web absolute expiry, rather than a fresh answer from Google.
- On a page's sign-in with `app.WebApp`, `SignedIn` runs before the
  session starts, and a session that fails to start leaves the page's
  action standing with the person signed out of the web app **(designer's
  call)**.
  - Why: the page's action is what the person clicked for; `SignedIn`
    gets the callback's budget first; and the next "Continue with Google"
    signs them in without repeating the action, since a web app sign-in
    never calls `SignedIn` (S6).
  - Over: starting the session first, which spends the budget on the side
    effect, and on a failed `SignedIn` leaves a session from a sign-in the
    page reported as failed.
  - Accepts: in that rare half-failure, one more "Continue with Google".
- No session cache **(designer's call)**.
  - Why: sign-out everywhere takes effect on the next request on every
    instance.
  - Over: a 60 s in-memory cache, which would let a signed-out session
    keep working on other instances for up to 60 s.
  - Accepts: one primary-key read per request (see "Scaling").
- The flow cookie's version names its kind: version 1 is a page's flow,
  unchanged, and version 2 the web app's, with the same fields
  **(designer's call)**.
  - Why: a pages-only app keeps writing and reading version 1 byte for
    byte (goal 8, owner), and with the web app the callback tells a web
    app start from a page's without reading the app's data.
  - Over: a kind byte in a version 2 for every app, which changed every
    app's cookie and ended sign-ins in flight (GOAL-4); and a reserved
    prefix in `data`, which takes bytes away from apps' 1 KiB.
  - Accepts: version-2 cookies in flight when an app removes `app.WebApp`
    end as `expired`.
- `postgres.Service` gains `Update` and `DeleteReturning` **(designer's
  call)**.
  - Why: a touch must not re-insert a deleted session, which `Upsert`
    would (pkg/postgres/service.go:51-58). A code must be used exactly
    once under concurrency (N11).
  - Over: a raw-SQL escape hatch on the service, which would bypass the
    service's condition checks (Q1, Q2) and spread SQL into `pkg/auth`.
  - Accepts: two more methods on the interface.
- `app.WebApp` reads the export from disk at startup, not `go:embed`
  **(designer's call)**.
  - Why: `go build ./...` and `go test ./...` must not need Node.
  - Over: `go:embed`, which makes the Go build depend on the web build.
  - Accepts: the deploy must ship `client/dist` beside the binary (part 3).
- `web.output: "single"` **(designer's call)**.
  - Why: see Approaches 6.
  - Over: `static`, whose dynamic routes "will not arbitrarily work"
    (Approaches 6).
  - Accepts: no pre-rendered HTML.
- Development runs one origin through Metro's proxy **(designer's call)**.
  - Why: see Approaches 7.
  - Over: Go proxying to Metro, which `TimeoutMW` would buffer and cut at
    10 s (Approaches 7).
  - Accepts: it depends on Metro's middleware option until E11 passes.
- The kit is a pnpm git dependency at the framework's tag, `path:/kit`,
  shipping source **(designer's call)**.
  - Why: see Approaches 8.
  - Over: a public npm package, which needs an npm account, a publish
    token in CI, and a second version to keep in step with the tag.
  - Accepts: clones use pnpm; the form is unverified until B4.
- pnpm 12 **(designer's call)**.
  - Why: see Approaches 9.
  - Over: npm, which has no subdirectory git dependency (Approaches 9).
  - Accepts: contributors install pnpm.
- openapi-typescript and openapi-fetch **(designer's call)**.
  - Why: see Approaches 10.
  - Over: a hook generator, which adds runtime and generated code to
    review on each spec change.
  - Accepts: hand-written query hooks.
- The iOS cache is saved in AsyncStorage, busted by the stored user's
  subject and the build **(designer's call)**.
  - Why: the buster must work on an offline cold start and after a `401`
    has deleted the token, when only `sga.user` still names the person.
  - Over: busting by the token, which a `401` deletes, so the saved trips
    the owner kept would never restore.
  - Accepts: `gcTime` must be `Infinity` (**`createCache`**).
- The signed-in user's subject and email are kept beside the token in the
  keychain, as `sga.user` **(designer's call)**.
  - Why: the buster, Account and the signed-out banner need them with no
    network and after a `401` (FUN-5, BLD-4).
  - Over: reading the subject from the saved snapshot, which trusts the
    data the buster checks; and AsyncStorage, which goes into backups.
  - Accepts: two keychain items to keep in step; sign-out deletes both.
- Saved data is cleared at two points only: a different user's sign-in,
  before the state becomes `signedIn`, and an explicit sign-out, including
  one the server answers with `401` **(designer's call)**, within the
  owner's question 1 ruling.
  - Why: a `401` keeps the data (owner), so the person's own sign-out and
    the next person's sign-in are where it must go (T8, T21).
  - Over: clearing on every move to `signedOut`, which cannot tell a `401`
    from a sign-out (BLD-5).
  - Accepts: a phone that gets a `401` and is never signed in again keeps
    its data until `maxAge`, 90 days after the save.
- Auth tells the cache to clear through `onClear` listeners
  **(designer's call)**.
  - Why: `createAuth` knows when to clear and `createCache` knows what,
    with neither importing the other.
  - Over: `createCache` watching the auth state, which is the BLD-5
    problem again.
  - Accepts: one more method on `Auth`'s surface.
- A `401` signs out only the token that drew it **(designer's call)**.
  - Why: a request sent before a new sign-in must not sign the new person
    out (FUN-7).
  - Over: any `401` signing out, which a slow request can trip.
  - Accepts: the auth module notes which token each request carried.
- Every route shows "Checking sign-in…" while the state is `loading`,
  and `refresh` gives up after 10 s **(designer's call)**.
  - Why: an offline cold start must end somewhere (UX-1, FUN-6).
  - Over: drawing the signed-out screen until `refresh` returns, which
    shows a signed-in person the sign-in screen for a moment.
  - Accepts: up to 10 s on that screen when a server accepts the
    connection and never answers.
- With the server unreachable at start, the iPhone holding a token shows
  its saved data as the stored user, and the web shows `ErrorState`
  "Couldn't reach the server." **(designer's call)**.
  - Why: the iOS app is for offline viewing; the web tab has nothing saved
    to show.
  - Over: `signedOut`, which hides the saved trips behind a sign-in that
    cannot work offline.
  - Accepts: the phone may show a session that ended elsewhere until its
    next request answers `401`.
- After a `401`, the iPhone shows its saved data under "Signed out. Sign in
  to refresh." with a "Sign in" action, not `SignInScreen`
  **(designer's call)**.
  - Why: the person sees why nothing refreshes, with one tap to fix it,
    and keeps the saved data the owner kept.
  - Over: `SignInScreen`, which hides that data.
  - Accepts: the banner takes space on every saved screen until sign-in.
- Directories `client/` and `kit/`; the sign-in, account and web-only
  screens live in the kit **(designer's call)**.
  - Why: see Approaches 12 and 13.
  - Over: `expo/`, which names a tool that can change, and screens copied
    into each clone, which drift.
  - Accepts: clones restyle shared screens only through tokens.
- Exact library versions with a lockfile **(designer's call)**.
  - Why: the Gold Coast lens refuses floating versions
    (plugins/standard/skills/system-design/lenses/gold-coast.md:5), and
    Expo pins its SDK's set.
  - Over: Expo's `~` ranges, which let a fresh install pick up a patch
    release no one tested.
  - Accepts: upgrades are explicit PRs.
- This repo's template app requires sign-in, and its sample orders belong
  to their creator **(designer's call)**.
  - Why: a clone starts from the ownership rule (connector design
    `app/tool/CLAUDE.md`, "it checks that each record belongs to the
    caller").
  - Over: an open sample.
  - Accepts: `/hello` and `/v1/socket` need a caller too.
- The kit draws its own components from the tokens, not from a component
  library **(designer's call)**, within the owner's question 20 ruling.
  - Why: the standard's inventory stays small enough for UI3 to check, and
    every pair is computed to AA.
  - Over: a component library such as a UI kit, a large dependency whose
    look every clone would then fight to change.
  - Accepts: the kit owns and tests a small set of components.
- The UI standard lives in the kit, as `kit/UI_STANDARD.md`
  **(designer's call)**.
  - Why: it versions with the tokens and components it describes, at the
    same tag; a clone reads the copy that matches its installed kit; and
    UI1 and UI3 compare it with the code in one package.
  - Over: the standard plugin, which syncs per account, not per tag, so a
    clone on an older kit would read a newer standard;
    `docs/BEST_PRACTICES.md`, which a clone's TypeScript side never
    installs; and `kit/CLAUDE.md`, a guide to extending the kit, which
    points to the standard instead.
  - Accepts: the design lens names two paths, the kit's and a clone's
    `node_modules` copy.
- ESLint enforces the screen rule, through `uiRules`, which the kit
  exports **(designer's call)**.
  - Why: a rule that fails CI holds where review by eye drifts, and clones
    get the same rule at the same tag (UI4).
  - Over: review only; and a custom checker, which needs its own runner.
  - Accepts: syntax rules only; how a screen arranges kit components is
    left to the design lens and E10's screenshots.
- `Stack` and `Row` are the only layout primitives a screen uses
  **(designer's call)**.
  - Why: with `View` and `style` banned, screens need a way to arrange
    components, with gaps that only come from the spacing scale.
  - Over: allowing `View` without a style, which a later prop reopens.
  - Accepts: a layout neither can make needs a kit change first.
- Two elevation levels, `flat` and `overlay`, with the light shadow and the
  dark outline in **Tokens** **(designer's call)**.
  - Why: the standard's token list includes elevation, and only the dialog
    sits above the page.
  - Over: a scale of levels nothing uses.
  - Accepts: a second overlay kind adds a level through a design.
- A session's email is kept if it is a JSON string of 1 to 320 bytes, and
  stored empty otherwise **(designer's call)**.
  - Why: 320 bytes holds the longest address SMTP allows (64 local, `@`,
    255 domain), and an email is only a label.
  - Over: refusing the sign-in, which locks a person out over a label.
  - Accepts: that person sees "Signed in." with no address.
- The order limits count characters, not bytes **(designer's call)**.
  - Why: the form counts characters, and JSON Schema's `maxLength` does
    too.
  - Over: bytes, which refuse a 64-character SKU the form allows.
  - Accepts: a SKU of up to 256 bytes, inside the 1 KiB body cap.
- Maestro for iOS end to end **(designer's call)**.
  - Why: see Approaches 14.
  - Over: Detox, which needs a test build configuration and a Jest runner
    of its own.
  - Accepts: macOS minutes (**CI minutes**).
- Web-only screens use platform route files, a lint rule and a bundle check
  **(designer's call)**.
  - Why: see Approaches 15.
  - Over: `Platform.OS` checks, which ship the web code in the iOS bundle.
  - Accepts: two files per web-only route.
- The `ios` job runs only on PRs touching `client/`, `kit/` or `pkg/auth/`,
  and on `main` **(designer's call)**.
  - Why: it is the slowest job, and nothing else changes what it tests.
  - Over: every PR, which spends macOS minutes on Go-only changes.
  - Accepts: a Go-only change cannot break iOS without touching those paths;
    `main` catches the rest.
- Session lookups and token redemptions share an in-flight limit of 32 per
  instance, **The lookup limit** **(designer's call)**.
  - Why: a well-formed forged value reaches Postgres, and nothing else
    bounds how many such queries wait at once.
  - Over: a pool cap in `pkg/postgres`, which would queue the app's own
    queries behind a flood; and no limit, which lets one anonymous client
    take every signed-in caller offline.
  - Accepts: during a flood, or with Postgres slower than 640 ms a lookup at
    50 rps, signed-in callers get `503` until it passes.
- The web app's answers bypass `TimeoutMW` and stream from the in-memory
  export **(designer's call)**.
  - Why: `TimeoutMW` copies each answer into a buffer
    (pkg/http/middleware.go:165), which multiplies a large file by the
    number of readers ("Scaling", "Web export").
  - Over: a per-file bound with the buffer kept.
  - Accepts: a web app answer has no 10 s cut; the server's 15 s
    `WriteTimeout` ends it.
- A signed-out visitor sees a one-button sign-in screen, not an automatic
  redirect to Google **(designer's call)**.
  - Why: every sign-in starts from the person's own click, and a failed one
    lands on the screen with its reason instead of looping back to Google.
  - Over: the guard sending the browser straight to `/auth/web/start`,
    which saves one click.
  - Accepts: one click each time a session ends.

## Left to the builder

- File names inside `kit/src/` beyond those named, and how the auth state
  store is built (for example `useSyncExternalStore`).
- The skeleton's look in `LoadingState`, within the tokens.
- The app icon and splash: Expo's defaults until thetraveler's design.
- How Playwright and Maestro suites are split into files.
- How S21 runs one sweep, for example by calling the sweep's unexported
  function.
- The fixture contents for V1-V13, within the cases named.
- The seed script's language for I2: Node or a shell script with `curl`.

## Design review

Panel: GOAL, QLT, SCL, INF, SEC, FUN, BLD, UX, DSN. Why: a full design that adds screens (sign-in, account, orders, web-only), so every lens sits, Magic Carpet and Bluebird included.

Round 1:
Pre-check: 22 found, 22 fixed
- GOAL-1 iOS shows the last person's saved data while signed out, the shared-device anti-goal: owner: (b) saved data stays after a 401, so trips stay viewable offline; the phone shows it until someone signs out there or a different user signs in, and sign-out everywhere stops new loads but cannot erase it; anti-goal and lost-phone claim reworded
- GOAL-2 Nothing keeps a clone's kit tag equal to its go.mod tag, so the version-drift anti-goal is reachable
- GOAL-3 B4 never installs the kit from a tag, so goal 6 and the unverified `#vX.Y.Z&path:/kit` form stay unchecked
- GOAL-4 Goal 8 promises no change without opting in, but flow cookie v2 and the 255-byte cap reach every web sign-in: owner: (a) goal 8 stays strict: version-1 flow cookies still run as page sign-ins, the 255-byte check runs only where a row stores the subject, and S7 is the no-web-app test
- GOAL-5 Saving the web cache to IndexedDB serves no goal: offline start is a non-goal, and a reload refetches anyway: owner: (a) no IndexedDB: the web keeps API data in memory only, and "saved at" comes from load time
- GOAL-6 A page's sign-in also starting a web session is built for thetraveler's undesigned invite page: owner: (b) keep it: one shared sign-in across the pages and the web app, in both directions (Shared sign-in)
- GOAL-7 Goals 4 and 7 name tests that miss the shared screens, the docs and the per-directory guides
- QLT-1 basetobase/ is an existing TypeScript/React/Playwright tree the design never names, and the design rebuilds it: owner: (a) basetobase/ stays outside the standard; "Fit" says why it differs
- QLT-2 The auth.Service methods and handlers behind the seven /auth routes, and their home, are not in the Go surface
- QLT-3 Public JSON endpoints sit outside openapi.yml and app.Spec, and no rule is amended to allow it: owner: (a) both rules amended: framework routes that app mounts sit outside the spec, and a library's model types live in its package, registered in main.go
- QLT-4 auth.Session and auth.Handoff gorm models are declared in pkg/auth, not main.go: owner: (a) both rules amended: framework routes that app mounts sit outside the spec, and a library's model types live in its package, registered in main.go
- QLT-5 Where the web-export server (file index, CSP hashing, caching) lives is not stated
- QLT-6 Sweep is a goroutine started from the router, not lazy cleanup or an App.Run step
- QLT-7 Orders ownership leaves the no-identity path and List's cursor over filtered rows unstated
- QLT-8 Module boundary for client/ and kit/ in the root Go module is not stated; basetobase/ carries its own go.mod for this
- QLT-9 fakeworkos is a package main under pkg/auth/authtest, beside an existing test-issuer package it does not mention
- QLT-10 The reserved-path list is kept in two languages by hand, with a test
- SCL-1 Hot path has no DB deadline and an unbounded pool; the stated 'breaks first' contradicts its own number
- SCL-2 'At most one UPDATE per session per touch interval' is false under concurrency, and the write rate is never worked
- SCL-3 Start a session: the over-cap race never converges, so the stated bound is wrong
- SCL-4 Sweep statements 2 and 3 filter on `kind` with no index that serves them; the 'only the rows it deletes' claim is false
- SCL-5 auth_handoffs 'stays small' bound counts live rows only; unredeemed rows sit up to an hour and there is no subject index
- SCL-6 Web export memory is bounded only by the starter's CI budget; the framework's own bounds allow a 64 MiB file, and 10x is not worked
- SCL-7 Orders owner filter: cost per List and growth of the store are not stated
- SCL-8 createCache: gcTime Infinity with skip-on-oversize gives unbounded memory and a silently frozen offline copy
- SCL-9 `POST /auth/app/token` has no rate limit while every request costs a database write attempt
- INF-1 CI runtime dependencies not listed: Postgres service, Homebrew Postgres, Maestro runtime, artifact storage
- INF-2 New config keys `auth_app_redirect_uri` and `web_dir`/`WEB_DIR` are absent from the infrastructure section
- INF-3 Floating or unpinned tools: Maestro, Xcode, macos-26 image, Node 24, actions@v6, Homebrew Postgres
- INF-4 thetraveler's "$0" monthly total omits Linux minutes drawn from the same credit and has no PR count
- INF-5 No cap on pay-per-use macOS minutes or artifact storage for the private repo
- INF-6 Free-tier and unpriced services with limits unstated: WorkOS, GitHub git-dependency fetches, Maestro, Playwright
- INF-7 How the production web export is built and shipped to the host is not stated
- INF-8 Memory and Postgres connection headroom have no host limit or price
- INF-9 `auth_web_secret` and `auth_api_key` have no named holder or rotation path here
- SEC-1 iOS: another person's cached data survives an in-app sign-in, and the buster's subject has no stated source: owner: (b) saved data stays after a 401, so trips stay viewable offline; the phone shows it until someone signs out there or a different user signs in, and sign-out everywhere stops new loads but cannot erase it; anti-goal and lost-phone claim reworded
- SEC-2 'Sign-out everywhere covers a lost device' is false: a 401 keeps the saved itinerary on the device for up to 90 days: owner: (b) saved data stays after a 401, so trips stay viewable offline; the phone shows it until someone signs out there or a different user signs in, and sign-out everywhere stops new loads but cannot erase it; anti-goal and lost-phone claim reworded
- SEC-3 Any app or site can start the app flow with its own challenge; PKCE stops interception, not impersonation: owner: (a) keep the shared Safari session and name the risk, with the Sec-Fetch-Site check on /auth/app/start now, and (c) universal links in the iOS slice; Google is the only sign-in method
- SEC-4 Anonymous requests now cost a Postgres query each, with no limit and no pool cap
- SEC-5 The anonymous web export route buffers a copy of up to 4 MiB per request, with no stated rate or concurrency limit
- SEC-6 A sealing key is committed in .basetobase/ci/local.yml, while the design says 'Secrets. None new.'
- SEC-7 Personal data table omits HTTP caches (API answers carry no Cache-Control) and iOS device backups of the cache
- SEC-8 New order bounds live only in the client; the edge accepts any SKU length, any quantity and an unbounded body: owner: (a) the server enforces the limits: openapi.yml, a check in the orders controller, a 1 KiB body cap, and O1 on both sides of each edge
- SEC-9 The client's /signin?return= input has no stated source, format or bound, nor what a signed-in visit does with it
- SEC-10 CSRF layer 3 does not hold: a cross-site body with no Content-Type binds as JSON
- SEC-11 The kt-22 TypeScript block omits secrets in EXPO_PUBLIC_ variables and does not name IndexedDB
- FUN-1 Postgres-backed tests (Q1, Q2, N11, Q3) never run in CI: `verify` has no Postgres and they self-skip
- FUN-2 No test runs the real SQL or AutoMigrate for `auth_sessions`/`auth_handoffs`; the S/N cases may all use a fake DB
- FUN-3 Orders ownership has no test for list isolation, owner on create, cross-owner cursors, or `/hello` and `/v1/socket` now needing a caller
- FUN-4 Nothing tests that a different person signing in after a 401 does not see the previous person's in-memory or saved data: owner: (b) saved data stays after a 401, so trips stay viewable offline; the phone shows it until someone signs out there or a different user signs in, and sign-out everywhere stops new loads but cannot erase it; anti-goal and lost-phone claim reworded
- FUN-5 Where does the iOS cache get its `subject` for `buster` on an offline cold start, and after a 401 has deleted the token?: owner: (b) saved data stays after a 401, so trips stay viewable offline; the phone shows it until someone signs out there or a different user signs in, and sign-out everywhere stops new loads but cannot erase it; anti-goal and lost-phone claim reworded
- FUN-6 What do web and native `refresh` do on a 503 or offline cold start, and does `loading` ever end?: owner: (b) saved data stays after a 401, so trips stay viewable offline; the phone shows it until someone signs out there or a different user signs in, and sign-out everywhere stops new loads but cannot erase it; anti-goal and lost-phone claim reworded
- FUN-7 `signOut` on a 401, the native in-memory token after sign-out or 401, and a late 401 after a new sign-in are untested: owner: (b) saved data stays after a 401, so trips stay viewable offline; the phone shows it until someone signs out there or a different user signs in, and sign-out everywhere stops new loads but cannot erase it; anti-goal and lost-phone claim reworded
- FUN-8 V11 (path traversal) cannot fail on an `fstest.MapFS` fixture and accepts either of two outcomes
- FUN-9 V4 omits the connector path from the reserved paths, and wrong methods on the auth routes are untested
- FUN-10 No replay or cross-flow tests: callback replay, web cookie used as app state, app state used as web cookie
- FUN-11 Boundary cases missing: 255/256-byte `user.id` on the web path, session cap one below and mixed kinds, Authorization header edge cases
- FUN-12 Several exact-text States rows, and the keyboard and focus rules, have no test
- FUN-13 The SKU 1-64 and quantity 1-999 limits exist only in client messages; the server's rule and the valid edges are not stated or tested: owner: (a) the server enforces the limits: openapi.yml, a check in the orders controller, a 1 KiB body cap, and O1 on both sides of each edge
- FUN-14 Two anti-goals have no test: kit tag differing from the Go tag, and a clone copying the kit
- FUN-15 'WorkOS down: existing sessions keep working' is asserted but no test checks it
- FUN-16 The rollback test is not a test anyone runs: the old W4 case is rewritten in §1 itself
- BLD-1 auth.Service methods that router.go must call are never named
- BLD-2 webDir(config) is read before NewApp fills config, so web.dir and WEB_DIR never apply
- BLD-3 Values for provider, issuer, client_id and CI equivalents are not given for the committed config files: owner: (b) placeholder values in config.yml, production values through AUTH_* environment variables, CI on the fake WorkOS
- BLD-4 Cache buster needs a subject that is unavailable on cold start, offline and when signed out: owner: (b) saved data stays after a 401, so trips stay viewable offline; the phone shows it until someone signs out there or a different user signs in, and sign-out everywhere stops new loads but cannot erase it; anti-goal and lost-phone claim reworded
- BLD-5 How createCache tells an explicit sign-out (clear) from a 401 (keep cache): owner: (b) saved data stays after a 401, so trips stay viewable offline; the phone shows it until someone signs out there or a different user signs in, and sign-out everywhere stops new loads but cannot erase it; anti-goal and lost-phone claim reworded
- BLD-6 iOS signed-out behaviour: Flow says SignInScreen, States and U7 say saved list; `loading` is undefined: owner: (b) saved data stays after a 401, so trips stay viewable offline; the phone shows it until someone signs out there or a different user signs in, and sign-out everywhere stops new loads but cannot erase it; anti-goal and lost-phone claim reworded
- BLD-7 Kit public surface is incomplete: app name, Problem, SignOutFailed, Tokens, Cache, peer ranges
- BLD-8 Orders ownership: List filtering, cursor of another owner's order, and a missing identity
- BLD-9 CI and Makefile steps for pnpm and openapi-typescript are not written out
- BLD-10 client/reserved-paths.json shape and the connector pattern's escaping are not stated
- UX-1 No screen for auth 'loading', so an offline iOS cold start has no defined result: owner: (b) saved data stays after a 401, so trips stay viewable offline; the phone shows it until someone signs out there or a different user signs in, and sign-out everywhere stops new loads but cannot erase it; anti-goal and lost-phone claim reworded
- UX-2 I2 expects an 'Offline.' banner when the server is stopped, but 'offline' is device network state
- UX-3 Plain 'Sign out' has no confirmation and silently deletes the offline copy
- UX-4 ConfirmDialog: what happens after Confirm, on failure, on iOS and at 320 px
- UX-5 Orders list: partial and refresh states are unnamed
- UX-6 New order form: cancel, validation timing, focus on error, discard and double submit
- UX-7 Order detail offline: a row shown in the saved list can open to 'isn't saved for offline'
- UX-8 A one-button sign-in screen between the guard and Google adds a click, and its web busy state is unstated
- UX-9 Account screen shows no identity, so a person cannot tell which Google account is signed in: owner: (a) sessions keep the email WorkOS sends, and Account shows it
- UX-10 Account and guard behaviour for 'signed out with saved data' and the stored-token-gone case: owner: (b) saved data stays after a 401, so trips stay viewable offline; the phone shows it until someone signs out there or a different user signs in, and sign-out everywhere stops new loads but cannot erase it; anti-goal and lost-phone claim reworded
- DSN-1 Claim that no other client exists in the repo is false: owner: (a) the starter's own look, written down as a UI design standard (kit/UI_STANDARD.md) that every screen follows
- DSN-2 Starter look diverges from the dashboard's on every axis, unjustified: owner: (a) the starter's own look, written down as a UI design standard (kit/UI_STANDARD.md) that every screen follows
- DSN-3 Light secondary button border fails 3:1 on its hover and pressed fill
- DSN-4 Colors with no stated token or contrast pair
- DSN-5 Button variants and the one primary are unstated on three screens
- DSN-6 No current-page state for the header links
- DSN-7 Placement of the disabled reason at 320px
- DSN-8 Inconsistent sign-out and sign-in wording across the new screens
