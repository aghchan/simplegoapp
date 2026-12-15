package mcp

import (
	"context"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/mcp/internal/measure"
)

type runKey struct{}

// runs maps a run id (uint64) to the func(*http.Request) that run registered.
var runs sync.Map

var runSeq atomic.Uint64

// TestMain sets afterSDK once, before any test runs; no test writes it. A
// request tagged by newRun calls its run's function; any other calls nothing.
func TestMain(m *testing.M) {
	afterSDK = func(r *http.Request) {
		id, ok := r.Context().Value(runKey{}).(uint64)
		if !ok {
			return
		}
		if f, ok := runs.Load(id); ok {
			f.(func(*http.Request))(r)
		}
	}
	code := m.Run()
	if measure.Current.Load() != nil && code == 0 {
		println("measure.Current left set by a test")
		code = 1
	}
	os.Exit(code)
}

// newRun registers f under a fresh run id until the test ends, and returns a
// tag that marks a request as part of the run.
func newRun(t *testing.T, f func(*http.Request)) func(*http.Request) *http.Request {
	id := runSeq.Add(1)
	runs.Store(id, f)
	t.Cleanup(func() { runs.Delete(id) })
	return func(r *http.Request) *http.Request {
		return r.WithContext(context.WithValue(r.Context(), runKey{}, id))
	}
}

// withCallDeadline sets callDeadline to d until the test ends.
func withCallDeadline(t *testing.T, d time.Duration) {
	old := callDeadline
	callDeadline = d
	t.Cleanup(func() { callDeadline = old })
}
