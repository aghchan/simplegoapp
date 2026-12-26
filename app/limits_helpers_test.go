package app

import (
	"encoding/json"
	"fmt"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/postgres"
)

// limitsConfig is pagesConfig's auth section and every limit key, the numbers
// as int.
type limitsConfig struct {
	Auth struct {
		Provider      string `yaml:"provider" config:"auth_provider"`
		Issuer        string `yaml:"issuer" config:"auth_issuer"`
		Resource      string `yaml:"resource" config:"auth_resource"`
		JWKSURL       string `yaml:"jwks_url" config:"auth_jwks_url"`
		ClientID      string `yaml:"client_id" config:"auth_client_id"`
		APIKey        string `yaml:"api_key" config:"auth_api_key"`
		WebSecret     string `yaml:"web_secret" config:"auth_web_secret"`
		WorkOSBaseURL string `yaml:"workos_base_url" config:"auth_workos_base_url"`
	} `yaml:"auth"`
	Limits struct {
		ClientIPHeader  string `yaml:"client_ip_header" config:"limit_client_ip_header"`
		Connections     int    `yaml:"connections" config:"limit_connections"`
		HeaderBytes     int    `yaml:"header_bytes" config:"limit_header_bytes"`
		HeaderSeconds   int    `yaml:"header_seconds" config:"limit_header_seconds"`
		IdleSeconds     int    `yaml:"idle_seconds" config:"limit_idle_seconds"`
		BodyBytes       int    `yaml:"body_bytes" config:"limit_body_bytes"`
		ResponseBytes   int    `yaml:"response_bytes" config:"limit_response_bytes"`
		InFlight        int    `yaml:"in_flight" config:"limit_in_flight"`
		AddressInFlight int    `yaml:"address_in_flight" config:"limit_address_in_flight"`
		AddressRate     int    `yaml:"address_rate" config:"limit_address_rate"`
		AddressBurst    int    `yaml:"address_burst" config:"limit_address_burst"`
		SubjectInFlight int    `yaml:"subject_in_flight" config:"limit_subject_in_flight"`
		SubjectRate     int    `yaml:"subject_rate" config:"limit_subject_rate"`
		SubjectBurst    int    `yaml:"subject_burst" config:"limit_subject_burst"`
		ShutdownSeconds int    `yaml:"shutdown_seconds" config:"limit_shutdown_seconds"`
	} `yaml:"limits"`
}

// addressHeader is the header the test apps name; headerNamed is its line for
// limitsOptions.limits.
const (
	addressHeader = "X-Test-IP"
	headerNamed   = "  client_ip_header: " + addressHeader + "\n"
)

type limitsOptions struct {
	limits     string // YAML under "limits:", for example "  address_in_flight: 2\n"
	config     interface{}
	iss        *authtest.Issuer
	web        *webSettings
	routes     []interface{}
	services   []interface{}
	production bool          // ENV=PRODUCTION and config.yml
	log        logger.Logger // nil: a kvLogger
}

// newLimitsApp builds an app from opts, whose nil config is a limitsConfig. The
// logger it returns is nil when opts.log is not a kvLogger.
func newLimitsApp(t *testing.T, opts limitsOptions) (*App, *kvLogger) {
	t.Helper()
	env, file, issuer := "", "local.yml", ""
	if opts.production {
		// production takes only https values
		env, file, issuer = "PRODUCTION", "config.yml", "https://auth.example"
	}
	if opts.iss != nil {
		issuer = opts.iss.URL()
	}
	t.Setenv("ENV", env)
	t.Chdir(t.TempDir())

	yml := fmt.Sprintf("auth:\n  provider: workos\n  issuer: %q\n  resource: %q\n", issuer, a16Resource)
	if opts.web != nil {
		yml += fmt.Sprintf("  client_id: client_TEST\n  api_key: MARKER-apikey\n  web_secret: %q\n  workos_base_url: %q\n",
			testPagesWebSecret, opts.web.base)
	}
	if err := os.WriteFile(file, []byte(yml+"limits:\n"+opts.limits), 0o600); err != nil {
		t.Fatal(err)
	}

	if opts.log == nil {
		opts.log = &kvLogger{}
	}
	orig := newLogger
	newLogger = func() logger.Logger { return opts.log }
	t.Cleanup(func() { newLogger = orig })

	if opts.config == nil {
		opts.config = &limitsConfig{}
	}
	all := append([]interface{}{func() postgres.Service { return fakePostgres{} }}, opts.services...)
	app := NewApp("localhost", 8080, opts.routes, all, nil, opts.config).(*App)
	log, _ := opts.log.(*kvLogger)
	return app, log
}

// setBudget makes d the budget of the apps built after it.
func setBudget(t *testing.T, d time.Duration) {
	orig := timeoutBudget
	t.Cleanup(func() { timeoutBudget = orig })
	timeoutBudget = d
}

// holdRoutes serves GET /v1/hold, which tells entered, ignores its context and
// answers 200 once released, and GET /v1/ok, which answers 200.
type holdRoutes struct {
	entered  chan struct{}
	returned atomic.Int32
	gate     chan struct{}
	once     sync.Once
}

func newHoldRoutes() *holdRoutes {
	return &holdRoutes{entered: make(chan struct{}, 64), gate: make(chan struct{})}
}

// spec is an app.Spec entry.
func (this *holdRoutes) spec() interface{} {
	return specMount(func(r *Router) {
		r.HandleFunc("/v1/hold", func(w nethttp.ResponseWriter, _ *nethttp.Request) { this.wait() }).Methods("GET")
		r.HandleFunc("/v1/ok", func(w nethttp.ResponseWriter, _ *nethttp.Request) {}).Methods("GET")
	})
}

// wait is what /v1/hold does, for a page or a sign-in result that holds.
func (this *holdRoutes) wait() {
	this.entered <- struct{}{}
	<-this.gate
	this.returned.Add(1)
}

// release lets every held call go; it is safe to call twice.
func (this *holdRoutes) release() { this.once.Do(func() { close(this.gate) }) }

// hold sends r through h and returns, once its handler runs, the channel its
// answer comes on.
func (this *holdRoutes) hold(t *testing.T, h nethttp.Handler, r *nethttp.Request) <-chan *httptest.ResponseRecorder {
	t.Helper()
	answer := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		answer <- w
	}()
	select {
	case <-this.entered:
	case w := <-answer:
		t.Fatalf("%s %s was answered %d and not held: %s", r.Method, r.URL.Path, w.Code, w.Body)
	case <-time.After(10 * time.Second):
		t.Fatalf("%s %s did not reach its handler", r.Method, r.URL.Path)
	}
	return answer
}

// from sets addressHeader on each request.
func from(h nethttp.Handler, address string) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		r.Header.Set(addressHeader, address)
		h.ServeHTTP(w, r)
	})
}

// apart returns n of the names name(1), name(2) and so on, the first of them
// included, that a limiter counts apart. Any two share one of its buckets in 1
// run of 4,096. as runs next as a request the limiter counts under a name, and
// returns the answer's status. A few tokens of each name are spent, so the
// limiter's burst must be the default or more.
func apart(t *testing.T, n, each int, name func(i int) string, as func(name string, next nethttp.HandlerFunc) int) []string {
	t.Helper()
	shared := func(full, other string) bool {
		status := 0
		var fill func(places int)
		fill = func(places int) {
			if places == 0 {
				status = as(other, func(nethttp.ResponseWriter, *nethttp.Request) {})
				return
			}
			as(full, func(nethttp.ResponseWriter, *nethttp.Request) { fill(places - 1) })
		}
		fill(each)
		if status != 200 && status != 429 {
			t.Fatalf("probing %s against %s: status %d", other, full, status)
		}
		return status == 429
	}

	var names []string
next:
	for i := 1; len(names) < n; i++ {
		candidate := name(i)
		for _, earlier := range names {
			if shared(earlier, candidate) {
				continue next
			}
		}
		names = append(names, candidate)
	}
	return names
}

// apartAddresses returns n addresses, 10.0.0.1 first, that app counts apart.
func apartAddresses(t *testing.T, app *App, n int) []string {
	t.Helper()
	name := func(i int) string { return fmt.Sprintf("10.0.0.%d", i) }
	return apart(t, n, app.limits.AddressInFlight, name, func(address string, next nethttp.HandlerFunc) int {
		h := pkghttp.CallerAddress(addressHeader, nil, nil)(app.address.Middleware(next))
		return do(from(h, address), "GET", "/", nil).Code
	})
}

// apartSubjects returns the Authorization headers of n people that app, with
// iss as its issuer, counts apart.
func apartSubjects(t *testing.T, app *App, iss *authtest.Issuer, n int) []map[string]string {
	t.Helper()
	as := func(subject string) map[string]string {
		return bearer(validToken(iss, a16Resource, map[string]any{"sub": subject}))
	}
	name := func(i int) string { return fmt.Sprintf("user-%d", i) }
	subjects := apart(t, n, app.limits.SubjectInFlight, name, func(subject string, next nethttp.HandlerFunc) int {
		return do(app.signIn.Middleware()(app.subject.Middleware(next)), "GET", "/", as(subject)).Code
	})
	var headers []map[string]string
	for _, subject := range subjects {
		headers = append(headers, as(subject))
	}
	return headers
}

// postJSON sends body as JSON, with its length declared.
func postJSON(h nethttp.Handler, target, body string, header map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", target, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// jsonOf is a JSON string of exactly n bytes, its quotes included.
func jsonOf(n int) string { return `"` + strings.Repeat("a", n-2) + `"` }

// sizedSpec serves /v1/size, which binds a POST's body, a JSON string, and
// answers as many bytes as the query's n says.
func sizedSpec() interface{} {
	c := pkghttp.Controller{}
	return specMount(func(r *Router) {
		r.HandleFunc("/v1/size", func(w nethttp.ResponseWriter, r *nethttp.Request) {
			if r.Method == "POST" {
				var body string
				if err := c.Bind(r, &body); err != nil {
					c.Problem(w, r, err)
					return
				}
			}
			n, _ := strconv.Atoi(r.URL.Query().Get("n"))
			w.Header().Set("X-Sized", "yes")
			w.Write(make([]byte, n))
		}).Methods("GET", "POST")
	})
}

// wantSized requires an answer of /v1/size whole.
func wantSized(t *testing.T, w *httptest.ResponseRecorder, n int, what string) {
	t.Helper()
	if w.Code != 200 || w.Body.Len() != n || w.Header().Get("X-Sized") != "yes" {
		t.Errorf("%s: status %d, %d bytes, X-Sized %q; want 200, %d and yes: %.200q",
			what, w.Code, w.Body.Len(), w.Header().Get("X-Sized"), n, w.Body)
	}
}

// wantLimited requires one of the four refusals, whole: the 429 of a caller over
// its share, the 503 of a full server, the 413 of a body over the limit or the
// 500 of an answer over it.
func wantLimited(t *testing.T, w *httptest.ResponseRecorder, status int, what string) {
	t.Helper()
	want := map[int]struct{ code, detail, retryAfter string }{
		429: {"too_many_requests", "too many requests", "1"},
		503: {"unavailable", "server busy", "1"},
		413: {"payload_too_large", "request body too large", ""},
		500: {"internal", "internal server error", ""},
	}[status]
	expectStatus(t, w, status, what)
	var got struct {
		Status       int
		Code, Detail string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("%s: body is not a problem: %q: %v", what, w.Body, err)
	}
	if got.Status != status || got.Code != want.code || got.Detail != want.detail {
		t.Errorf("%s: problem %+v, want %d %s %q", what, got, status, want.code, want.detail)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("%s: Content-Type = %q", what, ct)
	}
	if after := strings.Join(w.Header().Values("Retry-After"), "|"); after != want.retryAfter {
		t.Errorf("%s: Retry-After = %q, want %q", what, after, want.retryAfter)
	}
}

// waitServed polls GET /v1/ok until it is answered 200, for 1 s.
func waitServed(t *testing.T, h nethttp.Handler, header map[string]string, what string) {
	t.Helper()
	if !waitFor(time.Second, func() bool { return do(h, "GET", "/v1/ok", header).Code == 200 }) {
		t.Fatalf("%s: still refused after 1 s", what)
	}
}
