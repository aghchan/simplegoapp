package auth

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/aghchan/simplegoapp/pkg/postgres"
)

const (
	webIdle         = 7 * 24 * time.Hour
	webAbsolute     = 30 * 24 * time.Hour
	appIdle         = 30 * 24 * time.Hour
	appAbsolute     = 30 * 24 * time.Hour
	touchInterval   = time.Hour
	sweepInterval   = time.Hour
	sessionCap      = 20 // per subject, both kinds together
	maxSessionCalls = 32
	maxSubject      = 255 // bytes
	maxEmail        = 320 // bytes

	kindWeb = "web"
	kindApp = "app"
)

var (
	errSessionBusy = errors.New("auth: no free session slot")
	errSubject     = fmt.Errorf("auth: session subject must be 1 to %d bytes", maxSubject)
)

// Session is one live session. An app that lists app.WebApp or app.AppSignIn
// registers it in its models.
type Session struct {
	IDHash     []byte    `gorm:"primaryKey;type:bytea"` // SHA-256 of the id only the client holds
	Subject    string    `gorm:"type:varchar(255);not null;index:auth_sessions_subject_seen,priority:1"`
	Kind       string    `gorm:"type:varchar(8);not null"`
	Email      string    `gorm:"type:varchar(320);not null;default:''"`
	CreatedAt  time.Time `gorm:"not null"`
	LastSeenAt time.Time `gorm:"not null;index:auth_sessions_subject_seen,priority:2"`
	ExpiresAt  time.Time `gorm:"not null;index"` // the earlier of the idle and the absolute expiry
}

func (Session) TableName() string { return "auth_sessions" }

// lifetimes are kind's idle and absolute expiry.
func lifetimes(kind string) (idle, absolute time.Duration) {
	if kind == kindApp {
		return appIdle, appAbsolute
	}
	return webIdle, webAbsolute
}

// sessionLimit bounds this instance's requests inside Postgres for a session:
// at most 32 at once. No postgres.Service method takes a context, so without
// it a stalled database would hold every request that carries a session.
type sessionLimit struct {
	mu   sync.Mutex
	held int
}

// take takes a slot and never waits for one: ok is false when all are held.
// release gives the slot back; a second call does nothing.
func (this *sessionLimit) take() (release func(), ok bool) {
	this.mu.Lock()
	defer this.mu.Unlock()

	if this.held >= maxSessionCalls {
		return nil, false
	}
	this.held++

	var once sync.Once
	return func() {
		once.Do(func() {
			this.mu.Lock()
			defer this.mu.Unlock()
			this.held--
		})
	}, true
}

// startSession inserts a session for subject and returns its id, of which only
// the hash is stored. It then trims the subject to its newest sessions and
// sweeps expired rows when that is due; neither failing fails the start.
func (this *service) startSession(db postgres.Service, subject, email, kind string) (id []byte, row Session, err error) {
	if len(subject) == 0 || len(subject) > maxSubject {
		return nil, Session{}, errSubject
	}
	release, ok := this.slots.take()
	if !ok {
		this.logger.Warn("auth: session limit full")
		return nil, Session{}, errSessionBusy
	}
	defer release()

	id, row, err = this.insertSession(db, subject, email, kind)
	if err != nil {
		return nil, Session{}, err
	}
	this.settleSessions(db, subject, row.CreatedAt)

	return id, row, nil
}

// insertSession makes an id and inserts its session through db. The caller has
// checked subject and holds a slot.
func (this *service) insertSession(db postgres.Service, subject, email, kind string) (id []byte, row Session, err error) {
	id = make([]byte, 32)
	if _, err := io.ReadFull(this.rand, id); err != nil {
		return nil, Session{}, err
	}
	hash := sha256.Sum256(id)
	now := this.now()
	idle, _ := lifetimes(kind)
	row = Session{
		IDHash:     hash[:],
		Subject:    subject,
		Kind:       kind,
		Email:      email,
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  now.Add(idle),
	}
	if err := db.Insert(&row); err != nil {
		return nil, Session{}, err
	}

	return id, row, nil
}

// settleSessions trims subject and sweeps when that is due; neither failing is
// returned. The caller holds a slot.
func (this *service) settleSessions(db postgres.Service, subject string, now time.Time) {
	this.trimSessions(db, subject)
	this.sweep(db, now)
}

// trimSessions keeps subject's newest sessions, up to the cap. It runs after
// the insert, so of concurrent starts the last to trim sees every row.
func (this *service) trimSessions(db postgres.Service, subject string) {
	err := db.Delete(
		&Session{},
		"subject = ? AND id_hash NOT IN (SELECT id_hash FROM auth_sessions WHERE subject = ? ORDER BY last_seen_at DESC, id_hash LIMIT ?)",
		subject,
		subject,
		sessionCap,
	)
	if err != nil {
		this.logger.Error("auth: session trim failed", "error", err.Error())
	}
}

// sweep deletes the expired sessions, and with phone sign-in on the expired
// handoffs, at most once an interval. It runs inside a sign-in and never on a
// timer: a host may stop an idle process.
func (this *service) sweep(db postgres.Service, now time.Time) {
	if !this.sweepDue(now) {
		return
	}
	if err := db.Delete(&Session{}, "expires_at <= ?", now); err != nil {
		this.logger.Error("auth: sweep failed", "error", err.Error())
	}
	// an app without phone sign-in need not have the table
	if !this.appSignIn {
		return
	}
	if err := db.Delete(&Handoff{}, "expires_at <= ?", now); err != nil {
		this.logger.Error("auth: sweep failed", "error", err.Error())
	}
}

// sweepDue records now as the last sweep when it reports true, so concurrent
// starts run one sweep between them.
func (this *service) sweepDue(now time.Time) bool {
	this.sweepMu.Lock()
	defer this.sweepMu.Unlock()

	if now.Sub(this.lastSweep) < sweepInterval {
		return false
	}
	this.lastSweep = now
	return true
}
