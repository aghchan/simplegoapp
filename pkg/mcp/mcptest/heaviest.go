package mcptest

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/aghchan/simplegoapp/pkg/mcp/internal/shape"
	"github.com/aghchan/simplegoapp/pkg/mcp/internal/wire"
)

// Args is one request body a tool is measured with.
type Args struct {
	Tool string          // a tool's Spec.Name
	Rule string          // "values", "string" or "given": what built Body
	Path string          // for "values", the JSON path of the filled slice or map, e.g. a[0].s
	Body json.RawMessage // the tools/call arguments
}

// The connector's caps, in the request body wire.ToolCall builds.
const (
	maxBodyBytes   = 262144
	maxValues      = 8192
	maxDepth       = 32
	maxCollections = 32
	argsDepth      = 3 // the arguments object's level inside the envelope
)

// hole marks, in a body being built, where the rule's fill goes. It cannot
// appear in JSON, which escapes control bytes inside strings.
const hole = "\x00"

// Heaviest builds the heaviest bodies for the tool named tool, whose input is
// In, by the design's rule. It first runs startup's checks on In through
// shape.Check and fails t with startup's message on a mistake. Then:
//
//   - values: one body for every slice and map reached from In through
//     struct fields, pointers and arrays (at most 32), each filled with its
//     element's smallest valid value until the request body holds 8,192
//     values or one more element would pass 256 KiB; a map's keys are
//     zero-padded to the longest one length that keeps it within 256 KiB;
//   - string: the first string field, shallowest first, filled with as many
//     \" as fit in 256 KiB.
//
// An In with neither gets one values body, its smallest valid value. A type
// that decodes itself, wherever the rule would write a value of it, fails t:
// its bodies are the app's to pass as given.
func Heaviest[In any](t testing.TB, tool string) []Args {
	t.Helper()
	in := reflect.TypeFor[In]()
	schema, _, err := shape.Check(tool, in)
	if err != nil {
		t.Fatalf("%s", err)
		return nil
	}
	b := builder{tool: tool}
	args, err := b.build(in, schema)
	if err != nil {
		t.Fatalf("%s", err)
		return nil
	}
	return args
}

// step is one step from In to a value: a struct field by its JSON name, or
// into a slice's, array's or map's element.
type step struct {
	field string
	elem  bool
}

// target is a slice or map the values rule fills.
type target struct {
	way    []step
	path   string
	typ    reflect.Type // the slice or map, pointers removed
	schema *jsonschema.Schema
}

type builder struct {
	tool    string
	targets []target
}

func (this *builder) build(in reflect.Type, schema *jsonschema.Schema) ([]Args, error) {
	this.reach(in, schema, nil, "", argsDepth)
	if len(this.targets) > maxCollections {
		return nil, fmt.Errorf("mcptest: tool %s In has more than 32 slices and maps; pass the bodies for it as given", this.tool)
	}
	var args []Args
	for _, tg := range this.targets {
		body, err := this.fill(in, schema, tg)
		if err != nil {
			return nil, err
		}
		args = append(args, Args{Tool: this.tool, Rule: "values", Path: tg.path, Body: json.RawMessage(body)})
	}
	if way, ok := firstString(in); ok {
		body, err := this.stringBody(in, schema, way)
		if err != nil {
			return nil, err
		}
		args = append(args, Args{Tool: this.tool, Rule: "string", Body: json.RawMessage(body)})
	}
	if len(args) == 0 {
		body, err := this.smallest(in, schema, "")
		if err != nil {
			return nil, err
		}
		args = append(args, Args{Tool: this.tool, Rule: "values", Body: json.RawMessage(body)})
	}
	return args, nil
}

// reach records every slice and map the walk reaches from t, outer before
// inner, through struct fields, pointers and arrays, whose filled body stays
// within 32 levels: depth is the level t's own brackets take in the request,
// and a collection's elements nest below it. It does not enter a type that
// decodes itself.
func (this *builder) reach(t reflect.Type, s *jsonschema.Schema, way []step, path string, depth int) {
	t = deref(t)
	if depth > maxDepth || decodes(t) {
		return
	}
	switch t.Kind() {
	case reflect.Struct:
		for _, f := range fields(t) {
			name, _ := shape.JSONName(f)
			this.reach(f.Type, property(s, name), with(way, step{field: name}), join(path, name), depth+1)
		}
	case reflect.Slice:
		if depth+this.nesting(t.Elem(), items(s)) <= maxDepth {
			this.targets = append(this.targets, target{way: way, path: path, typ: t, schema: s})
		}
		this.reach(t.Elem(), items(s), with(way, step{elem: true}), path+"[0]", depth+1)
	case reflect.Map:
		if depth+this.nesting(t.Elem(), additional(s)) <= maxDepth {
			this.targets = append(this.targets, target{way: way, path: path, typ: t, schema: s})
		}
		this.reach(t.Elem(), additional(s), with(way, step{elem: true}), path+`["0"]`, depth+1)
	case reflect.Array:
		if t.Len() > 0 {
			this.reach(t.Elem(), items(s), with(way, step{elem: true}), path+"[0]", depth+1)
		}
	}
}

// nesting is how many levels an element's smallest valid value takes: 0 for
// a scalar, 1 for {} or [], more as it nests. An element the rule cannot
// write (one that decodes itself) counts 0, so its collection is recorded
// and fill fails naming it.
func (this *builder) nesting(elem reflect.Type, s *jsonschema.Schema) int {
	v, err := this.smallest(elem, s, "")
	if err != nil {
		return 0
	}
	_, depth := countValues(v)
	return depth
}

// fill is the values body for tg: In's smallest valid value with the way to
// tg put in, and tg filled.
func (this *builder) fill(in reflect.Type, schema *jsonschema.Schema, tg target) (string, error) {
	elemType, elemSchema, elemPath, open, closing := tg.typ.Elem(), items(tg.schema), tg.path+"[0]", "[", "]"
	isMap := tg.typ.Kind() == reflect.Map
	if isMap {
		if _, text := shape.Decodes(tg.typ.Key()); text {
			return "", this.holds(tg.path, tg.typ.Key())
		}
		elemSchema, elemPath, open, closing = additional(tg.schema), tg.path+`["0"]`, "{", "}"
	}
	if d := innermost(elemType); decodes(d) {
		return "", this.holds(tg.path, d)
	}
	elem, err := this.smallest(elemType, elemSchema, elemPath)
	if err != nil {
		return "", err
	}
	around, err := this.emit(in, schema, tg.way, "")
	if err != nil {
		return "", err
	}
	prefix, suffix, _ := strings.Cut(around, hole)
	empty := wire.ToolCall(this.tool, prefix+open+closing+suffix)
	emptyValues, _ := countValues(empty)
	elemValues, _ := countValues(elem)
	n := max((maxValues-emptyValues)/elemValues, 0)
	// Each entry costs its element, a comma after the first, and for a map
	// its key in quotes and a colon.
	size := func(n, keyLen int) int {
		per := len(elem)
		if isMap {
			per += keyLen + 3
		}
		return len(empty) + n*per + max(n-1, 0)
	}
	keyLen := func(n int) int { return len(strconv.Itoa(max(n-1, 0))) }
	for n > 0 && size(n, keyLen(n)) > maxBodyBytes {
		n--
	}
	length := keyLen(n)
	if isMap && n > 0 {
		length = (maxBodyBytes - size(n, 0)) / n
	}
	var sb strings.Builder
	sb.WriteString(prefix + open)
	for i := range n {
		if i > 0 {
			sb.WriteByte(',')
		}
		if isMap {
			fmt.Fprintf(&sb, `"%0*d":`, length, i)
		}
		sb.WriteString(elem)
	}
	sb.WriteString(closing + suffix)
	return sb.String(), nil
}

// stringBody is In's smallest valid value with the way to the string put in,
// the string filled with as many \" as fit in the request body.
func (this *builder) stringBody(in reflect.Type, schema *jsonschema.Schema, way []step) (string, error) {
	around, err := this.emit(in, schema, way, "")
	if err != nil {
		return "", err
	}
	prefix, suffix, _ := strings.Cut(around, hole)
	quotes := (maxBodyBytes - len(wire.ToolCall(this.tool, prefix+`""`+suffix))) / 2
	return prefix + `"` + strings.Repeat(`\"`, quotes) + `"` + suffix, nil
}

// emit is t's smallest valid value with the values on the way put in, each at
// its own smallest valid value, and the hole where the way ends. Into a slice
// it writes one element, into an array the first element (the others at
// their smallest valid value), into a map one entry under key 0.
func (this *builder) emit(t reflect.Type, s *jsonschema.Schema, way []step, path string) (string, error) {
	if len(way) == 0 {
		return hole, nil
	}
	t = deref(t)
	switch t.Kind() {
	case reflect.Struct:
		return this.object(t, s, path, way)
	case reflect.Slice:
		v, err := this.emit(t.Elem(), items(s), way[1:], path+"[0]")
		return "[" + v + "]", err
	case reflect.Array:
		v, err := this.emit(t.Elem(), items(s), way[1:], path+"[0]")
		if err != nil {
			return "", err
		}
		out := []string{v}
		for range t.Len() - 1 {
			v, err := this.smallest(t.Elem(), items(s), path+"[0]")
			if err != nil {
				return "", err
			}
			out = append(out, v)
		}
		return "[" + strings.Join(out, ",") + "]", nil
	case reflect.Map:
		if _, text := shape.Decodes(t.Key()); text {
			return "", this.holds(path, t.Key())
		}
		v, err := this.emit(t.Elem(), additional(s), way[1:], path+`["0"]`)
		return `{"0":` + v + "}", err
	}
	return "", fmt.Errorf("mcptest: tool %s In %s: no way into %s", this.tool, path, t)
}

// smallest is t's smallest valid value: 0, "", false, [] for a slice, {} for
// a map, an array's length of its element's, a struct's required fields
// each at its own. A type that decodes itself, read through pointers and
// arrays, fails naming path.
func (this *builder) smallest(t reflect.Type, s *jsonschema.Schema, path string) (string, error) {
	t = deref(t)
	if d := innermost(t); decodes(d) {
		return "", this.holds(path, d)
	}
	switch t.Kind() {
	case reflect.Bool:
		return "false", nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		return "0", nil
	case reflect.String:
		return `""`, nil
	case reflect.Slice:
		return "[]", nil
	case reflect.Map:
		return "{}", nil
	case reflect.Array:
		var out []string
		for range t.Len() {
			v, err := this.smallest(t.Elem(), items(s), path+"[0]")
			if err != nil {
				return "", err
			}
			out = append(out, v)
		}
		return "[" + strings.Join(out, ",") + "]", nil
	case reflect.Struct:
		return this.object(t, s, path, nil)
	}
	return "null", nil
}

// object is a struct's required fields at their smallest valid value, and,
// when way is not empty, the field way names with the rest of way put in.
func (this *builder) object(t reflect.Type, s *jsonschema.Schema, path string, way []step) (string, error) {
	var out []string
	for _, f := range fields(t) {
		name, _ := shape.JSONName(f)
		var v string
		var err error
		switch {
		case len(way) > 0 && way[0].field == name:
			v, err = this.emit(f.Type, property(s, name), way[1:], join(path, name))
		case s != nil && slices.Contains(s.Required, name):
			v, err = this.smallest(f.Type, property(s, name), join(path, name))
		default:
			continue
		}
		if err != nil {
			return "", err
		}
		key, _ := json.Marshal(name)
		out = append(out, string(key)+":"+v)
	}
	return "{" + strings.Join(out, ",") + "}", nil
}

func (this *builder) holds(path string, t reflect.Type) error {
	return fmt.Errorf("mcptest: tool %s In %s holds %s, which decodes itself; pass the bodies for it as given", this.tool, path, t)
}

// firstString is the way to In's first string field, shallowest first,
// through struct fields and pointers, not entering a type that decodes
// itself.
func firstString(in reflect.Type) ([]step, bool) {
	type node struct {
		typ reflect.Type
		way []step
	}
	level := []node{{typ: in}}
	for depth := argsDepth; len(level) > 0 && depth < maxDepth; depth++ {
		var next []node
		for _, n := range level {
			for _, f := range fields(n.typ) {
				name, _ := shape.JSONName(f)
				ft := deref(f.Type)
				way := with(n.way, step{field: name})
				switch {
				case decodes(ft):
				case ft.Kind() == reflect.String:
					return way, true
				case ft.Kind() == reflect.Struct:
					next = append(next, node{typ: ft, way: way})
				}
			}
		}
		level = next
	}
	return nil, false
}

// fields are the struct's fields as the schema lists them, the fields the
// shape walk enters.
func fields(t reflect.Type) []reflect.StructField {
	var out []reflect.StructField
	for _, f := range reflect.VisibleFields(t) {
		if _, ok := shape.JSONName(f); f.Anonymous || !ok || !f.IsExported() {
			continue
		}
		out = append(out, f)
	}
	return out
}

// countValues counts a JSON text's values, an object's keys not among them,
// and its deepest level, with json.Decoder.Token, which the body scan agrees with on valid JSON.
func countValues(body string) (values, depth int) {
	dec := json.NewDecoder(strings.NewReader(body))
	var objects []bool // per open level: an object, and whether a key is next
	var keyNext []bool
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return values, depth
		}
		if err != nil {
			panic(fmt.Sprintf("mcptest: counting the values of a body it built: %v", err))
		}
		if d, ok := tok.(json.Delim); ok && (d == '}' || d == ']') {
			objects, keyNext = objects[:len(objects)-1], keyNext[:len(keyNext)-1]
			continue
		}
		if n := len(objects); n > 0 && objects[n-1] {
			isKey := keyNext[n-1]
			keyNext[n-1] = !isKey
			if isKey {
				continue
			}
		}
		values++
		if d, ok := tok.(json.Delim); ok {
			objects, keyNext = append(objects, d == '{'), append(keyNext, d == '{')
			depth = max(depth, len(objects))
		}
	}
}

func deref(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

// innermost is t after any pointers and arrays.
func innermost(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Array {
		t = t.Elem()
	}
	return t
}

func decodes(t reflect.Type) bool {
	jsonOwn, textOwn := shape.Decodes(t)
	return jsonOwn || textOwn
}

func with(way []step, s step) []step {
	return append(slices.Clip(way), s)
}

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

func items(s *jsonschema.Schema) *jsonschema.Schema {
	if s == nil {
		return nil
	}
	return s.Items
}

func additional(s *jsonschema.Schema) *jsonschema.Schema {
	if s == nil {
		return nil
	}
	return s.AdditionalProperties
}

func property(s *jsonschema.Schema, name string) *jsonschema.Schema {
	if s == nil {
		return nil
	}
	return s.Properties[name]
}
