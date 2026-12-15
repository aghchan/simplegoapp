package shape

import (
	"reflect"
	"slices"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/mcp/testdata/vetfix"
	"github.com/google/jsonschema-go/jsonschema"
)

type treeIn struct {
	Children []treeIn `json:"children"`
}

type mapKeyIn struct {
	M map[int]string `json:"m"`
}

func TestCheckStructAndSchema(t *testing.T) {
	cases := []struct {
		name string
		in   reflect.Type
		want string
	}{
		{"int", reflect.TypeFor[int](), "app.MCP tool t In is not a struct"},
		{"recursive", reflect.TypeFor[treeIn](),
			"app.MCP tool t In has no JSON schema: ForType(shape.treeIn): computing element schema: cycle detected for type shape.treeIn"},
		{"map key", reflect.TypeFor[mapKeyIn](),
			"app.MCP tool t In has no JSON schema: ForType(shape.mapKeyIn): unsupported map key type int"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			schema, resolved, err := Check("t", tc.in)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if schema != nil || resolved != nil {
				t.Fatalf("schema = %v, resolved = %v with an error", schema, resolved)
			}
		})
	}
}

type leaf struct {
	A string  `json:"a"`
	B *string `json:"b"`
}

type pointerIn struct {
	Name   string          `json:"name"`
	Opt    *int            `json:"opt"`
	Leaf   leaf            `json:"leaf"`
	PLeaf  *leaf           `json:"p_leaf"`
	Leaves []leaf          `json:"leaves"`
	Arr    [2]leaf         `json:"arr"`
	ByKey  map[string]leaf `json:"by_key"`
}

func TestCheckPointerRequired(t *testing.T) {
	schema, resolved, err := Check("t", reflect.TypeFor[pointerIn]())
	if err != nil {
		t.Fatal(err)
	}
	if resolved == nil || resolved.Schema() != schema {
		t.Fatalf("resolved = %v does not hold the schema", resolved)
	}
	wantLeaf := []string{"a"}
	for name, s := range map[string]*jsonschema.Schema{
		"leaf":     schema.Properties["leaf"],
		"p_leaf":   schema.Properties["p_leaf"],
		"leaves[]": schema.Properties["leaves"].Items,
		"arr[]":    schema.Properties["arr"].Items,
		"by_key{}": schema.Properties["by_key"].AdditionalProperties,
	} {
		if s == nil || !slices.Equal(s.Required, wantLeaf) {
			t.Fatalf("%s required = %v, want %v", name, s, wantLeaf)
		}
	}
	if want := []string{"name", "leaf", "leaves", "arr", "by_key"}; !slices.Equal(schema.Required, want) {
		t.Fatalf("top required = %v, want %v", schema.Required, want)
	}
}

type stringTopIn struct {
	N int `json:"n,string"`
}

type stringItem struct {
	N int `json:"n,string"`
}

type stringSliceIn struct {
	Items []stringItem `json:"items"`
}

func TestCheckStringOption(t *testing.T) {
	cases := []struct {
		name string
		in   reflect.Type
		want string
	}{
		{"top", reflect.TypeFor[stringTopIn](), "app.MCP tool t In field N in shape.stringTopIn has the json option string"},
		{"through a slice", reflect.TypeFor[stringSliceIn](), "app.MCP tool t In field N in shape.stringItem has the json option string"},
		{"embedded", reflect.TypeFor[vetfix.StringEmbedded](), "app.MCP tool t In field StringBase in vetfix.StringEmbedded has the json option string"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := Check("t", tc.in); err == nil || err.Error() != tc.want {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}

	t.Run("control unexported", func(t *testing.T) {
		schema, _, err := Check("t", reflect.TypeFor[vetfix.StringUnexported]())
		if err != nil {
			t.Fatal(err)
		}
		if _, has := schema.Properties["n"]; has || schema.Properties["m"] == nil {
			t.Fatalf("properties = %v", schema.Properties)
		}
		if got := (vetfix.StringUnexported{}).GetN(); got != 0 {
			t.Fatalf("GetN = %d", got)
		}
	})
}

type refBase struct {
	Ref int `json:"id"`
}

type idRefIn struct {
	ID string `json:"id"`
	refBase
}

type NameBase struct {
	Name string `json:"name"`
}

type nameHiddenIn struct {
	Name string `json:"n"`
	NameBase
}

type nameN struct {
	Name string `json:"n"`
}

type nameBothIn struct {
	Name string `json:"n"`
	nameN
}

type aID struct {
	ID string `json:"a_id"`
}

type bID struct {
	ID string `json:"b_id"`
}

type idsIn struct {
	aID
	bID
}

type UA struct {
	Name string
}

type UB struct {
	Name string `json:"Name"`
}

type UC struct {
	Name string
}

type InU struct {
	UA
	UB
}

type uacIn struct {
	UA
	UC
}

type DB struct {
	Name string `json:"name"`
}

type InD struct {
	Name string `json:"-"`
	DB
}

type nameBase struct {
	Name string `json:"name"`
}

type nameUnexportedIn struct {
	Name string `json:"n"`
	nameBase
}

type GA struct {
	Y string
}

type GB struct {
	Y string
}

type GC struct {
	Z string `json:"Y"`
}

type InG struct {
	GA
	GB
	GC
}

type dashPairIn struct {
	A string `json:"-"`
	B string `json:"-"`
	N string `json:"n"`
}

func TestCheckNames(t *testing.T) {
	cases := []struct {
		name string
		in   reflect.Type
		want string
	}{
		{"two fields one depth", reflect.TypeFor[vetfix.TwoX](), "app.MCP tool t In has two fields named x in vetfix.TwoX: A and B"},
		{"two fields two depths", reflect.TypeFor[idRefIn](), "app.MCP tool t In has two fields named id in shape.idRefIn: ID and Ref"},
		{"two fields embedded", reflect.TypeFor[vetfix.TripStop](), "app.MCP tool t In has two fields named id in vetfix.TripStop: TripID and StopID"},
		{"hidden", reflect.TypeFor[nameHiddenIn](), "app.MCP tool t In field Name in shape.NameBase is hidden by a field with the same Go name"},
		{"hidden first of two", reflect.TypeFor[idsIn](), "app.MCP tool t In field ID in shape.aID is hidden by a field with the same Go name"},
		{"hidden InU", reflect.TypeFor[InU](), "app.MCP tool t In field Name in shape.UB is hidden by a field with the same Go name"},
		{"hidden InD", reflect.TypeFor[InD](), "app.MCP tool t In field Name in shape.DB is hidden by a field with the same Go name"},
		{"hidden unexported", reflect.TypeFor[nameUnexportedIn](), "app.MCP tool t In field Name in shape.nameBase is hidden by a field with the same Go name"},
		{"dropped InH", reflect.TypeFor[vetfix.InH](), "app.MCP tool t In field Y in vetfix.HC is dropped by encoding/json"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := Check("t", tc.in); err == nil || err.Error() != tc.want {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}

	controls := []struct {
		name string
		in   reflect.Type
	}{
		{"two dash", reflect.TypeFor[dashPairIn]()},
		{"both n", reflect.TypeFor[nameBothIn]()},
		{"UA and UC", reflect.TypeFor[uacIn]()},
		{"UB and UD", reflect.TypeFor[vetfix.UBD]()},
		{"InG", reflect.TypeFor[InG]()},
	}
	for _, tc := range controls {
		t.Run("control "+tc.name, func(t *testing.T) {
			if _, _, err := Check("t", tc.in); err != nil {
				t.Fatal(err)
			}
		})
	}
}
