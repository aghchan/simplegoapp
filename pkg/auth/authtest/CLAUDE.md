# pkg/auth/authtest — fakes of sign-in for tests

Two fakes, each of a different WorkOS surface: `NewIssuer`, the token issuer
behind connector tokens, and `NewWorkOS`, the two calls of a web sign-in.

## The token issuer

`NewIssuer(t)` starts an HTTP server that serves a key set at `/oauth2/jwks`
and signs tokens with those keys. `t.Cleanup` closes it. Use it instead of
hand-rolling keys; `Config(resource)` gives a ready `auth_*` config map and
`Claims` valid claims.

### Keys

It starts with `rsa-1` (RS256) and `ec-1` (ES256). `Rotate(alg)` adds the next
`rsa-N` or `ec-N`, makes it current and keeps the old keys in the set.
`Token` signs with the current key of an alg; `TokenWithKID` replaces the
header kid (`""` omits it).

### Modes (key-set endpoint)

- `Up`: serves the key set; the initial mode.
- `Down`: drops the connection with no response.
- `Hang`: answers nothing until the client gives up or the issuer closes at
  cleanup.
- `Delay(d)`: serves the key set after `d`.
- `Handle(h)`: any other behaviour (bad status, oversized or malformed body).

`Fetches()` counts requests to the endpoint in every mode. Keep-alives are
off so the client never replays a dropped GET on a reused connection, which
would count one fetch twice.

## The fake WorkOS

`NewWorkOS(clientID)` is an `http.Handler` for full sign-in flows. Serve it
with `httptest.NewServer` and set `auth_workos_base_url` to its URL.

- `GET /user_management/authorize` signs in at once: `302` to `redirect_uri`
  with a fresh `code` and the given `state`.
- `POST /user_management/authenticate` answers
  `{"user":{"id","email","email_verified"}}`, the last always `true`. It checks
  the client id, that a secret is set, the code and its PKCE verifier.
  A code works once, for 10 minutes; a refused verifier spends it too.
- A failed check on either is `400`, never a `5xx`.

The user is `user_01TEST`, `user_01TEST@example.test` until
`SetUser(id, email)`; the exchange answers whoever is set when it runs. An
answer with `email_verified` false, absent or of another type is scripted with
`fakeWorkOS` in `pkg/auth`'s own tests.

For browser tests, `go run ./pkg/auth/authtest/fakeworkos -addr :9100
-client-id client_test` serves the same handler (the flags shown are the
defaults), and `POST /_fake/user` with `{"id","email"}` calls `SetUser`.

It has no failure modes. A case that needs a scripted `4xx` or `5xx`, a stall
or a malformed answer uses the `fakeWorkOS` in `pkg/auth`'s or `app`'s own
tests.
