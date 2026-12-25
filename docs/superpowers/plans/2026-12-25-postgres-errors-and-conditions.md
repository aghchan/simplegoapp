# Postgres Errors and Conditions Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An error `pkg/postgres` returns reads `postgres: <kind>`, with the driver's error behind `errors.As` and its SQLSTATE from `postgres.Code`; a condition that is a bare string, or that gorm would build no filter from, is refused before gorm sees it; and a call that fails without running a statement logs one `postgres call failed` line.

**Architecture:**
- New file `pkg/postgres/errors.go`: the wrapper (`callError`, `wrap`), `Code`, the `SQL` type, three condition errors and two checks: `checkConds` for `Find`, `First`, `Page` and `Delete`, `checkCreate` for `GetOrCreate`. A check decides by asking gorm what the condition would build, on a throwaway statement. It runs no SQL and logs nothing.
- `service.go`: `Insert`, `Upsert`, `Delete`, `Find`, `First` and `Page` go through one helper, `run`. It gives the gorm call a context that carries a fresh "logged" mark, wraps the error, and logs the not-run line when the call failed and no failed statement was logged for it. `GetOrCreate` keeps its own log line and wraps its error. `Transaction` wraps and logs a failed begin or commit, and returns a callback's error as the callback gave it.
- `querylog.go`: `Trace` sets the mark it finds in the statement's context when it logs a failed line. gorm hands the logger nothing else that ties a `Trace` call to the service call that caused it.
- Tasks 1-3 build `errors.go` with nothing calling it yet. Task 4 wires it into the methods. Tasks 5 and 6 add the not-run line. Task 7 adds the live cases, Task 8 the two documents, Task 9 is the verification.

**Tech Stack:** Go 1.25; `gorm.io/gorm` v1.31.2; `gorm.io/driver/postgres` v1.6.0; pgx v5.10.0, indirect and never imported; `github.com/google/uuid` in tests only; Postgres 16 on localhost:5434 for the live tests; staticcheck 2026.1.

**Spec:** `docs/superpowers/specs/2026-12-24-postgres-errors-and-conditions-design.md` §1 (Delivery's one code PR: every part of "Fit with existing features" and tests E1-E5, C1-C5, N1-N5). Read the design beside this plan. Where the two differ the design wins, unless the point is listed under "Plan rulings".

## Global Constraints

**Branch and PR**
- Work in the worktree `/home/user/sga-pgerrors-code`, on branch `claude/sleepy-babbage-yagb39-pgerrors-code`. This plan file is the first commit on top of main at 600ec89, the merge of the design at revision 13, and it is the PR's only plan file.
- Tasks 1-8 never push and never open a pull request. The controlling session does both in Task 9.
- No file under `docs/superpowers/specs/` changes, and no plan file already on main changes.
- The complete file list, 9 files:
  - This plan file
  - `pkg/postgres/errors.go` (new), `pkg/postgres/errors_test.go` (new)
  - `pkg/postgres/service.go`, `pkg/postgres/querylog.go`, `pkg/postgres/querylog_test.go`, `pkg/postgres/service_test.go`
  - `pkg/postgres/CLAUDE.md`, `docs/BEST_PRACTICES.md`
- `go.mod` and `go.sum` do not change. pgx stays an indirect requirement: nothing imports `pgconn`, and a test names its error type as the string `*pgconn.ConnectError`.
- The `Service` interface, `NewService` and `RunMigrations` do not change.

**Commits**
- One commit per task, with the message the task gives. Every commit message ends with these two lines, in this order:
  - `Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>`
  - `Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm`

**Code**
- Receivers are named `this`. Follow the code around you and `pkg/postgres/CLAUDE.md`; `~/.claude/go-style-CLAUDE.md` owns Go style where it is present.
- gorm is imported inside `pkg/postgres` only. Callers get `postgres.SQL`, `postgres.Code` and the errors.
- A log line carries `errorKind(err)`, never `err`. An error text built here never holds a caller's value.
- A comment says why, not what. Each exported name gets a one-sentence comment, as `ErrNotFound` has.
- This plan gives signatures, rules and tests. It gives no function body that those determine: write the smallest body that makes the tests pass.

**Tests**
- Test code is given in full: copy it as written. Fakes and helpers have the names used here, because later tasks use them.
- Every test passes at the end of every task. After each task run, from the worktree root:

```bash
go build ./... && go vet ./pkg/postgres && gofmt -l pkg/postgres && go test ./pkg/postgres -count=1 -race
```

  Expected: nothing from `gofmt`, then `ok  	github.com/aghchan/simplegoapp/pkg/postgres`.
- Never skip, disable or weaken a test. One assertion is removed, in Task 6: the half of `TestDatabaseDownLogsTheKind` that held that a failed `Insert` logs nothing. The design replaces it with N1.
- A live Postgres runs on localhost:5434 in this environment, so the tests in `service_test.go` run here. CI starts no Postgres: every live test must still reach `t.Skip` through `newTestService` when the port is closed.
- The fakes cannot answer a read: a `*sql.Rows` cannot be built without a driver. "Reaches the pool" therefore means the fake recorded the statement and then refused it. Those tests assert on what the pool saw.

**Who runs which task:** Tasks 1-8 run task by task with a reviewer after each. The controlling session runs Task 9 itself.

## Plan rulings

Where the design leaves a choice open, or the code demanded one, this is the call.

1. **`GetOrCreate`'s rules live in a second function, `checkCreate(result, condition interface{}) error`.** Why: the design's `checkConds` signature cannot tell a `GetOrCreate` call from a `Find` call, and its review record (QLT-13) leaves a mode argument or a second function to the builder. Both share one unexported helper that asks gorm. Cost if wrong: one function to fold into the other.
2. **The six methods share one helper, `run(call func(db *gorm.DB) *gorm.DB) error`.** Why: "Left to the builder"; one place marks, logs and wraps, so a seventh method cannot forget one of the three. Cost if wrong: six inline copies instead.
3. **`run` builds its context from `this.db.Statement.Context`, not `context.Background()`.** Why: a tx-bound service must keep whatever its `db` carries. Cost if wrong: one argument.
4. **`Transaction` carries no mark.** It logs when gorm's `Transaction` returns an error and the callback returned none: that is a failed begin or a failed commit and nothing else. Why: a nested begin cannot fail as an error, since the dialector's `SavePoint` drops its error (driver postgres.go:284-287); a refused `SAVEPOINT` is a failed statement, which `queryLog` logs, and the callback still runs. Cost if wrong: a second line beside `queryLog`'s for a failure this driver cannot produce.
5. **The live cases are their own functions in `service_test.go`:** `TestNotFoundPassesThroughLive` for E3's live case and `TestGetOrCreateConditionsLive` for C5's; E5 is `TestDuplicateKeyCode` as named. Why: the design puts live tests in `service_test.go`, and a Go test function lives in one file. Cost if wrong: two names to change.
6. **The test model `trip` (querylog_test.go:227) gains fields, and stays the model of every fake-pool test.** Why: the design writes its cases as `Trip{OwnerID: …}` and `"trips.owner_id"`; one model keeps the tests readable against it. The existing tests assert on `FROM "trips"` and do not see the new columns. Cost if wrong: a second model and a rename in the tables.
7. **`failingPool` gains an `err` field.** Its zero value answers as it does today; with `err` set it answers with that error itself. Why: E1 needs the pool to return a sentinel that `errors.Is` can find, through "the failing pool". Cost if wrong: E1 moves to another fake.
8. **Cases beyond the design's lists.** The review record's declined test notes say "the plan may add them"; the others come from the trial run, where removing a rule left every listed case green.
   - C2: a `postgres.SQL` in a value position, and a named string type as the first condition, each reaching the pool as a bound value.
   - C3: `[]Trip{}`, `[]interface{}{}` as one condition, `struct{}{}`, a zero struct followed by nil, and a white-space-only `postgres.SQL` followed by a value. The last pins "whatever follows" for white space: the design's own case with a value after it is `postgres.SQL("")`.
   - C5: a slice of one struct, a `json.RawMessage` map value and a nil `*sql.NullString` (refused); a map value that is a `driver.Valuer` and a slice of strings (passes). The last pins the `driver.Valuer` exemption: `uuid.UUID` alone cannot, because its elements are bytes and pass by the other exemption.
   - E4: the fake counts its begins. The fake hands the same transaction to every begin, so "went to the transaction's pool" alone would not notice a statement that began a transaction of its own.
   - N1: a failed statement and then a failed begin on one service, which pins that a mark ends with its call; and the returned text.
   - N4: `GetOrCreate` on a model gorm cannot parse. No statement runs there, so it is the case that shows `GetOrCreate` adds no not-run line; the design's closed-port case cannot, because its statement fails and is logged. C5's case on such a model pins the error and the absent panic, not the lines.
9. **N1's unparsable model is `struct{ C chan int }`.** gorm's schema parser logs lines of its own for it, with the message `postgres`. That is why N1 counts lines by message.
10. **In the two documents, the design's `\"` is written `"`.** Why: the backslash escapes a quote inside the design's own quoted text. Task 8 copies the text by command and re-wraps it; it is never retyped.
11. **The tag is not part of this plan.** The design calls the change a minor release; tagging happens after the merge, outside the PR.

## Review Focus

Ways this can go wrong with the design's own tests green. Each has its check in the task named.

1. **A gorm error leaves `service.go` unwrapped.** Expected: every `.Error` read from gorm in `Insert`, `Upsert`, `Delete`, `Find`, `First`, `Page`, `GetOrCreate` and `Transaction` passes through `wrap`; `RunMigrations` returns nothing. Test: E1 per method (Task 4), N3 (Task 5), and Task 9 Step 2's `grep`.
2. **`checkConds` writes the converted `SQL` into the caller's slice.** Expected: the caller's slice is unchanged. Test: `TestSQLCondition/checkConds/converted_in_a_copy` (Task 2).
3. **The mark is kept on the service or the `db`, so one call's failed statement silences the next call's not-run line.** Expected: a fresh mark per call. Test: `TestCallFailedLine/after_a_failed_statement_on_the_same_service` (Task 6).
4. **The not-run line fires beside `queryLog`'s line, or for `ErrNotFound`, or in `GetOrCreate`.** Expected: one line per failed call, none for `ErrNotFound`, `GetOrCreate`'s own line alone when no statement ran. Test: N2, N4 and E3's callback case (Task 6).
5. **A refusal reaches the log, or `GetOrCreate` logs its own line for one.** Expected: `ErrStringCondition`, `ErrEmptyCondition` and `ErrCreateCondition` are returned before anything is logged or run. Test: `assertRefused` in C1, C3 and C5 (Task 4).
6. **A callback's error is wrapped, or a tx-bound statement leaves its transaction.** Expected: the callback's error comes back identical; one begin. Test: E4 (Task 4), and again after Task 5 changes `Transaction`.
7. **A live test fails in CI instead of skipping.** Expected: with the port closed every live test reports SKIP. Check: Task 7 Step 6.

---

### Task 1: The wrapper, `wrap` and `Code` (E2; the unit parts of E1 and E3)

**Files:**
- Create: `pkg/postgres/errors.go`, `pkg/postgres/errors_test.go`

**Interfaces:**
- Consumes: `errorKind(err error) string` (querylog.go:87) and `ErrNotFound` (service.go:13), both unchanged; `marker` and `stateError` from querylog_test.go.
- Produces, in `errors.go`:

```go
type callError struct {
	kind string
	err  error
}

func (this *callError) Error() string
func (this *callError) Unwrap() error
func wrap(err error) error
func Code(err error) string
```

**Rules** (design, `callError`, `wrap` and `Code`):
- `Error()` returns `"postgres: " + kind`. `Unwrap()` returns the error that was wrapped.
- `wrap(nil)` is nil. `wrap(err)` returns `err` unchanged when `err == ErrNotFound`, or when `err` itself is a `*callError` by type assertion. Otherwise it returns `&callError{kind: errorKind(err), err: err}`.
- Neither test in `wrap` looks down the chain: no `errors.Is`, no `errors.As`. gorm can join other text in front of a wrapped `ErrNotFound` (`fmt.Errorf("%v; %w", first, ErrNotFound)`, gorm gorm.go:413-417), and that error must be wrapped. `errors.Is` still finds `ErrNotFound` through `Unwrap`.
- `Code(err)` returns the five-character SQLSTATE when `errors.As` finds a `SQLState() string` method in the chain, else `""`. It never reads the error's text. For a joined error whose cause was flattened to text it gives `""`, or the rollback's own code when the rollback's error carries one.
- `callError` stays unexported and gets no `Kind()` method.

- [ ] **Step 1: Write the failing tests.** Create `pkg/postgres/errors_test.go`:

```go
package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

type codeError struct{ code string }

func (this codeError) Error() string    { return "failed " + marker + " (SQLSTATE " + this.code + ")" }
func (this codeError) SQLState() string { return this.code }

// assertCallError checks err is the package's wrapper, reads want and holds no
// marker.
func assertCallError(t *testing.T, err error, want string) {
	t.Helper()
	if _, ok := err.(*callError); !ok {
		t.Fatalf("err is %T, want *callError", err)
	}
	if err.Error() != want || strings.Contains(err.Error(), marker) {
		t.Errorf("err = %q, want %q", err, want)
	}
}

func TestErrorsCarryNoDriverText(t *testing.T) {
	causes := []struct {
		name string
		err  error
		want string
	}{
		{"plain error", errors.New(`parsing "` + marker + `"`), "postgres: *errors.errorString"},
		{"driver error", stateError{`invalid input syntax: "` + marker + `"`}, "postgres: SQLSTATE 22P02"},
		{"canceled", fmt.Errorf("%s: %w", marker, context.Canceled), "postgres: context canceled"},
		{"timed out", fmt.Errorf("%s: %w", marker, context.DeadlineExceeded), "postgres: context deadline exceeded"},
		{"lost connection", fmt.Errorf("%v; %w", stateError{`terminating "` + marker + `" (SQLSTATE 57P01)`}, errors.New("conn closed")), "postgres: SQLSTATE 57P01, joined"},
	}
	for _, c := range causes {
		t.Run("wrap/"+c.name, func(t *testing.T) {
			if !strings.Contains(c.err.Error(), marker) {
				t.Fatalf("control: the cause %q lacks the marker", c.err)
			}
			got := wrap(c.err)
			assertCallError(t, got, c.want)
			if errors.Unwrap(got) != c.err {
				t.Errorf("Unwrap = %v, want the cause", errors.Unwrap(got))
			}
			if again := wrap(got); again != got {
				t.Errorf("wrap of a wrapped error = %#v, want it unchanged", again)
			}
		})
	}
	if got := wrap(nil); got != nil {
		t.Errorf("wrap(nil) = %v, want nil", got)
	}
}

func TestCode(t *testing.T) {
	duplicate := codeError{"23505"}
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"driver error", duplicate, "23505"},
		{"wrapped driver error", wrap(duplicate), "23505"},
		{"wrapped plain error", wrap(errors.New("boom")), ""},
		{"joined, the code only in the text", wrap(fmt.Errorf("%v; %w", duplicate, errors.New("conn closed"))), ""},
		{"joined, the rollback has a code", wrap(fmt.Errorf("%v; %w", duplicate, codeError{"57P01"})), "57P01"},
		{"nil", nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Code(c.err); got != c.want {
				t.Errorf("Code = %q, want %q", got, c.want)
			}
		})
	}

	if got := wrap(duplicate).Error(); got != "postgres: SQLSTATE 23505" {
		t.Errorf("Error() = %q, want the kind", got)
	}
	// errorKind does read a joined error's text for the log; Code must not
	if got := wrap(fmt.Errorf("%v; %w", duplicate, errors.New("conn closed"))).Error(); got != "postgres: SQLSTATE 23505, joined" {
		t.Errorf("Error() = %q, want the joined kind", got)
	}
}

func TestNotFoundPassesThrough(t *testing.T) {
	if got := wrap(ErrNotFound); got != ErrNotFound {
		t.Errorf("wrap(ErrNotFound) = %#v, want ErrNotFound itself", got)
	}

	joined := wrap(fmt.Errorf("%v; %w", errors.New(marker), ErrNotFound))
	if strings.Contains(joined.Error(), marker) {
		t.Errorf("a joined ErrNotFound shows the text in front of it: %q", joined)
	}
	if joined == ErrNotFound || !errors.Is(joined, ErrNotFound) {
		t.Errorf("a joined ErrNotFound = %#v, want it wrapped and still matching ErrNotFound", joined)
	}
}
```

- [ ] **Step 2: Run them.** `go test ./pkg/postgres -run 'TestErrorsCarryNoDriverText|TestCode|TestNotFoundPassesThrough' -count=1`. Expected: the build fails with `undefined: callError`, `undefined: wrap` and `undefined: Code`.

- [ ] **Step 3: Write `pkg/postgres/errors.go`** to the interface and rules above.

- [ ] **Step 4: Run them again.** Same command. Expected: PASS. Then the per-task command from Global Constraints. Expected: `ok`.

- [ ] **Step 5: Commit** the two files: `feat: postgres errors read postgres: <kind>, with Code for the SQLSTATE`.

### Task 2: `SQL`, two condition errors and `checkConds` (the unit parts of C1-C4)

**Files:**
- Modify: `pkg/postgres/errors.go`, `pkg/postgres/errors_test.go`
- Modify: `pkg/postgres/querylog_test.go:227-230` (the `trip` model) and its import block

**Interfaces:**
- Consumes: `this.db` (`*gorm.DB`) of `service`; gorm's `Statement.Parse` and `Statement.BuildCondition` (gorm statement.go:292).
- Produces, in `errors.go`:

```go
type SQL string

var ErrStringCondition = errors.New("postgres: a string condition must be SQL with a ? and its values, as in \"id = ?\", id, or a postgres.SQL")

var ErrEmptyCondition = errors.New("postgres: a condition with nothing in it would match every row")

func (this service) checkConds(model interface{}, conds []interface{}) ([]interface{}, error)
```

- Produces, for Task 3 to share (the step that asks gorm; name and shape are yours, this is the one the trial used):

```go
// parsed is false when gorm cannot parse the model.
func (this service) built(model interface{}, conds []interface{}) (exprs []clause.Expression, parsedModel *schema.Schema, parsed bool)
```

**Rules** (design, `checkConds`, Does). `checkConds` returns the conditions to hand gorm, or one of the two errors, in this order:
1. `conds == nil`, the caller wrote no condition: return `conds, nil`.
2. `len(conds) == 0`, the caller spread a list that turned out empty: `ErrEmptyCondition`.
3. The first element is a `string`: `ErrStringCondition` unless it holds a `?` and at least one more element follows.
4. The first element is a `SQL`: `ErrEmptyCondition` when its text is empty or only white space (`strings.TrimSpace` leaves nothing), whatever follows. Otherwise it is converted to `string` in a copy of `conds`, whatever follows. Never write into the caller's slice. gorm type-asserts `string` (statement.go:293), so an unconverted `SQL` would be read as a key. The empty test cannot be left to rule 6: from an empty string with one value after it gorm builds `"" = value` (statement.go:315-316), and from white space alone it builds a `WHERE` of that white space (:300-303).
5. The first element is a nil pointer, by reflection: `ErrEmptyCondition`. This comes before rule 6 because `BuildCondition` calls `Value()` on a `driver.Valuer` before any nil test (statement.go:327-328), and panics on a nil `*sql.NullString`.
6. Ask gorm what it would build: take `this.db.Session(&gorm.Session{}).Model(model).Statement`, call its `Parse(model)`, then `BuildCondition(conds[0], conds[1:]...)`. No expressions gives `ErrEmptyCondition`. When `Parse` fails, skip this rule: the call then fails in gorm as it would have.
7. Otherwise return the conditions, converted or as given, and nil.

Nothing is logged and no statement is run. Not caught, and not to be caught: a slice holding a nil pointer (`[]*Trip{nil}`) panics inside gorm (statement.go:445) in rule 6, as it does today in the call itself.

- [ ] **Step 1: Extend the test model.** In `pkg/postgres/querylog_test.go`, add `"github.com/google/uuid"` to the import block, in the group with gorm, and replace the `trip` struct (lines 227-230) with (ruling 6):

```go
type trip struct {
	ID      uint
	Name    string
	OwnerID string
	Status  string
	Hash    []byte
	Ref     uuid.UUID
	Skipped string `gorm:"-"`
}
```

  Run `go test ./pkg/postgres -count=1`. Expected: PASS; the existing tests do not see the new columns.

- [ ] **Step 2: Write the failing tests.** In `pkg/postgres/errors_test.go`, make the import block:

```go
import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)
```

  Add the fakes and helpers. `recordingPool` and `poolService` serve every later task:

```go
// errRefused is what a fake pool answers with: a sentinel a test can find
// again, whose text quotes the marker as a driver's would.
var errRefused = errors.New("refused " + marker)

type statement struct {
	sql  string
	args []interface{}
}

// recordingPool keeps each statement gorm sends it. A write succeeds unless
// err is set; a read always fails, since a *sql.Rows cannot be built without a
// driver.
type recordingPool struct {
	seen []statement
	err  error
}

func (this *recordingPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errors.New("no pool")
}

func (this *recordingPool) ExecContext(_ context.Context, query string, args ...interface{}) (sql.Result, error) {
	this.seen = append(this.seen, statement{sql: query, args: args})
	if this.err != nil {
		return nil, this.err
	}

	return driver.RowsAffected(1), nil
}

func (this *recordingPool) QueryContext(_ context.Context, query string, args ...interface{}) (*sql.Rows, error) {
	this.seen = append(this.seen, statement{sql: query, args: args})

	return nil, errRefused
}

func (this *recordingPool) QueryRowContext(context.Context, string, ...interface{}) *sql.Row {
	return nil
}

// unparsable is a model gorm's schema parser refuses, so no statement is built.
type unparsable struct {
	C chan int
}

func poolService(t *testing.T, rec *recordingLogger, pool gorm.ConnPool) service {
	t.Helper()
	config := gormConfig(rec)
	config.ConnPool = pool
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: pool}), config)
	if err != nil {
		t.Fatal(err)
	}

	return service{logger: rec, db: db}
}
```

  Add the two lists of refused conditions and the four tests. Each test grows a second half in Task 4, where the same lists go through the methods:

```go
type condition struct {
	name  string
	conds []interface{}
}

var stringConditions = []condition{
	{"sql alone", []interface{}{"1=1"}},
	{"empty string", []interface{}{""}},
	{"only spaces", []interface{}{"  "}},
	{"placeholder with no value", []interface{}{"id = ?"}},
	{"placeholder in a comment, no value", []interface{}{"1=1 --?"}},
	{"numeric key", []interface{}{"10"}},
	{"column and value", []interface{}{"a", "b"}},
	{"three keys", []interface{}{"a", "b", "c"}},
	{"sql with a space, then a key", []interface{}{"1=1 or 1 = 1 --", "b"}},
	{"named argument", []interface{}{"name = @n", sql.Named("n", "x")}},
}

// emptyConditions builds its list anew for each caller: checkConds must not
// change a caller's slice, and a shared one would hide that it did.
func emptyConditions() []condition {
	var nilTrip *trip
	var nilString *string
	var nilNullString *sql.NullString

	return []condition{
		{"nil", []interface{}{nil}},
		{"empty []string", []interface{}{[]string{}}},
		{"nil []string", []interface{}{[]string(nil)}},
		{"pointer to an empty []string", []interface{}{&[]string{}}},
		{"empty map", []interface{}{map[string]interface{}{}}},
		{"zero struct", []interface{}{trip{}}},
		{"pointer to a zero struct", []interface{}{&trip{}}},
		{"typed nil struct pointer", []interface{}{nilTrip}},
		{"slice of a zero struct", []interface{}{[]trip{{}}}},
		{"struct with only an unmapped field", []interface{}{trip{Skipped: "x"}}},
		{"invalid sql.NullString", []interface{}{sql.NullString{}}},
		{"nil *string", []interface{}{nilString}},
		{"nil *sql.NullString", []interface{}{nilNullString}},
		{"empty SQL", []interface{}{SQL("")}},
		{"SQL of only spaces", []interface{}{SQL("  ")}},
		{"SQL of a tab and a newline", []interface{}{SQL("\t\n")}},
		{"empty SQL, then a value", []interface{}{SQL(""), "v"}},
		{"SQL of only spaces, then a value", []interface{}{SQL("  "), "v"}},
		{"empty []byte", []interface{}{[]byte{}}},
		{"zero time", []interface{}{time.Time{}}},
		{"pointer to a nil pointer", []interface{}{&nilTrip}},
		{"slice of a pointer to a zero struct", []interface{}{[]*trip{{}}}},
		{"two zero structs", []interface{}{trip{}, trip{}}},
		{"spread of an empty list", []interface{}{}},
		{"empty slice of structs", []interface{}{[]trip{}}},
		{"empty []interface{} as one condition", []interface{}{[]interface{}{}}},
		{"struct with no fields", []interface{}{struct{}{}}},
		{"zero struct, then nil", []interface{}{trip{}, nil}},
	}
}

func TestStringConditionRefused(t *testing.T) {
	for _, c := range stringConditions {
		t.Run("checkConds/"+c.name, func(t *testing.T) {
			if _, err := poolService(t, &recordingLogger{}, &recordingPool{}).checkConds(&trip{}, c.conds); err != ErrStringCondition {
				t.Errorf("err = %v, want ErrStringCondition", err)
			}
		})
	}
}

func TestEmptyConditionRefused(t *testing.T) {
	for _, c := range emptyConditions() {
		t.Run("checkConds/"+c.name, func(t *testing.T) {
			if _, err := poolService(t, &recordingLogger{}, &recordingPool{}).checkConds(&trip{}, c.conds); err != ErrEmptyCondition {
				t.Errorf("err = %v, want ErrEmptyCondition", err)
			}
		})
	}
}

func TestConditionFormsStillPass(t *testing.T) {
	var none []interface{}
	passing := []struct {
		name  string
		model interface{}
		conds []interface{}
	}{
		{"no condition", &trip{}, none},
		{"placeholder", &trip{}, []interface{}{"id = ?", "v"}},
		{"placeholder and an empty list", &trip{}, []interface{}{"id IN ?", []string{}}},
		{"struct", &trip{}, []interface{}{trip{OwnerID: "a"}}},
		{"map with a nil value", &trip{}, []interface{}{map[string]interface{}{"owner_id": nil}}},
		{"int", &trip{}, []interface{}{10}},
		{"list of string keys", &trip{}, []interface{}{[]string{"a"}}},
		{"zero struct and its column", &trip{}, []interface{}{trip{}, "owner_id"}},
		// gorm cannot parse the model, so what the condition builds is not asked
		{"zero struct on a model gorm cannot parse", &unparsable{}, []interface{}{trip{}}},
	}
	for _, c := range passing {
		t.Run("checkConds/"+c.name, func(t *testing.T) {
			got, err := poolService(t, &recordingLogger{}, &recordingPool{}).checkConds(c.model, c.conds)
			if err != nil || (got == nil) != (c.conds == nil) || fmt.Sprintf("%#v", got) != fmt.Sprintf("%#v", c.conds) {
				t.Errorf("checkConds = %#v, %v, want the conditions as given", got, err)
			}
		})
	}
}

func TestSQLCondition(t *testing.T) {
	t.Run("checkConds/converted in a copy", func(t *testing.T) {
		given := []interface{}{SQL("name = @n"), sql.Named("n", "x")}
		got, err := poolService(t, &recordingLogger{}, &recordingPool{}).checkConds(&trip{}, given)
		if err != nil || len(got) != 2 || got[0] != "name = @n" || got[1] != given[1] {
			t.Errorf("checkConds = %#v, %v, want the text as a string and the argument after it", got, err)
		}
		if given[0] != SQL("name = @n") {
			t.Errorf("the caller's slice now holds %#v", given[0])
		}
	})
}
```

- [ ] **Step 3: Run them.** `go test ./pkg/postgres -run 'TestStringConditionRefused|TestEmptyConditionRefused|TestConditionFormsStillPass|TestSQLCondition' -count=1`. Expected: the build fails with `undefined: SQL`, `undefined: ErrStringCondition`, `undefined: ErrEmptyCondition` and `checkConds undefined (type service has no field or method checkConds)`.

- [ ] **Step 4: Add `SQL`, the two errors and `checkConds`** to `errors.go`, to the interface and rules above. The error texts are the design's: copy them from the Interfaces block.

- [ ] **Step 5: Run them again.** Same command. Expected: PASS, with no panic: the nil `*sql.NullString` case is the one that panics when rule 5 is missing or late. Then the per-task command. Expected: `ok`.

- [ ] **Step 6: Commit** the three files: `feat: checkConds refuses a bare string condition and one with nothing in it`.

### Task 3: `ErrCreateCondition` and `checkCreate` (the unit part of C5)

**Files:**
- Modify: `pkg/postgres/errors.go`, `pkg/postgres/errors_test.go`

**Interfaces:**
- Consumes: Task 2's helper that asks gorm, `ErrEmptyCondition`, `SQL`; `clause.Eq`, `clause.AndConditions` and `clause.Column` from `gorm.io/gorm/clause`; `Schema.LookUpField` from `gorm.io/gorm/schema`.
- Produces, in `errors.go` (ruling 1):

```go
var ErrCreateCondition = errors.New("postgres: GetOrCreate takes a struct or a map of column to value")

func (this service) checkCreate(result, condition interface{}) error
```

**Rules** (design, `checkConds`, Does, "`GetOrCreate` differs"). `checkCreate` returns nil or an error, in this order:
1. The condition is a `string` or a `SQL`: `ErrEmptyCondition` when it is empty or only white space, by the test of Task 2's rule 4 (`strings.TrimSpace` leaves nothing), `ErrCreateCondition` otherwise. One test serves both paths, and here it covers a plain `string` too.
2. The condition is a nil pointer, by reflection: `ErrEmptyCondition` (Task 2, rule 5).
3. Ask gorm, with `result` as the model and the one condition (Task 2, rule 6). When `Parse` fails, return nil: rule 4's (a) to (c) are skipped with the question, since there is no parsed model to look a column up in, and the call fails in gorm as it would have. No expressions gives `ErrEmptyCondition`.
4. Then `ErrCreateCondition` unless all three hold:
   - (a) the condition, after following pointers, is a struct or a map by reflection;
   - (b) every expression built is a `clause.Eq`, or a `clause.AndConditions` holding only those;
   - (c) each `Eq` names a column, as a `clause.Column` (its `Name`) or a `string`, that the parsed model's `Schema.LookUpField` finds; no field is named twice (compare the field found, so `"owner_id"` and `"OwnerID"` are one field); and its value is one value, not a list: a slice or array value is refused unless it is a `driver.Valuer` or its elements are bytes.

Why so strict: on a miss gorm fills the new row only from equality conditions on the model's own fields (gorm finisher_api.go:258-275), so any other condition inserts a row that does not match it, on every call. Rule (b) comes before the bytes exemption of (c): gorm builds an `IN` from a `[]byte` that is a `map[string]interface{}` value (statement.go:384-403), so that case is refused, while the same `[]byte` in a struct field builds an `Eq` and passes.

- [ ] **Step 1: Write the failing test.** In `pkg/postgres/errors_test.go`, add `"encoding/json"` and `"github.com/google/uuid"` to the import block, and add:

```go
// tags is a column type of its own that is a slice in Go: one value to the
// database, through its Valuer.
type tags []string

func (this tags) Value() (driver.Value, error) { return strings.Join(this, ","), nil }

func TestGetOrCreateConditions(t *testing.T) {
	var nilTrip *trip
	var nilNullString *sql.NullString
	id := uuid.MustParse("7d0f1f0a-3c58-4b3e-9a51-0c6f6f1f2a77")
	owner := map[string]interface{}{"owner_id": "a"}

	refused := []struct {
		name string
		cond interface{}
		want error
	}{
		{"sql string", "1=1", ErrCreateCondition},
		{"numeric string", "10", ErrCreateCondition},
		{"SQL", SQL("a = 1"), ErrCreateCondition},
		{"number", 10, ErrCreateCondition},
		{"list of keys", []string{"a"}, ErrCreateCondition},
		{"map holding a list", map[string]interface{}{"owner_id": []string{"a", "b"}}, ErrCreateCondition},
		{"interface-keyed map holding a list", map[interface{}]interface{}{"owner_id": []string{"a", "b"}}, ErrCreateCondition},
		{"slice of two structs", []trip{{OwnerID: "a"}, {OwnerID: "b"}}, ErrCreateCondition},
		{"slice of one struct", []trip{{OwnerID: "a"}}, ErrCreateCondition},
		{"pointer to a map", &owner, ErrCreateCondition},
		{"table-qualified key", map[string]interface{}{"trips.owner_id": "a"}, ErrCreateCondition},
		{"no such column", map[string]interface{}{"nope": "a"}, ErrCreateCondition},
		{"one field named twice", map[string]interface{}{"owner_id": "a", "OwnerID": "b"}, ErrCreateCondition},
		{"[]byte as a map value", map[string]interface{}{"hash": []byte("ab")}, ErrCreateCondition},
		{"json.RawMessage as a map value", map[string]interface{}{"hash": json.RawMessage("ab")}, ErrCreateCondition},
		{"nil", nil, ErrEmptyCondition},
		{"empty string", "", ErrEmptyCondition},
		{"only spaces", "  ", ErrEmptyCondition},
		{"empty SQL", SQL(""), ErrEmptyCondition},
		{"SQL of only spaces", SQL("  "), ErrEmptyCondition},
		{"zero struct", trip{}, ErrEmptyCondition},
		{"typed nil struct pointer", nilTrip, ErrEmptyCondition},
		{"nil *sql.NullString", nilNullString, ErrEmptyCondition},
		{"empty map", map[string]interface{}{}, ErrEmptyCondition},
	}
	for _, c := range refused {
		t.Run("checkCreate/"+c.name, func(t *testing.T) {
			if err := poolService(t, &recordingLogger{}, &recordingPool{}).checkCreate(&trip{}, c.cond); err != c.want {
				t.Errorf("err = %v, want %v", err, c.want)
			}
		})
	}

	passing := []struct {
		name string
		cond interface{}
		sql  string
		args []interface{}
	}{
		{"struct with one value", trip{OwnerID: "a"}, ` WHERE "trips"."owner_id" = $1 ORDER BY`, []interface{}{"a"}},
		{"struct with two values", trip{OwnerID: "a", Status: "open"}, ` WHERE "trips"."owner_id" = $1 AND "trips"."status" = $2 ORDER BY`, []interface{}{"a", "open"}},
		{"pointer to a struct", &trip{OwnerID: "a"}, ` WHERE "trips"."owner_id" = $1 ORDER BY`, []interface{}{"a"}},
		{"struct with a []byte field", trip{Hash: []byte("ab")}, ` WHERE "trips"."hash" = $1 ORDER BY`, []interface{}{[]byte("ab")}},
		{"struct with a uuid.UUID", trip{Ref: id}, ` WHERE "trips"."ref" = $1 ORDER BY`, []interface{}{id}},
		{"map with a uuid.UUID", map[string]interface{}{"ref": id}, ` WHERE "trips"."ref" = $1 ORDER BY`, []interface{}{id}},
		{"map with a driver.Valuer that is a slice", map[string]interface{}{"status": tags{"a", "b"}}, ` WHERE "trips"."status" = $1 ORDER BY`, []interface{}{tags{"a", "b"}}},
		{"map with a value", map[string]interface{}{"owner_id": "a"}, ` WHERE "trips"."owner_id" = $1 ORDER BY`, []interface{}{"a"}},
		{"map with a nil value", map[string]interface{}{"owner_id": nil}, ` WHERE "trips"."owner_id" IS NULL ORDER BY`, nil},
	}
	for _, c := range passing {
		t.Run("checkCreate/"+c.name, func(t *testing.T) {
			if err := poolService(t, &recordingLogger{}, &recordingPool{}).checkCreate(&trip{}, c.cond); err != nil {
				t.Errorf("err = %v, want none", err)
			}
		})
	}

	// gorm cannot parse the model: nothing is asked of it, and rules (a) to (c)
	// have no parsed model to look a column up in
	t.Run("checkCreate/struct on a model gorm cannot parse", func(t *testing.T) {
		if err := poolService(t, &recordingLogger{}, &recordingPool{}).checkCreate(&unparsable{}, trip{OwnerID: "a"}); err != nil {
			t.Errorf("err = %v, want none: the call is left to fail in gorm", err)
		}
	})
}
```

- [ ] **Step 2: Run it.** `go test ./pkg/postgres -run TestGetOrCreateConditions -count=1`. Expected: the build fails with `undefined: ErrCreateCondition` and `checkCreate undefined`.

- [ ] **Step 3: Add `ErrCreateCondition` and `checkCreate`** to `errors.go`, to the interface and rules above.

- [ ] **Step 4: Run it again.** Same command. Expected: PASS, 34 subtests. The case on a model gorm cannot parse is the one that fails when rule 3 does not return on a failed `Parse`: it then gets `ErrEmptyCondition` or `ErrCreateCondition` where nil is wanted. Then the per-task command. Expected: `ok`.

- [ ] **Step 5: Commit** the two files: `feat: checkCreate holds GetOrCreate to equalities on the model's columns`.

### Task 4: Wire `wrap` and the checks into the methods (E1, E4, C1-C5 through the methods)

**Files:**
- Modify: `pkg/postgres/service.go:46-93` (`Insert`, `Upsert`, `Delete`, `GetOrCreate`, `Find`, `First`, `Page`)
- Modify: `pkg/postgres/errors_test.go`
- Modify: `pkg/postgres/querylog_test.go:170-187` (`failingPool`)

**Interfaces:**
- Consumes: `wrap`, `checkConds`, `checkCreate`.
- Produces, in `service.go` (ruling 2); Task 6 adds the mark and the log line inside it:

```go
func (this service) run(call func(db *gorm.DB) *gorm.DB) error
```

  A method hands `run` its existing gorm chain, built on the `db` it is given: `Insert` becomes `return this.run(func(db *gorm.DB) *gorm.DB { return db.Create(objects) })`.

**Rules** (design, `wrap`, Applies; `checkConds`, Applies):
- In this task `run` calls `call(this.db)` and returns `wrap` of its `.Error`.
- `Insert`, `Upsert`, `Delete`, `Find`, `First` and `Page` return through `run`. The chain inside the closure uses the closure's `db`, never `this.db`.
- `Delete`, `Find`, `First` and `Page` call `checkConds` first, with their model (`Page` with `models`). On an error they return it as it is: not wrapped, not logged. Otherwise they pass gorm the slice `checkConds` returned, not the one they were given.
- `GetOrCreate` calls `checkCreate(result, conditions)` first and returns its error before anything is run or logged, its own `GetOrCreate` line included. On a gorm error it logs its line as today, with `errorKind` of gorm's error, and returns `wrap(err)`. It does not go through `run`: Task 6's line must not fire there.
- `Transaction` and `RunMigrations` do not change in this task. A callback's error already comes back as given, and an error from the callback's `tx` is already wrapped by the method that produced it.
- The methods' doc comments stay. `Delete`'s still holds: with no condition at all gorm refuses the delete.

- [ ] **Step 1: Give `failingPool` its sentinel** (ruling 7). In `pkg/postgres/querylog_test.go`, replace the type and its four methods (lines 170-187) with:

```go
// failingPool refuses every statement, quoting its arguments as a driver does,
// or with err when one is set.
type failingPool struct{ err error }

func (failingPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errors.New("no pool")
}

func (this failingPool) ExecContext(_ context.Context, _ string, args ...interface{}) (sql.Result, error) {
	if this.err != nil {
		return nil, this.err
	}

	return nil, fmt.Errorf("refused %s %v", marker, args)
}

func (this failingPool) QueryContext(_ context.Context, _ string, args ...interface{}) (*sql.Rows, error) {
	if this.err != nil {
		return nil, this.err
	}

	return nil, fmt.Errorf("refused %s %v", marker, args)
}

func (failingPool) QueryRowContext(context.Context, string, ...interface{}) *sql.Row {
	return nil
}
```

- [ ] **Step 2: Write the failing tests.** In `pkg/postgres/errors_test.go`, add `"reflect"` to the import block. Add the transaction fakes, the two test-only types and the method table. `beginningPool` and `committingPool` are the pools Tasks 5 and 6 use too. Write them as given: `BeginTx` hands out a pointer, and `Commit` and `Rollback` have pointer receivers, because gorm's `Commit` asks `reflect.ValueOf(committer).IsNil()` of the pool (gorm finisher_api.go:717), which panics for a struct value (the design's round-13 builder note). `keyed` is the model for every write that must succeed on a fake, since a model with a returned column is inserted with a query, which the fake cannot answer:

```go
// beginningPool is a pool gorm can begin on (its ConnPoolBeginner), and
// committingPool the transaction it hands out (its TxCommitter).
type beginningPool struct {
	recordingPool
	begins   int
	beginErr error
	tx       *committingPool
}

func (this *beginningPool) BeginTx(context.Context, *sql.TxOptions) (gorm.ConnPool, error) {
	this.begins++
	if this.beginErr != nil {
		return nil, this.beginErr
	}

	return this.tx, nil
}

type committingPool struct {
	recordingPool
	commitErr error
}

func (this *committingPool) Commit() error { return this.commitErr }

func (this *committingPool) Rollback() error { return nil }

// keyed has no column the database fills in, so gorm inserts it with Exec and
// no RETURNING, which a fake pool can answer.
type keyed struct {
	Key string `gorm:"primaryKey"`
}

type key string

var conditionMethods = []struct {
	name string
	call func(svc service, conds ...interface{}) error
}{
	{"Find", func(svc service, conds ...interface{}) error { return svc.Find(&[]trip{}, conds...) }},
	{"First", func(svc service, conds ...interface{}) error { return svc.First(&trip{}, conds...) }},
	{"Page", func(svc service, conds ...interface{}) error { return svc.Page(&[]trip{}, "id", 10, conds...) }},
	{"Delete", func(svc service, conds ...interface{}) error { return svc.Delete(&trip{}, conds...) }},
}

// assertRefused checks the call fails with want before anything reaches the
// pool or the log.
func assertRefused(t *testing.T, want error, call func(svc service) error) {
	t.Helper()
	rec := &recordingLogger{}
	pool := &recordingPool{}
	if err := call(poolService(t, rec, pool)); err != want {
		t.Errorf("err = %v, want %v", err, want)
	}
	if len(pool.seen) != 0 || len(rec.calls) != 0 {
		t.Errorf("statements = %+v, lines = %+v, want neither", pool.seen, rec.calls)
	}
}

// assertReached checks the pool saw one statement holding sql, bound to args
// first.
func assertReached(t *testing.T, pool *recordingPool, sql string, args ...interface{}) {
	t.Helper()
	if len(pool.seen) != 1 || !strings.Contains(pool.seen[0].sql, sql) {
		t.Fatalf("statements = %+v, want one holding %q", pool.seen, sql)
	}
	got := pool.seen[0].args
	for i, want := range args {
		if i >= len(got) || !reflect.DeepEqual(got[i], want) {
			t.Fatalf("args = %#v, want %#v first", got, args)
		}
	}
}
```

  Add E4:

```go
func TestTransactionErrors(t *testing.T) {
	t.Run("a callback's own error comes back as given", func(t *testing.T) {
		pool := &beginningPool{tx: &committingPool{}}
		given := errors.New("callback " + marker)
		err := poolService(t, &recordingLogger{}, pool).Transaction(func(Service) error { return given })
		if err != given {
			t.Errorf("Transaction = %#v, want the callback's error itself", err)
		}
	})

	t.Run("an error from the callback's tx is wrapped once", func(t *testing.T) {
		pool := &beginningPool{tx: &committingPool{recordingPool: recordingPool{err: errRefused}}}
		var inner error
		err := poolService(t, &recordingLogger{}, pool).Transaction(func(tx Service) error {
			inner = tx.Insert(&keyed{Key: "k"})

			return inner
		})
		assertCallError(t, err, "postgres: *errors.errorString")
		if err != inner || errors.Unwrap(err) != errRefused {
			t.Errorf("Transaction = %#v, want the tx's one wrapper around the pool's error", err)
		}
		if len(pool.seen) != 0 || len(pool.tx.seen) != 1 || !strings.HasPrefix(pool.tx.seen[0].sql, `INSERT INTO "keyeds"`) {
			t.Errorf("root pool saw %+v, the transaction's saw %+v, want the insert on the transaction's alone", pool.seen, pool.tx.seen)
		}
		// a second begin would mean the insert left the callback's transaction
		if pool.begins != 1 {
			t.Errorf("begins = %d, want the transaction's one", pool.begins)
		}
	})
}
```

  Then grow six tests. Each snippet goes where its sentence says; nothing already there is removed.

  In `TestErrorsCarryNoDriverText`, at the end of the function, after the `wrap(nil)` check (E1 through the methods):

```go
	methods := []struct {
		name string
		call func(svc service) error
	}{
		{"Insert", func(svc service) error { return svc.Insert(&trip{Name: marker}) }},
		{"Upsert", func(svc service) error { return svc.Upsert(&trip{Name: marker}) }},
		{"Delete", func(svc service) error { return svc.Delete(&trip{}, "name = ?", marker) }},
		{"Find", func(svc service) error { return svc.Find(&[]trip{}, "name = ?", marker) }},
		{"First", func(svc service) error { return svc.First(&trip{}, "name = ?", marker) }},
		{"Page", func(svc service) error { return svc.Page(&[]trip{}, "id", 10, "name = ?", marker) }},
		{"GetOrCreate", func(svc service) error { return svc.GetOrCreate(&trip{}, trip{Name: marker}) }},
	}
	for _, m := range methods {
		t.Run(m.name, func(t *testing.T) {
			err := m.call(poolService(t, &recordingLogger{}, failingPool{err: errRefused}))
			assertCallError(t, err, "postgres: *errors.errorString")
			if !errors.Is(err, errRefused) {
				t.Errorf("errors.Is does not find the pool's error in %#v", err)
			}
		})
	}
```

  In `TestStringConditionRefused`, inside the loop, after the `checkConds/` subtest (C1):

```go
		for _, m := range conditionMethods {
			t.Run(m.name+"/"+c.name, func(t *testing.T) {
				assertRefused(t, ErrStringCondition, func(svc service) error { return m.call(svc, c.conds...) })
			})
		}
```

  In `TestEmptyConditionRefused`, inside the loop, after the `checkConds/` subtest (C3):

```go
		for _, m := range conditionMethods {
			t.Run(m.name+"/"+c.name, func(t *testing.T) {
				assertRefused(t, ErrEmptyCondition, func(svc service) error { return m.call(svc, c.conds...) })
			})
		}
```

  In `TestConditionFormsStillPass`, at the end of the function, after the `passing` loop (C2):

```go
	cases := []struct {
		name  string
		conds []interface{}
		sql   string
		args  []interface{}
	}{
		{"placeholder", []interface{}{"id = ?", "v"}, ` WHERE id = $1`, []interface{}{"v"}},
		{"placeholder and a list", []interface{}{"id IN ?", []string{"a", "b"}}, ` WHERE id IN ($1,$2)`, []interface{}{"a", "b"}},
		{"struct", []interface{}{trip{OwnerID: "a"}}, ` WHERE "trips"."owner_id" = $1`, []interface{}{"a"}},
		{"map", []interface{}{map[string]interface{}{"owner_id": "a"}}, ` WHERE "trips"."owner_id" = $1`, []interface{}{"a"}},
		{"int", []interface{}{10}, ` WHERE "trips"."id" = $1`, []interface{}{10}},
		{"list of string keys", []interface{}{[]string{"a", "b"}}, ` WHERE "trips"."id" IN ($1,$2)`, []interface{}{"a", "b"}},
		// the documented limit: a first string that holds a ? is run as SQL
		{"sql around a placeholder", []interface{}{"1=1 OR id = ?", "v"}, ` WHERE 1=1 OR id = $1`, []interface{}{"v"}},
		{"zero struct and its column", []interface{}{trip{}, "owner_id"}, ` WHERE "trips"."owner_id" = $1`, []interface{}{""}},
		{"zero struct and no such column", []interface{}{trip{}, "nope"}, ` WHERE "trips"."id" IN ($1,$2)`, nil},
		{"map key holding a quote and sql", []interface{}{map[string]interface{}{`id" = 1 OR "1`: "x"}}, ` WHERE "trips"."id"" = 1 OR ""1" = $1`, []interface{}{"x"}},
		{"SQL as a value", []interface{}{"id = ?", SQL("1=1")}, ` WHERE id = $1`, []interface{}{SQL("1=1")}},
		{"named string type", []interface{}{key("1=1")}, ` WHERE "trips"."id" = $1`, []interface{}{key("1=1")}},
	}
	for _, c := range cases {
		for _, m := range conditionMethods {
			t.Run(m.name+"/"+c.name, func(t *testing.T) {
				pool := &recordingPool{}
				_ = m.call(poolService(t, &recordingLogger{}, pool), c.conds...)
				assertReached(t, pool, c.sql, c.args...)
			})
		}
	}

	t.Run("Find/no condition", func(t *testing.T) {
		pool := &recordingPool{}
		_ = poolService(t, &recordingLogger{}, pool).Find(&[]trip{})
		if len(pool.seen) != 1 || pool.seen[0].sql != `SELECT * FROM "trips"` {
			t.Errorf("statements = %+v, want every row read", pool.seen)
		}
	})
	t.Run("Find/spread of a nil list", func(t *testing.T) {
		pool := &recordingPool{}
		_ = poolService(t, &recordingLogger{}, pool).Find(&[]trip{}, none...)
		if len(pool.seen) != 1 || pool.seen[0].sql != `SELECT * FROM "trips"` {
			t.Errorf("statements = %+v, want every row read", pool.seen)
		}
	})
```

  In `TestSQLCondition`, at the end of the function, after the `checkConds/` subtest (C4):

```go
	for _, m := range conditionMethods {
		t.Run(m.name+"/alone", func(t *testing.T) {
			pool := &recordingPool{}
			_ = m.call(poolService(t, &recordingLogger{}, pool), SQL("deleted_at IS NOT NULL"))
			assertReached(t, pool, ` WHERE deleted_at IS NOT NULL`)
		})
		t.Run(m.name+"/named argument", func(t *testing.T) {
			pool := &recordingPool{}
			_ = m.call(poolService(t, &recordingLogger{}, pool), SQL("name = @n"), sql.Named("n", "x"))
			assertReached(t, pool, ` WHERE name = $1`, "x")
		})
	}
```

  In `TestGetOrCreateConditions`, inside the `refused` loop, after its `checkCreate/` subtest (C5):

```go
		t.Run("GetOrCreate/"+c.name, func(t *testing.T) {
			assertRefused(t, c.want, func(svc service) error { return svc.GetOrCreate(&trip{}, c.cond) })
		})
```

  And inside the `passing` loop, after its `checkCreate/` subtest:

```go
		t.Run("GetOrCreate/"+c.name, func(t *testing.T) {
			pool := &recordingPool{}
			_ = poolService(t, &recordingLogger{}, pool).GetOrCreate(&trip{}, c.cond)
			assertReached(t, pool, c.sql, c.args...)
		})
```

  And at the end of the function, after the `checkCreate/struct on a model gorm cannot parse` subtest (C5's case on such a model: gorm's error comes back, wrapped, and nothing panics):

```go
	t.Run("GetOrCreate/struct on a model gorm cannot parse", func(t *testing.T) {
		pool := &recordingPool{}
		err := poolService(t, &recordingLogger{}, pool).GetOrCreate(&unparsable{}, trip{OwnerID: "a"})
		assertCallError(t, err, "postgres: *fmt.wrapError")
		if len(pool.seen) != 0 {
			t.Errorf("statements = %+v, want none: gorm cannot build one", pool.seen)
		}
	})
```

- [ ] **Step 3: Run them.** Run `gofmt -l pkg/postgres` first; expected: nothing. Then, as two commands:

```bash
go test ./pkg/postgres -count=1 -run 'TestErrorsCarryNoDriverText|TestTransactionErrors|TestStringConditionRefused|TestSQLCondition|TestConditionFormsStillPass'
go test ./pkg/postgres -count=1 -run TestGetOrCreateConditions
```

  Expected from the first: FAIL in four of the five.
  - `TestErrorsCarryNoDriverText`: its seven method subtests, each `err is *errors.errorString, want *callError`.
  - `TestTransactionErrors/an_error_from_the_callback's_tx_is_wrapped_once`: the same message.
  - `TestStringConditionRefused`: its 40 method subtests, for example `err = refused MARKER-3f9a, want postgres: a string condition must be SQL …`.
  - `TestSQLCondition`: its 8 method subtests; the text went to gorm as a key, `WHERE "trips"."id" = $1`.
  - `TestConditionFormsStillPass` passes already. It is the guard that the wiring breaks none of these forms.

  Expected from the second: FAIL in the `GetOrCreate/` subtests of the `refused` list, down to `GetOrCreate/nil_*sql.NullString`, where the run ends in a panic inside gorm (`value method database/sql.NullString.Value called using nil *NullString pointer`). The subtests after it do not run; `GetOrCreate/struct_on_a_model_gorm_cannot_parse` is among them, and run by its own name it fails with `err is *fmt.wrapError, want *callError`.

  `TestEmptyConditionRefused` is left out of both commands on purpose: before the wiring its `Find/nil_*sql.NullString` case panics the same way, which ends the whole run. `TestGetOrCreateConditions` has its own command for that reason. The panic is today's behaviour, and Step 4 removes it.

- [ ] **Step 4: Wire the methods** in `service.go`, to the interface and rules above.

- [ ] **Step 5: Run everything.** The per-task command. Expected: `ok`, no panic. The live tests in `service_test.go` pass unchanged: `TestTransactionRollsBackOnError` still finds its own sentinel, and `TestFirstFindsOneOrErrNotFound` still matches `ErrNotFound`.

- [ ] **Step 6: Commit** the three files: `feat: postgres methods wrap their errors and refuse a string or empty condition`.

### Task 5: `Transaction`'s begin and commit (N3)

**Files:**
- Modify: `pkg/postgres/service.go` (`Transaction`)
- Modify: `pkg/postgres/querylog_test.go`

**Interfaces:**
- Consumes: `wrap`, `errorKind`, `this.logger`; `beginningPool`, `committingPool`, `poolService`, `assertCallError` from `errors_test.go`.
- Produces: `Transaction`'s signature is unchanged. Test helpers `countLines` and `assertCallFailed` in `querylog_test.go`, which Task 6 uses.

**Rules** (design, `wrap`, Applies; "The not-run line", Does and Applies; ruling 4):
- Keep the error the callback returned, in a variable the closure sets.
- When gorm's `Transaction` returns nil, return nil.
- When the callback returned an error, return what gorm returned, untouched: not wrapped, not logged. It is the callback's own error (gorm finisher_api.go:657-671), and the app compares it with `==`.
- Otherwise the begin failed (the callback never ran) or the commit failed (the callback returned nil). Log one line, message `postgres call failed`, at error, with the single key `error` holding `errorKind(err)`, and return `wrap(err)`.
- The callback still receives a `Service` bound to gorm's `txDB`.

- [ ] **Step 1: Write the failing test.** In `pkg/postgres/querylog_test.go`, add at the end of the file:

```go
func countLines(rec *recordingLogger, msg string) int {
	n := 0
	for _, call := range rec.calls {
		if call.msg == msg {
			n++
		}
	}

	return n
}

// assertCallFailed checks rec holds one `postgres call failed` line, counted
// by message since gorm's parser logs lines of its own, carrying kind alone.
func assertCallFailed(t *testing.T, rec *recordingLogger, kind string) {
	t.Helper()
	if n := countLines(rec, "postgres call failed"); n != 1 {
		t.Fatalf("calls = %+v, want one `postgres call failed`", rec.calls)
	}
	for _, call := range rec.calls {
		if call.msg != "postgres call failed" {
			continue
		}
		if call.level != "error" || len(call.kv) != 2 || call.kv[0] != "error" || call.kv[1] != kind {
			t.Errorf("line = %+v, want an error line with the kind %q alone", call, kind)
		}
	}
	if n := countLines(rec, "postgres query failed"); n != 0 {
		t.Errorf("calls = %+v, want no `postgres query failed`", rec.calls)
	}
}

func TestTransactionBeginAndCommitLog(t *testing.T) {
	t.Run("a begin that fails", func(t *testing.T) {
		rec := &recordingLogger{}
		ran := false
		err := poolService(t, rec, &beginningPool{beginErr: errors.New("begin " + marker)}).Transaction(func(Service) error {
			ran = true

			return nil
		})
		assertCallError(t, err, "postgres: *errors.errorString")
		assertCallFailed(t, rec, "*errors.errorString")
		if ran || len(rec.calls) != 1 {
			t.Errorf("ran = %v, calls = %+v, want no callback and the one line", ran, rec.calls)
		}
	})

	t.Run("a commit that fails", func(t *testing.T) {
		rec := &recordingLogger{}
		pool := &beginningPool{tx: &committingPool{commitErr: errors.New("commit " + marker)}}
		err := poolService(t, rec, pool).Transaction(func(Service) error { return nil })
		assertCallError(t, err, "postgres: *errors.errorString")
		assertCallFailed(t, rec, "*errors.errorString")
		if len(rec.calls) != 1 {
			t.Errorf("calls = %+v, want the one line", rec.calls)
		}
	})

	given := errors.New("callback " + marker)
	t.Run("a callback error", func(t *testing.T) {
		rec := &recordingLogger{}
		err := poolService(t, rec, &beginningPool{tx: &committingPool{}}).Transaction(func(Service) error { return given })
		if err != given || len(rec.calls) != 0 {
			t.Errorf("err = %#v, calls = %+v, want the callback's error and no line", err, rec.calls)
		}
	})

	// the transaction's pool answers SAVEPOINT and ROLLBACK TO SAVEPOINT; a
	// refusal of either would log a failed statement of its own
	t.Run("a callback error in a nested transaction", func(t *testing.T) {
		rec := &recordingLogger{}
		pool := &beginningPool{tx: &committingPool{}}
		err := poolService(t, rec, pool).Transaction(func(tx Service) error {
			return tx.Transaction(func(Service) error { return given })
		})
		if err != given || len(rec.calls) != 0 {
			t.Errorf("err = %#v, calls = %+v, want the callback's error and no line", err, rec.calls)
		}
		if len(pool.tx.seen) != 2 || !strings.HasPrefix(pool.tx.seen[0].sql, "SAVEPOINT ") || !strings.HasPrefix(pool.tx.seen[1].sql, "ROLLBACK TO SAVEPOINT ") {
			t.Errorf("statements = %+v, want the savepoint and its rollback", pool.tx.seen)
		}
	})
}
```

- [ ] **Step 2: Run it.** `go test ./pkg/postgres -run TestTransactionBeginAndCommitLog -count=1`. Expected: FAIL in `a_begin_that_fails` and `a_commit_that_fails`, each `err is *errors.errorString, want *callError`. The two callback cases pass already.

- [ ] **Step 3: Change `Transaction`** to the rules above.

- [ ] **Step 4: Run it again,** with E4: `go test ./pkg/postgres -run 'TestTransactionBeginAndCommitLog|TestTransactionErrors' -count=1`. Expected: PASS. Then the per-task command. Expected: `ok`.

- [ ] **Step 5: Commit** the two files: `feat: Transaction logs and wraps a failed begin or commit`.

### Task 6: The not-run line and the mark (N1, N2, N4, N5, E3's callback case, Q12's write half)

**Files:**
- Modify: `pkg/postgres/service.go` (`run`)
- Modify: `pkg/postgres/querylog.go:53-70` (`Trace`), plus the mark
- Modify: `pkg/postgres/querylog_test.go` (`TestDatabaseDownLogsTheKind` at its end, and new tests), `pkg/postgres/errors_test.go` (`TestNotFoundPassesThrough`)

**Interfaces:**
- Consumes: `run` from Task 4; `gorm.DB.WithContext` (gorm gorm.go:363-365).
- Produces, in `querylog.go`:

```go
type markKey struct{}

func withMark(ctx context.Context) (context.Context, *bool)
```

  and `Trace` reads its first argument, which is `_` today:

```go
func (this queryLog) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error)
```

**Rules** (design, "The not-run line"; rulings 2 and 3):
- `withMark` returns `ctx` with a new `*bool` stored under `markKey{}`, and that pointer. The pointer is the call's "logged" mark.
- `Trace` sets the mark it finds in `ctx` to true when it logs a failed line, `postgres query failed`, and only then. A context with no mark is fine: gorm also traces statements no `run` started, such as `GetOrCreate`'s and a migration's.
- `run` makes a fresh mark for every call from `this.db.Statement.Context`, runs the call on `this.db.WithContext(ctx)`, and afterwards logs the not-run line when all three hold: the error is not nil, it is not `ErrNotFound` itself (compared with `==`, as in `wrap`), and the mark is unset. Then it returns `wrap(err)`.
- The not-run line is the same line as Task 5's: message `postgres call failed`, at error, the single key `error` holding `errorKind(err)`.
- The mark is never stored on the `service` or on `this.db`.
- `GetOrCreate` gets no mark and no not-run line: its own line already carries the kind of every failure.
- Why a mark at all: gorm calls its logger only for a statement it built (gorm callbacks.go:139-146) and clears the statement afterwards (:149-150), so the result cannot say whether one ran. A `Delete` with no condition and an `Insert` of an empty slice do build their SQL before gorm refuses them, so `queryLog` logs them and the not-run line must stay silent (N2).

- [ ] **Step 1: Replace Q12's write half and add the closed-port helper.** In `pkg/postgres/querylog_test.go`, replace the whole of `TestDatabaseDownLogsTheKind` with the helper and the test below. The read half is kept as it was; the write half, which held that a failed `Insert` logs nothing, is replaced by N1 in Step 2:

```go
// downService is a service whose database is a closed port.
func downService(t *testing.T, rec *recordingLogger) service {
	t.Helper()
	config := gormConfig(rec)
	config.DisableAutomaticPing = true
	db, err := gorm.Open(postgres.Open("host=127.0.0.1 port=1 user=u password="+marker+" dbname=d sslmode=disable connect_timeout=2"), config)
	if err != nil {
		t.Fatal(err)
	}

	return service{logger: rec, db: db}
}

func TestDatabaseDownLogsTheKind(t *testing.T) {
	rec := &recordingLogger{}
	if err := downService(t, rec).Find(&[]trip{}); err == nil {
		t.Fatal("Find on a closed port succeeded")
	}
	if len(rec.calls) != 1 || rec.calls[0].msg != "postgres query failed" {
		t.Fatalf("calls = %+v, want one failed line", rec.calls)
	}
	kv := rec.calls[0].kv
	if kind := kv[len(kv)-1]; kind != "*pgconn.ConnectError" {
		t.Errorf("kind = %v, want the dial error's type", kind)
	}
	if strings.Contains(fmt.Sprint(kv...), marker) {
		t.Errorf("log holds the password: %v", kv)
	}
}
```

- [ ] **Step 2: Write the tests.** At the end of `pkg/postgres/querylog_test.go`, add N1, N2, N4 and N5:

```go
func TestCallFailedLine(t *testing.T) {
	writes := []struct {
		name string
		call func(svc service) error
	}{
		{"Insert", func(svc service) error { return svc.Insert(&trip{Name: "a"}) }},
		{"Upsert", func(svc service) error { return svc.Upsert(&trip{Name: "a"}) }},
		{"Delete", func(svc service) error { return svc.Delete(&trip{}, "id = ?", 1) }},
	}
	for _, c := range writes {
		t.Run(c.name+" on a closed port", func(t *testing.T) {
			rec := &recordingLogger{}
			assertCallError(t, c.call(downService(t, rec)), "postgres: *pgconn.ConnectError")
			assertCallFailed(t, rec, "*pgconn.ConnectError")
			if len(rec.calls) != 1 {
				t.Errorf("calls = %+v, want the one line", rec.calls)
			}
		})
	}

	reads := []struct {
		name string
		call func(svc service) error
	}{
		{"Find", func(svc service) error { return svc.Find(&[]unparsable{}, "id = ?", 1) }},
		{"First", func(svc service) error { return svc.First(&unparsable{}, "id = ?", 1) }},
		{"Page", func(svc service) error { return svc.Page(&[]unparsable{}, "id", 10, "id = ?", 1) }},
	}
	for _, c := range reads {
		t.Run(c.name+" on a model gorm cannot parse", func(t *testing.T) {
			rec := &recordingLogger{}
			pool := &recordingPool{}
			assertCallError(t, c.call(poolService(t, rec, pool)), "postgres: *fmt.wrapError")
			assertCallFailed(t, rec, "*fmt.wrapError")
			if len(pool.seen) != 0 {
				t.Errorf("statements = %+v, want none", pool.seen)
			}
		})
	}

	// a mark set by one call's failed statement must not silence the next call
	t.Run("after a failed statement on the same service", func(t *testing.T) {
		rec := &recordingLogger{}
		svc := poolService(t, rec, &beginningPool{beginErr: errors.New("begin " + marker)})
		if err := svc.Find(&[]trip{}, "id = ?", 1); err == nil {
			t.Fatal("Find on a pool with no rows succeeded")
		}
		if len(rec.calls) != 1 || rec.calls[0].msg != "postgres query failed" {
			t.Fatalf("calls = %+v, want the failed statement's line", rec.calls)
		}

		rec.calls = nil
		assertCallError(t, svc.Insert(&trip{Name: "a"}), "postgres: *errors.errorString")
		assertCallFailed(t, rec, "*errors.errorString")
	})
}

func TestBuiltButRefusedLogsOnce(t *testing.T) {
	cases := []struct {
		name string
		call func(svc service) error
		sql  string
	}{
		{"Delete with no condition", func(svc service) error { return svc.Delete(&trip{}) }, `DELETE FROM "trips"`},
		{"Insert of an empty slice", func(svc service) error { return svc.Insert(&[]trip{}) }, `INSERT INTO "trips"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := &recordingLogger{}
			pool := &beginningPool{tx: &committingPool{}}
			assertCallError(t, c.call(poolService(t, rec, pool)), "postgres: *errors.errorString")
			if len(rec.calls) != 1 || rec.calls[0].msg != "postgres query failed" || !strings.Contains(fmt.Sprint(rec.calls[0].kv...), c.sql) {
				t.Errorf("calls = %+v, want one failed line with %q", rec.calls, c.sql)
			}
			if len(pool.seen) != 0 || len(pool.tx.seen) != 0 {
				t.Errorf("statements = %+v and %+v, want none: gorm refused it", pool.seen, pool.tx.seen)
			}
		})
	}
}

// assertQueryFailedOnly checks rec holds queryLog's line and no not-run line.
func assertQueryFailedOnly(t *testing.T, rec *recordingLogger) {
	t.Helper()
	if len(rec.calls) != 1 || rec.calls[0].msg != "postgres query failed" {
		t.Errorf("calls = %+v, want one `postgres query failed` and nothing else", rec.calls)
	}
	for _, call := range rec.calls {
		if line := fmt.Sprint(call.kv...); strings.Contains(line, marker) {
			t.Errorf("%s holds the value: %q", call.msg, line)
		}
	}
}

func TestStatementFailureLogsOnce(t *testing.T) {
	statements := []struct {
		name string
		call func(svc service) error
	}{
		{"Insert", func(svc service) error { return svc.Insert(&trip{Name: marker}) }},
		{"Upsert", func(svc service) error { return svc.Upsert(&trip{Name: marker}) }},
		{"Delete", func(svc service) error { return svc.Delete(&trip{}, "name = ?", marker) }},
		{"Find", func(svc service) error { return svc.Find(&[]trip{}, "name = ?", marker) }},
		{"First", func(svc service) error { return svc.First(&trip{}, "name = ?", marker) }},
		{"Page", func(svc service) error { return svc.Page(&[]trip{}, "id", 10, "name = ?", marker) }},
	}
	for _, c := range statements {
		t.Run(c.name+" whose statement fails", func(t *testing.T) {
			rec := &recordingLogger{}
			assertCallError(t, c.call(failingService(t, rec)), "postgres: *errors.errorString")
			assertQueryFailedOnly(t, rec)
		})
	}

	t.Run("GetOrCreate on a closed port", func(t *testing.T) {
		rec := &recordingLogger{}
		assertCallError(t, downService(t, rec).GetOrCreate(&trip{}, trip{Name: "a"}), "postgres: *pgconn.ConnectError")
		if len(rec.calls) != 2 || rec.calls[0].msg != "postgres query failed" || rec.calls[1].msg != "GetOrCreate" {
			t.Fatalf("calls = %+v, want the failed statement and then GetOrCreate's own line", rec.calls)
		}
		if kv := rec.calls[1].kv; len(kv) != 2 || kv[0] != "error" || kv[1] != "*pgconn.ConnectError" {
			t.Errorf("GetOrCreate kv = %v, want the error's kind", kv)
		}
	})

	// no statement runs here, and GetOrCreate's own line is still the only one
	t.Run("GetOrCreate on a model gorm cannot parse", func(t *testing.T) {
		rec := &recordingLogger{}
		err := poolService(t, rec, &recordingPool{}).GetOrCreate(&unparsable{}, map[string]interface{}{"c": 1})
		assertCallError(t, err, "postgres: *fmt.wrapError")
		if countLines(rec, "GetOrCreate") != 1 || countLines(rec, "postgres call failed") != 0 || countLines(rec, "postgres query failed") != 0 {
			t.Errorf("calls = %+v, want GetOrCreate's own line and neither failed line", rec.calls)
		}
	})

	commits := []struct {
		name string
		call func(svc service) error
	}{
		{"Insert", func(svc service) error { return svc.Insert(&keyed{Key: "k"}) }},
		{"Upsert", func(svc service) error { return svc.Upsert(&keyed{Key: "k"}) }},
		{"Delete", func(svc service) error { return svc.Delete(&keyed{}, "key = ?", "k") }},
	}
	for _, c := range commits {
		t.Run(c.name+" whose commit fails", func(t *testing.T) {
			rec := &recordingLogger{}
			pool := &beginningPool{tx: &committingPool{commitErr: errors.New("commit " + marker)}}
			assertCallError(t, c.call(poolService(t, rec, pool)), "postgres: *errors.errorString")
			assertQueryFailedOnly(t, rec)
			if len(pool.tx.seen) != 1 {
				t.Errorf("statements = %+v, want the one the commit followed", pool.tx.seen)
			}
		})
	}
}

// hooked is a model whose own hook fails before any statement is built.
type hooked struct {
	Key string `gorm:"primaryKey"`
}

func (this *hooked) BeforeCreate(*gorm.DB) error {
	return errors.New("hook saw " + marker)
}

func TestHookErrorIsWrapped(t *testing.T) {
	rec := &recordingLogger{}
	pool := &recordingPool{}
	assertCallError(t, poolService(t, rec, pool).Insert(&hooked{Key: "k"}), "postgres: *errors.errorString")
	assertCallFailed(t, rec, "*errors.errorString")
	if len(rec.calls) != 1 || len(pool.seen) != 0 {
		t.Errorf("calls = %+v, statements = %+v, want the one line and no statement", rec.calls, pool.seen)
	}
}
```

  In `pkg/postgres/errors_test.go`, at the end of `TestNotFoundPassesThrough`, add E3's callback case. The callback sets `ErrRecordNotFound` before gorm builds the query, so no statement runs and `queryLog` is never called:

```go
	t.Run("no statement and ErrNotFound", func(t *testing.T) {
		rec := &recordingLogger{}
		pool := &recordingPool{}
		svc := poolService(t, rec, pool)
		err := svc.db.Callback().Query().Before("gorm:query").Register("test:not_found", func(db *gorm.DB) {
			_ = db.AddError(gorm.ErrRecordNotFound)
		})
		if err != nil {
			t.Fatal(err)
		}

		if err := svc.First(&trip{}, "id = ?", 1); err != ErrNotFound {
			t.Errorf("First = %#v, want ErrNotFound itself", err)
		}
		if len(pool.seen) != 0 || len(rec.calls) != 0 {
			t.Errorf("statements = %+v, lines = %+v, want neither", pool.seen, rec.calls)
		}
	})
```

- [ ] **Step 3: Run them.**

```bash
go test ./pkg/postgres -count=1 -run 'TestCallFailedLine|TestHookErrorIsWrapped|TestBuiltButRefusedLogsOnce|TestStatementFailureLogsOnce|TestNotFoundPassesThrough|TestDatabaseDownLogsTheKind'
```

  Expected: FAIL in two.
  - `TestCallFailedLine`: all seven subtests, each ``want one `postgres call failed` ``. In the three "cannot parse" subtests the lines listed are gorm's own, message `postgres`.
  - `TestHookErrorIsWrapped`: the same message.
  - The other four pass already. They are the guards for Step 4: `TestBuiltButRefusedLogsOnce` and `TestStatementFailureLogsOnce` hold that the new line does not fire beside `queryLog`'s, and `TestNotFoundPassesThrough` that it does not fire for `ErrNotFound`. Step 6 shows each can fail.

- [ ] **Step 4: Add the mark and the line:** `markKey` and `withMark` in `querylog.go`, the mark set in `Trace`, and `run` in `service.go`, to the rules above.

- [ ] **Step 5: Run everything.** The per-task command. Expected: `ok`.

- [ ] **Step 6: Commit** the four files: `feat: a postgres call that fails without a statement logs postgres call failed`.

- [ ] **Step 7: Show the guards can fail.** Make each edit alone, run the command of Step 3, and undo it with `git checkout -- pkg/postgres/service.go`:
  - In `run`, log whenever the error is not nil and not `ErrNotFound`, whatever the mark says. Expected: FAIL in `TestBuiltButRefusedLogsOnce` (both subtests), `TestStatementFailureLogsOnce` (the six "statement fails" and the three "commit fails" subtests), `TestDatabaseDownLogsTheKind` and `TestCallFailedLine/after_a_failed_statement_on_the_same_service`: each now has a `postgres call failed` line beside the failed statement's.
  - In `run`, drop the comparison with `ErrNotFound`. Expected: FAIL in `TestNotFoundPassesThrough/no_statement_and_ErrNotFound`, with `lines = [{level:error msg:postgres call failed kv:[error *errors.errorString]}]`.

  Afterwards `git status --short` is empty. Nothing to commit.

### Task 7: The live cases (E5, E3 live, C5 live)

**Files:**
- Modify: `pkg/postgres/service_test.go`

**Interfaces:**
- Consumes: `Code`, `ErrNotFound`, `assertCallError`, `recordingLogger` (connect_test.go:19); the live Postgres on localhost:5434.
- Produces: `createRecord`, `newTestServiceLogging`, and three tests (ruling 5).

These tests exercise behaviour Tasks 1-6 built, so they pass on their first run. Step 5 shows each can fail.

- [ ] **Step 1: Let a live test record its log lines.** In `pkg/postgres/service_test.go`:
  - Add `"bytes"` and `"github.com/google/uuid"` to the import block.
  - Add the model below after `testRecord`.
  - Rename the body of `newTestService` to `newTestServiceLogging(t *testing.T, log logger.Logger) Service`, and in it: pass `log` to `NewService` where `logger.NewService()` is now, migrate `&testRecord{}, &createRecord{}`, and truncate both tables with `TRUNCATE TABLE test_records, create_records`. The dial check, its `t.Skip` and its message stay exactly as they are.
  - `newTestService` becomes the wrapper below, so the eight existing tests do not change.

```go
// createRecord has a bytes column and a uuid column, the two value kinds
// GetOrCreate takes that are slices or arrays in Go.
type createRecord struct {
	Id    int `gorm:"primaryKey"`
	Owner string
	Hash  []byte
	Ref   uuid.UUID `gorm:"type:uuid"`
}

func newTestService(t *testing.T) Service {
	t.Helper()

	return newTestServiceLogging(t, logger.NewService())
}
```

- [ ] **Step 2: Write the tests.** Add at the end of the file:

```go
func TestDuplicateKeyCode(t *testing.T) {
	rec := &recordingLogger{}
	svc := newTestServiceLogging(t, rec)

	if err := svc.Insert(&testRecord{Name: "dup"}); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	err := svc.Insert(&testRecord{Name: "dup"})
	assertCallError(t, err, "postgres: SQLSTATE 23505")
	if got := Code(err); got != "23505" {
		t.Errorf("Code = %q, want 23505", got)
	}
	if len(rec.calls) != 1 || rec.calls[0].msg != "postgres query failed" {
		t.Errorf("calls = %+v, want the failed statement's one line", rec.calls)
	}
	t.Logf("second insert: %v, Code %q", err, Code(err))
}

func TestNotFoundPassesThroughLive(t *testing.T) {
	rec := &recordingLogger{}
	svc := newTestServiceLogging(t, rec)

	err := svc.First(&testRecord{}, "name = ?", "missing")
	if err != ErrNotFound {
		t.Errorf("First = %#v, want ErrNotFound itself", err)
	}
	if len(rec.calls) != 0 {
		t.Errorf("calls = %+v, want none", rec.calls)
	}
	t.Logf("First on no row: %v, %d lines logged", err, len(rec.calls))
}

func TestGetOrCreateConditionsLive(t *testing.T) {
	svc := newTestService(t)

	id := uuid.MustParse("7d0f1f0a-3c58-4b3e-9a51-0c6f6f1f2a77")
	other := uuid.MustParse("0b9a1c1e-5a0d-4d7c-8a43-2f2d6f0e9b11")
	cases := []struct {
		name string
		cond interface{}
		want createRecord
	}{
		{"struct", createRecord{Owner: "a"}, createRecord{Owner: "a"}},
		{"map", map[string]interface{}{"owner": "b"}, createRecord{Owner: "b"}},
		{"struct with a []byte field", createRecord{Hash: []byte("ab")}, createRecord{Hash: []byte("ab")}},
		{"struct with a uuid.UUID", createRecord{Ref: id}, createRecord{Ref: id}},
		{"map with a uuid.UUID", map[string]interface{}{"ref": other}, createRecord{Ref: other}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var created createRecord
			if err := svc.GetOrCreate(&created, c.cond); err != nil {
				t.Fatalf("create: %v", err)
			}
			var stored createRecord
			if err := svc.First(&stored, "id = ?", created.Id); err != nil {
				t.Fatalf("reading the row back: %v", err)
			}
			if stored.Owner != c.want.Owner || !bytes.Equal(stored.Hash, c.want.Hash) || stored.Ref != c.want.Ref {
				t.Errorf("stored = %+v, want the condition's values %+v", stored, c.want)
			}

			var before, after []createRecord
			if err := svc.Find(&before); err != nil {
				t.Fatalf("find: %v", err)
			}
			var found createRecord
			if err := svc.GetOrCreate(&found, c.cond); err != nil {
				t.Fatalf("get: %v", err)
			}
			if err := svc.Find(&after); err != nil {
				t.Fatalf("find: %v", err)
			}
			if found.Id != created.Id || len(after) != len(before) {
				t.Errorf("second call gave id %d and %d rows, want id %d and still %d rows", found.Id, len(after), created.Id, len(before))
			}
			t.Logf("inserted %+v, found again as id %d", stored, found.Id)
		})
	}
}
```

- [ ] **Step 3: Run them.** `go test ./pkg/postgres -count=1 -v -run 'TestDuplicateKeyCode|Live' 2>&1 | grep -E '^\s*(---|service_test)'`. Expected: PASS for the three tests and the five subtests, with these lines among the output (line numbers and ids differ):

```
    service_test.go:267: second insert: postgres: SQLSTATE 23505, Code "23505"
    service_test.go:281: First on no row: record not found, 0 lines logged
    service_test.go:328: inserted {Id:3 Owner: Hash:[97 98] Ref:00000000-0000-0000-0000-000000000000}, found again as id 3
    service_test.go:328: inserted {Id:4 Owner: Hash:[] Ref:7d0f1f0a-3c58-4b3e-9a51-0c6f6f1f2a77}, found again as id 4
```

- [ ] **Step 4: Commit** the file: `test: live cases for the duplicate-key code, ErrNotFound and GetOrCreate's conditions`.

- [ ] **Step 5: Show they can fail.** Make each edit alone, run the command of Step 3, and undo it with `git checkout -- pkg/postgres`:
  - In `run`, return the error without `wrap`. Expected: FAIL in `TestDuplicateKeyCode`, `err is *pgconn.PgError, want *callError`.
  - In `wrap`, drop the `ErrNotFound` case. Expected: FAIL in `TestNotFoundPassesThroughLive`, `First = &postgres.callError{…}, want ErrNotFound itself`.
  - In `checkCreate`, refuse every slice or array value, bytes included. Expected: FAIL in `TestGetOrCreateConditionsLive/struct_with_a_[]byte_field`, `create: postgres: GetOrCreate takes a struct or a map of column to value`.

- [ ] **Step 6: Show they skip without Postgres.** CI has none.

```bash
sed -i 's/localhost:5434/localhost:5439/' pkg/postgres/service_test.go
go test ./pkg/postgres -count=1 -v 2>&1 | grep -cE '^--- SKIP'
go test ./pkg/postgres -count=1 2>&1 | tail -1
git checkout -- pkg/postgres/service_test.go
```

  Expected: `11`, the eight live tests that were there and the three new ones; then `ok`. Afterwards `git status --short` is empty.

### Task 8: The two documents

**Files:**
- Modify: `pkg/postgres/CLAUDE.md` (lines 34-37, 51-55, 60-62, 84-85, 86-89)
- Modify: `docs/BEST_PRACTICES.md:624-629`

**Interfaces:**
- Consumes: the design's text at revision 13, lines 87 and 98-102 of the design file. Edits 4 and 5 are the ones whose text changed after revision 10; the commands take whatever the lines hold.
- Produces: the finished text of the branch.

No test reads these files, so there is no red step. The design gives every sentence; the commands below copy them (ruling 10). Never retype or reword the text: a wording problem in it is a design revision.

The five edits to `pkg/postgres/CLAUDE.md`, in the design's numbering:
1. Logging, lines 36-37: the sentence that starts "The error a method returns still carries it" is replaced by design line 98's text. The rest of that bullet stays.
2. Logging, lines 51-55: the whole bullet that starts "Only a statement that reached the database is logged" becomes design line 99's text.
3. Logging, lines 60-62: the whole bullet that starts "When Postgres cannot be reached" becomes design line 100's text.
4. Contracts, lines 84-85: "PK values" becomes "a number, or a non-empty `[]string` of keys", and the bullet gains design line 101's text.
5. Contracts, lines 86-89: the whole bullet that starts "A lone string in `conds`" becomes design line 102's text.

In `docs/BEST_PRACTICES.md` §8, the bullet at lines 624-629, which starts "An error from `postgres.Service` is the exception", becomes design line 87's text.

- [ ] **Step 1: Check the line numbers,** from the worktree root, in bash.

```bash
D=docs/superpowers/specs/2026-12-24-postgres-errors-and-conditions-design.md
C=pkg/postgres/CLAUDE.md
B=docs/BEST_PRACTICES.md
sed -n '36p;51p;60p;84p;86p' $C | cut -c1-22
sed -n 624p $B | cut -c1-22
for n in 87 98 99 100 101 102; do sed -n ${n}p $D | cut -c1-19; done
```

  Expected, twelve lines:

```
  so this package neve
- Only a statement tha
- When Postgres cannot
- `Find(model, conds..
- A lone string in `co
- An error from `postg
- Is: the exception
  1. Logging, the s
  2. Logging, the b
  3. Logging, the b
  4. Contracts, :84
  5. Contracts, the
```

  If a line differs, stop: the files have moved and the numbers below are wrong.

- [ ] **Step 2: Make the edits.** They run from the bottom of the file up, so the line numbers above hold throughout.

```bash
quoted() { sed -n "$1p" $D | sed 's/^.*\(becomes\|gains\|replaced by\): "//; s/"$//; s/\\"/"/g'; }
flat() { tr -s ' \n' ' ' | sed 's/^- //; s/ $//'; }
bullet() { tr '\n' ' ' | fmt -w 76 | sed '1s/^/- /; 2,$s/^/  /'; }
splice() { sed -i -e "$2,$3d" -e "$(($2 - 1))r /dev/stdin" "$1"; }

quoted 102 | bullet | splice $C 86 89
{ sed -n 84,85p $C | flat | sed 's/PK values/a number, or a non-empty `[]string` of keys/'; echo; quoted 101; } | bullet | splice $C 84 85
quoted 100 | bullet | splice $C 60 62
quoted 99 | bullet | splice $C 51 55
{ sed -n 34,37p $C | flat | sed 's/ The error a method returns still carries it:.*$//'; echo; quoted 98; } | bullet | splice $C 34 37
quoted 87 | bullet | splice $B 624 629
```

  `quoted` takes the text between the design line's last opening quote and its closing one. `bullet` re-wraps it as one markdown bullet.

- [ ] **Step 3: Check them.**

```bash
git diff --numstat
for n in 98 99 100 101 102; do quoted $n > /tmp/pg-doc-line; tr -s ' \n' ' ' < $C | grep -cF -f /tmp/pg-doc-line; done
quoted 87 > /tmp/pg-doc-line; tr -s ' \n' ' ' < $B | grep -cF -f /tmp/pg-doc-line; rm /tmp/pg-doc-line
grep -c 'a number, or a non-empty `\[\]string` of keys' $C
tr -s ' \n' ' ' < $C | grep -cE 'PK values|log `err` from this package elsewhere|log nothing here|a write logs nothing here|A lone string in'
grep -c 'is the exception' $B
grep -c '\\"' $C $B
```

  Expected: `6	6	docs/BEST_PRACTICES.md` and `37	16	pkg/postgres/CLAUDE.md` (another `fmt` may wrap differently; the counts below decide); six lines of `1`, one per design sentence found whole; `1` for the new phrase; `0` for the old phrases; `0` for the old rule; and `pkg/postgres/CLAUDE.md:0` and `docs/BEST_PRACTICES.md:0`, no backslash-quote left.

  Then read the diff once. Expected: six bullets changed, nothing else, and the bullets before and after each one still start with `- `.

- [ ] **Step 4: Commit** the two files: `docs: postgres errors are safe to log, and the condition rules`.

### Task 9: Verification, the evidence, then the PR (controlling session)

**Files:** none changed, unless a check or the review finds something to fix.

**Interfaces:**
- Consumes: the branch as Tasks 1-8 left it.
- Produces: the PR.

- [ ] **Step 1: The checks CI runs,** from the worktree root.

```bash
go build ./... && go vet ./... && gofmt -l .
go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...
make check-api
go test ./... -count=1 -race
```

  Expected: the first line prints nothing, and neither does staticcheck; `make check-api` exits 0 and leaves `git status --short` empty; `go test` prints `ok` or `no test files` for every package.

- [ ] **Step 2: The file list and the wrap.** `git diff --name-only 600ec89..HEAD | sort`. Expected: exactly these 9 lines.

```
docs/BEST_PRACTICES.md
docs/superpowers/plans/2026-12-25-postgres-errors-and-conditions.md
pkg/postgres/CLAUDE.md
pkg/postgres/errors.go
pkg/postgres/errors_test.go
pkg/postgres/querylog.go
pkg/postgres/querylog_test.go
pkg/postgres/service.go
pkg/postgres/service_test.go
```

  `git log --no-merges 600ec89..HEAD --format=%B | grep -c '^Claude-Session: '` equals `git rev-list --no-merges --count 600ec89..HEAD`.

  `grep -n ')\.Error\|return .*err' pkg/postgres/service.go`: read each hit. Expected: every gorm error passes through `wrap` before it is returned, or is the callback's own in `Transaction`, or belongs to `RunMigrations` and `connect`, which return none (Review Focus 1). `grep -rn 'jackc' --include=*.go pkg/postgres` prints nothing: pgx is not imported.

- [ ] **Step 3: Each behaviour's test is seen to fail with the behaviour removed.** The design asks for this, and for the list in the PR. Make each edit alone, run `go test ./pkg/postgres -count=1`, note the tests that fail, and undo it with `git checkout -- pkg/postgres`. Each row was seen to fail this way in the trial run; a row that stays green is a finding to fix before the PR opens.

| Behaviour removed | Must fail |
|---|---|
| `run` returns gorm's error without `wrap` | E1 `TestErrorsCarryNoDriverText`, E4, E5 |
| `GetOrCreate` returns its error without `wrap` | E1, C5 (`GetOrCreate/…cannot_parse`) |
| `wrap` wraps `ErrNotFound` too | E3 `TestNotFoundPassesThrough` and its live case |
| `wrap` passes anything `errors.Is(err, ErrNotFound)` | E3 (the joined case) |
| `Code` falls back to the code in the text | E2 `TestCode` |
| `checkConds` rule 3, the string rule | C1 `TestStringConditionRefused` |
| `checkConds` rule 4, the empty and white-space test for a `SQL` | C3 (the two white-space cases, and the two with a value after) |
| `checkConds` rule 4 tests for `""` alone, with no `strings.TrimSpace` | C3 (the white-space cases) |
| `checkConds` rule 4 refuses an empty `SQL` only when nothing follows | C3 (`…then_a_value`) |
| `checkConds` rule 4, the `SQL` conversion | C4 `TestSQLCondition` |
| `checkConds` rule 4 writes into the caller's slice | C4 (`converted_in_a_copy`) |
| `checkConds` rule 5, the nil pointer | C3 `TestEmptyConditionRefused` (a panic in gorm) |
| `checkConds` rule 6, asking gorm | C3 |
| `checkConds` rule 2, the empty spread | C3 (`spread_of_an_empty_list`) |
| `checkConds` rule 1: nil `conds` refused | C2 `TestConditionFormsStillPass` |
| a failed `Parse` treated as nothing built | C2 (`…cannot_parse`), N1 |
| `checkCreate` rule 1 for `SQL`; rule 2; rule 3's empty answer | C5 `TestGetOrCreateConditions` |
| `checkCreate` rule 1 tests for `""` alone, for a `string` or for a `SQL` | C5 (`only_spaces`; `SQL_of_only_spaces`) |
| `checkCreate` goes on to rule 4 after a failed `Parse`, or answers it as nothing built | C5 (`checkCreate/…cannot_parse`) |
| `checkCreate` rule 4 (a), (b), each part of (c) | C5 |
| `checkCreate` refuses bytes, or a `driver.Valuer` | C5, and C5's live case for bytes |
| `Delete` skips `checkConds`; `GetOrCreate` skips `checkCreate` | C1 and C3; C5 |
| `GetOrCreate` logs its own line for a refusal | C5 |
| `run` never logs | N1 `TestCallFailedLine`, N5 `TestHookErrorIsWrapped` |
| `run` logs whatever the mark says | N2 `TestBuiltButRefusedLogsOnce`, N4 `TestStatementFailureLogsOnce` |
| `Trace` does not set the mark | N2, N4 |
| `run` logs for `ErrNotFound` | E3 (the callback case and the live case) |
| one mark kept for the service | N1 (`after_a_failed_statement…`) |
| `GetOrCreate` gets the not-run line as well | N4 (`GetOrCreate_on_a_model_gorm_cannot_parse`) |
| `Transaction` wraps the callback's error | E4 `TestTransactionErrors`, N3 |
| `Transaction` does not log, or does not wrap, a failed begin or commit | N3 `TestTransactionBeginAndCommitLog` |
| `Transaction` hands its callback the root `db` | E4 (the count of begins) |

- [ ] **Step 4: The live output.** `go test ./pkg/postgres -count=1 -v -run 'TestDuplicateKeyCode|Live' 2>&1 | grep -E '^\s*(---|service_test)'`. Keep the output for the description: the design asks for E5's and for E3's and C5's live cases from a run against a live Postgres.

- [ ] **Step 5: Keep the branch on main.** Main holds the design at revision 13 (600ec89), and the branch is rebased onto it. `git fetch origin main`; if main has moved, rebase onto it and repeat Step 1. The PR's diff holds no file under `docs/superpowers/specs/`: `git diff --name-only origin/main...HEAD | grep -c '^docs/superpowers/specs/'` prints `0`.

- [ ] **Step 6: Run the review,** before the PR opens: `/code-review high` on the branch, as `plugins/standard/rules.md` line 13 says. Fix or answer each Important finding; a real one of the access-control, secret, personal-data or caller-input kind is fixed. After a fix, repeat Steps 1-3.

- [ ] **Step 7: Open the PR.** Its description holds:
  - exactly one line that starts `Design:`, `Design: docs/superpowers/specs/2026-12-24-postgres-errors-and-conditions-design.md §1`;
  - the `Review:` line in the form `rules.md` line 13 gives, zeros included, and an answer by file:line and kind for each unfixed Important;
  - what changes for a consumer: errors read `postgres: <kind>` and must be told apart with `postgres.Code`, `errors.Is` or `errors.As`, not by text or `==`; the refused condition forms and `postgres.SQL`; the new log line. It is a minor release;
  - Step 3's table with the tests seen to fail, and Step 4's output;
  - the rulings a reviewer may overrule: 1, 2, 4, 5, 6, 7 and 8.

- [ ] **Step 8: Before merging,** read this plan file against `rules.md`'s plan lines (14-19): line 1 and the `**Spec:**` line, one new `.md` file directly under `docs/superpowers/plans/` and under 1 MiB, no plan on main changed, no secret, token or personal data, no step outside §1. Do not merge on a breach, and post what was checked as a PR comment.

---

## Self-review

**Coverage of "Fit with existing features".** Every Does and Fails line has a task.

| Design part | Line | Task |
|---|---|---|
| callError | `Error()` is `postgres: <kind>`, `Unwrap()` the driver's error; unexported, no `Kind()` | 1 |
| wrap | nil, `ErrNotFound` by identity, a `*callError` by type assertion, else wrapped; neither test looks down the chain | 1 |
| wrap | applied to the seven methods' results | 4 |
| wrap | applied to `Transaction`'s begin and commit errors; not to a callback's error | 5, with E4 from 4 |
| Code | the SQLSTATE by method, never by text; a joined error gives `""` or the rollback's code | 1 |
| checkConds | nil passes, an empty spread is refused, the string rule, an empty or white-space-only `SQL` refused whatever follows, the `SQL` copy, the nil pointer, asking gorm, the skipped step on a failed `Parse` | 2 |
| checkConds | `GetOrCreate`'s own rules: a `string` or `SQL` first, empty or only white space as `ErrEmptyCondition`; then the nil pointer and gorm; then (a), (b), (c), skipped with step 4 on a failed `Parse` | 3 |
| checkConds | "returns the error before running anything, and otherwise passes gorm the returned slice"; Fails: nothing is logged | 4 |
| The not-run line | `Transaction`: a failed begin, a failed commit | 5 |
| The not-run line | the mark, `Trace` setting it, the six methods, not for `ErrNotFound`, not in `GetOrCreate`, at most one line | 6 |
| The logging rule | `docs/BEST_PRACTICES.md` §8 | 8 |
| The package notes | the five edits | 8 |
| Other parts | `RunMigrations` unchanged; no caller outside the package passes a condition | Global Constraints; Task 9 Step 1 runs every package |

**Coverage of "How we'll know it works".**

| Id | Test | Task |
|---|---|---|
| E1 | `TestErrorsCarryNoDriverText` | 1 (`wrap/`), 4 (the seven methods, the sentinel) |
| E2 | `TestCode` | 1 |
| E3 | `TestNotFoundPassesThrough`; `TestNotFoundPassesThroughLive` | 1 (identity, joined), 6 (the callback case), 7 (live) |
| E4 | `TestTransactionErrors` | 4 |
| E5 | `TestDuplicateKeyCode` | 7 |
| C1 | `TestStringConditionRefused`, the design's ten forms | 2 (`checkConds/`), 4 (the four methods, pool and log) |
| C2 | `TestConditionFormsStillPass` | 2, 4 |
| C3 | `TestEmptyConditionRefused`, with the three `SQL` cases added after revision 10 | 2, 4 |
| C4 | `TestSQLCondition` | 2, 4 |
| C5 | `TestGetOrCreateConditions`, with `"  "`, `postgres.SQL("  ")` and the model gorm cannot parse; `TestGetOrCreateConditionsLive` | 3 (`checkCreate/`), 4 (`GetOrCreate/`), 7 (live) |
| N1 | `TestCallFailedLine`, replacing the write half of `TestDatabaseDownLogsTheKind` | 6 |
| N2 | `TestBuiltButRefusedLogsOnce` | 6 |
| N3 | `TestTransactionBeginAndCommitLog` | 5 |
| N4 | `TestStatementFailureLogsOnce` | 6 |
| N5 | `TestHookErrorIsWrapped` | 6 |
| "seen to fail with the behaviour removed, and the PR lists them" | Task 9 Step 3; Tasks 6 and 7 for the guards |
| "the output of E5 and of E3's and C5's live cases" | Task 9 Step 4 |

**Builder notes from the review record, each in its task.** N3's pool has `BeginTx`, `Commit` and `Rollback`, and its `SAVEPOINT` and `ROLLBACK TO SAVEPOINT` succeed (`beginningPool`, `committingPool`; Tasks 4 and 5). N4's failed commit uses a model with no returned column (`keyed`; Task 6). E4 uses N3's pool (Task 4). That pool is handed out as a pointer, and its `Commit` and `Rollback` have pointer receivers, as round 13's note asks (Task 4). N1 counts lines by message (`assertCallFailed`; Tasks 5 and 6). A mark does not outlive its call (Task 6). The extra filterless shapes for C3 and the two extra forms for C2 are in the lists (Tasks 2 and 4).

**Names.** New in `errors.go`: `callError`, `wrap`, `Code`, `SQL`, `ErrStringCondition`, `ErrEmptyCondition`, `ErrCreateCondition`, `checkConds`, `checkCreate`, and the helper that asks gorm. In `service.go`: `run`. In `querylog.go`: `markKey`, `withMark`. Test fakes: `recordingPool`, `beginningPool`, `committingPool`, `failingPool` (changed); models `trip` (changed), `keyed`, `unparsable`, `hooked`, `createRecord`; types `key`, `tags`, `codeError`; helpers `poolService`, `downService`, `newTestServiceLogging`, `assertCallError`, `assertRefused`, `assertReached`, `assertCallFailed`, `assertQueryFailedOnly`, `countLines`.

**Checked by a trial run on 2026-12-25,** in a scratch copy since deleted, against gorm v1.31.2, the postgres driver v1.6.0 and the live Postgres on :5434: the tests as given here, at the end of every task, with `-race`, and staticcheck clean at each; the failing output quoted in each red step; every row of Task 9's table; Task 8's commands and their output; the whole repository's `go test ./... -race` with the finished package; and the skip with the port closed. `make check-api`, the review, the rebase and the PR were not tried. The trial's implementation is not in this plan; where it found something the design does not say, it is a ruling or a rule above. The trial created the table `create_records` in the test database and dropped it again.

**Brought up to the design's revision 13 on 2026-12-25.** The plan was written against revision 10. What revisions 11 to 13 changed is in Tasks 2, 3, 4, 8 and 9, in ruling 8's lists and in the tables above: white space counts as empty for a `SQL` in `checkConds` and for a `string` or `SQL` in `checkCreate`; an empty or white-space-only `SQL` is refused whatever follows it; `checkCreate` skips (a) to (c) when `Parse` fails; the new cases of C1, C3 and C5; the round-13 builder note on the fake pool; and the texts of package-notes edits 4 and 5, which Task 8 takes from the same design lines as before. Tasks 1, 5, 6 and 7 hold no rule or case that those revisions touch. Tried again in a scratch copy, since deleted, with an implementation that is not in this plan: the tests of Tasks 2 to 4 as given here, red and then green at each task, with `-race` and staticcheck; the rows of Task 9's table on rule 4 of `checkConds`, on rules 1 and 3 of `checkCreate` and on `GetOrCreate`'s `wrap`; and Task 8's commands and their output against the design file as it is now. That run found Task 4's red step ending in a panic that the plan did not name, in `GetOrCreate/nil_*sql.NullString`; the step now runs `TestGetOrCreateConditions` as its own command. Postgres on :5434 was not up for that run, so the live tests skipped and Task 7 was not tried again; nothing in it changed. Tasks 5 and 6 were not tried again either.

**Not built here.** No tag (ruling 11). No change to `Controller.Problem`, `pkg/mongo`, `Page`'s `order`, or `GetOrCreate`'s two calls at once (the design's non-goals and its round-10 notes). No guard for a struct condition with some fields zero or for a spread of a nil list: the package notes warn about both.
