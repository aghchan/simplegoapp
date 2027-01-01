package weather

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// crossDays is what the cross call returns for testdata/cross: today + 14 is
// 2026-12-11, the last forecast date.
var crossDays = []Day{
	{Date: "2026-12-10", Source: "forecast", HighC: 9.5, LowC: 3, RainMM: 1.25, RainChance: 60, WindKPH: 18, Summary: "rain"},
	{Date: "2026-12-11", Source: "forecast", HighC: 8, LowC: 1.5, RainMM: 0, RainChance: 5, WindKPH: 12.5, Summary: "cloudy"},
	{Date: "2026-12-12", Source: "typical", HighC: 8, LowC: 0, RainMM: 0, RainChance: 0, WindKPH: 30},
	{Date: "2026-12-13", Source: "typical", HighC: 7, LowC: -3, RainMM: 2, RainChance: 100, WindKPH: 20},
}

// startCross asks for the four days of testdata/cross on its own goroutine
// and returns where the answer arrives.
func startCross(ctx context.Context, s *service) <-chan answer {
	done := make(chan answer, 1)
	go func() {
		days, err := s.Days(ctx, testLat, testLon, "2026-12-10", "2026-12-13")
		done <- answer{days, err}
	}()

	return done
}

// holdCross makes forecast and archive requests wait for gate to close, then
// answer testdata/cross. A request whose client goes away first gets nothing.
func holdCross(f *fake, gate <-chan struct{}) {
	for _, kind := range []string{"forecast", "archive"} {
		f.handle(kind, func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-gate:
				serveCross(f, kind, w, r)
			case <-r.Context().Done():
			}
		})
	}
}

// serveCross answers one request of kind from testdata/cross, by its dates.
func serveCross(f *fake, kind string, w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	f.file(w, "cross/"+kind+"_"+query.Get("start_date")+"_"+query.Get("end_date")+".json")
}

func TestF4AcrossDay14(t *testing.T) {
	f := newFake(t)
	gate := make(chan struct{})
	holdCross(f, gate)
	s := f.service(&recordingLogger{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := startCross(ctx, s)
	f.waitArrived(6)
	if got := len(s.places); got != 6 {
		t.Errorf("%d places taken, want 6", got)
	}
	close(gate)
	wantDays(t, await(t, done, "the cross call"), crossDays)

	if got := f.highWater(); got != 6 {
		t.Errorf("%d requests at once, want 6", got)
	}
	query := func(from, to, daily string) url.Values {
		return url.Values{
			"latitude":   {"38.7223"},
			"longitude":  {"-9.1393"},
			"start_date": {from},
			"end_date":   {to},
			"timezone":   {"auto"},
			"daily":      {daily},
		}
	}
	wantForecast := []url.Values{query("2026-12-10", "2026-12-11",
		"temperature_2m_max,temperature_2m_min,precipitation_sum,precipitation_probability_max,wind_speed_10m_max,weather_code")}
	if got := f.seen("forecast"); !reflect.DeepEqual(got, wantForecast) {
		t.Errorf("forecast requests = %v, want %v", got, wantForecast)
	}
	var wantArchive []url.Values
	for _, year := range []string{"2025", "2024", "2023", "2022", "2021"} {
		wantArchive = append(wantArchive, query(year+"-12-12", year+"-12-13",
			"temperature_2m_max,temperature_2m_min,precipitation_sum,wind_speed_10m_max"))
	}
	archive := f.seen("archive")
	slices.SortFunc(archive, func(a, b url.Values) int {
		return strings.Compare(b.Get("start_date"), a.Get("start_date"))
	})
	if !reflect.DeepEqual(archive, wantArchive) {
		t.Errorf("archive requests = %v, want %v", archive, wantArchive)
	}
}

func TestF6ElevenPlacesTaken(t *testing.T) {
	f := newFake(t)
	gate := make(chan struct{})
	holdCross(f, gate)
	s := f.service(&recordingLogger{})
	for i := 0; i < 11; i++ {
		s.places <- struct{}{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := startCross(ctx, s)
	f.waitArrived(5)
	time.Sleep(settle)
	if got := f.total(); got != 5 {
		t.Errorf("%d requests with five places free, want 5", got)
	}

	<-s.places
	f.waitArrived(1)
	close(gate)
	wantDays(t, await(t, done, "the cross call"), crossDays)
	if got := len(s.places); got != 10 {
		t.Errorf("%d places taken after the call, want the test's 10", got)
	}
}

func TestF6FourCallsAtMostSixteen(t *testing.T) {
	f := newFake(t)
	for _, kind := range []string{"forecast", "archive"} {
		f.handle(kind, func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(100 * time.Millisecond)
			serveCross(f, kind, w, r)
		})
	}
	s := f.service(&recordingLogger{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var calls []<-chan answer
	for i := 0; i < 4; i++ {
		calls = append(calls, startCross(ctx, s))
	}
	for _, done := range calls {
		wantDays(t, await(t, done, "a cross call"), crossDays)
	}

	high := f.highWater()
	t.Logf("at most %d requests at once", high)
	if high > 16 {
		t.Errorf("%d requests at once, want at most 16", high)
	}
}
