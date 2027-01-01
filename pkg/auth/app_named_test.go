package auth

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

const (
	anaSubject = "user_01ANA"
	anaEmail   = "Ana.Named@example.test"
)

func TestNP9MadeUp(t *testing.T) {
	bed := newBed(t, bedOptions{allowed: testAllowed, phone: true})
	random := make([]byte, 48)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	codes := map[string]string{
		"a random value":          base64.RawURLEncoding.EncodeToString(random),
		"a phone session's value": strings.TrimPrefix(bed.phoneSession(t, testSubject, testEmail), tokenPrefix),
		"a web session's value":   bed.signIn(t, testSubject, testEmail),
	}
	handoff := bed.storeHandoff(t, testSubject, testVerifier)
	id, ok := bed.svc.checkedID(kindApp, codes["a phone session's value"])
	if !ok {
		t.Fatal("the phone session's value does not open")
	}
	tokens := map[string]string{
		"a random value": codes["a random value"],
		"a code":         handoff,
		"an id alone":    base64.RawURLEncoding.EncodeToString(id),
	}

	for name, setUp := range map[string]func(t *testing.T){
		"as it is":        func(*testing.T) {},
		"every slot held": func(t *testing.T) { holdSlots(t, bed.svc, 32) },
		"postgres stopped": func(t *testing.T) {
			bed.db.Before(func(postgrestest.Call) error { return errors.New("hooked failure") })
			t.Cleanup(func() { bed.db.Before(nil) })
		},
	} {
		t.Run(name, func(t *testing.T) {
			setUp(t)
			lines := len(bed.log.Entries())
			for name, code := range codes {
				t.Run(name+" as a code", func(t *testing.T) {
					bed.db.Reset()
					rec := bed.redeem(t, code, testVerifier)
					wantCalls(t, bed.db, "", 0)
					wantRefusedCode(t, rec)
				})
			}
			for name, value := range tokens {
				t.Run(name+" as a token", func(t *testing.T) {
					bed.db.Reset()
					rec := bed.send(t, withToken("/guarded", tokenPrefix+value))
					wantCalls(t, bed.db, "", 0)
					wantInvalid(t, rec)
					wantNoSetCookie(t, rec)
				})
			}
			if got := bed.log.Entries()[lines:]; len(got) != 0 {
				t.Fatalf("log lines = %q, want none", got)
			}
		})
	}
	wantToken(t, bed.redeem(t, handoff, testVerifier))
}

func TestNP9KeyChange(t *testing.T) {
	// signedIn is a bed with allowed as its list, a token of Ana's and a code of
	// hers she has not redeemed.
	signedIn := func(t *testing.T, allowed string) (bed *sessionBed, token, code string) {
		t.Helper()
		bed = newBed(t, bedOptions{allowed: allowed, phone: true})
		bed.setUser(anaSubject, anaEmail)
		token = bed.signInPhone(t)
		code = bed.handoffCode(t, bed.finishPhone(t, bed.startPhone(t, testVerifier)))
		return bed, token, code
	}
	// wantOut fails unless token and code are refused before any statement.
	wantOut := func(t *testing.T, bed *sessionBed, token, code string) {
		t.Helper()
		bed.db.Reset()
		byToken, byCode := bed.send(t, withToken("/guarded", token)), bed.redeem(t, code, testVerifier)
		wantCalls(t, bed.db, "", 0)
		wantInvalid(t, byToken)
		wantNoSetCookie(t, byToken)
		wantRefusedCode(t, byCode)
		wantStored(t, bed, 1, 1)
	}

	for _, tt := range []struct {
		name, allowed string
		change        func(config map[string]interface{})
	}{
		{"a list where there was none", "", withList(testAllowed)},
		{"one address added", testAllowed, withList(testAllowed + ", lee@example.test")},
		{"another person taken off", testAllowed, withList("ana.named@example.test")},
		{"another secret", testAllowed, func(config map[string]interface{}) {
			config["auth_web_secret"] = strings.Repeat("s", 32)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bed, token, code := signedIn(t, tt.allowed)
			bed.remake(t, tt.change)
			wantOut(t, bed, token, code)
			wantOK(t, bed.send(t, withToken("/guarded", bed.signInPhone(t))), anaSubject)
		})
	}

	t.Run("the same people in another order and case", func(t *testing.T) {
		bed, token, code := signedIn(t, testAllowed)
		bed.remake(t, withList("KIM@example.test,ana.named@example.test"))
		wantOK(t, bed.send(t, withToken("/guarded", token)), anaSubject)
		wantToken(t, bed.redeem(t, code, testVerifier))
	})

	t.Run("Ana taken off, and put back", func(t *testing.T) {
		bed, token, code := signedIn(t, testAllowed)
		bed.remake(t, withList("kim@example.test"))
		wantOut(t, bed, token, code)

		rec := bed.finishPhone(t, bed.startPhone(t, testVerifier))
		wantAnswer(t, rec, testReturn+"?error=not_allowed")
		wantNoSetCookie(t, rec)
		wantStored(t, bed, 1, 1)

		// refusing deleted nothing, so only her own sign-out ends the session
		bed.remake(t)
		wantOK(t, bed.send(t, withToken("/guarded", token)), anaSubject)
		wantPhoneSignedOut(t, bed.send(t, phoneSignOut(t, "/auth/signout-all", token)))
		wantStored(t, bed, 0, 0)
		wantInvalid(t, bed.send(t, withToken("/guarded", token)))
	})
}
