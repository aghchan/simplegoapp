package app

import (
	"context"
	"net/http"
	"reflect"
	"strconv"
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
// With app.WebApp or app.AppSignIn, the auth slot holds SessionMiddleware for
// every request off the connector's path. With app.WebApp, the web app's own
// requests go past the auth and timeout slots.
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
	timeout := pkghttp.TimeoutMW(this.budget)
	if this.isConnector != nil {
		timeout = skipConnector(this.isConnector, timeout)
	}
	inner := this.inner
	if this.isPublic != nil {
		timeout = publicTimeout(this.isPublic, this.budget, timeout)
		authMW = publicSkip(this.isPublic, authMW)
		inner = uncleanNotFound(inner)
	}
	if this.isWebApp != nil {
		timeout = webAppSkip(this.isWebApp, timeout)
	}

	chain := pkghttp.Chain(
		inner,
		pkghttp.RequestID,
		pkghttp.RequestLogger(this.logger),
		pkghttp.Recover(this.logger),
		pkghttp.CORS,
		timeout,
		authMW,
	)
	if this.isPublic != nil {
		chain = logPathMW(this.logged)(chain)
	}
	return chain
}

// skipConnector sends a request for which isConnector is true straight to
// the next handler, and every other request through timeout.
func skipConnector(isConnector func(*http.Request) bool, timeout pkghttp.Middleware) pkghttp.Middleware {
	return func(next http.Handler) http.Handler {
		cut := timeout(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isConnector(r) {
				next.ServeHTTP(w, r)
				return
			}
			cut.ServeHTTP(w, r)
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

func (this *App) Run() {
	server := &http.Server{
		Handler:      this.Handler(),
		Addr:         this.host + ":" + strconv.Itoa(this.port),
		WriteTimeout: 15 * time.Second,
		ReadTimeout:  15 * time.Second,
	}

	this.logger.Info(
		"Started server",
		"host", this.host,
		"port", strconv.Itoa(this.port),
	)
	server.ListenAndServe()
}
