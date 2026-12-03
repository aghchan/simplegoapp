package app

import (
	"net/http"
	"reflect"
	"strconv"
	"time"

	"github.com/gorilla/mux"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/postgres"
)

type app interface {
	Run()
}

type App struct {
	host     string
	port     int
	logger   logger.Logger
	postgres postgres.Service
	router   *mux.Router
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
	log := logger.NewService()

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

	app := &App{
		logger:   log,
		host:     host,
		port:     port,
		postgres: postgresService.Interface().(postgres.Service),
		router:   newRouter(log, singletons, routes),
	}

	app.runMigrations(models)

	return app
}

func (this *App) runMigrations(models []interface{}) {
	this.postgres.RunMigrations(models)
}

func (this *App) Run() {
	server := &http.Server{
		Handler: pkghttp.Chain(
			this.router,
			pkghttp.RequestID,
			pkghttp.RequestLogger(this.logger),
			pkghttp.Recover(this.logger),
			pkghttp.CORS,
			pkghttp.TimeoutMW(10*time.Second),
			pkghttp.Auth(),
		),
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
