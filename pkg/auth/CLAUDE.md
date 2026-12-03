# pkg/auth — sign-in token verification

Verifies bearer tokens from an external authorization server (WorkOS) and
serves the protected-resource metadata document that tells clients where to
sign in. Vendor and JWT types never leak: callers see `Service`.

## Expected flow

Register `auth.NewService` in the service slice in main.go. Construction reads
config and panics on a misconfiguration; startup fetches nothing.

## Config

None of these is a secret, so they are committed in `config.yml` and
overridden in `local.yml`.

| key | required | default | meaning |
|---|---|---|---|
| `auth_provider` | yes | none | `workos`; empty or unknown panics |
| `auth_issuer` | yes | none | the authorization server's issuer URL, no trailing `/` |
| `auth_resource` | yes | none | this API's absolute URL: the token audience and the metadata `resource` |
| `auth_jwks_url` | no | `<auth_issuer>/oauth2/jwks` | where the signing key set is fetched |

In production (`ENV=PRODUCTION`) `auth_issuer`, `auth_resource` and
`auth_jwks_url` must each start with `https://`, or construction panics.

## WorkOS environment

In the WorkOS dashboard: enable Client ID Metadata Document, add a Resource
Indicator equal to `auth_resource`, and turn public sign-up on. Setup:
https://workos.com/docs/authkit/mcp.

## Contracts

`Middleware()` guards every route except the public ones. The public paths are
exactly `/health`, `/.well-known/oauth-protected-resource` and, when
`auth_resource` has a path P, `/.well-known/oauth-protected-resource<P>`,
compared against `r.URL.Path` with no normalization: `/health/`, `/HEALTH` and
`/x/../health` are guarded. Public requests skip the `Authorization` header
entirely.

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
