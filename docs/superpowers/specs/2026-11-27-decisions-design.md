# Decisions — Design

- Size: full
- Status: approved 2026-11-30
- From: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
- Split from the web sign-in, AI planning and decisions design at its
  revision 5, one design per delivery part (owner, 2026-11-27). Its
  siblings: the web sign-in and pages design (`2026-11-27-web-sign-in-and-pages-design.md`), the weather design (`2026-11-27-weather-design.md`), the planning loop design (`2026-11-27-planning-loop-design.md`). Owner rulings made there carry over.
## What we're building

`pkg/decide`, a framework package with which an app asks a decision model
on OpenRouter (TypeSafe's Jev first) typed questions: pick one option, how
likely a statement is, or where something falls on a scale. It gets typed
answers with probabilities, and the cost of each call. It is built on the
approved connector design (docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md, "the connector design") and on the web sign-in and pages
design's `pkghttp.PostBytes` and `pkg/pagectx`. It serves a developer
building an app on simplegoapp. The first app is thetraveler: a suggestion
run is one planning `Chat` (the planning loop design) followed by one
`Decide` that sifts its candidates. Its questions and thresholds are
thetraveler's design.

## Why

**Problem.** The owner decided, for thetraveler's first slice:
- The app's backend searches for activities and sifts them into
  suggestions for every traveler, paid on the owner's OpenRouter key, with
  Jev doing the sifting (owner). A Claude subscription cannot power a
  backend for other users under Anthropic's terms
  (https://code.claude.com/docs/en/legal-and-compliance).
- The backend AI runs through OpenRouter only, starting on a free model
  (owner).
- Shared pieces are built in the framework, and the framework's LLM
  package is improved rather than replaced (owner). This is the standing
  rule in recruiter/CLAUDE.md, "Where code lives": reusable API clients
  are authored in simplegoapp's `pkg/`.

The framework has nothing for decision models.

**Why now.** thetraveler's suggestions are sifted by Jev.

**Success.** Each row is checked by the tests named.

| Requirement | Source | Tests |
|---|---|---|
| Decisions come back typed, with probabilities | OpenRouter Decisions API | J1, J2, J11 |
| Existing callers see no change | the framework today | C1 |

## Goals, non-goals, anti-goals

**Goals**

1. `pkg/decide`: choice, yes/no and scale questions, typed and bounded,
   with cost. Done: J1–J9, J11, J12.
2. Existing callers see no change. Done: C1.
3. No secret, decision state or provider text reaches a framework log line
   or a returned error, on success or failure paths. Done: G1.

**Non-goals**
- Images in decisions, and the Box question type.
- Choosing an app's decision thresholds. That is each app's work.
- Caching decisions.
- A per-caller rate limit. The framework has none. This design bounds
  concurrent `Decide` calls per instance.

**Anti-goals**

- A page request spending on `Decide`.
- An existing consumer breaking on upgrade.
- App code importing OpenRouter types directly (docs/BEST_PRACTICES.md §6).
- A paid resource appearing without the owner opting in.

## Fit with existing features

This design builds on the connector design, which is approved and not yet
built (the `env:` rule), and on the web sign-in and pages design's §1
(`PostBytes` and `pkg/pagectx`). "Delivery" names the parts.

| Thing | Change | What existing callers see |
|---|---|---|
| New `pkg/decide` | A `Service` over OpenRouter's Decisions API. | New. |
| `pkg/decide/CLAUDE.md` | New: the package's pattern. | Docs only. |

**Pages.** A page never spends on AI (owner). The web sign-in and pages
design's `router.go` refuses a page controller with a `decide.Service`
field, and marks every page request's context, and the sign-in callback's,
with `pagectx.Mark`. `Decide` returns `ErrFromPage` on a marked context, so
a domain service a page calls cannot spend either.

**Not duplicates.** `pkg/http.POST` (pkg/http/http.go:84) has no context,
status or size bound, and calls `log.Fatal` on a bad request; `Decide`
uses the new `PostBytes`.

**Consumers.** recruiter (v0.3.1) does not use decisions and sees no
change. `app` does not import `pkg/decide`.

## API contract

None to `api/v1/openapi.yml`.

**Go surface**

```go
// package decide
type Kind string
const (
    KindChoice Kind = "choice"
    KindYesNo  Kind = "yes_no"
    KindScale  Kind = "scale"
)
type Question struct {
    Kind         Kind
    Instructions string            // 1-1,000 bytes
    Options      map[string]string // choice only: 2-20; name 1-64 bytes, description 1-1,000 bytes
    True, False  string            // yes_no only: 1-1,000 bytes each
    Levels       []string          // scale only: 2-10, lowest first, 1-1,000 bytes each, no duplicates
}
type Request struct {
    State     any                 // required; JSON-encoded; at most 32,000 bytes
    Questions map[string]Question // 1-20; names ^[a-z][a-z0-9_]{0,63}$
}
type Answer struct {
    Choice        string             // choice
    Probabilities map[string]float64 // choice: per option name; scale: per level index "0", "1", ...
    Confidence    float64            // choice and scale
    Yes           float64            // yes_no: probability of yes
    Score         float64            // scale: as returned, 0 to len(Levels)-1
}
type Result struct {
    Answers map[string]Answer
    CostUSD float64
}
type Service interface {
    Decide(ctx context.Context, req Request) (Result, error)
}
func NewService(config map[string]interface{}, logger logger.Logger) Service
var ErrInvalid, ErrTooLarge, ErrNoCredit, ErrBadResponse, ErrUnavailable error
var ErrFromPage = pagectx.ErrFromPage // the shared sentinel
```

`NewService` returns one value, as the resolver requires
(app/resolver.go:132-133), and panics on bad config naming the key (see
"Construction checks").

**Errors without a status** (designer's call):
- No response at all (a refused, reset or failed connection), or
  `decide_timeout_seconds` ending, gives `ErrUnavailable`.
- The caller's `ctx` ending, in a wait for a place or mid-request, gives
  `ctx.Err()`.

Each is checked with `errors.Is`.
**`Decide`**

- **Request body.** `POST decide_base_url` with
  `Authorization: Bearer <decide_api_key>` and:
  - `model`: `decide_model`
  - `state`
  - `questions`, mapped by kind:
    - `choice` becomes `{"type":"choice","instructions","criteria":{<options>}}`
    - `yes_no` becomes `{"type":"noul","instructions","criteria":{"true","false"}}`. `noul` is the API's name for a yes/no question.
    - `scale` becomes `{"type":"score","instructions","criteria":[<levels>]}`
  - `provider`: `{"data_collection":"deny","zdr":true}`

  The shape follows OpenRouter's Jev tutorial
  (https://openrouter.ai/docs/guides/community/jev-tutorial.md, read
  2026-11-26). Its request and response are committed as
  `pkg/decide/testdata/tutorial-request.json` and
  `pkg/decide/testdata/tutorial-response.json`, with the URL and date in a
  README beside them. Jev 1.14 is on OpenRouter's zero-retention list (read
  2026-11-27).
- **Order** (designer's call). `Decide` runs, in this order: the page
  guard, `pagectx.Guard(ctx)`, which returns `ErrFromPage` on a marked
  context or any context derived from one; then validation; then the wait
  for a place. So a refused request never takes or waits for a place.
- **Places.** `Decide` waits for one of 16 places per instance, until
  `ctx` ends (owner). The wait counts against `decide_timeout_seconds`.
- **Time per attempt.** Each attempt's deadline is the time left of
  `decide_timeout_seconds`, passed to `PostBytes` through `ctx` (the web
  sign-in and pages design's `PostBytes` ends at `ctx`'s deadline, and
  after 10 s only when `ctx` has none). So a setting above 10 s lets one
  slow Jev call finish (designer's call). A caller's own deadline that
  ends first gives `ctx.Err()`, never `ErrUnavailable`.
- **`PostBytes`** (the web sign-in and pages design, "Fit with existing
  features"): `Decide` reads its `status`, its `respHeader` for
  `Retry-After`, its `respBody` capped at 1 MiB, and its errors:
  `ErrNotSent` (nothing was written), `ErrTooLarge` (body past 1 MiB, so
  `ErrBadResponse`), `ctx.Err()`, or another error (a failure after the
  request was written).
- **Validation before sending.** Every limit in the Go surface is checked
  before the request is sent, giving `ErrInvalid`, or `ErrTooLarge` when
  the encoded `state`, as `json.Marshal` writes it (HTML escaping
  included), passes 32,000 bytes. String limits count bytes. 32,000 bytes is TypeSafe's
  limit for its default mode; past it Jev runs a slower, less accurate
  mode. `ErrInvalid` also covers:
  - a nil `State`, since Jev needs a state
  - a `State` that `json.Marshal` refuses (a channel, a func, a NaN
    float, a cycle). The error has fixed text and holds no part of the
    marshal error, whose text can name types and values.
  - an unknown `Kind`
  - a field of another kind set, such as `True` on a choice
  - empty or duplicate option names or levels
- **Response** (owner). The body is read up to 1 MiB, else
  `ErrBadResponse`. `answers` maps each question name to its answer:
  - **Required fields** (designer's call). Each listed field is required,
    and the answer's `type` must match the question's kind. A missing field
    is `ErrBadResponse`, never a zero value. `legend` is ignored.
  - **choice.** `{"type":"choice","choice","confidence","probabilities"}`.
    The `choice` must be one of the options. The probability keys must be
    exactly the option names.
  - **yes_no.** `{"type":"noul","noul"}`, which becomes `Yes`.
  - **scale.** `{"type":"score","score","confidence","probabilities","legend"}`.
    The probability keys must be exactly `"0"` to `"<len(Levels)-1>"`, and
    `score` must lie in `0`–`len(Levels)-1`.
  - **Every number** in an answer must lie in 0–1, except `score`. A JSON number
    cannot be NaN or infinite, and `encoding/json` refuses a body with
    `NaN` or `1e999`, so such a body fails as not JSON.
  - **Each set of probabilities** must sum to within 0.02 + 1e-9 of 1, so
    0.98 and 1.02 pass and 0.9799 and 1.0201 fail.
  - **`usage.cost`** must be present, a finite number of at least 0 (zero
    allowed), and becomes `CostUSD`.
  - **Any failure** of these rules, a missing or mistyped answer, or a
    `200` body without `answers`, gives `ErrBadResponse`. Answers to
    questions not asked are ignored.
- **Errors and retries** (owner).
  - A `402` whose `error.metadata.limit_source` is
    `openrouter_in_flight_budget` is retried as a `429` is, and gives
    `ErrUnavailable` once the retries are spent. Any other `402` gives
    `ErrNoCredit`, with no retry: a body that is not JSON, holds no
    `error.metadata`, or has a `limit_source` that is not that string.
    Only that enum is read.
  - `429`, `500`, `502`, `503`, `504`, the transient `402` and
    `PostBytes`'s `ErrNotSent` are retried at most twice, all sharing one
    count of two.
  - Any failure after the request was written, a timeout, a reset or a
    short body, is not retried: Jev may have billed it, as `Chat` refuses
    to retry a step that may have been billed (designer's call). It gives
    `ErrUnavailable`.
  - The wait is 1 s, then 2 s. A `Retry-After` in seconds or as an HTTP
    date replaces it. A `Retry-After` of 0, a negative one or an
    unparseable one is ignored.
  - When the wait would pass the time left, `Decide` gives up at once with
    `ErrUnavailable`. It also gives `ErrUnavailable` after the last retry,
    and when `decide_timeout_seconds` ends.
  - The caller's `ctx` ending gives `ctx.Err()`.
  - Any other status gives `ErrBadResponse`. The log line holds the status
    only, and the returned error holds no part of the body.
  - `decide_timeout_seconds` bounds the whole call, the wait for a place
    and retries included.

**Places.** The 16 `Decide` places are a buffered channel. A place is
taken before the call and released by a deferred call on every path:
return, error, panic and `ctx` ending.

## Data model and migrations

None. `Decide` stores nothing.

## Scaling

**Load.** thetraveler, with figures from the owner: 20 suggestion runs a
day while planning, in bursts of 5 runs a minute for up to 2 minutes, held
to 10 times that. One run is one `Decide` of up to 20 questions.

| Bound | Value |
|---|---|
| `Decide` at once per instance | 16; others wait |
| `Decide` state / questions / options / levels | 32,000 bytes / 20 / 20 / 10 |
| `Decide` response read | 1 MiB |

**Per run, at most:**

| | Model calls | Searches | Handler runs | Bytes out | Bytes in |
|---|---|---|---|---|---|
| `Decide` | 3 with retries | 0 | 0 | 3 × 480 KB (32,000 bytes of state and 20 questions of up to 22 KB) | 3 × 1 MiB |

**Hot paths.**
- `Decide`: one call, at most three with retries.

**Concurrency.** The shared state is the place channel. `Decide` is safe
to call from many goroutines.

**Memory.**
- 16 `Decide` calls hold about 24 MiB.

**Latency.** A typical `Decide` is expected to take seconds; it is not
yet measured. J11 prints the duration of the tutorial call and of a
worst-size call (32,000 bytes of state, 20 questions), and
`pkg/decide/CLAUDE.md` tells an app to set `decide_timeout_seconds` from
it (designer's call). A call past the setting ends with `ErrUnavailable`,
possibly after Jev billed it.

**Capacity.** A place is held for the whole call, retry waits included,
so 16 places carry 16 × 60 / T calls a minute for calls of T seconds. The
10× burst is 50 a minute per instance (thetraveler runs one instance), so
the places cover it while T stays under about 19 s. The default 10 s
does; a `decide_timeout_seconds` above 19 s can turn a 10× burst into
`ErrUnavailable` for waiting calls. `pkg/decide/CLAUDE.md` tells an app to
size the setting against this (designer's call).

**What breaks first.** The 16 places at a long timeout, then the account's
credit.

## Infrastructure and dependencies

**Libraries.** None new. `Decide` uses `PostBytes`.

**Services.**
| Service | Unit price | Limits |
|---|---|---|
| OpenRouter decisions, Jev | $0.042 per million input tokens; output free (openrouter.ai/api/v1/models, read 2026-11-26) | No limit is published for the alpha Decisions endpoint (openrouter.ai/docs/api-reference/limits, read 2026-11-29); OpenRouter's platform limits and the account's credit apply. |

**Cost** (owner caps). A typical `Decide` is about 8,000 input tokens,
about $0.0003. The worst is about $0.005: 32,000 bytes of state and 20
questions, about 480 KB, taken at about 4 bytes a token, 119,000 tokens.
Jev's output is free. J11 prints `CostUSD` for both of its calls and does
not fail on it. When the worst-size cost is above $0.005, the same PR
restates this paragraph, the month totals and the bound below from J11's
figure before the tag.
- **A month**: 600 runs cost about $0.20 typical and $3 at worst-size; at
  10 times, about $1.80 and $30. Even if all three attempts of a run were
  billed, the worst is about $90 a month at 10 times.
- **The ceiling**, by the owner's rulings: credit is topped up by hand,
  and OpenRouter is prepaid, so the account's balance ($10 to start) is
  the ceiling. When the owner turns auto top-up on, the key's credit limit
  becomes the ceiling and is set then.
- **Jev's price** comes from an alpha API and can change. `CostUSD` reports
  what each call actually cost.

**Config keys**, read from the flat map; an app declares the ones it uses.
An empty or zero value of a declared key means its default (owner).

| Key | Required | Default | Meaning |
|---|---|---|---|
| `decide_api_key` | for `Decide` | none | OpenRouter key. Secret, set on the host as `DECIDE_API_KEY` through the `env:` rule. |
| `decide_model` | for `Decide` | none | Pinned: `typesafe/jev-1.14` first. |
| `decide_base_url` | no | `https://openrouter.ai/api/alpha/decisions` | Test seam. |
| `decide_timeout_seconds` | no | `10` | Bounds one `Decide`, the wait and retries included. A number, int or float, at most 300. |

`decide_model`, `decide_base_url` and `decide_timeout_seconds` are set in
the app's `config.yml`.

**Construction checks.**
- `decide.NewService` panics on any of these:
  - an empty `decide_model` or `decide_api_key`
  - a negative or NaN `decide_timeout_seconds`, one over 300, or one that
    is not a number (a string such as `"30"` included)
  - a `decide_model`, `decide_api_key` or `decide_base_url` that is not a
    string
  - with `ENV=PRODUCTION`, a `decide_base_url` not starting with `https://`

**Secrets.** They reach the app through the connector design's `env:` rule.
`config.yml` holds the key empty. The holder is the owner.

| Secret | Issued or made by | To rotate |
|---|---|---|
| `decide_api_key` | OpenRouter dashboard, Keys; no credit limit until auto top-up is on | Make a new key (with the same credit limit, once one is set), change the host's variable, restart, then delete the old key. |
| `DECIDE_LIVE_KEY`, for the live check | A separate OpenRouter key with a $1 credit limit, held by the owner, never the production key | As `decide_api_key`; revoking it switches the live check off. |

**One key or two.** `decide_api_key` and the planning loop design's
`chat_api_key` may name the same variable (one key, one credit limit), or
two keys for two limits.

**Switching off** (owner).

| Resource | To switch off | Who | What stays |
|---|---|---|---|
| OpenRouter spend | Revoke the key; once the key has a credit limit, setting it to $0 also works. With one key, both `Chat` and `Decide` stop with errors. | the owner | Nothing billed after; past usage stays on the account. |

**Owner tasks, done in thetraveler's setup.** The OpenRouter key, set on
the host as `DECIDE_API_KEY` (one key may serve `Chat` too), and the
separate $1 key for the live check as `DECIDE_LIVE_KEY`. A credit limit on
the production key is set when auto top-up is turned on.

## Security

**Callers.** `Decide` is called by app code, never by a route of its own.
A page request's context makes it refuse (see "Pages").

**Where data goes** (owner).

| Data | Sent to | Kept by |
|---|---|---|
| `Decide` state and questions | OpenRouter, then TypeSafe | `data_collection: deny` and `zdr: true` |

**Logs.**
- `Decide`: model, question names, cost, duration and, on failure, the
  status.
- Never logged: state, instructions, provider error bodies or keys.

**Rate limiting.** None per caller (non-goal). The bound is per instance:
16 `Decide` places.

## Failure and rollback

| Failure | Behaviour |
|---|---|
| A page request reaches `Decide` through a domain service | `ErrFromPage`, before anything is sent. |
| OpenRouter down or rate-limiting | `Decide` retries twice, then `ErrUnavailable`. |
| A `Decide` that runs past `decide_timeout_seconds` | `ErrUnavailable`, not retried; Jev may have billed it, at most about $0.005. J11 runs at the default and fails if the worst-size call passes it, so the default is raised before the tag. |
| OpenRouter key out of credit | `402`: `ErrNoCredit`. |
| OpenRouter's in-flight budget refuses concurrent paid requests | The transient `402` is retried as a `429` is, then `ErrUnavailable`. |
| Jev's response shape changes | `ErrBadResponse` in production. The unit tests stay green against the fixtures. J11, run by hand with a key before each release, catches the change, and the fix is in one package. |
| A bad release | An app goes back to the previous tag. Nothing is stored, so there is nothing to undo. |

## How we'll know it works

All tests run in `go test ./... -count=1 -race`. None needs OpenRouter or a
network, except J11, which skips unless `DECIDE_LIVE_KEY` is set. The
Decisions API is a fake server reached through the base-URL seam.
Every bound is tested on both sides: at the limit, accepted, and one past
it, refused (owner). Every declared-but-empty config key is tested to give
its default.

**`Decide`** (package `decide`, fake server)

- J1. A request with one question of each kind, built from the tutorial
  fixture: the body equals `tutorial-request.json` with `model` set to
  `decide_model` and the `provider` field added. The request carries
  `Authorization: Bearer` and the key.
- J2. `tutorial-response.json` parses into each kind's fields exactly, and
  `usage.cost` into `CostUSD`.
- J3. Checks before any request:
  - At the limit, accepted: 20 questions, 20 options, 10 levels and a
    32,000-byte state.
  - One past each limit in the Go surface gives `ErrInvalid`. So do an
    unknown kind, `True` set on a choice, an empty option name and
    duplicate levels.
  - A nil `State`, and a `State` holding a channel or a NaN float, each
    give `ErrInvalid` with fixed text, no request, and no marker in the
    error or the log.
  - A 32,001-byte state gives `ErrTooLarge`.
  - The server sees no request for any refused case.
- J4. Retries:
  - `429` with `Retry-After: 1`, then `200`: one retry and the answer.
  - `Retry-After` as an HTTP date: honoured.
  - `Retry-After` of 0, -1 and `soon`: the 1 s default.
  - `Retry-After: 30` with 2 s left: `ErrUnavailable` at once, after one
    request.
  - `503` three times: `ErrUnavailable` after three requests.
  - A refused connection, then `200`: one retry and the answer.
  - A server that accepts the request and answers after the attempt's
    deadline: `ErrUnavailable` after one request, with no retry.
  - `400` whose body holds the state marker: `ErrBadResponse` after one
    request. The log line holds the status only, and neither the log nor
    the error holds the marker.
- J5. `402`:
  - `limit_source` `openrouter_credits`: `ErrNoCredit`, one request.
  - `openrouter_in_flight_budget` with `Retry-After: 1`, then `200`: one
    retry and the answer.
  - `openrouter_in_flight_budget` three times: three requests, then
    `ErrUnavailable`.
  - A body of `not json`, of `{}`, and of
    `{"error":{"metadata":{"limit_source":7}}}`: each `ErrNoCredit` after
    one request.
  - `429`, then the transient `402`, then `200`: three requests and the
    answer, so both share one count of two.
- J6. Time:
  - A server that never answers: `ErrUnavailable` within
    `decide_timeout_seconds` plus 1 s.
  - With `decide_timeout_seconds` of 30, a server that answers at 15 s:
    the answer.
  - The caller's `ctx` cancelled while waiting for a place: `ctx.Err()`.
  - `decide_timeout_seconds` ending while waiting for a place:
    `ErrUnavailable`.
- J7. Each of these gives `ErrBadResponse`:
  - an answer missing, or of the wrong type
  - a choice not among the options
  - probability keys that differ from the options or levels
  - a probability of 1.5, a score of `1e999`, a `"NaN"` string, and sums
    of 0.4, 0.9799 and 1.0201
  - a score past the last level
  - no `usage.cost`
  - a body over 1 MiB; exactly 1 MiB is parsed
  - a `200` with an error body

  Sums of 0.98 and 1.02 are accepted. An extra, unasked answer is ignored.
- J8. `NewService` panics, naming the key, on each of:
  - no `decide_model`
  - no `decide_api_key`
  - a negative `decide_timeout_seconds`
  - with `ENV=PRODUCTION`, an `http://` `decide_base_url`

  A declared but empty `decide_timeout_seconds` or `decide_base_url` uses
  its default.
- J9. Places:
  - Twenty concurrent `Decide` calls under `-race` each get their own
    answers.
  - Seventeen against a fake that blocks: sixteen reach the server.
  - After sixteen calls each end on an error, a seventeenth does.
- J11. Live, only when `DECIDE_LIVE_KEY` is set, run by hand before the
  PR and before each release of `pkg/decide`, its output pasted in the PR
  description: `Decide` with the tutorial's questions, through the
  `provider` setting, on `typesafe/jev-1.14`, at the default
  `decide_timeout_seconds`. It parses without error, so Jev is served
  under zero data retention. It also sends a worst-size request (32,000
  bytes of state, 20 questions at their byte limits, filled with varied
  prose, not a repeated character). It prints both calls' durations and
  `CostUSD`, and nothing about the key: the PR description is public. It
  fails if the worst-size call passes the default timeout. Together they
  cost about $0.005.
- J12. A context marked by `pagectx.Mark`: `ErrFromPage`, with no request,
  and `errors.Is(err, pagectx.ErrFromPage)`.

**Test notes for the plan** (owner's triage rule, 2026-11-29). Cases the
implementation plan must cover; each tests a behaviour stated above:
- J7: each answer number (probability, confidence, `noul`) at 0 and 1
  accepted and at -0.01 and 1.01 refused; a negative score refused; score
  0 and `len(Levels)-1` accepted; a missing field per kind and a
  mismatched `type`, each `ErrBadResponse`; `usage.cost` of -1 and a
  string refused, 0 accepted.
- J3: every bound in the Go surface at the limit and one past, lower ones
  included; a 1,000-byte multibyte string accepted and 1,001 refused; a
  state of `<` characters that is under 32,000 raw bytes but over 32,000
  encoded, `ErrTooLarge`.
- J9: an invalid and a marked request while 16 places are held each answer
  at once; a place is freed after an exhausted 503, a timeout, a caller
  cancel mid-request and a response that fails validation.
- J6: `ctx` cancelled mid-request and during a retry wait each give
  `ctx.Err()` with no further request; a caller deadline earlier than the
  setting gives `context.DeadlineExceeded`.
- J4: a server that reads the request and closes without answering gives
  `ErrUnavailable` after one request; 500, 502 and 504 retry as 503 does.
- J8: a string timeout, `"abc"`, 301 and a non-string key each panic
  naming the key; 2.5 and 30 are both honoured.
- G1: markers also in `Instructions`, an option description, the base URL
  path and each J7 response case.
- J12: a child with a deadline and a child with another value both give
  `ErrFromPage`.

**Logs**

- G1 (this part). With a recording logger, markers are placed in the API
  key and `State`. The runs that carry them: a successful `Decide`, and
  every `Decide` failure row the fake can produce, including a Decisions
  `400` echoing the markers. No marker appears in any log line or
  returned error.

**Compatibility**

- C1. Every existing test passes. An app with no `Decide` behaves as
  before.

**Evidence a reviewer sees.**
- The test output naming every J, G and C test.
- The committed fixtures, with their source URLs and dates.
- J11's output from the release check.

## Approaches

Numbers are the combined design's.
**4. AI scope**

| Option | Pros | Cons |
|---|---|---|
| **A planning loop with tools and search, weather from Open-Meteo, Jev sifting (picked, owner)** | A run can check where, when and the weather while it searches. Each piece is one setting to change. | The largest of the three: a loop, a weather client and a decision client to build and test. |
| Search only, with no tool loop | Half the code and tests. | The app must gather every bit of context before searching, and the model cannot check a candidate's weather. |
| The chat model ranks without Jev | One service fewer. | The owner chose Jev; ranking in prose needs parsing and varies between runs. |

**16. Where the shared pieces live**

| Option | Pros | Cons |
|---|---|---|
| **Framework packages: the tool loop in `pkg/llm`, `pkg/weather`, `pkg/decide` (picked, owner's standing rule)** | Every app gets the bounds, budgets and caps once. | The framework grows before a second app uses them. |
| Thin clients inside thetraveler | Less framework surface now. | Against recruiter/CLAUDE.md's "Where code lives", and they would move later. |

## Delivery

One PR. After it merges, it is tagged with the next minor version and
recruiter is bumped to the tag (evidence, not a gate).

- **§1 `pkg/decide`.** Needs the web sign-in and pages design's §1
  (`PostBytes` and `pkg/pagectx`) and the connector design's §1 (the `env:`
  rule, by which `DECIDE_API_KEY` reaches the app).
  - `pkg/decide`, its fixtures and `pkg/decide/CLAUDE.md`.
  - Tests J1–J9, J11, J12, G1, and C1.

## Decisions
- The backend AI runs on the owner's OpenRouter key: a planning loop
  searches and Jev sifts **(owner)**.
- `pkg/llm` is improved rather than replaced, and shared pieces go in the
  framework **(owner)**.
- OpenRouter credit is topped up by hand; when it runs out, runs end with
  `ErrNoCredit` until the owner buys more **(owner)**.
- Pages never hold `Chat` or `Decide`; `router.go` refuses such fields by
  type name, without importing them **(owner)**.
- An empty or zero declared config value means its default **(owner)**.
- OpenRouter's field names are written into the design, with committed
  fixtures and live checks run by hand **(owner)**.
- Spending: 16 `Decide` at once per instance, others waiting; the key's
  credit limit is the backstop **(owner)**.
- Bursts last up to 2 minutes **(owner)**.
- Decide answers follow the tutorial's shape, with the listed validation
  and `Retry-After` rules, and committed fixtures **(owner)**.
- Every bound is tested at the limit and one past it **(owner)**.
- G1 covers failure paths **(owner)**.
- Switching off, one line per resource **(owner)**.
- A marked page context makes `Chat` and `Decide` return `ErrFromPage`
  **(designer's call)**.
- `Decide` always sends `data_collection: deny` and `zdr: true`, with no
  setting. Jev is on the zero-retention list; a setting is added if it ever
  leaves **(designer's call)**.
- The live checks use a separate OpenRouter key with a $1 limit
  **(designer's call)**.
- Errors without a status: no response or the service's own deadline is
  `ErrUnavailable`; the caller's `ctx` is `ctx.Err()`
  **(designer's call)**.
- Places are buffered channels released by defer **(designer's call)**.
- The `Decide` limits: 20 questions, 20 options, 10 levels, 32,000 bytes of
  state and a 1 MiB response **(designer's call)**.
- The `Decide` retries: twice in all, on 429, the transient 402, 5xx and
  an unopened connection; a sent request that timed out is not retried;
  the wait for a place counts against `decide_timeout_seconds`
  **(designer's call)**.
- Each attempt's deadline is the time left of `decide_timeout_seconds`;
  J11 runs at the default, fails a worst-size call past it, and prints the
  cost without failing on it; it prints nothing about the key
  **(designer's call)**.
- Guard, then validation, then the place; only `ErrNotSent` and the listed
  statuses are retried; every answer field is required and `legend` is
  ignored **(designer's call)**.
- `decide_timeout_seconds` is a number up to 300; 16 places cover the 10×
  burst while calls stay under about 19 s **(designer's call)**.
- The ceiling is the prepaid balance until auto top-up is on; then the
  key's credit limit is set **(designer's call, from the owner's
  top-up rulings)**.
- From round 3, a missing test case for a stated behaviour goes to "Test
  notes for the plan" **(owner)**.
- A nil or unencodable `State` is `ErrInvalid` with fixed text; the sum
  tolerance is 0.02 plus 1e-9; non-finite numbers fail as non-JSON
  **(designer's call)**.
- `Kind`'s values are the constants `KindChoice`, `KindYesNo` and
  `KindScale` **(designer's call)**.
- Retries, places and redirects stay per package: the retry rules differ
  from `Chat`'s, and a shared helper would couple them
  **(designer's call)**.
- `pkg/decide` is its own package, not part of `pkg/llm`, since decision
  models return no text **(designer's call)**.
- Each new constructor returns one value and panics on bad config
  **(designer's call)**.
- `Decide` has its own key setting **(designer's call)**.
## Left to the builder

- File names and unexported names in `pkg/decide`.
- Log field names beyond those listed under "Security".
- The wording of `pkg/decide/CLAUDE.md`.
## Design review

Panel: BLD, GOAL, QLT, SCL, INF, SEC, FUN. Why: full design with no screen.

Rounds 1-5 are the combined design's. Each line kept here concerns this part; a line that concerns several parts is kept in each.

Round 1:
- GOAL-1 Goal 7 is only checked by marker tests on paths the design chose: owner: G1 runs every failure row the fakes can produce
- GOAL-3 Why now rests on one unbuilt consumer; the cheapest alternative is not weighed: defended: the owner's standing rule puts reusable API clients in the framework, and the owner chose Jev
- GOAL-6 Delivery ships PostBytes and docs that no goal states; goal-to-part mapping inconsistent: revised Delivery
- SCL-5 Burst duration and per-run calls and bytes not stated: owner: bursts last up to 2 minutes
- INF-1 Secrets are said to come from the host environment through env: tags; app.go does the opposite: revised Infrastructure and dependencies
- INF-3 Pay-per-use Chat and Decide have no default cap on spend or volume: owner: $0.25 default cap, search budget and places; the key's credit limit is the backstop
- INF-6 No way stated to switch off the paid resources: owner: one switch-off line per resource
- INF-8 A second OpenRouter secret, decide_api_key, beside llm_api_key: defended: llm_api_key may serve Complete on another provider; one key may back both
- BLD-1 The Decisions API response body is never specified: owner: the tutorial's shape, committed fixtures, the listed validation
- BLD-4 The design panics on bad config where pkg/llm returns errors: revised Infrastructure and dependencies
- FUN-9 Decide response validation and Retry-After over the budget are open: owner: the listed validation; a wait past the time left gives up at once
- FUN-10 The 'Jev's alpha API changes' row cannot be caught by any listed test: revised How we'll know it works
- FUN-11 G1 covers no failure path; the 512-byte provider-message log is unchecked: revised Security
- SEC-5 Anonymous pages may call paid Chat or Decide: owner: pages never hold Chat or Decide; router.go refuses such fields
- SEC-10 Decide logs the provider's error message, which can echo the state: revised API contract

Round 2:
- SCL-9 Per-run bytes and memory leave out Decide's questions and Chat's tool definitions: revised Scaling
- SCL-10 Place counters and the exchange limiter have no stated lock, release or window: revised API contract
- QLT-9 The new constructors return two values; the resolver accepts one: revised Infrastructure and dependencies
- FUN-13 No test shows a place or exchange slot is freed after a failure: revised API contract
- FUN-14 Config defaults are unreachable for declared keys: owner: empty or zero means the default; llm_zdr is read as text
- FUN-19 Every limit is tested one past only: revised How we'll know it works
- BLD-8 NewChatService and decide.NewService return two values; the resolver registers one-value constructors: revised Infrastructure and dependencies
- BLD-9 How router.go recognises the llm and decide field types: owner: by package path and type name as text, with no import

Round 3:
- GOAL-15 The anonymous-spending anti-goal is reachable through a domain service: revised Fit with existing features
- BLD-18 No named error for a failure with no response, or a caller's context ending: revised API contract
- BLD-22 Revision 3's choices are missing from Decisions: revised Decisions

Round 4:
- INF-17 The Google OAuth client secret and the live-check keys have no holder or rotation: revised Infrastructure and dependencies
- INF-19 The $10 credit runs out in about 23 days at the stated load: owner: topped up by hand; on Parallel's fast mode it lasts about five months
- BLD-28 Two choices have no Decisions line: weather's UTC 'today' and Decide's fixed data settings: revised Decisions

Round 5:
- BLD-29 PostBytes has a fixed 10 s timeout, but decide_timeout_seconds is a setting that may be larger; which one bounds one attempt?: revised API contract
- BLD-30 The Go surface leaves exported identifiers unnamed: FailReason, StopReason and Kind constants, and pkg/http's Header: revised API contract
- QLT-28 Retry-wait, place pools and the no-redirect client are written three times across pkg/llm, pkg/decide and pkg/weather: defended: retries, places and redirects stay per package; the retry rules differ from Chat's
- SCL-19 Decide's latency is not stated or measured, yet its 10 s default covers the place wait, three attempts and a worst request of 119,000 tokens: revised Scaling
- FUN-36 The transient 402's exhausted-retries outcome and a 402 with no usable body are untested for both Chat and Decide: revised API contract
- FUN-42 Decide's 'sum of 0.98 is accepted' fails the natural float check, and the NaN case cannot fail: revised API contract
- FUN-43 Decide's State has no outcome when it is nil or cannot be JSON-encoded: revised API contract

Round 6:
- GOAL-16 'J11's timing sets the value' cannot be checked: J11's timeout, which value it sets, and when it runs are unstated: revised How we'll know it works
- BLD-31 The Jev-shape-change row names ErrNoCost, which is not in the Go surface: revised Failure and rollback
- BLD-32 Goal 1 says J1-J12 but this design defines no J10, and Delivery lists J1-J9, J11, J12: revised Goals, non-goals, anti-goals
- BLD-33 The PostBytes surface Decide relies on is not stated here: how it returns status, headers and the never-opened versus sent distinction: revised API contract
- BLD-34 The order of the page guard, validation and taking a place is not stated: revised API contract
- BLD-35 Response field rules leave open: cost range and sign, whether confidence and type are required, and the legend: revised API contract
- BLD-36 Config values of the wrong type have no stated outcome: revised Infrastructure and dependencies
- QLT-29 Decide reads Retry-After, but PostBytes returns no response headers: revised API contract
- QLT-30 The retry rules need error classes PostBytes does not give: never opened, sent then timed out, body too large: revised API contract
- QLT-31 The Failure table names ErrNoCost, which the Go surface does not declare: revised Failure and rollback
- SCL-20 'What breaks first' names the 16 places with no arithmetic; a setting the design allows fails at the 10x burst: revised Scaling
- INF-20 No monthly cost total at the stated load, and the price has no source or date: revised Infrastructure and dependencies
- INF-21 The credit limit that is the spend backstop has no value: revised Infrastructure and dependencies
- INF-22 The host variable for decide_api_key is unnamed, and no place is given for the other config keys: revised Infrastructure and dependencies
- INF-23 The Decisions API's own rate and in-flight limits are unstated against the burst: revised Infrastructure and dependencies
- INF-24 The 119,000-token worst case has no stated basis, and J11 does not check cost: revised Infrastructure and dependencies
- FUN-44 Failure row names ErrNoCost, which this design never declares and no test can produce: revised Failure and rollback
- FUN-45 Goal 1 says 'Done: J1–J12' but this design has no J10: revised Goals, non-goals, anti-goals
- FUN-46 A field missing inside an otherwise present answer has no outcome: revised API contract
- FUN-47 J7 tests the 0–1 and score bounds on one field each; most limits have no failing case: owner: triage: moved to Test notes for the plan
- FUN-48 J3's at-limit list omits the byte limits and the lower bounds: revised How we'll know it works
- FUN-49 Order of validation and the place wait is open, and the place-release paths are untested: revised API contract
- FUN-50 The caller's ctx ending is tested only while waiting for a place: revised How we'll know it works
- FUN-51 A connection reset after the request was sent: retried or not?: revised API contract
- FUN-52 decide_timeout_seconds forms and bounds are untested; env values arrive as text: revised Infrastructure and dependencies
- FUN-53 G1's markers cover the key and State only; goal 3 also forbids instructions and provider text: owner: triage: moved to Test notes for the plan
- FUN-54 J12 uses the marked context itself; a page-called domain service passes a derived one: owner: triage: moved to Test notes for the plan

Round 7:
- GOAL-17 J11's new $0.005 cost gate is below the design's own worst-size estimate, and no remedy is given when it fails: revised Infrastructure and dependencies
- INF-25 The secret path needs the connector design's `env:` rule, which is unbuilt, and Delivery does not list it: revised Delivery
- INF-26 The rotation table says the production key has a credit limit; the owner task and the ceiling text say it has none until auto top-up: revised Infrastructure and dependencies
- SEC-11 J11 pastes whatever GET /api/v1/key reports into a public PR: a truncated key label, account ids and spend: revised How we'll know it works

Round 8:

Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 8
