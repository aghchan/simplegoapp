# Postgres errors and conditions

- Size: full
- Status: approved 2026-12-25
- From: docs/superpowers/specs/2026-12-24-postgres-query-log-design.md, Delivery ("Later designs, before thetraveler stores callers' data") and its first, second and fourth non-goals.

Citations of `gorm` are to `gorm.io/gorm@v1.31.2` and of `driver` to `gorm.io/driver/postgres@v1.6.0`, the versions in go.mod:24-25; of `pgconn` to `github.com/jackc/pgx/v5@v5.10.0/pgconn` (go.mod:75). Other paths are this repository at 5e1ebaf.

## What we're building

Three changes to `pkg/postgres`, for every app built on the framework: an error the package produces no longer carries the driver's text, a condition that is a bare string, or has nothing in it, is refused, and a failure that ran no statement gets a log line.

## Why

The query-log design kept callers' values out of the lines `pkg/postgres` writes, and left three holes it named. The error a `Service` method returns still holds the driver's text, which quotes the caller's values, and `Controller.Problem` logs an unrecognised error whole on API requests (pkg/http/http.go:430-436; page requests differ, see "Fit", Other parts), so the values reach the log one layer up. A string passed as a key is run as SQL (gorm statement.go:292-313). A failed begin, or `Transaction`'s own commit, is logged nowhere (query-log design, fourth non-goal). The panel found a fourth hole beside the second: a condition with nothing in it (an empty id list, a zero struct, nil) is run by gorm as no filter, so a read meant for one caller's rows returns everyone's (`checkConds`, Sources). thetraveler will store callers' data, so these close first. Success: with the tests under "How we'll know it works" passing, the four goals' statements hold with the exceptions each goal names.

## Goals, non-goals, anti-goals

- Goal 1: `Error()` of an error that `pkg/postgres` produced holds no bound value and no driver text, so logging it is safe. An error from the app's own model hook counts as the package's: it cannot be told from gorm's, so it is wrapped and logged like one. Two exceptions: an error a `Transaction` callback returned comes back as the callback gave it, and a joined error's kind can hold five characters of the driver's text (query-log design, Decisions).
- Goal 2: callers can still branch on the cause: `errors.Is(err, postgres.ErrNotFound)` holds as before, and `postgres.Code(err)` gives the SQLSTATE. One exception: when a write and its rollback both fail, gorm flattens the cause to text, and `Code` does not give the write's code (`Code`, Does); `""` means unknown, not none.
- Goal 3: in `Find`, `First`, `Page`, `Delete` and `GetOrCreate`, a condition is refused before gorm sees it when its first part is a plain string that does not hold a `?` followed by its values, or when gorm would build no filter from it (nil, a nil pointer, an empty slice or map, a zero struct, an empty or white-space-only `postgres.SQL`, a spread of an empty list). SQL with no value is passed deliberately, as `postgres.SQL`. `GetOrCreate` is stricter: it takes only one struct or one map that gorm builds into equalities on the model's own columns, one per column, since that is all it copies into a new row.
- Goal 4: a `Service` call that fails with a driver or gorm error and no statement logs at least one line with the error's kind. Not covered: `ErrNotFound`, `ErrStringCondition`, `ErrEmptyCondition`, `ErrCreateCondition`, and an error a `Transaction` callback returned. Sampling applies as in the query-log design (Scaling there), so in a flood a line can be dropped.
- Non-goal: what `Controller.Problem` logs for errors from anything but `pkg/postgres`. It keeps logging an unrecognised error whole; that is right for errors whose text is the app's own.
- Non-goal: `pkg/mongo`, whose methods take a filter document and not a condition string (pkg/mongo/service.go:86), and whose errors are a separate question.
- Non-goal: `Page`'s `order` argument, which stays SQL text the caller must own (pkg/postgres/service.go:89-90).
- Non-goal: a first string that is not the app's own literal. A string that is the first element of `conds` is always SQL text; one built from a request value, or a request value that itself holds a `?`, still runs, as does anything the app casts to `postgres.SQL`. The refusal catches the mistake in ordinary use; it is not a parser.
- Non-goal: a spread of a nil list (`var conds []interface{}; Find(&trips, conds...)`). Go cannot tell it from a call with no condition, so it reads every row; the package notes warn about it.
- Non-goal: a struct condition with some fields zero. gorm drops zero fields (gorm statement.go:431), so `Trip{OwnerID: "", Status: "open"}` filters on status alone; only a struct that yields no filter at all is refused. The package notes say to use a map or `"owner_id = ?", id` when a value may be empty.
- Non-goal: the name of the constraint that failed. `Code` tells a unique violation from other failures; a caller that must tell two unique indexes apart reaches the driver's error with `errors.As` and its own pgconn import. This closes the query-log design's BLD-9.
- Non-goal: gorm's named-argument form (`"name = @name"` with `sql.Named`) as a plain string. It is refused, since a value such as an email address holds an `@`; it passes as `postgres.SQL`.
- Anti-goal: a caller that used to detect a cause can no longer do so. `ErrNotFound` must still match, and a unique violation must be tellable from any other failure, outside goal 2's exception.
- Anti-goal: the driver's error becomes unreachable. A developer debugging locally must still be able to get it, deliberately.

## Fit with existing features

**callError** (in pkg/postgres/errors.go, new)
- Is: `type callError struct{ kind string; err error }`, unexported, with `func (this *callError) Error() string` and `func (this *callError) Unwrap() error`.
- Inputs: built only by `wrap` below.
- Does: `Error()` returns `"postgres: " + kind`. `Unwrap()` returns the driver's error.
- Fails: None, because it only holds two values.
- Bounds: the kind is one of `errorKind`'s outputs (Sources): `SQLSTATE <code>`, `context canceled`, `context deadline exceeded`, `SQLSTATE <code>, joined`, or a Go type name.
- Applies: every error a `Service` method returns, except `ErrNotFound`, `ErrStringCondition`, `ErrEmptyCondition`, `ErrCreateCondition` and an error a `Transaction` callback returned (`wrap`, Applies).
- Tests: E1, E2.
- Sources: `errorKind` is pkg/postgres/querylog.go:82-103.

**wrap** (in pkg/postgres/errors.go, new)
- Is: `func wrap(err error) error`.
- Inputs: any error, or nil.
- Does: returns nil for nil; returns `err` unchanged when `err == ErrNotFound`, or when `err` itself is a `*callError` by type assertion; otherwise returns `&callError{kind: errorKind(err), err: err}`. Neither test looks down the chain: gorm can join other text in front of a wrapped `ErrNotFound` (Sources), and that error is wrapped, with `errors.Is` still finding `ErrNotFound` through `Unwrap`.
- Fails: None, because it only inspects and wraps.
- Bounds: None, because it holds no collection.
- Applies: called on the result of `Insert`, `Upsert`, `Delete`, `GetOrCreate`, `Find`, `First`, `Page` and on `Transaction`'s begin and commit errors. Not applied to an error a `Transaction` callback returned: that error is the caller's, and it passes through as given (it is already wrapped if it came from the callback's `tx`).
- Tests: E1, E3, E4, N3.
- Sources: the eight methods are pkg/postgres/service.go:46-101. `ErrNotFound` is gorm's `ErrRecordNotFound` (pkg/postgres/service.go:13), whose text is fixed. gorm joins a second error to a first as `fmt.Errorf("%v; %w", first, second)` (gorm gorm.go:413-417); its own query path adds `ErrRecordNotFound` only when no error is set (gorm scan.go:366-367), so the joined case needs a model hook.

**Code** (in pkg/postgres/errors.go, new)
- Is: `func Code(err error) string`.
- Inputs: any error, or nil.
- Does: returns the five-character SQLSTATE when `errors.As` finds a `SQLState() string` method in the chain; else `""`. It does not read the error's text. For a joined error (query-log design, Fit, `queryLog`) the cause is text, so its code is not returned: `Code` gives `""`, or the rollback's own code when the rollback's error carries one.
- Fails: None, because it only inspects.
- Bounds: None, because it holds no collection.
- Applies: for a caller that must tell causes apart, such as a unique violation, `"23505"`.
- Tests: E2, E5.
- Sources: pgconn's error has `SQLState()` (pgconn errors.go:57-58). Code values: https://www.postgresql.org/docs/16/errcodes-appendix.html, read 2026-12-24.

**SQL**, **ErrStringCondition**, **ErrEmptyCondition**, **ErrCreateCondition** and **checkConds** (in pkg/postgres/errors.go, new)
- Is: `type SQL string`; `var ErrStringCondition = errors.New("postgres: a string condition must be SQL with a ? and its values, as in \"id = ?\", id, or a postgres.SQL")`; `var ErrEmptyCondition = errors.New("postgres: a condition with nothing in it would match every row")`; `var ErrCreateCondition = errors.New("postgres: GetOrCreate takes a struct or a map of column to value")`; and `func (this service) checkConds(model interface{}, conds []interface{}) ([]interface{}, error)`.
- Inputs: the method's model (for `GetOrCreate`, its `result`) and its `conds`; for `GetOrCreate`, its `conditions` argument as a one-element slice.
- Does: with `conds` nil (the caller wrote no condition), returns them unchanged. With `conds` non-nil and empty (the caller spread a list that turned out empty), returns `ErrEmptyCondition`. Otherwise, in order: (1) a first element that is a `string` gives `ErrStringCondition` unless it holds a `?` and at least one more element follows; (2) a first element that is a `SQL` gives `ErrEmptyCondition` when its text is empty or only white space (`strings.TrimSpace` leaves nothing), whatever follows (gorm would build `"" = value` from an empty one with a value after it, gorm statement.go:315-316), and is otherwise converted to `string` in a copy of `conds`, whatever follows; (3) a first element that is a nil pointer, by reflection, gives `ErrEmptyCondition`; (4) the result is decided by outcome, not shape: on a fresh session's statement for the model (`this.db.Session(&gorm.Session{}).Model(model).Statement`, after its `Parse(model)`), `BuildCondition(conds[0], conds[1:]...)` is asked what it would build, and no expressions gives `ErrEmptyCondition`. When `Parse` fails, step 4 is skipped, and so are `GetOrCreate`'s rules (a) to (c), and the call fails in gorm as it would have. `GetOrCreate` differs: in place of steps 1 and 2, a condition that is a `string` or a `SQL` gives `ErrEmptyCondition` when it is empty or only white space, as in step 2, and `ErrCreateCondition` otherwise; then it runs steps 3 and 4, and then returns `ErrCreateCondition` unless all three hold: (a) the condition, after following pointers, is a struct or a map by reflection; (b) every expression built is a `clause.Eq`, or a `clause.AndConditions` holding only those; (c) each `Eq` names a column, as a `clause.Column` or a `string`, that the parsed model's `Schema.LookUpField` finds, no field is named twice, and its value is one value, not a list: a slice or array value is refused unless it is a `driver.Valuer` (`uuid.UUID`) or its elements are bytes (a `[]byte` or `json.RawMessage` struct field). Rule (b) comes first, so a `[]byte` or `json.RawMessage` that is a `map[string]interface{}` value is refused: gorm builds an `IN` over its bytes there. The method returns the error before running anything, and otherwise passes gorm the returned slice.
- Fails: the caller gets one of the three errors. Nothing is logged: each is a programming error or an empty input the caller sees at once, and no text holds a value.
- Bounds: one extra session, statement and condition build per call that has conditions; no statement is run.
- Applies: `Find`, `First`, `Page`, `Delete`; and `GetOrCreate`, which takes one condition. On a miss gorm fills the new row only from equality conditions (gorm finisher_api.go:258-275), so any other condition would insert a row that does not match it, again on every call. It also copies an equality only when it finds the column among the model's fields, and a second equality on a field overwrites the first. It therefore accepts a struct with a value, a pointer to one, and a map of the model's column to a single value or nil; what it refuses, and with which error, is in Does (the `GetOrCreate` rules) and pinned by C5. A call with no conditions at all (`Find(&trips)`) is the caller asking for every row and passes; so does a spread of a nil slice (the non-goal on it). Refused as a string: a lone string, numeric or not; gorm's `"column", value` form; string keys passed positionally (`Find(&trips, idA, idB, idC)`), unless the first holds a `?`; the `@name` form as a plain string. Refused as empty, being everything gorm builds no filter from: nil; a nil pointer of any type; an empty or nil slice, or a pointer to one; an empty map; a zero struct, or a slice of them; a struct whose only set fields are not columns; an invalid `sql.NullString{}`; a spread of an empty non-nil list; and, by step 2, a `postgres.SQL` that is empty or only white space, whatever follows it. Not caught: a slice holding a nil pointer (`[]*Trip{nil}`) panics inside gorm (gorm statement.go:445, in schema/field.go:461; dry-run probe of 2026-12-25), in step 4 as it does today in the call itself. Passes: `"id = ?", id`; `"id IN ?", ids` (an empty `ids` matches nothing); a struct or map with a value; a zero struct followed by the columns to compare (`Trip{}, "owner_id"`), which gorm builds as a filter; a number; a non-empty `[]string` of keys, which gorm binds as values; `postgres.SQL("deleted_at IS NOT NULL")`.
- Tests: C1, C2, C3, C4, C5, N1 (the skipped step 4).
- Sources: gorm runs a first string as the `WHERE` clause when it is alone, when it holds a `?` and arguments follow, when it holds an `@` and arguments follow, or when it holds a space (gorm statement.go:292-313); with exactly one argument and none of those it builds `column = value` (:315-316); otherwise the strings are read as keys. It type-asserts `string` (:293), so a `SQL` value must be converted before gorm sees it. For nil it adds nothing (:324-325). Dry-run probes by the security and goals lenses on 2026-12-24: `Find(&ts, "1=1 OR id = ?", "b-uuid")` built `WHERE 1=1 OR id = $1`; a `[]string` with values built `IN ($1,$2)`; `Find(&ts, []string{})`, a nil `[]string`, a zero struct, an empty map and a nil first element each built `SELECT * FROM "trips"` with no `WHERE`; `"id IN ?", []string{}` built `WHERE id IN (NULL)`; `Find(&trips, "name", "bob")` built `WHERE "name" = $1`; a typed nil struct pointer, `&[]string{}`, `[]Trip{{}}` and `postgres.SQL("")` each built no `WHERE`, and `Trip{}, "owner_id"` built `WHERE "trips"."owner_id" = $1`. The author's probe of step 4 on 2026-12-24, on a dry-run gorm with this driver: `BuildCondition` returned no expressions for a zero struct, a typed nil pointer, `&[]string{}`, `[]Trip{{}}`, `""`, a struct with only a `gorm:"-"` field set, an empty map and nil; and one expression for `Trip{}, "owner_id"`, a struct with a value and a pointer to one, `"id = ?", v`, `[]string{"a"}`, `10`, `"id IN ?", []string{}`, `"deleted_at IS NOT NULL"` and a map with a nil value. The author's second probe that day, of what each `GetOrCreate` form builds: a struct with one value, a pointer to one, a map with one value and a map with a nil value each built a `clause.Eq`; a struct or map with two values a `clause.AndConditions`; a map holding a list, `10`, `[]string{"a"}` and `"10"` a `clause.IN`; `"1=1"` a `clause.Expr`; `""` nothing. The author's third probe that day: `map[string]interface{}{"trips.owner_id": "a"}` and `{"nope": "a"}` each built a `clause.Eq` whose column `LookUpField` does not find; `[]Trip{{OwnerID: "a"}, {OwnerID: "b"}}` and `map[string]interface{}{"owner_id": "a", "OwnerID": "b"}` each built a `clause.AndConditions` of two `Eq` on one field; `map[interface{}]interface{}{"owner_id": []string{"a", "b"}}` built a `clause.Eq` with a string column and a `[]string` value; a struct with a `[]byte` field set built a `clause.Eq` with a `[]uint8` value; a pointer to a map built a `clause.IN`; `Trip{}, "nope"` built a `clause.IN`. gorm's `Eq` writes `IN (…)` for a `[]string`, `[]int` or `[]interface{}` value and binds any other value as one (gorm clause/expression.go:236-262), and it keeps a slice or array that is a `driver.Valuer` as an `Eq` in a map (gorm statement.go:391). Probes by the goals, security and builder lenses on 2026-12-24: a `uuid.UUID` field or map value built a `clause.Eq` holding the array, and `FirstOrCreate` copied it into the new row; an unconverted `SQL("")` built a `clause.IN` on the primary key; `map[string]interface{}{"hash": []byte("ab")}` and the same with a `json.RawMessage` built a `clause.IN` (gorm statement.go:384-403), where the same `[]byte` in a struct field built a `clause.Eq`. `BuildCondition` is gorm statement.go:292; it calls `Value()` on a `driver.Valuer` argument before any nil test (:327-328), which is why step 3 comes first: the security lens's probe on 2026-12-24 saw a nil `*sql.NullString` panic there.

**The not-run line** (in pkg/postgres/service.go and pkg/postgres/querylog.go, changed)
- Is: one log line, `postgres call failed` at error, with the key `error` holding `errorKind(err)`; and an unexported context key whose value is a `*bool`, the call's "logged" mark.
- Inputs: the error a gorm call returned, and the mark.
- Does: each of `Insert`, `Upsert`, `Delete`, `Find`, `First` and `Page` runs its gorm call on `this.db.WithContext(ctx)`, `ctx` carrying a fresh mark. `queryLog.Trace` sets the mark found in its context when it logs a failed line. After the call, when the error is not nil, is not `ErrNotFound` itself (`wrap`, Does) and the mark is unset, the method logs the not-run line. In `Transaction`, the line is logged when the begin fails (the callback never ran) or the commit fails (the callback returned nil and gorm's `Transaction` returned an error).
- Fails: None, because it only logs.
- Bounds: at most one not-run line per failed call; sampled as every line (query-log design, Scaling).
- Applies: not when `queryLog` logged the failure; not for `ErrStringCondition`, `ErrEmptyCondition` or `ErrCreateCondition` (their Fails); not for a callback's error (`wrap`, Applies); not in `GetOrCreate`, whose own line already carries the kind of any failure (pkg/postgres/service.go:66-78), so that method logs its line alone when no statement ran and its line plus `queryLog`'s when one did, as today.
- Tests: N1, N2, N3, N4, N5.
- Sources: gorm calls its logger only for a statement it built, with the statement's context (gorm callbacks.go:139-146), and clears the statement afterwards (gorm callbacks.go:149-150), so the result cannot say whether one ran. `WithContext` returns a session bound to the context (gorm gorm.go:363-365). A failed begin sets the error with no statement (gorm callbacks/transaction.go:7-17). `Transaction` returns a begin or commit error directly (gorm finisher_api.go:657-671). A `Delete` with no condition is not such a failure: gorm builds its SQL (gorm callbacks/delete.go:151) before refusing it (:154), so `queryLog` logs it, as four lenses' probes on 2026-12-24 showed (`postgres query failed`, sql `DELETE FROM "trips"`, kind `*errors.errorString`); an `Insert` of an empty slice is logged the same way: the error is set while the values are converted (gorm callbacks/create.go:279), inside the statement's build (:70-72).

**The logging rule** (in docs/BEST_PRACTICES.md §8, changed)
- Is: the exception at :624-629 is replaced by: "An error `pkg/postgres` produced reads `postgres: <kind>`, or is `ErrNotFound`, `ErrStringCondition`, `ErrEmptyCondition` or `ErrCreateCondition`, and is safe to log. `pkg/postgres` has already logged a driver failure with its kind, so log your own line for what you know beyond that. An error your own `Transaction` callback returned comes back as you wrote it: it is as safe as you made it."
- Inputs: None, because it is prose.
- Does: removes the ban on logging these errors; the section's default (:622-623) applies to them again.
- Fails: None, because it is prose.
- Bounds: None, because it is prose.
- Applies: to code that calls `postgres.Service`.
- Tests: None, because it is prose; E1, E4 and N1 to N4 hold the facts it states.
- Sources: docs/BEST_PRACTICES.md:622-629.

**The package notes** (in pkg/postgres/CLAUDE.md, changed)
- Is: five edits, to four bullets and one sentence.
  1. Logging, the sentence at :36-37 that a returned error still carries the driver's text, becomes: "A returned error reads `postgres: <kind>`, or is `ErrNotFound`, `ErrStringCondition`, `ErrEmptyCondition` or `ErrCreateCondition`; the driver's error is behind `errors.As`, for local debugging, and `postgres.Code(err)` gives its SQLSTATE; `\"\"` means unknown, not none (a write whose rollback also failed loses its code). An error a `Transaction` callback returned comes back as given; one from a model hook is wrapped like any other."
  2. Logging, the bullet at :51-55 on a failed begin and `Transaction`'s commit, becomes: "A begin that fails (the default transaction of `Insert`, `Upsert` and `Delete`, or `Transaction`) and `Transaction`'s own commit ran no statement; they log `postgres call failed` with the kind. A `Delete` with no condition, and an `Insert` of an empty slice, are logged as failed statements. A failed commit of a default transaction is logged with its statement."
  3. Logging, the bullet at :60-62 on Postgres being unreachable, becomes: "When Postgres cannot be reached, a read logs a failed line and a write logs `postgres call failed`, both with kind `*pgconn.ConnectError`."
  4. Contracts, :84-85: "PK values" becomes "a number, or a non-empty `[]string` of keys", and the bullet gains: "A condition gorm would build no filter from (nil, a nil pointer, an empty slice or map, a zero struct, an empty or white-space-only `postgres.SQL`) is refused with `ErrEmptyCondition`, and so is a spread of an empty list; build the list with `var conds []interface{}` only when no condition is meant, since a nil spread reads every row. A struct drops its zero fields, so when a value may be empty use a map or `\"owner_id = ?\", id`."
  5. Contracts, the bullet at :86-89 on a lone string, becomes: "A string that is the first element of `conds` is always SQL text and must be a literal of yours. It is refused with `ErrStringCondition` unless it holds a `?` and its values follow: pass a string key as `\"id = ?\", id` and several as `\"id IN ?\", ids`, never positionally or as `\"id\", id`. SQL with no value is `postgres.SQL(\"deleted_at IS NOT NULL\")`; never cast a request value to it. `GetOrCreate` takes one struct or one map of the model's columns to one value each, and refuses anything else with `ErrCreateCondition` (a list of structs, a list of values as a map value, a `[]byte` as a map value where a struct is needed, a column the model does not have or names twice), or with `ErrEmptyCondition` when it holds nothing, a white-space-only string or `postgres.SQL` included: it copies only such equalities into the row it creates. The refusal catches the slip, not an attack: a first string built from a request value still runs."
- Inputs: None, because it is prose.
- Does: describes the behaviour above.
- Fails: None, because it is prose.
- Bounds: None, because it is prose.
- Applies: to readers extending or calling the package.
- Tests: None, because it is prose.
- Sources: pkg/postgres/CLAUDE.md:36-37, :51-55, :60-62, :84-89.

Other parts:

- `RunMigrations` returns nothing (pkg/postgres/service.go:103-110) and is unchanged.
- Existing callers: main has none outside `pkg/postgres`, `pkg/mongo` and tests that passes a condition (`grep -rnE "\.(Find|First|Page|Delete|GetOrCreate)\(" --include=*.go .` on 2026-12-24, leaving out `_test.go`, `pkg/postgres/` and `pkg/mongo/`, finds nothing); `app.runMigrations` (app/app.go:114-116) is untouched. A consuming app that called `errors.As` for a pgconn type still can. One that matched on an error's text must change ("Failure and rollback").
- `Controller.logTypeOnly` (pkg/http/http.go:280-291) logs an error's Go type on page requests; for a database failure that value becomes `*postgres.callError` where it was the driver's type. The cause stays on `pkg/postgres`'s own line, and `pkg/mcp`'s `error_types` still shows the driver's type ("Security").
- Duplication: `pkg/mongo` already refuses an empty filter (`ErrNoFilter` and `validateFilter`, pkg/mongo/service.go:26, :74-84). It is unexported and checks a nil or empty map or slice by shape, which misses what gorm treats as empty (a zero struct, a typed nil pointer), so `checkConds` asks gorm and the two stay apart.
- Duplication: `Code` and `errorKind` both look for `SQLState()`. `errorKind` also names non-driver errors and reads joined text for the log; `Code` gives callers only a code found by type. They stay apart.

## API contract

None: no public endpoint changes. `Controller.Problem` already answers an unrecognised error with a generic 500 and no text (pkg/http/apierror/apierror.go:57-61).

## Data model and migrations

None: no table, column or index changes.

## Scaling

No request rate is set for the framework; the cost below is per call at any rate. Per call with conditions: the extra session and build in `checkConds`, Bounds; the build is flat for a `?` string and linear in the values of a key list, a slice of structs or a map holding a list, as gorm's own build is. Per call: `WithContext` makes one gorm session (a copy of gorm's config and a cloned statement, gorm gorm.go:363-365), plus one context value and one `bool`. Per failed call: one wrapper, and at most one log line where there was none. These are allocations only: no new query, lock, loop or outbound call. In a flood of failures the lines are capped by the logger's sampling, by level and message (query-log design, Scaling), which is what gives first: every not-run cause shares one message, so a rare kind can be sampled out while a common one floods.

## Infrastructure and dependencies

None: no new library, config key or secret. `Code` finds the SQLSTATE through a method, so pgx stays an indirect requirement (go.mod:75); the tests build their driver error from a local type with `SQLState()` for the same reason.

## Security

- What an error the package produced can say is bounded (`callError`, Applies and Bounds), with goal 1's two exceptions.
- `Unwrap` still reaches the driver's error ("Decisions", first entry). What prints an error on main prints the outer text only: `%v` and `%s` call `Error()` (https://pkg.go.dev/fmt, "Printing", read 2026-12-24), `Controller.Problem` logs the outer error (pkg/http/http.go:430-436), and `pkg/mcp`'s `errorTypes` walks the chain printing types (pkg/mcp/errors.go:45-62). `grep -rn "Unwrap()" --include=*.go .` on 2026-12-24 finds no other chain walker outside generated code and `pkg/mcp`.
- The refusal narrows the injection path the query-log design documented (pkg/postgres/CLAUDE.md:86-89); it does not remove it. Closed: a lone string key, whatever it holds, and string keys passed positionally unless the first holds a `?` (`checkConds`, Does). What stays open is in the non-goals on `Page`'s `order` and on a first string that is not the app's own literal, and is documented (`The package notes`, edit 5).
- A condition gorm would build no filter from no longer reads the whole table: the check asks gorm itself, so it holds for shapes nobody listed (`checkConds`, Does). What stays open is the non-goal on a struct with some fields zero, and a spread of a nil list (`checkConds`, Applies), both documented in edit 4.
- `Code` cannot be steered by a value (`Code`, Does).
- No route, caller, secret or stored personal data is added.

## Failure and rollback

- Postgres unreachable: a read logs `queryLog`'s failed line as today; a write now logs `postgres call failed` with kind `*pgconn.ConnectError`, where it logged nothing before (`The package notes`, edit 3). Both return `postgres: *pgconn.ConnectError`.
- A consumer that compared an error's text, or the error itself with `==` or a type assertion, changes behaviour and must move to `Code`, `errors.Is` or `errors.As`. That holds for a driver's error, a context error, a gorm error other than `ErrNotFound`, and an error from the app's own model hook, whose text also leaves what `Controller.Problem` logs. `ErrNotFound` is not affected (`wrap`, Does).
- A consumer that passed a refused condition form gets `ErrStringCondition` or `ErrCreateCondition` on first use, or `ErrEmptyCondition` on the call whose input is empty (`checkConds`, Does).
- Rollback is reverting the PR; no data or schema is involved. An app on a tag that holds the change goes back by pinning the tag before it.

## How we'll know it works

Tests run in CI unless marked live; live tests sit in pkg/postgres/service_test.go and skip without Postgres on :5434 (pkg/postgres/service_test.go:21-24), which CI does not start (.github/workflows/ci.yml:21 runs `go test` with no service).

- E1 `TestErrorsCarryNoDriverText`: through the failing pool of pkg/postgres/querylog_test.go:171-189, each of `Insert`, `Upsert`, `Delete`, `Find`, `First`, `Page` and `GetOrCreate` returns an error whose `Error()` is `postgres: <kind>` and does not hold the marker; the pool returns a sentinel, and `errors.Is` on the result still finds it.
- E2 `TestCode`: an error from a local type with `SQLState()` returning `"23505"`, wrapped, gives `Code` `"23505"` and `Error()` `postgres: SQLSTATE 23505`; a wrapped plain error gives `""`; a joined error whose text holds a code gives `""`; `fmt.Errorf("%v; %w", cause, rollback)` whose `rollback` has `SQLState()` gives the rollback's code; nil gives `""`.
- E3 `TestNotFoundPassesThrough`: `wrap(ErrNotFound)` is equal to `ErrNotFound`; `wrap(fmt.Errorf("%v; %w", marker, ErrNotFound))` does not show the marker and still matches by `errors.Is`. With a gorm callback registered before `gorm:query` on the test's database that adds `ErrRecordNotFound`, `First` returns an error equal to `ErrNotFound` and no line is logged. Live: `First` on no row does the same.
- E4 `TestTransactionErrors`: on N3's pool, a callback error that quotes the marker comes back unchanged; an error from the callback's `tx` comes back as one `*callError`, not two deep, and that `tx`'s statement went to the transaction's pool, not the root one.
- E5 `TestDuplicateKeyCode` (live): a second `Insert` of the same `testRecord.Name` (unique, pkg/postgres/service_test.go:14) returns `postgres: SQLSTATE 23505` with `Code` `"23505"`.
- C1 `TestStringConditionRefused`: each of `Find`, `First`, `Page` and `Delete` returns `ErrStringCondition` for `"1=1"`, `""`, `"  "`, `"id = ?"` with nothing after it, `"1=1 --?"` with nothing after it, `"10"`, `"a", "b"`, `"a", "b", "c"`, `"1=1 or 1 = 1 --", "b"` and `"name = @n", sql.Named("n", "x")`. The pool sees no statement and nothing is logged.
- C2 `TestConditionFormsStillPass`: through `Find`, `First`, `Page` and `Delete`, `"id = ?", v`, `"id IN ?", []string{…}`, a struct, a map, an int and a non-empty `[]string` reach the pool, the `[]string` as bound values; `"1=1 OR id = ?", v` also reaches it as SQL, which pins the documented limit. `Find` with no conditions, and with a nil list spread, reaches the pool, and `Trip{}, "owner_id"` reaches it with a `WHERE` on that column; `Trip{}, "nope"` never reaches it without a `WHERE`. A map key holding a double quote and SQL reaches it quoted as one identifier.
- C3 `TestEmptyConditionRefused`: each of `Find`, `First`, `Page` and `Delete` returns `ErrEmptyCondition` for nil, `[]string{}`, a nil `[]string`, `&[]string{}`, an empty map, a zero struct, a pointer to one, a typed nil struct pointer, `[]Trip{{}}`, a struct with only a `gorm:"-"` field set, an invalid `sql.NullString{}`, a nil `*string`, a nil `*sql.NullString`, `postgres.SQL("")`, `postgres.SQL("  ")`, `postgres.SQL("\t\n")`, `postgres.SQL("")` followed by a value, `[]byte{}`, `time.Time{}`, a pointer to a nil pointer, `[]*Trip{&Trip{}}`, two zero structs and a spread of an empty non-nil `[]interface{}`; none panics, the pool sees no statement and nothing is logged.
- C4 `TestSQLCondition`: through each of `Find`, `First`, `Page` and `Delete`, `postgres.SQL("deleted_at IS NOT NULL")` alone, and `postgres.SQL("name = @n"), sql.Named("n", "x")`, reach the pool with that text in the `WHERE`.
- C5 `TestGetOrCreateConditions`: `GetOrCreate` returns `ErrCreateCondition` for `"1=1"`, `"10"`, `postgres.SQL("a = 1")`, `10`, `[]string{"a"}`, a `map[string]interface{}` and a `map[interface{}]interface{}` holding a list, `[]Trip{{OwnerID: "a"}, {OwnerID: "b"}}`, a pointer to a map, and maps keyed `"trips.owner_id"`, `"nope"`, and both `"owner_id"` and `"OwnerID"`, and `map[string]interface{}{"hash": []byte("ab")}`; `ErrEmptyCondition` for nil, `""`, `"  "`, `postgres.SQL("")`, `postgres.SQL("  ")`, a zero struct, a typed nil struct pointer and an empty map; in each case the pool sees no statement and nothing is logged, its own `GetOrCreate` line included. A struct with one value, one with two, a pointer to one, a struct with a `[]byte` field set, a struct and a map with a `uuid.UUID` value, and a map with a value or a nil value reach the pool. On a model gorm cannot parse, a struct condition returns gorm's error and nothing panics. Live: on a miss, the row inserted holds the condition's values for a struct, a map, a struct with a `[]byte` field and a `uuid.UUID` condition, and a second call finds it.
- N1 `TestCallFailedLine`: each of `Insert`, `Upsert` and `Delete` (with a condition) at a closed port logs one `postgres call failed` line with kind `*pgconn.ConnectError` and no password; `Find`, `First` and `Page` on a model gorm cannot parse, each given a condition so that `checkConds` skips its step 4, each log one line whose message is `postgres call failed` (counted by message) and return a `*callError`. This replaces the write half of Q12 (pkg/postgres/querylog_test.go:307; query-log design, "How we'll know it works"), which held that an `Insert` logs nothing.
- N2 `TestBuiltButRefusedLogsOnce`: on a pool whose begin does not fail, `Delete` with no condition, and `Insert` of an empty slice, each log one `postgres query failed` line and no `postgres call failed` line, and return a `*callError`.
- N3 `TestTransactionBeginAndCommitLog`: with a fake pool whose `BeginTx` returns a pool that also has `Commit` and `Rollback` (gorm's `ConnPoolBeginner` and `TxCommitter`, gorm interfaces.go:52-61), a begin that fails logs one line; a commit that fails logs one line; each comes back as a `*callError` without the marker; a callback error logs none, in an outer `Transaction` and in one nested inside it.
- N4 `TestStatementFailureLogsOnce`: for the six methods of the not-run line, a statement that fails logs `queryLog`'s line and no `postgres call failed` line. `GetOrCreate` at a closed port logs its own `GetOrCreate` line and no `postgres call failed` line. With a fake pool whose `Commit` fails and a model with no returned column, `Insert`, `Upsert` and `Delete` each log one `postgres query failed` line, no `postgres call failed` line, and return a `*callError`.
- N5 `TestHookErrorIsWrapped`: a `BeforeCreate` hook error quoting the marker makes `Insert` return `postgres: <kind>` without it and log one `postgres call failed` line.
- Each behaviour's test is seen to fail with the behaviour removed, and the PR lists them.
- A reviewer sees: the tests above, and the output of E5 and of E3's and C5's live cases from a run against a live Postgres in the PR description.

## Approaches

1. Wrap at the service boundary (picked). Every error `callError` applies to (its Applies) comes back as the wrapper; `Problem` and every other logger become safe for these errors without changing them. Costs a contract change for consumers that read error text.
2. Extend `Controller.logTypeOnly`, which page requests use today, to every request, so `Problem` logs an unrecognised error by type only. Closes the one path found, but leaves the values in the error for the next logger, and loses the text of every app error `Problem` logs today.
3. Leave errors alone and keep the BEST_PRACTICES exception. Costs nothing to build; relies on every service author remembering a rule, in a codebase where the default rule says the opposite.

For telling causes apart, gorm's own translation was weighed against `Code`: with `TranslateError` on (gorm gorm.go:63-64, off here), the driver maps a few codes to gorm errors such as `ErrDuplicatedKey` (driver error_translator.go:13, :27), which could be re-exported as `ErrNotFound` is. It replaces the driver's error, so the log's kind would lose the SQLSTATE for those codes, and it covers only the codes the driver maps. `Code` keeps the log as it is and covers every code.

## Delivery

- §1: one PR: pkg/postgres/errors.go, its tests, pkg/postgres/service.go, pkg/postgres/querylog.go (`Trace` sets the mark), pkg/postgres/querylog_test.go (Q12's write case), pkg/postgres/service_test.go (the live cases), pkg/postgres/CLAUDE.md, docs/BEST_PRACTICES.md. It is a minor release for consumers: errors change shape, some condition forms are refused, and `SQL`, `Code` and three errors are added.

## Decisions

- Errors are wrapped, with `Unwrap` kept **(designer's call)**. Why: the second anti-goal; a developer can still reach the driver's error with `errors.As`. Over: dropping the cause, which is safer against a chain printer but makes local debugging a matter of re-running under a debugger. Accepts: code that prints every error in a chain prints the values; "Security" lists what exists on main.
- The wrapper is unexported and has no `Kind()` **(designer's call)**. Why: no goal needs either, and a `Kind()` would hand callers the joined kind, read from text, to branch on. Over: an exported `Error` type with `Kind()`. Accepts: a caller cannot ask "is this from postgres" by type; `Code` and `ErrNotFound` are the surface.
- A `Transaction` callback's error is returned as given **(designer's call)**. Why: it is the app's own error, and the app branches on it and wrote its text. Over: wrapping any callback error that is not already the wrapper, which keeps goal 1 whole but hides the app's text and breaks its `==`. Accepts: goal 1's first exception.
- A model hook's error is wrapped **(designer's call)**. Why: it comes back from gorm like gorm's own, with nothing to tell them apart. Over: leaving hooks out of the design. Accepts: a hook's error text is behind `errors.As`, and a hook that fails before a statement logs `postgres call failed`.
- `ErrNotFound` is returned unwrapped **(designer's call)**. Why: its text is fixed and callers compare against it. Over: wrapping it too, which breaks `==` for no gain. Accepts: `ErrNotFound` is one more error callers meet that is not the wrapper.
- A plain first string must hold a `?` and be followed by values **(designer's call)**. Why: it turns the slips a caller makes, a lone key and positional keys, into an error on first use with any ordinary key. Over: refusing only the lone string, which leaves `Find(&trips, idA, idB, idC)` running `idA` as SQL when it holds a space; and requiring `postgres.SQL` for every SQL condition, which is sound against every case but changes every call site in every app. Accepts: a numeric string key, gorm's `"column", value` form (written `"column = ?", value` or as a map), a static string and the named-argument form are refused as plain strings; a first string holding a `?` that came from a request still runs.
- SQL with no placeholder is passed as `postgres.SQL` **(designer's call)**. Why: `deleted_at IS NOT NULL` or `ends_at > starts_at` has no map spelling and callers may not import gorm (pkg/postgres/CLAUDE.md:5-6); a named type makes the caller say the text is SQL, and a cast of a request value is visible in review. Over: a dummy placeholder (`"deleted_at IS NOT NULL AND ?", true`), which works but teaches a trick. Accepts: one more exported name, a cast is an escape hatch, and `GetOrCreate` does not take it.
- `GetOrCreate` takes only one struct or map that gorm builds into equalities on the model's columns, one per column **(designer's call)**. Why: any other condition inserts a row that does not match (`checkConds`, Applies). Over: refusing strings and `SQL` alone, which applies the reason to one form of several; checking the built expressions alone, which a list of structs and a qualified key pass; and documenting it. Accepts: a third error; a caller that looked a row up by key through `GetOrCreate` uses `First` and `Insert`; a map key the model does not have is refused here, where today Postgres refuses it.
- A condition gorm would build no filter from is refused, decided by asking gorm **(designer's call)**. Why: gorm runs it as no filter, so an empty id list from a request would read every user's rows; and a list of empty shapes kept missing one (a typed nil pointer, a pointer to an empty slice, a slice of zero structs, an empty `SQL`), where gorm's own answer cannot. Over: documenting it; and a hand-written list of shapes. Accepts: the condition is built twice; a caller that wants every row passes no condition; a struct with only some fields zero and a spread of a nil list are not caught.
- White space counts as empty for a `string` or `SQL` condition in `GetOrCreate` too, as in `checkConds` step 2 **(owner)**: delegated 2026-12-25, answering BLD-14; both sentinels refuse before gorm, and one rule for both paths is the one a caller can remember.
- `wrap` passes `ErrNotFound` only by identity **(designer's call)**. Why: text joined in front of it would otherwise leave unwrapped. Over: `errors.Is`. Accepts: None; `errors.Is` still matches through `Unwrap`.
- `ErrStringCondition`, `ErrEmptyCondition` and `ErrCreateCondition` are not logged **(designer's call)**. Why: the first and third fire on the first call of a wrong line of code, the second on an empty input, and the caller holds each. Over: logging them, which adds a line for what the caller already has. Accepts: a caller that drops the error sees nothing.
- `Code` does not read a joined error's text **(designer's call)**. Why: a caller branching on a code needs it to be the driver's, and text can be shaped by a value (query-log design, Decisions). Over: reusing `errorKind`'s text match, which could let a value steer the caller's branch. Accepts: a write whose rollback also failed gives `""` or the rollback's own code (goal 2's exception).
- The constraint name is left out **(designer's call)**. Why: the non-goal above; an accessor needs pgx as a direct requirement for a need no app has yet. Over: `postgres.Constraint(err)`. Accepts: a caller with two unique indexes on one table imports pgconn.
- Whether `queryLog` logged is carried by a mark in the call's context **(designer's call)**. Why: gorm hands the logger the statement's context and nothing else that ties a `Trace` call to the service call that caused it. Over: a per-call session with its own logger value that records that it logged, which rebuilds the logger on every call; and reading the statement afterwards, which gorm has cleared. Accepts: the per-call cost in "Scaling".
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
- BLD-1 a `Delete` with no condition builds its SQL, so `queryLog` logs it and the not-run line never fires: revised Fit with existing features, How we'll know it works, Decisions
- GOAL-1 a `Delete` with no condition builds its SQL, so `queryLog` logs it and the not-run line never fires: revised Fit with existing features, How we'll know it works, Decisions
- QLT-1 a `Delete` with no condition builds its SQL, so `queryLog` logs it and the not-run line never fires: revised Fit with existing features, How we'll know it works, Decisions
- SCL-1 a `Delete` with no condition builds its SQL, so `queryLog` logs it and the not-run line never fires: revised Fit with existing features, How we'll know it works, Decisions
- FUN-1 a `Delete` with no condition builds its SQL, so `queryLog` logs it and the not-run line never fires: revised Fit with existing features, How we'll know it works, Decisions
- SEC-1 positional string keys still ran the first as SQL: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Security
- GOAL-2 goals 1 and 4 and the §8 rule were absolute against the design's own exceptions: revised Why, Goals, non-goals, anti-goals, Fit with existing features
- GOAL-3 `Kind()` and the exported type serve no goal: revised Fit with existing features, Decisions
- QLT-6 `Kind()` and the exported type serve no goal: revised Fit with existing features, Decisions
- GOAL-4 pkg/postgres/CLAUDE.md:60-62 would stay false: revised Fit with existing features
- BLD-3 pkg/postgres/CLAUDE.md:60-62 would stay false: revised Fit with existing features
- BLD-2 `GetOrCreate` logged two lines: revised Fit with existing features, How we'll know it works, Decisions
- GOAL-5 `GetOrCreate` logged two lines: revised Fit with existing features, How we'll know it works, Decisions
- QLT-4 `GetOrCreate` logged two lines: revised Fit with existing features, How we'll know it works, Decisions
- SCL-2 `GetOrCreate` logged two lines: revised Fit with existing features, How we'll know it works, Decisions
- FUN-4 `GetOrCreate` logged two lines: revised Fit with existing features, How we'll know it works, Decisions
- BLD-4 the mark was not in Decisions: revised Decisions
- GOAL-6 the constraint name: revised Goals, non-goals, anti-goals, Decisions
- GOAL-7 several string keys: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Security
- GOAL-8 querylog.go missing from Delivery: revised Delivery
- QLT-2 the §8 rule overstated: revised Why, Goals, non-goals, anti-goals, Fit with existing features
- SEC-2 the §8 rule overstated: revised Why, Goals, non-goals, anti-goals, Fit with existing features
- QLT-3 text matching does not keep working: revised Fit with existing features, Failure and rollback
- QLT-5 gorm's error translation: revised Approaches
- SCL-3 per-call cost: revised Scaling
- SCL-4 one message under sampling: revised Goals, non-goals, anti-goals, Decisions, Scaling
- FUN-2 no double gives an empty result: revised How we'll know it works
- FUN-3 duplicate key checked only by hand: revised How we'll know it works
Test note: a local `SQLState()` type in E2: added How we will know it works
Test note: N3's fake pool with a failing commit: added How we will know it works
Test note: `errors.As` still reaches the driver's error: added E1
Test note: an empty-slice `Insert` and an unconditioned `Delete` pin their line: added N2
Test note: a callback error quoting the marker comes back unchanged: added E4
Test note: positional strings and a `[]string`: added C1, C2
Test note: `GetOrCreate` whose find matches nothing and whose create cannot begin: declined: it needs a pool that answers a read and fails a begin; N4's closed-port case holds the same rule (its own line, no not-run line)

Round 2:
Pre-check: 5 found, 5 fixed
SCL clear on revision 2.
- SEC-3 an empty `[]string` of keys, a zero struct, an empty map or nil ran as no filter: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Decisions, Security
- GOAL-9 goal 2 and its anti-goal were absolute against `Code` on a joined error: revised Goals, non-goals, anti-goals, Fit with existing features
- BLD-5 `Code` on a joined error can give the rollback's code: revised Fit with existing features, How we'll know it works, Decisions, Security
- QLT-7 `Code` on a joined error can give the rollback's code: revised Fit with existing features, How we'll know it works, Decisions, Security
- SEC-4 `wrap` let joined text through with `ErrNotFound` in the chain: revised How we'll know it works, Decisions
- GOAL-10 gorm's `"column", value` form is refused unlisted: revised Fit with existing features, How we'll know it works, Decisions
- GOAL-11 static conditions had no spelling: revised Fit with existing features, How we'll know it works, Decisions
- FUN-5 C1 gave `GetOrCreate` argument lists it cannot take: revised Fit with existing features, How we'll know it works
- FUN-6 the not-run line was tested for `Insert` only: revised How we'll know it works
- FUN-7 `ErrNotFound`'s silence was proven only live: revised How we'll know it works
Test note: a sentinel and `errors.Is` in E1: added How we will know it works
Test note: `GetOrCreate`'s refusal writes no line: added C1
Test note: a joined error whose rollback has a code: added E2
Test note: `GetOrCreate` one-string cases: added C1
Test note: empty and nil `[]string`; a joined `ErrNotFound`: added C3, E3
Test note: `Upsert` and `Delete` at a closed port; a read with no statement; a three-string case: added N1, C1

Round 3:
Pre-check: 7 found, 7 fixed
- GOAL-12 a typed nil pointer, `postgres.SQL("")`, a pointer to an empty slice and a slice of zero structs passed the empty check: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Decisions, Scaling, Security
- SEC-5 a typed nil pointer, `postgres.SQL("")`, a pointer to an empty slice and a slice of zero structs passed the empty check: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Decisions, Scaling, Security
- GOAL-13 a zero struct followed by column names is a real filter: revised Fit with existing features, How we'll know it works
- GOAL-14 Why did not name the empty-condition hole: revised Why
Test note: the typed nil, `SQL("")`, `&[]string{}`, `[]Trip{{}}` cases without a panic: added C3
Test note: `Trip{}, "owner_id"`: added C2

Round 4:
Pre-check: 4 found, 4 fixed
GOAL, SEC clear on revision 4.
- SEC-6 an empty spread of conditions reads every row: revised How we'll know it works
- SEC-7 a nil pointer to a `driver.Valuer` type panicked in the outcome check: revised Fit with existing features
Test note: `*sql.NullString`, `sql.NullString{}`, a nil `*string`, the empty spread: added C3, C2

Round 5:
Pre-check: 2 found, 2 fixed
Closing sweep on revision 5: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear. Its notes were revised, so another closing sweep is owed.
- BLD-6 the callback pass-through was not in Decisions: revised Decisions
- BLD-7 `GetOrCreate` with a `SQL` inserts a row that ignores the condition: revised Fit with existing features, How we'll know it works, Decisions
- GOAL-15 goal 3 did not state the spreads: revised Goals, non-goals, anti-goals
- GOAL-16 errors from an app's model hook were not placed: revised Goals, non-goals, anti-goals, Fit with existing features, Decisions, Failure and rollback
- FUN-8 errors from an app's model hook were not placed: revised Goals, non-goals, anti-goals, Fit with existing features, Decisions, Failure and rollback
- QLT-8 `logTypeOnly` already logs by type on page requests: revised Why
- QLT-9 `pkg/mongo`'s empty-filter refusal: revised Fit with existing features
- SCL-5 the extra build grows with the values: revised Scaling
Test note: a missing comma in C3; `Trip{}, "nope"`: added C2
Test note: name C4's methods; a default transaction's failed commit: added C4, N4
Test note: E3's callback order; N2's pool: added How we will know it works

Round 6:
Pre-check: 5 found, 5 fixed
Closing sweep on revision 6: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear. Its notes were revised, so another closing sweep is owed.
- BLD-8 `GetOrCreate` still passed a number, a key list and a map holding a list, each of which inserts a row that does not match: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Decisions
- GOAL-17 `GetOrCreate` still passed a number, a key list and a map holding a list, each of which inserts a row that does not match: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Decisions
- QLT-10 `GetOrCreate` still passed a number, a key list and a map holding a list, each of which inserts a row that does not match: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Decisions
- BLD-9 C3 and `checkConds` disagreed on `GetOrCreate(postgres.SQL(""))`: revised How we'll know it works
- SCL-6 the per-call cost left out `checkConds`' session and a map holding a list: revised Fit with existing features, Scaling
Test note: a model with no returned column for the failed commit; N3's pool for E4; a hook error; a tx-bound statement goes to the transaction's pool: added N4, E4, N5
Test note: a nested `Transaction` whose callback errors: added N3
Test note: `GetOrCreate` with a number, a key list and a map holding a list; which methods C2 runs: added C5, C2

Round 7:
Pre-check: 3 found, 3 fixed
Closing sweep on revision 7: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear. One note was revised, so another closing sweep is owed.
- BLD-10 the equality rule still passed a list of structs, a table-qualified map key and a `map[interface{}]interface{}` holding a list, each inserting a row that does not match: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Decisions
- GOAL-18 the equality rule still passed a list of structs, a table-qualified map key and a `map[interface{}]interface{}` holding a list, each inserting a row that does not match: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Decisions
- QLT-11 the equality rule still passed a list of structs, a table-qualified map key and a `map[interface{}]interface{}` holding a list, each inserting a row that does not match: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Decisions
- FUN-9 the equality rule still passed a list of structs, a table-qualified map key and a `map[interface{}]interface{}` holding a list, each inserting a row that does not match: revised Goals, non-goals, anti-goals, Fit with existing features, How we'll know it works, Decisions
Test note: a slice of two structs and a table-qualified key in `GetOrCreate`: added C5
Test note: C2's result for `Trip{}, "nope"` as `ErrEmptyCondition`: declined: gorm builds a `clause.IN` from it (the author's third probe), so it is not empty; C2 already holds that it never runs without a `WHERE`

Round 8:
Pre-check: 2 found, 2 fixed
Closing sweep on revision 8: QLT, SCL, INF, SEC, FUN clear; BLD and GOAL challenged.
- GOAL-19 the no-list rule refused a column whose own type is an array or a named slice, such as `uuid.UUID`: revised Fit with existing features, How we'll know it works
- BLD-12 the no-list rule refused a column whose own type is an array or a named slice, such as `uuid.UUID`: revised Fit with existing features, How we'll know it works
- BLD-11 `GetOrCreate(postgres.SQL(""))` gave `ErrCreateCondition` under the steps and `ErrEmptyCondition` under C5: revised Fit with existing features
- QLT-12 edit 2 dropped the sentence on a default transaction's failed commit: revised Fit with existing features
Test note: `uuid.UUID` in `GetOrCreate`: added C5
Test note: more empty shapes; a map key holding SQL: added C3, C2
Test note: a miss that inserts the condition's values; N1 counts by message: added C5, N1

Round 9:
Pre-check: 1 found, 1 fixed
Re-check on revision 9: BLD and GOAL clear; BLD-11 and GOAL-19 closed.
- BLD-13 a `[]byte` or `json.RawMessage` as a `map[string]interface{}` value is refused by rule (b), where the text said it passes: revised Fit with existing features, How we'll know it works
- GOAL-20 a `[]byte` or `json.RawMessage` as a `map[string]interface{}` value is refused by rule (b), where the text said it passes: revised Fit with existing features, How we'll know it works
Test note: the `[]byte` map case, and the live `[]byte` case as a struct: added C5

Round 10:
Pre-check: 3 found, 3 fixed
Closing sweep on revision 10: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear.
- SCL-7 `GetOrCreate` is a find and then a create with no guard, so two calls at once can both insert: noted: it is today's behaviour and no goal here covers it; a unique index is the guard, and saying so in the package notes is queued for a later revision
- QLT-13 `checkConds`' signature cannot tell a `GetOrCreate` call from a `Find` call: noted: the behaviour of both is fully stated; a mode argument or a second function is the builder's choice, and the builder lens found either behaves the same
- GOAL-21 a nil for a field that cannot hold nil, a zero value for a column with a default, and a read-only column pass `GetOrCreate`'s rules and still insert a row that does not match: noted: goal 3 holds as worded, it is today's behaviour and needs such a model; documenting or refusing them is queued for a later revision
Test note: more filterless shapes for C3; a `postgres.SQL` in a value position and a named string type for C2: declined: C3 and C2 already hold the rule each would pin; the plan may add them as cases
Test note: a mark that outlives its call; N1 asserting the returned text; N3's nested pool answering `SAVEPOINT`: declined: each is a case or a fixture detail of N1, N3 and N4 as written; the plan carries them
- Patrol GOAL-1 Round challenge lines lack a required closing: revised Design review

Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 10

Round 11:
Pre-check: 2 found, 2 fixed
- Patrol FUN-1 `checkConds` let `postgres.SQL("")` followed by a value through, against goal 3: revised Fit with existing features, How we'll know it works
- BLD-14 `GetOrCreate` does not say whether an all-spaces string or `SQL` counts as empty: owner: delegated 2026-12-25: white space counts as empty there too, as in step 2
Test note: `GetOrCreate` with `postgres.SQL("  ")`: added C5
Test note: a `postgres.SQL` of only tabs or newlines: added C3
Closing sweep on revision 11: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear; the pre-check's fixes and BLD-14's answer make revision 12.

Round 12:
Pre-check: 3 found, 3 fixed
- QLT-14 Package-notes edit 5 says the first string in `conds` is SQL, but the check looks only at the first element: revised Goals, non-goals, anti-goals, Fit with existing features
Test note: `GetOrCreate` on a model gorm cannot parse: added C5
Test note: a lone string of only spaces through `Find`, `First`, `Page` and `Delete`: added C1
Test note: a lone string that holds a `?` with nothing after it: added C1
Closing sweep on revision 12: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear; the pre-check's fixes and QLT-14's answer make revision 13.

Round 13:
Pre-check: 3 found, 3 fixed
- GOAL-22 "What we're building" and "Why" do not name the problem ErrCreateCondition solves: noted: goal 3 states the stricter rule, so the PR can be judged done; the mismatched-row insert it prevents is named in checkConds (Applies) and in Decisions, and revising two more sections would owe a fourth closing sweep for no change in behaviour
Test note: N3 and E4's fake transaction pool needs pointer receivers for Commit and Rollback and a pointer from BeginTx (gorm finisher_api.go:717): declined: it is how the fake is written, not a case; it goes to the plan as a builder note
Closing sweep on revision 13: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear.
Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 13
