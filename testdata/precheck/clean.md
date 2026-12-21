# Request body limit — Design (a pre-check fixture, not a design)

- Size: full
- Status: in review
- From: testdata/precheck, plan 2026-12-21-design-shapes-s1

## What we're building

A cap on the size of a request body, for the owner of an app built on simplegoapp: a config key `maxBodyBytes` and a middleware `LimitBody`.

## Why

Today the body decoder in pkg/http calls `codec.Decode` on the whole request body with no size limit (pkg/http/http.go:396), so one large body holds as much memory as it carries. Success is T1 and T2 passing.

## Goals, non-goals, anti-goals

- Goal: bound the memory one request body can take.
- Non-goal: a limit on response size.
- Anti-goal: refusing a body of exactly the limit.

## Fit with existing features

**maxBodyBytes** (in config.yml)
- Is: an integer config key, in bytes, with default 1 MiB (1,048,576 bytes), the same cap as `maxPageBytes` (pkg/http/page.go:15). Renamed from `bodyLimit`, the first draft's name, so the unit is in the name.
- Inputs: a positive integer; absent means the default; 0, a negative number or a non-integer is out of range.
- Does: read once at startup and passed to `LimitBody` (T1).
- Fails: a value out of range stops startup with `maxBodyBytes must be a positive integer`; not retried (T2).
- Bounds: None, because any positive value is accepted.
- Applies: every request on every route, by the owner's ruling in Decisions.
- Tests: T1 (Does), T2 (Fails).
- Sources: pkg/http/page.go:15 for `maxPageBytes`.

**LimitBody** (in pkg/http)
- Is: `func LimitBody(maxBytes int64) Middleware`, in pkg/http/middleware.go beside `Chain` (pkg/http/middleware.go:31).
- Inputs: `maxBytes`, from `maxBodyBytes`; a value below 1 never reaches it, since startup stops first (`maxBodyBytes`'s Fails).
- Does: 1. reads at most `maxBytes` + 1 bytes of the body; 2. with no more than `maxBytes` read, replaces the body with those bytes and calls the next handler (T1).
- Fails: a body over `maxBytes` gets the 413 problem `payload_too_large` from `apierror.TooLarge` (pkg/http/apierror/apierror.go:37), and the handler does not run; not retried (T2).
- Bounds: memory held is at most the `maxBytes` + 1 bytes Does reads, per request in flight; the one byte past the limit tells a body over it from one at it.
- Applies: every request through the chain `Handler()` builds (app/app.go:146), at the place Decisions gives; an empty body passes straight through.
- Tests: T1 (Does), T2 (Fails).
- Sources: pkg/http/middleware.go:31 for `Chain`, pkg/http/apierror/apierror.go:37 for `apierror.TooLarge`, app/app.go:146 for the chain.

`Bind` (pkg/http/http.go:390) and `ParseBody` (pkg/http/http.go:370) are unchanged; they read the body `LimitBody` leaves.

## API contract

None, because no endpoint changes; every route can now answer the problem `LimitBody`'s Fails names.

## Data model and migrations

None, because nothing is stored.

## Scaling

Peak load is at most 40 requests a second: 4 callers × 10 requests a second each, the load this fixture assumes. The hot path is `LimitBody`, which takes no lock.

## Infrastructure and dependencies

One config key, `maxBodyBytes`, with `maxBodyBytes`'s default when absent. No new service, library or cost.

## Security

Anyone who can reach a route can send a body, so `LimitBody`'s place in the chain (Decisions) refuses an over-limit one from a caller with no token too. RFC 9110 names status 413 Content Too Large (https://www.rfc-editor.org/rfc/rfc9110#name-413-content-too-large, read 2026-12-21). No body byte reaches a log or a problem.

## Failure and rollback

A limit set too low refuses good bodies: raise `maxBodyBytes` and restart. A bad release is undone by reverting its PR; there is no data to undo (Data model and migrations).

## How we'll know it works

- T1: an end-to-end test sends a body of exactly `maxBodyBytes`'s default and sees the handler get it whole.
- T2: an end-to-end test sends a body one byte over it and gets the problem `LimitBody`'s Fails names, and a second starts the app with `maxBodyBytes` set to 0 and sees startup stop.

The reviewer sees both pass in `go test ./... -count=1`.

## Approaches

| Approach | Picked |
|---|---|
| `LimitBody` in the middleware chain | yes |
| A limit inside `Bind` | no |

The trade-off between them is the designer's call in Decisions.

## Delivery

§1: `maxBodyBytes`, `LimitBody`, its place in the chain, T1 and T2, in one PR.

## Decisions

- One limit for every route, with no per-route override **(owner)**.
- `LimitBody` sits in the chain just inside `CORS` (app/app.go:146) **(designer's call)**. Why: the refusal then carries a request id, a log line and CORS headers like any other answer, and comes before the auth slot does any work. Over: a limit inside `Bind`, which needs no buffer but leaves `ParseBody` (pkg/http/http.go:370) unlimited. Accepts: a handler can no longer stream a request body.

## Left to the builder

Whether `Handler()` takes the limit as a parameter or reads it from a field on `App`; either works.

## Design review

Panel: GOAL, BLD, QLT, INF, FUN, SCL, SEC. Why: full design; no screen.
