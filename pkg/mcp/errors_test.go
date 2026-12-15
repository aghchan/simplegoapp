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
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/mcp/internal/shape"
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
	panics := c.log.find("tool panic")
	if len(panics) != len(cases) {
		t.Fatalf("panic lines = %d: %s", len(panics), c.log.text())
	}
	for _, l := range c.log.find("tool call") {
		if l.kv["tool"] != "echo" {
			t.Fatalf("tool call line for a panicking call: %+v", l.kv)
		}
	}
	for i, tc := range cases {
		l := panics[i]
		if l.kv["tool"] != tc.name || l.kv["subject"] != "user-1" || l.kv["outcome"] != "panic" ||
			l.kv["panic_type"] != tc.typ || l.level != "error" || len(l.kv) != 7 {
			t.Fatalf("%s: %+v", tc.name, l.kv)
		}
		if d, ok := l.kv["duration_ms"].(int64); !ok || d < 0 {
			t.Fatalf("%s: duration_ms = %#v", tc.name, l.kv["duration_ms"])
		}
		if _, ok := l.kv["request_id"]; !ok {
			t.Fatalf("%s: no request_id key: %+v", tc.name, l.kv)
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
	l := onlyPanic(t, c)
	stack, _ := l.kv["stack"].(string)
	if n := len(strings.Split(stack, "\n")); n != 32 {
		t.Fatalf("stack lines = %d: %s", n, stack)
	}
}

type nanOut struct {
	V float64 `json:"v"`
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

func TestM17DecodePanic(t *testing.T) {
	c := newConnector(t,
		NewTool(Spec{Name: "bomb", Title: "Bomb", Description: "panics while decoding", ReadOnly: true},
			func(ctx context.Context, in bombIn) (emptyOut, error) { return emptyOut{}, nil }),
		NewTool(Spec{Name: "fine", Title: "Fine", Description: "works", ReadOnly: true},
			func(ctx context.Context, in msgIn) (emptyOut, error) { return emptyOut{}, nil }))
	r := decodeCall(t, c.post("user-1", toolCall("bomb", `{"bomb":"x"}`)))
	if !r.IsError || r.Text != "internal error" || r.ErrCode != 0 {
		t.Fatalf("result: %+v", r)
	}
	l := onlyPanic(t, c)
	if l.level != "error" || l.kv["tool"] != "bomb" || l.kv["outcome"] != "panic" || l.kv["panic_type"] != "string" {
		t.Fatalf("line = %+v", l)
	}
	if stack, _ := l.kv["stack"].(string); stack == "" {
		t.Fatalf("no stack: %+v", l)
	}
	if n := len(c.log.find("tool call")); n != 0 {
		t.Fatalf("tool call lines = %d: %s", n, c.log.text())
	}
	if n := totalSlots(c); n != 0 {
		t.Fatalf("slots = %d", n)
	}
	if r := decodeCall(t, c.post("user-1", toolCall("fine", `{"mode":""}`))); r.IsError {
		t.Fatalf("following call: %+v", r)
	}
	if strings.Contains(c.log.text(), "decode bomb") {
		t.Fatalf("log holds the panic value: %s", c.log.text())
	}
}

// onlyPanic is the one tool panic line.
func onlyPanic(t *testing.T, c *connector) logLine {
	t.Helper()
	lines := c.log.find("tool panic")
	if len(lines) != 1 {
		t.Fatalf("tool panic lines = %d: %s", len(lines), c.log.text())
	}
	return lines[0]
}

type countIn struct {
	N int `json:"n"`
}

type panicOut struct{}

func (panicOut) MarshalJSON() ([]byte, error) { panic("marshal bomb") }

type errOut struct{}

func (errOut) MarshalJSON() ([]byte, error) { return nil, errors.New("MARKER-m19e") }

func TestM19OutMarshal(t *testing.T) {
	c := newConnector(t,
		NewTool(Spec{Name: "pm", Title: "PM", Description: "out panics", ReadOnly: true},
			func(ctx context.Context, in msgIn) (panicOut, error) { return panicOut{}, nil }),
		NewTool(Spec{Name: "nan", Title: "NaN", Description: "unmarshalable", ReadOnly: true},
			func(ctx context.Context, in msgIn) (nanOut, error) { return nanOut{V: math.NaN()}, nil }),
		NewTool(Spec{Name: "me", Title: "ME", Description: "out errors", ReadOnly: true},
			func(ctx context.Context, in msgIn) (errOut, error) { return errOut{}, nil }))
	call := func(name string) string {
		w := c.post("user-1", toolCall(name, `{"mode":""}`))
		r := decodeCall(t, w)
		if !r.IsError || r.Text != "internal error" || r.ErrCode != 0 || len(r.Structured) != 0 {
			t.Fatalf("%s: result: %+v", name, r)
		}
		var raw map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		if _, has := raw["result"].(map[string]any)["structuredContent"]; has {
			t.Fatalf("%s: body has structuredContent: %s", name, w.Body.String())
		}
		if n := totalSlots(c); n != 0 {
			t.Fatalf("%s: slots = %d", name, n)
		}
		return w.Body.String()
	}

	call("pm")
	if l := onlyPanic(t, c); l.level != "error" || l.kv["tool"] != "pm" || l.kv["outcome"] != "panic" || l.kv["panic_type"] != "string" {
		t.Fatalf("pm: line = %+v", l)
	}
	if n := len(c.log.find("tool call")); n != 0 {
		t.Fatalf("pm: tool call lines = %d: %s", n, c.log.text())
	}

	call("nan")
	if l := onlyLine(t, c); l.level != "error" || l.kv["outcome"] != "error" || l.kv["error_types"] != "*json.UnsupportedValueError" {
		t.Fatalf("nan: line = %+v", l)
	}

	body := call("me")
	lines := c.log.find("tool call")
	if len(lines) != 2 {
		t.Fatalf("me: tool call lines = %d: %s", len(lines), c.log.text())
	}
	l := lines[1]
	types, _ := l.kv["error_types"].(string)
	if l.level != "error" || l.kv["tool"] != "me" || l.kv["outcome"] != "error" || !strings.HasPrefix(types, "*json.MarshalerError") {
		t.Fatalf("me: line = %+v", l)
	}
	if strings.Contains(body, "MARKER-m19e") || strings.Contains(c.log.text(), "MARKER-m19e") {
		t.Fatalf("marker leaked: body %s\nlog %s", body, c.log.text())
	}
}

var m18Runs atomic.Int32

func m18Tool[In any](name string) Tool {
	return NewTool(Spec{Name: name, Title: name, Description: "decode texts", ReadOnly: true},
		func(ctx context.Context, in In) (emptyOut, error) {
			m18Runs.Add(1)
			return emptyOut{}, nil
		})
}

type stopIn struct {
	Stop struct {
		Kind int `json:"kind"`
	} `json:"stop"`
}

type itemsIn struct {
	Items []struct {
		N uint8   `json:"n"`
		M *uint64 `json:"m"`
	} `json:"items"`
}

// dateArg's UnmarshalJSON fails as its value asks: "short" and "long" with
// mcp.Errorf, "plain" with errors.New quoting a marker.
type dateArg string

func (this *dateArg) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	switch s {
	case "short":
		return Errorf("bad date")
	case "long":
		return Errorf("%s", padded("M18LONG", 1500))
	case "plain":
		return errors.New("MARKER-m18p " + s)
	}
	*this = dateArg(s)
	return nil
}

type dateIn struct {
	Date dateArg `json:"date"`
}

type floatIn struct {
	F float32 `json:"f"`
}

type FunBase struct {
	ID int `json:"id"`
}

type funIn struct {
	FunBase
}

// fiveString fails as decoding 5 into a string does.
type fiveString struct{}

func (this *fiveString) UnmarshalJSON([]byte) error {
	var s string
	return json.Unmarshal([]byte("5"), &s)
}

type fiveIn struct {
	D fiveString `json:"d"`
}

// selfTypeErrIn decodes itself and fails with a field-less type error.
type selfTypeErrIn struct {
	X int `json:"x"`
}

func (this *selfTypeErrIn) UnmarshalJSON([]byte) error {
	return &json.UnmarshalTypeError{Value: "number", Type: reflect.TypeFor[int]()}
}

func TestM18DecodeTexts(t *testing.T) {
	const marker = "918273"
	long := marker + strings.Repeat("7", 2000-len(marker))
	c := newConnector(t,
		m18Tool[countIn]("count"), m18Tool[stopIn]("stop"), m18Tool[itemsIn]("items"),
		m18Tool[dateIn]("date"), m18Tool[floatIn]("float"), m18Tool[funIn]("fun"),
		m18Tool[fiveIn]("five"), m18Tool[selfTypeErrIn]("self"))
	m18Runs.Store(0)
	cases := []struct{ tool, args, want string }{
		{"count", `{"n":3.0}`, "invalid arguments: n must be an integer"},
		{"stop", `{"stop":{"kind":3.0}}`, "invalid arguments: stop.kind must be an integer"},
		// M18 names {"items":[{"n":300}]}; jsonschema-go v0.4.3 gives a uint8
		// maximum 255, so 300 is a schema refusal. 1e2 passes the schema.
		{"items", `{"items":[{"n":1e2}]}`, "invalid arguments: items.n must be an integer"},
		// Out of the Go type's range and inside the schema: uint64 has no maximum.
		{"items", `{"items":[{"n":1,"m":18446744073709551616}]}`, "invalid arguments: items.m must be an integer"},
		{"date", `{"date":"short"}`, "bad date"},
		{"date", `{"date":"long"}`, padded("M18LONG", 1500)[:1024]},
		{"date", `{"date":"plain"}`, "invalid arguments"},
		{"float", `{"f":1e39}`, "invalid arguments: f must be a number"},
		{"fun", `{"id":3.0}`, "invalid arguments: FunBase.id must be an integer"},
		{"five", `{"d":{}}`, "invalid arguments: d must be a string"},
		{"self", `{"x":1}`, "invalid arguments"},
		{"count", `{"n":1e400}`, "invalid arguments"},
		{"count", `{"n":` + long + `}`, "invalid arguments"},
	}
	var texts strings.Builder
	for i, tc := range cases {
		r := decodeCall(t, c.post("user-1", toolCall(tc.tool, tc.args)))
		if !r.IsError || r.Text != tc.want || r.ErrCode != 0 {
			t.Fatalf("%s %s: result %+v, want %q", tc.tool, tc.args, r, tc.want)
		}
		texts.WriteString(r.Text + "\n")
		lines := c.log.find("tool call")
		if len(lines) != i+1 {
			t.Fatalf("%s %s: tool call lines = %d: %s", tc.tool, tc.args, len(lines), c.log.text())
		}
		if l := lines[i]; l.level != "info" || l.kv["tool"] != tc.tool || l.kv["outcome"] != "invalid arguments" || len(l.kv) != 5 {
			t.Fatalf("%s %s: line = %+v", tc.tool, tc.args, l)
		}
	}
	all := texts.String() + c.log.text()
	for _, bad := range []string{"cannot unmarshal", "3.0", "1e2", "18446744073709551616", "1e39", "1e400", marker, "MARKER-m18p",
		"uint8", "float32", "float64", "mcp.", "json.", "Go value"} {
		if strings.Contains(all, bad) {
			t.Fatalf("text or log holds %q:\n%s", bad, all)
		}
	}
	if n := m18Runs.Load(); n != 0 {
		t.Fatalf("handler ran %d times", n)
	}
	if n := totalSlots(c); n != 0 {
		t.Fatalf("slots = %d", n)
	}
}

type intIn struct {
	N int `json:"n"`
}

type uint8In struct {
	N uint8 `json:"n"`
}

type int64In struct {
	N int64 `json:"n"`
}

// TestM18IntegerShapedNumbers: numbers the schema's integer accepts that the
// Go decode refuses (plan Review Focus 4).
func TestM18IntegerShapedNumbers(t *testing.T) {
	c := newConnector(t, m18Tool[intIn]("n_int"), m18Tool[uint8In]("n_uint8"), m18Tool[int64In]("n_int64"))
	m18Runs.Store(0)
	cases := []struct{ tool, literal string }{
		{"n_int", "1e2"},
		{"n_int", "9223372036854775808"},
		// jsonschema-go v0.4.3 bounds a uint8 to 0..255, so -1 and
		// 9223372036854775808 are schema refusals for it, never decode ones.
		{"n_uint8", "1e2"},
		{"n_int64", "1e2"},
		{"n_int64", "9223372036854775808"},
	}
	for _, tc := range cases {
		r := decodeCall(t, c.post("alice", toolCall(tc.tool, `{"n":`+tc.literal+`}`)))
		if !r.IsError || r.Text != "invalid arguments: n must be an integer" {
			t.Fatalf("%s %s: %+v", tc.tool, tc.literal, r)
		}
		if strings.Contains(r.Text, tc.literal) || strings.Contains(c.log.text(), tc.literal) {
			t.Fatalf("%s %s: literal leaked: %q\n%s", tc.tool, tc.literal, r.Text, c.log.text())
		}
	}
	if lines := c.log.find("tool call"); len(lines) != len(cases) {
		t.Fatalf("tool call lines = %d", len(lines))
	}
	for _, l := range c.log.find("tool call") {
		if l.kv["outcome"] != "invalid arguments" {
			t.Fatalf("line = %+v", l)
		}
	}
	if n := m18Runs.Load(); n != 0 {
		t.Fatalf("handler ran %d times", n)
	}
	if n := totalSlots(c); n != 0 {
		t.Fatalf("slots = %d", n)
	}
}

func TestM18JSONType(t *testing.T) {
	cases := []struct {
		t    reflect.Type
		want string
	}{
		{reflect.TypeFor[int8](), "an integer"},
		{reflect.TypeFor[**uint](), "an integer"},
		{reflect.TypeFor[float64](), "a number"},
		{reflect.TypeFor[*string](), "a string"},
		{reflect.TypeFor[bool](), "a boolean"},
		{reflect.TypeFor[[]int](), "an array"},
		{reflect.TypeFor[[2]int](), "an array"},
		{reflect.TypeFor[map[string]int](), "an object"},
		{reflect.TypeFor[struct{}](), "an object"},
		{reflect.TypeFor[chan int](), ""},
		{reflect.TypeFor[any](), ""},
		{nil, ""},
	}
	for _, tc := range cases {
		got, ok := jsonType(tc.t)
		if got != tc.want || ok != (tc.want != "") {
			t.Fatalf("jsonType(%v) = %q, %v; want %q", tc.t, got, ok, tc.want)
		}
	}
	field := &json.UnmarshalTypeError{Field: "c", Type: reflect.TypeFor[chan int]()}
	if got := decodeText(fmt.Errorf("w: %w", field)); got != "invalid arguments" {
		t.Fatalf("no JSON type: %q", got)
	}
	both := errors.Join(Errorf("caller"), &json.UnmarshalTypeError{Field: "n", Type: reflect.TypeFor[int]()})
	if got := decodeText(both); got != "invalid arguments: n must be an integer" {
		t.Fatalf("type error before caller error: %q", got)
	}
}

// TestSchemaRefusalCut: a schema refusal that echoes a huge offending value is
// cut at 1 KiB, so its whole answer stays small.
func TestSchemaRefusalCut(t *testing.T) {
	c := newConnector(t, echoTool())
	body := toolCall("echo", `{"text":"x","nested":{"flag":true},"`+strings.Repeat("<", 200000)+`":1}`)
	if len(body) > maxBodyBytes {
		t.Fatalf("body is %d bytes, over the body limit", len(body))
	}
	before := echoRuns.Load()
	w := c.post("A", body)
	if n := w.Body.Len(); n >= 16*1024 {
		t.Fatalf("answer is %d bytes", n)
	}
	r := decodeCall(t, w)
	if !r.IsError || r.Text == "" || len(r.Text) > 1024 {
		t.Fatalf("isError %v, text %d bytes: %.200q", r.IsError, len(r.Text), r.Text)
	}
	if echoRuns.Load() != before {
		t.Fatal("handler ran")
	}
	if l := onlyLine(t, c); l.kv["outcome"] != "invalid arguments" {
		t.Fatalf("line = %+v", l)
	}
}

// TestSchemaRefusalShortUnchanged: a short schema refusal sends the
// validator's message as it is, runs no handler and takes no slot.
func TestSchemaRefusalShortUnchanged(t *testing.T) {
	c := newConnector(t, echoTool())
	args := `{"nested":{"flag":true}}`
	_, resolved, err := shape.Check("echo", reflect.TypeOf(echoIn{}))
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal([]byte(args), &v); err != nil {
		t.Fatal(err)
	}
	verr := resolved.Validate(&v)
	if verr == nil {
		t.Fatal("arguments pass the schema")
	}
	before := echoRuns.Load()
	r := decodeCall(t, c.post("A", toolCall("echo", args)))
	if !r.IsError || r.Text != verr.Error() {
		t.Fatalf("got %+v, want text %q", r, verr.Error())
	}
	if echoRuns.Load() != before {
		t.Fatal("handler ran")
	}
	if slots, by, _, _ := c.inner.limits.snapshot(); slots != 0 || len(by) != 0 {
		t.Fatalf("slots = %d %v", slots, by)
	}
	if l := onlyLine(t, c); l.kv["outcome"] != "invalid arguments" {
		t.Fatalf("line = %+v", l)
	}
}
