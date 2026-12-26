package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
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

// notNamed is why the account WorkOS describes with email and verified, raw
// JSON values, is not on allowed: "no email", "not verified" or "not on the
// list"; "" when it is on it.
func notNamed(allowed []string, email, verified json.RawMessage) (reason string) {
	var address string
	if json.Unmarshal(email, &address) != nil || !usableAddress(address) {
		return "no email"
	}
	if string(verified) != "true" {
		return "not verified"
	}
	if _, ok := slices.BinarySearch(allowed, strings.ToLower(address)); !ok {
		return "not on the list"
	}
	return ""
}

// named reports whether the app serves the account; with no list it serves
// any. It logs a refusal, with ctx's request id.
func (this *service) named(ctx context.Context, email, verified json.RawMessage) bool {
	if this.allowed == nil {
		return true
	}
	reason := notNamed(this.allowed, email, verified)
	if reason == "" {
		return true
	}
	this.logger.Info("auth: sign-in refused", "reason", reason, "request_id", ctx.Value(pkghttp.RequestIDKey))
	return false
}
