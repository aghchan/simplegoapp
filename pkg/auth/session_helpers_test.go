package auth

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	"github.com/aghchan/simplegoapp/pkg/postgres"
	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

// newSessionService is newWebService on a database of its own that holds the
// sessions table. The clock starts at a whole second, UTC: Postgres keeps
// microseconds, and the boundary cases compare exactly.
func newSessionService(t *testing.T, workos string) (*service, *recordingLogger, *testClock, *postgrestest.Hooked) {
	t.Helper()
	return newSessionServiceFor(t, authtest.NewIssuer(t), workos)
}

// newSessionServiceFor is newSessionService with iss as its token issuer and
// change applied to its config. When its test ends it fails the test for each
// secret of log.leak in a log line (G1).
func newSessionServiceFor(t *testing.T, iss *authtest.Issuer, workos string, change ...func(config map[string]interface{})) (*service, *recordingLogger, *testClock, *postgrestest.Hooked) {
	t.Helper()
	log := &recordingLogger{}
	t.Cleanup(func() {
		for _, leak := range log.leak.found(log.Entries()) {
			t.Error(leak)
		}
	})
	db := postgrestest.Hook(postgrestest.New(t, log))
	db.RunMigrations([]interface{}{&Session{}})

	config := webConfig(iss, workos)
	for _, apply := range change {
		apply(config)
	}
	s := NewService(config, log, db).(*service)
	clock := &testClock{now: time.Now().UTC().Truncate(time.Second)}
	s.now = clock.Now
	return s, log, clock, db
}

// withList makes allowed the config's auth_allowed_emails; "" is no list.
func withList(allowed string) func(config map[string]interface{}) {
	return func(config map[string]interface{}) { config["auth_allowed_emails"] = allowed }
}

// sessionRows are subject's rows, the oldest last_seen_at first.
func sessionRows(t *testing.T, db postgres.Service, subject string) []Session {
	t.Helper()
	var rows []Session
	if err := db.Find(&rows, "subject = ?", subject); err != nil {
		t.Fatal(err)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].LastSeenAt.Before(rows[j].LastSeenAt) })
	return rows
}

// start starts a web session for subject on the service's own database. What
// identifies it joins the log's leak check.
func start(t *testing.T, s *service, subject string) ([]byte, Session) {
	t.Helper()
	return startKind(t, s, subject, kindWeb)
}

// startKind is start for a session of kind.
func startKind(t *testing.T, s *service, subject, kind string) ([]byte, Session) {
	t.Helper()
	email := subject + "@example.test"
	id, row, err := s.startSession(s.db, subject, email, kind)
	if err != nil {
		t.Fatal(err)
	}
	leak := &s.logger.(*recordingLogger).leak
	leak.session(id, row)
	leak.secret(s.checkedValue(kind, id), "Set-Cookie")
	leak.secret(subject)
	leak.secret(email)
	return id, row
}

// failCond is a hook that fails every call whose condition starts with cond.
func failCond(cond string) func(postgrestest.Call) error {
	return func(call postgrestest.Call) error {
		if hasCond(call, cond) {
			return errors.New("hooked failure")
		}
		return nil
	}
}

func hasCond(call postgrestest.Call, cond string) bool {
	if len(call.Conds) == 0 {
		return false
	}
	text, _ := call.Conds[0].(string)
	return strings.HasPrefix(text, cond)
}

// countLines is how many log lines hold msg.
func countLines(log *recordingLogger, msg string) int {
	count := 0
	for _, line := range log.Entries() {
		if strings.Contains(line, msg) {
			count++
		}
	}
	return count
}

// wantFreeSlots fails unless all 32 slots are free.
func wantFreeSlots(t *testing.T, s *service) {
	t.Helper()
	for i := 0; i < 32; i++ {
		release, ok := s.slots.take()
		if !ok {
			t.Fatalf("%d slots free, want 32", i)
		}
		defer release()
	}
}

// sessionBed is a service with sessions on, its sign-in routes, and the rest
// behind SessionMiddleware. When its test ends it fails the test if a secret
// leaked (G1) or a slot is held.
type sessionBed struct {
	svc    *service
	log    *recordingLogger
	clock  *testClock
	db     *postgrestest.Hooked
	iss    *authtest.Issuer
	result *resultRecorder // the web callback's result
	h      http.Handler    // the sign-in routes, and SessionMiddleware around the others; every other path, /guarded among them, answers 200 and the caller's subject, or "none"
	leak   leakCheck

	opts   bedOptions
	config map[string]interface{} // what newBed made svc with; remake changes a copy

	workos      *authtest.WorkOS // the WorkOS in use, unless scripted is set
	workosSrv   *httptest.Server
	workosCalls atomic.Int32 // the code exchanges workos received
	scripted    *fakeWorkOS  // nil but for bedOptions.scripted
}

// bedOptions choose what a bed's service has on; the zero value is web sessions
// alone, against authtest's fake WorkOS.
type bedOptions struct {
	allowed  string // auth_allowed_emails; "" is no list
	noWeb    bool   // no EnableWebSessions, no web callback
	phone    bool   // EnableAppSignIn, testReturn in the config, &Handoff{} migrated
	scripted bool   // fakeWorkOS in place of authtest's
	user     string // the scripted exchange's user, JSON; "" is the fake's default
}

// newSessionBed is a bed against authtest's fake WorkOS.
func newSessionBed(t *testing.T) *sessionBed {
	t.Helper()
	return newBed(t, bedOptions{})
}

// newNamedBed is newSessionBed with allowed as its auth_allowed_emails; "" is
// no list.
func newNamedBed(t *testing.T, allowed string) *sessionBed {
	t.Helper()
	return newBed(t, bedOptions{allowed: allowed})
}

// newScriptedBed is a bed whose code exchange a test scripts.
func newScriptedBed(t *testing.T) *sessionBed {
	t.Helper()
	return newBed(t, bedOptions{scripted: true})
}

// newScriptedNamedBed is newScriptedBed with allowed as its
// auth_allowed_emails, and user, JSON, as the user every exchange answers.
func newScriptedNamedBed(t *testing.T, allowed, user string) *sessionBed {
	t.Helper()
	return newBed(t, bedOptions{allowed: allowed, scripted: true, user: user})
}

// newBed builds the bed opts describe.
func newBed(t *testing.T, opts bedOptions) *sessionBed {
	t.Helper()
	bed := &sessionBed{iss: authtest.NewIssuer(t), opts: opts}
	bed.svc, bed.log, bed.clock, bed.db = newSessionServiceFor(t, bed.iss, bed.startWorkOS(t, opts), func(config map[string]interface{}) {
		withList(opts.allowed)(config)
		if opts.phone {
			config["auth_app_redirect_uri"] = testReturn
		}
		bed.config = config
	})
	if opts.phone {
		bed.db.RunMigrations([]interface{}{&Handoff{}})
	}
	t.Cleanup(func() {
		for _, leak := range bed.leak.found(bed.log.Entries()) {
			t.Error(leak)
		}
	})
	bed.mount(t, opts.allowed)
	return bed
}

// remake replaces svc and its routes, as a restart with newBed's config and
// change does: the database, clock, log and WorkOS stay.
func (this *sessionBed) remake(t *testing.T, change ...func(config map[string]interface{})) {
	t.Helper()
	config := maps.Clone(this.config)
	for _, apply := range change {
		apply(config)
	}
	this.svc = NewService(config, this.log, this.db).(*service)
	this.svc.now = this.clock.Now
	allowed, _ := config["auth_allowed_emails"].(string)
	this.mount(t, allowed)
}

// mount puts the routes of svc, whose auth_allowed_emails is allowed, on h. The
// list's addresses join the leak check.
func (this *sessionBed) mount(t *testing.T, allowed string) {
	t.Helper()
	for _, entry := range strings.Split(allowed, ",") {
		entry = strings.Trim(entry, " ")
		this.person(entry)
		this.person(strings.ToLower(entry))
	}

	// the router mounts the sign-in routes without the auth layer
	open, mux := http.NewServeMux(), http.NewServeMux()
	var session, signOut, signOutAll http.Handler
	if this.opts.phone {
		routes := this.svc.EnableAppSignIn()
		session, signOut, signOutAll = routes.Session, routes.SignOut, routes.SignOutAll
		open.Handle("/auth/app/start", routes.Start)
		open.Handle("/auth/app/callback", routes.Callback)
		open.Handle("/auth/app/token", routes.Token)
	}
	if !this.opts.noWeb {
		this.result = newResultRecorder()
		routes := this.svc.EnableWebSessions()
		session, signOut, signOutAll = routes.Session, routes.SignOut, routes.SignOutAll
		open.Handle("/auth/web/start", routes.Start)
		open.Handle("/auth/web/callback", this.svc.WebCallback(this.result, 10*time.Second))
	}
	mux.Handle("/auth/session", session)
	mux.Handle("/auth/signout", signOut)
	mux.Handle("/auth/signout-all", signOutAll)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		subject := "none"
		if id, ok := FromContext(r.Context()); ok {
			subject = id.Subject
		}
		_, _ = w.Write([]byte(subject))
	})
	open.Handle("/", this.svc.SessionMiddleware()(mux))
	this.h = open

	svc := this.svc
	t.Cleanup(func() { wantFreeSlots(t, svc) })
}

// startWorkOS starts the WorkOS opts choose and returns its address.
func (this *sessionBed) startWorkOS(t *testing.T, opts bedOptions) string {
	t.Helper()
	if opts.scripted {
		this.scripted = newFakeWorkOS(t)
		if opts.user != "" {
			this.scripted.configure(func(f *fakeWorkOS) { f.body = []byte(`{"user":` + opts.user + `}`) })
		}
		return this.scripted.url()
	}
	this.workos = authtest.NewWorkOS("client_TEST")
	this.workosSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			this.workosCalls.Add(1)
		}
		this.workos.ServeHTTP(w, r)
	}))
	t.Cleanup(this.workosSrv.Close)
	return this.workosSrv.URL
}

// exchanged is how many code exchanges the WorkOS in use received.
func (this *sessionBed) exchanged() int {
	if this.scripted != nil {
		return this.scripted.requests()
	}
	return int(this.workosCalls.Load())
}

// click is a person's click on /auth/web/start with returnQuery as its raw
// query. When it starts a flow, the flow's secrets join the leak check.
func (this *sessionBed) click(t *testing.T, returnQuery string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "https://a.example/auth/web/start?"+returnQuery, nil)
	clickHeaders(r)
	rec := this.send(t, r)
	if rec.Code == http.StatusFound {
		this.keepFlow(t, rec, r.URL.Path)
	}
	return rec
}

// begin is a click on the sign-in link of a page, /invite, by a browser whose
// session cookies are cookies. The page fails the test if BeginWebSignIn
// refuses it. A flow's secrets join the leak check.
func (this *sessionBed) begin(t *testing.T, data string, cookies ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := beginRequest()
	for _, cookie := range cookies {
		r.Header.Add("Cookie", sessionCookieName+"="+cookie)
	}
	rec := this.serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := this.svc.BeginWebSignIn(w, r, data); err != nil {
			t.Errorf("BeginWebSignIn: %v", err)
		}
	}), r)
	if rec.Code == http.StatusFound {
		this.keepFlow(t, rec, r.URL.Path)
	}
	return rec
}

// keepFlow adds the secrets of the flow rec, an answer from path, starts to the
// leak check, and lets a scripted WorkOS take its verifier.
func (this *sessionBed) keepFlow(t *testing.T, rec *httptest.ResponseRecorder, path string) {
	t.Helper()
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	cookie := flowCookie(t, rec).Value
	f, reason := this.svc.openFlow(cookie)
	if reason != "" {
		t.Fatalf("the start's cookie does not open: %s", reason)
	}
	this.secret(cookie, "Set-Cookie")
	// http.Redirect repeats the Location as a link in the 302's body
	this.secret(location.Query().Get("state"), "Location", path)
	this.secret(location.Query().Get("code_challenge"), "Location", path)
	this.secret(base64.RawURLEncoding.EncodeToString(f.verifier[:]), "")
	if this.scripted != nil {
		this.scripted.allowChallenge(location.Query().Get("code_challenge"))
	}
}

// startedFlow is a sign-in the person has come back from WorkOS with.
type startedFlow struct{ cookie, state, code string }

// startFlow clicks through to WorkOS and signs in there.
func (this *sessionBed) startFlow(t *testing.T, returnPath string) startedFlow {
	t.Helper()
	return this.follow(t, this.click(t, "return="+url.QueryEscape(returnPath)))
}

// startPageFlow is startFlow from a page's link, with data for its result.
func (this *sessionBed) startPageFlow(t *testing.T, data string) startedFlow {
	t.Helper()
	return this.follow(t, this.begin(t, data))
}

// follow signs in at WorkOS, where rec sends the browser.
func (this *sessionBed) follow(t *testing.T, rec *httptest.ResponseRecorder) startedFlow {
	t.Helper()
	if rec.Code != http.StatusFound {
		t.Fatalf("the start answered %d to %q, want 302", rec.Code, rec.Header().Get("Location"))
	}
	location := rec.Header().Get("Location")
	parsed, err := url.Parse(location)
	if err != nil {
		t.Fatal(err)
	}
	flow := startedFlow{cookie: flowCookie(t, rec).Value, state: parsed.Query().Get("state"), code: testCode}
	if this.scripted == nil {
		flow.code = this.authorize(t, location)
	}
	this.secret(flow.code, "")
	return flow
}

// authorize follows location to the fake WorkOS and returns the code it sends
// the browser back with.
func (this *sessionBed) authorize(t *testing.T, location string) string {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	answer, err := client.Get(location)
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	back, err := answer.Location()
	if err != nil {
		t.Fatalf("authorize answered %d: %v", answer.StatusCode, err)
	}
	return back.Query().Get("code")
}

// callback is flow's browser returning from WorkOS with query.
func (this *sessionBed) callback(flow startedFlow, query string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "https://a.example/auth/web/callback?"+query, nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	if flow.cookie != "" {
		r.AddCookie(&http.Cookie{Name: flowCookieName, Value: flow.cookie})
	}
	return r
}

// finish returns flow to the callback as WorkOS sent it back.
func (this *sessionBed) finish(t *testing.T, flow startedFlow) *httptest.ResponseRecorder {
	t.Helper()
	return this.finishAt(t, this.h, flow)
}

// finishAt is finish at h. A session cookie in the answer joins the leak check.
func (this *sessionBed) finishAt(t *testing.T, h http.Handler, flow startedFlow) *httptest.ResponseRecorder {
	t.Helper()
	rec := this.sendTo(t, h, this.callback(flow, returnQuery(flow.state, flow.code)))
	if value := sessionValue(rec); value != "" {
		this.secret(value, "Set-Cookie")
		if id, ok := this.svc.checkedID(kindWeb, value); ok {
			this.secret(base64.RawURLEncoding.EncodeToString(id), "Set-Cookie")
		}
	}
	return rec
}

// signInThrough signs the fake's user in to the web app, from the click to the
// callback's answer.
func (this *sessionBed) signInThrough(t *testing.T, returnPath string) *httptest.ResponseRecorder {
	t.Helper()
	return this.finish(t, this.startFlow(t, returnPath))
}

// setUser makes id and email the fake's user, whose values may appear only in
// an answer to themself.
func (this *sessionBed) setUser(id, email string) {
	this.workos.SetUser(id, email)
	this.person(id)
	this.person(email)
}

// sessionValue is the session cookie rec sets, or "".
func sessionValue(rec *httptest.ResponseRecorder) string {
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			return cookie.Value
		}
	}
	return ""
}

// allRows are the sessions of every subject.
func allRows(t *testing.T, db postgres.Service) []Session {
	t.Helper()
	var rows []Session
	if err := db.Find(&rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

// signIn starts a web session and returns its cookie's value.
func (this *sessionBed) signIn(t *testing.T, subject, email string) string {
	t.Helper()
	id, row, err := this.svc.startSession(this.db, subject, email, kindWeb)
	if err != nil {
		t.Fatal(err)
	}
	value := this.svc.checkedValue(kindWeb, id)
	this.leak.session(id, row)
	this.secret(value, "Set-Cookie")
	this.person(subject)
	this.person(email)
	return value
}

// connectorToken is a valid connector token for subject.
func (this *sessionBed) connectorToken(subject string) string {
	token := this.iss.Token("RS256", this.iss.Claims(subject, testResource, this.clock.Now()))
	this.secret(token, "")
	this.person(subject)
	return token
}

// send runs r through the bed's handler and keeps the answer for the leak
// check. It fails unless the answer carries Cache-Control: no-store (G2).
func (this *sessionBed) send(t *testing.T, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	return this.sendTo(t, this.h, r)
}

// sendTo is send to h, for a case that wraps the bed's handler. It may run on
// a goroutine of the test's own.
func (this *sessionBed) sendTo(t *testing.T, h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := this.serve(h, r)
	if got := rec.Header().Values("Cache-Control"); rec.Code != http.StatusGatewayTimeout && !slices.Equal(got, []string{"no-store"}) {
		t.Errorf("%s %s: %d with Cache-Control %q, want no-store", r.Method, r.URL.Path, rec.Code, got)
	}
	return rec
}

// serve keeps h's answer for the leak check without G2's rule, for a public
// path.
func (this *sessionBed) serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	this.leak.add(r.URL.Path, rec)
	return rec
}

// secret names a value that no log line may hold, and an answer only in one of
// carriers: a header's name, or the path whose answers' body may hold it. ""
// is nowhere.
func (this *sessionBed) secret(value string, carriers ...string) {
	this.leak.secret(value, carriers...)
}

// person is secret for a subject or an email, which only an answer to the person
// themself may hold.
func (this *sessionBed) person(value string) {
	this.secret(value, "/auth/session", "/guarded", "/auth/app/token")
}

// sameOrigin makes r the app's own request with cookie as its session cookie.
func sameOrigin(r *http.Request, cookie string) *http.Request {
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Add("Cookie", sessionCookieName+"="+cookie)
	return r
}

// leakCheck finds secrets outside their carriers.
type leakCheck struct {
	mu      sync.Mutex
	secrets map[string][]string // value -> carriers
	answers []answerSeen
}

type answerSeen struct {
	path   string
	header http.Header
	body   string
}

func (this *leakCheck) secret(value string, carriers ...string) {
	if value == "" {
		return
	}
	this.mu.Lock()
	defer this.mu.Unlock()
	if this.secrets == nil {
		this.secrets = map[string][]string{}
	}
	this.secrets[value] = append(this.secrets[value], carriers...)
}

// session names id, which only its cookie, or for a phone the token's answer,
// may carry, and row's hash.
func (this *leakCheck) session(id []byte, row Session) {
	carrier := "Set-Cookie"
	if row.Kind == kindApp {
		carrier = "/auth/app/token"
	}
	this.secret(base64.RawURLEncoding.EncodeToString(id), carrier)
	this.secret(string(id))
	this.secret(hex.EncodeToString(row.IDHash))
}

func (this *leakCheck) add(path string, rec *httptest.ResponseRecorder) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.answers = append(this.answers, answerSeen{path: path, header: rec.Header().Clone(), body: rec.Body.String()})
}

// found describes each leak in lines and in the answers kept.
func (this *leakCheck) found(lines []string) []string {
	this.mu.Lock()
	defer this.mu.Unlock()

	var leaks []string
	for value, carriers := range this.secrets {
		for _, line := range lines {
			if strings.Contains(line, value) {
				leaks = append(leaks, fmt.Sprintf("secret %q in log line %q", value, line))
			}
		}
		for _, answer := range this.answers {
			for name, values := range answer.header {
				if !slices.Contains(carriers, name) && strings.Contains(strings.Join(values, "\n"), value) {
					leaks = append(leaks, fmt.Sprintf("secret %q in header %s of an answer from %s", value, name, answer.path))
				}
			}
			if !slices.Contains(carriers, answer.path) && strings.Contains(answer.body, value) {
				leaks = append(leaks, fmt.Sprintf("secret %q in the body of an answer from %s", value, answer.path))
			}
		}
	}
	return leaks
}
