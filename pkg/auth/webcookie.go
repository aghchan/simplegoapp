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
	flowVersion = 1
	nonceSize   = 12
	// flowHeader is the layout before data: version, expiry, state, verifier
	// and data's length.
	flowHeader = 1 + 8 + 32 + 32 + 2
)

// flow is what the flow cookie carries from Begin to the callback.
type flow struct {
	expiry          time.Time // whole seconds once sealed
	state, verifier [32]byte
	data            string
}

// encode lays f out as the cookie's plaintext.
func (f flow) encode() []byte {
	b := make([]byte, 0, flowHeader+len(f.data))
	b = append(b, flowVersion)
	b = binary.BigEndian.AppendUint64(b, uint64(f.expiry.Unix()))
	b = append(b, f.state[:]...)
	b = append(b, f.verifier[:]...)
	b = binary.BigEndian.AppendUint16(b, uint16(len(f.data)))
	return append(b, f.data...)
}

// sealFlow returns the flow cookie's value for f. It fails only when rand
// does.
func (this *service) sealFlow(f flow) (string, error) {
	return this.sealBytes(f.encode(), flowCookieName)
}

// sealBytes seals plain under a fresh nonce with name as associated data.
func (this *service) sealBytes(plain []byte, name string) (string, error) {
	nonce := make([]byte, nonceSize, nonceSize+len(plain)+16)
	if _, err := io.ReadFull(this.rand, nonce); err != nil {
		return "", fmt.Errorf("auth: reading a nonce: %w", err)
	}
	sealed := this.flowAEAD().Seal(nonce, nonce, plain, []byte(name))
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// openFlow opens a flow cookie's value. The reason is "" on success, else the
// word the callback logs: too large, tampered, old version or expired. A flow
// opens until the second after its expiry.
func (this *service) openFlow(value string) (flow, string) {
	if len(value) > maxFlowCookie {
		return flow{}, "too large"
	}
	sealed, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(sealed) < nonceSize {
		return flow{}, "tampered"
	}
	plain, err := this.flowAEAD().Open(nil, sealed[:nonceSize], sealed[nonceSize:], []byte(flowCookieName))
	if err != nil || len(plain) == 0 {
		return flow{}, "tampered"
	}
	if plain[0] != flowVersion {
		return flow{}, "old version"
	}
	if len(plain) < flowHeader || len(plain) != flowHeader+int(binary.BigEndian.Uint16(plain[flowHeader-2:])) {
		return flow{}, "tampered"
	}

	expiry := int64(binary.BigEndian.Uint64(plain[1:9]))
	if this.now().Unix() > expiry {
		return flow{}, "expired"
	}
	f := flow{expiry: time.Unix(expiry, 0), data: string(plain[flowHeader:])}
	copy(f.state[:], plain[9:41])
	copy(f.verifier[:], plain[41:73])
	return f, ""
}

// flowAEAD is AES-256-GCM under webKey. It is called only with web sign-in
// on, when webKey is always 32 bytes, so neither constructor can fail.
func (this *service) flowAEAD() cipher.AEAD {
	block, err := aes.NewCipher(this.webKey)
	if err != nil {
		panic(fmt.Sprintf("auth: web sign-in cipher: %v", err))
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(fmt.Sprintf("auth: web sign-in cipher: %v", err))
	}
	return aead
}
