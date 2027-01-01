package http

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// sized puts h behind the layers a request meets before the auth slot.
func sized(log *levelLogger, h http.HandlerFunc) http.Handler {
	return Chain(h, RequestID, Buffered(10*time.Second, nil), LimitSizes(100, 1000, log))
}

// bodyRequest posts body, with its length declared or in chunks.
func bodyRequest(target, body string, chunked bool) *http.Request {
	var reader io.Reader = strings.NewReader(body)
	if chunked {
		reader = io.MultiReader(reader) // hides the length from NewRequest
	}
	return httptest.NewRequest(http.MethodPost, target, reader)
}

func serve(h http.Handler, r *http.Request) *http.Response {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func wantTooLarge(t *testing.T, res *http.Response) {
	t.Helper()
	wantRefusal(t, res, 413, "payload_too_large", "request body too large", "")
}

// wantOversize checks the 500 and that its one line is all that was logged.
func wantOversize(t *testing.T, res *http.Response, log *levelLogger, limit int) {
	t.Helper()
	wantRefusal(t, res, 500, "internal", "internal server error", "")
	for _, name := range []string{"Set-Cookie", "X-Test"} {
		if values := res.Header.Values(name); len(values) != 0 {
			t.Errorf("the handler's %s %q is on the 500", name, values)
		}
	}
	line := oneLine(t, log, "response too large")
	wantKeys(t, line, "request_id", "limit")
	wantValue(t, line, "request_id", "rid-1")
	wantValue(t, line, "limit", limit)
	if line.level != "error" || len(log.lines()) != 1 {
		t.Errorf("want one Error line and no other:\n%s", log.text())
	}
}

func TestLimitsB1Body(t *testing.T) {
	const target = "/invite/MARKER-b1?q=MARKER-b1"
	type item struct {
		V string `json:"v"`
	}
	handlers := map[string]func(c Controller, w http.ResponseWriter, r *http.Request) error{
		"Bind": func(c Controller, _ http.ResponseWriter, r *http.Request) error {
			return c.Bind(r, &item{})
		},
		"ParseBody": func(c Controller, _ http.ResponseWriter, r *http.Request) error {
			return c.ParseBody(r, &item{})
		},
		"ReadAll": func(_ Controller, _ http.ResponseWriter, r *http.Request) error {
			if _, err := io.ReadAll(r.Body); err != nil {
				return fmt.Errorf("reading the body: %w", err)
			}
			return nil
		},
	}
	// the last byte is the value's own: a decoder stops where the value ends
	ofLength := func(n int) string {
		return `{"v":"` + strings.Repeat("M", n-8) + `"}`
	}

	for name, read := range handlers {
		for _, length := range []int{100, 101} {
			for _, chunked := range []bool{false, true} {
				for _, logged := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s %d chunked %v logged path %v", name, length, chunked, logged), func(t *testing.T) {
						log := &levelLogger{}
						c := Controller{Logger: log}
						h := sized(log, func(w http.ResponseWriter, r *http.Request) {
							if err := read(c, w, r); err != nil {
								c.Problem(w, r, err)
							}
						})
						r := bodyRequest(target, ofLength(length), chunked)
						if logged {
							r = withLogPath(r, "/invite/{code}")
						}

						res := serve(h, r)
						if length > 100 {
							wantTooLarge(t, res)
						} else if res.StatusCode != http.StatusOK {
							t.Errorf("status %d, want 200", res.StatusCode)
						}
						if len(log.lines()) != 0 {
							t.Errorf("want no log line:\n%s", log.text())
						}
					})
				}
			}
		}
	}

	t.Run("the decoded value", func(t *testing.T) {
		log := &levelLogger{}
		var got item
		serve(sized(log, func(_ http.ResponseWriter, r *http.Request) {
			if err := (Controller{Logger: log}).Bind(r, &got); err != nil {
				t.Error(err)
			}
		}), bodyRequest("/", ofLength(100), true))
		if got.V != strings.Repeat("M", 92) {
			t.Errorf("decoded %q", got.V)
		}
	})

	t.Run("numbers for structs", func(t *testing.T) {
		log := &levelLogger{}
		c := Controller{Logger: log}
		h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var items []item
			if err := c.Bind(r, &items); err != nil {
				c.Problem(w, r, err)
			}
		}), Buffered(10*time.Second, nil), LimitSizes(16384, 1000, log))
		body := "[" + strings.Repeat("0,", 8190) + "0 ]"
		if len(body) != 16384 {
			t.Fatalf("the body is %d bytes", len(body))
		}
		wantRefusal(t, serve(h, bodyRequest("/", body, false)), 400, "invalid", "malformed request body", "")
		if len(log.lines()) != 0 {
			t.Errorf("want no log line:\n%s", log.text())
		}
	})
}

func TestLimitsB4NotRun(t *testing.T) {
	ran := false
	h := sized(&levelLogger{}, func(http.ResponseWriter, *http.Request) { ran = true })
	wantTooLarge(t, serve(h, bodyRequest("/", strings.Repeat("a", 101), false)))
	if ran {
		t.Error("the handler ran")
	}
}

func TestLimitsB2Answer(t *testing.T) {
	writes := func(sizes ...int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "secret"})
			w.Header().Set("X-Test", "yes")
			w.WriteHeader(http.StatusCreated)
			for _, n := range sizes {
				w.Write(bytes.Repeat([]byte("a"), n))
			}
		}
	}
	// JSON adds two quotes and a newline
	respond := func(log *levelLogger, size int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Test", "yes")
			(Controller{Logger: log}).Respond(w, r, http.StatusCreated, strings.Repeat("a", size-3))
		}
	}
	get := func(h http.Handler) *http.Response {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("X-Request-Id", "rid-1")
		return serve(h, r)
	}

	log := &levelLogger{}
	for name, h := range map[string]http.HandlerFunc{
		"one write":  writes(1000),
		"two writes": writes(600, 400),
		"Respond":    respond(log, 1000),
	} {
		t.Run(name+" at the limit", func(t *testing.T) {
			res := get(sized(log, h))
			body, _ := io.ReadAll(res.Body)
			if res.StatusCode != http.StatusCreated || len(body) != 1000 || res.Header.Get("X-Test") != "yes" {
				t.Errorf("status %d, %d bytes, headers %v; want the handler's 201 and 1000", res.StatusCode, len(body), res.Header)
			}
			if name != "Respond" && len(res.Cookies()) != 1 {
				t.Errorf("cookies %v, want the handler's", res.Cookies())
			}
			if len(log.lines()) != 0 {
				t.Errorf("want no log line:\n%s", log.text())
			}
		})
	}

	for name, handler := range map[string]func(log *levelLogger) http.HandlerFunc{
		"one write":               func(*levelLogger) http.HandlerFunc { return writes(1001) },
		"two writes":              func(*levelLogger) http.HandlerFunc { return writes(600, 600) },
		"a small write after one": func(*levelLogger) http.HandlerFunc { return writes(600, 600, 1) },
		"Respond":                 func(log *levelLogger) http.HandlerFunc { return respond(log, 1001) },
	} {
		t.Run(name+" over the limit", func(t *testing.T) {
			log := &levelLogger{}
			wantOversize(t, get(sized(log, handler(log))), log, 1000)
		})
	}

	t.Run("a limit below the problem's own size", func(t *testing.T) {
		log := &levelLogger{}
		h := Chain(writes(11), RequestID, Buffered(10*time.Second, nil), LimitSizes(100, 10, log))
		wantOversize(t, get(h), log, 10)
	})
}

// An Upgrade header alone, which any client can send, lifts TimeoutMW's
// buffer but neither size limit.
func TestLimitsB5Upgrade(t *testing.T) {
	log := &levelLogger{}
	c := Controller{Logger: log}
	ran := false
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ran = true
		body, err := io.ReadAll(r.Body)
		if err != nil {
			c.Problem(w, r, err)
			return
		}
		w.Header().Set("X-Test", "yes")
		w.WriteHeader(http.StatusCreated)
		w.Write(bytes.Repeat(body, 10))
		if len(body) == 100 && r.URL.Path == "/over" {
			w.Write([]byte("a"))
		}
	}), RequestID, TimeoutMW(10*time.Second), LimitSizes(100, 1000, log))
	send := func(target string, size int, chunked bool) *http.Response {
		r := bodyRequest(target, strings.Repeat("a", size), chunked)
		r.Header.Set("Upgrade", "websocket")
		r.Header.Set("X-Request-Id", "rid-1")
		return serve(h, r)
	}

	wantTooLarge(t, send("/", 101, false))
	if ran {
		t.Error("the handler ran for a declared length over the limit")
	}
	wantTooLarge(t, send("/", 101, true))

	res := send("/", 100, true)
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusCreated || len(body) != 1000 || res.Header.Get("X-Test") != "yes" {
		t.Errorf("status %d, %d bytes, headers %v; want the handler's 201 and 1000", res.StatusCode, len(body), res.Header)
	}
	if len(log.lines()) != 0 {
		t.Errorf("want no log line:\n%s", log.text())
	}

	wantOversize(t, send("/over", 100, false), log, 1000)
}

// A second answer changes nothing, as on a connection net/http writes to itself.
func TestLimitsB5AnswerTwice(t *testing.T) {
	c := Controller{Logger: &levelLogger{}}
	for _, tc := range []struct {
		name string
		h    http.HandlerFunc
	}{
		{"a failed upgrade, then Problem", func(w http.ResponseWriter, r *http.Request) {
			if _, _, err := c.Upgrade(w, r); err != nil {
				c.Problem(w, r, err)
			}
		}},
		{"a write, then a status", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-Test", "first")
			io.WriteString(w, "a")
			w.Header().Set("X-Test", "second")
			w.WriteHeader(http.StatusTeapot)
		}},
		{"an informational status first", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusEarlyHints)
			w.Header().Set("X-Test", "first")
			w.WriteHeader(http.StatusCreated)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			send := func(mws ...Middleware) (int, string, string, string) {
				srv := httptest.NewServer(Chain(tc.h, mws...))
				defer srv.Close()
				req, err := http.NewRequest("GET", srv.URL, nil)
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Upgrade", "websocket")
				res, err := srv.Client().Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer res.Body.Close()
				body, _ := io.ReadAll(res.Body)
				return res.StatusCode, res.Header.Get("Content-Type"), res.Header.Get("X-Test"), string(body)
			}
			cut := TimeoutMW(10 * time.Second)
			status, kind, header, body := send(cut, LimitSizes(100, 1000, &levelLogger{}))
			wantStatus, wantKind, wantHeader, wantBody := send(cut)
			if status != wantStatus || kind != wantKind || header != wantHeader || body != wantBody {
				t.Errorf("%d, %q, X-Test %q, %q; without LimitSizes %d, %q, X-Test %q, %q",
					status, kind, header, body, wantStatus, wantKind, wantHeader, wantBody)
			}
		})
	}
}

// socket is one websocket to a handler that reads until a read fails.
type socket struct {
	client *websocket.Conn
	read   chan int      // the length of each message ReadSocket returned
	failed chan error    // the error that ended the loop
	done   chan struct{} // closed once every layer has returned
	status int           // what the layers wrote themselves; read it after done
}

func openSocket(t *testing.T, log *levelLogger, readLimit int64, mws ...Middleware) *socket {
	t.Helper()
	s := &socket{read: make(chan int, 10), failed: make(chan error, 1), done: make(chan struct{})}
	c := Controller{Logger: log}
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, out, err := c.Upgrade(w, r)
		if err != nil {
			s.failed <- err
			return
		}
		defer conn.Close()
		defer close(out)
		if readLimit > 0 {
			conn.SetReadLimit(readLimit)
		}
		for {
			message, err := c.ReadSocket(conn)
			if err != nil {
				s.failed <- err
				return
			}
			s.read <- len(message)
		}
	}), mws...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(s.done)
		sw := &statusWriter{ResponseWriter: w}
		h.ServeHTTP(sw, r)
		s.status = sw.status
	}))
	t.Cleanup(srv.Close)

	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	client.SetReadDeadline(time.Now().Add(5 * time.Second))
	s.client = client
	return s
}

func (this *socket) send(t *testing.T, size int) {
	t.Helper()
	if err := this.client.WriteMessage(websocket.TextMessage, bytes.Repeat([]byte("a"), size)); err != nil {
		t.Fatal(err)
	}
}

func (this *socket) wantRead(t *testing.T, size int) {
	t.Helper()
	this.send(t, size)
	select {
	case got := <-this.read:
		if got != size {
			t.Errorf("read %d bytes, want %d", got, size)
		}
	case err := <-this.failed:
		t.Fatalf("a message of %d bytes: %v", size, err)
	case <-time.After(5 * time.Second):
		t.Fatalf("a message of %d bytes was not read within 5 s", size)
	}
}

func TestLimitsB3Message(t *testing.T) {
	limits := func(log *levelLogger) []Middleware {
		return []Middleware{TimeoutMW(10 * time.Second), LimitSizes(100, 1000, log)}
	}

	t.Run("the body limit", func(t *testing.T) {
		log := &levelLogger{}
		s := openSocket(t, log, 0, limits(log)...)
		s.wantRead(t, 100)
		s.send(t, 101)
		if _, _, err := s.client.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseMessageTooBig) {
			t.Errorf("the client reads %v, want close code 1009", err)
		}
		select {
		case <-s.done:
		case <-time.After(5 * time.Second):
			t.Fatal("the handler had not returned after 5 s")
		}
		if err := <-s.failed; !errors.Is(err, websocket.ErrReadLimit) {
			t.Errorf("ReadSocket returned %v, want ErrReadLimit", err)
		}
		if want := []logLine{{level: "warn", msg: "socket message too large"}}; !reflect.DeepEqual(log.lines(), want) {
			t.Errorf("want one Warn line with no keys and no other:\n%s", log.text())
		}
		if s.status != 0 {
			t.Errorf("status %d was written to a connection already handed over", s.status)
		}
	})
	t.Run("a handler's own limit", func(t *testing.T) {
		log := &levelLogger{}
		openSocket(t, log, 200, limits(log)...).wantRead(t, 150)
	})
	t.Run("no limit in the context", func(t *testing.T) {
		openSocket(t, &levelLogger{}, 0).wantRead(t, 100000)
	})
}

func TestLimitsA12Writer(t *testing.T) {
	conns := make(chan *websocket.Conn, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		conns <- conn
	}))
	t.Cleanup(srv.Close)
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	conn := <-conns
	defer conn.Close()
	client.Close()
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("the server did not see the client go")
	}

	out := make(chan []byte, 1)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		writeSocket(conn, out)
	}()

	deadline := time.After(time.Second)
	for i := range 1000 {
		select {
		case out <- []byte("message"):
		case <-deadline:
			t.Fatalf("send %d still waits after 1 s", i+1)
		}
	}
	close(out)
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Error("the writer had not ended 1 s after out was closed")
	}
}

// A read deadline is the handler's own, so the read that meets it is the
// socket's stated end: any client reaches it by waiting.
func TestReadSocketAtItsDeadline(t *testing.T) {
	log := &levelLogger{}
	c := Controller{Logger: log}
	read := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, out, err := c.Upgrade(w, r)
		if err != nil {
			read <- err
			return
		}
		defer conn.Close()
		defer close(out)
		conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		_, err = c.ReadSocket(conn)
		read <- err
	}))
	t.Cleanup(srv.Close)
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	client.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, _, err := client.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseGoingAway) {
		t.Errorf("the client read %v, want a close with code 1001", err)
	}
	var timeout net.Error
	if err := <-read; !errors.As(err, &timeout) || !timeout.Timeout() {
		t.Errorf("ReadSocket returned %v, want the deadline's timeout", err)
	}
	if lines := log.lines(); len(lines) != 0 {
		t.Errorf("logged %+v, want nothing", lines)
	}
}
