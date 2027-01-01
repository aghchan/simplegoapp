package postgrestest

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/postgres"
	"github.com/aghchan/simplegoapp/pkg/postgres/internal/testdb"
)

type item struct {
	Name string `gorm:"primaryKey"`
}

type activity struct {
	Datname string
}

func (activity) TableName() string { return "pg_stat_activity" }

type database struct {
	Datname string
}

func (database) TableName() string { return "pg_database" }

func databaseName(t *testing.T, svc postgres.Service) string {
	t.Helper()

	var rows []activity
	if err := svc.Find(&rows, postgres.SQL("pid = pg_backend_pid()")); err != nil || len(rows) != 1 {
		t.Fatalf("reading the database name: %d rows, %v", len(rows), err)
	}

	return rows[0].Datname
}

func databasesNamed(t *testing.T, svc postgres.Service, names []string) int {
	t.Helper()

	var rows []database
	if err := svc.Find(&rows, "datname IN ?", names); err != nil {
		t.Fatalf("reading pg_database: %v", err)
	}

	return len(rows)
}

func countItems(t *testing.T, svc postgres.Service) int {
	t.Helper()

	var rows []item
	if err := svc.Find(&rows); err != nil {
		t.Fatalf("reading items: %v", err)
	}

	return len(rows)
}

func TestQ4New(t *testing.T) {
	testdb.ClosePort(t)
	open := func(t testing.TB) { New(t, logger.NewService()) }

	t.Setenv("REQUIRE_POSTGRES", "")
	if skipped, failed, message := testdb.Outcome(open); !skipped || failed {
		t.Errorf("without REQUIRE_POSTGRES: skipped %v, failed %v: %s", skipped, failed, message)
	}

	t.Setenv("REQUIRE_POSTGRES", "1")
	if skipped, failed, message := testdb.Outcome(open); skipped || !failed {
		t.Errorf("with REQUIRE_POSTGRES=1: skipped %v, failed %v: %s", skipped, failed, message)
	}
}

func TestNewIsolatedAndDropped(t *testing.T) {
	outside := New(t, logger.NewService())

	var names []string
	t.Run("two databases", func(t *testing.T) {
		first, second := New(t, logger.NewService()), New(t, logger.NewService())
		for _, svc := range []postgres.Service{first, second} {
			svc.RunMigrations([]interface{}{&item{}})
			name := databaseName(t, svc)
			if !strings.HasPrefix(name, "sgatest_") {
				t.Fatalf("database is %q, want a name of its own", name)
			}
			names = append(names, name)
		}

		if err := first.Insert(&item{Name: "a"}); err != nil {
			t.Fatalf("insert: %v", err)
		}
		if got := countItems(t, first); got != 1 {
			t.Errorf("the first database holds %d rows, want 1", got)
		}
		if got := countItems(t, second); got != 0 {
			t.Errorf("the second database holds %d rows, want 0", got)
		}
		if got := databasesNamed(t, outside, names); got != 2 {
			t.Errorf("%d databases while the test runs, want 2", got)
		}
	})

	// each service's pool still holds its connection here: a Service has no Close
	if got := databasesNamed(t, outside, names); got != 0 {
		t.Errorf("%d of %v left after the test, want 0", got, names)
	}
}

func TestHooked(t *testing.T) {
	svc := Hook(New(t, logger.NewService()))
	svc.RunMigrations([]interface{}{&item{}})

	t.Run("every method", func(t *testing.T) {
		calls := map[string]func(postgres.Service) error{
			"Find":        func(svc postgres.Service) error { return svc.Find(&[]item{}, "name = ?", "a") },
			"First":       func(svc postgres.Service) error { return svc.First(&item{}, "name = ?", "a") },
			"Page":        func(svc postgres.Service) error { return svc.Page(&[]item{}, "name", 1, "name = ?", "a") },
			"GetOrCreate": func(svc postgres.Service) error { return svc.GetOrCreate(&item{}, item{Name: "a"}) },
			"Insert":      func(svc postgres.Service) error { return svc.Insert(&item{Name: "a"}) },
			"Upsert":      func(svc postgres.Service) error { return svc.Upsert(&item{Name: "a"}) },
			"Delete":      func(svc postgres.Service) error { return svc.Delete(&item{}, "name = ?", "a") },
			"Update": func(svc postgres.Service) error {
				_, err := svc.Update(&item{}, map[string]interface{}{"name": "b"}, "name = ?", "a")

				return err
			},
			"DeleteReturning": func(svc postgres.Service) error {
				_, err := svc.DeleteReturning(&[]item{}, "name = ?", "a")

				return err
			},
			"Transaction": func(svc postgres.Service) error {
				return svc.Transaction(func(postgres.Service) error { return nil })
			},
		}

		// A method the interface gains and Hooked does not would pass its calls
		// on unhooked.
		methods := reflect.TypeOf((*postgres.Service)(nil)).Elem()
		for i := 0; i < methods.NumMethod(); i++ {
			name := methods.Method(i).Name
			if name != "RunMigrations" && calls[name] == nil {
				t.Errorf("%s has no case here", name)
			}
		}

		stopped := errors.New("stopped")
		for name, call := range calls {
			var seen Call
			svc.Reset()
			svc.Before(func(call Call) error {
				seen = call

				return stopped
			})
			if err := call(svc); err != stopped {
				t.Errorf("%s returned %v, want the hook's error", name, err)
			}
			if seen.Method != name {
				t.Errorf("%s reached the hook as %q", name, seen.Method)
			}
			if svc.Calls(name) != 1 || svc.Calls("") != 1 {
				t.Errorf("%s: %d calls of it, %d in all, want 1 and 1", name, svc.Calls(name), svc.Calls(""))
			}
		}

		svc.Before(nil)
		if got := countItems(t, svc); got != 0 {
			t.Errorf("%d rows written by calls the hook failed, want 0", got)
		}
	})

	t.Run("the hook sees the model and conditions", func(t *testing.T) {
		var seen Call
		svc.Before(func(call Call) error {
			seen = call

			return nil
		})
		defer svc.Before(nil)

		row := &item{}
		if err := svc.First(row, "name = ?", "none"); err != postgres.ErrNotFound {
			t.Errorf("First returned %v, want ErrNotFound", err)
		}
		if seen.Model != interface{}(row) || !reflect.DeepEqual(seen.Conds, []interface{}{"name = ?", "none"}) {
			t.Errorf("hook saw %+v", seen)
		}
	})

	t.Run("no hook passes on and counts", func(t *testing.T) {
		svc.Reset()
		if err := svc.Insert(&item{Name: "kept"}); err != nil {
			t.Fatalf("insert: %v", err)
		}
		if got := countItems(t, svc); got != 1 {
			t.Errorf("%d rows, want 1", got)
		}
		if svc.Calls("Insert") != 1 || svc.Calls("") != 2 {
			t.Errorf("%d inserts, %d calls, want 1 and 2", svc.Calls("Insert"), svc.Calls(""))
		}
	})

	t.Run("changed rows are summed", func(t *testing.T) {
		svc.Reset()
		if err := svc.Insert(&[]item{{Name: "x"}, {Name: "y"}, {Name: "z"}}); err != nil {
			t.Fatalf("insert: %v", err)
		}
		update := func(svc postgres.Service, from, to string) {
			if _, err := svc.Update(&item{}, map[string]interface{}{"name": to}, "name = ?", from); err != nil {
				t.Errorf("update: %v", err)
			}
		}
		update(svc, "x", "w")
		update(svc, "x", "w")
		err := svc.Transaction(func(tx postgres.Service) error {
			update(tx, "w", "x")

			return nil
		})
		if err != nil {
			t.Errorf("transaction: %v", err)
		}
		var deleted []item
		count, err := svc.DeleteReturning(&deleted, "name IN ?", []string{"x", "y", "z"})
		if count != 3 || len(deleted) != 3 || err != nil {
			t.Errorf("DeleteReturning = %d, %v with rows %+v, want 3 rows", count, err, deleted)
		}
		if svc.Calls("Update") != 3 || svc.Changed("Update") != 2 || svc.Changed("DeleteReturning") != 3 {
			t.Errorf(
				"%d updates changed %d rows and %d were deleted, want 3, 2 and 3",
				svc.Calls("Update"), svc.Changed("Update"), svc.Changed("DeleteReturning"),
			)
		}

		svc.Reset()
		if svc.Changed("Update") != 0 || svc.Changed("DeleteReturning") != 0 {
			t.Errorf("Reset left %d and %d", svc.Changed("Update"), svc.Changed("DeleteReturning"))
		}
	})

	t.Run("a call inside a transaction", func(t *testing.T) {
		stopped := errors.New("stopped")
		svc.Before(func(call Call) error {
			if call.Method == "Insert" {
				return stopped
			}

			return nil
		})
		defer svc.Before(nil)

		err := svc.Transaction(func(tx postgres.Service) error {
			return tx.Insert(&item{Name: "inside"})
		})
		if err != stopped {
			t.Errorf("Transaction returned %v, want the hook's error", err)
		}
	})

	t.Run("blocked calls block together", func(t *testing.T) {
		svc.Reset()
		entered, release := make(chan struct{}, 2), make(chan struct{})
		svc.Before(func(Call) error {
			entered <- struct{}{}
			<-release

			return nil
		})
		defer svc.Before(nil)

		done := make(chan error, 2)
		for i := 0; i < 2; i++ {
			go func() { done <- svc.Find(&[]item{}) }()
		}
		wait := time.After(10 * time.Second)
		for i := 0; i < 2; i++ {
			select {
			case <-entered:
			case <-wait:
				close(release)
				t.Fatalf("%d of 2 calls reached the hook", i)
			}
		}
		if got := svc.Calls("Find"); got != 2 {
			t.Errorf("%d calls counted while blocked, want 2", got)
		}
		select {
		case err := <-done:
			t.Errorf("a call returned before release: %v", err)
		default:
		}

		close(release)
		for i := 0; i < 2; i++ {
			if err := <-done; err != nil {
				t.Errorf("after release: %v", err)
			}
		}
	})
}
