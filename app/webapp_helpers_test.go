package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	nethttp "net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/postgres"
	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

// exportIndex is the test export's index.html; no other answer holds it.
const exportIndex = "<!doctype html><title>MARKER-index</title><div id=\"root\"></div>"

func testExport() fstest.MapFS {
	return fstest.MapFS{
		"index.html": {Data: []byte(exportIndex)},
		"app.js":     {Data: []byte("console.log('app')")},
	}
}

// countingPostgres is a postgres.Service that only counts its migrations.
type countingPostgres struct {
	postgres.Service
	migrations int
}

func (this *countingPostgres) RunMigrations([]interface{}) { this.migrations++ }

// webAppOptions is one test app. Its zero value is an app with sign-in, web
// sign-in and an app.WebApp serving testExport.
type webAppOptions struct {
	iss    *authtest.Issuer // nil: one of its own
	dist   fs.FS            // nil: testExport
	routes []interface{}
	bare   bool             // routes are the whole slice: no app.WebApp is added
	models []interface{}    // nil: &auth.Session{}, and with phone &auth.Handoff{}
	db     postgres.Service // nil: a countingPostgres
	log    *kvLogger        // nil: a new one
	config *pagesConfig     // nil: a new one
	workos string           // "": a closed port

	allowed    string // allowed_emails in the file
	allowedEnv string // AUTH_ALLOWED_EMAILS; "" leaves the file's value

	phone      bool // app.AppSignIn is added, bare or not, and phoneReturn is its key
	noRedirect bool // with phone: the key is left empty

	services []interface{} // beside Postgres and auth.NewService

	noService  bool // no auth.NewService
	noClientID bool // the web sign-in keys are empty
	production bool // ENV=PRODUCTION and config.yml; iss is not used
}

// newWebApp builds the app opts describes.
func newWebApp(t *testing.T, opts webAppOptions) (*App, *kvLogger) {
	t.Helper()
	t.Chdir(t.TempDir())

	env, file, issuer, workos := "", "local.yml", "https://auth.example", "https://workos.example"
	if opts.production {
		env, file = "PRODUCTION", "config.yml"
	} else {
		if opts.iss == nil {
			opts.iss = authtest.NewIssuer(t)
		}
		issuer, workos = opts.iss.URL(), "http://127.0.0.1:1"
	}
	if opts.workos != "" {
		workos = opts.workos
	}
	t.Setenv("ENV", env)
	// Set on every call: flattenConfig exports the file's value to the variable,
	// where it would beat the next app's file.
	t.Setenv("AUTH_ALLOWED_EMAILS", opts.allowedEnv)
	yml := fmt.Sprintf("auth:\n  provider: workos\n  issuer: %q\n  resource: %q\n  allowed_emails: %q\n",
		issuer, a16Resource, opts.allowed)
	if !opts.noClientID {
		yml += fmt.Sprintf("  client_id: client_TEST\n  api_key: MARKER-apikey\n  web_secret: %q\n  workos_base_url: %q\n",
			testPagesWebSecret, workos)
	}
	if opts.phone && !opts.noRedirect {
		yml += fmt.Sprintf("  app_redirect_uri: %q\n", phoneReturn)
	}
	if err := os.WriteFile(file, []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}

	if opts.log == nil {
		opts.log = &kvLogger{}
	}
	orig := newLogger
	newLogger = func() logger.Logger { return opts.log }
	t.Cleanup(func() { newLogger = orig })

	if opts.db == nil {
		opts.db = &countingPostgres{}
	}
	services := append([]interface{}{func() postgres.Service { return opts.db }}, opts.services...)
	if !opts.noService {
		services = append(services, auth.NewService)
	}
	if opts.dist == nil {
		opts.dist = testExport()
	}
	routes := opts.routes
	if !opts.bare {
		routes = append([]interface{}{WebApp(func() fs.FS { return opts.dist })}, routes...)
	}
	if opts.phone {
		routes = append([]interface{}{AppSignIn()}, routes...)
	}
	if opts.models == nil {
		opts.models = []interface{}{&auth.Session{}}
		if opts.phone {
			opts.models = append(opts.models, &auth.Handoff{})
		}
	}
	if opts.config == nil {
		opts.config = &pagesConfig{}
	}

	return NewApp("localhost", 8080, routes, services, opts.models, opts.config).(*App), opts.log
}

// newSessionDB is a database of its own whose calls a test can count and fail,
// writing to log.
func newSessionDB(t *testing.T, log *kvLogger) *postgrestest.Hooked {
	t.Helper()
	return postgrestest.Hook(postgrestest.New(t, log))
}

// newSessionCookie signs subject in, makes the session one that started at
// start, and returns the headers of a request the web app sends with it. The
// sign-in runs on a service of its own over db: its cookie is good in an app
// with the same auth_web_secret and no list.
func newSessionCookie(t *testing.T, db postgres.Service, subject string, start time.Time) map[string]string {
	t.Helper()
	fake := authtest.NewWorkOS("client_TEST")
	fake.SetUser(subject, subject+"@example.test")
	workos := httptest.NewServer(fake)
	defer workos.Close()

	config := authtest.NewIssuer(t).Config(a16Resource)
	config["auth_client_id"] = "client_TEST"
	config["auth_api_key"] = "MARKER-apikey"
	config["auth_web_secret"] = testPagesWebSecret
	config["auth_workos_base_url"] = workos.URL
	svc := auth.NewService(config, &kvLogger{}, db)
	mux := nethttp.NewServeMux()
	mux.Handle("/auth/web/start", svc.EnableWebSessions().Start)
	mux.Handle(webCallbackPath, svc.WebCallback(nil, 10*time.Second))

	b := newBrowser(nil)
	started := b.send(mux, click("/auth/web/start?return=/"))
	client := &nethttp.Client{CheckRedirect: func(*nethttp.Request, []*nethttp.Request) error {
		return nethttp.ErrUseLastResponse
	}}
	answer, err := client.Get(started.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	back, err := answer.Location()
	if err != nil {
		t.Fatalf("authorize answered %d: %v", answer.StatusCode, err)
	}
	b.back(mux, back.RawQuery)

	value := b.cookies[sessionCookie]
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(raw) != 48 {
		t.Fatalf("the sign-in's session cookie decodes to %d bytes (%v), want 48", len(raw), err)
	}
	hash := sha256.Sum256(raw[:32])
	changed, err := db.Update(&auth.Session{}, map[string]interface{}{
		"created_at":   start,
		"last_seen_at": start,
		"expires_at":   start.Add(7 * 24 * time.Hour),
	}, "id_hash = ?", hash[:])
	if err != nil || changed != 1 {
		t.Fatalf("%d sessions given their times (%v), want 1", changed, err)
	}
	return sessionCookieHeader(value)
}

// sessionCookieHeader is what a page of the app's own origin sends with value
// as its session cookie.
func sessionCookieHeader(value string) map[string]string {
	return map[string]string{"Cookie": "__Host-session=" + value, "Sec-Fetch-Site": "same-origin"}
}

const (
	sessionCookie = "__Host-session"

	// bedUser and bedEmail are who authtest's fake WorkOS signs in.
	bedUser  = "user_01TEST"
	bedEmail = "user_01TEST@example.test"

	// phoneReturn is the phone's address in every test app with app.AppSignIn.
	phoneReturn = "exp://a.example/--/signed-in"

	phoneVerifier = "MARKER-verifier-0123456789-0123456789-0123456789"
)

// meAPI is an app.Spec controller: GET /v1/me answers the caller's subject.
type meAPI struct{}

func (this *meAPI) me(w nethttp.ResponseWriter, r *nethttp.Request) {
	who, _ := auth.FromContext(r.Context())
	_, _ = io.WriteString(w, who.Subject)
}

func meRoute() interface{} {
	api := &meAPI{}
	return Spec(api, func(r *Router) { r.HandleFunc("/v1/me", api.me).Methods("GET") })
}

// webAppBed is a whole app over a database of its own and authtest's fake
// WorkOS: app.WebApp, GET /v1/me, the page /invite/{code}, whose link begins
// sign-in, and an app.WebSignIn result, which returns /done. It keeps every
// answer, and when its test ends it fails the test for what problems finds.
type webAppBed struct {
	app    *App
	h      nethttp.Handler
	log    *kvLogger // pkg/postgres's lines among the app's
	db     *postgrestest.Hooked
	iss    *authtest.Issuer
	script *e2eScript // what the result was told
	b      *browser

	fake        *authtest.WorkOS
	workos      *httptest.Server
	workosCalls atomic.Int32 // every request the fake received

	mu      sync.Mutex
	secrets map[string][]string // value -> carriers
	answers []bedAnswer
}

type bedAnswer struct {
	path     string
	status   int
	header   nethttp.Header
	body     string
	sessions bool // the app that gave it lists app.WebApp or app.AppSignIn
}

func newWebAppBed(t *testing.T) *webAppBed {
	t.Helper()
	bed := &webAppBed{log: &kvLogger{}, iss: authtest.NewIssuer(t), script: newE2EScript(), b: newBrowser(nil)}
	bed.db = newSessionDB(t, bed.log)
	bed.secret(bedUser, "/v1/me", "/auth/session", "/auth/app/token")
	bed.secret(bedEmail, "/auth/session", "/auth/app/token")
	bed.secret("MARKER-apikey")
	bed.secret(testPagesWebSecret)

	bed.fake = authtest.NewWorkOS("client_TEST")
	bed.workos = httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		bed.workosCalls.Add(1)
		body, _ := io.ReadAll(r.Body)
		var exchange struct {
			Verifier string `json:"code_verifier"`
		}
		if json.Unmarshal(body, &exchange) == nil {
			bed.secret(exchange.Verifier)
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		bed.fake.ServeHTTP(w, r)
	}))
	t.Cleanup(bed.workos.Close)

	t.Cleanup(func() {
		for _, problem := range bed.problems() {
			t.Error(problem)
		}
	})
	bed.build(t, webAppOptions{routes: []interface{}{
		meRoute(), Page("/invite/{code}", &e2ePage{}), WebSignIn(&e2eResult{}),
	}})
	return bed
}

// build puts the app opts describes in the bed's place, over the same
// database, issuer, fake and log.
func (this *webAppBed) build(t *testing.T, opts webAppOptions) {
	t.Helper()
	opts.iss, opts.db, opts.log, opts.workos = this.iss, this.db, this.log, this.workos.URL
	script := this.script
	opts.services = []interface{}{newSpendService, func() *e2eScript { return script }}
	this.app, _ = newWebApp(t, opts)
	this.h = this.app.Handler()
}

// fetch is a request the web app's own page makes from b.
func (this *webAppBed) fetch(b *browser, method, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://a.example"+path, nil)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	return this.send(b, r)
}

// click is a person's click in b on a link to target.
func (this *webAppBed) click(b *browser, target string) *httptest.ResponseRecorder {
	return this.send(b, click(target))
}

// back returns b to the callback with query, as WorkOS's redirect would.
func (this *webAppBed) back(b *browser, query string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(nethttp.MethodGet, "https://a.example"+webCallbackPath+"?"+query, nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	return this.send(b, r)
}

// begin clicks b through to target, which starts a flow, and returns the
// address at WorkOS it is sent to.
func (this *webAppBed) begin(t *testing.T, b *browser, target string) *url.URL {
	t.Helper()
	return this.toWorkOS(t, this.click(b, target), target)
}

// toWorkOS requires rec, target's answer, to send the browser to WorkOS, and
// returns the address.
func (this *webAppBed) toWorkOS(t *testing.T, rec *httptest.ResponseRecorder, target string) *url.URL {
	t.Helper()
	location, err := rec.Result().Location()
	if err != nil || rec.Code != nethttp.StatusFound || !strings.HasPrefix(location.String(), this.workos.URL+"/") {
		t.Fatalf("GET %s: %d to %v (%v), want 302 to WorkOS", target, rec.Code, location, err)
	}
	return location
}

// signIn signs b in from a click on target, and returns the callback's answer.
func (this *webAppBed) signIn(t *testing.T, b *browser, target string) *httptest.ResponseRecorder {
	t.Helper()
	return this.back(b, this.authorize(t, this.begin(t, b, target), webCallbackPath))
}

// authorize signs the fake's user in at address, and returns the query WorkOS
// sends the browser back to the callback at path with.
func (this *webAppBed) authorize(t *testing.T, address *url.URL, path string) (query string) {
	t.Helper()
	client := &nethttp.Client{CheckRedirect: func(*nethttp.Request, []*nethttp.Request) error {
		return nethttp.ErrUseLastResponse
	}}
	answer, err := client.Get(address.String())
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	location, err := answer.Location()
	if err != nil {
		t.Fatalf("authorize answered %d: %v", answer.StatusCode, err)
	}
	if location.Path != path {
		t.Fatalf("authorize sends the browser to %s, want %s", location.Path, path)
	}
	this.secret(location.Query().Get("code"))
	return location.RawQuery
}

// phoneCode signs the fake's user in through the sign-in sheet of a phone that
// holds verifier, and returns the one-time code the phone gets.
func (this *webAppBed) phoneCode(t *testing.T, verifier string) string {
	t.Helper()
	return this.phoneBack(t, this.phoneFlow(t, verifier))
}

// phoneFlow starts the sign-in of a phone that holds verifier, signs the fake's
// user in at WorkOS, and returns the query the sheet comes back with.
func (this *webAppBed) phoneFlow(t *testing.T, verifier string) (query string) {
	t.Helper()
	challenge := challengeOf(verifier)
	this.secret(verifier)
	this.secret(challenge)
	started := this.sheet("/auth/app/start?challenge="+challenge, "none")
	return this.authorize(t, this.toWorkOS(t, started, "/auth/app/start"), "/auth/app/callback")
}

// phoneBack returns the sheet to the callback with query, and returns the
// one-time code it answers with.
func (this *webAppBed) phoneBack(t *testing.T, query string) string {
	t.Helper()
	rec := this.sheet("/auth/app/callback?"+query, "cross-site")
	expectStatus(t, rec, nethttp.StatusSeeOther, "the phone's callback")
	code, ok := strings.CutPrefix(rec.Header().Get("Location"), phoneReturn+"?code=")
	if !ok {
		t.Fatalf("the callback sends the phone to %q, want %s?code=…", rec.Header().Get("Location"), phoneReturn)
	}
	this.secretID(code, "Location")
	return code
}

// sheet is a load of target in a phone's sign-in sheet, which holds no cookie.
func (this *webAppBed) sheet(target, site string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(nethttp.MethodGet, "https://a.example"+target, nil)
	r.Header.Set("Sec-Fetch-Site", site)
	return this.send(newBrowser(nil), r)
}

// redeem trades code and verifier at the token route, as the phone app does.
func (this *webAppBed) redeem(t *testing.T, code, verifier string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]string{"code": code, "verifier": verifier})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(nethttp.MethodPost, "https://a.example/auth/app/token", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	rec := this.send(newBrowser(nil), r)
	if token, ok := strings.CutPrefix(answeredToken(rec), "sgs1_"); ok {
		this.secretID(token, "/auth/app/token")
	}
	return rec
}

// answeredToken is the token in a token route's answer, "" when it holds none.
func answeredToken(rec *httptest.ResponseRecorder) string {
	var answer struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &answer)
	return answer.Token
}

// phoneSignIn signs the fake's user in on a phone and returns its session token.
func (this *webAppBed) phoneSignIn(t *testing.T) (token string) {
	t.Helper()
	rec := this.redeem(t, this.phoneCode(t, phoneVerifier), phoneVerifier)
	expectStatus(t, rec, nethttp.StatusOK, "POST /auth/app/token")
	token = answeredToken(rec)
	if !strings.HasPrefix(token, "sgs1_") {
		t.Fatal("the token route's answer holds no sgs1_ token")
	}
	return token
}

// send sends r from b and keeps the answer, and the secrets it carries.
func (this *webAppBed) send(b *browser, r *nethttp.Request) *httptest.ResponseRecorder {
	rec := b.send(this.h, r)
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			this.secretID(c.Value, "Set-Cookie")
		} else {
			this.secret(c.Value, "Set-Cookie")
		}
	}
	if location, err := rec.Result().Location(); err == nil && rec.Code == nethttp.StatusFound {
		// http.Redirect repeats the Location as a link in the 302's body.
		this.secret(location.Query().Get("state"), "Location", r.URL.Path)
		this.secret(location.Query().Get("code_challenge"), "Location", r.URL.Path)
	}
	this.keep(bedAnswer{
		path:     r.URL.Path,
		status:   rec.Code,
		header:   rec.Header().Clone(),
		body:     rec.Body.String(),
		sessions: this.app.sessions,
	})
	return rec
}

func (this *webAppBed) keep(answer bedAnswer) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.answers = append(this.answers, answer)
}

// secret names a value that no log line may hold, and an answer only in one of
// carriers: a header's name, or the path whose answers' body may hold it.
func (this *webAppBed) secret(value string, carriers ...string) {
	if value == "" {
		return
	}
	this.mu.Lock()
	defer this.mu.Unlock()
	if this.secrets == nil {
		this.secrets = map[string][]string{}
	}
	this.secrets[value] = append(this.secrets[value], carriers...)
}

// secretID is secret for a value of 32 id bytes and 16 check bytes, and for
// what identifies its row.
func (this *webAppBed) secretID(value string, carriers ...string) {
	this.secret(value, carriers...)
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(raw) != 48 {
		return
	}
	id := raw[:32]
	hash := sha256.Sum256(id)
	this.secret(string(id))
	this.secret(base64.RawURLEncoding.EncodeToString(id), carriers...)
	this.secret(hex.EncodeToString(hash[:]))
	this.secret(fmt.Sprint(hash[:]))
}

// noStore reports whether G2 holds for the answer: it came from a sign-in
// handler or through the auth slot of an app with sessions.
func (this bedAnswer) noStore() bool {
	return this.sessions && this.status != nethttp.StatusGatewayTimeout &&
		(strings.HasPrefix(this.path, "/auth/") || strings.HasPrefix(this.path, "/v1/"))
}

// problems describes each secret in a log line or outside its carriers in an
// answer (G1), and each answer that lacks Cache-Control: no-store (G2).
func (this *webAppBed) problems() []string {
	this.mu.Lock()
	defer this.mu.Unlock()

	var found []string
	lines := strings.Split(this.log.text(), "\n")
	for value, carriers := range this.secrets {
		for _, line := range lines {
			if strings.Contains(line, value) {
				found = append(found, fmt.Sprintf("secret %q in log line %q", value, line))
			}
		}
		for _, answer := range this.answers {
			for name, values := range answer.header {
				if !slices.Contains(carriers, name) && strings.Contains(strings.Join(values, "\n"), value) {
					found = append(found, fmt.Sprintf("secret %q in header %s of an answer from %s", value, name, answer.path))
				}
			}
			if !slices.Contains(carriers, answer.path) && strings.Contains(answer.body, value) {
				found = append(found, fmt.Sprintf("secret %q in the body of an answer from %s", value, answer.path))
			}
		}
	}
	for _, answer := range this.answers {
		if got := answer.header.Values("Cache-Control"); answer.noStore() && !slices.Equal(got, []string{"no-store"}) {
			found = append(found, fmt.Sprintf("%d from %s with Cache-Control %q, want no-store", answer.status, answer.path, got))
		}
	}
	return found
}

// sessionRows are the sessions stored for the fake's user.
func (this *webAppBed) sessionRows(t *testing.T) []auth.Session {
	t.Helper()
	var rows []auth.Session
	if err := this.db.Find(&rows, "subject = ?", bedUser); err != nil {
		t.Fatal(err)
	}
	return rows
}

// handoffRows are the handoffs stored for the fake's user.
func (this *webAppBed) handoffRows(t *testing.T) []auth.Handoff {
	t.Helper()
	var rows []auth.Handoff
	if err := this.db.Find(&rows, "subject = ?", bedUser); err != nil {
		t.Fatal(err)
	}
	return rows
}

// wantMe requires GET /v1/me to answer b as the fake's user.
func (this *webAppBed) wantMe(t *testing.T, b *browser, what string) {
	t.Helper()
	w := this.fetch(b, "GET", "/v1/me")
	expectStatus(t, w, nethttp.StatusOK, what)
	if got := w.Body.String(); got != bedUser {
		t.Errorf("%s: GET /v1/me = %q, want %q", what, got, bedUser)
	}
}
