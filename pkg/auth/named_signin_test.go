package auth

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

const notAllowedPath = "/signin?error=not_allowed&return=%2Ftrips"

// answerUser is the exchange answer's user, user_01TEST with fields.
func answerUser(t *testing.T, fields map[string]any) string {
	t.Helper()
	user := map[string]any{"id": "user_01TEST"}
	for name, value := range fields {
		user[name] = value
	}
	raw, err := json.Marshal(user)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestNP2Named(t *testing.T) {
	for _, tt := range []struct{ name, allowed, email string }{
		{"as listed", testAllowed, "ana.named@example.test"},
		{"in other case", testAllowed, "ANA.Named@Example.Test"},
		{"320 bytes", longAddress(320), longAddress(320)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bed := newNamedBed(t, tt.allowed)
			bed.setUser("user_01NAMED", tt.email)

			rec := bed.signInThrough(t, "/trips")
			wantAnswer(t, rec, "/trips")
			value := sessionValue(rec)
			if value == "" {
				t.Fatal("no session cookie")
			}

			rec = bed.send(t, sameOrigin(request("/auth/session"), value))
			wantOK(t, rec, `{"subject":"user_01NAMED","email":"`+tt.email+`"}`)
			wantRefusals(t, bed.log, "", 0)
		})
	}
}

func TestNP2Refused(t *testing.T) {
	for _, tt := range claimCases() {
		if tt.reason == "" {
			continue
		}
		t.Run(tt.name, func(t *testing.T) {
			bed := newScriptedNamedBed(t, testAllowed, answerUser(t, tt.claims))
			if email, ok := tt.claims["email"].(string); ok {
				bed.secret(email, "/auth/session")
			}
			flow := bed.startFlow(t, "/trips")

			bed.db.Reset()
			rec := bed.finish(t, flow)
			wantCalls(t, bed.db, "", 0)
			wantNoSession(t, bed, rec, notAllowedPath)
			if value := sessionValue(rec); value != "" {
				t.Errorf("session cookie %q, want none", value)
			}
			if got := bed.exchanged(); got != 1 {
				t.Errorf("%d exchanges, want 1", got)
			}
			wantRefusals(t, bed.log, tt.reason, 1)
			wantLines(t, bed.log, noUsableEmail, 0)
			bed.result.wantCalls(t)
		})
	}
}

// An answer with no user is WorkOS's failure, not a person refused.
func TestNP2NoUser(t *testing.T) {
	bed := newScriptedNamedBed(t, testAllowed, `{"email":"other@example.test","email_verified":true}`)
	bed.secret("other@example.test", "/auth/session")

	wantNoSession(t, bed, bed.signInThrough(t, "/trips"), "/signin?error=unavailable&return=%2Ftrips")
	wantRefusals(t, bed.log, "", 0)
}

func TestNP3Page(t *testing.T) {
	for _, tt := range []struct {
		name, email, reason, location string
		want                          resultCall
	}{
		{"unnamed", "other@example.test", "not on the list", "/failed", failed(FailNotAllowed, testData)},
		{"named", "ana.named@example.test", "", "/signed-in", signedIn(testData)},
	} {
		user := answerUser(t, map[string]any{"email": tt.email, "email_verified": true})
		refusals := 0
		if tt.reason != "" {
			refusals = 1
		}

		t.Run(tt.name+"/web sessions on", func(t *testing.T) {
			bed := newScriptedNamedBed(t, testAllowed, user)
			bed.secret(tt.email, "/auth/session")
			flow := bed.startPageFlow(t, testData)

			bed.db.Reset()
			rec := bed.finish(t, flow)
			if tt.reason != "" {
				wantCalls(t, bed.db, "", 0)
				wantNoSession(t, bed, rec, tt.location)
			}
			wantAnswer(t, rec, tt.location)
			bed.result.wantOnly(t, tt.want)
			wantRefusals(t, bed.log, tt.reason, refusals)
		})

		t.Run(tt.name+"/web sessions off", func(t *testing.T) {
			fake := newFakeWorkOS(t)
			fake.configure(func(f *fakeWorkOS) { f.body = []byte(`{"user":` + user + `}`) })
			s, log, _, db := newSessionServiceFor(t, authtest.NewIssuer(t), fake.url(), withList(testAllowed))
			log.leak.secret(tt.email)
			result := newResultRecorder()
			h := s.WebCallback(result, 10*time.Second)
			b := newBrowser(fake)
			state := b.begin(t, s, testData)

			db.Reset()
			rec := b.back(h, returnQuery(state, testCode))
			wantCalls(t, db, "", 0)
			wantAnswer(t, rec, tt.location)
			wantCleared(t, rec)
			result.wantOnly(t, tt.want)
			wantRefusals(t, log, tt.reason, refusals)
			if strings.Contains(rec.Body.String(), tt.email) {
				t.Errorf("the body holds the address: %s", rec.Body)
			}
		})
	}
}

func TestNP5NoListSignIn(t *testing.T) {
	for name, verified := range map[string]string{
		"true":     `,"email_verified":true`,
		"false":    `,"email_verified":false`,
		"absent":   "",
		"a string": `,"email_verified":"true"`,
		"a number": `,"email_verified":1`,
	} {
		t.Run(name, func(t *testing.T) {
			bed := newScriptedNamedBed(t, "", `{"id":"user_01TEST","email":"other@example.test"`+verified+`}`)
			bed.secret("other@example.test", "/auth/session")

			rec := bed.signInThrough(t, "/trips")
			wantAnswer(t, rec, "/trips")
			if sessionValue(rec) == "" {
				t.Error("no session cookie")
			}
			wantRefusals(t, bed.log, "", 0)
		})
	}
}
