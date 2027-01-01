package weather

import (
	"encoding/json"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// dateLayout is the form of every date, in the API and at Open-Meteo.
const dateLayout = "2006-01-02"

// forecastVariables are the daily variables of a forecast request.
var forecastVariables = []string{"temperature_2m_max", "temperature_2m_min", "precipitation_sum",
	"precipitation_probability_max", "wind_speed_10m_max", "weather_code"}

// dailyQuery is the query of a forecast or archive request for the dates from
// first to last, both included.
func dailyQuery(latitude, longitude float64, first, last time.Time, variables []string) url.Values {
	query := url.Values{}
	query.Set("latitude", strconv.FormatFloat(latitude, 'f', -1, 64))
	query.Set("longitude", strconv.FormatFloat(longitude, 'f', -1, 64))
	query.Set("start_date", first.Format(dateLayout))
	query.Set("end_date", last.Format(dateLayout))
	query.Set("timezone", "auto")
	query.Set("daily", strings.Join(variables, ","))

	return query
}

// datesBetween is every date from first to last, both included.
func datesBetween(first, last time.Time) []string {
	var dates []string
	for date := first; !date.After(last); date = date.AddDate(0, 0, 1) {
		dates = append(dates, date.Format(dateLayout))
	}

	return dates
}

// parseDaily reads body's daily block. time must hold exactly dates, each
// once, in that order when ordered is true; each variable must be an array of
// len(dates) numbers or nulls. It returns each variable's values in the order
// of dates, nil for a null. Anything else is ErrBadResponse.
func parseDaily(body []byte, variables, dates []string, ordered bool) (map[string][]*float64, error) {
	var object, daily map[string]json.RawMessage
	if err := json.Unmarshal(body, &object); err != nil {
		return nil, ErrBadResponse
	}
	if err := json.Unmarshal(object["daily"], &daily); err != nil {
		return nil, ErrBadResponse
	}

	// Here and below, a missing value does not decode, and a null array
	// decodes into an empty one, which the length check refuses.
	var times []string
	if err := json.Unmarshal(daily["time"], &times); err != nil || len(times) != len(dates) {
		return nil, ErrBadResponse
	}

	// Equal lengths, no unasked date and no date twice: every date is there.
	index := make(map[string]int, len(dates))
	for i, date := range dates {
		index[date] = i
	}
	order := make([]int, len(times))
	for i, date := range times {
		at, ok := index[date]
		if !ok || (ordered && at != i) {
			return nil, ErrBadResponse
		}
		delete(index, date)
		order[i] = at
	}

	values := make(map[string][]*float64, len(variables))
	for _, variable := range variables {
		var given []*float64
		if err := json.Unmarshal(daily[variable], &given); err != nil || len(given) != len(dates) {
			return nil, ErrBadResponse
		}

		sorted := make([]*float64, len(dates))
		for i, value := range given {
			sorted[order[i]] = value
		}
		values[variable] = sorted
	}

	return values, nil
}

// forecast returns the forecast of each date from first to last, from one
// request on c. A failure is in c.
func (this *service) forecast(c *call, latitude, longitude float64, first, last time.Time) []Day {
	var days []Day
	query := dailyQuery(latitude, longitude, first, last, forecastVariables)
	this.send(c, this.forecastURL, query, func(body []byte) error {
		var err error
		days, err = parseForecast(body, datesBetween(first, last))
		return err
	})

	return days
}

// parseForecast reads a forecast response into one Day per date. A null is
// ErrBadResponse, except a null rain chance, which is -1.
func parseForecast(body []byte, dates []string) ([]Day, error) {
	values, err := parseDaily(body, forecastVariables, dates, true)
	if err != nil {
		return nil, err
	}

	days := make([]Day, len(dates))
	for i, date := range dates {
		high := values["temperature_2m_max"][i]
		low := values["temperature_2m_min"][i]
		rain := values["precipitation_sum"][i]
		wind := values["wind_speed_10m_max"][i]
		code := values["weather_code"][i]
		if high == nil || low == nil || rain == nil || wind == nil || code == nil {
			return nil, ErrBadResponse
		}

		chance := -1
		if value := values["precipitation_probability_max"][i]; value != nil {
			chance = int(math.Round(*value))
		}
		word := "unknown"
		if *code == math.Trunc(*code) {
			word = summary(int(*code))
		}

		days[i] = Day{
			Date:       date,
			Source:     "forecast",
			HighC:      *high,
			LowC:       *low,
			RainMM:     *rain,
			RainChance: chance,
			WindKPH:    *wind,
			Summary:    word,
		}
	}

	return days, nil
}

// summary is the word for a WMO weather code.
func summary(code int) string {
	switch {
	case code == 0:
		return "clear"
	case code >= 1 && code <= 3:
		return "cloudy"
	case code == 45, code == 48:
		return "fog"
	case code >= 51 && code <= 57:
		return "drizzle"
	case code >= 61 && code <= 67:
		return "rain"
	case code >= 71 && code <= 77, code == 85, code == 86:
		return "snow"
	case code >= 80 && code <= 82:
		return "showers"
	case code >= 95 && code <= 99:
		return "thunderstorm"
	default:
		return "unknown"
	}
}
