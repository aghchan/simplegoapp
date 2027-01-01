package auth

import (
	"encoding/binary"
	"time"
)

const (
	appStateName    = "app-state" // the seal's associated data
	appStateTTL     = 10 * time.Minute
	appStateVersion = 1
	maxAppState     = 512 // the most of a state that is read
	// appStateSize is the layout: version, expiry, verifier and challenge.
	appStateSize = 1 + 8 + 32 + 43
)

// appState is what a phone sign-in carries in WorkOS's state from the start to
// the callback; a phone flow keeps no cookie.
type appState struct {
	expiry    time.Time // whole seconds once sealed
	verifier  [32]byte  // the server's own
	challenge string    // the app's, 43 characters
}

// sealState returns the state parameter's value for s. It fails only when rand
// does.
func (this *service) sealState(s appState) (string, error) {
	b := make([]byte, 0, appStateSize)
	b = append(b, appStateVersion)
	b = binary.BigEndian.AppendUint64(b, uint64(s.expiry.Unix()))
	b = append(b, s.verifier[:]...)
	b = append(b, s.challenge...)
	return this.sealBytes(this.appKey, b, appStateName)
}

// openState opens a state parameter's value. The reason is "" on success, else
// too large, tampered, old version or expired. A state opens until the second
// after its expiry.
func (this *service) openState(value string) (s appState, reason string) {
	if len(value) > maxAppState {
		return appState{}, "too large"
	}
	plain, ok := openBytes(this.appKey, value, appStateName)
	if !ok {
		return appState{}, "tampered"
	}
	if plain[0] != appStateVersion {
		return appState{}, "old version"
	}
	if len(plain) != appStateSize {
		return appState{}, "tampered"
	}

	expiry := int64(binary.BigEndian.Uint64(plain[1:9]))
	if this.now().Unix() > expiry {
		return appState{}, "expired"
	}
	s = appState{expiry: time.Unix(expiry, 0), challenge: string(plain[41:])}
	copy(s.verifier[:], plain[9:41])
	return s, ""
}
