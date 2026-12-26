// Package authtest fakes sign-in for tests. Issuer is a loopback token issuer:
// it serves a key set over HTTP, signs tokens with those keys, and can fail,
// stall or delay the key-set endpoint on demand. WorkOS is a fake of the calls
// a web sign-in makes.
package authtest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/MicahParks/jwkset"
	"github.com/golang-jwt/jwt/v5"
)

const jwksPath = "/oauth2/jwks"

type signingKey struct {
	kid  string
	alg  jwkset.ALG
	priv any
	pub  any
}

// Issuer is a started loopback issuer. Create one with NewIssuer.
type Issuer struct {
	t      testing.TB
	server *httptest.Server
	done   chan struct{}

	mu      sync.Mutex
	keys    []signingKey
	current map[string]signingKey // by alg
	counts  map[string]int        // kids handed out per alg
	handler http.HandlerFunc
	fetches int
}

// NewIssuer starts an issuer serving rsa-1 (RS256) and ec-1 (ES256); t.Cleanup
// closes it.
func NewIssuer(t testing.TB) *Issuer {
	t.Helper()
	this := &Issuer{
		t:       t,
		done:    make(chan struct{}),
		current: map[string]signingKey{},
		counts:  map[string]int{},
	}
	this.Rotate("RS256")
	this.Rotate("ES256")
	this.Up()

	mux := http.NewServeMux()
	mux.HandleFunc(jwksPath, this.serve)
	this.server = httptest.NewUnstartedServer(mux)
	// Without keep-alives the client never replays a dropped GET on a reused
	// connection, so each fetch is counted once.
	this.server.Config.SetKeepAlivesEnabled(false)
	this.server.Start()
	t.Cleanup(func() {
		close(this.done)
		this.server.Close()
	})
	return this
}

func (this *Issuer) serve(w http.ResponseWriter, r *http.Request) {
	this.mu.Lock()
	this.fetches++
	h := this.handler
	this.mu.Unlock()
	h(w, r)
}

// URL is the server URL with no trailing slash: the auth_issuer.
func (this *Issuer) URL() string { return this.server.URL }

// JWKSURL is the key-set URL, the default auth_jwks_url.
func (this *Issuer) JWKSURL() string { return this.URL() + jwksPath }

// Config is the auth configuration for an app using this issuer.
func (this *Issuer) Config(resource string) map[string]interface{} {
	return map[string]interface{}{
		"auth_provider": "workos",
		"auth_issuer":   this.URL(),
		"auth_resource": resource,
		"auth_jwks_url": this.JWKSURL(),
	}
}

// Claims are valid claims for subject and resource at now, expiring in five
// minutes.
func (this *Issuer) Claims(subject, resource string, now time.Time) map[string]any {
	return map[string]any{
		"iss": this.URL(),
		"aud": resource,
		"sub": subject,
		"exp": now.Add(5 * time.Minute).Unix(),
	}
}

// Token signs claims with the current key of alg ("RS256" or "ES256"), the
// header kid being that key's.
func (this *Issuer) Token(alg string, claims map[string]any) string {
	this.t.Helper()
	key := this.currentKey(alg)
	return this.sign(key, key.kid, claims)
}

// TokenWithKID is Token with the header kid replaced; "" omits it.
func (this *Issuer) TokenWithKID(alg, kid string, claims map[string]any) string {
	this.t.Helper()
	return this.sign(this.currentKey(alg), kid, claims)
}

func (this *Issuer) currentKey(alg string) signingKey {
	this.t.Helper()
	this.mu.Lock()
	key, ok := this.current[alg]
	this.mu.Unlock()
	if !ok {
		this.t.Fatalf("authtest: unknown alg %q", alg)
	}
	return key
}

func (this *Issuer) sign(key signingKey, kid string, claims map[string]any) string {
	this.t.Helper()
	token := jwt.NewWithClaims(jwt.GetSigningMethod(string(key.alg)), jwt.MapClaims(claims))
	if kid != "" {
		token.Header["kid"] = kid
	}
	signed, err := token.SignedString(key.priv)
	if err != nil {
		this.t.Fatalf("authtest: sign: %v", err)
	}
	return signed
}

// Rotate makes a new current key of alg under the next kid (rsa-N or ec-N) and
// returns that kid. The old key stays in the set.
func (this *Issuer) Rotate(alg string) string {
	this.t.Helper()
	var prefix string
	var priv, pub any
	switch alg {
	case "RS256":
		prefix = "rsa"
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			this.t.Fatalf("authtest: generate rsa key: %v", err)
		}
		priv, pub = k, &k.PublicKey
	case "ES256":
		prefix = "ec"
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			this.t.Fatalf("authtest: generate ec key: %v", err)
		}
		priv, pub = k, &k.PublicKey
	default:
		this.t.Fatalf("authtest: unknown alg %q", alg)
	}

	this.mu.Lock()
	defer this.mu.Unlock()
	this.counts[alg]++
	key := signingKey{
		kid:  fmt.Sprintf("%s-%d", prefix, this.counts[alg]),
		alg:  jwkset.ALG(alg),
		priv: priv,
		pub:  pub,
	}
	this.keys = append(this.keys, key)
	this.current[alg] = key
	return key.kid
}

// KeySet is the key set as served.
func (this *Issuer) KeySet() []byte {
	this.t.Helper()
	this.mu.Lock()
	defer this.mu.Unlock()
	set := jwkset.JWKSMarshal{Keys: make([]jwkset.JWKMarshal, 0, len(this.keys))}
	for _, key := range this.keys {
		jwk, err := jwkset.NewJWKFromKey(key.pub, jwkset.JWKOptions{
			Metadata: jwkset.JWKMetadataOptions{KID: key.kid, ALG: key.alg, USE: jwkset.UseSig},
		})
		if err != nil {
			this.t.Fatalf("authtest: build jwk: %v", err)
		}
		set.Keys = append(set.Keys, jwk.Marshal())
	}
	body, err := json.Marshal(set)
	if err != nil {
		this.t.Fatalf("authtest: marshal key set: %v", err)
	}
	return body
}

// Fetches is the number of requests to the key-set endpoint, in every mode.
func (this *Issuer) Fetches() int {
	this.mu.Lock()
	defer this.mu.Unlock()
	return this.fetches
}

// Up serves the key set at once; it is the initial mode.
func (this *Issuer) Up() {
	this.Handle(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(this.KeySet())
	})
}

// Down drops the connection with no response.
func (this *Issuer) Down() {
	this.Handle(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
}

// Hang answers nothing until the client gives up or the issuer closes.
func (this *Issuer) Hang() {
	this.Handle(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-this.done:
		}
	})
}

// Delay serves the key set after d.
func (this *Issuer) Delay(d time.Duration) {
	this.Handle(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(d):
		case <-r.Context().Done():
			return
		case <-this.done:
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(this.KeySet())
	})
}

// Handle answers key-set requests with h.
func (this *Issuer) Handle(h http.HandlerFunc) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.handler = h
}
