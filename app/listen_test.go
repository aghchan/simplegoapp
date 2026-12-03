package app

import (
	"fmt"
	"os"
	"testing"
)

func setOrUnset(t *testing.T, name string, value *string) {
	t.Helper()
	t.Setenv(name, "")
	if value == nil {
		os.Unsetenv(name)
		return
	}
	os.Setenv(name, *value)
}

func strp(s string) *string { return &s }

func TestListenAddr(t *testing.T) {
	tests := []struct {
		name     string
		host     *string
		port     *string
		wantHost string
		wantPort int
	}{
		{"both unset", nil, nil, "localhost", 8080},
		{"both set", strp("0.0.0.0"), strp("9000"), "0.0.0.0", 9000},
		{"both empty", strp(""), strp(""), "localhost", 8080},
		{"host only", strp("0.0.0.0"), nil, "0.0.0.0", 8080},
		{"port only", nil, strp("9000"), "localhost", 9000},
		{"leading zero", nil, strp("080"), "localhost", 80},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setOrUnset(t, "HOST", tt.host)
			setOrUnset(t, "PORT", tt.port)

			host, port := ListenAddr("localhost", 8080)
			if host != tt.wantHost || port != tt.wantPort {
				t.Fatalf("got %s:%d, want %s:%d", host, port, tt.wantHost, tt.wantPort)
			}
		})
	}
}

func TestListenAddrRejectsBadPort(t *testing.T) {
	for _, v := range []string{"abc", "0", "65536", "-1", " 80", "80.5", "+80"} {
		t.Run(v, func(t *testing.T) {
			t.Setenv("PORT", v)
			want := fmt.Sprintf("PORT must be a port number from 1 to 65535, got %q", v)

			defer func() {
				if r := recover(); r != want {
					t.Fatalf("panic = %v, want %q", r, want)
				}
			}()
			ListenAddr("localhost", 8080)
		})
	}
}
