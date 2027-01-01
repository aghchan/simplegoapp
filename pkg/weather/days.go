package weather

import (
	"context"
	"math"
	"net/http"
	"sync"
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

	c := newCall(ctx)
	defer c.cancel()

	// The dates up to lastForecast come from the forecast and the later ones
	// from past years. All the requests, of either kind, go out together.
	lastForecast := today.AddDate(0, 0, forecastDays)
	var requests sync.WaitGroup
	var days []Day
	if !first.After(lastForecast) {
		to := last
		if to.After(lastForecast) {
			to = lastForecast
		}
		requests.Go(func() { days = this.forecast(c, latitude, longitude, first, to) })
	}
	var past *pastYears
	if last.After(lastForecast) {
		from := first
		if !from.After(lastForecast) {
			from = lastForecast.AddDate(0, 0, 1)
		}
		past = newPastYears(today, from, last)
		this.sendArchive(c, &requests, latitude, longitude, past)
	}
	requests.Wait()

	if c.err == nil && past != nil {
		typical, ok := past.days()
		if !ok {
			c.fail(ErrBadResponse, http.StatusOK)
		}
		days = append(days, typical...)
	}
	this.log(c, "days", daysBetween(first, last)+1)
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
