package app

import (
	"encoding/json"
	"fmt"
	nethttp "net/http"
	"net/http/httptest"
	"os"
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

// apartAddresses returns n addresses, 10.0.0.1 first, that app counts apart. Any
// two share one of its limiter's buckets in 1 run of 4,096. It spends a few
// tokens of each, so the app's burst must be the default.
func apartAddresses(t *testing.T, app *App, n int) []string {
	t.Helper()
	send := func(address string, next nethttp.HandlerFunc) int {
		h := pkghttp.CallerAddress(addressHeader, nil, nil)(app.address.Middleware(next))
		return do(from(h, address), "GET", "/", nil).Code
	}
	shared := func(full, address string) bool {
		status := 0
		var fill func(places int)
		fill = func(places int) {
			if places == 0 {
				status = send(address, func(nethttp.ResponseWriter, *nethttp.Request) {})
				return
			}
			send(full, func(nethttp.ResponseWriter, *nethttp.Request) { fill(places - 1) })
		}
		fill(app.limits.AddressInFlight)
		if status != 200 && status != 429 {
			t.Fatalf("probing %s against %s: status %d", address, full, status)
		}
		return status == 429
	}

	var addresses []string
next:
	for i := 1; len(addresses) < n; i++ {
		address := fmt.Sprintf("10.0.0.%d", i)
		for _, earlier := range addresses {
			if shared(earlier, address) {
				continue next
			}
		}
		addresses = append(addresses, address)
	}
	return addresses
}

// wantLimited requires the 429 of a caller over its share or the 503 of a full
// server, whole.
func wantLimited(t *testing.T, w *httptest.ResponseRecorder, status int, what string) {
	t.Helper()
	code, detail := "too_many_requests", "too many requests"
	if status == nethttp.StatusServiceUnavailable {
		code, detail = "unavailable", "server busy"
	}
	expectStatus(t, w, status, what)
	var got struct {
		Status       int
		Code, Detail string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("%s: body is not a problem: %q: %v", what, w.Body, err)
	}
	if got.Status != status || got.Code != code || got.Detail != detail {
		t.Errorf("%s: problem %+v, want %d %s %q", what, got, status, code, detail)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("%s: Content-Type = %q", what, ct)
	}
	if after := w.Header().Values("Retry-After"); len(after) != 1 || after[0] != "1" {
		t.Errorf("%s: Retry-After = %q, want 1", what, after)
	}
}

// waitServed polls GET /v1/ok until it is answered 200, for 1 s.
func waitServed(t *testing.T, h nethttp.Handler, header map[string]string, what string) {
	t.Helper()
	if !waitFor(time.Second, func() bool { return do(h, "GET", "/v1/ok", header).Code == 200 }) {
		t.Fatalf("%s: still refused after 1 s", what)
	}
}
