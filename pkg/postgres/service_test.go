package postgres

import (
	"bytes"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/postgres/internal/testdb"
	"github.com/google/uuid"
)

type testRecord struct {
	Id    int    `gorm:"primaryKey"`
	Name  string `gorm:"type:varchar(50);uniqueIndex"`
	Count int
}

// createRecord has a bytes column and a uuid column, the two value kinds
// GetOrCreate takes that are slices or arrays in Go.
type createRecord struct {
	Id    int `gorm:"primaryKey"`
	Owner string
	Hash  []byte
	Ref   uuid.UUID `gorm:"type:uuid"`
}

func newTestService(t testing.TB) Service {
	t.Helper()

	return newTestServiceLogging(t, logger.NewService())
}

func newTestServiceLogging(t testing.TB, log logger.Logger) Service {
	t.Helper()
	testdb.Require(t)

	svc := NewService(testdb.Config("simplegoapp_test"), log)
	// a pool left open holds its connections until the test binary exits
	t.Cleanup(func() {
		if pool, err := svc.(*service).db.DB(); err == nil {
			pool.Close()
		}
	})
	svc.RunMigrations([]interface{}{&testRecord{}, &createRecord{}})
	if err := svc.(*service).db.Exec("TRUNCATE TABLE test_records, create_records").Error; err != nil {
		t.Fatalf("truncating test table: %v", err)
	}

	return svc
}

func TestQ4NewTestService(t *testing.T) {
	testdb.ClosePort(t)
	open := func(t testing.TB) { newTestService(t) }

	t.Setenv("REQUIRE_POSTGRES", "")
	if skipped, failed, message := testdb.Outcome(open); !skipped || failed {
		t.Errorf("without REQUIRE_POSTGRES: skipped %v, failed %v: %s", skipped, failed, message)
	}

	t.Setenv("REQUIRE_POSTGRES", "1")
	if skipped, failed, message := testdb.Outcome(open); skipped || !failed {
		t.Errorf("with REQUIRE_POSTGRES=1: skipped %v, failed %v: %s", skipped, failed, message)
	}
}

func TestFindWithConditions(t *testing.T) {
	svc := newTestService(t)

	seed := []testRecord{
		{Name: "a", Count: 1},
		{Name: "b", Count: 2},
		{Name: "c", Count: 2},
	}
	if err := svc.Insert(&seed); err != nil {
		t.Fatalf("insert: %v", err)
	}

	var got []testRecord
	if err := svc.Find(&got, "count = ?", 2); err != nil {
		t.Fatalf("find with condition: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 rows with count=2, got %d", len(got))
	}

	var all []testRecord
	if err := svc.Find(&all); err != nil {
		t.Fatalf("find all: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("expected 3 rows total, got %d", len(all))
	}
}

func TestUpsertInsertsAndUpdates(t *testing.T) {
	svc := newTestService(t)

	rows := []testRecord{{Name: "a", Count: 1}, {Name: "b", Count: 1}}
	if err := svc.Upsert(&rows, "name"); err != nil {
		t.Fatalf("first upsert: %v", err)
	}

	rows[0].Count = 5
	rows[1].Count = 7
	rows[0].Id = 0
	rows[1].Id = 0
	if err := svc.Upsert(&rows, "name"); err != nil {
		t.Fatalf("second upsert: %v", err)
	}

	var got []testRecord
	if err := svc.Find(&got); err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("upsert duplicated rows: expected 2, got %d", len(got))
	}

	total := 0
	for _, r := range got {
		total += r.Count
	}
	if total != 12 {
		t.Fatalf("conflict rows were not updated: counts sum to %d, want 12", total)
	}
}

func TestGetOrCreate(t *testing.T) {
	svc := newTestService(t)

	first := testRecord{Name: "goc", Count: 1}
	if err := svc.GetOrCreate(&first, testRecord{Name: "goc"}); err != nil {
		t.Fatalf("create: %v", err)
	}

	second := testRecord{}
	if err := svc.GetOrCreate(&second, testRecord{Name: "goc"}); err != nil {
		t.Fatalf("get: %v", err)
	}
	if second.Id != first.Id || second.Count != 1 {
		t.Fatalf("expected existing row {Id:%d Count:1}, got %+v", first.Id, second)
	}

	var got []testRecord
	if err := svc.Find(&got, "name = ?", "goc"); err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("second call created a duplicate: %d rows", len(got))
	}
}

func TestTransactionRollsBackOnError(t *testing.T) {
	svc := newTestService(t)

	sentinel := errors.New("boom")
	err := svc.Transaction(func(tx Service) error {
		if err := tx.Insert(&testRecord{Name: "tx-rollback", Count: 1}); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}

	var got []testRecord
	if err := svc.Find(&got, "name = ?", "tx-rollback"); err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(got) != 0 {
		t.Fatal("insert was not rolled back")
	}
}

func TestTransactionCommits(t *testing.T) {
	svc := newTestService(t)

	err := svc.Transaction(func(tx Service) error {
		return tx.Insert(&testRecord{Name: "tx-commit", Count: 1})
	})
	if err != nil {
		t.Fatalf("transaction: %v", err)
	}

	var got []testRecord
	if err := svc.Find(&got, "name = ?", "tx-commit"); err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(got) != 1 {
		t.Fatal("committed row missing")
	}
}

func TestFirstFindsOneOrErrNotFound(t *testing.T) {
	svc := newTestService(t)

	seed := []testRecord{{Name: "a", Count: 1}, {Name: "b", Count: 2}}
	if err := svc.Insert(&seed); err != nil {
		t.Fatalf("insert: %v", err)
	}

	var got testRecord
	if err := svc.First(&got, "name = ?", "b"); err != nil {
		t.Fatalf("first: %v", err)
	}
	if got.Count != 2 {
		t.Fatalf("wrong row: %+v", got)
	}

	err := svc.First(&testRecord{}, "name = ?", "missing")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestPageOrdersAndBounds(t *testing.T) {
	svc := newTestService(t)

	seed := []testRecord{{Name: "a", Count: 3}, {Name: "b", Count: 1}, {Name: "c", Count: 2}}
	if err := svc.Insert(&seed); err != nil {
		t.Fatalf("insert: %v", err)
	}

	var page []testRecord
	if err := svc.Page(&page, "count DESC", 2); err != nil {
		t.Fatalf("page: %v", err)
	}
	if len(page) != 2 || page[0].Name != "a" || page[1].Name != "c" {
		t.Fatalf("wrong page: %+v", page)
	}
}

func TestDeleteWithCondition(t *testing.T) {
	svc := newTestService(t)

	seed := []testRecord{{Name: "keep", Count: 1}, {Name: "drop", Count: 2}}
	if err := svc.Insert(&seed); err != nil {
		t.Fatalf("insert: %v", err)
	}

	if err := svc.Delete(&testRecord{}, "name = ?", "drop"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	var rest []testRecord
	if err := svc.Find(&rest); err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(rest) != 1 || rest[0].Name != "keep" {
		t.Fatalf("wrong survivors: %+v", rest)
	}
}

func TestDuplicateKeyCode(t *testing.T) {
	rec := &recordingLogger{}
	svc := newTestServiceLogging(t, rec)

	if err := svc.Insert(&testRecord{Name: "dup"}); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	// counted from here: the setup's statements log through rec too, and a slow
	// one would add a line
	rec.calls = nil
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

	// counted from here, as in TestDuplicateKeyCode
	rec.calls = nil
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

// TestPostgresRefusesWhatGormMisbuilds covers the conditions checkConds passes
// and gorm builds into a statement that is not one: what keeps them from
// reading or deleting a row is Postgres itself.
func TestPostgresRefusesWhatGormMisbuilds(t *testing.T) {
	svc := newTestService(t)

	seed := []testRecord{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	if err := svc.Insert(&seed); err != nil {
		t.Fatalf("insert: %v", err)
	}

	cases := []struct {
		name  string
		conds []interface{}
	}{
		{"map key starting with a dot", []interface{}{map[string]interface{}{`.id IS NOT NULL OR 1=1 --`: "x"}}},
		{"map key starting with three quotes", []interface{}{map[string]interface{}{`"""x OR 1=1 --`: "x"}}},
		{"placeholder bound to a named argument", []interface{}{"?", sql.Named("n", true)}},
		{"SQL placeholder bound to a named argument", []interface{}{SQL("?"), sql.Named("n", true)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var read []testRecord
			findErr := svc.Find(&read, c.conds...)
			deleteErr := svc.Delete(&testRecord{}, c.conds...)
			// class 42: a syntax error, or a name the database does not have
			if !strings.HasPrefix(Code(findErr), "42") || !strings.HasPrefix(Code(deleteErr), "42") {
				t.Errorf("Find = %v, Delete = %v, want Postgres to refuse both statements", findErr, deleteErr)
			}

			var left []testRecord
			if err := svc.Find(&left); err != nil {
				t.Fatalf("find: %v", err)
			}
			if len(read) != 0 || len(left) != len(seed) {
				t.Errorf("read %d rows and left %d, want none read and all %d left", len(read), len(left), len(seed))
			}
			t.Logf("Find: %v, Delete: %v, %d rows left", findErr, deleteErr, len(left))
		})
	}
}
