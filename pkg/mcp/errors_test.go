package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
)

type msgIn struct {
	Mode string `json:"mode"`
}

type emptyOut struct {
	V string `json:"v"`
}

func failTool(name string, fn func(in msgIn) (emptyOut, error)) Tool {
	return NewTool(Spec{Name: name, Title: name, Description: "fails", ReadOnly: true},
		func(ctx context.Context, in msgIn) (emptyOut, error) { return fn(in) })
}

func padded(marker string, n int) string {
	return marker + strings.Repeat("x", n-len(marker))
}

func onlyLine(t *testing.T, c *connector) logLine {
	t.Helper()
	lines := c.log.find("tool call")
	if len(lines) != 1 {
		t.Fatalf("tool call lines = %d: %s", len(lines), c.log.text())
	}
	return lines[0]
}

func TestM4CallerAndHandlerErrors(t *testing.T) {
	caller := padded("M4CALLER", 1500)
	internal := padded("M4INTERNAL", 2000)
	tool := failTool("fail", func(in msgIn) (emptyOut, error) {
		switch in.Mode {
		case "short":
			return emptyOut{}, Errorf("trip not found")
		case "long":
			return emptyOut{}, Errorf("%s", caller)
		case "internal":
			return emptyOut{}, errors.New(internal)
		}
		return emptyOut{}, fmt.Errorf("x: %w", io.EOF)
	})
	call := func(mode string) (callResult, logLine, *connector) {
		c := newConnector(t, tool)
		r := decodeCall(t, c.post("user-1", toolCall("fail", `{"mode":"`+mode+`"}`)))
		return r, onlyLine(t, c), c
	}

	r, l, _ := call("short")
	if !r.IsError || r.Text != "trip not found" || l.kv["outcome"] != "caller error" || l.level != "info" {
		t.Fatalf("short: %+v %+v", r, l)
	}

	r, l, c := call("long")
	if !r.IsError || r.Text != caller[:1024] || l.kv["outcome"] != "caller error" {
		t.Fatalf("long: %q %+v", r.Text, l)
	}
	if strings.Contains(c.log.text(), "M4CALLER") {
		t.Fatalf("log holds caller text: %s", c.log.text())
	}

	r, l, c = call("internal")
	if !r.IsError || r.Text != "internal error" || l.kv["outcome"] != "error" || l.level != "error" || l.kv["error_types"] != "*errors.errorString" {
		t.Fatalf("internal: %+v %+v", r, l)
	}
	if strings.Contains(c.log.text(), "M4INTERNAL") {
		t.Fatalf("log holds error text: %s", c.log.text())
	}

	r, l, _ = call("wrapped")
	if r.Text != "internal error" || l.kv["error_types"] != "*fmt.wrapError, *errors.errorString" {
		t.Fatalf("wrapped: %+v %+v", r, l)
	}
}

type indexIn struct {
	Index int `json:"index"`
}

func panicString(ctx context.Context, in indexIn) (emptyOut, error) { panic("MARKER-q7z1") }
func panicError(ctx context.Context, in indexIn) (emptyOut, error) {
	panic(errors.New("MARKER-q7z1"))
}
func panicNil(ctx context.Context, in indexIn) (emptyOut, error) { panic(nil) }
func panicBounds(ctx context.Context, in indexIn) (emptyOut, error) {
	_ = []int{1, 2, 3}[in.Index]
	return emptyOut{}, nil
}

func TestM5Panics(t *testing.T) {
	stackLine := regexp.MustCompile(`^.+ .+:\d+$`)
	cases := []struct {
		name, typ, fn string
		handler       func(context.Context, indexIn) (emptyOut, error)
	}{
		{"p_string", "string", "panicString", panicString},
		{"p_error", "*errors.errorString", "panicError", panicError},
		{"p_nil", "*runtime.PanicNilError", "panicNil", panicNil},
		{"p_bounds", "runtime.boundsError", "panicBounds", panicBounds},
	}
	var tools []Tool
	for _, tc := range cases {
		tools = append(tools, NewTool(Spec{Name: tc.name, Title: tc.name, Description: "panics", ReadOnly: true}, tc.handler))
	}
	tools = append(tools, echoTool())
	c := newConnector(t, tools...)
	for _, tc := range cases {
		r := decodeCall(t, c.post("user-1", toolCall(tc.name, `{"index":987654}`)))
		if !r.IsError || r.Text != "internal error" {
			t.Fatalf("%s: %+v", tc.name, r)
		}
		if echo := decodeCall(t, c.post("user-1", toolCall("echo", `{"text":"hi","nested":{"flag":true}}`))); echo.IsError {
			t.Fatalf("%s: echo after panic: %+v", tc.name, echo)
		}
	}
	var panics []logLine
	for _, l := range c.log.find("tool call") {
		if l.kv["outcome"] == "panic" {
			panics = append(panics, l)
		}
	}
	if len(panics) != len(cases) {
		t.Fatalf("panic lines = %d: %s", len(panics), c.log.text())
	}
	for i, tc := range cases {
		l := panics[i]
		if l.kv["tool"] != tc.name || l.kv["panic_type"] != tc.typ || l.level != "error" {
			t.Fatalf("%s: %+v", tc.name, l.kv)
		}
		stack, _ := l.kv["stack"].(string)
		if stack == "" || !strings.Contains(stack, tc.fn) {
			t.Fatalf("%s: stack %q lacks %s", tc.name, stack, tc.fn)
		}
		for _, line := range strings.Split(stack, "\n") {
			if !stackLine.MatchString(line) {
				t.Fatalf("%s: bad stack line %q", tc.name, line)
			}
		}
	}
	text := c.log.text()
	for _, bad := range []string{"MARKER-q7z1", "987654", "f1206", "0xf1206"} {
		if strings.Contains(text, bad) {
			t.Fatalf("log holds %q: %s", bad, text)
		}
	}
}

type bigIn struct {
	N int `json:"n"`
}

type bigOut struct {
	Data string `json:"data"`
}

func bigTool() Tool {
	return NewTool(Spec{Name: "big", Title: "Big", Description: "Returns n bytes", ReadOnly: true},
		func(ctx context.Context, in bigIn) (bigOut, error) {
			return bigOut{Data: strings.Repeat("a", in.N)}, nil
		})
}

func TestM8ResultSize(t *testing.T) {
	c := newConnector(t, bigTool())
	r := decodeCall(t, c.post("user-1", toolCall("big", `{"n":262133}`)))
	if r.IsError || len(r.Structured) != 262144 {
		t.Fatalf("at cap: isError %v, structured %d", r.IsError, len(r.Structured))
	}
	r = decodeCall(t, c.post("user-1", toolCall("big", `{"n":262134}`)))
	if !r.IsError || r.Text != "result too large" || len(r.Structured) != 0 {
		t.Fatalf("over cap: %+v", r)
	}
	lines := c.log.find("tool call")
	if len(lines) != 2 || lines[1].kv["outcome"] != "result too large" || lines[1].level != "error" {
		t.Fatalf("log: %s", c.log.text())
	}
}

func TestToolCallLogLine(t *testing.T) {
	c := newConnector(t, echoTool())
	req := mcpRequest(c.token("user-1"), toolCall("echo", `{"text":"hi","nested":{"flag":true}}`))
	req.Header.Set("X-Request-Id", "req-1")
	w := httptest.NewRecorder()
	pkghttp.RequestID(c.h).ServeHTTP(w, req)
	if r := decodeCall(t, w); r.IsError {
		t.Fatalf("call: %+v", r)
	}
	l := onlyLine(t, c)
	if l.level != "info" || len(l.kv) != 5 || l.kv["tool"] != "echo" || l.kv["subject"] != "user-1" ||
		l.kv["outcome"] != "ok" || l.kv["request_id"] != "req-1" {
		t.Fatalf("line = %+v", l)
	}
	if _, ok := l.kv["duration_ms"].(int64); !ok {
		t.Fatalf("duration_ms = %#v", l.kv["duration_ms"])
	}
}

func TestInvalidArgumentsLogged(t *testing.T) {
	c := newConnector(t, echoTool())
	r := decodeCall(t, c.post("user-1", toolCall("echo", `{"bogus":1}`)))
	if !r.IsError {
		t.Fatalf("want error: %+v", r)
	}
	if l := onlyLine(t, c); l.kv["outcome"] != "invalid arguments" || l.level != "info" {
		t.Fatalf("line = %+v", l)
	}
}

type selfError struct{}

func (this *selfError) Error() string { return "self" }
func (this *selfError) Unwrap() error { return this }

type aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa struct{ next error }

func (this *aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa) Error() string {
	return "long"
}
func (this *aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa) Unwrap() error {
	return this.next
}

type ошибкаСОченьДлиннымИменемТипаКотороеНеУмещаетсяВШестьдесятЧетыреБайтаНикак struct{ next error }

func (this *ошибкаСОченьДлиннымИменемТипаКотороеНеУмещаетсяВШестьдесятЧетыреБайтаНикак) Error() string {
	return "long"
}
func (this *ошибкаСОченьДлиннымИменемТипаКотороеНеУмещаетсяВШестьдесятЧетыреБайтаНикак) Unwrap() error {
	return this.next
}

func TestErrorTypesBounds(t *testing.T) {
	var deep error = io.EOF
	for i := 0; i < 1000; i++ {
		deep = fmt.Errorf("w: %w", deep)
	}
	want := strings.Repeat("*fmt.wrapError, ", 7) + "*fmt.wrapError, ..."
	if got := errorTypes(deep); got != want {
		t.Fatalf("deep = %q", got)
	}

	want = strings.Repeat("*mcp.selfError, ", 7) + "*mcp.selfError, ..."
	if got := errorTypes(&selfError{}); got != want {
		t.Fatalf("self = %q", got)
	}

	if got := errorTypes(errors.Join(io.EOF, io.ErrUnexpectedEOF)); got != "*errors.joinError" {
		t.Fatalf("join = %q", got)
	}

	var ascii error = io.EOF
	for i := 0; i < 8; i++ {
		ascii = &aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa{next: ascii}
	}
	got := errorTypes(ascii)
	if len(got) != 512 || !strings.HasSuffix(got, "...") {
		t.Fatalf("ascii len %d: %q", len(got), got)
	}

	var wide error = io.EOF
	for i := 0; i < 8; i++ {
		wide = &ошибкаСОченьДлиннымИменемТипаКотороеНеУмещаетсяВШестьдесятЧетыреБайтаНикак{next: wide}
	}
	got = errorTypes(wide)
	if len(got) > 512 || !utf8.ValidString(got) || !strings.HasSuffix(got, "...") {
		t.Fatalf("wide len %d valid %v: %q", len(got), utf8.ValidString(got), got)
	}
}

type depthIn struct {
	Depth int `json:"depth"`
}

func recurse(n int) {
	if n == 0 {
		panic("deep")
	}
	recurse(n - 1)
	runtimeKeep++
}

var runtimeKeep int

func TestPanicStackDepth(t *testing.T) {
	c := newConnector(t, NewTool(Spec{Name: "deep", Title: "Deep", Description: "recurses", ReadOnly: true},
		func(ctx context.Context, in depthIn) (emptyOut, error) {
			recurse(in.Depth)
			return emptyOut{}, nil
		}))
	decodeCall(t, c.post("user-1", toolCall("deep", `{"depth":40}`)))
	l := onlyLine(t, c)
	stack, _ := l.kv["stack"].(string)
	if n := len(strings.Split(stack, "\n")); n != 32 {
		t.Fatalf("stack lines = %d: %s", n, stack)
	}
}

type nanOut struct {
	V float64 `json:"v"`
}

func TestOutMarshalFailure(t *testing.T) {
	c := newConnector(t, NewTool(Spec{Name: "nan", Title: "NaN", Description: "unmarshalable", ReadOnly: true},
		func(ctx context.Context, in msgIn) (nanOut, error) { return nanOut{V: math.NaN()}, nil }))
	w := c.post("user-1", toolCall("nan", `{"mode":""}`))
	r := decodeCall(t, w)
	if !r.IsError || r.Text != "internal error" || r.ErrCode != 0 || len(r.Structured) != 0 {
		t.Fatalf("result: %+v", r)
	}
	var raw map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if _, has := raw["result"].(map[string]any)["structuredContent"]; has {
		t.Fatalf("body has structuredContent: %s", w.Body.String())
	}
	l := onlyLine(t, c)
	if l.kv["outcome"] != "error" || l.kv["error_types"] != "*json.UnsupportedValueError" {
		t.Fatalf("line = %+v", l)
	}
}

type rfOut struct {
	V string `json:"v"`
}

func TestValueAndError(t *testing.T) {
	tool := NewTool(Spec{Name: "both", Title: "Both", Description: "value and error", ReadOnly: true},
		func(ctx context.Context, in msgIn) (rfOut, error) {
			if in.Mode == "caller" {
				return rfOut{"RFRESULT"}, Errorf("bad input")
			}
			return rfOut{"RFRESULT"}, errors.New("x")
		})
	c := newConnector(t, tool)
	for mode, want := range map[string]string{"caller": "bad input", "other": "internal error"} {
		w := c.post("user-1", toolCall("both", `{"mode":"`+mode+`"}`))
		r := decodeCall(t, w)
		if !r.IsError || r.Text != want || len(r.Structured) != 0 {
			t.Fatalf("%s: %+v", mode, r)
		}
		if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "RFRESULT") {
			t.Fatalf("%s: body %s", mode, w.Body.String())
		}
	}
}

func TestWrappedErrorf(t *testing.T) {
	c := newConnector(t, failTool("wrap", func(in msgIn) (emptyOut, error) {
		return emptyOut{}, fmt.Errorf("lookup RFINNER: %w", Errorf("trip not found"))
	}))
	r := decodeCall(t, c.post("user-1", toolCall("wrap", `{"mode":""}`)))
	if r.Text != "trip not found" || onlyLine(t, c).kv["outcome"] != "caller error" {
		t.Fatalf("result %+v, log %s", r, c.log.text())
	}
	if strings.Contains(c.log.text(), "RFINNER") {
		t.Fatalf("log holds wrapper text: %s", c.log.text())
	}
}

func TestErrorfCutAtRuneBoundary(t *testing.T) {
	c := newConnector(t, failTool("cutter", func(in msgIn) (emptyOut, error) {
		return emptyOut{}, Errorf("%s", strings.Repeat("a", 1023)+"é"+strings.Repeat("b", 100))
	}))
	r := decodeCall(t, c.post("user-1", toolCall("cutter", `{"mode":""}`)))
	if r.Text != strings.Repeat("a", 1023) || !utf8.ValidString(r.Text) {
		t.Fatalf("text len %d", len(r.Text))
	}
}

func TestSelfWrappingErrorReturns(t *testing.T) {
	c := newConnector(t, failTool("selfwrap", func(in msgIn) (emptyOut, error) {
		return emptyOut{}, &selfError{}
	}))
	done := make(chan callResult, 1)
	go func() { done <- decodeCall(t, c.post("user-1", toolCall("selfwrap", `{"mode":""}`))) }()
	select {
	case r := <-done:
		if !r.IsError || r.Text != "internal error" || onlyLine(t, c).kv["outcome"] != "error" {
			t.Fatalf("result %+v, log %s", r, c.log.text())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("call with a self-wrapping error did not return")
	}
}

func TestErrorfInJoin(t *testing.T) {
	c := newConnector(t, failTool("joined", func(in msgIn) (emptyOut, error) {
		return emptyOut{}, errors.Join(errors.New("a"), Errorf("trip not found"))
	}))
	r := decodeCall(t, c.post("user-1", toolCall("joined", `{"mode":""}`)))
	if r.Text != "trip not found" || onlyLine(t, c).kv["outcome"] != "caller error" {
		t.Fatalf("result %+v, log %s", r, c.log.text())
	}
}

func TestFindCallerErrorBudget(t *testing.T) {
	chain := func(depth int) error {
		err := Errorf("deep")
		for i := 0; i < depth; i++ {
			err = fmt.Errorf("w: %w", err)
		}
		return err
	}
	if findCallerError(chain(100)) != nil {
		t.Fatal("found a caller error past the budget")
	}
	if ce := findCallerError(chain(10)); ce == nil || ce.Error() != "deep" {
		t.Fatalf("depth 10: %v", ce)
	}
}

type bomb string

func (this *bomb) UnmarshalJSON([]byte) error { panic("decode bomb") }

type bombIn struct {
	Bomb bomb `json:"bomb"`
}

func TestDecodePanicRecovered(t *testing.T) {
	c := newConnector(t,
		NewTool(Spec{Name: "bomb", Title: "Bomb", Description: "panics while decoding", ReadOnly: true},
			func(ctx context.Context, in bombIn) (emptyOut, error) { return emptyOut{}, nil }),
		NewTool(Spec{Name: "fine", Title: "Fine", Description: "works", ReadOnly: true},
			func(ctx context.Context, in msgIn) (emptyOut, error) { return emptyOut{}, nil }))
	r := decodeCall(t, c.post("user-1", toolCall("bomb", `{"bomb":"x"}`)))
	if !r.IsError || r.Text != "internal error" || r.ErrCode != 0 {
		t.Fatalf("result: %+v", r)
	}
	l := onlyLine(t, c)
	if l.level != "error" || l.kv["outcome"] != "panic" || l.kv["panic_type"] != "string" {
		t.Fatalf("line = %+v", l)
	}
	if stack, _ := l.kv["stack"].(string); stack == "" {
		t.Fatalf("no stack: %+v", l)
	}
	if n := totalSlots(c); n != 0 {
		t.Fatalf("slots = %d", n)
	}
	if r := decodeCall(t, c.post("user-1", toolCall("fine", `{"mode":""}`))); r.IsError {
		t.Fatalf("following call: %+v", r)
	}
}

type countIn struct {
	N int `json:"n"`
}

func TestDecodeErrorAfterSchema(t *testing.T) {
	c := newConnector(t, NewTool(Spec{Name: "count", Title: "Count", Description: "takes an int", ReadOnly: true},
		func(ctx context.Context, in countIn) (emptyOut, error) { return emptyOut{}, nil }))
	r := decodeCall(t, c.post("user-1", toolCall("count", `{"n":3.0}`)))
	if !r.IsError || !strings.Contains(r.Text, "cannot unmarshal") || r.ErrCode != 0 {
		t.Fatalf("result: %+v", r)
	}
	l := onlyLine(t, c)
	if l.level != "info" || l.kv["outcome"] != "invalid arguments" {
		t.Fatalf("line = %+v", l)
	}
}

type panicOut struct{}

func (panicOut) MarshalJSON() ([]byte, error) { panic("marshal bomb") }

func TestOutMarshalJSONPanic(t *testing.T) {
	c := newConnector(t, NewTool(Spec{Name: "pm", Title: "PM", Description: "out panics", ReadOnly: true},
		func(ctx context.Context, in msgIn) (panicOut, error) { return panicOut{}, nil }))
	r := decodeCall(t, c.post("user-1", toolCall("pm", `{"mode":""}`)))
	if !r.IsError || r.Text != "internal error" {
		t.Fatalf("result: %+v", r)
	}
	if l := onlyLine(t, c); l.kv["outcome"] != "panic" {
		t.Fatalf("line = %+v", l)
	}
}
