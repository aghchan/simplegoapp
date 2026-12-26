package auth

import (
	"fmt"
	"slices"
	"strings"
)

const maxAllowed = 100

// readAllowed is auth_allowed_emails, lower-cased, sorted and without repeats;
// nil means the app has no list. It panics on a malformed one, never quoting it.
func readAllowed(config map[string]interface{}) []string {
	value, ok := config["auth_allowed_emails"]
	if !ok {
		return nil
	}
	list, ok := value.(string)
	if !ok {
		panic("auth: auth_allowed_emails must be a string")
	}
	if list == "" {
		return nil
	}

	entries := strings.Split(list, ",")
	if len(entries) > maxAllowed {
		panic(fmt.Sprintf("auth: auth_allowed_emails holds over %d addresses", maxAllowed))
	}
	for i, entry := range entries {
		entry = strings.Trim(entry, " ")
		local, domain, _ := strings.Cut(entry, "@")
		if !usableAddress(entry) || local == "" || domain == "" || strings.Contains(domain, "@") {
			panic(fmt.Sprintf("auth: auth_allowed_emails entry %d is not an email address", i+1))
		}
		entries[i] = strings.ToLower(entry)
	}
	slices.Sort(entries)
	return slices.Compact(entries)
}

// usableAddress reports whether s is 1 to 320 bytes, all in 0x21-0x7e. Check it
// before lower-casing: Go folds the Kelvin sign to k, one address to another.
func usableAddress(s string) bool {
	if s == "" || len(s) > maxEmail {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}
	return true
}
