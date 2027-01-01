package weather

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/aghchan/simplegoapp/pkg/pagectx"
)

const (
	// maxNameBytes is the longest place name FindPlace sends.
	maxNameBytes = 200
	// maxPlaces is the most places FindPlace asks for and returns.
	maxPlaces = 5
)

func (this *service) FindPlace(ctx context.Context, name string) ([]Place, error) {
	if pagectx.Guard(ctx) != nil {
		return nil, ErrFromPage
	}

	if len(name) < 1 || len(name) > maxNameBytes || !utf8.ValidString(name) || strings.TrimSpace(name) == "" {
		return nil, ErrInvalid
	}

	query := url.Values{}
	query.Set("name", name)
	query.Set("count", strconv.Itoa(maxPlaces))
	query.Set("language", "en")
	query.Set("format", "json")

	c := newCall(ctx)
	defer c.cancel()

	var places []Place
	this.send(c, this.geocodingURL, query, func(body []byte) error {
		var err error
		places, err = parsePlaces(body)
		return err
	})
	this.log(c, "find_place", 0)
	if c.err != nil {
		return nil, c.err
	}

	return places, nil
}

// parsePlaces reads a geocoding response: the usable results, in the order
// given, cut to the first maxPlaces. A body with no results, or a null one,
// gives a non-nil empty slice. A body that is not a JSON object, or whose
// results is not an array, is ErrBadResponse.
func parsePlaces(body []byte) ([]Place, error) {
	// A null body decodes into a nil map with no error.
	var object map[string]json.RawMessage
	if err := json.Unmarshal(body, &object); err != nil || object == nil {
		return nil, ErrBadResponse
	}

	// A null results decodes into a nil slice with no error, as wanted.
	var results []json.RawMessage
	if raw, ok := object["results"]; ok {
		if err := json.Unmarshal(raw, &results); err != nil {
			return nil, ErrBadResponse
		}
	}

	places := []Place{}
	for _, result := range results {
		place, ok := readPlace(result)
		if !ok {
			continue
		}

		places = append(places, place)
		if len(places) == maxPlaces {
			break
		}
	}

	return places, nil
}

// readPlace maps one result. ok is false for a result to drop: one that is
// not an object, has no name, an empty one or one that is not a string, or
// has a coordinate that is missing, not a number or out of range.
func readPlace(result json.RawMessage) (place Place, ok bool) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(result, &fields); err != nil || fields == nil {
		return Place{}, false
	}

	name := readText(fields["name"])
	latitude, hasLatitude := readNumber(fields["latitude"])
	longitude, hasLongitude := readNumber(fields["longitude"])
	if name == "" || !hasLatitude || !hasLongitude {
		return Place{}, false
	}
	if latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180 {
		return Place{}, false
	}

	return Place{
		Name:      name,
		Region:    readText(fields["admin1"]),
		Country:   readText(fields["country"]),
		TimeZone:  readText(fields["timezone"]),
		Latitude:  latitude,
		Longitude: longitude,
	}, true
}

// readText returns a JSON string's text, and "" for a missing value, a null
// or any other type.
func readText(raw json.RawMessage) string {
	var text *string
	if err := json.Unmarshal(raw, &text); err != nil || text == nil {
		return ""
	}

	return *text
}

// readNumber returns a JSON number. ok is false for a missing value, a null,
// any other type and a number a float64 cannot hold.
func readNumber(raw json.RawMessage) (number float64, ok bool) {
	var value *float64
	if err := json.Unmarshal(raw, &value); err != nil || value == nil {
		return 0, false
	}

	return *value, true
}
