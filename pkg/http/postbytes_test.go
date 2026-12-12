package http

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// W28. Every case names the transport it sets on postClient (or on
// noRedirectClient for GetBytes): a clone of its httptest server's, a clone
// of http.DefaultTransport, a clone with DialContext replaced, or the stub.
// No test runs in parallel: they set package variables.

func usePostTransport(t *testing.T, rt http.RoundTripper) {
	t.Helper()
	old := postClient.Transport
	postClient.Transport = rt
	t.Cleanup(func() {
		if tr, ok := rt.(*http.Transport); ok {
			tr.CloseIdleConnections()
		}
		postClient.Transport = old
	})
}

func useGetTransport(t *testing.T, rt *http.Transport) {
	t.Helper()
	old := noRedirectClient.Transport
	noRedirectClient.Transport = rt
	t.Cleanup(func() {
		rt.CloseIdleConnections()
		noRedirectClient.Transport = old
	})
}

func serverTransport(srv *httptest.Server) *http.Transport {
	return srv.Client().Transport.(*http.Transport).Clone()
}

func defaultTransport() *http.Transport {
	return http.DefaultTransport.(*http.Transport).Clone()
}

// newServer starts an httptest server, closed at cleanup, and points
// postClient and noRedirectClient at a clone of its transport.
func newServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	usePostTransport(t, serverTransport(srv))
	useGetTransport(t, serverTransport(srv))
	return srv
}

func newHTTP2Server(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(h)
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)
	usePostTransport(t, serverTransport(srv))
	return srv
}

func waitHandler(d time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(d):
			w.WriteHeader(http.StatusOK)
		case <-r.Context().Done():
		}
	}
}

// refusedAddr returns an address whose listener is closed, so a dial to it
// is refused.
func refusedAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	return addr
}

// silentListener accepts TCP connections and never writes to them, so a TLS
// handshake against it never completes.
func silentListener(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		l.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			c.Close()
		}
	})
	return l.Addr().String()
}

func countingTrace(ctx context.Context, getConn, gotConn *atomic.Int32) context.Context {
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GetConn: func(string) { getConn.Add(1) },
		GotConn: func(httptrace.GotConnInfo) { gotConn.Add(1) },
	})
}

func assertNoResponse(t *testing.T, status int, h Header) {
	t.Helper()
	if status != 0 || h != nil {
		t.Errorf("status=%d header=%v, want 0 and nil", status, h)
	}
}

func isCtxErr(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func TestW28BodyAtLimit(t *testing.T) {
	want := strings.Repeat("a", 64)
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, want)
	})

	status, _, body, err := PostBytes(context.Background(), srv.URL, nil, nil, 64)
	if err != nil || status != 200 || string(body) != want {
		t.Fatalf("status=%d body=%q err=%v", status, body, err)
	}
}

func TestW28BodyOverLimit(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen", "yes")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		io.WriteString(w, strings.Repeat("a", 65))
	})

	status, h, _, err := PostBytes(context.Background(), srv.URL, nil, nil, 64)
	if !errors.Is(err, ErrTooLarge) || status != 200 || h.Get("X-Seen") != "yes" {
		t.Fatalf("status=%d header=%v err=%v", status, h, err)
	}
}

func TestW28ContentLengthOverLimit(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen", "yes")
		io.WriteString(w, strings.Repeat("a", 65))
	})

	status, h, _, err := PostBytes(context.Background(), srv.URL, nil, nil, 64)
	if !errors.Is(err, ErrTooLarge) || status != 200 || h.Get("X-Seen") != "yes" {
		t.Fatalf("status=%d header=%v err=%v", status, h, err)
	}
}

func TestW28RedirectNotFollowed(t *testing.T) {
	var hits atomic.Int32
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer second.Close()
	first := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, second.URL, http.StatusFound)
	})

	status, h, _, err := PostBytes(context.Background(), first.URL, nil, nil, 1024)
	if err != nil || status != 302 || h.Get("Location") != second.URL {
		t.Fatalf("status=%d header=%v err=%v", status, h, err)
	}
	if hits.Load() != 0 {
		t.Fatalf("second server got %d requests", hits.Load())
	}
}

func TestW28RetryAfterReturned(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
	})

	status, h, _, err := PostBytes(context.Background(), srv.URL, nil, nil, 1024)
	if err != nil || status != 429 || h.Get("Retry-After") != "7" {
		t.Fatalf("status=%d header=%v err=%v", status, h, err)
	}
}

func TestW28StatusBesideDeadlineInBody(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen", "yes")
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "0123456789")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	status, h, _, err := PostBytes(ctx, srv.URL, nil, nil, 1024)
	if status != 200 || h.Get("X-Seen") != "yes" || !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrNotSent) {
		t.Fatalf("status=%d header=%v err=%v", status, h, err)
	}
}

// Transport: a clone of http.DefaultTransport (a raw listener, no httptest
// server).
func TestW28StatusBesideBodyCutShort(t *testing.T) {
	usePostTransport(t, defaultTransport())
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 0, 1024)
		tmp := make([]byte, 256)
		for !bytes.Contains(buf, []byte("\r\n\r\n")) {
			n, err := c.Read(tmp)
			if err != nil {
				return
			}
			buf = append(buf, tmp[:n]...)
		}
		io.WriteString(c, "HTTP/1.1 200 OK\r\nX-Seen: yes\r\nContent-Length: 100\r\n\r\n0123456789")
	}()

	status, h, _, err := PostBytes(context.Background(), "http://"+l.Addr().String(), nil, nil, 1024)
	if status != 200 || h.Get("X-Seen") != "yes" || err == nil || errors.Is(err, ErrNotSent) || errors.Is(err, ErrTooLarge) {
		t.Fatalf("status=%d header=%v err=%v", status, h, err)
	}
}

// Transport: a clone of http.DefaultTransport.
func TestW28RefusedConnection(t *testing.T) {
	usePostTransport(t, defaultTransport())
	status, h, _, err := PostBytes(context.Background(), "http://"+refusedAddr(t), nil, []byte("x"), 1024)
	if !errors.Is(err, ErrNotSent) {
		t.Fatalf("err = %v, want ErrNotSent", err)
	}
	assertNoResponse(t, status, h)
}

// Transport: a clone of http.DefaultTransport (a raw listener).
func TestW28ClosedWithoutAnswer(t *testing.T) {
	usePostTransport(t, defaultTransport())
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 0, 1024)
		tmp := make([]byte, 256)
		for !bytes.HasSuffix(buf, []byte("hello")) {
			n, err := c.Read(tmp)
			if err != nil {
				return
			}
			buf = append(buf, tmp[:n]...)
		}
	}()

	_, _, _, err = PostBytes(context.Background(), "http://"+l.Addr().String(), nil, []byte("hello"), 1024)
	if err == nil || errors.Is(err, ErrNotSent) {
		t.Fatalf("err = %v, want a non-ErrNotSent error", err)
	}
}

// Transport: a clone of http.DefaultTransport, which trusts no test
// certificate.
func TestW28UntrustedCertificate(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	defer srv.Close()
	usePostTransport(t, defaultTransport())

	status, h, _, err := PostBytes(context.Background(), srv.URL, nil, []byte("x"), 1024)
	if !errors.Is(err, ErrNotSent) {
		t.Fatalf("err = %v, want ErrNotSent", err)
	}
	assertNoResponse(t, status, h)
	if hits.Load() != 0 {
		t.Fatalf("handler reached %d times", hits.Load())
	}
}

// Transport: a clone of http.DefaultTransport.
func TestW28TLSHandshakeNeverAnswered(t *testing.T) {
	usePostTransport(t, defaultTransport())
	addr := silentListener(t)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	status, h, _, err := PostBytes(ctx, "https://"+addr, nil, []byte("x"), 1024)
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrNotSent) {
		t.Fatalf("err = %v, want DeadlineExceeded and not ErrNotSent", err)
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("took %v, want <= 200ms", d)
	}
	assertNoResponse(t, status, h)
}

func TestW28CancelledBeforeCall(t *testing.T) {
	check := func(t *testing.T, url string, hits *atomic.Int32) {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		status, h, _, err := PostBytes(ctx, url, nil, []byte("x"), 1024)
		if !errors.Is(err, context.Canceled) || errors.Is(err, ErrNotSent) {
			t.Fatalf("err = %v, want Canceled and not ErrNotSent", err)
		}
		assertNoResponse(t, status, h)
		if hits.Load() != 0 {
			t.Fatalf("server reached %d times", hits.Load())
		}
	}

	t.Run("http1", func(t *testing.T) {
		var hits atomic.Int32
		srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
		})
		check(t, srv.URL, &hits)
	})

	// Transport: a clone of the HTTP/2 httptest server's, warmed first.
	t.Run("http2 warmed", func(t *testing.T) {
		var hits, proto atomic.Int32
		srv := newHTTP2Server(t, func(w http.ResponseWriter, r *http.Request) {
			proto.Store(int32(r.ProtoMajor))
			if r.URL.Path != "/warm" {
				hits.Add(1)
			}
		})
		if status, _, _, err := PostBytes(context.Background(), srv.URL+"/warm", nil, nil, 1024); err != nil || status != 200 || proto.Load() != 2 {
			t.Fatalf("warm-up: status=%d proto=%d err=%v", status, proto.Load(), err)
		}
		check(t, srv.URL, &hits)
	})
}

// Transport: a clone of http.DefaultTransport.
func TestW28CancelledWithCause(t *testing.T) {
	usePostTransport(t, defaultTransport())
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(errors.New("my cause"))
	_, _, _, err := PostBytes(ctx, "http://"+refusedAddr(t), nil, []byte("x"), 1024)
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrNotSent) {
		t.Fatalf("err = %v, want Canceled and not ErrNotSent", err)
	}
}

func TestW28UnsupportedSchemeAndNoHost(t *testing.T) {
	var hits atomic.Int32
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	})
	for _, u := range []string{"ftp://" + srv.Listener.Addr().String() + "/x", "http:///x"} {
		var getConn, gotConn atomic.Int32
		ctx := countingTrace(context.Background(), &getConn, &gotConn)
		status, h, _, err := PostBytes(ctx, u, nil, nil, 1024)
		if err == nil || errors.Is(err, ErrNotSent) {
			t.Errorf("%s: err = %v, want a non-ErrNotSent error", u, err)
		}
		assertNoResponse(t, status, h)
		if getConn.Load() != 0 {
			t.Errorf("%s: GetConn fired %d times", u, getConn.Load())
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("server reached %d times", hits.Load())
	}
}

type stubRoundTripper struct{}

func (stubRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("stub: no transport")
}

// Transport: the stub RoundTripper, which fires neither hook.
func TestW28StubRoundTripper(t *testing.T) {
	usePostTransport(t, stubRoundTripper{})
	status, h, _, err := PostBytes(context.Background(), "http://127.0.0.1:1/", nil, []byte("x"), 1024)
	if err == nil || errors.Is(err, ErrNotSent) {
		t.Fatalf("err = %v, want a non-ErrNotSent error", err)
	}
	assertNoResponse(t, status, h)
}

func TestW28UnparseableURLAndBadHeader(t *testing.T) {
	var hits atomic.Int32
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	})
	cases := []struct {
		name   string
		url    string
		header Header
	}{
		{"url", "http://a b/", nil},
		{"header", srv.URL, Header{"X-Bad": {"a\nb"}}},
	}
	for _, c := range cases {
		var getConn, gotConn atomic.Int32
		ctx := countingTrace(context.Background(), &getConn, &gotConn)
		status, h, _, err := PostBytes(ctx, c.url, c.header, []byte("x"), 1024)
		if err == nil || errors.Is(err, ErrNotSent) {
			t.Errorf("%s: err = %v, want a non-ErrNotSent error", c.name, err)
		}
		assertNoResponse(t, status, h)
		if getConn.Load() != 0 {
			t.Errorf("%s: GetConn fired %d times", c.name, getConn.Load())
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("server reached %d times", hits.Load())
	}
}

func TestW28SendsHeaderAndBody(t *testing.T) {
	var method, ctype, tag string
	var got []byte
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		method, ctype, tag = r.Method, r.Header.Get("Content-Type"), r.Header.Get("X-Tag")
		got, _ = io.ReadAll(r.Body)
	})

	h := Header{"Content-Type": {"application/json"}, "X-Tag": {"original"}}
	// GetConn runs after PostBytes built its request and before any byte is
	// written. Changing the caller's map there reaches the server only if the
	// request shares the map or its slices instead of copying them.
	ctx := httptrace.WithClientTrace(context.Background(), &httptrace.ClientTrace{
		GetConn: func(string) {
			h["X-Tag"][0] = "changed"
			h.Set("Content-Type", "text/plain")
		},
	})
	_, _, _, err := PostBytes(ctx, srv.URL, h, []byte(`{"a":1}`), 1024)
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || ctype != "application/json" || string(got) != `{"a":1}` {
		t.Fatalf("method=%q type=%q body=%q", method, ctype, got)
	}
	if tag != "original" {
		t.Fatalf("server saw X-Tag %q: the request shares the caller's header", tag)
	}
	if len(h) != 2 {
		t.Fatalf("caller's header gained keys: %v", h)
	}
}

// Transport: a clone of http.DefaultTransport (never reached).
func TestW28CancelledUnbuildableRequest(t *testing.T) {
	usePostTransport(t, defaultTransport())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	status, h, _, err := PostBytes(ctx, "http://a b/", nil, []byte("x"), 1024)
	if err != context.Canceled {
		t.Fatalf("err = %v, want context.Canceled alone", err)
	}
	assertNoResponse(t, status, h)
}

// cancelRoundTripper ends the call's context, then answers with a
// Content-Length over the caller's limit, so ctx has ended before the size
// check.
type cancelRoundTripper struct{ cancel context.CancelFunc }

func (this cancelRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	this.cancel()
	return &http.Response{
		StatusCode:    http.StatusOK,
		Header:        Header{"X-Seen": {"yes"}},
		ContentLength: 100,
		Body:          io.NopCloser(strings.NewReader(strings.Repeat("a", 100))),
		Request:       req,
	}, nil
}

// Transport: cancelRoundTripper, a stub that ends ctx before answering.
func TestW28CtxEndedBeforeTooLarge(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	usePostTransport(t, cancelRoundTripper{cancel})

	status, h, _, err := PostBytes(ctx, "http://127.0.0.1:1/", nil, []byte("x"), 10)
	if err != context.Canceled || errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want context.Canceled alone, not ErrTooLarge", err)
	}
	if status != 200 || h.Get("X-Seen") != "yes" {
		t.Fatalf("status=%d header=%v, want 200 and the header", status, h)
	}
}

// A deadline with a cause ends the body read: the error is ctx.Err(), never
// the cause net/http reports.
func TestW28DeadlineCauseInBody(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen", "yes")
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "0123456789")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})

	cause := errors.New("my cause")
	ctx, cancel := context.WithTimeoutCause(context.Background(), 100*time.Millisecond, cause)
	defer cancel()
	status, h, _, err := PostBytes(ctx, srv.URL, nil, nil, 1024)
	if !errors.Is(err, context.DeadlineExceeded) || err != ctx.Err() || errors.Is(err, cause) {
		t.Fatalf("err = %v, want ctx.Err() (DeadlineExceeded), not the cause", err)
	}
	if status != 200 || h.Get("X-Seen") != "yes" {
		t.Fatalf("status=%d header=%v, want 200 and the header", status, h)
	}
}

func TestW28NilHeader(t *testing.T) {
	var ctypes []string
	var hasCtype bool
	var length int64
	var got []byte
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		ctypes, hasCtype = r.Header["Content-Type"]
		length = r.ContentLength
		got, _ = io.ReadAll(r.Body)
	})

	status, _, _, err := PostBytes(context.Background(), srv.URL, nil, []byte("abc"), 1024)
	if err != nil || status != 200 {
		t.Fatalf("status=%d err=%v", status, err)
	}
	if hasCtype {
		t.Errorf("server saw Content-Type %q, want none", ctypes)
	}
	if length != 3 || string(got) != "abc" {
		t.Errorf("server saw Content-Length %d and body %q, want 3 and abc", length, got)
	}
}

type failWriteConn struct{ net.Conn }

func (failWriteConn) Write([]byte) (int, error) {
	return 0, errors.New("write refused")
}

// Transport: a clone of the httptest server's, with DialContext replaced by
// one whose connections fail every write with nothing written.
func TestW28FirstWriteFails(t *testing.T) {
	var hits atomic.Int32
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	})
	tr := serverTransport(srv)
	var d net.Dialer
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := d.DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return failWriteConn{c}, nil
	}
	usePostTransport(t, tr)

	var getConn, gotConn atomic.Int32
	ctx := countingTrace(context.Background(), &getConn, &gotConn)
	status, h, _, err := PostBytes(ctx, srv.URL, nil, []byte("x"), 1024)
	if err == nil || errors.Is(err, ErrNotSent) || isCtxErr(err) {
		t.Fatalf("err = %v, want a plain error", err)
	}
	assertNoResponse(t, status, h)
	if gotConn.Load() != 1 {
		t.Errorf("GotConn fired %d times, want 1", gotConn.Load())
	}
	if hits.Load() != 0 {
		t.Errorf("handler reached %d times, want 0", hits.Load())
	}
}

// Transport: a clone of the httptest server's, with DialContext replaced by
// one that connects once and refuses every later dial.
func TestW28ReusedConnRedialRefused(t *testing.T) {
	var hits atomic.Int32
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/warm" {
			return
		}
		hits.Add(1)
		io.ReadAll(r.Body)
		c, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		c.Close()
	})
	refused := refusedAddr(t)
	tr := serverTransport(srv)
	var d net.Dialer
	var dials atomic.Int32
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if dials.Add(1) > 1 {
			return d.DialContext(ctx, network, refused)
		}
		return d.DialContext(ctx, network, addr)
	}
	usePostTransport(t, tr)

	if status, _, _, err := PostBytes(context.Background(), srv.URL+"/warm", nil, nil, 1024); err != nil || status != 200 {
		t.Fatalf("warm-up: status=%d err=%v", status, err)
	}

	var getConn, gotConn atomic.Int32
	ctx := countingTrace(context.Background(), &getConn, &gotConn)
	h := Header{"Idempotency-Key": {"k1"}}
	status, rh, _, err := PostBytes(ctx, srv.URL, h, []byte("x"), 1024)
	if err == nil || errors.Is(err, ErrNotSent) || isCtxErr(err) {
		t.Fatalf("err = %v, want a plain error", err)
	}
	assertNoResponse(t, status, rh)
	if hits.Load() != 1 {
		t.Errorf("handler reached %d times, want 1", hits.Load())
	}
	if dials.Load() < 2 || getConn.Load() < 2 {
		t.Errorf("dials=%d GetConn=%d: net/http did not redial, so the case proves nothing", dials.Load(), getConn.Load())
	}
}

func TestW28ContextDeadline(t *testing.T) {
	srv := newServer(t, waitHandler(2*time.Second))

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	status, h, _, err := PostBytes(ctx, srv.URL, nil, nil, 1024)
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrNotSent) {
		t.Fatalf("err = %v, want DeadlineExceeded and not ErrNotSent", err)
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("took %v, want <= 200ms", d)
	}
	assertNoResponse(t, status, h)
}

func TestW28DefaultTimeout(t *testing.T) {
	old := postDefaultTimeout
	postDefaultTimeout = 100 * time.Millisecond
	t.Cleanup(func() { postDefaultTimeout = old })

	t.Run("deadline overrides default", func(t *testing.T) {
		srv := newServer(t, waitHandler(200*time.Millisecond))
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		status, _, _, err := PostBytes(ctx, srv.URL, nil, nil, 1024)
		if err != nil || status != 200 {
			t.Fatalf("status=%d err=%v", status, err)
		}
	})

	ends := func(t *testing.T, url string) {
		t.Helper()
		start := time.Now()
		status, h, _, err := PostBytes(context.Background(), url, nil, nil, 1024)
		if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrNotSent) {
			t.Fatalf("err = %v, want DeadlineExceeded and not ErrNotSent", err)
		}
		if d := time.Since(start); d > 200*time.Millisecond {
			t.Fatalf("took %v, want <= 200ms", d)
		}
		assertNoResponse(t, status, h)
	}

	t.Run("server never answers", func(t *testing.T) {
		srv := newServer(t, waitHandler(time.Minute))
		ends(t, srv.URL)
	})

	// Transport: a clone of http.DefaultTransport.
	t.Run("TLS handshake never answered", func(t *testing.T) {
		usePostTransport(t, defaultTransport())
		ends(t, "https://"+silentListener(t))
	})
}

func TestW28GetBytesFixedTimeout(t *testing.T) {
	old := noRedirectClient.Timeout
	noRedirectClient.Timeout = 100 * time.Millisecond
	t.Cleanup(func() { noRedirectClient.Timeout = old })
	srv := newServer(t, waitHandler(time.Minute))

	ctx1s, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for name, ctx := range map[string]context.Context{
		"no deadline": context.Background(), "1s deadline": ctx1s,
	} {
		start := time.Now()
		_, _, err := GetBytes(ctx, srv.URL, 1024)
		if err == nil {
			t.Errorf("%s: err = nil, want a timeout", name)
		}
		if d := time.Since(start); d > 200*time.Millisecond {
			t.Errorf("%s: took %v, want <= 200ms", name, d)
		}
	}
}

// bodyHandler serves body; flushed first, so no Content-Length is sent, when
// chunked.
func bodyHandler(body string, chunked bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if chunked {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
		}
		io.WriteString(w, body)
	}
}

func bothReads(url string, maxBytes int64) map[string]func() ([]byte, error) {
	return map[string]func() ([]byte, error){
		"GetBytes": func() ([]byte, error) {
			_, b, err := GetBytes(context.Background(), url, maxBytes)
			return b, err
		},
		"PostBytes": func() ([]byte, error) {
			_, _, b, err := PostBytes(context.Background(), url, nil, nil, maxBytes)
			return b, err
		},
	}
}

func TestW28MaxBytesZeroAndNegative(t *testing.T) {
	for _, maxBytes := range []int64{0, -1} {
		empty := newServer(t, bodyHandler("", false))
		for name, read := range bothReads(empty.URL, maxBytes) {
			if b, err := read(); err != nil || len(b) != 0 {
				t.Errorf("%s(%d) empty body: body=%q err=%v, want empty and nil", name, maxBytes, b, err)
			}
		}
		for _, chunked := range []bool{false, true} {
			one := newServer(t, bodyHandler("a", chunked))
			for name, read := range bothReads(one.URL, maxBytes) {
				if _, err := read(); !errors.Is(err, ErrTooLarge) {
					t.Errorf("%s(%d) one byte (chunked=%v): err = %v, want ErrTooLarge", name, maxBytes, chunked, err)
				}
			}
		}
	}
}

func TestW28MaxInt64(t *testing.T) {
	want := strings.Repeat("x", 100)
	for _, chunked := range []bool{false, true} {
		srv := newServer(t, bodyHandler(want, chunked))
		for name, read := range bothReads(srv.URL, math.MaxInt64) {
			if b, err := read(); err != nil || string(b) != want {
				t.Errorf("%s (chunked=%v): body=%q err=%v, want the 100 bytes", name, chunked, b, err)
			}
		}
	}
}

func TestW28GetBytesTooLarge(t *testing.T) {
	for name, chunked := range map[string]bool{"Content-Length over": false, "body over": true} {
		srv := newServer(t, bodyHandler(strings.Repeat("a", 65), chunked))
		_, _, err := GetBytes(context.Background(), srv.URL, 64)
		if !errors.Is(err, ErrTooLarge) || err.Error() != "http: response body too large" {
			t.Errorf("%s: err = %v, want ErrTooLarge with its text", name, err)
		}
	}
}

// Transport: a clone of the HTTP/2 httptest server's, warmed first.
func TestW28HTTP2DeadlineNotErrNotSent(t *testing.T) {
	var protoMajor atomic.Int32
	srv := newHTTP2Server(t, func(w http.ResponseWriter, r *http.Request) {
		protoMajor.Store(int32(r.ProtoMajor))
		if r.URL.Path == "/warm" {
			return
		}
		<-r.Context().Done()
	})

	// Warm the pool so the timed posts never wait on a dial or handshake,
	// where ErrNotSent is the right answer.
	if status, _, _, err := PostBytes(context.Background(), srv.URL+"/warm", nil, nil, 1024); err != nil || status != 200 {
		t.Fatalf("warm-up: status=%d err=%v", status, err)
	}
	if protoMajor.Load() != 2 {
		t.Fatalf("warm-up handler saw ProtoMajor %d, want 2", protoMajor.Load())
	}

	body := make([]byte, 8<<20)
	for i := 0; i < 50; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		_, _, _, err := PostBytes(ctx, srv.URL, nil, body, 1024)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrNotSent) {
			t.Fatalf("iteration %d: err = %v, want DeadlineExceeded and not ErrNotSent", i, err)
		}
	}
	if protoMajor.Load() != 2 {
		t.Fatalf("handler saw ProtoMajor %d, want 2", protoMajor.Load())
	}
}

// Call A waits at its handler while call B, sharing the transport, is
// refused: the two calls share no trace state.
func TestW28ConcurrentCalls(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		close(started)
		<-release
		c, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		c.Close()
	})

	errA := make(chan error, 1)
	go func() {
		_, _, _, err := PostBytes(context.Background(), srv.URL, nil, []byte("a"), 1024)
		errA <- err
	}()
	<-started

	_, _, _, errB := PostBytes(context.Background(), "http://"+refusedAddr(t), nil, []byte("b"), 1024)
	if !errors.Is(errB, ErrNotSent) {
		t.Errorf("call B: err = %v, want ErrNotSent", errB)
	}

	close(release)
	if err := <-errA; err == nil || errors.Is(err, ErrNotSent) {
		t.Errorf("call A: err = %v, want a non-ErrNotSent error", err)
	}
}

// The order PostBytes relies on: GotConn runs before any byte reaches the
// server, on a new and on a reused connection.
func TestW28GotConnBeforeHandler(t *testing.T) {
	for _, proto := range []int{1, 2} {
		t.Run(map[int]string{1: "http1", 2: "http2"}[proto], func(t *testing.T) {
			var begun atomic.Bool
			var seen atomic.Int32
			h := func(w http.ResponseWriter, r *http.Request) {
				begun.Store(true)
				seen.Store(int32(r.ProtoMajor))
				io.ReadAll(r.Body)
			}
			var srv *httptest.Server
			if proto == 2 {
				srv = newHTTP2Server(t, h)
			} else {
				srv = newServer(t, h)
			}

			for _, wantReused := range []bool{false, true} {
				begun.Store(false)
				var calls atomic.Int32
				var reused, sawBegun atomic.Bool
				ctx := httptrace.WithClientTrace(context.Background(), &httptrace.ClientTrace{
					GotConn: func(info httptrace.GotConnInfo) {
						calls.Add(1)
						reused.Store(info.Reused)
						time.Sleep(100 * time.Millisecond)
						if begun.Load() {
							sawBegun.Store(true)
						}
					},
				})
				status, _, _, err := PostBytes(ctx, srv.URL, nil, []byte("x"), 1024)
				if err != nil || status != 200 || seen.Load() != int32(proto) {
					t.Fatalf("reused=%v: status=%d proto=%d err=%v", wantReused, status, seen.Load(), err)
				}
				if calls.Load() == 0 || reused.Load() != wantReused {
					t.Fatalf("GotConn calls=%d reused=%v, want reused=%v", calls.Load(), reused.Load(), wantReused)
				}
				if sawBegun.Load() {
					t.Errorf("reused=%v: the handler had begun when GotConn returned", wantReused)
				}
			}
		})
	}
}
