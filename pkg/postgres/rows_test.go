package postgres

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
)

// stamped has a column gorm sets on every update it runs.
type stamped struct {
	ID        uint
	UpdatedAt time.Time
}

var countingMethods = []struct {
	name string
	call func(svc service, conds ...interface{}) (int64, error)
}{
	{"Update", func(svc service, conds ...interface{}) (int64, error) {
		return svc.Update(&trip{}, map[string]interface{}{"status": "open"}, conds...)
	}},
	{"DeleteReturning", func(svc service, conds ...interface{}) (int64, error) {
		return svc.DeleteReturning(&[]trip{}, conds...)
	}},
}

func seedRecords(t *testing.T, svc Service) []testRecord {
	t.Helper()
	seed := []testRecord{{Name: "a", Count: 1}, {Name: "b", Count: 2}}
	if err := svc.Insert(&seed); err != nil {
		t.Fatalf("insert: %v", err)
	}

	return seed
}

func assertRecords(t *testing.T, svc Service, want []testRecord) {
	t.Helper()
	var got []testRecord
	if err := svc.Page(&got, "id", 100); err != nil {
		t.Fatalf("reading the rows: %v", err)
	}
	if len(got) != len(want) || (len(want) > 0 && !reflect.DeepEqual(got, want)) {
		t.Errorf("rows = %+v, want %+v", got, want)
	}
}

// countsOf runs call 16 times at once and returns what each counted.
func countsOf(t *testing.T, call func() (int64, error)) []int64 {
	t.Helper()
	counts, errs := make([]int64, 16), make([]error, 16)
	var wait sync.WaitGroup
	for i := range counts {
		wait.Add(1)
		go func() {
			defer wait.Done()
			counts[i], errs[i] = call()
		}()
	}
	wait.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Errorf("concurrent calls: %v", err)
	}

	return counts
}

// assertOneWinner checks one of the counts is 1 and the others are 0.
func assertOneWinner(t *testing.T, counts []int64) {
	t.Helper()
	ones := 0
	for _, count := range counts {
		if count == 1 {
			ones++
		} else if count != 0 {
			t.Errorf("a call counted %d", count)
		}
	}
	if ones != 1 {
		t.Errorf("counts = %v, want one 1 and the rest 0", counts)
	}
}

func assertCount(t *testing.T, got int64, err error, want int64) {
	t.Helper()
	if got != want || err != nil {
		t.Errorf("returned %d, %v, want %d and no error", got, err, want)
	}
}

func TestQ1Update(t *testing.T) {
	t.Run("changes the row once", func(t *testing.T) {
		svc := newTestService(t)
		rows := seedRecords(t, svc)
		update := func() (int64, error) {
			return svc.Update(&testRecord{}, map[string]interface{}{"count": 5}, "name = ? AND count = ?", "a", 1)
		}

		got, err := update()
		assertCount(t, got, err, 1)
		rows[0].Count = 5
		assertRecords(t, svc, rows)

		got, err = update()
		assertCount(t, got, err, 0)
		assertRecords(t, svc, rows)
	})

	t.Run("16 at once", func(t *testing.T) {
		svc := newTestService(t)
		seedRecords(t, svc)
		assertOneWinner(t, countsOf(t, func() (int64, error) {
			return svc.Update(&testRecord{}, map[string]interface{}{"count": 5}, "name = ? AND count = ?", "a", 1)
		}))
	})

	t.Run("never inserts", func(t *testing.T) {
		svc := newTestService(t)
		got, err := svc.Update(&testRecord{}, map[string]interface{}{"name": "a", "count": 5}, "name = ?", "a")
		assertCount(t, got, err, 0)
		assertRecords(t, svc, nil)
	})

	t.Run("empty map", func(t *testing.T) {
		svc := newTestService(t)
		rows := seedRecords(t, svc)
		got, err := svc.Update(&testRecord{}, map[string]interface{}{}, "name = ?", "a")
		assertCount(t, got, err, 0)
		assertRecords(t, svc, rows)
	})

	// gorm would set updated_at, and count the row as changed
	t.Run("empty map on a model with UpdatedAt", func(t *testing.T) {
		pool := &recordingPool{}
		got, err := poolService(t, &recordingLogger{}, pool).Update(&stamped{}, map[string]interface{}{}, "id = ?", 1)
		assertCount(t, got, err, 0)
		if len(pool.seen) != 0 {
			t.Errorf("statements = %+v, want none", pool.seen)
		}
	})

	t.Run("a commit that fails counts nothing", func(t *testing.T) {
		rec := &recordingLogger{}
		pool := &beginningPool{tx: &committingPool{commitErr: errors.New("commit " + marker)}}
		got, err := poolService(t, rec, pool).Update(&trip{}, map[string]interface{}{"name": marker}, "id = ?", 1)
		assertCallError(t, err, "postgres: *errors.errorString")
		if got != 0 {
			t.Errorf("counted %d, want 0: the change was not committed", got)
		}
		assertQueryFailedOnly(t, rec)
	})

	t.Run("no condition", func(t *testing.T) {
		assertNoConditionRefused(t, func(svc Service) (int64, error) {
			return svc.Update(&testRecord{}, map[string]interface{}{"count": 5})
		})
	})

	t.Run("a statement that fails", func(t *testing.T) {
		assertStatementFails(t, func(svc Service) (int64, error) {
			return svc.Update(&testRecord{}, map[string]interface{}{"nope": marker}, "name = ?", "a")
		})
	})
}

func TestQ2DeleteReturning(t *testing.T) {
	t.Run("returns the row once", func(t *testing.T) {
		svc := newTestService(t)
		rows := seedRecords(t, svc)

		var deleted []testRecord
		got, err := svc.DeleteReturning(&deleted, "name = ?", "a")
		assertCount(t, got, err, 1)
		if !reflect.DeepEqual(deleted, rows[:1]) {
			t.Errorf("deleted = %+v, want %+v", deleted, rows[:1])
		}
		assertRecords(t, svc, rows[1:])

		var again []testRecord
		got, err = svc.DeleteReturning(&again, "name = ?", "a")
		assertCount(t, got, err, 0)
		if len(again) != 0 {
			t.Errorf("second call returned %+v, want no row", again)
		}
		assertRecords(t, svc, rows[1:])
	})

	t.Run("16 at once", func(t *testing.T) {
		svc := newTestService(t)
		rows := seedRecords(t, svc)
		assertOneWinner(t, countsOf(t, func() (int64, error) {
			var deleted []testRecord
			count, err := svc.DeleteReturning(&deleted, "name = ?", "a")
			if int(count) != len(deleted) || (count == 1 && deleted[0] != rows[0]) {
				t.Errorf("counted %d and returned %+v", count, deleted)
			}

			return count, err
		}))
		assertRecords(t, svc, rows[1:])
	})

	t.Run("no condition", func(t *testing.T) {
		assertNoConditionRefused(t, func(svc Service) (int64, error) {
			return svc.DeleteReturning(&[]testRecord{})
		})
	})

	t.Run("a statement that fails", func(t *testing.T) {
		assertStatementFails(t, func(svc Service) (int64, error) {
			return svc.DeleteReturning(&[]testRecord{}, "nope = ?", marker)
		})
	})
}

func assertNoConditionRefused(t *testing.T, call func(svc Service) (int64, error)) {
	t.Helper()
	svc := newTestService(t)
	rows := seedRecords(t, svc)

	got, err := call(svc)
	assertCallError(t, err, "postgres: *errors.errorString")
	if got != 0 || !errors.Is(err, gorm.ErrMissingWhereClause) {
		t.Errorf("returned %d, %v, want 0 and gorm's refusal", got, err)
	}
	assertRecords(t, svc, rows)
}

func assertStatementFails(t *testing.T, call func(svc Service) (int64, error)) {
	t.Helper()
	rec := &recordingLogger{}
	svc := newTestServiceLogging(t, rec)
	rows := seedRecords(t, svc)

	// counted from here, as in TestDuplicateKeyCode
	rec.calls = nil
	got, err := call(svc)
	assertCallError(t, err, "postgres: SQLSTATE 42703")
	if got != 0 {
		t.Errorf("counted %d, want 0", got)
	}
	assertQueryFailedOnly(t, rec)
	assertRecords(t, svc, rows)
}

// TestQ1Q2Conditions covers what both methods share with the older ones: which
// conditions are refused, and the line of a call that ran no statement.
func TestQ1Q2Conditions(t *testing.T) {
	for _, m := range countingMethods {
		call := func(conds ...interface{}) func(svc service) error {
			return func(svc service) error {
				count, err := m.call(svc, conds...)
				if count != 0 {
					t.Errorf("%s counted %d, want 0", m.name, count)
				}

				return err
			}
		}

		t.Run(m.name+"/lone string", func(t *testing.T) {
			assertRefused(t, ErrStringCondition, call("count > 0"))
		})
		for _, c := range stringConditions {
			t.Run(m.name+"/"+c.name, func(t *testing.T) {
				assertRefused(t, ErrStringCondition, call(c.conds...))
			})
		}
		for _, c := range emptyConditions() {
			t.Run(m.name+"/"+c.name, func(t *testing.T) {
				assertRefused(t, ErrEmptyCondition, call(c.conds...))
			})
		}

		t.Run(m.name+"/SQL", func(t *testing.T) {
			pool := &recordingPool{}
			_, _ = m.call(poolService(t, &recordingLogger{}, pool), SQL("deleted_at IS NOT NULL"))
			if len(pool.seen) != 1 || !strings.Contains(pool.seen[0].sql, " WHERE deleted_at IS NOT NULL") {
				t.Errorf("statements = %+v, want one under the condition", pool.seen)
			}
		})

		t.Run(m.name+"/closed port", func(t *testing.T) {
			rec := &recordingLogger{}
			assertCallError(t, call("id = ?", 1)(downService(t, rec)), "postgres: *pgconn.ConnectError")
			assertCallFailed(t, rec, "*pgconn.ConnectError")
			if len(rec.calls) != 1 {
				t.Errorf("calls = %+v, want the one line", rec.calls)
			}
		})
	}
}
