# pkg/weather test data

Every file in this directory and its subdirectories, except `recorded/`, is
**written by hand, not recorded**. Each has the shape the design
(`docs/superpowers/specs/2026-11-27-weather-design.md`) gives Open-Meteo's
responses, and the values the tests' expected results are computed from by
hand.

`recorded/` is different: only `TestF9Live` writes there, from responses
Open-Meteo sent. Nothing in it is written by hand, by a script or from memory.

## Rules

- **Data file names** use only `a-z`, `0-9`, `.`, `_` and `-`. That is this
  directory's convention. The repository is a Go module, and a module zip
  refuses a name with some other characters, such as `?`, `*` and `:`.
- **Every number inside a daily file's `daily` object is a multiple of 0.25**,
  so each sum is exact in a `float64` and a test compares a mean with `==`.
- **Daily files** are named `<dir>/<kind>_<start_date>_<end_date>.json`, where
  `<kind>` is `forecast` or `archive` and the dates are the request's
  `start_date` and `end_date`.
- A malformed response is not a file: it is a literal in the test that serves
  it, or a named edit of one of these files.

## search/

Responses of the place lookup.

- `lisbon.json`: three results; the third has no `admin1`.
- `none.json`: no `results` key.
- `seven.json`: seven usable results, `P1` to `P7`.
- `mixed.json` **holds unusable results on purpose**: fifteen that `FindPlace`
  must drop (values that are not objects, a missing, empty or non-string
  `name`, a missing, non-number or out-of-range coordinate), then three usable
  ones, the last with text fields of the wrong type.

## forecast3/

A forecast for three days, 2026-11-27 to 2026-11-29, with the six daily
variables.

## typical3/

Five archive years, 2022 to 2026, for 26 to 28 January, with the four archive
variables. 2023 has exactly 1.0 mm on 26 January, the least that counts as a
wet day.

## leap2028/

Five archive years, 2022 to 2026, for 28 February to 1 March. Only 2024 has a
29 February, so its file holds three dates and the others two.

## leap2027/

Five archive years, 2022 to 2026, for 27 February to 2 March. 2024's file holds
a fifth date, its 29 February, with **99.0 for every variable on purpose**: no
asked date maps to it, so a mean that includes it is far off.

## cross/

A range that crosses the last forecast date, 2026-12-11 on the test clock: a
forecast for 10 and 11 December 2026, and five archive years, 2021 to 2025, for
12 and 13 December.
