package auth

import (
	"encoding/json"
	"net/http"
	"net/url"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/http/apierror"
)

const (
	sessionCookieName = "__Host-session"

	maxReturn = 512 // bytes
)

// WebRoutes are the handlers of an app with web sessions. All but Start need a
// caller SessionMiddleware resolved, and are the same handlers as AppRoutes'.
type WebRoutes struct{ Start, Session, SignOut, SignOutAll http.Handler }

func (this *service) EnableWebSessions() WebRoutes {
	if this.db == nil {
		panic("auth: sessions need postgres")
	}
	this.webSessions = true
	return WebRoutes{
		Start:      http.HandlerFunc(this.serveStart),
		Session:    http.HandlerFunc(serveSession),
		SignOut:    http.HandlerFunc(this.serveSignOut),
		SignOutAll: http.HandlerFunc(this.serveSignOutAll),
	}
}

// serveStart starts the web app's own sign-in from a navigation that a page
// of the app's own origin made, its sign-in screen's. A start it refuses goes
// back to that screen.
func (this *service) serveStart(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	path := startReturn(r)
	if !isClick(r) {
		seeOther(w, signInPath("restart", path))
		return
	}
	if err := this.beginFlow(w, r, path, true); err != nil {
		this.logger.Error("auth: web sign-in not started", "error", err.Error(), "request_id", r.Context().Value(pkghttp.RequestIDKey))
		seeOther(w, signInPath(string(FailUnavailable), path))
	}
}

// startReturn is the path the sign-in ends at: the query's one return, or /
// when it is not a safe path of 1 to 512 bytes.
func startReturn(r *http.Request) string {
	values := r.URL.Query()["return"]
	if len(values) != 1 || len(values[0]) > maxReturn || !safeReturnPath(values[0]) {
		return "/"
	}
	return values[0]
}

// signInPath is the web app's sign-in screen, told why the person is back
// there. An empty returnPath is left out.
func signInPath(reason, returnPath string) string {
	path := "/signin?error=" + reason
	if returnPath != "" {
		path += "&return=" + url.QueryEscape(returnPath)
	}
	return path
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
	this.endSessions(w, r, func(caller sessionCaller) error {
		return this.db.Delete(&Session{}, "id_hash = ?", caller.hash)
	})
}

// serveSignOutAll ends every session of the caller's subject, of either kind,
// and every handoff that could still become one.
func (this *service) serveSignOutAll(w http.ResponseWriter, r *http.Request) {
	who, _ := FromContext(r.Context())
	this.endSessions(w, r, func(sessionCaller) error {
		// Handoffs first: a failure at either delete then leaves the caller's
		// own session, so the request can be repeated. An app without phone
		// sign-in need not have the table.
		if this.appSignIn {
			if err := this.db.Delete(&Handoff{}, "subject = ?", who.Subject); err != nil {
				return err
			}
		}
		return this.db.Delete(&Session{}, "subject = ?", who.Subject)
	})
}

// endSessions runs end in a slot and clears a web caller's cookie. A failure
// keeps the cookie, so the caller can repeat the request.
func (this *service) endSessions(w http.ResponseWriter, r *http.Request, end func(caller sessionCaller) error) {
	w.Header().Set("Cache-Control", "no-store")
	caller, ok := sessionFrom(r.Context())
	if !ok {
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

	if err := end(caller); err != nil {
		apierror.Write(w, r, apierror.Unavailable("sign-out unavailable"))
		return
	}
	if caller.kind == kindWeb {
		clearSessionCookie(w)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (this *service) setSessionCookie(w http.ResponseWriter, id []byte) {
	writeSessionCookie(w, this.checkedValue(kindWeb, id), int(webAbsolute.Seconds()))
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
