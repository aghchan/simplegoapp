# pkg/auth/authtest — loopback token issuer for tests

`NewIssuer(t)` starts an HTTP server that serves a key set at `/oauth2/jwks`
and signs tokens with those keys. `t.Cleanup` closes it. Use it instead of
hand-rolling keys; `Config(resource)` gives a ready `auth_*` config map and
`Claims` valid claims.

## Keys

It starts with `rsa-1` (RS256) and `ec-1` (ES256). `Rotate(alg)` adds the next
`rsa-N` or `ec-N`, makes it current and keeps the old keys in the set.
`Token` signs with the current key of an alg; `TokenWithKID` replaces the
header kid (`""` omits it).

## Modes (key-set endpoint)

- `Up`: serves the key set; the initial mode.
- `Down`: drops the connection with no response.
- `Hang`: answers nothing until the client gives up or the issuer closes at
  cleanup.
- `Delay(d)`: serves the key set after `d`.
- `Handle(h)`: any other behaviour (bad status, oversized or malformed body).

`Fetches()` counts requests to the endpoint in every mode. Keep-alives are
off so the client never replays a dropped GET on a reused connection, which
would count one fetch twice.
