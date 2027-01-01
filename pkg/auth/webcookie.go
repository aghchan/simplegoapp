package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"time"
)

const (
	flowCookieName = "__Host-signin"
	flowCookieTTL  = 10 * time.Minute
	maxFlowData    = 1024 // Begin's data bound
	maxFlowCookie  = 4096 // the most of a flow cookie's value that is read
)

const (
	flowVersion    = 1 // a page's flow
	flowVersionWeb = 2 // the web app's own flow
	nonceSize      = 12
	// flowHeader is the layout before data: version, expiry, state, verifier
	// and data's length.
	flowHeader = 1 + 8 + 32 + 32 + 2
)

// flow is what the flow cookie carries from Begin to the callback.
type flow struct {
	expiry          time.Time // whole seconds once sealed
	state, verifier [32]byte
	data            string
	web             bool // layout version 2: the web app's own flow
}

// encode lays f out as the cookie's plaintext.
func (f flow) encode() []byte {
	b := make([]byte, 0, flowHeader+len(f.data))
	version := byte(flowVersion)
	if f.web {
		version = flowVersionWeb
	}
	b = append(b, version)
	b = binary.BigEndian.AppendUint64(b, uint64(f.expiry.Unix()))
	b = append(b, f.state[:]...)
	b = append(b, f.verifier[:]...)
	b = binary.BigEndian.AppendUint16(b, uint16(len(f.data)))
	return append(b, f.data...)
}

// sealFlow returns the flow cookie's value for f. It fails only when rand
// does.
func (this *service) sealFlow(f flow) (string, error) {
	return this.sealBytes(this.webKey, f.encode(), flowCookieName)
}

// sealBytes seals plain under key and a fresh nonce, with name as associated
// data.
func (this *service) sealBytes(key, plain []byte, name string) (string, error) {
	nonce := make([]byte, nonceSize, nonceSize+len(plain)+16)
	if _, err := io.ReadFull(this.rand, nonce); err != nil {
		return "", fmt.Errorf("auth: reading a nonce: %w", err)
	}
	sealed := aeadOf(key).Seal(nonce, nonce, plain, []byte(name))
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// openBytes opens what sealBytes made under the same key and name, in that one
// spelling. plain holds at least one byte when ok.
func openBytes(key []byte, value, name string) (plain []byte, ok bool) {
	sealed, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(sealed) < nonceSize {
		return nil, false
	}
	// the decoder skips line breaks and ignores the last character's spare bits
	if base64.RawURLEncoding.EncodeToString(sealed) != value {
		return nil, false
	}
	plain, err = aeadOf(key).Open(nil, sealed[:nonceSize], sealed[nonceSize:], []byte(name))
	if err != nil || len(plain) == 0 {
		return nil, false
	}
	return plain, true
}

// openFlow opens a flow cookie's value. The reason is "" on success, else the
// word the callback logs: too large, tampered, old version or expired. A flow
// opens until the second after its expiry. Version 2 is an old version unless
// web sessions are on.
func (this *service) openFlow(value string) (flow, string) {
	if len(value) > maxFlowCookie {
		return flow{}, "too large"
	}
	plain, ok := openBytes(this.webKey, value, flowCookieName)
	if !ok {
		return flow{}, "tampered"
	}
	web := plain[0] == flowVersionWeb && this.webSessions
	if plain[0] != flowVersion && !web {
		return flow{}, "old version"
	}
	if len(plain) < flowHeader || len(plain) != flowHeader+int(binary.BigEndian.Uint16(plain[flowHeader-2:])) {
		return flow{}, "tampered"
	}

	expiry := int64(binary.BigEndian.Uint64(plain[1:9]))
	if this.now().Unix() > expiry {
		return flow{}, "expired"
	}
	f := flow{expiry: time.Unix(expiry, 0), data: string(plain[flowHeader:]), web: web}
	copy(f.state[:], plain[9:41])
	copy(f.verifier[:], plain[41:73])
	return f, ""
}

// aeadOf is AES-256-GCM under key. It is called only with web sign-in on, when
// webKey and appKey are always 32 bytes, so neither constructor can fail.
func aeadOf(key []byte) cipher.AEAD {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(fmt.Sprintf("auth: web sign-in cipher: %v", err))
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(fmt.Sprintf("auth: web sign-in cipher: %v", err))
	}
	return aead
}
