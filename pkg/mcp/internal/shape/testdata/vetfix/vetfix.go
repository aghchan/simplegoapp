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
