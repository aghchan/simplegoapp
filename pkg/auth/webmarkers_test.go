package auth

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
)

// g1Markers are the fixed markers of G1. The cookie value, the state and the
// verifier of each run are added to them.
var g1Markers = []string{
	"MARKER-apikey",
	testWebSecret,
	testCode,
	"MARKER-desc-7f3a",
	testData,
	"MARKER-access-7f3a",
	"MARKER-refresh-7f3a",
	"MARKER-email-7f3a",
	"MARKER-signedin-error-7f3a",
	"MARKER-signedin-panic-7f3a",
	"MARKER-failed-panic-7f3a",
}

// wantNoMarkers fails if any marker is in a log line or in rec's headers or
// body.
func wantNoMarkers(t *testing.T, log *recordingLogger, rec *httptest.ResponseRecorder, markers []string) {
	t.Helper()
	var places []string
	places = append(places, log.Entries()...)
	for name, values := range rec.Header() {
		places = append(places, name+": "+strings.Join(values, ", "))
	}
	places = append(places, rec.Body.String())
	for _, place := range places {
		for _, m := range markers {
			if m != "" && strings.Contains(place, m) {
				t.Fatalf("marker %q in %q", m, place)
			}
		}
	}
}

func TestG1AuthMarkers(t *testing.T) {
	ret := func(state string) string {
		return returnQuery(state, testCode) + "&error_description=MARKER-desc-7f3a"
	}
	runs := []struct {
		name string
		run  func(t *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder
	}{
		{"signed in", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			return ft.b.back(ft.h, ret(state))
		}},
		{"WorkOS 400", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			ft.fake.configure(func(f *fakeWorkOS) { f.status = http.StatusBadRequest })
			return ft.b.back(ft.h, ret(state))
		}},
		{"WorkOS 500", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			ft.fake.configure(func(f *fakeWorkOS) { f.status = http.StatusInternalServerError })
			return ft.b.back(ft.h, ret(state))
		}},
		{"WorkOS slow", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			ft.fake.configure(func(f *fakeWorkOS) { f.mode = "hang" })
			return ft.b.back(ft.h, ret(state))
		}},
		{"WorkOS down", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			ft.fake.srv.Close()
			return ft.b.back(ft.h, ret(state))
		}},
		{"cancelled at Google", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			return ft.b.back(ft.h, ret(state)+"&error=access_denied")
		}},
		{"cookie missing", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			delete(ft.b.cookies, flowCookieName)
			return ft.b.back(ft.h, ret(state))
		}},
		{"cookie too large", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			ft.b.cookies[flowCookieName] += strings.Repeat("A", maxFlowCookie)
			return ft.b.back(ft.h, ret(state))
		}},
		{"cookie tampered", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			ft.b.cookies[flowCookieName] = "A" + ft.b.cookies[flowCookieName][1:]
			return ft.b.back(ft.h, ret(state))
		}},
		{"cookie expired", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			ft.clock.Advance(flowCookieTTL + time.Second)
			return ft.b.back(ft.h, ret(state))
		}},
		{"state wrong", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			return ft.b.back(ft.h, ret(strings.Repeat("A", 43)))
		}},
		{"code replayed", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			ft.fake.configure(func(f *fakeWorkOS) { f.singleUse = true })
			original := ft.b.cookies[flowCookieName]
			ft.b.back(ft.h, ret(state))
			ft.b.cookies[flowCookieName] = original
			return ft.b.back(ft.h, ret(state))
		}},
		{"SignedIn errors", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			ft.result.signedInErr = errors.New("MARKER-signedin-error-7f3a")
			return ft.b.back(ft.h, ret(state))
		}},
		{"SignedIn panics", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			ft.result.signedInPanic = "MARKER-signedin-panic-7f3a"
			return ft.b.back(ft.h, ret(state))
		}},
		{"SignedIn runs past its deadline", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			ft.result.signedInWait = "ctx"
			return ft.b.back(ft.h, ret(state))
		}},
		{"Failed panics", func(_ *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			ft.result.failedPanic = "MARKER-failed-panic-7f3a"
			return ft.b.back(ft.h, ret(state)+"&error=access_denied")
		}},
		{"SignedIn ignores its context past the timeout", func(t *testing.T, ft *flowTest, state string) *httptest.ResponseRecorder {
			ft.result.signedInWait, ft.result.ignore = "ignore", 700*time.Millisecond
			rec := ft.b.back(pkghttp.TimeoutMW(500*time.Millisecond)(ft.h), ret(state))
			ft.result.waitReturns(t, 2)
			return rec
		}},
	}
	for _, tt := range runs {
		t.Run(tt.name, func(t *testing.T) {
			ft := newFlowTest(t)
			state := ft.b.begin(t, ft.svc, testData)
			cookie := ft.b.cookies[flowCookieName]
			// Opened before the run, which may move the clock past expiry.
			f, reason := ft.svc.openFlow(cookie)
			if reason != "" {
				t.Fatalf("the begin's cookie does not open: %s", reason)
			}
			verifier := base64.RawURLEncoding.EncodeToString(f.verifier[:])
			rec := tt.run(t, ft, state)

			markers := append([]string{cookie, state, verifier}, g1Markers...)
			wantNoMarkers(t, ft.log, rec, markers)

			calls := ft.result.recorded()
			if len(calls) == 0 {
				t.Fatal("the app was told nothing")
			}
			for _, c := range calls {
				if c.data != testData && c.data != "" {
					t.Fatalf("data = %q, want %q or empty", c.data, testData)
				}
			}
		})
	}

	t.Run("Begin refused", func(t *testing.T) {
		svc, log, _ := newWebService(t, "")
		rec := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "https://a.example/invite", nil)
		err := svc.BeginWebSignIn(rec, r, testData)
		if !errors.Is(err, ErrCrossSite) || strings.Contains(err.Error(), "MARKER") {
			t.Fatalf("err = %v, want ErrCrossSite without a marker", err)
		}
		wantNoMarkers(t, log, rec, g1Markers)
	})
}
