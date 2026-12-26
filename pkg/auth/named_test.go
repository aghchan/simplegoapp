package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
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

const (
	testAllowed = "Ana.Named@example.test, kim@example.test"
	refusedLine = "auth: sign-in refused"
)

// newNamedService is a service whose auth_allowed_emails is allowed. When the
// test ends it fails if a log line holds an address of the list.
func newNamedService(t *testing.T, iss *authtest.Issuer, allowed string) (*service, *recordingLogger) {
	t.Helper()
	config := iss.Config(testResource)
	config["auth_allowed_emails"] = allowed
	log := &recordingLogger{}
	t.Cleanup(func() {
		for _, entry := range strings.Split(allowed, ",") {
			entry = strings.Trim(entry, " ")
			wantNotLogged(t, log, entry)
			wantNotLogged(t, log, strings.ToLower(entry))
		}
	})
	return NewService(config, log, nil).(*service), log
}

func wantNotLogged(t *testing.T, log *recordingLogger, address string) {
	t.Helper()
	if address == "" {
		return
	}
	for _, line := range log.Entries() {
		if strings.Contains(line, address) {
			t.Errorf("log line %q holds the address %q", line, address)
		}
	}
}

// wantRefusals fails unless exactly n lines are refusals, each for reason.
func wantRefusals(t *testing.T, log *recordingLogger, reason string, n int) {
	t.Helper()
	got := 0
	for _, line := range log.Entries() {
		if !strings.Contains(line, refusedLine) {
			continue
		}
		got++
		if !strings.Contains(line, reason) {
			t.Errorf("refusal line %q, want the reason %q", line, reason)
		}
	}
	if got != n {
		t.Errorf("%d refusal lines, want %d: %q", got, n, log.Entries())
	}
}

// longAddress is an address of n bytes.
func longAddress(n int) string {
	const domain = "@example.test"
	return strings.Repeat("a", n-len(domain)) + domain
}

type claimCase struct {
	name    string
	allowed string         // "" is testAllowed
	claims  map[string]any // email and email_verified; a claim left out is absent
	reason  string         // "" when the account is named
}

func claimCases() []claimCase {
	const (
		noEmail     = "no email"
		notVerified = "not verified"
		notOnList   = "not on the list"
	)
	pair := func(email, verified any) map[string]any {
		return map[string]any{"email": email, "email_verified": verified}
	}
	return []claimCase{
		{name: "named", claims: pair("ana.named@example.test", true)},
		{name: "named, in other case", claims: pair("ANA.Named@Example.Test", true)},
		{name: "the second of the list", claims: pair("kim@example.test", true)},
		{name: "320 bytes", allowed: longAddress(320), claims: pair(longAddress(320), true)},

		{name: "another address", claims: pair("other@example.test", true), reason: notOnList},
		{name: "without its dot", claims: pair("ananamed@example.test", true), reason: notOnList},

		{name: "verified a string", claims: pair("ana.named@example.test", "true"), reason: notVerified},
		{name: "verified a number", claims: pair("ana.named@example.test", 1), reason: notVerified},
		{name: "verified false", claims: pair("ana.named@example.test", false), reason: notVerified},
		{name: "verified null", claims: pair("ana.named@example.test", nil), reason: notVerified},
		{name: "verified absent", claims: map[string]any{"email": "ana.named@example.test"}, reason: notVerified},

		{name: "no claims", claims: map[string]any{}, reason: noEmail},
		{name: "email absent", claims: map[string]any{"email_verified": true}, reason: noEmail},
		{name: "email a number", claims: pair(7, true), reason: noEmail},
		{name: "email null", claims: pair(nil, true), reason: noEmail},
		{name: "email empty", claims: pair("", true), reason: noEmail},
		{name: "the Kelvin sign", claims: pair("\u212aim@example.test", true), reason: noEmail},
		{name: "a space", claims: pair("ana named@example.test", true), reason: noEmail},
		{name: "a control byte", claims: pair("kim\u0007@example.test", true), reason: noEmail},
		{name: "321 bytes", claims: pair(longAddress(321), true), reason: noEmail},
	}
}

// tokenWith is a valid token for user-1 with extra added to its claims.
func tokenWith(iss *authtest.Issuer, extra map[string]any) string {
	claims := iss.Claims("user-1", testResource, time.Now())
	for name, value := range extra {
		claims[name] = value
	}
	return iss.Token("RS256", claims)
}

// guards are the two middlewares a bearer token goes through.
var guards = map[string]func(*service) pkghttp.Middleware{
	"Middleware":        (*service).Middleware,
	"SessionMiddleware": (*service).SessionMiddleware,
}

// serveCounted runs a request with token through guard, under the request id
// np-request, and returns the answer and how often the handler ran. The
// handler answers the caller's subject.
func serveCounted(guard pkghttp.Middleware, token string) (*httptest.ResponseRecorder, int) {
	runs := 0
	req := bearer(token)
	req = req.WithContext(context.WithValue(req.Context(), pkghttp.RequestIDKey, "np-request"))
	rec := httptest.NewRecorder()
	guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		runs++
		id, _ := FromContext(r.Context())
		_, _ = w.Write([]byte(id.Subject))
	})).ServeHTTP(rec, req)
	return rec, runs
}

func TestNP4Claims(t *testing.T) {
	iss := authtest.NewIssuer(t)
	for _, tt := range claimCases() {
		allowed := tt.allowed
		if allowed == "" {
			allowed = testAllowed
		}
		for name, guard := range guards {
			t.Run(tt.name+"/"+name, func(t *testing.T) {
				s, log := newNamedService(t, iss, allowed)
				rec, runs := serveCounted(guard(s), tokenWith(iss, tt.claims))

				if tt.reason == "" {
					wantOK(t, rec, "user-1")
					if runs != 1 {
						t.Errorf("the handler ran %d times, want 1", runs)
					}
					wantRefusals(t, log, "", 0)
					return
				}

				wantProblem(t, rec, 403, "forbidden", "this account may not use this app", "")
				if runs != 0 {
					t.Errorf("the handler ran %d times, want 0", runs)
				}
				wantRefusals(t, log, tt.reason, 1)
				wantRefusals(t, log, "np-request", 1)
				if email, ok := tt.claims["email"].(string); ok && email != "" {
					wantNotLogged(t, log, email)
					if strings.Contains(rec.Body.String(), email) {
						t.Errorf("the body holds the address: %s", rec.Body)
					}
				}
			})
		}
	}

	t.Run("Verify", func(t *testing.T) {
		s, _ := newNamedService(t, iss, testAllowed)
		id, err := s.Verify(context.Background(), tokenWith(iss, map[string]any{"email": "other@example.test", "email_verified": true}))
		if !errors.Is(err, ErrNotAllowed) || id != (Identity{}) {
			t.Errorf("Verify = %+v, %v, want a zero Identity and ErrNotAllowed", id, err)
		}
	})
}

// A bad token is refused as one, and never learns that there is a list.
func TestNP4BadTokens(t *testing.T) {
	iss := authtest.NewIssuer(t)
	with := func(name string, value any) map[string]any {
		return map[string]any{"email": "other@example.test", "email_verified": true, name: value}
	}
	for name, token := range map[string]string{
		"expired":          tokenWith(iss, with("exp", time.Now().Add(-time.Hour).Unix())),
		"another resource": tokenWith(iss, with("aud", "https://b.example/mcp")),
		"another signer":   tokenWith(authtest.NewIssuer(t), with("iss", iss.URL())),
	} {
		t.Run(name, func(t *testing.T) {
			s, log := newNamedService(t, iss, testAllowed)
			rec, runs := serveCounted(s.Middleware(), token)
			wantInvalid(t, rec)
			if runs != 0 {
				t.Errorf("the handler ran %d times, want 0", runs)
			}
			wantRefusals(t, log, "", 0)
		})
	}
}

func TestNP5NoListTokens(t *testing.T) {
	iss := authtest.NewIssuer(t)
	absent := newTestService(t, iss)
	empty, emptyLog := newNamedService(t, iss, "")
	for name, bed := range map[string]struct {
		s   *service
		log *recordingLogger
	}{
		"key absent": {absent, absent.logger.(*recordingLogger)},
		"key empty":  {empty, emptyLog},
	} {
		for _, tt := range claimCases() {
			for guardName, guard := range guards {
				t.Run(name+"/"+tt.name+"/"+guardName, func(t *testing.T) {
					rec, _ := serveCounted(guard(bed.s), tokenWith(iss, tt.claims))
					wantOK(t, rec, "user-1")
					wantRefusals(t, bed.log, "", 0)
				})
			}
		}
	}
}
