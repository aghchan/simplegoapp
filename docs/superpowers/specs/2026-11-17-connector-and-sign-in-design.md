# Claude connector, hosted sign-in and deploy readiness — Design

- Size: full
- Status: approved 2026-12-15
- From: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

## What we're building

Three additions to the framework module. They serve a developer (the
owner, or a Claude session) building an app on simplegoapp, and through
them the person who adds that app to Claude as a custom connector. The
first app is thetraveler (`aghchan/thetraveler`).

1. **Deploy readiness.** An app takes its listen address and its secrets
   from environment variables, and in production it connects to Postgres
   only over TLS. This repo's committed secrets leave `config.yml`.
2. **Sign-in (`pkg/auth`).** An app registers one service, and every route
   then requires a bearer token issued by a hosted sign-in service (WorkOS
   AuthKit), except `/health` and the sign-in discovery paths. Handlers read
   the signed-in caller from the request context.
3. **Connector (`pkg/mcp`, `app.MCP`).** An app declares tools in `main.go`
   and the framework serves them to Claude as a remote MCP server. An app
   that declares tools without sign-in does not start.

This repo's app serves no tools. A tool set defined in the tests proves the
pattern end to end (owner).

## Why

**Problem.** thetraveler's first slice is planning through Claude (owner).
Claude searches with the owner's Expedia and Booking.com connectors and
writes the pick into the trip through a thetraveler connector. Expedia has
paused new API applications, so the app cannot search by itself. Claude
accepts a connector that reads or writes one person's data only over a
public HTTPS URL with OAuth sign-in
(https://claude.com/docs/connectors/building/authentication). When this
design began, the framework had none of the three (main at 03de316):

- No MCP endpoint.
- No sign-in. `SetAuthMiddleware` (pkg/http/middleware.go:210) is an empty
  hook, and nothing verifies a token.
- No way to run on a public host. `main.go:62-63` hardcodes `localhost` and
  `8080`, and config comes from YAML only (app/app.go:44-56). The Postgres
  DSN has no TLS setting (pkg/postgres/service.go:124-131). The Base to
  Base design already lists these as prerequisites
  (docs/superpowers/specs/2026-10-20-base-to-base-design.md §13). This
  design makes an app deployable, but opening it to the public also
  waits on the `pkg/http` server-limits design, which now also covers
  `pkg/logger`'s sink (Non-goals, "Server-wide limits").

§1 and §2 have since merged (Delivery); the connector, §3, is what is
left.

**Why now.** thetraveler cannot start without them. Building them in the
project would fork the framework into it, which the API standard rejects
(docs/superpowers/specs/2026-07-14-api-standard-design.md §1).

**Success.** This design is proven by tests written against the documented
requirements below. The first real connection from Claude is part of
thetraveler's acceptance, which deploys anyway (owner).

What this design alone does not deliver: an app that is safe to open to
the public. Deploy readiness (goal 7, D1–D5) is necessary for a public
host, not sufficient. Until the `pkg/http` server-limits design merges,
no app built on this design is opened to the public (Non-goals,
"Server-wide limits"; owner ruling Q8 of 2026-12-13). That design now
also covers `pkg/logger`'s sink, whose write can block every route and
whose total volume is unsized (designer's call, extending the owner's Q8
ruling; Decisions).

| Documented requirement | Source | Tests |
|---|---|---|
| An unauthenticated call gets `401` with `WWW-Authenticate: Bearer resource_metadata="…"` | Claude's connector authentication guide | A2 |
| The metadata `resource` equals the connector URL exactly; the first `authorization_servers` entry is the issuer | same | A11 |
| A token is read from the header, never the query string | same; MCP authorization spec | A10 |
| The token's `aud` matches the connector URL; agent tokens are refused | WorkOS AuthKit MCP guide | A7, A9 |
| `tools/list` and `tools/call` over Streamable HTTP | MCP 2025-11-25 transports | M1, M2, M12 |
| Tools carry annotations | Claude's connector guide | M1 |
| Input validation errors are tool execution errors; an unknown tool is a protocol error | MCP 2025-11-25 tools, "Error Handling" | M3, M6 |
| An app reads its listen address from `HOST` and `PORT` | Base to Base design §13 | D1, D5 |
| Secrets come from the host's environment, not a committed file | Base to Base design §13 | D2, D4 |
| In production, Postgres is reached over TLS with a real user and password | Base to Base design §13; owner | D3 |

## Goals, non-goals, anti-goals

**Goals**

1. `pkg/auth` verifies a bearer token's signature, issuer, audience, expiry
   and subject, and puts the caller in the request context. Done: A1, A3–A10,
   A13, A17.
2. Default deny. Once `auth.NewService` is registered, every path needs a
   valid token except `/health` and the two metadata paths. Done: A2, A11,
   A12, A14, A16, A18.
3. Claude can find the sign-in server from a `401`. Done: A2, A11.
4. Sign-in degrades safely. Held keys keep verifying while the key set is
   unreachable. With no key held, protected paths answer `503` and recover
   once a fetch succeeds. At most one key fetch starts every 10 s per
   instance (owner), and a request that arrives while a fetch runs waits
   for it, up to 5 s (owner). Done: K1–K10, G1.
5. `pkg/mcp` serves tools declared in `main.go`, with injected services,
   validated input, annotations, bounded size, a per-caller share of the
   running calls and of the requests in progress, and masked errors. Done:
   M1–M13, M15–M24, R1, T4, T5.
6. A connector never runs without sign-in (owner). Done: M14.
7. Deploy readiness, with TLS to Postgres required in production (owner).
   Done: D1–D5.
8. Apps that use none of it are unchanged, with four exceptions, all
   four ruled by the owner:
   - an environment variable already set for an `env:`-tagged field now
     wins over YAML
   - an app that constructs `postgres.Service` in production must set
     `postgres_sslmode` to a TLS mode, and a non-empty user and password
   - a Postgres user or password stored percent-encoded in config must now
     be stored raw, since `dsn` escapes it
   - every app, with or without sign-in or a connector, replaces a
     client's `X-Request-Id` that is not 1 to 64 bytes of `[A-Za-z0-9._-]`
     with 16 random hex digits, in the response header, the context and
     the log lines (Fit, the `pkghttp.RequestID` row) **(owner)**

   Done: C1, A15, D3, L1, T1 and T3's `TimeoutMW` case. The first three
   exceptions shipped in §1. The fourth is
   not on main: `RequestID` still keeps any client id
   (pkg/http/middleware.go:34-46 at 396643b), so it ships in §3's PR,
   with L1's `X-Request-Id` cases. `TimeoutMW`'s body moves into
   `pkghttp.Buffered` in §3 with no change in what `TimeoutMW` does: it
   passes no logger, so a panic before its cut is still raised again and
   one after it still dropped, as today (Fit, the `pkghttp.TimeoutMW`
   row; T1, T3).
9. No token, header, tool argument or tool result reaches a framework log
   line or error body, except that a schema refusal's message, the
   validator's, may quote the caller's own argument back to that caller
   in the result **(owner)**. A tool panic is logged under its own
   message, `tool panic`, never `tool call` **(designer's call)**.
   Done: L1, L2, T2, T3, M5, M17, M19.
10. The connector's own share of memory is bounded (Scaling, "Memory";
    owner, scope included). Requests in
    progress hold at most 40 times the heaviest request shape B2 measures
    over the app's own tools, through `mcptest.RequestHeap` and the
    bodies `mcptest.Heaviest` builds (API contract, "Go surface"), live,
    at any request rate and from any
    number of signed-in callers, and twice that, plus the baseline B2
    measures in the same run, stays inside a `GOMEMLIMIT` of 400 MiB on a
    host of at least 512 MiB. For the framework's own B2 shapes, whose
    `In` decodes to about 8 bytes for each JSON value, that is 3.82 MiB a
    request, 152.8 MiB live, a share of at most 305.6 MiB of the heap
    goal, and 318.4 MiB with the 12.8 MiB baseline. The share is what
    `pkg/mcp` holds for each place: the body it reads, its scan, its
    decodes and the answer it buffers. Request headers, open connections
    and the kernel's socket buffers are outside it, in the `pkg/http`
    server-limits design (Non-goals) **(owner)**.
    Done: M20–M23, D6 and H1–H3, with B2 as its reviewer-read gate: not
    a CI gate, but a B2 figure over its bound blocks the PR. B2 passes
    with `PeakLive` at most 3.82 MiB, `GoalPeak` at most 305.6 MiB plus
    `Baseline`, and `Heap.Bound()` (2 × 40 × `PeakLive` + `Baseline`) at
    most 400 MiB. 40 × `PeakLive`, at most 152.8 MiB when
    the first holds, is the product the first implies, not a
    comparison of its own; `OSPeak` and the resident set are
    evidence.
11. A connector that cannot serve a tool as declared stops startup: every
    mistake in "Registration mistakes", the `In` shape checks included,
    is a startup panic with a message naming the offending value. The
    shape checks (owner; the fifth, sixth and seventh are designer's calls
    extending that ruling) are there because jsonschema-go and
    encoding/json read those `In` shapes differently, so a tool would
    accept arguments it then drops or cannot decode, not because a
    thetraveler field needs them. Done: M14.

**Non-goals**

- An authorization server of our own: login pages, token issuing, client
  registration. The owner chose a hosted service.
- Sign-in for the Expo app (web and iOS). It belongs to part 2 of the
  standard. `pkg/auth` takes one issuer now; a second is new config keys.
- Gating who may sign up. Sign-up is open (owner). Users, roles, sharing
  and invitations belong to each app, keyed on the caller's subject.
- Public paths an app declares. None is needed yet (owner); a design adds
  them when an app needs one.
- The first real connection from Claude (owner). It needs a deployed app
  and a WorkOS account, so it is thetraveler's acceptance.
- Hosting: the host, the database and the deploy pipeline. Part 3, Base to
  Base M4 and thetraveler's design.
- MCP resources, prompts, sampling, server-to-client requests, streaming
  responses and sessions. Tools over request and response cover the need.
- Rate limiting per caller. The framework has none on any route today.
  `pkg/mcp` bounds running tool calls and each caller's share of them (see
  "Scaling"), but not how often a caller calls.
- A tool set served by this repo's app (owner).
- New lens rules for connectors. They wait for a second design that needs
  them.
- Server-wide limits **(owner)**: the size of request
  headers and the time to send them (`Run` sets no `MaxHeaderBytes` and
  no `ReadHeaderTimeout`, app/app.go:115-120), the number of
  open connections, the bytes the kernel holds in their send buffers,
  and `TimeoutMW`'s buffer and websocket bypass on routes other than the
  connector, where a client that does not read holds its answer for up
  to the 15 s write timeout and an `Upgrade: websocket` header lifts the
  10 s cut (pkg/http/middleware.go:157-160, 177). Each serves every
  route and is met before any token or place is checked. They go to the
  `pkg/http` server-limits design, which must merge before any
  app built on this design is opened to the public; thetraveler's part
  3 deploy waits on it. Until it merges, about 34 connections that each
  send 1 MiB of short header lines exhaust a 512 MiB host, whatever this
  design does (Scaling, "What breaks first"). The connector is served
  outside `TimeoutMW` ("The cut and the answer").

  `pkg/logger`'s sink joins that design's scope (designer's call,
  extending the owner's Q8 ruling): its limits are server-wide too,
  since every route writes its `request` line through it
  (`RequestLogger`, pkg/http/middleware.go:99-116). Today a blocked
  stderr parks every request on every route with no bound, zap's
  sampler drops lines with no mark, and the log volume is sized against
  no host (Scaling, "What breaks first"; Security, "Logs and errors";
  Infrastructure, "Log destination"). This design states the questions
  it hands on and designs none of them:
  - a log write bounded in size or by a deadline, which drops the line
    and counts the drop instead of blocking the request;
  - a mark when the sampler drops lines, such as a zap `SamplerHook`
    that counts drops per message and logs the count;
  - the logged request line's length: `RequestLogger` logs the
    caller's path, up to about 1 MiB (Infrastructure, "Log
    destination");
  - the log volume against the chosen host's ingest limits and price.
  Until it merges, this design accepts each of them as it stands today
  (Decisions).

**Anti-goals**

- A request reaching a handler without a verified caller, once sign-in is
  registered or a connector exists, because a line was forgotten.
- A token issued for another app being accepted.
- A token, an `Authorization` header, a tool argument or a tool result in
  a framework log line or error body, except the caller's own argument
  quoted back to that caller in a schema refusal's result (goal 9),
  never in a log line or to anyone else.
- A panic raised by a tool's handler, the decode of its arguments or
  the marshal of its `Out` stopping the process.
- An existing consumer breaking on upgrade, beyond the exceptions in
  goal 8: all four accepted by the owner, `X-Request-Id` among
  them.
- App code importing the MCP SDK or the JWT libraries directly
  (docs/BEST_PRACTICES.md §6).
- A paid resource appearing without the owner opting in.

The first anti-goal is narrowed to apps that use sign-in or a connector.
Requiring every app to declare "no sign-in" would change every existing
app, which goal 8 rules out. An app with no sign-in and no connector logs
`auth: not registered, every route is public` at startup, as A15 checks.

## Fit with existing features

Code citations in this design are to main at 396643b, unless they name
another commit. §1 (b3b4b7a) and §2 (3eeac61) are on main, untagged on
origin (Delivery), and so
is web pages §1 (PR #36), which changed `pkg/http`: `GetBytes` now shares
`noRedirect` and `readBounded` with the new `PostBytes`, and `ErrTooLarge`
is exported (pkg/http/http.go:32-56, 150-201). `pkg/mcp` is cited at
4961b6d, §3's branch. The design began at d073c59, on 00d98d9.

**Not duplicates.** `pkg/gmail/authorize.go` obtains Google tokens for
this app's outbound calls; `pkg/auth` verifies tokens presented to this
app. `SetAuthMiddleware` (pkg/http/middleware.go:210) is the existing seam.
An app uses it or `pkg/auth`, never both (below).

**Changed by §3, the work left**

| Thing | Today, on main | What §3 changes | What existing callers see |
|---|---|---|---|
| `app.NewApp` (app/app.go:35-88) | It resolves the services (:54), looks up `postgres.Service` (:59-62), looks up `auth.Service` optionally and panics when a `SetAuthMiddleware` hook is also set (:64-72), calls `newRouter` (:74), and stores `mount(router, signIn)` in `App.inner` (:81). | Signature unchanged. 1) Its first step calls `router.go`'s `takeMCP(routes []interface{}) (*mcpRoute, []interface{})`, before `resolve` and `newRouter`. `takeMCP` takes the `app.MCP` entry out of the routes slice, and `NewApp` passes the rest to `newRouter` unchanged. 2) Before `mount`, it calls `router.go`'s `mountConnector`, which adds the connector to the router `newRouter` returns and returns its route, and stores `connectorMatch(router, route)` in a new field, `App.isConnector`, nil without an entry (the `Handler()` row). | No change without the new entry. |
| `Handler()`'s `TimeoutMW` slot (app/app.go:109) | `pkghttp.TimeoutMW(10*time.Second)` on every request. | With an `app.MCP` entry, the slot holds `skipConnector(this.isConnector, pkghttp.TimeoutMW(10*time.Second))`. `skipConnector` is an unexported function in `app/app.go` returning a `pkghttp.Middleware` that sends a request for which `isConnector` is true straight to the next handler, and every other request through `TimeoutMW` as today. `isConnector` comes from `router.go`'s `connectorMatch(router *mux.Router, route *mux.Route) func(*http.Request) bool`: true when `route.Match` matches the request and `router.Match` picks that route first, so the requests that skip `TimeoutMW` are exactly those the router hands the connector, and an app route that shadows the connector path under a condition ("Registration mistakes") keeps `TimeoutMW`. `pkg/mcp` cuts and buffers the connector's requests with `pkghttp.Buffered`, `TimeoutMW`'s own code, inside its reader place (API contract, "The cut and the answer"). | No change without an `app.MCP` entry: the slot holds `pkghttp.TimeoutMW(10*time.Second)` as today (C1). `TimeoutMW` keeps its signature and behaviour (the `pkghttp.TimeoutMW` row). |
| `router.go` (app/router.go) | All parsing of the routes slice is here. `mount` (:183-215) builds the **Public-path dispatch** (:161-179); `methodNotAllowed` (:47-49) serves `newRouter` (:97) and the dispatch; `HealthController.GET` (:41-43) calls `health` (:45). | It gains the `app.MCP` entry kind, an unexported `mcpRoute` value, as `app.Spec`'s is a `specRoute` (:22-35); `takeMCP`, which takes the entry out of the slice and raises the second-entry panic; `mountConnector`, which mounts the connector with every other connector registration panic; and `connectorMatch`. `app/CLAUDE.md`'s "Router rules" (app/CLAUDE.md:27-45) list the third entry kind and say that the connector clash check sees only routes that a request carrying just the method and the path meets ("Registration mistakes"). | Unchanged for `app.Spec` and path pairs. `router_test.go` calls `newRouter` as before. |
| `injectFields` (app/router.go:51-83) | An unexported field panics inside reflect, at `field.Set` (:81). | Before injecting a field, it panics with `field <Name> of <Type> is unexported; injected fields must be exported` when the field cannot be set. Tool sets use it too. | The panic now names the field. Existing messages are unchanged (router_test.go:47-57). |
| `pkghttp.RequestID` (pkg/http/middleware.go:34-46) | Keeps any client `X-Request-Id` as sent (:36-41), with no length limit, since `Run`'s server sets no `MaxHeaderBytes` (app/app.go:115-120), so a header can reach Go's default 1 MiB, and `RequestLogger` (middleware.go:115) logs it. §2 did not ship the rule below. | It keeps a client's `X-Request-Id` only when the value is 1 to 64 bytes, each one of `A-Z`, `a-z`, `0-9`, `.`, `_` and `-`. Any other value is treated as absent: it is replaced by 16 random hex digits, which the response header, the context and every log line then carry. `pkg/http/CLAUDE.md` gains the rule. | A client id outside that form, such as one over 64 bytes or holding `:` or a space, is replaced in the response header and the logs, in every app: goal 8's fourth exception **(owner)**. A UUID is kept. No code in this repo or recruiter sends an id of its own outside tests (Decisions). |
| `pkghttp.TimeoutMW` (pkg/http/middleware.go:151-183) | After its `Upgrade` check (:157-160), it runs the handler on a goroutine into a `bufferedWriter`; the goroutine sends `recover()` into a channel of one (:166-170); a panic that arrives first is raised again (:173-176), else the buffer is copied (:177) or `apierror.Timeout()` written at the deadline (:178-179). A panic after the `504` goes into the channel, which no one reads: it is dropped. | Its body after the `Upgrade` check moves into a new exported function, `Buffered(d time.Duration, log logger.Logger) Middleware`: a context with deadline `d`, the next handler run on a goroutine into a `bufferedWriter`, the buffered status, headers and body copied to the client, or `apierror.Timeout()` written when the deadline comes first. `TimeoutMW(d)` becomes its `Upgrade` check followed by `Buffered(d, nil)`. With nil, a panic on the goroutine is raised again on the caller's goroutine before the cut and dropped after it, as today. With a logger, every panic on the goroutine is logged and never raised (Security, "Logs and errors"): before the cut as `panic before timeout`, after which `Buffered` writes the `500` problem `Recover` writes (`apierror.Internal("internal server error")`, middleware.go:68); after the `504` as `panic after timeout`. Both lines carry `request_id`, `panic_type` (`%T`) and `stack`, one string of at most 32 frames, one a line, each `<function> <file>:<line>` (Security, "Logs and errors"), never the value. An `http.ErrAbortHandler` is raised again in both modes, as `Recover` expects (:57-59). The goroutine hands its panic over under one lock, so the lock alone decides which side of the cut a panic is on. An unexported package variable, `afterBuffered func(*http.Request)`, nil in production, is called as the last step of that goroutine with the request the handler got, after it has logged its panic, handed it over to be raised, or dropped it, so a test can wait for that point in its own run. Only `pkg/http`'s test `TestMain` writes it, once, before `m.Run()`; no test writes it (How we'll know it works, "Test setup"). A run pays one nil check. `pkg/mcp` calls `Buffered(callDeadline, log)` (API contract, "The cut and the answer"). | None: `TimeoutMW`'s signature, its answers, its re-raise before the cut and its dropped late panic are as today (T1, T3, T4). |
| `pkg/http/apierror` | `Unavailable(detail)` (503, code `unavailable`) exists (apierror.go:32-34). | Gains `TooLarge(detail)` (413, code `payload_too_large`). | Additive. |
| `pkg/http/CLAUDE.md` | Documents `GetBytes` and `PostBytes` (:18-54) and says only websocket upgrades bypass the timeout (:59-60). | Gains `Buffered`, the `RequestID` rule, and, in the streaming line, that the connector skips `TimeoutMW` and runs `Buffered` inside its place. | Docs only. |

**On main, from §1 and §2.** Each row says what exists at 396643b and
what its callers saw on upgrade. §3 does not change them.

| Thing | What exists | What existing callers saw |
|---|---|---|
| `app` package logger | `NewApp` gets its logger from an unexported package variable, `newLogger = logger.NewService` (app/app.go:21) (owner). Only `app`'s own tests replace it. | No change: the same logger is built. |
| `App.Run` chain (app/app.go:97-128) | Built by `Handler()` (:97-112), which `Run` serves (:116). The auth slot (:110) holds `pkghttp.Auth()` when no `auth.Service` is registered, and the service's middleware when one is. Only one of them can be set (:67-69). The chain's inner end is `App.inner` (**`mount`**, "Applies"). | Same chain for today's apps. |
| `app` interface (app/app.go:15-18) | Has `Handler() http.Handler`, the chain `Run` serves. | Additive. Tests use it with `httptest`. |
| `auth.Service` (pkg/auth/service.go:33-45) | Has `PublicPaths() []string` (:42-44, 85-87; API contract). | An `auth.Service` fake gains the method. v0.5.0, which the release workflow cuts at 3eeac61 (Delivery, step 2), will be the first tag that holds the interface. |
| Config flattening (app/config.go:29-59) | For a field with an `env:` tag, `os.LookupEnv` is read first (:47). Set and not empty: its value replaces the YAML value in the struct and in the flat map. Otherwise: the YAML value is exported (:50). `env:` is for string fields only. A tagged field of another type panics with `config: <Section>.<Field> has an env tag but is not a string` (:43-45). The config file stays required (:16-19). | Changed only when a tagged variable was already set at startup: before, YAML overwrote it; now it wins (owner). `main.go:23` (`TWILIO_PHONE_NUMBER`) was this repo's one tag before §1. |
| `pkg/postgres` `connect` (pkg/postgres/service.go:115) | The DSN is built by an unexported function, `dsn(config map[string]interface{}) (string, error)` (pkg/postgres/dsn.go:19), which `connect` calls; `connect` panics with its error before opening anything. `dsn` escapes the user and password with `url.UserPassword` (owner), so a credential containing `@`, `/`, `:`, `?` or `#` round-trips, and a DSN whose credentials need no escaping is byte-identical to the one before §1. When the connection fails, `connect` replaces the raw password, its escaped form and the whole DSN with `xxxxx` in the error's text before logging it, and in any panic text it raises (owner). An empty password skips the raw and escaped replacements, and the whole-DSN replacement always applies. A non-empty password is replaced wherever it appears, so a short development password such as `password` also hides that word in the error text (owner). `connect` opens the driver through an unexported variable, `open` (service.go:111), which tests replace. `dsn` reads `postgres_sslmode` with a checked type assertion. Absent or empty: the DSN is byte-identical to the one before §1. One of `disable`, `allow`, `prefer`, `require`, `verify-ca`, `verify-full`: the DSN ends `?sslmode=<value>`. Anything else: `postgres: postgres_sslmode must be one of disable, allow, prefer, require, verify-ca, verify-full`. With `ENV=PRODUCTION` (owner): anything but `require`, `verify-ca` or `verify-full` gives `postgres: in production postgres_sslmode must be require, verify-ca or verify-full`; an empty `postgres_user` gives `postgres: in production postgres_user must be set`, and likewise for `postgres_password`. | Outside production, no change unless a credential was stored percent-encoded, which must now be stored raw (owner). In production, an app must set a TLS mode, a user and a password (owner). |
| `pkg/http` | `HasAuthMiddleware() bool` (middleware.go:212-213) returns whether the hook is non-nil, so `SetAuthMiddleware(nil)` clears it (owner). `GetBytes(ctx context.Context, url string, maxBytes int64) (status int, body []byte, err error)` (http.go:179-201) sends through `noRedirectClient` (:33-39), which has the shared client's transport and its fixed 10 s timeout and refuses redirects through the `noRedirect` rule it shares with `PostBytes`: a `3xx` comes back as its status, with no error, and is not followed. It ends at `ctx`'s deadline or after the fixed 10 s, whichever is first, and reads through `readBounded` (:150-177), which fails with `ErrTooLarge` before reading when `Content-Length` passes `maxBytes` and stops reading once the body passes it. | Additive. `GET` and `POST` are unchanged and still follow redirects. |
| `main.go` | `host, port := app.ListenAddr("localhost", 8080)` (:62). The Postgres fields have `env:` tags `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_HOST`, `POSTGRES_PORT`, `POSTGRES_DATABASE`, and `SSLMode string` with `yaml:"sslmode"`, `config:"postgres_sslmode"` and `env:"POSTGRES_SSLMODE"` (:35-40). `Ticketmaster.APIKey` has `env:"TICKETMASTER_API_KEY"` (:26). No `app.MCP` entry. | Same address and config unless those variables are set. |
| `config.yml` | `ticketmaster.api_key` is empty (:8) (owner). `postgres.user` and `postgres.password` are empty (owner), and `postgres.sslmode` is `require` (:17-19). | Production reads them from the environment. A missing Postgres variable fails at connect instead of using a known password. Nothing in this repo calls Ticketmaster: `ticketmaster.Service` is resolved but no code uses it. |

`.basetobase/ci/local.yml` has `postgres.sslmode: disable` (:19). It must
track every key in `config.yml` (.basetobase/CLAUDE.md:14), and CI's
Postgres has no TLS. CI does not run with `ENV=PRODUCTION`, so `disable` is
allowed there. Its other keys match `config.yml`'s.

**Unchanged and relied on**

- `TimeoutMW` buffers every response and cuts a request at 10 s
  (app/app.go:109, pkg/http/middleware.go:162), on every route but the
  connector from §3 (the `Handler()` row). The connector answers with one
  JSON body, never a stream, which `pkg/mcp` buffers and cuts with
  `pkghttp.Buffered`, the same code (API contract, "The cut and the
  answer"). The SDK does not hand a tool
  the request's context: in stateless mode it runs the tool on a context
  that keeps the request's values but not its deadline or cancellation
  (internal/jsonrpc2/conn.go:231-234, 813-821; mcp/streamable.go:431).
  So `pkg/mcp` passes its own context, which carries its 10 s deadline,
  through the SDK as a context value, which the SDK keeps, and derives
  the tool handler's context from it, ending it also when the SDK's own
  context ends. The handler sees the 10 s deadline whatever the
  request's headers say.
- `CORS` answers a preflight before the auth slot (pkg/http/middleware.go:185),
  so preflights need no token.
- `RequestLogger` logs method, path, status, duration and request id only
  (pkg/http/middleware.go:99-119).
- `/health` (app/router.go:90) stays public.
- The sign-in middleware, the key set, the metadata document and
  `authtest` (`pkg/auth`, `pkg/auth/authtest`), as §2 shipped them.

**New**

- `pkg/mcp/`, `pkg/mcp/mcptest/`, `pkg/mcp/internal/measure/`,
  `pkg/mcp/internal/shape/` and `pkg/mcp/internal/wire/`, each with a
  `CLAUDE.md`. `mcptest` is test support, named and kept to tests as
  `pkg/auth/authtest` is (API contract, "Go surface"). `measure` is the
  repo's first `internal/` directory, and `shape` and `wire` its second
  and third. `shape` holds the one copy of the `In` rules startup and
  `mcptest.Heaviest` share, moved from `pkg/mcp/tool.go`, and `wire` the
  one request envelope that `pkg/mcp`'s tests and `mcptest` build bodies
  with.
- The test helpers: `pkg/mcp`'s `rpc` and `toolCall`
  (helpers_test.go:121-135 at 4961b6d) become calls of `wire`, so the
  envelope is written once. Its serving fixture, `newConnector` and
  `token` (helpers_test.go:83-98), stays in package `mcp`'s tests,
  which cannot import `mcptest`, since `mcptest` imports `pkg/mcp`;
  `RequestHeap`'s composition is `mcptest`'s own (API contract, "Go
  surface").
- The root `CLAUDE.md` gains a third golden flow, "New connector tool".
  `docs/BEST_PRACTICES.md` gains connector tools, and in §4 the rule
  that a host serving a connector has at least 512 MiB and sets
  `GOMEMLIMIT=400MiB`, which startup checks in production
  (Infrastructure, "Host memory"; D6), and that an app with a connector
  runs `mcptest.RequestHeap` over its own tools before it deploys (goal
  10). Sign-in, the ownership rule, the `env:` rule, `ENV=PRODUCTION`,
  and the TLS and raw-credential rules are there from §1 and §2
  (docs/BEST_PRACTICES.md:199-211, 269-310, 479-484).
- `app/tool/CLAUDE.md` (owner). Tool sets live in `app/tool/<name>/`, beside
  `app/controller/`. The guide's rules:
  - a tool set injects `domain/` services by field
  - it never imports `api/`, `pkg/http` or `apierror`
  - it checks argument lengths and ranges itself
  - it returns `mcp.Errorf` for a mistake in the caller's request, and a
    plain error for anything else
  - it checks that each record belongs to the caller (the ownership rule)

  The directory holds only this guide until an app adds a tool set;
  thetraveler adds the first.

**Consumers.** `aghchan/recruiter` at e1bd8d8 pins simplegoapp v0.3.1.
Checked in this session:

- Its `go.mod` says `go 1.25.0`.
- Its config struct has no `env:` tags (main.go:13-26).
- Nothing in it calls `SetAuthMiddleware`.
- Its deployed process is `cmd/agent` (Dockerfile), which never constructs
  `postgres.Service`; only its API server in `main.go` does.

Upgrading changes nothing it runs today. If its API server is ever run with
`ENV=PRODUCTION`, it must set `postgres_sslmode` (owner). Its binary gains
the seven modules listed under "Infrastructure and dependencies", because
`app` imports `pkg/auth` and `pkg/mcp` (owner).

## API contract

None to `api/v1/openapi.yml`. The connector endpoint and the metadata
document are out of contract, as `/health` and websockets are
(api/CLAUDE.md:21): their shape is fixed by the MCP specification and RFC
9728, not by this app's contract. Sources: MCP 2025-11-25 authorization,
https://modelcontextprotocol.io/specification/2025-11-25/basic/authorization,
and RFC 9728, https://datatracker.ietf.org/doc/rfc9728, as go-sdk v1.8.0
cites them (auth/authorization_code.go:464, auth/auth.go:96), read
2026-12-03. Neither site is reachable from this environment.

**Go surface**

```go
// package app
func ListenAddr(defaultHost string, defaultPort int) (string, int)
func MCP(path string, info mcp.Info, toolSets ...mcp.ToolSet) interface{}

// package auth
type Service interface {
    Verify(ctx context.Context, token string) (Identity, error)
    Middleware() pkghttp.Middleware
    ResourceMetadata() ResourceMetadata
    MetadataPaths() []string
    PublicPaths() []string
}
type Identity struct {
    Subject string // the token's sub
}
type ResourceMetadata struct {
    Resource             string   `json:"resource"`
    AuthorizationServers []string `json:"authorization_servers"`
    BearerMethods        []string `json:"bearer_methods_supported"`
}
func NewService(config map[string]interface{}, logger logger.Logger) Service
func FromContext(ctx context.Context) (Identity, bool)
var ErrInvalidToken, ErrUnavailable error

// package mcp
type Info struct{ Name, Version string }
type Spec struct {
    Name        string // ^[a-z][a-z0-9_]{0,63}$
    Title       string // required
    Description string // required
    ReadOnly    bool
    Destructive bool // only with ReadOnly false
    Idempotent  bool // only with ReadOnly false
}
type Tool struct{ /* unexported */ }
type ToolSet interface{ Tools() []Tool }
func NewTool[In, Out any](spec Spec, handler func(ctx context.Context, in In) (Out, error)) Tool
func Errorf(format string, args ...any) error
func NewHandler(logger logger.Logger, info Info, tools []Tool) http.Handler

// package mcptest (pkg/mcp/mcptest): test support, for _test.go files only
type Args struct {
    Tool string          // a tool's Spec.Name
    Rule string          // "values", "string" or "given": what built Body
    Path string          // for "values", the JSON path of the filled slice or map, e.g. a[0].s
    Body json.RawMessage // the tools/call arguments
}
type Heap struct {
    Worst    Args   // the request that held the most
    PeakLive uint64 // most heap one request held live, GOGC=1, /gc/heap/live:bytes
    GoalPeak uint64 // every place full: peak /gc/heap/goal:bytes
    OSPeak   uint64 // every place full: peak /memory/classes/total:bytes
    Baseline uint64 // /memory/classes/total:bytes before the first request
}
func Heaviest[In any](t testing.TB, tool string) []Args
func RequestHeap(t testing.TB, info mcp.Info, tools []mcp.Tool, args []Args) Heap
func (Heap) Bound() uint64 // 2 × 40 × PeakLive + Baseline, held to at most 400 MiB
```

- An **`app.Spec` mount** is the closure an app passes to the existing,
  unchanged `app.Spec(controller, mount func(router *Router))`
  (app/router.go:25-33). `newRouter` calls it with the app router itself,
  a `*mux.Router` (`type Router = mux.Router`, app/router.go:18; the call
  at :95), so it can change the router's fields, such as
  `MethodNotAllowedHandler`. It is not the framework's **`mount`**.
- `ListenAddr` returns `HOST` and `PORT` when set and not empty, else the
  defaults. `PORT` must be decimal digits only, from 1 to 65535. Anything
  else panics with `PORT must be a port number from 1 to 65535, got
  "<value>"`. `main.go` reads `host, port := app.ListenAddr("localhost",
  8080)` and passes `host` and `port` as `NewApp`'s first two arguments
  (owner).
- `Middleware()` leaves exactly the paths **`PublicPaths()`** returns
  public. It takes no list.
- `MCP` returns an unexported `mcpRoute` value holding the path, the
  `Info` and the tool sets, as `Spec` returns a `specRoute`
  (app/router.go:20-33). **`takeMCP`** takes it out of the routes slice.
- A tool set is a pointer to a struct. `mountConnector` injects its fields
  with `injectFields`, as `newRouter` does a controller's. Every field
  must be exported and have a provider.
- `In` and `Out` are structs. `In`'s JSON schema is inferred from the type,
  nested structs included; a `json` tag names a field and a `jsonschema`
  tag describes it. An embedded struct's fields count as its parent's,
  so an embedded field must be a struct or a pointer to one and its
  `json` tag may hold only options, such as `,omitempty`; no field may
  use the `,string` option; no two fields of one struct, promoted ones
  included, may share a JSON name; and the fields the schema lists and
  the fields encoding/json decodes must be the same, both ways
  ("Registration mistakes", the fifth check). A type that declares
  `UnmarshalJSON` or `UnmarshalText` itself, on either receiver, decodes
  itself, and what it accepts is the app's; a struct that has such a
  method only through an embedded field, or an embedded pointer to an
  unexported struct, is a registration mistake. Unknown fields are
  refused at every level. A pointer field is optional. The schema
  carries no length or range limits, so a handler checks them, as a
  controller does (api/CLAUDE.md), and returns `mcp.Errorf`.
- Each JSON value in the arguments can fill a whole element of a slice
  or map: `{}`, one value, decodes into a whole struct element. So a
  tool keeps its elements small, moving optional parts behind a pointer
  field, and an app measures its own tools with `mcptest` before it
  deploys (goal 10; Scaling, "Memory"). A slice of pointers does not
  help, since `{}` still makes a whole element.
- A tool handler gets a context carrying `pkg/mcp`'s 10 s deadline,
  counted from when the request's reader place is taken, after sign-in
  (API contract, "The cut and the answer"), whatever the request's
  headers say. It must return when that context is done.
- `FromContext` returns the caller and `true` behind `pkg/auth`, and
  `false` anywhere else.
- `auth.NewService` returns one value, as the resolver requires
  (app/resolver.go:132). Bad config panics, naming the key.
- **`mcptest`** (`pkg/mcp/mcptest`, §3) is B2's measurement as a
  package, so an app runs the same code over its own tools before it
  deploys. B2 itself is a call of `RequestHeap` over the framework's
  test tools, in the external test package `mcp_test`, since a test in
  package `mcp` that imported `mcptest` would be an import cycle.
  - One function wraps an `Args.Body` into the request body,
    `wire.ToolCall` in `pkg/mcp/internal/wire` (below), and `Heaviest`,
    to size its bodies, `RequestHeap`, to send them, and `pkg/mcp`'s own
    tests all call it: `{"jsonrpc":"2.0","id":1,"method":"tools/call",
    "params":{"name":<name>,"arguments":<Body>}}` with no whitespace,
    `<name>` the tool's name encoded as a JSON string and `<Body>` the
    bytes of `Args.Body` as they are. That is 78 bytes plus the encoded
    name plus `Body`: 81 + `len(Body)` for a tool named `t`. In this
    rule "the body" always means that request body, the bytes `pkg/mcp`
    reads and caps at 256 KiB, 262,144 bytes: a body of at most that is
    read, one byte more is `413` (Body shape, step 3; M8). The name is a
    tool's `Spec.Name`, which matches `^[a-z][a-z0-9_]{0,63}$`, so its
    JSON encoding is the name in quotes, 3 to 66 bytes.
  - `Heaviest[In](t, tool)` builds the heaviest bodies for the tool
    named `tool`, whose input is `In`, by this rule. It first runs on
    `In` the registration checks `pkg/mcp`'s startup runs on it,
    through `shape.Check` (below): `In` a struct, a schema inferred and
    resolved, and the seven shape checks. On a mistake it fails the
    test with the message startup gives, such as `app.MCP tool t In
    embeds D in <struct>, which decodes itself with UnmarshalJSON`, so a
    type `pkg/mcp` refuses never reaches the rule. It reads requiredness
    from the schema `shape.Check` returns, in which a pointer field is
    optional at every level, the JSON names with `shape.JSONName`, and
    whether a type decodes itself with `shape.Decodes`, the shape walk's
    own test; `Check` has already refused a struct whose method is only
    promoted, so every type `Decodes` finds declares its method. It
    starts from
    `In`'s smallest valid value: each field the schema requires at its
    own smallest valid value (`0`, `""`, `false`, `[]` for a slice, an
    array's length of its element's smallest valid value, `{}` for a map,
    a struct's own smallest valid value), each optional field left
    out. Then, for each rule that applies, bodies:
    - `values`: one body for every slice and map the walk reaches from
      `In` through struct fields, pointers and arrays, within the 32
      levels, element types included; none is ranked against another,
      since `RequestHeap` measures each. The walk reads an array as it
      reads a pointer: it enters the array's element type wherever it
      would enter a pointer's, at any depth, so a slice or map inside an
      array's element, such as `S` in a required `A [1]struct{ S []int
      }`, is reached, gets its own body and counts toward the 32. A
      collection inside another's element is reached with the outer one
      holding one element at its smallest valid value. Each body is
      `In`'s smallest valid value with the optional fields on the way to
      its collection put in, each at its own smallest valid value, an
      optional array as a required one's, and that collection filled
      with copies of its element's smallest valid value, `{}` for a
      struct whose fields are all optional, until the body holds 8,192
      values or one more element would pass 256 KiB. `Args.Path` names
      the filled collection by its JSON names joined with `.`; a step
      into a slice's or an array's element is written `[0]`, the
      element the rule fills there (the outer collection holds that one
      element, and in an array it is the first, the others staying at
      their smallest valid value), and a step into a map's value is
      written `["0"]`, the key of the outer map's one entry. So the
      body for `S` above is `{"a":[{"s":[0,…]}]}` with `Path` `a[0].s`. A map's keys are
      not values, so they are made to use the bytes the values leave:
      entry `i`'s key is `i` in decimal, zero-padded to one length `L`
      for every key, `L` the largest length that keeps the body, sized
      by the same wrapping function, at most 256 KiB once the values
      are placed, and never shorter than the last index's digits. At most 32 collections per tool: an `In`
      with more fails the test, `mcptest: tool <name> In has more than
      32 slices and maps; pass the bodies for it as given`, so no
      collection goes unmeasured unnoticed. A type that decodes itself
      fails the test too, wherever the rule would write a value of it:
      a map's key type with `UnmarshalText` in its pointer's method set,
      the one method encoding/json uses for a key
      (src/encoding/json/decode.go:775-783 at go1.25.0); a slice's or a
      map's element type, the map's value, since the rule fills every
      slice and map; an array's element type when the rule writes the
      array, which is when it is required or on the way to a collection,
      since jsonschema-go sets an array's `minItems` and `maxItems` to
      its length (jsonschema/infer.go:237-240 at v0.4.3), so its
      smallest valid value holds that many elements, each at the
      element's smallest valid value, recursively, while an optional
      array off the way to a collection is left out; or a required
      field's type, including one inside an optional field the body puts
      in on the way to a collection. Each of these fails with
      `UnmarshalJSON` or `UnmarshalText` there, the shape walk's test,
      read through pointers and arrays: an element type that is an
      array, at any depth, is tested as its innermost element, so
      `[][2]time.Time`, `map[string][2]time.Time` and a required
      `[2][2]time.Time` each fail naming `time.Time`. A key type with `UnmarshalJSON` alone does
      not fail: encoding/json never calls it for a key and sets a string
      key type from the key's text (decode.go:775-790), so the
      zero-padded keys decode. The message is `mcptest: tool <name> In
      <path> holds <type>, which decodes itself; pass the bodies for it
      as given`, `<path>` the JSON path of the required field or of the
      collection, written as `Args.Path` writes it, and `<type>` the
      type after any pointers and arrays, as `reflect.Type` prints it,
      so `[]*time.Time` and `[][2]time.Time` name `time.Time`. `<path>`
      does not step into an array the type was read through: a
      `[][2]time.Time` field `x` gives `x`, a required `[2][2]time.Time`
      field `a` gives `a`. The rule's values are not what such a
      type accepts: a probe (round20-probe-summit-six/keys re-run,
      go1.25.0) shows `map[netip.Addr]bool` refusing the key
      `00000000000000000000000` (`ParseAddr(...): unable to parse IP`)
      and `[]time.Time` refusing both `{}` (`Time.UnmarshalJSON: input
      is not a JSON string`) and `""` (`parsing time ""`), so such a
      body never reaches the handler. An optional field whose type
      decodes itself is left out, as every optional field off the way
      to a collection is, and the rule does not go inside it, so a
      collection inside it is not measured unless the app passes a
      body for it as `given`;
    - `string`: the first string field, shallowest first, filled with
      as many escaped quotes, `\"`, two bytes each, as fit with the
      body at most 256 KiB. With `F` the bytes of the body around the
      string's contents, the fill is `(262,144 - F) / 2` quotes, rounded
      down, so the body is 262,144 bytes when `F` is even and 262,143
      when it is odd. For a tool `t` whose `In` is one field `S string`
      tagged `json:"s"`, `F` is 89 (81 + `{"s":""}`'s 8), the fill
      131,027 quotes and the body 262,143 bytes (probe,
      scratchpad/r17/r24-probe/envelope.py: the envelope above built,
      measured and decoded back).

    An `In` with neither gets its smallest valid value alone, as
    `values`.
  - `RequestHeap(t, info, tools, args)` serves `tools` as `app.MCP`
    does, behind `pkg/auth`'s middleware with `authtest` tokens from 5
    subjects, 40 places and the caps, through a real listener. It sends
    each `Args` alone and samples the most heap that request holds live,
    with `GOGC=1`; a body that does not reach the handler fails the
    test. For a body `Heaviest` built, the handler's result is replaced
    by one that fills the 256 KiB result cap with quotes, as the `both`
    shape's does; a `given` body keeps the handler's own result. With
    the worst one it fills every place, 8 clients that do not read
    holding answers and 32 handlers returning together, and fills in
    `Heap`. The caller's test holds `Bound()` to at most 400 MiB (goal
    10). Every `Heap` figure comes from `runtime/metrics`, so it reads
    the same on every platform `go test` runs on; the resident set,
    which only Linux's `/proc/self/status` gives, is not in `Heap` (B2
    reads it itself). `RequestHeap` is one call, `requestHeap(t,
    discard{}, info, tools, args)`, of an unexported `requestHeap(t
    testing.TB, log logger.Logger, info mcp.Info, tools []mcp.Tool, args
    []Args) Heap`, which passes `log` to `mcp.NewHandler(log, info,
    tools)` and to `auth.NewService(config, log)`
    (pkg/auth/service.go:64 at 396643b). `discard` is an unexported
    empty struct in `mcptest` whose four `logger.Logger` methods do
    nothing with their arguments. That `RequestHeap` passes `discard{}`
    is one line, which the reviewer reads; H3's two internal cases prove
    that the handler `requestHeap` builds uses the logger it is given
    and that `discard` keeps nothing. Sign-in's use rests on reading
    `requestHeap`, since sign-in logs only a failed key-set fetch
    (pkg/auth/keys.go:95 at 396643b), which `authtest`'s key server
    never causes. No package variable is added. So `RequestHeap`'s
    figures leave out what the production logger costs: one line per
    tool call, written after the handler returns while the request still
    holds its place (Scaling, "Hot path, per request"). The line stays
    outside `Bound()` by its size. An `ok` line is the five keys of
    Security, "Logs and errors", 187 bytes in a probe. An Error-level
    line, for outcome `error` or `result too large` (message `tool
    call`) or `panic` (message `tool panic`, the call's only line), adds
    `error_types`, at most 512 bytes, or `panic_type` and `stack`, at
    most 32 frames, and zap's own stacktrace of the logging goroutine,
    13 frames and 2,177 bytes in a probe whose whole line was 2,458
    bytes. A panic's stack was not measured: at the probe's 167 bytes a
    frame it is about 5.2 KiB for 32 frames, so a panic line is about
    7.7 KiB, under 8 KiB (an estimate). zap encodes a line into a pooled
    buffer and drops it once written, so at most one line per place is
    being built at a time: 40 lines of under 8 KiB are under 0.4 MiB (an
    estimate), against the 152.8 MiB the places hold. An app builds its
    tool sets with the services its own tests use, passes `Heaviest`'s
    bodies for each tool, and may add its own as `given`.
  - The measurement hook lives in `pkg/mcp/internal/measure`, which Go
    lets `pkg/mcp` and `mcptest` import and no app. Imports go one way:
    `pkg/mcp` and `mcptest` import `measure`, `mcptest` imports
    `pkg/mcp`, and `measure` imports neither, only `sync` and
    `sync/atomic`, so there is no cycle. It holds:
    - `measure.Current`, an `atomic.Pointer[measure.Hook]`, nil in
      production. `RequestHeap` sets it with `CompareAndSwap(nil, h)`
      before it builds its handler and before its server accepts, and
      clears it with `Store(nil)` once the reader and slot counters
      read zero, and in a `t.Cleanup` as well, so a failed run clears
      it. A swap that finds it set fails the test with `mcptest:
      RequestHeap is already running in this process; do not use
      t.Parallel with it`. Each tool call loads it once and, finding
      nil, runs as in production: one atomic load and a nil check.
    - `measure.Hook`: the result stand-in, and the hold that keeps the
      32 handlers' results until all 32 are in and then releases them
      together, both guarded by the hook's own `sync.Mutex`.
    - The reader count, which stays under `pkg/mcp`'s own mutex.
      `NewHandler`, finding `measure.Current` set, registers an
      accessor on the hook, `SetReaders(func() int)`, a function of its
      handler that takes `pkg/mcp`'s mutex and returns the reader
      count; `RequestHeap` reads the count through the hook. The hook
      keeps the first registration and ignores later ones, and
      `RequestHeap` builds its handler right after setting the hook,
      so the count it reads is its own handler's.

    While the hook is set, every connector serving in the same process
    gets the stand-in result and waits on the 32-result hold, so a test
    running beside `RequestHeap` with `t.Parallel` would be measured, or
    hang. `mcptest`'s package doc and `CLAUDE.md` say not to use
    `t.Parallel` in a package that calls `RequestHeap`, and the swap
    above fails a second `RequestHeap`. `go test` runs each package in
    its own process, so other packages' tests are not touched.
  - The rules `Heaviest` shares with `pkg/mcp`'s startup live in
    `pkg/mcp/internal/shape`, one copy that `pkg/mcp` and `mcptest`
    import and no app can:
    ```go
    // package shape (pkg/mcp/internal/shape)
    func Check(tool string, in reflect.Type) (*jsonschema.Schema, *jsonschema.Resolved, error)
    func JSONName(field reflect.StructField) (name string, ok bool)
    func Decodes(t reflect.Type) (json, text bool) // UnmarshalJSON, UnmarshalText in *t's method set
    ```
    `Check` makes, in startup's order, the `In`-is-a-struct check, the
    no-schema check (`jsonschema.ForType`, then `Resolve`), and the
    seven shape checks through **The shape walk**. It returns the
    schema, with every pointer field dropped from `required` at every
    level, its resolved form, and the first mistake as an error whose
    text is the startup message, `app.MCP tool <name> In ...`. What
    moves into it from 4961b6d: `inputSchema` (pkg/mcp/tool.go:60-69),
    `dropPointerRequired` (tool.go:71-113), which the walk's `checkIn`
    replaces, `jsonName` (tool.go:115-129), which becomes `JSONName`,
    and the schema part of `checkTools`, `inputSchema` and `Resolve`
    with their panic text (pkg/mcp/handler.go:90-97). `Decodes` is
    the walk's `reflect.PointerTo(t).Implements` test; the
    declared-or-promoted test, by `runtime.FuncForPC`, stays unexported
    inside `Check`. `checkTools` keeps its other checks and their order,
    the `In` and `Out` struct checks included, then calls `Check` and
    panics with its error, so `Check`'s own struct check never fires at
    startup and is there for `Heaviest`, which H1's `Heaviest[int]`
    case reaches. `tool.go` keeps `Info`, `Spec`,
    `Tool`, `ToolSet` and `NewTool`. `shape` imports `encoding`,
    `encoding/json`, `fmt`, `reflect`, `runtime`, `strings` and
    jsonschema-go, never `pkg/mcp`, `mcptest` or the SDK, so `pkg/mcp`
    and `mcptest` both import it with no cycle.
  - The request envelope lives in `pkg/mcp/internal/wire`, a third
    internal package beside `measure` and `shape`, since it is the wire
    form of a request and has nothing to do with `In`'s type: `func
    Request(method, params string) string` and `func ToolCall(name, args
    string) string`, which build
    `{"jsonrpc":"2.0","id":1,"method":<method>,"params":<params>}` and
    `Request("tools/call", ...)` over
    `{"name":<name>,"arguments":<args>}`, leaving out `params` or
    `arguments` when it is empty, as `rpc` and `toolCall` do today
    (pkg/mcp/helpers_test.go:121-135 at 4961b6d). `<name>` is encoded
    with `json.Marshal`, which for every name `Spec.Name` allows is the
    name in quotes, the bytes `toolCall` writes today. `wire` imports
    only `encoding/json`. `pkg/mcp`'s tests keep `rpc` and `toolCall` as
    one-line calls of it, so M8, M21, M22 and H1 size their bodies from
    the same function `RequestHeap` sends with. `pkg/mcp`'s non-test
    code never imports `wire`.
  - The serving fixture is not shared. Tests in package `mcp` keep their
    own `newConnector` and `token` (helpers_test.go:83-98 at 4961b6d),
    since they are internal tests and cannot import `mcptest`, which
    imports `pkg/mcp`. `requestHeap`'s composition, a real listener,
    `authtest` tokens for 5 subjects, sign-in's middleware and
    `mcp.NewHandler`, is `mcptest`'s own.
  - `mcptest` is test support and must not be imported by non-test code.
    It is kept there the way `authtest` is: every exported function
    takes a `testing.TB`, as `authtest.NewIssuer(t testing.TB)` does
    (pkg/auth/authtest/issuer.go:47), which non-test code does not have,
    and its package doc and `CLAUDE.md` say so. Nothing in the Go
    toolchain forbids the import.

**Registration mistakes.** Each is a startup panic with the message
given, naming the offending value. In `router.go`, as the router's are
raised (app/CLAUDE.md), `takeMCP` raises the second-entry one and
`mountConnector` the others; `NewApp` raises the `SetAuthMiddleware` one:

- an `app.MCP` entry without `auth.NewService` in the service list:
  `app.MCP requires auth.NewService in the service list`
- with `ENV=PRODUCTION`, no memory limit set, checked right after the
  sign-in check: `app.MCP in production requires a memory limit: set
  GOMEMLIMIT=400MiB`. `mountConnector` reads the limit with
  `debug.SetMemoryLimit(-1)`, which changes nothing and returns
  `math.MaxInt64` when neither `GOMEMLIMIT` nor a call has set one
  (src/runtime/debug/garbage.go:215, 223, 232-234 at go1.25.0). A limit
  above what the host has cannot be seen from inside the process and is
  not checked (Infrastructure, "Host memory").
- `auth.NewService` with a `SetAuthMiddleware` hook set (raised in
  `NewApp`): `auth.NewService and SetAuthMiddleware are both set; use one`
- a second `app.MCP` entry (raised by `takeMCP`): `app.MCP registered
  twice`
- a path not starting with `/`: `app.MCP path <path> must start with /`
- a connector path that gorilla/mux cannot parse, such as `/mcp{`,
  checked right after the `/` check and before the public-path check:
  `app.MCP path <path> does not parse as a route: <error>`. mux v1.8.1
  does not panic on such a path: `Path` records the error on the route
  (route.go:363-366, read back by `GetError`, route.go:115-117), and a
  route holding an error never matches (route.go:41-43). Without this
  check the app starts and no call ever reaches the connector: a
  signed-in call gets the router's `404`, or an app route's answer.
- a connector path that mux's path cleaning changes, or that holds `%`,
  checked right after the parse check (owner): `app.MCP
  path <path> must be a clean path with no %`. gorilla/mux v1.8.1 answers
  a request whose path its `cleanPath` changes with a `301` to the
  cleaned path (mux.go:175-190, 464-479), so a connector at `/a//b` or
  `/a/../b` parses but is never reached, and the router matches the
  decoded `r.URL.Path`, so a connector at `/mcp%2F` is never reached
  either. The check is `cleanPath`'s rule: `path.Clean`, with a trailing
  slash kept. A template such as `/{x}` is clean and stays accepted
  (A18).
- a connector path that is a public path, `/health` or a metadata path
  (**`PublicPaths()`**), checked before the router's matcher: `app.MCP
  path <path> is a public path`
- a connector path that a route on the router answers under any method:
  `app.MCP path <path> is already answered by a route on the router`. The
  check calls the router's `Match` with a `POST` request on the connector
  path. It counts a clash when `Match` returns true with `MatchErr` nil,
  or when `MatchErr` is `mux.ErrMethodMismatch` whatever `Match` returned:
  `Match` returns false then when the router's `MethodNotAllowedHandler`
  is nil (gorilla/mux v1.8.1, mux.go:151-158). So a `GET`-only `/mcp`
  route clashes with a connector at `/mcp`. `MatchErr`
  `mux.ErrNotFound`, which the router's not-found handler gives, is no
  clash. The probe carries only the method and the path, so the check
  sees only the routes such a request meets. A route with a `Host`,
  `Headers`, `Queries`, `Schemes` or `MatcherFunc` condition fails the
  probe with no error (route.go:41-68) and is not seen. When a real
  request meets that condition, the app route answers it instead of the
  connector. Sign-in still applies to that request, so this is
  shadowing, not a bypass.
- no tool set: `app.MCP has no tool set`
- an empty `Info.Name` or `Info.Version`: `app.MCP Info.Name is empty`,
  `app.MCP Info.Version is empty`
- a tool set that is not a pointer to a struct: `app.MCP tool set <type>
  is not a pointer to a struct`
- an unexported tool-set field: the `injectFields` panic in "Fit with
  existing features"
- a tool name that breaks the pattern: `app.MCP tool name <name> does not
  match ^[a-z][a-z0-9_]{0,63}$`; one that repeats: `app.MCP tool name
  <name> is used twice`
- an empty `Title` or `Description`: `app.MCP tool <name> has an empty
  Title`, `app.MCP tool <name> has an empty Description`
- `Destructive` or `Idempotent` with `ReadOnly`: `app.MCP tool <name> is
  ReadOnly and Destructive`, `app.MCP tool <name> is ReadOnly and
  Idempotent`
- a nil handler: `app.MCP tool <name> has a nil handler`
- more than 64 tools: `app.MCP has <n> tools; at most 64 are allowed`
- `In` or `Out` that is not a struct: `app.MCP tool <name> In is not a
  struct`, `app.MCP tool <name> Out is not a struct`
- an `In` for which jsonschema-go v0.4.3 cannot infer or resolve a schema,
  checked after the `In` and `Out` checks: `app.MCP tool <name> In has no
  JSON schema: <error>`, raised today at both sites
  (pkg/mcp/handler.go:90-97 at 4961b6d). A recursive `In` gives
  `cycle detected for type <type>` and a `map[int]string` field
  `unsupported map key type int` (jsonschema/infer.go:131, 207).

The `In` shape checks come next (owner; the fifth, sixth and seventh
are designer's calls extending that ruling). `shape.Check`
walks `In`'s type once (**The shape walk**, below), and the first of these
it meets, in `In` or in any struct the walk reaches, stops startup:

- an embedded field whose `json` tag has a name or `-` before any comma:
  `app.MCP tool <name> In embeds <field> in <struct> with json tag
  "<tag>"`. jsonschema-go v0.4.3 lists an embedded struct's fields at its
  parent's level whatever its tag (jsonschema/infer.go:253-290), while
  encoding/json reads a named tag as one field of that name and `-` as no
  field (src/encoding/json/encode.go:1163, 1194 at go1.25.0). So
  arguments that pass the schema, such as `{"x":…}` for the embedded
  struct's field `x`, never reach the handler: the embedded pointer stays
  nil, or the embedded value zero. A tag holding only options, such as
  `json:",omitempty"`, is read alike by both and is allowed.
- an embedded field that is not a struct or a pointer to a struct,
  whatever its tag, such as `type Page int` or an interface such as
  `json.Unmarshaler` embedded, in the struct the walk enters or in any
  struct embedded in it, at any depth: `app.MCP tool <name> In embeds
  <field> in <struct>, which is not a struct`, `<struct>` the struct
  that declares the field. The walk makes this check first when it
  enters a struct (**The shape walk**). jsonschema-go gives an embedded
  field no property of its own (jsonschema/infer.go:257-291) and its
  `additionalProperties: false` refuses any other name, while
  encoding/json reads an embedded non-struct as a field named after its
  type (encode.go:1194), so no argument can set it. An embedded
  interface also promotes its methods: `struct{ json.Unmarshaler; Name
  string }` has `UnmarshalJSON`, and encoding/json calls it on the nil
  interface, which panics with a nil pointer dereference (probe,
  scratchpad/r17/r22-probe/walk, go1.25.0).
- a field whose `json` tag has the `string` option: `app.MCP tool <name>
  In field <field> in <struct> has the json option string`. jsonschema-go
  infers the field's own type, such as `integer`, while encoding/json
  then wants the value quoted (encode.go:1182-1189), so no argument that
  passes the schema decodes.
- two fields of one struct, promoted fields included, with one JSON name:
  `app.MCP tool <name> In has two fields named <json> in <struct>:
  <field> and <field>`, the two in the order the walk meets them. The two
  libraries part in two ways. At one depth, encoding/json drops both
  when they are equally tagged (encode.go:1343-1351), while jsonschema-go
  keeps the last one's schema (jsonschema/infer.go:338), so a value that
  passes the schema is dropped before the handler sees it: two embedded
  structs whose fields `TripID string` and `StopID int` are both tagged
  `json:"id"` give a schema wanting an integer `id`, and `{"id":5}`
  reaches the handler with both fields empty. At two depths,
  encoding/json takes the shallower field (encode.go:1288-1312), while
  jsonschema-go keeps the last one `VisibleFields` lists, which can be
  the deeper, so the schema and the decoder read different fields: a
  field `ID string` tagged `json:"id"` beside an embedded struct whose
  `Ref int` is tagged `json:"id"` gives a schema wanting an integer, and
  `{"id":5}` then fails the decode into the string field.
- a field the two lists disagree on. The fifth check compares, both
  ways, encoding/json's list of a struct's fields with the list
  `reflect.VisibleFields` gives, which is the schema's, and has two
  messages.

  A field that `VisibleFields` hides and encoding/json would decode:
  `app.MCP tool <name> In field <field> in <struct> is hidden by a
  field with the same Go name`. jsonschema-go reads
  `VisibleFields` (jsonschema/infer.go:253), which hides a field by its
  Go name alone, keeping the shallower or dropping both at one depth
  (src/reflect/visiblefields.go:70-86 at go1.25.0). encoding/json
  chooses among fields by JSON name, by its own rule: the shallowest
  wins; at one depth a tagged field beats untagged ones; two at one
  depth both tagged, or both untagged, are both dropped; a field tagged
  `-` is no field at all (src/encoding/json/encode.go:1163, 1269-1312,
  1343-1351 at go1.25.0). Where `VisibleFields` hides a field that this
  rule keeps, the schema has no property for it and refuses its name,
  while encoding/json would decode it, so no argument can set it. Three
  shapes do this:
  - a field `Name string` tagged `json:"n"` beside an embedded struct
    whose own `Name string` is tagged `json:"name"`: the schema has `n`
    alone, and encoding/json reads `name` into the embedded field;
  - two embedded structs at one depth whose `Name` fields share the
    JSON name `Name`, one tagged and one not (`InU{UA; UB}`, `UB`'s
    tagged): the schema has no property and refuses `{"Name":"z"}`,
    while encoding/json sets `UB.Name`;
  - a field `Name string` tagged `json:"-"` beside an embedded struct
    whose `Name string` is tagged `json:"name"` (`InD`): the schema has
    no property and refuses `name`, while encoding/json sets the
    embedded `Name`.

  Same-depth pairs both tagged with one name, or both untagged, are
  dropped by both libraries: the schema has no property and refuses the
  name, and encoding/json sets neither field. They read alike while no
  other field has their JSON name, and the walk allows them (M14). A
  hiding field with the same JSON name at a shallower depth also reads
  alike: both take the shallower field.

  A field that `VisibleFields` lists and the walk would not skip (not
  tagged `-`, exported unless embedded, and not an embedded struct's own
  entry), and that encoding/json's list lacks: `app.MCP tool <name> In
  field <field> in <struct> is dropped by encoding/json`. encoding/json
  drops every field of one JSON name when the shallowest of them are
  equally tagged (src/encoding/json/encode.go:1343-1351 at go1.25.0),
  and it counts fields that `VisibleFields` has already hidden by Go
  name, so a field the schema lists can be dropped though no other
  listed field shares its name. A probe (go1.25.0, jsonschema-go v0.4.3):
  `InH` embeds `HA` and `HB`, each with `Name string` tagged `json:"x"`,
  and `HC`, with `Y string` tagged `json:"x"`. `VisibleFields` hides the
  two `Name`s and lists `Y`, so the schema requires `x` and passes
  `{"x":"v"}`, while encoding/json drops all three and sets nothing; the
  message names `Y in <HC>` (M14). The walk checks this direction after
  the struct's fields pass their own checks, so a field that shares its
  JSON name with another listed field gets the two-fields message, and
  one under a tagged embedded struct the embedded-field message.
- an embedded pointer to an unexported struct type: `app.MCP tool <name>
  In embeds *<type> in <struct>, which is unexported`. jsonschema-go
  lists the struct's fields at the parent's level, so the schema
  requires them, while encoding/json fails every decode with `json:
  cannot set embedded pointer to unexported struct: <type>`
  (src/encoding/json/decode.go:711-718 at go1.25.0), since it cannot
  allocate the struct through an unexported field. So no call can ever
  reach the handler. The same struct embedded by value decodes: its
  fields are set in place, and the walk allows it (M14).
- a struct whose decoding method is promoted from an embedded field:
  `app.MCP tool <name> In embeds <field> in <struct>, which decodes
  itself with <method>`. It runs after the not-a-struct check, so every
  type embedded in `<struct>`, at any depth, is a struct or a pointer
  to one. The test is on the struct: a pointer to it has
  `UnmarshalJSON`, or else `UnmarshalText`, in its method set
  (`reflect.PointerTo(<struct>).Implements`), that method is `<method>`,
  and `<struct>` does not declare it itself (**The shape walk** says how
  that is told). Then Go has promoted it, and encoding/json hands the
  whole object of `<struct>` to it, while the schema lists `<struct>`'s
  own fields beside the embedded type's: an `In` that embeds a `Date`
  with `UnmarshalJSON` and has a field `Name` tagged `json:"name"`
  passes `{"v":"a","name":"x"}` through the schema, and `Date`'s method
  gets all of it, so `Name` stays empty; with `UnmarshalText`, every
  object fails the decode (decode.go:605-616). `<field>` is the
  embedded field of `<struct>` the method comes through: the walk goes
  down the embedded fields a level at a time to the shallowest type
  that declares the method, and names the field of `<struct>` that
  leads there. That search meets only structs: an interface's method
  from `MethodByName` has a zero `Func`, whose `Pointer()` panics
  (review QLT-42; round20-probe-corduroy/edge_test.go re-run). Two
  embedded types that declare it at one depth make the
  selector ambiguous, so `<struct>` has no such method, and
  encoding/json decodes the promoted fields one by one: a probe
  (go1.25.0) of `struct{ D1; D2 }`, each with its own `UnmarshalJSON`,
  decoded `{"a":"x","b":"y"}` into both fields and called neither
  method, so such a struct starts (M14).

`<path>` is the connector path as registered, `<n>` the tool count,
`<type>` the tool set's type, except in the unexported-pointer message,
where it is the unexported struct the embedded field points to, as
`reflect.Type` prints it, and `<name>` the tool's `Spec.Name`.
`<error>` is the text of the error mux records on a route built from
`<path>`, or in the no-schema panic the error jsonschema-go returns.
`<field>` is a field's Go name and `<tag>` its whole `json` tag.
`<struct>` is a struct type as `reflect.Type` prints it: the one that
declares the field, except in the two-fields message, where it is the
struct whose JSON object holds both, the one the walk is in. `<json>`
is the JSON name the two fields share.

**The shape walk** (in `pkg/mcp/internal/shape`, §3, moved there
from `pkg/mcp/tool.go` in revision 25; an owner ruling with the checks
above, which revisions 19 to 22 extend as designer's calls).
`shape.Check` infers the schema, as `inputSchema` does today
(pkg/mcp/tool.go:60-69 at 4961b6d), then walks `In`'s type once with
`checkIn`, which replaces `dropPointerRequired` (tool.go:71-113) and
keeps its job: dropping pointer fields from `required`, skipping an
embedded field's own entry while reading the fields it promotes, and an
unexported field (tool.go:88-91). It reads names with `JSONName`,
today's `jsonName` (tool.go:115-129) moved, so one function reads the
tag, at startup and in `Heaviest`. `checkTools` panics with the first
mistake `Check` returns, and `Heaviest` fails with it. The walk runs after
inference, so a recursive `In` has already stopped startup with the
no-schema panic. One that reaches itself only through embedded fields,
such as `type R struct{ *R; N string }`, is inferred without error
(probe, scratchpad/r17/r22-probe/walk, jsonschema-go v0.4.3), so every
read of embedded fields keeps a set of the struct types it has seen, as
`reflect.VisibleFields` and encoding/json's field list do, and the walk
always ends.

It goes through pointers, slices, arrays and map values. When it enters
a struct, it first checks for an embedded non-struct: it goes down every
embedded field of the struct and of each struct embedded in it, by
`reflect.Type.Field`, through pointers, with that set of types seen, and
the first embedded field that is not a struct or a pointer to one stops
startup with the not-a-struct message. It reads `Type.Field`, not
`VisibleFields`, because `VisibleFields` hides an embedded field by Go
name while Go still promotes its methods: an `In` embedding a struct
`Inner`, which embeds `json.Unmarshaler`, beside a field `Unmarshaler
string` has the promoted `UnmarshalJSON`, and `VisibleFields` lists no
embedded interface (probe). Only then does it ask whether the struct
decodes itself (below): if it declares the method, the walk does the
pointer job alone inside it, and if the method is only promoted, the
seventh check stops startup. This order holds for nested structs: the
first check covers every struct embedded at any depth before the
outer struct's decodes-itself question, so the search for the declarer
never meets an interface. A probe (scratchpad/r17/r22-probe/walk,
go1.25.0, run plain, with `-race`, `-trimpath` and inlining off) runs
the design's `declares` with no interface branch: in the old order an
`In` embedding `json.Unmarshaler`, one embedding `Inner`, one embedding
`*Inner`, and the hidden case each panic with `reflect: call of
reflect.Value.Pointer on zero Value`; in this order each stops with the
not-a-struct message naming `Unmarshaler` and the struct that declares
it, and the promoted, two-levels-down and own-method cases read as
before. Next
it builds encoding/json's list of the struct's fields by encoding/json's
rule (the fifth check) and compares it with the list
`reflect.VisibleFields` gives, which is jsonschema-go's
(jsonschema/infer.go:253), for a field that list hides. Building
encoding/json's list reads each embedded struct's own fields. The walk
makes this comparison before it skips any field, so a hiding field
tagged `json:"-"` is seen. Then, for each field in `VisibleFields`
order, it checks embedding and tag: an embedded field tagged with a name
or `-` and an embedded pointer to an unexported struct stop startup, so
neither is entered. Only then does it skip
a non-embedded field tagged `json:"-"` and an unexported non-embedded
field. It then checks the field's options, and compares its JSON name
with the others' before entering its type. Last, once every field has
passed, it makes the fifth check's other direction: a listed field that
encoding/json's list lacks.

An embedded struct that is itself unexported, held by value, is not
skipped: encoding/json reads its exported fields as its parent's
(src/encoding/json/encode.go:1147-1158 at go1.25.0), and
`VisibleFields` lists it with `IsExported` false, so the walk enters it.
The fifth check sees a field it hides. A probe (go1.25.0, jsonschema-go
v0.4.3): an unexported struct `nameBase`, whose `Name string` is tagged
`json:"name"`, embedded beside a field `Name string` tagged `json:"n"`
gives a schema with `n`
alone that refuses `{"name":"z"}`, while encoding/json sets
`nameBase.Name` to `z`; the fifth check names `Name in <nameBase>`
(M14).

encoding/json decodes a value through its own method when a pointer to
it has `UnmarshalJSON` or `UnmarshalText` in its method set:
`reflect.PointerTo(t).Implements`, encoding/json's own test, since it
decodes into an addressable value and so finds methods on a pointer
receiver (src/encoding/json/decode.go:432-492 at go1.25.0). The walk
uses the same test, then asks whether `t` declares the method itself or
has it only by promotion. A type decodes itself when it declares the
method, on a value or a pointer receiver: encoding/json calls it instead
of reading the fields, and what it accepts is the app's, as
`pkg/mcp/CLAUDE.md` says. The walk enters such a type for the pointer
job alone, so a pointer field inside it stays optional, as
`dropPointerRequired` keeps it today, and makes no other check inside
it: the not-a-struct check has run on it before the question. A struct that has the method only by promotion is
the seventh check's mistake.

Declared or promoted is told by the method reflect gives: the method of
`t` and of `*t`, by `MethodByName`, and the file that
`runtime.FuncForPC` reports for its `Func.Pointer()`. Go makes a wrapper
for a promoted method, whose file is `<autogenerated>`, and one for the
pointer form of a value-receiver method, so `t` declares the method when
either form's file is not `<autogenerated>`. A probe
(scratchpad/r17/r21-probe/promoted_test.go, go1.25.0), run plain, with
`-race`, with `-trimpath` and with inlining off: a struct declaring
`UnmarshalJSON` on a pointer receiver while embedding a decoder, and one
declaring it on a value receiver, read as declared; a struct embedding
a decoder by value or by pointer, one embedding a value-receiver
decoder, one embedding an `UnmarshalText` type, and one reaching a
decoder two levels down read as promoted, each naming the right field;
and the ambiguous pair has no method. Comparing `Func` pointers cannot
tell them apart, since the promoted wrapper's pointer differs from the
embedded type's method too; and looking only for an embedded field with
the method reads a struct that declares its own method beside an
embedded decoder as promoted.

A probe (go1.25.0, jsonschema-go v0.4.3): a type whose `UnmarshalJSON`
has a pointer receiver gives the same schema as one with a value
receiver, its fields listed and a pointer field `b`, typed
`["null","string"]`, in `required`, and encoding/json calls the method
with the field's whole object. An `In` whose decoding method is
promoted from an embedded struct is not harmless, so the seventh check
stops it: encoding/json passes the whole `In` to the embedded method,
and the `In`'s own fields stay empty, while the schema lists them
(Registration mistakes; M14).

**`PublicPaths()`** (in `pkg/auth`, a method of `auth.Service`; on main
from §2, pkg/auth/service.go:42-44, 85-87)
- Is: `PublicPaths() []string`, the paths sign-in leaves public.
- Inputs: None, because the list is built in `NewService` from the checked
  `auth_resource`.
- Does: returns `/health` followed by `MetadataPaths()`, as a fresh copy
  on every call. The service keeps its own list private, so a caller that
  edits the result changes nothing. A request is on a public path when its
  `r.URL.Path` equals one of them, by the matching rule in "Security".
  `Middleware()` and the **Public-path dispatch** both use this list and
  this test, so a path is public to one exactly when it is public to the
  other. No shared predicate is exported: one list, one field, and A16's
  encoded-path cases fail if either side keys on another field.
- Fails: None, because `NewService` panics on bad config before the list
  exists.
- Bounds: two or three paths: `/health`, and the one or two metadata paths
  in "Routes".
- Applies: with `auth.Service` registered.
- Tests: A11 (the middleware and the copy), A16 (the dispatch).
- Sources: the middleware builds its set from this list
  (pkg/auth/middleware.go:23-28), and `readConfig` builds the list
  (pkg/auth/config.go:72-86).

**`mount`** (in `app/router.go`, called by `NewApp`; on main from §2,
app/router.go:181-215)
- Is: `mount(router *mux.Router, signIn auth.Service) http.Handler`. It
  is not an **`app.Spec` mount** ("Go surface").
- Inputs: the router `newRouter` returns, and the `auth.Service`
  singleton, or nil when none is registered. §3 does not change its
  signature.
- Does: with `signIn` nil it returns `router` itself. With `signIn` set it
  marshals the metadata document once, builds the dispatch's map by
  iterating `signIn.PublicPaths()`, and returns the **Public-path
  dispatch** wrapping `router`. In the map, the entry `/health` gets
  `health`, and an entry that `MetadataPaths()` returns gets the metadata
  document. It adds no metadata route to `router`: they exist only in
  the dispatch.
- Fails: an entry of `PublicPaths()` that is neither `/health` nor a
  metadata path stops startup with `public path <path> has no framework
  handler`, so the dispatch serves exactly what the middleware exempts
  and nothing it cannot answer (A16). It also has a metadata marshal
  panic (app/router.go:188-191), which no test reaches, because
  `ResourceMetadata` holds only strings and string slices
  (pkg/auth/service.go:27-31) and cannot fail to marshal.
- Bounds: runs once, at startup.
- Applies: always. `NewApp` stores the result in `App.inner`, an
  `http.Handler` field (app/app.go:28, 81), and `Handler()` passes
  `this.inner` to `pkghttp.Chain` (app/app.go:103-104).
- Tests: A11, A16 and A18 through `Handler()`.

**`takeMCP`** (in `app/router.go`, added in §3, called first by `NewApp`)
- Is: `takeMCP(routes []interface{}) (*mcpRoute, []interface{})`.
  `mcpRoute` is the unexported entry `app.MCP` returns ("Go surface").
- Inputs: `NewApp`'s routes slice (app/app.go:38).
- Does: finds the entry by its type, as `newRouter` finds a `specRoute`
  (app/router.go:100). It returns a pointer to the entry, or nil when
  there is none, and the routes with the entry removed, in order.
  `NewApp` calls it as its first step, before `resolve` and `newRouter`
  (app/app.go:54, 74), so a mistake in the slice stops startup
  before any service is built.
- Fails: the second-entry panic ("Registration mistakes"; M14).
- Bounds: one pass over the slice, at startup.
- Applies: in §3, with or without an entry.
- Tests: M14 for its panic; C1 for a slice with no entry; M15 for an
  entry between two other routes.
- Sources: `app.Spec`'s entry and how `newRouter` recognises it
  (app/router.go:22-35, 100).

**`mountConnector`** (in `app/router.go`, added in §3, called by `NewApp`
before `mount`)
- Is: a function that adds the connector to the router and returns the
  `*mux.Route` it adds, nil with no entry. Its parameters, in order: `router *mux.Router`; `entry
  *mcpRoute`, the entry `takeMCP` returned, nil meaning none; `signIn
  auth.Service`, nil when none is registered; `log logger.Logger`; and
  `singletons map[reflect.Type]reflect.Value`. The last two are the
  types `injectFields` takes (app/router.go:51), built in `NewApp`
  (app/app.go:42, 54).
- Inputs: the five parameters above.
- Does: with `entry` nil it does nothing and returns nil. With an entry
  it runs the checks in "Registration mistakes", injects each tool set's
  fields with `injectFields`, adds `POST <path>` to `router`, serving
  `mcp.NewHandler`, and returns that route. `NewApp` passes it, with the
  router, to `connectorMatch`, whose result is `App.isConnector` (Fit,
  the `Handler()` row).
- Fails: every connector registration panic in "Registration mistakes"
  except the second-entry one, which `takeMCP` raises, and the
  `SetAuthMiddleware` one, which `NewApp` raises. That includes `app.MCP
  requires auth.NewService in the service list` when `entry` is not nil
  and `signIn` is (M14).
- Bounds: runs once, at startup.
- Applies: in §3, with or without an entry.
- Tests: M14 for its panics; A18 and M15 for the mounted connector; M23
  for the route `Handler()` sends past `TimeoutMW`.
- Sources: `injectFields`'s parameter types (app/router.go:51) and where
  `NewApp` builds them (app/app.go:42, 54).

**Public-path dispatch** (in `app/router.go`, returned by `mount`; served
by `Handler()`; on main from §2, app/router.go:161-179)
- Is: with `auth.Service` registered, a plain `http.Handler`, not a
  `mux.Router`, at the inner end of `Handler()`'s chain, in the router's
  place. It holds a map from each **`PublicPaths()`** entry to that path's
  framework handler, which `mount` binds by iterating the list (**`mount`**,
  "Does"), and the router `newRouter` returns.
- Inputs: the request; **`PublicPaths()`**, read once at startup; the
  router `newRouter` returns.
- Does: it looks up `r.URL.Path` in the map.
  - Not found: the request goes to the router, as today.
  - Found, and the method is `GET`: the path's handler answers.
  - Found, any other method, `HEAD` and an `OPTIONS` that is not a
    preflight included: `methodNotAllowed` writes the `405` problem, with
    the status, headers and body `newRouter`'s method-not-allowed handler
    gives today. That handler sets no `Allow` header, so neither does
    this one.

  `/health`'s handler is `health`, the function `HealthController.GET`
  calls, so `/health` answers exactly as it does today: `200` with an
  empty body. Each metadata path's handler writes the body `mount`
  marshalled. No path is cleaned and no template is parsed, so a metadata
  path holding `//` or `{` is served at exactly that string. The app's
  routes, subrouters, connector and any handler the app sets on its router
  are never consulted for a public path, so no matcher they use (path
  template, `PathPrefix`, `Host`, `Headers`, `Queries`, `Schemes`,
  `MatcherFunc`) can change the answer. While sign-in is registered, an
  app route on a public path is never reached; `app/CLAUDE.md` says so
  (app/CLAUDE.md:35-38).
- Fails: none at request time. Its one startup panic is `mount`'s
  (**`mount`**, "Fails").
- Bounds: one map lookup on `r.URL.Path` for every request; on a public
  path, then a method check and one fixed write (Scaling, "Hot path, per
  request").
- Applies: only with `auth.Service` registered. Without it, `Handler()`
  serves the router, `/health` stays the last route (app/router.go:90),
  and an app route that answers `/health` keeps doing so (goal 8, C1).
- Tests: A16, on main; A18 in §3, for the connector.
- Sources: the middleware lets a public path through by `r.URL.Path` alone
  (pkg/auth/middleware.go:30-35). `newRouter` adds `/health` after every
  app route (app/router.go:90), and before §2's dispatch the metadata
  routes were added after them (app/router.go:157-173 at 64427ab), so an
  earlier route such as `/{slug}` or a catch-all answered those paths
  first. §2's final review reproduced
  `POST /health` reaching a `/{slug}` handler with no token (§2's PR
  description, https://github.com/aghchan/simplegoapp/pull/26, read
  2026-12-03). A startup walk of the router cannot find every such route:
  in gorilla/mux v1.8.1, `Route.Match` returns false with no match error
  when a `Host`, `Headers`, `Queries`, `Schemes` or `MatcherFunc` matcher
  fails (route.go:41-68), so a probe request sees only the routes whose
  conditions it happens to meet.

**Routes**

| Route | Registered when | Caller |
|---|---|---|
| `POST <path>` | an `app.MCP` entry (which requires `auth.Service`) | signed-in user |
| `GET /.well-known/oauth-protected-resource` | `auth.Service` is registered | anonymous |
| `GET /.well-known/oauth-protected-resource<P>` | same, and `P`, the decoded path of `auth_resource`, is neither empty nor `/` | anonymous |

**Percent-encoding.** `P` is the decoded path,
`url.Parse(auth_resource).Path`, so a metadata path is compared in the
same decoded form as `r.URL.Path`.
`<M>` ("Sign-in" below) is built from the escaped path, `EscapedPath()`,
so a client that fetches it sends the escaped form, which the server
decodes to the listed path. For `https://a.example/v1/a%20b`, `P` is
`/v1/a b` and `<M>` ends `/v1/a%20b`. For `https://a.example/v1/a%2Fb`,
`P` is `/v1/a/b`, so both `.../v1/a%2Fb` and `.../v1/a/b` decode to the
listed path and get the document, and `<M>` ends `/v1/a%2Fb`. This is how
main builds them (pkg/auth/config.go:72-77); §3 does not change it.

Another method on these paths gets the `405` problem (app/router.go:47-49,
97):
on the two metadata paths from the **Public-path dispatch**, and on
`<path>` from the router. On `<path>` that happens after the token check,
so without a token the answer is `401`.

**Metadata document.** `200`, `Content-Type: application/json`, body
`{"resource":"<auth_resource>","authorization_servers":["<auth_issuer>"],"bearer_methods_supported":["header"]}`.

**Connector endpoint.** It speaks MCP Streamable HTTP using the SDK's
stateless mode with JSON responses, so no session id is read or set. The
SDK's DNS-rebinding check is off (see "Security"). Every tool sends
`title`, `readOnlyHint`, `idempotentHint` and `openWorldHint: false`.
A `ReadOnly` tool sends `readOnlyHint: true` and `idempotentHint: false`
(owner): go-sdk v1.8.0 always writes `idempotentHint`, with no
`omitempty` since v1.7.0 (mcp/protocol.go:1949-1951, 1978, 1997-2010),
and MCP reads it only when `readOnlyHint` is false (the SDK's comment at
mcp/protocol.go:1975). A tool with `ReadOnly` false sends
`readOnlyHint: false`, and `idempotentHint` and `destructiveHint` from
its `Spec`. `MCPGODEBUG=hintomitempty=1` would drop `idempotentHint:
false`, but `readOnlyHint: false` with it (mcp/protocol.go:1998-2007),
so the framework does not set it.

`pkg/mcp` reads the whole body, up to 256 KiB, before the SDK sees it.

**The front, in order.** `pkg/mcp`'s `ServeHTTP` makes these checks before
the SDK sees the request, and the first that fails decides the answer:

1. A signed-in caller in the context, else the `500` below.
2. A free reader place, else the `503` below. From here on the request
   runs under `pkghttp.Buffered` and its 10 s cut ("The cut and the
   answer").
3. The body read, at most 256 KiB, else `413 request body too large`.
4. The shape scan ("Body shape"), else `413 request body too complex`,
   or `400 request body is not one JSON value` (owner).
5. The batch check ("Batches"), else `400 batches are not supported`.
6. The cut: when it has passed during steps 3 to 5, as with a slow body,
   the request goes no further; `Buffered` has already answered `504`.

Then the SDK runs, under the same cut and into `Buffered`'s buffer, and makes
its own checks in its own order: the protocol version, `Content-Type`,
`Accept`, then the body (mcp/streamable.go:355, 389, 396, 413). So a
`text/plain` body over a shape cap gets the `413`, and a `text/plain`
batch, or one with bytes after its first value (owner), the `400` problem, not the SDK's `415`.

**Body shape.** After the read, and before the SDK sees the body, `pkg/mcp`
scans it once, allocating nothing. It counts the JSON values (each object,
array, string, number, `true`, `false` and `null`; an object's keys are not
values) and the deepest nesting. Depth counts objects and arrays only, as
the SDK's own limit does (internal/json/json.go:46-50): `{"a":1}` is 1
deep and `{"a":[1]}` 2. Over 8,192 values, or deeper than 32: `413`
problem, code `payload_too_large`, detail `request body too complex`, and
the SDK never sees the body. The scan covers the whole body, not only
`arguments`: the SDK decodes every request's `_meta` into `any`
(mcp/shared.go:535-546, called at mcp/streamable.go:1513). The SDK's own
nesting limit is 1,000 (internal/json/json.go:21, 41). A `tools/call`
envelope takes 7 values, so `arguments` can hold about 8,180: a trip
day-plan of about 680 items of 12 values each. The caps are sized by
memory (Scaling, "Memory"). They count values, not decoded bytes: what
a value costs once decoded is the size of the `In` field it fills, which
is the app's (Go surface; goal 10). They are the framework's, not a
measured need: no app's tools are written yet, thetraveler's repository
has no commits, and "Load" gives calls, not sizes (Decisions).

The scan counts structure whatever the syntax (owner). It reads the
body byte by byte, by these rules:

- JSON whitespace, the space, tab, line feed and carriage return, is
  never part of a run and counts nothing.
- A string runs from a `"` to the next `"` that is not escaped, a
  backslash escaping the byte after it. It counts one value unless it is
  in a key's place: the innermost open level is an object, and the last
  of `{`, `}`, `[`, `]`, `,` and `:` read at that level is `{` or `,`.
- A run is a maximal sequence of bytes that are not whitespace, not one
  of `{}[],:` and not `"`. Each run counts one value.
- Each `{` and `[` counts one value and opens a level; a `}` or `]`
  closes one, whichever kind opened it. Depth never goes below zero: a
  closer with no open level closes nothing and counts nothing.
- The first value closes when depth
  returns to 0 after an opener, or when a run or a string ends at depth
  0. After that, any byte that is not whitespace gets `400` problem,
  code `invalid`, detail `request body is not one JSON value`, and the
  SDK never sees the body.

It checks no other syntax and reads every byte until one of these
answers; the first it meets decides. So a body over a cap gets the
`413` whether or not it is valid JSON, such as 40 `[` and nothing else,
or `]]]]` followed by 33 `[`; a valid message followed by `,,,`, by a
second message or by `{"a":1}` gets the `400` problem (owner); and a body under
both caps that the scan reads as one value or none, but that is not
valid JSON, such as `{"a":1,,,}`, an unclosed string or an empty body,
goes on to the SDK's `400`. Without the refusal go-sdk v1.8.0 would
serve the first message and ignore what follows: it decodes one value
and checks for no trailing bytes (internal/json/json.go:40-45,
internal/jsonrpc2/messages.go:186-188, mcp/transport.go:739-757).

**Batches.** A body whose first byte that is not JSON whitespace (space,
tab, line feed, carriage return) is `[` is a JSON-RPC batch. `pkg/mcp`
refuses it after the shape scan and before the SDK sees it: `400`
problem, code `invalid`, detail `batches are not supported`, the shape
`apierror.Invalid` gives. go-sdk v1.8.0 refuses batches itself only when
`MCP-Protocol-Version` is 2025-06-18 or later, and takes an absent header
as 2025-03-26 (mcp/streamable.go:1445-1453), so without the refusal one
request could carry many calls. Claude negotiates 2025-11-25, which has
no batching. So every request carries one message, and one call at most.

**Running tool calls** (owner):

- A running tool call holds a slot. Only `tools/call` takes one: the tool
  wrapper takes it after the arguments pass the schema, and releases it
  when the handler returns. If the response was already cut at 10 s, the
  slot is still held until the handler returns.
- There are 32 slots per instance, and one signed-in subject holds at most
  8 of them. A request carries one call, since `pkg/mcp` refuses a batch
  ("Batches"), so it takes at most one slot. A running call also holds
  its request's reader place (below), so a subject with 8 running calls
  has no place left: its next request gets the place's `503`, and
  `connector busy, try again` comes only from the instance's 32.
- `initialize`, `ping` and `tools/list` take none.
- The release is deferred, so it runs whether the handler returns, errors
  or panics. A subject's count is deleted when it reaches zero (owner).
- The subject is `auth.FromContext`'s. A request with no identity never
  reaches a tool: it is refused before its body is read (below) (owner).

**Requests in progress.** A connector request holds a reader place from
when the token check passes until its answer is written, or cut, and the
SDK is done with it: 40 per instance, 8 per subject. With none free, the
request gets `503` problem, code `unavailable`, detail `connector busy`,
header `Retry-After: 1`, before any of its body is read. Every connector
request takes one, `initialize`, `ping` and `tools/list` included
(owner):

- The release is deferred, so it runs however the request ends: answered,
  over 256 KiB, too complex, a batch, a client that disconnects, the
  server's 15 s read or write timeout (app/app.go:118-119), or a panic.
- The place is released when `ServeHTTP` has returned and the SDK is done
  with the request, whichever is later: a count of two holders,
  `ServeHTTP` and the goroutine `Buffered` starts, both taken when the
  place is, before `Buffered` runs, so that a cut that comes before that
  goroutine starts cannot free the place while the goroutine still needs
  it. The
  handler `Buffered` runs drops the goroutine's hold in a deferred call
  of its own, which runs before `Buffered`'s goroutine recovers and
  signals, so on every path but a cut both holds are gone when
  `ServeHTTP` returns, and only a cut leaves the goroutine's. Tests read
  the counters after `ServeHTTP` returns.
  The SDK's call returns only after the SDK is done with the body's
  message: its stateless handler closes the request's session before it
  returns (mcp/streamable.go:440), and the close waits for running
  handlers (mcp/server.go:2147-2158, internal/jsonrpc2/conn.go:504-509).
  So the place covers the read, the SDK's copies and decodes, the
  arguments' decodes, the handler, the marshal of `Out`, the SDK's
  encoding of the response into `Buffered`'s buffer, and the write of
  the answer to the client. When the response was already cut at 10 s, the
  place is held until the SDK is done: the handler has returned and the
  call's log line is written (M24), or a body still being read has
  ended.
- A subject's count is deleted when it reaches zero.
- A request with no identity is refused before its body is read: `500`
  problem, code `internal`, detail `internal server error`, logged as
  `mcp: request with no signed-in caller`. `app.MCP` always has sign-in in front, so only a handler wired
  by hand can see this.

**The cut and the answer.** The connector is served outside `TimeoutMW`
(Fit, the `Handler()` row), and `pkg/mcp` runs `TimeoutMW`'s own code
inside the reader place: `pkghttp.Buffered(callDeadline, log)`, the
exported function that `TimeoutMW`'s body moves into in §3 (Fit, the
`pkghttp.TimeoutMW` row). So the `504` body, the copy of the buffered
status, headers and body, and the hand-over of a panic are `TimeoutMW`'s
code, not a second copy:

- Once both holds are taken, `ServeHTTP` calls `Buffered`, which derives
  a context from the request's with a deadline 10 s ahead. So the
  connector's 10 s starts when its place is taken, after sign-in: a
  request that waited up to 5 s for the key set ("Sign-in", step 3)
  still gets its full 10 s, up to about 15 s end to end. On other routes
  `TimeoutMW` sits outside the auth slot (app/app.go:109-110), so their
  10 s includes that wait. The duration is an
  unexported package variable, `callDeadline`, 10 s in production, which
  tests set to 100 ms; `pkg/mcp`'s existing `func cut`, which shortens a
  text (pkg/mcp/errors.go:34 at 4961b6d), keeps its name and its job.
  The context goes through the SDK as a context value, and the tool's
  context derives from it, so the tool sees this deadline whatever the
  request's headers say: an `Upgrade: websocket` header, which
  `TimeoutMW` lets through with no cut (pkg/http/middleware.go:157-160),
  changes nothing here, since `Buffered` has no `Upgrade` check (M23).
- `Buffered` runs steps 3 to 6 of the front and then the SDK on its
  goroutine, which writes into its buffer and recovers a panic. When that
  goroutine returns first with no panic, `Buffered` copies the buffered
  status, headers and body to the client. When it returns first with a
  panic, a fault in `pkg/mcp` or the SDK, `Buffered`, which has
  `pkg/mcp`'s logger, logs it as `panic before timeout` with
  `request_id`, `panic_type` and `stack`, in the forms Security gives
  them, never the value, and writes the `500` problem, code `internal`,
  detail `internal server error` (`apierror.Internal`, the body `Recover`
  writes, pkg/http/middleware.go:68). It does not raise the value again,
  so `Recover`, which logs a value and `debug.Stack`, never sees it
  (M10). When the deadline comes first, it writes `504` problem, code
  `timeout`, detail `request timed out` (`apierror.Timeout()`,
  pkg/http/apierror/apierror.go:30), and returns; the SDK's answer is
  dropped when it comes. A panic that comes after the `504` is logged by
  `Buffered` as `panic after timeout`, with the same fields (M10).
- A body still being read when the deadline passes gets the `504` at the
  cut. Its read does not watch the context, so it goes on until its
  bytes arrive or the 15 s read timeout. Once `ServeHTTP` has returned,
  net/http sends the `504` and then closes the body
  (src/net/http/server.go:1700-1716 at go1.25.0), so the next read fails
  and the goroutine drops its hold. The SDK never sees such a body.
- So the answer is written to the client before the place is released.
  A client that reads it costs nothing more. A client that does not read
  holds its place until its write ends, at most until the server's 15 s
  write timeout (app/app.go:118), counted from when its request's headers
  were read; then the write fails and the place is freed. One subject's 8
  places fill first, and its further requests get `503 connector busy`
  until one frees, while other subjects are served (Scaling, "Memory").
- An unexported package variable, `afterSDK func(*http.Request)`, nil
  in production, is called on the SDK's goroutine just after the SDK's
  `ServeHTTP` returns and before that goroutine drops its hold, with the
  request `Buffered` handed that goroutine, so a test can read the
  counters there (M20) or panic there (M10) in its own run. Only
  `pkg/mcp`'s test `TestMain` writes it, once, before `m.Run()`; no
  test writes it (How we'll know it works, "Test setup"). A request
  pays one nil check.

| Request | Response |
|---|---|
| `initialize`, `ping`, `tools/list` | `200`, JSON-RPC result |
| `tools/call`, handler returns a value | `200`, result with `structuredContent` and the same JSON as text |
| `tools/call`, arguments fail the schema (missing, wrong type, unknown field at any level, `arguments` absent) | `200`, result with `isError: true` and the validator's message. The handler does not run and no slot is taken. |
| `tools/call`, arguments that fail to decode into `any`, before the schema check (such as a number out of `float64`'s range, `1e400`), or pass the schema but fail to decode into `In` (such as `3.0` for an `int` field, which the schema's `integer` accepts) | `200`, result with `isError: true` and a text `pkg/mcp` writes itself (owner), for both decodes. From a `*json.UnmarshalTypeError` on the error's chain: `invalid arguments: <path> must be <type>`, such as `invalid arguments: stop.kind must be an integer`, where `<path>` is the error's `Field`, the path of JSON names encoding/json records, with an embedded struct's Go field name for a promoted field (src/encoding/json/decode.go:729-738 at go1.25.0), and `<type>` is the JSON type the Go kind takes: `an integer`, `a number`, `a string`, `a boolean`, `an array` or `an object`, through pointers. A number out of the Go type's range, such as `300` for a `uint8`, gets the same text. With an empty `Field`, the text is `invalid arguments`: so every failure of the decode into `any`, whose error has no field (src/encoding/json/decode.go:838-846 at go1.25.0), and an `In`'s own `UnmarshalJSON` returning such an error. An `mcp.Errorf` on the chain, from an `In` field's own `UnmarshalJSON`, is sent as a handler's is, cut at 1 KiB. Anything else: `invalid arguments`. Never the decoder's own text, which quotes the literal and names Go types. Logged with outcome `invalid arguments`, as a schema failure is. The handler does not run and no slot is taken. |
| `tools/call`, a panic while the arguments are decoded: into `any`, in the schema check, or into `In`, where an `In` field's own `UnmarshalJSON` runs | `200`, `isError: true`, text `internal error`, logged as a panic in the handler is (Security, "Logs and errors"). The handler does not run, no slot is taken, and the process keeps serving. The decode runs on the SDK's goroutine, which `Recover` cannot reach (Failure and rollback), so `pkg/mcp` recovers it. |
| `tools/call`, no free slot (the instance's 32 are taken; a request carries one call, and a caller holding 8 has no reader place left, so its next request gets the `503` below instead) | `200`, `isError: true`, text `connector busy, try again`. The handler does not run. |
| `tools/call`, handler returns `mcp.Errorf(...)` | `200`, `isError: true`, text is that message, cut at 1 KiB |
| `tools/call`, handler returns any other error, its `Out` fails to marshal or panics while marshalling, or the handler panics | `200`, `isError: true`, text `internal error`. Logged as in "Security". |
| `tools/call`, handler returns a value and an error | the error's row |
| `tools/call`, the result's JSON over 256 KiB | `200`, `isError: true`, text `result too large` |
| `tools/call`, unknown tool | `200`, JSON-RPC error `-32602` |
| Any other MCP method | the SDK's default answer (an empty list for `resources/list`) |
| Body over 256 KiB, with or without `Content-Length` | `413` problem, code `payload_too_large`, detail `request body too large` |
| Body over 8,192 JSON values or nested deeper than 32 ("Body shape"), whether or not it is valid JSON | `413` problem, code `payload_too_large`, detail `request body too complex`. The SDK never sees the body, and `pkg/mcp` logs no tool call. |
| Body under both shape caps with a byte other than whitespace after its first JSON value, such as a message followed by `,,,` or by a second message ("Body shape"; owner) | `400` problem, code `invalid`, detail `request body is not one JSON value`. The SDK never sees the body, and `pkg/mcp` logs no tool call. |
| Body under both shape caps whose first byte that is not whitespace is `[`, a JSON-RPC batch ("Batches") | `400` problem, code `invalid`, detail `batches are not supported`. The SDK never sees the body, and `pkg/mcp` logs no tool call. |
| No reader place free, or the caller already holds 8 | `503` problem, code `unavailable`, detail `connector busy`, header `Retry-After: 1` |
| Any request with no identity in the context | `500` problem, code `internal`, detail `internal server error`, before the body is read. Logged as `mcp: request with no signed-in caller`. |
| A panic on the goroutine `Buffered` starts, outside the tool wrapper, before the cut (a fault in `pkg/mcp` or the SDK) | `500` problem, code `internal`, detail `internal server error`, written by `Buffered`. Logged as `panic before timeout` with `request_id`, `panic_type` and `stack`, never the value; `Recover` logs nothing. |
| Body under both shape caps that is not a JSON-RPC message, and not a batch | `400`, the SDK's plain-text body |
| `Accept` without both `application/json` and `text/event-stream` | `400`, the SDK's plain-text body |
| `Content-Type` other than `application/json`, on a body that passes the front ("The front, in order") | `415`, the SDK's plain-text body |
| `MCP-Protocol-Version` the SDK does not support | `400`, the SDK's plain-text body |
| Handler still running 10 s after the request's place was taken, or a body still being read then | `504` problem, code `timeout`, detail `request timed out` (pkg/http/apierror/apierror.go:30), from `pkghttp.Buffered`, which `pkg/mcp` runs inside the place ("The cut and the answer") |

The SDK's plain-text rows were observed with go-sdk v1.8.0 in a throwaway
test. They come from its stateless handler, mcp/streamable.go: the body at
:413, `Accept` at :396, `Content-Type` at :389 and the protocol version at
:355. They are the transport's answers, not this app's contract.

**Sign-in.** When `auth.Service` is registered, these checks run in order
on every path except `/health` and the metadata paths. The first that
fails decides the response.

1. Exactly one `Authorization` header, in the form `<scheme> <token>`, with
   the scheme `Bearer` in any case. The token is not empty, contains no
   space, and is at most 8,192 bytes. Failure: `401` problem, code
   `unauthorized`, detail `authentication required`, header
   `WWW-Authenticate: Bearer resource_metadata="<M>"`.
2. Unverified checks on the token: three dot-separated segments with a
   JSON header and payload, an `alg` of `RS256` or `ES256`, a non-empty
   `kid`, and claims that pass the claim checks in "Security". Failure:
   `401` problem, detail `invalid token`, header
   `WWW-Authenticate: Bearer error="invalid_token", resource_metadata="<M>"`.
3. The key for `kid`, by the key-set policy in "Scaling". There is no key
   held and none can be fetched now: `503` problem, code `unavailable`,
   detail `sign-in service unavailable`. Keys are held but none matches, or
   the key's type does not match `alg`: step 2's `401`.
4. The signature, then the claim checks again on the verified token.
   Failure: step 2's `401`.

`<M>` is the origin of `auth_resource`, then
`/.well-known/oauth-protected-resource`, then `P` in its escaped form
("Routes", "Percent-encoding"). A request with no token
or a malformed token never gets `503`, so discovery works while the key
set is down. A path that matches no route is not public, so without a
token it gets `401`, not `404`.

## Data model and migrations

None. `pkg/auth` keeps verification keys in memory and `pkg/mcp` keeps no
state between requests. Users and their data are each app's tables.

## Scaling

**Load.** thetraveler: 10 signed-in users, 100 tool calls an hour in a
planning session, a peak of 2 requests a second. The framework parts are
held to 10 times that peak, 20 requests a second, on one instance. The
instance is assumed to have 512 MiB of memory, with `GOMEMLIMIT=400MiB`
set (Infrastructure, "Host memory"; owner).

| Bound | Value |
|---|---|
| Connector request body | 256 KiB, 8,192 JSON values, 32 deep |
| Tool result JSON | 256 KiB |
| Running tool calls | 32 per instance, 8 per subject |
| Connector requests in progress (reader places) | 40 per instance, 8 per subject |
| Heap held by connector requests in progress | 40 × the app's heaviest request shape, live; for the framework's B2 shapes 152.8 MiB live, a share of at most 305.6 MiB of the heap goal, and 318.4 MiB with B2's baseline, under `GOMEMLIMIT` 400 MiB ("Memory") |
| Tools per endpoint | 64 |
| `mcp.Errorf` message | 1 KiB |
| Bearer token | 8 KiB |
| Key-set response | 64 KiB |
| Key fetches | 1 started per 10 s per instance |

**Hot path, per request.**

- Public-path dispatch, with sign-in registered: every request pays one
  map lookup on `r.URL.Path`. A request on a public path then pays a
  method check and one fixed write, with no I/O; the metadata body is
  prebuilt. B1 measures the connector, not this, and no benchmark is
  added for it (Decisions).
- Sign-in: parsing, one signature check, no outbound call while the key
  is held.
- With a connector, `Handler()` tries the connector's route on every
  request, and the router's `Match` on a request that route matches, to
  choose whether `TimeoutMW` applies (Fit, the `Handler()` row).
- Connector: one bounded body read; one scan of the body for its values,
  its depth and any byte after its first value (that last by the owner's
  ruling) (0.12 to 0.29 ms for
  256 KiB, nothing allocated; B1's scan case); a look at
  its first byte for a batch; the SDK's two further reads and copies of
  it ("Memory"); the SDK's per-request server session (stateless mode);
  two JSON-RPC decodes of the body by the SDK, one in
  `ephemeralConnectOpts`, which looks for `initialize`, and one in
  `servePOST` (mcp/streamable.go:485, 1439), each decoding every message
  (mcp/transport.go:739-757); a decode of the arguments into `any`; one
  schema check; a decode into `In`; the handler; two encodes of the
  result (structured and text); and the copy of the answer from
  `Buffered`'s buffer to the client.
- The call's log line, after the handler returns and before the SDK
  encodes the result, while the request holds its place
  (pkg/mcp/call.go:54-55, `logCall` :121-137 at 4961b6d). It goes
  through `pkg/logger`, zap's production logger
  (pkg/logger/service.go:16-22 at 396643b), whose `stderr` sink zap
  wraps in one mutex (`Open` and `CombineWriteSyncers`, zap v1.28.0
  writer.go:50-56, 97) held across the write (zapcore/write_syncer.go:
  64-68). The app builds one logger (app/app.go:42) and hands it to
  every service, so `RequestLogger`'s line on every route
  (pkg/http/middleware.go:109-116) takes the same mutex. So a call
  pays one encode and one `write(2)`, serialized with every other line
  the app writes. An `ok` line was 187 bytes in a probe. An
  Error-level line also carries zap's stacktrace of the logging
  goroutine, which zap's production config adds at Error and above
  (zap config.go:275-280). That goroutine is the SDK's handler
  goroutine, so its depth is set by the framework's and the SDK's code,
  not by the client or the handler: 13 frames, from `pkg/logger`
  through `pkg/mcp`'s wrapper and go-sdk v1.8.0 to
  `jsonrpc2.(*Connection).handleAsync`, 2,177 bytes of a 2,458-byte
  line (probe at 4961b6d, scratchpad/r17/r24-probe, a tool returning an
  error through a real listener behind sign-in and `RequestLogger`).
  File paths are most of those bytes and depend on where the binary was
  built; §3's wrapper may move the depth by a frame or two. zap's
  production config also samples: past the first 100 lines of one
  level and message in a second, it writes every 100th (zap
  config.go:157-169), so above 100 calls a second of one level and
  message most
  calls pay the sampler's check and no encode or write. At the 20
  requests a second held here every line is written (Security, "Logs
  and errors").
- The framework makes no query.
- Measured in the throwaway test of "Memory", through sign-in with an
  RS256 token and `GOMAXPROCS=1`, one request took 0.17 ms for a small
  `tools/call` and 0.19 ms for `tools/list`; at the caps, 26.5 ms with
  8,191 values, allocating 13.8 MB, and 27.7 ms with a 256 KiB body and
  a 256 KiB result, allocating 18.1 MB. The throwaway test did not
  record which logger it used, so whether these include the log line is
  unknown. B1 re-measures each of these four figures with the
  production logger, and the scan's above, at the merged code, one case
  each, and adds the small call with an ES256 token; its output goes in
  the PR beside these figures (How we'll know it works). B2 measures the
  memory. The dispatch's cost is stated above and not measured
  (Decisions).

**Memory.** It is held against the host as the heap the collector lets
grow to, its goal, not as live bytes: at the default `GOGC=100` the goal
is about twice the live heap, and the runtime takes some memory beside
it. Reader places bound every connector request from its token check
until its answer is written, or cut, and the SDK is done with it (API
contract, "Requests in progress" and "The cut and the answer"), and the
body-shape caps bound what one request can make the framework and the
SDK hold ("Body shape"). The figures below were measured at 4961b6d,
§3's branch, in a throwaway test that drove the connector behind sign-in,
with a copy of `pkg/mcp` changed as "API contract" says: 40 places held to
the end, the body scanned, batches refused, and a copy of `TimeoutMW`'s
cut and buffer, which `Buffered` will be, and re-measured for revision
19. B2 commits the per-request and full-places
measurements ("How we'll know it works"). B2's figures, and an app's
`Bound()`, are taken with `mcptest`'s discarding logger, so they leave
out the per-call log line. It is written while the call holds its
place, but at most one line a place is being built, under 8 KiB, so
40 of them are under 0.4 MiB (an estimate; API contract, "Go
surface").

- **Reading.** `pkg/mcp` reads the body with `io.ReadAll`, which grows
  its buffer as bytes arrive. A 256 KiB body ends in a buffer of 278,528
  bytes, after 1,186,048 bytes allocated in all, and at most 499,712
  bytes are live at once: the last two buffers, during the last copy. A
  buffer sized from `Content-Length` would not help a chunked body, which
  has none. The SDK then reads and copies the body twice more, each read
  growing a buffer the same way (go-sdk v1.8.0, mcp/streamable.go:478 and
  :1422).
- **One request at its peak.** The most heap one request held live at
  once, sampled with `GOGC=1`, for each shape B2 names:
  - `both`, a 256 KiB body of escaped quotes and a result of 131,066
    quotes, whose JSON fills the 256 KiB result cap: 3.82 MiB, the most
    of any shape measured. It holds the body's copies and the result's:
    `Out` marshalled, copied as text, encoded by the SDK with each quote
    escaped, and buffered by `pkg/mcp` as a 786,516-byte answer;
  - `result`, a small body and the same result: 3.29 MiB;
  - `values`, 8,191 values (4,091 one-key objects and a string filling
    the 256 KiB) decoded into a slice whose element is 8 bytes, a
    pointer to an `int`, about 8 bytes of decoded `In` for each JSON
    value: 2.55 to 2.92 MiB;
  - `args`, a 256 KiB body of escaped quotes and an empty `Out`: 1.62 to
    1.68 MiB;
  - an answer waiting for a client that does not read: 0.99 to 2.20 MiB
    each, measured over 8 at once;
  - without the caps, 87,349 empty objects held 7.84 MiB and 32,756
    one-key objects 14.44 MiB, and a `_meta` nested 994 deep grew the
    goroutine's stack by 2.00 to 2.53 MiB on top of the heap.

  These include the decoded `In` and `Out`. What a handler allocates
  beyond them is the app's.
- **The app's `In`.** What the decoded `In` holds depends on the app's
  types: each JSON value can fill a whole element of a slice or map, and
  `{}`, one value, fills a whole struct element. 8,183 `{}` in a
  24,645-byte body, 8,191 values and 5 deep, under both caps, decoded
  into a slice of a 320-byte struct of 24 optional fields, an itinerary
  stop, held 4.17 MiB (`GOMAXPROCS=1`) to 5.32 MiB (4) at its peak,
  against 0.67 to 0.73 MiB for the same body into the 8-byte element; 32
  handlers holding that `In` together held 96.1 MiB live, 3.00 MiB each,
  with a heap goal of 195.1 to 195.2 MiB. At 40 × 5.32 MiB the places
  would hold 212.8 MiB live, a heap goal of about 438.4 MiB with B2's
  baseline, past the limit. This is the worked example of what each app
  checks before it deploys: B2's measurement over its own tools,
  with `mcptest.RequestHeap` over the bodies `mcptest.Heaviest` builds,
  whose `values` rule makes exactly this body of `{}` (API contract, "Go
  surface"), and goal 10 is 40 × its heaviest shape. `pkg/mcp/CLAUDE.md` tells tool
  authors to keep a slice's or map's element small, moving optional
  parts behind a pointer field; a slice of pointers does not help, since
  `{}` still makes a whole element.
- **At any request rate.** At most 40 requests hold places, so with the
  framework's shapes they hold at most 40 × 3.82 MiB, 152.8 MiB, of the
  framework's and the SDK's data live, plus what handlers allocate. The
  collector lets the heap grow to about twice that, 305.6 MiB: the
  connector's share of the heap goal. With the baseline B2 measures in
  the same run, 12.3 to 12.8 MiB taken from the OS
  (`/memory/classes/total:bytes`) before the first request, the bound is
  318.4 MiB, 81.6 MiB under the 400 MiB `GOMEMLIMIT` (Infrastructure,
  "Host memory"), room for about 40 MiB of an app's own live heap, and
  193.6 MiB under the host's 512 MiB. B2 holds the framework to this:
  `PeakLive` at most 3.82 MiB, `GoalPeak` at most 305.6 MiB plus
  `Baseline`, and `Heap.Bound()` (2 × 40 × `PeakLive` + `Baseline`) at
  most 400 MiB; 40 × `PeakLive` is the product of the first, not a
  comparison; `OSPeak` and the resident set are evidence (How we'll know
  it works, B2). For an app, the share is 40 × its own heaviest shape
  and the baseline its own process's, with its services, both from B2
  run over its tools (goal 10). The share is what `pkg/mcp` holds: it
  writes the answer before its place is freed, and refuses a batch, so
  one place holds one call. Outside it are the request headers, which
  net/http reads and keeps for the whole request before any place is
  taken, the open connections, and the kernel's send buffers ("What
  breaks first", and the last bullet below); they are the `pkg/http`
  server-limits design's (Non-goals) **(owner)**.

Measured with `GOMAXPROCS` of 1, 2 and 4 and `GOMEMLIMIT=400MiB`, except
where a bullet says otherwise:

- At the 20 requests a second this section holds the framework to, half
  `both` and half `values`, from 16 subjects for 10 s: a heap goal of
  14.7 to 16.9 MiB, and at most 25.1 MiB taken from the OS.
- Offered 1,000 requests a second the same way, which kept all 40 places
  full and answered most requests `503`: a heap goal of 180.1 to 195.3
  MiB, at most 97.4 MiB live, and at most 214.3 MiB from the OS. Without
  the limit: 178.9 to 190.0 MiB, and at most 222.5 MiB from the OS. The
  collector took 3.8 to 7.1% of the CPU.
- Every place full (B2), from 5 subjects: 8 places holding answers for
  clients that do not read and 32 handlers returning `both` together,
  over 9 runs: a heap goal of 118.9 to 164.2 MiB, at most 81.9 MiB live
  (the peak of `/gc/heap/live:bytes` while every place was full, which
  `mcptest.Heap` has no field for; evidence, under 40 × the heaviest
  shape's 3.82 MiB),
  128.9 to 165.5 MiB taken from the OS by Go's own count
  (`/memory/classes/total:bytes`), and a resident set that peaked at
  135.0 to 172.9 MiB (`VmRSS` and `VmHWM` in /proc/self/status, a Linux
  figure that B2 reads itself and `mcptest.Heap` leaves out), from
  11.6 to 12.2 MiB before the test. Go's count before the first request
  was 12.3 to 12.8 MiB, the baseline above.
- 300 clients that never read, from 16 subjects, sending `both` at 20
  requests a second over sockets with 16 KiB send buffers, with
  `GOMAXPROCS=4` and no limit: the 40 places were full after
  1.96 s and each was held until the server's 15 s write timeout ended
  its write, a heap goal of at most 74.3 MiB and 85.2 MiB from the OS.
  From one subject, its 8 places were full after 360 ms and held until
  15.35 s, while other subjects were served, with a heap goal of 23.6
  MiB.
- The same 300 clients over the loopback's default buffers
  (`net.ipv4.tcp_wmem` 4096 16384 4194304), with `GOMAXPROCS=4`: the
  kernel took each 786,516-byte answer whole, so each write returned at
  once, at most 2 to 6 places were held at a time, and the answers
  waited in the kernel. TCP socket memory (/proc/net/sockstat) rose by
  227.1 to 230.6 MiB, about 0.77 MiB a connection, and by the same with
  the clients' receive buffers at 4,096 bytes, so it is the server's
  send side; the heap goal peaked at 22.2 to 44.4 MiB and the resident
  set at 36.5 to 59.6 MiB. Those bytes are outside the Go heap, the
  limit and the places, and a host that charges socket memory to the
  process's container, as cgroup v2 does, counts them. Only a cap on
  open connections bounds them, which is the `pkg/http` server-limits
  design's (Non-goals) **(owner)**.

Revision 17's figures, for comparison: with 64 places and `TimeoutMW`
holding each answer after `pkg/mcp` returned, 300 such clients held 432.5
MiB of heap at 20 requests a second, and at 4961b6d as built, where the
place ends with the read and there are no caps, 87,349 empty objects at
20 requests a second took the heap past 1.9 GiB with `GOMAXPROCS` of 1 or
2. The 112 MiB between the limit and the host's 512 MiB is for what Go
does not count, such as the binary: in B2 the resident set peaked at
most 172.9 MiB, against Go's own 165.5 MiB. The kernel's send buffers
grow with open connections, as above, and are not covered by it.

**Concurrency.**

- Slots bound live tool-handler goroutines to 32. A handler that ignores
  its context keeps its slot and its reader place until it returns.
- The per-subject limits of 8 keep one account from taking every slot or
  every reader place. Several accounts together still can, which follows
  from open sign-up (owner).
- Services are singletons, and the tool list is built at startup and never
  written again.
- `pkg/mcp`'s shared state is the slot and reader counts, two counters
  and two maps from subject to count, under one mutex, and the
  measurement hook, `measure.Current`, an `atomic.Pointer` every tool
  call loads once, nil in production (API contract, "Go surface"). A
  subject's entry is deleted at zero (owner), so the maps hold only
  subjects with a request in progress: at most 32 and 40 entries. They
  are per instance, so instances scale side by side. The hook is set
  only inside a test's `mcptest.RequestHeap`; its result hold is under
  its own mutex, and its read of the reader count takes `pkg/mcp`'s.
- `pkg/mcp/internal/shape` and `pkg/mcp/internal/wire` hold no state
  and no package variable: `Check` builds what it returns on each call,
  so `Heaviest` and startup can call it at once.
- `pkg/http`'s `afterBuffered` and `pkg/mcp`'s `afterSDK` are nil in
  production. Each package's test `TestMain` writes its variable once
  before any test runs, and every later access is a read, so neither
  has a guard (How we'll know it works, "Test setup").

**Key set** (`pkg/auth`, hand-written over jwkset's parser):

- **Fetch.** `pkghttp.GetBytes` of `auth_jwks_url`, with a 5 s deadline
  and a body of at most 64 KiB. The status must be `200`. Redirects are
  refused, so a `3xx` is a failed fetch.
- **A usable key.** RSA of at least 2,048 bits, or EC P-256. A non-empty
  `kid`. `use` absent or `sig`. `alg` absent, or `RS256` for RSA and `ES256`
  for EC. Other keys are ignored.
- **A failed fetch.** Too large, not `200`, malformed, or no usable key. On
  failure the held keys are kept.
- **When a fetch is wanted.**
  - No keys are held, on demand.
  - A token's `kid` is not held while other keys are, on demand.
  - The last success is more than an hour old: in the background, while the
    request is answered from the held keys.
- **When a fetch starts (owner).** At most one starts every 10 s per
  instance, whatever wants it, and every attempt counts, failed or not.
  When no fetch is running and the last one started under 10 s ago, a
  wanted fetch does not start: on demand, the request gets `503` with no
  keys held, or `401` for an unknown `kid`; in the background, it waits for
  a later request.
- **One fetch at a time.** A request that wants a fetch while one is
  running waits for it, at most 5 s (owner). When the fetch ends, or the
  request's own 5 s pass first, it is judged on the keys held then, as
  step 3 of "Sign-in" says (owner):
  - its `kid` is held: the signature is checked
  - no keys are held: `503`
  - keys are held but none matches: `401`

  At first startup, or just after a rotation, concurrent requests share
  one fetch and all succeed when it does.
- **Locking.** No lock is held during the HTTP call. The key map is swapped
  under a write lock held only for the swap, and verification reads under
  a read lock.
- **Startup** fetches nothing and never waits.
- **Testing.** Time comes from an unexported clock field, `time.Now` in
  production, which the package's own tests replace; the 10 s spacing and
  the hour run on it. The 5 s fetch deadline and the 5 s wait come from an
  unexported duration field, 5 s in production, which K5 and K10 set to
  200 ms. No K test waits for seconds.

So at any request rate, with any tokens, an instance makes at most 8,640
fetches a day. A forged token with a random `kid` can delay picking up a
rotated key by at most 10 s.

**What breaks first.** Today, before the `pkg/http` server-limits
design, memory, through request headers, which this design does not
bound (Non-goals) **(owner)**. `Run`'s server sets no
`MaxHeaderBytes` and no `ReadHeaderTimeout` (app/app.go:115-120), so
net/http reads up to its default 1 MiB of headers a
request, plus 4,096 bytes (src/net/http/server.go:931-942 at go1.25.0),
and parses them with no memory limit, one map entry a line
(src/net/textproto/reader.go:501-503, 510-590), before sign-in and
before any place. Measured with the server built as `Run` builds it and
the revision 18 copy of `pkg/mcp`: one connection that sent 1,039,996
bytes of 166,428 short header lines and never ended them held 15.1 MiB
live until the 15 s read timeout. 24 such connections, with no token,
held 362.4 MiB more live and took 409.6 MiB from the OS by Go's count
(`/memory/classes/total:bytes`), with `GOMEMLIMIT=400MiB` and
`GOMAXPROCS=1`; 34 held 520.2 MiB live and took 571.8 MiB, past a
512 MiB host. Signed in, such headers stay live for the whole request:
one subject's 8 places held 120.9 MiB more, 15.12 MiB a place, and took
158.1 MiB more from the OS, and 40 places from 5 subjects held 604.6
MiB live and took 879.1 MiB, against 1.0 MiB more for 40 without the
lines. Headers of about
16 KB held 0.26 MiB a place, 10.5 MiB more for 40. So about 34
anonymous connections exhaust a 512 MiB host whatever this design does,
and that design, which caps header size and time and open
connections, gates public use of any app built on this design.

Within what this design bounds: slow handlers. At 20 requests a second,
handlers slower than 1.6 s fill the 32 slots, and further calls get
`connector busy, try again`. With fewer than four subjects calling, the
per-subject limit is reached first: a running call also holds a reader place, so a
subject's ninth request in progress gets `503 connector busy`. Next come
the 40 reader places, which every request in progress holds until its
answer is written: callers that send bodies slowly, slow handlers,
clients that do not read their answers and a CPU that falls behind all
fill them, and further requests get `503 connector busy`; one subject can
hold 8 of them, each for up to the 15 s write timeout when its client
does not read. Within the connector's share, memory does not run out
first: requests holding places hold at most 40 × the app's heaviest
shape, 152.8 MiB live for the framework's, a heap goal of at most 318.4
MiB under the 400 MiB `GOMEMLIMIT`, at any request rate, clients that
never read included ("Memory").

A blocked log sink fills the places, and then parks every request on
every route. Each call writes its line while it holds its place, under
the logger's one mutex (Scaling, "Hot path, per request"), with no
deadline. If stderr blocks, as a full pipe to the host's log collector
does, the first write waits in `write(2)` holding the mutex, every later
line waits on the mutex, and each call waiting holds its place. Lines
zap's sampler drops take no lock, but at 20 a second none is dropped
(Security, "Logs and errors"), so the 40 places fill after 40 tool
calls, about 2 s at the load above. The 10 s cut does not free them:
`Buffered` writes the `504`, but the place stays held until the SDK is
done, and the SDK's goroutine is the one waiting (API contract,
"Requests in progress"; M24). Further connector requests get `503
connector busy`.

In an app, none of these answers reaches its client while the sink stays
blocked. `RequestLogger` wraps every route, outside sign-in, `TimeoutMW`
and `pkg/mcp` (app/app.go:103-110 at 396643b), and writes its `request`
line after `next.ServeHTTP` returns (pkg/http/middleware.go:104-116),
through the same logger and mutex. So every request on every route, the
connector's `504`s and `503`s and every `401` included, writes its
answer and then parks its goroutine at that line, with no deadline,
since the 15 s write timeout ends a write, not a handler goroutine, and
with nothing counting them. A small answer, such as a `503` or `401`
problem, waits in net/http's response buffer, which is sent when the
handler returns, so its client gets nothing until the sink drains or the
client's own timeout passes (probe, scratchpad/r17/r25-probe/park,
go1.25.0: a handler that wrote a `503` and then blocked gave its client
no response in 1 s, re-run in the reply pass with the same result). M24
serves `pkg/mcp` alone, with no `RequestLogger` in front, so its client
does get the `504`s and the `503`: it checks the connector's part, the
places and the refusals, and not what an app's client sees.

What one parked request holds: its goroutine and stack, its
`*http.Request` with its headers, and its connection's buffers. In the
same probe, with `GOMAXPROCS=1`, a bare net/http server whose handler
wrote a `503` and blocked took 5,000 requests with about 1 KB of
headers, each on its own connection: 14.6 KiB live a request, about 4
KiB of it goroutine stack, and about 20 KiB a request from the OS by
Go's count. The app's middleware chain is deeper than the probe's one
handler, so its stacks may be larger, and the figures below are
estimates from the probe, not measured on the app. Larger headers hold
more: about 0.26 MiB a request at 16 KB, and 15.1 MiB at 1 MiB of header
lines (above). At 20 requests a second with ordinary headers, at about
20 KiB each: after 1 minute blocked, 1,200 parked requests and about 23
MiB; after 1 hour, were it still running, 72,000 and about 1.4 GiB.
The 40 held places count too. At their worst they hold 40 × `PeakLive`,
152.8 MiB live for the framework's B2 shapes; for an app, 40 × its own
`PeakLive`, half of its `Bound()` less its baseline. With that and the
12.8 MiB baseline, the parked requests have (400 − 12.8 − 152.8) MiB,
234.4 MiB, before the 400 MiB limit: about 12,000 of them, some 10
minutes at 20 a second. A 512 MiB host kills the process past about
17,700, some 15 minutes in. At 10 times the load, 200 a second, that is
about 60 s and 90 s; at the 1,000 a second the "Memory" bullets offer,
about 12 s and 18 s. These are the worst case. A place whose call waits
in the log write may hold less than its share: the handler has
returned and the SDK has not yet encoded the result, so what is still
live is the request's copies the SDK keeps, the result as marshalled
and as text, and no buffered answer yet. That has not been measured,
so the figures keep the full share. All of them are estimates.

So under a blocked sink, what ends the process is memory outside the
places and outside `Bound()`, held by requests parked at
`RequestLogger`, as on any app built on the framework today; the
connector's own share stays its 40 places. Bounding the write, so that
it drops and counts a line instead of blocking, is the `pkg/http`
server-limits design's (Non-goals, "Server-wide limits") **(designer's
call, extending the owner's Q8 ruling)**.

No cache, queue or table is added.

## Infrastructure and dependencies

**Libraries**, pinned in `go.mod`:

| Library | Version | For |
|---|---|---|
| `github.com/modelcontextprotocol/go-sdk` | v1.8.0 | the MCP server. Not in `go.mod` on main; §3 adds it as a direct requirement. It needs Go 1.25.0, which `go.mod` already states (go.mod:3). |
| `github.com/golang-jwt/jwt/v5` | v5.3.1 | token parsing and checks. A direct requirement since §2 (go.mod:10 at 396643b), since `pkg/auth` imports it. go-sdk v1.8.0 requires the same v5.3.1 (its go.mod), so §3 changes no line for it. |
| `github.com/MicahParks/jwkset` | v0.11.4 | parsing a key set into keys (`JWKSMarshal.JWKSlice`, `JWK.Key`). A direct requirement since §2 (go.mod:6). Fetching and caching are `pkg/auth`'s own code, over `pkghttp.GetBytes`. |
| `github.com/google/jsonschema-go` | v0.4.3 | required by go-sdk: inferring and checking tool schemas. Not in `go.mod` on main; §3 adds it as a direct requirement, since `pkg/mcp` imports it (go.mod at 4961b6d). |
| `github.com/segmentio/encoding` | v0.5.4 | required by go-sdk: JSON encoding. §3 adds it, indirect. |
| `github.com/segmentio/asm` | v1.1.3 | required by segmentio/encoding. §3 adds it, indirect. |
| `github.com/yosida95/uritemplate/v3` | v3.0.2 | required by go-sdk: resource templates, unused here. §3 adds it, indirect. |

Every app built on the framework links all seven once §3 lands, because
`app` imports `pkg/auth` and `pkg/mcp` (owner); jwt and jwkset it has
linked since §2. go-sdk's other requirements (`golang.org/x/oauth2`,
`x/sync`, `x/sys`, `x/time`, `x/tools`) are already in `go.mod` at the
same or newer versions (go.mod:19, 125-129 at 396643b).

**Service: WorkOS AuthKit**, the hosted sign-in service. This repo's tests
never call it; they sign tokens with `pkg/auth/authtest`. An app that
registers sign-in needs a WorkOS environment with three settings:

- Client ID Metadata Document enabled
- a Resource Indicator equal to its `auth_resource`
- public sign-up on (owner)

The setup steps are in https://workos.com/docs/authkit/mcp.

- **Unit price.** $0 for the first 1,000,000 monthly active users, then
  $2,500 a month for each further million. Staging environments are free
  (https://workos.com/pricing).
- **Total.** At 10 users the monthly total is $0, and the free allowance is
  100,000 times the expected use.
- **Not used.** A custom domain ($99 a month).
- **Limits.** Hosted AuthKit allows 1,000 reads per 10 s per environment
  (https://workos.com/docs/reference/rate-limits). Key-set fetches stay at
  or under 1 every 10 s per instance.
- **A card at sign-up.** WorkOS's pricing page doesn't say whether one is
  required. The owner checks when creating the account. If WorkOS asks for a
  card, this design switches to another hosted provider before any code
  (owner).

**Hosting.** This design adds no host and no database. It adds one host
cost that grows with calls, the log volume ("Log destination"). The
app's host and Postgres are chosen, priced and limited in thetraveler's
part 3 hosting design, which must pick a host of at least 512 MiB, this
design's precondition (owner; "Host memory"); the database must accept
TLS. A host that sleeps when idle starts up
before the app sees the request, so a cold start does not count against
the 10 s timeout. Nor does the key-set fetch a restarted process makes
on its first signed-in request, on the connector: its 10 s starts when
the request's place is taken, after sign-in ("The cut and the answer").
On other routes `TimeoutMW`'s 10 s includes that wait.

**Host memory** (owner). A host that serves a connector has at least 512
MiB of memory and sets `GOMEMLIMIT=400MiB` in its environment, beside
`ENV=PRODUCTION`. Go's runtime reads the variable at startup, so no
config key is added. With it, the collector works harder as the heap
nears 400 MiB instead of letting it grow toward the host's limit. At the
bound, with the framework's B2 shapes, requests in progress hold 152.8
MiB live, a share of 305.6 MiB of the heap goal, 318.4 MiB with B2's
baseline (Scaling, "Memory"), so the collector does not need to: the
limit guards against what an app's own handlers, services and `In` types
add, which B2 over the app's tools measures (goal 10). The 112 MiB
between the limit and the host's 512 MiB is for what Go does not count,
such as the binary: in B2 the resident set peaked at most 172.9 MiB,
against Go's own 165.5 MiB. The kernel's send buffers for clients that
do not read, about 0.77 MiB a connection with default buffers, grow with
the number of open connections, which the `pkg/http` server-limits
design bounds (Non-goals) **(owner)**. In production a connector does
not start without a memory limit: `mountConnector` panics when
`debug.SetMemoryLimit(-1)` returns `math.MaxInt64` ("Registration
mistakes"; D6). A limit above what the host has cannot be seen from
inside the process, so it is not checked; the host's size is checked
where it is chosen. §3 adds the rule to `docs/BEST_PRACTICES.md` §4,
which is where an app owner learns it. This rule adds no host cost: the
host is chosen and priced in thetraveler's part 3 hosting design, which
must pick one of at least 512 MiB ("Hosting").

**Log destination.** The process writes its log as JSON lines to stderr,
through `pkg/logger`, zap's production logger
(pkg/logger/service.go:16-22 at 396643b), and the host collects them.
This design picks no host, so it names no collector, price or limit;
those are thetraveler part 3's ("Hosting"). What the connector adds is
one line per tool call: a `tool call` line, 187 bytes when `ok` and
2,458 bytes at Error, measured at 4961b6d (Scaling, "Hot path, per
request"), or a `tool panic` line of about 7.7 KiB (an estimate; API
contract, "Go surface"). At thetraveler's 100 tool calls an hour
(Scaling, "Load"), with a `request` line per call of 164 bytes for
`/mcp` (probe below, no request id) and 32 more with one, that is about
38 KB an hour, under 1 MB a day.

The connector's own `tool call` and `tool panic` volume at the 20 calls
a second the framework is held to, and at 10 times that (Scaling,
"Load"), is estimated here from those sizes, as the connector's share
only **(designer's call)**; the `request` line is excluded because it
has no bound today (below). At 20 a second every line is written
(Security, "Logs and errors"): all `ok`, 20 × 187 B, about 3.7 KB a
second and 323 MB a day; all Error, 20 × 2,458 B, about 49 KB a second
and 4.2 GB a day. At 200 a second the sampler writes the first 100 lines
of one level and message each second and 1 in 100 after, so 100 +
100/100 = 101: all `ok`, 101 × 187 B, about 18.9 KB a second and 1.6 GB
a day; all Error, 101 × 2,458 B, about 248 KB a second and 21 GB a day.
With a `tool panic` line at its 7.7 KiB estimate, 7,885 B, and every
call a panic, 20 × 7,885 B is about 158 KB a second and 13.6 GB a day,
and at 200 a second its own count keeps 101, about 796 KB a second and
69 GB a day. A signed-in caller can drive that case once it finds an
input that panics a handler. Info `tool call`, Error `tool call` and
`tool panic` are three sampler keys; the connector never writes more
lines than calls made, and at most 101 a second for each key, the 101st
only at a key's 200th call. At 200 a second the largest mix is 100 `tool
panic` and 100 Error `tool call` lines, about 1.03 MB a second and 89 GB
a day. These are inputs for thetraveler part 3 and the `pkg/http`
server-limits design, not a precondition and not a ceiling on the host's
total log volume.

There is no bound on the log's total volume today, so this design offers
no ingest figure **(designer's call)**. zap's sampler caps lines per level
and message per second, not bytes. `RequestLogger` logs the caller's
method and path verbatim for every request, before sign-in
(pkg/http/middleware.go:109-116; app/app.go:103-110 at 396643b), and
`Run` sets no `MaxHeaderBytes`, so one `request` line can hold about
1 MiB of path, and about 2 MB once zap escapes control bytes (probe,
scratchpad/r17/r27-probe/pathline, re-run of round25-probe-gold-coast
over the repo's `RequestLogger` and `pkg/logger`, go1.25.0, no token,
each answered `404`: 164 bytes for `/mcp` with no request id, 1,000,161
bytes for 1,000,000 `a`, 1,980,161 bytes for 330,000 `%01`). Bounding
the line, bounding the write, marking sampler drops and sizing the
volume against a host's ingest and price are the `pkg/http`
server-limits design's (Non-goals, "Server-wide limits"), which gates
public use; checking the chosen host against what that design bounds
is thetraveler part 3's.

**Config keys.** `auth.NewService` reads these from the flat config map.
An app declares them in its config struct under these `config:` names.
None of them is a secret, so they are committed in the app's `config.yml`
and set in its `local.yml`.

| Key | Required | Default | Meaning |
|---|---|---|---|
| `auth_provider` | yes | none | `workos`. Empty or unknown panics, as `llm_provider` errors (pkg/llm/service.go:68-79). |
| `auth_issuer` | yes | none | The AuthKit domain as an absolute URL (below), with no trailing slash. The token's `iss` must equal it. Checked by checks 2-4 and 8 below (A13, A17). |
| `auth_resource` | yes | none | The app's public connector URL as an absolute URL (below), exactly as entered in Claude. The token's `aud` must contain it. Checked by checks 5, 6 and 8 below (A13). |
| `auth_jwks_url` | no | `<auth_issuer>/oauth2/jwks` | The key set. The test seam. When set, an absolute URL (below). Checked by checks 7 and 8 below (A13). |
| `postgres_sslmode` | outside production, no; in production, yes | absent | Read by `pkg/postgres`. In production it must be `require`, `verify-ca` or `verify-full` (owner). |

**Absolute URL.** A value is an absolute URL when `url.Parse` succeeds;
the value as written starts with `http://` or `https://` in lower case;
`Hostname()` is not empty; `Port()` is empty or a decimal number from 1
to 65535; the URL has no userinfo (`User` is nil); and the value has no
`?` and no `#`. So `HTTPS://auth.example` is not absolute, though
`url.Parse` lower-cases its scheme, and neither is `https://:8080`, whose
host is only a port. Each part has a reason for every key it covers:
- A port outside 1-65535, which `url.Parse` accepts, names a URL nothing
  can reach, so the key could never work; a startup panic names it
  instead of every token failing at request time.
- A query or a fragment in `auth_issuer` would break the default key-set
  URL, `<auth_issuer>/oauth2/jwks`.
- In `auth_resource`, a query, a fragment or userinfo is dropped from the
  metadata URL `<M>`, which is built from the scheme, the host and the
  escaped path only (pkg/auth/config.go:72-77), while the
  token's `aud` must still contain the whole string, so the two would
  disagree.
- Userinfo in `auth_issuer` or `auth_jwks_url` is a credential in config,
  and Go's client sends it as Basic auth on every key-set fetch
  (src/net/http/client.go:246 at go1.25.0, the version go.mod names,
  https://raw.githubusercontent.com/golang/go/go1.25.0/src/net/http/client.go,
  read 2026-12-06).
- A fragment is never sent in a request, so in `auth_jwks_url` it can
  only be a typo. A query there is refused too, though a key-set URL
  could carry one ("Decisions").

This rule is the one meant wherever this design says `auth_issuer`,
`auth_resource` or `auth_jwks_url` is an absolute URL.

**Sign-in config checks.** `auth.NewService` runs these in this order, and
the first that fails names the startup panic. This is main's order
(pkg/auth/config.go:28-70):

1. `auth_provider` empty: `auth: auth_provider must be set (workos)`;
   unknown: `auth: unknown auth_provider "<value>" (want workos)`.
2. `auth_issuer` empty: `auth: auth_issuer must be set`.
3. `auth_issuer` not an absolute URL: `auth: auth_issuer must be an
   absolute URL`.
4. `auth_issuer` ends with `/`: `auth: auth_issuer must not end in /`.
5. `auth_resource` empty: `auth: auth_resource must be set`.
6. `auth_resource` not an absolute URL: `auth: auth_resource must be an
   absolute URL`.
7. `auth_jwks_url` set and not an absolute URL: `auth: auth_jwks_url must
   be an absolute URL`. Unset, it defaults to `<auth_issuer>/oauth2/jwks`,
   which is absolute because the issuer is.
8. With `ENV=PRODUCTION`, for `auth_issuer`, `auth_resource` and
   `auth_jwks_url` in that order, a value that does not start with
   `https://`: `auth: in production <key> must start with https://`.

Checks 3 and 7, and the stricter check 6, were added late in §2's
review, against its branch at 64427ab, which accepted any non-empty
scheme and host (pkg/auth/config.go:44-47 at 64427ab). All three are on
main (pkg/auth/config.go:39-41, 49-51, 56-58, with the rule at :89-105).

With `ENV=PRODUCTION`, `postgres_user` and `postgres_password` must not be
empty, else startup panics, naming the key (owner).

**`ENV=PRODUCTION`.** Every production rule here applies only when `ENV` is
`PRODUCTION`. A host that leaves it out makes the app read `local.yml`
(app/config.go:11-14). That file is git-ignored and so absent from any deploy,
and startup panics with `loading config file` (app/config.go:16-19) (owner).
§1 added to `docs/BEST_PRACTICES.md` §4 that every host sets
`ENV=PRODUCTION`.

**Environment variables.** `HOST` and `PORT` are read by `app.ListenAddr`.
Any variable an app names in an `env:` tag is read as well. Since §1,
this repo names `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_HOST`,
`POSTGRES_PORT`, `POSTGRES_DATABASE`, `POSTGRES_SSLMODE` and
`TICKETMASTER_API_KEY`.

**Secrets.**

- **The Ticketmaster key.** The owner creates a new key in their Ticketmaster
  developer account, because it needs their sign-in. They keep it in their
  git-ignored `local.yml` and in the host's environment as
  `TICKETMASTER_API_KEY`, then revoke the committed key (owner). The old
  value stays in git history, which is why it is revoked.
- **The Postgres user and password.** They leave `config.yml` (owner). The
  development values live only in the git-ignored `local.yml`; production
  takes them from `POSTGRES_USER` and `POSTGRES_PASSWORD`.
- **No new secret.** Verification uses the issuer's public keys.
- **Others.** A secret an app already has leaves YAML through its `env:` tag.
  Its source is the host's environment settings and its holder is the owner.
  To rotate it, change the host's setting and restart.

**Release workflow.** Delivery's tags depend on the release-tags design's
`release` workflow (.github/workflows/release.yml and `cmd/release`,
docs/superpowers/specs/2026-12-03-release-tags-design.md), which is
approved and not built. It is a GitHub Actions workflow started by hand
(`workflow_dispatch`): a Claude session dispatches it through the REST
API, following `CLAUDE.md` "Releases", dry run first, or the owner
starts it from the Actions tab. Its job runs only when the actor is the
repository owner, which a session's credential is, acting for the owner,
so no owner step is needed. It takes a version, the full SHA of a
commit on main and a dry-run flag, waits for `ci` to pass on that
commit, refuses a version that does not follow origin's latest release,
and pushes an annotated tag on that commit (that design, **release.yml**
and **release program**). Because it takes the commit as an input, a
release can name a commit older than main's head, so §3's merge does
not wait for the workflow: v0.4.0 and v0.5.0 can be cut at §1's and
§2's merge commits after §3 has merged (Delivery). Cost: $0 while this repository is public, at
most 5 runner-minutes a run (that design, "Infrastructure and
dependencies" and "Scaling", Cost). Nothing in the running app depends
on it: it only makes the tags consumers pin.

**Nothing else runs.** The running app has no queue, cache, schedule,
bucket or webhook of its own. Its one output beside its answers is its
log on stderr, which the host collects ("Log destination").

**Switching off.** Remove the `app.MCP` entry and `auth.NewService` from
`main.go`, together, since the first requires the second. No host tier
changes: the host's size is thetraveler's part 3 choice, and this design
adds none. The WorkOS
environment holds the users' email addresses. The owner deletes it from
the WorkOS dashboard when the app is retired; until then it costs $0.

## Security

**Callers**

| Route | Caller |
|---|---|
| `/health` and the metadata document | anonymous |
| every other path, with `auth.Service` registered | a signed-in user, meaning anyone who registered with the app's WorkOS environment. Sign-up is open (owner). |
| every path, without `auth.Service` | anonymous, as today. `NewApp` logs `auth: not registered, every route is public` once at startup. A connector cannot exist in this case (M14). |

**Ownership rule.** Anyone can sign up, so a valid token only says who the
caller is. Every app checks that each record it reads or writes belongs to
`Identity.Subject`. `pkg/auth` cannot enforce this. The rule goes into
`pkg/auth/CLAUDE.md`, `docs/BEST_PRACTICES.md` and the root `CLAUDE.md`.
thetraveler's design must test that one user cannot read another's trip.

The public paths match the request path exactly: no prefixes, no case
folding, no trailing slash. The query string is ignored.

**Claim checks**, all required:

- `iss` equals `auth_issuer`.
- `aud`, a string or an array, contains `auth_resource` as an exact string.
- `exp` is present and not passed.
- `nbf`, when present, is reached.
- `sub` is present and not empty.
- Provider `workos`: a token whose `sub_profile` is `ai_agent` is refused, as
  WorkOS's guide requires.

`exp` and `nbf` allow 30 s of clock skew. Only `RS256` and `ES256` are
accepted, `none` and every symmetric algorithm are refused, and a token in
the query string is never read.

**Input at the edge.**

- The connector body is capped at 256 KiB, 8,192 JSON values and 32
  levels of nesting, whatever its syntax, and a JSON-RPC batch, or a
  body with anything but whitespace after its first JSON value (owner), is refused before the SDK sees it (API contract,
  "The front, in order").
- Tool arguments are checked against the schema inferred from `In`, with
  unknown fields refused, before the handler runs.
- Length and range limits are each handler's job (see "API contract").
- The key-set URL comes from config, never from a request, and is fetched
  with redirects refused, so the `https://` check holds for the bytes read.
- `postgres_sslmode` is checked against a fixed set before it reaches the
  DSN.

**Logs and errors.** For each tool call the framework logs one line, `tool
call`, or `tool panic` for a call that panicked, with five keys, kept
as 4961b6d's `logCall` writes them (pkg/mcp/call.go:123-130 at
4961b6d), so §3 changes none of them:

| Key | Type | Value |
|---|---|---|
| `tool` | string | the tool's `Spec.Name` |
| `subject` | string | the caller's `Identity.Subject` |
| `outcome` | string | one of `ok`, `invalid arguments`, `busy`, `caller error`, `error` (a handler error, or an `Out` that fails to marshal), `result too large` and `panic` |
| `duration_ms` | integer, `int64` milliseconds | `time.Since(start).Milliseconds()`, from when the SDK calls the tool wrapper |
| `request_id` | string | the request's id as `pkghttp.RequestID` stores it; absent from the context, as in a test with no `RequestID` in front, it is logged as null |

`ok`, `invalid arguments`, `busy` and `caller error` are logged at
Info, `error` and `result too large` at Error, both as `tool call`, and
`panic` at Error as `tool panic`; `error` is the outcome's name, Error
the level. An `error` line adds `error_types`, a string of at most 512
bytes (below). A `tool panic` line has the same five keys, with `outcome`
`panic`, and adds `panic_type`, a string, and `stack`, one string with
one frame per line, each frame `<function> <file>:<line>`, at most 32
lines (pkg/mcp/errors.go:65-78 at 4961b6d). `Buffered`'s `panic before
timeout` and `panic after timeout` lines carry `request_id`,
`panic_type` and `stack` in the same forms. zap adds its own `level`,
`ts`, `caller`, `msg` and, at Error, `stacktrace`. The 187-byte `ok`
line and the 2,458-byte Error line (Scaling, "Hot path, per request")
were measured at 4961b6d, with these keys. It never logs a token, a
header, an argument or a result, and no error text of any kind reaches
the framework log from a tool call. The request id is
the client's `X-Request-Id` only when that is 1 to 64 bytes of `A-Z`,
`a-z`, `0-9`, `.`, `_` and `-`, else 16 random hex digits (Fit, the
`pkghttp.RequestID` row), so a header's other content never reaches a
log line. That rule applies to every app, goal 8's fourth exception
**(owner)**. "Logs" in this design, and "one line" or "exactly one"
in a test, mean what the framework hands its logger: one call per tool
call, per panic and per request. Every test that reads log lines reads
a recording logger, which keeps each call (How we'll know it works,
"Test setup"); M24 alone gives the handler a logger that blocks, and
reads no line from it; no test runs zap's sampler or reads what
reaches stderr. What reaches stderr
is what `pkg/logger` writes, and it is zap's production logger, which
samples: past the first 100 lines of one level and message in a second
it writes every 100th (zap v1.28.0 config.go:157-169). The tool
wrapper logs a panic as `tool panic` and every other outcome as `tool
call`, so `tool call`'s Info outcomes (`ok`, `invalid arguments`,
`busy`, `caller error`) share one count, its Error outcomes (`error`,
`result too large`) another, and `tool panic` has its own;
`request`, `panic before timeout` and `panic after timeout` are counted
apart. zap keys each count on the level and the message's `fnv32a`
hash modulo 4,096 (zapcore/sampler.go:30, 44-62, 214-226), so two messages
share a count only when they land in one bucket. The framework's do
not: at Error, `tool call` lands in 137, `tool panic` 2,772, `panic
before timeout` 1,384, `panic after timeout` 3,957, `panic recovered`
2,713 and `mcp: request with no signed-in caller` 1,376; at Info,
`request` 2,482 (probe, scratchpad/r17/r25-probe/bucket, zap
v1.28.0's `fnv32a` copied). Through zap v1.28.0's production sampler,
500 Error `tool call` lines and then one `tool panic` line in one
second wrote 104 of the first and the panic line (same probe). Counting by
level and message is zap's own behaviour; what this design adds is the
separate message, and M5, M17 and M19 pin it. `pkg/logger`'s sampling, and any
test of it, belong to the `pkg/http` server-limits design (Non-goals,
"Server-wide limits"), so no committed test runs the sampler
**(designer's call)**: such a test would check zap's rule, not this
design, through a copy of `pkg/logger`'s wrapper (Decisions, the
`tool panic` entry). A
refused caller is logged only by its `request` line with status `401`,
since `pkg/auth` logs only a failed key-set fetch (pkg/auth/keys.go:95
at 396643b). At the 2 requests a second of thetraveler's peak and the
20 the framework is held to (Scaling, "Load"), each count stays under
100 a second, so every line is written.

Past 100 a second of one level and message, a line of that kind is
written with a chance of 1 in 100, and that load is the caller's
choice: 20 a second is what the framework is held to, not a limit, and
there is no per-caller rate limit (non-goal). What a flood hides:

- **Anonymous.** A request with no token costs one parse and gets an
  Info `request` line, one message for every status
  (pkg/http/middleware.go:109). Past 100 such requests a second, 99 in
  100 of every route's `request` lines are dropped: the `401`s among
  them, a refused caller's only record, and signed-in callers' lines
  too.
- **Signed in** (sign-up is open). A caller who drives cheap handler
  errors past 100 a second hides the other Error `tool call` lines,
  outcomes `error` and `result too large`, other callers' included, and,
  as any flood does, `request` lines. It does not hide a panic: a
  `tool panic` line has its own count, so one is dropped only past 100
  panics a second.
- **No mark.** `pkg/logger` builds `zap.NewProduction()` with no
  `SamplerHook` (pkg/logger/service.go:16-22 at 396643b), so the log
  cannot tell a quiet second from a sampled one. The mark is one of the
  `pkg/http` server-limits design's inherited questions (Non-goals,
  "Server-wide limits").

Accepted until that design merges, which gates public use
**(designer's call, extending the owner's Q8 ruling)**: the client's
answer and the process do not change, and it is `pkg/logger`'s
behaviour today for every route's `request` line.

- **zap's stacktrace.** zap's production logger adds a `stacktrace`
  field to every Error-level line (config.go:275-280). The `tool call`
  line is Error level for outcomes `error` and `result too large`, and
  the `tool panic` line always. At 4961b6d `logCall` logs every outcome
  but `ok`, `invalid arguments`, `busy` and `caller error` as Error
  `tool call`, a panic included (pkg/mcp/call.go:131-136); §3 gives the
  `panic` outcome its own message, `tool panic`, with the same five keys.
  The field is the logging goroutine's stack at the log call: function
  names with file:line of the framework's and the SDK's frames, 13 for
  a tool call (Scaling, "Hot path, per request"), with no argument
  words, no client data and no panic value. It is not the panic's
  stack. A panic line carries both: `stack`, at most 32 frames of where
  the panic was raised, taken by `pkg/mcp` as below, and zap's
  `stacktrace`, of where the line was logged. The 32-frame rule bounds
  the first; the framework's call path fixes the second.

- **Handler errors.** The log gets one field, `error_types`, a string,
  and no message. Its value is the type names, as `%T` prints them, of
  at most the first 8 errors along `errors.Unwrap`, starting with the
  returned error, joined by `, ` in walk order. When a ninth error
  exists, `, ...` follows them. The walk never goes past the ninth, so a
  self-returning or cyclic `Unwrap` ends. `errors.Unwrap` returns nil for
  an error whose `Unwrap` returns `[]error` (an `errors.Join`, or a
  `fmt.Errorf` with two `%w`), so only that error's own type is logged
  and its branches are not walked. A value longer than 512 bytes is cut
  to its first 509 bytes, backed off to a UTF-8 boundary, and `...` is
  appended. So the value is at most 512 bytes, and a cut value always
  ends with `...`. A cut may split a type name. A driver error's text,
  such as a Postgres message that quotes an argument, never reaches the
  framework log. `pkg/mcp/CLAUDE.md` says that an app that wants an
  error's text logs it in its own code, under its own rules.
- **Panics.** A panic in a tool's handler, in the marshal of its `Out`
  or in the decode of its arguments is one Error
  line with the message `tool panic`, never `tool call`. It gets the
  five keys above, `outcome` `panic`, then `panic_type`, a string
  holding the panic value's type as `%T` prints it (for example
  `runtime.boundsError`, `string` or `*errors.errorString`), and
  `stack`. It never gets the value's text, for any value, a
  `runtime.Error` included. `stack` is one string, one frame a line,
  each `<function> <file>:<line>`, taken from `runtime.Callers` and
  `runtime.CallersFrames`, at most 32 frames. It is never
  `runtime/debug.Stack`, whose frames print argument words. `pkg/mcp`
  recovers at two sites on the goroutine jsonrpc2 starts for the call:
  around the decode, and around the handler with the marshal of its
  `Out` (M5, M17, M19). The tool wrapper's own code outside them, and
  the SDK's code on that goroutine, have no recover: a fault there ends
  the process (Failure modes; Decisions, the two recover sites). A panic on
  the goroutine `Buffered` starts, outside the tool wrapper, which only
  a fault in `pkg/mcp` or the SDK can cause, is logged by `Buffered`
  with `request_id`, `panic_type` and `stack`, never the value,
  whenever it comes: before the cut as `panic before timeout`, after
  which `Buffered` writes the `500` problem itself, and after the `504`
  as `panic after timeout` (M10, T2, T3). It is never raised again to
  `Recover`, which logs the value and `debug.Stack`
  (pkg/http/middleware.go:61-66). That holds for `pkg/mcp`'s call of
  `Buffered`, which passes a logger; `TimeoutMW` passes none, so other
  routes keep today's `Recover` line (goal 8; the `pkg/http`
  server-limits design).
- **`mcp.Errorf`.** The message is returned to the caller unmasked, cut at
  1 KiB. It is for messages about the caller's own request. The log
  records it with `outcome` `caller error`, and no message.
- **Argument decode failures** (owner). Arguments that
  fail to decode into `any`, before the schema check, or pass the schema
  but fail to decode into `In`, get a text `pkg/mcp` writes: a JSON
  field path and the JSON type wanted, an `mcp.Errorf`'s message, or
  `invalid arguments` (API contract, the response table). A failure of
  the decode into `any` always reads `invalid arguments`, since its
  error names no field. Neither the decoder's own text, which quotes a
  number's literal in full and names Go types
  (src/encoding/json/decode.go:135-140, 838-846 at go1.25.0), nor an
  `UnmarshalJSON` error's text reaches the caller or the log, which
  records `outcome` `invalid arguments`. Goal 9's exception covers the schema
  refusal only.
- **`401` bodies.** One of two fixed phrases, never which check failed.
- **The subject.** The sign-in service's opaque user id, kept as long as the
  host keeps logs.

**Unauthenticated routes.** `/health` and the metadata document do no I/O
and return a fixed body. A bad token costs one parse and at most one
signature check, and starts no fetch beyond the 10 s limit. There is no
per-caller rate limit (non-goal).

**One caller's share.** One subject holds at most 8 of the 32 running tool
calls and 8 of the 40 reader places, so one account cannot lock the owner
out. Several accounts together
can, since sign-up is open (owner).

**The 10 s cut and `Upgrade`.** `TimeoutMW` lets any request carrying
`Upgrade: websocket`, in any case and with any method, through with no
cut and no deadline (pkg/http/middleware.go:157-160). The connector does
not rely on it: its requests skip `TimeoutMW`, and the `Buffered` call
`pkg/mcp` makes inside its place has no `Upgrade` check, so the header
cannot lift a connector call's 10 s (API contract, "The cut and the
answer"; M23).
On other routes the bypass stays as it is. Narrowing it to a real
handshake, a `GET` with `Connection: Upgrade` and `Sec-WebSocket-Key`,
changes which requests every app's routes cut, a change to goal 8 for
apps with no connector, so it goes to the `pkg/http` server-limits
design with `TimeoutMW`'s buffer (Non-goals) **(owner)**.

**DNS-rebinding check off.** The SDK refuses a request that arrives on a
loopback address with a non-loopback `Host`. It answered `403` to
`Host: thetraveler.example.com` in a throwaway test. That breaks a tunnel
or same-machine proxy in front of the app. The attack it stops needs a
local server that answers without credentials. Every connector requires a
bearer token (M14), which a rebinding page cannot obtain, so the check
adds nothing here.

**Secrets and personal data.**

- No secret is added.
- The committed Ticketmaster key is rotated, and the committed Postgres
  credentials leave `config.yml` (owner).
- In production the database link is encrypted (owner).
- The Postgres password is escaped in the DSN. A logged connection error
  and `connect`'s panic text replace it with `xxxxx` in its raw and escaped
  forms and as part of the whole DSN (owner).
- Token claims live in memory for one request, and nothing is stored.
- Users' email addresses live at WorkOS (see "Switching off").

**Not checked.** Revocation: a revoked user's token works until it expires,
5 minutes by AuthKit's default.

**Other.** There is no inbound callback: OAuth redirects go to Claude and
to AuthKit, never to the app. The app never forwards a caller's token.

## Failure and rollback

| Failure | Behaviour |
|---|---|
| Key set unreachable, keys held | The held keys keep verifying. A refresh is wanted once the last success is an hour old, and starts at most once every 10 s until one succeeds. |
| Key set unreachable, no key held | Protected paths answer `503` to a request with a well-formed token, and `401` to one without. Public paths work. A fetch starts at most once every 10 s. |
| Key set hangs | The fetch gives up at 5 s. Requests whose key is held are not held up. |
| Issuer rotates its keys | A token with an unknown `kid` starts a fetch, subject to the 10 s limit. |
| AuthKit down for sign-in | Tokens already issued work until they expire. New sign-ins fail at AuthKit; the app does nothing. |
| A tool handler panics, or a panic is raised while a call's arguments are decoded (an `In` field's own `UnmarshalJSON` included) or its `Out` is marshalled | The call returns `internal error`, the panic is logged as `tool panic` with `outcome` `panic`, `panic_type` and `stack`, and the process keeps running. A panic in the decode takes no slot, and a handler's slot is released. `pkg/mcp` recovers inside the tool wrapper, around the decode and around the handler with the marshal. `Recover` (pkg/http/middleware.go:48) cannot: go-sdk v1.8.0 runs each request on its own goroutine (internal/jsonrpc2/conn.go:684), and a panic there ended the process in a throwaway test. A goroutine the handler starts itself is the app's to guard. |
| A fault in the tool wrapper's own code outside those two recovers (`requestContext`, `auth.FromContext`, the slot accounting, the context setup, `logCall`; pkg/mcp/call.go:25-56, 121-136 at 4961b6d), or in the SDK's code on the same goroutine | The process ends, as `Recover` cannot see that goroutine. Accepted **(designer's call)**: that code is the framework's and parses no caller value (the arguments are decoded and handled inside the recovers; the subject, the request id and the tool name are strings it passes on), so a panic there is a framework bug, not a caller's input; and `pkg/logger`'s zap production logger, the one `app.MCP` passes, does not panic on a write, while a logger an app hands `mcp.NewHandler` itself that panics is the app's fault and ends the process as any fault in this code does (Decisions, the two recover sites). |
| A tool handler runs past the connector's 10 s, counted from when its reader place was taken | `504` from `pkghttp.Buffered`, run inside the place. The handler's context is done and its slot and reader place are held until it returns. A request that first waited for the key set still gets its full 10 s after sign-in, so up to about 15 s end to end. |
| A panic on the goroutine `Buffered` starts, outside the tool wrapper (a fault in `pkg/mcp` or the SDK) | Before the cut: logged by `Buffered` as `panic before timeout`, with `request_id`, `panic_type` and `stack`, never the value, and answered with the `500` problem `Buffered` writes; it is not raised again, so `Recover` logs nothing; both holds drop and the next request is served. After the `504`: logged by `Buffered` as `panic after timeout`, with the same fields, and the process keeps serving (M10, T2, T3). |
| Slow handlers fill the slots | `connector busy, try again` as a tool error. |
| Production config without TLS to Postgres | Startup panics with the `postgres_sslmode` message. |
| A production Postgres user or password not set | Startup panics, naming the key (owner). |
| A host without `ENV=PRODUCTION` | Startup panics with `loading config file`, since `local.yml` is not deployed (owner). |
| Callers sending bodies slowly, or slow handlers, fill the reader places | `503 connector busy` with `Retry-After: 1`. |
| A client does not read its answer | Its reader place is held until the write ends, at most until the server's 15 s write timeout; then the write fails and the place is freed. One subject's 8 places fill first, and its further requests get `503 connector busy` while other subjects are served. When the kernel's send buffer takes the whole answer, as default buffers do, the place is freed at once and the bytes wait in the kernel, about 0.77 MiB a connection, until the client reads or the connection closes; only the `pkg/http` server-limits design's cap on open connections bounds them (Non-goals) **(owner)**. |
| The process is killed for using too much memory (owner) | Every request in flight is lost, and its caller sees the connection drop. The host restarts the process, which starts with no keys held, so the first signed-in request fetches the key set, subject to the 10 s limit (Scaling, "Key set"). Today, before the `pkg/http` server-limits design, about 34 connections that each send 1 MiB of header lines, with no token, do it on a 512 MiB host whatever this design does (Scaling, "What breaks first") **(owner)**; that design gates public use. Within the connector's share, requests in progress hold at most 40 × the app's heaviest shape, 152.8 MiB live for the framework's (Scaling, "Memory"), so beyond headers and connections it takes a host under 512 MiB, an app whose `In` decodes to more than its B2 run measured, or an app whose own heap passes what the host has left, which `GOMEMLIMIT` delays by making the collector work harder (Infrastructure, "Host memory"). In production a connector does not start without a memory limit (D6). |
| stderr blocks (the host's log collector stops reading) | The connector's 40 places fill after 40 tool calls; those calls get `504` at the cut and further connector requests `503 connector busy` (M24). In an app, every request on every route then writes its answer and parks at `RequestLogger`'s line, so no answer reaches its client until stderr drains, and parked requests hold about 20 KiB each. With the 40 places at their worst share, 152.8 MiB for the framework's shapes, the process passes the 400 MiB limit after about 12,000 parked requests, some 10 minutes in at 20 a second and about 60 s at 200 a second, and a 512 MiB host kills it past about 17,700, some 15 minutes in at 20 a second and about 90 s at 200 a second (worst-case estimates; Scaling, "What breaks first"). Bounding the write is the `pkg/http` server-limits design's (Non-goals) **(designer's call, extending the owner's Q8 ruling)**. |
| A bad release of the framework | An app goes back to the previous tag. There is no data to undo. |

**Rollback limit.** An app that moved a secret to an `env:` tag cannot go
back past §1 without putting that secret in a committed file. Such an app
rolls forward with a fix instead.

## How we'll know it works

All tests run in `go test ./... -count=1 -race`, which CI already runs
(.github/workflows/ci.yml). None needs a database, a network or a WorkOS
account.

D1–D5 shipped in §1, and A1–A17, K1–K10, G1, C1 and L1's token and
header cases in §2; they are on main at 396643b (app/signin_test.go,
app/dispatch_test.go, pkg/auth/*_test.go, pkg/http/http_test.go). Of the
§2 tests this design lists, only L1's `X-Request-Id` cases and its check
of response headers are not there, since the `RequestID` rule did not
ship (app/signin_test.go:371-422); §3 adds them. Everything else below,
M, R, T and H, B1 and B2, D6 and A18, is §3's.

**Test setup.**

- End-to-end tests build an app with `app.NewApp`, register a fake
  `postgres.Service` in the service slice, and write a `local.yml` to
  `t.TempDir()` after `t.Chdir`. They set `newLogger` to a recording
  `logger.Logger` (owner) and call `Handler()`.
- Tokens are signed by `authtest`. Connector tests in `pkg/mcp` run behind
  `pkg/auth`'s middleware with `authtest` tokens, so each call has a
  subject (owner).
- Key-set tests (K) are in package `auth` and drive its clock.
- A test that sets a `SetAuthMiddleware` hook resets it with
  `SetAuthMiddleware(nil)` (owner).
- Connector tests in `pkg/mcp` that need the 10 s cut set `pkg/mcp`'s
  unexported `callDeadline` variable to 100 ms and restore it.
- `pkg/mcp`'s `TestMain` sets its unexported `afterSDK` (API contract,
  "The cut and the answer") once, before `m.Run()`, and never restores
  it. No test writes it. Its function reads a run id from the request's
  context, under a key of an unexported type in the test file, looks
  the id up in a `sync.Map` from run id to the function that run
  registered, and calls that function. A request with no id, or with an
  id not in the map, calls nothing. M10, M20 and M24 store a fresh id
  and its function before they send a request carrying that id, and
  delete it in `t.Cleanup`: M10's function panics with its marker,
  M20's records that test's own counters and sends them on a channel of
  one, which the test waits on, and M24's counts its 40 fires and
  closes a channel at the 40th. The id survives to the hook, since `pkg/auth`'s
  middleware and `Buffered` derive the request's context from the one
  the test built. A goroutine an earlier test left running, such as
  M9's, which reaches `afterSDK` after the test has seen its handler
  return, or those of M11's released handlers that the test does not
  wait for, calls nothing a later test registered, and its read
  races no write. A probe (scratchpad/r17/r22-probe/aftersdk, go1.25.0,
  `go test -race -count=20`) ran an M9 shape and an M11 shape before an
  M10 shape and an M20 shape: with the old hook, set and restored by
  each test, the race detector gives `WARNING: DATA RACE`, M10's write
  against the read on M9's goroutine; with the hook above, and M10 and
  M20 run under `t.Parallel` beside a third stray, it finds no race,
  each of M20's 50 runs saw its own 1 reader, and the 200 fires from
  the three strays called nothing.
- `pkg/http`'s `TestMain` sets its unexported `afterBuffered` (Fit, the
  `pkghttp.TimeoutMW` row) once, before `m.Run()`, and never restores
  it. No test writes it. Its function reads a run id from the request's
  context, under a key of an unexported type in the test file, looks
  the id up in a `sync.Map` from run id to a channel of one, and sends
  on that channel. A request with no id, or with an id not in the map,
  goes nowhere. T1, T2 and T5 store a fresh id and its channel before
  they send a request carrying that id, delete it in `t.Cleanup`, and
  wait on that channel alone. The id survives to the hook, since
  `Buffered` hands the handler, and the hook, the request with a context
  derived from the one the test built. They check the log and what was
  raised only once their own run has fired, so "no line", "exactly one"
  and "never both" are read at that run's fixed point, not after a wait.
  A goroutine an earlier test left running fires nothing a test waits
  on: TestTimeoutReturns504Problem's (pkg/http/middleware_test.go:129-142
  at 396643b), whose handler returns after `ServeHTTP` has, and T4's
  handler that waits past the cut.
- No write of `afterBuffered` races a read. Its one write happens
  before `m.Run()` starts any test, so before every `Buffered` goroutine
  starts, and nothing writes it after. So it needs no atomic.
- T1, T2 and T5 may use `t.Parallel`: each waits on its own channel and
  reads its own recording logger and its own handler's `Recover`.
- A probe (scratchpad/r17/r22-probe/hook, go1.25.0, `go test -race
  -count=20`) ran, in order, a test shaped like
  TestTimeoutReturns504Problem, T4's wait-past-cut case, T1's shape,
  200 runs of T5's shape, and four T1s under `t.Parallel` beside another
  stray. It found no race; T1's channel never fired before its own
  handler had panicked; and the 60 fires from the three strays went
  nowhere. The reviewers' probes of the old variable (round20
  mainline and summit-six) re-run on go1.25.0 give `WARNING: DATA RACE`
  and T1 reading early.
- `pkg/mcp` cannot set `afterBuffered`. Its recording logger sends each
  line on a channel as well. A check for one line, such as M10's
  after-cut `panic after timeout`, waits up to 2 s for it, then checks
  that no second line comes in a quiet window of 100 ms. That second
  part is probabilistic: a late duplicate after 100 ms would pass it.
  It is accepted because T2 and T5 pin "exactly one" and "never both"
  in `pkg/http` at the fixed point, and M10 checks only that
  `pkg/mcp`'s call of `Buffered` gives the line.
- Every recording logger keeps each call's level, message and
  key/values, the values with their Go types, as `pkg/mcp`'s does at
  4961b6d (pkg/mcp/helpers_test.go:22-45), so a test reads a line's
  level and checks a value's type, such as `duration_ms` an `int64`.
- No test in `pkg/mcp` or `pkg/http` puts `pkghttp.RequestID` in front,
  so a line those tests read carries the `request_id` key with the
  value null, and a check for `request_id` there checks the key is
  present. Through `Handler()`, L1's controls read the id itself in the
  `request` line, and L2 checks that no `X-Request-Id` marker reaches
  any line, a `tool call` line's `request_id` included.
- Tests in `app/` read nothing unexported from `pkg/mcp`; what they
  count, they count in their own tools (M23).
- B2 is in the external test package `mcp_test`, which can import
  `mcptest`; H1–H3 are `mcptest`'s own tests (API contract, "Go
  surface").
- Tests read the reader and slot counters after `ServeHTTP` returns: on
  every path but a cut, both holds are gone by then (API contract,
  "Requests in progress").
- D6 sets the memory limit with `debug.SetMemoryLimit` and restores the
  value the first call returned.

**Sign-in**

- A1. A valid token on a protected path: `200`, and the handler reads the
  token's `sub` from `auth.FromContext`.
- A2. No header on a protected path: `401`, `application/problem+json`,
  code `unauthorized`, detail `authentication required`, and the exact
  `WWW-Authenticate` value. The test logs the response.
- A3. Header forms. `bearer <valid>` gives `200`. These give A2's response:
  `Bearer` with no token, `Basic abc`, `Bearer a b`, two `Authorization`
  headers, and a token of 8,193 bytes. A junk token of exactly 8,192 bytes
  gets `invalid token`, not `authentication required`.
- A4. `exp` 40 s past: `401`, detail `invalid token`, header with
  `error="invalid_token"`. `exp` 20 s past: `200`. `exp` absent: `401`.
- A5. `nbf` 40 s ahead: `401`. `nbf` 20 s ahead: `200`.
- A6. Wrong `iss`: `401`.
- A7. `aud` as a string equal to `auth_resource`: `200`. As an array
  containing it: `200`. With a trailing slash added, with different case,
  or absent: `401`.
- A8. Each of these gets `401`, with no fetch:
  - `alg` of `none`, `HS256` signed with the public key's bytes, `RS384`,
    `RS512`, `PS256` and `ES384`
  - no `kid`
  - a header or payload that is not JSON
  - two segments, or four

  These get `401` too:
  - an `ES256` token whose `kid` names a held RSA key, and the reverse
  - a held `kid` with a signature from another key

  RS256 and ES256 tokens get `200`.
- A9. `sub` absent or empty: `401`. `sub_profile: ai_agent`: `401`.
- A10. A valid token in `?access_token=` and no header: A2's response.
- A11. With no token, all `200`: `/health`, `/health?x=1`, and both metadata
  paths with the exact document. The test logs the document. With no
  token, all `401`: `/health/`, `/HEALTH`, `/healthz` and `/x/../health`.
  `POST` to a metadata path: `405` problem. With `auth_resource` set to
  `https://a.example`, `https://a.example/` and
  `https://a.example:8443/v1/mcp`, the app serves one, one and two
  metadata paths, and `<M>` in A2's header is exact for each. A metadata
  path with a trailing slash: `401`. With `auth_resource` set to
  `https://a.example/v1//mcp`, `GET
  /.well-known/oauth-protected-resource/v1//mcp` gets `200` and the
  document, and the cleaned `/.well-known/oauth-protected-resource/v1/mcp`
  gets `401`. With `https://a.example/v1/{x`, `GET
  /.well-known/oauth-protected-resource/v1/{x` gets `200` and the
  document. With `https://a.example/v1/a%20b`, `GET
  /.well-known/oauth-protected-resource/v1/a%20b` gets `200` and the
  document, and A2's `<M>` ends `/v1/a%20b`. With
  `https://a.example/v1/a%2Fb`, both `GET
  /.well-known/oauth-protected-resource/v1/a%2Fb` and `GET
  /.well-known/oauth-protected-resource/v1/a/b` get `200` and the
  document, and `<M>` ends `/v1/a%2Fb`. The copy, in sequence: call
  `PublicPaths()`, set element 0 to `/x` and append `/y`, call
  `PublicPaths()` again and require the original list, `/health`
  followed by the metadata paths; then build the middleware and the app
  and require `/health` public and `/x` still `401`.
- A12. Without a token, all `401`: an `app.Spec` route, a path-pair route,
  an unknown path, and a wrong method on a protected path. With a token
  these are `200`, `200`, `404` and `405`. An `OPTIONS` preflight with
  `Access-Control-Request-Method: POST` to the `app.Spec` route without a
  token: `204`.
- A13. Startup panics, by message: empty `auth_issuer`, an `auth_issuer`
  ending in `/`, empty `auth_resource`, an `auth_resource` that is not an
  absolute URL, unknown `auth_provider`, and, with `ENV=PRODUCTION`, an
  `http://` value in `auth_issuer`, `auth_resource` or `auth_jwks_url`.
  By the absolute-URL rule in "Infrastructure and dependencies", each of
  these `auth_resource` values panics with `auth: auth_resource must be an
  absolute URL`: `a.example`, `https://`, `localhost:8080`,
  `a.example:8443`, `http://[::1`, `a.example/`, `https://:8080`,
  `https://a.example:99999`, `https://a.example?x=1`,
  `https://a.example#f` and `https://u:p@a.example`. By the check order
  there, each of these panics
  with the message shown:
  - with `ENV=PRODUCTION`, an `auth_resource` of `http://a`, which passes
    every other check: `auth: in production auth_resource must start
    with https://`
  - with `ENV=PRODUCTION`, an `auth_jwks_url` of
    `http://auth.example/oauth2/jwks`: `auth: in production auth_jwks_url
    must start with https://`
  - with `ENV=PRODUCTION`, an `auth_resource` of `a.example`: `auth:
    auth_resource must be an absolute URL`, since check 6 precedes check 8
  - outside production, an `auth_jwks_url` of `jwks.example/keys`,
    `localhost:8080/jwks`, `https://:8080`, `https://a.example:99999`,
    `https://a.example?x=1`, `https://a.example#f` or
    `https://u@a.example`: `auth: auth_jwks_url must be an absolute URL`

  The controls start: an `auth_resource` of `https://a.example:8443`, and
  a set and valid `auth_jwks_url` of `https://auth.example/keys` or
  `https://a.example:8443`.
- A14. A `SetAuthMiddleware` hook with `auth.Service`: startup panic with
  its message. A hook without `auth.Service`: the app starts and the hook
  runs, as today. After `SetAuthMiddleware(nil)`, `HasAuthMiddleware`
  returns `false` and an app with `auth.Service` starts.
- A15. No `auth.Service` and no connector: routes answer with no token,
  `FromContext` returns `false`, and the recording logger holds the startup
  line once.
- A16. With `auth.Service` registered and `auth_resource` set to
  `https://a.example/v1/mcp` (three public paths), each app registration
  below starts. For each, with no token and again with a valid token:
  `GET /health` gets the `HealthController`'s `200`, `GET` on each metadata
  path gets the document, `POST` on each public path gets the `405`
  problem, and the app's handler never runs (its call counter stays at 0).
  One app per registration:
  - `/{slug}` path pairs with `POST`, and with `SOCKET` (no method matcher);
  - a `/{a}/{b}` `GET` path pair;
  - a `/health` `GET` path pair;
  - in `app.Spec` mounts: `PathPrefix("/")`; `/{slug}` on
    `PathPrefix("/").Subrouter()`;
    `/.well-known/oauth-protected-resource/{rest:.*}`; `/health` with
    `Host("a.example")`, with `Queries("x", "1")` and with
    `Headers("X-A", "1")`, each requested with that host, query or header;
    `/{slug}` on `Host("a.example").Subrouter()`, requested with that host;
    a `MatcherFunc` route that matches every request; an `app.Spec`
    mount that sets the router's `MethodNotAllowedHandler` to one that
    writes `418`; and
    `/health` with `Methods("HEAD", "OPTIONS")`, also requested with
    `HEAD` and with an `OPTIONS` that is not a preflight, each of which
    gets the `405` problem.

  Positive controls: each registration gets one request that must reach
  its handler (its counter becomes 1). With a valid token: `POST /other`
  for both `/{slug}` path pairs; `GET /x/y` for `/{a}/{b}`; `GET /other`
  for `PathPrefix("/")`, the `PathPrefix("/")` subrouter and the
  `MatcherFunc` route; `GET /.well-known/oauth-protected-resource/other`
  for the `{rest:.*}` route; and `GET /x` with `Host: a.example` for the
  `Host` subrouter. A registration that answers only `/health`, and the
  `418` `app.Spec` mount, cannot be reached on that path while sign-in is
  registered, so its control runs in the same app without
  `auth.Service`: `GET /health` for the `/health` path pair; `GET /health`
  with the host, query or header for the `Host`, `Queries` and `Headers`
  routes; `HEAD /health` for `Methods("HEAD", "OPTIONS")`; and `POST
  /health`, which gets `418`, for the `418` `app.Spec` mount.

  Encoded paths, with no token, on the `/{slug}` `POST` app and on an
  app whose `app.Spec` mount calls `router.UseEncodedPath()` and adds
  `/{slug}` with `POST`: `GET /%68ealth` gets the framework's `200` and
  `POST /%68ealth` the `405` problem, with the app's counter at 0. The
  encoded metadata variant `GET /.well-known/oauth-protected-resource%2F`
  has the `r.URL.Path` `/.well-known/oauth-protected-resource/`, which is
  not a public path, so it gets the middleware's `401`. The second app's
  positive control is `POST /other` with a valid token. These cases tie
  the two path tests: the middleware and the dispatch both key on
  `r.URL.Path`, and a side that keyed on `EscapedPath()` or `RequestURI`
  fails them.

  Controls, with a valid token: routes `/healthz`, `/health/{x}` and
  `/.well-known/other` each get their own handler's answer, so the dispatch
  is exact; this repo's route shapes (main.go:46-54) answer as in A12.
  Without `auth.Service`, `POST /health` reaches a `/{slug}` `POST`
  handler and `GET /health` gets `200`, as today (C1). With a fake
  `auth.Service` whose `PublicPaths()` returns an extra `/extra`, startup
  stops with `public path /extra has no framework handler`.
- A17. Each `auth_issuer` below panics at startup with the message of
  the first of its checks in "Infrastructure and dependencies" that
  fails:
  - outside production, `auth.example`, `https://`, `localhost:8080`,
    `auth.example:8443`, `http://[::1` and `auth.example/`: `auth:
    auth_issuer must be an absolute URL` (`auth.example/` fails the
    absolute-URL rule before the slash check)
  - outside production, `https://auth.example/`: `auth: auth_issuer must
    not end in /`
  - with `ENV=PRODUCTION`, `http://auth.example`: `auth: in production
    auth_issuer must start with https://`
  - outside production, `HTTPS://auth.example`: `auth: auth_issuer must be
    an absolute URL`, since the rule reads the value as written
  - outside production, `https://:8080`, `https://auth.example:99999`,
    `https://auth.example?x=1`, `https://auth.example#f` and
    `https://u:p@auth.example`: `auth: auth_issuer must be an absolute
    URL`

  The controls, `https://auth.example` and `https://auth.example:8443`,
  start.
- A18. A connector-only app: `auth.Service`, an `app.MCP` entry at
  `/{x}`, and no app routes. A16's requests on public paths, with no
  token, get A16's framework answers, and the connector's counter stays
  at 0. `POST /abc` with a valid token and a `tools/call` body reaches
  the connector (counter 1). A18 does not combine the connector with
  A16's apps: an A16 app whose route answers a request carrying just the
  method and the connector path panics at startup with the connector
  clash message, which M14 covers. An A16 app whose route answers it only
  under a condition, such as the `Host` subrouter's `/{slug}`, starts,
  and a request meeting the condition reaches the app route instead of
  the connector, with sign-in still applied ("Registration mistakes").

**Key set** (package `auth`, test clock, `authtest` server)

- K1. No keys and the server down. A well-formed token: `503`, code
  `unavailable`. No header, or an A8 token: `401`, never `503`. 9 s later:
  `503` and no new fetch. 10 s later: one fetch. Server up, 10 s after
  that: `200`.
- K2. Keys held, then the server goes down: tokens with held `kid`s get
  `200`, and no fetch starts before the hour.
- K3. Unknown `kid` while keys are held:
  - 20 concurrent requests start one fetch.
  - A different unknown `kid` at 9 s: `401` and no fetch.
  - At 10 s: one fetch.
  - A rotated-in key then verifies with `200`.
- K4. At 59 min: no fetch. At 60 min: a verification answers `200` from the
  held keys without waiting, and starts one background fetch.
- K5. A server that never answers, with the deadline set to 200 ms. A
  held-`kid` token answers within 100 ms while the fetch is pending. The
  fetch gives up at the deadline. A request with no key held gets `503`
  within 300 ms.
- K6. Each of these sets is refused, and the held keys keep verifying:
  - no usable key
  - a body of 64 KiB + 1 byte
  - status `500`
  - malformed JSON

  A 1,024-bit RSA key and a key whose `alg` does not match its type are
  ignored. A body of exactly 64 KiB is accepted. A `302` to an `http://`
  copy of the set is a failed fetch, and the copy is never requested.
- K7. 100 goroutines verify while the set is swapped 50 times, under
  `-race`. Every held-`kid` verification succeeds.
- K8. A token with a wrong `iss` and an unknown `kid`: `401` and no fetch.
- K9. A failed refresh past the hour:
  - The server goes down at 61 min, and 100 valid requests follow, spread
    from 61 min up to but not including 62 min. All get `200` from the
    held keys, and at most 6 fetches start, one per 10 s.
  - The server comes back. The next fetch succeeds, and no fetch starts
    for the next 59 min.
- K10. Waiting on a running fetch (owner), with the wait set to 200 ms:
  - At first startup, with the server taking 100 ms to answer, 20
    concurrent valid tokens start one fetch, and all get `200`.
  - After a rotation, 20 concurrent tokens with the new `kid` start one
    fetch, and all get `200`.
  - No keys held and the server hung: the waiters get `503` within 300 ms.
  - Keys held, the server hung, and a token with a new `kid`: `401` within
    300 ms. A token with a held `kid` meanwhile gets `200` at once.
  - The fetch fails with `500` while keys are held: waiters with a new
    `kid` get `401`, and waiters with a held `kid` get `200`.

**Shared HTTP** (package `http`)

- G1. `GetBytes`, against a test server:
  - A body of exactly `maxBytes` is returned. `maxBytes` + 1 fails, and the
    server sees the read stop.
  - A `Content-Length` over `maxBytes` fails before the body is read.
  - A `500` returns its status and no error.
  - A `302` returns `302`, and its target is never requested.
  - A context deadline of 100 ms ends the call within 200 ms, though the
    client's timeout is 10 s.
  - `GET` still follows a redirect, as today.

**Buffered and TimeoutMW** (package `http`, §3, a recording logger, each
handler under `Recover` as `Handler()` puts it)

- T1. `TimeoutMW(100 ms)` over a handler that panics with a string
  marker 300 ms in, after the cut: the caller gets the `504` problem,
  and once `afterBuffered` has fired for its request, no panic has
  reached `Recover` or the test and the logger holds no line. It is
  committed and run against today's `TimeoutMW`
  (pkg/http/middleware.go:151-183) before `Buffered` lands, in a commit
  whose only other changes add the `afterBuffered` call as the last
  step of today's goroutine, after its send of `recover()`, and the
  `TestMain` with its run registry ("Test setup"), so a move that stops
  dropping the late panic fails it.
- T2. `Buffered(100 ms, log)` over T1's handler: the `504`, then, once
  `afterBuffered` has fired for its request, exactly one `panic after timeout` line, with `request_id`, `panic_type`
  `string` and `stack`, one frame a line, and the marker
  nowhere in any log line. A handler that panics 40 calls deep, after
  the cut, logs 32 frames.
- T3. Before the cut, a handler that panics at once with a string
  marker:
  - `Buffered(1 s, log)`: the `500` problem, code `internal`, detail
    `internal server error`, byte for byte the body `Recover` writes for
    a panic (pkg/http/middleware.go:68), one `panic before timeout` line
    with `request_id`, `panic_type` `string` and `stack`, no `panic
    recovered` line, and the marker in no log line and no part of the
    response;
  - `TimeoutMW(1 s)`: the panic reaches `Recover` with its value, and
    `Recover` logs `panic recovered`, as today; this case is committed
    with T1, before the move;
  - in both, a handler that panics with `http.ErrAbortHandler` has it
    raised again, which `Recover` raises on (middleware.go:57-59), and
    nothing is logged.
- T4. For one handler that sets a header and writes `201` with a body,
  and for one that waits past the cut: `TimeoutMW(d)`, `Buffered(d, nil)`
  and `Buffered(d, log)` give the same status, the same headers and the
  same body, and the `504` body is `apierror.Timeout()`'s.
- T5. Under `-race`, 1,000 runs of a handler that panics at the instant
  the deadline passes (`d` of 5 ms, the panic after a 5 ms timer). Each
  run carries its own id and is judged once `afterBuffered` has fired
  for it. With a logger, each run
  logs exactly one line, `panic before timeout` with a
  `500` or `panic after timeout` with a `504`, never both and never
  none, and nothing reaches `Recover`. With nil, each run either raises
  the panic to `Recover` with no `504` written, or writes the `504` and
  raises nothing. The test reports how many runs fell on each side of
  the cut.

**Connector** (`pkg/mcp` with a recording logger, M24's a blocking one;
end to end in `app/` with the SDK's client)

- M1. `initialize`, `ping`, then `tools/list`: each tool's name, title,
  description, annotations and input schema, exactly. A `ReadOnly` tool's
  annotations are `{"idempotentHint":false,"openWorldHint":false,"readOnlyHint":true,"title":"<Title>"}`,
  those of a tool with `ReadOnly` false and `Destructive` and
  `Idempotent` true are
  `{"destructiveHint":true,"idempotentHint":true,"openWorldHint":false,"readOnlyHint":false,"title":"<Title>"}`,
  and those of a tool with `ReadOnly`, `Destructive` and `Idempotent` all
  false are
  `{"destructiveHint":false,"idempotentHint":false,"openWorldHint":false,"readOnlyHint":false,"title":"<Title>"}`,
  where `destructiveHint: false` must be present, since an absent one
  means `true` (mcp/protocol.go:1965-1971); all in the order go-sdk
  v1.8.0 sends them, compared as decoded objects.
- M2. `tools/call` with valid arguments: the handler's output as
  `structuredContent`, and text equal to its JSON. The log has one Info
  `tool call` line with `tool` the tool's name, `subject` the token's
  subject, `outcome` `ok`, `duration_ms` an `int64` of at least 0, and
  the `request_id` key.
- M3. A missing field, a wrong type, an unknown field at the top and in a
  nested struct, and `arguments` absent: each gives `isError: true`. A
  counter shows the handler did not run, and no slot was taken.
- M4. `mcp.Errorf("trip not found")`: that text. A 1,500-byte `Errorf`:
  its first 1,024 bytes, and the log holds `outcome` `caller error` and
  none of its text. `errors.New` of a 2,000-byte message: text `internal error`,
  an Error `tool call` line with `outcome` `error`, `error_types` is `*errors.errorString`, and the log holds none of its
  text. `fmt.Errorf("x: %w", io.EOF)`: `error_types` is
  `*fmt.wrapError, *errors.errorString`.
- M5. `panic("MARKER-q7z1")`, `panic(errors.New("MARKER-q7z1"))` and
  `panic(nil)`: `isError: true`, `internal error`, and the next call
  succeeds. The log has one Error line with the message `tool panic`,
  with `tool`, `subject` the token's subject, `outcome` `panic`,
  `duration_ms` an `int64` of at least 0, the `request_id` key,
  `panic_type` and `stack`, and no `tool call` line for that call.
  `panic_type` is exactly `string`, `*errors.errorString` and, for
  `panic(nil)`, `*runtime.PanicNilError` (Go 1.21 and later), and
  `MARKER-q7z1` appears nowhere in the log. A panic from indexing a
  3-element slice with an integer argument of 987654: `panic_type` is
  exactly `runtime.boundsError`, `stack` is one frame a line, each
  `<function> <file>:<line>`,
  and neither `987654` nor its hex forms `f1206` and `0xf1206` appear
  anywhere in the log. The slot counters and maps are empty afterwards.
- M6. An unknown tool: JSON-RPC error `-32602`. A body that is not JSON-RPC:
  `400`. `resources/list`: an empty list.
- M7. `GET` and `DELETE` with a valid token: `405` problem, code
  `method_not_allowed`.
- M8. Size limits:
  - A body of exactly 256 KiB, built with `wire.ToolCall` (API
    contract, "Go surface"), is handled; 256 KiB + 1 byte gives `413`,
    detail `request body too large`, both with `Content-Length` and
    chunked.
  - A result of exactly 256 KiB is returned; 1 byte more gives `isError:
    true`, `result too large`, and an Error `tool call` line with
    `outcome` `result too large`.
- M9. A handler that waits on its context, with `callDeadline` at 100 ms:
  `504` problem, code `timeout`, detail `request timed out`. A counter
  shows the handler saw its context end and returned.
- M10. Slots:
  - Subject A starts 8 blocked calls. A's 9th request, a call or
    `tools/list`, gets `503` problem, detail `connector busy`, with
    `Retry-After: 1`: each running call holds a reader place. Subject B's
    call gets `200`.
  - Subjects B, C and D fill the slots to 32, and subject E's call is
    `connector busy, try again`.
  - One call is released, and E's next call gets `200`.
  - E's `initialize`, `ping` and `tools/list` get `200` while all slots are
    full.
  - A request with no identity, through `NewHandler` with no sign-in in
    front: `500` problem, code `internal`, detail `internal server error`,
    and the log line.
  - After every call has returned, errored or panicked, the counters are
    zero and the maps are empty.
  - A `tools/list` whose run's `afterSDK` function panics with a
    string marker:
    `500` problem, code `internal`, detail `internal server error`,
    written by `Buffered`; one `panic before timeout` line with
    `panic_type` `string`, `stack` and `request_id`; no `panic
    recovered` line, so nothing reached `Recover`; the marker in no log
    line and no part of the response; the reader counters are zero once
    `ServeHTTP` has returned, and the subject's next request gets
    `200`.
  - With `callDeadline` at 100 ms, a handler that ignores its context
    for 300 ms, and its run's `afterSDK` function panicking with a
    string marker: the
    `504` at the cut, then one `panic after timeout` line with
    `panic_type` `string`, `stack` and `request_id`, waited for on
    the logger's channel up to 2 s, and no second line in the 100 ms
    after it (Test setup); the marker is nowhere in the log. The
    counters are read after the line arrives, and are zero then, since
    the goroutine's hold is dropped in a deferred call before `Buffered`'s
    goroutine recovers and logs (API contract, "Requests in progress");
    the next request gets `200`.
- M11. A slot outlives the cut. With `callDeadline` at 100 ms, subject A's 8
  handlers ignore their context, and each request gets `504`. The
  slot and reader counters stay at 8, and A's next request still gets
  `503 connector busy`, until the handlers are released; after that it
  gets `200`.
- M12. Through a real loopback listener (`httptest.NewServer`):
  - No `Accept`: `400`.
  - `Content-Type: text/plain`: `415`.
  - `MCP-Protocol-Version: 1999-01-01`: `400`; `2025-11-25`: `200`.
  - `Host: thetraveler.example.com`: `200`. The control is the same request
    to an SDK handler built with the check on, which gets `403`.
  - `Origin: https://claude.ai`: `200`.
  - A raw `POST` returns `200`, `application/json`, and no
    `Mcp-Session-Id`.
- M13. Under `-race`:
  - Thirty concurrent `tools/call`, three from each of ten subjects, all
    return the handler's output.
  - Fifty concurrent calls, five from each of ten subjects, each return the
    handler's output or `connector busy`, and the number of handler runs
    equals the number of outputs.
- M14. Every connector registration mistake in "API contract" panics at
  startup with its exact message, raised by `takeMCP` for a second entry
  and by `mountConnector` for the rest (the `SetAuthMiddleware` one is
  A14's). One app per mistake, and for each,
  the same app with the mistake fixed starts:
  - `app.MCP` without `auth.NewService`
  - a second `app.MCP` entry
  - a connector path of `mcp`, with no leading `/`
  - a connector path of `/mcp{`: `app.MCP path /mcp{ does not parse as a
    route: mux: unbalanced braces in "/mcp{"`
  - connector paths of `/a//b`, `/a/../b` and `/mcp%2F`: the clean-path
    message, naming the path. The controls `/mcp/` and `/{x}` start.
  - a connector path of `/health` or a metadata path: the public-path
    message, naming the path
  - a path an `app.Spec` route already serves, `/mcp` beside a
    `GET`-only `/mcp` path pair, and a `GET`-only `/mcp` route added by
    an `app.Spec` mount that also sets `router.MethodNotAllowedHandler =
    nil`, for which `Match` returns false with `MatchErr`
    `mux.ErrMethodMismatch` (the clash rule's second arm): the clash
    message, naming the path
  - no tool set
  - an empty `Info.Name`, and an empty `Info.Version`
  - a tool set that is a struct value, not a pointer
  - an unexported tool-set field
  - a tool name of `Bad-Name`, and a tool name used twice
  - an empty `Title`, and an empty `Description`
  - `ReadOnly` with `Destructive`, and `ReadOnly` with `Idempotent`
  - a nil handler
  - 65 tools: `app.MCP has 65 tools; at most 64 are allowed`
  - D6's case: with `ENV=PRODUCTION` and no memory limit, `app.MCP in
    production requires a memory limit: set GOMEMLIMIT=400MiB`
  - an `In` that is not a struct, and an `Out` that is not a struct
  - an `In` that embeds a pointer to a struct under `json:"base"`, one
    that embeds the struct value under `json:"-"`, which the walk checks
    before it would skip a `-` field and never enters, and one whose
    nested struct field embeds it under `json:"base"`: the
    embedded-field message, naming the field, the struct that declares
    it and the tag, such as `app.MCP tool t In embeds Base in
    <In> with json tag "-"`.
    The control: an `In` that embeds it under `json:",omitempty"` starts,
    and an argument for the embedded struct's field reaches the handler.
  - an `In` with a field `Children []treeIn` of its own type: `app.MCP
    tool <name> In has no JSON schema: ForType(<type>): computing element
    schema: cycle detected for type <type>`, and an `In` with a
    `map[int]string` field: `app.MCP tool <name> In has no JSON schema:
    ForType(<type>): unsupported map key type int`. These are §3's
    `TestNewHandlerInWithoutSchema` (pkg/mcp/tools_test.go:237 at
    4961b6d), named here.
  - an `In` that embeds `type Page int` untagged, one that embeds it
    under `json:",omitempty"`, and one that embeds `type TripID string`
    under `json:"trip_id"`: the not-a-struct message, which the walk
    checks before the tag.
  - an `In` that embeds `json.Unmarshaler` beside `Name string` tagged
    `json:"name"`: `app.MCP tool t In embeds Unmarshaler in <In>, which
    is not a struct`, with no panic inside `reflect`. The same message
    naming `Unmarshaler in <Inner>` for an `In` that embeds `Inner`, a
    struct embedding `json.Unmarshaler`; for one that embeds `*Inner`;
    and for one that embeds `Inner` beside a field `Unmarshaler string`
    tagged `json:"u"`, which hides `Inner`'s from `VisibleFields`. An
    `In` embedding `encoding.TextUnmarshaler` gives the same message.
    The control: `type R struct{ *R; N string }` as an `In` starts, and
    `{"n":"x"}` reaches the handler.
  - the order, own method first or not-a-struct first: an `In` with a
    field `O` tagged `json:"o"` whose struct `OwnPage` declares its own
    pointer-receiver `UnmarshalJSON`, embeds `type Page int` and holds
    `N string` tagged `json:"n"`: `app.MCP tool t In embeds Page in
    <OwnPage>, which is not a struct`; and the same with `OwnIface`,
    which embeds `json.Unmarshaler` in place of `Page`: `app.MCP tool t
    In embeds Unmarshaler in <OwnIface>, which is not a struct`.
    `<OwnPage>` and `<OwnIface>` are the types as `reflect.Type` prints
    them. A walk that asked whether the struct declares its method first
    would skip both and start (probe, scratchpad/r17/r23-probe/walk,
    go1.25.0, plain and `-race`; jsonschema-go v0.4.3 infers both
    `In`s).
  - a field `N int` tagged `json:"n,string"`, at the top and in a struct
    reached through a slice: the string-option message, naming the field
    and its struct.
  - the two-fields message, with `<In>` the `In` type as
    `reflect.Type` prints it: two fields `A` and `B` both tagged
    `json:"x"`, `app.MCP tool t In has two fields named x in <In>: A and
    B`; a field `ID string` tagged `json:"id"` beside an embedded struct
    whose field `Ref int` is tagged `json:"id"`, at two depths, `...
    named id in <In>: ID and Ref`; and two embedded structs whose fields
    `TripID string` and `StopID int` are both tagged `json:"id"`, at one
    depth, `... named id in <In>: TripID and StopID`.
  - the hidden-field message: a field `Name string` tagged `json:"n"`
    beside an embedded struct `NameBase` whose `Name string` is tagged
    `json:"name"`, `app.MCP tool t In field Name in <NameBase> is hidden
    by a field with the same Go name`; two embedded structs whose
    fields, both `ID`, are tagged `json:"a_id"` and `json:"b_id"`, the
    same message for the first of them; `InU`, embedding `UA` with an
    untagged `Name string` and `UB` with `Name string` tagged
    `json:"Name"`, the message naming `Name in <UB>`; `InD`, a field
    `Name string` tagged `json:"-"` beside an embedded `DB` whose `Name
    string` is tagged `json:"name"`, the message naming `Name in <DB>`;
    and the first `In` with `NameBase` replaced by an unexported
    `nameBase` of the same shape, the message naming `Name in
    <nameBase>`.
  - the dropped-field message: `InH`, embedding `HA` and `HB`, each with
    `Name string` tagged `json:"x"`, and `HC`, with `Y string` tagged
    `json:"x"`, `app.MCP tool t In field Y in <HC> is dropped by
    encoding/json`.
  - the unexported-pointer message: an `In` that embeds `*base`, with
    `base` an unexported struct holding `X int` tagged `json:"x"`,
    `app.MCP tool t In embeds *<base> in <In>, which is unexported`.
  - the decodes-itself message: an `In` that embeds `Date`, a struct
    whose `UnmarshalJSON` has a pointer receiver, beside a field `Name
    string` tagged `json:"name"`, `app.MCP tool t In embeds Date in
    <In>, which decodes itself with UnmarshalJSON`; the same with
    `*Date` embedded; the same with `Date` embedded in a struct an `In`
    field holds, naming that struct; one that embeds `Mid`, a struct
    that embeds `Date`, naming `Mid`; and one that embeds a struct with
    only a pointer-receiver `UnmarshalText`, `... which decodes itself
    with UnmarshalText`.
  - The controls start:
    - an `In` with a field whose type has its own `UnmarshalJSON` on a
      pointer receiver and holds a `json:"n,string"` field, which the
      shape checks skip, since the type declares the method itself;
      its pointer field `B *string` stays out of that type's `required`
      in `tools/list`, as today, and `{"c":{"n":1}}` reaches that
      type's `UnmarshalJSON` whole; the same with a value receiver;
    - an unexported field tagged `json:"n,string"`;
    - two non-embedded fields both tagged `json:"-"`, which the walk
      skips;
    - the hidden-field `In` with both `Name` fields tagged `json:"n"`,
      whose `{"n":"x"}` reaches the handler in the outer field;
    - same-depth pairs that read alike: an `In` embedding `UA` and a
      `UC` whose `Name string` is also untagged, and one embedding `UB`
      and a `UD` whose `Name string` is also tagged `json:"Name"`. For
      each, the schema has no property and refuses `{"Name":"z"}`, and
      encoding/json sets neither field (probe, go1.25.0, jsonschema-go
      v0.4.3);
    - an `In` that embeds the unexported `base` by value, whose
      `{"x":1}` reaches the handler with `X` set to 1;
    - `InG`, embedding `GA` and `GB`, each with an untagged `Y string`,
      and `GC`, with `Z string` tagged `json:"Y"`: both libraries read
      `GC.Z`, and `{"Y":"v"}` reaches the handler with `Z` set (probe);
    - the ambiguous pair: an `In` embedding `D1` and `D2`, each a struct
      with its own pointer-receiver `UnmarshalJSON`, `D1` holding `A`
      tagged `json:"a"` and `D2` holding `B` tagged `json:"b"`: the
      `In` has no `UnmarshalJSON`, and `{"a":"x","b":"y"}` reaches the
      handler with `A` and `B` set and neither method called;
    - an own-method struct: an `In` field whose struct embeds `D1`,
      declares its own pointer-receiver `UnmarshalJSON` and holds
      `N string` tagged `json:"n"` and `P *string` tagged `json:"p"`:
      it decodes itself, so the walk makes no check in it, `p` stays out
      of its `required`, and `{"o":{"n":"x"}}` reaches its own
      method.

  The clash check's limit: a `POST` `/mcp` route with `Host("a.example")`
  beside a connector at `/mcp` starts. With a valid token, `POST /mcp`
  with `Host: a.example` reaches the app route (documented shadowing),
  and `POST /mcp` with another host reaches the connector.
- M15. End to end in `app/` with a tool set defined in the test. No token:
  A2's response on the connector path. A valid token: the handler returns
  the caller's subject. An `OPTIONS` preflight with
  `Access-Control-Request-Method: POST` to the connector without a token:
  `204`. The routes slice holds a `/x/{slug}` `GET` path pair, the
  `app.MCP` entry and an `app.Spec` route for `GET /x/other`, in that
  order. With a valid token, `GET /x/other` gets the path pair's answer,
  since the router takes the first route that matches. A second app with
  the two routes swapped, the entry still between them, gets the
  `app.Spec` route's answer. So `takeMCP` passed the routes on in order.
  Neither route answers the connector path.
- M16. Reader places, with bodies sent slowly:
  - Subject A's 9th slow request gets `503 connector busy` with
    `Retry-After: 1`, and subject B's is read.
  - With 40 slow requests from 5 subjects, a 41st from a 6th subject gets
    `503`.
  - Once a body completes, the next request is read.
  - Each of these frees its place, and afterwards the reader counters are
    zero and the maps empty: a body over 256 KiB (`413`), a client that
    disconnects mid-body, a body that hits a 100 ms read timeout, a body
    that is not JSON-RPC (`400`), a batch (`400` problem), and
    `initialize`, `ping` and `tools/list`.
  - With `callDeadline` at 100 ms, a slow body still being read when the
    cut passes gets the `504` at the cut, holds its place until its read
    ends, and never reaches the SDK.
  - A request with no identity takes no place.
- M17. A panic while decoding the arguments: a tool whose `In` has a
  field whose `UnmarshalJSON` panics with a string gets `isError: true`,
  `internal error`, and exactly one Error `tool panic` line, with
  `outcome` `panic`, `panic_type` `string` and `stack`, and no `tool
  call` line for that call. No slot is held afterwards, and a call to another tool
  on the same connector then succeeds.
- M18. Arguments that pass the schema but not the decode into `In`, each
  with the text `pkg/mcp` writes, and a `tool call` line whose
  `outcome` is `invalid arguments`; the handler does not run and no slot is taken:
  - `{"n":3.0}` for an `int` field `n`, which the schema's `integer`
    accepts: `invalid arguments: n must be an integer`.
  - `{"stop":{"kind":3.0}}`: `invalid arguments: stop.kind must be an
    integer`; `{"items":[{"n":300}]}` for a `uint8` field: `invalid
    arguments: items.n must be an integer`.
  - An `In` field whose `UnmarshalJSON` returns `mcp.Errorf("bad date")`:
    `bad date`; one returning `mcp.Errorf` of 1,500 bytes: its first
    1,024.
  - An `In` field whose `UnmarshalJSON` returns `errors.New` of a
    message: `invalid arguments`.
  - `{"f":1e39}` for a `float32` field `f`: `invalid arguments: f must be
    a number`.
  - `{"id":3.0}` for an `int` field tagged `json:"id"`, promoted from an
    embedded struct `FunBase`: `invalid arguments: FunBase.id must be an
    integer`.
  - `{"d":{}}` for a field `d` whose `UnmarshalJSON` decodes `5` into a
    string and returns that error: `invalid arguments: d must be a
    string`, the path encoding/json gives and the inner error's type.
  - An `In` whose own `UnmarshalJSON` returns a `*json.UnmarshalTypeError`
    with an empty `Field`: `invalid arguments`.
  - Two that fail the decode into `any`, before the schema check:
    `{"n":1e400}`, and `n` set to a 2,000-digit number that starts with a
    digit marker: `invalid arguments` for each.
  - No text holds `cannot unmarshal`, `3.0`, `300`, `1e39`, `1e400`, the
    marker or a Go type name.
- M19. An `Out` that fails to marshal: `isError: true`, `internal
  error`, no `structuredContent`, and no slot held afterwards.
  - Its `MarshalJSON` panics: exactly one Error `tool panic` line, with
    `outcome` `panic`, and no `tool call` line for that call.
  - It holds `math.NaN()`: the log line is a handler error's, with
    `error_types` `*json.UnsupportedValueError` (this is §3's
    `TestOutMarshalFailure`, pkg/mcp/errors_test.go:320-339 at 4961b6d).
  - Its `MarshalJSON` returns an error whose text holds a marker: the
    log line is a handler error's, with `error_types` beginning
    `*json.MarshalerError`, and the marker appears in neither the body
    nor any log line.
- M20. A reader place covers the whole request and is released once.
  Each run registers an `afterSDK` function that records the reader and
  slot counters just after the SDK returns and before the deferred
  release (API contract, "The cut and the answer"; Test setup), and
  waits on its run's channel. A tool's `In` has a field whose `UnmarshalJSON`
  records them too, and so does its handler:
  - A call that succeeds: the decode sees 1 reader and 0 slots, the
    handler 1 and 1, `afterSDK` 1 and 0, and once `ServeHTTP` has
    returned both are 0, in each of 2,000 runs.
  - At `afterSDK`, 1 reader and 0 slots, and 0 readers after, for each
    of: a call whose decode panics (M17's tool), a call that fails the
    schema, a call that fails the decode (M18's first case),
    `initialize`, `ping` and `tools/list`.
  - A batch of two calls, with no `MCP-Protocol-Version` header: `400`
    problem, code `invalid`, detail `batches are not supported`;
    the run's `afterSDK` function never runs, neither call's decode
    runs, and the reader counters are 0 after.
  - With `callDeadline` at 100 ms, a handler that ignores its context
    for 400 ms: after the `504` both counters are still 1, held by the
    goroutine `Buffered` started, `afterSDK` then sees 1 and 0, and once
    it has returned both are 0.
  - After each of these, the subject's reader count is gone from the map
    and the total is 0, never below it.
- M21. The value cap and batches. Its bodies are built with
  `wire.ToolCall` unless a case says otherwise. A body of exactly 8,192
  JSON values reaches the handler. One of 8,193 gets `413` problem, code
  `payload_too_large`, detail `request body too complex`: the handler
  does not run, no tool call is logged, and the reader counters are zero
  afterwards. So do 8,193 values with the extra ones in `_meta`, and the
  87,349-empty-object body.
  - A batch of two calls under both caps, and the same batch after
    leading spaces and a line feed: `400` problem, code `invalid`, detail
    `batches are not supported`; no handler runs, no tool call is
    logged, and the reader counters are zero afterwards. A batch of
    8,193 values gets the `413`, since the scan comes first.
  - Strings that look like structure: arguments holding a string of 40
    `[` and 40 `{`, and a key holding `[`, with the body at exactly 8,192
    values and 32 deep, reach the handler. A string ending in an escaped
    backslash, `"a\\"`, followed by an array one level past the depth
    cap gets the `413`, and followed instead by values that make 8,193
    gets it too. A string holding an escaped quote and one holding
    `\u0022` each count as one value: a body at 8,192 with them reaches
    the handler.
  - Bodies that are not JSON: 40 `[` and nothing else gets the `413`,
    and so does `]]]]` followed by 33 `[`, since a closer with no open
    level does not lower the depth; `{"a":1,,,}` and an unclosed string,
    each under both caps, get the SDK's `400`. With `Content-Type:
    text/plain`, a body over a cap gets the `413`, and a batch, or a body
    with bytes after its first value (owner), the
    `400` problem, not the SDK's `415`.
  - Bytes after the first value (owner): a
    `tools/call` followed by `,,,`, by a second `tools/call`, and by
    `{"a":1}`, and two empty objects back to back, each under both caps:
    `400` problem, code `invalid`, detail `request body is not one JSON
    value`; the handler never runs, no tool call is logged, and the
    reader counters are zero afterwards. The same call followed by
    spaces and line feeds alone reaches the handler.
  - Whitespace: a pretty-printed body, with a space after each `:` and
    `,` and each value on its own indented line, at exactly 8,192 values
    reaches the handler, and at 8,193 gets the `413`. An empty array
    written `[ ]` counts one value, as `[]` does: a body at exactly 8,192
    values holding it reaches the handler.
  - The scan agrees with encoding/json on valid JSON: for a table of
    bodies and a fuzz target seeded with them, whenever `json.Valid` is
    true, the scan's value count and depth equal those counted from
    `json.Decoder.Token`, with keys not counted and only objects and
    arrays adding depth. A throwaway run of this check over 200,000
    random valid documents, with strings holding brackets, escaped
    quotes, escaped backslashes and `\u0022`, found no difference.
  - The scan of a 256 KiB body allocates nothing (`testing.AllocsPerRun`
    is 0).
- M22. The depth cap. Arguments that make the body, built with
  `wire.ToolCall`, 32 deep reach the
  handler, also when the deepest array holds numbers, since only objects
  and arrays add depth. One level more gets M21's `413`, also when the
  extra level is in `_meta`.
- M23. The connector's own cut and answer:
  - In `pkg/mcp`, with `callDeadline` at 100 ms, a `tools/call` carrying
    `Upgrade: websocket` and `Connection: Upgrade`, whose handler waits
    on its context: `504` at the cut, and the handler saw a deadline and
    its context end.
  - In `pkg/mcp`, with `callDeadline` at 100 ms and `authtest`'s key set
    held back for 300 ms, a first `tools/call` with no key held waits in
    sign-in, then runs: its handler, which waits on its context, sees a
    deadline at least 100 ms after the key set was served, and the
    answer is the `504` at about 400 ms, so the wait used none of the
    cut.
  - In `pkg/mcp`, through a real listener with 16 KiB send buffers on the
    server and 16 KiB receive buffers on the clients, clients that send a
    `tools/call` whose result fills the 256 KiB cap and never read. With
    a 500 ms write timeout, one such client holds its place: the reader
    counter stays at 1 until the write timeout passes, then drops to 0.
    With a 10 s write timeout, 40 such clients from 5 subjects: the
    first 32, from 4 subjects, call a tool whose handler waits on a gate,
    which the test opens once the slot counter shows 32, since no more
    calls can run at once; the other 8 then call, and once the reader
    counter shows 40, a 41st request gets `503 connector busy`, and the
    live heap after a forced collection (`/gc/heap/live:bytes`) stays
    under the places' bound of 152.8 MiB. The test then closes the
    clients, and the counters return to zero.
  - In `app/`, through `Handler()` served with a 10 s write timeout, 16
    KiB buffers on both ends and a connector at `/mcp` whose tool returns
    a result that fills the 256 KiB cap once a gate opens: one subject's
    8 clients that never read call it. The gate counts in the test's own
    tool: each handler adds one to a counter the test owns before it
    waits, and the test opens the gate once 8 handlers have entered. That
    proves 8 places are held, since a place is taken before the handler
    runs (the front, step 2) and is held until the answer's write ends,
    which a client that never reads keeps from ending. So the subject's
    9th request gets `503 connector busy`. The test serves `Handler()`
    inside an `http.Handler` of its own that counts the returns of
    `ServeHTTP` for requests carrying a test header the 8 clients send.
    It then closes the clients and waits up to 5 s for 8 returns. 8
    returns mean 8 free places: no cut comes on this path, since each
    handler returned when the gate opened, so `Buffered`'s goroutine
    returned first and `Buffered` was copying the answer when the client
    closed; and on every path but a cut both holds on a place are gone
    when the connector's `ServeHTTP` returns (API contract, "Requests in
    progress"), which is before the test's handler returns. The test
    then sends one request and expects `200`. It reads nothing
    unexported from `pkg/mcp`. An `app.Spec`
    route's handler sees a deadline about 10 s ahead, so `TimeoutMW` still wraps
    it, and so does a `POST /mcp` route with `Host("a.example")`, asked
    with that host, which shadows the connector (M14). An app without
    an `app.MCP` entry builds the chain it builds today (C1).
- M24. A blocked log sink, in `pkg/mcp`, with `callDeadline` at 100 ms.
  The handler gets a logger whose four methods each wait on a channel
  the test owns; the connector is built as `newConnector` builds one
  (helpers_test.go:83-94 at 4961b6d), with that logger in the
  recording logger's place, and sign-in keeps its own. The test
  registers one run id in `afterSDK`'s registry (Test setup) with a
  function that counts its fires. It then sends 40 `tools/call`
  requests together, 8 from each of 5 subjects, the per-subject cap
  (API contract, "Requests in progress"), each carrying that run id, to
  a tool that returns at once:
  - each gets `504` problem, code `timeout`, detail `request timed
    out`, at the cut. The handler has returned and its slot is free,
    but the call's goroutine waits in the log write, so the SDK is not
    done and `Buffered`'s goroutine has not returned (API contract,
    "The cut and the answer"). A call that finds the 32 slots taken is
    logged with `outcome` `busy`, which waits too, so it gets the same `504`;
  - once all 40 have returned, the reader counter reads 40, 8 for each
    subject, and the slot counter 0;
  - a 41st `tools/call`, from a 6th subject, gets `503` problem, code
    `unavailable`, detail `connector busy`, with `Retry-After: 1`;
  - the test closes the channel. The run's function fires 40 times
    within 2 s, and the reader and slot counters and maps then read
    zero within 2 s, polled each millisecond as the package's
    `eventually` does (helpers_test.go:171-181 at 4961b6d);
  - a next `tools/call` gets `200` with the handler's result.

  No `RequestLogger` wraps the handler here, so each answer reaches the
  test when `ServeHTTP` returns; in an app the same answers wait behind
  `RequestLogger`'s line and reach no client while the sink is blocked
  (Scaling, "What breaks first").

  A probe (scratchpad/r17/r25-probe/m24: 4961b6d's `pkg/mcp` changed
  as API contract says, the place held to the end under a copy of
  `TimeoutMW`'s cut, 40 places and the `afterSDK` hook; go1.25.0,
  `-race`, 3 runs) gave 40 `504`s in about 130 ms, 40 readers and 0
  slots, the 41st's `503` with `Retry-After: 1`, the 40 fires within
  2 ms of the close, zero counters right after, and the next call's
  `200`, and a re-run in the reply pass gave the same. With the line
  written on a goroutine of its own, the rejected alternative
  (Decisions), all 40 got `200` and the readers read 0, so M24 fails
  it. The probe's place and cut are a simplified copy, without
  `Buffered`'s panic hand-over; §3's code is not yet written.
- R1. In `router_test.go`: a controller with an unexported field panics
  with `field <Name> of <Type> is unexported; injected fields must be
  exported`.

**Deploy readiness**

- D1. `ListenAddr`:
  - Unset: the defaults. `HOST=0.0.0.0 PORT=9000`: those values.
  - `HOST=` or `PORT=` empty: the defaults.
  - `PORT` of `abc`, `0`, `65536`, `-1`, ` 80` or `80.5`: a panic with the
    message.
- D2. The `env:` rule:
  - Set: the struct field and the flat map hold the variable's value.
  - Unset, and set but empty: both hold the YAML value, and the variable
    is exported.
  - A tagged non-string field: a panic with its message.
  - This repo's config with `TWILIO_PHONE_NUMBER` set: the map holds the
    variable.
- D3. `dsn`, called directly, with no database:
  - Outside production, each of the six `sslmode` values ends
    `?sslmode=<value>`, and without the key the DSN equals today's string.
  - `require&x=y` and `bogus`: the error with its message.
  - With `ENV=PRODUCTION`: absent, `disable`, `allow` and `prefer` each give
    the production error; `require`, `verify-ca` and `verify-full` give a
    DSN ending `?sslmode=<value>`.
  - With `ENV=PRODUCTION`: an empty `postgres_user`, and an empty
    `postgres_password`, each give its error (owner).
  - `connect` panics with the error `dsn` returns.
  - A user `app@x` and a password `p@ss/w:rd?#1` give a DSN that `net/url`
    parses back to the same user and password (owner).
  - With a recording logger, and `open` replaced by a stub whose error
    quotes the raw password, its escaped form and the DSN: the control
    shows the stub's error holds all three, and the logged line holds none
    of them, with `xxxxx` in their place (owner).
  - A password stored percent-encoded, `p%40ss`, gives a DSN that decodes
    to the literal `p%40ss`, as `docs/BEST_PRACTICES.md` §7 documents
    (owner).
  - Outside production, with an empty password and a stub error that
    quotes the DSN: the logged line equals the stub's text with only the
    DSN replaced (owner).
  - With the password `password` and a stub error containing `password
    authentication failed`: the logged line reads `xxxxx authentication
    failed` (owner).
- D4. This repo's `config.yml`:
  - `ticketmaster.api_key`, `postgres.user` and `postgres.password` are
    empty, and `postgres.sslmode` is `require`.
  - With `TICKETMASTER_API_KEY` set, the map holds it.
  - Every key in `config.yml` is in `.basetobase/ci/local.yml` and the
    reverse, and the latter's `postgres.sslmode` is `disable`.
- D5. In package `main`:
  - Reflection on the config struct finds the seven tag names: the five
    Postgres ones, `POSTGRES_SSLMODE` and `TICKETMASTER_API_KEY`.
  - `go/ast` on `main.go` finds `host, port := app.ListenAddr("localhost",
    8080)`, and `app.NewApp` called with `host` and `port` as its first two
    arguments (owner).
- D6. The memory-limit check (§3), in `app/` with sign-in, a connector, a
  fake `postgres.Service` and a production config:
  - With `ENV=PRODUCTION` and no limit set: startup panics with `app.MCP
    in production requires a memory limit: set GOMEMLIMIT=400MiB`.
  - With `ENV=PRODUCTION` and a limit of 400 MiB: the app starts.
  - Outside production with no limit, and with `ENV=PRODUCTION`, no
    limit and no `app.MCP` entry: the app starts (goal 8).

**Logs**

- L1. Through `Handler()` with sign-in, using the recording logger. A token
  and an `Authorization` header carry marker strings, on a `200`, a `401`
  and a `503`, and so does `X-Request-Id`, once as a 65-byte marker of
  allowed bytes and once as a short marker holding `:`. No marker appears
  in any log line, error body or response header; the response's
  `X-Request-Id` is then 16 hex digits. The controls: an `X-Request-Id`
  of `abc-123_X.y`, and one of exactly 64 allowed bytes, each come back
  in the response header and appear in the request's log line. The
  token and header cases are on main (`TestL1NoTokenInLogsOrBodies`,
  app/signin_test.go:371-422); §3 adds the `X-Request-Id` cases, the
  controls and the response-header check with the `RequestID` rule.
- L2. Through `Handler()` with a connector. A tool argument and a tool
  result carry markers, on a success, a schema failure, a handler error
  and a panic, and `X-Request-Id` carries L1's two markers on each. Two
  more arguments fail the decode into `In` after passing the schema: the
  number `987654321.0` for an `int` field, and a value whose field's
  `UnmarshalJSON` returns an error quoting a string marker; neither
  marker, nor `987654321`, appears in the result's text or any log
  line. Two more fail the decode into `any`, before the schema check:
  `1e400`, and a 2,000-digit number starting with a digit marker; the
  result reads `invalid arguments`, and neither literal appears in it or
  in any log line. Two more handlers return errors that quote the argument's
  marker: `fmt.Errorf("lookup %s: %w", in.Marker, err)`, and a
  test-local type, `driverError{Message string}`, whose `Error()` returns
  `ERROR: invalid input syntax for type uuid: "<marker>"`, the shape
  Postgres gives (the masking decision cites it); the log holds that type's name and not the marker. The
  test imports no pgx package. An integer marker is used as an index,
  beside the string markers. No marker appears in any log line or error
  body, and the integer marker appears in neither decimal nor hex, with
  one exception: on the schema failure the marker field is the one that
  fails, and its marker may appear in that result's text (goal 9) and in
  no log line. Walk
  bounds, on `error_types`: a 1,000-deep `fmt.Errorf` chain logs 8 names
  followed by `, ...`; an error whose `Unwrap` returns itself logs the
  same, and the call returns; `errors.Join(a, b)` logs
  `*errors.joinError`. A chain of 8 errors of test types with ASCII names
  totalling more than 512 bytes logs a value of exactly 512 bytes ending
  with `...`. A panic raised 40 calls deep logs 32 frames.

**Compatibility**

- C1. The existing tests pass unchanged. An app with no `auth.Service` and
  no `app.MCP` entry answers `/health` and its routes with no token.

**Measured, not CI gates**

B1 is evidence with no pass line. B2 is a reviewer-read gate: CI does
not run it, but its bounds are its pass line, and a figure over them
blocks the PR.

- B1. `BenchmarkToolCall`, in `pkg/mcp`, through sign-in with
  `GOMAXPROCS=1`, records the time and the bytes allocated per request
  for each figure Scaling's "Hot path, per request" states: a small
  `tools/call` with an RS256 token, the same with an ES256 token,
  `tools/list`, a `tools/call` with 8,191 values, and one with a 256 KiB
  body and a 256 KiB result; and, as a sub-benchmark, the body scan over
  a 256 KiB body. It is evidence only, as C2 is: no pass line. Its
  output goes in the PR, and the final whole-branch reviewer compares
  it with Scaling's figures; a figure more than twice the one Scaling
  states is a review finding to explain, not a block. B1 gives the
  handler and sign-in the production logger, `pkg/logger.NewService`,
  writing to its usual sink, the test binary's stderr, which `go test`
  copies into its own output, so its figures include the log line. B1
  calls far more than 100 times a second, so zap's sampler writes about
  one line in 100 after the first 100 each second: its per-call figures
  hold the sampler's check on every call and the encode and write on
  the sampled ones. At 4961b6d `BenchmarkToolCall` gave the handler a
  recording logger (pkg/mcp/bench_test.go:13, helpers_test.go:83-93),
  which keeps every line; B1 does not.
- B2. `BenchmarkRequestHeap`, in the external test package `mcp_test`,
  run by hand as B1 is. It is one call of `mcptest.RequestHeap` (API
  contract, "Go surface"), behind sign-in with 40 places and the 256 KiB
  caps, over the framework's test tools with the shapes Scaling "Memory"
  names (`both`, `result`, `values`, `args`) as `given` bodies. For each
  it reports the most heap one request holds live, sampled with `GOGC=1`
  from `/gc/heap/live:bytes`; `values` decodes into a slice of 8-byte
  elements, about 8 bytes of decoded `In` for each JSON value, and the
  output says so. With every place full, 8 holding answers for clients
  that do not read and 32 handlers returning `both` together, it reports
  the peak of `/gc/heap/goal:bytes` and of
  `/memory/classes/total:bytes`, the baseline of the latter before the
  first request, all from `mcptest.Heap`. B2's own test code then reads
  the peak resident set, `VmHWM` from `/proc/self/status`, and records
  it as evidence beside them; where that file is missing, as on macOS,
  it records the `Heap` figures and logs `VmHWM unavailable: no
  /proc/self/status`. No bound is on `VmHWM`, so B2's pass line reads
  the same on every platform. Its figures leave out log cost:
  `RequestHeap` serves with a discarding logger (API contract, "Go
  surface"). Its output goes in the PR beside its pass line, three
  comparisons of `mcptest.Heap`'s figures (goal 10): `PeakLive` at most
  3.82 MiB, `GoalPeak` at most 305.6 MiB plus `Baseline`, and
  `Heap.Bound()` (2 × 40 × `PeakLive` + `Baseline`) at most 400 MiB.
  Each catches what the others do not:
  - `PeakLive` at most 3.82 MiB, one request: a heavier request shape,
    such as a go-sdk bump that adds a copy, which every other figure is
    built from. 40 × `PeakLive` is then at most 152.8 MiB, the design's
    bound for every place full at the heaviest shape, which the
    throwaway full-places runs stayed under (81.9 MiB, below); it is
    the first comparison times 40, so it is reported and not compared
    again;
  - `GoalPeak` at most 305.6 MiB plus `Baseline`, 318.4 MiB at a
    12.8 MiB baseline: measured with every place full, it catches what
    a model built from one request misses, memory that grows with the
    places held together, such as per-request state of the SDK or the
    runtime that one request's sample does not show, or a heap goal
    above twice the live heap. `GoalPeak` is the whole process's heap
    goal, so it also counts what the process held before the first
    request; `Baseline`, Go's count of memory from the OS at that
    point, stands for that, and the bound leaves the connector's places
    305.6 MiB of heap goal above it. Being relative, it passes whatever
    `Baseline` is;
  - `Heap.Bound()` (2 × 40 × `PeakLive` + `Baseline`) at most 400 MiB:
    goal 10's own cap, which the other two hold only at the baseline the
    design saw. It catches a `Baseline` that grows, from a go-sdk bump
    or a new allocation at startup: at a 3.82 MiB `PeakLive` it fails
    once `Baseline` passes 94.4 MiB, where `GoalPeak`'s comparison
    alone would pass a 100 MiB baseline with a bound of 405.6 MiB.

  `OSPeak` and the resident set are reported as evidence and compared
  with nothing. So is the most heap live with every place full, which
  `Heap` does not hold: Scaling's "at most 81.9 MiB live" is the peak
  of `/gc/heap/live:bytes` over the throwaway test's full-places runs
  (Scaling, "Memory"), shown to be under 40 × `PeakLive`, not a bound.
  B2 is a reviewer-read gate, not a CI gate: the three comparisons are
  its pass line, a figure over its bound blocks the PR, and the final
  whole-branch reviewer reads B2's output against them. An app
  with a connector runs the same measurement over its own tools before
  it deploys, as part of its acceptance: a test of its own that calls
  `mcptest.RequestHeap` with `mcptest.Heaviest`'s bodies for each tool,
  and holds `Heap.Bound()`, twice 40 × its heaviest shape plus its own
  baseline, to at most 400 MiB (goal 10). A go-sdk bump that adds a copy
  shows there.
- C2. After each tag, recruiter is bumped to it, following its upstream
  flow (recruiter CLAUDE.md, "Where code lives"). Its CI result on the bump
  commit is reported. It does not gate the next part (owner).

**Measurement helper** (package `mcptest`)

- H1. `Heaviest`, for a table of `In` types, each body checked by
  counting its values and bytes with the shape scan, as wrapped by
  `wire.ToolCall`, the function `RequestHeap` sends with, and by sending
  it through the tool's schema and decode:
  - a slice of a 320-byte struct of 24 optional fields, the stop of
    Scaling "Memory": one `values` body of `{}` elements, at exactly
    8,192 values and a request body under 256 KiB, that passes the
    schema;
  - the same element with one required `int` field: elements of
    `{"n":0}`, as many as 8,192 values allow;
  - a slice of the stop beside a slice of `int`: two `values` bodies,
    one filling each, with their `Path`s;
  - a `map[string]` of the stop: one `values` body whose keys are
    distinct, of one length, the longest that keeps the request body
    within 256 KiB;
  - `IDs []int64` tagged `json:"ids,omitempty"` beside `Flags
    map[string]bool` tagged `json:"flags,omitempty"`: two `values`
    bodies, `ids` filled with `0`s and `flags` with `false` under keys
    of one length that bring the request body within one key-length
    step of 256 KiB;
  - an `In` with 33 slices: the test fails with the more-than-32
    message;
  - an optional `map[netip.Addr]bool` field `m`, and an optional
    `[]time.Time` field `at`, each in an `In` of its own: the test fails
    with the decodes-itself message, `mcptest: tool t In m holds
    netip.Addr, which decodes itself; pass the bodies for it as given`
    and the same for `at` and `time.Time`; a required `time.Time` field
    `at` gives the same message, and a `[]struct` field `rows` whose
    required field `when` is a `time.Time` names `rows[0].when`. The
    control is the `map[string]` of the stop above. An optional
    `*time.Time` field beside a required `Name string` is left out, and
    the one body is `{"name":""}` (probe,
    scratchpad/r17/r22-probe/heaviest, go1.25.0). The other branches
    each fail with the same message: an optional `map[string]time.Time`
    field `m`, the map's value, `mcptest: tool t In m holds time.Time,
    which decodes itself; pass the bodies for it as given`; a required
    `[2]time.Time` field `a`, whose schema has `minItems` and
    `maxItems` 2, `... In a holds time.Time ...`; and an optional
    `[]*time.Time` field `p`, `... In p holds time.Time ...`, the type
    after the pointer. The key control: an optional `map[K]bool` field
    `m`, `K` a string type that declares only a pointer-receiver
    `UnmarshalJSON`: `Heaviest` builds its `values` body, and
    `RequestHeap` sends it to the handler without failing (probe,
    scratchpad/r17/r23-probe/heaviest, go1.25.0, jsonschema-go v0.4.3:
    the message for each failing case, and for the control the
    zero-padded keys `000000` to `000002` decode into `K` and pass the
    schema);
  - tool `t` whose `In` is one field `S string` tagged `json:"s"` and
    nothing else: one `string` body of `83 + n + f + 2q` bytes, `n` and
    `f` the JSON encodings of the tool's name and the field's, quotes
    included (3 bytes each here), and `q` the fill, `(262,144 - F) / 2`
    rounded down with `F = 83 + n + f` = 89: 131,027 `\"`, a body of
    262,143 bytes, which `pkg/mcp` reads; the test checks both numbers;
  - a `[][2]time.Time` field `x` tagged `json:"x,omitempty"`: the test
    fails with `mcptest: tool t In x holds time.Time, which decodes
    itself; pass the bodies for it as given`; the same for a
    `map[string][2]time.Time` field `m` naming `m`, and a required
    `[2][2]time.Time` field `a` naming `a`;
  - a required `A [1]struct{ S []int }` tagged `json:"a"`, `S` tagged
    `json:"s"`: one `values` body, `{"a":[{"s":[0,0,…]}]}`, with `Path`
    `a[0].s`, filled as the `IDs` case is; the same with `A` optional
    gives the same body (probe, scratchpad/r17/r24-probe/arr, go1.25.0,
    jsonschema-go v0.4.3: the three messages, the two paths, and the
    body passing the schema, whose `a` has `minItems` and `maxItems` 1,
    and decoding with `len(A[0].S)` the fill);
  - `Heaviest[int](t, "t")`: the test fails with `app.MCP tool t In is
    not a struct`, the message startup gives, from `shape.Check`'s own
    struct check, with no panic inside `reflect`, and no body is built.
    jsonschema-go infers `integer` for `int` with no error (probe,
    scratchpad/r17/r26-probe/m25, jsonschema-go v0.4.3), so without that
    check the walk would read an `int`'s fields and panic;
  - an `In` whose field `M` is a `map[int]string`: the test fails with
    `app.MCP tool t In has no JSON schema: ForType(<type>): unsupported
    map key type int`, `<type>` the `In` as `reflect.Type` prints it,
    M14's message, and no body is built (same probe: `ForType(mcp.mi):
    unsupported map key type int`);
  - an `In` that embeds a struct `D`, which declares `UnmarshalJSON`,
    beside a field `Name string` tagged `json:"name"`: the test fails
    with the seventh check's message, `app.MCP tool t In embeds D in
    <struct>, which decodes itself with UnmarshalJSON`, `<struct>` the
    `In` type as `reflect.Type` prints it, the message `mcp.NewHandler`
    panics with for the same tool (M14), and builds no body;
  - neither a slice, a map nor a string: one body, `In`'s smallest valid
    value;
  - a required nested struct: its own required fields appear at their
    smallest valid values.
- H2. `RequestHeap` reports the worst: two tools whose heaviest bodies
  differ, the 320-byte stop and the 8-byte element, give a `Worst` that
  names the stop's tool and `values`, and a `PeakLive` within the
  bounds Scaling "Memory" measured for it; for H1's `IDs`/`Flags` tool,
  `Worst` is the `flags` body, the map, whose `PeakLive` is above the
  `ids` body's (a probe, round19-probe-summit-six re-run on go1.25.0,
  held 502,400 bytes live with 6-byte keys and 633,280 with 24-byte
  keys, a 269,951-byte body just over the cap the rule fills to,
  against 76,168 for the `ids` body); a body that fails the schema
  fails the calling test.
- H3. `RequestHeap` fills every place: with the worst shape, it reports
  the full-places figures only once the reader count reaches 40, and
  after it returns the counters are zero and `measure.Current` is nil;
  with a `given` body, the handler's own result is sent, and with a
  `Heaviest` body, a result at the 256 KiB cap. Two internal tests in
  package `mcptest` hold its logger:
  - `requestHeap` with a counting logger, over a tool called `n` times,
    counts at least `n` calls, one `tool call` line from the handler
    for each `tools/call`, so the handler uses the logger `requestHeap`
    is given. Sign-in gets the same `log` in the same function, but
    logs only when a key-set fetch fails (pkg/auth/keys.go:95 at
    396643b), which `authtest`'s key server never makes it do, so no
    count shows sign-in's use: that rests on the line of `requestHeap`
    that builds sign-in, read with `RequestHeap`'s one line.
  - `discard` keeps nothing: for each of its four methods, a
    `weak.Pointer` (Go 1.24 and later; go.mod states go 1.25.0) to a
    value passed as a log argument is nil once the test drops its own
    reference and calls `runtime.GC()`. A logger that appends its
    arguments leaves it set (probe, scratchpad/r17/r24-probe/weak,
    go1.25.0, 5 runs: `discard` collected each time, an appending
    logger never).
  `Heap` has no resident-set field, and the test reads every figure it
  checks on any platform. A second `RequestHeap`
  started while one runs, given a `testing.TB` that records failures,
  fails with the already-running message, and the first still
  completes.

**Evidence a reviewer sees.**

- The test output naming every A, K, G, T, H, M, R, D, L and C1 test.
- The `401` response and the metadata document that A2 and A11 log.
- The `tools/list` response from M1.
- B1's output beside Scaling's "Hot path" figures, and B2's beside its
  bounds.
- Recruiter's CI result on each bump.

## Approaches

**Sign-in**

1. **A hosted sign-in service, with the framework only verifying tokens**
   (picked, owner). Days of work and a small security surface. It depends
   on a vendor.
2. **An authorization server in the framework.** No vendor, but login,
   token issuing and client registration become the most security-
   sensitive code in the framework. Rejected by the owner.
3. **No sign-in, with a secret in the connector URL.** Rejected: Claude's
   guide and the MCP specification forbid a token in a URL, and it names
   no user.

**The hosted service.** WorkOS AuthKit (picked):

- its guide covers MCP directly
- it supports Client ID Metadata Documents and dynamic registration
- it puts the connector URL in the token's `aud`
- it publishes a key set
- 1,000,000 users are free

The alternatives: Clerk has the best Expo components and 50,000 free users,
but its connector tokens are verified differently from its session tokens.
Auth0 has supported MCP since May 2026, with 25,000 free users and more
setup.

**The key set**

1. **Fetch and cache policy in `pkg/auth`, over `pkghttp.GetBytes`, keys
   parsed by jwkset** (picked). One limit, one fetch at a time and a byte
   cap, which reviewers asked for, with the 10 s limit and the waiting rule
   ruled by the owner. The spacing and the hour run on a test clock and the
   5 s deadline is shortened in tests, so K1–K10 run in milliseconds.
2. **keyfunc v3.9.2.** It gives an hourly refresh, a timeout and an
   unknown-`kid` limiter. It has no byte cap and no single limit across
   every kind of fetch. Its limiter and refresh run on the real clock, so
   K1, K3, K4 and K9 would wait up to an hour for real.
3. **A hand-written JWK parser.** One less dependency, but parsing keys by
   hand is where verification goes wrong.

**Serving the connector**

1. **The official Go SDK behind `pkg/mcp`** (picked). The protocol is the
   SDK's job; the framework adds registration, injection, bounds and error
   masking. `pkg/mcp` registers each tool with the SDK's low-level
   `Server.AddTool` (mcp/server.go:315) and runs its own pipeline: the
   schema check, the decode into `In`, the handler, the marshal of `Out`
   and the result. The SDK's generic `AddTool[In, Out]`
   (mcp/server.go:365-470, 603) would do the same steps itself, and was
   declined:
   - it decodes `In` inside the SDK's handler (mcp/server.go:412), on the
     SDK's goroutine, before any code of ours runs, so a panic in an `In`
     field's `UnmarshalJSON` could not be recovered and would end the
     process (M17);
   - it sends an `outputSchema` for any `Out` but `any` and checks the
     result against it (mcp/server.go:387-389, 464), which this design
     leaves out;
   - its decode and marshal errors go to the caller as the SDK writes
     them (mcp/server.go:413-415, 457), where this design writes its own
     text ("API contract", the response table);
   - the result cap and the masking must run before the result is
     marshalled for the wire, and the SDK marshals it itself.

   The cost is the pipeline in `pkg/mcp`'s tool wrapper and the tests that
   hold it, M17–M19.
2. **A hand-written JSON-RPC endpoint.** One less dependency, and every
   protocol revision becomes our work.
3. **Tools generated from `openapi.yml`.** Spec-first, but a REST operation
   and a tool a model can use well are cut differently, and oapi-codegen
   has no such generator.
4. **A separate TypeScript connector calling the Go API.** A second deploy,
   and the caller's token must be passed on.

## Delivery

Three parts. Each names this design and its part. After each merges, the
merge commit is tagged and recruiter is bumped to the tag (C2, evidence
only). §1 and §2 are on main; what is left to build is one PR, §3.

Tags come only from the release-tags design's `release` workflow
(docs/superpowers/specs/2026-12-03-release-tags-design.md, approved
2026-12-04; Infrastructure, "Release workflow"): sessions cannot push
tags, and the owner does no maintenance by hand (that design's Why). Its
code is not built: at 396643b `.github/workflows` holds `ci` and the
`basetobase-*` workflows only, and origin's latest tag is v0.3.1 (`git
ls-remote --tags origin`, 2026-12-14; the `v0.4.0` in some clones is a
local lightweight tag origin does not have). The workflow tags the
commit its `commit` input names, which must be on main, and each version
must follow origin's latest release (that design's step 11).

§3's PR merges when its checks pass and its review is done. It does not
wait for the workflow or for v0.5.0. Once the workflow's code is on main
(that design's Delivery §1), three releases run in this order, each
followed by its recruiter bump (C2), whether §3 has merged by then or
not:

1. v0.4.0 at §1's merge commit,
   b3b4b7abc2dd5490598676573e04ce6ea8958859 (`ci` passed on it, run
   47054290662), as that design's queue plans (its live check L2).
2. v0.5.0 at §2's merge commit,
   3eeac61d47ad25992b8f47c8e8a6203396c37e46 (`ci` passed on it, run
   47637590985). Gate: "Releases"' Held list must not hold that commit.
   Its entry for PR #26's auth gap holds every commit that contains
   PR #26's merge, 3eeac61 itself included, and lacks the merge of a
   follow-up PR, which it waits for. But PR #26 closed the gap itself ("The gap the
   first final review found is closed here", its description; A16 and
   A17 at 3eeac61), so a revision of the release-tags design ends that
   entry before this release.
3. v0.6.0 at §3's merge commit, once §3 has merged. This design names
   that commit, which the release-tags design leaves to the revised
   connector design (its Decisions, "The queue ends at connector §2's
   release").

Each release passes the release program's checks when it runs after
§3's merge (that design, **release program**; read 2026-12-14):

- Step 8, on main: b3b4b7a and 3eeac61 are both ancestors of origin's
  main, 396643b (`git merge-base --is-ancestor`), and a merge onto main
  keeps them so; §3's merge commit is on main by definition.
- Steps 9 and 10: origin has no v0.4.0, v0.5.0 or v0.6.0 and no release
  tag at these commits; its latest is v0.3.1.
- Step 11, successor: v0.4.0 follows v0.3.1, v0.5.0 follows v0.4.0,
  and v0.6.0 follows v0.5.0, each the next minor.
- Step 12, newer commit: the latest release's commit is an ancestor of
  each new one, v0.3.1's 05ce205 of b3b4b7a, b3b4b7a of 3eeac61, and
  3eeac61 of §3's merge commit. The step compares with the latest
  release, not with main's head, so a later merge on main changes
  nothing.
- Step 13, `ci` green: the newest `ci` push run on b3b4b7a and on
  3eeac61 is `completed` with `success` (the runs above, read through
  REST, 2026-12-14); §3's merge commit gets its own run on the push.

No program step refuses them. What does is "Releases"' Held list: its
PR #26 entry holds 3eeac61 and every later main commit, §3's merge
included, so the one gate on v0.5.0 and v0.6.0 is that entry's end.

- **§1 Deploy readiness**: on main at b3b4b7a, released as v0.4.0 in
  step 1 above. What shipped:
  - `app.ListenAddr` and the `env:` rule.
  - `dsn` with `postgres_sslmode`, the production rules and credential
    escaping, and `connect`'s redaction through the `open` variable.
  - The `main.go` changes: the address, the tags and `SSLMode`.
  - `config.yml` without the Ticketmaster key or the Postgres user and
    password, and with `sslmode: require`.
  - `.basetobase/ci/local.yml` with `sslmode: disable`.
  - `docs/BEST_PRACTICES.md` §4 and §7.
  - Tests D1–D5.
  - After it merged, the owner rotates the Ticketmaster key.
- **§2 Sign-in**: on main at 3eeac61, released as v0.5.0 in step 2
  above. What shipped, checked against main at
  396643b:
  - `pkg/auth` and `pkg/auth/authtest`.
  - `Handler()`, the `newLogger` variable, the `App.inner` field, and in
    `router.go` `mount`, which returns the **Public-path dispatch**, with
    the `methodNotAllowed` and `health` functions it shares with
    `newRouter`.
  - `auth.Service.PublicPaths()`, and the absolute-URL rule and the
    sign-in config checks in their order, including checks 3 and 7 and
    the stricter check 6 ("Infrastructure and dependencies").
  - `app/CLAUDE.md`: while sign-in is registered, an app route on a public
    path is never reached.
  - `pkghttp.HasAuthMiddleware`, `pkghttp.GetBytes` and
    `apierror.Unavailable`.
  - jwt and jwkset.
  - The sign-in docs and the ownership rule.
  - Tests A1–A17, K1–K10, G1, C1, and L1's token and header cases.

  Not shipped, and so moved into §3: the `RequestID` rule (goal 8's
  fourth exception), its line in `pkg/http/CLAUDE.md`, and L1's
  `X-Request-Id` cases, controls and response-header check. Every other
  §2 test this design lists is on main.
- **§3 Connector**, one PR, released as v0.6.0 in step 3 above. Its PR
  merges when its checks pass, without waiting for the workflow or for
  v0.5.0. It carries:
  - `pkg/mcp`, and in `router.go` the `app.MCP` entry kind, `takeMCP`
    and `mountConnector`, with every connector registration panic, the
    path mux cannot parse, the unclean path, the `In` with no schema and
    the `In` shape checks of `shape.Check` included, all seven, and the
    production memory-limit check; 40 reader places held until the
    answer is written and the SDK is done, with both holds taken before
    `Buffered` runs; the body scan with its 8,192-value and 32-level
    caps, counting whatever the syntax, and its refusal of bytes after
    the first value (owner); the batch refusal; the
    10 s cut and buffer through `pkghttp.Buffered`, with the
    `callDeadline` and `afterSDK` variables and the `TestMain` that
    sets `afterSDK`; the decode-failure
    text, for the decodes into `any` and into `In`; and `logCall`
    logging the `panic` outcome as `tool panic` (Security, "Logs and
    errors"). `mount`'s signature
    does not change.
  - `pkg/mcp/mcptest`, with `Heaviest` and `RequestHeap`, and
    `pkg/mcp/internal/measure`.
  - `pkg/mcp/internal/shape`, with `Check`, `JSONName` and `Decodes`:
    `inputSchema`, `dropPointerRequired` and `jsonName` moved from
    `pkg/mcp/tool.go`, the walk, and the schema part of `checkTools`,
    which calls `Check`.
  - `pkg/mcp/internal/wire`, with `Request` and `ToolCall`, which
    `mcptest` and `pkg/mcp`'s `rpc` and `toolCall` call.
  - `pkghttp.Buffered`, with `TimeoutMW` calling it after its `Upgrade`
    check, the `afterBuffered` variable with the `TestMain` that sets it, and the panic hand-over: logged before and after the cut with
    a logger, raised before the cut and dropped after it without one.
  - `pkghttp.RequestID` keeping only a client id of 1 to 64 bytes of
    `[A-Za-z0-9._-]`, in every app (goal 8's fourth exception, owner).
  - `mountConnector` returning its route, `connectorMatch`,
    `App.isConnector`, and `skipConnector` in `Handler()`'s `TimeoutMW`
    slot.
  - `apierror.TooLarge`.
  - The named panic in `injectFields`.
  - The SDK.
  - The docs, each named with what changes:
    - `pkg/mcp/CLAUDE.md`, rewritten in full: reader places and their two
      holds, slots, the batch refusal and the trailing-value refusal (owner), the cut through `pkghttp.Buffered`
      and `callDeadline`, that only the package's `TestMain` writes
      `afterSDK`, so a test registers a run instead of setting it, the
      decode texts, a type that decodes itself
      (it declares `UnmarshalJSON` or `UnmarshalText` itself) being the
      app's, which `mcptest.Heaviest` refuses to build a value of
      (`mcptest: tool <name> In <path> holds <type>, which decodes
      itself; pass the bodies for it as given`), the seven shape checks, and `In` element sizes: keep a
      slice's or map's element small, optional parts behind a pointer
      field; the per-call log line, `tool call`, and for a call that
      panicked one `tool panic` line in its place, never both; and that
      an app that wants an error's text logs it in its own code;
    - `pkg/mcp/mcptest/CLAUDE.md`: test support only, imported from
      `_test.go` files alone; an app runs `RequestHeap` over
      `Heaviest`'s bodies for every tool as part of its acceptance,
      before it deploys, and holds `Bound()` to at most 400 MiB; the body
      rule, one body per slice and map reached through struct fields,
      pointers and arrays, named by a `Path` such as `a[0].s`; that
      `Heaviest` fails a tool whose map key, element or required field,
      read through pointers and arrays, decodes itself, with
      `mcptest: tool <name> In <path> holds <type>, which decodes
      itself; pass the bodies for it as given`, and that the app then
      passes that tool's bodies as `given`; that `Heaviest` first runs
      startup's `In` checks and fails with startup's message; that
      `Heap` holds only
      `runtime/metrics` figures, the same on every platform, and no
      resident set; that `RequestHeap` serves with a discarding logger,
      so its figures leave out the per-call log line, which is written
      inside the place but small, at most one under 8 KiB per place at
      a time (an estimate); and no `t.Parallel` in a package
      that calls `RequestHeap`, with the reason;
    - `pkg/mcp/internal/measure/CLAUDE.md`: what `measure.Current` is
      for; the set and clear rule, `CompareAndSwap(nil, h)` by
      `RequestHeap` alone, cleared with `Store(nil)` once the reader
      and slot counters read zero and in a `t.Cleanup`; that imports
      go one way, `measure` importing only `sync` and `sync/atomic` and
      never `pkg/mcp` or `mcptest`, which import it; and that
      production pays one atomic load and a nil check per tool call, so
      a second hook on that path needs its own design;
    - `pkg/mcp/internal/shape/CLAUDE.md`: the one copy of the `In`
      rules, which startup and `mcptest.Heaviest` both run, so a change
      to a shape check is made here and nowhere else; that `Check`'s
      error text is the startup message; and that imports go one way,
      `shape` importing neither `pkg/mcp`, `mcptest` nor the SDK;
    - `pkg/mcp/internal/wire/CLAUDE.md`: the one request envelope, its
      byte form, which every size in `Heaviest`'s rule and the cap tests
      rests on; that a test builds a request with it, never by hand;
      and that it imports only `encoding/json` and `pkg/mcp`'s non-test
      code never imports it;
    - `pkg/http/CLAUDE.md`: `Buffered` and its panic lines, that only
      the package's `TestMain` writes `afterBuffered`, so a test
      registers a run instead of setting it, the `RequestID` rule, and, in its streaming line, which says today
      that only websocket upgrades bypass the timeout
      (pkg/http/CLAUDE.md:59-60), that the connector skips `TimeoutMW`
      and runs `Buffered` inside its place;
    - `app/CLAUDE.md`: the connector entry kind with the clash check's
      limit, and `skipConnector` in the chain's `TimeoutMW` slot
      (app/CLAUDE.md:27-45);
    - `app/tool/CLAUDE.md`, and the golden flow in the root `CLAUDE.md`;
    - `docs/BEST_PRACTICES.md`: the `GOMEMLIMIT=400MiB` host rule and its
      startup check in §4, the `mcptest` run before an app with a
      connector deploys, and at docs/BEST_PRACTICES.md:259, "every
      route gets request IDs, panic recovery, request logging,
      timeouts", that the connector's timeout is `pkg/mcp`'s.
  - Tests M1–M24, R1, T1–T5, H1–H3, L1's `X-Request-Id` cases, L2, A18
    and D6; B1, evidence with no pass line; and B2, a reviewer-read gate
    whose pass line is `PeakLive` at most 3.82 MiB, `GoalPeak` at most
    305.6 MiB plus `Baseline`, and `Heap.Bound()` (2 × 40 × `PeakLive` +
    `Baseline`) at most 400 MiB: not a CI gate, but a figure over its
    bound blocks the PR (How we'll know it works, "Measured, not CI
    gates"). T1 and T3's `TimeoutMW` case are committed first, against
    today's `TimeoutMW` with only the `afterBuffered` call and the test
    `TestMain` added.

§3 needs §2, which is on main, for `Handler()`, `auth.FromContext` and
the sign-in requirement. Its merge waits for no release. thetraveler
requires v0.6.0, which waits for the Held entry's end and the workflow,
and the `pkg/http`
server-limits design's tag before it is opened to the public. That
design is not yet written; it is thetraveler part 3's precondition, and
it covers the server's limits (owner, ruling Q8) and `pkg/logger`'s
sink (designer's call, extending that ruling; Non-goals, "Server-wide
limits").

## Decisions

- Plan through Claude, with thetraveler as a connector **(owner)**.
- Shared pieces are built in the framework, not in the project
  **(owner)**.
- Sign-in is a hosted service, not built into the framework **(owner)**.
- Free hosting with no card (Base to Base design §3) **(owner)**.
- The committed Ticketmaster key is rotated: the owner creates a new key,
  which replaces it before the old one is revoked **(owner)**.
- Sign-up is open, with no gate and no spend cap. Each app checks
  ownership by subject **(owner)**.
- The owner checks at WorkOS sign-up whether a card is asked for. If it
  is, the design switches provider before any code **(owner)**.
- An app that declares a connector without sign-in does not start. This
  repo's app serves no tools; a test fixture proves the pattern
  **(owner)**.
- A variable already set for an `env:`-tagged field wins over YAML.
  Claude checked recruiter in this session **(owner)**.
- This design is proven by tests against the documented requirements. The
  first real connection is thetraveler's acceptance **(owner)**.
- In production, startup refuses a Postgres connection without TLS
  (`require`, `verify-ca` or `verify-full`) **(owner)**.
- The Postgres user and password leave `config.yml` **(owner)**.
- At most one key fetch starts every 10 s per instance, whatever wants it,
  and every attempt counts **(owner)**.
- Slots count running tool calls only: 32 per instance and 8 per subject.
  A slot is held until the handler returns, and a call with no slot gets
  `connector busy, try again` **(owner)**.
- No `app.Public`. Only `/health` and the metadata paths are public, and a
  clashing connector path stops startup **(owner)**.
- Tests replace `NewApp`'s logger through an unexported variable
  **(owner)**.
- `HasAuthMiddleware` returns whether the hook is non-nil, so
  `SetAuthMiddleware(nil)` clears it **(owner)**.
- The recruiter bump is evidence, not a gate **(owner)**.
- In production, an empty Postgres user or password stops startup
  **(owner)**.
- A host without `ENV=PRODUCTION` already fails to start, and §1's docs
  tell every host to set it **(owner)**.
- `app/tool/CLAUDE.md` ships in this repo with the tool-set rules
  **(owner)**.
- The seven new modules are accepted on every app's build **(owner)**.
- A slot's release is deferred, and a subject's count is deleted at zero
  **(owner)**.
- Connector tests run behind real sign-in, and a request with no
  identity is refused before its body is read **(owner)**.
- `main.go` uses `host, port := app.ListenAddr(...)` **(owner)**.
- Requests wait for a running key fetch, up to 5 s, and are then judged on
  the keys held **(owner)**.
- Reader places are freed however the request ends, a subject's count is
  dropped at zero, and every connector request takes one **(owner)**.
  Revisions 17 and 18 extend a place from the body's read to the end of
  the request, the answer's write included, a designer's call ("A reader
  place is held until the answer is written", below) the owner approved on 2026-12-08. So a subject's running calls are limited by its 8
  places as well as its 8 slots.
- The Postgres user and password are escaped in the DSN, and a logged
  connection error never shows the password **(owner)**.
- Deploy readiness has success rows, from the Base to Base prerequisites
  **(owner)**.
- Credentials are always given raw. A password stored percent-encoded must
  be stored decoded, which is goal 8's third exception **(owner)**.
- The new `413` and no-identity `500` bodies read `request body too large`
  and `internal server error` **(owner)**.
- A `ReadOnly` tool sends `idempotentHint: false` beside `readOnlyHint:
  true`, as go-sdk v1.8.0 writes it, rather than the framework rewriting
  the SDK's `tools/list` answer **(owner)**.
- WorkOS AuthKit is the hosted service **(designer's call)**. Why: its
  guide covers MCP directly, it supports Client ID Metadata Documents,
  it puts the connector URL in `aud`, it publishes a key set, and
  1,000,000 users are free (Approaches, "The hosted service"). Over:
  Clerk, which has the best Expo components but verifies its connector
  tokens differently from its session tokens. Accepts: whether WorkOS
  asks for a card stays open until sign-up, and a card means switching
  provider before any code (Infrastructure, "A card at sign-up").
- One provider, named by a required `auth_provider`
  **(designer's call)**. Why: refusing agent tokens is WorkOS's rule
  (Security, "Claim checks"; A9), so the config says whose rules apply,
  and an empty or unknown name panics as `llm_provider` does
  (pkg/llm/service.go:68-79). Over: WorkOS's rules built in with no key,
  which would apply them silently to any issuer a later app sets.
  Accepts: one more required key in every app's config, and a second
  issuer, as Expo sign-in may need, is new config keys (Non-goals).
- Default deny. An unknown path gets `401` without a token
  **(designer's call)**. Why: a request reaches the router only after
  the auth slot (app/app.go:103-111, the slot :110), so protecting every path but a
  fixed list means a route an app forgets about is still protected
  (first anti-goal; goal 2; A12). Over: protecting only the routes an
  app marks, which turns a forgotten mark into an open route. Accepts: a
  mistyped path gets `401`, not `404`, until the caller signs in (A12).
- The first anti-goal applies once sign-in or a connector exists
  **(designer's call)**. Why: requiring every app to declare "no
  sign-in" would change every existing app, which goal 8 rules out
  (Goals, the paragraph after the anti-goals). Over: making every app
  register sign-in or declare it has none, which breaks every existing
  consumer on upgrade (Fit, "Consumers"). Accepts: an app with neither
  still serves every route anonymously, with one startup log line to
  say so (A15).
- `pkg/auth` and `SetAuthMiddleware` cannot both be set
  **(designer's call)**. Why: both would fill the one auth slot in
  `Handler()`'s chain (app/app.go:110), so allowing both means one silently
  replacing the other, or an order between them to remember (Fit,
  "Changed"; review QLT-5). Over: chaining the hook after `pkg/auth`'s
  middleware, which leaves two auth seams and a rule for their order.
  Accepts: an app with a hook must drop it to register sign-in, and
  finds out from a startup panic (A14).
- The order of the sign-in checks. A request without a token never gets
  `503` **(designer's call)**. Why: Claude finds the sign-in server from
  a `401` (goal 3), so a request with no token or a malformed one gets
  that `401` even while the key set is down, and the checks that need no
  key run first, so a bad token starts no fetch (API contract,
  "Sign-in"; A8, K1, K8). Over: verifying the signature before any claim
  check, which lets a token with a wrong `iss` and an unknown `kid`
  start a fetch. Accepts: the claims are checked twice, before and after
  the signature (step 4).
- The `Bearer` scheme in any case, with exactly one `Authorization`
  header **(designer's call)**. Why: `bearer <token>` carries the same
  credential, so refusing it fails only a valid caller, and with two
  headers the app cannot tell which one a proxy in front of it read
  (A3). Over: taking the first of several headers, which lets a proxy
  and the app each check a different token. Accepts: a client that
  repeats the header gets `401`, even when both copies hold the same
  valid token (A3).
- `Identity` carries only `Subject` **(designer's call)**. Why: the
  ownership rule needs only the caller's subject (Security, "Ownership
  rule"), users and roles are each app's, keyed on it (Non-goals), and
  scopes and raw claims served no goal (review GOAL-5). Over: exposing
  the token's scopes and claims, which ties app code to WorkOS's claim
  names, so switching provider would break it. Accepts: an app that
  needs a user's email or role keeps it in its own tables.
- `env:` is for string fields only **(designer's call)**. Why: a
  variable's value is a string, and every field tagged today or by this
  design is one (main.go:23, 26, 35-39), so no parse rule is needed; a
  field of another type gets a panic naming it instead of failing the
  type assertion at app/app.go:68 at 03de316 (Fit, "Config flattening").
  Over:
  parsing numbers and booleans from the variable, which adds parse rules
  and errors that no tagged field needs. Accepts: a numeric setting read
  from the environment is declared as a string and converted by the app.
- `postgres_sslmode` is checked against libpq's six values
  **(designer's call)**. Why: the value is appended to the DSN as
  `?sslmode=<value>`, so a fixed set catches a typo at startup and stops
  a value such as `require&x=y` from adding a parameter (Security,
  "Input at the edge"; D3). Over: passing the value to the driver
  unchecked, which lets such a value add a DSN parameter. Accepts: a
  mode libpq adds later is refused until the list grows.
- `app.ListenAddr` reads `HOST` and `PORT` **(designer's call)**. Why:
  the Base to Base design §13 asks an app to read its listen address
  from them (Why, success table; D1). Over: address keys in config with
  `env:` tags, which `NewApp` reads only after it has taken the address
  as arguments (app/app.go:33-57 at 03de316), so its signature would change for
  every app. Accepts: the framework claims the names `HOST` and `PORT`,
  and a malformed `PORT` stops startup (D1).
- All parsing of the routes slice stays in `router.go`
  **(designer's call)**. Why: `app/CLAUDE.md` gives the routes slice and
  its named panics to `router.go` (app/CLAUDE.md:19-28), so the
  `app.MCP` entry kind sits beside the other two (review QLT-7). Over:
  handling the entry in `NewApp`, which splits one pattern across two
  files. Accepts: `router.go` gains two functions that `NewApp` calls
  (Fit, `app.NewApp` row).
- The key set is fetched through a new `pkghttp.GetBytes` on the shared
  client's transport, with redirects refused **(designer's call)**. Why:
  outbound HTTP belongs in `pkg/http` (review QLT-6), but its `GET`
  follows redirects and reads with no cap (pkg/http/http.go:29, 65-71
  at 03de316; `GET` is pkg/http/http.go:71 at 396643b, and §2 added
  `GetBytes` beside it, pkg/http/http.go:183, with `noRedirectClient`
  and `readBounded`, :33-38, 142-148);
  refusing redirects keeps the `https://` floor on `auth_jwks_url` true
  for the bytes read (Security, "Input at the edge"; review SEC-10), and
  the cap holds the 64 KiB bound (Scaling). Over: adding the cap and the
  refusal to `GET`, which changes it for every existing caller. Accepts:
  a third request helper in `pkg/http`, and an issuer that serves its
  key set through a redirect cannot be used (K6, G1).
- Reader places: 40 per instance and 8 per subject **(designer's call)**.
  Why: the per-subject half keeps the owner's slot ruling true, that one
  account cannot lock the owner out (review GOAL-15). The instance half,
  held for the whole request, bounds memory: with the framework's
  shapes one request held at most 3.82 MiB live, so 40 places hold at
  most 152.8 MiB, a share of 305.6 MiB of the heap goal, 318.4 MiB with
  B2's 12.8 MiB baseline, 81.6 MiB under the 400 MiB `GOMEMLIMIT`
  (Scaling, "Memory"; review SCL-17, INF-9, GOAL-23). Of the changes
  weighed, fewer places is the one callers see least: it changes nothing
  below 40 requests in progress at once, while at the 20 requests a
  second Scaling holds the framework to, at most 1 was. 40 keeps the 32
  slots reachable, so `connector busy, try again` still has a cause.
  Over, each measured as the chosen one was, with the bound as places ×
  the heaviest shape's peak, its heap goal as twice that plus B2's 12.8
  MiB baseline, and, in brackets, the heap goal offered 1,000 requests a
  second with `GOMEMLIMIT=400MiB` and `GOMAXPROCS` of 1, 2 and 4:
  - 64 places, revision 17's: a bound of 244.5 MiB live, a heap goal of
    501.8 MiB, over the limit (247.6 to 347.7 MiB);
  - 32 places: 122.2 MiB live, a goal of 257.2 MiB (158.7 to 166.0 MiB),
    but every running call then holds one of 32 places, so the 32 slots
    can never all be taken and the busy text has no cause;
  - 64 places with a 64 KiB body cap: one request held 3.42 MiB, since
    the 256 KiB result dominates, so 218.9 MiB live and a goal of 450.6
    MiB, over the limit (159.6 to 263.7 MiB);
  - 64 places with a 64 KiB result cap: 2.92 MiB a request, 186.9 MiB
    live, a goal of 386.6 MiB, 13.4 MiB under the limit (185.0 to 218.1
    MiB);
  - 64 places with 128 KiB body and result caps: 2.17 MiB a request,
    138.9 MiB live, a goal of 290.6 MiB (133.9 to 158.8 MiB), but every
    caller with a body or a result between 128 and 256 KiB is refused, at
    any load;
  - a per-subject pool alone, which would reopen the lockout.

  Accepts: one subject's ninth request gets `503` while places are free;
  five accounts together can fill all 40 (M16; Scaling, "Concurrency");
  and 41 requests in progress at once get a `503` where 64 got none.
- A reader place is held until the answer is written, or cut, and the SDK
  is done, and a body over 8,192 JSON values or deeper than 32 gets
  `413` before the SDK sees it **(designer's call)**. Why: the memory
  bound must hold for any arguments a signed-in caller sends, at any
  request rate. Held to the end, the places bound every copy and decode
  the framework and the SDK make of a request, the result, its encoding
  and its write included, and the caps hold one request's peak to 3.82
  MiB, so at most 152.8 MiB at once; offered 1,000 requests a second,
  the heap goal peaked at 180.1 to 195.3 MiB (Scaling, "Memory";
  M20–M23). Without the caps one request held 14.44 MiB. 8,192 values
  leave room for a trip day-plan of about 680 items ("Body shape"); at
  16,384, a flood of arguments at the cap reached 472.2 MiB of heap, from
  their garbage. The 32 levels keep stacks small: 994 levels, under the
  SDK's 1,000, grew a goroutine's stack by 2.00 to 2.53 MiB. Over:
  releasing the place when a call takes a slot or is answered, which
  leaves the request's copies, from then until `ServeHTTP` returns, held
  by neither a place nor a slot (even with the slot held to the end, the
  heap reached 813.5 MiB at 1,000 requests a second with `GOMAXPROCS=1`
  and a 4,096-value cap); a scan of `arguments` alone, which leaves
  `_meta` unbounded; and a lower body byte cap alone, with no scan
  (review GOAL-24). A byte cap bounds neither values nor what they decode
  into: a 64 KiB body held 21,821 values, nearly all `{}`, or 32,728
  numbers, 2.7 and 4 times the value cap. For the framework's own
  `values` shape it would meet goal 10: 16,366 one-key objects in 64 KiB
  held 3.12 to 3.50 MiB, 140 MiB for 40. But what a value costs once
  decoded is the app's `In` (Scaling, "Memory", "The app's `In`"): those
  21,821 `{}`, decoded into the 320-byte stop, held 10.89 to 13.69 MiB
  with `GOMAXPROCS` of 1 to 4, where the value cap holds the same `In`
  to 4.17 to 5.32 MiB at 256 KiB, and 40 × 13.69 MiB is 547.6 MiB live,
  past the host; the 32,728 numbers, decoded into a slice of `int`, held
  1.09 to 1.52 MiB, against 0.34 MiB for 8,191 under the caps. Depth:
  the SDK refuses past 1,000 levels itself (internal/json/json.go:21,
  41), and a 64 KiB body with arguments 994 deep was served with `200`,
  growing a goroutine's stack by 0.25 to 1.28 MiB, where the scan's 32
  levels refuse it with `413`. So the scan is what bounds an app's `In`,
  by value, and the depth cap comes with it. The 256 KiB and 8,192 caps
  are the framework's, not a measured need: no app's tools are written
  yet, thetraveler's repository has no commits, and "Load" gives calls,
  not sizes. That is acceptable because the memory bound comes from the
  value cap and the places, not from the byte cap's size, which costs
  the `both` shape's buffers, 3.82 MiB a request, within goal 10; an app
  whose input outgrows them splits it across calls. Accepts: a running call
  holds a place as well as a slot, so a subject's ninth request in
  progress gets `503` rather than `connector busy, try again`, and slow
  handlers and clients that do not read fill places too (M10, M11, M23);
  and a larger input must be split across calls.
- The connector is served outside `TimeoutMW`, and `pkg/mcp` runs
  `TimeoutMW`'s own cut and buffer, `pkghttp.Buffered`, inside the
  reader place **(designer's call)**. Why: `TimeoutMW` holds a buffered
  answer after `pkg/mcp` returns until the client reads it
  (pkg/http/middleware.go:177), outside every place, so clients that do
  not read held 432.5 MiB of heap at 20 requests a second in revision 17
  (review SCL-18, INF-9); with the write inside the place they held at
  most a 74.3 MiB heap goal (Scaling, "Memory"). And `TimeoutMW` lets a
  request with `Upgrade: websocket` through with no cut
  (middleware.go:157-160), so a caller could lift the 10 s on its own
  calls; `Buffered` has no `Upgrade` check (review SEC-22; M23).
  `Buffered` is `TimeoutMW`'s body after that check, moved into one
  exported function that both call, so the `504` body, the header copy
  and the panic re-raise are one piece of code and cannot drift (review
  QLT-33). The skip is a route match, `connectorMatch`, not a list of
  paths, so a templated connector path such as `/{x}` is matched as the router
  matches it, and an app route that shadows the connector keeps
  `TimeoutMW` (Fit, the `Handler()` row). Over: a byte budget on
  `TimeoutMW`'s held answers, or a shorter write timeout, both
  `pkg/http` changes that every route would see; refusing a connector
  request that carries `Upgrade`, which leaves the buffer outside the
  places; a skip set of exact paths that `mountConnector` registers,
  which a templated path defeats; a second copy of the cut and buffer in
  `pkg/mcp`, revision 18's, which can drift from `TimeoutMW`'s; and
  calling `TimeoutMW` itself on a copy of the request with `Upgrade`
  removed, which must either copy the header map, up to the 1 MiB
  net/http reads and 15.1 MiB once parsed (Scaling, "What breaks
  first"), or delete the header from the caller's map, which net/http
  forbids ("Except for reading the body, handlers should not modify the
  provided Request", src/net/http/server.go:78-79 at go1.25.0).
  Accepts: a client that does not read holds a place for up to the 15 s
  write timeout, and one subject's 8 fill first (M23); one more exported
  function in `pkg/http`, with its own tests (T1–T5); `Handler()` tries one route
  on every request; and `TimeoutMW`'s buffer and websocket bypass on
  other routes go to the `pkg/http` server-limits design (Non-goals),
  since narrowing the bypass changes which requests every app's routes
  cut, a change to goal 8 for apps with no connector.
- The connector's 10 s starts when its reader place is taken, after
  sign-in, so a request that waited for the key set still gets its full
  10 s, up to about 15 s end to end **(designer's call)**. Why: the cut
  runs inside the place, where `Buffered` starts it, and a place is
  taken after sign-in; counting from the request's start would need the
  start time carried from `RequestID` or `RequestLogger` as a context
  value, one more framework value for a wait of at most 5 s that comes
  only after a restart or a key rotation (review QLT-35). Over: 10 s from
  the request's start, read from such a value. Accepts: a connector
  request can take up to about 15 s end to end where other routes take
  10 s, and a slow body is cut at 10 s from its place while its read
  goes on to its end or the 15 s read timeout (M16, M23).
- Both holds on a reader place are taken before `Buffered` runs, and the
  goroutine's hold is dropped inside the handler `Buffered` runs, so on
  every path but a cut both are gone when `ServeHTTP` returns
  **(designer's call)**. Why: with the goroutine's drop after its
  signal, as revision 18's copy had it, the goroutine could be the last
  holder after the client had its answer: 6 of 2,000 calls read a reader
  count of 1 right after `ServeHTTP` returned (review FUN-65), so every
  "zero afterwards" check would fail at random. Dropping the hold inside
  the handler orders it before `Buffered`'s signal. Taking it before
  `Buffered` runs, rather than inside the handler, means a cut that comes
  before the goroutine starts cannot free the place and see it taken
  again past the cap check. Over: tests that poll the counters until
  they reach zero within a bound, which hides the order instead of
  fixing it. Accepts: `ServeHTTP` counts a hold for a goroutine that does
  not exist yet.
- A panic on the goroutine `Buffered` starts that comes after the cut
  is logged by `Buffered`, as `panic after timeout`, with `request_id`,
  `panic_type` and `stack`, never the value **(designer's call)**. Why: that
  goroutine is outside `Recover`'s reach, and `TimeoutMW` drops a panic
  that comes after its `504`, since its channel is buffered and no one
  reads it any more (pkg/http/middleware.go:166-178), so a fault after
  the cut would vanish (review FUN-64). The fields are Security's for a
  tool's panic, so no panic value reaches a log line through it.
  `TimeoutMW` passes no logger, so other routes keep today's behaviour
  exactly (goal 8; T1). Over: `Recover`'s line, with the value and
  `debug.Stack`, whose frames print argument words; and logging late
  panics on every route, which needs a logger in `TimeoutMW`'s signature
  and changes every app, left to the `pkg/http` server-limits design. Accepts: a
  late panic on another route is still dropped, and `Buffered` takes a
  logger (M10, T2). The panic before the cut is the next entry.
- With a logger, `Buffered` logs a panic before the cut too, as `panic
  before timeout` with Security's fields, writes the `500` problem
  `Recover` writes, and does not raise the value again; with nil, it
  raises it as today **(designer's call)**. Why: raised again, the
  panic reaches `Recover`, which logs its value and `debug.Stack`
  (pkg/http/middleware.go:61-66), the two things Security's Panics rule
  forbids, and the goroutine runs the body read, the shape scan and the
  SDK's parse and dispatch over the caller's bytes, so a fault there can
  carry the caller's text in its value or integers from the request in
  its frames (review SEC-24). A reviewer's probe, `Recover` over
  `TimeoutMW` at 3eeac61 with a handler panicking with a marker, logged
  the marker and a `debug.Stack` trace. The `500` body is `Recover`'s
  (`apierror.Internal("internal server error")`, middleware.go:68), so
  the client sees no change; the line has its own message, since its
  fields differ from `Recover`'s `panic recovered`. `http.ErrAbortHandler`
  is still raised again, so net/http aborts the response as `Recover`
  lets it (middleware.go:57-59). Over: raising a fixed value after
  logging, which still sends `Recover`'s `debug.Stack` of `ServeHTTP`'s
  goroutine to the log; and leaving the before-cut panic to `Recover`,
  as revision 19 did. Accepts: one more branch in `Buffered`, a second
  message beside `panic after timeout`, and a connector `500` that
  `Recover` never logs, so a search for `panic recovered` misses it
  (M10, T3, T5).
- `pkg/mcp` refuses a JSON-RPC batch with a `400` problem before the SDK
  sees it, after the shape scan **(designer's call)**. Why: go-sdk
  v1.8.0 serves a batch when `MCP-Protocol-Version` is absent or older
  than 2025-06-18 (mcp/streamable.go:1445-1453) and runs each call on its
  own goroutine (mcp/server.go:2004, internal/jsonrpc2/conn.go:684), so
  one request under one place could run up to 8 of a subject's calls
  and pile up every answer: a batch of 1,023 calls held 1,623.8 MiB live
  (review SCL-16, SEC-19,
  BLD-27, QLT-23, FUN-52). Claude negotiates 2025-11-25, which has no
  batching. Refused, a request carries one call, so "one call per
  request", the busy text's single source and the place's bound are true
  (API contract, "Batches"). After the scan, so a batch over a cap gets
  the same `413` as any body. Over: keeping batches and bounding the
  answer, which cannot be enforced from outside the SDK, since it holds
  every answer before the first byte is written (mcp/streamable.go:
  1115-1128); and charging a place per call, which changes the place's
  accounting and M20. Accepts: a client that sends batches with an old
  protocol version gets `400`.
- Goal 10 holds connector requests to at most 152.8 MiB of heap at any
  request rate, from any number of signed-in callers, with B2 as its
  evidence; a host that serves a connector has at least 512 MiB and sets
  `GOMEMLIMIT`, which Go reads itself, documented in
  `docs/BEST_PRACTICES.md` §4 beside `ENV=PRODUCTION` with no new config
  key; and an out-of-memory kill has a Failure row **(owner)**. Why: revision 17 held its bound, about 369 MiB live, against
  the host's 512 MiB, while the collector lets the heap grow to about
  twice the live heap, and no goal, test or benchmark checked it (review
  SCL-17, INF-10, GOAL-23). Stated as the heap goal, the connector's
  share is 305.6 MiB, 318.4 MiB with the baseline B2 measures in the
  same run (revision 19), and under `GOMEMLIMIT=400MiB` the collector
  works harder before the heap passes the limit, rather than the host killing the process
  (Scaling, "Memory"; Infrastructure, "Host memory"). Over: the bound in
  Scaling alone, with no goal; and a config key for the limit, which
  repeats the variable the runtime already reads. Accepts: a host under
  512 MiB is outside what goal 10 promises, and from revision 19 one
  without `GOMEMLIMIT` does not start a connector in production (D6); an
  app whose own live heap passes about 40 MiB makes the collector run
  more often near the limit; and an out-of-memory kill loses every request
  in flight (Failure and rollback).
- Goal 10 bounds the connector's own share, and server-wide limits go
  to the `pkg/http` server-limits design, which must merge before any
  app built on this design is opened to the public: header size and the
  time to send headers, open connections, the kernel's send buffers and
  `TimeoutMW`'s buffer on other routes **(owner)**. Why:
  headers are read before sign-in and before any place, on every route.
  About 34 connections of 1 MiB header lines, with no token, exhaust a
  512 MiB host, and 40 signed-in places with such headers held 604.6 MiB
  live (Scaling, "What breaks first"; review SCL-20). The kernel's send
  buffers grow with open connections, about 0.77 MiB each for a client
  that does not read, outside the places (Scaling, "Memory"; review
  INF-11). Both are the server's, met by every route, so bounding them
  is a server design, and `pkg/http` owns the server; that design was
  already named for `TimeoutMW`'s bypass. Over: (A) capping them in
  `Run` here: `MaxHeaderBytes` sized to the 8 KiB token cap plus room
  (headers of about 16 KB held 0.26 MiB a place, 10.5 MiB for 40), a
  `ReadHeaderTimeout`, and a cap on open connections through a limited
  listener, with tests and a B2 shape with headers at the cap. That is
  one more exception to goal 8, every app answering larger headers with
  `431`, and a second server design inside this one. Accepts: until the
  `pkg/http` server-limits design merges, no app on this design is
  opened to the public, so
  thetraveler's part 3 deploy waits on it, and goal 10 says nothing of
  headers or connections.
- `pkg/logger`'s sink joins the `pkg/http` server-limits design's
  scope, and this design states that design's inherited questions
  without designing them: a write bounded in size or by a deadline that
  drops and counts instead of blocking, a mark when the sampler drops
  lines (zap's `SamplerHook`), the logged request line's length, and
  the log volume against the chosen host's limits **(designer's call,
  extending the owner's Q8 ruling)**.
  Why: a blocked stderr, the sampler and the volume are `pkg/logger`'s
  behaviour on every route of every app through `RequestLogger`, not
  something the connector adds, and the owner sent server-wide limits
  to that design, which must merge before any public use (review
  SCL-28, SEC-25, INF-15, FUN-78). Over: designing the logger's sink
  here, which changes every route of every app and needs its own
  review. Over: leaving it unowned, which leaves a public app with a
  sink that can stop it and nothing that says who fixes it. Accepts:
  until that design merges, a blocked sink parks requests with no bound
  (Scaling, "What breaks first"), a sampled second leaves no mark
  (Security, "Logs and errors") and the total volume has no bound
  (Infrastructure, "Log destination"); none of
  this reaches the public, since that design gates public use.
- No log-ingest precondition is sized here; Infrastructure, "Log
  destination", names the destination, the connector's line sizes, the
  expected volume and the connector's own `tool call` and `tool panic`
  volume at 20 and 200 a second, and hands the rest on **(designer's call)**. Why: the
  `request` line, and so the total, has no byte bound until the
  `pkg/http` server-limits design caps it: `RequestLogger` logs the
  caller's path, before sign-in, up to about 1 MiB, about 2 MB escaped,
  so no figure for the total would hold (review INF-16, SCL-31), while
  the size of a `tool call` or `tool panic` line is set by the framework
  and the SDK, not the client (review SCL-32, SCL-33, INF-17); and no goal asks for a precondition
  (review GOAL-36). Over: sizing ingest at the sampler's ceiling, as
  revision 26 did, which is no ceiling, since the sampler counts lines,
  not bytes. Over: truncating the path in `RequestLogger` here, which
  changes every route's log line in every app; that is the
  server-limits design's. Accepts: the destination is named with what
  the connector adds, and the host's ingest is checked against
  whatever that design bounds, in thetraveler's part 3.
- Goal 10 is 40 × the app's own heaviest request shape, which each app
  measures over its own tools with `mcptest.RequestHeap`, the call B2
  makes, before it deploys, and a figure
  over its bound blocks the PR **(designer's call)**. Why: the body caps
  count values, not decoded bytes, so what a request holds depends on
  the app's `In`: the same 24,645-byte body held 0.67 to 0.73 MiB
  decoded into the framework's 8-byte element and 4.17 to 5.32 MiB into
  a 320-byte stop, 212.8 MiB for 40 (Scaling, "Memory"; review SCL-21).
  thetraveler's `In` types are not written, so no figure here can bound
  them; B2 over the app's own tools can, and `pkg/mcp/CLAUDE.md` tells
  tool authors how to keep it low. B2 stays evidence, outside CI
  (owner), but evidence that shows the bound failing blocks the PR, so
  it is a reviewer-read gate whose bounds are its pass line, and the
  final whole-branch reviewer reads it (review GOAL-23, GOAL-33). The baseline is the
  one B2 measures in the same run, 12.3 to 12.8 MiB for the framework,
  not a throwaway process's 21.1 MiB. Over: a startup check that refuses
  an `In` whose slice or map element is larger than a set size, a new
  panic that rejects plausible types; and sizing the value cap or the
  places by a worst element size the design states, smaller inputs for
  every app. Accepts: goal 10's figure for an app is that app's B2 run,
  and its acceptance includes one.
- In production, an app with a connector does not start without a
  memory limit **(designer's call)**. Why: goal 10 holds only under
  `GOMEMLIMIT`, and every other production host rule here fails at
  startup: a missing `ENV=PRODUCTION`, a weak `postgres_sslmode`, an
  empty Postgres user or password (review INF-12). `debug.SetMemoryLimit(-1)`
  reads the limit without changing it ("Registration mistakes"). Over: a
  warning line at startup, which a host owner may not read before the
  first out-of-memory kill; and no check, with the rule in
  `docs/BEST_PRACTICES.md` alone. Accepts: a limit above what the host
  has passes, since the process cannot see the host's size, and a
  production app with a connector cannot run without the variable, even
  on a large host (D6).
- The body scan counts structure whatever the syntax, so a body over a
  cap gets `413` whether or not it is valid JSON, and depth counts
  objects and arrays only, as the SDK's own limit does **(owner)**. Why: the caps bound what a body can make the SDK hold, and
  the SDK's own depth check reads bytes the same way, valid or not
  (internal/json/json.go:46-83), so a body that is not JSON is bounded
  like one that is (API contract, "Body shape"; review BLD-30, QLT-28,
  FUN-53). Over: `json.Valid` first, scanning only valid bodies, which
  hands deep invalid input to the SDK: with no scan, 994 levels of
  invalid JSON grew a goroutine's stack by 0.50 to 0.75 MiB, against 1.25
  to 1.53 MiB for the same depth valid (review QLT-29); and counting with
  `json.Decoder.Token`, which allocated 1.44 to 1.74 MB for a 256 KiB
  body, in 99 to 49,197 allocations, and took 1.24 to 5.09 ms, where the
  scan allocates nothing and takes 0.12 to 0.29 ms (Scaling, "Hot path,
  per request"). Accepts: a hand scanner whose count must agree with
  encoding/json's reading, held to it by M21's differential test against
  `json.Decoder.Token` on valid input and by FUN-54's hostile strings
  (M21, M22); and a `text/plain` body over a cap gets `413`, not the
  SDK's `415` (API contract, "The front, in order").
- The scan reads a body byte by byte by stated rules: whitespace is never
  part of a run, a run is a maximal sequence of other bytes that are not
  structural and not `"`, a string is in a key's place after `{` or `,`
  in an object, and depth never goes below zero **(designer's call)**.
  Why: revision 18 left whitespace, surplus closers and a key's place
  open, so a pretty-printed body's count could differ by up to a third at
  the 8,192 boundary, and a depth allowed below zero would let `]]]]`
  and 33 `[` pass the depth cap (review BLD-33). These rules give
  encoding/json's count on valid JSON, held by M21's differential test.
  Over: counting whitespace, which makes the cap depend on how a client
  spaces its JSON; and a stack of opener kinds, which needs memory that
  grows with depth where one counter does. Accepts: a closer of the
  wrong kind still closes a level, under the owner's ruling, and the SDK
  refuses such a body.
- A body with any byte other than whitespace after its first JSON value
  gets `pkg/mcp`'s `400` problem before the SDK sees it **(owner,
  2026-12-14)**. This is a syntax decision the owner's scan ruling,
  which counts structure only, did not give (review GOAL-28, FUN-61), so
  it went to the owner, who chose the refusal. Both sides, as put:
  - For the refusal: no goal requires it. Goal 5's caps already bound a
    trailing body, since the scan reads every byte against 8,192 values
    and 32 levels, and goal 9 is not touched. The reason to refuse is
    that bytes after a complete message at an untrusted edge are a
    client bug or an attempt to smuggle a second message past the scan,
    which go-sdk v1.8.0 would otherwise drop unread: a `tools/call`
    followed by `,,,`, by a second call or by `{"a":1}` was served with
    `200` and its handler run (internal/json/json.go:40-45). The scan
    already tracks where the first value ends, so the check is one more
    state. Its cost: a fifth scan rule over unvalidated input (wrong-kind
    closers, surplus closers, a scalar body), a response row, M21's
    trailing cases, and a `text/plain` interaction.
  - Against: the SDK serves the first message and ignores the rest, a
    text change with no code: no fifth scan rule, no response row, no
    M21 trailing cases, and M21 states the SDK's real answer, `200` on
    the first message. Bytes nobody reads stay inside what the caps
    allow, and the SDK's plain-text `400` answers a body that is not
    JSON-RPC.

  The text carries the refusal wherever it appears
  (API contract, "The front, in order" and "Body shape", the response
  table; Scaling, "Hot path"; Security, "Input at the edge"; M21;
  Delivery). Accepts: a client that appends
  anything to its message gets `400`, as a problem rather than the
  SDK's plain text (M21).
- A decode failure's text is `pkg/mcp`'s own: from a
  `*json.UnmarshalTypeError`, only the JSON field path and the JSON type
  wanted; an `mcp.Errorf` on the error's chain as a handler's is sent;
  anything else `invalid arguments` **(owner)**. Why:
  encoding/json's text quotes the literal, such as `number ` and the
  number as sent, with no cut (src/encoding/json/decode.go:135-140,
  1005-1021 at go1.25.0), and an `In` field's own `UnmarshalJSON` can
  quote the value, while goal 9 keeps tool arguments out of error bodies
  (review GOAL-22, SEC-20; API contract, the connector's response table).
  The path and the type come from `In`'s declaration, not from the
  caller, and are enough for Claude to correct the call. Goal 9's
  exception, the validator's message quoting the caller's own argument
  back to that caller (owner), covers the schema refusal only; the
  decode text stays outside it and quotes no literal. From revision 19
  the decode into `any`, before the schema check, goes through the same
  writer, so a number such as `1e400` reads `invalid arguments` rather
  than encoding/json's text with the whole literal
  (src/encoding/json/decode.go:838-846; review SEC-23, GOAL-26). Over:
  the decoder's text cut at 1 KiB with goal 9 narrowed, which still returns a quoted argument; and `internal error` for every
  decode failure, which gives Claude nothing to correct. Accepts: an
  app's `UnmarshalJSON` that wants its message seen returns an
  `mcp.Errorf`, and any other error it returns reads `invalid arguments`
  (M18, L2).
- `pkghttp.RequestID` keeps a client's `X-Request-Id` only when it is 1
  to 64 bytes of `[A-Za-z0-9._-]`, and otherwise makes 16 random hex
  digits, in §3, in every app, as goal 8's fourth exception
  **(owner)**. It was planned for §2, which merged without it, so §3's
  PR carries it (review BLD-34). Why: today it keeps any value as sent
  (pkg/http/middleware.go:34-46 at 396643b), up to Go's default 1 MiB of
  headers, and the framework's and the connector's log lines carry it,
  so a caller could put a tool argument into every log line of its
  request, which goal 9 rules out (review SEC-21; Fit, the
  `pkghttp.RequestID` row; L1, L2). Every app runs `RequestID`, so the
  rule changes apps with no sign-in and no connector (review GOAL-25).
  Who reads the header today: in this repo at 3eeac61, `RequestID` sets
  it (pkg/http/middleware.go:36-44), `Recover`, `RequestLogger` and
  `Controller.Problem` log it (middleware.go:65, 115;
  pkg/http/http.go:289), and two tests read it,
  pkg/http/middleware_test.go:36-53, which sends `upstream-id` and sees
  it kept, and app/controller/orders/controller_test.go:53, which checks
  that it is not empty; in recruiter at e1bd8d8, its applications
  controller test checks that it is not empty
  (app/controller/applications/controller_test.go:85, 103), and
  docs/specs/api-standard-design.md:107 and 165 describe it; thetraveler
  has no commits. No code in either repo sends an id of its own outside
  tests, and every id those tests send is kept. Over: (b) replacing the
  id only while sign-in or a connector is registered, which keeps two
  behaviours of one middleware and the tests for both, and changes an
  app's log lines on the day it adds sign-in; never keeping the client's
  id, which loses the id a proxy in front sets to follow a request
  across hops; and escaping the value, which bounds neither its length
  nor what it says. Accepts: a proxy whose ids hold other bytes, or run
  past 64, has them replaced in every app, so its id and the app's no
  longer match (L1).
- `pkg/mcp` registers tools with the SDK's low-level `Server.AddTool`
  (mcp/server.go:315), not the generic `AddTool[In, Out]`
  (mcp/server.go:365-470) **(designer's call)**. Why: the generic path
  decodes `In` inside the SDK (mcp/server.go:412), on the goroutine
  jsonrpc2 starts for the call (internal/jsonrpc2/conn.go:684), where a
  panic in an `In` field's `UnmarshalJSON` cannot be recovered and ends
  the process (M17); it sends an `outputSchema` the design leaves out
  (mcp/server.go:387-389, 464); its decode and marshal errors would reach
  the caller as the SDK writes them (mcp/server.go:413-415, 457), not
  with the decode text above; and the result cap and the masking must
  run before the result is marshalled for the wire, which the SDK does
  itself (review QLT-30; Approaches, "Serving the connector"). Over: the
  generic `AddTool`, which leaves less code in `pkg/mcp`. Accepts:
  `pkg/mcp` writes the decode, the recover, the result cap and the
  masking itself, held by M17 to M19.
- `.basetobase/ci/local.yml` sets `sslmode: disable` **(designer's call)**.
  Why: the file must track every key in `config.yml`
  (.basetobase/CLAUDE.md:14), CI's Postgres has no TLS, and CI does not
  run with `ENV=PRODUCTION`, so `disable` is allowed there (Fit, the
  paragraph after "On main, from §1 and §2"; D4). Over: leaving the key out, which gives
  the same DSN but breaks that tracking rule (review QLT-9). Accepts: CI
  never makes a TLS connection; D3 checks only the DSN string.
- The DSN is built by an unexported `dsn` that tests call directly
  **(designer's call)**. Why: the suite runs with no database ("How
  we'll know it works") and `connect` opens one
  (pkg/postgres/service.go:132), so the TLS, production and escaping
  rules are tested on the string `dsn` returns (D3; review BLD-9,
  FUN-21). Over: testing through `connect` against a real Postgres,
  which needs one with TLS and one without in CI. Accepts: D3 proves the
  string, not that a server accepts its TLS mode; that is first seen in
  thetraveler's deploy (Infrastructure, "Hosting").
- Redaction covers the raw password, its escaped form and the whole DSN,
  and is tested through an unexported `open` variable
  **(designer's call)**. Why: a driver error can quote the password in
  any of those three forms (review SEC-14), and only a stub whose error
  quotes all three lets D3's control show the test can fail (review
  FUN-31). Over: replacing the raw password only, which leaves its
  escaped form and the DSN in the logged line. Accepts: a package
  variable kept for tests alone, and a logged error that also hides the
  host and database wherever it quotes the whole DSN (D3).
- Redaction skips an empty password, and otherwise hides every occurrence
  of the password **(owner)**.
- `auth_issuer` is an absolute URL with no trailing slash, and
  `auth_resource` and a set `auth_jwks_url` are absolute URLs, all by the
  one rule in Infrastructure, "Absolute URL", checked in the order of
  "Sign-in config checks" **(designer's call)**. Why: `iss` must
  equal `auth_issuer` exactly, so an issuer with no scheme turns every token
  into a `401` before any key fetch, and nothing is logged; a key-set URL
  with no scheme turns every well-formed token into a `503` the same way;
  a startup panic names the key instead (A13, A17). The rule reads the
  value as written, so `HTTPS://` fails it rather than passing it and
  failing the production `https://` check (review BLD-23). Over:
  accepting any string, which hides the typo until the first sign-in
  fails. Accepts: one more startup panic per key, for a value that could
  never verify a token.
- The absolute-URL rule applies whole to all three keys, its query ban
  on `auth_jwks_url` included **(designer's call)**. Why: one rule gives
  one message per key and one list of cases (A13, A17); the reasons for
  its parts are in Infrastructure, "Absolute URL" (review BLD-26). Over:
  a rule per key that lets `auth_jwks_url` keep a query. Accepts: a
  key-set URL that needs a query is refused at startup; the default,
  `<auth_issuer>/oauth2/jwks`, has none.
- With sign-in registered, a request on a public path is answered by the
  framework's own handlers, so no app route can answer it **(designer's
  call)**. Why: the middleware exempts those paths by path alone, so an app
  route that answered one would run with no verified caller, the first
  anti-goal; a startup check of the app's routes cannot see routes
  conditioned on host, headers, queries or a custom matcher
  (**Public-path dispatch**). Over: a startup panic found by walking the
  router (revision 8), which misses those routes. Accepts: the unreached
  app route the **Public-path dispatch** names, with no startup error to
  say so.
- No startup log line names an app route on a public path; `app/CLAUDE.md`
  says such a route is never reached, from §2 **(designer's call)**. Why:
  the decision above accepted no startup error, and a walk that compares
  path templates would miss the conditional routes that made the dispatch
  necessary (**Public-path dispatch**; review QLT-17, FUN-38). Over: a
  startup log line for an app route whose literal template equals a public
  path. Accepts: a developer learns of the shadowing from `app/CLAUDE.md`
  and A16's documented answers.
- The **Public-path dispatch** is an exact map from path to handler, not
  a second `mux.Router` **(designer's call)**. Why: a path is public to
  the middleware and to the dispatch by the same string equality on
  `r.URL.Path`; mux cleans a path holding `//` with a `301` and reads `{`
  as a template, both in gorilla/mux v1.8.1, the version go.mod pins: `ServeHTTP`
  redirects to `cleanPath`'s result unless `SkipClean` is set
  (mux.go:175-192), and every route path is parsed for braces
  (regexp.go:41-43) (review FUN-36; A11). Over: a framework-only `mux.Router`. Accepts: the `405`
  answer is written by the framework (`methodNotAllowed`), not by mux.
- The middleware and the dispatch each test `r.URL.Path` against
  **`PublicPaths()`**, and no shared predicate is exported
  **(designer's call)**. Why: one list, one field, and a test that fails on
  drift: A16's encoded-path cases fail if either side keys on
  `EscapedPath()` or `RequestURI` (review QLT-16). Over: an exported
  predicate in `pkg/auth`, such as `IsPublic(r) bool`, called by both, or a
  context stamp the middleware sets. Accepts: the one-line test is written
  twice, in `pkg/auth` and in `app`, tied only by A16.
- No benchmark is added for the dispatch **(designer's call)**. Why: B1
  measures the connector, and the dispatch's cost is one map lookup,
  below anything B1 can resolve (Scaling, "Hot path, per request"; review
  SCL-13). Over: extending B1, or a sibling benchmark for `/health` and a
  request on another path. Accepts: the dispatch's cost is stated, not
  measured.
- `auth.Service` gains `PublicPaths() []string` **(designer's call)**.
  Why: the service owns the list it builds in `NewService`, and both the
  middleware and the dispatch read that one list (API contract,
  **`PublicPaths()`**; review BLD-21). Over: an exported package function
  such as `auth.PublicPaths(svc)`. Accepts: every `auth.Service` fake in a
  consumer's tests gains one method (Fit, `auth.Service` row).
- A connector path clashes with a route on the router that answers it
  under any method **(designer's call)**. Why: a `GET`-only `/mcp` app
  route next to a `POST` connector at `/mcp` is a mistake either way (API
  contract, "Registration mistakes"; review QLT-14). Over: counting only a
  route that answers `POST`; and rejecting any app route with a
  conditional matcher, which cannot be done completely, because
  gorilla/mux v1.8.1's `Route` has getters for the path, queries, methods
  and host but none for `Headers`, `Schemes` or `MatcherFunc`
  conditions (route.go:638-733). Accepts: an app cannot share a
  connector path across methods (M14); and the check sees only routes
  that a request carrying just the method and the connector path meets,
  so an app route with a `Host`, `Headers`, `Queries`, `Schemes` or
  `MatcherFunc` condition is not seen and answers the requests that meet
  it instead of the connector, with sign-in still applied (review
  QLT-19, FUN-41; M14).
- A connector path that gorilla/mux cannot parse stops startup, checked
  right after the `/` check **(designer's call)**. Why: mux v1.8.1
  records the parse error on the route instead of panicking, and a route
  holding an error never matches (route.go:41-43, 363-366), so an app
  with `app.MCP("/mcp{", …)` starts and no call ever reaches its
  connector (API contract, "Registration mistakes"; M14). A path that
  cannot be parsed can never be served, so it is refused before the
  public-path and clash checks read it. Over: leaving the route as mux
  built it, which shows the mistake only at the first real call.
  Accepts: the panic quotes mux's error text, which can change with
  mux's version, and M14 pins it for v1.8.1.
- A connector path that mux's path cleaning changes, or that holds `%`,
  stops startup, checked right after the parse check **(owner)**. Why: gorilla/mux v1.8.1 answers a request on a path its
  `cleanPath` changes with a `301` to the cleaned path (mux.go:175-190,
  464-479), and matches the decoded `r.URL.Path`, so a connector at
  `/a//b`, `/a/../b` or `/mcp%2F` starts and is never reached (API
  contract, "Registration mistakes"; review QLT-27; M14). Over: cleaning
  the path at registration, which serves the connector somewhere other
  than the path the app wrote; and setting the router's `SkipClean`,
  which changes how every app route is matched. Accepts: a connector
  path cannot hold `%`, so a character that would need escaping is not
  allowed, and templates such as `/{x}` stay accepted (A18).
- An embedded struct in `In` whose `json` tag has a name or `-` stops
  startup **(designer's call)**, and revision 18 extends the check into
  one walk of `In`'s type, `checkIn`, in `pkg/mcp/tool.go` and from
  revision 25 in `pkg/mcp/internal/shape`, run after
  schema inference and replacing `dropPointerRequired`, which also stops
  startup on an embedded field that is not a struct or a pointer to one,
  a `,string` option, and two fields of one struct with one JSON name,
  and lists the no-schema panic **(owner)**. Why: in each
  case jsonschema-go v0.4.3 and encoding/json read `In` differently.
  jsonschema-go lists an embedded struct's fields at its parent's level
  whatever its tag and gives an embedded field no property of its own
  (jsonschema/infer.go:253-291), and keeps the last of two fields with
  one name (infer.go:338), while encoding/json reads a named tag as one
  field, `-` as no field, an embedded non-struct as a field named after
  its type, `,string` as a quoted value, and drops two equal fields
  (src/encoding/json/encode.go:1163, 1182-1189, 1194, 1343-1351 at
  go1.25.0). So arguments that pass the schema never reach the handler,
  or reach it changed, and nothing says so (API contract, "Registration
  mistakes" and **The shape walk**; review QLT-24, QLT-25, BLD-29,
  QLT-26, FUN-57, FUN-58; M14). One walk keeps one reading of the tag,
  `jsonName`, and one order of checks; after inference, a recursive `In`
  is already refused, except one that recurses only through embedded
  fields, and the walk keeps a set of types seen there, so it always
  ends. Over: decoding `In` by the
  schema's reading of the fields, which means a decoder of our own beside
  encoding/json; a rule in `pkg/mcp/CLAUDE.md` alone, which lets the
  mistake start and fail silently; and a second walk beside
  `dropPointerRequired`, which reads each tag twice. Accepts: an app that
  wants a nested object declares a named field, not a tagged or
  non-struct embedded one, and an embedded struct's tag may hold only
  options such as `,omitempty`; a number sent quoted is declared as a
  string and converted by the handler; and what a type with its own
  `UnmarshalJSON` or `UnmarshalText` accepts, the walk does not check
  (it enters such a type for the pointer job alone, the next entries),
  so keeping it in step with the schema is the app's.
- Revision 19 extends the shape walk **(designer's calls, extending the
  owner's ruling that `In` shapes the schema and the decoder read
  differently stop startup)**: it checks each field's embedding and tag
  before it skips a `-` or unexported field, so an embedded `-` struct
  panics and is never entered; it enters a type with its own
  `UnmarshalJSON` or `UnmarshalText` for the pointer job alone; it adds
  a fifth check, a promoted field hidden by Go name under another JSON
  name (revision 20 restates it by encoding/json's rule, the FUN-69
  entry below); and the two-fields message names both fields and the struct
  whose object holds them. Why: revision 18 skipped a `-` field before
  the embedded check that needed it (review BLD-32); not entering
  custom-decoder types would have made their pointer fields required,
  changing existing `In`s, since jsonschema-go lists such a field, typed
  `["null","string"]`, in `required` (QLT-32); `VisibleFields`, the
  list jsonschema-go reads, hides by Go name while encoding/json hides
  by JSON name, so a hidden field with another JSON name is decoded but
  refused by the schema (FUN-62); the duplicate-name rule's reason
  covered one depth, not two (QLT-36); and one `<struct>` could not name
  two fields declared in two structs (FUN-63). Over: running every check
  inside custom-decoder types, which polices shapes the app decodes
  itself; and checking against encoding/json's own field list, which is
  unexported. Accepts: the walk reads each embedded struct's own fields
  beside `VisibleFields`, and an app renames a field to share or avoid a
  JSON name (M14).
- Goal 11 states that a connector that cannot serve a tool as declared
  stops startup, with M14 as its Done **(designer's call)**. Why:
  revision 18's registration checks served goal 6 alone, which is about
  sign-in, so most of them, the shape checks included, answered no goal
  (review GOAL-27). The `,string` and duplicate-name checks are there
  because jsonschema-go and encoding/json read those shapes differently
  (owner), not for a thetraveler field. Over: listing them under goal 5,
  which is about serving tools, not refusing to start. Accepts: one more
  goal, held by M14 alone.
- The fifth check fires when `reflect.VisibleFields` hides a field that
  encoding/json would decode, by encoding/json's own rule for choosing
  among fields of one JSON name **(designer's call)**. Why: revision 19
  stated it as a field hidden by Go name under another JSON name, and
  said that same-name hiding reads alike in both libraries, which is
  false: in `InU{UA; UB}`, `UB`'s `Name` tagged and `UA`'s not, and in
  `InD`, whose `Name` is tagged `json:"-"`, the schema refuses the name
  while encoding/json sets the embedded field (review FUN-69; reviewer's
  probe re-run, and scratchpad/r17/r20-probe/hidden_test.go, go1.25.0
  and jsonschema-go v0.4.3: a rule built from encode.go:1163,
  1269-1312, 1343-1351 names `UB.Name` and `DB.Name`, and names nothing
  for same-depth pairs both tagged or both untagged). The walk builds
  encoding/json's list on entering each struct, before it skips a `-`
  field, so `InD`'s hiding field is seen. Over: listing the shapes one
  by one, which misses the next one; and reading encoding/json's own
  list, which is unexported. Accepts: the walk restates about forty
  lines of encoding/json's rule, which M14's cases and controls pin to
  go1.25.0's behaviour; a later Go that changes the rule fails M14.
- The fifth check compares the two lists both ways: a field the schema
  lists, that the walk would not skip, and that encoding/json drops
  stops startup with `... is dropped by encoding/json`, checked after
  the struct's fields pass their own checks **(designer's call)**. Why:
  encoding/json drops every field of one JSON name when the shallowest
  are equally tagged, counting fields `VisibleFields` already hid
  (src/encoding/json/encode.go:1343-1351 at go1.25.0), so in `InH` the
  schema requires `x` while `{"x":"v"}` sets nothing, and neither the
  one-way fifth check nor the two-fields check, which sees one listed
  field named `x`, fired (review FUN-71; reviewer's probe re-run, and
  scratchpad/r17/r21-probe/dropped_test.go: it names `Y in <HC>` for
  `InH`, nothing for `InG`, the UA+UC and UB+UD pairs or any control
  of revision 20, and leaves the two-fields cases to their own
  message). Over: counting JSON names for the two-fields check over
  encoding/json's candidates before it chooses, which changes a check
  whose messages and cases are settled. Accepts: a second message for
  the fifth check and one more M14 row; the order, this direction last,
  keeps the earlier checks' messages for the shapes they name.
- An embedded pointer to an unexported struct stops startup, the sixth
  check, `app.MCP tool <name> In embeds *<type> in <struct>, which is
  unexported` **(designer's call)**. Why: jsonschema-go lists the
  struct's fields, so the schema requires them, while encoding/json
  fails every decode with `cannot set embedded pointer to unexported
  struct` (src/encoding/json/decode.go:711-718 at go1.25.0), so no call
  can reach the handler (review QLT-40; reviewer's probe re-run). The
  same struct embedded by value decodes, and the walk enters it: the
  fifth check then sees a field it hides (the `nameBase` probe, Fit
  "The shape walk"). Over: a rule in `pkg/mcp/CLAUDE.md` alone, which
  lets a tool that can never be called start. Accepts: one more message
  and two M14 rows, the case and its by-value control.
- The seventh check tests the struct's own method set: a struct whose
  pointer has `UnmarshalJSON` or `UnmarshalText`
  (`reflect.PointerTo(t).Implements`, encoding/json's test) and that
  does not declare the method itself stops startup, naming the embedded
  field the method comes through; a struct that declares it decodes
  itself, and the walk does the pointer job alone in it
  **(designer's call)**. Why: encoding/json decodes into an addressable
  value, so it finds a method on a pointer receiver
  (src/encoding/json/decode.go:432-492 at go1.25.0), and testing `t`
  alone would miss it (review QLT-39). Revision 20 tested each embedded
  field's type instead, which stopped two embedded decoders at one
  depth, though their selector is ambiguous, the struct has no method,
  and encoding/json decodes both fields (review QLT-41; reviewer's probe
  re-run: `{"a":"x","b":"y"}` set both and called neither method), and
  stopped a struct that declares its own method. A probe
  (scratchpad/r17/r20-probe/shapes_test.go) showed that a promoted
  method is not harmless: encoding/json passes the whole object to it
  and the struct's own fields stay empty, and with `UnmarshalText`
  every object fails the decode. Declared is told from promoted by the
  `<autogenerated>` file Go gives a wrapper (API contract, **The shape
  walk**; scratchpad/r17/r21-probe/promoted_test.go). Over: keeping the
  field test and documenting that the ambiguous pair stops too, which
  refuses a shape that works; comparing method `Func` pointers, which
  differ for declared and promoted methods alike. Accepts: the walk
  reads `runtime.FuncForPC`'s file name, a property of Go's compiler
  that M14's cases and controls pin for go1.25.0.
- On entering a struct the walk checks for an embedded non-struct, down
  the struct's whole embedding by `reflect.Type.Field`, before it asks
  whether the struct decodes itself **(designer's call)**. Why: an `In`
  embedding an interface such as `json.Unmarshaler` has a promoted
  `UnmarshalJSON`, so the decodes-itself question came first and the
  search for the declarer reached the interface, whose method has a
  zero `Func`: `Func.Pointer()` panicked inside `reflect`, or, with the
  interface skipped, the message named no field (review QLT-42;
  round20-probe-corduroy/edge_test.go re-run). Checking the struct's own
  embedded fields alone is not enough: an `In` embedding a struct that
  embeds the interface panics the same way, and `VisibleFields` can hide
  the embedded interface while Go still promotes its method (probe,
  scratchpad/r17/r22-probe/walk). Over: a branch in the declarer search
  that names an interface with the method as the declarer, which needs
  a second message for a shape that is already a mistake, and decoding
  it calls a nil interface. Accepts: one more ordering rule; a tagged
  embedded non-struct gets the not-a-struct message, not the tag
  message; and a struct that declares its own decoding method but
  embeds a non-struct is refused, though encoding/json never reads that
  field, which M14's order cases pin (review FUN-75).
- Revision 20 numbers the new checks sixth (the unexported pointer) and
  seventh (the promoted decoder) **(designer's call)**. Why: the
  seventh is a test of a whole struct, made when the walk enters it, so
  it reads best last in the list, after the checks that look at one
  field. Over: numbering them in the order the review raised
  them, QLT-39 before QLT-40. Accepts: nothing beyond the numbering.
- The `app/` gate in M23 counts entries in the test's own tool, not in
  `pkg/mcp`'s internals **(designer's call)**. Why: an `app` test can
  read only what `pkg/mcp` exports, so a gate on an unexported counter
  could not be built there (review FUN-70). The tool's handler counts
  itself in and blocks, so the test sees 8 entered and the ninth
  refused at the front's step 2, before any handler. Its release step
  waits on 8 returns of `ServeHTTP`, counted in an `http.Handler` the
  test wraps around `Handler()`, since with no cut both holds are gone
  when the connector's `ServeHTTP` returns (review FUN-73). Over:
  exporting a counter for tests, which adds API for one test; retrying
  until `200` within a bound, which hides the order instead of reading
  it; and dropping the step, which leaves release unproved end to end.
  Accepts: the gate proves the places from outside, through a tool and
  the test's own handler, not the semaphore itself.
- `pkg/mcp/mcptest`, an exported test helper, measures an app's
  heaviest request: `Heaviest` builds each tool's candidate bodies by
  a stated rule and `RequestHeap` measures it, and B2 calls it
  **(designer's call)**. Why: goal 10 asks each app to measure its own
  tools, and B2's code lives in `pkg/mcp`'s tests, which no app can
  import (review SCL-22). It is test-only, like `pkg/auth/authtest`,
  takes `testing.TB`, and reads the stand-in result through
  `pkg/mcp/internal/measure`, which apps cannot import. Over: each app
  copying B2, which drifts from the one the bound was set with; and
  generating the bodies at startup, which runs measurement code in
  production. Accepts: a new exported test API with H1–H3, a builder
  that may not reach an `In` whose heaviest shape the rule misses (an
  app then passes its own bodies, which keep their own result), and one
  atomic load and nil check per call on the internal hook.
- `pkg/mcp/internal/measure` gets its own `CLAUDE.md`
  **(designer's call)**. Why: it holds rules a later editor must keep,
  the set and clear rule, the one-way imports that keep it out of a
  cycle, and the one atomic load on every tool call, and the root
  `CLAUDE.md` asks a CLAUDE.md of every directory with a pattern of its
  own (review QLT-43). Over: a section in `pkg/mcp/CLAUDE.md`, which
  leaves the directory without the guide the root rule asks for.
  Accepts: one more short file.
- `mcptest.Heap` holds only `runtime/metrics` figures; B2, in
  `pkg/mcp`'s own test code, reads `VmHWM` from `/proc/self/status`
  itself and logs that it is unavailable where the file is missing
  **(designer's call)**. Why: apps run `RequestHeap` on their own
  machines, macOS among them, where the file does not exist, and
  `Bound()` uses only portable figures (review QLT-44). Over: `HWM`
  reading 0 where the file is missing, a silent wrong figure; and
  `syscall.Getrusage`'s `Maxrss`, whose units differ between Linux and
  macOS, platform code in a `pkg/` helper. Accepts: B2 reads one figure
  outside `RequestHeap`, and an app that wants a resident set reads it
  itself.
- `RequestHeap` serves with an unexported discarding `logger.Logger` in
  `mcptest` **(designer's call)**. Why: `mcp.NewHandler` and
  `auth.NewService` need a logger, and the choice changes what is
  measured: a recording logger keeps every line live, which `GOGC=1`
  counts into `PeakLive` and `Bound()` multiplies by 80 (review
  QLT-45). The line is written while the call holds its place, but at
  most one under 8 KiB a place is being built (an estimate), so it is
  outside the bound by size (review SCL-27). `RequestHeap` is one call of
  `requestHeap` with `discard{}`, and H3's two internal tests show the
  logger given is the one the handler uses and that `discard` keeps
  nothing (review FUN-77). Over: a package variable holding the logger
  constructor, which a test swaps, writable state in a package apps
  import. Over: an exported no-op in
  `pkg/logger`, new public surface whose guide must then say when to
  use it; and a logger parameter on `RequestHeap`, which makes the
  figure depend on the app's logger. Accepts: one more logger double in
  the repo, beside the four in test files, and figures that leave out
  log cost.
- The tool-call line stays inside the place, written through
  `pkg/logger`'s zap logger under its one mutex, and a blocked stderr
  that fills the 40 places is accepted **(designer's call)**. Why: the
  line is part of the call: it carries its `outcome` and `duration_ms`,
  so the wrapper writes it when the call ends, after the handler returns
  and before the SDK encodes the result, inside the place (review
  SCL-27; Scaling, "Hot path, per request"). Either choice parks
  goroutines while the sink is blocked: every request on every route,
  whatever this design picks, parks at `RequestLogger`'s line after its
  answer, with no bound (review SCL-28; Scaling, "What breaks first").
  Inside the place, the connector's own share of that stays bounded: at
  most 40 calls wait, each within its share of `Bound()`, no further
  handler runs, and every further connector request gets `503` and parks
  at `RequestLogger` as any route's answer does, about 20 KiB each (an
  estimate). Over: writing the line after the place is released, which
  avoids no pile-up: it frees the place while the call's goroutine waits
  on the mutex, so calls keep being admitted, handlers keep running and
  their effects land while no client hears of them, and each waiting
  goroutine keeps what the SDK still holds for its call, the body's
  copies and the result, outside any bound. Over: turning off zap's
  stacktrace for `pkg/mcp` alone, a second logger configuration.
  Accepts: a connector with a blocked log sink holds 40 places and
  refuses the rest with `503`, and like every route's answer none
  reaches its client until the sink drains; the bound on parked requests
  is the `pkg/http` server-limits design's (M24 holds the connector's
  part); Error-level lines carry about 2 KiB of zap's stacktrace; B1's
  figures include the line; and zap's sampling, which writes every line
  at the 20 requests a second held to and, past 100 a second of one
  level and message, one in 100, with no mark, until the `pkg/http`
  server-limits design (Security, "Logs and errors").
- A panic in a tool's handler, in the marshal of its `Out` or in the
  decode of its arguments is logged at Error with its own message,
  `tool panic`, and its own sampler count, and the drop mark goes to
  the `pkg/http` server-limits design **(designer's call, extending the
  owner's Q8 ruling for the mark)**. Why: zap's
  sampler counts by level and message (zapcore/sampler.go:214-226), and
  a panic shared Error `tool call` with handler errors and results too
  large, so a signed-in caller who drove cheap handler errors past 100
  a second hid the panic it was provoking (review SEC-25). The new
  message lands in its own bucket (Security, "Logs and errors"; probe,
  scratchpad/r17/r25-probe/bucket), as `panic before timeout` and
  `panic after timeout` already do. Counting by level and message is
  zap's own (zapcore/sampler.go:30, 44-62, 214-226 at v1.28.0), and the
  probe saw it: 104 `tool call` lines and the panic line. M5, M17 and
  M19 pin the message: the panic is `tool panic`, and no `tool call` line is logged
  for it. No committed test runs the sampler: `pkg/logger`'s sampling,
  and any test of it, are the server-limits design's. Over: a sampler
  test here (M25, revision 26), since it tested zap's count rule, not
  this design (review GOAL-37), ran through a copy of `pkg/logger`'s
  wrapper, not the wrapper (QLT-48), and its list of what it fails on
  was wrong (FUN-81). Over: turning sampling off for
  Error in `pkg/logger`, and a `SamplerHook` that counts drops, each a
  change to every route of every app, which is that design's. Accepts:
  one more message for an operator to search; past 100 panics a second
  a panic line is still sampled; and a flood of tokenless requests or
  of handler errors still hides `request` and `tool call` lines with no
  mark until that design lands, accepted because it gates public use;
  and no test here catches a zap release that changes its count rule,
  accepted because the rule is zap's, and the server-limits design owns
  `pkg/logger`'s use of it.
- `pkg/mcp` recovers a tool call's panic at two sites, around the decode
  and around the handler with the marshal, and not in the tool
  wrapper's own code **(designer's call)**. Why: that code is the
  framework's and parses no caller value, since the arguments are
  decoded and handled inside the two sites, so a panic there is a
  framework bug to fix, not one a caller drives; a recover there would
  not keep the process up while the SDK's own code on that goroutine
  has none (internal/jsonrpc2/conn.go:684); and `pkg/logger`'s zap
  production logger, the one `app.MCP` passes, does not panic on a
  write, while one an app hands `mcp.NewHandler` itself that panics is
  the app's fault. Over: a third, deferred recover at the top
  of the wrapper, as revision 29 had (review FUN-84, option (a)), which
  drew questions on its keys, its slot release and its test (review
  BLD-40, BLD-41, QLT-49, FUN-85, FUN-86, GOAL-38). Over: one top
  recover in place of the two (review QLT-50): it would cover `logCall`
  too, so it brings back the guarded write and the call that logs both
  lines, while the two sites hand their panic to the one `logCall`
  every other outcome uses. Accepts:
  a framework bug in the wrapper's own code stops the process, as one in
  the SDK's does (Failure modes).
- `Heaviest`'s `values` rule builds one body for every slice and map it
  reaches, at most 32 per tool, and `RequestHeap` measures each; a
  map's keys fill the bytes its values leave, one zero-padded length
  for all **(designer's call)**. Why: revision 20 ranked collections by
  `reflect.Type.Size()` of the element, which counts none of a map
  entry's key, slot and slack, so a `map[string]bool` lost to a
  `[]int64` while holding 6.6 to 8.3 times as much (review SCL-23;
  reviewer's probe re-run on go1.25.0: 502,400 and 633,280 bytes live
  against 76,168, the larger from a body just over 256 KiB), and the app's bound came out low. Over: a ranking
  with a stated per-entry overhead for maps, which is one more model of
  the runtime to get wrong; and telling apps with map fields to pass
  given bodies, which leaves the default wrong. Accepts: up to 32
  bodies per tool to measure, a slower acceptance run, and a test
  failure for an `In` with more. The framework's goal 10 figures are
  unchanged: B2 sends the framework's four shapes as given bodies, and
  its `values` tool has one collection, the 8-byte slice.
- `Heaviest` fails a tool, naming the tool, the path and the type, when
  a map key, an element or a required field on the rule's way decodes
  itself, and tells the app to pass that tool's bodies as `given`; an
  optional field that decodes itself is left out and not entered
  **(designer's call)**. Why: since revision 21 every collection gets a
  body, and the rule's decimal keys and zero values are refused by such
  a type, so `RequestHeap` failed a valid tool (review SCL-26;
  reviewer's probe re-run: `map[netip.Addr]bool` and `[]time.Time`
  refuse them). A named failure matches the more-than-32 rule: no
  collection is skipped silently. Over: a per-type sample option, an
  argument mapping `reflect.Type` to a JSON value, which adds API that
  only some apps need and still fails when the sample is wrong; and a
  documented rule alone, which leaves the failure unexplained. Accepts:
  an app with such a field writes that tool's bodies itself, and a
  collection inside an optional field that decodes itself is measured
  only by a `given` body.
- One function, `wire.ToolCall`, builds the request body from an
  `Args.Body`, with no whitespace and `id` 1, and `Heaviest`,
  `RequestHeap` and `pkg/mcp`'s tests call it; every size in the rule is
  of that request body, and the string rule fills with as many `\"` as
  fit at 256 KiB **(designer's call)**. Why: `Heaviest` sizes bodies
  against the cap and `RequestHeap` sends them, so the two must agree to
  the byte, and two-byte quotes cannot always fill exactly 256 KiB
  (review BLD-37). Over: saying only "at most 256 KiB", which leaves H1
  no exact length to check. Accepts: a stated byte form, and a string
  body one byte short of the cap when the bytes around the fill are odd.
- The `In` rules `Heaviest` shares with startup, requiredness with a
  pointer optional at every level, the JSON name, the decodes-itself
  test and the declared-or-promoted test, and the shape walk's checks,
  live in one internal package, `pkg/mcp/internal/shape`, which
  `pkg/mcp` and `mcptest` import and which imports neither; `Heaviest`
  first runs `shape.Check` on `In` and fails with startup's message
  **(designer's call)**. Why: the rules are unexported in `pkg/mcp`
  (`inputSchema` and `dropPointerRequired`, pkg/mcp/tool.go:60-113,
  `jsonName`, :115-129, at 4961b6d), `Tool`'s `in` field is
  unexported (:29), and `mcptest` takes `In` as a type parameter, so
  `Heaviest` had no named source for them (review QLT-46). With one
  copy a type `pkg/mcp` refuses never reaches the values rule, and a
  promoted-only decoder fails with the seventh check's message instead
  of the generic one (H1). Over: a second copy in `mcptest`, the logic
  three rounds of review fixed (QLT-39, QLT-41, QLT-42), which drifts,
  and a drift makes `RequestHeap` fail a valid tool or send a body that
  fails the schema. Over: exporting the rules from `pkg/mcp`, public
  surface apps could call and the guide must then explain. Accepts: a
  second internal package with its own `CLAUDE.md` under the root rule,
  as `measure` has (review QLT-43), and `Heaviest` failing with an
  `app.MCP` message, the one an app would meet at startup anyway.
- The request envelope is one function in a third internal package,
  `pkg/mcp/internal/wire`, which `mcptest` and `pkg/mcp`'s tests call;
  the serving fixture is not shared: package `mcp`'s tests keep
  `newConnector` and `token`, and `RequestHeap`'s composition is
  `mcptest`'s own **(designer's call)**. Why: `rpc` and `toolCall`
  (pkg/mcp/helpers_test.go:121-135 at 4961b6d) already built the
  envelope byte for byte, so M8, H1 and the cap tests rested on a form
  written twice (review QLT-47). A package of its own, not `shape`,
  since the envelope is the wire form of a request, not a rule about
  `In`'s type. The fixture cannot be shared: package `mcp`'s tests are
  internal tests and cannot import `mcptest`, which imports `pkg/mcp`.
  Over: putting the envelope in `shape`, which mixes the two. Over: a
  test that compares two copies' bytes, which keeps two copies. Over:
  moving package `mcp`'s tests to `mcp_test` to use `mcptest`'s
  fixture, which loses the unexported counters they read. Accepts: a
  third `internal/` package with its own `CLAUDE.md`, and two
  compositions of sign-in and handler, a few lines each, one for unit
  tests and one with a real listener and the hook.
- `Heaviest` and its decodes-itself test read through arrays as through
  pointers **(designer's call)**. Why: an array element that is itself
  an array, such as `[][2]time.Time`, hid its `time.Time` from the test,
  so `RequestHeap` failed with the generic message instead of the one
  that tells the app what to do; and a slice inside an array's element
  went unmeasured (review FUN-76; reviewer's probe re-run on go1.25.0:
  `parsing time ""` for all three shapes). Over: testing an array
  element as written, which leaves both. Accepts: an optional array on
  the way to a collection is put in whole, at its length. The shape walk
  at startup already goes through arrays (**The shape walk**), so it is
  unchanged.
- B2's pass line is three comparisons: `PeakLive` at most 3.82 MiB,
  `GoalPeak` at most 305.6 MiB plus `Baseline`, and `Heap.Bound()` (2 ×
  40 × `PeakLive` + `Baseline`) at most 400 MiB; 40 × `PeakLive` is
  reported as the first's product, and `OSPeak`, the resident set and
  the full-places live peak are evidence **(designer's call)**. Why: B2
  named bounds but not the `Heap` field each is held against, so a
  builder could not write its report (review BLD-38); and `GoalPeak`'s
  comparison is relative to `Baseline`, so a 100 MiB baseline passed it
  with a bound of 405.6 MiB, over goal 10's 400 MiB, while 40 ×
  `PeakLive` was the first comparison times 40 (review GOAL-35).
  `PeakLive` catches a heavier request, `GoalPeak` memory that grows
  with places held together, and `Bound()` a baseline that grows (How
  we'll know it works, B2). Over: holding `OSPeak` to 318.4 MiB as well,
  which counts memory Go holds beyond the heap and the bound was not set
  for. Over: holding `Baseline` to 12.8 MiB, which fails a harmless
  allocation at startup that still fits under 400 MiB. Over: keeping 40
  × `PeakLive` as a comparison, which is three in name and two in
  effect. Accepts: the 40-place figure is derived from one request's,
  and the measured full-places peak is read, not compared.
- The measurement hook is `measure.Current`, an
  `atomic.Pointer[measure.Hook]` that `RequestHeap` sets by
  compare-and-swap before its handler and server start and clears once
  the counters read zero; the hook's result hold has its own mutex, and
  its read of the reader count goes through an accessor `pkg/mcp`
  registers, which takes `pkg/mcp`'s mutex **(designer's call)**. Why:
  every tool call in the process reads the hook, and 32 handlers write
  its hold at once, so each needs a stated guard; the accessor keeps
  `measure` from importing `pkg/mcp`, which imports it (review SCL-24).
  Over: a plain package variable, which races with every tool call; and
  forbidding `t.Parallel` in the doc alone, which lets a second run
  corrupt the first. Accepts: a test package that calls `RequestHeap`
  runs no parallel connector tests, H3 checks the hook is cleared and a
  second run fails, and Scaling's "Concurrency" names the hook as
  shared state.
- B1 is kept as the evidence for Scaling's "Hot path" figures, with no
  pass line: the final reviewer compares its output with them, and a
  figure more than twice Scaling's is a finding to explain, not a block
  **(designer's call)**. Why: the hot-path numbers the design states
  were measured once, in a throwaway test, and are otherwise claims
  nobody re-measures at the merged code (review GOAL-32). Over:
  dropping B1, which leaves those figures unchecked. Accepts: a
  benchmark no goal can fail, in the largest PR of the design.
- B2 is a reviewer-read gate and B1 is not: B2's bounds are its pass
  line, B1 has none, and the heading over them reads "Measured, not CI
  gates" **(designer's call)**. Why: goal 10 and B2 said a B2 figure
  over its bound blocks the PR, while Delivery called B1 and B2 both
  evidence with no pass line, under a heading "Evidence, not gates", so
  a reviewer could not tell whether an over-bound figure makes §3 not
  done (review GOAL-33). Over: B2 as evidence only, which leaves goal 10
  with no gate, since H1–H3 test the helper, not the figures. Accepts:
  a gate that a reviewer reads, not one CI runs.
- After-cut checks wait on a fixed point where one exists: `pkg/http`
  gets an unexported `afterBuffered func(*http.Request)`, nil in
  production, called as the last step of `Buffered`'s goroutine with
  the request the handler got. `pkg/http`'s `TestMain` sets it once,
  before `m.Run()`, to a function that sends on the channel a run
  registered under an id on the request's context, and T1, T2 and T5
  each wait on their own run's channel. In `pkg/mcp`, which cannot set
  it, the recording logger signals each line and M10 waits up to 2 s
  for the line, then 100 ms for no second one **(designer's call)**.
  Why: after the cut `Buffered` has returned, and nothing a test sees
  marks when its goroutine has logged, raised or dropped the panic, so
  "no line" and "never both" could not fail and "exactly one" could
  flake (review FUN-72). Revision 21's hook took no argument and was set
  and restored by each test, so a goroutine an earlier test left running
  fired a later test's wait before that test's own goroutine ended, and
  the test's write raced that goroutine's read under CI's `-race`
  (review FUN-72, SCL-25; both reviewers' probes re-run). With one write
  before any test, the write happens before every read, so a plain
  variable is enough and production keeps one nil check. Over: an
  `atomic.Pointer` that each test sets and restores, which still needs
  the request filter and costs every production run an atomic load to
  guard a variable with one writer that runs before any reader; and
  making every `pkg/http` test whose goroutine outlives `ServeHTTP`
  wait for it, which needs the hook in tests that do not use it today
  and holds only while every later test remembers. Accepts: one nil
  check per `Buffered` run in production, a `TestMain` and a run
  registry in `pkg/http`'s tests, T1's first commit adds the call and
  the `TestMain` to today's code, and M10's "no second line" is
  probabilistic, covered exactly by T2 and T5.
- `pkg/mcp`'s `afterSDK` takes the same form as `afterBuffered`:
  `func(*http.Request)`, written once by `pkg/mcp`'s `TestMain` before
  `m.Run()`, calling the function a run registered under an id on the
  request's context, and M10 and M20 register runs instead of setting
  it **(designer's call)**. Why: M10 and M20 set it while it is read on the SDK goroutine of every request,
  and M9's and M11's goroutines reach it after their tests return, so
  the write raced that read under CI's `-race`, and a stray's call would
  run M20's recorder outside M20's run (probe, Test setup). Over: making
  every `pkg/mcp` test whose goroutine outlives `ServeHTTP` wait for
  it, for the reason given for `afterBuffered`. Accepts: one nil check
  per request in production and a `TestMain` and run registry in
  `pkg/mcp`'s tests.
- The work left ships as one PR, §3, tagged v0.6.0, carrying the
  connector, the `RequestID` rule with L1's `X-Request-Id` cases, the
  `pkg/http/CLAUDE.md` line and the §2 tests not on main
  **(designer's call)**. Why: §1 and §2 merged before this revision
  (Fit's baseline, main at 396643b), and the `RequestID` rule, planned
  for §2, did not ship (review BLD-34, QLT-37). Over: a separate PR for
  the §2 remainder, which tags a v0.5.1 that no app needs before the
  connector. Accepts: §3's PR carries a change to every app's request
  ids beside the connector, and §2's content lists in Delivery stay as
  a record, not work.
- `Buffered` and `TimeoutMW` get their own tests, T1–T5 in `pkg/http`,
  in place of C1 **(designer's call)**. Why: C1 checks an app without
  sign-in is unchanged, not the middleware's cut, body or panic rules
  (review QLT-38). T1 and T3's `TimeoutMW` case are committed first, with the
  `afterBuffered` call added to today's code, and pass. Over: leaving
  them to M10's connector cases, which reach them only through
  `pkg/mcp`. Accepts: five more tests.
- thetraveler needs v0.6.0 and the tag of the `pkg/http` server-limits
  design **(owner, ruling Q8 of 2026-12-13)**. Why: deploy readiness
  bounds this connector, not the server's own limits on headers, body
  and connections, which that design (not yet written; it is
  thetraveler part 3's precondition) sets (review GOAL-29); its scope
  also takes `pkg/logger`'s sink, a designer's call extending this
  ruling (the entry on `pkg/logger`'s sink). Over:
  calling deploy readiness sufficient. Accepts: success here is
  necessary, not sufficient, for opening thetraveler to the public.
- The **Public-path dispatch** and the absolute-URL checks on
  `auth_issuer`, `auth_resource` and `auth_jwks_url` ship in §2, before
  v0.5.0 is tagged **(designer's call)**. Why: v0.5.0 is
  the first version an app can register sign-in with, and a tag is
  permanent, so shipping them later leaves a released version in which an
  app route can answer a public path with no token. Over: shipping them in
  §3, which revision 8 chose because no app registers sign-in before
  thetraveler. Accepts: §2 shipped them; it merged at 3eeac61 with
  A16 and A17 on main, and v0.5.0, the first tag to hold sign-in, is
  released at that commit (Delivery).
- The connector is stateless with JSON responses, tools only, and one
  endpoint per app **(designer's call)**. Why: tools over request and
  response cover the need (Non-goals); one JSON body fits the cut and
  buffer `pkg/mcp` runs (API contract, "The cut and the answer"); with no
  session state, instances scale side by side (Scaling,
  "Concurrency"); and `auth_resource` names one connector URL, which
  every token's `aud` must contain (Infrastructure, "Config keys").
  Over: the SDK's sessions with streamed responses, which tie each
  client to one instance (go-sdk v1.8.0 keeps them in a per-process map,
  mcp/streamable.go:54), and which `Buffered`'s buffer would hold back
  until the end. Accepts: no progress, streaming or server-to-client
  requests, and a second `app.MCP` entry is a startup panic (API
  contract, "Registration mistakes").
- Protocol errors keep the SDK's bodies. Only the framework's own `400`
  for a batch, `401`, `405`, `413`, `500` (no identity), `503` and `504`
  are problems **(designer's call)**. Why: those answers are the
  transport's, fixed by the MCP specification and the SDK, not by this
  app's contract (API contract, the note under the connector's response
  table). Over:
  rewriting every SDK error as a problem, as the root `CLAUDE.md` asks
  of errors to clients (CLAUDE.md:31-32), which means intercepting the
  SDK's responses and tracking its texts across versions. Accepts: the
  SDK's own `400` and `415` bodies are plain text, an exception to that
  rule.
- Argument errors are tool errors and an unknown tool is a protocol
  error, as the MCP specification's tool error handling says
  **(designer's call)**. Why: the MCP 2025-11-25 tools specification
  requires it, and this design is tested against that requirement (Why,
  success table; review FUN-12; M3, M6). Over: a JSON-RPC error for bad
  arguments too, which breaks that requirement. Accepts: a schema
  failure answers `200`, so a count of HTTP errors misses it.
- The other bounds: 256 KiB body and result, 64 tools, 1 KiB `Errorf`,
  8 KiB token, 64 KiB key set, 30 s skew and a 5 s fetch deadline
  **(designer's call)**. Why: each caps what a caller, the issuer or a
  tool set can make an instance hold or wait for, sized so that, with
  the body-shape caps and 40 reader places, requests in progress hold at
  most 152.8 MiB of the framework's and the SDK's data live, a heap goal
  of 318.4 MiB with B2's baseline under a `GOMEMLIMIT` of 400 MiB
  (Scaling, "Memory"), and so that a key fetch gives up after 5 s,
  inside the 10 s of other routes and before a connector request's 10 s
  starts at its place, after sign-in (Scaling, "Key set"; API contract,
  "The cut and the answer"); the 30 s skew absorbs clock drift between
  AuthKit and the host. The body cap is 256 KiB so that the value cap,
  not the byte cap, is what a trip day-plan meets: a sample stop of 12
  values is 277 bytes, so 680 stops take 184.6 KiB, where 64 KiB holds
  235. The caps are the framework's, not a measured need, and a lower
  byte cap alone is weighed in the reader-place decisions above (review
  GOAL-24).
  Over: no caps beyond the 15 s read
  timeout and the 10 s cut, which lets memory and key-set downloads grow
  with what callers and the issuer send (review SCL-2, SCL-3). Accepts:
  a larger body, result or token is refused, an app serves at most 64
  tools, and a token still works up to 30 s past `exp` (M8, A3, A4).
- A tool's error is masked unless built with `mcp.Errorf`. A handler's
  error is logged as the types along its `errors.Unwrap` chain, in one
  field, `error_types`, with the walk and the value bounded as Security,
  "Logs and errors" states, and no message; an `mcp.Errorf` is logged
  with `outcome` `caller error`, and no message; and a panic is logged,
  in its `tool panic` line, as its value's type, in one field,
  `panic_type`, and `stack`, one frame a line, each `<function>
  <file>:<line>`, never the value's text, a `runtime.Error`'s included
  **(designer's call)**. Why: an
  error or panic value from app code can quote a tool argument, which
  goal 9 keeps out of error bodies and log lines, and a driver error
  quotes one by itself: Postgres quotes a bad
  input as `invalid input syntax for type uuid: "<input>"`
  (src/backend/utils/adt/uuid.c:138-141 at tag REL_17_2,
  https://raw.githubusercontent.com/postgres/postgres/REL_17_2/src/backend/utils/adt/uuid.c,
  read 2026-12-05), and pgx puts the message in `Error()` (pgx v5.10.0,
  the version go.mod pins, pgconn/errors.go:53-55) (review SEC-17). The runtime does
  too. Go's bounds errors print the index and the length
  (`boundsErrorFmts` and `boundsError.Error`, lines 159-169 and 195-219
  of https://raw.githubusercontent.com/golang/go/go1.25.0/src/runtime/error.go,
  read 2026-12-05; go 1.25.0 is the version go.mod names at 64427ab),
  and a goroutine trace prints each frame's argument words (`printArgs`,
  called at line 996 of
  https://raw.githubusercontent.com/golang/go/go1.25.0/src/runtime/traceback.go,
  read 2026-12-05), so either text can carry an integer argument (review
  SEC-18, GOAL-20). Masking keeps it from the caller; logging only types,
  and a stack without argument words, keeps it from the log while still
  saying what failed and where (Security, "Logs and errors"; review
  SEC-5; L2, M4, M5). Over: logging the error's message cut at 512 bytes,
  which bounds a quoted argument without removing it; keeping the
  runtime's text and narrowing goal 9; and returning and logging every
  error whole, which lets whatever a database or service error quotes
  reach Claude and the logs. Accepts: Claude sees `internal error` for
  any failure not wrapped in `mcp.Errorf`; the framework log loses the
  driver's text, such as a Postgres message that quotes an argument, and
  an app that wants it logs it in its own code, under its own rules; and
  the log loses a panic's text, the index, the length and argument
  words, though the stack's file:line still names the failing line.
- L2's driver error is a test-local type, `driverError`, whose `Error()`
  has the shape Postgres gives (cited in the masking decision)
  **(designer's call)**. Why: the logging
  rule reads only types, so any type whose text quotes the marker proves
  it (review INF-8, QLT-20). Over: importing
  `github.com/jackc/pgx/v5/pgconn`, which turns an indirect module into a
  direct one for a test. Accepts: the test does not use the real driver's
  type (L2).
- The SDK's DNS-rebinding check is off **(designer's call)**. Why: it
  answered `403` to a non-loopback `Host` on a loopback address, which
  breaks a tunnel or same-machine proxy, and the attack it stops needs a
  server that answers without credentials, while every connector needs
  a bearer token (Security, "DNS-rebinding check off"; M12, M14). Over:
  keeping it on, which refuses every request through such a tunnel or
  proxy (M12's control). Accepts: sign-in is the connector's only
  defence against a rebinding page, so this holds only while no
  connector can run without it (M14).
- The key set's fetch policy is our own code, with jwkset parsing
  **(designer's call)**. Why: it gives one limit across every kind of
  fetch, one fetch at a time and a byte cap, under the owner's 10 s and
  waiting rulings, on a test clock so K1–K10 run in milliseconds
  (Approaches, "The key set"; review GOAL-10). Over: keyfunc v3.9.2,
  which has no byte cap and no single limit across every kind of fetch,
  and whose timers run on the real clock, so K1, K3, K4 and K9 would
  wait up to an hour. Accepts: hand-written fetch and cache code on the
  sign-in path, checked only by K1–K10.
- `injectFields` names an unexported field **(designer's call)**. Why:
  tool sets are injected by it as controllers are (API contract, "Go
  surface"), and today an unexported field panics inside reflect at
  app/router.go:81, while every other registration mistake panics with a
  named message (app/CLAUDE.md:39-40; Fit, `injectFields` row). Over:
  leaving reflect's panic, which does not say which field of which type.
  Accepts: one more check on every injected field at startup, for a
  mistake reflect already stops.
- Tool sets live in `app/tool/<name>/`, created first by thetraveler
  **(designer's call)**. Why: a tool set plays a controller's part for
  the connector, injecting `domain/` services by field, but must not
  import `api/`, `pkg/http` or `apierror`, so it sits beside
  `app/controller/` in a directory with its own guide (Fit, "New"); this
  repo's app serves no tools (owner), so thetraveler adds the first.
  Over: tool sets under `app/controller/`, which puts two sets of import
  rules in one directory. Accepts: this repo's `app/tool/` holds only its
  guide, so the pattern has no example outside the tests.
- Each part is tagged and recruiter is bumped, following recruiter's
  upstream flow **(designer's call)**. Why: recruiter takes the framework
  by tag, and its flow tags every framework change and counts it done
  only when the consumer bump lands (recruiter CLAUDE.md, "Where code
  lives"; C2). §3 merges when green. Once the release workflow's code is
  on main, v0.4.0, v0.5.0 and v0.6.0 are released in that order at §1's,
  §2's and §3's merge commits, which its `commit` input names, each
  followed by its recruiter bump; every release check passes as well
  after §3's merge, and only the Held entry for PR #26, ended by a
  release-tags design revision, gates v0.5.0 (Delivery; review BLD-36,
  GOAL-30, INF-14, GOAL-34). Over: gating §3's merge on the workflow and
  the two earlier releases, which stalls finished code on another
  design's schedule while no release check needs that order. Over: one tag after §3,
  which leaves recruiter on v0.3.1 until all three parts merge and finds
  any break across three PRs at once. Over: tagging by hand, which the
  owner's rule that the owner does no maintenance by hand rules out, and
  which sessions cannot do, since their git proxy refuses tag pushes
  (release-tags design, Why). Over: skipping v0.5.0 when §3 is ready
  first, which bumps recruiter once across two parts and finds any break
  in either at once. Accepts: three permanent tags and three recruiter
  bumps for one design, each bump's CI result reported (C2), and
  recruiter stays on v0.3.1 until the workflow is built, however long
  §3 has been merged.

## Left to the builder

- File names and unexported names inside `pkg/auth`, `pkg/auth/authtest`,
  `pkg/mcp`, `pkg/mcp/mcptest`, `pkg/mcp/internal/measure`,
  `pkg/mcp/internal/shape` and `pkg/mcp/internal/wire`.
- Whether the metadata handler is hand-written or the SDK's helper; the
  bytes are fixed above.
- Log keys beyond those named under Security, "Logs and errors": the
  five per-call keys, `error_types`, `panic_type` and `stack` are fixed
  there.
- The wording of the new `CLAUDE.md` files and doc sections.
- B1's code within the cases it lists, and the given bodies B2 passes to
  `mcptest.RequestHeap` beside `Heaviest`'s.
- How `Buffered` hands a panic over between its goroutine and its
  caller, within the rules that one lock decides which side of the cut a
  panic is on, that with a logger every panic is logged once and never
  raised (`http.ErrAbortHandler` excepted), and that with nil it is
  raised before the cut and dropped after, as today.

## Design review

Panel: BLD, GOAL, QLT, SCL, INF, SEC, FUN. Why: full design with no screen.

A round's `Pre-check:` line counts the pre-check's own findings and how many were fixed before the panel read that revision; a finding left reached the panel as written. The standard records them as a count, not a list (docs/superpowers/specs/2026-12-01-design-shapes-design.md:249-252, 283-286). The `- <id>` lines under a round are the panel's and the patrol's challenges.

Round 1:
- BLD-1 Reference order tools have no inputs, outputs, annotations or service mapping: revised What we're building
- BLD-2 No clock seam in the public signature, yet A3 and A11 depend on one: revised Scaling
- BLD-3 405 for GET/DELETE on the connector: SDK body or router problem: revised API contract
- BLD-4 Order of checks among 401 and 503 is open: revised API contract
- BLD-5 `env:` rule silent on non-string fields and where the override is applied: revised Fit with existing features
- GOAL-1 Goal 7 and the 'existing consumer' anti-goal contradict the env: rule: owner: accepted as a deliberate change; Claude checked recruiter, which has no env: tags
- GOAL-2 An app can serve MCP with no sign-in and still meet every goal: owner: an app with a connector and no sign-in does not start
- GOAL-3 Success line does not check the problem: Claude accepting the connector: owner: tests against the documented requirements now; the first real connection is thetraveler's acceptance
- GOAL-4 No-card and no-paid-resource constraints rest on an unanswered question: owner: the owner checks at WorkOS sign-up; a card means switching provider before code
- GOAL-5 Identity.Scopes and Identity.Claims serve no goal: revised API contract
- GOAL-6 Order tools in the production app go beyond what the Why needs: owner: this repo's app serves no tools; a test fixture proves the pattern
- GOAL-7 Tests A11 and A13 are named by no goal's 'Done' line: revised Goals, non-goals, anti-goals
- QLT-1 Reference order tools may duplicate OrdersController validation and error mapping; design does not say where it lives: revised What we're building
- QLT-2 newRouter and NewApp must carry public paths and the MCP handler, but the Changed table lists no signature change and no caller outcome: revised Fit with existing features
- QLT-3 Claim that tool-set injection works "as it does a controller's" and covers "exported fields" does not match injectFields: revised Fit with existing features
- QLT-4 The env: rule is silent on non-string tagged fields and on the mandatory config file that env-only deploys still need: revised Fit with existing features
- QLT-5 pkg/auth is a second auth seam beside SetAuthMiddleware, with two ordering rules to remember: revised Fit with existing features
- SCL-1 Timed-out handlers keep running; in-flight work is unbounded: revised Scaling
- SCL-2 Memory per request at the stated bounds is not worked: revised Scaling
- SCL-3 Key-set download has no byte cap; only the key count is bounded: revised Scaling
- SCL-4 Is the key-set lock held across the outbound fetch?: revised Scaling
- SCL-5 Reference order tools: per-call cost and argument bounds not stated: revised API contract
- SCL-6 'Sized for 50 rps' and 'under a millisecond of CPU' have no number or test behind them: revised Scaling
- INF-1 Public host and Postgres host are needed but not listed, so the $0 total is incomplete: revised Infrastructure and dependencies
- INF-2 auth_* config keys have no stated place where they are set: revised Infrastructure and dependencies
- INF-3 WorkOS free-tier limits and card requirement unstated, against an owner decision of no card: owner: the owner checks at WorkOS sign-up; a card means switching provider before code
- INF-4 Pay-per-use WorkOS MAU has no cap, alert or owner opt-in: owner: sign-up stays open, with no gate and no spend cap
- INF-5 Switching off leaves the WorkOS environment and its settings in place: revised Infrastructure and dependencies
- INF-6 keyfunc/jwkset adds two modules for fetching a key set under custom bounds: revised Approaches
- SEC-1 Any self-registered AuthKit user passes as the 'signed-in user': owner: sign-up is open; each app checks ownership by subject
- SEC-2 Reference /mcp order tools are anonymous, with no stated owner check on get_order: owner: this repo's app serves no tools
- SEC-3 A production deploy with no auth.Service silently serves every route anonymously: owner: an app with a connector and no sign-in does not start
- SEC-4 No transport check on auth_issuer and auth_jwks_url in production: revised Infrastructure and dependencies
- SEC-5 What a logged handler error or panic may contain is not bounded: revised Security
- SEC-6 A committed, real-looking API key stays in config.yml for a public deployment: owner: the key is rotated; the owner creates a new key before the old one is revoked
- SEC-7 Input bounds for tool arguments are left to each tool set; none are stated for the order tools: revised API contract
- FUN-1 Anti-goal 'no token, header, argument or result in a log line' has no test: revised How we'll know it works
- FUN-2 Key-set behaviour in Scaling and Failure is mostly untested: revised How we'll know it works
- FUN-3 Token and header edge cases missing from A1-A9: revised How we'll know it works
- FUN-4 Public-path exactness and unknown-path behaviour untested and unspecified: revised How we'll know it works
- FUN-5 Rows of the connector response table have no test: revised How we'll know it works
- FUN-6 Missing Accept/Content-Type, protocol-version header and rebinding protection behaviour on POST: revised API contract
- FUN-7 Behaviour left open in tools and unauthenticated connector: revised API contract
- FUN-8 D1-D3 miss the boundaries of the env, PORT and sslmode rules: revised How we'll know it works
- FUN-9 Rollback and compatibility claims have no test that runs them: defended: no state to roll back; switching off removes two lines together, recruiter was checked and is bumped per tag, and the framework registers nothing on its own
- FUN-10 A handler panic claim: 'Recover cannot catch it' is stated, not shown; M5 may pass for the wrong reason: revised Failure and rollback
- FUN-11 A11 and A3 depend on a test clock whose mechanism is left open; reviewer evidence for sign-in is missing: revised How we'll know it works
- FUN-12 Choosing 200 + isError for schema-invalid arguments and a stateless endpoint is not justified against the tests that prove it: defended: the MCP 2025-11-25 tools specification makes input validation errors tool execution errors and unknown tools protocol errors

Round 2:
- SEC-8 Production Postgres connection may be unencrypted: postgres_sslmode is optional with no production floor: owner: in production, startup refuses a connection without TLS
- SEC-9 An unset env: secret silently falls back to the committed dev credential: owner: the Postgres user and password leave config.yml
- QLT-6 Key-set fetch is hand-written outbound HTTP; design does not say why pkg/http's helper is not used or extended: revised Fit with existing features
- QLT-7 Route-slice parsing, MCP mounting and registration panics now live in NewApp, which router.go and app/CLAUDE.md give to the router: revised Fit with existing features
- QLT-8 HasAuthMiddleware is defined as true "once SetAuthMiddleware has set a hook", which is ambiguous for SetAuthMiddleware(nil) and for tests: owner: the hook counts as set while non-nil; SetAuthMiddleware(nil) clears it
- GOAL-8 §2 ships the injectFields panic with no goal or test; L1 tests §2's middleware but ships in §3: revised Delivery
- GOAL-9 Goal 8's measure of done, C2, happens after merge in another repo: owner: the recruiter bump is evidence, not a gate
- GOAL-10 Goal 4's key-set bounds are the designer's, and cost hand-written security code over keyfunc: defended: the bounds trace to the owner's 10 s ruling, and keyfunc's timers run on the real clock
- GOAL-11 app.Public has no need named in the Why: owner: app.Public is dropped
- GOAL-12 The 'forgotten line' anti-goal still holds for an app with no connector: revised Goals, non-goals, anti-goals
- BLD-6 Retry rate after a failed hourly refresh is open, so the stated fetch bound can break: owner: at most one key fetch starts every 10 s per instance, and every attempt counts
- BLD-7 Which requests take one of the 32 slots, and what the slot spans, are left open: owner: only running tool calls hold slots, until the handler returns; 8 per subject
- BLD-8 Who adds /health and the metadata paths to the public list passed to Middleware: owner: app.Public is dropped; pkg/auth leaves only /health and its metadata paths public
- SCL-7 Stale-key refresh has no rate limit once a refresh fails, so the fetch bound is false: owner: at most one key fetch starts every 10 s per instance, and every attempt counts
- SCL-8 One signed-up user can fill all 32 in-flight slots, and slow bodies hold a slot: owner: only running tool calls hold slots, until the handler returns; 8 per subject
- SCL-9 The 5-minute unknown-kid limiter lets a forged token delay a key rotation by 5 minutes: owner: at most one key fetch starts every 10 s per instance, and every attempt counts
- FUN-13 No retry spacing after a failed hourly refresh; the stated fetch bound can be exceeded and no test catches it: owner: at most one key fetch starts every 10 s per instance, and every attempt counts
- FUN-14 'A slot is released when the handler returns, not at the 10 s cut' has no test: owner: only running tool calls hold slots, until the handler returns; 8 per subject
- FUN-15 M11's 'Host over loopback: 200' cannot fail when run through httptest with Handler(): revised How we'll know it works
- FUN-16 Sign-in step 2 rules have no test: missing kid and algorithms other than RS256/ES256: revised How we'll know it works
- FUN-17 An app.Public path equal to the connector path leaves the connector anonymous; not a registration mistake: owner: app.Public is dropped; a clashing connector path stops startup
- FUN-18 NewApp creates its own logger, so A15's startup line and end-to-end L1 have no capture point: owner: tests replace NewApp's logger through an unexported variable
- FUN-19 main.go wiring and the controller-side injectFields panic are covered by no test: revised How we'll know it works
- FUN-20 A14 depends on a package global the design gives no way to reset: owner: the hook counts as set while non-nil; SetAuthMiddleware(nil) clears it

Round 3:
- INF-7 go-sdk adds four unlisted modules; Libraries and Consumers name only three: owner: the seven modules are accepted on every app's build and listed
- GOAL-13 §1 adds a config.yml key but ships no matching change to .basetobase/ci/local.yml: revised Fit with existing features
- SEC-10 GetBytes on the shared client follows redirects, so the https floor on auth_jwks_url can be bypassed: revised Fit with existing features
- SEC-11 'A missing Postgres variable fails at connect' is asserted and untested; empty credentials may be accepted: owner: in production an empty Postgres user or password stops startup
- SEC-12 Every production floor depends on ENV=PRODUCTION, and a host that omits it fails open: owner: rely on the missing local.yml stopping startup, and document that hosts set ENV=PRODUCTION
- QLT-9 Claim that .basetobase/ci/local.yml is unchanged breaks the rule that it tracks every config.yml key: revised Fit with existing features
- QLT-10 app/tool/ is a new pattern whose CLAUDE.md is left to thetraveler, while this repo ships a golden flow that points at it: owner: app/tool/CLAUDE.md ships in this repo with the tool-set rules
- SCL-10 Body-reading memory is bounded only by request rate; at 10x it passes 512 MiB, and a caller sets the rate: revised API contract
- SCL-11 Slot counter map: cleanup and release on panic are not stated: owner: the release is deferred, and a subject's count is deleted at zero
- BLD-9 D3 says TLS modes 'connect' in a suite that needs no database; connect() has no seam to test: revised Fit with existing features
- BLD-10 How pkg/mcp learns the caller's subject is unspecified, and so is the no-identity case: owner: connector tests run behind real sign-in; a tool call with no identity is refused
- BLD-11 `app.ListenAddr` returns two values, so it cannot replace the first two NewApp arguments as written; D5's check has no stated shape: owner: main.go uses host, port := app.ListenAddr(...)
- FUN-21 D3 needs a DSN seam and, for production cases, a database; neither is named: revised How we'll know it works
- FUN-22 'A production Postgres variable not set: the connection fails at startup' is untested and not guaranteed: owner: in production an empty Postgres user or password stops startup
- FUN-23 Callers that arrive while a key fetch is already running: wait for it, or get 503/401 at once?: owner: requests wait for a running fetch, up to 5 s
- FUN-24 M13 sends 50 concurrent calls at a 32-slot limit and expects fifty results: revised How we'll know it works
- FUN-25 A12, shipped in §2, needs the connector that ships in §3: revised How we'll know it works
- FUN-26 Which subject owns a call when no identity is in the context: owner: connector tests run behind real sign-in; a tool call with no identity is refused
- FUN-27 Auth config edges and the metadata path cases are untested: revised How we'll know it works
- FUN-28 pkghttp.GetBytes has no test; the 64 KiB boundary is tested on one side only: revised How we'll know it works

Round 4:
- SCL-12 Reader places: release on a failed or aborted body read is not stated or tested: owner: reader places are freed however the read ends, and a subject's count is dropped at zero
- SEC-13 The DSN is built from environment credentials with no stated escaping, and a connect error is logged: owner: the user and password are escaped, and a logged connection error never shows the password
- GOAL-14 Success covers connector and sign-in only; deploy readiness, the Why's third gap, has no success line: owner: success rows added for deploy readiness, from the Base to Base prerequisites
- GOAL-15 Per-subject reader places and a 64-place pool are scope the Why's load does not justify: defended: the per-subject half keeps the owner's slot ruling true, that one account cannot lock the owner out
- GOAL-16 §2 ships the metadata routes but the mounting function is listed in §3: revised Delivery
- BLD-12 Claims BEST_PRACTICES §7 already says every host sets ENV=PRODUCTION; the repo's §7 does not: revised Infrastructure and dependencies
- BLD-13 Approaches says K1-K9 run in milliseconds under a test clock; K10 exists and K5 and K10 use real time: revised Scaling
- FUN-29 Reader-place release and the no-identity reader case are untested and open: owner: reader places are freed however the read ends, and a request with no identity is refused before its body is read
- FUN-30 What a waiting request gets when the fetch it waited for fails, hangs or lacks its key: owner: a waiting request is judged on the keys held when its wait ends

Round 5:
- QLT-11 url.UserPassword changes the DSN for existing credentials that contain reserved or percent characters; callers' outcome stated as unchanged: owner: credentials are given raw; a password stored percent-encoded must be stored decoded
- SEC-14 Password redaction in the logged connect error covers the raw password, not its escaped form or the DSN: revised Fit with existing features
- GOAL-17 DSN escaping and error redaction are a third consumer-visible change; goal 8 lists two: owner: accepted as goal 8's third exception; credentials are given raw
- FUN-31 D3's password-redaction test cannot fail, and the redaction rule is ambiguous about escaping: revised How we'll know it works
- BLD-14 Decision says only 401, 413, 503 and 504 are problems; the design also returns 405 and 500 problems: revised Decisions
- BLD-15 Detail text of the new 413 and no-identity 500 problem bodies is not stated: owner: 'request body too large' and 'internal server error'

Round 6:
- BLD-16 Redaction with an empty password outside production is unspecified and a literal replace would corrupt the log: owner: an empty password skips the raw and escaped replacements; otherwise every occurrence is hidden
- FUN-32 Redaction with an empty password corrupts the logged error outside production, and no test covers it: owner: an empty password skips the raw and escaped replacements; otherwise every occurrence is hidden

Round 7:

Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 7

Round 8:
Pre-check: 8 found, 8 fixed
- BLD-17 Public-path guard: the probe request is not stated, and a path-and-method probe misses routes with Host, header or query matchers: revised API contract
- BLD-18 'Absolute URL' for auth_issuer is not defined, and the order of the issuer checks is open: revised Infrastructure and dependencies
- GOAL-18 Public-path guard walks with a bare GET, so host-, query- and header-scoped routes still serve /health with no token: revised API contract
- GOAL-19 v0.5.0 ships the bypass the guard closes, against PR #26's note to the owner; folding a5c477e into §2 unweighed: revised Delivery
- QLT-12 Public-path guard probes with a bare GET, so conditional routes on a public path pass unseen: revised API contract
- QLT-13 Guard re-derives the public path list in app instead of reading it from auth.Service: revised API contract
- QLT-14 Connector clash check and public-path guard use different matching rules; Decisions says they share one: revised API contract
- SEC-15 Guard walks with a bare GET; routes with Host, Queries or Headers matchers pass it and serve /health with no token: revised API contract
- SEC-16 v0.5.0 is tagged with the known public-path bypass; the decision weighs a later fourth PR, not the guard before the tag: revised Delivery
- FUN-33 Public-path guard walks one bare GET, so Host, header and query routes slip past it: revised API contract

Round 9:
Pre-check: 35 found, 35 fixed
- SCL-13 Hot path omits the Public-path dispatch that now runs on every request; its cost is named in one place only: revised Scaling
- SCL-14 PublicPaths() returns a slice from a singleton; the design does not say it is a copy or immutable: revised API contract
- BLD-19 A18 reuses A16's apps, but a connector at /{x} makes most of them panic at startup: revised How we'll know it works
- BLD-20 The mount function's signature and result, and how Handler() receives the dispatch, are not stated; building it also conflicts with 'newRouter is unchanged': revised API contract
- BLD-21 Adding PublicPaths() to the exported auth.Service interface has no Decisions entry: revised API contract
- BLD-22 M14 now asserts the 65-tool panic 'with its message', but the message is not given: revised API contract
- QLT-15 Public-path dispatch: which router holds the metadata routes, and are the 404/405/health/metadata handlers copied: revised API contract
- QLT-16 'Is this path public' is implemented twice, in the auth middleware and in the dispatch, and no test ties the two: revised API contract
- QLT-17 The dispatch ships in §2 (v0.5.0) but the app/CLAUDE.md note that app routes on public paths are never reached ships in §3: revised Delivery
- SEC-17 Masking decision says goal 9 keeps arguments out of logs, but handler error text is logged and pgx errors quote it: revised Security
- FUN-34 A16 and A18 assert only that a handler never runs; no request makes the same handler run: revised How we'll know it works
- FUN-35 No test on the one input where the dispatch's path and the middleware's path can differ: revised How we'll know it works
- FUN-36 SkipClean(true) is justified by a case no test uses; the mux router inside the dispatch re-parses public paths: revised API contract
- FUN-37 A17 still tests one bad issuer and 'absolute URL' has no stated rule (round 8 test note unanswered): revised How we'll know it works
- FUN-38 The only notice of the silent shadowing ships a PR after the code that causes it: revised Delivery

Round 10:
Pre-check: 5 found, 5 fixed
- INF-8 L2 needs pgx's pgconn package, which the dependency table does not list: revised How we'll know it works
- SCL-15 Handler-error log lists every type in the Unwrap chain with no depth or length bound; the old 512-byte cut is gone: revised Security
- QLT-18 Dispatch maps each PublicPaths() entry to a handler, but not how an entry is bound to /health or metadata, or what an unbound entry does: revised API contract
- QLT-19 Connector clash check sees only routes that match a bare POST; conditional app routes on the connector path pass, and the design does not say so: revised API contract
- QLT-20 L2 builds a `*pgconn.PgError` in a pkg/mcp test, but Libraries names no pgx dependency: revised How we'll know it works
- BLD-23 Check order and panic text are stated for auth_issuer only; auth_resource's production check and auth_jwks_url's checks are left open: revised Infrastructure and dependencies
- BLD-24 §3's `mount` inputs are 'what injecting its tool sets needs', and an `app.MCP` entry with a nil `signIn` has no stated path to its panic: revised API contract
- SEC-18 Panic log keeps a runtime.Error's text, and Go's bounds errors print the index, so an integer tool argument is logged: revised Security
- GOAL-20 Panic logs keep a runtime.Error's text and the stack, which carry an integer tool argument into the framework log: revised Security
- GOAL-21 §2 ships a notFound function the dispatch never calls, and Fit says the dispatch uses it: revised Delivery
- FUN-39 A11's `PublicPaths()` copy case cannot fail: both consumers copy the list at startup: revised How we'll know it works
- FUN-40 `P` and the metadata path for an `auth_resource` path with percent-encoding are not stated: revised API contract
- FUN-41 The connector clash check cannot see conditional routes, the flaw that retired the walk: revised API contract
- FUN-42 A13 tests by message, but the production and check-order messages for `auth_resource` and `auth_jwks_url` are not given: revised Infrastructure and dependencies
- FUN-43 M14 says 'exact messages' but about ten registration panics have no message and no test: revised API contract
- FUN-44 Type-only error logging has no wrapped-chain positive test and no bound on the chain walk: revised Security

Round 11:
Pre-check: 4 found, 4 fixed
- QLT-21 mountConnector's `app.MCP` entry parameter has no stated type, and the 'no entry' value is not given: revised API contract
- QLT-22 Handler-error log line has no stated format, so the 512-byte cut and L2's 'exactly 512 bytes' cannot be built or tested: revised Security
- BLD-25 'A second `app.MCP` entry' is said to be raised by `mountConnector`, which is handed one entry and cannot see a second: revised API contract
- FUN-45 The absolute-URL rule tests `Host`, which accepts `https://:8080` with no hostname; A13 and A17 do not try it: revised Infrastructure and dependencies
- FUN-46 The logged list of error types has no stated format, so the 512-byte and `...` tests cannot be written: revised Security
- FUN-47 M5 asserts that the one-character value `x` does not appear anywhere in a log that now holds function names: revised How we'll know it works

Round cap (designer, 2026-12-05, applying the owner's 2026-12-04 rule for the other designs): stopped after round 11. GOAL, SEC, SCL and INF were clear on revision 11. The round-11 challenges above were revised in revision 12 and were not re-checked.
Pre-check on revision 12: 3 found, 2 fixed, 1 declined (it read Round
11's pre-check count as covering the panel's challenges; that count is
the pre-check's own findings, as in every round).

Sign-off, 2026-12-06: the owner approved the design, the designer's calls as a whole and the round cap applied here.

Round 12:
Scope: the re-check of revisions 12 and 13 by the full panel, and the Base to Base patrol on PR #34, which read revision 12: its GOAL-1 (no Quorum line) is answered by this re-check, which reads every change since revision 11, round 11's revisions included; its Mainline FUN-1, numbered FUN-48 here, is revised in revision 13.
Pre-check: 2 found, 2 fixed
- FUN-48 M14 clash test relies on a mount that sets MethodNotAllowedHandler = nil, which no section describes: revised API contract
- BLD-26 The absolute-URL rule's port range and its ban on `?` and `#` apply to all three keys, but the stated reason covers only a query in `auth_issuer`: revised Infrastructure and dependencies
- FUN-49 M15's 'passed them on in order' claim cannot fail: the routes it uses do not overlap: revised How we'll know it works
- FUN-50 M5's control for the panic type is satisfied by unrelated log text: revised Security

Round 13:
Scope: the re-check of revision 14, which answers round 12's BLD-26, FUN-49 and FUN-50, by the full panel. Round 12's pre-check count is the pre-check of revision 13; its four lines are the patrol's FUN-48 and the panel's three.
Pre-check: 3 found, 3 fixed

Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 14

Round 14:
Scope: the Base to Base patrol on PR #34 read revision 14. Granite Chief was clear. Its Mainline FUN-1, numbered FUN-51 here, is defended below. Revision 15 adds the note on `Pre-check:` lines at the head of this record, and the full panel re-checked revision 15.
Pre-check: skipped (not run, which is outside the standard's case for a skip; it ran on revision 16 in round 15)
- FUN-51 Round 13 records 'Pre-check: 3 found, 3 fixed' but lists none of the 3 findings: defended: the standard records the pre-check as a count only (design-shapes design:249-252), because its findings are fixed or declined before the panel reads the revision; the `- <id>` lines under every round, rounds 10 and 11 included, are the panel's and the patrol's challenges, never the pre-check's; revision 15 states this once at the head of "Design review"

Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 15

Round 15:
Scope: Granite Chief noted on revision 15, outside its lens, two points. Round 14 skipped the pre-check, which the standard skips only after two returns that are not JSON (design-shapes design:283-285) and runs before every re-check (:292-293). And the note at the head of this record said every counted finding was fixed, though revision 12's pre-check declined one. Revision 16 rewords the note. The pre-check ran on revision 16, covering revision 15's lines too, and the full panel re-checked revision 16.
Pre-check: 3 found, 3 fixed

Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 16

Round 16:
- BLD-27 A batch runs many calls under one reader place, so a subject's 8-slot cap is still reachable and the busy text has two sources: revised API contract
- BLD-28 Owner decision line still ends the reader place at the end of the read; the contract holds it until ServeHTTP returns: owner: a reader place is held until the answer is written
- BLD-29 Embedded-tag check: position relative to schema inference and termination on recursive types are open, and the 'In has no JSON schema' panic is not listed: owner: the In shape checks run in one walk after schema inference, each with its startup panic
- BLD-30 Body-shape scan: behaviour on malformed JSON, trailing values and early exit is not stated: owner: the scan counts structure whatever the syntax, and depth counts objects and arrays
- BLD-31 Text and size of the error shown when arguments pass the schema but fail to decode into `In`: owner: pkg/mcp writes the decode-failure text itself; goal 9 excepts only a schema refusal's validator message, sent to its own caller
- GOAL-22 Decode-failure row returns the decoder's text, which quotes the argument, against goal 9: owner: pkg/mcp writes the decode-failure text itself; goal 9 excepts only a schema refusal's validator message, sent to its own caller
- GOAL-23 The memory bound that drives revision 17 has no goal, no measure of done and an unlisted non-goal: revised Goals, non-goals, anti-goals
- GOAL-24 The scanner, two new caps and the longer place hold are chosen without weighing a lower byte cap: defended: a byte cap alone bounds neither values nor what they decode into; Decisions gives the measured figures
- QLT-23 "connector busy, try again" is said to come only from the instance's 32, but a batch reaches the per-subject 8: revised API contract
- QLT-24 The embedded-tag walk duplicates the type-tree walk in pkg/mcp/tool.go, which the design does not name: owner: the In shape checks run in one walk after schema inference, each with its startup panic
- QLT-25 The tag rule closes one schema/decoder divergence; `,string` and embedded non-struct fail just as silently: owner: the In shape checks run in one walk after schema inference, each with its startup panic
- QLT-26 Embedded-tag walk: order against the schema check, skipped fields and custom decoders are unstated: owner: the In shape checks run in one walk after schema inference, each with its startup panic
- QLT-27 The parse check leaves paths that mux parses but never serves: owner: a connector path that is not clean or holds % stops startup
- QLT-28 Body shape scan: input that is not valid JSON, and its order against the SDK's header checks, are unstated: owner: the scan counts structure whatever the syntax, and depth counts objects and arrays
- QLT-29 A hand-written JSON scanner beside encoding/json, with no differential test: revised Decisions
- QLT-30 pkg/mcp re-implements the SDK's generic AddTool pipeline, and revision 17 grows it: revised Approaches, Decisions
- SCL-16 A JSON-RPC batch multiplies one request's answer: one subject's 8 places passed 512 MiB, so 64 × 5.76 MiB bounds nothing: revised API contract
- SCL-17 The 369 MiB bound is live data against 512 MiB; at GOGC=100 the heap may reach twice that, and no memory limit is set: revised Scaling
- SCL-18 Non-reading callers break first: one account passes 512 MiB at about 24 requests a second, and the fix is deferred: revised API contract
- SCL-19 Hot path lists one JSON-RPC decode; the SDK decodes every connector body twice: revised Scaling
- INF-9 Own worst-case heap (432.5 MiB) nearly fills the assumed 512 MiB instance; no RSS figure, no headroom shown: defended: this design adds no host and no host cost; Host memory gives the figures and thetraveler's part 3 prices the host
- INF-10 No row for an out-of-memory kill, and no memory limit or GOMEMLIMIT is named for a host: owner: goal 10, "Host memory" and the out-of-memory Failure row
- SEC-19 A JSON-RPC batch lets one signed-in caller's single request hold gigabytes, past the body caps, places and slots: revised API contract
- SEC-20 A decode failure into In sends the decoder's text verbatim: Go type names and any UnmarshalJSON error reach Claude: owner: pkg/mcp writes the decode-failure text itself; goal 9 excepts only a schema refusal's validator message, sent to its own caller
- SEC-21 The client's X-Request-Id is logged verbatim and unbounded on every tool-call line, against 'never logs a header': revised Fit with existing features
- SEC-22 A client-set 'Upgrade: websocket' header skips TimeoutMW, so a connector call has no 10 s cut and no deadline: revised API contract
- FUN-52 A JSON-RPC batch runs up to 8 calls under one place, so the slot and place statements are wrong and no test covers it: revised API contract
- FUN-53 Body shape leaves open whether a scalar adds a level of depth, and what the scan does with a body that is not JSON: owner: the scan counts structure whatever the syntax, and depth counts objects and arrays
- FUN-54 M21 and M22 never put brackets, braces or escapes inside a string, so a scanner that fails open passes them: revised How we'll know it works
- FUN-55 M1 lists no tool with ReadOnly and Destructive both false, the one case where an omitted hint flips its meaning: revised How we'll know it works
- FUN-56 The rewritten error row's 'Out fails to marshal' half has no test id; M19 covers only a marshal panic: revised How we'll know it works
- FUN-57 An In with no inferable schema panics with a message the design never lists, and the new embedded walk's order against it is open: owner: the In shape checks run in one walk after schema inference, each with its startup panic
- FUN-58 Two more ways the schema and encoding/json read In differently stay open: an embedded non-struct, and a repeated JSON name: owner: the In shape checks run in one walk after schema inference, each with its startup panic
- FUN-59 M20 asserts '1 reader while served' for three requests that run neither of the instruments M20 names: revised How we'll know it works
- FUN-60 The 369 MiB bound rests on a throwaway measurement that no committed test or benchmark reproduces: revised How we'll know it works

Round 17:
- BLD-32 The shape walk skips a field tagged json:"-", but the embedded-field check and M14 need that same field to stop startup: revised API contract
- BLD-33 Body scan: whitespace, surplus closers and a key's place are not defined, so the count of a pretty-printed body is open: revised API contract
- QLT-31 The new package variable `cut` redeclares the existing `func cut` in pkg/mcp, which does not compile: revised API contract
- QLT-32 `checkIn` replaces `dropPointerRequired` but does not enter custom-decoder types, so pointer fields inside them become required: revised API contract, Decisions
- QLT-33 pkg/mcp copies TimeoutMW's cut and buffer, and the Upgrade bypass is left in pkg/http; no shared extraction is weighed: revised Fit with existing features, Decisions
- QLT-34 pkg/http and app CLAUDE.md files are missing from the docs list for the RequestID rule and the TimeoutMW skip: revised Delivery
- QLT-35 The connector's 10 s now starts after sign-in; the design still says a key fetch gives up inside a request's 10 s: revised API contract, Infrastructure and dependencies
- QLT-36 The duplicate-JSON-name rule's reason covers only same-depth fields, but its M14 case is a different-depth pair that behaves otherwise: revised API contract
- INF-11 The 112 MiB headroom for the binary and kernel socket buffers is asserted with no figure, and non-reading clients' send-buffer bytes sit outside the places: owner: server-wide limits go to a separate pkg/http server-limits design that merges before any app on this design is public
- INF-12 Goal 10 depends on a host setting that nothing checks, though every other production host rule has a startup check: revised API contract
- GOAL-25 The RequestID change alters every existing app: a fourth goal 8 exception, with no listed test: owner: RequestID's 1 to 64 byte rule applies in every app, goal 8's fourth exception
- GOAL-26 Goal 9 narrowed for schema refusals, but anti-goal 3 and the decode Decision still say the old thing: revised Goals, non-goals, anti-goals
- GOAL-27 Revision 18's registration checks map only to goal 6 (sign-in), so §3 ships scope no goal asks for: revised Goals, non-goals, anti-goals
- SEC-23 A failed decode into any, such as 1e400, still sends encoding/json's text: the whole literal and a Go type name: revised API contract
- FUN-61 A valid message followed by other bytes is served with 200, not the SDK's 400 that Body shape and M21 state: revised API contract
- FUN-62 The shape walk reads VisibleFields, which hides by Go name, so a field encoding/json decodes is unchecked and unsettable: revised API contract
- FUN-63 The two-fields message names one <struct>, but M14's second case has its two fields declared by two structs: revised API contract
- FUN-64 No test raises a panic on pkg/mcp's new SDK goroutine; a panic there after the cut is dropped unlogged: revised How we'll know it works
- FUN-65 Tests read 'counters zero afterwards', but the SDK goroutine may drop its hold after ServeHTTP returns: 6 in 2,000: revised API contract
- FUN-66 M23 fails under -race: with a 500 ms write timeout the 41st request got a place in 3 of 8 runs; bullet 3 lacks sizes: revised How we'll know it works
- FUN-67 L1 tries X-Request-Id at 65 bytes and at 11; the 64-byte boundary the RequestID row sets is never tried: revised How we'll know it works
- FUN-68 M18 tests one of the decode text's six types and no promoted-field path: 'a number' and 'FunBase.id' are untried: revised How we'll know it works
- SCL-20 Request headers are outside every bound: ~1 MiB of short header lines holds 15.1 MiB, and 40 such requests pass 600 MiB: owner: server-wide limits go to a separate pkg/http server-limits design that merges before any app on this design is public
- SCL-21 The 3.82 MiB peak holds only for the probe's In: a 24 KB body into a 320-byte all-optional element held 4.17-5.32 MiB: revised Goals, non-goals, anti-goals, Scaling

Round 18:
- BLD-34 Delivery plans §1 and §2 as unbuilt and Fit calls PR #26 unmerged, but main holds them; what is left is open: revised Fit with existing features, Delivery
- GOAL-28 The trailing-byte 400 is scope no goal asks for, and the owner's scan ruling says the scan checks no syntax: owner: a body with any byte but whitespace after its first JSON value is refused with the 400 problem
- GOAL-29 The Why's public-host problem waits on the server-limits follow-up, but Delivery and Success do not carry it: revised Delivery
- QLT-37 Fit calls PR #26 "not yet on main", but main has it; Changed rows and Delivery §2 list merged code as work to do: revised Fit with existing features, Delivery
- QLT-38 The Fit row cites C1 for TimeoutMW's unchanged late-panic drop; no test covers it, and Buffered has no pkg/http test: revised How we'll know it works
- QLT-39 "A type with its own UnmarshalJSON or UnmarshalText" does not say whether pointer receivers and promoted methods count: revised API contract
- QLT-40 An embedded *unexported struct passes the schema, then every call fails the decode; goal 11 says startup stops: revised API contract
- SCL-22 Goal 10 for an app rests on B2 over the app's tools, but B2 is unexported test code and "heaviest arguments" has no rule: revised API contract
- SEC-24 A panic on Buffered's goroutine before the cut reaches Recover, which logs its value and debug.Stack, against Security's panic rule: revised Security, API contract
- FUN-69 Fifth check: a shared JSON name is not always safe, and a json:"-" shadow has no name; both leave a field no argument sets: revised API contract
- FUN-70 M23's app/ case opens its gate on pkg/mcp's subject reader count, which a test in package app cannot read: revised How we'll know it works

Round 19:
- BLD-35 Body shape still reads "Proposed to the owner, Q10" and "If the owner rules against the refusal" after the owner chose the refusal: revised API contract
- BLD-36 Decisions says three permanent tags and three recruiter bumps; Delivery says v0.5.0 may never be made: revised Delivery, Decisions
- GOAL-30 Delivery says each part is tagged and recruiter bumped after it, but §2 is never tagged and C2 has nothing to bump for it: revised Delivery
- GOAL-31 Goal 8's no-change claim for TimeoutMW is checked by T1 and T3, but its Done line names only C1, A15, D3, L1: revised Goals
- GOAL-32 B1 (BenchmarkToolCall) ships in §3 and serves no goal: defended: B1 is the evidence for Scaling's hot-path figures
- QLT-41 Seventh check tests the embedded type, not the promoted method: two embedded decoders at one depth are stopped though both decode fine: revised API contract
- SCL-23 Heaviest's values rule ranks by element Size(), so a map's keys and entries are missed and a 6x lighter slice is filled: revised API contract
- SCL-24 The internal/measure stand-in is shared state read on every tool call, with no stated lock or publish rule: revised API contract
- INF-13 The jwt row says 'indirect dependency' but go.mod on main lists it as a direct requirement: revised Infrastructure and dependencies
- INF-14 The v0.6.0 tag thetraveler requires depends on a release workflow that is not built, and Infrastructure does not list it: revised Infrastructure and dependencies, Delivery
- FUN-71 A hidden same-depth pair that encoding/json drops also drops a visible field with their JSON name; no check fires: revised API contract
- FUN-72 T1, T2, T5 and M10's after-cut checks wait for Buffered's goroutine to end, which no test can observe: revised Fit with existing features, How we'll know it works
- FUN-73 M23 app/: 'once those clients close, 200' has no signal that the 8 places are free; app/ cannot read the counter: revised How we'll know it works

Round 20:
- GOAL-33 Delivery calls B2 'evidence with no pass line'; goal 10 and B2 say a figure over its bound blocks the PR: revised Delivery, How we'll know it works
- GOAL-34 §3's merge is gated on another design's unbuilt release workflow, two releases and an ended Held entry; no goal needs that order: revised Delivery, Decisions
- QLT-42 Seventh check's 'declared or promoted' test is undefined when the method is promoted through an embedded interface: revised API contract
- SCL-25 afterBuffered is a plain package variable read by every Buffered run and written by tests: a data race under CI's -race: revised Fit with existing features, How we'll know it works
- SCL-26 Heaviest's decimal keys and zero values are refused by self-decoding key and element types, failing RequestHeap: revised API contract

Round 21:
- QLT-43 New package pkg/mcp/internal/measure embodies a pattern but no CLAUDE.md or doc section is listed for it: revised Delivery, Fit with existing features
- QLT-44 Heap.HWM reads VmHWM from /proc/self/status; RequestHeap's behaviour where that file is absent is not stated: revised API contract, How we'll know it works
- QLT-45 RequestHeap takes no logger, yet builds the handler and sign-in that need one; the measured figures depend on it: revised API contract, Scaling
- FUN-74 Heaviest's decodes-itself rule: map value, array, pointer-element and key-with-UnmarshalJSON-only branches have no H1 case: revised API contract, How we'll know it works
- FUN-75 Own-method struct that embeds a non-struct is now refused (Decisions 'Accepts'), but no M14 case pins it: revised How we'll know it works

Round 22:
- BLD-37 Heaviest sizes bodies by a tools/call envelope whose bytes the design never fixes; RequestHeap must wrap Args.Body the same way: revised API contract
- BLD-38 B2's pass line names bounds (3.82, 152.8, 305.6 plus baseline = 318.4 MiB) but not which Heap field each is compared with: revised How we'll know it works, Goals
- SCL-27 Per-call log write is missing from the hot path; it runs inside the place under zap's process-wide lock, and error lines carry zap's stack: revised Scaling, Security
- FUN-76 Heaviest's walk and decodes-itself test read through pointers but not arrays: [][2]time.Time and a slice inside an array are unstated: revised API contract
- FUN-77 H3's 'measured with its discarding logger' has no action or observable that could fail; a recording logger passes every test: revised How we'll know it works

Round 23:
- GOAL-35 B2's pass line can pass with goal 10's 400 MiB claim false: GoalPeak is held to 305.6 MiB plus a measured Baseline, with no absolute cap: revised Goals, How we'll know it works
- QLT-46 Heaviest needs pkg/mcp's requiredness, JSON-name and decodes-itself rules from another package; the design names no source for them: revised API contract, Delivery
- QLT-47 mcptest's envelope wrapper and its serving fixture duplicate pkg/mcp's test helpers, and the design does not name them: revised Fit with existing features, API contract
- SCL-28 Blocked log sink: places fill in ~2 s not 1 s at 20 rps, and every 503'd request then parks at RequestLogger with no bound: revised Scaling, Decisions
- INF-15 Per-call log lines go to a host log collector with no stated volume, price or cap; Error lines are 2,458 bytes and a signed-in caller can make them: revised Infrastructure and dependencies
- SEC-25 Sampling acceptance assumes a load the design never caps; a caller picks which panic or 401 lines vanish, and drops leave no trace: revised Security
- FUN-78 The blocked-log-sink failure added to Scaling (places held, 504 at the cut, 503 until drained) has no test that would catch it: revised How we'll know it works

Round 24:
- BLD-39 The five per-call log fields are described, never named: key text and duration unit are left to a guess the design says is not left: revised Security
- SCL-29 Blocked-sink time-to-death ignores the 40 held places: ~10 min to 400 MiB, not 16, and ~60 s at 10x: revised Scaling
- SCL-30 Log-ingest precondition sized at 4.6 GB/day, but the sampler ceiling the design states is ~23 GB/day, reached at 10x: revised Infrastructure and dependencies
- FUN-79 The revision-25 fix that a tool panic line survives a flood of Error tool call lines is held only by a probe; no committed test runs the sampler: revised How we'll know it works
- FUN-80 shape.Check's In-is-a-struct and no-schema checks exist, the design says, only for Heaviest, and no H1 case reaches them: revised How we'll know it works

Round 25:
- GOAL-36 Log-ingest sizing (560 KB/s, 49 GB/day, a 455 GB/day case) and its precondition serve no goal, no test and no shipped doc, and the Non-goals hand the same question on: revised Infrastructure and dependencies
- GOAL-37 The separate 'tool panic' message and M25 (a test of zap's sampler) are scope no goal asks for, in a design that hands sampler behaviour to the server-limits design: revised Goals, non-goals, anti-goals
- QLT-48 M25 copies pkg/logger's four-method wrapper in a test adapter instead of using a constructor in pkg/logger; the swap is not weighed: revised How we'll know it works
- SCL-31 Log ceiling assumes a 180-byte request line, but RequestLogger logs the caller's path pre-auth: ~2 MB a line, ~400 MB/s: revised Infrastructure and dependencies
- INF-16 "Ceiling a caller can drive" of 560 KB/s assumes a 180-byte `request` line, but its `path` and `method` are the caller's, up to ~1-2 MB a line: revised Infrastructure and dependencies
- FUN-81 M25 says it fails if a zap release changes the default counts, but it reads those counts for both the sampler and its expectation: revised How we'll know it works
- FUN-82 The five-key log table added this revision has no test for subject, duration_ms, or the ok, error and result too large outcomes and levels: revised How we'll know it works

Round 26:
- SCL-32 Connector's own log volume is worked only at 100 calls an hour, not at the 20/s held to or at 10x: revised Infrastructure and dependencies
- FUN-83 'A tool panic is logged as tool panic, never tool call, with the five keys' is pinned only for a handler panic; decode and Out-marshal panics are not: revised How we'll know it works

Round 27:
- SCL-33 Connector's log share at 20 and 200 a second omits the `tool panic` line, its largest line with its own sampler count: revised Infrastructure and dependencies
- INF-17 Connector log-volume figures leave out `tool panic`, its largest line, yet call Error the worst case: revised Infrastructure and dependencies
- FUN-84 'A panic in the tool wrapper ... is one Error line tool panic' has no recover site covering the wrapper body and no test: revised Security

Round 28:
- BLD-40 "Adjacent" slot take and release disagrees with call.go and with Security's claim that the release has run before logCall: revised API contract
- BLD-41 Top recover's `tool panic` line: subject, request_id, duration and tool name when the panic is before they are set: revised Security
- GOAL-38 Third recover site and a guarded write cover a logger that panics, a case no goal names: revised Security
- GOAL-39 Log destination grows per-second and per-day byte ceilings that no goal, test or shipped doc uses: defended: two lenses asked for the connector's bounded share at the held load and 10x, the line sizes are the framework's so this design is where they can be computed, and they are labelled estimates and inputs
- QLT-49 'Take and deferred release are adjacent' contradicts the cited code and the Panics text: revised API contract
- QLT-50 Three recover sites in one wrapper, where a top recover could replace two: revised Decisions
- FUN-85 The top recover's guarded tool panic write ('a logger that panics again is swallowed') has no test; losing that inner recover ends the process: revised Security
- FUN-86 M5's top-recover case checks only outcome and panic_type, so a tool panic line missing tool, subject, request_id or stack passes: revised How we'll know it works

Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 30
