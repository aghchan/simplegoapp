# Server-wide limits

- Size: full
- Status: in review
- From: owner ruling Q8, recorded in docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md:190-203; session https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

Paths are this repository at 600ec89. "The connector design" is docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md. "The app-sessions design" and "the trips design" are docs/superpowers/specs/2026-12-25-app-sessions-design.md on this repository's app-sessions branch and docs/superpowers/specs/2026-12-25-trips-design.md in thetraveler, both in review and read on 2026-12-26. `server.go` is net/http's at go1.25.0, the version go.mod:3 names (https://raw.githubusercontent.com/golang/go/go1.25.0/src/net/http/server.go, read 2026-12-26). "The probe" is a throwaway build of this design in a copy of the repository, run on 2026-12-26 on Linux 6.18 with go1.25.0 and not committed. The host's pages are outside this session's network, so a fact marked "search summary" was read on 2026-12-26 in a search engine's summary of the page named and is not verified; reading the page verifies it. "Delegated" marks a decision the coordinator made under the owner's 2026-12-25 authority.

## What we're building

Limits on what one connection, one request, one answer and one caller may cost the server, a cap on how many requests run at once, and a clean stop when the host asks. Every app built on the framework gets them with no code and no configuration, and may change each in its config. The first app that needs them is thetraveler, on a host with 512 MB of memory and 0.1 of a CPU.

## Why

`Run` sets a read and a write timeout and nothing else (app/app.go:253-267). About 34 anonymous connections, each sending 1 MiB of short header lines, exhaust a 512 MiB host (the connector design, :1883-1899). An API body and a response buffer have no cap (pkg/http/http.go:371, :396; pkg/http/middleware.go:154-167), one caller can take every database connection, and a deploy cuts requests in flight. The owner ruled that this design merges before thetraveler goes public (Q8), so its first public deploy waits for it.

Success: with the defaults, the floods in F1 and A1 to A4 leave the process running and `/health` answering, and an app under the limits sees no difference (P1).

## Goals, non-goals, anti-goals

Goals:

1. Memory: no number of callers, signed in or not, makes the framework hold more than the sum in "Scaling", Memory. Done: H1, H2, N1, N2, B1, B2, F1.
2. Share: one address, or one signed-in person on the app's own routes, cannot take every place or every database connection. Done: A1 to A6, S1. This holds where the host's proxy is in front; "Security" says what is left without one.
3. A request holds its place until its handler has returned, not until its answer was cut (delegated; the app-sessions design's SCL-9 ruling). Done: A2.
4. Defaults: an app with no new config key is protected, and each key can be changed. Done: C1, P1.
5. Stop: on `SIGTERM`, requests in flight are answered before the process exits. Done: D1, D2, D3.

Non-goals:

- A web application firewall, protection from many addresses at once, and coordination between instances (delegated).
- The limits the connector and the pages already have (pkg/mcp/limits.go:8-13, pkg/mcp/handler.go:24-29, app/router.go:527). They stay as they are.
- How often a signed-in person calls the connector, which that design left open (:186-188); its 8 running calls a person still hold.
- Every question in "Inherited questions" marked declined.

Anti-goals:

- An honest page load, or a health check, refused by a limit meant for a flood.
- A limit an attacker resets by sending a header.
- A place that leaks, so that the server refuses everyone after some hours.

## Fit with existing features

The middleware chain (app/app.go:146-154) becomes, outermost first, with the new layers in bold: `logPathMW` when the app has pages, **body grace**, `RequestID`, `RequestLogger`, `Recover`, `CORS`, **address limit**, the timeout slot, the auth slot, **subject limit**, the inner handler. **Size limits** sit inside `TimeoutMW`, so a page and the connector, which do not pass `TimeoutMW` (app/app.go:135-144), keep their own caps.

**Server settings** (in app/app.go, `Run`, changed)
- Is: the `http.Server` gains `MaxHeaderBytes`, `ReadHeaderTimeout` and `IdleTimeout`; `ReadTimeout` and `WriteTimeout` stay 15 s.
- Inputs: `limit_header_bytes`, `limit_header_seconds`, `limit_idle_seconds` ("Infrastructure and dependencies", Config keys).
- Does: (1) refuses headers over the size; (2) closes a connection whose headers have not all arrived in time; (3) closes a connection idle for longer than the idle time.
- Fails: over the size, net/http itself answers a plain-text `431` and closes. It cannot be problem+json: no handler has run. Late or idle, the connection closes with no answer. None is logged by the framework. A client may retry with smaller headers.
- Bounds: net/http allows 4,096 bytes above the setting (server.go:931-942), so 20,480 at the default.
- Applies: every connection of every app that calls `Run`. A test that calls `Handler()` meets none of it.
- Tests: H1, H2, H3, P1.
- Sources: app/app.go:253-267; the `431` text is at server.go:2049-2050. The probe's 21,000-byte header got the `431` and its 20,300-byte one did not.

**Connection limit** (in pkg/http/limits.go, new; used by `Run`)
- Is: `func LimitListener(l net.Listener, n int) net.Listener`: `netutil.LimitListener` over a small listener whose `Accept` calls `SetReadBuffer` and `SetWriteBuffer` with 64 KiB on each TCP connection.
- Inputs: `limit_connections`.
- Does: (1) holds at most `n` accepted connections, a websocket's included until it closes; (2) fixes each connection's kernel buffers, so an answer a client does not read waits in the request's place and not in the kernel.
- Fails: at the cap a new connection waits in the kernel's accept queue, with no answer, until one closes. Nothing is logged. A failed buffer call is ignored: the connection works with the kernel's own sizes.
- Bounds: Linux doubles the size it is given: `getsockopt` in the probe read 131,072 bytes each way. The probe's 200 clients that never read a 786,516-byte answer held 53,338 pages of 4 KiB (208 MiB) of socket memory before and 6,484 (25 MiB) after.
- Applies: every connection.
- Tests: N1, N2, N4, F1.
- Sources: `golang.org/x/net` v0.57.0 is in the build (go.mod:129). The connector design measured the same kernel growth, about 0.77 MiB a connection (:1780-1792).

**Body grace** (in pkg/http/limits.go, new)
- Is: `func BodyGrace(next http.Handler) http.Handler`.
- Inputs: None, because the 500 ms is a constant.
- Does: when a request that declared a body, or sent one in chunks, returns from `next`, sets the connection's read deadline to 500 ms from then with `http.NewResponseController`. net/http sets a new deadline for the next request on the connection.
- Fails: a client still sending gets the answer already written and then a closed connection. An error from `SetReadDeadline`, as from a writer with no connection under it, is ignored. On a hijacked connection the call succeeds, so a websocket whose handshake declared a body reads nothing more after 500 ms once its handler returns; a handshake with no body, the ordinary one, is not touched. The probe showed both.
- Bounds: without it, net/http waits for up to 256 KiB of unread body (server.go:1139-1148, :1453-1454) until the 15 s read timeout, so a refused or signed-out caller sending one byte holds a connection for 15 s; at the default address rate that is 20 × 15 = 300 connections, over the cap. The probe measured 15.0 s for a `429` without it, and with it 0.50 s for a `429`, a `GET /health` and a preflight.
- Applies: every request, exempt ones included. It is outside every layer that wraps the writer, since the framework's `statusWriter` does not unwrap (pkg/http/middleware.go:105-124).
- Tests: N3, N5.
- Sources: as cited above; `SetReadDeadline` does not check for a hijack (server.go:499-501).

**Limiter** (in pkg/http/limits.go, new)
- Is: `func NewLimiter(total, each, rate, burst int, key func(*http.Request) string) *Limiter` with `func (this *Limiter) Middleware(next http.Handler) http.Handler`. It holds one mutex, a count of places, and 4,096 buckets, each with a count of places, a token balance and the time it was last filled.
- Inputs: `total` 0 means no server-wide count. `key` returning `""` means the request is not limited.
- Does: (1) picks the key's bucket by a hash seeded at startup; (2) refills it at `rate` tokens a second up to `burst`, a new bucket being full; (3) refuses with no token left or `each` places held, then with `total` places held; a refusal spends no token and takes no place; (4) otherwise spends one token, takes one place, puts the place and the key in the request's context and runs `next`; (5) gives the place back when every hold on it is dropped. `Middleware` has one hold, dropped when `next` returns or panics. `Buffered` takes a second before it starts its goroutine and drops it when that goroutine ends (pkg/http/middleware.go:220-265, changed by two lines).
- Fails: `429` or `503` with `Retry-After: 1` ("API contract"). The only log is the request's own `request` line with its status, which carries no address. The client may retry.
- Bounds: 4,096 × 40 bytes = 160 KiB, whatever the number of callers. Two keys share a bucket with a chance of 1 in 4,096, and the seed keeps an attacker from choosing whose.
- Applies: the two uses below. `Buffered` without a place in the context, as in `pkg/mcp`, behaves as today.
- Tests: A1, A2, A3, A4, A6.
- Sources: the two-hold place is the connector's own (`takeReader`, pkg/mcp/limits.go:52-77). `Buffered`'s goroutine outlives its answer (pkg/http/middleware.go:187-189, :270-276).

**Address limit** (in app/app.go, `NewApp` and `Handler`, changed)
- Is: one `Limiter` per app with `limit_in_flight`, `limit_address_in_flight`, `limit_address_rate` and `limit_address_burst`, keyed on `pkghttp.AddressKey(header string) func(*http.Request) string`.
- Inputs: the header `limit_client_ip_header` names, and `RemoteAddr`.
- Does: (1) with a header named and present, takes the text after the last comma of its last value; (2) when that is not an IP address, or no header is named or sent, takes `RemoteAddr`'s; (3) keys an IPv4 address whole, an IPv4-mapped one as IPv4, and an IPv6 address by its first 64 bits. `func CallerKey(ctx context.Context) string` returns the key, `""` without one.
- Fails: **Limiter**, Fails. With `ENV=PRODUCTION` and no header named, `NewApp` logs one Warn, `limits: no client address header, callers behind a proxy share one allowance`.
- Bounds: the config table's.
- Applies: every request that reaches the timeout slot: API, pages, the callback, websockets for as long as they are open, and paths no route serves. Not `GET /health`, whose failure makes the host restart the app ("Infrastructure and dependencies", Host). Not a request the router hands the connector (`isConnector`, app/app.go:136-138), whose callers share the addresses of Claude's servers and which has its own 40 places; the trips design counts it apart too (its "Fit with existing features", Server limits, 2). Not a preflight, which `CORS` answers first (pkg/http/middleware.go:330-335). Once the app-sessions design merges, its routes and web app files are covered with no change here: they skip the timeout slot's buffer, not this layer.
- Tests: A1, A3, A5, A6, A7, A8.
- Sources: as cited above.

**Subject limit** (in app/app.go, `NewApp` and `Handler`, changed)
- Is: a second `Limiter` with `total` 0, `limit_subject_in_flight`, `limit_subject_rate` and `limit_subject_burst`, keyed on `auth.FromContext(r.Context())`'s `Subject`.
- Inputs: the identity the auth slot verified (pkg/auth/middleware.go:17-21, :50).
- Does: holds one person to a share of their own, whatever addresses they call from.
- Fails: **Limiter**, Fails.
- Bounds: the config table's.
- Applies: a request with a verified subject, but not the connector's (`skipConnector`, app/app.go:163-174). With no sign-in registered, on a public route, or with a `SetAuthMiddleware` hook, there is no subject and no limit.
- Tests: S1.
- Sources: asked for by the trips design ("Fit with existing features", Server limits, 3; its delegated ruling SEC-2), whose own figures it sets by config.

**Size limits** (in pkg/http/limits.go, new; pkg/http/http.go, changed)
- Is: `func LimitSizes(body, response int, log logger.Logger) Middleware`, and three changes to `Controller`.
- Inputs: `limit_body_bytes`, `limit_response_bytes`.
- Does: (1) refuses a request whose `Content-Length` is over the body limit; (2) wraps the body in `http.MaxBytesReader`; (3) refuses a write that takes the buffered answer over the response limit, and once the handler returns replaces the whole answer, headers included, with a `500`; (4) `Bind` and `ParseBody` return `apierror.TooLarge("request body too large")` when the read hit the limit, and their other errors are as today; (5) `Upgrade` sets the connection's `SetReadLimit` to the body limit.
- Fails: body, `413`. Answer, the `500` problem and one Error line, `response too large`, with `request_id` and `limit`; retrying does not help. A websocket message over the limit closes the socket.
- Bounds: the config table's.
- Applies: requests inside `TimeoutMW`. An `Upgrade: websocket` request, which `TimeoutMW` does not buffer (pkg/http/middleware.go:194-197), has the body limit and no response limit. Pages keep 64 KiB and 1 MiB (app/router.go:527, pkg/http/page.go:15), the connector 256 KiB each way (pkg/mcp/handler.go:26, pkg/mcp/call.go:21).
- Tests: B1, B2, B3.
- Sources: `Bind` and `ParseBody` read with no cap (pkg/http/http.go:370-401); `Upgrade` sets none (:293-314).

**Exchange share** (in pkg/auth/weblimit.go, changed)
- Is: `const maxExchangesPerCaller = 15`; `start` becomes `start(now time.Time, caller string)`, and each start in the window keeps its caller.
- Inputs: `pkghttp.CallerKey(ctx)`; `""` is held only to the limits of today.
- Does: refuses a caller with 15 starts in the last 60 s, before the instance's own 60 are reached.
- Fails: as the exchange limit does today: `Failed(unavailable, …)` and its Warn line (pkg/auth/webcallback.go:189-194).
- Bounds: a quarter of the 60, so it takes four addresses to lock others out where it took one; 15 sign-ins a minute is more than one household's.
- Applies: the web callback, and the phone callback once the app-sessions design adds it to the same limiter.
- Tests: E1.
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
| Every app | The defaults of the config table. The existing tests of `app`, `pkg/http`, `pkg/auth` and `pkg/mcp` passed unchanged against the probe, which lacked only **Exchange share**, the `ParseBody` and `Upgrade` changes, the Warn line and the check of one limit against another. |
| recruiter | Nothing until it moves off v0.3.1 (/home/user/recruiter/go.mod:6). Then the defaults; it serves its owner on localhost (/home/user/recruiter/main.go:46-48). |
| `ParseBody` callers | A body over the limit is `413`, where any `ParseBody` error passed to `Problem` is a masked `500` today. |
| `X-Request-Id` (owner, Q9) | No change: `RequestID` already checks it in every app (pkg/http/middleware.go:38-67, tested at pkg/http/middleware_test.go:244-290). Nothing is left to close. |
| CLAUDE.md files | pkg/http, app and pkg/auth describe their new parts; docs/BEST_PRACTICES.md §4 gains the config table and the host's two settings. |

Duplication: `pkg/mcp/limits.go` and `pkg/auth/weblimit.go` also count callers. They stay: one is keyed after sign-in with two kinds of place, the other bounds calls to WorkOS. The limiter is not shared with them, since that would redesign limits that are out of scope.

**Inherited questions.** Each question an earlier design handed here, and its answer:

| Question | Answer |
|---|---|
| Header size and time; open connections; kernel send buffers (the connector design, :190-203) | **Server settings**, **Connection limit**. |
| `TimeoutMW`'s buffer (same) | **Size limits**, and the address limit's place is held while the answer is written. |
| `TimeoutMW`'s websocket bypass (same; :2486-2494) | Kept, now under both limiters and the body limit. Narrowing it to a real handshake is declined: any client can send those headers. |
| A log write that cannot block (:205-223) | Declined. No caller can block stderr, and the connection limit now bounds the requests that wait on it to 256, whose memory is F1's figure. The app still stalls until the host reads its log. |
| A mark when zap drops lines; a test of zap's sampler (same; :5095-5132) | Declined. It protects no resource; the cost is that a flood hides some `request` lines with no trace. |
| The length of a `request` line (same) | Bounded by the header limit: a path of at most 20 KiB, about 40 KiB once escaped, where it was about 2 MB (:2107-2114). |
| The log volume against the host's price (same) | The hosting design's. Its input: at 200 requests a second zap writes 101 `request` lines (:2084-2088), so at most about 4 MB a second. |
| Logging a panic after the cut on every route (:4408-4418) | Declined. It is a diagnostic, not a limit. |
| A per-caller limit (the pages design's non-goal, docs/superpowers/specs/2026-11-27-web-sign-in-and-pages-design.md:119-121; the app-sessions design, "Scaling") | **Address limit**, **Subject limit**, **Exchange share**. |
| `WriteTimeout` (the app-sessions design, "Scaling") | Unchanged. |
| Pool limits and a call deadline for `pkg/postgres` (same) | Declined; "Decisions" has the reason and what it leaves open. |
| A server-wide count apart from the connector, a cap that admits an itinerary, a bounded `Bind` (the trips design, "Fit with existing features") | `limit_in_flight`; 850,000 bytes is under the 1 MiB default; **Size limits**, Does 4. |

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
- Tests: A1.
- Sources: the shape of its neighbours, pkg/http/apierror/apierror.go:19-42; `Write` renders it (:57-78).

## Data model and migrations

None: every count is in memory, and a restart clears it.

## Scaling

**Load.** thetraveler's design point is 10 people at one request a second each, 10 a second, and ten times that is 100 (the app-sessions design, "Scaling", Load). At an assumed 200 ms a request that is 2 and 20 requests at once, under the 48 places.

**Cost.** Each request takes one mutex twice for its address and twice for its subject, each for a few arithmetic steps, and in an app with a connector two more route matches. The probe answered a `429` over one kept-alive connection in 113 µs of CPU and a `404` in 160 µs, the test's own client included. No query, no outbound call.

**Memory**, everything at its worst at once, against the 400 MiB `GOMEMLIMIT` the deploy guide sets (docs/BEST_PRACTICES.md:219-229):

| Holder | Live MiB | Working |
|---|---|---|
| The process | 12.8 | the connector design's baseline (:1731, :1771-1772) |
| Connections | 71.3 | F1's figure |
| Requests in flight | 51.0 | 48 × (1 MiB answer + 64 KiB body) |
| The connector's 40 places | 152.8 | the connector design, for the framework's test shapes (:144-146, :1726-1727) |
| Sum | 287.9 | leaves 112.1 for the app: its web export, and what 48 handlers hold |

Outside Go's count, the kernel holds at most 256 × 2 × 128 KiB = 64 MiB, so 464 of the host's 512 MiB. Live bytes near 400 MiB make the collector work harder; they do not end the process. An app whose handlers hold more lowers `limit_in_flight`: the trips design works its own figure from its own reads ("Scaling", What breaks first).

A decoded body is larger than its bytes. 65,536 bytes of `[{},{},…]` decoded into structs of eight strings held 3.2 MiB and allocated 14.7 MiB in the probe, which is why the body default is 64 KiB: one person's 8 places then hold 26 MiB, and at the connector's 256 KiB they would hold four times that.

**Database connections.** Each `postgres.Service` call is one gorm call on the shared pool, and a `Transaction` runs its callback on one connection (pkg/postgres/service.go:46-101). So a handler that makes its calls one after another, and inside a `Transaction` uses only the `tx` it is given, uses one connection at a time. For such handlers an instance opens at most 48 + the connector's 32 running calls (pkg/mcp/limits.go:9) = 80, under Postgres's stock 100 (the trips design's probe R1). Nothing enforces that shape: an app whose handlers run calls in parallel lowers `limit_in_flight`.

**What breaks first.**

- The CPU. A refusal at about 0.11 ms means some 900 refused requests a second use all of 0.1 CPU. Nothing inside the process prevents that; the host's network does or does not.
- Places, from several addresses. Three addresses at 16 places each fill the 48, and others get `503` until those requests end, at 10 s (app/app.go:28) when handlers heed the cut. An attacker with many addresses is the first non-goal.
- Places, when handlers hang. A handler waiting on a database that never answers keeps its place, by goal 3. See "Failure and rollback".

## Infrastructure and dependencies

**Config keys** (`NewLimits` and `Limits`, in pkg/http/limits.go, new)
- Is: `func NewLimits(config map[string]interface{}) Limits`. `Limits` is a struct with one field for each key in the table: a string for the header, an `int` in the key's own unit for every other.
- Inputs: the app's config map. A key that is absent or `""` gives the default. The header key is text; every other is a whole number, as a YAML integer or as text, since an `env:` field must be a string (app/config.go:42-45). An app that wants another value declares the field in its config struct like any other key, with an `env:` tag if the host sets it. None is a secret.
- Does: (1) reads each key, or takes its default; (2) checks each number against its range; (3) checks that `limit_address_in_flight` is below `limit_in_flight`, so one address can never hold every place; (4) returns the `Limits`. `NewApp` calls it once, before any service is built, and every element above takes its figures from the result.
- Fails: a value that is not a whole number in its range panics at startup with `<key> must be a whole number from <min> to <max>`; step 3 panics with `limit_address_in_flight must be below limit_in_flight`. Neither is retried: the app does not start.
- Bounds: the table's ranges, whose ends are explained under it.
- Applies: every app, with or without a config struct.
- Tests: C1, P1, and the tests of the element that uses the key.
- Sources: the map holds each field under its `config:` tag (app/config.go:31-58), and is empty for an app with no config struct (app/app.go:61-64).

| Key | Default | Range | Working |
|---|---|---|---|
| `limit_client_ip_header` | `""` | text | The header the host's proxy sets with the caller's address; trusted only when named (**Address limit**). |
| `limit_connections` | 256 | 1 to 65,536 | 48 + 40 places, the rest for idle and arriving connections; its memory is in "Scaling". |
| `limit_header_bytes` | 16,384 | 1,024 to 1,048,576 | The 8,192-byte token cap (pkg/auth/middleware.go:13), the 4 KiB flow cookie and 2 KiB of browser headers are 14,336. |
| `limit_header_seconds` | 5 | 1 to 15 | Headers are one or a few packets; 15 is the read timeout, which ends them anyway. |
| `limit_idle_seconds` | 120 | 1 to 3,600 | Must outlast the proxy's own idle time, or the proxy reuses a connection the app has closed and the caller sees `502`. People on the host's forum say it recommends 120 s (https://community.render.com/t/some-percentage-of-requests-are-returning-502/281, search summary). Today it is 15, the read timeout (server.go:3636-3641). |
| `limit_body_bytes` | 65,536 | 1 to 67,108,864 | The page form's cap (app/router.go:527), and "Scaling", Memory. thetraveler's largest body is under 3 KB (the trips design, "Every `/v1` operation"). |
| `limit_response_bytes` | 1,048,576 | 1 to 67,108,864 | A rendered page's cap (pkg/http/page.go:15). |
| `limit_in_flight` | 48 | 2 to 65,536 | What "Scaling", Database connections, leaves once 20 connections are kept for a migration and a console. If a deploy overlaps two instances, or the plan allows fewer connections, the hosting design lowers it. |
| `limit_address_in_flight` | 16 | 1 to 65,535 | A third of 48, so one machine with both an IPv4 and an IPv6 address leaves a third; and half of the app-sessions design's 32 lookups. |
| `limit_address_rate` | 20 a second | 1 to 1,000,000 | Twice thetraveler's 10 people behind one address. |
| `limit_address_burst` | 100 | 1 to 1,000,000 | A first page load of up to 100 files at once in number; 5 s of the rate. |
| `limit_subject_in_flight` | 8 | 1 to 65,536 | The connector's figure for one person (pkg/mcp/limits.go:10). |
| `limit_subject_rate` | 10 a second | 1 to 1,000,000 | Half the address rate, so two people behind one address each have theirs. |
| `limit_subject_burst` | 40 | 1 to 1,000,000 | 4 s of the rate; a page's reads and a retry. |
| `limit_shutdown_seconds` | 20 | 1 to 300 | 5 s of headers and the 15 s write timeout, under the host's 30 (Host). |

The ranges are chosen here. A low end is the least that still serves a request: 1 for most, 2 for `limit_in_flight` because one address must stay below it, and 1,024 header bytes, room for a request line and a few short headers. A high end only catches a mistyped value; "Scaling" is worked for the defaults, and an app that raises a key works its own sum.

- 65,536 connections or places is 256 times the connection default; 65,535 is one below it, for the rule in step 3.
- 1,048,576 header bytes is net/http's own default (server.go:931), so a key can restore it and not exceed it.
- 67,108,864 body or answer bytes is 64 times the answer default, for an app on a larger host.
- 15 s of headers is the read timeout; 3,600 s idle is one hour, 30 times the default; 300 s of shutdown is ten times the host's 30 (Host).
- 1,000,000 a second or in a burst is over 100 times the 8,850 refusals a second that 113 µs each ("Scaling", Cost) allows one whole CPU, so it turns that limit off.

Fixed, not keys, since none depends on what an app does:

| Constant | Value | Working |
|---|---|---|
| Socket buffer, each way | 64 KiB | The largest power of two that fits. The kernel's 64 MiB in "Scaling", Memory, would be 128 MiB at 128 KiB, and with the 400 MiB that is 528 of the host's 512. |
| Body grace | 500 ms | At the default address rate it holds 20 × 0.5 = 10 connections, 4% of 256, where **Body grace**, Bounds, has 300 without it. It leaves a body already on its way half a second to arrive, so its sender reads the answer. |
| Buckets | 4,096 | With 100 addresses at once, ten times the 10 people of "Scaling", Load, one of them shares a bucket with another with a chance of 99 in 4,096, 2.4%. Their memory is in **Limiter**, Bounds. |
| Exchanges a caller | 15 | **Exchange share**, Bounds. |

**Libraries.** `golang.org/x/net` v0.57.0, for `netutil`, moves from indirect to direct (go.mod:129). No other.

**Host.** One Render free web service (delegated). What the design relies on it for, each a search summary:

- It ends TLS and forwards requests to the app; the app sees the proxy's address (https://render.com/articles/how-render-handles-ddos-attacks).
- It sends `SIGTERM`, then kills the process 30 s later unless `maxShutdownDelaySeconds` says otherwise (https://docs.render.com/deploys). Whether a free service gets the same is not verified.
- It restarts an instance whose health check fails for 60 s (https://render.com/docs/health-checks), which is why `GET /health` is never limited.
- It sends the caller's address in `CF-Connecting-IP` as well as in `X-Forwarded-For` (https://render.com/articles/how-to-proxy-analytics-through-your-own-domain, one test, not a promise). It passes on an `X-Forwarded-For` the caller sent and adds to it (https://feedback.render.com/features/p/send-the-correct-xforwardedfor), so that header's last entry may be a proxy's. thetraveler therefore names `CF-Connecting-IP`. That a caller cannot forge it there is not verified: V1 verifies it before the first public deploy.

It is relied on for nothing else: not for filtering floods, not for buffering slow requests.

**Cost.** $0: no service, no store, no paid resource.

## Security

- Callers: anyone may reach every limit; none needs or reads a credential except the subject limit, which reads the verified identity.
- A forged address. A header is read only when the app names it, and only its last value counts, so text a caller puts in front changes nothing (A5). If the host passed a caller's own `CF-Connecting-IP` through, each request could claim a new address and the address limit would be gone; the server-wide, subject and memory limits would still hold. V1 is the check.
- No header named behind a proxy: every caller shares one allowance. That is safe and too tight, and the Warn line says so.
- Without a proxy in front, one client can hold all 256 connections by opening them slowly. The process survives (F1); others wait. An app exposed that way is not protected from it.
- An IPv6 holder with more than one /64 counts as several addresses, as a non-goal.
- Shared addresses: people behind one address share its 16 places and 20 requests a second. A person inside can use them up for the rest.
- Personal data: addresses are hashed into buckets, held in memory for the request, and in the exchange window for up to 60 s; they are never stored, logged or sent. Subjects are treated the same.
- Secrets: none.

## Failure and rollback

| Failure | What happens |
|---|---|
| Postgres hangs | Its requests get `504` at 10 s, and their handlers keep their places until the connection breaks, since `postgres.Service` takes no context (pkg/postgres/service.go:15-26). Once 48 hang, other routes get `503` `server busy`; `/health` still answers. Without the limit they would pile up until memory ran out. |
| A handler panics | Its place is given back (A2). |
| A limit is too tight for an honest app | Set its key on the host and restart; no code. |
| The clock steps back | None: elapsed time between two `time.Now` readings uses the monotonic clock (https://raw.githubusercontent.com/golang/go/go1.25.0/src/time/time.go, :10-20, read 2026-12-26). |
| The host kills the process without `SIGTERM`, or it runs out of memory | Requests in flight are lost, as today. |
| A bad release | Revert the PR, or pin the commit before it. There is no data to undo, and an older version ignores the keys, since the config map takes any key (app/config.go:31-58). |

## How we'll know it works

Committed Go tests, run by CI with `-race`. Tests on a real listener use small limits set by config; A4 and E1 pass times in, so none sleeps for them. The evidence is the CI run and F1's logged figures.

- C1: each key absent, `""`, `"32"` and `32` gives its default or 32; `"x"`, `1.5`, and one below and above the range panic with the key's name; an address limit equal to the server's panics.
- P1: an app with no key gets every default in the table on its server and limiters; the existing suites pass with no edit but `start`'s new argument.
- H1: headers of 16,000 bytes are served; of 21,000 get `431` and a closed connection.
- H2: with a 1 s header time, half a header block is closed within 2 s, and a whole request sent beside it is answered.
- H3: with a 1 s idle time, a second request 500 ms after the first is answered on the same connection, which is then closed between 0.5 s and 2 s after that answer.
- N1: with 2 connections allowed and both held, a third gets no answer until one closes; a stop while it waits still returns.
- N2 (Linux): an accepted connection's send and receive buffers are 128 KiB.
- N3: a `POST` refused `429`, a `GET /health` and a preflight, each with a declared body that never comes, are answered and closed within 2 s; a connection whose body did arrive serves a second request 1 s later.
- N4: a listener whose `Accept` returns a TCP connection already closed, so that both buffer calls fail: `LimitListener`'s `Accept` returns that connection and no error.
- N5: a request with a body through `BodyGrace` into a test recorder, whose `SetReadDeadline` fails, gets the handler's answer unchanged; a websocket whose handshake declared no body still reads a message 1 s after its handler returned, and one whose handshake declared a body does not.
- B1: through `Bind` and `ParseBody`, a body at the limit decodes; one byte more is `413`, declared or chunked; a 200 KiB connector call and a 64 KiB page form still pass.
- B2: an answer at the limit arrives whole with its headers; one byte more is the `500`, none of the handler's headers, and one `response too large` line.
- B3: a websocket message at the limit is read; one byte more closes the socket.
- A1: with 2 places an address, two blocked requests and a third: the `429` problem of "API contract", with its `code`, `detail` and `Retry-After: 1`; another address is served.
- A2: a request cut at the budget, one whose client hung up, and one whose handler panicked: the first two count until the handler returns and not after; the third is given back at once.
- A3: with every place held, another address gets `503` `server busy`; `GET /health` and a connector call are served.
- A4: burst 3, rate 1: the fourth call at the same instant is refused, refusals spend nothing, and one call is admitted 1 s later.
- A5: the key, as a table: header unnamed and sent; named and absent; a forged value before the real one, in one line and in two; text that is no address; two addresses in one /64 and in two; an IPv4-mapped address.
- A6: a refused request reaches neither the auth layer nor the handler.
- A7: a page, the web callback, a websocket and an unknown path each count against their address.
- A8: `NewApp` with `ENV=PRODUCTION` and no header named writes the Warn line once; with a header named, or outside production, not at all.
- S1: one subject from two addresses is refused at its limit while another subject is served; its connector calls do not count; an app without sign-in has no subject limit.
- E1: one caller's 16th exchange in 60 s is refused and another caller's is not; the 61st of all callers still is.
- D1: a request in flight when the stop begins is answered, a new connection is refused, and `Run` returns.
- D2: a handler that outlasts a 1 s shutdown limit does not hold `Run` past it, and the Warn line is written.
- D3: `Run` in the test process, sent `SIGTERM`, returns.
- D4: `Run` on a port in use logs `server stopped`.
- D5: a child process holding a request is sent `SIGTERM` and, once it has logged `stopping server`, a second one: it is gone within 1 s, with the request unanswered and the shutdown time not run out.
- F1: with the defaults, 256 connections each hold 20,401 bytes of short, unfinished header lines; live heap grows by at most 100 MiB (71.3 in the probe, the higher of two runs; the other gave 70.3), and `/health` answers once they time out.

One live check, before thetraveler's first public deploy, run by the session that makes the deploy and recorded on its deploy issue:

- V1: from one machine, 200 requests, 50 at a time, each with a different forged `CF-Connecting-IP` and `X-Forwarded-For` to the deployed app: `429`s appear. While they run, a request from a second network is served. If no `429` appears, the header is forgeable: the app does not go public until another header passes.

## Approaches

1. **Limits in the framework, in memory, on by default** (picked). One listener, one server and one chain cover every route of every app, which is what the ruling asks. Costs about 300 lines and three layers more on every request.
2. A proxy such as nginx in the same container. Mature limits, but a second process (delegated: none), configuration in every app, no knowledge of the signed-in person, and `429` pages that are not problem+json.
3. The host's edge alone. No code, but its documentation promises no per-app limit that this session could read, and it cannot hold a place until a handler returns.

## Delivery

- §1, one PR here: everything above, with its tests and the CLAUDE.md and BEST_PRACTICES.md text. It depends on no other design. Whichever of this and the app-sessions build merges second resolves `Handler()` to the chain order in "Fit with existing features" and `start`'s new argument.

Consumers to bump: thetraveler, whose bump sets its own figures and the header, carries the trips design's L1 and L2, and comes before its first public deploy. recruiter needs nothing until its next bump.

## Decisions

- This is its own design, and thetraveler does not go public before it merges **(owner)**, ruling Q8.
- The `X-Request-Id` rule applies in every app **(owner)**, ruling Q9; it already does.
- Safe defaults, each changeable by config; no new infrastructure; one instance, in memory **(designer's call)**, delegated 2026-12-25. Why: no app then goes public unprotected because a line was forgotten, and nothing here costs money. Over: limits each app opts into, which changes no existing app. Accepts: a restart clears the counts, and two instances would each allow the full figures.
- A place is held until the handler returns **(designer's call)**, delegated 2026-12-25 (the app-sessions design's SCL-9). Why: a handler outlives its `504` (pkg/http/middleware.go:187-189), so a count released at the cut lets one caller that sends and hangs up hold every session lookup. Over: releasing at the answer, which recovers sooner when handlers hang. Accepts: hung handlers use up places ("Failure and rollback").
- One signed-in person is held to a limit of their own on the app's routes **(designer's call)**, delegated 2026-12-25 (the trips design's SEC-2). Why: one account calling from several addresses would otherwise take every place. Over: a limiter in each app, which waits on no design but is built again for each. Accepts: a second limiter on every signed-in request.
- The first limit is keyed on the address, ahead of sign-in **(designer's call)**. Why: a flood without a token must be refused before a session lookup reaches Postgres, and nothing else tells such callers apart. Over: the subject alone, which is fairer to people sharing an address but bounds no anonymous caller. Accepts: people behind one address share its allowance.
- The address header is named by config, with no default **(designer's call)**. Why: a default of `CF-Connecting-IP` would let anyone forge an address wherever no such proxy stands in front. Over: reading that header whenever it is present, which needs no setting on Render. Accepts: one more value an app behind a proxy must set, and a Warn until it does.
- A fixed table of 4,096 hashed buckets **(designer's call)**. Why: its memory cannot grow and it needs no sweep. Over: a map with one entry an address, which never mixes two callers but needs a cap, a sweep and an answer for when it is full. Accepts: two callers share an allowance with a chance of 1 in 4,096.
- Over the limit is refused at once, not queued **(designer's call)**. Why: a waiting request holds a connection and memory, which is what a flood wants. Over: a short wait for a place, which would smooth a page that asks for more than 16 files at once. Accepts: such a page gets `429`s; the client design keeps its first load to 16 files at a time or raises the key.
- At the connection cap the server stops accepting **(designer's call)**. Why: it costs nothing per waiting client and needs no code of ours. Over: closing the longest-idle connection to make room, which helps an app with no proxy in front, though a client that sends headers slowly defeats it too. Accepts: with no proxy, one client can keep others waiting ("Security").
- The connector's requests are outside the address and subject limits **(designer's call)**. Why: its callers share Claude's addresses, so an address limit would make them one caller, and it already has places per person. Over: counting them, which makes `limit_in_flight` the one figure for the whole server. Accepts: a refused connector call costs a token check, and total places are 48 + 40.
- One address gets 15 of the 60 sign-in exchanges a minute **(designer's call)**. Why: without it one caller at one request a second stops every sign-in, which the app-sessions design does not accept for a deploy in use ("Security", Anonymous cost). Over: a lower address rate, which would have to be under one request a second. Accepts: four addresses can still do it.
- A body limit of 64 KiB, below the connector's **(designer's call)**. Why: a decoded body is far larger than its bytes ("Scaling", Memory), and `Bind` has none of the connector's checks on shape (pkg/mcp/handler.go:27-28). Over: 256 KiB everywhere, one figure for the framework. Accepts: an app with larger bodies raises it for all its routes, since there is no limit per route.
- An answer over the limit is a `500` **(designer's call)**. Why: only the app decides how much it returns, so it is the app's fault and must be seen. Over: sending it unbuffered, which lets a timeout meet a half-written body, what the buffer exists to stop (pkg/http/middleware.go:152-153). Accepts: an app with a larger answer finds out from the error line.
- `Shutdown` with no hook for an app's own goroutines **(designer's call)**. Why: the host can end the process without warning, so work must survive that in any case. Over: a `Stop(ctx)` that services may implement, which saves a job some repeated work. Accepts: a deploy repeats the step a job was in.
- Pool limits and a call deadline for `pkg/postgres` are declined **(designer's call)**. Why: the in-flight limits already bound the connections a flood can open ("Scaling", Database connections), and no caller can make Postgres hang; a deadline needs a context through every method of `postgres.Service`, which is that package's design and would hold up this one. Over: setting them here, as the app-sessions design lists under what its deploy waits for. Accepts: `database/sql` still opens and closes connections past its 2 idle ones (https://raw.githubusercontent.com/golang/go/go1.25.0/src/database/sql/sql.go, :960, read 2026-12-26; `pkg/postgres` sets no other figure, pkg/postgres/service.go:123-140), and a hung Postgres fills the places until its connections break. The app-sessions design's deploy check L2 asks only for the per-caller limits, which are here; its list needs the coordinator's word that these two do not hold the deploy.

## Left to the builder

- Whether pkg/http/limits.go is one file or several, and the unexported names in it.
- How `Buffered` finds the place in the context.
- How tests swap the 500 ms, and whether D3 runs `Run` in the test process or in a child.

## Design review

Panel: GOAL, BLD, QLT, SCL, INF, SEC, FUN. Why: the full panel; no screen is added or changed, so `magic-carpet` and `bluebird` do not join.
