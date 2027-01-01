package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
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
	"github.com/aghchan/simplegoapp/pkg/mcp"
	"github.com/aghchan/simplegoapp/pkg/postgres"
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
	// one person may hold only one of two places
	people := apartSubjects(t, app, iss, 2)
	h := app.Handler()
	token := validToken(iss, a16Resource, nil)
	third := from(h, addresses[2])

	var answers []<-chan *httptest.ResponseRecorder
	for i, address := range addresses[:2] {
		answers = append(answers, held.hold(t, from(h, address), getRequest("/v1/hold", people[i])))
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

// countedAuth is auth.NewService, wrapped in a countingAuth.
func countedAuth(seen *atomic.Int32) interface{} {
	return func(config map[string]interface{}, log logger.Logger, db postgres.Service) auth.Service {
		return countingAuth{auth.NewService(config, log, db), seen}
	}
}

func TestLimitsA6Refused(t *testing.T) {
	held := newHoldRoutes()
	defer held.release()
	iss := authtest.NewIssuer(t)
	seen := &atomic.Int32{}
	app, _ := newLimitsApp(t, limitsOptions{
		limits:   headerNamed + "  address_in_flight: 1\n",
		iss:      iss,
		routes:   []interface{}{held.spec()},
		services: []interface{}{countedAuth(seen)},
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
		iss   *authtest.Issuer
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
		return kinds{app, app.Handler(), held, bearer(validToken(iss, a16Resource, nil)), iss}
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
		// one person may hold only one of two places
		other := apartSubjects(t, k.app, k.iss, 2)[1]

		first := mustDialFrom(t, srv, "/v1/socket", addresses[0], k.token)
		wantLimited(t, do(from(k.h, addresses[0]), "GET", "/v1/ok", k.token), 429, "while its socket is open")
		first.Close()
		waitServed(t, from(k.h, addresses[0]), k.token, "after its socket has closed")

		first = mustDialFrom(t, srv, "/v1/socket", addresses[0], k.token)
		mustDialFrom(t, srv, "/v1/socket", addresses[1], other)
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

		k := build(t)
		h = from(k.h, "10.0.0.1")
		k.held.hold(t, h, getRequest("/v1/hold", k.token))
		wantLimited(t, do(h, "GET", "/nowhere", k.token), 429, "while its address's place is held")
		k.held.release()
		waitServed(t, h, k.token, "after the holder has ended")
		for i := 1; i <= 3; i++ {
			expectStatus(t, do(h, "GET", "/nowhere", k.token), 404, fmt.Sprintf("unknown path %d in a row", i))
		}
	})
}

// Every Handler() of one app counts in the same places.
func TestLimitsTwoHandlers(t *testing.T) {
	held := newHoldRoutes()
	defer held.release()
	app, _ := newLimitsApp(t, limitsOptions{
		limits: headerNamed + "  address_in_flight: 1\n",
		routes: []interface{}{held.spec()},
	})
	held.hold(t, from(app.Handler(), "10.0.0.1"), getRequest("/v1/hold", nil))
	wantLimited(t, do(from(app.Handler(), "10.0.0.1"), "GET", "/v1/ok", nil), 429, "through a second handler")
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

// quickRefill keeps the address rate out of tests that ask until they are
// served: a subject's refusal spends a token of its address's.
const quickRefill = "  address_rate: 1000000\n"

// holdTools serves the tool hold, which does what /v1/hold does.
type holdTools struct{ Held *holdRoutes }

func (this *holdTools) Tools() []mcp.Tool {
	return []mcp.Tool{whoamiTool(), mcp.NewTool(
		mcp.Spec{Name: "hold", Title: "Hold", Description: "Holds until released", ReadOnly: true},
		func(context.Context, whoamiIn) (whoamiOut, error) {
			this.Held.wait()
			return whoamiOut{}, nil
		})}
}

func mcpRequest(body string, token map[string]string) *nethttp.Request {
	r := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Authorization", token["Authorization"])
	return r
}

func TestLimitsS1Subject(t *testing.T) {
	build := func(t *testing.T, limits string) (*App, *holdRoutes, *authtest.Issuer) {
		held := newHoldRoutes()
		t.Cleanup(held.release)
		iss := authtest.NewIssuer(t)
		app, _ := newLimitsApp(t, limitsOptions{
			limits:   headerNamed + limits,
			iss:      iss,
			routes:   []interface{}{held.spec(), MCP("/mcp", testInfo, &holdTools{})},
			services: []interface{}{auth.NewService, func() *holdRoutes { return held }},
		})
		return app, held, iss
	}
	whoami := func(t *testing.T, h nethttp.Handler, token map[string]string, what string) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, mcpRequest(whoamiCall, token))
		expectStatus(t, w, 200, what)
	}

	t.Run("places", func(t *testing.T) {
		app, held, iss := build(t, "  subject_in_flight: 2\n")
		addresses := apartAddresses(t, app, 3)
		people := apartSubjects(t, app, iss, 2)
		h := app.Handler()

		var answers []<-chan *httptest.ResponseRecorder
		for i := 0; i < 2; i++ {
			answers = append(answers, held.hold(t, h, mcpRequest(callBody("hold", "{}"), people[0])))
		}
		// so the two running calls hold neither of the person's places
		for _, address := range addresses[:2] {
			answers = append(answers, held.hold(t, from(h, address), getRequest("/v1/hold", people[0])))
		}

		third := from(h, addresses[2])
		wantLimited(t, do(third, "GET", "/v1/ok", people[0]), 429, "one person from a third address")
		expectStatus(t, do(third, "GET", "/v1/ok", people[1]), 200, "another person")
		whoami(t, third, people[0], "a connector call of the person over the limit")
		held.release()
		for _, answer := range answers {
			expectStatus(t, <-answer, 200, "a held request")
		}
		expectStatus(t, do(third, "GET", "/v1/ok", people[0]), 200, "the person once the requests have ended")
	})

	t.Run("rate", func(t *testing.T) {
		app, _, iss := build(t, "  subject_burst: 2\n  subject_rate: 1\n")
		h := from(app.Handler(), "10.0.0.1")
		token := bearer(validToken(iss, a16Resource, nil))
		for i := 1; i <= 3; i++ {
			whoami(t, h, token, fmt.Sprintf("connector call %d", i))
		}
		for i := 1; i <= 2; i++ {
			expectStatus(t, do(h, "GET", "/v1/ok", token), 200, fmt.Sprintf("request %d", i))
		}
		wantLimited(t, do(h, "GET", "/v1/ok", token), 429, "request 3, with none held")
		whoami(t, h, token, "a connector call over the rate")
	})

	t.Run("no sign-in", func(t *testing.T) {
		held := newHoldRoutes()
		defer held.release()
		app, _ := newLimitsApp(t, limitsOptions{
			limits: headerNamed + "  subject_in_flight: 1\n  subject_burst: 1\n  subject_rate: 1\n",
			routes: []interface{}{held.spec()},
		})
		h := from(app.Handler(), "10.0.0.1")
		for i := 0; i < 3; i++ {
			held.hold(t, h, getRequest("/v1/hold", nil))
			expectStatus(t, do(h, "GET", "/v1/ok", nil), 200, "a request")
		}
	})
}

func TestLimitsS1Socket(t *testing.T) {
	iss := authtest.NewIssuer(t)
	app, _ := newLimitsApp(t, limitsOptions{
		limits:   headerNamed + quickRefill + "  subject_in_flight: 1\n",
		iss:      iss,
		routes:   []interface{}{"/v1/socket", &controller.SocketController{}},
		services: []interface{}{auth.NewService},
	})
	srv := httptest.NewServer(app.Handler())
	defer srv.Close()
	token := bearer(validToken(iss, a16Resource, nil))

	conn := mustDialFrom(t, srv, "/v1/socket", "10.0.0.1", token)
	if other, res, err := dialFrom(srv, "/v1/socket", "10.0.0.2", token); err == nil {
		other.Close()
		t.Fatal("a second socket opened beside the first")
	} else if res == nil || res.StatusCode != 429 {
		t.Fatalf("a second socket: %v, answer %v; want the 429", err, res)
	}
	conn.Close()
	if !waitFor(time.Second, func() bool {
		next, _, err := dialFrom(srv, "/v1/socket", "10.0.0.1", token)
		if err == nil {
			next.Close()
		}
		return err == nil
	}) {
		t.Fatal("still refused 1 s after the socket had closed")
	}
}

func TestLimitsS1CallerKey(t *testing.T) {
	iss := authtest.NewIssuer(t)
	held := newHoldRoutes()
	app, _ := newLimitsApp(t, limitsOptions{
		limits:   headerNamed,
		iss:      iss,
		routes:   []interface{}{held.spec(), MCP("/mcp", testInfo, &whoamiTools{})},
		services: []interface{}{auth.NewService},
	})
	type seen struct {
		key     string
		named   bool
		subject string
	}
	var got seen
	inner := app.inner
	app.inner = nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		got.key, got.named = pkghttp.CallerKey(r.Context())
		id, _ := auth.FromContext(r.Context())
		got.subject = id.Subject
		inner.ServeHTTP(w, r)
	})
	h := from(app.Handler(), "10.0.0.1")
	token := validToken(iss, a16Resource, nil)

	for _, row := range []struct {
		name string
		send func() *httptest.ResponseRecorder
		want seen
	}{
		{"a signed-in route", func() *httptest.ResponseRecorder { return do(h, "GET", "/v1/ok", bearer(token)) }, seen{"10.0.0.1", true, "user-1"}},
		{"GET /health", func() *httptest.ResponseRecorder { return do(h, "GET", "/health", nil) }, seen{}},
		{"a connector call", func() *httptest.ResponseRecorder { return mcpPost(h, "/mcp", whoamiCall, token) }, seen{subject: "user-1"}},
	} {
		got = seen{key: "never reached"}
		expectStatus(t, row.send(), 200, row.name)
		if got != row.want {
			t.Errorf("%s: the inner handler saw %+v, want %+v", row.name, got, row.want)
		}
	}
}

func TestLimitsA2SignedIn(t *testing.T) {
	setBudget(t, 100*time.Millisecond)
	held := newHoldRoutes()
	defer held.release()
	iss := authtest.NewIssuer(t)
	app, _ := newLimitsApp(t, limitsOptions{
		limits: headerNamed + quickRefill + "  address_in_flight: 1\n  subject_in_flight: 1\n",
		iss:    iss,
		routes: []interface{}{held.spec(), specMount(func(r *Router) {
			r.HandleFunc("/v1/panic", func(nethttp.ResponseWriter, *nethttp.Request) { panic("boom") })
			r.HandleFunc("/v1/abort", func(nethttp.ResponseWriter, *nethttp.Request) { panic(nethttp.ErrAbortHandler) })
		})},
		services: []interface{}{auth.NewService},
	})
	addresses := apartAddresses(t, app, 2)
	people := apartSubjects(t, app, iss, 2)
	h := app.Handler()
	first, second := from(h, addresses[0]), from(h, addresses[1])

	answer := held.hold(t, first, getRequest("/v1/hold", people[0]))
	wantProblem(t, <-answer, 504, "request timed out", "the held request")
	for i := 0; i < 3; i++ {
		wantLimited(t, do(second, "GET", "/v1/ok", people[0]), 429, "the same person from another address")
		wantLimited(t, do(first, "GET", "/v1/ok", people[1]), 429, "another person from the same address")
		expectStatus(t, do(second, "GET", "/v1/ok", people[1]), 200, "another person from another address")
	}
	held.release()
	waitServed(t, first, people[0], "the same person once the handler has returned")

	for i := 1; i <= 3; i++ {
		expectStatus(t, do(first, "GET", "/v1/panic", people[0]), 500, fmt.Sprintf("panic %d", i))
	}
	expectStatus(t, do(first, "GET", "/v1/ok", people[0]), 200, "after three panics")
	for i := 1; i <= 3; i++ {
		if got := panicOf(func() { do(first, "GET", "/v1/abort", people[0]) }); got != nethttp.ErrAbortHandler {
			t.Fatalf("abort %d: panic %v, want http.ErrAbortHandler", i, got)
		}
	}
	expectStatus(t, do(first, "GET", "/v1/ok", people[0]), 200, "after three aborts")
}

func TestLimitsB1App(t *testing.T) {
	const limit = 16384
	t.Run("order", func(t *testing.T) {
		iss := authtest.NewIssuer(t)
		seen := &atomic.Int32{}
		app, _ := newLimitsApp(t, limitsOptions{
			iss: iss,
			routes: []interface{}{
				sizedSpec(),
				MCP("/mcp", testInfo, &whoamiTools{}),
				Page("/invite/{code}", &invitePage{}),
			},
			services: []interface{}{countedAuth(seen)},
		})
		h := app.Handler()

		wantLimited(t, postJSON(h, "/v1/size", jsonOf(limit+1), nil), 413, "a signed-out body over the limit")
		if n := seen.Load(); n != 0 {
			t.Errorf("the auth layer saw %d requests, want none", n)
		}
		expectStatus(t, postJSON(h, "/v1/size", jsonOf(limit), nil), 401, "a signed-out body at the limit")

		call := mcpPost(h, "/mcp", whoamiCall+strings.Repeat(" ", 200<<10), validToken(iss, a16Resource, nil))
		expectStatus(t, call, 200, "a 200 KiB connector call")
		if result := decodeToolResult(t, call); result.IsError || !strings.Contains(result.Text, "user-1") {
			t.Errorf("the connector call answered %+v", result)
		}
		form := "a=" + strings.Repeat("b", 64<<10-2)
		expectStatus(t, postPage(h, formType, strings.NewReader(form)), 200, "a 64 KiB page form")
	})

	t.Run("spends no subject token", func(t *testing.T) {
		iss := authtest.NewIssuer(t)
		app, _ := newLimitsApp(t, limitsOptions{
			limits:   "  subject_burst: 1\n  subject_rate: 1\n",
			iss:      iss,
			routes:   []interface{}{sizedSpec()},
			services: []interface{}{auth.NewService},
		})
		h, token := app.Handler(), bearer(validToken(iss, a16Resource, nil))
		wantLimited(t, postJSON(h, "/v1/size", jsonOf(limit+1), token), 413, "a signed-in body over the limit")
		wantSized(t, postJSON(h, "/v1/size?n=5", jsonOf(limit), token), 5, "the same person's next request")
		wantLimited(t, postJSON(h, "/v1/size", jsonOf(limit), token), 429, "the one after it")
	})

	t.Run("address over its rate", func(t *testing.T) {
		app, _ := newLimitsApp(t, limitsOptions{
			limits: headerNamed + "  address_burst: 1\n  address_rate: 1\n",
			routes: []interface{}{sizedSpec()},
		})
		h := from(app.Handler(), "10.0.0.1")
		wantSized(t, do(h, "GET", "/v1/size?n=5", nil), 5, "the first request")
		wantLimited(t, postJSON(h, "/v1/size", jsonOf(limit+1), nil), 429, "a body over the limit")
	})

	t.Run("address over its places", func(t *testing.T) {
		held := newHoldRoutes()
		defer held.release()
		app, _ := newLimitsApp(t, limitsOptions{
			limits: headerNamed + "  address_in_flight: 1\n",
			routes: []interface{}{held.spec(), sizedSpec()},
		})
		h := from(app.Handler(), "10.0.0.1")
		held.hold(t, h, getRequest("/v1/hold", nil))
		wantLimited(t, postJSON(h, "/v1/size", jsonOf(limit+1), nil), 429, "a body over the limit")
	})
}

func TestLimitsB3App(t *testing.T) {
	app, _ := newLimitsApp(t, limitsOptions{
		limits: headerNamed + "  body_bytes: 100\n",
		routes: []interface{}{"/v1/socket", &controller.SocketController{}},
	})
	srv := httptest.NewServer(app.Handler())
	defer srv.Close()
	conn := mustDialFrom(t, srv, "/v1/socket", "10.0.0.1", nil)
	conn.SetReadDeadline(time.Now().Add(10 * time.Second))

	send := func(n int) error {
		if err := conn.WriteMessage(websocket.TextMessage, []byte(strings.Repeat("a", n))); err != nil {
			t.Fatalf("sending %d bytes: %v", n, err)
		}
		_, _, err := conn.ReadMessage()
		return err
	}
	if err := send(100); err != nil {
		t.Fatalf("a message of 100 bytes got no answer: %v", err)
	}
	if err := send(101); !websocket.IsCloseError(err, websocket.CloseMessageTooBig) {
		t.Errorf("a message of 101 bytes: %v, want close 1009", err)
	}
}

func TestLimitsB5App(t *testing.T) {
	held := newHoldRoutes()
	defer held.release()
	app, log := newLimitsApp(t, limitsOptions{
		limits: headerNamed + "  address_in_flight: 1\n  body_bytes: 100\n  response_bytes: 1000\n",
		routes: []interface{}{held.spec(), sizedSpec()},
	})
	h := from(app.Handler(), "10.0.0.1")
	upgrade := map[string]string{"Upgrade": "websocket"}

	wantSized(t, postJSON(h, "/v1/size?n=1000", jsonOf(100), upgrade), 1000, "a body and an answer at their limits")
	wantLimited(t, postJSON(h, "/v1/size", jsonOf(101), upgrade), 413, "a body over the limit")
	w := do(h, "GET", "/v1/size?n=1001", upgrade)
	wantLimited(t, w, 500, "an answer over the limit")
	if got := w.Header().Get("X-Sized"); got != "" {
		t.Errorf("the refused answer kept the handler's header: %q", got)
	}
	if n := len(log.find("response too large")); n != 1 {
		t.Errorf("%d response too large lines, want 1:\n%s", n, log.text())
	}
	held.hold(t, h, getRequest("/v1/hold", upgrade))
	wantLimited(t, do(h, "GET", "/v1/size", upgrade), 429, "a request over its address's places")
}

func TestLimitsN3App(t *testing.T) {
	app, _ := newLimitsApp(t, limitsOptions{
		iss:      authtest.NewIssuer(t),
		routes:   []interface{}{sizedSpec()},
		services: []interface{}{auth.NewService},
	})
	srv := httptest.NewServer(app.Handler())
	defer srv.Close()
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	conn.SetDeadline(time.Now().Add(time.Second))
	if _, err := io.WriteString(conn, "POST /v1/size HTTP/1.1\r\nHost: x\r\nContent-Length: 100\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	res, err := nethttp.ReadResponse(reader, nil)
	if err != nil {
		t.Fatalf("no answer within 1 s: %v", err)
	}
	if _, err := io.Copy(io.Discard, res.Body); err != nil || res.StatusCode != 401 {
		t.Errorf("status %d, body error %v; want a whole 401", res.StatusCode, err)
	}
	if b, err := reader.ReadByte(); err != io.EOF {
		t.Errorf("read %q, error %v; want the connection closed within 1 s", b, err)
	}
}

func TestLimitsP1Defaults(t *testing.T) {
	defaults := pkghttp.Limits{
		Connections:     128,
		HeaderBytes:     16384,
		HeaderSeconds:   5,
		IdleSeconds:     120,
		BodyBytes:       16384,
		ResponseBytes:   1048576,
		InFlight:        20,
		AddressInFlight: 8,
		AddressRate:     20,
		AddressBurst:    100,
		SubjectInFlight: 8,
		SubjectRate:     10,
		SubjectBurst:    40,
		ShutdownSeconds: 20,
	}
	held := newHoldRoutes()
	defer held.release()
	iss := authtest.NewIssuer(t)
	app, log := newPagesApp(t, iss, nil, []interface{}{held.spec(), sizedSpec()}, auth.NewService)
	bare := NewApp("localhost", 8080, nil, []interface{}{func() postgres.Service { return fakePostgres{} }}, nil).(*App)
	for name, got := range map[string]pkghttp.Limits{"no limit key": app.limits, "no config struct": bare.limits} {
		if got != defaults {
			t.Errorf("%s: limits %+v, want %+v", name, got, defaults)
		}
	}

	people := apartSubjects(t, app, iss, 3)
	// no header is named, so an address is the connection's
	remote := func(h nethttp.Handler, address string) nethttp.Handler {
		return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
			r.RemoteAddr = address + ":1234"
			h.ServeHTTP(w, r)
		})
	}
	h := app.Handler()
	first := remote(h, "10.0.0.1")
	wantSized(t, postJSON(first, "/v1/size?n=5", jsonOf(16384), people[0]), 5, "a body of 16,384 bytes")
	wantLimited(t, postJSON(first, "/v1/size", jsonOf(16385), people[0]), 413, "a body of 16,385 bytes")
	wantSized(t, do(first, "GET", "/v1/size?n=1048576", people[0]), 1048576, "an answer of 1,048,576 bytes")
	wantLimited(t, do(first, "GET", "/v1/size?n=1048577", people[0]), 500, "an answer of 1,048,577 bytes")
	if n := len(log.find("response too large")); n != 1 {
		t.Errorf("%d response too large lines, want 1", n)
	}

	name := func(i int) string { return fmt.Sprintf("10.0.0.%d", i) }
	addresses := apart(t, 3, app.limits.AddressInFlight, name, func(address string, next nethttp.HandlerFunc) int {
		counted := pkghttp.CallerAddress("", nil, nil)(app.address.Middleware(next))
		return do(remote(counted, address), "GET", "/", nil).Code
	})
	hold := func(person, address, n int) {
		t.Helper()
		for ; n > 0; n-- {
			held.hold(t, remote(h, addresses[address]), getRequest("/v1/hold", people[person]))
		}
	}
	ask := func(person, address int) *httptest.ResponseRecorder {
		return do(remote(h, addresses[address]), "GET", "/v1/ok", people[person])
	}

	hold(0, 0, 4)
	hold(0, 1, 4)
	wantLimited(t, ask(0, 1), 429, "the 9th request of one person over two addresses")
	expectStatus(t, ask(1, 1), 200, "another person from the same address")
	hold(1, 0, 4)
	wantLimited(t, ask(2, 0), 429, "the 9th request of one address")
	expectStatus(t, ask(2, 2), 200, "the same person from another address")
	hold(1, 1, 4)
	hold(2, 2, 4)
	wantLimited(t, ask(2, 2), 503, "the 21st request over three addresses")
}
