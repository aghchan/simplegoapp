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
