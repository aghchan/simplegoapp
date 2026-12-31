package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/postgres"
)

// testReturn is the phone's address in a bed with bedOptions.phone.
const testReturn = "exp://a.example/--/signed-in"

// phoneRequestID is the request id of every request of a phone's sign-in.
const phoneRequestID = "req-phone"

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

// phoneFlow is a phone's sign-in that WorkOS has sent back.
type phoneFlow struct{ state, code, verifier string }

// challengeFor is verifier's S256 PKCE challenge.
func challengeFor(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// phoneGet is a phone's sign-in sheet opening path, with a Sec-Fetch-Site
// header for each of sites.
func phoneGet(path string, sites ...string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "https://a.example"+path, nil)
	for _, site := range sites {
		r.Header.Add("Sec-Fetch-Site", site)
	}
	return r.WithContext(context.WithValue(r.Context(), pkghttp.RequestIDKey, phoneRequestID))
}

// phoneReturn is WorkOS sending the sheet back with query.
func phoneReturn(query string) *http.Request {
	return phoneGet("/auth/app/callback?"+query, "cross-site")
}

// phoneStart opens the sign-in sheet with challenge.
func (this *sessionBed) phoneStart(t *testing.T, challenge string) *httptest.ResponseRecorder {
	t.Helper()
	return this.sendStart(t, phoneGet("/auth/app/start?challenge="+url.QueryEscape(challenge), "none"))
}

// sendStart sends r, a request to the phone's start. When it starts a flow, the
// flow's secrets join the leak check and a scripted WorkOS takes its verifier.
func (this *sessionBed) sendStart(t *testing.T, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := this.send(t, r)
	if rec.Code != http.StatusFound {
		return rec
	}
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	state, challenge := location.Query().Get("state"), location.Query().Get("code_challenge")
	s, reason := this.svc.openState(state)
	if reason != "" {
		t.Fatalf("the start's state does not open: %s", reason)
	}
	// http.Redirect repeats the Location as a link in the 302's body
	this.secret(state, "Location", r.URL.Path)
	this.secret(challenge, "Location", r.URL.Path)
	this.secret(base64.RawURLEncoding.EncodeToString(s.verifier[:]), "")
	this.secret(s.challenge, "")
	if this.scripted != nil {
		this.scripted.allowChallenge(challenge)
	}
	return rec
}

// startPhone opens the sheet of an app that holds verifier and signs in at
// WorkOS there.
func (this *sessionBed) startPhone(t *testing.T, verifier string) phoneFlow {
	t.Helper()
	this.secret(verifier, "")
	rec := this.phoneStart(t, challengeFor(verifier))
	if rec.Code != http.StatusFound {
		t.Fatalf("the start answered %d to %q, want 302", rec.Code, rec.Header().Get("Location"))
	}
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	flow := phoneFlow{state: location.Query().Get("state"), code: testCode, verifier: verifier}
	if this.scripted == nil {
		flow.code = this.authorize(t, location.String())
	}
	this.secret(flow.code, "")
	return flow
}

// finishPhone returns flow to the callback as WorkOS sent it back.
func (this *sessionBed) finishPhone(t *testing.T, flow phoneFlow) *httptest.ResponseRecorder {
	t.Helper()
	return this.finishPhoneAt(t, this.h, flow)
}

// finishPhoneAt is finishPhone at h. A handoff code in the answer joins the leak
// check.
func (this *sessionBed) finishPhoneAt(t *testing.T, h http.Handler, flow phoneFlow) *httptest.ResponseRecorder {
	t.Helper()
	rec := this.sendTo(t, h, phoneReturn(returnQuery(flow.state, flow.code)))
	if _, code, ok := strings.Cut(rec.Header().Get("Location"), "?code="); ok {
		this.secret(code, "Location")
		if id, ok := this.svc.checkedID(kindHandoff, code); ok {
			hash := sha256.Sum256(id)
			this.secret(base64.RawURLEncoding.EncodeToString(id), "Location")
			this.secret(string(id))
			this.secret(hex.EncodeToString(hash[:]))
		}
	}
	return rec
}

// handoffCode fails unless rec is the callback's 303 to the phone with a code,
// which it returns.
func (this *sessionBed) handoffCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	code, ok := strings.CutPrefix(rec.Header().Get("Location"), testReturn+"?code=")
	if !ok || len(code) != 64 {
		t.Fatalf("Location = %q, want %s?code=<64 characters>", rec.Header().Get("Location"), testReturn)
	}
	wantAnswer(t, rec, testReturn+"?code="+code)
	wantNoSetCookie(t, rec)
	if _, ok := this.svc.checkedID("handoff", code); !ok {
		t.Fatal("the code's check bytes are not a handoff's")
	}
	return code
}

// wantPhoneFailure fails unless rec is the 303 to the phone with reason and
// nothing was stored.
func wantPhoneFailure(t *testing.T, bed *sessionBed, rec *httptest.ResponseRecorder, reason string) {
	t.Helper()
	wantAnswer(t, rec, testReturn+"?error="+reason)
	wantNoSetCookie(t, rec)
	if n := len(handoffRows(t, bed.db)); n != 0 {
		t.Fatalf("%d handoffs stored, want none", n)
	}
	if n := len(allRows(t, bed.db)); n != 0 {
		t.Fatalf("%d sessions stored, want none", n)
	}
}
