package auth

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
)

const (
	testCode = "MARKER-code-7f3a"
	testData = "MARKER-data-7f3a"
)

// testDeadlines replace the callback's 5 s, 8 s and 9 s in every test that
// waits on one.
var testDeadlines = callbackDeadlines{
	exchange: 200 * time.Millisecond,
	signedIn: 300 * time.Millisecond,
	failed:   400 * time.Millisecond,
}

// flowTest is a web service against a fake WorkOS, its callback with the test
// deadlines around a resultRecorder, and a browser.
type flowTest struct {
	svc    *service
	log    *recordingLogger
	clock  *testClock
	fake   *fakeWorkOS
	result *resultRecorder
	h      http.Handler
	b      *browser
}

func newFlowTest(t *testing.T) *flowTest {
	t.Helper()
	fake := newFakeWorkOS(t)
	svc, log, clock := newWebService(t, fake.url())
	d := testDeadlines
	svc.deadlines = &d
	result := newResultRecorder()
	return &flowTest{
		svc:    svc,
		log:    log,
		clock:  clock,
		fake:   fake,
		result: result,
		h:      svc.WebCallback(result, 10*time.Second),
		b:      newBrowser(fake),
	}
}

func returnQuery(state, code string) string {
	return "state=" + url.QueryEscape(state) + "&code=" + url.QueryEscape(code)
}

// wantAnswer fails unless rec is the callback's 303 to location.
func wantAnswer(t *testing.T, rec *httptest.ResponseRecorder, location string) {
	t.Helper()
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", rec.Code)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("Referrer-Policy = %q, want no-referrer", got)
	}
	if got := rec.Header().Values("Location"); len(got) != 1 || got[0] != location {
		t.Fatalf("Location = %q, want %q", got, location)
	}
}

// wantCleared fails unless rec's one Set-Cookie clears the flow cookie with
// the attributes it was set with.
func wantCleared(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	raw := rec.Header().Values("Set-Cookie")
	if len(raw) != 1 {
		t.Fatalf("Set-Cookie = %q, want one that clears %s", raw, flowCookieName)
	}
	for _, part := range []string{flowCookieName + "=;", "Path=/", "Max-Age=0", "HttpOnly", "Secure", "SameSite=Lax"} {
		if !strings.Contains(raw[0], part) {
			t.Fatalf("Set-Cookie = %q, want %q in it", raw[0], part)
		}
	}
}

func wantNoSetCookie(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Fatalf("Set-Cookie = %q, want none", got)
	}
}

func wantRequests(t *testing.T, fake *fakeWorkOS, n int) {
	t.Helper()
	if got := fake.requests(); got != n {
		t.Fatalf("WorkOS requests = %d, want %d", got, n)
	}
}

// logHas fails unless some line holds each of words.
func logHas(t *testing.T, log *recordingLogger, words ...string) {
	t.Helper()
	for _, line := range log.Entries() {
		all := true
		for _, w := range words {
			all = all && strings.Contains(line, w)
		}
		if all {
			return
		}
	}
	t.Fatalf("no log line holds all of %q; lines: %q", words, log.Entries())
}

// logLacks fails if any line holds any of words.
func logLacks(t *testing.T, log *recordingLogger, words ...string) {
	t.Helper()
	for _, line := range log.Entries() {
		for _, w := range words {
			if strings.Contains(line, w) {
				t.Fatalf("log line %q holds %q", line, w)
			}
		}
	}
}

// stateOf decodes a state from the wire into its 32 bytes.
func stateOf(t *testing.T, state string) [32]byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(state)
	if err != nil || len(b) != 32 {
		t.Fatalf("state %q does not decode to 32 bytes", state)
	}
	var out [32]byte
	copy(out[:], b)
	return out
}

func wireState(f flow) string { return base64.RawURLEncoding.EncodeToString(f.state[:]) }

func TestW2FullReturn(t *testing.T) {
	ft := newFlowTest(t)
	state := ft.b.begin(t, ft.svc, testData)
	rec := ft.b.back(ft.h, returnQuery(state, testCode))

	wantAnswer(t, rec, "/signed-in")
	wantCleared(t, rec)
	ft.result.wantOnly(t, signedIn(testData))

	seen := ft.fake.exchanges()
	if len(seen) != 1 {
		t.Fatalf("exchanges = %d, want 1", len(seen))
	}
	if got := seen[0].header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := seen[0].header.Get("Accept"); got != "application/json" {
		t.Fatalf("Accept = %q", got)
	}
	body := seen[0].body
	want := map[string]string{
		"client_id":     "client_TEST",
		"client_secret": "MARKER-apikey",
		"grant_type":    "authorization_code",
		"code":          testCode,
	}
	for k, v := range want {
		if body[k] != v {
			t.Fatalf("body[%q] = %q, want %q", k, body[k], v)
		}
	}
	if len(body) != 5 || len(body["code_verifier"]) != 43 {
		t.Fatalf("body = %v, want the five fields with a 43-character verifier", body)
	}

	t.Run("another verifier", func(t *testing.T) {
		ft := newFlowTest(t)
		state := ft.b.begin(t, ft.svc, testData)
		f := flow{expiry: ft.clock.Now().Add(flowCookieTTL), state: stateOf(t, state), data: testData}
		f.verifier[0] = 1
		ft.b.cookies[flowCookieName] = seal(t, ft.svc, f)

		rec := ft.b.back(ft.h, returnQuery(state, testCode))
		wantAnswer(t, rec, "/failed")
		wantCleared(t, rec)
		ft.result.wantOnly(t, failed(FailExpired, testData))
		wantRequests(t, ft.fake, 1)
		logHas(t, ft.log, "400")
	})
}

func TestW14Subject(t *testing.T) {
	ft := newFlowTest(t)
	state := ft.b.begin(t, ft.svc, "")
	ft.b.back(ft.h, returnQuery(state, testCode))
	if got := ft.result.recorded(); len(got) != 1 || got[0].subject != "user_01TEST" || got[0].reason != "" {
		t.Fatalf("calls = %+v, want SignedIn with Subject user_01TEST", got)
	}
}

func TestW3State(t *testing.T) {
	states := map[string]func(state string) string{
		"different":  func(string) string { return "state=" + strings.Repeat("A", 43) },
		"plus one":   func(s string) string { return "state=" + s + "A" },
		"first 42":   func(s string) string { return "state=" + s[:42] },
		"none":       func(string) string { return "" },
		"two states": func(s string) string { return "state=" + s + "&state=" + s },
	}
	codes := map[string]string{
		"valid code": "&code=" + testCode,
		"no code":    "",
		"513 bytes":  "&code=" + strings.Repeat("c", 513),
	}
	for sname, stateQuery := range states {
		for cname, codeQuery := range codes {
			t.Run(sname+"/"+cname, func(t *testing.T) {
				ft := newFlowTest(t)
				state := ft.b.begin(t, ft.svc, testData)
				rec := ft.b.back(ft.h, stateQuery(state)+codeQuery)
				wantAnswer(t, rec, "/failed")
				wantNoSetCookie(t, rec)
				ft.result.wantOnly(t, failed(FailExpired, ""))
				wantRequests(t, ft.fake, 0)
				if _, ok := ft.b.cookies[flowCookieName]; !ok {
					t.Fatal("the flow cookie is gone")
				}
			})
		}
	}
}

func TestW4Cookie(t *testing.T) {
	tests := []struct {
		name   string
		cookie func(ft *flowTest, f flow) (value string, ok bool)
		reason string
	}{
		{"no cookie", func(*flowTest, flow) (string, bool) { return "", false }, "missing"},
		{"4,097 bytes", func(*flowTest, flow) (string, bool) { return strings.Repeat("A", 4097), true }, "too large"},
		{"4,096 bytes", func(*flowTest, flow) (string, bool) { return strings.Repeat("A", 4096), true }, "tampered"},
		{"one byte changed", func(ft *flowTest, f flow) (string, bool) {
			v := []byte(seal(t, ft.svc, f))
			if v[20] == 'A' {
				v[20] = 'B'
			} else {
				v[20] = 'A'
			}
			return string(v), true
		}, "tampered"},
		{"another name as associated data", func(ft *flowTest, f flow) (string, bool) {
			v, err := ft.svc.sealBytes(f.encode(), "__Host-other")
			if err != nil {
				t.Fatal(err)
			}
			return v, true
		}, "tampered"},
		{"version 2", func(ft *flowTest, f flow) (string, bool) {
			plain := f.encode()
			plain[0] = 2
			v, err := ft.svc.sealBytes(plain, flowCookieName)
			if err != nil {
				t.Fatal(err)
			}
			return v, true
		}, "old version"},
		{"10 min 1 s old", func(ft *flowTest, f flow) (string, bool) {
			v := seal(t, ft.svc, f)
			ft.clock.Advance(flowCookieTTL + time.Second)
			return v, true
		}, "expired"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ft := newFlowTest(t)
			f := testFlow(ft.clock, testData)
			if v, ok := tt.cookie(ft, f); ok {
				ft.b.cookies[flowCookieName] = v
			}
			rec := ft.b.back(ft.h, returnQuery(wireState(f), testCode))
			wantAnswer(t, rec, "/failed")
			wantCleared(t, rec)
			ft.result.wantOnly(t, failed(FailExpired, ""))
			wantRequests(t, ft.fake, 0)
			logHas(t, ft.log, tt.reason)
		})
	}

	t.Run("10 min exactly", func(t *testing.T) {
		ft := newFlowTest(t)
		f := testFlow(ft.clock, testData)
		ft.b.cookies[flowCookieName] = seal(t, ft.svc, f)
		ft.fake.allow(base64.RawURLEncoding.EncodeToString(f.verifier[:]))
		ft.clock.Advance(flowCookieTTL)
		rec := ft.b.back(ft.h, returnQuery(wireState(f), testCode))
		wantAnswer(t, rec, "/signed-in")
		wantRequests(t, ft.fake, 1)
		ft.result.wantOnly(t, signedIn(testData))
	})
}

func TestW5ErrorParam(t *testing.T) {
	lower64 := strings.Repeat("ab_", 21) + "z"
	tests := []struct {
		name   string
		query  string // after state=<state>&
		logged string
		absent string
	}{
		{"access_denied", "error=access_denied", "access_denied", ""},
		{"64 bytes", "error=" + lower64, lower64, ""},
		{"marker", "error=" + url.QueryEscape("MARKER<>"), "other", "MARKER"},
		{"65 bytes", "error=" + strings.Repeat("q", 65), "other", "qqqq"},
		{"empty", "error=", "other", ""},
		{"access_denied with a code", "error=access_denied&code=c", "access_denied", ""},
		{"empty with a code", "error=&code=c", "other", ""},
		{"description", "error=access_denied&error_description=MARKER-desc-7f3a", "access_denied", "MARKER-desc-7f3a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ft := newFlowTest(t)
			state := ft.b.begin(t, ft.svc, testData)
			rec := ft.b.back(ft.h, "state="+state+"&"+tt.query)
			wantAnswer(t, rec, "/failed")
			wantCleared(t, rec)
			ft.result.wantOnly(t, failed(FailDenied, testData))
			wantRequests(t, ft.fake, 0)
			logHas(t, ft.log, tt.logged)
			if tt.absent != "" {
				logLacks(t, ft.log, tt.absent)
			}
		})
	}

	t.Run("wrong state", func(t *testing.T) {
		ft := newFlowTest(t)
		ft.b.begin(t, ft.svc, testData)
		rec := ft.b.back(ft.h, "state="+strings.Repeat("A", 43)+"&error=access_denied")
		wantAnswer(t, rec, "/failed")
		wantNoSetCookie(t, rec)
		ft.result.wantOnly(t, failed(FailExpired, ""))
		wantRequests(t, ft.fake, 0)
	})
}

// errorClassField is the exchange line's error_class key and its value as the
// recording logger writes them, so a row matches its class and not the words
// of the message.
func errorClassField(class string) string { return fmt.Sprint("error_class", class) }

// padTo pads the JSON answer body with trailing spaces to n bytes.
func padTo(body string, n int) []byte {
	return append([]byte(body), bytes.Repeat([]byte(" "), n-len(body))...)
}

func TestW6Exchange(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, ft *flowTest)
		words []string
	}{
		{"500", func(_ *testing.T, ft *flowTest) {
			ft.fake.configure(func(f *fakeWorkOS) { f.status = 500 })
		}, []string{"500"}},
		{"not json", func(_ *testing.T, ft *flowTest) {
			ft.fake.configure(func(f *fakeWorkOS) { f.body = []byte("not json") })
		}, []string{"200"}},
		{"no user", func(_ *testing.T, ft *flowTest) {
			ft.fake.configure(func(f *fakeWorkOS) { f.body = []byte(`{"access_token":"x"}`) })
		}, []string{"200"}},
		{"empty id", func(_ *testing.T, ft *flowTest) {
			ft.fake.configure(func(f *fakeWorkOS) { f.body = []byte(`{"user":{"id":""}}`) })
		}, []string{"200"}},
		{"65,537 bytes", func(_ *testing.T, ft *flowTest) {
			ft.fake.configure(func(f *fakeWorkOS) { f.body = padTo(fakeAnswer, 65537) })
		}, []string{"200", errorClassField("too large")}},
		{"stalled body", func(_ *testing.T, ft *flowTest) {
			ft.fake.configure(func(f *fakeWorkOS) { f.mode = "stall" })
		}, []string{"200", errorClassField("ended")}},
		{"hangs up", func(_ *testing.T, ft *flowTest) {
			ft.fake.configure(func(f *fakeWorkOS) { f.mode = "hangup" })
		}, []string{errorClassField("failed")}},
		{"302", func(t *testing.T, ft *flowTest) {
			second := newFakeWorkOS(t)
			t.Cleanup(func() { wantRequests(t, second, 0) })
			ft.fake.configure(func(f *fakeWorkOS) {
				f.status = http.StatusFound
				f.location = second.url() + "/user_management/authenticate"
			})
		}, []string{"302"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ft := newFlowTest(t)
			tt.setup(t, ft)
			state := ft.b.begin(t, ft.svc, testData)
			rec := ft.b.back(ft.h, returnQuery(state, testCode))
			wantAnswer(t, rec, "/failed")
			wantCleared(t, rec)
			ft.result.wantOnly(t, failed(FailUnavailable, testData))
			logHas(t, ft.log, tt.words...)
		})
	}

	t.Run("no answer", func(t *testing.T) {
		ft := newFlowTest(t)
		ft.fake.configure(func(f *fakeWorkOS) { f.mode = "hang" })
		state := ft.b.begin(t, ft.svc, testData)
		start := time.Now()
		rec := ft.b.back(ft.h, returnQuery(state, testCode))
		if took := time.Since(start); took > testDeadlines.exchange+100*time.Millisecond {
			t.Fatalf("took %v, want at most the exchange deadline plus 100 ms", took)
		}
		wantAnswer(t, rec, "/failed")
		wantCleared(t, rec)
		ft.result.wantOnly(t, failed(FailUnavailable, testData))
		logHas(t, ft.log, errorClassField("ended"))
	})

	t.Run("65,536 bytes", func(t *testing.T) {
		ft := newFlowTest(t)
		ft.fake.configure(func(f *fakeWorkOS) { f.body = padTo(fakeAnswer, 65536) })
		state := ft.b.begin(t, ft.svc, testData)
		rec := ft.b.back(ft.h, returnQuery(state, testCode))
		wantAnswer(t, rec, "/signed-in")
		ft.result.wantOnly(t, signedIn(testData))
	})

	t.Run("not sent", func(t *testing.T) {
		ft := newFlowTest(t)
		state := ft.b.begin(t, ft.svc, testData)
		ft.fake.srv.Close()
		rec := ft.b.back(ft.h, returnQuery(state, testCode))
		wantAnswer(t, rec, "/failed")
		wantCleared(t, rec)
		ft.result.wantOnly(t, failed(FailUnavailable, testData))
		logHas(t, ft.log, errorClassField("not sent"))
		logLacks(t, ft.log, "refused", "dial", "127.0.0.1")
	})
}

func TestW6StatusFirst(t *testing.T) {
	tests := []struct {
		name  string
		setup func(f *fakeWorkOS)
		words []string
	}{
		{"400 and 65,537 bytes", func(f *fakeWorkOS) {
			f.status = http.StatusBadRequest
			f.body = padTo(fakeAnswer, 65537)
		}, []string{"400", errorClassField("too large")}},
		{"400 and a stalled body", func(f *fakeWorkOS) {
			f.status = http.StatusBadRequest
			f.mode = "stall"
		}, []string{"400", errorClassField("ended")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ft := newFlowTest(t)
			ft.fake.configure(tt.setup)
			state := ft.b.begin(t, ft.svc, testData)
			rec := ft.b.back(ft.h, returnQuery(state, testCode))
			wantAnswer(t, rec, "/failed")
			wantCleared(t, rec)
			ft.result.wantOnly(t, failed(FailExpired, testData))
			logHas(t, ft.log, tt.words...)
		})
	}
}

func TestW6Codes(t *testing.T) {
	for _, code := range []string{"c", strings.Repeat("c", 512)} {
		t.Run(fmt.Sprintf("%d bytes", len(code)), func(t *testing.T) {
			ft := newFlowTest(t)
			state := ft.b.begin(t, ft.svc, testData)
			rec := ft.b.back(ft.h, returnQuery(state, code))
			wantAnswer(t, rec, "/signed-in")
			wantRequests(t, ft.fake, 1)
			if got := ft.fake.exchanges()[0].body["code"]; got != code {
				t.Fatalf("code sent = %q, want %q", got, code)
			}
		})
	}

	for name, codeQuery := range map[string]string{
		"missing":   "",
		"empty":     "&code=",
		"513 bytes": "&code=" + strings.Repeat("c", 513),
		"repeated":  "&code=c&code=c",
	} {
		t.Run(name, func(t *testing.T) {
			ft := newFlowTest(t)
			state := ft.b.begin(t, ft.svc, testData)
			rec := ft.b.back(ft.h, "state="+state+codeQuery)
			wantAnswer(t, rec, "/failed")
			wantCleared(t, rec)
			ft.result.wantOnly(t, failed(FailExpired, testData))
			wantRequests(t, ft.fake, 0)
		})
	}
}

func TestW7Replay(t *testing.T) {
	t.Run("through the browser", func(t *testing.T) {
		ft := newFlowTest(t)
		ft.fake.configure(func(f *fakeWorkOS) { f.singleUse = true })
		state := ft.b.begin(t, ft.svc, testData)
		ft.b.back(ft.h, returnQuery(state, testCode))
		rec := ft.b.back(ft.h, returnQuery(state, testCode))
		wantAnswer(t, rec, "/failed")
		ft.result.wantCalls(t, signedIn(testData), failed(FailExpired, ""))
		wantRequests(t, ft.fake, 1)
		logHas(t, ft.log, "missing")
	})

	t.Run("cookie re-sent", func(t *testing.T) {
		ft := newFlowTest(t)
		ft.fake.configure(func(f *fakeWorkOS) { f.singleUse = true })
		state := ft.b.begin(t, ft.svc, testData)
		original := ft.b.cookies[flowCookieName]
		ft.b.back(ft.h, returnQuery(state, testCode))
		ft.b.cookies[flowCookieName] = original
		rec := ft.b.back(ft.h, returnQuery(state, testCode))
		wantAnswer(t, rec, "/failed")
		wantCleared(t, rec)
		ft.result.wantCalls(t, signedIn(testData), failed(FailExpired, testData))
		wantRequests(t, ft.fake, 2)
	})
}

var (
	unsafePaths = []string{
		"https://evil.example/", "//evil.example", `\\evil`, "x",
		"/\t/evil.example", "/\r\n/evil", "/%09/evil.example",
		"/%2F/evil.example", "/%5Cevil", "/%zz", "/%7F", "/a b",
	}
	safePaths = []string{"/trips/abc?x=1", "/invite/a%20b", "/~"}
)

// returnTo runs one flow whose SignedIn (signIn) or Failed (denied by an
// error parameter) returns path, and gives the answer and the log.
func returnTo(t *testing.T, signIn bool, path string) (*httptest.ResponseRecorder, *recordingLogger) {
	t.Helper()
	ft := newFlowTest(t)
	ft.result.signedInPath, ft.result.failedPath = path, path
	state := ft.b.begin(t, ft.svc, testData)
	query := returnQuery(state, testCode)
	if !signIn {
		query = "state=" + state + "&error=access_denied"
	}
	return ft.b.back(ft.h, query), ft.log
}

func TestW8ReturnPath(t *testing.T) {
	for _, signIn := range []bool{true, false} {
		for _, p := range unsafePaths {
			t.Run(fmt.Sprintf("signIn %v unsafe %q", signIn, p), func(t *testing.T) {
				rec, log := returnTo(t, signIn, p)
				wantAnswer(t, rec, "/")
				logHas(t, log, "auth: web sign-in returned an unsafe path")
			})
		}
		for _, p := range safePaths {
			t.Run(fmt.Sprintf("signIn %v kept %q", signIn, p), func(t *testing.T) {
				rec, log := returnTo(t, signIn, p)
				wantAnswer(t, rec, p)
				logLacks(t, log, "unsafe path")
			})
		}
	}

	for _, p := range unsafePaths {
		if safeReturnPath(p) {
			t.Fatalf("safeReturnPath(%q) = true", p)
		}
	}
	for _, p := range safePaths {
		if !safeReturnPath(p) {
			t.Fatalf("safeReturnPath(%q) = false", p)
		}
	}
}

func TestW8EmptyPath(t *testing.T) {
	for _, signIn := range []bool{true, false} {
		t.Run(fmt.Sprintf("signIn %v", signIn), func(t *testing.T) {
			rec, log := returnTo(t, signIn, "")
			wantAnswer(t, rec, "/")
			logHas(t, log, "auth: web sign-in returned an unsafe path")
		})
	}
}

func TestW17NewestBeginWins(t *testing.T) {
	ft := newFlowTest(t)
	first := ft.b.begin(t, ft.svc, "first")
	second := ft.b.begin(t, ft.svc, "second")

	rec := ft.b.back(ft.h, returnQuery(first, testCode))
	wantAnswer(t, rec, "/failed")
	wantNoSetCookie(t, rec)
	wantRequests(t, ft.fake, 0)

	rec = ft.b.back(ft.h, returnQuery(second, testCode))
	wantAnswer(t, rec, "/signed-in")
	wantCleared(t, rec)
	ft.result.wantCalls(t, failed(FailExpired, ""), signedIn("second"))
}

func TestW18Deadlines(t *testing.T) {
	if got, want := webDeadlines(10*time.Second), (callbackDeadlines{5 * time.Second, 8 * time.Second, 9 * time.Second}); got != want {
		t.Fatalf("webDeadlines(10s) = %+v, want %+v", got, want)
	}
	if got, want := webDeadlines(8*time.Second), (callbackDeadlines{5 * time.Second, 6 * time.Second, 7 * time.Second}); got != want {
		t.Fatalf("webDeadlines(8s) = %+v, want %+v", got, want)
	}

	svc, _, _ := newWebService(t, "")
	if msg := panicMessage(t, func() { svc.WebCallback(newResultRecorder(), 8*time.Second) }); msg != nil {
		t.Fatalf("WebCallback(8s) panicked: %v", msg)
	}
	if msg := panicMessage(t, func() { svc.WebCallback(newResultRecorder(), 7*time.Second) }); msg != "auth: WebCallback budget must be at least 8s" {
		t.Fatalf("WebCallback(7s) panic = %v", msg)
	}

	off := NewService(authtest.NewIssuer(t).Config(testResource), &recordingLogger{})
	if msg := panicMessage(t, func() { off.WebCallback(newResultRecorder(), 10*time.Second) }); msg != "auth: WebCallback needs auth_client_id" {
		t.Fatalf("WebCallback with web sign-in off panic = %v", msg)
	}
	if msg := panicMessage(t, func() { off.WebCallback(newResultRecorder(), 7*time.Second) }); msg != "auth: WebCallback budget must be at least 8s" {
		t.Fatalf("WebCallback(7s) with web sign-in off panic = %v, want the budget message first", msg)
	}
}

func TestW18SignedInFailures(t *testing.T) {
	for _, how := range []string{"returns its error", "returns a path"} {
		t.Run("waits on its context and "+how, func(t *testing.T) {
			ft := newFlowTest(t)
			ft.result.signedInWait = "ctx"
			if how == "returns its error" {
				ft.result.signedInErr = errors.New("context ended")
			}
			state := ft.b.begin(t, ft.svc, testData)
			start := time.Now()
			rec := ft.b.back(ft.h, returnQuery(state, testCode))
			if took := time.Since(start); took > testDeadlines.signedIn+100*time.Millisecond {
				t.Fatalf("took %v, want at most SignedIn's deadline plus 100 ms", took)
			}
			wantAnswer(t, rec, "/failed")
			wantCleared(t, rec)
			ft.result.wantCalls(t, signedIn(testData), failed(FailUnavailable, testData))
			logHas(t, ft.log, "auth: web sign-in SignedIn failed")
		})
	}

	t.Run("panics", func(t *testing.T) {
		ft := newFlowTest(t)
		ft.result.signedInPanic = "MARKER-panic-7f3a"
		state := ft.b.begin(t, ft.svc, testData)
		rec := ft.b.back(ft.h, returnQuery(state, testCode))
		wantAnswer(t, rec, "/failed")
		wantCleared(t, rec)
		ft.result.wantCalls(t, signedIn(testData), failed(FailUnavailable, testData))
		logHas(t, ft.log, "auth: web sign-in SignedIn panicked")
		logLacks(t, ft.log, "MARKER")
	})

	t.Run("panics with a runtime error", func(t *testing.T) {
		ft := newFlowTest(t)
		var index []int
		ft.result.signedInPanic = runtimeError(func() { _ = index[3] })
		state := ft.b.begin(t, ft.svc, testData)
		rec := ft.b.back(ft.h, returnQuery(state, testCode))
		wantAnswer(t, rec, "/failed")
		logHas(t, ft.log, "auth: web sign-in SignedIn panicked", "index out of range")
	})

	t.Run("returns an error", func(t *testing.T) {
		ft := newFlowTest(t)
		ft.result.signedInErr = errors.New("MARKER-error-7f3a")
		state := ft.b.begin(t, ft.svc, testData)
		rec := ft.b.back(ft.h, returnQuery(state, testCode))
		wantAnswer(t, rec, "/failed")
		wantCleared(t, rec)
		ft.result.wantCalls(t, signedIn(testData), failed(FailUnavailable, testData))
		wantRequests(t, ft.fake, 1)
		logHas(t, ft.log, "auth: web sign-in SignedIn failed")
		logLacks(t, ft.log, "MARKER")
	})
}

// runtimeError returns the value f panics with.
func runtimeError(f func()) (value any) {
	defer func() { value = recover() }()
	f()
	return nil
}

func TestW18FailedFailures(t *testing.T) {
	t.Run("panics", func(t *testing.T) {
		ft := newFlowTest(t)
		ft.result.failedPanic = "MARKER-panic-7f3a"
		state := ft.b.begin(t, ft.svc, testData)
		rec := ft.b.back(ft.h, "state="+state+"&error=access_denied")
		wantAnswer(t, rec, "/")
		wantCleared(t, rec)
		logHas(t, ft.log, "auth: web sign-in Failed panicked")
		logLacks(t, ft.log, "MARKER")
	})

	t.Run("waits on its context", func(t *testing.T) {
		ft := newFlowTest(t)
		ft.result.failedWait = "ctx"
		state := ft.b.begin(t, ft.svc, testData)
		start := time.Now()
		rec := ft.b.back(ft.h, "state="+state+"&error=access_denied")
		if took := time.Since(start); took > testDeadlines.failed+100*time.Millisecond {
			t.Fatalf("took %v, want at most Failed's deadline plus 100 ms", took)
		}
		wantAnswer(t, rec, "/failed")
		wantCleared(t, rec)
	})
}

func TestW18Timeout504(t *testing.T) {
	t.Run("SignedIn ignores its context", func(t *testing.T) {
		ft := newFlowTest(t)
		ft.result.signedInWait, ft.result.ignore = "ignore", 800*time.Millisecond
		state := ft.b.begin(t, ft.svc, testData)
		rec := ft.b.back(pkghttp.TimeoutMW(500*time.Millisecond)(ft.h), returnQuery(state, testCode))
		if rec.Code != http.StatusGatewayTimeout {
			t.Fatalf("status = %d, want 504", rec.Code)
		}
		wantNoSetCookie(t, rec)
		ft.result.waitReturns(t, 2)
		ft.result.wantCalls(t, signedIn(testData), failed(FailUnavailable, testData))
	})

	t.Run("Failed ignores its context", func(t *testing.T) {
		ft := newFlowTest(t)
		ft.fake.configure(func(f *fakeWorkOS) { f.status = 500 })
		ft.result.failedWait, ft.result.ignore = "ignore", 800*time.Millisecond
		state := ft.b.begin(t, ft.svc, testData)
		rec := ft.b.back(pkghttp.TimeoutMW(500*time.Millisecond)(ft.h), returnQuery(state, testCode))
		if rec.Code != http.StatusGatewayTimeout {
			t.Fatalf("status = %d, want 504", rec.Code)
		}
		wantNoSetCookie(t, rec)
		ft.result.waitReturns(t, 1)
		ft.result.wantOnly(t, failed(FailUnavailable, testData))
	})
}

func TestW27ConcurrentReturns(t *testing.T) {
	ft := newFlowTest(t)
	ft.fake.configure(func(f *fakeWorkOS) { f.singleUse = true })
	state := ft.b.begin(t, ft.svc, testData)
	cookie := ft.b.cookies[flowCookieName]

	var wg sync.WaitGroup
	recs := make([]*httptest.ResponseRecorder, 2)
	for i := range recs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b := newBrowser(nil)
			b.cookies[flowCookieName] = cookie
			recs[i] = b.back(ft.h, returnQuery(state, testCode))
		}()
	}
	wg.Wait()

	for _, rec := range recs {
		wantCleared(t, rec)
	}
	calls := ft.result.recorded()
	var signIns, expired int
	for _, c := range calls {
		switch c {
		case signedIn(testData):
			signIns++
		case failed(FailExpired, testData):
			expired++
		}
	}
	if len(calls) != 2 || signIns != 1 || expired != 1 {
		t.Fatalf("calls = %+v, want one SignedIn and one Failed(expired, data)", calls)
	}
	wantRequests(t, ft.fake, 2)
}
