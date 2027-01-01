# pkg/weather — place lookup and daily weather over Open-Meteo

`FindPlace` looks a place up by name (at most 5 results). `Days` gives one
`Day` per date, at most 14 dates a call: the forecast up to 14 days after
today (UTC), and typical weather after that, the mean of the same dates in
five past years. Open-Meteo's types never leak: callers see `Place` and `Day`.

There is no cache, no rate limiter and no retry. Those are the owner's
rulings, so adding one is a design change, not a fix. Design:
`docs/superpowers/specs/2026-11-27-weather-design.md`.

## Conditions of use

- **Attribution.** Open-Meteo's data is CC BY 4.0. An app shows
  "Weather data by Open-Meteo.com" where it shows the weather.
- **Non-commercial use only.** The free API is for non-commercial apps. A
  commercial app needs Open-Meteo's paid API, which is a key, a secret and a
  bill, and so its own design.
- **Open-Meteo's limits are per IP address:** 600 calls a minute, 5,000 an
  hour, 10,000 a day and 300,000 a month. Apps or instances behind one IP
  share them. Past one, calls return `ErrRateLimited` until that window
  resets.
- **The 16 places bound concurrency and memory, not rate.** At most 16
  requests of at most 256 KiB each are in flight per `Service`; nothing here
  keeps an app under the limits above.
- **One request counts as one call** while it asks for at most 10 daily
  variables over at most 14 days. A forecast asks for 6 and an archive request
  for 4. Keep both bounds when adding a variable. One request passes the
  second: 14 dates of typical weather across the end of February are 15 days
  in a past leap year, and Open-Meteo may count them as more than one call.

## Config

| Key | Default |
|---|---|
| `weather_forecast_url` | `https://api.open-meteo.com/v1/forecast` |
| `weather_archive_url` | `https://archive-api.open-meteo.com/v1/archive` |
| `weather_geocoding_url` | `https://geocoding-api.open-meteo.com/v1/search` |

All three are optional, and an empty or zero value means the default.
`NewService` panics, naming the key, on any other value that is not a string
and, with `ENV=PRODUCTION`, on a URL that does not start with `https://`. The
keys are also the test seam.

## Rules for a change

- **The page guard is the first check of every method,** before the input
  checks and before `ctx` itself. `ErrFromPage` is `pagectx.ErrFromPage`, not a
  new error. See `pkg/pagectx/CLAUDE.md`.
- **Every request goes through `send`.** It takes its own place, and never
  waits for anything else while it holds one, or calls could block each other
  for good.
- **A failure is recorded while its place is still held, and a request checks
  its context again after it takes a place.** Together they keep a request
  that was waiting from being sent once its call has failed. The first failure
  in time is the one returned.
- **Every returned error is one of the sentinels or the caller's `ctx.Err()`,
  as itself.** Never wrap or return a transport error: its text holds the URL,
  with the place name and the coordinates.
- **Test `ctx.Err()`, not `errors.Is(err, context.DeadlineExceeded)`.**
  `GetBytes`'s own 10 s cut matches the second too, and it is `ErrUnavailable`.
- **Never move a date to a past year with `AddDate` alone; use `shiftDate`.**
  `AddDate` turns 29 February into 1 March in a year without it, where the
  right date is 28 February.
- **Daily numbers have no range check.** A forecast's values, its rain chance
  included, are what Open-Meteo sent, and a typical day's are the mean of
  that, however absurd: a mean of huge values can be infinite, which
  `encoding/json` refuses. Making one `ErrBadResponse` is a design change.
- **The log line holds the call, the day count, the duration and, on failure,
  the HTTP status, and nothing else:** no coordinate, place name, URL, error
  text or part of a body. A call refused by the page guard or an input check
  logs nothing.

## Tests

Tests run against a local `httptest` fake through the three URL keys.
`testdata/README.md` has the rules for its files. `service` has two unexported
seams, which a test sets after `NewService`:

- **`now`** is the clock that "today (UTC)" comes from. The fake's service
  reads `testNow`, 2026-11-27 12:00 UTC, which the dates in `testdata/` are
  built around.
- **`fetch`** is `GetBytes` in production. Replace or wrap it only for what an
  HTTP fake cannot put in order: `GetBytes`'s own timeout while the caller's
  context is alive, a caller's cancel between a failure and the return, and a
  count of fetch calls. Every other test goes through the fake.

`TestF9Live` is the only test that calls Open-Meteo, and it skips unless
`WEATHER_LIVE=1`. Run it before a PR that changes this package and before each
release of it, and paste its output in the PR description:

    WEATHER_LIVE=1 go test ./pkg/weather -run '^TestF9Live$' -count=1 -v

Adding `WEATHER_RECORD=1` rewrites `testdata/recorded/`, which nothing else may
write. It holds the recorded answers with their date and URLs, and
`TestF11Replay` replays them on a clock set to that date.

## Switching it off

Remove `weather.NewService` from the app's service list and the tool that uses
it. Open-Meteo holds no account, so nothing stays behind.
