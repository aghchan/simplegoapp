package mcp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"regexp"

	"github.com/aghchan/simplegoapp/pkg/auth"
	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/http/apierror"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	maxTools     = 64
	maxBodyBytes = 262144
)

var toolNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

type handler struct {
	log    logger.Logger
	limits *limits
	sdk    http.Handler
}

// NewHandler serves tools as a stateless, JSON-response MCP endpoint. It
// panics on a mistake in tools, so a bad declaration stops startup.
func NewHandler(log logger.Logger, info Info, tools []Tool) http.Handler {
	schemas, resolvedSchemas := checkTools(tools)

	this := &handler{log: log, limits: newLimits()}
	server := sdk.NewServer(&sdk.Implementation{Name: info.Name, Version: info.Version}, nil)
	for i, tool := range tools {
		server.AddTool(&sdk.Tool{
			Name:        tool.spec.Name,
			Title:       tool.spec.Title,
			Description: tool.spec.Description,
			InputSchema: schemas[i],
			Annotations: annotations(tool.spec),
		}, this.toolHandler(tool, resolvedSchemas[i]))
	}
	this.sdk = sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{
		Stateless:                  true,
		JSONResponse:               true,
		DisableLocalhostProtection: true,
	})
	return this
}

// checkTools panics at the first mistake and returns each tool's input schema
// and its resolved form.
func checkTools(tools []Tool) ([]*jsonschema.Schema, []*jsonschema.Resolved) {
	if len(tools) > maxTools {
		panic(fmt.Sprintf("app.MCP has %d tools; at most %d are allowed", len(tools), maxTools))
	}
	seen := map[string]bool{}
	schemas := make([]*jsonschema.Schema, 0, len(tools))
	resolvedSchemas := make([]*jsonschema.Resolved, 0, len(tools))
	for _, tool := range tools {
		spec := tool.spec
		switch {
		case !toolNamePattern.MatchString(spec.Name):
			panic(fmt.Sprintf("app.MCP tool name %s does not match %s", spec.Name, toolNamePattern))
		case seen[spec.Name]:
			panic(fmt.Sprintf("app.MCP tool name %s is used twice", spec.Name))
		case spec.Title == "":
			panic(fmt.Sprintf("app.MCP tool %s has an empty Title", spec.Name))
		case spec.Description == "":
			panic(fmt.Sprintf("app.MCP tool %s has an empty Description", spec.Name))
		case spec.ReadOnly && spec.Destructive:
			panic(fmt.Sprintf("app.MCP tool %s is ReadOnly and Destructive", spec.Name))
		case spec.ReadOnly && spec.Idempotent:
			panic(fmt.Sprintf("app.MCP tool %s is ReadOnly and Idempotent", spec.Name))
		case tool.prepare == nil:
			panic(fmt.Sprintf("app.MCP tool %s has a nil handler", spec.Name))
		case tool.in.Kind() != reflect.Struct:
			panic(fmt.Sprintf("app.MCP tool %s In is not a struct", spec.Name))
		case tool.out.Kind() != reflect.Struct:
			panic(fmt.Sprintf("app.MCP tool %s Out is not a struct", spec.Name))
		}
		seen[spec.Name] = true
		schema, err := inputSchema(tool.in)
		if err != nil {
			panic(fmt.Sprintf("app.MCP tool %s In has no JSON schema: %v", spec.Name, err))
		}
		resolved, err := schema.Resolve(nil)
		if err != nil {
			panic(fmt.Sprintf("app.MCP tool %s In has no JSON schema: %v", spec.Name, err))
		}
		schemas = append(schemas, schema)
		resolvedSchemas = append(resolvedSchemas, resolved)
	}
	return schemas, resolvedSchemas
}

func annotations(spec Spec) *sdk.ToolAnnotations {
	openWorld := false
	a := &sdk.ToolAnnotations{Title: spec.Title, ReadOnlyHint: spec.ReadOnly, OpenWorldHint: &openWorld}
	if !spec.ReadOnly {
		a.DestructiveHint = &spec.Destructive
		a.IdempotentHint = spec.Idempotent
	}
	return a
}

type requestContextKey struct{}

// requestContext is the request's own context carried by ServeHTTP, or ctx
// when there is none. The SDK drops the request's deadline in stateless JSON
// mode, so the tool call derives its context from this one.
func requestContext(ctx context.Context) context.Context {
	if rc, ok := ctx.Value(requestContextKey{}).(context.Context); ok {
		return rc
	}
	return ctx
}

// ServeHTTP refuses a request with no signed-in caller, reads the body under
// a reader place, then hands the request to the SDK.
func (this *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	identity, ok := auth.FromContext(r.Context())
	if !ok {
		this.log.Error("mcp: request with no signed-in caller", "request_id", r.Context().Value(pkghttp.RequestIDKey))
		refuse(w, r, apierror.Internal("internal server error"))
		return
	}
	if !this.limits.takeReader(identity.Subject) {
		w.Header().Set("Retry-After", "1")
		refuse(w, r, apierror.Unavailable("connector busy"))
		return
	}
	body, err := this.readBody(w, r, identity.Subject)
	if err != nil {
		refuse(w, r, err)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	this.sdk.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestContextKey{}, r.Context())))
}

// refuse answers a request whose body is left unread, or read only in part,
// and closes the connection after it. Without the close, net/http would try to
// discard up to 256 KiB of the rest of the body before sending the answer, so a
// slow sender would hold it back.
func refuse(w http.ResponseWriter, r *http.Request, err error) {
	w.Header().Set("Connection", "close")
	apierror.Write(w, r, err)
}

// readBody reads at most maxBodyBytes of r's body. The subject's reader place
// is released when the read ends, however it ends.
func (this *handler) readBody(w http.ResponseWriter, r *http.Request, subject string) ([]byte, error) {
	defer this.limits.releaseReader(subject)
	if r.ContentLength > maxBodyBytes {
		return nil, apierror.TooLarge("request body too large")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return nil, apierror.TooLarge("request body too large")
	case err != nil:
		return nil, apierror.Invalid("request body could not be read")
	}
	return body, nil
}
