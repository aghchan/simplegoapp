# pkg/auth — sign-in token verification

Verifies bearer tokens from an external authorization server (WorkOS) and
serves the protected-resource metadata document that tells clients where to
sign in. Vendor and JWT types never leak: callers see `Service`.

## Expected flow

Register `auth.NewService` in the service slice in main.go. Construction reads
config and panics on a misconfiguration; startup fetches nothing.

## Config

None of these is a secret, so they are committed in `config.yml` and
overridden in `local.yml`. An app declares them in its config struct under
these `config:` names:

```go
type Config struct {
    Auth struct {
        Provider string `yaml:"provider" config:"auth_provider"`
        Issuer   string `yaml:"issuer"   config:"auth_issuer"`
        Resource string `yaml:"resource" config:"auth_resource"`
        JWKSURL  string `yaml:"jwks_url" config:"auth_jwks_url"`
    } `yaml:"auth"`
}
```

| key | required | default | meaning |
|---|---|---|---|
| `auth_provider` | yes | none | `workos`; empty or unknown panics |
| `auth_issuer` | yes | none | the authorization server's issuer: an absolute URL, no trailing `/` |
| `auth_resource` | yes | none | this API's absolute URL: the token audience and the metadata `resource` |
| `auth_jwks_url` | no | `<auth_issuer>/oauth2/jwks` | where the signing key set is fetched; when set, an absolute URL |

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
(`auth: in production <key> must start with https://`).

## WorkOS environment

In the WorkOS dashboard: enable Client ID Metadata Document, add a Resource
Indicator equal to `auth_resource`, and turn public sign-up on. Setup:
https://workos.com/docs/authkit/mcp.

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

`FromContext(ctx)` returns the verified `Identity{Subject}` inside a request
that passed `Middleware`, and `false` on a public path.

Never combine with `pkghttp.SetAuthMiddleware`: `NewApp` panics when both are
set.

**Ownership rule.** Sign-up is open, so a valid token only says who the caller
is. Every app checks that each record it reads or writes belongs to
`Identity.Subject`; `pkg/auth` cannot enforce this.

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
`WebSignInResult`. `pkg/auth` keeps no session: everything the callback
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
| `auth_web_secret` | with `auth_client_id` | none | at least 32 bytes; seals the flow cookie. Secret |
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
| `auth_web_secret` | `openssl rand -base64 48` | change the host's variable and restart; flows started in the last 10 minutes end as `expired` (no grace period) |
| the Google OAuth client secret | Google Cloud Console; held in the WorkOS dashboard | add a new secret in Google, enter it in WorkOS, then disable the old one |

**Redirect URI.** `auth_resource`'s origin, scheme, host and port, with its
path dropped, followed by `/auth/web/callback`:
`https://a.example:8443/v1/mcp` gives
`https://a.example:8443/auth/web/callback`. Register it in the WorkOS
dashboard's Redirects settings, and serve the pages and the callback from
that origin. The client ID, the API key and `auth_issuer`'s AuthKit domain
all come from the same WorkOS environment.

### The flow

`BeginWebSignIn(w, r, data)` returns, having written nothing,
`ErrWebSignInOff` with web sign-in off, `ErrDataTooLarge` for `data` over
1,024 bytes, `ErrCrossSite` unless `Sec-Fetch-Site: same-origin`,
`Sec-Fetch-Mode: navigate`, `Sec-Fetch-Dest: document` and
`Sec-Fetch-User: ?1` (a person's click on the app's own page; a missing
header is refused). Otherwise it makes a 32-byte `state` and a 32-byte PKCE
verifier, sets the flow cookie and answers `302` to
`<auth_workos_base_url>/user_management/authorize` (`response_type=code`,
`client_id`, `redirect_uri`, `state`, `code_challenge`,
`code_challenge_method=S256`, `provider=GoogleOAuth`) with
`Referrer-Policy: no-referrer`.

The callback, in this order; every outcome is one call to the app's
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
   reading at most 65,536 bytes and decoding only `user.id`. The status is
   read first: a `2xx` with a non-empty `user.id` goes on; any `4xx` is
   `Failed(expired, data)`; anything else, and every error without a
   status, is `Failed(unavailable, data)`. The log holds the status and the
   error's class word (`not sent`, `ended`, `too large`, `failed`).
7. `SignedIn(ctx, Identity{Subject: user.id}, data)`. An error, a panic or
   its context ending by the time it returns is logged as a fixed phrase and
   becomes `Failed(unavailable, data)`.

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
it, so only the newest flow can finish. Layout: version byte `1`; 8 bytes of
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

It keeps an instance far under WorkOS's 6,000 requests a minute per key.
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
WorkOS profile, the app's `SignedIn` error text or panic value, `data`, or
keys.

### Local development

`Secure` cookies work on `http://localhost` in Chrome and Firefox; Safari
needs https. A failed local flow logs why the cookie failed: `missing`,
`too large`, `tampered`, `old version` or `expired`.

### Switching off

| resource | to switch off | who | what stays |
|---|---|---|---|
| web sign-in | remove `auth_client_id` and the `app.WebSignIn` entry, then deploy | the developer | the redirect URI in WorkOS and the Google OAuth client, both inert |
| Google OAuth client | delete it in Google Cloud Console when the app is retired | the owner | nothing |
| WorkOS environment | delete it from the WorkOS dashboard when the app is retired | the owner | nothing |
