package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/http/apierror"
	"github.com/aghchan/simplegoapp/pkg/pagectx"
	"github.com/gorilla/mux"
)

var failingPageTmpl = pkghttp.NewPage(testPagesFS, "testdata/pages/fails.html")

// lpCutSeen is told when lpModePage has run a request the test cut.
var lpCutSeen = make(chan struct{}, 1)

// lpModePage is the invite page with the failures a page can have, picked by
// the query value mode. Each failure quotes the page's code.
type lpModePage struct{ pkghttp.Controller }

func (this lpModePage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	pageHits.Add(1)
	code := mux.Vars(r)["code"]
	switch r.URL.Query().Get("mode") {
	case "template":
		this.RenderPage(w, r, nethttp.StatusOK, failingPageTmpl, code)
	case "problem":
		this.Problem(w, r, errors.New("plain error "+code))
	case "panic":
		panic("panic value " + code)
	case "cut":
		this.RenderPage(w, r, nethttp.StatusOK, invitePageTmpl, code)
		lpCutSeen <- struct{}{}
	default:
		this.RenderPage(w, r, nethttp.StatusOK, invitePageTmpl, code)
	}
}

func (this lpModePage) POST(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	pageHits.Add(1)
	this.RenderPage(w, r, nethttp.StatusOK, invitePageTmpl, mux.Vars(r)["code"])
}

// lpAPI is an API controller whose handlers write Controller's log lines.
type lpAPI struct{ pkghttp.Controller }

// lpErrText is the plain error lpAPI.fail passes to Problem.
const lpErrText = "plain error " + pathMarker

func (this *lpAPI) fail(w nethttp.ResponseWriter, r *nethttp.Request) {
	appHits.Add(1)
	this.Problem(w, r, errors.New(lpErrText))
}

func (this *lpAPI) params(w nethttp.ResponseWriter, r *nethttp.Request) {
	var in struct {
		N int `schema:"n"`
	}
	if err := this.ParseParams(r, &in); err != nil {
		this.Problem(w, r, apierror.Invalid("bad query"))
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (this *lpAPI) body(w nethttp.ResponseWriter, r *nethttp.Request) {
	var in struct {
		N int `json:"n"`
	}
	if err := this.ParseBody(r, &in); err != nil {
		this.Problem(w, r, apierror.Invalid("bad body"))
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

// upgrade calls Upgrade, which fails on a request with no handshake headers.
func (this *lpAPI) upgrade(w nethttp.ResponseWriter, r *nethttp.Request) {
	appHits.Add(1)
	this.Upgrade(w, r)
}

// lpUnencodable fails to encode, with the marker in its error's text.
type lpUnencodable struct{}

func (lpUnencodable) MarshalJSON() ([]byte, error) {
	return nil, errors.New("cannot encode " + pathMarker)
}

func (this *lpAPI) encode(w nethttp.ResponseWriter, r *nethttp.Request) {
	appHits.Add(1)
	this.Respond(w, r, nethttp.StatusOK, lpUnencodable{})
}

// lpSpec is an app.Spec entry whose mount gets the injected controller.
func lpSpec(mount func(r *Router, api *lpAPI)) interface{} {
	api := &lpAPI{}
	return Spec(api, func(r *Router) { mount(r, api) })
}

// lpRow is one request and what it must show: its status, the request line's
// path, the problem's instance ("" for none) and Location ("" for none). The
// marker must be in no log line, header or body, except: rendered is a
// page's own answer, whose body shows the code, and raw is a path outside
// every page prefix, which keeps its address.
type lpRow struct {
	method, target string
	token          bool
	status         int
	logged         string
	instance       string
	location       string
	rendered, raw  bool
}

func (this lpRow) what() string {
	with := "without a token"
	if this.token {
		with = "with a token"
	}
	return this.method + " " + this.target + " " + with
}

func (this lpRow) check(t *testing.T, a answer) {
	t.Helper()
	what := this.what()
	expectStatus(t, a.ResponseRecorder, this.status, what)
	a.wantLogged(t, this.logged, what)
	if a.Header().Get("Content-Type") == "application/problem+json" {
		a.wantInstance(t, this.instance, what)
	} else if this.status >= 400 {
		t.Errorf("%s: Content-Type = %q, want a problem", what, a.Header().Get("Content-Type"))
	}
	if got := a.Header().Get("Location"); got != this.location {
		t.Errorf("%s: Location = %q, want %q", what, got, this.location)
	}
	switch {
	case this.raw:
	case this.rendered:
		a.wantLogsWithout(t, pathMarker, what)
		a.wantHeadersNoMarker(t, what)
	default:
		a.wantNoMarker(t, what)
	}
}

func (this *pagesBed) row(t *testing.T, row lpRow) answer {
	t.Helper()
	a := this.send(row.method, row.target, row.token)
	row.check(t, a)
	return a
}

// refused sends a request that is neither public nor served: the 401 without
// a token and the 404 with one, each showing logged and nothing else of the
// path.
func (this *pagesBed) refused(t *testing.T, method, target, logged string) {
	t.Helper()
	this.row(t, lpRow{method: method, target: target, status: 401, logged: logged})
	a := this.row(t, lpRow{method: method, target: target, token: true, status: 404, logged: logged})
	wantProblem(t, a.ResponseRecorder, 404, detailNoRoute, method+" "+target+" with a token")
}

// wantTypeOnly requires line to be one of Controller's on a request with a
// logged path: the path, the error's type and extra, and nothing else.
func wantTypeOnly(t *testing.T, line kvLine, path, errType, what string, extra ...string) {
	t.Helper()
	wantKeys(t, line, what, append([]string{"path", "err_type"}, extra...)...)
	if line.kv["path"] != path || line.kv["err_type"] != errType {
		t.Errorf("%s: %q line = %v, want path %q and err_type %q", what, line.msg, line.kv, path, errType)
	}
}

// cut sends a request whose context has already ended, which TimeoutMW
// answers with the 504.
func (this *pagesBed) cut(target string) answer {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return this.serve(httptest.NewRequest("GET", target, nil).WithContext(ctx), false)
}

func TestW22LoggedPath(t *testing.T) {
	const (
		tmpl   = "/invite/{code}"
		masked = "/invite/…"
		M      = pathMarker
		q      = "?q=" + pathMarker
	)
	callbackQuery := "?code=" + M + "&state=" + M
	invite := "/invite/" + M

	t.Run("beside API routes on a prefix subrouter", func(t *testing.T) {
		bed := newPagesBed(t, true,
			lpSpec(func(r *Router, api *lpAPI) {
				sub := r.PathPrefix("/").Subrouter()
				sub.HandleFunc("/orders", api.fail).Methods("GET")
				sub.HandleFunc("/v1/orders/{id}", api.fail).Methods("GET")
				r.NewRoute().MatcherFunc(func(r *nethttp.Request, _ *mux.RouteMatch) bool {
					return r.URL.Path == invite+"/x"
				}).HandlerFunc(hit)
			}),
			Page(tmpl, &lpModePage{}),
			WebSignIn(&pmResult{}),
		)

		t.Run("the page's methods", func(t *testing.T) {
			before := pageHits.Load()
			bed.row(t, lpRow{method: "GET", target: invite + q, status: 200, logged: tmpl, rendered: true})
			bed.row(t, lpRow{method: "POST", target: invite + q, status: 200, logged: tmpl, rendered: true})
			if got := pageHits.Load() - before; got != 2 {
				t.Errorf("the page ran %d times, want 2", got)
			}
			for _, method := range []string{"HEAD", "PUT"} {
				bed.row(t, lpRow{method: method, target: invite + q, status: 401, logged: tmpl})
				bed.row(t, lpRow{method: method, target: invite + q, token: true, status: 405, logged: tmpl})
			}
			if got := pageHits.Load() - before; got != 2 {
				t.Errorf("the page ran on HEAD or PUT: %d runs, want 2", got)
			}
		})

		t.Run("a template failure", func(t *testing.T) {
			a := bed.row(t, lpRow{method: "GET", target: invite + q + "&mode=template", status: 500, logged: tmpl})
			wantProblem(t, a.ResponseRecorder, 500, "internal server error", "a template failure")
			line := a.one(t, "page render failed", "a template failure")
			wantKeys(t, line, "a template failure", "page", "request_id")
			if len(a.find("unhandled error")) != 0 {
				t.Errorf("a template failure: Problem logged too: %v", a.lines)
			}
		})

		t.Run("a plain error to Problem", func(t *testing.T) {
			a := bed.row(t, lpRow{method: "GET", target: invite + q + "&mode=problem", status: 500, logged: tmpl})
			wantProblem(t, a.ResponseRecorder, 500, "internal server error", "a plain error")
			line := a.one(t, "unhandled error", "a plain error")
			wantTypeOnly(t, line, tmpl, "*errors.errorString", "a plain error", "request_id")
			if line.kv["request_id"] != a.Header().Get("X-Request-Id") {
				t.Errorf("a plain error: request_id = %v", line.kv["request_id"])
			}
		})

		t.Run("a panic", func(t *testing.T) {
			// The panic value holds the marker and is not a runtime.Error,
			// so Recover logs neither it nor any part of it.
			for name, upgrade := range map[string]string{"no Upgrade": "", "Upgrade websocket": "websocket"} {
				t.Run(name, func(t *testing.T) {
					what := "a panic, " + name
					r := httptest.NewRequest("GET", invite+q+"&mode=panic", nil)
					if upgrade != "" {
						r.Header.Set("Upgrade", upgrade)
					}
					a := bed.serve(r, false)
					lpRow{method: "GET", target: what, status: 500, logged: tmpl}.check(t, a)
					wantProblem(t, a.ResponseRecorder, 500, "internal server error", what)
					line := a.one(t, "panic recovered", what)
					wantKeys(t, line, what, "stack", "request_id")
					// The page's own frame is never here: publicTimeout's
					// Buffered runs the page on its own goroutine and raises
					// the panic again on the caller's, so Recover's stack
					// shows that re-raise, whatever the Upgrade header.
					stack := fmt.Sprint(line.kv["stack"])
					for _, frame := range []string{"simplegoapp/pkg/http.Buffered.", "\npanic("} {
						if !strings.Contains(stack, frame) {
							t.Errorf("%s: stack lacks %q: %q", what, frame, stack)
						}
					}
				})
			}
		})

		t.Run("the form checks", func(t *testing.T) {
			before := pageHits.Load()
			field := "m=" + M + "&a="
			for _, row := range []struct {
				contentType, body string
				status            int
				detail            string
			}{
				{formType, field + strings.Repeat("x", 65537-len(field)), 413, detailTooLarge},
				{"application/json", `{"m":"` + M + `"}`, 415, detailNotForm},
				{formType, field + "%zz", 400, detailBadForm},
			} {
				what := fmt.Sprintf("POST answered %d", row.status)
				a := bed.sendBody("POST", invite+q, false, row.contentType, row.body)
				lpRow{method: "POST", target: invite + q, status: row.status, logged: tmpl}.check(t, a)
				wantProblem(t, a.ResponseRecorder, row.status, row.detail, what)
			}
			if got := pageHits.Load() - before; got != 0 {
				t.Errorf("the page ran %d times on a refused form", got)
			}
		})

		t.Run("under the page's prefix", func(t *testing.T) {
			bed.refused(t, "GET", invite+"/"+q, masked)
			bed.refused(t, "GET", invite+"/y"+q, masked)
			bed.refused(t, "GET", invite+"%2Fy"+q, masked)

			// A route matched by a MatcherFunc alone serves this one path.
			before := appHits.Load()
			bed.row(t, lpRow{method: "GET", target: invite + "/x" + q, status: 401, logged: masked})
			bed.row(t, lpRow{method: "GET", target: invite + "/x" + q, token: true, status: 200, logged: masked})
			if got := appHits.Load() - before; got != 1 {
				t.Errorf("the MatcherFunc route ran %d times, want 1", got)
			}
		})

		t.Run("outside every prefix", func(t *testing.T) {
			for _, path := range []string{"/nope/" + M, "/INVITE/" + M, "/invited/" + M, "/invites/" + M} {
				bed.row(t, lpRow{method: "GET", target: path + q, status: 401, logged: path, instance: path, raw: true})
				a := bed.row(t, lpRow{method: "GET", target: path + q, token: true, status: 404, logged: path, instance: path, raw: true})
				wantProblem(t, a.ResponseRecorder, 404, detailNoRoute, "GET "+path)
			}
		})

		t.Run("API routes keep their lines", func(t *testing.T) {
			for _, path := range []string{"/orders", "/v1/orders/7"} {
				a := bed.row(t, lpRow{method: "GET", target: path + q, token: true, status: 500, logged: path, instance: path, raw: true})
				line := a.one(t, "unhandled error", "GET "+path)
				wantKeys(t, line, "GET "+path, "err", "path", "request_id")
				if fmt.Sprint(line.kv["err"]) != lpErrText || line.kv["path"] != path+q {
					t.Errorf("GET %s: unhandled error line = %v, want the error text and RequestURI", path, line.kv)
				}
			}
			// The answer is mux's own: a later route that fails on its path
			// clears the subrouter's method mismatch.
			bed.row(t, lpRow{method: "PUT", target: "/orders", token: true, status: 404, logged: "/orders", instance: "/orders"})
		})

		t.Run("metadata paths", func(t *testing.T) {
			path := wellKnown + "/v1/mcp"
			bed.row(t, lpRow{method: "GET", target: path, status: 200, logged: path})
			bed.row(t, lpRow{method: "POST", target: path, status: 405, logged: path, instance: path})
		})

		t.Run("escaped bytes in the fixed text", func(t *testing.T) {
			before := pageHits.Load()
			bed.row(t, lpRow{method: "GET", target: "/%69nvite/" + M + q, status: 200, logged: tmpl, rendered: true})
			bed.row(t, lpRow{method: "GET", target: "/invite%2F" + M + q, status: 200, logged: tmpl, rendered: true})
			if got := pageHits.Load() - before; got != 2 {
				t.Errorf("the page ran %d times, want 2", got)
			}
			bed.row(t, lpRow{method: "PUT", target: "/invite%2F" + M + q, status: 401, logged: tmpl})
			bed.row(t, lpRow{method: "PUT", target: "/invite%2F" + M + q, token: true, status: 405, logged: tmpl})
		})

		t.Run("unclean paths", func(t *testing.T) {
			before, apiBefore := pageHits.Load(), appHits.Load()
			for _, row := range []struct{ path, logged string }{
				{"//invite/" + M, tmpl},
				{"/x/../invite/" + M, tmpl},
				{"/./invite/" + M, tmpl},
				{invite + "/..", masked},
				{invite + "/../../orders", masked},
				{invite + "%2F..", masked},
				{invite + "/../x", masked},
				{"//invite/" + M + "/..", "/invite"},
				{"//invite/" + M + "%2F..", "/invite"},
				{"//invite/" + M + "/../../orders", "/orders"},
				{"//orders", "/orders"},
			} {
				bed.refused(t, "GET", row.path+q, row.logged)
			}
			bed.refused(t, "GET", "//auth/web/callback"+callbackQuery, webCallbackPath)
			bed.refused(t, "GET", "//auth/web/callback/..?code="+M+"&state=S", "/auth/web")
			if pageHits.Load() != before || appHits.Load() != apiBefore {
				t.Errorf("a handler ran on an unclean path")
			}
			if got := bed.fake.requests(); got != 0 {
				t.Errorf("WorkOS saw %d requests, want 0", got)
			}
		})

		t.Run("the callback", func(t *testing.T) {
			bed.row(t, lpRow{method: "GET", target: webCallbackPath + callbackQuery, status: 303, logged: webCallbackPath, location: "/failed"})
			a := bed.cut(webCallbackPath + callbackQuery)
			lpRow{method: "GET", target: "the cut callback", status: 504, logged: webCallbackPath}.check(t, a)
		})

		t.Run("the page's 504", func(t *testing.T) {
			a := bed.cut(invite + q + "&mode=cut")
			select {
			case <-lpCutSeen:
			case <-time.After(5 * time.Second):
				t.Fatal("the page did not run: its request was not public")
			}
			lpRow{method: "GET", target: "the cut page", status: 504, logged: tmpl}.check(t, a)
		})
	})

	t.Run("UseEncodedPath mount", func(t *testing.T) {
		bed := newPagesBed(t, true,
			encodedMount(get("/v1/things")),
			Page(tmpl, &lpModePage{}),
			WebSignIn(&pmResult{}),
		)
		before := pageHits.Load()
		bed.refused(t, "GET", invite+"%2F.."+q, masked)
		bed.refused(t, "GET", "//invite/"+M+"%2F.."+q, "/invite")
		bed.refused(t, "GET", "/x/..//invite/"+M+"%2F.."+q, "/invite")
		bed.refused(t, "GET", "//auth/web/callback"+callbackQuery, webCallbackPath)
		bed.refused(t, "GET", "//auth/web/callback/..?code="+M+"&state=S", "/auth/web")
		if got := pageHits.Load() - before; got != 0 {
			t.Errorf("the page ran %d times on an unclean path", got)
		}
		if got := bed.fake.requests(); got != 0 {
			t.Errorf("WorkOS saw %d requests, want 0", got)
		}
	})

	t.Run("a page at / masks nothing", func(t *testing.T) {
		bed := newPagesBed(t, false, Page("/", &aboutPage{}))
		bed.row(t, lpRow{method: "GET", target: "/", status: 200, logged: "/"})
		path := "/nope/" + M
		bed.row(t, lpRow{method: "GET", target: path + q, status: 401, logged: path, instance: path, raw: true})
		bed.row(t, lpRow{method: "GET", target: path + q, token: true, status: 404, logged: path, instance: path, raw: true})
	})

	t.Run("a dot segment in a two-variable page", func(t *testing.T) {
		bed := newPagesBed(t, false, Page("/t/{trip}/{code}", &invitePage{}))
		before := pageHits.Load()
		bed.refused(t, "GET", "/t/../"+M+q, "/t/{trip}/{code}")
		if got := pageHits.Load() - before; got != 0 {
			t.Errorf("the page ran %d times", got)
		}
	})

	t.Run("SkipClean mount", func(t *testing.T) {
		bed := newPagesBed(t, false,
			specMount(func(r *Router) {
				r.SkipClean(true)
				r.HandleFunc("/fetch/{rest:.*}", hit).Methods("GET")
			}),
			Page(tmpl, &lpModePage{}),
		)
		before, apiBefore := pageHits.Load(), appHits.Load()
		bed.refused(t, "GET", "/fetch/http://x/", "/fetch/http:/x/")
		bed.refused(t, "GET", "//invite/"+M+q, tmpl)
		bed.refused(t, "GET", "/invite/..", tmpl)
		bed.refused(t, "GET", "/invite/%2E%2E", tmpl)
		if got := appHits.Load() - apiBefore; got != 0 {
			t.Errorf("the /fetch handler ran %d times on an unclean path", got)
		}
		if got := pageHits.Load() - before; got != 0 {
			t.Errorf("the page ran %d times on an unclean path", got)
		}

		// The mount still serves its clean paths.
		bed.row(t, lpRow{method: "GET", target: "/fetch/a/b", token: true, status: 200, logged: "/fetch/a/b"})
	})

	t.Run("fixed text before the variable", func(t *testing.T) {
		bed := newPagesBed(t, false, Page("/invite/x{code}", &invitePage{}))
		bed.refused(t, "GET", invite+q, masked)
		before := pageHits.Load()
		bed.row(t, lpRow{method: "GET", target: "/invite/x" + M + q, status: 200, logged: "/invite/x{code}", rendered: true})
		if got := pageHits.Load() - before; got != 1 {
			t.Errorf("the page ran %d times, want 1", got)
		}
	})

	t.Run("a static page before a templated one", func(t *testing.T) {
		bed := newPagesBed(t, false, Page("/invite/new", &aboutPage{}), Page(tmpl, &invitePage{}))
		bed.row(t, lpRow{method: "GET", target: "/invite/new" + q, status: 200, logged: "/invite/new"})
		bed.row(t, lpRow{method: "GET", target: invite + q, status: 200, logged: tmpl, rendered: true})
	})

	t.Run("two templated pages, the first prefix wins", func(t *testing.T) {
		bed := newPagesBed(t, false, Page("/a/{x}", &aboutPage{}), Page("/a/b/{y}", &aboutPage{}))
		bed.refused(t, "GET", "/a/b/c/d", "/a/…")
		bed.refused(t, "GET", "/a/b/"+M+"/d"+q, "/a/…")
	})

	t.Run("API routes at and under the page's path", func(t *testing.T) {
		bed := newPagesBed(t, false,
			lpSpec(func(r *Router, api *lpAPI) {
				r.HandleFunc(tmpl, api.fail).Methods("DELETE")
				r.HandleFunc("/invites/{id}", api.fail).Methods("GET")
				r.HandleFunc("/invite/a/b", api.params).Methods("GET")
				r.HandleFunc("/invite/a/b", api.body).Methods("POST")
				r.HandleFunc("/orders/a/b", api.params).Methods("GET")
				r.HandleFunc("/orders/a/b", api.body).Methods("POST")
				r.HandleFunc("/invite/{code}/ws", api.upgrade).Methods("GET")
				r.HandleFunc("/orders/ws", api.upgrade).Methods("GET")
				r.HandleFunc("/invite/{code}/enc", api.encode).Methods("GET")
				r.HandleFunc("/orders/enc", api.encode).Methods("GET")
			}),
			Page(tmpl, &lpModePage{}),
		)

		bed.row(t, lpRow{method: "DELETE", target: invite + q, status: 401, logged: tmpl})
		a := bed.row(t, lpRow{method: "DELETE", target: invite + q, token: true, status: 500, logged: tmpl})
		wantTypeOnly(t, a.one(t, "unhandled error", "DELETE the page path"), tmpl, "*errors.errorString", "DELETE the page path", "request_id")

		path := "/invites/" + M
		a = bed.row(t, lpRow{method: "GET", target: path + q, token: true, status: 500, logged: path, instance: path, raw: true})
		if line := a.one(t, "unhandled error", "GET /invites/<marker>"); fmt.Sprint(line.kv["err"]) != lpErrText || line.kv["path"] != path+q {
			t.Errorf("GET /invites/<marker>: unhandled error line = %v, want the error text and RequestURI", line.kv)
		}

		// The pinned rule: Controller's other lines on a request with a
		// logged path hold no query value, body byte or error text.
		badBody := `{"n":"` + M + `"`
		a = bed.row(t, lpRow{method: "GET", target: "/invite/a/b?n=" + M, status: 401, logged: masked})
		a.wantLogsWithout(t, "/invite/a/b", "GET /invite/a/b without a token")
		a = bed.row(t, lpRow{method: "GET", target: "/invite/a/b?n=" + M, token: true, status: 400, logged: masked})
		a.wantLogsWithout(t, "/invite/a/b", "GET /invite/a/b")
		wantTypeOnly(t, a.one(t, "parsing query params", "GET /invite/a/b"), masked, "schema.MultiError", "GET /invite/a/b")

		a = bed.sendBody("POST", "/invite/a/b", true, "application/json", badBody)
		lpRow{method: "POST", target: "/invite/a/b", token: true, status: 400, logged: masked}.check(t, a)
		a.wantLogsWithout(t, "/invite/a/b", "POST /invite/a/b")
		wantTypeOnly(t, a.one(t, "parsing payload", "POST /invite/a/b"), masked, "*errors.errorString", "POST /invite/a/b")

		// The same handlers outside every page prefix log as on main.
		a = bed.row(t, lpRow{method: "GET", target: "/orders/a/b?n=" + M, token: true, status: 400, logged: "/orders/a/b", instance: "/orders/a/b", raw: true})
		line := a.one(t, "parsing query params", "GET /orders/a/b")
		wantKeys(t, line, "GET /orders/a/b", "err", "params", "path")
		if line.kv["path"] != "/orders/a/b?n="+M || !strings.Contains(fmt.Sprint(line.kv["params"]), M) || line.kv["err"] == nil {
			t.Errorf("GET /orders/a/b: parsing query params line = %v, want main's", line.kv)
		}

		a = bed.sendBody("POST", "/orders/a/b", true, "application/json", badBody)
		lpRow{method: "POST", target: "/orders/a/b", token: true, status: 400, logged: "/orders/a/b", instance: "/orders/a/b", raw: true}.check(t, a)
		line = a.one(t, "parsing payload", "POST /orders/a/b")
		wantKeys(t, line, "POST /orders/a/b", "err", "body", "path")
		if line.kv["path"] != "/orders/a/b" || line.kv["err"] == nil {
			t.Errorf("POST /orders/a/b: parsing payload line = %v, want main's", line.kv)
		}

		// Upgrade on a request with no handshake headers: the upgrader
		// answers its own plain-text 400, not a problem.
		before := appHits.Load()
		target := invite + "/ws" + q
		a = bed.send("GET", target, true)
		what := "GET /invite/<marker>/ws"
		expectStatus(t, a.ResponseRecorder, 400, what)
		a.wantLogged(t, masked, what)
		a.wantNoMarker(t, what)
		wantTypeOnly(t, a.one(t, "upgrading to socket", what), masked, "websocket.HandshakeError", what)

		a = bed.send("GET", "/orders/ws", true)
		expectStatus(t, a.ResponseRecorder, 400, "GET /orders/ws")
		a.wantLogged(t, "/orders/ws", "GET /orders/ws")
		line = a.one(t, "upgrading to socket", "GET /orders/ws")
		wantKeys(t, line, "GET /orders/ws", "error", "path")
		if line.kv["path"] != "/orders/ws" || line.kv["error"] == nil {
			t.Errorf("GET /orders/ws: upgrading to socket line = %v, want main's", line.kv)
		}

		// Respond with a value whose MarshalJSON fails with the marker in
		// its text: the status is already sent, so only the line tells.
		target = invite + "/enc" + q
		a = bed.row(t, lpRow{method: "GET", target: target, token: true, status: 200, logged: masked})
		wantTypeOnly(t, a.one(t, "encoding response", "GET /invite/<marker>/enc"), masked, "*json.MarshalerError", "GET /invite/<marker>/enc")

		a = bed.row(t, lpRow{method: "GET", target: "/orders/enc", token: true, status: 200, logged: "/orders/enc", raw: true})
		line = a.one(t, "encoding response", "GET /orders/enc")
		wantKeys(t, line, "GET /orders/enc", "err", "path")
		if line.kv["path"] != "/orders/enc" || !strings.Contains(fmt.Sprint(line.kv["err"]), M) {
			t.Errorf("GET /orders/enc: encoding response line = %v, want main's", line.kv)
		}
		if got := appHits.Load() - before; got != 4 {
			t.Errorf("the Upgrade and Respond handlers ran %d times, want 4", got)
		}
	})

	t.Run("a router hidden behind StripPrefix", func(t *testing.T) {
		r2 := mux.NewRouter()
		r2.HandleFunc("/{code}", hit).Methods("POST")
		bed := newPagesBed(t, false,
			specMount(func(r *Router) {
				r.PathPrefix("/invite/").Methods("POST").Handler(nethttp.StripPrefix("/invite/", r2))
			}),
			Page(tmpl, &aboutPage{}),
		)
		target := invite + "?x=1"
		before := appHits.Load()
		bed.row(t, lpRow{method: "POST", target: target, status: 401, logged: tmpl})
		// r2 is handed a path with no leading slash and sends its own
		// cleaning redirect, which is the app's answer to a token holder.
		a := bed.send("POST", target, true)
		expectStatus(t, a.ResponseRecorder, 301, "POST with a token")
		if got := a.Header().Get("Location"); got != "/"+M+"?x=1" {
			t.Errorf("POST with a token: Location = %q, want r2's redirect", got)
		}
		a.wantLogged(t, tmpl, "POST with a token")
		a.wantLogsWithout(t, M, "POST with a token")
		if got := appHits.Load() - before; got != 0 {
			t.Errorf("r2's handler ran %d times", got)
		}

		pageBefore := pageHits.Load()
		bed.send("GET", invite, false).wantPage(t, pageBefore, "the GET page beside it")
	})

	t.Run("an API route at a static page's path", func(t *testing.T) {
		bed := newPagesBed(t, false,
			Page("/about", &aboutPage{}),
			lpSpec(func(r *Router, api *lpAPI) { r.HandleFunc("/about", api.fail).Methods("POST") }),
		)
		target := "/about?x=" + M
		bed.row(t, lpRow{method: "POST", target: target, status: 401, logged: "/about"})
		a := bed.row(t, lpRow{method: "POST", target: target, token: true, status: 500, logged: "/about"})
		wantTypeOnly(t, a.one(t, "unhandled error", "POST /about"), "/about", "*errors.errorString", "POST /about", "request_id")
		bed.row(t, lpRow{method: "GET", target: target, status: 200, logged: "/about"})
	})

	t.Run("a page at an API segment", func(t *testing.T) {
		bed := newPagesBed(t, false,
			lpSpec(func(r *Router, api *lpAPI) {
				r.HandleFunc("/v1/orders", api.fail).Methods("GET")
				r.HandleFunc("/v1/orders/{id}", api.fail).Methods("GET")
			}),
			Page("/v1/{id}", &invitePage{}),
		)
		before := pageHits.Load()
		for _, row := range []struct{ target, logged string }{
			{"/v1/orders", "/v1/{id}"},
			{"/v1/orders/1", "/v1/…"},
		} {
			bed.row(t, lpRow{method: "GET", target: row.target + q, status: 401, logged: row.logged})
			a := bed.row(t, lpRow{method: "GET", target: row.target + q, token: true, status: 500, logged: row.logged})
			wantTypeOnly(t, a.one(t, "unhandled error", "GET "+row.target), row.logged, "*errors.errorString", "GET "+row.target, "request_id")
		}
		if got := pageHits.Load() - before; got != 0 {
			t.Errorf("the page ran %d times in place of an API route", got)
		}
	})
}

// rawLine writes one raw request line with a token to the server at addr and
// reads the answer.
func rawLine(t *testing.T, addr, line, token string) *nethttp.Response {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	_, err = fmt.Fprintf(conn, "%s HTTP/1.1\r\nHost: %s\r\nAuthorization: Bearer %s\r\nConnection: close\r\n\r\n", line, addr, token)
	if err != nil {
		t.Fatal(err)
	}
	res, err := nethttp.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("%s: reading the answer: %v", line, err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func TestW22RawRequestLines(t *testing.T) {
	for name, mount := range map[string]func(func(r *Router)) interface{}{
		"default router":       specMount,
		"UseEncodedPath mount": encodedMount,
	} {
		t.Run(name, func(t *testing.T) {
			bed := newPagesBed(t, true,
				mount(get("/v1/things")),
				Page("/invite/{code}", &invitePage{}),
				WebSignIn(&pmResult{}),
			)
			srv := httptest.NewServer(bed.h)
			t.Cleanup(srv.Close)
			addr := srv.Listener.Addr().String()

			for _, row := range []struct{ line, logged string }{
				{"GET http://" + addr + "?code=" + pathMarker + "&state=S", "/"},
				{"GET *", "/*"},
			} {
				before := len(bed.log.lines())
				res := rawLine(t, addr, row.line, bed.token)
				rec := httptest.NewRecorder()
				rec.Code = res.StatusCode
				for name, values := range res.Header {
					rec.Header()[name] = values
				}
				if _, err := rec.Body.ReadFrom(res.Body); err != nil {
					t.Fatal(err)
				}
				a := answer{ResponseRecorder: rec, lines: bed.log.lines()[before:]}

				a.want404(t, row.line)
				a.wantLogged(t, row.logged, row.line)
				a.wantNoMarker(t, row.line)
			}
			if got := bed.fake.requests(); got != 0 {
				t.Errorf("WorkOS saw %d requests, want 0", got)
			}
		})
	}
}

func TestC1NoPagesUnchanged(t *testing.T) {
	iss := authtest.NewIssuer(t)
	app, log := newPagesApp(t, iss, nil, []interface{}{
		lpSpec(func(r *Router, api *lpAPI) { r.HandleFunc("/orders", api.fail).Methods("GET") }),
	}, auth.NewService)
	if app.isPublic != nil || app.logged != nil {
		t.Fatalf("isPublic nil = %v, logged = %v, want both nil", app.isPublic == nil, app.logged)
	}
	bed := &pagesBed{h: app.Handler(), log: log, token: validToken(iss, a16Resource, nil)}

	a := bed.send("GET", "//orders", true)
	expectStatus(t, a.ResponseRecorder, 301, "GET //orders")
	if got := a.Header().Get("Location"); got != "/orders" {
		t.Errorf("GET //orders: Location = %q, want mux's /orders", got)
	}
	a.wantLogged(t, "//orders", "GET //orders")

	target := "/orders?q=" + pathMarker
	a = bed.row(t, lpRow{method: "GET", target: target, token: true, status: 500, logged: "/orders", instance: "/orders", raw: true})
	line := a.one(t, "unhandled error", "GET /orders")
	wantKeys(t, line, "GET /orders", "err", "path", "request_id")
	if fmt.Sprint(line.kv["err"]) != lpErrText || line.kv["path"] != target {
		t.Errorf("GET /orders: unhandled error line = %v, want the error text and RequestURI", line.kv)
	}

	a = bed.send("GET", "/nope", true)
	wantProblem(t, a.ResponseRecorder, 404, detailNoRoute, "GET /nope")
	a.wantInstance(t, "/nope", "GET /nope")
}

func TestW29LogPathMWNoLoggedPath(t *testing.T) {
	routes := []loggedRoute{{template: "/invite/{code}", re: pathRegexp("/invite/{code}"), prefix: "/invite/", masked: "/invite/…"}}
	var got *nethttp.Request
	h := logPathMW(routes)(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) { got = r }))

	sent := httptest.NewRequest("GET", "/orders?q=x", nil)
	h.ServeHTTP(httptest.NewRecorder(), sent)
	if got != sent {
		t.Error("a request with no logged path was not passed through unchanged")
	}
	if path, ok := pagectx.LogPath(got.Context()); ok {
		t.Errorf("GET /orders: logged path %q, want none", path)
	}

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/invite/abc", nil))
	if path, ok := pagectx.LogPath(got.Context()); !ok || path != "/invite/{code}" {
		t.Errorf("GET /invite/abc: logged path %q, %t; want /invite/{code}", path, ok)
	}

	// Through Handler(), an API request outside every page prefix reaches
	// its route and logs its own path.
	bed := newPagesBed(t, false, specMount(get("/orders")), Page("/invite/{code}", &invitePage{}))
	before := appHits.Load()
	a := bed.send("GET", "/orders?q="+pathMarker, true)
	expectStatus(t, a.ResponseRecorder, 200, "GET /orders")
	if got := appHits.Load() - before; got != 1 {
		t.Errorf("the /orders route ran %d times, want 1", got)
	}
	a.wantLogged(t, "/orders", "GET /orders")
}
