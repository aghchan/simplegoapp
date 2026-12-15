// Package mcp serves an app's declared tools as an MCP endpoint over the
// modelcontextprotocol go-sdk, behind pkg/auth sign-in. App code never imports
// the SDK.
package mcp

import (
	"context"
	"encoding/json"
	"reflect"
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
