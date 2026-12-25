# App sessions and web app serving

- Size: full
- Status: in review
- From: the unapproved draft "App standard and Expo starter" (`docs/superpowers/specs/2026-12-03-app-standard-and-expo-starter-design.md` on branch `claude/sleepy-babbage-yagb39-expo-design`, tip ba7f382), its delivery parts 1 and 2, split off on 2026-12-25; session https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

Paths are this repository at 600ec89 unless another repository is named. "The draft" is the design named above. "The probe" is a throwaway program, not committed, run on 2026-12-25 against PostgreSQL 16.15 with gorm v1.31.2 and its Postgres driver v1.6.0 (go.mod:24-25). "The round-1 probes" are two more throwaway runs of 2026-12-25, not committed: two `psql` sessions against PostgreSQL 16.15, and B2 (pkg/mcp/heap_bench_test.go:22-63) with a block held live in the test process. "Delegated" marks a decision the coordinator of this work made under the owner's 2026-12-25 authority ("you have authority to make decisions"); the owner may overrule it.

## What we're building

Four framework pieces for an app's own clients, a web app in a browser and a phone app. Each is off until the app registers its entry in `main.go`'s routes.

1. Web sessions: a server-side session behind a first-party cookie, with sign-out and sign-out everywhere.
2. Phone sign-in through the server, ending in an opaque session token the phone keeps in its keychain.
3. `app.WebApp`: the Go server serves the app's Expo web export from the API's own origin, under a strict content security policy, with a single-page fallback.
4. One shared sign-in across an app's pages and its web app (owner, 2026-12-03).

It is for thetraveler first (a signed-in web planner and a signed-in phone itinerary), and for every later app on the framework.

## Why

- Problem: `pkg/auth` keeps no session (pkg/auth/CLAUDE.md:151). A request passes only with a connector's bearer token (pkg/auth/middleware.go:24-54), and the browser flow tells the app once who arrived (pkg/auth/webcallback.go:254-272). So no app can ship a signed-in screen of its own.
- Why now: thetraveler's first version needs both clients signed in (owner, 2026-12-03 and 2026-12-25), and the client design that follows this one cites these routes by heading. The phone needs a sign-in of its own, not the web app in its browser, because its itinerary must read offline (owner, 2026-12-03) and the web app keeps API data in the tab's memory only (owner, 2026-12-03).
- Success: every CI test under "How we'll know it works" passes with Postgres running; M1's figures are in §1's PR; and before thetraveler's first public deploy, L1 has passed and D1 and D2 have been run and recorded on **The check deploy** ("Delivery") or, where D0 has failed, L1 has passed and the D0 failure is recorded there. **The phone's return address**, Fails, says what a failed D0, D1 or D2 leaves, and what is still owed after one.

## Goals, non-goals, anti-goals

Goals:
1. Web sessions with sign-out and sign-out everywhere. Done: S1-S13 and S17-S23 pass, at §1 for web sessions and in full once §2 adds the phone cases "Delivery" lists.
2. Phone sign-in through the server. Done: N1-N10 pass, and D1 passes once on a phone with D2's line recorded. What a failed D0, D1 or D2 leads to: **The phone's return address**, Fails.
3. `app.WebApp` serves the web export on the API's origin. Done: V1-V11 pass.
4. Shared sign-in between pages and the web app (owner, 2026-12-03). Done: S14 and S15 pass.
5. An app that adds neither entry sees no change in behaviour (owner, 2026-12-03). Done: S16, R1 and C1 pass, at §1 for web sessions and in full once §2 adds R1's phone part ("Delivery").
6. Nothing needs a recurring manual step or a timer (owner, undated in the rulings file of 2026-12-25: "do not require me to do maintenance by hand"). Done: S6 and S18 pass with no goroutine started by `NewApp` or `Run`, at §1 for sessions and for handoffs once §2 adds S18's phone case.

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

Named, not closed:
- Another app on the phone can start the phone flow for a person whose Safari is signed in to Google, until universal links (owner, 2026-12-03). Those need the Associated Domains capability (https://developer.apple.com/tutorials/data/documentation/xcode/supporting-associated-domains.json, the data file behind Apple's "Supporting associated domains" page, read 2026-12-25), which Apple's capability table gives its two paid programmes and not a free account (https://developer.apple.com/help/account/reference/supported-capabilities-ios, read 2026-12-25). "Security" says what bounds it.
- Under Expo Go that risk is wider than the owner's words: any project opened in Expo Go on the phone is such an app, with nothing to install ("Security", "Another project in Expo Go"). The widening comes from the delegated Expo Go decision, not from the owner's ruling ("Decisions", the Expo Go line's Accepts). What a deploy in use waits for because of it: **The check deploy**, Does 4.
- A websocket opened before its session ended: **Caller resolution**, Applies, says what it keeps and the guide rule that bounds it (delegated). The anti-goal "a session the server cannot end" holds for requests, not for that socket.
- A sign-in still at Google when sign-out everywhere runs completes as a new sign-in (**`POST /auth/signout`**, Bounds).

## Fit with existing features

**What each existing piece sees afterwards**

| Piece | Change | What existing callers see |
|---|---|---|
| `auth.NewService` (pkg/auth/service.go:83-92) | Gains a third parameter, `db postgres.Service`. | An app lists the function in its service slice and the resolver fills parameters by type (app/resolver.go:148-149), and Postgres is already required (app/app.go:76-79), so no app source changes. The fourteen direct callers are tests or test tooling and pass `nil`: four outside the package (app/signin_test.go:210, app/dispatch_test.go:302, pkg/mcp/helpers_test.go:145, pkg/mcp/mcptest/heap.go:139) and ten in pkg/auth's own tests (config_test.go:111, :128, :140, :153 and :312, webconfig_test.go:35, helpers_test.go:41, web_helpers_test.go:38, webcallback_test.go:635, websignin_test.go:165). |
| `auth.Service` (pkg/auth/service.go:36-61) | Gains `SessionMiddleware`, `EnableWebSessions` (§1) and `EnableAppSignIn` (§2). | `Middleware()` is unchanged, and stays what an app with neither entry, and the connector's route in every app, get. |
| `BeginWebSignIn` (pkg/auth/websignin.go:46-97) | With web sessions on: with no result recorded it returns `ErrWebSignInOff` first, and with one **Shared sign-in** runs after its three refusals. | Unchanged without `app.WebApp`, whether or not `WebCallback` has run. |
| `WebCallback` (pkg/auth/webcallback.go:42-56) and the flow cookie (pkg/auth/webcookie.go:20-26, :77-79) | Every call records its result and deadlines on the service (**Shared sign-in**, Inputs). With web sessions on: reads layout version 2, starts sessions, and takes a nil result (**The web callback with web sessions on**). | Unchanged without `app.WebApp`: nothing reads the record, and version 2 ends as any wrong version does. |
| `WebSignInOn()` (pkg/auth/service.go:53-54, pkg/auth/websignin.go:40-42) and `ErrWebSignInOff` (pkg/auth/websignin.go:14-15) | `WebSignInOn()` keeps its contract, "`auth_client_id` is set". `ErrWebSignInOff` gains a second cause and a reworded comment (**Shared sign-in**, Does 1). | In an app with `app.WebApp` and no `app.WebSignIn`, `WebSignInOn()` is true while `BeginWebSignIn` returns `ErrWebSignInOff`. Unchanged without `app.WebApp`. |
| `exchangeAnswer` (pkg/auth/webcallback.go:176-180) | With a session entry, `user.email` is read too (**Account email**). | With neither entry only `user.id` is read, as today (owner, pages design). |
| The exchange limit (pkg/auth/weblimit.go:8-12) | The phone callback's exchange takes its slots from the same limiter. | Page sign-ins share 4 in flight and 60 a minute with phone sign-ins. |
| `App.Handler()` (app/app.go:130-159) | With an entry: the auth slot holds `SessionMiddleware()` for every request but the connector's; the new public routes join the public check; a web app request passes neither `TimeoutMW` nor `Buffered`. | Unchanged with neither entry. |
| `mountPages` (app/router.go:546-662) | Mounts the new routes; its check at :561-562 changes as **Registration mistakes**' first row says, and its early return for an app with no page and no `app.WebSignIn` (:564-566) also waits for neither new entry. | Unchanged for an app with neither new entry. |
| The router's `404` (app/router.go:290) | With `app.WebApp`, the web app is the router's not-found handler and nothing else (delegated): a `GET` or `HEAD` that matches no route under any method, outside **Reserved paths**, gets the web app (**`app.WebApp`**, Does 2), and every other miss gets today's `404` problem. The `405` handler (app/router.go:291) is untouched, so a method mismatch answers as today. | Unchanged without it. |
| `postgres.Service` (pkg/postgres/service.go:15-26) | Gains `Update` and `DeleteReturning`. | The two test fakes embed the interface (app/signin_test.go:55, main_test.go:30-32), so they compile unchanged. |
| go.mod:129 | `golang.org/x/net v0.57.0` moves from indirect to direct. | No new download. |
| .github/workflows/ci.yml:9-21 | `verify` gains a Postgres service (**CI Postgres**). | Postgres-backed tests run in CI instead of skipping. |
| Tables | `auth_sessions` and `auth_handoffs`, new. | No existing table changes. |
| `main.go`, `config.yml`, `api/v1/openapi.yml` | None. | None. |
| recruiter (pins v0.3.1, recruiter go.mod:6) | None: it calls neither `auth.NewService` nor a `postgres.Service` method. | C1. |

**The rule lines** (in CLAUDE.md, docs/BEST_PRACTICES.md, api/CLAUDE.md, plugins/standard/skills/system-design/lenses/corduroy.md and the package guides; changed in §1)
- Is: the sign-in rule, which names the public routes and "a bearer token", reworded; and the two rules this design's routes and models break, rewritten as the owner ruled (2026-12-03, question 9, option a: "Framework routes that `app` mounts sit outside `openapi.yml` and `app.Spec`, and a library's gorm model types live in its package with `main.go` registering them").
- Inputs: None, because they are text.
- Does:
  1. The models rule (CLAUDE.md:39-40, docs/BEST_PRACTICES.md:50-51 and :552-553, corduroy.md:16) gains: "a library's gorm model types live in its package; `main.go` registers them" (P1).
  2. The out-of-contract list (api/CLAUDE.md:21-23, docs/BEST_PRACTICES.md:289-291, corduroy.md:19) gains "the framework's own routes under `/auth/` and the web app (`app.WebApp`)" (P1).
  3. The sign-in rule (CLAUDE.md:41-47, docs/BEST_PRACTICES.md:296-299, app/CLAUDE.md:42-44) becomes two statements. Which routes are public: `/health`, the metadata paths, the pages, `/auth/web/callback` and, with `app.WebApp` or `app.AppSignIn`, the routes **Routes** marks public. Which credentials every other route accepts: a connector's bearer token and, with those entries, a session cookie or an app session token (P1).
  4. `plugins/standard/.claude-plugin/plugin.json` takes the next free patch version at merge (plugins/CLAUDE.md:12; it is 0.6.0 at plugin.json:3) (P1).
  5. New or changed guides, as CLAUDE.md's last architecture rule asks (P1):
     - `pkg/webapp/CLAUDE.md` (new), and docs/BEST_PRACTICES.md:219-229, which gains the memory rule for an app with both a connector and a web app ("Scaling", "Memory").
     - `pkg/auth/CLAUDE.md`: sessions and the phone flow, with the risk of an `exp://` return address and the ruling a deploy in use waits for ("Security", "Another project in Expo Go"); :151's "keeps no session" rewritten; :209-210 reworded as **Shared sign-in** says; the websocket rule of **Caller resolution**; and the notes on restoring and on dropping the two tables ("Data model and migrations", "Failure and rollback").
     - `pkg/auth/authtest/CLAUDE.md`, which describes only the token issuer today (:1-6): **The fake WorkOS** and its `main`.
     - `app/CLAUDE.md`: the entries, beside the sign-in rule above.
     - `app/page/CLAUDE.md`: a page's `BeginWebSignIn` can now call `SignedIn` or `Failed` inside the page's own request (**Shared sign-in**), against :39-52; and `mountPages`' message list (:140-155) follows **Registration mistakes**.
     - `pkg/postgres/CLAUDE.md`: the two methods and `postgrestest`.
- Fails: None, because nothing runs; a lens line over its cap fails P1.
- Bounds: the lens stays within its line cap (plugins/CLAUDE.md, "The ≤40-line cap").
- Applies: this repository.
- Tests: P1.
- Sources: the lines cited above.

**Duplication, named**
- `authtest.NewWorkOS` (**The fake WorkOS**) beside two scripted test doubles: app/pages_helpers_test.go:133-152, and pkg/auth's `fakeWorkOS` (pkg/auth/web_helpers_test.go:44-104), which scripts the exchange's status, body, delay, hang and stall. Both stay: a failure case needs an answer scripted per case, which a faithful fake does not offer (**The fake WorkOS**, Applies).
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
| `GET`, `HEAD` on a path that matches no route under any method, outside **Reserved paths** | `app.WebApp` | §1 | anyone | yes |
| `GET /auth/app/start` | `app.AppSignIn` | §2 | the phone's sign-in sheet | yes |
| `GET /auth/app/callback` | `app.AppSignIn` | §2 | the sheet returning from WorkOS | yes |
| `POST /auth/app/token` | `app.AppSignIn` | §2 | the phone app, holding a handoff code and its verifier | yes |

A public route is public for its listed method only, as a page is (app/router.go:650-660). Another method on a listed path meets the auth slot, then the router's `405` problem (app/router.go:237-239) (S22). The web app's row is the same rule for every other route: a `GET` or `HEAD` on a path that a route serves only for another method is not a web app request, so it gets the auth slot's `401` without a caller and the `405` with one, never `index.html` (V4). Every handler this design adds under `/auth/` sets `Cache-Control: no-store` before anything else, and the web callback does so with web sessions on, so each of their answers carries it, redirects and problems included (G2). Every problem below is `apierror`'s, with a fixed detail never built from input.

**Reserved paths** (in app/router.go)
- Is: the paths the web app never answers, as regular expressions, returned by `app.ReservedPaths(routes)`: `^/v[0-9]+(/|$)` (API versions, api/CLAUDE.md:19-20), `^/auth/`, `^/\.well-known/`, `^/health(/|$)`, and `^<path>(/|$)` for an `app.MCP` entry's path, quoted with `regexp.QuoteMeta`. With `app.WebApp` that path holds no variable (**Registration mistakes**), so the pattern matches exactly what the connector serves.
- Inputs: the routes slice `main.go` passes to `NewApp`.
- Does: a request on a reserved path that no route matches gets what it gets today, the auth slot's `401` without a caller and the router's `404` problem with one, never `index.html` (V4). `ReservedPaths` returns the list, the connector's pattern last (V11).
- Fails: None at request time, because a miss is today's answer. A route claiming `/signin`, and with `app.WebApp` a connector path that holds a variable, panic at startup (**Registration mistakes**, S19).
- Bounds: four patterns, five with a connector.
- Applies: with `app.WebApp`. `ReservedPaths` answers without one too, so the client design's development proxy reads one list; there a connector path that holds a variable comes back quoted, matching the template's own text and nothing the connector serves (V11).
- Tests: V4, V11, S19.
- Sources: app/router.go:233-239 (the `404` and `405` handlers); app/connector_test.go:1697 (a connector path may hold a variable today).

**Caller resolution** (in pkg/auth, `SessionMiddleware`)
- Is: the auth slot's steps for a request that is not public, in an app with an entry. The connector's route keeps `Middleware()` ("Fit with existing features").
- Inputs: the `Authorization` header, the `__Host-session` cookie, `Sec-Fetch-Site`.
- Does, having first set `Cache-Control: no-store` on the answer, so its own refusals carry it and a handler may replace it (G2):
  1. An `Authorization` header is present, even an empty one: any cookie is ignored. `bearerToken` reads it as today (pkg/auth/middleware.go:61-72). A value of the **App session token**'s form, with phone sign-in on, goes to the lookup with kind `app`. Any other value goes to `Verify` and its answers, unchanged but for that header (S8, N7, N9).
  2. No `Authorization` header, web sessions on, and exactly one `__Host-session` cookie: `Sec-Fetch-Site` must be `same-origin`, whatever the method; then its value goes to the lookup with kind `web` (S5).
  3. Otherwise: today's `401`, detail `authentication required` (pkg/auth/middleware.go:39) (S5, S16).
  - The lookup:
    1. The value must decode as unpadded base64url to exactly 32 bytes; else `401` with no query (S5).
    2. It takes a slot of **The session limit**, held to its last statement (S17).
    3. `First(&row, "id_hash = ?", sha256(bytes))`. `ErrNotFound`, or a row of the other kind: `401` (S9).
    4. `now >= row.ExpiresAt`: `Delete(&Session{}, "id_hash = ? AND expires_at <= ?", hash, now)`, its error logged and ignored, then `401`. The second condition keeps a row that another request touched, and so extended, between the read and the delete (S6).
    5. `now - row.LastSeenAt >= ` the touch interval: `Update(&Session{}, {"last_seen_at": now, "expires_at": min(row.CreatedAt + absolute, now + idle)}, "id_hash = ? AND last_seen_at <= ?", hash, now - <touch interval>)`. Whatever it returns, the request goes on: 0 rows means another request touched the row or the session just ended; an error is logged as `auth: session touch failed` (S7).
    6. The request goes on with `Identity{Subject}` in the context (`FromContext`, pkg/auth/middleware.go:17-21) and an unexported value holding the row's hash, kind and email (S5, S10).
- Fails:
  - `401`, detail `invalid token`, with today's `WWW-Authenticate` (pkg/auth/middleware.go:48, :56-59): the lookup's refusals. On the cookie path the answer clears **The session cookie** (S6, S9).
  - `403`, detail `cross-site request refused`: step 2's header is missing or not `same-origin`. No query; the cookie is kept (S5).
  - `503` `apierror.Unavailable`, detail `sign-in check unavailable`: `First` returned another error, logged as `auth: session lookup failed` with the error's kind only. Nothing is cleared; nothing is retried (S17).
  - `503`, detail `sign-in check busy`: no slot (S17).
- Bounds: one primary-key read per request; at most one row change per session per touch interval, though each request in flight when the interval lapses sends the statement ("Scaling"); no query for a value of the wrong shape.
- Applies: every non-public route but the connector's, websocket handshakes included. A session is checked at the handshake only, as a connector token is today: `Upgrade` (pkg/http/http.go:293) runs in the handler, after the auth slot, and nothing looks again. So a socket opened earlier keeps its caller after sign-out, sign-out everywhere or expiry, until it closes (delegated). No client in scope opens one: thetraveler's clients poll (delegated). pkg/auth/CLAUDE.md gains the rule: a handler that upgrades a session caller's request closes the socket within the touch interval (**Lifetimes**) of the handshake, so the client's reconnect meets the lookup again; an app that needs a socket to end at sign-out brings a design. Whether every browser sends `Sec-Fetch-Site` on a websocket handshake is not verified; a client that opens one from the web app checks it in its own design.
- Tests: S5-S10, S16, S17, S22, N7, N9, G2.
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
| Idle expiry | 7 days | 30 days | Web: a planning sitting each week stays signed in. App: the app absolute expiry, so a phone session is never ended for idleness before its age ends it. Counted from the last touch, so up to one touch interval early. | **Caller resolution** 5, **Start a session** | S6, N7 |
| Absolute expiry | 30 days | 30 days | Bounds a stolen session. App: 30 days, not the draft's 90, while the return address is one that any project in Expo Go can receive ("Security", "Another project in Expo Go"): a token taken that way ends within 30 days. The person signs in again each month with one tap, and the saved itinerary reads offline meanwhile (owner, 2026-12-03). | the same, and **The session cookie**'s `Max-Age` | S6, N7 |
| Touch interval | 1 hour | 1 hour | Caps row changes at one per session an hour. | **Caller resolution** 5 | S7 |
| Session cap | 20 per subject, both kinds together | | A person with a laptop, a phone and a few browsers stays under it. | **Start a session** | S13 |
| Handoff lifetime | | 60 s | The phone redeems within a second of the redirect; 60 s leaves room for a slow one. | **`GET /auth/app/callback`**, **`POST /auth/app/token`** | N5 |
| App state lifetime | | 10 minutes | The flow cookie's lifetime (pkg/auth/webcookie.go:15), so both flows give a person the same time at Google. | **App sign-in state** | N4 |
| Sweep interval | 1 hour | | Cleanup is housekeeping, since an expired row is refused at use; hourly keeps it to two statements an hour. | **Sweep** | S18 |

Inputs, Fails, Bounds and Sources: None, because they are constants chosen here; each is its own bound. Applies: with either new entry.

**Start a session** (in pkg/auth, unexported, shared by web and phone)
- Is: `startSession(db postgres.Service, subject, email, kind string) (id []byte, row Session, err error)`; `db` is the service's own, or for step 1 the token route's transaction.
- Inputs: `subject`, 1-255 bytes (the column's width); `email`, 0-320 bytes (**Account email**); `kind`, `web` or `app`.
- Does, holding one slot of **The session limit**, its caller's when the caller already holds one:
  1. Makes 32 random bytes and inserts a `Session`: `IDHash` their SHA-256, `CreatedAt` = `LastSeenAt` = now, `ExpiresAt` = now + the kind's idle expiry (S3, N3).
  2. Trims: `Delete(&Session{}, "subject = ? AND id_hash NOT IN (SELECT id_hash FROM auth_sessions WHERE subject = ? ORDER BY last_seen_at DESC, id_hash LIMIT ?)", subject, subject, cap)`, `cap` being the session cap (**Lifetimes**) (S13).
  3. Runs **Sweep** when it is due (S18).
  - The token route runs step 1 inside its transaction and steps 2 and 3 after the commit (**`POST /auth/app/token`**) (N3, N5).
- Fails: a `subject` out of range, no slot, or an insert error returns an error before anything is kept; the caller maps it (S4, N4). A trim or sweep error is logged (`auth: session trim failed`, `auth: sweep failed`) and the start succeeds (S13, S18). None is retried. A statement that hangs has no deadline of its own: "Failure and rollback" (S4).
- Bounds: three statements, or five with a sweep. Insert-then-trim converges: each trim runs after its own insert, so the last trim to start sees every committed row, and once the starts in flight finish a subject holds at most the session cap. A trim keeps the newest by `last_seen_at`; a new row loses only to a full cap of rows as new, which takes one start more than the cap for one subject in one instant, and that person signs in again.
- Applies: every completed sign-in of a client.
- Tests: S3, S4, S13, S18, N3, N4, N5.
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
- Does: runs the steps `BeginWebSignIn` runs to start a flow (pkg/auth/websignin.go:53-96) with the return path as data and flow cookie layout version 2, and answers its `302` to WorkOS (S1). **Shared sign-in** does not apply to it: it needs no `app.WebSignIn` result, and it looks up no session.
- Fails: not a same-origin click: `303` to `/signin?error=restart&return=<return, percent-encoded>`, no cookie (S2).
- Bounds: no outbound call, no storage; 512 bytes is under the flow's 1,024-byte data limit (pkg/auth/webcookie.go:16).
- Applies: with `app.WebApp`. A live session is not looked for: the screen shows only to a signed-out visitor, and a second sign-in starts a second session.
- Tests: S1, S2.
- Sources: pkg/auth/websignin.go:46-97.

**The web callback with web sessions on** (in pkg/auth, `WebCallback`, changed)
- Is: what `GET /auth/web/callback` does once `EnableWebSessions` was called. The flow cookie's version byte names the flow: 1, a page's (`BeginWebSignIn`, written as today); 2, the web app's (**`GET /auth/web/start`**), the same layout after the byte.
- Inputs: as today, and the recorded result (**Shared sign-in**, Inputs), which is nil when the app has no `app.WebSignIn` entry.
- Does:
  - Version 2: today's steps through the exchange; then **Account email**, **Start a session** (kind `web`), **The session cookie** on a `303` to the return path. The app's result is not called (S3).
  - Version 1 with a result: today's steps; after `SignedIn` returns a path with no error, **Start a session** and the cookie on its `303` (S14).
  - A cookie present on the request is never read as a session, and every session id is made after the exchange (S20).
- Fails:
  - Version 2: each of today's outcomes, a `user.id` over 255 bytes and a failed start map to `expired`, `denied` or `unavailable` (pkg/auth/websignin.go:27-31) and answer `303` to `/signin?error=<reason>&return=<return, percent-encoded>` with no session cookie (S4).
  - Version 1, `SignedIn` failed: no session; today's `Failed` path (S14). The start failed after `SignedIn` ran: logged as `auth: session not started`; the `303` still goes to `SignedIn`'s path, with no cookie, since the page's action happened (S14).
  - A cookie that cannot be opened: today's `Failed(expired, "")` with a result; without one, the flow cookie is cleared and the answer is `303` to `/signin?error=expired` (S4).
  - Version 1 that opens, without a result, which can happen for the flow cookie's 10 minutes after a release drops `app.WebSignIn` and keeps `app.WebApp`: the same answer, before the state is compared, with no exchange and no call to WorkOS. The nil result is never called, where today's code would call it after spending the code (pkg/auth/webcallback.go:264, :284). Clearing the cookie is safe: a version-1 flow cannot finish in this app (delegated) (S4).
  - Postgres hangs during the start: "Failure and rollback" (S4).
  - A replayed callback finds its code used at WorkOS and ends `expired`; no second session (S21).
- Bounds: one session per successful exchange; the exchange limit as today.
- Applies: with `app.WebApp`. Without it the callback is today's, and version 2 ends as an old version does (pkg/auth/webcookie.go:77-79) (S16).
- Tests: S3, S4, S14, S16, S20, S21.
- Sources: pkg/auth/webcallback.go:95-137 (the callback's order, which leaves the cookie alone on a state mismatch at :103-111), :254-285 (`signedIn`, `failed`).

**Shared sign-in** (in pkg/auth, `BeginWebSignIn` and `WebCallback`, changed; owner, 2026-12-03)
- Is: a live web session signs a page in without Google. The other direction is the callback's version 1 above.
- Inputs: the page's request, with its `__Host-session` cookie, and `data`; and the result and deadlines that `WebCallback(result, budget)` records on the service each time it is called. `NewApp` calls it once while it mounts routes and before `Handler()` serves, so the record is write-at-mount state like `EnableWebSessions`' and needs no lock; with `app.WebApp` and no `app.WebSignIn`, `NewApp` calls it with a nil result. A later call replaces the record: pkg/auth's tests call `WebCallback` more than once on one service (pkg/auth/webcallback_test.go:58, then pkg/auth/weblimit_test.go:64 and :81 on the same service) (delegated).
- Does, with web sessions on:
  1. No result recorded, because it is nil or `WebCallback` has not run: the exported `BeginWebSignIn` returns `ErrWebSignInOff` as its first refusal, having written nothing (S19). `WebSignInOn()` keeps its contract, "`auth_client_id` is set", which a startup check and `WebCallback`'s panic depend on (app/router.go:559-561, pkg/auth/webcallback.go:48-50); so in an app with `app.WebApp` and no `app.WebSignIn` it reports true while `BeginWebSignIn` returns `ErrWebSignInOff`. The error's comment (pkg/auth/websignin.go:14), `Service`'s doc for `BeginWebSignIn` (pkg/auth/service.go:48-52) and pkg/auth/CLAUDE.md:209-210 are reworded to "`auth_client_id` is not set, or web sessions are on and the app has no `app.WebSignIn` result".
  2. A result recorded, the three refusals passed, and exactly one `__Host-session` cookie: it runs **Caller resolution**'s lookup for kind `web`. On a valid session it calls `SignedIn(ctx, Identity{Subject}, data)` through the callback's own `signedIn`, under the recorded deadline, budget - 2 s measured from `BeginWebSignIn`'s start, and answers `303` to the path it returns; no flow cookie, no WorkOS call (S15).
  3. `SignedIn` returns an error, outlives its deadline or panics: `Failed(unavailable, data)` is called once, through the callback's own `failed`, under its deadline, budget - 1 s from the same start, and the answer is `303` to its path; a `Failed` that panics answers `/` (S15).
  4. The `303` is written by the code that ends the callback, not a second copy of it (pkg/auth/webcallback.go:74-82): a path from `SignedIn` or `Failed` that does not pass `safeReturnPath` becomes `/` and logs `auth: web sign-in returned an unsafe path`; `Location` is set directly, with `Referrer-Policy: no-referrer` (S15).
- Fails: any other lookup outcome, a `503` included: `BeginWebSignIn` goes to Google as today (S15). It returns no new error.
- Bounds: one lookup per page sign-in start. The request is the same-origin click `ErrCrossSite` already requires (pkg/auth/websignin.go:52-58), so another site cannot set it off.
- Applies: with `app.WebApp`. On a service where `EnableWebSessions` was never called, `BeginWebSignIn` is today's whether or not `WebCallback` has run (S16). After sign-out a page's sign-in goes to Google again: a page keeps no session of its own.
- Tests: S15, S16, S19.
- Sources: pkg/auth/websignin.go:46-58; pkg/auth/webcallback.go:42-61 (the result and deadlines live only in the handler `WebCallback` returns today), :254-285; `SignedIn` already has to be safe to run twice for one subject (docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md, "At most once").

**The session cookie** (in pkg/auth)
- Is: `__Host-session=<value>; Path=/; Max-Age=<seconds>; HttpOnly; Secure; SameSite=Strict`. The value is the 32-byte session id as unpadded base64url, ⌈32 × 4 / 3⌉ = 43 characters. `Max-Age` is the web absolute expiry (**Lifetimes**) in seconds. Clearing it sends the same attributes with an empty value and `Max-Age=0`.
- Inputs: None, because the server makes the value.
- Does: set only on a callback's `303` (S3, S14); cleared on sign-out, sign-out everywhere, and a `401` on the cookie path (S6, S11, S12).
- Fails: a browser that refuses it stays signed out; L1 shows a real browser keep it.
- Bounds: 43 characters. The first load after WorkOS's cross-site redirect arrives without it under `Strict`; `index.html` is public, and the app's own requests then carry it (V5).
- Applies: web sessions.
- Tests: S3, S6, S11, S12, S14, V5, L1.
- Sources: a `Secure` cookie on `http://localhost`, which local development sets. MDN says of `Secure`: "Insecure sites (`http:`) cannot set cookies with the `Secure` attribute. The `https:` requirements are ignored when the `Secure` attribute is set by localhost" (https://raw.githubusercontent.com/mdn/content/main/files/en-us/web/http/reference/headers/set-cookie/index.md, the source of MDN's `Set-Cookie` page, read 2026-12-25); it names no browser. The pages design has it working in Chrome and Firefox and has Safari needing https (docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md:475-476). That Safari refuses one is not verified: https://bugs.webkit.org/show_bug.cgi?id=232088, as a search summary read 2026-12-25, because the host is not reachable from this session; reading the bug, or a sign-in on `http://localhost` in Safari, verifies it.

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
- Does: `200`, `Content-Type: application/json`, body `{"subject":"<Subject>","email":"<email>"}`; a connector-token caller gets `email` empty (delegated) (S10).
- Fails: the auth slot's answers (**Caller resolution**) (S10).
- Bounds: the lookup's cost.
- Applies: with either new entry.
- Tests: S10.
- Sources: None, because it is new.

**`POST /auth/signout`** and **`POST /auth/signout-all`** (in pkg/auth, `SignOut`, `SignOutAll`)
- Is: end the caller's session; end every session of the caller's subject, on every device.
- Inputs: None; a body is not read.
- Does, holding one slot: sign-out runs `Delete(&Session{}, "id_hash = ?", hash)`; sign-out everywhere runs `Delete(&Handoff{}, "subject = ?", subject)` first, then `Delete(&Session{}, "subject = ?", subject)`. Each answers `204` and, on the cookie path, clears the cookie (S11, S12, N10).
- Fails: a connector-token caller: `403`, detail `sign-out needs a session` (delegated) (S11). A Postgres error or no slot: `503` `apierror.Unavailable`, detail `sign-out unavailable`, cookie kept. Handoffs go first so that a failure at either statement leaves the caller's own session in place: the repeat passes **Caller resolution** and finishes (S11, S12, N10).
- Bounds: sign-out, one row by primary key. Sign-out everywhere, at most the session cap plus starts in flight, by `auth_sessions_subject_seen`, and the handoff delete, whose cost "Scaling" states ("Reads"). Two windows:
  - A redemption in flight. **`POST /auth/app/token`** spends its handoff and inserts its session in one transaction, so the handoff delete here waits for it, and the session delete, which starts afterwards, sees the session it inserted (N10).
  - A sign-in still at Google or WorkOS has no row yet. When it completes it is a new sign-in and its session stands: sign-out everywhere ends what exists and leaves no mark that refuses a later sign-in. A flow lives at most 10 minutes (**Lifetimes**, the app state lifetime and the flow cookie's), and a second sign-out everywhere ends what it started.
- Applies: with either new entry. A cross-site form cannot reach them: **Caller resolution** 2.
- Tests: S11, S12, N10.
- Sources: pkg/postgres/service.go:61-64 (`Delete`). The round-1 probe, under PostgreSQL's default `read committed`: one session deleted a handoff inside a transaction and waited 3 s before inserting a session and committing; a second session's `DELETE FROM auth_handoffs WHERE subject = …`, started 1 s in, waited for that commit and deleted 0 rows, and its `DELETE FROM auth_sessions WHERE subject = …` then removed the session the first had inserted, leaving none.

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
- Fails: every failure is `303` to `<auth_app_redirect_uri>?error=<reason>`, whatever `Sec-Fetch-Site` holds: the route's real caller arrives by WorkOS's cross-site redirect, so it checks no fetch metadata, and a page gains nothing from the redirect ("Security", "The return address") (N4). A handoff insert that hangs: "Failure and rollback" (N4). Every answer carries `Referrer-Policy: no-referrer`.
- Bounds: one WorkOS call, under the exchange limit and its 5 s deadline; one insert. `state`'s 512 bytes is `code`'s bound (pkg/auth/webcallback.go:21) reused: a state this server made is 150 characters (**App sign-in state**), so no valid one is refused.
- Applies: with `app.AppSignIn`.
- Tests: N3, N4.
- Sources: the lines cited above.

**`POST /auth/app/token`** (in pkg/auth, `AppRoutes.Token`)
- Is: the phone redeems a handoff code for a session token.
- Inputs: `Content-Type: application/json` (a `charset` parameter is allowed; a missing header is refused). A JSON object of at most 1,024 bytes with exactly `code`, 43 characters of `[A-Za-z0-9_-]`, and `verifier`, 43-128 characters of `[A-Za-z0-9._~-]`.
- Does, holding one slot; steps 1 to 4 run in one `Transaction`, so sign-out everywhere cannot fall between the delete and the insert (**`POST /auth/signout`**, Bounds):
  1. `DeleteReturning(&rows, "code_hash = ?", sha256(code))` (N5).
  2. No row, or `now >= ExpiresAt`: refused, and the transaction commits (N5).
  3. Unpadded base64url of SHA-256(`verifier`) must equal the row's `Challenge`, compared in constant time; else refused, and the transaction commits, so one wrong attempt spends the code (N5).
  4. **Start a session**'s insert (kind `app`) with the handoff's subject and email. An insert error rolls the transaction back, the handoff with it, so the phone may redeem again within the handoff lifetime (N3, N5).
  5. After the commit, **Start a session**'s trim and sweep; then `200`, body `{"token":"<App session token>","subject":"<id>","email":"<email>","expiresAt":"<CreatedAt + the app absolute expiry, RFC 3339, UTC>"}` (N3).
- Fails: `413` `apierror.TooLarge`: a body over 1,024 bytes. `415` `apierror.UnsupportedMedia`: another or no media type. `400` `apierror.Invalid`, detail `malformed body`: a body that does not parse, trailing data, an unknown field, a missing field, or a field of the wrong type or bounds (N6). `400`, detail `code is invalid or used`: steps 2 and 3 (N5). `503` `apierror.Unavailable`, detail `sign-in unavailable`: a Postgres error or no slot; the code is not spent (N5).
- Bounds: one transaction of two statements, then the trim. The largest valid body without whitespace is `{"code":"…","verifier":"…"}`, 9 + 43 + 14 + 128 + 2 = 196 bytes, so the 1,024-byte cap leaves five times that for an encoder's whitespace. No guessing risk: a code is 256 random bits, used once, bound to a verifier only the starting app holds.
- Applies: with `app.AppSignIn`.
- Tests: N3, N5, N6.
- Sources: pkg/http/apierror/apierror.go:19-42 (the constructors); pkg/postgres/service.go:95-101 (`Transaction`). The verifier's alphabet and 43-128 length are RFC 7636 §4.1's as the draft cites it; not verified, the RFC's host is not reachable from this session; they are this route's own input bounds either way. The probe: `DeleteReturning` filled the slice and returned 1, and of 16 concurrent redemptions 1 got the row. The round-1 probe: **`POST /auth/signout`**, Sources.

**The phone's return address** (config key `auth_app_redirect_uri`, "Infrastructure and dependencies")
- Is: the one address the phone flow returns to, configured and matched exactly: the server sends a browser nowhere else (**`GET /auth/app/start`**, **`GET /auth/app/callback`**), and takes no return address from a request.
- Inputs: the config value. For an app run in App Store Expo Go (delegated) it is an `exp://` address, the scheme Expo Go's own sign-in addresses use; the app passes the same string to `openAuthSessionAsync` as its second argument.
- Does: the sheet completes when a redirect's scheme matches the scheme of the address the app gave it, and hands the whole address back to the app, so the address is never loaded and need not be routable (D1).
- Fails: settled by one-time checks on an iPhone running App Store Expo Go. D1 and D2 run against **The check deploy** ("Delivery"), on WorkOS staging, when its Does 1-2 say. D0 needs nothing of this design.
  - D0, the return leg alone: a throwaway Expo Go screen, not committed, calls `openAuthSessionAsync` with any https address that answers a redirect to an `exp://` address with `?code=x`, and that `exp://` address as its second argument. It passes when the sheet closes by itself and the call resolves `{type: "success", url}` with that address. Whoever has the phone can run it before §2 is built; "Delivery" says what its result gates.
  - D1, the whole flow: after Google, the sheet closes by itself and `openAuthSessionAsync` resolves `{type: "success", url}` with `url` starting `<auth_app_redirect_uri>?code=`, and **`POST /auth/app/token`** then answers `200`.
  - If no `exp://` address completes the sheet, in D0 or D1: the app does not register `app.AppSignIn`, goal 2 is not met, the phone uses the web app in its browser (delegated: the fallback that always works), and the return leg, and goal 2 with it, comes back in a revision of this design that names an address the phone can receive. Only the configured address and this key's scheme check change in it: the three routes, the handoff table and the token take a return address from nowhere else, so §2's code stands. The level each other goal then stands at, whether the first public deploy may go ahead, what stays owed and when it closes: the goals' Done lines ("Goals, non-goals, anti-goals") and "Decisions", the round-2 ruling.
  - D2, the start's header, read from D1's first attempt: the `auth: app sign-in started` line shows `sec_fetch_site` `none` or `absent`. If the start instead answered `403`, which the request log shows, the header check is removed in a one-line follow-up PR that cites this element, N1 and N2 change with it, and D1 is run again against it, goal 2 being met once that run passes; "Security" shows the check is depth, not the barrier.
- Bounds: 200 bytes ("Infrastructure and dependencies").
- Applies: with `app.AppSignIn`. An `exp://` value in a deploy that anyone uses waits for the ruling **The check deploy**, Does 4, names.
- Tests: N1-N4 at the HTTP level; D0, D1, D2.
- Sources: on iOS `openAuthSessionAsync` makes an `ASWebAuthenticationSession` whose `callbackURLScheme` is the scheme of its redirect argument, and returns the callback address to JavaScript: read from source 2026-12-25 (ios/WebAuthSession.swift:33-63 in https://registry.npmjs.org/expo-web-browser/-/expo-web-browser-58.1.0.tgz), not run on a device; D1 is that run. In Expo Go `makeRedirectUri` returns an `exp://` address (src/AuthSession.ts:57-76 in https://registry.npmjs.org/expo-auth-session/-/expo-auth-session-58.0.21.tgz, read 2026-12-25). Expo's guide is reported to say Expo Go cannot be used for OAuth because an app cannot set its own scheme there (https://docs.expo.dev/guides/authentication/, a search summary, not verified); this design asks Expo Go for no scheme of the app's own, and D1 decides.

**`app.WebApp`** (in app/router.go; served by `webapp.New`, pkg/webapp)
- Is: `app.WebApp(dist func() fs.FS)`, a routes entry that serves the Expo web export and turns web sessions on.
- Inputs: `dist` returns the directory `npx expo export --platform web` wrote. `NewApp` calls it once, when it mounts routes, after the config is loaded (app/app.go:61-64), so a directory named in the app's config applies (V10). `production` is `ENV=PRODUCTION`, read as app/config.go:12 reads it.
- Does:
  1. At startup, reads every regular file of `dist` into memory by `fs.WalkDir`, skipping a symlink, which is not a regular file, and every file under a path segment that starts with `.` (V7). With no `index.html` it keeps no file at all (V6). It logs `app.WebApp: web export loaded` once, with `files` and `bytes` (V7). For each file it keeps the bytes, a content type and an `ETag`, the first 32 hex characters of the bytes' SHA-256 in quotes. For each `<script>` element of `index.html` with no `src`, parsed with `golang.org/x/net/html`, it keeps the SHA-256 of the element's text (V1).
  2. It is mounted as the router's not-found handler and nothing else (delegated; "Fit with existing features", the router's `404` row). For a web app request (**Routes**), the path with its leading `/` removed:
     - names a file: that file (V2);
     - names none and its last segment holds a `.`: the router's `404` problem, so a stale asset never gets HTML (delegated) (V3);
     - otherwise: `index.html`, `200`, the single-page fallback (V3).
  3. Writes with `http.ServeContent` from a `bytes.Reader` over the kept bytes, so no request copies a file and `If-None-Match` gets `304` (V1, V9). `Handler()` sends these requests past `TimeoutMW` and `Buffered` (app/app.go:187-201), which would copy each answer (V9).
  4. Headers on every answer (V1): `Content-Security-Policy: default-src 'self'; script-src 'self' <'sha256-…' per inline script>; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `Cache-Control: no-cache`, and the file's `ETag`.
  5. Content types come from a table in the package, never the system's: `html` `text/html; charset=utf-8`, `js` `text/javascript; charset=utf-8`, `css` `text/css; charset=utf-8`, `json` and `map` `application/json`, `txt` `text/plain; charset=utf-8`, `svg` `image/svg+xml`, `png` `image/png`, `jpg` and `jpeg` `image/jpeg`, `gif` `image/gif`, `webp` `image/webp`, `ico` `image/x-icon`, `woff` `font/woff`, `woff2` `font/woff2`, `ttf` `font/ttf`, `otf` `font/otf`, `wasm` `application/wasm`; anything else `application/octet-stream` (V2).
- Fails:
  - In production, a `dist` without `index.html` panics: `app.WebApp: index.html missing from the web export` (V6).
  - Elsewhere it logs `app.WebApp: no web export` once, and every web app request gets `503` `apierror.Unavailable`, detail `web app not built`: a directory without `index.html` is not an export, and nothing in it is served (V6).
  - An export over 32 MiB or 10,000 files panics, naming the bound (V7).
  - A path that leaves `dist` names no file: an unclean path is answered `404` before the router (app/app.go:243-251), and files are found by exact key among those read at startup (V8).
- Bounds: 32 MiB and 10,000 files, held for the life of the process. Both are chosen caps that stop a wrong `dist` at startup, not measurements of an export, whose real size is the client design's to measure. 32 MiB is the largest power of two that the memory budget of an app also serving a connector leaves; "Scaling", "Memory", has the working. 10,000 files caps what the byte count leaves out, each file's record: a path key, a 34-character `ETag`, a content type and a slice header, about 200 bytes by estimate, so 10,000 × 200 = 2 MB at most, 6% of 32 MiB. No per-request copy. An answer must be written within the server's 15 s `WriteTimeout` (app/app.go:257).
- Applies: one entry per app. The answers are public and read no cookie (V5).
- Tests: V1-V10, M1.
- Sources: `web.output: "single"` writes one `index.html` (build/ExpoConfig.d.ts:652-654 in https://registry.npmjs.org/@expo/config-types/-/config-types-58.0.3.tgz, read 2026-12-25). That `npx expo export --platform web` writes `dist/`, that every route falls back to `index.html`, whether `index.html` holds inline scripts, and whether react-native-web needs `'unsafe-inline'` for styles are not verified (docs.expo.dev search summaries); the hashes cover inline scripts either way, and the client design's browser test fails on any policy violation.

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
| `auth_client_id` set with neither `app.WebSignIn` nor `app.WebApp`, and with no `app.AppSignIn` or with an `app.Page` (changed: today the check looks for `app.WebSignIn` alone, app/router.go:561-562) | `auth_client_id is set but the routes have no app.WebSignIn entry`, today's text |
| Either entry with no `auth.Service` | `app.WebApp requires auth.NewService in the service list` (or `app.AppSignIn …`) |
| Either entry with `auth_client_id` empty | `app.WebApp requires auth_client_id: web sign-in is off` (or `app.AppSignIn …`) |
| `app.AppSignIn` with `auth_app_redirect_uri` empty | `app.AppSignIn requires auth_app_redirect_uri` |
| A second entry of one kind | `app.WebApp is registered twice` (or `app.AppSignIn …`) |
| A nil `dist`, or one that returns nil | `app.WebApp needs a dist function that returns a file system` |
| Either entry without `&auth.Session{}` in `models` | `app.WebApp requires &auth.Session{} in the models` (or `app.AppSignIn …`) |
| `app.AppSignIn` without `&auth.Handoff{}` in `models` | `app.AppSignIn requires &auth.Handoff{} in the models` |
| With `app.WebApp`, a route that answers `GET /signin` | `/signin is the web app's sign-in screen and is already answered by a route` |
| With `app.WebApp`, an `app.MCP` path that holds `{` (delegated) | `app.WebApp needs a fixed app.MCP path: <path> holds a variable` |
| A route that answers one of **Routes**' paths | `<path> is already answered by a route on the router` (the wording at app/router.go:636) |

- Inputs: the routes, services and models `main.go` passes to `NewApp`.
- Does: each mistake panics at startup; the route clashes are probed as the callback's is today (app/router.go:633-638) (S19, N8). Under the changed first row, an app with `auth_client_id` set starts with only `app.WebApp`, and with only `app.AppSignIn` when it has no page (S19, N8). One with `app.AppSignIn`, a page and neither of the other two does not: a page's `BeginWebSignIn` would send a browser to a callback that is not mounted (**Routes**), a page is the only caller that reaches it without a token, and startup cannot see whether a page calls it (N8).
- Fails: None beyond the panics.
- Bounds: None, because the checks run once.
- Applies: an app with either entry.
- Tests: S19, N8.
- Sources: app/router.go:556-563, :630-638; pkg/auth/websignin.go:46-50 (`BeginWebSignIn` checks only that `auth_client_id` is set).

**`postgres.Service` additions** (in pkg/postgres/service.go)
- Is: `Update` runs `db.Model(model).Where(conds...).Updates(values)` and returns `RowsAffected`. `DeleteReturning` runs `db.Clauses(clause.Returning{}).Where(conds...).Delete(rows)`, fills `rows`, a pointer to a slice, with the deleted rows and returns their count.
- Inputs: `conds` as `Delete` takes them. `values`: column names to values; an empty map changes nothing and returns 0.
- Does: one statement each, written to the whole approved contract of docs/superpowers/specs/2026-12-24-postgres-errors-and-conditions-design.md (delegated): `checkConds` runs first; the gorm call runs on a marked context through the one place the other statement methods end (that design's **The not-run line**, :76-84; `run` in its build, pkg/postgres/service.go:169-180 on branch `claude/sleepy-babbage-yagb39-pgerrors-code` at 8ef09dc); and every error is `wrap`ped (Q1, Q2).
- Fails: an error that ran no statement, such as a failed begin of gorm's default transaction, which both methods open, logs one `postgres call failed` line with the error's kind; a statement that failed is logged once by the query log and not again. pkg/auth adds no line of its own for either (Q1, Q2). A condition `checkConds` refuses returns its error with no statement. No condition at all is gorm's own refusal, `WHERE conditions required`, returned wrapped, with no row changed (Q1, Q2). A database error is returned wrapped. None is retried.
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

- Load. The design point is 10 people (the pages design's figure, docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md:840), each sending at most one signed-in request a second at peak: 10 requests a second; ten times that is 100. The rest are estimates at the same point (delegated). Sign-ins: the pages design's 10 a day (the owner's figure, :839-840) now start 10 sessions a day, 100 at ten times, against 60 exchanges a minute. Page loads: 10 a person a day by estimate, so 100 a day and 1,000 at ten times. A web app request costs one in-memory lookup, one `ServeContent` (a `304` when the `ETag` matches) and one request log line (pkg/http/middleware.go:126-150); no Postgres, no slot, no copy. Files and bytes per first load are not known until an export exists: the client design measures them (files, total bytes, largest file) and states them in its own "Scaling" against this design's two bounds, the 32 MiB and 10,000-file cap (**`app.WebApp`**) and the bytes one answer can carry to a slow reader ("What breaks first"); a file over that is named there with what covers it, the host's edge shown to compress or buffer, or a split export.
- Hot path. A signed-in request adds one primary-key read. The probe measured 105 µs a read, averaged over 2,000, against 200,000 rows on a local PostgreSQL; the network to a hosted Postgres is extra and not measured here. `connect` sets no pool limits (pkg/postgres/service.go:127-142), so `database/sql` keeps its default of 2 idle connections (`defaultMaxIdleConns`, database/sql/sql.go:960 in Go 1.25.0, the toolchain go.mod:3 names). A third concurrent query opens a connection and closes it afterwards, each costing a TCP, TLS and auth round trip to the hosted Postgres, not measured here, held inside a session-limit slot and bounded at 32 by it. This design sets no pool limit (delegated); "Needed from the server-limits design" names who does.
- Writes. At most one row change per session per touch interval: 10 people × the session cap (**Lifetimes**) = 200 an hour, 0.056 a second; at ten times, 0.56. A sign-in writes one insert and one trim, plus two sweep statements at most hourly.
- Rows. `auth_sessions`: at most the session cap per subject once starts settle (**Start a session**), so 200 rows for 10 people, 2,000 at ten times. The probe's 200,000 rows took 44,523,520 bytes with indexes, 223 bytes a row, so 2,000 rows are about 0.45 MB; a row's columns hold at most 32 + 255 + 8 + 320 + 24 = 639 bytes. In total the rows are at most the session cap times the subjects with a live session, and sign-up is open (CLAUDE.md:45), so the subjects are not capped. A row needs a completed Google sign-in, and more than 20 rows need another Google account. The rate ceiling is the exchange limit: 60 a minute × 1,440 minutes × 30 days, the longest a row of either kind stays valid (**Lifetimes**), is 2,592,000 rows per instance, about 578 MB at 223 bytes a row. An expired row stays until a sign-in's sweep removes it (**Sweep**); at that rate a sweep runs every hour, so at most 60 × 60 = 3,600 expired rows, 0.8 MB, wait for one. That takes 2,592,000 / 20 = 129,600 distinct accounts signing in at the full limit for 30 days, a flood that also turns every real sign-in `unavailable` and so is seen. If the store fills, inserts fail, sign-ins end `unavailable`, and live sessions keep reading. No total cap is added (delegated); what cuts the rate per caller is the per-caller limit "Needed from the server-limits design" lists, and the hosting design states its Postgres plan's storage against the size at ten times the design point and the worst-case size. `auth_handoffs`: a row needs a completed Google sign-in, the exchange limit admits 60 a minute, and a due sign-in sweeps hourly, so at most 60 × 60 + 60 = 3,660 rows per instance, about 2.4 MB at 658 bytes a row (32 + 255 + 320 + 43 + 8).
- Reads are bounded: every statement is by primary key, by `subject` under the cap, or a range on an indexed `expires_at`; none uses `Find` without a key. The one statement with no index to serve it is sign-out everywhere's handoff delete: `auth_handoffs` has no subject index, so it scans the table, within the `auth_handoffs` bound above.
- Memory. The export is held once, live for the life of the process, at most 32 MiB (**`app.WebApp`**). The 400 MiB `GOMEMLIMIT` that the deploy guide sets on a 512 MiB host serving a connector (docs/BEST_PRACTICES.md:219-229) is not free: the approved connector budget counts live bytes twice for the heap goal and already claims 318.4 MiB of it for the framework's B2 shapes, 2 × 152.8 MiB live plus a 12.8 MiB baseline (docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md:141-146). The export is live bytes too, so what is left for it is (400 - 318.4) / 2 = 40.8 MiB; 32 MiB is the largest power of two under that, and the sum is 318.4 + 2 × 32 = 382.4 MiB. An app's own tools can measure above the B2 shapes, and `mcptest.RequestHeap` measures a process that holds no export (pkg/mcp/mcptest/heap.go:77-80), so the rule for an app with both `app.MCP` and `app.WebApp` is: `Heap.Bound()` plus twice the export's bytes is at most 400 MiB. docs/BEST_PRACTICES.md:219-229 and pkg/webapp/CLAUDE.md gain it, and the `app.WebApp: web export loaded` line gives the bytes. M1 is the measurement. The round-1 probe ran B2 with a 32 MiB block held live: `GoalPeak` 201.0 MiB, and `Bound()` 338.7 MiB with a 48.8 MiB `Baseline`, which holds the block once (pkg/mcp/mcptest/heap.go:34), so 338.7 + 32 = 370.7 MiB. That machine was not quiet: `PeakLive` ranged from 3.37 to 4.50 MiB over five runs and one run failed B2's own `PeakLive` check, so M1 is run as B2 is, alone on a quiet machine. An app without a connector sets no memory limit under the guide; the cap alone bounds its export. The export's real size is the client design's to measure and budget.
- Locks. The session limit's count and the last sweep time each sit under a mutex; nothing else in this design is mutable after startup.
- What breaks first. Postgres latency: the 32 slots fill and further signed-in requests get `503` at once (**The session limit**'s working); if Postgres hangs, the requests holding the slots end in `504` at the budget ("Failure and rollback"). Next, a slow reader of a large file: an answer must finish within 15 s, which at 1 Mbit/s is 15 × 125,000 = 1,875,000 bytes; a larger file to a slower reader is cut, and a browser fetches a cut script whole again. So 1,875,000 bytes is each file's budget, which the client design holds its export to ("Load"). The framework does not compress ("Decisions"); behind a host's buffering proxy the reader is the proxy. Whether the chosen host's edge buffers and compresses is the hosting design's to state.
- Needed from the server-limits design (owner, ruling Q8). This design waits for none of it to merge; thetraveler's first public deploy waits for all of it (**The check deploy**, "Delivery"). No such design is in docs/superpowers/specs at this revision, so this list is its input.
  - A per-caller limit on every route, public or not, applied ahead of the auth slot, so that a request it refuses takes no slot of **The session limit** and makes no query. A limit on the public routes in **Routes** alone does not do: the anonymous path to Postgres is on the other routes. There a 43-character `__Host-session` value sent with `Sec-Fetch-Site: same-origin`, which a client that is not a browser sets freely, or an `sgs1_` value of the token's length, takes a slot and runs one read before its `401` (**Caller resolution**, the lookup's steps 2 and 3). `GET /auth/session`, both sign-out routes and every route of the app's own are such routes. A limit on every route is asked for, not one on lookups that end `401`: that one would sit inside pkg/auth and count outcomes, where this is one limiter in `pkg/http` that also covers the public routes, which this design bounds only by input size, the exchange limit and the session limit. It must bound a caller's requests in flight below the 32 slots as well as its rate: when Postgres is slow a low rate fills the slots (**The session limit**, Bounds), so a rate alone does not keep one caller from answering every signed-in person `503` `sign-in check busy`. That count is held until the request's handler has returned, not until its answer is written or cut (delegated; "Decisions", the round-3 ruling on SCL-9). `Buffered` runs the handler on a goroutine of its own and answers `504` when the request's context is done, at the budget or when the client goes away, while that goroutine runs on (pkg/http/middleware.go:188-189, :223, :267-278), and the auth slot sits inside the timeout slot (app/app.go:146-154). So a request cut that way still counts against its caller while its handler goroutine runs, and is released when that goroutine returns. How that design does it is its own call: the limiter inside the timeout slot, between it and the auth slot, or `Buffered` reporting the handler's end to a limiter outside it. That design also carries the test: a request cut at the budget with its handler still blocked counts against its caller, and stops counting when the handler returns. How a caller is told apart behind the host's proxy is that design's to state.
  - The connection and header limits, which reach web app answers although they skip the request buffer.
  - Any change to `WriteTimeout`, which is the web app's only time bound.
  - Pool limits for `pkg/postgres`, set once for every app: a maximum open under the host's connection ceiling, which the hosting design states, an idle count that covers the 32 slots, and an idle time.
  - A deadline on a `pkg/postgres` call, which turns a hung statement into `unavailable` ("Failure and rollback").

## Infrastructure and dependencies

- Services: none new. Postgres, which every app already requires (app/app.go:76-79), is now on the path of every signed-in request, sign-in and sign-out, and holds the two new tables ("Data model and migrations"). WorkOS as today: one authorize redirect and one `authenticate` call per sign-in, the same two a page sign-in makes; the Google OAuth client stays in the WorkOS dashboard (pkg/auth/CLAUDE.md:197).
- Build: the web export is made by `npx expo export --platform web`, which needs Node, when the deploy image is built, and is carried in the image beside the binary; the client and hosting designs own that step. Without it production panics (**`app.WebApp`**, Fails). `go build` and the Go tests need no Node.
- Existing keys an app with only the new entries must set, as today: `auth_provider`, `auth_issuer` and `auth_resource`, which `NewService` requires with or without a connector (pkg/auth/config.go:42-64), and `auth_client_id`, `auth_api_key` and `auth_web_secret` (pkg/auth/config.go:109-129). Both callbacks are served from `auth_resource`'s origin (pkg/auth/config.go:100).
- Libraries: `golang.org/x/net v0.57.0` (`html`), already in the build as an indirect dependency (go.mod:129). No other.
- Cost: $0 for what this design adds, WorkOS staging and CI; it does not price the host or the database, which are the hosting design's (delegated). WorkOS staging is free with no card (https://workos.com/docs/authkit/environments, read 2026-12-25); AuthKit is free to 1,000,000 monthly users (https://workos.com/pricing, read 2026-12-25). `POST /user_management/authenticate` admits 10 a minute per email (https://workos.com/docs/reference/rate-limits, read 2026-12-25), above one person's sign-ins. Switching off: "Failure and rollback", Rollback.
- What the hosting design must show, at $0 with no card and no recurring manual step (owner), for the delegated choice of one Render free web service and Neon free Postgres: up to 32 Postgres connections for sessions (**The session limit**) plus the app's own queries; two new tables, whose sizes at ten times the design point and at the worst case are in "Scaling", "Rows"; an export of up to 32 MiB held in memory and served uncompressed, so the host's outbound bandwidth and instance-hour limits are stated against the page-load estimate ("Scaling", "Load"); a database that neither expires nor pauses in a way that needs a person to restore it (goal 6); and a second database for **The check deploy** ("Delivery"), at $0 with no card: where it lives and, if it shares a Postgres server with a deploy in use, its connections counted against that server's ceiling. An app reads its database's name from `POSTGRES_DATABASE` (the config struct at main.go:34-41, which an app copies), so a second database on one server needs no code. That Neon's free plan gives a second database is not verified: this work's hosting research did not read it, and reading https://neon.com/docs/introduction/plans verifies it.
- CI: the Postgres service runs inside the existing `verify` job on `ubuntu-latest` (.github/workflows/ci.yml:10). That standard runners cost a public repository nothing is not verified here (GitHub's billing page was not read; reading it verifies it); the account's Actions budget is $0 (owner, 2026-12-03), so a run stops, not bills.
- One-time owner steps: add `<auth_resource's origin>/auth/app/callback` to the WorkOS dashboard's Redirects, beside the web callback's; a redirect address must match a configured one (https://workos.com/docs/reference/authkit/authentication/get-authorization-url/redirect-uri, read 2026-12-25). Run D0 on the phone, then the checks **The check deploy** lists. The check deploy's database is made once and dropped once per check run (**The check deploy**, Bounds and Applies, which name two runs at most); whether by hand or through the host's API is the hosting design's to state.
- Secrets: none new. `auth_api_key` and `auth_web_secret` are held in the host's environment and rotated as pkg/auth/CLAUDE.md:193-197 says. Rotating `auth_web_secret` also ends phone sign-ins started within the app state lifetime (**Lifetimes**); sessions outlive it, since a session id is random, not sealed. No sealing key is committed: every test makes its own.

**Config keys**

| Element | Is | Inputs | Does | Fails | Bounds | Applies | Tests | Sources |
|---|---|---|---|---|---|---|---|---|
| `auth_app_redirect_uri` (YAML `auth.app_redirect_uri`; not a secret; no default) | **The phone's return address**. | A string; empty means phone sign-in cannot be registered. | Read once by `NewService`; the phone start's error redirect and the phone callback's redirects use it verbatim (N2, N3, N4). | `NewService` panics, naming the key, unless it parses as a URL whose scheme matches `^[a-z][a-z0-9+.-]{0,31}$` and is none of `http`, `https`, `javascript`, `data`, `file`, `about`, with no query and no fragment, at most 200 bytes (N8). | 200 bytes, a chosen cap, short enough to log whole. | With `app.AppSignIn`; set in the app's `config.yml`, or per host by an `env` tag the app gives the field. | N2, N3, N4, N8 | pkg/auth/config.go:109-139 (how the other sign-in keys are read). |

The export's directory is not a framework key: the app passes `dist` (**`app.WebApp`**).

## Security

- Callers: **Routes** names each route's caller. The connector's route takes only a connector token, as today (S22).
- A cookie request from another site. Two layers, each sufficient: the cookie is `SameSite=Strict`, and every cookie-authenticated request must carry `Sec-Fetch-Site: same-origin`, which script cannot set; a browser too old to send it is refused (**Caller resolution**, Sources, for both). The request's media type is not a layer: a body with no `Content-Type` binds as JSON (pkg/http/codec.go:34-37). `CORS` never sends `Access-Control-Allow-Credentials` (pkg/http/middleware.go:320-339).
- Script. The session cookie is `HttpOnly`; the web app's policy admits only its own files and the inline scripts hashed at startup. The phone's token is never in a URL: it travels once, in **`POST /auth/app/token`**'s body.
- At rest. Session ids and handoff codes are stored as SHA-256 hashes; a copy of the database signs nobody in.
- Session fixation and replay: **The web callback with web sessions on**.
- The handoff. A code is useless without the verifier the starting app kept, is spent by its first redemption attempt, right or wrong, unless the server fails (**`POST /auth/app/token`**, Does 4), and lives the handoff lifetime (**Lifetimes**). A callback address replayed in another person's browser hands that browser a code bound to the attacker's challenge, which the victim's app never asked for and cannot redeem.
- Another app on the phone (owner, 2026-12-03: named, not closed). An app can open the start with its own challenge in a sign-in sheet; iOS asks the person first: "the operating system shows a modal view telling them which domain the app is authenticating with and asking whether to proceed" (https://developer.apple.com/tutorials/data/documentation/authenticationservices/aswebauthenticationsession.json, the data file behind Apple's `ASWebAuthenticationSession` reference, read 2026-12-25). It is not seen on a device here; D1's run shows whether the prompt appears. A web page cannot open the start from a current browser: its navigation carries `Sec-Fetch-Site: cross-site`, and the start refuses it. That check is depth only: a page's author can fetch a sealed state from the start with a client of their own and link a person straight to WorkOS. Either way the code goes only to the configured address, bound to the challenge of whoever started the flow, so the author gains nothing without something on the phone that receives that address and holds the verifier, which is the named risk again. That is why D2's fallback may drop the check.
- Another project in Expo Go. With an `exp://` return address, the app that receives it is Expo Go itself, which every person using this flow has installed. The sheet matches only the scheme of the address it was given (**The phone's return address**, Sources), so any project running in Expo Go on that phone can open the start with its own challenge, receive `?code=` and redeem it with its own verifier. The proof key does not help, since that project is the starting client. Nor is the iOS prompt known to tell that project from the real app: Apple's reference, quoted under "Another app on the phone", says the prompt names the domain and says nothing of what it calls the app. That it calls both Expo Go, the installed app that opens the sheet, is not verified; the prompt's text, read during D1's run, settles what it calls the real app. So here the named risk needs no second App Store app: it needs the person to open someone else's project in Expo Go, from a link or a QR code, on a phone whose Safari is signed in to Google, and to tap through the prompt. What Expo Go will open, read on 2026-12-25 from the source files of Expo's two pages (docs.expo.dev itself is not reachable from this session): on a physical iOS device "Expo CLI and Expo Go must be signed in to the same Expo account", a check that applies "only to a project served from a development server", and "published updates are unaffected" (https://raw.githubusercontent.com/expo/expo/main/docs/pages/troubleshooting/expo-go-sign-in-required.mdx, "Why this happens"); and a QR code or link made for an EAS Update with the default `exp` slug targets Expo Go (https://raw.githubusercontent.com/expo/expo/main/docs/pages/more/qr-codes.mdx, "Base query parameters"). So the account check closes the development-server route and leaves another account's published update as the route. That is read, not tried: opening another account's update in Expo Go on the phone verifies it. This design does not close the risk, and nothing short of an address that only the app can receive does. What bounds it: the session it yields is an ordinary app session, ended by sign-out everywhere and by the app absolute expiry, which is 30 days for this reason (**Lifetimes**), and it reaches only what the ownership rule gives that subject (CLAUDE.md:45-47), which in an app with sharing includes what other people shared with that person. This is the delegated Expo Go decision's cost ("Decisions", the Expo Go line's Accepts). What a deploy in use waits for because of it: **The check deploy**, Does 4.
- The token on the phone. The client design owns where the token is kept. Under Expo Go the keychain is Expo Go's. `expo-secure-store`'s source says that "Expo Go overrides it to keep the items of each project separate", of the keychain service (ios/SecureStoreModule.swift:186-192 in https://registry.npmjs.org/expo-secure-store/-/expo-secure-store-58.0.4.tgz, read 2026-12-25); the override is in Expo Go, was not read, and how it tells two projects apart is not verified. The client design states it with a source or a device check. Until then a token read by another project is part of the same named risk, with the same bounds.
- The return address. The phone callback's failure redirects go to the configured address whoever asked, and a callback reached with a state this server sealed goes there with a code. Neither gives a page anything: a page can link to that address itself, and a code is bound to its starter's challenge. The client design's rule follows: the app reads a `code` only from the address its own `openAuthSessionAsync` call resolved with, never from a link that opened the app.
- Websockets: **Caller resolution**, Applies.
- A wrong `dist`: nothing is served from a directory without `index.html`, and no file under a dot-named segment is ever served (**`app.WebApp`**, Does 1 and Fails), so a `dist` that points at a working directory publishes neither `config.yml` nor a dot-file.
- Input bounds: each element's Inputs. Nothing a request sends reaches a redirect target or a problem's detail, except the validated return path in a `Location`. Two things a request sends reach a log line, both as today: its path, which the request log writes as the client sent it unless a page replaced it (pkg/http/middleware.go:136-139), and a callback's `error` value, logged as itself only when it is 1-64 bytes of `[a-z_]` and as `other` otherwise (`loggedError`, pkg/auth/webcallback.go:150-163, called for the web callback at :114-115 and for the phone callback by **`GET /auth/app/callback`**, Does 2) (G1).
- Anonymous cost: a value of the wrong shape costs no query; a well-shaped one costs one read under **The session limit**; no anonymous request makes the server call WorkOS without a flow cookie or sealed state this server made, and those calls are under the exchange limit. The per-caller limit that ends this is the server-limits design's, asked for on every route ("Scaling", "Needed from the server-limits design"). Until its build is in the deployed binary, one anonymous caller can hold the 32 slots with well-shaped random values, or spend the 60 shared exchanges a minute with one sealed state and made-up codes. That exposure is not accepted for a deploy in use (owner, ruling Q8; **The check deploy**).
- Caches: `Cache-Control: no-store` is on every answer `SessionMiddleware` gives or passes on (**Caller resolution**) and on every answer of this design's `/auth/` handlers (**Routes**). Web app files carry no personal data.
- Logs: the request log holds the method and path, never the query (pkg/http/middleware.go:126-150), so codes and states in callback queries are not logged. This design's lines are the fixed messages in its elements, and the one value they take from a request is a callback's `error` ("Input bounds"); none holds a session id, token, code, verifier, state, subject or email (G1).

Personal data:

| Data | Stored | Sent | Logged | Kept |
|---|---|---|---|---|
| Subject (WorkOS `user.id`) | `auth_sessions`, `auth_handoffs` | to the person, in `/auth/session` and the token answer | no | A session row: until sign-out, or until the first lookup or sweep after it expires. A handoff: until it is redeemed, or until the first sweep after it expires. **Sweep** runs only inside a sign-in, so with no further sign-in an expired row stays, unread, without limit. An app that drops the entries drops the tables ("Failure and rollback", Rollback). |
| Email | the same two tables | to the person, in the same two answers | no | the same |
| Session id, handoff code | as SHA-256 only | once, in the cookie, the redirect or the token answer | no | the same |

## Failure and rollback

| Failure | What happens | Test |
|---|---|---|
| Postgres down | Signed-in requests get `503` and keep their cookie; sign-ins end `unavailable`; web app files and connector callers are unaffected while the process stays up. A process started while Postgres is down stops at startup (`connect` and `RunMigrations` end in `logger.Fatal`, pkg/postgres/service.go:103-110, :133-139), so once the host has stopped the idle process nothing is served until Postgres is back. | S17, S4, N4, V5 |
| Postgres slow or hung | **The session limit** fills: the requests holding its 32 slots end in the `504` problem at the budget, and further signed-in requests get `503` at once. | S17 |
| Postgres hangs during a callback's session start or handoff insert | `Buffered` cuts the request at the budget (app/app.go:187-201) and the browser, or the phone's sheet, gets the `504` problem. No session cookie and no code leave the server, since the buffered answer is dropped. A row the statement later writes is held by nobody and idles out or is swept; the person starts again. Accepted, not bounded here (delegated): `postgres.Service` takes no context (pkg/postgres/service.go:15-26). | S4, N4 |
| WorkOS down | Live sessions keep working, since a lookup calls nothing outside; new sign-ins end `unavailable`. | S23 |
| The host stops the idle process, or restarts it | Nothing in memory is needed: expiry is a timestamp read at lookup, the limits start empty, and the first sign-in sweeps. | S6, S18 |
| Insert done, trim or sweep failed | The sign-in succeeds; the next start trims, the next due sign-in sweeps. | S13, S18 |
| A page's `SignedIn` ran, the session start failed | The person lands on the page's path, signed out of the web app; one more click signs them in and does not run the page's action again. | S14 |
| Sign-out everywhere: the handoff delete failed | `503`; nothing has changed, and a repeat runs both. | N10 |
| Sign-out everywhere: handoffs deleted, the session delete failed | `503` with the cookie kept. The caller's own session is still there, so the repeat passes the auth slot and finishes. | S12, N10 |
| A redemption's session insert failed | The transaction rolls back, the handoff with it: `503`, and the phone may redeem again within the handoff lifetime. | N5 |
| The handoff or token answer is lost on the way | The handoff expires and is swept; a session nobody holds idles out; the person signs in again. | N5 |
| The export is missing | **`app.WebApp`**, Fails. | V6 |

Rollback. Reverting §2 or §1, or an app dropping its entries, leaves both tables in place: AutoMigrate drops nothing, and a table whose entry is gone is unread.
- A release that leaves the app with none of `app.WebSignIn`, `app.WebApp` and `app.AppSignIn` also clears `auth_client_id`, in the YAML or in the host's variable: with the key set and none of the three, startup stops with **Registration mistakes**' first message, which names the key (R1). A release that keeps any of the three keeps the key, because the third row stops an app that has a new entry and no key (S19, N8). So reverting only §2, which drops `app.AppSignIn` and keeps `app.WebApp`, leaves the key set, and that app starts (S19). Reverting a framework part stops such an app compiling until its entries are removed, so it is the same release.
- Cookies and tokens already issued are refused as any unknown credential is (R1; N9 for a token in an app that keeps `app.WebApp`).
- A flow in flight returns to a callback that is no longer mounted and meets the auth slot's `401` problem, in the browser or in the phone's sheet; the person closes it and starts again. In an app that keeps `app.WebSignIn` the web callback is still mounted, and a version-2 flow ends `expired` through `Failed` (S16). A flow lives 10 minutes at most.
- R1 is the test: an app with neither entry and `auth_client_id` unset, the configuration the rollback leaves, over a database that already holds both tables with live rows. A request carrying a live session cookie, and one carrying a live `sgs1_` token, are answered exactly as today's tests expect. `GET /auth/web/callback` and `GET /auth/app/callback`, each with the query a flow in flight would bring, get the auth slot's `401` problem. The same app with `auth_client_id` left set panics with the first row's message. Last, the entries are registered again over the same database, and the cookie and the token made before the rollback are accepted.
- Rolling forward again finds the rows, still valid until they expire (R1).
- An app that drops the entries for good drops both tables (`DROP TABLE auth_sessions, auth_handoffs`): they hold subjects and emails, and nothing sweeps them any more. pkg/auth/CLAUDE.md says so.

## How we'll know it works

Every test below is a Go test that runs in the `verify` job, with four exceptions: M1 and C1 are run by hand and recorded in the PR; the `claude plugin validate --strict` half of P1 runs in the `plugin` job (.github/workflows/ci.yml:22-30); and the checks under the last heading are run by a person, each once but L3, which is read at the two points its line names. Phone and browser flows are driven at the HTTP level, with the headers a browser or the sheet would send, against **The fake WorkOS**; there is no macOS runner and no native build. Session tests use a clock the test moves and a real Postgres.

**CI Postgres** (in .github/workflows/ci.yml and pkg/postgres/postgrestest, new)
- Is: a service in `verify` (delegated): image `postgres:16-alpine`, port `5434:5432`, `POSTGRES_PASSWORD=password`, `POSTGRES_DB=simplegoapp_test`, and a `pg_isready -U postgres` health check, so the job's steps start only once Postgres accepts connections; `REQUIRE_POSTGRES=1` set on the test step; and `postgrestest.New(t testing.TB, log logger.Logger) postgres.Service`. The service's values are the ones `newTestService` already uses (pkg/postgres/service_test.go:21-35), so the existing tests pass once they stop skipping; the password is a throwaway for a container that lives for one job, and is already in that file.
- Inputs: `t`; `log`, the logger the returned `Service` writes to; the environment variable.
- Does: `New` connects to `localhost:5434` as user `postgres` with password `password`, uses `simplegoapp_test` only to create a database with a random name and to drop it at cleanup, and returns a `Service` on that database; the caller migrates its own models with `RunMigrations` (Q3, Q4).
- Fails: the port is closed: `t.Skip` with the start command, as today; with `REQUIRE_POSTGRES=1`, `t.Fatal`. `newTestService` gains the same rule, so under the variable no Postgres-backed test can skip (Q4).
- Bounds: the probe measured 32 ms to create a database and 56 ms to drop one, so 100 database-backed tests add about 9 s.
- Applies: tests only; pkg/auth's and `app`'s session tests and Q1-Q3 use it.
- Tests: Q3, Q4.
- Sources: .github/workflows/ci.yml:9-21 (`verify` has no service today, and its test step prints one line a package, :21, so its log cannot show a skip). If the Postgres-errors build has added the service first, §1 reuses it.

**The fake WorkOS** (in pkg/auth/authtest; `authtest/fakeworkos`, a `main`)
- Is: `authtest.NewWorkOS(clientID string) *WorkOS`, an `http.Handler` with `SetUser(id, email string)`, beside the token issuer (pkg/auth/authtest/issuer.go:1-4), which fakes a different WorkOS surface; and `go run ./pkg/auth/authtest/fakeworkos -addr :9100 -client-id client_test`, a few lines serving the same handler for the client design's browser tests.
- Inputs: the client id; the current user, `user_01TEST` and `user_01TEST@example.test` until `SetUser`; request bodies up to 64 KiB, the cap the callback puts on WorkOS's answers (`maxExchangeAnswer`, pkg/auth/webcallback.go:23), reused: the bodies the fake reads, the exchange's five strings (pkg/auth/webcallback.go:198-204) and `/_fake/user`'s two, are far under it.
- Does: `GET /user_management/authorize` answers `302` to the request's `redirect_uri` with a fresh `code` and the given `state`, remembering the code and `code_challenge`. `POST /user_management/authenticate` answers `{"user":{"id":…,"email":…}}` when `client_id` matches, `client_secret` is set, the code is known and unused, and S256 of `code_verifier` equals the challenge. The `main` adds `POST /_fake/user` with `{"id","email"}` (F1).
- Fails: `400` for any failed check; never `5xx` (F1).
- Bounds: test only; codes are kept in memory for the app state lifetime (**Lifetimes**): no flow of either kind lives longer, so an older code could not be redeemed anyway.
- Applies: the full flows of S and N, and the client design's browser tests. A case that needs a scripted answer, a `4xx` or `5xx` from the exchange, a hang or stall, or a `user.email` that is not a string, uses one of the two scripted doubles ("Fit with existing features", "Duplication, named"); a 256-byte `user.id` and a 321-byte email are `SetUser` values.
- Tests: F1.
- Sources: app/pages_helpers_test.go:133-152 (the existing double, which stays).

**Web sessions (§1)**
- S1: a click on `/auth/web/start?return=/trips/1` answers `302` to the fake's authorize address with `provider=GoogleOAuth`, the web callback as `redirect_uri` and an S256 challenge, and sets a version-2 `__Host-signin`; a missing, repeated, 513-byte or unsafe `return` becomes `/`.
- S2: the start with any of the four click headers missing or wrong answers `303` to `/signin?error=restart&return=%2Ftrips%2F1` and sets no cookie.
- S3: a full sign-in through the fake ends in `303` to `/trips/1` with **The session cookie** exactly as written; one `auth_sessions` row holds the id's hash, kind `web`, the subject and email; the app's result is not called.
- S4: each version-2 failure after the flow cookie opened (WorkOS `error`; a `4xx` and a `5xx` from the scripted double; the exchange limit full; Postgres stopped; a 256-byte `user.id`) answers `303` to `/signin?error=<reason>&return=…` with no session cookie and no row; an expired, altered or missing flow cookie answers `303` to `/signin?error=expired` in an app without a result, and today's `Failed` path in one with a result; a version-1 cookie that opens, in an app without a result, answers `303` to `/signin?error=expired` with the flow cookie cleared, no request at the double and no panic logged; with the session insert stalled past the budget, the callback answers the `504` problem with no session cookie; a 255-byte `user.id` signs in; an email that is a number, or 321 bytes, signs in with `email` empty.
- S5: with a live cookie, a `GET` and a `POST` carrying `Sec-Fetch-Site: same-origin` reach the handler with the subject and answer with `Cache-Control: no-store`; the header missing, `none`, `same-site` or `cross-site` gets `403` with the cookie kept and no query; a cookie of 42 or 44 characters, a non-base64url one, and two cookies get `401` with no query; no cookie gets today's `401`.
- S6: a web session is live one second before `expires_at` and gets `401`, its row deleted and its cookie cleared, at it; touched hourly it still ends 30 days after its start; untouched it ends after 7 days; a row whose `expires_at` moved on between the lookup's read and its delete is kept; with the delete of an expired row failing, the answer is still `401` and the error is logged.
- S7: no row change within an hour of `last_seen_at`; at one hour, one change setting `last_seen_at` and `expires_at` = the earlier of start + 30 days and now + 7 days; 16 concurrent requests change the row once and all succeed; a failing touch still serves the request.
- S8: with an `Authorization` header present the cookie is ignored; two headers, an empty value, a space in the value, another scheme and an 8,193-byte value get today's `401`s with no session query; a connector token is verified as today.
- S9: a web session's id sent as an `sgs1_` bearer, and a phone session's id sent as the cookie, get `401`.
- S10: `GET /auth/session` answers the body and type as written for a cookie caller; a connector-token caller gets `email` empty; no caller gets `401`.
- S11: sign-out answers `204`, deletes the row and clears the cookie, and the same cookie then gets `401`; a connector-token caller gets `403`; with Postgres stopped it gets `503` and keeps the cookie.
- S12: sign-out everywhere deletes every session of the subject, both kinds, and leaves another subject's; `204`; with the session delete failing it answers `503` with the cookie kept and every session still there, and a repeat answers `204` and leaves none.
- S13: a subject's 20th start leaves 20 rows; the 21st deletes the one with the oldest `last_seen_at`, whatever its kind; 16 concurrent starts leave at most 20; a failing trim still signs in.
- S14: with `app.WebApp`, a page's sign-in runs `SignedIn`, then sets the session cookie on its `303`; a failing `SignedIn` starts no session; a session start failing after `SignedIn` answers its path with no cookie and logs `auth: session not started`.
- S15: with a live web session, a page's `BeginWebSignIn` calls `SignedIn` and answers `303` to its path while the fake sees no request; `SignedIn` returning an error, panicking, and outliving its deadline each call `Failed(unavailable, data)` once and answer `303` to its path, the fake seeing no request; `SignedIn` returning `https://evil.example/`, `//evil.example` and `/\evil` answers `303` to `/`, and so does `Failed` returning an unsafe path; an expired, unknown or phone-kind session, and a stopped Postgres, go to Google as today; after sign-out it goes to Google.
- S16: an app with neither entry: a well-formed `__Host-session` cookie and an `sgs1_` bearer get today's `401`s; a version-2 flow cookie ends `expired`; an exchange answer whose `user.email` is a number signs in with no email log line; `BeginWebSignIn` behaves as today whether or not `WebCallback` was called; `NewService` with a nil `db` runs every existing test unchanged but for that argument.
- S17: with 32 lookups held open in Postgres, the 33rd request gets `503` `sign-in check busy` with no query, and one more once a slot frees is served; a lookup error gets `503` `sign-in check unavailable` with the cookie kept; with the limit full, a web callback ends `unavailable` and a sign-out gets `503`, each with no query.
- S18: the first sign-in after start deletes expired sessions and handoffs and leaves live ones; a second within the hour runs no sweep; one an hour later does; a failing sweep is logged and the sign-in succeeds; a dump of every goroutine's stack, taken after `NewApp` and again once a sign-in and a signed-in request have ended, holds no goroutine with a frame in pkg/auth or pkg/webapp.
- S19: each row of **Registration mistakes** for `app.WebApp` panics with its message, the connector path that holds a variable among them; an app with `auth_client_id` set and only `app.WebApp` starts, and in it `BeginWebSignIn` returns `ErrWebSignInOff` having written nothing while `WebSignInOn()` is true; one with none of the three entries panics with today's message; `EnableWebSessions` on a service built with a nil `db` panics with `auth: sessions need postgres`.
- S20: a callback that arrives carrying a `__Host-session` cookie issues a new id and never the one sent.
- S21: a callback replayed with the same cookie, `state` and `code` ends `expired` with one session in all; a flow cookie's value sent as a phone `state`, and a phone `state` sent as the flow cookie, end `expired`.
- S22: `POST /auth/web/start`, `GET /auth/signout` and `DELETE /auth/session` with a caller get `405`; with both entries and a connector, a live session cookie and a live `sgs1_` token on the connector's path get today's `401` with no session query, and a connector token works; that app's `GET /auth/session` answers a cookie caller and an `sgs1_` caller alike.
- S23: with the fake closed, a live session's request is served and a new sign-in ends `unavailable`.

**Phone sign-in (§2)**
- N1: the start with a 43-character challenge, with `Sec-Fetch-Site: none` and with the header absent, answers `302` to authorize with the app callback as `redirect_uri`, a 150-character `state`, the server's own S256 challenge and `provider=GoogleOAuth`, no cookie, and logs the header as `none` or `absent`.
- N2: `Sec-Fetch-Site` of `cross-site`, `same-site` or `same-origin` gets `403` and no redirect; a missing, repeated, 42- or 44-character, or wrong-alphabet challenge gets `303` to `<auth_app_redirect_uri>?error=invalid_request`.
- N3: a full flow through the fake: the callback answers `303` to `<auth_app_redirect_uri>?code=<43 characters>` with a handoff row holding the code's hash; the token route answers `200` with a 48-character `sgs1_` token, the subject, the email and `expiresAt` 30 days on; the handoff is gone, an `app` session exists, and the token reaches a guarded handler.
- N4: each callback failure (a `state` missing, repeated, 513 bytes, altered by one character, of version 2, or 10 minutes old; WorkOS `error`; `code` missing or 513 bytes, with no request at the fake; the exchange limit full; a `4xx` and a `5xx` from the scripted double; a 256-byte `user.id`; Postgres stopped; the session limit full) answers `303` to `<auth_app_redirect_uri>?error=<reason>` with no handoff; with `Sec-Fetch-Site: cross-site` and no `state` it answers as any request with no `state`; a callback replayed with the same `state` and `code` ends `expired` with one handoff in all; with the handoff insert stalled past the budget it answers the `504` problem, and no answer holds a `code`.
- N5: an unknown code, a second redemption, a wrong verifier, and the right verifier after a wrong one all get `400` `code is invalid or used`; a handoff is live at 59 s and refused at 60 s; of 16 concurrent redemptions one gets `200`; with Postgres stopped, or the session limit full, `503`; with the session insert failing once, `503`, the handoff still there, and the same code and verifier then get `200`.
- N6: a 1,025-byte body gets `413`; `text/plain` and no `Content-Type` get `415`; a non-JSON body, trailing data, an unknown field, a missing `code`, a missing `verifier`, a number for either, a 42-character code, a 44-character code, a 42-character verifier and a 129-character verifier get `400` `malformed body`; a 43-character verifier, a 128-character verifier, a body of exactly 1,024 bytes and `application/json; charset=utf-8` are accepted.
- N7: a phone session touched daily is live one second before 30 days from its start and `401` at it, and an untouched one ends at the same moment; a `sgs1_` value of 47 or 49 characters gets today's `401` with no session query.
- N8: each bad `auth_app_redirect_uri` (an `https` address, one with a query, one with a fragment, 201 bytes, no scheme) panics naming the key; each **Registration mistakes** row for `app.AppSignIn` panics with its message; an app with `auth_client_id` set and only `app.AppSignIn` starts, the same app with an `app.Page` panics with the first row's message, and that app with `app.WebSignIn` added starts; `EnableAppSignIn` on a service built with a nil `db` panics with `auth: sessions need postgres`.
- N9: with `app.WebApp` only, an `sgs1_` token gets today's `401` with no query and the `/auth/app/` paths are not mounted; with `app.AppSignIn` only, a session cookie is ignored.
- N10: sign-out with a phone token answers `204` and the token then gets `401`; sign-out everywhere also deletes the subject's handoffs, before its sessions; with the handoff delete failing it answers `503` and changes nothing, and a repeat leaves neither; started while a redemption's transaction is held open after its delete, it waits, and afterwards the subject has no session and no handoff.

**The web app (§1)**
- V1: every answer carries the policy with one hash per inline script of the fixture's `index.html`, `nosniff`, `Referrer-Policy: no-referrer`, `Cache-Control: no-cache` and the file's `ETag`; `If-None-Match` with it gets `304`.
- V2: a file's bytes come back with the table's type; an unlisted extension gets `application/octet-stream`; `HEAD` gets the headers and no body.
- V3: `/`, `/trips/42` and `/signin` get `index.html` with `200`; `/missing.js` gets the `404` problem.
- V4: `/v1/nope`, `/v2`, `/auth/nope`, `/.well-known/x`, `/health/x` and a path under the connector's get today's answers with and without a caller, never `index.html`; `POST /trips/42` gets today's answer; `GET` on a path an app route serves only for `POST`, and `HEAD` on one served only for `GET`, both outside **Reserved paths**, get `401` without a caller and `405` with one, never `index.html`.
- V5: web app answers need no caller, and a request carrying an expired or malformed session cookie still gets the file, with the cookie neither read nor cleared; with Postgres stopped they are served.
- V6: without `index.html`, production panics with the message; elsewhere one log line, and `/`, a `config.yml` placed in `dist` and a dot-file placed there each get `503` `web app not built`.
- V7: an export one byte over 32 MiB, and one of 10,001 files, panic naming the bound; a symlink in `dist`, and a file under a dot-named segment beside a real `index.html`, are not served; startup logs the export's files and bytes once.
- V8: over a real directory with `secret.txt` beside `dist` and a symlink to it inside, `/../secret.txt`, `/%2e%2e/secret.txt`, `/..%2fsecret.txt` and the symlink's path each get the `404` problem, and no answer holds the secret's bytes.
- V9: `testing.Benchmark` over `App.Handler()` with a writer that discards: a `GET` of a 5 MiB file allocates under 100 KiB a request, which an answer passed through `Buffered` cannot, since its writer copies the body (pkg/http/middleware.go:162-167).
- V10: `dist` is called once, after the config is loaded: a function that reads the app's config struct sees the loaded value.
- V11: `ReservedPaths` returns the four patterns, and a fifth with a connector; each compiles; without `app.WebApp`, a connector path that holds a variable comes back quoted.

**Postgres (§1)**
- Q1: `Update` returns 1 and changes the row, then 0 under the same condition; of 16 concurrent ones one returns 1; with no condition it returns an error and changes nothing; a lone string condition returns `ErrStringCondition`; at a closed port it logs exactly one `postgres call failed` line and returns a wrapped error, and a statement that fails logs no such line.
- Q2: `DeleteReturning` fills the slice with the deleted row and returns 1, then 0 and an empty slice; of 16 concurrent ones one gets the row; with no condition it returns an error and deletes nothing; at a closed port it logs exactly one `postgres call failed` line and returns a wrapped error, and a statement that fails logs no such line.
- Q3: AutoMigrate of each model on an empty database, `auth.Session` at §1 and `auth.Handoff` at §2, makes the columns and indexes "Data model and migrations" names; a second run changes nothing.
- Q4: with `REQUIRE_POSTGRES=1` and the port closed, `postgrestest.New` and `newTestService` fail the test, and without the variable they skip. `verify` sets the variable, so its green run is the evidence that no Postgres test skipped, the existing `pkg/postgres` tests on `simplegoapp_test` included.

**Shared**
- F1: the fake refuses a wrong client id, a missing secret, an unknown code, a used code and a wrong verifier with `400`, and answers the current user otherwise; `SetUser` changes it.
- G1: a capturing logger and a recorder run every S and N case, the Postgres service built by `postgrestest.New` with the same logger so that `pkg/postgres`'s lines are read too; no session id, token, handoff code, verifier, WorkOS code, sealed state, subject or email appears in a log line, and none appears in a response but in its own carrier; a phone callback whose `error` value is `MARKER<>`, or 65 bytes of `q`, logs it as `other` and logs none of its text, the cases the web callback's test already runs (pkg/auth/webcallback_test.go:321-322).
- G2: over the same run, every answer from a path under `/auth/` that this design's handlers or the web callback gave, and every answer `SessionMiddleware` refused or passed on, carries `Cache-Control: no-store`: the `302` and `303` of both starts and both callbacks, the token route's `4xx` and `503`, and the auth slot's `401`, `403` and `503` among them.
- M1, read by the reviewer as B2 is and not a CI gate (pkg/mcp/heap_bench_test.go:22-25): B2 run alone, on a quiet machine, in a process that holds a 32 MiB export loaded by `webapp.New`. It passes when `GoalPeak` is at most 400 MiB and `Heap.Bound()` plus the export's bytes, which `Baseline` already holds once, is at most 400 MiB. Its figures go in §1's PR.
- R1: "Failure and rollback", Rollback.
- P1: `go test ./plugins/...` passes with the rewritten lines, in `verify`; and `claude plugin validate --strict` passes on the marketplace and the plugin, in the `plugin` job.
- C1: recruiter builds and its suite passes against each PR's head through a local `go.work`, recorded in the PR.

**By a person, when The check deploy's Does 1-4 say (delegated)**
- L1, a browser against **The check deploy** ("Delivery"): a web sign-in ends on the return path, `GET /auth/session` shows the Google account's email, and a reload stays signed in.
- L2, read from thetraveler's go.mod and this repository's history: the commit go.mod names for the framework holds the server-limits build's merge, and thetraveler's deploy issue names that commit (**The check deploy**, Does 3).
- L3, read from thetraveler's `main.go`, and from the deploy's variables where the entry depends on one, at the commit a deploy that anyone uses is built from: its routes register no `app.AppSignIn`; or thetraveler's deploy issue names the **(owner)** line in "Decisions" that accepts the risk "Security" names under "Another project in Expo Go", beside D1's and D2's results. Read for the first public deploy, and again for the first later deploy whose commit registers the entry; each reading is recorded on the deploy issue before that deploy goes out (**The check deploy**, Does 4).
- D0, D1 and D2: **The phone's return address**. What runs after a failed D0: **The check deploy**, Does 2.

Evidence a reviewer sees: the `verify` job green with `REQUIRE_POSTGRES=1` set, so that no S, N, V or Q test skipped (Q4); the `plugin` job green (P1); M1's figures and each PR's note of C1; and, before thetraveler's first public deploy, what **The check deploy** records on thetraveler's deploy issue.

## Approaches

Signing in an app's own client:
1. Server-side sessions as rows, a first-party cookie for the web and an opaque token for the phone (picked). The server can end any session; script holds no credential; one Postgres read per signed-in request.
2. The client holds WorkOS's tokens and the API verifies them as it verifies a connector's. No session table, but a token script can read, no shared sign-in with pages, and WorkOS behaviour nobody could verify here. Withdrawn by the coordinator (delegated).
3. A sealed, stateless session cookie. No read per request, but sign-out everywhere needs a server-side list anyway, and a stolen cookie lives to its expiry.
4. No phone sign-in: the phone uses the web app in its browser. Nothing of §2 to build, and it is what a failed D0 or D1 falls back to. Not picked: the owner ruled a phone itinerary that reads offline (2026-12-03), and the web app keeps API data in the tab's memory only (owner, 2026-12-03), so in a browser the phone shows nothing offline.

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

- §1, one PR, web sessions with `app.WebApp`. Needs the build of docs/superpowers/specs/2026-12-24-postgres-errors-and-conditions-design.md merged first. Ships: the `postgres.Service` additions and `postgrestest`; **CI Postgres**; `auth.Session`; the third `NewService` parameter; `SessionMiddleware`, `EnableWebSessions` and everything they serve; `pkg/webapp`, `app.WebApp` and `app.ReservedPaths`; **The fake WorkOS**; **The rule lines**. Tests: S1-S23 less the phone cases §2 lists, V1-V11, Q1-Q4 with Q3 for `auth.Session`, F1, G1, G2, R1's web part, M1, P1, C1. R1's web part is everything in R1 but the live `sgs1_` token, the `auth_handoffs` table and `GET /auth/app/callback`. S15's phone-kind case runs here: it needs only an `auth_sessions` row of kind `app`, which the test inserts. Serves goals 3 and 4 in full, and goals 1, 5 and 6 for web sessions.
- §2, one PR, phone sign-in, after §1. Ships: `auth.Handoff`, `auth_app_redirect_uri`, `EnableAppSignIn` and `app.AppSignIn`, the three `/auth/app/` routes, the **App session token** path of **Caller resolution**, and the handoff statements of sign-out everywhere and **Sweep**. Tests: N1-N10, the phone cases of S9, S12, S13, S18, S21 and S22, Q3 for `auth.Handoff`, G1 and G2 again, R1 in full, C1. Serves goal 2, and completes goals 1, 5 and 6.
- §2 and the phone check. §2 is built without waiting for a phone (delegated: a check that needs a phone does not hold the build). D0 can be run by whoever has the phone at any time. If D0 has failed before §2's PR opens, §2 waits for the revision **The phone's return address** names, and thetraveler's first public deploy does not wait with it (**The check deploy**, Fails); if it has passed or has not been run, §2 goes ahead, and D1 on the check deploy, with the ruling **The check deploy**'s Does 4 waits for, decides whether thetraveler's deploy in use registers `app.AppSignIn`.
- Each PR leaves `main` green and changes nothing for an app with neither entry (S16), so either may sit merged while the other is in review.
- Consumer bump: thetraveler's own PRs move its go.mod to §1's merge commit, then §2's. recruiter needs neither; C1 shows it still builds.

**The check deploy** (a rule for thetraveler's deploys, recorded on its deploy issue)
- Is: thetraveler's server on its host with WorkOS staging keys and a database of its own (Bounds), deployed only to run L1, D1 and D2 and used by nobody. The first public deploy is the one the owner uses.
- Inputs: §1 merged and taken by thetraveler for L1; §2 as well, and the client design's phone build, for D1 and D2; D0's result, once D0 has been run; a database made for the run (Bounds).
- Does:
  1. L1, D1 and D2 are run on it once, and their results are recorded on thetraveler's deploy issue, D2 as the log line itself (L1, D1, D2).
  2. After a failed D0 it runs L1 alone, since D1 and D2 need §2 and §2 is waiting ("Delivery"). D0's result is recorded on the deploy issue in the place D1 and D2 would hold, with the note that they could not run because §2 is waiting (L1, D0).
  3. The first public deploy then also needs the server-limits build merged and taken by thetraveler's go.mod, recorded on the same issue (owner, ruling Q8) (L2).
  4. A deploy that anyone uses registers `app.AppSignIn` with an `exp://` return address only once D1 and D2 are recorded and a ruling, the owner's or one made under the owner's delegation, accepts the risk "Security" names under "Another project in Expo Go", as an **(owner)** line in "Decisions". No such line exists at this revision. Until one does, the phone uses the web app in its browser, as after a failed D1. This deploy registers it to run D1 and D2, within what Bounds says a session taken on it reaches (D1). Which of the two holds for a deploy that anyone uses is read and recorded on the deploy issue before it goes out (L3).
- Fails: L1 fails: web sign-in is wrong, and §1 is fixed before any public deploy. D0, D1 or D2 fails: **The phone's return address**, Fails. After a failed D0 the first public deploy may go ahead on the conditions the round-2 ruling sets ("Decisions"), as it may after a failed D1.
- Bounds:
  - Its database. It uses a database of its own, which no deploy in use reads, has read or will read (delegated; "Decisions", the round-3 ruling on SEC-9). So it holds no person's data but the tester's own subject, email and sessions, and a session taken on it, by another project in Expo Go included, reaches nothing else.
  - No promotion. The first public deploy starts on a database no check deploy has written to. A check database never becomes a deploy in use's, with or without a `TRUNCATE`.
  - The server-limits build. It may come before that build exists (delegated), but only while no deploy in use exists. Until then the exposure "Security", Anonymous cost, names is open on it, and the worst a flood does there is fail a check that is then run again. A check run after the first public deploy (Applies) is built from a thetraveler commit whose go.mod already holds the server-limits build, as L2 checks. So no unbounded server ever shares a Postgres with a deploy in use.
  - The drop. The check database is dropped once the last check owed on it is recorded, and the drop is noted on thetraveler's deploy issue beside the results: its tables hold a subject and an email that nothing sweeps ("Failure and rollback", Rollback). A later check run makes a fresh one.
- Applies: thetraveler: before its first public deploy, and again, on a fresh database (Bounds), for D1 and D2 where a failed D0 put them after it ("Decisions", the round-2 ruling). This design itself waits for nothing to merge but the Postgres-errors build (§1).
- Tests: L1, L2, L3, D0, D1, D2.
- Sources: the owner's ruling Q8, "must merge before thetraveler goes public", as the rulings file of 2026-12-25 records it.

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
- Server-wide limits are a separate design, which must merge before thetraveler goes public: thetraveler's first public deploy needs its build merged and taken by thetraveler's go.mod **(owner, ruling Q8, undated)**.
- Backups are undecided, so the design says what its data's loss costs **(owner, undated)**: "Data model and migrations".

Delegated to the coordinator on 2026-12-25, recorded as the coordinator's, not the owner's:
- The sign-in provider stays WorkOS, on staging for now **(designer's call)**. Why: free with no card, and already built. Over: another provider, which rebuilds pkg/auth. Accepts: moving to production needs the owner's billing details at WorkOS.
- The server signs the app's clients in: a session cookie for the web, an opaque token for the phone **(designer's call)**. Why: the shared sign-in ruling and the anti-goal on script-readable credentials. Over: the client holding WorkOS's tokens (Approaches), which breaks both. Accepts: one Postgres read per signed-in request, and the server must be reachable to sign in.
- The Go server serves the web export on the API's origin, on one free host that stops when idle **(designer's call)**. Why: one origin makes `SameSite=Strict` possible. Over: a static host on another origin (Approaches). Accepts: the export in the server's memory, and no reliance on timers.
- The phone runs the app in App Store Expo Go, so its return address is a configured `exp://` address **(designer's call)**. Why: the owner has no paid Apple account and wants the phone app now. Over: a development build with the app's own scheme, which needs that account. Accepts: D1 on a real phone decides whether phone sign-in can ship; and any project opened in Expo Go on the phone can receive the return address, which is wider than the risk the owner named ("Security", "Another project in Expo Go"), so a deploy in use waits for a ruling on it as well (**The check deploy**, Does 4).
- Each part merges and is taken by commit; no tag **(designer's call)**. Why: a session cannot push tags. Over: waiting for the owner to tag, which stalls every consumer. Accepts: pseudo-versions in go.mod until a tag exists.
- Checks that need a key, a host or a phone do not hold the build: they are run once, when **The check deploy** says **(designer's call)**. Why: this session has none of the three. Over: holding the design until they can run, which blocks all the work that needs none. Accepts: three facts stay unverified until L1, D1 and D2.

Ruled by the coordinator in review round 1, under the same delegation. Each line is marked **(owner)** because it closes its challenge as an owner ruling does; "delegated 2026-12-25:" marks it as the coordinator's, which the owner may overrule:
- delegated 2026-12-25: the web app is the router's not-found handler and nothing else, so a method mismatch keeps its `401` or `405`; and with `app.WebApp`, a connector path that holds a variable stops startup **(owner)**. Why: it keeps every existing answer, where a last route would turn a `405` into `index.html` with `200` (mux v1.8.1 route.go:76-78 clears the mismatch on a later match, and mux.go:151-158 is what sends it to the `405` handler); and a variable in the connector's path would make **Reserved paths**' quoted pattern match nothing the connector serves. Over: a last route, and quoting whatever the path holds. Accepts: an app that wants a variable connector path beside a web app brings a design. Answers BLD-1.
- delegated 2026-12-25: `Update` and `DeleteReturning` follow the whole of the errors design's contract, its not-run line included **(owner)**. Why: both open gorm's default transaction, and that design's goal 4 covers any `Service` call (docs/superpowers/specs/2026-12-24-postgres-errors-and-conditions-design.md:22). Over: exempting them, which leaves a failed begin logged nowhere, the hole that design closed. Accepts: two call sites and two test cases. Answers BLD-2 and QLT-4.
- delegated 2026-12-25: a missing path whose last segment holds a `.` answers the `404` problem **(owner)**. Why: a stale or mistyped asset must never get HTML with `200`. Over: `index.html` for every miss. Accepts: a client route whose last segment holds a dot cannot be deep-linked, so the client design keeps dots out of route segments. Answers BLD-4.
- delegated 2026-12-25: the web app's policy keeps `style-src 'self' 'unsafe-inline'` **(owner)**. Why: whether react-native-web and the export's own inline `<style>` load without it is not verified, and a policy that blanks the app is worse; scripts stay locked to the app's files and hashed inline scripts, and `img-src`, `font-src` and `connect-src` keep injected CSS from sending anything to another origin. Over: hashes for styles, which cannot cover styles made at run time. Accepts: injected markup could restyle a page; the client design's browser test records whether the export loads with hashes alone, and if it does the policy tightens in a follow-up PR that cites this line. Answers BLD-4.
- delegated 2026-12-25: page, web and phone sign-ins share one exchange limit **(owner)**. Why: the limit exists to keep one instance under WorkOS's rate limit, which counts them together. Over: a limiter per flow, which multiplies the calls an instance can make. Accepts: a flood on one flow makes the others' sign-ins `unavailable` for that minute, the exposure pkg/auth/weblimit.go:13-16 already accepts. Answers BLD-4.
- delegated 2026-12-25: a connector token may read `GET /auth/session`, with `email` empty, and gets `403` on both sign-out routes **(owner)**. Why: the route only says who the caller is, which the token already proves; sign-out ends a session row, and a connector caller has none, since its token ends at WorkOS. Over: refusing the read, a special case in the auth slot. Accepts: one route answers a caller kind with no use for it. Answers BLD-4.
- delegated 2026-12-25: `WebCallback` records its result and deadlines on the service at mount, and `WebSignInOn()` keeps its meaning **(owner)**. Why: `BeginWebSignIn` has only `(w, r, data)`, and the result and deadlines live in the handler `WebCallback` returns (pkg/auth/webcallback.go:42-61), so the shared path cannot be built otherwise; recording at mount adds no entry point and no error. Over: changing `WebSignInOn()` to mean "a page can sign in", which changes two startup checks. Accepts: in an app with `app.WebApp` and no `app.WebSignIn` the predicate is true while `BeginWebSignIn` returns `ErrWebSignInOff`, which the reworded comments state; and the record is the latest call's. Answers QLT-2.
- delegated 2026-12-25: the traffic estimates are stated here, and the export's size is left to the client design within this design's two bounds **(owner)**. Why: the owner's figures exist for people and sign-ins and are reused; a file count or byte budget invented here would have no working behind it. Over: a size budget set here, which could force the client design to restructure an export nobody has measured. Accepts: the per-load figure stays open until the client design measures it. Answers SCL-2.
- delegated 2026-12-25: no cap on all session rows **(owner)**. Why: a cap on all rows would let the same flood lock everyone out of signing in, and would cost a count per sign-in. Over: a total cap. Accepts: the worst case is bounded by rate and accounts ("Scaling", "Rows"), not by a number in this design; whether the host's free plan holds it is the hosting design's to state. Answers SCL-4.
- delegated 2026-12-25: this design sets no Postgres pool limit **(owner)**. Why: a pool setting changes every app's connections, which goal 5 rules out here, and the right numbers depend on a ceiling this design did not read. Over: setting the idle pool to 32 in §1. Accepts: at the design point, a screen that fires more than two requests at once pays a connection setup on the extra ones until the pool is set. Answers SCL-5.
- delegated 2026-12-25: "Cost" is $0 for what this design adds, and the hosting design shows the host and the database at $0 against the needs listed in "Infrastructure and dependencies" **(owner)**. Why: hosting is out of scope, and the vendors' pages could not be read from this session, so free limits stated here would be unverified numbers in the wrong design. Over: stating both services' free limits here. Accepts: $0 for the deployed product is proven only when the hosting design lands. Answers INF-2.
- delegated 2026-12-25: the CI Postgres service is stated in full, with the values the existing tests use **(owner)**. Why: image and port alone start a container the existing tests cannot log in to, turning skips into failures. Over: image and port only. Accepts: a throwaway password in the workflow, already in the test file. Answers INF-3.
- delegated 2026-12-25: the framework does not cap a session caller's websocket **(owner)**. Why: nothing here uses a socket, and a real cap needs `pkg/http`'s `Upgrade` to know about sessions. Over: the framework closing session-authenticated sockets itself. Accepts: an already open socket is bounded only by the guide's rule in **Caller resolution**, Applies, not by code, which is the exception "Goals, non-goals, anti-goals" names under "Named, not closed". Answers SEC-5.
- delegated 2026-12-25: a deploy made only to run L1, D1 and D2 may come before the server-limits build **(owner)**. Why: D1 decides whether phone sign-in ships and its failure needs a revision, so holding it behind another design's build would hide the largest unknown until the end. Over: one deploy, after that build. Accepts: the check deploy is reachable by anyone who learns its address while it is unbounded, with nothing on it worth reaching. The round-3 ruling on SEC-9 below narrows it: only while no deploy in use exists, and on a database of its own. Answers SEC-7, with the owner's ruling Q8 above.
- delegated 2026-12-25: **Shared sign-in** ends through the callback's own ending, so both paths pass `safeReturnPath` or become `/` **(owner)**. Why: the new redirect is written in `BeginWebSignIn`, outside the code that makes the callback's `Location` safe (pkg/auth/webcallback.go:74-82), and must not be weaker than the path it stands in for. Over: a second copy of the ending. Accepts: four test cases and one shared function. Answers FUN-3.
- delegated 2026-12-25: a version-1 flow that opens in an app with no `app.WebSignIn` result ends `expired` before the exchange **(owner)**. Why: it spends nothing and gives the person the sign-in screen with a reason. Over: today's path, which would call a nil result after spending the WorkOS code (pkg/auth/webcallback.go:264, :284). Accepts: two test cases. Answers FUN-4.
- delegated 2026-12-25: a callback whose Postgres statement hangs ends in the raw `504`, and the wait is not bounded here **(owner)**. Why: `postgres.Service` takes no context (pkg/postgres/service.go:15-26), so pkg/auth could only abandon the statement in a goroutine that keeps its connection and slot and could commit a session after the person was told it failed. Over: that goroutine. Accepts: a raw `504` on a callback while Postgres hangs, until `pkg/postgres` has a deadline ("Scaling", "Needed from the server-limits design"). Answers FUN-5.

Ruled by the coordinator in review round 2, under the same delegation and marked as the round-1 lines are:
- delegated 2026-12-25: a failed D0 is treated exactly as a failed D1, option (a) of GOAL-5 **(owner)**. thetraveler's first public deploy may go ahead on §1 alone and does not wait for the phone revision. Its conditions in that state: L1 has passed on the check deploy; the server-limits build is merged and taken by thetraveler's go.mod (owner, ruling Q8); thetraveler does not register `app.AppSignIn`; and the D0 failure is recorded on thetraveler's deploy issue in the place D1 and D2 would hold, with the note that they could not run because §2 is waiting. For that deploy, goals 1, 5 and 6 are judged at their §1 level, which is the whole of what the deployed app mounts, and goals 3 and 4 in full. This is permission to deploy, not a declaration that the design is done: goal 2, and the "in full" level of goals 1, 5 and 6, stay open and are owed, not waived. They close when the revision that **The phone's return address** names is approved, §2 merges with its phone cases, and D1 and D2 are run and recorded on a check deploy before any deploy the owner uses registers `app.AppSignIn`. Until then the phone uses the web app in its browser (delegated: the fallback that always works). Why: the design already answers a failed D1 this way, since its fallback line covers D0 and D1 alike and "Why" asks only that D1 and D2 be run and recorded; holding the web deploy for a failed D0 and not for a failed D1 would punish running the cheap check early, the opposite of why D0 exists; and nothing on the web path depends on §2 ("Delivery": each PR is independently mergeable, and an app with only `app.WebApp` mounts no phone route). Over: option (b), the public deploy waits for the revision, which holds back a working web app for no gain in quality. Accepts: at that first public deploy the owner's ruling of an iPhone itinerary that reads offline (2026-12-03) is not yet met, since a browser tab keeps nothing offline, and the mobile half of the owner's end-to-end wish (2026-12-25) is met only through the browser; that is why goal 2 and the full level of goals 1, 5 and 6 stay open on the deploy issue and are not judged done. Answers GOAL-5.

Ruled by the coordinator in review round 3, under the same delegation and marked as the round-1 lines are:
- delegated 2026-12-25: the per-caller in-flight count asked of the server-limits design is held until the request's handler has returned, not until its answer is written or cut **(owner)**. "Scaling", "Needed from the server-limits design", first item, says so, with the code lines, and leaves the mechanism and the test to that design. Why: this design's slot is held to the lookup's last statement, inside the handler (**The session limit**), and the handler outlives the cut; a count released at the cut would let one caller that sends and disconnects hold rate × lookup time of the 32 slots, which is the case the in-flight bound was asked for. "Handler returned" is the property `pkg/http` can observe, and it is enough here because a request holds a slot only inside its handler and this design starts no goroutine (goal 6). Over: releasing when `next.ServeHTTP` returns to a limiter outside the timeout slot, which is simpler and wrong exactly when Postgres is slow. Accepts: while Postgres is slow, a person whose requests were cut stays counted until their statements return, so their retries meet the per-caller refusal instead of `503`; a statement that never returns holds the count as it holds the slot, until the `pkg/postgres` deadline the same list asks for exists. Nothing in §1 or §2 changes and this design adds no test. Answers SCL-9.
- delegated 2026-12-25: option (a) of SEC-9: the check deploy uses a database of its own, which no deploy in use reads, has read or will read **(owner)**. **The check deploy**, Bounds, has the rule and what follows from it: a check database is never promoted, a check run after the first public deploy is built with the server-limits build, and the database is dropped once its last check is recorded. "Infrastructure and dependencies" has what the hosting design must show for it. Why: the Bounds line that a session taken on the check deploy reaches nothing else, and Does 4's registering `app.AppSignIn` there before any ruling on the Expo Go risk, are true only with a separate database. Over: option (b), promoting the check database after `TRUNCATE auth_sessions, auth_handoffs`. That is a hand step whose omission is silent and leaves `app` sessions taken under an unaccepted risk valid for up to 30 days (**Lifetimes**). It also does not empty thetraveler's own tables, which the check deploy migrates and the tester writes to. And it needs a second rule for runs after the public deploy anyway. Accepts: one more free database to create once and drop once per check run, two runs at most (**The check deploy**, Applies), which is one-time setup and not a recurring step; and the hosting design must show it at $0. Answers SEC-9.

The designer's, carried from the draft:
- Sessions are rows behind an `HttpOnly`, `Secure`, `__Host-`, `SameSite=Strict` cookie, with no session cache **(designer's call)**. Why: sign-out everywhere takes effect on the next request on every instance. Over: a per-instance cache, which keeps an ended session alive for its lifetime. Accepts: the read on every signed-in request.
- Every cookie-authenticated request, `GET` included, must carry `Sec-Fetch-Site: same-origin` **(designer's call)**. Why: script cannot set the header (**Caller resolution**, Sources), and one rule for every method leaves no method to forget. Over: checking only writes, which leaves cross-site reads of personal data to `SameSite` alone. Accepts: `403` for an API address typed into the address bar, and for a browser older than the versions **Caller resolution**'s Sources list.
- The phone flow's state rides sealed in WorkOS's `state`, not a cookie **(designer's call)**. Why: the sign-in sheet's cookie store is not the app's, and in development Safari is reported to refuse `Secure` cookies on `http://localhost` (**The session cookie**, Sources, which marks it not verified). Over: a second flow cookie, which fails in exactly those two places. Accepts: an unverified `state` length limit until D1.
- Lifetimes as the **Lifetimes** table has them **(designer's call)**. Why: its Working column. Over: the draft's 90 days for a phone session, which lets a token taken through Expo Go work for three months; and a 7-day idle expiry for both kinds, which signs out a phone left a week unopened. Accepts: a stolen phone token works for up to 30 days unless the person signs out everywhere, and a phone signs in again each month.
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
- A refused phone start answers `403`, not a redirect to the return address **(designer's call)**. Why: a refused request did not come from the app's sheet, so no app is waiting for a return, and a problem says so to whoever sent it. It protects nothing: any page can link to the app's address itself ("Security", "The return address"). Over: the draft's redirect with `error=restart`, which opens the phone app for a flow it never started. Accepts: a bare problem in the sheet if D2 fails, until its follow-up merges.
- Every web app file answers `no-cache` with an `ETag` **(designer's call)**. Why: always correct, with no assumption about the export's file names. Over: a year's `immutable` for `/_expo/static/`, which rests on hashed names nobody verified and would pin a stale bundle. Accepts: one conditional request per file per page load.
- Content types come from a fixed table **(designer's call)**. Why: `mime.TypeByExtension` reads the host's files, so an answer would differ by image. Over: the standard library's table. Accepts: a new asset type is `application/octet-stream` until the table gains it.
- `Middleware()` is untouched and a second `SessionMiddleware()` is added **(designer's call)**. Why: goal 5 and the connector's route then run today's code, not a branch of new code. Over: one middleware with flags. Accepts: two entry points in pkg/auth.
- pkg/auth takes Postgres as a constructor parameter **(designer's call)**. Why: the service pattern declares dependencies there (CLAUDE.md:23-25, "New service"). Over: handing it in through `EnableWebSessions`, which spares fourteen test call sites and hides a dependency. Accepts: those call sites pass `nil`.
- The export's server is its own package, `pkg/webapp` **(designer's call)**. Why: it needs neither the router nor sign-in, and is tested alone. Over: a file beside pkg/http/page.go, where the framework's other HTML headers live (pkg/http/page.go:17-19), which keeps the two policies side by side but links the HTML parser into every importer of `pkg/http` and puts a startup loader that reads a directory and panics into the package of per-request helpers. Accepts: one more package and guide.
- The fake WorkOS is a handler in `authtest` with a small `main` beside it **(designer's call)**. Why: Go tests and the client design's browser tests need the same fake. Over: a `cmd/` directory, which the repository's layout has none of. Accepts: a `package main` under pkg/.
- `verify` runs Postgres, and a closed port fails under `REQUIRE_POSTGRES=1` **(designer's call)**. Why: a session test that skips proves nothing. Over: fakes of `postgres.Service`, which cannot show a conditional update or a `RETURNING` delete. Accepts: one image pull per run, and the floating `16-alpine` tag the package already names.

The designer's, made in review round 1:
- §2 is built without waiting for a phone check, and D0 holds it back only once D0 has failed **(designer's call)**. Why: under the coordinator's decision above such a check does not hold the build, and the owner wrote "When you are done, I want to be able to use the web app and mobile app for a full end to end flow experience" (2026-12-25, as the rulings file records it), so a gate on a phone would stop §2, and the client design's phone sign-in with it, until the owner acts; and a failed return leg changes only the configured address and its scheme check, so §2's routes, table and token stand under any address the phone can receive (**The phone's return address**, Fails). Over: gating §2 on D0, which spares a PR that may sit unregistered. Accepts: if no `exp://` address completes the sheet, §2 is merged code that no app registers until the revision that names another address.
- An app with `app.AppSignIn` and a page, and neither `app.WebSignIn` nor `app.WebApp`, does not start **(designer's call)**. Why: today's check is what guarantees a page's `BeginWebSignIn` a mounted callback to return to (app/router.go:561-562; pkg/auth/websignin.go:46-50), and startup cannot see whether a page calls it. Over: `BeginWebSignIn` refusing in every app with no recorded result, which the delegated ruling on QLT-2 rules out for a service with web sessions off. Accepts: such an app registers `app.WebSignIn` even when none of its pages signs anyone in.
- The export cap is 32 MiB, and an app with a connector counts its export twice against the memory limit **(designer's call)**. Why: the connector's approved budget already claims 318.4 of the 400 MiB, and live bytes count twice toward the heap goal ("Scaling", "Memory"); revision 1's 64 MiB summed to 446.4 MiB. Over: 64 MiB with a larger host and limit for an app that has both, which costs money the owner ruled out. Accepts: an export over 32 MiB needs a revision of this design, and the rule for an app whose tools measure above the B2 shapes is the guide's, checked by M1's method, not by startup.
- The framework serves the export uncompressed, and each file has a byte budget **(designer's call)**. Why: compressed copies held beside the originals would count against the same 32 MiB, and negotiating them adds `Vary` and an `ETag` per encoding to get right; the budget gives the reader the same guarantee, a whole file within the write timeout at 1 Mbit/s, with a number the client design can test ("Scaling", "What breaks first"). Over: gzip once at startup, served on `Accept-Encoding`. Accepts: the client design keeps each file within the file budget in "Scaling", "What breaks first", or shows what covers a larger one.
- Without `index.html` nothing in `dist` is served, and a file under a dot-named segment never is **(designer's call)**. Why: `dist` can come from the app's config, and revision 1 served every file that existed, so a value pointing at a working directory would have published `config.yml` to anyone outside production. Over: serving whatever is there, which helps nobody, since an export always has `index.html`. Accepts: an export that needs a dot-named file brings a design.
- Sign-out everywhere deletes handoffs before sessions, and a redemption is one transaction **(designer's call)**. Why: with sessions first, a failure after the first delete left the caller unable to repeat the request, and a redemption between its two statements produced a session that sign-out everywhere missed; the round-1 probe shows the handoff delete waiting for the redemption's commit and the session delete then removing its session (**`POST /auth/signout`**, Sources). Over: revision 1's order and separate statements. Accepts: a failed session insert no longer spends the code, and a sign-in still at Google when sign-out everywhere runs completes as a new one.
- A rollback that leaves an app with none of the three sign-in entries also clears `auth_client_id`, one that keeps any of them keeps the key, and a flow in flight meets the `401` **(designer's call)**. Why: goal 5: an app with neither new entry runs today's checks and mounts today's routes, so it neither starts with the key set and no `app.WebSignIn` (app/router.go:561-562) nor answers a callback it does not mount; and an app that keeps `app.WebApp`, as a revert of §2 alone leaves it, cannot start without the key (**Registration mistakes**, the third row). Over: keeping the callbacks mounted, or relaxing the startup check, in an app with no entry, each of which changes such an app. Accepts: a person in the middle of signing in during a rollback sees a problem document and starts again, and a rollback that gets the key wrong either way does not start and says why.
- `SessionMiddleware` and this design's `/auth/` handlers set `Cache-Control: no-store` before anything else **(designer's call)**. Why: one rule leaves no answer to forget; revision 1 named the header answer by answer and missed the redirects and the problems. Over: naming it only on answers that carry personal data. Accepts: in an app with an entry, a connector-token caller's answers from the app's other routes gain the header too.
- `app.ReservedPaths` and the fake's `main` ship in §1, ahead of their only consumer **(designer's call)**. Why: the router needs the list and the Go tests need the handler anyway, so each is a few lines over what §1 builds; shipping them lets the client design cite a built Go surface by heading and stay a design of the client (the delegated three-way split). Over: leaving both to the client design, which would fix their shape when the consumer exists. Accepts: a public function and a command whose only caller is not yet approved; a change the client design needs to either is a revision here.

The designer's, made in review round 2:
- A deploy in use registers `app.AppSignIn` with an `exp://` return address only after a ruling accepts the Expo Go risk **(designer's call)**. Why: the risk is wider than the one the owner ruled on (2026-12-03) and nobody has accepted it, so a design that shipped it once D1 passed would have accepted it on the owner's behalf; and Expo's own page says its account check leaves published updates alone, so another account's update is a real route ("Security", "Another project in Expo Go"). Over: registering as soon as D1 and D2 are recorded, which gives the owner the phone app without a further step and exposes every account that can sign in to any project its person opens in Expo Go, with no one having agreed to that. Accepts: until the ruling the phone uses the web app in its browser and reads nothing offline, so the owner's ruling of an offline iPhone itinerary (2026-12-03) is not met meanwhile, and §2 sits merged and unregistered in the deploy in use; and a ruling that accepts the risk for named accounts only needs a list of subjects the server checks before it makes a handoff, which is a revision of this design.
- The server-limits design is asked for a per-caller limit on every route, ahead of the auth slot, and not only on the public routes **(designer's call)**. Why: the anonymous path to Postgres is the session lookup on the routes that are not public (**Caller resolution**, the lookup's steps 2 and 3), so a limit on the public routes alone would pass the deploy gate with the 32 slots still open to one caller. Over: a limit on lookups that end `401`, which spares a signed-in caller the count and puts a second limiter inside pkg/auth. Accepts: a signed-in person's own requests count against the same per-caller allowance, which that design sizes.

## Left to the builder

- File names inside pkg/auth and pkg/webapp, and test names.
- How `Handler()` recognises a web app request.
- How the token route's transaction and **Start a session** share the insert, and how `BeginWebSignIn` reaches the callback's `signedIn`, `failed` and ending.
- The seams for the clock, random bytes and Postgres stalls in tests.
- Log field names beyond the messages given.
- Whether `newTestService` moves onto `postgrestest`.
- The JSON encoder for the two JSON answers.

## Design review

Panel: GOAL, QLT, SCL, INF, SEC, FUN, BLD. Why: a full design that adds no screen; every screen, the sign-in screen included, is the client designs'.

Round 1:
Pre-check: 16 found, 16 fixed
- BLD-1 Where the web app is mounted changes what a method mismatch answers: owner: delegated 2026-12-25: the web app is the router's not-found handler and nothing else, so a method mismatch keeps its `401` or `405`; with `app.WebApp` a connector path that holds a variable stops startup
- BLD-2 `Update` and `DeleteReturning`: the not-run log line is not stated: owner: delegated 2026-12-25: both methods follow the whole of the errors design's contract, its not-run line included
- BLD-3 Per-route answers omit the `no-store` that Security says every /auth/ body has: revised API contract, Security, How we'll know it works
- BLD-4 Some choices the design makes are not listed in Decisions: owner: delegated 2026-12-25: each of the four is listed in Decisions as its own line with its cost, and none is changed
- GOAL-1 The success line requires checks on a deployed server to pass before the first deploy: revised Why, Goals, non-goals, anti-goals, API contract, How we'll know it works, Delivery, Decisions
- GOAL-2 All of phone sign-in is built before the cheap check that decides whether it can ship: revised Why, API contract, Approaches, Delivery, Decisions
- GOAL-3 ReservedPaths as an exported API and the fakeworkos main serve only the client design: revised Decisions
- GOAL-4 Goal 1's and goal 6's done lines, and Q3, need code that ships only in §2: revised Goals, non-goals, anti-goals, Delivery
- QLT-1 App with only app.AppSignIn still starts page sign-ins, to a callback that is not mounted: revised API contract, How we'll know it works, Decisions
- QLT-2 Shared sign-in calls SignedIn and Failed, but the service holds neither the result nor the budget: owner: delegated 2026-12-25: `WebCallback` records its result and deadlines on the service at mount; `WebSignInOn()` keeps its contract and `ErrWebSignInOff` gains a second cause
- QLT-3 The rule lines miss or mis-cite guides that state the old sign-in rules: revised Fit with existing features
- QLT-4 Update and DeleteReturning omit the approved not-run log line: owner: delegated 2026-12-25: both methods follow the whole of the errors design's contract, its not-run line included
- QLT-5 Duplication, named omits the fake WorkOS already in pkg/auth: revised Fit with existing features
- QLT-6 pkg/webapp is weighed against app/router.go only, not against pkg/http: revised Decisions
- SCL-1 Export memory budget ignores the connector's share of the same 400 MiB: revised Fit with existing features, API contract, Scaling, How we'll know it works, Decisions
- SCL-2 Web app traffic, page-load size and sign-in rate have no numbers: owner: delegated 2026-12-25: the traffic estimates are stated in "Load"; the export's size is the client design's to measure within this design's two bounds
- SCL-3 No compression under a 15 s write timeout, with no bundle size budget: revised Scaling, Decisions
- SCL-4 Session rows are bounded per subject, not in total: owner: delegated 2026-12-25: the total is stated in "Rows" and accepted; no total cap
- SCL-5 Hot path cost omits connection churn from the default idle pool: owner: delegated 2026-12-25: accepted and stated; this design sets no pool limit, and the server-limits design is asked for one
- SCL-6 Sign-out everywhere can miss a session being redeemed: revised API contract, Failure and rollback
- SCL-7 Expired-session delete is an unguarded check-then-write: revised API contract
- INF-1 The section omits things the other sections need to run: revised Infrastructure and dependencies
- INF-2 "Cost: $0" prices WorkOS and CI, not the host or the hosted Postgres: owner: delegated 2026-12-25: $0 is for what this design adds; the hosting design shows the host and the database at $0 against the needs listed here
- INF-3 CI Postgres service's password, database name and health check are not stated: owner: delegated 2026-12-25: the service is stated in full, with the values the existing tests use and a `pg_isready` health check
- SEC-1 With an exp:// return address, any project opened in Expo Go can stand in for "another app on the phone": revised Goals, non-goals, anti-goals, Fit with existing features, API contract, Security, Delivery, Decisions
- SEC-2 The Kept column is wrong: subject and email outlive session expiry, without limit after rollback: revised Security, Failure and rollback
- SEC-3 Sign-out everywhere can miss a phone redemption in flight: revised API contract, Failure and rollback
- SEC-4 The callback lets a web page do what the start's 403 is meant to prevent: revised Security, Decisions
- SEC-5 Does an open websocket end when its session does?: owner: delegated 2026-12-25: stated; the framework does not cap a socket, and pkg/auth/CLAUDE.md gains the rule that a handler closes it within the touch interval
- SEC-6 Outside production, a wrong dist directory is published to anonymous callers: revised API contract
- SEC-7 What bounds one anonymous caller if the app is deployed before the server-limits design is built?: owner: the server-limits build is a condition of thetraveler's first public deploy (ruling Q8); delegated 2026-12-25: a deploy made only to run L1, D1 and D2 may come first
- FUN-1 Sign-out everywhere cannot finish after a partial failure, and a racing redemption survives it: revised API contract, Failure and rollback
- FUN-2 Rollback by dropping the entries panics at startup, and in-flight flows do not end `expired`: revised Failure and rollback, Decisions
- FUN-3 Shared sign-in's 303 does not state or test the return-path safety check: owner: delegated 2026-12-25: both paths pass `safeReturnPath` or become `/`, through the callback's own ending, and S15 tests it
- FUN-4 A valid version-1 flow in an app with no `app.WebSignIn` result is undefined: owner: delegated 2026-12-25: it ends `expired` before the exchange, and `BeginWebSignIn` returns `ErrWebSignInOff` in that app; S4 and S19 test both
- FUN-5 A hung Postgres during a callback ends in a raw `504`, not `unavailable`: owner: delegated 2026-12-25: accepted and stated; the wait is not bounded here, and S4 and N4 pin that no credential leaves with the `504`
- FUN-6 "Web app files and connector callers are unaffected" is false after a restart: revised Failure and rollback
- FUN-7 V9's slow-reader half passes even if web app answers are buffered: revised How we'll know it works
- FUN-8 The `verify` log cannot show which tests ran or were skipped: revised How we'll know it works
- FUN-9 The specified fake WorkOS cannot produce the `5xx` and bad-email cases S4, S16 and N4 need: revised How we'll know it works
- FUN-10 Token route and no-slot cases are missing: revised How we'll know it works
Test note: V4: add GET and HEAD on a path an app route serves only for another method, outside Reserved paths, and pin 405 or index.html.: added V4
Test note: Q1/Q2: a failed begin on Update and DeleteReturning logs the line that BLD-2 settles.: added Q1, Q2
Test note: No test pins Cache-Control: no-store on /auth/web/start, /auth/app/start or the token route's error answers.: added G2
Test note: An app with pages and only app.AppSignIn (and one with only app.WebApp): BeginWebSignIn returns ErrWebSignInOff, sets no cookie and redirects nowhere.: added S19, N8
Test note: CI Postgres: pkg/postgres tests that skip today start running and connect to database simplegoapp_test (pkg/postgres/service_test.go:29-38), so the service must create it.: added Q4
Test note: With the export loaded at the cap and a connector registered, the memory bound holds (measure Baseline with the export in the process).: added M1
Test note: Sign-out everywhere concurrent with a token redemption leaves no session, if SCL-6 is fixed.: added N10
Test note: CI Postgres: the existing pkg/postgres tests (database simplegoapp_test) run and pass against the new verify service, not only the postgrestest-backed ones.: added Q4
Test note: S12: add a phone redemption running concurrently with sign-out everywhere, and assert which sessions survive.: added N10
Test note: S5/S10: assert Cache-Control: no-store on the auth slot's 401, 403 and 503 too. Security says every /auth/ answer with a body carries it, but Caller resolution sets it only in step 6, when the request goes on.: added G2
Test note: V6: outside production with no index.html, request a config.yml and a dotfile placed in dist and assert the intended answer.: added V6
Test note: N4: send the callback with Sec-Fetch-Site: cross-site and no state, and assert the intended answer.: added N4
Test note: Phone callback replayed with the same state and code: expect error=expired and exactly one handoff; S21 covers only the web replay and the cross-open cases.: added N4
Test note: G1: postgrestest.New takes no logger, so database log lines never reach the capturing logger; build the service in G1 with that logger.: added G1
Test note: Goal 6 / S18: name the goroutine assertion, e.g. a stack dump after a sign-in holds no goroutine with a pkg/auth or pkg/webapp frame.: added S18

Round 2:
Pre-check: 11 found, 11 fixed
- GOAL-5 Success and goals 1, 5 and 6 have no done state when D0 fails and §2 waits: owner: delegated 2026-12-25: a failed D0 is treated exactly as a failed D1; thetraveler's first public deploy may go ahead on §1 alone once L1 has passed, the server-limits build is taken, `app.AppSignIn` is not registered and the D0 failure is recorded; goal 2 and the full level of goals 1, 5 and 6 stay owed
- SCL-8 Per-caller limit asked for covers only public routes; junk credentials fill the 32 slots on protected ones: revised Scaling, Security, Decisions
- SEC-8 "Nothing a request sends reaches ... a log line" is not true of the path or the error parameter: revised Security
- FUN-11 The rollback's config step breaks startup when only §2 or app.AppSignIn is rolled back: revised Failure and rollback, Decisions
- FUN-12 The opening sentence says C1 runs in verify, but it is a local hand run: revised How we'll know it works
Test note: N8: an app with auth_client_id set, app.AppSignIn, an app.Page and app.WebSignIn starts, so the changed first row does not refuse the pairing it tells an app to use.: added N8
Test note: G1: include a phone callback whose `error` value holds text outside [a-z_] or over 64 bytes, and assert the log line says `other`, as the web callback's does.: added G1
Test note: N6: add a 42-character verifier (400 `malformed body`), an accepted 43-character one, and a 44-character code. The lower verifier bound is untested.: added N6
Test note: R1 or S16: after rolling forward, a session row made before the rollback is accepted again. "Failure and rollback" states this and no test names it.: added R1
Test note: Caller resolution 4: a failing delete of an expired row still answers 401. S6 does not say so.: added S6

Round 3:
Pre-check: 9 found, 9 fixed
- SCL-9 In-flight bound must count until the handler returns, not until the answer is cut: owner: delegated 2026-12-25: the per-caller in-flight count asked of the server-limits design is held until the request's handler has returned, not until its answer is written or cut; that design chooses how and carries the test
- SEC-9 The check deploy's database is not said to be separate from the one a deploy in use reads: owner: delegated 2026-12-25: option (a): the check deploy uses a database of its own, which no deploy in use reads, has read or will read; it is never promoted, a check run after the first public deploy is built with the server-limits build, and it is dropped once its last check is recorded
Test note: L2 or a line beside it: before a deploy in use goes out, read thetraveler's main.go routes and record that `app.AppSignIn` is absent, or name the (owner) line in Decisions that accepts the `exp://` risk. Does 4 cites only D1, which does not check the gate.: added L3
