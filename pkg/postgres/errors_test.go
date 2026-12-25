package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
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
