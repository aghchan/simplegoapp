package weather

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// found is one FindPlace call's return.
type found struct {
	places []Place
	err    error
}

// findPlace runs FindPlace on its own goroutine and returns where its return
// arrives.
func findPlace(ctx context.Context, s *service, name string) <-chan found {
	done := make(chan found, 1)
	go func() {
		places, err := s.FindPlace(ctx, name)
		done <- found{places, err}
	}()

	return done
}

// timedOutFetch stands in for GetBytes's own 10s cut: the error the client
// gives for it, while the caller's context is alive. The error's text holds
// the request URL, as the real one's does.
func timedOutFetch(ctx context.Context, u string, maxBytes int64) (int, []byte, error) {
	return 0, nil, &url.Error{Op: "Get", URL: u, Err: context.DeadlineExceeded}
}

// wantFailure checks a failed FindPlace call: the sentinel itself and a nil
// slice.
func wantFailure(t *testing.T, got found, want error) {
	t.Helper()

	if got.err != want {
		t.Errorf("err = %v, want %v itself", got.err, want)
	}
	if got.places != nil {
		t.Errorf("places = %#v, want nil", got.places)
	}
}

func TestF6SeventeenRequests(t *testing.T) {
	f := newFake(t)
	release := make(chan struct{})
	f.handle("search", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
		w.WriteHeader(http.StatusInternalServerError)
	})
	s := f.service(&recordingLogger{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan found, 17)
	for i := 0; i < 17; i++ {
		go func() {
			places, err := s.FindPlace(ctx, "Lisbon")
			done <- found{places, err}
		}()
	}

	f.waitArrived(16)
	time.Sleep(settle)
	if got := f.total(); got != 16 {
		t.Fatalf("%d requests reached the fake, want 16", got)
	}
	if got := len(s.places); got != 16 {
		t.Fatalf("%d places taken, want 16", got)
	}

	select {
	case release <- struct{}{}:
	case <-time.After(guard):
		t.Fatalf("no handler took the token within %v", guard)
	}
	wantFailure(t, await(t, done, "the released call"), ErrUnavailable)
	f.waitArrived(1)

	close(release)
	for i := 0; i < 16; i++ {
		wantFailure(t, await(t, done, "call "+strconv.Itoa(i+2)), ErrUnavailable)
	}

	if got := f.total(); got != 17 {
		t.Errorf("%d requests reached the fake, want 17", got)
	}
	if got := f.highWater(); got != 16 {
		t.Errorf("the fake held %d requests at once, want 16", got)
	}
	if got := len(s.places); got != 0 {
		t.Errorf("%d places still taken, want 0", got)
	}
}

func TestF7StatusesFindPlace(t *testing.T) {
	f := newFake(t)
	log := &recordingLogger{}
	s := f.service(log)

	for _, c := range statusCases {
		t.Run(strconv.Itoa(c.code), func(t *testing.T) {
			f.handle("search", func(w http.ResponseWriter, r *http.Request) {
				if c.code/100 == 3 {
					w.Header().Set("Location", "/v1/redirected")
				}
				w.WriteHeader(c.code)
				if c.code != http.StatusNoContent && c.code != http.StatusNotModified {
					io.WriteString(w, `{"error":true,"reason":"`+markerName+`"}`)
				}
			})

			before, lines := f.total(), len(log.all())
			start := time.Now()
			places, err := s.FindPlace(context.Background(), "Lisbon")
			wantFailure(t, found{places, err}, c.want)
			if moved := f.total() - before; moved != 1 {
				t.Errorf("%d requests, want exactly 1", moved)
			}
			line := nextLine(t, log, lines, start, "error", "weather call failed", "call", "duration_ms", "status")
			wantValue(t, line, "status", c.code)
		})
	}
}

func TestF7BodySizeFindPlace(t *testing.T) {
	f := newFake(t)
	s := f.service(&recordingLogger{})
	lisbon := fixture(t, "search/lisbon.json")

	const limit = 262144
	for _, size := range []int{limit, limit + 1} {
		body := append(bytes.Clone(lisbon), bytes.Repeat([]byte(" "), size-len(lisbon))...)
		if len(body) != size {
			t.Fatalf("the padded body is %d bytes, want %d", len(body), size)
		}

		handlers := map[string]http.HandlerFunc{
			"with Content-Length": func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Length", strconv.Itoa(len(body)))
				w.Write(body)
			},
			"in two parts": func(w http.ResponseWriter, r *http.Request) {
				w.Write(body[:len(body)/2])
				w.(http.Flusher).Flush()
				w.Write(body[len(body)/2:])
			},
		}
		for how, handler := range handlers {
			t.Run(strconv.Itoa(size)+" bytes "+how, func(t *testing.T) {
				f.handle("search", handler)
				places, err := s.FindPlace(context.Background(), "Lisbon")

				if size > limit {
					wantFailure(t, found{places, err}, ErrUnavailable)
					return
				}
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
				if !reflect.DeepEqual(places, lisbonPlaces) {
					t.Errorf("places = %+v, want %+v", places, lisbonPlaces)
				}
			})
		}
	}
}

func TestF7UnavailableFindPlace(t *testing.T) {
	t.Run("a body cut short", func(t *testing.T) {
		f := newFake(t)
		f.handle("search", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "1000")
			io.WriteString(w, `{"results":`)
		})
		s := f.service(&recordingLogger{})

		places, err := s.FindPlace(context.Background(), "Lisbon")
		wantFailure(t, found{places, err}, ErrUnavailable)
		if got := f.total(); got != 1 {
			t.Errorf("%d requests, want 1", got)
		}
	})

	t.Run("a refused connection", func(t *testing.T) {
		f := newFake(t)
		s := f.service(&recordingLogger{})
		refuse(s)

		places, err := s.FindPlace(context.Background(), "Lisbon")
		wantFailure(t, found{places, err}, ErrUnavailable)
	})

	t.Run("the client's own timeout", func(t *testing.T) {
		f := newFake(t)
		s := f.service(&recordingLogger{})
		s.fetch = timedOutFetch

		places, err := s.FindPlace(context.Background(), "Lisbon")
		wantFailure(t, found{places, err}, ErrUnavailable)
		if got := f.total(); got != 0 {
			t.Errorf("%d requests, want 0", got)
		}
	})
}

func TestF7CallerContextFindPlace(t *testing.T) {
	t.Run("waiting for a place", func(t *testing.T) {
		f := newFake(t)
		s := f.service(&recordingLogger{})
		for i := 0; i < 16; i++ {
			s.places <- struct{}{}
		}

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := findPlace(ctx, s, "Lisbon")

		time.Sleep(settle)
		select {
		case got := <-done:
			t.Fatalf("the call returned %v with every place taken and its context alive", got.err)
		default:
		}
		cancel()

		wantFailure(t, await(t, done, "the waiting call"), context.Canceled)
		if got := f.total(); got != 0 {
			t.Errorf("%d requests, want 0", got)
		}
		if got := len(s.places); got != 16 {
			t.Errorf("%d places taken, want the 16 the test took", got)
		}
	})

	t.Run("mid-request", func(t *testing.T) {
		f := newFake(t)
		gone := make(chan struct{})
		f.handle("search", func(w http.ResponseWriter, r *http.Request) {
			defer close(gone)
			blockUntilGone(w, r)
		})
		s := f.service(&recordingLogger{})

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := findPlace(ctx, s, "Lisbon")

		f.waitArrived(1)
		cancel()

		wantFailure(t, await(t, done, "the cancelled call"), context.Canceled)
		await(t, gone, "the handler's context ending")
		if got := len(s.places); got != 0 {
			t.Errorf("%d places still taken, want 0", got)
		}
	})

	t.Run("already ended", func(t *testing.T) {
		f := newFake(t)
		s := f.service(&recordingLogger{})

		late, cancelLate := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancelLate()
		places, err := s.FindPlace(late, "Lisbon")
		wantFailure(t, found{places, err}, context.DeadlineExceeded)

		cancelled, cancel := context.WithCancel(context.Background())
		cancel()
		places, err = s.FindPlace(cancelled, "Lisbon")
		wantFailure(t, found{places, err}, context.Canceled)

		if got := f.total(); got != 0 {
			t.Errorf("%d requests, want 0", got)
		}
		if got := len(s.places); got != 0 {
			t.Errorf("%d places still taken, want 0", got)
		}
	})

	// With a place free and the context ended, select takes either one at
	// random, so a hundred calls take a place many times. The fake cannot count
	// this: the client sends nothing on an ended context.
	t.Run("already ended, with a place free", func(t *testing.T) {
		f := newFake(t)
		s := f.service(&recordingLogger{})
		var fetches atomic.Int64
		s.fetch = func(ctx context.Context, u string, maxBytes int64) (int, []byte, error) {
			fetches.Add(1)
			return 0, nil, ctx.Err()
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		for i := 0; i < 100; i++ {
			places, err := s.FindPlace(ctx, "Lisbon")
			wantFailure(t, found{places, err}, context.Canceled)
		}
		if got := fetches.Load(); got != 0 {
			t.Errorf("%d fetches from 100 calls, want 0", got)
		}
	})
}

func TestF7NoMarkersFindPlace(t *testing.T) {
	noMarker := func(t *testing.T, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("err = nil, want a failure")
		}
		if strings.Contains(err.Error(), markerName) {
			t.Errorf("the error holds the place name: %q", err.Error())
		}
	}

	t.Run("a refused connection", func(t *testing.T) {
		f := newFake(t)
		s := f.service(&recordingLogger{})
		refuse(s)

		places, err := s.FindPlace(context.Background(), markerName)
		wantFailure(t, found{places, err}, ErrUnavailable)
		noMarker(t, err)
	})

	t.Run("a hang", func(t *testing.T) {
		f := newFake(t)
		f.handle("search", blockUntilGone)
		s := f.service(&recordingLogger{})

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := findPlace(ctx, s, markerName)

		f.waitArrived(1)
		if got := f.seen("search")[0].Get("name"); got != markerName {
			t.Errorf("name arrived as %q, want the marker", got)
		}
		cancel()

		got := await(t, done, "the cancelled call")
		wantFailure(t, got, context.Canceled)
		noMarker(t, got.err)
	})

	t.Run("the client's own timeout", func(t *testing.T) {
		f := newFake(t)
		s := f.service(&recordingLogger{})
		var transport error
		s.fetch = func(ctx context.Context, u string, maxBytes int64) (int, []byte, error) {
			status, body, err := timedOutFetch(ctx, u, maxBytes)
			transport = err
			return status, body, err
		}

		places, err := s.FindPlace(context.Background(), markerName)
		if transport == nil || !strings.Contains(transport.Error(), markerName) {
			t.Fatalf("the transport error does not hold the place name, so the case proves nothing: %v", transport)
		}
		wantFailure(t, found{places, err}, ErrUnavailable)
		noMarker(t, err)
	})
}
