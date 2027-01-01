package auth

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
)

const (
	minCallbackBudget = 8 * time.Second
	exchangeBudget    = 5 * time.Second // of a callback, the phone's too
	stateLength       = 43              // base64url of 32 bytes, unpadded
	maxCode           = 512
	maxLoggedError    = 64
	maxExchangeAnswer = 65536
)

// callbackDeadlines are the callback's three deadlines, each measured from
// the callback's start.
type callbackDeadlines struct {
	exchange, signedIn, failed time.Duration
}

// webDeadlines derives the deadlines from the request's TimeoutMW budget, so
// that SignedIn and then Failed each end before TimeoutMW answers 504.
func webDeadlines(budget time.Duration) callbackDeadlines {
	return callbackDeadlines{
		exchange: exchangeBudget,
		signedIn: budget - 2*time.Second,
		failed:   budget - time.Second,
	}
}

func (this *service) WebCallback(result WebSignInResult, budget time.Duration) http.Handler {
	if budget < minCallbackBudget {
		panic("auth: WebCallback budget must be at least 8s")
	}
	// Checked here, at startup, because openFlow's cipher panics on the nil
	// key web sign-in off leaves.
	if !this.WebSignInOn() {
		panic("auth: WebCallback needs auth_client_id")
	}
	deadlines := webDeadlines(budget)
	if this.deadlines != nil {
		deadlines = *this.deadlines
	}
	this.recorded = &callback{service: this, result: result, deadlines: deadlines}
	return this.recorded
}

type callback struct {
	*service
	result    WebSignInResult
	deadlines callbackDeadlines
}

func (this *callback) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if this.webSessions {
		w.Header().Set("Cache-Control", "no-store")
	}
	run := this.run(r)
	run.finish(w, run.end(w, r))
}

// run starts the clock of r's deadlines. Its contexts keep the request's
// values, the page mark among them, but not its cancellation: a browser that
// leaves after WorkOS consumed the code must not cut SignedIn off.
func (this *callback) run(r *http.Request) callbackRun {
	return callbackRun{
		callback: this,
		start:    time.Now(),
		base:     context.WithoutCancel(r.Context()),
		id:       r.Context().Value(pkghttp.RequestIDKey),
	}
}

// seeOther answers 303 to location: a path on this site, or the phone's address.
func seeOther(w http.ResponseWriter, location string) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	// Set directly: http.Redirect would clean the path and add a body.
	w.Header().Set("Location", location)
	w.WriteHeader(http.StatusSeeOther)
}

// callbackRun is one request that ends a sign-in: to the callback, or to a page
// whose visitor has a live session.
type callbackRun struct {
	*callback
	start time.Time
	base  context.Context
	id    any // the request id, for log lines
}

// finish writes the 303 to path, or to / when path is unsafe.
func (this callbackRun) finish(w http.ResponseWriter, path string) {
	if !safeReturnPath(path) {
		this.logger.Error("auth: web sign-in returned an unsafe path", "request_id", this.id)
		path = "/"
	}
	seeOther(w, path)
}

// end runs the callback's steps in the design's order and returns the path
// the browser goes to next: the app's choice for a page's flow, the start's
// return path or the sign-in screen for the web app's own.
func (this callbackRun) end(w http.ResponseWriter, r *http.Request) string {
	f, reason := this.readFlow(r)
	if reason == "" && !f.web && this.result == nil {
		// Begun before a release that dropped app.WebSignIn; nothing can end it.
		reason = "no result"
	}
	if reason != "" {
		this.logger.Info("auth: web sign-in flow cookie refused", "reason", reason, "request_id", this.id)
		clearFlowCookie(w)
		// No flow says whose this was. An app with no result has only the
		// web app's.
		return this.fail(this.result == nil, FailExpired, "")
	}

	// A return that does not prove it belongs to this browser leaves the
	// cookie alone, so a forged return cannot end a real flow.
	query := r.URL.Query()
	states := query["state"]
	want := base64.RawURLEncoding.EncodeToString(f.state[:])
	if len(states) != 1 || len(states[0]) != stateLength || subtle.ConstantTimeCompare([]byte(states[0]), []byte(want)) != 1 {
		this.logger.Info("auth: web sign-in state does not match", "request_id", this.id)
		return this.fail(f.web, FailExpired, "")
	}

	clearFlowCookie(w)
	if errs, ok := query["error"]; ok {
		this.logger.Info("auth: web sign-in denied", "error", loggedError(errs[0]), "request_id", this.id)
		return this.fail(f.web, FailDenied, f.data)
	}

	codes := query["code"]
	if len(codes) != 1 || len(codes[0]) < 1 || len(codes[0]) > maxCode {
		this.logger.Info("auth: web sign-in return has no usable code", "request_id", this.id)
		return this.fail(f.web, FailExpired, f.data)
	}

	ctx, cancel := context.WithDeadline(this.base, this.start.Add(this.deadlines.exchange))
	who, failure := this.exchange(ctx, kindWeb, codes[0], base64.RawURLEncoding.EncodeToString(f.verifier[:]))
	cancel()
	if failure != "" {
		return this.fail(f.web, failure, f.data)
	}

	if f.web {
		if !this.startWebSession(w, who) {
			return this.fail(true, FailUnavailable, f.data)
		}
		return f.data
	}

	path, ok := this.signedIn(Identity{Subject: who.subject}, f.data)
	if !ok {
		return this.failed(FailUnavailable, f.data)
	}
	if this.webSessions {
		// The page's action happened, so a session that is refused changes
		// nothing for the page. One that Postgres stalls is waited for, and
		// can end in the 504 instead of the page's path.
		this.startWebSession(w, who)
	}
	return path
}

// share ends a page's sign-in as the caller of r's live web session and returns
// the path the browser goes to next. ok is false, with nothing called, when r
// carries none.
func (this callbackRun) share(r *http.Request, data string) (path string, ok bool) {
	cookies := r.CookiesNamed(sessionCookieName)
	if len(cookies) != 1 {
		return "", false
	}
	row, err := this.lookupSession(cookies[0].Value, kindWeb, this.id)
	if err != nil {
		return "", false
	}
	if path, ok = this.signedIn(Identity{Subject: row.Subject}, data); !ok {
		path = this.failed(FailUnavailable, data)
	}
	return path, true
}

// fail returns where a flow that ended with reason goes: the sign-in screen
// for the web app's own, with data as its return path, else the path the app's
// Failed chooses.
func (this callbackRun) fail(web bool, reason FailReason, data string) string {
	if web {
		return signInPath(string(reason), data)
	}
	return this.failed(reason, data)
}

// startWebSession starts a session for who and sets its cookie. It reports
// false, with no cookie set, when the session did not start.
func (this callbackRun) startWebSession(w http.ResponseWriter, who account) bool {
	id, _, err := this.startSession(this.db, who.subject, who.email, kindWeb)
	if err != nil {
		this.logger.Error("auth: session not started", "error", err.Error(), "request_id", this.id)
		return false
	}
	this.setSessionCookie(w, id)
	return true
}

// readFlow opens the request's flow cookie. The reason is "" on success,
// else the word logged: missing, too large, tampered, old version or
// expired.
func (this callbackRun) readFlow(r *http.Request) (flow, string) {
	cookie, err := r.Cookie(flowCookieName)
	if err != nil {
		return flow{}, "missing"
	}
	return this.openFlow(cookie.Value)
}

// loggedError is the error parameter as logged: itself when it is 1-64
// bytes of [a-z_], else other, since anything else could carry text an
// attacker chose.
func loggedError(value string) string {
	if len(value) < 1 || len(value) > maxLoggedError {
		return "other"
	}
	for i := 0; i < len(value); i++ {
		if c := value[i]; (c < 'a' || c > 'z') && c != '_' {
			return "other"
		}
	}
	return value
}

// exchangeRequest is the authenticate body WorkOS takes.
type exchangeRequest struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	GrantType    string `json:"grant_type"`
	Code         string `json:"code"`
	CodeVerifier string `json:"code_verifier"`
}

// exchangeAnswer holds the fields read from WorkOS's answer: the tokens and the
// rest of the profile are never decoded. Both email fields are kept raw, so that
// one of another type does not fail the decode.
type exchangeAnswer struct {
	User struct {
		ID            string          `json:"id"`
		Email         json.RawMessage `json:"email"`
		EmailVerified json.RawMessage `json:"email_verified"`
	} `json:"user"`
}

// account is who WorkOS says signed in; email is "" unless sessions of either
// kind are on.
type account struct{ subject, email string }

// exchange trades code for the WorkOS account, which must be one the app
// serves. It is the one call to WorkOS, and reason is "" on success. A failed
// call is logged with the status and a fixed word for the error, never the
// error's text or the answer; named logs an account that is not on the list.
//
// kind, web or app, is the flow's word in the log.
//
// It first takes a slot in the exchange limit, and gives it back when
// PostBytes returns, on every path, so a SignedIn or Failed that ignores its
// context holds none.
func (this *service) exchange(ctx context.Context, kind, code, verifier string) (who account, reason FailReason) {
	// An address not read from the named header may be a proxy's, which every
	// caller has, and one share would then be the whole app's.
	caller, named := pkghttp.CallerKey(ctx)
	if !named {
		caller = ""
	}
	release, ok := this.exchanges.start(this.now(), caller)
	if !ok {
		this.logger.Warn("auth: "+kind+" sign-in exchange limit reached", "request_id", ctx.Value(pkghttp.RequestIDKey))
		return account{}, FailUnavailable
	}
	defer release()

	// Marshal cannot fail on a struct of strings.
	body, _ := json.Marshal(exchangeRequest{
		ClientID:     this.clientID,
		ClientSecret: this.apiKey,
		GrantType:    "authorization_code",
		Code:         code,
		CodeVerifier: verifier,
	})
	header := pkghttp.Header{
		"Content-Type": {"application/json"},
		"Accept":       {"application/json"},
	}
	status, _, answer, err := pkghttp.PostBytes(ctx, this.workosBaseURL+"/user_management/authenticate", header, body, maxExchangeAnswer)

	// The status is read first: PostBytes returns it beside an error once
	// the headers arrived, and a 4xx means the code is spent whatever its
	// body did.
	switch {
	case status >= 200 && status < 300 && err == nil:
		var decoded exchangeAnswer
		if json.Unmarshal(answer, &decoded) == nil && decoded.User.ID != "" {
			if !this.named(ctx, decoded.User.Email, decoded.User.EmailVerified) {
				return account{}, FailNotAllowed
			}
			who.subject = decoded.User.ID
			if this.webSessions || this.appSignIn {
				who.email = this.usableEmail(ctx, decoded.User.Email)
			}
			return who, ""
		}
		reason = FailUnavailable
	case status >= 400 && status < 500:
		reason = FailExpired
	default:
		reason = FailUnavailable
	}

	kv := []interface{}{"request_id", ctx.Value(pkghttp.RequestIDKey)}
	if status != 0 {
		kv = append(kv, "status", status)
	}
	if err != nil {
		kv = append(kv, "error_class", errorClass(err))
	}
	this.logger.Warn("auth: "+kind+" sign-in exchange failed", kv...)
	return account{}, reason
}

// usableEmail is raw's string when it is 1 to 320 bytes, else "", which does
// not end the sign-in: with a list, named has already refused such an email.
// U+0000 is unusable because Postgres refuses it in text.
func (this *service) usableEmail(ctx context.Context, raw json.RawMessage) string {
	var email string
	if json.Unmarshal(raw, &email) != nil || email == "" || len(email) > maxEmail || strings.ContainsRune(email, 0) {
		this.logger.Warn("auth: sign-in answer has no usable email", "request_id", ctx.Value(pkghttp.RequestIDKey))
		return ""
	}
	return email
}

// errorClass is PostBytes's error as a fixed word.
func errorClass(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return "ended"
	case errors.Is(err, pkghttp.ErrNotSent):
		return "not sent"
	case errors.Is(err, pkghttp.ErrTooLarge):
		return "too large"
	default:
		return "failed"
	}
}

// signedIn calls SignedIn and reports whether it succeeded: no error, no
// panic, and its context still live when it returned.
func (this callbackRun) signedIn(who Identity, data string) (path string, ok bool) {
	ctx, cancel := context.WithDeadline(this.base, this.start.Add(this.deadlines.signedIn))
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			this.logPanic("auth: web sign-in SignedIn panicked", p)
			path, ok = "", false
		}
	}()

	path, err := this.result.SignedIn(ctx, who, data)
	if err != nil || ctx.Err() != nil {
		// The app's error text can hold anything; only the fixed phrase is
		// logged.
		this.logger.Error("auth: web sign-in SignedIn failed", "request_id", this.id)
		return "", false
	}
	return path, true
}

// failed calls Failed; a panic in it answers /.
func (this callbackRun) failed(reason FailReason, data string) (path string) {
	ctx, cancel := context.WithDeadline(this.base, this.start.Add(this.deadlines.failed))
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			this.logPanic("auth: web sign-in Failed panicked", p)
			path = "/"
		}
	}()
	return this.result.Failed(ctx, reason, data)
}

// logPanic logs msg, with the panic value only when it is a runtime.Error,
// whose text is the runtime's own; any other value can carry the app's data.
func (this callbackRun) logPanic(msg string, p any) {
	kv := []interface{}{"request_id", this.id}
	if _, isRuntime := p.(runtime.Error); isRuntime {
		kv = append(kv, "panic", p)
	}
	this.logger.Error(msg, kv...)
}

// clearFlowCookie clears the flow cookie with the attributes it was set with.
func clearFlowCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     flowCookieName,
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

// safeReturnPath reports whether p, the app's path with its query, is a path
// on this site that no browser reads as another origin: url.Parse finds no
// scheme or host; every raw byte is 0x21-0x7e; it percent-decodes, to no
// byte below 0x20 and no 0x7f; and both forms start with exactly one / and
// hold no \.
func safeReturnPath(p string) bool {
	u, err := url.Parse(p)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return false
	}
	for i := 0; i < len(p); i++ {
		if p[i] < 0x21 || p[i] > 0x7e {
			return false
		}
	}
	decoded, err := url.PathUnescape(p)
	if err != nil {
		return false
	}
	for i := 0; i < len(decoded); i++ {
		if decoded[i] < 0x20 || decoded[i] == 0x7f {
			return false
		}
	}
	return oneLeadingSlash(p) && oneLeadingSlash(decoded)
}

func oneLeadingSlash(p string) bool {
	return strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "//") && !strings.Contains(p, `\`)
}
