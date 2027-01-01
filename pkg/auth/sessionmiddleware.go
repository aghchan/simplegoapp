package auth

import (
	"context"
	"crypto/sha256"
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
				if value, ok := appToken(r); ok && this.appSignIn {
					this.serveSessionCaller(w, r, next, value, kindApp)
					return
				}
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
	this.serveSessionCaller(w, r, next, value, kindWeb)
}

// serveSessionCaller answers a request whose caller is the session of kind that
// value holds. Only a cookie's refusal clears the cookie.
func (this *service) serveSessionCaller(w http.ResponseWriter, r *http.Request, next http.Handler, value, kind string) {
	row, err := this.lookupSession(value, kind, r.Context().Value(pkghttp.RequestIDKey))
	switch {
	case errors.Is(err, errSessionRefused):
		if kind == kindWeb {
			clearSessionCookie(w)
		}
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

// lookupSession returns the live session of kind whose id value holds, and
// extends it when its last touch is an interval old. It returns
// errSessionRefused, errSessionBusy or errSessionUnavailable on failure. A value
// checkedValue did not make for kind is refused before a slot or a statement.
// Its slot is held to its last statement and is free again when it returns.
func (this *service) lookupSession(value, kind string, requestID any) (Session, error) {
	id, ok := this.checkedID(kind, value)
	if !ok {
		return Session{}, errSessionRefused
	}
	sum := sha256.Sum256(id)
	hash := sum[:]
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
	idle, absolute := lifetimes(row.Kind)
	expiresAt := now.Add(idle)
	if end := row.CreatedAt.Add(absolute); end.Before(expiresAt) {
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
