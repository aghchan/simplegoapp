package weather

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

// lisbonPlaces is what FindPlace returns for testdata/search/lisbon.json.
var lisbonPlaces = []Place{
	{Name: "Lisbon", Region: "Lisbon", Country: "Portugal", TimeZone: "Europe/Lisbon", Latitude: 38.71667, Longitude: -9.13333},
	{Name: "Lisbon", Region: "Maine", Country: "United States", TimeZone: "America/New_York", Latitude: 44.03, Longitude: -70.1},
	{Name: "Lisbon", Region: "", Country: "United States", TimeZone: "America/New_York", Latitude: 41.6, Longitude: -72.01},
}

func TestF1Request(t *testing.T) {
	f := newFake(t)
	f.search("search/lisbon.json")
	s := f.service(&recordingLogger{})

	if _, err := s.FindPlace(context.Background(), "Lisbon"); err != nil {
		t.Fatalf("FindPlace: %v", err)
	}
	if got := f.total(); got != 1 {
		t.Fatalf("the fake received %d requests, want 1", got)
	}
	want := url.Values{
		"name":     {"Lisbon"},
		"count":    {"5"},
		"language": {"en"},
		"format":   {"json"},
	}
	if got := f.seen("search")[0]; !reflect.DeepEqual(got, want) {
		t.Errorf("query = %v, want %v", got, want)
	}

	for _, name := range []string{"Baden & Baden #2?x=1", " Lisbon "} {
		before := f.total()
		if _, err := s.FindPlace(context.Background(), name); err != nil {
			t.Fatalf("FindPlace(%q): %v", name, err)
		}
		if got := f.total(); got != before+1 {
			t.Fatalf("FindPlace(%q): %d more requests, want 1", name, got-before)
		}

		seen := f.seen("search")
		got := seen[len(seen)-1]
		if len(got) != 4 {
			t.Errorf("FindPlace(%q): %d parameters, want 4: %v", name, len(got), got)
		}
		if !reflect.DeepEqual(got["name"], []string{name}) {
			t.Errorf("FindPlace(%q): name arrived as %q", name, got["name"])
		}
	}
}

func TestF1Mapping(t *testing.T) {
	f := newFake(t)
	f.search("search/lisbon.json")
	s := f.service(&recordingLogger{})

	got, err := s.FindPlace(context.Background(), "Lisbon")
	if err != nil {
		t.Fatalf("FindPlace: %v", err)
	}
	if !reflect.DeepEqual(got, lisbonPlaces) {
		t.Errorf("places = %+v, want %+v", got, lisbonPlaces)
	}
}

func TestF1NoResults(t *testing.T) {
	f := newFake(t)
	f.search("search/none.json")
	s := f.service(&recordingLogger{})

	for call := 1; call <= 2; call++ {
		got, err := s.FindPlace(context.Background(), "Nowhere")
		if err != nil {
			t.Fatalf("call %d: %v", call, err)
		}
		if got == nil || len(got) != 0 {
			t.Errorf("call %d: places = %#v, want a non-nil empty slice", call, got)
		}
		if seen := len(f.seen("search")); seen != call {
			t.Errorf("after call %d the fake has %d search requests, want %d", call, seen, call)
		}
	}
}

func TestF1DroppedAndCut(t *testing.T) {
	f := newFake(t)
	s := f.service(&recordingLogger{})

	f.search("search/seven.json")
	got, err := s.FindPlace(context.Background(), "P")
	if err != nil {
		t.Fatalf("seven: %v", err)
	}
	var names []string
	for _, place := range got {
		names = append(names, place.Name)
	}
	if want := []string{"P1", "P2", "P3", "P4", "P5"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("seven: names = %v, want %v", names, want)
	}
	third := Place{Name: "P3", Region: "Lisbon", Country: "Portugal", TimeZone: "Europe/Lisbon", Latitude: 3.5, Longitude: -3.25}
	if got[2] != third {
		t.Errorf("seven: the third place = %+v, want %+v", got[2], third)
	}

	f.search("search/mixed.json")
	got, err = s.FindPlace(context.Background(), "mixed")
	if err != nil {
		t.Fatalf("mixed: %v", err)
	}
	want := []Place{
		{Name: "nw", Latitude: 90, Longitude: -180},
		{Name: "se", Latitude: -90, Longitude: 180},
		{Name: "odd", Latitude: 1, Longitude: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("mixed: places = %+v, want %+v", got, want)
	}
}

func TestF1NameBounds(t *testing.T) {
	f := newFake(t)
	f.search("search/none.json")
	s := f.service(&recordingLogger{})

	sent := []struct {
		what, name string
	}{
		{"1 byte", "a"},
		{"200 ASCII bytes", strings.Repeat("a", 200)},
		{"65 three-byte runes and 5 bytes", strings.Repeat("あ", 65) + "aaaaa"},
	}
	for _, c := range sent {
		t.Run(c.what, func(t *testing.T) {
			before := f.total()
			got, err := s.FindPlace(context.Background(), c.name)
			if err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
			if got == nil {
				t.Errorf("a nil slice, want a non-nil empty one")
			}
			if moved := f.total() - before; moved != 1 {
				t.Fatalf("%d requests, want 1", moved)
			}
			seen := f.seen("search")
			if name := seen[len(seen)-1].Get("name"); name != c.name {
				t.Errorf("name arrived as %d bytes, want the %d given", len(name), len(c.name))
			}
		})
	}

	refused := []struct {
		what, name string
	}{
		{"empty", ""},
		{"201 ASCII bytes", strings.Repeat("a", 201)},
		{"65 three-byte runes and 6 bytes", strings.Repeat("あ", 65) + "aaaaaa"},
		{"only spaces", "   "},
		{"only a tab and a newline", "\t\n"},
		{"not UTF-8", "Lis\xffbon"},
	}
	for _, c := range refused {
		t.Run(c.what, func(t *testing.T) {
			before := f.total()
			got, err := s.FindPlace(context.Background(), c.name)
			if err != ErrInvalid {
				t.Errorf("err = %v, want ErrInvalid itself", err)
			}
			if got != nil {
				t.Errorf("places = %#v, want nil", got)
			}
			if moved := f.total() - before; moved != 0 {
				t.Errorf("%d requests, want none", moved)
			}
		})
	}
}

func TestF1MalformedBodies(t *testing.T) {
	f := newFake(t)
	s := f.service(&recordingLogger{})

	answer := func(body string) {
		f.handle("search", func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, body)
		})
	}

	bad := []string{
		`[]`,
		`null`,
		`"x"`,
		`5`,
		`not json`,
		``,
		`{"results":[`,
		`{"results":{}}`,
		`{"results":"x"}`,
		`{"results":5}`,
		`{"results":true}`,
	}
	for _, body := range bad {
		t.Run("bad "+body, func(t *testing.T) {
			answer(body)
			got, err := s.FindPlace(context.Background(), "Lisbon")
			if err != ErrBadResponse {
				t.Errorf("err = %v, want ErrBadResponse itself", err)
			}
			if got != nil {
				t.Errorf("places = %#v, want nil", got)
			}
		})
	}

	empty := []string{
		`{}`,
		`{"results":null}`,
		`{"results":[]}`,
	}
	for _, body := range empty {
		t.Run("empty "+body, func(t *testing.T) {
			answer(body)
			got, err := s.FindPlace(context.Background(), "Lisbon")
			if err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
			if got == nil || len(got) != 0 {
				t.Errorf("places = %#v, want a non-nil empty slice", got)
			}
		})
	}
}
