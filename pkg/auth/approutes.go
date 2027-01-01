package auth

import (
	"net/http"
	"strings"
)

// tokenPrefix starts every app session token; checkedValue's 64 characters
// follow it.
const tokenPrefix = "sgs1_"

// AppRoutes are the handlers of an app with phone sign-in. Session, SignOut and
// SignOutAll are WebRoutes' and need a caller SessionMiddleware resolved.
type AppRoutes struct{ Start, Callback, Token, Session, SignOut, SignOutAll http.Handler }

func (this *service) EnableAppSignIn() AppRoutes {
	if this.db == nil {
		panic("auth: sessions need postgres")
	}
	// Checked here, at startup, because the state's cipher panics on the nil key
	// web sign-in off leaves.
	if !this.WebSignInOn() {
		panic("app.AppSignIn requires auth_client_id: web sign-in is off")
	}
	if this.appRedirect == "" {
		panic("app.AppSignIn requires auth_app_redirect_uri")
	}
	this.appSignIn = true
	return AppRoutes{
		Start:      http.HandlerFunc(this.serveAppStart),
		Callback:   http.HandlerFunc(this.serveAppCallback),
		Token:      http.HandlerFunc(this.serveAppToken),
		Session:    http.HandlerFunc(serveSession),
		SignOut:    http.HandlerFunc(this.serveSignOut),
		SignOutAll: http.HandlerFunc(this.serveSignOutAll),
	}
}

// appToken is the checked value of an app session token in r's one Authorization
// header; ok is false for a bearer value of any other form.
func appToken(r *http.Request) (value string, ok bool) {
	token, ok := bearerToken(r)
	if !ok || len(token) != len(tokenPrefix)+checkedValueLength {
		return "", false
	}
	return strings.CutPrefix(token, tokenPrefix)
}
