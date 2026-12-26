package app

import (
	"reflect"
	"strings"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

const (
	namedOnlyLine = "auth: only named people can sign in"
	anyoneLine    = "auth: anyone can sign in"
)

func TestNP1HostVariable(t *testing.T) {
	const want = "auth: auth_allowed_emails entry 1 is not an email address"
	for _, value := range []string{"  ", ","} {
		t.Run(value, func(t *testing.T) {
			got := panicOf(func() {
				newWebApp(t, webAppOptions{allowed: "nobody@example.invalid", allowedEnv: value})
			})
			if got != want {
				t.Fatalf("panic = %v, want %q", got, want)
			}
		})
	}
}

func TestNP8Startup(t *testing.T) {
	wantNoAddress := func(t *testing.T, log *kvLogger) {
		t.Helper()
		if strings.Contains(log.text(), "@") {
			t.Errorf("an address in the log:\n%s", log.text())
		}
	}
	wantAnyone := func(t *testing.T, log *kvLogger) {
		t.Helper()
		if got := log.find(anyoneLine); len(got) != 1 || got[0].level != "warn" {
			t.Errorf("%q lines = %v, want one at warn", anyoneLine, got)
		}
		if got := log.find(namedOnlyLine); len(got) != 0 {
			t.Errorf("%q lines = %v, want none", namedOnlyLine, got)
		}
		wantNoAddress(t, log)
	}

	t.Run("key absent", func(t *testing.T) {
		_, log := buildConnectorApp(t, authtest.NewIssuer(t), []interface{}{connectorEntry("/mcp")}, auth.NewService)
		wantAnyone(t, log)
	})

	t.Run("key empty", func(t *testing.T) {
		_, log := newWebApp(t, webAppOptions{})
		wantAnyone(t, log)
	})

	t.Run("a list", func(t *testing.T) {
		_, log := newWebApp(t, webAppOptions{allowed: "Ana.Named@example.test, kim@example.test,KIM@example.test"})
		got := log.find(namedOnlyLine)
		if len(got) != 1 || got[0].level != "info" || !reflect.DeepEqual(got[0].kv, map[string]any{"count": 2}) {
			t.Errorf("%q lines = %v, want one at info with only count 2", namedOnlyLine, got)
		}
		if got := log.find(anyoneLine); len(got) != 0 {
			t.Errorf("%q lines = %v, want none", anyoneLine, got)
		}
		wantNoAddress(t, log)
	})
}
