package weather

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/pagectx"
)

// keys is the line's keys, sorted.
func keys(line logLine) []string {
	var keys []string
	for key := range line.kv {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	return keys
}

// nextLine checks that log holds exactly one line more than before, at level
// with msg and exactly wantKeys, and returns it. The call it is about started
// after start.
func nextLine(t *testing.T, log *recordingLogger, before int, start time.Time, level, msg string, wantKeys ...string) logLine {
	t.Helper()

	most := time.Since(start).Milliseconds()
	lines := log.all()
	if len(lines) != before+1 {
		t.Fatalf("%d lines, want %d: %v", len(lines), before+1, lines)
	}
	line := lines[before]
	if line.level != level || line.msg != msg {
		t.Errorf("line = %s %q, want %s %q", line.level, line.msg, level, msg)
	}
	if got := keys(line); !slices.Equal(got, wantKeys) {
		t.Errorf("keys = %v, want exactly %v", got, wantKeys)
	}
	if took, ok := line.kv["duration_ms"].(int64); !ok || took < 0 || took > most {
		t.Errorf("duration_ms = %#v, want an int64 from 0 to %d", line.kv["duration_ms"], most)
	}

	return line
}

// wantValue checks one value of a line, its type included.
func wantValue(t *testing.T, line logLine, key string, want interface{}) {
	t.Helper()

	if got := line.kv[key]; got != want {
		t.Errorf("%s = %#v, want %#v", key, got, want)
	}
}

func TestF7LogLine(t *testing.T) {
	t.Run("one line a call", func(t *testing.T) {
		f := newFake(t)
		// Held, so a duration that is not measured shows.
		f.handle("search", func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(settle)
			f.file(w, "search/lisbon.json")
		})
		f.dir("cross")
		log := &recordingLogger{}
		s := f.service(log)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		start := time.Now()
		if _, err := s.FindPlace(ctx, "Lisbon"); err != nil {
			t.Fatalf("FindPlace: err = %v, want nil", err)
		}
		line := nextLine(t, log, 0, start, "info", "weather call", "call", "duration_ms")
		wantValue(t, line, "call", "find_place")
		held := settle.Milliseconds()
		if took, _ := line.kv["duration_ms"].(int64); took < held {
			t.Errorf("duration_ms = %d, want at least the %d the answer was held", took, held)
		}

		start = time.Now()
		wantDays(t, await(t, startCross(ctx, s), "the cross call"), crossDays)
		line = nextLine(t, log, 1, start, "info", "weather call", "call", "day_count", "duration_ms")
		wantValue(t, line, "call", "days")
		wantValue(t, line, "day_count", 4)

		f.handle("archive", status(http.StatusTooManyRequests))
		start = time.Now()
		wantDaysFailure(t, await(t, startCross(ctx, s), "the failed cross call"), ErrRateLimited)
		line = nextLine(t, log, 2, start, "error", "weather call failed", "call", "day_count", "duration_ms", "status")
		wantValue(t, line, "call", "days")
		wantValue(t, line, "day_count", 4)
		wantValue(t, line, "status", 429)
	})

	failed := func(t *testing.T, log *recordingLogger, start time.Time, status int) {
		t.Helper()
		line := nextLine(t, log, 0, start, "error", "weather call failed", "call", "duration_ms", "status")
		wantValue(t, line, "call", "find_place")
		wantValue(t, line, "status", status)
	}

	t.Run("a refused connection", func(t *testing.T) {
		f := newFake(t)
		log := &recordingLogger{}
		s := f.service(log)
		refuse(s)

		start := time.Now()
		places, err := s.FindPlace(context.Background(), "Lisbon")
		wantFailure(t, found{places, err}, ErrUnavailable)
		failed(t, log, start, 0)
	})

	t.Run("a 200 with a bad body", func(t *testing.T) {
		f := newFake(t)
		f.handle("search", answerWith([]byte(`[]`)))
		log := &recordingLogger{}
		s := f.service(log)

		start := time.Now()
		places, err := s.FindPlace(context.Background(), "Lisbon")
		wantFailure(t, found{places, err}, ErrBadResponse)
		failed(t, log, start, 200)
	})

	t.Run("the caller's cancel", func(t *testing.T) {
		f := newFake(t)
		f.handle("search", blockUntilGone)
		log := &recordingLogger{}
		s := f.service(log)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		start := time.Now()
		done := findPlace(ctx, s, "Lisbon")
		f.waitArrived(1)
		cancel()
		wantFailure(t, await(t, done, "the cancelled call"), context.Canceled)
		failed(t, log, start, 0)
	})

	// Every response parses, and the call fails only once they are joined.
	t.Run("a null in every year", func(t *testing.T) {
		f := newFake(t)
		bodies := map[string][]byte{}
		for _, year := range typical3Years {
			bodies[year] = edited(t, typical3File(year), setEntry("precipitation_sum", 1, nil))
		}
		serveTypical3(f, bodies)
		log := &recordingLogger{}
		s := f.service(log)

		start := time.Now()
		wantDaysFailure(t, typical3(s), ErrBadResponse)
		line := nextLine(t, log, 0, start, "error", "weather call failed", "call", "day_count", "duration_ms", "status")
		wantValue(t, line, "day_count", 3)
		wantValue(t, line, "status", 200)
	})

	t.Run("a refused call", func(t *testing.T) {
		f := newFake(t)
		log := &recordingLogger{}
		s := f.service(log)
		marked := pagectx.Mark(context.Background())

		_, err := s.FindPlace(context.Background(), "")
		if err != ErrInvalid {
			t.Errorf("FindPlace with no name: err = %v, want ErrInvalid", err)
		}
		_, err = s.Days(context.Background(), 91, testLon, "2026-11-27", "2026-11-29")
		if err != ErrInvalid {
			t.Errorf("Days at latitude 91: err = %v, want ErrInvalid", err)
		}
		_, err = s.FindPlace(marked, "Lisbon")
		if err != ErrFromPage {
			t.Errorf("marked FindPlace: err = %v, want ErrFromPage", err)
		}
		_, err = s.Days(marked, testLat, testLon, "2026-11-27", "2026-11-29")
		if err != ErrFromPage {
			t.Errorf("marked Days: err = %v, want ErrFromPage", err)
		}
		if lines := log.all(); len(lines) != 0 {
			t.Errorf("lines = %v, want none", lines)
		}
	})
}

func TestG1NoMarkers(t *testing.T) {
	const echo = markerEcho + " " + markerName + " 12.345678 -98.765432"
	const refusal = `{"error":true,"reason":"` + echo + `"}`

	// answerAll makes every kind of request answer h.
	answerAll := func(h http.HandlerFunc) func(f *fake, s *service) {
		return func(f *fake, s *service) {
			for _, kind := range []string{"search", "forecast", "archive"} {
				f.handle(kind, h)
			}
		}
	}
	refuseWith := func(code int) func(f *fake, s *service) {
		return answerAll(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
			io.WriteString(w, refusal)
		})
	}

	// crossEdited answers testdata/cross, with edit applied to the daily object
	// of every response of kind, which then holds the echo too.
	crossEdited := func(kind string, edit func(daily map[string]interface{})) func(f *fake, s *service) {
		return func(f *fake, s *service) {
			f.dir("cross")
			files, err := filepath.Glob("testdata/cross/" + kind + "_*.json")
			if err != nil || len(files) == 0 {
				f.t.Fatalf("%d %s files in testdata/cross: %v", len(files), kind, err)
			}
			bodies := map[string][]byte{}
			for _, file := range files {
				name := filepath.Base(file)
				bodies[name] = edited(f.t, "cross/"+name, func(daily map[string]interface{}) {
					edit(daily)
					daily["reason"] = echo
				})
			}
			f.handle(kind, func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query()
				w.Write(bodies[kind+"_"+query.Get("start_date")+"_"+query.Get("end_date")+".json"])
			})
		}
	}

	marked := pagectx.Mark(context.Background())
	type row struct {
		name     string
		set      func(f *fake, s *service)
		want     error
		ctx      context.Context // nil for an unmarked one
		place    string          // "" for markerName
		from     string          // "" for the cross call's first date
		cancel   bool            // the caller cancels once the requests have arrived
		waiting  bool            // every place is taken, and the caller cancels the waiting call
		refused  bool            // no request is sent and no line is logged
		daysOnly bool            // the row is about a daily response, which FindPlace has none of
	}
	cases := []row{
		{name: "success", set: func(f *fake, s *service) {
			f.handle("search", answerWith([]byte(
				`{"results":[{"name":"`+markerEcho+`","latitude":12.345678,"longitude":-98.765432}]}`)))
			f.dir("cross")
		}},
		{name: "429", set: refuseWith(429), want: ErrRateLimited},
		{name: "400", set: refuseWith(400), want: ErrBadResponse},
		{name: "500", set: refuseWith(500), want: ErrUnavailable},
		{name: "503", set: refuseWith(503), want: ErrUnavailable},
		{name: "302", set: answerAll(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "/v1/redirected?reason="+url.QueryEscape(echo))
			w.WriteHeader(http.StatusFound)
		}), want: ErrBadResponse},
		{name: "a 200 that is not JSON", set: answerAll(answerWith([]byte(echo))), want: ErrBadResponse},
		{name: "a 200 of the wrong shape", set: func(f *fake, s *service) {
			f.handle("search", answerWith([]byte(`{"results":"`+markerEcho+`"}`)))
			f.handle("forecast", answerWith([]byte(`{"daily":"`+markerEcho+`"}`)))
			f.handle("archive", answerWith([]byte(`{"daily":"`+markerEcho+`"}`)))
		}, want: ErrBadResponse},
		{name: "a 200 that is an array", set: answerAll(answerWith([]byte(`["` + echo + `"]`))), want: ErrBadResponse},
		{name: "a 200 that is null", set: answerAll(answerWith([]byte(`null`))), want: ErrBadResponse},
		{name: "a body one byte too long", set: answerAll(answerWith(
			[]byte(refusal + strings.Repeat(" ", 262145-len(refusal))))), want: ErrUnavailable},
		{name: "a body cut short", set: answerAll(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "1000")
			io.WriteString(w, refusal)
		}), want: ErrUnavailable},
		{name: "a refused connection", set: func(f *fake, s *service) { refuse(s) }, want: ErrUnavailable},
		{name: "the client's own timeout", set: func(f *fake, s *service) { s.fetch = timedOutFetch }, want: ErrUnavailable},
		{name: "the caller's cancel", set: answerAll(blockUntilGone), cancel: true, want: context.Canceled},
		{name: "the caller's cancel, waiting for a place", waiting: true, want: context.Canceled},
		{name: "invalid input", place: markerName + strings.Repeat("x", 200), from: "x", refused: true, want: ErrInvalid},
		{name: "a page's context", ctx: marked, refused: true, want: ErrFromPage},
		{name: "a forecast null", set: crossEdited("forecast", setEntry("temperature_2m_max", 0, nil)),
			daysOnly: true, want: ErrBadResponse},
		// Every response parses, and the call fails only once they are joined.
		{name: "a null in every year", set: crossEdited("archive", setEntry("precipitation_sum", 1, nil)),
			daysOnly: true, want: ErrBadResponse},
		{name: "forecast dates out of order", set: crossEdited("forecast", func(daily map[string]interface{}) {
			slices.Reverse(daily["time"].([]interface{}))
		}), daysOnly: true, want: ErrBadResponse},
	}
	shapes := []struct {
		name string
		edit func(daily map[string]interface{})
	}{
		{"every array one longer", func(daily map[string]interface{}) {
			for key := range daily {
				lengthen(daily, key)
			}
		}},
		{"unequal arrays", func(daily map[string]interface{}) { lengthen(daily, "wind_speed_10m_max") }},
		{"no time", func(daily map[string]interface{}) { delete(daily, "time") }},
		{"no temperature_2m_min", func(daily map[string]interface{}) { delete(daily, "temperature_2m_min") }},
		{"a string for a number", setEntry("temperature_2m_max", 0, echo)},
		{"an unasked date", setEntry("time", 0, echo)},
		{"a date twice", func(daily map[string]interface{}) {
			dates := daily["time"].([]interface{})
			dates[1] = dates[0]
		}},
	}
	for _, kind := range []string{"forecast", "archive"} {
		cases = append(cases, row{name: kind + ": no daily", set: func(f *fake, s *service) {
			f.dir("cross")
			f.handle(kind, answerWith([]byte(refusal)))
		}, daysOnly: true, want: ErrBadResponse})
		for _, shape := range shapes {
			cases = append(cases, row{name: kind + ": " + shape.name, set: crossEdited(kind, shape.edit),
				daysOnly: true, want: ErrBadResponse})
		}
	}

	for _, c := range cases {
		// run makes one call on a fresh fake and logger. requests is how many
		// the call sends when none of them fails.
		run := func(t *testing.T, requests int, call func(ctx context.Context, s *service) error) {
			f := newFake(t)
			log := &recordingLogger{}
			s := f.service(log)
			if c.set != nil {
				c.set(f, s)
			}
			if c.waiting {
				for i := 0; i < placeCount; i++ {
					s.places <- struct{}{}
				}
			}
			parent := c.ctx
			if parent == nil {
				parent = context.Background()
			}
			ctx, cancel := context.WithCancel(parent)
			defer cancel()

			done := make(chan error, 1)
			go func() { done <- call(ctx, s) }()
			if c.cancel {
				f.waitArrived(requests)
				cancel()
			}
			if c.waiting {
				time.Sleep(settle)
				cancel()
			}
			err := await(t, done, "the call")
			if err != c.want {
				t.Errorf("err = %v, want %v itself", err, c.want)
			}

			lines := 1
			if c.refused {
				lines = 0
			}
			if got := len(log.all()); got != lines {
				t.Errorf("%d lines, want %d", got, lines)
			}

			texts := map[string]string{"the log": log.text()}
			if err != nil {
				texts["the error"] = err.Error()
			}
			for where, text := range texts {
				for _, marker := range []string{markerName, "12.345678", "98.765432", markerEcho} {
					if strings.Contains(text, marker) {
						t.Errorf("%s holds %q: %s", where, marker, text)
					}
				}
			}
		}

		if !c.daysOnly {
			t.Run(c.name+"/FindPlace", func(t *testing.T) {
				place := c.place
				if place == "" {
					place = markerName
				}
				run(t, 1, func(ctx context.Context, s *service) error {
					_, err := s.FindPlace(ctx, place)
					return err
				})
			})
		}
		t.Run(c.name+"/Days", func(t *testing.T) {
			from := c.from
			if from == "" {
				from = "2026-12-10"
			}
			run(t, 6, func(ctx context.Context, s *service) error {
				_, err := s.Days(ctx, markerLat, markerLon, from, "2026-12-13")
				return err
			})
		})
	}
}
