package decide

import (
	"math"
	"os"
	"reflect"
	"strings"
	"time"
)

const (
	defaultBaseURL = "https://openrouter.ai/api/alpha/decisions"
	defaultTimeout = 10 * time.Second
	maxTimeout     = 300 // seconds
)

type settings struct {
	apiKey, model, baseURL string
	timeout                time.Duration
}

// readConfig reads the decide_ keys from the app's flat config map and panics,
// naming the key, on a value NewService cannot run with. An absent key reads
// as empty, and an empty decide_base_url or a zero decide_timeout_seconds
// means its default. No panic text holds a value: one of them is the key.
func readConfig(config map[string]interface{}) settings {
	model := readString(config, "decide_model")
	if model == "" {
		panic("decide: decide_model must be set")
	}

	apiKey := readString(config, "decide_api_key")
	if apiKey == "" {
		panic("decide: decide_api_key must be set")
	}

	baseURL := readString(config, "decide_base_url")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}

	timeout := readTimeout(config)

	if os.Getenv("ENV") == "PRODUCTION" && !strings.HasPrefix(baseURL, "https://") {
		panic("decide: in production decide_base_url must start with https://")
	}

	return settings{apiKey: apiKey, model: model, baseURL: baseURL, timeout: timeout}
}

func readString(config map[string]interface{}, key string) string {
	value := config[key]
	if value == nil {
		return ""
	}
	text, ok := value.(string)
	if !ok {
		panic("decide: " + key + " must be a string")
	}

	return text
}

// readTimeout accepts every integer and float kind, because the flat map
// holds whatever type the app's config struct declares for the field. Text is
// refused, "30" included.
func readTimeout(config map[string]interface{}) time.Duration {
	raw := config["decide_timeout_seconds"]
	if raw == nil {
		return defaultTimeout
	}

	var seconds float64
	switch value := reflect.ValueOf(raw); {
	case value.CanInt():
		seconds = float64(value.Int())
	case value.CanUint():
		seconds = float64(value.Uint())
	case value.CanFloat():
		seconds = value.Float()
	default:
		panic("decide: decide_timeout_seconds must be a number")
	}

	if math.IsNaN(seconds) || seconds < 0 || seconds > maxTimeout {
		panic("decide: decide_timeout_seconds must be between 0 and 300")
	}
	if seconds == 0 {
		return defaultTimeout
	}

	return time.Duration(math.Round(seconds * float64(time.Second)))
}
