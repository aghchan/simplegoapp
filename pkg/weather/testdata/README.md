# pkg/weather test data

Every file in this directory and its subdirectories, except `recorded/`, is
**written by hand, not recorded**. Each has the shape the design
(`docs/superpowers/specs/2026-11-27-weather-design.md`) gives Open-Meteo's
responses, and the values the tests' expected results are computed from by
hand.

`recorded/` is different: only `TestF9Live` writes there, from responses
Open-Meteo sent. Nothing in it is written by hand, by a script or from memory.

## Rules

- **File names** use only `a-z`, `0-9`, `.`, `_` and `-`. The repository is a
  Go module, and a module zip refuses other names.
- **Every numeric value in a daily file is a multiple of 0.25**, so each sum
  is exact in a `float64` and a test compares a mean with `==`.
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
