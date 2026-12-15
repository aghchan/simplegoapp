package shape

import (
	"encoding/json"
	"net/netip"
	"reflect"
	"slices"
	"testing"
	"time"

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

type diamondC struct {
	X string `json:"x"`
}

type diamondA struct {
	diamondC
}

type diamondB struct {
	diamondC
}

type diamondIn struct {
	diamondA
	diamondB
	G string `json:"g"`
}

func TestCheckNamesNoProperty(t *testing.T) {
	for name, in := range map[string]reflect.Type{
		"UA and UC": reflect.TypeFor[uacIn](),
		"UB and UD": reflect.TypeFor[vetfix.UBD](),
	} {
		t.Run(name, func(t *testing.T) {
			schema, _, err := Check("t", in)
			if err != nil {
				t.Fatal(err)
			}
			if _, has := schema.Properties["Name"]; has {
				t.Fatalf("properties = %v, want no Name", schema.Properties)
			}
		})
	}
}

func TestCheckDiamond(t *testing.T) {
	schema, _, err := Check("t", reflect.TypeFor[diamondIn]())
	if err != nil {
		t.Fatal(err)
	}
	if len(schema.Properties) != 1 || schema.Properties["g"] == nil {
		t.Fatalf("properties = %v, want g alone", schema.Properties)
	}
	var in diamondIn
	if err := json.Unmarshal([]byte(`{"x":"v","g":"w"}`), &in); err != nil {
		t.Fatal(err)
	}
	if in.diamondA.X != "" || in.diamondB.X != "" || in.G != "w" {
		t.Fatalf("decoded %+v, want G alone", in)
	}
}

// decodeCalls counts the calls of the fixtures' decoding methods.
var decodeCalls int

type Date struct {
	V string `json:"v"`
}

func (this *Date) UnmarshalJSON(b []byte) error {
	decodeCalls++
	this.V = string(b)
	return nil
}

type dateIn struct {
	Date
	Name string `json:"name"`
}

type datePtrIn struct {
	*Date
	Name string `json:"name"`
}

type dateWrap struct {
	Date
	Name string `json:"name"`
}

type dateNestedIn struct {
	W dateWrap `json:"w"`
}

type Mid struct {
	Date
}

type midIn struct {
	Mid
	Name string `json:"name"`
}

type TextDate struct {
	V string `json:"v"`
}

func (this *TextDate) UnmarshalText(b []byte) error {
	this.V = string(b)
	return nil
}

type textDateIn struct {
	TextDate
	Name string `json:"name"`
}

type Page int

type OwnPage struct {
	Page
	N string `json:"n"`
}

func (this *OwnPage) UnmarshalJSON(b []byte) error {
	this.N = string(b)
	return nil
}

type ownPageIn struct {
	O OwnPage `json:"o"`
}

type OwnIface struct {
	json.Unmarshaler
	N string `json:"n"`
}

func (this *OwnIface) UnmarshalJSON(b []byte) error {
	this.N = string(b)
	return nil
}

type ownIfaceIn struct {
	O OwnIface `json:"o"`
}

type ownC struct {
	N   int     `json:"n,string"`
	B   *string `json:"b"`
	raw string
}

func (this *ownC) UnmarshalJSON(b []byte) error {
	this.raw = string(b)
	return nil
}

type ownCIn struct {
	C ownC `json:"c"`
}

// ownVRaw is what ownV's value-receiver method last saw.
var ownVRaw string

type ownV struct {
	N int     `json:"n,string"`
	B *string `json:"b"`
}

func (this ownV) UnmarshalJSON(b []byte) error {
	ownVRaw = string(b)
	return nil
}

type ownVIn struct {
	C ownV `json:"c"`
}

type D1 struct {
	A string `json:"a"`
}

func (this *D1) UnmarshalJSON(b []byte) error {
	decodeCalls++
	return nil
}

type D2 struct {
	B string `json:"b"`
}

func (this *D2) UnmarshalJSON(b []byte) error {
	decodeCalls++
	return nil
}

type ambIn struct {
	D1
	D2
}

type OwnD struct {
	D1
	N   string  `json:"n"`
	P   *string `json:"p"`
	raw string
}

func (this *OwnD) UnmarshalJSON(b []byte) error {
	this.raw = string(b)
	return nil
}

type ownDIn struct {
	O OwnD `json:"o"`
}

func TestCheckDecodesItself(t *testing.T) {
	cases := []struct {
		name string
		in   reflect.Type
		want string
	}{
		{"Date", reflect.TypeFor[dateIn](), "app.MCP tool t In embeds Date in shape.dateIn, which decodes itself with UnmarshalJSON"},
		{"*Date", reflect.TypeFor[datePtrIn](), "app.MCP tool t In embeds Date in shape.datePtrIn, which decodes itself with UnmarshalJSON"},
		{"nested", reflect.TypeFor[dateNestedIn](), "app.MCP tool t In embeds Date in shape.dateWrap, which decodes itself with UnmarshalJSON"},
		{"Mid", reflect.TypeFor[midIn](), "app.MCP tool t In embeds Mid in shape.midIn, which decodes itself with UnmarshalJSON"},
		{"text", reflect.TypeFor[textDateIn](), "app.MCP tool t In embeds TextDate in shape.textDateIn, which decodes itself with UnmarshalText"},
		{"order OwnPage", reflect.TypeFor[ownPageIn](), "app.MCP tool t In embeds Page in shape.OwnPage, which is not a struct"},
		{"order OwnIface", reflect.TypeFor[ownIfaceIn](), "app.MCP tool t In embeds Unmarshaler in shape.OwnIface, which is not a struct"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := Check("t", tc.in); err == nil || err.Error() != tc.want {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}

	t.Run("control own pointer method", func(t *testing.T) {
		schema, _, err := Check("t", reflect.TypeFor[ownCIn]())
		if err != nil {
			t.Fatal(err)
		}
		if got := schema.Properties["c"].Required; !slices.Equal(got, []string{"n"}) {
			t.Fatalf("c required = %v, want [n]", got)
		}
		var in ownCIn
		if err := json.Unmarshal([]byte(`{"c":{"n":1}}`), &in); err != nil || in.C.raw != `{"n":1}` {
			t.Fatalf("method saw %q, err %v", in.C.raw, err)
		}
	})
	t.Run("control own value method", func(t *testing.T) {
		schema, _, err := Check("t", reflect.TypeFor[ownVIn]())
		if err != nil {
			t.Fatal(err)
		}
		if got := schema.Properties["c"].Required; !slices.Equal(got, []string{"n"}) {
			t.Fatalf("c required = %v, want [n]", got)
		}
		ownVRaw = ""
		var in ownVIn
		if err := json.Unmarshal([]byte(`{"c":{"n":1}}`), &in); err != nil || ownVRaw != `{"n":1}` {
			t.Fatalf("method saw %q, err %v", ownVRaw, err)
		}
	})
	t.Run("control ambiguous pair", func(t *testing.T) {
		if _, _, err := Check("t", reflect.TypeFor[ambIn]()); err != nil {
			t.Fatal(err)
		}
		decodeCalls = 0
		var in ambIn
		if err := json.Unmarshal([]byte(`{"a":"x","b":"y"}`), &in); err != nil || in.A != "x" || in.B != "y" || decodeCalls != 0 {
			t.Fatalf("decoded %+v with %d method calls, err %v", in, decodeCalls, err)
		}
	})
	t.Run("control own method embedding D1", func(t *testing.T) {
		schema, _, err := Check("t", reflect.TypeFor[ownDIn]())
		if err != nil {
			t.Fatal(err)
		}
		if got := schema.Properties["o"].Required; slices.Contains(got, "p") {
			t.Fatalf("o required = %v holds p", got)
		}
		var in ownDIn
		if err := json.Unmarshal([]byte(`{"o":{"n":"x"}}`), &in); err != nil || in.O.raw != `{"n":"x"}` {
			t.Fatalf("method saw %q, err %v", in.O.raw, err)
		}
	})
}

type jsonOnly string

func (this *jsonOnly) UnmarshalJSON(b []byte) error {
	*this = jsonOnly(b)
	return nil
}

func TestDecodes(t *testing.T) {
	cases := []struct {
		name       string
		in         reflect.Type
		json, text bool
	}{
		{"time.Time", reflect.TypeFor[time.Time](), true, true},
		{"netip.Addr", reflect.TypeFor[netip.Addr](), false, true},
		{"jsonOnly", reflect.TypeFor[jsonOnly](), true, false},
		{"string", reflect.TypeFor[string](), false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if j, x := Decodes(tc.in); j != tc.json || x != tc.text {
				t.Fatalf("Decodes = %v, %v, want %v, %v", j, x, tc.json, tc.text)
			}
		})
	}
}
