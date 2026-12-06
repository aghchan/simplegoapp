package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func toolError(text string) *sdk.CallToolResult {
	return &sdk.CallToolResult{IsError: true, Content: []sdk.Content{&sdk.TextContent{Text: text}}}
}

const maxResultBytes = 262144

// toolHandler validates the arguments against the tool's schema, runs the
// tool under the request's context, masks its errors and panics, bounds the
// result, and logs one line.
func (this *handler) toolHandler(tool Tool, resolved *jsonschema.Resolved) sdk.ToolHandler {
	return func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		start := time.Now()
		rc := requestContext(ctx)
		identity, _ := auth.FromContext(rc)
		name := tool.spec.Name
		logged := func(outcome string, extra ...any) {
			this.logCall(rc, name, identity.Subject, outcome, start, extra...)
		}

		args := req.Params.Arguments
		if len(args) == 0 {
			args = json.RawMessage(`{}`)
		}
		var v any
		if err := json.Unmarshal(args, &v); err != nil {
			logged("invalid arguments")
			return toolError(err.Error()), nil
		}
		if err := resolved.Validate(&v); err != nil {
			logged("invalid arguments")
			return toolError(err.Error()), nil
		}
		call, err := tool.prepare(args)
		if err != nil {
			logged("invalid arguments")
			return toolError(err.Error()), nil
		}

		if !this.limits.takeSlot(identity.Subject) {
			logged("busy")
			return toolError("connector busy, try again"), nil
		}
		held := func(ctx context.Context) (any, error) {
			defer this.limits.releaseSlot(identity.Subject)
			return call(ctx)
		}

		callCtx, cancel := context.WithCancel(rc)
		defer cancel()
		defer context.AfterFunc(ctx, cancel)()

		res, outcome, extra := run(callCtx, held)
		logged(outcome, extra...)
		return res, nil
	}
}

// run calls the tool and shapes its result. A panic in the call or in the
// marshal of its Out becomes "internal error".
func run(ctx context.Context, call func(context.Context) (any, error)) (res *sdk.CallToolResult, outcome string, extra []any) {
	defer func() {
		if v := recover(); v != nil {
			res = toolError("internal error")
			outcome = "panic"
			extra = []any{"panic_type", fmt.Sprintf("%T", v), "stack", panicStack()}
		}
	}()

	out, err := call(ctx)
	if err != nil {
		if ce := findCallerError(err); ce != nil {
			return toolError(cut(ce.Error(), maxCallerErrorBytes)), "caller error", nil
		}
		return toolError("internal error"), "error", []any{"error_types", errorTypes(err)}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return toolError("internal error"), "error", []any{"error_types", errorTypes(err)}
	}
	if len(b) > maxResultBytes {
		return toolError("result too large"), "result too large", nil
	}
	return &sdk.CallToolResult{
		StructuredContent: json.RawMessage(b),
		Content:           []sdk.Content{&sdk.TextContent{Text: string(b)}},
	}, "ok", nil
}

// logCall writes the call's one log line. It never holds an argument, result,
// error or panic text.
func (this *handler) logCall(ctx context.Context, tool, subject, outcome string, start time.Time, extra ...any) {
	kvs := append([]any{
		"tool", tool,
		"subject", subject,
		"outcome", outcome,
		"duration_ms", time.Since(start).Milliseconds(),
		"request_id", ctx.Value(pkghttp.RequestIDKey),
	}, extra...)
	switch outcome {
	case "ok", "invalid arguments", "busy", "caller error":
		this.log.Info("tool call", kvs...)
	default:
		this.log.Error("tool call", kvs...)
	}
}
