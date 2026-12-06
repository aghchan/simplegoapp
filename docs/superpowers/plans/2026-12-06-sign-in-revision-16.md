# Sign-in, connector design revision 16 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Bring PR #26 (sign-in) to revision 16 of the connector design. That means the ordered sign-in config checks with the absolute-URL rule, `auth.Service.PublicPaths()`, and the Public-path dispatch, which answers `/health` and the metadata paths so that no app route can.

**Architecture:** In `pkg/auth`, `readConfig` gains one unexported absolute-URL predicate and runs the eight checks in the design's order. It also builds the public-path list. `PublicPaths()` returns a copy of that list, and `Middleware()` builds its public set from `PublicPaths()`. In `app/router.go`, `mount` stops adding metadata routes to the router. It returns a plain `http.Handler`, the dispatch, which looks up `r.URL.Path` in a map built from `PublicPaths()` and passes every other request to the router. `NewApp` stores the result in `App.inner`, and `Handler()` chains it. `methodNotAllowed` and `health` become package functions that `newRouter` and the dispatch share.

**Tech Stack:** Go 1.25 (`go 1.25.0` in go.mod), gorilla/mux v1.8.1, `net/url`, `net/http/httptest`. No module changes.

**Spec:** `docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md` §2 at revision 16, merged in a1971d0

This plan continues the §2 plan at a3ae2b3 (`git show a3ae2b3:docs/superpowers/plans/2026-12-03-sign-in.md`). That plan's Tasks 1-7 are done in this PR's earlier commits. This plan covers only what changed between revision 7, which the PR was built from (d073c59), and revision 16. The binding text is in these parts of the design:
- API contract: "Go surface", **`PublicPaths()`**, **`mount`**, **Public-path dispatch**, and "Routes" ("Percent-encoding").
- Infrastructure and dependencies: "Absolute URL" and "Sign-in config checks".
- Fit with existing features: the `app.NewApp`, `App.Run` chain, `router.go` and `auth.Service` rows.
- Decisions: the dispatch and URL-rule entries.
- Delivery: §2.
- How we'll know it works: A11, A13, A16 and A17.

The PR already meets A1–A10, A12, A14, A15, K1–K10, G1, L1 and C1 as revision 16 states them. Task 4 re-runs those tests.

## Global Constraints

- **Branch:** `claude/sleepy-babbage-yagb39-sign-in` at e893db9 (origin/main a1971d0 merged into 64427ab). Line citations below are at e893db9.
- **Files you must not change:**
  - The design file.
  - Any line of a test file that exists on `origin/main` (C1). This PR's own test files, which are new against main, may change.
  - `go.mod` and `go.sum`.
- **Commit form:** every commit ends with the two trailer lines:
  ```
  git commit -F - <<'EOF'
  <subject>

  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
  EOF
  ```
- **Out of scope (§3):**
  - `pkg/mcp`, `app.MCP`, `mcpRoute`, `takeMCP` and `mountConnector`.
  - `apierror.TooLarge`, the named `injectFields` panic, go-sdk and `app/tool/CLAUDE.md`.
  - Tests M1–M16, R1, L2, B1 and A18.

  `mount(router *mux.Router, signIn auth.Service) http.Handler` is final. §3 calls `mountConnector` before it and does not change it.
- **What does not come back:**
  - No startup panic, router walk or startup log line for an app route on a public path, and no exported public-path predicate (Decisions).
  - The route-clash panic `rejectPublicPathClashes`, removed in 8e6fb10, does not return.
- **Production** means `os.Getenv("ENV") == "PRODUCTION"`.
- **Absolute URL** (spec, verbatim in substance). A value is absolute when all of these hold:
  - `url.Parse` succeeds;
  - the value as written starts with `http://` or `https://`, in lower case;
  - `Hostname()` is not empty;
  - `Port()` is empty, or a decimal number from 1 to 65535;
  - `User` is nil;
  - the value contains no `?` and no `#`.
- **Sign-in config checks**, in this order. The first failure is the panic:
  1. `auth_provider` empty: `auth: auth_provider must be set (workos)`. Unknown: `auth: unknown auth_provider "<value>" (want workos)`.
  2. `auth_issuer` empty: `auth: auth_issuer must be set`.
  3. `auth_issuer` not absolute: `auth: auth_issuer must be an absolute URL`.
  4. `auth_issuer` ends with `/`: `auth: auth_issuer must not end in /`.
  5. `auth_resource` empty: `auth: auth_resource must be set`.
  6. `auth_resource` not absolute: `auth: auth_resource must be an absolute URL`.
  7. `auth_jwks_url` set and not absolute: `auth: auth_jwks_url must be an absolute URL`. Unset (absent, non-string or `""`, as the PR treats it today), it defaults to `<auth_issuer>/oauth2/jwks`.
  8. In production, for `auth_issuer`, `auth_resource` and `auth_jwks_url` in that order, a value without the `https://` prefix: `auth: in production <key> must start with https://`.
- **`PublicPaths()`** returns `/health` followed by `MetadataPaths()`, as a fresh copy on every call. The list is built once, from the checked `auth_resource`, and holds two or three paths. A request is on a public path when its `r.URL.Path` equals an entry exactly. The middleware and the dispatch each make that test themselves.
- **Public-path dispatch** (sign-in registered). It looks up `r.URL.Path` in a map:
  - Not found: the router serves the request.
  - Found, method `GET`: the framework handler answers.
  - Found, any other method (`HEAD` and a non-preflight `OPTIONS` included): `methodNotAllowed` answers.

  The dispatch never cleans a path, never parses a template, and never consults any app route or app-set handler.
- **`methodNotAllowed(w, r)`** is `apierror.Write(w, r, apierror.MethodNotAllowed())` and sets no `Allow` header.
- **`health(w, r)`** writes nothing, so the answer is `200` with an empty body.
- **`newRouter`** keeps its not-found handler inline and still appends `/health` last.
- **Metadata document:** `200`, `Content-Type: application/json`, body `{"resource":"<auth_resource>","authorization_servers":["<auth_issuer>"],"bearer_methods_supported":["header"]}`. `mount` marshals it once and keeps its `marshaling resource metadata: <err>` panic.
- **Startup panic** for a public path with no handler: `public path <path> has no framework handler`.
- **Names:** test names start with the spec ID (`TestA11…`, `TestA13…`, `TestA16…`, `TestA17…`) so that `-v` output names them. Receivers are named `this` (staticcheck.conf disables ST1006).
- **CI** (.github/workflows/ci.yml):
  - job `verify`: `go build ./...`, `go vet ./...`, `test -z "$(gofmt -l $(git ls-files '*.go'))"`, `go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...`, `make check-api`, `go test ./... -count=1 -race`;
  - job `plugin`: `npx -y @anthropic-ai/claude-code@2.1.311 plugin validate . --strict` and the same command for `plugins/standard`.

  `.basetobase/ci/local.yml` needs no change, because no config key changes in `config.yml`.

## Review Focus

These five inputs are implied by the spec but no A/K test names them, so a reviewer should check each one:

1. **A query string on a metadata path,** through `Handler()`, e.g. `GET /.well-known/oauth-protected-resource/v1/mcp?x=1`. It must get `200` and the document, because "The query string is ignored" (Security) and the dispatch keys on `r.URL.Path`. Test: Task 3, `TestA11DispatchEdgeRequests`.
2. **A stale or junk token on a public path,** through `Handler()`: `Authorization: Bearer junk` on `GET /health` and on `GET /.well-known/oauth-protected-resource`. Both must get `200`, so that a client re-reading discovery with an expired token cannot loop on `401`. Test: Task 3, `TestA11DispatchEdgeRequests`.
3. **A CORS preflight to a metadata path** with sign-in: `OPTIONS` with `Origin` and `Access-Control-Request-Method: GET`. It must get `204` from `CORS`. The dispatch's `405` is only for an `OPTIONS` that is not a preflight. Test: Task 3, `TestA11DispatchEdgeRequests`.
4. **Local development values outside production:** `auth_resource` of `http://localhost:8080/mcp` or `https://[::1]:8443/v1/mcp`, and `auth_issuer` of `http://127.0.0.1:8080`. All must start, and `<M>` must keep the port and the IPv6 brackets. Test: Task 1, `TestA13LoopbackDevelopment`.
5. **Port bounds:** port `65535` starts, and ports `65536` and `0` panic with that key's absolute-URL message, for each of `auth_issuer`, `auth_resource` and `auth_jwks_url`. Test: Task 1, `TestA13PortBounds`.

---

### Task 1: `pkg/auth` — the absolute-URL rule and the ordered config checks (A13, A17)

**Files:**
- Modify: `pkg/auth/config.go:20-63` (`readConfig`). Add `isAbsoluteURL` after it.
- Test: `pkg/auth/config_test.go` (new functions only).
- Docs: `pkg/auth/CLAUDE.md:30-37` (config table and the production paragraph) and `docs/BEST_PRACTICES.md:276-280` (the sign-in config-keys sentence).

**Interfaces:**
- Produces: `func isAbsoluteURL(value string) bool` (unexported). `readConfig` panics in the order given in Global Constraints.

- [ ] **Step 1: Commit this plan file alone.** Rules.md allows one plan per code PR, and the §2 plan was dropped from this PR in 64427ab.

  `git add docs/superpowers/plans/2026-12-06-sign-in-revision-16.md`, then commit with subject `plan: sign-in revision 16 (connector design §2)`.

- [ ] **Step 2: Write the failing tests** in `pkg/auth/config_test.go`.

  First add a helper: `startPanic(t *testing.T, env string, change map[string]interface{}) interface{}`. It runs `t.Setenv("ENV", env)`, builds `baseConfig()` with `change` applied, and returns `panicMessage(t, func() { NewService(cfg, logger.NewService()) })`. A nil result means the service started.

  `TestA13AbsoluteURLRule` (ENV `""`):
  - Each of these `auth_resource` values gives `auth: auth_resource must be an absolute URL`: `a.example`, `https://`, `localhost:8080`, `a.example:8443`, `http://[::1`, `a.example/`, `https://:8080`, `https://a.example:99999`, `https://a.example?x=1`, `https://a.example#f`, `https://u:p@a.example`.
  - Each of these `auth_jwks_url` values gives `auth: auth_jwks_url must be an absolute URL`: `jwks.example/keys`, `localhost:8080/jwks`, `https://:8080`, `https://a.example:99999`, `https://a.example?x=1`, `https://a.example#f`, `https://u@a.example`.

  `TestA13CheckOrder` (ENV `PRODUCTION`):
  - `auth_resource` `http://a`: `auth: in production auth_resource must start with https://`.
  - `auth_jwks_url` `http://auth.example/oauth2/jwks`: `auth: in production auth_jwks_url must start with https://`.
  - `auth_resource` `a.example`: `auth: auth_resource must be an absolute URL`.

  `TestA13Controls` (ENV `""`): each of these gives nil:
  - `auth_resource` `https://a.example:8443`;
  - `auth_jwks_url` `https://auth.example/keys`;
  - `auth_jwks_url` `https://a.example:8443`.

  `TestA17IssuerChecks`, one subtest per `auth_issuer` value:
  - ENV `""`: each of `auth.example`, `https://`, `localhost:8080`, `auth.example:8443`, `http://[::1`, `auth.example/`, `HTTPS://auth.example`, `https://:8080`, `https://auth.example:99999`, `https://auth.example?x=1`, `https://auth.example#f`, `https://u:p@auth.example` gives `auth: auth_issuer must be an absolute URL`.
  - ENV `""`: `https://auth.example/` gives `auth: auth_issuer must not end in /`.
  - ENV `PRODUCTION`: `http://auth.example` gives `auth: in production auth_issuer must start with https://`.
  - ENV `""`, the controls: `https://auth.example` and `https://auth.example:8443` give nil.

  `TestA13PortBounds` (ENV `""`), for each key with its template:
  - `auth_issuer`: `https://auth.example:%s`
  - `auth_resource`: `https://a.example:%s`
  - `auth_jwks_url`: `https://auth.example:%s/keys`

  Port `65535` gives nil. Ports `65536` and `0` give `auth: <key> must be an absolute URL`.

  `TestA13LoopbackDevelopment` (ENV `""`): each of these starts, and `readConfig(cfg).metadataURL` is exact:
  - `auth_resource` `http://localhost:8080/mcp`: `http://localhost:8080/.well-known/oauth-protected-resource/mcp`.
  - `auth_resource` `https://[::1]:8443/v1/mcp`: `https://[::1]:8443/.well-known/oauth-protected-resource/v1/mcp`.
  - `auth_issuer` `http://127.0.0.1:8080` also starts.

- [ ] **Step 3: Run the tests and confirm they fail.**

  Run: `go test ./pkg/auth -run 'TestA1[37]' -count=1`

  Expected: FAIL. For example, `auth_issuer` `auth.example` gives `panic = <nil>, want "auth: auth_issuer must be an absolute URL"`, and `auth_resource` `https://:8080` gives `<nil>`. `TestA13ConfigPanics` still passes.

- [ ] **Step 4: Implement `isAbsoluteURL(value string) bool`** in `pkg/auth/config.go`, as the rule in Global Constraints states it. `url.Parse` already rejects a port that is not all digits, so the range check is `strconv.Atoi` followed by 1 ≤ n ≤ 65535.

  Then reorder `readConfig` into checks 1–8:
  - check 3 goes between the empty-issuer and trailing-slash checks;
  - check 6 replaces the `Scheme`/`Host` test at `:44-47`;
  - check 7 runs before the default is applied.

  Keep the `url.Parse(resource)` result for building the metadata paths and URL (`:65-70`, unchanged). It cannot fail after check 6.

- [ ] **Step 5: Run the tests and confirm they pass.**

  Run: `go test ./pkg/auth/... -count=1 -race`

  Expected: PASS, with every earlier A, K and config test unchanged.

- [ ] **Step 6: Update the docs.**
  - `pkg/auth/CLAUDE.md`:
    - In the config table, `auth_issuer` becomes "an absolute URL, no trailing `/`", `auth_resource` stays an absolute URL, and `auth_jwks_url` becomes "when set, an absolute URL".
    - Replace the production paragraph with the absolute-URL rule, plus a line saying that construction runs checks 1–8 in order and that the first failure is the panic. Give the three absolute-URL messages and the production message.
  - `docs/BEST_PRACTICES.md:279-280`: `auth_issuer`, `auth_resource` and a set `auth_jwks_url` must be absolute URLs, meaning a lower-case `http://` or `https://`, a host, a port from 1 to 65535 if any, and no userinfo, `?` or `#`. In production they must also start with `https://`. Otherwise startup panics.

- [ ] **Step 7: Commit.**

  `git add pkg/auth/config.go pkg/auth/config_test.go pkg/auth/CLAUDE.md docs/BEST_PRACTICES.md`, then commit with subject `auth: absolute-URL rule and the ordered sign-in config checks`.

### Task 2: `pkg/auth` — `PublicPaths()` and the middleware built on it (A11, the copy)

**Files:**
- Modify:
  - `pkg/auth/config.go:12-18`: `settings` gains `publicPaths []string`.
  - `pkg/auth/config.go:65-78`: set it to `append([]string{"/health"}, paths...)`.
  - `pkg/auth/service.go:33-42`: the interface gains `PublicPaths() []string`, last.
  - `pkg/auth/service.go`: add the method after `MetadataPaths` (`:78-80`).
  - `pkg/auth/middleware.go:23-27`: build `public` from `this.PublicPaths()`.
- Test:
  - `pkg/auth/config_test.go`: new function.
  - `app/signin_test.go`: new helper and new function. `buildAppWithRoutes` delegates to the helper.
- Docs: `pkg/auth/CLAUDE.md:47-52` (Contracts).

**Interfaces:**
- Produces:
  - `auth.Service.PublicPaths() []string`, which returns `append([]string(nil), this.publicPaths...)`.
  - `buildAppWithServices(t *testing.T, iss *authtest.Issuer, resource string, routes []interface{}, services ...interface{}) (nethttp.Handler, *recordingLogger)` in `app/signin_test.go`. It does what `buildAppWithRoutes` does today (`:102-123`). Its service list is the fake-postgres constructor followed by `services`. `buildAppWithRoutes(t, iss, resource, signIn, routes)` becomes `buildAppWithServices(t, iss, resource, routes)`, with `auth.NewService` appended when `signIn` is true.

- [ ] **Step 1: Write the failing tests.**

  `pkg/auth/config_test.go`, `TestA11PublicPathsList`: `NewService(cfg, logger.NewService()).PublicPaths()` gives exactly these lists:
  - `https://a.example`: `["/health", "/.well-known/oauth-protected-resource"]`
  - `https://a.example/`: the same.
  - `https://a.example:8443/v1/mcp`: `["/health", "/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/v1/mcp"]`

  `app/signin_test.go`, `TestA11PublicPathsCopy`, with resource `https://a.example/v1/mcp`, `iss := authtest.NewIssuer(t)` and `svc := auth.NewService(iss.Config(resource), logger.NewService())`:
  1. `p := svc.PublicPaths()`. Set `p[0] = "/x"`, then `p = append(p, "/y")`.
  2. `svc.PublicPaths()` deep-equals `["/health", wellKnown, wellKnown + "/v1/mcp"]`.
  3. Wrap a handler that writes `200` in `svc.Middleware()`. With no token, `GET /health` gives `200` and `GET /x` gives `401`.
  4. Build `h, _ := buildAppWithServices(t, iss, resource, []interface{}{"/pair", &pairController{}}, func() auth.Service { return svc })`. With no token, `GET /health` gives `200`, and `GET /x` and `GET /y` give `401`.

- [ ] **Step 2: Run the tests and confirm they fail.**

  Run: `go test ./pkg/auth ./app -run 'TestA11PublicPaths(List|Copy)' -count=1`

  Expected: build failure, `PublicPaths undefined (type … has no field or method PublicPaths)`.

- [ ] **Step 3: Implement** the setting, the interface method, the `service` method and the middleware change listed under Files. Doc comments:
  - on the interface method: "the paths sign-in leaves public: `/health`, then `MetadataPaths()`; a fresh copy";
  - on `Middleware`: it "leaves exactly `PublicPaths()` public".

- [ ] **Step 4: Run the tests and confirm they pass.**

  Run: `go test ./pkg/auth/... ./app -count=1 -race`

  Expected: PASS.

- [ ] **Step 5: Update the docs.** In `pkg/auth/CLAUDE.md` Contracts, the public paths are `PublicPaths()`, a fresh copy on every call. `Middleware()` and the app's public-path dispatch each match `r.URL.Path` against it exactly.

- [ ] **Step 6: Commit.**

  `git add pkg/auth/config.go pkg/auth/service.go pkg/auth/middleware.go pkg/auth/config_test.go pkg/auth/CLAUDE.md app/signin_test.go`, then commit with subject `auth: PublicPaths, the one public-path list`.

### Task 3: `app` — `mount` returns the Public-path dispatch (A11, A16)

**Files:**
- Modify `app/router.go`:
  - `:41-42`: `HealthController.GET` calls `health(w, req)`.
  - `:90-92`: becomes `router.MethodNotAllowedHandler = nethttp.HandlerFunc(methodNotAllowed)`.
  - `:156-173`: `mount` is replaced.
  - Add `methodNotAllowed`, `health` and `publicPathDispatch`.
- Modify `app/app.go`:
  - `:30`: `router *mux.Router` becomes `inner http.Handler`. Drop the gorilla/mux import.
  - `:76-86`: `inner: mount(router, signIn)`.
  - `:107`: `this.inner`. Update the `Handler` doc comment to match.
- Create: `app/dispatch_test.go`.
- Test: `app/signin_test.go` (new functions).
- Docs: `app/CLAUDE.md:5-9` and `:33-34`, and `docs/BEST_PRACTICES.md:294-297`.

**Interfaces:**
- Consumes:
  - `auth.Service.PublicPaths()`, `MetadataPaths()` and `ResourceMetadata()`.
  - `buildAppWithServices`, `buildAppWithRoutes`, `newSignInApp`, `do`, `bearer`, `validToken`, `problemCode`, `expectStatus` and `wellKnown`, from Task 2 and from `app/signin_test.go`.
- Produces:
  - `func methodNotAllowed(w nethttp.ResponseWriter, r *nethttp.Request)`
  - `func health(w nethttp.ResponseWriter, r *nethttp.Request)`
  - `type publicPathDispatch struct { handlers map[string]nethttp.HandlerFunc; router *mux.Router }` with `func (this publicPathDispatch) ServeHTTP(w nethttp.ResponseWriter, r *nethttp.Request)`
  - `func mount(router *mux.Router, signIn auth.Service) nethttp.Handler`
  - `App.inner http.Handler`

- [ ] **Step 1: Write the A11 tests** in `app/signin_test.go`.

  `TestA11MetadataPathsExact`: one `newSignInApp(t, resource, true)` per row. Each listed `GET` gets `200`, `Content-Type: application/json` and the document for that resource. The `<M>` check reads the `WWW-Authenticate` header of `GET /pair` with no token.

  | `auth_resource` | `200` and the document | `401` | `<M>` ends |
  |---|---|---|---|
  | `https://a.example/v1//mcp` | `wellKnown+"/v1//mcp"` | `wellKnown+"/v1/mcp"` | (not checked) |
  | `https://a.example/v1/{x` | `wellKnown+"/v1/{x"` | (none) | (not checked) |
  | `https://a.example/v1/a%20b` | `wellKnown+"/v1/a%20b"` | (none) | `/v1/a%20b` |
  | `https://a.example/v1/a%2Fb` | `wellKnown+"/v1/a%2Fb"` and `wellKnown+"/v1/a/b"` | (none) | `/v1/a%2Fb` |

  `TestA11DispatchEdgeRequests` (Review Focus 1-3), resource `https://a.example/v1/mcp`:
  - `GET wellKnown+"/v1/mcp?x=1"`: `200` and the document.
  - With `Authorization: Bearer junk`: `GET /health` gives `200` with an empty body, and `GET wellKnown` gives `200` with the document.
  - `OPTIONS wellKnown` with `Origin: https://client.example` and `Access-Control-Request-Method: GET` gives `204`.

- [ ] **Step 2: Write the A16 tests** in `app/dispatch_test.go`, with `const a16Resource = "https://a.example/v1/mcp"`.

  Helpers:
  - `var appHits atomic.Int32` counts calls to app handlers. Controllers cannot hold a counter, because `injectFields` fills every field. Each test or row resets it with `Store(0)`.
  - `hit(w, r)` adds 1 and writes `200`. `hit418(w, r)` adds 1 and writes `418`.
  - Value-receiver path-pair controllers with no fields, each method calling `hit`: `postHitController` (POST), `getHitController` (GET) and `socketHitController` (SOCKET).
  - `specMount(mount func(router *Router)) interface{}` returns `Spec(&specCtrl{}, mount)`.
  - `metadataDocument(iss *authtest.Issuer, resource string) string` returns the expected body.
  - `want405(t, w, what)` checks for `405`, `Content-Type: application/problem+json`, `problemCode == "method_not_allowed"` and an empty `Allow` header.

  `TestA16PublicPathsNeverReachApp` has one subtest per row of the table below. Each row has a fresh `iss` and a `routes func() []interface{}`.

  With sign-in, `buildAppWithRoutes(t, iss, a16Resource, true, routes())` must start. Then, once with no token and once with `bearer(validToken(iss, a16Resource, nil))`, every public request carries the row's condition and must get these answers:
  - `GET /health`: `200` with an empty body.
  - `GET wellKnown` and `GET wellKnown+"/v1/mcp"`: `200`, `application/json` and the document.
  - `POST` on all three public paths, `HEAD /health`, and `OPTIONS /health` with no `Origin` and no `Access-Control-Request-Method`: `want405`.

  After those requests, `appHits.Load() == 0`.

  Then the control request runs, in the sign-in app, or, where the table says "no sign-in", in `buildAppWithRoutes(..., false, routes())`. Afterwards `appHits.Load() == 1` and the status is the one in the table.

  | Row | `routes()` (path pair, or the `specMount` body on `r`) | Public requests carry | Control request | Control app | Status |
  |---|---|---|---|---|---|
  | `slug POST` | `"/{slug}", &postHitController{}` | (nothing) | `POST /other`, token | sign-in | 200 |
  | `slug SOCKET` | `"/{slug}", &socketHitController{}` | (nothing) | `POST /other`, token | sign-in | 200 |
  | `two segments` | `"/{a}/{b}", &getHitController{}` | (nothing) | `GET /x/y`, token | sign-in | 200 |
  | `health pair` | `"/health", &getHitController{}` | (nothing) | `GET /health` | no sign-in | 200 |
  | `prefix` | `r.PathPrefix("/").HandlerFunc(hit)` | (nothing) | `GET /other`, token | sign-in | 200 |
  | `prefix subrouter` | `r.PathPrefix("/").Subrouter().HandleFunc("/{slug}", hit)` | (nothing) | `GET /other`, token | sign-in | 200 |
  | `well-known rest` | `r.HandleFunc(wellKnown+"/{rest:.*}", hit)` | (nothing) | `GET wellKnown+"/other"`, token | sign-in | 200 |
  | `health host` | `r.HandleFunc("/health", hit).Host("a.example")` | target prefix `http://a.example` | `GET http://a.example/health` | no sign-in | 200 |
  | `health query` | `r.HandleFunc("/health", hit).Queries("x", "1")` | `?x=1` appended | `GET /health?x=1` | no sign-in | 200 |
  | `health header` | `r.HandleFunc("/health", hit).Headers("X-A", "1")` | header `X-A: 1` | `GET /health`, `X-A: 1` | no sign-in | 200 |
  | `host subrouter` | `r.Host("a.example").Subrouter().HandleFunc("/{slug}", hit)` | target prefix `http://a.example` | `GET http://a.example/x`, token | sign-in | 200 |
  | `matcher func` | `r.MatcherFunc(func(*nethttp.Request, *mux.RouteMatch) bool { return true }).HandlerFunc(hit)` | (nothing) | `GET /other`, token | sign-in | 200 |
  | `418 handler` | `r.MethodNotAllowedHandler = nethttp.HandlerFunc(hit418)` | (nothing) | `POST /health` | no sign-in | 418 |
  | `head options` | `r.HandleFunc("/health", hit).Methods("HEAD", "OPTIONS")` | (nothing) | `HEAD /health` | no sign-in | 200 |

  `TestA16EncodedPaths` uses two sign-in apps: the `slug POST` routes, and `specMount(r.UseEncodedPath(); r.HandleFunc("/{slug}", hit).Methods("POST"))`. In each app, with no token:
  - `GET /%68ealth`: `200` with an empty body.
  - `POST /%68ealth`: `want405`.
  - `GET /.well-known/oauth-protected-resource%2F`: `401`, code `unauthorized`.

  Afterwards `appHits == 0`. Then, in the second app, `POST /other` with a token gives `appHits == 1`.

  `TestA16DispatchIsExact` uses a sign-in app with a token and routes `"/healthz", &getHitController{}`, `"/health/{x}", &getHitController{}` and `specMount(r.HandleFunc("/.well-known/other", hit))`. `GET /healthz`, `GET /health/a` and `GET /.well-known/other` each give `200`, and afterwards `appHits == 3`.

  `TestA16RepoRouteShapes` uses this repo's route shapes (main.go:46-54) in a sign-in app:
  - `specMount` registering `/v1/orders` GET and POST, and `/v1/orders/{orderId}` GET, all served by `hit`;
  - `"/hello", &getHitController{}`;
  - `"/v1/socket", &socketHitController{}`.

  `GET /v1/orders`, `GET /hello`, `GET /nope` and `DELETE /hello` each give `401` with no token. With a token they give `200`, `200`, `404` (code `not_found`) and `405` (code `method_not_allowed`).

  `TestA16WithoutSignIn` uses the `slug POST` routes with no `auth.Service`. `POST /health` gives `200` and `appHits == 1`. `GET /health` gives `200` (C1).

  `TestA16UnhandledPublicPathPanics` defines `type extraPathService struct{ auth.Service }`, whose `PublicPaths()` appends `/extra` to the embedded result. It builds the app with `buildAppWithServices(t, iss, a16Resource, nil, func(config map[string]interface{}, log logger.Logger) auth.Service { return extraPathService{auth.NewService(config, log)} })`. That call panics with exactly `public path /extra has no framework handler`.

- [ ] **Step 3: Run the tests and confirm they fail.**

  Run: `go test ./app -run 'TestA1[16]' -count=1`

  Expected: FAIL. The failures include the following, which were checked against e893db9:
  - `.../v1//mcp` gives `301`, not `200`.
  - `.../v1/{x` gives `404`.
  - In the `slug POST` row, `POST /health` gives `200` and `appHits` is 1.
  - `TestA16EncodedPaths` gets `200` for `POST /%68ealth`.
  - `TestA16UnhandledPublicPathPanics` gets no panic.

  `TestA11DispatchEdgeRequests`, `TestA16DispatchIsExact`, `TestA16RepoRouteShapes` and `TestA16WithoutSignIn` already pass. They guard behaviour that must not change.

- [ ] **Step 4: Implement `router.go`**, using the signatures under Interfaces and the rules in Global Constraints:
  - `mount` with a nil `signIn` returns `router`.
  - Otherwise `mount` marshals the document. It builds a set from `signIn.MetadataPaths()`, then iterates `signIn.PublicPaths()`:
    - `/health` maps to `health`;
    - a path in the metadata set maps to a handler that sets `Content-Type: application/json` and writes the body;
    - any other path panics with `public path <path> has no framework handler`.
  - `mount` then returns `publicPathDispatch{handlers, router}` and adds nothing to `router`.

- [ ] **Step 5: Implement `app.go`** with the `App.inner` changes listed under Files.

- [ ] **Step 6: Run the tests and confirm they pass.**

  Run: `go test ./app . -count=1 -race`

  Expected: PASS, including `router_test.go`, unchanged, and every A11/A12/A14/A15/C1/L1 test from the PR.

- [ ] **Step 7: Update the docs.**
  - `app/CLAUDE.md` Expected flow: "… → `mount` returns the router, or, with `auth.NewService` registered, the public-path dispatch that answers `/health` and the metadata paths itself → `Handler()` wraps that (`App.inner`) in the middleware chain, and `Run()` serves it."
  - `app/CLAUDE.md` Router rules, a new bullet: "While sign-in is registered, an app route on `/health` or a metadata path is never reached. The dispatch answers `GET` there with the framework's handler, and any other method with the `405` problem. Nothing at startup reports such a route."
  - `docs/BEST_PRACTICES.md`, in the sign-in subsection after `:297`: one sentence saying that an app route on `/health` or a metadata path is never reached while sign-in is registered (see `app/CLAUDE.md`).

- [ ] **Step 8: Commit.**

  `git add app/router.go app/app.go app/dispatch_test.go app/signin_test.go app/CLAUDE.md docs/BEST_PRACTICES.md`, then commit with subject `app: mount returns the public-path dispatch`.

### Task 4: Verification — the CI list, C1 and the §2 tests by name

**Files:** none, unless a check needs a fix.

- [ ] **Step 1: Run the CI list.**

  Run each command in Global Constraints "CI", from the repo root. Expected: each one exits 0, and `gofmt -l` prints nothing. The `plugin` job validates files this plan does not touch. If `npx` cannot reach its registry, record that job as not run, with the reason.

- [ ] **Step 2: Run the C1 check.**

  C1 says "The existing tests pass unchanged".
  - `git diff "$(git merge-base HEAD origin/main)" -- '*_test.go' | grep -E '^-([^-]|$)'` prints nothing. That shows no line of a test file on main was changed or removed.
  - Step 1's `go test ./... -count=1 -race` passed.
  - `go test ./app -run '^TestC1' -count=1 -v` shows `--- PASS: TestC1AppWithoutSignInUnchanged`.

- [ ] **Step 3: Run the §2 tests by name.**

  ```bash
  OUT="$(mktemp)"
  go test ./pkg/http/... ./pkg/auth/... ./app -count=1 -race -v 2>&1 | tee "$OUT" | grep -E '^(ok|FAIL)'
  for id in A1 A2 A3 A4 A5 A6 A7 A8 A9 A10 A11 A12 A13 A14 A15 A16 A17 K1 K2 K3 K4 K5 K6 K7 K8 K9 K10 G1 L1 C1; do
    grep -qE -- "--- PASS: Test${id}[A-Z]" "$OUT" || echo "missing $id"
  done
  grep -c -- '--- FAIL' "$OUT"
  ```

  Expected:
  - five `ok` lines: `pkg/http`, `pkg/http/apierror`, `pkg/auth`, `pkg/auth/authtest` and `app`;
  - no `missing` line;
  - a FAIL count of `0`.

  Keep `$OUT` for the PR description. It holds the named PASS lines, A2's logged `401` (`TestA2NoHeader`) and A11's logged document (`TestA11PublicPaths`).

- [ ] **Step 4: Commit any fix** that Steps 1-3 needed, with subject `sign-in: CI fixes for revision 16`. If nothing needed fixing, this task makes no commit.
