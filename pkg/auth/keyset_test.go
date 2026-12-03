package auth

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MicahParks/jwkset"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

// testClock is the service's clock in K tests: it moves only on Advance.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (this *testClock) Now() time.Time {
	this.mu.Lock()
	defer this.mu.Unlock()
	return this.now
}

func (this *testClock) Advance(d time.Duration) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.now = this.now.Add(d)
}

func newKService(t *testing.T, iss *authtest.Issuer, timeout time.Duration) (*service, *testClock) {
	t.Helper()
	clock := &testClock{now: time.Now()}
	s := newTestService(t, iss)
	s.now = clock.Now
	s.timeout = timeout
	return s, clock
}

func code(s *service, token string) int { return serve(s, bearer(token)).Code }

// validToken is signed with the issuer's current alg key, so its kid is held
// once a fetch has succeeded.
func validToken(iss *authtest.Issuer, clock *testClock, alg string) string {
	return iss.Token(alg, iss.Claims("user-1", testResource, clock.Now()))
}

// kidToken is a valid RS256 token whose header names kid.
func kidToken(iss *authtest.Issuer, clock *testClock, kid string) string {
	return iss.TokenWithKID("RS256", kid, iss.Claims("user-1", testResource, clock.Now()))
}

func fetchRunning(s *service) bool {
	s.fetchMu.Lock()
	defer s.fetchMu.Unlock()
	return s.running != nil
}

func waitIdle(t *testing.T, s *service) {
	t.Helper()
	for deadline := time.Now().Add(time.Second); fetchRunning(s); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("a fetch is still running after 1 s")
		}
	}
}

func waitRunning(t *testing.T, s *service) {
	t.Helper()
	for deadline := time.Now().Add(time.Second); !fetchRunning(s); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no fetch running after 1 s")
		}
	}
}

func waitFetches(t *testing.T, iss *authtest.Issuer, n int) {
	t.Helper()
	for deadline := time.Now().Add(time.Second); iss.Fetches() < n; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			break
		}
	}
	wantFetches(t, iss, n)
}

func wantFetches(t *testing.T, iss *authtest.Issuer, n int) {
	t.Helper()
	if got := iss.Fetches(); got != n {
		t.Fatalf("fetches = %d, want %d", got, n)
	}
}

func wantCode(t *testing.T, s *service, token string, want int) {
	t.Helper()
	if got := code(s, token); got != want {
		t.Fatalf("status = %d, want %d", got, want)
	}
}

// codes sends the tokens through Middleware all at once and returns each
// request's status and duration, in order.
func codes(s *service, tokens []string) ([]int, []time.Duration) {
	got := make([]int, len(tokens))
	took := make([]time.Duration, len(tokens))
	var wg sync.WaitGroup
	for i, token := range tokens {
		wg.Go(func() {
			began := time.Now()
			got[i] = code(s, token)
			took[i] = time.Since(began)
		})
	}
	wg.Wait()
	return got, took
}

func wantAll(t *testing.T, got []int, want int) {
	t.Helper()
	for i, c := range got {
		if c != want {
			t.Fatalf("request %d: status %d, want %d (all %v)", i, c, want, got)
		}
	}
}

func wantEachUnder(t *testing.T, took []time.Duration, limit time.Duration) {
	t.Helper()
	for i, d := range took {
		if d >= limit {
			t.Fatalf("request %d took %v, want under %v", i, d, limit)
		}
	}
}

// padded is body followed by spaces up to n bytes, still valid JSON.
func padded(body []byte, n int) []byte {
	return append(body, strings.Repeat(" ", n-len(body))...)
}

func respond(status int, body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}
}

func TestK1NoKeysServerDown(t *testing.T) {
	iss := authtest.NewIssuer(t)
	iss.Down()
	s, clock := newKService(t, iss, 5*time.Second)

	wantProblem(t, serve(s, bearer(validToken(iss, clock, "RS256"))), 503, "unavailable", "sign-in service unavailable", "")
	wantFetches(t, iss, 1)

	wantA2(t, serve(s, request("/api")))
	none := b64(map[string]any{"alg": "none", "kid": "rsa-1"}) + "." +
		b64(iss.Claims("user-1", testResource, clock.Now())) + "."
	wantInvalid(t, serve(s, bearer(none)))
	wantFetches(t, iss, 1)

	clock.Advance(9 * time.Second)
	wantCode(t, s, validToken(iss, clock, "RS256"), 503)
	wantFetches(t, iss, 1)

	clock.Advance(time.Second)
	wantCode(t, s, validToken(iss, clock, "RS256"), 503)
	wantFetches(t, iss, 2)

	iss.Up()
	clock.Advance(10 * time.Second)
	wantCode(t, s, validToken(iss, clock, "RS256"), 200)
	wantFetches(t, iss, 3)
}

func TestK2HeldKeysServerDown(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s, clock := newKService(t, iss, 5*time.Second)
	wantCode(t, s, validToken(iss, clock, "RS256"), 200)
	wantFetches(t, iss, 1)

	iss.Down()
	var at time.Duration
	for _, next := range []time.Duration{
		10 * time.Minute, 20 * time.Minute, 30 * time.Minute, 40 * time.Minute, 50 * time.Minute,
		59*time.Minute + 59*time.Second,
	} {
		clock.Advance(next - at)
		at = next
		for _, alg := range []string{"RS256", "ES256"} {
			if got := code(s, validToken(iss, clock, alg)); got != 200 {
				t.Fatalf("at %v, %s: status %d, want 200", at, alg, got)
			}
		}
	}
	waitIdle(t, s)
	wantFetches(t, iss, 1)
}

func TestK3UnknownKIDWhileHeld(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s, clock := newKService(t, iss, 5*time.Second)
	wantCode(t, s, validToken(iss, clock, "RS256"), 200)

	clock.Advance(10 * time.Second) // the first fetch's start counts toward the spacing
	iss.Delay(100 * time.Millisecond)
	got, _ := codes(s, slices.Repeat([]string{kidToken(iss, clock, "new-1")}, 20))
	wantAll(t, got, 401)
	wantFetches(t, iss, 2)

	clock.Advance(9 * time.Second)
	wantCode(t, s, kidToken(iss, clock, "new-2"), 401)
	wantFetches(t, iss, 2)

	iss.Up()
	if kid := iss.Rotate("RS256"); kid != "rsa-2" {
		t.Fatalf("rotated to %s, want rsa-2", kid)
	}
	clock.Advance(time.Second)
	wantCode(t, s, validToken(iss, clock, "RS256"), 200)
	wantFetches(t, iss, 3)
}

func TestK4HourlyRefresh(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s, clock := newKService(t, iss, 5*time.Second)
	wantCode(t, s, validToken(iss, clock, "RS256"), 200)

	clock.Advance(59 * time.Minute)
	wantCode(t, s, validToken(iss, clock, "RS256"), 200)
	waitIdle(t, s)
	wantFetches(t, iss, 1)

	iss.Delay(500 * time.Millisecond)
	clock.Advance(time.Minute)
	began := time.Now()
	wantCode(t, s, validToken(iss, clock, "RS256"), 200)
	if took := time.Since(began); took >= 100*time.Millisecond {
		t.Fatalf("held key answered in %v, want under 100 ms", took)
	}
	waitFetches(t, iss, 2)
}

func TestK5HungServer(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s, clock := newKService(t, iss, 200*time.Millisecond)
	wantCode(t, s, validToken(iss, clock, "RS256"), 200)

	iss.Hang()
	clock.Advance(60 * time.Minute)
	began := time.Now()
	wantCode(t, s, validToken(iss, clock, "RS256"), 200)
	if took := time.Since(began); took >= 100*time.Millisecond {
		t.Fatalf("held key answered in %v, want under 100 ms", took)
	}
	if !fetchRunning(s) {
		t.Fatal("no background fetch running")
	}
	waitIdle(t, s)
	if took := time.Since(began); took < 200*time.Millisecond || took >= 300*time.Millisecond {
		t.Fatalf("fetch ended after %v, want at its 200 ms deadline (under 300 ms)", took)
	}

	empty, emptyClock := newKService(t, iss, 200*time.Millisecond)
	began = time.Now()
	wantCode(t, empty, validToken(iss, emptyClock, "RS256"), 503)
	if took := time.Since(began); took >= 300*time.Millisecond {
		t.Fatalf("503 after %v, want under 300 ms", took)
	}
}

func TestK6RefusedSetsKeepHeldKeys(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s, clock := newKService(t, iss, 5*time.Second)
	wantCode(t, s, validToken(iss, clock, "RS256"), 200)

	// The refused bodies built from KeySet() hold rsa-2, which is not held, so
	// accepting one by mistake would make the rsa-2 token verify.
	if kid := iss.Rotate("RS256"); kid != "rsa-2" {
		t.Fatalf("rotated to %s, want rsa-2", kid)
	}
	for _, refused := range []struct {
		name   string
		handle http.HandlerFunc
	}{
		{"only an RSA-1,024 key", respond(200, setBody(t, marshalKey(t, rsaKey(t, 1024), "new-1", jwkset.AlgRS256, "")))},
		{"only a key whose alg does not match its type", respond(200, setBody(t, marshalKey(t, rsaKey(t, 2048), "new-1", jwkset.AlgES256, "")))},
		{"65,537 bytes", respond(200, padded(iss.KeySet(), maxKeySetBytes+1))},
		{"status 500", respond(500, iss.KeySet())},
		{"malformed", respond(200, []byte(`{"keys":`))},
	} {
		before := iss.Fetches()
		iss.Handle(refused.handle)
		clock.Advance(10 * time.Second)
		if got := code(s, validToken(iss, clock, "RS256")); got != 401 {
			t.Fatalf("%s: rsa-2 status %d, want 401", refused.name, got)
		}
		if got := code(s, validToken(iss, clock, "ES256")); got != 200 {
			t.Fatalf("%s: held ec-1 status %d, want 200", refused.name, got)
		}
		if got := iss.Fetches(); got != before+1 {
			t.Fatalf("%s: fetches = %d, want %d", refused.name, got, before+1)
		}
	}

	iss.Handle(respond(200, padded(iss.KeySet(), maxKeySetBytes)))
	clock.Advance(10 * time.Second)
	wantCode(t, s, validToken(iss, clock, "RS256"), 200)

	var hits atomic.Int32
	set := iss.KeySet()
	copySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write(set)
	}))
	t.Cleanup(copySrv.Close)
	iss.Handle(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", copySrv.URL+"/oauth2/jwks")
		w.WriteHeader(http.StatusFound)
	})
	fresh, freshClock := newKService(t, iss, 5*time.Second)
	wantCode(t, fresh, validToken(iss, freshClock, "RS256"), 503)
	if n := hits.Load(); n != 0 {
		t.Fatalf("the redirect target was requested %d times, want 0", n)
	}
}

func TestK7SwapUnderLoad(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s, clock := newKService(t, iss, 5*time.Second)
	wantCode(t, s, validToken(iss, clock, "RS256"), 200)

	keys, err := parseKeySet(iss.KeySet())
	if err != nil {
		t.Fatal(err)
	}
	token := validToken(iss, clock, "RS256")
	begin := make(chan struct{})
	var failed atomic.Int32
	var wg sync.WaitGroup
	wg.Go(func() {
		<-begin
		for range 50 {
			s.setKeys(maps.Clone(keys))
		}
	})
	for range 100 {
		wg.Go(func() {
			<-begin
			for range 20 {
				if _, err := s.Verify(context.Background(), token); err != nil {
					failed.Add(1)
				}
			}
		})
	}
	close(begin)
	wg.Wait()
	if n := failed.Load(); n != 0 {
		t.Fatalf("%d of 2,000 verifications failed", n)
	}
}

func TestK8BadClaimsUnknownKID(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s, clock := newKService(t, iss, 5*time.Second)
	c := iss.Claims("user-1", testResource, clock.Now())
	c["iss"] = "https://other.example"
	wantInvalid(t, serve(s, bearer(iss.TokenWithKID("RS256", "new-1", c))))
	wantFetches(t, iss, 0)
}

func TestK9FailedRefreshPastHour(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s, clock := newKService(t, iss, 5*time.Second)
	wantCode(t, s, validToken(iss, clock, "RS256"), 200)
	wantFetches(t, iss, 1)

	clock.Advance(61 * time.Minute)
	iss.Down()
	for i := range 100 {
		if i > 0 {
			clock.Advance(600 * time.Millisecond)
		}
		if got := code(s, validToken(iss, clock, "RS256")); got != 200 {
			t.Fatalf("request %d while down: status %d, want 200", i, got)
		}
	}
	waitIdle(t, s)
	if n := iss.Fetches() - 1; n < 1 || n > 6 {
		t.Fatalf("%d fetches while down, want 1 to 6", n)
	}

	iss.Up()
	clock.Advance(10 * time.Second)
	before := iss.Fetches()
	wantCode(t, s, validToken(iss, clock, "RS256"), 200)
	waitIdle(t, s)
	f := iss.Fetches()
	if f != before+1 {
		t.Fatalf("fetches = %d after the server came back, want %d", f, before+1)
	}

	for i := range 59 {
		clock.Advance(time.Minute)
		if got := code(s, validToken(iss, clock, "RS256")); got != 200 {
			t.Fatalf("minute %d after the refresh: status %d, want 200", i+1, got)
		}
	}
	waitIdle(t, s)
	wantFetches(t, iss, f)
}

func TestK10WaitOnRunningFetch(t *testing.T) {
	const wait = 200 * time.Millisecond
	iss := authtest.NewIssuer(t)

	iss.Delay(100 * time.Millisecond)
	s, clock := newKService(t, iss, wait)
	got, _ := codes(s, slices.Repeat([]string{validToken(iss, clock, "RS256")}, 20))
	wantAll(t, got, 200)
	wantFetches(t, iss, 1)

	iss.Rotate("RS256")
	clock.Advance(10 * time.Second)
	got, _ = codes(s, slices.Repeat([]string{validToken(iss, clock, "RS256")}, 20))
	wantAll(t, got, 200)
	wantFetches(t, iss, 2)

	iss.Hang()
	hung, hungClock := newKService(t, iss, wait)
	got, took := codes(hung, slices.Repeat([]string{validToken(iss, hungClock, "RS256")}, 20))
	wantAll(t, got, 503)
	wantEachUnder(t, took, 300*time.Millisecond)

	iss.Up()
	held, heldClock := newKService(t, iss, wait)
	wantCode(t, held, validToken(iss, heldClock, "RS256"), 200)
	iss.Hang()
	heldClock.Advance(10 * time.Second)
	type result struct {
		code int
		took time.Duration
	}
	waiter := make(chan result, 1)
	newKID := kidToken(iss, heldClock, "new-1")
	go func() {
		began := time.Now()
		c := code(held, newKID)
		waiter <- result{c, time.Since(began)}
	}()
	waitRunning(t, held)
	began := time.Now()
	wantCode(t, held, validToken(iss, heldClock, "RS256"), 200)
	if took := time.Since(began); took >= 50*time.Millisecond {
		t.Fatalf("held kid answered in %v during the wait, want under 50 ms", took)
	}
	if r := <-waiter; r.code != 401 || r.took >= 300*time.Millisecond {
		t.Fatalf("new kid: status %d after %v, want 401 under 300 ms", r.code, r.took)
	}

	iss.Up()
	failing, failingClock := newKService(t, iss, wait)
	wantCode(t, failing, validToken(iss, failingClock, "RS256"), 200)
	iss.Handle(respond(500, nil))
	failingClock.Advance(10 * time.Second)
	got, _ = codes(failing, append(
		slices.Repeat([]string{kidToken(iss, failingClock, "new-1")}, 10),
		slices.Repeat([]string{validToken(iss, failingClock, "RS256")}, 10)...,
	))
	wantAll(t, got[:10], 401)
	wantAll(t, got[10:], 200)
}
