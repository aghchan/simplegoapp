# pkg/http — controller base, codecs, middleware

## Handler flow (the only sanctioned request/response path)

`this.Bind(r, &req)` decodes per Content-Type (415/400 problems) →
`this.Respond(w, r, status, v)` encodes per Accept (406 problem; nil v = no
body) → `this.Problem(w, r, err)` for every failure (typed `apierror` values
keep their status; unknown errors are logged with request ID and masked as
500). Never write JSON or call http.Error directly.

## Pitfalls

- `RegisterCodec` at startup only — the registry is unsynchronized.
- `SetAuthMiddleware` before NewApp only — read once, unsynchronized. Never
  together with `auth.NewService` (`NewApp` panics). `HasAuthMiddleware`
  reports a non-nil hook, and `SetAuthMiddleware(nil)` clears it; a test that
  sets a hook clears it.
- `GetBytes(ctx, url, maxBytes)` is for fetches whose size and target must not
  move. It never follows a redirect (a `3xx` comes back as its status),
  refuses a `Content-Length` over `maxBytes` before reading, stops reading past
  it, and honours `ctx`'s deadline under the shared 10 s timeout. Every status
  returns with a nil error, so check it. `GET` and `POST` still follow
  redirects.
- `PostBytes(ctx, url, header, body, maxBytes)` is the bounded POST: no
  redirects, a response capped at `maxBytes`, status and headers returned once
  a response arrived (a failure with none returns 0, nil). It ends at `ctx`'s
  deadline, and after 10 s only when `ctx` has none. Four error kinds, told
  apart with `errors.Is`: `ErrNotSent` (no connection obtained, on HTTP/1.1 and
  HTTP/2 alike: refused dial, TLS, a bad URL or header, ctx ended before a
  connection; it also wraps `ctx`'s error when `ctx` had ended), `ErrTooLarge`,
  `ctx.Err()` (ctx ended after a connection, written or not), or a plain
  error. Only `ErrNotSent` is safe to retry: nothing reached the server. That
  includes a request that can never be sent, so a retry can fail the same way
  and callers bound their retries. The classification relies on net/http's
  `*Transport` firing `httptrace` GotConn, so a test seam replaces the dialer,
  never the RoundTripper; a RoundTripper that does not end in `*Transport`
  would report every failure as `ErrNotSent`.
- Add q-value-aware Accept negotiation BEFORE registering a second codec
  (known deferred item; first-match today).
- Spec mounts must pass `ErrorHandlerFunc: pkghttp.SpecErrorHandler` or
  param-binding failures regress to plaintext.
- Streaming (SSE/Flusher) is unsupported: the timeout middleware buffers
  responses; only websocket upgrades bypass (case-insensitive Upgrade check).
- Recover never rewrites a committed response and re-panics ErrAbortHandler.
