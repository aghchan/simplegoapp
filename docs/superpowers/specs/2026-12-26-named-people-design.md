# Letting only named people sign in

- Size: short
- Status: in review
- From: thetraveler's trips design, "Before the app is opened to the public", 2(a) and 2(b) (thetraveler docs/superpowers/specs/2026-12-25-trips-design.md:713-717, read at bff0386), and docs/superpowers/specs/2026-12-25-app-sessions-design.md, **The check deploy**, Does 5; session https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

Paths are this repository at 284182b. `s1:` marks a path in the app sessions §1 build (branch `claude/sleepy-babbage-yagb39-app-sessions-s1`, commit 4e7e9d8, not yet on main), which this design builds on. "The sessions design" is docs/superpowers/specs/2026-12-25-app-sessions-design.md. "The probe" is the author's throwaway Go program of 2026-12-26, not committed, run with Go 1.25.0 and `golang-jwt` v5.3.1. WorkOS pages were read on 2026-12-26. "Delegated" marks a decision the coordinator of this work made under the owner's 2026-12-25 authority; the owner may overrule it.

## What we're building

1. An app can list the email addresses of the people it serves, in one config key. With the list set, everyone else is refused on every way in: the web app's session, a page's sign-in, a phone session, a bearer token on the API and the connector at `/mcp`. With no list, everyone who can sign in today still can.
2. A made-up session value, and later a made-up phone token or handoff code, is refused with arithmetic only, without a database read.

It is for whoever deploys an app on the framework, first the owner deploying thetraveler for themself.

## Why

- Problem: sign-up is open (owner; docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md:174), so any WorkOS account's token passes today (pkg/auth/CLAUDE.md:92-94), and any well-shaped random session value costs one database read (s1:pkg/auth/sessionmiddleware.go:97-109).
- Why now: thetraveler's first deploy is for the owner alone, on a free database whose month a stranger could use up and on a WorkOS environment meant for testing. Its trips design and the sessions design both hold that deploy until this exists.
- Success: NP1 to NP8 pass in CI, and NL1 passes on thetraveler's check deploy.

## Goals, non-goals, anti-goals

- Goal: with a list set, only a person on it gets a session or has a token accepted. Done: NP2, NP3, NP4, NL1.
- Goal: refusing an unnamed person's sign-in, an unnamed person's token or a made-up value runs no database statement. Done: NP2, NP4 and NP6 count zero.
- Goal: a person taken off the list is out at the next restart. Done: NP7.
- Goal: an app with no list serves the same people as today. Done: NP5.
- Non-goals: invitations, roles, a screen to manage the list, sharing a trip. What needs no caller today stays open to anyone: `/health`, the metadata paths, an `app.Page`, the web app's files. So does waking a sleeping host, whose start runs the migration; the trips design counts that cost.
- Anti-goals: an address from the list in a log line, an answer or a panic. A mistake in the setup that lets everyone in without a sign, except the one "Failure and rollback" names (no list reaches the app).

## Fit with existing features

Every code change is in `pkg/auth`; `app`, `pkg/mcp`, `main.go`, `config.yml` and `api/v1/openapi.yml` do not change.

| Piece | Change | What callers see |
|---|---|---|
| `readConfig` (s1:pkg/auth/config.go:36) | reads `auth_allowed_emails` ("Infrastructure and dependencies") and derives the check key (**The check value**) | nothing without the key |
| `Verify` (s1:pkg/auth/verify.go:33-86) and `claims` (:16) | **The token check** | a new error, `ErrNotAllowed`, only with a list. `serveBearer` (s1:pkg/auth/middleware.go:47) is its one caller outside tests, and both `Middleware()`, which guards the connector, and `SessionMiddleware()` go through it, so one check covers `/v1` and `/mcp` |
| `exchange` (s1:pkg/auth/webcallback.go:271) and the callback's `end` (:114) | **The sign-in check** | a new `FailReason`, `not_allowed`, only with a list |
| `lookupSession`, `sessionHash` (s1:pkg/auth/sessionmiddleware.go:96, :156), `setSessionCookie` (s1:pkg/auth/sessionroutes.go:123) | **The check value** | every app with `app.WebApp`, list or not: the cookie's value grows from 43 to 64 characters and sessions issued before end once. Nothing is deployed, so nobody has one. A page's shared sign-in (s1:pkg/auth/webcallback.go:179) uses the same lookup, so it needs no check of its own |
| `authtest.WorkOS` (s1:pkg/auth/authtest/workos.go:33) | its answer gains `"email_verified": true`; `SetUser` keeps its signature | nothing |
| The app client design (in review, a48a1a7) | asked to add `not_allowed` to its `SignInError` and the words below to its sign-in screen | until it does, its screen reads the reason as `unavailable` (its **Sign-in on the web**) and says to try again in a minute: wrong words, same refusal |
| The sessions design's §2, phone sign-in, approved and not built | **The phone**, below | the phone client treats its token and code as opaque strings, so only their lengths change |
| Guides: pkg/auth/CLAUDE.md, pkg/auth/authtest/CLAUDE.md, docs/BEST_PRACTICES.md's sign-in keys | the key, the WorkOS template, the check value, what rotating `auth_web_secret` now does, and "A removed account" (s1:pkg/auth/CLAUDE.md:520-522), which gains the list | text only |

No duplication: nothing in the repository gates who may sign in. The ownership rule (pkg/auth/CLAUDE.md:92-94) stays: the list says who gets in, not whose record it is.

**Who is named.** An address counts only when WorkOS gives it as a JSON string of 1-320 bytes, all in `0x21`-`0x7e`, beside `email_verified` as the JSON value `true`. It is lower-cased and looked up in the set of list entries, lower-cased the same way. Dots and `+` tags are not folded. Non-ASCII is refused before lower-casing because Go folds the Kelvin sign U+212A to `k` (the probe), which would let one address pass for another.

**The token check** (at the end of `Verify`, after the signature has passed)
- With a list, the token's `email` and `email_verified` claims must name a listed person; otherwise `Verify` returns `ErrNotAllowed`. A bad token is still `ErrInvalidToken` first, so a forged one learns nothing.
- The claims come from a WorkOS JWT template ("Infrastructure and dependencies"). WorkOS says a template renders into "every access token the environment issues through a user sign-in or consent flow", MCP clients' included, and lists neither name as reserved (https://workos.com/docs/authkit/jwt-templates). That is read, not tried; NL1 tries it.
- Both are decoded as raw JSON and read only with a list set. Typed fields would make a claim of another type fail the whole token, with no list too (the probe: `"email_verified":"true"` failed a `bool` field and passed a raw one).

**The sign-in check** (in the web callback, after the exchange and before `SignedIn`, the session insert or anything else)
- With a list, `exchange` reads `user.email` and `user.email_verified`, web sessions on or not; WorkOS's user object requires both (https://workos.com/openapi.json, `UserlandUser`).
- Not named: the web app's flow goes to `/signin?error=not_allowed&return=<path>` with no session cookie; a page's flow gets one `Failed(ctx, "not_allowed", data)` and no `SignedIn`. The exported constant is `FailNotAllowed`.

**The check value** (web sessions; both of "What we're building")
- The cookie's value becomes 32 random bytes followed by 16 check bytes, in unpadded base64url: 48 × 4 / 3 = 64 characters. The check bytes are the first 16 of HMAC-SHA256 over the kind (`web`), a zero byte and the 32 random bytes.
- The HMAC key is 32 bytes of HKDF-SHA256 from `auth_web_secret`, with the info string `simplegoapp auth check v1`, a newline, then the list's entries lower-cased, de-duplicated, sorted and joined by newlines (nothing, with no list).
- `lookupSession` checks the length, the encoding and then the check bytes, in constant time, before it takes a slot or runs a statement. A failure is today's refusal: `401` `invalid token`, cookie cleared (s1:pkg/auth/sessionmiddleware.go:78-80).
- So a change to who is on the list refuses every session made before it, a removed person's among them, with no read. Re-ordering the list or changing its case changes nothing.
- The row still stores the SHA-256 of the 32 random bytes.

**The phone** (asked of the sessions design's §2; where the two differ, this design holds)
- `GET /auth/app/callback` makes the sign-in check after the exchange and before the handoff insert; not named is `303` to `<auth_app_redirect_uri>?error=not_allowed`.
- The handoff code (kind `handoff`) and the id inside the `sgs1_` token (kind `app`) take the check value: the code is 64 characters, not 43, and the token 5 + 64 = 69, not 48. A code that fails the check is `400` `code is invalid or used`, and a token that fails it `401` `invalid token`, each before a slot or a statement. The largest token request becomes 9 + 64 + 14 + 128 + 2 = 217 bytes, inside that route's 1,024.

**What a refused person sees**
- Web app and phone, on the sign-in screen the app client design owns: "This Google account can't use this app. Sign in with a different account." The sign-in button stays under it.
- A page: whatever the app's `Failed` returns for `not_allowed`.
- The API and the connector: "API contract".

## API contract

`api/v1/openapi.yml`: None, because the refusal is the auth slot's, as its `401`s are. On `/v1` and `/mcp` alike, before any handler or tool runs, a verified token that names nobody on the list gets `403` problem+json, code `forbidden`, detail `this account may not use this app`, with no `WWW-Authenticate`. It repeats on every call. The connector has no other form for it: the auth slot already answers `/mcp` in problem+json (pkg/auth/middleware.go:37-59), and MCP gives `403` for "Invalid scopes or insufficient permissions" (https://raw.githubusercontent.com/modelcontextprotocol/modelcontextprotocol/main/docs/specification/2025-11-25/basic/authorization.mdx, "Error Handling", read 2026-12-26). What Claude shows for it is not verified; NL1 records it.

Go: `var ErrNotAllowed` and `const FailNotAllowed FailReason = "not_allowed"` are added to `pkg/auth`; `Service` gains no method, and its `Verify` comment names the new error.

## Data model and migrations

None: no table or column changes. A removed person's session rows, which hold their subject and email, stay until they expire and a later sign-in sweeps them (the sessions design, **Sweep**).

## Scaling

- A refused made-up value costs one HMAC: 0.7 µs and 568 bytes of garbage in the probe on this session's machine. At the server-limits design's 20 requests a second for one address (docs/superpowers/specs/2026-12-25-server-limits-design.md on branch `claude/sleepy-babbage-yagb39-server-limits`, ae060b6, :281) that is 14 µs of CPU a second; at ten times that, 140 µs. It cost one database read and one of 32 session slots (s1:pkg/auth/session.go:20).
- A refused token costs what an accepted one costs today, plus one lookup in a set of at most 100 entries, and no read.
- An unnamed person's sign-in still spends one of the instance's 60 WorkOS exchanges a minute (pkg/auth/CLAUDE.md, "The exchange limit"). That limit breaks first, as today, and it delays sign-ins only.

## Infrastructure and dependencies

- No library or service is added. Cost: $0; the template is a setting of the WorkOS environment already in use.
- Config key `auth_allowed_emails`: a string, `yaml:"allowed_emails"`, `env:"AUTH_ALLOWED_EMAILS"`; default empty, which means no list. Addresses are separated by commas, with spaces around each ignored. It works without `auth_client_id`, for an app that has only a connector.
  - Startup panics, never quoting a value, on: a value that is not a string (`auth: auth_allowed_emails must be a string`); a blank entry, one over 320 bytes, one with a byte outside `0x21`-`0x7e`, or one without exactly one `@` and text on both sides (`auth: auth_allowed_emails entry <n> is not an email address`, counting from 1); over 100 entries (`auth: auth_allowed_emails holds over 100 addresses`).
  - With a list, startup logs `auth: only named people can sign in` at Info with `count` and nothing else.
  - An app that must never be open commits `nobody@example.invalid` as the value in `config.yml` and sets the real list on the host. The host's variable replaces it only when it is set and not empty (app/config.go:47-51), so a forgotten variable lets nobody in.
- One-time steps, by whoever deploys, once per WorkOS environment, before the connector is connected:
  1. In the WorkOS dashboard, Authentication, Features, JWT Template, save `{"email": {{ user.email }}, "email_verified": {{ user.email_verified }}}`. An environment has one template, so an app sharing it needs no second one. That `email_verified` arrives as a JSON `true` is not verified; NL1 shows it.
  2. Set `AUTH_ALLOWED_EMAILS` on the host. The address must be written as WorkOS holds it, dots included; that its dashboard lists users by address is not verified, and `GET /auth/session` on a run with no list shows it either way.
- Secrets: none new. `auth_web_secret` now also keys the check value, so rotating it signs everyone out.

## Security

- Callers, with a list set: a named person on every route as today; an unnamed one only on what needs no caller ("Goals", non-goals). The decision uses only what WorkOS signed or answered over the server's own call, never a request field.
- Why the email must be verified: the start's address can be edited to leave Google out, and, as WorkOS puts it, "Some identity providers allow creating accounts with any email address" (https://workos.com/docs/authkit/identity-linking). WorkOS says "Email verification is always on" (https://workos.com/docs/authkit/email-verification); the check holds if that ever stops being true.
- Guessing a check value succeeds with chance 2^-128 a try. A value that was once real and has ended still costs one read, and only someone who was named when it was made can hold one.
- The refusal tells a caller only that their own account is not served.
- Personal data. The list: in the host's variables and the process's memory and environment; never in the repository, a log line, an answer or a panic (NP8). The email claim: inside every access token the environment issues from then on, so the connector's client holds the person's own address; the server reads it and keeps nothing.
- Each refusal by the token check or the sign-in check logs `auth: sign-in refused` at Info with `request_id` and `reason`: `no email` (missing, or not usable as **Who is named** says), `not verified` or `not on the list`. `no email` on a connector call means the template is missing. A refused made-up value logs nothing, as today.

## Failure and rollback

- The template is missing, or a token was issued before it: every token is refused, named people's too, while web sign-in works. Save the template and connect again; whether a refreshed token picks it up without that is not verified, and NL1 records it (NP4).
- No list reaches the app because the key is absent from its config struct, or the variable is missing with no committed placeholder: the app is open to everyone, as today. The placeholder closes the second, the startup line shows both, and NL1 catches either before anyone uses the deploy.
- WorkOS is down: tokens and sessions are checked offline as today, and new sign-ins end `unavailable`. Postgres is down: a refusal is unaffected (NP6), and the rest is as today.
- During a deploy the old process keeps the old list until the host stops it.
- Undoing the release: no data to undo. The release before it refuses 64-character cookies by length, so people sign in again (s1:pkg/auth/sessionmiddleware.go:157). It also ignores the list, so a deploy that relies on one is stopped, not rolled back past this change; thetraveler has no earlier deploy in use.

## How we'll know it works

In `pkg/auth` and `app` tests, with `authtest` and a Postgres whose calls are counted (`postgrestest.Hooked`, s1:pkg/postgres/postgrestest/hooked.go). "Zero statements" is that count. The list is `Ana.Named@example.test`.

- NP1: each bad value in "Infrastructure and dependencies" panics with its exact message and without the value; spaces, mixed case and a repeated address are accepted.
- NP2, the web app's sign-in: `ana.named@example.test` gets a session and `GET /auth/session` answers `200`. Another address, the same without its dot, one with U+212A for a `k` in a list that has the `k`, `email_verified` false or absent, and no email each get `303` to `/signin?error=not_allowed&return=%2Ftrips`, no session cookie, one exchange and zero statements.
- NP3, a page's sign-in, with web sessions on and off: an unnamed person ends in one `Failed` with `not_allowed` and the page's data, `SignedIn` is never called, zero statements; a named one ends in `SignedIn`.
- NP4, whole app, on a `/v1` route and on `/mcp`: a named token gets `200` from both. An unnamed one, and tokens with no claims, `email_verified` as `"true"` and `email` as a number, get the `403` of "API contract" with no `WWW-Authenticate`, neither handler nor tool runs, zero statements. A named claim under a bad signature gets `401`.
- NP5: with no list, tokens with each of NP4's claims pass, anyone signs in on the web, and the sessions build's own tests pass with only the cookie's length changed.
- NP6: a random 64-character value, a real one with any one character changed, one made for another kind and a 43-character one each get `401` and a cleared cookie with zero statements, also with every session slot held and with Postgres failing.
- NP7: two people sign in; the service is made again on the same database with one of them listed. The other's cookie gets `401` with zero statements and their token `403`; the one still listed signs in again. Made again with the same list in another order and case, a session still answers `200`.
- NP8: across NP1 to NP7 no listed or refused address appears in a log line, a panic or an answer, but for a named person's own in `GET /auth/session`; the startup line holds the count.
- NP9, in the sessions design's §2 PR: NP2's, NP6's and NP7's cases for the phone callback, the handoff code and the `sgs1_` token.
- NL1, on thetraveler's check deploy, once, with two Google accounts, recorded on its deploy issue without a token or address: it is the trips design's L5, plus the named person's connector listing its tools, what Claude shows the unnamed one, and whether a token refreshed after the template was saved is accepted.
- A reviewer sees the CI run with Postgres and the NP tests' zero counts in it.

## Approaches

1. The email as a claim in the token, by a WorkOS JWT template. Picked: the list is checked the same way everywhere, with no table, no state and no order in which a person must sign in. It needs one dashboard step, and rests on a WorkOS page until NL1.
2. A table of admitted subjects, filled at web sign-in and loaded into memory at start. It needs no dashboard step. It adds a table, a startup load and a rule for removed rows; a named person's connector is refused until they have signed in on the web; a second instance does not see a new subject; and it rests on one account having the same subject on both paths, which is also not verified (the sessions design, "One caller id across kinds").
3. Turn sign-up off in WorkOS (https://workos.com/docs/authkit/invite-only-signup). No code for part 1. It is one switch for the whole environment the owner's apps share, against the open sign-up the owner ruled; accounts that already exist stay in; and the app cannot tell it was turned back on.

## Delivery

- §1, one PR, after the sessions design's §1 merges: everything here but **The phone**, with NP1 to NP8 and the guides. It closes the web, bearer and connector ways in without waiting for the phone.
- §2, **The phone** with NP9, ships inside the sessions design's §2 PR, which carries a second `Design:` line naming this file and §2. `app.AppSignIn` does not merge without it.
- thetraveler then moves its go.mod to §1's merge commit, declares the key with the placeholder, and its hosting design carries the two one-time steps and NL1.

## Decisions

- The first deploy in use is limited to a configured list of email addresses, and that is what keeps it inside WorkOS staging's testing use (delegated, 2026-12-26).
- Size short **(designer's call)**. Why: one config key, one check used in two places and one check value, all in `pkg/auth`, with no table, endpoint or dependency. Over: a full design, which adds the element shape for the same panel. Accepts: a lens may ask for detail the shape would have forced.
- The email comes from a token claim **(designer's call)**. Why: "Approaches" 1. Over: the table of subjects, which costs what "Approaches" 2 lists. Accepts: a dashboard step that code cannot check, failing closed.
- The check key includes the list **(designer's call)**. Why: it is the only way here to refuse a removed person's session with no read, and it needs no second check after the lookup. Over: comparing the row's email after the read, which costs one read per replay. Accepts: adding or removing anyone signs everybody out once; signing in again is one tap, and the phone's saved trips stay readable (owner, 2026-12-03).
- Check bytes on the id **(designer's call)**. Why: 16 bytes and one HMAC, with the stored row unchanged. Over: keeping every live id in memory, which needs a load at start and breaks with two instances. Accepts: a longer cookie, and `auth_web_secret` rotation ending every session.
- The check value applies with or without a list **(designer's call)**. Why: the wasted read is there in every app with `app.WebApp`, and one format is simpler than two. Over: only with a list, which leaves the 32 session slots open to random values elsewhere. Accepts: sessions made on an earlier build end once.
- `403` without `WWW-Authenticate` for an unnamed token **(designer's call)**. Why: the token is valid and signing in again gives the same one; a `401` tells a connector client to do just that. Over: `401` `invalid token`, which hides that a list exists. Accepts: a stranger learns the app is limited to some people.
- Addresses match exactly but for ASCII case **(designer's call)**. Why: the list then means what it says for every mail provider. Over: ignoring dots for Gmail, which is one provider's rule and a second way for two addresses to be equal. Accepts: a list entry with a dot out of place refuses its owner until it is corrected.
- One comma-separated string **(designer's call)**. Why: an `env:` field must be a string (app/config.go:43-45), and addresses belong on the host, not in a committed file. Over: a YAML list, which no host variable could set. Accepts: an address with a comma in it cannot be listed.
- A malformed list stops startup **(designer's call)**. Why: skipping an entry could leave the list empty, which means open. Over: logging and going on. Accepts: a typo keeps the deploy down until it is fixed.
- The refusal screen does not force Google's account chooser **(designer's call)**. Why: asking for it at every start would add a tap to the owner's one-tap sign-in. Over: `provider_query_params` with a prompt (https://workos.com/docs/reference/authkit/authentication/get-authorization-url). Accepts: a person signed in to one Google account may be sent straight back with the same refusal until they switch at Google.

## Left to the builder

- The names of unexported functions and fields, and where the set of addresses lives on `service`.
- Whether the check bytes are added in `startSession` or where the cookie is written.
- The wording of the guides.

## Design review

Panel: BLD, GOAL, QLT, SCL, INF, SEC, FUN. Why: a short design in which every section those lenses own but "Data model and migrations" and the contract file has content; it changes no screen, since the sign-in screen that shows the new reason is the app client design's.
