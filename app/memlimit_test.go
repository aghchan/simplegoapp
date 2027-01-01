package app

import (
	"math"
	"os"
	"runtime/debug"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/postgres"
)

// productionAuth is the auth section D6 puts in place of the checked-in
// config.yml's: https values, which production requires.
const productionAuth = "\nauth:\n  provider: workos\n  issuer: \"https://auth.example\"\n  resource: \"" + a16Resource + "\"\n"

// startProduction builds an app with ENV=PRODUCTION from the checked-in
// config.yml with productionAuth as its auth section, a fake postgres.Service
// and sign-in. It returns the startup panic, nil when the app started.
func startProduction(t *testing.T, routes []interface{}) (got any) {
	t.Helper()
	checkedIn, err := os.ReadFile("../config.yml")
	if err != nil {
		t.Fatal(err)
	}
	// YAML refuses a repeated section.
	var sections map[string]any
	if err := yaml.Unmarshal(checkedIn, &sections); err != nil {
		t.Fatal(err)
	}
	delete(sections, "auth")
	withoutAuth, err := yaml.Marshal(sections)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ENV", "PRODUCTION")
	t.Chdir(t.TempDir())
	if err := os.WriteFile("config.yml", append(withoutAuth, productionAuth...), 0o600); err != nil {
		t.Fatal(err)
	}

	orig := newLogger
	newLogger = func() logger.Logger { return &kvLogger{} }
	t.Cleanup(func() { newLogger = orig })

	services := []interface{}{func() postgres.Service { return fakePostgres{} }, auth.NewService}
	return panicOf(func() { NewApp("localhost", 8080, routes, services, nil, &signInConfig{}) })
}

func TestD6MemoryLimit(t *testing.T) {
	// The first call's value is restored on every path, a failed one
	// included; no test in this package runs in parallel with this one.
	first := debug.SetMemoryLimit(math.MaxInt64)
	t.Cleanup(func() { debug.SetMemoryLimit(first) })

	connector := func() []interface{} { return []interface{}{MCP("/mcp", testInfo, &whoamiTools{})} }
	rows := []struct {
		name   string
		env    string
		limit  int64
		routes func() []interface{}
		want   any
	}{
		{name: "production, no limit", env: "PRODUCTION", limit: math.MaxInt64, routes: connector,
			want: "app.MCP in production requires a memory limit: set GOMEMLIMIT=400MiB"},
		{name: "production, 400 MiB", env: "PRODUCTION", limit: 400 << 20, routes: connector},
		{name: "outside production, no limit", env: "", limit: math.MaxInt64, routes: connector},
		{name: "production, no limit, no app.MCP", env: "PRODUCTION", limit: math.MaxInt64,
			routes: func() []interface{} { return []interface{}{"/pair", &pairController{}} }},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			debug.SetMemoryLimit(r.limit)
			var got any
			if r.env == "PRODUCTION" {
				got = startProduction(t, r.routes())
			} else {
				got = panicOf(func() { buildConnectorApp(t, authtest.NewIssuer(t), r.routes(), auth.NewService) })
			}
			if got != r.want {
				t.Fatalf("panic = %#v, want %#v", got, r.want)
			}
		})
	}
}
