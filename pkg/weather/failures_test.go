package weather

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// startTypical3 asks for the three days of testdata/typical3 on its own
// goroutine and returns where the answer arrives.
func startTypical3(ctx context.Context, s *service) <-chan answer {
	done := make(chan answer, 1)
	go func() {
		days, err := s.Days(ctx, testLat, testLon, "2027-01-26", "2027-01-28")
		done <- answer{days, err}
	}()

	return done
}

func TestF7OneFailureCancelsTheRest(t *testing.T) {
	f := newFake(t)
	gate, ended := make(chan struct{}), make(chan struct{})
	f.handle("archive", func(w http.ResponseWriter, r *http.Request) {
		year := r.URL.Query().Get("start_date")[:4]
		switch year {
		case "2026":
			blockUntilGone(w, r)
			close(ended)
		case "2025":
			select {
			case <-gate:
				w.WriteHeader(http.StatusTooManyRequests)
			case <-r.Context().Done():
			}
		default:
			f.file(w, typical3File(year))
		}
	})
	s := f.service(&recordingLogger{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// All five arrive before the failure, so none of them can reach the fake
	// late and be counted with the next calls' requests.
	done := startTypical3(ctx, s)
	f.waitArrived(5)
	close(gate)
	wantDaysFailure(t, await(t, done, "the call with one failure"), ErrRateLimited)
	await(t, ended, "the blocked request's context ending")
	if got := len(s.places); got != 0 {
		t.Errorf("%d places still taken, want 0", got)
	}

	f.handle("forecast", blockUntilGone)
	f.handle("archive", blockUntilGone)
	before := f.total()
	var calls []<-chan answer
	for i := 0; i < 3; i++ {
		calls = append(calls, startCross(ctx, s))
	}
	f.waitArrived(16)
	time.Sleep(settle)
	if got := f.total() - before; got != 16 {
		t.Errorf("%d requests from three calls, want exactly 16", got)
	}

	cancel()
	for _, done := range calls {
		wantDaysFailure(t, await(t, done, "a cancelled call"), context.Canceled)
	}
	if got := len(s.places); got != 0 {
		t.Errorf("%d places still taken after the cancel, want 0", got)
	}
}

func TestF7FirstFailureInTime(t *testing.T) {
	cases := []struct {
		name         string
		archiveFirst bool
		want         error
	}{
		{"the archive's 429 first", true, ErrRateLimited},
		{"the forecast's 500 first", false, ErrUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t)
			held := make(chan struct{}, 2)
			archiveGate, forecastGate := make(chan struct{}), make(chan struct{})
			hold := func(w http.ResponseWriter, r *http.Request, gate <-chan struct{}, code int) {
				held <- struct{}{}
				select {
				case <-gate:
					w.WriteHeader(code)
				case <-r.Context().Done():
				}
			}
			f.handle("forecast", func(w http.ResponseWriter, r *http.Request) {
				hold(w, r, forecastGate, http.StatusInternalServerError)
			})
			f.handle("archive", func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("start_date") == "2023-12-12" {
					hold(w, r, archiveGate, http.StatusTooManyRequests)
					return
				}
				serveCross(f, "archive", w, r)
			})
			s := f.service(&recordingLogger{})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			done := startCross(ctx, s)
			await(t, held, "the first held request")
			await(t, held, "the second held request")
			if c.archiveFirst {
				close(archiveGate)
			} else {
				close(forecastGate)
			}
			wantDaysFailure(t, await(t, done, "the cross call"), c.want)
		})
	}
}

func TestF7FailureThenCallerCancel(t *testing.T) {
	f := newFake(t)
	s := f.service(&recordingLogger{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// The failure waits for another request to be under way: that request is
	// what cancels the caller's context before the call returns.
	underWay := make(chan struct{}, typicalYears)
	s.fetch = func(callCtx context.Context, url string, maxBytes int64) (int, []byte, error) {
		if strings.Contains(url, "start_date=2025-01-26") {
			select {
			case <-underWay:
				return http.StatusTooManyRequests, nil, nil
			case <-callCtx.Done():
				return 0, nil, callCtx.Err()
			}
		}

		underWay <- struct{}{}
		<-callCtx.Done()
		cancel()
		return 0, nil, callCtx.Err()
	}

	got := await(t, startTypical3(ctx, s), "the call")
	if ctx.Err() == nil {
		t.Error("the caller's context is alive after the call, want it cancelled")
	}
	wantDaysFailure(t, got, ErrRateLimited)
}

// stopContext is a caller's context that runs onStop when a context derived
// from it is cancelled, before that cancel returns. The context package calls
// AfterFunc on a parent that has one, and its stop function on the cancel.
type stopContext struct {
	context.Context
	done   chan struct{}
	onStop func()
}

func (this *stopContext) Done() <-chan struct{} { return this.done }

func (this *stopContext) AfterFunc(func()) func() bool {
	return func() bool {
		this.onStop()
		return true
	}
}

// A failure cancels its call while its request still holds the place. Freed
// first, the place could go to a waiting request that does not know yet.
func TestF7FailureRecordedInItsPlace(t *testing.T) {
	cases := []struct {
		name   string
		answer http.HandlerFunc
		want   error
	}{
		{"a 500", status(http.StatusInternalServerError), ErrUnavailable},
		{"a bad body", answerWith([]byte(`[]`)), ErrBadResponse},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t)
			f.handle("forecast", c.answer)
			s := f.service(&recordingLogger{})

			var taken []int
			ctx := &stopContext{
				Context: context.Background(),
				done:    make(chan struct{}),
				onStop:  func() { taken = append(taken, len(s.places)) },
			}
			wantDaysFailure(t, threeDays(ctx, s, testLat, testLon), c.want)
			if !slices.Equal(taken, []int{1}) {
				t.Errorf("places taken at each cancel = %v, want [1]", taken)
			}
		})
	}
}

func TestF7FifteenPlacesTaken(t *testing.T) {
	f := newFake(t)
	f.handle("forecast", status(http.StatusInternalServerError))
	f.handle("archive", status(http.StatusInternalServerError))
	s := f.service(&recordingLogger{})
	for i := 0; i < 15; i++ {
		s.places <- struct{}{}
	}
	var fetches atomic.Int64
	fetch := s.fetch
	s.fetch = func(ctx context.Context, url string, maxBytes int64) (int, []byte, error) {
		fetches.Add(1)
		return fetch(ctx, url, maxBytes)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	for i := 1; i <= 100; i++ {
		wantDaysFailure(t, await(t, startCross(ctx, s), "the cross call"), ErrUnavailable)
		if got := f.total(); got != i {
			t.Fatalf("%d requests after %d calls, want one a call", got, i)
		}
		if got := fetches.Load(); got != int64(i) {
			t.Fatalf("%d fetches after %d calls, want one a call", got, i)
		}
		if got := len(s.places); got != 15 {
			t.Fatalf("%d places taken after call %d, want the test's 15", got, i)
		}
	}
}
