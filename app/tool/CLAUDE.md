# app/tool/ — connector tool sets

A tool set declares tools the app's connector serves to Claude: `app.MCP`
mounts it behind sign-in and `pkg/mcp` serves it. One package per set, in
`app/tool/<name>/`, beside `app/controller/`. This directory holds only this
guide until an app adds a set.

## Shape

A tool set is a pointer to a struct with exported fields, injected by type
like a controller's. `Tools()` declares each tool with `mcp.NewTool`, a
`Spec` and a method; `In` and `Out` are structs. Import `pkg/mcp`, never the
SDK.

```go
package tool // app/tool/notes

type Tools struct {
    Notes notes.Service
}

type getIn struct {
    ID string `json:"id" jsonschema:"the note's id"`
}

type getOut struct {
    Text string `json:"text"`
}

func (this *Tools) Tools() []mcp.Tool {
    return []mcp.Tool{
        mcp.NewTool(mcp.Spec{
            Name:        "get_note",
            Title:       "Get note",
            Description: "Returns one of the caller's notes",
            ReadOnly:    true,
        }, this.get),
    }
}

func (this *Tools) get(ctx context.Context, in getIn) (getOut, error) {
    caller, ok := auth.FromContext(ctx)
    if !ok {
        return getOut{}, errors.New("no signed-in caller")
    }
    if len(in.ID) > 64 {
        return getOut{}, mcp.Errorf("id is at most 64 bytes")
    }
    note, err := this.Notes.Get(ctx, in.ID)
    if errors.Is(err, notes.ErrNotFound) {
        return getOut{}, mcp.Errorf("note %s not found", in.ID)
    }
    if err != nil {
        return getOut{}, err
    }
    if note.Owner != caller.Subject {
        return getOut{}, mcp.Errorf("note %s not found", in.ID)
    }
    return getOut{Text: note.Text}, nil
}
```

Register it in main.go's routes, with `auth.NewService` in the service
slice: `app.MCP(path, info, &<name>.Tools{})`, `<name>` being the import
name (as for controllers, an alias such as `notestool`). An app has at most
one `app.MCP` entry; more sets go in the same entry. Its path starts with `/`,
is not a public path, and no other route may answer it. Mistakes panic at
startup with named messages (app/CLAUDE.md, pkg/mcp/CLAUDE.md), except a
route the clash check cannot see, which starts and shadows the connector (see
app/CLAUDE.md, the clash check's limit).

## Rules

- A tool set injects `domain/` services by field; business logic stays there.
- It never imports `api/`, `pkg/http` or `apierror`.
- It checks argument lengths and ranges itself: the schema inferred from
  `In` carries none.
- It returns `mcp.Errorf` for a mistake in the caller's request, whose text
  reaches Claude (cut at 1 KiB), and a plain error for anything else, which
  reaches Claude as `internal error`. A non-constant message goes through
  `"%s"`, or `go vet` fails.
- Ownership: it checks that each record it reads or writes belongs to
  `auth.FromContext(ctx)`'s `Subject`, and refuses when `ok` is false.
  Sign-up is open, so a valid token only says who the caller is.

## The handler

- It gets the request's context, with the 10 s deadline, and must return when
  `ctx` is done: pass `ctx` to every call that waits.
- Arguments are checked against `In`'s schema before it runs, so it never
  sees a bad shape: a `json` tag names a field, a `jsonschema` tag describes
  it, a pointer field is optional, and unknown fields are refused at every
  level.
- A plain error or a panic is logged by type only, never its text. A set that
  wants an error's text logs it itself, under its own rules.
- Callers can hit the bounds in pkg/mcp/CLAUDE.md: `connector busy, try
  again` when no slot is free, and `result too large` for a result over
  256 KiB.
