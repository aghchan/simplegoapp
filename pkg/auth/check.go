package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"slices"
)

const (
	idLength           = 32
	checkLength        = 16
	checkedValueLength = 64 // base64url of 48 bytes, unpadded
	checkKeyInfo       = "simplegoapp auth check v1"
)

// checkedValue is id, 32 random bytes, as its client holds it: id and 16 bytes
// that only this app, with its present list, can make for kind.
func (this *service) checkedValue(kind string, id []byte) string {
	return base64.RawURLEncoding.EncodeToString(slices.Concat(id, this.checkBytes(kind, id)))
}

// checkedID is the id in value; ok is false when value is not one that
// checkedValue made for kind.
func (this *service) checkedID(kind, value string) (id []byte, ok bool) {
	if len(value) != checkedValueLength {
		return nil, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(raw) != idLength+checkLength {
		return nil, false
	}
	id = raw[:idLength]
	if !hmac.Equal(raw[idLength:], this.checkBytes(kind, id)) {
		return nil, false
	}
	return id, true
}

// checkBytes ends kind with a zero byte, so no kind and id can read as another
// kind and id.
func (this *service) checkBytes(kind string, id []byte) []byte {
	mac := hmac.New(sha256.New, this.checkKey)
	mac.Write([]byte(kind))
	mac.Write([]byte{0})
	mac.Write(id)
	return mac.Sum(nil)[:checkLength]
}
