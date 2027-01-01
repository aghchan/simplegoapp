# App Client Kit: The Fixture, the Server's Entries and the Standard Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** This repository's server runs with sign-in, sessions and the web app on. `kit/fixture/` is the smallest app that follows the app checklist, and a real browser proves the kit, the web export and the Go server together (E1 to E6, E8, E9). `@simplegoapp/kit` gains `withKit`, the browser harness and `checkApp`. The standard covers TypeScript: docs/BEST_PRACTICES.md §10, the "New screen" golden flow and three lens blocks.

**Architecture:**
- Go: `isClick` lets a sign-in start without `Sec-Fetch-User`. main.go keeps its lists in `routes()`, `services()` and `models()`, and adds `app.WebApp` over `kit/fixture/dist`, `auth.NewService`, `&auth.Session{}` and an `Auth` config section. No `app.AppSignIn`: that is §4.
- `kit/metro.js` (`withKit`, CommonJS), `kit/app-check.ts` (`checkApp`) and `kit/e2e.js` with `kit/e2e.d.ts` (the harness) stand beside `kit/src/` and draw nothing.
- `kit/fixture/` is a package of the root workspace with its own `tsconfig.json`, `eslint.config.js`, jest and Playwright configurations. The kit's scripts never read it. Its Playwright files are `kit/fixture/e2e/*.e2e.ts`.
- Order: 1 `isClick`; 2 the server's entries; 3 `withKit`; 4 `checkApp`; 5 the fixture as a signed-in app; 6 its other routes, the build with no server and the bundle check; 7 the harness with E3; 8 E1 and E2; 9 E5; 10 E4; 11 the `e2e` job with E8 and E9; 12 the standard; 13 the whole run.

**Tech Stack:** Go 1.25; Expo SDK 58 (`expo` 58.1.5, React 19.3.0, React Native 0.88.2, `expo-router` 58.1.2, `expo-updates` ~58.0.25); `@playwright/test` 1.66.1 with Chromium; `openapi-typescript` 7.13.0; TypeScript 6.0; jest 30.5.2 with `jest-expo`'s `ios` and `web` presets; pnpm 12.30.1; Node 24 in CI; Postgres 16; bash and curl.

**Spec:** `docs/superpowers/specs/2026-12-25-app-client-design.md` §2

Read the design beside this plan. A name in bold, such as **The fixture app**, Does 3, is the design's element of that name, and its rules are part of the task that names it. K, G, E and R numbers are the design's tests under "How we'll know it works". Where the two differ the design wins, unless the point is under "Plan rulings" or "Departures from the design".

## Global Constraints

**Scope**
- Delivery's §2 alone. Not here: `phone-update.yml`, `move-sdk`, `expo-sdk.yml`, the phone lines of §10 (plan ruling 9), `app.AppSignIn()`, `&auth.Handoff{}`, the config struct's `auth_app_redirect_uri`, E7, K22.
- Work in `/home/user/sga-client-s2` on `claude/sleepy-babbage-yagb39-app-client-s2`. Tasks never push and open no pull request; the coordinator does.
- No file under `docs/superpowers/specs/` changes. No plan already on `origin/main` changes, and neither does `docs/superpowers/plans/2026-12-31-app-client-s1.md`, which is §1's pull request's. This file is this pull request's only plan.
- §1 is on this branch's base: `kit/src/client/`, `kit/src/screens/`, the `auth` sections of config.yml and .basetobase/ci/local.yml, `.basetobase/ci/sign-in.sh`, and the six client lines under `## Architecture rules` of `kit/CLAUDE.md`. Read `kit/CLAUDE.md`, `kit/src/client/CLAUDE.md` and `kit/UI_STANDARD.md` first; their traps bind.
- No simulator, phone or Expo account exists. H1 to H4, D0 to D2 and P1 to P3 are not run. No commit, comment or document says that anything was seen on a device or in Safari. What Chromium showed may be said, as the `e2e` job's result.
- Never call WorkOS: the fake (`pkg/auth/authtest/fakeworkos`) stands in. expo.dev and api.workos.com are not reachable; registry.npmjs.org, raw.githubusercontent.com and github.com are.

**Commits**
- One commit per task, with the message the task gives, ending in exactly these two lines:
  - `Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>`
  - `Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm`
- Never commit `node_modules`, `local.yml`, an export (`dist/`, `dist-ios/`), a built server or Playwright's result directories.

**Code**
- Go receivers are named `this`. Follow the CLAUDE.md of each directory touched. Errors to API clients are problem+json.
- The fixture's screens are under the screen rule of `uiRules`: the kit's components alone, no `style`, no `fetch`, query hooks from the kit.
- No secret is printed or committed. `AUTH_WEB_SECRET` is made where the server starts, with `openssl rand -base64 48`, and never echoed. A test never prints a cookie or a token.
- This plan gives signatures, rules, test names and assertions, and no body that those determine. Write the smallest one that passes.

**Tests**
- Never skip, disable or weaken a test. See each new test fail for the missing behaviour before writing the code. The two Go cases that Task 1 moves from "refused" to "starts" are the design's change of behaviour, not a weakening.
- Kit test files stand under `kit/src/`; helpers under `kit/test/`. `.web.test.tsx` runs under the web preset, `.ios.test.tsx` under iOS, any other under both. Name each test with its number first: `K21 a GET passes unchanged`.
- Texts are compared whole, with the design's exact strings.
- jest, only the files touched until Task 13: `cd kit && env -u AI_AGENT -u CLAUDECODE TZ=America/Denver pnpm exec jest --maxWorkers=2 <files>`; in the fixture, `cd kit/fixture && env -u AI_AGENT -u CLAUDECODE pnpm exec jest --maxWorkers=2 <files>`.
- Throwaway copies and scratch projects live in a folder of your own from `mktemp -d` under `/tmp/claude-0/s/240283663892/scratchpad`. Other jobs share this machine (4 CPUs): stop only processes you started, and when port 8080 or 9100 is taken, wait and try again.

**Running the browser tests here** (Tasks 7 to 11 and 13)
- Chromium is at `/opt/pw-browsers/chromium`, for another Playwright than the pinned one. Set `E2E_CHROMIUM=/opt/pw-browsers/chromium` (plan ruling 3). Never run `playwright install` here; only the CI job does.
- Postgres 16 is on `localhost:5434`, user `postgres`. Make a database of your own (`createdb -h localhost -p 5434 -U postgres sga_e2e_<random>`), and drop it at the end.
- From the root: `cp .basetobase/ci/local.yml local.yml` (git ignores it), then

```bash
export AUTH_WEB_SECRET=$(openssl rand -base64 48) POSTGRES_PORT=5434 POSTGRES_DATABASE=sga_e2e_<random>
export E2E_CHROMIUM=/opt/pw-browsers/chromium EXPO_NO_TELEMETRY=1
pnpm --dir kit/fixture run export:web && pnpm --dir kit/fixture run e2e -- --trace off <file or -g name>
```

## Plan rulings

Choices the design leaves open. A reviewer may overrule each.

1. **main.go has `routes()`, `services()` and `models()`.** The design names `routes()`. G2 and G4 build "the app built from `routes()`", which also needs main's services and models; a second list in the test would drift from main's.
2. **`SocketController.SOCKET` sets a read deadline and a write deadline at one instant, one hour after the handshake** (QLT-16): `socketLife`, a package variable of `time.Hour` that its tests shorten. The read then fails, the loop ends and the handler returns. The write deadline is for a client that has stopped reading: its handler waits to send and never reaches the read.
3. **`e2eConfig` launches Chromium from `E2E_CHROMIUM` when that variable is set and not empty.** CI never sets it. This container's Chromium belongs to another Playwright version.
4. **`e2eConfig` returns two projects,** `narrow` (320 × 640) and `wide` (1280 × 800), so an app's flows run at both sizes as E1 to E5 do.
5. **"An app file" in the harness is a response of the app's origin whose request is a `document`, `script`, `stylesheet`, `image` or `font`.** An API answer such as the `401` of `/auth/session` is not one.
6. **The first load is what the page itself was answered:** the document and each response whose address the document names in a `src` or an `href` of its own origin, as uncompressed body bytes. The harness adds an annotation `first-load` to the test, `<bytes> of 1875000 bytes, <n> files`, which E3 prints. The second wave is printed for each route and held to nothing (SCL-7: the budget is the first load's; checklist item 6 asks an app's design for a heavy route's bytes).
7. **`checkApp`'s sentences are fixed** (Task 4), each starting with the file it is about, and it has a fifth item: a workflow's `client` job without `permissions: contents: read` (SEC-27 and its K19 note).
8. **The fixture's words.** `/`: title "Orders", "Loading orders…", "Couldn't load your orders." (DSN-16), and for none "No orders yet.". A row is a `ListRow` with the order's `sku` as its title and `<quantity> · <status>` as its detail. Links: "Orders" `/`, "Account" `/account`, "Gallery" `/gallery`, "Long list" `/long-list`. `/long-list`: title "Long list", a `TextField` "Filter", 51 rows "Row 1" to "Row 51", and a "Load more" `Button` that adds 51 more and fetches nothing. `/broken`: title "Broken", a `DateField` "Day" whose `value` is `not-a-date`. `/web-only`: title "Web only screen".
9. **§10's phone lines, left for §3,** are every sentence that names `phone-update.yml`, `expo-sdk.yml`, `move-sdk`, **The SDK session**, EAS or the Expo token, and the services table. Item 8 of the checklist therefore ends after its `client` job here, and §3 adds the two callers to it. Items 1, 2 and 9 are whole: `expo-updates`, `runtimeVersion` and the server-first rule shape every app, the fixture included.
10. **E1 asserts on the orders its own run made.** Both sizes run against one in-memory store, so the run gives its 21 orders a `sku` of its own (`e1-<project>-<time>-<n>`) and never counts the list.
11. **The fixture's tests may import `kit/test/` by a relative path.** They are the kit's own helpers, and the fixture is the kit's own proof. An app cannot, and the checklist does not offer it.
12. **The `client` job of an app, and `e2e` here, use no Actions cache** (SEC-27): no `cache:` input and no `actions/cache`, so neither can write the cache of `main`.

## Review Focus

Ways this can be wrong with most tests green.

1. **`isClick` lets through more than a missing `Sec-Fetch-User`:** a cross-site or same-site navigation without it, or `?0`. Test: G5 in Task 1.
2. **The server starts without a secret, or with one committed.** Tests: G1, G2 in Task 2.
3. **A route that should need a caller is public,** or `/health` and the web app's files are not. Tests: `TestG4` in Task 2; E1's old cookie in Task 8.
4. **The second person sees the first person's order** in another tab. Test: E5 in Task 9, asserted while the answer is held back.
5. **A harness check that can never fail.** Test: E3's five failing cases in Task 7, each run as a Playwright process of its own that must exit non-zero with its message.
6. **The iPhone bundle holds web-only code, or the check cannot find a string in a compiled bundle.** Test: E6 in Task 6, three conditions broken in turn.
7. **A test result that leaks:** a session cookie in a log, a header printed by E9. Read each new script's output once.
8. **A sentence that claims a device or Safari run.** Read README.md, §10 and the guides for one.

---

### Task 1: A sign-in starts without `Sec-Fetch-User` (G5)

Design: **`isClick`**; "Security", Starting a sign-in; QLT-12.

**Files:** Modify `pkg/auth/websignin.go`, `pkg/auth/websignin_test.go`, `pkg/auth/session_signin_test.go`, `pkg/auth/sessionroutes.go` (a comment), `pkg/auth/service.go` (a comment), `pkg/auth/CLAUDE.md`, `app/page/CLAUDE.md`.

**Interfaces:** `func isClick(r *http.Request) bool`, unchanged in name and callers. It is true when `Sec-Fetch-Site` is `same-origin`, `Sec-Fetch-Mode` is `navigate`, `Sec-Fetch-Dest` is `document`, and `Sec-Fetch-User` is absent or `?1`. A present header of any other value, the empty one included, is refused.

- [ ] **Step 1: Write the failing tests.**
  - `TestG5StartsWithoutSecFetchUser` (websignin_test.go), two subtests. `GET /auth/web/start`: on a `newSessionBed`, `GET /auth/web/start?return=/trips/1` with the three headers and no `Sec-Fetch-User` answers `302` to the fake's authorize address and sets the flow cookie. `BeginWebSignIn`: with the same headers it returns `nil` and the recorder holds `302`.
  - `TestW23BeginOrigin`: "no user" leaves the refused map. It gains `"user ?0"` (`Sec-Fetch-User: ?0`), `"cross-site, no user"` and `"same-site, no user"` (that `Sec-Fetch-Site`, and no `Sec-Fetch-User`). The other rows stay.
  - `TestS2StartNeedsAClick`: the subtest `Sec-Fetch-User=` goes, since that request now starts; `Sec-Fetch-User=?0` stays, and so do both values of the other three headers. Add the subtests `cross-site, no user` and `same-site, no user`, each answered `/signin?error=restart&return=%2Ftrips%2F1` with no `Set-Cookie`.
- [ ] **Step 2: Run** `go test ./pkg/auth -run 'TestG5|TestW23BeginOrigin|TestS2StartNeedsAClick' -count=1`. Expected: `TestG5…` fails with `303` and `ErrCrossSite`; the new refused rows pass.
- [ ] **Step 3: Implement** `isClick`.
- [ ] **Step 4: The words** (QLT-12). No place may still say that a sign-in proves a person's click:
  - websignin.go: the comments on `ErrCrossSite` and on `isClick` say "a navigation that a page of the app's own origin made"; `isClick`'s adds that `Sec-Fetch-User` may be absent, since Safari never sends it, and that the check no longer proves a press.
  - service.go, the comment on `BeginWebSignIn`, and sessionroutes.go, the comment on `serveStart`: the same wording in place of "a person's click".
  - pkg/auth/CLAUDE.md, "The flow": `ErrCrossSite` unless the first three headers hold and `Sec-Fetch-User` is absent or `?1`; one sentence that a script on the app's own page could therefore start a sign-in, and that another site cannot. Its routes table row for `GET /auth/web/start` says "by a navigation from the app's own page".
  - app/page/CLAUDE.md, the `auth.ErrCrossSite` line: "(another site, a typed address, an old browser)".
- [ ] **Step 5: Run** `go build ./... && go vet ./pkg/auth ./app && gofmt -l pkg app && REQUIRE_POSTGRES=1 go test ./pkg/auth ./app -count=1`. Expected: `gofmt` prints nothing, both `ok`.
- [ ] **Step 6: Commit** `auth: a sign-in starts without Sec-Fetch-User`.

---

### Task 2: The server's entries and README.md (G1, G2, G4, G6's README.md half)

Design: **The server's entries**; "Infrastructure and dependencies", Config keys; **The other starters**, step 4; the rows on domain/orders and main_test.go in "Fit with existing features"; QLT-16.

**Files:** Modify `main.go`, `main_test.go`, `README.md`, `app/controller/example/controller.go`, `domain/orders/service.go` (a comment), `domain/CLAUDE.md`, `docs/BEST_PRACTICES.md` ("Websocket controllers" alone). Create `app/controller/example/controller_test.go`.

**Interfaces — produces:**

```go
// main.go
func routes() []interface{}   // today's three entries, then app.WebApp(func() fs.FS { return os.DirFS("kit/fixture/dist") })
func services() []interface{} // today's, then auth.NewService
func models() []interface{}   // &SampleModel{}, &auth.Session{}

// the config struct gains, after Postgres
Auth struct {
	Provider      string `yaml:"provider" config:"auth_provider"`
	Issuer        string `yaml:"issuer" config:"auth_issuer" env:"AUTH_ISSUER"`
	Resource      string `yaml:"resource" config:"auth_resource" env:"AUTH_RESOURCE"`
	JWKSURL       string `yaml:"jwks_url" config:"auth_jwks_url" env:"AUTH_JWKS_URL"`
	ClientID      string `yaml:"client_id" config:"auth_client_id" env:"AUTH_CLIENT_ID"`
	WorkOSBaseURL string `yaml:"workos_base_url" config:"auth_workos_base_url"`
	APIKey        string `yaml:"api_key" config:"auth_api_key" env:"AUTH_API_KEY"`
	WebSecret     string `yaml:"web_secret" config:"auth_web_secret" env:"AUTH_WEB_SECRET"`
} `yaml:"auth"`

// app/controller/example/controller.go
var socketLife = time.Hour
```

`main()` calls the three functions. `host, port := app.ListenAddr("localhost", 8080)` and `app.NewApp(host, port, …)` stay as `TestMainUsesListenAddr` reads them. The struct has eight `Auth` fields: config.yml's `app_redirect_uri` has no field until §4, and main.go ignores it.

- [ ] **Step 1: Write the failing tests** (main_test.go unless named).
  - `taggedEnv` gains `AUTH_ISSUER`, `AUTH_RESOURCE`, `AUTH_JWKS_URL`, `AUTH_CLIENT_ID`, `AUTH_API_KEY`, `AUTH_WEB_SECRET` (G1, through `TestConfigEnvTags`).
  - `TestConfigYMLHasNoSecrets` (G1) also wants `auth_api_key` and `auth_web_secret` empty, `auth_issuer` and `auth_resource` `https://replace-me.invalid`, and `auth_client_id` `client_REPLACE_ME`.
  - `TestCIConfigTracksConfigYML` (G1) also wants CI's `auth.web_secret` empty.
  - `TestG2ProductionStart`. A helper `start(t *testing.T, dir string) (handler http.Handler, panicked string)` changes to `dir` and builds the app from `routes()`, `models()`, `&config{}` and `services()`, in which the constructor that returns `postgres.Service` is replaced by one that returns `fakePostgres`; `handler` is the built app's `Handler()`. In a temporary directory holding a copy of config.yml and `kit/fixture/dist/index.html`, with `ENV=PRODUCTION`: with `AUTH_API_KEY` and `AUTH_WEB_SECRET` set to 48 made-up characters it does not panic; with `AUTH_API_KEY` empty the panic text holds `auth_api_key`; with `AUTH_WEB_SECRET` empty it holds `auth_web_secret`. Then, outside production, in a directory holding .basetobase/ci/local.yml as `local.yml` and no export, with every `taggedEnv` name empty: the panic text holds `auth_web_secret`.
  - `TestG4NoExport`: outside production, the same directory with `AUTH_WEB_SECRET` set: `GET /` answers `503`, `application/problem+json`, detail `web app not built`; `GET /health` answers `200`; `GET /hello` and `GET /v1/orders` with no caller answer `401`.
  - `TestG6OtherStartersSignIn` (§1 named it `TestOtherStartersSignIn`; it carries its id now, as its neighbours do) gains README.md's half: every `go run .` that is not `go run ./…` follows `AUTH_WEB_SECRET=$(openssl rand -base64 48) ` directly; the file holds `go run ./pkg/auth/authtest/fakeworkos -addr :9100 -client-id client_test`, `.basetobase/ci/sign-in.sh`, and the sentence ``A `local.yml` copied before sign-in was added has no `auth` section, so the server stops at start naming an `auth` key: copy the file again.``
  - `TestSocketEndsAfterItsLife` (controller_test.go): with `socketLife` 100 ms, a websocket client of an `httptest` server over `SocketController{}.SOCKET` sends one message and reads one answer; within 2 s its next read fails and the handler has returned.
  - `TestSocketEndsAfterItsLifeWhenTheClientStopsReading` (controller_test.go): with `socketLife` 300 ms, over a listener whose connections' writes stall once told to, a client reads one answer, the writes stall and it sends five more messages; the handler has returned within 2 s of the life's end.
- [ ] **Step 2: Run** `go test . ./app/controller/example -count=1`. Expected: the new tests fail; `routes` is undefined.
- [ ] **Step 3: Implement** main.go and the deadline (plan ruling 2). In docs/BEST_PRACTICES.md, "Websocket controllers", the sample gains the deadline line and one sentence: a socket that a signed-in caller holds ends after a stated life, since its caller is checked at the handshake alone.
- [ ] **Step 4: The orders lines.** `orders.NewService`'s comment and domain/CLAUDE.md each gain: a real app checks `Identity.Subject` on each record it reads or writes; this store does not, every signed-in caller sees the same sample orders, and it is not a shape to copy.
- [ ] **Step 5: README.md.** "Run locally" becomes: Postgres on localhost:5432; copy .basetobase/ci/local.yml to `local.yml`; start the fake WorkOS with the command above; start the server with `AUTH_WEB_SECRET=$(openssl rand -base64 48) go run .`; `.basetobase/ci/sign-in.sh` prints the two headers a signed-in call needs, and a call without them gets `401`; the sentence of Step 1 on an older `local.yml`. It serves on localhost:8080 and `GET /health` answers once it is up.
- [ ] **Step 6: Run** `go build ./... && go vet ./... && gofmt -l . && go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./... && REQUIRE_POSTGRES=1 go test . ./app/... ./domain/... -count=1`. Expected: `gofmt` prints nothing, every package `ok`.
- [ ] **Step 7: Commit** `main: sign-in, sessions and the web app on this server`.

---

### Task 3: `withKit`, the development proxy (K21)

Design: **`withKit`**; **Developing**.

**Files:** Create `kit/metro.js`; test `kit/src/metro.ios.test.ts` (Node's `http` on both sides; one preset is enough, as for UI2). Modify `kit/package.json` (`"./metro": "./metro.js"`), `kit/tsconfig.json` (`include` gains `metro.js`), `kit/src/package.test.ts` if it lists the exports.

**Interfaces — produces:**

```js
/**
 * @template {{ server?: { enhanceMiddleware?: (middleware: Handler, server: unknown) => Handler } }} Config
 * @param {Config} config  getDefaultConfig(__dirname)
 * @param {{ reservedPaths: string[]; target?: string }} options  target: default 'http://127.0.0.1:8080'
 * @returns {Config}
 */
function withKit(config, options) {}
module.exports = { withKit };
```

Rules: it returns a copy of `config` whose `server.enhanceMiddleware` first applies the one already there. A request whose path, without its query, matches `new RegExp(pattern)` for any pattern goes to `target` through `node:http` with its method, address, headers and body; the answer comes back with its status, every header as sent (two `Set-Cookie` lines stay two) and its body; no redirect is followed. Any other request, and any request with an `Upgrade` header, is Metro's. No server at `target`: `502`, `Content-Type: application/problem+json`, body `{"type":"about:blank","title":"Bad Gateway","status":502,"code":"unavailable","detail":"no server at <target>"}`. `reservedPaths` missing or not an array throws `withKit needs reservedPaths`.

- [ ] **Step 1: Write the failing tests,** with a target server that records what it gets and a Metro handler that answers `metro`, over the four patterns `^/v[0-9]+(/|$)`, `^/auth/`, `^/\.well-known/`, `^/health(/|$)`:
  - `K21 a GET passes unchanged`: `GET /v1/orders?limit=20` with `Sec-Fetch-Site: same-origin` and `Cookie: a=b`: the target saw that method, address and both headers; the caller got its `200`, its body and its two `Set-Cookie` headers in order.
  - `K21 a POST with a body`: the target got the bytes of `{"sku":"a","quantity":1}`; the caller got `201` and `Location`.
  - `K21 a 303 is not followed`: the caller gets `303` with `Location: /signin?error=restart`, and the target got one request.
  - `K21 another path is Metro's`: `/`, `/index.bundle?platform=web` and `/healthy` answer `metro` and the target got nothing; `/health`, `/auth/session` and `/.well-known/x` reach the target.
  - `K21 a closed port`: `502`, the content type, and a body whose `status` is 502 and whose `code` is a string.
  - `K21 an enhanceMiddleware already there still runs`; `K21 no reservedPaths throws` with the sentence.
- [ ] **Step 2: Run** the file. Expected: `Cannot find module '../metro'`.
- [ ] **Step 3: Implement,** then run the file with `pnpm --filter @simplegoapp/kit run typecheck && pnpm --filter @simplegoapp/kit run lint`. Expected: all pass.
- [ ] **Step 4: Commit** `kit: withKit, the development proxy`.

---

### Task 4: `checkApp` (K19)

Design: **`checkApp`**; **The kit as a dependency**; **`RETURN_ADDRESS`**, Fails; **`EXPO_PUBLIC_API_URL`**; SEC-27.

**Files:** Create `kit/app-check.ts`, `kit/test/appTree.ts`; test `kit/src/app-check.test.ts`. Modify `kit/package.json` (`"./app-check": "./app-check.ts"`), `kit/tsconfig.json` (`include` gains `app-check.ts`).

**Interfaces — produces:**

```ts
// kit/app-check.ts: node:fs and node:path alone, and RETURN_ADDRESS from ./src/client/returnAddress
/** one sentence for each problem of the app whose repository is at root; [] for none; it never throws */
export function checkApp(root: string): string[];

// kit/test/appTree.ts
/** writes a right app tree into a new temporary directory, with changes applied (null removes a file), and returns its root */
export function appTree(changes?: Record<string, string | null>): string;
```

The right tree: `go.mod` requiring `github.com/aghchan/simplegoapp v0.0.0-20270101000000-0123456789ab`; `config.yml` with `auth.app_redirect_uri: exp://app.invalid/auth`; `client/package.json` with `"@simplegoapp/kit": "github:aghchan/simplegoapp#0123456789abcdef0123456789abcdef01234567&path:/kit"`; `client/src/client.ts` naming `EXPO_PUBLIC_API_URL`; `client/src/app/` with `_layout.tsx`, `index.tsx`, `+not-found.tsx`, `[id].tsx` and `(tabs)/index.tsx`; `.github/workflows/client.yml` with a job `client` that has `permissions: contents: read`, and `.github/workflows/phone.yml` with `uses: aghchan/simplegoapp/.github/workflows/phone-update.yml@main`.

Sentences, in this order, files sorted within an item. It reads text line by line and loads no YAML library.

| When | Sentence |
|---|---|
| `client/package.json`, `go.mod`, `config.yml` or `client/src/app` is not there | `` `<path>` is missing. `` |
| The kit is no dependency of that form | `` `client/package.json` must take the kit as "@simplegoapp/kit": "github:aghchan/simplegoapp#<commit or tag>&path:/kit". `` |
| go.mod has no such requirement | `` `go.mod` does not require github.com/aghchan/simplegoapp. `` |
| The two differ: a 40-character commit whose first 12 characters do not end go.mod's pseudo-version, or a tag that is not go.mod's version | `` The kit is at <a> and `go.mod` is at <b>: both must name one commit, or one tag. `` |
| A `uses: aghchan/simplegoapp/…@<ref>` with another ref, outside a comment; the owner and repository in any case, the key bare or in quotes | `` `.github/workflows/<file>` calls aghchan/simplegoapp at `<ref>`; it must be `main`. `` |
| A job `client` with no `contents: read` under a `permissions:` of the job or of the file, or with any other permission there; the `permissions` may be a block or a flow mapping, `{ contents: read }` | `` `.github/workflows/<file>`: the `client` job needs `permissions: contents: read`. `` |
| `jobs` or the `client` job is a flow mapping (`{…}`); one of them, or the `permissions` the job is read by, is an alias (`*name`); or a key at the top of the file, under `jobs` or under the `client` job is a merge key (`<<`), a `? key`, an alias, behind an anchor or a tag, or in double quotes with a backslash: shapes the line reader cannot read | `` `.github/workflows/<file>`: write `jobs` and the `client` job as blocks, a key to a line. `` |
| `auth.app_redirect_uri` is set, not empty, and not `RETURN_ADDRESS` | `` `config.yml`: auth.app_redirect_uri must be exp://app.invalid/auth. `` |
| `auth` is a flow mapping (`{…}`) or an alias, its `app_redirect_uri` is an alias or stands on the line after its key, or a key at the top of the file or under `auth` is of those same shapes | `` `config.yml`: write `auth` as a block, a key to a line. `` |
| A file under `client/src/`, whatever its ending, or a workflow, names another `EXPO_PUBLIC_[A-Za-z0-9_$]+`, compared whole | `` `<path>` names <NAME>; `EXPO_PUBLIC_API_URL` is the only `EXPO_PUBLIC_` variable. `` |
| A file under `client/src/app/` ends `.web`, `.ios`, `.android` or `.native` before its extension | `` `client/src/app/<path>`: a route file has no platform ending. `` |
| It has any other dot before its extension, but for a name that is one variable segment, `[id]` or `[...rest]`, whose dots are in no address | `` `client/src/app/<path>`: a route file has no dot in its name. `` |
| A directory under `client/src/app/` that holds a file has a dot in its name, but for a group, `(x)`, or a variable segment, `[x]` or `[...x]`; once for each such directory, after the files' sentences | `` `client/src/app/<path>`: a route directory has no dot in its name. `` |

- [ ] **Step 1: Write the failing tests,** each `expect(checkApp(appTree(…))).toEqual([…])` with the whole sentence:
  - `K19 a right tree` is `[]`; so is one whose kit and go.mod name the tag `v0.3.0`, and one with no `.github` directory and no `auth.app_redirect_uri`.
  - `K19 commits that differ`; `K19 a tag in one and a commit in the other`; `K19 the kit from a workspace` (`workspace:*`: the "must take the kit" sentence).
  - `K19 a workflow that names a commit`; `K19 a client job without its permission`, and with `contents: write`.
  - `K19 another return address` (`myapp://auth`).
  - `K19 another EXPO_PUBLIC_ name`, in `client/src/client.ts` and in a workflow, one sentence each.
  - `K19 a route file with a platform ending` (`planner.web.tsx`) and `K19 one with a dot` (`a.b.tsx`); `K19 a route directory with a dot` (`a.b/index.tsx`), and a right tree with `[...rest].tsx`.
  - `K19 a client job that cannot be read` and `K19 an auth section that cannot be read`: each shape of the two rows above, a flow mapping, an alias, a merge key and a key the reader does not follow, one in double quotes with an escape among them (`"cli\u0065nt"`, `"\x61uth"`).
  - `K19 a right tree: permissions on one line`: `permissions: { contents: read }` on the job and on the file is `[]`; `{ contents: write }` and `{}` return the needs-permission sentence.
  - `K19 a missing file`, one case for each of the four, and `K19 a root that does not exist` returns the four sentences and does not throw.
- [ ] **Step 2: Run** the file. Expected: `Cannot find module '../app-check'`.
- [ ] **Step 3: Implement,** then run the file under both presets with the type-check and lint. Expected: all pass.
- [ ] **Step 4: Commit** `kit: checkApp`.

---

### Task 5: The fixture: a package, its types and the signed-in app (K20, G3, K19 and UI4 on the fixture)

Design: **The fixture app**, Does 1 and 2; **The app checklist**, items 1 to 5; **Client types**; **`withKit`** (`reserved-paths.json`); the workspace and `.gitignore` rows of "Fit with existing features"; BLD-15.

**Files:**
- Create under `kit/fixture/`: `package.json`, `app.json`, `tsconfig.json`, `eslint.config.js`, `jest.config.js`, `metro.config.js`, `reserved-paths.json`, `UI_ADDENDUM.md`, `assets/icon.png`, `src/client.ts`, `src/api/schema.d.ts` (made by `types`), `src/app/_layout.tsx`, `src/app/index.tsx`, `src/app/account.tsx`, `src/app/signin.tsx`, `src/app/+not-found.tsx`; tests `src/checks.test.ts`, `src/orders.test.tsx`.
- Modify: `pnpm-workspace.yaml`, `pnpm-lock.yaml` (by `pnpm install`), `.gitignore`, `kit/eslint.config.js`, `kit/jest.config.js`, `main_test.go`.

**Rules**
- `pnpm-workspace.yaml`: `packages` gains `kit/fixture`; `overrides: { 'openapi-typescript>typescript:peer': '>=5' }`.
- `.gitignore` gains `kit/fixture/dist/`, `kit/fixture/dist-ios/`, `kit/fixture/.e2e/`, `.expo/`, `expo-env.d.ts`, `test-results/`, `playwright-report/`.
- `kit/eslint.config.js` starts with `{ ignores: ['fixture/**'] }`. `kit/jest.config.js` keeps its `testMatch`; when jest's file map complains of the fixture, both projects gain `modulePathIgnorePatterns: ['<rootDir>/fixture/']`.
- `package.json`: name `@simplegoapp/kit-fixture`, private, `"main": "expo-router/entry"`. Dependencies: `"@simplegoapp/kit": "workspace:*"`, every kit peer, `expo-updates` `~58.0.25`, and the router's own needs that the kit lists as dev dependencies (`expo-linking` to `@react-native/metro-config`), each written as the kit's dev column writes it. Dev: `@playwright/test` `1.66.1`, `openapi-typescript` `7.13.0`, and the kit's jest, TypeScript and eslint rows. Scripts:

```json
"start": "expo start",
"types": "openapi-typescript ../../api/v1/openapi.yml -o src/api/schema.d.ts",
"types:check": "openapi-typescript ../../api/v1/openapi.yml -o src/api/schema.d.ts --check",
"typecheck": "tsc --noEmit",
"lint": "eslint .",
"test": "jest",
"check": "pnpm run types:check && pnpm run typecheck && pnpm run lint && pnpm run test"
```

- `app.json`, as checklist item 2: `name` "Kit fixture", `slug` "kit-fixture", `platforms` `["ios", "web"]`, `userInterfaceStyle` "automatic", `icon` and `web.favicon` `./assets/icon.png`, `web.output` "single", `runtimeVersion` `{ "policy": "sdkVersion" }`, `plugins` `[["expo-router", { "sitemap": false }]]`.
- `tsconfig.json`: the two settings `kit/tsconfig.json` has (`types`, `moduleSuffixes`), `strict`, `noEmit`; it reads `src` and, from Task 7, `e2e` and `playwright.config.ts`. `eslint.config.js` spreads `uiRules` and ignores `dist/`, `dist-ios/` and `e2e/`. `jest.config.js`: the two presets as the kit's, `testMatch` `<rootDir>/src/**/*.test.{ts,tsx}`, the kit's setup files by path, a transform that includes `@simplegoapp/kit`, and `dist/`, `dist-ios/` and `e2e/` ignored.
- `metro.config.js`: `withKit(getDefaultConfig(__dirname), { reservedPaths: require('./reserved-paths.json') })`.
- `reserved-paths.json`: the JSON array `app.ReservedPaths(routes())` returns.
- `src/client.ts`: `export const client = createClient<paths>({ serverUrl: process.env.EXPO_PUBLIC_API_URL ?? '' })` for now; Task 6 adds the build with no server.
- `src/app/_layout.tsx`: `AppRoot` with `client` and the links "Orders" `/` and "Account" `/account`; `export { RootError as ErrorBoundary }`; `export const unstable_settings = { screenErrorBoundary: ScreenError }`. `account.tsx`, `signin.tsx` and `+not-found.tsx` each re-export `AccountScreen`, `SignInRoute` and `NotFoundScreen` as their default.
- `src/app/index.tsx`: a `Screen` titled "Orders" with one `useInfiniteQuery` (key `['orders']`, `GET /orders` with `limit: 20` and the page's `cursor`, through `unwrap`, with the query's `signal`; the next cursor is `next_cursor`, and the empty string means none) in a `DataView` with the words of plan ruling 8, whose `children` draw a `FlatList` of `ListRow`s that ends with `LoadMore`.
- `UI_ADDENDUM.md`: the fixture adds no component, and says so in the form `checkInventory` reads.

- [ ] **Step 1: Write the failing tests.**
  - `TestG3ReservedPaths` (main_test.go): `kit/fixture/reserved-paths.json` equals `app.ReservedPaths(routes())`; on a difference the message prints the right content as JSON.
  - `src/checks.test.ts`, under the iOS preset alone where it starts a process:
    - `K19 the fixture as an app`: a temporary root whose `client/` is a copy of the fixture without `node_modules`, `dist`, `dist-ios` and `.e2e`, beside this repository's `go.mod` and `config.yml`. `checkApp(root)` is exactly the two sentences of item 1 that a workspace package gets, "must take the kit" and "does not require", and nothing else.
    - `UI4 the fixture's inventory`: `checkInventory` over `UI_ADDENDUM.md` and the fixture's own components (none) is `[]`.
    - `K20 the types are current`: `openapi-typescript` over `api/v1/openapi.yml`, written to a temporary file, equals `src/api/schema.d.ts`.
    - `K20 types:check fails on one added line, and types puts it right`: in a temporary copy of the spec and the types, with one line appended to the types, the `--check` command exits non-zero; the command without `--check` then makes the copy equal to the committed file.
  - `src/orders.test.tsx`, both presets, with `EXPO_PUBLIC_API_URL` set to `https://fixture.example` before the modules load (a phone's `createClient` throws on an empty one), the kit's fake server and a signed-in person from `kit/test/`: `fixture orders: loading` draws "Loading orders…"; `: a failure` draws "Couldn't load your orders." with "Try again"; `: none` draws "No orders yet."; `: a page` sends `GET /v1/orders?limit=20`, draws a row's `sku` and `2 · pending`, and with a `next_cursor` of `c1` a press on "Load more" sends `limit=20&cursor=c1`; with an empty `next_cursor` there is no "Load more".
- [ ] **Step 2: Run** `go test . -run TestG3 -count=1`. Expected: the file is missing.
- [ ] **Step 3: Make the package and install:** `pnpm install` from the root. Expected: it passes under strict peers, with the override. Without the override it ends in a peer error for `openapi-typescript`; see that once. Pick versions older than a day within each range.
- [ ] **Step 4: Run the new jest files.** Expected: they fail for the missing files. Then `pnpm --dir kit/fixture run types`, write the rest, and run them again with `pnpm --dir kit/fixture run check`. Expected: all pass.
- [ ] **Step 5: Run** `env -u AI_AGENT -u CLAUDECODE make check-kit` once, since the kit's configurations changed, and `go test . -count=1`. Expected: both pass.
- [ ] **Step 6: Commit** `kit: the fixture app, signed in`.

---

### Task 6: The fixture's other routes, the build with no server and the bundle check (K25, E6, the `check-kit` line)

Design: **The fixture app**, Does 3; **Web-only screens**; **`EXPO_PUBLIC_API_URL`**; **CI**, the `check-kit` row; **The guides**, Does 4.

**Files:**
- Create under `kit/fixture/`: `src/server.ts`, `src/app/gallery.tsx`, `src/app/long-list.tsx`, `src/app/broken.tsx`, `src/app/web-only.tsx`, `src/web/WebOnly.web.tsx`, `src/web/WebOnly.tsx`, `check-bundles.mjs`, `CLAUDE.md`; tests `src/noServer.test.tsx`, `src/routes.test.tsx`, `src/bundles.test.ts`.
- Modify: `kit/fixture/src/client.ts`, `kit/fixture/src/app/_layout.tsx`, `kit/fixture/package.json`, `Makefile`, `README.md`.

**Interfaces — produces:**

```ts
// src/server.ts
/** false on a phone whose EXPO_PUBLIC_API_URL is empty or unset, and on the web when it is set and empty */
export const hasServer: boolean;
// src/client.ts
export const client: AppClient<paths> | undefined; // undefined without a server: createClient is never called then
```

```
node check-bundles.mjs [webDir=dist] [iosDir=dist-ios]
```

Rules
- `check-bundles.mjs` reads every file of both directories as bytes. It exits 0 only when the web marker `sga-fixture-web-only-7d1c` is in the web export and not in the iPhone's, and the plain marker `sga-fixture-plain-4b9e` is in the iPhone's. Otherwise it exits 1 and names the condition: `the web-only marker is not in the web export`, `the web-only marker is in the iPhone bundle`, `the plain marker is not in the iPhone bundle`.
- `src/app/web-only.tsx` is `export { default } from '../web/WebOnly';`. `WebOnly.web.tsx` is a `Screen` titled "Web only screen" with a `Text` holding the web marker. `WebOnly.tsx` is `<WebOnlyScreen title="Web only screen" back={{ href: '/' }} />` beside a `Text` holding the plain marker.
- `gallery.tsx` re-exports `Gallery` from `@simplegoapp/kit/gallery`. `long-list.tsx` and `broken.tsx`: plan ruling 8; the long list is a `Screen` with `scroll={false}`.
- With a server the layout's links are the four of plan ruling 8. Without one it draws no `AppRoot`: `UIProvider`, the `Header` with "Gallery" and "Long list", and the `Stack` with `headerShown: false`. `/gallery` and `/long-list` open; every other route file of the fixture redirects to `/gallery`; an unknown address shows `NotFoundScreen`. `RootError` and `ScreenError` are exported as before.
- `package.json`: `"export:web": "expo export --platform web --output-dir dist"`, `"export:ios": "expo export --platform ios --output-dir dist-ios"`, and `check` ends `&& pnpm run export:web && pnpm run export:ios && node check-bundles.mjs`.
- `Makefile`: `check-kit` gains a last line, `EXPO_NO_TELEMETRY=1 pnpm --filter @simplegoapp/kit-fixture run check`.

- [ ] **Step 1: Write the failing tests.**
  - `src/noServer.test.tsx`, both presets, with `EXPO_PUBLIC_API_URL` set to `''` before the modules load, and a `fetch` that fails the test when called:
    - `K25 / ends on the gallery` and `K25 /account ends on the gallery`: the level-1 heading is "Gallery".
    - `K25 the header has its two links`: "Gallery" and "Long list", and neither "Orders" nor "Account".
    - `K25 /signin, /broken and /web-only end on the gallery`.
    - `K25 an unknown address`: "Not found", and "Back" ends on the gallery.
    - `K25 no request is sent`.
    - `K25 the variable unset`: on the web the whole app ("Checking sign-in…", and one `GET /auth/session`); on the phone the gallery.
  - `src/routes.test.tsx`, both presets, signed in: `fixture /broken` draws "Something went wrong" under the header, and `DateField` is nowhere in what is drawn; `fixture /long-list` draws "Row 1" and a "Load more" that adds "Row 52" with no request; `fixture /web-only` draws the web marker on the web and "This screen is on the web. Open the app in a browser to use it." on the phone.
  - `src/bundles.test.ts`, iOS preset: over two made-up directories, `E6 a right pair` exits 0; `E6 the web marker missing from the web export`, `E6 the web marker in the iPhone bundle` and `E6 the plain marker missing from the iPhone bundle` each exit 1 with that condition's sentence; `E6 the markers are the modules'`: each source file holds its marker once.
- [ ] **Step 2: Run** the three files. Expected: they fail for the missing routes and script.
- [ ] **Step 3: Implement,** and run them again. Expected: all pass.
- [ ] **Step 4: Run the whole `check`:** `EXPO_NO_TELEMETRY=1 pnpm --dir kit/fixture run check`. Expected: both exports are written and `check-bundles.mjs` exits 0. Then see E6 fail for real once: put the web marker into `WebOnly.tsx`, export the iPhone bundle, and expect exit 1 with the second sentence; take it out again. If an export asks expo.dev for anything, find the setting that stops it; an export may not need the network.
- [ ] **Step 5: `kit/fixture/CLAUDE.md`,** at most a screenful: what the fixture is for (E1 to E6, E8, E9, and H2 later); it is never deployed and is no starter; its orders have no owner and are not a shape to copy; the build with no server is the fixture's alone; to add a route: the file in `src/app/`, its jest test per state, its visit in `e2e/harness.e2e.ts`, and a flow in `e2e/` when it writes; how to run `check` and the browser tests. README.md gains one sentence: until `pnpm --dir kit/fixture run export:web` has run, the server's web app paths answer `503` `web app not built`, and the API serves.
- [ ] **Step 6: Run** `env -u AI_AGENT -u CLAUDECODE make check-kit`. Expected: it passes, the new last line included; note its time against the `kit` job's 10 minutes.
- [ ] **Step 7: Commit** `kit: the fixture's gallery, its build with no server and the bundle check`.

---

### Task 7: The browser harness, and that each check can fail (E3)

Design: **The browser harness**; **The kit as a dependency**, Does; "Scaling", The web export; UX-11; SCL-7; BLD-16, BLD-24.

**Files:**
- Create: `kit/e2e.js`, `kit/e2e.d.ts`; under `kit/fixture/`: `playwright.config.ts`, `e2e/people.ts`, `e2e/harness.e2e.ts`, `e2e/failing/playwright.config.ts`, `e2e/failing/stuck.config.ts`, `e2e/failing/checks.fail.ts`.
- Modify: `kit/package.json` (`"./e2e": { "types": "./e2e.d.ts", "default": "./e2e.js" }`), `kit/tsconfig.json` (the type-check reads `e2e.js` against `e2e.d.ts`), `kit/fixture/package.json`, `kit/fixture/tsconfig.json`. Perhaps `kit/src/screens/ScreenError.tsx` and `kit/src/screens/errors.test.tsx` (Step 5).

**Interfaces — produces:**

```ts
// kit/e2e.d.ts
import type { Page, PlaywrightTestArgs, PlaywrightTestConfig, PlaywrightTestOptions, PlaywrightWorkerArgs, PlaywrightWorkerOptions, TestType } from '@playwright/test';

export interface E2EOptions {
  /** the absolute path of the directory that holds the app's go.mod and config.yml; both commands run there */
  root: string;
  /** the command that starts the app's built server */
  server: string;
  /** default 8080 */
  port?: number;
}
export function e2eConfig(options: E2EOptions): PlaywrightTestConfig;
export const test: TestType<PlaywrightTestArgs & PlaywrightTestOptions, PlaywrightWorkerArgs & PlaywrightWorkerOptions>;
/** sets the fake WorkOS's user, then signs in through the real screens */
export function signIn(page: Page, user: { id: string; email: string }): Promise<void>;
```

```ts
// kit/fixture/e2e/people.ts
export const ana = { id: 'user_ana', email: 'ana@example.test' };
export const ben = { id: 'user_ben', email: 'ben@example.test' };
```

Rules
- `e2eConfig` throws `e2eConfig needs root, an absolute path` and `e2eConfig needs server`. It returns: `testMatch: '**/*.e2e.ts'`; `workers: 1`; `fullyParallel: false`; `retries: 0`; `use.baseURL` `http://localhost:<port>`; `use.launchOptions.executablePath` from `E2E_CHROMIUM` (plan ruling 3); the two projects of plan ruling 4, Chromium both; and `webServer`, two entries, each with `cwd: root`, `timeout: 60_000`, `stdout: 'pipe'`, `stderr: 'pipe'` and `reuseExistingServer: false`. The first is `go run github.com/aghchan/simplegoapp/pkg/auth/authtest/fakeworkos -addr :9100 -client-id client_test`, ready at an address of the fake that answers under `400`. The second is `server`, ready at `http://localhost:<port>/health`.
- `test` is Playwright's, extended so that every page of the test's context is watched, and the test fails at its end with the first of:
  - `E2E: content security policy violation: <what the browser reported>`
  - `E2E: page error: <message>`
  - `E2E: <address> answered <status>`, for an app file (plan ruling 5)
  - `E2E: first load is <n> bytes, over 1875000` (plan ruling 6)
- `signIn` posts `{ id, email }` to `http://localhost:9100/_fake/user` and expects `204`; opens `/` when the page is blank; presses "Continue with Google"; and resolves when the header's "Account" link shows. It rejects with the banner's text when "Couldn't sign in." shows.
- `kit/fixture/playwright.config.ts`: `e2eConfig({ root: <the repository's root, from __dirname>, server: './kit/fixture/.e2e/server' })`, with `outputDir: 'test-results'`. The fixture's `"e2e"` script builds the server first: `go build -o .e2e/server ../.. && playwright test`. It needs the export of `export:web`, a `local.yml` at the root and `AUTH_WEB_SECRET`.
- `e2e/failing/playwright.config.ts` is a copy of the configuration with no `webServer`, `testMatch: '*.fail.ts'` and the `wide` project alone. `stuck.config.ts` is one whose only server is `sh -c 'echo stuck-line-5c1; sleep 600'` on port 8099 with `timeout: 3000`.

- [ ] **Step 1: Write the failing tests** (`e2e/harness.e2e.ts`; the cases of `checks.fail.ts` are named as below and each does the one thing on `/gallery`, signed in).
  - `E3 the harness fails on a policy violation`: the outer test runs `playwright test -c e2e/failing/playwright.config.ts -g "a policy violation" --trace off` as a process and expects exit 1 and `E2E: content security policy violation` in its output. The case appends an inline `<script>` to the page.
  - `E3 the harness fails on a page error`: the case throws from a `setTimeout` in the page. Expects `E2E: page error`.
  - `E3 the harness fails on a missing file`: the case answers one script of the export `404` and reloads. Expects `E2E:` with `answered 404`.
  - `E3 the harness fails on a first load over the budget`: the case answers the export's largest script with its own body and 2,000,000 bytes of comment after it, and reloads. Expects `E2E: first load is` and `over 1875000`.
  - `E3 the harness fails on a server that never answers`: `-c e2e/failing/stuck.config.ts` exits non-zero within 30 s with `stuck-line-5c1` in its output.
  - `E3 every route is clean`: signed in as `ana`, over `/`, `/account`, `/gallery`, `/long-list`, `/web-only`, `/broken`, `/signin` and `/nowhere`: after the sign-in every request went to the app's origin; `localStorage.length`, `sessionStorage.length` and `(await indexedDB.databases()).length` are 0 and `document.cookie` is `''`; the harness's own four checks pass. It prints the `first-load` annotation, the export's file count and size, and what each route fetched after its first load.
  - `E3 a route whose script is gone`: with the script that `/long-list` alone loads answered `404`, opening it from `/` draws "Something went wrong"; with the answer let through, a reload opens "Long list". Then the same again, ending with "Try again" in place of the reload: "Long list" opens (UX-11).
- [ ] **Step 2: Run** `harness.e2e.ts` as "Running the browser tests here" says. Expected: it cannot load `@simplegoapp/kit/e2e`.
- [ ] **Step 3: Implement the harness,** with an empty case file first, and run `E3 every route is clean`. Expected: it passes and prints a first load under 1,875,000 bytes. If the first load is over the budget, stop and report: the kit's size is then a finding for the coordinator, not a number to raise.
- [ ] **Step 4: Write the five cases and run the five `fails on` tests.** Expected: all pass. Then break each check in `kit/e2e.js` in turn and see its test fail.
- [ ] **Step 5: The route whose script is gone.** Run it with no kit change. If "Try again" opens the route, nothing changes. If the loader keeps the failure: in `ScreenError.tsx`, on the web, "Try again" reloads the page for an error of the loader's and calls `retry` for any other; say in a comment what marks the loader's error in this export; and `errors.test.tsx` gains `K18 a route whose script is gone`, under the web preset, which presses "Try again" on such an error and expects one reload and no `retry`, and for another error one `retry` and no reload. If the export has no script of one route alone, say so in the test's name and body, answer the whole route's lazy file set instead, and tell the coordinator.
- [ ] **Step 6: Run** the type-checks and lint of the kit and the fixture, and the whole of `harness.e2e.ts` at both sizes. Expected: all pass.
- [ ] **Step 7: Commit** `kit: the browser harness, with each check seen to fail`.

---

### Task 8: Signing in and out in a browser (E1, E2)

Design: E1, E2; **Sign-in on the web**; **Shared screens**, Sign in and Account; **`AppRoot`**, Fails ("`/signin` while signed in"); **Developing**, step 1 (the fake).

**Files:** Create `kit/fixture/e2e/signin.e2e.ts`. A kit file changes only to fix what a test shows, with a K test for it.

- [ ] **Step 1: Write the tests,** all on the harness's `test`.
  - `E1 sign in, the orders, sign out`:
    1. `/account`, signed out: "Continue with Google" shows and the address is still `/account`.
    2. `signIn(page, ana)`: the address ends `/account` and `ana@example.test` is drawn.
    3. The page makes 21 orders with `fetch('/v1/orders', { method: 'POST', … })`, each answered `201`, with the `sku`s of plan ruling 10; the test keeps their ids.
    4. On `/`: the 21st `sku` is not drawn before a "Load more" press. "Load more" is pressed until it is gone, at most 40 times; each press sends one `GET /v1/orders` with `limit=20` and the `cursor` the page before answered with; the 21st `sku` is then drawn, and the first of this run's was drawn on the way.
    5. On `/account`, "Sign out": the address is `/` and "Continue with Google" shows. A request of a new context with the cookie kept from before the sign-out, and `Sec-Fetch-Site: same-origin`, gets `401` from `GET /auth/session`.
  - `E2 each reason's banner`, a loop: `/signin?error=<reason>` draws the `Banner` "Couldn't sign in." with that reason's sentence of **Shared screens**, for the six; `error=nonsense` draws `unavailable`'s.
  - `E2 a made-up return`: `/auth/web/callback?code=x&state=y` ends on the sign-in screen with "That sign-in expired. Try again."; `signIn` then signs in.
  - `E2 a return to another site`: signed in, `/signin?return=//evil.example` ends at `/` of the app's origin.
  - `E2 the server cannot be reached`: with `/auth/session` aborted, `/` draws "Couldn't reach the server." with "Try again"; with the next answer held back, a press draws "Checking sign-in…"; aborted again, the error is drawn again; let through, a press ends on the sign-in screen.
- [ ] **Step 2: Run** the file at both sizes. Expected: each test passes, or fails for a stated reason in the fixture, the harness or the kit. For a kit fault: write the failing K test first, then the fix, and name both in the commit.
- [ ] **Step 3: See each fail once:** E1 with step 5's expected status changed to `200`, E2 with one sentence changed. Put both back.
- [ ] **Step 4: Commit** `kit: sign-in, orders and sign-out in a browser`.

---

### Task 9: Two pages, two people (E5)

Design: E5; **The other tabs**; **Another person's sign-in**; **Ending a session**; "Security", The web session.

**Files:** Create `kit/fixture/e2e/people.e2e.ts`.

**Rules:** Every caller gets the same sample orders from this server, so the test answers `/v1/orders` itself, on every page of the context: it asks `GET /auth/session` with the context's own cookies, and fulfils with one order whose `sku` is `order of <email>`, or with `401` when the session check answers `401`. A helper `holdOrders(page)` returns `{ release() }` and keeps that page's next answer back.

- [ ] **Step 1: Write the tests.**
  - `E5 another person, with no sign-out before them`: pages A and B of one context, `ana` signed in, B on `/?keep=1` drawing `order of ana@example.test`. The context's cookies are cleared and A is reloaded: A shows the sign-in screen, and B still draws ana's order. B's next orders answer is held; `signIn(A, ben)`. While it is held: ana's order is not in B, and B's address is `/` with no query. After `release()`: B draws `order of ben@example.test`, and `/account` in B draws `ben@example.test`.
  - `E5 a sign-out`: A and B signed in as `ana`, B drawing her order. In A, `/account` and "Sign out". A, after the browser's Back, shows the sign-in screen and no order. B, whose `/auth/session` is aborted from before the press, shows the sign-in screen and no order.
  - `E5 a sign-out in another browser`: the page sits signed in as `ana` on `/?keep=1`. A second browser context signs in as `ana`, and on `/account` presses "Sign out everywhere" and confirms the dialog "Sign out everywhere?". For 2 s the first page still draws her order. The test then dispatches `visibilitychange` on the first page's document, which is visible: the sign-in screen shows, the address is still `/?keep=1`, and the `Banner` reads "Signed out." "Sign in again to carry on.". `signIn(page, ana)` ends on `/?keep=1`.
- [ ] **Step 2: Run** the file at both sizes. Expected: pass, or a stated fault; a kit fault gets its K test first.
- [ ] **Step 3: See the first test fail once** with the assertion "ana's order is not in B" moved to before `signIn(A, ben)`. Put it back.
- [ ] **Step 4: Commit** `kit: two pages and two people in a browser`.

---

### Task 10: The browser run of the UI standard (E4)

Design: E4; the UI standard's "Not proved by this PR", The browser run (B1), and its plan's "Handed to the browser run" (docs/superpowers/plans/2026-12-26-ui-kit.md); the brief's long-banner case.

**Files:** Create `kit/fixture/e2e/look.e2e.ts`; `kit/fixture/e2e/look.narrow.e2e.ts` and `kit/fixture/e2e/look.wide.e2e.ts` for the cases that name one size, which `kit/fixture/playwright.config.ts` gives to that project alone (`testIgnore`), so each runs once; `kit/fixture/e2e/looks.ts` for what the three share.

**Rules:** Each test runs in light and in dark (`colorScheme`), at both sizes unless it names one. A screenshot is attached to the test as `<screen>-<scheme>.png`; Playwright keeps it under `test-results/`. Nothing in this file is evidence of a phone or of Safari.

- [ ] **Step 1: Write the tests,** signed in as `ana` unless one says otherwise. Each B1 line is one test, named `E4 B1 <the line>`:
  - `no sideways scroll`: on `/gallery`, `/long-list`, the sign-in screen, `/account` and `/broken`, `document.documentElement.scrollWidth` is at most the window's width; a screenshot of each.
  - `the header stays at the top`: each of those scrolled to its end, `Header.root`'s top is 0.
  - `the scroll position is kept`: the `Gallery` scrolled to its end, a `failed` toast shown and "Dismiss" pressed: the position is as it was and focus is on the title; and after leaving and coming back, by the next screen's "Back" and by the browser's.
  - `the long list scrolls inside itself`: down to "Load more", and the page is no taller than the window.
  - `one level-1 heading`: each screen above has exactly one; on `/broken` it is "Something went wrong", under the header, and the text `DateField` is nowhere in the document.
  - `widths at 1280` (wide alone): a `Gallery` `Button` that is a direct child of a `Stack` is narrower than its column; a `TextField` and a `ListRow` there are as wide as it.
  - `every button and link box is at least 44 by 44`, on each screen above.
  - `the keyboard`: the Tab order of the `Gallery`; a `ChoiceDialog`'s list and "Cancel"; a `Columns` region, with the whole ring of the `Button` at the top left of its first column in view (DSN-23); Hover, Pressed and Focus each change a `Button`'s computed style.
  - `a confirming button keeps focus while busy`: on `/account`, "Sign out everywhere" confirmed with Enter while `/auth/signout/all` is held back: the confirming button has focus and is busy.
  - `the long confirm at 320` (narrow alone): its buttons are inside the window, and once confirmed its error line is too.
  - `the 50-option Select`: it opens with its 45th option in view, and focus is on it within 500 ms of the press; the time is printed whether or not it passes.
  - `the toasts at 320` (narrow alone): a screenshot of the "Undo" toast and of the `failed` toast with "Try again" and 60 characters (DSN-19, UX-31); `the current link`: a screenshot of the header's current link beside the app name (DSN-20); `the date field's font`: the computed `font-family` of a web date and time input equals a text input's (BLD-17).
  - And the design's own: `E4 unreachable at 320`: with `/auth/session` aborted, one level-1 heading, "Opening", and no sideways scroll. `E4 not found at 320`: `/nowhere` has one, "Not found", and none. `E4 a long banner at 320`: on `/` with orders drawn and the next `/v1/orders` answered `503` after a reload of the query (the window's focus), the `Banner` "Couldn't refresh." with its "Try again" is inside the window and there is no sideways scroll.
- [ ] **Step 2: Run** the file. Expected: pass, or a stated fault. A fault of a component is the kit's: its C or K test first, then the fix, in this commit, named in its message.
- [ ] **Step 3: See three fail once:** the heading count with `2`, the 44 px floor with `48`, the `Select` limit with `1`. Put them back.
- [ ] **Step 4: Commit** `kit: the UI standard's browser run over the fixture`.

---

### Task 11: The `e2e` job, the kit as an app installs it, and the other starters' script (E8, E9)

Design: **CI**, the `e2e` row; "Infrastructure and dependencies", Tools; E8; E9; **The kit as a dependency**, Fails; INF-9 and its test note; INF-14.

**Files:** Create `kit/fixture/e2e/installed.mjs`, `kit/fixture/e2e/starters.sh` (mode 755). Modify `.github/workflows/ci.yml`.

**Rules**
- `starters.sh` (E9), from the root, with `local.yml` there and `AUTH_WEB_SECRET` set: starts the fake and `kit/fixture/.e2e/server`, waits at most 60 s for `/health`, and runs `.basetobase/ci/sign-in.sh`. It expects exactly two lines, and `GET /auth/session` with them as headers to answer `200` with `user_01TEST@example.test` in its body. It then stops the fake, runs the script again and expects a non-zero exit. A `trap` stops both programs. It prints `E9 ok`, and never a header's value.
- `installed.mjs` (E8), in a folder from `mkdtemp`, removed at the end:
  1. Packs the kit (`pnpm pack`) and makes a scratch project whose `package.json` holds exactly the packages checklist item 1 names, at its versions, with the kit from the packed file, and whose `pnpm-workspace.yaml` has the root file's settings. `pnpm install` must pass under strict peers (INF-9).
  2. There: a TypeScript `playwright.config.ts` that calls `e2eConfig` from `@simplegoapp/kit/e2e`, and one test file that imports `test`; `playwright test --list` exits 0 and lists the test. `node -e "require('@simplegoapp/kit/metro'); require('@simplegoapp/kit/eslint')"` exits 0. A jest test under `jest-expo` imports `checkApp` from `@simplegoapp/kit/app-check`, calls it on a directory that does not exist and gets four sentences.
  3. A second scratch project whose kit is `github:aghchan/simplegoapp#3080fcd642dcef6c20f7ae6a0e68891c3c0fbb9d&path:/kit`: `pnpm install` exits non-zero and its output holds `ERR_PNPM_INVALID_PATH`.
  4. It prints `E8 ok`, or the step that failed with that step's output, and exits 1.
- ci.yml gains the job below. `verify`, `plugin` and `kit` do not change. `<n>` is the newest major tag of `actions/upload-artifact`, read from github.com.

```yaml
  e2e:
    runs-on: ubuntu-latest
    timeout-minutes: 15
    permissions:
      contents: read
    env:
      EXPO_NO_TELEMETRY: '1'
    services:
      postgres:
        image: postgres:16-alpine
        env:
          POSTGRES_PASSWORD: password
        ports: ['5432:5432']
        options: >-
          --health-cmd "pg_isready -U postgres"
          --health-interval 2s
          --health-timeout 5s
          --health-retries 30
    steps:
      - uses: actions/checkout@v6
      - uses: actions/setup-go@v6
        with:
          go-version-file: go.mod
      - uses: actions/setup-node@v6
        with:
          node-version: 24
      - run: npm install --global pnpm@12.30.1
      - run: pnpm install --frozen-lockfile
      - run: pnpm --dir kit/fixture exec playwright install --with-deps chromium
      - run: pnpm --dir kit/fixture run export:web
      - run: cp .basetobase/ci/local.yml local.yml
      - run: |
          secret=$(openssl rand -base64 48)
          echo "::add-mask::$secret"
          echo "AUTH_WEB_SECRET=$secret" >> "$GITHUB_ENV"
      - run: pnpm --dir kit/fixture run e2e
      - run: kit/fixture/e2e/starters.sh
      - run: node kit/fixture/e2e/installed.mjs
      - if: always()
        uses: actions/upload-artifact@v<n>
        with:
          name: e2e-screenshots
          path: kit/fixture/test-results
          retention-days: 7
```

- [ ] **Step 1: Write both scripts and run them here,** each of the job's `run` lines but the Chromium install, in order, with this container's Postgres, database and `E2E_CHROMIUM` in place of the service. Expected: Playwright passes with every test of Tasks 7 to 10, then `E9 ok`, then `E8 ok`.
- [ ] **Step 2: See each fail once.** E9: with the fake left running for its second half, it exits 1. E8: with `"./metro"` taken out of a copy of the kit's exports before packing, step 2 fails; with the second project's commit replaced by this branch's head, which has `kit/`, step 3 fails. Put everything back.
- [ ] **Step 3: If `sign-in.sh` itself is wrong against the real routes** (BLD-18: E9 is its first real run), do not edit it in this pull request without saying so: it is under `.basetobase/`, which the review reads from `main`. Fix it, and tell the coordinator in the task's report.
- [ ] **Step 4: Read the job against the design's row:** the tools of "Infrastructure and dependencies", Tools; GitHub's own actions alone, each at a major tag; no cache (plan ruling 12); no retry; 15 minutes; the artifact kept 7 days.
- [ ] **Step 5: Commit** `ci: the e2e job, the kit as an app installs it, and the starters' script`.

---

### Task 12: The standard for TypeScript (R1)

Design: **The app checklist**; **Developing**; **Web-only screens**; **Client types**; **The kit as a dependency**; **The golden flow**; **The lens blocks**; the rows on CLAUDE.md, REVIEW.md and the lenses in "Fit with existing features"; the brief's lines for §10.

**Files:** Modify `docs/BEST_PRACTICES.md`, `CLAUDE.md`, `REVIEW.md`, `plugins/standard/skills/system-design/lenses/corduroy.md`, `kt-22.md`, `summit-six.md`, `plugins/standard/.claude-plugin/plugin.json`, `plugins/standard/standard_test.go`.

- [ ] **Step 1: Write the failing tests** (`plugins/standard/standard_test.go`; `go test ./plugins/...` is R1).
  - `TestTypeScriptBlocks`: each of the three lenses has exactly one line `## TypeScript`, after its `## Go` block and with no `## ` after it; the block's first line is ``- Apply to `kit/` and to an app's `client/`, never to `basetobase/`.``; with the heading the blocks have 7, 7 and 6 non-empty lines. `TestLensStyle` already holds the cap of 40.
  - `TestAppClientStandard`:
    - docs/BEST_PRACTICES.md has the line `## 10. App clients (TypeScript)`, and under its `### The app checklist` ten items, `1. ` to `10. `, in order, and no eleventh.
    - CLAUDE.md has the line `## The four golden flows` and the line the design gives under **The golden flow**, whole; REVIEW.md holds `"The four golden flows"`; neither holds `three golden flows`.
    - `kit/CLAUDE.md`'s `## Architecture rules` section holds each of the six lines of **The guides**, Does 1, whole; `kit/src/client/CLAUDE.md` and `kit/fixture/CLAUDE.md` exist.
  - `versionFloor` becomes `"0.7.0"`, the version `main` holds.
- [ ] **Step 2: Run** `go test ./plugins/... -count=1`. Expected: the two new tests fail, and the version check fails on `0.7.0`.
- [ ] **Step 3: The lenses.** Append to each of the three its block from **The lens blocks**, word for word, after a blank line. `plugin.json`'s version becomes `0.8.0`.
- [ ] **Step 4: CLAUDE.md and REVIEW.md.** The heading becomes "The four golden flows"; the design's "New screen" line follows "New connector tool"; REVIEW.md quotes the new heading. CLAUDE.md's Commands gain `pnpm --dir kit/fixture run e2e` with what it needs, in one line.
- [ ] **Step 5: docs/BEST_PRACTICES.md §10,** after §9, pointing to the kit's files for each rule and repeating none. Its parts:
  - **The app checklist**, the design's ten items, with these added:
    - Item 1 names every package: the kit, each kit peer, `expo-updates`, and the router's own needs that no peer covers, `expo-linking` to `@react-native/metro-config`, each with its pin (INF-9, BLD-21). This is the list E8 installs.
    - Item 3 says that an app's CI `local.yml` holds `auth.workos_base_url: http://localhost:9100` and `auth.client_id: client_test`, which the harness's fake serves (BLD-24).
    - Item 6 says that a return to the tab or the app re-reads every mounted query past "Fresh for", and that an app with a read budget sets `staleTime` on that query (SCL-13); and that the 1,875,000 bytes are the first load's, so a design states the bytes of a heavy route (SCL-7).
    - Item 8, for this part: one `client` job, with `permissions: contents: read`, a checkout with `persist-credentials: false`, and no Actions cache (SEC-27, plan ruling 12). The two callers are §3's (plan ruling 9).
    - Item 10 holds the orders line of "Fit with existing features".
  - **Web-only screens**, with one sentence that an app with such a screen copies `kit/fixture/check-bundles.mjs` into its `check`, and that this is tooling, not a kit module (QLT-15).
  - **Client types** and **The kit as a dependency**, each in a few lines.
  - **Developing**, steps 1 and 2 and its Fails line, with: in development a server-rendered page (`app.Page`) is opened on the server's own port, since the proxy passes the reserved paths alone (QLT-13). The phone step says that it has not been run on a device.
  - **Browser tests**: `e2eConfig`'s three inputs, the four checks, `signIn`, and `E2E_CHROMIUM`.
  - **Signing out**: it needs the server's answer; on a phone, a sign-out whose answer was lost says "Couldn't sign out. Try again.", and Account then offers "Remove saved data", which needs no network (FUN-21); signing out does not sign the browser out of Google, so on a shared browser the next "Continue with Google" may pick the same account (SEC-28).
  - Elsewhere in the file: §1's layout names `kit/fixture/`; any sentence that still says this repository's routes are public because no sign-in is registered is put right; §9 points to §10 for a screen.
- [ ] **Step 6: Run** `go test ./plugins/... . -count=1`, and the plugin's own check when the registry gives it: `npx -y @anthropic-ai/claude-code@2.1.311 plugin validate . --strict` and the same for `plugins/standard`. Expected: all pass.
- [ ] **Step 7: Commit** `standard: TypeScript in the lenses, the New screen flow and BEST_PRACTICES §10`.

---

### Task 13: The whole run

**Files:** none, unless a check fails.

- [ ] **Step 1: Read the guides against the design:** `kit/CLAUDE.md` (its first paragraph names the fixture and the three new entry points; Commands name the fixture's `check`), `kit/fixture/CLAUDE.md`, README.md. No sentence claims a device or a Safari run. Fix what is missing, in a commit of its own, `kit: the guides name the fixture`.
- [ ] **Step 2: Run everything CI runs.**

```bash
env -u AI_AGENT -u CLAUDECODE make check-kit
go build ./... && go vet ./... && gofmt -l . && go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...
make check-api && REQUIRE_POSTGRES=1 go test ./... -count=1
# then the e2e job's run lines, as in Task 11, Step 1
git status --short && git diff --stat origin/main -- docs/superpowers/specs docs/superpowers/plans
```

  Expected: every suite passes; `gofmt` prints nothing; `E9 ok` and `E8 ok`; the last command shows this plan file alone under `docs/superpowers/`, and no `node_modules`, export, `local.yml` or built server.
- [ ] **Step 3: Drop the database you made,** stop every program you started, and remove your scratch folders.
- [ ] **Step 4: Report** to the coordinator: E3's printed sizes (the first load, the export's files and bytes, each route's second wave), the `Select`'s time, the time of `make check-kit`, whether Task 7's Step 5 changed `ScreenError`, whether `sign-in.sh` needed a fix, and every kit fault the browser found with its K test.

---

## Coverage

**The design's tests**

| Test | Task |
|---|---|
| G5 | 1 |
| G1, G2, G4, G6's README.md half | 2 |
| K21 | 3 |
| K19 | 4; on the fixture 5 |
| K20, G3 | 5; K20's "`check` passes" 6 |
| K25, E6 | 6 |
| E3 | 7 |
| E1, E2 | 8 |
| E5 | 9 |
| E4 | 10 |
| E8, E9 | 11 |
| R1 | 12; the fixture's guide 6 |

**The design's elements**

| Element | Task |
|---|---|
| **`isClick`**, Does and Fails | 1 |
| **The server's entries**, Does 1 and 2, both Fails; Config keys | 2. Does 3 is the order of merges, done in §1 |
| **The other starters**, step 4 | 2; its script run as E9 in 11 |
| **`withKit`**, Does and Fails; `reserved-paths.json` | 3; 5 |
| **`checkApp`**, Does 1 to 4 and Fails; **The kit as a dependency**, Fails | 4; 11 (E8) |
| **The fixture app**, Does 1, 2, 3; **Client types**; **`EXPO_PUBLIC_API_URL`** | 5, 6 |
| **Web-only screens**, Does and Fails | 6 |
| **The browser harness**, Does, Fails, Bounds | 7 |
| **CI**, both rows | 6 (`check-kit`), 11 (`e2e`) |
| **The app checklist**, **Developing**, **The golden flow**, **The lens blocks** | 12 |
| **The guides**, Does 1 to 3 | §1 built them; R1 holds them in 12. Does 4: 6 |

**The lines the design's review handed to the plans, for this part**

| Line | Where |
|---|---|
| BLD-13, BLD-16, BLD-19 | `e2eConfig`'s `root`, as the design's revision 11 has it, and the fake by its full package path: Task 7 |
| BLD-15, BLD-20, QLT-14 | Task 5, `K19 the fixture as an app` |
| BLD-18 | Task 11, E9 and Step 3 |
| BLD-21, INF-9 and its install note | Task 12, item 1; Task 11, E8 step 1 |
| BLD-24 | Task 7; Task 12, item 3 |
| UX-11 | Task 7, Step 5 |
| SCL-7 and its E3 note | plan ruling 6; Tasks 7, 12 |
| SCL-13 | Task 12, item 6 |
| DSN-16 | plan ruling 8; Task 5 |
| QLT-12 | Task 1, Step 4 |
| QLT-13, QLT-15 | Task 12 |
| QLT-16 | plan ruling 2; Task 2 |
| SEC-27 and its K19 note | plan rulings 7 and 12; Tasks 4, 12 |
| SEC-28's and FUN-21's text | Task 12, Signing out |
| G5's two notes | Task 1: the test's name, and the cross-site and same-site rows |
| E1's notes on the shared store | plan ruling 10; Task 8 |
| E4's long-banner note | Task 10 |
| E8's `ERR_PNPM_INVALID_PATH` | Task 11 |
| G6 and G1 read files that ci.yml skips | nothing to build: a change under `.basetobase/` alone shows at the next run of `verify` and `e2e`, as **The other starters**, step 1, says |
| Test files under `kit/src/` | Global Constraints |

**Left for a later part**
- §3: the phone lines of §10 (plan ruling 9), and the lines §1's plan lists for §3.
- §4: `app.AppSignIn()`, `&auth.Handoff{}`, `auth_app_redirect_uri` in the struct, E7 and its note.
- thetraveler's own: what §1's plan lists for it; a Safari run on a Mac.

**Not tried before this plan was written.** Nothing here was built or run for it: the design's own probes are the evidence that a fixture on these pins exports, installs and runs under Chromium, and that the kit loads from `node_modules`. Each task that first meets one of these says what to expect and what to report when it differs: the install with the override (Task 5), an export with no network to expo.dev (Task 6), a route's own script in the export, the first load's size and the fake's ready address (Task 7), `playwright test --list` with no server (Task 11).

## Departures from the design

1. **main.go has `services()` and `models()` beside `routes()`** (plan ruling 1). The design names `routes()`. Reason: G2 and G4 build the app that main builds.
2. **`checkApp` has a fifth item, the `client` job's permission,** and fixed sentences (plan ruling 7). The design lists four. Reason: SEC-27 and its test note, settled in the review and handed to this plan. It reads YAML by line and indentation and not with a parser: a key may be bare or in quotes. The shapes it cannot read are a sentence of their own and never a pass. They are a `jobs`, `client` or `auth` written as a flow mapping, and a file that is one flow mapping. A `permissions` written as a flow mapping is read, since its one key is all that is looked for: `{ contents: read }` passes and any other gets the permission sentence. They are an alias, `*name`, where a value is read: as `jobs`, the `client` job, the `permissions` the job is read by (its own, or else the file's), `auth` or `app_redirect_uri`, on the key's line or the line after. And they are a key the reader does not follow, at the top of the file or directly under `jobs`, the `client` job or `auth`: the `? key` form, the merge key `<<`, bare or in quotes, an alias, a key behind an anchor or a tag, and a key in double quotes with a backslash, since an escape there may spell any key (`"cli\u0065nt"`). An `app_redirect_uri` whose value stands on the line after its key is one of them too. An anchor alone is read: a block behind `&name` is the block, so a `client` job that another job repeats by alias passes on what it says itself. A flow mapping counts wherever its `{` stands: on its key's line or the line after, on the `---` line, and behind an anchor or a tag. The dot of item 4 is looked for in every segment under `client/src/app/`, as BEST_PRACTICES §10 item 5 says and not in the file's name alone, as the design's item 4 says: `app.WebApp` answers 404 for a path whose last segment holds a dot, so `a.b/index.tsx` is a screen that a reload of its address does not open, and the rule is kept for every segment so that it needs no reading of which one comes last. A dotted directory has a sentence of its own, once, whatever it holds; a platform ending on a directory is reported as the dot it is. A group and a variable segment put no text of their own in an address, so `(a.b)`, `[...rest]` and `[...rest].tsx` pass. Other shapes are not claimed: a file with the same key twice is read at its first, and a YAML parser refuses that file. A call's ref is read from its line: in a flow mapping `,` and `}` end an unquoted ref, and a flow mapping on several lines is known by a `{` that no earlier line closed, counted without reading quotes or block text. The `EXPO_PUBLIC_` names are read as text too: in source a string counts as a name only as a key in brackets after `env`, with `\u` and `\x` escapes read first, and a string that goes on over a line's end is not claimed; in a workflow the prefix with a variable, a command or an expression directly behind it is a name, and `EXPO_PUBLIC_API_URL$SUFFIX` is not claimed, since it reads as the one name before another variable.
3. **`e2eConfig` reads `E2E_CHROMIUM`** (plan ruling 3), an input the design does not name. Reason: this container has Chromium for another Playwright than the pinned one and may not download one; CI leaves it unset.
4. **`e2eConfig` starts the fake and the server in `root`,** where the coordinator's notes (BLD-13) say "the directory above the one whose go.mod is nearest". Reason: the design's revision 11 made `root` a required input (BLD-19), and the design wins over the notes.
5. **`SocketController.SOCKET` gains a deadline, and docs/BEST_PRACTICES.md's sample with it.** The design's table says nothing of it. Reason: QLT-16, settled in the review. `ReadSocket` (pkg/http) treats a read that meets the handler's deadline as that stated end: it sends the client a close with code 1001 and logs nothing, where it logged an Error line that any client could cause by waiting.
6. **E1 counts no total of 21.** The design's E1 says "21 of them". Reason: both sizes share one in-memory store; the review's test notes say so four times, and handed the ruling to this plan.
7. **K19, K21 and the fixture's script tests run under one preset where they start a process or a server,** and stand under `kit/src/` and `kit/fixture/src/`. The design says K tests run under both presets unless a line names one. Reason: as the kit was built, jest reads `src/` alone, and a second run of a Node-only test proves nothing more; K19's own cases do run under both.
8. **The second wave of each route is printed and not held to the budget.** One of the review's test notes asks for a limit. Reason: SCL-7's ruling defines the budget as the first load's.
9. **`ScreenError` reloads the page on the web for an error of the loader's** (Task 7, Step 5; `kit/src/screens/ScreenError.tsx`, `loader.web.ts`, `loader.native.ts`), a change to a §1 screen that Delivery does not list under §2. Reason: UX-11, handed to this plan, to be decided by what the export does. E3's build found that the loader keeps the failure, so "Try again" never opened a route whose script had been gone; any other error still calls `retry`, and the phone is unchanged.
10. **The `auth` sections of config.yml and .basetobase/ci/local.yml hold `app_redirect_uri` already,** and the struct gets no field for it here. The design's Config keys row says the key joins in §4; §1 put all nine keys in both files, as **The server's entries**, Does 3, asks. Nothing in this part changes either file.
11. **CLAUDE.md's Commands, §1's layout and §9 of docs/BEST_PRACTICES.md change too,** which the design's table does not list. Reason: each names what a developer runs or where code lives, and would be wrong without the fixture and §10.
12. **kit/src/client/CLAUDE.md is 74 lines,** where **The guides**, Bounds, says each new file is at most a screenful. The file is §1's and is as `origin/main` has it; this part leaves it so. Reason: three of its sections are written nowhere else: that the phone's code is sent twice at most, that a write on a phone that is signed out is refused unsent, and the wait for the phone's clearing when a session ends. Cutting the guide to a screenful would take them out of the one place a reader of the client opens first.
13. **`auth.web.ts` keeps who the page was last signed in as** (`kit/src/client/auth.web.ts`, with K7 cases in `auth.web.test.ts` and a case in `AppRoot.web.test.tsx`), a fix to §1's client that Delivery does not list under §2. Reason: the design's **Sign-in on the web**, step 2, says "When the page has already been signed in as another `subject`, that is **Another person's sign-in**". §1 compared with the subject the page held, which an expired session or a sign-out forgets, so a second person who signed in after the first one's session expired stayed on the first person's page and address. The whole-branch review of this part found it. The same person still returns to the same screen.
