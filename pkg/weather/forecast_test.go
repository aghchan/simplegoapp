package weather

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

const forecast3 = "forecast3/forecast_2026-11-27_2026-11-29.json"

// forecast3Days is what threeDays returns for testdata/forecast3.
var forecast3Days = []Day{
	{Date: "2026-11-27", Source: "forecast", HighC: 17.5, LowC: 11, RainMM: 0, RainChance: 10, WindKPH: 14.5, Summary: "clear"},
	{Date: "2026-11-28", Source: "forecast", HighC: 16, LowC: 9.5, RainMM: 4.5, RainChance: 85, WindKPH: 31, Summary: "rain"},
	{Date: "2026-11-29", Source: "forecast", HighC: 18.25, LowC: 12, RainMM: 0.25, RainChance: 40, WindKPH: 22.75, Summary: "cloudy"},
}

// answer is one Days call's return.
type answer struct {
	days []Day
	err  error
}

// threeDays asks for the three days of testdata/forecast3.
func threeDays(ctx context.Context, s *service, latitude, longitude float64) answer {
	days, err := s.Days(ctx, latitude, longitude, "2026-11-27", "2026-11-29")

	return answer{days, err}
}

// startThreeDays runs threeDays on its own goroutine and returns where its
// return arrives.
func startThreeDays(ctx context.Context, s *service, latitude, longitude float64) <-chan answer {
	done := make(chan answer, 1)
	go func() { done <- threeDays(ctx, s, latitude, longitude) }()

	return done
}

// wantDaysFailure checks a failed Days call: the sentinel itself and a nil
// slice.
func wantDaysFailure(t *testing.T, got answer, want error) {
	t.Helper()

	if got.err != want {
		t.Errorf("err = %v, want %v itself", got.err, want)
	}
	if got.days != nil {
		t.Errorf("days = %#v, want nil", got.days)
	}
}

// answerWith is a handler that answers 200 with body.
func answerWith(body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { w.Write(body) }
}

func TestF2ForecastRequest(t *testing.T) {
	f := newFake(t)
	f.dir("forecast3")
	s := f.service(&recordingLogger{})

	if got := threeDays(context.Background(), s, testLat, testLon); got.err != nil {
		t.Fatalf("Days: %v", got.err)
	}
	if got := f.total(); got != 1 {
		t.Fatalf("the fake received %d requests, want 1", got)
	}
	want := url.Values{
		"latitude":   {"38.7223"},
		"longitude":  {"-9.1393"},
		"start_date": {"2026-11-27"},
		"end_date":   {"2026-11-29"},
		"timezone":   {"auto"},
		"daily":      {"temperature_2m_max,temperature_2m_min,precipitation_sum,precipitation_probability_max,wind_speed_10m_max,weather_code"},
	}
	if got := f.seen("forecast")[0]; !reflect.DeepEqual(got, want) {
		t.Errorf("query = %v, want %v", got, want)
	}
}

func TestF2Days(t *testing.T) {
	f := newFake(t)
	f.dir("forecast3")
	s := f.service(&recordingLogger{})

	got := threeDays(context.Background(), s, testLat, testLon)
	if got.err != nil {
		t.Fatalf("Days: %v", got.err)
	}
	if !reflect.DeepEqual(got.days, forecast3Days) {
		t.Errorf("days = %+v, want %+v", got.days, forecast3Days)
	}
}

func TestF2SummaryTable(t *testing.T) {
	words := map[int]string{
		0:  "clear",
		1:  "cloudy",
		2:  "cloudy",
		3:  "cloudy",
		45: "fog",
		48: "fog",
		51: "drizzle",
		52: "drizzle",
		53: "drizzle",
		54: "drizzle",
		55: "drizzle",
		56: "drizzle",
		57: "drizzle",
		61: "rain",
		62: "rain",
		63: "rain",
		64: "rain",
		65: "rain",
		66: "rain",
		67: "rain",
		71: "snow",
		72: "snow",
		73: "snow",
		74: "snow",
		75: "snow",
		76: "snow",
		77: "snow",
		80: "showers",
		81: "showers",
		82: "showers",
		85: "snow",
		86: "snow",
		95: "thunderstorm",
		96: "thunderstorm",
		97: "thunderstorm",
		98: "thunderstorm",
		99: "thunderstorm",
	}
	if len(words) != 37 {
		t.Fatalf("the table names %d codes, want 37", len(words))
	}

	for code := -1; code <= 100; code++ {
		want, ok := words[code]
		if !ok {
			want = "unknown"
		}
		if got := summary(code); got != want {
			t.Errorf("summary(%d) = %q, want %q", code, got, want)
		}
	}
}

func TestF7ForecastNulls(t *testing.T) {
	f := newFake(t)
	s := f.service(&recordingLogger{})

	setNull := func(variable string, index int) []byte {
		return edited(t, forecast3, func(daily map[string]interface{}) {
			daily[variable].([]interface{})[index] = nil
		})
	}

	t.Run("precipitation_probability_max", func(t *testing.T) {
		f.handle("forecast", answerWith(setNull("precipitation_probability_max", 2)))

		got := threeDays(context.Background(), s, testLat, testLon)
		if got.err != nil {
			t.Fatalf("err = %v, want nil", got.err)
		}
		want := append([]Day{}, forecast3Days...)
		want[2].RainChance = -1
		if !reflect.DeepEqual(got.days, want) {
			t.Errorf("days = %+v, want %+v", got.days, want)
		}
	})

	for _, variable := range []string{
		"temperature_2m_max", "temperature_2m_min", "precipitation_sum", "wind_speed_10m_max", "weather_code",
	} {
		t.Run(variable, func(t *testing.T) {
			f.handle("forecast", answerWith(setNull(variable, 0)))
			wantDaysFailure(t, threeDays(context.Background(), s, testLat, testLon), ErrBadResponse)
		})
	}
}

// A rain chance is rounded to the nearest whole number, and a weather code
// that is not a whole number names no weather.
func TestF7ForecastFractions(t *testing.T) {
	f := newFake(t)
	f.handle("forecast", answerWith(edited(t, forecast3, func(daily map[string]interface{}) {
		setEntry("precipitation_probability_max", 0, 12.6)(daily)
		setEntry("precipitation_probability_max", 1, 12.4)(daily)
		setEntry("weather_code", 2, 1.5)(daily)
	})))
	s := f.service(&recordingLogger{})

	want := append([]Day{}, forecast3Days...)
	want[0].RainChance = 13
	want[1].RainChance = 12
	want[2].Summary = "unknown"
	wantDays(t, threeDays(context.Background(), s, testLat, testLon), want)
}

func TestF7ForecastShapes(t *testing.T) {
	f := newFake(t)
	s := f.service(&recordingLogger{})

	type edit struct {
		what  string
		apply func(daily map[string]interface{})
	}
	cut := func(daily map[string]interface{}, key string) {
		daily[key] = daily[key].([]interface{})[:2]
	}
	setAt := func(key string, index int, value interface{}) func(map[string]interface{}) {
		return func(daily map[string]interface{}) { daily[key].([]interface{})[index] = value }
	}

	edits := []edit{
		{"every array cut to two", func(daily map[string]interface{}) {
			for key := range daily {
				cut(daily, key)
			}
		}},
		{"precipitation_sum cut to two", func(daily map[string]interface{}) { cut(daily, "precipitation_sum") }},
		{"every array one longer", func(daily map[string]interface{}) {
			for key := range daily {
				lengthen(daily, key)
			}
		}},
		{"precipitation_sum one longer", func(daily map[string]interface{}) { lengthen(daily, "precipitation_sum") }},
		{"no time", func(daily map[string]interface{}) { delete(daily, "time") }},
		{"time a string", func(daily map[string]interface{}) { daily["time"] = "2026-11-27" }},
		{"a time entry a number", setAt("time", 1, 20261128)},
		{"weather_code a number", func(daily map[string]interface{}) { daily["weather_code"] = 3 }},
		{"a temperature a string", setAt("temperature_2m_max", 0, "17.5")},
		{"an unasked date", setAt("time", 1, "2026-12-25")},
		{"a date twice", setAt("time", 1, "2026-11-27")},
		{"dates out of order", func(daily map[string]interface{}) {
			dates := daily["time"].([]interface{})
			dates[0], dates[1] = dates[1], dates[0]
		}},
		{"a date with a time part", setAt("time", 0, "2026-11-27T00:00")},
	}
	for _, variable := range []string{
		"temperature_2m_max", "temperature_2m_min", "precipitation_sum",
		"precipitation_probability_max", "wind_speed_10m_max", "weather_code",
	} {
		edits = append(edits, edit{"no " + variable, func(daily map[string]interface{}) { delete(daily, variable) }})
	}
	for _, c := range edits {
		t.Run(c.what, func(t *testing.T) {
			f.handle("forecast", answerWith(edited(t, forecast3, c.apply)))
			wantDaysFailure(t, threeDays(context.Background(), s, testLat, testLon), ErrBadResponse)
		})
	}

	for _, body := range []string{
		`[]`, `null`, `"x"`, `5`, `{}`, `{"daily":null}`, `{"daily":[]}`, `{"daily":"x"}`, `<html>`, ``,
	} {
		t.Run("body "+body, func(t *testing.T) {
			f.handle("forecast", answerWith([]byte(body)))
			wantDaysFailure(t, threeDays(context.Background(), s, testLat, testLon), ErrBadResponse)
		})
	}
}

func TestF7StatusesDays(t *testing.T) {
	f := newFake(t)
	log := &recordingLogger{}
	s := f.service(log)

	for _, c := range statusCases {
		t.Run(strconv.Itoa(c.code), func(t *testing.T) {
			f.handle("forecast", func(w http.ResponseWriter, r *http.Request) {
				if c.code/100 == 3 {
					w.Header().Set("Location", "/v1/redirected")
				}
				w.WriteHeader(c.code)
				if c.code != http.StatusNoContent && c.code != http.StatusNotModified {
					io.WriteString(w, `{"error":true,"reason":"`+markerName+`"}`)
				}
			})

			before, lines := f.total(), len(log.all())
			start := time.Now()
			wantDaysFailure(t, threeDays(context.Background(), s, testLat, testLon), c.want)
			if moved := f.total() - before; moved != 1 {
				t.Errorf("%d requests, want exactly 1", moved)
			}
			line := nextLine(t, log, lines, start, "error", "weather call failed", "call", "day_count", "duration_ms", "status")
			wantValue(t, line, "status", c.code)
		})
	}
}

func TestF7BodySizeDays(t *testing.T) {
	f := newFake(t)
	s := f.service(&recordingLogger{})
	forecast := fixture(t, forecast3)

	const limit = 262144
	for _, size := range []int{limit, limit + 1} {
		body := append(bytes.Clone(forecast), bytes.Repeat([]byte(" "), size-len(forecast))...)
		if len(body) != size {
			t.Fatalf("the padded body is %d bytes, want %d", len(body), size)
		}

		handlers := map[string]http.HandlerFunc{
			"with Content-Length": func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Length", strconv.Itoa(len(body)))
				w.Write(body)
			},
			"in two parts": func(w http.ResponseWriter, r *http.Request) {
				w.Write(body[:len(body)/2])
				w.(http.Flusher).Flush()
				w.Write(body[len(body)/2:])
			},
		}
		for how, handler := range handlers {
			t.Run(strconv.Itoa(size)+" bytes "+how, func(t *testing.T) {
				f.handle("forecast", handler)
				got := threeDays(context.Background(), s, testLat, testLon)

				if size > limit {
					wantDaysFailure(t, got, ErrUnavailable)
					return
				}
				if got.err != nil {
					t.Fatalf("err = %v, want nil", got.err)
				}
				if !reflect.DeepEqual(got.days, forecast3Days) {
					t.Errorf("days = %+v, want %+v", got.days, forecast3Days)
				}
			})
		}
	}
}

func TestF7UnavailableDays(t *testing.T) {
	t.Run("a body cut short", func(t *testing.T) {
		f := newFake(t)
		f.handle("forecast", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "1000")
			io.WriteString(w, `{"daily":{"`)
		})
		s := f.service(&recordingLogger{})

		wantDaysFailure(t, threeDays(context.Background(), s, testLat, testLon), ErrUnavailable)
		if got := f.total(); got != 1 {
			t.Errorf("%d requests, want 1", got)
		}
	})

	t.Run("a refused connection", func(t *testing.T) {
		f := newFake(t)
		s := f.service(&recordingLogger{})
		refuse(s)

		wantDaysFailure(t, threeDays(context.Background(), s, testLat, testLon), ErrUnavailable)
	})

	t.Run("the client's own timeout", func(t *testing.T) {
		f := newFake(t)
		s := f.service(&recordingLogger{})
		s.fetch = timedOutFetch

		wantDaysFailure(t, threeDays(context.Background(), s, testLat, testLon), ErrUnavailable)
		if got := f.total(); got != 0 {
			t.Errorf("%d requests, want 0", got)
		}
	})
}

func TestF7CallerContextDays(t *testing.T) {
	t.Run("waiting for a place", func(t *testing.T) {
		f := newFake(t)
		s := f.service(&recordingLogger{})
		for i := 0; i < 16; i++ {
			s.places <- struct{}{}
		}

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := startThreeDays(ctx, s, testLat, testLon)

		time.Sleep(settle)
		select {
		case got := <-done:
			t.Fatalf("the call returned %v with every place taken and its context alive", got.err)
		default:
		}
		cancel()

		wantDaysFailure(t, await(t, done, "the waiting call"), context.Canceled)
		if got := f.total(); got != 0 {
			t.Errorf("%d requests, want 0", got)
		}
		if got := len(s.places); got != 16 {
			t.Errorf("%d places taken, want the 16 the test took", got)
		}
	})

	t.Run("mid-request", func(t *testing.T) {
		f := newFake(t)
		gone := make(chan struct{})
		f.handle("forecast", func(w http.ResponseWriter, r *http.Request) {
			defer close(gone)
			blockUntilGone(w, r)
		})
		s := f.service(&recordingLogger{})

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := startThreeDays(ctx, s, testLat, testLon)

		f.waitArrived(1)
		cancel()

		wantDaysFailure(t, await(t, done, "the cancelled call"), context.Canceled)
		await(t, gone, "the handler's context ending")
		if got := len(s.places); got != 0 {
			t.Errorf("%d places still taken, want 0", got)
		}
	})

	t.Run("already ended", func(t *testing.T) {
		f := newFake(t)
		s := f.service(&recordingLogger{})

		late, cancelLate := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancelLate()
		wantDaysFailure(t, threeDays(late, s, testLat, testLon), context.DeadlineExceeded)

		cancelled, cancel := context.WithCancel(context.Background())
		cancel()
		wantDaysFailure(t, threeDays(cancelled, s, testLat, testLon), context.Canceled)

		if got := f.total(); got != 0 {
			t.Errorf("%d requests, want 0", got)
		}
		if got := len(s.places); got != 0 {
			t.Errorf("%d places still taken, want 0", got)
		}
	})
}

func TestF7NoMarkersDays(t *testing.T) {
	markers := []string{"12.345678", "98.765432"}
	noMarker := func(t *testing.T, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("err = nil, want a failure")
		}
		for _, marker := range markers {
			if strings.Contains(err.Error(), marker) {
				t.Errorf("the error holds the coordinate %s: %q", marker, err.Error())
			}
		}
	}

	t.Run("a refused connection", func(t *testing.T) {
		f := newFake(t)
		s := f.service(&recordingLogger{})
		refuse(s)

		got := threeDays(context.Background(), s, markerLat, markerLon)
		wantDaysFailure(t, got, ErrUnavailable)
		noMarker(t, got.err)
	})

	t.Run("a hang", func(t *testing.T) {
		f := newFake(t)
		f.handle("forecast", blockUntilGone)
		s := f.service(&recordingLogger{})

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := startThreeDays(ctx, s, markerLat, markerLon)

		f.waitArrived(1)
		query := f.seen("forecast")[0]
		if query.Get("latitude") != "12.345678" || query.Get("longitude") != "-98.765432" {
			t.Errorf("the coordinates arrived as %q, %q, want the markers", query.Get("latitude"), query.Get("longitude"))
		}
		cancel()

		got := await(t, done, "the cancelled call")
		wantDaysFailure(t, got, context.Canceled)
		noMarker(t, got.err)
	})

	t.Run("the client's own timeout", func(t *testing.T) {
		f := newFake(t)
		s := f.service(&recordingLogger{})
		var transport error
		s.fetch = func(ctx context.Context, u string, maxBytes int64) (int, []byte, error) {
			status, body, err := timedOutFetch(ctx, u, maxBytes)
			transport = err
			return status, body, err
		}

		got := threeDays(context.Background(), s, markerLat, markerLon)
		for _, marker := range markers {
			if transport == nil || !strings.Contains(transport.Error(), marker) {
				t.Fatalf("the transport error does not hold %s, so the case proves nothing: %v", marker, transport)
			}
		}
		wantDaysFailure(t, got, ErrUnavailable)
		noMarker(t, got.err)
	})
}
