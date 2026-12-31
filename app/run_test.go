package app

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	nethttp "net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/logger"
)

// childVar names, in a child process, the test that started it.
const childVar = "LIMITS_CHILD"

// child is the command that runs the calling test again, in a process where
// childVar is id. The process ends with the test, and its temporary files with
// it, since one that dies by a signal cleans up nothing.
func child(t *testing.T, id string) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), childVar+"="+id, "TMPDIR="+t.TempDir())
	return cmd
}

// listenOn makes a child's Run use port.
func listenOn(cmd *exec.Cmd, port int) {
	cmd.Env = append(cmd.Env, "HOST=127.0.0.1", fmt.Sprintf("PORT=%d", port))
}

// startApp serves app on a loopback port until the test ends.
func startApp(t *testing.T, app *App) (addr string) {
	t.Helper()
	addr, stop, done := startServe(t, app)
	t.Cleanup(func() {
		stop()
		wantServed(t, done, 30*time.Second)
	})
	return addr
}

// startServe is startApp for a test that ends the serving itself: stop stands
// for the signal, and done has what serve returned.
func startServe(t *testing.T, app *App) (addr string, stop func(), done <-chan error) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	served := make(chan error, 1)
	go func() { served <- app.serve(ctx, func() {}, l) }()
	return l.Addr().String(), cancel, served
}

// wantServed requires serve to return nil within limit.
func wantServed(t *testing.T, done <-chan error, limit time.Duration) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serve returned %v", err)
		}
	case <-time.After(limit):
		t.Errorf("serve did not return within %s", limit)
	}
}

// client is one connection, read through one buffer so that its answers can be
// told apart.
type client struct {
	net.Conn
	in *bufio.Reader
}

func connect(t *testing.T, addr string) client {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return client{conn, bufio.NewReader(conn)}
}

func (this client) send(t *testing.T, text string) {
	t.Helper()
	if _, err := io.WriteString(this, text); err != nil {
		t.Fatal(err)
	}
}

// get asks for path and leaves the answer unread.
func (this client) get(t *testing.T, path string) {
	t.Helper()
	this.send(t, "GET "+path+" HTTP/1.1\r\nHost: x\r\n\r\n")
}

// want200 requires a whole 200 within limit.
func (this client) want200(t *testing.T, limit time.Duration, what string) {
	t.Helper()
	this.SetReadDeadline(time.Now().Add(limit))
	res, err := nethttp.ReadResponse(this.in, nil)
	if err != nil {
		t.Fatalf("%s: no answer: %v", what, err)
	}
	if body, err := io.ReadAll(res.Body); err != nil || res.StatusCode != 200 {
		t.Fatalf("%s: status %d, body %q, error %v; want a whole 200", what, res.StatusCode, body, err)
	}
}

// wantSilence requires the server to close the connection within limit with
// not one byte sent, and returns how long it took.
func (this client) wantSilence(t *testing.T, limit time.Duration, what string) time.Duration {
	t.Helper()
	start := time.Now()
	this.SetReadDeadline(start.Add(limit))
	if got, err := io.ReadAll(this.in); err != nil || len(got) > 0 {
		t.Fatalf("%s: read %q, error %v; want nothing and the end within %s", what, got, err, limit)
	}
	return time.Since(start)
}

func TestLimitsP1Server(t *testing.T) {
	app, _ := newLimitsApp(t, limitsOptions{})
	server := app.newServer()
	if server.ReadTimeout != 15*time.Second || server.WriteTimeout != 15*time.Second ||
		server.ReadHeaderTimeout != 5*time.Second || server.IdleTimeout != 120*time.Second ||
		server.MaxHeaderBytes != 16384 {
		t.Errorf("read %s, write %s, header %s, idle %s, %d header bytes; want 15s, 15s, 5s, 2m0s and 16384",
			server.ReadTimeout, server.WriteTimeout, server.ReadHeaderTimeout, server.IdleTimeout, server.MaxHeaderBytes)
	}

	addr := startApp(t, app)
	var held []client
	for i := range 128 {
		conn := connect(t, addr)
		conn.get(t, "/health")
		conn.want200(t, 10*time.Second, fmt.Sprintf("connection %d", i+1))
		held = append(held, conn)
	}

	last := connect(t, addr)
	last.get(t, "/health")
	last.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	if b, err := last.in.Peek(1); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("connection 129 read %q, error %v; want no answer", b, err)
	}
	held[0].Close()
	last.want200(t, 10*time.Second, "connection 129, once another closed")
}

func TestLimitsH1Headers(t *testing.T) {
	app, _ := newLimitsApp(t, limitsOptions{})
	addr := startApp(t, app)
	// request is a GET whose request line and headers are n bytes.
	request := func(n int) string {
		head, end := "GET /health HTTP/1.1\r\nHost: x\r\nX-Pad: ", "\r\n\r\n"
		return head + strings.Repeat("a", n-len(head)-len(end)) + end
	}

	small := connect(t, addr)
	small.send(t, request(16000))
	small.want200(t, 10*time.Second, "16,000 bytes")

	for i := range 20 {
		large := connect(t, addr)
		large.send(t, request(21000))
		large.SetReadDeadline(time.Now().Add(10 * time.Second))
		got, err := io.ReadAll(large.in)
		if err != nil {
			t.Fatalf("run %d: read %q and then %v, want a clean end", i+1, got, err)
		}
		const status = "431 Request Header Fields Too Large"
		if text := string(got); !strings.HasPrefix(text, "HTTP/1.1 "+status+"\r\n") || !strings.HasSuffix(text, "\r\n\r\n"+status) {
			t.Fatalf("run %d: answer %q, want the whole 431", i+1, got)
		}
		large.Close()
	}
}

// Neither key is at its default, so both must come from the config.
func TestLimitsServerKeys(t *testing.T) {
	app, _ := newLimitsApp(t, limitsOptions{limits: "  connections: 2\n  header_bytes: 1024\n"})
	addr := startApp(t, app)

	large := connect(t, addr)
	large.send(t, "GET /health HTTP/1.1\r\nHost: x\r\nX-Pad: "+strings.Repeat("a", 6000)+"\r\n\r\n")
	large.SetReadDeadline(time.Now().Add(10 * time.Second))
	if got, err := io.ReadAll(large.in); err != nil || !strings.HasPrefix(string(got), "HTTP/1.1 431 ") {
		t.Errorf("6,000 bytes of headers: read %q, error %v; want the 431", got, err)
	}
	large.Close()

	var held []client
	for i := range 2 {
		conn := connect(t, addr)
		conn.get(t, "/health")
		conn.want200(t, 10*time.Second, fmt.Sprintf("connection %d", i+1))
		held = append(held, conn)
	}
	third := connect(t, addr)
	third.get(t, "/health")
	third.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	if b, err := third.in.Peek(1); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("connection 3 read %q, error %v; want no answer", b, err)
	}
	held[0].Close()
	third.want200(t, 10*time.Second, "connection 3, once another closed")
}

// net/http answers these requests itself unless the server is told not to.
func TestLimitsN3Server(t *testing.T) {
	for _, row := range []struct {
		name, request string
		status        int
	}{
		{"OPTIONS *", "OPTIONS * HTTP/1.1\r\nHost: x\r\nContent-Length: 100\r\n\r\n", 404},
		{"OPTIONS *, chunked", "OPTIONS * HTTP/1.1\r\nHost: x\r\nTransfer-Encoding: chunked\r\n\r\n", 404},
		{"another expectation", "POST /health HTTP/1.1\r\nHost: x\r\nExpect: other\r\nContent-Length: 100\r\n\r\n", 417},
	} {
		t.Run(row.name, func(t *testing.T) {
			// with a page, a path mux would clean is a 404 and not a redirect
			app, _ := newLimitsApp(t, limitsOptions{routes: []interface{}{Page("/invite/{code}", &invitePage{})}})
			conn := connect(t, startApp(t, app))
			conn.send(t, row.request)
			conn.SetReadDeadline(time.Now().Add(time.Second))
			got, err := io.ReadAll(conn.in)
			if want := fmt.Sprintf("HTTP/1.1 %d ", row.status); err != nil || !strings.HasPrefix(string(got), want) {
				t.Errorf("read %q, error %v; want a %d and the end within 1 s", got, err, row.status)
			}
		})
	}

	t.Run("OPTIONS * is counted and logged", func(t *testing.T) {
		app, log := newLimitsApp(t, limitsOptions{limits: "  address_burst: 1\n  address_rate: 1\n"})
		conn := connect(t, startApp(t, app))
		for i, refused := range []bool{false, true} {
			conn.send(t, "OPTIONS * HTTP/1.1\r\nHost: x\r\n\r\n")
			conn.SetReadDeadline(time.Now().Add(10 * time.Second))
			res, err := nethttp.ReadResponse(conn.in, nil)
			if err != nil {
				t.Fatalf("request %d: %v", i+1, err)
			}
			io.Copy(io.Discard, res.Body)
			if (res.StatusCode == 429) != refused {
				t.Errorf("request %d: status %d, want a 429 %t", i+1, res.StatusCode, refused)
			}
		}
		if n := len(log.find("request")); n != 2 {
			t.Errorf("%d request lines, want 2", n)
		}
	})
}

func TestLimitsH2Late(t *testing.T) {
	app, _ := newLimitsApp(t, limitsOptions{limits: "  header_seconds: 1\n"})
	addr := startApp(t, app)
	late := connect(t, addr)
	late.send(t, "GET /health HTTP/1.1\r\nHost: x\r\nX-Half: ")

	whole := connect(t, addr)
	whole.get(t, "/health")
	whole.want200(t, time.Second, "a whole request beside it")
	late.wantSilence(t, 2*time.Second, "half a header block")
}

func TestLimitsH3Idle(t *testing.T) {
	app, _ := newLimitsApp(t, limitsOptions{limits: "  idle_seconds: 1\n"})
	conn := connect(t, startApp(t, app))
	conn.get(t, "/health")
	conn.want200(t, 10*time.Second, "the first request")
	time.Sleep(500 * time.Millisecond)
	conn.get(t, "/health")
	conn.want200(t, 10*time.Second, "the second request")
	if took := conn.wantSilence(t, 2*time.Second, "an idle connection"); took < 500*time.Millisecond {
		t.Errorf("closed %s after the second answer, want 0.5 s or more", took)
	}
}

// awaitHeld waits until /v1/hold's handler runs.
func awaitHeld(t *testing.T, held *holdRoutes) {
	t.Helper()
	select {
	case <-held.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the request did not reach its handler")
	}
}

func TestLimitsD1InFlight(t *testing.T) {
	held := newHoldRoutes()
	t.Cleanup(held.release)
	app, log := newLimitsApp(t, limitsOptions{routes: []interface{}{held.spec()}})
	addr, stop, done := startServe(t, app)
	conn := connect(t, addr)
	conn.get(t, "/v1/hold")
	awaitHeld(t, held)

	stop()
	if !waitFor(time.Second, func() bool { return len(log.find("stopping server")) == 1 }) {
		t.Fatalf("no line says that the server stops: %s", log.text())
	}
	// the line comes just before the listener closes
	refused := func() bool {
		late, err := net.Dial("tcp", addr)
		if err == nil {
			late.Close()
		}
		return errors.Is(err, syscall.ECONNREFUSED)
	}
	if !waitFor(time.Second, refused) {
		t.Fatal("a new connection was not refused")
	}
	select {
	case err := <-done:
		t.Fatalf("serve returned %v with a request in flight", err)
	case <-time.After(200 * time.Millisecond):
	}

	held.release()
	conn.want200(t, time.Second, "the request in flight")
	wantServed(t, done, time.Second)
	if cut := log.find("requests cut at shutdown"); len(cut) != 0 {
		t.Errorf("a clean stop logged %v", cut)
	}
}

func TestLimitsD2Cut(t *testing.T) {
	held := newHoldRoutes()
	t.Cleanup(held.release)
	app, log := newLimitsApp(t, limitsOptions{limits: "  shutdown_seconds: 1\n", routes: []interface{}{held.spec()}})
	addr, stop, done := startServe(t, app)
	connect(t, addr).get(t, "/v1/hold")
	awaitHeld(t, held)

	start := time.Now()
	stop()
	wantServed(t, done, 2*time.Second)
	if took := time.Since(start); took < time.Second {
		t.Errorf("serve returned %s after the stop, want 1 s or more", took)
	}
	if cut := log.find("requests cut at shutdown"); len(cut) != 1 || cut[0].level != "warn" {
		t.Errorf("cut lines %v, want one at warn", cut)
	}
}

// freePort is a loopback port nothing listens on.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// awaitHealth waits until GET /health on addr is answered 200.
func awaitHealth(t *testing.T, addr string) {
	t.Helper()
	// no connection is kept: a stop would have to close it
	web := nethttp.Client{Transport: &nethttp.Transport{DisableKeepAlives: true}, Timeout: time.Second}
	if !waitFor(30*time.Second, func() bool {
		res, err := web.Get("http://" + addr + "/health")
		if err != nil {
			return false
		}
		res.Body.Close()
		return res.StatusCode == 200
	}) {
		t.Fatalf("no answer on %s", addr)
	}
}

func TestLimitsD3Signals(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			app, log := newLimitsApp(t, limitsOptions{})
			app.host, app.port = "127.0.0.1", freePort(t)
			returned := make(chan struct{})
			go func() {
				defer close(returned)
				app.Run()
			}()
			awaitHealth(t, fmt.Sprintf("127.0.0.1:%d", app.port))

			self, err := os.FindProcess(os.Getpid())
			if err != nil {
				t.Fatal(err)
			}
			if err := self.Signal(sig); err != nil {
				t.Fatal(err)
			}
			select {
			case <-returned:
			case <-time.After(5 * time.Second):
				t.Fatal("Run did not return within 5 s")
			}
			if len(log.find("stopping server")) != 1 || len(log.find("server stopped")) != 0 {
				t.Errorf("log %s, want one stop and no failure", log.text())
			}
		})
	}
}

func TestLimitsD4PortInUse(t *testing.T) {
	if os.Getenv(childVar) != "" {
		app, _ := newLimitsApp(t, limitsOptions{log: logger.NewService()})
		app.host, app.port = ListenAddr("", 0)
		app.Run()
		return
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	cmd := child(t, "D4")
	listenOn(cmd, l.Addr().(*net.TCPAddr).Port)
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Errorf("the child ended with %v, want exit status 1", err)
	}
	for _, want := range []string{`"level":"fatal"`, `"msg":"server stopped"`, `"error":"listen tcp`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("no %s in the child's output:\n%s", want, out)
		}
	}
}

func TestLimitsD4ServeFails(t *testing.T) {
	app, log := newLimitsApp(t, limitsOptions{})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	if err := app.serve(t.Context(), func() {}, l); !errors.Is(err, net.ErrClosed) {
		t.Errorf("serve on a closed listener returned %v, want its error", err)
	}
	if len(log.find("stopping server")) != 0 {
		t.Error("a failure was logged as a stop")
	}
}

// output collects what a running child writes.
type output struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (this *output) Write(b []byte) (int, error) {
	this.mu.Lock()
	defer this.mu.Unlock()
	return this.buf.Write(b)
}

func (this *output) String() string {
	this.mu.Lock()
	defer this.mu.Unlock()
	return this.buf.String()
}

func TestLimitsD5SecondSignal(t *testing.T) {
	const entered = "the request is held"
	if os.Getenv(childVar) != "" {
		held := newHoldRoutes()
		app, _ := newLimitsApp(t, limitsOptions{log: logger.NewService(), routes: []interface{}{held.spec()}})
		app.host, app.port = ListenAddr("", 0)
		go func() {
			<-held.entered
			fmt.Println(entered)
		}()
		app.Run()
		return
	}

	port := freePort(t)
	cmd := child(t, "D5")
	listenOn(cmd, port)
	out := &output{}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		cmd.Wait()
	}()
	says := func(text string) {
		t.Helper()
		if !waitFor(10*time.Second, func() bool { return strings.Contains(out.String(), text) }) {
			t.Fatalf("the child did not say %q:\n%s", text, out)
		}
	}
	signal := func() {
		t.Helper()
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
	}

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	awaitHealth(t, addr)
	conn := connect(t, addr)
	conn.get(t, "/v1/hold")
	says(entered)
	signal()
	says(`"msg":"stopping server"`)
	select {
	case <-ended:
		t.Fatalf("the first signal ended the child:\n%s", out)
	default:
	}
	signal()
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("the child outlived the second signal by 1 s")
	}

	if status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || !status.Signaled() || status.Signal() != syscall.SIGTERM {
		t.Errorf("the child ended with %v, want the signal", cmd.ProcessState)
	}
	conn.SetReadDeadline(time.Now().Add(time.Second))
	// the end may be a reset, and is not the timeout
	if got, err := io.ReadAll(conn.in); len(got) > 0 || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("the held request read %q, error %v; want no answer and the end", got, err)
	}
}
