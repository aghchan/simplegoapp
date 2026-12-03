package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/MicahParks/jwkset"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
)

const (
	maxKeySetBytes = 65536
	fetchSpacing   = 10 * time.Second // between fetch starts, failed or not
	refreshAfter   = time.Hour        // since the last success
)

// parseKeySet returns the usable keys of a JWKS body by kid. Entries are
// parsed one by one, so a bad key never fails the set; an error means the body
// is malformed or holds no usable key.
func parseKeySet(body []byte) (map[string]any, error) {
	var set struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := json.Unmarshal(body, &set); err != nil {
		return nil, fmt.Errorf("malformed key set: %w", err)
	}

	keys := map[string]any{}
	for _, raw := range set.Keys {
		var entry jwkset.JWKMarshal
		if json.Unmarshal(raw, &entry) != nil {
			continue
		}
		jwks, err := jwkset.JWKSMarshal{Keys: []jwkset.JWKMarshal{entry}}.JWKSlice()
		if err != nil || len(jwks) != 1 {
			continue
		}
		meta := jwks[0].Marshal()
		if meta.KID == "" || (meta.USE != "" && meta.USE != jwkset.UseSig) {
			continue
		}
		switch key := jwks[0].Key().(type) {
		case *rsa.PublicKey:
			if key.N.BitLen() >= 2048 && (meta.ALG == "" || meta.ALG == jwkset.AlgRS256) {
				keys[meta.KID] = key
			}
		case *ecdsa.PublicKey:
			if key.Curve == elliptic.P256() && (meta.ALG == "" || meta.ALG == jwkset.AlgES256) {
				keys[meta.KID] = key
			}
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("key set holds no usable key")
	}
	return keys, nil
}

func (this *service) setKeys(keys map[string]any) {
	this.keysMu.Lock()
	defer this.keysMu.Unlock()
	this.keys = keys
	this.lastSuccess = this.now()
}

func (this *service) lookup(kid string) (key any, held bool, count int, lastSuccess time.Time) {
	this.keysMu.RLock()
	defer this.keysMu.RUnlock()
	key, held = this.keys[kid]
	return key, held, len(this.keys), this.lastSuccess
}

// fetch makes one attempt at the key set; on any failure the held keys stay.
func (this *service) fetch() {
	ctx, cancel := context.WithTimeout(context.Background(), this.timeout)
	defer cancel()

	status, body, err := pkghttp.GetBytes(ctx, this.jwksURL, maxKeySetBytes)
	if err == nil && status != http.StatusOK {
		err = fmt.Errorf("key set status %d", status)
	}
	var keys map[string]any
	if err == nil {
		keys, err = parseKeySet(body)
	}
	if err != nil {
		this.logger.Warn("fetching key set", "error", err)
		return
	}
	this.setKeys(keys)
}

// start begins a fetch unless one is running, which it returns instead, or one
// started under fetchSpacing ago, when it returns nil. The returned channel
// closes once the fetch has ended and any new keys are held.
func (this *service) start() <-chan struct{} {
	this.fetchMu.Lock()
	defer this.fetchMu.Unlock()
	if this.running != nil {
		return this.running
	}
	now := this.now()
	if !this.lastStart.IsZero() && now.Sub(this.lastStart) < fetchSpacing {
		return nil
	}
	this.lastStart = now
	done := make(chan struct{})
	this.running = done
	go func() {
		this.fetch()
		this.fetchMu.Lock()
		defer this.fetchMu.Unlock()
		this.running = nil
		close(done)
	}()
	return done
}

// key returns the verification key for kid. A held key is returned at once,
// starting a background refresh once the last success is refreshAfter old.
// Otherwise it starts or joins a fetch, waits at most this.timeout for it,
// and judges on the keys held then.
func (this *service) key(ctx context.Context, kid string) (any, error) {
	key, held, _, lastSuccess := this.lookup(kid)
	if held {
		if this.now().Sub(lastSuccess) >= refreshAfter {
			this.start()
		}
		return key, nil
	}

	if done := this.start(); done != nil {
		timer := time.NewTimer(this.timeout)
		defer timer.Stop()
		select {
		case <-done:
		case <-timer.C:
		case <-ctx.Done():
		}
	}

	key, held, count, _ := this.lookup(kid)
	switch {
	case held:
		return key, nil
	case count == 0:
		return nil, ErrUnavailable
	default:
		return nil, ErrInvalidToken
	}
}
