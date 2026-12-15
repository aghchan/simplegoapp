package mcptest

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/mcp"
	"github.com/aghchan/simplegoapp/pkg/mcp/internal/measure"
	"github.com/aghchan/simplegoapp/pkg/mcp/internal/wire"
)

// Heap is what RequestHeap measured. Every figure is from runtime/metrics.
type Heap struct {
	Worst    Args   // the request that held the most
	PeakLive uint64 // most heap one request held live, GOGC=1, /gc/heap/live:bytes
	GoalPeak uint64 // every place full: peak /gc/heap/goal:bytes
	OSPeak   uint64 // every place full: peak /memory/classes/total:bytes
	Baseline uint64 // /memory/classes/total:bytes before the first request
}

// Bound is 2 × 40 × PeakLive + Baseline, which an app holds to at most
// 400 MiB.
func (this Heap) Bound() uint64 { return 2*places*this.PeakLive + this.Baseline }

const (
	places         = 40 // reader places per instance
	placesPerOwner = 8  // reader places per subject
	heldResults    = places - placesPerOwner
	bufSize        = 16 << 10 // the socket buffers that keep answers in their places
	writeTimeout   = 15 * time.Second
	sampleEvery    = 100 * time.Microsecond
	waitLimit      = 10 * time.Second
	resource       = "https://mcptest.example/mcp"
)

// standIn is the result a Heaviest body's call returns in place of the
// handler's: quotes filling the 256 KiB result cap, as the both shape's do.
var standIn = []byte(`{"s":"` + strings.Repeat(`\"`, 131066) + `"}`)

// RequestHeap serves tools as app.MCP does, behind sign-in with 40 places and
// the caps, through a real listener. It sends each of args alone, as subject
// s1, and samples the most heap that request holds live with GOGC=1; a body
// that does not reach the handler fails t. A Heaviest body's result is
// replaced by one at the 256 KiB result cap; a given body keeps the
// handler's. With the worst body it then fills every place, 8 clients from s5
// that never read holding answers and 32 from s1 to s4 whose handlers return
// together, and reports the heap goal and the memory taken from the OS from
// the moment all 40 are held. The handler and sign-in log to a logger that
// discards every line.
//
// Baseline, and so Bound, mean something only for the first RequestHeap in a
// process: /memory/classes/total:bytes counts memory the runtime has mapped,
// released or not, and does not fall, so a later call starts from what the
// earlier ones took.
//
// Do not use t.Parallel in a package that calls it: while it runs, every
// connector in the process serves its stand-in and waits on its hold.
func RequestHeap(t testing.TB, info mcp.Info, tools []mcp.Tool, args []Args) Heap {
	t.Helper()
	return requestHeap(t, discard{}, info, tools, args)
}

func requestHeap(t testing.TB, log logger.Logger, info mcp.Info, tools []mcp.Tool, args []Args) Heap {
	t.Helper()
	hook := &measure.Hook{}
	if !measure.Current.CompareAndSwap(nil, hook) {
		t.Fatalf("mcptest: RequestHeap is already running in this process; do not use t.Parallel with it")
		return Heap{}
	}
	t.Cleanup(func() { measure.Current.Store(nil) })
	if len(args) == 0 {
		measure.Current.Store(nil)
		t.Fatalf("mcptest: RequestHeap was given no bodies")
		return Heap{}
	}

	this := &session{t: t, hook: hook, gcPercent: -2}
	defer this.close()
	this.serve(log, info, tools)

	var heap Heap
	heap.Worst, heap.PeakLive, heap.Baseline = this.eachAlone(args)
	heap.GoalPeak, heap.OSPeak = this.everyPlace(heap.Worst)
	return heap
}

// session is one RequestHeap's server, sign-in and clients. close leaves no
// goroutine of its own behind and clears the hook, also on a failed run.
type session struct {
	t         testing.TB
	hook      *measure.Hook
	scope     *scoped
	srv       *httptest.Server
	iss       *authtest.Issuer
	client    *http.Client
	quiet     []net.Conn // the clients that never read
	gcPercent int        // to restore; -2 while unchanged
}

func (this *session) serve(log logger.Logger, info mcp.Info, tools []mcp.Tool) {
	this.t.Helper()
	// The handler is built right after the hook is set, so the reader count
	// the hook holds is this handler's.
	h := mcp.NewHandler(log, info, tools)
	this.scope = &scoped{TB: this.t}
	this.iss = authtest.NewIssuer(this.scope)
	signIn := auth.NewService(this.iss.Config(resource), log)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		this.t.Fatalf("mcptest: listen: %v", err)
	}
	this.srv = httptest.NewUnstartedServer(signIn.Middleware()(h))
	_ = this.srv.Listener.Close()
	this.srv.Listener = smallSends{ln}
	this.srv.Config.WriteTimeout = writeTimeout
	this.srv.Start()
	this.client = &http.Client{Transport: &http.Transport{
		DisableCompression: true,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return dialSmall(ctx, addr)
		},
	}}
}

// eachAlone sends each body alone and returns the one whose request held the
// most heap live, that figure, and the baseline taken before the first.
func (this *session) eachAlone(args []Args) (worst Args, peak, baseline uint64) {
	this.t.Helper()
	this.gcPercent = debug.SetGCPercent(1)
	runtime.GC()
	baseline = readMetrics(osTotal)[0]
	for i, a := range args {
		this.setStandIn(a)
		token := this.token("s1")
		body := []byte(wire.ToolCall(a.Tool, string(a.Body)))
		entered := this.hook.Entered()

		runtime.GC()
		floor := readMetrics(heapLive)[0]
		s := startSampling(nil, heapLive)
		status := this.post(token, body)
		live := s.stop()[0]

		if this.hook.Entered() != entered+1 {
			this.t.Fatalf("mcptest: tool %s %s body did not reach the handler: status %d", a.Tool, a.Rule, status)
		}
		held := uint64(0)
		if live > floor {
			held = live - floor
		}
		if i == 0 || held > peak {
			worst, peak = a, held
		}
	}
	debug.SetGCPercent(this.gcPercent)
	this.gcPercent = -2
	return worst, peak, baseline
}

// everyPlace fills all 40 places with worst and returns the peaks of the heap
// goal and of the memory taken from the OS from the moment all 40 are held.
// It fails t unless every place fills and then empties.
func (this *session) everyPlace(worst Args) (goal, os uint64) {
	this.t.Helper()
	this.waitReaders(worst, 0)
	this.setStandIn(worst)
	body := []byte(wire.ToolCall(worst.Tool, string(worst.Body)))

	start := this.hook.Entered()
	for range placesPerOwner {
		this.quiet = append(this.quiet, this.sendQuiet(this.token("s5"), body))
	}
	this.waitHeld(worst, start+placesPerOwner, placesPerOwner)

	this.hook.Hold(heldResults)
	tokens := make([]string, 0, heldResults)
	for i := range heldResults {
		tokens = append(tokens, this.token(fmt.Sprintf("s%d", 1+i/placesPerOwner)))
	}
	full := &fullPlaces{hook: this.hook, entered: this.hook.Entered() + heldResults, read: make(chan struct{})}
	s := startSampling(full.held, goalBytes, osTotal)
	var wg sync.WaitGroup
	for _, token := range tokens {
		wg.Add(1)
		go func() {
			defer wg.Done()
			this.postAfter(token, body, full.read)
		}()
	}
	wg.Wait()
	peaks := s.stop()
	if !full.seen.Load() {
		this.t.Fatalf("mcptest: tool %s %s body: reader places did not reach %d (%d held)", worst.Tool, worst.Rule, places, full.most.Load())
	}

	this.closeQuiet()
	this.waitReaders(worst, 0)
	measure.Current.Store(nil)
	return peaks[0], peaks[1]
}

// fullPlaces decides when every place is held: once all 32 handlers are
// entered, the 40 places must be held then. Until it decides, the reading
// clients do not read their answers, so an answer cannot leave its place
// before the count is read.
type fullPlaces struct {
	hook    *measure.Hook
	entered int
	read    chan struct{}
	once    sync.Once
	seen    atomic.Bool
	most    atomic.Int64
}

// held reports whether every place has been seen held; it is the sampler's
// filter, so figures are kept only from then on.
func (this *fullPlaces) held() bool {
	if this.seen.Load() {
		return true
	}
	readers := this.hook.Readers()
	if int64(readers) > this.most.Load() {
		this.most.Store(int64(readers))
	}
	if this.hook.Entered() < this.entered {
		return false
	}
	if readers == places {
		this.seen.Store(true)
	}
	this.once.Do(func() { close(this.read) })
	return this.seen.Load()
}

func (this *session) setStandIn(a Args) {
	if a.Rule == "given" {
		this.hook.SetStandIn(nil)
		return
	}
	this.hook.SetStandIn(standIn)
}

func (this *session) token(subject string) string {
	return this.iss.Token("RS256", this.iss.Claims(subject, resource, time.Now()))
}

func (this *session) request(token string, body []byte) *http.Request {
	req, err := http.NewRequest(http.MethodPost, this.srv.URL+"/mcp", bytes.NewReader(body))
	if err != nil {
		this.t.Fatalf("mcptest: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}

// post sends body, reads the whole answer and returns its status, 0 when the
// request failed.
func (this *session) post(token string, body []byte) int {
	resp, err := this.client.Do(this.request(token, body))
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

// postAfter sends body and reads the answer once read is closed.
func (this *session) postAfter(token string, body []byte, read <-chan struct{}) {
	resp, err := this.client.Do(this.request(token, body))
	if err != nil {
		return
	}
	defer resp.Body.Close()
	<-read
	_, _ = io.Copy(io.Discard, resp.Body)
}

// sendQuiet writes the request on a connection with a 16 KiB receive buffer
// and never reads the answer.
func (this *session) sendQuiet(token string, body []byte) net.Conn {
	this.t.Helper()
	conn, err := dialSmall(context.Background(), this.srv.Listener.Addr().String())
	if err != nil {
		this.t.Fatalf("mcptest: dial: %v", err)
	}
	_, err = fmt.Fprintf(conn, "POST /mcp HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nAccept: application/json, text/event-stream\r\nAuthorization: Bearer %s\r\nContent-Length: %d\r\n\r\n%s",
		this.srv.Listener.Addr(), token, len(body), body)
	if err != nil {
		_ = conn.Close()
		this.t.Fatalf("mcptest: write: %v", err)
	}
	return conn
}

func (this *session) closeQuiet() {
	for _, c := range this.quiet {
		_ = c.Close()
	}
	this.quiet = nil
}

// waitHeld waits until the handler has been entered entered times and then
// requires n places held.
func (this *session) waitHeld(a Args, entered, n int) {
	this.t.Helper()
	deadline := time.Now().Add(waitLimit)
	for this.hook.Entered() < entered && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := this.hook.Readers(); this.hook.Entered() < entered || got != n {
		this.t.Fatalf("mcptest: tool %s %s body: reader places did not reach %d (%d held)", a.Tool, a.Rule, n, got)
	}
}

// waitReaders waits until n places are held.
func (this *session) waitReaders(a Args, n int) {
	this.t.Helper()
	if got, ok := this.readersReach(n); !ok {
		this.t.Fatalf("mcptest: tool %s %s body: reader places did not reach %d (%d held)", a.Tool, a.Rule, n, got)
	}
}

func (this *session) readersReach(n int) (int, bool) {
	deadline := time.Now().Add(waitLimit)
	for {
		got := this.hook.Readers()
		if got == n {
			return got, true
		}
		if !time.Now().Before(deadline) {
			return got, false
		}
		time.Sleep(time.Millisecond)
	}
}

// close runs on every return, a failed run's included: it drops the clients,
// waits for the places to empty, stops the server and the issuer, restores
// the collector and clears the hook.
func (this *session) close() {
	this.closeQuiet()
	if this.gcPercent != -2 {
		debug.SetGCPercent(this.gcPercent)
	}
	if this.srv != nil {
		if got, ok := this.readersReach(0); ok {
			this.srv.Close()
		} else {
			this.t.Errorf("mcptest: reader places did not empty (%d held)", got)
			this.srv.CloseClientConnections()
			_ = this.srv.Listener.Close()
		}
	}
	if this.client != nil {
		this.client.CloseIdleConnections()
	}
	if this.scope != nil {
		this.scope.run()
	}
	measure.Current.Store(nil)
}

// scoped runs the cleanups registered on it when RequestHeap returns rather
// than when the test ends, so the issuer it starts does not outlive it.
type scoped struct {
	testing.TB
	mu  sync.Mutex
	fns []func()
}

func (this *scoped) Cleanup(f func()) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.fns = append(this.fns, f)
}

func (this *scoped) run() {
	this.mu.Lock()
	fns := this.fns
	this.fns = nil
	this.mu.Unlock()
	for i := len(fns) - 1; i >= 0; i-- {
		fns[i]()
	}
}

// smallSends gives every accepted connection a 16 KiB send buffer, so an
// answer a client does not read stays in its place.
type smallSends struct{ net.Listener }

func (this smallSends) Accept() (net.Conn, error) {
	c, err := this.Listener.Accept()
	if err != nil {
		return nil, err
	}
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetWriteBuffer(bufSize)
	}
	return c, nil
}

// dialSmall dials addr with a 16 KiB receive buffer.
func dialSmall(ctx context.Context, addr string) (net.Conn, error) {
	c, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetReadBuffer(bufSize)
	}
	return c, nil
}

const (
	heapLive  = "/gc/heap/live:bytes"
	goalBytes = "/gc/heap/goal:bytes"
	osTotal   = "/memory/classes/total:bytes"
)

func readMetrics(names ...string) []uint64 {
	samples := make([]metrics.Sample, len(names))
	for i, n := range names {
		samples[i].Name = n
	}
	metrics.Read(samples)
	out := make([]uint64, len(names))
	for i, s := range samples {
		out[i] = s.Value.Uint64()
	}
	return out
}

// sampling reads metrics every 100 µs on its own goroutine and keeps each
// one's peak over the samples keep allows (every sample when keep is nil).
type sampling struct {
	done  chan struct{}
	ended chan []uint64
}

func startSampling(keep func() bool, names ...string) *sampling {
	this := &sampling{done: make(chan struct{}), ended: make(chan []uint64, 1)}
	samples := make([]metrics.Sample, len(names))
	for i, n := range names {
		samples[i].Name = n
	}
	peaks := make([]uint64, len(names))
	take := func() {
		if keep != nil && !keep() {
			return
		}
		metrics.Read(samples)
		for i, s := range samples {
			peaks[i] = max(peaks[i], s.Value.Uint64())
		}
	}
	take()
	go func() {
		for {
			select {
			case <-this.done:
				take()
				this.ended <- peaks
				return
			case <-time.After(sampleEvery):
				take()
			}
		}
	}()
	return this
}

// stop ends the sampling and returns the peaks.
func (this *sampling) stop() []uint64 {
	close(this.done)
	return <-this.ended
}

// discard is the logger RequestHeap serves with: it keeps nothing.
type discard struct{}

func (discard) Info(string, ...interface{})  {}
func (discard) Warn(string, ...interface{})  {}
func (discard) Error(string, ...interface{}) {}
func (discard) Fatal(string, ...interface{}) {}
