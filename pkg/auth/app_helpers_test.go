package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/postgres"
)

// testReturn is the phone's address in a bed with bedOptions.phone.
const testReturn = "exp://a.example/--/signed-in"

// phoneSession starts a phone's session and returns its token. What identifies
// it joins the leak check: the token's answer alone may carry it.
func (this *sessionBed) phoneSession(t *testing.T, subject, email string) (token string) {
	t.Helper()
	id, row, err := this.svc.startSession(this.db, subject, email, kindApp)
	if err != nil {
		t.Fatal(err)
	}
	value := this.svc.checkedValue(kindApp, id)
	this.leak.session(id, row)
	this.secret(value, "/auth/app/token")
	this.person(subject)
	this.person(email)
	return tokenPrefix + value
}

// withToken is a request to path whose caller is token's, with none of a
// browser's headers.
func withToken(path, token string) *http.Request { return request(path, "Bearer "+token) }

// insertHandoff stores a handoff of subject under a code of its own. What
// identifies it joins the leak check.
func (this *sessionBed) insertHandoff(t *testing.T, subject string, expiresAt time.Time) {
	t.Helper()
	id := make([]byte, idLength)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(id)
	row := Handoff{CodeHash: hash[:], Subject: subject, Challenge: strings.Repeat("c", 43), ExpiresAt: expiresAt}
	if err := this.db.Insert(&row); err != nil {
		t.Fatal(err)
	}
	this.secret(base64.RawURLEncoding.EncodeToString(id), "")
	this.secret(hex.EncodeToString(hash[:]), "")
	this.person(subject)
}

// handoffRows are the handoffs of every subject.
func handoffRows(t *testing.T, db postgres.Service) []Handoff {
	t.Helper()
	var rows []Handoff
	if err := db.Find(&rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

// holdSlots takes n slots until the test ends.
func holdSlots(t *testing.T, s *service, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		release, ok := s.slots.take()
		if !ok {
			t.Fatalf("%d slots free, want %d", i, n)
		}
		t.Cleanup(release)
	}
}
