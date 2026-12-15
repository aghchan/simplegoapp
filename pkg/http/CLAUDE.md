# pkg/http — controller base, codecs, middleware

## Handler flow (the only sanctioned request/response path)

`this.Bind(r, &req)` decodes per Content-Type (415/400 problems) →
`this.Respond(w, r, status, v)` encodes per Accept (406 problem; nil v = no
body) → `this.Problem(w, r, err)` for every failure (typed `apierror` values
keep their status; unknown errors are logged with request ID and masked as
500). Never write JSON or call http.Error directly.

`apierror.Unavailable` (503 `unavailable`) and `apierror.TooLarge` (413
`payload_too_large`) refuse a request on load and on size; a header such as
`Retry-After` is set by the caller before `apierror.Write`.

## Pitfalls

- `RegisterCodec` at startup only — the registry is unsynchronized.
- `SetAuthMiddleware` before NewApp only — read once, unsynchronized. Never
  together with `auth.NewService` (`NewApp` panics). `HasAuthMiddleware`
  reports a non-nil hook, and `SetAuthMiddleware(nil)` clears it; a test that
  sets a hook clears it.
- `GetBytes(ctx, url, maxBytes)` is for fetches whose size and target must not
  move. It never follows a redirect (a `3xx` comes back as its status),
  refuses a `Content-Length` over `maxBytes` before reading, stops reading past
  it, and ends at `ctx`'s deadline or its own fixed 10 s, whichever is first.
  Every status returns with a nil error, so check it. Its oversize error is
  the exported `ErrTooLarge`. `GET` and `POST` still follow redirects.
- `GetBytes` and `PostBytes` share one no-redirect rule (`noRedirect`) and one
  bounded read (`readBounded`), and nothing else: each keeps its own client.
  `maxBytes` is the most body bytes read; below 0 it counts as 0 (only an
  empty body is read), and `math.MaxInt64` reads the whole body.
- `PostBytes(ctx, url, header, body, maxBytes)` is the bounded POST: the
  caller's header as given (no `Content-Type` added), no redirects, a response
  capped at `maxBytes`, status and headers returned once they arrived (a
  failure before them returns 0, nil). It ends at `ctx`'s deadline, and after
  10 s only when `ctx` has none. Errors, told apart with `errors.Is`, decided
  in this order:
  - `ctx.Err()` alone when the call's `ctx` (the 10 s default included) has
    ended, whatever else failed; never also `ErrNotSent`.
  - `ErrNotSent` when the transport asked for a connection and none was made:
    a refused or failed dial, DNS or TLS. It is `httptrace`'s `GetConn`
    without `GotConn`; a `GotConn` on any attempt of the call makes the error
    plain.
  - `ErrTooLarge` when the body or its `Content-Length` passes `maxBytes`.
  - A plain error otherwise: a failure after the connection, even before the
    write; a request that cannot be built or that the transport refuses before
    asking for a connection (a bad URL, a scheme other than `http`/`https`, no
    host, a bad header), which a retry repeats; and a transport that fires
    neither hook (a `RoundTripper` that never reaches net/http's
    `*Transport`; a wrapper that delegates to one fires both).

  Only `ErrNotSent` is safe to retry, and it can repeat, so callers bound
  their retries. A caller that sets `Idempotency-Key` or `X-Idempotency-Key`
  lets net/http replay the request on a new connection after a reused one
  failed; only a server that honours the key makes that safe. Tests replace
  the transport (a clone of an `httptest` server's or of
  `http.DefaultTransport`, or a clone with `DialContext` replaced, which is
  the dialer seam), `postDefaultTimeout` and `noRedirectClient.Timeout`.
- Add q-value-aware Accept negotiation BEFORE registering a second codec
  (known deferred item; first-match today).
- Spec mounts must pass `ErrorHandlerFunc: pkghttp.SpecErrorHandler` or
  param-binding failures regress to plaintext.
- Streaming (SSE/Flusher) is unsupported: the timeout middleware buffers
  responses; only websocket upgrades bypass (case-insensitive Upgrade check).
- Recover never rewrites a committed response and re-panics ErrAbortHandler.
