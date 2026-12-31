package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	nethttp "net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/pagectx"
	"github.com/gorilla/mux"
)

// pmResult is an app.WebSignIn value with nothing to inject.
type pmResult struct{}

func (this *pmResult) SignedIn(ctx context.Context, who auth.Identity, data string) (string, error) {
	return "/done", nil
}

func (this *pmResult) Failed(ctx context.Context, reason auth.FailReason, data string) string {
	return "/failed"
}

type pmHiddenPage struct{ svc alpha }

func (this pmHiddenPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) { _ = this.svc }

// pmSignInPage begins web sign-in on every GET.
type pmSignInPage struct {
	pkghttp.Controller
	Auth auth.Service
}

func (this pmSignInPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	if err := this.Auth.BeginWebSignIn(w, r, "MARKER-data-7f3a"); err != nil {
		this.RenderPage(w, r, nethttp.StatusBadRequest, aboutPageTmpl, nil)
	}
}

// reportGuard reports, in X-Page-Guard, whether the request's context carries
// the page mark.
func reportGuard(w nethttp.ResponseWriter, r *nethttp.Request) {
	w.Header().Set("X-Page-Guard", fmt.Sprint(pagectx.Guard(r.Context()) == pagectx.ErrFromPage))
	w.WriteHeader(nethttp.StatusOK)
}

type pmGuardPage struct{}

func (this pmGuardPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request)  { reportGuard(w, r) }
func (this pmGuardPage) POST(w pkghttp.ResponseWriter, r *pkghttp.Request) { reportGuard(w, r) }

// pmFormValuePage reads a form value on GET, which makes net/http parse a
// multipart body.
type pmFormValuePage struct{}

func (this pmFormValuePage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	pageHits.Add(1)
	_ = r.FormValue("a")
	w.WriteHeader(nethttp.StatusOK)
}

// What pmRecordResult saw: how many ms ahead each context's deadline was (-1
// for none), and whether SignedIn's context carried the page mark.
var (
	pmSignedInAhead  atomic.Int64
	pmFailedAhead    atomic.Int64
	pmSignedInMarked atomic.Bool
)

func aheadMs(ctx context.Context) int64 {
	deadline, ok := ctx.Deadline()
	if !ok {
		return -1
	}
	return time.Until(deadline).Milliseconds()
}

type pmRecordResult struct{}

func (this *pmRecordResult) SignedIn(ctx context.Context, who auth.Identity, data string) (string, error) {
	pmSignedInAhead.Store(aheadMs(ctx))
	pmSignedInMarked.Store(pagectx.Guard(ctx) == pagectx.ErrFromPage)
	return "/done", nil
}

func (this *pmRecordResult) Failed(ctx context.Context, reason auth.FailReason, data string) string {
	pmFailedAhead.Store(aheadMs(ctx))
	return "/failed"
}

// pmGreeter is a service an app.WebSignIn value has injected.
type pmGreeter interface{ Greet(subject string) }

var pmGreeted atomic.Pointer[string]

type pmGreeterImpl struct{}

func (this *pmGreeterImpl) Greet(subject string) { pmGreeted.Store(&subject) }

type pmInjectedResult struct{ Greeter pmGreeter }

func (this *pmInjectedResult) SignedIn(ctx context.Context, who auth.Identity, data string) (string, error) {
	this.Greeter.Greet(who.Subject)
	return "/done", nil
}

func (this *pmInjectedResult) Failed(ctx context.Context, reason auth.FailReason, data string) string {
	return "/failed"
}

// mountCase is one app of the W13 tables. signIn registers auth.NewService,
// and web also sets the web sign-in keys.
type mountCase struct {
	name   string
	signIn bool
	web    bool
	routes func() []interface{}
	want   string
}

func (this mountCase) start(t *testing.T) any {
	t.Helper()
	var iss *authtest.Issuer
	var web *webSettings
	var services []interface{}
	if this.signIn || this.web {
		iss = authtest.NewIssuer(t)
		services = append(services, auth.NewService)
	}
	if this.web {
		web = &webSettings{base: "http://127.0.0.1:1"}
	}
	return startPanic(t, iss, web, this.routes(), services...)
}

// get and post are specMount bodies adding one route.
func get(path string) func(r *Router) {
	return func(r *Router) { r.HandleFunc(path, hit).Methods("GET") }
}

func post(path string) func(r *Router) {
	return func(r *Router) { r.HandleFunc(path, hit).Methods("POST") }
}

// v1Orders stands in for the generated routes under /v1.
func v1Orders(r *Router) {
	r.HandleFunc("/v1/orders", hit).Methods("GET")
	r.HandleFunc("/v1/orders", hit).Methods("POST")
	r.HandleFunc("/v1/orders/{id}", hit).Methods("GET")
}

// strict is a specMount body that turns StrictSlash on and then runs add.
func strict(add func(r *Router)) func(r *Router) {
	return func(r *Router) {
		r.StrictSlash(true)
		if add != nil {
			add(r)
		}
	}
}

// onBothMounts gives one case per mount kind: the default router, and one a
// mount switched to the escaped path.
func onBothMounts(name, want string, routes func(mount func(func(r *Router)) interface{}) []interface{}) []mountCase {
	return []mountCase{
		{name: name + " (default router)", want: want, routes: func() []interface{} { return routes(specMount) }},
		{name: name + " (UseEncodedPath)", want: want, routes: func() []interface{} { return routes(encodedMount) }},
	}
}

func served(path, method string) string {
	return "app.Page path " + path + " is already served by an earlier route for " + method
}

const (
	callbackTaken = "/auth/web/callback is already answered by a route on the router"
	strictRefused = "StrictSlash is refused in an app with a page or the callback: route "
)

func TestW13MountPanics(t *testing.T) {
	invite := func(extra ...interface{}) func() []interface{} {
		return func() []interface{} {
			return append(extra, Page("/invite/{code}", &invitePage{}))
		}
	}
	cases := []mountCase{
		{name: "page beside the same GET route", want: served("/orders", "GET"), routes: func() []interface{} {
			return []interface{}{specMount(get("/orders")), Page("/orders", &aboutPage{})}
		}},
		{name: "GET and POST page beside a POST route", want: served("/about", "POST"), routes: func() []interface{} {
			return []interface{}{specMount(post("/about")), Page("/about", &invitePage{})}
		}},
		{name: "page beside a slug on a prefix subrouter", want: served("/about", "GET"), routes: func() []interface{} {
			return []interface{}{
				specMount(func(r *Router) { r.PathPrefix("/").Subrouter().HandleFunc("/{slug}", hit).Methods("GET") }),
				Page("/about", &aboutPage{}),
			}
		}},
		{name: "static page after the template that takes it", want: served("/invite/new", "GET"), routes: func() []interface{} {
			return []interface{}{Page("/invite/{code}", &invitePage{}), Page("/invite/new", &aboutPage{})}
		}},
		{name: "page beside the same template", want: served("/invite/{code}", "GET"),
			routes: invite(specMount(get("/invite/{id}")))},

		{name: "page at /health", want: "app.Page path /health is a public path", routes: func() []interface{} {
			return []interface{}{Page("/health", &aboutPage{})}
		}},
		{name: "page at a metadata path", signIn: true, want: "app.Page path " + wellKnown + " is a public path",
			routes: func() []interface{} {
				return []interface{}{Page(wellKnown, &aboutPage{})}
			}},
		{name: "GET page at the connector path", signIn: true, want: "app.Page path /mcp matches the connector path /mcp",
			routes: func() []interface{} {
				return []interface{}{MCP("/mcp", testInfo, &whoamiTools{}), Page("/mcp", &aboutPage{})}
			}},
		{name: "template over the connector path", signIn: true, want: "app.Page path /api/{x} matches the connector path /api/mcp",
			routes: func() []interface{} {
				return []interface{}{Page("/api/{x}", &aboutPage{}), MCP("/api/mcp", testInfo, &whoamiTools{})}
			}},

		{name: "spec GET at the callback", web: true, want: callbackTaken, routes: func() []interface{} {
			return []interface{}{specMount(get(webCallbackPath)), WebSignIn(&pmResult{})}
		}},
		{name: "path pair POST at the callback", web: true, want: callbackTaken, routes: func() []interface{} {
			return []interface{}{webCallbackPath, &postHitController{}, WebSignIn(&pmResult{})}
		}},
		{name: "page at /auth/web/{x}", web: true, want: callbackTaken, routes: func() []interface{} {
			return []interface{}{Page("/auth/web/{x}", &aboutPage{}), WebSignIn(&pmResult{})}
		}},
		{name: "page at /auth/{a}/{b}", web: true, want: callbackTaken, routes: func() []interface{} {
			return []interface{}{WebSignIn(&pmResult{}), Page("/auth/{a}/{b}", &aboutPage{})}
		}},

		{name: "WebSignIn with no auth.Service", want: "app.WebSignIn requires auth.NewService in the service list",
			routes: func() []interface{} { return []interface{}{WebSignIn(&pmResult{})} }},
		{name: "WebSignIn with web sign-in off", signIn: true, want: "app.WebSignIn requires auth_client_id: web sign-in is off",
			routes: func() []interface{} { return []interface{}{WebSignIn(&pmResult{})} }},
		{name: "auth_client_id with no entry", web: true, want: "auth_client_id is set but the routes have no app.WebSignIn entry",
			routes: func() []interface{} { return nil }},
		{name: "auth_client_id with a page and no entry", web: true, want: "auth_client_id is set but the routes have no app.WebSignIn entry",
			routes: invite()},

		{name: "unexported page field", want: "field svc of app.pmHiddenPage is unexported; injected fields must be exported",
			routes: func() []interface{} { return []interface{}{Page("/hidden", &pmHiddenPage{})} }},

		{name: "strict GET /invite/{id}/", want: strictRefused + `^/invite/(?P<v0>[^/]+)[/]?$`,
			routes: invite(specMount(strict(get("/invite/{id}/"))))},
		{name: "strict GET /invite/{id}/status", want: strictRefused + `^/invite/(?P<v0>[^/]+)/status[/]?$`,
			routes: invite(specMount(strict(get("/invite/{id}/status"))))},
		{name: "strict POST /invite/{id}/", want: strictRefused + `^/invite/(?P<v0>[^/]+)[/]?$`,
			routes: invite(specMount(strict(post("/invite/{id}/"))))},
		{name: "strict GET /orders/", want: strictRefused + `^/orders[/]?$`,
			routes: invite(specMount(strict(get("/orders/"))))},
		{name: "strict subrouter", want: strictRefused + `^/s/x[/]?$`,
			routes: invite(specMount(func(r *Router) {
				sub := r.PathPrefix("/s").Subrouter()
				sub.StrictSlash(true)
				sub.HandleFunc("/x/", hit).Methods("GET")
			}))},
		{name: "strict flag and no route", want: strictRefused + `^/health[/]?$`,
			routes: invite(specMount(strict(nil)))},
		{name: "strict flag, no route, a connector", signIn: true, want: strictRefused + `^/health[/]?$`,
			routes: invite(specMount(strict(nil)), MCP("/mcp", testInfo, &whoamiTools{}))},
		{name: "strict GET /orders/ with the callback and no page", web: true, want: strictRefused + `^/orders[/]?$`,
			routes: func() []interface{} {
				return []interface{}{specMount(strict(get("/orders/"))), WebSignIn(&pmResult{})}
			}},
	}
	cases = append(cases, onBothMounts("greedy pattern", served("/q/{x:.+}", "GET"),
		func(mount func(func(r *Router)) interface{}) []interface{} {
			return []interface{}{mount(get("/q/{x:.+}")), Page("/q/{x:.+}", &aboutPage{})}
		})...)
	cases = append(cases, onBothMounts("segment pattern", served("/invite/{code}", "GET"),
		func(mount func(func(r *Router)) interface{}) []interface{} {
			return []interface{}{mount(get("/invite/{id:[^/]+}")), Page("/invite/{code}", &invitePage{})}
		})...)
	for _, c := range []struct{ page, route string }{
		{"/a!b/{x}", "/a!b/{id}"},
		{"/x[1]/{x}", "/x[1]/{id}"},
		{"/q/{x:[^?]+}", "/q/{x:[^?]+}"},
	} {
		cases = append(cases, mountCase{name: c.page + " (UseEncodedPath)", want: served(c.page, "GET"),
			routes: func() []interface{} {
				return []interface{}{encodedMount(get(c.route)), Page(c.page, &aboutPage{})}
			}})
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.start(t); got != c.want {
				t.Fatalf("panic = %#v, want %q", got, c.want)
			}
		})
	}
}

func TestW13NoPanic(t *testing.T) {
	cases := []mountCase{
		{name: "page beside other methods and paths", routes: func() []interface{} {
			return []interface{}{
				specMount(func(r *Router) {
					r.HandleFunc("/invite/{code}", hit).Methods("DELETE")
					r.HandleFunc("/{kind}/{id}", hit).Methods("DELETE")
					r.HandleFunc("/invites/{id}", hit).Methods("GET")
					v1Orders(r)
				}),
				Page("/invite/{code}", &invitePage{}),
			}
		}},
		{name: "page at /auth/{x} with web sign-in", web: true, routes: func() []interface{} {
			return []interface{}{Page("/auth/{x}", &aboutPage{}), WebSignIn(&pmResult{})}
		}},
		{name: "page at /.well-known/{x} with sign-in", signIn: true, routes: func() []interface{} {
			return []interface{}{Page("/.well-known/{x}", &aboutPage{})}
		}},
		{name: "page at /v1/{id} beside the /v1 routes", routes: func() []interface{} {
			return []interface{}{specMount(v1Orders), Page("/v1/{id}", &aboutPage{})}
		}},
		{name: "patterns holding % and a space", routes: func() []interface{} {
			return []interface{}{Page("/p/{x:[0-9%]+}", &aboutPage{}), Page("/s/{x:[a-z ]+}", &aboutPage{})}
		}},
		{name: "pattern rejecting its own text (default router)", routes: func() []interface{} {
			return []interface{}{specMount(get("/q/{x:[^?]+}")), Page("/q/{x:[^?]+}", &aboutPage{})}
		}},
	}
	both := func(name string, routes func(mount func(func(r *Router)) interface{}) []interface{}) {
		cases = append(cases, onBothMounts(name, "", routes)...)
	}
	both("32-hex pattern before the page", func(mount func(func(r *Router)) interface{}) []interface{} {
		return []interface{}{mount(get("/invite/{id:[0-9a-f]{32}}")), Page("/invite/{code}", &invitePage{})}
	})
	both("overlapping pages, narrow first", func(mount func(func(r *Router)) interface{}) []interface{} {
		return []interface{}{mount(v1Orders), Page("/a/{x:[0-9]+}", &aboutPage{}), Page("/a/{y:[0-9a-z]+}", &aboutPage{})}
	})
	both("overlapping pages, wide first", func(mount func(func(r *Router)) interface{}) []interface{} {
		return []interface{}{mount(v1Orders), Page("/a/{y:[0-9a-z]+}", &aboutPage{}), Page("/a/{x:[0-9]+}", &aboutPage{})}
	})
	both("equal digit pattern before the page", func(mount func(func(r *Router)) interface{}) []interface{} {
		return []interface{}{mount(get("/files/{id:[0-9]+}")), Page("/files/{n:[0-9]+}", &aboutPage{})}
	})
	both("wider pattern before the page", func(mount func(func(r *Router)) interface{}) []interface{} {
		return []interface{}{mount(get("/files/{id:[0-9a-z]+}")), Page("/files/{n:[0-9]+}", &aboutPage{})}
	})

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.start(t); got != nil {
				t.Fatalf("the app did not start: %v", got)
			}
		})
	}

	t.Run("StrictSlash with no page and no callback", func(t *testing.T) {
		h, _ := buildPagesApp(t, nil, nil, []interface{}{specMount(strict(get("/orders/")))})
		w := do(h, "GET", "/orders", nil)
		expectStatus(t, w, 301, "GET /orders")
		if got := w.Header().Get("Location"); got != "/orders/" {
			t.Errorf("Location = %q, want /orders/", got)
		}
	})
}

// wantProblem requires the problem with status and detail.
func wantProblem(t *testing.T, w *httptest.ResponseRecorder, status int, detail, what string) {
	t.Helper()
	expectStatus(t, w, status, what)
	if ct := w.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("%s: Content-Type = %q", what, ct)
	}
	var body struct {
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s: body is not a problem: %q: %v", what, w.Body.String(), err)
	}
	if body.Detail != detail {
		t.Errorf("%s: detail = %q, want %q", what, body.Detail, detail)
	}
}

const (
	detailTooLarge = "request body too large"
	detailNotForm  = "form body must be application/x-www-form-urlencoded"
	detailBadForm  = "malformed form body"
	formType       = "application/x-www-form-urlencoded"
)

// failingReader fails the test when anything reads it.
type failingReader struct{ t *testing.T }

func (this failingReader) Read(p []byte) (int, error) {
	this.t.Error("the body was read")
	return 0, io.EOF
}

// countingReader counts the bytes read through it.
type countingReader struct {
	r io.Reader
	n int
}

func (this *countingReader) Read(p []byte) (int, error) {
	n, err := this.r.Read(p)
	this.n += n
	return n, err
}

// formApp is an app with no sign-in, so its pages answer without a token.
func formApp(t *testing.T) (nethttp.Handler, *kvLogger) {
	t.Helper()
	return buildPagesApp(t, nil, nil, []interface{}{
		Page("/invite/{code}", &invitePage{}),
		Page("/fv", &pmFormValuePage{}),
	})
}

// postPage posts body to the invite page; an empty contentType sends none.
func postPage(h nethttp.Handler, contentType string, body io.Reader) *httptest.ResponseRecorder {
	r := httptest.NewRequest(nethttp.MethodPost, "/invite/abc", body)
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestW20PageForms(t *testing.T) {
	const marker = "MARKER-form-7f3a"
	h, log := formApp(t)
	var answers []string
	send := func(contentType string, body io.Reader) *httptest.ResponseRecorder {
		w := postPage(h, contentType, body)
		answers = append(answers, w.Body.String())
		return w
	}
	// reached requires the controller to have run once more and returns the
	// form it read.
	reached := func(w *httptest.ResponseRecorder, before int32, what string) map[string][]string {
		t.Helper()
		expectStatus(t, w, 200, what)
		if got := pageHits.Load() - before; got != 1 {
			t.Fatalf("%s: the controller ran %d times, want 1", what, got)
		}
		return *lastPageForm.Load()
	}
	refused := func(w *httptest.ResponseRecorder, before int32, status int, detail, what string) {
		t.Helper()
		wantProblem(t, w, status, detail, what)
		if got := pageHits.Load() - before; got != 0 {
			t.Errorf("%s: the controller ran %d times, want 0", what, got)
		}
	}

	before := pageHits.Load()
	form := reached(send(formType, strings.NewReader("m="+marker+"&a="+strings.Repeat("x", 65536-len("m="+marker+"&a=")))), before, "65,536 bytes")
	if got := len(form["a"][0]); got != 65536-len("m="+marker+"&a=") {
		t.Errorf("65,536 bytes: a holds %d bytes", got)
	}
	if got := form["m"]; len(got) != 1 || got[0] != marker {
		t.Errorf("65,536 bytes: m = %q", got)
	}

	before = pageHits.Load()
	refused(send(formType, strings.NewReader("m="+marker+"&a="+strings.Repeat("x", 65537-len("m="+marker+"&a=")))),
		before, 413, detailTooLarge, "65,537 bytes")

	before = pageHits.Load()
	form = reached(send(formType+"; charset=UTF-8", strings.NewReader("a=1&m="+marker)), before, "charset parameter")
	if got := form["a"]; len(got) != 1 || got[0] != "1" {
		t.Errorf("charset parameter: a = %q", got)
	}

	var multi bytes.Buffer
	mw := multipart.NewWriter(&multi)
	if err := mw.WriteField("m", marker); err != nil {
		t.Fatal(err)
	}
	mw.Close()
	rows := []struct {
		what, contentType, body string
		status                  int
		detail                  string
	}{
		{"JSON body", "application/json", `{"m":"` + marker + `"}`, 415, detailNotForm},
		{"multipart body", mw.FormDataContentType(), multi.String(), 415, detailNotForm},
		{"JSON body sent as text", "text/plain", `{"m":"` + marker + `"}`, 415, detailNotForm},
		{"malformed form", formType, "m=" + marker + "&a=%zz", 400, detailBadForm},
		{"no Content-Type", "", "m=" + marker, 415, detailNotForm},
		{"Content-Type ;;", ";;", "m=" + marker, 415, detailNotForm},
	}
	for _, row := range rows {
		before = pageHits.Load()
		refused(send(row.contentType, strings.NewReader(row.body)), before, row.status, row.detail, row.what)
	}

	before = pageHits.Load()
	form = reached(send("application/json", nil), before, "empty body sent as JSON")
	if form == nil || len(form) != 0 {
		t.Errorf("empty body: r.PostForm = %#v, want empty and non-nil", form)
	}

	before = pageHits.Load()
	r := httptest.NewRequest(nethttp.MethodPost, "/invite/abc", failingReader{t})
	r.ContentLength = 65537
	r.Header.Set("Content-Type", formType)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	refused(w, before, 413, detailTooLarge, "Content-Length 65537")

	var big bytes.Buffer
	mw = multipart.NewWriter(&big)
	part, err := mw.CreateFormField("a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(bytes.Repeat([]byte("x"), 1<<20)); err != nil {
		t.Fatal(err)
	}
	mw.Close()
	counted := &countingReader{r: &big}
	r = httptest.NewRequest(nethttp.MethodGet, "/fv", counted)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	before = pageHits.Load()
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	expectStatus(t, w, 200, "GET with a 1 MiB multipart body")
	if got := pageHits.Load() - before; got != 1 {
		t.Errorf("GET with a 1 MiB multipart body: the controller ran %d times, want 1", got)
	}
	if counted.n == 0 || counted.n > 65537 {
		t.Errorf("GET with a 1 MiB multipart body: read %d bytes, want 1 to 65,537", counted.n)
	}

	for _, answer := range answers {
		if strings.Contains(answer, marker) {
			t.Errorf("a response holds the form value: %q", answer)
		}
	}
	if text := log.text(); strings.Contains(text, marker) {
		t.Errorf("a log line holds the form value:\n%s", text)
	}
}

func TestW20ChunkedForm(t *testing.T) {
	h, _ := formApp(t)
	// A reader net/http cannot size leaves ContentLength at -1, as a chunked
	// request has it.
	send := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(nethttp.MethodPost, "/invite/abc", struct{ io.Reader }{strings.NewReader(body)})
		if r.ContentLength != -1 {
			t.Fatalf("ContentLength = %d, want -1", r.ContentLength)
		}
		r.Header.Set("Content-Type", formType)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	before := pageHits.Load()
	wantProblem(t, send("a="+strings.Repeat("x", 65535)), 413, detailTooLarge, "65,537 chunked bytes")
	if got := pageHits.Load() - before; got != 0 {
		t.Errorf("65,537 chunked bytes: the controller ran %d times, want 0", got)
	}

	before = pageHits.Load()
	expectStatus(t, send(""), 200, "empty chunked body")
	if got := pageHits.Load() - before; got != 1 {
		t.Fatalf("empty chunked body: the controller ran %d times, want 1", got)
	}
	if form := *lastPageForm.Load(); form == nil || len(form) != 0 {
		t.Errorf("empty chunked body: r.PostForm = %#v, want empty and non-nil", form)
	}

	before = pageHits.Load()
	expectStatus(t, send("a="+strings.Repeat("x", 65534)), 200, "65,536 chunked bytes")
	if got := pageHits.Load() - before; got != 1 {
		t.Errorf("65,536 chunked bytes: the controller ran %d times, want 1", got)
	}
}

// webApp is an app with sign-in and web sign-in against fake, whose requests
// all need a token until Handler() lets pages past the auth layer.
func webApp(t *testing.T, routes []interface{}, services ...interface{}) (*App, *browser, string) {
	t.Helper()
	iss := authtest.NewIssuer(t)
	fake := newFakeWorkOS(t)
	app, _ := newPagesApp(t, iss, &webSettings{base: fake.url()}, routes, append(services, auth.NewService)...)
	b := newBrowser(fake)
	b.token = validToken(iss, a16Resource, nil)
	return app, b, b.token
}

func TestW25WebSignInInjected(t *testing.T) {
	pmGreeted.Store(nil)
	app, b, _ := webApp(t, []interface{}{
		Page("/signin", &pmSignInPage{}),
		WebSignIn(&pmInjectedResult{}),
	}, func() pmGreeter { return &pmGreeterImpl{} })
	h := app.Handler()

	state := b.begin(t, h, "/signin")
	w := b.back(h, "code=MARKER-code-7f3a&state="+state)
	expectStatus(t, w, 303, "the callback")
	if got := w.Header().Get("Location"); got != "/done" {
		t.Errorf("Location = %q, want /done", got)
	}
	if got := b.fake.requests(); got != 1 {
		t.Errorf("WorkOS saw %d requests, want 1", got)
	}
	if got := pmGreeted.Load(); got == nil || *got != "user_01TEST" {
		t.Fatalf("SignedIn did not reach the injected service: greeted %v", got)
	}
}

// wantAhead requires ms to be within the second below want.
func wantAhead(t *testing.T, ms int64, want time.Duration, what string) {
	t.Helper()
	if ms <= want.Milliseconds()-1000 || ms > want.Milliseconds() {
		t.Errorf("%s: deadline %d ms ahead, want about %s", what, ms, want)
	}
}

func TestW18Budget(t *testing.T) {
	orig := timeoutBudget
	t.Cleanup(func() { timeoutBudget = orig })

	timeoutBudget = 9 * time.Second
	app, b, token := webApp(t, []interface{}{
		specMount(func(r *Router) { r.HandleFunc("/v1/deadline", reportDeadline).Methods("GET") }),
		Page("/signin", &pmSignInPage{}),
		WebSignIn(&pmRecordResult{}),
	})
	timeoutBudget = 20 * time.Second
	h := app.Handler()

	var ms int64
	w := do(h, "GET", "/v1/deadline", bearer(token))
	if _, err := fmt.Sscan(w.Header().Get("X-Deadline-Ms"), &ms); err != nil {
		t.Fatalf("X-Deadline-Ms = %q: %v", w.Header().Get("X-Deadline-Ms"), err)
	}
	wantAhead(t, ms, 9*time.Second, "an app.Spec route")

	pmSignedInAhead.Store(0)
	pmFailedAhead.Store(0)
	state := b.begin(t, h, "/signin")
	expectStatus(t, b.back(h, "code=MARKER-code-7f3a&state="+state), 303, "the callback")
	wantAhead(t, pmSignedInAhead.Load(), 7*time.Second, "SignedIn")
	if got := pmFailedAhead.Load(); got != 0 {
		t.Fatalf("Failed ran on a good return: %d", got)
	}

	b.fake.configure(func(f *fakeWorkOS) { f.status = 500 })
	state = b.begin(t, h, "/signin")
	w = b.back(h, "code=MARKER-code-7f3a&state="+state)
	expectStatus(t, w, 303, "the callback after a failed exchange")
	if got := w.Header().Get("Location"); got != "/failed" {
		t.Errorf("Location = %q, want /failed", got)
	}
	wantAhead(t, pmFailedAhead.Load(), 8*time.Second, "Failed")

	t.Run("7 s", func(t *testing.T) {
		timeoutBudget = 7 * time.Second
		got := startPanic(t, authtest.NewIssuer(t), &webSettings{base: "http://127.0.0.1:1"},
			[]interface{}{WebSignIn(&pmResult{})}, auth.NewService)
		if got != "auth: WebCallback budget must be at least 8s" {
			t.Fatalf("panic = %#v", got)
		}
	})
}

func TestPageContextMarked(t *testing.T) {
	pmSignedInMarked.Store(false)
	pmSignedInAhead.Store(0)
	app, b, token := webApp(t, []interface{}{
		specMount(func(r *Router) { r.HandleFunc("/v1/guard", reportGuard).Methods("GET") }),
		Page("/guard", &pmGuardPage{}),
		Page("/signin", &pmSignInPage{}),
		WebSignIn(&pmRecordResult{}),
	})
	h := app.Handler()

	for _, row := range []struct{ method, target, want string }{
		{"GET", "/guard", "true"},
		{"POST", "/guard", "true"},
		{"GET", "/v1/guard", "false"},
	} {
		w := do(h, row.method, row.target, bearer(token))
		expectStatus(t, w, 200, row.method+" "+row.target)
		if got := w.Header().Get("X-Page-Guard"); got != row.want {
			t.Errorf("%s %s: marked = %q, want %s", row.method, row.target, got, row.want)
		}
	}

	state := b.begin(t, h, "/signin")
	expectStatus(t, b.back(h, "code=MARKER-code-7f3a&state="+state), 303, "the callback")
	if pmSignedInAhead.Load() == 0 {
		t.Fatal("SignedIn did not run")
	}
	if !pmSignedInMarked.Load() {
		t.Error("SignedIn's context is not marked")
	}
}

// routeCount is how many routes the router holds, subrouters included.
func routeCount(t *testing.T, router *mux.Router) int {
	t.Helper()
	n := 0
	if err := router.Walk(func(*mux.Route, *mux.Router, []*mux.Route) error {
		n++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestC1MountPagesNothing(t *testing.T) {
	log := &kvLogger{}
	singletons := map[reflect.Type]reflect.Value{}
	router := newRouter(log, singletons, []interface{}{specMount(strict(get("/orders/")))})
	before, lines := routeCount(t, router), len(log.lines())

	logged, isPublic, isWebApp := mountPages(router, nil, nil, nil, nil, false, nil, nil, 10*time.Second, logger.Logger(log), singletons)
	if logged != nil || isPublic != nil || isWebApp != nil {
		t.Fatalf("mountPages = %v, %t, %t; want a nil list, a nil isPublic and a nil isWebApp", logged, isPublic != nil, isWebApp != nil)
	}
	if got := routeCount(t, router); got != before {
		t.Errorf("the router holds %d routes, was %d", got, before)
	}
	if got := len(log.lines()); got != lines {
		t.Errorf("mountPages logged %d lines", got-lines)
	}

	app, _ := newPagesApp(t, authtest.NewIssuer(t), nil, []interface{}{specMount(get("/orders"))}, auth.NewService)
	if app.logged != nil || app.isPublic != nil {
		t.Errorf("App.logged = %v, App.isPublic set = %t; want neither", app.logged, app.isPublic != nil)
	}
	if app.budget != 10*time.Second {
		t.Errorf("App.budget = %s, want 10s", app.budget)
	}
}

func TestMountPagesLoggedAndPublic(t *testing.T) {
	iss := authtest.NewIssuer(t)
	app, log := newPagesApp(t, iss, &webSettings{base: "http://127.0.0.1:1"}, []interface{}{
		specMount(func(r *Router) {
			r.HandleFunc("/invite/{code}", hit).Methods("DELETE")
			r.HandleFunc("/orders", hit).Methods("GET")
		}),
		Page("/invite/{code}", &invitePage{}),
		Page("/about", &aboutPage{}),
		WebSignIn(&pmResult{}),
	}, auth.NewService)

	want := []struct{ template, re, prefix, masked string }{
		{"/invite/{code}", `^/invite/(?P<v0>[^/]+)$`, "/invite/", "/invite/…"},
		{"/about", `^/about$`, "", ""},
		{webCallbackPath, `^/auth/web/callback$`, "", ""},
	}
	if len(app.logged) != len(want) {
		t.Fatalf("App.logged holds %d routes, want %d: %+v", len(app.logged), len(want), app.logged)
	}
	for i, w := range want {
		got := app.logged[i]
		if got.template != w.template || got.re.String() != w.re || got.prefix != w.prefix || got.masked != w.masked {
			t.Errorf("logged[%d] = {%q %q %q %q}, want %+v", i, got.template, got.re, got.prefix, got.masked, w)
		}
	}

	for _, row := range []struct {
		method, target string
		want           bool
	}{
		{"GET", "/invite/abc", true},
		{"POST", "/invite/abc", true},
		{"DELETE", "/invite/abc", false},
		{"PUT", "/invite/abc", false},
		{"GET", "/about", true},
		{"POST", "/about", false},
		{"GET", webCallbackPath + "?code=x", true},
		{"POST", webCallbackPath, false},
		{"GET", "/orders", false},
		{"GET", "/health", false},
		{"GET", "/nope", false},
		{"GET", "/invite/a%2Fb", false},
		{"GET", "/invite%2Fabc", true},
		{"GET", "/invite/abc/", false},
		{"GET", "//invite/abc", false},
		{"GET", "/invite/../invite/abc", false},
		{"GET", "/x/../about", false},
	} {
		if got := app.isPublic(httptest.NewRequest(row.method, row.target, nil)); got != row.want {
			t.Errorf("isPublic(%s %s) = %t, want %t", row.method, row.target, got, row.want)
		}
	}

	// Under a mount that matches the escaped path, the router hands the page
	// an encoded slash in its variable; the decoded path keeps it private.
	encoded, _ := newPagesApp(t, nil, nil, []interface{}{
		encodedMount(get("/orders")),
		Page("/invite/{code}", &invitePage{}),
	})
	for _, row := range []struct {
		target string
		want   bool
	}{
		{"/invite/abc", true},
		{"/invite/a%2Fb", false},
		{"/invite%2Fabc", false},
		{"/orders", false},
	} {
		if got := encoded.isPublic(httptest.NewRequest("GET", row.target, nil)); got != row.want {
			t.Errorf("UseEncodedPath: isPublic(GET %s) = %t, want %t", row.target, got, row.want)
		}
	}

	var routes []string
	for _, line := range log.find("route: ") {
		routes = append(routes, fmt.Sprint(line.kv["method"], " ", line.kv["path"]))
	}
	wantRoutes := "GET /health|GET /invite/{code}|POST /invite/{code}|GET /about|GET /auth/web/callback"
	if got := strings.Join(routes, "|"); got != wantRoutes {
		t.Errorf("route lines = %q, want %q", got, wantRoutes)
	}
}
