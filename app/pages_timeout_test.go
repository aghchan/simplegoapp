package app

import (
	nethttp "net/http"
	"net/http/httptest"
	"testing"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
)

// w18SlowDone tells that w18SlowPage's GET has returned; a page cannot hold
// it because injectFields fills every field.
var w18SlowDone = make(chan struct{}, 4)

// w18SlowPage outlasts a 100 ms budget, ignoring its context.
type w18SlowPage struct{ pkghttp.Controller }

func (this w18SlowPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	time.Sleep(400 * time.Millisecond)
	this.RenderPage(w, r, nethttp.StatusOK, aboutPageTmpl, nil)
	w18SlowDone <- struct{}{}
}

// w18SocketDeadline is a legacy SOCKET controller reporting its deadline.
type w18SocketDeadline struct{}

func (w18SocketDeadline) SOCKET(w pkghttp.ResponseWriter, r *pkghttp.Request) { reportDeadline(w, r) }

func TestW18PageTimeoutIgnoresUpgrade(t *testing.T) {
	orig := timeoutBudget
	t.Cleanup(func() { timeoutBudget = orig })
	timeoutBudget = 100 * time.Millisecond
	h, _ := buildPagesApp(t, nil, nil, []interface{}{Page("/slow", &w18SlowPage{})})

	for _, upgrade := range []string{"", "websocket", "WebSocket"} {
		// A subtest each, so one case failing does not hide the next.
		t.Run("Upgrade "+upgrade, func(t *testing.T) {
			r := httptest.NewRequest(nethttp.MethodGet, "/slow", nil)
			if upgrade != "" {
				r.Header.Set("Upgrade", upgrade)
			}
			what := "GET /slow with Upgrade " + upgrade
			start := time.Now()
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			took := time.Since(start)
			select {
			case <-w18SlowDone:
			case <-time.After(10 * time.Second):
				t.Fatalf("%s: the page did not return", what)
			}
			wantProblem(t, w, nethttp.StatusGatewayTimeout, "request timed out", what)
			if took >= 400*time.Millisecond {
				t.Errorf("%s: answered after %s, want the cut at about 100 ms", what, took)
			}
		})
	}
}

func TestW18CallbackTimeoutIgnoresUpgrade(t *testing.T) {
	orig := timeoutBudget
	t.Cleanup(func() { timeoutBudget = orig })
	timeoutBudget = 8 * time.Second
	mount, done := callbackDone()
	env := newE2E(t, mount)
	env.script.signedIn = "ignore"
	_, state := env.begin(t, env.b, "/invite/abc?data=x")

	r := httptest.NewRequest(nethttp.MethodGet, "https://a.example"+webCallbackPath+"?code=MARKER-code-7f3a&state="+state, nil)
	r.Header.Set("Upgrade", "websocket")
	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- env.send(env.b, r) }()

	var w *httptest.ResponseRecorder
	select {
	case w = <-answered:
		wantProblem(t, w, nethttp.StatusGatewayTimeout, "request timed out", "the callback with Upgrade: websocket")
	case <-time.After(10 * time.Second):
		t.Error("the callback with Upgrade: websocket was not cut at the 8 s budget")
	}
	close(env.script.release)
	env.script.waitReturned(t)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Error("the callback did not return")
	}
	if w == nil {
		<-answered
	}
}

func TestW18APIUpgradeSkipsTimeout(t *testing.T) {
	h, _ := buildPagesApp(t, nil, nil, []interface{}{
		specMount(func(r *Router) { r.HandleFunc("/v1/deadline", reportDeadline).Methods("GET") }),
		"/v1/socket", &w18SocketDeadline{},
		Page("/about", &aboutPage{}),
	})

	for _, target := range []string{"/v1/deadline", "/v1/socket"} {
		w := do(h, "GET", target, nil)
		expectStatus(t, w, nethttp.StatusOK, target)
		wantDeadlineAbout10s(t, w.Header().Get("X-Deadline-Ms"), target)

		w = do(h, "GET", target, map[string]string{"Upgrade": "websocket"})
		if got := w.Header().Get("X-Deadline-Ms"); w.Code != nethttp.StatusOK || got != "none" {
			t.Errorf("%s with Upgrade: websocket: status %d, deadline %q; want 200 and none, as TimeoutMW lets it through", target, w.Code, got)
		}
	}
}
