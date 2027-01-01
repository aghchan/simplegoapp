package auth

import (
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const limitReached = "auth: web sign-in exchange limit reached"

// waitRequests waits until fake has received n exchange requests.
func waitRequests(t *testing.T, fake *fakeWorkOS, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for fake.requests() < n {
		if time.Now().After(deadline) {
			t.Fatalf("WorkOS requests = %d, want %d", fake.requests(), n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitCalls waits until result has recorded n calls, returned or not.
func waitCalls(t *testing.T, result *resultRecorder, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(result.recorded()) < n {
		if time.Now().After(deadline) {
			t.Fatalf("calls = %d, want %d", len(result.recorded()), n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// backAll starts n flows on ft's service, then returns each with code from
// its own browser, all at once; the returned wait blocks until every return
// is answered.
func backAll(t *testing.T, ft *flowTest, n int, code string) (wait func()) {
	t.Helper()
	browsers := make([]*browser, n)
	states := make([]string, n)
	for i := range browsers {
		browsers[i] = newBrowser(ft.fake)
		states[i] = browsers[i].begin(t, ft.svc, testData)
	}
	var wg sync.WaitGroup
	for i := range browsers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			browsers[i].back(ft.h, returnQuery(states[i], code))
		}()
	}
	return wg.Wait
}

// another returns once with code through a second callback on ft's service,
// so its one call is recorded apart from the others'.
func another(t *testing.T, ft *flowTest, code string) (*resultRecorder, *httptest.ResponseRecorder) {
	t.Helper()
	result := newResultRecorder()
	h := ft.svc.WebCallback(result, 10*time.Second)
	b := newBrowser(ft.fake)
	state := b.begin(t, ft.svc, testData)
	return result, b.back(h, returnQuery(state, code))
}

func TestW19ExchangeLimit(t *testing.T) {
	t.Run("4 in flight", func(t *testing.T) {
		ft := newFlowTest(t)
		// The four hung exchanges end at the exchange deadline, so it is
		// long enough here for the returns below to run while they hang,
		// with margin under -race.
		ft.svc.deadlines = &callbackDeadlines{
			exchange: time.Second,
			signedIn: 1100 * time.Millisecond,
			failed:   1200 * time.Millisecond,
		}
		ft.h = ft.svc.WebCallback(ft.result, 10*time.Second)
		ft.fake.configure(func(f *fakeWorkOS) { f.mode = "hang" })
		wait := backAll(t, ft, 4, testCode)
		waitRequests(t, ft.fake, 4)

		start := time.Now()
		result, rec := another(t, ft, testCode)
		// Half the exchange deadline: a return that waited for a slot would
		// take the whole of it.
		if took := time.Since(start); took > ft.svc.deadlines.exchange/2 {
			t.Fatalf("the fifth return took %v, want an answer at once", took)
		}
		wantAnswer(t, rec, "/failed")
		wantCleared(t, rec)
		result.wantOnly(t, failed(FailUnavailable, testData))
		wantRequests(t, ft.fake, 4)
		logHas(t, ft.log, limitReached)

		result, rec = another(t, ft, strings.Repeat("c", 513))
		wantAnswer(t, rec, "/failed")
		result.wantOnly(t, failed(FailExpired, testData))
		wantRequests(t, ft.fake, 4)

		wait()
		result, _ = another(t, ft, testCode)
		wantRequests(t, ft.fake, 5)
		result.wantOnly(t, failed(FailUnavailable, testData))
	})

	t.Run("60 in a minute", func(t *testing.T) {
		ft := newFlowTest(t)
		for i := 0; i < 60; i++ {
			result, _ := another(t, ft, testCode)
			result.wantOnly(t, signedIn(testData))
			if i == 0 {
				ft.clock.Advance(59 * time.Second)
			}
		}
		wantRequests(t, ft.fake, 60)
		logLacks(t, ft.log, limitReached)

		result, rec := another(t, ft, testCode)
		wantAnswer(t, rec, "/failed")
		result.wantOnly(t, failed(FailUnavailable, testData))
		wantRequests(t, ft.fake, 60)
		logHas(t, ft.log, limitReached)

		ft.clock.Advance(time.Second)
		result, _ = another(t, ft, testCode)
		result.wantOnly(t, signedIn(testData))
		wantRequests(t, ft.fake, 61)

		result, _ = another(t, ft, testCode)
		result.wantOnly(t, failed(FailUnavailable, testData))
		wantRequests(t, ft.fake, 61)
	})

	t.Run("60 codes too long", func(t *testing.T) {
		ft := newFlowTest(t)
		for i := 0; i < 60; i++ {
			result, _ := another(t, ft, strings.Repeat("c", 513))
			result.wantOnly(t, failed(FailExpired, testData))
		}
		wantRequests(t, ft.fake, 0)

		result, _ := another(t, ft, testCode)
		result.wantOnly(t, signedIn(testData))
		wantRequests(t, ft.fake, 1)
		logLacks(t, ft.log, limitReached)
	})
}

func TestW18SlotsFreed(t *testing.T) {
	t.Run("SignedIn ignores its context", func(t *testing.T) {
		ft := newFlowTest(t)
		ft.result.signedInWait, ft.result.ignore = "ignore", 600*time.Millisecond
		wait := backAll(t, ft, 4, testCode)
		defer wait()
		waitCalls(t, ft.result, 4)

		result, _ := another(t, ft, testCode)
		wantRequests(t, ft.fake, 5)
		result.wantOnly(t, signedIn(testData))
		ft.result.mu.Lock()
		returned := ft.result.returned
		ft.result.mu.Unlock()
		if returned != 0 {
			t.Fatalf("%d SignedIn calls returned before the fifth return, want 0", returned)
		}
	})

	t.Run("Failed ignores its context", func(t *testing.T) {
		ft := newFlowTest(t)
		ft.fake.configure(func(f *fakeWorkOS) { f.status = 500 })
		ft.result.failedWait, ft.result.ignore = "ignore", 600*time.Millisecond
		wait := backAll(t, ft, 4, testCode)
		defer wait()
		waitCalls(t, ft.result, 4)

		result, _ := another(t, ft, testCode)
		wantRequests(t, ft.fake, 5)
		result.wantOnly(t, failed(FailUnavailable, testData))
		ft.result.mu.Lock()
		returned := ft.result.returned
		ft.result.mu.Unlock()
		if returned != 0 {
			t.Fatalf("%d Failed calls returned before the fifth return, want 0", returned)
		}
	})
}

func TestExchangeLimitUnit(t *testing.T) {
	t0 := time.Unix(1_700_000_000, 0)

	t.Run("59, 60 and 61 starts", func(t *testing.T) {
		l := &exchangeLimit{}
		for i := 1; i <= 61; i++ {
			release, ok := l.start(t0, "")
			if want := i <= 60; ok != want {
				t.Fatalf("start %d ok = %v, want %v", i, ok, want)
			}
			if ok {
				release()
			}
		}
	})

	t.Run("the window slides", func(t *testing.T) {
		l := &exchangeLimit{}
		release, _ := l.start(t0, "")
		release()
		for i := 0; i < 59; i++ {
			release, ok := l.start(t0.Add(30*time.Second), "")
			if !ok {
				t.Fatalf("start %d refused", i+2)
			}
			release()
		}
		if _, ok := l.start(t0.Add(60*time.Second-time.Nanosecond), ""); ok {
			t.Fatal("a 61st start with the first 1 ns short of 60 s old was allowed")
		}
		release, ok := l.start(t0.Add(60*time.Second), "")
		if !ok {
			t.Fatal("a start with the first exactly 60 s old was refused")
		}
		release()
		if _, ok := l.start(t0.Add(60*time.Second), ""); ok {
			t.Fatal("a 62nd start was allowed with 60 in the window")
		}
	})

	t.Run("4 in flight", func(t *testing.T) {
		l := &exchangeLimit{}
		var releases []func()
		for i := 0; i < 4; i++ {
			release, ok := l.start(t0, "")
			if !ok {
				t.Fatalf("start %d refused", i+1)
			}
			releases = append(releases, release)
		}
		if _, ok := l.start(t0, ""); ok {
			t.Fatal("a fifth start in flight was allowed")
		}
		if l.inFlight != 4 || len(l.starts) != 4 {
			t.Fatalf("after a refusal: in flight %d, starts %d, want 4 and 4", l.inFlight, len(l.starts))
		}

		releases[0]()
		releases[0]()
		if l.inFlight != 3 {
			t.Fatalf("in flight = %d after one release called twice, want 3", l.inFlight)
		}
		release, ok := l.start(t0, "")
		if !ok {
			t.Fatal("a start after a release was refused")
		}
		if _, ok := l.start(t0, ""); ok {
			t.Fatal("a fifth start in flight was allowed after a double release")
		}
		release()
	})

	t.Run("refusals by the window record nothing", func(t *testing.T) {
		l := &exchangeLimit{}
		for i := 0; i < 60; i++ {
			release, _ := l.start(t0, "")
			release()
		}
		for i := 0; i < 10; i++ {
			if _, ok := l.start(t0.Add(30*time.Second), ""); ok {
				t.Fatal("a start past 60 was allowed")
			}
		}
		if len(l.starts) != 60 || l.inFlight != 0 {
			t.Fatalf("starts %d, in flight %d, want 60 and 0", len(l.starts), l.inFlight)
		}
		if _, ok := l.start(t0.Add(60*time.Second), ""); !ok {
			t.Fatal("a start once the 60 aged out was refused: a refusal counted")
		}
	})
}

func TestLimitsE1Share(t *testing.T) {
	t0 := time.Unix(1_700_000_000, 0)
	// admit starts n exchanges for caller at now, each released at once.
	admit := func(t *testing.T, l *exchangeLimit, now time.Time, caller string, n int) {
		t.Helper()
		for i := 1; i <= n; i++ {
			release, ok := l.start(now, caller)
			if !ok {
				t.Fatalf("start %d of %d for %q was refused", i, n, caller)
			}
			release()
		}
	}
	refuse := func(t *testing.T, l *exchangeLimit, now time.Time, caller, why string) {
		t.Helper()
		if _, ok := l.start(now, caller); ok {
			t.Fatalf("a start for %q was allowed: %s", caller, why)
		}
	}

	t.Run("a quarter each", func(t *testing.T) {
		l := &exchangeLimit{}
		admit(t, l, t0, "a", 15)
		refuse(t, l, t0, "a", "its 16th")
		for _, caller := range []string{"b", "c", "d"} {
			admit(t, l, t0, caller, 15)
		}
		refuse(t, l, t0, "e", "the 61st of all callers")
		admit(t, l, t0.Add(60*time.Second), "a", 1)
	})

	t.Run("the share slides", func(t *testing.T) {
		l := &exchangeLimit{}
		admit(t, l, t0, "a", 1)
		admit(t, l, t0.Add(30*time.Second), "a", 14)
		refuse(t, l, t0.Add(60*time.Second-time.Nanosecond), "a", "its first is 1 ns short of 60 s old")
		admit(t, l, t0.Add(60*time.Second), "a", 1)
		refuse(t, l, t0.Add(60*time.Second), "a", "it has 15 in the window again")
	})

	t.Run("no caller", func(t *testing.T) {
		l := &exchangeLimit{}
		admit(t, l, t0, "", 60)
		refuse(t, l, t0, "", "the 61st")
	})

	t.Run("the 4 in flight are shared", func(t *testing.T) {
		l := &exchangeLimit{}
		var releases []func()
		for i := 1; i <= 4; i++ {
			release, ok := l.start(t0, "a")
			if !ok {
				t.Fatalf("start %d refused", i)
			}
			releases = append(releases, release)
		}
		refuse(t, l, t0, "b", "4 of a's are in flight")
		releases[0]()
		admit(t, l, t0, "b", 1)
	})
}
