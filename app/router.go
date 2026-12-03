package app

import (
	"encoding/json"
	"fmt"
	nethttp "net/http"
	"net/url"
	"reflect"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/http/apierror"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/gorilla/mux"
)

const (
	Socket string = "SOCKET"
)

type Router = mux.Router

// healthRouteName marks the framework's own /health route, the one route
// allowed to match a sign-in public path.
const healthRouteName = "framework-health"

type specRoute struct {
	controller interface{}
	mount      func(router *Router)
}

// Spec registers a generated-API controller: fields are injected, then mount
// attaches the generated routes.
func Spec(controller interface{}, mount func(router *Router)) interface{} {
	v := reflect.ValueOf(controller)
	if mount == nil || v.Kind() != reflect.Ptr || v.IsNil() {
		panic("app.Spec requires a non-nil controller pointer and mount")
	}
	return specRoute{controller: controller, mount: mount}
}

type HealthController struct {
	http.Controller
}

func (this HealthController) GET(w http.ResponseWriter, req *http.Request) {
}

func injectFields(log logger.Logger, singletons map[reflect.Type]reflect.Value, controller reflect.Value) {
	for i := 0; i < controller.NumField(); i++ {
		field := controller.Field(i)
		fieldName := controller.Type().Field(i).Name

		var param reflect.Value
		if field.Type() == reflect.TypeOf(new(logger.Logger)).Elem() {
			param = reflect.ValueOf(log)
		} else {
			singleton, ok := singletons[field.Type()]
			if !ok {
				panic(fmt.Sprintf(
					"no provider for field %s (%s) of controller %s",
					fieldName, field.Type(), controller.Type(),
				))
			}

			param = singleton
		}

		if !param.Type().AssignableTo(field.Type()) && param.Kind() == reflect.Ptr {
			param = param.Elem()
		}
		if !param.Type().AssignableTo(field.Type()) {
			panic(fmt.Sprintf(
				"provider %s is not assignable to field %s of controller %s",
				param.Type(), fieldName, controller.Type(),
			))
		}

		field.Set(param)
	}
}

func newRouter(
	log logger.Logger,
	singletons map[reflect.Type]reflect.Value,
	pathWithControllers []interface{},
) *mux.Router {
	pathWithControllers = append(pathWithControllers, "/health", &HealthController{})

	addImbeddedStructs(log, singletons)
	router := mux.NewRouter()
	router.NotFoundHandler = nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		apierror.Write(w, r, apierror.NotFound("no such route"))
	})
	router.MethodNotAllowedHandler = nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		apierror.Write(w, r, apierror.MethodNotAllowed())
	})

	for i := 0; i < len(pathWithControllers); {
		if spec, ok := pathWithControllers[i].(specRoute); ok {
			injectFields(log, singletons, reflect.ValueOf(spec.controller).Elem())
			spec.mount(router)
			i++
			continue
		}

		path, ok := pathWithControllers[i].(string)
		if !ok {
			panic(fmt.Sprintf(
				"route registration: expected path string at position %d, got %T",
				i, pathWithControllers[i],
			))
		}
		if i+1 >= len(pathWithControllers) {
			panic("route registration: path " + path + " has no controller")
		}
		ctrl := pathWithControllers[i+1]
		if ctrl == nil || reflect.ValueOf(ctrl).Kind() != reflect.Ptr {
			panic(fmt.Sprintf(
				"route registration: expected controller pointer after %s, got %T",
				path, ctrl,
			))
		}
		controller := reflect.ValueOf(ctrl).Elem()
		i += 2
		isController := false

		injectFields(log, singletons, controller)

		for m := 0; m < controller.NumMethod(); m++ {
			method := controller.Type().Method(m)
			name := method.Name
			isSocket := Socket == name

			if ok := http.Verbs[name]; !ok && !isSocket {
				continue
			}

			route := router.
				HandleFunc(
					path,
					controller.Method(m).Interface().(func(http.ResponseWriter, *http.Request)),
				)
			if _, isHealth := ctrl.(*HealthController); isHealth && path == "/health" {
				route.Name(healthRouteName)
			}
			log.Info("route: ", "path", path, "method", name)

			if !isSocket {
				route.Methods(name)
			}

			isController = true
		}

		if !isController {
			panic("invalid controller, missing http verb handler")
		}
	}

	return router
}

// mount registers the sign-in metadata routes; a nil signIn mounts nothing.
func mount(router *mux.Router, signIn auth.Service) {
	if signIn == nil {
		return
	}

	rejectPublicPathClashes(router, signIn)

	body, err := json.Marshal(signIn.ResourceMetadata())
	if err != nil {
		panic("marshaling resource metadata: " + err.Error())
	}

	for _, path := range signIn.MetadataPaths() {
		router.HandleFunc(path, func(w nethttp.ResponseWriter, r *nethttp.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write(body)
		}).Methods(nethttp.MethodGet)
	}
}

// rejectPublicPathClashes panics when an app route matches /health or a
// metadata path, whatever the method: the sign-in middleware lets those paths
// through without a token, so such a route would run with no verified caller.
func rejectPublicPathClashes(router *mux.Router, signIn auth.Service) {
	publicPaths := append([]string{"/health"}, signIn.MetadataPaths()...)

	for _, path := range publicPaths {
		req := &nethttp.Request{Method: nethttp.MethodGet, URL: &url.URL{Path: path}}

		router.Walk(func(route *mux.Route, _ *mux.Router, _ []*mux.Route) error {
			if route.GetName() == healthRouteName {
				return nil
			}

			var m mux.RouteMatch
			if !route.Match(req, &m) && m.MatchErr != mux.ErrMethodMismatch {
				return nil
			}

			template, err := route.GetPathTemplate()
			if err != nil {
				template = "<no path>"
			}
			panic(fmt.Sprintf("app: route %s matches sign-in public path %s", template, path))
		})
	}
}

func addImbeddedStructs(logger logger.Logger, singletonsByType map[reflect.Type]reflect.Value) {
	imbeddedStructs := []interface{}{
		&http.Controller{Logger: logger},
	}

	for _, imbeddedStruct := range imbeddedStructs {
		singletonsByType[reflect.TypeOf(imbeddedStruct).Elem()] = reflect.ValueOf(imbeddedStruct)
	}
}
