package weather

import (
	"context"
	"math"
	"time"

	"github.com/aghchan/simplegoapp/pkg/pagectx"
)

const (
	// forecastDays is how many days after today (UTC) the forecast serves. It
	// covers a place's local today and 15 days after it, and a place behind UTC
	// can be a day behind.
	forecastDays = 14
	// maxDays is the most dates one Days call asks for.
	maxDays = 14
	// maxYearsAhead is how many years after today (UTC) a date may be.
	maxYearsAhead = 2
)

func (this *service) Days(ctx context.Context, latitude, longitude float64, from, to string) ([]Day, error) {
	if pagectx.Guard(ctx) != nil {
		return nil, ErrFromPage
	}

	year, month, day := this.now().UTC().Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	first, last, ok := checkDays(today, latitude, longitude, from, to)
	if !ok {
		return nil, ErrInvalid
	}

	lastForecast := today.AddDate(0, 0, forecastDays)
	if last.After(lastForecast) && !first.After(lastForecast) {
		return nil, ErrUnavailable
	}

	c := newCall(ctx)
	defer c.cancel()

	var days []Day
	if first.After(lastForecast) {
		days = this.typical(c, today, latitude, longitude, first, last)
	} else {
		query := dailyQuery(latitude, longitude, first, last, forecastVariables)
		this.send(c, this.forecastURL, query, func(body []byte) error {
			var err error
			days, err = parseForecast(body, datesBetween(first, last))
			return err
		})
	}
	if c.err != nil {
		return nil, c.err
	}

	return days, nil
}

// checkDays checks the input of a Days call against today, midnight UTC of
// the current UTC date, and returns its first and last dates. ok is false for
// input to refuse.
func checkDays(today time.Time, latitude, longitude float64, from, to string) (first, last time.Time, ok bool) {
	// Every comparison with NaN is false, so the range check would let it by.
	if math.IsNaN(latitude) || math.IsNaN(longitude) {
		return time.Time{}, time.Time{}, false
	}
	if latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180 {
		return time.Time{}, time.Time{}, false
	}

	first, err := time.Parse(dateLayout, from)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	last, err = time.Parse(dateLayout, to)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}

	if first.After(last) || last.After(first.AddDate(0, 0, maxDays-1)) {
		return time.Time{}, time.Time{}, false
	}
	// A place behind UTC can still be on yesterday's date.
	if first.Before(today.AddDate(0, 0, -1)) || last.After(today.AddDate(maxYearsAhead, 0, 0)) {
		return time.Time{}, time.Time{}, false
	}

	return first, last, true
}
