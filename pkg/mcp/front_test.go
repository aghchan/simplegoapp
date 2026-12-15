package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/mcp/internal/wire"
)

const capBytes = 262144

func readers(c *connector) (int, map[string]int) {
	_, _, n, by := c.inner.limits.snapshot()
	return n, by
}

func readersHeld(c *connector, subject string) int {
	_, by := readers(c)
	return by[subject]
}

func drained(t *testing.T, c *connector) {
	t.Helper()
	eventually(t, "reader places to drain", func() bool {
		n, by := readers(c)
		return n == 0 && len(by) == 0
	})
}

// checkProblem fails unless the answer is a problem with status, code and
// detail.
func checkProblem(t *testing.T, status int, header http.Header, body []byte, wantStatus int, code, detail string) {
	t.Helper()
	var p struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if status != wantStatus || header.Get("Content-Type") != "application/problem+json" ||
		json.Unmarshal(body, &p) != nil || p.Code != code || p.Detail != detail {
		t.Fatalf("got %d %s %.200s, want %d %s %q", status, header.Get("Content-Type"), body, wantStatus, code, detail)
	}
}

// slowPost starts a POST to srv as subject (no token when empty) whose
// chunked body is written through the returned pipe. The response, its body
// already read, or nil when the request fails, arrives on the channel.
func (this *connector) slowPost(t *testing.T, srv *httptest.Server, subject string) (*io.PipeWriter, <-chan *http.Response) {
	t.Helper()
	pr, pw := io.Pipe()
	t.Cleanup(func() { _ = pw.Close() })
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/mcp", pr)
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if subject != "" {
		req.Header.Set("Authorization", "Bearer "+this.token(subject))
	}
	out := make(chan *http.Response, 1)
	go func() {
		resp, err := srv.Client().Do(req)
		if err != nil {
			out <- nil
			return
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(body))
		out <- resp
	}()
	return pw, out
}

// finish writes body and closes w, off the test goroutine so a body nobody
// reads cannot hang the test.
func finish(w *io.PipeWriter, body string) {
	go func() {
		_, _ = io.WriteString(w, body)
		_ = w.Close()
	}()
}

func await(t *testing.T, ch <-chan *http.Response) *http.Response {
	t.Helper()
	select {
	case resp := <-ch:
		return resp
	case <-time.After(5 * time.Second):
		t.Fatal("no response")
		return nil
	}
}

func awaitProblem(t *testing.T, ch <-chan *http.Response, status int, code, detail string) *http.Response {
	t.Helper()
	resp := await(t, ch)
	if resp == nil {
		t.Fatal("request failed")
	}
	body, _ := io.ReadAll(resp.Body)
	checkProblem(t, resp.StatusCode, resp.Header, body, status, code, detail)
	return resp
}

func awaitStatus(t *testing.T, ch <-chan *http.Response, status int) {
	t.Helper()
	resp := await(t, ch)
	if resp == nil {
		t.Fatal("request failed")
	}
	if resp.StatusCode != status {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want %d: %.200s", resp.StatusCode, status, body)
	}
}

func TestM8BodySize(t *testing.T) {
	c := newConnector(t, echoTool())
	call := func(text string) string {
		return wire.ToolCall("echo", `{"text":"`+text+`","nested":{"flag":true}}`)
	}
	pad := strings.Repeat("a", capBytes-len(call("")))
	atCap, overCap := call(pad), call(pad+"a")
	if len(atCap) != capBytes || len(overCap) != capBytes+1 {
		t.Fatalf("bodies are %d and %d bytes", len(atCap), len(overCap))
	}

	for _, chunked := range []bool{false, true} {
		name := "content-length"
		if chunked {
			name = "chunked"
		}
		t.Run(name, func(t *testing.T) {
			send := func(body string) (*httptest.ResponseRecorder, *strings.Reader) {
				req := mcpRequest(c.token("user-1"), body)
				src := strings.NewReader(body)
				req.Body = io.NopCloser(src)
				if chunked {
					req.ContentLength = -1
				}
				w := httptest.NewRecorder()
				c.h.ServeHTTP(w, req)
				return w, src
			}

			w, _ := send(atCap)
			r := decodeCall(t, w)
			var out echoOut
			if r.IsError || json.Unmarshal(r.Structured, &out) != nil || out.Text != pad {
				t.Fatalf("at cap: isError %v, text %d bytes", r.IsError, len(out.Text))
			}

			w, src := send(overCap)
			checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 413, "payload_too_large", "request body too large")
			if !chunked && src.Len() != len(overCap) {
				t.Fatalf("declared over cap, yet %d bytes were read", len(overCap)-src.Len())
			}
			if n, by := readers(c); n != 0 || len(by) != 0 {
				t.Fatalf("readers = %d %v", n, by)
			}
		})
	}
}

func TestM10NoIdentity(t *testing.T) {
	c := newConnector(t, echoTool())
	req := mcpRequest("", rpc("ping", ""))
	req = req.WithContext(context.WithValue(req.Context(), pkghttp.RequestIDKey, "req-1"))
	w := httptest.NewRecorder()
	c.inner.ServeHTTP(w, req)

	checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 500, "internal", "internal server error")
	lines := c.log.find("mcp: request with no signed-in caller")
	if len(lines) != 1 || len(c.log.lines()) != 1 || lines[0].level != "error" || lines[0].kv["request_id"] != "req-1" {
		t.Fatalf("log:\n%s", c.log.text())
	}
	if n, by := readers(c); n != 0 || len(by) != 0 {
		t.Fatalf("readers = %d %v", n, by)
	}
}

func TestM16ReaderPlaces(t *testing.T) {
	t.Run("per subject", func(t *testing.T) {
		c := newConnector(t, echoTool())
		srv := httptest.NewServer(c.h)
		t.Cleanup(srv.Close)

		var held []*io.PipeWriter
		for i := 0; i < 8; i++ {
			w, _ := c.slowPost(t, srv, "A")
			held = append(held, w)
		}
		eventually(t, "A to hold 8 places", func() bool { return readersHeld(c, "A") == 8 })

		_, ninth := c.slowPost(t, srv, "A")
		resp := awaitProblem(t, ninth, 503, "unavailable", "connector busy")
		if got := resp.Header.Get("Retry-After"); got != "1" {
			t.Fatalf("Retry-After = %q", got)
		}
		if n := readersHeld(c, "A"); n != 8 {
			t.Fatalf("A holds %d places after its 9th", n)
		}

		w, b := c.slowPost(t, srv, "B")
		finish(w, rpc("ping", ""))
		awaitStatus(t, b, 200)

		for _, w := range held {
			_ = w.Close()
		}
		drained(t, c)
	})

	t.Run("per instance", func(t *testing.T) {
		c := newConnector(t, echoTool())
		srv := httptest.NewServer(c.h)
		t.Cleanup(srv.Close)

		type slow struct {
			w    *io.PipeWriter
			resp <-chan *http.Response
		}
		var held []slow
		for _, s := range []string{"s1", "s2", "s3", "s4", "s5"} {
			for i := 0; i < 8; i++ {
				w, resp := c.slowPost(t, srv, s)
				held = append(held, slow{w, resp})
			}
		}
		eventually(t, "40 places held", func() bool { n, _ := readers(c); return n == 40 })

		_, refused := c.slowPost(t, srv, "s6")
		if got := awaitProblem(t, refused, 503, "unavailable", "connector busy").Header.Get("Retry-After"); got != "1" {
			t.Fatalf("Retry-After = %q", got)
		}

		finish(held[0].w, rpc("ping", ""))
		awaitStatus(t, held[0].resp, 200)
		eventually(t, "39 places held", func() bool { n, _ := readers(c); return n == 39 })

		w, next := c.slowPost(t, srv, "s6")
		eventually(t, "s6 to hold a place", func() bool { return readersHeld(c, "s6") == 1 })
		finish(w, rpc("ping", ""))
		awaitStatus(t, next, 200)

		for _, s := range held {
			_ = s.w.Close()
		}
		drained(t, c)
	})

	t.Run("freed however the read ends", func(t *testing.T) {
		c := newConnector(t, echoTool())
		srv := httptest.NewServer(c.h)
		t.Cleanup(srv.Close)

		t.Run("over the cap", func(t *testing.T) {
			w, resp := c.slowPost(t, srv, "A")
			eventually(t, "A to hold a place", func() bool { return readersHeld(c, "A") == 1 })
			finish(w, strings.Repeat("a", capBytes+1))
			awaitProblem(t, resp, 413, "payload_too_large", "request body too large")
			drained(t, c)
		})

		t.Run("client disconnects", func(t *testing.T) {
			w, resp := c.slowPost(t, srv, "A")
			eventually(t, "A to hold a place", func() bool { return readersHeld(c, "A") == 1 })
			if _, err := io.WriteString(w, `{"jsonrpc":"2.0",`); err != nil {
				t.Fatal(err)
			}
			_ = w.CloseWithError(errors.New("client gone"))
			if r := await(t, resp); r != nil {
				t.Fatalf("disconnected request got %d", r.StatusCode)
			}
			drained(t, c)
		})

		t.Run("read timeout", func(t *testing.T) {
			timed := httptest.NewUnstartedServer(c.h)
			timed.Config.ReadTimeout = 100 * time.Millisecond
			timed.Start()
			t.Cleanup(timed.Close)

			// net/http cancels the request's context when the read fails, and
			// Buffered answers a done context with its 504.
			_, resp := c.slowPost(t, timed, "A")
			awaitProblem(t, resp, 504, "timeout", "request timed out")
			drained(t, c)
		})

		t.Run("not json-rpc", func(t *testing.T) {
			w, resp := c.slowPost(t, srv, "A")
			eventually(t, "A to hold a place", func() bool { return readersHeld(c, "A") == 1 })
			finish(w, "not json-rpc")
			awaitStatus(t, resp, 400)
			drained(t, c)
		})

		for _, tc := range []struct{ name, body string }{
			{"initialize", rpc("initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}`)},
			{"ping", rpc("ping", "")},
			{"tools_list", rpc("tools/list", "")},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w, resp := c.slowPost(t, srv, "A")
				eventually(t, "A to hold a place", func() bool { return readersHeld(c, "A") == 1 })
				finish(w, tc.body)
				awaitStatus(t, resp, 200)
				drained(t, c)
			})
		}
	})

	t.Run("held past the cut", func(t *testing.T) {
		c := newConnector(t, echoTool())
		if w := c.post("A", rpc("ping", "")); w.Code != 200 {
			t.Fatalf("priming the key set: %d", w.Code)
		}
		withCallDeadline(t, 100*time.Millisecond)
		var fired atomic.Int32
		tag := newRun(t, func(*http.Request) { fired.Add(1) })
		pr, pw := io.Pipe()
		t.Cleanup(func() { _ = pw.Close() })
		req := tag(mcpRequest(c.token("A"), ""))
		req.Body = pr
		req.ContentLength = -1

		w := httptest.NewRecorder()
		c.h.ServeHTTP(w, req)
		checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 504, "timeout", "request timed out")
		time.Sleep(50 * time.Millisecond)
		if n := readersHeld(c, "A"); n != 1 {
			t.Fatalf("A holds %d places while its body is read", n)
		}

		echoRuns.Store(0)
		finish(pw, toolCall("echo", `{"text":"hi","nested":{"flag":true}}`))
		drained(t, c)
		if fired.Load() != 0 || echoRuns.Load() != 0 {
			t.Fatalf("the body reached the SDK: afterSDK %d, echo %d", fired.Load(), echoRuns.Load())
		}
	})

	t.Run("no identity takes no place", func(t *testing.T) {
		c := newConnector(t, echoTool())
		srv := httptest.NewServer(c.inner)
		t.Cleanup(srv.Close)

		_, resp := c.slowPost(t, srv, "")
		awaitProblem(t, resp, 500, "internal", "internal server error")
		if n, by := readers(c); n != 0 || len(by) != 0 {
			t.Fatalf("readers = %d %v", n, by)
		}
		if lines := c.log.find("mcp: request with no signed-in caller"); len(lines) != 1 {
			t.Fatalf("log:\n%s", c.log.text())
		}
	})
}

// TestM16SlowBodyCutOnRealListener: on a real server, a body still pending at
// the cut gets its 504 at the cut, not when the body ends, and the answer
// closes the connection.
func TestM16SlowBodyCutOnRealListener(t *testing.T) {
	c := newConnector(t, echoTool())
	if w := c.post("A", rpc("ping", "")); w.Code != 200 {
		t.Fatalf("priming the key set: %d", w.Code)
	}
	srv := httptest.NewServer(c.h)
	t.Cleanup(srv.Close)
	withCallDeadline(t, 100*time.Millisecond)
	echoRuns.Store(0)

	body := toolCall("echo", `{"text":"hi","nested":{"flag":true}}`)
	start := time.Now()
	w, resp := c.slowPost(t, srv, "A")
	if _, err := io.WriteString(w, body[:10]); err != nil {
		t.Fatal(err)
	}
	r := awaitProblem(t, resp, 504, "timeout", "request timed out")
	if got := time.Since(start); got > time.Second {
		t.Fatalf("504 after %v, with the body still pending", got)
	}
	if !r.Close {
		t.Fatalf("the 504 does not close the connection: %v", r.Header)
	}
	eventually(t, "the place to be freed", func() bool { n, by := readers(c); return n == 0 && len(by) == 0 })
	t.Logf("place freed %v after the request started, body still pending", time.Since(start))

	// Hold the body for 3 s in all, then send the rest of it.
	time.Sleep(time.Until(start.Add(3 * time.Second)))
	_, _ = io.WriteString(w, body[10:])
	_ = w.Close()
	time.Sleep(50 * time.Millisecond)
	if n := echoRuns.Load(); n != 0 || len(c.log.find("tool call")) != 0 {
		t.Fatalf("the body reached the SDK: echo %d, log\n%s", n, c.log.text())
	}
	drained(t, c)
}

type failingBody struct{}

func (failingBody) Read([]byte) (int, error) { return 0, errors.New("read failed") }

// TestBodyReadFails: a body read that fails with the context live, and not for
// the size limit, is answered 400 request body could not be read.
func TestBodyReadFails(t *testing.T) {
	c := newConnector(t, echoTool())
	req := mcpRequest(c.token("A"), "")
	req.Body = io.NopCloser(failingBody{})
	req.ContentLength = -1
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, req)
	checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 400, "invalid", "request body could not be read")
	if got := w.Header().Get("Connection"); got != "close" {
		t.Fatalf("Connection = %q", got)
	}
	eventually(t, "the place to be freed", func() bool { return readersHeld(c, "A") == 0 })
}
