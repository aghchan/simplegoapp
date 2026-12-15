package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/mcp/internal/wire"
)

// The framework's request shapes (Scaling, "Memory"), which B1 times and B2
// (heap_bench_test.go, package mcp_test) measures, so both read the same
// bodies.

// ShapeBody is one shape's tools/call: the tool it calls and its arguments.
type ShapeBody struct {
	Tool string
	Args string
}

type quotesIn struct {
	S string `json:"s"`
}

type quotesOut struct {
	S string `json:"s"`
}

// valueItem is an 8-byte slice element, a pointer to an int: about 8 bytes
// of decoded In for each JSON value of a one-key object.
type valueItem struct {
	N *int `json:"n"`
}

type valuesIn struct {
	Items []valueItem `json:"items"`
	Pad   string      `json:"pad"`
}

type noOut struct{}

const (
	resultQuotes = 131066 // their JSON, {"s":"\"…"}, is 262,140 bytes, 4 under the 256 KiB result cap
	valueObjects = 4091   // one-key objects in the values body: 8,191 values with the envelope
)

// ShapeTools are the shapes' tools: both and result return 131,066 quotes,
// values and args return nothing.
func ShapeTools() []Tool {
	spec := func(name string) Spec {
		return Spec{Name: name, Title: name, Description: "a request shape", ReadOnly: true}
	}
	quotes := strings.Repeat(`"`, resultQuotes)
	return []Tool{
		NewTool(spec("both"), func(context.Context, quotesIn) (quotesOut, error) { return quotesOut{S: quotes}, nil }),
		NewTool(spec("result"), func(context.Context, quotesIn) (quotesOut, error) { return quotesOut{S: quotes}, nil }),
		NewTool(spec("values"), func(context.Context, valuesIn) (noOut, error) { return noOut{}, nil }),
		NewTool(spec("args"), func(context.Context, quotesIn) (noOut, error) { return noOut{}, nil }),
	}
}

// ShapeBodies are the shapes' bodies: both and args a 256 KiB request of
// escaped quotes; result a small one; values 4,091 one-key objects and a
// string filling the 256 KiB, 8,191 values in all.
func ShapeBodies() []ShapeBody {
	escaped := func(tool string) ShapeBody {
		n := (maxBodyBytes - len(wire.ToolCall(tool, `{"s":""}`))) / 2
		return ShapeBody{Tool: tool, Args: `{"s":"` + strings.Repeat(`\"`, n) + `"}`}
	}
	items := `{"items":[` + strings.TrimSuffix(strings.Repeat(`{"n":0},`, valueObjects), ",") + `],"pad":"`
	pad := maxBodyBytes - len(wire.ToolCall("values", items+`"}`))
	return []ShapeBody{
		escaped("both"),
		{Tool: "result", Args: `{"s":"x"}`},
		{Tool: "values", Args: items + strings.Repeat("a", pad) + `"}`},
		escaped("args"),
	}
}

func shapeBody(b *testing.B, tool string) string {
	b.Helper()
	for _, s := range ShapeBodies() {
		if s.Tool == tool {
			return toolCall(s.Tool, s.Args)
		}
	}
	b.Fatalf("no %s shape", tool)
	return ""
}

// BenchmarkToolCall is B1: time and bytes per request through sign-in, with
// the production logger, for each figure Scaling's "Hot path" states, and the
// body scan alone. Evidence only; run with -cpu 1.
func BenchmarkToolCall(b *testing.B) {
	checkShapes(b)
	c := newConnectorLog(b, logger.NewService(), append(ShapeTools(), echoTool())...)
	small := toolCall("echo", `{"text":"hi","nested":{"flag":true}}`)
	rs256 := c.iss.Token("RS256", c.iss.Claims("user-1", testResource, time.Now()))
	es256 := c.iss.Token("ES256", c.iss.Claims("user-1", testResource, time.Now()))

	serve := func(name, token, body string) {
		b.Run(name, func(b *testing.B) {
			if len(body) > maxBodyBytes {
				b.Fatalf("body is %d bytes", len(body))
			}
			post := func() {
				w := httptest.NewRecorder()
				c.h.ServeHTTP(w, mcpRequest(token, body))
				if w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"isError":true`) {
					b.Fatalf("status = %d: %.300s", w.Code, w.Body.String())
				}
			}
			post() // the key set is fetched before the timer starts
			b.ReportAllocs()
			for b.Loop() {
				post()
			}
		})
	}
	serve("call_RS256", rs256, small)
	serve("call_ES256", es256, small)
	serve("tools_list", rs256, rpc("tools/list", ""))
	serve("values_8191", rs256, shapeBody(b, "values"))
	serve("body256KiB_result256KiB", rs256, shapeBody(b, "both"))

	b.Run("scan_256KiB", func(b *testing.B) {
		body := []byte(shapeBody(b, "both"))
		if len(body) != maxBodyBytes {
			b.Fatalf("body is %d bytes", len(body))
		}
		b.ReportAllocs()
		for b.Loop() {
			if _, _, v := scan(body, maxValues, maxDepth); v != scanOK {
				b.Fatalf("verdict = %v", v)
			}
		}
	})
}

// CheckShapes is checkShapes for B2, which runs in package mcp_test.
func CheckShapes(b *testing.B) { checkShapes(b) }

// checkShapes holds the shapes to what Scaling "Memory" names: both, values
// and args at 262,144 bytes, values at 8,191 values, every body passing the
// scan.
func checkShapes(b *testing.B) {
	b.Helper()
	for _, s := range ShapeBodies() {
		body := []byte(toolCall(s.Tool, s.Args))
		values, _, v := scan(body, maxValues, maxDepth)
		if v != scanOK {
			b.Fatalf("%s: verdict %v", s.Tool, v)
		}
		if s.Tool != "result" && len(body) != maxBodyBytes {
			b.Fatalf("%s: body %d bytes, want %d", s.Tool, len(body), maxBodyBytes)
		}
		if s.Tool == "values" && values != 8191 {
			b.Fatalf("values: %d values, want 8191", values)
		}
	}
}
