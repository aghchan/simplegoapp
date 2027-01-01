package app

import (
	"maps"
	nethttp "net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

func TestS3WholeApp(t *testing.T) {
	bed := newWebAppBed(t)
	wantLocation(t, bed.signIn(t, bed.b, "/auth/web/start?return=/trips/1"), "/trips/1")
	wantIndex(t, bed.fetch(bed.b, "GET", "/trips/1"), "where the sign-in ends")
	if calls := bed.script.all(); len(calls) != 0 {
		t.Errorf("the page's result was told %+v, want nothing", calls)
	}

	w := bed.fetch(bed.b, "GET", "/auth/session")
	expectStatus(t, w, nethttp.StatusOK, "GET /auth/session")
	if got, want := strings.TrimSpace(w.Body.String()), `{"subject":"`+bedUser+`","email":"`+bedEmail+`"}`; got != want {
		t.Errorf("GET /auth/session = %s, want %s", got, want)
	}
	bed.wantMe(t, bed.b, "signed in")

	cookie := bed.b.cookies[sessionCookie]
	expectStatus(t, bed.fetch(bed.b, "POST", "/auth/signout-all"), nethttp.StatusNoContent, "POST /auth/signout-all")
	if _, held := bed.b.cookies[sessionCookie]; held {
		t.Error("the browser still holds the session cookie")
	}
	wantProblem(t, bed.fetch(bed.b, "GET", "/v1/me"), nethttp.StatusUnauthorized, "authentication required", "signed out")
	bed.b.cookies[sessionCookie] = cookie
	wantProblem(t, bed.fetch(bed.b, "GET", "/v1/me"), nethttp.StatusUnauthorized, "invalid token", "the ended session")
}

func TestS14S15WholeApp(t *testing.T) {
	bed := newWebAppBed(t)
	const link = "/invite/abc?data=trip"
	told := func(what string) {
		t.Helper()
		calls := bed.script.all()
		if len(calls) == 0 {
			t.Fatalf("%s: the result was told nothing", what)
		}
		if last := calls[len(calls)-1]; !last.signedIn || last.who.Subject != bedUser || last.data != "trip" {
			t.Errorf("%s: the result was told %+v, want SignedIn as %s with trip", what, last, bedUser)
		}
	}

	wantLocation(t, bed.signIn(t, bed.b, link), "/done")
	told("the first sign-in")
	if bed.b.cookies[sessionCookie] == "" {
		t.Fatal("the page's sign-in set no session cookie")
	}
	bed.wantMe(t, bed.b, "after the page's sign-in")

	calls := bed.workosCalls.Load()
	if calls != 2 {
		t.Errorf("the fake received %d requests for one sign-in, want 2", calls)
	}
	wantLocation(t, bed.click(bed.b, link), "/done")
	told("the second click")
	if got := len(bed.script.all()); got != 2 {
		t.Errorf("the result was told %d times, want 2", got)
	}
	if got := bed.workosCalls.Load(); got != calls {
		t.Errorf("the second click sent the fake %d requests, want none", got-calls)
	}
}

func TestS16NoEntry(t *testing.T) {
	log := &kvLogger{}
	db := newSessionDB(t, log)
	db.RunMigrations([]interface{}{&auth.Session{}})
	live := newSessionCookie(t, db, bedUser, time.Now())
	id := strings.TrimPrefix(live["Cookie"], sessionCookie+"=")
	iss := authtest.NewIssuer(t)
	token := bearer(validToken(iss, a16Resource, nil))

	for _, tt := range []struct {
		name string
		opts webAppOptions
	}{
		{"no entry", webAppOptions{noClientID: true, routes: []interface{}{meRoute()}}},
		{"app.WebSignIn alone", webAppOptions{routes: []interface{}{meRoute(), WebSignIn(&pmResult{})}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.opts.bare, tt.opts.iss, tt.opts.db, tt.opts.log = true, iss, db, log
			app, _ := newWebApp(t, tt.opts)
			h := app.Handler()
			db.Reset()

			for _, caller := range []struct {
				name              string
				header            map[string]string
				detail, challenge string
			}{
				{"no caller", nil, "authentication required", `Bearer resource_metadata=`},
				{"a session cookie", live, "authentication required", `Bearer resource_metadata=`},
				{"a phone's token", bearer("sgs1_" + id), "invalid token", `Bearer error="invalid_token", resource_metadata=`},
			} {
				for _, path := range []string{"/v1/me", "/", "/trips/42", "/auth/session", "/auth/web/start"} {
					what := "GET " + path + " with " + caller.name
					w := do(h, "GET", path, caller.header)
					wantProblem(t, w, nethttp.StatusUnauthorized, caller.detail, what)
					if got, want := w.Header().Get("WWW-Authenticate"), caller.challenge+`"https://a.example`+wellKnown+`/v1/mcp"`; got != want {
						t.Errorf("%s: WWW-Authenticate = %q, want %q", what, got, want)
					}
					for _, name := range []string{"Cache-Control", "Set-Cookie"} {
						if got, has := w.Header()[name]; has {
							t.Errorf("%s: %s = %q, want none", what, name, got)
						}
					}
				}
			}
			if got := db.Calls(""); got != 0 {
				t.Errorf("%d Postgres calls, want 0", got)
			}

			for _, path := range []string{"/", "/trips/42", "/auth/session", "/auth/web/start"} {
				w := do(h, "GET", path, token)
				wantProblem(t, w, nethttp.StatusNotFound, detailNoRoute, "GET "+path+" with a token")
			}
			w := do(h, "GET", "/v1/me", token)
			expectStatus(t, w, nethttp.StatusOK, "GET /v1/me with a token")
			if got, has := w.Header()["Cache-Control"]; has {
				t.Errorf("GET /v1/me with a token: Cache-Control = %q, want none", got)
			}
		})
	}
}

// goroutineStacks is every goroutine's stack.
func goroutineStacks() []string {
	stacks := make([]byte, 1<<20)
	for {
		n := runtime.Stack(stacks, true)
		if n < len(stacks) {
			return strings.Split(string(stacks[:n]), "\n\n")
		}
		stacks = make([]byte, 2*len(stacks))
	}
}

// sessionGoroutines are the stacks of the goroutines that run in pkg/auth or
// pkg/webapp, or that one of them started. The dot leaves authtest out.
func sessionGoroutines() []string {
	var found []string
	for _, stack := range goroutineStacks() {
		if slices.ContainsFunc(strings.Split(stack, "\n"), func(line string) bool {
			frame := strings.TrimPrefix(line, "created by ")
			return strings.HasPrefix(frame, "github.com/aghchan/simplegoapp/pkg/auth.") ||
				strings.HasPrefix(frame, "github.com/aghchan/simplegoapp/pkg/webapp.")
		}) {
			found = append(found, stack)
		}
	}
	return found
}

// blockingWriter holds its handler at the write of the body.
type blockingWriter struct {
	nethttp.ResponseWriter
	reached, release chan struct{}
}

func (this blockingWriter) Write(b []byte) (int, error) {
	close(this.reached)
	<-this.release
	return this.ResponseWriter.Write(b)
}

func TestS18NoGoroutine(t *testing.T) {
	wantNone := func(when string) {
		t.Helper()
		var found []string
		// A handler's own goroutine can outlive its answer for a moment.
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if found = sessionGoroutines(); len(found) == 0 {
				return
			}
		}
		t.Fatalf("%s: %d goroutines in pkg/auth or pkg/webapp:\n%s", when, len(found), strings.Join(found, "\n\n"))
	}
	// held requires the filter to see a goroutine that run holds until release.
	held := func(what string, run func(reached, release chan struct{})) {
		t.Helper()
		reached, release, ended := make(chan struct{}), make(chan struct{}), make(chan struct{})
		go func() {
			defer close(ended)
			run(reached, release)
		}()
		select {
		case <-reached:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s was not reached", what)
		}
		if len(sessionGoroutines()) == 0 {
			t.Errorf("a goroutine held in %s is not found", what)
		}
		close(release)
		<-ended
	}

	bed := newWebAppBed(t)
	bed.build(t, webAppOptions{phone: true, routes: []interface{}{
		meRoute(), Page("/invite/{code}", &e2ePage{}), WebSignIn(&e2eResult{}),
	}})
	wantNone("after NewApp")

	wantLocation(t, bed.signIn(t, bed.b, "/auth/web/start?return=/trips/1"), "/trips/1")
	bed.wantMe(t, bed.b, "signed in")
	wantNone("after a sign-in and a signed-in request")

	phone := newBrowser(nil)
	phone.token = bed.phoneSignIn(t)
	bed.wantMe(t, phone, "signed in on a phone")
	wantNone("after a phone's sign-in and a request with its token")

	held("pkg/webapp", func(reached, release chan struct{}) {
		w := blockingWriter{ResponseWriter: httptest.NewRecorder(), reached: reached, release: release}
		bed.h.ServeHTTP(w, httptest.NewRequest("GET", "/trips/1", nil))
	})
	held("pkg/auth", func(reached, release chan struct{}) {
		bed.db.Before(func(postgrestest.Call) error {
			close(reached)
			<-release
			return nil
		})
		bed.wantMe(t, bed.b, "held in its lookup")
	})
	bed.db.Before(nil)
	wantNone("after the held requests")

	// The server lives until the test binary ends: only a signal stops Run.
	bed.app.port = 0
	go bed.app.Run()
	serving := func(stack string) bool {
		return strings.Contains(stack, "app.(*App).serve.") && strings.Contains(stack, "net.(*TCPListener).Accept(")
	}
	for end := time.Now().Add(10 * time.Second); !slices.ContainsFunc(goroutineStacks(), serving); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("Run does not accept connections")
		}
	}
	wantNone("after Run")
}

func TestS23WholeApp(t *testing.T) {
	bed := newWebAppBed(t)
	wantLocation(t, bed.signIn(t, bed.b, "/auth/web/start?return=/"), "/")
	bed.workos.Close()
	bed.wantMe(t, bed.b, "WorkOS closed")

	other := newBrowser(nil)
	state := bed.begin(t, other, "/auth/web/start?return=/trips/1").Query().Get("state")
	wantLocation(t, bed.back(other, "code=c&state="+state), "/signin?error=unavailable&return=%2Ftrips%2F1")
	if _, held := other.cookies[sessionCookie]; held {
		t.Error("a sign-in that failed set a session cookie")
	}
	if got := len(bed.sessionRows(t)); got != 1 {
		t.Errorf("%d sessions stored, want the first sign-in's", got)
	}
}

func TestR1Rollback(t *testing.T) {
	bed := newWebAppBed(t)
	wantLocation(t, bed.signIn(t, bed.b, "/auth/web/start?return=/trips/1"), "/trips/1")
	bed.wantMe(t, bed.b, "before the rollback")
	inFlight := newBrowser(nil)
	state := bed.begin(t, inFlight, "/auth/web/start?return=/").Query().Get("state")

	rolledBack := webAppOptions{
		bare:       true,
		noClientID: true,
		models:     []interface{}{},
		routes:     []interface{}{meRoute()},
	}
	bed.build(t, rolledBack)
	bed.db.Reset()
	w := bed.fetch(bed.b, "GET", "/v1/me")
	wantProblem(t, w, nethttp.StatusUnauthorized, "authentication required", "the cookie, rolled back")
	if got := w.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Errorf("the cookie, rolled back: Set-Cookie = %q, want none", got)
	}
	wantProblem(t, bed.back(newBrowser(nil), "code=c&state=s"), nethttp.StatusUnauthorized, "authentication required", "the callback, rolled back")
	wantProblem(t, bed.back(inFlight, "code=c&state="+state), nethttp.StatusUnauthorized, "authentication required", "a flow in flight, rolled back")
	if got := bed.db.Calls(""); got != 0 {
		t.Errorf("rolled back: %d Postgres calls, want 0", got)
	}
	if got := len(bed.sessionRows(t)); got != 1 {
		t.Errorf("rolled back: %d sessions stored, want 1", got)
	}

	withKey := rolledBack
	withKey.noClientID = false
	if got, want := panicOf(func() { bed.build(t, withKey) }), "auth_client_id is set but the routes have no app.WebSignIn entry"; got != want {
		t.Errorf("auth_client_id left set: panic = %v, want %q", got, want)
	}

	bed.build(t, webAppOptions{routes: []interface{}{meRoute()}})
	bed.wantMe(t, bed.b, "rolled forward")
}

func TestG1G2Coverage(t *testing.T) {
	bed := newWebAppBed(t)

	state := bed.begin(t, bed.b, "/auth/web/start?return=/trips/1").Query().Get("state")
	wantLocation(t, bed.back(bed.b, "error=MARKER%3C%3E&state="+state), "/signin?error=denied&return=%2Ftrips%2F1")
	denied := bed.log.find("auth: web sign-in denied")
	if len(denied) != 1 || denied[0].kv["error"] != "other" {
		t.Errorf("the denied lines are %+v, want one whose error is other", denied)
	}

	wantLocation(t, bed.signIn(t, bed.b, "/auth/web/start?return=/trips/1"), "/trips/1")
	expectStatus(t, bed.fetch(bed.b, "GET", "/auth/session"), nethttp.StatusOK, "GET /auth/session")
	expectStatus(t, bed.fetch(newBrowser(nil), "GET", "/auth/session"), nethttp.StatusUnauthorized, "no caller")
	crossSite := httptest.NewRequest("GET", "https://a.example/auth/session", nil)
	crossSite.Header.Set("Sec-Fetch-Site", "cross-site")
	expectStatus(t, bed.send(bed.b, crossSite), nethttp.StatusForbidden, "a cross-site request")

	// A statement Postgres refuses, over values the log must not show.
	if err := bed.db.Insert(&bed.sessionRows(t)[0]); err == nil {
		t.Fatal("a session was stored twice")
	}
	if len(bed.log.find("postgres query failed")) == 0 {
		t.Error("the bed's log holds none of pkg/postgres's lines")
	}
	failEveryCall(bed.db)
	expectStatus(t, bed.fetch(bed.b, "GET", "/auth/session"), nethttp.StatusServiceUnavailable, "Postgres failing")
	expectStatus(t, bed.fetch(bed.b, "GET", "/v1/me"), nethttp.StatusServiceUnavailable, "Postgres failing")
	bed.db.Before(nil)
	expectStatus(t, bed.fetch(bed.b, "POST", "/auth/signout"), nethttp.StatusNoContent, "POST /auth/signout")

	seen := map[int]bool{}
	for _, answer := range bed.answers {
		if answer.noStore() {
			seen[answer.status] = true
		}
	}
	if got, want := slices.Sorted(maps.Keys(seen)), []int{200, 204, 302, 303, 401, 403, 503}; !slices.Equal(got, want) {
		t.Errorf("the checks saw %d, want %d", got, want)
	}
	if strings.Contains(bed.log.text(), "MARKER") {
		t.Errorf("MARKER in the log:\n%s", bed.log.text())
	}
}

// The two checks every bed runs must be able to fail.
func TestG1G2ChecksCatch(t *testing.T) {
	noStore := nethttp.Header{"Cache-Control": {"no-store"}}
	for _, tt := range []struct {
		name   string
		answer bedAnswer
		line   string
		want   int
	}{
		{"in its carrier", bedAnswer{path: "/v1/me", header: noStore, body: "MARKER-1", sessions: true}, "", 0},
		{"in another path's body", bedAnswer{path: "/done", body: "MARKER-1", sessions: true}, "", 1},
		{"in a header", bedAnswer{path: "/done", header: nethttp.Header{"Location": {"/?a=MARKER-1"}}, sessions: true}, "", 1},
		{"in a log line", bedAnswer{path: "/done"}, "MARKER-1", 1},
		{"no Cache-Control under /auth/", bedAnswer{path: "/auth/session", status: 401, sessions: true}, "", 1},
		{"no Cache-Control from the auth slot", bedAnswer{path: "/v1/me", status: 401, sessions: true}, "", 1},
		{"a 504", bedAnswer{path: "/auth/session", status: 504, sessions: true}, "", 0},
		{"an app without the entry", bedAnswer{path: "/v1/me", status: 401}, "", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bed := &webAppBed{log: &kvLogger{}}
			bed.secret("MARKER-1", "/v1/me")
			bed.log.Info("a line", "value", tt.line)
			bed.keep(tt.answer)
			if got := bed.problems(); len(got) != tt.want {
				t.Errorf("problems = %q, want %d", got, tt.want)
			}
		})
	}
}
