package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

func request(path string, authorization ...string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for _, v := range authorization {
		req.Header.Add("Authorization", v)
	}
	return req
}

func bearer(token string) *http.Request { return request("/api", "Bearer "+token) }

type problemBody struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

func wantProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, code, detail, challenge string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, status, rec.Body)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("Content-Type = %q", got)
	}
	var p problemBody
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.Code != code || p.Detail != detail {
		t.Fatalf("problem = %+v, want %s / %s", p, code, detail)
	}
	if got := rec.Header().Get("WWW-Authenticate"); got != challenge {
		t.Fatalf("WWW-Authenticate = %q, want %q", got, challenge)
	}
}

const (
	challengeStep1 = `Bearer resource_metadata="` + testMetadataURL + `"`
	challengeStep2 = `Bearer error="invalid_token", resource_metadata="` + testMetadataURL + `"`
)

func wantA2(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	wantProblem(t, rec, 401, "unauthorized", "authentication required", challengeStep1)
}

func wantInvalid(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	wantProblem(t, rec, 401, "unauthorized", "invalid token", challengeStep2)
}

func wantOK(t *testing.T, rec *httptest.ResponseRecorder, body string) {
	t.Helper()
	if rec.Code != 200 || rec.Body.String() != body {
		t.Fatalf("got %d %q, want 200 %q", rec.Code, rec.Body, body)
	}
}

func TestA1ValidToken(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s := newTestService(t, iss)
	rec := serve(s, bearer(iss.Token("RS256", iss.Claims("user-1", testResource, time.Now()))))
	wantOK(t, rec, "user-1")
}

func TestA2NoHeader(t *testing.T) {
	iss := authtest.NewIssuer(t)
	rec := serve(newTestService(t, iss), request("/api"))
	t.Logf("status=%d WWW-Authenticate=%q body=%s", rec.Code, rec.Header().Get("WWW-Authenticate"), rec.Body)
	wantA2(t, rec)
}

func TestA3HeaderForms(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s := newTestService(t, iss)
	valid := iss.Token("RS256", iss.Claims("user-1", testResource, time.Now()))

	wantOK(t, serve(s, request("/api", "bearer "+valid)), "user-1")

	for name, req := range map[string]*http.Request{
		"scheme only":   request("/api", "Bearer"),
		"basic":         request("/api", "Basic abc"),
		"space in":      request("/api", "Bearer a b"),
		"two headers":   request("/api", "Bearer "+valid, "Bearer "+valid),
		"one too large": request("/api", "Bearer "+strings.Repeat("a", 8193)),
	} {
		t.Run(name, func(t *testing.T) { wantA2(t, serve(s, req)) })
	}

	wantInvalid(t, serve(s, request("/api", "Bearer "+strings.Repeat("a", 8192))))
}

func TestA4Expiry(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s := newTestService(t, iss)
	now := time.Now()
	with := func(exp any) map[string]any {
		c := iss.Claims("user-1", testResource, now)
		if exp == nil {
			delete(c, "exp")
		} else {
			c["exp"] = exp
		}
		return c
	}
	wantInvalid(t, serve(s, bearer(iss.Token("RS256", with(now.Add(-40*time.Second).Unix())))))
	wantOK(t, serve(s, bearer(iss.Token("RS256", with(now.Add(-20*time.Second).Unix())))), "user-1")
	wantInvalid(t, serve(s, bearer(iss.Token("RS256", with(nil)))))
}

func TestA5NotBefore(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s := newTestService(t, iss)
	now := time.Now()
	c := iss.Claims("user-1", testResource, now)
	c["nbf"] = now.Add(40 * time.Second).Unix()
	wantInvalid(t, serve(s, bearer(iss.Token("RS256", c))))
	c["nbf"] = now.Add(20 * time.Second).Unix()
	wantOK(t, serve(s, bearer(iss.Token("RS256", c))), "user-1")
}

func TestA6WrongIssuer(t *testing.T) {
	iss := authtest.NewIssuer(t)
	c := iss.Claims("user-1", testResource, time.Now())
	c["iss"] = "https://other.example"
	wantInvalid(t, serve(newTestService(t, iss), bearer(iss.Token("RS256", c))))
}

func TestA7Audience(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s := newTestService(t, iss)
	with := func(aud any) string {
		c := iss.Claims("user-1", testResource, time.Now())
		if aud == nil {
			delete(c, "aud")
		} else {
			c["aud"] = aud
		}
		return iss.Token("RS256", c)
	}
	wantOK(t, serve(s, bearer(with(testResource))), "user-1")
	wantOK(t, serve(s, bearer(with([]string{"https://other.example", testResource}))), "user-1")
	for _, aud := range []any{"https://a.example/mcp/", "https://A.EXAMPLE/mcp", nil} {
		wantInvalid(t, serve(s, bearer(with(aud))))
	}
}

func b64(v any) string {
	var b []byte
	switch x := v.(type) {
	case string:
		b = []byte(x)
	default:
		b, _ = json.Marshal(x)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func TestA8Algorithms(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s := newTestService(t, iss)
	c := iss.Claims("user-1", testResource, time.Now())

	rsaPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signWith := func(method jwt.SigningMethod, kid string, key any) string {
		tok := jwt.NewWithClaims(method, jwt.MapClaims(c))
		tok.Header["kid"] = kid
		signed, err := tok.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return signed
	}
	issuerKeys, err := parseKeySet(iss.KeySet())
	if err != nil {
		t.Fatal(err)
	}
	pkix, err := x509.MarshalPKIXPublicKey(issuerKeys["rsa-1"])
	if err != nil {
		t.Fatal(err)
	}
	rawClaims := b64(c)
	rs256 := iss.Token("RS256", c)
	parts := strings.Split(rs256, ".")

	bad := map[string]string{
		"none":          b64(map[string]any{"alg": "none", "kid": "rsa-1"}) + "." + rawClaims + ".",
		"HS256":         signWith(jwt.SigningMethodHS256, "rsa-1", pkix),
		"RS384":         signWith(jwt.SigningMethodRS384, "rsa-1", rsaPriv),
		"RS512":         signWith(jwt.SigningMethodRS512, "rsa-1", rsaPriv),
		"PS256":         signWith(jwt.SigningMethodPS256, "rsa-1", rsaPriv),
		"ES384":         signWith(jwt.SigningMethodES384, "ec-1", p384),
		"no kid":        iss.TokenWithKID("RS256", "", c),
		"header":        b64("not json") + "." + rawClaims + "." + parts[2],
		"payload":       parts[0] + "." + b64("not json") + "." + parts[2],
		"two segments":  parts[0] + "." + parts[1],
		"four segments": rs256 + ".x",
		"kid 42":        b64(map[string]any{"alg": "RS256", "kid": 42}) + "." + rawClaims + "." + parts[2],
		"kid null":      b64(map[string]any{"alg": "RS256", "kid": nil}) + "." + rawClaims + "." + parts[2],
		"alg 42":        b64(map[string]any{"alg": 42, "kid": "rsa-1"}) + "." + rawClaims + "." + parts[2],
	}
	for name, token := range bad {
		t.Run(name, func(t *testing.T) { wantInvalid(t, serve(s, bearer(token))) })
	}
	if n := iss.Fetches(); n != 0 {
		t.Fatalf("fetches = %d before any valid token, want 0", n)
	}

	// Keys are held after one valid token.
	wantOK(t, serve(s, bearer(iss.Token("RS256", c))), "user-1")
	wantInvalid(t, serve(s, bearer(bad["HS256"])))
	wantInvalid(t, serve(s, bearer(iss.TokenWithKID("ES256", "rsa-1", c))))
	wantInvalid(t, serve(s, bearer(iss.TokenWithKID("RS256", "ec-1", c))))
	wantInvalid(t, serve(s, bearer(authtest.NewIssuer(t).Token("RS256", c))))
	wantOK(t, serve(s, bearer(iss.Token("RS256", c))), "user-1")
	wantOK(t, serve(s, bearer(iss.Token("ES256", c))), "user-1")
}

func TestA9Subject(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s := newTestService(t, iss)
	for name, change := range map[string]func(map[string]any){
		"absent":   func(c map[string]any) { delete(c, "sub") },
		"empty":    func(c map[string]any) { c["sub"] = "" },
		"ai_agent": func(c map[string]any) { c["sub_profile"] = "ai_agent" },
	} {
		t.Run(name, func(t *testing.T) {
			c := iss.Claims("user-1", testResource, time.Now())
			change(c)
			wantInvalid(t, serve(s, bearer(iss.Token("RS256", c))))
		})
	}
}

func TestA10QueryToken(t *testing.T) {
	iss := authtest.NewIssuer(t)
	token := iss.Token("RS256", iss.Claims("user-1", testResource, time.Now()))
	wantA2(t, serve(newTestService(t, iss), request("/api?access_token="+token)))
}

func TestA11PublicPathsIgnoreAuthorization(t *testing.T) {
	iss := authtest.NewIssuer(t)
	s := newTestService(t, iss)
	for _, path := range []string{
		"/health", "/health?x=1",
		"/.well-known/oauth-protected-resource",
		"/.well-known/oauth-protected-resource/mcp",
	} {
		for name, headers := range map[string][]string{
			"none": nil, "junk": {"Bearer junk"}, "two": {"Bearer a", "Bearer b"},
		} {
			t.Run(path+" "+name, func(t *testing.T) { wantOK(t, serve(s, request(path, headers...)), "none") })
		}
	}
	for _, path := range []string{
		"/health/", "/HEALTH", "/healthz", "/x/../health",
		"/.well-known/oauth-protected-resource/",
	} {
		t.Run("guarded "+path, func(t *testing.T) { wantA2(t, serve(s, request(path))) })
	}
}

func TestVerifyUnavailableWithNoKeys(t *testing.T) {
	iss := authtest.NewIssuer(t)
	iss.Down()
	s := newTestService(t, iss)
	rec := serve(s, bearer(iss.Token("RS256", iss.Claims("user-1", testResource, time.Now()))))
	wantProblem(t, rec, 503, "unavailable", "sign-in service unavailable", "")
	var warned bool
	for _, e := range s.logger.(*recordingLogger).Entries() {
		warned = warned || strings.HasPrefix(e, "fetching key set")
	}
	if !warned {
		t.Fatalf("no fetching key set warning in %v", s.logger.(*recordingLogger).Entries())
	}
}
