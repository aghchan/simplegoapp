package app

import (
	"fmt"
	nethttp "net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/gorilla/mux"
)

const a16Resource = "https://a.example/v1/mcp"

// appHits counts calls to app handlers; controllers cannot hold a counter
// because injectFields fills every field.
var appHits atomic.Int32

func hit(w nethttp.ResponseWriter, r *nethttp.Request) {
	appHits.Add(1)
	w.WriteHeader(nethttp.StatusOK)
}

func hit418(w nethttp.ResponseWriter, r *nethttp.Request) {
	appHits.Add(1)
	w.WriteHeader(nethttp.StatusTeapot)
}

type postHitController struct{}

func (postHitController) POST(w pkghttp.ResponseWriter, r *pkghttp.Request) { hit(w, r) }

type getHitController struct{}

func (getHitController) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) { hit(w, r) }

type socketHitController struct{}

func (socketHitController) SOCKET(w pkghttp.ResponseWriter, r *pkghttp.Request) { hit(w, r) }

func specMount(mount func(router *Router)) interface{} {
	return Spec(&specCtrl{}, mount)
}

func metadataDocument(iss *authtest.Issuer, resource string) string {
	return `{"resource":"` + resource + `","authorization_servers":["` + iss.URL() + `"],"bearer_methods_supported":["header"]}`
}

func want405(t *testing.T, w *httptest.ResponseRecorder, what string) {
	t.Helper()
	expectStatus(t, w, 405, what)
	if ct := w.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("%s: Content-Type = %q", what, ct)
	}
	if code := problemCode(t, w); code != "method_not_allowed" {
		t.Errorf("%s: code = %q", what, code)
	}
	if allow := w.Header().Get("Allow"); allow != "" {
		t.Errorf("%s: Allow = %q, want none", what, allow)
	}
}

func TestA16PublicPathsNeverReachApp(t *testing.T) {
	rows := []struct {
		name    string
		routes  func() []interface{}
		prefix  string
		query   string
		header  map[string]string
		control func() (method, target string, header map[string]string)
		token   bool
		signIn  bool
		status  int
	}{
		{name: "slug POST", routes: func() []interface{} { return []interface{}{"/{slug}", &postHitController{}} },
			control: ctl("POST", "/other"), token: true, signIn: true, status: 200},
		{name: "slug SOCKET", routes: func() []interface{} { return []interface{}{"/{slug}", &socketHitController{}} },
			control: ctl("POST", "/other"), token: true, signIn: true, status: 200},
		{name: "two segments", routes: func() []interface{} { return []interface{}{"/{a}/{b}", &getHitController{}} },
			control: ctl("GET", "/x/y"), token: true, signIn: true, status: 200},
		{name: "health pair", routes: func() []interface{} { return []interface{}{"/health", &getHitController{}} },
			control: ctl("GET", "/health"), status: 200},
		{name: "prefix", routes: func() []interface{} {
			return []interface{}{specMount(func(r *Router) { r.PathPrefix("/").HandlerFunc(hit) })}
		}, control: ctl("GET", "/other"), token: true, signIn: true, status: 200},
		{name: "prefix subrouter", routes: func() []interface{} {
			return []interface{}{specMount(func(r *Router) { r.PathPrefix("/").Subrouter().HandleFunc("/{slug}", hit) })}
		}, control: ctl("GET", "/other"), token: true, signIn: true, status: 200},
		{name: "well-known rest", routes: func() []interface{} {
			return []interface{}{specMount(func(r *Router) { r.HandleFunc(wellKnown+"/{rest:.*}", hit) })}
		}, control: ctl("GET", wellKnown+"/other"), token: true, signIn: true, status: 200},
		{name: "health host", routes: func() []interface{} {
			return []interface{}{specMount(func(r *Router) { r.HandleFunc("/health", hit).Host("a.example") })}
		}, prefix: "http://a.example", control: ctl("GET", "http://a.example/health"), status: 200},
		{name: "health query", routes: func() []interface{} {
			return []interface{}{specMount(func(r *Router) { r.HandleFunc("/health", hit).Queries("x", "1") })}
		}, query: "?x=1", control: ctl("GET", "/health?x=1"), status: 200},
		{name: "health header", routes: func() []interface{} {
			return []interface{}{specMount(func(r *Router) { r.HandleFunc("/health", hit).Headers("X-A", "1") })}
		}, header: map[string]string{"X-A": "1"},
			control: func() (string, string, map[string]string) { return "GET", "/health", map[string]string{"X-A": "1"} },
			status:  200},
		{name: "host subrouter", routes: func() []interface{} {
			return []interface{}{specMount(func(r *Router) { r.Host("a.example").Subrouter().HandleFunc("/{slug}", hit) })}
		}, prefix: "http://a.example", control: ctl("GET", "http://a.example/x"), token: true, signIn: true, status: 200},
		{name: "matcher func", routes: func() []interface{} {
			return []interface{}{specMount(func(r *Router) {
				r.MatcherFunc(func(*nethttp.Request, *mux.RouteMatch) bool { return true }).HandlerFunc(hit)
			})}
		}, control: ctl("GET", "/other"), token: true, signIn: true, status: 200},
		{name: "418 handler", routes: func() []interface{} {
			return []interface{}{specMount(func(r *Router) { r.MethodNotAllowedHandler = nethttp.HandlerFunc(hit418) })}
		}, control: ctl("POST", "/health"), status: 418},
		{name: "head options", routes: func() []interface{} {
			return []interface{}{specMount(func(r *Router) { r.HandleFunc("/health", hit).Methods("HEAD", "OPTIONS") })}
		}, control: ctl("HEAD", "/health"), status: 200},
	}

	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			appHits.Store(0)
			iss := authtest.NewIssuer(t)
			h, _ := buildAppWithRoutes(t, iss, a16Resource, true, row.routes())
			want := metadataDocument(iss, a16Resource)

			for _, token := range []bool{false, true} {
				header := map[string]string{}
				for k, v := range row.header {
					header[k] = v
				}
				if token {
					header["Authorization"] = bearer(validToken(iss, a16Resource, nil))["Authorization"]
				}
				target := func(p string) string { return row.prefix + p + row.query }
				label := func(s string) string { return fmt.Sprintf("%s (token=%v)", s, token) }

				w := do(h, "GET", target("/health"), header)
				expectStatus(t, w, 200, label("GET /health"))
				if w.Body.Len() != 0 {
					t.Errorf("%s: body = %q, want empty", label("GET /health"), w.Body.String())
				}
				for _, p := range []string{wellKnown, wellKnown + "/v1/mcp"} {
					w := do(h, "GET", target(p), header)
					expectStatus(t, w, 200, label("GET "+p))
					if ct := w.Header().Get("Content-Type"); ct != "application/json" {
						t.Errorf("%s: Content-Type = %q", label("GET "+p), ct)
					}
					if w.Body.String() != want {
						t.Errorf("%s: body = %q", label("GET "+p), w.Body.String())
					}
				}
				for _, p := range []string{"/health", wellKnown, wellKnown + "/v1/mcp"} {
					want405(t, do(h, "POST", target(p), header), label("POST "+p))
				}
				want405(t, do(h, "HEAD", target("/health"), header), label("HEAD /health"))
				want405(t, do(h, "OPTIONS", target("/health"), header), label("OPTIONS /health"))
			}
			if n := appHits.Load(); n != 0 {
				t.Fatalf("app handlers ran %d times on public paths", n)
			}

			control := h
			if !row.signIn {
				control, _ = buildAppWithRoutes(t, authtest.NewIssuer(t), a16Resource, false, row.routes())
			}
			method, target, header := row.control()
			if row.token {
				header = map[string]string{"Authorization": bearer(validToken(iss, a16Resource, nil))["Authorization"]}
			}
			expectStatus(t, do(control, method, target, header), row.status, "control "+method+" "+target)
			if n := appHits.Load(); n != 1 {
				t.Errorf("control: app handlers ran %d times, want 1", n)
			}
		})
	}
}

func ctl(method, target string) func() (string, string, map[string]string) {
	return func() (string, string, map[string]string) { return method, target, map[string]string{} }
}

func TestA16EncodedPaths(t *testing.T) {
	iss := authtest.NewIssuer(t)
	slugPost := func() []interface{} { return []interface{}{"/{slug}", &postHitController{}} }
	encoded := func() []interface{} {
		return []interface{}{specMount(func(r *Router) {
			r.UseEncodedPath()
			r.HandleFunc("/{slug}", hit).Methods("POST")
		})}
	}

	appHits.Store(0)
	apps := []nethttp.Handler{}
	for _, routes := range []func() []interface{}{slugPost, encoded} {
		h, _ := buildAppWithRoutes(t, iss, a16Resource, true, routes())
		apps = append(apps, h)

		w := do(h, "GET", "/%68ealth", nil)
		expectStatus(t, w, 200, "GET /%68ealth")
		if w.Body.Len() != 0 {
			t.Errorf("GET /%%68ealth: body = %q, want empty", w.Body.String())
		}
		want405(t, do(h, "POST", "/%68ealth", nil), "POST /%68ealth")

		w = do(h, "GET", wellKnown+"%2F", nil)
		expectStatus(t, w, 401, "GET well-known %2F")
		if code := problemCode(t, w); code != "unauthorized" {
			t.Errorf("well-known %%2F: code = %q", code)
		}
	}
	if n := appHits.Load(); n != 0 {
		t.Fatalf("app handlers ran %d times on encoded public paths", n)
	}

	expectStatus(t, do(apps[1], "POST", "/other", bearer(validToken(iss, a16Resource, nil))), 200, "POST /other")
	if n := appHits.Load(); n != 1 {
		t.Errorf("app handlers ran %d times, want 1", n)
	}
}

func TestA16DispatchIsExact(t *testing.T) {
	appHits.Store(0)
	iss := authtest.NewIssuer(t)
	h, _ := buildAppWithRoutes(t, iss, a16Resource, true, []interface{}{
		"/healthz", &getHitController{},
		"/health/{x}", &getHitController{},
		specMount(func(r *Router) { r.HandleFunc("/.well-known/other", hit) }),
	})
	token := bearer(validToken(iss, a16Resource, nil))

	for _, p := range []string{"/healthz", "/health/a", "/.well-known/other"} {
		expectStatus(t, do(h, "GET", p, token), 200, p)
	}
	if n := appHits.Load(); n != 3 {
		t.Errorf("app handlers ran %d times, want 3", n)
	}
}

func TestA16RepoRouteShapes(t *testing.T) {
	iss := authtest.NewIssuer(t)
	h, _ := buildAppWithRoutes(t, iss, a16Resource, true, []interface{}{
		specMount(func(r *Router) {
			r.HandleFunc("/v1/orders", hit).Methods("GET")
			r.HandleFunc("/v1/orders", hit).Methods("POST")
			r.HandleFunc("/v1/orders/{orderId}", hit).Methods("GET")
		}),
		"/hello", &getHitController{},
		"/v1/socket", &socketHitController{},
	})
	token := bearer(validToken(iss, a16Resource, nil))

	cases := []struct {
		method, path string
		with         int
		code         string
	}{
		{"GET", "/v1/orders", 200, ""},
		{"GET", "/hello", 200, ""},
		{"GET", "/nope", 404, "not_found"},
		{"DELETE", "/hello", 405, "method_not_allowed"},
	}
	for _, c := range cases {
		expectStatus(t, do(h, c.method, c.path, nil), 401, c.method+" "+c.path+" without a token")
		w := do(h, c.method, c.path, token)
		expectStatus(t, w, c.with, c.method+" "+c.path+" with a token")
		if c.code != "" && problemCode(t, w) != c.code {
			t.Errorf("%s %s: code = %q, want %q", c.method, c.path, problemCode(t, w), c.code)
		}
	}
}

func TestA16WithoutSignIn(t *testing.T) {
	appHits.Store(0)
	h, _ := buildAppWithRoutes(t, authtest.NewIssuer(t), a16Resource, false, []interface{}{"/{slug}", &postHitController{}})

	expectStatus(t, do(h, "POST", "/health", nil), 200, "POST /health")
	if n := appHits.Load(); n != 1 {
		t.Errorf("app handlers ran %d times, want 1", n)
	}
	expectStatus(t, do(h, "GET", "/health", nil), 200, "GET /health")
}

type extraPathService struct{ auth.Service }

func (this extraPathService) PublicPaths() []string {
	return append(this.Service.PublicPaths(), "/extra")
}

func TestA16UnhandledPublicPathPanics(t *testing.T) {
	defer func() {
		got := recover()
		want := "public path /extra has no framework handler"
		if got != want {
			t.Fatalf("panic = %v, want %q", got, want)
		}
	}()
	buildAppWithServices(t, authtest.NewIssuer(t), a16Resource, nil, func(config map[string]interface{}, log logger.Logger) auth.Service {
		return extraPathService{auth.NewService(config, log, nil)}
	})
}
