# App sessions and web app serving

- Size: full
- Status: in review
- From: the unapproved draft "App standard and Expo starter" (`docs/superpowers/specs/2026-12-03-app-standard-and-expo-starter-design.md` on branch `claude/sleepy-babbage-yagb39-expo-design`, tip ba7f382), its delivery parts 1 and 2, split off on 2026-12-25; session https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

Paths are this repository at 600ec89 unless another repository is named. "The draft" is the design named above. "The probe" is a throwaway program, not committed, run on 2026-12-25 against PostgreSQL 16.15 with gorm v1.31.2 and its Postgres driver v1.6.0 (go.mod:24-25). "Delegated" marks a decision the coordinator of this work made under the owner's 2026-12-25 authority ("you have authority to make decisions"); the owner may overrule it.

## What we're building

Four framework pieces for an app's own clients, a web app in a browser and a phone app. Each is off until the app registers its entry in `main.go`'s routes.

1. Web sessions: a server-side session behind a first-party cookie, with sign-out and sign-out everywhere.
2. Phone sign-in through the server, ending in an opaque session token the phone keeps in its keychain.
3. `app.WebApp`: the Go server serves the app's Expo web export from the API's own origin, under a strict content security policy, with a single-page fallback.
4. One shared sign-in across an app's pages and its web app (owner, 2026-12-03).

It is for thetraveler first (a signed-in web planner and a signed-in phone itinerary), and for every later app on the framework.

## Why

- Problem: `pkg/auth` keeps no session (pkg/auth/CLAUDE.md:151). A request passes only with a connector's bearer token (pkg/auth/middleware.go:24-54), and the browser flow tells the app once who arrived (pkg/auth/webcallback.go:254-272). So no app can ship a signed-in screen of its own.
- Why now: thetraveler's first version needs both clients signed in (owner, 2026-12-03 and 2026-12-25), and the client design that follows this one cites these routes by heading.
- Success: every test under "How we'll know it works" passes in CI with Postgres running, and the one-time checks L1, D1 and D2 pass before thetraveler's first deploy.

## Goals, non-goals, anti-goals

Goals:
1. Web sessions with sign-out and sign-out everywhere. Done: S1-S13 and S17-S23 pass.
2. Phone sign-in through the server. Done: N1-N10 pass; D1 and D2 pass once on a phone.
3. `app.WebApp` serves the web export on the API's origin. Done: V1-V11 pass.
4. Shared sign-in between pages and the web app (owner, 2026-12-03). Done: S14 and S15 pass.
5. An app that adds neither entry sees no change in behaviour (owner, 2026-12-03). Done: S16, R1 and C1 pass.
6. Nothing needs a recurring manual step or a timer (owner, undated in the rulings file of 2026-12-25: "do not require me to do maintenance by hand"). Done: S6 and S18 pass with no goroutine started by `NewApp` or `Run`.

Non-goals:
- The TypeScript kit, the UI standard, the starter and every screen, the sign-in screen included: the two client designs own them. This design fixes only the address `/signin` (**`GET /auth/web/start`**).
- Registering the entries in this repo's `main.go`, and the placeholder sign-in values in `config.yml` (owner, 2026-12-03): the client design's starter does both.
- thetraveler; hosting (the image, the host's variables); universal links, TestFlight and the App Store; moving WorkOS to production; Android.
- Any sign-in but Google, and a name or photo of the person (owner, 2026-12-03).
- A session cache ("Decisions"), compressing answers ("Scaling", "What breaks first"), and a per-app change to the content security policy: an app that needs another source brings a design.
- Server-wide limits (owner, ruling Q8, undated): the `pkg/http` server-limits design owns them. "Scaling" lists what this design needs from it.

Anti-goals:
- A credential that page script can read.
- A session the server cannot end.
- A cookie-authenticated request that another site set off being served.
- A session id, token, code or email in a log line, or stored unhashed where a hash serves.
- Different behaviour for an app with neither entry.

Named, not closed (owner, 2026-12-03): another app on the phone can start the phone flow for a person whose Safari is signed in to Google, until universal links. Those need the Associated Domains capability (https://developer.apple.com/tutorials/data/documentation/xcode/supporting-associated-domains.json, the data file behind Apple's "Supporting associated domains" page, read 2026-12-25), which Apple's capability table gives its two paid programmes and not a free account (https://developer.apple.com/help/account/reference/supported-capabilities-ios, read 2026-12-25). "Security" says what bounds it.

## Fit with existing features

**What each existing piece sees afterwards**

| Piece | Change | What existing callers see |
|---|---|---|
| `auth.NewService` (pkg/auth/service.go:83-92) | Gains a third parameter, `db postgres.Service`. | An app lists the function in its service slice and the resolver fills parameters by type (app/resolver.go:148-149), and Postgres is already required (app/app.go:76-79), so no app source changes. The fourteen direct callers are tests or test tooling and pass `nil`: four outside the package (app/signin_test.go:210, app/dispatch_test.go:302, pkg/mcp/helpers_test.go:145, pkg/mcp/mcptest/heap.go:139) and ten in pkg/auth's own tests (config_test.go:111, :128, :140, :153 and :312, webconfig_test.go:35, helpers_test.go:41, web_helpers_test.go:38, webcallback_test.go:635, websignin_test.go:165). |
| `auth.Service` (pkg/auth/service.go:36-61) | Gains `SessionMiddleware`, `EnableWebSessions` (§1) and `EnableAppSignIn` (§2). | `Middleware()` is unchanged, and stays what an app with neither entry, and the connector's route in every app, get. |
| `BeginWebSignIn` (pkg/auth/websignin.go:46-97) | With web sessions on, **Shared sign-in** runs after its three refusals. | Unchanged without `app.WebApp`. |
| `WebCallback` (pkg/auth/webcallback.go:42-56) and the flow cookie (pkg/auth/webcookie.go:20-26, :77-79) | With web sessions on: reads layout version 2, starts sessions, and takes a nil result (**The web callback with web sessions on**). | Unchanged without `app.WebApp`: version 2 ends as any wrong version does. |
| `exchangeAnswer` (pkg/auth/webcallback.go:176-180) | With a session entry, `user.email` is read too (**Account email**). | With neither entry only `user.id` is read, as today (owner, pages design). |
| The exchange limit (pkg/auth/weblimit.go:8-12) | The phone callback's exchange takes its slots from the same limiter. | Page sign-ins share 4 in flight and 60 a minute with phone sign-ins. |
| `App.Handler()` (app/app.go:130-159) | With an entry: the auth slot holds `SessionMiddleware()` for every request but the connector's; the new public routes join the public check; a web app request passes neither `TimeoutMW` nor `Buffered`. | Unchanged with neither entry. |
| `mountPages` (app/router.go:546-662) | Mounts the new routes; its check at :561-562 changes as **Registration mistakes**' first row says. | Unchanged for an app with neither new entry. |
| The router's `404` (app/router.go:290) | With `app.WebApp`, a `GET` or `HEAD` no route matches, outside **Reserved paths**, gets the web app. | Unchanged without it. |
| `postgres.Service` (pkg/postgres/service.go:15-26) | Gains `Update` and `DeleteReturning`. | The two test fakes embed the interface (app/signin_test.go:55, main_test.go:30-32), so they compile unchanged. |
| go.mod:129 | `golang.org/x/net v0.57.0` moves from indirect to direct. | No new download. |
| .github/workflows/ci.yml:9-21 | `verify` gains a Postgres service (**CI Postgres**). | Postgres-backed tests run in CI instead of skipping. |
| Tables | `auth_sessions` and `auth_handoffs`, new. | No existing table changes. |
| `main.go`, `config.yml`, `api/v1/openapi.yml` | None. | None. |
| recruiter (pins v0.3.1, recruiter go.mod:6) | None: it calls neither `auth.NewService` nor a `postgres.Service` method. | C1. |

**The rule lines** (in CLAUDE.md, docs/BEST_PRACTICES.md, api/CLAUDE.md, plugins/standard/skills/system-design/lenses/corduroy.md; changed in §1)
- Is: the two rules this design's routes and models break, rewritten as the owner ruled (2026-12-03, question 9, option a: "Framework routes that `app` mounts sit outside `openapi.yml` and `app.Spec`, and a library's gorm model types live in its package with `main.go` registering them").
- Inputs: None, because they are text.
- Does:
  1. The models rule (CLAUDE.md:39-40, docs/BEST_PRACTICES.md:50-51 and :552-553, corduroy.md:16) gains: "a library's gorm model types live in its package; `main.go` registers them" (P1).
  2. The out-of-contract list (api/CLAUDE.md:21-23, corduroy.md:19, CLAUDE.md:41-47) gains "the framework's own routes under `/auth/` and the web app (`app.WebApp`)" (P1).
  3. `plugins/standard/.claude-plugin/plugin.json` takes the next free patch version at merge (plugins/CLAUDE.md:12; it is 0.6.0 at plugin.json:3) (P1).
  4. New or changed guides, as CLAUDE.md's last architecture rule asks: `pkg/webapp/CLAUDE.md` (new); `pkg/auth/CLAUDE.md` (sessions, the phone flow, and :151's "keeps no session" rewritten); `app/CLAUDE.md` and `pkg/postgres/CLAUDE.md` (the entries; the two methods and `postgrestest`) (P1).
- Fails: None, because nothing runs; a lens line over its cap fails P1.
- Bounds: the lens stays within its line cap (plugins/CLAUDE.md, "The ≤40-line cap").
- Applies: this repository.
- Tests: P1.
- Sources: the lines cited above.

**Duplication, named**
- `authtest.NewWorkOS` (**The fake WorkOS**) beside the test double at app/pages_helpers_test.go:133-152. The double stays: the page tests script its status and body per case, which a faithful fake does not offer.
- `postgrestest.New` (**CI Postgres**) beside `newTestService` (pkg/postgres/service_test.go:18-45). Moving that helper onto the new one is left to the builder.
- The web app's policy beside `pageCSP` (pkg/http/page.go:19). They differ on purpose: a page runs no script; the web app runs its own.

**One caller id across kinds.** A session's subject is WorkOS's `user.id` (pkg/auth/webcallback.go:176-180); a connector caller's is the token's `sub` (pkg/auth/CLAUDE.md:76). That the two are the same string for one person is not verified. Decoding a staging connector token beside `GET /auth/session` for the same account verifies it; an app whose records are reached by both kinds checks it in its own design.

## API contract

`api/v1/openapi.yml`: None. These are framework routes that `app` mounts, outside the contract as `/health`, the pages and `/auth/web/callback` are (api/CLAUDE.md:21-23; owner, 2026-12-03, **The rule lines**). The client design's kit is their client.

**Go surface**

```go
// package app (app/router.go)
func WebApp(dist func() fs.FS) interface{}        // §1
func ReservedPaths(routes []interface{}) []string // §1
func AppSignIn() interface{}                      // §2

// package auth
func NewService(config map[string]interface{}, logger logger.Logger, db postgres.Service) Service // §1
type WebRoutes struct{ Start, Session, SignOut, SignOutAll http.Handler }                          // §1
type AppRoutes struct{ Start, Callback, Token, Session, SignOut, SignOutAll http.Handler }         // §2
// added to Service:
//   SessionMiddleware() pkghttp.Middleware          §1  Caller resolution
//   EnableWebSessions() WebRoutes                   §1
//   EnableAppSignIn(budget time.Duration) AppRoutes §2

// package webapp (pkg/webapp, new) §1
func New(dist fs.FS, production bool, log logger.Logger) http.Handler

// package postgres, added to Service: §1
//   Update(model interface{}, values map[string]interface{}, conds ...interface{}) (int64, error)
//   DeleteReturning(rows interface{}, conds ...interface{}) (int64, error)
```

**`EnableWebSessions` and `EnableAppSignIn`** (in pkg/auth, on `Service`)
- Is: `EnableWebSessions() WebRoutes` turns web sessions on and returns their handlers; `EnableAppSignIn(budget time.Duration) AppRoutes` does the same for phone sessions. What each sets is read-only afterwards, so it needs no lock.
- Inputs: `budget`, the request's `TimeoutMW` budget, as `WebCallback` takes it (pkg/auth/service.go:55-60). `NewApp`, the only caller, passes `App.budget`, one fixed value (app/app.go:28, :93), so no range is checked.
- Does:
  1. Turns its kind of session on: from then **Caller resolution** reads the cookie (web) or the **App session token** (phone), and each element that says "with web sessions on" applies (S3, N3).
  2. Returns the handlers **Routes** lists for its entry. `Session`, `SignOut` and `SignOutAll` are the same handlers from either struct, and the router mounts each once (S22).
- Fails: `db` is nil: it panics with `auth: sessions need postgres`. A startup mistake; not retried (S19, N8).
- Bounds: `NewApp` calls each at most once, while it mounts routes and before `Handler()` serves; **Registration mistakes** refuses a second entry of one kind.
- Applies: `EnableWebSessions` with `app.WebApp`, `EnableAppSignIn` with `app.AppSignIn`. A service on which neither was called behaves as today (S16).
- Tests: S3, S16, S19, S22, N3, N8.
- Sources: pkg/auth/service.go:55-60; app/app.go:28, :93.

**Routes**

| Route | Entry | Part | Caller | Public |
|---|---|---|---|---|
| `GET /auth/web/start` | `app.WebApp` | §1 | anyone, by a click on the app's own page | yes |
| `GET /auth/web/callback` | `app.WebSignIn` (today) or `app.WebApp` | §1 | a browser returning from WorkOS | yes |
| `GET /auth/session` | either new entry | §1 | a signed-in caller of any kind | no |
| `POST /auth/signout`, `POST /auth/signout-all` | either new entry | §1 | a caller with a session | no |
| `GET`, `HEAD` on a path no route matches, outside **Reserved paths** | `app.WebApp` | §1 | anyone | yes |
| `GET /auth/app/start` | `app.AppSignIn` | §2 | the phone's sign-in sheet | yes |
| `GET /auth/app/callback` | `app.AppSignIn` | §2 | the sheet returning from WorkOS | yes |
| `POST /auth/app/token` | `app.AppSignIn` | §2 | the phone app, holding a handoff code and its verifier | yes |

A public route is public for its listed method only, as a page is (app/router.go:650-660). Another method on a listed path meets the auth slot, then the router's `405` problem (app/router.go:237-239) (S22). Every problem below is `apierror`'s, with a fixed detail never built from input.

**Reserved paths** (in app/router.go)
- Is: the paths the web app never answers, as regular expressions, returned by `app.ReservedPaths(routes)`: `^/v[0-9]+(/|$)` (API versions, api/CLAUDE.md:19-20), `^/auth/`, `^/\.well-known/`, `^/health(/|$)`, and `^<path>(/|$)` for an `app.MCP` entry's path, quoted with `regexp.QuoteMeta`.
- Inputs: the routes slice `main.go` passes to `NewApp`.
- Does: a request on a reserved path that no route matches gets what it gets today, the auth slot's `401` without a caller and the router's `404` problem with one, never `index.html` (V4). `ReservedPaths` returns the list, the connector's pattern last (V11).
- Fails: None at request time, because a miss is today's answer. A route claiming `/signin` panics (**Registration mistakes**, S19).
- Bounds: four patterns, five with a connector.
- Applies: with `app.WebApp`. `ReservedPaths` answers without one too, so the client design's development proxy reads one list.
- Tests: V4, V11, S19.
- Sources: app/router.go:233-239 (the `404` and `405` handlers).

**Caller resolution** (in pkg/auth, `SessionMiddleware`)
- Is: the auth slot's steps for a request that is not public, in an app with an entry. The connector's route keeps `Middleware()` ("Fit with existing features").
- Inputs: the `Authorization` header, the `__Host-session` cookie, `Sec-Fetch-Site`.
- Does:
  1. An `Authorization` header is present, even an empty one: any cookie is ignored. `bearerToken` reads it as today (pkg/auth/middleware.go:61-72). A value of the **App session token**'s form, with phone sign-in on, goes to the lookup with kind `app`. Any other value goes to `Verify` and its answers, unchanged (S8, N7, N9).
  2. No `Authorization` header, web sessions on, and exactly one `__Host-session` cookie: `Sec-Fetch-Site` must be `same-origin`, whatever the method; then its value goes to the lookup with kind `web` (S5).
  3. Otherwise: today's `401`, detail `authentication required` (pkg/auth/middleware.go:39) (S5, S16).
  - The lookup:
    1. The value must decode as unpadded base64url to exactly 32 bytes; else `401` with no query (S5).
    2. It takes a slot of **The session limit**, held to its last statement (S17).
    3. `First(&row, "id_hash = ?", sha256(bytes))`. `ErrNotFound`, or a row of the other kind: `401` (S9).
    4. `now >= row.ExpiresAt`: `Delete(&Session{}, "id_hash = ?", hash)`, its error logged and ignored, then `401` (S6).
    5. `now - row.LastSeenAt >= ` the touch interval: `Update(&Session{}, {"last_seen_at": now, "expires_at": min(row.CreatedAt + absolute, now + idle)}, "id_hash = ? AND last_seen_at <= ?", hash, now - <touch interval>)`. Whatever it returns, the request goes on: 0 rows means another request touched the row or the session just ended; an error is logged as `auth: session touch failed` (S7).
    6. The request goes on with `Identity{Subject}` in the context (`FromContext`, pkg/auth/middleware.go:17-21), an unexported value holding the row's hash, kind and email, and `Cache-Control: no-store` set on the answer before the handler runs; a handler may replace it (S5, S10).
- Fails:
  - `401`, detail `invalid token`, with today's `WWW-Authenticate` (pkg/auth/middleware.go:48, :56-59): the lookup's refusals. On the cookie path the answer clears **The session cookie** (S6, S9).
  - `403`, detail `cross-site request refused`: step 2's header is missing or not `same-origin`. No query; the cookie is kept (S5).
  - `503` `apierror.Unavailable`, detail `sign-in check unavailable`: `First` returned another error, logged as `auth: session lookup failed` with the error's kind only. Nothing is cleared; nothing is retried (S17).
  - `503`, detail `sign-in check busy`: no slot (S17).
- Bounds: one primary-key read per request; at most one row change per session per touch interval, though each request in flight when the interval lapses sends the statement ("Scaling"); no query for a value of the wrong shape.
- Applies: every non-public route but the connector's, websocket handshakes included. Whether every browser sends `Sec-Fetch-Site` on a websocket handshake is not verified; a client that opens one from the web app checks it in its own design.
- Tests: S5-S10, S16, S17, S22, N7, N9.
- Sources: the lines cited above; the probe: the conditional update changed 1 row, then 0; of 16 concurrent ones, 1 changed the row. Script cannot set a header whose name starts `Sec-`: it is a forbidden request header (https://raw.githubusercontent.com/mdn/content/main/files/en-us/glossary/forbidden_request_header/index.md, the source of MDN's "Forbidden request header" page, read 2026-12-25; the Fetch standard it summarises is not reachable from this session). Browsers send `Sec-Fetch-Site` from Chrome 76 (2019-07-30), Firefox 90 (2021-07-13) and Safari 16.4 (2023-03-27) (`http.headers.Sec-Fetch-Site` and the release dates in https://registry.npmjs.org/@mdn/browser-compat-data/-/browser-compat-data-8.1.14.tgz, read 2026-12-25).

**The session limit** (in pkg/auth)
- Is: at most 32 of this design's requests inside Postgres at once, per instance: a counter under a mutex, or a buffered channel.
- Inputs: None, because it counts requests.
- Does: every `postgres.Service` call this design makes on a request path runs holding one slot: a lookup, a session start with its trim and sweep, a handoff insert, a redemption, a sign-out's deletes. A request holds at most one slot at a time and never waits for one (S17).
- Fails: no slot. A lookup answers `503` `sign-in check busy`; each other use fails as its element says. Logged as `auth: session limit full`. No query (S17).
- Bounds: 32, a chosen figure. At 10 signed-in requests a second ("Scaling") it fills only when a lookup takes over 32 / 10 = 3.2 s; at 100, over 0.32 s. Whatever Postgres does, these routes hold at most 32 of its connections.
- Applies: with either new entry. A connector token's check takes no slot: it makes no query.
- Tests: S17.
- Sources: pkg/postgres/service.go:15-26 (no method takes a context, so a query has no deadline of its own); pkg/postgres/service.go:127-142 (`connect` sets no pool limit).

**Lifetimes** (constants in pkg/auth, not config)

| Constant | Web | App | Working | Used by | Tests |
|---|---|---|---|---|---|
| Idle expiry | 7 days | 30 days | Web: a planning sitting each week stays signed in. App: a phone opened once a month in trip season stays signed in. Counted from the last touch, so up to one touch interval early. | **Caller resolution** 5, **Start a session** | S6, N7 |
| Absolute expiry | 30 days | 90 days | Bounds a stolen session; 90 days covers a trip planned three months ahead. | the same, and **The session cookie**'s `Max-Age` | S6, N7 |
| Touch interval | 1 hour | 1 hour | Caps row changes at one per session an hour. | **Caller resolution** 5 | S7 |
| Session cap | 20 per subject, both kinds together | | A person with a laptop, a phone and a few browsers stays under it. | **Start a session** | S13 |
| Handoff lifetime | | 60 s | The phone redeems within a second of the redirect; 60 s leaves room for a slow one. | **`GET /auth/app/callback`**, **`POST /auth/app/token`** | N5 |
| App state lifetime | | 10 minutes | The flow cookie's lifetime (pkg/auth/webcookie.go:15), so both flows give a person the same time at Google. | **App sign-in state** | N4 |
| Sweep interval | 1 hour | | Cleanup is housekeeping, since an expired row is refused at use; hourly keeps it to two statements an hour. | **Sweep** | S18 |

Inputs, Fails, Bounds and Sources: None, because they are constants chosen here; each is its own bound. Applies: with either new entry.

**Start a session** (in pkg/auth, unexported, shared by web and phone)
- Is: `startSession(subject, email, kind string) (id []byte, row Session, err error)`.
- Inputs: `subject`, 1-255 bytes (the column's width); `email`, 0-320 bytes (**Account email**); `kind`, `web` or `app`.
- Does, holding one slot of **The session limit**, its caller's when the caller already holds one:
  1. Makes 32 random bytes and inserts a `Session`: `IDHash` their SHA-256, `CreatedAt` = `LastSeenAt` = now, `ExpiresAt` = now + the kind's idle expiry (S3, N3).
  2. Trims: `Delete(&Session{}, "subject = ? AND id_hash NOT IN (SELECT id_hash FROM auth_sessions WHERE subject = ? ORDER BY last_seen_at DESC, id_hash LIMIT ?)", subject, subject, cap)`, `cap` being the session cap (**Lifetimes**) (S13).
  3. Runs **Sweep** when it is due (S18).
- Fails: a `subject` out of range, no slot, or an insert error returns an error before anything is kept; the caller maps it (S4, N4). A trim or sweep error is logged (`auth: session trim failed`, `auth: sweep failed`) and the start succeeds (S13, S18). None is retried.
- Bounds: three statements, or five with a sweep. Insert-then-trim converges: each trim runs after its own insert, so the last trim to start sees every committed row, and once the starts in flight finish a subject holds at most the session cap. A trim keeps the newest by `last_seen_at`; a new row loses only to a full cap of rows as new, which takes one start more than the cap for one subject in one instant, and that person signs in again.
- Applies: every completed sign-in of a client.
- Tests: S3, S4, S13, S18, N3, N4.
- Sources: the probe: the trim left 19 of 22 rows with `LIMIT 19`, and 16 concurrent insert-then-trim starts over 20 rows left 20.

**Sweep** (in pkg/auth)
- Is: removal of expired rows, run inside a sign-in's request, never by a timer: the host (delegated: one Render free instance) stops an idle process, so a timer cannot be relied on.
- Inputs: the clock, and the instance's last sweep time, held under a mutex and zero at start.
- Does: when now - last sweep >= the sweep interval, it records now, then runs `Delete(&Session{}, "expires_at <= ?", now)` and `Delete(&Handoff{}, "expires_at <= ?", now)` (S18). The first sign-in after a start always sweeps.
- Fails: an error is logged as `auth: sweep failed` and the sign-in goes on; the next due sign-in runs it again (S18).
- Bounds: two statements an hour per instance at most, each an index range scan (`idx_auth_sessions_expires_at`, `idx_auth_handoffs_expires_at`). Rows are made only by sign-ins and every due sign-in sweeps, so no row outlives its expiry by more than the gap to the next sign-in an hour or more after the last sweep; an expired row is refused at use whether or not it was swept (**Caller resolution** 4, **`POST /auth/app/token`** 2).
- Applies: **Start a session** step 3 and **`GET /auth/app/callback`** step 6.
- Tests: S18.
- Sources: the probe's plan for the first statement: `Index Scan using idx_auth_sessions_expires_at`. Render stops a free instance after 15 minutes without inbound traffic: https://render.com/docs/free, as a search summary read 2026-12-25, not verified, because the host is not reachable from this session; reading the page verifies it. Any idle stop defeats a timer, so nothing here depends on the figure.

**`GET /auth/web/start`** (in pkg/auth, `WebRoutes.Start`)
- Is: the web app's sign-in start. The client's sign-in screen, at the fixed address `/signin`, links to it.
- Inputs: the query `return`: exactly one value of 1-512 bytes that passes `safeReturnPath` (pkg/auth/webcallback.go:314-334); anything else becomes `/`. The four fetch-metadata headers of `isClick` (pkg/auth/websignin.go:101-107).
- Does: runs `BeginWebSignIn`'s steps with the return path as data and flow cookie layout version 2, and answers its `302` to WorkOS (S1).
- Fails: not a same-origin click: `303` to `/signin?error=restart&return=<return, percent-encoded>`, no cookie (S2).
- Bounds: no outbound call, no storage; 512 bytes is under the flow's 1,024-byte data limit (pkg/auth/webcookie.go:16).
- Applies: with `app.WebApp`. A live session is not looked for: the screen shows only to a signed-out visitor, and a second sign-in starts a second session.
- Tests: S1, S2.
- Sources: pkg/auth/websignin.go:46-97.

**The web callback with web sessions on** (in pkg/auth, `WebCallback`, changed)
- Is: what `GET /auth/web/callback` does once `EnableWebSessions` was called. The flow cookie's version byte names the flow: 1, a page's (`BeginWebSignIn`, written as today); 2, the web app's (**`GET /auth/web/start`**), the same layout after the byte.
- Inputs: as today, and the result, which is nil when the app has no `app.WebSignIn` entry; `BeginWebSignIn` then returns `ErrWebSignInOff`.
- Does:
  - Version 2: today's steps through the exchange; then **Account email**, **Start a session** (kind `web`), **The session cookie** on a `303` to the return path. The app's result is not called (S3).
  - Version 1 with a result: today's steps; after `SignedIn` returns a path with no error, **Start a session** and the cookie on its `303` (S14).
  - A cookie present on the request is never read as a session, and every session id is made after the exchange (S20).
- Fails:
  - Version 2: each of today's outcomes, a `user.id` over 255 bytes and a failed start map to `expired`, `denied` or `unavailable` (pkg/auth/websignin.go:27-31) and answer `303` to `/signin?error=<reason>&return=<return, percent-encoded>` with no session cookie (S4).
  - Version 1, `SignedIn` failed: no session; today's `Failed` path (S14). The start failed after `SignedIn` ran: logged as `auth: session not started`; the `303` still goes to `SignedIn`'s path, with no cookie, since the page's action happened (S14).
  - A cookie that cannot be opened: today's `Failed(expired, "")` with a result; `303` to `/signin?error=expired` without one, as for version 1 without one (S4).
  - A replayed callback finds its code used at WorkOS and ends `expired`; no second session (S21).
- Bounds: one session per successful exchange; the exchange limit as today.
- Applies: with `app.WebApp`. Without it the callback is today's, and version 2 ends as an old version does (pkg/auth/webcookie.go:77-79) (S16).
- Tests: S3, S4, S14, S16, S20, S21.
- Sources: pkg/auth/webcallback.go:95-137 (the callback's order), :254-285 (`signedIn`, `failed`).

**Shared sign-in** (in pkg/auth, `BeginWebSignIn`, changed; owner, 2026-12-03)
- Is: a live web session signs a page in without Google. The other direction is the callback's version 1 above.
- Inputs: the page's request, with its `__Host-session` cookie, and `data`.
- Does, after `BeginWebSignIn`'s three refusals, with web sessions on and exactly one `__Host-session` cookie: runs **Caller resolution**'s lookup for kind `web`. A valid session: calls `SignedIn(ctx, Identity{Subject}, data)` under the callback's deadline for it (pkg/auth/webcallback.go:34-40) and answers `303` to its path with `Referrer-Policy: no-referrer`; no flow cookie, no WorkOS call. `SignedIn`'s error, deadline or panic is handled as the callback handles one: `Failed(unavailable, data)` (S15).
- Fails: any other lookup outcome, a `503` included: `BeginWebSignIn` goes to Google as today (S15). It returns no new error.
- Bounds: one lookup per page sign-in start. The request is the same-origin click `ErrCrossSite` already requires (pkg/auth/websignin.go:52-58), so another site cannot set it off.
- Applies: with `app.WebApp`. After sign-out a page's sign-in goes to Google again: a page keeps no session of its own.
- Tests: S15.
- Sources: pkg/auth/websignin.go:46-58; `SignedIn` already has to be safe to run twice for one subject (docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md, "At most once").

**The session cookie** (in pkg/auth)
- Is: `__Host-session=<value>; Path=/; Max-Age=<seconds>; HttpOnly; Secure; SameSite=Strict`. The value is the 32-byte session id as unpadded base64url, ⌈32 × 4 / 3⌉ = 43 characters. `Max-Age` is the web absolute expiry (**Lifetimes**) in seconds. Clearing it sends the same attributes with an empty value and `Max-Age=0`.
- Inputs: None, because the server makes the value.
- Does: set only on a callback's `303` (S3, S14); cleared on sign-out, sign-out everywhere, and a `401` on the cookie path (S6, S11, S12).
- Fails: a browser that refuses it stays signed out; L1 shows a real browser keep it.
- Bounds: 43 characters. The first load after WorkOS's cross-site redirect arrives without it under `Strict`; `index.html` is public, and the app's own requests then carry it (V5).
- Applies: web sessions.
- Tests: S3, S6, S11, S12, S14, V5, L1.
- Sources: `Secure` cookies on `http://localhost` work in Chrome and Firefox and not in Safari, per the pages design's "Local development"; not re-checked here.

**Account email** (in pkg/auth; owner, 2026-12-03)
- Is: the email of the Google account behind a session, so the client can show which account is signed in. Nothing else about the person is kept.
- Inputs: `user.email` in the exchange's answer, beside `user.id`.
- Does: kept when it is a JSON string of 1-320 bytes; anything else is kept as the empty string, logged as `auth: sign-in answer has no usable email`, and the sign-in goes on (S4). Stored on the session row and, for a phone flow, on the handoff; answered only to the person themself (S10, N3).
- Fails: None of its own: an unusable email never ends a sign-in.
- Bounds: 320 bytes, a chosen column width. That it matches RFC 5321 §4.5.3.1's 64 + 1 + 255 is not verified: the RFC's host is not reachable from this session; reading that section verifies it.
- Applies: with either new entry. With neither, no email is read (S16).
- Tests: S4, S10, S16, N3.
- Sources: the authenticate answer carries `user`, the user object (https://workos.com/openapi.json, read 2026-12-25). That the object's `email` is the Google account's address in a `provider=GoogleOAuth` flow is not verified; L1 shows it.

**`GET /auth/session`** (in pkg/auth, `Session`)
- Is: who is signed in.
- Inputs: None, because the caller comes from the auth slot.
- Does: `200`, `Content-Type: application/json`, `Cache-Control: no-store`, body `{"subject":"<Subject>","email":"<email>"}`; a connector-token caller gets `email` empty (S10).
- Fails: the auth slot's answers (**Caller resolution**) (S10).
- Bounds: the lookup's cost.
- Applies: with either new entry.
- Tests: S10.
- Sources: None, because it is new.

**`POST /auth/signout`** and **`POST /auth/signout-all`** (in pkg/auth, `SignOut`, `SignOutAll`)
- Is: end the caller's session; end every session of the caller's subject, on every device.
- Inputs: None; a body is not read.
- Does, holding one slot: sign-out runs `Delete(&Session{}, "id_hash = ?", hash)`; sign-out everywhere runs `Delete(&Session{}, "subject = ?", subject)`, then `Delete(&Handoff{}, "subject = ?", subject)`. Each answers `204` and, on the cookie path, clears the cookie (S11, S12, N10).
- Fails: a connector-token caller: `403`, detail `sign-out needs a session` (S11). A Postgres error or no slot: `503` `apierror.Unavailable`, detail `sign-out unavailable`, cookie kept; a repeat is harmless (S11, S12).
- Bounds: sign-out, one row by primary key. Sign-out everywhere, at most the session cap plus starts in flight, by `auth_sessions_subject_seen`, and the handoff delete, whose cost "Scaling" states ("Reads").
- Applies: with either new entry. A cross-site form cannot reach them: **Caller resolution** 2.
- Tests: S11, S12, N10.
- Sources: pkg/postgres/service.go:61-64 (`Delete`).

**App session token** (in pkg/auth)
- Is: `sgs1_` followed by the session id as 43 unpadded base64url characters, 5 + 43 = 48 characters, sent as `Authorization: Bearer <token>`.
- Inputs: None, because the server makes the value.
- Does: issued once, in **`POST /auth/app/token`**'s answer (N3). The prefix and length let **Caller resolution** tell it from a connector token without parsing.
- Fails: a `sgs1_` value of another length, or any `sgs1_` value in an app without `app.AppSignIn`, goes to `Verify` and gets today's `401` with no query (N7, N9).
- Bounds: 48 characters, under `bearerToken`'s 8,192 (pkg/auth/middleware.go:13).
- Applies: phone sessions.
- Tests: N3, N7, N9.
- Sources: None, because it is new.

**`GET /auth/app/start`** (in pkg/auth, `AppRoutes.Start`)
- Is: the phone's sign-in start, opened in the system sign-in sheet (`WebBrowser.openAuthSessionAsync`).
- Inputs: the query `challenge`, exactly one value of 43 characters of `[A-Za-z0-9_-]`: the app's S256 PKCE challenge, the form `BeginWebSignIn` makes its own in (pkg/auth/websignin.go:60-83). The `Sec-Fetch-Site` header: absent or `none`.
- Does:
  1. Checks `Sec-Fetch-Site`, then `challenge` (N2).
  2. Makes the server's own 32-byte verifier and S256 challenge, and seals the **App sign-in state** (N1).
  3. Answers `302`, with `Referrer-Policy: no-referrer` and no cookie, to `<auth_workos_base_url>/user_management/authorize` with `response_type=code`, `client_id`, `redirect_uri` = `auth_resource`'s origin + `/auth/app/callback`, `state`, the server's `code_challenge`, `code_challenge_method=S256` and `provider=GoogleOAuth` (N1). It logs `auth: app sign-in started` with `sec_fetch_site` as `none` or `absent`.
- Fails: `Sec-Fetch-Site` present and not `none`: `403`, detail `cross-site request refused`, nothing sealed, no redirect (N2). A missing, repeated or malformed `challenge`: `303` to `<auth_app_redirect_uri>?error=invalid_request` (N2).
- Bounds: no outbound call, no storage.
- Applies: with `app.AppSignIn`.
- Tests: N1, N2, D2.
- Sources: `provider=GoogleOAuth` goes straight to Google (https://workos.com/docs/reference/authkit/authentication/get-authorization-url, read 2026-12-25). What the sheet's first load sends as `Sec-Fetch-Site` is not verified; D2 settles it (**The phone's return address**).

**App sign-in state** (in pkg/auth)
- Is: the phone flow's data, carried in WorkOS's `state` instead of a cookie: a version byte `1`; the expiry, the app state lifetime after the start, as 8 bytes of Unix seconds; the server's 32-byte verifier; the app's 43-byte challenge. 1 + 8 + 32 + 43 = 84 bytes.
- Inputs: None, because the server builds it.
- Does: sealed as the flow cookie is (`sealBytes`, pkg/auth/webcookie.go:53-60: AES-256-GCM, a fresh 12-byte nonce, unpadded base64url), with its own key, HKDF-SHA256 of `auth_web_secret` with the info string `simplegoapp auth app sign-in v1`, and the associated data `app-state` (N1).
- Fails: see **`GET /auth/app/callback`** step 1. A flow cookie's value does not open as a state, nor a state as a flow cookie: the keys and associated data differ (S21).
- Bounds: sealed, 12 + 84 + 16 = 112 bytes; encoded, ⌈112 × 4 / 3⌉ = 150 characters. WorkOS's limit on `state` is not verified; D1 shows a 150-character state come back. If it does not, the state moves to a row keyed by a 43-character id, in a revision of this design.
- Applies: phone flows.
- Tests: N1, N4, S21, D1.
- Sources: pkg/auth/config.go:15-20 and :134 (the flow cookie's key and info string).

**`GET /auth/app/callback`** (in pkg/auth, `AppRoutes.Callback`)
- Is: WorkOS's redirect target for phone flows.
- Inputs: the query `state` (exactly one value, at most 512 bytes), `code` (exactly one value, 1-512 bytes, as pkg/auth/webcallback.go:21) and `error`.
- Does, in order:
  1. Opens `state`; missing, repeated, too long, unopenable, another version or past its expiry is `expired`. The log line names which (N4).
  2. `error` is set: `denied`, logged as the web callback logs it (pkg/auth/webcallback.go:153-163) (N4).
  3. `code` missing or out of bounds: `expired`, with no WorkOS call (N4).
  4. The exchange, with the server's verifier, through the web callback's `exchange` and its limit (pkg/auth/webcallback.go:189-236): no slot is `unavailable`; a `4xx` is `expired`; any other failure is `unavailable` (N4).
  5. A `user.id` over 255 bytes is `unavailable`. Otherwise it makes a 32-byte code and, holding one slot, inserts a `Handoff`: `CodeHash` its SHA-256, the subject, the **Account email**, the app's challenge, `ExpiresAt` = now + the handoff lifetime. No slot or an insert error is `unavailable` (N3, N4).
  6. Runs **Sweep** when due, in step 5's slot, then answers `303` to `<auth_app_redirect_uri>?code=<the code as 43 unpadded base64url characters>` (N3).
- Fails: every failure is `303` to `<auth_app_redirect_uri>?error=<reason>` (N4). Every answer carries `Referrer-Policy: no-referrer` and `Cache-Control: no-store`.
- Bounds: one WorkOS call, under the exchange limit and its 5 s deadline; one insert. `state`'s 512 bytes is `code`'s bound (pkg/auth/webcallback.go:21) reused: a state this server made is 150 characters (**App sign-in state**), so no valid one is refused.
- Applies: with `app.AppSignIn`.
- Tests: N3, N4.
- Sources: the lines cited above.

**`POST /auth/app/token`** (in pkg/auth, `AppRoutes.Token`)
- Is: the phone redeems a handoff code for a session token.
- Inputs: `Content-Type: application/json` (a `charset` parameter is allowed; a missing header is refused). A JSON object of at most 1,024 bytes with exactly `code`, 43 characters of `[A-Za-z0-9_-]`, and `verifier`, 43-128 characters of `[A-Za-z0-9._~-]`.
- Does, holding one slot:
  1. `DeleteReturning(&rows, "code_hash = ?", sha256(code))`: the code is spent whatever follows (N5).
  2. No row, or `now >= ExpiresAt`: refused (N5).
  3. Unpadded base64url of SHA-256(`verifier`) must equal the row's `Challenge`, compared in constant time; else refused (N5).
  4. **Start a session** (kind `app`) with the handoff's subject and email (N3).
  5. `200`, `Cache-Control: no-store`, body `{"token":"<App session token>","subject":"<id>","email":"<email>","expiresAt":"<CreatedAt + the app absolute expiry, RFC 3339, UTC>"}` (N3).
- Fails: `413` `apierror.TooLarge`: a body over 1,024 bytes. `415` `apierror.UnsupportedMedia`: another or no media type. `400` `apierror.Invalid`, detail `malformed body`: a body that does not parse, trailing data, an unknown field, or a field of the wrong type or bounds (N6). `400`, detail `code is invalid or used`: steps 2 and 3; one wrong attempt spends the code (N5). `503` `apierror.Unavailable`, detail `sign-in unavailable`: a Postgres error or no slot (N5).
- Bounds: one delete, then the start. The largest valid body without whitespace is `{"code":"…","verifier":"…"}`, 9 + 43 + 14 + 128 + 2 = 196 bytes, so the 1,024-byte cap leaves five times that for an encoder's whitespace. No guessing risk: a code is 256 random bits, used once, bound to a verifier only the starting app holds.
- Applies: with `app.AppSignIn`.
- Tests: N3, N5, N6.
- Sources: pkg/http/apierror/apierror.go:19-42 (the constructors). The verifier's alphabet and 43-128 length are RFC 7636 §4.1's as the draft cites it; not verified, the RFC's host is not reachable from this session; they are this route's own input bounds either way. The probe: `DeleteReturning` filled the slice and returned 1, and of 16 concurrent redemptions 1 got the row.

**The phone's return address** (config key `auth_app_redirect_uri`, "Infrastructure and dependencies")
- Is: the one address the phone flow returns to, configured and matched exactly: the server sends a browser nowhere else (**`GET /auth/app/start`**, **`GET /auth/app/callback`**), and takes no return address from a request.
- Inputs: the config value. For an app run in App Store Expo Go (delegated) it is an `exp://` address, the scheme Expo Go's own sign-in addresses use; the app passes the same string to `openAuthSessionAsync` as its second argument.
- Does: the sheet completes when a redirect's scheme matches the scheme of the address the app gave it, and hands the whole address back to the app, so the address is never loaded and need not be routable (D1).
- Fails: decided before any deploy by two one-time checks on an iPhone running the app in App Store Expo Go against a deployed server on WorkOS staging:
  - D1, the return leg: after Google, the sheet closes by itself and `openAuthSessionAsync` resolves `{type: "success", url}` with `url` starting `<auth_app_redirect_uri>?code=`, and **`POST /auth/app/token`** then answers `200`. If no `exp://` address completes the sheet: the app does not register `app.AppSignIn`, the phone uses the web app in its browser (delegated: the fallback that always works), and the return leg comes back in a revision of this design. No other route changes.
  - D2, the start's header: the `auth: app sign-in started` line of D1's run shows `sec_fetch_site` `none` or `absent`. If the start instead answered `403`, the header check is removed in a one-line follow-up PR that cites this element; "Security" shows the check is depth, not the barrier.
- Bounds: 200 bytes ("Infrastructure and dependencies").
- Applies: with `app.AppSignIn`.
- Tests: N1-N4 at the HTTP level; D1, D2.
- Sources: on iOS `openAuthSessionAsync` makes an `ASWebAuthenticationSession` whose `callbackURLScheme` is the scheme of its redirect argument, and returns the callback address to JavaScript: read from source 2026-12-25 (ios/WebAuthSession.swift:33-63 in https://registry.npmjs.org/expo-web-browser/-/expo-web-browser-58.1.0.tgz), not run on a device; D1 is that run. In Expo Go `makeRedirectUri` returns an `exp://` address (src/AuthSession.ts:57-76 in https://registry.npmjs.org/expo-auth-session/-/expo-auth-session-58.0.21.tgz, read 2026-12-25). Expo's guide is reported to say Expo Go cannot be used for OAuth because an app cannot set its own scheme there (https://docs.expo.dev/guides/authentication/, a search summary, not verified); this design asks Expo Go for no scheme of the app's own, and D1 decides.

**`app.WebApp`** (in app/router.go; served by `webapp.New`, pkg/webapp)
- Is: `app.WebApp(dist func() fs.FS)`, a routes entry that serves the Expo web export and turns web sessions on.
- Inputs: `dist` returns the directory `npx expo export --platform web` wrote. `NewApp` calls it once, when it mounts routes, after the config is loaded (app/app.go:61-64), so a directory named in the app's config applies (V10). `production` is `ENV=PRODUCTION`, read as app/config.go:12 reads it.
- Does:
  1. At startup, reads every regular file of `dist` into memory by `fs.WalkDir`; a symlink is not a regular file and is skipped (V7). For each file it keeps the bytes, a content type and an `ETag`, the first 32 hex characters of the bytes' SHA-256 in quotes. For each `<script>` element of `index.html` with no `src`, parsed with `golang.org/x/net/html`, it keeps the SHA-256 of the element's text (V1).
  2. For a request (**Routes**), the path with its leading `/` removed:
     - names a file: that file (V2);
     - names none and its last segment holds a `.`: the router's `404` problem, so a stale asset never gets HTML (V3);
     - otherwise: `index.html`, `200`, the single-page fallback (V3).
  3. Writes with `http.ServeContent` from a `bytes.Reader` over the kept bytes, so no request copies a file and `If-None-Match` gets `304` (V1, V9). `Handler()` sends these requests past `TimeoutMW` and `Buffered` (app/app.go:187-201), which would copy each answer (V9).
  4. Headers on every answer (V1): `Content-Security-Policy: default-src 'self'; script-src 'self' <'sha256-…' per inline script>; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `Cache-Control: no-cache`, and the file's `ETag`.
  5. Content types come from a table in the package, never the system's: `html` `text/html; charset=utf-8`, `js` `text/javascript; charset=utf-8`, `css` `text/css; charset=utf-8`, `json` and `map` `application/json`, `txt` `text/plain; charset=utf-8`, `svg` `image/svg+xml`, `png` `image/png`, `jpg` and `jpeg` `image/jpeg`, `gif` `image/gif`, `webp` `image/webp`, `ico` `image/x-icon`, `woff` `font/woff`, `woff2` `font/woff2`, `ttf` `font/ttf`, `otf` `font/otf`, `wasm` `application/wasm`; anything else `application/octet-stream` (V2).
- Fails:
  - In production, a `dist` without `index.html` panics: `app.WebApp: index.html missing from the web export` (V6).
  - Elsewhere it logs `app.WebApp: no web export` once, and a request that would get `index.html` gets `503` `apierror.Unavailable`, detail `web app not built` (V6).
  - An export over 64 MiB or 10,000 files panics, naming the bound (V7).
  - A path that leaves `dist` names no file: an unclean path is answered `404` before the router (app/app.go:243-251), and files are found by exact key among those read at startup (V8).
- Bounds: 64 MiB and 10,000 files, held for the life of the process. Both are chosen caps that stop a wrong `dist` at startup, not measurements of an export, whose real size is the client design's to measure ("Scaling", "Memory"). 64 MiB is the largest power of two under a fifth of the memory limit that bullet names, 400 / 5 = 80 MiB. 10,000 files caps what the byte count leaves out, each file's record: a path key, a 34-character `ETag`, a content type and a slice header, about 200 bytes by estimate, so 10,000 × 200 = 2 MB at most, 3% of 64 MiB. No per-request copy. An answer must be written within the server's 15 s `WriteTimeout` (app/app.go:257).
- Applies: one entry per app. The answers are public and read no cookie (V5).
- Tests: V1-V10.
- Sources: `web.output: "single"` writes one `index.html` (`build/ExpoConfig.d.ts:652-654` in @expo/config-types 58.0.3, read 2026-12-25). That `npx expo export --platform web` writes `dist/`, that every route falls back to `index.html`, whether `index.html` holds inline scripts, and whether react-native-web needs `'unsafe-inline'` for styles are not verified (docs.expo.dev search summaries); the hashes cover inline scripts either way, and the client design's browser test fails on any policy violation.

**`app.AppSignIn()`** (in app/router.go)
- Is: a routes entry that mounts the three `/auth/app/` routes and the session routes, and turns phone sessions on.
- Inputs: None, because it takes no arguments.
- Does: calls `EnableAppSignIn(budget)` and mounts its handlers (**Routes**) (N3).
- Fails: **Registration mistakes** (N8).
- Bounds: one entry per app.
- Applies: an app with a phone client.
- Tests: N3, N8.
- Sources: None, because it is new.

**Registration mistakes** (in app/router.go and app/app.go)
- Is: startup panics, checked where `mountPages` checks today (app/router.go:556-563), before migrations:

| Mistake | Message |
|---|---|
| `auth_client_id` set with none of `app.WebSignIn`, `app.WebApp` and `app.AppSignIn` (changed: today the check looks for `app.WebSignIn` alone, app/router.go:561-562) | `auth_client_id is set but the routes have no app.WebSignIn entry`, today's text |
| Either entry with no `auth.Service` | `app.WebApp requires auth.NewService in the service list` (or `app.AppSignIn …`) |
| Either entry with `auth_client_id` empty | `app.WebApp requires auth_client_id: web sign-in is off` (or `app.AppSignIn …`) |
| `app.AppSignIn` with `auth_app_redirect_uri` empty | `app.AppSignIn requires auth_app_redirect_uri` |
| A second entry of one kind | `app.WebApp is registered twice` (or `app.AppSignIn …`) |
| A nil `dist`, or one that returns nil | `app.WebApp needs a dist function that returns a file system` |
| Either entry without `&auth.Session{}` in `models` | `app.WebApp requires &auth.Session{} in the models` (or `app.AppSignIn …`) |
| `app.AppSignIn` without `&auth.Handoff{}` in `models` | `app.AppSignIn requires &auth.Handoff{} in the models` |
| With `app.WebApp`, a route that answers `GET /signin` | `/signin is the web app's sign-in screen and is already answered by a route` |
| A route that answers one of **Routes**' paths | `<path> is already answered by a route on the router` (the wording at app/router.go:636) |

- Inputs: the routes, services and models `main.go` passes to `NewApp`.
- Does: each mistake panics at startup; the route clashes are probed as the callback's is today (app/router.go:633-638) (S19, N8). Under the changed first row, an app with `auth_client_id` set and only `app.WebApp`, or only `app.AppSignIn`, starts (S19, N8).
- Fails: None beyond the panics.
- Bounds: None, because the checks run once.
- Applies: an app with either entry.
- Tests: S19, N8.
- Sources: app/router.go:556-563, :630-638.

**`postgres.Service` additions** (in pkg/postgres/service.go)
- Is: `Update` runs `db.Model(model).Where(conds...).Updates(values)` and returns `RowsAffected`. `DeleteReturning` runs `db.Clauses(clause.Returning{}).Where(conds...).Delete(rows)`, fills `rows`, a pointer to a slice, with the deleted rows and returns their count.
- Inputs: `conds` as `Delete` takes them. `values`: column names to values; an empty map changes nothing and returns 0.
- Does: one statement each, written to the approved contract of docs/superpowers/specs/2026-12-24-postgres-errors-and-conditions-design.md: `checkConds` runs first, and every error is `wrap`ped (Q1, Q2).
- Fails: a condition `checkConds` refuses returns its error with no statement. No condition at all is gorm's own refusal, `WHERE conditions required`, returned wrapped, with no row changed (Q1, Q2). A database error is returned wrapped. None is retried.
- Bounds: one statement.
- Applies: any caller; pkg/auth is the first. Both need that design's build merged first ("Delivery").
- Tests: Q1, Q2.
- Sources: pkg/postgres/service.go:15-26, :61-64; the probe: both ran as described on gorm v1.31.2, and both refused a call with no condition.

## Data model and migrations

Two new tables, made by AutoMigrate from model types that live in pkg/auth and that the app registers in `main.go`'s `models` (**The rule lines**; **Registration mistakes**).

```go
type Session struct {
    IDHash     []byte    `gorm:"primaryKey;type:bytea"`
    Subject    string    `gorm:"type:varchar(255);not null;index:auth_sessions_subject_seen,priority:1"`
    Kind       string    `gorm:"type:varchar(8);not null"`
    Email      string    `gorm:"type:varchar(320);not null;default:''"`
    CreatedAt  time.Time `gorm:"not null"`
    LastSeenAt time.Time `gorm:"not null;index:auth_sessions_subject_seen,priority:2"`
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
```

| Element | Is | Inputs | Does | Fails | Bounds | Applies | Tests | Sources |
|---|---|---|---|---|---|---|---|---|
| `auth.Session` (in pkg/auth; table `auth_sessions`) | The struct above: one row per live session, of either kind. | Its rows are written only by **Start a session** (insert, trim), **Caller resolution** 4 and 5 (delete, touch), the sign-out routes and **Sweep** (delete); each column's range is in those elements' Inputs. | AutoMigrate makes the table and the indexes listed below (Q3). | None, because a type runs nothing; a model missing from `models` is **Registration mistakes**' (S19). | A row's width: "Scaling", "Rows". | With either new entry; ships in §1. | Q3, S19 | The probe's AutoMigrate, for the index names and column types. |
| `auth.Handoff` (in pkg/auth; table `auth_handoffs`) | The struct above: one row per phone sign-in, from its callback to its redemption. | Its rows are written only by **`GET /auth/app/callback`** 5 (insert), **`POST /auth/app/token`** 1, sign-out everywhere and **Sweep** (delete); each column's range is in those elements' Inputs. | AutoMigrate makes the table and the indexes listed below (Q3). | None, because a type runs nothing; a model missing from `models` is **Registration mistakes**' (N8). | A row's width: "Scaling", "Rows". | With `app.AppSignIn`; ships in §2. | Q3, N8 | The probe's AutoMigrate, for the index names and column types. |

- `auth_sessions.expires_at` is the earlier of the absolute and the idle expiry, rewritten at each touch (**Caller resolution** 5), so one column and one index serve both the validity check and **Sweep**.
- Indexes, as the probe's AutoMigrate made them: `auth_sessions_pkey (id_hash)`, `auth_sessions_subject_seen (subject, last_seen_at)`, `idx_auth_sessions_expires_at (expires_at)`, `auth_handoffs_pkey (code_hash)`, `idx_auth_handoffs_expires_at (expires_at)`; the timestamps are `timestamp with time zone` (Q3).
- Safe for the version still serving: only new tables; a version without this design never reads them.
- Backups: this design adds none. Losing both tables signs everyone out and loses nothing else. A restore from an older copy brings back sessions that were ended since, so whoever restores empties both tables (`TRUNCATE auth_sessions, auth_handoffs`); pkg/auth/CLAUDE.md says so.

## Scaling

- Load. The design point is 10 people (the pages design's figure, docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md:840), each sending at most one signed-in request a second at peak: 10 requests a second; ten times that is 100.
- Hot path. A signed-in request adds one primary-key read. The probe measured 105 µs a read, averaged over 2,000, against 200,000 rows on a local PostgreSQL; the network to a hosted Postgres is extra and not measured here.
- Writes. At most one row change per session per touch interval: 10 people × the session cap (**Lifetimes**) = 200 an hour, 0.056 a second; at ten times, 0.56. A sign-in writes one insert and one trim, plus two sweep statements at most hourly.
- Rows. `auth_sessions`: at most the session cap per subject once starts settle (**Start a session**), so 200 rows for 10 people, 2,000 at ten times. The probe's 200,000 rows took 44,523,520 bytes with indexes, 223 bytes a row, so 2,000 rows are about 0.45 MB; a row's columns hold at most 32 + 255 + 8 + 320 + 24 = 639 bytes. `auth_handoffs`: a row needs a completed Google sign-in, the exchange limit admits 60 a minute, and a due sign-in sweeps hourly, so at most 60 × 60 + 60 = 3,660 rows per instance, about 2.4 MB at 658 bytes a row (32 + 255 + 320 + 43 + 8).
- Reads are bounded: every statement is by primary key, by `subject` under the cap, or a range on an indexed `expires_at`; none uses `Find` without a key. The one statement with no index to serve it is sign-out everywhere's handoff delete: `auth_handoffs` has no subject index, so it scans the table, within the `auth_handoffs` bound above.
- Memory. The export is held once, at most 64 MiB (**`app.WebApp`**): 16% of the 400 MiB `GOMEMLIMIT` the framework's deploy guide sets on a 512 MiB host (docs/BEST_PRACTICES.md:219-227), leaving 336 MiB. The export's real size is the client design's to measure and budget; 64 MiB is what the framework admits before it panics.
- Locks. The session limit's count and the last sweep time each sit under a mutex; nothing else in this design is mutable after startup.
- What breaks first. Postgres latency: lookups queue no further than 32 slots, then signed-in requests get `503` (**The session limit**'s working). Next, a slow reader of a large file: an answer must finish within 15 s, which at 1 Mbit/s is 15 × 125,000 = 1,875,000 bytes; a larger file to a slower reader is cut. The framework does not compress; behind a host's buffering proxy the reader is the proxy. Whether the chosen host's edge buffers and compresses is the hosting design's to state.
- Needed from the server-limits design (owner, Q8), none of which this design waits for: a per-caller rate limit on the public routes in **Routes**, which this design bounds only by input size, the exchange limit and the session limit; the connection and header limits, which reach web app answers although they skip the request buffer; and any change to `WriteTimeout`, which is the web app's only time bound.

## Infrastructure and dependencies

- Services: none new. WorkOS as today: one authorize redirect and one `authenticate` call per sign-in, the same two a page sign-in makes.
- Libraries: `golang.org/x/net v0.57.0` (`html`), already in the build as an indirect dependency (go.mod:129). No other.
- Cost: $0. WorkOS staging is free with no card (https://workos.com/docs/authkit/environments, read 2026-12-25); AuthKit is free to 1,000,000 monthly users (https://workos.com/pricing, read 2026-12-25). `POST /user_management/authenticate` admits 10 a minute per email (https://workos.com/docs/reference/rate-limits, read 2026-12-25), above one person's sign-ins. Switching off: remove the entries.
- CI: the Postgres service runs inside the existing `verify` job on `ubuntu-latest` (.github/workflows/ci.yml:10). That standard runners cost a public repository nothing is not verified here (GitHub's billing page was not read; reading it verifies it); the account's Actions budget is $0 (owner, 2026-12-03), so a run stops, not bills.
- The host: this design's Postgres connections are bounded by **The session limit** and its memory by **`app.WebApp`**'s Bounds. The hosted Postgres's connection ceiling was not read; the hosting design states it against that limit plus the app's own queries.
- One-time owner steps: add `<auth_resource's origin>/auth/app/callback` to the WorkOS dashboard's Redirects, beside the web callback's; a redirect address must match a configured one (https://workos.com/docs/reference/authkit/authentication/get-authorization-url/redirect-uri, read 2026-12-25). Run L1, D1 and D2.
- Secrets: none new. `auth_api_key` and `auth_web_secret` are held in the host's environment and rotated as pkg/auth/CLAUDE.md:193-197 says. Rotating `auth_web_secret` also ends phone sign-ins started within the app state lifetime (**Lifetimes**); sessions outlive it, since a session id is random, not sealed. No sealing key is committed: every test makes its own.

**Config keys**

| Element | Is | Inputs | Does | Fails | Bounds | Applies | Tests | Sources |
|---|---|---|---|---|---|---|---|---|
| `auth_app_redirect_uri` (YAML `auth.app_redirect_uri`; not a secret; no default) | **The phone's return address**. | A string; empty means phone sign-in cannot be registered. | Read once by `NewService`; the two phone redirects use it verbatim. | `NewService` panics, naming the key, unless it parses as a URL whose scheme matches `^[a-z][a-z0-9+.-]{0,31}$` and is none of `http`, `https`, `javascript`, `data`, `file`, `about`, with no query and no fragment, at most 200 bytes (N8). | 200 bytes, a chosen cap, short enough to log whole. | With `app.AppSignIn`; set in the app's `config.yml`, or per host by an `env` tag the app gives the field. | N8 | pkg/auth/config.go:109-139 (how the other sign-in keys are read). |

The export's directory is not a framework key: the app passes `dist` (**`app.WebApp`**).

## Security

- Callers: **Routes** names each route's caller. The connector's route takes only a connector token, as today (S22).
- A cookie request from another site. Two layers, each sufficient: the cookie is `SameSite=Strict`, and every cookie-authenticated request must carry `Sec-Fetch-Site: same-origin`, which script cannot set; a browser too old to send it is refused (**Caller resolution**, Sources, for both). The request's media type is not a layer: a body with no `Content-Type` binds as JSON (pkg/http/codec.go:34-37). `CORS` never sends `Access-Control-Allow-Credentials` (pkg/http/middleware.go:320-339).
- Script. The session cookie is `HttpOnly`; the web app's policy admits only its own files and the inline scripts hashed at startup. The phone's token is never in a URL: it travels once, in **`POST /auth/app/token`**'s body.
- At rest. Session ids and handoff codes are stored as SHA-256 hashes; a copy of the database signs nobody in.
- Session fixation and replay: **The web callback with web sessions on**.
- The handoff. A code is useless without the verifier the starting app kept, is spent by its first redemption attempt, and lives the handoff lifetime (**Lifetimes**). A callback address replayed in another person's browser hands that browser a code bound to the attacker's challenge, which the victim's app never asked for and cannot redeem.
- Another app on the phone (owner, 2026-12-03: named, not closed). An app can open the start with its own challenge in a sign-in sheet; iOS asks the person first: "the operating system shows a modal view telling them which domain the app is authenticating with and asking whether to proceed" (https://developer.apple.com/tutorials/data/documentation/authenticationservices/aswebauthenticationsession.json, the data file behind Apple's `ASWebAuthenticationSession` reference, read 2026-12-25). It is not seen on a device here; D1's run shows whether the prompt appears. A web page cannot do the same from a current browser: its navigation carries `Sec-Fetch-Site: cross-site`, and the start refuses it. Even if it could, the code goes only to the configured address, so the page gains nothing without an app on the phone that receives that address, which is the named risk again. That is why D2's fallback may drop the check.
- Input bounds: each element's Inputs. Nothing a request sends reaches a redirect target, a log line or a problem's detail, except the validated return path in a `Location`.
- Anonymous cost: a value of the wrong shape costs no query; a well-shaped one costs one read under **The session limit**; no anonymous request makes the server call WorkOS without a flow cookie or sealed state this server made, and those calls are under the exchange limit. Per-caller limits are the server-limits design's ("Scaling").
- Caches: every answer to a session caller, and every `/auth/` answer with a body, carries `Cache-Control: no-store`. Web app files carry no personal data.
- Logs: the request log holds the method and path, never the query (pkg/http/middleware.go:126-150), so codes and states in callback queries are not logged. This design's lines are the fixed messages in its elements; none holds a session id, token, code, verifier, state, subject or email (G1).

Personal data:

| Data | Stored | Sent | Logged | Kept |
|---|---|---|---|---|
| Subject (WorkOS `user.id`) | `auth_sessions`, `auth_handoffs` | to the person, in `/auth/session` and the token answer | no | until the session ends or expires; a handoff, the handoff lifetime plus the gap to the next sweep |
| Email | the same two tables | to the person, in the same two answers | no | the same |
| Session id, handoff code | as SHA-256 only | once, in the cookie, the redirect or the token answer | no | the same |

## Failure and rollback

| Failure | What happens | Test |
|---|---|---|
| Postgres down | Signed-in requests get `503` and keep their cookie; sign-ins end `unavailable`; web app files and connector callers are unaffected. | S17, S4, N4, V5 |
| Postgres slow or hung | **The session limit** fills; further signed-in requests get `503` at once. | S17 |
| WorkOS down | Live sessions keep working, since a lookup calls nothing outside; new sign-ins end `unavailable`. | S23 |
| The host stops the idle process, or restarts it | Nothing in memory is needed: expiry is a timestamp read at lookup, the limits start empty, and the first sign-in sweeps. | S6, S18 |
| Insert done, trim or sweep failed | The sign-in succeeds; the next start trims, the next due sign-in sweeps. | S13, S18 |
| A page's `SignedIn` ran, the session start failed | The person lands on the page's path, signed out of the web app; one more click signs them in and does not run the page's action again. | S14 |
| Sign-out everywhere: first delete done, second failed | `503`; a repeat is harmless. | S12 |
| The handoff or token answer is lost on the way | The handoff expires and is swept; a session nobody holds idles out; the person signs in again. | N5 |
| The export is missing | **`app.WebApp`**, Fails. | V6 |

Rollback. Reverting §2 or §1, or an app dropping its entries, leaves both tables in place, unread: AutoMigrate drops nothing. Cookies and tokens already issued are refused as any unknown credential is, and flows in flight end `expired`. R1 is the test: an app with neither entry, over a database that already holds both tables with live rows, answers a request carrying a live session cookie, and one carrying a live `sgs1_` token, exactly as today's tests expect. Rolling forward again finds the rows, still valid until they expire.

## How we'll know it works

Every test below is a Go test that runs in the `verify` job. Phone and browser flows are driven at the HTTP level, with the headers a browser or the sheet would send, against **The fake WorkOS**; there is no macOS runner and no native build. Session tests use a clock the test moves and a real Postgres.

**CI Postgres** (in .github/workflows/ci.yml and pkg/postgres/postgrestest, new)
- Is: a `postgres:16-alpine` service on port 5434 in `verify`, the image and port the package's tests already name (pkg/postgres/service_test.go:21-24), with `REQUIRE_POSTGRES=1` set on the test step; and `postgrestest.New(t testing.TB) postgres.Service`.
- Inputs: `t`; the environment variable.
- Does: `New` creates a database with a random name on `localhost:5434`, returns a `Service` on it, and drops it at cleanup; the caller migrates its own models with `RunMigrations` (Q3, Q4).
- Fails: the port is closed: `t.Skip` with the start command, as today; with `REQUIRE_POSTGRES=1`, `t.Fatal` (Q4).
- Bounds: the probe measured 32 ms to create a database and 56 ms to drop one, so 100 database-backed tests add about 9 s.
- Applies: tests only; pkg/auth's and `app`'s session tests and Q1-Q3 use it.
- Tests: Q3, Q4.
- Sources: .github/workflows/ci.yml:9-21 (`verify` has no service today). If the Postgres-errors build has added the service first, §1 reuses it.

**The fake WorkOS** (in pkg/auth/authtest; `authtest/fakeworkos`, a `main`)
- Is: `authtest.NewWorkOS(clientID string) *WorkOS`, an `http.Handler` with `SetUser(id, email string)`, beside the token issuer (pkg/auth/authtest/issuer.go:1-4), which fakes a different WorkOS surface; and `go run ./pkg/auth/authtest/fakeworkos -addr :9100 -client-id client_test`, a few lines serving the same handler for the client design's browser tests.
- Inputs: the client id; the current user, `user_01TEST` and `user_01TEST@example.test` until `SetUser`; request bodies up to 64 KiB, the cap the callback puts on WorkOS's answers (`maxExchangeAnswer`, pkg/auth/webcallback.go:23), reused: the bodies the fake reads, the exchange's five strings (pkg/auth/webcallback.go:198-204) and `/_fake/user`'s two, are far under it.
- Does: `GET /user_management/authorize` answers `302` to the request's `redirect_uri` with a fresh `code` and the given `state`, remembering the code and `code_challenge`. `POST /user_management/authenticate` answers `{"user":{"id":…,"email":…}}` when `client_id` matches, `client_secret` is set, the code is known and unused, and S256 of `code_verifier` equals the challenge. The `main` adds `POST /_fake/user` with `{"id","email"}` (F1).
- Fails: `400` for any failed check; never `5xx` (F1).
- Bounds: test only; codes are kept in memory for the app state lifetime (**Lifetimes**): no flow of either kind lives longer, so an older code could not be redeemed anyway.
- Applies: S, N and the client design's browser tests.
- Tests: F1.
- Sources: app/pages_helpers_test.go:133-152 (the existing double, which stays).

**Web sessions (§1)**
- S1: a click on `/auth/web/start?return=/trips/1` answers `302` to the fake's authorize address with `provider=GoogleOAuth`, the web callback as `redirect_uri` and an S256 challenge, and sets a version-2 `__Host-signin`; a missing, repeated, 513-byte or unsafe `return` becomes `/`.
- S2: the start with any of the four click headers missing or wrong answers `303` to `/signin?error=restart&return=%2Ftrips%2F1` and sets no cookie.
- S3: a full sign-in through the fake ends in `303` to `/trips/1` with **The session cookie** exactly as written; one `auth_sessions` row holds the id's hash, kind `web`, the subject and email; the app's result is not called.
- S4: each version-2 failure after the flow cookie opened (WorkOS `error`; a `4xx` and a `5xx` from the fake; the exchange limit full; Postgres stopped; a 256-byte `user.id`) answers `303` to `/signin?error=<reason>&return=…` with no session cookie and no row; an expired, altered or missing flow cookie answers `303` to `/signin?error=expired` in an app without a result, and today's `Failed` path in one with a result; a 255-byte `user.id` signs in; an email that is a number, or 321 bytes, signs in with `email` empty.
- S5: with a live cookie, a `GET` and a `POST` carrying `Sec-Fetch-Site: same-origin` reach the handler with the subject and answer with `Cache-Control: no-store`; the header missing, `none`, `same-site` or `cross-site` gets `403` with the cookie kept and no query; a cookie of 42 or 44 characters, a non-base64url one, and two cookies get `401` with no query; no cookie gets today's `401`.
- S6: a web session is live one second before `expires_at` and gets `401`, its row deleted and its cookie cleared, at it; touched hourly it still ends 30 days after its start; untouched it ends after 7 days.
- S7: no row change within an hour of `last_seen_at`; at one hour, one change setting `last_seen_at` and `expires_at` = the earlier of start + 30 days and now + 7 days; 16 concurrent requests change the row once and all succeed; a failing touch still serves the request.
- S8: with an `Authorization` header present the cookie is ignored; two headers, an empty value, a space in the value, another scheme and an 8,193-byte value get today's `401`s with no session query; a connector token is verified as today.
- S9: a web session's id sent as an `sgs1_` bearer, and a phone session's id sent as the cookie, get `401`.
- S10: `GET /auth/session` answers the body, type and `no-store` as written for a cookie caller; a connector-token caller gets `email` empty; no caller gets `401`.
- S11: sign-out answers `204`, deletes the row and clears the cookie, and the same cookie then gets `401`; a connector-token caller gets `403`; with Postgres stopped it gets `503` and keeps the cookie.
- S12: sign-out everywhere deletes every session of the subject, both kinds, and leaves another subject's; `204`; a failing second delete gives `503`.
- S13: a subject's 20th start leaves 20 rows; the 21st deletes the one with the oldest `last_seen_at`, whatever its kind; 16 concurrent starts leave at most 20; a failing trim still signs in.
- S14: with `app.WebApp`, a page's sign-in runs `SignedIn`, then sets the session cookie on its `303`; a failing `SignedIn` starts no session; a session start failing after `SignedIn` answers its path with no cookie and logs `auth: session not started`.
- S15: with a live web session, a page's `BeginWebSignIn` calls `SignedIn` and answers `303` to its path while the fake sees no request; an expired, unknown or phone-kind session, and a stopped Postgres, go to Google as today; after sign-out it goes to Google.
- S16: an app with neither entry: a well-formed `__Host-session` cookie and an `sgs1_` bearer get today's `401`s; a version-2 flow cookie ends `expired`; an exchange answer whose `user.email` is a number signs in with no email log line; `NewService` with a nil `db` runs every existing test unchanged but for that argument.
- S17: with 32 lookups held open in Postgres, the 33rd request gets `503` `sign-in check busy` with no query, and one more once a slot frees is served; a lookup error gets `503` `sign-in check unavailable` with the cookie kept.
- S18: the first sign-in after start deletes expired sessions and handoffs and leaves live ones; a second within the hour runs no sweep; one an hour later does; a failing sweep is logged and the sign-in succeeds; building and running an app starts no goroutine of this design.
- S19: each row of **Registration mistakes** for `app.WebApp` panics with its message; an app with `auth_client_id` set and only `app.WebApp` starts, and one with none of the three entries panics with today's message; `EnableWebSessions` on a service built with a nil `db` panics with `auth: sessions need postgres`.
- S20: a callback that arrives carrying a `__Host-session` cookie issues a new id and never the one sent.
- S21: a callback replayed with the same cookie, `state` and `code` ends `expired` with one session in all; a flow cookie's value sent as a phone `state`, and a phone `state` sent as the flow cookie, end `expired`.
- S22: `POST /auth/web/start`, `GET /auth/signout` and `DELETE /auth/session` with a caller get `405`; with both entries and a connector, a live session cookie and a live `sgs1_` token on the connector's path get today's `401` with no session query, and a connector token works; that app's `GET /auth/session` answers a cookie caller and an `sgs1_` caller alike.
- S23: with the fake closed, a live session's request is served and a new sign-in ends `unavailable`.

**Phone sign-in (§2)**
- N1: the start with a 43-character challenge, with `Sec-Fetch-Site: none` and with the header absent, answers `302` to authorize with the app callback as `redirect_uri`, a 150-character `state`, the server's own S256 challenge and `provider=GoogleOAuth`, no cookie, and logs the header as `none` or `absent`.
- N2: `Sec-Fetch-Site` of `cross-site`, `same-site` or `same-origin` gets `403` and no redirect; a missing, repeated, 42- or 44-character, or wrong-alphabet challenge gets `303` to `<auth_app_redirect_uri>?error=invalid_request`.
- N3: a full flow through the fake: the callback answers `303` to `<auth_app_redirect_uri>?code=<43 characters>` with a handoff row holding the code's hash; the token route answers `200` with a 48-character `sgs1_` token, the subject, the email and `expiresAt` 90 days on; the handoff is gone, an `app` session exists, and the token reaches a guarded handler.
- N4: each callback failure (a `state` missing, repeated, 513 bytes, altered by one character, of version 2, or 10 minutes old; WorkOS `error`; `code` missing or 513 bytes, with no request at the fake; the exchange limit full; a `4xx` and a `5xx`; a 256-byte `user.id`; Postgres stopped) answers `303` to `<auth_app_redirect_uri>?error=<reason>` with no handoff.
- N5: an unknown code, a second redemption, a wrong verifier, and the right verifier after a wrong one all get `400` `code is invalid or used`; a handoff is live at 59 s and refused at 60 s; of 16 concurrent redemptions one gets `200`; with Postgres stopped, `503`.
- N6: a 1,025-byte body gets `413`; `text/plain` and no `Content-Type` get `415`; a non-JSON body, trailing data, an unknown field, a 42-character code and a 129-character verifier get `400` `malformed body`.
- N7: a phone session is live one second before 30 idle days and before 90 days in all, and `401` at each; a `sgs1_` value of 47 or 49 characters gets today's `401` with no session query.
- N8: each bad `auth_app_redirect_uri` (an `https` address, one with a query, one with a fragment, 201 bytes, no scheme) panics naming the key; each **Registration mistakes** row for `app.AppSignIn` panics with its message; an app with `auth_client_id` set and only `app.AppSignIn` starts; `EnableAppSignIn` on a service built with a nil `db` panics with `auth: sessions need postgres`.
- N9: with `app.WebApp` only, an `sgs1_` token gets today's `401` with no query and the `/auth/app/` paths are not mounted; with `app.AppSignIn` only, a session cookie is ignored.
- N10: sign-out with a phone token answers `204` and the token then gets `401`; sign-out everywhere also deletes the subject's handoffs.

**The web app (§1)**
- V1: every answer carries the policy with one hash per inline script of the fixture's `index.html`, `nosniff`, `Referrer-Policy: no-referrer`, `Cache-Control: no-cache` and the file's `ETag`; `If-None-Match` with it gets `304`.
- V2: a file's bytes come back with the table's type; an unlisted extension gets `application/octet-stream`; `HEAD` gets the headers and no body.
- V3: `/`, `/trips/42` and `/signin` get `index.html` with `200`; `/missing.js` gets the `404` problem.
- V4: `/v1/nope`, `/v2`, `/auth/nope`, `/.well-known/x`, `/health/x` and a path under the connector's get today's answers with and without a caller, never `index.html`; `POST /trips/42` gets today's answer.
- V5: web app answers need no caller, and a request carrying an expired or malformed session cookie still gets the file, with the cookie neither read nor cleared; with Postgres stopped they are served.
- V6: without `index.html`, production panics with the message; elsewhere one log line, and `/` gets `503` `web app not built` while an existing file is still served.
- V7: an export one byte over 64 MiB, and one of 10,001 files, panic naming the bound; a symlink in `dist` is not served.
- V8: over a real directory with `secret.txt` beside `dist` and a symlink to it inside, `/../secret.txt`, `/%2e%2e/secret.txt`, `/..%2fsecret.txt` and the symlink's path each get the `404` problem, and no answer holds the secret's bytes.
- V9: serving a 5 MiB file allocates under 100 KiB a request (bytes per operation from `testing.Benchmark`); with the app's request budget set to 50 ms in the test, a reader that takes 200 ms still gets the whole file.
- V10: `dist` is called once, after the config is loaded: a function that reads the app's config struct sees the loaded value.
- V11: `ReservedPaths` returns the four patterns, and a fifth with a connector; each compiles.

**Postgres (§1)**
- Q1: `Update` returns 1 and changes the row, then 0 under the same condition; of 16 concurrent ones one returns 1; with no condition it returns an error and changes nothing; a lone string condition returns `ErrStringCondition`.
- Q2: `DeleteReturning` fills the slice with the deleted row and returns 1, then 0 and an empty slice; of 16 concurrent ones one gets the row; with no condition it returns an error and deletes nothing.
- Q3: AutoMigrate of both models on an empty database makes the columns and indexes "Data model and migrations" names; a second run changes nothing.
- Q4: with `REQUIRE_POSTGRES=1` and the port closed, `postgrestest.New` fails the test, and without the variable it skips; the `verify` job's log shows no skipped Postgres test.

**Shared**
- F1: the fake refuses a wrong client id, a missing secret, an unknown code, a used code and a wrong verifier with `400`, and answers the current user otherwise; `SetUser` changes it.
- G1: a capturing logger and a recorder run every S and N case; no session id, token, handoff code, verifier, WorkOS code, sealed state, subject or email appears in a log line, and none appears in a response but in its own carrier.
- R1: "Failure and rollback", Rollback.
- P1: `go test ./plugins/...` passes with the rewritten lines, and `claude plugin validate --strict` passes on the marketplace and the plugin.
- C1: recruiter builds and its suite passes against each PR's head through a local `go.work`, recorded in the PR.

**Once, before the first deploy, skip-gated on what they need (delegated)**
- L1, a browser against a deployed server on WorkOS staging: a web sign-in ends on the return path, `GET /auth/session` shows the Google account's email, and a reload stays signed in.
- D1 and D2: **The phone's return address**.

Evidence a reviewer sees: the `verify` job's log with the S, N, V and Q tests run, not skipped; each PR's note of C1; and, before the first deploy, the L1, D1 and D2 results recorded on thetraveler's deploy issue, D2 as the log line itself.

## Approaches

Signing in an app's own client:
1. Server-side sessions as rows, a first-party cookie for the web and an opaque token for the phone (picked). The server can end any session; script holds no credential; one Postgres read per signed-in request.
2. The client holds WorkOS's tokens and the API verifies them as it verifies a connector's. No session table, but a token script can read, no shared sign-in with pages, and WorkOS behaviour nobody could verify here. Withdrawn by the coordinator (delegated).
3. A sealed, stateless session cookie. No read per request, but sign-out everywhere needs a server-side list anyway, and a stolen cookie lives to its expiry.

Serving the web app:
1. The Go server serves the export on the API's origin (picked; delegated). One origin, so `SameSite=Strict` and no CORS, and one deployable; the export sits in the server's memory.
2. A static host on another origin. Free hosting and a CDN, but cross-origin cookies cannot be `Strict`, and a shared parent domain is the custom domain the owner ruled out.
3. `go:embed`. One binary, but `go build` and every Go test would need the web build first.

Removing expired rows:
1. Inside a sign-in's request, at most hourly (picked). No timer, nothing outside the server.
2. A goroutine on a timer, as the draft had it. It does not fire on a host that stops the idle process.
3. A scheduled job outside the server calling an endpoint. One more secret, route and workflow for rows that are harmless while they wait.

## Delivery

No release tag is cut: a session cannot push tags. Each part merges to `main`, and a consumer takes it by the pseudo-version of the merge commit (delegated).

- §1, one PR, web sessions with `app.WebApp`. Needs the build of docs/superpowers/specs/2026-12-24-postgres-errors-and-conditions-design.md merged first. Ships: the `postgres.Service` additions and `postgrestest`; **CI Postgres**; `auth.Session`; the third `NewService` parameter; `SessionMiddleware`, `EnableWebSessions` and everything they serve; `pkg/webapp`, `app.WebApp` and `app.ReservedPaths`; **The fake WorkOS**; **The rule lines**. Tests: S1-S23 less the phone cases named in them, V1-V11, Q1-Q4, F1, G1, R1, P1, C1. Serves goals 1, 3, 4, 5 and 6.
- §2, one PR, phone sign-in, after §1. Ships: `auth.Handoff`, `auth_app_redirect_uri`, `EnableAppSignIn` and `app.AppSignIn`, the three `/auth/app/` routes, the **App session token** path of **Caller resolution**, and the handoff statements of sign-out everywhere and **Sweep**. Tests: N1-N10, the phone cases of S9, S12, S18, S21 and S22, G1 and R1 again, C1. Serves goal 2.
- Each PR leaves `main` green and changes nothing for an app with neither entry (S16), so either may sit merged while the other is in review.
- Consumer bump: thetraveler's own PRs move its go.mod to §1's merge commit, then §2's. recruiter needs neither; C1 shows it still builds.
- L1 runs once §1 is deployed; D1 and D2 once §2 is and the client design's phone build exists.

## Decisions

Owner rulings:
- Google is the only sign-in: `provider=GoogleOAuth` in every authorize address **(owner, 2026-12-03)**.
- One shared sign-in across the pages and the web app **(owner, 2026-12-03)**.
- No AuthKit custom domain at $99 a month **(owner, 2026-12-03)**.
- A session keeps the subject and the Google account's email, nothing else about the person **(owner, 2026-12-03)**.
- The risk that another app on the phone can start the phone flow is named, not closed, until universal links **(owner, 2026-12-03)**.
- An app that adds neither the web app nor phone sign-in sees no change **(owner, 2026-12-03)**.
- Framework routes that `app` mounts sit outside `openapi.yml` and `app.Spec`, and a library's gorm model types live in its package with `main.go` registering them **(owner, 2026-12-03)**.
- Nothing needs maintenance by hand; no paid service and no card; the Actions budget is $0 **(owner, undated in the rulings file of 2026-12-25; the budget, 2026-12-03)**.
- Server-wide limits are a separate design **(owner, ruling Q8, undated)**.
- Backups are undecided, so the design says what its data's loss costs **(owner, undated)**: "Data model and migrations".

Delegated to the coordinator on 2026-12-25, recorded as the coordinator's, not the owner's:
- The sign-in provider stays WorkOS, on staging for now **(designer's call)**. Why: free with no card, and already built. Over: another provider, which rebuilds pkg/auth. Accepts: moving to production needs the owner's billing details at WorkOS.
- The server signs the app's clients in: a session cookie for the web, an opaque token for the phone **(designer's call)**. Why: the shared sign-in ruling and the anti-goal on script-readable credentials. Over: the client holding WorkOS's tokens (Approaches), which breaks both. Accepts: one Postgres read per signed-in request, and the server must be reachable to sign in.
- The Go server serves the web export on the API's origin, on one free host that stops when idle **(designer's call)**. Why: one origin makes `SameSite=Strict` possible. Over: a static host on another origin (Approaches). Accepts: the export in the server's memory, and no reliance on timers.
- The phone runs the app in App Store Expo Go, so its return address is a configured `exp://` address **(designer's call)**. Why: the owner has no paid Apple account and wants the phone app now. Over: a development build with the app's own scheme, which needs that account. Accepts: D1 on a real phone decides whether phone sign-in ships.
- Each part merges and is taken by commit; no tag **(designer's call)**. Why: a session cannot push tags. Over: waiting for the owner to tag, which stalls every consumer. Accepts: pseudo-versions in go.mod until a tag exists.
- Checks that need a key, a host or a phone are built skip-gated and run once before the first deploy **(designer's call)**. Why: this session has none of the three. Over: holding the design until they can run, which blocks all the work that needs none. Accepts: three facts stay unverified until L1, D1 and D2.

The designer's, carried from the draft:
- Sessions are rows behind an `HttpOnly`, `Secure`, `__Host-`, `SameSite=Strict` cookie, with no session cache **(designer's call)**. Why: sign-out everywhere takes effect on the next request on every instance. Over: a per-instance cache, which keeps an ended session alive for its lifetime. Accepts: the read on every signed-in request.
- Every cookie-authenticated request, `GET` included, must carry `Sec-Fetch-Site: same-origin` **(designer's call)**. Why: script cannot set the header (**Caller resolution**, Sources), and one rule for every method leaves no method to forget. Over: checking only writes, which leaves cross-site reads of personal data to `SameSite` alone. Accepts: `403` for an API address typed into the address bar, and for a browser older than the versions **Caller resolution**'s Sources list.
- The phone flow's state rides sealed in WorkOS's `state`, not a cookie **(designer's call)**. Why: the sign-in sheet's cookie store is not the app's, and Safari refuses `Secure` cookies on `http://localhost` in development. Over: a second flow cookie, which fails in exactly those two places. Accepts: an unverified `state` length limit until D1.
- Lifetimes as the **Lifetimes** table has them **(designer's call)**. Why: its Working column. Over: one lifetime for both kinds, which either signs a phone out mid-trip or leaves a browser session open for 90 days. Accepts: a stolen phone token works for up to 90 days unless the person signs out everywhere.
- A page's sign-in with a live web session skips Google, and a page's `SignedIn` runs before the session starts **(designer's call)**. Why: the owner's shared sign-in in both directions; the page's action is what the person clicked for. Over: starting the session first, which leaves a person signed in to the web app after the page's action failed. Accepts: one more click in a rare half-failure, and a page trusting a session for up to the web absolute expiry.
- The flow cookie's version names its kind **(designer's call)**. Why: a pages-only app's cookie stays byte for byte. Over: a kind field in a new layout, which changes every app's cookie. Accepts: version-2 cookies in flight end `expired` when `app.WebApp` is removed.
- `postgres.Service` gains `Update` and `DeleteReturning` **(designer's call)**. Why: a touch must not re-insert a deleted session, and a code must be spent and read in one statement. Over: `Upsert` and `First`-then-`Delete`, which revive ended sessions and let two redemptions both read the row. Accepts: two more methods on the interface.
- `app.WebApp` reads the export from disk at startup **(designer's call)**. Why: `go build` and the Go tests need no Node. Over: `go:embed` (Approaches). Accepts: the deploy image carries the directory beside the binary.
- An email is kept only as a JSON string of 1-320 bytes, else empty **(designer's call)**. Why: it is a label, never an identity. Over: refusing the sign-in, which locks a person out over a label. Accepts: a session that shows no address.
- One in-flight limit of 32 for all of this design's Postgres work **(designer's call)**. Why: it bounds the connections a flood of well-formed values can hold. Over: a per-caller limit here, which the server-limits design owns. Accepts: `503` for signed-in callers during a flood or a Postgres stall.
- Web app answers skip `TimeoutMW` and stream from memory **(designer's call)**. Why: the buffer copies every answer. Over: raising the buffer's cap, which copies megabytes per request. Accepts: no 10 s cut, only `WriteTimeout`.

The designer's, new in this design:
- Expired rows are removed inside a sign-in's request, at most hourly **(designer's call)**. Why: the host stops the idle process, and expiry is already enforced at use. Over: the draft's hourly goroutine, which never fires on that host. Accepts: an expired row can sit until the next sign-in, and that sign-in runs two more statements.
- One `expires_at` column holds the earlier of the idle and absolute expiry **(designer's call)**. Why: one comparison at lookup, one index and one statement for the sweep. Over: the draft's per-kind idle deletes, which filtered on `kind` and needed a third index. Accepts: a touch writes two columns.
- A start inserts, then trims to the session cap in one statement **(designer's call)**. Why: it converges under concurrent starts, as the probe showed. Over: the draft's read, delete, insert, which left a row over the cap per racing start. Accepts: the edge **Start a session**'s Bounds names.
- The phone start refuses `Sec-Fetch-Site` only when it is present and not `none`, and D2's fallback is to drop the check **(designer's call)**. Why: an absent header must not lock out a phone, and "Security" shows the code never reaches a web page's author. Over: the draft's rule that the header must be `none`, with a stop for an owner ruling, which fails every phone if the sheet sends none and stalls the phone build. Accepts: a client that sends no fetch metadata can start a flow, which gains it nothing.
- A refused phone start answers `403`, not a redirect to the return address **(designer's call)**. Why: a web page must not be able to make a browser open the phone app. Over: the draft's redirect with `error=restart`. Accepts: a bare problem in the sheet if D2 fails.
- Every web app file answers `no-cache` with an `ETag` **(designer's call)**. Why: always correct, with no assumption about the export's file names. Over: a year's `immutable` for `/_expo/static/`, which rests on hashed names nobody verified and would pin a stale bundle. Accepts: one conditional request per file per page load.
- Content types come from a fixed table **(designer's call)**. Why: `mime.TypeByExtension` reads the host's files, so an answer would differ by image. Over: the standard library's table. Accepts: a new asset type is `application/octet-stream` until the table gains it.
- `Middleware()` is untouched and a second `SessionMiddleware()` is added **(designer's call)**. Why: goal 5 and the connector's route then run today's code, not a branch of new code. Over: one middleware with flags. Accepts: two entry points in pkg/auth.
- pkg/auth takes Postgres as a constructor parameter **(designer's call)**. Why: the service pattern declares dependencies there (CLAUDE.md:23-25, "New service"). Over: handing it in through `EnableWebSessions`, which spares fourteen test call sites and hides a dependency. Accepts: those call sites pass `nil`.
- The export's server is its own package, `pkg/webapp` **(designer's call)**. Why: it needs neither the router nor sign-in, and is tested alone. Over: more code in app/router.go. Accepts: one more package and guide.
- The fake WorkOS is a handler in `authtest` with a small `main` beside it **(designer's call)**. Why: Go tests and the client design's browser tests need the same fake. Over: a `cmd/` directory, which the repository's layout has none of. Accepts: a `package main` under pkg/.
- `verify` runs Postgres, and a closed port fails under `REQUIRE_POSTGRES=1` **(designer's call)**. Why: a session test that skips proves nothing. Over: fakes of `postgres.Service`, which cannot show a conditional update or a `RETURNING` delete. Accepts: one image pull per run, and the floating `16-alpine` tag the package already names.

## Left to the builder

- File names inside pkg/auth and pkg/webapp, and test names.
- How `Handler()` recognises a web app request, and whether the web app is mounted as the router's not-found handler or as a last route.
- The seams for the clock, random bytes and Postgres stalls in tests.
- Log field names beyond the messages given.
- Whether `newTestService` moves onto `postgrestest`.
- The JSON encoder for the two JSON answers.

## Design review

Panel: GOAL, QLT, SCL, INF, SEC, FUN, BLD. Why: a full design that adds no screen; every screen, the sign-in screen included, is the client designs'.
