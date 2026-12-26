# Letting only named people sign in

- Size: full
- Status: in review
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
  2. `email_verified` must be the JSON value `true`; if not, `not verified` (NP2, NP4).
  3. The address is lower-cased and looked up in the set of list entries, lower-cased the same way; if absent, `not on the list`. Dots and `+` tags are not folded (NP2).
- Fails: not named, with that reason, which only **The refusal log line** carries. No retry.
- Bounds: 320 bytes is the session row's email limit (`maxEmail`, s1:pkg/auth/session.go:22). `0x21`-`0x7e` is printable ASCII without the space.
- Applies: only with a list set.
- Tests: NP2, NP4.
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
- Fails: the web app's flow goes to `/signin?error=not_allowed&return=<path>` with no session cookie (NP2). A page's flow gets one `Failed(ctx, "not_allowed", data)` and no `SignedIn` (NP3).
- Bounds: the exchange's one WorkOS call, as today, and no statement.
- Applies: both flows of the web callback. A page's shared sign-in makes no exchange; **The check value** covers it.
- Tests: NP2, NP3.
- Sources: s1:pkg/auth/webcallback.go:114-174 (the callback), :254-259 (the answer's fields), :197-202 (`fail`), :179-184 (the shared sign-in's lookup); s1:pkg/auth/sessionroutes.go:64-70 (the path). WorkOS's user object requires both fields (https://workos.com/openapi.json, `UserlandUser`, read 2026-12-26).

**The check value** (in pkg/auth, the session id's encoding)
- Is: the session cookie's value: the 32 random bytes of today followed by 16 check bytes, in unpadded base64url, 48 × 4 / 3 = 64 characters. The check bytes are the first 16 of HMAC-SHA256 over the kind (`web`), a zero byte and the 32 random bytes.
- Inputs: its key, 32 bytes of HKDF-SHA256 from `auth_web_secret`, with the info string `simplegoapp auth check v1`, a newline, then the list's entries lower-cased, de-duplicated, sorted and joined by newlines (nothing, with no list).
- Does:
  1. `setSessionCookie` writes the longer value. The row still stores the SHA-256 of the 32 random bytes (NP2, NP5).
  2. `lookupSession` checks the length, the encoding and then the check bytes, in constant time, before it takes a slot or runs a statement (NP6).
  3. A change to who is on the list changes the key, so every session made before it is refused, a removed person's among them, with no read. Re-ordering the list or changing its case changes nothing (NP7).
- Fails: today's refusal, `401` `invalid token` with the cookie cleared (NP6).
- Bounds: 16 bytes: a guess succeeds with chance 2^-128. A value that was once real and has ended still costs one read, and only someone who was named when it was made can hold one.
- Applies: every app with `app.WebApp`, list or not.
- Tests: NP2, NP5, NP6, NP7.
- Sources: s1:pkg/auth/sessionmiddleware.go:78-80, :96-106, :156-166; s1:pkg/auth/sessionroutes.go:15, :123-125; s1:pkg/auth/config.go:18, :134 (the flow cookie's key, derived the same way with its own info string).

**The phone** (in pkg/auth, asked of the sessions design's §2; where the two differ, this design holds)
- Is: **The sign-in check** and **The check value** on that design's **`GET /auth/app/callback`**, its handoff code and its **App session token**.
- Inputs: the same as those two, with the kind `handoff` for the code and `app` for the id inside the token.
- Does:
  1. The callback makes the sign-in check after its exchange and before the handoff insert (NP9).
  2. The code takes the form of **The check value**, 64 characters, not 43, and the token `sgs1_` and that form, 5 + 64 = 69, not 48. Each is checked before a slot or a statement (NP9).
- Fails: not named: `303` to `<auth_app_redirect_uri>?error=not_allowed`. A code that fails its check: `400` `code is invalid or used`. A token that fails it: `401` `invalid token` (NP9).
- Bounds: the largest token request becomes 9 + 64 + 14 + 128 + 2 = 217 bytes, inside the 1,024 that **`POST /auth/app/token`** takes (the sessions design:390, :398).
- Applies: with `app.AppSignIn`.
- Tests: NP9.
- Sources: the sessions design:339-347, :372-386, :388-402. The phone client treats the token and the code as opaque strings, so only their lengths change.

**What a refused person sees** (wording)
- Is: on the web app's and the phone's sign-in screen: "This Google account can't use this app. Sign in with a different account.", with the sign-in button under it.
- Inputs: the reason `not_allowed`.
- Does: a page shows whatever the app's `Failed` returns for the reason (NP3). The API and the connector answer **The token refusal** (NP4).
- Fails: a client that does not know the reason: "Fit with existing features", the app client design's row.
- Bounds: None, because it is one sentence.
- Applies: with a list set.
- Tests: NP3, NP4. None for the sentence here, because the app client design owns that screen and its tests.
- Sources: None, because the words are new.

## Why

- Problem: sign-up is open (owner; docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md:174), so any WorkOS account's token passes today (pkg/auth/CLAUDE.md:92-94), and any well-shaped random session value costs one database read (s1:pkg/auth/sessionmiddleware.go:97-109).
- Why now: thetraveler's first deploy is for the owner alone. Its free database is suspended for the rest of the month once the plan's transfer or compute hours are used, which a stranger could do (https://raw.githubusercontent.com/neondatabase/website/main/content/docs/introduction/plans.md, read 2026-12-26, recorded in the trips design:448). Its WorkOS environment is "for development and testing only" (https://workos.com/docs/authkit/environments, read 2026-12-25, recorded in the sessions design:543). The trips design and the sessions design both hold that deploy until this exists.
- Success: NP1 to NP8 pass in CI, and NL1 passes on thetraveler's check deploy.

## Goals, non-goals, anti-goals

- Goal: with a list set, only a person on it gets a session or has a token accepted. Done: NP2, NP3, NP4, NL1.
- Goal: refusing an unnamed person's sign-in, an unnamed person's token or a made-up value runs no database statement. Done: NP2, NP4 and NP6 count zero.
- Goal: a person taken off the list is out at the next restart. Done: NP7.
- Goal: an app with no list serves the same people as today. Done: NP5.
- Non-goals: invitations, roles, a screen to manage the list, sharing a trip. What needs no caller today stays open to anyone: `/health`, the metadata paths, an `app.Page`, the web app's files. So does waking a sleeping host, whose start runs the migration; the trips design counts that cost.
- Anti-goals: an address shown where **Where an address may appear** ("Security") does not allow it. A mistake in the setup that lets everyone in without a sign, except the one "Failure and rollback" names (no list reaches the app).

## Fit with existing features

Every code change is in `pkg/auth`; `app`, `pkg/mcp`, `main.go`, `config.yml` and `api/v1/openapi.yml` do not change.

| Piece | Change | What callers see |
|---|---|---|
| `readConfig` (s1:pkg/auth/config.go:36) | reads **`auth_allowed_emails`** and derives the key of **The check value** | nothing without the key |
| `Verify` and `claims` (s1:pkg/auth/verify.go:33, :16), `serveBearer` (s1:pkg/auth/middleware.go:47) | **The token check** | a new error and **The token refusal**, only with a list |
| `exchange` (s1:pkg/auth/webcallback.go:271) and the callback's `end` (:114) | **The sign-in check** | a new `FailReason`, only with a list |
| `lookupSession`, `sessionHash` (s1:pkg/auth/sessionmiddleware.go:96, :156), `setSessionCookie` (s1:pkg/auth/sessionroutes.go:123) | **The check value** | every app with `app.WebApp`, list or not: the longer cookie value, and sessions issued before end once. Nothing is deployed, so nobody has one |
| The app client design (in review, a48a1a7) | asked to add `not_allowed` to its `SignInError` and the words of **What a refused person sees** to its sign-in screen | until it does, its screen reads the reason as `unavailable` (its **Sign-in on the web**) and says to try again in a minute: wrong words, same refusal |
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
- Is: text for **`auth_allowed_emails`**, **The token template**, **The check value**, the fake's new field, what rotating `auth_web_secret` now does, and "A removed account", which gains the list.
- Inputs: None, because it is text.
- Does: ships in the PR that ships what it describes ("Delivery").
- Fails: None, because nothing reads it at run time.
- Bounds: None, because it holds no limit of its own.
- Applies: to whoever deploys an app or extends `pkg/auth`.
- Tests: None, because a reviewer reads it in the PR.
- Sources: s1:pkg/auth/CLAUDE.md:196-200 (the secrets table), :520-522 ("A removed account"); docs/BEST_PRACTICES.md:688-694.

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

- A refused made-up value costs one HMAC: 0.7 µs and 568 bytes of garbage in the probe on this session's machine. At the server-limits design's 20 requests a second for one address (docs/superpowers/specs/2026-12-25-server-limits-design.md on branch `claude/sleepy-babbage-yagb39-server-limits`, ae060b6, :281) that is 20 × 0.7 = 14 µs of CPU a second; at ten times that, 140 µs. It cost one database read and one of 32 session slots (s1:pkg/auth/session.go:20).
- A refused token costs what an accepted one costs today, plus one lookup in the set of list entries, whose size **`auth_allowed_emails`** bounds, and no read.
- An unnamed person's sign-in still spends one of the 60 WorkOS exchanges an instance may start a minute (pkg/auth/weblimit.go:10-11). That limit breaks first, as today, and it delays sign-ins only.

## Infrastructure and dependencies

- No library or service is added. Cost: $0; the template is a setting of the WorkOS environment already in use.
- Secrets: none new. `auth_web_secret` now also keys **The check value**, so rotating it signs everyone out.

**`auth_allowed_emails`** (config key, read in pkg/auth)
- Is: a string, `yaml:"allowed_emails" config:"auth_allowed_emails" env:"AUTH_ALLOWED_EMAILS"`, in the deploying app's config struct. Default empty, which means no list.
- Inputs: addresses separated by commas, with spaces around each ignored. An address must be written as WorkOS holds it, dots included; that WorkOS's dashboard lists users by address is not verified, and `GET /auth/session` on a run with no list shows it either way.
- Does:
  1. Startup reads it into the set that **Who is named** uses, lower-cased and de-duplicated (NP1).
  2. With a list, startup logs `auth: only named people can sign in` at Info with `count`, the size of that set, and nothing else (NP8).
- Fails: startup panics, never quoting a value (NP1), on:
  - a value that is not a string: `auth: auth_allowed_emails must be a string`;
  - a blank entry, an entry outside the length and bytes of **Who is named**, or one without exactly one `@` and text on both sides: `auth: auth_allowed_emails entry <n> is not an email address`, counting from 1;
  - more entries than Bounds allows, repeats counted: `auth: auth_allowed_emails holds over 100 addresses`.
- Bounds: 100 entries, chosen here: 50 times the two people thetraveler's free database is sized for (the trips design:718), and at most 100 × 320 + 99 commas = 32,099 bytes before spaces, read once at startup.
- Applies: every app that sets it, one with only a connector and no `auth_client_id` included. An app that must never be open commits `nobody@example.invalid` as the value in `config.yml` and sets the real list on the host. The host's variable replaces it only when it is set and not empty, so a forgotten variable lets nobody in.
- Tests: NP1, NP5, NP8.
- Sources: app/config.go:40-51 (the tags, and when a variable replaces the value).

**The token template** (a WorkOS dashboard setting)
- Is: Authentication, Features, JWT Template, holding `{"email": {{ user.email }}, "email_verified": {{ user.email_verified }}}`.
- Inputs: None, because WorkOS fills in the user's own values.
- Does: puts the two claims of **The token check** in every token the environment issues. Whoever deploys saves it once per WorkOS environment, before the connector is connected (NL1).
- Fails: missing, or a token issued before it: "Failure and rollback".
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
- Bounds: one line a refused request. A value refused by **The check value** logs nothing, as today.
- Applies: with a list set.
- Tests: NP2, NP4, NP8.
- Sources: s1:pkg/auth/sessionmiddleware.go:78-80 (today's silent refusal).

## Failure and rollback

- The template is missing, or a token was issued before it: every token is refused, named people's too, while web sign-in works. Save the template and connect again; whether a refreshed token picks it up without that is not verified, and NL1 records it (NP4).
- No list reaches the app because the key is absent from its config struct, or the variable is missing with no committed placeholder: the app is open to everyone, as today. The placeholder closes the second, the startup line shows both, and NL1 catches either before anyone uses the deploy.
- WorkOS is down: tokens and sessions are checked offline as today, and new sign-ins end `unavailable`. Postgres is down: a refusal is unaffected (NP6), and the rest is as today.
- During a deploy the old process keeps the old list until the host stops it.
- Undoing the release: no data to undo. The release before it refuses the longer cookie value by length, so people sign in again (s1:pkg/auth/sessionmiddleware.go:157). It also ignores the list, so a deploy that relies on one is stopped, not rolled back past this change; thetraveler has no earlier deploy in use.

## How we'll know it works

In `pkg/auth` and `app` tests, with `authtest` and a Postgres whose calls are counted (`postgrestest.Hooked`, s1:pkg/postgres/postgrestest/hooked.go). "Zero statements" is that count. The list is `Ana.Named@example.test`.

- NP1: each bad value under **`auth_allowed_emails`**, Fails, panics with its exact message and without the value; spaces, mixed case and a repeated address are accepted.
- NP2, the web app's sign-in: `ana.named@example.test` gets a session and `GET /auth/session` answers `200`. Another address, the same without its dot, one with U+212A for a `k` in a list that has the `k`, `email_verified` false or absent, and no email each get `303` to `/signin?error=not_allowed&return=%2Ftrips`, no session cookie, one exchange, zero statements and one refusal line with its reason.
- NP3, a page's sign-in, with web sessions on and off: an unnamed person ends in one `Failed` with `not_allowed` and the page's data, `SignedIn` is never called, zero statements; a named one ends in `SignedIn`.
- NP4, whole app, on a `/v1` route and on `/mcp`: a named token gets `200` from both. An unnamed one, and tokens with no claims, `email_verified` as `"true"` and `email` as a number, get **The token refusal** with no `WWW-Authenticate` and one refusal line with its reason, neither handler nor tool runs, zero statements. A named claim under a bad signature gets `401`.
- NP5: with no list, tokens with each of NP4's claims pass, anyone signs in on the web, and the sessions build's own tests pass with only the cookie's length changed.
- NP6: a random 64-character value, a real one with any one character changed, one made for another kind and a 43-character one each get `401` and a cleared cookie with zero statements, also with every session slot held and with Postgres failing.
- NP7: two people sign in; the service is made again on the same database with one of them listed. The other's cookie gets `401` with zero statements and their token `403`; the one still listed signs in again. Made again with the same list in another order and case, a session still answers `200`.
- NP8: across NP1 to NP7 no listed or refused address appears where **Where an address may appear** does not allow it; the startup line holds the count.
- NP9, in the sessions design's §2 PR: NP2's, NP6's and NP7's cases for the phone callback, the handoff code and the `sgs1_` token.
- NL1, on thetraveler's check deploy, once, with two Google accounts, recorded on its deploy issue without a token or address: it is the trips design's L5, plus the named person's connector listing its tools, what Claude shows the unnamed one, and whether a token refreshed after the template was saved is accepted.
- A reviewer sees the CI run with Postgres and the NP tests' zero counts in it.

## Approaches

1. The email as a claim in the token, by a WorkOS JWT template. Picked: the list is checked the same way everywhere, with no table, no state and no order in which a person must sign in. It needs one dashboard step, and rests on a WorkOS page until NL1.
2. A table of admitted subjects, filled at web sign-in and loaded into memory at start. It needs no dashboard step. It adds a table, a startup load and a rule for removed rows; a named person's connector is refused until they have signed in on the web; a second instance does not see a new subject; and it rests on one account having the same subject on both paths, which is also not verified (the sessions design, "One caller id across kinds").
3. Turn sign-up off in WorkOS (https://workos.com/docs/authkit/invite-only-signup, read 2026-12-26). No code for part 1. It is one switch for the whole environment the owner's apps share, against the open sign-up the owner ruled; accounts that already exist stay in; and the app cannot tell it was turned back on.

## Delivery

- §1, one PR, after the sessions design's §1 merges: everything here but **The phone**, with NP1 to NP8 and **The guides**. It closes the web, bearer and connector ways in without waiting for the phone.
- §2, **The phone** with NP9, ships inside the sessions design's §2 PR, which carries a second `Design:` line naming this file and §2. `app.AppSignIn` does not merge without it.
- thetraveler then moves its go.mod to §1's merge commit, declares **`auth_allowed_emails`** with the placeholder, and its hosting design carries the two one-time steps, saving **The token template** and setting `AUTH_ALLOWED_EMAILS` on the host, and NL1.

## Decisions

- The first deploy in use is limited to a configured list of email addresses **(designer's call)**, delegated 2026-12-26. Why: WorkOS allows its staging environment for development and testing only ("Why"), and a deploy that serves only the owner, testing it, is read as staying inside that. Over: WorkOS production, which lets anyone be served but needs a payment method (the sessions design:543), against the owner's ruling of no card. Accepts: opening the app to anyone else means moving to production first.
- Size full **(designer's call)**. Why: plugins/standard/skills/system-design/SKILL.md:15 keeps short for a chore, a dependency bump, a docs-only change or another small change, and this one changes who is let in on every way in, with a config key, two checks and a new session value. Over: short, which would cut each section to one or two lines (plugins/standard/skills/system-design/template.md:8) and drop refusals a builder needs. Accepts: a longer document for one code PR.
- The email comes from a token claim **(designer's call)**. Why: "Approaches" 1. Over: the table of subjects, which costs what "Approaches" 2 lists. Accepts: a dashboard step that code cannot check, failing closed.
- The check key includes the list **(designer's call)**. Why: it is the only way here to refuse a removed person's session with no read, and it needs no second check after the lookup. Over: comparing the row's email after the read, which costs one read per replay. Accepts: adding or removing anyone signs everybody out once; signing in again is one tap, and the phone's saved trips stay readable (owner, 2026-12-03).
- Check bytes on the id **(designer's call)**. Why: 16 bytes and one HMAC, with the stored row unchanged. Over: keeping every live id in memory, which needs a load at start and breaks with two instances. Accepts: a longer cookie, and `auth_web_secret` rotation ending every session.
- The check value applies with or without a list **(designer's call)**. Why: the wasted read is there in every app with `app.WebApp`, and one format is simpler than two. Over: only with a list, which leaves the 32 session slots open to random values elsewhere. Accepts: sessions made on an earlier build end once.
- `403` without `WWW-Authenticate` for an unnamed token **(designer's call)**. Why: the token is valid and signing in again gives the same one; a `401` tells a connector client to do just that. Over: `401` `invalid token`, which hides that a list exists but sends that client round the same sign-in. Accepts: a stranger learns the app is limited to some people.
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
