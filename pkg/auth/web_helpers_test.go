package auth

import (
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

// testWebSecret is a made-up auth_web_secret of exactly 32 bytes.
const testWebSecret = "MARKER-web-secret-32-bytes-long!"

// webConfig is iss's auth config for testResource with web sign-in on and
// WorkOS at base ("" means the default).
func webConfig(iss *authtest.Issuer, base string) map[string]interface{} {
	config := iss.Config(testResource)
	config["auth_client_id"] = "client_TEST"
	config["auth_api_key"] = "MARKER-apikey"
	config["auth_web_secret"] = testWebSecret
	config["auth_workos_base_url"] = base
	return config
}

// newWebService is a service with web sign-in on, WorkOS at base, a recording
// logger and a test clock.
func newWebService(t *testing.T, base string) (*service, *recordingLogger, *testClock) {
	t.Helper()
	log := &recordingLogger{}
	s := NewService(webConfig(authtest.NewIssuer(t), base), log).(*service)
	clock := &testClock{now: time.Now()}
	s.now = clock.Now
	return s, log, clock
}
