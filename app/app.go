package app

import (
	"context"
	"errors"
	"math"
	"net"
	"net/http"
	"os"
	"os/signal"
	"reflect"
	"runtime/debug"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/pagectx"
	"github.com/aghchan/simplegoapp/pkg/postgres"
)

type app interface {
	Run()
	Handler() http.Handler
}

// newLogger is a seam so tests can record what NewApp logs.
var newLogger = logger.NewService

// timeoutBudget is how long a request may take. NewApp copies it once into
// App.budget, so TimeoutMW and the sign-in callback cannot disagree; tests set
// it before NewApp.
var timeoutBudget = 10 * time.Second

type App struct {
	host     string
	port     int
	logger   logger.Logger
	postgres postgres.Service
	inner    http.Handler
	signIn   auth.Service
	// isConnector reports the requests the router hands the connector; nil
	// without an app.MCP entry.
	isConnector func(*http.Request) bool
	// mcpPath is the app.MCP entry's path; "" without one.
	mcpPath string
	// logged, isPublic and isWebApp are mountPages' results: all nil in an app
	// with no page and no app.WebSignIn, app.WebApp or app.AppSignIn entry, and
	// isWebApp nil without app.WebApp.
	logged   []loggedRoute
	isPublic func(*http.Request) bool
	isWebApp func(*http.Request) bool
	// sessions is set with an app.WebApp or app.AppSignIn entry: the auth slot
	// then accepts sessions.
	sessions bool
	budget   time.Duration
	limits   pkghttp.Limits
	// address and subject are made once, so every Handler() counts in the same
	// places.
	address *pkghttp.Limiter
	subject *pkghttp.Limiter
	// absent lets one line an App say that callers have no address of their own.
	absent sync.Once
}

// creates instance of app with singletons of services and initializes router
//
// sets value of config struct
func NewApp(
	host string,
	port int,
	routes, serviceFuncs []interface{},
	models []interface{},
	config ...interface{},
) app {
	entry, routes := takeMCP(routes)
	web, routes := takeWebApp(routes)
	phone, routes := takeAppSignIn(routes)
	pages, webSignIn, routes := takePages(routes)
	log := newLogger()

	configs := make(map[string]interface{})
	if len(config) > 0 {
		configs = loadConfig(config[0])
	}
	limits := pkghttp.NewLimits(configs)
	if os.Getenv("ENV") == "PRODUCTION" {
		if limits.ClientIPHeader == "" {
			log.Warn("limits: no client address header, callers behind a proxy share one allowance")
		}
		// mountConnector stops an app with a connector instead
		if entry == nil && debug.SetMemoryLimit(-1) == math.MaxInt64 {
			log.Warn("limits: no memory limit, set GOMEMLIMIT")
		}
	}

	builtins := map[reflect.Type]reflect.Value{
		reflect.TypeOf(new(logger.Logger)).Elem(): reflect.ValueOf(log),
		reflect.TypeOf(configs):                   reflect.ValueOf(configs),
	}

	singletons, err := resolve(serviceFuncs, builtins)
	if err != nil {
		panic("initializing services: " + err.Error())
	}

	postgresService, ok := singletons[reflect.TypeOf(new(postgres.Service)).Elem()]
	if !ok {
		panic("postgres.NewService must be included in the service list")
	}

	var signIn auth.Service
	if svc, ok := singletons[reflect.TypeOf(new(auth.Service)).Elem()]; ok {
		signIn = svc.Interface().(auth.Service)
		if pkghttp.HasAuthMiddleware() {
			panic("auth.NewService and SetAuthMiddleware are both set; use one")
		}
	} else {
		log.Warn("auth: not registered, every route is public")
	}

	router := newRouter(log, singletons, routes)
	connector := mountConnector(router, entry, signIn, log, singletons)
	budget := timeoutBudget
	logged, isPublic, isWebApp := mountPages(router, pages, webSignIn, entry, web, phone, signIn, models, budget, log, singletons)

	isWebApp = readWebApp(isWebApp)
	app := &App{
		logger:      log,
		host:        host,
		port:        port,
		postgres:    postgresService.Interface().(postgres.Service),
		inner:       mount(router, signIn),
		signIn:      signIn,
		isConnector: connectorMatch(router, connector),
		logged:      logged,
		isPublic:    isPublic,
		isWebApp:    isWebApp,
		sessions:    web != nil || phone,
		budget:      budget,
		limits:      limits,
		address:     addressLimiter(limits, isWebApp),
		subject:     subjectLimiter(limits),
	}
	if entry != nil {
		app.mcpPath = entry.path
	}

	app.runMigrations(models)

	return app
}

func (this *App) runMigrations(models []interface{}) {
	this.postgres.RunMigrations(models)
}

// Handler is the router, or with sign-in the public-path dispatch in front of
// it, wrapped in the middleware chain. The auth slot holds the sign-in
// service's middleware when one is registered, else the SetAuthMiddleware hook.
// With a connector, the timeout slot lets the connector's requests past
// TimeoutMW, since pkg/mcp cuts them itself.
//
// BodyGrace is outside every layer that wraps the writer. The size limits are
// part of the timeout slot, so whatever passes the slot by, the connector, a
// page or the callback, keeps the caps of its own; being ahead of the auth
// slot, they refuse a declared length with no token check. The subject limit
// needs the caller the auth slot verified, and the connector's requests pass
// it by.
//
// The address limit is ahead of the auth slot, so a refused request costs no
// token check, and outside the timeout slot, so a request holds its place while
// its answer is written.
//
// With app.WebApp or app.AppSignIn, the auth slot holds SessionMiddleware for
// every request off the connector's path. With app.WebApp, the web app's own
// requests go past the auth and timeout slots, and so past the size limits,
// whose buffer would copy each file.
// To the address limit they are light: a file spends from its address's rate and
// takes no place, since places bound database connections and buffered answers
// and a file uses neither.
//
// An app with a page or a public sign-in route gets four wrappers more, and
// any other app none: logPathMW outside the whole chain, so every layer,
// Recover included, reads the logged path from its own request;
// publicTimeout around the timeout slot, so a page's or a sign-in route's
// request is cut whatever its Upgrade header; publicSkip around the auth
// slot; and uncleanNotFound around the inner handler.
func (this *App) Handler() http.Handler {
	authMW := pkghttp.Auth()
	if this.signIn != nil {
		authMW = this.signIn.Middleware()
	}
	if this.sessions {
		authMW = sessionAuth(this.mcpPath, authMW, this.signIn.SessionMiddleware())
	}
	sizes := pkghttp.LimitSizes(this.limits.BodyBytes, this.limits.ResponseBytes, this.logger)
	cut := pkghttp.TimeoutMW(this.budget)
	timeout := func(next http.Handler) http.Handler { return cut(sizes(next)) }
	subject := this.subject.Middleware
	if this.isConnector != nil {
		timeout = skipConnector(this.isConnector, timeout)
		subject = skipConnector(this.isConnector, subject)
	}
	inner := this.inner
	if this.isPublic != nil {
		timeout = publicTimeout(this.isPublic, this.budget, timeout)
		authMW = publicSkip(this.isPublic, authMW)
		inner = uncleanNotFound(inner)
	}
	address := this.address.Middleware
	if this.isWebApp != nil {
		timeout = webAppSkip(this.isWebApp, timeout)
		address = storeWebApp(this.isWebApp, address)
	}

	chain := pkghttp.Chain(
		inner,
		pkghttp.BodyGrace,
		pkghttp.RequestID,
		pkghttp.RequestLogger(this.logger),
		pkghttp.Recover(this.logger),
		pkghttp.CORS,
		pkghttp.CallerAddress(this.limits.ClientIPHeader, this.notCounted, this.addressAbsent),
		address,
		timeout,
		authMW,
		subject,
	)
	if this.isPublic != nil {
		chain = logPathMW(this.logged)(chain)
	}
	return chain
}

// addressLimiter counts requests by the key CallerAddress stored. A request
// that light reports spends from its address's rate and takes no place.
func addressLimiter(limits pkghttp.Limits, light func(*http.Request) bool) *pkghttp.Limiter {
	key := func(r *http.Request) string {
		key, _ := pkghttp.CallerKey(r.Context())
		return key
	}
	return pkghttp.NewLimiter(limits.InFlight, limits.AddressInFlight, limits.AddressRate, limits.AddressBurst, key, light)
}

// subjectLimiter counts requests by the person the auth slot verified, whatever
// address they come from. A request with no verified person is not limited. The
// bound over everyone is the address limiter's.
func subjectLimiter(limits pkghttp.Limits) *pkghttp.Limiter {
	key := func(r *http.Request) string {
		id, _ := auth.FromContext(r.Context())
		return id.Subject
	}
	return pkghttp.NewLimiter(0, limits.SubjectInFlight, limits.SubjectRate, limits.SubjectBurst, key, nil)
}

// notCounted reports the requests no address answers for: GET /health exactly,
// which the host sends and a full server must still answer, and the
// connector's, whose callers share the addresses of Claude's servers and which
// has places of its own.
func (this *App) notCounted(r *http.Request) bool {
	return r.Method == http.MethodGet && r.URL.Path == "/health" ||
		this.isConnector != nil && this.isConnector(r)
}

// addressAbsent logs the first counted request the named header gave no
// address, with the header's name and never its value.
func (this *App) addressAbsent() {
	this.absent.Do(func() {
		this.logger.Warn(
			"limits: client address header missing or not an address, callers share one allowance",
			"header", this.limits.ClientIPHeader,
		)
	})
}

// skipConnector sends a request for which isConnector is true straight to
// the next handler, and every other request through layer.
func skipConnector(isConnector func(*http.Request) bool, layer pkghttp.Middleware) pkghttp.Middleware {
	return func(next http.Handler) http.Handler {
		layered := layer(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isConnector(r) {
				next.ServeHTTP(w, r)
				return
			}
			layered.ServeHTTP(w, r)
		})
	}
}

// sessionAuth is the auth layer of an app with sessions: connector's for a
// request on mcpPath, whatever its method, so a session is never read there, and
// session's for every other. mcpPath is "" without a connector, and with one a
// clean path with no variable, which mux matches exactly.
func sessionAuth(mcpPath string, connector, session pkghttp.Middleware) pkghttp.Middleware {
	if mcpPath == "" {
		return session
	}
	return func(next http.Handler) http.Handler {
		withToken, withSession := connector(next), session(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == mcpPath {
				withToken.ServeHTTP(w, r)
				return
			}
			withSession.ServeHTTP(w, r)
		})
	}
}

// publicKey is the context key under which webAppSkip and publicTimeout store
// the request's public check for publicSkip.
type publicKey struct{}

// webAppKey is the context key under which storeWebApp keeps the request's web
// app check.
type webAppKey struct{}

// storeWebApp runs the chain's one web app check, a match against every route,
// ahead of layer. The address limiter in layer asks for the answer, and so does
// webAppSkip further in. The not-found handler matches again to serve a file.
func storeWebApp(isWebApp func(*http.Request) bool, layer pkghttp.Middleware) pkghttp.Middleware {
	return func(next http.Handler) http.Handler {
		layered := layer(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			layered.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), webAppKey{}, isWebApp(r))))
		})
	}
}

// readWebApp is isWebApp for a request that may have passed storeWebApp: it runs
// isWebApp only when no answer is stored. It is nil when isWebApp is.
func readWebApp(isWebApp func(*http.Request) bool) func(*http.Request) bool {
	if isWebApp == nil {
		return nil
	}
	return func(r *http.Request) bool {
		if web, stored := r.Context().Value(webAppKey{}).(bool); stored {
			return web
		}
		return isWebApp(r)
	}
}

// webAppSkip sends a request for which isWebApp is true straight to the next
// handler, stored as public, and every other request through timeout. Buffered
// would copy each file, and an answer from memory needs no cut.
func webAppSkip(isWebApp func(*http.Request) bool, timeout pkghttp.Middleware) pkghttp.Middleware {
	return func(next http.Handler) http.Handler {
		cut := timeout(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isWebApp(r) {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), publicKey{}, true)))
				return
			}
			cut.ServeHTTP(w, r)
		})
	}
}

// publicTimeout runs the request's one public check and stores the answer
// under publicKey. It sends a request for which isPublic is true, a page's or
// the callback's own, through Buffered whatever its headers, and every other
// request through timeout. TimeoutMW lets an Upgrade: websocket request past
// the cut, and a public request needs no token, so without this any caller
// could lift the budget from a page or the callback. It wraps the whole slot,
// skipConnector included, so a public request never meets either bypass.
func publicTimeout(isPublic func(*http.Request) bool, budget time.Duration, timeout pkghttp.Middleware) pkghttp.Middleware {
	return func(next http.Handler) http.Handler {
		cut := pkghttp.Buffered(budget, nil)(next)
		other := timeout(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			public := isPublic(r)
			r = r.WithContext(context.WithValue(r.Context(), publicKey{}, public))
			if public {
				cut.ServeHTTP(w, r)
				return
			}
			other.ServeHTTP(w, r)
		})
	}
}

// logPathMW stores the request's logged path, computed once from the request
// as it arrived, so no log line or problem shows a page's path as sent. A
// request with no logged path goes on as it came, with no copy made.
func logPathMW(routes []loggedRoute) pkghttp.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := logPath(routes, r.URL.Path)
			if path == "" {
				next.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r.WithContext(pagectx.WithLogPath(r.Context(), path)))
		})
	}
}

// publicSkip sends a request for which isPublic is true, a page's or the
// callback's own, straight to the next handler, and every other request
// through auth. It reads the answer webAppSkip or publicTimeout stored, and
// runs isPublic itself only when none is stored, so a missing answer never
// counts as public.
func publicSkip(isPublic func(*http.Request) bool, auth pkghttp.Middleware) pkghttp.Middleware {
	return func(next http.Handler) http.Handler {
		guarded := auth(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			public, stored := r.Context().Value(publicKey{}).(bool)
			if !stored {
				public = isPublic(r)
			}
			if public {
				next.ServeHTTP(w, r)
				return
			}
			guarded.ServeHTTP(w, r)
		})
	}
}

// uncleanNotFound answers a path mux would clean with the 404 in place of
// mux's redirect, whose Location would copy a page's capability or the
// callback's query, and in place of any route a SkipClean mount serves there.
func uncleanNotFound(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if unclean(r.URL.Path) {
			notFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Run serves until SIGTERM or SIGINT, and returns once the requests in flight
// are answered or limit_shutdown_seconds have passed. A listener that cannot
// open or fails ends the process with status 1.
func (this *App) Run() {
	ctx, uncatch := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer uncatch()

	l, err := net.Listen("tcp", this.host+":"+strconv.Itoa(this.port))
	if err != nil {
		this.logger.Fatal("server stopped", "error", err)
		return
	}
	this.logger.Info(
		"Started server",
		"host", this.host,
		"port", strconv.Itoa(this.port),
	)
	if err := this.serve(ctx, uncatch, l); err != nil {
		this.logger.Fatal("server stopped", "error", err)
	}
}

func (this *App) newServer() *http.Server {
	return &http.Server{
		Handler:           this.Handler(),
		ReadHeaderTimeout: time.Duration(this.limits.HeaderSeconds) * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       time.Duration(this.limits.IdleSeconds) * time.Second,
		MaxHeaderBytes:    this.limits.HeaderBytes,
		// net/http would answer OPTIONS * itself, outside every limit
		DisableGeneralOptionsHandler: true,
	}
}

// serve answers on l, bounded to limit_connections, until ctx ends. It then
// calls uncatch, so a second signal ends the process, and waits for the
// requests in flight. Its error is a failure to serve and never the stop.
func (this *App) serve(ctx context.Context, uncatch func(), l net.Listener) error {
	server := this.newServer()
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(pkghttp.LimitListener(l, this.limits.Connections)) }()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	uncatch()
	this.logger.Info("stopping server")
	// ctx has ended, so the wait has a context of its own
	wait, cancel := context.WithTimeout(context.Background(), time.Duration(this.limits.ShutdownSeconds)*time.Second)
	defer cancel()
	if err := server.Shutdown(wait); errors.Is(err, context.DeadlineExceeded) {
		this.logger.Warn("requests cut at shutdown")
	}
	return nil
}
