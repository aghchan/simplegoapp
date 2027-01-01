package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

const (
	noUsableEmail     = "auth: sign-in answer has no usable email"
	sessionNotStarted = "auth: session not started"
)

// wantNoSession fails unless rec is the callback's 303 to location that clears
// the flow cookie and sets no other, and no session was stored.
func wantNoSession(t *testing.T, bed *sessionBed, rec *httptest.ResponseRecorder, location string) {
	t.Helper()
	wantAnswer(t, rec, location)
	wantCleared(t, rec)
	if rows := allRows(t, bed.db); len(rows) != 0 {
		t.Fatalf("%d sessions stored, want none", len(rows))
	}
}

// flowVersionOf is the version byte sealed in a flow cookie's value.
func flowVersionOf(t *testing.T, s *service, value string) byte {
	t.Helper()
	sealed, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := aeadOf(s.webKey).Open(nil, sealed[:nonceSize], sealed[nonceSize:], []byte(flowCookieName))
	if err != nil {
		t.Fatal(err)
	}
	return plain[0]
}

func TestS1Start(t *testing.T) {
	bed := newSessionBed(t)

	t.Run("goes to WorkOS", func(t *testing.T) {
		rec := bed.click(t, "return=/trips/1")
		if rec.Code != http.StatusFound || rec.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Fatalf("got %d with Referrer-Policy %q, want 302 and no-referrer", rec.Code, rec.Header().Get("Referrer-Policy"))
		}
		base, rawQuery, _ := strings.Cut(rec.Header().Get("Location"), "?")
		if want := bed.workosSrv.URL + "/user_management/authorize"; base != want {
			t.Fatalf("Location = %q, want %q", base, want)
		}
		query, err := url.ParseQuery(rawQuery)
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]string{
			"provider":              "GoogleOAuth",
			"redirect_uri":          "https://a.example/auth/web/callback",
			"code_challenge_method": "S256",
		} {
			if got := query[name]; !slices.Equal(got, []string{want}) {
				t.Fatalf("query %s = %q, want %q", name, got, want)
			}
		}
		for _, name := range []string{"code_challenge", "state"} {
			if got := query.Get(name); len(got) != 43 {
				t.Fatalf("query %s = %q, want 43 characters", name, got)
			}
		}

		value := flowCookie(t, rec).Value
		if got := flowVersionOf(t, bed.svc, value); got != 2 {
			t.Fatalf("version byte = %d, want 2", got)
		}
		if f, reason := bed.svc.openFlow(value); reason != "" || !f.web || f.data != "/trips/1" {
			t.Fatalf("opened web %v, data %q, reason %q", f.web, f.data, reason)
		}
	})

	t.Run("a page's flow keeps version 1", func(t *testing.T) {
		rec := httptest.NewRecorder()
		if err := bed.svc.beginFlow(rec, beginRequest(), testData, false); err != nil {
			t.Fatal(err)
		}
		if got := flowVersionOf(t, bed.svc, flowCookie(t, rec).Value); got != 1 {
			t.Fatalf("version byte = %d, want 1", got)
		}
	})

	longest := "/" + strings.Repeat("a", 511)
	for _, tt := range []struct{ name, query, want string }{
		{"512 bytes", "return=" + longest, longest},
		{"513 bytes", "return=" + longest + "a", "/"},
		{"missing", "", "/"},
		{"empty", "return=", "/"},
		{"repeated", "return=/a&return=/a", "/"},
		{"another host", "return=//evil.example", "/"},
		{"another origin", "return=https://evil.example/", "/"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, reason := bed.svc.openFlow(flowCookie(t, bed.click(t, tt.query)).Value)
			if reason != "" || f.data != tt.want {
				t.Fatalf("data = %q, reason %q, want %q", f.data, reason, tt.want)
			}
		})
	}

	t.Run("a live session is not looked up", func(t *testing.T) {
		cookie := bed.signIn(t, testSubject, testEmail)
		bed.db.Reset()
		r := sameOrigin(httptest.NewRequest(http.MethodGet, "/auth/web/start?return=/", nil), cookie)
		clickHeaders(r)
		if rec := bed.send(t, r); rec.Code != http.StatusFound {
			t.Fatalf("status = %d, want 302", rec.Code)
		}
		wantCalls(t, bed.db, "", 0)
	})
}

func TestS2StartNeedsAClick(t *testing.T) {
	bed := newSessionBed(t)
	for name, wrong := range map[string]string{
		"Sec-Fetch-Site": "cross-site",
		"Sec-Fetch-Mode": "cors",
		"Sec-Fetch-Dest": "empty",
		"Sec-Fetch-User": "?0",
	} {
		for _, value := range []string{"", wrong} {
			if name == "Sec-Fetch-User" && value == "" {
				continue // that request starts a sign-in: TestG5StartsWithoutSecFetchUser
			}
			t.Run(name+"="+value, func(t *testing.T) {
				r := httptest.NewRequest(http.MethodGet, "/auth/web/start?return=/trips/1", nil)
				clickHeaders(r)
				r.Header.Del(name)
				if value != "" {
					r.Header.Set(name, value)
				}
				rec := bed.send(t, r)
				wantAnswer(t, rec, "/signin?error=restart&return=%2Ftrips%2F1")
				wantNoSetCookie(t, rec)
			})
		}
	}
	for _, second := range []string{"?1", "?0"} {
		t.Run("Sec-Fetch-User=?1 and "+second, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/auth/web/start?return=/trips/1", nil)
			clickHeaders(r)
			r.Header.Add("Sec-Fetch-User", second)
			rec := bed.send(t, r)
			wantAnswer(t, rec, "/signin?error=restart&return=%2Ftrips%2F1")
			wantNoSetCookie(t, rec)
		})
	}
	for _, site := range []string{"cross-site", "same-site"} {
		t.Run(site+", no user", func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/auth/web/start?return=/trips/1", nil)
			clickHeaders(r)
			r.Header.Set("Sec-Fetch-Site", site)
			r.Header.Del("Sec-Fetch-User")
			rec := bed.send(t, r)
			wantAnswer(t, rec, "/signin?error=restart&return=%2Ftrips%2F1")
			wantNoSetCookie(t, rec)
		})
	}
}

// A flow that cannot be made sends the person back to the sign-in screen.
func TestS2StartUnavailable(t *testing.T) {
	bed := newSessionBed(t)
	bed.svc.rand = iotest.ErrReader(errors.New("no random bytes"))

	rec := bed.click(t, "return=/trips/1")
	wantAnswer(t, rec, "/signin?error=unavailable&return=%2Ftrips%2F1")
	wantNoSetCookie(t, rec)
	wantLines(t, bed.log, "auth: web sign-in not started", 1)
}

func TestS3SignIn(t *testing.T) {
	bed := newSessionBed(t)
	bare := bed.svc.WebCallback(nil, 10*time.Second)

	for _, tt := range []struct {
		name, subject string
		h             http.Handler
	}{
		{"with a result", "user_01WITH", bed.h},
		{"without a result", "user_01WITHOUT", bare},
	} {
		t.Run(tt.name, func(t *testing.T) {
			email := tt.subject + "@example.test"
			bed.setUser(tt.subject, email)

			rec := bed.finishAt(t, tt.h, bed.startFlow(t, "/trips/1"))
			wantAnswer(t, rec, "/trips/1")
			value := sessionValue(rec)
			if len(value) != 64 {
				t.Fatalf("session cookie value of %d characters, want 64", len(value))
			}
			want := []string{
				"__Host-signin=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax",
				"__Host-session=" + value + "; Path=/; Max-Age=2592000; HttpOnly; Secure; SameSite=Strict",
			}
			if got := rec.Header().Values("Set-Cookie"); !slices.Equal(got, want) {
				t.Fatalf("Set-Cookie = %q, want %q", got, want)
			}

			id, err := base64.RawURLEncoding.DecodeString(value)
			if err != nil {
				t.Fatal(err)
			}
			hash := sha256.Sum256(id[:32])
			rows := sessionRows(t, bed.db, tt.subject)
			if len(rows) != 1 || !slices.Equal(rows[0].IDHash, hash[:]) || rows[0].Kind != "web" || rows[0].Email != email {
				t.Fatalf("rows = %+v, want one of the cookie's id, web, %s", rows, email)
			}
			bed.result.wantCalls(t)

			wantOK(t, bed.send(t, guarded(value)), tt.subject)
		})
	}
}

func TestS4Failures(t *testing.T) {
	unavailable := "/signin?error=unavailable&return=%2Ftrips%2F1"
	expired := "/signin?error=expired&return=%2Ftrips%2F1"

	t.Run("WorkOS error", func(t *testing.T) {
		bed := newSessionBed(t)
		flow := bed.startFlow(t, "/trips/1")
		rec := bed.send(t, bed.callback(flow, "error=access_denied&state="+flow.state))
		wantNoSession(t, bed, rec, "/signin?error=denied&return=%2Ftrips%2F1")
		if got := bed.exchanged(); got != 0 {
			t.Fatalf("%d exchanges, want none", got)
		}
	})

	t.Run("no code", func(t *testing.T) {
		bed := newSessionBed(t)
		flow := bed.startFlow(t, "/trips/1")
		wantNoSession(t, bed, bed.send(t, bed.callback(flow, "state="+flow.state)), expired)
		if got := bed.exchanged(); got != 0 {
			t.Fatalf("%d exchanges, want none", got)
		}
	})

	for _, tt := range []struct {
		status int
		want   string
	}{{400, expired}, {500, unavailable}} {
		t.Run(http.StatusText(tt.status), func(t *testing.T) {
			bed := newScriptedBed(t)
			bed.scripted.configure(func(f *fakeWorkOS) { f.status = tt.status })
			wantNoSession(t, bed, bed.signInThrough(t, "/trips/1"), tt.want)
			if got := bed.exchanged(); got != 1 {
				t.Fatalf("%d exchanges, want 1", got)
			}
		})
	}

	t.Run("exchange limit full", func(t *testing.T) {
		bed := newSessionBed(t)
		for i := 0; i < maxExchangesInFlight; i++ {
			release, ok := bed.svc.exchanges.start(bed.clock.Now(), "")
			if !ok {
				t.Fatalf("%d exchange slots free, want %d", i, maxExchangesInFlight)
			}
			defer release()
		}
		wantNoSession(t, bed, bed.signInThrough(t, "/trips/1"), unavailable)
		wantLines(t, bed.log, limitReached, 1)
	})

	t.Run("postgres stopped", func(t *testing.T) {
		bed := newSessionBed(t)
		bed.db.Before(func(postgrestest.Call) error { return errors.New("hooked failure") })
		rec := bed.signInThrough(t, "/trips/1")
		bed.db.Before(nil)
		wantNoSession(t, bed, rec, unavailable)
		wantLines(t, bed.log, sessionNotStarted, 1)
	})

	t.Run("a 256-byte user id", func(t *testing.T) {
		bed := newSessionBed(t)
		bed.setUser(strings.Repeat("u", 256), testEmail)
		wantNoSession(t, bed, bed.signInThrough(t, "/trips/1"), unavailable)
		wantLines(t, bed.log, sessionNotStarted, 1)
	})
}

func TestS4State(t *testing.T) {
	bed := newSessionBed(t)
	flow, other := bed.startFlow(t, "/trips/1"), bed.startFlow(t, "/trips/2")

	for name, state := range map[string]string{
		"missing":        "",
		"repeated":       "&state=" + flow.state + "&state=" + flow.state,
		"42 characters":  "&state=" + flow.state[:42],
		"another flow's": "&state=" + other.state,
	} {
		t.Run(name, func(t *testing.T) {
			rec := bed.send(t, bed.callback(flow, "code="+flow.code+state))
			wantAnswer(t, rec, "/signin?error=expired")
			wantNoSetCookie(t, rec)
			if got := bed.exchanged(); got != 0 {
				t.Fatalf("%d exchanges, want none", got)
			}
		})
	}
	bed.result.wantCalls(t)

	rec := bed.finish(t, flow)
	wantAnswer(t, rec, "/trips/1")
	if sessionValue(rec) == "" {
		t.Fatal("the real return set no session cookie")
	}
}

func TestS4Cookie(t *testing.T) {
	for _, tt := range []struct {
		name, logged string
		damage       func(bed *sessionBed, flow *startedFlow)
	}{
		{"expired", "expired", func(bed *sessionBed, _ *startedFlow) { bed.clock.Advance(flowCookieTTL + time.Second) }},
		{"altered", "tampered", func(_ *sessionBed, flow *startedFlow) { flow.cookie = "AAAA" + flow.cookie[4:] }},
		{"missing", "missing", func(_ *sessionBed, flow *startedFlow) { flow.cookie = "" }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bed := newSessionBed(t)
			flow := bed.startFlow(t, "/trips/1")
			tt.damage(bed, &flow)

			wantNoSession(t, bed, bed.finishAt(t, bed.svc.WebCallback(nil, 10*time.Second), flow), "/signin?error=expired")
			logHas(t, bed.log, "auth: web sign-in flow cookie refused", tt.logged)
			logLacks(t, bed.log, "panicked")
			bed.result.wantCalls(t)

			wantNoSession(t, bed, bed.finish(t, flow), "/failed")
			bed.result.wantOnly(t, failed(FailExpired, ""))
			if got := bed.exchanged(); got != 0 {
				t.Fatalf("%d exchanges, want none", got)
			}
		})
	}
}

func TestS4Stall(t *testing.T) {
	bed := newSessionBed(t)
	flow := bed.startFlow(t, "/trips/1")

	// The bed's own cleanup wants every slot free, so this one waits for the
	// callback to end after its answer.
	release, ended := make(chan struct{}), make(chan struct{})
	h := pkghttp.Buffered(300*time.Millisecond, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(ended)
		bed.h.ServeHTTP(w, r)
	}))
	t.Cleanup(func() {
		close(release)
		receive(t, ended)
	})
	inserting := make(chan struct{}, 1)
	bed.db.Before(func(call postgrestest.Call) error {
		if call.Method == "Insert" {
			inserting <- struct{}{}
			<-release
		}
		return nil
	})

	rec := bed.finishAt(t, h, flow)
	wantProblem(t, rec, http.StatusGatewayTimeout, "timeout", "request timed out", "")
	wantNoSetCookie(t, rec)
	receive(t, inserting)
}

func TestS4Account(t *testing.T) {
	t.Run("from the fake", func(t *testing.T) {
		bed := newSessionBed(t)
		longest := strings.Repeat("u", 243) + "@example.test"
		for _, tt := range []struct{ name, subject, email, want string }{
			{"a 255-byte user id", strings.Repeat("u", 255), testEmail, testEmail},
			{"a 320-byte email", "user_01LONGEST", strings.Repeat("e", 64) + longest, strings.Repeat("e", 64) + longest},
			{"a 321-byte email", "user_01TOOLONG", strings.Repeat("e", 65) + longest, ""},
			{"an empty email", "user_01EMPTY", "", ""},
		} {
			t.Run(tt.name, func(t *testing.T) {
				before := countLines(bed.log, noUsableEmail)
				bed.setUser(tt.subject, tt.email)
				wantSignedInAs(t, bed, tt.subject, tt.want)
				if got := countLines(bed.log, noUsableEmail) - before; (got == 1) != (tt.want == "") || got > 1 {
					t.Fatalf("%d lines hold %q", got, noUsableEmail)
				}
			})
		}
	})

	for name, user := range map[string]string{
		"a number": `{"id":"user_01TEST","email":7}`,
		"null":     `{"id":"user_01TEST","email":null}`,
		"missing":  `{"id":"user_01TEST"}`,
		"U+0000":   `{"id":"user_01TEST","email":"a\u0000@example.test"}`,
	} {
		t.Run("email "+name, func(t *testing.T) {
			bed := newScriptedBed(t)
			bed.scripted.configure(func(f *fakeWorkOS) { f.body = []byte(`{"user":` + user + `}`) })
			wantSignedInAs(t, bed, "user_01TEST", "")
			wantLines(t, bed.log, noUsableEmail, 1)
		})
	}
}

// wantSignedInAs signs in and fails unless subject then has one session, with
// email.
func wantSignedInAs(t *testing.T, bed *sessionBed, subject, email string) {
	t.Helper()
	rec := bed.signInThrough(t, "/trips/1")
	wantAnswer(t, rec, "/trips/1")
	if sessionValue(rec) == "" {
		t.Fatal("no session cookie")
	}
	if rows := sessionRows(t, bed.db, subject); len(rows) != 1 || rows[0].Email != email {
		t.Fatalf("rows = %+v, want one with email %q", rows, email)
	}
}

func TestS17CallbackBusy(t *testing.T) {
	bed := newSessionBed(t)
	flow := bed.startFlow(t, "/trips/1")
	for i := 0; i < 32; i++ {
		release, ok := bed.svc.slots.take()
		if !ok {
			t.Fatalf("%d slots free, want 32", i)
		}
		defer release()
	}

	rec := bed.finish(t, flow)
	wantCalls(t, bed.db, "", 0)
	wantNoSession(t, bed, rec, "/signin?error=unavailable&return=%2Ftrips%2F1")
	wantLines(t, bed.log, "auth: session limit full", 1)
	if got := bed.exchanged(); got != 1 {
		t.Fatalf("%d exchanges, want 1", got)
	}
}

func TestS20NewID(t *testing.T) {
	bed := newSessionBed(t)
	sent := bed.signIn(t, testSubject, testEmail)
	flow := bed.startFlow(t, "/trips/1")
	bed.db.Reset()

	r := bed.callback(flow, returnQuery(flow.state, flow.code))
	r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sent})
	rec := bed.send(t, r)
	wantAnswer(t, rec, "/trips/1")
	value := sessionValue(rec)
	bed.secret(value, "Set-Cookie")
	if len(value) != 64 || value == sent {
		t.Fatalf("the new value has %d characters, equal to the one sent: %v", len(value), value == sent)
	}
	wantCalls(t, bed.db, "First", 0)
	wantOK(t, bed.send(t, guarded(value)), "user_01TEST")
}

func TestS21Replay(t *testing.T) {
	bed := newSessionBed(t)
	flow := bed.startFlow(t, "/trips/1")
	wantAnswer(t, bed.finish(t, flow), "/trips/1")

	rec := bed.finish(t, flow)
	wantAnswer(t, rec, "/signin?error=expired&return=%2Ftrips%2F1")
	wantCleared(t, rec)
	if got := len(allRows(t, bed.db)); got != 1 {
		t.Fatalf("%d sessions stored, want 1", got)
	}
	if got := bed.exchanged(); got != 2 {
		t.Fatalf("%d exchanges, want 2", got)
	}
}

func TestS23WorkOSDown(t *testing.T) {
	bed := newSessionBed(t)
	cookie := sessionValue(bed.signInThrough(t, "/trips/1"))
	flow := bed.startFlow(t, "/trips/1")
	bed.workosSrv.Close()

	wantOK(t, bed.send(t, guarded(cookie)), "user_01TEST")

	rec := bed.finish(t, flow)
	wantAnswer(t, rec, "/signin?error=unavailable&return=%2Ftrips%2F1")
	wantCleared(t, rec)
	if got := len(allRows(t, bed.db)); got != 1 {
		t.Fatalf("%d sessions stored, want the first alone", got)
	}
}
