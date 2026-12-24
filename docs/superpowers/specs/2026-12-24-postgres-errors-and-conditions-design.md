# Postgres errors and conditions

- Size: full
- Status: in review
- From: docs/superpowers/specs/2026-12-24-postgres-query-log-design.md, Delivery ("Later designs, before thetraveler stores callers' data") and its first, second and fourth non-goals.

Citations of `gorm` are to `gorm.io/gorm@v1.31.2` and of `driver` to `gorm.io/driver/postgres@v1.6.0`, the versions in go.mod:24-25; of `pgconn` to `github.com/jackc/pgx/v5@v5.10.0/pgconn` (go.mod:75). Other paths are this repository at 5e1ebaf.

## What we're building

Three changes to `pkg/postgres`, for every app built on the framework: an error the package produces no longer carries the driver's text, a string condition that is not SQL with a placeholder is refused, and a failure that ran no statement gets a log line.

## Why

The query-log design kept callers' values out of the lines `pkg/postgres` writes, and left three holes it named. The error a `Service` method returns still holds the driver's text, which quotes the caller's values, and `Controller.Problem` logs an unrecognised error whole (pkg/http/http.go:430-436), so the values reach the log one layer up. A string passed as a key is run as SQL (gorm statement.go:292-313). A failed begin, or `Transaction`'s own commit, is logged nowhere (query-log design, fourth non-goal). thetraveler will store callers' data, so these close first. Success: with the tests under "How we'll know it works" passing, the four goals' statements hold with the exceptions each goal names.

## Goals, non-goals, anti-goals

- Goal 1: `Error()` of an error that `pkg/postgres` produced holds no bound value and no driver text, so logging it is safe. Two exceptions: an error a `Transaction` callback returned comes back as the callback gave it, and a joined error's kind can hold five characters of the driver's text (query-log design, Decisions).
- Goal 2: callers can still branch on the cause: `errors.Is(err, postgres.ErrNotFound)` holds as before, and `postgres.Code(err)` gives the SQLSTATE.
- Goal 3: a string condition is refused before gorm sees it unless it holds a `?` and is followed by its values, in `Find`, `First`, `Page`, `Delete` and `GetOrCreate`.
- Goal 4: a `Service` call that fails with a driver or gorm error and no statement logs at least one line with the error's kind. Not covered: `ErrNotFound`, `ErrStringCondition`, and an error a `Transaction` callback returned. Sampling applies as in the query-log design (Scaling there), so in a flood a line can be dropped.
- Non-goal: what `Controller.Problem` logs for errors from anything but `pkg/postgres`. It keeps logging an unrecognised error whole; that is right for errors whose text is the app's own.
- Non-goal: `pkg/mongo`, whose methods take a filter document and not a condition string (pkg/mongo/service.go:86), and whose errors are a separate question.
- Non-goal: `Page`'s `order` argument, which stays SQL text the caller must own (pkg/postgres/service.go:89-90).
- Non-goal: a first string that is not the app's own literal. The first string of `conds` is always SQL text; one built from a request value, or a request value that itself holds a `?`, still runs. The refusal catches the mistake in ordinary use; it is not a parser.
- Non-goal: the name of the constraint that failed. `Code` tells a unique violation from other failures; a caller that must tell two unique indexes apart reaches the driver's error with `errors.As` and its own pgconn import. This closes the query-log design's BLD-9.
- Non-goal: gorm's named-argument form (`"name = @name"` with `sql.Named`). It is refused, since a value such as an email address holds an `@`.
- Anti-goal: a caller that used to detect a cause can no longer do so. `ErrNotFound` must still match, and a unique violation must be tellable from any other failure.
- Anti-goal: the driver's error becomes unreachable. A developer debugging locally must still be able to get it, deliberately.

## Fit with existing features

**callError** (in pkg/postgres/errors.go, new)
- Is: `type callError struct{ kind string; err error }`, unexported, with `func (this *callError) Error() string` and `func (this *callError) Unwrap() error`.
- Inputs: built only by `wrap` below.
- Does: `Error()` returns `"postgres: " + kind`. `Unwrap()` returns the driver's error.
- Fails: None, because it only holds two values.
- Bounds: the kind is one of `errorKind`'s outputs (Sources): `SQLSTATE <code>`, `context canceled`, `context deadline exceeded`, `SQLSTATE <code>, joined`, or a Go type name.
- Applies: every error a `Service` method returns, except `ErrNotFound`, `ErrStringCondition` and an error a `Transaction` callback returned (`wrap`, Applies).
- Tests: E1, E2.
- Sources: `errorKind` is pkg/postgres/querylog.go:82-103.

**wrap** (in pkg/postgres/errors.go, new)
- Is: `func wrap(err error) error`.
- Inputs: any error, or nil.
- Does: returns nil for nil; returns `err` unchanged when it is `ErrNotFound` by `errors.Is`, or already a `*callError` by `errors.As`; otherwise returns `&callError{kind: errorKind(err), err: err}`.
- Fails: None, because it only inspects and wraps.
- Bounds: None, because it holds no collection.
- Applies: called on the result of `Insert`, `Upsert`, `Delete`, `GetOrCreate`, `Find`, `First`, `Page` and on `Transaction`'s begin and commit errors. Not applied to an error a `Transaction` callback returned: that error is the caller's, and it passes through as given (it is already wrapped if it came from the callback's `tx`).
- Tests: E1, E3, E4, N3.
- Sources: the eight methods are pkg/postgres/service.go:46-101. `ErrNotFound` is gorm's `ErrRecordNotFound` (pkg/postgres/service.go:13), whose text is fixed.

**Code** (in pkg/postgres/errors.go, new)
- Is: `func Code(err error) string`.
- Inputs: any error, or nil.
- Does: returns the five-character SQLSTATE when `errors.As` finds a `SQLState() string` method in the chain; else `""`. It does not read the error's text, so a joined error (query-log design, Fit, `queryLog`) gives `""`.
- Fails: None, because it only inspects.
- Bounds: None, because it holds no collection.
- Applies: for a caller that must tell causes apart, such as a unique violation, `"23505"`.
- Tests: E2, E5.
- Sources: pgconn's error has `SQLState()` (pgconn errors.go:57-58). Code values: https://www.postgresql.org/docs/16/errcodes-appendix.html, read 2026-12-24.

**ErrStringCondition** and **checkConds** (in pkg/postgres/errors.go, new)
- Is: `var ErrStringCondition = errors.New("postgres: a string condition must be SQL with a ? and its values, as in \"id = ?\", id")` and `func checkConds(conds []interface{}) error`.
- Inputs: a method's `conds`; for `GetOrCreate`, its `conditions` argument as a one-element slice.
- Does: when the first element of `conds` is a `string`, returns `ErrStringCondition` unless the string holds a `?` and at least one more element follows; else nil. The method returns that error before calling gorm.
- Fails: the caller gets `ErrStringCondition`. Nothing is logged: it is a programming error the caller sees on first use, and its text holds no value.
- Bounds: None, because it reads one element.
- Applies: `Find`, `First`, `Page`, `Delete`, `GetOrCreate`. Refused: a lone string, numeric or not; string keys passed positionally (`Find(&trips, idA, idB)`), unless the first holds a `?`; a string with gorm's `@name` form and no `?`. Passes: `"id = ?", id`; `"id IN ?", ids`; a struct; a map; a number; a `[]string` of keys, which gorm binds as values. A static condition with no value is written as a map (`map[string]interface{}{"deleted_at": nil}`).
- Tests: C1, C2.
- Sources: gorm runs a first string as the `WHERE` clause when it is alone, when it holds a `?` and arguments follow, when it holds an `@` and arguments follow, or when it holds a space; only a first string with none of these and following arguments is read as keys (gorm statement.go:292-313). It type-asserts `string`, so a named string type is not SQL to it (gorm statement.go:293). The security lens's dry-run probe on 2026-12-24 built `WHERE 1=1 OR id = $1` from `Find(&ts, "1=1 OR id = ?", "b-uuid")` and `IN ($1,$2)` from a `[]string`.

**The not-run line** (in pkg/postgres/service.go and pkg/postgres/querylog.go, changed)
- Is: one log line, `postgres call failed` at error, with the key `error` holding `errorKind(err)`; and an unexported context key whose value is a `*bool`, the call's "logged" mark.
- Inputs: the error a gorm call returned, and the mark.
- Does: each of `Insert`, `Upsert`, `Delete`, `Find`, `First` and `Page` runs its gorm call on `this.db.WithContext(ctx)`, `ctx` carrying a fresh mark. `queryLog.Trace` sets the mark found in its context when it logs a failed line. After the call, when the error is not nil, is not `ErrNotFound` and the mark is unset, the method logs the not-run line. In `Transaction`, the line is logged when the begin fails (the callback never ran) or the commit fails (the callback returned nil and gorm's `Transaction` returned an error).
- Fails: None, because it only logs.
- Bounds: at most one not-run line per failed call; sampled as every line (query-log design, Scaling).
- Applies: not when `queryLog` logged the failure; not for `ErrStringCondition` (its Fails); not for a callback's error (`wrap`, Applies); not in `GetOrCreate`, whose own line already carries the kind of any failure (pkg/postgres/service.go:66-78), so that method logs its line alone when no statement ran and its line plus `queryLog`'s when one did, as today.
- Tests: N1, N2, N3, N4.
- Sources: gorm calls its logger only for a statement it built, with the statement's context (gorm callbacks.go:139-146), and clears the statement afterwards (gorm callbacks.go:149-150), so the result cannot say whether one ran. `WithContext` returns a session bound to the context (gorm gorm.go:363-365). A failed begin sets the error with no statement (gorm callbacks/transaction.go:7-17). `Transaction` returns a begin or commit error directly (gorm finisher_api.go:657-671). A `Delete` with no condition is not such a failure: gorm builds its SQL (gorm callbacks/delete.go:151) before refusing it (:154), so `queryLog` logs it, as four lenses' probes on 2026-12-24 showed (`postgres query failed`, sql `DELETE FROM "trips"`, kind `*errors.errorString`); an `Insert` of an empty slice is logged the same way: the error is set while the values are converted (gorm callbacks/create.go:279), inside the statement's build (:70-72).

**The logging rule** (in docs/BEST_PRACTICES.md §8, changed)
- Is: the exception at :624-629 is replaced by: "An error `pkg/postgres` produced reads `postgres: <kind>`, or is `ErrNotFound` or `ErrStringCondition`, and is safe to log. `pkg/postgres` has already logged a driver failure with its kind, so log your own line for what you know beyond that. An error your own `Transaction` callback returned comes back as you wrote it: it is as safe as you made it."
- Inputs: None, because it is prose.
- Does: removes the ban on logging these errors; the section's default (:622-623) applies to them again.
- Fails: None, because it is prose.
- Bounds: None, because it is prose.
- Applies: to code that calls `postgres.Service`.
- Tests: None, because it is prose; E1, E4 and N1 to N4 hold the facts it states.
- Sources: docs/BEST_PRACTICES.md:622-629.

**The package notes** (in pkg/postgres/CLAUDE.md, changed)
- Is: five edits.
  1. Logging, the sentence at :36-37 that a returned error still carries the driver's text, becomes: "A returned error reads `postgres: <kind>`; the driver's error is behind `errors.As`, for local debugging, and `postgres.Code(err)` gives its SQLSTATE. An error a `Transaction` callback returned comes back as given."
  2. Logging, the bullet at :51-55 on a failed begin and `Transaction`'s commit, becomes: "A begin that fails (the default transaction of `Insert`, `Upsert` and `Delete`, or `Transaction`) and `Transaction`'s own commit ran no statement; they log `postgres call failed` with the kind. A `Delete` with no condition, and an `Insert` of an empty slice, are logged as failed statements."
  3. Logging, the bullet at :60-62 on Postgres being unreachable, becomes: "When Postgres cannot be reached, a read logs a failed line and a write logs `postgres call failed`, both with kind `*pgconn.ConnectError`."
  4. Contracts, :84-85: "PK values" becomes "a number, or a `[]string` of keys".
  5. Contracts, the bullet at :86-89 on a lone string, becomes: "The first string in `conds` is always SQL text and must be a literal of yours. It is refused with `ErrStringCondition` unless it holds a `?` and its values follow: pass a string key as `\"id = ?\", id` and several as `\"id IN ?\", ids`, never positionally. The refusal catches the slip, not an attack: a first string built from a request value still runs."
- Inputs: None, because it is prose.
- Does: describes the behaviour above.
- Fails: None, because it is prose.
- Bounds: None, because it is prose.
- Applies: to readers extending or calling the package.
- Tests: None, because it is prose.
- Sources: pkg/postgres/CLAUDE.md:36-37, :51-55, :60-62, :84-89.

Other parts:

- `RunMigrations` returns nothing (pkg/postgres/service.go:103-110) and is unchanged.
- Existing callers: main has none outside `pkg/postgres`, `pkg/mongo` and tests that passes a condition (query-log design, Security); `app.runMigrations` (app/app.go:114-116) is untouched. A consuming app that called `errors.As` for a pgconn type still can. One that matched on an error's text must change ("Failure and rollback").
- Duplication: `Code` and `errorKind` both look for `SQLState()`. `errorKind` also names non-driver errors and reads joined text for the log; `Code` gives callers only a code found by type. They stay apart.

## API contract

None: no public endpoint changes. `Controller.Problem` already answers an unrecognised error with a generic 500 and no text (pkg/http/apierror/apierror.go:57-61).

## Data model and migrations

None: no table, column or index changes.

## Scaling

No request rate is set for the framework; the cost below is per call at any rate. Per call: `WithContext` makes one gorm session (a copy of gorm's config and a cloned statement, gorm gorm.go:363-365), plus one context value and one `bool`; `checkConds` reads one element. Per failed call: one wrapper, and at most one log line where there was none. These are allocations only: no new query, lock, loop or outbound call. In a flood of failures the lines are capped by the logger's sampling, by level and message (query-log design, Scaling), which is what gives first: every not-run cause shares one message, so a rare kind can be sampled out while a common one floods.

## Infrastructure and dependencies

None: no new library, config key or secret. `Code` finds the SQLSTATE through a method, so pgx stays an indirect requirement (go.mod:75); the tests build their driver error from a local type with `SQLState()` for the same reason.

## Security

- The text of an error the package produced is `postgres: <kind>` (`callError`, Bounds), with goal 1's two exceptions.
- `Unwrap` still reaches the driver's error ("Decisions", first entry). What prints an error on main prints the outer text only: `%v` and `%s` call `Error()` (https://pkg.go.dev/fmt, "Printing", read 2026-12-24), `Controller.Problem` logs the outer error (pkg/http/http.go:430-436), and `pkg/mcp`'s `errorTypes` walks the chain printing types (pkg/mcp/errors.go:45-62). `grep -rn "Unwrap()" --include=*.go .` on 2026-12-24 finds no other chain walker outside generated code and `pkg/mcp`.
- The refusal narrows the injection path the query-log design documented (pkg/postgres/CLAUDE.md:86-89); it does not remove it. Closed: a lone string key, whatever it holds, and string keys passed positionally unless the first holds a `?` (`checkConds`, Does). Open, and documented (`The package notes`, edit 5): a first string the app builds from a request value, a request value holding a `?` passed first with others after it, and `Page`'s `order`.
- `Code` cannot be steered by a value: it reads a method, never text.
- No route, caller, secret or stored personal data is added.

## Failure and rollback

- Postgres unreachable: a read logs `queryLog`'s failed line as today; a write now logs `postgres call failed` with kind `*pgconn.ConnectError`, where it logged nothing before. Both return `postgres: *pgconn.ConnectError`.
- A consumer that compared an error's text, or the error itself with `==` against a driver value, changes behaviour and must move to `Code` or `errors.As`. `ErrNotFound` is not affected (`wrap`, Does).
- A consumer that passed a refused condition form (`checkConds`, Applies) gets `ErrStringCondition` on first use.
- Rollback is reverting the PR; no data or schema is involved. An app on a tag that holds the change goes back by pinning the tag before it.

## How we'll know it works

Tests run in CI unless marked live; live tests sit in pkg/postgres/service_test.go and skip without Postgres on :5434 (pkg/postgres/service_test.go:21-24), which CI does not start.

- E1 `TestErrorsCarryNoDriverText`: through the failing pool of pkg/postgres/querylog_test.go:171-189, each of `Insert`, `Upsert`, `Delete`, `Find`, `First`, `Page` and `GetOrCreate` returns an error whose `Error()` is `postgres: <kind>` and does not hold the marker, and `errors.As` on it still reaches the pool's error.
- E2 `TestCode`: an error from a local type with `SQLState()` returning `"23505"`, wrapped, gives `Code` `"23505"` and `Error()` `postgres: SQLSTATE 23505`; a wrapped plain error gives `""`; a joined error whose text holds a code gives `""`; nil gives `""`.
- E3 `TestNotFoundPassesThrough`: `wrap(ErrNotFound)` is equal to `ErrNotFound`. Live: `First` on no row returns an error equal to `ErrNotFound` and logs nothing.
- E4 `TestTransactionErrors`: a callback error that quotes the marker comes back unchanged; an error from the callback's `tx` comes back as one `*callError`, not two deep.
- E5 `TestDuplicateKeyCode` (live): a second `Insert` of the same `testRecord.Name` (unique, pkg/postgres/service_test.go:14) returns `postgres: SQLSTATE 23505` with `Code` `"23505"`.
- C1 `TestStringConditionRefused`: each of the five methods returns `ErrStringCondition` for `"1=1"`, `""`, `"10"`, `"a", "b"`, `"1=1 or 1 = 1 --", "b"` and `"name = @n", sql.Named("n", "x")`; the pool sees no statement, and nothing is logged.
- C2 `TestConditionFormsStillPass`: `"id = ?", v`, `"id IN ?", []string{…}`, a struct, a map, an int and a `[]string` reach the pool, the `[]string` as bound values; `"1=1 OR id = ?", v` also reaches it as SQL, which pins the documented limit.
- N1 `TestCallFailedLine`: `Insert` at a closed port logs one `postgres call failed` line with kind `*pgconn.ConnectError` and no password. This replaces the write half of Q12 (pkg/postgres/querylog_test.go:307; query-log design, "How we'll know it works"), which held that an `Insert` logs nothing.
- N2 `TestBuiltButRefusedLogsOnce`: `Delete` with no condition, and `Insert` of an empty slice, each log one `postgres query failed` line and no `postgres call failed` line, and return a `*callError`.
- N3 `TestTransactionBeginAndCommitLog`: with a fake pool whose `BeginTx` returns a pool that also has `Commit` and `Rollback` (gorm's `ConnPoolBeginner` and `TxCommitter`, gorm interfaces.go:52-61), a begin that fails logs one line; a commit that fails logs one line; each comes back as a `*callError` without the marker; a callback error logs none.
- N4 `TestStatementFailureLogsOnce`: for the six methods of the not-run line, a statement that fails logs `queryLog`'s line and no `postgres call failed` line. `GetOrCreate` at a closed port logs its own `GetOrCreate` line and no `postgres call failed` line.
- Each behaviour's test is seen to fail with the behaviour removed, and the PR lists them.
- A reviewer sees: the tests above, and E5's output from a run against a live Postgres in the PR description.

## Approaches

1. Wrap at the service boundary (picked). Every method returns the wrapper; `Problem` and every other logger become safe for these errors without changing them. Costs a contract change for consumers that read error text.
2. Teach `Controller.Problem` to log an unrecognised error by type only. Closes the one path found, but leaves the values in the error for the next logger, and loses the text of every app error `Problem` logs today.
3. Leave errors alone and keep the BEST_PRACTICES exception. Costs nothing to build; relies on every service author remembering a rule, in a codebase where the default rule says the opposite.

For telling causes apart, gorm's own translation was weighed against `Code`: with `TranslateError` on (gorm gorm.go:63-64, off here), the driver maps a few codes to gorm errors such as `ErrDuplicatedKey` (driver error_translator.go:13, :27), which could be re-exported as `ErrNotFound` is. It replaces the driver's error, so the log's kind would lose the SQLSTATE for those codes, and it covers only the codes the driver maps. `Code` keeps the log as it is and covers every code.

## Delivery

- §1: one PR: pkg/postgres/errors.go, its tests, pkg/postgres/service.go, pkg/postgres/querylog.go (`Trace` sets the mark), pkg/postgres/querylog_test.go (Q12's write case), pkg/postgres/service_test.go (the live cases), pkg/postgres/CLAUDE.md, docs/BEST_PRACTICES.md. It is a minor release for consumers: errors change shape and some condition forms are refused.

## Decisions

- Errors are wrapped, with `Unwrap` kept **(designer's call)**. Why: the second anti-goal; a developer can still reach the driver's error with `errors.As`. Over: dropping the cause, which is safer against a chain printer but makes local debugging a matter of re-running under a debugger. Accepts: code that prints every error in a chain prints the values; "Security" lists what exists on main.
- The wrapper is unexported and has no `Kind()` **(designer's call)**. Why: no goal needs either, and a `Kind()` would hand callers the joined kind, read from text, to branch on. Over: an exported `Error` type with `Kind()`. Accepts: a caller cannot ask "is this from postgres" by type; `Code` and `ErrNotFound` are the surface.
- `ErrNotFound` is returned unwrapped **(designer's call)**. Why: its text is fixed and callers compare against it. Over: wrapping it too, which breaks `==` for no gain. Accepts: one error that is not the wrapper.
- A first string must hold a `?` and be followed by values **(designer's call)**. Why: it turns the two slips a caller makes, a lone key and positional keys, into an error on first use with any ordinary key. Over: refusing only the lone string, which leaves `Find(&trips, idA, idB)` running `idA` as SQL when it holds a space; and a distinct type for the SQL part of a condition, which is sound against every case but changes every call site in every app. Accepts: a static string condition, a numeric string key and the named-argument form are refused and have other spellings; a first string holding a `?` that came from a request still runs.
- `ErrStringCondition` is not logged **(designer's call)**. Why: it fires on the first call of a wrong line of code, and the caller holds it. Over: logging it, which adds a line for a bug tests catch. Accepts: a caller that drops the error sees nothing.
- `Code` does not read a joined error's text **(designer's call)**. Why: a caller branching on a code needs it to be the driver's, and text can be shaped by a value (query-log design, Decisions). Over: reusing `errorKind`'s text match, which could let a value steer the caller's branch. Accepts: a write whose rollback also failed gives `""`.
- The constraint name is left out **(designer's call)**. Why: the non-goal above; an accessor needs pgx as a direct requirement for a need no app has yet. Over: `postgres.Constraint(err)`. Accepts: a caller with two unique indexes on one table imports pgconn.
- Whether `queryLog` logged is carried by a mark in the call's context **(designer's call)**. Why: gorm hands the logger the statement's context and nothing else that ties a `Trace` call to the service call that caused it. Over: a per-call session with its own logger value that records that it logged, which rebuilds the logger on every call; and reading the statement afterwards, which gorm has cleared. Accepts: one gorm session and one small allocation per call.
- The not-run line is one message for every cause **(designer's call)**. Why: the kind already tells a dial error from a failed commit. Over: a message per cause, which needs the service to classify gorm's errors. Accepts: under sampling a rare cause can be dropped while a common one floods ("Scaling").
- `GetOrCreate` keeps its own line and gets no not-run line **(designer's call)**. Why: its line already carries the kind of every failure. Over: adding the not-run line, which logs the same kind twice; and removing its line, a change no goal asks for. Accepts: its failure reads `GetOrCreate`, not `postgres call failed`.
- `Problem` is left alone **(designer's call)**. Why: approach 1 makes its line safe for these errors. Over: approach 2. Accepts: an error from another source that quotes a value is still logged whole.

## Left to the builder

- Whether the six methods share one helper that marks, wraps and logs, or each does it inline.
- Test helper and fake names.

## Design review

Panel: BLD, GOAL, QLT, SCL, INF, SEC, FUN. Why: a full design; it has no screen.

Round 1:
Pre-check: 19 found, 19 fixed
- BLD-1, GOAL-1, QLT-1, SCL-1, FUN-1 (blocking): a `Delete` with no condition builds its SQL, so `queryLog` logs it and the not-run line never fires. Revised: the not-run line's Sources and Applies, N2, package-notes edit 2, and the Decisions entry.
- SEC-1 (blocking): positional string keys still ran the first as SQL. Revised: goal 3, `checkConds` (a first string must hold a `?` and be followed by values), Security, the non-goals, package-notes edits 4 and 5, C1, C2.
- GOAL-2 (blocking): goals 1 and 4 and the §8 rule were absolute against the design's own exceptions. Revised: goals 1 and 4, the success line, the logging rule.
- GOAL-3 (blocking), QLT-6 (note): `Kind()` and the exported type serve no goal. Revised: `callError` is unexported with no `Kind()`; Decisions.
- GOAL-4 (blocking), BLD-3 (note): pkg/postgres/CLAUDE.md:60-62 would stay false. Revised: package-notes edit 3.
- BLD-2, GOAL-5, QLT-4, SCL-2, FUN-4 (note): `GetOrCreate` logged two lines. Revised: it is left out of the not-run line; N4; Decisions.
- BLD-4 (note): the mark was not in Decisions. Revised: added.
- GOAL-6 (note): the constraint name. Revised: a non-goal and a Decisions entry.
- GOAL-7 (note): several string keys. Revised with SEC-1.
- GOAL-8 (note): querylog.go missing from Delivery. Revised.
- QLT-2, SEC-2 (note): the §8 rule overstated. Revised with GOAL-2.
- QLT-3 (note): text matching does not keep working. Revised: Existing callers, Failure and rollback.
- QLT-5 (note): gorm's error translation. Revised: Approaches.
- SCL-3 (note): per-call cost. Revised: Scaling.
- SCL-4 (note): one message under sampling. Revised: goal 4, Scaling, Decisions.
- FUN-2 (note): no double gives an empty result. Revised: E3 split into a unit case and a live case; the section says what CI runs.
- FUN-3 (note): duplicate key checked only by hand. Revised: E5.
- Test note (INF): a local `SQLState()` type in E2. Added.
- Test note (BLD, FUN): N3's fake pool with a failing commit. Added.
- Test note (FUN): `errors.As` still reaches the driver's error. Added to E1.
- Test note (FUN, SCL): an empty-slice `Insert` and an unconditioned `Delete` pin their line. Added to N2.
- Test note (GOAL): a callback error quoting the marker comes back unchanged. Added to E4.
- Test note (SEC): positional strings and a `[]string`. Added to C1 and C2.
- Test note (BLD, QLT, SCL, GOAL): `GetOrCreate` whose find matches nothing and whose create cannot begin. Declined as written: it needs a pool that answers a read and fails a begin; N4's closed-port case holds the same rule (its own line, no not-run line).

Round 2:
Pre-check: 5 found, 5 fixed
