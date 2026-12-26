package postgres

import (
	"database/sql/driver"
	"errors"
	"reflect"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

// SQL is condition text the caller declares to be SQL, for what a plain string
// is refused for: text with no ? and its values, as in
// postgres.SQL("deleted_at IS NOT NULL"), or the @name form with its sql.Named
// values after it.
type SQL string

// ErrStringCondition is returned for a condition whose first part is a plain
// string that does not hold a ? followed by its values.
var ErrStringCondition = errors.New("postgres: a string condition must be SQL with a ? and its values, as in \"id = ?\", id, or a postgres.SQL")

// ErrEmptyCondition is returned for a condition gorm would build no filter
// from.
var ErrEmptyCondition = errors.New("postgres: a condition with nothing in it would match every row")

// ErrCreateCondition is returned by GetOrCreate for a condition that is not
// equalities on the model's own columns, each with one value.
var ErrCreateCondition = errors.New("postgres: GetOrCreate takes a struct or a map of column to value")

// callError is what a Service method returns for a driver or gorm failure. Its
// text is the error's kind alone: a driver's message quotes the caller's
// values, and whoever logs the error must not log those. The cause stays
// behind Unwrap, for errors.As and errors.Is.
type callError struct {
	kind string
	err  error
}

func (this *callError) Error() string {
	return "postgres: " + this.kind
}

func (this *callError) Unwrap() error {
	return this.err
}

// wrap tests err itself and never its chain: gorm can join other text in front
// of a wrapped ErrNotFound, and that text must not leave unwrapped.
func wrap(err error) error {
	if err == nil || err == ErrNotFound {
		return err
	}
	if _, ok := err.(*callError); ok {
		return err
	}

	return &callError{kind: errorKind(err), err: err}
}

// Code returns the five-character SQLSTATE of the driver's error behind err,
// or "" when none is known.
func Code(err error) string {
	// Found by type only, never read from the text: a caller branches on the
	// code, and an error's text can be shaped by a caller's value.
	var state interface{ SQLState() string }
	if errors.As(err, &state) {
		return state.SQLState()
	}

	return ""
}

// checkConds returns the conditions to hand gorm, or the error that refuses
// them. gorm runs a lone string as SQL and reads a condition it builds no
// filter from as no condition at all, so both are stopped before it sees them.
func (this service) checkConds(model interface{}, conds []interface{}) ([]interface{}, error) {
	// nil is a call with no condition, which asks for every row; an empty list
	// is one the caller spread, expecting it to hold something
	if conds == nil {
		return conds, nil
	}
	if len(conds) == 0 {
		return nil, ErrEmptyCondition
	}

	switch first := conds[0].(type) {
	case string:
		if !strings.Contains(first, "?") || len(conds) == 1 {
			return nil, ErrStringCondition
		}
	case SQL:
		// Not left to gorm's answer: from an empty string with a value after it
		// gorm builds "" = value, and from white space a WHERE of white space.
		if strings.TrimSpace(string(first)) == "" {
			return nil, ErrEmptyCondition
		}

		// gorm type-asserts string, so a SQL would be read as a key. Converted
		// in a copy: the slice is the caller's.
		conds = append([]interface{}{string(first)}, conds[1:]...)
	}

	// Before gorm is asked: it calls Value() on a driver.Valuer ahead of any nil
	// test, and a nil *sql.NullString panics there.
	if isNilPointer(conds[0]) {
		return nil, ErrEmptyCondition
	}

	// Decided by what gorm builds, not by shape: a list of empty shapes misses
	// the ones nobody thought of. A model gorm cannot parse fails in the call
	// itself.
	exprs, _, parsed := this.built(model, conds)
	if parsed && len(exprs) == 0 {
		return nil, ErrEmptyCondition
	}

	return conds, nil
}

// checkCreate returns the error that refuses GetOrCreate's condition, or nil.
// On a miss gorm fills the new row only from equalities on the model's own
// fields, so any other condition inserts a row that does not match it, again
// on every call.
func (this service) checkCreate(result, condition interface{}) error {
	text, isText := condition.(string)
	if declared, ok := condition.(SQL); ok {
		text, isText = string(declared), true
	}
	if isText {
		if strings.TrimSpace(text) == "" {
			return ErrEmptyCondition
		}

		return ErrCreateCondition
	}

	// Before gorm is asked, as in checkConds: it would panic on a nil
	// *sql.NullString.
	if isNilPointer(condition) {
		return ErrEmptyCondition
	}

	// A model gorm cannot parse has no fields to look a column up in, and fails
	// in the call itself.
	exprs, model, parsed := this.built(result, []interface{}{condition})
	if !parsed {
		return nil
	}
	if len(exprs) == 0 {
		return ErrEmptyCondition
	}

	shape := reflect.ValueOf(condition)
	for shape.Kind() == reflect.Ptr {
		shape = shape.Elem()
	}
	if shape.Kind() != reflect.Struct && shape.Kind() != reflect.Map {
		return ErrCreateCondition
	}

	// A second equality on a field overwrites the first in the new row: a
	// struct condition can map two of its fields to one column.
	named := map[*schema.Field]bool{}
	for _, expr := range exprs {
		inner := []clause.Expression{expr}
		if and, ok := expr.(clause.AndConditions); ok {
			inner = and.Exprs
		}

		for _, expr := range inner {
			eq, ok := expr.(clause.Eq)
			if !ok {
				return ErrCreateCondition
			}

			var name string
			switch column := eq.Column.(type) {
			case clause.Column:
				name = column.Name
			case string:
				name = column
			default:
				return ErrCreateCondition
			}

			// LookUpField also finds a field under its Go name, and gorm writes
			// the name into the statement as given: a column the table does not
			// have, so the name must be the column's own.
			field := model.LookUpField(name)
			if field == nil || field.DBName != name || named[field] || isList(eq.Value) {
				return ErrCreateCondition
			}
			named[field] = true
		}
	}

	return nil
}

// built asks gorm what it would build from conds, on a statement that is
// thrown away, so no SQL is run. The last result is false when gorm cannot
// parse the model.
func (this service) built(model interface{}, conds []interface{}) ([]clause.Expression, *schema.Schema, bool) {
	stmt := this.db.Session(&gorm.Session{}).Model(model).Statement
	if err := stmt.Parse(model); err != nil {
		return nil, nil, false
	}

	return stmt.BuildCondition(conds[0], conds[1:]...), stmt.Schema, true
}

func isNilPointer(value interface{}) bool {
	reflected := reflect.ValueOf(value)

	return reflected.Kind() == reflect.Ptr && reflected.IsNil()
}

// isList reports whether gorm would write value as a list and not bind it as
// one value: an equality on a list is an IN, which fills no field of a new row.
func isList(value interface{}) bool {
	if _, ok := value.(driver.Valuer); ok {
		return false
	}

	reflected := reflect.ValueOf(value)
	if reflected.Kind() != reflect.Slice && reflected.Kind() != reflect.Array {
		return false
	}

	return reflected.Type().Elem() != reflect.TypeOf(byte(0))
}
