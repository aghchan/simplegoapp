package http

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/http/apierror"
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
