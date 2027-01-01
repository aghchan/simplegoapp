package http

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/http/apierror"
)

var limiterStart = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// waitFor polls cond every millisecond until it holds or limit passes.
func waitFor(limit time.Duration, cond func() bool) bool {
	for deadline := time.Now().Add(limit); !cond(); time.Sleep(time.Millisecond) {
		if !time.Now().Before(deadline) {
			return false
		}
	}
	return true
}

// oneKey keys every request alike.
func oneKey(*http.Request) string { return "caller" }

// heldPlaces is the limiter's count of places, checked against its buckets'.
func heldPlaces(t *testing.T, l *Limiter) int {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	sum := 0
	for i := range l.buckets {
		sum += l.buckets[i].held
	}
	if sum != l.held {
		t.Errorf("buckets hold %d places, the limiter counts %d", sum, l.held)
	}
	return l.held
}

func wantPlaces(t *testing.T, what string, l *Limiter, want int) {
	t.Helper()
	if got := heldPlaces(t, l); got != want {
		t.Errorf("%s: %d places held, want %d", what, got, want)
	}
}

func waitPlaces(t *testing.T, what string, l *Limiter, want int) {
	t.Helper()
	if !waitFor(5*time.Second, func() bool { return heldPlaces(t, l) == want }) {
		t.Fatalf("%s: %d places held after 5 s, want %d", what, heldPlaces(t, l), want)
	}
}

// apartKeys returns n keys that share no bucket: the seed is random, so fixed
// keys would collide now and then.
func apartKeys(l *Limiter, n int) []string {
	var keys []string
	seen := map[*bucket]bool{}
	for i := 0; len(keys) < n; i++ {
		key := fmt.Sprintf("key-%d", i)
		if b := l.bucketOf(key); !seen[b] {
			seen[b] = true
			keys = append(keys, key)
		}
	}
	return keys
}

// takeStatus is 0 for a call the limiter admits, else the refusal's status.
func takeStatus(t *testing.T, l *Limiter, key string, light bool, now time.Time) (*place, int) {
	t.Helper()
	p, err := l.take(key, light, now)
	if err == nil {
		return p, 0
	}
	if p != nil {
		t.Fatalf("take returned a place with the error %v", err)
	}
	e := &apierror.Error{}
	if !errors.As(err, &e) {
		t.Fatalf("take error is %T, want *apierror.Error", err)
	}
	return nil, e.Status
}

func wantTake(t *testing.T, what string, l *Limiter, key string, light bool, now time.Time, want int) *place {
	t.Helper()
	p, got := takeStatus(t, l, key, light, now)
	if got != want {
		t.Fatalf("%s: status %d, want %d (0 is admitted)", what, got, want)
	}
	return p
}

// wantRefusal checks a problem answer whole; retryAfter "" wants no header.
func wantRefusal(t *testing.T, res *http.Response, status int, code, detail, retryAfter string) {
	t.Helper()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	var got struct {
		Status int    `json:"status"`
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("body %q is not JSON: %v", body, err)
	}
	if res.StatusCode != status || got.Status != status || got.Code != code || got.Detail != detail {
		t.Errorf("status %d, body %+v; want %d %s %q", res.StatusCode, got, status, code, detail)
	}
	if ct := res.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type %q", ct)
	}
	if values := res.Header.Values("Retry-After"); retryAfter == "" && len(values) != 0 ||
		retryAfter != "" && (len(values) != 1 || values[0] != retryAfter) {
		t.Errorf("Retry-After %q, want %q", values, retryAfter)
	}
}

func TestLimitsA4Rate(t *testing.T) {
	l := NewLimiter(0, 100, 1, 3, oneKey, nil)
	for i := 1; i <= 3; i++ {
		wantTake(t, fmt.Sprintf("take %d", i), l, "a", false, limiterStart, 0)
	}
	for i := 4; i <= 13; i++ {
		wantTake(t, fmt.Sprintf("take %d", i), l, "a", false, limiterStart, 429)
	}
	wantTake(t, "a second before", l, "a", false, limiterStart.Add(-time.Second), 429)
	wantTake(t, "the first instant again", l, "a", false, limiterStart, 429)
	wantTake(t, "a second later", l, "a", false, limiterStart.Add(time.Second), 0)
	wantTake(t, "a second later, again", l, "a", false, limiterStart.Add(time.Second), 429)
	wantPlaces(t, "after four admitted", l, 4)

	// an hour refills to the burst and no further
	for i := 1; i <= 3; i++ {
		wantTake(t, fmt.Sprintf("an hour later, take %d", i), l, "a", false, limiterStart.Add(time.Hour), 0)
	}
	wantTake(t, "an hour later, take 4", l, "a", false, limiterStart.Add(time.Hour), 429)
}

func TestLimitsA9Light(t *testing.T) {
	l := NewLimiter(2, 1, 1, 100, oneKey, nil)
	keys := apartKeys(l, 4)
	a, b, c, d := keys[0], keys[1], keys[2], keys[3]
	wantTake(t, "b", l, b, false, limiterStart, 0)
	wantTake(t, "c", l, c, false, limiterStart, 0)

	// a refusal for places spends no token, so a still has its 100
	wantTake(t, "a, not light", l, a, false, limiterStart, 503)
	for _, key := range []string{a, d} {
		for i := 1; i <= 100; i++ {
			if p := wantTake(t, fmt.Sprintf("%s light %d", key, i), l, key, true, limiterStart, 0); p != nil {
				t.Fatal("a light take got a place")
			}
		}
		wantTake(t, key+" light 101", l, key, true, limiterStart, 429)
	}
	wantPlaces(t, "after the light takes", l, 2)
}

func TestLimitsPlaces(t *testing.T) {
	l := NewLimiter(3, 2, 1, 100, func(r *http.Request) string { return r.Header.Get("X-Key") }, nil)
	keys := apartKeys(l, 3)
	first := wantTake(t, "first of a", l, keys[0], false, limiterStart, 0)
	wantTake(t, "second of a", l, keys[0], false, limiterStart, 0)
	wantTake(t, "third of a", l, keys[0], false, limiterStart, 429)
	wantTake(t, "first of b", l, keys[1], false, limiterStart, 0)
	wantTake(t, "first of c", l, keys[2], false, limiterStart, 503)

	served := 0
	h := l.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served++
		wantPlaces(t, "under the empty key", l, 3)
	}))
	for i := 0; i < 200; i++ {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	}
	if served != 200 {
		t.Errorf("%d of 200 requests with an empty key served", served)
	}

	first.drop()
	wantTake(t, "c after one is freed", l, keys[2], false, limiterStart, 0)
	wantTake(t, "c again", l, keys[2], false, limiterStart, 503)

	// two tokens and one place: a refusal for the place spends no token
	l = NewLimiter(0, 1, 1, 2, oneKey, nil)
	held := wantTake(t, "the only place", l, "a", false, limiterStart, 0)
	for range 3 {
		wantTake(t, "with the place held", l, "a", false, limiterStart, 429)
	}
	held.drop()
	wantTake(t, "the last token", l, "a", false, limiterStart, 0)
}

func TestLimitsRefusal(t *testing.T) {
	for name, tc := range map[string]struct {
		total, burst, status int
		code, detail         string
	}{
		"rate":  {0, 1, 429, "too_many_requests", "too many requests"},
		"total": {1, 9, 503, "unavailable", "server busy"},
	} {
		t.Run(name, func(t *testing.T) {
			l := NewLimiter(tc.total, 2, 1, tc.burst, oneKey, nil)
			wantTake(t, "the first", l, "caller", false, time.Now(), 0)
			h := l.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				t.Error("a refused request reached the handler")
			}))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest("GET", "/x", nil))
			wantRefusal(t, rec.Result(), tc.status, tc.code, tc.detail, "1")
			wantPlaces(t, "after the refusal", l, 1)
		})
	}
}

func TestLimitsA2Holds(t *testing.T) {
	newOne := func() *Limiter { return NewLimiter(1, 1, 1000, 1000, oneKey, nil) }

	for _, hangUp := range []bool{false, true} {
		t.Run(fmt.Sprintf("cut, client hung up %v", hangUp), func(t *testing.T) {
			l := newOne()
			entered, release := make(chan struct{}), make(chan struct{})
			budget := 100 * time.Millisecond
			if hangUp {
				budget = time.Minute
			}
			h := l.Middleware(TimeoutMW(budget)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				close(entered)
				<-release
			})))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if hangUp {
				go func() {
					<-entered
					cancel()
				}()
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil).WithContext(ctx))
			if rec.Code != http.StatusGatewayTimeout {
				t.Errorf("status %d, want 504", rec.Code)
			}
			wantPlaces(t, "after the cut", l, 1)
			close(release)
			waitPlaces(t, "after the handler", l, 0)
		})
	}

	for name, value := range map[string]interface{}{"panic": "boom", "abort": http.ErrAbortHandler} {
		for wrapped, mw := range map[string]Middleware{
			"bare":     func(next http.Handler) http.Handler { return next },
			"buffered": TimeoutMW(time.Minute),
		} {
			t.Run(name+" "+wrapped, func(t *testing.T) {
				l := newOne()
				h := l.Middleware(mw(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(value) })))
				got := servePanic(h, httptest.NewRecorder())
				if got != value {
					t.Errorf("caller recovered %v, want %v", got, value)
				}
				wantPlaces(t, "after the panic", l, 0)
			})
		}
	}
}

// servePanic is what h panics with, nil when it returns.
func servePanic(h http.Handler, w http.ResponseWriter) (got interface{}) {
	defer func() { got = recover() }()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	return nil
}

// blockingWriter reports its first Write on entered and holds it until
// release closes.
type blockingWriter struct {
	*httptest.ResponseRecorder
	entered, release chan struct{}
}

func (this *blockingWriter) Write(b []byte) (int, error) {
	close(this.entered)
	<-this.release
	return this.ResponseRecorder.Write(b)
}

func TestLimitsNestedPlaces(t *testing.T) {
	newPair := func(light func(*http.Request) bool) (address, subject *Limiter) {
		return NewLimiter(5, 5, 1000, 1000, oneKey, light), NewLimiter(0, 1, 1000, 1000, oneKey, nil)
	}
	nest := func(address, subject *Limiter, budget time.Duration, h http.HandlerFunc) http.Handler {
		return address.Middleware(Buffered(budget, nil)(subject.Middleware(h)))
	}
	answer := func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok") }

	t.Run("cut", func(t *testing.T) {
		address, subject := newPair(nil)
		release := make(chan struct{})
		rec := httptest.NewRecorder()
		nest(address, subject, 100*time.Millisecond, func(http.ResponseWriter, *http.Request) { <-release }).
			ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		if rec.Code != http.StatusGatewayTimeout {
			t.Errorf("status %d, want 504", rec.Code)
		}
		wantPlaces(t, "address after the cut", address, 1)
		wantPlaces(t, "subject after the cut", subject, 1)
		close(release)
		waitPlaces(t, "address after the handler", address, 0)
		waitPlaces(t, "subject after the handler", subject, 0)
	})

	t.Run("answer not taken", func(t *testing.T) {
		address, subject := newPair(nil)
		w := &blockingWriter{httptest.NewRecorder(), make(chan struct{}), make(chan struct{})}
		served := make(chan struct{})
		go func() {
			defer close(served)
			nest(address, subject, time.Minute, answer).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		}()
		<-w.entered // Buffered writes only once the handler has returned
		wantPlaces(t, "address during the write", address, 1)
		wantPlaces(t, "subject during the write", subject, 1)
		close(w.release)
		<-served
		wantPlaces(t, "address after the write", address, 0)
		wantPlaces(t, "subject after the write", subject, 0)
	})

	t.Run("panics", func(t *testing.T) {
		address, subject := newPair(nil)
		h := nest(address, subject, time.Minute, func(http.ResponseWriter, *http.Request) { panic("boom") })
		for i := 1; i <= 5; i++ {
			if got := servePanic(h, httptest.NewRecorder()); got != "boom" {
				t.Fatalf("panic %d: caller recovered %v", i, got)
			}
			wantPlaces(t, "address after a panic", address, 0)
			wantPlaces(t, "subject after a panic", subject, 0)
		}
	})

	t.Run("cut before the subject limit", func(t *testing.T) {
		address, subject := newPair(nil)
		signIn, entered, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
		inner := subject.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			close(entered)
			<-release
		}))
		address.Middleware(Buffered(20*time.Millisecond, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-signIn
			inner.ServeHTTP(w, r)
		}))).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
		close(signIn)
		<-entered
		wantPlaces(t, "address in the late handler", address, 1)
		wantPlaces(t, "subject in the late handler", subject, 1)
		close(release)
		waitPlaces(t, "address after it", address, 0)
		waitPlaces(t, "subject after it", subject, 0)
	})

	t.Run("light outside", func(t *testing.T) {
		address, subject := newPair(func(*http.Request) bool { return true })
		rec := httptest.NewRecorder()
		nest(address, subject, time.Minute, func(w http.ResponseWriter, r *http.Request) {
			wantPlaces(t, "address in the handler", address, 0)
			wantPlaces(t, "subject in the handler", subject, 1)
			answer(w, r)
		}).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		if rec.Body.String() != "ok" {
			t.Errorf("body %q", rec.Body)
		}
		wantPlaces(t, "subject after", subject, 0)
	})

	t.Run("subject alone", func(t *testing.T) {
		_, subject := newPair(nil)
		rec := httptest.NewRecorder()
		Buffered(time.Minute, nil)(subject.Middleware(http.HandlerFunc(answer))).
			ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		if rec.Body.String() != "ok" {
			t.Errorf("body %q", rec.Body)
		}
		wantPlaces(t, "subject after", subject, 0)
	})
}

// The cut and the handler's return meet here as often as they can.
func TestLimitsS1CutAndReturn(t *testing.T) {
	address := NewLimiter(1000, 1000, 1000, 1000, oneKey, nil)
	subject := NewLimiter(0, 1000, 1000, 1000, oneKey, nil)
	h := address.Middleware(Buffered(2*time.Millisecond, nil)(subject.Middleware(
		http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))))

	requests := make(chan struct{}, 500)
	for i := 0; i < cap(requests); i++ {
		requests <- struct{}{}
	}
	close(requests)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range requests {
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
				if rec.Code != http.StatusGatewayTimeout {
					t.Errorf("status %d, want 504", rec.Code)
				}
			}
		}()
	}
	wg.Wait()
	waitPlaces(t, "address", address, 0)
	waitPlaces(t, "subject", subject, 0)
}

// smallSendListener gives every accepted connection a 16 KiB send buffer.
type smallSendListener struct{ net.Listener }

func (this smallSendListener) Accept() (net.Conn, error) {
	c, err := this.Listener.Accept()
	if err != nil {
		return nil, err
	}
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetWriteBuffer(16 << 10)
	}
	return c, nil
}

func TestLimitsA10UnreadAnswer(t *testing.T) {
	big := bytes.Repeat([]byte("a"), 1<<20)
	for _, reads := range []bool{true, false} {
		t.Run(fmt.Sprintf("client reads %v", reads), func(t *testing.T) {
			l := NewLimiter(1, 1, 100000, 100000, oneKey, nil)
			returned := make(chan struct{})
			mux := http.NewServeMux()
			mux.HandleFunc("/big", func(w http.ResponseWriter, _ *http.Request) {
				defer close(returned)
				w.Write(big)
			})
			mux.HandleFunc("/small", func(http.ResponseWriter, *http.Request) {})

			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			srv := &http.Server{Handler: l.Middleware(TimeoutMW(10 * time.Second)(mux)), WriteTimeout: time.Second}
			go srv.Serve(smallSendListener{ln})
			t.Cleanup(func() { srv.Close() })
			small := func() *http.Response {
				t.Helper()
				res, err := http.Get("http://" + ln.Addr().String() + "/small")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { res.Body.Close() })
				return res
			}

			// the size has to be set before the connection is made, or the
			// kernel has already offered the server its default window
			dialer := net.Dialer{Control: func(_, _ string, c syscall.RawConn) error {
				var set error
				err := c.Control(func(fd uintptr) {
					set = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, 4096)
				})
				return errors.Join(err, set)
			}}
			conn, err := dialer.Dial("tcp", ln.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if _, err := io.WriteString(conn, "GET /big HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n"); err != nil {
				t.Fatal(err)
			}
			<-returned
			wantRefusal(t, small(), 429, "too_many_requests", "too many requests", "1")

			if reads {
				res, err := http.ReadResponse(bufio.NewReader(conn), nil)
				if err != nil {
					t.Fatal(err)
				}
				got, err := io.ReadAll(res.Body)
				if err != nil || !bytes.Equal(got, big) {
					t.Errorf("read %d bytes, error %v; want the whole answer", len(got), err)
				}
			}
			if !waitFor(3*time.Second, func() bool { return small().StatusCode == http.StatusOK }) {
				t.Error("no request served within 3 s")
			}
		})
	}
}

func TestLimitsA5Address(t *testing.T) {
	const remote = "192.0.2.7:1234"
	type caller struct {
		key    string
		named  bool
		absent int
	}
	// ask is what a handler behind CallerAddress reads, and the absent calls
	ask := func(header, remoteAddr string, exempt func(*http.Request) bool, values ...string) (got caller) {
		absent := 0
		served := false
		h := CallerAddress(header, exempt, func() { absent++ })(
			http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				served = true
				got.key, got.named = CallerKey(r.Context())
			}))
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = remoteAddr
		for _, value := range values {
			r.Header.Add("X-Test-IP", value)
		}
		h.ServeHTTP(httptest.NewRecorder(), r)
		if !served {
			t.Error("the request did not reach the handler")
		}
		got.absent = absent
		return got
	}

	yes := func(*http.Request) bool { return true }
	no := func(*http.Request) bool { return false }
	for _, tc := range []struct {
		name, header, remote string
		exempt               func(*http.Request) bool
		values               []string
		want                 caller
	}{
		{"header unnamed, sent", "", remote, nil, []string{"203.0.113.9"}, caller{"192.0.2.7", false, 0}},
		{"named, absent", "X-Test-IP", remote, nil, nil, caller{"192.0.2.7", false, 1}},
		{"named, empty", "X-Test-IP", remote, nil, []string{""}, caller{"192.0.2.7", false, 1}},
		{"last value ends in a comma", "X-Test-IP", remote, nil, []string{"203.0.113.9,"}, caller{"192.0.2.7", false, 1}},
		{"forged before, one line", "X-Test-IP", remote, nil, []string{"198.51.100.1, 203.0.113.9"}, caller{"203.0.113.9", true, 0}},
		{"forged before, two lines", "X-Test-IP", remote, nil, []string{"198.51.100.1", "203.0.113.9"}, caller{"203.0.113.9", true, 0}},
		{"good before, bad last line", "X-Test-IP", remote, nil, []string{"203.0.113.9", "x"}, caller{"192.0.2.7", false, 1}},
		{"no address", "X-Test-IP", remote, nil, []string{"not-an-address"}, caller{"192.0.2.7", false, 1}},
		{"IPv4-mapped", "X-Test-IP", remote, nil, []string{"::ffff:203.0.113.9"}, caller{"203.0.113.9", true, 0}},
		{"RemoteAddr no address", "", "pipe", nil, nil, caller{"unknown", false, 0}},
		{"exempt", "X-Test-IP", remote, yes, []string{"203.0.113.9"}, caller{"", false, 0}},
		{"exempt, header absent", "X-Test-IP", remote, yes, nil, caller{"", false, 0}},
		{"not exempt", "X-Test-IP", remote, no, []string{"203.0.113.9"}, caller{"203.0.113.9", true, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ask(tc.header, tc.remote, tc.exempt, tc.values...); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}

	named := func(value string) string {
		got := ask("X-Test-IP", remote, nil, value)
		if !got.named || got.absent != 0 || got.key == "" {
			t.Errorf("%s: got %+v, want a named key", value, got)
		}
		return got.key
	}
	first := named("2001:db8:1:2::1")
	if other := named("2001:db8:1:2:ffff::9"); other != first {
		t.Errorf("one /64 has the keys %q and %q", first, other)
	}
	if other := named("2001:db8:1:2::1%eth0"); other != first {
		t.Errorf("a zone changed the key from %q to %q", first, other)
	}
	if other := named("2001:db8:1:3::1"); other == first {
		t.Errorf("two /64s share the key %q", first)
	}
	if got := ask("", "[2001:db8:1:2::7]:1234", nil); got != (caller{first, false, 0}) {
		t.Errorf("an IPv6 RemoteAddr gives %+v, want the key %q", got, first)
	}

	if key, named := CallerKey(context.Background()); key != "" || named {
		t.Errorf("an empty context gives %q, %v", key, named)
	}
}
