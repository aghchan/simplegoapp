package auth

import (
	"strings"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	"github.com/aghchan/simplegoapp/pkg/logger"
)

func TestW10WebConfig(t *testing.T) {
	iss := authtest.NewIssuer(t)
	tests := []struct {
		name   string
		change map[string]interface{}
		drop   string
		want   string
	}{
		{name: "no api key", drop: "auth_api_key", want: "auth: auth_api_key must be set with auth_client_id"},
		{name: "empty api key", change: map[string]interface{}{"auth_api_key": ""}, want: "auth: auth_api_key must be set with auth_client_id"},
		{name: "no web secret", drop: "auth_web_secret", want: "auth: auth_web_secret must be set with auth_client_id"},
		{name: "neither", drop: "auth_api_key auth_web_secret", want: "auth: auth_api_key must be set with auth_client_id"},
		{name: "31-byte secret", change: map[string]interface{}{"auth_web_secret": testWebSecret[:31]}, want: "auth: auth_web_secret must be at least 32 bytes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ENV", "")
			config := webConfig(iss, "")
			for _, k := range strings.Fields(tt.drop) {
				delete(config, k)
			}
			for k, v := range tt.change {
				config[k] = v
			}
			got := panicMessage(t, func() { NewService(config, logger.NewService(), nil) })
			if got != tt.want {
				t.Fatalf("panic = %v, want %q", got, tt.want)
			}
		})
	}

	t.Run("32-byte secret starts", func(t *testing.T) {
		t.Setenv("ENV", "")
		var s settings
		if got := panicMessage(t, func() { s = readConfig(webConfig(iss, "")) }); got != nil {
			t.Fatalf("unexpected panic: %v", got)
		}
		if len(s.webKey) != 32 || s.clientID != "client_TEST" || s.apiKey != "MARKER-apikey" {
			t.Fatalf("settings = webKey %d bytes, clientID %q, apiKey %q", len(s.webKey), s.clientID, s.apiKey)
		}
	})

	production := func() map[string]interface{} {
		config := baseConfig()
		config["auth_client_id"] = "client_TEST"
		config["auth_api_key"] = "MARKER-apikey"
		config["auth_web_secret"] = testWebSecret
		return config
	}

	t.Run("production http base URL", func(t *testing.T) {
		t.Setenv("ENV", "PRODUCTION")
		config := production()
		config["auth_workos_base_url"] = "http://workos.example"
		const want = "auth: in production auth_workos_base_url must start with https://"
		if got := panicMessage(t, func() { readConfig(config) }); got != want {
			t.Fatalf("panic = %v, want %q", got, want)
		}
	})

	t.Run("production declared but empty base URL", func(t *testing.T) {
		t.Setenv("ENV", "PRODUCTION")
		config := production()
		config["auth_workos_base_url"] = ""
		var s settings
		if got := panicMessage(t, func() { s = readConfig(config) }); got != nil {
			t.Fatalf("unexpected panic: %v", got)
		}
		if s.workosBaseURL != "https://api.workos.com" {
			t.Fatalf("workosBaseURL = %q, want https://api.workos.com", s.workosBaseURL)
		}
	})

	t.Run("off", func(t *testing.T) {
		t.Setenv("ENV", "")
		config := iss.Config(testResource)
		config["auth_web_secret"] = "short"
		var s settings
		if got := panicMessage(t, func() { s = readConfig(config) }); got != nil {
			t.Fatalf("unexpected panic: %v", got)
		}
		if s.webKey != nil {
			t.Fatalf("webKey = %x, want nil", s.webKey)
		}
	})
}

func TestWebRedirectURI(t *testing.T) {
	tests := []struct{ resource, want string }{
		{"https://a.example:8443/v1/mcp", "https://a.example:8443/auth/web/callback"},
		{"https://a.example", "https://a.example/auth/web/callback"},
	}
	for _, tt := range tests {
		t.Run(tt.resource, func(t *testing.T) {
			t.Setenv("ENV", "")
			config := baseConfig()
			config["auth_resource"] = tt.resource
			config["auth_client_id"] = "client_TEST"
			config["auth_api_key"] = "MARKER-apikey"
			config["auth_web_secret"] = testWebSecret
			if got := readConfig(config).redirectURI; got != tt.want {
				t.Fatalf("redirectURI = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestN8RedirectAddress(t *testing.T) {
	iss := authtest.NewIssuer(t)
	const refused = "auth: auth_app_redirect_uri must be a URL of the phone app's own scheme with no ? or #, at most 200 bytes"
	longest := "exp://a.example/" + strings.Repeat("p", 184)

	bad := []string{
		"http://a.example/x", "https://a.example/x", "HTTPS://a.example/x",
		"javascript:alert(1)", "data:text/plain,x", "file:///x", "about:blank",
		"exp://a.example/x?a=b", "exp://a.example/x?", "exp://a.example/x#f", "exp://a.example/x#",
		"a.example/x", "/x", "127.0.0.1:8081/x", "EXP://a.example/x",
		strings.Repeat("s", 33) + "://a.example/x",
		"exp://a.example:port/x",
		longest + "p",
	}
	for _, value := range bad {
		t.Run("refused "+value, func(t *testing.T) {
			t.Setenv("ENV", "")
			config := webConfig(iss, "")
			config["auth_app_redirect_uri"] = value
			if got := panicMessage(t, func() { readConfig(config) }); got != refused {
				t.Fatalf("panic = %v, want %q", got, refused)
			}
		})
	}

	t.Run("refused with web sign-in off", func(t *testing.T) {
		t.Setenv("ENV", "")
		config := baseConfig()
		config["auth_app_redirect_uri"] = "https://a.example/x"
		if got := panicMessage(t, func() { readConfig(config) }); got != refused {
			t.Fatalf("panic = %v, want %q", got, refused)
		}
	})

	good := []string{
		longest,
		"exp://192.0.2.1:8081/--/signed-in",
		"myapp://signed-in",
		strings.Repeat("s", 32) + "://a.example/x",
		"",
	}
	for _, value := range good {
		t.Run("starts "+value, func(t *testing.T) {
			t.Setenv("ENV", "")
			config := webConfig(iss, "")
			config["auth_app_redirect_uri"] = value
			if got := readConfig(config).appRedirect; got != value {
				t.Fatalf("appRedirect = %q, want %q", got, value)
			}
		})
	}

	t.Run("key absent", func(t *testing.T) {
		t.Setenv("ENV", "")
		config := webConfig(iss, "")
		config["auth_resource"] = "https://a.example:8443/v1/mcp"
		s := readConfig(config)
		if s.appRedirect != "" {
			t.Fatalf("appRedirect = %q, want none", s.appRedirect)
		}
		if want := "https://a.example:8443/auth/app/callback"; s.appCallback != want {
			t.Fatalf("appCallback = %q, want %q", s.appCallback, want)
		}
	})
}
