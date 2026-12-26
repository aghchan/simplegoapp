package auth

import (
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	"github.com/aghchan/simplegoapp/pkg/postgres"
	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

// newSessionService is newWebService on a database of its own that holds the
// sessions table. The clock starts at a whole second, UTC: Postgres keeps
// microseconds, and the boundary cases compare exactly.
func newSessionService(t *testing.T, workos string) (*service, *recordingLogger, *testClock, *postgrestest.Hooked) {
	t.Helper()
	log := &recordingLogger{}
	db := postgrestest.Hook(postgrestest.New(t, log))
	db.RunMigrations([]interface{}{&Session{}})

	s := NewService(webConfig(authtest.NewIssuer(t), workos), log, db).(*service)
	clock := &testClock{now: time.Now().UTC().Truncate(time.Second)}
	s.now = clock.Now
	return s, log, clock, db
}

// sessionRows are subject's rows, the oldest last_seen_at first.
func sessionRows(t *testing.T, db postgres.Service, subject string) []Session {
	t.Helper()
	var rows []Session
	if err := db.Find(&rows, "subject = ?", subject); err != nil {
		t.Fatal(err)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].LastSeenAt.Before(rows[j].LastSeenAt) })
	return rows
}

// start starts a web session for subject on the service's own database.
func start(t *testing.T, s *service, subject string) ([]byte, Session) {
	t.Helper()
	id, row, err := s.startSession(s.db, subject, subject+"@example.test", kindWeb)
	if err != nil {
		t.Fatal(err)
	}
	return id, row
}

// failCond is a hook that fails every call whose condition starts with cond.
func failCond(cond string) func(postgrestest.Call) error {
	return func(call postgrestest.Call) error {
		if hasCond(call, cond) {
			return errors.New("hooked failure")
		}
		return nil
	}
}

func hasCond(call postgrestest.Call, cond string) bool {
	if len(call.Conds) == 0 {
		return false
	}
	text, _ := call.Conds[0].(string)
	return strings.HasPrefix(text, cond)
}

// countLines is how many log lines hold msg.
func countLines(log *recordingLogger, msg string) int {
	count := 0
	for _, line := range log.Entries() {
		if strings.Contains(line, msg) {
			count++
		}
	}
	return count
}

// wantFreeSlots fails unless all 32 slots are free.
func wantFreeSlots(t *testing.T, s *service) {
	t.Helper()
	for i := 0; i < 32; i++ {
		release, ok := s.slots.take()
		if !ok {
			t.Fatalf("%d slots free, want 32", i)
		}
		defer release()
	}
}
