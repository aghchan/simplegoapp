package auth

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

func testState(clock *testClock) appState {
	st := appState{
		expiry:    clock.Now().Add(10 * time.Minute).Truncate(time.Second),
		challenge: strings.Repeat("c", 42) + "A",
	}
	for i := range st.verifier {
		st.verifier[i] = byte(0xff - i)
	}
	return st
}

// stateBytes is st's plaintext as the design lays it out, built apart from the
// code under test.
func stateBytes(st appState) []byte {
	b := binary.BigEndian.AppendUint64([]byte{1}, uint64(st.expiry.Unix()))
	b = append(b, st.verifier[:]...)
	return append(b, st.challenge...)
}

func sealAppState(t *testing.T, s *service, st appState) string {
	t.Helper()
	value, err := s.sealState(st)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func sealWith(t *testing.T, s *service, key, plain []byte, name string) string {
	t.Helper()
	value, err := s.sealBytes(key, plain, name)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func wantState(t *testing.T, s *service, value string, want appState) {
	t.Helper()
	got, reason := s.openState(value)
	if reason != "" {
		t.Fatalf("openState reason = %q, want success", reason)
	}
	if !got.expiry.Equal(want.expiry) || got.verifier != want.verifier || got.challenge != want.challenge {
		t.Fatalf("opened state = %+v, want %+v", got, want)
	}
}

func TestAppState(t *testing.T) {
	s, _, clock := newWebService(t, "")
	clock.now = time.Unix(clock.Now().Unix(), 0)
	st := testState(clock)
	good := sealAppState(t, s, st)

	t.Run("the sealed form", func(t *testing.T) {
		if len(good) != 150 {
			t.Fatalf("a sealed state is %d characters, want 150", len(good))
		}
		key, err := hkdf.Key(sha256.New, []byte(testWebSecret), nil, "simplegoapp auth app sign-in v1", 32)
		if err != nil {
			t.Fatal(err)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			t.Fatal(err)
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			t.Fatal(err)
		}
		sealed, err := base64.RawURLEncoding.DecodeString(good)
		if err != nil {
			t.Fatal(err)
		}
		plain, err := aead.Open(nil, sealed[:12], sealed[12:], []byte("app-state"))
		if err != nil {
			t.Fatal(err)
		}
		if want := stateBytes(st); len(plain) != 84 || !bytes.Equal(plain, want) {
			t.Fatalf("plaintext = %x, want %x", plain, want)
		}
	})

	t.Run("opens as sealed", func(t *testing.T) {
		again := sealAppState(t, s, st)
		if again == good {
			t.Fatal("two seals of one state are equal")
		}
		wantState(t, s, good, st)
		wantState(t, s, again, st)
	})

	flip := []byte(good)
	if flip[75] == 'A' {
		flip[75] = 'B'
	} else {
		flip[75] = 'A'
	}
	version2 := stateBytes(st)
	version2[0] = 2
	plain := stateBytes(st)

	tests := []struct {
		name, value, want string
	}{
		{"513 bytes", strings.Repeat("A", 513), "too large"},
		{"512 bytes", strings.Repeat("A", 512), "tampered"},
		{"one character changed", string(flip), "tampered"},
		{"the last character's spare bits set", good[:149] + string(good[149]+1), "tampered"},
		{"a line break inside", good[:75] + "\r\n" + good[75:], "tampered"},
		{"empty", "", "tampered"},
		{"not base64url", "not base64url!", "tampered"},
		{"version 2", sealWith(t, s, s.appKey, version2, "app-state"), "old version"},
		{"83 bytes", sealWith(t, s, s.appKey, plain[:83], "app-state"), "tampered"},
		{"85 bytes", sealWith(t, s, s.appKey, append(plain[:84:84], 'c'), "app-state"), "tampered"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, reason := s.openState(tt.value)
			if reason != tt.want {
				t.Fatalf("reason = %q, want %q", reason, tt.want)
			}
			if got != (appState{}) {
				t.Fatal("a refused state came back with its contents")
			}
		})
	}

	t.Run("expiry", func(t *testing.T) {
		clock.now = st.expiry
		wantState(t, s, good, st)
		clock.Advance(time.Second)
		if _, reason := s.openState(good); reason != "expired" {
			t.Fatalf("one second after the expiry: reason = %q, want expired", reason)
		}
	})
}

func TestS21Keys(t *testing.T) {
	s, _, clock := newWebService(t, "")
	st := testState(clock)

	for name, value := range map[string]string{
		"a flow cookie":              seal(t, s, testFlow(clock, "MARKER-data-7f3a")),
		"a state under the flow key": sealWith(t, s, s.webKey, stateBytes(st), "app-state"),
	} {
		if _, reason := s.openState(value); reason != "tampered" {
			t.Errorf("%s as a state: reason = %q, want tampered", name, reason)
		}
	}
	if _, reason := s.openFlow(sealAppState(t, s, st)); reason != "tampered" {
		t.Errorf("a state as a flow cookie: reason = %q, want tampered", reason)
	}
}
