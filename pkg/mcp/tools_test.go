package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
)

func TestM1ListTools(t *testing.T) {
	plain := NewTool(Spec{Name: "plain", Title: "Plain", Description: "Sets no hints"},
		func(ctx context.Context, in noteIn) (noteOut, error) { return noteOut{}, nil })
	c := newConnector(t, echoTool(), writeNoteTool(), plain)

	w := c.post("user-1", rpc("initialize", `{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}`))
	if w.Code != 200 {
		t.Fatalf("initialize status = %d: %s", w.Code, w.Body.String())
	}
	var init struct {
		Result struct {
			ServerInfo map[string]any `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &init); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(init.Result.ServerInfo, map[string]any{"name": "test", "version": "1.0.0"}) {
		t.Fatalf("serverInfo = %v", init.Result.ServerInfo)
	}

	w = c.post("user-1", rpc("ping", ""))
	if w.Code != 200 {
		t.Fatalf("ping status = %d", w.Code)
	}
	var ping struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &ping); err != nil || ping.Result == nil || len(ping.Result) != 0 {
		t.Fatalf("ping body = %s (%v)", w.Body.String(), err)
	}

	w = c.post("user-1", rpc("tools/list", ""))
	if w.Code != 200 {
		t.Fatalf("tools/list status = %d", w.Code)
	}
	t.Log(w.Body.String())
	var list struct {
		Result struct {
			Tools []map[string]any `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	var want []map[string]any
	for _, s := range []string{
		`{"name":"echo","title":"Echo","description":"Echoes the text back","annotations":{"title":"Echo","readOnlyHint":true,"idempotentHint":false,"openWorldHint":false},"inputSchema":{"type":"object","additionalProperties":false,"required":["text","nested"],"properties":{"text":{"type":"string","description":"the text to echo"},"count":{"type":["null","integer"]},"nested":{"type":"object","additionalProperties":false,"required":["flag"],"properties":{"flag":{"type":"boolean"}}}}}}`,
		`{"name":"plain","title":"Plain","description":"Sets no hints","annotations":{"destructiveHint":false,"idempotentHint":false,"openWorldHint":false,"readOnlyHint":false,"title":"Plain"},"inputSchema":{"type":"object","additionalProperties":false,"required":["note"],"properties":{"note":{"type":"string"}}}}`,
		`{"name":"write_note","title":"Write note","description":"Writes a note","annotations":{"title":"Write note","readOnlyHint":false,"destructiveHint":true,"idempotentHint":true,"openWorldHint":false},"inputSchema":{"type":"object","additionalProperties":false,"required":["note"],"properties":{"note":{"type":"string"}}}}`,
	} {
		var m map[string]any
		if err := json.Unmarshal([]byte(s), &m); err != nil {
			t.Fatal(err)
		}
		want = append(want, m)
	}
	if !reflect.DeepEqual(list.Result.Tools, want) {
		t.Fatalf("tools = %#v\nwant %#v", list.Result.Tools, want)
	}
}

func TestM2CallTool(t *testing.T) {
	c := newConnector(t, echoTool())
	for _, args := range []string{
		`{"text":"hi","nested":{"flag":true}}`,
		`{"text":"hi","count":null,"nested":{"flag":true}}`,
		`{"text":"hi","count":3,"nested":{"flag":true}}`,
	} {
		r := decodeCall(t, c.post("user-1", toolCall("echo", args)))
		if r.IsError {
			t.Fatalf("%s: isError, text %q", args, r.Text)
		}
		var got echoOut
		if err := json.Unmarshal(r.Structured, &got); err != nil || got != (echoOut{"hi", "user-1"}) {
			t.Fatalf("%s: structured = %s (%v)", args, r.Structured, err)
		}
		want, _ := json.Marshal(echoOut{"hi", "user-1"})
		if r.Text != string(want) {
			t.Fatalf("%s: text = %q, want %q", args, r.Text, want)
		}
	}
}

func TestM3SchemaFailures(t *testing.T) {
	c := newConnector(t, echoTool())
	echoRuns.Store(0)
	for name, args := range map[string]string{
		"text missing":   `{"nested":{"flag":true}}`,
		"text wrong":     `{"text":5,"nested":{"flag":true}}`,
		"unknown":        `{"text":"hi","nested":{"flag":true},"extra":1}`,
		"unknown nested": `{"text":"hi","nested":{"flag":true,"extra":1}}`,
		"no arguments":   ``,
		"case":           `{"Text":"hi","nested":{"flag":true}}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := decodeCall(t, c.post("user-1", toolCall("echo", args)))
			if !r.IsError || r.Text == "" {
				t.Fatalf("result = %+v", r)
			}
		})
	}
	if n := echoRuns.Load(); n != 0 {
		t.Fatalf("echoRuns = %d", n)
	}
}

func TestM6ProtocolAnswers(t *testing.T) {
	c := newConnector(t, echoTool())
	if r := decodeCall(t, c.post("user-1", toolCall("nope", "{}"))); r.ErrCode != -32602 {
		t.Fatalf("ErrCode = %d", r.ErrCode)
	}
	if w := c.post("user-1", "not json-rpc"); w.Code != 400 {
		t.Fatalf("status = %d", w.Code)
	}
	w := c.post("user-1", rpc("resources/list", ""))
	var res struct {
		Result struct {
			Resources []any `json:"resources"`
		} `json:"result"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Result.Resources == nil || len(res.Result.Resources) != 0 {
		t.Fatalf("body = %s", w.Body.String())
	}
}

var waitReturned atomic.Int32

type empty struct{}

func TestM9HandlerSeesDeadline(t *testing.T) {
	waitReturned.Store(0)
	wait := NewTool(Spec{Name: "wait", Title: "Wait", Description: "Waits"},
		func(ctx context.Context, in empty) (empty, error) {
			<-ctx.Done()
			waitReturned.Add(1)
			return empty{}, nil
		})
	c := newConnector(t, wait)
	w := httptest.NewRecorder()
	pkghttp.TimeoutMW(100*time.Millisecond)(c.h).ServeHTTP(w, mcpRequest(c.token("user-1"), toolCall("wait", "{}")))
	if w.Code != 504 {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
	var p struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || p.Code != "timeout" {
		t.Fatalf("body = %s", w.Body.String())
	}
	eventually(t, "wait to return", func() bool { return waitReturned.Load() == 1 })
}

func TestNewHandlerPanics(t *testing.T) {
	valid := func(n int) []Tool {
		var tools []Tool
		for i := 0; i < n; i++ {
			tools = append(tools, NewTool(Spec{Name: fmt.Sprintf("t%d", i), Title: "T", Description: "D"},
				func(ctx context.Context, in empty) (empty, error) { return empty{}, nil }))
		}
		return tools
	}
	echoSpec := func(mut func(*Spec)) Spec {
		s := Spec{Name: "echo", Title: "Echo", Description: "Echoes"}
		if mut != nil {
			mut(&s)
		}
		return s
	}
	echoWith := func(mut func(*Spec)) []Tool {
		return []Tool{NewTool(echoSpec(mut), func(ctx context.Context, in echoIn) (echoOut, error) { return echoOut{}, nil })}
	}
	long := "a" + strings.Repeat("b", 64)
	named := func(name string) []Tool { return echoWith(func(s *Spec) { s.Name = name }) }
	namePanic := func(n string) string {
		return "app.MCP tool name " + n + " does not match ^[a-z][a-z0-9_]{0,63}$"
	}

	cases := []struct {
		name  string
		tools []Tool
		want  string
	}{
		{"65 tools", valid(65), "app.MCP has 65 tools; at most 64 are allowed"},
		{"bad name", named("Bad-Name"), namePanic("Bad-Name")},
		{"65 byte name", named(long), namePanic(long)},
		{"twice", append(echoWith(nil), echoWith(nil)...), "app.MCP tool name echo is used twice"},
		{"empty title", echoWith(func(s *Spec) { s.Title = "" }), "app.MCP tool echo has an empty Title"},
		{"empty description", echoWith(func(s *Spec) { s.Description = "" }), "app.MCP tool echo has an empty Description"},
		{"readonly destructive", echoWith(func(s *Spec) { s.ReadOnly, s.Destructive = true, true }), "app.MCP tool echo is ReadOnly and Destructive"},
		{"readonly idempotent", echoWith(func(s *Spec) { s.ReadOnly, s.Idempotent = true, true }), "app.MCP tool echo is ReadOnly and Idempotent"},
		{"nil handler", []Tool{NewTool[echoIn, echoOut](echoSpec(nil), nil)}, "app.MCP tool echo has a nil handler"},
		{"in string", []Tool{NewTool(echoSpec(nil), func(ctx context.Context, in string) (echoOut, error) { return echoOut{}, nil })}, "app.MCP tool echo In is not a struct"},
		{"in pointer", []Tool{NewTool(echoSpec(nil), func(ctx context.Context, in *echoIn) (echoOut, error) { return echoOut{}, nil })}, "app.MCP tool echo In is not a struct"},
		{"out string", []Tool{NewTool(echoSpec(nil), func(ctx context.Context, in echoIn) (string, error) { return "", nil })}, "app.MCP tool echo Out is not a struct"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				got := recover()
				if got != tc.want {
					t.Fatalf("panic = %#v, want %q", got, tc.want)
				}
			}()
			NewHandler(logger.NewService(), Info{"test", "1.0.0"}, tc.tools)
		})
	}

	t.Run("controls", func(t *testing.T) {
		NewHandler(logger.NewService(), Info{"test", "1.0.0"}, valid(64))
		NewHandler(logger.NewService(), Info{"test", "1.0.0"}, named("a"+strings.Repeat("b", 63)))
	})
}

type treeIn struct {
	Children []treeIn `json:"children"`
}

func TestNewHandlerInWithoutSchema(t *testing.T) {
	tool := NewTool(Spec{Name: "tree", Title: "Tree", Description: "Tree"},
		func(ctx context.Context, in treeIn) (empty, error) { return empty{}, nil })
	defer func() {
		got, _ := recover().(string)
		if !strings.HasPrefix(got, "app.MCP tool tree In has no JSON schema: ") {
			t.Fatalf("panic = %q", got)
		}
	}()
	NewHandler(logger.NewService(), Info{"test", "1.0.0"}, []Tool{tool})
}

var _ = http.StatusOK
