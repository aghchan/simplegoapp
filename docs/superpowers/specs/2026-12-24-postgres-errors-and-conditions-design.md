# Postgres errors and conditions

- Size: full
- Status: in review
- From: docs/superpowers/specs/2026-12-24-postgres-query-log-design.md, Delivery ("Later designs, before thetraveler stores callers' data") and its first, second and fourth non-goals.

Citations of `gorm` are to `gorm.io/gorm@v1.31.2` and of `driver` to `gorm.io/driver/postgres@v1.6.0`, the versions in go.mod:24-25; of `pgconn` to `github.com/jackc/pgx/v5@v5.10.0/pgconn` (go.mod:75). Other paths are this repository at 5e1ebaf.

## What we're building

Three changes to `pkg/postgres`, for every app built on the framework: an error leaving `postgres.Service` no longer carries the driver's text, a lone string condition is refused, and a failure that ran no statement gets a log line.

## Why

The query-log design kept callers' values out of the lines `pkg/postgres` writes, and left three holes it named. The error a `Service` method returns still holds the driver's text, which quotes the caller's values, and `Controller.Problem` logs an unrecognised error whole (pkg/http/http.go:430-436), so the values reach the log one layer up. A lone string passed as a condition is run as SQL (gorm statement.go:292-302). A failed begin, or `Transaction`'s own commit, is logged nowhere (query-log design, fourth non-goal). thetraveler will store callers' data, so these close first. Success: with the tests under "How we'll know it works" passing, no error returned by `postgres.Service` holds a bound value or driver text in its `Error()`, a lone string condition never reaches gorm, and every `Service` method that returns an error other than `ErrNotFound`, `ErrStringCondition` or one a `Transaction` callback returned has logged one line with its kind.

## Goals, non-goals, anti-goals

- Goal: `Error()` of any error a `Service` method returns holds no bound value and no driver text, so logging it anywhere is safe.
- Goal: callers can still branch on the cause: `errors.Is(err, postgres.ErrNotFound)` holds as before, and `postgres.Code(err)` gives the SQLSTATE.
- Goal: a lone string condition is refused before gorm sees it, in `Find`, `First`, `Page`, `Delete` and `GetOrCreate`.
- Goal: a `Service` call that fails without running a statement logs one line with the error's kind. Sampling applies as in the query-log design ("Scaling" there).
- Non-goal: what `Controller.Problem` logs for errors from anything but `postgres.Service`. It keeps logging an unrecognised error whole; that is right for errors whose text is the app's own.
- Non-goal: `pkg/mongo`, whose methods take a filter document and not a condition string (pkg/mongo/service.go:86), and whose errors are a separate question.
- Non-goal: `Page`'s `order` argument, which stays SQL text the caller must own (pkg/postgres/service.go:89-90).
- Non-goal: a multi-part condition whose first part is built by concatenation. `"name = '" + v + "'"` with a second argument is still the caller's bug; only the lone string is refused.
- Anti-goal: a caller that used to detect a cause can no longer do so. `ErrNotFound` must still match, and a unique violation must be tellable from any other failure.
- Anti-goal: the driver's error becomes unreachable. A developer debugging locally must still be able to get it, deliberately.

## Fit with existing features

**Error** (in pkg/postgres/errors.go, new)
- Is: `type Error struct{ kind string; err error }`, unexported fields, with `func (this *Error) Error() string`, `func (this *Error) Unwrap() error` and `func (this *Error) Kind() string`.
- Inputs: built only by `wrap` below.
- Does: `Error()` returns `"postgres: " + kind`. `Kind()` returns the kind. `Unwrap()` returns the driver's error.
- Fails: None, because it only holds two values.
- Bounds: the kind is one of `errorKind`'s outputs (pkg/postgres/querylog.go:87-103): `SQLSTATE <code>`, `context canceled`, `context deadline exceeded`, `SQLSTATE <code>, joined`, or a Go type name.
- Applies: every error a `Service` method returns, except the three under `wrap`, Applies.
- Tests: E1, E2.
- Sources: `errorKind` is pkg/postgres/querylog.go:82-103.

**wrap** (in pkg/postgres/errors.go, new)
- Is: `func wrap(err error) error`.
- Inputs: any error, or nil.
- Does: returns nil for nil; returns `err` unchanged when it is `ErrNotFound` by `errors.Is`, or already an `*Error` by `errors.As`; otherwise returns `&Error{kind: errorKind(err), err: err}`.
- Fails: None, because it only inspects and wraps.
- Bounds: None, because it holds no collection.
- Applies: called on the result of `Insert`, `Upsert`, `Delete`, `GetOrCreate`, `Find`, `First`, `Page` and on `Transaction`'s begin and commit errors. Not applied to an error a `Transaction` callback returned: that error is the caller's, and it passes through as given (it is already wrapped if it came from the callback's `tx`).
- Tests: E1, E3, E4.
- Sources: the eight methods are pkg/postgres/service.go:46-101. `ErrNotFound` is gorm's `ErrRecordNotFound` (pkg/postgres/service.go:13), whose text is fixed.

**Code** (in pkg/postgres/errors.go, new)
- Is: `func Code(err error) string`.
- Inputs: any error, or nil.
- Does: returns the five-character SQLSTATE when `errors.As` finds a `SQLState() string` method in the chain; else `""`. It does not read the error's text, so a joined error (query-log design, Fit, `queryLog`) gives `""`.
- Fails: None.
- Bounds: None.
- Applies: for a caller that must tell causes apart, such as a unique violation, `"23505"`.
- Tests: E2.
- Sources: pgconn's error has `SQLState()` (pgconn errors.go:58). Code values: https://www.postgresql.org/docs/16/errcodes-appendix.html, read 2026-12-24.

**ErrStringCondition** and **checkConds** (in pkg/postgres/errors.go, new)
- Is: `var ErrStringCondition = errors.New("postgres: a lone string condition is run as SQL; pass \"column = ?\", value")` and `func checkConds(conds []interface{}) error`.
- Inputs: a method's `conds`; for `GetOrCreate`, its `conditions` argument as a one-element slice.
- Does: returns `ErrStringCondition` when `conds` has exactly one element and it is a `string`; else nil. The method returns that error before calling gorm.
- Fails: the caller gets `ErrStringCondition`. Nothing is logged: it is a programming error the caller sees on first use, and its text holds no value.
- Bounds: None.
- Applies: `Find`, `First`, `Page`, `Delete`, `GetOrCreate`. A numeric string is refused too, although gorm would read it as a key (gorm statement.go:294-295): one rule, and the caller passes the number or `"id = ?", s`. A string with further arguments is gorm's `"column = ?", value` form and passes.
- Tests: C1, C2.
- Sources: gorm runs a lone non-numeric string as the `WHERE` clause and treats an empty one as no condition (gorm statement.go:292-302).

**The not-run line** (in pkg/postgres/service.go, changed)
- Is: one log line, `postgres call failed` at error, with the key `error` holding `errorKind(err)`.
- Inputs: the `*gorm.DB` a gorm call returned, or `Transaction`'s outcome.
- Does: after `Insert`, `Upsert`, `Delete`, `Find`, `First`, `Page` and `GetOrCreate`, when the result's `Error` is not nil, is not `ErrNotFound`, and its `Statement.SQL.Len()` is 0, the method logs the line: no statement was built, so `queryLog` logged nothing. In `Transaction`, the line is logged when the begin fails (the callback never ran) or the commit fails (the callback returned nil and gorm's `Transaction` returned an error).
- Fails: None, because it only logs.
- Bounds: one line per failed call; sampled as every line (query-log design, Scaling).
- Applies: not when a statement ran, since `queryLog` logged that; not for `ErrStringCondition`; not for an error the `Transaction` callback returned.
- Tests: N1, N2, N3.
- Sources: gorm calls its logger only for a statement it built (gorm callbacks.go:139-140). A failed begin sets the error with no statement (gorm callbacks/transaction.go:7-17). `Transaction` returns a begin or commit error directly (gorm finisher_api.go:657-671). A `Delete` with no condition is refused the same way (gorm callbacks/helper.go:119).

Other parts:

- `GetOrCreate` keeps its own `GetOrCreate` line (pkg/postgres/service.go:66-78): removing it is a change no goal asks for.
- `RunMigrations` returns nothing (pkg/postgres/service.go:103-110) and is unchanged.
- docs/BEST_PRACTICES.md §8 loses its exception (:624-629): an error from `postgres.Service` is safe to log again, and `pkg/postgres` has logged every failure itself.
- pkg/postgres/CLAUDE.md: the Logging section's lines on the returned error's text, on a failed begin and on the caller's own line change to match; the Contracts line on a lone string (:86-89) becomes "is refused with `ErrStringCondition`".
- Existing callers: main has none outside `pkg/postgres`, `pkg/mongo` and tests that passes a condition (query-log design, Security); `app.runMigrations` is untouched. A consuming app that matched on an error's text, or called `errors.As` for a pgconn type directly, still can: `Unwrap` reaches it.
- Duplication: `Code` and `errorKind` both look for `SQLState()`. `errorKind` also names non-driver errors and reads joined text for the log; `Code` gives callers only a code found by type. They stay apart.

## API contract

None: no public endpoint changes. `Controller.Problem` already answers an unrecognised error with a generic 500 and no text (pkg/http/apierror/apierror.go:57-61).

## Data model and migrations

None: no table, column or index changes.

## Scaling

One allocation per failed call for the wrapper, and at most one more log line per failed call than today. No new query, lock or loop. `checkConds` reads one slice element per call.

## Infrastructure and dependencies

None: no new library, config key or secret. `Code` finds the SQLSTATE through a method, so pgx stays an indirect requirement (go.mod:75).

## Security

- The returned error's text is now `postgres: <kind>`. The kind is a code, a fixed string or a Go type name; the one accepted edge is the query-log design's (five characters of a joined error's text).
- `Unwrap` still reaches the driver's error, so code that prints a whole chain's text itself would print the values. `fmt` verbs print only the outer `Error()`; `pkg/mcp`'s `errorTypes` prints types only (pkg/mcp/errors.go:45-62); `Controller.Problem` logs the outer error (pkg/http/http.go:430-436). No code on main walks a chain printing text.
- Refusing the lone string removes the injection path the query-log design documented (pkg/postgres/CLAUDE.md:86-89). It does not make `Page`'s `order` or a concatenated first argument safe; both stay documented.
- No route, caller, secret or stored personal data is added.

## Failure and rollback

- Postgres unreachable: a read logs `queryLog`'s failed line as today; a write now logs `postgres call failed` with kind `*pgconn.ConnectError`, where it logged nothing before. Both return `postgres: *pgconn.ConnectError`.
- A consumer that compared an error's text, or the error itself with `==` against a driver value, changes behaviour. `ErrNotFound` is returned unwrapped so `==` on it holds.
- Rollback is reverting the PR; no data or schema is involved. An app on a tag that holds the change goes back by pinning the tag before it.

## How we'll know it works

- E1 `TestErrorsCarryNoDriverText`: through the failing pool of pkg/postgres/querylog_test.go, each of `Insert`, `Upsert`, `Delete`, `Find`, `First`, `Page` and `GetOrCreate` returns an error whose `Error()` is `postgres: <kind>` and does not hold the marker.
- E2 `TestCodeAndKind`: a wrapped driver error gives `Code` `"23505"` and `Kind` `SQLSTATE 23505`; a wrapped plain error gives `""`; nil gives `""`.
- E3 `TestNotFoundPassesThrough`: `First` on no row returns an error equal to `ErrNotFound`.
- E4 `TestTransactionErrors`: an error the callback returns comes back unchanged; an error from the callback's `tx` comes back as one `*Error`, not two deep.
- C1 `TestLoneStringConditionRefused`: each of the five methods returns `ErrStringCondition` for `"1=1"`, `""` and `"10"`, and the pool sees no statement.
- C2 `TestConditionFormsStillPass`: `"id = ?", v`, a struct, a map and an int key reach the pool.
- N1 `TestCallFailedLine`: `Insert` at a closed port logs one `postgres call failed` line with kind `*pgconn.ConnectError` and no password. This replaces Q12's "an Insert logs nothing".
- N2 `TestDeleteWithoutConditionLogs`: `Delete` with no condition logs one `postgres call failed` line and returns an `*Error`.
- N3 `TestTransactionBeginAndCommitLog`: a begin that fails logs one line; a commit that fails logs one line; a callback error logs none.
- Each behaviour's test is seen to fail with the behaviour removed, and the PR lists them.
- A reviewer sees: the tests above, and a probe against a live Postgres that a duplicate key through `Insert` returns `postgres: SQLSTATE 23505` with `Code` `"23505"`.

## Approaches

1. Wrap at the service boundary (picked). Every method returns `*Error`; `Problem` and every other logger become safe without changing them. Costs a contract change for consumers that read error text.
2. Teach `Controller.Problem` to log an unrecognised error by type only. Closes the one path found, but leaves the values in the error for the next logger, and loses the text of every app error `Problem` logs today.
3. Leave errors alone and keep the BEST_PRACTICES exception. Costs nothing to build; relies on every service author remembering a rule, in a codebase where the default rule says the opposite.

## Delivery

- §1: one PR: pkg/postgres/errors.go, its tests, pkg/postgres/service.go, pkg/postgres/querylog_test.go (Q12's write case), pkg/postgres/CLAUDE.md, docs/BEST_PRACTICES.md. It is a minor release for consumers: errors change shape.

## Decisions

- Errors are wrapped, with `Unwrap` kept **(designer's call)**. Why: the second anti-goal; a developer can still reach the driver's error with `errors.As`. Over: dropping the cause, which is safer against a chain printer but makes local debugging a matter of re-running under a debugger. Accepts: code that prints every error in a chain prints the values; none exists on main.
- `ErrNotFound` is returned unwrapped **(designer's call)**. Why: its text is fixed and callers compare against it. Over: wrapping it too, which breaks `==` for no gain. Accepts: one error that is not an `*Error`.
- Any lone string is refused, numeric ones included **(designer's call)**. Why: one rule a caller cannot get wrong; whether a request value is numeric is the caller's data, not the code's. Over: letting numeric strings through as gorm does, which keeps `First(&x, "10")` working and makes the rule depend on the value. Accepts: a caller with a numeric string key writes `"id = ?", s`.
- `ErrStringCondition` is not logged **(designer's call)**. Why: it fires on the first call of a wrong line of code, and the caller holds it. Over: logging it, which adds a line for a bug tests catch. Accepts: a caller that drops the error sees nothing.
- `Code` does not read a joined error's text **(designer's call)**. Why: a caller branching on a code needs it to be the driver's, and text can be shaped by a value (query-log design, Decisions). Over: reusing `errorKind`'s text match, which could let a value steer the caller's branch. Accepts: a write whose rollback also failed gives `""`.
- The not-run line is one message for every cause **(designer's call)**. Why: the kind already tells a dial error from a missing condition. Over: a message per cause, which needs the service to classify gorm's errors. Accepts: `postgres call failed` covers a refused `Delete` and a dead connection alike.
- `Problem` is left alone **(designer's call)**. Why: approach 1 makes its line safe for these errors. Over: approach 2. Accepts: an error from another source that quotes a value is still logged whole.

## Left to the builder

- Whether the seven methods share one helper that wraps and logs, or each does it inline.
- Test helper names.

## Design review

Panel: BLD, GOAL, QLT, SCL, INF, SEC, FUN. Why: a full design; it has no screen.
