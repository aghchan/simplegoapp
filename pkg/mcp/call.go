package mcp

import (
	"context"
	"encoding/json"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func toolError(text string) *sdk.CallToolResult {
	return &sdk.CallToolResult{IsError: true, Content: []sdk.Content{&sdk.TextContent{Text: text}}}
}

// toolHandler validates the arguments against the tool's schema, runs the
// tool under the request's context, and shapes the result.
func (this *handler) toolHandler(tool Tool, resolved *jsonschema.Resolved) sdk.ToolHandler {
	return func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		args := req.Params.Arguments
		if len(args) == 0 {
			args = json.RawMessage(`{}`)
		}
		var v any
		if err := json.Unmarshal(args, &v); err != nil {
			return toolError(err.Error()), nil
		}
		if err := resolved.Validate(&v); err != nil {
			return toolError(err.Error()), nil
		}
		call, err := tool.prepare(args)
		if err != nil {
			return toolError(err.Error()), nil
		}

		callCtx, cancel := context.WithCancel(requestContext(ctx))
		defer cancel()
		defer context.AfterFunc(ctx, cancel)()

		out, err := call(callCtx)
		if err != nil {
			return toolError("internal error"), nil
		}
		b, _ := json.Marshal(out)
		return &sdk.CallToolResult{
			StructuredContent: json.RawMessage(b),
			Content:           []sdk.Content{&sdk.TextContent{Text: string(b)}},
		}, nil
	}
}
