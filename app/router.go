package app

import (
	"encoding/json"
	"fmt"
	"math"
	nethttp "net/http"
	"net/url"
	"os"
	"path"
	"reflect"
	"runtime/debug"
	"strings"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/http/apierror"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/mcp"
	"github.com/gorilla/mux"
)

const (
	Socket string = "SOCKET"
)

type Router = mux.Router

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

type mcpRoute struct {
	path     string
	info     mcp.Info
	toolSets []mcp.ToolSet
}

// MCP registers the app's connector: POST path serves the tool sets' tools
// behind sign-in. Tool sets are injected like controllers. It checks nothing;
// NewApp does.
func MCP(path string, info mcp.Info, toolSets ...mcp.ToolSet) interface{} {
	return mcpRoute{path: path, info: info, toolSets: toolSets}
}

// takeMCP returns the app.MCP entry, nil when there is none, and the other
// routes in order in a new slice.
func takeMCP(routes []interface{}) (*mcpRoute, []interface{}) {
	var entry *mcpRoute
	var rest []interface{}
	for _, route := range routes {
		found, ok := route.(mcpRoute)
		if !ok {
			rest = append(rest, route)
			continue
		}
		if entry != nil {
			panic("app.MCP registered twice")
		}
		entry = &found
	}
	return entry, rest
}

// pageRoute is an app.Page entry. methods holds GET and POST as the
// controller has them, in that order; prefix is splitTemplate's.
type pageRoute struct {
	path       string
	controller interface{}
	prefix     string
	methods    []string
}

type webSignInRoute struct {
	result interface{}
}

// Page registers a server-rendered page at path: the controller's exported
// fields are injected, and its value-receiver GET and POST methods serve the
// page without a token. It checks nothing; NewApp does.
func Page(path string, controller interface{}) interface{} {
	return pageRoute{path: path, controller: controller}
}

// WebSignIn registers the app's web sign-in result, a struct pointer
// implementing auth.WebSignInResult whose exported fields are injected. It
// checks nothing; NewApp does.
func WebSignIn(result interface{}) interface{} {
	return webSignInRoute{result: result}
}

// takePages returns the app.Page entries in order, the app.WebSignIn entry,
// nil when there is none, and the other routes in order in a new slice. It
// raises the registration mistakes the slice alone shows.
func takePages(routes []interface{}) ([]*pageRoute, *webSignInRoute, []interface{}) {
	var pages []*pageRoute
	var regexps []string
	var signIn *webSignInRoute
	var rest []interface{}
	for _, route := range routes {
		switch entry := route.(type) {
		case pageRoute:
			page, expr := checkPage(entry)
			for i, earlier := range regexps {
				if earlier == expr {
					panic("app.Page paths " + pages[i].path + " and " + page.path + " are the same template")
				}
			}
			pages = append(pages, page)
			regexps = append(regexps, expr)
		case webSignInRoute:
			if signIn != nil {
				panic("app.WebSignIn registered twice")
			}
			v := reflect.ValueOf(entry.result)
			if _, ok := entry.result.(auth.WebSignInResult); !ok ||
				v.Kind() != reflect.Ptr || v.IsNil() || v.Elem().Kind() != reflect.Struct {
				panic(fmt.Sprintf(
					"app.WebSignIn value %T must be a non-nil pointer to a struct implementing auth.WebSignInResult",
					entry.result,
				))
			}
			checkPageFields(v.Elem().Type())
			signIn = &entry
		default:
			rest = append(rest, route)
		}
	}
	return pages, signIn, rest
}

// checkPage raises the slice-only mistakes of one app.Page entry, messages
// 1-9 in order, and returns the entry with its prefix and methods filled in
// and the path regexp mux builds for its template, in which variable names
// vanish and patterns stay.
func checkPage(entry pageRoute) (*pageRoute, string) {
	path := entry.path
	v := reflect.ValueOf(entry.controller)
	if entry.controller == nil || v.Kind() != reflect.Ptr || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		panic(fmt.Sprintf("app.Page path %s: controller must be a non-nil pointer to a struct, got %T", path, entry.controller))
	}
	if !strings.HasPrefix(path, "/") {
		panic("app.Page path " + path + " must start with /")
	}
	sample, prefix, err := splitTemplate(path)
	if err != nil {
		panic("app.Page path " + path + " does not parse as a route: " + err.Error())
	}
	// splitTemplate accepts what mux refuses, such as {} or a pattern that
	// does not compile.
	expr, err := mux.NewRouter().NewRoute().Path(path).GetPathRegexp()
	if err != nil {
		panic("app.Page path " + path + " does not parse as a route: " + err.Error())
	}
	for _, c := range sample {
		if c >= 0x80 || !pagePathChar(byte(c)) {
			panic(fmt.Sprintf("app.Page path %s holds %q, which a page path's fixed text cannot hold", path, c))
		}
	}
	if unclean(sample) {
		panic("app.Page path " + path + " must be a clean path")
	}
	if prefix == "/" {
		panic("app.Page path " + path + " has a variable in its first segment")
	}

	// Methods are read on the struct value, as a path pair's are, so a
	// pointer-receiver GET is not found and says so here.
	controller := v.Elem()
	var methods []string
	for _, name := range []string{nethttp.MethodGet, nethttp.MethodPost} {
		if controller.MethodByName(name).IsValid() {
			methods = append(methods, name)
		}
	}
	if len(methods) == 0 {
		panic(fmt.Sprintf("app.Page path %s: %s has neither GET nor POST", path, controller.Type()))
	}
	for _, name := range []string{nethttp.MethodPut, nethttp.MethodDelete, Socket} {
		if controller.MethodByName(name).IsValid() {
			panic(fmt.Sprintf("app.Page path %s: %s has %s; a page has only GET and POST", path, controller.Type(), name))
		}
	}
	checkPageFields(controller.Type())

	return &pageRoute{path: path, controller: entry.controller, prefix: prefix, methods: methods}, expr
}

// checkPageFields refuses a page or app.WebSignIn field whose type is one
// refusedField names: a paid call must never run on a request without a
// token.
func checkPageFields(t reflect.Type) {
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if refusedField(field.Type.PkgPath(), field.Type.Name()) {
			panic(fmt.Sprintf(
				"field %s of %s is %s, which a page or app.WebSignIn value never holds",
				field.Name, t, field.Type,
			))
		}
	}
}

type HealthController struct {
	http.Controller
}

func (this HealthController) GET(w http.ResponseWriter, req *http.Request) {
	health(w, req)
}

func health(w nethttp.ResponseWriter, r *nethttp.Request) {}

func methodNotAllowed(w nethttp.ResponseWriter, r *nethttp.Request) {
	apierror.Write(w, r, apierror.MethodNotAllowed())
}

func injectFields(log logger.Logger, singletons map[reflect.Type]reflect.Value, controller reflect.Value) {
	for i := 0; i < controller.NumField(); i++ {
		field := controller.Field(i)
		fieldName := controller.Type().Field(i).Name
		if !field.CanSet() {
			panic(fmt.Sprintf(
				"field %s of %s is unexported; injected fields must be exported",
				fieldName, controller.Type(),
			))
		}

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
	router.MethodNotAllowedHandler = nethttp.HandlerFunc(methodNotAllowed)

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

// mountConnector checks the app.MCP entry, injects its tool sets, adds
// POST <path> serving their tools and returns that route. A nil entry adds
// nothing and returns nil.
//
// The clash check probes the router with a bare POST carrying only the path,
// over plain http. A route is not seen when the probe fails one of its Host,
// Headers, Queries, Schemes or MatcherFunc conditions, such as
// Host("a.example") or Schemes("https"); such a route answers the requests
// that meet it instead of the connector, with sign-in still applied.
func mountConnector(
	router *mux.Router,
	entry *mcpRoute,
	signIn auth.Service,
	log logger.Logger,
	singletons map[reflect.Type]reflect.Value,
) *mux.Route {
	if entry == nil {
		return nil
	}
	if signIn == nil {
		panic("app.MCP requires auth.NewService in the service list")
	}
	// SetMemoryLimit(-1) changes nothing and returns math.MaxInt64 when
	// neither GOMEMLIMIT nor a call has set a limit.
	if os.Getenv("ENV") == "PRODUCTION" && debug.SetMemoryLimit(-1) == math.MaxInt64 {
		panic("app.MCP in production requires a memory limit: set GOMEMLIMIT=400MiB")
	}
	if !strings.HasPrefix(entry.path, "/") {
		panic("app.MCP path " + entry.path + " must start with /")
	}
	// mux records a bad template on the route, which then never matches.
	if err := mux.NewRouter().Path(entry.path).GetError(); err != nil {
		panic("app.MCP path " + entry.path + " does not parse as a route: " + err.Error())
	}
	// mux redirects a path cleanPath changes and matches the decoded path,
	// so a connector at either is never reached.
	if strings.Contains(entry.path, "%") || cleanPath(entry.path) != entry.path {
		panic("app.MCP path " + entry.path + " must be a clean path with no %")
	}
	for _, public := range signIn.PublicPaths() {
		if entry.path == public {
			panic("app.MCP path " + entry.path + " is a public path")
		}
	}

	// Match returns false on a method mismatch when MethodNotAllowedHandler
	// is nil, so the mismatch counts whatever Match returned.
	probe := &nethttp.Request{Method: nethttp.MethodPost, URL: &url.URL{Path: entry.path}, Header: nethttp.Header{}}
	var m mux.RouteMatch
	if (router.Match(probe, &m) && m.MatchErr == nil) || m.MatchErr == mux.ErrMethodMismatch {
		panic("app.MCP path " + entry.path + " is already answered by a route on the router")
	}

	if len(entry.toolSets) == 0 {
		panic("app.MCP has no tool set")
	}
	if entry.info.Name == "" {
		panic("app.MCP Info.Name is empty")
	}
	if entry.info.Version == "" {
		panic("app.MCP Info.Version is empty")
	}
	for _, set := range entry.toolSets {
		v := reflect.ValueOf(set)
		if set == nil || v.Kind() != reflect.Ptr || v.IsNil() || v.Elem().Kind() != reflect.Struct {
			panic(fmt.Sprintf("app.MCP tool set %T is not a pointer to a struct", set))
		}
	}
	for _, set := range entry.toolSets {
		injectFields(log, singletons, reflect.ValueOf(set).Elem())
	}

	var tools []mcp.Tool
	for _, set := range entry.toolSets {
		tools = append(tools, set.Tools()...)
	}
	h := mcp.NewHandler(log, entry.info, tools)

	log.Info("route: ", "path", entry.path, "method", nethttp.MethodPost)
	return router.Handle(entry.path, h).Methods(nethttp.MethodPost)
}

// cleanPath is gorilla/mux v1.8.1's rule (mux.go:464-479), the path its
// redirect names: / for an empty path, / put before a path that lacks one,
// then path.Clean, keeping a trailing slash. unclean must agree with it.
func cleanPath(p string) string {
	if p == "" {
		return "/"
	}
	if p[0] != '/' {
		p = "/" + p
	}
	cleaned := path.Clean(p)
	if strings.HasSuffix(p, "/") && cleaned != "/" {
		cleaned += "/"
	}
	return cleaned
}

// connectorMatch reports whether the router hands a request to route: route
// matches it and the router picks route first. It is nil for a nil route.
func connectorMatch(router *mux.Router, route *mux.Route) func(*nethttp.Request) bool {
	if route == nil {
		return nil
	}
	return func(r *nethttp.Request) bool {
		var own, first mux.RouteMatch
		return route.Match(r, &own) && router.Match(r, &first) && first.Route == route
	}
}

// publicPathDispatch answers the exact public paths itself, before any app
// route can match: GET gets the framework handler, any other method the 405
// problem. Every other path goes to the router.
type publicPathDispatch struct {
	handlers map[string]nethttp.HandlerFunc
	router   *mux.Router
}

func (this publicPathDispatch) ServeHTTP(w nethttp.ResponseWriter, r *nethttp.Request) {
	handler, ok := this.handlers[r.URL.Path]
	switch {
	case !ok:
		this.router.ServeHTTP(w, r)
	case r.Method == nethttp.MethodGet:
		handler(w, r)
	default:
		methodNotAllowed(w, r)
	}
}

// mount returns the router, or, when signIn is registered, the dispatch that
// answers the public paths in front of it.
func mount(router *mux.Router, signIn auth.Service) nethttp.Handler {
	if signIn == nil {
		return router
	}

	body, err := json.Marshal(signIn.ResourceMetadata())
	if err != nil {
		panic("marshaling resource metadata: " + err.Error())
	}
	metadata := nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	})

	metadataPaths := map[string]bool{}
	for _, path := range signIn.MetadataPaths() {
		metadataPaths[path] = true
	}

	handlers := map[string]nethttp.HandlerFunc{}
	for _, path := range signIn.PublicPaths() {
		switch {
		case path == "/health":
			handlers[path] = health
		case metadataPaths[path]:
			handlers[path] = metadata
		default:
			panic("public path " + path + " has no framework handler")
		}
	}

	return publicPathDispatch{handlers: handlers, router: router}
}

func addImbeddedStructs(logger logger.Logger, singletonsByType map[reflect.Type]reflect.Value) {
	imbeddedStructs := []interface{}{
		&http.Controller{Logger: logger},
	}

	for _, imbeddedStruct := range imbeddedStructs {
		singletonsByType[reflect.TypeOf(imbeddedStruct).Elem()] = reflect.ValueOf(imbeddedStruct)
	}
}
