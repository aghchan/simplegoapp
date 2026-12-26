package weather

import (
	"math"
	"net/http"
	"sync"
	"time"
)

const (
	// typicalYears is how many past years typical weather is the mean of.
	typicalYears = 5
	// archiveLagDays is how many days before today a shifted span ends at the
	// latest: the archive runs 5 days behind, plus 2 days' margin.
	archiveLagDays = 7
	// wetDayMM is the least rain that makes a day wet.
	wetDayMM = 1
)

// archiveVariables are the daily variables of an archive request.
var archiveVariables = []string{"temperature_2m_max", "temperature_2m_min", "precipitation_sum", "wind_speed_10m_max"}

// typical returns the typical weather of each date from first to last, from
// typicalYears archive requests sent together on c. It returns once all of
// them have, and a failure is in c.
func (this *service) typical(c *call, today time.Time, latitude, longitude float64, first, last time.Time) []Day {
	shift := firstShift(today, last)

	// years[i] is the span shifted by shift+i years. Each request writes only
	// its own entry.
	var years [typicalYears]map[string][]*float64
	var requests sync.WaitGroup
	for i := range years {
		requests.Go(func() {
			from, to := shiftDate(first, shift+i), shiftDate(last, shift+i)
			query := dailyQuery(latitude, longitude, from, to, archiveVariables)
			this.send(c, this.archiveURL, query, func(body []byte) error {
				var err error
				years[i], err = parseDaily(body, archiveVariables, datesBetween(from, to), false)
				return err
			})
		})
	}
	requests.Wait()
	if c.err != nil {
		return nil
	}

	var days []Day
	for date := first; !date.After(last); date = date.AddDate(0, 0, 1) {
		// The year's values for date are at its shifted date's place in the
		// year's own span, which may hold a 29 February nobody asked for.
		var at [typicalYears]int
		for i := range at {
			at[i] = daysBetween(shiftDate(first, shift+i), shiftDate(date, shift+i))
		}

		day, ok := typicalDay(date, years, at)
		if !ok {
			c.fail(ErrBadResponse, http.StatusOK)
			return nil
		}
		days = append(days, day)
	}

	return days
}

// typicalDay is the typical weather of date, whose values in years[i] are at
// index at[i]. ok is false when some variable has no value in any year.
func typicalDay(date time.Time, years [typicalYears]map[string][]*float64, at [typicalYears]int) (day Day, ok bool) {
	given := func(variable string) []float64 {
		var values []float64
		for i, year := range years {
			if value := year[variable][at[i]]; value != nil {
				values = append(values, *value)
			}
		}
		return values
	}

	highs, lows := given("temperature_2m_max"), given("temperature_2m_min")
	rains, winds := given("precipitation_sum"), given("wind_speed_10m_max")
	if len(highs) == 0 || len(lows) == 0 || len(rains) == 0 || len(winds) == 0 {
		return Day{}, false
	}

	wet := 0
	for _, rain := range rains {
		if rain >= wetDayMM {
			wet++
		}
	}

	return Day{
		Date:       date.Format(dateLayout),
		Source:     "typical",
		HighC:      mean(highs),
		LowC:       mean(lows),
		RainMM:     mean(rains),
		RainChance: int(math.Round(100 * float64(wet) / float64(len(rains)))),
		WindKPH:    mean(winds),
	}, true
}

// mean is the sum of values, in order, divided by their count.
func mean(values []float64) float64 {
	sum := 0.0
	for _, value := range values {
		sum += value
	}

	return sum / float64(len(values))
}

// shiftDate moves date back by whole years. 29 February becomes 28 February
// in a year without it, where AddDate alone would give 1 March.
func shiftDate(date time.Time, years int) time.Time {
	shifted := date.AddDate(-years, 0, 0)
	if shifted.Month() != date.Month() {
		return shifted.AddDate(0, 0, -1)
	}

	return shifted
}

// firstShift is the smallest number of years whose shifted last date is at
// least archiveLagDays before today.
func firstShift(today, last time.Time) int {
	latest := today.AddDate(0, 0, -archiveLagDays)
	years := 1
	for shiftDate(last, years).After(latest) {
		years++
	}

	return years
}

// daysBetween is the number of days from first to last, both midnight UTC.
func daysBetween(first, last time.Time) int {
	return int(last.Sub(first) / (24 * time.Hour))
}
