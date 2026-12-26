package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/http/apierror"
	"github.com/aghchan/simplegoapp/pkg/postgres"
)

var (
	errSessionRefused     = errors.New("auth: session refused")
	errSessionUnavailable = errors.New("auth: session lookup failed")
)

type sessionKey struct{}

// sessionCaller is what a request resolved by a session carries beside its
// Identity.
type sessionCaller struct {
	hash        []byte
	kind, email string
}

// sessionFrom returns the session that resolved this request's caller; ok is
// false for a caller with a connector token.
func sessionFrom(ctx context.Context) (sessionCaller, bool) {
	caller, ok := ctx.Value(sessionKey{}).(sessionCaller)
	return caller, ok
}

// SessionMiddleware leaves exactly PublicPaths() public, as Middleware does.
func (this *service) SessionMiddleware() pkghttp.Middleware {
	public := this.publicSet()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if public[r.URL.Path] {
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Set("Cache-Control", "no-store")
			// Any Authorization header, an empty one included, means the
			// caller is not the browser's session.
			if len(r.Header.Values("Authorization")) > 0 {
				this.serveBearer(w, r, next)
				return
			}

			var cookies []*http.Cookie
			if this.webSessions {
				cookies = r.CookiesNamed(sessionCookieName)
			}
			if len(cookies) != 1 {
				this.authenticationRequired(w, r)
				return
			}
			this.serveCookie(w, r, next, cookies[0].Value)
		})
	}
}

// serveCookie answers a request whose caller is the session cookie's.
func (this *service) serveCookie(w http.ResponseWriter, r *http.Request, next http.Handler, value string) {
	if r.Header.Get("Sec-Fetch-Site") != "same-origin" {
		apierror.Write(w, r, apierror.Forbidden("cross-site request refused"))
		return
	}

	row, err := this.lookupSession(value, kindWeb, r.Context().Value(pkghttp.RequestIDKey))
	switch {
	case errors.Is(err, errSessionRefused):
		clearSessionCookie(w)
		this.invalidToken(w, r)
	case errors.Is(err, errSessionBusy):
		apierror.Write(w, r, apierror.Unavailable("sign-in check busy"))
	case err != nil:
		apierror.Write(w, r, apierror.Unavailable("sign-in check unavailable"))
	default:
		ctx := context.WithValue(r.Context(), identityKey{}, Identity{Subject: row.Subject})
		ctx = context.WithValue(ctx, sessionKey{}, sessionCaller{hash: row.IDHash, kind: row.Kind, email: row.Email})
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

// lookupSession returns the live session of kind whose id is value, and extends it
// when its last touch is an interval old. It returns errSessionRefused,
// errSessionBusy or errSessionUnavailable on failure. Its slot is held to its
// last statement and is free again when it returns.
func (this *service) lookupSession(value, kind string, requestID any) (Session, error) {
	hash, ok := sessionHash(value)
	if !ok {
		return Session{}, errSessionRefused
	}
	release, ok := this.slots.take()
	if !ok {
		this.logger.Warn("auth: session limit full", "request_id", requestID)
		return Session{}, errSessionBusy
	}
	defer release()

	var row Session
	if err := this.db.First(&row, "id_hash = ?", hash); errors.Is(err, postgres.ErrNotFound) {
		return Session{}, errSessionRefused
	} else if err != nil {
		this.logger.Error("auth: session lookup failed", "error", err.Error(), "request_id", requestID)
		return Session{}, errSessionUnavailable
	}
	if row.Kind != kind {
		return Session{}, errSessionRefused
	}

	now := this.now()
	if !now.Before(row.ExpiresAt) {
		// The second condition keeps a row that another request extended
		// between the read and this delete.
		if err := this.db.Delete(&Session{}, "id_hash = ? AND expires_at <= ?", hash, now); err != nil {
			this.logger.Error("auth: expired session not deleted", "error", err.Error(), "request_id", requestID)
		}
		return Session{}, errSessionRefused
	}
	if now.Sub(row.LastSeenAt) >= touchInterval {
		this.touch(row, now, requestID)
	}
	return row, nil
}

// touch extends row from now, never past its absolute expiry. The request goes
// on whatever happens: no row changed means another request touched it first or
// the session just ended.
func (this *service) touch(row Session, now time.Time, requestID any) {
	expiresAt := now.Add(webIdle)
	if end := row.CreatedAt.Add(webAbsolute); end.Before(expiresAt) {
		expiresAt = end
	}
	_, err := this.db.Update(
		&Session{},
		map[string]interface{}{"last_seen_at": now, "expires_at": expiresAt},
		"id_hash = ? AND last_seen_at <= ?",
		row.IDHash,
		now.Add(-touchInterval),
	)
	if err != nil {
		this.logger.Error("auth: session touch failed", "error", err.Error(), "request_id", requestID)
	}
}

// sessionHash is the stored hash of the id that value encodes; ok is false
// when value is not 32 bytes in unpadded base64url.
func sessionHash(value string) (hash []byte, ok bool) {
	if len(value) != sessionValueLength {
		return nil, false
	}
	id, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(id) != 32 {
		return nil, false
	}
	sum := sha256.Sum256(id)
	return sum[:], true
}
