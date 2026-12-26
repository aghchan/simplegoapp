package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	nethttp "net/http"
	"net/http/httptest"
	"reflect"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	controller "github.com/aghchan/simplegoapp/app/controller/example"
	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/gorilla/websocket"
)

func getRequest(target string, header map[string]string) *nethttp.Request {
	r := httptest.NewRequest("GET", target, nil)
	for k, v := range header {
		r.Header.Set(k, v)
	}
	return r
}

func TestLimitsA1Address(t *testing.T) {
	held := newHoldRoutes()
	defer held.release()
	app, log := newLimitsApp(t, limitsOptions{
		limits: headerNamed + "  address_in_flight: 2\n",
		routes: []interface{}{held.spec(), Page("/invite/{code}", &invitePage{})},
	})
	addresses := apartAddresses(t, app, 2)
	h := app.Handler()
	first, second := from(h, addresses[0]), from(h, addresses[1])
	answers := []<-chan *httptest.ResponseRecorder{
		held.hold(t, first, getRequest("/v1/hold", nil)),
		held.hold(t, first, getRequest("/v1/hold", nil)),
	}

	w := do(first, "GET", "/v1/hold", nil)
	wantLimited(t, w, 429, "a third request")
	if !strings.Contains(w.Body.String(), `"instance":"/v1/hold"`) {
		t.Errorf("the 429 has no instance /v1/hold: %s", w.Body)
	}
	expectStatus(t, do(second, "GET", "/v1/ok", nil), 200, "another address")
	expectStatus(t, do(first, "GET", "/health", nil), 200, "GET /health from the full address")

	before := len(log.find("request"))
	w = do(first, "GET", "/invite/MARKER-capability", nil)
	wantLimited(t, w, 429, "a page")
	if strings.Contains(w.Body.String(), "instance") || strings.Contains(log.text(), "MARKER") {
		t.Errorf("the page's path shows: body %s, log:\n%s", w.Body, log.text())
	}
	lines := log.find("request")[before:]
	if len(lines) != 1 || lines[0].kv["path"] != "/invite/{code}" || lines[0].kv["status"] != 429 {
		t.Errorf("request lines %+v, want one with path /invite/{code} and status 429", lines)
	}

	held.release()
	for _, answer := range answers {
		expectStatus(t, <-answer, 200, "a held request")
	}
}

func TestLimitsA2Released(t *testing.T) {
	setBudget(t, 100*time.Millisecond)
	limits := headerNamed + "  address_in_flight: 1\n"

	for _, row := range []struct {
		name   string
		hangUp bool
	}{{"cut", false}, {"hung up", true}} {
		t.Run(row.name, func(t *testing.T) {
			held := newHoldRoutes()
			defer held.release()
			app, _ := newLimitsApp(t, limitsOptions{limits: limits, routes: []interface{}{held.spec()}})
			h := from(app.Handler(), "10.0.0.1")
			ctx, hangUp := context.WithCancel(context.Background())
			defer hangUp()

			answer := held.hold(t, h, getRequest("/v1/hold", nil).WithContext(ctx))
			if row.hangUp {
				hangUp()
			}
			wantProblem(t, <-answer, 504, "request timed out", "the held request")

			for i := 0; i < 3; i++ {
				wantLimited(t, do(h, "GET", "/v1/ok", nil), 429, "while the handler runs")
			}
			expectStatus(t, do(h, "GET", "/health", nil), 200, "GET /health while the handler runs")
			held.release()
			waitServed(t, h, nil, "once the handler has returned")
			if n := held.returned.Load(); n != 1 {
				t.Errorf("%d handlers returned, want 1", n)
			}
		})
	}

	t.Run("panicked", func(t *testing.T) {
		app, _ := newLimitsApp(t, limitsOptions{limits: limits, routes: []interface{}{
			specMount(func(r *Router) {
				r.HandleFunc("/v1/panic", func(nethttp.ResponseWriter, *nethttp.Request) { panic("boom") })
			}),
		}})
		h := from(app.Handler(), "10.0.0.1")
		for i := 1; i <= 5; i++ {
			expectStatus(t, do(h, "GET", "/v1/panic", nil), 500, fmt.Sprintf("panic %d", i))
		}
	})
}

func TestLimitsA3Full(t *testing.T) {
	setBudget(t, 100*time.Millisecond)
	held := newHoldRoutes()
	defer held.release()
	iss := authtest.NewIssuer(t)
	app, _ := newLimitsApp(t, limitsOptions{
		limits:   headerNamed + "  in_flight: 2\n",
		iss:      iss,
		routes:   []interface{}{held.spec(), MCP("/mcp", testInfo, &whoamiTools{})},
		services: []interface{}{auth.NewService},
	})
	addresses := apartAddresses(t, app, 3)
	h := app.Handler()
	token := validToken(iss, a16Resource, nil)
	third := from(h, addresses[2])

	var answers []<-chan *httptest.ResponseRecorder
	for _, address := range addresses[:2] {
		answers = append(answers, held.hold(t, from(h, address), getRequest("/v1/hold", bearer(token))))
	}
	wantLimited(t, do(third, "GET", "/v1/ok", bearer(token)), 503, "a third address")
	for _, answer := range answers {
		wantProblem(t, <-answer, 504, "request timed out", "a held request")
	}
	wantLimited(t, do(third, "GET", "/v1/ok", bearer(token)), 503, "a third address after both 504s")

	expectStatus(t, do(third, "GET", "/health", nil), 200, "GET /health")
	call := mcpPost(third, "/mcp", whoamiCall, token)
	expectStatus(t, call, 200, "a tools/call")
	if result := decodeToolResult(t, call); result.IsError || !strings.Contains(result.Text, "user-1") {
		t.Errorf("the tools/call answered %+v", result)
	}
	preflight := do(third, "OPTIONS", "/v1/ok", map[string]string{"Access-Control-Request-Method": "GET"})
	expectStatus(t, preflight, 204, "a preflight")

	held.release()
	waitServed(t, third, bearer(token), "a third address once the handlers have returned")
}

func TestLimitsA4Health(t *testing.T) {
	held := newHoldRoutes()
	app, _ := newLimitsApp(t, limitsOptions{
		limits: headerNamed + "  address_burst: 3\n  address_rate: 1\n",
		routes: []interface{}{held.spec()},
	})
	h := from(app.Handler(), "10.0.0.1")

	for i := 1; i <= 3; i++ {
		expectStatus(t, do(h, "GET", "/v1/ok", nil), 200, fmt.Sprintf("request %d", i))
	}
	wantLimited(t, do(h, "POST", "/health", nil), 429, "POST /health")
	wantLimited(t, do(h, "GET", "/health/x", nil), 429, "GET /health/x")
	expectStatus(t, do(h, "GET", "/health", nil), 200, "GET /health")
}

// countingAuth counts the requests that reach the auth layer.
type countingAuth struct {
	auth.Service
	seen *atomic.Int32
}

func (this countingAuth) Middleware() pkghttp.Middleware {
	guard := this.Service.Middleware()
	return func(next nethttp.Handler) nethttp.Handler {
		guarded := guard(next)
		return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
			this.seen.Add(1)
			guarded.ServeHTTP(w, r)
		})
	}
}

func TestLimitsA6Refused(t *testing.T) {
	held := newHoldRoutes()
	defer held.release()
	iss := authtest.NewIssuer(t)
	seen := &atomic.Int32{}
	app, _ := newLimitsApp(t, limitsOptions{
		limits: headerNamed + "  address_in_flight: 1\n",
		iss:    iss,
		routes: []interface{}{held.spec()},
		services: []interface{}{func(config map[string]interface{}, log logger.Logger) auth.Service {
			return countingAuth{auth.NewService(config, log), seen}
		}},
	})
	h := from(app.Handler(), "10.0.0.1")
	token := bearer(validToken(iss, a16Resource, nil))

	answer := held.hold(t, h, getRequest("/v1/hold", token))
	if n := seen.Load(); n != 1 {
		t.Fatalf("the auth layer saw %d requests, want the held one", n)
	}
	wantLimited(t, do(h, "GET", "/v1/hold", token), 429, "a second request")
	if n := seen.Load(); n != 1 {
		t.Errorf("the auth layer saw %d requests, want 1", n)
	}
	if n := len(held.entered); n != 0 {
		t.Errorf("the handler ran for %d refused requests", n)
	}
	held.release()
	expectStatus(t, <-answer, 200, "the held request")
}

// heldPage and heldResult hold as /v1/hold does.
type heldPage struct {
	pkghttp.Controller
	Held *holdRoutes
}

func (this heldPage) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	this.Held.wait()
	this.RenderPage(w, r, 200, aboutPageTmpl, nil)
}

type heldResult struct{ Held *holdRoutes }

func (this *heldResult) SignedIn(context.Context, auth.Identity, string) (string, error) {
	return "/", nil
}

func (this *heldResult) Failed(context.Context, auth.FailReason, string) string {
	this.Held.wait()
	return "/failed"
}

// dialFrom opens a websocket at path. On a refusal the response holds it.
func dialFrom(srv *httptest.Server, path, address string, header map[string]string) (*websocket.Conn, *nethttp.Response, error) {
	sent := nethttp.Header{addressHeader: {address}}
	for k, v := range header {
		sent.Set(k, v)
	}
	return websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+path, sent)
}

func mustDialFrom(t *testing.T, srv *httptest.Server, path, address string, header map[string]string) *websocket.Conn {
	t.Helper()
	conn, _, err := dialFrom(srv, path, address, header)
	if err != nil {
		t.Fatalf("opening a socket from %s: %v", address, err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestLimitsA7Kinds(t *testing.T) {
	type kinds struct {
		app   *App
		h     nethttp.Handler
		held  *holdRoutes
		token map[string]string
	}
	build := func(t *testing.T) kinds {
		held := newHoldRoutes()
		t.Cleanup(held.release)
		iss := authtest.NewIssuer(t)
		app, _ := newLimitsApp(t, limitsOptions{
			limits: headerNamed + "  address_in_flight: 1\n  in_flight: 2\n",
			iss:    iss,
			web:    &webSettings{base: newFakeWorkOS(t).url()},
			routes: []interface{}{
				held.spec(),
				"/v1/socket", &controller.SocketController{},
				Page("/held", &heldPage{}),
				WebSignIn(&heldResult{}),
			},
			services: []interface{}{auth.NewService, func() *holdRoutes { return held }},
		})
		return kinds{app, app.Handler(), held, bearer(validToken(iss, a16Resource, nil))}
	}

	for _, row := range []struct {
		name, target string
		status       int
	}{{"page", "/held", 200}, {"callback", webCallbackPath, 303}} {
		t.Run(row.name, func(t *testing.T) {
			k := build(t)
			h := from(k.h, "10.0.0.1")
			answer := k.held.hold(t, h, getRequest(row.target, nil))
			wantLimited(t, do(h, "GET", "/v1/ok", k.token), 429, "while it runs")
			k.held.release()
			expectStatus(t, <-answer, row.status, row.target)
			expectStatus(t, do(h, "GET", "/v1/ok", k.token), 200, "after it has ended")
		})
	}

	t.Run("websocket", func(t *testing.T) {
		k := build(t)
		srv := httptest.NewServer(k.h)
		defer srv.Close()
		addresses := apartAddresses(t, k.app, 3)

		first := mustDialFrom(t, srv, "/v1/socket", addresses[0], k.token)
		wantLimited(t, do(from(k.h, addresses[0]), "GET", "/v1/ok", k.token), 429, "while its socket is open")
		first.Close()
		waitServed(t, from(k.h, addresses[0]), k.token, "after its socket has closed")

		first = mustDialFrom(t, srv, "/v1/socket", addresses[0], k.token)
		mustDialFrom(t, srv, "/v1/socket", addresses[1], k.token)
		third := from(k.h, addresses[2])
		wantLimited(t, do(third, "GET", "/v1/ok", k.token), 503, "with both places held by sockets")
		first.Close()
		waitServed(t, third, k.token, "once one socket has closed")
	})

	t.Run("unknown path", func(t *testing.T) {
		app, _ := newLimitsApp(t, limitsOptions{limits: headerNamed + "  address_burst: 1\n  address_rate: 1\n"})
		h := from(app.Handler(), "10.0.0.1")
		expectStatus(t, do(h, "GET", "/nowhere", nil), 404, "the first")
		wantLimited(t, do(h, "GET", "/nowhere", nil), 429, "the second")
	})
}

const (
	noHeaderLine     = "limits: no client address header, callers behind a proxy share one allowance"
	noMemoryLine     = "limits: no memory limit, set GOMEMLIMIT"
	absentHeaderLine = "limits: client address header missing or not an address, callers share one allowance"
)

// wantWarn requires msg n times, at Warn, each with exactly kv.
func wantWarn(t *testing.T, log *kvLogger, msg string, n int, kv map[string]any) {
	t.Helper()
	lines := log.find(msg)
	if len(lines) != n {
		t.Fatalf("%d lines %q, want %d:\n%s", len(lines), msg, n, log.text())
	}
	for _, line := range lines {
		if line.level != "warn" || !reflect.DeepEqual(line.kv, kv) {
			t.Errorf("%q is %s with %v, want warn with %v", msg, line.level, line.kv, kv)
		}
	}
}

func TestLimitsA8Lines(t *testing.T) {
	// restored on every path; no test here runs in parallel with this one
	first := debug.SetMemoryLimit(math.MaxInt64)
	t.Cleanup(func() { debug.SetMemoryLimit(first) })
	none := map[string]any{}

	for _, row := range []struct {
		name       string
		production bool
		limits     string
		memory     int64
		noHeader   int
		noMemory   int
	}{
		{"production", true, "", math.MaxInt64, 1, 1},
		{"production, header named", true, headerNamed, math.MaxInt64, 0, 1},
		{"production, memory limit", true, "", 400 << 20, 1, 0},
		{"outside production", false, "", math.MaxInt64, 0, 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			debug.SetMemoryLimit(row.memory)
			app, log := newLimitsApp(t, limitsOptions{production: row.production, limits: row.limits})
			// neither a second handler nor a request writes one more
			for i := 0; i < 2; i++ {
				expectStatus(t, do(from(app.Handler(), "10.0.0.1"), "GET", "/nowhere", nil), 404, "a request")
			}
			wantWarn(t, log, noHeaderLine, row.noHeader, none)
			wantWarn(t, log, noMemoryLine, row.noMemory, none)
			wantWarn(t, log, absentHeaderLine, 0, nil)
		})
	}

	t.Run("production, app.MCP", func(t *testing.T) {
		for _, memory := range []int64{math.MaxInt64, 400 << 20} {
			debug.SetMemoryLimit(memory)
			log := &kvLogger{}
			got := panicOf(func() {
				newLimitsApp(t, limitsOptions{
					production: true,
					routes:     []interface{}{MCP("/mcp", testInfo, &whoamiTools{})},
					services:   []interface{}{auth.NewService},
					log:        log,
				})
			})
			if stopped := memory == math.MaxInt64; (got != nil) != stopped {
				t.Errorf("memory limit %d: panic %v", memory, got)
			}
			wantWarn(t, log, noMemoryLine, 0, none)
		}
	})

	held := newHoldRoutes()
	build := func(t *testing.T) (nethttp.Handler, *kvLogger) {
		app, log := newLimitsApp(t, limitsOptions{limits: headerNamed, routes: []interface{}{held.spec()}})
		return app.Handler(), log
	}
	named := map[string]any{"header": addressHeader}

	t.Run("header absent", func(t *testing.T) {
		h, log := build(t)
		expectStatus(t, do(h, "GET", "/health", nil), 200, "GET /health with no address")
		expectStatus(t, do(from(h, "10.0.0.1"), "GET", "/v1/ok", nil), 200, "a good address")
		wantWarn(t, log, absentHeaderLine, 0, nil)

		start := make(chan struct{})
		var sent sync.WaitGroup
		for i := 0; i < 8; i++ {
			sent.Add(1)
			go func() {
				defer sent.Done()
				<-start
				do(h, "GET", "/v1/ok", nil)
			}()
		}
		close(start)
		sent.Wait()
		wantWarn(t, log, absentHeaderLine, 1, named)
	})

	t.Run("header not an address", func(t *testing.T) {
		h, log := build(t)
		expectStatus(t, do(from(h, "10.0.0.1"), "GET", "/v1/ok", nil), 200, "a good address")
		expectStatus(t, do(from(h, "10.0.0.1, MARKER-not-an-address"), "GET", "/v1/ok", nil), 200, "no address")
		wantWarn(t, log, absentHeaderLine, 1, named)
		for _, secret := range []string{"MARKER-not-an-address", "10.0.0.1", "192.0.2.1"} {
			if strings.Contains(log.text(), secret) {
				t.Errorf("a log line holds %s:\n%s", secret, log.text())
			}
		}
	})
}

func TestLimitsA11Burst(t *testing.T) {
	held := newHoldRoutes()
	app, _ := newLimitsApp(t, limitsOptions{
		limits: headerNamed + "  address_burst: 1\n  address_rate: 1\n",
		routes: []interface{}{held.spec()},
	})
	h := from(app.Handler(), "10.0.0.1")
	expectStatus(t, do(h, "GET", "/v1/ok", nil), 200, "the first")
	wantLimited(t, do(h, "GET", "/v1/ok", nil), 429, "the second, with none in flight")
}

// timerSocket only sends, so it reads in a goroutine of its own, as
// pkg/http/CLAUDE.md asks.
type timerSocket struct{ pkghttp.Controller }

func (this timerSocket) SOCKET(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	conn, out, err := this.Upgrade(w, r)
	if err != nil {
		return
	}
	defer conn.Close()
	defer close(out)

	gone := make(chan struct{})
	go func() {
		defer close(gone)
		for {
			if _, err := this.ReadSocket(conn); err != nil {
				return
			}
		}
	}()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-gone:
			return
		case <-tick.C:
			this.SendMessage(out, "tick")
		}
	}
}

func TestLimitsA12Socket(t *testing.T) {
	const address = "10.0.0.1"
	message := []byte("hello")
	send := func(conn *websocket.Conn, wait time.Duration) error {
		conn.SetWriteDeadline(time.Now().Add(wait))
		return conn.WriteMessage(websocket.TextMessage, message)
	}

	for _, row := range []struct {
		name, path string
		use        func(t *testing.T, conn *websocket.Conn)
	}{
		{"sends and never reads", "/v1/socket", func(t *testing.T, conn *websocket.Conn) {
			conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
			for i := 0; i < 200000; i++ {
				if conn.WriteMessage(websocket.TextMessage, message) != nil {
					return
				}
			}
		}},
		{"sends until its write blocks", "/v1/socket", func(t *testing.T, conn *websocket.Conn) {
			for giveUp := time.Now().Add(60 * time.Second); time.Now().Before(giveUp); {
				err := send(conn, 500*time.Millisecond)
				if err == nil {
					continue
				}
				var timeout net.Error
				if !errors.As(err, &timeout) || !timeout.Timeout() {
					t.Fatalf("the write failed and did not block: %v", err)
				}
				return
			}
			t.Fatal("no write blocked in 60 s")
		}},
		{"handler only sends", "/v1/ticks", func(t *testing.T, conn *websocket.Conn) {
			if _, _, err := conn.ReadMessage(); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			app, _ := newLimitsApp(t, limitsOptions{
				limits: headerNamed + "  address_in_flight: 1\n  in_flight: 2\n",
				routes: []interface{}{
					"/v1/socket", &controller.SocketController{},
					"/v1/ticks", &timerSocket{},
				},
			})
			// The listener Run serves on: a handler reads what the kernel holds
			// for a client that has gone before it sees that, and with the
			// kernel's own buffers that is 400,000 messages, over 1 s with -race.
			srv := httptest.NewUnstartedServer(app.Handler())
			srv.Listener = pkghttp.LimitListener(srv.Listener, app.limits.Connections)
			srv.Start()
			defer srv.Close()

			conn := mustDialFrom(t, srv, row.path, address, nil)
			for i := 1; i <= 3; i++ {
				if other, _, err := dialFrom(srv, row.path, address, nil); err == nil {
					other.Close()
					t.Fatalf("round %d: a second socket opened beside the first", i)
				}
				row.use(t, conn)
				conn.Close()
				if !waitFor(time.Second, func() bool {
					next, _, err := dialFrom(srv, row.path, address, nil)
					if err == nil {
						conn = next
						t.Cleanup(func() { next.Close() })
					}
					return err == nil
				}) {
					t.Fatalf("round %d: the address was still refused 1 s after its client had gone", i)
				}
			}
		})
	}
}

// envLimitsConfig sets limit_in_flight from the environment. Its int field is
// never in the file.
type envLimitsConfig struct {
	Limits struct {
		ClientIPHeader  string `yaml:"client_ip_header" config:"limit_client_ip_header"`
		InFlight        string `yaml:"in_flight" config:"limit_in_flight" env:"LIMIT_IN_FLIGHT"`
		AddressInFlight int    `yaml:"address_in_flight" config:"limit_address_in_flight"`
	} `yaml:"limits"`
}

func TestLimitsC2Env(t *testing.T) {
	for _, row := range []struct {
		name, env string
		held      []int // by address; the next address gets the 503
		share     int   // the default limit_address_in_flight
	}{
		{"variable set", "14", []int{5, 5, 4}, 5},
		{"variable empty", "", []int{2, 2, 2, 0}, 2},
	} {
		t.Run(row.name, func(t *testing.T) {
			// flattenConfig exports the file's value, so the variable is
			// restored whichever holds
			t.Setenv("LIMIT_IN_FLIGHT", "")
			t.Setenv("LIMIT_IN_FLIGHT", row.env)
			held := newHoldRoutes()
			defer held.release()
			app, _ := newLimitsApp(t, limitsOptions{
				limits: headerNamed + "  in_flight: \"6\"\n",
				config: &envLimitsConfig{},
				routes: []interface{}{held.spec()},
			})
			if got := app.limits.AddressInFlight; got != row.share {
				t.Fatalf("limit_address_in_flight = %d, want the default %d", got, row.share)
			}
			addresses := apartAddresses(t, app, len(row.held))
			h := app.Handler()

			var answers []<-chan *httptest.ResponseRecorder
			for i, n := range row.held {
				for ; n > 0; n-- {
					answers = append(answers, held.hold(t, from(h, addresses[i]), getRequest("/v1/hold", nil)))
				}
			}
			last := addresses[len(addresses)-1]
			wantLimited(t, do(from(h, last), "GET", "/v1/ok", nil), 503, "one request more")
			held.release()
			for _, answer := range answers {
				expectStatus(t, <-answer, 200, "a held request")
			}
		})
	}
}
