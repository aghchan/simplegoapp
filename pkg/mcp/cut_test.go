package mcp

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"runtime/metrics"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
)

// counts is a reading of the reader and slot totals.
type counts struct{ readers, slots int }

func countsOf(l *limits) counts {
	slots, _, readers, _ := l.snapshot()
	return counts{readers: readers, slots: slots}
}

// zeroed fails unless every count is zero and both maps are empty.
func zeroed(t *testing.T, c *connector) {
	t.Helper()
	slots, slotsBy, readers, readersBy := c.inner.limits.snapshot()
	if slots != 0 || len(slotsBy) != 0 || readers != 0 || len(readersBy) != 0 {
		t.Fatalf("snapshot = %d %v %d %v", slots, slotsBy, readers, readersBy)
	}
}

// receive waits up to 2 s for a value on ch.
func receive[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(2 * time.Second):
		t.Fatalf("no %s", what)
		var zero T
		return zero
	}
}

// sendLatest replaces any unread value on a channel of one with v.
func sendLatest[T any](ch chan T, v T) {
	select {
	case <-ch:
	default:
	}
	select {
	case ch <- v:
	default:
	}
}

func sleepTool(name string, d time.Duration) Tool {
	return NewTool(Spec{Name: name, Title: name, Description: "ignores its context", ReadOnly: true},
		func(ctx context.Context, in msgIn) (emptyOut, error) {
			time.Sleep(d)
			return emptyOut{}, nil
		})
}

func withRequestID(r *http.Request, id string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), pkghttp.RequestIDKey, id))
}

func TestM10AfterSDKPanicBeforeCut(t *testing.T) {
	const marker = "M10-MARKER-before"
	c := newConnector(t, echoTool())
	h := pkghttp.Recover(c.log)(c.h)
	tag := newRun(t, func(*http.Request) { panic(marker) })

	w := httptest.NewRecorder()
	h.ServeHTTP(w, tag(withRequestID(mcpRequest(c.token("A"), rpc("tools/list", "")), "req-m10b")))
	checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 500, "internal", "internal server error")
	zeroed(t, c)

	lines := c.log.find("panic before timeout")
	if len(lines) != 1 {
		t.Fatalf("log:\n%s", c.log.text())
	}
	l := lines[0]
	if stack, _ := l.kv["stack"].(string); l.level != "error" || l.kv["panic_type"] != "string" || stack == "" || l.kv["request_id"] != "req-m10b" {
		t.Fatalf("line = %+v", l)
	}
	if len(c.log.find("panic recovered")) != 0 {
		t.Fatalf("Recover saw the panic:\n%s", c.log.text())
	}
	if strings.Contains(c.log.text(), marker) || strings.Contains(w.Body.String(), marker) || strings.Contains(fmt.Sprint(w.Header()), marker) {
		t.Fatalf("the marker leaked: log\n%s\nanswer %v %s", c.log.text(), w.Header(), w.Body.String())
	}

	if w := c.post("A", rpc("tools/list", "")); w.Code != 200 {
		t.Fatalf("next request: %d %s", w.Code, w.Body.String())
	}
}

func TestM10AfterSDKPanicAfterCut(t *testing.T) {
	const marker = "M10-MARKER-after"
	c := newConnector(t, sleepTool("slow", 300*time.Millisecond), echoTool())
	if w := c.post("A", rpc("ping", "")); w.Code != 200 {
		t.Fatalf("priming the key set: %d", w.Code)
	}
	withCallDeadline(t, 100*time.Millisecond)
	tag := newRun(t, func(*http.Request) { panic(marker) })

	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, tag(withRequestID(mcpRequest(c.token("A"), toolCall("slow", `{"mode":""}`)), "req-m10a")))
	checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 504, "timeout", "request timed out")

	l := c.log.waitLine(t, "panic after timeout", 2*time.Second)
	zeroed(t, c)
	if stack, _ := l.kv["stack"].(string); l.level != "error" || l.kv["panic_type"] != "string" || stack == "" || l.kv["request_id"] != "req-m10a" {
		t.Fatalf("line = %+v", l)
	}
	c.log.noLineWithin(t, "panic after timeout", 100*time.Millisecond)
	if strings.Contains(c.log.text(), marker) {
		t.Fatalf("the marker is in the log:\n%s", c.log.text())
	}

	if r := echoText(t, c, "A"); r.IsError {
		t.Fatalf("next request: %+v", r)
	}
}

// m20Limits is the connector whose counters m20Probe and the m20 tool read.
var m20Limits atomic.Pointer[limits]

var (
	m20Decoded = make(chan counts, 1)
	m20Handled = make(chan counts, 1)
)

// m20Probe records the counters while the arguments are decoded.
type m20Probe string

func (this *m20Probe) UnmarshalJSON([]byte) error {
	if l := m20Limits.Load(); l != nil {
		sendLatest(m20Decoded, countsOf(l))
	}
	return nil
}

type m20In struct {
	Probe m20Probe `json:"probe"`
}

func m20Tool() Tool {
	return NewTool(Spec{Name: "m20", Title: "M20", Description: "records the counters", ReadOnly: true},
		func(ctx context.Context, in m20In) (emptyOut, error) {
			if l := m20Limits.Load(); l != nil {
				sendLatest(m20Handled, countsOf(l))
			}
			return emptyOut{V: string(in.Probe)}, nil
		})
}

// m20Connector is a connector whose limits m20Probe and the m20 tool read.
func m20Connector(t *testing.T, tools ...Tool) *connector {
	c := newConnector(t, tools...)
	m20Limits.Store(c.inner.limits)
	t.Cleanup(func() { m20Limits.Store(nil) })
	if w := c.post("A", rpc("ping", "")); w.Code != 200 {
		t.Fatalf("priming the key set: %d", w.Code)
	}
	return c
}

// atSDK registers a run whose afterSDK function sends the counters on the
// returned channel.
func atSDK(t *testing.T, c *connector) (func(*http.Request) *http.Request, <-chan counts) {
	seen := make(chan counts, 1)
	return newRun(t, func(*http.Request) { sendLatest(seen, countsOf(c.inner.limits)) }), seen
}

func TestM20PlaceCoversRequest(t *testing.T) {
	c := m20Connector(t, m20Tool(), sleepTool("slow", 400*time.Millisecond), boomDecodeTool(), m18Tool[countIn]("count"))
	token := c.token("A")
	call := toolCall("m20", `{"probe":"x"}`)

	t.Run("2000 calls", func(t *testing.T) {
		for i := 0; i < 2000; i++ {
			tag, seen := atSDK(t, c)
			w := httptest.NewRecorder()
			c.h.ServeHTTP(w, tag(mcpRequest(token, call)))
			if r := decodeCall(t, w); r.IsError {
				t.Fatalf("run %d: %+v", i, r)
			}
			decoded := receive(t, m20Decoded, "decode reading")
			handled := receive(t, m20Handled, "handler reading")
			after := receive(t, seen, "afterSDK reading")
			if decoded != (counts{1, 0}) || handled != (counts{1, 1}) || after != (counts{1, 0}) {
				t.Fatalf("run %d: decode %+v, handler %+v, afterSDK %+v", i, decoded, handled, after)
			}
			zeroed(t, c)
		}
	})

	for _, tc := range []struct{ name, body string }{
		{"decode panic", toolCall("bomb", `{"bomb":"x"}`)},
		{"schema failure", toolCall("m20", `{}`)},
		{"decode failure", toolCall("count", `{"n":3.0}`)},
		{"initialize", rpc("initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}`)},
		{"ping", rpc("ping", "")},
		{"tools_list", rpc("tools/list", "")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tag, seen := atSDK(t, c)
			w := httptest.NewRecorder()
			c.h.ServeHTTP(w, tag(mcpRequest(token, tc.body)))
			if w.Code != 200 {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			if after := receive(t, seen, "afterSDK reading"); after != (counts{1, 0}) {
				t.Fatalf("afterSDK %+v", after)
			}
			zeroed(t, c)
		})
	}

	t.Run("cut", func(t *testing.T) {
		withCallDeadline(t, 100*time.Millisecond)
		tag, seen := atSDK(t, c)
		w := httptest.NewRecorder()
		c.h.ServeHTTP(w, tag(mcpRequest(token, toolCall("slow", `{"mode":""}`))))
		checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 504, "timeout", "request timed out")
		if got := countsOf(c.inner.limits); got != (counts{1, 1}) {
			t.Fatalf("after the 504: %+v", got)
		}
		if after := receive(t, seen, "afterSDK reading"); after != (counts{1, 0}) {
			t.Fatalf("afterSDK %+v", after)
		}
		eventually(t, "the place to be freed", func() bool { return countsOf(c.inner.limits) == counts{} })
		zeroed(t, c)
	})
}

func boomDecodeTool() Tool {
	return NewTool(Spec{Name: "bomb", Title: "Bomb", Description: "panics while decoding", ReadOnly: true},
		func(ctx context.Context, in bombIn) (emptyOut, error) { return emptyOut{}, nil })
}

// TestM20DeadlinePassedBeforeStart: a deadline already past when Buffered
// runs answers 504 and frees the place once (plan Review Focus 2).
func TestM20DeadlinePassedBeforeStart(t *testing.T) {
	c := newConnector(t, echoTool())
	if w := c.post("A", rpc("ping", "")); w.Code != 200 {
		t.Fatalf("priming the key set: %d", w.Code)
	}
	withCallDeadline(t, time.Nanosecond)
	token := c.token("A")
	check := func(i int) bool {
		slots, slotsBy, readers, readersBy := c.inner.limits.snapshot()
		if slots < 0 || readers < 0 || slotsBy["A"] < 0 || readersBy["A"] < 0 {
			t.Fatalf("run %d: counters below zero: %d %v %d %v", i, slots, slotsBy, readers, readersBy)
		}
		return slots == 0 && readers == 0 && len(slotsBy) == 0 && len(readersBy) == 0
	}
	for i := 0; i < 200; i++ {
		w := httptest.NewRecorder()
		c.h.ServeHTTP(w, mcpRequest(token, toolCall("echo", `{"text":"hi","nested":{"flag":true}}`)))
		checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 504, "timeout", "request timed out")
		eventually(t, "the place to be freed", func() bool { return check(i) })
	}
	time.Sleep(50 * time.Millisecond)
	if !check(200) {
		t.Fatal("counters moved after they read zero")
	}
}

type deadlineSeen struct {
	deadline time.Time
	ok       bool
}

// waitDeadlineTool records its context's deadline, then waits for the context
// to end and signals returned.
func waitDeadlineTool(seen chan<- deadlineSeen, returned chan<- struct{}) Tool {
	return NewTool(Spec{Name: "wait", Title: "Wait", Description: "waits on its context", ReadOnly: true},
		func(ctx context.Context, in msgIn) (emptyOut, error) {
			d, ok := ctx.Deadline()
			seen <- deadlineSeen{d, ok}
			<-ctx.Done()
			returned <- struct{}{}
			return emptyOut{}, nil
		})
}

func TestM23UpgradeStillCut(t *testing.T) {
	seen, returned := make(chan deadlineSeen, 1), make(chan struct{}, 1)
	c := newConnector(t, waitDeadlineTool(seen, returned))
	withCallDeadline(t, 100*time.Millisecond)

	req := mcpRequest(c.token("A"), toolCall("wait", `{"mode":""}`))
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Connection", "Upgrade")
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, req)
	checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 504, "timeout", "request timed out")
	if s := receive(t, seen, "deadline reading"); !s.ok {
		t.Fatal("the handler saw no deadline")
	}
	receive(t, returned, "handler return")
	drained(t, c)
}

func TestM23KeySetWaitOutsideCut(t *testing.T) {
	seen, returned := make(chan deadlineSeen, 1), make(chan struct{}, 1)
	c := newConnector(t, waitDeadlineTool(seen, returned))
	withCallDeadline(t, 100*time.Millisecond)
	var served atomic.Pointer[time.Time]
	c.iss.Handle(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(300 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		now := time.Now()
		served.Store(&now)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(c.iss.KeySet())
	})

	start := time.Now()
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, mcpRequest(c.token("A"), toolCall("wait", `{"mode":""}`)))
	elapsed := time.Since(start)
	checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 504, "timeout", "request timed out")
	s := receive(t, seen, "deadline reading")
	at := served.Load()
	if at == nil || !s.ok || s.deadline.Sub(*at) < 100*time.Millisecond {
		t.Fatalf("deadline %v (ok %v), key set served %v", s.deadline, s.ok, at)
	}
	if elapsed < 400*time.Millisecond || elapsed > 2*time.Second {
		t.Fatalf("504 after %v, want about 400ms", elapsed)
	}
	receive(t, returned, "handler return")
	drained(t, c)
}

// bufSize is the socket buffer both ends of M23's slow readers get.
const bufSize = 16 << 10

// setBuf returns a Control func that sets opt to bufSize on the socket.
func setBuf(opt int) func(network, address string, rc syscall.RawConn) error {
	return func(_, _ string, rc syscall.RawConn) error {
		var serr error
		if err := rc.Control(func(fd uintptr) { serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, opt, bufSize) }); err != nil {
			return err
		}
		return serr
	}
}

// smallServer serves h on a listener whose sockets send through 16 KiB
// buffers, with the given write timeout.
func smallServer(t *testing.T, h http.Handler, writeTimeout time.Duration) *httptest.Server {
	t.Helper()
	ln, err := (&net.ListenConfig{Control: setBuf(syscall.SO_SNDBUF)}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(h)
	_ = srv.Listener.Close()
	srv.Listener = ln
	srv.Config.WriteTimeout = writeTimeout
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

// nonReader sends a POST of body as subject over a connection with a 16 KiB
// receive buffer, and never reads the answer.
func (this *connector) nonReader(t *testing.T, srv *httptest.Server, subject, body string) net.Conn {
	t.Helper()
	conn, err := (&net.Dialer{Control: setBuf(syscall.SO_RCVBUF)}).Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_, err = fmt.Fprintf(conn, "POST /mcp HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nAccept: application/json, text/event-stream\r\nAuthorization: Bearer %s\r\nContent-Length: %d\r\n\r\n%s",
		srv.Listener.Addr(), this.token(subject), len(body), body)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

// fillTool waits for gate, then returns a result whose JSON is exactly 256 KiB.
func fillTool(gate <-chan struct{}) Tool {
	return NewTool(Spec{Name: "big", Title: "Big", Description: "fills the result cap", ReadOnly: true},
		func(ctx context.Context, in msgIn) (emptyOut, error) {
			<-gate
			return emptyOut{V: strings.Repeat("a", maxResultBytes-len(`{"v":""}`))}, nil
		})
}

func TestM23NonReaderHoldsPlace(t *testing.T) {
	gate := make(chan struct{})
	close(gate)
	c := newConnector(t, fillTool(gate))
	if w := c.post("A", rpc("ping", "")); w.Code != 200 {
		t.Fatalf("priming the key set: %d", w.Code)
	}
	srv := smallServer(t, c.h, 500*time.Millisecond)

	start := time.Now()
	c.nonReader(t, srv, "A", toolCall("big", `{"mode":""}`))
	eventually(t, "A to hold a place", func() bool { return readersHeld(c, "A") == 1 })
	deadline := time.Now().Add(5 * time.Second)
	for readersHeld(c, "A") != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the place was never freed")
		}
		time.Sleep(time.Millisecond)
	}
	if held := time.Since(start); held < 500*time.Millisecond {
		t.Fatalf("the place was freed after %v, before the write timeout", held)
	}
	zeroed(t, c)
}

// placesBound is the live heap 40 places may hold for the framework's
// shapes: 40 × 3.82 MiB.
const placesBound = 152.8 * (1 << 20)

func TestM23FullPlacesHeap(t *testing.T) {
	gate := make(chan struct{})
	var gateOnce sync.Once
	open := func() { gateOnce.Do(func() { close(gate) }) }
	t.Cleanup(open)
	c := newConnector(t, fillTool(gate))
	if w := c.post("s1", rpc("ping", "")); w.Code != 200 {
		t.Fatalf("priming the key set: %d", w.Code)
	}
	srv := smallServer(t, c.h, 10*time.Second)
	call := toolCall("big", `{"mode":""}`)

	var conns []net.Conn
	for _, s := range []string{"s1", "s2", "s3", "s4"} {
		for i := 0; i < 8; i++ {
			conns = append(conns, c.nonReader(t, srv, s, call))
		}
	}
	eventually(t, "32 slots", func() bool { return totalSlots(c) == 32 })
	open()
	// The 32 handlers return on their own goroutines; until their slots are
	// free, a 33rd call would be busy.
	eventually(t, "the 32 handlers to return", func() bool { return totalSlots(c) == 0 })
	for i := 0; i < 8; i++ {
		conns = append(conns, c.nonReader(t, srv, "s5", call))
	}
	eventually(t, "40 places", func() bool { n, _ := readers(c); return n == 40 })

	req := mcpRequest(c.token("s6"), rpc("ping", ""))
	req.RequestURI = ""
	u, _ := http.NewRequest(http.MethodPost, srv.URL+"/mcp", req.Body)
	u.Header = req.Header
	resp, err := srv.Client().Do(u)
	if err != nil {
		t.Fatal(err)
	}
	body := readAll(t, resp)
	checkProblem(t, resp.StatusCode, resp.Header, body, 503, "unavailable", "connector busy")

	runtime.GC()
	sample := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(sample)
	live := sample[0].Value.Uint64()
	t.Logf("live heap with 40 places held: %.1f MiB", float64(live)/(1<<20))
	if float64(live) >= placesBound {
		t.Fatalf("live heap %d bytes, bound %.0f", live, float64(placesBound))
	}

	for _, conn := range conns {
		_ = conn.Close()
	}
	eventually(t, "the places to be freed", func() bool { return countsOf(c.inner.limits) == counts{} })
	zeroed(t, c)
}

func readAll(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// blockingLogger waits on gate in every method.
type blockingLogger struct{ gate <-chan struct{} }

func (this blockingLogger) Info(string, ...interface{})  { <-this.gate }
func (this blockingLogger) Warn(string, ...interface{})  { <-this.gate }
func (this blockingLogger) Error(string, ...interface{}) { <-this.gate }
func (this blockingLogger) Fatal(string, ...interface{}) { <-this.gate }

func TestM24BlockedLogSink(t *testing.T) {
	gate := make(chan struct{})
	var gateOnce sync.Once
	open := func() { gateOnce.Do(func() { close(gate) }) }
	t.Cleanup(open)
	c := newConnectorLog(t, blockingLogger{gate}, echoTool())
	if w := c.post("s1", rpc("ping", "")); w.Code != 200 {
		t.Fatalf("priming the key set: %d", w.Code)
	}
	withCallDeadline(t, 100*time.Millisecond)

	var fires atomic.Int32
	allFired := make(chan struct{})
	tag := newRun(t, func(*http.Request) {
		if fires.Add(1) == 40 {
			close(allFired)
		}
	})
	call := toolCall("echo", `{"text":"hi","nested":{"flag":true}}`)
	subjects := []string{"s1", "s2", "s3", "s4", "s5"}
	done := make(chan *httptest.ResponseRecorder, 40)
	for _, s := range subjects {
		token := c.token(s)
		for i := 0; i < 8; i++ {
			go func() {
				w := httptest.NewRecorder()
				c.h.ServeHTTP(w, tag(mcpRequest(token, call)))
				done <- w
			}()
		}
	}
	for i := 0; i < 40; i++ {
		select {
		case w := <-done:
			checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 504, "timeout", "request timed out")
		case <-time.After(5 * time.Second):
			t.Fatalf("only %d of 40 answered", i)
		}
	}
	slots, _, n, by := c.inner.limits.snapshot()
	if n != 40 || slots != 0 || len(by) != 5 {
		t.Fatalf("readers %d %v, slots %d", n, by, slots)
	}
	for _, s := range subjects {
		if by[s] != 8 {
			t.Fatalf("readers by subject = %v", by)
		}
	}

	w := c.post("s6", call)
	checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 503, "unavailable", "connector busy")
	if got := w.Header().Get("Retry-After"); got != "1" {
		t.Fatalf("Retry-After = %q", got)
	}

	open()
	receive(t, allFired, "40 afterSDK fires")
	eventually(t, "the places to be freed", func() bool {
		slots, slotsBy, readers, readersBy := c.inner.limits.snapshot()
		return slots == 0 && readers == 0 && len(slotsBy) == 0 && len(readersBy) == 0
	})
	if r := echoText(t, c, "s6"); r.IsError {
		t.Fatalf("next call: %+v", r)
	}
}
