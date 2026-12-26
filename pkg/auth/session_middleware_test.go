package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

const (
	testSubject = "user_01SESSION"
	testEmail   = "session@example.test"

	clearedSessionCookie = "__Host-session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Strict"

	day = 24 * time.Hour
)

// guarded is the app's own request to /guarded with cookie.
func guarded(cookie string) *http.Request { return sameOrigin(request("/guarded"), cookie) }

func wantSessionCleared(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := rec.Header().Values("Set-Cookie"); len(got) != 1 || got[0] != clearedSessionCookie {
		t.Fatalf("Set-Cookie = %q, want %q", got, clearedSessionCookie)
	}
}

func wantCalls(t *testing.T, db *postgrestest.Hooked, method string, want int) {
	t.Helper()
	if got := db.Calls(method); got != want {
		t.Fatalf("%d calls of %q, want %d", got, method, want)
	}
}

func wantLines(t *testing.T, log *recordingLogger, msg string, want int) {
	t.Helper()
	if got := countLines(log, msg); got != want {
		t.Fatalf("%d lines hold %q, want %d", got, msg, want)
	}
}

// failMethod is a hook that fails every call of method.
func failMethod(method string) func(postgrestest.Call) error {
	return func(call postgrestest.Call) error {
		if call.Method == method {
			return errors.New("hooked failure")
		}
		return nil
	}
}

func TestSessionCookie(t *testing.T) {
	s, _, _ := newWebService(t, "")
	rec := httptest.NewRecorder()
	s.setSessionCookie(rec, make([]byte, 32))
	want := "__Host-session=" + webVector + "; Path=/; Max-Age=2592000; HttpOnly; Secure; SameSite=Strict"
	if got := rec.Header().Values("Set-Cookie"); len(got) != 1 || got[0] != want {
		t.Fatalf("Set-Cookie = %q, want %q", got, want)
	}

	rec = httptest.NewRecorder()
	clearSessionCookie(rec)
	wantSessionCleared(t, rec)
}

func TestS5CookieCaller(t *testing.T) {
	bed := newSessionBed(t)
	cookie := bed.signIn(t, testSubject, testEmail)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			rec := bed.send(t, sameOrigin(httptest.NewRequest(method, "/guarded", nil), cookie))
			wantOK(t, rec, testSubject)
			wantNoSetCookie(t, rec)
		})
	}

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, site := range []string{"", "none", "same-site", "cross-site"} {
			t.Run(method+" from "+site, func(t *testing.T) {
				bed.db.Reset()
				req := sameOrigin(httptest.NewRequest(method, "/guarded", nil), cookie)
				req.Header.Del("Sec-Fetch-Site")
				if site != "" {
					req.Header.Set("Sec-Fetch-Site", site)
				}
				rec := bed.send(t, req)
				wantProblem(t, rec, 403, "forbidden", "cross-site request refused", "")
				wantNoSetCookie(t, rec)
				wantCalls(t, bed.db, "", 0)
			})
		}
	}

	id, ok := bed.svc.checkedID(kindWeb, cookie)
	if !ok {
		t.Fatal("the live cookie's value does not check")
	}
	for name, value := range map[string]string{
		"empty":         "",
		"a bare id":     base64.RawURLEncoding.EncodeToString(id),
		"63 characters": cookie[:63],
		"65 characters": cookie + "A",
		"not base64url": cookie[:63] + "!",
	} {
		t.Run(name, func(t *testing.T) {
			bed.db.Reset()
			rec := bed.send(t, guarded(value))
			wantInvalid(t, rec)
			wantSessionCleared(t, rec)
			wantCalls(t, bed.db, "", 0)
		})
	}

	t.Run("two cookies", func(t *testing.T) {
		bed.db.Reset()
		rec := bed.send(t, sameOrigin(guarded(cookie), cookie))
		wantA2(t, rec)
		wantNoSetCookie(t, rec)
		wantCalls(t, bed.db, "", 0)
	})

	t.Run("no cookie", func(t *testing.T) {
		bed.db.Reset()
		rec := bed.send(t, request("/guarded"))
		wantA2(t, rec)
		wantNoSetCookie(t, rec)
		wantCalls(t, bed.db, "", 0)
	})

	t.Run("no such session", func(t *testing.T) {
		bed.db.Reset()
		rec := bed.send(t, guarded(bed.svc.checkedValue(kindWeb, make([]byte, 32))))
		wantCalls(t, bed.db, "First", 1)
		wantInvalid(t, rec)
		wantSessionCleared(t, rec)
	})

	t.Run("a session of another kind", func(t *testing.T) {
		id := sha256.Sum256([]byte("another kind"))
		hash := sha256.Sum256(id[:])
		now := bed.clock.Now()
		row := Session{
			IDHash:     hash[:],
			Subject:    "user_01OTHER",
			Kind:       "other",
			CreatedAt:  now,
			LastSeenAt: now,
			ExpiresAt:  now.Add(day),
		}
		if err := bed.db.Insert(&row); err != nil {
			t.Fatal(err)
		}
		bed.db.Reset()
		rec := bed.send(t, guarded(bed.svc.checkedValue(kindWeb, id[:])))
		wantCalls(t, bed.db, "First", 1)
		wantInvalid(t, rec)
		wantSessionCleared(t, rec)
		if got := len(sessionRows(t, bed.db, "user_01OTHER")); got != 1 {
			t.Fatalf("%d rows, want the other kind's kept", got)
		}
	})
	logLacks(t, bed.log, "failed")
}

func TestS6Expiry(t *testing.T) {
	bed := newSessionBed(t)
	wantEnded := func(t *testing.T, cookie string) {
		t.Helper()
		rec := bed.send(t, guarded(cookie))
		wantInvalid(t, rec)
		wantSessionCleared(t, rec)
	}
	wantRows := func(t *testing.T, subject string, want int) {
		t.Helper()
		if got := len(sessionRows(t, bed.db, subject)); got != want {
			t.Fatalf("%d rows, want %d", got, want)
		}
	}

	t.Run("untouched", func(t *testing.T) {
		cookie := bed.signIn(t, "user_01UNTOUCHED", testEmail)
		bed.clock.Advance(7 * day)
		wantEnded(t, cookie)
		wantRows(t, "user_01UNTOUCHED", 0)
	})

	t.Run("a second before", func(t *testing.T) {
		cookie := bed.signIn(t, "user_01BEFORE", testEmail)
		bed.clock.Advance(7*day - time.Second)
		wantOK(t, bed.send(t, guarded(cookie)), "user_01BEFORE")
	})

	t.Run("touched hourly", func(t *testing.T) {
		cookie := bed.signIn(t, "user_01HOURLY", testEmail)
		for hour := 1; hour < 30*24; hour++ {
			bed.clock.Advance(time.Hour)
			wantOK(t, bed.send(t, guarded(cookie)), "user_01HOURLY")
		}
		bed.clock.Advance(time.Hour - time.Second)
		wantOK(t, bed.send(t, guarded(cookie)), "user_01HOURLY")
		bed.clock.Advance(time.Second)
		wantEnded(t, cookie)
		wantRows(t, "user_01HOURLY", 0)
	})

	t.Run("extended between the read and the delete", func(t *testing.T) {
		cookie := bed.signIn(t, "user_01EXTENDED", testEmail)
		bed.clock.Advance(7 * day)
		bed.db.Before(func(call postgrestest.Call) error {
			if call.Method != "Delete" {
				return nil
			}
			_, err := bed.db.Service.Update(
				&Session{},
				map[string]interface{}{"expires_at": bed.clock.Now().Add(time.Second)},
				"subject = ?",
				"user_01EXTENDED",
			)
			return err
		})
		defer bed.db.Before(nil)
		wantEnded(t, cookie)
		wantRows(t, "user_01EXTENDED", 1)
	})

	logLacks(t, bed.log, "failed", "not deleted")
	t.Run("a failing delete", func(t *testing.T) {
		cookie := bed.signIn(t, "user_01KEPT", testEmail)
		bed.clock.Advance(7 * day)
		bed.db.Before(failMethod("Delete"))
		defer bed.db.Before(nil)
		wantEnded(t, cookie)
		wantRows(t, "user_01KEPT", 1)
		wantLines(t, bed.log, "auth: expired session not deleted", 1)
	})
}

func TestS7Touch(t *testing.T) {
	bed := newSessionBed(t)
	wantTimes := func(t *testing.T, subject string, lastSeen, expires time.Time) {
		t.Helper()
		rows := sessionRows(t, bed.db, subject)
		if len(rows) != 1 {
			t.Fatalf("%d rows, want 1", len(rows))
		}
		if !rows[0].LastSeenAt.Equal(lastSeen) || !rows[0].ExpiresAt.Equal(expires) {
			t.Fatalf("last seen %v, expires %v, want %v, %v", rows[0].LastSeenAt, rows[0].ExpiresAt, lastSeen, expires)
		}
	}

	t.Run("the interval", func(t *testing.T) {
		started := bed.clock.Now()
		cookie := bed.signIn(t, "user_01INTERVAL", testEmail)
		bed.db.Reset()

		bed.clock.Advance(time.Hour - time.Second)
		wantOK(t, bed.send(t, guarded(cookie)), "user_01INTERVAL")
		wantCalls(t, bed.db, "Update", 0)
		wantTimes(t, "user_01INTERVAL", started, started.Add(7*day))

		bed.clock.Advance(time.Second)
		wantOK(t, bed.send(t, guarded(cookie)), "user_01INTERVAL")
		wantCalls(t, bed.db, "Update", 1)
		wantTimes(t, "user_01INTERVAL", bed.clock.Now(), bed.clock.Now().Add(7*day))
	})

	t.Run("the absolute expiry", func(t *testing.T) {
		started := bed.clock.Now()
		cookie := bed.signIn(t, "user_01ABSOLUTE", testEmail)
		for i := 0; i < 29; i++ {
			bed.clock.Advance(day)
			wantOK(t, bed.send(t, guarded(cookie)), "user_01ABSOLUTE")
		}
		wantTimes(t, "user_01ABSOLUTE", bed.clock.Now(), started.Add(30*day))
	})

	t.Run("16 at once", func(t *testing.T) {
		cookie := bed.signIn(t, "user_01BUSY", testEmail)
		bed.clock.Advance(time.Hour)
		bed.db.Reset()

		// each waits at its update until all 16 have read the row, so every
		// one of them has seen the touch due
		var all sync.WaitGroup
		all.Add(16)
		bed.db.Before(func(call postgrestest.Call) error {
			if call.Method == "Update" {
				all.Done()
				all.Wait()
			}
			return nil
		})
		defer bed.db.Before(nil)

		answers := make(chan *httptest.ResponseRecorder, 16)
		for i := 0; i < 16; i++ {
			go func() { answers <- bed.send(t, guarded(cookie)) }()
		}
		for i := 0; i < 16; i++ {
			wantOK(t, receive(t, answers), "user_01BUSY")
		}
		wantCalls(t, bed.db, "Update", 16)
		if got := bed.db.Changed("Update"); got != 1 {
			t.Fatalf("%d row changes, want 1", got)
		}
	})

	logLacks(t, bed.log, "failed")
	t.Run("a failing touch", func(t *testing.T) {
		cookie := bed.signIn(t, "user_01FAILING", testEmail)
		bed.clock.Advance(time.Hour)
		bed.db.Before(failMethod("Update"))
		defer bed.db.Before(nil)
		wantOK(t, bed.send(t, guarded(cookie)), "user_01FAILING")
		wantLines(t, bed.log, "auth: session touch failed", 1)
	})
}

// receive takes one value from ch, and fails after 10 s without one.
func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(10 * time.Second):
		t.Fatal("nothing came in 10 s")
		panic("unreachable")
	}
}

func TestS8Authorization(t *testing.T) {
	bed := newSessionBed(t)
	cookie := bed.signIn(t, testSubject, testEmail)
	token := bed.connectorToken("user_01CONNECTOR")
	bed.db.Reset()

	send := func(t *testing.T, authorization ...string) *httptest.ResponseRecorder {
		t.Helper()
		rec := bed.send(t, sameOrigin(request("/guarded", authorization...), cookie))
		wantNoSetCookie(t, rec)
		wantCalls(t, bed.db, "", 0)
		return rec
	}
	for name, values := range map[string][]string{
		"two headers":       {"Bearer " + token, "Bearer " + token},
		"empty":             {""},
		"space in":          {"Bearer a b"},
		"another scheme":    {"Basic x"},
		"one byte too long": {"Bearer " + strings.Repeat("a", 8193)},
	} {
		t.Run(name, func(t *testing.T) { wantA2(t, send(t, values...)) })
	}
	t.Run("nonsense", func(t *testing.T) { wantInvalid(t, send(t, "Bearer nonsense")) })
	t.Run("connector token", func(t *testing.T) { wantOK(t, send(t, "Bearer "+token), "user_01CONNECTOR") })
}

func TestS9WebIDAsBearer(t *testing.T) {
	bed := newSessionBed(t)
	cookie := bed.signIn(t, testSubject, testEmail)
	bed.db.Reset()

	for _, value := range []string{"sgs1_" + cookie, cookie} {
		rec := bed.send(t, request("/guarded", "Bearer "+value))
		wantInvalid(t, rec)
		wantNoSetCookie(t, rec)
	}
	wantCalls(t, bed.db, "", 0)
}

func TestS10Session(t *testing.T) {
	bed := newSessionBed(t)
	cookie := bed.signIn(t, testSubject, testEmail)
	token := bed.connectorToken("user_01CONNECTOR")

	for name, tt := range map[string]struct {
		req  *http.Request
		body string
	}{
		"cookie":    {sameOrigin(request("/auth/session"), cookie), `{"subject":"user_01SESSION","email":"session@example.test"}`},
		"connector": {request("/auth/session", "Bearer "+token), `{"subject":"user_01CONNECTOR","email":""}`},
	} {
		t.Run(name, func(t *testing.T) {
			rec := bed.send(t, tt.req)
			wantOK(t, rec, tt.body)
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", got)
			}
		})
	}
	t.Run("no caller", func(t *testing.T) { wantA2(t, bed.send(t, request("/auth/session"))) })
}

func TestS17Lookups(t *testing.T) {
	t.Run("every slot held", func(t *testing.T) {
		bed := newSessionBed(t)
		cookie := bed.signIn(t, testSubject, testEmail)
		bed.db.Reset()

		// the first lookup waits for one gate, the next 31 for the other
		first, others := make(chan struct{}), make(chan struct{})
		openFirst, openOthers := sync.OnceFunc(func() { close(first) }), sync.OnceFunc(func() { close(others) })
		t.Cleanup(openFirst)
		t.Cleanup(openOthers)
		var lookups atomic.Int32
		bed.db.Before(func(call postgrestest.Call) error {
			if call.Method != "First" {
				return nil
			}
			switch n := lookups.Add(1); {
			case n == 1:
				<-first
			case n <= 32:
				<-others
			}
			return nil
		})
		waitLookups := func(want int) {
			t.Helper()
			for deadline := time.Now().Add(10 * time.Second); bed.db.Calls("First") < want; {
				if time.Now().After(deadline) {
					t.Fatalf("%d lookups in 10 s, want %d", bed.db.Calls("First"), want)
				}
				time.Sleep(time.Millisecond)
			}
		}

		const budget = 200 * time.Millisecond
		handshake := make(chan *httptest.ResponseRecorder, 1)
		started := time.Now()
		go func() {
			req := guarded(cookie)
			req.Header.Set("Upgrade", "websocket")
			handshake <- bed.sendTo(t, pkghttp.TimeoutMW(budget)(bed.h), req)
		}()
		waitLookups(1)
		answers := make(chan *httptest.ResponseRecorder, 31)
		for i := 0; i < 31; i++ {
			go func() { answers <- bed.send(t, guarded(cookie)) }()
		}
		waitLookups(32)

		rec := bed.send(t, guarded(cookie))
		wantProblem(t, rec, 503, "unavailable", "sign-in check busy", "")
		wantNoSetCookie(t, rec)
		wantCalls(t, bed.db, "First", 32)
		wantLines(t, bed.log, "auth: session limit full", 1)

		token := bed.connectorToken("user_01CONNECTOR")
		wantOK(t, bed.send(t, request("/guarded", "Bearer "+token)), "user_01CONNECTOR")

		time.Sleep(time.Until(started.Add(2 * budget)))
		select {
		case rec := <-handshake:
			t.Fatalf("the handshake was answered %d while its lookup was held", rec.Code)
		default:
		}

		// the handshake's slot is the one freed: the other 31 are still held
		openFirst()
		wantOK(t, receive(t, handshake), testSubject)
		wantOK(t, bed.send(t, guarded(cookie)), testSubject)
		wantCalls(t, bed.db, "First", 33)

		openOthers()
		for i := 0; i < 31; i++ {
			wantOK(t, receive(t, answers), testSubject)
		}
		wantFreeSlots(t, bed.svc)
	})

	t.Run("the slot is free when the handler runs", func(t *testing.T) {
		bed := newSessionBed(t)
		cookie := bed.signIn(t, testSubject, testEmail)
		ran := false
		h := bed.svc.SessionMiddleware()(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			ran = true
			wantFreeSlots(t, bed.svc)
		}))
		if bed.sendTo(t, h, guarded(cookie)); !ran {
			t.Fatal("the handler did not run")
		}
	})

	t.Run("postgres failing", func(t *testing.T) {
		bed := newSessionBed(t)
		cookie := bed.signIn(t, testSubject, testEmail)
		token := bed.connectorToken("user_01CONNECTOR")
		bed.db.Reset()
		bed.db.Before(func(postgrestest.Call) error { return errors.New("hooked failure") })

		rec := bed.send(t, guarded(cookie))
		wantProblem(t, rec, 503, "unavailable", "sign-in check unavailable", "")
		wantNoSetCookie(t, rec)
		wantCalls(t, bed.db, "", 1)
		wantLines(t, bed.log, "auth: session lookup failed", 1)
		wantFreeSlots(t, bed.svc)

		wantOK(t, bed.send(t, request("/guarded", "Bearer "+token)), "user_01CONNECTOR")
	})
}

// Each statement of a start and of a lookup runs inside the request's one slot.
func TestS17SlotHeld(t *testing.T) {
	bed := newSessionBed(t)
	var cookie string
	for _, tt := range []struct {
		name string
		run  func(t *testing.T)
		want []string
	}{
		{"a start that sweeps", func(t *testing.T) {
			cookie = bed.signIn(t, testSubject, testEmail)
		}, []string{"Insert", "Delete", "Delete"}},
		{"a lookup that touches", func(t *testing.T) {
			bed.clock.Advance(touchInterval)
			wantOK(t, bed.send(t, guarded(cookie)), testSubject)
		}, []string{"First", "Update"}},
		{"a lookup of an expired session", func(t *testing.T) {
			bed.clock.Advance(webIdle)
			wantInvalid(t, bed.send(t, guarded(cookie)))
		}, []string{"First", "Delete"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for i := 0; i < 31; i++ {
				release, ok := bed.svc.slots.take()
				if !ok {
					t.Fatalf("%d slots free, want 32", i)
				}
				defer release()
			}
			var calls []string
			bed.db.Before(func(call postgrestest.Call) error {
				calls = append(calls, call.Method)
				if release, ok := bed.svc.slots.take(); ok {
					release()
					t.Errorf("call %d, %s, ran without a slot", len(calls), call.Method)
				}
				return nil
			})
			defer bed.db.Before(nil)

			tt.run(t)
			if !slices.Equal(calls, tt.want) {
				t.Fatalf("calls = %q, want %q", calls, tt.want)
			}
		})
	}
}

func TestS19EnableWithoutPostgres(t *testing.T) {
	s := NewService(webConfig(authtest.NewIssuer(t), ""), &recordingLogger{}, nil)
	const want = "auth: sessions need postgres"
	if got := panicMessage(t, func() { s.EnableWebSessions() }); got != want {
		t.Fatalf("panic = %v, want %q", got, want)
	}
}

func TestSessionMiddlewarePublic(t *testing.T) {
	bed := newSessionBed(t)
	cookie := bed.signIn(t, testSubject, testEmail)
	bed.db.Reset()

	for _, path := range []string{
		"/health",
		"/.well-known/oauth-protected-resource",
		"/.well-known/oauth-protected-resource/mcp",
	} {
		t.Run(path, func(t *testing.T) {
			rec := bed.serve(bed.h, sameOrigin(request(path), cookie))
			wantOK(t, rec, "none")
			if got, ok := rec.Header()["Cache-Control"]; ok {
				t.Fatalf("Cache-Control = %q, want none", got)
			}
			wantNoSetCookie(t, rec)
			wantCalls(t, bed.db, "", 0)
		})
	}
}

// Without EnableWebSessions the cookie is never read.
func TestSessionMiddlewareWebSessionsOff(t *testing.T) {
	s, _, _, db := newSessionService(t, "")
	id, _ := start(t, s, testSubject)
	db.Reset()

	rec := httptest.NewRecorder()
	s.SessionMiddleware()(http.NotFoundHandler()).ServeHTTP(rec, guarded(s.checkedValue(kindWeb, id)))
	wantA2(t, rec)
	wantNoSetCookie(t, rec)
	wantCalls(t, db, "", 0)
}

func TestLeakCheckCatches(t *testing.T) {
	check := &leakCheck{}
	check.secret("MARKER-cookie", "Set-Cookie")
	check.secret("MARKER-subject", "/guarded")
	check.secret("MARKER-hash", "")
	check.secret("", "")

	seen := func(header, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		if name, value, ok := strings.Cut(header, ": "); ok {
			rec.Header().Set(name, value)
		}
		_, _ = rec.WriteString(body)
		return rec
	}
	check.add("/guarded", seen("Set-Cookie: a=MARKER-cookie", "MARKER-subject"))
	if got := check.found([]string{"a line with no secret"}); len(got) != 0 {
		t.Fatalf("leaks = %q, want none in the carriers", got)
	}

	if got := check.found([]string{"a line with MARKER-subject"}); len(got) != 1 {
		t.Fatalf("leaks = %q, want the log line", got)
	}
	for _, planted := range []struct{ name, path, header, body string }{
		{"a body of another path", "/other", "", "MARKER-subject"},
		{"a body, carried by a header", "/guarded", "", "MARKER-cookie"},
		{"another header", "/guarded", "Location: /?a=MARKER-cookie", ""},
		{"a body, carried nowhere", "/guarded", "", "MARKER-hash"},
	} {
		t.Run(planted.name, func(t *testing.T) {
			kept := len(check.answers)
			defer func() { check.answers = check.answers[:kept] }()
			check.add(planted.path, seen(planted.header, planted.body))
			if got := check.found(nil); len(got) != 1 {
				t.Fatalf("leaks = %q, want 1", got)
			}
		})
	}
}
