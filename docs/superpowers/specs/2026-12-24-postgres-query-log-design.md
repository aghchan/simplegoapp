# The postgres query log

- Size: short
- Status: approved 2026-12-24
- From: the review-panel eval's connector findings (a lens found that `pkg/postgres` logs bound values) and PR #49, which built this as a bug fix and was held by the patrol for a design; https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

Citations of `gorm` are to `gorm.io/gorm@v1.31.2` and of `driver` to `gorm.io/driver/postgres@v1.6.0`, the versions in go.mod:24-25; of `pgconn` to `github.com/jackc/pgx/v5@v5.10.0`. All read 2026-12-24.

## What we're building

`pkg/postgres` gives gorm its own logger, `queryLog`, in place of gorm's default. It writes to the framework logger, logs a statement with its placeholders and never its bound values, and logs a query's error by kind and never by its text. It is for every app built on the framework: the lines `pkg/postgres` and gorm write stop carrying caller data.

## Why

`open` passes gorm an empty config (pkg/postgres/service.go:111-113), so gorm uses its default logger (gorm gorm.go:182-183). That logger writes to stdout, at level Warn, and does not ignore not-found (gorm logger/logger.go:76-81). For each failed, not-found or slow statement it prints the SQL after the dialector has written the bound values into it (gorm callbacks.go:139-146, logger/logger.go:168-181), with the driver's error text, which quotes the offending value (the panel's round-1 probes; Fit, `GetOrCreate` and `RunMigrations`). The connector design promises that no tool argument reaches a framework log line (docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md:129), and a tool argument that reaches a query breaks it. Why now: thetraveler is the first app that will store callers' data. Success: the tests in "How we'll know it works" pass, and a probe against a live Postgres finds no bound value in any line `pkg/postgres` or gorm writes. An app's own log can still hold the value until the later design in "Delivery" ships: a handler that passes a `Service` error to `Controller.Problem` logs its text (first non-goal).

## Goals, non-goals, anti-goals

- Goal: no bound value and no driver error text in any line `pkg/postgres` or gorm logs, with one exception: a failed open, whose line carries the driver's text with the password and DSN replaced (Fit, `open`). That text can name the user, database and host, which are configuration and are what a failed start is diagnosed from. One accepted edge is in "Decisions" (a joined error's kind): five characters of an error's text can be logged as a code.
- Goal: a failed or slow statement is still logged, with enough to find it: the statement, the rows, the time taken and the error's kind. The exception is a line the framework logger samples away in a flood ("Scaling"). The caller's file and line, which gorm's default prints (gorm logger/logger.go:171-181), are not logged as a key ("Decisions").
- Non-goal: the error a `Service` method returns. It still carries the driver's text, and `Controller.Problem` logs an unrecognised error in full (pkg/http/http.go:430-436). Changing either changes a contract and belongs to its own design ("Delivery").
- Non-goal: refusing a lone string condition, which gorm runs as SQL text unless it parses as a number (gorm statement.go:292-300). Documented here, because such a string is statement text and so `queryLog` logs it; refusing it changes the `Service` contract.
- Non-goal: `pkg/mongo`.
- Non-goal: a line for a failed begin, or for `Transaction`'s own commit. gorm calls its logger only for a statement it built (gorm callbacks.go:139-140), so when the default transaction of `Insert`, `Upsert` or `Delete` cannot begin (gorm callbacks/transaction.go:7-17), or `Transaction`'s begin or commit fails (gorm finisher_api.go:657-671), the caller gets the error and nothing is logged here. A failed commit of a default transaction is logged: it runs as a callback and puts its error on the statement before the logger is called (gorm callbacks/transaction.go:23-32, callbacks.go:135-146). gorm's default logger is silent there too ("Decisions").
- Anti-goal: a statement that reached the database and failed, with no log line, other than a begin or `Transaction`'s commit, and other than lines the framework logger samples away in a flood ("Scaling").

## Fit with existing features

- **`queryLog`** (new, `pkg/postgres/querylog.go`): an unexported struct holding a `logger.Logger`, implementing gorm's `logger.Interface` (gorm logger/logger.go:63-69) and `gorm.ParamsFilter`.
  - `Trace`: a statement whose error is nil or `gorm.ErrRecordNotFound`, and that took 200 ms or less, logs nothing. Otherwise the key-values are `sql`, `rows`, `ms` (whole milliseconds). A failure logs `Error("postgres query failed", ...)` with `error` set to the kind; a slow success logs `Warn("postgres query slow", ...)`.
  - The kind: `SQLSTATE <code>` when `errors.As` finds a `SQLState() string` method (pgconn's error has one, pgconn errors.go:58); else `context canceled` or `context deadline exceeded` by `errors.Is`; else `SQLSTATE <code>, joined`, with the last match of `\(SQLSTATE ([0-9A-Z]{5})\)` in the error's text; else the error's Go type as `%T`. The text match is for a write whose rollback also fails after the server announced why, as when it terminates the connection (57P01): gorm joins the two as `fmt.Errorf("%v; %w", ...)` (gorm gorm.go:413-417), which flattens the cause to text and keeps only the rollback's error wrapped, so `errors.As` cannot reach the cause's code. pgconn ends an error's text with its code (pgconn errors.go:53-55) and a caller's value sits inside the message before it, so the last match is the driver's own code. A connection cut with no server message has no code to find, and logs `*fmt.wrapError`.
  - `ParamsFilter` returns the SQL and no values. The dialector's `Explain` then leaves each `$n` as `$n$` (driver postgres.go:204-208), so `Trace` rewrites `\$(\d+)\$` back to `$n` before logging.
  - `Info`, `Warn` and `Error` log `"postgres"` with `message` set to gorm's format string and drop its arguments, which can hold an error's text (gorm gorm.go:254). One message keeps its text: the schema parser passes a bad model's parse error as the format string itself (gorm schema/schema.go:361), so it is logged in full. That text is built from the model's types, field names and struct tags, not from a bound value or the driver, and it is what a bad model is diagnosed from, since `RunMigrations` logs only the kind. `LogMode` returns the same logger: the level is not adjustable ("Decisions").
- **`gormConfig(logger)`** (new, service.go): returns `&gorm.Config{Logger: newQueryLog(logger)}` and sets two gorm package variables. `logger.Default` becomes the same `queryLog`: gorm's schema parser writes to that variable, not to the connection's logger (gorm schema/schema.go:361, :374, :378), so its lines join the framework log. `logger.RecorderParamsFilter` becomes the same value-dropping function: `Scan` logs through gorm's recorder (gorm finisher_api.go:539), which reads that variable and not the connection's logger (gorm logger/logger.go:85-88, :221-226); AutoMigrate uses `Scan` (driver migrator.go:86, :120, :191).
- **`open`** (service.go:111) becomes `func(dsn string, logger logger.Logger) (*gorm.DB, error)` and opens with `gormConfig(logger)`. It is an unexported test seam; `connect` (:121) is its only caller, and the stubs in connect_test.go (:57, :86, :115, :129, :145, set through `stubOpen`, :47) take the new parameter. A failed open is no longer printed raw to stdout by gorm; `connect` still logs it once, redacted (:123-126).
- **`GetOrCreate`** (service.go:68-71) and `RunMigrations` (:104-107) log `errorKind(err)` in place of `err`. A migration's error can quote a stored row: AutoMigrate changes a column's type with `ALTER TABLE ? ALTER COLUMN ? TYPE ? USING ?::?` (driver migrator.go:425), and Postgres quotes the row that does not cast (the panel's round-1 probes on Postgres 16: a text column holding a marker, migrated to an integer field, returned `invalid input syntax for type bigint` with the marker quoted). The failed statement is on `queryLog`'s line just before, so the migration is still findable.
- What callers see: no `Service` signature, return value or config key changes. Log lines that were plain text on stdout are structured lines from the framework logger. A missed `First` logs nothing unless it took over 200 ms, when it logs the slow line.
- docs/BEST_PRACTICES.md §8 tells services to log `err` at the point of failure (:622-623). It gains one exception: an error from `postgres.Service` quotes the caller's values, so `err` itself is never logged. The service still logs its own line that the operation failed, without the error, because a failed begin, or `Transaction`'s commit, has no line from `pkg/postgres` (fourth non-goal). The exception also says that `this.Problem` still logs an unrecognised error's text (first non-goal).
- `pkg/postgres/CLAUDE.md` gains a Logging section stating the above, and a Contracts line: the second non-goal's behaviour holds in `Find`, `First`, `Page`, `Delete` and `GetOrCreate` alike (each passes its conditions to gorm, pkg/postgres/service.go:61-93), so a string key is passed as `"id = ?", id`.
- Duplication: `errorKind` is close to `pkg/http`'s `logTypeOnly` (pkg/http/http.go:284), which logs a Go type, and to `pkg/mcp`'s `errorTypes` (pkg/mcp/errors.go:45-62), which names the types along the unwrap chain. It is not shared: the SQLSTATE branch is postgres-only, and sharing it would have `pkg/http` and `pkg/mcp` import `pkg/postgres`, and gorm with it, for one helper. Its fallback names the outermost type only: the cases that matter are caught by the branches before it.

## API contract

None: no endpoint and no exported Go symbol changes.

## Data model and migrations

None: no table, column or index changes; AutoMigrate runs as before.

## Scaling

One log line per failed or slow statement, as gorm's default wrote, minus the fast not-found lines, plus `GetOrCreate`'s own line as before (Fit). The regexp runs only on a statement that is logged. One limit is new: the framework logger is `zap.NewProduction()` (pkg/logger/service.go:17), which samples lines of one level and message past 100 a second (go.uber.org/zap@v1.28.0 config.go:161-164, Initial 100 and Thereafter 100, read 2026-12-24), and every failure now shares one message, as every slow statement shares another. Past 100 lines of one message in a second, only every 100th is written (at 1000 a second, about 109), where gorm's stdout logger wrote all. This holds for failed lines and for slow lines, each counted apart, per process. The caller still gets every error. Accepted: sampling is the framework's existing behaviour for every other line. One line's size has no bound: `sql` is the whole statement, so a bulk insert or a long `IN` list writes one placeholder per value, and the line grows with the number of values. gorm's default wrote the same statement with the values in it; this line can be longer, since a placeholder such as `$10000` can be longer than the value it stands for, and a failed line also carries the logger's stack trace ("Decisions").

## Infrastructure and dependencies

None: `gorm.io/gorm/logger` is a package of a module already required (go.mod:25). No config key, secret or cost.

## Security

- Bound values never reach the log, on the callback path and the `Scan` path alike.
- Driver text reaches the log from this package only on a failed open (first goal). It still leaves in the returned error (non-goal).
- A value the caller writes into the SQL string itself is part of the statement and is logged. The package doc says to pass values as arguments. A lone string condition (second non-goal) taken from a request is worse than a logged value: it is SQL injection. No code in this repository calls `Find`, `First`, `Page`, `Delete` or `GetOrCreate` that way (`grep -rnE '\.(First|Find|Page|Delete|GetOrCreate)\(' --include=*.go .` on main finds callers only in pkg/postgres, pkg/mongo and tests, read 2026-12-24); the refusal is the later design in "Delivery".
- The statement text is logged: table and column names are not secret.
- No secret is added. A failed open is reported once, redacted as before (Fit, `open`; pkg/postgres/dsn.go:59).

## Failure and rollback

A logger that panics or blocks would break every query; `queryLog` only formats and calls the framework logger. When Postgres cannot be reached, a read logs one failed line whose kind is the dial error's Go type, `*pgconn.ConnectError` (pgconn errors.go:63; Q12 holds it), and a write logs nothing here, since its begin fails before any statement (fourth non-goal); the caller gets the error either way. Rollback is reverting the PR: no data or schema is involved. An app takes this module by tag (docs/superpowers/specs/2026-12-03-release-tags-design.md:26-28), so an app already on a tag that holds this change goes back by pinning the tag before it, until a tag with the revert is released.

## How we'll know it works

Committed in `pkg/postgres/querylog_test.go`, against a recording logger and a value `MARKER-3f9a`:

- Q1 `TestQueryLogKeepsValuesOut`: a driver error quoting the value, a plain error quoting it, a wrapped driver error, a cancel, a deadline, a failure at 250 ms (logged as failed, with its kind), a write joined with its failed rollback (`SQLSTATE 57P01, joined`), the same with a value shaped like a code before the real one (the real one is logged), a joined error whose rollback error has a code of its own (that code is logged, since `errors.As` finds it first), a joined error with no code (`*fmt.wrapError`) and a slow success each log one line with `WHERE id = $1`, the expected kind and no marker.
- Q2 `TestQueryLogSkipsNotFoundAndFastQueries`: not-found and a fast success log nothing.
- Q3 `TestQueryLogDropsMessageArguments`: `Info`, `Warn` and `Error` log three lines, each at its own level with `message` equal to the format string, and no marker.
- Q4 `TestStatementsLogThroughQueryLog`: a real gorm statement built on `gormConfig` reaches the log with no marker.
- Q5 `TestQueryLogRestoresPostgresPlaceholders`: through the real dialector's `Explain`, `$1` and `$12` are logged as written.
- Q6 `TestScanLogsNoValues`: `Scan` on a failing pool logs one failed query with no marker.
- Q1 also asserts the keys in order (`sql`, `rows`, `ms`, then `error` only on a failure), the rows value (3), and `ms` within 50 ms of the time since begin (50 ms is the test's allowance for scheduling).
- Q7 `TestQueryLogSlowThreshold`: 150 ms logs nothing; 250 ms logs `postgres query slow`, and so does a not-found at 250 ms.
- Q8 `TestGetOrCreateLogsTheKind`: `GetOrCreate` on a pool whose error quotes the marker starts with a `postgres query failed` line holding the statement, ends with a `GetOrCreate` line whose only key-value is `error` with the kind, and no line holds the marker.
- Q9 `TestRunMigrationsLogsTheKind`: the same for `RunMigrations`: a first `postgres query failed` line holding the migrator's statement with `rows` -1, a last `running migration` line with only the kind, and no marker.
- Q10 `TestOpenLogsThroughQueryLog`: the real `open`, on a closed port with the marker as password, logs gorm's one `postgres` message through the recording logger, without the error.
- Q11 `TestGormDefaultLoggerIsQueryLog`: after `gormConfig`, gorm's `logger.Default` is a `queryLog`.
- Q12 `TestDatabaseDownLogsTheKind`: on the real dialector at a closed port, `Find` logs one `postgres query failed` line with kind `*pgconn.ConnectError` and no password, and `Insert` logs nothing.
- Each was seen to fail with its behaviour removed: values kept, error text kept, the SQLSTATE branch off, not-found logged, message arguments kept, the placeholder rewrite off, the recorder filter unset, `rows` and `ms` dropped, the threshold at 900 ms, `GetOrCreate` and `RunMigrations` logging `err`, `open` on an empty config, `logger.Default` left alone, the first code taken in place of the last, the joined branch off, a slow failure dropped, `rows` zeroed, a message logged at another level.
- Not tested: a failed begin or `Transaction` commit, which by the non-goal log nothing here; and a failed default-transaction commit, which needs a `database/sql` driver fake to reach. The panel's round-3 probe on 30e9ad3 saw that one logged: a duplicate under a deferred unique constraint through `Insert` logged `SQLSTATE 23505`, and the same inside `Transaction` logged nothing.
- Evidence beyond CI: the patrol's live probe on PR #49 (too-long insert, duplicate key, failing `GetOrCreate`, `Find` and `Raw().Scan` on a missing column, a missed `First`, a slow query) found placeholders, `SQLSTATE` kinds and no value in any line; that probe ran on b0b81cf (the Base to Base check run's summary on PR #49, https://github.com/aghchan/simplegoapp/pull/49, read 2026-12-24). The panel's round-2 probe (this design's review, round 2, GOAL lens; its result is recorded only here) ran d33dfd4 on Postgres 16: a text column holding the marker, migrated to an integer field, logged the ALTER statement and `SQLSTATE 22P02` on both lines with no marker, and a duplicate key, a nested transaction and an unscoped delete each logged one line with no value.

## Approaches

1. gorm's own logger with `ParameterizedQueries: true`. It keeps values out of the SQL (gorm logger/logger.go:194-199) but still prints the driver's text, to stdout, outside the framework logger, and still logs not-found.
2. gorm's logger set to `Silent`. No value leaks, and no database failure is logged at all (the anti-goal).
3. A logger of our own over the framework logger. Picked: it is the only one that drops both values and driver text and keeps a line per failed statement.

## Delivery

- §1: PR #49 (`querylog.go`, its tests, `service.go`, `connect_test.go`, `pkg/postgres/CLAUDE.md`, `docs/BEST_PRACTICES.md`), with a `Design:` line for this file.
- Later, in a design of their own, and before thetraveler stores callers' data: what `Controller.Problem` logs and what `Service` errors say; refusing a lone string condition; a line for a failed begin, or for `Transaction`'s own commit.

## Decisions

- Not-found is not logged as a failure; a slow one still logs the slow line **(designer's call)**. Why: `First` documents `ErrNotFound` as its ordinary answer (pkg/postgres/CLAUDE.md:29-30), and through the framework logger each miss would be an error-level line. Over: logging it at Info, which keeps a trace of misses. Accepts: a miss caused by a wrong query is seen only by its caller.
- Slow means over 200 ms, fixed **(designer's call)**. Why: it is gorm's default (gorm logger/logger.go:77), so the slow line fires as it did. Over: a config key, which adds a key no app has asked for. Accepts: an app cannot tune it without a later design.
- An unknown error is logged as its Go type **(designer's call)**. Why: any text may quote a value; the type never does. Over: logging text for errors that are not driver errors, which is more useful and leaks whenever a wrapper adds the value. Accepts: `*errors.errorString` says little; the caller still has the full error.
- `gormConfig` sets the process-wide `RecorderParamsFilter` **(designer's call)**. Why: `Scan` reads only that variable (Fit, `gormConfig`); gorm has no per-connection setting. Over: leaving `Scan` unfiltered because only AutoMigrate uses it today, which leaks as soon as a `Service` method uses `Scan`. Accepts: any other gorm connection in the same process, opened outside `pkg/postgres`, also loses values on its `Scan` log lines.
- gorm's messages lose their arguments **(designer's call)**. Why: the one that matters holds an error's text (Fit, `queryLog`). Over: formatting the arguments that are not errors, which needs a per-message rule. Accepts: a message such as "failed to initialize database, got error %v" is logged with its `%v` unfilled.

- A failed begin, and `Transaction`'s own commit, log nothing here **(designer's call)**. Why: gorm gives its logger no call for them (non-goal), so a line needs code in each `Service` write method or a wrapped connection pool, and on an HTTP route `Controller.Problem` already logs the returned error (pkg/http/http.go:430-436). Over: logging the kind from `Insert`, `Upsert`, `Delete` and `Transaction`, which cannot tell a begin failure from a statement failure already logged without wrapping the pool. Accepts: for a failed begin or a constraint checked at `Transaction`'s commit (a deferred unique constraint, say), the only line is the caller's own, which docs/BEST_PRACTICES.md §8 requires (Fit); a caller that drops the error leaves it unlogged, until the later design.
- `rows` is logged as gorm gives it **(designer's call)**. Why: gorm passes -1 when it did not count, which is a `Rows` query or a `Scan` whose query failed (the row callback sets -1, gorm callbacks/row.go:21; a successful `Scan` then counts its rows, gorm scan.go:144 and finisher_api.go:555-561), and on a successful line -1 is told apart from a real 0. Over: dropping the key or writing 0, each of which loses that. Accepts: a reader must know -1 means uncounted, and that on a failed line 0 can mean the same, since a failed `Find` or `Insert` returns before gorm counts (gorm callbacks/query.go:19-23); pkg/postgres/CLAUDE.md says both.
- `sql` is the whole statement, with no length cap **(designer's call)**. Why: the part that finds a statement, its `WHERE` clause, comes last. Over: cutting `sql` at a fixed length, which loses that part first. Accepts: some log collectors split or drop a line as long as "Scaling" allows.
- The level is fixed **(designer's call)**. Why: no `Service` method (pkg/postgres/service.go:14-25) exposes gorm's `Debug()`, so nothing can ask for another level. Over: honouring `Info` and `Silent`, which adds a path that logs every statement. Accepts: a fast, successful statement cannot be traced without a code change.
- `gormConfig` also sets the process-wide `logger.Default` **(designer's call)**. Why: the schema parser reads only that variable (Fit, `gormConfig`). Over: leaving it, which keeps a bad model's lines as plain text on stdout, outside the framework log. Accepts: any other gorm use in the process logs through `queryLog` by default.

- No caller key is logged **(designer's call)**. Why: gorm reports the first frame outside its own source (gorm utils/utils.go:44-59, `callerFrame`), which inside this wrapper is pkg/postgres/service.go, not the app's call site, and a failed line already carries the framework logger's stack trace, which zap adds at Error and above (go.uber.org/zap@v1.28.0 config.go:145) and which reaches the app's call site without argument values. Over: walking the stack to the first frame outside gorm and `pkg/postgres` and logging it as a key, which is code no goal asks for. Accepts: two call sites issuing the same slow statement cannot be told apart in the log.
- A joined error's kind is read from its text **(designer's call)**. Why: it is the only place the cause's code survives (Fit, `queryLog`). Over: a fixed kind such as `query and rollback failed`, which hides the cause in exactly the outage where it is wanted. Accepts: an error that is not the driver's, but quotes a caller's value shaped like `(SQLSTATE XXXXX)`, logs five characters the caller chose as if they were a code.
- Failed and slow lines are sampled with the rest of the framework log **(designer's call)**. Why and what it costs: "Scaling". Over: an unsampled logger for these lines, or a message per kind, which changes the framework logger for one package. Accepts: in a flood, one failed statement can hide among the dropped lines.
- A failed migration logs the kind, while a failed open keeps its redacted text **(designer's call)**. Why: a migration's error can quote a stored row (Fit, `GetOrCreate` and `RunMigrations`); an open's names configuration only (first goal). Over: keeping the migration's text for diagnosis, which leaks the row on every restart. Accepts: a failed start is diagnosed from `queryLog`'s statement line and the SQLSTATE, not from Postgres's message.

## Left to the builder

Nothing: §1 is built, on PR #49's branch.

## Design review

Panel: BLD, GOAL, QLT, SCL, SEC, FUN. Why: a short design; "Infrastructure and dependencies" is None, and it has no screen. SCL joined at round 7: "Scaling" states a sampling limit, so it is not None.

Round 1:
Pre-check: 10 found, 9 fixed
- BLD-1 RunMigrations logs driver text that quotes stored row values: revised Fit with existing features
- BLD-2 The fixed, non-adjustable log level is a choice not listed in Decisions: revised Decisions
- GOAL-1 RunMigrations still logs driver text, and that text can quote stored caller data: revised Fit with existing features
- GOAL-2 Failed writes and transactions during an outage log nothing: the listed anti-goal: revised Goals, non-goals, anti-goals
- GOAL-3 The success line promises 'any log line', but a non-goal leaves values in Controller.Problem's line: revised Why
- GOAL-4 The caller's file and line are dropped from failure lines without being stated: revised Goals, non-goals, anti-goals
- GOAL-5 gorm's schema messages still go to its default stdout logger: revised Fit with existing features
- GOAL-6 The lone-string contract line in CLAUDE.md serves no stated goal: revised Goals, non-goals, anti-goals
- QLT-1 RunMigrations still logs driver error text, which can quote stored caller values: revised Fit with existing features
- QLT-2 Failures before a statement is built get no log line, against the anti-goal: revised Goals, non-goals, anti-goals
- QLT-3 gorm's schema package bypasses queryLog and still writes to stdout: revised Fit with existing features
- SEC-1 RunMigrations logs driver text that can quote stored caller data: revised Fit with existing features
- SEC-2 The success line promises no bound value in any log line, which the non-goal contradicts: revised Why
- SEC-3 A lone string condition is left as SQL text, guarded by documentation only: revised Security
- SEC-4 "Driver text never reaches the log from this package" is untrue for a failed open: revised Security
- FUN-1 No committed test fails if open() stops using queryLog: revised How we'll know it works
- FUN-2 GetOrCreate logging only the error kind has no test: revised How we'll know it works
- FUN-3 A failed migration still logs driver text, which can quote stored caller data: revised Fit with existing features
- FUN-4 The rows, ms and 200 ms parts of the failed/slow line are unasserted: revised How we'll know it works
Test note: Q1 asserts the kv keys sql, rows, ms and error: added Q1
Test note: slow threshold at 150 ms and 250 ms, and a slow not-found: added Q7
Test note: no test shows that open uses gormConfig: added Q10
Test note: GetOrCreate's errorKind change has no case: added Q8
Test note: a RunMigrations case whose error quotes the marker: added Q9
Test note: Insert, Upsert, Delete and Transaction on a pool whose Begin fails: declined: the design now states these log nothing here (non-goal), so there is no line to assert
Test note: a commit that fails inside Transaction: declined: same non-goal

Round 2:
Pre-check: 6 found, 6 fixed
- BLD-3 "Not-found is not logged" contradicts the slow not-found line: revised Decisions
- BLD-4 Two choices made elsewhere are not listed in Decisions: revised Decisions
- GOAL-7 A bad model's error text is still logged, against "never by its text": revised Fit with existing features
- GOAL-8 A constraint checked at commit fails with no line, which the anti-goal's wording still covers: revised Goals, non-goals, anti-goals
- GOAL-9 The live-probe evidence for the success line omits the failed migration and predates d33dfd4: revised How we'll know it works
- QLT-4 The schema parser's error text is gorm's format string, so queryLog logs it in full: revised Fit with existing features
- SEC-5 Schema errors still log as text: gorm passes the error as the format string: revised Fit with existing features
- SEC-6 The lone-string SQL warning and its grep leave out Page and GetOrCreate: revised Security
- SEC-7 The framework logger samples by message, so a flood of failures hides failed statements: revised Scaling
- FUN-5 A bad model's error text is still logged: gorm passes it as the format string, not as an argument: revised Fit with existing features
Test note: Q3 has no case for gorm passing error text as the format string: declined: the design now states that text is logged, so there is nothing to keep out
Test note: Q8 and Q9 should assert the error value equals the expected kind: added Q8
Test note: a live failed migration reaching the ALTER: declined: CI starts no Postgres, so it would only skip; Q9 holds the line and the round-2 probe ran the live cast

Round 3:
Pre-check: 6 found, 6 fixed
- BLD-5 Accepting that sampling drops failure lines is a choice not listed in Decisions: revised Decisions
- GOAL-10 A write that fails on a lost connection logs `*fmt.wrapError`, not its SQLSTATE: revised Fit with existing features
- GOAL-11 A failed commit of the default transaction is logged, though the design says it is not: revised Goals, non-goals, anti-goals
- QLT-5 Duplication line misses pkg/mcp's errorTypes, which already names an error by type without its text: revised Fit with existing features
- QLT-6 The repo's logging convention tells services to log raw err, and the design does not say whether it changes: revised Fit with existing features
- SEC-8 Failure lines do carry a stack trace with the app's call site; the design says it is dropped: revised Decisions
Test note: Q1 should return a nonzero row count and assert it: added Q1
Test note: a failure slower than 200 ms logs failed with its kind: added Q1
Test note: Q8 should assert a preceding postgres query failed line with the statement: added Q8
Test note: Q3 should assert the message equals the format string, and each line's level: added Q3
Test note: a write whose statement fails with a SQLSTATE and whose rollback also fails: added Q1
Test note: a default-transaction Insert whose commit fails logs one failed line: declined: it needs a database/sql driver fake; the round-3 probe saw it on a live Postgres, recorded under How we'll know it works

Round 4:
Pre-check: 3 found, 3 fixed
- GOAL-12 A write on a connection cut without a server message still logs `*fmt.wrapError`: revised Fit with existing features
- GOAL-13 The first goal's "one exception" omits the five caller-chosen characters Decisions accepts: revised Goals, non-goals, anti-goals
Test note: Q1 has no case for a joined error with no SQLSTATE: added Q1

Round 5:
Pre-check: 1 found, 1 fixed
- BLD-6 §1's file list leaves out docs/BEST_PRACTICES.md, which the design changes and the branch changes: revised Delivery
- GOAL-14 The new BEST_PRACTICES rule silences begin and commit failures that pkg/postgres never logs: revised Fit with existing features
- GOAL-15 §1's file list omits docs/BEST_PRACTICES.md, which Fit promises and the branch changes: revised Delivery
- QLT-7 The new §8 logging exception overstates what pkg/postgres logs and misses the Problem path: revised Fit with existing features
Test note: Q9 does not assert the leading postgres query failed line: added Q9
Test note: build Q1's joined cause from pgconn.PgError's own text: declined: importing pgconn in pkg/postgres makes pgx a direct requirement in go.mod, and this design changes no dependency; the round-4 probe saw the real text on a live Postgres
Test note: a joined error whose rollback error has its own SQLState: added Q1

Round 6:
Pre-check: 1 found, 1 fixed
Test note: Q1 should assert each line's level, error for failed and warn for slow: added Q1

Round 7:
Pre-check: 0 found, 0 fixed
- Patrol GOAL-1 Panel lacks SCL though the Scaling section is not "None": revised Scaling and the panel, which gains SCL
- Patrol FUN-1 `rows` logged as-is, though gorm reports -1 for unknown row counts: revised Decisions
Test note: assert rows -1 on an uncounted statement: added Q9
- BLD-7 The rows decision says a Scan logs -1; a successful Scan logs the scanned count: revised Decisions
- FUN-6 A successful `Scan` logs the real row count, not -1: revised Decisions
- GOAL-16 The `rows` decision misstates when gorm gives -1, and a failed statement can log a 0 that was never counted: revised Decisions
- QLT-8 A successful `Scan` logs its real row count, not -1: revised Decisions
- SCL-1 Slow-query lines are sampled too, and the 1-in-100 figure overstates the loss near the threshold: revised Scaling
- SCL-2 The size of one log line has no stated bound: revised Scaling
Test note: a slow successful Scan should log its real row count: declined: it needs a database/sql driver fake; the round-7 probe saw rows 2 on a scratch copy

Round 8:
Pre-check: 1 found, 1 fixed
- BLD-8 Logging the whole statement with no size cap is a choice not listed in Decisions: revised Decisions
- FUN-7 The section does not say what is logged when Postgres is down: revised Failure and rollback
- FUN-8 Reverting the PR does not roll back an app pinned to a released tag: revised Failure and rollback
- GOAL-17 The second goal promises every slow statement is logged; Scaling now says slow lines are sampled away: revised Goals, non-goals, anti-goals
- QLT-9 The duplication line cites an import ban the repo does not state: revised Fit with existing features
- SCL-3 "No larger than before" is not true for short values or for failed lines: revised Scaling
Test note: dependency down, a Find at a closed port logs one failed line and an Insert logs nothing: added Q12

Round 9:
Pre-check: 2 found, 2 fixed
- BLD-9 Logging only the SQLSTATE, without the driver's constraint name, is an unlisted choice: noted: the code alone meets the goal's "error's kind"; naming the constraint needs pgconn as a direct requirement, which this design does not add, and is left for the later design on what `Service` errors say

Quorum: BLD, GOAL, QLT, SCL, SEC, FUN clear on revision 9
