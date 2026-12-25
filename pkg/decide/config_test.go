package decide

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

// panicText returns what f panicked with, as text. It fails the test when f
// does not panic.
func panicText(t *testing.T, f func()) (text string) {
	t.Helper()

	defer func() {
		t.Helper()

		recovered := recover()
		if recovered == nil {
			t.Fatal("no panic")
		}
		text = fmt.Sprint(recovered)
	}()
	f()

	return ""
}

// good is the smallest config NewService accepts.
func good() map[string]interface{} {
	return map[string]interface{}{
		"decide_api_key": markerKey,
		"decide_model":   testModel,
	}
}

// drop marks a key that a case removes from good().
type drop struct{}

func changed(key string, value interface{}) map[string]interface{} {
	config := good()
	if _, remove := value.(drop); remove {
		delete(config, key)
	} else {
		config[key] = value
	}

	return config
}

func TestJ8PanicsNamingTheKey(t *testing.T) {
	const (
		notANumber = "decide: decide_timeout_seconds must be a number"
		outOfRange = "decide: decide_timeout_seconds must be between 0 and 300"
	)
	tests := []struct {
		name  string
		key   string
		value interface{}
		want  string
		not   string
	}{
		{name: "no model", key: "decide_model", value: drop{}, want: "decide: decide_model must be set"},
		{name: "empty model", key: "decide_model", value: "", want: "decide: decide_model must be set"},
		{name: "no key", key: "decide_api_key", value: drop{}, want: "decide: decide_api_key must be set"},
		{name: "empty key", key: "decide_api_key", value: "", want: "decide: decide_api_key must be set"},
		{name: "model not a string", key: "decide_model", value: 7, want: "decide: decide_model must be a string"},
		{name: "key not a string", key: "decide_api_key", value: 12345, want: "decide: decide_api_key must be a string", not: "12345"},
		{name: "base URL not a string", key: "decide_base_url", value: 7, want: "decide: decide_base_url must be a string"},
		{name: "timeout a string of digits", key: "decide_timeout_seconds", value: "30", want: notANumber},
		{name: "timeout a word", key: "decide_timeout_seconds", value: "abc", want: notANumber},
		{name: "timeout a bool", key: "decide_timeout_seconds", value: true, want: notANumber},
		{name: "timeout -1", key: "decide_timeout_seconds", value: -1, want: outOfRange},
		{name: "timeout -0.5", key: "decide_timeout_seconds", value: -0.5, want: outOfRange},
		{name: "timeout 301", key: "decide_timeout_seconds", value: 301, want: outOfRange},
		{name: "timeout 300.5", key: "decide_timeout_seconds", value: 300.5, want: outOfRange},
		{name: "timeout NaN", key: "decide_timeout_seconds", value: math.NaN(), want: outOfRange},
		{name: "timeout +Inf", key: "decide_timeout_seconds", value: math.Inf(1), want: outOfRange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := changed(tt.key, tt.value)

			got := panicText(t, func() { NewService(config, &recorder{}) })

			if got != tt.want {
				t.Errorf("panic = %q, want %q", got, tt.want)
			}
			if tt.not != "" && strings.Contains(got, tt.not) {
				t.Errorf("panic %q holds the value %q", got, tt.not)
			}
		})
	}
}

func TestJ8Defaults(t *testing.T) {
	tests := []struct {
		name   string
		config map[string]interface{}
	}{
		{name: "neither key", config: good()},
		{name: "timeout 0", config: changed("decide_timeout_seconds", 0)},
		{name: "timeout 0.0", config: changed("decide_timeout_seconds", 0.0)},
		{name: "empty base URL", config: changed("decide_base_url", "")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewService(tt.config, &recorder{}).(*service)

			if svc.timeout != 10*time.Second {
				t.Errorf("timeout = %v, want 10s", svc.timeout)
			}
			if svc.baseURL != "https://openrouter.ai/api/alpha/decisions" {
				t.Errorf("baseURL = %q, want https://openrouter.ai/api/alpha/decisions", svc.baseURL)
			}
		})
	}
}

func TestJ8TimeoutForms(t *testing.T) {
	tests := []struct {
		name  string
		value interface{}
		want  time.Duration
	}{
		{name: "2.5", value: 2.5, want: 2500 * time.Millisecond},
		{name: "30", value: 30, want: 30 * time.Second},
		{name: "int64(30)", value: int64(30), want: 30 * time.Second},
		{name: "float32(30)", value: float32(30), want: 30 * time.Second},
		{name: "300", value: 300, want: 300 * time.Second},
		{name: "300.0", value: 300.0, want: 300 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewService(changed("decide_timeout_seconds", tt.value), &recorder{}).(*service)

			if svc.timeout != tt.want {
				t.Errorf("timeout = %v, want %v", svc.timeout, tt.want)
			}
		})
	}
}

func TestJ8ProductionBaseURL(t *testing.T) {
	plain := changed("decide_base_url", "http://example.com/"+markerPath)

	t.Setenv("ENV", "PRODUCTION")

	got := panicText(t, func() { NewService(plain, &recorder{}) })
	if want := "decide: in production decide_base_url must start with https://"; got != want {
		t.Errorf("panic = %q, want %q", got, want)
	}
	if strings.Contains(got, markerPath) {
		t.Errorf("panic %q holds the URL's path", got)
	}

	secure := NewService(changed("decide_base_url", "https://example.com/x"), &recorder{}).(*service)
	if secure.baseURL != "https://example.com/x" {
		t.Errorf("baseURL = %q, want https://example.com/x", secure.baseURL)
	}
	unset := NewService(good(), &recorder{}).(*service)
	if unset.baseURL != defaultBaseURL {
		t.Errorf("baseURL = %q, want the default", unset.baseURL)
	}

	t.Setenv("ENV", "")

	outside := NewService(plain, &recorder{}).(*service)
	if outside.baseURL != "http://example.com/"+markerPath {
		t.Errorf("baseURL = %q, want the http URL as given", outside.baseURL)
	}
}
