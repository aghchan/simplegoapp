package auth

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	"github.com/aghchan/simplegoapp/pkg/logger"
)

func baseConfig() map[string]interface{} {
	return map[string]interface{}{
		"auth_provider": "workos",
		"auth_issuer":   "https://auth.example",
		"auth_resource": "https://a.example/mcp",
	}
}

func panicMessage(t *testing.T, f func()) (msg interface{}) {
	t.Helper()
	defer func() { msg = recover() }()
	f()
	return nil
}

func TestA13ConfigPanics(t *testing.T) {
	tests := []struct {
		name   string
		env    string
		change map[string]interface{}
		clear  bool
		want   string
	}{
		{name: "empty provider", change: map[string]interface{}{"auth_provider": ""}, want: "auth: auth_provider must be set (workos)"},
		{name: "empty map", clear: true, want: "auth: auth_provider must be set (workos)"},
		{name: "unknown provider", change: map[string]interface{}{"auth_provider": "okta"}, want: `auth: unknown auth_provider "okta" (want workos)`},
		{name: "empty issuer", change: map[string]interface{}{"auth_issuer": ""}, want: "auth: auth_issuer must be set"},
		{name: "non-string issuer", change: map[string]interface{}{"auth_issuer": 42}, want: "auth: auth_issuer must be set"},
		{name: "issuer trailing slash", change: map[string]interface{}{"auth_issuer": "https://auth.example/"}, want: "auth: auth_issuer must not end in /"},
		{name: "empty resource", change: map[string]interface{}{"auth_resource": ""}, want: "auth: auth_resource must be set"},
		{name: "resource without scheme", change: map[string]interface{}{"auth_resource": "a.example/mcp"}, want: "auth: auth_resource must be an absolute URL"},
		{name: "resource path only", change: map[string]interface{}{"auth_resource": "/mcp"}, want: "auth: auth_resource must be an absolute URL"},
		{name: "production http issuer", env: "PRODUCTION", change: map[string]interface{}{"auth_issuer": "http://auth.example"}, want: "auth: in production auth_issuer must start with https://"},
		{name: "production http resource", env: "PRODUCTION", change: map[string]interface{}{"auth_resource": "http://a.example/mcp"}, want: "auth: in production auth_resource must start with https://"},
		{name: "production http jwks", env: "PRODUCTION", change: map[string]interface{}{"auth_jwks_url": "http://auth.example/oauth2/jwks"}, want: "auth: in production auth_jwks_url must start with https://"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ENV", tt.env)
			config := baseConfig()
			if tt.clear {
				config = map[string]interface{}{}
			}
			for k, v := range tt.change {
				config[k] = v
			}
			got := panicMessage(t, func() { readConfig(config) })
			if got != tt.want {
				t.Fatalf("panic = %v, want %q", got, tt.want)
			}
		})
	}
}

func TestA13ProductionHTTPSStarts(t *testing.T) {
	t.Setenv("ENV", "PRODUCTION")
	config := baseConfig()
	config["auth_jwks_url"] = "https://auth.example/oauth2/jwks"
	if got := panicMessage(t, func() { readConfig(config) }); got != nil {
		t.Fatalf("unexpected panic: %v", got)
	}
}

func TestConfigDefaultJWKSURL(t *testing.T) {
	const def = "https://auth.example/oauth2/jwks"
	absent := baseConfig()
	empty := baseConfig()
	empty["auth_jwks_url"] = ""
	set := baseConfig()
	set["auth_jwks_url"] = "https://keys.example/jwks"

	if got := readConfig(absent).jwksURL; got != def {
		t.Fatalf("absent: jwksURL = %q, want %q", got, def)
	}
	if got := readConfig(empty).jwksURL; got != def {
		t.Fatalf("empty: jwksURL = %q, want %q", got, def)
	}
	if got := readConfig(set).jwksURL; got != "https://keys.example/jwks" {
		t.Fatalf("set: jwksURL = %q", got)
	}
}

func TestA11MetadataPaths(t *testing.T) {
	const root = "/.well-known/oauth-protected-resource"
	tests := []struct {
		resource string
		paths    []string
		url      string
	}{
		{"https://a.example", []string{root}, "https://a.example" + root},
		{"https://a.example/", []string{root}, "https://a.example" + root},
		{"https://a.example:8443/v1/mcp", []string{root, root + "/v1/mcp"}, "https://a.example:8443" + root + "/v1/mcp"},
	}
	for _, tt := range tests {
		t.Run(tt.resource, func(t *testing.T) {
			config := baseConfig()
			config["auth_resource"] = tt.resource
			s := readConfig(config)
			svc := NewService(config, logger.NewService(), nil)
			if !reflect.DeepEqual(svc.MetadataPaths(), tt.paths) {
				t.Fatalf("MetadataPaths = %v, want %v", svc.MetadataPaths(), tt.paths)
			}
			if !reflect.DeepEqual(s.metadataPaths, tt.paths) {
				t.Fatalf("settings.metadataPaths = %v, want %v", s.metadataPaths, tt.paths)
			}
			if s.metadataURL != tt.url {
				t.Fatalf("metadataURL = %q, want %q", s.metadataURL, tt.url)
			}
		})
	}
}

func TestA11ResourceMetadataDocument(t *testing.T) {
	config := baseConfig()
	config["auth_resource"] = "https://a.example:8443/v1/mcp"
	body, err := json.Marshal(NewService(config, logger.NewService(), nil).ResourceMetadata())
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"resource":"https://a.example:8443/v1/mcp","authorization_servers":["https://auth.example"],"bearer_methods_supported":["header"]}`
	if string(body) != want {
		t.Fatalf("body = %s, want %s", body, want)
	}
}

func TestStartupFetchesNothing(t *testing.T) {
	iss := authtest.NewIssuer(t)
	NewService(iss.Config("https://a.example/mcp"), logger.NewService(), nil)
	if got := iss.Fetches(); got != 0 {
		t.Fatalf("Fetches = %d, want 0", got)
	}
}

func startPanic(t *testing.T, env string, change map[string]interface{}) interface{} {
	t.Helper()
	t.Setenv("ENV", env)
	cfg := baseConfig()
	for k, v := range change {
		cfg[k] = v
	}
	return panicMessage(t, func() { NewService(cfg, logger.NewService(), nil) })
}

func TestA13AbsoluteURLRule(t *testing.T) {
	resources := []string{
		"a.example", "https://", "localhost:8080", "a.example:8443", "http://[::1",
		"a.example/", "https://:8080", "https://a.example:99999", "https://a.example?x=1",
		"https://a.example#f", "https://u:p@a.example",
	}
	for _, v := range resources {
		t.Run("resource "+v, func(t *testing.T) {
			const want = "auth: auth_resource must be an absolute URL"
			if got := startPanic(t, "", map[string]interface{}{"auth_resource": v}); got != want {
				t.Fatalf("panic = %v, want %q", got, want)
			}
		})
	}
	jwks := []string{
		"jwks.example/keys", "localhost:8080/jwks", "https://:8080", "https://a.example:99999",
		"https://a.example?x=1", "https://a.example#f", "https://u@a.example",
	}
	for _, v := range jwks {
		t.Run("jwks "+v, func(t *testing.T) {
			const want = "auth: auth_jwks_url must be an absolute URL"
			if got := startPanic(t, "", map[string]interface{}{"auth_jwks_url": v}); got != want {
				t.Fatalf("panic = %v, want %q", got, want)
			}
		})
	}
}

func TestA13CheckOrder(t *testing.T) {
	tests := []struct {
		name, key, value, want string
	}{
		{"production http resource", "auth_resource", "http://a", "auth: in production auth_resource must start with https://"},
		{"production http jwks", "auth_jwks_url", "http://auth.example/oauth2/jwks", "auth: in production auth_jwks_url must start with https://"},
		{"absolute before production", "auth_resource", "a.example", "auth: auth_resource must be an absolute URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := startPanic(t, "PRODUCTION", map[string]interface{}{tt.key: tt.value}); got != tt.want {
				t.Fatalf("panic = %v, want %q", got, tt.want)
			}
		})
	}
}

func TestA13Controls(t *testing.T) {
	tests := []struct{ key, value string }{
		{"auth_resource", "https://a.example:8443"},
		{"auth_jwks_url", "https://auth.example/keys"},
		{"auth_jwks_url", "https://a.example:8443"},
	}
	for _, tt := range tests {
		t.Run(tt.key+" "+tt.value, func(t *testing.T) {
			if got := startPanic(t, "", map[string]interface{}{tt.key: tt.value}); got != nil {
				t.Fatalf("unexpected panic: %v", got)
			}
		})
	}
}

func TestA17IssuerChecks(t *testing.T) {
	notAbsolute := []string{
		"auth.example", "https://", "localhost:8080", "auth.example:8443", "http://[::1",
		"auth.example/", "HTTPS://auth.example", "https://:8080", "https://auth.example:99999",
		"https://auth.example?x=1", "https://auth.example#f", "https://u:p@auth.example",
	}
	for _, v := range notAbsolute {
		t.Run(v, func(t *testing.T) {
			const want = "auth: auth_issuer must be an absolute URL"
			if got := startPanic(t, "", map[string]interface{}{"auth_issuer": v}); got != want {
				t.Fatalf("panic = %v, want %q", got, want)
			}
		})
	}
	t.Run("trailing slash", func(t *testing.T) {
		const want = "auth: auth_issuer must not end in /"
		if got := startPanic(t, "", map[string]interface{}{"auth_issuer": "https://auth.example/"}); got != want {
			t.Fatalf("panic = %v, want %q", got, want)
		}
	})
	t.Run("production http", func(t *testing.T) {
		const want = "auth: in production auth_issuer must start with https://"
		if got := startPanic(t, "PRODUCTION", map[string]interface{}{"auth_issuer": "http://auth.example"}); got != want {
			t.Fatalf("panic = %v, want %q", got, want)
		}
	})
	for _, v := range []string{"https://auth.example", "https://auth.example:8443"} {
		t.Run("control "+v, func(t *testing.T) {
			if got := startPanic(t, "", map[string]interface{}{"auth_issuer": v}); got != nil {
				t.Fatalf("unexpected panic: %v", got)
			}
		})
	}
}

func TestA13PortBounds(t *testing.T) {
	keys := []struct{ key, template string }{
		{"auth_issuer", "https://auth.example:%s"},
		{"auth_resource", "https://a.example:%s"},
		{"auth_jwks_url", "https://auth.example:%s/keys"},
	}
	for _, k := range keys {
		for _, port := range []string{"65535", "65536", "0"} {
			t.Run(k.key+" "+port, func(t *testing.T) {
				got := startPanic(t, "", map[string]interface{}{k.key: fmt.Sprintf(k.template, port)})
				var want interface{}
				if port != "65535" {
					want = "auth: " + k.key + " must be an absolute URL"
				}
				if got != want {
					t.Fatalf("panic = %v, want %v", got, want)
				}
			})
		}
	}
}

func TestA13LoopbackDevelopment(t *testing.T) {
	tests := []struct {
		name, key, value, metadataURL string
	}{
		{"http localhost resource", "auth_resource", "http://localhost:8080/mcp", "http://localhost:8080/.well-known/oauth-protected-resource/mcp"},
		{"https ipv6 resource", "auth_resource", "https://[::1]:8443/v1/mcp", "https://[::1]:8443/.well-known/oauth-protected-resource/v1/mcp"},
		{"http loopback issuer", "auth_issuer", "http://127.0.0.1:8080", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := startPanic(t, "", map[string]interface{}{tt.key: tt.value}); got != nil {
				t.Fatalf("unexpected panic: %v", got)
			}
			if tt.metadataURL == "" {
				return
			}
			cfg := baseConfig()
			cfg[tt.key] = tt.value
			if got := readConfig(cfg).metadataURL; got != tt.metadataURL {
				t.Fatalf("metadataURL = %q, want %q", got, tt.metadataURL)
			}
		})
	}
}

func TestA11PublicPathsList(t *testing.T) {
	const root = "/.well-known/oauth-protected-resource"
	tests := []struct {
		resource string
		want     []string
	}{
		{"https://a.example", []string{"/health", root}},
		{"https://a.example/", []string{"/health", root}},
		{"https://a.example:8443/v1/mcp", []string{"/health", root, root + "/v1/mcp"}},
	}
	for _, tt := range tests {
		t.Run(tt.resource, func(t *testing.T) {
			config := baseConfig()
			config["auth_resource"] = tt.resource
			got := NewService(config, logger.NewService(), nil).PublicPaths()
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("PublicPaths = %v, want %v", got, tt.want)
			}
		})
	}
}
