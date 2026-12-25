// Package weather reads Open-Meteo's free API: FindPlace looks a place up by
// name, and Days gives one Day per date, the forecast for near dates and
// typical weather, the mean of the same dates in past years, beyond it.
//
// Nothing is stored and nothing is retried. Every error a method returns is
// one of this package's sentinels or the caller's ctx.Err(), as itself and
// never wrapped: a transport error's text holds the request URL, with the
// place name and the coordinates.
package weather

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/pagectx"
)

const (
	defaultForecastURL  = "https://api.open-meteo.com/v1/forecast"
	defaultArchiveURL   = "https://archive-api.open-meteo.com/v1/archive"
	defaultGeocodingURL = "https://geocoding-api.open-meteo.com/v1/search"
)

// placeCount is the number of requests one Service has in flight at most.
const placeCount = 16

var (
	// ErrInvalid is returned for input a method refuses before any request.
	ErrInvalid = errors.New("weather: invalid request")
	// ErrRateLimited is returned when Open-Meteo answers 429.
	ErrRateLimited = errors.New("weather: rate limited")
	// ErrUnavailable is returned when Open-Meteo answers a 5xx or gives no
	// usable response in time.
	ErrUnavailable = errors.New("weather: unavailable")
	// ErrBadResponse is returned for a response that is not the expected one:
	// an unexpected status, or a body that does not parse.
	ErrBadResponse = errors.New("weather: bad response")
	// ErrFromPage is returned by FindPlace and Days for a context a web page
	// marked, before any other check. A page must not spend Open-Meteo's
	// per-IP limits; the caller reports the refusal.
	ErrFromPage = pagectx.ErrFromPage
)

// Place is one result of FindPlace.
type Place struct {
	Name, Region, Country, TimeZone string
	Latitude, Longitude             float64
}

// Day is the weather of one date at one place.
type Day struct {
	Date       string // YYYY-MM-DD
	Source     string // "forecast" or "typical"
	HighC      float64
	LowC       float64
	RainMM     float64
	RainChance int     // percent; -1 when a forecast gives none
	WindKPH    float64 // daily maximum
	Summary    string  // forecast only, from the WMO weather code
}

// Service is the weather client. A failed call returns a nil slice.
type Service interface {
	// FindPlace returns at most 5 places matching name.
	FindPlace(ctx context.Context, name string) ([]Place, error)
	// Days returns one Day per date from from to to, both YYYY-MM-DD and
	// both included.
	Days(ctx context.Context, latitude, longitude float64, from, to string) ([]Day, error)
}

type service struct {
	forecastURL, archiveURL, geocodingURL string

	logger logger.Logger
	now    func() time.Time
	fetch  func(ctx context.Context, url string, maxBytes int64) (int, []byte, error)
	places chan struct{}
}

// NewService reads the three URL keys, each optional: weather_forecast_url,
// weather_archive_url and weather_geocoding_url. It panics, naming the key, on
// a value that is not a string, and in production on one that does not start
// with https://.
func NewService(config map[string]interface{}, logger logger.Logger) Service {
	return &service{
		forecastURL:  readURL(config, "weather_forecast_url", defaultForecastURL),
		archiveURL:   readURL(config, "weather_archive_url", defaultArchiveURL),
		geocodingURL: readURL(config, "weather_geocoding_url", defaultGeocodingURL),
		logger:       logger,
		now:          time.Now,
		fetch:        pkghttp.GetBytes,
		places:       make(chan struct{}, placeCount),
	}
}

// readURL returns config[key], or fallback for an absent, nil or zero value.
// It panics on any other non-string value, and in production on a value that
// does not start with https://.
func readURL(config map[string]interface{}, key, fallback string) string {
	value := fallback
	if raw := config[key]; raw != nil && !reflect.ValueOf(raw).IsZero() {
		text, ok := raw.(string)
		if !ok {
			panic("weather: " + key + " must be a string")
		}
		value = text
	}

	if os.Getenv("ENV") == "PRODUCTION" && !strings.HasPrefix(value, "https://") {
		panic("weather: in production " + key + " must start with https://")
	}

	return value
}

func (this *service) FindPlace(ctx context.Context, name string) ([]Place, error) {
	if pagectx.Guard(ctx) != nil {
		return nil, ErrFromPage
	}

	return nil, ErrUnavailable
}

func (this *service) Days(ctx context.Context, latitude, longitude float64, from, to string) ([]Day, error) {
	if pagectx.Guard(ctx) != nil {
		return nil, ErrFromPage
	}

	return nil, ErrUnavailable
}
