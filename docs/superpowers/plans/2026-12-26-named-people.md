# Letting Only Named People Sign In Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An app can list the email addresses of the people it serves in one config key, `auth_allowed_emails`. With the list set, everyone else is refused at the web app's sign-in, a page's sign-in, a bearer token on `/v1` and the connector at `/mcp`. With no list, the same people get in as today. In every app with web sessions, a made-up session cookie is refused with arithmetic only, before a database read.

**Architecture:** Every code change is in `pkg/auth`.
- `named.go` (new) reads the list and holds the one rule, **Who is named**. `Verify` applies it to two token claims and returns `ErrNotAllowed`, which `serveBearer` answers with `403`. The web callback's exchange applies it to WorkOS's answer and ends the flow with `FailNotAllowed`.
- `check.go` (new) makes and checks the session cookie's value: the 32 random bytes of today and 16 HMAC bytes. Its key comes from `auth_web_secret` and the list, so a change to the list refuses every earlier cookie with no read. The stored row is unchanged.

**Tech Stack:** Go 1.25 (`crypto/hkdf`, `crypto/hmac` from the standard library); `golang-jwt/jwt/v5` v5.3.1; Postgres 16 on localhost:5434 for tests; staticcheck 2026.1. No dependency is added.

**Spec:** `docs/superpowers/specs/2026-12-26-named-people-design.md` §1

## Global Constraints

**The design is binding.** Bold names in this plan (**Who is named**, **The check value**) are its element headings; read each one a task names. The app sessions §1 build that it cites as `s1:` is on main now: find a cited line by its text, because the numbers have moved.

**Scope.** Delivery's §1 only. Nothing of **The phone**: no `/auth/app/` route, no `sgs1_` token path, no handoff, no NP9. NL1 is a live check for the deploy; Task 7 names it and nobody here runs it. `pkg/mcp`, `main.go`, `config.yml`, `api/v1/openapi.yml` and the database schema do not change, and in `app` only `_test.go` files do.

**Branch and files**
- Work in `/home/user/sga-named-code` on `claude/sleepy-babbage-yagb39-named-people-code`. Tasks never push and open no PR.
- No file under `docs/superpowers/specs/` and no plan already on main changes.
- One commit per task, with the message the task gives, ending in exactly these two lines:
  - `Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>`
  - `Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm`

**Code**
- Receivers are named `this`. Read `pkg/auth/CLAUDE.md` and `pkg/auth/authtest/CLAUDE.md` first.
- This plan gives signatures, rules and tests, not the bodies they determine. Write the smallest body that passes.
- Every problem is written with `apierror`, with the fixed detail given here.
- No address, on the list or refused, is ever in a log line, a panic or an answer, except a signed-in person's own in `GET /auth/session` (**Where an address may appear**).

**Fixed strings and values**

| What | Value |
|---|---|
| Config key, file key, host variable | `auth_allowed_emails`, `allowed_emails`, `AUTH_ALLOWED_EMAILS` |
| Panics | `auth: auth_allowed_emails must be a string` |
| | `auth: auth_allowed_emails entry <n> is not an email address`, from 1 |
| | `auth: auth_allowed_emails holds over 100 addresses` |
| Startup lines | Info `auth: only named people can sign in` with `count` only; Warn `auth: anyone can sign in` |
| Refusal line | Info `auth: sign-in refused` with `request_id` and `reason` only |
| Reasons, in the order checked | `no email`, `not verified`, `not on the list` |
| Token refusal | `403`, code `forbidden`, detail `this account may not use this app`, no `WWW-Authenticate` |
| `FailNotAllowed` | `not_allowed` |
| Check key | 32 bytes of HKDF-SHA256 of `auth_web_secret`, no salt, info `simplegoapp auth check v1`, a newline, then the list's entries joined by newlines |
| Check bytes | the first 16 of HMAC-SHA256 over the kind, a zero byte and the 32 random bytes |
| Bounds | 100 entries; an address of 1-320 bytes in `0x21`-`0x7e` (`maxEmail`); a value of 64 characters |

**Tests**
- Set `REQUIRE_POSTGRES=1` on every run. Docker is not available. No test calls WorkOS: use `authtest.WorkOS`, or `fakeWorkOS` for a scripted answer.
- Addresses in tests end in `@example.test` or `@example.invalid`. The list is `Ana.Named@example.test, kim@example.test` unless a case says otherwise.
- "Zero statements" is `postgrestest.Hooked`: `Reset()` just before the request, `Calls("") == 0` just after it, before any helper that reads rows (`wantNoSession` does).
- No test is skipped, disabled or weakened. An existing test changes only where Tasks 3 and 4 say.
- While working, run the touched packages; the race suite runs once, in Task 7:

```bash
export REQUIRE_POSTGRES=1
go build ./... && go vet ./<pkg>/... && gofmt -l . && go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./<pkg>/... && go test ./<pkg>/... -count=1
```

  Expected at the end of each task: nothing from `gofmt` and `staticcheck`, and `ok` for each package.

## Plan rulings

Choices the design leaves to the builder or does not settle. A reviewer may overrule each.

1. **The list is a sorted `[]string` on `settings`**, lower-cased and without repeats; nil means no list. The check key needs that order, and a binary search over at most 100 entries is the lookup.
2. **The key present with a nil value panics** as not a string: only an absent key or a string of no bytes means no list.
3. **The count is checked before the entries**, so 101 entries with a bad one among them give the "over 100" panic. The list is read after the `auth_issuer`, `auth_resource` and `auth_jwks_url` checks and before the web keys, whose check key needs it, and whether or not `auth_client_id` is set.
4. **Only U+0020 is dropped around an entry.** A tab or a newline is outside `0x21`-`0x7e` and panics.
5. **One helper, `named`, applies the rule and writes the refusal line** for both checks, so the line cannot differ.
6. **The sign-in check sits in `exchange`**, on the decoded answer's raw values, before `usableEmail` and whatever `webSessions` is. `usableEmail` accepts bytes that **Who is named** refuses, so it cannot stand in for the check; after it passes, `usableEmail` still fills the row's email. An answer with no `user.id` stays `unavailable`.
7. **The check bytes are added where the cookie is written.** `startSession` still returns the bare 32 bytes, and `setSessionCookie` becomes a method.
8. **`lookupSession` checks the value under the kind it was asked for**, then compares the row's kind as today.

## Review Focus

Ways this can be wrong with most tests green.

1. **A mistake in the list opens the app.** A value of only spaces, a lone comma or a trailing comma must panic, never read as no list. Tests: NP1, in `pkg/auth` and through `AUTH_ALLOWED_EMAILS` (Task 1).
2. **`strings.ToLower` runs before the ASCII check.** Go folds the Kelvin sign U+212A to `k`, so one address would pass for another. Tests: the U+212A rows of NP2 and NP4.
3. **`email_verified` is a typed `bool`.** A string `"true"` would then fail the whole token or sign-in in an app with no list. Both fields are `json.RawMessage`. Tests: NP5 (Tasks 2 and 3).
4. **A forged or expired token learns that the list exists.** The rule runs only after the signature. Test: `TestNP4BadTokens`.
5. **A refused sign-in leaves something behind**: a session cookie, a `SignedIn` call or a statement. Tests: NP2, NP3.
6. **A test that no longer reaches what it tests.** A bare 43-character id is refused by its length, so a case left with one still answers `401` and proves nothing. Task 4 lists each; "no such session", "another kind", "a phone's session" and the two web-sessions-off tests pass either way, so read them.
7. **The host variable of one test app reaches the next.** `flattenConfig` exports a file value to its `env:` variable, and a non-empty variable then beats the next app's file. `newWebApp` sets `AUTH_ALLOWED_EMAILS` on every call (Task 1); without that NP7 restarts with the first list for ever.

---

### Task 1: The list and its startup line (NP1, NP8's startup lines) — review: true

Design: **`auth_allowed_emails`**; **Who is named**, the bounds.

**Files:**
- Create: `pkg/auth/named.go`, `pkg/auth/named_test.go`, `app/webapp_named_test.go`
- Modify: `pkg/auth/config.go` (`settings`, `readConfig`), `pkg/auth/service.go` (`NewService`), `app/pages_helpers_test.go` (`pagesConfig`), `app/webapp_helpers_test.go` (`webAppOptions`, `newWebApp`)

**Interfaces — produces:**

```go
// pkg/auth/named.go
const maxAllowed = 100

// readAllowed is auth_allowed_emails, lower-cased, sorted and without repeats;
// nil means the app has no list. It panics on a malformed one, never quoting it.
func readAllowed(config map[string]interface{}) []string

// usableAddress reports whether s is 1 to 320 bytes, all in 0x21-0x7e.
func usableAddress(s string) bool

// pkg/auth/config.go, on settings
allowed []string // who may sign in, lower-cased and sorted; nil: anyone

// app/pages_helpers_test.go, on pagesConfig.Auth
AllowedEmails string `yaml:"allowed_emails" config:"auth_allowed_emails" env:"AUTH_ALLOWED_EMAILS"`

// app/webapp_helpers_test.go, on webAppOptions
allowed    string // allowed_emails in the file
allowedEnv string // AUTH_ALLOWED_EMAILS; "" leaves the file's value
```

**Rules**
- `NewService` writes the startup line, once, after `readConfig`.
- `newWebApp` always writes `allowed_emails: %q` and always calls `t.Setenv("AUTH_ALLOWED_EMAILS", opts.allowedEnv)`, for Review Focus 7.

- [ ] **Step 1: Write the failing tests.**

`TestNP1Panics` (`pkg/auth`), through `readConfig` with `baseConfig()` (no `auth_client_id`); the panic equals the whole string, so it cannot hold the value:

| Value | Panic |
|---|---|
| `42`, a `[]string`, `nil` | `auth: auth_allowed_emails must be a string` |
| `"   "`, `","`, `",kim@example.test"` | entry 1 |
| `"kim@example.test,"`, `"kim@example.test, ,ana@example.test"` | entry 2 |
| `"kim"`, `"@example.test"`, `"kim@"`, `"a@b@example.test"`, `"kim smith@example.test"`, `"kim@example.test\n"`, `"\u212aim@example.test"` | entry 1 |
| 308 `a` and `@example.test` (321 bytes) | entry 1 |
| 101 different addresses; 101 times `kim@example.test` | `auth: auth_allowed_emails holds over 100 addresses` |

  "Entry `n`" is `auth: auth_allowed_emails entry <n> is not an email address`.

`TestNP1Starts` (`pkg/auth`), on `readConfig(...).allowed`: the key absent and `""` give nil; exactly 100 addresses give 100; 307 `a` and `@example.test` (320 bytes) is kept; `"  KIM@example.test ,Ana.Named@example.test,kim@example.test"` gives `["ana.named@example.test", "kim@example.test"]`. One of the panics and one good list run again with `webConfig`.

`TestNP1HostVariable` (`app`): `newWebApp` with `allowed: "nobody@example.invalid"` and `allowedEnv` `"  "`, then `","`, each panics with the entry 1 string (`panicOf`).

`TestNP8Startup` (`app`, `kvLogger` records the level): the key absent (`buildConnectorApp`, whose `signInConfig` has no such field, with `auth.NewService` and `connectorEntry("/mcp")`) and present but empty (`newWebApp` with no options) each write one `auth: anyone can sign in` at `warn` and no named-people line. `Ana.Named@example.test, kim@example.test,KIM@example.test` writes one `auth: only named people can sign in` at `info` whose `kv` is exactly `{"count": 2}`, and no `anyone` line; the log's `text()` holds no address in either case.

- [ ] **Step 2: Run them.** `go test ./pkg/auth ./app -run 'NP1|NP8' -count=1`. Expected: `pkg/auth` does not build, for want of `settings.allowed`; in `app`, `TestNP1HostVariable` sees no panic and `TestNP8Startup` no line.
- [ ] **Step 3: Implement.** Put `settings.allowed` in place in `readConfig` before `readWebConfig(config, &s)`.
- [ ] **Step 4: Run** the package checks for `./pkg/auth/...` and `./app/...`. The new Warn line breaks no existing test.
- [ ] **Step 5: Commit** `auth: a list of the people an app serves`.

---

### Task 2: Who is named, and the token check (NP4 and NP5 at the package) — review: true

Design: **Who is named**, **The token check**, **The token refusal**, **The refusal log line**.

**Files:** Modify `pkg/auth/named.go`, `pkg/auth/verify.go`, `pkg/auth/middleware.go` (`serveBearer`), `pkg/auth/service.go` (`ErrNotAllowed`, `Verify`'s comment). Test: `pkg/auth/named_test.go`.

**Interfaces**
- Consumes: `settings.allowed`, `usableAddress` (Task 1).
- Produces:

```go
// service.go
// ErrNotAllowed is returned for a valid token whose account is not on the app's list.
var ErrNotAllowed = errors.New("auth: account not allowed")
// Verify's comment: "It returns ErrInvalidToken, ErrNotAllowed or ErrUnavailable on failure."

// named.go
// notNamed is why the account WorkOS describes with email and verified, raw
// JSON values, is not on allowed: "no email", "not verified" or "not on the
// list"; "" when it is on it.
func notNamed(allowed []string, email, verified json.RawMessage) (reason string)

// named reports whether the app serves the account; with no list it serves
// any. It logs a refusal, with ctx's request id.
func (this *service) named(ctx context.Context, email, verified json.RawMessage) bool

// verify.go, on claims; read only with a list set
Email         json.RawMessage `json:"email"`
EmailVerified json.RawMessage `json:"email_verified"`
```

**Rules**
- `Verify` calls `named(ctx, verified.Email, verified.EmailVerified)` as its last step, on the claims parsed with the key and never on the unverified ones.
- `email_verified` passes only as the JSON value `true`. An absent or `null` email is `no email`.
- `serveBearer` gains one case, before `err != nil`. `Middleware()` and `SessionMiddleware()` both go through it.

- [ ] **Step 1: Write the failing tests** with the helper `newNamedService(t, iss, allowed string) (*service, *recordingLogger)`: `iss.Config(testResource)` with the key set; when its test ends it fails the test if a log line holds an address of the list, as written or lower-cased. `wantRefusals(t, log, reason string, n int)` fails unless exactly `n` lines hold `auth: sign-in refused` and each holds `reason`.

`TestNP4Claims`: each row through `Middleware()` and through `SessionMiddleware()`, around a handler that counts its runs. Tokens are `iss.Claims("user-1", testResource, time.Now())` with the claims added.

| `email` | `email_verified` | Expected |
|---|---|---|
| `ana.named@example.test`; `ANA.Named@Example.Test`; `kim@example.test` | `true` | `200` |
| the 320-byte address of Task 1, on a list that holds it | `true` | `200` |
| `other@example.test`; `ananamed@example.test` | `true` | refused, `not on the list` |
| `ana.named@example.test` | `"true"`, `1`, `false`, `null`, absent | refused, `not verified` |
| absent; `7`; `null`; `""`; `"\u212aim@example.test"`; `ana named@example.test`; one holding `\u0007`; 321 bytes | `true` | refused, `no email` |

  Refused is `wantProblem(t, rec, 403, "forbidden", "this account may not use this app", "")`, no handler run and one refusal line; the refused address, where it is a string, is in no log line and not in the body. `200` writes no refusal line. One row calls `Verify` itself: `errors.Is(err, ErrNotAllowed)` and a zero `Identity`.

`TestNP4BadTokens`: `other@example.test` in a token that expired an hour ago, one for `https://b.example/mcp`, and one signed by a second `authtest.NewIssuer` (kid `rsa-1`, `iss` the first's): each `wantInvalid`, zero refusal lines.

`TestNP5NoListTokens`: with no list (the key absent, then `""`), a token with each claim pair above gets `200` and `user-1`, with no refusal line.

- [ ] **Step 2: Run them.** `go test ./pkg/auth -run 'NP4|NP5' -count=1`. Expected: build failure, `undefined: ErrNotAllowed`.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the checks for `./pkg/auth/...`, then `go test ./app ./pkg/mcp -run 'A1|Connector|M15' -count=1`.
- [ ] **Step 5: Commit** `auth: refuse a token whose account is not on the list`.

---

### Task 3: The sign-in check and the fake's new field (NP2, NP3, NP5's sign-ins) — review: true

Design: **The sign-in check**, **The fake WorkOS**.

**Files:**
- Modify: `pkg/auth/webcallback.go` (`exchangeAnswer`, `account`'s comment, `exchange`), `pkg/auth/websignin.go` (`FailNotAllowed`), `pkg/auth/authtest/workos.go`, `pkg/auth/authtest/CLAUDE.md`
- Test: `pkg/auth/named_signin_test.go` (create), `pkg/auth/session_helpers_test.go`, `pkg/auth/authtest/workos_test.go` (`wantUser`), `pkg/auth/authtest/fakeworkos/main_test.go` (`defaultUser`, `changedUser`)

**Interfaces**
- Consumes: `named` (Task 2).
- Produces:

```go
// websignin.go
FailNotAllowed FailReason = "not_allowed" // the account is not on the app's list

// webcallback.go, on exchangeAnswer.User
EmailVerified json.RawMessage `json:"email_verified"`

// authtest/workos.go: workosUser gains the field, always true. SetUser(id, email) keeps its signature.
EmailVerified bool `json:"email_verified"`

// session_helpers_test.go
func newSessionServiceFor(t *testing.T, iss *authtest.Issuer, workos string, change ...func(config map[string]interface{})) (*service, *recordingLogger, *testClock, *postgrestest.Hooked)
func newNamedBed(t *testing.T, allowed string) *sessionBed                // newSessionBed with a list
func newScriptedNamedBed(t *testing.T, allowed, user string) *sessionBed // user is the answer's "user", as JSON
```

**Rules**
- In `exchange`, once the answer decodes with a non-empty `user.id`: not named returns `account{}, FailNotAllowed` before `usableEmail`, so a refusal never writes `auth: sign-in answer has no usable email`.
- `end` and `fail` need no change: a failure already goes to `/signin?error=<reason>&return=…` or to one `Failed`.

- [ ] **Step 1: Write the failing tests.** Each sign-in starts with `return=/trips`. Register every address with `bed.secret(address, "/auth/session")`, as written and as listed, so the bed's leak check covers NP8.

`TestNP2Named` (`newNamedBed`, `setUser`): `ana.named@example.test`, `ANA.Named@Example.Test`, and the 320-byte address on a list that holds it. Each ends at `/trips` with a session cookie, and `GET /auth/session` with it answers `200` and that address as WorkOS wrote it. No refusal line.

`TestNP2Refused` (`newScriptedNamedBed`; the answer's `user` has `"id":"user_01TEST"`):

| Answer | Reason |
|---|---|
| `other@example.test`, `true`; `ananamed@example.test`, `true` | `not on the list` |
| `ana.named@example.test` with `false`, absent, `"true"`, `1` | `not verified` |
| `"\u212aim@example.test"`, `true`; `email` absent; `email` `7`; `ana named@example.test`; one holding `\u0007`; 321 bytes | `no email` |

  Each: `303` to `/signin?error=not_allowed&return=%2Ftrips`, `sessionValue(rec) == ""`, `bed.exchanged() == 1`, zero statements, one refusal line with the reason, zero `noUsableEmail` lines, and `bed.result.wantCalls(t)` with none. Then `wantNoSession`.

`TestNP2NoUser`: the same bed with `{"email":"other@example.test","email_verified":true}` and no `id` ends at `error=unavailable`, with no refusal line.

`TestNP3Page`, with web sessions on (`newScriptedNamedBed`, `startPageFlow`) and off (`newSessionServiceFor` with a list, no `EnableWebSessions`, a `browser` and `WebCallback(result, 10*time.Second)`, as `TestS16Off` does): an unnamed answer ends at `/failed` with `result.wantOnly(t, failed(FailNotAllowed, testData))`, zero statements and one refusal line; a named one ends at `/signed-in` with `wantOnly(t, signedIn(testData))`.

`TestNP5NoListSignIn` (`newScriptedNamedBed` with `""`): `email_verified` `true`, `false`, absent, `"true"` and `1` each end at `/trips` with a session, and no refusal line.

  In `workos_test.go`, `wantUser`'s body becomes `{"user":{"id":"…","email":"…","email_verified":true}}`; in `fakeworkos/main_test.go`, `defaultUser` and `changedUser` gain the same field. The bodies `POST /_fake/user` takes do not change.

- [ ] **Step 2: Run them.** `go test ./pkg/auth/... -run 'NP2|NP3|NP5|F1' -count=1`. Expected: `undefined: FailNotAllowed`, and `TestF1Exchange` and `TestF1FakeUser` fail on the missing field.
- [ ] **Step 3: Implement.** `account`'s comment stays true; say in `exchangeAnswer`'s that both email fields are raw so that neither can fail the decode.
- [ ] **Step 4: Guide.** `authtest/CLAUDE.md`, "The fake WorkOS": the exchange answers `{"user":{"id","email","email_verified"}}`, the last always `true`; an answer with it false, absent or of another type is scripted with `fakeWorkOS` in `pkg/auth`'s own tests.
- [ ] **Step 5: Run** the checks for `./pkg/auth/...`, then `go test ./app -run 'W2|G1|S3|S14' -count=1`.
- [ ] **Step 6: Commit** `auth: refuse a web sign-in whose account is not on the list`.

---

### Task 4: The check value (NP6, NP5's old tests) — review: true

Design: **The check value**; "Fit with existing features", the last test row. After this task every session cookie issued before stops working; nothing is deployed.

**Files:**
- Create: `pkg/auth/check.go`, `pkg/auth/check_test.go`
- Modify: `pkg/auth/config.go` (`settings.checkKey`, `readWebConfig`), `pkg/auth/sessionroutes.go` (`setSessionCookie`; `sessionValueLength` goes), `pkg/auth/sessionmiddleware.go` (`lookupSession`; `sessionHash` goes), `pkg/auth/webcallback.go` (`startWebSession`'s call)
- Test: the edits below

**Interfaces**
- Consumes: `settings.allowed` (Task 1).
- Produces:

```go
// check.go
const (
	idLength           = 32
	checkLength        = 16
	checkedValueLength = 64 // base64url of 48 bytes, unpadded
	checkKeyInfo       = "simplegoapp auth check v1"
)

// checkedValue is id, 32 random bytes, as its client holds it: id and 16 bytes
// that only this app, with its present list, can make for kind.
func (this *service) checkedValue(kind string, id []byte) string

// checkedID is the id in value; ok is false when value is not one that
// checkedValue made for kind.
func (this *service) checkedID(kind, value string) (id []byte, ok bool)

// config.go, on settings
checkKey []byte // keys the check bytes; nil when web sign-in is off

// sessionroutes.go
func (this *service) setSessionCookie(w http.ResponseWriter, id []byte)
```

**Rules**
- `checkedID` checks the length, then the encoding (exactly 48 bytes), then the check bytes with `hmac.Equal`.
- `lookupSession` calls it before `this.slots.take()`; its hash is the SHA-256 of the id alone, so rows and `Session` do not change.
- `checkedValue` must not append into its caller's slice.

- [ ] **Step 1: Write the failing tests** in `check_test.go`.

`TestCheckedValueVector`: with `testWebSecret` and an id of 32 zero bytes. The values were computed apart from this code, with Python's `hmac`:

| List | Kind | Value |
|---|---|---|
| none | `web` | `AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAzfG8rFqGRnpwWv2viMd4i` |
| none | `app` | `AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABTsGmztFSzgM3jAsBqwZAI` |
| `Ana.Named@example.test, kim@example.test`, and ` KIM@example.test,ana.named@example.test,kim@example.test` | `web` | `AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAB4ne8Q2RCeh28hYH1krl0U` |

  Each value's `checkedID` for its kind gives the id back, and for the other kind `ok == false`.

`TestNP6MadeUp`, one `newSessionBed` with a live session. Values: 48 random bytes in base64url; the live value with each of its 64 characters changed in turn to another of the alphabet; `checkedValue("app", id)` of the live id; the live id alone, 43 characters; the live value without its last character and with one more; 64 characters ending in `!`; `""`. Each gets `wantInvalid`, `wantSessionCleared` and zero statements. Every value again with all 32 slots held, and again with every Postgres call failing: the same `401`, never a `503`, and no log line. Last, the live value answers `200`.

- [ ] **Step 2: Run them.** `go test ./pkg/auth -run 'CheckedValue|NP6' -count=1`. Expected: build failure, `checkedValue undefined`.
- [ ] **Step 3: Implement**, then change the existing tests, whose old values are now refused before the row is read:

| File | Change |
|---|---|
| `session_helpers_test.go` `signIn`, `start` | `signIn` returns `checkedValue(kindWeb, id)`; both add that value to the leak check with carrier `Set-Cookie`, beside the bare id |
| `session_middleware_test.go` `TestSessionCookie` | a service from `newWebService(t, "")`; the value is the first vector |
| `TestS5CookieCaller`, malformed values | `empty`; `a bare id`: the id's 43 characters, zero statements; `63 characters`; `65 characters`; `not base64url`: 63 characters and `!` |
| `TestS5CookieCaller`, "no such session" and "a session of another kind"; `TestSessionMiddlewareWebSessionsOff` | `checkedValue(kindWeb, …)` of the same id; the first two also call `bed.db.Reset()` before the request and assert `Calls("First") == 1` after it, so they cannot pass without reaching the row |
| `session_shared_test.go` `TestS15Google` "an unknown id" and "a phone's session"; `TestS16Off` | the same; the phone's row keeps kind `app` under a `web` value; "a malformed cookie" is cut to 63 characters |
| `session_signin_test.go` `TestS3SignIn`, `TestS20NewID` | 64 characters; `TestS3SignIn` hashes `id[:32]` |
| `session_start_test.go` `TestS13SessionCap` | `lookupSession(s.checkedValue(kindWeb, first), …)` |
| `app/webapp_helpers_test.go` `webAppBed.send` | a session cookie decodes to 48 bytes, and its id and hash are of the first 32 |
| `app/webapp_helpers_test.go` `newSessionCookie` | below |

  `newSessionCookie(t, db, subject, start)` keeps its signature, so its four callers do not change. It signs `subject` in through a service of its own over `db`: `auth.NewService` with `testPagesWebSecret` and `auth_workos_base_url` an `httptest` server of `authtest.NewWorkOS("client_TEST")` whose user is `subject`, `<subject>@example.test`; the `Start` handler of `EnableWebSessions()` and `WebCallback(nil, 10*time.Second)` on a mux; a `browser`. The value is good in the app under test because the secret and the (empty) list are the same. It then sets the row's `created_at`, `last_seen_at` and `expires_at` (`start` + 7 days) with `db.Update` on the hash and fails unless one row changed. `auth_sessions` must exist first, as today.

- [ ] **Step 4: Run** the checks for `./pkg/auth/...` and `./app/...`. Then show that the test can fail: make `checkedID` ignore `hmac.Equal`'s result, see `TestNP6MadeUp` fail on its statement count, and put it back.
- [ ] **Step 5: Commit** `auth: refuse a made-up session cookie without a database read`.

---

### Task 5: Whole-app tests (NP4, NP7, NP8)

Design: "How we'll know it works", NP4, NP7, NP8; **The check value**, Does 3 and 4. Tests only; a failure here is a defect in Tasks 1-4, fixed in their files.

**Files:** Modify `app/webapp_named_test.go`, `app/webapp_helpers_test.go` (`webAppBed` gains `fake *authtest.WorkOS`, set where `newWebAppBed` makes it, for `SetUser`).

**Interfaces**
- Consumes: `webAppOptions.allowed` and `.allowedEnv` (Task 1), `webAppBed.build`, `connectorEntry("/mcp")`, `mcpPost`, `whoamiCall`, `toolHits`, `newSessionDB`.
- Produces, in `webapp_named_test.go`: `namedToken(iss *authtest.Issuer, subject string, claims map[string]any) string`, for `a16Resource`; `wantNotServed(t, h, token, what string)`, which requires the token refusal with no `WWW-Authenticate` from `GET /v1/me` and from `POST /mcp`.

**Traps**
- `pkg/mcp` logs the subject of a tool call that ran, and the bed treats `bedUser` as a secret. Give a token that succeeds on `/mcp` over a bed a subject the bed does not hold.
- A browser drops its cookie at the `401`. Keep each cookie's value and probe it from a fresh `newBrowser(nil)`.

- [ ] **Step 1: Write the tests.**

`TestNP4WholeApp`, twice: `app.WebApp` with web sign-in, and `bare` with `noClientID` (a connector-only app). Both list `connectorEntry("/mcp")` and a `Spec` route `GET /v1/me` whose handler counts its runs, over a `newSessionDB` with a list.

| Claims | `/v1/me` and `/mcp` |
|---|---|
| `ana.named@example.test` or `ANA.Named@Example.Test`, `true` | `200` from both; the handler and the tool each ran once |
| `other@example.test`, `true` | refused, `not on the list` |
| none; `email` `7`, `true`; `"\u212aim@example.test"`, `true` | refused, `no email` |
| `ana.named@example.test` with `"true"`, `false`, absent | refused, `not verified` |
| `other@example.test` in a token forged, expired or for another audience | `401`, no refusal line |

  Each refusal: neither count moves, zero statements over the app's life after `Reset()`, and one `auth: sign-in refused` line a request at `info` whose `kv` holds exactly `reason` and a non-empty `request_id`. In the log's `text()` and the bodies no address appears. With `allowed: "nobody@example.invalid"` and `allowedEnv: ""`, Ana's good token is refused with `not on the list`.

`TestNP7ListChange`, one `newWebAppBed`, restarted with `bed.build` over the same database. The routes of each build: `meRoute()`, `Page("/invite/{code}", &e2ePage{})`, `WebSignIn(&e2eResult{})`, `connectorEntry("/mcp")`. Ana is `user_01ANA`, Kim `user_01KIM`; `bed.fake.SetUser` before each sign-in; every address joins `bed.secret(address, "/auth/session")`, as written and lower-cased. "Out" is `401` `invalid token` on `GET /v1/me` with zero statements.

| # | List of the restart | Expected |
|---|---|---|
| 1 | none | Ana and Kim sign in |
| 2 | `Ana.Named@example.test, kim@example.test` | both cookies of 1 are out; both sign in again |
| 3 | `KIM@example.test,ana.named@example.test` | both cookies of 2 answer `200` |
| 4 | that of 2 and `lee@example.test` | both cookies of 2 are out; Kim signs in again |
| 5 | `kim@example.test` | Kim's cookie of 4 is out, and she signs in again to `200`; Ana's of 2 is out; Ana's token gets `wantNotServed`; a click on `/invite/abc?data=trip` with Ana's cookie of 2 goes to WorkOS (`bed.begin`) with zero statements, and `bed.script.all()` is empty; Ana's sign-in from `/auth/web/start?return=/trips` ends at `/signin?error=not_allowed&return=%2Ftrips` |
| 6 | that of 2 | Ana's cookie of 2 answers `200`; `POST /auth/signout-all` with it is `204`; then it is `401` |
| 7 | that of 2, then `kim@example.test`, Ana's rows deleted with `db.Delete(&auth.Session{}, "subject = ?", "user_01ANA")`, then that of 2 | a cookie Ana got at the start of 7 is `401` `invalid token` |

`TestNP8NoAddress`: with a list and with none, a bed that signs in a named person, refuses an unnamed one (list only) and answers `GET /auth/session`; `bed.problems()` is empty, and it is not when an address is planted in a log line.

- [ ] **Step 2: Run them.** `go test ./app -run 'NP' -count=1 -v`. They pass when Tasks 1-4 are right. Show each can fail: blank the list part of the check key's info, see `TestNP7ListChange` fail at row 2, and put it back.
- [ ] **Step 3: Run** the checks for `./app/...`.
- [ ] **Step 4: Commit** `app: whole-app tests of an app that serves only named people`.

---

### Task 6: The guides

Design: **The guides**, "Failure and rollback", "Scaling". Text only. Copy no real address: the placeholder is `nobody@example.invalid`.

**Files:** Modify `pkg/auth/CLAUDE.md`, `docs/BEST_PRACTICES.md`. (`authtest/CLAUDE.md` is Task 3's.)

- [ ] **Step 1: `pkg/auth/CLAUDE.md`.**
  - "Config": `AllowedEmails` in the struct with its three tags, a row for `auth_allowed_emails` (not required; none: anyone can sign in), and a passage "Only named people": how the string is split, the 100 and 320 bounds, case ignored but dots and `+` tags not, the three panics and where they come in the order of checks, the two startup lines. An app that must never be open commits `nobody@example.invalid` and sets the real list on the host, whose variable counts only when it is not empty. It applies to an app with only a connector too.
  - "WorkOS environment": **The token template**, its place (Authentication, Features, JWT Template) and its text `{"email": {{ user.email }}, "email_verified": {{ user.email_verified }}}`, added to what the template holds; saved once per environment, before the connector is connected; needed only with a list and bearer tokens. Without it every token is refused, named people's too, and `no email` on a connector call is the sign: save it and connect again. Every token then carries its person's address; take the two keys out once no deploy of the environment has a list.
  - "Contracts": check 5, after the signature: with a list, `403` `forbidden` `this account may not use this app`, no `WWW-Authenticate`, `ErrNotAllowed` from `Verify`; a bad token never gets that far. The ownership rule stays: the list says who gets in, not whose record it is.
  - "The flow", step 6: the fields decoded; a new step between the exchange and `SignedIn`: `Failed(not_allowed, data)` with no `SignedIn` and no session; the web app's sign-in now has four reasons that come from the callback, `not_allowed` among them.
  - "The caller", the lookup table's first row, and "The cookie": 64 characters, 32 random bytes and 16 check bytes, the key and its info string, the kind, that the row still holds the SHA-256 of the 32 bytes, and that a value that fails is refused with no slot and no query. Name `checkedValue` as what a test in the package uses for a cookie, and a real sign-in through `authtest.WorkOS` as what an app's test uses.
  - The secrets table, `auth_web_secret`: rotating it also ends every web session.
  - Logs: `auth: sign-in refused` with its three reasons, the two startup lines, and "never logged" gains the listed addresses. Say that a refused session value logs nothing.
  - "The exchange limit": it is WorkOS's own limit this stays under, the same in staging and production (500 writes in 10 s on `/user_management/*`, and 10 a minute per email on the exchange, https://workos.com/docs/reference/rate-limits, read 2026-12-26).
  - "Operations", a new entry **Changing the list**: every session made under another list is refused from the restart, so everyone signs in again; order and case change nothing. All at once they meet the exchange limit: at least 40 of 100 people see `unavailable` in the first minute, more when over 4 exchange at once, and trying again a minute later works. While an old process still runs, each clears the other's cookies. After taking someone off, confirm the new start's line and its count: a start that panics can leave the old process serving the old list. A release from before the list ignores it, so stop such a deploy, do not roll it back.
  - "A removed account": taking the person off the list refuses their sessions and tokens at the restart and deletes nothing. A list put back exactly as it was makes those sessions work again, a copied cookie's included, when last used under 7 days before; so run the `DELETE` before putting a person back. `POST /auth/signout-all` works only once they are back, and by then the copy does too. A new `auth_web_secret` ends everyone's.
- [ ] **Step 2: `docs/BEST_PRACTICES.md`**, "Sign-in (pkg/auth)": the optional `auth_allowed_emails` in the text, the struct and one sentence each on what it refuses, the placeholder and the token template; "A new page", item 4: `Failed` also gets `not_allowed` in an app with a list. Link to `pkg/auth/CLAUDE.md` for the rest.
- [ ] **Step 3: Check** each string against the code: `grep -rn "auth_allowed_emails\|not_allowed\|sign-in refused\|anyone can sign in" pkg/auth/*.go`, and `grep -n "43 characters\|32 bytes in unpadded" pkg/auth/CLAUDE.md` leaves only the `state`'s line.
- [ ] **Step 4: Commit** `docs: how an app serves only named people`.

---

### Task 7: Verification, then the PR (controlling session)

- [ ] **Step 1: `/code-review high`** on the branch; fix or answer each Important finding as `plugins/standard/rules.md` says.
- [ ] **Step 2: The full checks,** once, after the fixes, with `REQUIRE_POSTGRES=1`: `go build ./...`, `go vet ./...`, `gofmt -l .` (nothing), `go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...`, `make check-api`, `go test ./... -count=1 -race`. The timing tests of `pkg/mcp/mcptest` can miss their 10 s bound under load: run that package alone before calling it a failure.
- [ ] **Step 3: No forbidden change.** `git diff --name-only origin/main...HEAD` lists only `pkg/auth/`, `_test.go` files under `app/`, `docs/BEST_PRACTICES.md` and this plan. `git diff origin/main...HEAD -- '*_test.go' | grep -E '^\+.*\.Skip\('` prints nothing.
- [ ] **Step 4: The PR description:** one line `Design: docs/superpowers/specs/2026-12-26-named-people-design.md §1`, the `Review:` line, the departures below, and that the NP tests' zero counts ran in CI with Postgres.
- [ ] **Step 5: Hand on NL1; do not run it.** For thetraveler's hosting design and deploy issue: after the merge it moves its `go.mod`, declares the key with the placeholder, saves the template and sets `AUTH_ALLOWED_EMAILS`. NL1's order: connect the named account while the template is unsaved, and record it if the connect itself fails; save the template; wait for the connector to refresh its token and record whether it is accepted; then connect again. That design must also say how whoever runs trips L5 gets each account's token for `GET /v1/trips` without recording it; only the status goes on the issue. After the merge the sessions design's revision and the app client design's `not_allowed` words follow in their own loops.
- [ ] **Step 6: Before merging,** check this file against rules.md's plan lines and post what was checked.

---

## Coverage

| Design item | Task |
|---|---|
| **`auth_allowed_emails`** | 1; its effect on the check key 4 |
| **Who is named** | 1 (bounds), 2 (the rule) |
| **The token check**, **The token refusal**, **The refusal log line** | 2; whole app 5 |
| **The sign-in check**, **The fake WorkOS** | 3 |
| **The check value** | 4; list changes 5 |
| **Where an address may appear** | the leak checks of 1, 2, 3 and 5 |
| **The guides**, **The token template** | 6; `authtest` 3 |
| **The phone**, NP9 | not this PR: the sessions design's §2 |
| "Failure and rollback" | template missing: NP4's no-claims row (2, 5); no list: NP8 (1); Postgres down: NP6 (4); overlap, undoing: text in 6 |

| Test | Task | Test | Task |
|---|---|---|---|
| NP1 | 1 | NP5 | 2 (tokens), 3 (sign-ins), 4 (the old tests) |
| NP2, NP3 | 3 | NP6 | 4 |
| NP4 | 2 and 5 | NP7 | 5 |
| NP8 | 1 (lines), 5 (addresses) | NL1 | named in 7, not run |

| Carried here by the design review | Where |
|---|---|
| 320 and 321 bytes, a space, a control byte; claim and answer | 1 (list), 2, 3 |
| "44 characters" and "not base64url" from the 64-character length; any other length is `401` with zero statements | 4 |
| QLT-6, the exact bodies of the fake's tests | 3 |
| QLT-7, the raw value before `usableEmail` | ruling 6; 3 |
| SCL-4, INF-2, FUN-6 | 6 |
| The beds of `newSessionCookie` | 4, departure 4 |
| NP7, the row delete before putting a person back | 5, row 7 |
| NP4: `email_verified` false and absent, U+212A, 321 bytes | 2; the first three also 5 |
| NL1's order, and L5's token | 7 |

## Departures from the design

1. **`s1:` line numbers are stale.** Why: that build merged after more fixes. The hand-made cookies are now at pkg/auth/session_middleware_test.go:138, :158 and :590, session_shared_test.go:269, :276 and :326, session_helpers_test.go:381 and session_start_test.go:255; the sign-in keys in docs/BEST_PRACTICES.md are at :318-336 and :704-709.
2. **More assertions change than NP5 names.** Why: the fake's field is in three exact bodies (`wantUser`, `defaultUser`, `changedUser`), `TestS20NewID` also measures the value, and `TestS13SessionCap` also looks a session up by a bare id. Each changes only the expected value or how the cookie is made; none is weakened.
3. **Two old cases gain a statement count** ("no such session", "a session of another kind"). Why: a value refused by its check bytes gives the same `401`, so without the count they could pass and prove nothing.
4. **`app`'s `newSessionCookie` signs in through an `auth.Service` of its own, not through the app under test.** Why: the value depends only on the secret and the list, so it is as good there; its four callers, one of which has no web sessions at all, stay as they are. It is still a real sign-in through `authtest.WorkOS`.
5. **The guides give the sign-in burst as at least 40 of 100 in the first minute, not "the last 40".** Why: 4 in flight also refuses, so 40 is the least (SCL-4). The limit does not change.
6. **NP7 is run in `app` alone.** Why: it needs `/v1`, `/mcp`, a page and a restart on one database, which `webAppBed.build` gives; a second copy in `pkg/auth` would prove no more.
