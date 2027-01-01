package app

import (
	"encoding/json"
	"maps"
	nethttp "net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth"
)

// holdingToken is a phone that sends token on every request.
func holdingToken(token string) *browser {
	phone := newBrowser(nil)
	phone.token = token
	return phone
}

// wantRefusedUnread requires GET /v1/me to refuse b with detail, set no cookie
// and run no statement.
func (this *webAppBed) wantRefusedUnread(t *testing.T, b *browser, detail, what string) {
	t.Helper()
	this.db.Reset()
	w := this.fetch(b, "GET", "/v1/me")
	if got := this.db.Calls(""); got != 0 {
		t.Errorf("%s: %d Postgres calls, want 0", what, got)
	}
	wantProblem(t, w, nethttp.StatusUnauthorized, detail, what)
	if got := w.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Errorf("%s: Set-Cookie = %q, want none", what, got)
	}
}

// wantRows requires sessions and handoffs rows stored for the fake's user.
func (this *webAppBed) wantRows(t *testing.T, sessions, handoffs int, what string) {
	t.Helper()
	if got := len(this.sessionRows(t)); got != sessions {
		t.Errorf("%s: %d sessions stored, want %d", what, got, sessions)
	}
	if got := len(this.handoffRows(t)); got != handoffs {
		t.Errorf("%s: %d handoffs stored, want %d", what, got, handoffs)
	}
}

func TestN3WholeApp(t *testing.T) {
	for _, tt := range []struct {
		name string
		opts webAppOptions
	}{
		{"both entries", webAppOptions{}},
		{"app.AppSignIn alone", webAppOptions{bare: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bed := newWebAppBed(t)
			tt.opts.phone, tt.opts.routes = true, []interface{}{meRoute()}
			bed.build(t, tt.opts)

			code := bed.phoneCode(t, phoneVerifier)
			if rows := bed.handoffRows(t); len(rows) != 1 || rows[0].Email != bedEmail {
				t.Errorf("%d handoffs stored, want one that holds the account's email", len(rows))
			}
			w := bed.redeem(t, code, phoneVerifier)
			expectStatus(t, w, nethttp.StatusOK, "POST /auth/app/token")
			var answer struct{ Token, Subject, Email string }
			if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil {
				t.Fatal(err)
			}
			if answer.Subject != bedUser || answer.Email != bedEmail {
				t.Errorf("the token route answers %s, %s, want %s, %s", answer.Subject, answer.Email, bedUser, bedEmail)
			}

			phone := holdingToken(answer.Token)
			bed.wantMe(t, phone, "the phone's token")
			w = bed.fetch(phone, "GET", "/auth/session")
			expectStatus(t, w, nethttp.StatusOK, "GET /auth/session")
			if got, want := strings.TrimSpace(w.Body.String()), `{"subject":"`+bedUser+`","email":"`+bedEmail+`"}`; got != want {
				t.Errorf("GET /auth/session = %s, want %s", got, want)
			}

			second, third := holdingToken(bed.phoneSignIn(t)), holdingToken(bed.phoneSignIn(t))
			expectStatus(t, bed.fetch(phone, "POST", "/auth/signout"), nethttp.StatusNoContent, "POST /auth/signout")
			wantProblem(t, bed.fetch(phone, "GET", "/v1/me"), nethttp.StatusUnauthorized, "invalid token", "the token signed out")
			bed.wantMe(t, second, "the second token, the first signed out")

			bed.phoneCode(t, phoneVerifier)
			bed.wantRows(t, 2, 1, "before the sign-out everywhere")
			expectStatus(t, bed.fetch(second, "POST", "/auth/signout-all"), nethttp.StatusNoContent, "POST /auth/signout-all")
			wantProblem(t, bed.fetch(third, "GET", "/v1/me"), nethttp.StatusUnauthorized, "invalid token", "the third token, signed out everywhere")
			bed.wantRows(t, 0, 0, "signed out everywhere")
		})
	}
}

func TestN9DroppedEntry(t *testing.T) {
	t.Run("the handoff table never made", func(t *testing.T) {
		bed := newWebAppBed(t)
		wantLocation(t, bed.signIn(t, bed.b, "/auth/web/start?return=/"), "/")
		expectStatus(t, bed.fetch(bed.b, "POST", "/auth/signout-all"), nethttp.StatusNoContent, "POST /auth/signout-all")
		if got := bed.log.find("auth: sweep failed"); len(got) != 0 {
			t.Errorf("the sweep failed: %+v", got)
		}
		if got := len(bed.sessionRows(t)); got != 0 {
			t.Errorf("%d sessions stored, want 0", got)
		}
		if err := bed.db.Find(&[]auth.Handoff{}); err == nil {
			t.Error("the database has a handoff table, so nothing here shows the app does without")
		}
	})

	t.Run("app.AppSignIn dropped", func(t *testing.T) {
		bed := newWebAppBed(t)
		bed.build(t, webAppOptions{phone: true, routes: []interface{}{meRoute()}})
		phone := holdingToken(bed.phoneSignIn(t))
		bed.phoneCode(t, phoneVerifier)

		bed.build(t, webAppOptions{routes: []interface{}{meRoute()}})
		bed.wantRefusedUnread(t, phone, "invalid token", "the phone's token")
		wantLocation(t, bed.signIn(t, bed.b, "/auth/web/start?return=/"), "/")
		bed.wantRows(t, 2, 1, "before the sign-out everywhere")
		expectStatus(t, bed.fetch(bed.b, "POST", "/auth/signout-all"), nethttp.StatusNoContent, "POST /auth/signout-all")
		bed.wantRows(t, 0, 1, "signed out everywhere")
	})
}

func TestN9CookieIgnored(t *testing.T) {
	bed := newWebAppBed(t)
	wantLocation(t, bed.signIn(t, bed.b, "/auth/web/start?return=/"), "/")
	bed.wantMe(t, bed.b, "with app.WebApp")

	bed.build(t, webAppOptions{bare: true, phone: true, routes: []interface{}{meRoute()}})
	bed.wantRefusedUnread(t, bed.b, "authentication required", "a live cookie, app.AppSignIn alone")
}

func TestR1Phone(t *testing.T) {
	bed := newWebAppBed(t)
	both := webAppOptions{phone: true, routes: []interface{}{meRoute()}}
	bed.build(t, both)
	wantLocation(t, bed.signIn(t, bed.b, "/auth/web/start?return=/"), "/")
	bed.wantMe(t, bed.b, "the cookie, before the rollback")
	phone := holdingToken(bed.phoneSignIn(t))
	bed.wantMe(t, phone, "the token, before the rollback")
	code := bed.phoneCode(t, phoneVerifier)
	inFlight := newBrowser(nil)
	webQuery := bed.authorize(t, bed.begin(t, inFlight, "/auth/web/start?return=/"), webCallbackPath)
	phoneQuery := bed.phoneFlow(t, phoneVerifier)
	bed.wantRows(t, 2, 1, "before the rollback")

	rolledBack := webAppOptions{
		bare:       true,
		noClientID: true,
		models:     []interface{}{},
		routes:     []interface{}{meRoute()},
	}
	bed.build(t, rolledBack)
	bed.wantRefusedUnread(t, bed.b, "authentication required", "the cookie, rolled back")
	bed.wantRefusedUnread(t, phone, "invalid token", "the token, rolled back")
	bed.db.Reset()
	wantProblem(t, bed.back(inFlight, webQuery), nethttp.StatusUnauthorized, "authentication required", "the web flow, rolled back")
	wantProblem(t, bed.sheet("/auth/app/callback?"+phoneQuery, "cross-site"), nethttp.StatusUnauthorized, "authentication required", "the phone's flow, rolled back")
	if got := bed.db.Calls(""); got != 0 {
		t.Errorf("the flows, rolled back: %d Postgres calls, want 0", got)
	}
	bed.wantRows(t, 2, 1, "rolled back")

	withKey := rolledBack
	withKey.noClientID = false
	if got, want := panicOf(func() { bed.build(t, withKey) }), "auth_client_id is set but the routes have no app.WebSignIn entry"; got != want {
		t.Errorf("auth_client_id left set: panic = %v, want %q", got, want)
	}

	bed.build(t, webAppOptions{routes: []interface{}{meRoute()}})
	bed.wantMe(t, bed.b, "the cookie, app.WebApp alone")

	bed.build(t, both)
	bed.wantMe(t, bed.b, "the cookie, rolled forward")
	bed.wantMe(t, phone, "the token, rolled forward")
	w := bed.redeem(t, code, phoneVerifier)
	expectStatus(t, w, nethttp.StatusOK, "the code, rolled forward")
	bed.wantMe(t, holdingToken(answeredToken(w)), "the code's token")
}

func TestNP9WholeApp(t *testing.T) {
	const (
		ana, anaEmail     = "user_01ANA", "Ana.Named@example.test"
		other, otherEmail = "user_01OTHER", "Other@example.test"
	)
	bed := newNamedBed(t, anaEmail, "kim@example.test", otherEmail)
	bed.secret(ana, "/v1/me", "/auth/app/token")
	bed.secret(anaEmail, "/auth/app/token")
	bed.secret(other)
	restart := func(allowed string) {
		t.Helper()
		bed.build(t, webAppOptions{phone: true, allowed: allowed, routes: []interface{}{meRoute()}})
	}

	restart(namedList)
	bed.fake.SetUser(ana, anaEmail)
	phone := holdingToken(bed.phoneSignIn(t))
	w := bed.fetch(phone, "GET", "/v1/me")
	expectStatus(t, w, nethttp.StatusOK, "Ana's token")
	if got := w.Body.String(); got != ana {
		t.Errorf("GET /v1/me = %q, want %q", got, ana)
	}
	code := bed.phoneCode(t, phoneVerifier)

	bed.fake.SetUser(other, otherEmail)
	w = bed.sheet("/auth/app/callback?"+bed.phoneFlow(t, phoneVerifier), "cross-site")
	wantLocation(t, w, phoneReturn+"?error=not_allowed")
	lines := bed.log.find(refusedLine)
	if len(lines) != 1 {
		t.Fatalf("the refusal lines are %v, want one", lines)
	}
	id, _ := lines[0].kv["request_id"].(string)
	if lines[0].level != "info" || len(lines[0].kv) != 2 || lines[0].kv["reason"] != "not on the list" || id == "" {
		t.Errorf("refusal line %+v, want info with only request_id and the reason %q", lines[0], "not on the list")
	}

	restart("kim@example.test")
	bed.wantRefusedUnread(t, phone, "invalid token", "Ana's token, Ana taken off")
	bed.db.Reset()
	w = bed.redeem(t, code, phoneVerifier)
	if got := bed.db.Calls(""); got != 0 {
		t.Errorf("Ana's code, Ana taken off: %d Postgres calls, want 0", got)
	}
	wantProblem(t, w, nethttp.StatusBadRequest, "code is invalid or used", "Ana's code, Ana taken off")

	if strings.Contains(bed.log.text(), "@") {
		t.Errorf("an address in the log:\n%s", bed.log.text())
	}
}

// TestG1G2Phone shows what the two checks every bed runs have read by the end of
// this one, which has app.AppSignIn alone.
func TestG1G2Phone(t *testing.T) {
	bed := newWebAppBed(t)
	bed.build(t, webAppOptions{bare: true, phone: true, routes: []interface{}{meRoute()}})
	post := func(contentType, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "https://a.example/auth/app/token", strings.NewReader(body))
		r.Header.Set("Content-Type", contentType)
		return bed.send(newBrowser(nil), r)
	}

	expectStatus(t, bed.sheet("/auth/app/start?challenge="+challengeOf(phoneVerifier), "cross-site"), nethttp.StatusForbidden, "a cross-site start")
	wantLocation(t, bed.sheet("/auth/app/start", "none"), phoneReturn+"?error=invalid_request")

	started := bed.sheet("/auth/app/start?challenge="+challengeOf(phoneVerifier), "none")
	state := bed.toWorkOS(t, started, "/auth/app/start").Query().Get("state")
	wantLocation(t, bed.sheet("/auth/app/callback?error=MARKER%3C%3E&state="+state, "cross-site"), phoneReturn+"?error=denied")
	denied := bed.log.find("auth: app sign-in denied")
	if len(denied) != 1 || denied[0].kv["error"] != "other" {
		t.Errorf("the denied lines are %+v, want one whose error is other", denied)
	}

	expectStatus(t, post("text/plain", "{}"), nethttp.StatusUnsupportedMediaType, "a body of text")
	expectStatus(t, post("application/json", strings.Repeat(" ", 1025)), nethttp.StatusRequestEntityTooLarge, "a long body")
	expectStatus(t, post("application/json", "{}"), nethttp.StatusBadRequest, "a body with no code")

	phone := holdingToken(bed.phoneSignIn(t))
	bed.wantMe(t, phone, "the token")
	expectStatus(t, bed.fetch(newBrowser(nil), "GET", "/v1/me"), nethttp.StatusUnauthorized, "no caller")

	code := bed.phoneCode(t, phoneVerifier)
	failEveryCall(bed.db)
	expectStatus(t, bed.redeem(t, code, phoneVerifier), nethttp.StatusServiceUnavailable, "the code, Postgres failing")
	expectStatus(t, bed.fetch(phone, "GET", "/v1/me"), nethttp.StatusServiceUnavailable, "the token, Postgres failing")
	bed.db.Before(nil)
	expectStatus(t, bed.fetch(phone, "POST", "/auth/signout"), nethttp.StatusNoContent, "POST /auth/signout")

	routes, slot := map[int]bool{}, map[int]bool{}
	for _, answer := range bed.answers {
		if !answer.noStore() {
			continue
		}
		if strings.HasPrefix(answer.path, "/auth/app/") {
			routes[answer.status] = true
		} else {
			slot[answer.status] = true
		}
	}
	if got, want := slices.Sorted(maps.Keys(routes)), []int{200, 302, 303, 400, 403, 413, 415, 503}; !slices.Equal(got, want) {
		t.Errorf("the checks saw %d from the phone's routes, want %d", got, want)
	}
	if got, want := slices.Sorted(maps.Keys(slot)), []int{200, 204, 401, 503}; !slices.Equal(got, want) {
		t.Errorf("the checks saw %d from behind the auth slot, want %d", got, want)
	}
	if strings.Contains(bed.log.text(), "MARKER") {
		t.Errorf("MARKER in the log:\n%s", bed.log.text())
	}
}
