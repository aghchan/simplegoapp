package auth

import (
	"encoding/base64"
	"encoding/json"
	"net/http"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/http/apierror"
)

const (
	sessionCookieName  = "__Host-session"
	sessionValueLength = 43 // base64url of 32 bytes, unpadded
)

// WebRoutes are the handlers of an app with web sessions. All but Start need a
// caller SessionMiddleware resolved.
type WebRoutes struct{ Start, Session, SignOut, SignOutAll http.Handler }

func (this *service) EnableWebSessions() WebRoutes {
	if this.db == nil {
		panic("auth: sessions need postgres")
	}
	this.webSessions = true
	return WebRoutes{
		Session:    http.HandlerFunc(serveSession),
		SignOut:    http.HandlerFunc(this.serveSignOut),
		SignOutAll: http.HandlerFunc(this.serveSignOutAll),
	}
}

// serveSession answers who is signed in. A connector token's caller has no
// email.
func serveSession(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	who, _ := FromContext(r.Context())
	caller, _ := sessionFrom(r.Context())
	// Marshal cannot fail on a struct of strings.
	body, _ := json.Marshal(struct {
		Subject string `json:"subject"`
		Email   string `json:"email"`
	}{who.Subject, caller.email})
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// serveSignOut ends the caller's session.
func (this *service) serveSignOut(w http.ResponseWriter, r *http.Request) {
	caller, _ := sessionFrom(r.Context())
	this.endSessions(w, r, "id_hash = ?", caller.hash)
}

// serveSignOutAll ends every session of the caller's subject.
func (this *service) serveSignOutAll(w http.ResponseWriter, r *http.Request) {
	who, _ := FromContext(r.Context())
	this.endSessions(w, r, "subject = ?", who.Subject)
}

// endSessions deletes the sessions conds match and clears the cookie. A failure
// keeps the cookie, so the caller can repeat the request.
func (this *service) endSessions(w http.ResponseWriter, r *http.Request, conds ...interface{}) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := sessionFrom(r.Context()); !ok {
		apierror.Write(w, r, apierror.Forbidden("sign-out needs a session"))
		return
	}
	release, ok := this.slots.take()
	if !ok {
		this.logger.Warn("auth: session limit full", "request_id", r.Context().Value(pkghttp.RequestIDKey))
		apierror.Write(w, r, apierror.Unavailable("sign-out unavailable"))
		return
	}
	defer release()

	if err := this.db.Delete(&Session{}, conds...); err != nil {
		apierror.Write(w, r, apierror.Unavailable("sign-out unavailable"))
		return
	}
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func setSessionCookie(w http.ResponseWriter, id []byte) {
	writeSessionCookie(w, base64.RawURLEncoding.EncodeToString(id), int(webAbsolute.Seconds()))
}

// clearSessionCookie clears the session cookie with the attributes it was set
// with.
func clearSessionCookie(w http.ResponseWriter) {
	writeSessionCookie(w, "", -1)
}

func writeSessionCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
}
