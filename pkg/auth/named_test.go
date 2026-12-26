package auth

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

const badFirstEntry = "auth: auth_allowed_emails entry 1 is not an email address"

// addresses is n different addresses, joined by commas.
func addresses(n int) string {
	all := make([]string, n)
	for i := range all {
		all[i] = fmt.Sprintf("person%d@example.test", i)
	}
	return strings.Join(all, ",")
}

func TestNP1Panics(t *testing.T) {
	const (
		notString   = "auth: auth_allowed_emails must be a string"
		secondEntry = "auth: auth_allowed_emails entry 2 is not an email address"
		tooMany     = "auth: auth_allowed_emails holds over 100 addresses"
	)
	for _, tt := range []struct {
		name  string
		value interface{}
		want  string
	}{
		{"a number", 42, notString},
		{"a list", []string{"kim@example.test"}, notString},
		{"nil", nil, notString},
		{"only spaces", "   ", badFirstEntry},
		{"a lone comma", ",", badFirstEntry},
		{"a leading comma", ",kim@example.test", badFirstEntry},
		{"a trailing comma", "kim@example.test,", secondEntry},
		{"a blank entry between two", "kim@example.test, ,ana@example.test", secondEntry},
		{"no @", "kim", badFirstEntry},
		{"nothing before the @", "@example.test", badFirstEntry},
		{"nothing after the @", "kim@", badFirstEntry},
		{"two @", "a@b@example.test", badFirstEntry},
		{"a space inside", "kim smith@example.test", badFirstEntry},
		{"a newline", "kim@example.test\n", badFirstEntry},
		{"the Kelvin sign", "\u212aim@example.test", badFirstEntry},
		{"321 bytes", strings.Repeat("a", 308) + "@example.test", badFirstEntry},
		{"101 addresses", addresses(101), tooMany},
		{"one address 101 times", strings.Repeat("kim@example.test,", 100) + "kim@example.test", tooMany},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config := baseConfig()
			config["auth_allowed_emails"] = tt.value
			if got := panicMessage(t, func() { readConfig(config) }); got != tt.want {
				t.Fatalf("panic = %v, want %q", got, tt.want)
			}
		})
	}

	t.Run("with web sign-in", func(t *testing.T) {
		config := webConfig(authtest.NewIssuer(t), "http://127.0.0.1:1")
		config["auth_allowed_emails"] = ","
		if got := panicMessage(t, func() { readConfig(config) }); got != badFirstEntry {
			t.Fatalf("panic = %v, want %q", got, badFirstEntry)
		}
	})
}

func TestNP1Starts(t *testing.T) {
	const mixed = "  KIM@example.test ,Ana.Named@example.test,kim@example.test"
	named := []string{"ana.named@example.test", "kim@example.test"}

	t.Run("no list", func(t *testing.T) {
		if got := readConfig(baseConfig()).allowed; got != nil {
			t.Errorf("key absent: allowed = %q, want nil", got)
		}
		config := baseConfig()
		config["auth_allowed_emails"] = ""
		if got := readConfig(config).allowed; got != nil {
			t.Errorf("empty value: allowed = %q, want nil", got)
		}
	})

	t.Run("100 addresses", func(t *testing.T) {
		config := baseConfig()
		config["auth_allowed_emails"] = addresses(100)
		if got := len(readConfig(config).allowed); got != 100 {
			t.Errorf("%d addresses, want 100", got)
		}
	})

	t.Run("320 bytes", func(t *testing.T) {
		longest := strings.Repeat("a", 307) + "@example.test"
		config := baseConfig()
		config["auth_allowed_emails"] = longest
		if got := readConfig(config).allowed; !slices.Equal(got, []string{longest}) {
			t.Errorf("allowed = %q, want the address", got)
		}
	})

	t.Run("spaces, case and repeats", func(t *testing.T) {
		config := baseConfig()
		config["auth_allowed_emails"] = mixed
		if got := readConfig(config).allowed; !slices.Equal(got, named) {
			t.Errorf("allowed = %q, want %q", got, named)
		}
	})

	t.Run("with web sign-in", func(t *testing.T) {
		config := webConfig(authtest.NewIssuer(t), "http://127.0.0.1:1")
		config["auth_allowed_emails"] = mixed
		if got := readConfig(config).allowed; !slices.Equal(got, named) {
			t.Errorf("allowed = %q, want %q", got, named)
		}
	})
}
