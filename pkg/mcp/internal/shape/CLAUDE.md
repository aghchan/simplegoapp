# pkg/mcp/internal/shape

The one copy of the rules a tool's `In` type must meet. Startup
(`pkg/mcp`'s `checkTools`) and `mcptest.Heaviest` both call `Check`, so a
shape-check change is made here and nowhere else.

## Surface

- `Check(tool, in)` makes, in order: `In` is a struct; `jsonschema.ForType`
  then `Resolve` (`app.MCP tool <name> In has no JSON schema: <err>`); the
  walk. It returns the schema with every pointer field dropped from
  `required` at every level, and its resolved form. Its error text is the
  startup message: `checkTools` panics with `err.Error()` unchanged.
- `JSONName(field)` is the one reading of a `json` tag's name.

## The walk (`checkIn`)

It goes through pointers, slices, arrays and map values. On entering a
struct it:

1. finds an embedded field, at any depth, that is not a struct or a pointer
   to one (`Type.Field`, through pointers, with a set of struct types seen,
   so `type R struct{ *R; N string }` ends): `... embeds <field> in
   <struct>, which is not a struct`;
2. for each `reflect.VisibleFields` field: an embedded field tagged with a
   name or `-` (`... with json tag "<tag>"`), an embedded pointer to an
   unexported struct (`... embeds *<type> in <struct>, which is
   unexported`); then skips a non-embedded field tagged `-` and an
   unexported non-embedded field; then the `string` option (`... has the
   json option string`); then enters the field's type and drops a pointer
   field from `required`.

`<struct>` is the struct that declares the field, as `reflect.Type` prints
it. A new check goes into this order where the design's "The shape walk"
puts it, with an M14 row and a control in `app/connector_test.go`.

## Imports

One way: `encoding`, `encoding/json`, `fmt`, `reflect`, `runtime`,
`strings` and jsonschema-go only. Never `pkg/mcp`, `mcptest` or the SDK.

## Fixtures vet rejects

An `In` type that `go vet` or staticcheck rejects (an unexported field with
a `json` tag, `,string` on an embedded struct) goes in `testdata/vetfix`,
which `./...` skips, so no check is weakened. Tests import it by its full
path. Being under `internal/`, only `pkg/mcp` and below can import it; it
is not reachable from `app/`.
