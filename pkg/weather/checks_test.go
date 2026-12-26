package weather

import (
	"context"
	"math"
	"testing"
	"time"
)

// newChecksFake is a fake that answers every Days request 500, so a call that
// passes the checks gives ErrUnavailable after at least one request.
func newChecksFake(t *testing.T) *fake {
	t.Helper()

	f := newFake(t)
	f.handle("forecast", status(500))
	f.handle("archive", status(500))

	return f
}

// wantAccepted checks that Days sends a request for this input.
func wantAccepted(t *testing.T, f *fake, s *service, latitude, longitude float64, from, to string) {
	t.Helper()

	before := f.total()
	days, err := s.Days(context.Background(), latitude, longitude, from, to)
	if days != nil || err != ErrUnavailable {
		t.Errorf("Days(%v, %v, %q, %q) = %v, %v, want nil, ErrUnavailable", latitude, longitude, from, to, days, err)
	}
	if f.total() == before {
		t.Errorf("Days(%v, %v, %q, %q) sent no request, want at least one", latitude, longitude, from, to)
	}
}

// wantRefused checks that Days gives ErrInvalid for this input and sends
// nothing.
func wantRefused(t *testing.T, f *fake, s *service, latitude, longitude float64, from, to string) {
	t.Helper()

	before := f.total()
	days, err := s.Days(context.Background(), latitude, longitude, from, to)
	if days != nil || err != ErrInvalid {
		t.Errorf("Days(%v, %v, %q, %q) = %v, %v, want nil, ErrInvalid", latitude, longitude, from, to, days, err)
	}
	if got := f.total() - before; got != 0 {
		t.Errorf("Days(%v, %v, %q, %q) sent %d requests, want 0", latitude, longitude, from, to, got)
	}
}

func TestF5AtTheLimit(t *testing.T) {
	f := newChecksFake(t)
	s := f.service(&recordingLogger{})

	cases := []struct {
		name                string
		latitude, longitude float64
		from, to            string
	}{
		{"14 days", testLat, testLon, "2026-11-27", "2026-12-10"},
		{"yesterday", testLat, testLon, "2026-11-26", "2026-11-26"},
		{"one day", testLat, testLon, "2026-12-01", "2026-12-01"},
		{"latitude 90, longitude -180", 90, -180, "2026-11-27", "2026-11-27"},
		{"latitude -90, longitude 180", -90, 180, "2026-11-27", "2026-11-27"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wantAccepted(t, f, s, c.latitude, c.longitude, c.from, c.to)
		})
	}
}

func TestF5OnePast(t *testing.T) {
	f := newChecksFake(t)
	s := f.service(&recordingLogger{})

	cases := []struct {
		name                string
		latitude, longitude float64
		from, to            string
	}{
		{"15 days", testLat, testLon, "2026-11-27", "2026-12-11"},
		{"two days ago", testLat, testLon, "2026-11-25", "2026-11-25"},
		{"two years and a day ahead", testLat, testLon, "2028-11-28", "2028-11-28"},
		{"from after to", testLat, testLon, "2026-12-02", "2026-12-01"},
		{"latitude 90.01", 90.01, testLon, "2026-11-27", "2026-11-27"},
		{"latitude -90.01", -90.01, testLon, "2026-11-27", "2026-11-27"},
		{"longitude 180.01", testLat, 180.01, "2026-11-27", "2026-11-27"},
		{"longitude -180.01", testLat, -180.01, "2026-11-27", "2026-11-27"},
		{"latitude NaN", math.NaN(), testLon, "2026-11-27", "2026-11-27"},
		{"latitude +Inf", math.Inf(1), testLon, "2026-11-27", "2026-11-27"},
		{"longitude -Inf", testLat, math.Inf(-1), "2026-11-27", "2026-11-27"},
		{"longitude NaN", testLat, math.NaN(), "2026-11-27", "2026-11-27"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wantRefused(t, f, s, c.latitude, c.longitude, c.from, c.to)
		})
	}
}

func TestF5Dates(t *testing.T) {
	f := newChecksFake(t)
	s := f.service(&recordingLogger{})

	const good = "2026-12-01"
	for _, bad := range []string{
		"2026-02-30",
		"2026-1-5",
		"",
		"2026-12-01T00:00:00Z",
		" 2026-12-01",
		"2026-12-01 ",
		"2026 12 01",
	} {
		t.Run("from "+bad, func(t *testing.T) {
			wantRefused(t, f, s, testLat, testLon, bad, good)
		})
		t.Run("to "+bad, func(t *testing.T) {
			wantRefused(t, f, s, testLat, testLon, good, bad)
		})
	}

	// In range and in order, were it a real date.
	t.Run("29 February of a common year", func(t *testing.T) {
		wantRefused(t, f, s, testLat, testLon, "2027-02-28", "2027-02-29")
	})
}

func TestF5TodayIsTheUTCDate(t *testing.T) {
	// Both clocks read 2026-11-27 in UTC.
	clocks := []struct {
		name string
		now  time.Time
	}{
		{"ahead of UTC", time.Date(2026, 11, 28, 5, 0, 0, 0, time.FixedZone("ahead", 14*60*60))},
		{"behind UTC", time.Date(2026, 11, 26, 20, 0, 0, 0, time.FixedZone("behind", -10*60*60))},
	}

	for _, c := range clocks {
		t.Run(c.name, func(t *testing.T) {
			f := newChecksFake(t)
			s := f.service(&recordingLogger{})
			s.now = func() time.Time { return c.now }

			wantAccepted(t, f, s, testLat, testLon, "2026-11-26", "2026-11-26")
			wantRefused(t, f, s, testLat, testLon, "2026-11-25", "2026-11-25")
		})
	}
}
