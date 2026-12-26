# App Sessions and Web App Serving Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An app that lists `app.WebApp(dist)` in `main.go`'s routes serves its Expo web export from the API's origin and signs people in to it with a server-side session behind a first-party cookie, with sign-out, sign-out everywhere and one sign-in shared with its pages. An app without the entry behaves exactly as today.

**Architecture:**
- `pkg/postgres` gains two methods, `Update` and `DeleteReturning`, and a test package, `postgrestest`, that hands each test a database of its own. CI runs Postgres and refuses a skip.
- `pkg/auth` gains the `auth_sessions` table (`auth.Session`), a third constructor parameter (`postgres.Service`), `SessionMiddleware()` (bearer token or session cookie) and `EnableWebSessions()`, which turns web sessions on and returns four handlers. The web callback reads a second flow-cookie version (the web app's own sign-in) and starts sessions. `BeginWebSignIn` uses a live session in place of Google.
- `pkg/webapp` (new) loads the export into memory at startup and serves it with a content security policy.
- `app.WebApp` in `app/router.go` mounts the `/auth/` routes and makes the web app the router's not-found handler. `Handler()` picks the auth layer per request and lets web app requests past the timeout buffer.
- `authtest.NewWorkOS` is a faithful fake of the two WorkOS calls, with a small `main` for the client design's browser tests.

**Tech Stack:** Go 1.25; gorm v1.31.2 with `gorm.io/driver/postgres` v1.6.0; gorilla/mux v1.8.1; `golang.org/x/net/html` v0.57.0 (already in the build, moves to a direct requirement); Postgres 16 on localhost:5434 for tests; staticcheck 2026.1.

**Spec:** `docs/superpowers/specs/2026-12-25-app-sessions-design.md` §1

## Global Constraints

**The design is binding.** Read the sections each task names; bold names in this plan (**Caller resolution**, **Start a session**) are the design's element headings. Where this plan differs, the point is listed under "Plan rulings" or "Departures from the design".

**Scope.** Delivery's §1 only. No `auth_handoffs`, no `auth.Handoff`, no `/auth/app/` route, no `app.AppSignIn`, no `auth_app_redirect_uri`, no `sgs1_` token path, and no word about any of them in a guide. Only one phone-kind thing runs here: S15's case on an inserted row of kind `app`.

**Branch and files**
- Work in `/home/user/sga-sessions-s1` on `claude/sleepy-babbage-yagb39-app-sessions-s1`. Tasks never push and open no PR; the controlling session does, in Task 13.
- No file under `docs/superpowers/specs/` and no plan already on main changes. `main.go`, `config.yml` and `api/v1/openapi.yml` do not change.
- One commit per task, with the message the task gives, ending in exactly these two lines:
  - `Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>`
  - `Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm`

**Code**
- Receivers are named `this`. Read the `CLAUDE.md` of each directory you touch. gorm is imported only under `pkg/postgres`; `pkg/auth/session.go` carries gorm struct tags and imports nothing of gorm.
- This plan gives signatures, rules and tests, not the bodies they determine. Write the smallest body that passes.
- Every problem is written with `apierror`, with the fixed detail given here, never built from input.
- No log line holds a session id, code, verifier, state, subject or email. A Postgres error is logged as `"error", err.Error()`, which since #52 is `postgres: <kind>`.
- Bind a hash as `hash[:]`: gorm expands a `[32]byte` array into 32 values and binds a `[]byte` as one.

**Fixed values** (the design's **Lifetimes**, web column; do not add unused app constants)

| Constant (pkg/auth) | Value |
|---|---|
| `webIdle` | 7 × 24 h |
| `webAbsolute` | 30 × 24 h (cookie `Max-Age` 2592000) |
| `touchInterval`, `sweepInterval` | 1 h each |
| `sessionCap` | 20 |
| `maxSessionCalls` | 32 |
| `maxSubject` / `maxEmail` / `maxReturn` | 255 / 320 / 512 bytes |

**Tests**
- Postgres 16 listens on localhost:5434 (user `postgres`, password `password`, database `simplegoapp_test`). Docker is not available here. Set `REQUIRE_POSTGRES=1` on every run, so a test that cannot reach it fails.
- One database per test function (`postgrestest.New`), shared by its subtests under different subjects.
- Test clocks start at a whole second, UTC: Postgres keeps microseconds, Go nanoseconds, and the boundary cases compare exactly.
- "Postgres stopped" is `postgrestest.Hooked` returning an error for every call. Never stop the shared server.
- No test calls WorkOS. No test is skipped, disabled or weakened. An existing test changes only where a signature did.
- While working run the touched packages; the race suite runs once, in Task 13:

```bash
export REQUIRE_POSTGRES=1
go build ./... && go vet ./<pkg>/... && gofmt -l . && go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./<pkg>/... && go test ./<pkg>/... -count=1
```

  Expected at the end of each task: nothing printed by `gofmt` and `staticcheck`, and `ok` for each package.

## Plan rulings

Choices the design leaves to the builder, or that it does not settle. A reviewer may overrule each.

1. **One place decides skip or fail.** `pkg/postgres/internal/testdb` holds the address, the config map and the closed-port rule. `newTestService` cannot import `postgrestest` (an import cycle through `postgres`), and two copies of the rule could drift.
2. **Cleanup runs `DROP DATABASE <name> WITH (FORCE)`.** `postgres.Service` has no `Close`, so its pool still holds connections. Tried on 2026-12-26: the plain `DROP DATABASE` waits 5 s and fails with SQLSTATE 55006; `WITH (FORCE)` leaves no database.
3. **`postgrestest.Hooked` is shared** by `pkg/auth`'s and `app`'s tests: one wrapper that can fail, stall or count a call, in place of a copy in each package.
4. **An email that holds U+0000 is unusable**, like one over 320 bytes. Postgres refuses the byte in a text column (SQLSTATE 22021, tried on 2026-12-26), which would end the sign-in, and **Account email** says an unusable email never does.
5. **`GET /auth/web/start` that fails to make a flow** (random bytes or sealing) answers `303` to `/signin?error=unavailable&return=…`. The design names only the click failure.
6. **A failed start in a version-2 flow logs `auth: session not started`** too, the line the design gives for version 1.
7. **`index.html` is looked for before the walk**, so a `dist` without it never reaches the 32 MiB or 10,000-file panic: outside production it logs and answers `503` (V6), whatever the directory holds.
8. **The web app's headers go on its `404` and `503` too** ("every answer", Does 4); `ETag` only on a file.
9. **`/auth/web/start` runs under the page mark** (`marked`), as the callback does: it needs no caller.

## Review Focus

Ways this can be wrong with most tests green.

1. **An app without the entry changes.** Expected: `Middleware()`, the callback's answers and headers, `BeginWebSignIn` and the router's `404` are byte for byte today's. Tests: S16, R1 (Tasks 8, 11) and every existing test.
2. **A web app request is decided public wrongly.** `isWebApp` must be true only for `GET`/`HEAD`, off the reserved paths, with `m.MatchErr == mux.ErrNotFound`, and only when no other method matches a route. mux's `Match` returns `true` for a miss and for a method mismatch alike, so its boolean alone is wrong; and it reports a mismatch as a miss once a matcher of a later route passes, so one `Match` is not enough. Tests: V4, V8, S22 (Task 10).
3. **The connector accepts a cookie.** The auth slot gives the connector's requests `Middleware()`. Test: S22.
4. **A session id is made, or a cookie read as a session, before the exchange.** Tests: S20, S21 (Task 7).
5. **A session slot is held across `SignedIn`, or leaks on a path.** Tests: S17 in Tasks 5, 6 and 7; each ends by showing 32 free slots.
6. **A touch revives an ended session, or a late delete kills an extended one.** Both statements carry their second condition. Tests: S6, S7.
7. **The walk skips everything.** The root of `fs.WalkDir` is named `.`; the dot rule applies to segments below it. Test: V2.
8. **A guard passes because its path was never reached.** S17, S11's delete-only case and S15 assert call counts on `Hooked` and requests at the fake, not only the status.

---

### Task 1: CI Postgres and `postgrestest` (Q4)

Design: **CI Postgres**.

**Files:**
- Create: `pkg/postgres/internal/testdb/testdb.go`, `pkg/postgres/internal/testdb/testdb_test.go`, `pkg/postgres/postgrestest/postgrestest.go`, `pkg/postgres/postgrestest/hooked.go`, `pkg/postgres/postgrestest/postgrestest_test.go`
- Modify: `pkg/postgres/service_test.go` (`newTestService`, `newTestServiceLogging`), `.github/workflows/ci.yml`, `pkg/postgres/CLAUDE.md` ("Tests")

**Interfaces — produces:**

```go
package testdb // test support shared by pkg/postgres's tests and postgrestest

var Addr = "localhost:5434" // a variable so a test can name a closed port
func Config(database string) map[string]interface{} // the six keys newTestService passes today, less sslmode
func Require(t testing.TB)                           // returns when Addr accepts a connection
func Outcome(run func(t testing.TB)) (skipped, failed bool, message string) // runs run against a recording TB

package postgrestest

func New(t testing.TB, log logger.Logger) postgres.Service

type Call struct {
	Method string // "First", "Insert", "Update", …
	Model  interface{}
	Conds  []interface{}
}

// Hooked passes every call on to the service it wraps, after its hook.
type Hooked struct{ /* postgres.Service embedded; the rest unexported, under a mutex */ }

func Hook(svc postgres.Service) *Hooked
func (this *Hooked) Before(hook func(Call) error) // nil clears; an error is returned in place of the call; the hook may block
func (this *Hooked) Calls(method string) int      // calls that reached the hook; "" counts all
func (this *Hooked) Changed(method string) int64  // added in Task 2: the sum of the counts Update or DeleteReturning returned
func (this *Hooked) Reset()                       // zeroes both
```

**Rules**
- `Require`: port closed → `t.Skip` with today's message (service_test.go:42-43, moved word for word). With `REQUIRE_POSTGRES=1` → `t.Fatal` with `REQUIRE_POSTGRES=1 and ` in front of it.
- `New`: `Require`, then an admin connection to `simplegoapp_test` that creates `sgatest_<16 random hex characters>`, then `postgres.NewService(testdb.Config(name), log)`. It migrates nothing. Cleanup: ruling 2, then the admin connection closes. The admin connection may use gorm: the package is under `pkg/postgres`.
- `Hooked` hooks every method but `RunMigrations`. The hook runs outside the mutex, so blocked calls do not block each other.
- `newTestService` and `newTestServiceLogging` take `testing.TB` and call `testdb.Require`.

- [ ] **Step 1: Write the failing tests.**
  - `TestQ4Require` (testdb): with `Addr` set to a port just closed (listen on `127.0.0.1:0`, take the address, close) and restored in `t.Cleanup`: `REQUIRE_POSTGRES=""` gives skipped with a message holding `postgres not running on :5434; start with: docker run -d --rm --name simplegoapp-test-pg`; `REQUIRE_POSTGRES="1"` gives failed, not skipped; with the real address neither, under either value.
  - `TestQ4NewTestService` (pkg/postgres) and `TestQ4New` (postgrestest): the same two closed-port outcomes through `newTestService` and `New`, by `testdb.Outcome`.
  - `TestNewIsolatedAndDropped`: inside a subtest call `New` twice, migrate a one-column model in both, insert into the first, find none in the second, and hold a pooled connection in each; after the subtest, `SELECT count(*) FROM pg_database WHERE datname IN (<both names>)` is 0. Read each name in the subtest with `Find` on a model of `pg_stat_activity` (`datname`) under `postgres.SQL("pid = pg_backend_pid()")`.
  - `TestHooked`: a hook's error is returned and the row is not written; a nil hook passes on; `Calls("Insert")` and `Calls("")` count, and `Changed("Update")` sums what `Update` returned (from Task 2, which adds the methods and this case); two blocked calls block together and both return on release.
- [ ] **Step 2: Run them.** `go test ./pkg/postgres/... -run 'Q4|Isolated|Hooked' -count=1`. Expected: build failure, `undefined: testdb.Require`.
- [ ] **Step 3: Implement** the two packages and move `newTestService` onto `Require`.
- [ ] **Step 4: Edit `ci.yml`.** In `verify`, under `runs-on`:

```yaml
    services:
      postgres:
        image: postgres:16-alpine
        env:
          POSTGRES_PASSWORD: password
          POSTGRES_DB: simplegoapp_test
        ports: ['5434:5432']
        options: >-
          --health-cmd "pg_isready -U postgres"
          --health-interval 2s
          --health-timeout 5s
          --health-retries 30
```

  and on the test step:

```yaml
      - run: go test ./... -count=1 -race
        env:
          REQUIRE_POSTGRES: '1'
```

- [ ] **Step 5: Guide.** `pkg/postgres/CLAUDE.md`, "Tests": they skip when :5434 is closed and fail under `REQUIRE_POSTGRES=1`, which CI sets; a package outside `pkg/postgres` uses `postgrestest.New(t, log)` for a database of its own and `postgrestest.Hook` to fail or stall a call; both are for tests only.
- [ ] **Step 6: Run** the package checks, then `psql postgres://postgres:password@localhost:5434/simplegoapp_test -Atc "SELECT count(*) FROM pg_database WHERE datname LIKE 'sgatest\_%'"`. Expected: `ok`, then `0`.
- [ ] **Step 7: Commit** `postgres: a database per test, and CI refuses a skipped one`.

---

### Task 2: `Update` and `DeleteReturning` (Q1, Q2)

Design: **`postgres.Service` additions**.

**Files:** Modify `pkg/postgres/service.go`, `pkg/postgres/postgrestest/hooked.go` and its test (both methods hooked, `Changed`), `pkg/postgres/CLAUDE.md` ("Contracts", "Logging"). Create `pkg/postgres/rows_test.go`.

**Interfaces — produces, on `Service`:**

```go
// Update sets columns of the rows conds match and returns how many changed.
Update(model interface{}, values map[string]interface{}, conds ...interface{}) (int64, error)
// DeleteReturning deletes the rows conds match, fills rows, a pointer to an
// empty slice, with them, and returns how many there were.
DeleteReturning(rows interface{}, conds ...interface{}) (int64, error)
```

**Rules**
- `checkConds(model, conds)` first; then one statement through `run`, whose callback leaves the count of gorm's result behind. Every error leaves through `wrap`.
- gorm's `Where` takes `(query, args...)`, so pass `conds[0], conds[1:]...`, and add no `Where` when `conds` is empty: gorm's own `WHERE conditions required` must be the answer, not an index panic.
- `Update`: `Model(model)` with a zero model; a model with its key set would add a condition. `DeleteReturning`: `Clauses(clause.Returning{})`.

- [ ] **Step 1: Write the failing tests.** Models are Task 1's `testRecord` and the fakes of errors_test.go / querylog_test.go.

| Test | Case | Expected |
|---|---|---|
| `TestQ1Update` | `{"count": 5}` where `name = ? AND count = ?` | 1, the row's `Count` is 5 |
| | the same call again | 0, nil |
| | 16 goroutines, same condition | the counts sum to 1, no error |
| | empty map with a condition | 0, nil, row unchanged |
| | no condition | an error, `errors.Is(err, gorm.ErrMissingWhereClause)`, every row unchanged |
| | lone string `"count > 0"` | `ErrStringCondition`, nothing logged, no statement |
| | a statement that fails (an unknown column) | an error reading `postgres: SQLSTATE 42703`; one `postgres query failed` line, no `postgres call failed` |
| | `downService` (closed port) | an error reading `postgres: *pgconn.ConnectError`; exactly one `postgres call failed` line (`assertCallFailed`) |
| `TestQ2DeleteReturning` | one row matches | 1; the slice holds the whole deleted row; the row is gone |
| | the same call again, fresh slice | 0, empty slice |
| | 16 goroutines | one gets 1 row, the others 0 |
| | no condition; lone string; failing statement; closed port | as `Update`'s four |

- [ ] **Step 2: Run** `go test ./pkg/postgres -run 'TestQ[12]' -count=1`. Expected: `svc.Update undefined`.
- [ ] **Step 3: Implement** the two methods and add them to the interface.
- [ ] **Step 4: Run** the package checks and `go build ./... && go vet ./...` (the embedded fakes compile unchanged).
- [ ] **Step 5: Guide.** "Contracts" gains both methods: a zero model for `Update`, an empty slice for `DeleteReturning`, both refuse a call with no condition, and `Update` never inserts, where `Upsert` would. "Logging"'s list of default-transaction begins gains both.
- [ ] **Step 6: Commit** `postgres: Update and DeleteReturning`.

---

### Task 3: The fake WorkOS (F1)

Design: **The fake WorkOS**.

**Files:** Create `pkg/auth/authtest/workos.go`, `pkg/auth/authtest/workos_test.go`, `pkg/auth/authtest/fakeworkos/main.go`, `pkg/auth/authtest/fakeworkos/main_test.go`. Modify `pkg/auth/authtest/CLAUDE.md`.

**Interfaces — produces:**

```go
func NewWorkOS(clientID string) *WorkOS
func (this *WorkOS) SetUser(id, email string)
func (this *WorkOS) ServeHTTP(w http.ResponseWriter, r *http.Request)

// package main (fakeworkos)
func handler(workos *authtest.WorkOS) http.Handler // the fake plus POST /_fake/user
```

**Rules**
- The user is `user_01TEST`, `user_01TEST@example.test` until `SetUser`.
- `GET /user_management/authorize`: `302` to `redirect_uri` with a fresh random `code` and the given `state`, its other query kept; remembers the code, its `code_challenge` and the time.
- `POST /user_management/authenticate`: JSON of at most 64 KiB; `200` `{"user":{"id":…,"email":…}}` when `client_id` matches, `client_secret` is not empty, the code is known, unused and under 10 minutes old, and S256 of `code_verifier` equals the challenge. A code is spent by its first use. Every failed check on either route is `400`; never a `5xx`. Codes over 10 minutes old are dropped at the next request.
- `main`: flags `-addr` (default `:9100`) and `-client-id` (default `client_test`); `POST /_fake/user` with `{"id","email"}` calls `SetUser` and answers `204`, a bad body `400`.

- [ ] **Step 1: Write the failing tests.**
  - `TestF1Exchange`: the good flow answers the default user; after `SetUser("user_02", "b@example.test")` the next flow answers that user.
  - `TestF1Refusals`: each `400`: wrong client id (both routes), missing secret, unknown code, used code, wrong verifier, no `redirect_uri`, no `code_challenge`, a body that is not JSON, a body of 64 KiB + 1.
  - `TestF1FakeUser` (fakeworkos): `POST /_fake/user` changes the answer of a flow through `handler`; `GET /_fake/user` and a non-JSON body do not.
- [ ] **Step 2: Run** `go test ./pkg/auth/authtest/... -run TestF1 -count=1`. Expected: `undefined: NewWorkOS`.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Guide.** `authtest/CLAUDE.md` describes both fakes: the issuer (as now), and `NewWorkOS` with its `main` (`go run ./pkg/auth/authtest/fakeworkos -addr :9100 -client-id client_test`), and that a case needing a scripted `4xx`, `5xx`, stall or malformed answer uses `pkg/auth`'s or `app`'s own `fakeWorkOS`.
- [ ] **Step 5: Run** the package checks. **Step 6: Commit** `authtest: a fake WorkOS for sign-in flows`.

---

### Task 4: `auth.Session` and starting a session (Q3, S13, S18's sweep)

Design: "Data model and migrations", **The session limit**, **Start a session**, **Sweep**, and the first row of "Fit with existing features".

**Files:**
- Create: `pkg/auth/session.go` (model, constants, limit, start, sweep), `pkg/auth/session_start_test.go`, `pkg/auth/session_helpers_test.go`
- Modify: `pkg/auth/service.go` (`NewService`), and its callers, which pass `nil`: pkg/auth's `config_test.go` (five), `webconfig_test.go`, `helpers_test.go`, `web_helpers_test.go`, `webcallback_test.go`, `websignin_test.go`; `app/signin_test.go`, `app/dispatch_test.go`, `pkg/mcp/helpers_test.go`, `pkg/mcp/mcptest/heap.go`

**Interfaces — produces:**

```go
func NewService(config map[string]interface{}, logger logger.Logger, db postgres.Service) Service

type Session struct { /* the design's struct, tags copied exactly */ }
func (Session) TableName() string // "auth_sessions"

type sessionLimit struct{ mu sync.Mutex; held int }
func (this *sessionLimit) take() (release func(), ok bool) // never waits; a second release does nothing

func (this *service) startSession(db postgres.Service, subject, email, kind string) (id []byte, row Session, err error)

// session_helpers_test.go
func newSessionService(t *testing.T, workos string) (*service, *recordingLogger, *testClock, *postgrestest.Hooked)
func sessionRows(t *testing.T, db postgres.Service, subject string) []Session
```

`service` gains `db postgres.Service`, `slots *sessionLimit` and the last sweep time under its own mutex. `newSessionService` is `newWebService` over `postgrestest.New` with the same recording logger, `&Session{}` migrated, and the clock at a whole second, UTC.

**Rules**
- `startSession` takes one slot for all its statements. No slot: logs `auth: session limit full`, returns an error. A `subject` outside 1-255 bytes returns an error before any call. The id is 32 bytes from `this.rand`; `IDHash` is its SHA-256.
- `kind` is `web` in §1; `ExpiresAt` = now + `webIdle`.
- Then the trim, exactly: `Delete(&Session{}, "subject = ? AND id_hash NOT IN (SELECT id_hash FROM auth_sessions WHERE subject = ? ORDER BY last_seen_at DESC, id_hash LIMIT ?)", subject, subject, sessionCap)`; an error logs `auth: session trim failed`.
- Then the sweep when now − last sweep ≥ `sweepInterval`: it records now, then `Delete(&Session{}, "expires_at <= ?", now)`; an error logs `auth: sweep failed`. The last sweep time starts at zero, so the first start sweeps. Neither error fails the start; nothing is retried; no goroutine.

- [ ] **Step 1: Write the failing tests.**

| Test | Asserts |
|---|---|
| `TestQ3SessionTable` | after `RunMigrations(&Session{})` on an empty database, `information_schema.columns` lists `id_hash bytea`, `subject varchar(255)`, `kind varchar(8)`, `email varchar(320)` and `created_at`, `last_seen_at`, `expires_at` as `timestamp with time zone`, all `NOT NULL`; `pg_indexes` lists exactly `auth_sessions_pkey (id_hash)`, `auth_sessions_subject_seen (subject, last_seen_at)`, `idx_auth_sessions_expires_at (expires_at)`; a second run leaves both lists equal. Read the catalog with `Find` into models whose `TableName` is `information_schema.columns` and `pg_indexes` |
| `TestStartSession` | the returned id is 32 bytes; the one row holds its SHA-256, `web`, subject, email, `CreatedAt` = `LastSeenAt` = now, `ExpiresAt` = now + 7 days; a subject of 0 or 256 bytes errors with `Calls("")` 0; 255 bytes starts |
| `TestStartSessionFails` | insert failing: an error and no row; 32 slots held: an error, no call, one `auth: session limit full` line |
| `TestS13SessionCap` | the clock moves 1 s per start: the 20th leaves 20 rows, the 21st leaves 20 without the oldest `last_seen_at`; another subject's rows stay; from 20 rows, 16 concurrent starts leave **exactly** 20; with the trim failing (`Hooked`, matched on `"subject = ? AND id_hash NOT IN"`) the start succeeds and logs `auth: session trim failed` |
| `TestS18Sweep` | with two expired and one live row of other subjects: the first start deletes the expired two and keeps the live one; a second start 59 minutes later runs no `"expires_at <= ?"` delete; one an hour after the first does; a failing sweep logs `auth: sweep failed`, the start succeeds, and the next due start sweeps |
| `TestSessionLimit` | 32 `take`s succeed, the 33rd does not; a release frees one; a second release frees none |

- [ ] **Step 2: Run** `go test ./pkg/auth -run 'TestQ3|TestS1[38]|TestStartSession|TestSessionLimit' -count=1`. Expected: build failure, `undefined: Session`.
- [ ] **Step 3: Implement**, and pass `nil` at the fourteen direct callers. An app's service slice needs no change: the resolver fills the parameter by type.
- [ ] **Step 4: Run** the checks for `./pkg/auth/... ./app/... ./pkg/mcp/...`. Every existing test passes unchanged but for the argument (S16's last clause).
- [ ] **Step 5: Commit** `auth: the auth_sessions table and starting a session`.

---

### Task 5: `SessionMiddleware`, `EnableWebSessions` and `GET /auth/session` (S5-S10, S17's lookups)

Design: **Caller resolution**, **`EnableWebSessions`**, **The session cookie**, **`GET /auth/session`**.

**Files:** Create `pkg/auth/sessionmiddleware.go`, `pkg/auth/sessionroutes.go`, `pkg/auth/session_middleware_test.go`. Modify `pkg/auth/service.go`, `pkg/auth/middleware.go` (share the bearer steps, answers unchanged), `pkg/auth/session_helpers_test.go`.

**Interfaces — produces:**

```go
// on Service
SessionMiddleware() pkghttp.Middleware
EnableWebSessions() WebRoutes

type WebRoutes struct{ Start, Session, SignOut, SignOutAll http.Handler }

const sessionCookieName = "__Host-session"

// sessionCaller is what a request resolved by a session carries beside its Identity.
type sessionCaller struct {
	hash        []byte
	kind, email string
}
func sessionFrom(ctx context.Context) (sessionCaller, bool)

var errSessionRefused, errSessionBusy, errSessionUnavailable error
// lookup runs the lookup's steps 1 to 5 under one slot, for a value of kind.
func (this *service) lookup(value, kind string, requestID any) (Session, error)
func setSessionCookie(w http.ResponseWriter, id []byte)
func clearSessionCookie(w http.ResponseWriter)
```

This task fills `WebRoutes.Session`; Task 6 fills the sign-outs, Task 7 `Start`. `EnableWebSessions` panics with `auth: sessions need postgres` on a nil `db`.

**Rules** (the design's steps, in order)
- A path in `PublicPaths()` goes on untouched, with no header added. Otherwise `Cache-Control: no-store` is set before anything else.
- `Authorization` present, even empty: `Middleware()`'s bearer steps and answers. No cookie is read.
- Else, web sessions on and exactly one `__Host-session` cookie (`r.CookiesNamed`): `Sec-Fetch-Site` must be `same-origin`, whatever the method; else `403` `cross-site request refused`, cookie kept, no query. Then the lookup.
- Else today's `401` `authentication required`.
- Lookup: 43 characters that decode as unpadded base64url to 32 bytes; a slot; `First(&row, "id_hash = ?", hash)`; kind; expiry (`now >= ExpiresAt`) with `Delete(&Session{}, "id_hash = ? AND expires_at <= ?", hash, now)`, its error logged as `auth: expired session not deleted`; the touch, exactly `Update(&Session{}, {"last_seen_at": now, "expires_at": <the earlier of CreatedAt + webAbsolute and now + webIdle>}, "id_hash = ? AND last_seen_at <= ?", hash, now − touchInterval)`, 0 rows ignored, an error logged as `auth: session touch failed`. The slot is held to the last statement and released before the handler runs.

| Outcome | Answer |
|---|---|
| refused (shape, no row, other kind, expired) | `401` `invalid token` with today's `Bearer error="invalid_token", …` challenge; the cookie cleared |
| no slot | `503` `sign-in check busy`; logs `auth: session limit full` |
| another `First` error | `503` `sign-in check unavailable`; logs `auth: session lookup failed`; cookie kept |

- Cookie: `__Host-session=<43 characters>; Path=/; Max-Age=2592000; HttpOnly; Secure; SameSite=Strict`; cleared with the same attributes, an empty value and `Max-Age=0`.
- `Session`: `200`, `Content-Type: application/json`, body `{"subject":"…","email":"…"}`, email `""` for a connector-token caller. Every `/auth/` handler sets `Cache-Control: no-store` first.

**The bed** (session_helpers_test.go), used by Tasks 5-8:

```go
type sessionBed struct {
	svc   *service
	log   *recordingLogger
	clock *testClock
	db    *postgrestest.Hooked
	iss   *authtest.Issuer
	h     http.Handler // SessionMiddleware around the routes, and /guarded, which answers 200 and the caller's subject
}
func newSessionBed(t *testing.T) *sessionBed
func (this *sessionBed) signIn(t *testing.T, subject, email string) string // startSession; the cookie's value
func (this *sessionBed) send(t *testing.T, r *http.Request) *httptest.ResponseRecorder
func (this *sessionBed) secret(value string, carriers ...string) // where value may appear in an answer: "" for nowhere
func sameOrigin(r *http.Request, cookie string) *http.Request
```

`send` is where G1 and G2 run for every case: it keeps each answer, and fails unless each answer but a `504` carries `Cache-Control: no-store`. A `t.Cleanup` then reads every log line and answer: no value given to `secret` (session id raw, base64url and hash hex; subject; email; later the state, verifier, challenge and code) is in a line, and each is in an answer only in its carrier: the id in `Set-Cookie`, the subject and email in `/auth/session`'s body and `/guarded`'s, the state, challenge and code in a `Location`. Give `/guarded`'s subject as a carrier for that path only.

- [ ] **Step 1: Write the failing tests.**

| Test | Cases and assertions |
|---|---|
| `TestS5CookieCaller` | `GET` and `POST /guarded` with `same-origin`: `200`, the subject, `no-store`. Header missing, `none`, `same-site`, `cross-site`: `403` `cross-site request refused`, no `Set-Cookie`, `Calls("")` 0. A cookie of 42 and of 44 characters and a 43-character one with `!`: `401` `invalid token`, cleared, no call. Two cookies: `401` `authentication required`, no call. No cookie: the same `401` with today's challenge |
| `TestS6Expiry` | live at `expires_at` − 1 s; at it `401`, row gone, cookie cleared with the exact string. Touched hourly from the start: live at 30 days − 1 s, `401` at 30 days. Untouched: `401` at 7 days. A hook on `Delete` that first moves the row's `expires_at` on: the answer is `401`, the row is kept. A failing delete: `401` and one `auth: expired session not deleted` line |
| `TestS7Touch` | at 59 min 59 s: `Calls("Update")` 0; at 1 h: one, with `last_seen_at` = now and `expires_at` = now + 7 days; at a session 29 days old, touched daily: `expires_at` = start + 30 days. 16 concurrent requests at 1 h: all `200`, and `Changed("Update")` is 1. A failing `Update`: `200` and one `auth: session touch failed` line |
| `TestS8Authorization` | with a live cookie present: two `Authorization` headers, an empty value, `Bearer a b`, `Basic x`, an 8,193-byte value: today's `401` `authentication required`; `Bearer nonsense`: `401` `invalid token`; none clears the cookie, no call. A valid connector token: `200` with its own subject |
| `TestS9WebIDAsBearer` | a web session's id sent as `Bearer sgs1_<id>`: `401`, no call |
| `TestS10Session` | the exact body and type for a cookie caller; a connector caller gets `"email":""`; no caller `401` |
| `TestS17Lookups` | 32 requests held in `First`; the 33rd: `503` `sign-in check busy`, `Calls("First")` still 32; release one, the next is `200`; afterwards 32 slots are free. One of the 32 carries `Upgrade: websocket` and runs under `pkghttp.TimeoutMW(200ms)`: it gets no `504` past the budget, answers `200` once released, and its slot frees. `First` failing: `503` `sign-in check unavailable`, cookie kept, one `auth: session lookup failed` line. A connector token is served with every slot held and with every call failing |
| `TestS19EnableWithoutPostgres` | `NewService(webConfig, log, nil).EnableWebSessions()` panics with exactly `auth: sessions need postgres` |
| `TestSessionMiddlewarePublic` | `/health` and both metadata paths go on with no caller and no `Cache-Control` added, a cookie on the request unread |
| `TestLeakCheckCatches` | the check itself reports a secret planted in a log line and one in a body outside its carrier, so a green run means something |

- [ ] **Step 2: Run** `go test ./pkg/auth -run 'TestS([5-9]|1[079])|TestSessionMiddleware|TestLeak' -count=1`. Expected: `svc.SessionMiddleware undefined`.
- [ ] **Step 3: Implement.** `Middleware()` keeps its behaviour and header set; only the shared steps move.
- [ ] **Step 4: Run** the checks for `./pkg/auth/... ./app/...`. **Step 5: Commit** `auth: resolve a caller from a session cookie`.

---

### Task 6: Sign-out and sign-out everywhere (S11, S12)

Design: **`POST /auth/signout`** and **`POST /auth/signout-all`**.

**Files:** Modify `pkg/auth/sessionroutes.go`, `pkg/auth/session_helpers_test.go` (mount both). Create `pkg/auth/session_signout_test.go`.

**Interfaces:** `EnableWebSessions` fills `WebRoutes.SignOut` and `WebRoutes.SignOutAll`. Consumes `sessionFrom`, `FromContext`, `slots.take`, `clearSessionCookie`.

**Rules**
- No session on the request (a connector caller): `403` `sign-out needs a session`, no call.
- One slot; `Delete(&Session{}, "id_hash = ?", hash)`, or `Delete(&Session{}, "subject = ?", subject)`. `204`, no body, cookie cleared.
- An error or no slot: `503` `sign-out unavailable`, cookie kept. The body is never read.

- [ ] **Step 1: Write the failing tests.**

| Test | Cases and assertions |
|---|---|
| `TestS11SignOut` | `204`, row gone, cookie cleared; the same cookie then `401`. A connector caller: `403`, no `Delete`. Every call failing: `503`, no `Set-Cookie`. **Only the `Delete` failing: `503` `sign-out unavailable`, no `Set-Cookie`, the row still there; and a repeat with the hook cleared answers `204`** |
| `TestS12SignOutAll` | three sessions of the subject and one of another: `204`, cookie cleared, 0 and 1 rows left. The session delete failing: `503`, cookie kept, all three there; a repeat `204` and none |
| `TestS17SignOutBusy` | with 32 slots taken, each handler called directly with a resolved session caller in its context (through the middleware the lookup would refuse first): `503` `sign-out unavailable`, no `Delete`, no `Set-Cookie`; after a release, `204` |

- [ ] **Step 2: Run** `go test ./pkg/auth -run 'TestS1[127]' -count=1`. Expected: the new tests fail with a nil handler.
- [ ] **Step 3: Implement. Step 4: Run** the package checks. **Step 5: Commit** `auth: sign-out and sign-out everywhere`.

---

### Task 7: The web app's sign-in: start and callback version 2 (S1-S4, S17, S20, S21, S23)

Design: **`GET /auth/web/start`**, **The web callback with web sessions on**, **Account email**.

**Files:** Modify `pkg/auth/webcookie.go`, `pkg/auth/websignin.go`, `pkg/auth/webcallback.go`, `pkg/auth/sessionroutes.go`, `pkg/auth/session_helpers_test.go`. Create `pkg/auth/session_signin_test.go`.

**Interfaces — produces:**

```go
type flow struct {
	expiry          time.Time
	state, verifier [32]byte
	data            string
	web             bool // layout version 2: the web app's own flow
}

// account is who WorkOS says signed in; email is "" unless web sessions are on.
type account struct{ subject, email string }

func (this *service) exchange(ctx context.Context, code, verifier string) (who account, reason FailReason)
func (this *service) beginFlow(w http.ResponseWriter, r *http.Request, data string, web bool) error // websignin.go:60-96, shared
func signInPath(reason, returnPath string) string // "/signin?error=<reason>&return=<url.QueryEscape(returnPath)>"
```

`web`'s zero value is version 1, so a page's cookie stays byte for byte. `openFlow` reads version 2 only with web sessions on; else it is `old version`, as today.

**Rules**
- Start: `no-store`; `return` is the one value of 1-512 bytes that passes `safeReturnPath`, else `/`; `isClick` false → `303` `signInPath("restart", return)` with no cookie; else `beginFlow(…, return, true)`'s `302`. Ruling 5 for its error. It looks up no session.
- Callback with web sessions on: `no-store` before anything else. With them off it writes no such header.
- Version 2: today's steps through the exchange, then `startSession(this.db, subject, email, "web")`, the cookie, `303` to the return path. The app's result is never called.
- Version 2 failures after the state matched: `303` to `signInPath(reason, return)`, flow cookie cleared, no session cookie. `error` → `denied`; an unusable code or a `4xx` → `expired`; the exchange limit, any other exchange failure, **a `user.id` over 255 bytes and a failed session start → `unavailable`** (BLD-7).
- Version 2, state wrong: `303` to `/signin?error=expired`, the flow cookie kept, no exchange.
- With no result, a flow cookie that cannot be opened: cleared, `303` to `/signin?error=expired`. With a result: today's `Failed(expired, "")`.
- Email: with web sessions on, `user.email` decoded apart from `user.id` (a `json.RawMessage`), kept when a JSON string of 1-320 bytes without U+0000; else `""`, logged as `auth: sign-in answer has no usable email`. With them off it is not looked at.
- Every path still leaves through `ServeHTTP`'s one ending.

The bed gains `workos *authtest.WorkOS` behind a counting `httptest` server, `scripted *fakeWorkOS` for beds that need it, `click(t, returnQuery) *httptest.ResponseRecorder`, and `signInThrough(t, returnPath) *httptest.ResponseRecorder` (start, authorize, callback). Each registers the flow's secrets with `secret`.

- [ ] **Step 1: Write the failing tests.**

| Test | Cases and assertions |
|---|---|
| `TestS1Start` | `?return=/trips/1`: `302` to `<base>/user_management/authorize` with `provider=GoogleOAuth`, `redirect_uri` `https://a.example/auth/web/callback`, `code_challenge_method=S256`, a 43-character challenge and state, `Referrer-Policy: no-referrer`; the opened `__Host-signin` has version byte 2 and data `/trips/1`. **A 512-byte safe `return` is kept.** Missing, repeated, 513 bytes, `//evil.example`, `https://evil.example/`: data `/`. A live session cookie on the request is not looked up |
| `TestS2StartNeedsAClick` | each of the four headers missing, and each wrong: `303` to `/signin?error=restart&return=%2Ftrips%2F1`, no `Set-Cookie` |
| `TestS3SignIn` | through the fake: `303` to `/trips/1`; `Set-Cookie` exactly the design's string with a 43-character value; one row whose `IDHash` is the value's SHA-256, kind `web`, subject and email; the `resultRecorder` has no call; the cookie then reaches `/guarded` |
| `TestS4Failures` | each `303`, no session cookie, no row, `return=%2Ftrips%2F1`: WorkOS `error=access_denied` → `denied`; no code → `expired`; scripted `400` → `expired`; scripted `500`, exchange limit full, Postgres stopped, session limit full, a 256-byte `user.id` → `unavailable` |
| `TestS4State` | `state` missing, repeated, 42 characters, another flow's: exactly `/signin?error=expired`, no `Set-Cookie`, no request at the double; the real return afterwards still signs in |
| `TestS4Cookie` | expired, altered and missing flow cookie: without a result `/signin?error=expired`, cookie cleared; with one, `Failed(expired, "")` once and its path |
| `TestS4Stall` | `Insert` blocked, the callback under `pkghttp.Buffered(300*time.Millisecond, nil)`: `504` `request timed out`, no `Set-Cookie`; release in cleanup |
| `TestS4Account` | a 255-byte `user.id` signs in. `user.email` a number, `null`, missing, 321 bytes, or holding `\u0000`: signs in with `email` `""` and one `auth: sign-in answer has no usable email` line; 320 bytes is kept |
| `TestS17CallbackBusy` | 32 slots held: `unavailable`, no `Insert`, one `auth: session limit full` line |
| `TestS20NewID` | a callback carrying `__Host-session=<43 characters>`: the new id differs, `Calls("First")` 0 |
| `TestS21Replay` | the same cookie, state and code again: `/signin?error=expired&return=…`, one row in all |
| `TestS23WorkOSDown` | the fake closed: a live session is served; a new sign-in ends `unavailable` |

- [ ] **Step 2: Run** `go test ./pkg/auth -run 'TestS([1-4]|17|2[013])' -count=1`. Expected: failures on `Start` being nil.
- [ ] **Step 3: Implement.** A nil result is handled for version 2 and an unopenable cookie here; version 1 without a result is Task 8.
- [ ] **Step 4: Run** the package checks; every `TestW…` passes unchanged. **Step 5: Commit** `auth: the web app's sign-in starts a session`.

---

### Task 8: Shared sign-in, version 1, and pkg/auth's guide (S14-S16, S19's `ErrWebSignInOff`)

Design: **Shared sign-in**, **The web callback with web sessions on** (version 1), **The rule lines** 5, "Failure and rollback".

**Files:** Modify `pkg/auth/webcallback.go`, `pkg/auth/websignin.go`, `pkg/auth/service.go` (doc comments), `pkg/auth/CLAUDE.md`. Create `pkg/auth/session_shared_test.go`.

**Interfaces — produces:** `service` gains the record `WebCallback` writes, the `*callback` it returns (nil until then), replaced by each call. `callbackRun`'s `signedIn`, `failed` and the `303` ending are reached from `BeginWebSignIn` too:

```go
// finish writes the 303 to path, or to / when path is unsafe.
func (this callbackRun) finish(w http.ResponseWriter, path string)
```

**Rules**
- `BeginWebSignIn`, web sessions on: no result recorded → `ErrWebSignInOff` first, nothing written. Then today's three refusals. Then exactly one `__Host-session` cookie → `lookup(value, "web", …)`; on success the callback's `signedIn`, else `failed(FailUnavailable, data)`, then `finish`, measured from `BeginWebSignIn`'s start; no flow cookie, no WorkOS call. Any other lookup outcome → Google, as today, no cookie cleared.
- `finish` is the only place either path writes `Location`; it logs `auth: web sign-in returned an unsafe path`.
- Version 1 with a result, web sessions on: after `SignedIn` succeeds, `startSession` and the cookie. A failed start logs `auth: session not started` and still answers `SignedIn`'s path, no cookie. `SignedIn` failing starts none.
- Version 1 that opens, no result: before the state is compared, flow cookie cleared, `303` to `/signin?error=expired`, no exchange.
- Comments reworded, in `websignin.go:14`, `service.go:48-52` and the guide: `auth_client_id` is not set, or web sessions are on and the app has no `app.WebSignIn` result.

- [ ] **Step 1: Write the failing tests.**

| Test | Cases and assertions |
|---|---|
| `TestS14PageSignIn` | `SignedIn` is called once, then `303` to its path with the session cookie and one row (the hook on `Insert` sees the recorder's call already made); a failing `SignedIn`: `Failed(unavailable, data)`, no row, no cookie; `Insert` failing: `SignedIn`'s path, no cookie, one `auth: session not started` line |
| `TestS4VersionOneWithoutResult` | a version-1 cookie that opens, `WebCallback(nil, …)`: `/signin?error=expired`, flow cookie cleared, no request at the double, no line holding `panicked`; the same with a wrong `state` |
| `TestS15Shared` | live session: `SignedIn(subject, data)` once, `303` to its path, `Referrer-Policy: no-referrer`, no `__Host-signin`, no request at the fake |
| `TestS15Failures` | `SignedIn` returning an error, panicking, and outliving its deadline (test deadlines): `Failed(unavailable, data)` once, its path, no request at the fake; a panicking `Failed`: `/` |
| `TestS15UnsafePath` | `SignedIn` returning `https://evil.example/`, `//evil.example`, `/\evil`, and `Failed` returning `//evil.example`: `Location: /` and the log line |
| `TestS15Google` | an expired session, an unknown id, **an inserted row of kind `app`**, a malformed cookie, two cookies, Postgres stopped, the session limit full, and after `POST /auth/signout`: `302` to authorize with a version-1 flow cookie, no `SignedIn` call |
| `TestS16Off` | a service on which `EnableWebSessions` was never called: a well-formed session cookie and a `Bearer sgs1_…` through `Middleware()` get today's `401`s; a version-2 flow cookie (sealed by a service sharing its secret) ends `Failed(expired, "")` with `old version` logged; an answer whose `user.email` is a number signs in with no email line and no `Cache-Control` on the callback's answer; `BeginWebSignIn` with a session cookie goes to Google whether or not `WebCallback` ran |
| `TestS19BeginOff` | web sessions on, `WebCallback` not run, and run with nil: `ErrWebSignInOff`, no header and no byte written, also for data over 1,024 bytes; `WebSignInOn()` true |

- [ ] **Step 2: Run** `go test ./pkg/auth -run 'TestS(4V|1[4569])' -count=1`. Expected: FAIL; `TestS4VersionOneWithoutResult` shows today's nil-result panic line.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Rewrite the guide.** `pkg/auth/CLAUDE.md`:
  - `:3`'s summary and `:151`'s "keeps no session": without `app.WebApp` it keeps none; with it, one row per session.
  - A "Web sessions" section: the caller steps and their answers, the cookie, the four routes, lifetimes, the cap and trim, the sweep inside a sign-in and why no timer, the 32-slot limit, the log lines, the test seams (`postgrestest.Hooked`, the bed's leak check).
  - The flow cookie's version 2, `ErrWebSignInOff`'s two causes (`:209-210`), and shared sign-in: a page's `BeginWebSignIn` can end in `SignedIn` or `Failed` inside its own request.
  - The websocket rule: a handler that upgrades a session caller's request closes the socket within one hour of the handshake; an app whose socket must end at sign-out brings a design.
  - Operations: a restore from a backup brings back ended sessions, so `TRUNCATE auth_sessions` after it; an app that drops `app.WebApp` for good runs `DROP TABLE auth_sessions`, and one that then has neither `app.WebApp` nor `app.WebSignIn` also clears `auth_client_id`, or startup stops; a lookup calls nothing outside, so removing or blocking an account at WorkOS leaves its sessions live until sign-out or 30 days, and the operator ends them with `DELETE FROM auth_sessions WHERE subject = '<user id>'` (SEC-12).
- [ ] **Step 5: Run** the package checks. **Step 6: Commit** `auth: one sign-in across pages and the web app`.

---

### Task 9: `pkg/webapp` (V1, V2, V3, V6, V7, V8 at the package)

Design: **`app.WebApp`**, Does 1-5 and Fails.

**Files:** Create `pkg/webapp/webapp.go`, `pkg/webapp/webapp_test.go`, `pkg/webapp/CLAUDE.md`. Modify `go.mod` (`golang.org/x/net v0.57.0` moves to the direct block; no other line changes, `go.sum` unchanged).

**Interfaces — produces:**

```go
func New(dist fs.FS, production bool, log logger.Logger) http.Handler
```

**Rules**
- `index.html` first (ruling 7): a regular file among the root's entries. A symlink of that name is not one. Missing: production panics `app.WebApp: index.html missing from the web export`; elsewhere logs `app.WebApp: no web export` once and answers every request `503` `web app not built`.
- Then `fs.WalkDir`: regular files only, nothing under a segment that starts with `.` (the root's own name is `.`; do not skip it). The size is checked from `Info()` before a file is read. Over 33,554,432 bytes: panic `app.WebApp: the web export is over 32 MiB`. Over 10,000 files: `app.WebApp: the web export is over 10,000 files`. Skipped files count toward neither.
- Logs `app.WebApp: web export loaded` once with `files` and `bytes`.
- Request: the path without its leading `/` names a kept file → it; else a last segment holding `.` → `404` `no such route`; else `index.html`, `200`. `http.ServeContent` over the kept bytes, zero modtime.
- Headers on every answer (ruling 8): the design's policy string exactly, with `'sha256-<base64>'` per `<script>` of `index.html` with no `src`, in document order, after `script-src 'self'`; `X-Content-Type-Options: nosniff`; `Referrer-Policy: no-referrer`; `Cache-Control: no-cache`. A file adds `ETag`: `"` + the first 32 hex characters of its SHA-256 + `"`.
- Types from the design's table (Does 5), by lower-cased extension; else `application/octet-stream`.

- [ ] **Step 1: Write the failing tests.** The fixture `index.html` holds two inline scripts and one with `src`.

| Test | Cases and assertions |
|---|---|
| `TestV1Headers` | on `/`, `/app.js` and `/trips/42`: the four headers, the whole policy string with the two hashes computed in the test, and `ETag`; `If-None-Match` with it: `304`, no body; `/missing.js` carries the four headers and no `ETag` |
| `TestV2Types` | one file per extension of the table: its bytes and type; `.xyz` and no extension: `application/octet-stream`; `HEAD`: headers, `Content-Length`, no body |
| `TestV3Fallback` | `/`, `/trips/42`, `/signin`, and a directory's own path: `index.html`, `200`; `/missing.js`: the `404` problem |
| `TestV6NoIndex` | production: the exact panic. Else one log line over three requests; `/`, `/config.yml` (present in `dist`), `/.env` (present): `503` `web app not built`; a dist of 10,001 files without `index.html` does not panic |
| `TestV7Bounds` | total 32 MiB + 1 byte and 10,001 files: the two panics. **Exactly 32 MiB, and exactly 10,000 files: both load.** One log line with `files` and `bytes` right |
| `TestV7NotServed` | a symlink and `.well-hidden/x.js` beside a real `index.html` (`os.DirFS`): `404` for both `.js` paths; no answer holds their bytes |
| `TestV8Outside` | `secret.txt` beside `dist`: `/../secret.txt` given to the handler directly: `404`, no secret byte |

- [ ] **Step 2: Run** `go test ./pkg/webapp -count=1`. Expected: `undefined: New`.
- [ ] **Step 3: Implement**, and move the `go.mod` line. `go mod verify` and `go build ./...` pass; `git diff --stat go.sum` is empty.
- [ ] **Step 4: Guide.** `pkg/webapp/CLAUDE.md`: what `New` keeps, the policy and why styles stay `'unsafe-inline'`, the type table, both bounds, no compression, and the memory rule: in an app with `app.MCP` too, `Heap.Bound()` plus twice the export's bytes is at most 400 MiB, the bytes being in the `web export loaded` line.
- [ ] **Step 5: Run** the package checks. **Step 6: Commit** `webapp: serve a web export from memory`.

---

### Task 10: `app.WebApp`, `app.ReservedPaths` and the dispatch (V3-V6, V8-V11, S19, S22)

Design: **Routes**, **Reserved paths**, **`app.WebApp`**, **Registration mistakes**, and `App.Handler()`, `mountPages` and "The router's `404`" in "Fit with existing features".

**Files:** Modify `app/router.go`, `app/app.go`, `app/CLAUDE.md`, `app/page/CLAUDE.md`, `app/pages_mount_test.go` (the one direct `mountPages` call). Create `app/webapp_test.go`, `app/webapp_helpers_test.go`.

**Interfaces — produces:**

```go
func WebApp(dist func() fs.FS) interface{}
func ReservedPaths(routes []interface{}) []string

type webAppRoute struct{ dist func() fs.FS }
func takeWebApp(routes []interface{}) (*webAppRoute, []interface{}) // beside takeMCP, before takePages

func mountPages(router *mux.Router, pages []*pageRoute, entry *webSignInRoute, connector *mcpRoute, web *webAppRoute,
	signIn auth.Service, models []interface{}, budget time.Duration, log logger.Logger, singletons map[reflect.Type]reflect.Value,
) (logged []loggedRoute, isPublic, isWebApp func(*nethttp.Request) bool)

// webapp_helpers_test.go
func newWebApp(t *testing.T, opts webAppOptions) (*App, *kvLogger) // pagesConfig, a dist from fstest.MapFS or a directory, a postgres.Service, routes, models
```

`App` gains `isWebApp`, nil without the entry.

**Startup checks,** each before migrations. `takeWebApp`: `app.WebApp is registered twice`; a nil `dist`: `app.WebApp needs a dist function that returns a file system`. `mountPages`, in this order:
1. today's two `app.WebSignIn` messages;
2. `app.WebApp requires auth.NewService in the service list`;
3. `app.WebApp requires auth_client_id: web sign-in is off`;
4. `auth_client_id is set but the routes have no app.WebSignIn entry`, now only with neither entry;
5. `app.WebApp requires &auth.Session{} in the models` (a `Session` or a pointer to one, by type);
6. `app.WebApp needs a fixed app.MCP path: <path> holds a variable`, when the connector's path holds `{`;
7. today's `StrictSlash`, page and callback checks. With `app.WebApp` and no `app.WebSignIn` the callback mounts too, with an untyped nil result;
8. each of `/auth/web/start`, `/auth/session`, `/auth/signout`, `/auth/signout-all`, probed as the callback is: `<path> is already answered by a route on the router`;
9. `/signin`, probed the same way after the pages: `/signin is the web app's sign-in screen and is already answered by a route`;
10. `dist()`, called once; nil: `takeWebApp`'s nil message; then `webapp.New(dist, os.Getenv("ENV") == "PRODUCTION", log)`.

**Rules**
- `EnableWebSessions()` is called once, before `WebCallback`. `/auth/web/start` (`GET`, `marked`) and the callback join `mounted` and `logged`; the three session routes are ordinary guarded routes.
- `ReservedPaths`: `^/v[0-9]+(/|$)`, `^/auth/`, `^/\.well-known/`, `^/health(/|$)`, then `^` + `regexp.QuoteMeta(path)` + `(/|$)` for an `app.MCP` entry. It reads the slice only and works without `app.WebApp`.
- `isWebApp(r)`: method `GET` or `HEAD`; no reserved pattern matches `r.URL.Path`; and `router.Match(r, &m)` leaves `m.MatchErr == mux.ErrNotFound`; and the same path under every other method matches no route either. A path another method serves keeps the `401`, and the `405` with a caller. An unclean path that matches no route is a web app request: it passes the auth slot and `uncleanNotFound` answers `404` (BLD-11). `isPublic` is unchanged for pages.
- The router's `NotFoundHandler` becomes: `isWebApp(r)` → the web app, else `notFound`. The `405` handler is untouched.
- `Handler()` with the entry: a web app request goes past `TimeoutMW` and `Buffered` and past the auth slot; a request on the connector's path, whatever its method, gets `signIn.Middleware()`; every other request `signIn.SessionMiddleware()`. Without the entry the chain is built exactly as today.

- [ ] **Step 1: Write the failing tests.**

| Test | Cases and assertions |
|---|---|
| `TestS19WebAppMistakes` | each message above by exact text, among them a connector at `/mcp/{id}`, a route serving only `POST /signin`, a page at `/signin`, `/{slug}`, each of the five `/auth/` paths taken, no `auth.NewService`, no `auth_client_id`, no `&auth.Session{}`, `dist` nil and returning nil, two entries; `auth_client_id` with no entry: today's message. No migration ran in any |
| `TestS19WebAppStarts` | `auth_client_id` with only `app.WebApp`: starts; a page's `BeginWebSignIn` there returns `ErrWebSignInOff` with nothing written and `WebSignInOn()` is true; with `app.WebSignIn` added it starts too |
| `TestV3Served` | through `Handler()`: `/`, `/trips/42`, `/signin`: `index.html` `200`; `/missing.js`: `404` `no such route` |
| `TestV4Reserved` | `/v1/nope`, `/v2`, `/auth/nope`, `/.well-known/x`, `/health/x`, `/mcp/x`: `401` without a caller, `404` with one; `POST /trips/42`: `401`, `404`; `GET` on a `POST`-only route and `HEAD` on a `GET`-only one: `401`, `405`; never a byte of `index.html` |
| `TestV5Public` | no caller; an expired, a malformed and a live session cookie, and an `Authorization` header: the file, no `Set-Cookie`, `Hooked.Calls("")` 0; every call failing: the same |
| `TestPostgresDownConnector` | every Postgres call failing, connector and web app in one app: a connector token's `tools/call` is served; a cookie caller gets `503` |
| `TestV6Production` | `ENV=PRODUCTION`, a `config.yml` with https values, no `index.html`: the exact panic, no migration; elsewhere the app starts and `/` is `503` |
| `TestV8Unclean` | over a real directory with `secret.txt` beside `dist` and a symlink to it inside: `/../secret.txt`, `/%2e%2e/secret.txt`, `/..%2fsecret.txt` and the symlink's path, each **with and without a caller**: `404` problem all eight times, no answer holds the secret |
| `TestV9NoCopy` | `testing.Benchmark` over `Handler()` and a discarding writer, `GET` of a 5 MiB file: `AllocedBytesPerOp()` under 102,400; the writer saw every byte |
| `TestV10Dist` | `dist` called once, and the config struct it reads holds the value from `local.yml` |
| `TestV11ReservedPaths` | the four strings in order; the fifth with a connector; each compiles; without `app.WebApp`, `/mcp/{id}` comes back quoted, starting `^/mcp/\{id\}` |
| `TestS22Methods` | with a caller: `POST /auth/web/start`, `GET /auth/signout`, `DELETE /auth/session`: `405`; without: `401` |
| `TestS22Connector` | connector and `app.WebApp`: a live session cookie on `POST /mcp`: today's `401`, no Postgres call; a connector token works there and on `GET /auth/session` with `email` `""`; a cookie caller gets `GET /auth/session` |
| `TestS22Public` | `GET /health` and each metadata path: status, headers and body equal to the same app's without the entry, but for the request id |

- [ ] **Step 2: Run** `go test ./app -run 'TestS(19|22)|TestV|TestPostgresDown' -count=1`. Expected: `undefined: WebApp`.
- [ ] **Step 3: Implement.** Every existing `app` test passes unchanged but for the one `mountPages` call's new arguments and results.
- [ ] **Step 4: Guides.** `app/CLAUDE.md`: the startup steps, `app.WebApp` as the sixth entry kind, `ReservedPaths`, what a web app request is and which wrappers it skips, and the per-request auth slot; Task 12 words the sign-in rule at `:42-44`. `app/page/CLAUDE.md`: under "Web sign-in", with `app.WebApp` a page's `BeginWebSignIn` can call `SignedIn` or `Failed` inside the page's own request; the `mountPages` list gains the rows above in their order, item 3 now says neither `app.WebSignIn` nor `app.WebApp`.
- [ ] **Step 5: Run** the checks for `./app/...`. **Step 6: Commit** `app: WebApp serves the web export and turns web sessions on`.

---

### Task 11: Whole-app session tests (S3, S14, S16, S18's goroutines, S23, R1, G1, G2)

Design: "Failure and rollback", Rollback; tests R1, S16, S18, G1, G2. No production code is expected to change; a failure here is a bug in Tasks 4-10, fixed there with its own unit test.

**Files:** Create `app/webapp_sessions_test.go`. Modify `app/webapp_helpers_test.go`.

**Interfaces — produces:** `newWebAppBed(t) *webAppBed`: `newWebApp` over `postgrestest.New(t, log)` with the app's own `kvLogger`, `authtest.NewWorkOS("client_TEST")` on a counting server, a page that begins sign-in, an `app.WebSignIn` result, `GET /v1/me` answering the caller's subject, and a browser that keeps cookies and sends `Sec-Fetch-Site: same-origin`. It records every answer and runs, in cleanup, the same two checks as Task 5's bed: no secret in any log line (pkg/postgres's lines among them) or outside its carrier (G1), and `Cache-Control: no-store` on every `/auth/` answer of this design's handlers and the callback and on every answer the auth slot refused or passed on (G2), a `504` apart.

- [ ] **Step 1: Write the tests.**

| Test | Asserts |
|---|---|
| `TestS3WholeApp` | click, authorize, callback, `303` to `/trips/1`; `GET /auth/session` shows subject and email; `/v1/me` answers; `POST /auth/signout-all` `204`; `/v1/me` then `401` |
| `TestS14S15WholeApp` | a page's sign-in ends on `SignedIn`'s path with the session cookie, and `/v1/me` answers; a second click on the page's link reaches `SignedIn` with no request at the fake |
| `TestS16NoEntry` | the app with neither entry over a database with a live row: a cookie and a `Bearer sgs1_…`: today's `401`s, no Postgres call; `/`, `/trips/42`, `/auth/session`, `/auth/web/start`: today's `401`, `404` with a token; no `Cache-Control` added to `/v1/me` |
| `TestS18NoGoroutine` | a dump of every stack after `NewApp`, and again once a sign-in and a signed-in request have ended: no goroutine has a frame starting `github.com/aghchan/simplegoapp/pkg/auth.` or `…/pkg/webapp.` (the trailing dot leaves `authtest` out); poll up to 2 s for handler goroutines to end. A goroutine started in the test inside `pkg/webapp`'s handler shows the filter works |
| `TestS23WholeApp` | the fake closed: `/v1/me` answers; a new sign-in ends at `/signin?error=unavailable&return=…` |
| `TestR1Rollback` | one database, three builds. (1) `app.WebApp`: sign in, keep the cookie. (2) neither entry, no `auth_client_id`: the cookie gets today's `401` with no call; `GET /auth/web/callback?code=c&state=s` gets the auth slot's `401`; the row is still there; the same app with `auth_client_id` set panics with `auth_client_id is set but the routes have no app.WebSignIn entry`. (3) `app.WebApp` again: the same cookie is accepted |
| `TestG1G2Coverage` | the bed recorded a `302`, `303`, `200`, `204`, `401`, `403` and `503` from `/auth/` paths or the auth slot, so the two checks saw each kind; the callback's `error=MARKER%3C%3E` logs `other` and no `MARKER` |

- [ ] **Step 2: Run** `go test ./app -run 'WholeApp|TestS1[68]|TestR1Rollback|TestG1G2' -count=1`. Expected: PASS. For each of S16, S18 and R1, show it can fail: break the behaviour it guards, see it red, restore; note the three in the commit body.
- [ ] **Step 3: Run** the checks for `./app/... ./pkg/auth/...`, and the `sgatest_` count of Task 1 Step 6 (`0`). **Step 4: Commit** `app: whole-app session, rollback and leak tests`.

---

### Task 12: The rule lines (P1)

Design: **The rule lines** 1-4 and the BEST_PRACTICES part of 5.

**Files:** Modify `CLAUDE.md`, `REVIEW.md`, `docs/BEST_PRACTICES.md`, `api/CLAUDE.md`, `app/CLAUDE.md`, `plugins/standard/skills/system-design/lenses/corduroy.md`, `plugins/standard/.claude-plugin/plugin.json`.

- [ ] **Step 1: Models.** `CLAUDE.md:39-40`, `docs/BEST_PRACTICES.md:50-51` and "Postgres (primary store)", `corduroy.md:16` each gain: "a library's gorm model types live in its package; `main.go` registers them".
- [ ] **Step 2: Out of contract.** `api/CLAUDE.md:21-23`, `docs/BEST_PRACTICES.md:289-291`, `corduroy.md:19`, `CLAUDE.md:21` and `REVIEW.md:28` each gain "the framework's own routes under `/auth/` and the web app (`app.WebApp`)" as exceptions. Leave REVIEW.md's standard block and `plugins/standard/review/block.md` alone.
- [ ] **Step 3: Sign-in.** In `CLAUDE.md:41-47`, `docs/BEST_PRACTICES.md:296-299` and `app/CLAUDE.md`, two statements: public are `/health`, the metadata paths, the pages (`app.Page`), `/auth/web/callback` and, with `app.WebApp`, `GET /auth/web/start` and `GET`/`HEAD` on a path no route serves outside `app.ReservedPaths`; every other route accepts a connector's bearer token and, with `app.WebApp`, a session cookie. Keep `auth.FromContext` and the ownership rule as they are.
- [ ] **Step 4: Memory.** `docs/BEST_PRACTICES.md`'s "A host that serves a connector" paragraph gains: with `app.WebApp` too, `Heap.Bound()` plus twice the export's bytes (the `app.WebApp: web export loaded` line) is at most 400 MiB.
- [ ] **Step 5: Version.** `plugin.json` takes the next free patch version: `0.6.1`, or the next after main's at merge.
- [ ] **Step 6: Check.** `go test ./plugins/... -count=1` passes (the lens cap is 40 lines). `grep -rn "AppSignIn\|sgs1_\|auth_handoffs" --include=CLAUDE.md --include=REVIEW.md --include=BEST_PRACTICES.md .` prints nothing. Reread each edited rule for a line that still says a bearer token is the only credential.
- [ ] **Step 7: Commit** `docs: the sign-in, model and contract rules cover app.WebApp`.

---

### Task 13: M1, verification, C1, then the PR (controlling session)

**Files:** Modify `pkg/mcp/heap_bench_test.go`.

- [ ] **Step 1: M1's benchmark.** `BenchmarkHeapWithExport` beside B2, sharing B2's measuring steps and its once-per-process guard. It writes an export of exactly 32 MiB, `index.html` included, to `b.TempDir()` and loads it with `webapp.New(os.DirFS(dir), false, …)`; an in-memory source would be counted twice. `runtime.KeepAlive` holds the handler past the measurement. At most 9 log lines: `PeakLive`, `GoalPeak`, `Baseline`, `Bound()` and two comparisons that fail it: `GoalPeak ≤ 400 MiB`, `Bound() + 32 MiB ≤ 400 MiB`. Commit `mcp: measure a connector's heap beside a 32 MiB export`.
- [ ] **Step 2: Run M1** alone on a quiet machine: `go test ./pkg/mcp -run '^$' -bench '^BenchmarkHeapWithExport$' -benchtime 1x -count=1`. Keep the figures; if the machine is busy, say so and run again.
- [ ] **Step 3: The full checks,** once, with `REQUIRE_POSTGRES=1`: `go build ./...`, `go vet ./...`, `gofmt -l .` (nothing), `go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...`, `make check-api`, `go test ./... -count=1 -race`. `TestH3*` in `pkg/mcp/mcptest` can miss its 10 s bound under load: run that package alone before calling it a failure. Then the `sgatest_` count: `0`.
- [ ] **Step 4: No forbidden change.** `git diff --name-only origin/main...HEAD` lists no file under `docs/superpowers/specs/`, one file under `docs/superpowers/plans/` (added), and none of `main.go`, `config.yml`, `api/v1/openapi.yml`. `git diff origin/main...HEAD -- '*_test.go' | grep -E '^\+.*\.Skip\('` shows no skip but the one moved into `testdb`.
- [ ] **Step 5: C1.** Copy recruiter, changing nothing in its checkout: `git -C /home/user/recruiter archive HEAD | tar x -C <new empty scratch directory>`, then there `go work init . /home/user/sga-sessions-s1 && go build ./... && go test ./... -count=1`. Record the result.
- [ ] **Step 6: Review and PR.** Rebase if main moved, and check the plugin version again. `/code-review high`; fix or answer each Important finding as `plugins/standard/rules.md` says. The description holds one `Design: docs/superpowers/specs/2026-12-25-app-sessions-design.md §1` line, the `Review:` line, M1's figures, C1's result, the rulings and departures below, and that `verify` ran with `REQUIRE_POSTGRES=1`. The `plugin` job shows P1's `claude plugin validate --strict` half.
- [ ] **Step 7: Before merging,** check this file against rules.md's plan lines and post what was checked.

---

## Coverage

| Design item | Task |
|---|---|
| **The rule lines** 1-4 / 5 | 12 / the guide step of 1, 2, 3, 8, 9, 10, and 12 for BEST_PRACTICES |
| **`EnableWebSessions`**, **Caller resolution**, **The session cookie**, **`GET /auth/session`** | 5 |
| **Routes**, **Reserved paths**, **Registration mistakes** | 10 |
| **The session limit** | 4 (unit), 5, 6, 7 (S17) |
| **Lifetimes**, **Start a session**, **Sweep**, `auth.Session` | 4; lifetimes at use in 5 |
| **`GET /auth/web/start`**, the callback's version 2, **Account email** | 7 |
| The callback's version 1, **Shared sign-in** | 8 |
| **`POST /auth/signout`**, **`-all`** | 6 |
| **`app.WebApp`** | 9 (loading, headers), 10 (mounting) |
| **`postgres.Service` additions** / **CI Postgres** / **The fake WorkOS** | 2 / 1 / 3 |
| Failure table | S17, S4, V5 and `TestPostgresDownConnector`; S23; S6, S18; S13; S14; S12; V6 |

| Test | Task | Test | Task |
|---|---|---|---|
| S1-S3 | 7 (S3 also 11) | V1, V2, V7 | 9 |
| S4 | 7; version 1 without a result 8 | V3, V6, V8 | 9 and 10 |
| S5-S8, S10 | 5 | V4, V5, V9, V10, V11 | 10 |
| S9 | 5, the web half | Q1, Q2 | 2 |
| S11, S12 | 6 | Q3 | 4 |
| S13 | 4 | Q4 | 1 |
| S14, S15 | 8 and 11 | F1 | 3 |
| S16 | 4 (nil `db`), 8, 11 | G1, G2 | the beds of 5 (every S case of 5-8) and 11 |
| S17 | 5, 6, 7 | M1, C1 | 13 |
| S18 | 4 and 11 | R1, web part | 11 |
| S19 | 5 (nil `db`), 8, 10 | P1 | 12 and the `plugin` job |
| S20, S21 (web), S23 | 7 (S23 also 11) | S22 | 10 |

| Carried here by the design review | Where |
|---|---|
| BLD-7, both failures `unavailable` | 7, `TestS4Failures` |
| BLD-11 and V8, with and without a caller | 10, `TestV8Unclean` |
| CI Postgres: the drop past open connections; no database left | 1, ruling 2, `TestNewIsolatedAndDropped`; the count in 1, 11 and 13 |
| S11 failing only the `Delete` | 6 |
| S13 exactly 20 | 4 |
| S1 a 512-byte `return` | 7 |
| V7 exactly 32 MiB, exactly 10,000 files | 9 |
| Postgres down: a connector token is still served | 5 and 10 |
| SEC-12, the operator's delete | 8, Step 4 |

Not this PR's: BLD-8, BLD-10, INF-6 and the N4, N6 and N8 notes are §2's; QLT-9 and SCL-13 are skipped by the coordinator's notes. Two are for thetraveler's deploy issue, not a step here: L1 can use any export with an `index.html`, a hand-made page with a link to `/auth/web/start` and a same-origin read of `GET /auth/session` included (GOAL-8); and L4 is read by matching the deployed `auth_client_id` and `auth_issuer` against the named environment in the WorkOS dashboard, never by copying the API key to the issue.

## Departures from the design

1. **`pkg/postgres` is cited as it is on main at 3080fcd, not at 600ec89.** Why: #52 merged the errors build after the design's revision, so `checkConds` is a method that takes the model and returns the conditions, and `run` exists on main. Both new methods use them as they are.
2. **`Where(conds...)` is written `Where(conds[0], conds[1:]...)`, and left out for no condition.** Why: gorm's `Where` takes a query and arguments, so the design's line does not compile. The behaviour is the one it states.
3. **`pkg/auth` logs `auth: session touch failed` and its other named lines beside `pkg/postgres`'s own line.** Why: the design contradicts itself. **`postgres.Service` additions**, Fails, says pkg/auth adds no line of its own; **Caller resolution** 5, **Start a session** and S6, S7, S13 and S18 name the lines. The named, tested lines win; each holds the kind only.
4. **An email holding U+0000 counts as unusable** (ruling 4). Why: the design keeps any JSON string of 1-320 bytes, and Postgres refuses this one, which would end the sign-in against the same element's Fails.
5. **S12, S13, S18 and S21 run here without their phone halves, and S9 with its web half only.** Why: "Delivery" gives those cases to §2; S18's text names handoffs, which §1 does not have.
6. **The fake WorkOS keeps codes for 10 minutes by a constant of its own.** Why: the design names the app state lifetime, which ships in §2; the figure is the same.
7. **The web app ignores a `Range` header and sends the whole file.** Why: the design writes answers with `http.ServeContent`, whose own `416` is plain text and drops `Cache-Control`, against "headers on every answer" (Does 4). A server may always ignore `Range`.
