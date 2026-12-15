package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/pagectx"
)

// logKeys lists a line's keys in order.
func logKeys(l logLine) []string {
	var keys []string
	for i := 0; i+1 < len(l.kv); i += 2 {
		keys = append(keys, l.kv[i].(string))
	}
	return keys
}

// oneLine returns the single line logged with msg, failing the test otherwise.
func oneLine(t *testing.T, log *levelLogger, msg string) logLine {
	t.Helper()
	found := log.find(msg)
	if len(found) != 1 {
		t.Fatalf("%d %q lines, want 1:\n%s", len(found), msg, log.text())
	}
	return found[0]
}

func wantKeys(t *testing.T, l logLine, want ...string) {
	t.Helper()
	if got := logKeys(l); !reflect.DeepEqual(got, want) {
		t.Errorf("%q keys = %v, want %v", l.msg, got, want)
	}
}

func wantValue(t *testing.T, l logLine, key string, want interface{}) {
	t.Helper()
	if got, _ := l.get(key); !reflect.DeepEqual(got, want) {
		t.Errorf("%q %s = %#v, want %#v", l.msg, key, got, want)
	}
}

// unencodable fails to encode, with an error whose text holds a marker.
type unencodable struct{}

func (unencodable) MarshalJSON() ([]byte, error) {
	return nil, errors.New("cannot encode MARKER-w22-enc")
}

func withLogPath(r *http.Request, path string) *http.Request {
	return r.WithContext(pagectx.WithLogPath(r.Context(), path))
}

func TestW22RequestLoggerLogPath(t *testing.T) {
	for _, logged := range []bool{true, false} {
		log := &levelLogger{}
		h := RequestLogger(log)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		r := httptest.NewRequest(http.MethodGet, "/invite/MARKER-w22-rl?q=MARKER-w22-rl", nil)
		r = r.WithContext(context.WithValue(r.Context(), RequestIDKey, "rid-1"))
		if logged {
			r = withLogPath(r, "/invite/{code}")
		}
		h.ServeHTTP(httptest.NewRecorder(), r)

		l := oneLine(t, log, "request")
		wantKeys(t, l, "method", "path", "status", "duration_ms", "request_id")
		wantValue(t, l, "method", http.MethodGet)
		wantValue(t, l, "status", 200)
		wantValue(t, l, "request_id", "rid-1")
		if logged {
			wantValue(t, l, "path", "/invite/{code}")
			if strings.Contains(log.text(), "MARKER") {
				t.Errorf("marker in log:\n%s", log.text())
			}
		} else {
			wantValue(t, l, "path", "/invite/MARKER-w22-rl")
		}
	}
}

// TestW22ControllerLinesLogPath also covers Upgrade, the fifth Controller line.
func TestW22ControllerLinesLogPath(t *testing.T) {
	for _, logged := range []bool{true, false} {
		log := &levelLogger{}
		c := Controller{Logger: log}
		req := func(body string) *http.Request {
			r := httptest.NewRequest(http.MethodPost, "/invite/MARKER-w22-cl?q=1", strings.NewReader(body))
			r = r.WithContext(context.WithValue(r.Context(), RequestIDKey, "rid-2"))
			if logged {
				r = withLogPath(r, "/invite/{code}")
			}
			return r
		}

		var v struct{ N int }
		bodyReq := req(`{"N":`)
		bodyErr := c.ParseBody(bodyReq, &v)
		encodeErr := json.NewEncoder(httptest.NewRecorder()).Encode(unencodable{})
		c.Respond(httptest.NewRecorder(), req(""), http.StatusOK, unencodable{})
		_, _, upgradeErr := c.Upgrade(httptest.NewRecorder(), req(""))
		plain := errors.New("plain failure")
		c.Problem(httptest.NewRecorder(), req(""), plain)

		parse := oneLine(t, log, "parsing payload")
		encode := oneLine(t, log, "encoding response")
		problem := oneLine(t, log, "unhandled error")
		upgrade := oneLine(t, log, "upgrading to socket")
		if logged {
			wantKeys(t, upgrade, "path", "err_type")
			wantValue(t, upgrade, "path", "/invite/{code}")
			wantValue(t, upgrade, "err_type", "websocket.HandshakeError")
			for _, l := range []logLine{parse, encode} {
				wantKeys(t, l, "path", "err_type")
				wantValue(t, l, "path", "/invite/{code}")
			}
			wantValue(t, parse, "err_type", "*errors.errorString")
			wantValue(t, encode, "err_type", "*json.MarshalerError")
			wantKeys(t, problem, "path", "err_type", "request_id")
			wantValue(t, problem, "path", "/invite/{code}")
			wantValue(t, problem, "err_type", "*errors.errorString")
			wantValue(t, problem, "request_id", "rid-2")
			if strings.Contains(log.text(), "MARKER") {
				t.Errorf("marker in log:\n%s", log.text())
			}
			continue
		}
		const uri = "/invite/MARKER-w22-cl?q=1"
		wantKeys(t, parse, "err", "body", "path")
		wantValue(t, parse, "err", bodyErr)
		wantValue(t, parse, "body", bodyReq.Body)
		wantValue(t, parse, "path", uri)
		wantKeys(t, encode, "err", "path")
		if got, _ := encode.get("err"); got == nil || got.(error).Error() != encodeErr.Error() {
			t.Errorf("encoding response err = %v, want %v", got, encodeErr)
		}
		wantValue(t, encode, "path", uri)
		wantKeys(t, upgrade, "error", "path")
		wantValue(t, upgrade, "error", upgradeErr)
		wantValue(t, upgrade, "path", uri)
		wantKeys(t, problem, "err", "path", "request_id")
		wantValue(t, problem, "err", plain)
		wantValue(t, problem, "path", uri)
		wantValue(t, problem, "request_id", "rid-2")
	}
}

func TestW22ParseLinesTypeOnly(t *testing.T) {
	type query struct {
		N int `schema:"n"`
	}

	t.Run("logged path", func(t *testing.T) {
		log := &levelLogger{}
		c := Controller{Logger: log}
		r := withLogPath(httptest.NewRequest(http.MethodGet, "/invite/a/b?n=MARKER-q", nil), "/invite/…")
		if err := c.ParseParams(r, &query{}); err == nil {
			t.Fatal("ParseParams: want an error")
		}
		r = withLogPath(httptest.NewRequest(http.MethodPost, "/invite/a/b", strings.NewReader(`{"n":"MARKER-b`)), "/invite/…")
		if err := c.ParseBody(r, &query{}); err == nil {
			t.Fatal("ParseBody: want an error")
		}

		for _, msg := range []string{"parsing query params", "parsing payload"} {
			l := oneLine(t, log, msg)
			wantKeys(t, l, "path", "err_type")
			wantValue(t, l, "path", "/invite/…")
		}
		if text := log.text(); strings.Contains(text, "MARKER") || strings.Contains(text, "/invite/a/b") {
			t.Errorf("marker or raw path in log:\n%s", text)
		}
	})

	t.Run("no logged path", func(t *testing.T) {
		log := &levelLogger{}
		c := Controller{Logger: log}
		pr := httptest.NewRequest(http.MethodGet, "/orders?n=MARKER-q", nil)
		perr := c.ParseParams(pr, &query{})
		br := httptest.NewRequest(http.MethodPost, "/orders?n=MARKER-q", strings.NewReader(`{"n":"MARKER-b`))
		berr := c.ParseBody(br, &query{})
		if perr == nil || berr == nil {
			t.Fatalf("want two errors, got %v and %v", perr, berr)
		}

		params := oneLine(t, log, "parsing query params")
		wantKeys(t, params, "err", "params", "path")
		wantValue(t, params, "err", perr)
		if got, _ := params.get("params"); !reflect.DeepEqual(got, pr.URL.Query()) {
			t.Errorf("params = %#v, want %#v", got, pr.URL.Query())
		}
		wantValue(t, params, "path", "/orders?n=MARKER-q")

		body := oneLine(t, log, "parsing payload")
		wantKeys(t, body, "err", "body", "path")
		wantValue(t, body, "err", berr)
		wantValue(t, body, "body", br.Body)
		wantValue(t, body, "path", "/orders?n=MARKER-q")
	})
}

func TestW22ProblemTypeOnly(t *testing.T) {
	log := &levelLogger{}
	c := Controller{Logger: log}
	r := withLogPath(httptest.NewRequest(http.MethodGet, "/invite/x", nil), "/invite/{code}")
	rec := httptest.NewRecorder()
	c.Problem(rec, r, errors.New("boom MARKER-w22-p"))

	l := oneLine(t, log, "unhandled error")
	wantKeys(t, l, "path", "err_type", "request_id")
	wantValue(t, l, "err_type", "*errors.errorString")
	if strings.Contains(log.text(), "MARKER") {
		t.Errorf("marker in log:\n%s", log.text())
	}

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	var body map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if _, ok := body["instance"]; ok {
		t.Errorf("body has instance: %s", rec.Body.String())
	}
	if body["detail"] != "internal server error" || strings.Contains(rec.Body.String(), "MARKER") {
		t.Errorf("body = %s, want the 500 problem", rec.Body.String())
	}
}

func TestW22RecoverLoggedPath(t *testing.T) {
	serve := func(logged bool, h http.HandlerFunc) (*httptest.ResponseRecorder, *levelLogger) {
		log := &levelLogger{}
		r := httptest.NewRequest(http.MethodGet, "/invite/MARKER-w22-rv", nil)
		r = r.WithContext(context.WithValue(r.Context(), RequestIDKey, "rid-3"))
		if logged {
			r = withLogPath(r, "/invite/{code}")
		}
		rec := httptest.NewRecorder()
		Recover(log)(TimeoutMW(time.Second)(h)).ServeHTTP(rec, r)
		return rec, log
	}
	instance := func(t *testing.T, rec *httptest.ResponseRecorder) (string, bool) {
		t.Helper()
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("status = %d, want 500", rec.Code)
		}
		var body map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("body: %v", err)
		}
		v, ok := body["instance"].(string)
		return v, ok
	}
	plainPanic := func(w http.ResponseWriter, r *http.Request) { panic("boom MARKER-w22-rv") }

	t.Run("plain value", func(t *testing.T) {
		rec, log := serve(true, plainPanic)
		if v, ok := instance(t, rec); ok {
			t.Errorf("instance = %q, want none", v)
		}
		l := oneLine(t, log, "panic recovered")
		wantKeys(t, l, "stack", "request_id")
		wantValue(t, l, "request_id", "rid-3")
		if s, _ := l.get("stack"); s == "" {
			t.Error("empty stack")
		}
		if strings.Contains(log.text(), "MARKER") {
			t.Errorf("marker in log:\n%s", log.text())
		}
	})

	t.Run("runtime error", func(t *testing.T) {
		rec, log := serve(true, func(w http.ResponseWriter, r *http.Request) {
			var s []string
			_ = s[len(r.URL.Path)]
		})
		instance(t, rec)
		l := oneLine(t, log, "panic recovered")
		wantKeys(t, l, "panic", "stack", "request_id")
		if p, _ := l.get("panic"); p == nil {
			t.Error("panic value missing")
		} else if _, ok := p.(interface{ RuntimeError() }); !ok {
			t.Errorf("panic = %#v, want a runtime.Error", p)
		}
	})

	t.Run("no logged path", func(t *testing.T) {
		rec, log := serve(false, plainPanic)
		if v, _ := instance(t, rec); v != "/invite/MARKER-w22-rv" {
			t.Errorf("instance = %q, want the request path", v)
		}
		l := oneLine(t, log, "panic recovered")
		wantKeys(t, l, "panic", "stack", "request_id")
		wantValue(t, l, "panic", "boom MARKER-w22-rv")
		wantValue(t, l, "request_id", "rid-3")
	})
}
