package weather

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

// TestF11Replay runs TestF9Live's checks on what it recorded. The service must
// send the recorded requests, each once, so a changed parameter fails here.
func TestF11Replay(t *testing.T) {
	t.Setenv("ENV", "")

	index, err := os.ReadFile(filepath.Join(recordedDir, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var recorded recording
	if err := json.Unmarshal(index, &recorded); err != nil {
		t.Fatalf("index.json: %v", err)
	}
	today, err := time.Parse(dateLayout, recorded.Date)
	if err != nil {
		t.Fatalf("index.json: %v", err)
	}
	bodies := map[string][]byte{}
	var want []string
	for _, request := range recorded.Requests {
		body, err := os.ReadFile(filepath.Join(recordedDir, request.File))
		if err != nil {
			t.Fatal(err)
		}
		sent := request.Path + "?" + request.Query
		bodies[sent] = body
		want = append(want, sent)
	}

	var mu sync.Mutex
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent := r.URL.Path + "?" + r.URL.RawQuery
		mu.Lock()
		got = append(got, sent)
		mu.Unlock()

		body, ok := bodies[sent]
		if !ok {
			t.Errorf("request not in the recording: %s", sent)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write(body)
	}))
	defer server.Close()
	s := NewService(map[string]interface{}{
		"weather_forecast_url":  server.URL + "/v1/forecast",
		"weather_archive_url":   server.URL + "/v1/archive",
		"weather_geocoding_url": server.URL + "/v1/search",
	}, &recordingLogger{}).(*service)
	s.now = func() time.Time { return today.Add(12 * time.Hour) }

	liveChecks(t, s, today)

	mu.Lock()
	defer mu.Unlock()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("sent %d requests:\n%q\nwant the %d recorded ones, each once:\n%q", len(got), got, len(want), want)
	}
}
