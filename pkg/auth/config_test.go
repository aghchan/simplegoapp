package auth

import (
	"encoding/json"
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
			svc := NewService(config, logger.NewService())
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
	body, err := json.Marshal(NewService(config, logger.NewService()).ResourceMetadata())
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
	NewService(iss.Config("https://a.example/mcp"), logger.NewService())
	if got := iss.Fetches(); got != 0 {
		t.Fatalf("Fetches = %d, want 0", got)
	}
}

func TestA13IssuerMustBeAbsolute(t *testing.T) {
	t.Setenv("ENV", "")
	cfg := baseConfig()
	cfg["auth_issuer"] = "auth.example"

	got := panicMessage(t, func() { NewService(cfg, logger.NewService()) })
	if got != "auth: auth_issuer must be an absolute URL" {
		t.Fatalf("panic = %v", got)
	}
}
