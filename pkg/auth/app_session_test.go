package auth

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	"github.com/aghchan/simplegoapp/pkg/postgres"
	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

// phoneSignOut is a POST to path by token's phone.
func phoneSignOut(t *testing.T, path, token string) *http.Request {
	req := post(t, path)
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}

func wantPhoneSignedOut(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("got %d %q, want 204 and no body", rec.Code, rec.Body)
	}
	wantNoSetCookie(t, rec)
}

// wantHandoffs fails unless subjects, in any order, are those of the handoffs.
func wantHandoffs(t *testing.T, db postgres.Service, subjects ...string) {
	t.Helper()
	var got []string
	for _, row := range handoffRows(t, db) {
		got = append(got, row.Subject)
	}
	slices.Sort(got)
	slices.Sort(subjects)
	if !slices.Equal(got, subjects) {
		t.Fatalf("handoffs of %q, want %q", got, subjects)
	}
}

// failDelete is a hook that fails every delete of model's rows.
func failDelete(model interface{}) func(postgrestest.Call) error {
	return func(call postgrestest.Call) error {
		if call.Method == "Delete" && reflect.TypeOf(call.Model) == reflect.TypeOf(model) {
			return errors.New("hooked failure")
		}
		return nil
	}
}

func TestN8EnableAppSignIn(t *testing.T) {
	config := webConfig(authtest.NewIssuer(t), "")
	config["auth_app_redirect_uri"] = testReturn
	noPostgres := NewService(config, &recordingLogger{}, nil)
	noAddress, _, _, _ := newSessionService(t, "")
	config = authtest.NewIssuer(t).Config(testResource)
	config["auth_app_redirect_uri"] = testReturn
	webOff := NewService(config, &recordingLogger{}, noAddress.db)

	for want, svc := range map[string]Service{
		"auth: sessions need postgres":                              noPostgres,
		"app.AppSignIn requires auth_client_id: web sign-in is off": webOff,
		"app.AppSignIn requires auth_app_redirect_uri":              noAddress,
	} {
		t.Run(want, func(t *testing.T) {
			if got := panicMessage(t, func() { svc.EnableAppSignIn() }); got != want {
				t.Fatalf("panic = %v, want %q", got, want)
			}
		})
	}
}

func TestN7Caller(t *testing.T) {
	for name, opts := range map[string]bedOptions{
		"both kinds":  {phone: true},
		"phone alone": {phone: true, noWeb: true},
	} {
		t.Run(name, func(t *testing.T) {
			bed := newBed(t, opts)
			token := bed.phoneSession(t, testSubject, testEmail)
			if len(token) != 69 {
				t.Fatalf("the token is %d characters, want 69", len(token))
			}

			crossSite := withToken("/guarded", token)
			crossSite.Header.Set("Sec-Fetch-Site", "cross-site")
			for name, req := range map[string]*http.Request{
				"no Sec-Fetch-Site": withToken("/guarded", token),
				"cross-site":        crossSite,
			} {
				t.Run(name, func(t *testing.T) {
					rec := bed.send(t, req)
					wantOK(t, rec, testSubject)
					wantNoSetCookie(t, rec)
				})
			}

			t.Run("/auth/session", func(t *testing.T) {
				rec := bed.send(t, withToken("/auth/session", token))
				wantOK(t, rec, `{"subject":"user_01SESSION","email":"session@example.test"}`)
				wantNoSetCookie(t, rec)
			})
		})
	}
}

func TestN7Expiry(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})
	wantEnded := func(t *testing.T, token, subject string) {
		t.Helper()
		rec := bed.send(t, withToken("/guarded", token))
		wantInvalid(t, rec)
		wantNoSetCookie(t, rec)
		wantRows(t, bed, subject, 0)
	}

	t.Run("touched daily", func(t *testing.T) {
		const subject = "user_01DAILY"
		token := bed.phoneSession(t, subject, testEmail)
		for i := 0; i < 29; i++ {
			bed.clock.Advance(day)
			wantOK(t, bed.send(t, withToken("/guarded", token)), subject)
		}
		bed.clock.Advance(day - time.Second)
		wantOK(t, bed.send(t, withToken("/guarded", token)), subject)
		bed.clock.Advance(time.Second)
		wantEnded(t, token, subject)
	})

	t.Run("untouched", func(t *testing.T) {
		const live, ended = "user_01LIVE", "user_01ENDED"
		liveToken, endedToken := bed.phoneSession(t, live, testEmail), bed.phoneSession(t, ended, testEmail)
		bed.clock.Advance(30*day - time.Second)
		wantOK(t, bed.send(t, withToken("/guarded", liveToken)), live)
		bed.clock.Advance(time.Second)
		wantEnded(t, endedToken, ended)
	})

	t.Run("touched once and left 29 days", func(t *testing.T) {
		const subject = "user_01ONCE"
		token := bed.phoneSession(t, subject, testEmail)
		bed.clock.Advance(time.Hour)
		wantOK(t, bed.send(t, withToken("/guarded", token)), subject)
		bed.clock.Advance(29 * day)
		wantOK(t, bed.send(t, withToken("/guarded", token)), subject)
	})
}

func TestN7Malformed(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})
	token := bed.phoneSession(t, testSubject, testEmail)
	bad := map[string]string{
		"68 characters":  token[:68],
		"70 characters":  token + "A",
		"another prefix": "sgs2_" + token[len(tokenPrefix):],
	}
	for i := len(tokenPrefix); i < len(token); i++ {
		other := "A"
		if token[i] == 'A' {
			other = "B"
		}
		bad[fmt.Sprintf("character %d changed", i+1)] = token[:i] + other + token[i+1:]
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
			for name, value := range bad {
				t.Run(name, func(t *testing.T) {
					bed.db.Reset()
					rec := bed.send(t, withToken("/guarded", value))
					wantInvalid(t, rec)
					wantNoSetCookie(t, rec)
					wantCalls(t, bed.db, "", 0)
				})
			}
		})
	}
	wantOK(t, bed.send(t, withToken("/guarded", token)), testSubject)
}

func TestN7Unavailable(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})
	token := bed.phoneSession(t, testSubject, testEmail)

	t.Run("postgres stopped", func(t *testing.T) {
		bed.db.Before(func(postgrestest.Call) error { return errors.New("hooked failure") })
		defer bed.db.Before(nil)

		rec := bed.send(t, withToken("/guarded", token))
		wantProblem(t, rec, 503, "unavailable", "sign-in check unavailable", "")
		wantNoSetCookie(t, rec)
		wantLines(t, bed.log, "auth: session lookup failed", 1)
	})

	t.Run("every slot held", func(t *testing.T) {
		holdSlots(t, bed.svc, 32)
		bed.db.Reset()

		rec := bed.send(t, withToken("/guarded", token))
		wantProblem(t, rec, 503, "unavailable", "sign-in check busy", "")
		wantNoSetCookie(t, rec)
		wantCalls(t, bed.db, "", 0)
	})

	t.Run("a failing touch", func(t *testing.T) {
		bed.clock.Advance(time.Hour)
		bed.db.Before(failMethod("Update"))
		defer bed.db.Before(nil)

		wantOK(t, bed.send(t, withToken("/guarded", token)), testSubject)
		wantLines(t, bed.log, "auth: session touch failed", 1)
	})
}

// A value of one kind presented as the other is refused by its check bytes, and
// one whose check bytes are right for the kind presented, by its row's kind.
func TestS9OtherKind(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})
	const webSubject, phoneSubject = "user_01WEB", "user_01PHONE"
	cookie := bed.signIn(t, webSubject, testEmail)
	value := bed.phoneSession(t, phoneSubject, testEmail)[len(tokenPrefix):]

	// remade is value's id with check bytes for the kind to
	remade := func(from, value, to string) string {
		id, ok := bed.svc.checkedID(from, value)
		if !ok {
			t.Fatalf("the live %s value does not check", from)
		}
		made := bed.svc.checkedValue(to, id)
		bed.secret(made, "")
		return made
	}

	for _, tt := range []struct {
		name  string
		req   *http.Request
		reads int
		byWeb bool
	}{
		{"a cookie's value as a token", withToken("/guarded", tokenPrefix+cookie), 0, false},
		{"a token's value as a cookie", guarded(value), 0, true},
		{"a web id checked for app", withToken("/guarded", tokenPrefix+remade(kindWeb, cookie, kindApp)), 1, false},
		{"a phone id checked for web", guarded(remade(kindApp, value, kindWeb)), 1, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bed.db.Reset()
			rec := bed.send(t, tt.req)
			wantCalls(t, bed.db, "", tt.reads)
			wantCalls(t, bed.db, "First", tt.reads)
			wantInvalid(t, rec)
			if tt.byWeb {
				wantSessionCleared(t, rec)
			} else {
				wantNoSetCookie(t, rec)
			}
			wantRows(t, bed, webSubject, 1)
			wantRows(t, bed, phoneSubject, 1)
		})
	}
}

func TestN9PhoneOff(t *testing.T) {
	bed := newSessionBed(t)
	token := bed.phoneSession(t, testSubject, testEmail)
	bed.db.Reset()

	rec := bed.send(t, withToken("/guarded", token))
	wantInvalid(t, rec)
	wantNoSetCookie(t, rec)
	wantCalls(t, bed.db, "", 0)
}

func TestN9WebOff(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true, noWeb: true})
	cookie := bed.signIn(t, testSubject, testEmail)
	bed.db.Reset()

	rec := bed.send(t, guarded(cookie))
	wantA2(t, rec)
	wantNoSetCookie(t, rec)
	wantCalls(t, bed.db, "", 0)
}

func TestN10SignOut(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})

	t.Run("ends the caller's session only", func(t *testing.T) {
		const subject = "user_01ONE"
		token, other := bed.phoneSession(t, subject, testEmail), bed.phoneSession(t, subject, testEmail)
		cookie := bed.signIn(t, subject, testEmail)

		wantPhoneSignedOut(t, bed.send(t, phoneSignOut(t, "/auth/signout", token)))
		wantRows(t, bed, subject, 2)
		wantInvalid(t, bed.send(t, withToken("/guarded", token)))
		wantOK(t, bed.send(t, withToken("/guarded", other)), subject)
		wantOK(t, bed.send(t, guarded(cookie)), subject)
	})

	t.Run("everywhere by a token", func(t *testing.T) {
		const subject = "user_01TOKEN"
		token := bed.phoneSession(t, subject, testEmail)

		wantPhoneSignedOut(t, bed.send(t, phoneSignOut(t, "/auth/signout-all", token)))
		wantRows(t, bed, subject, 0)
		wantInvalid(t, bed.send(t, withToken("/guarded", token)))
	})

	t.Run("everywhere by a cookie", func(t *testing.T) {
		const subject = "user_01COOKIE"
		token := bed.phoneSession(t, subject, testEmail)
		cookie := bed.signIn(t, subject, testEmail)

		wantSignedOut(t, bed.send(t, sameOrigin(post(t, "/auth/signout-all"), cookie)))
		wantRows(t, bed, subject, 0)
		wantInvalid(t, bed.send(t, withToken("/guarded", token)))
	})
}

func TestS12BothKinds(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})
	const other = "user_01OTHER"
	otherToken := bed.phoneSession(t, other, testEmail)
	bed.insertHandoff(t, other, bed.clock.Now().Add(time.Minute))

	for _, by := range []string{kindWeb, kindApp} {
		t.Run("by "+by, func(t *testing.T) {
			var cookie, token string
			for i := 0; i < 2; i++ {
				cookie = bed.signIn(t, testSubject, testEmail)
				token = bed.phoneSession(t, testSubject, testEmail)
				bed.insertHandoff(t, testSubject, bed.clock.Now().Add(time.Minute))
			}
			wantRows(t, bed, testSubject, 4)
			wantHandoffs(t, bed.db, other, testSubject, testSubject)

			// one slot is left: the sign-out holds it over both deletes
			holdSlots(t, bed.svc, 31)
			var deleted []string
			bed.db.Before(func(call postgrestest.Call) error {
				if call.Method != "Delete" {
					return nil
				}
				deleted = append(deleted, fmt.Sprintf("%T", call.Model))
				if release, ok := bed.svc.slots.take(); ok {
					release()
					t.Errorf("the delete of %T ran without a slot", call.Model)
				}
				return nil
			})
			defer bed.db.Before(nil)

			if by == kindWeb {
				wantSignedOut(t, bed.send(t, sameOrigin(post(t, "/auth/signout-all"), cookie)))
			} else {
				wantPhoneSignedOut(t, bed.send(t, phoneSignOut(t, "/auth/signout-all", token)))
			}
			if want := []string{"*auth.Handoff", "*auth.Session"}; !slices.Equal(deleted, want) {
				t.Fatalf("deletes of %q, want %q", deleted, want)
			}
			wantRows(t, bed, testSubject, 0)
			wantRows(t, bed, other, 1)
			wantHandoffs(t, bed.db, other)
			wantOK(t, bed.send(t, withToken("/guarded", otherToken)), other)
		})
	}
}

func TestN10Failures(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})

	// startedAll is a subject's two sessions and two handoffs, and the request
	// that signs it out everywhere by a session of kind
	startedAll := func(t *testing.T, subject, kind string) (signOutAll func() *http.Request) {
		t.Helper()
		cookie := bed.signIn(t, subject, testEmail)
		token := bed.phoneSession(t, subject, testEmail)
		for i := 0; i < 2; i++ {
			bed.insertHandoff(t, subject, bed.clock.Now().Add(time.Minute))
		}
		return func() *http.Request {
			if kind == kindWeb {
				return sameOrigin(post(t, "/auth/signout-all"), cookie)
			}
			return phoneSignOut(t, "/auth/signout-all", token)
		}
	}
	wantDone := func(t *testing.T, rec *httptest.ResponseRecorder, kind string) {
		t.Helper()
		if kind == kindWeb {
			wantSignedOut(t, rec)
			return
		}
		wantPhoneSignedOut(t, rec)
	}

	for _, kind := range []string{kindWeb, kindApp} {
		for _, tt := range []struct {
			name     string
			model    interface{}
			deletes  int
			handoffs []string // of the subject, after the failure
		}{
			{"the handoff delete", &Handoff{}, 1, []string{testSubject, testSubject}},
			{"the session delete", &Session{}, 2, nil},
		} {
			t.Run(tt.name+" by "+kind, func(t *testing.T) {
				signOutAll := startedAll(t, testSubject, kind)
				bed.db.Reset()
				bed.db.Before(failDelete(tt.model))
				defer bed.db.Before(nil)

				rec := bed.send(t, signOutAll())
				wantProblem(t, rec, 503, "unavailable", "sign-out unavailable", "")
				wantNoSetCookie(t, rec)
				wantCalls(t, bed.db, "Delete", tt.deletes)
				wantRows(t, bed, testSubject, 2)
				wantHandoffs(t, bed.db, tt.handoffs...)

				bed.db.Before(nil)
				wantDone(t, bed.send(t, signOutAll()), kind)
				wantRows(t, bed, testSubject, 0)
				wantHandoffs(t, bed.db)
			})
		}
	}
}
