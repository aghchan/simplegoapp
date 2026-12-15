package http

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/http/apierror"
	"github.com/aghchan/simplegoapp/pkg/logger"
)

type runKey struct{}

// runs maps a run id (uint64) to a chan struct{} of capacity 1.
var runs sync.Map

var runSeq atomic.Uint64

func TestMain(m *testing.M) {
	afterBuffered = func(r *http.Request) {
		id, ok := r.Context().Value(runKey{}).(uint64)
		if !ok {
			return
		}
		if c, ok := runs.Load(id); ok {
			select {
			case c.(chan struct{}) <- struct{}{}:
			default:
			}
		}
	}
	os.Exit(m.Run())
}

// newRun returns a tag that marks a request as part of this run, and a channel
// that receives once afterBuffered has fired for a tagged request.
func newRun(t *testing.T) (tag func(*http.Request) *http.Request, fired <-chan struct{}) {
	id := runSeq.Add(1)
	c := make(chan struct{}, 1)
	runs.Store(id, c)
	t.Cleanup(func() { runs.Delete(id) })
	return func(r *http.Request) *http.Request {
		return r.WithContext(context.WithValue(r.Context(), runKey{}, id))
	}, c
}

type logLine struct {
	level string
	msg   string
	kv    []interface{}
}

type levelLogger struct {
	mu    sync.Mutex
	items []logLine
}

func (this *levelLogger) add(level, msg string, kv []interface{}) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.items = append(this.items, logLine{level, msg, append([]interface{}(nil), kv...)})
}

func (this *levelLogger) Info(msg string, kv ...interface{})  { this.add("info", msg, kv) }
func (this *levelLogger) Warn(msg string, kv ...interface{})  { this.add("warn", msg, kv) }
func (this *levelLogger) Error(msg string, kv ...interface{}) { this.add("error", msg, kv) }
func (this *levelLogger) Fatal(msg string, kv ...interface{}) { this.add("fatal", msg, kv) }

func (this *levelLogger) lines() []logLine {
	this.mu.Lock()
	defer this.mu.Unlock()
	return append([]logLine(nil), this.items...)
}

func (this *levelLogger) find(msg string) []logLine {
	var out []logLine
	for _, l := range this.lines() {
		if l.msg == msg {
			out = append(out, l)
		}
	}
	return out
}

func (this *levelLogger) text() string {
	var b strings.Builder
	for _, l := range this.lines() {
		fmt.Fprintf(&b, "%s %s %#v\n", l.level, l.msg, l.kv)
	}
	return b.String()
}

func (this logLine) get(key string) (interface{}, bool) {
	for i := 0; i+1 < len(this.kv); i += 2 {
		if this.kv[i] == key {
			return this.kv[i+1], true
		}
	}
	return nil, false
}

func TestT1LatePanicDropped(t *testing.T) {
	t.Parallel()
	tag, fired := newRun(t)
	log := &levelLogger{}
	h := Recover(log)(TimeoutMW(100 * time.Millisecond)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		panic("T1-MARKER")
	})))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, tag(httptest.NewRequest(http.MethodGet, "/x", nil)))

	want := httptest.NewRecorder()
	apierror.Write(want, httptest.NewRequest(http.MethodGet, "/x", nil), apierror.Timeout())
	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want 504", rec.Code)
	}
	if rec.Body.String() != want.Body.String() {
		t.Fatalf("body = %q, want %q", rec.Body.String(), want.Body.String())
	}

	select {
	case <-fired:
	case <-time.After(2 * time.Second):
		t.Fatal("handler goroutine did not finish within 2s")
	}
	if n := len(log.lines()); n != 0 {
		t.Fatalf("log lines = %d, want 0:\n%s", n, log.text())
	}
}

func TestT3TimeoutMWRaisesBeforeCut(t *testing.T) {
	t.Run("panic reaches Recover", func(t *testing.T) {
		log := &levelLogger{}
		h := Recover(log)(TimeoutMW(time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			panic("T3-MARKER")
		})))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

		got := log.find("panic recovered")
		if len(got) != 1 || len(log.lines()) != 1 {
			t.Fatalf("want exactly one panic recovered line:\n%s", log.text())
		}
		if v, _ := got[0].get("panic"); v != "T3-MARKER" {
			t.Fatalf("panic value = %#v, want T3-MARKER", v)
		}
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
	})

	t.Run("ErrAbortHandler passes Recover", func(t *testing.T) {
		log := &levelLogger{}
		h := Recover(log)(TimeoutMW(time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			panic(http.ErrAbortHandler)
		})))
		var raised interface{}
		func() {
			defer func() { raised = recover() }()
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
		}()
		if raised != http.ErrAbortHandler {
			t.Fatalf("raised = %#v, want http.ErrAbortHandler", raised)
		}
		if n := len(log.lines()); n != 0 {
			t.Fatalf("log lines = %d, want 0:\n%s", n, log.text())
		}
	})
}

// waitFired waits for a run's afterBuffered, failing after 2 s.
func waitFired(t *testing.T, fired <-chan struct{}) {
	t.Helper()
	select {
	case <-fired:
	case <-time.After(2 * time.Second):
		t.Fatal("handler goroutine did not finish within 2s")
	}
}

var stackLine = regexp.MustCompile(`^\S+ \S+:\d+$`)

// checkPanicLine checks a Buffered panic line: Error, exactly request_id (nil
// here), panic_type "string" and a stack of one frame a line.
func checkPanicLine(t *testing.T, l logLine) []string {
	t.Helper()
	if l.level != "error" {
		t.Fatalf("level = %q, want error", l.level)
	}
	if len(l.kv) != 6 {
		t.Fatalf("kv = %#v, want request_id, panic_type, stack", l.kv)
	}
	if v, ok := l.get("request_id"); !ok || v != nil {
		t.Fatalf("request_id = %#v (present %v), want present and nil", v, ok)
	}
	if v, _ := l.get("panic_type"); v != "string" {
		t.Fatalf("panic_type = %#v, want \"string\"", v)
	}
	v, _ := l.get("stack")
	stack, ok := v.(string)
	if !ok || stack == "" {
		t.Fatalf("stack = %#v, want a non-empty string", v)
	}
	lines := strings.Split(stack, "\n")
	for _, line := range lines {
		if !stackLine.MatchString(line) {
			t.Fatalf("stack line %q is not <function> <file>:<line>", line)
		}
	}
	return lines
}

func deepPanic(n int) {
	if n == 0 {
		panic("T2-MARKER")
	}
	deepPanic(n - 1)
}

func TestT2LatePanicLogged(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		panics func()
		frames int
	}{
		{"marker", func() { panic("T2-MARKER") }, 0},
		{"40 calls deep", func() { deepPanic(40) }, 32},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tag, fired := newRun(t)
			log := &levelLogger{}
			h := Recover(log)(Buffered(100*time.Millisecond, log)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(300 * time.Millisecond)
				c.panics()
			})))

			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, tag(httptest.NewRequest(http.MethodGet, "/x", nil)))
			want := httptest.NewRecorder()
			apierror.Write(want, httptest.NewRequest(http.MethodGet, "/x", nil), apierror.Timeout())
			if rec.Code != http.StatusGatewayTimeout || rec.Body.String() != want.Body.String() {
				t.Fatalf("got %d %q, want 504 %q", rec.Code, rec.Body.String(), want.Body.String())
			}

			waitFired(t, fired)
			got := log.find("panic after timeout")
			if len(got) != 1 || len(log.lines()) != 1 {
				t.Fatalf("want exactly one panic after timeout line:\n%s", log.text())
			}
			frames := checkPanicLine(t, got[0])
			if c.frames != 0 && len(frames) != c.frames {
				t.Fatalf("stack has %d lines, want %d", len(frames), c.frames)
			}
			if strings.Contains(log.text(), "T2-MARKER") {
				t.Fatalf("marker in a log line:\n%s", log.text())
			}
		})
	}
}

// TestT2LateAbortDropped pins the ruling for http.ErrAbortHandler raised after
// the cut with a logger: the client got the 504, nothing is raised again, and
// no line is written.
func TestT2LateAbortDropped(t *testing.T) {
	t.Parallel()
	tag, fired := newRun(t)
	log := &levelLogger{}
	h := Recover(log)(Buffered(100*time.Millisecond, log)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		panic(http.ErrAbortHandler)
	})))

	rec := httptest.NewRecorder()
	var raised interface{}
	func() {
		defer func() { raised = recover() }()
		h.ServeHTTP(rec, tag(httptest.NewRequest(http.MethodGet, "/x", nil)))
	}()
	if raised != nil {
		t.Fatalf("raised = %#v, want nothing", raised)
	}
	want := httptest.NewRecorder()
	apierror.Write(want, httptest.NewRequest(http.MethodGet, "/x", nil), apierror.Timeout())
	if rec.Code != http.StatusGatewayTimeout || rec.Body.String() != want.Body.String() {
		t.Fatalf("got %d %q, want 504 %q", rec.Code, rec.Body.String(), want.Body.String())
	}

	waitFired(t, fired)
	if n := len(log.lines()); n != 0 {
		t.Fatalf("log lines = %d, want 0:\n%s", n, log.text())
	}
}

func TestT3BufferedBeforeCut(t *testing.T) {
	t.Run("500 and one panic before timeout line", func(t *testing.T) {
		tag, fired := newRun(t)
		log := &levelLogger{}
		h := Recover(log)(Buffered(time.Second, log)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			panic("T3-MARKER")
		})))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, tag(httptest.NewRequest(http.MethodGet, "/x", nil)))
		waitFired(t, fired)

		want := httptest.NewRecorder()
		apierror.Write(want, httptest.NewRequest(http.MethodGet, "/x", nil), apierror.Internal("internal server error"))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
		if rec.Body.String() != want.Body.String() {
			t.Fatalf("body = %q, want %q", rec.Body.String(), want.Body.String())
		}
		got := log.find("panic before timeout")
		if len(got) != 1 || len(log.lines()) != 1 {
			t.Fatalf("want exactly one panic before timeout line and no other:\n%s", log.text())
		}
		checkPanicLine(t, got[0])
		if strings.Contains(log.text(), "T3-MARKER") || strings.Contains(rec.Body.String(), "T3-MARKER") {
			t.Fatalf("marker in a log line or the body:\n%s\n%s", log.text(), rec.Body.String())
		}
		for k, vs := range rec.Header() {
			for _, v := range vs {
				if strings.Contains(k+v, "T3-MARKER") {
					t.Fatalf("marker in header %s: %s", k, v)
				}
			}
		}
	})

	t.Run("ErrAbortHandler raised", func(t *testing.T) {
		tag, fired := newRun(t)
		log := &levelLogger{}
		h := Recover(log)(Buffered(time.Second, log)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			panic(http.ErrAbortHandler)
		})))
		var raised interface{}
		func() {
			defer func() { raised = recover() }()
			h.ServeHTTP(httptest.NewRecorder(), tag(httptest.NewRequest(http.MethodGet, "/x", nil)))
		}()
		waitFired(t, fired)
		if raised != http.ErrAbortHandler {
			t.Fatalf("raised = %#v, want http.ErrAbortHandler", raised)
		}
		if n := len(log.lines()); n != 0 {
			t.Fatalf("log lines = %d, want 0:\n%s", n, log.text())
		}
	})
}

func TestT4SameAnswers(t *testing.T) {
	const d = 50 * time.Millisecond
	handlers := map[string]http.HandlerFunc{
		"201": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-T", "1")
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte("created"))
		},
		"past the cut": func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(3 * d)
		},
	}
	timeout := httptest.NewRecorder()
	apierror.Write(timeout, httptest.NewRequest(http.MethodGet, "/x", nil), apierror.Timeout())

	for name, handler := range handlers {
		t.Run(name, func(t *testing.T) {
			mws := map[string]Middleware{
				"TimeoutMW":       TimeoutMW(d),
				"Buffered nil":    Buffered(d, nil),
				"Buffered logger": Buffered(d, &levelLogger{}),
			}
			var first *httptest.ResponseRecorder
			for mwName, mw := range mws {
				rec := httptest.NewRecorder()
				mw(handler).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
				if first == nil {
					first = rec
				}
				if rec.Code != first.Code || !reflect.DeepEqual(rec.Header(), first.Header()) || rec.Body.String() != first.Body.String() {
					t.Fatalf("%s: %d %v %q differs from %d %v %q", mwName,
						rec.Code, rec.Header(), rec.Body.String(), first.Code, first.Header(), first.Body.String())
				}
			}
			switch name {
			case "201":
				if first.Code != http.StatusCreated || first.Header().Get("X-T") != "1" || first.Body.String() != "created" {
					t.Fatalf("got %d %v %q", first.Code, first.Header(), first.Body.String())
				}
			default:
				if first.Code != http.StatusGatewayTimeout || first.Body.String() != timeout.Body.String() {
					t.Fatalf("got %d %q, want 504 %q", first.Code, first.Body.String(), timeout.Body.String())
				}
			}
		})
	}
}

func TestT5PanicAtTheCut(t *testing.T) {
	const runsPerMode = 1000
	const d = 5 * time.Millisecond
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-time.After(d)
		panic("T5-MARKER")
	})

	// one serves a run and reports which side of the cut it fell on.
	one := func(t *testing.T, withLog bool) (before bool) {
		tag, fired := newRun(t)
		log := &levelLogger{}
		var bl logger.Logger
		if withLog {
			bl = log
		}
		h := Recover(log)(Buffered(d, bl)(handler))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, tag(httptest.NewRequest(http.MethodGet, "/x", nil)))
		select {
		case <-fired:
		case <-time.After(2 * time.Second):
			t.Error("handler goroutine did not finish within 2s")
			return false
		}

		lines := log.lines()
		if withLog {
			switch {
			case len(lines) == 1 && lines[0].msg == "panic before timeout" && rec.Code == http.StatusInternalServerError:
				return true
			case len(lines) == 1 && lines[0].msg == "panic after timeout" && rec.Code == http.StatusGatewayTimeout:
				return false
			}
			t.Errorf("with logger: status %d, lines:\n%s", rec.Code, log.text())
			return false
		}
		switch {
		case len(lines) == 1 && lines[0].msg == "panic recovered" && rec.Code == http.StatusInternalServerError:
			return true
		case len(lines) == 0 && rec.Code == http.StatusGatewayTimeout:
			return false
		}
		t.Errorf("with nil: status %d, lines:\n%s", rec.Code, log.text())
		return false
	}

	for _, withLog := range []bool{true, false} {
		var before, after atomic.Int64
		var wg sync.WaitGroup
		sem := make(chan struct{}, 20)
		for i := 0; i < runsPerMode; i++ {
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				if one(t, withLog) {
					before.Add(1)
				} else {
					after.Add(1)
				}
			}()
		}
		wg.Wait()
		t.Logf("logger %v: %d before the cut, %d after", withLog, before.Load(), after.Load())
	}
}
