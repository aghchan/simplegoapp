// Package auth verifies sign-in tokens issued by an external authorization
// server and publishes the protected-resource metadata clients use to find it.
package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/postgres"
)

// ErrInvalidToken is returned for every token that fails verification.
var ErrInvalidToken = errors.New("auth: invalid token")

// ErrUnavailable is returned when the key set cannot be had to decide.
var ErrUnavailable = errors.New("auth: sign-in service unavailable")

// ErrNotAllowed is returned for a valid token whose account is not on the app's list.
var ErrNotAllowed = errors.New("auth: account not allowed")

// Identity is the verified caller.
type Identity struct {
	Subject string // the token's sub
}

// ResourceMetadata is the protected-resource metadata document (RFC 9728).
type ResourceMetadata struct {
	Resource             string   `json:"resource"`
	AuthorizationServers []string `json:"authorization_servers"`
	BearerMethods        []string `json:"bearer_methods_supported"`
}

type Service interface {
	// Verify checks a bearer token and returns who it names. It returns
	// ErrInvalidToken, ErrNotAllowed or ErrUnavailable on failure.
	Verify(ctx context.Context, token string) (Identity, error)
	// Middleware guards every route except the public ones.
	Middleware() pkghttp.Middleware
	// SessionMiddleware is Middleware for an app with sessions: a caller is
	// a bearer token's; once EnableWebSessions was called, also the session
	// cookie's; once EnableAppSignIn was called, also an app session token's.
	// Its answers carry Cache-Control: no-store.
	SessionMiddleware() pkghttp.Middleware
	// EnableWebSessions turns web sessions on and returns their handlers.
	// Call it at most once, at startup, before anything is served. It panics
	// without a postgres.Service.
	EnableWebSessions() WebRoutes
	// EnableAppSignIn turns phone sign-in on and returns its handlers. Call it
	// at most once, at startup, before anything is served. It panics without a
	// postgres.Service, with web sign-in off or without auth_app_redirect_uri.
	EnableAppSignIn() AppRoutes
	ResourceMetadata() ResourceMetadata
	// MetadataPaths are the public paths serving the metadata document.
	MetadataPaths() []string
	// PublicPaths are the paths sign-in leaves public: /health, then
	// MetadataPaths(); a fresh copy.
	PublicPaths() []string
	// BeginWebSignIn starts a web sign-in from a navigation that a page of the
	// app's own origin made: it sets the flow cookie, carrying data (at most
	// 1,024 bytes) to the callback, and redirects to WorkOS. With web sessions
	// on, one that carries a live session ends here instead: in one call to
	// WebCallback's result, or two when SignedIn fails, and a 303 to the path
	// it returns. It returns ErrWebSignInOff (auth_client_id is not set, or web
	// sessions are on and the app has no app.WebSignIn result),
	// ErrDataTooLarge or ErrCrossSite, in that order, having written nothing.
	BeginWebSignIn(w http.ResponseWriter, r *http.Request, data string) error
	// WebSignInOn reports whether auth_client_id is set. It can be true while
	// BeginWebSignIn returns ErrWebSignInOff.
	WebSignInOn() bool
	// WebCallback is the handler for GET /auth/web/callback: it ends each
	// flow in one call to result and answers 303 to the path result
	// returns. budget is the request's TimeoutMW budget; the callback's
	// deadlines are 5 s, budget - 2 s and budget - 1 s from its start. It
	// panics, when called, on a budget under 8 s or with web sign-in off.
	// Call it at startup, before anything is served: with web sessions on,
	// BeginWebSignIn uses the last call's result and deadlines. result is nil
	// only for an app with web sessions and no app.WebSignIn.
	WebCallback(result WebSignInResult, budget time.Duration) http.Handler
}

type service struct {
	settings
	logger logger.Logger
	db     postgres.Service

	now       func() time.Time
	timeout   time.Duration
	rand      io.Reader          // state, verifier and nonces; crypto/rand.Reader in production
	deadlines *callbackDeadlines // nil in production; tests in package auth replace the derived deadlines
	exchanges *exchangeLimit

	keysMu      sync.RWMutex
	keys        map[string]any // kid -> *rsa.PublicKey or *ecdsa.PublicKey
	lastSuccess time.Time

	fetchMu   sync.Mutex
	running   chan struct{} // non-nil while a fetch runs; closed when it ends
	lastStart time.Time

	webSessions bool      // set by EnableWebSessions at startup, read-only once serving
	recorded    *callback // the last WebCallback's, as webSessions is; nil until then
	appSignIn   bool      // set by EnableAppSignIn at startup, read-only once serving

	slots     *sessionLimit
	sweepMu   sync.Mutex
	lastSweep time.Time // zero until the first sweep
}

// NewService reads config, panics on a misconfiguration and logs whether only
// named people can sign in. It fetches nothing. Only sessions use db: without
// them it may be nil.
func NewService(config map[string]interface{}, logger logger.Logger, db postgres.Service) Service {
	s := readConfig(config)
	if s.allowed == nil {
		logger.Warn("auth: anyone can sign in")
	} else {
		logger.Info("auth: only named people can sign in", "count", len(s.allowed))
	}
	return &service{
		settings:  s,
		logger:    logger,
		db:        db,
		now:       time.Now,
		timeout:   5 * time.Second,
		rand:      rand.Reader,
		exchanges: &exchangeLimit{},
		slots:     &sessionLimit{},
	}
}

func (this *service) ResourceMetadata() ResourceMetadata {
	return ResourceMetadata{
		Resource:             this.resource,
		AuthorizationServers: []string{this.issuer},
		BearerMethods:        []string{"header"},
	}
}

func (this *service) MetadataPaths() []string {
	return append([]string(nil), this.metadataPaths...)
}

func (this *service) PublicPaths() []string {
	return append([]string(nil), this.publicPaths...)
}
