package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/logger"
)

const (
	testLat = 38.7223
	testLon = -9.1393
)

// markerLat and markerLon are coordinates no log line or error may hold.
const markerLat, markerLon = 12.345678, -98.765432

const (
	// guard bounds every wait for something that must happen. It is below
	// GetBytes's 10s on purpose: a call that loses its cancel still returns
	// at the client's own cut.
	guard = 5 * time.Second
	// settle is how long a test sleeps before it checks that something has
	// not happened.
	settle = 50 * time.Millisecond
	// markerName is a place name no log line or error may hold.
	markerName = "Zzyzx-MARKER-7f3a"
	// markerEcho is text only the fake's responses hold, which no log line or
	// error may repeat.
	markerEcho = "Qwghlm-MARKER-91c2"
)

// statusCases is every non-200 status a test answers with, and the sentinel
// it maps to.
var statusCases = []struct {
	code int
	want error
}{
	{429, ErrRateLimited},
	{500, ErrUnavailable},
	{502, ErrUnavailable},
	{503, ErrUnavailable},
	{599, ErrUnavailable},
	{400, ErrBadResponse},
	{401, ErrBadResponse},
	{403, ErrBadResponse},
	{404, ErrBadResponse},
	{499, ErrBadResponse},
	{301, ErrBadResponse},
	{302, ErrBadResponse},
	{304, ErrBadResponse},
	{307, ErrBadResponse},
	{201, ErrBadResponse},
	{204, ErrBadResponse},
	{600, ErrBadResponse},
}

// testNow is the clock every fake's service reads. On it, today (UTC) is
// 2026-11-27 and today + 14 is 2026-12-11.
var testNow = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

type logLine struct {
	level, msg string // level is "info", "warn", "error" or "fatal"
	kv         map[string]interface{}
}

// recordingLogger keeps every line it is given. A key with no value is kept
// with the value missingValue, so a broken pair shows in a comparison.
type recordingLogger struct {
	mu    sync.Mutex
	lines []logLine
}

const missingValue = "<no value>"

func (this *recordingLogger) record(level, msg string, keysAndValues []interface{}) {
	kv := map[string]interface{}{}
	for i := 0; i < len(keysAndValues); i += 2 {
		key := fmt.Sprint(keysAndValues[i])
		if i+1 == len(keysAndValues) {
			kv[key] = missingValue
			break
		}
		kv[key] = keysAndValues[i+1]
	}

	this.mu.Lock()
	defer this.mu.Unlock()
	this.lines = append(this.lines, logLine{level: level, msg: msg, kv: kv})
}

func (this *recordingLogger) Info(msg string, keysAndValues ...interface{}) {
	this.record("info", msg, keysAndValues)
}

func (this *recordingLogger) Warn(msg string, keysAndValues ...interface{}) {
	this.record("warn", msg, keysAndValues)
}

func (this *recordingLogger) Error(msg string, keysAndValues ...interface{}) {
	this.record("error", msg, keysAndValues)
}

func (this *recordingLogger) Fatal(msg string, keysAndValues ...interface{}) {
	this.record("fatal", msg, keysAndValues)
}

// all is every line kept so far, in order.
func (this *recordingLogger) all() []logLine {
	this.mu.Lock()
	defer this.mu.Unlock()

	return slices.Clone(this.lines)
}

// text is every line kept so far, its keys and values included.
func (this *recordingLogger) text() string {
	var text strings.Builder
	for _, line := range this.all() {
		fmt.Fprintf(&text, "%s %s", line.level, line.msg)
		for key, value := range line.kv {
			fmt.Fprintf(&text, " %s=%v", key, value)
		}
		text.WriteString("\n")
	}

	return text.String()
}

// request is one request the fake received: its kind (forecast, archive or
// search, from the path) and its parsed query.
type request struct {
	kind  string
	query url.Values
}

// fake stands in for Open-Meteo's three hosts on one local server. A request
// it has no answer for fails the test and answers 404.
type fake struct {
	t      *testing.T
	server *httptest.Server
	// arrived holds one token per request received and not yet counted by
	// waitArrived.
	arrived chan struct{}

	mu       sync.Mutex
	requests []request
	handlers map[string]http.HandlerFunc
	inFlight int
	high     int
}

func newFake(t *testing.T) *fake {
	t.Helper()
	t.Setenv("ENV", "")

	f := &fake{
		t:        t,
		arrived:  make(chan struct{}, 4096),
		handlers: map[string]http.HandlerFunc{},
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)

	return f
}

func (this *fake) serve(w http.ResponseWriter, r *http.Request) {
	kind := strings.TrimPrefix(r.URL.Path, "/v1/")

	this.mu.Lock()
	this.requests = append(this.requests, request{kind: kind, query: r.URL.Query()})
	this.inFlight++
	if this.inFlight > this.high {
		this.high = this.inFlight
	}
	handler := this.handlers[kind]
	this.mu.Unlock()
	this.arrived <- struct{}{}

	// The count drops before the handler's return lets a buffered response
	// go, so a request the client sends after this answer is never counted
	// beside it.
	defer func() {
		this.mu.Lock()
		this.inFlight--
		this.mu.Unlock()
	}()

	if handler == nil {
		this.t.Errorf("fake: no answer for %s?%s", r.URL.Path, r.URL.RawQuery)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	handler(w, r)
}

// service returns a service whose three URLs are the fake's and whose clock
// is testNow.
func (this *fake) service(log logger.Logger) *service {
	s := NewService(map[string]interface{}{
		"weather_forecast_url":  this.server.URL + "/v1/forecast",
		"weather_archive_url":   this.server.URL + "/v1/archive",
		"weather_geocoding_url": this.server.URL + "/v1/search",
	}, log).(*service)
	s.now = func() time.Time { return testNow }

	return s
}

// refuse points s's three URLs, which keep their paths, at port 1. A listener
// asking the system for a free port is never given that one, so nothing
// answers, where a closed fake's port could go to another process's server.
func refuse(s *service) {
	const base = "http://127.0.0.1:1/v1/"
	s.forecastURL, s.archiveURL, s.geocodingURL = base+"forecast", base+"archive", base+"search"
}

// handle replaces the answer for one kind: forecast, archive or search.
func (this *fake) handle(kind string, h http.HandlerFunc) {
	this.mu.Lock()
	defer this.mu.Unlock()

	this.handlers[kind] = h
}

// search makes search requests answer testdata/<file>.
func (this *fake) search(file string) {
	this.handle("search", func(w http.ResponseWriter, r *http.Request) {
		this.file(w, file)
	})
}

// dir makes forecast and archive requests answer
// testdata/<name>/<kind>_<start_date>_<end_date>.json, by the request's dates.
func (this *fake) dir(name string) {
	for _, kind := range []string{"forecast", "archive"} {
		this.handle(kind, func(w http.ResponseWriter, r *http.Request) {
			query := r.URL.Query()
			this.file(w, name+"/"+kind+"_"+query.Get("start_date")+"_"+query.Get("end_date")+".json")
		})
	}
}

// file writes testdata/<name> as a 200. A missing file fails the test. It
// runs on a handler's goroutine, so it reports with Errorf, never Fatalf.
func (this *fake) file(w http.ResponseWriter, name string) {
	body, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(name)))
	if err != nil {
		this.t.Errorf("fake: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Write(body)
}

// total is the number of requests received, of every kind.
func (this *fake) total() int {
	this.mu.Lock()
	defer this.mu.Unlock()

	return len(this.requests)
}

// seen is the queries of one kind's requests, in arrival order.
func (this *fake) seen(kind string) []url.Values {
	this.mu.Lock()
	defer this.mu.Unlock()

	var queries []url.Values
	for _, r := range this.requests {
		if r.kind == kind {
			queries = append(queries, r.query)
		}
	}

	return queries
}

// waitArrived waits for n more arrivals, of any kind: n requests that no
// earlier waitArrived counted. It fails the test after guard. Call it from the
// test's own goroutine.
func (this *fake) waitArrived(n int) {
	this.t.Helper()

	timeout := time.After(guard)
	for i := 0; i < n; i++ {
		select {
		case <-this.arrived:
		case <-timeout:
			this.t.Fatalf("%d of %d requests arrived", i, n)
		}
	}
}

// highWater is the most requests the server has held at once.
func (this *fake) highWater() int {
	this.mu.Lock()
	defer this.mu.Unlock()

	return this.high
}

// fixture reads testdata/<name>. Call it from the test's own goroutine.
func fixture(t *testing.T, name string) []byte {
	t.Helper()

	body, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}

	return body
}

// edited is testdata/<name> with edit applied to its daily object. Call it
// from the test's own goroutine.
func edited(t *testing.T, name string, edit func(daily map[string]interface{})) []byte {
	t.Helper()

	var object map[string]interface{}
	if err := json.Unmarshal(fixture(t, name), &object); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	daily, ok := object["daily"].(map[string]interface{})
	if !ok {
		t.Fatalf("%s: no daily object", name)
	}
	edit(daily)

	body, err := json.Marshal(object)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	return body
}

// sentSpans runs Days for a range of typical weather against a fake that
// answers nothing, cancels it once five requests have arrived, and returns the
// archive requests as <start_date>..<end_date>, latest first.
func sentSpans(t *testing.T, from, to string) []string {
	t.Helper()

	f := newFake(t)
	f.handle("forecast", blockUntilGone)
	f.handle("archive", blockUntilGone)
	s := f.service(&recordingLogger{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := s.Days(ctx, testLat, testLon, from, to)
		done <- err
	}()

	f.waitArrived(5)
	cancel()
	if err := await(t, done, "the cancelled call"); err != context.Canceled {
		t.Errorf("err = %v, want context.Canceled itself", err)
	}
	if got := len(f.seen("forecast")); got != 0 {
		t.Errorf("%d forecast requests, want 0", got)
	}

	var spans []string
	for _, query := range f.seen("archive") {
		spans = append(spans, query.Get("start_date")+".."+query.Get("end_date"))
	}
	slices.Sort(spans)
	slices.Reverse(spans)

	return spans
}

// status is a handler that answers code with no body.
func status(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(code)
	}
}

// blockUntilGone is a handler that answers nothing and returns when its
// request's context ends.
func blockUntilGone(w http.ResponseWriter, r *http.Request) {
	<-r.Context().Done()
}

// await returns the next value on ch, and fails the test when none comes
// within guard. Call it from the test's own goroutine.
func await[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()

	var value T
	select {
	case value = <-ch:
	case <-time.After(guard):
		t.Fatalf("%s: nothing within %v", what, guard)
	}

	return value
}
