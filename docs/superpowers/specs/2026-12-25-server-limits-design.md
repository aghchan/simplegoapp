# Server-wide limits

- Size: full
- Status: in review
- From: owner ruling Q8, recorded in docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md:190-203; session https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

Paths are this repository at 284182b. "The connector design" is docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md. "The app-sessions design" and "the trips design" are docs/superpowers/specs/2026-12-25-app-sessions-design.md here and docs/superpowers/specs/2026-12-25-trips-design.md in thetraveler, both read on 2026-12-26, the first approved and merged at cebcd43, the second approved and merged at thetraveler f98f90f. `server.go` is net/http's at go1.25.0, the version go.mod:3 names (https://raw.githubusercontent.com/golang/go/go1.25.0/src/net/http/server.go, read 2026-12-26). "The probe" is a throwaway build of this design in a copy of the repository, run on 2026-12-26, before the review and after each of its rounds, on Linux 6.18 with go1.25.0 and not committed. The host's pages are outside this session's network, so a fact marked "search summary" was read on 2026-12-26 in a search engine's summary of the page named and is not verified; reading the page verifies it. "Delegated" marks a decision the coordinator made under the owner's 2026-12-25 authority.

## What we're building

Limits on what one connection, one request, one answer and one caller may cost the server, a cap on how many requests run at once, and a clean stop when the host asks. Every app built on the framework gets them with no code, and may change each in its config. One key is for the app to set: behind a proxy, the name of the header that holds the caller's address. Until it is set the limits hold, but every caller shares one address's allowance ("Security"). The first app that needs them is thetraveler, on a host with 512 MB of memory and 0.1 of a CPU.

## Why

`Run` sets a read and a write timeout and nothing else (app/app.go:253-267). About 34 anonymous connections, each sending 1 MiB of short header lines, exhaust a 512 MiB host (the connector design, :1883-1899). An API body and a response buffer have no cap (pkg/http/http.go:371, :396; pkg/http/middleware.go:154-167), one caller can take every database connection, since the pool is opened with no limit set (pkg/postgres/service.go:204-223), and a deploy cuts requests in flight, since `Run` never calls `Shutdown` (app/app.go:253-267). Why now: thetraveler is about to go public (ruling Q8 in "Decisions").

The app-sessions design says thetraveler's first public deploy "waits for all of" a list it hands here ("Scaling", Needed from the server-limits design). Which of its items still hold that deploy is the ruling on GOAL-6 in "Decisions". The coordinator corrects the sentence there; this PR does not edit that file.

Success: the request floods of A1 to A4, run with small limits, leave the process running and `/health` answering throughout; with the defaults, full places stay inside their memory figure (F2), and the connection flood of F1 leaves the process running, and `/health` answering once those connections have timed out; and an app under the limits sees no difference (P1).

"Delivery" §2 is there because the built N6 fails in CI for no fault of the code ("Decisions", the bound on waiting connections). It is done when N6 passes on a machine of any CPU count and still fails without step 4 of **Connection limit**.

## Goals, non-goals, anti-goals

Goals:

1. Memory: no number of callers, signed in or not, makes the process hold more than the sum in "Scaling", Memory, beside what the app itself keeps between requests, as long as one request holds no more than the figure for a place there. That section gives the rule for an app whose requests hold more. On a 512 MiB host the sum rests on `GOMEMLIMIT` ("Infrastructure and dependencies", Host): without it the heap may reach about twice its live bytes. On a machine with many CPUs the waiting connections hold more than the sum counts for them (**Connection limit**, Bounds). Done: H1, H2, N1, N2, N6, N7, B1, B2, F1, F2, F3.
2. Share: one address, or one signed-in person on the app's own routes, cannot take every place, every database connection, or all 60 web sign-in exchanges of a minute (**Exchange share**, Bounds). Done: A1 to A7, A12, C1, S1, E1, E2. It needs callers told apart, so behind a proxy it needs `limit_client_ip_header`. It does not cover the connections themselves: "Security" says what one client can do to those, and V1 checks it on the host.
3. A request holds its place until its handler has returned, not until its answer was cut (delegated; the app-sessions design's SCL-9 ruling). Done: A2.
4. Defaults: an app with no new config key is protected from running out of memory or database connections, and each key can be changed. Done: C1, C2, P1.
5. Stop: on `SIGTERM`, requests that finish within `limit_shutdown_seconds` are answered before the process exits; websockets are not covered (**Clean stop**, Applies). Done: D1, D2, D3, and V2 on the host.

Non-goals:

- A web application firewall, protection from many addresses at once, and coordination between instances (delegated).
- The limits the connector and the pages already have (pkg/mcp/limits.go:8-13, pkg/mcp/handler.go:24-29, app/router.go:527). They stay as they are.
- How often a signed-in person calls the connector, which that design left open (:186-188); its 8 running calls a person (pkg/mcp/limits.go:10) still hold.
- Every question in "Inherited questions" marked declined.

Anti-goals:

- An honest page load of up to `limit_address_burst` web app files, or a health check, refused by a rate or a count meant for a flood. A connection flood can still keep a health check waiting ("Security").
- A limit an attacker resets by sending a header. One exception is left: `Upgrade: websocket` still lifts the 10 s cut on a route of the app's own ("Decisions"). The rates, the places and both size limits hold for such a request (B5).
- A place that leaks: one not given back once its handler has returned. A handler that never returns keeps its place, by goal 3; "Failure and rollback" says for how long.

## Fit with existing features

The middleware chain (app/app.go:146-154) becomes, outermost first, with the new layers in bold: `logPathMW` when the app has pages, **body grace**, `RequestID`, `RequestLogger`, `Recover`, `CORS`, **address limit**, the timeout slot (`TimeoutMW`, then **size limits**), the auth slot, **subject limit**, the inner handler. **Size limits** is composed with `TimeoutMW` before `skipConnector` and `publicTimeout` wrap the slot (app/app.go:135-144), so a page, the web callback and the connector never meet it and keep their own caps, while a request that takes `TimeoutMW`'s websocket bypass does.

Refusals come in that order. An address over its limit gets `429`, or anyone `503` with no place left, whatever the body. Then a `Content-Length` over the limit gets `413`, signed in or not, with no token check, no session lookup and no subject token spent. Then `401`, then the subject's `429`. A chunked body declares no length, so it gets `413` only when the handler reads past the limit, after both.

**Server settings** (in app/app.go, `Run`, changed)
- Is: the `http.Server` gains `MaxHeaderBytes`, `ReadHeaderTimeout`, `IdleTimeout` and `DisableGeneralOptionsHandler: true`; `ReadTimeout` and `WriteTimeout` stay 15 s.
- Inputs: `limit_header_bytes`, `limit_header_seconds`, `limit_idle_seconds` ("Infrastructure and dependencies", Config keys).
- Does: (1) refuses headers over the size; (2) closes a connection whose headers have not all arrived in time; (3) closes a connection idle for longer than the idle time; (4) passes `OPTIONS *` to the chain, where net/http answered it itself, outside every limit, so it is counted and logged like any path no route serves.
- Fails: over the size, net/http itself answers a plain-text `431` and closes. It cannot be problem+json: no handler has run. Late or idle, the connection closes with no answer. None is logged by the framework. A client may retry with smaller headers.
- Bounds: net/http allows 4,096 bytes above the setting (server.go:931-942), so 20,480 at the default.
- Applies: every connection of every app that calls `Run`. A test that calls `Handler()` meets none of it.
- Tests: H1, H2, H3, N3, F3, P1.
- Sources: app/app.go:253-267; as built, app/app.go:461-471 and app/run_test.go:229-250 at 758c9cd; the `431` text is at server.go:2049-2050; net/http answers `OPTIONS *` itself unless `DisableGeneralOptionsHandler` is set (server.go:3002-3004, :3336-3337). The probe's 21,000-byte header got the `431` and its 20,300-byte one did not.

**Connection limit** (in pkg/http/limits.go, new; used by `Run`)
- Is: `func LimitListener(l net.Listener, n int) net.Listener`, a listener that counts the connections it has accepted and not yet seen closed, calls `SetReadBuffer` and `SetWriteBuffer` with 64 KiB on each TCP connection, and on Linux, the host's system, bounds what the kernel keeps for connections not yet accepted and for closed ones. Each connection it returns passes `CloseWrite` through.
- Inputs: `limit_connections`.
- Does: (1) holds at most `n` accepted connections, a websocket's included until it closes; (2) fixes each connection's kernel buffers, so an answer a client does not read waits in the request's place and not in the kernel; (3) lets net/http end its sending side before it closes, so a `431` is read whole; (4) on Linux, as it is made, sets `SO_RCVBUF` to 8 KiB on the listening socket, whose size a waiting connection takes, and calls `listen` on it again with a queue of 128, where Go asks for the system's `somaxconn`, 4,096 on the probe's; (5) on Linux, when a connection is closed while the kernel still holds bytes its client has not acknowledged (`TIOCOUTQ`), ends the sending side and any read or write in progress, keeps counting the connection, and closes it once the client has them or, 15 s later, discards them; (6) when a `417` that closes the connection is written, sets the read deadline to the 250 ms of **Body grace**. net/http answers an `Expect` other than `100-continue` that way itself, with no handler run, and then waits for a declared body until the 15 s read timeout; a handler's own `417` that keeps its connection is left alone.
- Fails: at the cap a new connection waits in the kernel's accept queue, with no answer, until one closes; with the queue full the kernel drops the attempt and the client's kernel tries again, later each time. A client that has not taken its answer 15 s after the close loses the rest. Nothing is logged. A failed buffer, queue or `TIOCOUTQ` call is ignored: the connection works with the kernel's own sizes and closes at once.
- Bounds: Linux doubles the size it is given: `getsockopt` in the probe read 131,072 bytes each way. The probe's 200 clients that never read a 786,516-byte answer held 53,338 pages of 4 KiB (208 MiB) of socket memory before and 6,484 (25 MiB) after.
  - Waiting. At most 128 + the number of CPUs that handle arriving connections, counted as distinct connections: 129 on 1 CPU, 130 on 2, 132 on 4. With the cap full and 1,000 more clients sending without pause, the probe's queue held 129 or 130 connections, where 128 were asked for. The kernel charged each at most 16,477 bytes of memory, about its doubled 16 KiB, and that memory held at most 14,600 bytes of unread data (12,288 when a client wrote 64 KiB at a time): (128 + CPUs) × 16,477 bytes, which is 2.07 MiB on 4 CPUs and rounds to 2 MiB up to 31 (159 × 16,477 bytes = 2.50 MiB). "Scaling", Memory, uses the 2 MiB for a 512 MiB host; each CPU past 31 adds 16,477 bytes to it, so 64 make 192 × 16,477 bytes = 3.02 MiB. Without step 4 all 1,000 were queued with 122 MiB unread.
    - Why the CPUs. Linux admits a connection while the queue's count is at or under the length asked for, so a 129th enters. It makes that check with no lock held and adds the connection later, under a lock, without checking again, so each other CPU that is handling a client's last handshake packet at that moment adds one more. Nothing takes them out again, so the figure is a steady state. Linux v6.18, read 2027-01-01: https://raw.githubusercontent.com/torvalds/linux/v6.18/include/net/sock.h, :1070-1073; https://raw.githubusercontent.com/torvalds/linux/v6.18/net/ipv4/tcp_ipv4.c, :1773-1774; https://raw.githubusercontent.com/torvalds/linux/v6.18/net/ipv4/inet_connection_sock.c, :1400-1422. That a CPU adds at most one is the reading of two investigations of 2027-01-01, on Linux 6.18.44 with 4 CPUs, and no kernel line read promises it. Their evidence: a throwaway listener with step 4's settings that never accepts held, as distinct connections, 129 in all 1,800 trials on 1 CPU, at most 130 in 1,800 on 2, at most 131 in 300 on 3, and 132 in 870 of 3,300 on 4, never more, with the same count in both samples of every trial. A third run of it for this revision gave at most 129, 130 and 131 in 200 trials each on 1, 2 and 4.
    - The listener accepts nothing at the cap, since `Accept` takes a place before it calls the system's (pkg/http/listener.go:46-52 at 758c9cd), and step 4 is built as written (pkg/http/listener_linux.go:10-12, :31-32 at 758c9cd). So the 130 this design gave until revision 8 was one probe's highest reading and not a bound, and no code is at fault.
  - Closed. The probe's 400 clients, each with a 2 KiB receive buffer, that asked for 60 KiB with `Connection: close` and read none left 400 closed connections holding it without step 5, 500 of them for over 220 s in another run. With step 5 never more than 128 held any, so a closed connection is inside step 1's count. The 15 s is the write timeout, what a client has for a larger answer. An idle connection is kept longer, so this makes no flood cheaper.
- Applies: every connection.
- Tests: N1, N2, N3, N4, N6, N7, H1, F1, F3.
- Sources: step 6 as built, pkg/http/listener.go:82-100 at 758c9cd. net/http's own `417` is written at server.go:2082-2090 and :2217-2232, and then closes the request's body (:1714-1716). net/http half-closes only through a `CloseWrite` method (server.go:1808-1825). `netutil.LimitListener` (`golang.org/x/net` v0.57.0, https://raw.githubusercontent.com/golang/net/v0.57.0/netutil/listen.go, :77-87, read 2026-12-26) returns a connection without one, so the `431` ended in a reset; with this listener the probe read it to a clean end 20 times of 20. That is why the count is written here. Go passes `listen` the system's `somaxconn` (https://raw.githubusercontent.com/golang/go/go1.25.0/src/net/sock_linux.go, :34-54, read 2026-12-26). The connector design measured the same kernel growth, about 0.77 MiB a connection (:1780-1792).

**Body grace** (in pkg/http/limits.go, new)
- Is: `func BodyGrace(next http.Handler) http.Handler`. It gives `next` a writer of its own, which passes `Hijack` through.
- Inputs: None, because the 250 ms is a constant.
- Does: for a request that declared a body or sent one in chunks, once, before its first `Write` goes to the server or when `next` returns, whichever comes first: (1) stops if the connection was hijacked, which a zero-length `Write` reports; (2) sets the connection's read deadline to 250 ms from then with `http.NewResponseController`, and stops if that fails, since the read of step 3 would have no end; (3) reads and discards what is left of the body, up to net/http's own 256 KiB; (4) clears the deadline if that read met the body's end or found the body closed. net/http sets a new deadline for the next request on the connection.
  - Why before the first `Write`: net/http does not wait for the handler to return. The write that takes an answer past 2,048 bytes (server.go:341) reads the rest of the body itself (:1429-1454), under the 15 s read timeout. A caller can make any refusal that long, since a problem repeats the request's path (pkg/http/apierror/apierror.go:63-74).
  - Why step 4: once a body has ended, net/http keeps a read waiting on the connection, and an error on it, a deadline's included, cancels the context of every later request there (server.go:687-737, :769-774). It stops that read only after the answer is written (:1700-1712), so with a slow client the deadline ran out first, and in the probe the next request on the connection began cancelled. With step 4 all nine ways of reading or not reading a body that it tried left the next request's context live.
- Fails: a client still sending gets its answer when step 3 ends, at most 250 ms after step 2, and then a closed connection. An error from `SetReadDeadline`, as from a writer with no connection under it, ends the steps with nothing read, and the answer goes out as without them. A websocket is left alone, whether or not its handshake declared a body.
- Bounds: without it, net/http waits for up to 256 KiB of unread body (server.go:1139-1148, :1453-1454) until the 15 s read timeout, so a refused caller sending one byte holds a connection for 15 s, and 128 / 15 = 9 such requests a second hold them all. With it that takes 128 / 0.25 = 512 a second, and each needs a connection of its own, which cost the probe about 0.26 ms of CPU, its client included: 0.13 s of CPU a second, where the host has 0.1. So the CPU gives way first. The probe measured 15.0 s for a `429` without it, and with it 0.25 s for a `429`, a `GET /health` and a preflight. With the steps run only once `next` had returned, answers of 3,305 and 9,156 bytes still took 15.0 to 15.3 s; run before the first `Write`, every answer of 296 to 15,306 bytes took 0.25 s.
- Applies: every request that reaches the chain, exempt ones included; net/http's own `417` does not, and is the connection's (**Connection limit**, Does 6). What a handler has not read when its answer starts is discarded. No handler loses by that: **Size limits** and `Buffered` hold an answer back until the handler has returned or been cut, and `GET /health` (app/router.go:226-230) and `CORS` (pkg/http/middleware.go:320-339) read no body. The connector keeps its own `Connection: close` on a refusal and on its `504` (pkg/mcp/handler.go:180-212), which lets the answer go before the body is read but not the connection; its answer now waits for step 3 too. It is outside every layer that wraps the writer, since the framework's `statusWriter` does not unwrap (pkg/http/middleware.go:105-124).
- Tests: N3, N5.
- Sources: as cited above; `Write` on a hijacked connection returns `ErrHijacked` (server.go:1664-1672), where `SetReadDeadline` does not check for one (:499-501).

**Limiter** (in pkg/http/limits.go, new)
- Is: `func NewLimiter(total, each, rate, burst int, key func(*http.Request) string, light func(*http.Request) bool) *Limiter` with `func (this *Limiter) Middleware(next http.Handler) http.Handler`. It holds one mutex, a count of places, and 4,096 buckets, each with a count of places, a token balance and the time it was last filled.
- Inputs: `total` 0 means no server-wide count. `key` returning `""` means the request is not limited. `light` reports a request that spends a token and takes no place; nil means none does.
- Does: (1) picks the key's bucket by a hash seeded at startup; (2) refills it at `rate` tokens a second up to `burst`, a new bucket being full; (3) refuses with no token left, then, unless the request is light, with `each` places held, then with `total` places held; a refusal spends no token and takes no place; (4) otherwise spends one token, takes one place unless the request is light, puts the place in the request's context and runs `next`; (5) gives the place back when every hold on it is dropped. `Middleware` has one hold, dropped when `next` returns or panics. `Buffered` takes a second, on the place it finds in its own request's context, before it starts its goroutine, and drops it when that goroutine ends (pkg/http/middleware.go:220-265, changed by two lines). That place is the address limit's. The subject limit runs inside the goroutine, and the answer is written after the goroutine ends (pkg/http/middleware.go:282-289), so its `Middleware`, whose own hold ends with the handler, puts a second hold on its place that the address limit's `Middleware` drops when it returns. The two find each other through the request's context; when the address limit's `Middleware` has already returned, there is nothing to wait for and no second hold is taken. So either limit's place is held until the handler has returned and the answer is written or cut, whichever is later.
- Fails: `429` or `503` with `Retry-After: 1` ("API contract"). The only log is the request's own `request` line with its status, which carries no address. The client may retry.
- Bounds: 4,096 × 40 bytes = 160 KiB, whatever the number of callers. Two keys share a bucket with a chance of 1 in 4,096, and the seed keeps an attacker from choosing whose.
- Applies: the two uses below. `Buffered` without a place in the context, as in `pkg/mcp`, behaves as today.
- Tests: A1, A2, A3, A4, A6, A9, A10.
- Sources: the two-hold place is the connector's own (`takeReader`, pkg/mcp/limits.go:52-77). `Buffered`'s goroutine outlives its answer (pkg/http/middleware.go:187-189, :270-276). `rate.Limiter` of `golang.org/x/time`, already in the build (go.mod:133), is not used: the refill is one line of arithmetic under a mutex the place counts need anyway, and the library adds a second mutex to each bucket and 80 bytes (v0.15.0, measured in the probe) where the balance and time take 32.

**Address limit** (in app/app.go, `NewApp` and `Handler`, changed)
- Is: one `Limiter` per app with `limit_in_flight`, `limit_address_in_flight`, `limit_address_rate` and `limit_address_burst`, keyed on the caller's address. `func CallerKey(ctx context.Context) (key string, named bool)`, in pkg/http/limits.go, gives a handler that key and whether it was read from the named header.
- Inputs: the header `limit_client_ip_header` names, and `RemoteAddr`.
- Does: (1) with a header named and present, takes the text after the last comma of its last value; (2) when that is not an IP address, or no header is named or sent, takes `RemoteAddr`'s; (3) keys an IPv4 address whole, an IPv4-mapped one as IPv4, and an IPv6 address by its first 64 bits; (4) stores the key for `CallerKey`, which never returns a subject: the subject limit does not write that value. It is `""` and false wherever this limit did not apply: `GET /health`, the connector, or no limiter in the chain.
- Fails: **Limiter**, Fails. Two Warn lines, neither with an address or a header's value in it: with `ENV=PRODUCTION` and no header named, `NewApp` logs `limits: no client address header, callers behind a proxy share one allowance`; and the first time in a process that a named header is absent or its last value is not an IP address, on a request this limit counts, the app logs `limits: client address header missing or not an address, callers share one allowance` with the header's name. The request is served under `RemoteAddr`'s key.
- Bounds: the config table's.
- Applies: every request that reaches the timeout slot: API, pages, the callback, and paths no route serves. A websocket is counted, in its address's places and in the total, until its handler returns; an app whose handler hands the socket on and returns counts it itself. An app with websockets sets `limit_in_flight` to the sockets it expects open plus its ordinary requests, raises `limit_address_in_flight` and, with sign-in, `limit_subject_in_flight` for the sockets one address or person opens, keeps the total under `limit_connections`, and works its own memory and database sums, since the defaults' sums are for 20. A route that receives messages over the body limit calls `conn.SetReadLimit(n)` on the connection `Upgrade` returns, before its first read; that changes that socket route alone, and the app counts the size in its own memory sum. The address and subject rates are spent once, at the handshake; nothing here limits how many messages an open socket sends, so an app whose socket handler does costly work per message limits that rate itself. The trips design names no websocket, so thetraveler needs none of this. A web app file (the app-sessions design, `app.WebApp`) is light: it spends a token and takes no place, since places bound database connections and buffered answers and a file uses neither. Not counted: `GET /health`; a request the router hands the connector (`isConnector`, app/app.go:136-138), whose callers share the addresses of Claude's servers and which has its own 40 places; and a preflight, which `CORS` answers first (pkg/http/middleware.go:330-335).
- Tests: A1, A3, A5, A6, A7, A8, A9, S1.
- Sources: as cited above. The trips design counts the connector apart too (its "Fit with existing features", Server limits, 2). Claude calls an MCP server from a fixed set of addresses that all of Anthropic's customers share (https://platform.claude.com/docs/en/api/ip-addresses, read 2026-12-26).

**Subject limit** (in app/app.go, `NewApp` and `Handler`, changed)
- Is: a second `Limiter` with `total` 0, `limit_subject_in_flight`, `limit_subject_rate` and `limit_subject_burst`, keyed on `auth.FromContext(r.Context())`'s `Subject`.
- Inputs: the identity the auth slot verified (pkg/auth/middleware.go:17-21, :50).
- Does: holds one person to a share of their own, whatever addresses they call from, and keeps each place until the answer is written (**Limiter**, Does 5). It stores nothing for `CallerKey`.
- Fails: **Limiter**, Fails.
- Bounds: the config table's.
- Applies: a request with a verified subject, but not the connector's (`skipConnector`, app/app.go:163-174). With no sign-in registered, on a public route, or with a `SetAuthMiddleware` hook, there is no subject and no limit.
- Tests: S1.
- Sources: asked for by the trips design ("Fit with existing features", Server limits, 3; its delegated ruling SEC-2), whose own figures it sets by config.

**Size limits** (in pkg/http/limits.go, new; pkg/http/middleware.go and pkg/http/http.go, changed)
- Is: `func LimitSizes(body, response int, log logger.Logger) Middleware`; a maximum on the buffer `Buffered` already makes (`bufferedWriter`, pkg/http/middleware.go:154-182), which `LimitSizes` sets, so there is no second buffer; and changes to six `Controller` methods.
- Inputs: `limit_body_bytes`, `limit_response_bytes`.
- Does: (1) refuses a request whose `Content-Length` is over the body limit; (2) wraps the body in `http.MaxBytesReader`; (3) the buffer refuses, whole, a write that takes it over the response limit, as `pageBuffer` does (pkg/http/page.go:39-51), and once the handler returns the whole answer, headers included, is replaced with a `500`; (4) gives an `Upgrade: websocket` request, which `TimeoutMW` does not buffer (pkg/http/middleware.go:194-197), a buffer of the same kind that hands over the connection when asked, so an answer written without taking the connection meets the same limit; (5) `Bind`, `ParseBody` and `Problem` turn an error that wraps `*http.MaxBytesError` into `apierror.TooLarge("request body too large")`, so a handler that reads `r.Body` itself and passes the error to `Problem` answers the same `413`; their other errors are as today; (6) `Upgrade` sets the connection's `SetReadLimit` to the body limit, as a default the handler may change (**Address limit**, Applies); (7) `Respond` logs no `encoding response` line for a write the buffer refused.
- Fails: body, `413`, with no `parsing payload` and no `unhandled error` line; a handler that writes its own answer for a read error keeps that answer. Answer, the `500` problem and one Error line, `response too large`, with `request_id` and `limit`; retrying does not help. A websocket message over the limit closes the socket with code 1009, which the library sends (gorilla/websocket v1.5.3, https://raw.githubusercontent.com/gorilla/websocket/v1.5.3/conn.go, :924-926, read 2026-12-26), and `ReadSocket` logs one Warn, `socket message too large`, with nothing from the message, in place of its Error line, and returns the error as today. That is at most one line a socket, and each new socket spends a token of its address's rate.
- Bounds: the config table's. The response limit bounds the framework's copy: `Respond` encodes the whole answer in memory before its one write (pkg/http/http.go:404-423, pkg/http/codec.go:28), so an answer far over the limit is built once and then refused. "Scaling", Memory, counts both copies of an answer at the limit.
- Applies: requests inside `TimeoutMW` ("Fit with existing features", the chain). Pages keep 64 KiB and 1 MiB (app/router.go:527, pkg/http/page.go:15), the connector 256 KiB each way (pkg/mcp/handler.go:26, pkg/mcp/call.go:21).
- Tests: B1, B2, B3, B4, B5.
- Sources: `Bind` and `ParseBody` read with no cap (pkg/http/http.go:370-401); `Problem` masks an error it does not know as a `500` (:427-440); `Upgrade` sets no read limit (:293-314); `ReadSocket` logs an Error for any other read error (:316-331); `Respond` logs one for any failed write (:418-422).

**Socket writer** (in pkg/http/http.go, `writeSocket`, changed)
- Is: `func writeSocket(conn *websocket.Conn, out <-chan []byte)`, as today: the goroutine `Upgrade` starts, which sends what a handler puts on `out`.
- Inputs: the connection, and `out`, which holds one message (pkg/http/http.go:308).
- Does: (1) sends each message; (2) once a write has failed, goes on receiving from `out` and discards what it gets, until the handler closes `out`. So `SendMessage` never waits for a client that has gone, and a handler that reads in its loop, as the documented one does, reaches the read that reports the close, returns, and gives its place back. `SendMessage` does not report the loss (pkg/http/http.go:333-348), so a handler that only sends must also read, in a goroutine of its own, and return when that read fails; otherwise it keeps its place after its client has gone.
- Fails: after a failed write the messages are lost, and nothing is logged, as today. A handler that never closes `out` leaves the goroutine waiting, as it does today while no write has failed.
- Bounds: None, because there is one such goroutine a socket, as today, and its writes get no deadline ("Decisions"): with a client that stays connected and reads nothing the handler waits in `SendMessage`, and the socket keeps its place, as a silent one does.
- Applies: every connection `Upgrade` returns.
- Tests: A12.
- Sources: today the goroutine returns at the first failed write (pkg/http/http.go:442-448) and `SendMessage` then waits on `out` for good (:345), in the loop docs/BEST_PRACTICES.md:461-481 gives every socket author and app/controller/example/controller.go:57-75 has. In the probe, a client that sent 50 messages to that controller and disconnected left its handler running and its place taken 5 s later; with step 2 the handler returned within 10 ms, after 200,000 messages too.

**Exchange share** (in pkg/auth/weblimit.go, changed)
- Is: `const maxExchangesPerCaller = 15`; `start` becomes `start(now time.Time, caller string)`, and each start in the window keeps a hash of its caller, seeded at startup, and never the address.
- Inputs: the key from `pkghttp.CallerKey(ctx)` when it was read from the named header, else `""`, which is held only to the limits of today.
- Does: refuses a caller with 15 starts in the last 60 s, before the instance's own 60 are reached.
- Fails: as the exchange limit does today: `Failed(unavailable, …)` and its Warn line (pkg/auth/webcallback.go:189-194).
- Bounds: a quarter of the 60, so it takes four addresses to use up a minute's exchanges where it took one; 15 sign-ins a minute is more than one household's. The 4 in flight at once (pkg/auth/weblimit.go:9) stay shared by all callers: each lasts at most 5 s (pkg/auth/webcallback.go:34-36), so while WorkOS is that slow one address's 15 starts can hold all four for 15 × 5 / 4 = 19 s of a minute, and another sign-in in that time ends `unavailable`.
- Applies: the web callback, and the phone callback once the app-sessions build adds it to the same limiter. Only where the header tells callers apart: when every caller has the proxy's address, a share of 15 would be the whole app's, a cheaper lockout than today's 60.
- Tests: E1, E2.
- Sources: pkg/auth/weblimit.go:8-52. The address rate alone allows 20 × 60 = 1,200 a minute, so it does not protect the 60.

**Clean stop** (in app/app.go, `Run`, changed)
- Is: `Run()` keeps its signature and handles `SIGTERM` and `SIGINT`.
- Inputs: the signal; `limit_shutdown_seconds`.
- Does: (1) stops catching signals, so a second one ends the process at once, and logs Info `stopping server`; (2) calls `Server.Shutdown`, which stops accepting, closes idle connections and waits for requests in flight; (3) returns, so `main` returns and the process exits 0.
- Fails: past the time allowed, logs Warn `requests cut at shutdown` and returns; those callers see the connection drop. When the listener cannot open or serving fails, logs Fatal `server stopped` with the error, which exits 1; today the error is dropped (app/app.go:266) and the process exits 0.
- Bounds: "Infrastructure and dependencies", Config keys, the row's working.
- Applies: requests and nothing else. A websocket, a handler still running after its `504`, and a goroutine an app started end with the process, with no notice. So background work must keep its state in the database and be resumable; the host may restart the app at any time anyway (https://render.com/docs/free, search summary of 2026-12-25), which no stop hook would cover.
- Tests: D1, D2, D3, D4, D5.
- Sources: app/app.go:253-267; `Fatal` exits (pkg/logger/CLAUDE.md:14-15). A Go program that does not catch `SIGTERM` or `SIGINT` exits on it (https://raw.githubusercontent.com/golang/go/go1.25.0/src/os/signal/doc.go, :38-39, read 2026-12-26).

What an existing app sees when it takes this version:

| Existing thing | Afterwards |
|---|---|
| Every app | The defaults of the config table. The existing tests of `app`, `pkg/http`, `pkg/auth` and `pkg/mcp` met P1 against the probe, which lacked only the wiring of light requests. |
| recruiter | Nothing until it moves off v0.3.1 (/home/user/recruiter/go.mod:6). Then the defaults; it serves its owner on localhost (/home/user/recruiter/main.go:46-48). |
| `ParseBody` callers | A body over the limit is `413`, where any `ParseBody` error passed to `Problem` is a masked `500` today, and writes no `parsing payload` line. |
| Handlers that read `r.Body` themselves | A body over the limit is a read error; passed to `Problem` it is the `413`, with no `unhandled error` line. |
| `ReadSocket` callers | A message over the body limit fails as **Size limits**, Fails, has it. An app that expects larger ones adds `conn.SetReadLimit(n)` after `Upgrade`. |
| Websockets | A handler that reads now ends once its client has gone, where a failed write could leave it waiting for good; one that only sends must also read (**Socket writer**). Each now takes a place, where nothing counted them before: **Address limit**, Applies, says for how long and what such an app sets, and the config table has the defaults. |
| `OPTIONS *` | net/http's empty `200` becomes what the app answers a path no route serves: a `404` in an app with a page, a `401` with sign-in and no token, mux's redirect with neither (app/CLAUDE.md:378-381 at 758c9cd). |
| `X-Request-Id` (owner, Q9) | No change: `RequestID` already checks it in every app (pkg/http/middleware.go:38-67, tested at pkg/http/middleware_test.go:244-290). Nothing is left to close. |
| CLAUDE.md files | pkg/http, app and pkg/auth describe their new parts; app/CLAUDE.md also carries the duty of "Delivery" §1 on web app files. docs/BEST_PRACTICES.md §4 gains the config table with each key's `env:` name, that 0 or unset means the default and no limit is turned off with 0, what an app with websockets sets, the `conn.SetReadLimit(n)` line for larger messages included, that a socket handler that only sends must also read (**Socket writer**, Does), what the handshake-only rates leave to the app (**Address limit**, Applies), the rule for `limit_in_flight` ("Scaling", Memory), the app's own rows included, that an app behind a proxy sets `limit_client_ip_header`, and the host's two settings, `ENV=PRODUCTION` and `GOMEMLIMIT` ("Infrastructure and dependencies", Host), :219-229 being widened from a host that serves a connector to every one. |

Duplication: `pkg/mcp/limits.go` and `pkg/auth/weblimit.go` also count callers. They stay: the first is keyed after sign-in with two kinds of place (pkg/mcp/limits.go:8-23), the second bounds calls to WorkOS (pkg/auth/weblimit.go:8-22). The limiter is not shared with them, since that would redesign limits that are out of scope.

**Inherited questions.** Each question an earlier design handed here, and its answer:

| Question | Answer |
|---|---|
| Header size and time; open connections; kernel send buffers (the connector design, :190-203) | **Server settings**, **Connection limit**. |
| `TimeoutMW`'s buffer (same) | **Size limits**, and the address limit's place is held while the answer is written. |
| `TimeoutMW`'s websocket bypass (same; :2486-2494) | Kept for the 10 s cut, declined in "Decisions"; now under both limiters and both size limits. |
| A log write that cannot block (:205-223) | Declined in "Decisions". The connection limit now bounds the requests that wait on it to 128. |
| A mark when zap drops lines; a test of zap's sampler (same; :5095-5132) | Declined in "Decisions". |
| The length of a `request` line (same) | Bounded by the header limit: a path of at most 20 KiB, about 40 KiB once escaped, where it was about 2 MB (:2107-2114). |
| The log volume against the host's price (same) | The hosting design's. Its input: the sampler writes the first 100 lines of one message a second and 1 in 100 after (:2088-2089), so at the 900 requests a second that use up the CPU ("Scaling", What breaks first) 100 + 8 = 108 `request` lines, about 4.3 MB a second if every path is as long as the row above allows. |
| Logging a panic after the cut on every route (:4408-4418) | Declined in "Decisions". |
| A per-caller limit (the pages design's non-goal, docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md:119-121; the app-sessions design, "Scaling") | **Address limit**, **Subject limit**, **Exchange share**. |
| `WriteTimeout` (the app-sessions design, "Scaling") | Unchanged. |
| Pool limits and a call deadline for `pkg/postgres` (same) | Declined in "Decisions"; a later design ("Delivery"). |
| A server-wide count apart from the connector, a bound for a caller with no subject, a cap that admits an itinerary (the trips design, "Fit with existing features") | `limit_in_flight`; **Address limit**; 850,000 bytes is under the 1 MiB default. |

## API contract

None in `api/v1/openapi.yml`: these answers come from the framework around every route, as its `504` (pkg/http/middleware.go:275) and `401` (pkg/auth/middleware.go:56-59) do, and the file lists neither: its only error answers are a `400` and a `404` (api/v1/openapi.yml:37, :52). Each is RFC 9457 problem+json through `apierror`:

| When | Status | `code` | `detail` | Header |
|---|---|---|---|---|
| An address or a person is over their rate or places | 429 | `too_many_requests` | `too many requests` | `Retry-After: 1` |
| The server has no place left | 503 | `unavailable` | `server busy` | `Retry-After: 1` |
| The body is over the limit | 413 | `payload_too_large` | `request body too large` | none |
| The answer is over the limit | 500 | `internal` | `internal server error` | none |

The constructors of the last three exist (pkg/http/apierror/apierror.go:33-39). No `detail` is built from what the caller sent. A `429` or `503` means the handler did not run, so any method may be retried.

**TooMany** (in pkg/http/apierror/apierror.go, new)
- Is: `func TooMany(detail string) *Error`.
- Inputs: `detail`, the text the client sees. It is not checked, as in the other constructors.
- Does: returns an `Error` with the status and `code` of the table's first row.
- Fails: None, because it only fills a struct.
- Bounds: None, because its one input is a fixed text in the framework.
- Applies: **Limiter** uses it for a rate or place refusal and sets `Retry-After` itself. A controller may pass one to `Problem`.
- Tests: A1, A11.
- Sources: the shape of its neighbours, pkg/http/apierror/apierror.go:19-42; `Write` renders it (:57-78).

## Data model and migrations

None: every count is in memory, and a restart clears it.

## Scaling

**Load.** thetraveler's design point is 10 people at one request a second each, 10 a second, and ten times that is 100 (the app-sessions design, "Scaling", Load). At an assumed 200 ms a request that is 2 and 20 requests at once: a tenth of the 20 places, and all of them. So at ten times some callers get `503` unless requests are quicker than that. Whether the CPU gets that far is worked in "What breaks first".

**Cost.** Each request takes one mutex twice for its address and twice for its subject, each for a few arithmetic steps, and in an app with a connector two more route matches. The probe answered a `429` over one kept-alive connection in 113 µs of CPU and a `404` in 160 µs, the test's own client included, the higher of its runs. No query, no outbound call.

**Memory**, everything at its worst at once:

| Holder | Live MiB | Working |
|---|---|---|
| The process | 12.8 | the connector design's baseline (:1731, :1771-1772) |
| Connections | 35.3 | F1's figure |
| Requests in flight | 89.2 | What the load of F2 held in the probe, 4.46 for each of 20: a handler that has decoded a hostile 16 KiB body and is writing a 1 MiB answer, with everything still in use. The body, decoded into structs of eight strings, 128 bytes, is 0.76, the 26,880 rows of two short strings it answers with 1.65, and their encoding and the framework's buffer 2.05 together |
| A web export | 32.0 | the cap of `app.WebApp` (the app-sessions design) |
| The connector's 40 places | 152.8 | the connector design, for the framework's test shapes (:144-146, :1726-1727) |
| Sum | 322.1 | 12.9 under the 335 below |

- Why 335. With `GOMEMLIMIT=400MiB` the collector runs more often as live bytes near the limit, but it takes at most about half the CPU and then lets the heap pass the limit (https://raw.githubusercontent.com/golang/website/master/_content/doc/gc-guide.html, :804-812, read 2026-12-26). The probe held a fixed live heap on one core and decoded and encoded without pause for 10 s, four times at each size after round 2. With 322 MiB live Go held 400 to 423 MiB at its peak, and with 335, 431 to 443; round 1's single run at 335 had held 401, so the highest figure is the one used. With the kernel's 34 MiB, 443 leaves 35 of the host's 512 MiB, and the probe's binary, 59 MiB on disk, had 33 of its own in memory. So live bytes stay at or under 335.
- What it costs. At 322 MiB live the collector took 40 to 43% of the probe's CPU, so an instance in this state is slow as well as full. The connector and app-sessions designs count live bytes twice because they keep the collector at its usual pace; this sum asks only that the process survives.
- Outside Go's count, the kernel holds at most 128 × 2 × 128 KiB = 32 MiB for the connections counted and 2 MiB for those waiting (**Connection limit**, Bounds), so with Go at its limit 434 of the host's 512 MiB, which leaves 78 for the binary and for what the collector lets past that limit.
- A web app file being sent takes a copy buffer of 32 KiB (https://raw.githubusercontent.com/golang/go/go1.25.0/src/io/io.go, :418, read 2026-12-26), at most 4 MiB on 128 connections, out of the 12.9 left.
- The rows an answer is made from are the app's, and they are counted. A handler that can still use them after `Respond`, in a `defer` for instance, keeps them until the answer is written. When nothing uses them again Go may free them during the write, and a place in the probe then held 2.80.
- A decoded body is larger than its bytes. An accepted body of n bytes holds at most n / 3 elements `{}`, each the size of the app's struct. A rejected one holds more: `[0,0,…]`, sent where structs are expected, makes n / 2, since `encoding/json` notes the wrong type, goes on to the end and only then returns its error (https://raw.githubusercontent.com/golang/go/go1.25.0/src/encoding/json/decode.go, :85-91, :173-188, read 2026-12-26). What the probe held after 16 KiB of each, in MiB:

  | Struct | Accepted | Rejected |
  |---|---|---|
  | 128 bytes, eight strings | 0.76 | 1.25 |
  | 512 bytes | 2.84 | 4.66 |
  | 1,024 bytes | 5.64 | 9.24 |

  A rejected body gets a short `400` and no rows, so at 128 bytes its place held 1.30, under the 4.46. An accepted body of 64 KiB held 3.20. That is why the body default is 16 KiB: at 64 KiB the 20 places would hold 20 × (3.20 − 0.76) = 49 MiB more, and the sum would be 371.
- An app whose places hold more. It lowers `limit_in_flight` to at most (335 − 12.8 − 35.3 − its export − its connector's live MiB) / m, m being what one place holds at its worst: the larger of an accepted body with its rows, their encoding and the buffer, and a rejected body alone. With a full export and the framework's connector shapes that is 102.1 / m: 22 at 4.46, and 15 at m = 4.46 − 0.76 + 2.84 = 6.54, for structs of 512 bytes. With F2's answer the accepted case is the larger up to 1,024 bytes, 5.64 + 3.70 = 9.34 against 9.24; an app with wider structs or smaller answers works both. The trips design's costliest read, 3,456,472 bytes or 3.30 MiB with its rows (its probe R10), is under 4.46, so the default stands for it; its own formula counts live bytes twice and gives fewer, which is safe.

**Database connections.** Each `postgres.Service` call is one gorm call on the shared pool, and a `Transaction` runs its callback on one connection (pkg/postgres/service.go:46-160, :173-184). So a handler that makes its calls one after another, and inside a `Transaction` uses only the `tx` it is given, uses one connection at a time. For such handlers an instance opens at most 20 + the connector's 32 running calls (pkg/mcp/limits.go:9) = 52, under Postgres's stock 100 (the trips design's probe R1). Nothing enforces that shape: an app whose handlers run calls in parallel lowers `limit_in_flight`.

**What breaks first.**

- The CPU, at ten times the load. The host's 0.1 CPU ("Infrastructure and dependencies", Host) is 100 ms of CPU a second. At the design point's 10 requests a second each may cost 10 ms; at 100 a second, 1 ms. The framework's own part for a request with no sign-in is under 0.16 ms (the probe's `404`, its client included). A served request's whole cost, with its token check, queries, encoding and logging, is not measured here.
  - If it is c ms, the instance serves about 100 / c requests a second: 50 at 2 ms, 20 at 5 ms. So this design claims the design point for a request under 10 ms, and does not claim ten times on this host unless the app shows its requests cost under 1 ms.
  - At the assumed 200 ms a request the 20 places fill at 20 / 0.2 = 100 requests a second, so the CPU gives way first whenever c is over 1.
  - Past that rate answers slow down, places fill, and callers get `503` or `504`; memory stays inside its sum. The remedy is a larger instance, which costs money and is the owner's choice. The hosting design measures a signed-in read on the host and records c. That is not a condition of this PR.
- The CPU, under a flood. A refusal at about 0.11 ms means some 900 refused requests a second use all of 0.1 CPU. Nothing inside the process prevents that; the host's network does or does not.
- Places, from several addresses. Three addresses, at up to 8 places each, fill the 20, and others get `503` until those requests end. A request that passes through `Buffered` ends at 10 s (app/app.go:28) when its handler heeds the cut, or at the 15 s write timeout (app/app.go:257) when its client does not read the answer, so 20 / 15 = 1.3 such requests a second keep the 20 full. A socket's place is freed only when its handler returns, which may be never ("Failure and rollback"). An attacker with many addresses is the first non-goal.
- Places, when handlers hang. A handler waiting on a database that never answers keeps its place, by goal 3. See "Failure and rollback".

## Infrastructure and dependencies

**Config keys** (`NewLimits` and `Limits`, in pkg/http/limits.go, new)
- Is: `func NewLimits(config map[string]interface{}) Limits`. `Limits` is a struct with one field for each key in the table: a string for the header, an `int` in the key's own unit for every other.
- Inputs: the app's config map. A key that is absent, `""` or the integer 0 gives the default, since a declared `int` field that the loaded file leaves out arrives as 0 (app/config.go:35-55). No range includes 0, so the text `"0"` is refused like any other bad value. The header key is text; every other is a whole number, as a YAML integer or as text, since an `env:` field must be a string (app/config.go:42-45). An app that wants another value declares the field in its config struct like any other key, with an `env:` tag if the host sets it, named as the key in upper case (`LIMIT_IN_FLIGHT`). None is a secret.
- Does: (1) reads each key, or takes its default; (2) checks each number against its range; (3) checks that `limit_address_in_flight` and `limit_subject_in_flight` are each below `limit_in_flight`, so neither one address nor one person can hold every place; (4) returns the `Limits`. `NewApp` calls it once, before any service is built, and every element above takes its figures from the result.
- Fails: a value that is not a whole number in its range panics at startup with `<key> must be a whole number from <min> to <max>`; step 3 panics with `<key> must be below limit_in_flight`, naming the first of the two keys that is not. Neither is retried: the app does not start.
- Bounds: the table's ranges, whose ends are explained under it.
- Applies: every app, with or without a config struct.
- Tests: C1, C2, P1, and the tests of the element that uses the key.
- Sources: the map holds each field under its `config:` tag (app/config.go:31-58), and is empty for an app with no config struct (app/app.go:61-64).

| Key | Default | Range | Working |
|---|---|---|---|
| `limit_client_ip_header` | `""` | text | The header the host's proxy sets with the caller's address; trusted only when named (**Address limit**). |
| `limit_connections` | 128 | 1 to 65,536 | 20 + 40 places, the other 68 for idle and arriving connections; its memory is in "Scaling". |
| `limit_header_bytes` | 16,384 | 1,024 to 1,048,576 | The 8,192-byte token cap (pkg/auth/middleware.go:13), the 4 KiB flow cookie (pkg/auth/webcookie.go:17) and 2 KiB of browser headers are 14,336. |
| `limit_header_seconds` | 5 | 1 to 15 | Headers are one or a few packets; 15 is the read timeout, which ends them anyway. |
| `limit_idle_seconds` | 120 | 1 to 3,600 | Must outlast the proxy's own idle time, or the proxy reuses a connection the app has closed and the caller sees `502`. People on the host's forum say it recommends 120 s (https://community.render.com/t/some-percentage-of-requests-are-returning-502/281, search summary). Today it is 15, the read timeout (server.go:3636-3641). |
| `limit_body_bytes` | 16,384 | 1 to 67,108,864 | "Scaling", Memory, has the working. It is the trips design's own body bound, and thetraveler's largest body is under 3 KB (its "Every `/v1` operation"). |
| `limit_response_bytes` | 1,048,576 | 1 to 67,108,864 | A rendered page's cap (pkg/http/page.go:15). |
| `limit_in_flight` | 20 | 2 to 65,536 | Just under the most that "Scaling", Memory, allows, so that F1 and F2 can have bounds a little above what the probe measured. It leaves "Scaling", Database connections, 48 of 100 for a migration and a console. If a deploy overlaps two instances, or the plan allows fewer connections, the hosting design lowers it. |
| `limit_address_in_flight` | 8, or two fifths of `limit_in_flight` rounded down, at least 1, when that is less | 1 to 65,535 | One machine with both an IPv4 and an IPv6 address holds 16 of 20 and leaves 4; it is the figure the trips design's config table sets, and under the app-sessions design's 32 lookups and the two thirds of the total the trips design asks for. The default follows `limit_in_flight` down, so a host can lower that key alone. |
| `limit_address_rate` | 20 a second | 1 to 1,000,000 | Twice thetraveler's 10 people behind one address. |
| `limit_address_burst` | 100 | 1 to 1,000,000 | A first load of up to 100 web app files, or two people at one address with 50 each; 5 s of the rate. The client design counts its files. |
| `limit_subject_in_flight` | as `limit_address_in_flight` | 1 to 65,535 | The connector's figure for one person is 8 (pkg/mcp/limits.go:10). One person calling from three addresses holds 8 of 20 and leaves 12. The default follows `limit_in_flight` down for the same reason. |
| `limit_subject_rate` | 10 a second | 1 to 1,000,000 | Half the address rate, so two people behind one address each have theirs. |
| `limit_subject_burst` | 40 | 1 to 1,000,000 | 4 s of the rate; a page's reads and a retry. |
| `limit_shutdown_seconds` | 20 | 1 to 300 | 5 s of headers and the 15 s write timeout, under the host's 30 (Host). |

The ranges are chosen here. A low end is the least that still serves a request: 1 for most, 2 for `limit_in_flight` because one address and one person must stay below it, and 1,024 header bytes, room for a request line and a few short headers. A high end only catches a mistyped value; "Scaling" is worked for the defaults, and an app that raises a key works its own sum.

- 65,536 connections or places is 512 times the connection default; 65,535 is one below it, for the rule in step 3.
- 1,048,576 header bytes is net/http's own default (server.go:931), so a key can restore it and not exceed it.
- 67,108,864 body or answer bytes is 64 times the answer default, for an app on a larger host.
- 15 s of headers is the read timeout; 3,600 s idle is one hour, 30 times the default; 300 s of shutdown is ten times the host's 30 (Host).
- 1,000,000 a second or in a burst is over 100 times the 8,850 refusals a second that 113 µs each ("Scaling", Cost) allows one whole CPU, so it turns that limit off.

Fixed, not keys, since none depends on what an app does. Each value is in its element, and this is why it is that value; **Exchange share** gives its own reason:

| Constant | Element | Working |
|---|---|---|
| Socket buffer, each way | **Connection limit** | At twice the size, the kernel's 34 MiB in "Scaling", Memory, would be 66, and the 35 MiB left there for the binary would be 3. |
| Accept queue, 128, and the 8 KiB receive buffer of a connection in it | **Connection limit** | A burst as large as the connection default waits instead of being dropped, and the two together are 2 MiB; with the 64 KiB of an accepted connection the queue would be 16. |
| Wait for an answer not taken | **Connection limit** | The write timeout. |
| Read deadline for an unread body | **Body grace** | The largest round figure at which a flood runs out of CPU before connections (its Bounds). It leaves a body already on its way a quarter of a second to arrive, so its sender reads the answer. |
| Number of buckets | **Limiter** | With 100 addresses at once, ten times the 10 people of "Scaling", Load, one of them shares a bucket with another with a chance of 99 over that number, 2.4%. |

**Libraries.** No new one, and go.mod does not change: **Connection limit** and **Limiter**, Sources, say why `golang.org/x/net/netutil` and `golang.org/x/time/rate` are not used.

**Existing services.** Postgres and WorkOS are already dependencies of an app that registers them. This design adds no call, plan or price to either. It bounds the connections an instance opens to Postgres ("Scaling", Database connections), and the hosting design owns the database plan's connection ceiling and sets `limit_in_flight` under it ("Delivery"). **Exchange share** can only reduce the calls the web callback makes to WorkOS.

**Host.** One Render free web service (delegated). What the design relies on it for, each a search summary:

- It gives a free instance 512 MB of memory and 0.1 of a CPU (https://render.com/docs/compute-plans). This design takes the 512 MB as 512 MiB; the summary does not say which it is, and the limit the running instance reports in `/sys/fs/cgroup/memory.max` would verify it.
- It ends TLS and forwards requests to the app; the app sees the proxy's address (https://render.com/articles/how-render-handles-ddos-attacks).
- It sends `SIGTERM`, then kills the process 30 s later unless `maxShutdownDelaySeconds` says otherwise (https://docs.render.com/deploys). Whether a free service gets the same is not verified; V2 checks it.
- It restarts an instance whose health check fails for 60 s (https://render.com/docs/health-checks), which is why `GET /health` is never limited.
- It sends the caller's address in `CF-Connecting-IP` as well as in `X-Forwarded-For` (https://render.com/articles/how-to-proxy-analytics-through-your-own-domain, one test, not a promise). It passes on an `X-Forwarded-For` the caller sent and adds to it (https://feedback.render.com/features/p/send-the-correct-xforwardedfor), so that header's last entry may be a proxy's. thetraveler therefore names `CF-Connecting-IP`. That a caller cannot forge it there is not verified: V1 verifies it before the first public deploy.
- It does not hold a connection to the app for a client that has sent only part of a request, or that sits idle after a finished one. No page read says so; V1 (c) verifies it.
- The free plan gives 750 instance hours a month for a workspace, stops a service after 15 minutes without traffic and takes about a minute to start it again (https://render.com/docs/free, search summary of 2026-12-25). One service awake all month uses at most 744 hours. Its outbound bandwidth and log limits were not found.
- The hosting design reads those from the host's own pages before the first public deploy and checks them against the app's own load figures and the log figure in "Inherited questions". No limit here caps bytes sent in a month.
- A stop or restart clears the counts. An idle stop gives a caller nothing: a bucket refills within 5 s and the exchange window is 60 s, both shorter than the 15 idle minutes a stop needs.

It is relied on for nothing else: not for filtering floods.

Two settings on the host, each set once, in thetraveler's case in `render.yaml`:

- `ENV=PRODUCTION`, as today (docs/BEST_PRACTICES.md:216-217).
- `GOMEMLIMIT=400MiB` on every 512 MiB host, with or without a connector. On a larger host at the default limits it is the host's memory less 112 MiB: 34 of kernel buffers and the 78 of "Scaling", Memory. A connector with no memory limit in production panics at startup, as today (app/router.go:377-381). Any other app gets the **Memory limit warning**.

**Memory limit warning** (in app/app.go, `NewApp`, changed)
- Is: one Warn line at startup, `limits: no memory limit, set GOMEMLIMIT`.
- Inputs: `ENV`; the process's memory limit, read with `debug.SetMemoryLimit(-1)`, which changes nothing. A `GOMEMLIMIT` that is absent, empty or `off` reads as no limit; a malformed one ends the process in Go's runtime, before `main`.
- Does: with `ENV=PRODUCTION` and no memory limit, logs the line once and lets the app start.
- Fails: None, because it reads two values and writes one line.
- Bounds: None, because it runs once a process and does not judge whether a limit that is set suits the host.
- Applies: an app with no `app.MCP` route. One with it panics in the same case, as today.
- Tests: A8.
- Sources: the connector's check, app/router.go:377-381; how Go reads the variable, https://raw.githubusercontent.com/golang/go/go1.25.0/src/runtime/mgcpacer.go, :1357-1368, read 2026-12-26.

**Cost.** $0: no service, no store, no paid resource. On the free plan that holds while the load stays inside the plan's limits, which the hosting design shows.

## Security

- Callers: anyone may reach every limit; none needs or reads a credential except the subject limit, which reads the verified identity.
- A forged address. A header is read only when the app names it, and only its last value counts, so text a caller puts in front changes nothing (A5). If the host passed a caller's own `CF-Connecting-IP` through, each request could claim a new address and the address limit would be gone; the server-wide, subject and memory limits would still hold. V1 (a) is the check.
- No header named behind a proxy, or one that does not arrive: every caller shares one address's `limit_address_in_flight` and `limit_address_rate`, and one of them can use them up for the rest. The design point ("Scaling", Load) fits inside both, so the app works; the Warn lines of **Address limit** say what is wrong.
- Connections. Behind a proxy every connection is the proxy's, so nothing here can count them for each caller. A client that can hold connections to the app, because no proxy stands in front or because the proxy opens one for an unfinished request or keeps one for each idle client, can hold all 128. With unfinished headers it reopens each as it times out, about 128 / 5 = 26 a second. It is cheaper to finish one `GET /health` on each, which nothing counts, sit idle and send the next before `limit_idle_seconds` ends: 128 / 120, about 1.1 requests a second, and no connection is ever reopened. At today's 15 s of idle time that would be 8.5 a second, so a shorter time would not stop it either. The process survives (F1, F3, N6, N7), but others wait, `/health` too, and a host that restarts the app after 60 s of failed checks only gives the client a fresh one to fill. An app exposed that way is not protected from it. V1 (c) shows whether thetraveler is.
- Requests outside the address limit. `GET /health`, a preflight and a connector call with no valid token reach no handler that queries and take no place, and nothing counts them; the last costs a token check. Each may declare a body it never sends and hold a connection for the body grace; **Body grace**, Bounds, has the figures. A request net/http refuses `417` runs no handler, meets no rate, writes no log line, and holds its connection for the same 250 ms (**Connection limit**, Does 6). A bearer token's form would not tell an honest connector call from a hostile one, since anybody can write a well-formed token.
- Messages on an open websocket are the app's to limit (**Address limit**, Applies). Until it does, one caller on one socket can spend CPU and queries as fast as the handler reads. thetraveler has no socket.
- An IPv6 holder with more than one /64 counts as several addresses, as a non-goal.
- Shared addresses: people behind one address share its places and its rate. A person inside can use them up for the rest.
- Personal data: an address or a subject is held in memory for its request, and its hash only picks a bucket, which keeps neither (**Limiter**). **Exchange share** alone keeps a hash, of the address: at most 60, each until the first exchange that starts after its 60 s, or a restart (pkg/auth/weblimit.go:33-35, :50-54 at 758c9cd). None of them is written to a store, logged or sent.
- Secrets: none.

## Failure and rollback

| Failure | What happens |
|---|---|
| Postgres hangs | Its requests get `504` at 10 s, and their handlers keep their places until their statements end, since `postgres.Service` takes no context (pkg/postgres/service.go:15-26). A connection whose other end is gone is broken by the kernel: after 15 + 9 × 15 = 150 s of Go's keep-alive (https://raw.githubusercontent.com/golang/go/go1.25.0/src/net/dial.go, :17-26, read 2026-12-26; pgx v5.10.0 keeps Go's settings, https://raw.githubusercontent.com/jackc/pgx/v5.10.0/pgconn/config.go, :978-981, read 2026-12-26), or about 15 minutes when the statement itself was never acknowledged (`tcp_retries2`, https://raw.githubusercontent.com/torvalds/linux/master/Documentation/networking/ip-sysctl.rst, :853-861, read 2026-12-26). A statement that waits on a lock over a healthy connection has no bound here: it ends when the lock does, or when the app restarts. Once 20 hang, other routes get `503` `server busy`; `/health` and the connector still answer (A3). Without the limit they would pile up until memory ran out. The bound is the later `pkg/postgres` design's ("Delivery"). |
| A handler panics | Its place is given back (A2). |
| The named address header is misspelled or the host stops sending it | Every caller shares the proxy's allowance, so honest callers get `429`; one Warn line a process says why; correct the key and restart. |
| Open websockets fill the places | Other requests get `503` `server busy` until sockets close; `/health` and the connector still answer; raise the keys of **Address limit**, Applies. Nothing ends an idle socket: 20 silent ones from three addresses, or 20 whose clients read nothing, do this for as long as their owners like, to an app that has a socket route they may open. A handler that only sends and never reads does it until a restart, even once its client has gone (**Socket writer**, Does). |
| A connection flood | The process survives; "Security", Connections. |
| A limit is too tight for an honest app | An app that has declared the key with an `env:` tag sets the variable on the host and restarts. Any other declares the field in its config struct, sets the value in its config file, and deploys. A value in the file for a key the struct does not declare is ignored with no message (app/config.go:21, :33-55), and an app with no config struct reads no file (app/app.go:61-64). thetraveler declares the six keys that "Delivery" names. |
| The clock steps back | None: elapsed time between two `time.Now` readings uses the monotonic clock (https://raw.githubusercontent.com/golang/go/go1.25.0/src/time/time.go, :10-20, read 2026-12-26). |
| The host kills the process without `SIGTERM`, or it runs out of memory | Requests in flight are lost, as today. |
| A bad release | Revert the PR, or pin the commit before it. There is no data to undo, and an older version ignores the keys, since the config map takes any key (app/config.go:31-58). |

## How we'll know it works

Committed Go tests, run by CI with `-race`. Tests on a real listener use small limits set by config; A4 and E1 pass times in, so none sleeps for them. The evidence is the CI run and, since CI prints no passing test's log (.github/workflows/ci.yml:21), the output of `go test -v` for F1 and F2 pasted into the PR's description.

- C1: each key absent, `""` or the integer 0 gives its default, and a value in its range, as text and as a number, gives that value; `"0"`, `"x"`, `1.5`, and one below and above the range panic with the key's name, the one below being text where the range starts at 1; a declared `int` field left out of the YAML file gives the default. `limit_in_flight` alone at 14 gives an address and a subject limit of 5 each, at 8 of 3, at 2 of 1, and at 64 of 8; either one set equal to the server's panics with its own name.
- C2: an app config struct with `limit_in_flight` under `env:"LIMIT_IN_FLIGHT"`: with the variable set to 14, the 15th request at once, over three addresses, gets `503`, and without it the file's value holds.
- P1: an app with no key gets every default in the table on its server and limiters; the existing suites pass with no edit but `start`'s new argument.
- H1: on the listener of `Run`, headers of 16,000 bytes are served; of 21,000 get the whole `431`, read to a clean end of the connection with no reset.
- H2: with a 1 s header time, half a header block is closed within 2 s, and a whole request sent beside it is answered.
- H3: with a 1 s idle time, a second request 500 ms after the first is answered on the same connection, which is then closed between 0.5 s and 2 s after that answer.
- N1: with 2 connections allowed and both held, a third gets no answer until one closes; a stop while it waits still returns.
- N2 (Linux): an accepted connection's send and receive buffers are 128 KiB.
- N3: a `POST` refused `429`, a `GET /health` and a preflight, each with a declared body that never comes, are answered and closed within 1 s; so are a `429` on a path of 3,000 bytes and a handler's answer of 9 KB; so is net/http's own `417` for `Expect: other` with a declared or chunked body that never comes, with no handler run, and an `OPTIONS *` with one, which is also counted and logged; a connection whose body did arrive serves a second request 1 s later. With the answer's last write held 600 ms, a second request on the connection finds its context live after a `POST` whose handler read the whole body, after one whose handler read none of it and answered 9 KB, and after a chunked one read by `Bind`.
- N4: `LimitListener` with 1 connection allowed, over a TCP listener already closed whose `Accept` is replaced by one that returns a TCP connection already closed, so that the queue calls, both buffer calls and `TIOCOUTQ` all fail: its `Accept` returns that connection and no error, and once that connection is closed a second `Accept` returns within 1 s, so the close did not wait.
- N5: a request with a body through `BodyGrace` into a test recorder, whose `SetReadDeadline` fails, gets the handler's answer unchanged; a websocket still reads a message 1 s after its handler returned, whether or not its handshake declared a body.
- N6 (Linux): with the default 128 connections held and silent, 1,000 more clients send without pause: `/proc/net/tcp` shows from 1 to 128 + `runtime.NumCPU()` connections waiting, counted as distinct remote addresses, none with more than 16 KiB unread. Rows are not counted, because the file is not read at one instant and can list one socket more than once: it gave 137 rows for 129 sockets in one of 46 runs of a copy of this test that also counted addresses, while another process opened and closed loopback connections (2027-01-01, Linux 6.18.44, 4 CPUs, in one of the two investigations **Connection limit**, Bounds, names). `runtime.NumCPU()` is the CPUs the test's process may use (https://raw.githubusercontent.com/golang/go/go1.25.0/src/runtime/debug.go, :149-156, read 2027-01-01), and over loopback a client's last handshake packet is handled on the CPU that client runs on, unless receive packet steering is set for the device (Linux v6.18, read 2027-01-01: https://raw.githubusercontent.com/torvalds/linux/v6.18/drivers/net/loopback.c, :90; https://raw.githubusercontent.com/torvalds/linux/v6.18/net/core/dev.c, :5572-5593). **Connection limit**, Bounds, has the bound's working and the probe's figures.
- N7 (Linux): with 4 connections allowed and the 15 s of **Connection limit** cut to 1 s, 20 clients, each with a receive buffer set to 4 KiB before it connects, ask for a 60 KiB answer with `Connection: close` and read none of it. Half a second after the first request, at least one connection the server has closed holds unsent bytes, so the test cannot pass empty: with the default buffer the client's kernel takes the whole answer unread, and in the probe none held any. Never more than 4 such connections do, and all 20 requests reach the handler in the end. With step 5 taken out, all 20 held bytes at once in the probe. A client that starts to read before the wait is over gets the answer whole.
- B1: through `Bind` and `ParseBody`, a body at the limit decodes; one byte more is the `413` of "API contract" with its `code` and `detail`, declared or chunked, the chunked one with its last bytes inside the JSON value, since a decoder stops at the value's end; so is a chunked one that a handler reads from `r.Body` and passes to `Problem`. A 16 KiB `[0,0,…]` bound with `Bind` into a slice of structs is the `400` `malformed request body`. None logs an Error line, and on a logged path no line holds the body or the query. A signed-out request with an oversize `Content-Length` is `413` and does not reach the auth layer; a 200 KiB connector call and a 64 KiB page form still pass.
- B2: an answer at the limit arrives whole with its headers; one byte more is the `500`, none of the handler's headers, a `Set-Cookie` among them, and one `response too large` line; through `Respond` that is the only Error line.
- B3: a websocket message at the limit is read; one byte more closes the socket with code 1009, and logs one Warn line and no Error line.
- B4: a handler that never reads its body does not run for an oversize `Content-Length`, and the caller gets the `413`.
- B5: an ordinary JSON route sent `Upgrade: websocket` is refused as any other over its address's places and over both size limits, and an answer under the limit arrives unchanged; it is not cut at the budget, as today (app/pages_timeout_test.go:94-108).
- A1: with 2 places an address, two blocked requests and a third: the `429` problem of "API contract", with its `code`, `detail` and `Retry-After: 1`; another address and `GET /health` are served. On a page path that carries a capability the `429` has no `instance` and its `request` line has the template path.
- A2: a request cut at the budget, one whose client hung up, and one whose handler panicked: the first two count until the handler returns and not after; the third is given back at once. `GET /health` is served meanwhile. A signed-in request cut at the budget keeps both its address place and its subject place until the handler returns.
- A3: with every place held by handlers that do not return, another address gets the `503` of "API contract" with its `code`, `detail` and `Retry-After: 1`, and still does once the holders have been answered `504`; `GET /health` and a connector call are served and a preflight gets its `204`; when the handlers return, the address is served.
- A4: burst 3, rate 1: the fourth call at the same instant is refused, refusals spend nothing, and one call is admitted 1 s later; through an app over its rate, `GET /health` answers `200`.
- A5: the key and whether it is named, as a table: header unnamed and sent; named and absent; named and empty; a last value that ends in a comma; a forged value before the real one, in one line and in two; text that is no address; two addresses in one /64 and in two; an IPv4-mapped address.
- A6: a refused request reaches neither the auth layer nor the handler.
- A7: a page, the web callback, a websocket and an unknown path each count against their address, and each gives its place back when it ends. With every place held by open sockets, a request gets `503`, and is served once one closes.
- A12: through an app with 1 place an address and 2 in all, a client opens a socket on the example controller's loop, sends 50 messages, reads none and disconnects: within 1 s the handler has returned. The same address does this three times over, so neither count keeps a place.
- A8: `NewApp` with `ENV=PRODUCTION` writes the line for no header named once, and with a header named, or outside production, not at all; the line for no memory limit the same, by whether a limit is set, in an app with no `app.MCP` route. With a header named, two requests without it write its line once; `GET /health` without it, and a request with a good address, write nothing.
- A9: with every place held, 100 light requests from one address at once are all served and the 101st is `429` for its rate; two addresses' counts stay apart. Run on a `Limiter` here, and through an app with `app.WebApp` and the defaults in the later of this build and that one: 100 files at once from one address, and two people behind one address with 50 each, meet no `429`.
- A10: a client that does not read a 1 MiB answer keeps its place after the handler has returned, and gives it back when it reads or the write times out.
- A11: through an app with burst 1 and rate 1, a second request with no other in flight gets the `429`.
- S1: through an app, one subject from two addresses is refused at its places, with requests held, and in another run at its rate, with none held, while another subject is served; with 2 places a subject, two 1 MiB answers that its client, from two addresses, does not read keep both places after the handlers have returned, and a third request from a third address is refused until one is read or times out; its connector calls do not count; an app without sign-in has no subject limit. In a signed-in handler `CallerKey` returns the address's key; read at the app's inner handler on `GET /health` and on a connector call, and in a context that met no limiter, it returns `""` and false.
- E1: one caller's 16th exchange in 60 s is refused and another caller's is not; the 61st of all callers still is; with caller `""`, 60 are started and the 61st is refused.
- E2: through `Handler()` with the fake WorkOS (app/pages_e2e_test.go:236-369) and a header named, one address makes 16 callbacks with made-up codes, each with the cookie and `state` of a flow it has just started, since a callback without them ends before the exchange (pkg/auth/webcallback.go:96-111): the 16th ends `unavailable` with no call to WorkOS, and a second address's callback still makes one. With no header named, the 16th still makes one.
- D1: a request in flight when the stop begins is answered, a new connection is refused, and `Run` returns.
- D2: a handler that outlasts a 1 s shutdown limit does not hold `Run` past it, and the Warn line is written.
- D3: `Run`, sent `SIGTERM`, returns.
- D4: a child process that calls `Run` on a port in use logs `server stopped` at Fatal and exits 1.
- D5: a child process holding a request is sent `SIGTERM` and, once it has logged `stopping server`, a second one: it is gone within 1 s, with the request unanswered and the shutdown time not run out.
- F1: with the defaults, 128 connections each hold 20,401 bytes of short, unfinished header lines (the probe's input: whole lines, stopping under the 20,480 bytes **Server settings**, Bounds, allows); live heap grows by at most 44 MiB (35.3 in the probe, 41.5 with `-race`). A `/health` sent while they are held is answered once they time out, within 7 s, and its wait is logged.
- F2: with the defaults and a header named, 20 requests from three addresses each hold, at once, what the "Requests in flight" row of "Scaling", Memory, counts for a place. The body is `[{},{},…]` decoded through `Bind`, the rows' strings are all distinct, and the encoding is stopped in the encoder's write, which has already filled the framework's buffer. The body and the rows are used again after the write (`runtime.KeepAlive`), or the collector frees them before the heap is read. Live heap grows by at most 92 MiB (that row's figure in the probe, 89.7 with `-race`). A second run holds in each place what a rejected 16 KiB `[0,0,…]` left in the same slice, and grows by less than the first (25.9 in the probe).
- F1 and F2 together: at their bounds the sum of "Scaling", Memory, is 12.8 + 44 + 92 + 32 + 152.8 = 333.6, under its 335, so a build that passes both keeps goal 1's figure. Each runs in a process of its own: what an earlier test still holds lowers the growth that is read, as it did once in the probe.
- F3: with a 2 s idle time and the other defaults, 128 connections each complete one `GET /health` and then stay silent; a `/health` on a new connection is answered once they are closed as idle, within 4 s, and its wait is logged.

Two live checks, before thetraveler's first public deploy, run by the session that makes the deploy and recorded on its deploy issue. V1 holds the deploy; V2 must be run and recorded, and its result does not hold it.

- V1, the host's proxy, with `GET /v1/trips` and no token, which the app answers `401`:
  - (a) One machine sends it for 60 s, 20 at a time, each with a different forged `CF-Connecting-IP` and `X-Forwarded-For`. Some answers are `429` with `code` `too_many_requests` in the body, which is the app's and not the edge's. If none is, the header is forgeable.
  - (b) During all of (a) a machine on a second network sends one a second. All 60 get the app's `401`. If one is refused, the two share an allowance: the header is misnamed or does not arrive. The app's log since its start has no `client address header missing` line after (a) and (b), which shows directly that the named header arrived.
  - (c) Two floods, each for 60 s and each just after a restart of the app, so that the proxy holds no connection to it that it could reuse. The first machine keeps 300 connections open and opens a new one whenever one closes. In the first flood each has sent half a header block; in the second each has finished one `GET /health` and sends nothing more. From 10 s in, the second network sends the request of (b) once a second, each on a new connection. The check passes when both of these hold:
    - Every one of the second network's requests gets the app's `401` within 2 s. If the proxy passed the flood on, a request would wait for the app's 128 connections: about (300 − 128) / 26 = 6.6 s in the first flood, or longer once the accept queue is full and its attempts are dropped, and up to the 120 s idle time in the second.
    - In the first flood the far end closes none of the first 300 connections 4 to 7 s after it was opened. A close at about 5 s looks like the app's header timer. If any is seen, the flood is run again on a deploy with `limit_header_seconds` at 10: closes that move to about 10 s are the app's, so the proxy passes unfinished requests on and the check fails.
    - The probe ran both floods against the defaults through two stand-ins for a proxy. Through one that opens a connection to the app for each client and passes bytes on as they come, all 30 requests waited over 2 s in the first flood, 4 of them past 40 s, with 128 of the first 300 connections closed at about 5 s, and none was answered within 40 s in the second. Through one that waits for a whole request and reuses its connections, the worst took 6 ms and nothing closed at 5 s.
    - A body that is declared and not sent is not part of the check: the app answers and closes within the body grace (N3).
  - A failure of (a) or (b) keeps the app from going public until a header passes both; a failure of (c), until a revision of this design closes it.
- V2, the stop: with a client sending one request every 100 ms to the deployed app, redeploy it. The old instance's log shows `stopping server` and no `requests cut at shutdown`, and the number of requests that got no answer from the app is recorded.
  - If `stopping server` never appears, the app got no usable `SIGTERM`. Goal 5 is then recorded as not met on this host; requests in flight at a deploy are lost as today, which "Failure and rollback" has.
  - If the host's pages or the run show less than 20 s between the signal and the kill, thetraveler sets `limit_shutdown_seconds` below that time in its config.
  - If the log is right and some requests still fail, that is the host's switch between instances, and goes to the hosting design.

## Approaches

1. **Limits in the framework, in memory, on by default** (picked). One listener, one server and one chain cover every route of every app, which is what the ruling asks. Costs about 590 lines (the probe's code after round 4 added 591, comments included and tests not), and on every request the layers in bold in "Fit with existing features" that it reaches.
2. A proxy such as nginx in the same container. Mature limits, but a second process (delegated: none), configuration in every app, no knowledge of the signed-in person, and `429` pages that are not problem+json.
3. The host's edge alone. No code, but the host's article on floods says its edge filters HTTP floods by heuristics and leaves the rest to the app's own limits (https://render.com/articles/how-render-handles-ddos-attacks, search summary), no limit an app can set there was found, and it cannot hold a place until a handler returns.

## Delivery

- §1, one PR here: everything above, with its tests and the CLAUDE.md and BEST_PRACTICES.md text. It depends on no other design. Whichever of this and the app-sessions build merges second resolves `Handler()` to the chain order in "Fit with existing features" and `start`'s new argument, makes the web app's files light, and adds the second half of A9. If this PR merges first, `light` is nil, and it writes that duty into app/CLAUDE.md, in the bullet on the middleware chain order: the build that adds `app.WebApp` passes the address limiter a `light` function that is true for a web app request (`isWebApp`), and adds the test in the second half of A9. The build that does it replaces that text with a description of what is there. If this PR merges second, it does both itself and app/CLAUDE.md describes the result.
- §2, one PR here, the size of a simple bug fix, after the design PR that adds this part merges: `TestLimitsN6Queue` (pkg/http/listener_linux_test.go:166-224 at 758c9cd) is changed to match N6; it counts rows against 130 today (:211-220). Nothing else changes: pkg/http/listener.go and pkg/http/listener_linux.go are right as built (**Connection limit**, Bounds), pkg/http/CLAUDE.md gives the queue's 128 and no figure for what waits in it (:122-124 at 758c9cd), and §2 holds neither thetraveler's public deploy nor a consumer's bump, since it changes one test. §1 is delivered and is not touched.

Consumers to bump:

- thetraveler, before its first public deploy. The bump adds six keys with `env:` tags, as the trips design's config table has them: `limit_client_ip_header`, `limit_in_flight`, `limit_address_in_flight` and the subject limit's three; `limit_shutdown_seconds` joins them only if V2 calls for it. It carries the trips design's L1 when it is the first thetraveler pull request to pin this code; that design's "Delivery", Framework bumps, says which pull request adds each part of its L2 and L4. An address's places are always fewer than the total, so a test that fills every place, as L2 does, calls from two addresses or more. The hosting design sets `limit_in_flight` so that it plus the connector's 32 running calls stays under the database plan's connection ceiling, a condition of the public deploy that the trips design's "Delivery" already lists.
- recruiter needs nothing until its next bump.

Follow-up, which holds nothing: a design for `pkg/postgres`, not yet written, for an idle count, an idle time, and a context or deadline through every `postgres.Service` method.

## Decisions

- This is its own design, and thetraveler does not go public before it merges **(owner)**, ruling Q8.
- The `X-Request-Id` rule applies in every app **(owner)**, ruling Q9; it already does.
- delegated 2026-12-25: pool limits and a call deadline for `pkg/postgres` are not conditions of thetraveler's first public deploy, which waits for this design's one PR, taken by thetraveler's go.mod, and for V1, V2 and the app-sessions design's L2 **(owner)**. The reason and the cost are in the designer's call that declines the two, below. Answers GOAL-6.
- delegated 2026-12-25: `LimitSizes` sits directly inside `TimeoutMW`, ahead of the auth slot and the subject limit, and is composed with it before `skipConnector` and `publicTimeout` **(owner)**. Why: refusing on the declared length costs nothing, so it comes before a token check or a session lookup. Accepts: a signed-out caller learns the size limit from the `413`. Answers BLD-1 and QLT-5.
- delegated 2026-12-25: `CallerKey` always returns the address limit's key and never a subject, and only the address limit stores it **(owner)**. Why: its one user needs an address, and a handler reads the subject from `auth.FromContext`. Answers BLD-2.
- delegated 2026-12-25: the four declined questions and the `GET /health` exemption are recorded as designer's calls, below **(owner)**. Answers BLD-4.
- delegated 2026-12-25: an integer 0 means the default, as absent and `""` do, and the text `"0"` panics **(owner)**. Why: a declared field left out of a file arrives as 0, and must not stop the app. Accepts: someone who writes `0` to mean "off" gets the default with no message, which errs toward being protected. Answers QLT-2.
- delegated 2026-12-25: `Problem` maps a body over the limit to the `413`, and `ReadSocket` logs an oversize message at Warn **(owner)**. Why: the caller's fault must not read as the server's, and an Error line any client can trigger hides real ones. Answers QLT-4.
- delegated 2026-12-25: the CPU is what breaks first at ten times the load, stated with its arithmetic and no invented measurement **(owner)**. Why: the promise is that the server survives a flood, not that 0.1 CPU serves 100 requests a second. Answers SCL-6.
- delegated 2026-12-25: every app on a 512 MiB host sets `GOMEMLIMIT=400MiB`; an app with no connector that does not gets a Warn and starts **(owner)**. Why: goal 1 rests on it, and a panic would break existing apps. Accepts: one more value a host sets once. Answers INF-2.
- delegated 2026-12-25: the hosting design owns the free plan's limits and checks them against the load; this one states what is known **(owner)**. Answers INF-3.
- delegated 2026-12-25: V2 is run and recorded before the first public deploy and does not hold it **(owner)**. Why: a request lost at a deploy is an inconvenience, and is what happens today. Answers INF-4.
- delegated 2026-12-25: a named header that does not arrive is logged once a process, and the request is served under `RemoteAddr`'s key **(owner)**. Why: nothing else in the log would explain a working limiter refusing honest people. Answers FUN-3.
- delegated 2026-12-25: open sockets count in both their address's places and the total, and an app with websockets raises the keys **(owner)**. Why: any client can send `Upgrade: websocket` on a request that reaches the sign-in check and the database, so leaving such requests out would let callers past the bound by adding a header. Answers FUN-4.
- delegated 2026-12-25: the size of a websocket message is ruled as the designer's call on it below says **(owner)**. Answers BLD-7.
- delegated 2026-12-25: whichever build merges second makes web app files light, and if this one is first it writes that duty into app/CLAUDE.md for the other ("Delivery" §1) **(owner)**. Why: a nil `light` compiles and passes this design's own tests, so a merge that only resolves conflicts would refuse ordinary page loads. The coordinator adds the same duty to Task 10 of the app-sessions plan; this PR does not edit that file. Answers BLD-8.
- delegated 2026-12-25: "Infrastructure and dependencies" lists Postgres and WorkOS as existing services to which this design adds no call, plan or price **(owner)**. Why: the limits are sized around Postgres's connection ceiling and change when WorkOS is called. Answers INF-7.
- delegated 2026-12-25: the rate of messages on an open websocket is ruled as the designer's call on it below says **(owner)**. Answers SEC-9.
- Safe defaults, each changeable by config; no new infrastructure; one instance, in memory **(designer's call)**, delegated 2026-12-25. Why: no app then goes public unprotected because a line was forgotten, and nothing here costs money. Over: limits each app opts into, which changes no existing app. Accepts: a restart clears the counts, and two instances would each allow the full figures.
- A place is held until the handler has returned and the answer is written or cut, whichever is later (**Limiter**, Does 5) **(designer's call)**, delegated 2026-12-25 (the app-sessions design's SCL-9). Why: a handler outlives its `504` (pkg/http/middleware.go:187-189), so a count released at the cut lets one caller that sends and hangs up hold every session lookup; and an answer outlives its handler, so a count released at the return lets a caller that does not read hold places nothing counts. Over: releasing at the answer or the cut alone, which recovers sooner when handlers hang. Accepts: hung handlers use up places ("Failure and rollback").
- One signed-in person is held to a limit of their own on the app's routes **(designer's call)**, delegated 2026-12-25 (the trips design's SEC-2). Why: one account calling from several addresses would otherwise take every place. Over: a limiter in each app, which waits on no design but is built again for each. Accepts: a second limiter on every signed-in request.
- The first limit is keyed on the address, ahead of sign-in **(designer's call)**. Why: a flood without a token must be refused before a session lookup reaches Postgres, and nothing else tells such callers apart. Over: the subject alone, which is fairer to people sharing an address but bounds no anonymous caller. Accepts: people behind one address share its allowance.
- The address header is named by config, with no default, and an app in production without one starts with a Warn **(designer's call)**. Why: a default of `CF-Connecting-IP` would let anyone forge an address wherever no such proxy stands in front; and the shared allowance an unset key leaves still serves the design point ("Security"). Over: a panic at startup, which would stop every existing app that takes this version, against P1; or no address limit until the key is set, which would leave an app with no proxy open to one anonymous caller. Accepts: behind a proxy goal 2 fails until the key is set.
- A fixed table of 4,096 hashed buckets **(designer's call)**. Why: its memory cannot grow and it needs no sweep. Over: a map with one entry an address, which never mixes two callers but needs a cap, a sweep and an answer for when it is full. Accepts: two callers share an allowance with a chance of 1 in 4,096.
- Over the limit is refused at once, not queued, and web app files take no place **(designer's call)**. Why: a waiting request holds a connection and memory, which is what a flood wants; and a browser fetches a page's files together, which the places would refuse from the 9th on, though a file uses nothing they protect. Over: a short wait for a place, which would smooth bursts of API reads too, at the cost of a queue with its own limit. Accepts: more than 8 API requests at once from one address get `429`s, which their clients retry; and a slow reader of a file is bounded only by the connection limit and the write timeout.
- At the connection cap the server stops accepting, and the queue behind it is short **(designer's call)**. Why: a waiting client costs the kernel little (**Connection limit**, Bounds). Over: accepting and closing at once, which queues nothing but refuses `/health` during a flood; a reserve for `/health`, which cannot be told apart until its request is read, on a connection already accepted; or closing the longest-idle connection to make room, which a client that sends headers slowly defeats. Accepts: "Security", Connections; and once that queue is full, an honest client's attempt is dropped and made again a second or more later.
- The bound on waiting connections is 128 + the number of CPUs, with no cap on the CPU term, and N6 counts distinct remote addresses **(designer's call)**, delegated 2027-01-01. Why: the kernel admits that many (**Connection limit**, Bounds), and no call a program can make changes its check, so any lower figure is one the kernel can pass: on 2027-01-01 `TestLimitsN6Queue` failed with "131 connections waiting, want 1 to 130" on GitHub Actions (https://github.com/aghchan/simplegoapp/actions/runs/53154676320/attempts/1, commit e832e4c, read 2027-01-01) and in runs of the unchanged test on a Linux 6.18.44 machine with 4 CPUs, and a count of rows has no bound at all (N6). Over: a cap on the CPU term, as 128 + the lesser of the CPUs and 8, which keeps the test tight on a large machine, and which fails there for no fault of the code, as 130 did; or a queue shorter than 128, which moves the same race to a lower figure and drops an honest burst sooner. Accepts: the bound grows with the machine (**Connection limit**, Bounds), so on a large one a queue length wrongly set above 128 but within the bound passes N6, which still fails without step 4, when all 1,000 wait. On such a host the waiting connections hold more than "Scaling", Memory, counts for them (**Connection limit**, Bounds), and the excess comes out of the 78 MiB left there. How many CPUs the host's machine has is not verified: `/sys/devices/system/cpu/online` on the running instance would verify it.
- The connector's requests are outside the address and subject limits **(designer's call)**. Why: its callers share Claude's addresses (**Address limit**, Sources), so an address limit would make them one caller, and it already has places per person. Over: counting them, which makes `limit_in_flight` the one figure for the whole server. Accepts: a refused connector call costs a token check, and the server's total places are `limit_in_flight` plus the connector's 40.
- One address gets 15 of the 60 sign-in exchanges a minute, where the header tells addresses apart **(designer's call)**. Why: without it one caller at one request a second stops every sign-in, which the app-sessions design does not accept for a deploy in use ("Security", Anonymous cost). Over: a lower address rate, which would have to be under one request a second; or the same share for every key, which behind an unnamed proxy would let 15 made-up codes stop all sign-ins. Accepts: four addresses can still do it, one address can for part of a minute while WorkOS is slow (**Exchange share**, Bounds), and an app with no header named keeps today's exposure.
- A body limit of 16 KiB, 20 places and 128 connections **(designer's call)**. Why: "Scaling", Memory: these are the figures at which everything at its worst at once, the app's own rows included, stays under the 335 MiB that held in the probe, and `Bind` has none of the connector's checks on shape (pkg/mcp/handler.go:27-28). Over:
  - 32 places with the rows left out of the sum as the app's own, which refuse less, and come to 12.8 + 35.3 + 32 × 4.46 + 32 + 152.8 = 376 MiB for an ordinary handler that keeps its rows;
  - 64 KiB, 48 places and 256 connections, which come to 12.8 + 71.3 + 48 × 6.90 + 32 + 152.8 = 600 MiB (71.3 is F1's figure from a probe run at 256 connections; 6.90 is a place's 4.46 with its 16 KiB body's 0.76 replaced by the 3.20 of a 64 KiB one);
  - or the connector's checks in front of `Bind`, which allow a larger body but parse each one twice.

  Accepts: the places fill at the rate "Scaling", What breaks first, works out; an app with neither a connector nor an export has room to raise them; and one with larger bodies raises the body limit for all its routes, since there is none per route, and lowers its places to match.
- A websocket message is bounded by `limit_body_bytes`, with no key of its own, and a handler that needs another size calls `conn.SetReadLimit(n)` **(designer's call)**. Why: a message is caller input held by a handler in one place, as a body is, so one safe default covers both; and a handler may override it, since `Upgrade` returns the `*websocket.Conn` (pkg/http/http.go:293-314) and `SetReadLimit` only assigns the limit (gorilla/websocket v1.5.3, https://raw.githubusercontent.com/gorilla/websocket/v1.5.3/conn.go, :1112-1114, read 2026-12-26). Over: a separate `limit_socket_message_bytes`, which every app could set from the host, at the price of one more key and range. Accepts: an existing socket app that receives messages over 16 KiB must add that one line, or raise the body limit for every route, when it takes this version; and a changed socket size is set in code, not config.
- The framework does not limit the rate of messages on an open websocket; that is the app's to limit **(designer's call)**. Why: goals 1 and 2 still hold, since each message is capped and a handler that works on one message at a time, as the framework's example does (app/controller/example/controller.go:57-75), uses at most one database connection. Over: a token for each message in `ReadSocket`, which would need a key and an answer for what a socket over its rate gets, and only the app knows which is right. Accepts: one caller on one open socket can spend CPU and queries as fast as its handler reads, until the app limits it.
- The socket writer's writes get no deadline **(designer's call)**. Why: a silent socket holds a place just as long ("Failure and rollback"), so a deadline would close no hole. Over: 15 s for each write, which would free the place of a client that has stopped reading, but would cut an honest one whose network stalls and need an answer for what its handler then sees. Accepts: such a client keeps its place until it disconnects.
- An answer over the limit is a `500` **(designer's call)**. Why: only the app decides how much it returns, so it is the app's fault and must be seen. Over: sending it unbuffered, which lets a timeout meet a half-written body, what the buffer exists to stop (pkg/http/middleware.go:152-153). Accepts: an app with a larger answer finds out from the error line.
- `Shutdown` with no hook for an app's own goroutines **(designer's call)**. Why: the host can end the process without warning, so work must survive that in any case. Over: a `Stop(ctx)` that services may implement, which saves a job some repeated work. Accepts: a deploy repeats the step a job was in.
- Pool limits and a call deadline for `pkg/postgres` are declined **(designer's call)**. Why: the in-flight limits already bound the connections a flood can open ("Scaling", Database connections), and no caller can make Postgres hang; a deadline needs a context through every method of `postgres.Service`, which is that package's design and would hold up this one. Over: setting them here, as the app-sessions design lists under what its deploy waits for. Accepts: until the later design ships, `database/sql` opens and closes connections past its 2 idle ones, at a TLS handshake each (https://raw.githubusercontent.com/golang/go/go1.25.0/src/database/sql/sql.go, :960, read 2026-12-26; `pkg/postgres` sets no other figure, pkg/postgres/service.go:204-223), and a hung Postgres fills the places until its connections break ("Failure and rollback").
- Four inherited questions are declined: (a) a log write that cannot block; (b) a mark for lines zap drops, and a test of its sampler; (c) logging a panic after the cut on every route; (d) narrowing the websocket bypass of the 10 s cut to a real handshake **(designer's call)**.
  - Why: (a) no caller can block stderr; (b) it protects no resource; (c) it is a diagnostic, not a limit; (d) any client can send a whole handshake's headers. A list of socket routes cannot replace the check either: a handler under `app.Spec` may upgrade too (app/pages_logpath_test.go:493-494), and existing tests and the app-sessions design's S17 rest on the bypass for any route of the app's own (app/pages_timeout_test.go:94-108).
  - Over: (a) a buffered writer that drops lines when full; (b) a counter written once a second; (c) `Buffered` with a logger everywhere; (d) lifting the cut only once a handler takes the connection, which would cut every other request at the price of a second way through `Buffered`.
  - Accepts: (a) the app stalls until the host reads its log; (b) a flood hides some `request` lines with no trace; (c) such a panic leaves no line; (d) a request with that header is not cut, so a handler that would stop at its deadline keeps its place until its own calls end.
- Every `429` and `503` this design answers says `Retry-After: 1`, a constant **(designer's call)**. Why: a second refills any rate this design sets by at least one request (every rate key's lowest value is 1 a second), and a place frees when a request ends, which the server cannot foretell. A refusal costs about 0.11 ms ("Scaling", What breaks first), so a client that comes back too early costs little. Over: a time worked out from the bucket, which is right for a rate and a guess for a place; and a longer constant, which makes a person wait after a short burst. Accepts: clients refused together may come back together, and are refused again at the same cost; a client that wants to spread out adds its own delay.
- `GET /health` is outside the address limit **(designer's call)**. Why: it reads no database, so it uses nothing the places protect, and the host must get an answer from a busy app. Over: limiting it like any route, which lets a flood get the health check refused and a working app restarted. Accepts: a flood of `/health` costs CPU and connections, bounded by the connection cap only.

## Left to the builder

- Whether pkg/http/limits.go is one file or several, and the unexported names in it.
- How `Buffered` finds the place in the context, how the address limit's key is kept apart from the subject limit, and how the key function reaches the logger.
- How tests swap the 250 ms and the 15 s of **Connection limit**, and whether D3 runs `Run` in the test process or in a child.

## Design review

Panel: GOAL, BLD, QLT, SCL, INF, SEC, FUN. Why: the full panel; no screen is added or changed, so `magic-carpet` and `bluebird` do not join.

Round 1:
Pre-check: 17 found, 17 fixed
- GOAL-1 Success says /health answers during F1; F1 only checks it after the flood ends, and goal 2 leans on an unrelied-on proxy: revised Why, Goals, non-goals, anti-goals, Infrastructure and dependencies, Security, How we'll know it works
- GOAL-2 The default 16 places an address refuses an honest page load, which is the first anti-goal: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Decisions
- GOAL-3 With no new config, every user behind a proxy shares one address allowance: revised What we're building, Goals, non-goals, anti-goals, Security, Decisions
- GOAL-4 Sending `Upgrade: websocket` lifts the answer limit and the 10 s cut, which the second anti-goal forbids: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Decisions
- GOAL-5 Hung handlers hold all 48 places with no bound, which is the third anti-goal: revised Goals, non-goals, anti-goals, Failure and rollback, How we'll know it works, Decisions
- GOAL-6 Does thetraveler's public deploy still wait for pool limits and a Postgres call deadline?: owner: delegated 2026-12-25: no; the two are dropped as conditions of the first public deploy and go to a later `pkg/postgres` design that holds nothing
- GOAL-7 Goal 1's memory sum omits decoded bodies, and no listed test measures the sum: revised Goals, non-goals, anti-goals, Scaling, Infrastructure and dependencies, How we'll know it works, Decisions
- GOAL-8 Exchange share ships scope that no goal asks for: revised Goals, non-goals, anti-goals
- GOAL-9 Goal 5 is absolute, but the design cuts some requests at shutdown: revised Goals, non-goals, anti-goals
- GOAL-10 Fifteen public config keys, when the first app is said to need only a few: noted: that an app may change each limit by config and not by code is the delegated decision of 2026-12-25, and the tests on a real listener set them that way
- BLD-1 Position of LimitSizes relative to the auth slot and subject limit is not stated: owner: delegated 2026-12-25: directly inside `TimeoutMW`, ahead of the auth slot and the subject limit
- BLD-2 CallerKey's answer is ambiguous once the subject limiter also stores a key: owner: delegated 2026-12-25: it always returns the address limit's key, never a subject
- BLD-3 Trips bump's in-flight values (floor 12, L2 uses 8) panic under the address-below-total check: revised Infrastructure and dependencies, Delivery
- BLD-4 Declined inherited questions are not listed as decisions, and one decision ends in an open question: owner: delegated 2026-12-25: the four declines and the `GET /health` exemption are listed as designer's calls, and the ruling on GOAL-6 closes the open question
- BLD-5 D3's process is fixed by the test list but left open here: revised How we'll know it works
- BLD-6 "Set its key on the host; no code" holds only if the app already declared that key with an env tag: revised Failure and rollback
- QLT-1 netutil.LimitListener hides CloseWrite, so net/http's 431 ends in a connection reset: revised Fit with existing features
- QLT-2 The config loader is not named: a declared but unset int key arrives as 0, not absent, and panics: owner: delegated 2026-12-25: an integer 0 means the default, and the text `"0"` panics
- QLT-3 A new response cap and token bucket beside pageBuffer/bufferedWriter and x/time/rate: revised Fit with existing features
- QLT-4 No outcome for callers that read r.Body themselves, or for ReadSocket's log on an oversize message: owner: delegated 2026-12-25: `Problem` answers the `413`, and `ReadSocket` logs one Warn
- QLT-5 Size limits has no fixed place relative to the auth and subject layers: owner: delegated 2026-12-25: directly inside `TimeoutMW`, ahead of the auth slot and the subject limit
- SCL-1 Open websockets keep request places forever; 48 idle sockets make every route answer 503: revised Fit with existing features, Scaling, Failure and rollback, How we'll know it works, Decisions
- SCL-2 Memory sum counts a body as 64 KiB; the same section measures it at 3.2 MiB decoded: revised Goals, non-goals, anti-goals, Scaling, Infrastructure and dependencies, How we'll know it works, Decisions
- SCL-3 16 places an address refuses an honest first page load of more than 16 parallel files: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Decisions
- SCL-4 The response cap acts after the whole answer is already encoded in memory: revised Fit with existing features, Scaling
- SCL-5 Lowering only limit_in_flight to 16 or less stops the app at startup: revised Infrastructure and dependencies
- SCL-6 Ten times load is checked for places only, not for the 0.1 CPU: owner: delegated 2026-12-25: the CPU breaks first at ten times, stated with its arithmetic; the hosting design measures a request's cost
- SCL-7 "At most about 4 MB a second" of log holds only at 200 requests a second: revised Fit with existing features
- INF-1 A limit cannot be changed on the host without code, though the failure path says it can: revised Infrastructure and dependencies, Failure and rollback, How we'll know it works, Delivery
- INF-2 GOMEMLIMIT and "the host's two settings" are relied on but not listed: owner: delegated 2026-12-25: every app on a 512 MiB host sets `GOMEMLIMIT=400MiB`, and one without a connector that does not gets a Warn
- INF-3 Render free-tier limits are not stated: owner: delegated 2026-12-25: the hosting design owns them; this one states what is known
- INF-4 Clean stop rests on host behaviour that no check verifies: owner: delegated 2026-12-25: V2, run and recorded before the first public deploy, does not hold it
- INF-5 Hand-written token bucket while golang.org/x/time is already in the build: revised Fit with existing features
- SEC-1 Idle websockets hold places forever, so three addresses can 503 the whole app with no end: revised Fit with existing features, Scaling, Failure and rollback, How we'll know it works, Decisions
- SEC-2 With no address header named, the exchange share cuts sign-in to 15 a minute for all users together: revised Fit with existing features, How we'll know it works, Decisions
- SEC-3 Hostile 64 KiB bodies in all 48 places exceed the memory left, by the design's own probe: revised Goals, non-goals, anti-goals, Scaling, Infrastructure and dependencies, How we'll know it works, Decisions
- SEC-4 /health, preflights and unauthenticated connector calls have no rate limit but use the shared connections: revised Security, Fit with existing features
- SEC-5 A caller's address in the exchange window can stay far longer than the stated 60 s: revised Fit with existing features, Security
- SEC-6 V1 can pass when the address header is missing and every caller shares one allowance: revised How we'll know it works
- FUN-1 V1 can pass while the address header is never read, and names no request: revised How we'll know it works
- FUN-2 E1 passes even if the callback never passes the caller's key to the exchange limit: revised How we'll know it works
- FUN-3 A named address header that does not arrive puts all callers on one allowance, silently: owner: delegated 2026-12-25: one Warn a process, and the request is served under `RemoteAddr`'s key
- FUN-4 Open websockets hold places for good; 48 of them turn every other request into 503: owner: delegated 2026-12-25: sockets stay counted in both counts, and an app with websockets raises the keys
- FUN-5 Several stated behaviours have no listed test that would fail without them: revised How we'll know it works
- FUN-6 F1's logged figures will not appear in the CI run: revised How we'll know it works
Test note: Anti-goal 1: load a page with more files at once than limit_address_in_flight from one address with the defaults and assert no 429; repeat with two people behind one address.: added A9
Test note: F1: request /health while the 256 connections are still held, not only after they time out, and record how long it waits.: added F1
Test note: A1, A2 and A4: also assert that GET /health answers 200 during the flood, since the success line names them.: added A1, A2, A4
Test note: An ordinary JSON route sent `Upgrade: websocket` without a real handshake: assert the 10 s cut and the response limit still apply.: added B5
Test note: Hold all 48 places with handlers that never return and assert what frees them, and after how long.: added A3
Test note: B1 chunked: json.Decoder returns once the value is complete, so make the byte past the limit part of the JSON value. Trailing padding decodes with no 413.: added B1
Test note: C1: limit_in_flight set alone to 16 or less must panic with the address/total message, not only the equal pair set explicitly.: declined: the address default now follows `limit_in_flight` down, so that key alone starts the app; C1 asserts it
Test note: CallerKey: on a signed-in request behind both limiters, assert which key it returns.: added S1
Test note: H1: read the 431 through to a clean EOF behind the real LimitListener; a status-only check passes while the connection is reset.: added H1
Test note: On a signed-in request with both limiters: CallerKey still returns the address, and Buffered's second hold is on the address place, not overwritten by the subject limiter's context values.: added S1, A2
Test note: C1: a config struct that declares an int limit key and leaves it unset in YAML behaves as the design decides (default or panic).: added C1
Test note: With websockets open up to the cap, a plain request from another address is still served.: declined: open sockets count in the total by the ruling on FUN-4; A7 asserts the `503` and that a close ends it
Test note: 48 blocked handlers each holding a decoded worst-case 64 KiB body: measure live heap against the Memory table.: added F2
Test note: A page load of more than 16 parallel files from one address gets no 429.: added A9
Test note: No test sets a limit through an environment variable on an app config struct with an `env:` tag, the path a host uses to change a limit.: added C2
Test note: A5: add a named header that is present but empty, and one whose last value ends in a comma; both must fall back to RemoteAddr.: added A5
Test note: A1 or A7: a 429 on a page path that carries a capability has no `instance` and logs the template path, not the path as sent.: added A1
Test note: B1: the 413 from ParseBody writes no log line holding the body or the query string on a logged path.: added B1
Test note: E1: one caller behind an unnamed header does not lower the limit for all callers below today's 60.: added E1, E2
Test note: B2: a Set-Cookie the handler set before the answer went over the limit is absent from the 500.: added B2
Test note: A3: also assert `Retry-After: 1` and `code` `unavailable` on the `503`; B1: assert `code` `payload_too_large` and `detail` on the `413`.: added A3, B1
Test note: A7: after the websocket, page and callback requests end, assert each gave its place back (a further request from that address is served).: added A7
Test note: S1: say whether the subject is refused on places or rate, and cover both through the app.: added S1

Round 2:
Pre-check: 12 found, 12 fixed
- GOAL-11 Lowering limit_in_flight alone to 8 or less lets one signed-in person hold every place, against goal 2: revised Infrastructure and dependencies, How we'll know it works
- GOAL-12 A connection flood costs about 1 request a second, not 26, because an idle connection is kept for 120 s: revised Security, How we'll know it works
- SCL-8 F1 and F2 may both pass with a memory sum over the 335 MiB ceiling: revised Scaling, How we'll know it works
- INF-6 A config-file value alone does nothing for an app that has not declared the field: revised Failure and rollback
- SEC-7 The 2.82 MiB a place leaves out the answer's rows, which the Memory table says it includes: revised Goals, non-goals, anti-goals, Scaling, Infrastructure and dependencies, How we'll know it works, Decisions
- SEC-8 n / 3 is not the most elements a body can make: a rejected `[0,0,...]` body makes n / 2: revised Scaling, How we'll know it works
- FUN-7 V1 (c) passes even when the proxy forwards unfinished requests to the app: revised Infrastructure and dependencies, Security, How we'll know it works
Test note: F2: keep the answer's rows alive (runtime.KeepAlive after the encode) and give them distinct strings. Otherwise the collector frees them before the measurement and the test passes at 2.8 MiB a place.: added F2
Test note: C1: with limit_in_flight alone at 8, assert that the subject limit is below it, or that startup refuses the pair.: added C1
Test note: F1: add a variant where each of the 128 connections completes one GET /health and then stays idle, and log how long a new /health waits.: added F3
Test note: F2: name whether each held request also has its filled 1 MiB response buffer, as the Memory row's working lists it, and not only the decoded body and a stopped encoder.: added F2
Test note: F2: keep the answer's rows referenced until after the held write, or assert that they are not counted; as described, the collector frees them before the heap is read.: added F2
Test note: F2 or B1: add a 16 KiB `[0,0,...]` body bound into a slice of 128-byte structs; the handler gets the malformed-body problem and the place stays under the 2.82 MiB figure.: added B1, F2
Test note: E2: each of the 16 callbacks needs its own started flow (cookie and state), or it stops before the exchange and never counts against the caller's 15.: added E2
Test note: V1: also record that the app's log has no `client address header missing` line during (a) and (b); it shows directly that the named header arrived.: added V1

Round 3:
Pre-check: 9 found, 9 fixed
- BLD-7 Using limit_body_bytes as the websocket message bound is a choice not listed: owner: delegated 2026-12-25: it is bounded by `limit_body_bytes` with no key of its own, and a handler may change it with `conn.SetReadLimit(n)`
- BLD-8 If this merges first, nothing the app-sessions builder reads says to make web app files light: owner: delegated 2026-12-25: this PR, if first, writes the duty into app/CLAUDE.md
- QLT-6 Body grace can cancel a kept-alive connection, so the next request on it starts already cancelled: revised Fit with existing features, How we'll know it works
- QLT-7 Respond is unchanged, so an oversize answer writes a second Error line: revised Fit with existing features, How we'll know it works
- QLT-8 The connector's existing handling of unread bodies is not named beside Body grace: revised Fit with existing features
- QLT-9 Address parsing is placed in app/app.go, but the value it stores is read by pkg/http: noted: fair, and carried to the plan: the function that reads the address and writes the context value is exported from pkg/http/limits.go beside `CallerKey`, and app/app.go only wires it
- SCL-9 Connections waiting in the accept queue hold unbounded-by-design kernel memory, missing from the sum: revised Goals, non-goals, anti-goals, Fit with existing features, Scaling, Infrastructure and dependencies, Security, How we'll know it works, Decisions
- SCL-10 A place can be held to the 15 s read or write timeout, not 10 s: revised Scaling
- SCL-11 A socket is counted only while its handler runs, not while it is open: revised Fit with existing features
- INF-7 Postgres and WorkOS, which the limits are sized around or change calls to, are not listed: owner: delegated 2026-12-25: one paragraph lists both as existing services with no call, plan or price added
- SEC-9 Messages on an open websocket have a size limit but no stated rate: owner: delegated 2026-12-25: the rate is the app's to limit, and the design says so where a socket author reads it
Test note: A5: write the one-line forged case as `forged, real` with a space after the comma, as X-Forwarded-For is sent, so an untrimmed last part that fails to parse and falls back to RemoteAddr fails the test.: declined: a closing sweep; carried to the plan's A5
Test note: C1: set limit_address_in_flight explicitly (for example 3) with limit_subject_in_flight unset, and assert the subject's default. "as `limit_address_in_flight`" can be read as that key's value or as its default rule.: declined: a closing sweep; carried to the plan's C1, where the subject's default is the default rule and not the address key's value
Test note: N3: after a POST whose body was read fully, delay the answer's final write past 250 ms, then send a second request on the same connection and assert its context is not cancelled.: added N3
Test note: B2: for an answer sent through `Respond`, assert that there is exactly one Error line in total and no `encoding response` line.: added B2
Test note: Goal 1, connection flood: open several times limit_connections, each sending data, and check the memory of the queued, never-accepted sockets (/proc/net/tcp rx_queue or /proc/net/sockstat) stays within the sum. F1 and F3 stop at 128.: added N6
Test note: A8: with a header named whose last value is text that is no address, assert the Warn line holds the header's name and neither the value sent nor RemoteAddr's address.: declined: a closing sweep; carried to the plan's A8
Test note: E1 or E2: assert the `exchange limit` Warn line for a caller over their share of 15 holds no address and no hash of it.: declined: a closing sweep; carried to the plan's E2
Test note: V1 (c): record how many connections the first machine actually held open in each flood. A load tool stopped by its file-descriptor limit or a failed dial would pass the check without testing it; fewer than 128 held is not a pass unless the host's edge refused the rest.: declined: a closing sweep; carried to the plan's steps for V1
Test note: V1 (c): have the first machine speak HTTP/1.1 (force it in ALPN). Over HTTP/2, one half-sent header block or idle GET per 'connection' is not the case the check describes.: declined: a closing sweep; carried to the plan's steps for V1
Test note: V1 (c): state that if the closes stay at about 5 s with limit_header_seconds at 10 they are the edge's, so (2) passes. thetraveler does not declare that key among its six, so the rerun needs the field added first.: declined: a closing sweep; carried to the plan's steps for V1

Round 4:
Pre-check: 6 found, 5 fixed
- GOAL-13 Body grace is tied to no goal, and goal 2 excludes the connections it protects: noted: fair, and carried to the plan: its Body grace task and the PR's description name the case the layer is for, a proxy that waits for whole headers, reuses idle connections and passes a body on as it arrives, and list N3 and N5 as that task's proof
- BLD-9 The new exit status 1 on a listen or serve failure is not listed as a decision: noted: fair, and carried to the plan: app/CLAUDE.md and the PR's description say that a failed listen or serve now exits 1; **Clean stop** and D4 already fix the behaviour
- QLT-10 Body grace is bypassed by any answer over 2 KB: a long path holds a refused connection for 15 s: revised Fit with existing features, How we'll know it works
- SCL-12 On older kernels an accepted connection keeps the queue's 8 KiB receive window after its buffer is raised: noted: fair, and carried to the plan: N2 also reads the window clamp, V1 records the host's kernel version, and docs/BEST_PRACTICES.md §4 warns an app that raises `limit_body_bytes` for clients it serves directly; at the 16 KiB default a body is two such windows, so nothing is broken
- SEC-10 A closed websocket can keep its place forever through the framework's own SendMessage, so 20 sockets end the app: revised Goals, non-goals, anti-goals, Fit with existing features, Failure and rollback, How we'll know it works, Decisions
- SEC-11 The exchange share caps starts per minute, but one address can still hold all 4 exchanges in flight: revised Goals, non-goals, anti-goals, Fit with existing features, Decisions
Test note: V1 or V2: also read /sys/fs/cgroup/memory.max on the deployed instance and record it. Goal 1's arithmetic takes the host's 512 MB as 512 MiB; at 512,000,000 bytes (488 MiB) the peak of 443 + 34 + 33 MiB does not fit. The design names this read but no check performs it.: declined: a closing sweep; carried to the plan's steps for V1
Test note: E1: after one caller's refused 16th, assert that exactly 45 more starts from other callers are admitted, so that a start refused by the share is not recorded against the 60.: declined: a closing sweep; carried to the plan's E1
Test note: N3: repeat the refused-POST case with a 3,000-byte path, and with a handler that answers 9 KB, with the declared body never sent; both must be answered and closed within 1 s.: added N3
Test note: CI runs only on ubuntu-latest, and recruiter, a consumer, builds on macOS (launchd). Build pkg/http and app with GOOS=darwin so the Linux-only socket steps of **Connection limit** cannot break a later bump.: declined: a closing sweep; carried to the plan as a build step for both packages
Test note: Websocket place: through an app, a client opens a socket on a handler written as in docs/BEST_PRACTICES.md:461-481, sends 50 messages, reads none and disconnects; assert the handler returns and its address place and total place are free within 1 s.: added A12
Test note: E1: one caller with 4 exchanges in flight, and a second caller's start at the same moment: assert whichever outcome the design settles for SEC-11.: declined: a closing sweep; carried to the plan's E1, where the second caller's start is refused
Test note: D1: assert the in-flight answer completes before Run returns. A Run that returns as soon as the listener closes (ErrServerClosed) still answers it inside the test process, so D1 as worded passes while goal 5 is broken.: declined: a closing sweep; carried to the plan's D1
Test note: P1: at defaults, also assert through an app that a 16,385-byte body gets 413, a 1,048,577-byte answer gets 500, and Run's listener is capped at 128. 'Server and limiters' does not cover the size limits or the listener.: declined: a closing sweep; carried to the plan's P1
Test note: LimitListener: an Accept that returns an error must not use up a slot, and a second Close of one connection must free only one. N1, N4 and N7 name neither; with n=1, fail Accept once, then close a connection twice and check only one more is admitted.: declined: a closing sweep; carried to the plan's N1
Test note: A8 and E2: assert that neither limits Warn line, nor any other line, holds the address or the header's value. 'Address limit' Fails and 'Security' promise it, but A8 only counts the lines.: declined: a closing sweep; carried to the plan's A8 and E2

Round 5:
Pre-check: 8 found, 8 fixed
- GOAL-14 Goal 1's rule does not say the connector's figure leaves out what tool handlers load: noted: fair, and carried to the plan: the rule in docs/BEST_PRACTICES.md §4 says that a connector's live MiB includes 32 times what one tool handler loads, and the PR that gives an app its first connector tool works that sum; thetraveler's own, about 326 MiB, is under the 335
- GOAL-15 A socket handler that only sends never ends after its client leaves, and keeps its place: revised Fit with existing features, Failure and rollback
- GOAL-16 The trips design is now approved, and two statements quoted from it no longer match: revised Scaling, Delivery
- BLD-10 Body grace, and its cut of a still-sending client, is not listed as a decision: noted: fair, and carried to the plan: the PR's description lists the layer as a choice, over `Connection: close` on a refusal, which lets the answer go at once but still keeps the connection waiting for the body, and over net/http's own 15 s; **Body grace** already fixes the behaviour and what it costs a client
- SCL-13 The per-place rule leaves out pages, whose 64 KiB forms share the 20 places: noted: fair, and carried to the plan: the rule in docs/BEST_PRACTICES.md §4 also counts a page's place as its 64 KiB form, about 1.9 MiB, its data and both of its buffers; the default of 20 stands for a form alone, and the trips design adds no page
- SCL-14 The memory margin depends on 512 MB meaning 512 MiB, and no listed check reads it: noted: fair, and carried to the plan: the steps for V1 record `/sys/fs/cgroup/memory.max` on the running instance, as the test note of round 4 already has it; at 488 MiB the binary's pages are read again from disk, which is slow and not a kill
- SCL-15 How often a closed connection's unsent bytes are checked is not stated, nor its CPU cost: noted: fair, and carried to the plan: the check backs off from 5 ms to 100 ms, so 128 such connections make at most 1,280 cheap system calls a second once they have settled; the probe checked every 100 ms
- FUN-8 N7 passes with Connection limit step 5 removed: a 60 KiB answer is fully acknowledged by an unread client: revised Fit with existing features, How we'll know it works
Test note: A12 covers only a handler that reads in its loop. Add a socket handler that only sends on a timer: after the client disconnects, assert whichever outcome the design settles on (it returns, or it is documented as needing its own read).: declined: a closing sweep; the design now says it needs its own read, and a handler written that way is carried to the plan's A12
Test note: Goal 1 with a connector: F2 fills only the 20 app places. For the first app with a connector, measure live heap with 32 tool calls each holding its real rows, and check the total against 335 MiB.: declined: a closing sweep; carried to the plan as a duty of the first app with a connector, since this repository has no such tool to measure
Test note: N3: add a POST with `Expect: 100-continue`, a declared body never sent, refused 429 or 413: the final status is read and the connection closed within 1 s, since Body grace's read is the first read of that body.: declined: a closing sweep; carried to the plan's N3
Test note: Body grace at a cut: a handler still blocked reading a stalled body when Buffered writes the 504 (an app route and the connector) gets the 504 within about 250 ms of the cut, with -race clean, since step 3 then reads the same body on the other goroutine.: declined: a closing sweep; carried to the plan's N3
Test note: F2 covers only an API place. A variant with 20 page POSTs of 64 KiB distinct keys, each rendering near 1 MiB, would show what a page place holds.: declined: a closing sweep; carried to the plan's F2
Test note: N7: also assert that a normally read answer with Connection: close frees its slot promptly, far below the 15 s wait.: declined: a closing sweep; carried to the plan's N7
Test note: A12: add a client that sends without reading until the server's write blocks, then disconnects; assert the handler returns and its place is free. 50 short messages fit in the socket buffers, so A12 as worded only covers a write that fails, not one already blocked when the client goes.: declined: a closing sweep; carried to the plan's A12
Test note: A12: 50 small echoes can all be written before the disconnect is seen, so the test may pass without Socket writer step 2. Send far more (the probe also used 200,000) or shrink the client's receive buffer, and confirm it fails without step 2.: declined: a closing sweep; carried to the plan's A12, which is first run without step 2 to see it fail
Round 6:
Pre-check: 6 found, 6 fixed
- BLD-11 Two choices a caller or handler author feels are not listed as decisions: noted: fair, and carried to the plan: the PR's description lists both as choices, that `SendMessage` does not report a lost message, over an error, which its `out chan` signature cannot carry back from the writer, and that a closed connection's unsent bytes are discarded after 15 s, over leaving them to the kernel uncounted; **Socket writer** and **Connection limit** already fix both behaviours
- QLT-11 How Controller.Upgrade learns the body limit is not stated: noted: fair, and carried to the plan: `LimitSizes` puts the body limit on the request's context and `Upgrade` reads it there, setting no limit when it is absent, so `Controller` gains no field; what a caller sees is already fixed by **Size limits**, Does (6)
- SCL-16 The once-a-process Warn for a missing address header is shared mutable state with no stated guard: noted: fair, and carried to the plan: the line is written through a `sync.Once`, and A8 also sends requests without the header at the same instant, so `-race` would show a plain flag
- SCL-17 Headers kept by handlers that outlive their 504 are not in the memory sum: noted: fair, and carried to the plan: the rule in docs/BEST_PRACTICES.md §4 adds 0.28 MiB of headers to what a place holds after its cut. The sum stands: a handler that hangs before it answers holds no encoding and no buffer, 2.05 of its place's 4.46 MiB, which is more than those headers; and 20 that hang after answering, with their rows still in use, come by the challenge's own sum to 331.6, under the 335
Test note: Whichever build merges second: serve a web app file larger than limit_response_bytes through Handler() and get 200 with the whole file. A9's 100 files do not show that web app requests stay outside Size limits, and an export's script bundle can pass 1 MiB.: declined: a closing sweep; carried to the plan as part of A9's second half, and to the duty this PR writes into app/CLAUDE.md if it merges first; the app-sessions design already sends these requests past `TimeoutMW`, and so past **Size limits**
Test note: B3: open the socket through an app with a non-default limit_body_bytes, so a fixed 16,384 in Upgrade, or a limit never passed to it, fails the test.: declined: a closing sweep; carried to the plan's B3
Test note: A1 or A4: the `GET /health` exemption is exact. From an address over its rate, `POST /health` and `GET /health/x` are still counted and get the `429`, so the exemption cannot be widened by a prefix or method-blind match.: declined: a closing sweep; carried to the plan's A4
Test note: A12: after a failed write and the handler's `close(out)`, assert the writer goroutine has ended too. Step 2 now keeps it receiving until the close, and no place or connection count would show a leaked one.: declined: a closing sweep; carried to the plan's A12
Test note: Connection limit step 5: close a connection while a Write is blocked on a client that reads nothing; the Write returns at once, the connection stays counted, and it is discarded after the wait.: declined: a closing sweep; carried to the plan's N7
Quorum: GOAL, BLD, QLT, SCL, INF, SEC, FUN clear on revision 6

Round 7:
Pre-check: 2 found, 2 fixed
- FUN-9 (Base to Base) `Retry-After: 1` on every refusal has no stated reason: revised Decisions
- FUN-10 (Base to Base) the paths are pinned to 600ec89 and `pkg/postgres` has changed since: revised Scaling, Failure and rollback, Decisions
- FUN-11 (Base to Base) none of the behaviours could be exercised on this pull request: noted: a design ships no code; its tests run in the code pull request, and V1 and V2 on the host
- SCL-18 Subject place is freed before the answer is written, so one signed-in person can hold all 20 places: revised Fit with existing features, How we'll know it works
Test note: S1: with 2 places a subject, one subject from two addresses asks for two 1 MiB answers and reads neither; its third request, from a third address, gets 429 until one answer is read or times out.: added S1
Test note: B1: with limit_subject_burst 1, a signed-in request with an oversize Content-Length gets 413, and the same subject's next ordinary request is still admitted.: declined: a closing sweep; a fair case, carried to the plan
Test note: A1 or B4: from an address over its rate or places, an oversize Content-Length gets 429, not 413.: declined: a closing sweep; a fair case, carried to the plan
Test note: D3: also send SIGINT.: declined: a closing sweep; a fair case, carried to the plan

Round 8:
Pre-check: 3 found, 3 fixed
- GOAL-17 Goal 3 and the leak anti-goal still say a place ends at the handler's return; the design now holds it longer: noted: the wording lags the rule, and nothing built turns on it: **Limiter**, Does 5, "Decisions", A10 and S1 fix what is built. The fuller wording is carried to the plan, which quotes Does 5 as the rule
- SCL-19 Refusal answers take server places with no subject place, so three addresses can still fill the 20: noted: no code change is asked; goal 2's sentence covers a person's admitted requests, and a refusal's place is the address's, which "Scaling", What breaks first, already says three addresses can fill. Carried to the plan as a line of docs/BEST_PRACTICES.md §4
Test note: Exchange share, whichever build merges second: a caller past 15 starts on the phone callback ends unavailable with no WorkOS call, so a phone path that passes start an empty caller fails the test.: declined: a closing sweep; a fair case, carried to the plan
Test note: A2: a signed-in handler that panics gives back its subject place too. The second hold is dropped when the address Middleware "returns", and TimeoutMW re-raises the panic through it, so a drop that is not deferred leaks the place while A2 as written still passes.: declined: a closing sweep; a fair case, carried to the plan
Test note: V1: on the deployed instance, also confirm that the socket buffer, queue and TIOCOUTQ calls succeed, for example by logging the read-back values once. Connection limit ignores their failure with no log, and the 34 MiB kernel figure in Scaling rests on them; only Linux 6.18 was probed.: declined: a closing sweep; a fair case, carried to the plan
Test note: A2 or S1: a signed-in handler that panics, or raises http.ErrAbortHandler, more times than limit_subject_in_flight: the next request is still served. The panic unwinds the address limit's Middleware, so its drop of the subject place's second hold must be deferred, or the person is locked out.: declined: a closing sweep; a fair case, carried to the plan
Test note: S1 with -race: signed-in handlers that return at the same instant as the 10 s cut, repeated many times: both counts end at zero, whether the subject limit adds its second hold just before or just after the address limit's Middleware returns.: declined: a closing sweep; a fair case, carried to the plan
Test note: S1: run the unread 1 MiB case with a small client receive buffer set before connect, on a listener with Run's buffers, and confirm it fails with the subject's second hold removed; otherwise the kernel may take the whole answer.: declined: a closing sweep; a fair case, carried to the plan
Test note: A2: with 1 place a subject, after a signed-in request cut at the budget returns, and after a signed-in handler panics, the same subject's next request is admitted. A second hold never dropped would lock that person out until restart.: declined: a closing sweep; a fair case, carried to the plan
Test note: S1: a signed-in websocket gives back its subject place when its handler returns (1 place a subject: open, close, open again).: declined: a closing sweep; a fair case, carried to the plan
Quorum: GOAL, BLD, QLT, SCL, INF, SEC, FUN clear on revision 8

Round 9:
Pre-check: 4 found, 4 fixed
- BLD-12 The GOAL-6 ruling still says "this design's one PR"; Delivery now has two: revised Delivery
- GOAL-18 Goal 1 is absolute, but the sum it names is exceeded on a host with more than 31 CPUs: revised Goals, non-goals, anti-goals
- GOAL-19 The Why gives no problem or success line for the only work left, Delivery §2: revised Why
- GOAL-20 §2 waits for the design PR of revision 9, but the revision under review is 10: revised Delivery
- QLT-12 The change to what existing apps answer for OPTIONS * is not stated: revised Fit with existing features
- SEC-12 Body grace does not cover every request: net/http's own 417 never reaches it: revised Fit with existing features, Security, How we'll know it works
- SEC-13 The exchange share's caller hash has no stated end of retention: revised Security
Test note: N6: also run it once with step 4 removed and confirm it fails on the CI machine, since the bound now grows with runtime.NumCPU() and the design accepts that a queue length set slightly too high passes on a large machine.: declined: a fair case, carried to the plan of §2, whose PR shows the run; "Why" now names that failure as §2's measure of done
Test note: N3: a request with `Expect: something-else` and a declared body that never comes gets the 417 and is closed within 1 s. Keep this case if the suite has it; the design's test list does not name it.: added N3
Test note: §2: one green CI run does not show a flaky N6 is fixed. Run TestLimitsN6Queue repeatedly with -race -v (e.g. -count=50) and paste the waiting counts and runtime.NumCPU() in the PR.: declined: a fair case, carried to the plan of §2 as evidence for its PR; it is a way to run N6 and not a new case
Test note: §2: run the rewritten N6 once with shortQueue removed and show it fails, so that counting distinct addresses is proven not to pass vacuously.: declined: a fair case, carried to the plan of §2, the same run as the first note's
Test note: 'An address over its limit gets 429, or anyone 503, whatever the body': send an oversize Content-Length while over the address limit and while the server is full; expect 429 and 503, not 413.: declined: a fair case, carried to the plan, as round 7's like note was; either refusal costs the server the same and the handler does not run
