// Package shape holds the one copy of the rules a tool's In type must meet:
// the schema jsonschema-go infers for it and the walk that checks the type
// reads alike to that schema and to encoding/json. Startup and mcptest both
// call Check.
package shape

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// Check returns In's input schema, with every pointer field dropped from
// required at every level, and its resolved form. Its error text is the
// startup message for the first mistake.
func Check(tool string, in reflect.Type) (*jsonschema.Schema, *jsonschema.Resolved, error) {
	if in.Kind() != reflect.Struct {
		return nil, nil, fmt.Errorf("app.MCP tool %s In is not a struct", tool)
	}
	schema, err := jsonschema.ForType(in, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("app.MCP tool %s In has no JSON schema: %v", tool, err)
	}
	// The walk drops pointer fields before Resolve, which reads required.
	walkErr := checkIn(schema, in, tool)
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return nil, nil, fmt.Errorf("app.MCP tool %s In has no JSON schema: %v", tool, err)
	}
	if walkErr != nil {
		return nil, nil, walkErr
	}
	return schema, resolved, nil
}

// JSONName is the field's JSON name; ok is false when it is skipped.
func JSONName(field reflect.StructField) (name string, ok bool) {
	tag, has := field.Tag.Lookup("json")
	if !has {
		return field.Name, true
	}
	name, _, found := strings.Cut(tag, ",")
	if name == "-" && !found {
		return "", false
	}
	if name == "" {
		return field.Name, true
	}
	return name, true
}

// checkIn walks t with its schema s, which may be nil. It goes through
// pointers, slices, arrays and map values, and on entering a struct makes the
// shape checks and drops pointer fields from s's required.
func checkIn(s *jsonschema.Schema, t reflect.Type, tool string) error {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		return checkIn(items(s), t.Elem(), tool)
	case reflect.Map:
		return checkIn(additional(s), t.Elem(), tool)
	case reflect.Struct:
		return checkStruct(s, t, tool)
	}
	return nil
}

func checkStruct(s *jsonschema.Schema, t reflect.Type, tool string) error {
	if err := embeddedNonStruct(t, tool, map[reflect.Type]bool{}); err != nil {
		return err
	}
	visible := reflect.VisibleFields(t)
	decoded := jsonFields(t, map[reflect.Type]bool{})
	if err := hiddenField(t, tool, visible, decoded); err != nil {
		return err
	}
	var pointers []string
	named := map[string]string{}
	for _, field := range visible {
		declarer := declaringStruct(t, field.Index)
		if field.Anonymous {
			if name, _, _ := strings.Cut(field.Tag.Get("json"), ","); name != "" {
				return fmt.Errorf("app.MCP tool %s In embeds %s in %s with json tag \"%s\"", tool, field.Name, declarer, field.Tag.Get("json"))
			}
			if field.Type.Kind() == reflect.Pointer && !field.IsExported() {
				return fmt.Errorf("app.MCP tool %s In embeds %s in %s, which is unexported", tool, field.Type, declarer)
			}
		}
		name, ok := JSONName(field)
		if !field.Anonymous && (!ok || !field.IsExported()) {
			continue
		}
		if _, options, _ := strings.Cut(field.Tag.Get("json"), ","); hasOption(options, "string") {
			return fmt.Errorf("app.MCP tool %s In field %s in %s has the json option string", tool, field.Name, declarer)
		}
		if field.Anonymous {
			continue
		}
		if first, has := named[name]; has {
			return fmt.Errorf("app.MCP tool %s In has two fields named %s in %s: %s and %s", tool, name, t, first, field.Name)
		}
		named[name] = field.Name
		if err := checkIn(property(s, name), field.Type, tool); err != nil {
			return err
		}
		if field.Type.Kind() == reflect.Pointer {
			pointers = append(pointers, name)
		}
	}
	if err := droppedField(t, tool, visible, decoded); err != nil {
		return err
	}
	if s != nil && len(s.Properties) > 0 {
		var required []string
		for _, name := range s.Required {
			isPointer := false
			for _, p := range pointers {
				isPointer = isPointer || p == name
			}
			if !isPointer {
				required = append(required, name)
			}
		}
		s.Required = required
	}
	return nil
}

// embeddedNonStruct finds the first field embedded in t, at any depth, that
// is not a struct or a pointer to one. It reads Type.Field, not
// VisibleFields, which hides an embedded field by Go name while Go still
// promotes its methods.
func embeddedNonStruct(t reflect.Type, tool string, seen map[reflect.Type]bool) error {
	if seen[t] {
		return nil
	}
	seen[t] = true
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if !field.Anonymous {
			continue
		}
		ft := field.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if ft.Kind() != reflect.Struct {
			return fmt.Errorf("app.MCP tool %s In embeds %s in %s, which is not a struct", tool, field.Name, t)
		}
		if err := embeddedNonStruct(ft, tool, seen); err != nil {
			return err
		}
	}
	return nil
}

// field is one entry of encoding/json's list of a struct's fields.
type field struct {
	name   string
	tagged bool
	index  []int
}

// jsonFields is encoding/json's list of t's fields, by its rule
// (src/encoding/json/encode.go:1135-1312, 1343-1351 at go1.25.0): it reads
// embedded structs' fields a depth at a time, unexported embedded structs
// included; a field tagged "-" is no field; of the fields with one JSON
// name the shallowest wins, at one depth a tagged field beats untagged
// ones, and two at one depth both tagged or both untagged are both
// dropped. It returns the list in index order. seen holds the struct types
// already read, so an embedding cycle ends.
func jsonFields(t reflect.Type, seen map[reflect.Type]bool) []field {
	type level struct {
		typ   reflect.Type
		index []int
	}
	var fields []field
	var count, nextCount map[reflect.Type]int
	next := []level{{typ: t}}
	for len(next) > 0 {
		current := next
		next = nil
		count, nextCount = nextCount, map[reflect.Type]int{}
		for _, l := range current {
			if seen[l.typ] {
				continue
			}
			seen[l.typ] = true
			for i := 0; i < l.typ.NumField(); i++ {
				sf := l.typ.Field(i)
				if sf.Anonymous {
					et := sf.Type
					if et.Kind() == reflect.Pointer {
						et = et.Elem()
					}
					if !sf.IsExported() && et.Kind() != reflect.Struct {
						continue
					}
				} else if !sf.IsExported() {
					continue
				}
				if sf.Tag.Get("json") == "-" {
					continue
				}
				name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
				index := append(append([]int{}, l.index...), i)
				ft := sf.Type
				if ft.Name() == "" && ft.Kind() == reflect.Pointer {
					ft = ft.Elem()
				}
				if name != "" || !sf.Anonymous || ft.Kind() != reflect.Struct {
					f := field{name: name, tagged: name != "", index: index}
					if name == "" {
						f.name = sf.Name
					}
					fields = append(fields, f)
					if count[l.typ] > 1 {
						// One struct type reached twice at one depth: a
						// second copy makes the pair below drop both.
						fields = append(fields, f)
					}
					continue
				}
				nextCount[ft]++
				if nextCount[ft] == 1 {
					next = append(next, level{typ: ft, index: index})
				}
			}
		}
	}

	// Of the fields with one JSON name, keep the one at the least depth,
	// where it is the only tagged one, or the only one when none is tagged.
	var out []field
	for _, f := range fields {
		deeper := false
		tagged, untagged := 0, 0
		for _, g := range fields {
			switch {
			case g.name != f.name || len(g.index) > len(f.index):
			case len(g.index) < len(f.index):
				deeper = true
			case g.tagged:
				tagged++
			default:
				untagged++
			}
		}
		if !deeper && ((f.tagged && tagged == 1) || (!f.tagged && tagged == 0 && untagged == 1)) {
			out = append(out, f)
		}
	}
	// In index order, as encoding/json leaves it.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && indexLess(out[j].index, out[j-1].index); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// hiddenField is the fifth check's first direction: a field encoding/json
// decodes that reflect.VisibleFields, and so the schema, hides.
func hiddenField(t reflect.Type, tool string, visible []reflect.StructField, decoded []field) error {
	for _, f := range decoded {
		if !hasVisible(visible, f.index) {
			return fmt.Errorf("app.MCP tool %s In field %s in %s is hidden by a field with the same Go name", tool, fieldAt(t, f.index).Name, declaringStruct(t, f.index))
		}
	}
	return nil
}

// droppedField is the fifth check's other direction: a field the schema
// lists, that the walk does not skip, and that encoding/json drops.
func droppedField(t reflect.Type, tool string, visible []reflect.StructField, decoded []field) error {
	for _, v := range visible {
		if _, ok := JSONName(v); v.Anonymous || !ok || !v.IsExported() {
			continue
		}
		if !hasDecoded(decoded, v.Index) {
			return fmt.Errorf("app.MCP tool %s In field %s in %s is dropped by encoding/json", tool, v.Name, declaringStruct(t, v.Index))
		}
	}
	return nil
}

func hasVisible(visible []reflect.StructField, index []int) bool {
	for _, v := range visible {
		if sameIndex(v.Index, index) {
			return true
		}
	}
	return false
}

func hasDecoded(decoded []field, index []int) bool {
	for _, f := range decoded {
		if sameIndex(f.index, index) {
			return true
		}
	}
	return false
}

func sameIndex(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// indexLess orders two index sequences as encoding/json does.
func indexLess(a, b []int) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) < len(b)
}

// fieldAt is the field at index in t, through embedded pointers.
func fieldAt(t reflect.Type, index []int) reflect.StructField {
	return declaringStruct(t, index).Field(index[len(index)-1])
}

// declaringStruct is the struct that declares the field at index in t.
func declaringStruct(t reflect.Type, index []int) reflect.Type {
	for _, i := range index[:len(index)-1] {
		t = t.Field(i).Type
		if t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
	}
	return t
}

func hasOption(options, option string) bool {
	for _, o := range strings.Split(options, ",") {
		if o == option {
			return true
		}
	}
	return false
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
