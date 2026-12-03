# Deploy Readiness Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An app built on simplegoapp takes its listen address and secrets from environment variables, and in production reaches Postgres only over TLS with a real user and password; this repo's committed secrets leave `config.yml`.

**Architecture:** `app.ListenAddr` reads `HOST`/`PORT`. Config flattening in `app` lets a set `env:` variable win over YAML. `pkg/postgres` builds its DSN in an unexported `dsn` (sslmode, production rules, escaped credentials) and opens through an unexported `open` variable, so a failed connection's logged error can be redacted and tested without a database.

**Tech Stack:** Go 1.25, gorm + gorm.io/driver/postgres, `net/url`, `go/ast` (tests only).

**Spec:** `docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md` §1 (Delivery: "§1 Deploy readiness", tagged v0.4.0). Tests D1–D5 are its "How we'll know it works → Deploy readiness"; the "Changed" rows for `app.NewApp` config flattening, `pkg/postgres connect`, `main.go` and `config.yml` are the behaviour.

## Global Constraints

- Branch `claude/sleepy-babbage-yagb39`; the PR description carries `Design: docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md §1`. Never edit the design file in this PR.
- CI must pass: `go build ./...`, `go vet ./...`, `gofmt -l` empty, `go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...`, `make check-api`, `go test ./... -count=1 -race`.
- No new module dependency.
- Production means `os.Getenv("ENV") == "PRODUCTION"`, exactly as `app/app.go:45`.
- Exact messages (copied from the spec):
  - `PORT must be a port number from 1 to 65535, got "<value>"`
  - `config: <Section>.<Field> has an env tag but is not a string` (Go field names, e.g. `Twilio.Count`)
  - `postgres: postgres_sslmode must be one of disable, allow, prefer, require, verify-ca, verify-full`
  - `postgres: in production postgres_sslmode must be require, verify-ca or verify-full`
  - `postgres: in production postgres_user must be set` and `postgres: in production postgres_password must be set`
- Redaction placeholder is `xxxxx`.
- `NewApp`'s signature is unchanged; its logger stays `logger.NewService()` (the `newLogger` variable is §2's).
- A test that lets the code `os.Setenv` a tagged variable first calls `t.Setenv(<name>, "")` for it, so the export is undone after the test.

## Review Focus

- `PORT=+80`: `strconv.Atoi` accepts a sign, so the digits-only rule must reject it; `PORT=080` gives 80. (Task 1)
- `HOST` set with `PORT` unset, and the reverse: each falls back on its own. (Task 1)
- `postgres_sslmode` in another case (`REQUIRE`) is refused with the must-be-one-of message, never handed to libpq. (Task 3)
- An env-only deploy: a tagged field whose YAML value is empty while its variable is set ends up with the variable's value in struct and map. (Task 2)
- A one-character password (`x`) that also occurs in `xxxxx`: redaction runs in one pass, so `x failed` logs as `xxxxx failed`, not a longer run. (Task 4)

---

### Task 1: `app.ListenAddr`

**Files:**
- Create: `app/listen.go`, `app/listen_test.go`
- Modify: `app/CLAUDE.md` (Expected flow: main.go gets host and port from `app.ListenAddr`, which reads `HOST` and `PORT`)

**Interfaces:**
- Produces: `func ListenAddr(defaultHost string, defaultPort int) (string, int)` in package `app`.

- [ ] **Step 1: Write the failing tests** (`TestListenAddr`, table-driven, `t.Setenv` per case)

| HOST | PORT | want |
|---|---|---|
| unset | unset | `localhost`, `8080` |
| `0.0.0.0` | `9000` | `0.0.0.0`, `9000` |
| `""` | `""` | defaults |
| `0.0.0.0` | unset | `0.0.0.0`, `8080` |
| unset | `9000` | `localhost`, `9000` |
| unset | `080` | `localhost`, `80` |

"Unset" uses `os.Unsetenv` after `t.Setenv(name, "")` so the original value is restored. `TestListenAddrRejectsBadPort`: each of `abc`, `0`, `65536`, `-1`, ` 80`, `80.5`, `+80` panics with exactly `PORT must be a port number from 1 to 65535, got "<value>"` (`fmt.Sprintf("...%q", v)`).

- [ ] **Step 2: Run** `go test ./app -run 'TestListenAddr' -count=1` — FAIL: `undefined: ListenAddr`.
- [ ] **Step 3: Implement `ListenAddr`** — `HOST` and `PORT` each replace their default when set and non-empty; `PORT` must be all ASCII digits before `strconv.Atoi`, then in 1..65535; otherwise `panic(fmt.Sprintf("PORT must be a port number from 1 to 65535, got %q", v))`.
- [ ] **Step 4: Run** the same command — PASS.
- [ ] **Step 5: Commit** `app: ListenAddr reads HOST and PORT`.

### Task 2: The `env:` rule in config flattening

**Files:**
- Create: `app/config.go`, `app/config_test.go`
- Modify: `app/app.go:42-74` (moves into `app/config.go`), `docs/BEST_PRACTICES.md` §4

**Interfaces:**
- Produces (unexported, package `app`):
  - `func loadConfig(config interface{}) map[string]interface{}` — picks `config.yml` or `local.yml` as today, reads, unmarshals into `config`, returns `flattenConfig(config)`; panic texts `loading config file: …` and `unmarshaling config file: …` unchanged.
  - `func flattenConfig(config interface{}) map[string]interface{}` — the loop at app.go:59-73 with the new rule.
- `NewApp` calls `loadConfig(config[0])` when `len(config) > 0`; nothing else in `NewApp` changes.

- [ ] **Step 1: Write the failing tests** in `app/config_test.go` with a test struct `{ S struct{ A string `config:"s_a" env:"SGA_TEST_A"`; B string `config:"s_b"` } }`:
  - `TestFlattenEnvSetWins`: YAML value `yaml-a`, `SGA_TEST_A=env-a` → `cfg.S.A == "env-a"` and `map["s_a"] == "env-a"`.
  - `TestFlattenEnvUnsetExportsYAML` and `TestFlattenEnvEmptyExportsYAML`: map and field hold `yaml-a`, and `os.Getenv("SGA_TEST_A") == "yaml-a"` afterwards.
  - `TestFlattenEnvOnlyDeploy`: YAML value `""`, variable `env-a` → field and map hold `env-a`.
  - `TestFlattenEnvTagOnNonStringPanics`: a struct `{ Twilio struct{ Count int `config:"n" env:"SGA_TEST_N"` } }` panics with exactly `config: Twilio.Count has an env tag but is not a string`.
  - `TestFlattenUntaggedUnchanged`: `map["s_b"]` is the YAML value whatever the environment holds.
- [ ] **Step 2: Run** `go test ./app -run 'TestFlatten' -count=1` — FAIL: `undefined: flattenConfig`.
- [ ] **Step 3: Implement** `loadConfig` and `flattenConfig`. For a field with an `env:` tag: panic if its kind is not `reflect.String`; `os.LookupEnv` set and non-empty → `SetString` on the field; otherwise `os.Setenv(env, field value)` as today. The map takes the field's value after that.
- [ ] **Step 4: Run** `go test ./app -count=1` — PASS (existing router and resolver tests unchanged).
- [ ] **Step 5: Docs** — `docs/BEST_PRACTICES.md` §4: replace the `env:` bullet with the rule (a set, non-empty variable wins over YAML in the struct and the map; otherwise the YAML value is exported; string fields only, anything else panics at startup); add that secrets use it (committed `config.yml` leaves them empty, `local.yml` holds the development value, the host's environment holds production's); add that every host sets `ENV=PRODUCTION`, since without it the app reads `local.yml`, which is never deployed, and panics with `loading config file`; add that `app.ListenAddr` reads `HOST` and `PORT`.
- [ ] **Step 6: Commit** `app: a set env: variable wins over YAML`.

### Task 3: `dsn` — sslmode, production rules, escaped credentials

**Files:**
- Create: `pkg/postgres/dsn.go`, `pkg/postgres/dsn_test.go`
- Modify: `pkg/postgres/CLAUDE.md` (a Config section: the six keys, the sslmode set, the production rules, credentials stored raw), `docs/BEST_PRACTICES.md` §7 (the TLS and credential rules, credentials stored raw, never percent-encoded)

**Interfaces:**
- Produces: `func dsn(config map[string]interface{}) (string, error)` (unexported). It reads `postgres_user`, `postgres_password`, `postgres_host`, `postgres_port`, `postgres_database` with the same unchecked `.(string)` assertions as service.go:37-41 today, and `postgres_sslmode` with a checked one (absent ≡ empty).

- [ ] **Step 1: Write the failing tests** (`t.Setenv("ENV", …)` per case; a helper builds the map with user `postgres`, password `password`, host `localhost`, port `5433`, database `postgres`):
  - `TestDSNUnchangedWithoutSSLMode`: absent and `""` both give exactly `postgres://postgres:password@localhost:5433/postgres`.
  - `TestDSNSSLModes`: each of `disable`, `allow`, `prefer`, `require`, `verify-ca`, `verify-full` gives that string plus `?sslmode=<value>`.
  - `TestDSNRejectsBadSSLMode`: `require&x=y`, `bogus` and `REQUIRE` each return the must-be-one-of error.
  - `TestDSNProductionSSLMode` (`ENV=PRODUCTION`): absent, `disable`, `allow`, `prefer` → the production sslmode error; `require`, `verify-ca`, `verify-full` → DSN ending `?sslmode=<value>`.
  - `TestDSNProductionCredentials` (`ENV=PRODUCTION`, sslmode `require`): empty user → the user error; empty password → the password error.
  - `TestDSNEscapesCredentials`: user `app@x`, password `p@ss/w:rd?#1` → `url.Parse` of the DSN gives `User.Username() == "app@x"` and `Password() == "p@ss/w:rd?#1"`, and the DSN contains `p%40ss%2Fw%3Ard%3F%231`.
  - `TestDSNPercentEncodedPasswordStaysLiteral`: password `p%40ss` → parsed password is `p%40ss`.
- [ ] **Step 2: Run** `go test ./pkg/postgres -run 'TestDSN' -count=1` — FAIL: `undefined: dsn`. (The Docker-backed tests in service_test.go self-skip.)
- [ ] **Step 3: Implement `dsn`** — `"postgres://" + url.UserPassword(user, password).String() + "@" + host + ":" + port + "/" + database`, then the sslmode check (one of the six → append `?sslmode=<value>`), then in production the TLS floor, then empty user, then empty password, each returning its exact error.
- [ ] **Step 4: Run** the same command — PASS.
- [ ] **Step 5: Docs** as listed under Files.
- [ ] **Step 6: Commit** `postgres: dsn with sslmode, production rules and escaped credentials`.

### Task 4: `connect` through `open`, with redaction

**Files:**
- Modify: `pkg/postgres/service.go:29-46` (`NewService` passes `config` to `connect`) and `:120-141` (`connect`)
- Modify: `pkg/postgres/dsn.go` (adds `redact`)
- Create: `pkg/postgres/connect_test.go`

**Interfaces:**
- Consumes: `dsn` (Task 3).
- Produces (unexported):
  - `var open = func(dsn string) (*gorm.DB, error) { return gorm.Open(postgres.Open(dsn), &gorm.Config{}) }`
  - `func connect(logger logger.Logger, config map[string]interface{}) *gorm.DB` — calls `dsn`; on error `panic(err)` before calling `open`; on `open` error, `logger.Fatal("connecting to postgres", "error", redact(err.Error(), dsn, password))`.
  - `func redact(text, dsn, password string) string` — one pass with `strings.NewReplacer`, pairs in this order: the whole DSN, the password's escaped form (`strings.TrimPrefix(url.UserPassword("", password).String(), ":")`), the raw password, each → `xxxxx`; with an empty password only the DSN pair.

- [ ] **Step 1: Write the failing tests** with a recording `logger.Logger` (records each call's message and key-value pairs; `Fatal` does not exit) and `open` swapped per test (restored with `t.Cleanup`):
  - `TestConnectPanicsOnDSNError`: sslmode `bogus` → panics with the dsn error's exact message; the `open` stub's call count is 0.
  - `TestConnectRedactsPassword`: user `app`, password `p@ss/w:rd?#1`; the stub returns an error quoting the raw password, `p%40ss%2Fw%3Ard%3F%231` and the DSN. Control: the stub's error contains all three. The logged `error` value contains none of them and contains `xxxxx`.
  - `TestConnectEmptyPasswordRedactsDSNOnly`: outside production, password `""`, stub error `dial <dsn> refused` → logged value is exactly `dial xxxxx refused`.
  - `TestConnectRedactsShortPassword`: password `password`, stub error `password authentication failed` → logged value is exactly `xxxxx authentication failed`.
  - `TestConnectRedactsOnePass`: password `x`, stub error `x failed` → logged value is exactly `xxxxx failed`.
- [ ] **Step 2: Run** `go test ./pkg/postgres -run 'TestConnect' -count=1` — FAIL: `connect` has the old signature.
- [ ] **Step 3: Implement** `open`, `connect` and `redact` as in Interfaces; `NewService` calls `connect(logger, config)`.
- [ ] **Step 4: Run** `go test ./pkg/postgres -count=1 -race` — PASS.
- [ ] **Step 5: Commit** `postgres: connect through open and redact the password`.

### Task 5: This repo's `main.go`, `config.yml` and CI config

**Files:**
- Modify: `main.go:34-40` (Postgres tags and `SSLMode`), `:26` (`env:"TICKETMASTER_API_KEY"`), `:61-63` (`host, port := app.ListenAddr("localhost", 8080)` before `NewApp`, which takes `host, port`)
- Modify: `config.yml` (`ticketmaster.api_key`, `postgres.user`, `postgres.password` empty; `postgres.sslmode: require`)
- Modify: `.basetobase/ci/local.yml` (`postgres.sslmode: disable`)
- Create: `main_test.go`

**Interfaces:**
- Consumes: `app.ListenAddr` (Task 1), the `env:` rule (Task 2).
- Postgres fields: `User` `env:"POSTGRES_USER"`, `Password` `env:"POSTGRES_PASSWORD"`, `Host` `env:"POSTGRES_HOST"`, `Port` `env:"POSTGRES_PORT"`, `Database` `env:"POSTGRES_DATABASE"`, new `SSLMode string `yaml:"sslmode" config:"postgres_sslmode" env:"POSTGRES_SSLMODE"``.

- [ ] **Step 1: Write the failing tests** in `main_test.go` (package `main`). A helper runs `app.NewApp("localhost", 8080, nil, []interface{}{capture}, nil, &config{})` with `ENV=PRODUCTION` (so it reads this repo's `config.yml`), where `capture` is `func(c map[string]interface{}) postgres.Service` that stores `c` and returns a no-op fake; it first `t.Setenv`s each of the eight tagged variables to `""`.
  - `TestConfigYMLHasNoSecrets` (D4): the map's `ticketmaster_api_key`, `postgres_user`, `postgres_password` are `""` and `postgres_sslmode` is `require`.
  - `TestConfigEnvWins` (D2, D4): with `TWILIO_PHONE_NUMBER=+15550001111` and `TICKETMASTER_API_KEY=tm-test`, the map holds both.
  - `TestCIConfigTracksConfigYML` (D4): flatten both YAML files to `section.key` sets; they are equal; `.basetobase/ci/local.yml`'s `postgres.sslmode` is `disable`.
  - `TestConfigEnvTags` (D5): reflection over `config` finds exactly these `env:` tags: `TWILIO_PHONE_NUMBER`, `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_HOST`, `POSTGRES_PORT`, `POSTGRES_DATABASE`, `POSTGRES_SSLMODE`, `TICKETMASTER_API_KEY`.
  - `TestMainUsesListenAddr` (D5): `go/parser` on `main.go` finds an `:=` assignment of `host, port` from `app.ListenAddr("localhost", 8080)`, and an `app.NewApp` call whose first two arguments are the identifiers `host` and `port`.
- [ ] **Step 2: Run** `go test . -count=1` — FAIL (key still set, tags missing, literals in `NewApp`).
- [ ] **Step 3: Make the edits** listed under Files.
- [ ] **Step 4: Run** `go test . -count=1` — PASS.
- [ ] **Step 5: Commit** `main: secrets and listen address from the environment`.

### Task 6: Full verification and PR

- [ ] **Step 1:** Run every CI command from Global Constraints; all pass. Save the `go test ./... -count=1 -race -v` lines naming the D tests for the PR.
- [ ] **Step 2:** Push `claude/sleepy-babbage-yagb39`; open the PR titled `Deploy readiness: listen address, env secrets, Postgres TLS` with `Design: docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md §1`, the D-test output, and the owner's follow-up: rotate the Ticketmaster key (new key in `local.yml` and the host's `TICKETMASTER_API_KEY`, then revoke the committed one).
- [ ] **Step 3 (after merge):** tag the merge commit `v0.4.0` and push the tag; bump `aghchan/recruiter` with `go get github.com/aghchan/simplegoapp@v0.4.0 && go mod tidy`, run its suite, commit, and report its CI (C2: evidence, not a gate).
