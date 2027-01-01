package weather

import (
	"fmt"
	"os"
	"testing"
	"time"
)

type urlKey struct {
	key      string
	fallback string
	field    func(*service) string
}

var urlKeys = []urlKey{
	{"weather_forecast_url", "https://api.open-meteo.com/v1/forecast", func(s *service) string { return s.forecastURL }},
	{"weather_archive_url", "https://archive-api.open-meteo.com/v1/archive", func(s *service) string { return s.archiveURL }},
	{"weather_geocoding_url", "https://geocoding-api.open-meteo.com/v1/search", func(s *service) string { return s.geocodingURL }},
}

// panicText runs f and returns what it panicked with, or "" when it returned.
func panicText(f func()) (text string) {
	defer func() {
		if r := recover(); r != nil {
			text = fmt.Sprint(r)
		}
	}()
	f()

	return ""
}

// unsetEnv leaves ENV unset for the rest of the test, and restores it after.
func unsetEnv(t *testing.T) {
	t.Helper()
	t.Setenv("ENV", "x")
	if err := os.Unsetenv("ENV"); err != nil {
		t.Fatalf("unset ENV: %v", err)
	}
}

// checkURLs builds a service from config and requires each URL field to hold
// want's value for its key, or that key's default.
func checkURLs(t *testing.T, config map[string]interface{}, want map[string]string) {
	t.Helper()

	var s *service
	if text := panicText(func() { s = NewService(config, &recordingLogger{}).(*service) }); text != "" {
		t.Errorf("config %v: panic %q, want none", config, text)
		return
	}
	for _, k := range urlKeys {
		expected, ok := want[k.key]
		if !ok {
			expected = k.fallback
		}
		if got := k.field(s); got != expected {
			t.Errorf("config %v: %s read back %q, want %q", config, k.key, got, expected)
		}
	}
}

func TestF8Defaults(t *testing.T) {
	unsetEnv(t)

	checkURLs(t, nil, nil)
	checkURLs(t, map[string]interface{}{}, nil)

	// Every other test sets its own clock.
	s := NewService(nil, &recordingLogger{}).(*service)
	before := time.Now()
	now := s.now()
	if after := time.Now(); now.Before(before) || now.After(after) {
		t.Errorf("the service's clock read %v, want from %v to %v", now, before, after)
	}

	for _, k := range urlKeys {
		for _, zero := range []interface{}{nil, "", 0, 0.0, false} {
			checkURLs(t, map[string]interface{}{k.key: zero}, nil)
		}

		const local = "http://127.0.0.1:9/x"
		checkURLs(t, map[string]interface{}{k.key: local}, map[string]string{k.key: local})
	}
}

func TestF8NonStringPanics(t *testing.T) {
	for _, env := range []string{"", "PRODUCTION"} {
		t.Run("ENV="+env, func(t *testing.T) {
			t.Setenv("ENV", env)

			for _, k := range urlKeys {
				for _, value := range []interface{}{5, true, 1.5} {
					want := "weather: " + k.key + " must be a string"
					got := panicText(func() { NewService(map[string]interface{}{k.key: value}, &recordingLogger{}) })
					if got != want {
						t.Errorf("%s = %v: panic %q, want %q", k.key, value, got, want)
					}
				}
			}
		})
	}
}

func TestF8ProductionNeedsHTTPS(t *testing.T) {
	t.Setenv("ENV", "PRODUCTION")

	for _, k := range urlKeys {
		for _, value := range []string{"http://api.example/x", "HTTPS://api.example/x"} {
			want := "weather: in production " + k.key + " must start with https://"
			got := panicText(func() { NewService(map[string]interface{}{k.key: value}, &recordingLogger{}) })
			if got != want {
				t.Errorf("%s = %q: panic %q, want %q", k.key, value, got, want)
			}
		}
	}

	const secure = "https://api.example/x"
	config := map[string]interface{}{}
	want := map[string]string{}
	for _, k := range urlKeys {
		config[k.key] = secure
		want[k.key] = secure
	}
	checkURLs(t, config, want)

	checkURLs(t, map[string]interface{}{}, nil)
}

func TestF8HTTPOutsideProduction(t *testing.T) {
	const local = "http://127.0.0.1:9/x"

	accepted := func(t *testing.T) {
		for _, k := range urlKeys {
			checkURLs(t, map[string]interface{}{k.key: local}, map[string]string{k.key: local})
		}
	}

	t.Run("ENV unset", func(t *testing.T) {
		unsetEnv(t)
		accepted(t)
	})
	for _, env := range []string{"", "DEVELOPMENT", "production"} {
		t.Run("ENV="+env, func(t *testing.T) {
			t.Setenv("ENV", env)
			accepted(t)
		})
	}
}
