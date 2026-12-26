package authtest_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

const (
	testClient   = "client_test"
	testVerifier = "verifier-1"
	maxBody      = 64 << 10
)

func do(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, target, strings.NewReader(body)))
	return w
}

// authorizeQuery is a good authorize request for testVerifier.
func authorizeQuery() url.Values {
	sum := sha256.Sum256([]byte(testVerifier))
	return url.Values{
		"client_id":      {testClient},
		"redirect_uri":   {"https://a.example/auth/web/callback?keep=1"},
		"state":          {"state-1"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
	}
}

func authorize(h http.Handler, query url.Values) *httptest.ResponseRecorder {
	return do(h, http.MethodGet, "/user_management/authorize?"+query.Encode(), "")
}

// newCode runs a good authorize request and returns its code.
func newCode(t *testing.T, h http.Handler) string {
	t.Helper()
	w := authorize(h, authorizeQuery())
	if w.Code != http.StatusFound {
		t.Fatalf("authorize: status %d, body %s", w.Code, w.Body)
	}
	to, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	query := to.Query()
	code := query.Get("code")
	if code == "" {
		t.Fatalf("no code in %s", to)
	}
	query.Del("code")
	if to.Scheme+"://"+to.Host+to.Path != "https://a.example/auth/web/callback" || query.Encode() != "keep=1&state=state-1" {
		t.Fatalf("redirected to %s", to)
	}
	return code
}

// exchangeBody is a good exchange of code, with changes applied over it.
func exchangeBody(t *testing.T, code string, changes map[string]string) string {
	t.Helper()
	fields := map[string]string{
		"client_id":     testClient,
		"client_secret": "secret-1",
		"grant_type":    "authorization_code",
		"code":          code,
		"code_verifier": testVerifier,
	}
	for key, value := range changes {
		fields[key] = value
	}
	body, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func exchange(h http.Handler, body string) *httptest.ResponseRecorder {
	return do(h, http.MethodPost, "/user_management/authenticate", body)
}

func wantUser(t *testing.T, w *httptest.ResponseRecorder, id, email string) {
	t.Helper()
	want := `{"user":{"id":"` + id + `","email":"` + email + `","email_verified":true}}`
	if got := strings.TrimSpace(w.Body.String()); w.Code != http.StatusOK || got != want || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("status %d, type %q, body %s, want 200 %s", w.Code, w.Header().Get("Content-Type"), got, want)
	}
}

func TestF1Exchange(t *testing.T) {
	workos := authtest.NewWorkOS(testClient)

	first := newCode(t, workos)
	wantUser(t, exchange(workos, exchangeBody(t, first, nil)), "user_01TEST", "user_01TEST@example.test")

	workos.SetUser("user_02", "b@example.test")
	second := newCode(t, workos)
	if second == first {
		t.Fatal("two flows share a code")
	}
	wantUser(t, exchange(workos, exchangeBody(t, second, nil)), "user_02", "b@example.test")

	largest := exchangeBody(t, newCode(t, workos), nil)
	largest += strings.Repeat(" ", maxBody-len(largest))
	wantUser(t, exchange(workos, largest), "user_02", "b@example.test")
}

func TestF1Refusals(t *testing.T) {
	for name, change := range map[string]func(url.Values){
		"wrong client id":           func(q url.Values) { q.Set("client_id", "client_other") },
		"no redirect_uri":           func(q url.Values) { q.Del("redirect_uri") },
		"redirect_uri not a URL":    func(q url.Values) { q.Set("redirect_uri", "https://a.example/%zz") },
		"redirect_uri not absolute": func(q url.Values) { q.Set("redirect_uri", "/auth/web/callback") },
		"no code_challenge":         func(q url.Values) { q.Del("code_challenge") },
	} {
		t.Run("authorize/"+name, func(t *testing.T) {
			query := authorizeQuery()
			change(query)
			w := authorize(authtest.NewWorkOS(testClient), query)
			if w.Code != http.StatusBadRequest || w.Header().Get("Location") != "" {
				t.Fatalf("status %d, location %q", w.Code, w.Header().Get("Location"))
			}
		})
	}

	for name, body := range map[string]func(t *testing.T, code string) string{
		"wrong client id": func(t *testing.T, code string) string {
			return exchangeBody(t, code, map[string]string{"client_id": "client_other"})
		},
		"missing secret": func(t *testing.T, code string) string {
			return exchangeBody(t, code, map[string]string{"client_secret": ""})
		},
		"unknown code": func(t *testing.T, code string) string {
			return exchangeBody(t, code+"x", nil)
		},
		"wrong verifier": func(t *testing.T, code string) string {
			return exchangeBody(t, code, map[string]string{"code_verifier": "verifier-2"})
		},
		"not JSON": func(*testing.T, string) string { return "code=1" },
		"64 KiB + 1": func(t *testing.T, code string) string {
			good := exchangeBody(t, code, nil)
			return good + strings.Repeat(" ", maxBody+1-len(good))
		},
	} {
		t.Run("authenticate/"+name, func(t *testing.T) {
			workos := authtest.NewWorkOS(testClient)
			if w := exchange(workos, body(t, newCode(t, workos))); w.Code != http.StatusBadRequest {
				t.Fatalf("status %d, body %s", w.Code, w.Body)
			}
		})
	}

	t.Run("authenticate/used code", func(t *testing.T) {
		workos := authtest.NewWorkOS(testClient)
		body := exchangeBody(t, newCode(t, workos), nil)
		wantUser(t, exchange(workos, body), "user_01TEST", "user_01TEST@example.test")
		if w := exchange(workos, body); w.Code != http.StatusBadRequest {
			t.Fatalf("second use: status %d", w.Code)
		}

		code := newCode(t, workos)
		exchange(workos, exchangeBody(t, code, map[string]string{"code_verifier": "verifier-2"}))
		if w := exchange(workos, exchangeBody(t, code, nil)); w.Code != http.StatusBadRequest {
			t.Fatalf("after a wrong verifier: status %d", w.Code)
		}
	})

	t.Run("authenticate/code over 10 minutes old", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			workos := authtest.NewWorkOS(testClient)
			old := newCode(t, workos)
			time.Sleep(time.Second)
			young := newCode(t, workos)
			time.Sleep(10*time.Minute - time.Second)
			if w := exchange(workos, exchangeBody(t, old, nil)); w.Code != http.StatusBadRequest {
				t.Fatalf("at 10 minutes: status %d", w.Code)
			}
			wantUser(t, exchange(workos, exchangeBody(t, young, nil)), "user_01TEST", "user_01TEST@example.test")
		})
	})
}
