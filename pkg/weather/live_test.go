package weather

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
)

// recordedDir holds what TestF9Live recorded. Nothing else writes there.
const recordedDir = "testdata/recorded"

// recording is testdata/recorded/index.json.
type recording struct {
	Date     string            `json:"date"`     // the UTC date the service's clock held, YYYY-MM-DD
	Requests []recordedRequest `json:"requests"` // sorted by path, then query
}

type recordedRequest struct {
	Path  string `json:"path"`  // /v1/search, /v1/forecast or /v1/archive
	Query string `json:"query"` // the raw query the service sent
	File  string `json:"file"`  // the response body, beside index.json
}

// upstreams is the Open-Meteo URL behind each path the forwarder serves.
var upstreams = map[string]string{
	"/v1/search":   defaultGeocodingURL,
	"/v1/forecast": defaultForecastURL,
	"/v1/archive":  defaultArchiveURL,
}

// exchange is one request the forwarder passed on, and its answer.
type exchange struct {
	path, query string
	status      int
	body        []byte
}

// forwarder passes each request on to the upstream of its path, answers with
// what came back, and keeps both. A request it cannot pass on fails the test.
type forwarder struct {
	t *testing.T

	mu        sync.Mutex
	exchanges []exchange
}

// ServeHTTP runs on a handler's goroutine, so it reports with Errorf, never
// Fatalf.
func (this *forwarder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	upstream, ok := upstreams[r.URL.Path]
	if !ok {
		this.t.Errorf("forwarder: no upstream for %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		return
	}

	status, body, err := pkghttp.GetBytes(r.Context(), upstream+"?"+r.URL.RawQuery, maxBodyBytes)
	if err != nil {
		this.t.Errorf("forwarder: %s: %v", r.URL.Path, err)
		w.WriteHeader(http.StatusBadGateway)
		return
	}

	this.mu.Lock()
	this.exchanges = append(this.exchanges, exchange{path: r.URL.Path, query: r.URL.RawQuery, status: status, body: body})
	this.mu.Unlock()

	w.WriteHeader(status)
	w.Write(body)
}

// sorted is every exchange kept so far, by path, then query.
func (this *forwarder) sorted() []exchange {
	this.mu.Lock()
	defer this.mu.Unlock()

	exchanges := slices.Clone(this.exchanges)
	slices.SortFunc(exchanges, func(a, b exchange) int {
		return cmp.Or(cmp.Compare(a.path, b.path), cmp.Compare(a.query, b.query))
	})

	return exchanges
}

// liveChecks makes F9's four calls on service, whose clock reads today, and
// fails t on any of F9's assertions.
func liveChecks(t *testing.T, service *service, today time.Time) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	places, err := service.FindPlace(ctx, "Lisbon")
	if err != nil {
		t.Fatalf("FindPlace: %v", err)
	}
	if len(places) == 0 {
		t.Fatal("FindPlace: no places")
	}
	if got := places[0].TimeZone; got != "Europe/Lisbon" {
		t.Errorf("the first place's TimeZone = %q, want Europe/Lisbon", got)
	}

	// days asks for the dates from today + first to today + last, and checks
	// that each has its Day, in order.
	days := func(first, last int) []Day {
		t.Helper()

		from, to := today.AddDate(0, 0, first), today.AddDate(0, 0, last)
		days, err := service.Days(ctx, places[0].Latitude, places[0].Longitude, from.Format(dateLayout), to.Format(dateLayout))
		if err != nil {
			t.Fatalf("Days from today + %d to today + %d: %v", first, last, err)
		}
		var dates []string
		for _, day := range days {
			dates = append(dates, day.Date)
		}
		if want := datesBetween(from, to); !slices.Equal(dates, want) {
			t.Fatalf("Days from today + %d to today + %d: dates = %v, want %v", first, last, dates, want)
		}

		return days
	}

	words := []string{"clear", "cloudy", "fog", "drizzle", "rain", "snow", "showers", "thunderstorm", "unknown"}
	for _, day := range days(0, 2) {
		if day.Source != "forecast" {
			t.Errorf("%s: Source = %q, want forecast", day.Date, day.Source)
		}
		if !slices.Contains(words, day.Summary) {
			t.Errorf("%s: Summary = %q, want one of %v", day.Date, day.Summary, words)
		}
		if day.RainChance < -1 || day.RainChance > 100 {
			t.Errorf("%s: RainChance = %d, want -1 or 0 to 100", day.Date, day.RainChance)
		}
	}

	far := days(60, 60)[0]
	if far.Source != "typical" || far.Summary != "" {
		t.Errorf("%s: Source = %q and Summary = %q, want typical and none", far.Date, far.Source, far.Summary)
	}

	var sources []string
	for _, day := range days(14, 16) {
		sources = append(sources, day.Source)
	}
	if want := []string{"forecast", "typical", "typical"}; !slices.Equal(sources, want) {
		t.Errorf("sources from today + 14 = %v, want %v", sources, want)
	}
}

// writeRecording replaces dir's recording with exchanges, which are in the
// index's order, made on a clock that read date.
func writeRecording(t *testing.T, dir, date string, exchanges []exchange) {
	t.Helper()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	old, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range old {
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name string, content []byte) {
		t.Helper()

		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	index := recording{Date: date}
	var requests strings.Builder
	for i, e := range exchanges {
		file := fmt.Sprintf("%02d-%s.json", i+1, path.Base(e.path))
		write(file, e.body)
		index.Requests = append(index.Requests, recordedRequest{Path: e.path, Query: e.query, File: file})
		fmt.Fprintf(&requests, "- `%s`: `%s?%s`\n", file, upstreams[e.path], e.query)
	}

	// An encoder, since Marshal would write each & of a query as \u0026.
	var text bytes.Buffer
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(index); err != nil {
		t.Fatal(err)
	}
	write("index.json", text.Bytes())

	write("README.md", fmt.Appendf(nil, `# Recorded Open-Meteo responses

Recorded on %s (UTC) by `+"`TestF9Live`"+`, from responses Open-Meteo sent. Never edit
a file here by hand, this one included. To record again, from the repository's
root:

    WEATHER_LIVE=1 WEATHER_RECORD=1 go test ./pkg/weather -run '^TestF9Live$' -count=1 -v

Weather data by Open-Meteo.com

## Sources

- `+"`%s`"+`
- `+"`%s`"+`
- `+"`%s`"+`

## Requests

`+"`index.json`"+` lists them by path and query. Each file is one response's body:

%s`, date, defaultGeocodingURL, defaultForecastURL, defaultArchiveURL, requests.String()))
}

func TestF9Live(t *testing.T) {
	if os.Getenv("WEATHER_LIVE") != "1" {
		t.Skip("set WEATHER_LIVE=1 to call Open-Meteo; add WEATHER_RECORD=1 to rewrite testdata/recorded")
	}
	t.Setenv("ENV", "")

	forward := &forwarder{t: t}
	server := httptest.NewServer(forward)
	// Deferred, so a failed run shows its requests too.
	defer func() {
		server.Close()
		for _, e := range forward.sorted() {
			t.Logf("%s?%s: status %d, %d bytes", e.path, e.query, e.status, len(e.body))
		}
	}()

	// One reading of the clock: a run across midnight asks for one day's dates.
	now := time.Now().UTC()
	s := NewService(map[string]interface{}{
		"weather_forecast_url":  server.URL + "/v1/forecast",
		"weather_archive_url":   server.URL + "/v1/archive",
		"weather_geocoding_url": server.URL + "/v1/search",
	}, &recordingLogger{}).(*service)
	s.now = func() time.Time { return now }

	liveChecks(t, s, now.Truncate(24*time.Hour))

	if os.Getenv("WEATHER_RECORD") != "1" || t.Failed() {
		return
	}
	exchanges := forward.sorted()
	for _, e := range exchanges {
		if e.status != http.StatusOK {
			t.Fatalf("nothing recorded: %s?%s answered %d", e.path, e.query, e.status)
		}
	}
	writeRecording(t, recordedDir, now.Format(dateLayout), exchanges)
}
