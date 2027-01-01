package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"

	"golang.org/x/oauth2"
)

// ErrWebSignInOff is BeginWebSignIn's answer when auth_client_id is not set, or
// web sessions are on and the app has no app.WebSignIn result.
var ErrWebSignInOff = errors.New("auth: web sign-in is off")

// ErrDataTooLarge is BeginWebSignIn's answer to data over 1,024 bytes.
var ErrDataTooLarge = errors.New("auth: web sign-in data over 1 KiB")

// ErrCrossSite is BeginWebSignIn's answer to any request but a person's click
// on a link on the app's own page.
var ErrCrossSite = errors.New("auth: sign-in must start from a link on the app's own page")

// FailReason says why a web or phone sign-in ended without an identity. A phone
// is sent its text.
type FailReason string

const (
	FailExpired     FailReason = "expired"
	FailDenied      FailReason = "denied"
	FailUnavailable FailReason = "unavailable"
	FailNotAllowed  FailReason = "not_allowed" // the account is not on the app's list
)

// WebSignInResult is the app's side of the callback. Each flow ends in
// exactly one call; the path returned is where the browser goes next.
type WebSignInResult interface {
	SignedIn(ctx context.Context, who Identity, data string) (path string, err error)
	Failed(ctx context.Context, reason FailReason, data string) (path string)
}

func (this *service) WebSignInOn() bool {
	return this.clientID != ""
}

// BeginWebSignIn writes nothing when it returns an error, so the page can
// still answer the request itself. With web sessions on, a live session ends
// the sign-in here, without WorkOS.
func (this *service) BeginWebSignIn(w http.ResponseWriter, r *http.Request, data string) error {
	// Checked before anything touches webKey, which is nil when off.
	if !this.WebSignInOn() {
		return ErrWebSignInOff
	}
	if this.webSessions && (this.recorded == nil || this.recorded.result == nil) {
		return ErrWebSignInOff
	}
	// sealFlow's 2-byte length would silently truncate long data, so the
	// bound is enforced here, before sealing.
	if len(data) > maxFlowData {
		return ErrDataTooLarge
	}
	if !isClick(r) {
		return ErrCrossSite
	}
	if this.webSessions {
		run := this.recorded.run(r)
		if path, ok := run.share(r, data); ok {
			run.finish(w, path)
			return nil
		}
	}
	return this.beginFlow(w, r, data, false)
}

// beginFlow sets the flow cookie, carrying data, and redirects to WorkOS. web
// makes the flow the web app's own. It writes nothing when it returns an error.
func (this *service) beginFlow(w http.ResponseWriter, r *http.Request, data string, web bool) error {
	f := flow{expiry: this.now().Add(flowCookieTTL), data: data, web: web}
	if _, err := io.ReadFull(this.rand, f.state[:]); err != nil {
		return fmt.Errorf("auth: reading state: %w", err)
	}
	if _, err := io.ReadFull(this.rand, f.verifier[:]); err != nil {
		return fmt.Errorf("auth: reading the PKCE verifier: %w", err)
	}
	value, err := this.sealFlow(f)
	if err != nil {
		return err
	}

	location := this.authorizeURL(this.redirectURI, base64.RawURLEncoding.EncodeToString(f.state[:]), f.verifier)

	http.SetCookie(w, &http.Cookie{
		Name:     flowCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   int(flowCookieTTL.Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, location, http.StatusFound)
	return nil
}

// authorizeURL is where WorkOS signs a person in with Google and sends them back
// to redirectURI with state.
func (this *service) authorizeURL(redirectURI, state string, verifier [32]byte) string {
	config := oauth2.Config{
		ClientID:    this.clientID,
		RedirectURL: redirectURI,
		Endpoint:    oauth2.Endpoint{AuthURL: this.workosBaseURL + "/user_management/authorize"},
	}
	// The verifier is made by the caller, not by oauth2.GenerateVerifier, so
	// that it comes from this.rand (RFC 7636 §4.1: base64url of 32 bytes,
	// unpadded).
	return config.AuthCodeURL(
		state,
		oauth2.S256ChallengeOption(base64.RawURLEncoding.EncodeToString(verifier[:])),
		oauth2.SetAuthURLParam("provider", "GoogleOAuth"),
	)
}

// isClick reports whether r is a top-level navigation a person started from a
// page of the same origin. A missing header fails the check.
func isClick(r *http.Request) bool {
	h := r.Header
	return h.Get("Sec-Fetch-Site") == "same-origin" &&
		h.Get("Sec-Fetch-Mode") == "navigate" &&
		h.Get("Sec-Fetch-Dest") == "document" &&
		h.Get("Sec-Fetch-User") == "?1"
}
