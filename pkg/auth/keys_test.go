package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"reflect"
	"sort"
	"testing"

	"github.com/MicahParks/jwkset"
)

func marshalKey(t *testing.T, key any, kid string, alg jwkset.ALG, use jwkset.USE) jwkset.JWKMarshal {
	t.Helper()
	jwk, err := jwkset.NewJWKFromKey(key, jwkset.JWKOptions{
		Metadata: jwkset.JWKMetadataOptions{KID: kid, ALG: alg, USE: use},
	})
	if err != nil {
		t.Fatal(err)
	}
	return jwk.Marshal()
}

func rsaKey(t *testing.T, bits int) *rsa.PublicKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	return &k.PublicKey
}

func ecKey(t *testing.T, curve elliptic.Curve) *ecdsa.PublicKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(curve, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &k.PublicKey
}

func setBody(t *testing.T, keys ...any) []byte {
	t.Helper()
	raws := make([]json.RawMessage, 0, len(keys))
	for _, k := range keys {
		b, err := json.Marshal(k)
		if err != nil {
			t.Fatal(err)
		}
		raws = append(raws, b)
	}
	body, err := json.Marshal(map[string]any{"keys": raws})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func kids(keys map[string]any) []string {
	out := make([]string, 0, len(keys))
	for k := range keys {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestK6KeyRules(t *testing.T) {
	good := rsaKey(t, 2048)
	goodEC := ecKey(t, elliptic.P256())

	held := []any{
		marshalKey(t, good, "rsa-sig", jwkset.AlgRS256, jwkset.UseSig),
		marshalKey(t, rsaKey(t, 2048), "rsa-bare", "", ""),
		marshalKey(t, goodEC, "ec-es256", jwkset.AlgES256, ""),
	}
	ignored := []any{
		marshalKey(t, rsaKey(t, 1024), "rsa-1024", jwkset.AlgRS256, ""),
		marshalKey(t, rsaKey(t, 2048), "rsa-es256", jwkset.AlgES256, ""),
		marshalKey(t, ecKey(t, elliptic.P256()), "ec-rs256", jwkset.AlgRS256, ""),
		marshalKey(t, ecKey(t, elliptic.P384()), "ec-p384", "", ""),
		marshalKey(t, rsaKey(t, 2048), "", jwkset.AlgRS256, ""),
		marshalKey(t, rsaKey(t, 2048), "rsa-enc", "", jwkset.UseEnc),
	}
	badRaw := []any{
		json.RawMessage(`{"kty":"EC","crv":"P-192","x":"AQ","y":"AQ","kid":"bad"}`),
		json.RawMessage(`{"kty":"foo","kid":"bad2"}`),
		json.RawMessage(`{"kty":"RSA","kid":42}`),
	}

	t.Run("held and ignored", func(t *testing.T) {
		keys, err := parseKeySet(setBody(t, append(append(append([]any{}, ignored...), held...), badRaw...)...))
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"ec-es256", "rsa-bare", "rsa-sig"}
		if got := kids(keys); !reflect.DeepEqual(got, want) {
			t.Fatalf("kids = %v, want %v", got, want)
		}
		if _, ok := keys["rsa-sig"].(*rsa.PublicKey); !ok {
			t.Fatalf("rsa-sig is %T", keys["rsa-sig"])
		}
		if _, ok := keys["ec-es256"].(*ecdsa.PublicKey); !ok {
			t.Fatalf("ec-es256 is %T", keys["ec-es256"])
		}
	})

	for _, bad := range badRaw {
		t.Run("bad entry beside a valid key "+string(bad.(json.RawMessage)), func(t *testing.T) {
			keys, err := parseKeySet(setBody(t, bad, held[0]))
			if err != nil {
				t.Fatal(err)
			}
			if got := kids(keys); !reflect.DeepEqual(got, []string{"rsa-sig"}) {
				t.Fatalf("kids = %v", got)
			}
		})
	}

	t.Run("private keys are skipped", func(t *testing.T) {
		// jwkset parses a full private JWK into *rsa.PrivateKey or
		// *ecdsa.PrivateKey; parseKeySet must hold neither.
		rsaPriv, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		ecPriv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		opts := func(kid string) jwkset.JWKOptions {
			return jwkset.JWKOptions{
				Metadata: jwkset.JWKMetadataOptions{KID: kid},
				Marshal:  jwkset.JWKMarshalOptions{Private: true},
			}
		}
		var entries []any
		for kid, key := range map[string]any{"priv-rsa": rsaPriv, "priv-ec": ecPriv} {
			jwk, err := jwkset.NewJWKFromKey(key, opts(kid))
			if err != nil {
				t.Fatal(err)
			}
			if m := jwk.Marshal(); m.D == "" {
				t.Fatalf("%s: test entry carries no d", kid)
			}
			entries = append(entries, jwk.Marshal())
		}
		keys, err := parseKeySet(setBody(t, append(entries, held[0])...))
		if err != nil {
			t.Fatal(err)
		}
		if got := kids(keys); !reflect.DeepEqual(got, []string{"rsa-sig"}) {
			t.Fatalf("kids = %v, want only rsa-sig", got)
		}
	})

	for name, body := range map[string][]byte{
		"malformed":    []byte(`{"keys":`),
		"empty":        []byte(`{"keys":[]}`),
		"only ignored": setBody(t, ignored...),
	} {
		t.Run("error "+name, func(t *testing.T) {
			if keys, err := parseKeySet(body); err == nil {
				t.Fatalf("want an error, got %v", kids(keys))
			}
		})
	}
}
