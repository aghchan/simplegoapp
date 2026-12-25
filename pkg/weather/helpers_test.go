package weather

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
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

	mu       sync.Mutex
	requests []request
}

func newFake(t *testing.T) *fake {
	t.Helper()
	t.Setenv("ENV", "")

	f := &fake{t: t}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)

	return f
}

func (this *fake) serve(w http.ResponseWriter, r *http.Request) {
	this.mu.Lock()
	this.requests = append(this.requests, request{
		kind:  strings.TrimPrefix(r.URL.Path, "/v1/"),
		query: r.URL.Query(),
	})
	this.mu.Unlock()

	this.t.Errorf("fake: no answer for %s?%s", r.URL.Path, r.URL.RawQuery)
	w.WriteHeader(http.StatusNotFound)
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

// total is the number of requests received, of every kind.
func (this *fake) total() int {
	this.mu.Lock()
	defer this.mu.Unlock()

	return len(this.requests)
}
