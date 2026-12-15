// Package vetfix holds In types the shape walk must handle that go vet or
// staticcheck rejects. It lives under testdata so ./... skips it; tests
// import it by its full path.
package vetfix

// StringUnexported has an unexported field with the json option string,
// which the walk skips before the options check.
type StringUnexported struct {
	n int `json:"n,string"`
	M int `json:"m"`
}

// GetN reads the unexported field.
func (this StringUnexported) GetN() int { return this.n }

// StringBase is embedded by StringEmbedded.
type StringBase struct {
	X int `json:"x"`
}

// StringEmbedded embeds a struct under the json option string, which
// staticcheck's SA5008 rejects.
type StringEmbedded struct {
	StringBase `json:",string"`
}

// TwoX has two fields tagged json:"x", which vet's structtag check rejects.
type TwoX struct {
	A string `json:"x"`
	B string `json:"x"`
}

// TripBase is embedded by TripStop beside StopBase.
type TripBase struct {
	TripID string `json:"id"`
}

// StopBase is embedded by TripStop beside TripBase.
type StopBase struct {
	StopID int `json:"id"`
}

// TripStop embeds two structs whose fields share the JSON name id at one
// depth.
type TripStop struct {
	TripBase
	StopBase
}

// UB holds a Name tagged with its own Go name.
type UB struct {
	Name string `json:"Name"`
}

// UD holds a Name tagged like UB's.
type UD struct {
	Name string `json:"Name"`
}

// UBD embeds UB and UD, whose Names are both tagged json:"Name": both
// libraries drop both.
type UBD struct {
	UB
	UD
}

// HA holds a Name tagged json:"x".
type HA struct {
	Name string `json:"x"`
}

// HB holds a Name tagged json:"x".
type HB struct {
	Name string `json:"x"`
}

// HC holds a Y tagged json:"x".
type HC struct {
	Y string `json:"x"`
}

// InH embeds HA, HB and HC: reflect.VisibleFields hides the two Names and
// lists Y, while encoding/json drops all three.
type InH struct {
	HA
	HB
	HC
}
