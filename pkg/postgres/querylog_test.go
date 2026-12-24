package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/utils/tests"
)

const marker = "MARKER-3f9a"

type stateError struct{ text string }

func (this stateError) Error() string    { return this.text }
func (this stateError) SQLState() string { return "22P02" }

// trace runs one statement through the log as gorm's callbacks do: the filter
// first, then an Explain that writes whatever values are left into the SQL.
func trace(log queryLog, begin time.Time, err error) {
	log.Trace(context.Background(), begin, func() (string, int64) {
		sql, vars := log.ParamsFilter(context.Background(), "SELECT * FROM trips WHERE id = $1", marker)
		for _, v := range vars {
			sql = strings.Replace(sql, "$1", fmt.Sprintf("'%v'", v), 1)
		}

		return sql, 0
	}, err)
}

func TestQueryLogKeepsValuesOut(t *testing.T) {
	cases := []struct {
		name  string
		begin time.Time
		err   error
		msg   string
		kind  string
	}{
		{"driver error quoting the value", time.Now(), stateError{`invalid input syntax: "` + marker + `"`}, "postgres query failed", "SQLSTATE 22P02"},
		{"plain error quoting the value", time.Now(), errors.New(`parsing "` + marker + `"`), "postgres query failed", "*errors.errorString"},
		{"wrapped driver error", time.Now(), fmt.Errorf("%s: %w", marker, stateError{marker}), "postgres query failed", "SQLSTATE 22P02"},
		{"canceled", time.Now(), fmt.Errorf("%s: %w", marker, context.Canceled), "postgres query failed", "context canceled"},
		{"timed out", time.Now(), fmt.Errorf("%s: %w", marker, context.DeadlineExceeded), "postgres query failed", "context deadline exceeded"},
		{"slow query", time.Now().Add(-time.Second), nil, "postgres query slow", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := &recordingLogger{}
			trace(newQueryLog(rec), c.begin, c.err)

			if len(rec.calls) != 1 || rec.calls[0].msg != c.msg {
				t.Fatalf("calls = %+v, want one %q", rec.calls, c.msg)
			}
			line := fmt.Sprint(rec.calls[0].kv...)
			if strings.Contains(line, marker) {
				t.Errorf("log holds the value: %q", line)
			}
			if !strings.Contains(line, "WHERE id = $1") || !strings.Contains(line, c.kind) {
				t.Errorf("log = %q, want the statement and %q", line, c.kind)
			}
		})
	}
}

func TestQueryLogSkipsNotFoundAndFastQueries(t *testing.T) {
	rec := &recordingLogger{}
	trace(newQueryLog(rec), time.Now(), gorm.ErrRecordNotFound)
	trace(newQueryLog(rec), time.Now(), nil)

	if len(rec.calls) != 0 {
		t.Errorf("calls = %+v, want none", rec.calls)
	}
}

func TestQueryLogDropsMessageArguments(t *testing.T) {
	rec := &recordingLogger{}
	log := newQueryLog(rec)
	log.Info(context.Background(), "info %v", marker)
	log.Warn(context.Background(), "warn %v", marker)
	log.Error(context.Background(), "failed to initialize database, got error %v", errors.New(marker))

	if len(rec.calls) != 3 {
		t.Fatalf("calls = %+v, want three", rec.calls)
	}
	for _, call := range rec.calls {
		if line := fmt.Sprint(call.kv...); strings.Contains(line, marker) {
			t.Errorf("log holds the argument: %q", line)
		}
	}
}

// TestStatementsLogThroughQueryLog runs a real gorm statement on a dry-run
// connection: what gorm hands the log for a failed query has no bound value.
func TestStatementsLogThroughQueryLog(t *testing.T) {
	rec := &recordingLogger{}
	db, err := gorm.Open(tests.DummyDialector{}, gormConfig(rec))
	if err != nil {
		t.Fatal(err)
	}

	stmt := db.Session(&gorm.Session{DryRun: true}).Table("trips").Where("id = ?", marker).Find(&[]map[string]interface{}{}).Statement
	db.Logger.Trace(context.Background(), time.Now(), func() (string, int64) {
		sql, vars := db.Logger.(gorm.ParamsFilter).ParamsFilter(context.Background(), stmt.SQL.String(), stmt.Vars...)

		return db.Dialector.Explain(sql, vars...), 0
	}, errors.New("boom"))

	if len(rec.calls) != 1 {
		t.Fatalf("calls = %+v, want one", rec.calls)
	}
	line := fmt.Sprint(rec.calls[0].kv...)
	if strings.Contains(line, marker) || !strings.Contains(line, "trips") {
		t.Errorf("log = %q, want the statement without its value", line)
	}
}
