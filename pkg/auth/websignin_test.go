package auth

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

// clickHeaders makes r what a browser sends for a person's click on a link on
// the app's own page.
func clickHeaders(r *http.Request) {
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Sec-Fetch-Mode", "navigate")
	r.Header.Set("Sec-Fetch-Dest", "document")
	r.Header.Set("Sec-Fetch-User", "?1")
}

func beginRequest() *http.Request {
	r := httptest.NewRequest(http.MethodGet, "https://a.example/invite", nil)
	clickHeaders(r)
	return r
}

// flowCookie returns the one Set-Cookie of rec, which must be the flow cookie.
func flowCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != flowCookieName {
		t.Fatalf("Set-Cookie = %v, want one %s", rec.Header().Values("Set-Cookie"), flowCookieName)
	}
	return cookies[0]
}

// wroteNothing fails unless rec has no cookie, no Location and no status.
func wroteNothing(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Header().Get("Set-Cookie") != "" || rec.Header().Get("Location") != "" || rec.Header().Get("Referrer-Policy") != "" {
		t.Fatalf("headers written on an error: %v", rec.Header())
	}
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatalf("response written on an error: status %d, body %q", rec.Code, rec.Body.String())
	}
}

func TestW1Begin(t *testing.T) {
	fake := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(fake.Close)
	s, _, _ := newWebService(t, fake.URL)

	state := bytes.Repeat([]byte{0x5a}, 32)
	verifier := []byte{116, 24, 223, 180, 151, 153, 224, 37, 79, 250, 96, 125, 216, 173, 187, 186, 22, 212, 37, 77, 105, 214, 191, 240, 91, 88, 5, 88, 83, 132, 141, 121}
	s.rand = io.MultiReader(bytes.NewReader(state), bytes.NewReader(verifier), rand.Reader)

	rec := httptest.NewRecorder()
	if err := s.BeginWebSignIn(rec, beginRequest(), "MARKER-data-7f3a"); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", rec.Code)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("Referrer-Policy = %q, want no-referrer", got)
	}

	location := rec.Header().Get("Location")
	prefix := fake.URL + "/user_management/authorize?"
	if !strings.HasPrefix(location, prefix) {
		t.Fatalf("Location = %q, want prefix %q", location, prefix)
	}
	query, err := url.ParseQuery(strings.TrimPrefix(location, prefix))
	if err != nil {
		t.Fatal(err)
	}
	wantState := base64.RawURLEncoding.EncodeToString(state)
	want := map[string]string{
		"response_type":         "code",
		"client_id":             "client_TEST",
		"redirect_uri":          "https://a.example/auth/web/callback",
		"state":                 wantState,
		"code_challenge":        "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
		"code_challenge_method": "S256",
		"provider":              "GoogleOAuth",
	}
	if len(query) != len(want) {
		t.Fatalf("query = %v, want exactly the keys of %v", query, want)
	}
	for k, v := range want {
		if got := query[k]; len(got) != 1 || got[0] != v {
			t.Fatalf("query %s = %q, want %q", k, got, v)
		}
	}
	if len(query.Get("state")) != 43 {
		t.Fatalf("state %q is not 43 characters", query.Get("state"))
	}

	raw := rec.Header().Values("Set-Cookie")
	if len(raw) != 1 {
		t.Fatalf("Set-Cookie = %v, want one", raw)
	}
	for _, attr := range []string{flowCookieName + "=", "; Path=/", "; Max-Age=600", "; HttpOnly", "; Secure", "; SameSite=Lax"} {
		if !strings.Contains(raw[0], attr) {
			t.Fatalf("Set-Cookie %q lacks %q", raw[0], attr)
		}
	}
	c := flowCookie(t, rec)
	f, reason := s.openFlow(c.Value)
	if reason != "" {
		t.Fatalf("openFlow reason = %q", reason)
	}
	if got := base64.RawURLEncoding.EncodeToString(f.verifier[:]); got != "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk" {
		t.Fatalf("cookie verifier = %q, want RFC 7636 Appendix B's", got)
	}
	if got := base64.RawURLEncoding.EncodeToString(f.state[:]); got != query.Get("state") {
		t.Fatalf("cookie state = %q, query state = %q", got, query.Get("state"))
	}
	if f.data != "MARKER-data-7f3a" {
		t.Fatalf("cookie data = %q", f.data)
	}
}

func TestW9BeginData(t *testing.T) {
	s, _, _ := newWebService(t, "")

	invalid := bytes.Repeat([]byte{0xff, 0xfe, 0xc0}, maxFlowData)[:maxFlowData]
	for name, data := range map[string]string{
		"html":         strings.Repeat("<", maxFlowData),
		"invalid utf8": string(invalid),
	} {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			if err := s.BeginWebSignIn(rec, beginRequest(), data); err != nil {
				t.Fatal(err)
			}
			c := flowCookie(t, rec)
			if len(c.Value) >= 1504 {
				t.Fatalf("cookie value is %d bytes, want under 1,504", len(c.Value))
			}
			f, reason := s.openFlow(c.Value)
			if reason != "" || f.data != data {
				t.Fatalf("opened data differs (reason %q)", reason)
			}
		})
	}

	t.Run("1025 bytes", func(t *testing.T) {
		rec := httptest.NewRecorder()
		err := s.BeginWebSignIn(rec, beginRequest(), strings.Repeat("<", maxFlowData+1))
		if !errors.Is(err, ErrDataTooLarge) {
			t.Fatalf("err = %v, want ErrDataTooLarge", err)
		}
		wroteNothing(t, rec)
	})

	t.Run("off", func(t *testing.T) {
		off := NewService(authtest.NewIssuer(t).Config(testResource), &recordingLogger{}, nil)
		if off.WebSignInOn() {
			t.Fatal("WebSignInOn() = true with no auth_client_id")
		}
		if !s.WebSignInOn() {
			t.Fatal("WebSignInOn() = false with auth_client_id set")
		}
		rec := httptest.NewRecorder()
		if err := off.BeginWebSignIn(rec, beginRequest(), "MARKER-data-7f3a"); !errors.Is(err, ErrWebSignInOff) {
			t.Fatalf("err = %v, want ErrWebSignInOff", err)
		}
		wroteNothing(t, rec)
	})
}

func TestW23BeginOrigin(t *testing.T) {
	s, _, _ := newWebService(t, "")
	click := map[string]string{
		"Sec-Fetch-Site": "same-origin",
		"Sec-Fetch-Mode": "navigate",
		"Sec-Fetch-Dest": "document",
		"Sec-Fetch-User": "?1",
	}
	with := func(changes map[string]string) map[string]string {
		h := map[string]string{}
		for k, v := range click {
			h[k] = v
		}
		for k, v := range changes {
			if v == "" {
				delete(h, k)
			} else {
				h[k] = v
			}
		}
		return h
	}
	refused := map[string]map[string]string{
		"cross-site":          with(map[string]string{"Sec-Fetch-Site": "cross-site"}),
		"same-site":           with(map[string]string{"Sec-Fetch-Site": "same-site"}),
		"none":                with(map[string]string{"Sec-Fetch-Site": "none"}),
		"no site":             with(map[string]string{"Sec-Fetch-Site": ""}),
		"image":               with(map[string]string{"Sec-Fetch-Mode": "no-cors", "Sec-Fetch-Dest": "image", "Sec-Fetch-User": ""}),
		"user ?0":             with(map[string]string{"Sec-Fetch-User": "?0"}),
		"user empty":          {"Sec-Fetch-Site": "same-origin", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document", "Sec-Fetch-User": ""},
		"cross-site, no user": with(map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-User": ""}),
		"same-site, no user":  with(map[string]string{"Sec-Fetch-Site": "same-site", "Sec-Fetch-User": ""}),
		"iframe":              with(map[string]string{"Sec-Fetch-Dest": "iframe"}),
		"no mode":             with(map[string]string{"Sec-Fetch-Mode": ""}),
		"no dest":             with(map[string]string{"Sec-Fetch-Dest": ""}),
		"no headers at all":   {},
	}
	for name, headers := range refused {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "https://a.example/invite", nil)
			for k, v := range headers {
				r.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			if err := s.BeginWebSignIn(rec, r, "MARKER-data-7f3a"); !errors.Is(err, ErrCrossSite) {
				t.Fatalf("err = %v, want ErrCrossSite", err)
			}
			wroteNothing(t, rec)
		})
	}

	// A header sent twice is no browser's: one value cannot be trusted over the other.
	for name, second := range map[string]string{"user ?1 twice": "?1", "user ?1 and ?0": "?0"} {
		t.Run(name, func(t *testing.T) {
			r := beginRequest()
			r.Header.Add("Sec-Fetch-User", second)
			rec := httptest.NewRecorder()
			if err := s.BeginWebSignIn(rec, r, "MARKER-data-7f3a"); !errors.Is(err, ErrCrossSite) {
				t.Fatalf("err = %v, want ErrCrossSite", err)
			}
			wroteNothing(t, rec)
		})
	}

	t.Run("click", func(t *testing.T) {
		rec := httptest.NewRecorder()
		if err := s.BeginWebSignIn(rec, beginRequest(), "MARKER-data-7f3a"); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusFound {
			t.Fatalf("status = %d, want 302", rec.Code)
		}
		flowCookie(t, rec)
	})
}

// Safari never sends Sec-Fetch-User, and Chrome leaves it out of a navigation
// nobody pressed for.
func TestG5StartsWithoutSecFetchUser(t *testing.T) {
	noUser := func(r *http.Request) *http.Request {
		clickHeaders(r)
		r.Header.Del("Sec-Fetch-User")
		return r
	}

	t.Run("GET /auth/web/start", func(t *testing.T) {
		bed := newSessionBed(t)
		r := noUser(httptest.NewRequest(http.MethodGet, "https://a.example/auth/web/start?return=/trips/1", nil))
		rec := bed.send(t, r)
		if rec.Code != http.StatusFound {
			t.Fatalf("status = %d to %q, want 302", rec.Code, rec.Header().Get("Location"))
		}
		bed.keepFlow(t, rec, r.URL.Path)
		base, _, _ := strings.Cut(rec.Header().Get("Location"), "?")
		if want := bed.workosSrv.URL + "/user_management/authorize"; base != want {
			t.Fatalf("Location = %q, want %q", base, want)
		}
		flowCookie(t, rec)
	})

	t.Run("BeginWebSignIn", func(t *testing.T) {
		s, _, _ := newWebService(t, "")
		rec := httptest.NewRecorder()
		r := noUser(httptest.NewRequest(http.MethodGet, "https://a.example/invite", nil))
		if err := s.BeginWebSignIn(rec, r, "MARKER-data-7f3a"); err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		if rec.Code != http.StatusFound {
			t.Fatalf("status = %d, want 302", rec.Code)
		}
		flowCookie(t, rec)
	})
}

func TestW21ConcurrentBegin(t *testing.T) {
	s, _, _ := newWebService(t, "")
	const n = 400

	type started struct {
		value, location string
		err             error
	}
	results := make([]started, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			err := s.BeginWebSignIn(rec, beginRequest(), "MARKER-data-7f3a")
			var value string
			if cookies := rec.Result().Cookies(); len(cookies) == 1 {
				value = cookies[0].Value
			}
			results[i] = started{value: value, location: rec.Header().Get("Location"), err: err}
		}()
	}
	wg.Wait()

	nonces := map[string]bool{}
	for i, got := range results {
		if got.err != nil {
			t.Fatalf("call %d: %v", i, got.err)
		}
		sealed, err := base64.RawURLEncoding.DecodeString(got.value)
		if err != nil || len(sealed) < nonceSize {
			t.Fatalf("call %d: cookie value %q does not decode: %v", i, got.value, err)
		}
		nonces[string(sealed[:nonceSize])] = true

		f, reason := s.openFlow(got.value)
		if reason != "" {
			t.Fatalf("call %d: openFlow reason = %q", i, reason)
		}
		u, err := url.Parse(got.location)
		if err != nil {
			t.Fatal(err)
		}
		if state := u.Query().Get("state"); state != base64.RawURLEncoding.EncodeToString(f.state[:]) {
			t.Fatalf("call %d: cookie state does not match Location state %q", i, state)
		}
	}
	if len(nonces) != n {
		t.Fatalf("%d distinct nonces from %d calls", len(nonces), n)
	}
}
