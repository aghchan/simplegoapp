package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/mcp/internal/measure"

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

		call, res, outcome, extra := decode(tool, resolved, req.Params.Arguments)
		if res != nil {
			logged(outcome, extra...)
			return res, nil
		}

		if !this.limits.takeSlot(identity.Subject) {
			logged("busy")
			return toolError("connector busy, try again"), nil
		}
		held := func(ctx context.Context) (any, error) {
			defer this.limits.releaseSlot(identity.Subject)
			return call(ctx)
		}

		hook := measure.Current.Load()
		if hook != nil {
			hook.Enter()
		}

		callCtx, cancel := context.WithCancel(rc)
		defer cancel()
		defer context.AfterFunc(ctx, cancel)()

		res, outcome, extra = run(callCtx, held, hook)
		logged(outcome, extra...)
		return res, nil
	}
}

// decode checks the arguments against the schema and prepares the call. On
// failure it returns the result to send and its log outcome: a schema refusal
// sends the validator's message cut at 1 KiB, a decode failure decodeText's.
// A panic in the decode is answered like one in the handler.
func decode(tool Tool, resolved *jsonschema.Resolved, args json.RawMessage) (call func(context.Context) (any, error), res *sdk.CallToolResult, outcome string, extra []any) {
	defer func() {
		if v := recover(); v != nil {
			call = nil
			res, outcome, extra = panicked(v)
		}
	}()
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	var v any
	if err := json.Unmarshal(args, &v); err != nil {
		return nil, toolError(decodeText(err)), "invalid arguments", nil
	}
	if err := resolved.Validate(&v); err != nil {
		return nil, toolError(cut(err.Error(), maxCallerErrorBytes)), "invalid arguments", nil
	}
	call, err := tool.prepare(args)
	if err != nil {
		return nil, toolError(decodeText(err)), "invalid arguments", nil
	}
	return call, nil, "", nil
}

// panicked is the answer and log fields for a recovered panic value.
func panicked(v any) (*sdk.CallToolResult, string, []any) {
	return toolError("internal error"), "panic", []any{"panic_type", fmt.Sprintf("%T", v), "stack", panicStack()}
}

// run calls the tool and shapes its result. A panic in the call or in the
// marshal of its Out becomes "internal error".
func run(ctx context.Context, call func(context.Context) (any, error), hook *measure.Hook) (res *sdk.CallToolResult, outcome string, extra []any) {
	defer func() {
		if v := recover(); v != nil {
			res, outcome, extra = panicked(v)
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
	if hook != nil {
		b = hook.Result(b)
	}
	if len(b) > maxResultBytes {
		return toolError("result too large"), "result too large", nil
	}
	return &sdk.CallToolResult{
		StructuredContent: json.RawMessage(b),
		Content:           []sdk.Content{&sdk.TextContent{Text: string(b)}},
	}, "ok", nil
}

// logCall writes the call's one log line: "tool panic" for the panic
// outcome, "tool call" for every other. It never holds an argument, result,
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
	case "panic":
		this.log.Error("tool panic", kvs...)
	default:
		this.log.Error("tool call", kvs...)
	}
}
