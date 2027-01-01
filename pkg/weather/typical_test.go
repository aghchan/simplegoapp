package weather

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"testing"
)

// typical3Days is what typical3 returns for testdata/typical3.
var typical3Days = []Day{
	{Date: "2027-01-26", Source: "typical", HighC: 10.2, LowC: 2.2, RainMM: 1.5, RainChance: 60, WindKPH: 20},
	{Date: "2027-01-27", Source: "typical", HighC: 11, LowC: 2.5, RainMM: 1, RainChance: 40, WindKPH: 19},
	{Date: "2027-01-28", Source: "typical", HighC: 11.7, LowC: 1.1, RainMM: 3.65, RainChance: 40, WindKPH: 23},
}

// typical3Years are the years of testdata/typical3, in shift order.
var typical3Years = []string{"2026", "2025", "2024", "2023", "2022"}

// typical3 asks for the three days of testdata/typical3.
func typical3(s *service) answer {
	days, err := s.Days(context.Background(), testLat, testLon, "2027-01-26", "2027-01-28")

	return answer{days, err}
}

// typical3File is one year's fixture.
func typical3File(year string) string {
	return "typical3/archive_" + year + "-01-26_" + year + "-01-28.json"
}

// serveTypical3 makes archive requests answer testdata/typical3, with the body
// in replaced for a year that has one there.
func serveTypical3(f *fake, replaced map[string][]byte) {
	f.handle("archive", func(w http.ResponseWriter, r *http.Request) {
		year := r.URL.Query().Get("start_date")[:4]
		if body, ok := replaced[year]; ok {
			w.Write(body)
			return
		}
		f.file(w, typical3File(year))
	})
}

// setEntry is an edit that sets one entry of one daily array.
func setEntry(key string, index int, value interface{}) func(daily map[string]interface{}) {
	return func(daily map[string]interface{}) { daily[key].([]interface{})[index] = value }
}

// lengthen gives one daily array its last entry a second time.
func lengthen(daily map[string]interface{}, key string) {
	entries := daily[key].([]interface{})
	daily[key] = append(entries, entries[len(entries)-1])
}

// wantDays checks a Days call that succeeds.
func wantDays(t *testing.T, got answer, want []Day) {
	t.Helper()

	if got.err != nil {
		t.Fatalf("err = %v, want nil", got.err)
	}
	if !reflect.DeepEqual(got.days, want) {
		t.Errorf("days = %+v, want %+v", got.days, want)
	}
}

func TestF3SixtyDaysOut(t *testing.T) {
	f := newFake(t)
	f.dir("typical3")
	s := f.service(&recordingLogger{})

	wantDays(t, typical3(s), typical3Days)

	if got := len(f.seen("forecast")); got != 0 {
		t.Errorf("%d forecast requests, want 0", got)
	}
	queries := f.seen("archive")
	if len(queries) != 5 {
		t.Fatalf("%d archive requests, want 5", len(queries))
	}
	slices.SortFunc(queries, func(a, b url.Values) int {
		if a.Get("start_date") > b.Get("start_date") {
			return -1
		}
		return 1
	})
	for i, query := range queries {
		year := strconv.Itoa(2026 - i)
		want := url.Values{
			"latitude":   {"38.7223"},
			"longitude":  {"-9.1393"},
			"start_date": {year + "-01-26"},
			"end_date":   {year + "-01-28"},
			"timezone":   {"auto"},
			"daily":      {"temperature_2m_max,temperature_2m_min,precipitation_sum,wind_speed_10m_max"},
		}
		if !reflect.DeepEqual(query, want) {
			t.Errorf("request %d: query = %v, want %v", i, query, want)
		}
	}
}

func TestF3RequestSpans(t *testing.T) {
	cases := []struct {
		from, to string
		want     []string
	}{
		// Shift 1 ends exactly 7 days before today.
		{"2027-11-14", "2027-11-20", []string{
			"2026-11-14..2026-11-20", "2025-11-14..2025-11-20", "2024-11-14..2024-11-20",
			"2023-11-14..2023-11-20", "2022-11-14..2022-11-20",
		}},
		{"2027-11-15", "2027-11-21", []string{
			"2025-11-15..2025-11-21", "2024-11-15..2024-11-21", "2023-11-15..2023-11-21",
			"2022-11-15..2022-11-21", "2021-11-15..2021-11-21",
		}},
		{"2028-11-21", "2028-11-27", []string{
			"2025-11-21..2025-11-27", "2024-11-21..2024-11-27", "2023-11-21..2023-11-27",
			"2022-11-21..2022-11-27", "2021-11-21..2021-11-27",
		}},
		{"2026-12-28", "2027-01-03", []string{
			"2025-12-28..2026-01-03", "2024-12-28..2025-01-03", "2023-12-28..2024-01-03",
			"2022-12-28..2023-01-03", "2021-12-28..2022-01-03",
		}},
		// Shift 1 would end in 2027.
		{"2028-02-28", "2028-03-01", []string{
			"2026-02-28..2026-03-01", "2025-02-28..2025-03-01", "2024-02-28..2024-03-01",
			"2023-02-28..2023-03-01", "2022-02-28..2022-03-01",
		}},
		{"2027-02-27", "2027-03-02", []string{
			"2026-02-27..2026-03-02", "2025-02-27..2025-03-02", "2024-02-27..2024-03-02",
			"2023-02-27..2023-03-02", "2022-02-27..2022-03-02",
		}},
		// 14 dates are 15 days in 2024, still one request.
		{"2027-02-20", "2027-03-05", []string{
			"2026-02-20..2026-03-05", "2025-02-20..2025-03-05", "2024-02-20..2024-03-05",
			"2023-02-20..2023-03-05", "2022-02-20..2022-03-05",
		}},
	}

	for _, c := range cases {
		t.Run(c.from+" to "+c.to, func(t *testing.T) {
			if got := sentSpans(t, c.from, c.to); !slices.Equal(got, c.want) {
				t.Errorf("spans = %v, want %v", got, c.want)
			}
		})
	}
}

// 29 February takes 28 February's values in a year without it: 1 March's
// would give a HighC of 25.2.
func TestF3LeapDayAsked(t *testing.T) {
	f := newFake(t)
	f.dir("leap2028")
	s := f.service(&recordingLogger{})

	days, err := s.Days(context.Background(), testLat, testLon, "2028-02-28", "2028-03-01")
	wantDays(t, answer{days, err}, []Day{
		{Date: "2028-02-28", Source: "typical", HighC: 14, LowC: 6, RainMM: 0, RainChance: 0, WindKPH: 10},
		{Date: "2028-02-29", Source: "typical", HighC: 17.2, LowC: 9.2, RainMM: 1, RainChance: 20, WindKPH: 10},
		{Date: "2028-03-01", Source: "typical", HighC: 24, LowC: 16, RainMM: 0, RainChance: 0, WindKPH: 10},
	})
}

func TestF3LeapDayUnasked(t *testing.T) {
	f := newFake(t)
	f.dir("leap2027")
	s := f.service(&recordingLogger{})

	days, err := s.Days(context.Background(), testLat, testLon, "2027-02-27", "2027-03-02")
	wantDays(t, answer{days, err}, []Day{
		{Date: "2027-02-27", Source: "typical", HighC: 3, LowC: -7, RainMM: 0, RainChance: 0, WindKPH: 10},
		{Date: "2027-02-28", Source: "typical", HighC: 4, LowC: -6, RainMM: 0, RainChance: 0, WindKPH: 10},
		{Date: "2027-03-01", Source: "typical", HighC: 5, LowC: -5, RainMM: 0, RainChance: 0, WindKPH: 10},
		{Date: "2027-03-02", Source: "typical", HighC: 6, LowC: -4, RainMM: 0, RainChance: 0, WindKPH: 10},
	})
}

func TestF3ArchiveMatchedByDate(t *testing.T) {
	f := newFake(t)
	serveTypical3(f, map[string][]byte{
		"2024": edited(t, typical3File("2024"), func(daily map[string]interface{}) {
			for _, values := range daily {
				entries := values.([]interface{})
				entries[0], entries[2] = entries[2], entries[0]
			}
		}),
	})
	s := f.service(&recordingLogger{})

	wantDays(t, typical3(s), typical3Days)
}

func TestF5TwoYearsAhead(t *testing.T) {
	f := newChecksFake(t)
	s := f.service(&recordingLogger{})

	wantAccepted(t, f, s, testLat, testLon, "2028-11-27", "2028-11-27")
	if len(f.seen("archive")) == 0 {
		t.Errorf("no archive request, want at least one")
	}
}

func TestF7TypicalNulls(t *testing.T) {
	cases := []struct {
		name  string
		edit  func(daily map[string]interface{})
		highs []float64
	}{
		{"one date of one year", setEntry("temperature_2m_max", 0, nil), []float64{10.625, 11, 11.7}},
		{"every date of one year", func(daily map[string]interface{}) {
			daily["temperature_2m_max"] = []interface{}{nil, nil, nil}
		}, []float64{10.625, 11.125, 11.375}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t)
			serveTypical3(f, map[string][]byte{"2024": edited(t, typical3File("2024"), c.edit)})
			s := f.service(&recordingLogger{})

			want := slices.Clone(typical3Days)
			for i, high := range c.highs {
				want[i].HighC = high
			}
			wantDays(t, typical3(s), want)
		})
	}
}

func TestF7TypicalAllYearsNull(t *testing.T) {
	for _, variable := range []string{
		"temperature_2m_max", "temperature_2m_min", "precipitation_sum", "wind_speed_10m_max",
	} {
		t.Run(variable, func(t *testing.T) {
			f := newFake(t)
			bodies := map[string][]byte{}
			for _, year := range typical3Years {
				bodies[year] = edited(t, typical3File(year), setEntry(variable, 1, nil))
			}
			serveTypical3(f, bodies)
			s := f.service(&recordingLogger{})

			wantDaysFailure(t, typical3(s), ErrBadResponse)
		})
	}

	// The forecast's days are in hand when the typical ones fail.
	t.Run("across day 14", func(t *testing.T) {
		f := newFake(t)
		f.dir("cross")
		bodies := map[string][]byte{}
		for _, year := range []string{"2025", "2024", "2023", "2022", "2021"} {
			file := "cross/archive_" + year + "-12-12_" + year + "-12-13.json"
			bodies[year] = edited(t, file, setEntry("precipitation_sum", 1, nil))
		}
		f.handle("archive", func(w http.ResponseWriter, r *http.Request) {
			w.Write(bodies[r.URL.Query().Get("start_date")[:4]])
		})
		s := f.service(&recordingLogger{})

		wantDaysFailure(t, await(t, startCross(context.Background(), s), "the cross call"), ErrBadResponse)
	})
}

func TestF7RainChance(t *testing.T) {
	cases := []struct {
		name   string
		years  []string // whose precipitation_sum[day] becomes value
		day    int
		value  interface{}
		chance int
		rain   float64
	}{
		{"two wet of four", []string{"2025"}, 1, nil, 50, 1.0625},
		{"one wet of three", []string{"2023", "2022"}, 0, nil, 33, 2.5 / 3.0},
		{"two wet of three", []string{"2026", "2025"}, 0, nil, 67, 5.0 / 3.0},
		// 2023's 1.0 mm is the third wet year of typical3Days's 60.
		{"0.99 mm is dry", []string{"2023"}, 0, 0.99, 40, (0 + 2.5 + 0 + 0.99 + 4) / 5.0},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t)
			bodies := map[string][]byte{}
			for _, year := range c.years {
				bodies[year] = edited(t, typical3File(year), setEntry("precipitation_sum", c.day, c.value))
			}
			serveTypical3(f, bodies)
			s := f.service(&recordingLogger{})

			want := slices.Clone(typical3Days)
			want[c.day].RainChance = c.chance
			want[c.day].RainMM = c.rain
			wantDays(t, typical3(s), want)
		})
	}
}

func TestF7ArchiveShapes(t *testing.T) {
	remove := func(key string) func(daily map[string]interface{}) {
		return func(daily map[string]interface{}) { delete(daily, key) }
	}
	edit := func(apply func(daily map[string]interface{})) []byte {
		return edited(t, typical3File("2024"), apply)
	}

	cases := []struct {
		name string
		body []byte
	}{
		{"every array cut to two", edit(func(daily map[string]interface{}) {
			for key, values := range daily {
				daily[key] = values.([]interface{})[:2]
			}
		})},
		{"wind_speed_10m_max cut to two", edit(func(daily map[string]interface{}) {
			daily["wind_speed_10m_max"] = daily["wind_speed_10m_max"].([]interface{})[:2]
		})},
		{"every array one longer", edit(func(daily map[string]interface{}) {
			for key := range daily {
				lengthen(daily, key)
			}
		})},
		{"wind_speed_10m_max one longer", edit(func(daily map[string]interface{}) {
			lengthen(daily, "wind_speed_10m_max")
		})},
		{"no daily", []byte(`{}`)},
		{"no time", edit(remove("time"))},
		{"no temperature_2m_max", edit(remove("temperature_2m_max"))},
		{"no temperature_2m_min", edit(remove("temperature_2m_min"))},
		{"no precipitation_sum", edit(remove("precipitation_sum"))},
		{"no wind_speed_10m_max", edit(remove("wind_speed_10m_max"))},
		{"a temperature a string", edit(setEntry("temperature_2m_min", 2, "2.0"))},
		{"an unasked date", edit(setEntry("time", 1, "2024-02-01"))},
		{"a date twice", edit(setEntry("time", 1, "2024-01-26"))},
		{"body []", []byte(`[]`)},
		{"body null", []byte(`null`)},
		{"body <html>", []byte(`<html>`)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t)
			serveTypical3(f, map[string][]byte{"2024": c.body})
			s := f.service(&recordingLogger{})

			wantDaysFailure(t, typical3(s), ErrBadResponse)
		})
	}
}
