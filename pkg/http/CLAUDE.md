# pkg/http — controller base, codecs, middleware

## Handler flow (the only sanctioned request/response path)

`this.Bind(r, &req)` decodes per Content-Type (415/400 problems) →
`this.Respond(w, r, status, v)` encodes per Accept (406 problem; nil v = no
body) → `this.Problem(w, r, err)` for every failure (typed `apierror` values
keep their status; unknown errors are logged with request ID and masked as
500). Never write JSON or call http.Error directly.

`apierror.Unavailable` (503 `unavailable`), `apierror.TooLarge` (413
`payload_too_large`) and `apierror.TooMany` (429 `too_many_requests`) refuse a
request on load, on size and on one caller's use; a header such as
`Retry-After` is set by the caller before `apierror.Write`.

A page (`app.Page`) is the one HTML path. Its template is parsed once, by a
package-level `var x = pkghttp.NewPage(fs, "name.html")` beside the
`//go:embed` line, so a template that does not parse panics with its name
when the program starts; a `*Page` is safe for concurrent use. Every screen
of a page, its error screens included, goes through
`this.RenderPage(w, r, status, page, data)`. `status` must be 200-599 and
not 204 or 304; anything else panics with the page's name before a byte is
written. The template runs into a buffer that refuses any write past 1 MiB
(1,048,576 bytes), which ends the run there. On success it sets
`Content-Type: text/html; charset=utf-8`, `Content-Security-Policy: default-src
'none'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; form-action
'self'; frame-ancestors 'none'; base-uri 'none'`, `X-Content-Type-Options:
nosniff`, `Referrer-Policy: no-referrer` and `Cache-Control: no-store`, then
the status and the body. A template that fails, or a page over 1 MiB, logs
one Error line `page render failed` with `page` (the template's name) and
`request_id` only, never the error text, which can hold the page's data, and
answers `this.Problem` with `apierror.Internal("internal server error")`, so
`Problem` logs nothing more and no byte of the page is sent. `NewPage` takes
no func map: a value the template computes is a method on the data.

## Limits (limits.go, sizes.go, listener.go, grace.go)

`NewLimits(config)` reads the `limit_*` keys into a `Limits`, each `int` in its
key's own unit; the keys, defaults and ranges are in its body. A key that is
absent, `""` or the integer 0 takes its default, so 0 never turns a limit off,
and an `int` config field the loaded file leaves out is safe. The text `"0"` is
refused like any other bad value. A number is an integer or text (an `env:`
field must be a string). The default of both in-flight shares is 8, or two
fifths of `limit_in_flight`, rounded down and at least 1, when that is less, so
that key can be lowered alone;
the subject's default never follows `limit_address_in_flight`. Two panics stop
the app at startup: `<key> must be a whole number from <min> to <max>`, and
`<key> must be below limit_in_flight` for either share, the address one first.

`NewLimiter(total, each, rate, burst, key, light)` counts requests by key, in
4,096 buckets under a hash seeded per limiter, so its memory is fixed and two
keys can share a bucket. Its `Middleware` answers `429` with no token left, then
`429` with the key's places held, then `503` with all places held (`total` 0 is
no such bound), each with `Retry-After: 1` and no log line; a refusal spends no
token. A light request spends a token and takes no place, and an empty key is
not limited, so a key function returns `""` only for a request that is meant to
be exempt.

- **The rule for a place:** either limit's place is held until the handler has
  returned **and** the answer is written or cut, whichever is later. So a
  handler that never returns keeps its place: heed `r.Context()`.
- `Buffered` holds the place it finds in its request's context until its
  handler goroutine ends, and drops it just before it reports the answer.
  Without one, as in `pkg/mcp`, it only buffers.
- A `Middleware` inside another's keeps its place until the outer one returns
  too, because the answer may be written after the inner one has returned. A
  third level would wait for the second and not for the answer.
- Tests that count by key pick keys with `apartKeys`: fixed ones collide in
  about 1 run of 4,096.

`CallerAddress(header, exempt, absent)` stores the caller's address, and
`CallerKey(ctx)` returns it with whether the named header gave it. Only the text
after the last comma of the header's last value is believed; without an address
there it is `RemoteAddr`'s and `absent` is called, which gets no argument so that
it cannot log the value. An IPv6 address is keyed by its first 64 bits, and a
`RemoteAddr` that is no address by `unknown`. `CallerKey` never returns a
subject, and is `""` and false where the address limit did not apply.

`LimitSizes(body, response, log)` goes directly inside `TimeoutMW`:

| Over | Answer | Log |
|---|---|---|
| `body`, by `Content-Length` | the 413 `request body too large`; the next handler never runs | none |
| `body`, in a chunked body | the read that passes it fails, and `Bind`, `ParseBody` and `Problem` make that error the same 413 | none |
| `response` | the 500 problem in place of the whole answer, headers included | one Error line, `response too large`, with `request_id` and `limit` |
| `body`, in a websocket message | the socket closes with code 1009, and `ReadSocket` returns the error | one Warn line, `socket message too large`, with no keys |

- The refused write returns an error, which `Respond` does not log. `response`
  bounds the buffer and not the encoding: `Respond` builds the whole answer
  before its one write.
- It bounds `Buffered`'s own buffer. A request with `Upgrade: websocket`, which
  `TimeoutMW` does not buffer, gets a buffer here that still hands over its
  connection; once it has, nothing is written from the buffer. Such a request
  has net/http's rule for a second answer: the first status and the headers set
  before it stand, where `Buffered` keeps the last status.
- Pages, the public sign-in routes and the connector do not meet it: a page keeps
  64 KiB of form and 1 MiB of page, `POST /auth/app/token` 1 KiB of body, the
  connector 256 KiB each way.
- `Upgrade` takes the socket's read limit from the request's context, and sets
  none without `LimitSizes`. A handler that needs another size calls
  `conn.SetReadLimit(n)` before its first read, and its app counts that size in
  its own memory sum.
- `SendMessage` does not report a lost message: once a write has failed, the
  socket's writer discards the rest until the handler closes `out`. A handler
  that reads in its loop returns when that read fails. One that only sends must
  also read, in a goroutine of its own, and return when that read fails;
  otherwise it keeps its place after its client has gone.
- A `ReadSocket` that meets a read deadline the handler set sends the client a
  close with code 1001 and logs nothing: that is the socket's stated end, which
  any client reaches by waiting, so it is no Error line.

`LimitListener(l, n)` counts connections, a websocket's included, each from its
accept until it is closed. At the cap `Accept` waits, and a new client gets no
answer until a slot is free. Nothing is logged.

- A closed connection stays counted while the kernel holds bytes its client has
  not acknowledged. `Close` returns at once and ends any read or write in
  progress; a client that has not taken its answer 15 s after the close loses
  the rest. A client that resets frees the slot within 100 ms.
- Every TCP connection gets 64 KiB buffers each way, so an answer nobody reads
  waits in its request's place and not in the kernel. Linux doubles the size.
- Linux only: the count of closed connections (elsewhere a connection closes at
  once), and the queue of clients not yet accepted, cut to 128 with an 8 KiB
  receive buffer each. The files are `listener_linux.go` and
  `listener_other.go`; CI does not build the second, so run
  `GOOS=darwin go vet ./pkg/http ./app` after a change here.
- A socket call that fails is ignored: the kernel's own sizes stay and a
  connection closes at once.
- It ends the one wait for a body that `BodyGrace` cannot. A request whose
  `Expect` is not `100-continue` gets a plain `417` from net/http itself, before
  any handler, and so meets no other limit and writes no log line; net/http then
  waits for a declared body until the read timeout. The connection sees that
  answer pass, a `417` that closes, and gives the body the same 250 ms.
- `CloseWrite` must stay reachable on the connection net/http gets, so a
  listener or connection wrapped around this one passes it on. Without it a
  `431` ends in a reset, and the client may never read it.
- `closeWait`, the 15 s, is read once, when the listener is made: a test sets it
  before that and restores it.

`BodyGrace(next)` gives the rest of a request's body 250 ms to arrive once the
answer is ready. The case it is for: a proxy that waits for whole headers,
reuses idle connections and passes a body on as it arrives. A refused caller
then sends its headers and one byte a second, net/http waits for that body until
the server's 15 s read timeout, and nine such requests a second hold all 128
connections.

- It covers what reaches the server's handler. net/http answers two kinds of
  request by itself: `OPTIONS *`, unless the server sets
  `DisableGeneralOptionsHandler`, as `Run`'s does; and an unknown `Expect`, which
  `LimitListener` covers.
- It runs before the first `Write` and not only when the handler returns,
  because net/http itself reads the body once an answer passes 2,048 bytes, and
  a problem repeats the request's path.
- It clears its deadline when the body has ended. net/http then keeps a read
  waiting on the connection, and a deadline that ran out there would cancel the
  next request's context.
- A client still sending after the 250 ms, or with more than 256 KiB left, gets
  its answer and then a closed connection. What a handler has not read when its
  answer starts is discarded.
- It goes outside every layer that wraps the writer, since `statusWriter` does
  not unwrap: inside one it does nothing. It does nothing in a test recorder
  either, so a test of it needs a real server. A hijacked connection is left
  alone, and nothing is logged.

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
  The connector's requests skip `TimeoutMW` too, and `pkg/mcp` runs
  `Buffered` inside its reader place instead.
- `Buffered(d, log)` is `TimeoutMW`'s body: the handler runs on a goroutine
  into a buffer with deadline `d`; the buffer is copied out, or
  `apierror.Timeout()` written when the deadline comes first. `TimeoutMW(d)` is
  its `Upgrade` check plus `Buffered(d, nil)`. One lock decides which side of
  the cut a panic is on. With nil, a panic before the cut is raised again on
  the caller's goroutine and one after it is dropped. With a log, every panic
  is logged at Error, never raised: `panic before timeout` (then `Buffered`
  writes the `500` problem `Recover` writes) or `panic after timeout`, each
  with `request_id`, `panic_type` (`%T`) and `stack` (at most 32 frames, one
  `<function> <file>:<line>` a line), never the value. `http.ErrAbortHandler`
  before the cut is raised again in both modes; after the cut it is dropped
  in both, and with a log it writes no line.
- `Buffered`'s cut is the context's end, not only the timer: when the
  handler returns with its context already done (the deadline passed, or the
  client went away), that is the cut, even if the handler returned first,
  and the answer is the `504`, not what the handler buffered.
- `afterBuffered` is a test hook, nil in production. Only the package's
  `TestMain` writes it, once, before `m.Run()`; a test never does. A test that
  waits on it registers a run (`newRun`) and tags its request with it.
- `RequestID` keeps the first `X-Request-Id` header (`Header.Get`) only when it
  is 1-64 bytes, each in `A-Z a-z 0-9 . _ -`; anything else, or no header,
  gets 16 random hex digits. The id reaches the response header, the context
  and every log line, so an unchecked value would be a log-injection and
  reflection channel.
- Recover never rewrites a committed response and re-panics ErrAbortHandler.
- Seven sites read the logged path (`pagectx.LogPath`) first. Without one,
  each is unchanged. With one: `RequestLogger`'s `path` is the logged path
  (else `r.URL.Path`); `Controller`'s five lines (`Upgrade`, `ParseParams`,
  `ParseBody`, `Respond`, `Problem`) keep only their message, `path` as the
  logged path (else `req.RequestURI`) and `err_type` (`%T`), plus
  `request_id` for `Problem`, dropping `err`/`error`, `params` and `body`;
  `apierror.Write` omits `instance` (else `r.URL.Path`); `Recover` logs
  `stack` and `request_id`, and `panic` only for a `runtime.Error`. So a
  route under a page's path, an API route included, loses its address and
  its error text in logs.
