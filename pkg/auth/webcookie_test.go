package auth

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func testFlow(clock *testClock, data string) flow {
	f := flow{expiry: clock.Now().Add(flowCookieTTL).Truncate(time.Second), data: data}
	for i := range f.state {
		f.state[i] = byte(i)
		f.verifier[i] = byte(0xff - i)
	}
	return f
}

func wantFlow(t *testing.T, got, want flow) {
	t.Helper()
	if !got.expiry.Equal(want.expiry) || got.state != want.state || got.verifier != want.verifier || got.data != want.data {
		t.Fatalf("opened flow = %+v, want %+v", got, want)
	}
}

func seal(t *testing.T, s *service, f flow) string {
	t.Helper()
	value, err := s.sealFlow(f)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestW21SealNonce(t *testing.T) {
	s, _, clock := newWebService(t, "")
	f := testFlow(clock, "MARKER-data-7f3a")
	a, b := seal(t, s, f), seal(t, s, f)
	if a == b {
		t.Fatal("two seals of one flow are equal")
	}
	rawA, errA := base64.RawURLEncoding.DecodeString(a)
	rawB, errB := base64.RawURLEncoding.DecodeString(b)
	if errA != nil || errB != nil {
		t.Fatalf("values are not unpadded base64url: %v, %v", errA, errB)
	}
	if bytes.Equal(rawA[:12], rawB[:12]) {
		t.Fatal("the two seals share their 12-byte nonce")
	}
	for _, v := range []string{a, b} {
		got, reason := s.openFlow(v)
		if reason != "" {
			t.Fatalf("openFlow reason = %q, want success", reason)
		}
		wantFlow(t, got, f)
	}

	full := testFlow(clock, strings.Repeat("d", maxFlowData))
	value := seal(t, s, full)
	if len(value) != 1503 {
		t.Fatalf("sealed value of a 1,024-byte data is %d bytes, want 1503", len(value))
	}
	got, reason := s.openFlow(value)
	if reason != "" {
		t.Fatalf("openFlow reason = %q, want success", reason)
	}
	wantFlow(t, got, full)
}

func TestW4CookieOpen(t *testing.T) {
	s, _, clock := newWebService(t, "")
	f := testFlow(clock, "MARKER-data-7f3a")
	good := seal(t, s, f)

	flip := []byte(good)
	if flip[20] == 'A' {
		flip[20] = 'B'
	} else {
		flip[20] = 'A'
	}

	otherName, err := s.sealBytes(s.webKey, f.encode(), "__Host-other")
	if err != nil {
		t.Fatal(err)
	}
	v2 := f.encode()
	v2[0] = 2
	oldVersion, err := s.sealBytes(s.webKey, v2, flowCookieName)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, value, want string
	}{
		{"4,097 bytes", strings.Repeat("A", maxFlowCookie+1), "too large"},
		{"4,096 bytes", strings.Repeat("A", maxFlowCookie), "tampered"},
		{"one byte changed", string(flip), "tampered"},
		{"the last character's spare bits set", good[:len(good)-1] + string(good[len(good)-1]+1), "tampered"},
		{"other associated data", otherName, "tampered"},
		{"not base64url", good[:40] + "=" + good[41:], "tampered"},
		{"too short", good[:10], "tampered"},
		{"version 2", oldVersion, "old version"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, reason := s.openFlow(tt.value); reason != tt.want {
				t.Fatalf("reason = %q, want %q", reason, tt.want)
			}
		})
	}

	t.Run("short body", func(t *testing.T) {
		body := f.encode()
		short, err := s.sealBytes(s.webKey, body[:len(body)-1], flowCookieName)
		if err != nil {
			t.Fatal(err)
		}
		if _, reason := s.openFlow(short); reason != "tampered" {
			t.Fatalf("reason = %q, want tampered", reason)
		}
	})

	t.Run("expiry", func(t *testing.T) {
		s, _, clock := newWebService(t, "")
		clock.now = time.Unix(clock.Now().Unix(), 0)
		f := testFlow(clock, "MARKER-data-7f3a")
		value := seal(t, s, f)
		clock.Advance(flowCookieTTL)
		got, reason := s.openFlow(value)
		if reason != "" {
			t.Fatalf("at 10 minutes: reason = %q, want success", reason)
		}
		wantFlow(t, got, f)
		clock.Advance(time.Second)
		if _, reason := s.openFlow(value); reason != "expired" {
			t.Fatalf("at 10 minutes and 1 s: reason = %q, want expired", reason)
		}
	})
}
