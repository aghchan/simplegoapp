package app

import (
	"encoding/json"
	"fmt"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/postgres"
)

type recordingLogger struct {
	mu    sync.Mutex
	calls []string
}

func (this *recordingLogger) record(msg string, kvs ...interface{}) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.calls = append(this.calls, fmt.Sprint(append([]interface{}{msg}, kvs...)...))
}

func (this *recordingLogger) Info(msg string, kvs ...interface{})  { this.record(msg, kvs...) }
func (this *recordingLogger) Warn(msg string, kvs ...interface{})  { this.record(msg, kvs...) }
func (this *recordingLogger) Error(msg string, kvs ...interface{}) { this.record(msg, kvs...) }
func (this *recordingLogger) Fatal(msg string, kvs ...interface{}) { this.record(msg, kvs...) }

func (this *recordingLogger) count(msg string) int {
	n := 0
	for _, line := range this.lines() {
		if strings.Contains(line, msg) {
			n++
		}
	}
	return n
}

func (this *recordingLogger) lines() []string {
	this.mu.Lock()
	defer this.mu.Unlock()
	return append([]string(nil), this.calls...)
}

type fakePostgres struct{ postgres.Service }

func (fakePostgres) RunMigrations([]interface{}) {}

type signInConfig struct {
	Auth struct {
		Provider string `yaml:"provider" config:"auth_provider"`
		Issuer   string `yaml:"issuer" config:"auth_issuer"`
		Resource string `yaml:"resource" config:"auth_resource"`
		JWKSURL  string `yaml:"jwks_url" config:"auth_jwks_url"`
	} `yaml:"auth"`
}

// The controllers report what they saw through headers: injection fills every
// field, and a verb method must have a value receiver.
func reportIdentity(w nethttp.ResponseWriter, r *nethttp.Request) {
	id, ok := auth.FromContext(r.Context())
	w.Header().Set("X-Identity-Ok", fmt.Sprint(ok))
	w.Header().Set("X-Identity-Subject", id.Subject)
	w.WriteHeader(nethttp.StatusOK)
}

type pairController struct{}

func (pairController) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) { reportIdentity(w, r) }

type specCtrl struct{}

func (specCtrl) list(w nethttp.ResponseWriter, r *nethttp.Request) { reportIdentity(w, r) }

func newSignInApp(t *testing.T, resource string, signIn bool) (nethttp.Handler, *recordingLogger, *authtest.Issuer) {
	t.Helper()
	iss := authtest.NewIssuer(t)
	handler, rec := buildApp(t, iss, resource, signIn)
	return handler, rec, iss
}

func buildApp(t *testing.T, iss *authtest.Issuer, resource string, signIn bool) (nethttp.Handler, *recordingLogger) {
	t.Helper()
	sc := &specCtrl{}
	routes := []interface{}{
		"/pair", &pairController{},
		Spec(sc, func(router *Router) {
			router.HandleFunc("/v1/things", sc.list).Methods(nethttp.MethodGet)
		}),
	}
	return buildAppWithRoutes(t, iss, resource, signIn, routes)
}

func buildAppWithRoutes(t *testing.T, iss *authtest.Issuer, resource string, signIn bool, routes []interface{}) (nethttp.Handler, *recordingLogger) {
	t.Helper()
	var services []interface{}
	if signIn {
		services = append(services, auth.NewService)
	}
	return buildAppWithServices(t, iss, resource, routes, services...)
}

func buildAppWithServices(t *testing.T, iss *authtest.Issuer, resource string, routes []interface{}, services ...interface{}) (nethttp.Handler, *recordingLogger) {
	t.Helper()
	t.Setenv("ENV", "")
	t.Chdir(t.TempDir())

	yml := fmt.Sprintf("auth:\n  provider: workos\n  issuer: %q\n  resource: %q\n", iss.URL(), resource)
	if err := os.WriteFile("local.yml", []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}

	rec := &recordingLogger{}
	orig := newLogger
	newLogger = func() logger.Logger { return rec }
	t.Cleanup(func() { newLogger = orig })

	all := append([]interface{}{func() postgres.Service { return fakePostgres{} }}, services...)

	return NewApp("localhost", 8080, routes, all, nil, &signInConfig{}).Handler(), rec
}

func do(h nethttp.Handler, method, target string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

func validToken(iss *authtest.Issuer, resource string, extra map[string]any) string {
	claims := iss.Claims("user-1", resource, time.Now())
	for k, v := range extra {
		claims[k] = v
	}
	return iss.Token("RS256", claims)
}

func problemCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not a problem: %q: %v", w.Body.String(), err)
	}
	return body.Code
}

func expectStatus(t *testing.T, w *httptest.ResponseRecorder, want int, what string) {
	t.Helper()
	if w.Code != want {
		t.Errorf("%s: status = %d, want %d (body %q)", what, w.Code, want, w.Body.String())
	}
}

const wellKnown = "/.well-known/oauth-protected-resource"

func TestA11PublicPaths(t *testing.T) {
	resource := "https://a.example:8443/v1/mcp"
	h, _, iss := newSignInApp(t, resource, true)

	for _, p := range []string{"/health", "/health?x=1"} {
		expectStatus(t, do(h, "GET", p, nil), 200, p)
	}

	want := `{"resource":"https://a.example:8443/v1/mcp","authorization_servers":["` + iss.URL() + `"],"bearer_methods_supported":["header"]}`
	for _, p := range []string{wellKnown, wellKnown + "/v1/mcp"} {
		w := do(h, "GET", p, nil)
		expectStatus(t, w, 200, p)
		if ct := w.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("%s: Content-Type = %q", p, ct)
		}
		t.Log(w.Body.String())
		if w.Body.String() != want {
			t.Errorf("%s: body = %q, want %q", p, w.Body.String(), want)
		}
	}

	for _, p := range []string{"/health/", "/HEALTH", "/healthz", "/x/../health", wellKnown + "/"} {
		expectStatus(t, do(h, "GET", p, nil), 401, p)
	}

	w := do(h, "POST", wellKnown, nil)
	expectStatus(t, w, 405, "POST metadata")
	if code := problemCode(t, w); code != "method_not_allowed" {
		t.Errorf("POST metadata code = %q", code)
	}
}

func TestA11PublicPathsCopy(t *testing.T) {
	resource := "https://a.example/v1/mcp"
	iss := authtest.NewIssuer(t)
	svc := auth.NewService(iss.Config(resource), logger.NewService(), nil)

	p := svc.PublicPaths()
	p[0] = "/x"
	_ = append(p, "/y")

	want := []string{"/health", wellKnown, wellKnown + "/v1/mcp"}
	if got := svc.PublicPaths(); !reflect.DeepEqual(got, want) {
		t.Fatalf("PublicPaths = %v, want %v", got, want)
	}

	guarded := svc.Middleware()(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		w.WriteHeader(nethttp.StatusOK)
	}))
	expectStatus(t, do(guarded, "GET", "/health", nil), 200, "middleware /health")
	expectStatus(t, do(guarded, "GET", "/x", nil), 401, "middleware /x")

	h, _ := buildAppWithServices(t, iss, resource, []interface{}{"/pair", &pairController{}}, func() auth.Service { return svc })
	expectStatus(t, do(h, "GET", "/health", nil), 200, "app /health")
	expectStatus(t, do(h, "GET", "/x", nil), 401, "app /x")
	expectStatus(t, do(h, "GET", "/y", nil), 401, "app /y")
}

func TestA11MetadataPathsPerResource(t *testing.T) {
	rows := []struct {
		resource  string
		served    []string
		notServed string
		metadata  string
	}{
		{"https://a.example", []string{wellKnown}, wellKnown + "/v1/mcp", "https://a.example" + wellKnown},
		{"https://a.example/", []string{wellKnown}, wellKnown + "/v1/mcp", "https://a.example" + wellKnown},
		{"https://a.example:8443/v1/mcp", []string{wellKnown, wellKnown + "/v1/mcp"}, "", "https://a.example:8443" + wellKnown + "/v1/mcp"},
	}

	for _, row := range rows {
		t.Run(row.resource, func(t *testing.T) {
			h, _, _ := newSignInApp(t, row.resource, true)

			for _, p := range row.served {
				expectStatus(t, do(h, "GET", p, nil), 200, p)
			}
			if row.notServed != "" {
				expectStatus(t, do(h, "GET", row.notServed, nil), 401, row.notServed)
			}

			w := do(h, "GET", "/pair", nil)
			expectStatus(t, w, 401, "/pair")
			wantHeader := `Bearer resource_metadata="` + row.metadata + `"`
			if got := w.Header().Get("WWW-Authenticate"); got != wantHeader {
				t.Errorf("WWW-Authenticate = %q, want %q", got, wantHeader)
			}
		})
	}
}

func TestA12DefaultDeny(t *testing.T) {
	resource := "https://a.example/v1/mcp"
	h, _, iss := newSignInApp(t, resource, true)
	token := bearer(validToken(iss, resource, nil))

	cases := []struct {
		method, path string
		without      int
		with         int
		code         string
	}{
		{"GET", "/v1/things", 401, 200, ""},
		{"GET", "/pair", 401, 200, ""},
		{"GET", "/nope", 401, 404, "not_found"},
		{"DELETE", "/pair", 401, 405, "method_not_allowed"},
	}
	for _, c := range cases {
		expectStatus(t, do(h, c.method, c.path, nil), c.without, c.method+" "+c.path+" without a token")

		w := do(h, c.method, c.path, token)
		expectStatus(t, w, c.with, c.method+" "+c.path+" with a token")
		if c.with == 200 && w.Header().Get("X-Identity-Subject") != "user-1" {
			t.Errorf("%s %s: X-Identity-Subject = %q, want user-1", c.method, c.path, w.Header().Get("X-Identity-Subject"))
		}
		if c.code != "" && problemCode(t, w) != c.code {
			t.Errorf("%s %s: code = %q, want %q", c.method, c.path, problemCode(t, w), c.code)
		}
	}

	w := do(h, "OPTIONS", "/v1/things", map[string]string{
		"Origin":                        "https://client.example",
		"Access-Control-Request-Method": "POST",
	})
	expectStatus(t, w, 204, "preflight without a token")
}

func passThrough(next nethttp.Handler) nethttp.Handler { return next }

func TestA14HookAndSignInPanics(t *testing.T) {
	t.Cleanup(func() { pkghttp.SetAuthMiddleware(nil) })
	pkghttp.SetAuthMiddleware(passThrough)

	defer func() {
		got := recover()
		want := "auth.NewService and SetAuthMiddleware are both set; use one"
		if got != want {
			t.Fatalf("panic = %v, want %q", got, want)
		}
	}()
	newSignInApp(t, "https://a.example", true)
}

func TestA14HookWithoutSignInRuns(t *testing.T) {
	t.Cleanup(func() { pkghttp.SetAuthMiddleware(nil) })
	pkghttp.SetAuthMiddleware(func(next nethttp.Handler) nethttp.Handler {
		return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
			w.Header().Set("X-Hook", "ran")
			next.ServeHTTP(w, r)
		})
	})

	h, _, _ := newSignInApp(t, "https://a.example", false)
	w := do(h, "GET", "/pair", nil)
	expectStatus(t, w, 200, "/pair")
	if w.Header().Get("X-Hook") != "ran" {
		t.Error("the SetAuthMiddleware hook did not run")
	}
}

func TestA14ClearedHookAllowsSignIn(t *testing.T) {
	t.Cleanup(func() { pkghttp.SetAuthMiddleware(nil) })
	pkghttp.SetAuthMiddleware(passThrough)
	pkghttp.SetAuthMiddleware(nil)
	if pkghttp.HasAuthMiddleware() {
		t.Fatal("hook still set after SetAuthMiddleware(nil)")
	}

	h, _, _ := newSignInApp(t, "https://a.example", true)
	expectStatus(t, do(h, "GET", "/pair", nil), 401, "/pair")
}

func TestA15NoSignInLogsOnce(t *testing.T) {
	h, rec, _ := newSignInApp(t, "https://a.example", false)

	w := do(h, "GET", "/pair", nil)
	expectStatus(t, w, 200, "/pair")
	if w.Header().Get("X-Identity-Ok") != "false" {
		t.Errorf("handler saw an identity: %q", w.Header().Get("X-Identity-Ok"))
	}
	if n := rec.count("auth: not registered, every route is public"); n != 1 {
		t.Errorf("not-registered line logged %d times, want 1", n)
	}
}

func TestC1AppWithoutSignInUnchanged(t *testing.T) {
	h, _, _ := newSignInApp(t, "https://a.example", false)

	for _, p := range []string{"/health", "/pair", "/v1/things"} {
		w := do(h, "GET", p, nil)
		expectStatus(t, w, 200, p)
		if v := w.Header().Get("WWW-Authenticate"); v != "" {
			t.Errorf("%s: unexpected WWW-Authenticate %q", p, v)
		}
	}
}

func TestL1NoTokenInLogsOrBodies(t *testing.T) {
	const (
		markerClaim  = "L1MARKERCLAIM"
		markerToken  = "L1MARKERTOKEN"
		markerHeader = "L1MARKERHEADER"
	)
	resource := "https://a.example/v1/mcp"

	var bodies []string
	var secrets []string
	collect := func(token string, w *httptest.ResponseRecorder) {
		bodies = append(bodies, w.Body.String())
		secrets = append(secrets, token, strings.Split(token, ".")[1])
	}

	h, rec, iss := newSignInApp(t, resource, true)
	good := validToken(iss, resource, map[string]any{"note": markerClaim})
	w := do(h, "GET", "/pair", bearer(good))
	expectStatus(t, w, 200, "valid token")
	collect(good, w)

	w = do(h, "GET", "/pair", bearer(markerToken))
	expectStatus(t, w, 401, "bad token")
	bodies = append(bodies, w.Body.String())
	w = do(h, "GET", "/pair", map[string]string{"Authorization": markerHeader})
	expectStatus(t, w, 401, "bad header")
	bodies = append(bodies, w.Body.String())

	down := authtest.NewIssuer(t)
	h2, rec2 := buildApp(t, down, resource, true)
	down.Down()
	downToken := validToken(down, resource, map[string]any{"note": markerClaim})
	w = do(h2, "GET", "/pair", bearer(downToken))
	expectStatus(t, w, 503, "issuer down")
	collect(downToken, w)

	if len(rec.lines()) == 0 {
		t.Error("the first app's logger captured nothing, so the log check proves nothing")
	}
	if rec2.count("fetching key set") == 0 {
		t.Error("the 503 path never logged a key-set fetch failure, so it was not exercised")
	}

	logs := append(rec.lines(), rec2.lines()...)
	for _, text := range append(logs, bodies...) {
		for _, secret := range append([]string{markerClaim, markerToken, markerHeader}, secrets...) {
			if strings.Contains(text, secret) {
				t.Errorf("%q leaked into %q", secret, text)
			}
		}
	}
}

func TestA11MetadataPathsExact(t *testing.T) {
	rows := []struct {
		resource string
		served   []string
		notFound string
		suffix   string
	}{
		{"https://a.example/v1//mcp", []string{wellKnown + "/v1//mcp"}, wellKnown + "/v1/mcp", ""},
		{"https://a.example/v1/{x", []string{wellKnown + "/v1/{x"}, "", ""},
		{"https://a.example/v1/a%20b", []string{wellKnown + "/v1/a%20b"}, "", `/v1/a%20b"`},
		{"https://a.example/v1/a%2Fb", []string{wellKnown + "/v1/a%2Fb", wellKnown + "/v1/a/b"}, "", `/v1/a%2Fb"`},
	}

	for _, row := range rows {
		t.Run(row.resource, func(t *testing.T) {
			h, _, iss := newSignInApp(t, row.resource, true)
			want := `{"resource":"` + row.resource + `","authorization_servers":["` + iss.URL() + `"],"bearer_methods_supported":["header"]}`

			for _, p := range row.served {
				w := do(h, "GET", p, nil)
				expectStatus(t, w, 200, p)
				if ct := w.Header().Get("Content-Type"); ct != "application/json" {
					t.Errorf("%s: Content-Type = %q", p, ct)
				}
				if w.Body.String() != want {
					t.Errorf("%s: body = %q, want %q", p, w.Body.String(), want)
				}
			}
			if row.notFound != "" {
				expectStatus(t, do(h, "GET", row.notFound, nil), 401, row.notFound)
			}
			if row.suffix != "" {
				got := do(h, "GET", "/pair", nil).Header().Get("WWW-Authenticate")
				if !strings.HasSuffix(got, row.suffix) {
					t.Errorf("WWW-Authenticate = %q, want suffix %q", got, row.suffix)
				}
			}
		})
	}
}

func TestA11DispatchEdgeRequests(t *testing.T) {
	resource := "https://a.example/v1/mcp"
	h, _, iss := newSignInApp(t, resource, true)
	want := `{"resource":"` + resource + `","authorization_servers":["` + iss.URL() + `"],"bearer_methods_supported":["header"]}`

	w := do(h, "GET", wellKnown+"/v1/mcp?x=1", nil)
	expectStatus(t, w, 200, "metadata with a query")
	if w.Body.String() != want {
		t.Errorf("metadata with a query: body = %q", w.Body.String())
	}

	junk := bearer("junk")
	w = do(h, "GET", "/health", junk)
	expectStatus(t, w, 200, "/health with a junk token")
	if w.Body.Len() != 0 {
		t.Errorf("/health body = %q, want empty", w.Body.String())
	}
	w = do(h, "GET", wellKnown, junk)
	expectStatus(t, w, 200, "metadata with a junk token")
	if w.Body.String() != want {
		t.Errorf("metadata with a junk token: body = %q", w.Body.String())
	}

	w = do(h, "OPTIONS", wellKnown, map[string]string{
		"Origin":                        "https://client.example",
		"Access-Control-Request-Method": "GET",
	})
	expectStatus(t, w, 204, "preflight on metadata")
}

func TestL1RequestIDMarkers(t *testing.T) {
	resource := "https://a.example/v1/mcp"
	long := strings.Repeat("LONGMARKER", 7)[:65]
	short := "SHORT:MARKER"
	idRe := regexp.MustCompile(`^[0-9a-f]{16}$`)

	good, goodRec, iss := newSignInApp(t, resource, true)
	token := validToken(iss, resource, nil)

	down := authtest.NewIssuer(t)
	downH, downRec := buildApp(t, down, resource, true)
	down.Down()
	downToken := validToken(down, resource, nil)

	type call struct {
		name   string
		h      nethttp.Handler
		auth   map[string]string
		status int
	}
	calls := []call{
		{"200", good, bearer(token), 200},
		{"401", good, bearer("not-a-token"), 401},
		{"503", downH, bearer(downToken), 503},
	}
	for _, c := range calls {
		for _, marker := range []string{long, short} {
			hdr := map[string]string{"X-Request-Id": marker}
			for k, v := range c.auth {
				hdr[k] = v
			}
			w := do(c.h, "GET", "/pair", hdr)
			expectStatus(t, w, c.status, c.name+" "+marker)
			if id := w.Header().Get("X-Request-Id"); !idRe.MatchString(id) {
				t.Errorf("%s %q: response X-Request-Id %q, want 16 hex digits", c.name, marker, id)
			}
			if strings.Contains(w.Body.String(), marker) {
				t.Errorf("%s: marker %q in body", c.name, marker)
			}
			for k, vs := range w.Header() {
				for _, v := range vs {
					if strings.Contains(v, marker) {
						t.Errorf("%s: marker %q in header %s", c.name, marker, k)
					}
				}
			}
		}
	}
	for _, line := range append(goodRec.lines(), downRec.lines()...) {
		if strings.Contains(line, long) || strings.Contains(line, short) {
			t.Errorf("marker in log line %q", line)
		}
	}

	for _, id := range []string{"abc-123_X.y", strings.Repeat("a", 64)} {
		hdr := bearer(token)
		hdr["X-Request-Id"] = id
		w := do(good, "GET", "/pair", hdr)
		expectStatus(t, w, 200, "control "+id)
		if got := w.Header().Get("X-Request-Id"); got != id {
			t.Errorf("control %q: response header %q", id, got)
		}
		found := false
		for _, line := range goodRec.lines() {
			if strings.HasPrefix(line, "request") && strings.HasSuffix(line, id) {
				found = true
			}
		}
		if !found {
			t.Errorf("control %q: no request line ends with its request_id", id)
		}
	}
}
