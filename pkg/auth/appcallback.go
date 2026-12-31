package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"strings"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/http/apierror"
)

const (
	kindHandoff     = "handoff" // in a code's check bytes only: no session has it
	handoffTTL      = 60 * time.Second
	challengeLength = 43 // base64url of a SHA-256, unpadded
)

// serveAppStart starts a phone's sign-in, in its system sign-in sheet.
func (this *service) serveAppStart(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	requestID := r.Context().Value(pkghttp.RequestIDKey)

	// A sheet's first load comes from no page. A page can still have a person
	// open the start, so this is depth: the code goes only to the phone's
	// address, and only the app that holds the challenge's verifier can use it.
	site := "absent"
	if sites := r.Header.Values("Sec-Fetch-Site"); len(sites) == 1 && sites[0] == "none" {
		site = "none"
	} else if len(sites) > 0 {
		apierror.Write(w, r, apierror.Forbidden("cross-site request refused"))
		return
	}
	challenges := r.URL.Query()["challenge"]
	if len(challenges) != 1 || !isChallenge(challenges[0]) {
		this.toPhone(w, "error", "invalid_request")
		return
	}

	s := appState{expiry: this.now().Add(appStateTTL), challenge: challenges[0]}
	_, err := io.ReadFull(this.rand, s.verifier[:])
	var state string
	if err == nil {
		state, err = this.sealState(s)
	}
	if err != nil {
		this.logger.Error("auth: app sign-in not started", "error", err.Error(), "request_id", requestID)
		this.toPhone(w, "error", string(FailUnavailable))
		return
	}

	this.logger.Info("auth: app sign-in started", "sec_fetch_site", site, "request_id", requestID)
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, this.authorizeURL(this.appCallback, state, s.verifier), http.StatusFound)
}

// isChallenge reports whether value is 43 characters of the base64url alphabet.
func isChallenge(value string) bool {
	return len(value) == challengeLength && onlyHolds(value, "_-")
}

// onlyHolds reports whether value is ASCII letters, digits and marks alone.
func onlyHolds(value, marks string) bool {
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') && (c < '0' || c > '9') && strings.IndexByte(marks, c) < 0 {
			return false
		}
	}
	return true
}

// toPhone answers 303 to the phone's address with one query parameter. value
// needs no escaping: it is a fixed word or a code.
func (this *service) toPhone(w http.ResponseWriter, name, value string) {
	seeOther(w, this.appRedirect+"?"+name+"="+value)
}

// serveAppCallback ends a phone's sign-in at WorkOS: the phone gets a one-time
// code, or the reason there is none. It reads no fetch metadata, since its real
// caller arrives by WorkOS's cross-site redirect.
func (this *service) serveAppCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	code, reason := this.endAppFlow(r)
	if reason != "" {
		this.toPhone(w, "error", string(reason))
		return
	}
	this.toPhone(w, "code", code)
}

// endAppFlow runs the callback's steps and returns the code, or the reason there
// is none.
func (this *service) endAppFlow(r *http.Request) (code string, reason FailReason) {
	requestID := r.Context().Value(pkghttp.RequestIDKey)
	query := r.URL.Query()

	s, refused := this.readState(query["state"])
	if refused != "" {
		this.logger.Info("auth: app sign-in state refused", "reason", refused, "request_id", requestID)
		return "", FailExpired
	}
	if errs, ok := query["error"]; ok {
		this.logger.Info("auth: app sign-in denied", "error", loggedError(errs[0]), "request_id", requestID)
		return "", FailDenied
	}
	codes := query["code"]
	if len(codes) != 1 || len(codes[0]) < 1 || len(codes[0]) > maxCode {
		this.logger.Info("auth: app sign-in return has no usable code", "request_id", requestID)
		return "", FailExpired
	}

	budget := exchangeBudget
	if this.deadlines != nil {
		budget = this.deadlines.exchange
	}
	ctx, cancel := context.WithTimeout(r.Context(), budget)
	who, reason := this.exchange(ctx, kindApp, codes[0], base64.RawURLEncoding.EncodeToString(s.verifier[:]))
	cancel()
	if reason != "" {
		return "", reason
	}

	if len(who.subject) > maxSubject {
		this.logger.Error("auth: app sign-in handoff not stored", "error", errSubject.Error(), "request_id", requestID)
		return "", FailUnavailable
	}
	release, ok := this.slots.take()
	if !ok {
		this.logger.Warn("auth: session limit full", "request_id", requestID)
		return "", FailUnavailable
	}
	defer release()
	code, err := this.storeHandoff(who, s.challenge)
	if err != nil {
		this.logger.Error("auth: app sign-in handoff not stored", "error", err.Error(), "request_id", requestID)
		return "", FailUnavailable
	}
	this.sweep(this.db, this.now())
	return code, ""
}

// readState opens the callback's one state. The reason is "" on success, else
// the word logged: missing, repeated or one of openState's.
func (this *service) readState(states []string) (s appState, reason string) {
	switch len(states) {
	case 0:
		return appState{}, "missing"
	case 1:
		return this.openState(states[0])
	default:
		return appState{}, "repeated"
	}
}

// storeHandoff inserts who's handoff, bound to challenge, and returns its code.
// The caller has checked the subject and holds a slot.
func (this *service) storeHandoff(who account, challenge string) (code string, err error) {
	id := make([]byte, idLength)
	if _, err := io.ReadFull(this.rand, id); err != nil {
		return "", err
	}
	hash := sha256.Sum256(id)
	err = this.db.Insert(&Handoff{
		CodeHash:  hash[:],
		Subject:   who.subject,
		Email:     who.email,
		Challenge: challenge,
		ExpiresAt: this.now().Add(handoffTTL),
	})
	if err != nil {
		return "", err
	}
	return this.checkedValue(kindHandoff, id), nil
}
