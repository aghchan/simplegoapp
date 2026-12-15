package app

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/pagectx"
	"github.com/gorilla/mux"
)

var (
	signInLinkTmpl = pkghttp.NewPage(testPagesFS, "testdata/pages/signin.html")
	g1FailingTmpl  = pkghttp.NewPage(testPagesFS, "testdata/pages/g1fails.html")
)

// spendService is W24's test domain service: a paid call that refuses a
// page's context, as a real paid package does.
type spendService interface {
	Spend(ctx context.Context) error
}

type spendServiceImpl struct{}

func (this *spendServiceImpl) Spend(ctx context.Context) error { return pagectx.Guard(ctx) }

func newSpendService() spendService { return &spendServiceImpl{} }

// e2eCall is one call to e2eResult: SignedIn, or Failed with its reason, and
// what Spend returned inside it.
type e2eCall struct {
	signedIn bool
	who      auth.Identity
	reason   auth.FailReason
	data     string
	spend    error
}

// e2eScript is one app's script for its page and its app.WebSignIn value,
// which reach it as an injected field: a page or a result cannot hold one of
// its own, because injectFields fills every field. The modes are set before
// the app serves a request.
type e2eScript struct {
	// signedIn: "" returns /done; "error", "panic"; "deadline" returns once
	// its context ends; "ignore" returns once release is closed.
	signedIn string
	// failed: "" returns /failed; "panic"; "ignore" as for signedIn.
	failed   string
	release  chan struct{}
	returned chan struct{}
	calls    chan e2eCall

	mu   sync.Mutex
	errs []error   // what Begin and Spend returned to the page
	seen []e2eCall // the calls next has taken
}

func newE2EScript() *e2eScript {
	return &e2eScript{
		release:  make(chan struct{}),
		returned: make(chan struct{}, 16),
		calls:    make(chan e2eCall, 16),
	}
}

func (this *e2eScript) pageGot(err error) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.errs = append(this.errs, err)
}

func (this *e2eScript) pageErrs() []error {
	this.mu.Lock()
	defer this.mu.Unlock()
	return append([]error(nil), this.errs...)
}

// next waits for the next call to the result.
func (this *e2eScript) next(t *testing.T) e2eCall {
	t.Helper()
	select {
	case c := <-this.calls:
		this.mu.Lock()
		this.seen = append(this.seen, c)
		this.mu.Unlock()
		return c
	case <-time.After(10 * time.Second):
		t.Fatal("the app.WebSignIn value was told nothing")
		return e2eCall{}
	}
}

// all is every call so far: those next took and those still waiting.
func (this *e2eScript) all() []e2eCall {
	for {
		select {
		case c := <-this.calls:
			this.mu.Lock()
			this.seen = append(this.seen, c)
			this.mu.Unlock()
			continue
		default:
		}
		this.mu.Lock()
		defer this.mu.Unlock()
		return append([]e2eCall(nil), this.seen...)
	}
}

// waitReturned waits for an "ignore" call to return after release.
func (this *e2eScript) waitReturned(t *testing.T) {
	t.Helper()
	select {
	case <-this.returned:
	case <-time.After(10 * time.Second):
		t.Error("the released call did not return")
	}
}

// e2ePage is the invite page: by default its GET begins web sign-in with the
// query's data, and shows its sign-in link again when Begin refuses. The
// query value mode picks the other screens. Each error quotes the code and
// the data.
type e2ePage struct {
	pkghttp.Controller
	Auth   auth.Service
	Spend  spendService
	Script *e2eScript
}

// g1TemplateData fails the template that calls Fail, with the code and data
// in the error text.
type g1TemplateData struct{ Code, Data string }

func (this g1TemplateData) Fail() (string, error) {
	return "", errors.New(g1Template + " " + this.Code + " " + this.Data)
}

func (this e2ePage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	code, query := mux.Vars(r)["code"], r.URL.Query()
	data := query.Get("data")
	switch query.Get("mode") {
	case "spend":
		this.Script.pageGot(this.Spend.Spend(r.Context()))
	case "template":
		this.RenderPage(w, r, nethttp.StatusOK, g1FailingTmpl, g1TemplateData{Code: code, Data: data})
		return
	case "problem":
		this.Problem(w, r, errors.New(g1PageError+" "+code+" "+data))
		return
	case "panic":
		panic(g1PagePanic + " " + code + " " + data)
	default:
		err := this.Auth.BeginWebSignIn(w, r, data)
		if err == nil {
			return
		}
		this.Script.pageGot(err)
	}
	this.RenderPage(w, r, nethttp.StatusOK, signInLinkTmpl, nil)
}

func (this e2ePage) POST(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	this.RenderPage(w, r, nethttp.StatusOK, signInLinkTmpl, nil)
}

// e2eResult is the app.WebSignIn value. Its errors and panics quote the
// subject and the data.
type e2eResult struct {
	Spend  spendService
	Script *e2eScript
}

func (this *e2eResult) SignedIn(ctx context.Context, who auth.Identity, data string) (string, error) {
	s := this.Script
	s.calls <- e2eCall{signedIn: true, who: who, data: data, spend: this.Spend.Spend(ctx)}
	switch s.signedIn {
	case "error":
		return "", errors.New(g1SignedInError + " " + who.Subject + " " + data)
	case "panic":
		panic(g1SignedInPanic + " " + who.Subject + " " + data)
	case "deadline":
		<-ctx.Done()
	case "ignore":
		<-s.release
		s.returned <- struct{}{}
	}
	return "/done", nil
}

func (this *e2eResult) Failed(ctx context.Context, reason auth.FailReason, data string) string {
	s := this.Script
	s.calls <- e2eCall{reason: reason, data: data, spend: this.Spend.Spend(ctx)}
	switch s.failed {
	case "panic":
		panic(g1FailedPanic + " " + data)
	case "ignore":
		<-s.release
		s.returned <- struct{}{}
	}
	return "/failed"
}

// e2eAPI is an app.Spec controller: GET /v1/whoami answers 204 with the
// caller's subject in X-Subject and what Spend returned in X-Spend.
type e2eAPI struct{ Spend spendService }

func (this *e2eAPI) whoami(w nethttp.ResponseWriter, r *nethttp.Request) {
	who, _ := auth.FromContext(r.Context())
	w.Header().Set("X-Subject", who.Subject)
	w.Header().Set("X-Spend", fmt.Sprint(this.Spend.Spend(r.Context())))
	w.WriteHeader(nethttp.StatusNoContent)
}

// e2eExchange is one request the fake WorkOS received.
type e2eExchange struct {
	header nethttp.Header
	body   []byte
}

// e2eGate stands in front of the fake WorkOS: it records each exchange,
// tells received, and, while held, keeps it until released or until the
// exchange's own request ends.
type e2eGate struct {
	srv      *httptest.Server
	fake     *fakeWorkOS
	received chan struct{}

	mu        sync.Mutex
	hold      chan struct{}
	exchanges []e2eExchange
}

func newE2EGate(t *testing.T, fake *fakeWorkOS) *e2eGate {
	t.Helper()
	g := &e2eGate{fake: fake, received: make(chan struct{}, 16)}
	g.srv = httptest.NewServer(nethttp.HandlerFunc(g.serve))
	t.Cleanup(g.srv.Close)
	return g
}

func (this *e2eGate) serve(w nethttp.ResponseWriter, r *nethttp.Request) {
	body, _ := io.ReadAll(r.Body)
	this.mu.Lock()
	this.exchanges = append(this.exchanges, e2eExchange{header: r.Header.Clone(), body: body})
	hold := this.hold
	this.mu.Unlock()
	this.received <- struct{}{}
	if hold != nil {
		select {
		case <-hold:
		case <-r.Context().Done():
			return
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	this.fake.serve(w, r)
}

// holdExchanges holds every exchange from now on, and returns what releases
// them; the test's end releases them too.
func (this *e2eGate) holdExchanges(t *testing.T) func() {
	t.Helper()
	hold := make(chan struct{})
	this.mu.Lock()
	this.hold = hold
	this.mu.Unlock()
	var once sync.Once
	release := func() { once.Do(func() { close(hold) }) }
	t.Cleanup(release)
	return release
}

func (this *e2eGate) waitReceived(t *testing.T, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		select {
		case <-this.received:
		case <-time.After(10 * time.Second):
			t.Fatalf("the fake WorkOS received %d exchanges, want %d", i, n)
		}
	}
}

func (this *e2eGate) recorded() []e2eExchange {
	this.mu.Lock()
	defer this.mu.Unlock()
	return append([]e2eExchange(nil), this.exchanges...)
}

// e2eEnv is an app with sign-in, web sign-in against the fake WorkOS behind
// a gate, the invite page, the app.WebSignIn value and the app.Spec route,
// with every answer it gave kept for G1.
type e2eEnv struct {
	h      nethttp.Handler
	log    *kvLogger
	iss    *authtest.Issuer
	fake   *fakeWorkOS
	gate   *e2eGate
	b      *browser
	script *e2eScript

	mu      sync.Mutex
	answers []*httptest.ResponseRecorder
	begins  []*httptest.ResponseRecorder
	secrets []string // each flow cookie's value and state
}

func newE2E(t *testing.T, extra ...interface{}) *e2eEnv {
	t.Helper()
	env := &e2eEnv{iss: authtest.NewIssuer(t), fake: newFakeWorkOS(t), script: newE2EScript()}
	env.gate = newE2EGate(t, env.fake)
	env.b = newBrowser(env.fake)
	api := &e2eAPI{}
	routes := append([]interface{}{
		Spec(api, func(r *Router) { r.HandleFunc("/v1/whoami", api.whoami).Methods("GET") }),
		Page("/invite/{code}", &e2ePage{}),
		WebSignIn(&e2eResult{}),
	}, extra...)
	script := env.script
	env.h, env.log = buildPagesApp(t, env.iss, &webSettings{base: env.gate.srv.URL}, routes,
		newSpendService, func() *e2eScript { return script }, auth.NewService)
	return env
}

// token is a bearer token for subject.
func (this *e2eEnv) token(subject string) string {
	return this.iss.Token("RS256", this.iss.Claims(subject, a16Resource, time.Now()))
}

// send sends r from b and keeps the answer.
func (this *e2eEnv) send(b *browser, r *nethttp.Request) *httptest.ResponseRecorder {
	rec := b.send(this.h, r)
	this.mu.Lock()
	this.answers = append(this.answers, rec)
	this.mu.Unlock()
	return rec
}

func (this *e2eEnv) get(target, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(nethttp.MethodGet, "https://a.example"+target, nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	return this.send(newBrowser(this.fake), r)
}

// back returns b to the callback with query, as WorkOS's redirect would.
func (this *e2eEnv) back(b *browser, query string) *httptest.ResponseRecorder {
	return this.send(b, httptest.NewRequest(nethttp.MethodGet, "https://a.example"+webCallbackPath+"?"+query, nil))
}

// click is a GET of target shaped as a person's click on the app's own page.
func click(target string) *nethttp.Request {
	r := httptest.NewRequest(nethttp.MethodGet, "https://a.example"+target, nil)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Sec-Fetch-Mode", "navigate")
	r.Header.Set("Sec-Fetch-Dest", "document")
	r.Header.Set("Sec-Fetch-User", "?1")
	return r
}

// begin clicks b through to target, which begins web sign-in, and returns
// the 302 and the flow's state. The fake accepts the flow's verifier.
func (this *e2eEnv) begin(t *testing.T, b *browser, target string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	rec := b.send(this.h, click(target))
	if rec.Code != nethttp.StatusFound {
		t.Fatalf("GET %s: status = %d, want 302 (body %q)", target, rec.Code, rec.Body.String())
	}
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	this.fake.allowChallenge(location.Query().Get("code_challenge"))
	state := location.Query().Get("state")
	this.mu.Lock()
	this.begins = append(this.begins, rec)
	this.secrets = append(this.secrets, b.cookies[flowCookie], state)
	this.mu.Unlock()
	return rec, state
}

// line requires exactly one log line msg whose key is value.
func (this *e2eEnv) line(t *testing.T, msg, key string, value any) {
	t.Helper()
	found := this.log.find(msg)
	if len(found) != 1 {
		t.Fatalf("%d %q lines, want 1:\n%s", len(found), msg, this.log.text())
	}
	if got := found[0].kv[key]; fmt.Sprint(got) != fmt.Sprint(value) {
		t.Errorf("%q line: %s = %v, want %v", msg, key, got, value)
	}
}

// wantLocation requires the callback's 303 to path with no-referrer.
func wantLocation(t *testing.T, rec *httptest.ResponseRecorder, path string) {
	t.Helper()
	expectStatus(t, rec, nethttp.StatusSeeOther, "the callback")
	if got := rec.Header().Get("Location"); got != path {
		t.Errorf("Location = %q, want %q", got, path)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("the callback: Referrer-Policy = %q, want no-referrer", got)
	}
}

// wantCleared requires rec to clear the flow cookie, and b to hold none.
func wantCleared(t *testing.T, b *browser, rec *httptest.ResponseRecorder) {
	t.Helper()
	cleared := false
	for _, c := range rec.Result().Cookies() {
		if c.Name == flowCookie && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Errorf("the flow cookie was not cleared: Set-Cookie = %q", rec.Header().Values("Set-Cookie"))
	}
	if _, held := b.cookies[flowCookie]; held {
		t.Error("the browser still holds the flow cookie")
	}
}

const flowCookie = "__Host-signin"

// challengeOf is the S256 code challenge of verifier.
func challengeOf(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func TestW2EndToEnd(t *testing.T) {
	env := newE2E(t)
	target := "/invite/abc?data=" + url.QueryEscape("trip=42")

	t.Run("not a click", func(t *testing.T) {
		rec := env.get(target, "")
		expectStatus(t, rec, nethttp.StatusOK, "GET without Sec-Fetch-*")
		if !strings.Contains(rec.Body.String(), `<a id="signin"`) {
			t.Errorf("the page did not show its link again: %q", rec.Body.String())
		}
		for _, h := range []string{"Location", "Set-Cookie"} {
			if got, has := rec.Header()[h]; has {
				t.Errorf("%s = %q, want none", h, got)
			}
		}
		errs := env.script.pageErrs()
		if len(errs) != 1 || !errors.Is(errs[0], auth.ErrCrossSite) {
			t.Fatalf("Begin returned %v, want ErrCrossSite", errs)
		}
	})

	t.Run("a full return", func(t *testing.T) {
		_, state := env.begin(t, env.b, target)
		if _, held := env.b.cookies[flowCookie]; !held {
			t.Fatal("Begin set no flow cookie")
		}
		rec := env.back(env.b, "code=MARKER-code-7f3a&state="+state)
		wantLocation(t, rec, "/done")
		wantCleared(t, env.b, rec)

		exchanges := env.gate.recorded()
		if len(exchanges) != 1 {
			t.Fatalf("the fake WorkOS received %d exchanges, want 1", len(exchanges))
		}
		for name, want := range map[string]string{"Content-Type": "application/json", "Accept": "application/json"} {
			if got := exchanges[0].header.Values(name); len(got) != 1 || got[0] != want {
				t.Errorf("exchange %s = %q, want %q", name, got, want)
			}
		}
		var body map[string]string
		if err := json.Unmarshal(exchanges[0].body, &body); err != nil {
			t.Fatalf("exchange body %q: %v", exchanges[0].body, err)
		}
		verifier := body["code_verifier"]
		want := map[string]string{
			"client_id":     "client_TEST",
			"client_secret": "MARKER-apikey",
			"grant_type":    "authorization_code",
			"code":          "MARKER-code-7f3a",
			"code_verifier": verifier,
		}
		if fmt.Sprint(body) != fmt.Sprint(want) {
			t.Errorf("exchange body = %v, want %v", body, want)
		}
		env.fake.mu.Lock()
		known := env.fake.challenges[challengeOf(verifier)]
		env.fake.mu.Unlock()
		if verifier == "" || !known {
			t.Errorf("the verifier %q does not match the authorize request's challenge", verifier)
		}

		call := env.script.next(t)
		if !call.signedIn || call.who != (auth.Identity{Subject: "user_01TEST"}) || call.data != "trip=42" {
			t.Errorf("the result got %+v, want SignedIn(user_01TEST, trip=42)", call)
		}
	})
}

func TestW16SameSubject(t *testing.T) {
	env := newE2E(t)
	_, state := env.begin(t, env.b, "/invite/abc?data=trip%3D42")
	wantLocation(t, env.back(env.b, "code=MARKER-code-7f3a&state="+state), "/done")
	call := env.script.next(t)
	if !call.signedIn {
		t.Fatalf("the result got %+v, want SignedIn", call)
	}

	rec := env.get("/v1/whoami", env.token("user_01TEST"))
	expectStatus(t, rec, nethttp.StatusNoContent, "GET /v1/whoami")
	if got := rec.Header().Get("X-Subject"); got == "" || got != call.who.Subject {
		t.Errorf("auth.FromContext's Subject = %q, SignedIn's = %q; want them equal", got, call.who.Subject)
	}
}

func TestW24PageCannotSpend(t *testing.T) {
	t.Run("a page and an app.Spec route", func(t *testing.T) {
		env := newE2E(t)
		expectStatus(t, env.get("/invite/abc?mode=spend", ""), nethttp.StatusOK, "the page")
		if errs := env.script.pageErrs(); len(errs) != 1 || !errors.Is(errs[0], pagectx.ErrFromPage) {
			t.Errorf("the page's Spend returned %v, want ErrFromPage", errs)
		}
		rec := env.get("/v1/whoami", env.token("user_01TEST"))
		expectStatus(t, rec, nethttp.StatusNoContent, "GET /v1/whoami")
		if got := rec.Header().Get("X-Spend"); got != "<nil>" {
			t.Errorf("the app.Spec route's Spend returned %q, want nil", got)
		}
	})

	for _, row := range []struct {
		name     string
		status   int
		signedIn bool
	}{
		{"SignedIn after the client left", nethttp.StatusOK, true},
		{"Failed after the client left", nethttp.StatusInternalServerError, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			env := newE2E(t)
			contexts := make(chan context.Context, 1)
			srv := httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
				contexts <- r.Context()
				env.h.ServeHTTP(w, r)
			}))
			t.Cleanup(srv.Close)
			release := env.gate.holdExchanges(t)
			_, state := env.begin(t, env.b, "/invite/abc?data=trip%3D42")

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			req, err := nethttp.NewRequestWithContext(ctx, nethttp.MethodGet, srv.URL+webCallbackPath+"?code=MARKER-code-7f3a&state="+state, nil)
			if err != nil {
				t.Fatal(err)
			}
			for name, value := range env.b.cookies {
				req.AddCookie(&nethttp.Cookie{Name: name, Value: value})
			}
			sent := make(chan error, 1)
			go func() {
				resp, err := srv.Client().Do(req)
				if err == nil {
					resp.Body.Close()
				}
				sent <- err
			}()

			var serverCtx context.Context
			select {
			case serverCtx = <-contexts:
			case <-time.After(10 * time.Second):
				t.Fatal("the callback was not reached")
			}
			env.gate.waitReceived(t, 1)
			cancel()
			if err := <-sent; err == nil {
				t.Fatal("the client's request was not cut")
			}
			select {
			case <-serverCtx.Done():
			case <-time.After(10 * time.Second):
				t.Fatal("the server did not see the client leave")
			}

			env.fake.configure(func(f *fakeWorkOS) { f.status = row.status })
			release()
			call := env.script.next(t)
			if call.signedIn != row.signedIn {
				t.Fatalf("the result got %+v, want signedIn %t", call, row.signedIn)
			}
			if !errors.Is(call.spend, pagectx.ErrFromPage) {
				t.Errorf("Spend inside the result returned %v, want ErrFromPage", call.spend)
			}
		})
	}
}

func TestW26ReferrerPolicy(t *testing.T) {
	env := newE2E(t, MCP("/mcp", testInfo, &whoamiTools{}))

	page := env.get("/invite/abc", "")
	expectStatus(t, page, nethttp.StatusOK, "the page")
	for name, want := range map[string]string{
		"Content-Type":            "text/html; charset=utf-8",
		"Content-Security-Policy": "default-src 'none'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; form-action 'self'; frame-ancestors 'none'; base-uri 'none'",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
		"Cache-Control":           "no-store",
	} {
		if got := page.Header().Values(name); len(got) != 1 || got[0] != want {
			t.Errorf("the page: %s = %q, want %q", name, got, want)
		}
	}

	begin, state := env.begin(t, env.b, "/invite/abc")
	if got := begin.Header().Values("Referrer-Policy"); len(got) != 1 || got[0] != "no-referrer" {
		t.Errorf("Begin's 302: Referrer-Policy = %q, want no-referrer", got)
	}
	back := env.back(env.b, "code=MARKER-code-7f3a&state="+state)
	wantLocation(t, back, "/done")
	if got := back.Header().Values("Referrer-Policy"); len(got) != 1 {
		t.Errorf("the callback's 303: Referrer-Policy = %q, want exactly one", got)
	}
}

// G1's fixed markers. Each run adds its flow cookies, states and verifiers.
const (
	g1Code          = "MARKER-code-7f3a"
	g1Desc          = "MARKER-desc-7f3a"
	g1Data          = "MARKER-data-7f3a"
	g1ErrorValue    = "MARKER-error-7f3a"
	g1Cookie        = "MARKER-cookie-7f3a"
	g1Subject       = "MARKER-subject-7f3a"
	g1SignedInError = "MARKER-signedin-error-7f3a"
	g1SignedInPanic = "MARKER-signedin-panic-7f3a"
	g1FailedPanic   = "MARKER-failed-panic-7f3a"
	g1PagePanic     = "MARKER-page-panic-7f3a"
	g1PageError     = "MARKER-page-error-7f3a"
	g1Template      = "MARKER-template-7f3a"
)

var g1Markers = []string{
	"MARKER-apikey", testPagesWebSecret, g1Code, g1Desc, g1Data, g1ErrorValue, g1Cookie, g1Subject,
	"MARKER-access-7f3a", "MARKER-refresh-7f3a", "MARKER-email-7f3a",
	g1SignedInError, g1SignedInPanic, g1FailedPanic, g1PagePanic, g1PageError, g1Template, pathMarker,
}

// g1Answer is the fake WorkOS's answer body, every field a marker but the
// subject's shape.
const g1Answer = `{"access_token":"MARKER-access-7f3a","refresh_token":"MARKER-refresh-7f3a",` +
	`"user":{"id":"` + g1Subject + `","email":"MARKER-email-7f3a"}}`

var (
	g1Invite = "/invite/" + pathMarker
	g1Begin  = g1Invite + "?data=" + g1Data
)

// g1Return is the return query for state, carrying the code and
// error_description markers.
func g1Return(state string) string {
	return "code=" + g1Code + "&state=" + state + "&error_description=" + g1Desc
}

// g1Seal seals a flow cookie as auth does, under testPagesWebSecret, with
// version and expiry chosen, so a test outside pkg/auth can send one of an
// old version or past its expiry.
func g1Seal(t *testing.T, version byte, expiry time.Time) string {
	t.Helper()
	key, err := hkdf.Key(sha256.New, []byte(testPagesWebSecret), nil, "simplegoapp auth web sign-in v1", 32)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte{version}
	plain = binary.BigEndian.AppendUint64(plain, uint64(expiry.Unix()))
	plain = append(plain, make([]byte, 64)...)
	plain = binary.BigEndian.AppendUint16(plain, uint16(len(g1Data)))
	plain = append(plain, g1Data...)
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(aead.Seal(nonce, nonce, plain, []byte(flowCookie)))
}

// g1Check fails on a marker in any log line, any answer's headers or body,
// or any error the page or the result was given. Begin's 302s carry the
// flow's state and cookie by design, so they are checked for the fixed
// markers only. allowPath lets the path marker stand, for a path outside
// every page prefix, which keeps its address by the owner's 404 ruling.
func g1Check(t *testing.T, env *e2eEnv, allowPath bool) {
	t.Helper()
	fixed := g1Markers
	if allowPath {
		fixed = nil
		for _, m := range g1Markers {
			if m != pathMarker {
				fixed = append(fixed, m)
			}
		}
	}
	env.mu.Lock()
	all := append(append([]string(nil), fixed...), env.secrets...)
	answers, begins := env.answers, env.begins
	env.mu.Unlock()
	for _, x := range env.gate.recorded() {
		var body map[string]string
		_ = json.Unmarshal(x.body, &body)
		all = append(all, body["code_verifier"])
	}

	look := func(place, text string, markers []string) {
		for _, m := range markers {
			if m != "" && strings.Contains(text, m) {
				t.Errorf("marker %q in %s: %q", m, place, text)
			}
		}
	}
	look("the logs", env.log.text(), all)
	for i, rec := range answers {
		var headers []string
		for name, values := range rec.Header() {
			headers = append(headers, name+": "+strings.Join(values, ", "))
		}
		sort.Strings(headers)
		look(fmt.Sprintf("answer %d's headers", i), strings.Join(headers, "\n"), all)
		look(fmt.Sprintf("answer %d's body", i), rec.Body.String(), all)
	}
	for i, rec := range begins {
		look(fmt.Sprintf("Begin %d's body", i), rec.Body.String(), fixed)
		for name, values := range rec.Header() {
			look(fmt.Sprintf("Begin %d's %s", i, name), strings.Join(values, ", "), fixed)
		}
	}
	for _, err := range env.script.pageErrs() {
		look("an error the page got", fmt.Sprint(err), all)
	}
	for _, c := range env.script.all() {
		look("an error the result got", fmt.Sprint(c.spend), all)
	}
}

// callbackDone is a test-only app.Spec mount whose router middleware sends
// on done once the callback's handler has returned. Under TimeoutMW the 504
// leaves before that, and the callback still logs after its result returns,
// so a log check waits on done first.
func callbackDone() (mount interface{}, done chan struct{}) {
	done = make(chan struct{}, 1)
	mount = Spec(&struct{}{}, func(r *Router) {
		r.Use(func(next nethttp.Handler) nethttp.Handler {
			return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, req *nethttp.Request) {
				next.ServeHTTP(w, req)
				if req.URL.Path == webCallbackPath {
					done <- struct{}{}
				}
			})
		})
	})
	return mount, done
}

// g1Call requires the result's next call to be Failed with reason and data,
// or SignedIn when reason is "".
func g1Call(t *testing.T, env *e2eEnv, reason auth.FailReason, data string) {
	t.Helper()
	call := env.script.next(t)
	if call.signedIn != (reason == "") || call.reason != reason || call.data != data {
		t.Errorf("the result got %+v, want reason %q and data %q", call, reason, data)
	}
}

func TestG1WebSignInAndPages(t *testing.T) {
	// begun begins a flow on env's browser and returns its state.
	begun := func(t *testing.T, env *e2eEnv) string {
		t.Helper()
		_, state := env.begin(t, env.b, g1Begin)
		return state
	}
	cookieRun := func(cookie func(t *testing.T, env *e2eEnv) string, reason string) func(t *testing.T, env *e2eEnv) {
		return func(t *testing.T, env *e2eEnv) {
			state := begun(t, env)
			value := cookie(t, env)
			env.b.cookies[flowCookie] = value
			env.mu.Lock()
			env.secrets = append(env.secrets, value)
			env.mu.Unlock()
			wantLocation(t, env.back(env.b, g1Return(state)), "/failed")
			env.line(t, "auth: web sign-in flow cookie refused", "reason", reason)
			g1Call(t, env, auth.FailExpired, "")
		}
	}

	runs := []struct {
		name      string
		allowPath bool
		run       func(t *testing.T, env *e2eEnv)
	}{
		{name: "signed in", run: func(t *testing.T, env *e2eEnv) {
			rec := env.back(env.b, g1Return(begun(t, env)))
			wantLocation(t, rec, "/done")
			wantCleared(t, env.b, rec)
			g1Call(t, env, "", g1Data)
		}},
		{name: "Begin from no click", run: func(t *testing.T, env *e2eEnv) {
			expectStatus(t, env.get(g1Begin, ""), nethttp.StatusOK, "the page")
			if errs := env.script.pageErrs(); len(errs) != 1 || !errors.Is(errs[0], auth.ErrCrossSite) {
				t.Errorf("Begin returned %v, want ErrCrossSite", errs)
			}
		}},
		{name: "WorkOS 400", run: func(t *testing.T, env *e2eEnv) {
			env.fake.configure(func(f *fakeWorkOS) { f.status = nethttp.StatusBadRequest })
			wantLocation(t, env.back(env.b, g1Return(begun(t, env))), "/failed")
			env.line(t, "auth: web sign-in exchange failed", "status", nethttp.StatusBadRequest)
			g1Call(t, env, auth.FailExpired, g1Data)
		}},
		{name: "WorkOS 500", run: func(t *testing.T, env *e2eEnv) {
			env.fake.configure(func(f *fakeWorkOS) { f.status = nethttp.StatusInternalServerError })
			wantLocation(t, env.back(env.b, g1Return(begun(t, env))), "/failed")
			env.line(t, "auth: web sign-in exchange failed", "status", nethttp.StatusInternalServerError)
			g1Call(t, env, auth.FailUnavailable, g1Data)
		}},
		{name: "WorkOS down", run: func(t *testing.T, env *e2eEnv) {
			state := begun(t, env)
			env.gate.srv.Close()
			wantLocation(t, env.back(env.b, g1Return(state)), "/failed")
			env.line(t, "auth: web sign-in exchange failed", "error_class", "not sent")
			g1Call(t, env, auth.FailUnavailable, g1Data)
		}},
		{name: "the exchange limit", run: func(t *testing.T, env *e2eEnv) {
			release := env.gate.holdExchanges(t)
			var wg sync.WaitGroup
			for i := 0; i < 4; i++ {
				b := newBrowser(env.fake)
				_, state := env.begin(t, b, g1Begin)
				wg.Go(func() { env.back(b, g1Return(state)) })
			}
			env.gate.waitReceived(t, 4)
			b := newBrowser(env.fake)
			_, state := env.begin(t, b, g1Begin)
			wantLocation(t, env.back(b, g1Return(state)), "/failed")
			if got := env.log.find("auth: web sign-in exchange limit reached"); len(got) != 1 || got[0].level != "warn" {
				t.Errorf("limit lines = %v, want one at warn", got)
			}
			g1Call(t, env, auth.FailUnavailable, g1Data)
			release()
			wg.Wait()
			for i := 0; i < 4; i++ {
				g1Call(t, env, "", g1Data)
			}
		}},
		{name: "cancelled at Google", run: func(t *testing.T, env *e2eEnv) {
			wantLocation(t, env.back(env.b, g1Return(begun(t, env))+"&error=access_denied"), "/failed")
			env.line(t, "auth: web sign-in denied", "error", "access_denied")
			g1Call(t, env, auth.FailDenied, g1Data)
		}},
		{name: "an error value with a marker", run: func(t *testing.T, env *e2eEnv) {
			wantLocation(t, env.back(env.b, g1Return(begun(t, env))+"&error="+g1ErrorValue), "/failed")
			env.line(t, "auth: web sign-in denied", "error", "other")
			g1Call(t, env, auth.FailDenied, g1Data)
		}},
		{name: "cookie missing", run: func(t *testing.T, env *e2eEnv) {
			state := begun(t, env)
			delete(env.b.cookies, flowCookie)
			wantLocation(t, env.back(env.b, g1Return(state)), "/failed")
			env.line(t, "auth: web sign-in flow cookie refused", "reason", "missing")
			g1Call(t, env, auth.FailExpired, "")
		}},
		{name: "cookie too large", run: cookieRun(func(t *testing.T, env *e2eEnv) string {
			return env.b.cookies[flowCookie] + strings.Repeat(g1Cookie, 4096/len(g1Cookie)+1)
		}, "too large")},
		{name: "cookie tampered", run: cookieRun(func(t *testing.T, env *e2eEnv) string {
			return g1Cookie + env.b.cookies[flowCookie]
		}, "tampered")},
		{name: "cookie of an old version", run: cookieRun(func(t *testing.T, env *e2eEnv) string {
			return g1Seal(t, 2, time.Now().Add(time.Minute))
		}, "old version")},
		{name: "cookie expired", run: cookieRun(func(t *testing.T, env *e2eEnv) string {
			return g1Seal(t, 1, time.Now().Add(-time.Minute))
		}, "expired")},
		{name: "state wrong", run: func(t *testing.T, env *e2eEnv) {
			begun(t, env)
			rec := env.back(env.b, g1Return(strings.Repeat("A", 43)))
			wantLocation(t, rec, "/failed")
			if _, held := env.b.cookies[flowCookie]; !held {
				t.Error("a wrong state cleared the cookie")
			}
			if got := len(env.log.find("auth: web sign-in state does not match")); got != 1 {
				t.Errorf("%d state lines, want 1", got)
			}
			g1Call(t, env, auth.FailExpired, "")
		}},
		{name: "SignedIn errors", run: func(t *testing.T, env *e2eEnv) {
			env.script.signedIn = "error"
			wantLocation(t, env.back(env.b, g1Return(begun(t, env))), "/failed")
			if got := env.log.find("auth: web sign-in SignedIn failed"); len(got) != 1 || got[0].level != "error" {
				t.Errorf("SignedIn failed lines = %v, want one at error", got)
			}
			g1Call(t, env, "", g1Data)
			g1Call(t, env, auth.FailUnavailable, g1Data)
		}},
		{name: "SignedIn panics", run: func(t *testing.T, env *e2eEnv) {
			env.script.signedIn = "panic"
			wantLocation(t, env.back(env.b, g1Return(begun(t, env))), "/failed")
			if got := env.log.find("auth: web sign-in SignedIn panicked"); len(got) != 1 {
				t.Errorf("SignedIn panicked lines = %v, want one", got)
			}
			g1Call(t, env, "", g1Data)
			g1Call(t, env, auth.FailUnavailable, g1Data)
		}},
		{name: "Failed panics", run: func(t *testing.T, env *e2eEnv) {
			env.script.failed = "panic"
			wantLocation(t, env.back(env.b, g1Return(begun(t, env))+"&error=access_denied"), "/")
			if got := env.log.find("auth: web sign-in Failed panicked"); len(got) != 1 {
				t.Errorf("Failed panicked lines = %v, want one", got)
			}
			g1Call(t, env, auth.FailDenied, g1Data)
		}},
		{name: "a page reaches a paid call", run: func(t *testing.T, env *e2eEnv) {
			expectStatus(t, env.get(g1Invite+"?mode=spend&data="+g1Data, ""), nethttp.StatusOK, "the page")
			if errs := env.script.pageErrs(); len(errs) != 1 || !errors.Is(errs[0], pagectx.ErrFromPage) {
				t.Errorf("Spend returned %v, want ErrFromPage", errs)
			}
		}},
		{name: "a template failure", run: func(t *testing.T, env *e2eEnv) {
			wantProblem(t, env.get(g1Invite+"?mode=template&data="+g1Data, ""), 500, "internal server error", "a template failure")
			env.line(t, "page render failed", "page", "testdata/pages/g1fails.html")
		}},
		{name: "a plain error", run: func(t *testing.T, env *e2eEnv) {
			wantProblem(t, env.get(g1Invite+"?mode=problem&data="+g1Data, ""), 500, "internal server error", "a plain error")
			env.line(t, "unhandled error", "err_type", "*errors.errorString")
		}},
		{name: "a page panic", run: func(t *testing.T, env *e2eEnv) {
			wantProblem(t, env.get(g1Invite+"?mode=panic&data="+g1Data, ""), 500, "internal server error", "a page panic")
			env.line(t, "request", "status", 500)
		}},
		{name: "a 65,537-byte POST", run: func(t *testing.T, env *e2eEnv) {
			field := "data=" + g1Data + "&a="
			r := httptest.NewRequest(nethttp.MethodPost, "https://a.example"+g1Invite, strings.NewReader(field+strings.Repeat("x", 65537-len(field))))
			r.Header.Set("Content-Type", formType)
			wantProblem(t, env.send(env.b, r), 413, detailTooLarge, "a 65,537-byte POST")
			env.line(t, "request", "path", "/invite/{code}")
		}},
		{name: "the page's path with a trailing slash", run: func(t *testing.T, env *e2eEnv) {
			expectStatus(t, env.get(g1Invite+"/?data="+g1Data, ""), nethttp.StatusUnauthorized, "without a token")
			wantProblem(t, env.get(g1Invite+"/?data="+g1Data, env.token("user_01TEST")), 404, detailNoRoute, "with a token")
			for _, l := range env.log.find("request") {
				if l.kv["path"] != "/invite/…" {
					t.Errorf("request line path = %v, want /invite/…", l.kv["path"])
				}
			}
		}},
		{name: "paths outside every page prefix", allowPath: true, run: func(t *testing.T, env *e2eEnv) {
			for _, path := range []string{"/nope/", "/INVITE/", "/invited/", "/invites/"} {
				wantProblem(t, env.get(path+pathMarker+"?data="+g1Data, env.token("user_01TEST")), 404, detailNoRoute, path)
			}
		}},
	}
	for _, run := range runs {
		t.Run(run.name, func(t *testing.T) {
			env := newE2E(t)
			env.fake.configure(func(f *fakeWorkOS) { f.body = []byte(g1Answer) })
			run.run(t, env)
			g1Check(t, env, run.allowPath)
		})
	}

	// The runs that wait out a deadline go side by side under an 8 s budget:
	// the exchange's 5 s, SignedIn's 6 s and TimeoutMW's 8 s.
	t.Run("past the deadlines", func(t *testing.T) {
		orig := timeoutBudget
		t.Cleanup(func() { timeoutBudget = orig })
		timeoutBudget = 8 * time.Second

		slow := []struct {
			name, signedIn, failed, extra string
			status                        int
			location                      string
			after                         func(t *testing.T, env *e2eEnv)
		}{
			{name: "WorkOS slow", status: 303, location: "/failed", after: func(t *testing.T, env *e2eEnv) {
				env.line(t, "auth: web sign-in exchange failed", "error_class", "ended")
				g1Call(t, env, auth.FailUnavailable, g1Data)
			}},
			{name: "SignedIn runs past its deadline", signedIn: "deadline", status: 303, location: "/failed", after: func(t *testing.T, env *e2eEnv) {
				if got := env.log.find("auth: web sign-in SignedIn failed"); len(got) != 1 {
					t.Errorf("SignedIn failed lines = %v, want one", got)
				}
				g1Call(t, env, "", g1Data)
				g1Call(t, env, auth.FailUnavailable, g1Data)
			}},
			{name: "SignedIn ignores its context", signedIn: "ignore", status: 504, after: func(t *testing.T, env *e2eEnv) {
				close(env.script.release)
				env.script.waitReturned(t)
				g1Call(t, env, "", g1Data)
			}},
			{name: "Failed ignores its context", failed: "ignore", extra: "&error=access_denied", status: 504, after: func(t *testing.T, env *e2eEnv) {
				close(env.script.release)
				env.script.waitReturned(t)
				g1Call(t, env, auth.FailDenied, g1Data)
			}},
		}
		envs := make([]*e2eEnv, len(slow))
		dones := make([]chan struct{}, len(slow))
		states := make([]string, len(slow))
		for i, s := range slow {
			if s.status == 504 {
				var mount interface{}
				mount, dones[i] = callbackDone()
				envs[i] = newE2E(t, mount)
			} else {
				envs[i] = newE2E(t)
			}
			envs[i].fake.configure(func(f *fakeWorkOS) { f.body = []byte(g1Answer) })
			envs[i].script.signedIn, envs[i].script.failed = s.signedIn, s.failed
			states[i] = begun(t, envs[i])
			if s.name == "WorkOS slow" {
				envs[i].gate.holdExchanges(t)
			}
		}
		recs := make([]*httptest.ResponseRecorder, len(slow))
		var wg sync.WaitGroup
		for i, s := range slow {
			wg.Go(func() { recs[i] = envs[i].back(envs[i].b, g1Return(states[i])+s.extra) })
		}
		wg.Wait()
		for i, s := range slow {
			t.Run(s.name, func(t *testing.T) {
				if s.status == 303 {
					wantLocation(t, recs[i], s.location)
				} else {
					wantProblem(t, recs[i], s.status, "request timed out", s.name)
				}
				s.after(t, envs[i])
				if s.status == 504 {
					select {
					case <-dones[i]:
					case <-time.After(10 * time.Second):
						t.Fatal("the callback did not return")
					}
					// The design's failure table: the 504 keeps the flow cookie.
					for _, c := range recs[i].Result().Cookies() {
						if c.Name == flowCookie {
							t.Errorf("the 504 set the flow cookie: %q", recs[i].Header().Values("Set-Cookie"))
						}
					}
					if _, held := envs[i].b.cookies[flowCookie]; !held {
						t.Error("the browser no longer holds the flow cookie after the 504")
					}
				}
				g1Check(t, envs[i], false)
			})
		}
	})
}

// pkg/auth and package app each hold the callback path; this ties the
// redirect_uri sent to WorkOS to the route the app mounts.
func TestW2RedirectURIReachesCallback(t *testing.T) {
	env := newE2E(t)
	rec, state := env.begin(t, env.b, "/invite/abc?data=trip%3D42")
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	redirect, err := url.Parse(location.Query().Get("redirect_uri"))
	if err != nil || redirect.Path == "" {
		t.Fatalf("redirect_uri = %q: %v", location.Query().Get("redirect_uri"), err)
	}
	if redirect.Path != webCallbackPath {
		t.Errorf("redirect_uri path = %q, the app mounts the callback on %q", redirect.Path, webCallbackPath)
	}

	r := httptest.NewRequest(nethttp.MethodGet, "https://a.example"+redirect.Path+"?code=MARKER-code-7f3a&state="+state, nil)
	got := env.send(env.b, r)
	wantLocation(t, got, "/done")
	if call := env.script.next(t); !call.signedIn || call.data != "trip=42" {
		t.Errorf("the result got %+v, want SignedIn with trip=42", call)
	}
}
