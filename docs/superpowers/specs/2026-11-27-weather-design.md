# Weather — Design

- Size: full
- Status: approved 2026-11-30
- From: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
- Split from the web sign-in, AI planning and decisions design at its
  revision 5, one design per delivery part (owner, 2026-11-27). Its
  siblings: the web sign-in and pages design (`2026-11-27-web-sign-in-and-pages-design.md`), the planning loop design (`2026-11-27-planning-loop-design.md`), the decisions design (`2026-11-27-decisions-design.md`). Owner rulings made there carry over.
## What we're building

`pkg/weather`, a framework package for place lookup and the weather for a
place and dates, over Open-Meteo's free API: the forecast up to 14 days
after today (UTC), 13 to 15 days out at the place, and typical weather
(the same dates over five past years) beyond that (owner). It is built on the approved connector design (docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md, "the connector design"),
whose `pkghttp.GetBytes` it uses. It serves a developer building an app on
simplegoapp. The first app is thetraveler, whose planning run checks the
weather through an app tool (the planning loop design); the tool is
thetraveler's design.

## Why

**Problem.** The owner decided, for thetraveler's first slice:
- A suggestion has proper context on where, when, the weather and the
  activity (owner).
- Shared pieces are built in the framework, and the framework's LLM
  package is improved rather than replaced (owner). This is the standing
  rule in recruiter/CLAUDE.md, "Where code lives": reusable API clients
  are authored in simplegoapp's `pkg/`.

The framework has nothing for weather.

**Why now.** thetraveler's suggestions need the weather for a trip's place
and days, including days past any forecast.

**Success.** Each row is checked by the tests named.

| Requirement | Source | Tests |
|---|---|---|
| Weather for a place and dates, forecast or typical | Open-Meteo forecast, archive and geocoding APIs | F1–F4 |
| Existing callers see no change | the framework today | C1 |

## Goals, non-goals, anti-goals

**Goals**

1. `pkg/weather`: place lookup, and forecast or typical weather for a
   place and dates, bounded. Done: F1–F11.
2. Existing callers see no change. Done: C1.
3. No coordinates, place names or provider text reach a framework log line
   or a returned error, on success or failure paths. Done: G1.

**Non-goals**
- Open-Meteo's paid API for commercial apps, hourly weather, and the
  Climate API.
- Caching weather (owner), search results or decisions.
- Directions and travel times between stops. They are thetraveler's design.
- The app's weather tool and how a run uses it.
- A per-caller rate limit or a limiter in front of Open-Meteo (owner).

**Anti-goals**

- An existing consumer breaking on upgrade.
- App code importing Open-Meteo types directly (docs/BEST_PRACTICES.md §6).
- A paid resource appearing without the owner opting in.

## Fit with existing features

This design builds on the connector design, which is approved and not yet
built: `pkghttp.GetBytes` (its §2). It also needs the web sign-in and
pages design's §1 (`pkg/pagectx`). "Delivery" names the parts.

| Thing | Change | What existing callers see |
|---|---|---|
| New `pkg/weather` | A `Service` over Open-Meteo (owner). It imports the leaf `pkg/pagectx` (the web sign-in and pages design's §1) to refuse a page's request. | New. |
| `pkg/weather/CLAUDE.md` | New: the package's pattern, the attribution rule and the non-commercial condition. | Docs only. |
| `docs/BEST_PRACTICES.md` §6 | Gains a line: a client needing a deadline, a size bound, the status, or no redirects (any client with an https-only URL) uses `GetBytes`; `GET` stays for the rest. | Docs only. |

**Consumers.** recruiter (v0.3.1) does not use weather and sees no change.
`app` does not import `pkg/weather`.

## API contract

None to `api/v1/openapi.yml`.

**Go surface**

```go
// package weather
type Place struct {
    Name, Region, Country, TimeZone string
    Latitude, Longitude             float64
}
type Day struct {
    Date       string  // YYYY-MM-DD
    Source     string  // "forecast" or "typical"
    HighC      float64
    LowC       float64
    RainMM     float64
    RainChance int     // percent
    WindKPH    float64 // daily maximum
    Summary    string  // forecast only, from the WMO weather code
}
type Service interface {
    FindPlace(ctx context.Context, name string) ([]Place, error)
    Days(ctx context.Context, latitude, longitude float64, from, to string) ([]Day, error)
}
func NewService(config map[string]interface{}, logger logger.Logger) Service
var ErrInvalid, ErrRateLimited, ErrUnavailable, ErrBadResponse, ErrFromPage error
```

`NewService` returns one value, as the resolver requires
(app/resolver.go:132-133), and panics on bad config naming the key (see
"Construction checks").

**Errors without a status** (designer's call):
- No response at all (a refused, reset or failed connection), or
  `GetBytes`'s 10 s cut, gives `ErrUnavailable`.
- The caller's `ctx` ending, in a wait for a place or mid-request, gives
  `ctx.Err()`.

Each is checked with `errors.Is`.
**Weather (`pkg/weather`)** (owner)

- **`FindPlace`** sends `name`, `count=5`, `language=en` and `format=json`
  to `weather_geocoding_url`, built with `url.Values`, so `&` or `#` in a
  name cannot change the request.
  - It returns at most 5 places, from each result's `name`, `admin1`,
    `country`, `timezone`, `latitude` and `longitude`, in the order
    given; more than 5 are cut to the first 5.
  - A missing `admin1`, `country` or `timezone` is an empty string.
  - A result is dropped when it is not an object, has no or an empty
    `name`, or has a coordinate that is missing, not a number, or outside
    -90 to 90 and -180 to 180, so no unusable `Place` reaches the caller.
  - No `results`, or `"results": null`, gives an empty slice. A body that
    is not a JSON object, or `results` that is present and not an array,
    gives `ErrBadResponse`. Each call sends a request; nothing is
    cached.
  - A `name` outside 1-200 bytes, counted in bytes, one that is only
    spaces, or one that is not valid UTF-8 is `ErrInvalid`.
- **`Days`** gives one `Day` per date from `from` to `to`, inclusive, in
  date order. Dates are `YYYY-MM-DD`. "Today" is the UTC date, read from
  an unexported clock that tests replace, and the day before is allowed
  too, so any place's local today passes (designer's call).
  - **A date at most 14 days after today (UTC)** comes from the forecast.
    The forecast covers a place's local today and 15 days after it, and a
    place behind UTC can be a day behind, so 14 UTC days keeps every place
    inside the window: 13 to 15 days out at the place (owner).
    - one request to `weather_forecast_url`, with `latitude`, `longitude`,
      `start_date`, `end_date` and `timezone=auto`
    - `daily=temperature_2m_max,temperature_2m_min,precipitation_sum,precipitation_probability_max,wind_speed_10m_max,weather_code`
    - `Source` is `forecast`, and `Summary` comes from the WMO weather code
      by a fixed table in `pkg/weather` (designer's call): 0 clear; 1-3
      cloudy; 45 and 48 fog; 51-57 drizzle; 61-67 rain; 71-77 snow; 80-82
      showers; 85 and 86 snow; 95-99 thunderstorm; any other code
      `unknown`
  - **A later date** comes from typical weather (designer's call):
    - The later dates, as one span, are shifted back by whole years. The
      five shifts used are the smallest whose shifted span ends at least 7
      days before today: Open-Meteo's archive data runs 5 days behind
      (open-meteo.com/en/docs/historical-weather-api, read 2026-11-29),
      plus 2 days' margin. One request to `weather_archive_url` per shift:
      always five, whether or not the span crosses 31 December.
    - Each request sends `latitude`, `longitude`, `start_date`,
      `end_date`, `timezone=auto` and
      `daily=temperature_2m_max,temperature_2m_min,precipitation_sum,wind_speed_10m_max`,
      built with `url.Values`. `timezone=auto` gives the same day
      boundaries as the forecast, so a range across day 14 joins cleanly.
    - A date of 29 February maps to 28 February in a shifted year without
      it. A shifted leap year's 29 February that no asked date maps to is
      dropped and enters no mean. Each request's days are matched to the
      asked dates by their shifted date, and its expected length is its
      own span's.
    - `HighC`, `LowC`, `RainMM` and `WindKPH` are each date's mean over
      the years that have that date's value, an unrounded `float64`: the
      sum in shift order divided by the count.
    - `RainChance` is the percentage, rounded to the nearest whole number,
      of the years that have `precipitation_sum` with at least 1 mm, the
      usual wet-day threshold. A `null` year is left out of the count, as
      it is of the means.
    - `Source` is `typical`, and `Summary` is empty.
  - **A range that crosses day 14** is served from both, joined in order.
  - A `Days` call therefore makes at most 6 requests, and runs them
    together.
  - **One failed request fails the call** (designer's call). The error
    returned is the first failure in time. The call's other requests are
    then cancelled: one still waiting for a place is never sent, and one
    already sent stops being read and frees its place, though Open-Meteo
    has already counted it. Each place is released by its deferred call on
    return, error and `ctx` ending. A request goroutine does not recover a
    panic: none is expected, since parsing returns errors, and an
    unrecovered panic ends the process like any Go panic.
    A caller's `ctx` ending after the first failure still returns that
    failure.
- **Checks before any request**, each `ErrInvalid`:
  - a date that is not exactly `YYYY-MM-DD` and a real calendar date
  - `from` after `to`
  - more than 14 days
  - a date before yesterday (UTC), or more than two years ahead
  - a latitude outside -90 to 90, or a longitude outside -180 to 180
  - a latitude or longitude that is NaN or infinite

  Each request asks for at most 6 daily variables over at most 14 days.
  Open-Meteo counts one such request as one call; it counts more than 10
  variables or more than 2 weeks as several (open-meteo.com/en/pricing).
- **A page's request** (designer's call, after the owner's rule that a
  page never spends): `FindPlace` and `Days` return `ErrFromPage` on a
  context `pagectx.Guard(ctx)` refuses, a marked one or any context derived
  from one. It is
  the first check, before the input checks and before `ctx` itself, and
  no request is sent. So an anonymous
  page, or a domain service it calls, cannot use up Open-Meteo's per-IP
  limits for every planning run. The planning loop's runs are not marked,
  so their weather tool works.
- **Places.** Each request takes its own place, one of 16 per instance,
  and sends as soon as it has it. It never holds a place while waiting for
  another. It waits for its place until `ctx` ends. Each response is read
  through `GetBytes`, at most 256 KiB, in at most 10 s.
- **No cache and no limiter** (owner). Typical runs make 1 to 6 requests,
  far inside Open-Meteo's limits. Runs that call the weather tool on every
  handler slot can reach its per-minute limit first, then its hourly or
  daily limit (see "What breaks first"). Weather is then off until that
  window resets (see "Failure and rollback").
- **Errors.** None holds the response body, and the log line holds the
  status only.
  - A context marked as a page's gives `ErrFromPage`, before any request.
  - A `429` gives `ErrRateLimited`.
  - A `5xx`, no response, `GetBytes`'s 10 s, or any other `GetBytes`
    error gives `ErrUnavailable`. That includes a body over 256 KiB:
    `GetBytes` returns a plain error for it, with no sentinel to tell it
    from a lost connection (connector design §2), and the app sees
    "weather unavailable" either way (designer's call). The
    caller's `ctx` ending gives `ctx.Err()`.
  - These give `ErrBadResponse`, with the body left unread for a status:
    - a `3xx`, or any other `4xx`
    - a body that is not JSON, or valid JSON that is not an object
    - a missing `daily` object, `time` array or asked-for variable array,
      or a value of the wrong type (a string where a number belongs)
    - `time` dates other than the ones asked for, a date twice, or a
      forecast `time` out of order
    - daily arrays of unequal length, or of a length other than the dates
      asked for
  - Every error is the sentinel with fixed text. It never wraps the
    transport error, whose text holds the request URL with its place name
    and coordinates (designer's call).
  - **Nulls.**
    - A `null` `precipitation_probability_max` in a forecast gives a
      `RainChance` of -1, unknown.
    - Any other forecast `null` gives `ErrBadResponse`.
    - In typical weather, a `null` year is left out of that value's mean.
      `ErrBadResponse` comes only when no year has it.
- **Attribution.** Open-Meteo's data is CC BY 4.0. An app shows "Weather
  data by Open-Meteo.com" where it shows the weather;
  `pkg/weather/CLAUDE.md` says so.
- **Non-commercial use only** (owner). The free API is for non-commercial
  apps. thetraveler is a personal, non-commercial app. `pkg/weather/CLAUDE.md`
  states the condition beside attribution: a commercial app needs
  Open-Meteo's paid API, which is a key, a secret and a bill, and so its
  own design.

**Places.** The 16 weather places are a buffered channel. A place is
taken before its request and released by a deferred call on return, error
and `ctx` ending. They bound concurrency, not rate: at most 16 sockets and
16 × 256 KiB = 4 MiB of response in flight, enough for two six-request
`Days` calls and four `FindPlace` calls at once, without the 384
concurrent requests the worst case would otherwise open (designer's
call).

## Data model and migrations

None. `pkg/weather` stores nothing, and caches nothing (owner).

## Scaling

**Load.** thetraveler, with figures from the owner: 20 suggestion runs a
day while planning, in bursts of 5 runs a minute for up to 2 minutes, held
to 10 times that. A typical run makes one `FindPlace` call and calls the
weather tool once or twice, each a `Days` call of 1 request (forecast) or
5 to 6 (typical).

| Bound | Value |
|---|---|
| Weather | 16 requests in flight; 6 requests per `Days` call; 256 KiB per response; 14 days per call |

**Per run, from the app's handlers, at most** (the planning loop design's
default of 6 steps):

| | Model calls | Searches | Handler runs | Bytes out | Bytes in |
|---|---|---|---|---|---|
| Weather, from the handlers | none | none | — | 40 calls × 6 requests at worst, each a few hundred bytes; typically 1-6 requests | 256 KiB per request at most; typically 2 KB |

**Per day.** 20 runs × (1 `FindPlace` + 1 to 2 `Days` calls of up to 6
requests) is 40 to 260 requests; at 10 times, 400 to 2,600, against
Open-Meteo's 10,000.

**Per minute.** The stated burst, 5 runs a minute, is 10 to 65 requests.
At 10 times, 50 runs a minute would be 100 to 650, past 600 at the worst
corner. The planning loop design's 8 `Chat` places bound how many runs
start: 8 × 60 / d a minute for runs of d seconds. No run length is
measured yet (the planning loop design's L21 will measure its steps). At
the worst corner, 13 requests a run, the minute limit is reached when d
falls under about 10 s; then weather answers `ErrRateLimited` for the
rest of that minute. That case is inside the owner's no-limiter ruling.

**Per month.** 1,200 to 7,800 requests at the stated load, 12,000 to
78,000 at 10 times, at $0, against 300,000. Only a daily limit hit on
every day of a month reaches it.

**Hot paths.**
- Weather: 1 to 6 requests, together.

**Concurrency.** The shared state is the place channel. The service is
safe to call from many goroutines.

**Memory.**
- Weather holds 16 × 256 KiB in flight.

**What breaks first.** Open-Meteo's 600 calls a minute per IP.
- The stated load stays inside every limit. The 10× burst stays inside it
  at typical run lengths, held by the 8 `Chat` places (see "Per
  minute").
- The worst case: 8 concurrent `Chat` runs (the planning loop design's
  places) whose steps each call the weather tool on all 8 handler slots
  for typical weather send up to 8 × 8 × 6 = 384 requests within a few
  seconds. Two such waves in a minute pass 600, and weather answers
  `ErrRateLimited` for the rest of that minute.
- The hourly 5,000 needs about 21 such runs in an hour, and the daily
  10,000 about 42 in a day. After a daily limit, weather is off until
  Open-Meteo's day resets.
- A failed request cancels the rest of its `Days` call. That saves only
  the requests still waiting for a place; ones already sent count. Later
  tool calls in the same minute still send, by the owner's no-limiter
  ruling.

## Infrastructure and dependencies

**Libraries.** None new from outside. `pkg/weather` imports `net/url` and
two packages from other designs, both unbuilt: `pkghttp.GetBytes` (the
connector design's §2) and `pkg/pagectx` (the web sign-in and pages
design's §1). It imports nothing else from a sibling design.
`pkghttp.GET`, the path BEST_PRACTICES §6 gives REST clients, is not used:
it takes no `ctx`, has no body cap, follows redirects and returns no
status (pkg/http/http.go). §6 gains a line that a client needing a
deadline, a size bound, the status or no redirects uses `GetBytes`.

**Services.**
| Service | Unit price | Limits |
|---|---|---|
| Open-Meteo forecast, archive and geocoding (owner) | $0 for non-commercial use, with no key or sign-up; CC BY 4.0 attribution | 600 calls a minute, 5,000 an hour, 10,000 a day, 300,000 a month, per IP address (open-meteo.com/en/terms and /en/pricing, read 2026-11-27). A host whose IP is shared with others may reach them sooner. |

**Hosting.** The host is thetraveler's to choose.
- Open-Meteo's limits are per IP address, so a host on a shared IP, or two
  instances behind one IP, should expect to reach them sooner.

**Config keys**, read from the flat map; an app declares the ones it uses.
An empty or zero value of a declared key means its default (owner).

| Key | Required | Default | Meaning |
|---|---|---|---|
| `weather_forecast_url` | no | `https://api.open-meteo.com/v1/forecast` | Test seam. |
| `weather_archive_url` | no | `https://archive-api.open-meteo.com/v1/archive` | Test seam. |
| `weather_geocoding_url` | no | `https://geocoding-api.open-meteo.com/v1/search` | Test seam. |

**Construction checks.**
- `weather.NewService` panics, with `ENV=PRODUCTION`, on a URL not starting
  with `https://`.

**Secrets.** None: Open-Meteo needs no key.

**Switching off** (owner).

| Resource | To switch off | Who | What stays |
|---|---|---|---|
| Weather | Remove `weather.NewService` and the tool that uses it. | the developer | Nothing; Open-Meteo holds no account. |

**Owner tasks.** None.

## Security

**Callers.** `pkg/weather` is called by app code, never by a route of its
own.

**Where data goes** (owner).

| Data | Sent to | Kept by |
|---|---|---|
| Coordinates, dates and place names | Open-Meteo | Under Open-Meteo's terms; no account or key ties them to the app. |

**Logs.**
- Weather: the call (place lookup or days), the number of days, duration
  and, on failure, the status.
- Never logged: coordinates, place names or provider error bodies.

**Rate limiting.** None per caller and no rate limit (non-goal, owner).
The 16 places bound concurrency per instance, not rate.

## Failure and rollback

| Failure | Behaviour |
|---|---|
| Open-Meteo down or rate-limiting, including its per-minute, hourly or daily limit (owner) | `ErrUnavailable` or `ErrRateLimited` from `pkg/weather`; the call's other requests are cancelled. The app's tool returns it through `llm.Errorf` ("weather unavailable"), and the run goes on without it. After the minute limit, weather returns the next minute; after a daily limit, it stays off until Open-Meteo's day resets. |
| A page request reaches weather through a domain service | `ErrFromPage`, before anything is sent. |
| A bad release | An app goes back to the previous tag. Nothing is stored, so there is nothing to undo. |

## How we'll know it works

All tests run in `go test ./... -count=1 -race`. None needs Open-Meteo or a
network, except F9, which skips unless `WEATHER_LIVE=1`. Open-Meteo is a
fake server reached through the URL seams. Tests replace the clock in
`pkg/weather`.
Every bound is tested on both sides: at the limit, accepted, and one past
it, refused (owner). Every declared-but-empty config key is tested to give
its default.

**Weather** (package `weather`, a fake Open-Meteo server)

**Fixtures** (designer's call). The builder runs F9 once with
`WEATHER_LIVE=1` before opening the PR, and commits its recordings in
`pkg/weather/testdata/recorded/` with the URLs and the date. They pin
Open-Meteo's response shape: field names, units and the `time` format. F9
records through a test server that forwards each request to Open-Meteo and
saves the response under its path and query, with the recording's date in
a README. F11 serves those files by path and query, on a clock set to that
date. Every
other F test uses responses written by hand in that shape, in
`pkg/weather/testdata/` with a README saying they are hand-written; F3's
and F7's expected values are computed by hand from them. The hang cases
use a fake that blocks until its request's context ends, so no test waits
on a wall clock.

- F1. `FindPlace`:
  - It sends `name`, `count=5`, `language=en` and `format=json`.
  - It maps each result's fields into `Place`.
  - No `results` gives an empty slice; a second call for the same name
    sends a second request.
  - A result with no `admin1` maps to an empty `Region`; a result with no
    `latitude` is dropped; seven results come back as the first five.
  - A name of only spaces and one that is not valid UTF-8 give
    `ErrInvalid` with no request.
  - ASCII names of 1 and 200 bytes are sent; an empty one and one of 201
    bytes give `ErrInvalid` with no request. A name of 65 three-byte runes
    and 5 ASCII bytes (200 bytes) is sent; one more ASCII byte gives
    `ErrInvalid`.
- F2. `Days` within 14 days (UTC): one forecast request with the six daily
  variables, `timezone=auto` and the dates. Each `Day` has
  `Source: forecast` and the `Summary` for its weather code. A table test
  runs every code from -1 to 100 against the named groups and their exact
  words (`clear`, `cloudy`, `fog`, `drizzle`, `rain`, `snow`, `showers`,
  `thunderstorm`, `unknown`), which are the returned values.
- F3. Typical weather, on a test clock of 2026-11-27:
  - 60 days out: five archive requests, one per year shift, for the same
    dates, each with exactly `latitude`, `longitude`, `start_date`,
    `end_date`, `timezone=auto` and the four daily variables. The means and
    `RainChance` equal hand-computed values from the fixtures.
  - 2026-12-28 to 2027-01-03: five requests, the first for 2025-12-28 to
    2026-01-03, each one span.
  - 2028-02-28 to 2028-03-01: in a shifted year without 29 February, the
    request covers 28 February to 1 March, and 29 February takes 28
    February's values. The length check counts that request's own span.
    Shift 1 would end in 2027, in the future, so the five requests are for
    2026, 2025, 2024, 2023 and 2022; 2024's spans 3 days.
  - The 7-day edge. Each case asserts all five requests' `start_date` and
    `end_date`:
    - 2027-11-14 to 2027-11-20 uses shifts 1 to 5, since shift 1 ends
      exactly 7 days before today.
    - 2027-11-15 to 2027-11-21 uses shifts 2 to 6, the first for
      2025-11-15 to 2025-11-21.
    - 2028-11-21 to 2028-11-27 uses shifts 3 to 7.
  - 2027-02-27 to 2027-03-02, which shifts into 2024: that request covers
    2024-02-27 to 2024-03-02, five days, and 2024-02-29 is dropped from
    every mean, which equal hand-computed values over the asked four.
- F4. A range across day 14 gives forecast days, then typical days, in
  date order, from six requests made together. On the test clock,
  2026-12-11 is `forecast` and 2026-12-12 is `typical`.
- F5. Checks before any request:
  - At the limit, accepted: 14 days, yesterday (UTC), two years ahead, a
    latitude of 90 and a longitude of -180.
  - One past, each `ErrInvalid`: 15 days; two days ago; two years and a day
    ahead; a latitude of 90.01; `from` after `to`; a date that does not
    parse.
  - NaN and +Inf as latitude, and -Inf as longitude, each `ErrInvalid` with
    no request.
- F6. Places:
  - 17 concurrent requests against a fake that blocks: 16 reach the
    server. After each ends on an error, the next one does.
  - With eleven places taken, a six-request `Days` call has five requests
    reach the blocking fake at once, and the sixth after one place frees.
  - Four concurrent six-request `Days` calls against a fake that answers
    after 100 ms each return all their days, with at most 16 requests in
    flight.
- F7. Failures:
  - `429` gives `ErrRateLimited`.
  - A `400` with a JSON body, for both `FindPlace` and `Days`, and a `302`
    give `ErrBadResponse`.
  - A `null` in one year's `temperature_2m_max` leaves that year out of the
    mean; `null` in every year gives `ErrBadResponse`. A `null`
    `precipitation_probability_max` in a forecast gives `RainChance` -1.
  - A `null` in one year's `precipitation_sum`, with two of the other four
    years at 1 mm or more: `RainChance` 50, and `RainMM` the mean of four.
  - A `null` for one date inside one year's array: that date's means are
    over four years, the other dates' over five.
  - A forecast `null` in each of `temperature_2m_max`, `temperature_2m_min`,
    `precipitation_sum`, `wind_speed_10m_max` and `weather_code`: each
    `ErrBadResponse`. An all-years `null` in each typical variable: each
    `ErrBadResponse`.
  - Response shapes, each `ErrBadResponse` and never a panic: equal arrays
    of the wrong length; a missing `daily`, `time` or variable array; a
    string where a number belongs; `time` holding an unasked date or one
    date twice; a forecast `time` out of order; `[]` and `null` bodies.
  - One of five archive requests answers `429` while another blocks:
    `ErrRateLimited`, and the blocking fake sees its request's context end.
    Then three concurrent six-request `Days` calls against a blocking fake
    put exactly 16 requests in flight, so every place was freed.
  - First failure in time: the fake holds shift 3's `429` and the
    forecast's `500`, and releases one first, in each order; each order
    returns the first released (`ErrRateLimited`, then `ErrUnavailable`).
  - A refused connection and a hang, with markers in `name` and the
    coordinates: the returned error holds neither.
  - `503`, a refused connection and a `GetBytes` error give
    `ErrUnavailable`. The 10 s cut itself is `GetBytes`'s, tested in the
    connector design's G1.
  - A `ctx` cancelled while waiting for a place, and mid-request, gives
    `ctx.Err()`.
  - A body of exactly 256 KiB is parsed. One byte more gives
    `ErrUnavailable`. A non-JSON body and unequal arrays give
    `ErrBadResponse`.
  - A log line holds the status and none of the coordinates or place
    names.
- F8. `NewService`:
  - With `ENV=PRODUCTION`, an `http://` value of each of the three URL
    keys panics, naming that key. The check is case-sensitive on
    `https://`.
  - A non-string value (`5`, `true`) of each key panics, naming it.
  - Outside production, and with `ENV` unset, an `http://` URL is
    accepted.
  - Declared but empty URLs use the defaults, read back through the
    service's unexported URL fields from a test in package `weather`.
- F9. Live, only when `WEATHER_LIVE=1`, run by the builder before the PR
  and before each release of `pkg/weather`, its output pasted in the PR
  description:
  - `FindPlace("Lisbon")`: the first result's `TimeZone` is
    `Europe/Lisbon`.
  - `Days` 3 days ahead: three days, `Source` `forecast`, `Summary` set,
    `RainChance` -1 or 0-100.
  - `Days` 60 days ahead: `Source` `typical`, `Summary` empty.
  - A 3-day range from today + 14: in date order, with both sources.
  - It records the fixtures F11 replays.
- F10. A context marked by `pagectx.Mark`, a child of it and a grandchild:
  `FindPlace` and `Days` each give `ErrFromPage`, with no request. A marked
  context with an invalid name, and one already cancelled, also give
  `ErrFromPage`. On the same service, an unmarked call succeeds.
- F11. The recorded responses, replayed on a clock set to the
  recording's date: each request the service sends matches a recorded
  path and query, and the results pass F9's assertions.

**Test notes for the plan** (owner's triage rule, 2026-11-29). Cases the
implementation plan must cover; each tests a behaviour stated above:
- F5: latitude -90 and longitude 180 accepted; -90.01, 180.01 and -180.01
  refused with no request; a date table over 2026-02-30, 2026-1-5, an
  empty string, a date with a time part and one with spaces.
- F7: a failure, then the caller's `ctx` cancelled before the call returns,
  gives the failure's sentinel; a six-request call with 15 places taken
  whose one sent request fails leaves the other five unsent.
- F7: `RainChance` over three years with one and two wet (33 and 67), and
  years at exactly 1.0 mm (counts) and 0.99 mm (does not).
- F1 and F7: each malformed `results` shape and each status case runs
  against `FindPlace` as well as `Days`.
- F8: an absent key, `nil`, `0` and `false` each read back the default;
  `5` panics.
- F11: the sent query strings equal the recorded ones apart from the host.

**Logs**

- G1 (this part). With a recording logger, coordinates and place names are
  markers. The runs that carry them: a successful `FindPlace` and `Days`,
  and every weather failure row the fake can produce, including an
  Open-Meteo `500` echoing the markers. No marker appears in any log line
  or returned error.

**Compatibility**

- C1. Every existing test passes. An app with no weather service behaves
  as before.

**Evidence a reviewer sees.**
- The test output naming every F, G and C test.
- The committed fixtures, with their source URLs and dates.
- F9's output from the release check.

## Approaches

Numbers are the combined design's.
**13. Weather**

| Option | Pros | Cons |
|---|---|---|
| **Open-Meteo, with no cache and no limiter (picked, owner)** | Free for non-commercial use, no key, forecast and archive and geocoding from one provider, and little code. | Runs that call weather on every handler slot can reach its per-minute limit, and many such runs its hourly or daily one; a commercial app needs its paid API. |
| Open-Meteo with a cache and minute, hour and day limits | Never reaches Open-Meteo's caps. | A cache, a single-flight guard and three windows to build and test, for load nobody expects. |
| A keyed weather API | Higher limits. | A new secret and a bill. |

**16. Where the shared pieces live**

| Option | Pros | Cons |
|---|---|---|
| **A framework package, `pkg/weather` (picked, owner's standing rule)** | Every app gets the bounds and error rules once. | The framework grows before a second app uses it. |
| A thin client inside thetraveler | Less framework surface now. | Against recruiter/CLAUDE.md's "Where code lives", and it would move later. |

## Delivery

One PR. After it merges, it is tagged with the next minor version and
recruiter is bumped to the tag (evidence, not a gate).

- **§1 `pkg/weather`.** Needs the connector design's §2 (`GetBytes`) and
  the web sign-in and pages design's §1 (`pkg/pagectx`).
  - `pkg/weather`, its fixtures and `pkg/weather/CLAUDE.md`.
  - BEST_PRACTICES §6's line for `GetBytes`.
  - Tests F1–F11, G1, and C1.

## Decisions
- Shared pieces go in the framework **(owner)**.
- A planning run has proper context on where, when, the weather and the
  activity **(owner)**.
- `pkg/weather` over Open-Meteo is part of this design, with no cache and
  no limiter; a run that calls weather dozens of times at 10 times the load
  may switch it off until Open-Meteo's window resets **(owner)**.
- An empty or zero declared config value means its default **(owner)**.
- thetraveler is a personal, non-commercial app, so Open-Meteo's free API
  applies **(owner)**.
- Bursts last up to 2 minutes **(owner)**.
- Every bound is tested at the limit and one past it **(owner)**.
- G1 covers failure paths **(owner)**.
- Switching off, one line per resource **(owner)**.
- Weather errors are fixed-text sentinels; any unmapped status is
  `ErrBadResponse`; nulls as listed **(designer's call)**.
- Weather requests each take their own place and never wait holding one
  **(designer's call)**.
- Weather's "today" is the UTC date, with the day before allowed
  **(designer's call)**.
- Errors without a status: no response or the service's own deadline is
  `ErrUnavailable`; the caller's `ctx` is `ctx.Err()`
  **(designer's call)**.
- The weather rules: forecast to day 14 (UTC); typical weather from five whole
  year shifts of the span; 14 days per call; one place per request, 16 in
  flight **(designer's call)**.
- Places are buffered channels released by defer **(designer's call)**.
- Fixtures: F9's recordings pin the shape; every other F test uses
  hand-written responses in that shape **(designer's call)**.
- Any `GetBytes` error, an oversized body included, gives `ErrUnavailable`
  **(designer's call)**.
- The first failure in time wins a `Days` call; the rest are cancelled
  **(designer's call)**.
- `FindPlace`: missing text fields are empty, a result missing a
  coordinate is dropped, at most 5 results; a name of only spaces or not
  UTF-8 is `ErrInvalid` **(designer's call)**.
- The page check comes first, on any context derived from a marked one;
  the sentinel is `pagectx.ErrFromPage`, which `pkg/weather` aliases as
  its `ErrFromPage` **(designer's call)**.
- The forecast serves dates up to 14 days after today (UTC), 13 to 15
  days out at the place **(owner)**.
- `FindPlace` drops a result with no name or an unusable coordinate; a
  body that is not an object, or a non-array `results`, is
  `ErrBadResponse` **(designer's call)**.
- Typical means are unrounded `float64`; the `Summary` words are the
  returned values **(designer's call)**.
- The 16 places bound concurrency and memory, not rate
  **(designer's call)**.
- From round 3, a missing test case for a stated behaviour goes to "Test
  notes for the plan" **(owner)**.
- Each new constructor returns one value and panics on bad config
  **(designer's call)**.
- A page's marked context makes `FindPlace` and `Days` return
  `ErrFromPage`, so anonymous traffic cannot spend Open-Meteo's per-IP
  limits **(designer's call)**.
- The WMO code groups as listed, with `unknown` for any other code; a
  typical `RainChance` counts only the years that have the value; NaN and
  infinite coordinates are `ErrInvalid` **(designer's call)**.
- Retries, places and redirects stay per package: weather does not retry,
  and its place channel is a few lines **(designer's call)**.
## Left to the builder

- File names and unexported names in `pkg/weather`.

- Log field names beyond those listed under "Security".
- The wording of `pkg/weather/CLAUDE.md`.
## Design review

Panel: BLD, GOAL, QLT, SCL, INF, SEC, FUN. Why: full design with no screen.

Rounds 1-5 are the combined design's. Each line kept here concerns this part; a line that concerns several parts is kept in each.

Round 1:
- GOAL-1 Goal 7 is only checked by marker tests on paths the design chose: owner: G1 runs every failure row the fakes can produce
- GOAL-3 Why now rests on one unbuilt consumer; the cheapest alternative is not weighed: defended: the owner's standing rule puts reusable API clients in the framework, and the owner chose Jev
- SCL-5 Burst duration and per-run calls and bytes not stated: owner: bursts last up to 2 minutes
- INF-6 No way stated to switch off the paid resources: owner: one switch-off line per resource
- BLD-4 The design panics on bad config where pkg/llm returns errors: revised Infrastructure and dependencies
- FUN-11 G1 covers no failure path; the 512-byte provider-message log is unchecked: revised Security

Round 2:
- SCL-10 Place counters and the exchange limiter have no stated lock, release or window: revised API contract
- QLT-9 The new constructors return two values; the resolver accepts one: revised Infrastructure and dependencies
- FUN-13 No test shows a place or exchange slot is freed after a failure: revised API contract
- FUN-14 Config defaults are unreachable for declared keys: owner: empty or zero means the default; llm_zdr is read as text
- FUN-19 Every limit is tested one past only: revised How we'll know it works

Round 3:
- SCL-13 Concurrent weather cache misses each fetch: owner: the weather cache is dropped
- SCL-14 The weather limiter ignores Open-Meteo's hour and day: owner: no limiter; a pathological run may switch weather off until the window resets
- INF-12 Open-Meteo's hour and day limits are unguarded: owner: no limiter; a pathological run may switch weather off until the window resets
- BLD-18 No named error for a failure with no response, or a caller's context ending: revised API contract
- BLD-19 A weather place and the limiter: per call or per request: revised API contract
- BLD-22 Revision 3's choices are missing from Decisions: revised Decisions
- FUN-23 Concurrent weather misses each fetch: owner: the weather cache is dropped
- FUN-24 Typical weather across 31 December and 29 February breaks the request count: revised API contract

Round 4:
- SEC-22 A weather transport error's text holds the request URL, place and coordinates: revised API contract
- FUN-31 F6's places case cannot fail, and concurrent multi-request Days calls are untested: revised How we'll know it works
- FUN-32 The 7-day shift rule and the day-15 split are unpinned, and daily nulls are open: revised How we'll know it works
- BLD-26 Weather maps only 429 and 5xx: revised API contract
- BLD-28 Two choices have no Decisions line: weather's UTC 'today' and Decide's fixed data settings: revised Decisions

Round 5:
- BLD-31 Weather: the archive request's parameters are not listed; only the forecast's are: revised API contract
- QLT-28 Retry-wait, place pools and the no-redirect client are written three times across pkg/llm, pkg/decide and pkg/weather: defended: retries, places and redirects stay per package; weather does not retry and shares GetBytes's client
- SCL-22 'What breaks first' for weather names the hourly and daily limits; the 600-a-minute limit breaks first, within seconds: revised Scaling
- SEC-27 An anonymous page may call pkg/weather with no rate limit and can use up Open-Meteo's per-IP daily quota for every planning run: revised API contract
- FUN-44 A Days call where some of its up to six concurrent requests fail has no stated outcome, cancellation or error precedence: revised API contract
- FUN-45 Weather leaves open the RainChance denominator with nulls, an unmapped weather code, and NaN or infinite coordinates: revised API contract

Round 6:
- GOAL-4 Goal 1's F3, F4 and F7 need responses for fixed 2026-11-27 dates and nulls that F9's live recordings cannot hold: revised How we'll know it works
- GOAL-5 F7's 'the next call's 16 requests' cannot happen: a Days call makes at most 6 requests and FindPlace makes one: revised How we'll know it works
- GOAL-6 Decisions names an exchange limiter that has no section in this design, next to the non-goal that rules out a limiter: revised Decisions
- BLD-32 A broken sentence fragment sits between the intro and the test list: revised How we'll know it works
- BLD-33 Two Decisions lines describe things this design does not have and contradict its no-limiter rule: revised Decisions
- BLD-34 GetBytes gives weather no way to tell a too-large body from a failed connection: revised API contract
- QLT-29 Decisions names an exchange limiter and a retention key that pkg/weather does not have, against its own no-limiter ruling: revised Decisions
- SCL-23 The 10x burst reaches Open-Meteo's 600-a-minute limit; the design compares it only to the daily 10,000: revised Scaling
- SCL-24 Cancelling a Days call's siblings does not un-spend requests already sent; the quota claim holds only for queued ones: revised Scaling
- INF-13 Load figures do not derive, omit geocoding, and the 10x burst reaches the 600-a-minute limit the text calls far inside: revised Scaling
- INF-14 Decisions names an exchange limiter and a data retention key that this design does not have: revised Decisions
- INF-15 The free tier is for non-commercial use, and the design does not say who checks that or tell the developer: owner: thetraveler is a personal, non-commercial app; pkg/weather/CLAUDE.md states the condition
- FUN-46 The 'first non-cancellation error in forecast-then-shift order' rule is racy, and F7 never tests the order: revised API contract
- FUN-47 Forecast nulls other than precipitation_probability_max, and typical nulls in other variables, have no test: revised How we'll know it works
- FUN-48 Days response-shape failures are tested only for 'unequal arrays'; missing keys, wrong types and wrong dates are open: revised API contract
- FUN-49 FindPlace leaves open a result with missing fields, more than 5 results, and names that are not search terms: revised API contract
- FUN-50 The leap-day case is tested in one direction only; a shifted leap year adds a day nobody asked for: revised API contract
- FUN-51 F2 tests five weather codes; the table's range edges can be off by one with every test passing: revised How we'll know it works
- FUN-52 The fixtures cannot come from F9's first run: F3's spans and every failure case are not recorded by it: revised How we'll know it works
- FUN-53 F9 asserts only that responses 'all parse', and it is the only check against the real Open-Meteo: revised How we'll know it works
- FUN-54 F7's 'hang past 10 s' and '100 ms' assertions name no timing seam: revised How we'll know it works
- FUN-55 The order of the ErrFromPage check against ErrInvalid and an ended ctx is open, and F10 uses only a directly marked context: revised API contract
- FUN-56 A config value of the wrong type, or a URL that is not a URL, has no stated outcome: revised How we'll know it works
- FUN-57 A dangling sentence at the head of the section: 'it, refused (owner)': revised How we'll know it works

Round 7:
- GOAL-7 F5 tests the coordinate bounds on one side only, so Goal 1 can pass F1–F11 with no longitude range check: owner: triage: moved to Test notes for the plan
- BLD-35 FindPlace's response handling is silent on a missing name, wrong-typed fields and out-of-range coordinates: revised API contract
- BLD-36 F1's "200-byte name of 3-byte runes" cannot exist, so the boundary test cannot be written as stated: revised How we'll know it works
- BLD-37 The precision of typical-weather means is open, and F3 compares with "equal": revised API contract
- BLD-38 How F9's recordings are captured and replayed, and what F11 asserts, are not named: revised How we'll know it works
- BLD-39 The Summary words are fixed in the API contract and left to the builder in "Left to the builder": revised Left to the builder
- QLT-30 Outbound calls skip the documented REST-client path (pkghttp.GET); the section does not say why: revised Infrastructure and dependencies
- QLT-31 The page guard and a same-named ErrFromPage sentinel are written in three packages: revised API contract
- SCL-25 16 weather places has no number behind it and does not bound the per-minute rate it is said to bound: defended: the 16 places bound concurrency and memory, not rate
- SCL-26 The 10x per-minute bound rests on a 'typical 30 s run' that neither design states or measures: revised Scaling
- INF-16 No monthly total, though Services lists a 300,000-a-month limit: revised Scaling
- INF-17 The 'typical 30 s run' that sets the 10x per-minute figure has no source: revised Scaling
- INF-18 Libraries line omits pkg/pagectx, which Fit says pkg/weather imports: revised Infrastructure and dependencies
- FUN-58 Two cancellation rules have no test: ctx ending after the first failure, and a queued sibling never sent: owner: triage: moved to Test notes for the plan
- FUN-59 F5 tests one side of longitude and latitude, and one date-parse form; the owner's both-sides rule is unmet: owner: triage: moved to Test notes for the plan
- FUN-60 RainChance rounding and the 1 mm threshold are never exercised by a test that can fail on them: owner: triage: moved to Test notes for the plan
- FUN-61 FindPlace's malformed-body outcomes are open, and F7's status cases name Days only: revised API contract
- FUN-62 F8 never tests an absent key or a zero value, which the owner ruling says mean the default: owner: triage: moved to Test notes for the plan
- FUN-63 A panic in a request goroutine is claimed released but never tested, and its outcome is not stated: revised API contract
- FUN-64 The day-15 split uses the UTC date; no test or live check covers a place whose local date is behind it: revised API contract
- FUN-65 The 7-day archive gap and the 1 mm wet-day threshold are chosen with no reason: defended: the 7-day gap is the archive's 5-day delay plus 2 days; 1 mm is the wet-day threshold
- FUN-66 F11 pins response shape only; the request parameters the live run proved are not compared to what the code sends: owner: triage: moved to Test notes for the plan

Round 8:
- GOAL-8 Revision 8 moves the forecast edge to 14 UTC days, but the owner's line still says the forecast reaches 15 days out: owner: the forecast serves dates up to 14 days after today (UTC), 13 to 15 days out at the place
- GOAL-9 Revision 8 promises a BEST_PRACTICES §6 line for GetBytes, but no Delivery part or Fit row ships it: revised Fit with existing features

Round 9:
- SEC-28 The new §6 line drops redirect refusal, so a client with an https-only URL is sent to GET, which follows redirects: revised Fit with existing features

Round 10:

Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 10
