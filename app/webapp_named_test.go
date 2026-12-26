package app

import (
	nethttp "net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
)

const (
	namedOnlyLine = "auth: only named people can sign in"
	anyoneLine    = "auth: anyone can sign in"
	refusedLine   = "auth: sign-in refused"

	namedList = "Ana.Named@example.test, kim@example.test"
)

// namedToken is a connector token for subject with claims over the valid ones.
func namedToken(iss *authtest.Issuer, subject string, claims map[string]any) string {
	all := iss.Claims(subject, a16Resource, time.Now())
	for name, value := range claims {
		all[name] = value
	}
	return iss.Token("RS256", all)
}

func emailClaims(email, verified any) map[string]any {
	return map[string]any{"email": email, "email_verified": verified}
}

// wantNotServed requires GET /v1/me and POST /mcp to refuse token because its
// account is not on the list.
func wantNotServed(t *testing.T, h nethttp.Handler, token, what string) {
	t.Helper()
	for path, w := range map[string]*httptest.ResponseRecorder{
		"/v1/me": do(h, "GET", "/v1/me", bearer(token)),
		"/mcp":   mcpPost(h, "/mcp", whoamiCall, token),
	} {
		what := what + " on " + path
		wantProblem(t, w, nethttp.StatusForbidden, "this account may not use this app", what)
		if got := problemCode(t, w); got != "forbidden" {
			t.Errorf("%s: code = %q, want forbidden", what, got)
		}
		if got := w.Header().Values("WWW-Authenticate"); len(got) != 0 {
			t.Errorf("%s: WWW-Authenticate = %q, want none", what, got)
		}
		if strings.Contains(w.Body.String(), "@") {
			t.Errorf("%s: an address in the body: %s", what, w.Body)
		}
	}
}

func TestNP1HostVariable(t *testing.T) {
	const want = "auth: auth_allowed_emails entry 1 is not an email address"
	for _, value := range []string{"  ", ","} {
		t.Run(value, func(t *testing.T) {
			got := panicOf(func() {
				newWebApp(t, webAppOptions{allowed: "nobody@example.invalid", allowedEnv: value})
			})
			if got != want {
				t.Fatalf("panic = %v, want %q", got, want)
			}
		})
	}
}

func TestNP8Startup(t *testing.T) {
	wantNoAddress := func(t *testing.T, log *kvLogger) {
		t.Helper()
		if strings.Contains(log.text(), "@") {
			t.Errorf("an address in the log:\n%s", log.text())
		}
	}
	wantAnyone := func(t *testing.T, log *kvLogger) {
		t.Helper()
		if got := log.find(anyoneLine); len(got) != 1 || got[0].level != "warn" {
			t.Errorf("%q lines = %v, want one at warn", anyoneLine, got)
		}
		if got := log.find(namedOnlyLine); len(got) != 0 {
			t.Errorf("%q lines = %v, want none", namedOnlyLine, got)
		}
		wantNoAddress(t, log)
	}

	t.Run("key absent", func(t *testing.T) {
		_, log := buildConnectorApp(t, authtest.NewIssuer(t), []interface{}{connectorEntry("/mcp")}, auth.NewService)
		wantAnyone(t, log)
	})

	t.Run("key empty", func(t *testing.T) {
		_, log := newWebApp(t, webAppOptions{})
		wantAnyone(t, log)
	})

	t.Run("a list", func(t *testing.T) {
		_, log := newWebApp(t, webAppOptions{allowed: "Ana.Named@example.test, kim@example.test,KIM@example.test"})
		got := log.find(namedOnlyLine)
		if len(got) != 1 || got[0].level != "info" || !reflect.DeepEqual(got[0].kv, map[string]any{"count": 2}) {
			t.Errorf("%q lines = %v, want one at info with only count 2", namedOnlyLine, got)
		}
		if got := log.find(anyoneLine); len(got) != 0 {
			t.Errorf("%q lines = %v, want none", anyoneLine, got)
		}
		wantNoAddress(t, log)
	})
}

func TestNP4WholeApp(t *testing.T) {
	const (
		subject     = "user_01NAMED"
		noEmail     = "no email"
		notVerified = "not verified"
		notOnList   = "not on the list"
	)
	iss := authtest.NewIssuer(t)
	unnamed := func(iss *authtest.Issuer, claim string, value any) string {
		claims := emailClaims("other@example.test", true)
		claims[claim] = value
		return namedToken(iss, subject, claims)
	}

	for _, kind := range []struct {
		name string
		opts webAppOptions
	}{
		{"with web sign-in", webAppOptions{}},
		{"a connector alone", webAppOptions{bare: true, noClientID: true}},
	} {
		var served atomic.Int32
		me := specMount(func(r *Router) {
			r.HandleFunc("/v1/me", func(w nethttp.ResponseWriter, r *nethttp.Request) { served.Add(1) }).Methods("GET")
		})
		start := func(t *testing.T, allowed string) (nethttp.Handler, *kvLogger) {
			t.Helper()
			opts := kind.opts
			opts.log = &kvLogger{}
			db := newSessionDB(t, opts.log)
			opts.iss, opts.db, opts.allowed = iss, db, allowed
			opts.routes = []interface{}{me, connectorEntry("/mcp")}
			app, log := newWebApp(t, opts)
			h := app.Handler()
			db.Reset()
			t.Cleanup(func() {
				if got := db.Calls(""); got != 0 {
					t.Errorf("%d Postgres calls, want 0", got)
				}
				if strings.Contains(log.text(), "@") {
					t.Errorf("an address in the log:\n%s", log.text())
				}
			})
			return h, log
		}
		// wantRuns requires the handler and the tool to have run n times each
		// since the last call.
		wantRuns := func(t *testing.T, n int32) {
			t.Helper()
			if me, tool := served.Swap(0), toolHits.Swap(0); me != n || tool != n {
				t.Errorf("the handler ran %d times and the tool %d, want %d each", me, tool, n)
			}
		}
		// wantRefused requires both ways in to refuse token, each with one line
		// that gives reason.
		wantRefused := func(t *testing.T, h nethttp.Handler, log *kvLogger, token, reason string) {
			t.Helper()
			wantRuns(t, 0)
			before := len(log.find(refusedLine))
			wantNotServed(t, h, token, reason)
			wantRuns(t, 0)
			lines := log.find(refusedLine)[before:]
			if len(lines) != 2 {
				t.Fatalf("%d refusal lines for two requests: %v", len(lines), lines)
			}
			ids := map[string]bool{}
			for _, line := range lines {
				id, _ := line.kv["request_id"].(string)
				if line.level != "info" || len(line.kv) != 2 || line.kv["reason"] != reason || id == "" {
					t.Errorf("refusal line %+v, want info with only request_id and the reason %q", line, reason)
				}
				ids[id] = true
			}
			if len(ids) != 2 {
				t.Errorf("the refusal lines are of %d requests, want 2", len(ids))
			}
		}

		t.Run(kind.name, func(t *testing.T) {
			toolHits.Store(0)
			h, log := start(t, namedList)

			for _, address := range []string{"ana.named@example.test", "ANA.Named@Example.Test"} {
				token := namedToken(iss, subject, emailClaims(address, true))
				expectStatus(t, do(h, "GET", "/v1/me", bearer(token)), nethttp.StatusOK, address+" on /v1/me")
				w := mcpPost(h, "/mcp", whoamiCall, token)
				expectStatus(t, w, nethttp.StatusOK, address+" on /mcp")
				if got := decodeToolResult(t, w); got.IsError {
					t.Errorf("%s: the tool answered the error %q", address, got.Text)
				}
				wantRuns(t, 1)
			}

			for _, tt := range []struct {
				name   string
				claims map[string]any
				reason string
			}{
				{"another address", emailClaims("other@example.test", true), notOnList},
				{"no claims", nil, noEmail},
				{"email a number", emailClaims(7, true), noEmail},
				{"the Kelvin sign", emailClaims("\u212aim@example.test", true), noEmail},
				{"verified a string", emailClaims("ana.named@example.test", "true"), notVerified},
				{"verified false", emailClaims("ana.named@example.test", false), notVerified},
				{"verified absent", map[string]any{"email": "ana.named@example.test"}, notVerified},
			} {
				t.Run(tt.name, func(t *testing.T) {
					wantRefused(t, h, log, namedToken(iss, subject, tt.claims), tt.reason)
				})
			}

			before := len(log.find(refusedLine))
			for name, token := range map[string]string{
				"forged":           unnamed(authtest.NewIssuer(t), "iss", iss.URL()),
				"expired":          unnamed(iss, "exp", time.Now().Add(-time.Hour).Unix()),
				"another audience": unnamed(iss, "aud", "https://b.example/mcp"),
			} {
				wantProblem(t, do(h, "GET", "/v1/me", bearer(token)), nethttp.StatusUnauthorized, "invalid token", name+" on /v1/me")
				wantProblem(t, mcpPost(h, "/mcp", whoamiCall, token), nethttp.StatusUnauthorized, "invalid token", name+" on /mcp")
			}
			wantRuns(t, 0)
			if got := log.find(refusedLine)[before:]; len(got) != 0 {
				t.Errorf("a bad token wrote the refusal lines %v", got)
			}
		})

		t.Run(kind.name+", the placeholder", func(t *testing.T) {
			toolHits.Store(0)
			h, log := start(t, "nobody@example.invalid")
			ana := namedToken(iss, subject, emailClaims("ana.named@example.test", true))
			wantRefused(t, h, log, ana, notOnList)
		})
	}
}

// namedBed is a webAppBed whose app is restarted with one list after another.
type namedBed struct{ *webAppBed }

// newNamedBed is a bed that treats each of addresses as a secret.
func newNamedBed(t *testing.T, addresses ...string) namedBed {
	t.Helper()
	bed := namedBed{newWebAppBed(t)}
	for _, address := range addresses {
		bed.secret(address, "/auth/session")
		bed.secret(strings.ToLower(address), "/auth/session")
	}
	return bed
}

func (this namedBed) restart(t *testing.T, allowed string) {
	t.Helper()
	this.build(t, webAppOptions{allowed: allowed, routes: []interface{}{
		meRoute(), Page("/invite/{code}", &e2ePage{}), WebSignIn(&e2eResult{}), connectorEntry("/mcp"),
	}})
}

// signInAs signs the person in on a browser of their own and returns their
// session cookie, which it requires to work.
func (this namedBed) signInAs(t *testing.T, subject, email, what string) string {
	t.Helper()
	this.fake.SetUser(subject, email)
	b := newBrowser(nil)
	wantLocation(t, this.signIn(t, b, "/auth/web/start?return=/trips"), "/trips")
	cookie := b.cookies[sessionCookie]
	this.wantIn(t, cookie, subject, what)
	return cookie
}

// holding is a fresh browser with cookie as its session cookie.
func holding(cookie string) *browser {
	b := newBrowser(nil)
	b.cookies[sessionCookie] = cookie
	return b
}

func (this namedBed) wantIn(t *testing.T, cookie, subject, what string) {
	t.Helper()
	w := this.fetch(holding(cookie), "GET", "/v1/me")
	expectStatus(t, w, nethttp.StatusOK, what)
	if got := w.Body.String(); got != subject {
		t.Errorf("%s: GET /v1/me = %q, want %q", what, got, subject)
	}
}

// wantOut requires cookie to be refused before any database read.
func (this namedBed) wantOut(t *testing.T, cookie, what string) {
	t.Helper()
	this.db.Reset()
	w := this.fetch(holding(cookie), "GET", "/v1/me")
	if got := this.db.Calls(""); got != 0 {
		t.Errorf("%s: %d Postgres calls, want 0", what, got)
	}
	wantProblem(t, w, nethttp.StatusUnauthorized, "invalid token", what)
}

func TestNP7ListChange(t *testing.T) {
	const (
		ana, anaEmail = "user_01ANA", "Ana.Named@example.test"
		kim, kimEmail = "user_01KIM", "kim@example.test"
	)
	bed := newNamedBed(t, anaEmail, "KIM@example.test", "lee@example.test")

	bed.restart(t, "")
	ana1 := bed.signInAs(t, ana, anaEmail, "1: Ana, no list")
	kim1 := bed.signInAs(t, kim, kimEmail, "1: Kim, no list")

	bed.restart(t, namedList)
	bed.wantOut(t, ana1, "2: Ana's cookie of 1")
	bed.wantOut(t, kim1, "2: Kim's cookie of 1")
	ana2 := bed.signInAs(t, ana, anaEmail, "2: Ana again")
	kim2 := bed.signInAs(t, kim, kimEmail, "2: Kim again")

	bed.restart(t, "KIM@example.test,ana.named@example.test")
	bed.wantIn(t, ana2, ana, "3: Ana's cookie of 2, the list in another order")
	bed.wantIn(t, kim2, kim, "3: Kim's cookie of 2, the list in another order")

	bed.restart(t, namedList+", lee@example.test")
	bed.wantOut(t, ana2, "4: Ana's cookie of 2, an address added")
	bed.wantOut(t, kim2, "4: Kim's cookie of 2, an address added")
	kim4 := bed.signInAs(t, kim, kimEmail, "4: Kim again")

	bed.restart(t, kimEmail)
	bed.wantOut(t, kim4, "5: Kim's cookie of 4, two addresses taken off")
	bed.wantOut(t, kim2, "5: Kim's cookie of 2, one address taken off")
	bed.signInAs(t, kim, kimEmail, "5: Kim again")
	bed.wantOut(t, ana2, "5: Ana's cookie of 2, Ana taken off")
	token := namedToken(bed.iss, ana, emailClaims("ana.named@example.test", true))
	wantNotServed(t, bed.h, token, "5: Ana's token")

	bed.db.Reset()
	bed.begin(t, holding(ana2), "/invite/abc?data=trip")
	if got := bed.db.Calls(""); got != 0 {
		t.Errorf("5: Ana's click on a page's link: %d Postgres calls, want 0", got)
	}
	if calls := bed.script.all(); len(calls) != 0 {
		t.Errorf("5: the page's result was told %+v, want nothing", calls)
	}

	bed.fake.SetUser(ana, anaEmail)
	refused := newBrowser(nil)
	wantLocation(t, bed.signIn(t, refused, "/auth/web/start?return=/trips"), "/signin?error=not_allowed&return=%2Ftrips")
	if _, held := refused.cookies[sessionCookie]; held {
		t.Error("5: Ana's refused sign-in set a session cookie")
	}

	bed.restart(t, namedList)
	bed.wantIn(t, ana2, ana, "6: Ana's cookie of 2, the list put back")
	expectStatus(t, bed.fetch(holding(ana2), "POST", "/auth/signout-all"), nethttp.StatusNoContent, "6: POST /auth/signout-all")
	wantProblem(t, bed.fetch(holding(ana2), "GET", "/v1/me"), nethttp.StatusUnauthorized, "invalid token", "6: Ana's cookie of 2, signed out")

	bed.restart(t, namedList)
	ana7 := bed.signInAs(t, ana, anaEmail, "7: Ana again")
	bed.restart(t, kimEmail)
	if err := bed.db.Delete(&auth.Session{}, "subject = ?", ana); err != nil {
		t.Fatal(err)
	}
	bed.restart(t, namedList)
	wantProblem(t, bed.fetch(holding(ana7), "GET", "/v1/me"), nethttp.StatusUnauthorized, "invalid token", "7: Ana's cookie, her rows deleted while she was off the list")
}

func TestNP8NoAddress(t *testing.T) {
	const (
		anaEmail   = "Ana.Named@example.test"
		otherEmail = "Other@example.test"
	)
	for name, allowed := range map[string]string{"a list": namedList, "no list": ""} {
		t.Run(name, func(t *testing.T) {
			addresses := []string{anaEmail, "kim@example.test", otherEmail}
			bed := newNamedBed(t, addresses...)
			bed.restart(t, allowed)

			cookie := bed.signInAs(t, "user_01ANA", anaEmail, "Ana")
			w := bed.fetch(holding(cookie), "GET", "/auth/session")
			expectStatus(t, w, nethttp.StatusOK, "GET /auth/session")
			if got, want := strings.TrimSpace(w.Body.String()), `{"subject":"user_01ANA","email":"`+anaEmail+`"}`; got != want {
				t.Errorf("GET /auth/session = %s, want %s", got, want)
			}
			if allowed != "" {
				bed.fake.SetUser("user_01OTHER", otherEmail)
				wantLocation(t, bed.signIn(t, newBrowser(nil), "/auth/web/start?return=/trips"), "/signin?error=not_allowed&return=%2Ftrips")
				lines := bed.log.find(refusedLine)
				if len(lines) != 1 {
					t.Fatalf("the refusal lines are %v, want one", lines)
				}
				line := lines[0]
				id, _ := line.kv["request_id"].(string)
				if line.level != "info" || len(line.kv) != 2 || line.kv["reason"] != "not on the list" || id == "" {
					t.Errorf("refusal line %+v, want info with only request_id and the reason %q", line, "not on the list")
				}
			}
			if got := bed.problems(); len(got) != 0 {
				t.Errorf("problems = %q, want none", got)
			}

			// The check must be able to fail, on a log of its own: the bed's
			// is checked again when the test ends.
			for _, address := range append(addresses, strings.ToLower(anaEmail)) {
				planted := &webAppBed{log: &kvLogger{}, secrets: bed.secrets}
				planted.log.Info("a line", "value", address)
				if len(planted.problems()) == 0 {
					t.Error("an address in a log line is no problem")
				}
			}
		})
	}
}
