package app

import (
	nethttp "net/http"
	"strings"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

const exchangeLimitLine = "auth: web sign-in exchange limit reached"

// newLimitsE2E is newE2E through newLimitsApp, with limits as its YAML, and
// with a fake WorkOS that knows no code.
func newLimitsE2E(t *testing.T, limits string) *e2eEnv {
	t.Helper()
	env := &e2eEnv{iss: authtest.NewIssuer(t), fake: newFakeWorkOS(t), script: newE2EScript()}
	env.gate = newE2EGate(t, env.fake)
	env.fake.configure(func(f *fakeWorkOS) { f.status = nethttp.StatusBadRequest })
	script := env.script
	app, log := newLimitsApp(t, limitsOptions{
		limits:   limits,
		iss:      env.iss,
		web:      &webSettings{base: env.gate.srv.URL},
		routes:   []interface{}{Page("/invite/{code}", &e2ePage{}), WebSignIn(&e2eResult{})},
		services: []interface{}{newSpendService, func() *e2eScript { return script }, auth.NewService},
	})
	env.h, env.log = app.Handler(), log
	return env
}

// madeUpCode returns a made-up code to the callback, from a new browser with
// the cookie and state of a flow it has just begun, and requires the sign-in
// to end with reason and the fake WorkOS to have had calls exchanges. It
// returns the callback's request id.
func madeUpCode(t *testing.T, env *e2eEnv, reason auth.FailReason, calls int) string {
	t.Helper()
	b := newBrowser(env.fake)
	_, state := env.begin(t, b, "/invite/abc?data=trip")
	rec := env.back(b, "code=made-up&state="+state)
	wantLocation(t, rec, "/failed")
	if call := env.script.next(t); call.signedIn || call.reason != reason || call.data != "trip" {
		t.Fatalf("the result got %+v, want Failed(%s, trip)", call, reason)
	}
	if got := len(env.gate.recorded()); got != calls {
		t.Fatalf("the fake WorkOS received %d exchanges, want %d", got, calls)
	}
	return rec.Header().Get("X-Request-ID")
}

func TestLimitsE2Callback(t *testing.T) {
	t.Run("a header named", func(t *testing.T) {
		env := newLimitsE2E(t, headerNamed)
		h := env.h

		env.h = from(h, "10.0.0.1")
		for i := 1; i <= 15; i++ {
			madeUpCode(t, env, auth.FailExpired, i)
		}
		wantWarn(t, env.log, exchangeLimitLine, 0, nil)
		id := madeUpCode(t, env, auth.FailUnavailable, 15)
		wantWarn(t, env.log, exchangeLimitLine, 1, map[string]any{"request_id": id})

		env.h = from(h, "10.0.0.2")
		madeUpCode(t, env, auth.FailExpired, 16)

		if text := env.log.text(); strings.Contains(text, "10.0.0.") {
			t.Errorf("a log line holds a caller's address:\n%s", text)
		}
	})

	t.Run("no header named", func(t *testing.T) {
		env := newLimitsE2E(t, "")
		env.h = from(env.h, "10.0.0.1")
		for i := 1; i <= 16; i++ {
			madeUpCode(t, env, auth.FailExpired, i)
		}
		wantWarn(t, env.log, exchangeLimitLine, 0, nil)
	})
}
