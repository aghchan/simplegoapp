# pkg/auth — sign-in tokens and web sessions

Verifies bearer tokens from an external authorization server (WorkOS) and
serves the protected-resource metadata document that tells clients where to
sign in. Signs people in on the web through WorkOS and, in an app that lists
`app.WebApp`, keeps one row per session. Vendor and JWT types never leak:
callers see `Service`.

## Expected flow

Register `auth.NewService` in the service slice in main.go. Construction reads
config and panics on a misconfiguration; startup fetches nothing.

## Config

None of these is a secret, so they are committed in `config.yml` and
overridden in `local.yml`. The exception is `auth_allowed_emails`: a real list
is set on the host, because people's addresses are never committed. An app
declares them in its config struct under these `config:` names:

```go
type Config struct {
    Auth struct {
        Provider string `yaml:"provider" config:"auth_provider"`
        Issuer   string `yaml:"issuer"   config:"auth_issuer"`
        Resource string `yaml:"resource" config:"auth_resource"`
        JWKSURL  string `yaml:"jwks_url" config:"auth_jwks_url"`

        AllowedEmails string `yaml:"allowed_emails" config:"auth_allowed_emails" env:"AUTH_ALLOWED_EMAILS"`
    } `yaml:"auth"`
}
```

| key | required | default | meaning |
|---|---|---|---|
| `auth_provider` | yes | none | `workos`; empty or unknown panics |
| `auth_issuer` | yes | none | the authorization server's issuer: an absolute URL, no trailing `/` |
| `auth_resource` | yes | none | this API's absolute URL: the token audience and the metadata `resource` |
| `auth_jwks_url` | no | `<auth_issuer>/oauth2/jwks` | where the signing key set is fetched; when set, an absolute URL |
| `auth_allowed_emails` | no | none: anyone can sign in | the only people the app serves: email addresses separated by commas |

An absolute URL is a lower-case `http://` or `https://`, a host, a port from
1 to 65535 if any, and no userinfo, `?` or `#`. Construction runs these checks
in order and the first failure is the panic: `auth_provider` empty or
unknown; `auth_issuer` empty, not absolute
(`auth: auth_issuer must be an absolute URL`), ending in `/`;
`auth_resource` empty, not absolute
(`auth: auth_resource must be an absolute URL`); `auth_jwks_url` set and not
absolute (`auth: auth_jwks_url must be an absolute URL`); then, in production
(`ENV=PRODUCTION`), `auth_issuer`, `auth_resource` and `auth_jwks_url` in that
order, a value not starting with `https://`
(`auth: in production <key> must start with https://`); then
`auth_allowed_emails` (below); then the web keys ("Web sign-in").

### Only named people

With `auth_allowed_emails` set, everyone not on it is refused at the web app's
sign-in, a page's sign-in, a bearer token on the API and the connector. It
applies to an app with only a connector and no `auth_client_id` too.

Only an absent key or a string of no bytes means no list. Any other value is
split at its commas and the spaces around each entry are dropped, so a value of
only spaces, or a comma at the end, is a blank entry and panics. An entry is
1-320 bytes of `0x21`-`0x7e` with one `@` and text on both sides, and a list
holds at most 100, repeats counted. Case is ignored; dots and `+` tags are not,
so write each address as WorkOS holds it (`GET /auth/session` on a run with no
list shows it). The panics, in this order, never quote a value:

- `auth: auth_allowed_emails must be a string`;
- `auth: auth_allowed_emails holds over 100 addresses`;
- `auth: auth_allowed_emails entry <n> is not an email address`, from 1.

Every start then logs which state holds: `auth: only named people can sign in`
at Info with `count`, the number of different addresses, or
`auth: anyone can sign in` at Warn.

An app that must never be open commits `nobody@example.invalid` as the value in
`config.yml` and sets the real list in the host's `AUTH_ALLOWED_EMAILS`. That
variable counts only when it is not empty, so one that is missing or empty lets
nobody in.

An account is named when its `email` is a string of those bytes, its
`email_verified` is the JSON value `true` and the address is on the list. Both
values come from WorkOS: from the token's claims ("The token template" below) or
from the exchange's answer.

## WorkOS environment

In the WorkOS dashboard: enable Client ID Metadata Document, add a Resource
Indicator equal to `auth_resource`, and turn public sign-up on. Setup:
https://workos.com/docs/authkit/mcp.

**The token template.** Needed only by a deploy that has a list and takes bearer
tokens, the connector's included. In Authentication, Features, JWT Template, add
these two keys to whatever the template already holds:

```
{"email": {{ user.email }}, "email_verified": {{ user.email_verified }}}
```

The template must hold no other top-level key that differs from these two only
in case, such as `Email`: the decoder ignores case, so the last one would win.

Save it once per environment, before the connector is connected. Without it
every token is refused, named people's too, while web sign-in works; the sign is
`auth: sign-in refused` with `no email` on a connector call: save it and connect
again. Every token of the environment then carries its person's address, so take
the two keys out once no deploy of the environment has a list.

## Contracts

`Middleware()` guards every route except the public ones. The public paths are
`PublicPaths()`, a fresh copy on every call: exactly `/health`,
`/.well-known/oauth-protected-resource` and, when `auth_resource` has a path P,
`/.well-known/oauth-protected-resource<P>`. `Middleware()` and the app's
public-path dispatch each match `r.URL.Path` against it exactly, with no
normalization: `/health/`, `/HEALTH` and `/x/../health` are guarded. Public
requests skip the `Authorization` header entirely.

The two agree only because both read the service's own list. A wrapper that
embeds `auth.Service` and overrides `PublicPaths()` does not change
`Middleware()`, whose public set stays the embedded service's: override both
or neither, or a path the middleware exempts can reach an app route unguarded.

Checks, in order:

1. Exactly one `Authorization: Bearer <token>` header, token non-empty, no
   space, at most 8,192 bytes. Otherwise 401, detail `authentication required`,
   `WWW-Authenticate: Bearer resource_metadata="<M>"`. A query-string token is
   never read.
2. Offline: alg RS256 or ES256, a non-empty string `kid`, and the claims valid
   (iss, aud, exp required, nbf, 30 s leeway, non-empty `sub`, not an
   `ai_agent` profile). Fails with 401, detail `invalid token`,
   `WWW-Authenticate: Bearer error="invalid_token", resource_metadata="<M>"`.
   No key-set fetch happens before this passes.
3. The key for `kid` (RSA at least 2,048 bits, EC P-256 only; alg must match
   the key type). Unknown kid or wrong type is the same 401. If the key set
   cannot be had to decide, 503 `unavailable`, `sign-in service unavailable`,
   no `WWW-Authenticate`.
4. Signature and claims verified with that key, same 401 on failure.
5. With a list, the token's account is on it ("Only named people" above).
   Otherwise 403 `forbidden`, `this account may not use this app`, no
   `WWW-Authenticate`: signing in again would give the same account. `Verify`
   returns `ErrNotAllowed`. A bad token never gets this far, so a forged one
   does not learn that there is a list.

`FromContext(ctx)` returns the verified `Identity{Subject}` inside a request
that passed `Middleware`, and `false` on a public path.

Never combine with `pkghttp.SetAuthMiddleware`: `NewApp` panics when both are
set.

**Ownership rule.** Sign-up is open, so a valid token only says who the caller
is. Every app checks that each record it reads or writes belongs to
`Identity.Subject`; `pkg/auth` cannot enforce this. A list changes nothing here:
it says who gets in, not whose record it is.

Tests sign tokens with `authtest` (`NewIssuer`, `Token`, `TokenWithKID`,
`Rotate`) rather than hand-rolling keys.

## Key set

`fetch` gets `auth_jwks_url` with `pkghttp.GetBytes` under its own 5 s
deadline (`timeout`), never a request's context.

**A usable key**: RSA of at least 2,048 bits or EC P-256, a non-empty `kid`,
`use` absent or `sig`, `alg` absent or matching the key (`RS256` for RSA,
`ES256` for EC). Other entries, private keys included, are skipped one by one
and never fail the set.

**A failed fetch**: a body over 65,536 bytes, a status other than `200`
(redirects are refused, so a `3xx` fails and its target is never requested),
malformed JSON, or no usable key. On any failure the held keys are kept and
`fetching key set` is logged at Warn; a success replaces the whole map.

**When a fetch is wanted** (`key`):

- no keys are held: on demand;
- the token's `kid` is not held while other keys are: on demand;
- the `kid` is held and the last success is an hour old or more: in the
  background. The request is answered from the held keys and never waits.

**When one starts** (`start`): at most once per 10 s, whatever wants it,
counted from every start, failed or not. A wanted fetch inside the 10 s, with
none running, does not start: an on-demand request is judged at once, and a
background refresh waits for a later request.

**One fetch at a time.** A request that wants a fetch while one runs joins it
(`running`) rather than starting another. An on-demand request waits for the
fetch to end, at most `timeout` (5 s) or until its context is done, then is
judged on the keys held then: its `kid` held, the signature is checked; no
keys held, `ErrUnavailable` (503); keys held but not its `kid`,
`ErrInvalidToken` (401).

So an instance makes at most 8,640 fetches a day, and a forged token with a
random `kid` delays picking up a rotated key by at most 10 s.

**Locks.** `keysMu` guards `keys` and `lastSuccess`: written only for the
swap in `setKeys`, read in `lookup`. `fetchMu` guards `running` and
`lastStart`. No lock is held during the HTTP call, and neither lock is taken
while the other is held. `fetch` swaps the keys before `running` is cleared
and its channel closed, so a waiter that wakes sees them.

**Test seams.** `now` (`time.Now` in production) drives the 10 s spacing, the
hour and the token time checks; K tests replace it with a `testClock` that
moves only on `Advance`. `timeout` (5 s) is both the fetch deadline and the
on-demand wait; K5 and K10 set it to 200 ms. No K test waits for seconds.

## Web sign-in

A person signs in with Google through WorkOS from a link on one of the app's
own pages (`app.Page`); the app learns who it was once, through its
`WebSignInResult`. Without `app.WebApp`, `pkg/auth` keeps no session; with it,
one row per session ("Web sessions" below). Either way everything the callback
needs travels in one sealed cookie. Wiring: `auth.NewService` in the service
slice and `app.WebSignIn(&signin.Result{})` in the routes; `mountPages`
(app/router.go) mounts `GET /auth/web/callback` with `WebCallback(value,
App.budget)`, under the page mark, after every page and without a token. A
page's `GET` calls `BeginWebSignIn(w, r, data)`.

### Config

| key | required | default | meaning |
|---|---|---|---|
| `auth_client_id` | for web sign-in | absent: off | WorkOS client ID. Not a secret; committed. `WebSignInOn()` reports whether it is set |
| `auth_api_key` | with `auth_client_id` | none | WorkOS API key, sent as the exchange's `client_secret`. Secret |
| `auth_web_secret` | with `auth_client_id` | none | at least 32 bytes; seals the flow cookie and keys the session cookie's check bytes. Secret |
| `auth_workos_base_url` | no | `https://api.workos.com` | test seam; empty means the default |

The two secrets come in through `env:` tags, so a variable on the host
replaces the YAML value and `config.yml` holds them empty:

```go
type Config struct {
    Auth struct {
        // Provider, Issuer, Resource and JWKSURL as in "Config" above
        ClientID      string `yaml:"client_id"       config:"auth_client_id"`
        APIKey        string `yaml:"api_key"         config:"auth_api_key"    env:"AUTH_API_KEY"`
        WebSecret     string `yaml:"web_secret"      config:"auth_web_secret" env:"AUTH_WEB_SECRET"`
        WorkOSBaseURL string `yaml:"workos_base_url" config:"auth_workos_base_url"`
    } `yaml:"auth"`
}
```

Construction checks the web keys only when `auth_client_id` is set, after the
checks above, in this order: `auth: auth_api_key must be set with
auth_client_id`; `auth: auth_web_secret must be set with auth_client_id`;
`auth: auth_web_secret must be at least 32 bytes`; in production `auth: in
production auth_workos_base_url must start with https://`. `WebCallback`
panics when it is called, at startup from `mountPages`, never per request:
`auth: WebCallback budget must be at least 8s`, then, with web sign-in off,
`auth: WebCallback needs auth_client_id` (which `mountPages` never reaches:
it stops first with `app.WebSignIn requires auth_client_id: web sign-in is
off`).

| secret | issued or made by | to rotate |
|---|---|---|
| `auth_api_key` | WorkOS dashboard, API Keys | make a new key, change the host's variable, restart, then delete the old key |
| `auth_web_secret` | `openssl rand -base64 48` | change the host's variable and restart; flows started in the last 10 minutes end as `expired` (no grace period), and every web session ends |
| the Google OAuth client secret | Google Cloud Console; held in the WorkOS dashboard | add a new secret in Google, enter it in WorkOS, then disable the old one |

**Redirect URI.** `auth_resource`'s origin, scheme, host and port, with its
path dropped, followed by `/auth/web/callback`:
`https://a.example:8443/v1/mcp` gives
`https://a.example:8443/auth/web/callback`. Register it in the WorkOS
dashboard's Redirects settings, and serve the pages and the callback from
that origin. The client ID, the API key and `auth_issuer`'s AuthKit domain
all come from the same WorkOS environment.

### The flow

`BeginWebSignIn(w, r, data)` returns, having written nothing, `ErrWebSignInOff`
when `auth_client_id` is not set, or web sessions are on and the app has no
`app.WebSignIn` result (`WebSignInOn()` is then still true), `ErrDataTooLarge`
for `data` over 1,024 bytes, `ErrCrossSite` unless
`Sec-Fetch-Site: same-origin`, `Sec-Fetch-Mode: navigate`,
`Sec-Fetch-Dest: document` and `Sec-Fetch-User: ?1` (a person's click on the
app's own page; a missing header is refused). With web sessions on, a live
session then ends the sign-in here ("Shared sign-in" below). Otherwise it makes
a 32-byte `state` and a 32-byte PKCE verifier, sets the flow cookie and answers
`302` to `<auth_workos_base_url>/user_management/authorize`
(`response_type=code`, `client_id`, `redirect_uri`, `state`, `code_challenge`,
`code_challenge_method=S256`, `provider=GoogleOAuth`) with
`Referrer-Policy: no-referrer`.

The callback, in this order, for a page's flow; "The web app's sign-in" below
has the web app's own. Every outcome is one call to the app's
`WebSignInResult` and a `303` to the path it returns, with
`Referrer-Policy: no-referrer`:

1. Read the cookie. Missing, over 4,096 bytes, unopenable, another version
   or past its expiry: `Failed(expired, "")`, cookie cleared, and the log
   names which (`missing`, `too large`, `tampered`, `old version`,
   `expired`).
2. Exactly one `state`, 43 characters, equal to the cookie's in a
   constant-time compare. Otherwise `Failed(expired, "")` and the cookie is
   left alone: a return that does not prove it belongs to this browser
   cannot end its flow. From here on every outcome clears the cookie.
3. An `error` parameter, empty included: `Failed(denied, data)`. The log
   holds its value only when it is 1-64 bytes of `[a-z_]`, else `other`.
4. Exactly one `code` of 1-512 bytes, else `Failed(expired, data)`.
5. The exchange limit (below). Refused: `Failed(unavailable, data)`, no
   WorkOS call, `auth: web sign-in exchange limit reached` at Warn.
6. The exchange: `pkghttp.PostBytes` to
   `<auth_workos_base_url>/user_management/authenticate` with
   `{"client_id","client_secret","grant_type":"authorization_code","code","code_verifier"}`,
   reading at most 65,536 bytes and decoding only `user.id`, `user.email` and
   `user.email_verified`, the last two raw, so that one of another type does
   not fail the decode. The status is read first: a `2xx` with a non-empty
   `user.id` goes on; any `4xx` is `Failed(expired, data)`; anything else, and
   every error without a status, is `Failed(unavailable, data)`. The log holds
   the status and the error's class word (`not sent`, `ended`, `too large`,
   `failed`).
7. With a list, the account is on it ("Only named people" above). Otherwise
   `Failed(not_allowed, data)`: no `SignedIn`, no session and no query.
8. `SignedIn(ctx, Identity{Subject: user.id}, data)`. An error, a panic or
   its context ending by the time it returns is logged as a fixed phrase and
   becomes `Failed(unavailable, data)`. With web sessions on, a session starts
   after it succeeds.

The return path must parse to no scheme and no host, hold only bytes
`0x21`-`0x7e`, percent-decode to no control byte, and in both forms start
with exactly one `/` and hold no `\`. Anything else, `""` included, is
logged as `auth: web sign-in returned an unsafe path` and becomes `/`.

### Contracts on `WebSignInResult`

- Each flow ends in exactly one call, `SignedIn` or `Failed`.
- `data` is what the page passed to `Begin`, byte for byte; `Failed` gets
  `""` when the return could not be tied to a flow (steps 1 and 2).
- `SignedIn` runs at most once per WorkOS code, but two returns of the same
  code at once both reach WorkOS and a failed `SignedIn` sends the person to
  start again: it must be safe to run twice for the same `Subject`.
- Both get a context that keeps the request's values, the page mark among
  them, but not its cancellation, so a browser leaving after the code was
  spent does not cut `SignedIn` off. Honour its deadline: one ignored runs
  into `TimeoutMW`'s `504`.
- `SignedIn`'s error text and any panic value other than a `runtime.Error`
  are never logged. A panic in `Failed` answers `/`.

### The flow cookie

`__Host-signin`, `Path=/`, `HttpOnly`, `Secure`, `SameSite=Lax` (sent on the
top-level redirect back from WorkOS), `Max-Age=600`; cleared with the same
attributes and `Max-Age=0`. A second `Begin` in the same browser replaces
it, so only the newest flow can finish. Layout: a version byte, `1` for a
page's flow and `2` for the web app's own, which opens only with web sessions
on and is `old version` without them; 8 bytes of
expiry, Unix seconds, big-endian; 32 bytes `state`; 32 bytes verifier; 2
bytes of `data`'s length, big-endian; `data`. At most 1,099 bytes, so 1,503
written; at most 4,096 read. Sealed with AES-256-GCM under
`hkdf.Key(sha256.New, secret, nil, "simplegoapp auth web sign-in v1", 32)`,
a fresh 12-byte nonce before the ciphertext, the cookie name as associated
data, then base64url without padding.

### The exchange limit

`exchangeLimit`, one per instance (`service.exchanges`), under one mutex:
an exchange may start when fewer than 4 are in flight, fewer than 60 started
in the past 60 s and fewer than 15 of those by its caller (a sliding window; a
start exactly 60 s old no longer counts). Checking and recording happen under
the lock, and a refused return records nothing. The slot covers the `PostBytes`
call only: `exchange` takes it and a deferred release gives it back when
`PostBytes` returns, on every path, before `SignedIn` or `Failed` runs. So 4
bounds WorkOS calls, and a `SignedIn` or `Failed` that ignores its context holds
no slot.

**The share of 15** holds only where `limit_client_ip_header` names a header
that tells callers apart. `exchange` passes `start` the key from
`pkghttp.CallerKey` when it was read from that header, else `""`, which meets
the 4 and the 60 only: behind an unnamed proxy every caller has one address,
and 15 made-up codes would stop everyone's sign-in. Each start keeps a hash of
its caller, seeded once a process, and never the address.

**Every new caller of the exchange passes the address key to `start`** the same
way. The phone callback, when it is built on this limiter, does so and adds the
test that a caller past 15 ends `unavailable` with no WorkOS call.

It keeps an instance far under WorkOS's own limit, which is the same in staging
and production: 500 writes in 10 s on `/user_management/*`. WorkOS also allows 10
exchanges a minute per email, which nothing here counts
(https://workos.com/docs/reference/rate-limits, read 2026-12-26).

The accepted exposure, in which real sign-ins end as `unavailable`: four
addresses returning made-up codes can fill the 60 a minute, or one can in an
app that names no header. The 4 in flight stay shared by all callers, so while
WorkOS is slow, one address's 15 can hold all four for part of a minute. A
return refused at steps 1-4 never reaches it.

### Deadlines

Each measured from the callback's start, derived from `budget`
(`TimeoutMW`'s, at least 8 s): the exchange 5 s, `SignedIn`'s context
`budget` − 2 s, `Failed`'s `budget` − 1 s, so 8 s and 9 s under the 10 s
budget, and both end before `TimeoutMW` answers `504`.

### Test seams

`deadlines` (`*callbackDeadlines`, nil in production) replaces the three
derived deadlines, read by `WebCallback` after its 8 s check; tests use 200,
300 and 400 ms. `rand` (`crypto/rand.Reader` in production) supplies 32
bytes for `state`, then 32 for the verifier, then 12 for each nonce. `now`
drives the cookie's expiry and the exchange limit's window, so W19 moves the
`testClock` rather than sleeping 60 s. `auth_workos_base_url` points at the
fake WorkOS (`fakeWorkOS`, an `httptest` server). Tests drive `Begin` and the
callback with `httptest.NewRecorder` and `browser`, which applies each
`Set-Cookie` itself: `net/http/cookiejar` returns a `Secure` cookie only to
https.

### Logs

Each failure logs a fixed message with `request_id`, plus `reason` (cookie
failures), `error` (the checked `error` value), `status` and `error_class`
(exchange failures), or `panic` (a `runtime.Error` only). Never logged:
codes, cookies, `state`, the verifier, tokens, `error_description`, the
WorkOS profile, the app's `SignedIn` error text or panic value, `data`,
session ids, subjects, emails, the addresses on the list, or keys.

An account that is not on the list, at a sign-in or in a bearer token, logs
`auth: sign-in refused` at Info with `request_id` and `reason`, the first that
holds of `no email`, `not verified` and `not on the list`. The two startup lines
are in "Only named people".

### Local development

`Secure` cookies work on `http://localhost` in Chrome and Firefox; Safari
needs https. A failed local flow logs why the cookie failed: `missing`,
`too large`, `tampered`, `old version` or `expired`.

### Switching off

"Operations" below has web sessions.

| resource | to switch off | who | what stays |
|---|---|---|---|
| web sign-in | remove `auth_client_id` and the `app.WebSignIn` entry, then deploy; an app that keeps `app.WebApp` removes only the entry and keeps the key, or startup stops | the developer | the redirect URI in WorkOS and the Google OAuth client, both inert |
| Google OAuth client | delete it in Google Cloud Console when the app is retired | the owner | nothing |
| WorkOS environment | delete it from the WorkOS dashboard when the app is retired | the owner | nothing |

## Web sessions

An app that lists `app.WebApp` signs people in to its web app with a session: a
row of `auth_sessions` (`auth.Session`, which `main.go` registers in its models)
behind a first-party cookie. `EnableWebSessions()` turns them on at startup and
returns the routes' handlers; it panics with `auth: sessions need postgres` when
`NewService` got a nil `db`. Without it everything above behaves as written and
nothing reads the cookie.

### The caller

`SessionMiddleware()` takes `Middleware()`'s place on every path but the
connector's, which accepts only a bearer token. The same `PublicPaths()` pass
untouched. Every other answer starts with `Cache-Control: no-store`, which a
handler may replace. Then:

1. Any `Authorization` header, an empty one included: the cookie is ignored and
   the answers are `Middleware()`'s.
2. Exactly one `__Host-session` cookie: `Sec-Fetch-Site` must be `same-origin`,
   whatever the method, or `403` `cross-site request refused` with no query and
   the cookie kept. Then the lookup.
3. Otherwise `401` `authentication required`.

The lookup (`lookupSession`):

| case | answer |
|---|---|
| the value is not 64 characters of unpadded base64url with the right check bytes ("The cookie") | `401` `invalid token`, cookie cleared, no slot and no query |
| no free slot | `503` `sign-in check busy`, no query |
| no row with that hash, or another kind | `401` `invalid token`, cookie cleared |
| `now >= expires_at` | the same `401`; the row is deleted unless another request extended it meanwhile |
| Postgres fails | `503` `sign-in check unavailable`, cookie kept |
| live | the handler runs with `Identity{Subject}` in `FromContext` |

A live row last touched an hour ago or more is extended, once however many
requests see it; a touch that fails is logged and the request goes on. The
ownership rule above holds for a session's caller too.

**Websockets.** A session is checked at the handshake only. A handler that
upgrades a session caller's request closes the socket within one hour of the
handshake, so that the client's reconnect meets the lookup again. An app whose
socket must end at sign-out brings a design.

### The cookie

`__Host-session`, `Path=/`, `Max-Age=2592000`, `HttpOnly`, `Secure`,
`SameSite=Strict`. It is set only on a callback's `303`, and cleared by both
sign-outs and by the lookup's `401`. A cookie a callback arrives with is never
read: each sign-in makes a new id, after the exchange.

The value is 64 characters of unpadded base64url: the id, 32 random bytes, then
16 check bytes. The row holds only the SHA-256 of the 32. The check bytes are the
first 16 of HMAC-SHA256 over the kind (`web`), a zero byte and the id, under
`hkdf.Key(sha256.New, secret, nil, "simplegoapp auth check v1\n" + list, 32)`,
where `secret` is `auth_web_secret` and `list` the addresses of
`auth_allowed_emails`, lower-cased, sorted, without repeats and joined by
newlines (empty with no list). So a made-up value costs one HMAC, list or not,
and a change to who is on the list refuses every session made before it.

A test in this package gets a cookie's value from `checkedValue`; an app's own
test gets one by a real sign-in through `authtest.WorkOS`.

### Routes

Each sets `Cache-Control: no-store`, and so does the callback with web sessions
on.

| route | caller | answer |
|---|---|---|
| `GET /auth/web/start?return=<path>` | anyone, by a click on the app's own page | `302` to WorkOS |
| `GET /auth/session` | anyone signed in | `200` `{"subject","email"}`; `email` is empty for a connector's token |
| `POST /auth/signout` | a session | `204`; ends that session |
| `POST /auth/signout-all` | a session | `204`; ends every session of the subject |

A sign-out answers `403` `sign-out needs a session` to a connector's token, and
`503` `sign-out unavailable`, with the cookie kept, when Postgres fails or no
slot is free. Sign-out everywhere ends the sessions that exist; a sign-in still
at WorkOS completes afterwards.

### The web app's sign-in

`return` is one safe path of at most 512 bytes, else `/`. A start that is not a
click goes to `/signin?error=restart&return=…`; one that cannot make a flow, to
`error=unavailable`. The callback runs steps 1 to 7 above, never calls the app's
result, and answers `303` to the return path with the session cookie. Failures
go to `/signin?error=<reason>&return=…` with the same four reasons, `expired`,
`denied`, `unavailable` and `not_allowed`; a `user.id` over 255 bytes and a
session that does not start are `unavailable`. A wrong `state` goes to
`/signin?error=expired`, keeps the flow cookie and makes no exchange.

An app with `app.WebApp` and no `app.WebSignIn` gives `WebCallback` a nil
result. There a flow cookie that does not open, and a page's flow left from an
earlier release (logged as `no result`), are cleared and go to
`/signin?error=expired`.

`user.email` is kept when it is a string of 1-320 bytes with no U+0000. With no
list, anything else is kept as `""` and logged, and does not end the sign-in;
with one, step 7 has already refused it as `no email`.

### Shared sign-in

One sign-in serves the pages and the web app, both ways:

- A page's sign-in starts a session after `SignedIn` succeeds. A session that
  does not start is logged, and the browser still goes to `SignedIn`'s path.
  The wait for it has no bound of its own: a stalled Postgres can end the
  request in the `504`, with `SignedIn`'s action done.
- A page's `BeginWebSignIn` that carries exactly one live session cookie ends
  inside the page's own request: `SignedIn(subject, data)`, then
  `Failed(unavailable, data)` if it fails, and a `303` to the path, with no flow
  cookie and no call to WorkOS. The result and deadlines are those of the last
  `WebCallback` call, `budget` − 2 s and `budget` − 1 s from the start of
  `BeginWebSignIn`, not of the request, whose own budget is already running:
  call it first in the handler, since time spent before it lets the `504` land
  while `SignedIn` still runs. Any other cookie, Postgres down and a full session
  limit go to WorkOS as before.

### Lifetimes

Constants in `session.go`, not config.

| what | value |
|---|---|
| idle expiry, from the last touch | 7 days |
| absolute expiry, from the start | 30 days |
| touch interval | 1 hour |
| sweep interval | 1 hour |
| sessions per subject | 20 |

`expires_at` is the earlier of the two expiries.

**Trim.** Each start inserts its row, then deletes all but the subject's 20
newest by `last_seen_at`. It runs after the insert, so concurrent starts
converge on 20.

**Sweep.** A start deletes every expired row when the instance's last sweep is an
hour old or more; the first start always does. It runs inside a sign-in and never
on a timer, because a host may stop an idle process. An expired row is refused at
use, swept or not.

A trim or sweep that fails is logged and the sign-in succeeds.

### The session limit

`sessionLimit` (`service.slots`) lets 32 requests of an instance be in Postgres
for a session at once. No `postgres.Service` method takes a context, so without
it a stalled database would hold every signed-in request and its connection. A
request never waits for a slot, holds at most one, and gives it back before
`SignedIn`, `Failed` or the route's handler runs. It is apart from
`exchangeLimit`, which has a rate window that a signed-in request must not meet.

### Session logs

Fixed messages, with the Postgres error's kind (`postgres: <kind>`) where there
is one. `pkg/postgres` logs its own line for the same failure. A session value
that is refused logs nothing.

| message | when |
|---|---|
| `auth: session limit full` | a request found no slot |
| `auth: session lookup failed` | the lookup's `503` |
| `auth: expired session not deleted`, `auth: session touch failed` | the request was answered all the same |
| `auth: session not started` | a callback whose sign-in got no session |
| `auth: session trim failed`, `auth: sweep failed` | the sign-in succeeded |
| `auth: sign-in answer has no usable email` | the session has an empty `email` |
| `auth: web sign-in not started` | `GET /auth/web/start` could not make a flow |

### Session test seams

`newSessionBed` (session_helpers_test.go) is a service with web sessions on, a
database of its own and `authtest.NewWorkOS`; `newScriptedBed` scripts the
exchange with `fakeWorkOS` instead. `bed.db` is a `postgrestest.Hooked`: its
`Before` fails or stalls a call, which is how a test stops Postgres, and `Calls`
counts them, which is how one shows that no query ran. When a test ends the bed
fails it if a slot is held, or if a value given to `bed.secret` is in a log line
or in an answer outside its carriers; its helpers register what they make, and a
test registers any other id, code or email. `newSessionService` is the service
alone: `start` registers what it makes with the log's own check, `log.leak`.

### Operations

- **Restore.** A backup brings back sessions that were ended since it was made:
  run `TRUNCATE auth_sessions` after restoring one. It signs everyone out and
  loses nothing else.
- **Changing the list.** A list is read at startup. From the restart, every
  session made under another list is refused, so everyone signs in again; a new
  order or case changes nothing.
  - People who all come back at once meet the exchange limit: of 100, at least 40
    see `unavailable` in the first minute, more when over 4 exchange at once.
    Trying again a minute later works.
  - While an old process still runs, it and the new one clear each other's
    cookies, so a person may have to sign in again once it has stopped.
  - After taking someone off, confirm the new start's
    `auth: only named people can sign in` line and its `count`: a start that
    panics can leave the old process serving the old list.
  - A release from before the list ignores it and serves anyone. Stop a deploy
    that relies on a list; do not roll it back that far.
- **A removed account.** A lookup calls nothing outside, so removing or blocking
  an account at WorkOS leaves its sessions live until sign-out or 30 days. End
  them with `DELETE FROM auth_sessions WHERE subject = '<user id>'`.
  In an app with a list, taking the person off it refuses their sessions and
  tokens from the restart, and deletes nothing. A list put back exactly as it was
  makes the sessions made under it work again when last used under 7 days before,
  a copied cookie's included. So run the `DELETE` before putting a person back:
  `POST /auth/signout-all` works only once they are back, and by then the copy
  works too. A new `auth_web_secret` also ends them, with everyone else's.
- **Dropping `app.WebApp` for good.** Run `DROP TABLE auth_sessions`: it holds
  subjects and emails, and nothing sweeps it any more. An app that then has
  neither `app.WebApp` nor `app.WebSignIn` also clears `auth_client_id`, or
  startup stops.
