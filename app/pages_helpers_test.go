package app

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/postgres"
	"github.com/gorilla/mux"
)

//go:embed testdata/pages/*.html
var testPagesFS embed.FS

var (
	invitePageTmpl = pkghttp.NewPage(testPagesFS, "testdata/pages/invite.html")
	aboutPageTmpl  = pkghttp.NewPage(testPagesFS, "testdata/pages/about.html")
)

// webSettings switches web sign-in on in a test app, with WorkOS at base.
type webSettings struct{ base string }

// testPagesWebSecret is a made-up auth_web_secret of exactly 32 bytes.
const testPagesWebSecret = "MARKER-web-secret-32-bytes-long!"

// pagesConfig is signInConfig with the web sign-in keys.
type pagesConfig struct {
	Auth struct {
		Provider       string `yaml:"provider" config:"auth_provider"`
		Issuer         string `yaml:"issuer" config:"auth_issuer"`
		Resource       string `yaml:"resource" config:"auth_resource"`
		JWKSURL        string `yaml:"jwks_url" config:"auth_jwks_url"`
		ClientID       string `yaml:"client_id" config:"auth_client_id"`
		APIKey         string `yaml:"api_key" config:"auth_api_key"`
		WebSecret      string `yaml:"web_secret" config:"auth_web_secret"`
		WorkOSBaseURL  string `yaml:"workos_base_url" config:"auth_workos_base_url"`
		AllowedEmails  string `yaml:"allowed_emails" config:"auth_allowed_emails" env:"AUTH_ALLOWED_EMAILS"`
		AppRedirectURI string `yaml:"app_redirect_uri" config:"auth_app_redirect_uri"`
	} `yaml:"auth"`
}

// newPagesApp is buildPagesApp before Handler(), for the tests that read the
// App or build its handler later.
func newPagesApp(t *testing.T, iss *authtest.Issuer, web *webSettings, routes []interface{}, services ...interface{}) (*App, *kvLogger) {
	t.Helper()
	t.Setenv("ENV", "")
	t.Chdir(t.TempDir())

	issuer := ""
	if iss != nil {
		issuer = iss.URL()
	}
	yml := fmt.Sprintf("auth:\n  provider: workos\n  issuer: %q\n  resource: %q\n", issuer, a16Resource)
	if web != nil {
		yml += fmt.Sprintf("  client_id: client_TEST\n  api_key: MARKER-apikey\n  web_secret: %q\n  workos_base_url: %q\n",
			testPagesWebSecret, web.base)
	}
	if err := os.WriteFile("local.yml", []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}

	log := &kvLogger{}
	orig := newLogger
	newLogger = func() logger.Logger { return log }
	t.Cleanup(func() { newLogger = orig })

	all := append([]interface{}{func() postgres.Service { return fakePostgres{} }}, services...)

	return NewApp("localhost", 8080, routes, all, nil, &pagesConfig{}).(*App), log
}

// buildPagesApp is buildConnectorApp with the web sign-in keys declared: a nil
// web leaves them empty, and a nil iss is for an app with no auth.Service.
func buildPagesApp(t *testing.T, iss *authtest.Issuer, web *webSettings, routes []interface{}, services ...interface{}) (nethttp.Handler, *kvLogger) {
	t.Helper()
	app, log := newPagesApp(t, iss, web, routes, services...)
	return app.Handler(), log
}

// startPanic is what building the app panics with, nil when it starts.
func startPanic(t *testing.T, iss *authtest.Issuer, web *webSettings, routes []interface{}, services ...interface{}) any {
	t.Helper()
	return panicOf(func() { buildPagesApp(t, iss, web, routes, services...) })
}

// encodedMount is a specMount on a router that matches the escaped path.
func encodedMount(add func(r *Router)) interface{} {
	return specMount(func(r *Router) {
		r.UseEncodedPath()
		add(r)
	})
}

// pageHits counts calls to the test pages; a page cannot hold a counter
// because injectFields fills every field.
var pageHits atomic.Int32

// lastPageForm is the r.PostForm of invitePage's last POST.
var lastPageForm atomic.Pointer[url.Values]

type invitePage struct{ pkghttp.Controller }

func (this invitePage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	pageHits.Add(1)
	this.RenderPage(w, r, nethttp.StatusOK, invitePageTmpl, mux.Vars(r)["code"])
}

func (this invitePage) POST(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	pageHits.Add(1)
	form := r.PostForm
	lastPageForm.Store(&form)
	this.RenderPage(w, r, nethttp.StatusOK, invitePageTmpl, mux.Vars(r)["code"])
}

type aboutPage struct{ pkghttp.Controller }

func (this aboutPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	pageHits.Add(1)
	this.RenderPage(w, r, nethttp.StatusOK, aboutPageTmpl, nil)
}

// fakeWorkOS is a WorkOS test double: it answers the code exchange at
// /user_management/authenticate and refuses, with 400, a verifier whose
// challenge no begin registered.
type fakeWorkOS struct {
	srv *httptest.Server

	mu         sync.Mutex
	challenges map[string]bool
	seen       int
	status     int
	body       []byte
}

func newFakeWorkOS(t *testing.T) *fakeWorkOS {
	t.Helper()
	f := &fakeWorkOS{
		challenges: map[string]bool{},
		status:     nethttp.StatusOK,
		body:       []byte(`{"user":{"id":"user_01TEST"}}`),
	}
	f.srv = httptest.NewServer(nethttp.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (this *fakeWorkOS) url() string { return this.srv.URL }

// configure changes the fake's answer under its lock.
func (this *fakeWorkOS) configure(change func(f *fakeWorkOS)) {
	this.mu.Lock()
	defer this.mu.Unlock()
	change(this)
}

func (this *fakeWorkOS) allowChallenge(challenge string) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.challenges[challenge] = true
}

func (this *fakeWorkOS) requests() int {
	this.mu.Lock()
	defer this.mu.Unlock()
	return this.seen
}

func (this *fakeWorkOS) serve(w nethttp.ResponseWriter, r *nethttp.Request) {
	if r.Method != nethttp.MethodPost || r.URL.Path != "/user_management/authenticate" {
		w.WriteHeader(nethttp.StatusNotFound)
		return
	}
	raw, _ := io.ReadAll(r.Body)
	var body map[string]string
	_ = json.Unmarshal(raw, &body)
	sum := sha256.Sum256([]byte(body["code_verifier"]))

	this.mu.Lock()
	this.seen++
	known := this.challenges[base64.RawURLEncoding.EncodeToString(sum[:])]
	status, answer := this.status, this.body
	this.mu.Unlock()

	if !known {
		w.WriteHeader(nethttp.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		return
	}
	w.WriteHeader(status)
	_, _ = w.Write(answer)
}

// browser holds cookies the way a browser on https would: each Set-Cookie is
// applied, and a Max-Age of 0 or less deletes. net/http/cookiejar would not
// return a Secure cookie to these test requests. A non-empty token is sent
// as a bearer token on every request.
type browser struct {
	fake    *fakeWorkOS
	cookies map[string]string
	token   string
}

func newBrowser(fake *fakeWorkOS) *browser {
	return &browser{fake: fake, cookies: map[string]string{}}
}

// begin clicks through to target, a page whose GET begins web sign-in, and
// returns the flow's state.
func (this *browser) begin(t *testing.T, h nethttp.Handler, target string) string {
	t.Helper()
	r := httptest.NewRequest(nethttp.MethodGet, "https://a.example"+target, nil)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Sec-Fetch-Mode", "navigate")
	r.Header.Set("Sec-Fetch-Dest", "document")
	r.Header.Set("Sec-Fetch-User", "?1")
	rec := this.send(h, r)
	if rec.Code != nethttp.StatusFound {
		t.Fatalf("GET %s: status = %d, want 302 (body %q)", target, rec.Code, rec.Body.String())
	}
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	this.fake.allowChallenge(location.Query().Get("code_challenge"))
	return location.Query().Get("state")
}

// back returns to the callback with query, as WorkOS's redirect would.
func (this *browser) back(h nethttp.Handler, query string) *httptest.ResponseRecorder {
	return this.send(h, httptest.NewRequest(nethttp.MethodGet, "https://a.example"+webCallbackPath+"?"+query, nil))
}

func (this *browser) send(h nethttp.Handler, r *nethttp.Request) *httptest.ResponseRecorder {
	for name, value := range this.cookies {
		r.AddCookie(&nethttp.Cookie{Name: name, Value: value})
	}
	if this.token != "" {
		r.Header.Set("Authorization", "Bearer "+this.token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	for _, c := range rec.Result().Cookies() {
		if c.MaxAge < 0 || c.Value == "" {
			delete(this.cookies, c.Name)
			continue
		}
		this.cookies[c.Name] = c.Value
	}
	return rec
}
