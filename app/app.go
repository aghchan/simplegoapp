package app

import (
	"net/http"
	"reflect"
	"strconv"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/postgres"
)

type app interface {
	Run()
	Handler() http.Handler
}

// newLogger is a seam so tests can record what NewApp logs.
var newLogger = logger.NewService

type App struct {
	host     string
	port     int
	logger   logger.Logger
	postgres postgres.Service
	inner    http.Handler
	signIn   auth.Service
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
	mountConnector(router, entry, signIn, log, singletons)

	app := &App{
		logger:   log,
		host:     host,
		port:     port,
		postgres: postgresService.Interface().(postgres.Service),
		inner:    mount(router, signIn),
		signIn:   signIn,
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
func (this *App) Handler() http.Handler {
	authMW := pkghttp.Auth()
	if this.signIn != nil {
		authMW = this.signIn.Middleware()
	}

	return pkghttp.Chain(
		this.inner,
		pkghttp.RequestID,
		pkghttp.RequestLogger(this.logger),
		pkghttp.Recover(this.logger),
		pkghttp.CORS,
		pkghttp.TimeoutMW(10*time.Second),
		authMW,
	)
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
