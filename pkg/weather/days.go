package weather

import (
	"context"
	"time"

	"github.com/aghchan/simplegoapp/pkg/pagectx"
)

// forecastDays is how many days after today (UTC) the forecast serves. It
// covers a place's local today and 15 days after it, and a place behind UTC
// can be a day behind.
const forecastDays = 14

func (this *service) Days(ctx context.Context, latitude, longitude float64, from, to string) ([]Day, error) {
	if pagectx.Guard(ctx) != nil {
		return nil, ErrFromPage
	}

	first, err := time.Parse(dateLayout, from)
	if err != nil {
		return nil, ErrInvalid
	}
	last, err := time.Parse(dateLayout, to)
	if err != nil {
		return nil, ErrInvalid
	}

	year, month, day := this.now().UTC().Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	if last.After(today.AddDate(0, 0, forecastDays)) {
		return nil, ErrUnavailable
	}

	c := newCall(ctx)
	defer c.cancel()

	var days []Day
	query := dailyQuery(latitude, longitude, first, last, forecastVariables)
	this.send(c, this.forecastURL, query, func(body []byte) error {
		var err error
		days, err = parseForecast(body, datesBetween(first, last))
		return err
	})
	if c.err != nil {
		return nil, c.err
	}

	return days, nil
}
