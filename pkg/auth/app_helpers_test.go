package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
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
		this.keepCode(code)
	}
	return rec
}

// keepCode adds what identifies code's handoff to the leak check.
func (this *sessionBed) keepCode(code string) {
	this.secret(code, "Location")
	if id, ok := this.svc.checkedID(kindHandoff, code); ok {
		hash := sha256.Sum256(id)
		this.secret(base64.RawURLEncoding.EncodeToString(id), "Location")
		this.secret(string(id))
		this.secret(hex.EncodeToString(hash[:]))
	}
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

// storeHandoff stores a handoff of subject, bound to verifier, without a
// callback and so without its sweep, and returns its code.
func (this *sessionBed) storeHandoff(t *testing.T, subject, verifier string) (code string) {
	t.Helper()
	code, err := this.svc.storeHandoff(account{subject: subject, email: testEmail}, challengeFor(verifier))
	if err != nil {
		t.Fatal(err)
	}
	this.keepCode(code)
	this.secret(verifier, "")
	this.person(subject)
	this.person(testEmail)
	return code
}

// redemption is the JSON body that redeems code with verifier.
func redemption(code, verifier string) string {
	return `{"code":"` + code + `","verifier":"` + verifier + `"}`
}

// tokenRequest is a phone's request to the token route, with a Content-Type
// header for each of types.
func tokenRequest(body io.Reader, types ...string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "https://a.example/auth/app/token", body)
	for _, value := range types {
		r.Header.Add("Content-Type", value)
	}
	return r.WithContext(context.WithValue(r.Context(), pkghttp.RequestIDKey, phoneRequestID))
}

// redeem trades code and verifier at the token route.
func (this *sessionBed) redeem(t *testing.T, code, verifier string) *httptest.ResponseRecorder {
	t.Helper()
	return this.sendToken(t, tokenRequest(strings.NewReader(redemption(code, verifier)), "application/json"))
}

// sendToken sends r, a request to the token route. A token in the answer joins
// the leak check. It may run on a goroutine of the test's own.
func (this *sessionBed) sendToken(t *testing.T, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := this.send(t, r)
	if value, ok := strings.CutPrefix(answeredToken(rec), tokenPrefix); ok {
		this.secret(value, "/auth/app/token")
		if id, ok := this.svc.checkedID(kindApp, value); ok {
			hash := sha256.Sum256(id)
			this.leak.session(id, Session{IDHash: hash[:], Kind: kindApp})
		}
	}
	return rec
}

// answeredToken is the token in rec, or "".
func answeredToken(rec *httptest.ResponseRecorder) string {
	var body struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		return ""
	}
	return body.Token
}

// wantToken fails unless rec is a 200 with a token, which it returns.
func wantToken(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	token := answeredToken(rec)
	if rec.Code != http.StatusOK || len(token) != 69 || !strings.HasPrefix(token, "sgs1_") {
		t.Fatalf("got %d with a token of %d characters, want 200 and 69 that start sgs1_", rec.Code, len(token))
	}
	wantNoSetCookie(t, rec)
	return token
}

// signInPhone signs the fake's user in on a phone, from the sheet to the
// redemption, and returns the token.
func (this *sessionBed) signInPhone(t *testing.T) (token string) {
	t.Helper()
	code := this.handoffCode(t, this.finishPhone(t, this.startPhone(t, testVerifier)))
	return wantToken(t, this.redeem(t, code, testVerifier))
}

// failingCommit is a Service whose transactions roll back after their function
// succeeded, as a failed commit leaves them.
type failingCommit struct{ postgres.Service }

func (this failingCommit) Transaction(fn func(tx postgres.Service) error) error {
	return this.Service.Transaction(func(tx postgres.Service) error {
		if err := fn(tx); err != nil {
			return err
		}
		return errors.New("hooked failure")
	})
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
