package http

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// graced puts h behind BodyGrace and the layers every request meets, then mws.
func graced(log *levelLogger, h http.HandlerFunc, mws ...Middleware) http.Handler {
	outer := []Middleware{BodyGrace, RequestID, RequestLogger(log), Recover(log), CORS}
	return Chain(h, append(outer, mws...)...)
}

// graceConn is one connection to a server of its own.
type graceConn struct {
	net.Conn
	br *bufio.Reader
}

func dialGrace(t *testing.T, h http.Handler) graceConn {
	t.Helper()
	l := localListener(t)
	srv := &http.Server{Handler: h, ReadTimeout: 15 * time.Second}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	conn := dialTo(t, l)
	return graceConn{conn, bufio.NewReader(conn)}
}

// send writes a request line, its header lines and what follows them.
func (this graceConn) send(t *testing.T, line, body string, header ...string) {
	t.Helper()
	raw := line + " HTTP/1.1\r\nHost: x\r\n" + strings.Join(append(header, "", ""), "\r\n") + body
	if _, err := io.WriteString(this, raw); err != nil {
		t.Fatal(err)
	}
}

// answer reads one whole answer, by the deadline given.
func (this graceConn) answer(t *testing.T, deadline time.Time) *http.Response {
	t.Helper()
	this.SetReadDeadline(deadline)
	res, err := http.ReadResponse(this.br, nil)
	if err != nil {
		t.Fatalf("no answer: %v", err)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("the answer ended after %d bytes: %v", len(body), err)
	}
	res.Body = io.NopCloser(bytes.NewReader(body))
	return res
}

// wantClosed checks that the server closes, with nothing more sent, by the
// deadline of the last answer.
func (this graceConn) wantClosed(t *testing.T) {
	t.Helper()
	if b, err := this.br.ReadByte(); err != io.EOF {
		t.Errorf("read %q, error %v; want the connection closed", b, err)
	}
}

func wantText(t *testing.T, res *http.Response, status int, want string) {
	t.Helper()
	got, _ := io.ReadAll(res.Body)
	if res.StatusCode != status || string(got) != want {
		t.Errorf("status %d, %d bytes %.60q; want %d, %d bytes %.60q",
			res.StatusCode, len(got), got, status, len(want), want)
	}
}

var nineKB = strings.Repeat("a", 9<<10)

func TestLimitsN3Unread(t *testing.T) {
	// one place, taken, so that every request is refused
	busy := NewLimiter(0, 1, 100, 100, oneKey, nil)
	wantTake(t, "the only place", busy, "caller", false, time.Now(), 0)

	text := func(s string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, s) }
	}
	tooMany := func(t *testing.T, res *http.Response) {
		wantRefusal(t, res, 429, "too_many_requests", "too many requests", "1")
	}
	sizes := []Middleware{TimeoutMW(10 * time.Second), LimitSizes(50, 1000, &levelLogger{})}

	for _, tc := range []struct {
		name   string
		line   string
		header []string
		h      http.HandlerFunc
		mws    []Middleware
		want   func(*testing.T, *http.Response)
	}{
		{"429", "POST /", nil, text("ok"), []Middleware{busy.Middleware}, tooMany},
		{"429 on a long path", "POST /" + strings.Repeat("p", 2999), nil, text("ok"), []Middleware{busy.Middleware}, tooMany},
		{"health", "GET /health", nil, text("ok"), nil,
			func(t *testing.T, res *http.Response) { wantText(t, res, 200, "ok") }},
		{"preflight", "OPTIONS /", []string{"Origin: http://x", "Access-Control-Request-Method: POST"}, text("ok"), nil,
			func(t *testing.T, res *http.Response) { wantText(t, res, 204, "") }},
		{"9 KB", "POST /", nil, text(nineKB), nil,
			func(t *testing.T, res *http.Response) { wantText(t, res, 200, nineKB) }},
		{"429 expecting 100", "POST /", []string{"Expect: 100-continue"}, text("ok"), []Middleware{busy.Middleware}, tooMany},
		{"200 expecting 100", "POST /", []string{"Expect: 100-continue"}, text("ok"), nil,
			func(t *testing.T, res *http.Response) { wantText(t, res, 200, "ok") }},
		{"413 expecting 100", "POST /", []string{"Expect: 100-continue"}, text("ok"), sizes, wantTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := dialGrace(t, graced(&levelLogger{}, tc.h, tc.mws...))
			start := time.Now()
			conn.send(t, tc.line, "", append(tc.header, "Content-Length: 100")...)
			tc.want(t, conn.answer(t, start.Add(time.Second)))
			conn.wantClosed(t)
		})
	}

	t.Run("aborted", func(t *testing.T) {
		conn := dialGrace(t, graced(&levelLogger{}, func(http.ResponseWriter, *http.Request) {
			panic(http.ErrAbortHandler)
		}))
		conn.SetReadDeadline(time.Now().Add(time.Second))
		conn.send(t, "POST /", "", "Content-Length: 100")
		conn.wantClosed(t)
	})
}

// heldWriter keeps each write of an answer back for a time, as a slow client
// would.
type heldWriter struct {
	http.ResponseWriter
	hold time.Duration
}

func (this heldWriter) Write(b []byte) (int, error) {
	if len(b) > 0 {
		time.Sleep(this.hold)
	}
	return this.ResponseWriter.Write(b)
}

func (this heldWriter) Unwrap() http.ResponseWriter { return this.ResponseWriter }

func TestLimitsN3NextRequest(t *testing.T) {
	c := Controller{Logger: &levelLogger{}}
	readAll := func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		fmt.Fprintf(w, "%s %v", body, err)
	}
	readNone := func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, nineKB) }
	closeBody := func(w http.ResponseWriter, r *http.Request) {
		r.Body.Close()
		io.WriteString(w, "ok")
	}
	bind := func(w http.ResponseWriter, r *http.Request) {
		var got struct {
			V string `json:"v"`
		}
		err := c.Bind(r, &got)
		fmt.Fprintf(w, "%s %v", got.V, err)
	}
	// second reports whether its context stays live for 300 ms.
	second := func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			io.WriteString(w, "cancelled")
		case <-time.After(300 * time.Millisecond):
			io.WriteString(w, "live")
		}
	}
	dial := func(t *testing.T, first http.HandlerFunc, hold time.Duration) graceConn {
		h := graced(&levelLogger{}, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/second" {
				second(w, r)
				return
			}
			first(w, r)
		})
		return dialGrace(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/second" {
				w = heldWriter{w, hold}
			}
			h.ServeHTTP(w, r)
		}))
	}
	wantLive := func(t *testing.T, conn graceConn) {
		t.Helper()
		conn.send(t, "GET /second", "")
		wantText(t, conn.answer(t, time.Now().Add(5*time.Second)), 200, "live")
	}

	t.Run("a second later", func(t *testing.T) {
		conn := dial(t, readNone, 0)
		conn.send(t, "POST /first", "hello", "Content-Length: 5")
		wantText(t, conn.answer(t, time.Now().Add(5*time.Second)), 200, nineKB)
		conn.SetReadDeadline(time.Now().Add(time.Second))
		if _, err := conn.br.Peek(1); !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("the idle connection read error %v, want it open and quiet for 1 s", err)
		}
		wantLive(t, conn)
	})

	for _, tc := range []struct {
		name   string
		first  http.HandlerFunc
		body   string
		header []string
		want   string
	}{
		{"held, body read", readAll, "hello", []string{"Content-Length: 5"}, "hello <nil>"},
		{"held, body unread", readNone, "hello", []string{"Content-Length: 5"}, nineKB},
		{"held, body closed", closeBody, "hello", []string{"Content-Length: 5"}, "ok"},
		{"held, chunks bound", bind, "9\r\n{\"v\":\"x\"}\r\n0\r\n\r\n",
			[]string{"Content-Type: application/json", "Transfer-Encoding: chunked"}, "x <nil>"},
		// the read here ends with no io.EOF, and net/http clears the deadline
		{"held, 256 KiB unread", readNone, strings.Repeat("a", maxUnreadBody), []string{"Content-Length: 262144"}, nineKB},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := dial(t, tc.first, 600*time.Millisecond)
			conn.send(t, "POST /first", tc.body, tc.header...)
			wantText(t, conn.answer(t, time.Now().Add(5*time.Second)), 200, tc.want)
			wantLive(t, conn)
		})
	}
}

// net/http answers these itself, so LimitListener ends the wait for the body.
func TestLimitsN3Expectation(t *testing.T) {
	dial := func(t *testing.T, h http.HandlerFunc) graceConn {
		l := LimitListener(localListener(t), 1)
		srv := &http.Server{Handler: BodyGrace(h), ReadTimeout: 15 * time.Second}
		go srv.Serve(l)
		t.Cleanup(func() { srv.Close() })
		conn := dialTo(t, l)
		return graceConn{conn, bufio.NewReader(conn)}
	}

	for _, body := range []string{"Content-Length: 100", "Transfer-Encoding: chunked"} {
		t.Run(body, func(t *testing.T) {
			conn := dial(t, func(http.ResponseWriter, *http.Request) { t.Error("a handler ran") })
			start := time.Now()
			conn.send(t, "POST /", "", "Expect: other", body)
			wantText(t, conn.answer(t, start.Add(time.Second)), 417, "")
			conn.wantClosed(t)
		})
	}

	t.Run("a handler's own 417, still being written", func(t *testing.T) {
		conn := dial(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusExpectationFailed)
			io.WriteString(w, nineKB) // past net/http's buffers, so the answer starts
			select {
			case <-r.Context().Done():
				io.WriteString(w, "cancelled")
			case <-time.After(2 * unreadBodyWait):
				io.WriteString(w, "live")
			}
		})
		conn.send(t, "GET /", "")
		wantText(t, conn.answer(t, time.Now().Add(5*time.Second)), 417, nineKB+"live")
	})
}

// closeOn504 sets Connection: close on a 504, as the connector does.
type closeOn504 struct{ http.ResponseWriter }

func (this closeOn504) WriteHeader(code int) {
	if code == http.StatusGatewayTimeout {
		this.Header().Set("Connection", "close")
	}
	this.ResponseWriter.WriteHeader(code)
}

func TestLimitsN3AtTheCut(t *testing.T) {
	const budget = 200 * time.Millisecond
	log := &levelLogger{}
	closing := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(closeOn504{w}, r)
		})
	}
	for name, mws := range map[string][]Middleware{
		"an app route":  {TimeoutMW(budget)},
		"the connector": {closing, Buffered(budget, log)},
	} {
		t.Run(name, func(t *testing.T) {
			read := make(chan error, 1)
			conn := dialGrace(t, graced(log, func(_ http.ResponseWriter, r *http.Request) {
				_, err := io.ReadAll(r.Body)
				read <- err
			}, mws...))
			start := time.Now()
			conn.send(t, "POST /", "some", "Content-Length: 100")
			res := conn.answer(t, start.Add(time.Second))
			if took := time.Since(start); took < budget {
				t.Errorf("the 504 came after %v, before the cut", took)
			}
			if res.StatusCode != http.StatusGatewayTimeout {
				t.Errorf("status %d, want 504", res.StatusCode)
			}
			conn.wantClosed(t)
			select {
			case err := <-read:
				if err == nil {
					t.Error("the handler read a whole body, and none was sent")
				}
			case <-time.After(5 * time.Second):
				t.Error("the handler is still reading 5 s after the answer")
			}
		})
	}
}

func TestLimitsN5Recorder(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"an answer": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-Test", "yes")
			w.WriteHeader(http.StatusCreated)
			io.WriteString(w, "made ")
			io.WriteString(w, "it")
		},
		"an untyped answer": func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "<html></html>") },
		"a status": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-Test", "yes")
			w.WriteHeader(http.StatusAccepted)
		},
		"nothing": func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("X-Test", "yes") },
	} {
		t.Run(name, func(t *testing.T) {
			body := strings.NewReader("hello")
			got := serve(BodyGrace(h), httptest.NewRequest("POST", "/", body))
			want := serve(h, httptest.NewRequest("POST", "/", nil))
			gotBody, _ := io.ReadAll(got.Body)
			wantBody, _ := io.ReadAll(want.Body)
			if got.StatusCode != want.StatusCode || !reflect.DeepEqual(got.Header, want.Header) || !bytes.Equal(gotBody, wantBody) {
				t.Errorf("got %d %v %q; want %d %v %q",
					got.StatusCode, got.Header, gotBody, want.StatusCode, want.Header, wantBody)
			}
			if body.Len() != 5 {
				t.Errorf("%d bytes of the body are left, want all 5: the read had no deadline", body.Len())
			}
		})
	}
}

func TestLimitsN5Websocket(t *testing.T) {
	for name, header := range map[string][]string{
		"no body":         nil,
		"a declared body": {"Content-Length: 5"},
	} {
		t.Run(name, func(t *testing.T) {
			type message struct {
				text string
				err  error
			}
			read, returned := make(chan message, 1), make(chan struct{})
			c := Controller{Logger: &levelLogger{}}
			h := graced(&levelLogger{}, func(w http.ResponseWriter, r *http.Request) {
				socket, out, err := c.Upgrade(w, r)
				if err != nil {
					read <- message{err: err}
					return
				}
				go func() {
					defer socket.Close()
					defer close(out)
					text, err := c.ReadSocket(socket)
					read <- message{string(text), err}
				}()
			})
			// by hand, since a websocket client sends no Content-Length
			conn := dialGrace(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer close(returned)
				h.ServeHTTP(w, r)
			}))
			conn.send(t, "GET /", "", append(header,
				"Connection: Upgrade", "Upgrade: websocket",
				"Sec-WebSocket-Version: 13", "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==")...)
			conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			res, err := http.ReadResponse(conn.br, nil)
			if err != nil || res.StatusCode != http.StatusSwitchingProtocols {
				t.Fatalf("handshake: %v, error %v", res, err)
			}

			<-returned
			select {
			case got := <-read:
				t.Fatalf("the socket's read ended before a message came: %+v", got)
			case <-time.After(time.Second):
			}
			// a final text frame of 2 bytes, masked with zeros
			if _, err := conn.Write([]byte("\x81\x82\x00\x00\x00\x00hi")); err != nil {
				t.Fatal(err)
			}
			select {
			case got := <-read:
				if got != (message{text: "hi"}) {
					t.Errorf("read %+v, want hi", got)
				}
			case <-time.After(5 * time.Second):
				t.Error("the message was not read within 5 s")
			}
		})
	}
}
