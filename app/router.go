package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"mime"
	nethttp "net/http"
	"net/url"
	"os"
	"path"
	"reflect"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/http/apierror"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/mcp"
	"github.com/aghchan/simplegoapp/pkg/pagectx"
	"github.com/aghchan/simplegoapp/pkg/webapp"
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

type webAppRoute struct {
	dist func() fs.FS
}

// WebApp serves the web export in the directory dist returns on every GET and
// HEAD no route answers, outside ReservedPaths, and turns web sessions on.
// NewApp calls dist once, after the config is loaded. It checks nothing;
// NewApp does.
func WebApp(dist func() fs.FS) interface{} {
	return webAppRoute{dist: dist}
}

const noDist = "app.WebApp needs a dist function that returns a file system"

// takeWebApp returns the app.WebApp entry, nil when there is none, and the
// other routes in order in a new slice.
func takeWebApp(routes []interface{}) (*webAppRoute, []interface{}) {
	var entry *webAppRoute
	var rest []interface{}
	for _, route := range routes {
		found, ok := route.(webAppRoute)
		if !ok {
			rest = append(rest, route)
			continue
		}
		if entry != nil {
			panic("app.WebApp is registered twice")
		}
		if found.dist == nil {
			panic(noDist)
		}
		entry = &found
	}
	return entry, rest
}

type appSignInRoute struct{}

// AppSignIn mounts the phone's sign-in routes and the session routes, and turns
// phone sessions on. It checks nothing; NewApp does.
func AppSignIn() interface{} { return appSignInRoute{} }

// takeAppSignIn reports whether there is an app.AppSignIn entry, and returns
// the other routes in order in a new slice.
func takeAppSignIn(routes []interface{}) (phone bool, rest []interface{}) {
	for _, route := range routes {
		if _, ok := route.(appSignInRoute); !ok {
			rest = append(rest, route)
			continue
		}
		if phone {
			panic("app.AppSignIn is registered twice")
		}
		phone = true
	}
	return phone, rest
}

// ReservedPaths returns, as regular expressions, the paths app.WebApp never
// answers in an app with these routes: the framework's own, then an app.MCP
// entry's. It works without an app.WebApp entry too, so a development proxy
// can read the same list; there a variable in the connector's path comes back
// quoted, as text.
func ReservedPaths(routes []interface{}) []string {
	connector, _ := takeMCP(routes)
	return reservedPaths(connector)
}

func reservedPaths(connector *mcpRoute) []string {
	paths := []string{`^/v[0-9]+(/|$)`, `^/auth/`, `^/\.well-known/`, `^/health(/|$)`}
	if connector != nil {
		paths = append(paths, "^"+regexp.QuoteMeta(connector.path)+"(/|$)")
	}
	return paths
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

// checkPage raises the mistakes one app.Page entry shows on its own, in a
// fixed order: the controller's kind, the path's form, the controller's
// methods, then its fields. It returns the entry with its prefix and methods
// filled in and the path regexp mux builds for its template, in which
// variable names vanish and patterns stay.
func checkPage(entry pageRoute) (*pageRoute, string) {
	template := entry.path
	v := reflect.ValueOf(entry.controller)
	if entry.controller == nil || v.Kind() != reflect.Ptr || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		panic(fmt.Sprintf("app.Page path %s: controller must be a non-nil pointer to a struct, got %T", template, entry.controller))
	}
	if !strings.HasPrefix(template, "/") {
		panic("app.Page path " + template + " must start with /")
	}
	sample, prefix, err := splitTemplate(template)
	if err != nil {
		panic("app.Page path " + template + " does not parse as a route: " + err.Error())
	}
	// splitTemplate accepts what mux refuses, such as {} or a pattern that
	// does not compile.
	expr, err := mux.NewRouter().NewRoute().Path(template).GetPathRegexp()
	if err != nil {
		panic("app.Page path " + template + " does not parse as a route: " + err.Error())
	}
	for _, c := range sample {
		if c >= 0x80 || !pagePathChar(byte(c)) {
			panic(fmt.Sprintf("app.Page path %s holds %q, which a page path's fixed text cannot hold", template, c))
		}
	}
	if unclean(sample) {
		panic("app.Page path " + template + " must be a clean path")
	}
	if prefix == "/" {
		panic("app.Page path " + template + " has a variable in its first segment")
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
		panic(fmt.Sprintf("app.Page path %s: %s has neither GET nor POST", template, controller.Type()))
	}
	for _, name := range []string{nethttp.MethodPut, nethttp.MethodDelete, Socket} {
		if controller.MethodByName(name).IsValid() {
			panic(fmt.Sprintf("app.Page path %s: %s has %s; a page has only GET and POST", template, controller.Type(), name))
		}
	}
	checkPageFields(controller.Type())

	return &pageRoute{path: template, controller: entry.controller, prefix: prefix, methods: methods}, expr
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

// notFound is the answer for a path no route serves.
func notFound(w nethttp.ResponseWriter, r *nethttp.Request) {
	apierror.Write(w, r, apierror.NotFound("no such route"))
}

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
	router.NotFoundHandler = nethttp.HandlerFunc(notFound)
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

// webCallbackPath is where WorkOS sends the browser back, on the origin of
// auth_resource.
const webCallbackPath = "/auth/web/callback"

// maxPageBody is the most a page request's body may hold.
const maxPageBody = 64 << 10

// strictSlashSuffix ends the path regexp of a route made with StrictSlash.
// No template writes it: fixed text is quoted and a variable's group closes
// with a parenthesis.
const strictSlashSuffix = "[/]?$"

// mountPages mounts the pages in slice order, then the web callback and the
// other sign-in routes of app.WebApp and, when phone is set, of app.AppSignIn,
// after every other route, so none of them takes a path an earlier route
// serves. Last, the web app becomes the router's not-found handler. It returns
// what Handler() needs to treat their requests apart: the routes as the logged
// path reads them; isPublic, which reports the requests the router hands a page
// or a sign-in route that needs no caller; and isWebApp, which reports the web
// app's own and is nil without its entry. With no page and no entry it only
// checks that web sign-in and an entry go together, adds nothing and returns nil
// three times.
//
// A page stops startup when an earlier route would serve its template text
// under one of its methods. That probe tests one path, so an earlier route
// whose pattern rejects the template text is not seen and serves the paths
// it matches in place of the page.
func mountPages(
	router *mux.Router,
	pages []*pageRoute,
	entry *webSignInRoute,
	connector *mcpRoute,
	web *webAppRoute,
	phone bool,
	signIn auth.Service,
	models []interface{},
	budget time.Duration,
	log logger.Logger,
	singletons map[reflect.Type]reflect.Value,
) (logged []loggedRoute, isPublic, isWebApp func(*nethttp.Request) bool) {
	switch {
	case entry != nil && signIn == nil:
		panic("app.WebSignIn requires auth.NewService in the service list")
	case entry != nil && !signIn.WebSignInOn():
		panic("app.WebSignIn requires auth_client_id: web sign-in is off")
	case web != nil && signIn == nil:
		panic("app.WebApp requires auth.NewService in the service list")
	case web != nil && !signIn.WebSignInOn():
		panic("app.WebApp requires auth_client_id: web sign-in is off")
	case phone && signIn == nil:
		panic("app.AppSignIn requires auth.NewService in the service list")
	case phone && !signIn.WebSignInOn():
		panic("app.AppSignIn requires auth_client_id: web sign-in is off")
	// A page's BeginWebSignIn needs the web callback, which app.AppSignIn does
	// not mount.
	case entry == nil && web == nil && (!phone || len(pages) > 0) && signIn != nil && signIn.WebSignInOn():
		panic("auth_client_id is set but the routes have no app.WebSignIn entry")
	case web != nil && !hasModel[auth.Session](models):
		panic("app.WebApp requires &auth.Session{} in the models")
	case phone && !hasModel[auth.Session](models):
		panic("app.AppSignIn requires &auth.Session{} in the models")
	case phone && !hasModel[auth.Handoff](models):
		panic("app.AppSignIn requires &auth.Handoff{} in the models")
	case web != nil && connector != nil && strings.Contains(connector.path, "{"):
		panic("app.WebApp needs a fixed app.MCP path: " + connector.path + " holds a variable")
	case phone && connector != nil && strings.Contains(connector.path, "{"):
		panic("app.AppSignIn needs a fixed app.MCP path: " + connector.path + " holds a variable")
	}
	if len(pages) == 0 && entry == nil && web == nil && !phone {
		return nil, nil, nil
	}

	// Left on, the flag would answer /invite/<code>/ with a 301 whose
	// Location copies the code. /health is made after every mount, so it
	// shows a flag a mount set and left without a route.
	strict := ""
	_ = router.Walk(func(route *mux.Route, _ *mux.Router, _ []*mux.Route) error {
		expr, err := route.GetPathRegexp()
		if err == nil && strict == "" && strings.HasSuffix(expr, strictSlashSuffix) {
			strict = expr
		}
		return nil
	})
	if strict != "" {
		panic("StrictSlash is refused in an app with a page or the callback: route " + strict)
	}

	public := []string{"/health"}
	if signIn != nil {
		public = append(public, signIn.PublicPaths()...)
	}

	mounted := map[*mux.Route]*regexp.Regexp{}
	for _, page := range pages {
		for _, taken := range public {
			if page.path == taken {
				panic("app.Page path " + page.path + " is a public path")
			}
		}
		re := pathRegexp(page.path)
		// The connector's path is reserved for every method, and its own
		// clash check ran before the pages existed.
		if connector != nil && re.MatchString(connector.path) {
			panic("app.Page path " + page.path + " matches the connector path " + connector.path)
		}
		// The escaped form lets a route made under UseEncodedPath see the
		// template's fixed text as written. A method mismatch is no clash: a
		// page may share its path with an API route of another method.
		for _, method := range page.methods {
			probe := &nethttp.Request{
				Method: method,
				URL:    &url.URL{Path: page.path, RawPath: probeRaw(page.path)},
			}
			var m mux.RouteMatch
			if router.Match(probe, &m) && m.MatchErr == nil {
				panic("app.Page path " + page.path + " is already served by an earlier route for " + method)
			}
		}

		controller := reflect.ValueOf(page.controller).Elem()
		injectFields(log, singletons, controller)
		for _, method := range page.methods {
			handle := controller.MethodByName(method).Interface().(func(http.ResponseWriter, *http.Request))
			mounted[router.Handle(page.path, pageHandler(method, handle)).Methods(method)] = re
			log.Info("route: ", "path", page.path, "method", method)
		}
		route := loggedRoute{template: page.path, re: re, prefix: page.prefix}
		if page.prefix != "" {
			route.masked = page.prefix + "…"
		}
		logged = append(logged, route)
	}

	// mountAuth adds one of the framework's own sign-in routes; public reports
	// whether it needs no caller.
	mountAuth := func(path, method string, h nethttp.Handler, public bool) {
		if public {
			h = marked(h)
		}
		route := router.Handle(path, h).Methods(method)
		log.Info("route: ", "path", path, "method", method)
		if public {
			re := pathRegexp(path)
			mounted[route] = re
			logged = append(logged, loggedRoute{template: path, re: re})
		}
	}

	var webRoutes auth.WebRoutes
	if web != nil {
		webRoutes = signIn.EnableWebSessions()
	}
	var appRoutes auth.AppRoutes
	if phone {
		appRoutes = signIn.EnableAppSignIn()
	}
	if entry != nil || web != nil {
		// An app with app.WebSignIn alone keeps the narrower check it had before
		// the session entries existed, so none that started then stops starting.
		if web != nil || phone {
			refuseAnswered(router, webCallbackPath)
		} else if answeredGET(router, webCallbackPath) {
			panic(webCallbackPath + alreadyAnswered)
		}
		var result auth.WebSignInResult
		if entry != nil {
			injectFields(log, singletons, reflect.ValueOf(entry.result).Elem())
			result = entry.result.(auth.WebSignInResult)
		}
		mountAuth(webCallbackPath, nethttp.MethodGet, signIn.WebCallback(result, budget), true)
	}

	type signInRoute struct {
		path, method string
		handler      nethttp.Handler
		public       bool
	}
	var routes []signInRoute
	if web != nil {
		routes = append(routes, signInRoute{"/auth/web/start", nethttp.MethodGet, webRoutes.Start, true})
	}
	if web != nil || phone {
		// Both entries return the same three handlers.
		session, signOut, signOutAll := webRoutes.Session, webRoutes.SignOut, webRoutes.SignOutAll
		if web == nil {
			session, signOut, signOutAll = appRoutes.Session, appRoutes.SignOut, appRoutes.SignOutAll
		}
		routes = append(routes,
			signInRoute{"/auth/session", nethttp.MethodGet, session, false},
			signInRoute{"/auth/signout", nethttp.MethodPost, signOut, false},
			signInRoute{"/auth/signout-all", nethttp.MethodPost, signOutAll, false},
		)
	}
	if phone {
		routes = append(routes,
			signInRoute{"/auth/app/start", nethttp.MethodGet, appRoutes.Start, true},
			signInRoute{"/auth/app/callback", nethttp.MethodGet, appRoutes.Callback, true},
			signInRoute{"/auth/app/token", nethttp.MethodPost, appRoutes.Token, true},
		)
	}
	for _, route := range routes {
		refuseAnswered(router, route.path)
		mountAuth(route.path, route.method, route.handler, route.public)
	}
	// Last, since the web app answers what no route on the router does.
	if web != nil {
		isWebApp = mountWebApp(router, connector, web, log)
	}

	// The matched route is compared by identity, so an earlier route that
	// wins the match is never public; the decoded path must match too, so an
	// encoded slash in a variable is not public either.
	isPublic = func(r *nethttp.Request) bool {
		if unclean(r.URL.Path) {
			return false
		}
		var m mux.RouteMatch
		if !router.Match(r, &m) || m.MatchErr != nil {
			return false
		}
		re, ok := mounted[m.Route]
		return ok && re.MatchString(r.URL.Path)
	}
	return logged, isPublic, isWebApp
}

// hasModel reports whether models holds a T or a *T.
func hasModel[T any](models []interface{}) bool {
	return slices.ContainsFunc(models, func(model interface{}) bool {
		switch model.(type) {
		case T, *T:
			return true
		}
		return false
	})
}

// answered reports whether a route on the router serves path under any method.
func answered(router *mux.Router, path string) bool {
	return routed(router, methodsOf(router), &nethttp.Request{URL: &url.URL{Path: path}})
}

// answeredGET reports whether one GET on path meets a route, of any method. It
// misses a route of another method when mux forgets the mismatch (routed).
func answeredGET(router *mux.Router, path string) bool {
	probe := &nethttp.Request{Method: nethttp.MethodGet, URL: &url.URL{Path: path}}
	var m mux.RouteMatch
	return (router.Match(probe, &m) && m.MatchErr == nil) || m.MatchErr == mux.ErrMethodMismatch
}

// methodsOf returns the standard methods and every other one that a route on
// the router names.
func methodsOf(router *mux.Router) []string {
	methods := []string{
		nethttp.MethodGet, nethttp.MethodHead, nethttp.MethodPost, nethttp.MethodPut, nethttp.MethodPatch,
		nethttp.MethodDelete, nethttp.MethodOptions, nethttp.MethodConnect, nethttp.MethodTrace,
	}
	_ = router.Walk(func(route *mux.Route, _ *mux.Router, _ []*mux.Route) error {
		named, _ := route.GetMethods()
		for _, method := range named {
			if !slices.Contains(methods, method) {
				methods = append(methods, method)
			}
		}
		return nil
	})
	return methods
}

// routed reports whether the router has a route for r under one of methods. It
// asks for each in turn: mux v1.8.1 reports a method mismatch as a plain miss
// once any one matcher of a later route passes, a subrouter's prefix included.
func routed(router *mux.Router, methods []string, r *nethttp.Request) bool {
	return slices.ContainsFunc(methods, func(method string) bool {
		probe := r.WithContext(r.Context())
		probe.Method = method
		var m mux.RouteMatch
		return router.Match(probe, &m) && m.MatchErr == nil
	})
}

const alreadyAnswered = " is already answered by a route on the router"

// refuseAnswered stops startup when a route already serves path, one of the
// framework's own under /auth/.
func refuseAnswered(router *mux.Router, path string) {
	if answered(router, path) {
		panic(path + alreadyAnswered)
	}
}

// mountWebApp loads the web app's export, makes it the router's not-found
// handler and returns the check that decides which requests are its own; every
// other miss keeps the 404 problem.
func mountWebApp(router *mux.Router, connector *mcpRoute, web *webAppRoute, log logger.Logger) func(*nethttp.Request) bool {
	if answered(router, "/signin") {
		panic("/signin is the web app's sign-in screen and is already answered by a route")
	}
	dist := web.dist()
	if dist == nil {
		panic(noDist)
	}
	export := webapp.New(dist, os.Getenv("ENV") == "PRODUCTION", log)

	var reserved []*regexp.Regexp
	for _, expr := range reservedPaths(connector) {
		reserved = append(reserved, regexp.MustCompile(expr))
	}
	// missed reports a GET or HEAD outside the reserved paths that no route
	// takes. Match returns true for a miss and for a method mismatch alike, and
	// a miss that still names a route is a subrouter's, whose own not-found
	// handler answers.
	missed := func(r *nethttp.Request) bool {
		if r.Method != nethttp.MethodGet && r.Method != nethttp.MethodHead {
			return false
		}
		for _, re := range reserved {
			if re.MatchString(r.URL.Path) {
				return false
			}
		}
		var m mux.RouteMatch
		router.Match(r, &m)
		return m.MatchErr == mux.ErrNotFound && m.Route == nil
	}
	methods := methodsOf(router)
	router.NotFoundHandler = nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		switch {
		case !missed(r):
			notFound(w, r)
		case routed(router, methods, r):
			methodNotAllowed(w, r)
		default:
			export.ServeHTTP(w, r)
		}
	})
	return func(r *nethttp.Request) bool { return missed(r) && !routed(router, methods, r) }
}

// pathRegexp is the regexp mux builds for a page template, which takePages
// has already parsed, or for the callback path.
func pathRegexp(template string) *regexp.Regexp {
	expr, err := mux.NewRouter().NewRoute().Path(template).GetPathRegexp()
	if err != nil {
		panic("app.Page path " + template + " does not parse as a route: " + err.Error())
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		panic("app.Page path " + template + " does not parse as a route: " + err.Error())
	}
	return re
}

// marked runs next with the page mark on the request's context, so no paid
// call runs on a request that needed no token.
func marked(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		next.ServeHTTP(w, r.WithContext(pagectx.Mark(r.Context())))
	})
}

// pageHandler serves one method of a page. Every request's body is capped at
// maxPageBody, GET included, so r.FormValue cannot buffer a large multipart
// body. A POST's form is parsed before h runs, into r.PostForm, which is
// never nil; each refusal's detail is fixed text, never built from the
// request.
func pageHandler(method string, h func(http.ResponseWriter, *http.Request)) nethttp.Handler {
	return marked(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if method == nethttp.MethodPost && r.ContentLength > maxPageBody {
			apierror.Write(w, r, apierror.TooLarge("request body too large"))
			return
		}
		r.Body = nethttp.MaxBytesReader(w, r.Body, maxPageBody)
		if method != nethttp.MethodPost {
			h(w, r)
			return
		}

		body, err := io.ReadAll(r.Body)
		var tooLarge *nethttp.MaxBytesError
		switch {
		case errors.As(err, &tooLarge):
			apierror.Write(w, r, apierror.TooLarge("request body too large"))
			return
		case err != nil:
			apierror.Write(w, r, apierror.Invalid("malformed form body"))
			return
		}
		r.PostForm = url.Values{}
		// A button with no fields posts nothing, whatever its Content-Type.
		if len(body) == 0 {
			h(w, r)
			return
		}
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/x-www-form-urlencoded" {
			apierror.Write(w, r, apierror.UnsupportedMedia("form body must be application/x-www-form-urlencoded"))
			return
		}
		form, err := url.ParseQuery(string(body))
		if err != nil {
			apierror.Write(w, r, apierror.Invalid("malformed form body"))
			return
		}
		r.PostForm = form
		h(w, r)
	}))
}

func addImbeddedStructs(logger logger.Logger, singletonsByType map[reflect.Type]reflect.Value) {
	imbeddedStructs := []interface{}{
		&http.Controller{Logger: logger},
	}

	for _, imbeddedStruct := range imbeddedStructs {
		singletonsByType[reflect.TypeOf(imbeddedStruct).Elem()] = reflect.ValueOf(imbeddedStruct)
	}
}
