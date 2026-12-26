package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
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

		return sql, 3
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
		{"slow failure", time.Now().Add(-250 * time.Millisecond), fmt.Errorf("%s: %w", marker, context.DeadlineExceeded), "postgres query failed", "context deadline exceeded"},
		{"lost connection", time.Now(), fmt.Errorf("%v; %w", stateError{`terminating "` + marker + `" (SQLSTATE 57P01)`}, errors.New("conn closed")), "postgres query failed", "SQLSTATE 57P01, joined"},
		{"value posing as a code", time.Now(), fmt.Errorf("%v; %w", stateError{`bad "(SQLSTATE AAAAA)" (SQLSTATE 22P02)`}, errors.New("conn closed")), "postgres query failed", "SQLSTATE 22P02, joined"},
		{"rollback with its own code", time.Now(), fmt.Errorf("%v; %w", stateError{marker + " (SQLSTATE 57P01)"}, stateError{"rollback"}), "postgres query failed", "SQLSTATE 22P02"},
		{"cut connection", time.Now(), fmt.Errorf("%v; %w", errors.New("unexpected EOF "+marker), errors.New("conn closed")), "postgres query failed", "*fmt.wrapError"},
		{"slow query", time.Now().Add(-time.Second), nil, "postgres query slow", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := &recordingLogger{}
			trace(newQueryLog(rec), c.begin, c.err)

			if len(rec.calls) != 1 || rec.calls[0].msg != c.msg {
				t.Fatalf("calls = %+v, want one %q", rec.calls, c.msg)
			}
			level := "error"
			if c.msg == "postgres query slow" {
				level = "warn"
			}
			if rec.calls[0].level != level {
				t.Errorf("level = %q, want %q", rec.calls[0].level, level)
			}
			line := fmt.Sprint(rec.calls[0].kv...)
			if strings.Contains(line, marker) {
				t.Errorf("log holds the value: %q", line)
			}
			if !strings.Contains(line, "WHERE id = $1") || !strings.Contains(line, c.kind) {
				t.Errorf("log = %q, want the statement and %q", line, c.kind)
			}
			kv := rec.calls[0].kv
			if len(kv) < 6 || kv[0] != "sql" || kv[2] != "rows" || kv[3] != int64(3) || kv[4] != "ms" {
				t.Fatalf("kv = %v, want sql, rows and ms first", kv)
			}
			if ms := kv[5].(int64); ms < time.Since(c.begin).Milliseconds()-50 || ms > time.Since(c.begin).Milliseconds() {
				t.Errorf("ms = %d, want the time since begin", ms)
			}
			if (c.err != nil) != (len(kv) == 8 && kv[6] == "error") {
				t.Errorf("kv = %v, want an error key only on a failure", kv)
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

	want := []logCall{
		{level: "info", msg: "postgres", kv: []interface{}{"message", "info %v"}},
		{level: "warn", msg: "postgres", kv: []interface{}{"message", "warn %v"}},
		{level: "error", msg: "postgres", kv: []interface{}{"message", "failed to initialize database, got error %v"}},
	}
	if fmt.Sprint(rec.calls) != fmt.Sprint(want) {
		t.Fatalf("calls = %+v, want %+v", rec.calls, want)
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

// TestQueryLogRestoresPostgresPlaceholders uses the real dialector's Explain,
// which turns `$1` into `$1$` when the filter has taken the values away.
func TestQueryLogRestoresPostgresPlaceholders(t *testing.T) {
	rec := &recordingLogger{}
	log := newQueryLog(rec)
	log.Trace(context.Background(), time.Now(), func() (string, int64) {
		sql, vars := log.ParamsFilter(context.Background(), "SELECT * FROM trips WHERE id = $1 AND name = $12", marker, marker)

		return postgres.Dialector{}.Explain(sql, vars...), 0
	}, errors.New("boom"))

	if len(rec.calls) != 1 {
		t.Fatalf("calls = %+v, want one", rec.calls)
	}
	if got := rec.calls[0].kv[1]; got != "SELECT * FROM trips WHERE id = $1 AND name = $12" {
		t.Errorf("sql = %q, want the placeholders as written", got)
	}
}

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

// TestScanLogsNoValues covers gorm's Scan, which logs through its recorder and
// that recorder's own filter.
func TestScanLogsNoValues(t *testing.T) {
	rec := &recordingLogger{}
	config := gormConfig(rec)
	config.ConnPool = failingPool{}
	db, err := gorm.Open(tests.DummyDialector{}, config)
	if err != nil {
		t.Fatal(err)
	}

	scanErr := db.Table("trips").Where("id = ?", marker).Scan(&[]map[string]interface{}{}).Error
	if scanErr == nil {
		t.Fatal("scan on a failing pool succeeded")
	}
	if len(rec.calls) != 1 || rec.calls[0].msg != "postgres query failed" {
		t.Fatalf("calls = %+v, want one failed query", rec.calls)
	}
	if line := fmt.Sprint(rec.calls[0].kv...); strings.Contains(line, marker) || !strings.Contains(line, "trips") {
		t.Errorf("log = %q, want the statement without its value", line)
	}
}

func TestQueryLogSlowThreshold(t *testing.T) {
	rec := &recordingLogger{}
	log := newQueryLog(rec)
	trace(log, time.Now().Add(-150*time.Millisecond), nil)
	if len(rec.calls) != 0 {
		t.Fatalf("calls = %+v, want none at 150 ms", rec.calls)
	}

	trace(log, time.Now().Add(-250*time.Millisecond), nil)
	trace(log, time.Now().Add(-250*time.Millisecond), gorm.ErrRecordNotFound)
	if len(rec.calls) != 2 || rec.calls[0].msg != "postgres query slow" || rec.calls[1].msg != "postgres query slow" {
		t.Errorf("calls = %+v, want two slow lines at 250 ms", rec.calls)
	}
}

type trip struct {
	ID      uint
	Name    string
	OwnerID string
	Status  string
	Hash    []byte
	Ref     uuid.UUID
	Skipped string `gorm:"-"`
}

func failingService(t *testing.T, rec *recordingLogger) service {
	t.Helper()
	config := gormConfig(rec)
	config.ConnPool = failingPool{}
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: failingPool{}}), config)
	if err != nil {
		t.Fatal(err)
	}

	return service{logger: rec, db: db}
}

// assertKindOnly checks the last line is the method's own, carrying the error's
// kind, and that no line holds the marker.
func assertKindOnly(t *testing.T, rec *recordingLogger, last string) {
	t.Helper()
	if len(rec.calls) == 0 || rec.calls[len(rec.calls)-1].msg != last {
		t.Fatalf("calls = %+v, want the last to be %q", rec.calls, last)
	}
	if kv := rec.calls[len(rec.calls)-1].kv; len(kv) != 2 || kv[0] != "error" || kv[1] != "*errors.errorString" {
		t.Errorf("%s kv = %v, want the error's kind", last, kv)
	}
	for _, call := range rec.calls {
		if line := fmt.Sprint(call.kv...); strings.Contains(line, marker) {
			t.Errorf("%s holds the value: %q", call.msg, line)
		}
	}
}

func TestGetOrCreateLogsTheKind(t *testing.T) {
	rec := &recordingLogger{}
	if err := failingService(t, rec).GetOrCreate(&trip{}, trip{Name: marker}); err == nil {
		t.Fatal("GetOrCreate on a failing pool succeeded")
	}

	assertKindOnly(t, rec, "GetOrCreate")
	first := rec.calls[0]
	if first.msg != "postgres query failed" || !strings.Contains(fmt.Sprint(first.kv...), `FROM "trips"`) {
		t.Errorf("first line = %+v, want the failed statement", first)
	}
}

func TestRunMigrationsLogsTheKind(t *testing.T) {
	rec := &recordingLogger{}
	failingService(t, rec).RunMigrations([]interface{}{&trip{}})

	assertKindOnly(t, rec, "running migration")
	if first := rec.calls[0]; first.msg != "postgres query failed" || !strings.Contains(fmt.Sprint(first.kv...), "information_schema.tables") || first.kv[3] != int64(-1) {
		t.Errorf("first line = %+v, want the failed statement", first)
	}
}

// TestOpenLogsThroughQueryLog calls the real open against a closed port: gorm
// reports the failure to the logger open gave it.
func TestOpenLogsThroughQueryLog(t *testing.T) {
	rec := &recordingLogger{}
	_, err := open("host=127.0.0.1 port=1 user=u password="+marker+" dbname=d sslmode=disable connect_timeout=2", rec)
	if err == nil {
		t.Fatal("open on a closed port succeeded")
	}
	if len(rec.calls) != 1 || rec.calls[0].msg != "postgres" {
		t.Fatalf("calls = %+v, want gorm's one message", rec.calls)
	}
	if line := fmt.Sprint(rec.calls[0].kv...); !strings.Contains(line, "failed to initialize database") || strings.Contains(line, marker) {
		t.Errorf("log = %q, want gorm's message without the error", line)
	}
}

func TestGormDefaultLoggerIsQueryLog(t *testing.T) {
	gormConfig(&recordingLogger{})
	if _, ok := gormlogger.Default.(queryLog); !ok {
		t.Errorf("gorm's default logger is %T, want queryLog", gormlogger.Default)
	}
}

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
			// gorm's parser logs its error on every parse and keeps no schema
			// that failed: once for checkConds' own parse, once for the call's
			if n := countLines(rec, "postgres"); n != 2 || len(rec.calls) != 3 {
				t.Errorf("calls = %+v, want the parser's line twice and the one `postgres call failed`", rec.calls)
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
		// the text names no cause, so the cause must stay behind errors.Is
		cause error
	}{
		{"Delete with no condition", func(svc service) error { return svc.Delete(&trip{}) }, `DELETE FROM "trips"`, gorm.ErrMissingWhereClause},
		{"Insert of an empty slice", func(svc service) error { return svc.Insert(&[]trip{}) }, `INSERT INTO "trips"`, gorm.ErrEmptySlice},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := &recordingLogger{}
			pool := &beginningPool{tx: &committingPool{}}
			err := c.call(poolService(t, rec, pool))
			assertCallError(t, err, "postgres: *errors.errorString")
			if !errors.Is(err, c.cause) {
				t.Errorf("errors.Is(err, %v) = false, want the cause kept", c.cause)
			}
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
