package authtest_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/MicahParks/jwkset"
	"github.com/golang-jwt/jwt/v5"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

func get(t *testing.T, url string, timeout time.Duration) (*http.Response, []byte, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return resp, body, err
}

func parseSet(t *testing.T, raw []byte) map[string]jwkset.JWK {
	t.Helper()
	var set jwkset.JWKSMarshal
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	keys := map[string]jwkset.JWK{}
	for _, m := range set.Keys {
		j, err := jwkset.NewJWKFromMarshal(m, jwkset.JWKMarshalOptions{}, jwkset.JWKValidateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		keys[j.Marshal().KID] = j
	}
	return keys
}

func verify(t *testing.T, token string, key any) *jwt.Token {
	t.Helper()
	parsed, err := jwt.Parse(token, func(*jwt.Token) (any, error) { return key, nil },
		jwt.WithValidMethods([]string{"RS256", "ES256"}), jwt.WithTimeFunc(func() time.Time { return fixedNow }))
	if err != nil {
		t.Fatalf("token does not verify: %v", err)
	}
	return parsed
}

var fixedNow = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

func TestIssuer(t *testing.T) {
	iss := authtest.NewIssuer(t)
	const resource = "https://a.example/mcp"
	claims := iss.Claims("user-1", resource, fixedNow)

	resp, body, err := get(t, iss.JWKSURL(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/json" || iss.Fetches() != 1 {
		t.Fatalf("status %d, type %q, fetches %d", resp.StatusCode, resp.Header.Get("Content-Type"), iss.Fetches())
	}
	if iss.JWKSURL() != iss.URL()+"/oauth2/jwks" {
		t.Fatalf("jwks url %q", iss.JWKSURL())
	}
	keys := parseSet(t, body)
	if len(keys) != 2 {
		t.Fatalf("keys %d", len(keys))
	}
	rsaJWK, ecJWK := keys["rsa-1"], keys["ec-1"]
	rsaPub, ok := rsaJWK.Key().(*rsa.PublicKey)
	if !ok || rsaPub.N.BitLen() != 2048 || rsaJWK.Marshal().ALG != "RS256" || rsaJWK.Marshal().USE != jwkset.UseSig {
		t.Fatalf("rsa-1 wrong: %T", rsaJWK.Key())
	}
	ecPub, ok := ecJWK.Key().(*ecdsa.PublicKey)
	if !ok || ecPub.Curve != elliptic.P256() || ecJWK.Marshal().ALG != "ES256" || ecJWK.Marshal().USE != jwkset.UseSig {
		t.Fatalf("ec-1 wrong: %T", ecJWK.Key())
	}

	for _, c := range []struct {
		alg, kid string
		key      any
	}{{"RS256", "rsa-1", rsaPub}, {"ES256", "ec-1", ecPub}} {
		parsed := verify(t, iss.Token(c.alg, claims), c.key)
		if parsed.Header["kid"] != c.kid {
			t.Fatalf("%s kid %v", c.alg, parsed.Header["kid"])
		}
		mc := parsed.Claims.(jwt.MapClaims)
		exp, _ := mc.GetExpirationTime()
		aud, _ := mc.GetAudience()
		if mc["iss"] != iss.URL() || len(aud) != 1 || aud[0] != resource || mc["sub"] != "user-1" || !exp.Time.Equal(fixedNow.Add(5*time.Minute)) {
			t.Fatalf("%s claims %v", c.alg, mc)
		}
		if _, isString := mc["aud"].(string); !isString {
			t.Fatalf("aud must be a string, got %T", mc["aud"])
		}
	}

	parsed := verify(t, iss.TokenWithKID("ES256", "rsa-1", claims), ecPub)
	if parsed.Header["kid"] != "rsa-1" {
		t.Fatalf("kid %v", parsed.Header["kid"])
	}
	parsed = verify(t, iss.TokenWithKID("RS256", "", claims), rsaPub)
	if _, has := parsed.Header["kid"]; has {
		t.Fatalf("kid header present: %v", parsed.Header)
	}

	if kid := iss.Rotate("RS256"); kid != "rsa-2" {
		t.Fatalf("rotate %q", kid)
	}
	resp, body, err = get(t, iss.JWKSURL(), 5*time.Second)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("after rotate: %v", err)
	}
	keys = parseSet(t, body)
	if len(keys) != 3 || keys["rsa-1"].Key() == nil || keys["rsa-2"].Key() == nil || keys["ec-1"].Key() == nil {
		t.Fatalf("set after rotate: %d keys", len(keys))
	}
	if string(iss.KeySet()) != string(body) {
		t.Fatalf("KeySet differs from the served body")
	}
	parsed = verify(t, iss.Token("RS256", claims), keys["rsa-2"].Key())
	if parsed.Header["kid"] != "rsa-2" {
		t.Fatalf("kid %v", parsed.Header["kid"])
	}
	if kid := iss.Rotate("RS256"); kid != "rsa-3" {
		t.Fatalf("rotate %q", kid)
	}
	if kid := iss.Rotate("ES256"); kid != "ec-2" {
		t.Fatalf("rotate %q", kid)
	}

	before := iss.Fetches()
	iss.Down()
	if _, _, err := get(t, iss.JWKSURL(), 5*time.Second); err == nil {
		t.Fatal("Down: want transport error")
	}
	if iss.Fetches() != before+1 {
		t.Fatalf("Down fetches %d, want %d", iss.Fetches(), before+1)
	}

	before = iss.Fetches()
	iss.Hang()
	start := time.Now()
	if _, _, err := get(t, iss.JWKSURL(), 100*time.Millisecond); err == nil {
		t.Fatal("Hang: want error")
	}
	if time.Since(start) > 300*time.Millisecond || iss.Fetches() != before+1 {
		t.Fatalf("Hang took %v, fetches %d", time.Since(start), iss.Fetches())
	}

	before = iss.Fetches()
	iss.Delay(100 * time.Millisecond)
	start = time.Now()
	resp, _, err = get(t, iss.JWKSURL(), 5*time.Second)
	if err != nil || resp.StatusCode != 200 || time.Since(start) < 100*time.Millisecond || iss.Fetches() != before+1 {
		t.Fatalf("Delay: %v, took %v, fetches %d", err, time.Since(start), iss.Fetches())
	}

	before = iss.Fetches()
	iss.Handle(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) })
	resp, _, err = get(t, iss.JWKSURL(), 5*time.Second)
	if err != nil || resp.StatusCode != http.StatusTeapot || iss.Fetches() != before+1 {
		t.Fatalf("Handle: %v, fetches %d", err, iss.Fetches())
	}

	iss.Up()
	resp, body, err = get(t, iss.JWKSURL(), 5*time.Second)
	if err != nil || resp.StatusCode != 200 || string(body) != string(iss.KeySet()) {
		t.Fatalf("Up: %v", err)
	}

	want := map[string]interface{}{
		"auth_provider": "workos",
		"auth_issuer":   iss.URL(),
		"auth_resource": "r",
		"auth_jwks_url": iss.JWKSURL(),
	}
	if got := iss.Config("r"); !reflect.DeepEqual(got, want) {
		t.Fatalf("config %v", got)
	}
}
