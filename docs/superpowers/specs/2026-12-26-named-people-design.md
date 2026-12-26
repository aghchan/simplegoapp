# Letting only named people sign in

- Size: full
- Status: approved 2026-12-26
- From: thetraveler's trips design, "Before the app is opened to the public", 2(a) and 2(b) (thetraveler docs/superpowers/specs/2026-12-25-trips-design.md:713-717, read at bff0386), and docs/superpowers/specs/2026-12-25-app-sessions-design.md, **The check deploy**, Does 5; session https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

Paths are this repository at 284182b. `s1:` marks a path in the app sessions §1 build (branch `claude/sleepy-babbage-yagb39-app-sessions-s1`, commit 4e7e9d8, not yet on main), which this design builds on. "The sessions design" is docs/superpowers/specs/2026-12-25-app-sessions-design.md; "the trips design" is the file "From" names, at bff0386. "The probe" is the author's throwaway Go program of 2026-12-26, not committed, run with Go 1.25.0 and `golang-jwt` v5.3.1. "Delegated" marks a decision the coordinator of this work made under the owner's 2026-12-25 authority; the owner may overrule it.

## What we're building

1. An app can list the email addresses of the people it serves, in one config key. With the list set, everyone else is refused on every way in: the web app's session, a page's sign-in, a phone session, a bearer token on the API and the connector at `/mcp`. With no list, everyone who can sign in today still can.
2. A made-up session value, and later a made-up phone token or handoff code, is refused with arithmetic only, without a database read.

It is for whoever deploys an app on the framework, first the owner deploying thetraveler for themself.

**Who is named** (a rule, in pkg/auth)
- Is: whether an email that WorkOS gives belongs to a person on the list (**`auth_allowed_emails`**).
- Inputs: two raw JSON values, `email` and `email_verified`, from a verified token or from the exchange's answer.
- Does:
  1. `email` must be a JSON string of 1-320 bytes, all in `0x21`-`0x7e`; if not, the reason is `no email` (NP2, NP4).
  2. `email_verified` must be the JSON value `true`; if not, `not verified`. A value of another type is this refusal and never a failed decode (NP2, NP4, NP5).
  3. The address is lower-cased and looked up in the set of list entries, lower-cased the same way; if absent, `not on the list`. Dots and `+` tags are not folded (NP2).
- Fails: not named, with that reason, which only **The refusal log line** carries. No retry (NP2, NP4).
- Bounds: 320 bytes is the session row's email limit (`maxEmail`, s1:pkg/auth/session.go:22). `0x21`-`0x7e` is printable ASCII without the space.
- Applies: only with a list set.
- Tests: NP2, NP4, NP5.
- Sources: the probe: Go's lower-casing folds the Kelvin sign U+212A to `k`, which would let one address pass for another; so non-ASCII is refused before it.

**The token check** (in pkg/auth, `Verify`)
- Is: `Verify`'s last step, and `var ErrNotAllowed`, the exported error it adds. `Service` gains no method; `Verify`'s comment names the error.
- Inputs: the token's `email` and `email_verified` claims, put there by **The token template**.
- Does: with a list, and once the signature has passed, applies **Who is named** to the two claims. `serveBearer` answers `ErrNotAllowed` with **The token refusal** (NP4). The claims are decoded as raw JSON and read only with a list set (NP5).
- Fails: not named: `ErrNotAllowed` (NP4). A bad token is `ErrInvalidToken` before this step, so a forged one learns nothing (NP4).
- Bounds: None, because it adds one set lookup and no call.
- Applies: every bearer token. `serveBearer` is `Verify`'s one caller outside tests, and both `Middleware()`, which guards the connector, and `SessionMiddleware()` go through it, so one check covers `/v1` and `/mcp`.
- Tests: NP4, NP5, NL1.
- Sources: s1:pkg/auth/verify.go:16, :33-86; s1:pkg/auth/middleware.go:33, :47-63; s1:pkg/auth/sessionmiddleware.go:52. The probe, for raw decoding: `"email_verified":"true"` failed a typed `bool` field, and with it the whole token, and passed a raw one.

**The sign-in check** (in pkg/auth, the web callback)
- Is: a step between the exchange and everything after it, and `const FailNotAllowed FailReason = "not_allowed"`, exported.
- Inputs: `user.email` and `user.email_verified` from the exchange's answer, read with web sessions on or off.
- Does: with a list, applies **Who is named** before `SignedIn`, the session insert or anything else (NP2, NP3).
- Fails: the web app's flow goes to `/signin?error=not_allowed&return=<path>` with no session cookie (NP2). A page's flow gets one `Failed(ctx, "not_allowed", data)` and no `SignedIn`, and the page shows what the app's `Failed` returns (NP3).
- Bounds: the exchange's one WorkOS call, as today, and no statement.
- Applies: both flows of the web callback. A page's shared sign-in makes no exchange; **The check value** covers it.
- Tests: NP2, NP3, NP5.
- Sources: s1:pkg/auth/webcallback.go:114-174 (the callback), :254-259 (the answer's fields), :197-202 (`fail`), :179-184 (the shared sign-in's lookup); s1:pkg/auth/sessionroutes.go:64-70 (the path). WorkOS's user object requires both fields (https://workos.com/openapi.json, `UserlandUser`, read 2026-12-26).

**The check value** (in pkg/auth, the session id's encoding)
- Is: the session cookie's value: the 32 random bytes of today followed by 16 check bytes, in unpadded base64url, 48 × 4 / 3 = 64 characters. The check bytes are the first 16 of HMAC-SHA256 over the kind (`web`), a zero byte and the 32 random bytes.
- Inputs: its key, 32 bytes of HKDF-SHA256 from `auth_web_secret`, with the info string `simplegoapp auth check v1`, a newline, then the list's entries lower-cased, de-duplicated, sorted and joined by newlines (nothing, with no list).
- Does:
  1. `setSessionCookie` writes the longer value. The row still stores the SHA-256 of the 32 random bytes (NP2, NP5).
  2. `lookupSession` checks the length, the encoding and then the check bytes, in constant time, before it takes a slot or runs a statement (NP6).
  3. A change to who is on the list changes the key, so while the new list holds, every session made under another is refused, a removed person's among them, with no read. Re-ordering the list or changing its case changes nothing (NP7).
  4. Refusing deletes no row, so a list put back exactly as it was makes a session made under it work again when that session was last used under 7 days before (`webIdle`, s1:pkg/auth/session.go:15), a copied cookie's included. What ends sessions for good is what does today. The row delete under "A removed account" and a new `auth_web_secret`, which ends everyone's, work while the person is off the list, so when a cookie may have been copied the deployer deletes the person's rows before putting them back. `POST /auth/signout-all` needs the person's own live session, so it works only once they are back, and by then the copy works too (NP7).
- Fails: today's refusal, `401` `invalid token` with the cookie cleared (NP6).
- Bounds: 16 bytes: a guess succeeds with chance 2^-128. A value that was once real and has ended still costs one read, and only someone who was named when it was made can hold one.
- Applies: every app with `app.WebApp`, list or not.
- Tests: NP2, NP5, NP6, NP7.
- Sources: s1:pkg/auth/sessionmiddleware.go:78-80, :96-106, :156-166; s1:pkg/auth/sessionroutes.go:15, :101-106 (sign-out needs a session), :123-125; s1:pkg/auth/config.go:18, :134 (the flow cookie's key, derived the same way with its own info string).

**The phone** (in pkg/auth, built in the sessions design's §2 once that design's revision points here: "Delivery")
- Is: **The sign-in check** and **The check value** on that design's **`GET /auth/app/callback`**, its handoff code and its **App session token**.
- Inputs: the same as those two, with the kind `handoff` for the code and `app` for the id inside the token.
- Does:
  1. The callback makes the sign-in check after its exchange and before the handoff insert (NP9).
  2. The code takes the form of **The check value**, 64 characters, and the token is `sgs1_` and that form, 5 + 64 = 69. Each is checked before a slot or a statement (NP9).
  3. `Handoff.CodeHash` stays the SHA-256 of the code's 32 random bytes, as the session row's hash is (NP9).
- Fails: not named: `303` to `<auth_app_redirect_uri>?error=not_allowed`. A code that fails its check: `400` `code is invalid or used`. A token that fails it: `401` `invalid token` (NP9).
- Bounds: the largest token request becomes 9 + 64 + 14 + 128 + 2 = 217 bytes, inside the 1,024 that **`POST /auth/app/token`** takes (the sessions design:390, :398).
- Applies: with `app.AppSignIn`.
- Tests: NP9.
- Sources: the sessions design:339-347, :372-386, :388-402. The phone client treats the token and the code as opaque strings, so only their lengths change.

## Why

- Problem: sign-up is open (owner; docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md:174), so any WorkOS account's token passes today (pkg/auth/CLAUDE.md:92-94), and any well-shaped random session value costs one database read (s1:pkg/auth/sessionmiddleware.go:97-109).
- Why now: thetraveler's first deploy is for the owner alone. Its free database is suspended for the rest of the month once the plan's transfer or compute hours are used, which a stranger could do (https://raw.githubusercontent.com/neondatabase/website/main/content/docs/introduction/plans.md, read 2026-12-26, recorded in the trips design:448). Its WorkOS environment is "for development and testing only" (https://workos.com/docs/authkit/environments, read 2026-12-25, recorded in the sessions design:543).
- What still holds that deploy after this ships: the owner's own yes to staging, which the sessions design's Does 5 and L4 look for ("Decisions"); the trips design's other preconditions (:712-723); and the rest of the sessions design's **The check deploy**.
- Success: §1 is done when NP1 to NP8 pass in CI and NL1 passes on thetraveler's check deploy, and §2 when NP9 passes. That says this piece is done, not that the deploy may go out.

## Goals, non-goals, anti-goals

- Goal: with a list set, only a person on it gets a session or has a token accepted. Done: NP2, NP3, NP4 and NL1, and NP9 for the phone.
- Goal: refusing an unnamed person's sign-in, an unnamed person's token or a made-up value runs no database statement. Done: NP2, NP4, NP6 and, for the phone, NP9 count zero.
- Goal: a person taken off the list is out from the next restart for as long as they are off it. Done: NP7, and NP9 for the phone.
- Goal: an app with no list serves the same people as today. Done: NP5.
- Non-goals: invitations, roles, a screen to manage the list, sharing a trip. What needs no caller today stays open to anyone: `/health`, the metadata paths, an `app.Page`, the web app's files. So does waking a sleeping host, whose start runs the migration; the trips design counts that cost.
- Anti-goals: an address shown where **Where an address may appear** ("Security") does not allow it. A mistake in the setup that lets everyone in without a sign.

## Fit with existing features

Every code change is in `pkg/auth`; `pkg/mcp`, `main.go`, `config.yml` and `api/v1/openapi.yml` do not change, and in `app` only test helpers do.

| Piece | Change | What callers see |
|---|---|---|
| `readConfig` (s1:pkg/auth/config.go:36) | reads **`auth_allowed_emails`** and derives the key of **The check value** | without the key, only the startup line |
| `Verify` and `claims` (s1:pkg/auth/verify.go:33, :16), `serveBearer` (s1:pkg/auth/middleware.go:47) | **The token check** | a new error and **The token refusal**, only with a list |
| `exchange` (s1:pkg/auth/webcallback.go:271) and the callback's `end` (:114) | **The sign-in check** | a new `FailReason`, only with a list |
| `lookupSession`, `sessionHash` (s1:pkg/auth/sessionmiddleware.go:96, :156), `setSessionCookie` (s1:pkg/auth/sessionroutes.go:123) | **The check value** | every app with `app.WebApp`, list or not: the longer cookie value, and sessions issued before end once. Nothing is deployed, so nobody has one |
| The sessions build's tests that make a cookie from a bare 32-byte id (s1:app/webapp_helpers_test.go:137-156; s1:pkg/auth/session_helpers_test.go:366, session_middleware_test.go:137, :157, :541, session_shared_test.go:229, :236, :286) | in `pkg/auth` they take the value from the code that makes it, so the other-kind, phone-session and unknown-id cases still reach the row, and the two with web sessions off still show that a good cookie is not read; `app`'s helper, which cannot, signs in through `authtest.WorkOS` and then sets the row's times. What hashes a cookie to find its row hashes only the first 32 decoded bytes (s1:app/webapp_helpers_test.go:318-324, s1:pkg/auth/session_signin_test.go:194) | an app's own test gets a cookie the same way, by signing in |
| The app client design (in review; docs/superpowers/specs/2026-12-25-app-client-design.md at 8075294) | asked to add `not_allowed` to its `SignInError` (that file, :162) and, on its sign-in screens, "This Google account can't use this app. Sign in with a different account." above the button | until it does, its screens read the reason as `unavailable` (that file, :284, :330) and say to try again in a minute: wrong words, same refusal |
| The sessions design's §2, phone sign-in, approved and not built | **The phone** | that element's lengths and answers |

No duplication: nothing in the repository gates who may sign in. The ownership rule (pkg/auth/CLAUDE.md:92-94) stays: the list says who gets in, not whose record it is.

**The fake WorkOS** (in pkg/auth/authtest)
- Is: `authtest.WorkOS`, whose exchange answer gains `"email_verified": true` beside `id` and `email`. `SetUser(id, email)` keeps its signature.
- Inputs: None, because the new field is constant.
- Does: answers the field on every exchange (NP2).
- Fails: None, because its checks do not change.
- Bounds: test only.
- Applies: full sign-in flows. An answer with the field false, absent or of another type is scripted with `pkg/auth`'s own `fakeWorkOS`.
- Tests: NP2.
- Sources: s1:pkg/auth/authtest/workos.go:33-36, :54, :125; s1:pkg/auth/web_helpers_test.go:74.

**The guides** (pkg/auth/CLAUDE.md, pkg/auth/authtest/CLAUDE.md, docs/BEST_PRACTICES.md's sign-in keys)
- Is: text for **`auth_allowed_emails`**, **The token template**, **The token refusal** and `ErrNotAllowed` among the bearer answers, `not_allowed` among the callback's steps and reasons, the new log lines, **The check value** in the cookie's format, the fake's new field, what rotating `auth_web_secret` now does, and "A removed account", which gains the list and **The check value**, Does 4, the delete before putting a person back included.
- Inputs: None, because it is text.
- Does: ships in the PR that ships what it describes ("Delivery").
- Fails: None, because nothing reads it at run time.
- Bounds: None, because it holds no limit of its own.
- Applies: to whoever deploys an app or extends `pkg/auth`.
- Tests: None, because a reviewer reads it in the PR.
- Sources: s1:pkg/auth/CLAUDE.md:70-90 (the bearer answers), :196-200 (the secrets table), :232-254 (the callback's steps), :328-335 and :489-502 (the log lines), :396-403 (the cookie), :520-522 ("A removed account"); docs/BEST_PRACTICES.md:688-694.

## API contract

`api/v1/openapi.yml`: None, because the refusal is the auth slot's, as its `401`s are.

**The token refusal** (in pkg/auth, `serveBearer`)
- Is: `403` problem+json, code `forbidden`, detail `this account may not use this app`, with no `WWW-Authenticate`.
- Inputs: `ErrNotAllowed` from **The token check**.
- Does: answers on `/v1` and `/mcp` alike, before any handler or tool runs, and again on every call (NP4).
- Fails: None, because it is itself the failure. What Claude shows for it is not verified; NL1 records it.
- Bounds: None, because it is one fixed answer.
- Applies: with a list set.
- Tests: NP4, NL1.
- Sources: `apierror.Forbidden` (pkg/http/apierror/apierror.go:23). The connector has no other form for it: the auth slot already answers `/mcp` in problem+json (pkg/auth/middleware.go:37-59), and MCP gives `403` for "Invalid scopes or insufficient permissions" (https://raw.githubusercontent.com/modelcontextprotocol/modelcontextprotocol/main/docs/specification/2025-11-25/basic/authorization.mdx, "Error Handling", read 2026-12-26).

## Data model and migrations

None: no table or column changes. A removed person's session rows, which hold their subject and email, stay until they expire and a later sign-in sweeps them (the sessions design, **Sweep**).

## Scaling

- A refused made-up value costs one HMAC: 0.7 µs and 568 bytes of garbage in the probe on this session's machine. At the 20 requests a second for one address that the server-limits design sets once it is built (docs/superpowers/specs/2026-12-25-server-limits-design.md on branch `claude/sleepy-babbage-yagb39-server-limits`, ae060b6, :281) that is 20 × 0.7 = 14 µs of CPU a second; at ten times that, 140 µs. It cost one database read and one of 32 session slots (s1:pkg/auth/session.go:20).
- A refused token costs what an accepted one costs today, plus one lookup in the set of list entries, whose size **`auth_allowed_emails`** bounds, and **The refusal log line**, and no read. That design's address rate counts it on `/v1`. Nothing counts it on `/mcp`, where that design leaves a token that fails the check uncounted because it reaches no handler that queries and takes no place (:347); the same is accepted here for the same reason.
- An unnamed person's sign-in still spends one of the 60 WorkOS exchanges an instance may start a minute, 4 at once (pkg/auth/weblimit.go:9-11). That limit breaks first, as today, and it delays sign-ins only.
- A list change makes every named person sign in again, and until they do they cannot use the app. At the bound of 100 people, all signing in within one minute, the last 40 meet `unavailable` until the next. thetraveler's design load of 10 people (the server-limits design:281), more than the two its free database is sized for (**`auth_allowed_emails`**, Bounds), needs 10 × 2 = 20 exchanges with each on web and phone.

## Infrastructure and dependencies

- No library or service is added. Cost: $0 expected; the template is a setting of the WorkOS environment already in use, and staging is "Free for testing. Only production environments are billed" (https://workos.com/pricing, read 2026-12-26). That page does not mention JWT templates, so that one is free is not verified; saving it for NL1 with no billing step verifies it.
- Secrets: none new. `auth_web_secret` now also keys **The check value**; for what rotating it does, see that element's Does 4.

**`auth_allowed_emails`** (config key, read in pkg/auth)
- Is: a string, `yaml:"allowed_emails" config:"auth_allowed_emails" env:"AUTH_ALLOWED_EMAILS"`, in the deploying app's config struct. Default empty. Only an absent key or a string of no bytes means no list.
- Inputs: any other value is split at its commas, and the spaces around each entry are then dropped, so a value of only spaces is one blank entry. An address must be written as WorkOS holds it, dots included; that WorkOS's dashboard lists users by address is not verified, and `GET /auth/session` on a run with no list shows it either way.
- Does:
  1. Startup reads it into the set that **Who is named** uses, lower-cased and de-duplicated (NP1).
  2. Startup logs which state holds: with a list, `auth: only named people can sign in` at Info with `count`, the size of that set, and nothing else; with none, `auth: anyone can sign in` at Warn (NP8).
- Fails: startup panics, never quoting a value (NP1), on:
  - a value that is not a string: `auth: auth_allowed_emails must be a string`;
  - a blank entry, an entry outside the length and bytes of **Who is named**, or one without exactly one `@` and text on both sides: `auth: auth_allowed_emails entry <n> is not an email address`, counting from 1;
  - more entries than Bounds allows, repeats counted: `auth: auth_allowed_emails holds over 100 addresses`.
- Bounds: 100 entries, chosen here: 50 times the two people thetraveler's free database is sized for (the trips design:718), and at most 100 × 320 + 99 commas = 32,099 bytes before spaces, read once at startup.
- Applies: every app that sets it, one with only a connector and no `auth_client_id` included. An app that must never be open commits `nobody@example.invalid` as the value in `config.yml` and sets the real list on the host. The host's variable replaces it only when it is set and not empty, so an unset or empty variable lets nobody in.
- Tests: NP1, NP4, NP5, NP8.
- Sources: app/config.go:40-51 (the tags, and when a variable replaces the value).

**The token template** (a WorkOS dashboard setting)
- Is: Authentication, Features, JWT Template, holding `{"email": {{ user.email }}, "email_verified": {{ user.email_verified }}}`; the two keys are added to whatever the template already holds.
- Inputs: None, because WorkOS fills in the user's own values.
- Does: puts the two claims of **The token check** in every token the environment issues. Whoever deploys saves it once per WorkOS environment, before the connector is connected (NL1).
- Fails: missing, or a token issued before it: "Failure and rollback" (NP4).
- Bounds: one template for an environment, so an app sharing it needs no second one.
- Applies: to a deploy with a list that serves the connector or bearer tokens.
- Tests: NL1.
- Sources: https://workos.com/docs/authkit/jwt-templates, read 2026-12-26: a template renders into "every access token the environment issues through a user sign-in or consent flow", MCP clients' included, and neither name is listed as reserved. That is read, not tried, and that `email_verified` arrives as a JSON `true` is not verified; NL1 shows both.

## Security

- Callers, with a list set: a named person on every route as today; an unnamed one only on what needs no caller ("Goals, non-goals, anti-goals", non-goals). The decision uses only what WorkOS signed or answered over the server's own call, never a request field.
- Why the email must be verified: the start's address can be edited to leave Google out, and, as WorkOS puts it, "Some identity providers allow creating accounts with any email address" (https://workos.com/docs/authkit/identity-linking, read 2026-12-26). WorkOS says "Email verification is always on" (https://workos.com/docs/authkit/email-verification, read 2026-12-26); the check holds if that ever stops being true.
- The refusal tells a caller only that their own account is not served.

**Where an address may appear** (a rule, in pkg/auth)
- Is: an address, on the list or refused, is never in a log line, a panic or an answer, with one exception: a signed-in person's own in `GET /auth/session`, as today.
- Inputs: the list, the two claims and the exchange's answer.
- Does: the list stays in the host's variables and the process's memory and environment; only the placeholder is ever committed. The email claim is inside every access token the environment issues once **The token template** is saved, so the connector's client holds the person's own address; the server reads the claim and keeps nothing of it (NP8).
- Fails: None, because it is a rule that a test holds.
- Bounds: None, because it holds no limit.
- Applies: with or without a list.
- Tests: NP8.
- Sources: s1:pkg/auth/sessionroutes.go:74-85 (the exception).

**The refusal log line** (in pkg/auth)
- Is: `auth: sign-in refused` at Info, with `request_id` and `reason`: `no email`, `not verified` or `not on the list`.
- Inputs: the reason from **Who is named**.
- Does: one line for each refusal by **The token check** or **The sign-in check** (NP2, NP4). `no email` on a connector call means the template is missing.
- Fails: None, because a log line has no failure of its own.
- Bounds: at most one line a refused request: the logger writes the first 100 lines of one message a second and 1 in 100 after (`zap.NewProduction`, pkg/logger/service.go:17; `NewProductionConfig`, go.uber.org/zap v1.28.0, config.go:162). A value refused by **The check value** logs nothing, as today.
- Applies: with a list set.
- Tests: NP2, NP4, NP8.
- Sources: s1:pkg/auth/sessionmiddleware.go:78-80 (today's silent refusal).

## Failure and rollback

- The template is missing, or a token was issued before it: every token is refused, named people's too, while web sign-in works. Save the template and connect again; whether a refreshed token picks it up without that is not verified, and NL1 records it (NP4).
- No list reaches the app because the key is absent from its config struct, or the variable is missing with no committed placeholder: the app is open to everyone, as today, and every start says so at Warn (NP8). The placeholder closes the second.
- WorkOS is down: tokens and sessions are checked offline as today, and new sign-ins end `unavailable`. Postgres is down: a refusal is unaffected (NP6), and the rest is as today.
- During a deploy the old process keeps the old list until the host stops it. After a list change, while both run, each refuses the other's cookies and clears them (s1:pkg/auth/sessionmiddleware.go:78-80), so a person may have to sign in again once the old one has stopped. That is accepted.
- Undoing the release: no data to undo. The release before it refuses the longer cookie value by length, so people sign in again (s1:pkg/auth/sessionmiddleware.go:157). It also ignores the list, so a deploy that relies on one is stopped, not rolled back past this change; thetraveler has no earlier deploy in use. The two keys of **The token template** are taken out once no deploy of that environment has a list; until then every token goes on carrying its person's address.

## How we'll know it works

In `pkg/auth` and `app` tests, with `authtest` and a Postgres whose calls are counted (`postgrestest.Hooked`, s1:pkg/postgres/postgrestest/hooked.go). "Zero statements" is that count. The list is `Ana.Named@example.test, kim@example.test` unless a line says otherwise.

- NP1: each bad value under **`auth_allowed_emails`**, Fails, panics with its exact message and without the value. Among them: only spaces and a lone comma, each set through `AUTH_ALLOWED_EMAILS` over a committed placeholder (entry 1); a trailing comma (entry 2); 101 entries, repeats counted. 100 entries start. Spaces around an entry, mixed case and a repeated address are accepted. One panic also runs with no `auth_client_id`.
- NP2, the web app's sign-in: `ana.named@example.test` and `ANA.Named@Example.Test` each get a session and `200` from `GET /auth/session`. Another address, Ana's without its dot, Kim's with U+212A for its `k`, `email_verified` false, absent, `"true"` or `1`, and no email each get `303` to `/signin?error=not_allowed&return=%2Ftrips`, no session cookie, one exchange, zero statements and one refusal line with its reason.
- NP3, a page's sign-in, with web sessions on and off: an unnamed person ends in one `Failed` with `not_allowed` and the page's data, `SignedIn` is never called, zero statements; a named one ends in `SignedIn`.
- NP4, whole app, on a `/v1` route and on `/mcp`, with web sign-in on and again with no `auth_client_id`: a named token, its address in lower case or with capitals, gets `200` from both. An unnamed one, and tokens with no claims, `email_verified` as `"true"` and `email` as a number, get **The token refusal** with no `WWW-Authenticate` and one refusal line with its reason, neither handler nor tool runs, zero statements. An unnamed claim in a token that is forged, expired or for another audience gets `401` and no refusal line. With a committed placeholder and an empty `AUTH_ALLOWED_EMAILS`, the named token is refused too.
- NP5: with no list, tokens with each of NP4's claims pass, and an exchange answer with each of NP2's `email_verified` values signs in. The sessions build's own tests pass with cookies made as "Fit with existing features" says; the only assertions that change are the value's length and that a bare 43-character value is refused with zero statements.
- NP6: a random 64-character value, a real one with any one character changed, one made for another kind and a 43-character one each get `401` and a cleared cookie with zero statements, also with every session slot held and with Postgres failing.
- NP7: the service is made again and again on one database, and the cookies of the one before are used. Going from no list to a list, adding an address and taking one off each end every earlier session, a still-listed person's too: `401`, zero statements, and that person signs in again. The person taken off also gets `403` for their token on `/v1` and `/mcp`, and their cookie on a page's sign-in link goes on to WorkOS with zero statements and no `SignedIn`. The same list in another order and case keeps a session. With the earlier list put back, their first cookie answers `200`, and `401` after their `POST /auth/signout-all`.
- NP8: across NP1 to NP7 no listed or refused address appears where **Where an address may appear** does not allow it; a start with a list writes its line with the count, and one without, its key absent or present and empty, writes the Warn line.
- NP9, in the sessions design's §2 PR: NP2's, NP6's and NP7's cases for the phone callback, the handoff code and the `sgs1_` token.
- NL1, on thetraveler's check deploy, once, with two Google accounts, recorded on its deploy issue without a token or address: it is the trips design's L5 (:643), plus the startup line with its count, the named person's connector listing its tools, what Claude shows the unnamed one, and whether a token refreshed after the template was saved is accepted.
- A reviewer sees the CI run with Postgres and the NP tests' zero counts in it.

## Approaches

1. The email as a claim in the token, by a WorkOS JWT template. Picked: the list is checked the same way everywhere, with no table, no state and no order in which a person must sign in. It needs one dashboard step, and rests on a WorkOS page until NL1.
2. A table of admitted subjects, filled at web sign-in and loaded into memory at start. It needs no dashboard step. It adds a table, a startup load and a rule for removed rows; a named person's connector is refused until they have signed in on the web; a second instance does not see a new subject; and it rests on one account having the same subject on both paths, which is also not verified (the sessions design, "One caller id across kinds").
3. Turn sign-up off in WorkOS (https://workos.com/docs/authkit/invite-only-signup, read 2026-12-26). No code for part 1. It goes against the open sign-up the owner ruled; accounts that already exist stay in; and the app cannot tell it was turned back on.
4. A configured list of WorkOS user ids, checked against `Identity.Subject`. The least code: no template, no `email_verified` rule, no address in a token. A person has no id until WorkOS holds an account for them, so naming someone takes that account first, then a copied id and a restart; the ids are inferred to change at a move to production (the sessions design:544), so the list would then name nobody; and it rests on the same unverified identity as 2. An address is known beforehand and is the same in both environments.

## Delivery

- §1, one PR, after the sessions design's §1 merges: everything here but **The phone**, with NP1 to NP8 and **The guides**. It closes the web, bearer and connector ways in without waiting for the phone.
- A revision of the sessions design, through its own loop and in its own design PR, after this design's PR merges. §1's code may merge before it. It makes that design's §2 Delivery line name this file, its §2 and NP9 and say that §2 needs this §1 merged first; adds **The sign-in check** to **`GET /auth/app/callback`**; and corrects the code's and the token's lengths to those of **The phone** wherever they are stated, N3, N5, N6 and N7 included. For the rest of **The phone** it points here.
- §2, **The phone** with NP9, ships inside the sessions design's §2 PR, which carries a second `Design:` line naming this file and §2. That build is dispatched, and its PR opened, only once §1's code and the revision are both merged.
- The app client design, still in review, takes its row of "Fit with existing features" in its own loop before it is approved, tested with its other reasons (its K4 and K9), and its code ships the words. §1 does not wait for it.
- After §1, thetraveler moves its go.mod to §1's merge commit, declares **`auth_allowed_emails`** with the placeholder, and its hosting design carries the two one-time steps, saving **The token template** and setting `AUTH_ALLOWED_EMAILS` on the host, and NL1.

## Decisions

- delegated 2026-12-25: the sessions design is led to **The phone** by a small revision of its own, not by this design's PR or a code PR **(owner)**. "Delivery" has its content and order. Why: a design PR's only file is its design, a code PR never edits one, and an approved design changes only through its own loop (plugins/standard/skills/system-design/SKILL.md, Sign-off and Revisions; plugins/standard/rules.md); without it a builder following that approved design would give an unnamed account a working phone session. Over: carrying the phone's text there, which makes two sources of one rule. Accepts: one more short review loop and design PR, which holds up phone sign-in only. Answers BLD-1 and QLT-2.
- delegated 2026-12-25: thetraveler's first deploy in use runs on WorkOS staging as the next line says, and that line stays a delegated one, never the owner's own, so by itself it does not satisfy the sessions design's Does 5 or L4 **(owner)**. The coordinator puts that one question to the owner at sign-off. Their own yes is written as the **(owner)** line here if it comes by then, otherwise in the hosting design's "Decisions", and thetraveler's deploy issue names it. Accepts: one yes from the owner before that deploy; it blocks neither this design's approval nor its build, and on a no the deploy waits for production and its payment method with this code unchanged. Answers GOAL-1 and BLD-3.
- thetraveler's first deploy in use runs on WorkOS staging, with a list that holds only the owner's own addresses **(designer's call)**, delegated 2026-12-26. Why: its only user is the owner trying out their own app, which is read as the development and testing WorkOS allows staging for ("Why"), and everyone else is refused on every way in. Over: WorkOS production, which lets anyone be served but needs a payment method (the sessions design:543), against the owner's ruling of no card. Accepts: opening the app to anyone else means moving to production first; accounts are made again at that move, and the design that makes it compares the two subjects and either carries the trips over or puts their loss to the owner.
- Size full **(designer's call)**. Why: plugins/standard/skills/system-design/SKILL.md:15 keeps short for a chore, a dependency bump, a docs-only change or another small change, and this one changes who is let in on every way in, with a config key, two checks and a new session value. Over: short, which would cut each section to one or two lines (plugins/standard/skills/system-design/template.md:8) and drop refusals a builder needs. Accepts: a longer document for one code PR.
- The email comes from a token claim **(designer's call)**. Why: "Approaches" 1. Over: the table of subjects, which costs what "Approaches" 2 lists. Accepts: a dashboard step that code cannot check, failing closed.
- No list means open **(designer's call)**. Why: sign-up is open by the owner's ruling ("Why"), and an app that has no list today keeps working. Over: requiring a list or a written opt-out, which stops such an app at its next framework bump. Accepts: a deploy that loses its key opens, and the Warn line at each start is the sign.
- At most 100 addresses **(designer's call)**. Why: the working under **`auth_allowed_emails`**, Bounds. Over: no cap, which leaves a list changed by restart to stand in for invitations, a non-goal. Accepts: an app for more named people needs another design.
- The check key includes the list **(designer's call)**. Why: one HMAC a request refuses a removed person with no read. Over: the person's address in the HMAC, tried against each entry, which keeps everyone else signed in at a list change but costs up to 100 HMACs a signed-in request (100 × 0.7 = 70 µs) and a second form of the value for an app with no list, which has no address to try. Accepts: adding or removing anyone signs everybody out once; signing in again is one tap, and the phone's saved trips stay readable (owner, 2026-12-03).
- Taking a person off the list refuses their sessions and deletes none **(designer's call)**. Why: a refusal then needs no statement, and what ends a session for good exists already (**The check value**, Does 4). Over: a column with each row's key mark and a delete of the others at a sign-in, which adds a migration and does nothing if nobody signs in between the two changes. Accepts: a copied cookie works again once its person is put back, unless the deployer first deletes their rows (**The check value**, Does 4).
- Check bytes on the id **(designer's call)**. Why: 16 bytes and one HMAC, with the stored row unchanged. Over: keeping every live id in memory, which needs a load at start and breaks with two instances. Accepts: a longer cookie, and `auth_web_secret` rotation ending every session.
- The check value applies with or without a list **(designer's call)**. Why: the wasted read is there in every app with `app.WebApp`, and one format is simpler than two. Over: only with a list, which leaves the 32 session slots open to random values elsewhere. Accepts: what "Fit with existing features", the row for **The check value**, says of sessions issued before.
- `403` without `WWW-Authenticate` for an unnamed token **(designer's call)**. Why: the token is valid and signing in again gives the same one; a `401` tells a connector client to do just that. Over: `401` `invalid token`, which hides that a list exists but sends that client round the same sign-in. Accepts: a stranger learns the app is limited to some people, and can repeat the refusal on `/mcp` uncounted ("Scaling").
- Addresses match exactly but for ASCII case **(designer's call)**. Why: the list then means what it says for every mail provider. Over: ignoring dots for Gmail, which is one provider's rule and a second way for two addresses to be equal. Accepts: a list entry with a dot out of place refuses its owner until it is corrected.
- One comma-separated string **(designer's call)**. Why: an `env:` field must be a string (app/config.go:43-45), and addresses belong on the host, not in a committed file. Over: a YAML list, which no host variable could set. Accepts: an address with a comma in it cannot be listed.
- A malformed list stops startup **(designer's call)**. Why: skipping an entry could leave the list empty, which means open. Over: logging and going on, which can open the app without a sign. Accepts: a typo keeps the deploy down until it is fixed.
- The refusal screen does not force Google's account chooser **(designer's call)**. Why: asking for it at every start would add a tap to the owner's one-tap sign-in. Over: `provider_query_params` with a prompt (https://workos.com/docs/reference/authkit/authentication/get-authorization-url, read 2026-12-26). Accepts: a person signed in to one Google account may be sent straight back with the same refusal until they switch at Google.

## Left to the builder

- The names of unexported functions and fields, and where the set of addresses lives on `service`.
- Whether the check bytes are added in `startSession` or where the cookie is written.
- The wording of the guides.

## Design review

Panel: BLD, GOAL, QLT, SCL, INF, SEC, FUN. Why: a short design in which every section those lenses own but "Data model and migrations" and the contract file has content; it changes no screen, since the sign-in screen that shows the new reason is the app client design's.

Round 1:
Pre-check: 10 found, 10 fixed
- BLD-1 Nothing leads the builder of the sessions design's §2 to The phone: owner: delegated 2026-12-25: a small revision of the sessions design, in its own loop and design PR, names this file, its §2 and NP9, adds the sign-in check to the phone callback and corrects the two lengths; the sessions §2 build waits for it and for this §1
- BLD-2 NP5 cannot hold: the old tests build 43-character cookies by hand: revised Fit with existing features, How we'll know it works
- BLD-3 The first-deploy decision does not meet the sessions design's (owner) gate: owner: delegated 2026-12-25: the first deploy in use runs on WorkOS staging for the owner alone, as a delegated line that states Does 5's three points; the owner's own yes is asked for at sign-off and that deploy waits for it
- BLD-4 The 100-address cap and open-when-no-list are choices not listed: revised Decisions
- GOAL-1 The deploy this is for stays held: no owner line names its WorkOS environment: owner: delegated 2026-12-25: the first deploy in use runs on WorkOS staging for the owner alone, as a delegated line that states Does 5's three points; the owner's own yes is asked for at sign-off and that deploy waits for it
- GOAL-2 A list of only spaces can open the app silently while every goal and test passes: revised Infrastructure and dependencies, How we'll know it works
- GOAL-3 The anti-goal exempts the likeliest open-app mistake, which one startup line would close: revised Goals, non-goals, anti-goals, Infrastructure and dependencies, Failure and rollback, How we'll know it works
- GOAL-4 The refusal words are listed as built, but no part ships them: revised What we're building, Fit with existing features, Delivery
- GOAL-5 The phone is promised in both features but no goal or success line measures it: revised Why, Goals, non-goals, anti-goals
- GOAL-6 "The only way here" to refuse a removed person with no read is not the only way: revised Decisions
- GOAL-7 The no-code alternative is refused partly for a cost with no source: revised Approaches
- QLT-1 Existing tests forge cookies from raw ids, so the check value breaks them; NP5 says only the length changes: revised Fit with existing features, How we'll know it works
- QLT-2 The approved sessions design keeps the 43 and 48 character rules; no step amends it: owner: delegated 2026-12-25: a small revision of the sessions design, in its own loop and design PR, names this file, its §2 and NP9, adds the sign-in check to the phone callback and corrects the two lengths; the sessions §2 build waits for it and for this §1
- QLT-3 A configured list of WorkOS user ids, which needs no token template, is not weighed: revised Approaches
- QLT-4 The guides list misses new behaviour that pkg/auth/CLAUDE.md documents: revised Fit with existing features
- QLT-5 The change asked of the app client design has no owner or delivery step: revised What we're building, Fit with existing features, Delivery
- SCL-1 'One line a refused request' is false under load: the framework logger samples: revised Security
- SCL-2 Refused-token cost omits the log line and has no rate bound on /mcp: revised Scaling, Decisions
- SCL-3 Sign-in load after a list change is not worked against 60 a minute and 4 in flight: revised Scaling
- INF-1 Shared WorkOS JWT template: merge with an existing one and removal on rollback are not stated: revised Infrastructure and dependencies, Failure and rollback
- SEC-1 Restoring an earlier list brings its old sessions back to life, stolen ones included: revised What we're building, Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Decisions
- SEC-2 No rate limit is stated for refused tokens on /mcp, where the server-limits design counts nothing: revised Scaling, Decisions
- SEC-3 An app with no list starts open and logs nothing; only a missing line shows it: revised Infrastructure and dependencies, Failure and rollback
- FUN-1 NP5 cannot hold: existing tests forge cookies without check bytes, and some would pass while proving nothing: revised Fit with existing features, How we'll know it works
- FUN-2 NP7 does not prove the list-change behaviour on every way in: revised How we'll know it works
- FUN-3 No test runs a list without auth_client_id, the connector-only app: revised How we'll know it works
- FUN-4 Odd email_verified values at the exchange are tested with no list by nothing: revised What we're building, How we'll know it works
- FUN-5 During a deploy overlap, one process clears the other's session cookies: revised Failure and rollback
Test note: NP1: add a value of only spaces or a lone comma, so that it panics as a blank entry and is never read as no list (which would open the app).: added NP1
Test note: NP2: the U+212A case needs a second list with a `k`; `Ana.Named@example.test` has none.: added NP2
Test note: NP1: name a value of only spaces and one of only commas among the bad values, each set through AUTH_ALLOWED_EMAILS over a committed placeholder, and expect the panic for entry 1.: added NP1
Test note: NP5 or NP8: a start with no list logs whatever line the design settles on for an open app; if it settles on none, assert that the named-people line is absent.: added NP8
Test note: NP2/NP7: a page's shared sign-in (share in webcallback.go) with a cookie made before a list change calls no SignedIn and runs no statement.: added NP7
Test note: NP5: an app-package test reaches a guarded route with a cookie obtained through a real sign-in, not a hand-built id.: added NP5
Test note: NP1: a list of exactly 100 entries starts, and 101, repeats counted, panics.: added NP1
Test note: NP7: add a restored list. Sign in under list A+B, restart with A, restart with A+B, then replay the first cookies and assert the outcome the design settles on.: added NP7
Test note: NP1: include a value holding only spaces and one with a trailing comma, so neither is read as an empty list, which means open.: added NP1
Test note: NP4: assert that an unnamed claim in an expired token or one for another audience gets 401, not 403, and writes no refusal line.: added NP4
Test note: NP3: cover a page's shared sign-in with a session cookie made under a different list: it must fall through to WorkOS with zero statements and no SignedIn call.: added NP7
Test note: NP2: check the 320/321-byte email boundary and a byte outside 0x21-0x7e other than U+212A (a space), from both the exchange answer and a token claim.: declined: an address wrongly passed there still has to be on the list, whose entries meet the same bounds, so nobody unnamed gets in; a fair test, carried to the plan
Test note: NP1: exactly 100 entries start and 101 panic; a value of only spaces or a trailing comma behaves as stated.: added NP1
Test note: NP1/NP4: a committed placeholder in config.yml with an empty AUTH_ALLOWED_EMAILS still refuses an otherwise valid token.: added NP4

Round 2:
Pre-check: 6 found, 6 fixed
- SEC-4 Signing out everywhere once back leaves a window; deleting the rows first leaves none: revised What we're building, Fit with existing features, Decisions
Test note: NP8: run the no-list start twice, once with the key absent from the config map and once with it present and empty, and expect the Warn line both times.: added NP8
Test note: s1 session_middleware_test.go TestS5CookieCaller: build '44 characters' and 'not base64url' from the 64-character length. A 43-character '!' value would be refused by length, so the encoding check would go untested.: declined: a 64-character value that does not decode cannot carry the right check bytes, so it is refused even without the encoding check; a fair test, carried to the plan
Test note: s1 session_shared_test.go:286 and session_middleware_test.go:541 (web sessions off) need values with good check bytes too. With a bare id they pass even if the cookie is wrongly read, at least on the page sign-in path.: added NP5
Test note: NP2/NP4: add a claim with capitals (ANA.Named@Example.Test) that is accepted. With only lower-case claims, a build that lower-cases the list but not the claim passes.: added NP2, NP4
Test note: NP2/NP4: an email of 320 bytes on the list is accepted, one of 321 is 'no email', and one holding a space or a control byte is 'no email'.: declined: such an address passes only if it is on the list, whose entries meet the same bounds, so nobody unnamed gets in; a fair test, carried to the plan

Round 3:
Pre-check: 3 found, 3 fixed
- QLT-6 The fake WorkOS's new field breaks two exact-body tests that the design says will not change: noted: right, and it changes no shipped code: the field is constant, so the build updates those expected bodies (s1:pkg/auth/authtest/workos_test.go:94, authtest/fakeworkos/main_test.go:55-56) and the `fakeworkos` command gains the field with its body unchanged; carried to the plan as a correction to NP5
- QLT-7 The callback already reads and bounds the answer's email (usableEmail), which the section does not name: noted: Who is named, Does 1, sets the stricter bytes and The sign-in check runs with sessions on or off, so a builder who follows them cannot use `usableEmail` for the check; that the check runs on the raw value before it is carried to the plan
- SCL-4 The sign-in burst after a list change is understated: 4 in flight also refuses, and the phone doubles it: noted: right, 40 is the least (s1:pkg/auth/weblimit.go:59) and 100 people on web and phone need 200 exchanges, at least 4 minutes; the limit and the retry stay as designed; the wording is carried to the plan
- INF-2 WorkOS staging is used as a free tier with its limits unstated: noted: WorkOS gives one set of request limits for staging and production, among them 500 writes in 10 seconds on `/user_management/*` and 10 a minute per email or challenge ID on the exchange (https://workos.com/docs/reference/rate-limits, read 2026-12-26), and this design adds no WorkOS call; the line is carried to the plan
- FUN-6 A list change that fails startup can leave the old process serving the old list: noted: "Failure and rollback" says the old process keeps the old list until the host stops it, and the code built is the same either way; what thetraveler's host does when a start fails is not verified; carried to the plan: The guides say to confirm the new start's line and its count after taking a person off
Test note: NP5 says only the value-length and bare-43 assertions change, but wantUser (s1:pkg/auth/authtest/workos_test.go:92-98) compares the fake's exact body; its expected JSON must gain "email_verified":true.: declined: closing sweep; it changes an expected body and no shipped code; right, carried to the plan with QLT-6
Test note: newSessionCookie's callers (s1:app/webapp_test.go:219-225, :265, :449) use a closed WorkOS port by default; the sign-in based helper needs those beds to serve authtest.WorkOS, then set the expired row's times.: declined: closing sweep; "Fit with existing features" already has the helper sign in through `authtest.WorkOS` and set the row's times; the beds to change are carried to the plan
Test note: NP5: the expected answer bodies in pkg/auth/authtest/workos_test.go (wantUser) and authtest/fakeworkos/main_test.go (defaultUser, changedUser) gain email_verified true.: declined: closing sweep; it changes expected bodies and no shipped code; right, carried to the plan with QLT-6
Test note: NP7: also cover the remedy the design tells the deployer to use. Take the person off the list, delete their auth_sessions rows, put the earlier list back, and expect their old cookie to get 401. Today NP7 only proves the signout-all path.: declined: closing sweep; a value whose row is gone is refused today, and no code is added for it; a fair test, carried to the plan
Test note: NP4: add a listed address with email_verified false, and one with it absent, on /v1 and /mcp. Its bad-verified case names only the string "true".: declined: closing sweep; NP2 holds both cases for the same rule, Who is named; a fair test, carried to the plan
Test note: NP4: add a token whose email is Kim's with U+212A, and NP2 or NP4 a claim of 321 bytes, expecting reason 'no email'.: declined: closing sweep; NP2 holds the U+212A case for the same rule, and 321 bytes is never on the list; a fair test, carried to the plan
Test note: NL1: 'a token refreshed after the template was saved' needs a connector connected while the template is unsaved, but The token template says to save it before connecting. Write the order: connect, save, wait for the refresh. Record it if the connect itself fails.: declined: closing sweep; the order is a step of the check and changes no code; right, carried to the plan
Test note: NL1 (trips L5) sends a WorkOS token on GET /v1/trips. Say how whoever runs it gets that token for each account without recording it.: declined: closing sweep; L5 and its steps are the trips design's; the gap is fair and is carried to the plan and thetraveler's hosting design, which carries NL1
Test note: Rollback: the older release's refusal of a 64-character cookie can be held by a test that a value of any length other than the current one gets 401 with zero statements (NP6 covers 43).: declined: closing sweep; the older release already refuses by length (s1:pkg/auth/sessionmiddleware.go:157), and its own test covers 42 and 44 characters (s1:pkg/auth/session_middleware_test.go:107-108); a fair test for the new length, carried to the plan

Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 3
