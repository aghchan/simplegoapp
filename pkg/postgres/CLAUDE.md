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
  so this package never logs the text. A returned error reads `postgres:
  <kind>`, or is `ErrNotFound`, `ErrStringCondition`, `ErrEmptyCondition`
  or `ErrCreateCondition`; the driver's error is behind `errors.As`,
  for local debugging, and `postgres.Code(err)` gives its SQLSTATE; `""`
  means unknown, not none (a write whose rollback also failed loses its
  code). An error a `Transaction` callback returned comes back as given;
  one from a model hook is wrapped like any other.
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
- A begin that fails (the default transaction of `Insert`, `Upsert`,
  `Update`, `Delete` and `DeleteReturning`, or `Transaction`) and
  `Transaction`'s own commit ran no statement; they log `postgres call
  failed` with the kind. An `Update`, `Delete` or `DeleteReturning` with no
  condition, and an `Insert` of an empty slice, are logged as failed
  statements. A failed commit of a default transaction is logged
  with its statement.
- `rows` is gorm's count as given. -1 means gorm did not count: a `Rows`
  query, or a `Scan` whose query failed. On a failed line 0 can also mean
  uncounted.
- The `sql` value is the whole statement, with no length cap.
- When Postgres cannot be reached, a read logs a failed line and a write logs
  `postgres call failed`, both with kind `*pgconn.ConnectError`.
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

- `Find(model, conds...)` — variadic gorm condition forms (SQL+args,
  struct, map, a number, or a non-empty `[]string` of keys). Unordered
  and unbounded. A condition gorm would build no filter from (nil, a nil
  pointer, an empty slice or map, a zero struct, an empty or white-space-only
  `postgres.SQL`) is refused with `ErrEmptyCondition`, and so is a spread
  of an empty list; build the list with `var conds []interface{}` only when
  no condition is meant, since a nil spread reads every row. A struct drops
  its zero fields, so when a value may be empty use a map or `"owner_id =
  ?", id`.
- A string that is the first element of `conds` is always SQL text and
  must be a literal of yours. It is refused with `ErrStringCondition`
  unless it holds a `?` and its values follow: pass a string key as `"id =
  ?", id` and several as `"id IN ?", ids`, never positionally or as `"id",
  id`. SQL with no value is `postgres.SQL("deleted_at IS NOT NULL")`; never
  cast a request value to it. `GetOrCreate` takes one struct or one map
  of the model's columns to one value each, and refuses anything else with
  `ErrCreateCondition` (a list of structs, a list of values as a map value,
  a `[]byte` as a map value where a struct is needed, a column the model
  does not have or names twice), or with `ErrEmptyCondition` when it holds
  nothing, a white-space-only string or `postgres.SQL` included: it copies
  only such equalities into the row it creates. The refusal catches the slip,
  not an attack: a first string built from a request value still runs.
- `First(model, conds...)` — single row; returns `postgres.ErrNotFound` (a
  re-export of gorm's, so callers never import gorm) when nothing matches.
- `Page(models, order, limit, conds...)` — ordered, bounded read. `order` is
  interpolated into ORDER BY, so it must be a caller-owned literal, never a
  value derived from a request.
- `Insert(objects)` / `Upsert(objects, conflictColumns...)` — structs only (not
  maps); default conflict target is the primary key; UpdateAll clobbers
  zero-value fields. Upsert bumps `updated_at` in the database without
  refreshing the passed struct — re-read if you return it to a client.
- `Update(model, values, conds...)` — sets columns (a map of column to value)
  of the rows the conditions match and returns how many changed. Pass a zero
  model, new for each call: gorm adds a key it holds to the conditions, and
  writes the values into it. It never inserts, where `Upsert` would, so it
  cannot bring back a row deleted meanwhile. An empty map runs no statement
  and returns 0. With no condition it is refused, as `Delete` is.
- `Delete(model, conds...)` — gorm refuses an unscoped delete, so pass a
  condition. Without one the error reads `postgres: *errors.errorString`:
  gorm's refusal carries no code to show. The failed line's SQL, a `DELETE`
  with no `WHERE`, says what happened.
- `DeleteReturning(rows, conds...)` — deletes the rows the conditions match,
  fills `rows`, a pointer to an empty slice, with them and returns how many
  there were. Pass the slice empty: gorm adds the keys of rows it holds to the
  conditions. It is one statement, so only one of concurrent calls gets a given row.
  With no condition it is refused, as `Delete` is.
- `Transaction(fn)` — use fn's tx-bound Service for every call inside; nested
  calls become savepoints (mongo forbids nesting — asymmetry is documented).

## Tests

Integration tests skip when nothing listens on :5434 (the skip message
contains the docker run command) and fail there under `REQUIRE_POSTGRES=1`,
which CI sets, so a green `verify` skipped none of them. This package's own use
the `simplegoapp_test` database, through `newTestService`.

A package outside `pkg/postgres` uses `postgrestest`, which is for tests only:

- `postgrestest.New(t, log)` returns a Service on a database of its own,
  dropped when the test ends. It is empty: migrate your models first.
- `postgrestest.Hook(svc)` wraps a Service to fail, stall or count its calls. A
  method added to `Service` needs its hook in `Hooked`; `TestHooked` fails
  without one.
