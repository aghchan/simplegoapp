package auth

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/postgres"
	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

const (
	trimCond  = "subject = ? AND id_hash NOT IN"
	sweepCond = "expires_at <= ?"
)

// catalogColumn is one row of information_schema.columns.
type catalogColumn struct {
	ColumnName             string
	DataType               string
	CharacterMaximumLength int
	IsNullable             string
}

func (catalogColumn) TableName() string { return "information_schema.columns" }

// catalogIndex is one row of pg_indexes.
type catalogIndex struct {
	Indexname string
	Indexdef  string
}

func (catalogIndex) TableName() string { return "pg_indexes" }

func catalog(t *testing.T, db postgres.Service, table string) ([]catalogColumn, []catalogIndex) {
	t.Helper()
	var columns []catalogColumn
	if err := db.Find(&columns, "table_schema = 'public' AND table_name = ?", table); err != nil {
		t.Fatal(err)
	}
	sort.Slice(columns, func(i, j int) bool { return columns[i].ColumnName < columns[j].ColumnName })

	var indexes []catalogIndex
	if err := db.Find(&indexes, "schemaname = 'public' AND tablename = ?", table); err != nil {
		t.Fatal(err)
	}
	sort.Slice(indexes, func(i, j int) bool { return indexes[i].Indexname < indexes[j].Indexname })
	return columns, indexes
}

func TestQ3SessionTable(t *testing.T) {
	log := &recordingLogger{}
	db := postgrestest.New(t, log)

	const stamp = "timestamp with time zone"
	wantColumns := []catalogColumn{
		{"created_at", stamp, 0, "NO"},
		{"email", "character varying", 320, "NO"},
		{"expires_at", stamp, 0, "NO"},
		{"id_hash", "bytea", 0, "NO"},
		{"kind", "character varying", 8, "NO"},
		{"last_seen_at", stamp, 0, "NO"},
		{"subject", "character varying", 255, "NO"},
	}
	wantIndexes := []catalogIndex{
		{"auth_sessions_pkey", "CREATE UNIQUE INDEX auth_sessions_pkey ON public.auth_sessions USING btree (id_hash)"},
		{"auth_sessions_subject_seen", "CREATE INDEX auth_sessions_subject_seen ON public.auth_sessions USING btree (subject, last_seen_at)"},
		{"idx_auth_sessions_expires_at", "CREATE INDEX idx_auth_sessions_expires_at ON public.auth_sessions USING btree (expires_at)"},
	}

	for _, run := range []string{"first run", "second run"} {
		db.RunMigrations([]interface{}{&Session{}})
		columns, indexes := catalog(t, db, "auth_sessions")
		if !reflect.DeepEqual(columns, wantColumns) {
			t.Fatalf("%s: columns = %+v, want %+v", run, columns, wantColumns)
		}
		if !reflect.DeepEqual(indexes, wantIndexes) {
			t.Fatalf("%s: indexes = %+v, want %+v", run, indexes, wantIndexes)
		}
	}
	logLacks(t, log, "failed")
}

func TestQ3HandoffTable(t *testing.T) {
	log := &recordingLogger{}
	db := postgrestest.New(t, log)

	wantColumns := []catalogColumn{
		{"challenge", "character varying", 43, "NO"},
		{"code_hash", "bytea", 0, "NO"},
		{"email", "character varying", 320, "NO"},
		{"expires_at", "timestamp with time zone", 0, "NO"},
		{"subject", "character varying", 255, "NO"},
	}
	wantIndexes := []catalogIndex{
		{"auth_handoffs_pkey", "CREATE UNIQUE INDEX auth_handoffs_pkey ON public.auth_handoffs USING btree (code_hash)"},
		{"idx_auth_handoffs_expires_at", "CREATE INDEX idx_auth_handoffs_expires_at ON public.auth_handoffs USING btree (expires_at)"},
		{"idx_auth_handoffs_subject", "CREATE INDEX idx_auth_handoffs_subject ON public.auth_handoffs USING btree (subject)"},
	}

	for _, run := range []string{"first run", "second run"} {
		db.RunMigrations([]interface{}{&Handoff{}})
		columns, indexes := catalog(t, db, "auth_handoffs")
		if !reflect.DeepEqual(columns, wantColumns) {
			t.Fatalf("%s: columns = %+v, want %+v", run, columns, wantColumns)
		}
		if !reflect.DeepEqual(indexes, wantIndexes) {
			t.Fatalf("%s: indexes = %+v, want %+v", run, indexes, wantIndexes)
		}
	}
	logLacks(t, log, "failed")
}

func TestStartSession(t *testing.T) {
	s, log, clock, db := newSessionService(t, "")

	t.Run("one row", func(t *testing.T) {
		now := clock.Now()
		id, row := start(t, s, "user_01")
		if len(id) != 32 {
			t.Fatalf("id is %d bytes, want 32", len(id))
		}
		rows := sessionRows(t, db, "user_01")
		if len(rows) != 1 {
			t.Fatalf("%d rows, want 1", len(rows))
		}
		hash := sha256.Sum256(id)
		for name, got := range map[string]Session{"stored": rows[0], "returned": row} {
			if !bytes.Equal(got.IDHash, hash[:]) {
				t.Errorf("%s: IDHash is not the id's SHA-256", name)
			}
			if got.Subject != "user_01" || got.Kind != "web" || got.Email != "user_01@example.test" {
				t.Errorf("%s: subject, kind, email = %q, %q, %q", name, got.Subject, got.Kind, got.Email)
			}
			if !got.CreatedAt.Equal(now) || !got.LastSeenAt.Equal(now) {
				t.Errorf("%s: created %v, last seen %v, want %v", name, got.CreatedAt, got.LastSeenAt, now)
			}
			if want := now.Add(7 * 24 * time.Hour); !got.ExpiresAt.Equal(want) {
				t.Errorf("%s: expires %v, want %v", name, got.ExpiresAt, want)
			}
		}
	})

	t.Run("each start has its own id", func(t *testing.T) {
		first, _ := start(t, s, "user_02")
		second, _ := start(t, s, "user_02")
		if bytes.Equal(first, second) {
			t.Fatal("two starts returned one id")
		}
		if got := len(sessionRows(t, db, "user_02")); got != 2 {
			t.Fatalf("%d rows, want 2", got)
		}
	})

	t.Run("no email", func(t *testing.T) {
		if _, _, err := s.startSession(s.db, "user_03", "", kindWeb); err != nil {
			t.Fatal(err)
		}
		if rows := sessionRows(t, db, "user_03"); len(rows) != 1 || rows[0].Email != "" {
			t.Fatalf("rows = %d, want 1 with no email", len(rows))
		}
	})

	t.Run("the subject's length", func(t *testing.T) {
		for _, length := range []int{0, 256} {
			db.Reset()
			if _, _, err := s.startSession(s.db, strings.Repeat("s", length), "", kindWeb); err == nil {
				t.Errorf("a subject of %d bytes started", length)
			}
			if got := db.Calls(""); got != 0 {
				t.Errorf("a subject of %d bytes made %d calls, want 0", length, got)
			}
		}
		longest := strings.Repeat("s", 255)
		start(t, s, longest)
		if got := len(sessionRows(t, db, longest)); got != 1 {
			t.Fatalf("%d rows for a subject of 255 bytes, want 1", got)
		}
	})

	logLacks(t, log, "failed", "session limit full")
	wantFreeSlots(t, s)
}

func TestStartSessionFails(t *testing.T) {
	s, log, _, db := newSessionService(t, "")
	log.leak.secret("user_01")

	t.Run("the insert", func(t *testing.T) {
		db.Before(func(call postgrestest.Call) error {
			if call.Method == "Insert" {
				return errors.New("hooked failure")
			}
			return nil
		})
		defer db.Before(nil)
		db.Reset()

		id, _, err := s.startSession(s.db, "user_01", "", kindWeb)
		if err == nil || id != nil {
			t.Fatalf("id %d bytes, err %v, want no id and an error", len(id), err)
		}
		if got := db.Calls(""); got != 1 {
			t.Fatalf("%d calls, want the insert alone", got)
		}
		if got := len(sessionRows(t, db, "user_01")); got != 0 {
			t.Fatalf("%d rows, want 0", got)
		}
		wantFreeSlots(t, s)
	})

	t.Run("no random bytes", func(t *testing.T) {
		random := s.rand
		s.rand = bytes.NewReader(make([]byte, 31))
		defer func() { s.rand = random }()
		db.Reset()

		if _, _, err := s.startSession(s.db, "user_01", "", kindWeb); err == nil {
			t.Fatal("started on 31 random bytes")
		}
		if got := db.Calls(""); got != 0 {
			t.Fatalf("%d calls, want 0", got)
		}
		wantFreeSlots(t, s)
	})

	t.Run("no slot", func(t *testing.T) {
		for i := 0; i < 32; i++ {
			release, ok := s.slots.take()
			if !ok {
				t.Fatalf("take %d refused", i+1)
			}
			defer release()
		}
		db.Reset()

		if _, _, err := s.startSession(s.db, "user_01", "", kindWeb); err == nil {
			t.Fatal("started with every slot held")
		}
		if got := db.Calls(""); got != 0 {
			t.Fatalf("%d calls, want 0", got)
		}
		if got := countLines(log, "auth: session limit full"); got != 1 {
			t.Fatalf("%d limit lines, want 1", got)
		}
	})
}

func TestS13SessionCap(t *testing.T) {
	s, log, clock, db := newSessionService(t, "")
	start(t, s, "other")

	t.Run("the 21st drops the oldest", func(t *testing.T) {
		var ids [][]byte
		for i := 0; i < 20; i++ {
			clock.Advance(time.Second)
			_, row := start(t, s, "user_01")
			ids = append(ids, row.IDHash)
		}
		wantHashes(t, sessionRows(t, db, "user_01"), ids)

		clock.Advance(time.Second)
		_, row := start(t, s, "user_01")
		wantHashes(t, sessionRows(t, db, "user_01"), append(ids[1:], row.IDHash))
	})

	t.Run("the 21st drops the least recently seen", func(t *testing.T) {
		var ids [][]byte
		first, row := start(t, s, "user_02")
		ids = append(ids, row.IDHash)
		for i := 0; i < 19; i++ {
			clock.Advance(time.Second)
			_, row := start(t, s, "user_02")
			ids = append(ids, row.IDHash)
		}
		clock.Advance(time.Hour)
		if _, err := s.lookupSession(s.checkedValue(kindWeb, first), kindWeb, nil); err != nil {
			t.Fatal(err)
		}

		clock.Advance(time.Second)
		_, row = start(t, s, "user_02")
		wantHashes(t, sessionRows(t, db, "user_02"), append(ids[2:], ids[0], row.IDHash))
	})

	t.Run("16 at once", func(t *testing.T) {
		clock.Advance(time.Second)
		var wg sync.WaitGroup
		var refused atomic.Int32
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, _, err := s.startSession(s.db, "user_01", "", kindWeb); err != nil {
					refused.Add(1)
				}
			}()
		}
		wg.Wait()
		if got := refused.Load(); got != 0 {
			t.Fatalf("%d of 16 starts failed", got)
		}

		rows := sessionRows(t, db, "user_01")
		if len(rows) != 20 {
			t.Fatalf("%d rows, want exactly 20", len(rows))
		}
		newest := 0
		for _, row := range rows {
			if row.LastSeenAt.Equal(clock.Now()) {
				newest++
			}
		}
		if newest != 16 {
			t.Fatalf("%d of the 16 new sessions remain, want all", newest)
		}
		logLacks(t, log, "failed")
	})

	t.Run("a failing trim", func(t *testing.T) {
		db.Before(failCond(trimCond))
		defer db.Before(nil)
		clock.Advance(time.Second)

		start(t, s, "user_01")
		if got := len(sessionRows(t, db, "user_01")); got != 21 {
			t.Fatalf("%d rows, want 21", got)
		}
		if got := countLines(log, "auth: session trim failed"); got != 1 {
			t.Fatalf("%d trim lines, want 1", got)
		}
	})

	if got := len(sessionRows(t, db, "other")); got != 1 {
		t.Fatalf("%d rows of the other subject, want 1", got)
	}
	wantFreeSlots(t, s)
}

func TestS18Sweep(t *testing.T) {
	s, log, clock, db := newSessionService(t, "")
	insert := func(subject string, expiresAt time.Time) {
		t.Helper()
		hash := sha256.Sum256([]byte(subject))
		row := Session{
			IDHash:     hash[:],
			Subject:    subject,
			Kind:       "web",
			CreatedAt:  clock.Now(),
			LastSeenAt: clock.Now(),
			ExpiresAt:  expiresAt,
		}
		if err := db.Insert(&row); err != nil {
			t.Fatal(err)
		}
	}
	wantRows := func(subject string, want int) {
		t.Helper()
		if got := len(sessionRows(t, db, subject)); got != want {
			t.Fatalf("%d rows of %s, want %d", got, subject, want)
		}
	}
	sweeps := 0
	count := func(call postgrestest.Call) error {
		if hasCond(call, sweepCond) {
			sweeps++
		}
		return nil
	}
	db.Before(count)
	wantSweeps := func(want int) {
		t.Helper()
		if sweeps != want {
			t.Fatalf("%d sweeps, want %d", sweeps, want)
		}
	}

	insert("expired", clock.Now().Add(-time.Hour))
	insert("expiring", clock.Now())
	insert("live", clock.Now().Add(time.Second))
	start(t, s, "user_01")
	wantSweeps(1)
	wantRows("expired", 0)
	wantRows("expiring", 0)
	wantRows("live", 1)

	clock.Advance(59 * time.Minute)
	start(t, s, "user_01")
	wantSweeps(1)
	wantRows("live", 1)

	clock.Advance(time.Minute)
	start(t, s, "user_01")
	wantSweeps(2)
	wantRows("live", 0)
	logLacks(t, log, "failed")

	insert("expired", clock.Now())
	clock.Advance(time.Hour)
	db.Before(failCond(sweepCond))
	start(t, s, "user_01")
	wantRows("user_01", 4)
	wantRows("expired", 1)
	if got := countLines(log, "auth: sweep failed"); got != 1 {
		t.Fatalf("%d sweep lines, want 1", got)
	}

	db.Before(count)
	start(t, s, "user_01")
	wantSweeps(2)
	clock.Advance(time.Hour)
	start(t, s, "user_01")
	wantSweeps(3)
	wantRows("expired", 0)
	wantFreeSlots(t, s)
}

func TestSessionLimit(t *testing.T) {
	limit := &sessionLimit{}
	var releases []func()
	for i := 0; i < 32; i++ {
		release, ok := limit.take()
		if !ok {
			t.Fatalf("take %d refused", i+1)
		}
		releases = append(releases, release)
	}
	if _, ok := limit.take(); ok {
		t.Fatal("a 33rd take succeeded")
	}

	releases[0]()
	releases[0]()
	if _, ok := limit.take(); !ok {
		t.Fatal("a take after a release was refused")
	}
	if _, ok := limit.take(); ok {
		t.Fatal("a second release freed a slot")
	}
}

// wantHashes fails unless rows hold exactly hashes, in order.
func wantHashes(t *testing.T, rows []Session, hashes [][]byte) {
	t.Helper()
	if len(rows) != len(hashes) {
		t.Fatalf("%d rows, want %d", len(rows), len(hashes))
	}
	for i, row := range rows {
		if !bytes.Equal(row.IDHash, hashes[i]) {
			t.Fatalf("row %d of %d is not the session expected there", i+1, len(rows))
		}
	}
}
