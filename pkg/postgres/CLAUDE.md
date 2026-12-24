# pkg/postgres — gorm wrapper

## Expected flow

Inject `postgres.Service`; never expose or import gorm outside this package
(add methods to the interface instead). Models declared in main.go are
AutoMigrated at startup (failure is fatal).

## Config

`NewService` reads six flat keys: `postgres_user`, `postgres_password`,
`postgres_host`, `postgres_port`, `postgres_database` (all strings, required)
and `postgres_sslmode` (optional). `dsn` builds the connection string from them.

- `postgres_sslmode` is one of `disable`, `allow`, `prefer`, `require`,
  `verify-ca`, `verify-full` (exact case); anything else panics at startup.
  Absent or empty adds nothing to the DSN.
- With `ENV=PRODUCTION`: sslmode must be `require`, `verify-ca` or
  `verify-full`, and `postgres_user` and `postgres_password` must not be empty.
  Startup panics otherwise.
- Credentials are stored raw in config, never percent-encoded; `dsn` escapes
  them. On a failed connection the password (raw and escaped) and the whole DSN
  are replaced with `xxxxx` before the error is logged.

## Logging

gorm logs through `queryLog` (querylog.go) into the framework logger, never
through gorm's default logger, which prints statements with their values to
stdout.

- A failed statement logs `postgres query failed`; one over 200 ms logs
  `postgres query slow`. Both carry the statement with its placeholders left
  in, never the bound values.
- An error is logged by kind only: `SQLSTATE <code>`, a context cancel or
  deadline, else its Go type. A driver's message quotes the caller's values,
  so this package never logs the text. The error a method returns still
  carries it: log `err` from this package elsewhere and the values go with it.
- `GetOrCreate` and `RunMigrations` log their own line with the kind too. A
  failed migration can quote a stored row (a text column cast to a number
  names the value that would not cast), so its text is not logged either: a
  migration that fails on a model gorm cannot parse shows only a Go type, and
  is diagnosed by running it locally. The
  one exception is a failed open: `connect` logs the driver's text with the
  password and DSN replaced, and it can name the user, database and host.
- `ErrNotFound` is an ordinary answer and is not logged as a failure; a slow
  one still logs the slow line.
- When a write and its rollback both fail (a dropped connection), gorm joins
  the two errors with the cause flattened to text. The kind is then the last
  `(SQLSTATE <code>)` in that text, logged as `SQLSTATE <code>, joined`. A connection cut with no server
  message has no code, and logs `*fmt.wrapError`.
- Only a statement that reached the database is logged. A begin that fails
  (the default transaction of `Insert`, `Upsert` and `Delete`, or
  `Transaction`) and `Transaction`'s own commit log nothing here: the caller
  gets the error and must log its own line, without the error's text. A failed commit of a default
  transaction is logged with its statement.
- `rows` is gorm's count as given. -1 means gorm did not count: a `Rows`
  query, or a `Scan` whose query failed. On a failed line 0 can also mean
  uncounted.
- The `sql` value is the whole statement, with no length cap.
- When Postgres cannot be reached, a read logs a failed line whose kind is
  `*pgconn.ConnectError`; a write logs nothing here, since its begin fails
  before any statement.
- The line has no caller key. A failed line carries the framework logger's
  stack trace, which reaches the app's call site; a slow line does not.
- The framework logger samples lines of one level and message: the first 100
  a second, then one in 100. Failed lines and slow lines are each thinned
  this way in a flood.
- gorm's own messages are logged without their arguments. A bad model's parse
  error is the exception: gorm passes its text as the message itself, so it is
  logged in full. It is built from the model's definition, not from data.
- Only bound values are kept out. A value written into the SQL string itself
  (a `conds` string built by concatenation) is logged with the statement, so
  always pass values as arguments.
- `gormConfig` sets two process-wide gorm variables: `RecorderParamsFilter`,
  because `Scan` (AutoMigrate uses it) asks that filter for the values, and
  `logger.Default`, because gorm's schema parser writes to it and not to the
  connection's logger. Each connect sets them again, to the same filter and to
  a logger over that connect's `logger.Logger`. An app has one
  `postgres.Service`, so there is one value; any other gorm use in the same
  process logs through it too, without values.

## Contracts

- `Find(model, conds...)` — variadic gorm condition forms (SQL+args, struct,
  map, PK values). Unordered and unbounded.
- A lone string in `conds` is SQL text to gorm, not a key, unless it parses as
  a number: `First(&trip, id)` with a uuid or any request value runs that
  string as the WHERE clause. Pass a string key as `"id = ?", id`. `Find`,
  `First`, `Page`, `Delete` and `GetOrCreate` all take conditions this way.
- `First(model, conds...)` — single row; returns `postgres.ErrNotFound` (a
  re-export of gorm's, so callers never import gorm) when nothing matches.
- `Page(models, order, limit, conds...)` — ordered, bounded read. `order` is
  interpolated into ORDER BY, so it must be a caller-owned literal, never a
  value derived from a request.
- `Insert(objects)` / `Upsert(objects, conflictColumns...)` — structs only (not
  maps); default conflict target is the primary key; UpdateAll clobbers
  zero-value fields. Upsert bumps `updated_at` in the database without
  refreshing the passed struct — re-read if you return it to a client.
- `Delete(model, conds...)` — gorm refuses an unscoped delete, so pass a
  condition.
- `Transaction(fn)` — use fn's tx-bound Service for every call inside; nested
  calls become savepoints (mongo forbids nesting — asymmetry is documented).

## Tests

Integration tests self-skip unless Postgres runs on :5434 (the skip message
contains the docker run command; dedicated `simplegoapp_test` database).
