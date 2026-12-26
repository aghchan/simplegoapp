package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/postgres"
	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

// exportIndex is the test export's index.html; no other answer holds it.
const exportIndex = "<!doctype html><title>MARKER-index</title><div id=\"root\"></div>"

func testExport() fstest.MapFS {
	return fstest.MapFS{
		"index.html": {Data: []byte(exportIndex)},
		"app.js":     {Data: []byte("console.log('app')")},
	}
}

// countingPostgres is a postgres.Service that only counts its migrations.
type countingPostgres struct {
	postgres.Service
	migrations int
}

func (this *countingPostgres) RunMigrations([]interface{}) { this.migrations++ }

// webAppOptions is one test app. Its zero value is an app with sign-in, web
// sign-in and an app.WebApp serving testExport.
type webAppOptions struct {
	iss    *authtest.Issuer // nil: one of its own
	dist   fs.FS            // nil: testExport
	routes []interface{}
	bare   bool             // routes are the whole slice: no app.WebApp is added
	models []interface{}    // nil: &auth.Session{}
	db     postgres.Service // nil: a countingPostgres
	log    *kvLogger        // nil: a new one
	config *pagesConfig     // nil: a new one

	noService  bool // no auth.NewService
	noClientID bool // the web sign-in keys are empty
	production bool // ENV=PRODUCTION and config.yml; iss is not used
}

// newWebApp builds the app opts describes.
func newWebApp(t *testing.T, opts webAppOptions) (*App, *kvLogger) {
	t.Helper()
	t.Chdir(t.TempDir())

	env, file, issuer, workos := "", "local.yml", "https://auth.example", "https://workos.example"
	if opts.production {
		env, file = "PRODUCTION", "config.yml"
	} else {
		if opts.iss == nil {
			opts.iss = authtest.NewIssuer(t)
		}
		issuer, workos = opts.iss.URL(), "http://127.0.0.1:1"
	}
	t.Setenv("ENV", env)
	yml := fmt.Sprintf("auth:\n  provider: workos\n  issuer: %q\n  resource: %q\n", issuer, a16Resource)
	if !opts.noClientID {
		yml += fmt.Sprintf("  client_id: client_TEST\n  api_key: MARKER-apikey\n  web_secret: %q\n  workos_base_url: %q\n",
			testPagesWebSecret, workos)
	}
	if err := os.WriteFile(file, []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}

	if opts.log == nil {
		opts.log = &kvLogger{}
	}
	orig := newLogger
	newLogger = func() logger.Logger { return opts.log }
	t.Cleanup(func() { newLogger = orig })

	if opts.db == nil {
		opts.db = &countingPostgres{}
	}
	services := []interface{}{func() postgres.Service { return opts.db }}
	if !opts.noService {
		services = append(services, auth.NewService)
	}
	if opts.dist == nil {
		opts.dist = testExport()
	}
	routes := opts.routes
	if !opts.bare {
		routes = append([]interface{}{WebApp(func() fs.FS { return opts.dist })}, routes...)
	}
	if opts.models == nil {
		opts.models = []interface{}{&auth.Session{}}
	}
	if opts.config == nil {
		opts.config = &pagesConfig{}
	}

	return NewApp("localhost", 8080, routes, services, opts.models, opts.config).(*App), opts.log
}

// newSessionDB is a database of its own whose calls a test can count and fail,
// writing to log.
func newSessionDB(t *testing.T, log *kvLogger) *postgrestest.Hooked {
	t.Helper()
	return postgrestest.Hook(postgrestest.New(t, log))
}

// newSessionCookie inserts a session that started at start and returns the
// headers of a request the web app sends with it.
func newSessionCookie(t *testing.T, db postgres.Service, subject string, start time.Time) map[string]string {
	t.Helper()
	id := make([]byte, 32)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(id)
	if err := db.Insert(&auth.Session{
		IDHash:     hash[:],
		Subject:    subject,
		Kind:       "web",
		Email:      subject + "@example.test",
		CreatedAt:  start,
		LastSeenAt: start,
		ExpiresAt:  start.Add(7 * 24 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	return sessionCookieHeader(base64.RawURLEncoding.EncodeToString(id))
}

// sessionCookieHeader is what a page of the app's own origin sends with value
// as its session cookie.
func sessionCookieHeader(value string) map[string]string {
	return map[string]string{"Cookie": "__Host-session=" + value, "Sec-Fetch-Site": "same-origin"}
}
