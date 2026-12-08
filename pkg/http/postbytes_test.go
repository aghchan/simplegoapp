package http

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func waitServer(d time.Duration) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(d):
			w.WriteHeader(http.StatusOK)
		case <-r.Context().Done():
		}
	}))
}

func TestW28BodyAtLimit(t *testing.T) {
	want := strings.Repeat("a", 64)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, want)
	}))
	defer srv.Close()

	status, _, body, err := PostBytes(context.Background(), srv.URL, nil, nil, 64)
	if err != nil || status != 200 || string(body) != want {
		t.Fatalf("status=%d body=%q err=%v", status, body, err)
	}
}

func TestW28BodyOverLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen", "yes")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		io.WriteString(w, strings.Repeat("a", 65))
	}))
	defer srv.Close()

	status, h, _, err := PostBytes(context.Background(), srv.URL, nil, nil, 64)
	if !errors.Is(err, ErrTooLarge) || status != 200 || h.Get("X-Seen") != "yes" {
		t.Fatalf("status=%d header=%v err=%v", status, h, err)
	}
}

func TestW28ContentLengthOverLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen", "yes")
		io.WriteString(w, strings.Repeat("a", 65))
	}))
	defer srv.Close()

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
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, second.URL, http.StatusFound)
	}))
	defer first.Close()

	status, h, _, err := PostBytes(context.Background(), first.URL, nil, nil, 1024)
	if err != nil || status != 302 || h.Get("Location") != second.URL {
		t.Fatalf("status=%d header=%v err=%v", status, h, err)
	}
	if hits.Load() != 0 {
		t.Fatalf("second server got %d requests", hits.Load())
	}
}

func TestW28RetryAfterReturned(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	status, h, _, err := PostBytes(context.Background(), srv.URL, nil, nil, 1024)
	if err != nil || status != 429 || h.Get("Retry-After") != "7" {
		t.Fatalf("status=%d header=%v err=%v", status, h, err)
	}
}

func TestW28RefusedConnection(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()

	_, _, _, err = PostBytes(context.Background(), "http://"+addr, nil, []byte("x"), 1024)
	if !errors.Is(err, ErrNotSent) {
		t.Fatalf("err = %v, want ErrNotSent", err)
	}
}

func TestW28ClosedWithoutAnswer(t *testing.T) {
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

func TestW28ContextDeadline(t *testing.T) {
	srv := waitServer(2 * time.Second)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, _, _, err := PostBytes(ctx, srv.URL, nil, nil, 1024)
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrNotSent) {
		t.Fatalf("err = %v, want DeadlineExceeded and not ErrNotSent", err)
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("took %v, want <= 200ms", d)
	}
}

func TestW28DefaultTimeout(t *testing.T) {
	old := postDefaultTimeout
	postDefaultTimeout = 100 * time.Millisecond
	t.Cleanup(func() { postDefaultTimeout = old })

	t.Run("deadline overrides default", func(t *testing.T) {
		srv := waitServer(200 * time.Millisecond)
		defer srv.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		status, _, _, err := PostBytes(ctx, srv.URL, nil, nil, 1024)
		if err != nil || status != 200 {
			t.Fatalf("status=%d err=%v", status, err)
		}
	})

	t.Run("default applies without deadline", func(t *testing.T) {
		srv := waitServer(300 * time.Millisecond)
		defer srv.Close()
		start := time.Now()
		_, _, _, err := PostBytes(context.Background(), srv.URL, nil, nil, 1024)
		if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrNotSent) {
			t.Fatalf("err = %v, want DeadlineExceeded and not ErrNotSent", err)
		}
		if d := time.Since(start); d > 200*time.Millisecond {
			t.Fatalf("took %v, want <= 200ms", d)
		}
	})
}

func TestPostBytesSendsHeaderAndBody(t *testing.T) {
	var method, ctype string
	var got []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, ctype = r.Method, r.Header.Get("Content-Type")
		got, _ = io.ReadAll(r.Body)
	}))
	defer srv.Close()

	h := Header{"Content-Type": {"application/json"}}
	_, _, _, err := PostBytes(context.Background(), srv.URL, h, []byte(`{"a":1}`), 1024)
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || ctype != "application/json" || string(got) != `{"a":1}` {
		t.Fatalf("method=%q type=%q body=%q", method, ctype, got)
	}
	if len(h) != 1 {
		t.Fatalf("caller's header mutated: %v", h)
	}
}

func TestPostBytesNilHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	status, _, _, err := PostBytes(context.Background(), srv.URL, nil, []byte("x"), 1024)
	if err != nil || status != 200 {
		t.Fatalf("status=%d err=%v", status, err)
	}
}

func TestPostBytesCancelledBeforeSend(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, _, err := PostBytes(ctx, srv.URL, nil, []byte("x"), 1024)
	if !errors.Is(err, ErrNotSent) || !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want ErrNotSent and Canceled", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("server got %d requests", hits.Load())
	}
}

func TestPostBytesBodyCutMidway(t *testing.T) {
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
		io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\n0123456789")
	}()

	status, _, _, err := PostBytes(context.Background(), "http://"+l.Addr().String(), nil, nil, 1024)
	if status != 200 || err == nil || errors.Is(err, ErrNotSent) || errors.Is(err, ErrTooLarge) {
		t.Fatalf("status=%d err=%v", status, err)
	}
}

func TestPostBytesMalformedURL(t *testing.T) {
	_, _, _, err := PostBytes(context.Background(), "http://exa\x7fmple.com/", nil, nil, 1024)
	if !errors.Is(err, ErrNotSent) {
		t.Fatalf("err = %v, want ErrNotSent", err)
	}

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer srv.Close()
	for _, u := range []string{"ftp://" + srv.Listener.Addr().String() + "/x", "http:///x"} {
		_, _, _, err := PostBytes(context.Background(), u, nil, nil, 1024)
		if !errors.Is(err, ErrNotSent) {
			t.Fatalf("%s: err = %v, want ErrNotSent", u, err)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("server got %d requests", hits.Load())
	}
}

func TestPostBytesCancelledWithCause(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(errors.New("my cause"))
	_, _, _, err := PostBytes(ctx, "http://127.0.0.1:1", nil, []byte("x"), 1024)
	if !errors.Is(err, ErrNotSent) || !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want ErrNotSent and Canceled", err)
	}
}

func TestPostBytesMaxInt64Limit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		io.WriteString(w, "0123456789")
	}))
	defer srv.Close()

	_, _, body, err := PostBytes(context.Background(), srv.URL, nil, nil, math.MaxInt64)
	if err != nil || string(body) != "0123456789" {
		t.Fatalf("body=%q err=%v", body, err)
	}
}

func TestPostBytesBodyReadAfterDeadline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "0123456789")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	status, _, _, err := PostBytes(ctx, srv.URL, nil, nil, 1024)
	if status != 200 || !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrNotSent) {
		t.Fatalf("status=%d err=%v", status, err)
	}
}

func TestPostBytesHTTP2DeadlineNotErrNotSent(t *testing.T) {
	var protoMajor atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		protoMajor.Store(int32(r.ProtoMajor))
		if r.URL.Path == "/warm" {
			return
		}
		<-r.Context().Done()
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	old := postClient.Transport
	postClient.Transport = srv.Client().Transport.(*http.Transport).Clone()
	t.Cleanup(func() {
		postClient.Transport.(*http.Transport).CloseIdleConnections()
		postClient.Transport = old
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
