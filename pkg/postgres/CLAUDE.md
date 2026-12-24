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
- `ErrNotFound` is an ordinary answer and is not logged.
- gorm's own messages are logged without their arguments.
- Only bound values are kept out. A value written into the SQL string itself
  (a `conds` string built by concatenation) is logged with the statement, so
  always pass values as arguments.
- `gormConfig` sets gorm's process-wide `RecorderParamsFilter`, because `Scan`
  (AutoMigrate uses it) asks that filter for the values, not `queryLog`.

## Contracts

- `Find(model, conds...)` — variadic gorm condition forms (SQL+args, struct,
  map, PK values). Unordered and unbounded.
- A lone string in `conds` is SQL text to gorm, not a key, unless it parses as
  a number: `First(&trip, id)` with a uuid or any request value runs that
  string as the WHERE clause. Pass a string key as `"id = ?", id`, in `Find`,
  `First` and `Delete` alike.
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
