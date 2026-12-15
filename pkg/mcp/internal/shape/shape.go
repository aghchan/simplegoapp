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
	var pointers []string
	for _, field := range reflect.VisibleFields(t) {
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
		if err := checkIn(property(s, name), field.Type, tool); err != nil {
			return err
		}
		if field.Type.Kind() == reflect.Pointer {
			pointers = append(pointers, name)
		}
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
