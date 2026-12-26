package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

// testWebSecret is a made-up auth_web_secret of exactly 32 bytes.
const testWebSecret = "MARKER-web-secret-32-bytes-long!"

// webConfig is iss's auth config for testResource with web sign-in on and
// WorkOS at base ("" means the default).
func webConfig(iss *authtest.Issuer, base string) map[string]interface{} {
	config := iss.Config(testResource)
	config["auth_client_id"] = "client_TEST"
	config["auth_api_key"] = "MARKER-apikey"
	config["auth_web_secret"] = testWebSecret
	config["auth_workos_base_url"] = base
	return config
}

// newWebService is a service with web sign-in on, WorkOS at base, a recording
// logger and a test clock.
func newWebService(t *testing.T, base string) (*service, *recordingLogger, *testClock) {
	t.Helper()
	log := &recordingLogger{}
	s := NewService(webConfig(authtest.NewIssuer(t), base), log, nil).(*service)
	clock := &testClock{now: time.Now()}
	s.now = clock.Now
	return s, log, clock
}

// fakeWorkOS is a WorkOS test double. It answers the code exchange at
// /user_management/authenticate and refuses, with 400, a verifier whose
// challenge no begin registered.
type fakeWorkOS struct {
	srv  *httptest.Server
	stop chan struct{}

	mu         sync.Mutex
	challenges map[string]bool
	used       map[string]bool
	seen       []exchangeSeen
	singleUse  bool
	status     int
	body       []byte
	location   string
	delay      time.Duration
	mode       string // "", "hang", "stall" or "hangup"
}

// exchangeSeen is one exchange request as the fake received it.
type exchangeSeen struct {
	header http.Header
	body   map[string]string
}

// fakeAnswer is the fake's default 200 body: user_01TEST, with markers in the
// fields the callback must never read.
const fakeAnswer = `{"user":{"id":"user_01TEST","email":"MARKER-email-7f3a"},` +
	`"access_token":"MARKER-access-7f3a","refresh_token":"MARKER-refresh-7f3a"}`

func newFakeWorkOS(t *testing.T) *fakeWorkOS {
	t.Helper()
	f := &fakeWorkOS{
		stop:       make(chan struct{}),
		challenges: map[string]bool{},
		used:       map[string]bool{},
		status:     http.StatusOK,
		body:       []byte(fakeAnswer),
	}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(func() {
		close(f.stop)
		f.srv.Close()
	})
	return f
}

func (this *fakeWorkOS) url() string { return this.srv.URL }

// configure changes the fake's answer under its lock.
func (this *fakeWorkOS) configure(change func(f *fakeWorkOS)) {
	this.mu.Lock()
	defer this.mu.Unlock()
	change(this)
}

// allow registers the challenge of verifier, as an authorize request would.
func (this *fakeWorkOS) allow(verifier string) {
	sum := sha256.Sum256([]byte(verifier))
	this.allowChallenge(base64.RawURLEncoding.EncodeToString(sum[:]))
}

func (this *fakeWorkOS) allowChallenge(challenge string) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.challenges[challenge] = true
}

func (this *fakeWorkOS) requests() int {
	this.mu.Lock()
	defer this.mu.Unlock()
	return len(this.seen)
}

func (this *fakeWorkOS) exchanges() []exchangeSeen {
	this.mu.Lock()
	defer this.mu.Unlock()
	return append([]exchangeSeen(nil), this.seen...)
}

func (this *fakeWorkOS) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/user_management/authenticate" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	raw, _ := io.ReadAll(r.Body)
	var body map[string]string
	_ = json.Unmarshal(raw, &body)

	this.mu.Lock()
	this.seen = append(this.seen, exchangeSeen{header: r.Header.Clone(), body: body})
	sum := sha256.Sum256([]byte(body["code_verifier"]))
	known := this.challenges[base64.RawURLEncoding.EncodeToString(sum[:])]
	reused := this.singleUse && this.used[body["code"]]
	this.used[body["code"]] = true
	status, answer, location, delay, mode := this.status, this.body, this.location, this.delay, this.mode
	this.mu.Unlock()

	if !known || reused {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		return
	}
	select {
	case <-time.After(delay):
	case <-r.Context().Done():
		return
	}

	switch mode {
	case "hang":
		this.wait(r)
	case "stall":
		w.WriteHeader(status)
		w.(http.Flusher).Flush()
		this.wait(r)
	case "hangup":
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	default:
		if location != "" {
			w.Header().Set("Location", location)
		}
		w.WriteHeader(status)
		_, _ = w.Write(answer)
	}
}

// wait blocks until the client gives up or the test ends.
func (this *fakeWorkOS) wait(r *http.Request) {
	select {
	case <-r.Context().Done():
	case <-this.stop:
	}
}

// resultRecorder is a WebSignInResult that records each call. Its fields are
// set before the callback runs.
type resultRecorder struct {
	signedInPath  string
	signedInErr   error
	signedInPanic any
	signedInWait  string // "" returns at once; "ctx" waits on its context; "ignore" sleeps for ignore
	failedPath    string
	failedPanic   any
	failedWait    string
	ignore        time.Duration

	mu       sync.Mutex
	calls    []resultCall
	returned int
}

// resultCall is one call: SignedIn when reason is "", else Failed.
type resultCall struct {
	subject string
	reason  FailReason
	data    string
}

func newResultRecorder() *resultRecorder {
	return &resultRecorder{signedInPath: "/signed-in", failedPath: "/failed"}
}

func (this *resultRecorder) SignedIn(ctx context.Context, who Identity, data string) (string, error) {
	this.record(resultCall{subject: who.Subject, data: data})
	defer this.done()
	this.wait(ctx, this.signedInWait)
	if this.signedInPanic != nil {
		panic(this.signedInPanic)
	}
	return this.signedInPath, this.signedInErr
}

func (this *resultRecorder) Failed(ctx context.Context, reason FailReason, data string) string {
	this.record(resultCall{reason: reason, data: data})
	defer this.done()
	this.wait(ctx, this.failedWait)
	if this.failedPanic != nil {
		panic(this.failedPanic)
	}
	return this.failedPath
}

func (this *resultRecorder) wait(ctx context.Context, how string) {
	switch how {
	case "ctx":
		<-ctx.Done()
	case "ignore":
		time.Sleep(this.ignore)
	}
}

func (this *resultRecorder) record(c resultCall) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.calls = append(this.calls, c)
}

func (this *resultRecorder) done() {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.returned++
}

func (this *resultRecorder) recorded() []resultCall {
	this.mu.Lock()
	defer this.mu.Unlock()
	return append([]resultCall(nil), this.calls...)
}

// waitReturns waits until n calls have returned.
func (this *resultRecorder) waitReturns(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		this.mu.Lock()
		got := this.returned
		this.mu.Unlock()
		if got >= n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d calls returned, want %d", got, n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// wantOnly fails unless want is the one call recorded.
func (this *resultRecorder) wantOnly(t *testing.T, want resultCall) {
	t.Helper()
	if got := this.recorded(); len(got) != 1 || got[0] != want {
		t.Fatalf("calls = %+v, want only %+v", got, want)
	}
}

// wantCalls fails unless the calls recorded are want, in order.
func (this *resultRecorder) wantCalls(t *testing.T, want ...resultCall) {
	t.Helper()
	got := this.recorded()
	if len(got) != len(want) {
		t.Fatalf("calls = %+v, want %+v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("calls = %+v, want %+v", got, want)
		}
	}
}

func signedIn(data string) resultCall { return resultCall{subject: "user_01TEST", data: data} }

func failed(reason FailReason, data string) resultCall {
	return resultCall{reason: reason, data: data}
}

// browser holds cookies the way a browser on https would: each Set-Cookie is
// applied, and a Max-Age of 0 or less deletes. net/http/cookiejar would not
// return a Secure cookie to these test requests.
type browser struct {
	fake    *fakeWorkOS // registers each begin's challenge; nil for none
	cookies map[string]string
}

func newBrowser(fake *fakeWorkOS) *browser {
	return &browser{fake: fake, cookies: map[string]string{}}
}

// begin starts a flow with data and returns its state.
func (this *browser) begin(t *testing.T, svc *service, data string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	if err := svc.BeginWebSignIn(rec, beginRequest(), data); err != nil {
		t.Fatal(err)
	}
	this.apply(rec)
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if this.fake != nil {
		this.fake.allowChallenge(location.Query().Get("code_challenge"))
	}
	return location.Query().Get("state")
}

// back returns to the callback h with query, as WorkOS's redirect would.
func (this *browser) back(h http.Handler, query string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "https://a.example/auth/web/callback?"+query, nil)
	for name, value := range this.cookies {
		r.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	this.apply(rec)
	return rec
}

func (this *browser) apply(rec *httptest.ResponseRecorder) {
	for _, c := range rec.Result().Cookies() {
		if c.MaxAge < 0 || c.Value == "" {
			delete(this.cookies, c.Name)
			continue
		}
		this.cookies[c.Name] = c.Value
	}
}
