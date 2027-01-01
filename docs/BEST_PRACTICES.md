# simplegoapp — Best Practices & Patterns

simplegoapp is a lightweight dependency-injection framework for building Go web
applications. It uses reflection to wire constructor-based services together at
startup, injects those services into HTTP controllers, and provides thin,
interface-driven wrappers around common infrastructure (Postgres, Mongo,
logging, outbound HTTP, websockets, SMS).

This document captures the conventions established in this repository. Follow
them when adding new services, controllers, or integrations so the DI container
can wire everything automatically.

---

## 1. Project Layout

```
.
├── main.go                    # Composition root: config struct, routes, service list, models
├── config.yml                 # Production config (local.yml used outside PRODUCTION)
├── app/
│   ├── app.go                 # Framework core: DI container, config loading, server lifecycle
│   ├── router.go              # Route registration, controller injection, health check
│   ├── controller/<name>/     # HTTP controllers, one package per resource
│   ├── page/<name>/           # Server-rendered pages (app.Page), one package per page
│   └── tool/<name>/           # Connector tool sets (app.MCP), one package per set
├── domain/<name>/             # Business-logic services (application-specific)
├── pkg/<name>/                # Infrastructure & integration services (reusable)
│   ├── auth/                  # Sign-in: bearer tokens, web and phone sessions
│   ├── mcp/                   # Connector: serves tool sets as an MCP endpoint
│   ├── logger/                # zap-backed structured logger
│   ├── http/                  # Controller base type, outbound HTTP helpers, websockets
│   ├── postgres/              # gorm-backed Postgres service + migrations
│   ├── mongo/                 # Mongo service
│   ├── twilio/                # SMS integration
│   └── ticketmaster/          # Example third-party REST API client
└── kit/                       # @simplegoapp/kit: the TypeScript package apps build screens from (§10)
    └── fixture/               # The smallest app on the kit; the kit's own proof, never deployed
```

**Rules of thumb**

- `pkg/` holds services that could be reused by any app: databases, loggers,
  third-party API clients. They must not import from `domain/` or `app/`.
- `domain/` holds business logic. Domain services may depend on `pkg/` services
  and on each other.
- `app/controller/` and `app/page/` hold HTTP handlers only. Controllers and
  pages call domain services; they should not contain business logic
  themselves.
- `app/tool/` holds connector tool sets, which call domain services as
  controllers do.
- `main.go` is the single composition root — the only place where the full
  dependency graph, routes, config shape, and DB models are declared. The
  exception: a library's gorm model types live in its package; `main.go`
  registers them.
- `kit/` is the TypeScript package, as `pkg/` is the Go one: what any app's
  screens could reuse goes there, and it imports no app's code. An app's own
  screens are in its `client/` (§10).

---

## 2. The Service Pattern

Every injectable unit follows the same four-part shape (see
[domain/example/service.go](../domain/example/service.go),
[pkg/postgres/service.go](../pkg/postgres/service.go)):

```go
package example

// 1. An exported interface describing the public surface
type Service interface {
    Hello()
    Bye()
}

// 2. An unexported struct implementing it
type service struct {
    logger logger.Logger
}

// 3. Methods on the struct (receiver named `this` by convention)
func (this service) Hello() { ... }

// 4. A constructor whose parameters ARE the dependency declaration
func NewService(
    logger logger.Logger,
) Service {
    return &service{
        logger: logger,
    }
}
```

**Conventions**

- The primary file in each service package is named `service.go`.
- The interface is always named `Service`; the implementation is always the
  unexported `service`. Callers refer to it as `example.Service`,
  `postgres.Service`, etc. — the package name provides the context.
- `NewService` returns the **interface**, never the concrete struct. The DI
  container keys singletons by the returned interface type, and consumers
  depend only on interfaces, which keeps services mockable.
- Dependencies are declared exclusively as `NewService` parameters. Never reach
  for globals or construct a dependency inside a service.
- The method receiver is named `this` throughout the codebase.
- Struct fields group framework deps (logger) first, then service deps,
  separated by a blank line (see
  [domain/example2/service.go](../domain/example2/service.go)).

### Services depending on other services

Just add the other service's interface as a constructor parameter. The
container resolves ordering automatically:

```go
func NewService(
    logger logger.Logger,
    exampleService example.Service,
) Service {
    return &service{
        logger:  logger,
        example: exampleService,
    }
}
```

---

## 3. How Dependency Injection Works

Wiring happens once, at startup, in `app.NewApp`
([app/app.go](../app/app.go)), which delegates to the resolver in
[app/resolver.go](../app/resolver.go):

1. Every entry in the `serviceFuncs` slice passed to `NewApp` is a constructor
   function (e.g. `postgres.NewService`, `example.NewService`). A constructor
   must be a non-variadic function returning exactly one interface (or
   pointer); anything else fails startup with an error naming the offender.
2. The resolver reflects over each constructor exactly once and records what it
   *provides* (its return type) and what it *requires* (its parameter types):
   - `logger.Logger` → the shared logger singleton (always available; you never
     register it).
   - `map[string]interface{}` → the flattened config map (see §4).
   - anything else → must be provided by another registered constructor.

   Registering a constructor that returns a framework-provided type
   (`logger.Logger`, the config map) fails startup with an error — builtins
   cannot be overridden.
3. The dependency graph is resolved with a topological sort (Kahn's
   algorithm), so **registration order never affects correctness** — a service
   is always built after its dependencies. Among services whose dependencies
   are equally satisfied, initialization runs in **registration order**, making
   startup fully deterministic run to run.
4. Failures are diagnosed before any service is built, each with a precise
   message:
   - a parameter type nobody provides →
     `"func(...) example2.Service requires example.Service, but no constructor provides it"`
   - a dependency cycle → `"dependency cycle among: ..."` naming the members
   - an invalid constructor → an error naming the function and the rule it
     breaks.
5. Registering two constructors that provide the same type is allowed: the
   **last registered wins** and the overridden constructor is never called.
   Use this to swap in fakes or alternates by appending them after the
   defaults.

Every service is a **singleton**: one instance per process, shared by all
controllers and other services. `postgres.NewService` must always be
registered — `NewApp` panics with a named message otherwise, since migrations
depend on it.

**Registering a new service** is one line in `main.go`:

```go
host, port := app.ListenAddr("localhost", 8080)
app := app.NewApp(
    host,
    port,
    routes,
    []interface{}{
        postgres.NewService,
        twilio.NewService,
        mynewthing.NewService,   // ← just add the constructor
    },
    models,
    &config,
)
```

---

## 4. Configuration Pattern

Config is declared as a struct in `main.go` with three tags per leaf field:

```go
type config struct {
    Twilio struct {
        PhoneNumber string `yaml:"phone_number" config:"twilio_number" env:"TWILIO_PHONE_NUMBER"`
    } `yaml:"twilio"`
    Postgres struct {
        User     string `yaml:"user" config:"postgres_user" env:"POSTGRES_USER"`
        Password string `yaml:"password" config:"postgres_password" env:"POSTGRES_PASSWORD"`
        ...
    } `yaml:"postgres"`
}
```

- `yaml:` — where the value lives in the YAML file. The file is `config.yml`
  when `ENV=PRODUCTION`, otherwise `local.yml`.
- `config:` — the flat key under which the value is exposed to services. The
  whole struct is flattened into a single `map[string]interface{}`.
- `env:` (optional) — string fields only; any other type panics at startup
  (`config: <Section>.<Field> has an env tag but is not a string`). A set,
  non-empty variable wins over the YAML value, in the struct and in the flat
  map. Otherwise the YAML value is exported as that variable, for third-party
  SDKs that read from the environment (e.g. the Twilio client).

**Secrets** use `env:`: the committed `config.yml` leaves them empty,
`local.yml` (git-ignored) holds the development value, and the host's
environment holds production's.

**Every host sets two variables**, whether or not the app serves a connector:

- `ENV=PRODUCTION`. Without it the app reads `local.yml`, which is never
  deployed, and panics with `loading config file`.
- `GOMEMLIMIT`: `400MiB` on a 512 MiB host. On a larger host at the default
  limits (below) it is the host's memory less 112 MiB. Go's runtime reads the
  variable at startup, so there is no config key. With it the collector works
  harder as the heap nears the limit instead of letting it grow toward the
  host's; the rest is for the kernel's buffers, the binary, and what the
  collector lets past the limit.

With `ENV=PRODUCTION` and no memory limit, an app with an `app.MCP` entry
panics at startup with `app.MCP in production requires a memory limit: set
GOMEMLIMIT=400MiB`, and any other app logs the Warn `limits: no memory limit,
set GOMEMLIMIT` and starts. A limit above what the host has cannot be seen from
inside the process, so the host's size is checked where the host is chosen.

**A host that serves a connector** (`app.MCP`) has at least 512 MiB of memory.
Before such an app deploys, it measures its own tools with
`mcptest.RequestHeap` (§5, "Connector tools"). With `app.WebApp` too,
`Heap.Bound()` plus twice the export's bytes (the `app.WebApp: web export
loaded` line) is at most 400 MiB.

**Listen address**: `main.go` calls `app.ListenAddr("localhost", 8080)`, which
reads `HOST` and `PORT` (a set, non-empty variable replaces its default; `PORT`
must be decimal digits only, from 1 to 65535, so `+80` is refused). A bad
`PORT` panics at startup with the value it was given.

**Consuming config in a service**: take `config map[string]interface{}` as a
constructor parameter and pull namespaced keys out with a type assertion:

```go
func NewService(config map[string]interface{}) Service {
    return &service{
        apiKey:  config["ticketmaster_api_key"].(string),
        baseUrl: config["ticketmaster_base_url"].(string),
    }
}
```

**Conventions**

- Prefix `config:` keys with the service name (`postgres_user`,
  `ticketmaster_api_key`) so keys stay unique in the flat map.
- Config keys are two-level: a top-level section per service, leaf string
  fields inside. Values are treated as strings; only the number keys of
  "Limits" below may also be `int` fields.
- Document required config keys in a comment above `NewService` (see
  [pkg/twilio/service.go](../pkg/twilio/service.go)).

### Limits

Every app is limited, with no code, in what one connection, request, answer and
caller may cost it. The layers and their order are in
[app/CLAUDE.md](../app/CLAUDE.md), the pieces in
[pkg/http/CLAUDE.md](../pkg/http/CLAUDE.md).

| Key | `env:` name | Default | Range | Meaning |
|---|---|---|---|---|
| `limit_client_ip_header` | `LIMIT_CLIENT_IP_HEADER` | none | text | The header the host's proxy sets with the caller's address |
| `limit_connections` | `LIMIT_CONNECTIONS` | 128 | 1 to 65536 | Open connections, a websocket's included; past it a new one waits |
| `limit_header_bytes` | `LIMIT_HEADER_BYTES` | 16384 | 1024 to 1048576 | Size of a request's headers |
| `limit_header_seconds` | `LIMIT_HEADER_SECONDS` | 5 | 1 to 15 | Time for the headers to arrive |
| `limit_idle_seconds` | `LIMIT_IDLE_SECONDS` | 120 | 1 to 3600 | How long a connection may sit between requests; keep it above the proxy's own idle time |
| `limit_body_bytes` | `LIMIT_BODY_BYTES` | 16384 | 1 to 67108864 | Size of a request body, and of one websocket message |
| `limit_response_bytes` | `LIMIT_RESPONSE_BYTES` | 1048576 | 1 to 67108864 | Size of an answer |
| `limit_in_flight` | `LIMIT_IN_FLIGHT` | 20 | 2 to 65536 | Places: requests running at once, over all callers |
| `limit_address_in_flight` | `LIMIT_ADDRESS_IN_FLIGHT` | 8, or two fifths of `limit_in_flight` (rounded down, at least 1) when that is less | 1 to 65535 | Places one address may hold |
| `limit_address_rate` | `LIMIT_ADDRESS_RATE` | 20 | 1 to 1000000 | Requests a second from one address |
| `limit_address_burst` | `LIMIT_ADDRESS_BURST` | 100 | 1 to 1000000 | Requests one address may send at once before its rate applies |
| `limit_subject_in_flight` | `LIMIT_SUBJECT_IN_FLIGHT` | as `limit_address_in_flight`'s default | 1 to 65535 | Places one signed-in person may hold |
| `limit_subject_rate` | `LIMIT_SUBJECT_RATE` | 10 | 1 to 1000000 | Requests a second from one signed-in person |
| `limit_subject_burst` | `LIMIT_SUBJECT_BURST` | 40 | 1 to 1000000 | Requests one signed-in person may send at once before their rate applies |
| `limit_shutdown_seconds` | `LIMIT_SHUTDOWN_SECONDS` | 20 | 1 to 300 | How long requests in flight may take to finish after `SIGTERM` |

Pages keep caps of their own on a form (64 KiB) and an answer (1 MiB), a phone's
`POST /auth/app/token` takes a body of at most 1 KiB, and the connector has its
own caps and places (§5, "Connector tools").

**Changing one.** An app declares only the keys it changes. A key the host sets
has an `env:` tag, by the name in the table, and is then a string:

```go
Limits struct {
    ClientIPHeader string `yaml:"client_ip_header" config:"limit_client_ip_header" env:"LIMIT_CLIENT_IP_HEADER"`
    InFlight       string `yaml:"in_flight" config:"limit_in_flight" env:"LIMIT_IN_FLIGHT"`
    BodyBytes      int    `yaml:"body_bytes" config:"limit_body_bytes"`
} `yaml:"limits"`
```

- A value in the file for a key the struct does not declare is ignored with no
  message.
- Absent, empty or, in an `int` field, 0 means the default. No limit is turned
  off with 0; a rate of 1000000 turns that rate off.
- A value outside its range panics at startup, `0` in a string field included,
  and so does an address or subject share that is not below `limit_in_flight`.

**Behind a proxy**, name the header it sets in `limit_client_ip_header`, for
example `CF-Connecting-IP`, and only one the proxy overwrites: a header it
passes on lets a caller claim any address. Until the key is set, all callers
share one address's allowance.

**What a caller sees**, each as problem+json:

| When | Status | `code` | `Retry-After` |
|---|---|---|---|
| An address or a person is over their rate or places | 429 | `too_many_requests` | `1` |
| Every place is held | 503 | `unavailable` | `1` |
| The body is over the limit | 413 | `payload_too_large` | none |
| The answer is over the limit | 500 | `internal` | none |

This 429 or 503 may be retried for any method, because the handler did not run.
A request its address's limit admits and a later check refuses (the 413, the
401, a person's 429) holds a place of its address while that answer is written,
so three addresses can fill the 20 places with refusals alone.

**Sizing `limit_in_flight`.** On a 512 MiB host, with `limit_connections` and
`limit_header_bytes` at their defaults, it is at most

```
(335 − 12.8 − 35.3 − web export − connector) / m
```

all in MiB of live heap: 335 is what the host can carry, 12.8 the process and
35.3 the connections.

- `m` is what one place holds at its worst: the larger of an accepted body with
  its rows, their encoding and the buffer, and a rejected body alone. The rows
  are the app's own, and they count. The default of 20 is worked for an `m` of
  4.46: a 16 KiB body decoded into structs of 128 bytes, and a 1 MiB answer.
- A page's place is its 64 KiB form, about 1.9 MiB, both of its buffers and its
  data. Without the data that measured 3.9 MiB. The default of 20 counts no
  data, so an app adds what its pages load.
- A place whose handler outlives its cut also keeps up to 0.28 MiB of headers.
- `web export` is what a web app served from memory takes, and 0 without one.
- `connector` is 0 without an `app.MCP` entry. With one it is what the
  connector's own 40 places hold, 152.8 for the framework's test tools, and 32
  times what one tool handler loads. The PR that gives an app its first
  connector tool measures 32 calls holding their real rows and checks the whole
  sum against the 335.

Each place may also use one database connection when handlers make their calls
one after another. An app whose handlers run calls in parallel lowers
`limit_in_flight`.

**Larger bodies.** `limit_body_bytes` is for every route, and a decoded body is
larger than its bytes, so an app that raises it works `m` again. If it serves
clients directly, with no proxy, a large body may also arrive slowly: on some
kernels a connection keeps the 8 KiB receive window it had in the queue.

**Websockets.** Each holds a place until its handler returns. An app with them:

- sets `limit_in_flight` to its open sockets plus its ordinary requests, raises
  `limit_address_in_flight` and, with sign-in, `limit_subject_in_flight`, and
  keeps the total under `limit_connections`;
- works its own memory and database sums, since the defaults' are for 20 places;
- calls `conn.SetReadLimit(n)` before its first read in a handler that receives
  messages over `limit_body_bytes`;
- also reads in a handler that only sends, in a goroutine of its own, and
  returns when that read fails. `SendMessage` does not report a client that has
  gone, so without the read the handler keeps its place;
- limits messages itself where its handler does costly work for each: the rates
  are spent once, at the handshake.

---

## 5. Controller Pattern

Controllers live in `app/controller/<resource>/controller.go`. There are two
kinds: spec-first controllers implementing a generated OpenAPI contract (the
standard for public endpoints), and verb-convention controllers for
everything else.

### Spec-first APIs (the standard for public endpoints)

Public API endpoints are contract-first. The exceptions are pages, the
framework's own routes under `/auth/` and the web app (`app.WebApp`, see
[pkg/webapp/CLAUDE.md](../pkg/webapp/CLAUDE.md)). A page is a
server-rendered HTML screen registered with `app.Page`, served without a
token and outside the contract, that renders its own screens with
`this.RenderPage` (see [app/page/CLAUDE.md](../app/page/CLAUDE.md)); errors
from around a page stay problem+json. For an API endpoint, author
`api/v1/openapi.yml`, run `make api`, and implement the generated
`apiv1.ServerInterface` on a controller registered with `app.Spec(...)` in
`main.go` (pass `pkghttp.SpecErrorHandler` as the `ErrorHandlerFunc` so
parameter-binding failures stay problem+json). Bodies come in via
`this.Bind`, responses go out via `this.Respond(w, r, status, v)` (JSON by
default, negotiated by `Accept`), and failures via
`this.Problem(w, r, err)` — RFC 9457 `application/problem+json` with a
stable `code`. Unmatched routes and wrong methods also return problems (the
router installs 404/405 handlers). Every route gets request IDs, panic
recovery, request logging, timeouts, CORS, and the auth hook automatically.
(The connector's timeout is `pkg/mcp`'s: its requests skip `TimeoutMW`, and
`pkg/mcp` cuts them at 10 s with `pkghttp.Buffered` inside its reader
place.) Validation belongs at the edge: generated code binds but does not
validate, so controllers enforce the contract's constraints (see the limit
clamp and sku/quantity checks in the reference); domain services own only
invariants that must hold for every caller. `make check-api` (run by CI)
fails if `api/` drifts from the spec. The verb-method convention below
remains for websockets and out-of-contract endpoints (`/health`, the
framework's own routes under `/auth/` and the web app (`app.WebApp`) are
framework-registered). See `app/controller/orders/` for the reference
implementation.

### Sign-in (pkg/auth)

Register `auth.NewService` in the service slice in main.go. Two rules then
hold:

- Public are `/health`, the protected-resource metadata paths, the pages
  (`app.Page`), the web sign-in callback `/auth/web/callback`; with
  `app.WebApp`, `GET /auth/web/start` and `GET`/`HEAD` on a path no route serves
  outside `app.ReservedPaths`; and, with `app.AppSignIn`, `GET /auth/app/start`,
  `GET /auth/app/callback` and `POST /auth/app/token`.
- Every other route needs a caller: it accepts a connector's bearer token; with
  `app.WebApp`, a session cookie; or, with `app.AppSignIn`, an app session
  token. The connector's own path accepts the connector's token only.

Without it, the app logs `auth: not registered, every route is public` and
nothing changes.

Four config keys, none a secret, so they are committed in `config.yml` and
set in `local.yml`: `auth_provider` (`workos`), `auth_issuer`,
`auth_resource` (this API's absolute URL, the token audience) and the
optional `auth_jwks_url` (default `<auth_issuer>/oauth2/jwks`).
`auth_issuer`, `auth_resource` and a set `auth_jwks_url` must be absolute
URLs: a lower-case `http://` or `https://`, a host, a port from 1 to 65535 if
any, and no userinfo, `?` or `#`. In production (`ENV=PRODUCTION`) they must
also start with `https://`. Otherwise startup panics.
An app declares the keys in its config struct under these `config:` names:

```go
type Config struct {
    Auth struct {
        Provider string `yaml:"provider" config:"auth_provider"`
        Issuer   string `yaml:"issuer"   config:"auth_issuer"`
        Resource string `yaml:"resource" config:"auth_resource"`
        JWKSURL  string `yaml:"jwks_url" config:"auth_jwks_url"`

        AllowedEmails string `yaml:"allowed_emails" config:"auth_allowed_emails" env:"AUTH_ALLOWED_EMAILS"`
    } `yaml:"auth"`
}
```

A fifth key, `auth_allowed_emails`, is optional: the email addresses,
separated by commas, of the only people the app serves. With it set, everyone
else is refused at every sign-in and with `403` for a bearer token, on the API
and the connector alike; without it anyone can sign in, and every start says
so at Warn. The list itself is set on the host, never committed: an app that
must never be open commits `nobody@example.invalid` in `config.yml`, which
holds until the host's `AUTH_ALLOWED_EMAILS` is set. See "Only named people"
and "Changing the list" in [pkg/auth/CLAUDE.md](../pkg/auth/CLAUDE.md).

A sixth key, `auth_app_redirect_uri`, is optional and not a secret: the address
of the phone app that `app.AppSignIn` sends a finished sign-in to. Read "Phone
sign-in" in [pkg/auth/CLAUDE.md](../pkg/auth/CLAUDE.md) before setting an
`exp://` address on a deploy that people use.

Handlers read the caller with `auth.FromContext(r.Context())`, which returns
the verified `auth.Identity{Subject}`; `ok == false` means no verified caller,
so the handler refuses. Never combine sign-in with
`pkghttp.SetAuthMiddleware`: `NewApp` panics when both are set. While sign-in is
registered, an app route on `/health` or a metadata path is never reached (see
`app/CLAUDE.md`).

WorkOS settings: enable Client ID Metadata Document, add a Resource Indicator
equal to `auth_resource`, and turn public sign-up on. An app with a list that
takes bearer tokens also needs the token template of
[pkg/auth/CLAUDE.md](../pkg/auth/CLAUDE.md), saved before the connector is
connected, or every token is refused.

**Ownership rule.** Sign-up is open, so a valid token only says who the caller
is. Every record a handler reads or writes must be checked against
`Identity.Subject`. See [pkg/auth/CLAUDE.md](../pkg/auth/CLAUDE.md).

### Connector tools (pkg/mcp, app.MCP)

An app can serve tools to Claude as an MCP connector. A tool set is a struct
in `app/tool/<name>/` whose `Tools()` declares each tool with
`mcp.NewTool(mcp.Spec{...}, this.method)`. Register it in main.go's routes
(`notestool` is `app/tool/notes`, imported under an alias as controllers are):

```go
routes := []interface{}{
    // ...
    app.MCP("/mcp", mcp.Info{Name: "myapp", Version: "1.0.0"}, &notestool.Tools{}),
}
```

`app.MCP` requires `auth.NewService` in the service slice and serves
`POST <path>` behind sign-in. An app has at most one entry; its path starts
with `/`, is not `/health` or a metadata path, and is answered by no other
route. Tool sets are pointers to structs whose exported fields are injected
like a controller's. Each registration mistake panics at startup with a named
message (see [app/CLAUDE.md](../app/CLAUDE.md) and
[pkg/mcp/CLAUDE.md](../pkg/mcp/CLAUDE.md)), except a route the clash check
cannot see, which starts and shadows the connector (see app/CLAUDE.md, the
clash check's limit). App code never imports the MCP SDK; only `pkg/mcp`
does.

A tool set follows five rules ([app/tool/CLAUDE.md](../app/tool/CLAUDE.md)):

- it injects `domain/` services by field;
- it never imports `api/`, `pkg/http` or `apierror`;
- it checks argument lengths and ranges itself;
- it returns `mcp.Errorf` for a mistake in the caller's request, whose text
  reaches Claude (cut at 1 KiB), and a plain error otherwise, which reaches
  Claude as `internal error` and is logged by type only;
- it checks that each record belongs to the caller (below).

**Schema and context.** `In` and `Out` are structs. `In`'s JSON schema is
inferred from the type: a `json` tag names a field, a `jsonschema` tag
describes it, a pointer field is optional, and unknown fields are refused at
every level. Arguments are checked before the handler runs; the schema
carries no length or range limits. The handler gets the request's context,
with the 10 s deadline, and must return when it is done.

**Ownership rule for tools.** A tool reads the caller with
`auth.FromContext(ctx)` and checks every record it reads or writes against
`Identity.Subject`, as a handler does; `ok == false` means refuse.

**Bounds a caller can hit.** A call that finds no free slot (32 running calls
per instance, 8 per subject) gets `connector busy, try again`, and a result
whose JSON is over 256 KiB gets `result too large`; both are tool results with
`isError: true`. Arguments the schema refuses get the validator's message, cut
at 1 KiB. A request body over 256 KiB gets `413` `request body too large`,
and one over 8,192 JSON values or 32 levels deep `413` `request body too
complex`. A body with anything after its first JSON value gets `400`
`request body is not one JSON value`, and a batch `400` `batches are not
supported`. A request that finds no reader place free (40 per instance, 8 per
subject) gets `503` `connector busy` with `Retry-After: 1`, and one still in
progress 10 s after its place was taken gets `504` `request timed out`. See
[pkg/mcp/CLAUDE.md](../pkg/mcp/CLAUDE.md).

**Memory, before deploying.** Each JSON value in the arguments can fill a
whole element of a slice or map, so keep elements small and put optional parts
behind a pointer field. An app with a connector runs, as part of its
acceptance and before it deploys, `mcptest.RequestHeap` over
`mcptest.Heaviest`'s bodies for every tool, in a test binary of its own, and
holds `Heap.Bound()` to at most 400 MiB (the `GOMEMLIMIT` of §4). A type that
decodes itself is the app's: `Heaviest` fails a tool whose map key, element or
required field, read through pointers and arrays, decodes itself, and the app
then passes that tool's bodies as `given`. An optional field of such a type is
left out of `Heaviest`'s bodies without a failure, so it is not measured
unless the app passes a body that fills it as `given`
([pkg/mcp/mcptest/CLAUDE.md](../pkg/mcp/mcptest/CLAUDE.md)).

### Verb-convention controllers (websockets and out-of-contract routes)

Verb-convention controllers follow a convention-over-configuration model
([app/controller/example/controller.go](../app/controller/example/controller.go)):

```go
type ExampleController struct {
    http.Controller              // embed the framework base — always first

    ExampleService example.Service  // exported fields are injected by type
}

func (this ExampleController) GET(w http.ResponseWriter, req *http.Request) { ... }
func (this ExampleController) POST(w http.ResponseWriter, req *http.Request) { ... }
```

**How it works**

- Embed `http.Controller` (from `pkg/http`). It carries the logger and provides
  request/response helpers.
- Declare service dependencies as **exported struct fields typed as the service
  interface**. The router injects the matching singleton into each field at
  startup ([app/router.go](../app/router.go)).
- Handler methods are named after the HTTP verb they serve: `GET`, `POST`,
  `PUT`, `DELETE`. The router registers one route per verb method it finds. A
  controller with no verb (or `SOCKET`) method panics at startup.
- Routes are declared in `main.go` as a flat alternating list:

  ```go
  routes := []interface{}{
      "/hello",     &controller.ExampleController{},
      "/v1/socket", &controller.SocketController{},
  }
  ```

  Always pass a **pointer** to the controller so fields can be injected.
- A `/health` route returning 200 is registered automatically.

**Request handling helpers** (all on the embedded `http.Controller`, all with
built-in error logging):

| Helper | Use |
|---|---|
| `this.ParseParams(req, &obj)` | Decode query params into a tagged struct |
| `this.ParseBody(req, &obj)` | Decode a JSON body into a tagged struct |
| `this.Respond(w, req, status, obj)` | Encode `obj` per `Accept` (JSON default), set status |
| `this.Problem(w, req, err)` | Render `err` as RFC 9457 problem+json (typed `apierror` values keep their status; unknown errors become logged 500s) |

Request and response shapes are defined as structs with `json:` tags —
anonymous structs inline in the handler for one-off shapes, named structs when
reused.

### Websocket controllers

Name the handler `SOCKET` and use the upgrade/read/write helpers:

```go
func (this SocketController) SOCKET(w http.ResponseWriter, req *http.Request) {
    conn, out, err := this.Upgrade(w, req)   // upgrades + starts writer goroutine
    if err != nil {
        return
    }
    defer conn.Close()
    defer close(out)
    end := time.Now().Add(socketLife)
    conn.SetReadDeadline(end)  // the read fails and the loop ends
    conn.SetWriteDeadline(end) // and so does a write to a client that has stopped reading

    for {
        msg, err := this.ReadSocket(conn)    // expected-close errors are not logged
        if err != nil {
            break
        }
        this.SendMessage(out, response{...}) // marshals to JSON, sends on out channel
    }
}
```

Writes always go through the `out` channel (never write to the conn directly) —
a dedicated goroutine owns the write side.

A socket that a signed-in caller holds ends after a stated life, since its
caller is checked at the handshake alone. Both deadlines are set, before the
first send: with the read deadline alone, a handler waiting to send to a client
that has stopped reading never reaches the read, and the socket has no end.
At the read deadline `ReadSocket` sends the client a close with code 1001 and
logs nothing: that end is the stated one, and a client reaches it by waiting.

An open socket holds one of the app's places, and its messages are limited in
size but not in rate: §4, "Limits", says what an app with websockets sets.

---

## 6. Wrapping Third-Party Libraries

A core principle of the repo: **application code never imports third-party
packages directly**. Every external dependency is hidden behind a `pkg/`
service with a `Service` interface:

- `gorm` → `pkg/postgres` — generic `Find` / `First` / `Page` / `Insert` /
  `Upsert` / `Delete` / `GetOrCreate` / `RunMigrations` methods so callers
  never see `*gorm.DB`.
- `zap` → `pkg/logger` — a four-method `Logger` interface
  (`Info`/`Warn`/`Error`/`Fatal`) over the sugared logger.
- `net/http`, `gorilla/websocket`, `gorilla/schema` → `pkg/http`.
- `golang-jwt/jwt` and `MicahParks/jwkset` → `pkg/auth` — `Verify`,
  `Middleware`, `FromContext`; app code never parses a token.
- `twilio-go` → `pkg/twilio` — a single `SendSMS(phoneNumber, body string)`.
- Linear's GraphQL API → `pkg/linear` — issues, comments, states, and Relay
  cursors, so no caller writes a GraphQL document.
- Gmail's REST API → `pkg/gmail` — message-granular search/read/labels and a
  send that can only address the authenticated user.
- `google/uuid` → `pkg/id` — a single `New() string` returning UUIDv7, whose
  lexical order is creation order (keyset pagination relies on this).
- `modelcontextprotocol/go-sdk` and `google/jsonschema-go` → `pkg/mcp` —
  `NewTool`, `NewHandler`, `Errorf`; app code never imports the SDK.

When leaking a third-party type is unavoidable, re-export it with a **type
alias** so consumers still only import the wrapper package:

```go
// pkg/http/http.go
type (
    ResponseWriter = http.ResponseWriter
    Request        = http.Request
)

// pkg/mongo/service.go
type D = bson.D
type M = bson.M
type ObjectID = primitive.ObjectID
```

This keeps swap-ability real: replacing zap or gorm touches one package.

### External REST API clients

[pkg/ticketmaster](../pkg/ticketmaster/service.go) is the template for
integrating a third-party HTTP API:

- `service.go` — the `Service` interface, config-driven constructor (API key,
  base URL from config), and endpoint methods.
- One file per endpoint (e.g. `find_events.go`) holding the request query
  struct (`FindEventsQuery`) and the fully-typed response struct
  (`FindEventsResponse`) with `json:` tags mirroring the provider's payload.
- Outbound calls go through the package-level helpers in `pkg/http`
  (`http.GET(url, params, &resp)`, `http.POST(url, body, &resp)`), which share
  a single `http.Client` with a 10-second timeout and handle query encoding
  (including slices) and JSON decoding.
- A client that needs a deadline, a size bound, the response status, or no
  redirects (any client whose URL must stay `https`) calls
  `http.GetBytes(ctx, url, maxBytes)` instead and decodes the body itself;
  `http.GET` stays for the rest. [pkg/weather](../pkg/weather/request.go) is
  the example.

---

## 7. Database Patterns

### Postgres (primary store)

- Models are plain structs with `gorm:` tags, declared in `main.go` and passed
  to `NewApp` (the exception: a library's gorm model types live in its
  package; `main.go` registers them, as `&auth.Session{}` for `app.WebApp` and
  `app.AppSignIn`, with `&auth.Handoff{}` beside it for the latter):

  ```go
  type SampleModel struct {
      Id   string `gorm:"type:uuid;primaryKey"`
      Name string `gorm:"type:varchar(100);index"`
  }

  models := []interface{}{&SampleModel{}}
  ```

- `NewApp` runs `AutoMigrate` on all registered models at startup, before the
  server starts. Migration failure is fatal.
- Postgres is a first-class citizen: the `App` struct holds `postgres.Service`
  directly, so it is effectively required. Comment it out of the service list
  only if you also remove models/migrations.
- Data access goes through the `postgres.Service` interface: `Find(model, conds...)`
  for filtered multi-row selects, `First` (single row, `ErrNotFound`), `Page`
  (ordered + bounded), `Insert`, `Upsert(objects, conflictColumns...)` for bulk
  insert-or-update, `Delete` (condition required), `GetOrCreate`, and
  `Transaction(fn)` — the callback receives a transaction-bound `Service`; use
  it (not the outer service) for every call inside the transaction. Add new
  query methods to the interface rather than exposing gorm. See
  [pkg/postgres/CLAUDE.md](../pkg/postgres/CLAUDE.md) for each method's sharp
  edges.

- Connection config: with `ENV=PRODUCTION`, `postgres_sslmode` must be
  `require`, `verify-ca` or `verify-full`, and `postgres_user` and
  `postgres_password` must be non-empty; startup panics otherwise. Outside
  production `postgres_sslmode` is optional (`disable`, `allow`, `prefer`,
  `require`, `verify-ca`, `verify-full`). Credentials are stored raw in config,
  never percent-encoded: the DSN escapes them.

### Mongo (optional)

`pkg/mongo` follows the same shape with a `context.Context` first parameter on
every method — collection-name-first methods (`Find(ctx, collection, filter,
result)`), `BulkUpsert(ctx, collection, filters, updates)` for insert-or-update
of many documents in one write, and `Transaction(ctx, fn)` — the callback
receives a transaction-bound `Service`; use it (not the outer service) for
every call inside the transaction (requires mongo running as a replica set; do
not nest). Guard rails: `Find` and `BulkUpsert` (per-filter) reject nil and
empty filters with `ErrNoFilter` — `Update` and `FindOneAndUpdate` do not, so
an empty filter there matches every document. `Insert` accepts either a single
document or a slice.

---

## 8. Error Handling & Logging Conventions

- **Startup errors are fatal**: config load/parse failures, DB connection
  failures, invalid controllers, and unresolvable dependencies all `panic` or
  `logger.Fatal`. The app should never come up half-wired.
- **Request-time errors are returned**, logged where they occur, and surfaced
  to clients via `this.Problem(w, req, err)` as RFC 9457 problems: typed
  `apierror` constructors choose the status; unknown errors are logged with
  the request ID and masked as generic 500s.
- Logging is structured key-value throughout, via the injected `logger.Logger`:

  ```go
  this.logger.Error(
      "connecting to postgres",   // message: lowercase phrase describing the action
      "error", err,               // alternating key, value pairs
  )
  ```

  The message describes what was being attempted ("parsing query params",
  "running migration"), and context (err, path, params) goes in the key-value
  pairs — never `fmt.Sprintf` into the message.
- Services log their own failures at the point of error *and* return the error
  to the caller.
- An error `pkg/postgres` produced reads `postgres: <kind>`, or
  is `ErrNotFound`, `ErrStringCondition`, `ErrEmptyCondition` or
  `ErrCreateCondition`, and is safe to log. `pkg/postgres` has already
  logged a driver failure with its kind, so log your own line for what you
  know beyond that. An error your own `Transaction` callback returned comes
  back as you wrote it: it is as safe as you made it.

---

## 9. Checklist: Adding a New Feature

Anything more than a simple bug fix needs an approved design before code. Write
it with the skill `standard:system-design` (plugin `standard@simplegoapp`, in
`plugins/standard/`; its session rules are in `plugins/standard/rules.md`), saved
as `docs/superpowers/specs/YYYY-MM-DD-<topic>-design.md`. The code PR's
description names it with `Design: <path>` (`Design: <path> §<n>` for one part
of it); a simple bug fix's names the promise it restores with `Fixes: <path>`.
Base to Base's Granite Chief holds the PR to those lines. The code PR may add
the plan `superpowers:writing-plans` wrote for that part, in the form
`plugins/standard/rules.md` gives. Then follow the checklist for the kind of
change:

**A new screen** is §10's: a route in `client/src/app/` over the kit's
components, by "The app checklist" there.

**A new domain service**

1. Create `domain/<name>/service.go`.
2. Define `Service` interface, unexported `service` struct, `NewService`
   constructor taking `logger.Logger` plus any service interfaces / config map
   it needs, returning `Service`.
3. Register `<name>.NewService` in the service slice in `main.go`.

**A new controller/route**

1. Create `app/controller/<name>/controller.go`.
2. Define a struct embedding `http.Controller` with exported service-interface
   fields.
3. Add verb-named methods (`GET`, `POST`, ...) or `SOCKET`.
4. Add `"/path", &controller.MyController{}` to `routes` in `main.go`.

**A new connector tool**

1. Create `app/tool/<name>/` with a struct whose exported fields are the
   domain services it needs (see `app/tool/CLAUDE.md`).
2. Declare each tool in its `Tools()` with `mcp.NewTool(mcp.Spec{Name, Title,
   Description, ...}, this.method)`, taking an `In` struct and returning an
   `Out` struct.
3. In the handler, check argument lengths and ranges, check each record
   against `auth.FromContext(ctx)`'s `Subject`, return `mcp.Errorf` for the
   caller's mistakes, and return when `ctx` is done.
4. Add the set to the `app.MCP(path, info, ...)` entry in `routes` in
   `main.go`, creating the entry if there is none, with `auth.NewService` in
   the service slice.
5. Before deploying, measure the tools with `mcptest.RequestHeap` over
   `mcptest.Heaviest`'s bodies and hold `Heap.Bound()` to at most 400 MiB;
   the host sets `GOMEMLIMIT=400MiB` (§4).

**A new page**

1. Create `app/page/<name>/` with a controller struct embedding
   `http.Controller`, exported domain-service fields, and value-receiver
   `GET` and/or `POST` methods (see `app/page/CLAUDE.md`).
2. Put its templates beside it under `//go:embed`, with a package-level
   `var x = pkghttp.NewPage(fs, "name.html")`, and render every screen with
   `this.RenderPage`.
3. Add `app.Page(path, &<name>.Ctrl{})` to `routes` in `main.go`.
4. For web sign-in: `auth.NewService` in the service slice, the four keys
   `auth_client_id`, `auth_api_key`, `auth_web_secret` and
   `auth_workos_base_url` in the config struct and config files (the two
   secrets empty in `config.yml`, with `env:` tags), and
   `app.WebSignIn(&signin.Result{})` in `routes`, its type in
   `app/page/signin/`. In an app with `auth_allowed_emails` its `Failed` also
   gets `not_allowed`, for an account that is not on the list.

**A new third-party integration**

1. Create `pkg/<name>/service.go` following the ticketmaster/twilio template.
2. Expose a minimal `Service` interface; keep the vendor SDK types internal
   (alias any that must leak).
3. Add a config section + `config:`-tagged fields to the config struct in
   `main.go` and values to `config.yml` / `local.yml`.
4. Register the constructor in `main.go`.

**New config values**

1. Add the field to the config struct in `main.go` with `yaml:` and `config:`
   tags (and `env:` if an SDK needs an env var).
2. Add the value to `config.yml` (and `local.yml` for local dev). A secret
   stays empty in `config.yml` and gets an `env:` tag; `local.yml` holds the
   development value and the host's environment holds production's.
3. Read it in the service constructor via `config["<key>"].(string)`.

---

## 10. App clients (TypeScript)

An app's screens, for the web and the iPhone, are one Expo project in its
`client/`, built on `@simplegoapp/kit` ([kit/](../kit/CLAUDE.md)). The rules of
a screen are in [kit/UI_STANDARD.md](../kit/UI_STANDARD.md), the client's in
[kit/src/client/CLAUDE.md](../kit/src/client/CLAUDE.md), and this section says
where each is held and repeats none. [kit/fixture/](../kit/fixture/CLAUDE.md)
is the smallest app that follows the checklist: read its files beside each
item, and copy none of its screens. `basetobase/` has its own TypeScript and is
outside this section.

### The app checklist

1. `client/` is a pnpm project of its own:
   - `package.json`, with a `"packageManager"` field naming pnpm 12.30.1, the
     script `check`, and every package below at the version shown (a `~` is a
     range, a bare number is exact). They are the kit
     ("The kit as a dependency"), each kit peer, `expo-updates`, and what the
     router needs that no peer covers, `expo-linking` to
     `@react-native/metro-config`. Installs are strict about peers, so one
     left out fails the first install.
     [kit/fixture/e2e/installed.mjs](../kit/fixture/e2e/installed.mjs)
     installs exactly this list outside the workspace.

     ```json
     "dependencies": {
       "@simplegoapp/kit": "github:aghchan/simplegoapp#<commit>&path:/kit",
       "expo": "58.1.5",
       "react": "19.3.0",
       "react-dom": "19.3.0",
       "react-native": "0.88.2",
       "react-native-web": "~0.21.4",
       "expo-router": "~58.1.2",
       "react-native-safe-area-context": "~5.11.1",
       "react-native-svg": "15.16.0",
       "@react-native-community/datetimepicker": "9.2.1",
       "expo-secure-store": "~58.0.4",
       "expo-web-browser": "~58.1.0",
       "expo-crypto": "~58.0.9",
       "expo-network": "~58.0.6",
       "expo-constants": "~58.0.16",
       "@react-native-async-storage/async-storage": "2.2.0",
       "expo-updates": "~58.0.25",
       "expo-linking": "~58.0.18",
       "react-native-screens": "~4.31.0",
       "react-native-gesture-handler": "~3.3.0",
       "react-native-reanimated": "4.7.1",
       "react-native-worklets": "0.13.3",
       "@react-native/metro-config": "0.88.2"
     },
     "devDependencies": {
       "@playwright/test": "1.66.1",
       "openapi-typescript": "7.13.0"
     }
     ```

     The other development tools (jest, the testing libraries, TypeScript,
     eslint) are the `devDependencies` of
     [kit/fixture/package.json](../kit/fixture/package.json), at its versions.
   - `pnpm-workspace.yaml` with the settings of this repository's
     [root file](../pnpm-workspace.yaml), and the lockfile.
   - `tsconfig.json` with the two settings of
     [kit/fixture/tsconfig.json](../kit/fixture/tsconfig.json), `strict` and
     `moduleSuffixes`.
   - `go.mod`, which keeps `client/` out of the app's Go module.
   - `CLAUDE.md`, with the `## Architecture rules` section of
     [kit/CLAUDE.md](../kit/CLAUDE.md).
   - `check` needs no server, database or browser: `types:check`, type-check,
     lint, jest, both exports, and the bundle check of "Web-only screens" when
     the app has such a screen.
2. `app.json`: `name`, `slug`, `platforms: ["ios", "web"]`,
   `userInterfaceStyle: "automatic"` (the app then follows the phone's scheme;
   no app sets the status bar, whose default style the system fits to what is
   under it), `icon` and `web.favicon` (one square image; Expo Go shows the
   icon in place of a splash screen, so there is none to make),
   `web.output: "single"`, `runtimeVersion: { "policy": "sdkVersion" }`, and
   `["expo-router", { "sitemap": false }]`.
3. `metro.config.js` with `withKit`, `reserved-paths.json` and its Go test
   (here `TestG3ReservedPaths` in [main_test.go](../main_test.go)); a jest configuration
   whose transform includes the kit; `eslint.config.js` spreading `uiRules`;
   `UI_ADDENDUM.md` with its `checkInventory` test; the `checkApp` test
   ([kit/fixture/src/checks.test.ts](../kit/fixture/src/checks.test.ts) holds
   both). The `local.yml` the app's CI copies holds
   `auth.workos_base_url: http://localhost:9100` and
   `auth.client_id: client_test`, which are what the browser harness's fake
   WorkOS serves.
4. `src/client.ts`
   (`createClient<paths>({ serverUrl: process.env.EXPO_PUBLIC_API_URL ?? '<the deployed origin>' })`),
   `src/api/schema.d.ts`, and in `src/app/` the layout, `signin.tsx`,
   `account.tsx` and `+not-found.tsx`. The layout's `links` hold `/` and
   `/account`, the first named for what the home screen shows:
   `[{ href: '/', label: 'Trips' }, { href: '/account', label: 'Account' }]`.
5. Routes: opaque ids only in an address; no dot in a segment; no platform
   ending; web-only screens as "Web-only screens" says.
6. Data screens and actions:
   - Every data screen is a `DataView`, and reads the query's data in
     `children` alone, but for a title, which has a fallback for a missing
     field: a throw outside what `children` draws is `ScreenError`'s, whose
     "Try again" refetches nothing. A paged list passes an explicit `limit` and
     the API's cursor and ends with `LoadMore`; its design states the page size
     and the most pages it can hold, which is also how many requests one
     refresh makes and what the phone saves.
   - A return to the tab or to the app re-reads every mounted query that is
     past "Fresh for" (60 s). An app with a read budget counts those reads,
     and sets `staleTime` on the query that needs fewer.
   - Every action says what it shows while it runs, when it fails and with no
     network; one that can wait on a sleeping server shows the waking line,
     under its button or as its dialog's message. A failure goes through
     `useFailure` or the place it happened.
   - A phone screen's design states how many of each query one person can open
     in a year, ones deleted since included, and the largest answer, since the
     phone keeps them all until a sign-out and holds them in memory.
   - A query whose data changes shape keeps its key, and its `select` accepts
     every shape an earlier version saved; a jest test draws the screen from
     the older shape.
   - The harness's 1,875,000 bytes ("Browser tests") are the first load's:
     `index.html` and the files it names. What a route fetches after that is
     held to nothing, so a design states the bytes of a heavy route.
7. No image or font is loaded from a package. pnpm keeps packages under
   `.pnpm`, the export copies that name into the asset's path, and `app.WebApp`
   serves no path with a dot-named segment.
8. CI: one `client` job, which runs `pnpm run check` and then the app's own
   Playwright flows on the harness, only when `client/` or
   `api/v1/openapi.yml` changed, and which a new push to the pull request
   cancels. It has `permissions: contents: read`, checks out with
   `persist-credentials: false`, and uses no Actions cache (no `cache:` input
   and no `actions/cache`), so it can write nothing that a job on `main`
   restores.
9. Shipping: the deploy image carries the server binary, `config.yml` and
   `client/dist`, made by `npx expo export --platform web`. The server goes
   first: a change that makes the client need something new from the API (a
   route, a field, an accepted value) ships its server half in an earlier pull
   request, and the client half merges only once that server is live. The API
   never removes or renames anything a published phone bundle uses in the
   release that stops using it, since a phone runs an older bundle until it is
   next opened with a network.
10. Every record a handler reads or writes is checked against
    `Identity.Subject` (§5, "Sign-in"). This repository's sample orders are
    not: every signed-in caller sees the same ones. A real app checks
    `Identity.Subject` on each record, and that store is not a shape to copy.

What fails when an item is missed: a wrong `reserved-paths.json` fails item 3's
Go test; a component with no addendum row fails the `checkInventory` test; a
route file with a platform ending or a dot in its name fails the `checkApp`
test; a layout without one of item 4's two links throws on the first run. The
rest is a reviewer's, and the design lenses'
(`plugins/standard/skills/system-design/lenses/`, the `## TypeScript` blocks).

### Web-only screens

A screen that exists on the web alone has a route file with no platform ending
that only re-exports a module outside `src/app/`: `src/app/planner.tsx` is
`export { default } from '../web/Planner'`, beside `src/web/Planner.web.tsx`,
the screen, and `src/web/Planner.tsx`, a `WebOnlyScreen`. Metro resolves the
module for each platform, so the iPhone's bundle holds the plain one alone and
the address still opens there. The fixture's pair is
[kit/fixture/src/web/](../kit/fixture/src/web/).

An app with such a screen copies
[kit/fixture/check-bundles.mjs](../kit/fixture/check-bundles.mjs) into its
`check`, with markers of its own. The script is tooling, not a kit module, so
the rule against copying a kit file does not cover it.

### Client types

`client/src/api/schema.d.ts` is made from `api/v1/openapi.yml` and committed.
`pnpm --dir client run types` runs
`openapi-typescript ../api/v1/openapi.yml -o src/api/schema.d.ts`, and
`types:check` runs the same with `--check` and fails when the file is out of
date; `check` starts with it. No client type is written by hand for something
the spec states, but for the kit's `Problem`. `openapi-typescript` asks for
TypeScript 5, so the workspace file holds
`overrides: { 'openapi-typescript>typescript:peer': '>=5' }`.

### The kit as a dependency

`"@simplegoapp/kit": "github:aghchan/simplegoapp#<commit>&path:/kit"`, with the
40-character commit whose first 12 characters end the framework's
pseudo-version in the app's go.mod; `checkApp` fails when the two differ. pnpm
installs that directory of that commit and records its hash in the lockfile,
and the app's Metro and jest compile the kit's source. Once a release tag
exists, the same tag stands in both files. No kit file is copied into an app.

### Developing

With `local.yml` and the server on `:8080`:

1. Web: `auth.resource` is `http://localhost:8081`; `pnpm --dir client start`,
   then `http://localhost:8081` in Chrome or Firefox. `withKit` passes the
   reserved paths to the server, so the browser sees one origin, as in
   production. Sign-in uses WorkOS staging, with that origin's callback among
   its redirects, or the fake:
   `go run github.com/aghchan/simplegoapp/pkg/auth/authtest/fakeworkos` with
   `auth.workos_base_url: http://localhost:9100`.
2. Phone, on the same network:
   `EXPO_PUBLIC_API_URL=http://<this computer's address>:8081 pnpm --dir client start`,
   the QR code opened in Expo Go, and the fake with both keys on that address.
   Google sign-in on the phone needs an https server, so it is tried against a
   deploy, by setting the variable to its origin. This step has not been run
   on a device.

Expo Go on an iPhone refuses a development project unless it and the Expo
command line are signed in to the same Expo account.

The proxy passes the reserved paths alone. A server-rendered page (`app.Page`)
is not one of them, so in development it is opened on the server's own port,
`http://localhost:8080/<its path>`.

### Browser tests

An app's Playwright flows start from the kit's harness,
[kit/e2e.js](../kit/e2e.js) (`@simplegoapp/kit/e2e`);
[kit/fixture/playwright.config.ts](../kit/fixture/playwright.config.ts) and
[kit/fixture/e2e/](../kit/fixture/e2e/) show its use.

- `e2eConfig({ root, server, port })` returns the configuration. `root`,
  required, is the absolute path of the directory that holds the app's go.mod
  and config.yml; `server` is the command that starts the app's built server;
  `port` defaults to 8080. It starts the fake WorkOS on `:9100` with the client
  id `client_test`, then the server, both in `root`, and waits up to 60 s for
  `/health`. The files are `*.e2e.ts`, run by one worker at two sizes,
  320 × 640 and 1280 × 800.
- `test` is Playwright's, and fails every test on a content security policy
  violation, an uncaught page error, an app file answered `400` or above, or a
  first load over 1,875,000 bytes, uncompressed.
- `signIn(page, { id, email })` sets the fake's user and signs in through the
  real screens.
- `E2E_CHROMIUM`, when set and not empty, is the Chromium the tests launch,
  for a machine whose browser belongs to another Playwright. CI leaves it
  unset and installs its own.

### Signing out

"Sign out" needs the server's answer: the session is ended there, so with no
network, or with no answer, nobody has been signed out. On a phone, a sign-out
whose answer was lost says "Couldn't sign out. Try again.", and Account then
offers "Remove saved data", which needs no network.

Signing out of the app does not sign the browser out of Google. On a shared
browser, and in a phone's sign-in sheet, which shares the browser's session,
the next "Continue with Google" may pick the same account without asking.
