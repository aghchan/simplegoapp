package app

import (
	"bytes"
	"fmt"
	nethttp "net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
)

// setLimits changes the limits of an app from newWebApp, whose config has no
// limit key. Call it before Handler().
func setLimits(app *App, change func(*pkghttp.Limits)) {
	app.limits.ClientIPHeader = addressHeader
	if change != nil {
		change(&app.limits)
	}
	app.address = addressLimiter(app.limits, app.isWebApp)
	app.subject = subjectLimiter(app.limits)
}

// meetingWriter holds its answer's start until every request of its group has
// one, so that all of them are in flight at once.
type meetingWriter struct {
	*httptest.ResponseRecorder
	once *sync.Once
	all  *sync.WaitGroup
}

func (this meetingWriter) WriteHeader(code int) {
	this.meet()
	this.ResponseRecorder.WriteHeader(code)
}

func (this meetingWriter) Write(b []byte) (int, error) {
	this.meet()
	return this.ResponseRecorder.Write(b)
}

func (this meetingWriter) meet() {
	this.once.Do(func() {
		this.all.Done()
		this.all.Wait()
	})
}

// together sends every request at once and returns their answers.
func together(h nethttp.Handler, requests []*nethttp.Request) []*httptest.ResponseRecorder {
	var all, answered sync.WaitGroup
	all.Add(len(requests))
	answers := make([]*httptest.ResponseRecorder, len(requests))
	for i, r := range requests {
		answers[i] = httptest.NewRecorder()
		answered.Go(func() {
			h.ServeHTTP(meetingWriter{answers[i], &sync.Once{}, &all}, r)
		})
	}
	answered.Wait()
	return answers
}

func TestLimitsA9WebApp(t *testing.T) {
	script := string(testExport()["app.js"].Data)
	wantFiles := func(t *testing.T, answers []*httptest.ResponseRecorder) {
		t.Helper()
		refused := 0
		for _, w := range answers {
			if w.Code != 200 || w.Body.String() != script {
				refused++
			}
		}
		if refused > 0 {
			t.Errorf("%d of %d answers were not the file", refused, len(answers))
		}
	}

	t.Run("100 files at once from one address", func(t *testing.T) {
		app, _ := newWebApp(t, webAppOptions{})
		var files []*nethttp.Request
		for range 100 {
			files = append(files, getRequest("/app.js", nil))
		}
		wantFiles(t, together(app.Handler(), files))
	})

	t.Run("two people behind one address, 50 files each", func(t *testing.T) {
		db := newSessionDB(t, &kvLogger{})
		app, _ := newWebApp(t, webAppOptions{db: db})
		var files []*nethttp.Request
		for _, person := range []string{"user-1", "user-2"} {
			cookie := newSessionCookie(t, db, person, time.Now())
			for range 50 {
				files = append(files, getRequest("/app.js", cookie))
			}
		}
		wantFiles(t, together(app.Handler(), files))
	})

	t.Run("every place held", func(t *testing.T) {
		held := newHoldRoutes()
		defer held.release()
		iss := authtest.NewIssuer(t)
		app, _ := newWebApp(t, webAppOptions{iss: iss, routes: []interface{}{held.spec()}})
		setLimits(app, nil)
		addresses, people := apartAddresses(t, app, 4), apartSubjects(t, app, iss, 3)
		h := app.Handler()
		for i := range app.limits.InFlight {
			held.hold(t, from(h, addresses[i%3]), getRequest("/v1/hold", people[i%3]))
		}

		wantLimited(t, do(from(h, addresses[3]), "GET", "/v1/ok", people[0]), 503, "a route")
		wantFiles(t, []*httptest.ResponseRecorder{do(from(h, addresses[3]), "GET", "/app.js", nil)})
	})

	t.Run("a file spends from the rate", func(t *testing.T) {
		app, _ := newWebApp(t, webAppOptions{})
		setLimits(app, func(l *pkghttp.Limits) { l.AddressRate, l.AddressBurst = 1, 3 })
		h := from(app.Handler(), "10.0.0.1")
		for range 3 {
			wantFiles(t, []*httptest.ResponseRecorder{do(h, "GET", "/app.js", nil)})
		}
		wantLimited(t, do(h, "GET", "/app.js", nil), 429, "the 4th file")
	})
}

func TestLimitsWebAppLargeFile(t *testing.T) {
	large := bytes.Repeat([]byte("x"), 1<<20+1)
	export := testExport()
	export["large.js"] = &fstest.MapFile{Data: large}
	app, _ := newWebApp(t, webAppOptions{dist: export})
	if app.limits.ResponseBytes >= len(large) {
		t.Fatalf("the answer limit is %d bytes, not under the file's %d", app.limits.ResponseBytes, len(large))
	}
	w := do(app.Handler(), "GET", "/large.js", nil)
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), large) {
		t.Errorf("status %d with %d bytes, want 200 and the file's %d", w.Code, w.Body.Len(), len(large))
	}
}

func TestLimitsWebAppRoutes(t *testing.T) {
	for _, row := range []struct {
		method, path string
		guarded      bool
	}{
		{"GET", "/auth/web/start", false},
		{"GET", "/auth/session", true},
		{"POST", "/auth/signout", true},
		{"POST", "/auth/signout-all", true},
	} {
		t.Run(row.method+" "+row.path, func(t *testing.T) {
			app, _ := newWebApp(t, webAppOptions{})
			setLimits(app, func(l *pkghttp.Limits) { l.AddressRate, l.AddressBurst = 1, 1 })
			h := from(app.Handler(), "10.0.0.1")
			if w := do(h, row.method, row.path, nil); w.Code == 429 {
				t.Fatalf("the first request was refused: %s", w.Body)
			}
			wantLimited(t, do(h, row.method, row.path, nil), 429, "the second request")

			if row.guarded {
				app, _ := newWebApp(t, webAppOptions{})
				r := httptest.NewRequest(row.method, row.path, bytes.NewReader(make([]byte, app.limits.BodyBytes+1)))
				w := httptest.NewRecorder()
				app.Handler().ServeHTTP(w, r)
				wantLimited(t, w, 413, "a body over the limit")
			}
		})
	}

	t.Run("one session from two addresses", func(t *testing.T) {
		db := newSessionDB(t, &kvLogger{})
		app, _ := newWebApp(t, webAppOptions{db: db})
		setLimits(app, func(l *pkghttp.Limits) { l.SubjectRate, l.SubjectBurst = 1, 1 })
		h := app.Handler()
		cookie := newSessionCookie(t, db, "user-1", time.Now())
		for i, status := range []int{200, 429} {
			w := do(from(h, fmt.Sprintf("10.0.0.%d", i+1)), "GET", "/auth/session", cookie)
			if status == 429 {
				wantLimited(t, w, 429, "the second address")
				continue
			}
			expectStatus(t, w, status, "the first address")
		}
	})
}
