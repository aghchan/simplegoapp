package app

import (
	"maps"
	nethttp "net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

func TestN8AppSignInMistakes(t *testing.T) {
	const (
		noEntry   = "auth_client_id is set but the routes have no app.WebSignIn entry"
		noSession = "app.AppSignIn requires &auth.Session{} in the models"
		noHandoff = "app.AppSignIn requires &auth.Handoff{} in the models"
	)
	type row struct {
		name string
		opts webAppOptions
		want string
	}
	rows := []row{
		{"two entries", webAppOptions{bare: true, routes: []interface{}{AppSignIn()}}, "app.AppSignIn is registered twice"},
		{"no auth.NewService", webAppOptions{bare: true, noService: true},
			"app.AppSignIn requires auth.NewService in the service list"},
		{"no auth_client_id", webAppOptions{bare: true, noClientID: true},
			"app.AppSignIn requires auth_client_id: web sign-in is off"},
		{"no address", webAppOptions{bare: true, noRedirect: true}, "app.AppSignIn requires auth_app_redirect_uri"},
		{"no address, with app.WebApp", webAppOptions{noRedirect: true}, "app.AppSignIn requires auth_app_redirect_uri"},
		{"no session model", webAppOptions{bare: true, models: []interface{}{&auth.Handoff{}}}, noSession},
		{"no handoff model", webAppOptions{bare: true, models: []interface{}{nil, &auth.Session{}}}, noHandoff},
		{"no handoff model, with app.WebApp", webAppOptions{models: []interface{}{&auth.Session{}}}, noHandoff},
		{"a connector path with a variable", webAppOptions{bare: true, routes: []interface{}{connectorEntry("/mcp/{id}")}},
			"app.AppSignIn needs a fixed app.MCP path: /mcp/{id} holds a variable"},
		{"a connector path with a variable, with app.WebApp", webAppOptions{routes: []interface{}{connectorEntry("/mcp/{id}")}},
			"app.WebApp needs a fixed app.MCP path: /mcp/{id} holds a variable"},
		{"a page and no web entry", webAppOptions{bare: true, routes: []interface{}{Page("/about", &aboutPage{})}}, noEntry},
		{"StrictSlash", webAppOptions{bare: true, routes: []interface{}{specMount(strict(get("/orders/")))}},
			strictRefused + `^/orders[/]?$`},
		{"POST /auth/web/callback in a subrouter, with app.WebSignIn", webAppOptions{bare: true, routes: []interface{}{
			specMount(func(r *Router) {
				s := r.PathPrefix("/auth").Subrouter()
				post("/web/callback")(s)
				get("/x")(s)
			}),
			WebSignIn(&pmResult{}),
		}}, callbackTaken},
	}
	for _, path := range []string{
		"/auth/app/start", "/auth/app/callback", "/auth/app/token",
		"/auth/session", "/auth/signout", "/auth/signout-all",
	} {
		want := path + " is already answered by a route on the router"
		rows = append(rows,
			row{"GET " + path, webAppOptions{bare: true, routes: []interface{}{specMount(get(path))}}, want},
			row{"POST " + path, webAppOptions{bare: true, routes: []interface{}{specMount(post(path))}}, want},
		)
	}

	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			db := &countingPostgres{}
			r.opts.phone, r.opts.db = true, db
			if got := panicOf(func() { newWebApp(t, r.opts) }); got != r.want {
				t.Fatalf("panic = %#v, want %q", got, r.want)
			}
			if db.migrations != 0 {
				t.Errorf("%d migrations ran before the panic", db.migrations)
			}
		})
	}
}

func TestN8AppSignInStarts(t *testing.T) {
	about := func() interface{} { return Page("/about", &aboutPage{}) }
	for _, tt := range []struct {
		name string
		opts webAppOptions
	}{
		{"alone", webAppOptions{bare: true}},
		{"a page and app.WebSignIn", webAppOptions{bare: true, routes: []interface{}{about(), WebSignIn(&pmResult{})}}},
		{"a page and app.WebApp", webAppOptions{routes: []interface{}{about()}}},
		{"a route on /signin", webAppOptions{bare: true, routes: []interface{}{specMount(get("/signin"))}}},
		{"values of the models", webAppOptions{bare: true, models: []interface{}{auth.Session{}, auth.Handoff{}}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := &countingPostgres{}
			tt.opts.phone, tt.opts.db = true, db
			newWebApp(t, tt.opts)
			if db.migrations != 1 {
				t.Errorf("%d migrations ran, want 1", db.migrations)
			}
		})
	}
}

// wantConnectorOnly requires the connector at /mcp to refuse a caller's session,
// sent as header, with detail and as an app without sessions would, and to run
// no statement for it.
func wantConnectorOnly(t *testing.T, bed *webAppBed, header map[string]string, detail, caller string) {
	t.Helper()
	bed.db.Reset()
	for _, method := range []string{"POST", "GET", "DELETE"} {
		what := method + " /mcp with " + caller
		r := httptest.NewRequest(method, "/mcp", strings.NewReader(whoamiCall))
		for name, value := range header {
			r.Header.Set(name, value)
		}
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		bed.h.ServeHTTP(w, r)
		wantProblem(t, w, nethttp.StatusUnauthorized, detail, what)
		if got, has := w.Header()["Cache-Control"]; has {
			t.Errorf("%s: Cache-Control = %q, want none", what, got)
		}
	}
	if got := bed.db.Calls(""); got != 0 {
		t.Errorf("%s on the connector: %d Postgres calls, want 0", caller, got)
	}
}

// wantConnectorServes requires the connector at /mcp to answer its own token.
func wantConnectorServes(t *testing.T, bed *webAppBed) {
	t.Helper()
	w := mcpPost(bed.h, "/mcp", whoamiCall, validToken(bed.iss, a16Resource, nil))
	expectStatus(t, w, nethttp.StatusOK, "a connector token on the connector")
	if got := string(decodeToolResult(t, w).Structured); got != `{"subject":"user-1"}` {
		t.Errorf("whoami = %s", got)
	}
}

func TestN11Connector(t *testing.T) {
	bed := newWebAppBed(t)
	bed.build(t, webAppOptions{bare: true, phone: true, routes: []interface{}{meRoute(), connectorEntry("/mcp")}})
	phone := newBrowser(nil)
	phone.token = bed.phoneSignIn(t)

	wantConnectorOnly(t, bed, bearer(phone.token), "invalid token", "a phone's token")
	wantConnectorServes(t, bed)
	bed.wantMe(t, phone, "a phone's token")
}

func TestS22PhoneConnector(t *testing.T) {
	bed := newWebAppBed(t)
	bed.build(t, webAppOptions{phone: true, routes: []interface{}{meRoute(), connectorEntry("/mcp")}})
	wantLocation(t, bed.signIn(t, bed.b, "/auth/web/start?return=/"), "/")
	phone := newBrowser(nil)
	phone.token = bed.phoneSignIn(t)

	wantConnectorOnly(t, bed, sessionCookieHeader(bed.b.cookies[sessionCookie]), "authentication required", "a session cookie")
	wantConnectorOnly(t, bed, bearer(phone.token), "invalid token", "a phone's token")
	wantConnectorServes(t, bed)

	web, app := bed.fetch(bed.b, "GET", "/auth/session"), bed.fetch(phone, "GET", "/auth/session")
	expectStatus(t, web, nethttp.StatusOK, "GET /auth/session with a cookie")
	expectStatus(t, app, nethttp.StatusOK, "GET /auth/session with a phone's token")
	want := `{"subject":"` + bedUser + `","email":"` + bedEmail + `"}`
	if got := strings.TrimSpace(web.Body.String()); got != want || web.Body.String() != app.Body.String() {
		t.Errorf("GET /auth/session = %q with a cookie, %q with a phone's token, want %s from both", web.Body, app.Body, want)
	}
}

func TestS22PhoneMethods(t *testing.T) {
	iss := authtest.NewIssuer(t)
	app, _ := newWebApp(t, webAppOptions{iss: iss, bare: true, phone: true})
	h := app.Handler()
	token := bearer(validToken(iss, a16Resource, nil))
	for _, row := range []struct{ method, path string }{
		{"POST", "/auth/app/start"},
		{"POST", "/auth/app/callback"},
		{"GET", "/auth/app/token"},
		{"GET", "/auth/signout"},
		{"DELETE", "/auth/session"},
	} {
		what := row.method + " " + row.path
		wantProblem(t, do(h, row.method, row.path, nil), nethttp.StatusUnauthorized, "authentication required", what)
		want405(t, do(h, row.method, row.path, token), what+" with a caller")
	}

	for _, row := range []struct {
		method, path string
		status       int
		location     string
	}{
		{"GET", "/auth/app/start", nethttp.StatusSeeOther, phoneReturn + "?error=invalid_request"},
		{"GET", "/auth/app/callback", nethttp.StatusSeeOther, phoneReturn + "?error=expired"},
		{"POST", "/auth/app/token", nethttp.StatusUnsupportedMediaType, ""},
	} {
		w := do(h, row.method, row.path, nil)
		expectStatus(t, w, row.status, row.method+" "+row.path)
		if got := w.Header().Get("Location"); got != row.location {
			t.Errorf("%s %s: Location = %q, want %q", row.method, row.path, got, row.location)
		}
		for _, method := range []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
			if got, want := app.isPublic(httptest.NewRequest(method, row.path, nil)), method == row.method; got != want {
				t.Errorf("%s %s: public = %t, want %t", method, row.path, got, want)
			}
		}
	}
}

func TestN9Mounts(t *testing.T) {
	iss := authtest.NewIssuer(t)
	token := bearer(validToken(iss, a16Resource, nil))
	for _, tt := range []struct {
		name string
		opts webAppOptions
		rows [][2]string
	}{
		{"app.AppSignIn alone", webAppOptions{bare: true, phone: true},
			[][2]string{{"GET", "/auth/web/start"}, {"GET", "/auth/web/callback"}, {"GET", "/trips"}}},
		{"app.WebApp alone", webAppOptions{},
			[][2]string{{"GET", "/auth/app/start"}, {"GET", "/auth/app/callback"}, {"POST", "/auth/app/token"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.opts.iss = iss
			app, _ := newWebApp(t, tt.opts)
			h := app.Handler()
			for _, row := range tt.rows {
				what := row[0] + " " + row[1]
				wantProblem(t, do(h, row[0], row[1], nil), nethttp.StatusUnauthorized, "authentication required", what)
				wantProblem(t, do(h, row[0], row[1], token), nethttp.StatusNotFound, detailNoRoute, what+" with a caller")
			}
		})
	}
}

func TestS22PhonePublic(t *testing.T) {
	iss := authtest.NewIssuer(t)
	without, _ := newWebApp(t, webAppOptions{iss: iss, bare: true, noClientID: true})
	with, _ := newWebApp(t, webAppOptions{iss: iss, bare: true, phone: true})

	paths := append([]string{"/health"}, with.signIn.MetadataPaths()...)
	if len(paths) != 3 {
		t.Fatalf("paths = %q, want /health and two metadata paths", paths)
	}
	for _, method := range []string{"GET", "HEAD", "POST"} {
		for _, path := range paths {
			what, header := method+" "+path, map[string]string{"X-Request-Id": "same"}
			plain, phone := do(without.Handler(), method, path, header), do(with.Handler(), method, path, header)
			if method == "GET" {
				expectStatus(t, phone, nethttp.StatusOK, what)
			}
			if plain.Code != phone.Code || plain.Body.String() != phone.Body.String() ||
				!maps.EqualFunc(plain.Header(), phone.Header(), slices.Equal) {
				t.Errorf("%s: %d %v %q without the entry, %d %v %q with it", what,
					plain.Code, plain.Header(), plain.Body, phone.Code, phone.Header(), phone.Body)
			}
		}
	}
}
