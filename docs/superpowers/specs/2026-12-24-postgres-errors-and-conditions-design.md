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
- Goal 3: in `Find`, `First`, `Page`, `Delete` and `GetOrCreate`, a condition is refused before gorm sees it when its first part is a plain string that does not hold a `?` followed by its values, or when gorm would build no filter from it (nil, a nil pointer, an empty slice or map, a zero struct, an empty `postgres.SQL`, a spread of an empty list). SQL with no value is passed deliberately, as `postgres.SQL`. `GetOrCreate` is stricter: it takes only one struct or one map that gorm builds into equalities on the model's own columns, one per column, since that is all it copies into a new row.
- Goal 4: a `Service` call that fails with a driver or gorm error and no statement logs at least one line with the error's kind. Not covered: `ErrNotFound`, `ErrStringCondition`, `ErrEmptyCondition`, `ErrCreateCondition`, and an error a `Transaction` callback returned. Sampling applies as in the query-log design (Scaling there), so in a flood a line can be dropped.
- Non-goal: what `Controller.Problem` logs for errors from anything but `pkg/postgres`. It keeps logging an unrecognised error whole; that is right for errors whose text is the app's own.
- Non-goal: `pkg/mongo`, whose methods take a filter document and not a condition string (pkg/mongo/service.go:86), and whose errors are a separate question.
- Non-goal: `Page`'s `order` argument, which stays SQL text the caller must own (pkg/postgres/service.go:89-90).
- Non-goal: a first string that is not the app's own literal. The first string of `conds` is always SQL text; one built from a request value, or a request value that itself holds a `?`, still runs, as does anything the app casts to `postgres.SQL`. The refusal catches the mistake in ordinary use; it is not a parser.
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
- Does: with `conds` nil (the caller wrote no condition), returns them unchanged. With `conds` non-nil and empty (the caller spread a list that turned out empty), returns `ErrEmptyCondition`. Otherwise, in order: (1) a first element that is a `string` gives `ErrStringCondition` unless it holds a `?` and at least one more element follows; (2) a first element that is a `SQL` is converted to `string` in a copy of `conds`, whatever follows; (3) a first element that is a nil pointer, by reflection, gives `ErrEmptyCondition`; (4) the result is decided by outcome, not shape: on a fresh session's statement for the model (`this.db.Session(&gorm.Session{}).Model(model).Statement`, after its `Parse(model)`), `BuildCondition(conds[0], conds[1:]...)` is asked what it would build, and no expressions gives `ErrEmptyCondition`. When `Parse` fails, step 4 is skipped and the call fails in gorm as it would have. `GetOrCreate` differs: in place of steps 1 and 2, a condition that is a `string` or a `SQL` gives `ErrEmptyCondition` when it is empty and `ErrCreateCondition` otherwise; then it runs steps 3 and 4, and then returns `ErrCreateCondition` unless all three hold: (a) the condition, after following pointers, is a struct or a map by reflection; (b) every expression built is a `clause.Eq`, or a `clause.AndConditions` holding only those; (c) each `Eq` names a column, as a `clause.Column` or a `string`, that the parsed model's `Schema.LookUpField` finds, no field is named twice, and its value is one value, not a list: a slice or array value is refused unless it is a `driver.Valuer` (`uuid.UUID`) or its elements are bytes (a `[]byte` or `json.RawMessage` struct field). Rule (b) comes first, so a `[]byte` or `json.RawMessage` that is a `map[string]interface{}` value is refused: gorm builds an `IN` over its bytes there. The method returns the error before running anything, and otherwise passes gorm the returned slice.
- Fails: the caller gets one of the three errors. Nothing is logged: each is a programming error or an empty input the caller sees at once, and no text holds a value.
- Bounds: one extra session, statement and condition build per call that has conditions; no statement is run.
- Applies: `Find`, `First`, `Page`, `Delete`; and `GetOrCreate`, which takes one condition. On a miss gorm fills the new row only from equality conditions (gorm finisher_api.go:258-275), so any other condition would insert a row that does not match it, again on every call. It also copies an equality only when it finds the column among the model's fields, and a second equality on a field overwrites the first. It therefore accepts a struct with a value, a pointer to one, and a map of the model's column to a single value or nil; it refuses with `ErrCreateCondition` a string, a `SQL` with text, a number, a key list, a slice or array of structs, a pointer to a map, a map of any type holding a list of values (Does, rules (b) and (c); for a `[]byte` use a struct), a map key that is not a column of the model (a table-qualified `"trips.owner_id"` included), and a map naming one field twice (`"owner_id"` and `"OwnerID"`); and with `ErrEmptyCondition` whatever builds nothing, `""` and `postgres.SQL("")` included. A call with no conditions at all (`Find(&trips)`) is the caller asking for every row and passes; so does a spread of a nil slice (the non-goal on it). Refused as a string: a lone string, numeric or not; gorm's `"column", value` form; string keys passed positionally (`Find(&trips, idA, idB, idC)`), unless the first holds a `?`; the `@name` form as a plain string. Refused as empty, being everything gorm builds no filter from: nil; a nil pointer of any type; an empty or nil slice, or a pointer to one; an empty map; a zero struct, or a slice of them; a struct whose only set fields are not columns; an invalid `sql.NullString{}`; `postgres.SQL("")`; a spread of an empty non-nil list. Not caught: a slice holding a nil pointer (`[]*Trip{nil}`) panics inside gorm, in step 4 as it does today in the call itself. Passes: `"id = ?", id`; `"id IN ?", ids` (an empty `ids` matches nothing); a struct or map with a value; a zero struct followed by the columns to compare (`Trip{}, "owner_id"`), which gorm builds as a filter; a number; a non-empty `[]string` of keys, which gorm binds as values; `postgres.SQL("deleted_at IS NOT NULL")`.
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
  4. Contracts, :84-85: "PK values" becomes "a number, or a non-empty `[]string` of keys", and the bullet gains: "A condition gorm would build no filter from (nil, a nil pointer, an empty slice or map, a zero struct, an empty `postgres.SQL`) is refused with `ErrEmptyCondition`, and so is a spread of an empty list; build the list with `var conds []interface{}` only when no condition is meant, since a nil spread reads every row. A struct drops its zero fields, so when a value may be empty use a map or `\"owner_id = ?\", id`."
  5. Contracts, the bullet at :86-89 on a lone string, becomes: "The first string in `conds` is always SQL text and must be a literal of yours. It is refused with `ErrStringCondition` unless it holds a `?` and its values follow: pass a string key as `\"id = ?\", id` and several as `\"id IN ?\", ids`, never positionally or as `\"id\", id`. SQL with no value is `postgres.SQL(\"deleted_at IS NOT NULL\")`; never cast a request value to it. `GetOrCreate` takes one struct or one map of the model's columns to one value each, and refuses anything else with `ErrCreateCondition`, or `ErrEmptyCondition` when it holds nothing (a list of structs, a list of values as a map value, a `[]byte` as a map value where a struct is needed, a column the model does not have or names twice): it copies only such equalities into the row it creates. The refusal catches the slip, not an attack: a first string built from a request value still runs."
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
- C1 `TestStringConditionRefused`: each of `Find`, `First`, `Page` and `Delete` returns `ErrStringCondition` for `"1=1"`, `""`, `"10"`, `"a", "b"`, `"a", "b", "c"`, `"1=1 or 1 = 1 --", "b"` and `"name = @n", sql.Named("n", "x")`. The pool sees no statement and nothing is logged.
- C2 `TestConditionFormsStillPass`: through `Find`, `First`, `Page` and `Delete`, `"id = ?", v`, `"id IN ?", []string{…}`, a struct, a map, an int and a non-empty `[]string` reach the pool, the `[]string` as bound values; `"1=1 OR id = ?", v` also reaches it as SQL, which pins the documented limit. `Find` with no conditions, and with a nil list spread, reaches the pool, and `Trip{}, "owner_id"` reaches it with a `WHERE` on that column; `Trip{}, "nope"` never reaches it without a `WHERE`. A map key holding a double quote and SQL reaches it quoted as one identifier.
- C3 `TestEmptyConditionRefused`: each of `Find`, `First`, `Page` and `Delete` returns `ErrEmptyCondition` for nil, `[]string{}`, a nil `[]string`, `&[]string{}`, an empty map, a zero struct, a pointer to one, a typed nil struct pointer, `[]Trip{{}}`, a struct with only a `gorm:"-"` field set, an invalid `sql.NullString{}`, a nil `*string`, a nil `*sql.NullString`, `postgres.SQL("")`, `[]byte{}`, `time.Time{}`, a pointer to a nil pointer, `[]*Trip{&Trip{}}`, two zero structs and a spread of an empty non-nil `[]interface{}`; none panics, the pool sees no statement and nothing is logged.
- C4 `TestSQLCondition`: through each of `Find`, `First`, `Page` and `Delete`, `postgres.SQL("deleted_at IS NOT NULL")` alone, and `postgres.SQL("name = @n"), sql.Named("n", "x")`, reach the pool with that text in the `WHERE`.
- C5 `TestGetOrCreateConditions`: `GetOrCreate` returns `ErrCreateCondition` for `"1=1"`, `"10"`, `postgres.SQL("a = 1")`, `10`, `[]string{"a"}`, a `map[string]interface{}` and a `map[interface{}]interface{}` holding a list, `[]Trip{{OwnerID: "a"}, {OwnerID: "b"}}`, a pointer to a map, and maps keyed `"trips.owner_id"`, `"nope"`, and both `"owner_id"` and `"OwnerID"`, and `map[string]interface{}{"hash": []byte("ab")}`; `ErrEmptyCondition` for nil, `""`, `postgres.SQL("")`, a zero struct, a typed nil struct pointer and an empty map; in each case the pool sees no statement and nothing is logged, its own `GetOrCreate` line included. A struct with one value, one with two, a pointer to one, a struct with a `[]byte` field set, a struct and a map with a `uuid.UUID` value, and a map with a value or a nil value reach the pool. Live: on a miss, the row inserted holds the condition's values for a struct, a map, a struct with a `[]byte` field and a `uuid.UUID` condition, and a second call finds it.
- N1 `TestCallFailedLine`: each of `Insert`, `Upsert` and `Delete` (with a condition) at a closed port logs one `postgres call failed` line with kind `*pgconn.ConnectError` and no password; `Find`, `First` and `Page` on a model gorm cannot parse, each given a condition so that `checkConds` skips its step 4, each log one line whose message is `postgres call failed` (counted by message) and return a `*callError`. This replaces the write half of Q12 (pkg/postgres/querylog_test.go:307; query-log design, "How we'll know it works"), which held that an `Insert` logs nothing.
- N2 `TestBuiltButRefusedLogsOnce`: on a pool whose begin does not fail, `Delete` with no condition, and `Insert` of an empty slice, each log one `postgres query failed` line and no `postgres call failed` line, and return a `*callError`.
- N3 `TestTransactionBeginAndCommitLog`: with a fake pool whose `BeginTx` returns a pool that also has `Commit` and `Rollback` (gorm's `ConnPoolBeginner` and `TxCommitter`, gorm interfaces.go:52-61), a begin that fails logs one line; a commit that fails logs one line; each comes back as a `*callError` without the marker; a callback error logs none, in an outer `Transaction` and in one nested inside it.
- N4 `TestStatementFailureLogsOnce`: for the six methods of the not-run line, a statement that fails logs `queryLog`'s line and no `postgres call failed` line. `GetOrCreate` at a closed port logs its own `GetOrCreate` line and no `postgres call failed` line. With a fake pool whose `Commit` fails and a model with no returned column, `Insert`, `Upsert` and `Delete` each log one `postgres query failed` line, no `postgres call failed` line, and return a `*callError`.
- N5 `TestHookErrorIsWrapped`: a `BeforeCreate` hook error quoting the marker makes `Insert` return `postgres: <kind>` without it and log one `postgres call failed` line.
- Each behaviour's test is seen to fail with the behaviour removed, and the PR lists them.
- A reviewer sees: the tests above, and the output of E5 and of E3's and C5's live cases from a run against a live Postgres in the PR description.

## Approaches

1. Wrap at the service boundary (picked). Every method returns the wrapper; `Problem` and every other logger become safe for these errors without changing them. Costs a contract change for consumers that read error text.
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
- SCL: clear on revision 2.
- SEC-3 (blocking): an empty `[]string` of keys, a zero struct, an empty map or nil ran as no filter. Revised: `checkConds` refuses a condition with nothing in it (`ErrEmptyCondition`), goal 3, Security, package-notes edit 4, C3, Decisions.
- GOAL-9 (blocking): goal 2 and its anti-goal were absolute against `Code` on a joined error. Revised: goal 2's exception, the anti-goal, package-notes edit 1.
- BLD-5, QLT-7 (note): `Code` on a joined error can give the rollback's code. Revised: `Code` Does, Security, E2, Decisions.
- SEC-4 (note): `wrap` let joined text through with `ErrNotFound` in the chain. Revised: identity and type assertion; E3; Decisions.
- GOAL-10 (note): gorm's `"column", value` form is refused unlisted. Revised: `checkConds` Applies and Sources, C1, Decisions.
- GOAL-11 (note): static conditions had no spelling. Revised: `postgres.SQL`, C4, package-notes edit 5, Decisions.
- FUN-5 (note): C1 gave `GetOrCreate` argument lists it cannot take. Revised: C1, `checkConds` Applies, edit 5.
- FUN-6 (note): the not-run line was tested for `Insert` only. Revised: N1 covers all six methods.
- FUN-7 (note): `ErrNotFound`'s silence was proven only live. Revised: E3's callback case runs in CI, and its live output is asked for.
- Test note (FUN): a sentinel and `errors.Is` in E1. Added.
- Test note (FUN): `GetOrCreate`'s refusal writes no line. Added to C1.
- Test note (BLD, QLT): a joined error whose rollback has a code. Added to E2.
- Test note (BLD): `GetOrCreate` one-string cases. Added to C1.
- Test note (SEC): empty and nil `[]string`; a joined `ErrNotFound`. Added as C3 and to E3.
- Test note (GOAL): `Upsert` and `Delete` at a closed port; a read with no statement; a three-string case. Added to N1 and C1.

Round 3:
Pre-check: 7 found, 7 fixed
- GOAL-12, SEC-5 (blocking): a typed nil pointer, `postgres.SQL("")`, a pointer to an empty slice and a slice of zero structs passed the empty check. Revised: `checkConds` step 3 decides by asking gorm what the condition builds; goal 3, Scaling, Security, C3, Decisions.
- GOAL-13 (note): a zero struct followed by column names is a real filter. Revised: it passes, since gorm builds a filter from it; `checkConds` Applies, C2.
- GOAL-14 (note): Why did not name the empty-condition hole. Revised: Why.
- Test note (GOAL, SEC): the typed nil, `SQL("")`, `&[]string{}`, `[]Trip{{}}` cases without a panic. Added to C3.
- Test note (GOAL): `Trip{}, "owner_id"`. Added to C2.

Round 4:
Pre-check: 4 found, 4 fixed
- GOAL, SEC: clear on revision 4.
- SEC-6 (note): an empty spread of conditions reads every row. Revised: a non-nil empty `conds` is refused; the nil spread is listed as open and documented; C2, C3.
- SEC-7 (note): a nil pointer to a `driver.Valuer` type panicked in the outcome check. Revised: a nil-pointer step before it; `[]*Trip{nil}` stated as panicking as today.
- Test note (SEC): `*sql.NullString`, `sql.NullString{}`, a nil `*string`, the empty spread. Added to C3 and C2. `[]*Trip{nil}`: declined, since the design leaves gorm's panic as it is.

Round 5:
Pre-check: 2 found, 2 fixed
- Closing sweep on revision 5: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear. Its notes were revised, so another closing sweep is owed.
- BLD-6 (note): the callback pass-through was not in Decisions. Revised: added.
- BLD-7 (note): `GetOrCreate` with a `SQL` inserts a row that ignores the condition. Revised: `GetOrCreate` refuses a `SQL`; `checkConds` Applies, edit 5, C4, Decisions.
- GOAL-15 (note): goal 3 did not state the spreads. Revised: goal 3 and a non-goal.
- GOAL-16, FUN-8 (note): errors from an app's model hook were not placed. Revised: goal 1, Failure and rollback, package-notes edit 1, Decisions.
- QLT-8 (note): `logTypeOnly` already logs by type on page requests. Revised: Why, Other parts, approach 2.
- QLT-9 (note): `pkg/mongo`'s empty-filter refusal. Revised: Duplication.
- SCL-5 (note): the extra build grows with the values. Revised: Scaling.
- Test note (GOAL): a missing comma in C3; `Trip{}, "nope"`. Fixed; added to C2.
- Test note (FUN): name C4's methods; a default transaction's failed commit. Added to C4 and N4.
- Test note (BLD): E3's callback order; N2's pool. Added.

Round 6:
Pre-check: 5 found, 5 fixed
- Closing sweep on revision 6: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear. Its notes were revised, so another closing sweep is owed.
- BLD-8, GOAL-17, QLT-10 (note): `GetOrCreate` still passed a number, a key list and a map holding a list, each of which inserts a row that does not match. Revised: `GetOrCreate` takes only what gorm builds from equalities (`ErrCreateCondition`); goal 3, `checkConds`, edit 5, C5, Decisions.
- BLD-9 (note): C3 and `checkConds` disagreed on `GetOrCreate(postgres.SQL(""))`. Revised: `GetOrCreate`'s cases moved to C5, where it gives `ErrEmptyCondition`.
- SCL-6 (note): the per-call cost left out `checkConds`' session and a map holding a list. Revised: `checkConds` Bounds, Scaling.
- Test note (FUN): a model with no returned column for the failed commit; N3's pool for E4; a hook error; a tx-bound statement goes to the transaction's pool. Added to N4, E4, N5.
- Test note (BLD): a nested `Transaction` whose callback errors. Added to N3.
- Test note (GOAL, QLT): `GetOrCreate` with a number, a key list and a map holding a list; which methods C2 runs. Added as C5 and to C2.

Round 7:
Pre-check: 3 found, 3 fixed
- Closing sweep on revision 7: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear. One note was revised, so another closing sweep is owed.
- BLD-10, GOAL-18, QLT-11, FUN-9 (note): the equality rule still passed a list of structs, a table-qualified map key and a `map[interface{}]interface{}` holding a list, each inserting a row that does not match. Revised: `GetOrCreate` also requires one struct or map, each column found on the model and named once, and no list value; goal 3, `checkConds` Does, Applies and Sources, edit 5, C5, Decisions.
- Test note (BLD, GOAL, FUN): a slice of two structs and a table-qualified key in `GetOrCreate`. Added to C5.
- Test note (FUN): C2's result for `Trip{}, "nope"` as `ErrEmptyCondition`. Declined: gorm builds a `clause.IN` from it (the author's third probe), so it is not empty; C2 already holds that it never runs without a `WHERE`.

Round 8:
Pre-check: 2 found, 2 fixed
- Closing sweep on revision 8: QLT, SCL, INF, SEC, FUN clear; BLD and GOAL challenged.
- GOAL-19 (blocking), BLD-12 (note): the no-list rule refused a column whose own type is an array or a named slice, such as `uuid.UUID`. Fixed: a slice or array value is refused only when it is neither a `driver.Valuer` nor bytes; `checkConds` Does, Applies and Sources, edit 5, C5.
- BLD-11 (blocking): `GetOrCreate(postgres.SQL(""))` gave `ErrCreateCondition` under the steps and `ErrEmptyCondition` under C5. Fixed: `GetOrCreate` decides a `string` or `SQL` condition first, empty as `ErrEmptyCondition`; `checkConds` Does.
- QLT-12 (note): edit 2 dropped the sentence on a default transaction's failed commit. Revised: kept in edit 2.
- Test note (GOAL, SEC): `uuid.UUID` in `GetOrCreate`. Added to C5.
- Test note (SEC): more empty shapes; a map key holding SQL. Added to C3 and C2.
- Test note (FUN): a miss that inserts the condition's values; N1 counts by message. Added to C5 (live) and N1.

Round 9:
Pre-check: 1 found, 1 fixed
- Re-check on revision 9: BLD and GOAL clear; BLD-11 and GOAL-19 closed.
- BLD-13, GOAL-20 (note): a `[]byte` or `json.RawMessage` as a `map[string]interface{}` value is refused by rule (b), where the text said it passes. Revised: `checkConds` Does, Applies and Sources, edit 5, C5.
- Test note (BLD, GOAL): the `[]byte` map case, and the live `[]byte` case as a struct. Added to C5.

Round 10:
Pre-check: 3 found, 3 fixed
- Closing sweep on revision 10: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear.
- SCL-7 (note): `GetOrCreate` is a find and then a create with no guard, so two calls at once can both insert. noted: it is today's behaviour and no goal here covers it; a unique index is the guard, and saying so in the package notes is queued for a later revision.
- QLT-13 (note): `checkConds`' signature cannot tell a `GetOrCreate` call from a `Find` call. noted: the behaviour of both is fully stated; a mode argument or a second function is the builder's choice, and the builder lens found either behaves the same.
- GOAL-21 (note): a nil for a field that cannot hold nil, a zero value for a column with a default, and a read-only column pass `GetOrCreate`'s rules and still insert a row that does not match. noted: goal 3 holds as worded, it is today's behaviour and needs such a model; documenting or refusing them is queued for a later revision.
- Test note (SEC): more filterless shapes for C3; a `postgres.SQL` in a value position and a named string type for C2. Declined in the design: C3 and C2 already hold the rule each would pin; the plan may add them as cases.
- Test note (FUN): a mark that outlives its call; N1 asserting the returned text; N3's nested pool answering `SAVEPOINT`. Declined in the design: each is a case or a fixture detail of N1, N3 and N4 as written; the plan carries them.

Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 10
