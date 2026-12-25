package postgres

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
