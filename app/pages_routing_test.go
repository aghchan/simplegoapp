package app

import (
	"encoding/json"
	"fmt"
	nethttp "net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/gorilla/mux"
)

// pathMarker stands for a page's capability: it is sent as the path variable
// and in query values, and must reach no log line and no problem.
const pathMarker = "MARKER-path-7f3a"

const detailNoRoute = "no such route"

// pagesBed is a pages app under test with what its requests need.
type pagesBed struct {
	h     nethttp.Handler
	log   *kvLogger
	token string
	fake  *fakeWorkOS
}

// newPagesBed builds an app with sign-in registered; web also switches web
// sign-in on, against a fake WorkOS.
func newPagesBed(t *testing.T, web bool, routes ...interface{}) *pagesBed {
	t.Helper()
	iss := authtest.NewIssuer(t)
	bed := &pagesBed{fake: newFakeWorkOS(t), token: validToken(iss, a16Resource, nil)}
	var settings *webSettings
	if web {
		settings = &webSettings{base: bed.fake.url()}
	}
	bed.h, bed.log = buildPagesApp(t, iss, settings, routes, auth.NewService)
	return bed
}

// answer is one response with the log lines its request wrote.
type answer struct {
	*httptest.ResponseRecorder
	lines []kvLine
}

func (this *pagesBed) serve(r *nethttp.Request, token bool) answer {
	if token {
		r.Header.Set("Authorization", "Bearer "+this.token)
	}
	before := len(this.log.lines())
	w := httptest.NewRecorder()
	this.h.ServeHTTP(w, r)
	return answer{ResponseRecorder: w, lines: this.log.lines()[before:]}
}

func (this *pagesBed) send(method, target string, token bool) answer {
	return this.serve(httptest.NewRequest(method, target, nil), token)
}

// sendBody sends body with contentType.
func (this *pagesBed) sendBody(method, target string, token bool, contentType, body string) answer {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	return this.serve(r, token)
}

// find gives the answer's lines with the message msg.
func (this answer) find(msg string) []kvLine {
	var out []kvLine
	for _, l := range this.lines {
		if l.msg == msg {
			out = append(out, l)
		}
	}
	return out
}

// one requires exactly one line with the message msg.
func (this answer) one(t *testing.T, msg, what string) kvLine {
	t.Helper()
	found := this.find(msg)
	if len(found) != 1 {
		t.Fatalf("%s: %d %q lines, want 1: %v", what, len(found), msg, this.lines)
	}
	return found[0]
}

// wantLogged requires the request line's path to be want.
func (this answer) wantLogged(t *testing.T, want, what string) {
	t.Helper()
	if got := this.one(t, "request", what).kv["path"]; got != want {
		t.Errorf("%s: request line path = %q, want %q", what, got, want)
	}
}

// wantKeys requires line to carry exactly keys.
func wantKeys(t *testing.T, line kvLine, what string, keys ...string) {
	t.Helper()
	var got []string
	for k := range line.kv {
		got = append(got, k)
	}
	sort.Strings(got)
	sort.Strings(keys)
	if strings.Join(got, ",") != strings.Join(keys, ",") {
		t.Errorf("%s: %q line keys = %v, want %v", what, line.msg, got, keys)
	}
}

// instance is the problem body's instance member and whether it has one.
func (this answer) instance(t *testing.T, what string) (string, bool) {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(this.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s: body is not a problem: %q: %v", what, this.Body.String(), err)
	}
	got, has := body["instance"]
	return fmt.Sprint(got), has
}

// wantInstance requires the problem's instance to be want, absent for "".
func (this answer) wantInstance(t *testing.T, want, what string) {
	t.Helper()
	got, has := this.instance(t, what)
	switch {
	case want == "" && has:
		t.Errorf("%s: instance = %q, want none", what, got)
	case want != "" && got != want:
		t.Errorf("%s: instance = %q (present %v), want %q", what, got, has, want)
	}
}

// wantLogsWithout requires that no log line of the answer holds s, in its
// message, a key or a value.
func (this answer) wantLogsWithout(t *testing.T, s, what string) {
	t.Helper()
	for _, l := range this.lines {
		if text := fmt.Sprintf("%s %v", l.msg, l.kv); strings.Contains(text, s) {
			t.Errorf("%s: a log line holds %q: %s", what, s, text)
		}
	}
}

// wantNoMarker requires the marker in no log line, response header or body.
func (this answer) wantNoMarker(t *testing.T, what string) {
	t.Helper()
	this.wantLogsWithout(t, pathMarker, what)
	this.wantHeadersNoMarker(t, what)
	if strings.Contains(this.Body.String(), pathMarker) {
		t.Errorf("%s: the body holds the marker: %s", what, this.Body.String())
	}
}

func (this answer) wantHeadersNoMarker(t *testing.T, what string) {
	t.Helper()
	for name, values := range this.Header() {
		if strings.Contains(name+strings.Join(values, " "), pathMarker) {
			t.Errorf("%s: header %s holds the marker: %q", what, name, values)
		}
	}
}

func (this answer) wantNoLocation(t *testing.T, what string) {
	t.Helper()
	if got, has := this.Header()["Location"]; has {
		t.Errorf("%s: Location = %q, want none", what, got)
	}
}

// want404 requires the unmatched-route problem with no Location and no
// instance.
func (this answer) want404(t *testing.T, what string) {
	t.Helper()
	wantProblem(t, this.ResponseRecorder, 404, detailNoRoute, what)
	this.wantNoLocation(t, what)
	this.wantInstance(t, "", what)
}

// want401 requires the auth layer's 401, with no Location.
func (this answer) want401(t *testing.T, what string) {
	t.Helper()
	expectStatus(t, this.ResponseRecorder, 401, what)
	this.wantNoLocation(t, what)
}

// wantPage requires that a page answered 200 and ran once since before.
func (this answer) wantPage(t *testing.T, before int32, what string) {
	t.Helper()
	expectStatus(t, this.ResponseRecorder, 200, what)
	if got := pageHits.Load() - before; got != 1 {
		t.Errorf("%s: a page ran %d times, want 1", what, got)
	}
}

// reportChain reports what of the chain a handler ran under: the caller and
// the request's deadline.
func reportChain(w nethttp.ResponseWriter, r *nethttp.Request) {
	id, ok := auth.FromContext(r.Context())
	w.Header().Set("X-Identity-Ok", fmt.Sprint(ok))
	w.Header().Set("X-Identity-Subject", id.Subject)
	reportDeadline(w, r)
}

type prChainPage struct{}

func (this prChainPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) { reportChain(w, r) }

// prFirstPage and prSecondPage tell two pages apart by their bodies.
type prFirstPage struct{}

func (this prFirstPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	pageHits.Add(1)
	w.Write([]byte("first"))
}

type prSecondPage struct{}

func (this prSecondPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	pageHits.Add(1)
	w.Write([]byte("second"))
}

func TestW11PublicRouting(t *testing.T) {
	const tmpl = "/invite/{code}"
	callbackQuery := "?code=" + pathMarker + "&state=" + pathMarker

	t.Run("default router", func(t *testing.T) {
		bed := newPagesBed(t, true,
			specMount(get("/v1/things")),
			Page(tmpl, &invitePage{}),
			WebSignIn(&pmResult{}),
		)

		before := pageHits.Load()
		a := bed.send("GET", "/invite/"+pathMarker, false)
		a.wantPage(t, before, "GET the page")
		a.wantLogged(t, tmpl, "GET the page")
		a.wantLogsWithout(t, pathMarker, "GET the page")

		before = pageHits.Load()
		bed.send("POST", "/invite/abc", false).wantPage(t, before, "an empty POST")
		before = pageHits.Load()
		lastPageForm.Store(nil)
		bed.sendBody("POST", "/invite/abc", false, formType, "a=1").wantPage(t, before, "a form POST")
		if form := lastPageForm.Load(); form == nil || len((*form)["a"]) != 1 || (*form)["a"][0] != "1" {
			t.Errorf("a form POST: the page read %v, want a=1", form)
		}

		a = bed.send("GET", webCallbackPath+callbackQuery, false)
		expectStatus(t, a.ResponseRecorder, 303, "the callback")
		a.wantLogged(t, webCallbackPath, "the callback")
		a.wantNoMarker(t, "the callback")

		before, apiBefore := pageHits.Load(), appHits.Load()
		for _, row := range []struct{ method, target string }{
			{"GET", "/v1/things"},
			{"PUT", "/invite/abc"},
			{"HEAD", "/invite/abc"},
			{"POST", webCallbackPath + callbackQuery},
			{"HEAD", webCallbackPath + callbackQuery},
			{"GET", "/invite/a%2Fb"},
			{"GET", "/invite/../x"},
			{"GET", "/invite/abc/"},
			{"GET", "/invite/.."},
			{"GET", "/invite/."},
			{"GET", "/invite/%2E%2E"},
		} {
			what := row.method + " " + row.target + " without a token"
			a := bed.send(row.method, row.target, false)
			a.want401(t, what)
			a.wantNoMarker(t, what)
		}
		if got := bed.fake.requests(); got != 0 {
			t.Errorf("WorkOS saw %d requests, want 0", got)
		}

		for _, row := range []struct{ target, logged string }{
			{"/invite/..", tmpl},
			{"/invite/.", tmpl},
			{"/invite/%2E%2E", tmpl},
			{"/invite/abc/", "/invite/…"},
			{"/invite/a%2Fb", "/invite/…"},
			{"/invite/../x", "/invite/…"},
		} {
			what := "GET " + row.target + " with a token"
			a := bed.send("GET", row.target, true)
			a.want404(t, what)
			a.wantLogged(t, row.logged, what)
		}
		if got := pageHits.Load() - before; got != 0 {
			t.Errorf("a page ran %d times on refused requests", got)
		}
		if got := appHits.Load() - apiBefore; got != 0 {
			t.Errorf("an API handler ran %d times on refused requests", got)
		}

		before = pageHits.Load()
		a = bed.send("GET", "/invite%2F"+pathMarker, false)
		a.wantPage(t, before, "GET /invite%2F<marker>")
		a.wantLogged(t, tmpl, "GET /invite%2F<marker>")
		a.wantLogsWithout(t, pathMarker, "GET /invite%2F<marker>")

		a = bed.send("GET", "/auth/web%2Fcallback"+callbackQuery, false)
		expectStatus(t, a.ResponseRecorder, 303, "GET /auth/web%2Fcallback")
		a.wantLogged(t, webCallbackPath, "GET /auth/web%2Fcallback")
		a.wantNoMarker(t, "GET /auth/web%2Fcallback")
	})

	t.Run("UseEncodedPath mount", func(t *testing.T) {
		bed := newPagesBed(t, true,
			encodedMount(get("/v1/things")),
			Page(tmpl, &invitePage{}),
			Page("/a!b/{x}", &aboutPage{}),
			WebSignIn(&pmResult{}),
		)

		before := pageHits.Load()
		bed.send("GET", "/invite/a%2Fb", false).want401(t, "GET /invite/a%2Fb")
		if got := pageHits.Load() - before; got != 0 {
			t.Errorf("GET /invite/a%%2Fb: the page ran %d times", got)
		}
		bed.send("GET", "/invite/abc", false).wantPage(t, before, "GET /invite/abc")
		before = pageHits.Load()
		bed.send("GET", "/a!b/x", false).wantPage(t, before, "GET /a!b/x")

		before = pageHits.Load()
		for _, row := range []struct{ target, logged string }{
			{"/invite%2F" + pathMarker, tmpl},
			{"/auth/web%2Fcallback" + callbackQuery, webCallbackPath},
		} {
			a := bed.send("GET", row.target, false)
			a.want401(t, "GET "+row.target+" without a token")
			a.wantInstance(t, "", "GET "+row.target+" without a token")
			a.wantNoMarker(t, "GET "+row.target+" without a token")

			a = bed.send("GET", row.target, true)
			a.want404(t, "GET "+row.target+" with a token")
			a.wantLogged(t, row.logged, "GET "+row.target+" with a token")
			a.wantNoMarker(t, "GET "+row.target+" with a token")
		}
		if got := pageHits.Load() - before; got != 0 {
			t.Errorf("a page ran %d times on an escaped slash in its fixed text", got)
		}
		if got := bed.fake.requests(); got != 0 {
			t.Errorf("WorkOS saw %d requests, want 0", got)
		}
	})

	t.Run("the callback with a trailing slash", func(t *testing.T) {
		for name, routes := range map[string][]interface{}{
			"with a page":         {Page(tmpl, &invitePage{}), WebSignIn(&pmResult{})},
			"with the entry only": {WebSignIn(&pmResult{})},
		} {
			t.Run(name, func(t *testing.T) {
				bed := newPagesBed(t, true, routes...)
				target := webCallbackPath + "/" + callbackQuery

				a := bed.send("GET", target, false)
				a.want401(t, "without a token")
				a.wantNoMarker(t, "without a token")

				a = bed.send("GET", target, true)
				wantProblem(t, a.ResponseRecorder, 404, detailNoRoute, "with a token")
				a.wantNoLocation(t, "with a token")
				a.wantNoMarker(t, "with a token")
				if got := bed.fake.requests(); got != 0 {
					t.Errorf("WorkOS saw %d requests, want 0", got)
				}
			})
		}
	})

	t.Run("web sign-in off", func(t *testing.T) {
		bed := newPagesBed(t, false, Page(tmpl, &invitePage{}))
		bed.send("GET", webCallbackPath, false).want401(t, "the callback path without a token")
		a := bed.send("GET", webCallbackPath, true)
		wantProblem(t, a.ResponseRecorder, 404, detailNoRoute, "the callback path with a token")

		before := pageHits.Load()
		bed.send("GET", "/invite/abc", false).wantPage(t, before, "the page")
	})

	t.Run("a SetAuthMiddleware hook", func(t *testing.T) {
		pkghttp.SetAuthMiddleware(func(next nethttp.Handler) nethttp.Handler {
			return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
				w.Header().Set("X-Hook", "refused")
				w.WriteHeader(nethttp.StatusForbidden)
			})
		})
		t.Cleanup(func() { pkghttp.SetAuthMiddleware(nil) })

		h, log := buildPagesApp(t, nil, nil, []interface{}{
			specMount(get("/v1/things")),
			Page(tmpl, &invitePage{}),
		})
		bed := &pagesBed{h: h, log: log}

		before, apiBefore := pageHits.Load(), appHits.Load()
		bed.send("GET", "/invite/abc", false).wantPage(t, before, "the page")

		for _, target := range []string{"/v1/things", "/invite/abc/", "/invite/.."} {
			a := bed.send("GET", target, false)
			expectStatus(t, a.ResponseRecorder, 403, "GET "+target)
			if got := a.Header().Get("X-Hook"); got != "refused" {
				t.Errorf("GET %s: X-Hook = %q, want the hook's refusal", target, got)
			}
		}
		if got := appHits.Load() - apiBefore; got != 0 {
			t.Errorf("the API handler ran %d times past the hook", got)
		}
	})

	t.Run("only the auth layer is skipped", func(t *testing.T) {
		bed := newPagesBed(t, false,
			specMount(func(r *Router) { r.HandleFunc("/v1/chain", reportChain).Methods("GET") }),
			Page("/chain/{code}", &prChainPage{}),
		)
		wantChain := func(a answer, what, identityOk, subject string) {
			t.Helper()
			expectStatus(t, a.ResponseRecorder, 200, what)
			if got := a.Header().Get("X-Request-Id"); len(got) != 16 {
				t.Errorf("%s: X-Request-Id = %q, want RequestID's 16 hex digits", what, got)
			}
			if got := a.Header().Get("Access-Control-Allow-Origin"); got != "*" {
				t.Errorf("%s: Access-Control-Allow-Origin = %q, want CORS's *", what, got)
			}
			ms, err := strconv.ParseInt(a.Header().Get("X-Deadline-Ms"), 10, 64)
			if err != nil {
				t.Fatalf("%s: X-Deadline-Ms = %q, want TimeoutMW's deadline", what, a.Header().Get("X-Deadline-Ms"))
			}
			wantAhead(t, ms, 10*time.Second, what)
			if got := a.Header().Get("X-Identity-Ok"); got != identityOk {
				t.Errorf("%s: a verified caller = %s, want %s", what, got, identityOk)
			}
			if got := a.Header().Get("X-Identity-Subject"); got != subject {
				t.Errorf("%s: subject = %q, want %q", what, got, subject)
			}
			line := a.one(t, "request", what)
			if line.kv["request_id"] != a.Header().Get("X-Request-Id") || line.kv["status"] != 200 {
				t.Errorf("%s: request line = %v", what, line.kv)
			}
		}

		wantChain(bed.send("GET", "/chain/abc", false), "the page without a token", "false", "")
		// The auth layer is skipped, not run and ignored: a page never sees
		// a verified caller.
		wantChain(bed.send("GET", "/chain/abc", true), "the page with a token", "false", "")
		wantChain(bed.send("GET", "/v1/chain", true), "an API route with a token", "true", "user-1")
		bed.send("GET", "/v1/chain", false).want401(t, "an API route without a token")

		a := bed.send("GET", "/v1/chain", true)
		a.wantLogged(t, "/v1/chain", "an API route")
		a = bed.send("GET", "/v1/nope", true)
		wantProblem(t, a.ResponseRecorder, 404, detailNoRoute, "an unmatched API path")
		a.wantInstance(t, "/v1/nope", "an unmatched API path")
		a.wantLogged(t, "/v1/nope", "an unmatched API path")
	})
}

func TestW12PagePaths(t *testing.T) {
	const tmpl = "/invite/{code}"

	t.Run("a templated page", func(t *testing.T) {
		bed := newPagesBed(t, false, Page(tmpl, &invitePage{}))
		before := pageHits.Load()
		bed.send("GET", "/invite/abc", false).wantPage(t, before, "GET /invite/abc")
		before = pageHits.Load()
		bed.send("GET", "/invite/abc/x", false).want401(t, "GET /invite/abc/x")
		bed.send("GET", "/invite/", false).want401(t, "GET /invite/")
		if got := pageHits.Load() - before; got != 0 {
			t.Errorf("the page ran %d times off its path", got)
		}
	})

	t.Run("a static page with an API route of another method", func(t *testing.T) {
		bed := newPagesBed(t, false, Page("/about", &aboutPage{}), specMount(post("/about")))
		before, apiBefore := pageHits.Load(), appHits.Load()
		bed.send("GET", "/about", false).wantPage(t, before, "GET /about")
		bed.send("POST", "/about", false).want401(t, "POST /about without a token")
		if got := appHits.Load() - apiBefore; got != 0 {
			t.Fatalf("the API handler ran %d times without a token", got)
		}
		expectStatus(t, bed.send("POST", "/about", true).ResponseRecorder, 200, "POST /about with a token")
		if got := appHits.Load() - apiBefore; got != 1 {
			t.Errorf("the API handler ran %d times, want 1", got)
		}
	})

	t.Run("beside the connector", func(t *testing.T) {
		bed := newPagesBed(t, false, MCP("/mcp", testInfo, &whoamiTools{}), Page(tmpl, &invitePage{}))
		w := mcpPost(bed.h, "/mcp", whoamiCall, bed.token)
		expectStatus(t, w, 200, "the connector")
		if decodeToolResult(t, w).IsError {
			t.Errorf("the connector's tool failed: %s", w.Body.String())
		}
		expectStatus(t, mcpPost(bed.h, "/mcp", whoamiCall, ""), 401, "the connector without a token")
		before := pageHits.Load()
		bed.send("GET", "/invite/abc", false).wantPage(t, before, "GET /invite/abc")
	})

	t.Run("an earlier MatcherFunc route", func(t *testing.T) {
		bed := newPagesBed(t, false,
			specMount(func(r *Router) {
				r.NewRoute().MatcherFunc(func(r *nethttp.Request, _ *mux.RouteMatch) bool {
					return r.Header.Get("X-Test") == "1"
				}).HandlerFunc(hit)
			}),
			Page(tmpl, &invitePage{}),
		)
		withHeader := func(token bool) answer {
			r := httptest.NewRequest("GET", "/invite/abc", nil)
			r.Header.Set("X-Test", "1")
			return bed.serve(r, token)
		}

		before, apiBefore := pageHits.Load(), appHits.Load()
		withHeader(false).want401(t, "with the header and no token")
		if pageHits.Load() != before || appHits.Load() != apiBefore {
			t.Fatal("a handler ran with the header and no token")
		}
		expectStatus(t, withHeader(true).ResponseRecorder, 200, "with the header and a token")
		if pageHits.Load() != before || appHits.Load()-apiBefore != 1 {
			t.Errorf("with the header and a token: page ran %d times, API handler %d, want 0 and 1",
				pageHits.Load()-before, appHits.Load()-apiBefore)
		}
		bed.send("GET", "/invite/abc", false).wantPage(t, before, "without the header")
	})

	// earlierWins is an app whose API route takes some of the page's paths:
	// taken is not public, free reaches the page, and both show the template.
	earlierWins := func(t *testing.T, route, taken, free string) {
		t.Helper()
		bed := newPagesBed(t, false, specMount(get(route)), Page(tmpl, &invitePage{}))
		before, apiBefore := pageHits.Load(), appHits.Load()

		a := bed.send("GET", taken, false)
		a.want401(t, "GET "+taken+" without a token")
		a.wantLogged(t, tmpl, "GET "+taken+" without a token")
		a.wantInstance(t, "", "GET "+taken+" without a token")
		if pageHits.Load() != before || appHits.Load() != apiBefore {
			t.Fatalf("GET %s: a handler ran without a token", taken)
		}
		a = bed.send("GET", taken, true)
		expectStatus(t, a.ResponseRecorder, 200, "GET "+taken+" with a token")
		a.wantLogged(t, tmpl, "GET "+taken+" with a token")
		if pageHits.Load() != before || appHits.Load()-apiBefore != 1 {
			t.Errorf("GET %s with a token: page ran %d times, API handler %d, want 0 and 1",
				taken, pageHits.Load()-before, appHits.Load()-apiBefore)
		}

		a = bed.send("GET", free, false)
		a.wantPage(t, before, "GET "+free)
		a.wantLogged(t, tmpl, "GET "+free)
	}
	t.Run("an earlier route with a narrower pattern", func(t *testing.T) {
		earlierWins(t, "/invite/{id:[0-9a-f]{32}}", "/invite/0123456789abcdef0123456789abcdef", "/invite/abc")
	})
	t.Run("an earlier route with a variable first segment", func(t *testing.T) {
		earlierWins(t, "/{kind:[a-z]+}/{id:[0-9]+}", "/invite/123", "/invite/abc")
	})

	t.Run("two pages whose patterns overlap", func(t *testing.T) {
		body := func(bed *pagesBed, target string) string {
			t.Helper()
			before := pageHits.Load()
			a := bed.send("GET", target, false)
			a.wantPage(t, before, "GET "+target)
			return a.Body.String()
		}

		bed := newPagesBed(t, false,
			Page("/a/{x:[0-9]+}", &prFirstPage{}),
			Page("/a/{y:[0-9a-z]+}", &prSecondPage{}),
		)
		if got := body(bed, "/a/12"); got != "first" {
			t.Errorf("narrow then wide, GET /a/12: %q page, want first", got)
		}
		if got := body(bed, "/a/ab"); got != "second" {
			t.Errorf("narrow then wide, GET /a/ab: %q page, want second", got)
		}

		bed = newPagesBed(t, false,
			Page("/a/{y:[0-9a-z]+}", &prFirstPage{}),
			Page("/a/{x:[0-9]+}", &prSecondPage{}),
		)
		for _, target := range []string{"/a/12", "/a/ab"} {
			if got := body(bed, target); got != "first" {
				t.Errorf("wide then narrow, GET %s: %q page, want first", target, got)
			}
		}
	})

	t.Run("an API route with the page's whole pattern", func(t *testing.T) {
		bed := newPagesBed(t, false,
			specMount(get("/files/{id:[0-9]+}")),
			Page("/files/{n:[0-9]+}", &invitePage{}),
		)
		before, apiBefore := pageHits.Load(), appHits.Load()
		bed.send("GET", "/files/12", false).want401(t, "GET /files/12 without a token")
		expectStatus(t, bed.send("GET", "/files/12", true).ResponseRecorder, 200, "GET /files/12 with a token")
		if got := appHits.Load() - apiBefore; got != 1 {
			t.Errorf("the API handler ran %d times, want 1", got)
		}
		if got := pageHits.Load() - before; got != 0 {
			t.Errorf("the page ran %d times, want 0", got)
		}
	})
}

func TestW22PublicCheckOnce(t *testing.T) {
	iss := authtest.NewIssuer(t)
	app, log := newPagesApp(t, iss, nil, []interface{}{
		specMount(get("/orders")),
		Page("/invite/{code}", &invitePage{}),
	}, auth.NewService)
	// Buffered runs a public request on its own goroutine, so the count is
	// atomic.
	var calls atomic.Int32
	check := app.isPublic
	app.isPublic = func(r *nethttp.Request) bool {
		calls.Add(1)
		return check(r)
	}
	bed := &pagesBed{h: app.Handler(), log: log, token: validToken(iss, a16Resource, nil)}

	for _, row := range []struct {
		what, target string
		token        bool
		upgrade      string
		status       int
	}{
		{"a page request", "/invite/abc", false, "", 200},
		{"an API request with a token", "/orders", true, "", 200},
		{"an API request with Upgrade: websocket", "/orders", true, "websocket", 200},
	} {
		calls.Store(0)
		r := httptest.NewRequest("GET", row.target, nil)
		if row.upgrade != "" {
			r.Header.Set("Upgrade", row.upgrade)
		}
		a := bed.serve(r, row.token)
		expectStatus(t, a.ResponseRecorder, row.status, row.what)
		if got := calls.Load(); got != 1 {
			t.Errorf("%s: the public check ran %d times, want 1", row.what, got)
		}
	}
}

func TestW22PublicSkipNoStoredAnswer(t *testing.T) {
	var checks, guarded, reached int
	isPublic := func(*nethttp.Request) bool {
		checks++
		return false
	}
	authLayer := func(next nethttp.Handler) nethttp.Handler {
		return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
			guarded++
			w.WriteHeader(nethttp.StatusUnauthorized)
		})
	}
	h := publicSkip(isPublic, authLayer)(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		reached++
	}))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/orders", nil))
	if checks != 1 || guarded != 1 || reached != 0 || w.Code != nethttp.StatusUnauthorized {
		t.Errorf("no stored answer: %d checks, auth layer ran %d times, handler %d times, status %d; want 1, 1, 0 and 401",
			checks, guarded, reached, w.Code)
	}
}
