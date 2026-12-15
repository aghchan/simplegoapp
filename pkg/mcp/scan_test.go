package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

type shapeIn struct {
	V any `json:"v"`
}

var shapeRuns atomic.Int32

// shapeTool takes any JSON under "v", so a test can build a body of any
// count and depth that reaches the handler.
func shapeTool() Tool {
	return NewTool(Spec{Name: "shape", Title: "Shape", Description: "takes any value", ReadOnly: true},
		func(ctx context.Context, in shapeIn) (emptyOut, error) {
			shapeRuns.Add(1)
			return emptyOut{}, nil
		})
}

func shapeConnector(t *testing.T) *connector {
	t.Helper()
	c := newConnector(t, shapeTool())
	if w := c.post("A", rpc("ping", "")); w.Code != 200 {
		t.Fatalf("priming the key set: %d", w.Code)
	}
	return c
}

// tokenCounts counts the values and the deepest level of a valid JSON text
// from json.Decoder.Token: keys are not values, and only objects and arrays
// add depth.
func tokenCounts(body []byte) (values, depth int, err error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	type level struct {
		object bool
		tokens int
	}
	var stack []level
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return values, depth, nil
		}
		if err != nil {
			return 0, 0, err
		}
		if d, ok := tok.(json.Delim); ok && (d == '}' || d == ']') {
			stack = stack[:len(stack)-1]
			continue
		}
		key := false
		if n := len(stack); n > 0 {
			key = stack[n-1].object && stack[n-1].tokens%2 == 0
			stack[n-1].tokens++
		}
		if !key {
			values++
		}
		if d, ok := tok.(json.Delim); ok {
			stack = append(stack, level{object: d == '{'})
			depth = max(depth, len(stack))
		}
	}
}

func nest(n int, inner string) string {
	return strings.Repeat("[", n) + inner + strings.Repeat("]", n)
}

func zeros(n int) string {
	return strings.TrimSuffix(strings.Repeat("0,", n), ",")
}

// fillTo replaces ZEROS in tmpl with enough zeros (at least one) to make the
// body exactly target values, and checks the count and depth against
// tokenCounts.
func fillTo(t *testing.T, target, wantDepth int, tmpl string) string {
	t.Helper()
	base, _, err := tokenCounts([]byte(strings.Replace(tmpl, "ZEROS", "0", 1)))
	if err != nil {
		t.Fatalf("template is not JSON: %v", err)
	}
	body := strings.Replace(tmpl, "ZEROS", zeros(target-base+1), 1)
	checkCounts(t, body, target, wantDepth)
	return body
}

func checkCounts(t *testing.T, body string, values, depth int) {
	t.Helper()
	n, d, err := tokenCounts([]byte(body))
	if err != nil || n != values || d != depth {
		t.Fatalf("body has %d values %d deep (%v), want %d and %d", n, d, err, values, depth)
	}
	if len(body) > capBytes {
		t.Fatalf("body is %d bytes", len(body))
	}
}

func shapeCall(v string) string { return toolCall("shape", `{"v":`+v+`}`) }

// reaches fails unless body runs the shape tool.
func reaches(t *testing.T, c *connector, body string) {
	t.Helper()
	before := shapeRuns.Load()
	w := c.post("A", body)
	if r := decodeCall(t, w); r.IsError || r.ErrCode != 0 || shapeRuns.Load() != before+1 {
		t.Fatalf("did not reach the handler: %+v, body %.200s", r, w.Body.String())
	}
	drained(t, c)
}

// refusedWith fails unless req gets the problem and runs no handler, logs no
// tool call and leaves no reader place held.
func refusedWith(t *testing.T, c *connector, req *http.Request, status int, code, detail string) {
	t.Helper()
	before, logged := shapeRuns.Load(), len(c.log.find("tool call"))
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, req)
	checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), status, code, detail)
	if shapeRuns.Load() != before || len(c.log.find("tool call")) != logged {
		t.Fatalf("the body reached a handler:\n%s", c.log.text())
	}
	drained(t, c)
}

func tooComplex(t *testing.T, c *connector, body string) {
	t.Helper()
	refusedWith(t, c, mcpRequest(c.token("A"), body), 413, "payload_too_large", "request body too complex")
}

func notOneValue(t *testing.T, c *connector, body string) {
	t.Helper()
	refusedWith(t, c, mcpRequest(c.token("A"), body), 400, "invalid", "request body is not one JSON value")
}

func batchRefused(t *testing.T, c *connector, body string) {
	t.Helper()
	refusedWith(t, c, mcpRequest(c.token("A"), body), 400, "invalid", "batches are not supported")
}

// sdk400 fails unless body gets the SDK's own plain 400.
func sdk400(t *testing.T, c *connector, body string) {
	t.Helper()
	w := c.post("A", body)
	if w.Code != 400 || w.Header().Get("Content-Type") == "application/problem+json" {
		t.Fatalf("got %d %s %.200s, want the SDK's 400", w.Code, w.Header().Get("Content-Type"), w.Body.String())
	}
	drained(t, c)
}

// pretty indents body with a space after each : and , and each value on its
// own line.
func pretty(t *testing.T, body string) string {
	t.Helper()
	var b bytes.Buffer
	if err := json.Indent(&b, []byte(body), "", "  "); err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(b.String(), ",\n", ", \n")
}

func TestM21ValueCap(t *testing.T) {
	c := shapeConnector(t)
	at := func(n int) string { return fillTo(t, n, 4, shapeCall(`[ZEROS]`)) }

	t.Run("8192 reaches, 8193 refused", func(t *testing.T) {
		reaches(t, c, at(8192))
		tooComplex(t, c, at(8193))
	})

	t.Run("extras in _meta", func(t *testing.T) {
		tmpl := rpc("tools/call", `{"name":"shape","arguments":{"v":0},"_meta":{"x":[ZEROS]}}`)
		reaches(t, c, fillTo(t, 8192, 4, tmpl))
		tooComplex(t, c, fillTo(t, 8193, 4, tmpl))
	})

	t.Run("87349 empty objects", func(t *testing.T) {
		body := shapeCall("[" + strings.TrimSuffix(strings.Repeat("{},", 87349), ",") + "]")
		checkCounts(t, body, 7+1+87349, 5)
		tooComplex(t, c, body)
	})

	t.Run("batches", func(t *testing.T) {
		two := "[" + shapeCall(`0`) + "," + shapeCall(`1`) + "]"
		batchRefused(t, c, two)
		batchRefused(t, c, "  \n "+two)
		batchRefused(t, c, " \t\r\n"+two)
		big := "[" + shapeCall(`0`) + "," + fillTo(t, 8193-1-8, 4, shapeCall(`[ZEROS]`)) + "]"
		checkCounts(t, big, 8193, 5)
		tooComplex(t, c, big)
	})

	t.Run("strings that look like structure", func(t *testing.T) {
		brackets := `"` + strings.Repeat("[", 40) + strings.Repeat("{", 40) + `"`
		body := fillTo(t, 8192, 32, shapeCall(`[`+brackets+`,{"[":0},`+nest(28, "")+`,ZEROS]`))
		if n, d, v := scan([]byte(body), math.MaxInt, math.MaxInt); n != 8192 || d != 32 || v != scanOK {
			t.Fatalf("scan = %d %d %d", n, d, v)
		}
		reaches(t, c, body)
	})

	t.Run("escaped backslash before the cap", func(t *testing.T) {
		deep := shapeCall(`["a\\",` + nest(29, "") + `]`)
		checkCounts(t, deep, 7+1+1+29, 33)
		tooComplex(t, c, deep)
		tooComplex(t, c, fillTo(t, 8193, 4, shapeCall(`["a\\",ZEROS]`)))
	})

	t.Run("escaped quotes are one value", func(t *testing.T) {
		reaches(t, c, fillTo(t, 8192, 4, shapeCall(`["a\"b","\u0022",ZEROS]`)))
	})

	t.Run("not JSON", func(t *testing.T) {
		tooComplex(t, c, strings.Repeat("[", 40))
		tooComplex(t, c, "]]]]"+strings.Repeat("[", 33))
		sdk400(t, c, `{"a":1,,,}`)
		sdk400(t, c, `{"jsonrpc":"2.0","id":1,"method":"ping`)
		sdk400(t, c, ``)
	})

	t.Run("text/plain", func(t *testing.T) {
		plain := func(body string) *http.Request {
			r := mcpRequest(c.token("A"), body)
			r.Header.Set("Content-Type", "text/plain")
			return r
		}
		refusedWith(t, c, plain(at(8193)), 413, "payload_too_large", "request body too complex")
		refusedWith(t, c, plain("["+shapeCall(`0`)+"]"), 400, "invalid", "batches are not supported")
		refusedWith(t, c, plain(shapeCall(`0`)+",,,"), 400, "invalid", "request body is not one JSON value")
		w := httptest.NewRecorder()
		c.h.ServeHTTP(w, plain(shapeCall(`0`)))
		if w.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("control: %d %s", w.Code, w.Body.String())
		}
		drained(t, c)
	})

	t.Run("bytes after the first value", func(t *testing.T) {
		call := shapeCall(`0`)
		for _, body := range []string{call + ",,,", call + call, call + "\n" + call, call + `{"a":1}`, `{}{}`} {
			notOneValue(t, c, body)
		}
		reaches(t, c, call+"  \n \n\t\r\n")
	})

	t.Run("whitespace", func(t *testing.T) {
		p := pretty(t, at(8192))
		if !strings.Contains(p, `": `) || !strings.Contains(p, ", \n") {
			t.Fatalf("not pretty: %.200s", p)
		}
		reaches(t, c, p)
		tooComplex(t, c, pretty(t, at(8193)))
		reaches(t, c, fillTo(t, 8192, 5, shapeCall(`[[ ],ZEROS]`)))
	})
}

func TestM22DepthCap(t *testing.T) {
	c := shapeConnector(t)
	t.Run("32 reaches", func(t *testing.T) {
		body := shapeCall(nest(29, ""))
		checkCounts(t, body, 7+29, 32)
		reaches(t, c, body)
		numbers := shapeCall(nest(29, "1,2.5,-3"))
		checkCounts(t, numbers, 7+29+3, 32)
		reaches(t, c, numbers)
	})
	t.Run("33 refused", func(t *testing.T) {
		body := shapeCall(nest(30, ""))
		checkCounts(t, body, 7+30, 33)
		tooComplex(t, c, body)
		tooComplex(t, c, shapeCall(nest(30, "1")))
	})
	t.Run("in _meta", func(t *testing.T) {
		meta := func(n int) string {
			return rpc("tools/call", `{"name":"shape","arguments":{"v":0},"_meta":{"x":`+nest(n, "")+`}}`)
		}
		checkCounts(t, meta(29), 9+29, 32)
		reaches(t, c, meta(29))
		checkCounts(t, meta(30), 9+30, 33)
		tooComplex(t, c, meta(30))
	})
}

// TestScanCloserEdges is plan Review Focus 1: closers around the first value.
func TestScanCloserEdges(t *testing.T) {
	for _, tc := range []struct {
		body          string
		values, depth int
		v             verdict
	}{
		{`{}]`, 1, 1, scanTrailing},
		{`]{}`, 1, 1, scanOK},
		{`"a""b"`, 1, 0, scanTrailing},
		{`1 2`, 1, 0, scanTrailing},
		{`]]]]` + strings.Repeat("[", 33), 33, 33, scanTooComplex},
		{`[]]`, 1, 1, scanTrailing},
		{` [ ] `, 1, 1, scanOK},
		{`{"a":{"b":[1]}}`, 4, 3, scanOK},
		{`{a:b}`, 3, 1, scanOK},
		{`"\\"`, 1, 0, scanOK},
		{`"\"" 1`, 1, 0, scanTrailing},
		{`"abc`, 1, 0, scanOK},
		{``, 0, 0, scanOK},
	} {
		if n, d, v := scan([]byte(tc.body), 8192, 32); n != tc.values || d != tc.depth || v != tc.v {
			t.Errorf("scan(%q) = %d %d %d, want %d %d %d", tc.body, n, d, v, tc.values, tc.depth, tc.v)
		}
	}

	c := shapeConnector(t)
	notOneValue(t, c, `{}]`)
	notOneValue(t, c, `"a""b"`)
	notOneValue(t, c, shapeCall(`0`)+`]`)
	sdk400(t, c, `]{}`)
	sdk400(t, c, `]`+shapeCall(`0`))
}

// TestM16BatchFreesPlace is M16's batch case: a slow batch is refused and
// frees its place.
func TestM16BatchFreesPlace(t *testing.T) {
	c := shapeConnector(t)
	srv := httptest.NewServer(c.h)
	t.Cleanup(srv.Close)
	w, resp := c.slowPost(t, srv, "A")
	eventually(t, "A to hold a place", func() bool { return readersHeld(c, "A") == 1 })
	finish(w, "["+shapeCall(`0`)+","+shapeCall(`1`)+"]")
	awaitProblem(t, resp, 400, "invalid", "batches are not supported")
	drained(t, c)
	if len(c.log.find("tool call")) != 0 {
		t.Fatalf("a call ran:\n%s", c.log.text())
	}
}

// TestM20Batch is M20's batch case: a batch with no MCP-Protocol-Version
// never reaches the SDK, so afterSDK and the decode never run.
func TestM20Batch(t *testing.T) {
	c := m20Connector(t, m20Tool())
	select {
	case <-m20Decoded:
	default:
	}
	tag, seen := atSDK(t, c)
	call := toolCall("m20", `{"probe":"x"}`)
	req := tag(mcpRequest(c.token("A"), "["+call+","+call+"]"))
	if req.Header.Get("MCP-Protocol-Version") != "" {
		t.Fatal("the batch carries MCP-Protocol-Version")
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, req)
	checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 400, "invalid", "batches are not supported")
	zeroed(t, c)
	select {
	case got := <-seen:
		t.Fatalf("afterSDK ran: %+v", got)
	case got := <-m20Decoded:
		t.Fatalf("a call was decoded: %+v", got)
	default:
	}
}

func TestScanAllocs(t *testing.T) {
	body := []byte(shapeCall(`["` + strings.Repeat(`\"`, (capBytes-200)/2) + `",` + nest(20, "1,2") + `]`))
	if len(body) > capBytes || len(body) < capBytes-200 {
		t.Fatalf("body is %d bytes", len(body))
	}
	if n := testing.AllocsPerRun(20, func() { scan(body, maxValues, maxDepth) }); n != 0 {
		t.Fatalf("scan allocates %v times", n)
	}
	full := []byte(strings.Repeat("[", capBytes))
	if n := testing.AllocsPerRun(5, func() { scan(full, math.MaxInt, math.MaxInt) }); n != 0 {
		t.Fatalf("scan with no caps allocates %v times", n)
	}
	if _, d, v := scan(full, math.MaxInt, math.MaxInt); d != capBytes || v != scanOK {
		t.Fatalf("full depth = %d %d", d, v)
	}
}

// scanSeeds is the table FuzzScanAgrees starts from.
func scanSeeds() []string {
	seeds := []string{
		``, ` `, `0`, `-1.5e3`, `true`, `null`, `""`, `"\\"`, `"\""`, `"\u0022"`, `"a\\\"b"`,
		`[]`, `[ ]`, `{}`, `{ }`, `[[]]`, `[{}]`, `{"a":1}`, `{"a":[1]}`, `{"[":"{"}`,
		`{"a":{"b":{"c":[1,2,{"d":null}]}}}`, `[1,"x",true,false,null,{},[]]`,
		`{"a":1}` + "\n", " \t\r\n[1]",
		`{}]`, `]{}`, `"a""b"`, `{"a":1,,,}`, `"abc`, strings.Repeat("[", 40),
		rpc("ping", ""), shapeCall(`["a\"b","\u0022","a\\",{"[":"[[{{"},` + nest(10, "1") + `]`),
		"[" + shapeCall(`0`) + "," + shapeCall(`1`) + "]",
	}
	return seeds
}

func TestScanAgreesTable(t *testing.T) {
	for _, s := range scanSeeds() {
		checkAgrees(t, []byte(s))
	}
}

func checkAgrees(t *testing.T, body []byte) {
	t.Helper()
	if !json.Valid(body) {
		return
	}
	want, wantDepth, err := tokenCounts(body)
	if err != nil {
		t.Fatalf("tokenCounts(%q): %v", body, err)
	}
	if n, d, v := scan(body, math.MaxInt, math.MaxInt); n != want || d != wantDepth || v != scanOK {
		t.Fatalf("scan(%q) = %d %d %d, json %d %d", body, n, d, v, want, wantDepth)
	}
}

func FuzzScanAgrees(f *testing.F) {
	for _, s := range scanSeeds() {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		if len(body) > maxBodyBytes {
			return
		}
		checkAgrees(t, body)
		scan(body, maxValues, maxDepth)
	})
}
