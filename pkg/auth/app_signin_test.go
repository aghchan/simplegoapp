package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

const (
	appStarted      = "auth: app sign-in started"
	appStateRefused = "auth: app sign-in state refused"
	appDenied       = "auth: app sign-in denied"
	handoffFailed   = "auth: app sign-in handoff not stored"

	unusableChallenge = "not a challenge"
)

// testVerifier is the phone app's own PKCE verifier.
var testVerifier = strings.Repeat("MARKER-v", 5) + "abc"

// phoneLine is a log line of a phone's sign-in with kvs, as the recording
// logger writes it.
func phoneLine(msg string, kvs ...any) string {
	return fmt.Sprint(append(append([]any{msg}, kvs...), "request_id", phoneRequestID)...)
}

// phoneBeds are an app with both kinds of session and one with the phone's
// alone.
var phoneBeds = map[string]bedOptions{
	"both kinds":  {phone: true},
	"phone alone": {phone: true, noWeb: true},
}

func TestN1Start(t *testing.T) {
	for logged, sites := range map[string][]string{"none": {"none"}, "absent": nil} {
		t.Run(logged, func(t *testing.T) {
			bed := newBed(t, bedOptions{phone: true})
			cookie := bed.signIn(t, testSubject, testEmail)
			challenge := challengeFor(testVerifier)
			r := phoneGet("/auth/app/start?challenge="+challenge, sites...)
			r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: cookie})

			bed.db.Reset()
			rec := bed.sendStart(t, r)
			wantCalls(t, bed.db, "", 0)
			if rec.Code != http.StatusFound || rec.Header().Get("Referrer-Policy") != "no-referrer" {
				t.Fatalf("got %d with Referrer-Policy %q, want 302 and no-referrer", rec.Code, rec.Header().Get("Referrer-Policy"))
			}
			wantNoSetCookie(t, rec)

			base, rawQuery, _ := strings.Cut(rec.Header().Get("Location"), "?")
			if want := bed.workosSrv.URL + "/user_management/authorize"; base != want {
				t.Fatalf("Location = %q, want %q", base, want)
			}
			query, err := url.ParseQuery(rawQuery)
			if err != nil {
				t.Fatal(err)
			}
			state := query.Get("state")
			if len(state) != 150 {
				t.Fatalf("a state of %d characters, want 150", len(state))
			}
			s, reason := bed.svc.openState(state)
			if reason != "" || s.challenge != challenge || !s.expiry.Equal(bed.clock.Now().Add(10*time.Minute)) {
				t.Fatalf("opened challenge %q, expiry %v, reason %q", s.challenge, s.expiry, reason)
			}
			own := challengeFor(base64.RawURLEncoding.EncodeToString(s.verifier[:]))
			if own == challenge {
				t.Fatal("the server's challenge is the app's")
			}
			want := url.Values{
				"response_type":         {"code"},
				"client_id":             {"client_TEST"},
				"redirect_uri":          {"https://a.example/auth/app/callback"},
				"provider":              {"GoogleOAuth"},
				"code_challenge_method": {"S256"},
				"code_challenge":        {own},
				"state":                 {state},
			}
			if !reflect.DeepEqual(query, want) {
				t.Fatalf("query = %v, want %v", query, want)
			}

			wantLines(t, bed.log, appStarted, 1)
			wantLines(t, bed.log, phoneLine(appStarted, "sec_fetch_site", logged), 1)
		})
	}
}

func TestN2Start(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})
	good := challengeFor(testVerifier)

	for name, sites := range map[string][]string{
		"cross-site":    {"cross-site"},
		"same-site":     {"same-site"},
		"same-origin":   {"same-origin"},
		"empty":         {""},
		"two nones":     {"none", "none"},
		"none, another": {"none", "cross-site"},
	} {
		for _, challenge := range []string{good, unusableChallenge} {
			t.Run("Sec-Fetch-Site "+name+"/"+challenge, func(t *testing.T) {
				rec := bed.send(t, phoneGet("/auth/app/start?challenge="+url.QueryEscape(challenge), sites...))
				wantProblem(t, rec, http.StatusForbidden, "forbidden", "cross-site request refused", "")
				if got := rec.Header().Values("Location"); len(got) != 0 {
					t.Fatalf("Location = %q, want none", got)
				}
				wantNoSetCookie(t, rec)
			})
		}
	}

	for name, query := range map[string]string{
		"missing":                      "",
		"empty":                        "challenge=",
		"repeated":                     "challenge=" + good + "&challenge=" + good,
		"42 characters":                "challenge=" + good[:42],
		"44 characters":                "challenge=" + good + "A",
		"a plus":                       "challenge=" + good[:42] + "%2B",
		"an equals":                    "challenge=" + good[:42] + "%3D",
		"43 characters, one not ASCII": "challenge=" + good[:42] + "%C3%A9",
		"43 bytes, two not ASCII":      "challenge=" + good[:41] + "%C3%A9",
	} {
		t.Run("challenge "+name, func(t *testing.T) {
			rec := bed.send(t, phoneGet("/auth/app/start?"+query, "none"))
			wantAnswer(t, rec, testReturn+"?error=invalid_request")
			wantNoSetCookie(t, rec)
		})
	}

	t.Run("no random bytes", func(t *testing.T) {
		was := bed.svc.rand
		bed.svc.rand = iotest.ErrReader(errors.New("no random bytes"))
		defer func() { bed.svc.rand = was }()

		rec := bed.phoneStart(t, good)
		wantAnswer(t, rec, testReturn+"?error=unavailable")
		wantNoSetCookie(t, rec)
		wantLines(t, bed.log, "auth: app sign-in not started", 1)
	})

	wantLines(t, bed.log, appStarted, 0)
}

func TestN3Callback(t *testing.T) {
	for name, opts := range phoneBeds {
		t.Run(name, func(t *testing.T) {
			bed := newBed(t, opts)
			bed.setUser("user_01PHONE", "phone@example.test")

			code := bed.handoffCode(t, bed.finishPhone(t, bed.startPhone(t, testVerifier)))
			raw, err := base64.RawURLEncoding.DecodeString(code)
			if err != nil {
				t.Fatal(err)
			}
			hash := sha256.Sum256(raw[:32])

			rows := handoffRows(t, bed.db)
			if len(rows) != 1 {
				t.Fatalf("%d handoffs, want 1", len(rows))
			}
			row := rows[0]
			if !slices.Equal(row.CodeHash, hash[:]) {
				t.Error("CodeHash is not the SHA-256 of the code's id")
			}
			if row.Subject != "user_01PHONE" || row.Email != "phone@example.test" || row.Challenge != challengeFor(testVerifier) {
				t.Errorf("handoff of %q, %q, with challenge %q", row.Subject, row.Email, row.Challenge)
			}
			if want := bed.clock.Now().Add(60 * time.Second); !row.ExpiresAt.Equal(want) {
				t.Errorf("ExpiresAt = %v, want %v", row.ExpiresAt, want)
			}
			if n := len(allRows(t, bed.db)); n != 0 {
				t.Errorf("%d sessions stored, want none", n)
			}
			if got := bed.exchanged(); got != 1 {
				t.Errorf("%d exchanges, want 1", got)
			}
		})
	}
}

func TestN4Failures(t *testing.T) {
	const noUsableCode = "auth: app sign-in return has no usable code"
	refused := func(reason string) string { return phoneLine(appStateRefused, "reason", reason) }
	exchangeFailed := phoneLine("auth: app sign-in exchange failed")
	asSent := func(flow phoneFlow) string { return returnQuery(flow.state, flow.code) }
	withCode := func(code string) func(phoneFlow) string {
		return func(flow phoneFlow) string { return "state=" + flow.state + code }
	}
	withState := func(state string) func(phoneFlow) string {
		return func(flow phoneFlow) string { return returnQuery(state, flow.code) }
	}
	scripted := func(change func(f *fakeWorkOS)) func(*testing.T, *sessionBed, phoneFlow) string {
		return func(t *testing.T, bed *sessionBed, flow phoneFlow) string {
			d := testDeadlines
			bed.svc.deadlines = &d
			bed.scripted.configure(change)
			return asSent(flow)
		}
	}
	as := func(query func(phoneFlow) string) func(*testing.T, *sessionBed, phoneFlow) string {
		return func(_ *testing.T, _ *sessionBed, flow phoneFlow) string { return query(flow) }
	}

	for _, tt := range []struct {
		name     string
		scripted bool
		// set readies the bed, whose flow is back from WorkOS, and returns the
		// callback's query.
		set       func(t *testing.T, bed *sessionBed, flow phoneFlow) string
		reason    string
		logged    string // the one line that says why
		exchanges int
		calls     int // statements tried
	}{
		{name: "no state", set: as(func(flow phoneFlow) string { return "code=" + flow.code }), reason: "expired", logged: refused("missing")},
		{name: "two states", set: as(func(flow phoneFlow) string { return "state=" + flow.state + "&" + asSent(flow) }), reason: "expired", logged: refused("repeated")},
		{name: "a state of 513 bytes", set: as(withState(strings.Repeat("A", 513))), reason: "expired", logged: refused("too large")},
		{name: "a state changed", set: func(_ *testing.T, _ *sessionBed, flow phoneFlow) string {
			changed := []byte(flow.state)
			if changed[75] == 'A' {
				changed[75] = 'B'
			} else {
				changed[75] = 'A'
			}
			return withState(string(changed))(flow)
		}, reason: "expired", logged: refused("tampered")},
		{name: "a state's last character changed", set: as(func(flow phoneFlow) string {
			last := len(flow.state) - 1
			return returnQuery(flow.state[:last]+string(flow.state[last]+1), flow.code)
		}), reason: "expired", logged: refused("tampered")},
		{name: "a state after a line break", set: as(func(flow phoneFlow) string { return "state=%0A" + flow.state + "&code=" + flow.code }), reason: "expired", logged: refused("tampered")},
		{name: "a state of version 2", set: func(t *testing.T, bed *sessionBed, flow phoneFlow) string {
			plain := stateBytes(testState(bed.clock))
			plain[0] = 2
			return withState(sealWith(t, bed.svc, bed.svc.appKey, plain, "app-state"))(flow)
		}, reason: "expired", logged: refused("old version")},
		{name: "a state 10 min 1 s old", set: func(_ *testing.T, bed *sessionBed, flow phoneFlow) string {
			bed.clock.Advance(10*time.Minute + time.Second)
			return asSent(flow)
		}, reason: "expired", logged: refused("expired")},
		{name: "a flow cookie as the state", set: func(t *testing.T, bed *sessionBed, flow phoneFlow) string {
			return withState(flowCookie(t, bed.click(t, "return=/trips")).Value)(flow)
		}, reason: "expired", logged: refused("tampered")},
		{name: "a changed state and an error", set: as(func(phoneFlow) string { return "state=AAAA&error=access_denied" }), reason: "expired", logged: refused("tampered")},

		{name: "an error", set: as(withCode("&error=access_denied")), reason: "denied", logged: phoneLine(appDenied, "error", "access_denied")},
		{name: "an error and a code", set: as(func(flow phoneFlow) string { return asSent(flow) + "&error=access_denied" }), reason: "denied", logged: phoneLine(appDenied, "error", "access_denied")},
		{name: "an empty error", set: as(withCode("&error=")), reason: "denied", logged: phoneLine(appDenied, "error", "other")},

		{name: "no code", set: as(withCode("")), reason: "expired", logged: phoneLine(noUsableCode)},
		{name: "an empty code", set: as(withCode("&code=")), reason: "expired", logged: phoneLine(noUsableCode)},
		{name: "two codes", set: as(func(flow phoneFlow) string { return asSent(flow) + "&code=" + flow.code }), reason: "expired", logged: phoneLine(noUsableCode)},
		{name: "a code of 513 bytes", set: as(withCode("&code=" + strings.Repeat("c", 513))), reason: "expired", logged: phoneLine(noUsableCode)},
		{name: "an unknown code of 512 bytes", set: as(withCode("&code=" + strings.Repeat("c", 512))), reason: "expired", logged: exchangeFailed, exchanges: 1},

		{name: "WorkOS answers 400", scripted: true, set: scripted(func(f *fakeWorkOS) { f.status = 400 }), reason: "expired", logged: exchangeFailed, exchanges: 1},
		{name: "WorkOS answers 500", scripted: true, set: scripted(func(f *fakeWorkOS) { f.status = 500 }), reason: "unavailable", logged: exchangeFailed, exchanges: 1},
		{name: "WorkOS hangs", scripted: true, set: scripted(func(f *fakeWorkOS) { f.mode = "hang" }), reason: "unavailable", logged: exchangeFailed, exchanges: 1},
		{name: "WorkOS stalls in its answer", scripted: true, set: scripted(func(f *fakeWorkOS) { f.mode = "stall" }), reason: "unavailable", logged: exchangeFailed, exchanges: 1},
		{name: "every exchange slot held", set: func(t *testing.T, bed *sessionBed, flow phoneFlow) string {
			for i := 0; i < maxExchangesInFlight; i++ {
				release, ok := bed.svc.exchanges.start(bed.clock.Now(), "")
				if !ok {
					t.Fatalf("%d exchange slots free, want %d", i, maxExchangesInFlight)
				}
				t.Cleanup(release)
			}
			return asSent(flow)
		}, reason: "unavailable", logged: phoneLine("auth: app sign-in exchange limit reached")},

		{name: "a user id of 256 bytes", set: func(_ *testing.T, bed *sessionBed, flow phoneFlow) string {
			bed.setUser(strings.Repeat("u", 256), testEmail)
			return asSent(flow)
		}, reason: "unavailable", logged: handoffFailed, exchanges: 1},
		{name: "Postgres stopped", set: func(_ *testing.T, bed *sessionBed, flow phoneFlow) string {
			bed.db.Before(func(postgrestest.Call) error { return errors.New("hooked failure") })
			return asSent(flow)
		}, reason: "unavailable", logged: phoneLine(handoffFailed, "error", "hooked failure"), exchanges: 1, calls: 1},
		{name: "every session slot held", set: func(t *testing.T, bed *sessionBed, flow phoneFlow) string {
			holdSlots(t, bed.svc, maxSessionCalls)
			return asSent(flow)
		}, reason: "unavailable", logged: phoneLine("auth: session limit full"), exchanges: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bed := newBed(t, bedOptions{phone: true, scripted: tt.scripted})
			flow := bed.startPhone(t, testVerifier)
			query := tt.set(t, bed, flow)

			bed.db.Reset()
			rec := bed.send(t, phoneReturn(query))
			bed.db.Before(nil)
			wantCalls(t, bed.db, "", tt.calls)
			wantPhoneFailure(t, bed, rec, tt.reason)
			wantLines(t, bed.log, tt.logged, 1)
			if got := bed.exchanged(); got != tt.exchanges {
				t.Fatalf("%d exchanges, want %d", got, tt.exchanges)
			}
			bed.result.wantCalls(t)
		})
	}

	t.Run("the client left", func(t *testing.T) {
		bed := newBed(t, bedOptions{phone: true})
		flow := bed.startPhone(t, testVerifier)
		r := phoneReturn(asSent(flow))
		ctx, cancel := context.WithCancel(r.Context())
		cancel()

		wantPhoneFailure(t, bed, bed.send(t, r.WithContext(ctx)), "unavailable")
	})
}

func TestN4Boundaries(t *testing.T) {
	t.Run("a state exactly 10 minutes old, then a replay", func(t *testing.T) {
		bed := newBed(t, bedOptions{phone: true})
		flow := bed.startPhone(t, testVerifier)
		bed.clock.Advance(10 * time.Minute)
		bed.handoffCode(t, bed.finishPhone(t, flow))

		rec := bed.finishPhone(t, flow)
		wantAnswer(t, rec, testReturn+"?error=expired")
		wantNoSetCookie(t, rec)
		if n := len(handoffRows(t, bed.db)); n != 1 {
			t.Fatalf("%d handoffs, want 1", n)
		}
		if got := bed.exchanged(); got != 2 {
			t.Fatalf("%d exchanges, want 2", got)
		}
	})

	t.Run("a user id of 255 bytes", func(t *testing.T) {
		bed := newBed(t, bedOptions{phone: true})
		longest := strings.Repeat("u", 255)
		bed.setUser(longest, testEmail)
		bed.handoffCode(t, bed.finishPhone(t, bed.startPhone(t, testVerifier)))
		wantHandoffs(t, bed.db, longest)
	})

	for name, email := range map[string]any{"a number": 7, "321 bytes": longAddress(321)} {
		t.Run("email "+name, func(t *testing.T) {
			bed := newBed(t, bedOptions{
				phone:    true,
				scripted: true,
				user:     answerUser(t, map[string]any{"email": email}),
			})
			if address, ok := email.(string); ok {
				bed.person(address)
			}
			bed.handoffCode(t, bed.finishPhone(t, bed.startPhone(t, testVerifier)))
			if rows := handoffRows(t, bed.db); len(rows) != 1 || rows[0].Email != "" {
				t.Fatalf("handoffs = %+v, want one with no email", rows)
			}
			wantLines(t, bed.log, noUsableEmail, 1)
		})
	}
}

// roundTrip is an http.RoundTripper made of its function.
type roundTrip func(*http.Request) (*http.Response, error)

func (this roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return this(r) }

// The exchange has 5 s in production, when no test replaces the deadlines.
func TestN4ExchangeDeadline(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})
	flow := bed.startPhone(t, testVerifier)

	var deadlines []time.Time
	transport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = transport })
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		deadline, _ := r.Context().Deadline()
		deadlines = append(deadlines, deadline)
		return transport.RoundTrip(r)
	})

	before := time.Now()
	bed.handoffCode(t, bed.finishPhone(t, flow))
	after := time.Now()
	if len(deadlines) != 1 {
		t.Fatalf("%d requests to WorkOS, want 1", len(deadlines))
	}
	if got := deadlines[0]; got.Before(before.Add(5*time.Second)) || got.After(after.Add(5*time.Second)) {
		t.Fatalf("the exchange ends %v after the callback began, want 5 s", got.Sub(before))
	}
}

func TestN4Stall(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})
	flow := bed.startPhone(t, testVerifier)

	// The bed's own cleanup wants every slot free, so this one waits for the
	// callback to end after its answer.
	release, ended := make(chan struct{}), make(chan struct{})
	h := pkghttp.Buffered(300*time.Millisecond, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(ended)
		bed.h.ServeHTTP(w, r)
	}))
	t.Cleanup(func() {
		close(release)
		receive(t, ended)
	})
	inserting := make(chan struct{}, 1)
	bed.db.Before(func(call postgrestest.Call) error {
		if call.Method == "Insert" {
			inserting <- struct{}{}
			<-release
		}
		return nil
	})

	rec := bed.finishPhoneAt(t, h, flow)
	wantProblem(t, rec, http.StatusGatewayTimeout, "timeout", "request timed out", "")
	if got := rec.Header().Values("Location"); len(got) != 0 {
		t.Fatalf("Location = %q, want none", got)
	}
	wantNoSetCookie(t, rec)
	receive(t, inserting)
}

func TestN4LoggedError(t *testing.T) {
	for name, tt := range map[string]struct{ value, absent string }{
		"a marker":            {"MARKER%3C%3E", "MARKER"},
		"65 bytes of letters": {strings.Repeat("q", 65), "qqqq"},
	} {
		t.Run(name, func(t *testing.T) {
			bed := newBed(t, bedOptions{phone: true})
			flow := bed.startPhone(t, testVerifier)
			wantPhoneFailure(t, bed, bed.send(t, phoneReturn("state="+flow.state+"&error="+tt.value)), "denied")
			wantLines(t, bed.log, phoneLine(appDenied, "error", "other"), 1)
			logLacks(t, bed.log, tt.absent)
		})
	}
}

func TestS18Callback(t *testing.T) {
	// ready is a bed with an expired session and an expired handoff that no
	// sweep has seen.
	ready := func(t *testing.T) *sessionBed {
		t.Helper()
		bed := newBed(t, bedOptions{phone: true})
		hash := sha256.Sum256([]byte("a session"))
		err := bed.db.Insert(&Session{
			IDHash:     hash[:],
			Subject:    "user_01EXPIRED",
			Kind:       kindWeb,
			CreatedAt:  bed.clock.Now().Add(-8 * day),
			LastSeenAt: bed.clock.Now().Add(-8 * day),
			ExpiresAt:  bed.clock.Now().Add(-day),
		})
		if err != nil {
			t.Fatal(err)
		}
		bed.insertHandoff(t, "user_01EXPIRED", bed.clock.Now().Add(-time.Hour))
		return bed
	}

	t.Run("sweeps in the insert's slot", func(t *testing.T) {
		bed := ready(t)
		flow := bed.startPhone(t, testVerifier)
		holdSlots(t, bed.svc, maxSessionCalls-1)
		var calls []string
		bed.db.Before(func(call postgrestest.Call) error {
			calls = append(calls, call.Method)
			if release, ok := bed.svc.slots.take(); ok {
				release()
				t.Errorf("%s ran without a slot", call.Method)
			}
			return nil
		})
		rec := bed.finishPhone(t, flow)
		bed.db.Before(nil)

		bed.handoffCode(t, rec)
		if want := []string{"Insert", "Delete", "Delete"}; !slices.Equal(calls, want) {
			t.Fatalf("calls = %q, want %q", calls, want)
		}
		if n := len(allRows(t, bed.db)); n != 0 {
			t.Fatalf("%d sessions, want the expired one swept", n)
		}
		wantHandoffs(t, bed.db, "user_01TEST")
	})

	t.Run("a sweep that fails", func(t *testing.T) {
		bed := ready(t)
		bed.db.Before(failCond(sweepCond))
		rec := bed.finishPhone(t, bed.startPhone(t, testVerifier))
		bed.db.Before(nil)

		bed.handoffCode(t, rec)
		wantLines(t, bed.log, "auth: sweep failed", 2)
		wantHandoffs(t, bed.db, "user_01EXPIRED", "user_01TEST")
	})
}

func TestS21PhoneCross(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})
	flow := bed.startPhone(t, testVerifier)

	web := startedFlow{cookie: flow.state, state: flow.state, code: flow.code}
	rec := bed.send(t, bed.callback(web, returnQuery(web.state, web.code)))
	wantAnswer(t, rec, "/failed")
	bed.result.wantOnly(t, failed(FailExpired, ""))

	state := sealWith(t, bed.svc, bed.svc.webKey, stateBytes(testState(bed.clock)), "app-state")
	wantPhoneFailure(t, bed, bed.send(t, phoneReturn(returnQuery(state, flow.code))), "expired")
	if got := bed.exchanged(); got != 0 {
		t.Fatalf("%d exchanges, want none", got)
	}
}

func TestNP9SignInCheck(t *testing.T) {
	for _, tt := range claimCases() {
		t.Run(tt.name, func(t *testing.T) {
			allowed := tt.allowed
			if allowed == "" {
				allowed = testAllowed
			}
			bed := newBed(t, bedOptions{
				allowed:  allowed,
				noWeb:    true,
				phone:    true,
				scripted: true,
				user:     answerUser(t, tt.claims),
			})
			email, _ := tt.claims["email"].(string)
			bed.person(email)
			flow := bed.startPhone(t, testVerifier)

			bed.db.Reset()
			rec := bed.finishPhone(t, flow)
			if got := bed.exchanged(); got != 1 {
				t.Errorf("%d exchanges, want 1", got)
			}
			if tt.reason != "" {
				wantCalls(t, bed.db, "", 0)
				wantPhoneFailure(t, bed, rec, "not_allowed")
				wantRefusals(t, bed.log, tt.reason, 1)
				wantLines(t, bed.log, noUsableEmail, 0)
				return
			}
			bed.handoffCode(t, rec)
			if rows := handoffRows(t, bed.db); len(rows) != 1 || rows[0].Email != email {
				t.Fatalf("handoffs = %+v, want one with email %q", rows, email)
			}
			wantRefusals(t, bed.log, "", 0)
		})
	}
}
