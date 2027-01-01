package app

import (
	nethttp "net/http"
	"strings"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

const (
	exchangeLimitLine      = "auth: web sign-in exchange limit reached"
	phoneExchangeLimitLine = "auth: app sign-in exchange limit reached"
)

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

func TestLimitsE2PhoneCallback(t *testing.T) {
	type phoneEnv struct {
		h    nethttp.Handler
		fake *fakeWorkOS // it knows no code
		log  *kvLogger
	}
	build := func(t *testing.T) phoneEnv {
		fake := newFakeWorkOS(t)
		app, log := newWebApp(t, webAppOptions{phone: true, workos: fake.url()})
		setLimits(app, nil)
		return phoneEnv{app.Handler(), fake, log}
	}
	// back starts a flow from address, returns a made-up code to its callback,
	// and requires the sign-in to end at want and WorkOS to have had calls
	// exchanges. It returns the callback's request id.
	back := func(t *testing.T, env phoneEnv, address string, start *nethttp.Request, callback, want string, calls int) string {
		t.Helper()
		h, b := from(env.h, address), newBrowser(nil)
		started := b.send(h, start)
		expectStatus(t, started, nethttp.StatusFound, start.URL.Path)
		workos, err := started.Result().Location()
		if err != nil {
			t.Fatal(err)
		}
		rec := b.send(h, getRequest(callback+"?code=made-up&state="+workos.Query().Get("state"), nil))
		wantLocation(t, rec, want)
		if got := env.fake.requests(); got != calls {
			t.Fatalf("the fake WorkOS received %d exchanges, want %d", got, calls)
		}
		return rec.Header().Get("X-Request-ID")
	}
	phone := func(t *testing.T, env phoneEnv, address, reason string, calls int) string {
		t.Helper()
		start := getRequest("/auth/app/start?challenge="+challengeOf(phoneVerifier), nil)
		return back(t, env, address, start, "/auth/app/callback", phoneReturn+"?error="+reason, calls)
	}
	web := func(t *testing.T, env phoneEnv, address, reason string, calls int) string {
		t.Helper()
		return back(t, env, address, click("/auth/web/start?return=/"), webCallbackPath, "/signin?error="+reason+"&return=%2F", calls)
	}

	t.Run("past 15", func(t *testing.T) {
		env := build(t)
		for i := 1; i <= 15; i++ {
			phone(t, env, "10.0.0.1", "expired", i)
		}
		wantWarn(t, env.log, phoneExchangeLimitLine, 0, nil)
		id := phone(t, env, "10.0.0.1", "unavailable", 15)
		wantWarn(t, env.log, phoneExchangeLimitLine, 1, map[string]any{"request_id": id})

		phone(t, env, "10.0.0.2", "expired", 16)

		if text := env.log.text(); strings.Contains(text, "10.0.0.") {
			t.Errorf("a log line holds a caller's address:\n%s", text)
		}
	})

	t.Run("web and phone together", func(t *testing.T) {
		env := build(t)
		for i := 1; i <= 14; i += 2 {
			web(t, env, "10.0.0.1", "expired", i)
			phone(t, env, "10.0.0.1", "expired", i+1)
		}
		web(t, env, "10.0.0.1", "expired", 15)
		phone(t, env, "10.0.0.1", "unavailable", 15)
		web(t, env, "10.0.0.1", "unavailable", 15)
		phone(t, env, "10.0.0.2", "expired", 16)
	})
}
