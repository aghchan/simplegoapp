package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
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
	// only an error that is itself the wrapper passes: one held further down a
	// chain, as from a model hook that calls a Service method, has text in front
	t.Run("wrap/a wrapped error behind other text", func(t *testing.T) {
		given := fmt.Errorf("%s: %w", marker, wrap(errors.New("x")))
		got := wrap(given)
		assertCallError(t, got, "postgres: *fmt.wrapError")
		if errors.Unwrap(got) != given {
			t.Errorf("Unwrap = %v, want the error as given", errors.Unwrap(got))
		}
	})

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
		// wrap replaces the text, so only the bare join shows a Code that reads it
		{"joined and not wrapped", fmt.Errorf("%v; %w", duplicate, errors.New("conn closed")), ""},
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

	// only ErrNotFound itself is an ordinary answer: joined behind another
	// error it is a failure, and no statement ran to log it
	t.Run("no statement and a joined ErrNotFound", func(t *testing.T) {
		rec := &recordingLogger{}
		pool := &recordingPool{}
		svc := poolService(t, rec, pool)
		err := svc.db.Callback().Query().Before("gorm:query").Register("test:joined_not_found", func(db *gorm.DB) {
			_ = db.AddError(errors.New("hook " + marker))
			_ = db.AddError(gorm.ErrRecordNotFound)
		})
		if err != nil {
			t.Fatal(err)
		}

		err = svc.First(&trip{}, "id = ?", 1)
		assertCallError(t, err, "postgres: *fmt.wrapError")
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("errors.Is does not find ErrNotFound in %#v", err)
		}
		assertCallFailed(t, rec, "*fmt.wrapError")
		if len(pool.seen) != 0 || len(rec.calls) != 1 {
			t.Errorf("statements = %+v, lines = %+v, want no statement and the one line", pool.seen, rec.calls)
		}
	})
}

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
		rec := &recordingLogger{}
		pool := &beginningPool{tx: &committingPool{recordingPool: recordingPool{err: errRefused}}}
		var inner error
		err := poolService(t, rec, pool).Transaction(func(tx Service) error {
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
		// the statement's line is the failure's only one: the error is the
		// callback's by then, and Transaction adds no line for it
		assertQueryFailedOnly(t, rec)
	})
}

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
		for _, m := range conditionMethods {
			t.Run(m.name+"/"+c.name, func(t *testing.T) {
				assertRefused(t, ErrStringCondition, func(svc service) error { return m.call(svc, c.conds...) })
			})
		}
	}
}

func TestEmptyConditionRefused(t *testing.T) {
	for _, c := range emptyConditions() {
		t.Run("checkConds/"+c.name, func(t *testing.T) {
			if _, err := poolService(t, &recordingLogger{}, &recordingPool{}).checkConds(&trip{}, c.conds); err != ErrEmptyCondition {
				t.Errorf("err = %v, want ErrEmptyCondition", err)
			}
		})
		for _, m := range conditionMethods {
			t.Run(m.name+"/"+c.name, func(t *testing.T) {
				assertRefused(t, ErrEmptyCondition, func(svc service) error { return m.call(svc, c.conds...) })
			})
		}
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
		// a map key is written into the statement as an identifier, and the
		// driver's quoting leaves text outside the quotes for these two; Postgres
		// refuses both statements. Pinned so a driver that quotes them otherwise
		// is seen.
		{"map key starting with a dot", []interface{}{map[string]interface{}{`.id IS NOT NULL OR 1=1 --`: "x"}}, ` WHERE "."id IS NOT NULL OR 1=1 --" = $1`, []interface{}{"x"}},
		{"map key starting with three quotes", []interface{}{map[string]interface{}{`"""x OR 1=1 --`: "x"}}, ` WHERE "trips".""""x OR 1=1 --" = $1`, []interface{}{"x"}},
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

	// A known limit: gorm writes nothing for a ? whose value is a sql.NamedArg,
	// so it builds an expression and the WHERE comes out empty. No rule here
	// refuses it; Postgres does, as a syntax error.
	emptied := map[string]string{
		"Find":   `SELECT * FROM "trips" WHERE `,
		"First":  `SELECT * FROM "trips" WHERE  ORDER BY "trips"."id" LIMIT $2`,
		"Page":   `SELECT * FROM "trips" WHERE  ORDER BY id LIMIT $2`,
		"Delete": `DELETE FROM "trips" WHERE `,
	}
	placeholders := []condition{
		{"placeholder bound to a named argument", []interface{}{"?", sql.Named("n", true)}},
		{"SQL placeholder bound to a named argument", []interface{}{SQL("?"), sql.Named("n", true)}},
	}
	for _, c := range placeholders {
		for _, m := range conditionMethods {
			t.Run(m.name+"/"+c.name, func(t *testing.T) {
				pool := &recordingPool{}
				_ = m.call(poolService(t, &recordingLogger{}, pool), c.conds...)
				if len(pool.seen) != 1 || pool.seen[0].sql != emptied[m.name] {
					t.Errorf("statements = %+v, want %q", pool.seen, emptied[m.name])
				}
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
}

// tags is a column type of its own that is a slice in Go: one value to the
// database, through its Valuer.
type tags []string

func (this tags) Value() (driver.Value, error) { return strings.Join(this, ","), nil }

// pair has a column that is an array in Go and no driver.Valuer.
type pair struct {
	ID   uint
	Tags [2]string `gorm:"type:text[]"`
}

// twice is a condition with two fields on one column.
type twice struct {
	First  string `gorm:"column:owner_id"`
	Second string `gorm:"column:owner_id"`
}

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
		{"struct with two fields on one column", twice{First: "a", Second: "b"}, ErrCreateCondition},
		// gorm finds the field under these names and writes them into the
		// statement as given, where the table has no such column
		{"Go field name as a key", map[string]interface{}{"OwnerID": "a"}, ErrCreateCondition},
		{"Go field name in a map of strings", map[string]string{"OwnerID": "a"}, ErrCreateCondition},
		{"Go field name in an interface-keyed map", map[interface{}]interface{}{"OwnerID": "a"}, ErrCreateCondition},
		{"name the naming strategy turns into the column", map[string]interface{}{"OwnerId": "a"}, ErrCreateCondition},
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
		t.Run("GetOrCreate/"+c.name, func(t *testing.T) {
			assertRefused(t, c.want, func(svc service) error { return svc.GetOrCreate(&trip{}, c.cond) })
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
		{"map of strings", map[string]string{"owner_id": "a"}, ` WHERE "trips"."owner_id" = $1 ORDER BY`, []interface{}{"a"}},
		// the one form gorm builds with a plain string for its column, which it
		// does not qualify with the table
		{"interface-keyed map with a value", map[interface{}]interface{}{"owner_id": "a"}, ` WHERE "owner_id" = $1 ORDER BY`, []interface{}{"a"}},
	}
	for _, c := range passing {
		t.Run("checkCreate/"+c.name, func(t *testing.T) {
			if err := poolService(t, &recordingLogger{}, &recordingPool{}).checkCreate(&trip{}, c.cond); err != nil {
				t.Errorf("err = %v, want none", err)
			}
		})
		t.Run("GetOrCreate/"+c.name, func(t *testing.T) {
			pool := &recordingPool{}
			_ = poolService(t, &recordingLogger{}, pool).GetOrCreate(&trip{}, c.cond)
			assertReached(t, pool, c.sql, c.args...)
		})
	}

	// an array is a list as a slice is. uuid.UUID cannot show it: it passes as
	// a driver.Valuer before its kind is looked at
	t.Run("checkCreate/array that is no driver.Valuer", func(t *testing.T) {
		if err := poolService(t, &recordingLogger{}, &recordingPool{}).checkCreate(&pair{}, pair{Tags: [2]string{"a", "b"}}); err != ErrCreateCondition {
			t.Errorf("err = %v, want ErrCreateCondition", err)
		}
	})
	t.Run("GetOrCreate/array that is no driver.Valuer", func(t *testing.T) {
		assertRefused(t, ErrCreateCondition, func(svc service) error {
			return svc.GetOrCreate(&pair{}, pair{Tags: [2]string{"a", "b"}})
		})
	})

	// gorm cannot parse the model: nothing is asked of it, and rules (a) to (c)
	// have no parsed model to look a column up in
	t.Run("checkCreate/struct on a model gorm cannot parse", func(t *testing.T) {
		if err := poolService(t, &recordingLogger{}, &recordingPool{}).checkCreate(&unparsable{}, trip{OwnerID: "a"}); err != nil {
			t.Errorf("err = %v, want none: the call is left to fail in gorm", err)
		}
	})

	t.Run("GetOrCreate/struct on a model gorm cannot parse", func(t *testing.T) {
		pool := &recordingPool{}
		err := poolService(t, &recordingLogger{}, pool).GetOrCreate(&unparsable{}, trip{OwnerID: "a"})
		assertCallError(t, err, "postgres: *fmt.wrapError")
		if len(pool.seen) != 0 {
			t.Errorf("statements = %+v, want none: gorm cannot build one", pool.seen)
		}
	})
}
