package mcptest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/mcp/internal/shape"
	"github.com/aghchan/simplegoapp/pkg/mcp/internal/wire"
)

// fakeTB records the first Fatalf and ends the goroutine Heaviest runs on,
// as testing.T's own Fatalf does.
type fakeTB struct {
	testing.TB
	failure string
}

func (this *fakeTB) Fatalf(format string, args ...any) {
	this.failure = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// heaviest runs Heaviest on its own goroutine behind a fakeTB and returns its
// bodies, or the message it failed with.
func heaviest[In any](t *testing.T, tool string) (args []Args, failure string) {
	t.Helper()
	tb := &fakeTB{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		args = Heaviest[In](tb, tool)
	}()
	<-done
	return args, tb.failure
}

// bodies runs Heaviest on In for tool t, fails on a failure, and checks every
// body against the caps, the schema and the decode into In.
func bodies[In any](t *testing.T) []Args {
	t.Helper()
	args, failure := heaviest[In](t, "t")
	if failure != "" {
		t.Fatalf("Heaviest failed: %s", failure)
	}
	if len(args) == 0 {
		t.Fatal("Heaviest built no body")
	}
	_, resolved, err := shape.Check("t", reflect.TypeFor[In]())
	if err != nil {
		t.Fatalf("shape.Check: %v", err)
	}
	for _, a := range args {
		if a.Tool != "t" {
			t.Fatalf("Tool = %q, want t", a.Tool)
		}
		request := wire.ToolCall("t", string(a.Body))
		values, depth := tokenCounts(t, request)
		if len(request) > 262144 || values > 8192 || depth > 32 {
			t.Fatalf("%s %s: %d bytes, %d values, %d deep: over a cap", a.Rule, a.Path, len(request), values, depth)
		}
		var v any
		if err := json.Unmarshal(a.Body, &v); err != nil {
			t.Fatalf("%s %s: not JSON: %v", a.Rule, a.Path, err)
		}
		if err := resolved.Validate(v); err != nil {
			t.Fatalf("%s %s: fails the schema: %v", a.Rule, a.Path, err)
		}
		dec := json.NewDecoder(bytes.NewReader(a.Body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(new(In)); err != nil {
			t.Fatalf("%s %s: does not decode into In: %v", a.Rule, a.Path, err)
		}
	}
	return args
}

// tokenCounts counts a request body's JSON values (an object's keys are not
// values) and its deepest level, by json.Decoder.Token, which the body scan
// agrees with on valid JSON (FuzzScanAgrees).
func tokenCounts(t *testing.T, body string) (values, depth int) {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(body))
	type level struct {
		object bool
		tokens int
	}
	var stack []level
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return values, depth
		}
		if err != nil {
			t.Fatalf("counting values: %v", err)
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

// one is the only body; it fails the test on any other count.
func one(t *testing.T, args []Args) Args {
	t.Helper()
	if len(args) != 1 {
		t.Fatalf("got %d bodies, want 1: %v", len(args), rules(args))
	}
	return args[0]
}

func rules(args []Args) []string {
	var out []string
	for _, a := range args {
		out = append(out, a.Rule+" "+a.Path)
	}
	return out
}

// filled checks a values body is prefix, then n copies of elem joined by
// commas, then suffix, and returns n.
func filled(t *testing.T, a Args, prefix, elem, suffix string) int {
	t.Helper()
	body := string(a.Body)
	if !strings.HasPrefix(body, prefix) || !strings.HasSuffix(body, suffix) {
		t.Fatalf("body %.80s… does not open with %s and close with %s", body, prefix, suffix)
	}
	inner := body[len(prefix) : len(body)-len(suffix)]
	n := strings.Count(inner, elem)
	if inner != strings.TrimSuffix(strings.Repeat(elem+",", n), ",") {
		t.Fatalf("body is not %s %s… %s", prefix, elem, suffix)
	}
	return n
}

// keyed checks a values body's map is prefix, then entries "<key>":elem with
// distinct keys of one length, then suffix, and returns the entry count and
// the key length.
func keyed(t *testing.T, a Args, prefix, elem, suffix string) (n, length int) {
	t.Helper()
	body := string(a.Body)
	if !strings.HasPrefix(body, prefix) || !strings.HasSuffix(body, suffix) {
		t.Fatalf("body %.80s… does not open with %s and close with %s", body, prefix, suffix)
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body[len(prefix)-1:len(body)-len(suffix)+1]), &entries); err != nil {
		t.Fatalf("map: %v", err)
	}
	inner := body[len(prefix) : len(body)-len(suffix)]
	if written := strings.Count(inner, `":`+elem); written != len(entries) {
		t.Fatalf("keys are not distinct: %d entries written, %d kept", written, len(entries))
	}
	for k, v := range entries {
		if length == 0 {
			length = len(k)
		}
		if len(k) != length {
			t.Fatalf("keys of lengths %d and %d", length, len(k))
		}
		if string(v) != elem {
			t.Fatalf("entry %s is %s, want %s", k, v, elem)
		}
	}
	return len(entries), length
}

// within checks the body is at most 256 KiB and that keys one byte longer
// would pass it.
func within(t *testing.T, a Args, n int) {
	t.Helper()
	size := len(wire.ToolCall("t", string(a.Body)))
	if size > 262144 || size+n <= 262144 {
		t.Fatalf("request body %d bytes, %d keys: not within one key-length step of 262,144", size, n)
	}
}

func values(t *testing.T, a Args) int {
	t.Helper()
	n, _ := tokenCounts(t, wire.ToolCall("t", string(a.Body)))
	return n
}

// stop is Scaling "Memory"'s itinerary stop: 24 optional fields, 320 bytes.
type stop struct {
	Name     string `json:"name,omitempty"`
	Code     string `json:"code,omitempty"`
	Address  string `json:"address,omitempty"`
	City     string `json:"city,omitempty"`
	Region   string `json:"region,omitempty"`
	Country  string `json:"country,omitempty"`
	Postal   string `json:"postal,omitempty"`
	Phone    string `json:"phone,omitempty"`
	Email    string `json:"email,omitempty"`
	Website  string `json:"website,omitempty"`
	Notes    string `json:"notes,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Status   string `json:"status,omitempty"`
	Carrier  string `json:"carrier,omitempty"`
	Gate     string `json:"gate,omitempty"`
	Terminal string `json:"terminal,omitempty"`
	Arrive   int64  `json:"arrive,omitempty"`
	Depart   int64  `json:"depart,omitempty"`
	Lat      int64  `json:"lat,omitempty"`
	Lon      int64  `json:"lon,omitempty"`
	Order    int64  `json:"order,omitempty"`
	Duration int64  `json:"duration,omitempty"`
	Price    int64  `json:"price,omitempty"`
	Seats    int64  `json:"seats,omitempty"`
}

type stopsIn struct {
	Stops []stop `json:"stops"`
}

// counted is the stop with one required int field.
type counted struct {
	N int `json:"n"`
	stop
}

type countedIn struct {
	Stops []counted `json:"stops"`
}

type stopsAndIntsIn struct {
	Stops []stop `json:"stops"`
	Ns    []int  `json:"ns"`
}

type stopMapIn struct {
	Stops map[string]stop `json:"stops"`
}

type idsFlagsIn struct {
	IDs   []int64         `json:"ids,omitempty"`
	Flags map[string]bool `json:"flags,omitempty"`
}

type manyIn struct {
	S01, S02, S03, S04, S05, S06, S07, S08, S09, S10, S11 []int
	S12, S13, S14, S15, S16, S17, S18, S19, S20, S21, S22 []int
	S23, S24, S25, S26, S27, S28, S29, S30, S31, S32, S33 []int
}

type addrKeyIn struct {
	M map[netip.Addr]bool `json:"m,omitempty"`
}

type timesIn struct {
	At []time.Time `json:"at,omitempty"`
}

type timeIn struct {
	At time.Time `json:"at"`
}

type row struct {
	When time.Time `json:"when"`
}

type rowsIn struct {
	Rows []row `json:"rows"`
}

type timeMapIn struct {
	M map[string]time.Time `json:"m,omitempty"`
}

type timeArrayIn struct {
	A [2]time.Time `json:"a"`
}

type timePointersIn struct {
	P []*time.Time `json:"p,omitempty"`
}

type timeArraysIn struct {
	X [][2]time.Time `json:"x,omitempty"`
}

type timeArrayMapIn struct {
	M map[string][2]time.Time `json:"m,omitempty"`
}

type timeGridIn struct {
	A [2][2]time.Time `json:"a"`
}

// K is a string key type that declares only a pointer-receiver
// UnmarshalJSON, which encoding/json never calls for a key.
type K string

func (this *K) UnmarshalJSON([]byte) error { return errors.New("K decodes keys only from their text") }

type keyIn struct {
	M map[K]bool `json:"m,omitempty"`
}

type optionalTimeIn struct {
	At   *time.Time `json:"at"`
	Name string     `json:"name"`
}

type stringIn struct {
	S string `json:"s"`
}

type arrayIn struct {
	A [1]struct {
		S []int `json:"s"`
	} `json:"a"`
}

type optionalArrayIn struct {
	A [1]struct {
		S []int `json:"s"`
	} `json:"a,omitempty"`
}

type mapIntIn struct {
	M map[int]string
}

// D decodes itself; embedding it makes its method promoted only.
type D struct {
	X int `json:"x"`
}

func (this *D) UnmarshalJSON([]byte) error { return nil }

type embedsDIn struct {
	D
	Name string `json:"name"`
}

type plainIn struct {
	N int  `json:"n"`
	B bool `json:"b"`
	P *int `json:"p"`
}

type inner struct {
	A int  `json:"a"`
	B *int `json:"b"`
	C int  `json:"c,omitempty"`
}

type nestedIn struct {
	Inner inner `json:"inner"`
	X     *int  `json:"x"`
}

// deep32In's slice sits at level 32 of the request (the arguments object is
// level 3, each array one more); deep33In's at level 33.
type deep32In struct {
	X [1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][]int `json:"x,omitempty"`
}

type deep33In struct {
	X [1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][]int `json:"x,omitempty"`
}

// structDeep32In's slice of objects sits at level 31, its elements at 32;
// structDeep33In's one level further.
type structDeep32In struct {
	X [1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][]struct{} `json:"x,omitempty"`
}

type structDeep33In struct {
	X [1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][]struct{} `json:"x,omitempty"`
}

// nestedDeep32In's outer slice sits at level 31 and its inner one at 32;
// nestedDeep33In's one level further, the outer's [] element at 33.
type nestedDeep32In struct {
	X [1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][][]int `json:"x,omitempty"`
}

type nestedDeep33In struct {
	X [1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][1][][]int `json:"x,omitempty"`
}

type mapValueIn struct {
	M map[string]struct {
		S []int `json:"s"`
	} `json:"m"`
}

func TestH1Heaviest(t *testing.T) {
	t.Run("stop slice fills {} to 8,192 values", func(t *testing.T) {
		if size, fields := reflect.TypeFor[stop]().Size(), reflect.TypeFor[stop]().NumField(); size != 320 || fields != 24 {
			t.Fatalf("stop is %d bytes, %d fields; want 320, 24", size, fields)
		}
		a := one(t, bodies[stopsIn](t))
		if a.Rule != "values" || a.Path != "stops" {
			t.Fatalf("Rule %q Path %q, want values stops", a.Rule, a.Path)
		}
		n := filled(t, a, `{"stops":[`, `{}`, `]}`)
		size := len(wire.ToolCall("t", string(a.Body)))
		if values(t, a) != 8192 || size >= 262144 || n != 8184 {
			t.Fatalf("%d elements, %d values, %d bytes; want 8,184, 8,192, under 262,144", n, values(t, a), size)
		}
	})

	t.Run("one required int fills {\"n\":0}", func(t *testing.T) {
		a := one(t, bodies[countedIn](t))
		n := filled(t, a, `{"stops":[`, `{"n":0}`, `]}`)
		if v := values(t, a); v > 8192 || v+2 <= 8192 || n != 4092 {
			t.Fatalf("%d elements, %d values; want as many as 8,192 values allow", n, v)
		}
	})

	t.Run("stop slice beside int slice gives two bodies", func(t *testing.T) {
		args := bodies[stopsAndIntsIn](t)
		if len(args) != 2 || args[0].Path != "stops" || args[1].Path != "ns" || args[0].Rule != "values" || args[1].Rule != "values" {
			t.Fatalf("bodies %v, want values stops, values ns", rules(args))
		}
		if n := filled(t, args[0], `{"stops":[`, `{}`, `],"ns":[]}`); n != 8183 || values(t, args[0]) != 8192 {
			t.Fatalf("stops: %d elements, %d values", n, values(t, args[0]))
		}
		if n := filled(t, args[1], `{"stops":[],"ns":[`, `0`, `]}`); n != 8183 || values(t, args[1]) != 8192 {
			t.Fatalf("ns: %d elements, %d values", n, values(t, args[1]))
		}
	})

	t.Run("stop map has distinct keys of one length", func(t *testing.T) {
		a := one(t, bodies[stopMapIn](t))
		if a.Rule != "values" || a.Path != "stops" {
			t.Fatalf("Rule %q Path %q", a.Rule, a.Path)
		}
		n, length := keyed(t, a, `{"stops":{`, `{}`, `}}`)
		if n != 8184 || values(t, a) != 8192 || length != 26 {
			t.Fatalf("%d entries, %d values, keys of %d bytes; want 8,184, 8,192, 26", n, values(t, a), length)
		}
		within(t, a, n)
	})

	t.Run("IDs and Flags", func(t *testing.T) {
		args := bodies[idsFlagsIn](t)
		if len(args) != 2 || args[0].Path != "ids" || args[1].Path != "flags" {
			t.Fatalf("bodies %v, want values ids, values flags", rules(args))
		}
		if n := filled(t, args[0], `{"ids":[`, `0`, `]}`); n != 8184 || values(t, args[0]) != 8192 {
			t.Fatalf("ids: %d elements, %d values", n, values(t, args[0]))
		}
		n, length := keyed(t, args[1], `{"flags":{`, `false`, `}}`)
		if n != 8184 || length != 23 {
			t.Fatalf("flags: %d entries, keys of %d bytes; want 8,184, 23", n, length)
		}
		within(t, args[1], n)
	})

	t.Run("33 slices", func(t *testing.T) {
		wantFailure[manyIn](t, "mcptest: tool t In has more than 32 slices and maps; pass the bodies for it as given")
	})

	holds := func(path, typ string) string {
		return "mcptest: tool t In " + path + " holds " + typ + ", which decodes itself; pass the bodies for it as given"
	}
	t.Run("decodes itself: map[netip.Addr]bool key", func(t *testing.T) { wantFailure[addrKeyIn](t, holds("m", "netip.Addr")) })
	t.Run("decodes itself: []time.Time", func(t *testing.T) { wantFailure[timesIn](t, holds("at", "time.Time")) })
	t.Run("decodes itself: required time.Time", func(t *testing.T) { wantFailure[timeIn](t, holds("at", "time.Time")) })
	t.Run("decodes itself: rows[0].when", func(t *testing.T) { wantFailure[rowsIn](t, holds("rows[0].when", "time.Time")) })
	t.Run("decodes itself: map[string]time.Time", func(t *testing.T) { wantFailure[timeMapIn](t, holds("m", "time.Time")) })
	t.Run("decodes itself: required [2]time.Time", func(t *testing.T) { wantFailure[timeArrayIn](t, holds("a", "time.Time")) })
	t.Run("decodes itself: []*time.Time", func(t *testing.T) { wantFailure[timePointersIn](t, holds("p", "time.Time")) })
	t.Run("decodes itself: [][2]time.Time", func(t *testing.T) { wantFailure[timeArraysIn](t, holds("x", "time.Time")) })
	t.Run("decodes itself: map[string][2]time.Time", func(t *testing.T) { wantFailure[timeArrayMapIn](t, holds("m", "time.Time")) })
	t.Run("decodes itself: required [2][2]time.Time", func(t *testing.T) { wantFailure[timeGridIn](t, holds("a", "time.Time")) })

	t.Run("key control: map[K]bool", func(t *testing.T) {
		a := one(t, bodies[keyIn](t))
		n, _ := keyed(t, a, `{"m":{`, `false`, `}}`)
		if a.Rule != "values" || a.Path != "m" || n != 8184 {
			t.Fatalf("Rule %q Path %q, %d entries", a.Rule, a.Path, n)
		}
		within(t, a, n)
	})

	t.Run("optional *time.Time is left out and nothing fails", func(t *testing.T) {
		a := one(t, bodies[optionalTimeIn](t))
		// The design's H1 bullet (lines 3690-3691) gives {"name":""} as the one
		// body; its rule (lines 605-617) fills the first string field and builds
		// the smallest value only for an In with neither, so the rule binds
		// (DESIGN GAP 5): one string body, F = 81 + len({"name":""}) = 92.
		want := `{"name":"` + strings.Repeat(`\"`, 131026) + `"}`
		if a.Rule != "string" || a.Path != "" || string(a.Body) != want {
			t.Fatalf("Rule %q Path %q, body of %d bytes; want string, no path, 131,026 quotes", a.Rule, a.Path, len(a.Body))
		}
		if size := len(wire.ToolCall("t", string(a.Body))); size != 262144 {
			t.Fatalf("request body %d bytes, want 262,144", size)
		}
	})

	t.Run("string fills with escaped quotes", func(t *testing.T) {
		a := one(t, bodies[stringIn](t))
		want := `{"s":"` + strings.Repeat(`\"`, 131027) + `"}`
		if a.Rule != "string" || a.Path != "" || string(a.Body) != want {
			t.Fatalf("Rule %q Path %q, body of %d bytes; want string, no path, 131,027 quotes", a.Rule, a.Path, len(a.Body))
		}
		if size := len(wire.ToolCall("t", string(a.Body))); size != 262143 {
			t.Fatalf("request body %d bytes, want 262,143", size)
		}
	})

	for name, check := range map[string]func(*testing.T) []Args{
		"required": bodies[arrayIn],
		"optional": bodies[optionalArrayIn],
	} {
		t.Run("slice in an array's element, "+name, func(t *testing.T) {
			a := one(t, check(t))
			if a.Rule != "values" || a.Path != "a[0].s" {
				t.Fatalf("Rule %q Path %q, want values a[0].s", a.Rule, a.Path)
			}
			n := filled(t, a, `{"a":[{"s":[`, `0`, `]}]}`)
			if n != 8182 || values(t, a) != 8192 {
				t.Fatalf("%d elements, %d values; want 8,182, 8,192", n, values(t, a))
			}
			var in arrayIn
			if err := json.Unmarshal(a.Body, &in); err != nil || len(in.A[0].S) != n {
				t.Fatalf("decoded %d elements (%v), want %d", len(in.A[0].S), err, n)
			}
		})
	}

	t.Run("Heaviest[int]", func(t *testing.T) { wantFailure[int](t, "app.MCP tool t In is not a struct") })

	t.Run("map[int]string has no schema", func(t *testing.T) {
		wantFailure[mapIntIn](t, "app.MCP tool t In has no JSON schema: ForType(mcptest.mapIntIn): unsupported map key type int")
	})

	t.Run("embedded D decodes itself", func(t *testing.T) {
		wantFailure[embedsDIn](t, "app.MCP tool t In embeds D in mcptest.embedsDIn, which decodes itself with UnmarshalJSON")
	})

	t.Run("neither a collection nor a string", func(t *testing.T) {
		a := one(t, bodies[plainIn](t))
		if a.Rule != "values" || a.Path != "" || string(a.Body) != `{"n":0,"b":false}` {
			t.Fatalf("Rule %q Path %q Body %s", a.Rule, a.Path, a.Body)
		}
	})

	t.Run("required nested struct", func(t *testing.T) {
		a := one(t, bodies[nestedIn](t))
		if string(a.Body) != `{"inner":{"a":0}}` {
			t.Fatalf("Body %s, want {\"inner\":{\"a\":0}}", a.Body)
		}
	})
}

// TestH1MapValuePath is Review Focus 5: a slice inside a map's value gets its
// own body, the outer map holding one entry under key 0.
func TestH1MapValuePath(t *testing.T) {
	args := bodies[mapValueIn](t)
	if len(args) != 2 || args[0].Path != "m" || args[1].Path != `m["0"].s` {
		t.Fatalf("bodies %v, want values m, values m[\"0\"].s", rules(args))
	}
	n, _ := keyed(t, args[0], `{"m":{`, `{"s":[]}`, `}}`)
	if n != 4092 || values(t, args[0]) != 8192 {
		t.Fatalf("m: %d entries, %d values; want 4,092, 8,192", n, values(t, args[0]))
	}
	within(t, args[0], n)
	if n := filled(t, args[1], `{"m":{"0":{"s":[`, `0`, `]}}}`); n != 8182 || values(t, args[1]) != 8192 {
		t.Fatalf("m[\"0\"].s: %d elements, %d values; want 8,182, 8,192", n, values(t, args[1]))
	}
}

// wantFailure checks Heaviest fails with exactly msg and builds no body.
func wantFailure[In any](t *testing.T, msg string) {
	t.Helper()
	args, failure := heaviest[In](t, "t")
	if failure != msg || args != nil {
		t.Fatalf("failure %q, %d bodies; want %q and none", failure, len(args), msg)
	}
}

// TestH1DepthCap pins "within the 32 levels": a collection is recorded only
// when its filled body is at most 32 levels deep, its element's own nesting
// counted; one level further it is not recorded, so an In with nothing else
// gets its smallest valid value.
func TestH1DepthCap(t *testing.T) {
	a := one(t, bodies[deep32In](t))
	if want := "x" + strings.Repeat("[0]", 28); a.Rule != "values" || a.Path != want {
		t.Fatalf("Rule %q Path %q, want values %s", a.Rule, a.Path, want)
	}
	if _, depth := tokenCounts(t, wire.ToolCall("t", string(a.Body))); depth != 32 {
		t.Fatalf("depth %d, want 32", depth)
	}
	if n := filled(t, a, `{"x":`+strings.Repeat("[", 29), `0`, strings.Repeat("]", 29)+`}`); n != 8192-6-1-29 || values(t, a) != 8192 {
		t.Fatalf("%d elements, %d values", n, values(t, a))
	}

	empty := func(args []Args) {
		t.Helper()
		a := one(t, args)
		if a.Rule != "values" || a.Path != "" || string(a.Body) != `{}` {
			t.Fatalf("Rule %q Path %q Body %s, want values, no path, {}", a.Rule, a.Path, a.Body)
		}
	}
	empty(bodies[deep33In](t))

	// An element that nests counts: the body's deepest level, not the
	// collection's own, is held to 32.
	a = one(t, bodies[structDeep32In](t))
	if want := "x" + strings.Repeat("[0]", 27); a.Path != want {
		t.Fatalf("Path %q, want %s", a.Path, want)
	}
	if _, depth := tokenCounts(t, wire.ToolCall("t", string(a.Body))); depth != 32 {
		t.Fatalf("depth %d, want 32", depth)
	}
	empty(bodies[structDeep33In](t))

	args := bodies[nestedDeep32In](t)
	outer := "x" + strings.Repeat("[0]", 27)
	if len(args) != 2 || args[0].Path != outer || args[1].Path != outer+"[0]" {
		t.Fatalf("bodies %v, want values %s and %s[0]", rules(args), outer, outer)
	}
	for _, a := range args {
		if _, depth := tokenCounts(t, wire.ToolCall("t", string(a.Body))); depth != 32 {
			t.Fatalf("%s: depth %d, want 32", a.Path, depth)
		}
	}
	empty(bodies[nestedDeep33In](t))
}
