package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

func do(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, target, strings.NewReader(body)))
	return w
}

// flowUser is the body a whole flow through h ends in.
func flowUser(t *testing.T, h http.Handler) string {
	t.Helper()
	sum := sha256.Sum256([]byte("verifier-1"))
	w := do(h, http.MethodGet, "/user_management/authorize?"+url.Values{
		"client_id":      {"client_test"},
		"redirect_uri":   {"https://a.example/auth/web/callback"},
		"state":          {"state-1"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
	}.Encode(), "")
	to, err := url.Parse(w.Header().Get("Location"))
	if err != nil || w.Code != http.StatusFound {
		t.Fatalf("authorize: status %d, %v", w.Code, err)
	}
	body, err := json.Marshal(map[string]string{
		"client_id":     "client_test",
		"client_secret": "secret-1",
		"code":          to.Query().Get("code"),
		"code_verifier": "verifier-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	w = do(h, http.MethodPost, "/user_management/authenticate", string(body))
	if w.Code != http.StatusOK {
		t.Fatalf("authenticate: status %d, body %s", w.Code, w.Body)
	}
	return strings.TrimSpace(w.Body.String())
}

func TestF1FakeUser(t *testing.T) {
	h := handler(authtest.NewWorkOS("client_test"))
	const (
		defaultUser = `{"user":{"id":"user_01TEST","email":"user_01TEST@example.test","email_verified":true}}`
		changedUser = `{"user":{"id":"user_02","email":"b@example.test","email_verified":true}}`
		change      = `{"id":"user_02","email":"b@example.test"}`
	)

	for name, c := range map[string]struct {
		method, body string
		want         int
	}{
		"GET":        {http.MethodGet, change, http.StatusNotFound},
		"not JSON":   {http.MethodPost, "id=user_02", http.StatusBadRequest},
		"no email":   {http.MethodPost, `{"id":"user_02"}`, http.StatusBadRequest},
		"no id":      {http.MethodPost, `{"email":"b@example.test"}`, http.StatusBadRequest},
		"64 KiB + 1": {http.MethodPost, change + strings.Repeat(" ", 64<<10+1-len(change)), http.StatusBadRequest},
	} {
		if w := do(h, c.method, "/_fake/user", c.body); w.Code != c.want {
			t.Errorf("%s: status %d, want %d", name, w.Code, c.want)
		}
		if got := flowUser(t, h); got != defaultUser {
			t.Errorf("%s: the flow answers %s", name, got)
		}
	}

	if w := do(h, http.MethodPost, "/_fake/user", change); w.Code != http.StatusNoContent {
		t.Fatalf("status %d, body %s", w.Code, w.Body)
	}
	if got := flowUser(t, h); got != changedUser {
		t.Fatalf("the flow answers %s, want %s", got, changedUser)
	}
}
