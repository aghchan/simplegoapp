package app

import (
	"context"
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/mcp"
	"github.com/aghchan/simplegoapp/pkg/mcp/testdata/vetfix"
	"github.com/aghchan/simplegoapp/pkg/postgres"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type kvLine struct {
	level, msg string
	kv         map[string]any
}

// kvLogger records each line's level, message and key/value pairs.
type kvLogger struct {
	mu   sync.Mutex
	logs []kvLine
}

func (this *kvLogger) record(level, msg string, kvs []interface{}) {
	kv := map[string]any{}
	for i := 0; i+1 < len(kvs); i += 2 {
		kv[fmt.Sprint(kvs[i])] = kvs[i+1]
	}
	this.mu.Lock()
	defer this.mu.Unlock()
	this.logs = append(this.logs, kvLine{level: level, msg: msg, kv: kv})
}

func (this *kvLogger) Info(msg string, kvs ...interface{})  { this.record("info", msg, kvs) }
func (this *kvLogger) Warn(msg string, kvs ...interface{})  { this.record("warn", msg, kvs) }
func (this *kvLogger) Error(msg string, kvs ...interface{}) { this.record("error", msg, kvs) }
func (this *kvLogger) Fatal(msg string, kvs ...interface{}) { this.record("fatal", msg, kvs) }

func (this *kvLogger) lines() []kvLine {
	this.mu.Lock()
	defer this.mu.Unlock()
	return append([]kvLine(nil), this.logs...)
}

func (this *kvLogger) find(msg string) []kvLine {
	var out []kvLine
	for _, l := range this.lines() {
		if l.msg == msg {
			out = append(out, l)
		}
	}
	return out
}

// text is every level, message, key and %v value, one log line per text line.
func (this *kvLogger) text() string {
	var b strings.Builder
	for _, l := range this.lines() {
		fmt.Fprintf(&b, "%s %s", l.level, l.msg)
		for k, v := range l.kv {
			fmt.Fprintf(&b, " %s=%v", k, v)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// buildConnectorApp is buildAppWithServices with resource a16Resource and a
// kvLogger.
func buildConnectorApp(t *testing.T, iss *authtest.Issuer, routes []interface{}, services ...interface{}) (nethttp.Handler, *kvLogger) {
	t.Helper()
	t.Setenv("ENV", "")
	t.Chdir(t.TempDir())

	yml := fmt.Sprintf("auth:\n  provider: workos\n  issuer: %q\n  resource: %q\n", iss.URL(), a16Resource)
	if err := os.WriteFile("local.yml", []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}

	log := &kvLogger{}
	orig := newLogger
	newLogger = func() logger.Logger { return log }
	t.Cleanup(func() { newLogger = orig })

	all := append([]interface{}{func() postgres.Service { return fakePostgres{} }}, services...)

	return NewApp("localhost", 8080, routes, all, nil, &signInConfig{}).Handler(), log
}

// mcpPost sends body with the two MCP headers; an empty token sends none.
func mcpPost(h nethttp.Handler, target, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(nethttp.MethodPost, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func callBody(tool, args string) string {
	return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + tool + `","arguments":` + args + `}}`
}

var whoamiCall = callBody("whoami", "{}")

type toolResult struct {
	IsError    bool
	Text       string
	Structured json.RawMessage
}

func decodeToolResult(t *testing.T, w *httptest.ResponseRecorder) toolResult {
	t.Helper()
	var env struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			StructuredContent json.RawMessage `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("body is not JSON-RPC: %v: %s", err, w.Body.String())
	}
	r := toolResult{IsError: env.Result.IsError, Structured: env.Result.StructuredContent}
	if len(env.Result.Content) > 0 {
		r.Text = env.Result.Content[0].Text
	}
	return r
}

func panicOf(f func()) (got any) {
	defer func() { got = recover() }()
	f()
	return nil
}

func pick[T any](fixed bool, bad, good T) T {
	if fixed {
		return good
	}
	return bad
}

var (
	testInfo = mcp.Info{Name: "test-connector", Version: "1.0.0"}
	// toolHits counts whoami runs; tool sets cannot hold a counter because
	// injectFields fills every field.
	toolHits atomic.Int32
)

type whoamiIn struct{}

type whoamiOut struct {
	Subject string `json:"subject"`
}

func whoamiTool() mcp.Tool {
	return mcp.NewTool(mcp.Spec{Name: "whoami", Title: "Who am I", Description: "Returns the caller's subject", ReadOnly: true},
		func(ctx context.Context, in whoamiIn) (whoamiOut, error) {
			toolHits.Add(1)
			id, _ := auth.FromContext(ctx)
			return whoamiOut{Subject: id.Subject}, nil
		})
}

type whoamiTools struct{ Log logger.Logger }

func (this *whoamiTools) Tools() []mcp.Tool { return []mcp.Tool{whoamiTool()} }

type valueTools struct{}

func (this valueTools) Tools() []mcp.Tool { return []mcp.Tool{whoamiTool()} }

type hiddenTools struct{ svc alpha }

func (this *hiddenTools) Tools() []mcp.Tool {
	_ = this.svc
	return []mcp.Tool{whoamiTool()}
}

type exportedTools struct{ Svc alpha }

func (this *exportedTools) Tools() []mcp.Tool { return []mcp.Tool{whoamiTool()} }

// caseTools is what caseToolSet declares; each M14 row sets it.
var caseTools []mcp.Tool

type caseToolSet struct{}

func (this *caseToolSet) Tools() []mcp.Tool { return caseTools }

type caseIn struct {
	Text string `json:"text"`
}

type caseOut struct {
	Text string `json:"text"`
}

func caseSpec(mut func(*mcp.Spec)) mcp.Spec {
	s := mcp.Spec{Name: "echo", Title: "Echo", Description: "Echoes"}
	if mut != nil {
		mut(&s)
	}
	return s
}

func caseTool(spec mcp.Spec) mcp.Tool {
	return mcp.NewTool(spec, func(ctx context.Context, in caseIn) (caseOut, error) { return caseOut(in), nil })
}

func caseToolsN(n int) []mcp.Tool {
	var tools []mcp.Tool
	for i := 0; i < n; i++ {
		tools = append(tools, caseTool(caseSpec(func(s *mcp.Spec) { s.Name = fmt.Sprintf("t%d", i) })))
	}
	return tools
}

func TestTakeMCP(t *testing.T) {
	ctrl := &getHitController{}
	plain := []interface{}{"/a", ctrl}
	entry, rest := takeMCP(plain)
	if entry != nil || !reflect.DeepEqual(rest, plain) {
		t.Fatalf("no entry: entry = %v, rest = %v", entry, rest)
	}

	sc := &specCtrl{}
	tools := &whoamiTools{}
	routes := []interface{}{"/a", ctrl, MCP("/mcp", testInfo, tools), Spec(sc, func(*Router) {})}
	entry, rest = takeMCP(routes)
	if entry == nil || entry.path != "/mcp" || entry.info != testInfo || len(entry.toolSets) != 1 || entry.toolSets[0] != tools {
		t.Fatalf("entry = %+v", entry)
	}
	if len(rest) != 3 || rest[0] != "/a" || rest[1] != ctrl {
		t.Fatalf("rest = %v", rest)
	}
	if spec, ok := rest[2].(specRoute); !ok || spec.controller != sc {
		t.Fatalf("rest[2] = %#v", rest[2])
	}
	if _, ok := routes[2].(mcpRoute); !ok || len(routes) != 4 {
		t.Fatalf("takeMCP changed its argument: %v", routes)
	}
}

func TestM14RegistrationPanics(t *testing.T) {
	exported := &exportedTools{}
	whoami := func(path string) []interface{} {
		return []interface{}{MCP(path, testInfo, &whoamiTools{})}
	}
	clash := func(mount func(path string) interface{}) func(fixed bool) []interface{} {
		return func(fixed bool) []interface{} {
			return append([]interface{}{mount(pick(fixed, "/mcp", "/other"))}, whoami("/mcp")...)
		}
	}
	echoWith := func(mut func(*mcp.Spec)) func(fixed bool) []mcp.Tool {
		return func(fixed bool) []mcp.Tool {
			if fixed {
				return []mcp.Tool{caseTool(caseSpec(nil))}
			}
			return []mcp.Tool{caseTool(caseSpec(mut))}
		}
	}

	type row struct {
		name     string
		want     string
		routes   func(fixed bool) []interface{}
		services func(fixed bool) []interface{}
		tools    func(fixed bool) []mcp.Tool
		check    func(t *testing.T)
	}
	rows := []row{
		{name: "no sign-in", want: "app.MCP requires auth.NewService in the service list",
			routes: func(bool) []interface{} { return whoami("/mcp") },
			services: func(fixed bool) []interface{} {
				return pick(fixed, nil, []interface{}{auth.NewService})
			}},
		{name: "second entry", want: "app.MCP registered twice",
			routes: func(fixed bool) []interface{} {
				return pick(fixed, append(whoami("/mcp"), whoami("/mcp2")...), whoami("/mcp"))
			}},
		{name: "no slash", want: "app.MCP path mcp must start with /",
			routes: func(fixed bool) []interface{} { return whoami(pick(fixed, "mcp", "/mcp")) }},
	}
	for _, p := range []string{"/health", wellKnown, wellKnown + "/v1/mcp"} {
		rows = append(rows, row{name: "public path " + p, want: "app.MCP path " + p + " is a public path",
			routes: func(fixed bool) []interface{} { return whoami(pick(fixed, p, "/mcp")) }})
	}
	clashMessage := "app.MCP path /mcp is already answered by a route on the router"
	rows = append(rows,
		row{name: "clash spec", want: clashMessage,
			routes: clash(func(path string) interface{} {
				return specMount(func(r *Router) { r.HandleFunc(path, hit).Methods("POST") })
			})},
		row{name: "clash GET pair", want: clashMessage,
			routes: func(fixed bool) []interface{} {
				return append([]interface{}{pick(fixed, "/mcp", "/other"), &getHitController{}}, whoami("/mcp")...)
			}},
		row{name: "clash nil 405 handler", want: clashMessage,
			routes: clash(func(path string) interface{} {
				return specMount(func(r *Router) {
					r.MethodNotAllowedHandler = nil
					r.HandleFunc(path, hit).Methods("GET")
				})
			})},
		row{name: "no tool set", want: "app.MCP has no tool set",
			routes: func(fixed bool) []interface{} {
				return []interface{}{MCP("/mcp", testInfo, pick[[]mcp.ToolSet](fixed, nil, []mcp.ToolSet{&whoamiTools{}})...)}
			}},
		row{name: "empty Name", want: "app.MCP Info.Name is empty",
			routes: func(fixed bool) []interface{} {
				return []interface{}{MCP("/mcp", pick(fixed, mcp.Info{Version: "1.0.0"}, testInfo), &whoamiTools{})}
			}},
		row{name: "empty Version", want: "app.MCP Info.Version is empty",
			routes: func(fixed bool) []interface{} {
				return []interface{}{MCP("/mcp", pick(fixed, mcp.Info{Name: "test-connector"}, testInfo), &whoamiTools{})}
			}},
		row{name: "struct value", want: "app.MCP tool set app.valueTools is not a pointer to a struct",
			routes: func(fixed bool) []interface{} {
				return []interface{}{MCP("/mcp", testInfo, pick[mcp.ToolSet](fixed, valueTools{}, &valueTools{}))}
			}},
		row{name: "typed nil", want: "app.MCP tool set *app.whoamiTools is not a pointer to a struct",
			routes: func(fixed bool) []interface{} {
				return []interface{}{MCP("/mcp", testInfo, pick[mcp.ToolSet](fixed, (*whoamiTools)(nil), &whoamiTools{}))}
			}},
		row{name: "unexported field", want: "field svc of app.hiddenTools is unexported; injected fields must be exported",
			routes: func(fixed bool) []interface{} {
				return []interface{}{MCP("/mcp", testInfo, pick[mcp.ToolSet](fixed, &hiddenTools{}, exported))}
			},
			services: func(bool) []interface{} {
				return []interface{}{auth.NewService, func() alpha { return &alphaImpl{} }}
			},
			check: func(t *testing.T) {
				if exported.Svc == nil {
					t.Fatal("exportedTools.Svc was not injected")
				}
			}},
		row{name: "bad name", want: "app.MCP tool name Bad-Name does not match ^[a-z][a-z0-9_]{0,63}$",
			tools: func(fixed bool) []mcp.Tool {
				return []mcp.Tool{caseTool(caseSpec(func(s *mcp.Spec) { s.Name = pick(fixed, "Bad-Name", "bad_name") }))}
			}},
		row{name: "used twice", want: "app.MCP tool name echo is used twice",
			routes: func(fixed bool) []interface{} {
				sets := []mcp.ToolSet{&caseToolSet{}, &caseToolSet{}}
				return []interface{}{MCP("/mcp", testInfo, pick(fixed, sets, sets[:1])...)}
			},
			tools: func(bool) []mcp.Tool { return []mcp.Tool{caseTool(caseSpec(nil))} }},
		row{name: "empty Title", want: "app.MCP tool echo has an empty Title",
			tools: echoWith(func(s *mcp.Spec) { s.Title = "" })},
		row{name: "empty Description", want: "app.MCP tool echo has an empty Description",
			tools: echoWith(func(s *mcp.Spec) { s.Description = "" })},
		row{name: "ReadOnly and Destructive", want: "app.MCP tool echo is ReadOnly and Destructive",
			tools: echoWith(func(s *mcp.Spec) { s.ReadOnly, s.Destructive = true, true })},
		row{name: "ReadOnly and Idempotent", want: "app.MCP tool echo is ReadOnly and Idempotent",
			tools: echoWith(func(s *mcp.Spec) { s.ReadOnly, s.Idempotent = true, true })},
		row{name: "nil handler", want: "app.MCP tool echo has a nil handler",
			tools: func(fixed bool) []mcp.Tool {
				return []mcp.Tool{pick(fixed, mcp.NewTool[caseIn, caseOut](caseSpec(nil), nil), caseTool(caseSpec(nil)))}
			}},
		row{name: "65 tools", want: "app.MCP has 65 tools; at most 64 are allowed",
			tools: func(fixed bool) []mcp.Tool { return caseToolsN(pick(fixed, 65, 64)) }},
		row{name: "In string", want: "app.MCP tool echo In is not a struct",
			tools: func(fixed bool) []mcp.Tool {
				bad := mcp.NewTool(caseSpec(nil), func(ctx context.Context, in string) (caseOut, error) { return caseOut{}, nil })
				return []mcp.Tool{pick(fixed, bad, caseTool(caseSpec(nil)))}
			}},
		row{name: "Out string", want: "app.MCP tool echo Out is not a struct",
			tools: func(fixed bool) []mcp.Tool {
				bad := mcp.NewTool(caseSpec(nil), func(ctx context.Context, in caseIn) (string, error) { return "", nil })
				return []mcp.Tool{pick(fixed, bad, caseTool(caseSpec(nil)))}
			}},
	)

	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			for _, fixed := range []bool{false, true} {
				routes := []interface{}{MCP("/mcp", testInfo, &caseToolSet{})}
				if r.routes != nil {
					routes = r.routes(fixed)
				}
				services := []interface{}{auth.NewService}
				if r.services != nil {
					services = r.services(fixed)
				}
				if r.tools != nil {
					caseTools = r.tools(fixed)
				}

				got := panicOf(func() { buildConnectorApp(t, authtest.NewIssuer(t), routes, services...) })
				if !fixed && got != r.want {
					t.Fatalf("panic = %#v, want %q", got, r.want)
				}
				if fixed && got != nil {
					t.Fatalf("the fixed app did not start: %v", got)
				}
			}
			if r.check != nil {
				r.check(t)
			}
		})
	}
}

func TestM14ClashCheckLimit(t *testing.T) {
	appHits.Store(0)
	toolHits.Store(0)
	iss := authtest.NewIssuer(t)
	h, _ := buildConnectorApp(t, iss, []interface{}{
		specMount(func(r *Router) { r.HandleFunc("/mcp", hit).Methods("POST").Host("a.example") }),
		MCP("/mcp", testInfo, &whoamiTools{}),
	}, auth.NewService)
	token := validToken(iss, a16Resource, nil)

	expectStatus(t, mcpPost(h, "http://a.example/mcp", whoamiCall, token), 200, "POST /mcp on a.example")
	if a, c := appHits.Load(), toolHits.Load(); a != 1 || c != 0 {
		t.Fatalf("a.example: app route ran %d times, connector %d; want 1 and 0", a, c)
	}

	w := mcpPost(h, "/mcp", whoamiCall, token)
	expectStatus(t, w, 200, "POST /mcp")
	if a, c := appHits.Load(), toolHits.Load(); a != 1 || c != 1 {
		t.Fatalf("other host: app route ran %d times, connector %d; want 1 and 1", a, c)
	}
	if r := decodeToolResult(t, w); r.IsError || string(r.Structured) != `{"subject":"user-1"}` {
		t.Fatalf("whoami = %+v", r)
	}
}

type bearerTransport struct{ token string }

func (this bearerTransport) RoundTrip(r *nethttp.Request) (*nethttp.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+this.token)
	return nethttp.DefaultTransport.RoundTrip(r)
}

func TestM15ConnectorEndToEnd(t *testing.T) {
	iss := authtest.NewIssuer(t)
	tools := &whoamiTools{}
	h, _ := buildConnectorApp(t, iss, []interface{}{
		"/pair", &pairController{},
		MCP("/mcp", testInfo, tools),
	}, auth.NewService)

	w := mcpPost(h, "/mcp", whoamiCall, "")
	expectStatus(t, w, 401, "no token")
	var problem struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &problem); err != nil || problem.Code != "unauthorized" || problem.Detail != "authentication required" {
		t.Fatalf("no token: body = %s (%v)", w.Body.String(), err)
	}
	wantHeader := `Bearer resource_metadata="https://a.example/.well-known/oauth-protected-resource/v1/mcp"`
	if got := w.Header().Get("WWW-Authenticate"); got != wantHeader {
		t.Fatalf("WWW-Authenticate = %q, want %q", got, wantHeader)
	}

	w = do(h, "OPTIONS", "/mcp", map[string]string{
		"Origin":                        "https://client.example",
		"Access-Control-Request-Method": "POST",
	})
	expectStatus(t, w, 204, "preflight without a token")

	if tools.Log == nil {
		t.Fatal("whoamiTools.Log was not injected")
	}

	srv := httptest.NewServer(h)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	client := sdk.NewClient(&sdk.Implementation{Name: "m15", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &sdk.StreamableClientTransport{
		Endpoint:   srv.URL + "/mcp",
		HTTPClient: &nethttp.Client{Transport: bearerTransport{token: validToken(iss, a16Resource, nil)}},
	}, nil)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer func() { _ = session.Close() }()

	list, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(list.Tools) != 1 || list.Tools[0].Name != "whoami" {
		t.Fatalf("tools = %+v", list.Tools)
	}

	res, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "whoami", Arguments: map[string]any{}})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError || !reflect.DeepEqual(res.StructuredContent, map[string]any{"subject": "user-1"}) {
		t.Fatalf("CallTool = isError %v, structured %#v", res.IsError, res.StructuredContent)
	}
}

type pairXController struct{}

func (this pairXController) GET(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	w.Header().Set("X-Route", "pair")
	w.WriteHeader(nethttp.StatusOK)
}

func xOtherSpec() interface{} {
	return specMount(func(r *Router) {
		r.HandleFunc("/x/other", func(w nethttp.ResponseWriter, r *nethttp.Request) {
			w.Header().Set("X-Route", "spec")
			w.WriteHeader(nethttp.StatusOK)
		}).Methods("GET")
	})
}

func TestM15RoutesPassedOnInOrder(t *testing.T) {
	rows := []struct {
		name   string
		routes func() []interface{}
		want   string
	}{
		{"pair first", func() []interface{} {
			return []interface{}{"/x/{slug}", &pairXController{}, MCP("/mcp", testInfo, &whoamiTools{}), xOtherSpec()}
		}, "pair"},
		{"spec first", func() []interface{} {
			return []interface{}{xOtherSpec(), MCP("/mcp", testInfo, &whoamiTools{}), "/x/{slug}", &pairXController{}}
		}, "spec"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			toolHits.Store(0)
			iss := authtest.NewIssuer(t)
			h, _ := buildConnectorApp(t, iss, row.routes(), auth.NewService)
			token := validToken(iss, a16Resource, nil)

			w := do(h, "GET", "/x/other", bearer(token))
			expectStatus(t, w, 200, "GET /x/other")
			if got := w.Header().Get("X-Route"); got != row.want {
				t.Errorf("X-Route = %q, want %q", got, row.want)
			}

			w = mcpPost(h, "/mcp", whoamiCall, token)
			expectStatus(t, w, 200, "whoami")
			if n := toolHits.Load(); n != 1 || w.Header().Get("X-Route") != "" {
				t.Errorf("connector ran %d times, X-Route %q; want 1 and none", n, w.Header().Get("X-Route"))
			}
		})
	}
}

func TestM7WrongMethod(t *testing.T) {
	iss := authtest.NewIssuer(t)
	h, _ := buildConnectorApp(t, iss, []interface{}{MCP("/mcp", testInfo, &whoamiTools{})}, auth.NewService)
	token := bearer(validToken(iss, a16Resource, nil))

	for _, method := range []string{"GET", "DELETE"} {
		want405(t, do(h, method, "/mcp", token), method+" /mcp")
	}
}

func TestA18ConnectorOnlyApp(t *testing.T) {
	toolHits.Store(0)
	iss := authtest.NewIssuer(t)
	h, log := buildConnectorApp(t, iss, []interface{}{MCP("/{x}", testInfo, &whoamiTools{})}, auth.NewService)
	want := metadataDocument(iss, a16Resource)

	w := do(h, "GET", "/health", nil)
	expectStatus(t, w, 200, "GET /health")
	if w.Body.Len() != 0 {
		t.Errorf("GET /health: body = %q, want empty", w.Body.String())
	}
	for _, p := range []string{wellKnown, wellKnown + "/v1/mcp"} {
		w := do(h, "GET", p, nil)
		expectStatus(t, w, 200, "GET "+p)
		if ct := w.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("GET %s: Content-Type = %q", p, ct)
		}
		if w.Body.String() != want {
			t.Errorf("GET %s: body = %q", p, w.Body.String())
		}
	}
	for _, p := range []string{"/health", wellKnown, wellKnown + "/v1/mcp"} {
		want405(t, mcpPost(h, p, whoamiCall, ""), "POST "+p)
	}
	want405(t, do(h, "HEAD", "/health", nil), "HEAD /health")
	want405(t, do(h, "OPTIONS", "/health", nil), "OPTIONS /health")

	if n := toolHits.Load(); n != 0 {
		t.Fatalf("the connector ran %d times on public paths", n)
	}
	if lines := log.find("mcp: request with no signed-in caller"); len(lines) != 0 {
		t.Fatalf("the connector saw a request with no caller: %v", lines)
	}

	w = mcpPost(h, "/abc", whoamiCall, validToken(iss, a16Resource, nil))
	expectStatus(t, w, 200, "POST /abc")
	if n := toolHits.Load(); n != 1 {
		t.Fatalf("POST /abc: the connector ran %d times, want 1", n)
	}
}

var errNotFound = errors.New("not found")

// driverError has the shape of a Postgres driver error, which quotes the
// argument it refused.
type driverError struct{ Message string }

func (this driverError) Error() string {
	return `ERROR: invalid input syntax for type uuid: "` + this.Message + `"`
}

type markerIn struct {
	Marker string `json:"marker"`
	Index  int    `json:"index"`
}

type markerOut struct {
	Result string `json:"result"`
}

type markerTools struct{}

func (this *markerTools) Tools() []mcp.Tool {
	tool := func(name string, fn func(in markerIn) (markerOut, error)) mcp.Tool {
		return mcp.NewTool(mcp.Spec{Name: name, Title: name, Description: "Carries L2's markers", ReadOnly: true},
			func(ctx context.Context, in markerIn) (markerOut, error) { return fn(in) })
	}
	return []mcp.Tool{
		tool("marker_ok", func(in markerIn) (markerOut, error) { return markerOut{Result: "L2RESULTMARK"}, nil }),
		tool("marker_fail", func(in markerIn) (markerOut, error) { return markerOut{}, errors.New("failed " + in.Marker) }),
		tool("marker_panic", func(in markerIn) (markerOut, error) { panic("panic " + in.Marker) }),
		tool("marker_index", func(in markerIn) (markerOut, error) {
			_ = []int{1, 2, 3}[in.Index]
			return markerOut{}, nil
		}),
		tool("marker_lookup", func(in markerIn) (markerOut, error) {
			return markerOut{}, fmt.Errorf("lookup %s: %w", in.Marker, errNotFound)
		}),
		tool("marker_driver", func(in markerIn) (markerOut, error) { return markerOut{}, driverError{Message: in.Marker} }),
	}
}

func TestL2NoMarkerInLogsOrBodies(t *testing.T) {
	iss := authtest.NewIssuer(t)
	app, log := buildConnectorApp(t, iss, []interface{}{MCP("/mcp", testInfo, &markerTools{})}, auth.NewService)
	// A fixed request id: a random one could spell f1206.
	h := nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		r.Header.Set("X-Request-Id", "l2-request")
		app.ServeHTTP(w, r)
	})
	token := validToken(iss, a16Resource, nil)
	args := `{"marker":"L2ARGMARK","index":1}`
	markers := []string{"L2ARGMARK", "L2RESULTMARK", "987654", "f1206", "0xf1206"}

	calls := []struct {
		tool, args, outcome, text string
	}{
		{"marker_ok", args, "ok", ""},
		{"marker_ok", `{"marker":"L2ARGMARK","index":1,"extra":"L2ARGMARK"}`, "invalid arguments", ""},
		{"marker_fail", args, "error", "internal error"},
		{"marker_panic", args, "panic", "internal error"},
		{"marker_index", `{"marker":"L2ARGMARK","index":987654}`, "panic", "internal error"},
		{"marker_lookup", args, "error", "internal error"},
		{"marker_driver", args, "error", "internal error"},
	}
	for i, c := range calls {
		w := mcpPost(h, "/mcp", callBody(c.tool, c.args), token)
		expectStatus(t, w, 200, c.tool)
		r := decodeToolResult(t, w)
		if i == 0 {
			if r.IsError || !strings.Contains(w.Body.String(), "L2RESULTMARK") {
				t.Fatalf("marker_ok did not return its result: %s", w.Body.String())
			}
			continue
		}
		if !r.IsError {
			t.Errorf("%s %s: not an error result: %s", c.tool, c.args, w.Body.String())
		}
		if c.text != "" && r.Text != c.text {
			t.Errorf("%s: text = %q, want %q", c.tool, r.Text, c.text)
		}
		if c.outcome == "invalid arguments" && !strings.Contains(r.Text, "extra") {
			t.Errorf("schema failure does not name the key: %q", r.Text)
		}
		for _, m := range markers {
			if strings.Contains(w.Body.String(), m) {
				t.Errorf("%s: body holds %q: %s", c.tool, m, w.Body.String())
			}
		}
	}

	var lines []kvLine
	for _, l := range log.lines() {
		if l.msg == "tool call" || l.msg == "tool panic" {
			lines = append(lines, l)
		}
	}
	if len(lines) != len(calls) {
		t.Fatalf("tool call and tool panic lines = %d, want %d:\n%s", len(lines), len(calls), log.text())
	}
	for i, c := range calls {
		msg := "tool call"
		if c.outcome == "panic" {
			msg = "tool panic"
		}
		if lines[i].msg != msg {
			t.Errorf("line %d message = %q, want %q", i, lines[i].msg, msg)
		}
		if lines[i].kv["tool"] != c.tool || lines[i].kv["outcome"] != c.outcome || lines[i].kv["request_id"] != "l2-request" {
			t.Errorf("line %d = %v, want tool %s, outcome %s", i, lines[i].kv, c.tool, c.outcome)
		}
	}
	if got := lines[5].kv["error_types"]; got != "*fmt.wrapError, *errors.errorString" {
		t.Errorf("marker_lookup error_types = %v", got)
	}
	if got := lines[6].kv["error_types"]; got != "app.driverError" {
		t.Errorf("marker_driver error_types = %v", got)
	}

	text := log.text()
	for _, m := range markers {
		if strings.Contains(text, m) {
			t.Errorf("log holds %q:\n%s", m, text)
		}
	}
}

type selfError struct{}

func (this *selfError) Error() string { return "self" }
func (this *selfError) Unwrap() error { return this }

type errorTypeWithAVeryLongAsciiNameForTheFiveHundredTwelveByteCutCheckWXYZ struct{ next error }

func (this *errorTypeWithAVeryLongAsciiNameForTheFiveHundredTwelveByteCutCheckWXYZ) Error() string {
	return "long"
}

func (this *errorTypeWithAVeryLongAsciiNameForTheFiveHundredTwelveByteCutCheckWXYZ) Unwrap() error {
	return this.next
}

func deepPanic(n int) {
	if n == 0 {
		panic("deep")
	}
	deepPanic(n - 1)
	deepKeep++
}

var deepKeep int

type boundsTools struct{}

func (this *boundsTools) Tools() []mcp.Tool {
	tool := func(name string, fn func() error) mcp.Tool {
		return mcp.NewTool(mcp.Spec{Name: name, Title: name, Description: "Returns an error with an awkward shape", ReadOnly: true},
			func(ctx context.Context, in whoamiIn) (whoamiOut, error) { return whoamiOut{}, fn() })
	}
	return []mcp.Tool{
		tool("deep_chain", func() error {
			var err error = io.EOF
			for i := 0; i < 1000; i++ {
				err = fmt.Errorf("w: %w", err)
			}
			return err
		}),
		tool("self_wrap", func() error { return &selfError{} }),
		tool("joined", func() error { return errors.Join(io.EOF, io.ErrUnexpectedEOF) }),
		tool("long_names", func() error {
			var err error
			for i := 0; i < 8; i++ {
				err = &errorTypeWithAVeryLongAsciiNameForTheFiveHundredTwelveByteCutCheckWXYZ{next: err}
			}
			return err
		}),
		tool("deep_panic", func() error {
			deepPanic(40)
			return nil
		}),
	}
}

func TestL2ErrorTypesBounds(t *testing.T) {
	iss := authtest.NewIssuer(t)
	h, log := buildConnectorApp(t, iss, []interface{}{MCP("/mcp", testInfo, &boundsTools{})}, auth.NewService)
	token := validToken(iss, a16Resource, nil)

	call := func(tool, outcome string) kvLine {
		t.Helper()
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- mcpPost(h, "/mcp", callBody(tool, "{}"), token) }()
		select {
		case w := <-done:
			expectStatus(t, w, 200, tool)
			if r := decodeToolResult(t, w); !r.IsError || r.Text != "internal error" {
				t.Fatalf("%s: result = %+v", tool, r)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: the call did not return", tool)
		}
		msg := "tool call"
		if outcome == "panic" {
			msg = "tool panic"
		}
		for _, l := range log.find(msg) {
			if l.kv["tool"] == tool {
				if l.kv["outcome"] != outcome {
					t.Fatalf("%s: outcome = %v, want %s", tool, l.kv["outcome"], outcome)
				}
				return l
			}
		}
		t.Fatalf("%s: no %s line:\n%s", tool, msg, log.text())
		return kvLine{}
	}

	if got, want := call("deep_chain", "error").kv["error_types"], strings.Repeat("*fmt.wrapError, ", 8)+"..."; got != want {
		t.Errorf("deep_chain error_types = %v, want %q", got, want)
	}
	if got, want := call("self_wrap", "error").kv["error_types"], strings.Repeat("*app.selfError, ", 8)+"..."; got != want {
		t.Errorf("self_wrap error_types = %v, want %q", got, want)
	}
	if got := call("joined", "error").kv["error_types"]; got != "*errors.joinError" {
		t.Errorf("joined error_types = %v", got)
	}
	long, _ := call("long_names", "error").kv["error_types"].(string)
	if len(long) != 512 || !strings.HasSuffix(long, "...") || !strings.HasPrefix(long, "*app.errorTypeWithAVeryLong") {
		t.Errorf("long_names error_types (%d bytes) = %q", len(long), long)
	}
	stack, _ := call("deep_panic", "panic").kv["stack"].(string)
	if n := len(strings.Split(stack, "\n")); n != 32 || !strings.Contains(stack, "deepPanic") {
		t.Errorf("deep_panic stack has %d lines:\n%s", n, stack)
	}
}

// quotedDate decodes itself and fails with an error that quotes its input.
type quotedDate string

func (this *quotedDate) UnmarshalJSON(b []byte) error {
	return errors.New("bad date " + string(b))
}

type decodeIn struct {
	Marker string `json:"marker"`
	Count  int    `json:"count"`
}

type dateIn struct {
	Date quotedDate `json:"date"`
}

type decodeTools struct{}

func (this *decodeTools) Tools() []mcp.Tool {
	return []mcp.Tool{
		mcp.NewTool(mcp.Spec{Name: "dec_int", Title: "dec_int", Description: "Decodes into an int", ReadOnly: true},
			func(ctx context.Context, in decodeIn) (markerOut, error) {
				return markerOut{Result: "L2RESULTMARK"}, nil
			}),
		mcp.NewTool(mcp.Spec{Name: "dec_date", Title: "dec_date", Description: "Decodes itself", ReadOnly: true},
			func(ctx context.Context, in dateIn) (markerOut, error) { return markerOut{Result: "L2RESULTMARK"}, nil }),
	}
}

// TestL2RequestIDAndDecodeMarkers is L2 at revision 30: every call runs once
// with each of L1's two X-Request-Id markers, and no marker, in any form,
// reaches a log line, a response header or a body, except where the case
// allows it.
func TestL2RequestIDAndDecodeMarkers(t *testing.T) {
	const (
		argMark    = "L2ARGMARK"
		resultMark = "L2RESULTMARK"
		intMark    = 987654321
	)
	// L1's two markers, as TestL1RequestIDMarkers builds them.
	requestIDs := []string{strings.Repeat("LONGMARKER", 7)[:65], "SHORT:MARKER"}
	idRe := regexp.MustCompile(`^[0-9a-f]{16}$`)
	bigDigits := strconv.Itoa(intMark) + strings.Repeat("0", 2000-len(strconv.Itoa(intMark)))
	intDec, intHex := strconv.Itoa(intMark), strconv.FormatInt(intMark, 16)
	// idMark is five hex digits, which a random 16-hex request id can hold, so
	// it is not searched for in request ids: the X-Request-Id response header
	// and request_id log fields.
	const idMark = "1e400"
	markers := append([]string{argMark, resultMark, intDec, intHex, "987654321.0", idMark, bigDigits}, requestIDs...)

	iss := authtest.NewIssuer(t)
	h, log := buildConnectorApp(t, iss,
		[]interface{}{MCP("/mcp", testInfo, &markerTools{}, &decodeTools{}, &boundsTools{})}, auth.NewService)
	token := validToken(iss, a16Resource, nil)

	args := fmt.Sprintf(`{"marker":%q,"index":%d}`, argMark, intMark)
	const countPrefix = `{"marker":"` + argMark + `","count":`
	cases := []struct {
		name, tool, args string
		outcome          string // "ok", "invalid arguments", "error", "panic"
		text             string // exact result text; "" for the success and the schema failure
		allowedInBody    []string
		errorTypes       string
	}{
		{name: "success", tool: "marker_ok", args: args, outcome: "ok", allowedInBody: []string{resultMark}},
		// The marker field fails the schema: its marker may be in this text.
		{name: "schema", tool: "marker_ok", args: fmt.Sprintf(`{"marker":[%q],"index":%d}`, argMark, intMark),
			outcome: "invalid arguments", allowedInBody: []string{argMark}},
		{name: "handler error", tool: "marker_fail", args: args, outcome: "error", text: "internal error", errorTypes: "*errors.errorString"},
		{name: "panic", tool: "marker_panic", args: args, outcome: "panic", text: "internal error"},
		{name: "index", tool: "marker_index", args: args, outcome: "panic", text: "internal error"},
		{name: "lookup", tool: "marker_lookup", args: args, outcome: "error", text: "internal error", errorTypes: "*fmt.wrapError, *errors.errorString"},
		{name: "driver", tool: "marker_driver", args: args, outcome: "error", text: "internal error", errorTypes: "app.driverError"},
		{name: "int decode", tool: "dec_int", args: countPrefix + `987654321.0}`, outcome: "invalid arguments", text: "invalid arguments: count must be an integer"},
		{name: "own decode", tool: "dec_date", args: `{"date":"` + argMark + `"}`, outcome: "invalid arguments", text: "invalid arguments"},
		{name: "any decode 1e400", tool: "dec_int", args: countPrefix + `1e400}`, outcome: "invalid arguments", text: "invalid arguments"},
		{name: "any decode 2000 digits", tool: "dec_int", args: countPrefix + bigDigits + `}`, outcome: "invalid arguments", text: "invalid arguments"},
		{name: "1000-deep chain", tool: "deep_chain", args: `{}`, outcome: "error", text: "internal error",
			errorTypes: strings.Repeat("*fmt.wrapError, ", 8) + "..."},
		{name: "self unwrap", tool: "self_wrap", args: `{}`, outcome: "error", text: "internal error",
			errorTypes: strings.Repeat("*app.selfError, ", 8) + "..."},
		{name: "joined", tool: "joined", args: `{}`, outcome: "error", text: "internal error", errorTypes: "*errors.joinError"},
		{name: "long names", tool: "long_names", args: `{}`, outcome: "error", text: "internal error"},
		{name: "deep panic", tool: "deep_panic", args: `{}`, outcome: "panic", text: "internal error"},
	}

	leaks := func(where, haystack string, allowed []string) {
		t.Helper()
		low := strings.ToLower(haystack)
	next:
		for _, m := range markers {
			for _, a := range allowed {
				if a == m {
					continue next
				}
			}
			if strings.Contains(low, strings.ToLower(m)) {
				t.Errorf("%s holds %.40q:\n%.2000s", where, m, haystack)
			}
		}
	}
	// idLeaks searches for idMark alone, in lines rendered without their
	// request_id fields.
	idLeaks := func(where string, ls []kvLine) {
		t.Helper()
		var b strings.Builder
		for _, l := range ls {
			fmt.Fprintf(&b, "%s %s", l.level, l.msg)
			for k, v := range l.kv {
				if k != "request_id" {
					fmt.Fprintf(&b, " %s=%v", k, v)
				}
			}
			b.WriteString("\n")
		}
		if strings.Contains(strings.ToLower(b.String()), strings.ToLower(idMark)) {
			t.Errorf("%s holds %q outside request_id:\n%.2000s", where, idMark, b.String())
		}
	}

	for _, c := range cases {
		for _, rid := range requestIDs {
			label := c.name + " rid " + rid
			before := len(log.lines())
			req := httptest.NewRequest(nethttp.MethodPost, "/mcp", strings.NewReader(callBody(c.tool, c.args)))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("X-Request-Id", rid)
			w := httptest.NewRecorder()
			done := make(chan struct{})
			go func() { defer close(done); h.ServeHTTP(w, req) }()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatalf("%s: the call did not return", label)
			}
			expectStatus(t, w, 200, label)
			id := w.Header().Get("X-Request-Id")
			if !idRe.MatchString(id) {
				t.Errorf("%s: response X-Request-Id %q, want 16 hex digits", label, id)
			}
			r := decodeToolResult(t, w)
			if (c.outcome == "ok") == r.IsError {
				t.Errorf("%s: isError = %v: %s", label, r.IsError, w.Body.String())
			}
			if c.text != "" && r.Text != c.text {
				t.Errorf("%s: text = %q, want %q", label, r.Text, c.text)
			}
			if c.name == "schema" && !strings.Contains(r.Text, "marker") {
				t.Errorf("%s: schema failure does not name the field: %q", label, r.Text)
			}

			leaks(label+" body", w.Body.String(), c.allowedInBody)
			for k, vs := range w.Header() {
				var allowed []string
				if k == "X-Request-Id" {
					allowed = []string{idMark}
				}
				for _, v := range vs {
					leaks(label+" header "+k, v, allowed)
				}
			}
			var lines []kvLine
			var logText strings.Builder
			callLines := log.lines()[before:]
			for _, l := range callLines {
				fmt.Fprintf(&logText, "%s %s", l.level, l.msg)
				for k, v := range l.kv {
					fmt.Fprintf(&logText, " %s=%v", k, v)
				}
				logText.WriteString("\n")
				if l.msg == "tool call" || l.msg == "tool panic" {
					lines = append(lines, l)
				}
			}
			leaks(label+" log", logText.String(), []string{idMark})
			idLeaks(label+" log", callLines)

			msg := "tool call"
			if c.outcome == "panic" {
				msg = "tool panic"
			}
			if len(lines) != 1 || lines[0].msg != msg {
				t.Fatalf("%s: tool lines = %v, want one %q:\n%s", label, lines, msg, logText.String())
			}
			kv := lines[0].kv
			if kv["tool"] != c.tool || kv["outcome"] != c.outcome || kv["request_id"] != id {
				t.Errorf("%s: line = %v, want tool %s outcome %s request_id %s", label, kv, c.tool, c.outcome, id)
			}
			if c.errorTypes != "" && kv["error_types"] != c.errorTypes {
				t.Errorf("%s: error_types = %v, want %q", label, kv["error_types"], c.errorTypes)
			}
			if c.name == "long names" {
				long, _ := kv["error_types"].(string)
				if len(long) != 512 || !strings.HasSuffix(long, "...") {
					t.Errorf("%s: error_types (%d bytes) = %q", label, len(long), long)
				}
			}
			if c.name == "deep panic" {
				stack, _ := kv["stack"].(string)
				if n := len(strings.Split(stack, "\n")); n != 32 {
					t.Errorf("%s: stack has %d lines", label, n)
				}
			}
		}
	}
	leaks("the whole log", log.text(), []string{idMark})
	idLeaks("the whole log", log.lines())
}

// shapeOut carries what a shape-check control's handler saw.
type shapeOut struct {
	Got string `json:"got"`
}

// shapeTool is a tool t whose handler reports got(in).
func shapeTool[In any](got func(In) string) mcp.Tool {
	return mcp.NewTool(mcp.Spec{Name: "t", Title: "T", Description: "Shape"},
		func(ctx context.Context, in In) (shapeOut, error) { return shapeOut{Got: got(in)}, nil })
}

// shapeBad is a tool t whose In fails a shape check; it never runs.
func shapeBad[In any]() mcp.Tool {
	return shapeTool(func(In) string { return "" })
}

type Base struct {
	X int `json:"x"`
}

type shTagPtrIn struct {
	*Base `json:"base"`
}

type shTagDashIn struct {
	Base `json:"-"`
}

type shTagOuter struct {
	*Base `json:"base"`
}

type shTagNestedIn struct {
	Nest shTagOuter `json:"nest"`
}

type shTagOptionsIn struct {
	Base `json:",omitempty"`
}

type PageNo int

type TripID string

type shPageIn struct {
	PageNo
	N string `json:"n"`
}

type shPageOptionsIn struct {
	PageNo `json:",omitempty"`
	N      string `json:"n"`
}

type shTripIn struct {
	TripID `json:"trip_id"`
	N      string `json:"n"`
}

type shUnmarshalerIn struct {
	json.Unmarshaler
	Name string `json:"name"`
}

type Inner struct {
	json.Unmarshaler
}

type shInnerIn struct {
	Inner
	Name string `json:"name"`
}

type shInnerPtrIn struct {
	*Inner
	Name string `json:"name"`
}

type shInnerHiddenIn struct {
	Inner
	Unmarshaler string `json:"u"`
}

type shTextIn struct {
	encoding.TextUnmarshaler
	Name string `json:"name"`
}

type R struct {
	*R
	N string `json:"n"`
}

type shStringIn struct {
	N int `json:"n,string"`
}

type ShItem struct {
	N int `json:"n,string"`
}

type shStringSliceIn struct {
	Items []ShItem `json:"items"`
}

type base struct {
	X int `json:"x"`
}

type shUnexportedPtrIn struct {
	*base
}

type shUnexportedValueIn struct {
	base
}

type shRefBase struct {
	Ref int `json:"id"`
}

type shIDRefIn struct {
	ID string `json:"id"`
	shRefBase
}

type NameBase struct {
	Name string `json:"name"`
}

type shNameHiddenIn struct {
	Name string `json:"n"`
	NameBase
}

type shNameN struct {
	Name string `json:"n"`
}

type shNameBothIn struct {
	Name string `json:"n"`
	shNameN
}

type ShAID struct {
	ID string `json:"a_id"`
}

type ShBID struct {
	ID string `json:"b_id"`
}

type shIDsIn struct {
	ShAID
	ShBID
}

type UA struct {
	Name string
}

type UB struct {
	Name string `json:"Name"`
}

type UC struct {
	Name string
}

type InU struct {
	UA
	UB
}

type shUACIn struct {
	UA
	UC
}

type DB struct {
	Name string `json:"name"`
}

type InD struct {
	Name string `json:"-"`
	DB
}

type nameBase struct {
	Name string `json:"name"`
}

type shNameUnexportedIn struct {
	Name string `json:"n"`
	nameBase
}

type GA struct {
	Y string
}

type GB struct {
	Y string
}

type GC struct {
	Z string `json:"Y"`
}

type InG struct {
	GA
	GB
	GC
}

type shDashPairIn struct {
	A string `json:"-"`
	B string `json:"-"`
	N string `json:"n"`
}

func TestM14ShapeChecks(t *testing.T) {
	name := func(v any) string { return reflect.TypeOf(v).String() }
	tagControl := shapeTool(func(in shTagOptionsIn) string { return fmt.Sprint(in.X) })
	notStruct := func(field string, in any) string {
		return "app.MCP tool t In embeds " + field + " in " + name(in) + ", which is not a struct"
	}
	rControl := shapeTool(func(in R) string { return in.N })
	stringControl := shapeTool(func(in vetfix.StringUnexported) string { return fmt.Sprint(in.M) })
	dashControl := shapeTool(func(in shDashPairIn) string { return in.A + in.B + in.N })
	bothControl := shapeTool(func(in shNameBothIn) string { return in.Name + "|" + in.shNameN.Name })
	hidden := func(in any) string {
		return "app.MCP tool t In field Name in " + name(in) + " is hidden by a field with the same Go name"
	}

	rows := []struct {
		name      string
		want      string
		bad, good mcp.Tool
		args, got string
	}{
		{"check 1 pointer named", `app.MCP tool t In embeds Base in app.shTagPtrIn with json tag "base"`,
			shapeBad[shTagPtrIn](), tagControl, `{"x":1}`, "1"},
		{"check 1 value dash", `app.MCP tool t In embeds Base in app.shTagDashIn with json tag "-"`,
			shapeBad[shTagDashIn](), tagControl, `{"x":1}`, "1"},
		{"check 1 nested", `app.MCP tool t In embeds Base in app.shTagOuter with json tag "base"`,
			shapeBad[shTagNestedIn](), tagControl, `{"x":1}`, "1"},
		{"check 2 Page", notStruct("PageNo", shPageIn{}), shapeBad[shPageIn](), rControl, `{"n":"x"}`, "x"},
		{"check 2 Page omitempty", notStruct("PageNo", shPageOptionsIn{}), shapeBad[shPageOptionsIn](), rControl, `{"n":"x"}`, "x"},
		{"check 2 TripID", notStruct("TripID", shTripIn{}), shapeBad[shTripIn](), rControl, `{"n":"x"}`, "x"},
		{"check 2 Unmarshaler", notStruct("Unmarshaler", shUnmarshalerIn{}), shapeBad[shUnmarshalerIn](), rControl, `{"n":"x"}`, "x"},
		{"check 2 Inner", notStruct("Unmarshaler", Inner{}), shapeBad[shInnerIn](), rControl, `{"n":"x"}`, "x"},
		{"check 2 *Inner", notStruct("Unmarshaler", Inner{}), shapeBad[shInnerPtrIn](), rControl, `{"n":"x"}`, "x"},
		{"check 2 Inner hidden", notStruct("Unmarshaler", Inner{}), shapeBad[shInnerHiddenIn](), rControl, `{"n":"x"}`, "x"},
		{"check 2 TextUnmarshaler", notStruct("TextUnmarshaler", shTextIn{}), shapeBad[shTextIn](), rControl, `{"n":"x"}`, "x"},
		{"check 3 top", "app.MCP tool t In field N in app.shStringIn has the json option string",
			shapeBad[shStringIn](), stringControl, `{"m":7}`, "7"},
		{"check 3 slice", "app.MCP tool t In field N in app.ShItem has the json option string",
			shapeBad[shStringSliceIn](), stringControl, `{"m":7}`, "7"},
		{"check 6", "app.MCP tool t In embeds *app.base in app.shUnexportedPtrIn, which is unexported",
			shapeBad[shUnexportedPtrIn](), shapeTool(func(in shUnexportedValueIn) string { return fmt.Sprint(in.X) }), `{"x":1}`, "1"},
		{"check 4 one depth", "app.MCP tool t In has two fields named x in vetfix.TwoX: A and B",
			shapeBad[vetfix.TwoX](), dashControl, `{"n":"x"}`, "x"},
		{"check 4 two depths", "app.MCP tool t In has two fields named id in app.shIDRefIn: ID and Ref",
			shapeBad[shIDRefIn](), dashControl, `{"n":"x"}`, "x"},
		{"check 4 embedded", "app.MCP tool t In has two fields named id in vetfix.TripStop: TripID and StopID",
			shapeBad[vetfix.TripStop](), dashControl, `{"n":"x"}`, "x"},
		{"check 5 hidden", hidden(NameBase{}), shapeBad[shNameHiddenIn](), bothControl, `{"n":"x"}`, "x|"},
		{"check 5 hidden first", "app.MCP tool t In field ID in app.ShAID is hidden by a field with the same Go name",
			shapeBad[shIDsIn](), bothControl, `{"n":"x"}`, "x|"},
		{"check 5 InU", hidden(UB{}), shapeBad[InU](), bothControl, `{"n":"x"}`, "x|"},
		{"check 5 InD", hidden(DB{}), shapeBad[InD](), bothControl, `{"n":"x"}`, "x|"},
		{"check 5 nameBase", hidden(nameBase{}), shapeBad[shNameUnexportedIn](), bothControl, `{"n":"x"}`, "x|"},
		{"check 5 dropped", "app.MCP tool t In field Y in vetfix.HC is dropped by encoding/json",
			shapeBad[vetfix.InH](), shapeTool(func(in InG) string { return in.GA.Y + in.GB.Y + "|" + in.Z }), `{"Y":"v"}`, "|v"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			iss := authtest.NewIssuer(t)
			routes := []interface{}{MCP("/mcp", testInfo, &caseToolSet{})}

			caseTools = []mcp.Tool{r.bad}
			if got := panicOf(func() { buildConnectorApp(t, iss, routes, auth.NewService) }); got != r.want {
				t.Fatalf("panic = %#v, want %q", got, r.want)
			}

			caseTools = []mcp.Tool{r.good}
			var h nethttp.Handler
			if got := panicOf(func() { h, _ = buildConnectorApp(t, iss, routes, auth.NewService) }); got != nil {
				t.Fatalf("the fixed app did not start: %v", got)
			}
			w := mcpPost(h, "/mcp", callBody("t", r.args), validToken(iss, a16Resource, nil))
			expectStatus(t, w, 200, "tools/call t")
			if res := decodeToolResult(t, w); res.IsError || string(res.Structured) != `{"got":"`+r.got+`"}` {
				t.Fatalf("result = %+v, want got %q", res, r.got)
			}
		})
	}

	// Same-depth pairs both untagged, or both tagged with one name, read
	// alike: the schema refuses the name and encoding/json sets neither.
	pairs := []struct {
		name    string
		tool    mcp.Tool
		decoded func() (string, error)
	}{
		{"control UA and UC", shapeTool(func(in shUACIn) string { return "ran" }), func() (string, error) {
			var in shUACIn
			err := json.Unmarshal([]byte(`{"Name":"z"}`), &in)
			return in.UA.Name + in.UC.Name, err
		}},
		{"control UB and UD", shapeTool(func(in vetfix.UBD) string { return "ran" }), func() (string, error) {
			var in vetfix.UBD
			err := json.Unmarshal([]byte(`{"Name":"z"}`), &in)
			return in.UB.Name + in.UD.Name, err
		}},
	}
	for _, p := range pairs {
		t.Run(p.name, func(t *testing.T) {
			if got, err := p.decoded(); err != nil || got != "" {
				t.Fatalf("encoding/json set %q, err %v", got, err)
			}
			iss := authtest.NewIssuer(t)
			caseTools = []mcp.Tool{p.tool}
			var h nethttp.Handler
			if got := panicOf(func() {
				h, _ = buildConnectorApp(t, iss, []interface{}{MCP("/mcp", testInfo, &caseToolSet{})}, auth.NewService)
			}); got != nil {
				t.Fatalf("the app did not start: %v", got)
			}
			w := mcpPost(h, "/mcp", callBody("t", `{"Name":"z"}`), validToken(iss, a16Resource, nil))
			expectStatus(t, w, 200, "tools/call t")
			if res := decodeToolResult(t, w); !res.IsError || len(res.Structured) != 0 {
				t.Fatalf("result = %+v, want the schema's refusal", res)
			}
		})
	}
}

// shDecodeCalls counts the calls of D1's and D2's decoding methods.
var shDecodeCalls atomic.Int32

type Date struct {
	V string `json:"v"`
}

func (this *Date) UnmarshalJSON(b []byte) error {
	this.V = string(b)
	return nil
}

type shDateIn struct {
	Date
	Name string `json:"name"`
}

type shDatePtrIn struct {
	*Date
	Name string `json:"name"`
}

type shDateWrap struct {
	Date
	Name string `json:"name"`
}

type shDateNestedIn struct {
	W shDateWrap `json:"w"`
}

type Mid struct {
	Date
}

type shMidIn struct {
	Mid
	Name string `json:"name"`
}

type TextDate struct {
	V string `json:"v"`
}

func (this *TextDate) UnmarshalText(b []byte) error {
	this.V = string(b)
	return nil
}

type shTextDateIn struct {
	TextDate
	Name string `json:"name"`
}

type OwnPage struct {
	PageNo
	N string `json:"n"`
}

func (this *OwnPage) UnmarshalJSON(b []byte) error {
	this.N = string(b)
	return nil
}

type shOwnPageIn struct {
	O OwnPage `json:"o"`
}

type OwnIface struct {
	json.Unmarshaler
	N string `json:"n"`
}

func (this *OwnIface) UnmarshalJSON(b []byte) error {
	this.N = string(b)
	return nil
}

type shOwnIfaceIn struct {
	O OwnIface `json:"o"`
}

type OwnC struct {
	N   int     `json:"n,string"`
	B   *string `json:"b"`
	raw string
}

func (this *OwnC) UnmarshalJSON(b []byte) error {
	this.raw = string(b)
	return nil
}

type shOwnCIn struct {
	C OwnC `json:"c"`
}

// ownVRaw is what OwnV's value-receiver method last saw.
var ownVRaw atomic.Value

type OwnV struct {
	N int     `json:"n,string"`
	B *string `json:"b"`
}

func (this OwnV) UnmarshalJSON(b []byte) error {
	ownVRaw.Store(string(b))
	return nil
}

type shOwnVIn struct {
	C OwnV `json:"c"`
}

type D1 struct {
	A string `json:"a"`
}

func (this *D1) UnmarshalJSON(b []byte) error {
	shDecodeCalls.Add(1)
	return nil
}

type D2 struct {
	B string `json:"b"`
}

func (this *D2) UnmarshalJSON(b []byte) error {
	shDecodeCalls.Add(1)
	return nil
}

type shAmbIn struct {
	D1
	D2
}

type OwnD struct {
	D1
	N   string  `json:"n"`
	P   *string `json:"p"`
	raw string
}

func (this *OwnD) UnmarshalJSON(b []byte) error {
	this.raw = string(b)
	return nil
}

type shOwnDIn struct {
	O OwnD `json:"o"`
}

// toolRequired is the required list of tool t's input property prop, read
// from tools/list.
func toolRequired(t *testing.T, h nethttp.Handler, token, prop string) []string {
	t.Helper()
	w := mcpPost(h, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, token)
	expectStatus(t, w, 200, "tools/list")
	var env struct {
		Result struct {
			Tools []struct {
				InputSchema struct {
					Properties map[string]struct {
						Required []string `json:"required"`
					} `json:"properties"`
				} `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil || len(env.Result.Tools) != 1 {
		t.Fatalf("tools/list = %s, err %v", w.Body.String(), err)
	}
	return env.Result.Tools[0].InputSchema.Properties[prop].Required
}

func TestM14DecodesItself(t *testing.T) {
	name := func(v any) string { return reflect.TypeOf(v).String() }
	decodes := func(field string, in any, method string) string {
		return "app.MCP tool t In embeds " + field + " in " + name(in) + ", which decodes itself with " + method
	}
	ownControl := shapeTool(func(in shOwnCIn) string { return in.C.raw })
	rControl := shapeTool(func(in R) string { return in.N })

	rows := []struct {
		name      string
		want      string
		bad, good mcp.Tool
		args, got string
	}{
		{"check 7 Date", decodes("Date", shDateIn{}, "UnmarshalJSON"), shapeBad[shDateIn](), ownControl, `{"c":{"n":1}}`, `{\"n\":1}`},
		{"check 7 *Date", decodes("Date", shDatePtrIn{}, "UnmarshalJSON"), shapeBad[shDatePtrIn](), ownControl, `{"c":{"n":1}}`, `{\"n\":1}`},
		{"check 7 nested", decodes("Date", shDateWrap{}, "UnmarshalJSON"), shapeBad[shDateNestedIn](), ownControl, `{"c":{"n":1}}`, `{\"n\":1}`},
		{"check 7 Mid", decodes("Mid", shMidIn{}, "UnmarshalJSON"), shapeBad[shMidIn](), ownControl, `{"c":{"n":1}}`, `{\"n\":1}`},
		{"check 7 UnmarshalText", decodes("TextDate", shTextDateIn{}, "UnmarshalText"), shapeBad[shTextDateIn](), ownControl, `{"c":{"n":1}}`, `{\"n\":1}`},
		{"order OwnPage", "app.MCP tool t In embeds PageNo in " + name(OwnPage{}) + ", which is not a struct",
			shapeBad[shOwnPageIn](), rControl, `{"n":"x"}`, "x"},
		{"order OwnIface", "app.MCP tool t In embeds Unmarshaler in " + name(OwnIface{}) + ", which is not a struct",
			shapeBad[shOwnIfaceIn](), rControl, `{"n":"x"}`, "x"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			iss := authtest.NewIssuer(t)
			routes := []interface{}{MCP("/mcp", testInfo, &caseToolSet{})}

			caseTools = []mcp.Tool{r.bad}
			if got := panicOf(func() { buildConnectorApp(t, iss, routes, auth.NewService) }); got != r.want {
				t.Fatalf("panic = %#v, want %q", got, r.want)
			}

			caseTools = []mcp.Tool{r.good}
			var h nethttp.Handler
			if got := panicOf(func() { h, _ = buildConnectorApp(t, iss, routes, auth.NewService) }); got != nil {
				t.Fatalf("the fixed app did not start: %v", got)
			}
			w := mcpPost(h, "/mcp", callBody("t", r.args), validToken(iss, a16Resource, nil))
			expectStatus(t, w, 200, "tools/call t")
			if res := decodeToolResult(t, w); res.IsError || string(res.Structured) != `{"got":"`+r.got+`"}` {
				t.Fatalf("result = %+v, want got %q", res, r.got)
			}
		})
	}

	controls := []struct {
		name     string
		tool     mcp.Tool
		prop     string
		required []string
		args     string
		got      string
		check    func(t *testing.T)
	}{
		{"control own pointer method", ownControl, "c", []string{"n"}, `{"c":{"n":1}}`, `{\"n\":1}`, nil},
		{"control own value method", shapeTool(func(in shOwnVIn) string { return fmt.Sprint(ownVRaw.Load()) }),
			"c", []string{"n"}, `{"c":{"n":1}}`, `{\"n\":1}`, nil},
		{"control ambiguous pair", shapeTool(func(in shAmbIn) string { return in.A + "|" + in.B }),
			"", nil, `{"a":"x","b":"y"}`, "x|y", func(t *testing.T) {
				if n := shDecodeCalls.Load(); n != 0 {
					t.Fatalf("D1 and D2 methods called %d times", n)
				}
			}},
		// The design's body {"o":{"n":"x"}} is refused by the schema: D1's a is required.
		{"control own method embedding D1", shapeTool(func(in shOwnDIn) string { return in.O.raw }),
			"o", []string{"a", "n"}, `{"o":{"a":"y","n":"x"}}`, `{\"a\":\"y\",\"n\":\"x\"}`, nil},
	}
	for _, c := range controls {
		t.Run(c.name, func(t *testing.T) {
			ownVRaw.Store("")
			shDecodeCalls.Store(0)
			iss := authtest.NewIssuer(t)
			caseTools = []mcp.Tool{c.tool}
			var h nethttp.Handler
			if got := panicOf(func() {
				h, _ = buildConnectorApp(t, iss, []interface{}{MCP("/mcp", testInfo, &caseToolSet{})}, auth.NewService)
			}); got != nil {
				t.Fatalf("the app did not start: %v", got)
			}
			token := validToken(iss, a16Resource, nil)
			if c.prop != "" {
				if got := toolRequired(t, h, token, c.prop); !slices.Equal(got, c.required) {
					t.Fatalf("%s required = %v, want %v", c.prop, got, c.required)
				}
			}
			w := mcpPost(h, "/mcp", callBody("t", c.args), token)
			expectStatus(t, w, 200, "tools/call t")
			if res := decodeToolResult(t, w); res.IsError || string(res.Structured) != `{"got":"`+c.got+`"}` {
				t.Fatalf("result = %+v, want got %q", res, c.got)
			}
			if c.check != nil {
				c.check(t)
			}
		})
	}
}

func TestM14PathChecks(t *testing.T) {
	rows := []struct{ path, want string }{
		{"/mcp{", `app.MCP path /mcp{ does not parse as a route: mux: unbalanced braces in "/mcp{"`},
		{"/a//b", "app.MCP path /a//b must be a clean path with no %"},
		{"/a/../b", "app.MCP path /a/../b must be a clean path with no %"},
		{"/mcp%2F", "app.MCP path /mcp%2F must be a clean path with no %"},
		{"/mcp/", ""},
		{"/{x}", ""},
	}
	for _, r := range rows {
		t.Run(r.path, func(t *testing.T) {
			got := panicOf(func() {
				buildConnectorApp(t, authtest.NewIssuer(t), []interface{}{MCP(r.path, testInfo, &whoamiTools{})}, auth.NewService)
			})
			if r.want == "" && got != nil {
				t.Fatalf("the app did not start: %v", got)
			}
			if r.want != "" && got != r.want {
				t.Fatalf("panic = %#v, want %q", got, r.want)
			}
		})
	}
}

// reportDeadline reports, in X-Deadline-Ms, how far ahead the request's
// deadline is, or "none".
func reportDeadline(w nethttp.ResponseWriter, r *nethttp.Request) {
	ahead := "none"
	if dl, ok := r.Context().Deadline(); ok {
		ahead = fmt.Sprint(time.Until(dl).Milliseconds())
	}
	w.Header().Set("X-Deadline-Ms", ahead)
	w.WriteHeader(nethttp.StatusOK)
}

// wantDeadlineAbout10s requires a deadline between 9 s and 10 s ahead.
func wantDeadlineAbout10s(t *testing.T, got, what string) {
	t.Helper()
	var ms int64
	if _, err := fmt.Sscan(got, &ms); err != nil || ms <= 9000 || ms > 10000 {
		t.Fatalf("%s: deadline %q ms ahead, want about 10 s", what, got)
	}
}

type fillIn struct{}

type fillOut struct {
	S string `json:"s"`
}

var (
	// fillEntered counts fill handlers entered; fillGate releases them.
	fillEntered atomic.Int32
	fillGate    chan struct{}
	// fillText makes fill's result JSON exactly the 262,144-byte cap.
	fillText = strings.Repeat("a", 262144-len(`{"s":""}`))
)

type fillTools struct{}

func (this *fillTools) Tools() []mcp.Tool {
	return []mcp.Tool{mcp.NewTool(mcp.Spec{Name: "fill", Title: "Fill", Description: "Returns a result at the cap once the gate opens"},
		func(ctx context.Context, in fillIn) (fillOut, error) {
			fillEntered.Add(1)
			select {
			case <-fillGate:
			case <-ctx.Done():
				return fillOut{}, ctx.Err()
			}
			return fillOut{S: fillText}, nil
		})}
}

// smallSendListener gives every accepted connection a 16 KiB send buffer.
type smallSendListener struct{ net.Listener }

func (this smallSendListener) Accept() (net.Conn, error) {
	c, err := this.Listener.Accept()
	if err != nil {
		return nil, err
	}
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetWriteBuffer(16 << 10)
	}
	return c, nil
}

// waitFor polls cond every millisecond until it holds or limit passes.
func waitFor(limit time.Duration, cond func() bool) bool {
	for deadline := time.Now().Add(limit); !cond(); time.Sleep(time.Millisecond) {
		if !time.Now().Before(deadline) {
			return false
		}
	}
	return true
}

func TestM23AppSkipsTimeout(t *testing.T) {
	const quietHeader = "X-M23-Quiet"
	iss := authtest.NewIssuer(t)
	fillEntered.Store(0)
	fillGate = make(chan struct{})
	var once sync.Once
	openGate := func() { once.Do(func() { close(fillGate) }) }

	h, _ := buildConnectorApp(t, iss, []interface{}{
		specMount(func(r *Router) {
			r.HandleFunc("/v1/deadline", reportDeadline).Methods("GET")
			r.HandleFunc("/mcp", reportDeadline).Methods("POST").Host("a.example")
		}),
		MCP("/mcp", testInfo, &fillTools{}),
	}, auth.NewService)

	var returns atomic.Int32
	counted := nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		h.ServeHTTP(w, r)
		if r.Header.Get(quietHeader) != "" {
			returns.Add(1)
		}
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(counted)
	_ = srv.Listener.Close()
	srv.Listener = smallSendListener{ln}
	srv.Config.WriteTimeout = 10 * time.Second
	srv.Start()
	t.Cleanup(srv.Close)

	token := validToken(iss, a16Resource, nil)
	body := callBody("fill", "{}")
	var quiet []net.Conn
	closeQuiet := func() {
		for _, c := range quiet {
			_ = c.Close()
		}
		quiet = nil
	}
	// Runs before srv.Close, which waits for the quiet clients' handlers.
	t.Cleanup(func() { openGate(); closeQuiet() })

	for i := 0; i < 8; i++ {
		c, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		_ = c.(*net.TCPConn).SetReadBuffer(16 << 10)
		quiet = append(quiet, c)
		_, err = fmt.Fprintf(c, "POST /mcp HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nAccept: application/json, text/event-stream\r\nAuthorization: Bearer %s\r\n%s: 1\r\nContent-Length: %d\r\n\r\n%s",
			ln.Addr(), token, quietHeader, len(body), body)
		if err != nil {
			t.Fatal(err)
		}
	}
	if !waitFor(5*time.Second, func() bool { return fillEntered.Load() == 8 }) {
		t.Fatalf("%d fill handlers entered, want 8", fillEntered.Load())
	}
	openGate()
	// The first byte of each answer shows Buffered's goroutine has returned
	// and the copy to the client has begun, so closing the client later
	// cannot be a cut; under TimeoutMW the connector would have returned and
	// freed the place by then. One byte read cannot open a 16 KiB window, so
	// the rest of the answer, about 512 KiB, stays in its place.
	for i, c := range quiet {
		first := make([]byte, 1)
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := io.ReadFull(c, first); err != nil || first[0] != 'H' {
			t.Fatalf("quiet client %d: first answer byte %q, %v; want H", i, first, err)
		}
	}

	post := func(host, target, body string) *nethttp.Response {
		t.Helper()
		req, err := nethttp.NewRequest(nethttp.MethodPost, srv.URL+target, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if host != "" {
			req.Host = host
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = resp.Body.Close() })
		return resp
	}

	resp := post("", "/mcp", body)
	var problem struct{ Code, Detail string }
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &problem)
	if resp.StatusCode != 503 || problem.Code != "unavailable" || problem.Detail != "connector busy" || resp.Header.Get("Retry-After") != "1" {
		t.Fatalf("9th request: status %d, Retry-After %q, %d body bytes starting %q; want 503 connector busy",
			resp.StatusCode, resp.Header.Get("Retry-After"), len(raw), raw[:min(len(raw), 120)])
	}

	closeQuiet()
	if !waitFor(5*time.Second, func() bool { return returns.Load() == 8 }) {
		t.Fatalf("%d of the 8 quiet requests returned within 5 s", returns.Load())
	}
	resp = post("", "/mcp", body)
	raw, _ = io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), fillText) {
		t.Fatalf("after the clients closed: status %d, %d body bytes starting %q; want 200 with the fill", resp.StatusCode, len(raw), raw[:min(len(raw), 200)])
	}

	req, err := nethttp.NewRequest(nethttp.MethodGet, srv.URL+"/v1/deadline", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	got, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = got.Body.Close()
	wantDeadlineAbout10s(t, got.Header.Get("X-Deadline-Ms"), "app.Spec route")

	resp = post("a.example", "/mcp", body)
	wantDeadlineAbout10s(t, resp.Header.Get("X-Deadline-Ms"), "POST /mcp on a.example")
}

func TestM23NoConnectorChain(t *testing.T) {
	iss := authtest.NewIssuer(t)
	h, _ := buildConnectorApp(t, iss, []interface{}{
		specMount(func(r *Router) { r.HandleFunc("/mcp", reportDeadline).Methods("POST") }),
	}, auth.NewService)
	token := validToken(iss, a16Resource, nil)

	w := mcpPost(h, "/mcp", whoamiCall, token)
	expectStatus(t, w, 200, "POST /mcp")
	wantDeadlineAbout10s(t, w.Header().Get("X-Deadline-Ms"), "POST /mcp")

	req := httptest.NewRequest(nethttp.MethodPost, "/mcp", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Upgrade", "websocket")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if got := w.Header().Get("X-Deadline-Ms"); w.Code != 200 || got != "none" {
		t.Fatalf("Upgrade: websocket: status %d, deadline %q; want 200 and none, as TimeoutMW lets it through", w.Code, got)
	}
}
