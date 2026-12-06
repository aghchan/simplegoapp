// Package mcp serves an app's declared tools as an MCP endpoint over the
// modelcontextprotocol go-sdk, behind pkg/auth sign-in. App code never imports
// the SDK.
package mcp

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// Info names the server in the initialize answer.
type Info struct{ Name, Version string }

// Spec describes one tool. Title and Description are shown to the model;
// ReadOnly, Destructive and Idempotent become the tool's annotations, and
// ReadOnly excludes the other two.
type Spec struct {
	Name, Title, Description          string
	ReadOnly, Destructive, Idempotent bool
}

// Tool is a declared tool; build one with NewTool.
type Tool struct {
	spec    Spec
	in, out reflect.Type
	// prepare is nil when the handler is nil. It decodes args into In (an
	// empty args is skipped) and returns the call that runs the handler.
	prepare func(args json.RawMessage) (func(ctx context.Context) (any, error), error)
}

// ToolSet is implemented by a struct that declares an app's tools.
type ToolSet interface{ Tools() []Tool }

// NewTool declares a tool whose input is In and whose result is Out. It never
// panics; mistakes are reported when the handler is built.
func NewTool[In, Out any](spec Spec, handler func(ctx context.Context, in In) (Out, error)) Tool {
	tool := Tool{spec: spec, in: reflect.TypeFor[In](), out: reflect.TypeFor[Out]()}
	if handler == nil {
		return tool
	}
	tool.prepare = func(args json.RawMessage) (func(ctx context.Context) (any, error), error) {
		var in In
		if len(args) > 0 {
			if err := json.Unmarshal(args, &in); err != nil {
				return nil, err
			}
		}
		return func(ctx context.Context) (any, error) {
			out, err := handler(ctx, in)
			return out, err
		}, nil
	}
	return tool
}

// inputSchema describes t as jsonschema-go does, except that a pointer field
// is optional at every level.
func inputSchema(t reflect.Type) (*jsonschema.Schema, error) {
	schema, err := jsonschema.ForType(t, nil)
	if err != nil {
		return nil, err
	}
	dropPointerRequired(schema, t)
	return schema, nil
}

func dropPointerRequired(s *jsonschema.Schema, t reflect.Type) {
	if s == nil {
		return
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		dropPointerRequired(s.Items, t.Elem())
	case reflect.Map:
		dropPointerRequired(s.AdditionalProperties, t.Elem())
	case reflect.Struct:
		if len(s.Properties) == 0 {
			return
		}
		var pointers []string
		for _, field := range reflect.VisibleFields(t) {
			if field.Anonymous || !field.IsExported() {
				continue
			}
			name, ok := jsonName(field)
			if !ok {
				continue
			}
			dropPointerRequired(s.Properties[name], field.Type)
			if field.Type.Kind() == reflect.Pointer {
				pointers = append(pointers, name)
			}
		}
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
}

// jsonName is the field's JSON name; ok is false when it is skipped.
func jsonName(field reflect.StructField) (string, bool) {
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
