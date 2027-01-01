package app

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

// wantIndex requires the web app's index.html.
func wantIndex(t *testing.T, w *httptest.ResponseRecorder, what string) {
	t.Helper()
	expectStatus(t, w, nethttp.StatusOK, what)
	if got := w.Body.String(); got != exportIndex {
		t.Errorf("%s: body = %q, want index.html", what, got)
	}
}

func wantNoIndex(t *testing.T, w *httptest.ResponseRecorder, what string) {
	t.Helper()
	if strings.Contains(w.Body.String(), "MARKER-index") {
		t.Errorf("%s: the answer holds index.html", what)
	}
}

// failEveryCall makes every call of db fail.
func failEveryCall(db *postgrestest.Hooked) {
	db.Before(func(postgrestest.Call) error { return errors.New("hooked failure") })
}

func connectorEntry(path string) interface{} { return MCP(path, testInfo, &whoamiTools{}) }

func TestS19WebAppMistakes(t *testing.T) {
	webApp := func() interface{} { return WebApp(func() fs.FS { return testExport() }) }
	const (
		noDist      = "app.WebApp needs a dist function that returns a file system"
		noModel     = "app.WebApp requires &auth.Session{} in the models"
		noEntry     = "auth_client_id is set but the routes have no app.WebSignIn entry"
		signInTaken = "/signin is the web app's sign-in screen and is already answered by a route"
	)
	type row struct {
		name string
		opts webAppOptions
		want string
	}
	rows := []row{
		{"two entries", webAppOptions{routes: []interface{}{webApp()}}, "app.WebApp is registered twice"},
		{"nil dist", webAppOptions{bare: true, routes: []interface{}{WebApp(nil)}}, noDist},
		{"dist returning nil", webAppOptions{bare: true, routes: []interface{}{WebApp(func() fs.FS { return nil })}}, noDist},
		{"no auth.NewService", webAppOptions{noService: true}, "app.WebApp requires auth.NewService in the service list"},
		{"no auth_client_id", webAppOptions{noClientID: true}, "app.WebApp requires auth_client_id: web sign-in is off"},
		{"auth_client_id with no entry", webAppOptions{bare: true}, noEntry},
		{"auth_client_id with a page and no entry", webAppOptions{bare: true, routes: []interface{}{Page("/about", &aboutPage{})}}, noEntry},
		{"no model", webAppOptions{models: []interface{}{}}, noModel},
		{"another model", webAppOptions{models: []interface{}{nil, &struct{ ID int }{}}}, noModel},
		{"a connector path with a variable", webAppOptions{routes: []interface{}{connectorEntry("/mcp/{id}")}},
			"app.WebApp needs a fixed app.MCP path: /mcp/{id} holds a variable"},
		{"StrictSlash", webAppOptions{routes: []interface{}{specMount(strict(get("/orders/")))}}, strictRefused + `^/orders[/]?$`},

		{"GET /signin", webAppOptions{routes: []interface{}{specMount(get("/signin"))}}, signInTaken},
		{"POST /signin only", webAppOptions{routes: []interface{}{specMount(post("/signin"))}}, signInTaken},
		{"POST /signin in a subrouter", webAppOptions{routes: []interface{}{specMount(func(r *Router) {
			s := r.PathPrefix("/").Subrouter()
			post("/signin")(s)
			get("/x")(s)
		})}}, signInTaken},
		{"POST /signin before a method-first route", webAppOptions{routes: []interface{}{specMount(func(r *Router) {
			post("/signin")(r)
			r.Methods("GET").Path("/other").HandlerFunc(hit)
		})}}, signInTaken},
		{"POST /auth/session in a subrouter", webAppOptions{routes: []interface{}{specMount(func(r *Router) {
			s := r.PathPrefix("/auth").Subrouter()
			post("/session")(s)
			get("/x")(s)
		})}}, "/auth/session is already answered by a route on the router"},
		{"POST /auth/web/callback in a subrouter", webAppOptions{routes: []interface{}{
			specMount(func(r *Router) {
				s := r.PathPrefix("/auth").Subrouter()
				post("/web/callback")(s)
				get("/x")(s)
			}),
			WebSignIn(&pmResult{}),
		}}, callbackTaken},
		{"a page at /signin", webAppOptions{routes: []interface{}{Page("/signin", &aboutPage{})}}, signInTaken},
		{"/{slug}", webAppOptions{routes: []interface{}{specMount(get("/{slug}"))}}, signInTaken},
		{"a page over /auth/session", webAppOptions{routes: []interface{}{Page("/auth/{x}", &aboutPage{})}},
			"/auth/session is already answered by a route on the router"},
	}
	for _, path := range []string{webCallbackPath, "/auth/web/start", "/auth/session", "/auth/signout", "/auth/signout-all"} {
		want := path + " is already answered by a route on the router"
		rows = append(rows,
			row{"GET " + path, webAppOptions{routes: []interface{}{specMount(get(path))}}, want},
			row{"POST " + path, webAppOptions{routes: []interface{}{specMount(post(path))}}, want},
		)
	}

	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			db := &countingPostgres{}
			r.opts.db = db
			if got := panicOf(func() { newWebApp(t, r.opts) }); got != r.want {
				t.Fatalf("panic = %#v, want %q", got, r.want)
			}
			if db.migrations != 0 {
				t.Errorf("%d migrations ran before the panic", db.migrations)
			}
		})
	}
}

// TestS16CallbackCheck: an app with app.WebSignIn alone still starts beside a
// preflight catch-all, which only app.WebApp's check of every method reports.
func TestS16CallbackCheck(t *testing.T) {
	app, _ := newWebApp(t, webAppOptions{bare: true, routes: []interface{}{
		specMount(func(r *Router) {
			s := r.PathPrefix("/").Subrouter()
			s.PathPrefix("/").Methods("OPTIONS").HandlerFunc(hit)
			get("/x")(s)
		}),
		WebSignIn(&pmRecordResult{}),
	}})
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, click(webCallbackPath))
	expectStatus(t, w, nethttp.StatusSeeOther, "the callback")
	if got := w.Header().Get("Location"); got != "/failed" {
		t.Errorf("Location = %q, want Failed's /failed", got)
	}
}

// beginPage reports what a page's BeginWebSignIn did to an untouched answer.
type beginPage struct {
	pkghttp.Controller
	Auth auth.Service
}

func (this beginPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	err := this.Auth.BeginWebSignIn(w, r, "data")
	written := len(w.Header())
	w.Header().Set("X-Begin", fmt.Sprintf("off=%t written=%d on=%t", err == auth.ErrWebSignInOff, written, this.Auth.WebSignInOn()))
}

func TestS19WebAppStarts(t *testing.T) {
	db := &countingPostgres{}
	app, _ := newWebApp(t, webAppOptions{db: db, routes: []interface{}{Page("/begin", &beginPage{})}})
	if db.migrations != 1 {
		t.Errorf("%d migrations ran, want 1", db.migrations)
	}
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, click("/begin"))
	expectStatus(t, w, nethttp.StatusOK, "the page")
	if got, want := w.Header().Get("X-Begin"), "off=true written=0 on=true"; got != want {
		t.Errorf("BeginWebSignIn: %s, want %s", got, want)
	}

	// A value of the model counts as the pointer does.
	app, _ = newWebApp(t, webAppOptions{
		models: []interface{}{auth.Session{}},
		routes: []interface{}{Page("/begin", &beginPage{}), WebSignIn(&pmResult{})},
	})
	w = httptest.NewRecorder()
	app.Handler().ServeHTTP(w, click("/begin"))
	expectStatus(t, w, nethttp.StatusFound, "the page beside app.WebSignIn")
}

func TestV3Served(t *testing.T) {
	app, _ := newWebApp(t, webAppOptions{})
	h := app.Handler()
	for _, path := range []string{"/", "/trips/42", "/signin"} {
		wantIndex(t, do(h, "GET", path, nil), "GET "+path)
	}
	if w := do(h, "GET", "/app.js", nil); w.Code != nethttp.StatusOK || w.Body.String() != "console.log('app')" {
		t.Errorf("GET /app.js: %d %q", w.Code, w.Body.String())
	}
	w := do(h, "HEAD", "/trips/42", nil)
	expectStatus(t, w, nethttp.StatusOK, "HEAD /trips/42")
	if w.Body.Len() != 0 || w.Header().Get("ETag") == "" {
		t.Errorf("HEAD /trips/42: %d body bytes, ETag %q", w.Body.Len(), w.Header().Get("ETag"))
	}
	wantProblem(t, do(h, "GET", "/missing.js", nil), nethttp.StatusNotFound, detailNoRoute, "GET /missing.js")
}

func TestV4Reserved(t *testing.T) {
	iss := authtest.NewIssuer(t)
	app, _ := newWebApp(t, webAppOptions{iss: iss, routes: []interface{}{
		specMount(func(r *Router) {
			post("/things")(r)
			get("/orders")(r)
			// A subrouter's own 404 handler is the app's, not a miss for the
			// web app to answer.
			files := r.PathPrefix("/files").Subrouter()
			files.NotFoundHandler = nethttp.HandlerFunc(hit418)
			get("/list")(files)
			get("/list")(r.PathPrefix("/plain").Subrouter())
		}),
		connectorEntry("/mcp"),
	}})
	h := app.Handler()
	token := bearer(validToken(iss, a16Resource, nil))

	for _, row := range []struct {
		method, path string
		with         int
	}{
		{"GET", "/v1/nope", 404},
		{"GET", "/v2", 404},
		{"GET", "/auth/nope", 404},
		{"GET", "/.well-known/x", 404},
		{"GET", "/health/x", 404},
		{"GET", "/mcp/x", 404},
		{"GET", "/mcp", 405},
		{"POST", "/trips/42", 404},
		{"GET", "/things", 405},
		{"HEAD", "/orders", 405},
		{"HEAD", "/auth/session", 405},
		{"GET", "/files/nope", 418},
	} {
		what := row.method + " " + row.path
		w := do(h, row.method, row.path, nil)
		wantProblem(t, w, nethttp.StatusUnauthorized, "authentication required", what+" without a caller")
		wantNoIndex(t, w, what+" without a caller")
		w = do(h, row.method, row.path, token)
		expectStatus(t, w, row.with, what+" with a caller")
		wantNoIndex(t, w, what+" with a caller")
		if row.with == nethttp.StatusNotFound {
			wantProblem(t, w, nethttp.StatusNotFound, detailNoRoute, what+" with a caller")
		}
	}

	// Beside each reserved form, a path that only looks like it; and a miss
	// under a subrouter with no 404 handler of its own.
	for _, path := range []string{"/v1x", "/version", "/authors", "/auth", "/healthy", "/mcpx", "/plain/nope"} {
		wantIndex(t, do(h, "GET", path, nil), "GET "+path)
	}
}

// In each layout but the first, mux forgets that /things and /orders have a
// route of another method.
func TestV4OtherMethod(t *testing.T) {
	flat := func(r *Router) {
		post("/things")(r)
		get("/orders")(r)
	}
	iss := authtest.NewIssuer(t)
	token := bearer(validToken(iss, a16Resource, nil))
	for _, layout := range []struct {
		name  string
		mount func(r *Router)
	}{
		{"flat", flat},
		{"one subrouter", func(r *Router) {
			s := r.PathPrefix("/").Subrouter()
			flat(s)
			get("/list")(s)
		}},
		{"a later subrouter on /", func(r *Router) {
			flat(r)
			r.PathPrefix("/").Subrouter()
		}},
		{"later subrouters on the paths", func(r *Router) {
			flat(r)
			r.PathPrefix("/things").Subrouter()
			r.PathPrefix("/orders").Subrouter()
		}},
		{"method first", func(r *Router) {
			r.Methods("POST").Path("/things").HandlerFunc(hit)
			r.Methods("GET").Path("/orders").HandlerFunc(hit)
			r.Methods("GET", "HEAD").Path("/other").HandlerFunc(hit)
		}},
		{"a later route that needs a query", func(r *Router) {
			flat(r)
			r.HandleFunc("/{any}", hit).Methods("GET", "HEAD").Queries("a", "b")
		}},
		{"a method of the app's own", func(r *Router) {
			r.HandleFunc("/things", hit).Methods("PURGE")
			r.HandleFunc("/orders", hit).Methods("PURGE")
			r.PathPrefix("/").Subrouter()
		}},
	} {
		t.Run(layout.name, func(t *testing.T) {
			app, _ := newWebApp(t, webAppOptions{iss: iss, routes: []interface{}{specMount(layout.mount)}})
			h := app.Handler()
			for _, row := range [][2]string{{"GET", "/things"}, {"HEAD", "/things"}, {"HEAD", "/orders"}} {
				what := row[0] + " " + row[1]
				wantProblem(t, do(h, row[0], row[1], nil), nethttp.StatusUnauthorized, "authentication required", what)
				want405(t, do(h, row[0], row[1], token), what+" with a caller")
			}
			wantIndex(t, do(h, "GET", "/trips", nil), "GET /trips")
		})
	}
}

func TestV5Public(t *testing.T) {
	log := &kvLogger{}
	db := newSessionDB(t, log)
	iss := authtest.NewIssuer(t)
	app, _ := newWebApp(t, webAppOptions{iss: iss, db: db, log: log, routes: []interface{}{"/me", &pairController{}}})
	h := app.Handler()

	now := time.Now()
	live := newSessionCookie(t, db, "user_01TEST", now)
	callers := []struct {
		name   string
		header map[string]string
	}{
		{"no caller", nil},
		{"an expired session", newSessionCookie(t, db, "user_01TEST", now.Add(-8*24*time.Hour))},
		{"a malformed session", sessionCookieHeader("nope")},
		{"a live session", live},
		{"a live session from another site", map[string]string{"Cookie": live["Cookie"], "Sec-Fetch-Site": "cross-site"}},
		{"a bad token", bearer("nope")},
		{"a connector token", bearer(validToken(iss, a16Resource, nil))},
	}
	// The live session is one, or the rows below prove nothing.
	w := do(h, "GET", "/me", live)
	if w.Code != nethttp.StatusOK || w.Header().Get("X-Identity-Subject") != "user_01TEST" {
		t.Fatalf("GET /me with the live session: %d, subject %q", w.Code, w.Header().Get("X-Identity-Subject"))
	}

	for _, failing := range []bool{false, true} {
		if failing {
			failEveryCall(db)
		}
		db.Reset()
		for _, caller := range callers {
			what := fmt.Sprintf("%s, Postgres failing %t", caller.name, failing)
			w := do(h, "GET", "/trips/42", caller.header)
			wantIndex(t, w, what)
			if got := w.Header().Values("Set-Cookie"); len(got) != 0 {
				t.Errorf("%s: Set-Cookie = %q", what, got)
			}
		}
		if got := db.Calls(""); got != 0 {
			t.Errorf("Postgres failing %t: %d calls, want 0", failing, got)
		}
	}
}

func TestPostgresDownConnector(t *testing.T) {
	log := &kvLogger{}
	db := newSessionDB(t, log)
	iss := authtest.NewIssuer(t)
	app, _ := newWebApp(t, webAppOptions{iss: iss, db: db, log: log, routes: []interface{}{
		"/me", &pairController{}, connectorEntry("/mcp"),
	}})
	h := app.Handler()
	live := newSessionCookie(t, db, "user_01TEST", time.Now())
	failEveryCall(db)

	w := mcpPost(h, "/mcp", whoamiCall, validToken(iss, a16Resource, nil))
	expectStatus(t, w, nethttp.StatusOK, "the connector")
	if got := string(decodeToolResult(t, w).Structured); got != `{"subject":"user-1"}` {
		t.Errorf("whoami = %s", got)
	}
	wantProblem(t, do(h, "GET", "/me", live), nethttp.StatusServiceUnavailable, "sign-in check unavailable", "a cookie caller")
}

func TestV6Production(t *testing.T) {
	empty := fstest.MapFS{"config.yml": {Data: []byte("secret")}}

	db := &countingPostgres{}
	got := panicOf(func() { newWebApp(t, webAppOptions{production: true, dist: empty, db: db}) })
	if want := "app.WebApp: index.html missing from the web export"; got != want {
		t.Errorf("panic = %#v, want %q", got, want)
	}
	if db.migrations != 0 {
		t.Errorf("%d migrations ran before the panic", db.migrations)
	}

	app, _ := newWebApp(t, webAppOptions{production: true})
	wantIndex(t, do(app.Handler(), "GET", "/", nil), "production with an export")

	app, log := newWebApp(t, webAppOptions{dist: empty})
	for _, path := range []string{"/", "/config.yml"} {
		wantProblem(t, do(app.Handler(), "GET", path, nil), nethttp.StatusServiceUnavailable, "web app not built", "GET "+path)
	}
	if got := len(log.find("app.WebApp: no web export")); got != 1 {
		t.Errorf("app.WebApp: no web export logged %d times, want 1", got)
	}
}

func TestV8Unclean(t *testing.T) {
	const secret = "bytes nobody may read"
	root := t.TempDir()
	dist := filepath.Join(root, "dist")
	if err := os.Mkdir(dist, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{
		filepath.Join(root, "secret.txt"): secret,
		filepath.Join(dist, "index.html"): exportIndex,
	} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "secret.txt"), filepath.Join(dist, "link.txt")); err != nil {
		t.Fatal(err)
	}

	iss := authtest.NewIssuer(t)
	app, _ := newWebApp(t, webAppOptions{iss: iss, dist: os.DirFS(dist)})
	h := app.Handler()
	wantIndex(t, do(h, "GET", "/", nil), "GET /")

	token := bearer(validToken(iss, a16Resource, nil))
	for _, path := range []string{"/../secret.txt", "/%2e%2e/secret.txt", "/..%2fsecret.txt", "/link.txt"} {
		for _, caller := range []map[string]string{nil, token} {
			what := fmt.Sprintf("GET %s, caller %t", path, caller != nil)
			w := do(h, "GET", path, caller)
			wantProblem(t, w, nethttp.StatusNotFound, detailNoRoute, what)
			if strings.Contains(w.Body.String(), secret) {
				t.Errorf("%s: the answer holds the secret", what)
			}
		}
	}
}

// discardWriter counts the bytes it is given and keeps none.
type discardWriter struct {
	header nethttp.Header
	bytes  int
}

func (this *discardWriter) Header() nethttp.Header { return this.header }
func (this *discardWriter) WriteHeader(int)        {}
func (this *discardWriter) Write(b []byte) (int, error) {
	this.bytes += len(b)
	return len(b), nil
}

func TestV9NoCopy(t *testing.T) {
	const size = 5 << 20
	export := testExport()
	export["big.js"] = &fstest.MapFile{Data: bytes.Repeat([]byte("x"), size)}
	app, _ := newWebApp(t, webAppOptions{dist: export, log: &kvLogger{}})
	// the benchmark sends more requests than one address may
	limits := app.limits
	limits.AddressRate, limits.AddressBurst = 1_000_000, 1_000_000
	app.address = addressLimiter(limits, app.isWebApp)
	h := app.Handler()

	short := 0
	result := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			w := &discardWriter{header: nethttp.Header{}}
			h.ServeHTTP(w, httptest.NewRequest("GET", "/big.js", nil))
			if w.bytes != size {
				short++
			}
		}
	})
	if result.N == 0 || short != 0 {
		t.Fatalf("%d of %d answers did not hold the file", short, result.N)
	}
	if got := result.AllocedBytesPerOp(); got >= 102_400 {
		t.Errorf("a request allocates %d bytes, want under 102,400", got)
	}
}

func TestV10Dist(t *testing.T) {
	config := &pagesConfig{}
	calls, seen := 0, ""
	app, _ := newWebApp(t, webAppOptions{bare: true, config: config, routes: []interface{}{WebApp(func() fs.FS {
		calls++
		seen = config.Auth.ClientID
		return testExport()
	})}})
	h := app.Handler()
	wantIndex(t, do(h, "GET", "/", nil), "GET /")
	wantIndex(t, do(h, "GET", "/trips", nil), "GET /trips")
	if calls != 1 || seen != "client_TEST" {
		t.Errorf("dist ran %d times and read %q, want once and the value from local.yml", calls, seen)
	}
}

func TestV11ReservedPaths(t *testing.T) {
	four := []string{`^/v[0-9]+(/|$)`, `^/auth/`, `^/\.well-known/`, `^/health(/|$)`}
	webApp := WebApp(func() fs.FS { return testExport() })
	for _, row := range []struct {
		name   string
		routes []interface{}
		want   []string
	}{
		{"no routes", nil, four},
		{"app.WebApp", []interface{}{"/a", &getHitController{}, webApp}, four},
		{"with a connector", []interface{}{connectorEntry("/mcp"), webApp}, append(slices.Clone(four), `^/mcp(/|$)`)},
		{"a connector path with a variable, no app.WebApp", []interface{}{connectorEntry("/mcp/{id}")},
			append(slices.Clone(four), `^/mcp/\{id\}(/|$)`)},
	} {
		got := ReservedPaths(row.routes)
		if !slices.Equal(got, row.want) {
			t.Errorf("%s: %q, want %q", row.name, got, row.want)
		}
		for _, expr := range got {
			if _, err := regexp.Compile(expr); err != nil {
				t.Errorf("%s: %s: %v", row.name, expr, err)
			}
		}
	}
}

func TestS22Methods(t *testing.T) {
	iss := authtest.NewIssuer(t)
	app, _ := newWebApp(t, webAppOptions{iss: iss})
	h := app.Handler()
	token := bearer(validToken(iss, a16Resource, nil))
	for _, row := range []struct{ method, path string }{
		{"POST", "/auth/web/start"},
		{"GET", "/auth/signout"},
		{"GET", "/auth/signout-all"},
		{"DELETE", "/auth/session"},
	} {
		what := row.method + " " + row.path
		wantProblem(t, do(h, row.method, row.path, nil), nethttp.StatusUnauthorized, "authentication required", what)
		want405(t, do(h, row.method, row.path, token), what+" with a caller")
	}

	// The start needs no caller, the session routes do.
	w := do(h, "GET", "/auth/web/start?return=/trips/1", nil)
	expectStatus(t, w, nethttp.StatusSeeOther, "GET /auth/web/start")
	if got := w.Header().Get("Location"); got != "/signin?error=restart&return=%2Ftrips%2F1" {
		t.Errorf("GET /auth/web/start: Location = %q", got)
	}
	expectStatus(t, do(h, "GET", "/auth/session", nil), nethttp.StatusUnauthorized, "GET /auth/session")
}

func TestS22Connector(t *testing.T) {
	log := &kvLogger{}
	db := newSessionDB(t, log)
	iss := authtest.NewIssuer(t)
	app, _ := newWebApp(t, webAppOptions{iss: iss, db: db, log: log, routes: []interface{}{connectorEntry("/mcp")}})
	h := app.Handler()
	live := newSessionCookie(t, db, "user_01TEST", time.Now())
	db.Reset()

	for _, method := range []string{"POST", "GET", "DELETE"} {
		what := method + " with a session cookie on the connector"
		r := httptest.NewRequest(method, "/mcp", strings.NewReader(whoamiCall))
		for name, value := range live {
			r.Header.Set(name, value)
		}
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		wantProblem(t, w, nethttp.StatusUnauthorized, "authentication required", what)
		if got := w.Header().Get("Cache-Control"); got != "" {
			t.Errorf("%s: Cache-Control = %q, want today's answer with none", what, got)
		}
	}
	if got := db.Calls(""); got != 0 {
		t.Errorf("a session cookie on the connector: %d Postgres calls, want 0", got)
	}

	token := validToken(iss, a16Resource, nil)
	expectStatus(t, mcpPost(h, "/mcp", whoamiCall, token), nethttp.StatusOK, "a connector token on the connector")
	for _, caller := range []struct {
		name   string
		header map[string]string
		want   string
	}{
		{"a connector token", bearer(token), `{"subject":"user-1","email":""}`},
		{"a session cookie", live, `{"subject":"user_01TEST","email":"user_01TEST@example.test"}`},
	} {
		w := do(h, "GET", "/auth/session", caller.header)
		expectStatus(t, w, nethttp.StatusOK, caller.name)
		if got := strings.TrimSpace(w.Body.String()); got != caller.want {
			t.Errorf("GET /auth/session with %s = %s, want %s", caller.name, got, caller.want)
		}
	}
}

func TestS22Public(t *testing.T) {
	iss := authtest.NewIssuer(t)
	without, _ := newWebApp(t, webAppOptions{iss: iss, bare: true, noClientID: true})
	with, _ := newWebApp(t, webAppOptions{iss: iss})

	paths := append([]string{"/health"}, with.signIn.MetadataPaths()...)
	if len(paths) != 3 {
		t.Fatalf("paths = %q, want /health and two metadata paths", paths)
	}
	for _, method := range []string{"GET", "HEAD", "POST"} {
		for _, path := range paths {
			var got [2]*httptest.ResponseRecorder
			for i, app := range []*App{without, with} {
				got[i] = do(app.Handler(), method, path, map[string]string{"X-Request-Id": "same"})
			}
			what := method + " " + path
			if method == "GET" {
				expectStatus(t, got[1], nethttp.StatusOK, what)
			}
			if got[0].Code != got[1].Code || got[0].Body.String() != got[1].Body.String() ||
				!maps.EqualFunc(got[0].Header(), got[1].Header(), slices.Equal) {
				t.Errorf("%s: %d %v %q without the entry, %d %v %q with it", what,
					got[0].Code, got[0].Header(), got[0].Body, got[1].Code, got[1].Header(), got[1].Body)
			}
		}
	}
}
