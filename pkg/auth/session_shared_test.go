package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

const unsafePathLine = "auth: web sign-in returned an unsafe path"

// watchedResult is a resultRecorder that runs watch inside each call.
type watchedResult struct {
	*resultRecorder
	watch func(ctx context.Context)
}

func (this *watchedResult) SignedIn(ctx context.Context, who Identity, data string) (string, error) {
	this.watch(ctx)
	return this.resultRecorder.SignedIn(ctx, who, data)
}

func (this *watchedResult) Failed(ctx context.Context, reason FailReason, data string) string {
	this.watch(ctx)
	return this.resultRecorder.Failed(ctx, reason, data)
}

// wantShared fails unless rec is a page's answer that ended at location with no
// cookie and no code exchange.
func wantShared(t *testing.T, bed *sessionBed, rec *httptest.ResponseRecorder, location string) {
	t.Helper()
	wantAnswer(t, rec, location)
	wantNoSetCookie(t, rec)
	if got := bed.exchanged(); got != 0 {
		t.Fatalf("%d exchanges, want none", got)
	}
}

// wantGoogle fails unless rec sends the browser to WorkOS at base with a page's
// flow cookie and no other.
func wantGoogle(t *testing.T, s *service, rec *httptest.ResponseRecorder, base string) {
	t.Helper()
	if rec.Code != http.StatusFound {
		t.Fatalf("got %d to %q, want 302", rec.Code, rec.Header().Get("Location"))
	}
	if to, _, _ := strings.Cut(rec.Header().Get("Location"), "?"); to != base+"/user_management/authorize" {
		t.Fatalf("Location = %q, want WorkOS's authorize address", to)
	}
	if got := flowVersionOf(t, s, flowCookie(t, rec).Value); got != 1 {
		t.Fatalf("version byte = %d, want 1", got)
	}
}

func TestS14PageSignIn(t *testing.T) {
	t.Run("starts a session after SignedIn", func(t *testing.T) {
		bed := newSessionBed(t)
		flow := bed.startPageFlow(t, testData)
		bed.db.Before(func(call postgrestest.Call) error {
			if call.Method == "Insert" {
				if got := bed.result.recorded(); len(got) != 1 || got[0] != signedIn(testData) {
					t.Errorf("calls at the insert = %+v, want SignedIn's alone", got)
				}
			}
			return nil
		})

		rec := bed.finish(t, flow)
		wantAnswer(t, rec, "/signed-in")
		value := sessionValue(rec)
		want := []string{
			"__Host-signin=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax",
			"__Host-session=" + value + "; Path=/; Max-Age=2592000; HttpOnly; Secure; SameSite=Strict",
		}
		if got := rec.Header().Values("Set-Cookie"); value == "" || !slices.Equal(got, want) {
			t.Fatalf("Set-Cookie = %q, want %q", got, want)
		}
		wantCalls(t, bed.db, "Insert", 1)
		bed.result.wantOnly(t, signedIn(testData))
		rows := allRows(t, bed.db)
		if len(rows) != 1 || rows[0].Subject != "user_01TEST" || rows[0].Kind != "web" || rows[0].Email != "user_01TEST@example.test" {
			t.Fatalf("rows = %+v, want one web session of the fake's user", rows)
		}
		wantOK(t, bed.send(t, guarded(value)), "user_01TEST")
	})

	t.Run("SignedIn fails", func(t *testing.T) {
		bed := newSessionBed(t)
		bed.result.signedInErr = errors.New("MARKER-error-7f3a")
		wantNoSession(t, bed, bed.finish(t, bed.startPageFlow(t, testData)), "/failed")
		bed.result.wantCalls(t, signedIn(testData), failed(FailUnavailable, testData))
		wantCalls(t, bed.db, "Insert", 0)
	})

	t.Run("the start fails", func(t *testing.T) {
		bed := newSessionBed(t)
		bed.db.Before(failMethod("Insert"))
		wantNoSession(t, bed, bed.finish(t, bed.startPageFlow(t, testData)), "/signed-in")
		bed.result.wantOnly(t, signedIn(testData))
		wantCalls(t, bed.db, "Insert", 1)
		wantLines(t, bed.log, sessionNotStarted, 1)
	})
}

// A page's flow that outlives the app's app.WebSignIn entry ends at the sign-in
// screen: the nil result is never called.
func TestS4VersionOneWithoutResult(t *testing.T) {
	for _, tt := range []struct {
		name  string
		state func(flow startedFlow) string
	}{
		{"its state", func(flow startedFlow) string { return flow.state }},
		{"a wrong state", func(startedFlow) string { return strings.Repeat("A", 43) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bed := newSessionBed(t)
			flow := bed.startPageFlow(t, testData)
			flow.state = tt.state(flow)

			rec := bed.finishAt(t, bed.svc.WebCallback(nil, 10*time.Second), flow)
			logLacks(t, bed.log, "panicked")
			wantNoSession(t, bed, rec, "/signin?error=expired")
			bed.result.wantCalls(t)
			if got := bed.exchanged(); got != 0 {
				t.Fatalf("%d exchanges, want none", got)
			}
		})
	}
}

func TestS15Shared(t *testing.T) {
	bed := newSessionBed(t)
	cookie := bed.signIn(t, "user_01TEST", testEmail)

	t.Run("ends in SignedIn", func(t *testing.T) {
		wantShared(t, bed, bed.begin(t, testData, cookie), "/signed-in")
		bed.result.wantOnly(t, signedIn(testData))
	})

	t.Run("no slot is held and the deadlines are the budget's", func(t *testing.T) {
		result := &watchedResult{resultRecorder: newResultRecorder()}
		result.signedInErr = errors.New("refused")
		var left []time.Duration
		result.watch = func(ctx context.Context) {
			wantFreeSlots(t, bed.svc)
			deadline, _ := ctx.Deadline()
			left = append(left, time.Until(deadline))
		}
		bed.svc.WebCallback(result, 20*time.Second)

		wantShared(t, bed, bed.begin(t, testData, cookie), "/failed")
		if len(left) != 2 {
			t.Fatalf("%d calls, want SignedIn and Failed", len(left))
		}
		for i, want := range []time.Duration{18 * time.Second, 19 * time.Second} {
			if left[i] > want || left[i] < want-5*time.Second {
				t.Fatalf("call %d had %v left, want just under %v", i, left[i], want)
			}
		}
	})
}

// A live session changes nothing for a request BeginWebSignIn refuses: SignedIn
// is not run for it, so another site cannot set it off.
func TestS15Refused(t *testing.T) {
	bed := newSessionBed(t)
	cookie := bed.signIn(t, "user_01TEST", testEmail)

	refused := func(t *testing.T, r *http.Request, data string, want error) {
		t.Helper()
		r.Header.Add("Cookie", sessionCookieName+"="+cookie)
		bed.db.Reset()
		rec := httptest.NewRecorder()
		if err := bed.svc.BeginWebSignIn(rec, r, data); !errors.Is(err, want) {
			t.Fatalf("err = %v, want %v", err, want)
		}
		wroteNothing(t, rec)
		wantCalls(t, bed.db, "", 0)
		bed.result.wantCalls(t)
	}
	for name, wrong := range map[string]string{
		"Sec-Fetch-Site": "cross-site",
		"Sec-Fetch-Mode": "no-cors",
		"Sec-Fetch-Dest": "iframe",
		"Sec-Fetch-User": "?0",
	} {
		// Without Sec-Fetch-User the sign-in starts: TestG5StartsWithoutSecFetchUser.
		if name != "Sec-Fetch-User" {
			t.Run("no "+name, func(t *testing.T) {
				r := beginRequest()
				r.Header.Del(name)
				refused(t, r, testData, ErrCrossSite)
			})
		}
		t.Run(name+" "+wrong, func(t *testing.T) {
			r := beginRequest()
			r.Header.Set(name, wrong)
			refused(t, r, testData, ErrCrossSite)
		})
	}
	for _, site := range []string{"cross-site", "same-site"} {
		t.Run(site+", no Sec-Fetch-User", func(t *testing.T) {
			r := beginRequest()
			r.Header.Set("Sec-Fetch-Site", site)
			r.Header.Del("Sec-Fetch-User")
			refused(t, r, testData, ErrCrossSite)
		})
	}
	t.Run("too much data", func(t *testing.T) {
		refused(t, beginRequest(), strings.Repeat("a", 1025), ErrDataTooLarge)
	})
}

func TestS15Failures(t *testing.T) {
	for _, tt := range []struct {
		name, want string
		set        func(result *resultRecorder)
	}{
		{"SignedIn returns an error", "/failed", func(r *resultRecorder) { r.signedInErr = errors.New("MARKER-error-7f3a") }},
		{"SignedIn panics", "/failed", func(r *resultRecorder) { r.signedInPanic = "MARKER-panic-7f3a" }},
		{"SignedIn outlives its deadline", "/failed", func(r *resultRecorder) { r.signedInWait = "ctx" }},
		{"Failed panics", "/", func(r *resultRecorder) {
			r.signedInErr = errors.New("MARKER-error-7f3a")
			r.failedPanic = "MARKER-panic-7f3a"
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bed := newSessionBed(t)
			d := testDeadlines
			bed.svc.deadlines = &d
			tt.set(bed.result)
			bed.svc.WebCallback(bed.result, 10*time.Second)

			wantShared(t, bed, bed.begin(t, testData, bed.signIn(t, "user_01TEST", testEmail)), tt.want)
			bed.result.wantCalls(t, signedIn(testData), failed(FailUnavailable, testData))
			logLacks(t, bed.log, "MARKER")
		})
	}
}

func TestS15UnsafePath(t *testing.T) {
	bed := newSessionBed(t)
	cookie := bed.signIn(t, "user_01TEST", testEmail)

	for i, path := range []string{"https://evil.example/", "//evil.example", `/\evil`} {
		t.Run("SignedIn "+path, func(t *testing.T) {
			bed.result.signedInPath = path
			wantShared(t, bed, bed.begin(t, testData, cookie), "/")
			wantLines(t, bed.log, unsafePathLine, i+1)
		})
	}

	t.Run("Failed //evil.example", func(t *testing.T) {
		bed.result.signedInErr = errors.New("refused")
		bed.result.failedPath = "//evil.example"
		wantShared(t, bed, bed.begin(t, testData, cookie), "/")
		wantLines(t, bed.log, unsafePathLine, 4)
	})
}

func TestS15Google(t *testing.T) {
	for _, tt := range []struct {
		name    string
		lookups int
		cookies func(t *testing.T, bed *sessionBed) []string
	}{
		{"no cookie", 0, func(*testing.T, *sessionBed) []string { return nil }},
		{"an expired session", 1, func(t *testing.T, bed *sessionBed) []string {
			cookie := bed.signIn(t, testSubject, testEmail)
			bed.clock.Advance(webIdle)
			return []string{cookie}
		}},
		{"an unknown id", 1, func(_ *testing.T, bed *sessionBed) []string {
			return []string{bed.svc.checkedValue(kindWeb, make([]byte, 32))}
		}},
		{"a phone's session", 1, func(t *testing.T, bed *sessionBed) []string {
			id, _, err := bed.svc.startSession(bed.db, testSubject, testEmail, "app")
			if err != nil {
				t.Fatal(err)
			}
			return []string{bed.svc.checkedValue(kindWeb, id)}
		}},
		{"a malformed cookie", 0, func(t *testing.T, bed *sessionBed) []string {
			return []string{bed.signIn(t, testSubject, testEmail)[:63]}
		}},
		{"two cookies", 0, func(t *testing.T, bed *sessionBed) []string {
			cookie := bed.signIn(t, testSubject, testEmail)
			return []string{cookie, cookie}
		}},
		{"postgres stopped", 1, func(t *testing.T, bed *sessionBed) []string {
			cookie := bed.signIn(t, testSubject, testEmail)
			bed.db.Before(func(postgrestest.Call) error { return errors.New("hooked failure") })
			return []string{cookie}
		}},
		{"the session limit full", 0, func(t *testing.T, bed *sessionBed) []string {
			cookie := bed.signIn(t, testSubject, testEmail)
			for i := 0; i < 32; i++ {
				release, ok := bed.svc.slots.take()
				if !ok {
					t.Fatalf("%d slots free, want 32", i)
				}
				t.Cleanup(release)
			}
			return []string{cookie}
		}},
		{"after sign-out", 1, func(t *testing.T, bed *sessionBed) []string {
			cookie := bed.signIn(t, testSubject, testEmail)
			wantSignedOut(t, bed.send(t, sameOrigin(post(t, "/auth/signout"), cookie)))
			return []string{cookie}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bed := newSessionBed(t)
			cookies := tt.cookies(t, bed)
			bed.db.Reset()

			rec := bed.begin(t, testData, cookies...)
			wantGoogle(t, bed.svc, rec, bed.workosSrv.URL)
			wantCalls(t, bed.db, "First", tt.lookups)
			bed.result.wantCalls(t)
		})
	}
}

// Without EnableWebSessions nothing reads a session, a version-2 flow or the
// result WebCallback records.
func TestS16Off(t *testing.T) {
	fake := newFakeWorkOS(t)
	s, log, _, db := newSessionService(t, fake.url())
	id, _ := start(t, s, testSubject)
	cookie := s.checkedValue(kindWeb, id)
	db.Reset()

	t.Run("a session cookie", func(t *testing.T) {
		rec := serve(s, guarded(cookie))
		wantA2(t, rec)
		wantNoSetCookie(t, rec)
	})
	t.Run("a phone's token", func(t *testing.T) {
		wantInvalid(t, serve(s, bearer("sgs1_"+cookie)))
	})

	result := newResultRecorder()
	begin := func(t *testing.T) {
		t.Helper()
		r := beginRequest()
		r.Header.Add("Cookie", sessionCookieName+"="+cookie)
		rec := httptest.NewRecorder()
		if err := s.BeginWebSignIn(rec, r, testData); err != nil {
			t.Fatal(err)
		}
		wantGoogle(t, s, rec, fake.url())
		result.wantCalls(t)
	}
	t.Run("a page's sign-in before WebCallback", begin)
	h := s.WebCallback(result, 10*time.Second)
	t.Run("a page's sign-in after WebCallback", begin)

	t.Run("a version-2 flow", func(t *testing.T) {
		flow := newSessionBed(t).startFlow(t, "/trips/1")
		b := newBrowser(fake)
		b.cookies[flowCookieName] = flow.cookie
		rec := b.back(h, returnQuery(flow.state, flow.code))
		wantAnswer(t, rec, "/failed")
		wantCleared(t, rec)
		result.wantOnly(t, failed(FailExpired, ""))
		logHas(t, log, "auth: web sign-in flow cookie refused", "old version")
		wantRequests(t, fake, 0)
	})

	t.Run("an email that is a number", func(t *testing.T) {
		fake.configure(func(f *fakeWorkOS) { f.body = []byte(`{"user":{"id":"user_01TEST","email":7}}`) })
		result.calls = nil
		b := newBrowser(fake)
		rec := b.back(h, returnQuery(b.begin(t, s, testData), testCode))
		wantAnswer(t, rec, "/signed-in")
		wantCleared(t, rec)
		result.wantOnly(t, signedIn(testData))
		logLacks(t, log, "email")
		if got, ok := rec.Header()["Cache-Control"]; ok {
			t.Fatalf("Cache-Control = %q, want none", got)
		}
	})

	wantCalls(t, db, "", 0)
}

func TestS19BeginOff(t *testing.T) {
	s, _, _, _ := newSessionService(t, "")
	s.EnableWebSessions()

	off := func(t *testing.T) {
		t.Helper()
		if !s.WebSignInOn() {
			t.Fatal("WebSignInOn() = false with auth_client_id set")
		}
		for name, tt := range map[string]struct {
			r    *http.Request
			data string
		}{
			"a click":       {beginRequest(), testData},
			"too much data": {beginRequest(), strings.Repeat("a", maxFlowData+1)},
			"no click":      {httptest.NewRequest(http.MethodGet, "/invite", nil), testData},
		} {
			rec := httptest.NewRecorder()
			if err := s.BeginWebSignIn(rec, tt.r, tt.data); !errors.Is(err, ErrWebSignInOff) {
				t.Fatalf("%s: err = %v, want ErrWebSignInOff", name, err)
			}
			wroteNothing(t, rec)
			if len(rec.Header()) != 0 {
				t.Fatalf("%s: headers written on an error: %v", name, rec.Header())
			}
		}
	}

	t.Run("WebCallback not run", off)
	s.WebCallback(nil, 10*time.Second)
	t.Run("a nil result", off)

	t.Run("a result", func(t *testing.T) {
		s.WebCallback(newResultRecorder(), 10*time.Second)
		if err := s.BeginWebSignIn(httptest.NewRecorder(), beginRequest(), testData); err != nil {
			t.Fatal(err)
		}
	})
	s.WebCallback(nil, 10*time.Second)
	t.Run("the result replaced by nil", off)
}
