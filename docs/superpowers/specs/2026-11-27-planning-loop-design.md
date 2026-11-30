# Planning loop — Design

- Size: full
- Status: approved 2026-11-30
- From: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm
- Split from the web sign-in, AI planning and decisions design at its
  revision 5, one design per delivery part (owner, 2026-11-27). Its
  siblings: the web sign-in and pages design (`2026-11-27-web-sign-in-and-pages-design.md`), the weather design (`2026-11-27-weather-design.md`), the decisions design (`2026-11-27-decisions-design.md`). Owner rulings made there carry over.
## What we're building

A planning loop in `pkg/llm`: a new `ChatService`, on OpenRouter, that lets
the model call tools the app defines in a bounded loop, and search the web
in the same run. Each run reports its cost and stops at a cost cap. The
loop is built so a planning run has proper context on where, when, the
weather and the activity (owner): where and when from the app's own tools,
the weather from the weather design's `pkg/weather` through an app tool,
and the activity from web search. It is built on the approved connector
design (docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md, "the connector design") and on the web sign-in and pages design's
`pkg/pagectx`. It serves a developer building an app on simplegoapp. The
first app is thetraveler; a suggestion run is one planning `Chat` followed
by one `Decide` (the decisions design). The run's tools and prompts are
thetraveler's design.

## Why

**Problem.** The owner decided, for thetraveler's first slice:
- The app's backend searches for activities and sifts them into
  suggestions for every traveler, paid on the owner's OpenRouter key, with
  Jev doing the sifting (owner). A Claude subscription cannot power a
  backend for other users under Anthropic's terms
  (https://code.claude.com/docs/en/legal-and-compliance).
- A suggestion has proper context on where, when, the weather and the
  activity (owner).
- The backend AI runs through OpenRouter only, starting on a free model
  (owner).
- Shared pieces are built in the framework, and the framework's LLM
  package is improved rather than replaced (owner). This is the standing
  rule in recruiter/CLAUDE.md, "Where code lives": reusable API clients
  are authored in simplegoapp's `pkg/`.

The framework cannot do it today:

- **No tools, web search or cost in `pkg/llm`.** It has one method,
  `Complete`, which returns text (pkg/llm/service.go:42-44).

**Why now.** thetraveler's suggestions need it.

**Success.** Each row is checked by the tests named.

| Requirement | Source | Tests |
|---|---|---|
| A planning run calls the app's where-and-when and weather tools and searches the web in one bounded loop | OpenRouter tool calling and `openrouter:web_search` | L2, L8, L9, L20 |
| The loop always ends: at its cost cap, at most two model passes and three searches past it, and within its request budget and deadline | OpenRouter usage accounting and `stop_server_tools_when`; the overshoot inside a request is OpenRouter's documented behaviour, checked live for searches and cost by L21 | L4, L10, L13, L19, L21 |
| Existing `Complete` callers and fakes see no change | `pkg/llm` today | C1, L12 |

## Goals, non-goals, anti-goals

**Goals**
1. `llm.ChatService` on OpenRouter: typed app tools in a bounded loop, web
   search in the same run within a search budget, cost per run, and a cost
   cap on by default. A tool's input type gives the same schema for
   Claude and for `Chat`. Done: L1–L23, T1.
2. Existing callers see no change. Done: C1, L12.
3. No secret, tool argument, tool result or search result reaches a
   framework log line or a response, on success or failure paths. Done:
   G1.

**Non-goals**

- `Chat` on the `anthropic` and `openai` providers (owner). `Complete` keeps
  all three.
- Streaming responses from `Chat`.
- Fetching pages (`openrouter:web_fetch`), calling a search company
  directly (owner: search through OpenRouter, with the engine as a
  setting), and search domain filters, which no caller names.
- Caching search results.
- thetraveler's tools, prompts and model choice.
- A per-caller rate limit. The framework has none. This design bounds
  concurrent `Chat` calls per instance.
- A host, a queue or a background runner (see "Hosting").

**Anti-goals**

- A `Chat` loop that never ends while its handlers return, or a `Chat`
  that spends past its cap by more than two model passes and its pending
  searches.
- Web content steering the model into calling a tool that is not marked
  read-only.
- A page request spending on `Chat`.
- An existing consumer breaking on upgrade.
- App code importing Eino, OpenRouter or Open-Meteo types directly
  (docs/BEST_PRACTICES.md §6).
- A paid resource appearing without the owner opting in.

## Fit with existing features

This design builds on the connector design, which is approved and not yet
built: the `env:` rule, `mcp.NewTool` and the jsonschema-go module. It
also needs the web sign-in and pages design's §1 (`pkg/pagectx`).
"Delivery" names the parts.

| Thing | Change | What existing callers see |
|---|---|---|
| `pkg/llm` | Gains a second interface, `ChatService`, built by `NewChatService` on OpenRouter only, with its own `chat_*` keys (owner). `Service`, `Complete`, `Request` and their config are unchanged, so a fake that implements only `Complete` (recruiter's `domain/triage/relevance_test.go:20`) still compiles. `NewChatService` builds a new unexported `openRouterChat`, the one implementation of a second unexported interface, `chatProvider` (below). The `provider` interface (pkg/llm/service.go:50), `newOpenRouter` and the anthropic and openai providers are untouched. `Complete`'s page guard comes from the web sign-in and pages design's §1. | `Complete` callers and fakes: unchanged. |
| `pkg/llm/CLAUDE.md`, and the comments at pkg/llm/service.go:46-48 and :102 | The planning-loop and tool patterns. Line 23's retry rule, and the two service.go comments that say the same, are corrected: `Complete`'s retry is the vendor client's, and only the Anthropic client has one, since Eino's openai component (v0.1.13) offers none, so `Complete` on `openai` and `openrouter` does not retry; `Chat`'s retry lives in `openRouterChat`. | Docs and comments only: `Complete` on `openai` and `openrouter` returns an error on a `429`, as it does today. |
| New `pkg/toolschema` | A leaf package over jsonschema-go v0.4.3. `Infer[In any]() ([]byte, error)` builds the JSON Schema from a struct type. jsonschema-go makes every field required unless it is tagged `omitempty` or `omitzero`, pointer or not (jsonschema/infer.go:61-62, 342-343), so `Infer` then removes every pointer-typed field from `required`, at every depth (nested structs, and struct elements of slices and maps). So a field is optional when it is a pointer or tagged `omitempty` or `omitzero`. `Check(schema, args []byte) error` validates arguments against such a schema with jsonschema-go's `Resolved.Validate`: an unknown field at any depth, a missing required field, a wrong type, and empty or non-JSON arguments are refused. `ValidName(name string) bool` holds the `^[a-z][a-z0-9_]{0,63}$` rule. | New. |
| `pkg/mcp` (the connector design's §3) | `mcp.NewTool` sets the tool's input schema from `toolschema.Infer` and stays on go-sdk's typed `AddTool`, which validates arguments against that schema with the same jsonschema-go. So a missing pointer field is optional in both, as the connector design says (its line 287), where jsonschema-go's default would make it required. | One call. The connector design's M1 and M3 pass. |

**Chat tools.** A `Chat` tool is built with `llm.NewTool` in the domain
package that runs the `Chat`, over that package's own services. Its rules
are in `pkg/llm/CLAUDE.md`. A tool offered to both Claude (an `app/tool/`
tool set) and `Chat` is written twice. Its input type, though, is tagged
the same way for both, since both infer schemas with jsonschema-go (below).
The connector's tools act for a signed-in caller under the ownership rule,
and a `Chat` tool acts for whatever run the domain started.

**Not duplicates.**
- `mcp.NewTool` (connector design) serves Claude through `pkg/mcp`, and
  `llm.NewTool` serves `Chat`. Their shapes differ: `mcp.NewTool` takes a
  `Spec` with annotations and returns a typed `Out`, and `llm.NewTool`
  takes a name, a description and `readOnly` and returns a string. So each
  keeps its own `NewTool`, caps, panics and `Errorf`. They share the
  schema, not the validator (designer's call): both take it from
  `toolschema.Infer`. `llm.NewTool` checks arguments with
  `toolschema.Check`, and `mcp.NewTool` leaves that to go-sdk's typed
  `AddTool`, which runs the same jsonschema-go validation. T1's case table
  runs through both.

**Pages.** A page never spends on AI (owner). The web sign-in and pages
design's `router.go` refuses a page controller with an `llm.Service` or
`llm.ChatService` field, and marks every page request's context, and the
sign-in callback's, with `pagectx.Mark`. `Chat` calls `pagectx.Guard`
first and returns `ErrFromPage` on a marked context or one derived from
it, so a domain service a page calls cannot spend either. `Complete` does
the same from the pages design's §1.

**Consumers.** recruiter (v0.3.1, checked in the connector design) calls
`Complete` and implements `llm.Service` in one test fake; neither changes.
`app` imports none of the new AI or weather packages. recruiter's `pkg/llm`
binaries gain the jsonschema-go module, which every app built on `app`
already links (connector design, "Libraries").

## API contract

None to `api/v1/openapi.yml`.

**Go surface**

```go
// package llm (Service, Request and Complete unchanged)
type ChatService interface {
    Chat(ctx context.Context, req ChatRequest) (ChatResult, error)
}
func NewChatService(config map[string]interface{}, logger logger.Logger) ChatService

type Tool struct{ /* unexported */ }
// In must be a struct; its JSON Schema is inferred from it with jsonschema-go.
func NewTool[In any](name, description string, readOnly bool, handler func(ctx context.Context, in In) (string, error)) Tool
// Errorf builds the only handler error text the model sees.
func Errorf(format string, args ...any) error

type WebSearch struct {
    MaxResults int // per search; 0 means 5; 1-5
}
type ChatRequest struct {
    System     string
    Turns      []Turn     // at least one; the first is a user turn
    Tools      []Tool     // at most 20; all read-only when WebSearch is set
    WebSearch  *WebSearch
    MaxTokens  int        // per step; 0 means 1,024; 1-16,384
    MaxSteps   int        // 0 means 6; 1-10
    MaxCostUSD float64    // 0 means chat_max_cost_usd; else finite and > 0
}
type StopReason string
const (
    StopDone       StopReason = "done"
    StopMaxSteps   StopReason = "max_steps"
    StopMaxCost    StopReason = "max_cost"
    StopMaxContext StopReason = "max_context"
    StopMaxTokens  StopReason = "max_tokens"
    StopRefused    StopReason = "refused"
)
type ChatResult struct {
    Text      string   // see "Stop reasons"
    Steps     int
    ToolCalls []string // names of the request's tools whose handlers ran, in order;
                       // a call refused before its handler is not in it
    Searches  int
    CostUSD   float64
    Stop      StopReason
}
var ErrInvalid, ErrDeadline, ErrRateLimited, ErrUnavailable, ErrNoCredit,
    ErrBadResponse, ErrNoCost, ErrResponseTooLarge error
// ErrFromPage = pagectx.ErrFromPage is declared in package llm by the web
// sign-in and pages design's §1, for Complete; Chat returns the same value.
```

`NewChatService` returns one value, as the resolver requires
(app/resolver.go:132-133), and panics on bad config naming the key (see
"Construction checks").

**Errors without a status** (designer's call):
- No response at all (a refused, reset or failed connection), or `Chat`'s
  step timeout, gives `ErrUnavailable`.
- The caller's `ctx` ending, in a wait for a place or mid-request, gives
  `ctx.Err()`.

Each is checked with `errors.Is`.

**Inside `pkg/llm`** (designer's call). The loop, in its own file, holds
what is common: the guard, the places, the start and size checks, the
steps, the cap and the search budget, tools and handlers, and the stop
mapping. It reaches OpenRouter through an unexported `chatProvider`
interface whose one method sends one step. `openRouterChat`, its only
implementation, owns that step's wire work: the `provider`, search and
`stop_server_tools_when` payload fields, the no-redirect client and the
4 MiB read, the retry with its headers and the `402` `limit_source` read,
`usage`, and the status-to-sentinel mapping. It returns a vendor-neutral
step: text, tool calls, a normalised finish reason, cost and searches.

**The planning loop (`Chat`)**

- **Planning context** (owner). A planning run gets where, when, the
  weather and the activity. `pkg/llm/CLAUDE.md` gives the pattern; the
  tools themselves are thetraveler's design.
  - **Where and when** come in the system prompt or from the app's
    read-only tools. Examples: the trip day's stops and their times, the
    time zone, and each stop's coordinates.
  - **The weather** comes from a read-only tool over `pkg/weather`.
  - **The activity** comes from web search.
  - The model can check the weather for a candidate place while it
    searches, in one run.
  - The run's text then goes to `Decide` (see "Security").
- **Tools.** `NewTool` infers the tool's JSON Schema from `In` with
  `github.com/google/jsonschema-go` v0.4.3, the library and version the
  connector design pins for `mcp.NewTool`. So a `json` tag names a field and
  a `jsonschema` tag describes it, in both. The schema reaches Eino as
  JSON.
  - It panics, naming the tool, on any of these: a name outside
    `^[a-z][a-z0-9_]{0,63}$`, a description outside 1-1,024 bytes, an `In`
    that is not a struct, or a schema over 8 KiB. Tools are built from
    static types, so a mistake shows in the first test.
  - Arguments over 16 KiB are refused unread. The rest are checked with
    `toolschema.Check` against the schema from `toolschema.Infer`, the
    schema `mcp.NewTool` also publishes. Each of these answers
    `error: invalid arguments`, and the handler does not run: a missing
    field that is neither a pointer nor tagged `omitempty` or `omitzero`, a
    wrong type, an unknown field at any depth, and empty or non-JSON
    arguments.
  - A handler checks each argument's length and range itself and answers a
    bad one with `llm.Errorf`, as the connector design's tools do;
    `pkg/llm/CLAUDE.md` says so.
- **The loop** (owner). Each model call is one step.
  1. **Guard.** `Chat` calls `pagectx.Guard(ctx)` first. On a marked
     context, or one derived from it, it returns `ErrFromPage` at once.
  2. **A place.** It waits for one of 8 places per instance until `ctx`
     ends. If `ctx` ends first, it returns `ctx.Err()` having sent nothing.
  3. **Time to finish** (owner). When `ctx` has a deadline, `Chat` starts
     only if enough time remains for the whole run:
     `MaxSteps` × `chat_step_timeout_seconds` + (`MaxSteps` − 1) ×
     `chat_tool_timeout_seconds`. Otherwise it returns `ErrDeadline` at
     once, having sent nothing. So a run that starts can finish within its
     deadline, handlers included. The check reads an unexported clock that
     tests replace.
  4. **Size.** Before each step it measures the request it is about to
     send: system, turns, earlier answers, tool results and tool
     definitions. If that passes 512 KiB it stops with `max_context`,
     without sending.
  5. **Send.** It sends the request, bounded by `chat_step_timeout_seconds`
     (default 30), and reads the response, at most 4 MiB, through the HTTP
     client it gives the Eino component.
     - That client refuses redirects, as `GetBytes` does: a `3xx` gives
       `ErrBadResponse`.
     - A larger response gives `ErrResponseTooLarge`.
     - A `200` gives `ErrBadResponse` when its body does not parse, holds a
       top-level `error`, or has no choice of index 0 (designer's call).
       Any `usage.cost` it holds is added to the partial result. The cost
       is read from the raw body through that client, since Eino fails an
       empty `choices` before its response modifier runs.
  6. **Retry** (designer's call). It retries the step at most twice when
     nothing ran or was billed. The three causes share that one count of
     two:
     - on a `429`
     - on a `402` whose `error.metadata.limit_source` is
       `openrouter_in_flight_budget`, OpenRouter's transient refusal of
       concurrent paid requests (openrouter.ai/docs/api_reference/limits.md,
       read 2026-11-27); only that enum is read
     - on a connection that could not be opened

     The wait is 1 s, then 2 s, unless a header replaces it. The headers
     are read in this order, and the first usable one wins:
     1. `Retry-After`, in seconds or as an HTTP date.
     2. `X-RateLimit-Reset`: OpenRouter's reset time, a whole number of
        milliseconds since the Unix epoch (openrouter.ai/docs/api-reference/limits,
        read 2026-11-27 through a search result, since the page could not
        be fetched here). The wait is that time less now on `Chat`'s clock.

     - A value that is 0, negative, unparseable or already past is not
       usable. A reset sent in another unit (seconds from now, or seconds
       since the epoch) reads as a time in 1970, so a wrong unit falls back
       to the default wait, never to a long one.
     - A wait past the step's time left gives up at once.
     - A retry is not a step.
     - Other failures are not retried, since OpenRouter may have run and
       billed the step's searches.
     - The transport and its dialer are unexported fields that tests
       replace.
  7. **Totals.** It adds `usage.cost` and
     `usage.server_tool_use_details.web_search_requests` to the run's
     totals. A response with no `usage.cost` gives `ErrNoCost`, so the cap
     cannot be skipped. A missing search count is 0.
  8. **Decide what happens next**, in this order:
     - **Tools asked for.** The response holds a non-empty `tool_calls`
       array and `finish_reason` is `tool_calls` or `stop`. Then:
       - `max_cost` when the summed cost has reached the cap
       - `max_steps` when this was step `MaxSteps`
       - otherwise, step 9
     - **No tools asked for.** Otherwise it maps `finish_reason`:
       - `stop`: `done`, even when the cap was reached, since the answer
         is complete
       - `length`: `max_tokens`, with any pending tool calls not run
       - `content_filter`: `refused`
       - `error`: `ErrUnavailable`
       - `tool_calls` with an empty array, or any other value: `done`,
         logged by value
  9. **Run tools.** It runs at most 8 of the requested tools, one after
     another in order. Each further call gets
     `error: too many tool calls in one step` and does not run. All answers
     go back in one turn, and the next step starts.
- **Handlers.** A step's handlers share one budget,
  `chat_tool_timeout_seconds` (default 10). Each handler's context ends
  when that budget or `ctx` ends, and the handler must honour it
  (pkg/llm/CLAUDE.md, as the connector design requires of its handlers). A
  handler that ignores it holds its step and place until it returns.
  - A result is sent back cut at 16 KiB, with `[truncated]` appended when
    longer.
  - An error built with `llm.Errorf` goes back as `error: <message>`, cut
    at 1 KiB.
  - Any other error, a panic, or the budget ending goes back as
    `error: tool failed`, and the log line holds the tool name only.
  - A tool name the model invents gets `error: unknown tool`. It is never
    logged and never enters `ToolCalls`.
- **Web search.** `WebSearch` adds this entry to the request's tools
  through Eino's request payload modifier. The field names are from
  OpenRouter's web search page (read 2026-11-26):

  ```json
  {"type": "openrouter:web_search",
   "parameters": {"engine": "parallel", "mode": "fast", "max_results": 5,
                  "max_uses": 3, "max_total_results": 15,
                  "max_characters": 2000}}
  ```

  - **`engine` and `mode`** come from `chat_search_engine`:
    - `exa`: `exa` and `auto`
    - `parallel-fast`: `parallel` and `fast`
    - `parallel-basic`: `parallel` and `basic`
    - `perplexity`: `perplexity`, with no `mode`
  - **The search budget** (owner): `max_uses` is the smaller of 3 and the
    run's searches left from 10, and `max_total_results` is `max_uses` ×
    `max_results`. Once the run has made 10 searches, later steps carry no
    search entry.
  - **Inside one step.** OpenRouter runs the step's searches and the
    model's follow-up within that one request. Its `usage.cost` covers
    them. It returns only the app's own tool calls in `tool_calls`, never
    its searches.
- **Read-only tools with search** (owner). A request with `WebSearch` may
  hold only tools built with `readOnly` true, else `ErrInvalid` before any
  call.
  - The framework cannot verify the flag. An app gives a search run only
    tools that read data the traveler may see. `pkg/llm/CLAUDE.md` says
    so, and adds that such tools' results can reach the queries sent to
    the search engine.
  - Web content can steer those reads, never a tool not marked read-only.
- **Stops inside a request** (designer's call). A request with a search
  entry carries both conditions of OpenRouter's server-tool loop (its chat
  request reference, read 2026-11-27):

  ```json
  "stop_server_tools_when": [
    {"type": "max_cost", "max_cost_in_dollars": <cap less the cost so far>},
    {"type": "step_count_is", "step_count": <max_uses>}]
  ```

  - Either condition halts the loop. Then OpenRouter runs the searches
    already asked for, and makes one final model turn with tools off.
  - So a step makes at most `max_uses` + 1 model passes. Setting the field
    replaces OpenRouter's 30-step default, and `step_count_is` takes its
    place.
- **Cost cap** (owner). A run stops once its summed `usage.cost` is at or
  past the cap: `MaxCostUSD`, or `chat_max_cost_usd` (default $0.25) when
  that is 0.
  - `max_cost` fires only after the pass that crosses it is counted. So
    the overshoot is at most two model passes (that pass and the final
    turn) and three searches.
  - Between steps, `Chat` checks the cap after each response.
  - A free model reports $0, so there the cap counts only searches.
- **Data use** (owner). Requests carry this field, with the two values from
  `chat_data_collection` (default `deny`) and `chat_zdr` (default `true`):

  ```json
  "provider": {"data_collection": "deny", "zdr": true}
  ```

  - With those defaults, no free model is served: none of the free models
    with tool calling has an endpoint on OpenRouter's zero-retention list
    (openrouter.ai/api/v1/endpoints/zdr, read 2026-11-27). thetraveler sets
    `allow` and `false` for its free model (owner).
  - `Complete` is unchanged and sends no `provider` field;
    `pkg/llm/CLAUDE.md` records the difference.
- **Errors** (owner). After the retries above, a non-2xx response maps to
  an error that wraps a sentinel and holds the status. It never holds
  provider text, which can echo prompts and tool results:
  - `429`, and the transient `402`, give `ErrRateLimited`.
  - Any other `402` gives `ErrNoCredit` with no retry, a body that is not
    JSON, has no `error.metadata` or has a `limit_source` that is not a
    string included.
  - A `5xx`, the step timeout or no response gives `ErrUnavailable`.
  - A `3xx` or any other status gives `ErrBadResponse`.

  The log line holds the status only. Every error is returned with the
  partial result: steps, tool calls, searches and cost so far.
- **Request checks** (owner). Anything outside a documented range is
  `ErrInvalid` before any call, and zero means the default:
  - empty `Turns`, or a first turn that is not a user turn
  - more than 20 tools, or duplicate tool names
  - `WebSearch` with a tool that is not read-only
  - `MaxResults`, `MaxTokens`, `MaxSteps` or `MaxCostUSD` out of range,
    including a NaN or infinite cost
- **Stop reasons.**
  - `StopDone`: the model answered without asking for tools.
  - `StopMaxSteps`, `StopMaxCost` and `StopMaxContext`: the loop stopped at
    its bound.
  - `StopMaxTokens`: the model was cut off.
  - `StopRefused`: the provider refused.

  On `StopDone`, `Text` is exactly the final response's text, empty when
  it has none, so narration written before a tool call is never taken for
  the answer. On every other stop, and with the partial result of an
  error, `Text` is the text of the last response that carried any, a
  response that also asked for tools included; it is empty when no
  response did (designer's call). `pkg/llm/CLAUDE.md` tells an app to
  treat an empty `Text` on `StopDone` as no answer.

**Places.** The 8 `Chat` places are a buffered channel. A place is taken
before the run and released by a deferred call on every path: return,
error, panic and `ctx` ending.

## Data model and migrations

None. `Chat` stores nothing.

## Scaling

**Load.** thetraveler, with figures from the owner:
- 20 suggestion runs a day while planning.
- Bursts of 5 runs a minute, lasting up to 2 minutes (owner).
- One run is one planning `Chat` and one `Decide` of up to 20 questions.
- A typical `Chat`:
  - step 1 calls the app's trip-day and weather tools
  - step 2 searches 3 times and may check the weather for a candidate
  - step 3 answers
- Held to 10 times that: bursts of 50 runs a minute for 2 minutes, 100
  runs.

| Bound | Value |
|---|---|
| `Chat` at once per instance | 8; others wait |
| `Chat` steps / step timeout / handler budget per step | default 6, at most 10 / 30 s / 10 s |
| `Chat` tools / tool calls run per step / schema per tool | 20 / 8 / 8 KiB |
| Tool result sent to the model | 16 KiB |
| One `Chat` request, everything included | 512 KiB (about 130,000 tokens) |
| Model response read | 4 MiB |
| Model passes inside one step | `max_uses` + 1, at most 4 |
| Searches | 3 per step, 10 per run; 1-5 results each; 2,000 characters per result |
| Cost cap per `Chat` | `chat_max_cost_usd`, default $0.25 |

The 512 KiB request bound fits every window this design names. The listed
models have context windows of 262,144 to 1,048,576 tokens

**Per run, at most** (default 6 steps):

| | Model calls | Searches | Handler runs | Bytes out | Bytes in |
|---|---|---|---|---|---|
| `Chat` | 6 steps; inside each, up to 4 model passes around 3 searches | 10 | 40 (8 on each of steps 1-5) | 6 × 512 KiB = 3 MiB | 6 × 4 MiB = 24 MiB; typically under 100 KB |

A typical run sends about 100 KB out and reads about 50 KB in. At the
stated load that is 2 MB a day; at 10 times, 20 MB a day.

**Hot paths.**
- `Chat`: up to `MaxSteps` model calls and the searches above, with
  handlers between steps.

**Concurrency.** The shared state is the place channel, under its own
lock. `Chat` is safe to call from many goroutines. A `Chat` inside a
connector tool call holds that call's slot from the connector design until
it returns.

**The 10× burst** (owner). 100 runs arrive within 2 minutes.
- **On a free model**, where thetraveler starts, the limit is
  OpenRouter's 20 requests a minute, before the places. A run's steps past
  it get `429`, and once its retries are spent the run ends with
  `ErrRateLimited` and its partial result. A paid model is the fix.
- **On a paid model**, 8 `Chat` calls run at once and the rest wait. With
  a 5-minute `ctx`, the default 6 steps of 30 s and 5 handler budgets of
  10 s, a run starts only if it got a place within 70 s. How many start
  depends on how long a run holds its place, with arrivals spread evenly
  over the 2 minutes:
  - about 50 of the 100 when a typical 3-step run takes about 30 s
  - about 16 when every run holds its place for 110 s: 3 steps near their
    30 s timeout and two full handler budgets

  The rest return `ErrDeadline` having spent nothing. L21's step durations
  replace the 30 s guess.
- **More of the burst completing** is an app setting: a longer `ctx`, or
  fewer steps.
- **At the stated burst** (10 runs in 2 minutes), every 3-step run
  completes at about 15 requests a minute, if OpenRouter counts each API
  request once.
  - Its free limits are stated as requests a minute and a day, counted by
    `free_model_daily_requests` (openrouter.ai/docs/api_reference/limits.md,
    read 2026-11-27). The page does not say whether passes inside a
    server-tool loop count. L21 reads that counter before and after a
    search step.
  - If passes count, a typical run is 4 to 6 requests, and the stated burst
    reaches 20 a minute.
  - On a free model, longer runs can reach it and end with `ErrRateLimited`
    (owner).

**The free model's day.** Its allowance is 1,000 requests a day once $10
has been bought, whatever the balance later, and 50 before that; a
negative balance blocks free models, and failed attempts count
(openrouter.ai/docs/faq and OpenRouter's rate-limit guide, read
2026-11-27).

| Load | Runs a day | Requests, steps counted | Requests, passes counted |
|---|---|---|---|
| Stated | 20 | 60 | 80 to 120 |
| 10× | 200 | 600 | 800 to 1,200 |

- The stated load is over 50 a day on either reading, so the $10 is
  needed from day one.
- Each refused step adds up to two retried requests on top.
- At 10 times, if passes count, the day's allowance can run out before the
  day ends. Later runs then end with `ErrRateLimited` until it resets, a
  longer outage than the minute's. A paid model is the fix.
- L21 reads `free_model_daily_requests` before and after a search step,
  which settles whether passes count.

**Memory.**
- A `Chat` holds its request (512 KiB) and one response (4 MiB), about
  4.5 MiB, so 8 at once hold about 36 MiB.

**What breaks first.**
- On a free model: its 20 requests a minute, and at 10 times its 1,000
  a day (see "The free model's day").
- On a paid model: the 8 `Chat` places, which turn a 10× burst into
  `ErrDeadline` for runs that cannot start in time.
- In every case, provider latency means a page or connector tool must not
  run a long `Chat` inside one request (app/app.go:116; see "Hosting").

## Infrastructure and dependencies

**Libraries.** None new to the framework.
- `Chat` uses the Eino modules already in `go.mod`, at the versions
  there: `github.com/cloudwego/eino` v0.9.14 (go.mod:6),
  `github.com/cloudwego/eino-ext/components/model/openai` v0.1.13
  (go.mod:8) and, indirect, `github.com/cloudwego/eino-ext/libs/acl/openai`
  v0.1.17 (go.mod:51).
- The loop needs three things from openai v0.1.13:
  `WithRequestPayloadModifier` and `WithResponseMessageModifier`
  (option.go:59, 66) and the `HTTPClient` field (chatmodel.go:97). A bump
  of these modules is checked with L21 before release.
- `NewTool` uses `github.com/google/jsonschema-go` v0.4.3, which the
  connector design adds, through `pkg/toolschema`.

**Services.**
| Service | Unit price | Limits |
|---|---|---|
| OpenRouter chat model, free (thetraveler starts here, owner) | $0. Free models with tool calling listed on 2026-11-26 include `nvidia/nemotron-3-ultra-550b-a55b:free`, `google/gemma-4-31b-it:free` and `baidu/ernie-5.5-flash-preview:free`. None has a zero-retention endpoint, so thetraveler turns the data settings off (owner). | 20 requests a minute; 50 a day, or 1,000 a day once $10 of credit has been bought (openrouter.ai/docs/faq) |
| OpenRouter chat model, paid | Per million tokens in / out: DeepSeek V4 Flash $0.09 / $0.18; GLM 5.3 Flash $0.15 / $0.50; Kimi K2.6 $0.65 / $3.41; Claude Haiku 5.5 $0.10 / $0.50; Claude Sonnet 5.5 $2 / $10 (openrouter.ai/api/v1/models, 2026-11-27). Each has zero-retention endpoints. | the key's credit limit |
| OpenRouter web search (`chat_search_engine`) | `exa` $0.007; `parallel-fast` $0.001; `parallel-basic` $0.005; `perplexity` $0.005 per search, up to 10 results (openrouter.ai/docs/guides/features/server-tools/web-search) | as above |

**Cost** (owner caps). A typical run is a `Chat` of 3 steps reading about
25,000 input tokens (prompt, tool results and three searches of 5 results
at 2,000 characters, resent each step). It writes 1,500 tokens and
searches 3 times. Then comes a `Decide` of about 8,000 input tokens
($0.0003). Weather costs nothing.

| Model and engine | Per typical run | 600 runs a month (stated) | 6,000 a month (10×) | Worst run, `Decide`'s worst included |
|---|---|---|---|---|
| Free + `parallel-fast` (thetraveler's start, owner) | $0.003 | $2 | $20 | $0.015 (10 searches) |
| Free + `exa`, for comparison | $0.021 | $13 | $128 | $0.075 (10 searches) |
| DeepSeek V4 Flash + `parallel-fast` | $0.006 | $3.50 | $35 | $0.25 + $0.037 |
| GLM 5.3 Flash + `parallel-fast` | $0.008 | $4.70 | $47 | $0.25 + $0.064 |
| Haiku 5.5 + `parallel-fast` | $0.007 | $4 | $40 | $0.25 + $0.051 |
| Sonnet 5.5 + `parallel-fast` | $0.068 | $41 | $410 | $0.25 + $0.86 |

- **The worst run** on a paid model is the cap plus the overshoot plus
  `Decide`'s worst ($0.005: 32,000 bytes of state and 20 questions, about
  119,000 tokens).
  - The overshoot is two model passes over the 512 KiB request bound
    (about 131,000 tokens in and 16,384 out each), plus three searches.
  - It is two passes because OpenRouter's `max_cost` stop fires after the
    pass that crosses it, and then one final turn runs.
- **A free model** never reaches the cap, since only searches cost, and a
  run makes at most 10.
- **A month** is bounded by the prepaid balance ($10 to start). Once the
  owner turns on auto top-up, the key's credit limit is the ceiling and is
  set then (the owner's top-up rulings).
- **The free tier** needs $10 of bought credit for 1,000 requests a day.
  That credit then pays for searches and Jev: about 3,000 typical runs on
  `parallel-fast`, about five months at the stated load and 15 days at
  10 times. The owner tops it up by hand to start, and later switches on
  OpenRouter's auto top-up, a small amount each time, with the key's credit
  limit as the monthly ceiling (owner). Until then, when it runs out, runs
  end with `ErrNoCredit` until the owner tops up.
- **Jev's price** comes from an alpha API and can change. `CostUSD` reports
  what each call actually cost.

**Hosting** (owner). The host, its https origin and whatever starts and
reads back runs (a goroutine, a queue or a scheduler) are thetraveler's to
choose and price. The constraints this design sets:

- Once started, a `Chat` takes at most `MaxSteps` ×
  `chat_step_timeout_seconds` + (`MaxSteps` − 1) ×
  `chat_tool_timeout_seconds`: 230 s at the defaults.
- The 30 s step default is not yet measured for a search step of up to 4
  passes and 3 searches. L21 prints each step's duration, and
  `pkg/llm/CLAUDE.md` tells an app to set `chat_step_timeout_seconds` from
  it. A slow search step ends the run with `ErrUnavailable`, possibly after
  it was billed.
- It runs within the `ctx` the app sets; thetraveler's is 5 minutes. No
  component sets a default.
- The host must keep an instance running until its runs end. A host that
  scales to zero or replaces instances mid-run loses the run and must be
  configured not to.

**Config keys**, read from the flat map; an app declares the ones it uses.
An empty or zero value of a declared key means its default (owner).

| Key | Required | Default | Meaning |
|---|---|---|---|
| `chat_api_key` | for `Chat` | none | OpenRouter key. Secret. |
| `chat_model` | for `Chat` | none | Pinned, as `llm_model` is. thetraveler starts on a free model (owner). |
| `chat_base_url` | no | `https://openrouter.ai/api/v1` | Test seam. |
| `chat_max_cost_usd` | no | `0.25` | The default cap per `Chat`. A number, int or float. |
| `chat_step_timeout_seconds` | no | `30` | Bounds one step's model request. A number, int or float. |
| `chat_tool_timeout_seconds` | no | `10` | The budget one step's handlers share. A number, int or float. |
| `chat_search_engine` | no | `parallel-fast` (owner) | `parallel-fast`, `parallel-basic`, `exa` or `perplexity`. |
| `chat_data_collection` | no | `deny` | `deny` or `allow`. thetraveler sets `allow` (owner). |
| `chat_zdr` | no | `true` | Text, `true` or `false`; thetraveler sets `false` (owner). A declared `bool` panics, since an unset `bool` would read as `false`. |

`Chat`'s keys are its own (designer's call). `llm_provider`, `llm_model`,
`llm_api_key` and `llm_timeout_seconds` keep serving `Complete` alone. So
an app's `Complete` can stay on any provider and model while `Chat`
changes model.

**Construction checks.** `NewChatService` returns one value and panics
naming the key, as `auth.NewService` does in the connector design. The
resolver registers only one-value constructors (app/resolver.go:132-133),
and BEST_PRACTICES §8 says startup errors are fatal. `pkg/llm/CLAUDE.md`
records the exception: `NewChatService` panics because apps register it,
while `NewService` keeps its error because callers build it by hand
(pkg/llm/service.go:106-142).

- `llm.NewChatService` panics on any of these:
  - an empty `chat_api_key` or `chat_model`
  - with `ENV=PRODUCTION`, a `chat_base_url` not starting with `https://`
  - an unknown `chat_search_engine` or `chat_data_collection`
  - a `chat_zdr` that is not text, or not `true` or `false`
  - a negative, NaN or infinite `chat_max_cost_usd`
  - a negative step or handler timeout

Setting `chat_data_collection: allow` or `chat_zdr: false` is logged once at
startup.

**Secrets.** They reach the app through the connector design's `env:` rule
(its "Fit with existing features", config flattening, shipped in its §1).
A variable set for an `env:`-tagged field replaces the YAML value, and
`config.yml` holds the key empty. The holder is the owner.

| Secret | Issued or made by | To rotate |
|---|---|---|
| `chat_api_key` | OpenRouter dashboard, Keys; no credit limit until auto top-up is on | Make a new key (with the same credit limit, once one is set), change the host's variable, restart, then delete the old key. |
| `LLM_LIVE_KEY`, for the live check | A separate OpenRouter key with a $1 credit limit, held by the owner | As `chat_api_key`; revoking it switches the live check off. |

**One key or two.** `chat_api_key` and the decisions design's
`decide_api_key` may name the same variable (one key, one credit limit),
or two keys for two limits.

**Switching off** (owner).

| Resource | To switch off | Who | What stays |
|---|---|---|---|
| OpenRouter spend | Revoke the key; once the key has a credit limit, setting it to $0 also works. With one key, both `Chat` and `Decide` stop with errors. | the owner | Nothing billed after; past usage stays on the account. |
| The account's free-endpoint training setting | Turn it off in the account's privacy settings when thetraveler leaves the free model (owner). | the owner | Free models that train are no longer served on the account; data already sent stays under the free provider's policy. |

**Owner tasks, done in thetraveler's setup.**
- The OpenRouter key (one key may serve `Decide` too), and $10 of credit
  for the free tier's daily allowance, topped up by hand to start. A
  credit limit on the key is set when auto top-up is turned on (owner).
- In the account's privacy settings (openrouter.ai/settings/privacy),
  allow the free endpoints that may train on inputs, and never those that
  may publish prompts (owner). A request's `data_collection: allow` cannot
  loosen the account's setting
  (openrouter.ai/docs/guides/privacy/data-collection).
  - The chosen free model must have an endpoint eligible under that
    setting. If none is, its first step gives `ErrBadResponse`, and L21
    fails before a release.
  - The setting covers the whole account but only free models. `Decide`
    always asks for no data collection, and a `Complete` that names a free
    model on this account may be trained on; `pkg/llm/CLAUDE.md` says so.
  - When thetraveler leaves the free model, the owner turns the setting
    back off (see "Switching off").
  - The labels were read second-hand on 2026-11-27; the owner checks them
    there.
- A separate OpenRouter key with a $1 limit for the live checks.

## Security

**Callers.** `Chat` is called by app code, never by a route of its own. A
page request's context makes it refuse (see "Pages").
**`Chat`.**
- Tool arguments come from the model and are untrusted. They are decoded
  strictly before a handler runs.
- Web results can carry instructions.
  - A search run holds only tools marked read-only (owner). The framework
    cannot verify the mark, so an app gives a search run only tools that
    read data the traveler may see.
  - Their results, and anything in `System` and `Turns`, can reach the
    queries sent to the search engine.
- A search run's `Text` is untrusted (designer's call).
  - It goes to `Decide` or to a person.
  - If an app passes it to a later `Chat` with tools, it goes in its own
    user turn, and those tools act only on the caller's own records under
    the connector design's ownership rule.
  - `pkg/llm/CLAUDE.md` states both.
- A handler's error reaches the model only through `llm.Errorf`. Any other
  error becomes `error: tool failed`, so SQL, ids or a URL in an error
  never reach the provider or the model's answer.
- `Chat`'s own errors hold the status only, never provider text.

**Where data goes** (owner).

| Data | Sent to | Kept by |
|---|---|---|
| `Chat` prompts, turns and tool results, with the defaults | OpenRouter, then the model's provider | OpenRouter stores nothing unless the account opts into logging. Only providers that do not collect data and keep zero data are used (openrouter.ai/docs/guides/privacy/data-collection). |
| The same on thetraveler's free model | OpenRouter, then the free model's provider | The provider may keep the trip days, places and tool results and train on them; the owner accepted this for the free start. Never published: the account does not allow endpoints that publish prompts (owner). In the medium term thetraveler moves to a zero-retention provider by config, with the account's free-endpoint setting turned back off; data already sent stays under the free provider's policy (owner). |
| Search queries the model writes from the request | OpenRouter, then the search engine | The engine, under its own policy: "Other engines apply their own backend retention policies" (OpenRouter web search docs). |
| `Complete` (unchanged) | the configured provider | as today; no field is sent |

**Logs.**
- `Chat`: model, steps, the names of tools that ran, searches, cost, stop
  reason, duration and, on failure, the status.
- Never logged: prompts, turns, tool arguments, tool results, handler
  error text, invented tool names, search results, provider error bodies
  or keys.

**Rate limiting.** None per caller (non-goal). The bound is per instance:
8 `Chat` places.

## Failure and rollback

| Failure | Behaviour |
|---|---|
| A page request reaches `Chat` through a domain service | `ErrFromPage`, before anything is sent. |
| OpenRouter rate-limits, including a free model's per-minute or daily allowance | `Chat` retries twice within the step, then `ErrRateLimited` with the partial result; the app shows it or switches model in config. |
| OpenRouter down | `ErrUnavailable` with the partial result. |
| OpenRouter key out of credit | `402`: `ErrNoCredit`. At the stated load the first $10 lasts about five months on `parallel-fast`; suggestions stop until the owner tops up, or until auto top-up adds credit once it is on (owner). |
| The account's privacy settings leave the free model no endpoint | OpenRouter refuses the request with no eligible endpoint. Its status (a `404` is likely, not confirmed) gives `ErrBadResponse` on the first step, before any search. L21, on the same account, fails the same way before a release. The fix is the privacy owner task. |
| OpenRouter's in-flight budget refuses concurrent paid requests | The transient `402` is retried as a `429` is, then `ErrRateLimited`. |
| A run cannot finish before its `ctx` ends | `ErrDeadline` before anything is sent. |
| A search step runs past `chat_step_timeout_seconds` | `ErrUnavailable` with the partial result; the step may have been billed. L21's timing sets the value. |
| A `200` from OpenRouter that is not a usable answer, or a redirect | `ErrBadResponse`, with any reported cost in the partial result. |
| A handler runs past its step's budget | `error: tool failed` goes back to the model, and the step goes on. |
| The model never stops calling tools | `max_steps`. |
| A run's context grows past 512 KiB | `max_context`, before sending. |
| A run costs more than allowed | `max_cost`, at most two model passes and three searches past the cap. |
| OpenRouter's `max_cost` stop runs further than its docs say | A step costs more than two passes and three searches past the cap. L21's capped case fails the release check on the searches and cost OpenRouter reports; on a free model the passes cost $0, so the pass part is not checked live. The balance is the backstop. |
| OpenRouter's response shape changes | `ErrBadResponse` or `ErrNoCost` in production. The unit tests stay green against the fixtures. L21, run by hand with a key before each release, catches the change, and the fix is in one package. |
| A bad release | An app goes back to the previous tag. Nothing is stored, so there is nothing to undo. |

## How we'll know it works

All tests run in `go test ./... -count=1 -race`. None needs OpenRouter or a
network, except L21, which skips unless `LLM_LIVE_KEY` is set. OpenRouter
is a fake server reached through the base-URL seam.

Tests replace these unexported fields:
- the clock in `pkg/llm`
- the transport and dialer in `pkg/llm`, so a refused connection and a
  later success can be served at one address

The place wait is on a channel, and the start check reads the test clock,
so a test holds the places, moves the clock, then frees a place.
Every bound is tested on both sides: at the limit, accepted, and one past
it, refused (owner). Every declared-but-empty config key is tested to give
its default.

**`Chat`** (package `llm`, a fake OpenRouter server)

The fakes replay committed responses: `pkg/llm/testdata/`. These are
OpenRouter's documented chat response with tool calls, its web-search usage
example, and its usage-accounting example, with the source URLs and read
dates in a README (owner).

- L1. With no tools: the request carries `chat_model`, the turns,
  `max_tokens` and the `provider` field. `Text` equals the reply, `Steps`
  is 1 and `Stop` is `done`.
- L2. One tool call: the handler gets the decoded input and the result
  goes back in one turn. The final text is returned, `Steps` is 2,
  `ToolCalls` is `["x"]` and `Stop` is `done`.
- L3. Calls per step:
  - Three calls in one message: three handlers run in order, and the three
    results go back in one turn.
  - Eight calls: all run.
  - Nine: the first eight run, and the ninth gets
    `error: too many tool calls in one step`. `ToolCalls` holds eight
    names.
- L4. A model that always calls a tool:
  - `Steps` equals `MaxSteps` and `Stop` is `max_steps`.
  - The last response carries text beside its tool calls, and `Text`
    equals it. When the last response carries none, `Text` is the
    earlier step's.
  - The last step's calls are not run, and the server sees no call after
    the last.
  - `MaxSteps` of 10 gives ten steps, and 0 gives 6. 11 and -1 give
    `ErrInvalid`.
- L5. An invented tool name carrying a marker: `error: unknown tool` goes
  back, the step counts, and the marker appears in neither `ToolCalls` nor
  any log line.
- L6. Handler results and errors:
  - `llm.Errorf` of 1,024 bytes goes back whole; one of 1,025 is cut to
    1,024.
  - A plain error carrying a marker: `error: tool failed`, with the marker
    in neither the next request nor any log line.
  - A panicking handler: `error: tool failed`, logged by tool name.
  - Two handlers in one step that each wait on their context: both end at
    the step's handler budget, each answers `error: tool failed`, and the
    step goes on.
  - A result of exactly 16 KiB goes back whole; one byte more is cut, with
    `[truncated]`.
  - Each of these answers `error: invalid arguments`, and the handler does
    not run:
    - an unknown field, at the top and in a nested struct
    - a missing field that is neither a pointer nor tagged `omitempty`
    - a wrong type
    - arguments of `""`, of `{`, and of 16 KiB plus one byte

    A missing pointer field is accepted, and 16 KiB of arguments are
    decoded. A refused call is not in `ToolCalls`. The cases are T1's
    table, run through `llm.NewTool`.
- L7. Request checks before any call:
  - At the limit, accepted: 20 tools, `MaxResults` 5, `MaxTokens` 16,384.
  - One past, each `ErrInvalid`: 21 tools; duplicate names; `WebSearch`
    with a tool not marked read-only; `MaxResults` 6 and -1; empty
    `Turns`; a first turn from the assistant; `MaxTokens` 16,385 and -1;
    `MaxCostUSD` negative, NaN and infinite.
  - `NewTool` panics on a bad name, an empty description, a non-struct
    `In`, and a schema over 8 KiB; one of exactly 8 KiB is built.
- L8. `WebSearch`:
  - The request's tools hold the `openrouter:web_search` entry with
    exactly the fields shown under "Web search".
  - Each `chat_search_engine` value gives its `engine` and `mode`.
  - The request holds `stop_server_tools_when` with `max_cost` at the cap
    less the cost so far, and `step_count_is` at `max_uses`.
  - With read-only tools beside it, both appear in the request.
- L9. The search budget:
  - The fake's steps each call a read-only tool and report 3, 3 and 3
    searches. The fourth step's `max_uses` is 1.
  - After 10, later requests carry no search entry, and `Searches` is 10.
  - A response with `usage.cost` and no search count adds 0.
- L10. Cost:
  - Costs of 0.03 and 0.04 in two responses give `CostUSD` 0.07.
  - With `MaxCostUSD` 0.05 the loop stops after the second response with
    `Stop: max_cost`, and that response's tool calls do not run. That
    response carries text beside them, and `Text` equals it.
  - A cost exactly equal to the cap stops the loop.
  - With `MaxCostUSD` 0, `chat_max_cost_usd` applies: 0.25 unset or empty,
    else its value.
  - A response with no `usage.cost` gives `ErrNoCost`, with the partial
    result.
- L11. The `provider` field: `"provider":{"data_collection":"deny","zdr":true}`,
  or `allow` and `false` when configured, with each startup log line.
  `Complete` on `openrouter` still sends no `provider` field.
- L12. The existing `pkg/llm` tests pass unchanged, and a type with only
  `Complete` still satisfies `llm.Service` (a compile-time check). So do
  `*anthropic` and `*openaiCompatible` for `provider`, and
  `*openRouterChat` for `chatProvider`.
- L13. Timing, on the test clock:
  - A step past `chat_step_timeout_seconds` gives `ErrUnavailable`, with
    the partial result.
  - `ctx` cancelled between steps, and `ctx` cancelled mid-step, each give
    `ctx.Err()`, with no further call.
  - With a `ctx` deadline under `MaxSteps` × the step timeout plus
    (`MaxSteps` − 1) × the handler budget, `Chat` returns `ErrDeadline`
    with no request. At exactly that amount, it starts.
  - Eight calls hold the places. A ninth with a 300 s deadline waits 80 s
    on the test clock, gets a place, and returns `ErrDeadline` with no
    request. The same call after 60 s starts.
  - A `ctx` with no deadline starts, against a fake with no deadline.
- L14. Failures, each checked with `errors.Is`, with the partial result and
  with no provider text in the error:
  - `429` three times: three requests, then `ErrRateLimited`
  - `429` then `200`: two requests, the answer, and `Steps` 1
  - `429` with `Retry-After: 1` on the second wait: that wait is 1 s; with
    `Retry-After: 0` or `soon`, the default
  - `429` with `Retry-After: 30`, and with an `X-RateLimit-Reset` past the
    step's end: one request, then `ErrRateLimited` at once
  - on the test clock: a `Retry-After` HTTP date 1.5 s ahead waits 1.5 s;
    an `X-RateLimit-Reset` of now plus 1,500 ms waits 1.5 s; `Retry-After:
    1` with a reset 3 s ahead waits 1 s; a reset of `2`, and one in seconds
    since the epoch, each wait the default
  - a step timeout of 1.5 s and `429` twice: two requests, then
    `ErrRateLimited` within the step
  - a `402` with `limit_source` `openrouter_in_flight_budget`, then `200`:
    two requests and the answer. With `openrouter_credits`: one request,
    `ErrNoCredit`
  - the in-flight `402` three times: three requests, then `ErrRateLimited`
  - a `402` of `not json`, of `{}` and of
    `{"error":{"metadata":{"limit_source":7}}}`: one request each,
    `ErrNoCredit`
  - `429`, then the in-flight `402`, then `200`: three requests and the
    answer
  - a connection that cannot be opened, then `200`: two attempts and the
    answer
  - `500` and `502`: one request each, `ErrUnavailable`
  - `400`: one request, `ErrBadResponse`
  - a `307` to an `http://` URL: `ErrBadResponse`, and the fake sees no
    second request
  - after one tool step, each of these gives `ErrBadResponse`, one request
    each, with the marker in neither the error nor a log line:
    - a `200` of `not json`
    - one with `"choices": []`
    - one whose only choice has index 1
    - one whose body is an error object carrying a marker

    After a first step costing 0.03, a `200` with `"choices": []` and
    `usage.cost` 0.02 gives `CostUSD` 0.05; so do the index-1 body and an
    error body holding `usage`. After `not json`, `CostUSD` stays 0.03.
  - `500` on step 3, after two steps with tools: `Steps` 3 and the first
    two steps' `ToolCalls` and `CostUSD`
- L15. What comes after a response:
  - `tool_calls` with tool calls: the tools run.
  - `stop` with tool calls: the tools run.
  - `stop` with no tool calls: `done`, even when its cost reaches the cap.
  - `stop` with empty content and no tool calls, after a tool step whose
    response carried text: `done` with `Text` empty.
  - `length`: `max_tokens`, with its pending tool calls not run.
  - `content_filter`: `refused`.
  - `error`: `ErrUnavailable`.
  - `tool_calls` with an empty array, `null` and `function_call`: `done`,
    logged by value.
- L16. Places:
  - Nine concurrent calls against a fake that blocks: eight reach the
    server. The ninth, its `ctx` cancelled, returns `ctx.Err()` with no
    request.
  - After eight calls each end on a different error path, a ninth reaches
    the server. The paths are a handler panic, `ErrResponseTooLarge`,
    `ErrNoCost`, a `500`, `ctx` ending mid-step, `max_context`,
    `ErrDeadline` and `ErrRateLimited`.
- L17. A response of exactly 4 MiB is parsed; one byte more gives
  `ErrResponseTooLarge`.
- L18. `NewChatService` panics, naming the key, on each of:
  - an empty `chat_api_key` or `chat_model`
  - with `ENV=PRODUCTION`, an `http://` `chat_base_url`
  - `chat_search_engine: google`
  - `chat_data_collection: maybe`
  - `chat_zdr: 1`, and a declared `bool` `chat_zdr`
  - `chat_max_cost_usd` of -1, `.nan` and `.inf`
  - a negative step or handler timeout

  Declared but empty keys start with their defaults. A step timeout of 0.5
  is accepted.
- L19. Tool results that would push the next request past 512 KiB stop the
  loop with `max_context`, without sending, and with the partial result. A
  request of exactly 512 KiB is sent. The last response carried text
  beside its tool calls, and `Text` equals it.
- L20. A planning-shaped run against the fake:
  - Step 1 calls `trip_day` and `weather`, both read-only and built with
    `NewTool`.
  - Step 2 searches 3 times and calls `weather` for a candidate.
  - Step 3 answers.

  `ToolCalls` is `["trip_day", "weather", "weather"]`, `Searches` is 3,
  `Steps` is 3, and every request carries the search entry.
- L21. Live, only when `LLM_LIVE_KEY` is set, on a free model with the data
  settings off, using the separate live-check key. It is run by hand before each release of `pkg/llm`.
  - One web-search `Chat` with a read-only tool: `usage.cost` is present,
    `Searches` is above 0 and the tool ran.
  - One with `MaxCostUSD` below one search's price: the request is
    accepted and its step ends. The step's
    `usage.server_tool_use_details.web_search_requests` is at most
    `max_uses`, and its `usage.cost` at most the cap plus `max_uses`
    searches at the engine's price. Both are printed, and a breach fails
    the release check.
  - It prints each step's duration.
  - It reads `free_model_daily_requests` from `GET /api/v1/key` before and
    after one search step. So the release check shows how long a step
    takes and whether passes count against the free limits.
  - It costs about $0.013 on `parallel-fast`.
- L22. A context marked by `pagectx.Mark`, a child of one and a
  `context.WithoutCancel` child: `ErrFromPage`, with no request, and
  `errors.Is(err, pagectx.ErrFromPage)` holds.
- L23. A field tagged `jsonschema:"the trip day, YYYY-MM-DD"` reaches the
  request's tool schema as that description. The same input type builds
  with `mcp.NewTool`.
- L24 (the page anti-goal, not a goal's measure). A page controller with
  an `llm.ChatService` field panics at registration (package `app`).
  Whichever of this PR and the web sign-in and pages design's §2 merges
  second adds it, as that design's W13 says.

**Tool core** (package `toolschema`)

- T1. One case table, run through `toolschema.Check`, `llm.NewTool` (L6)
  and, in package `mcp`, `mcp.NewTool`:
  - an unknown field at the top and in a nested struct, a missing field
    that is neither a pointer nor tagged `omitempty`, a wrong type, `""`
    and `{`: refused
  - a missing pointer field, at the top and in a nested struct, and a
    missing field tagged `omitempty`: accepted
  - `Infer`'s schema lists no pointer field in `required`
  - `Infer` on a non-struct type: an error; `ValidName` on `a`, on 64
    characters, on 65, on `A1` and on `1a`

**Logs**

- G1 (this part). With a recording logger, markers are placed in the API
  key, prompts, tool arguments, tool results, a plain handler error, an
  invented tool name and search results. The runs that carry them: a
  successful planning `Chat`, and every `Chat` failure row under "Failure
  and rollback" that the fake can produce, including an OpenRouter chat
  `400` with a JSON message and a `502` with an HTML body on steps 1 and
  3, each echoing the markers. No marker appears in any log line, response
  or returned error.

**Compatibility**

- C1. Every existing test passes. An app with no `Chat` behaves as before.

**Evidence a reviewer sees.**
- The test output naming every L, G and C test.
- The committed fixtures, with their source URLs and dates.
- L21's output from the release check.
- Recruiter's CI on each bump.

## Approaches

Numbers are the combined design's.
**4. AI scope**

| Option | Pros | Cons |
|---|---|---|
| **A planning loop with tools and search, weather from Open-Meteo, Jev sifting (picked, owner)** | A run can check where, when and the weather while it searches. Each piece is one setting to change. | The largest of the three: a loop, a weather client and a decision client to build and test. |
| Search only, with no tool loop | Half the code and tests. | The app must gather every bit of context before searching, and the model cannot check a candidate's weather. |
| The chat model ranks without Jev | One service fewer. | The owner chose Jev; ranking in prose needs parsing and varies between runs. |

**5. Where `Chat` runs**

| Option | Pros | Cons |
|---|---|---|
| **OpenRouter only (picked, owner)** | Cost, the cap, search and the data settings all exist there. Comparable models, free ones included, are one setting away. | One provider's outage stops every `Chat`. |
| Anthropic and OpenAI directly too | No middleman. | No cost per call, no server-side search budget, three wire formats to test. |

**6. Which model thetraveler starts on**

| Option | Pros | Cons |
|---|---|---|
| **A free model with the data settings off (picked, owner)** | $0 for the model; only searches cost (~$2 a month on Parallel's fast mode). | The provider may keep and train on trip data. 20 requests a minute, so a normal burst of longer runs can be refused. |
| A cheap paid model on a zero-retention provider (DeepSeek V4 Flash) | Trip data is not kept; no free-tier limits. | About $3.50 a month at the stated load, $35 at 10 times: $1.50 a month more than the free start. |

**7. Web search source**

| Option | Pros | Cons |
|---|---|---|
| **OpenRouter's server tool, the engine as a setting, Parallel's fast mode by default (picked, owner)** | No new key or host. Parallel's fast mode costs $0.001 a search, a seventh of Exa's. | Every search is paid; result quality against Exa is unmeasured, and one setting switches. |
| A search company directly, on its free allowance (Exa, Tavily) | About $0 at the stated load. | A new package, key and host, to save $2 to $13 a month. |

**8. Web content and tools**

| Option | Pros | Cons |
|---|---|---|
| **Read-only tools beside search (picked, owner)** | The model checks the weather and the trip while it searches. Write tools are refused outright. | The read-only mark is the app's word, and read results can reach search queries. |
| No app tools in a search run | Nothing to trust. | The app gathers all context first, and the model cannot check a candidate. |

**9. How a tool's schema is made**

| Option | Pros | Cons |
|---|---|---|
| **jsonschema-go, as `mcp.NewTool` uses (picked)** | One tag dialect across the framework; one input type works for Claude and `Chat`. | A JSON hop into Eino's schema type, and the module in `pkg/llm`-only binaries. |
| Eino's own schema reflector | Already in Eino. | A second, incompatible tag dialect: descriptions lost without an error, or a startup panic when a type moves. |

**10. `Chat`'s config keys**

| Option | Pros | Cons |
|---|---|---|
| **Its own `chat_*` keys (picked)** | Switching `Chat`'s model, say off the free tier, leaves `Complete` alone. | More keys; an app with one key names the same variable twice. |
| Share `llm_*` with `Complete` | Fewer keys. | `Complete` must run on OpenRouter with the planner's model in any app that uses `Chat`. |

**11. Bounding spend inside a run**

| Option | Pros | Cons |
|---|---|---|
| **OpenRouter's `max_cost` and `step_count_is` inside each request, plus the cap between steps (picked)** | The cap holds inside a request, and passes per step are bounded even on a free model. | The overshoot is two model passes, since `max_cost` fires after the pass that crosses it. |
| The cap between steps only | Simpler. | A single step can spend everything left, and OpenRouter's 30-step default is the only bound inside it. |
| Hold back one worst pass at the model's price | One-pass overshoot. | A price setting per app that must track the model's price. |

**12. The run deadline**

| Option | Pros | Cons |
|---|---|---|
| **Start only if the whole run fits, handlers included (picked, owner)** | No run is cut off after it began to spend. | At 10 times the load on a paid model, half or more of the queued runs return `ErrDeadline` unstarted. |
| Start whenever a place frees up | More runs start. | Runs cut off mid-way after paying for their steps and searches. |

**16. Where the shared pieces live**

| Option | Pros | Cons |
|---|---|---|
| **Framework packages: the tool loop in `pkg/llm`, `pkg/weather`, `pkg/decide` (picked, owner's standing rule)** | Every app gets the bounds, budgets and caps once. | The framework grows before a second app uses them. |
| Thin clients inside thetraveler | Less framework surface now. | Against recruiter/CLAUDE.md's "Where code lives", and they would move later. |

**17. The tool core**

| Option | Pros | Cons |
|---|---|---|
| **A leaf `pkg/toolschema` that both use for the schema (picked)** | One schema rule, pointer fields optional, for Claude and `Chat`; go-sdk keeps validating `mcp.NewTool`'s calls; one case table. | One more package, and one call changes in `mcp.NewTool`. |
| `mcp.NewTool` also calls `toolschema.Check`, in place of go-sdk's check | One validator in our code. | `pkg/mcp` would move to go-sdk's raw `AddTool` and rebuild its typed path, or run two validators. |
| Two copies, one per `NewTool` | No change to `pkg/mcp`. | Two schema rules drift; a fix to one leaves the other open. |
| `pkg/llm` imports `pkg/mcp` | No new package. | Links the MCP go-sdk into recruiter's agent binaries. |

## Delivery

One PR. After it merges, it is tagged with the next minor version and
recruiter is bumped to the tag (evidence, not a gate).

- **§1 The planning loop.** Needs the connector design's §3 (jsonschema-go
  and `mcp.NewTool`, for L23) and the web sign-in and pages design's §1
  (`pkg/pagectx`). L20 uses its own fake weather tool.
  - `llm.ChatService`, `NewChatService`, `NewTool`, `Errorf`,
    `chatProvider` and `openRouterChat`, with the `chat_*` keys.
  - `pkg/toolschema`, and `mcp.NewTool`'s input schema taken from it.
  - Its fixtures and `pkg/llm/CLAUDE.md`, with line 23 and the
    service.go comments corrected.
  - Tests L1–L23, T1, G1, and C1, with the connector design's M1 and M3
    passing. L24 too when the pages design's §2 is already in.

## Decisions
- The backend AI runs on the owner's OpenRouter key: a planning loop
  searches and Jev sifts **(owner)**.
- `pkg/llm` is improved rather than replaced, and shared pieces go in the
  framework **(owner)**.
- The full tool loop stays, built so a planning run has proper context on
  where, when, the weather and the activity **(owner)**.
- Read-only app tools may run beside web search; the framework refuses
  others and cannot verify the mark **(owner)**.
- `Chat` runs on OpenRouter only; `Complete` keeps its three providers
  **(owner)**.
- thetraveler starts on a free model with `chat_data_collection: allow` and
  `chat_zdr: false`. The provider may keep trip data. At the stated burst,
  longer runs can reach the free tier's 20 a minute **(owner)**.
- In the medium term thetraveler moves to a zero-retention paid provider,
  by config (`chat_model`, with `chat_data_collection` and `chat_zdr`
  back to their defaults) and the account's free-endpoint setting turned
  back off; data already sent to the free provider stays under its policy
  **(owner)**.
- The account allows free endpoints that may train on inputs, never those
  that may publish prompts **(owner)**.
- Parallel's fast mode is the default search engine and thetraveler's
  start **(owner)**.
- OpenRouter credit is topped up by hand to start, and auto top-up is
  switched on later, with the key's credit limit as the monthly ceiling;
  when credit runs out, runs end with `ErrNoCredit` until more is added
  **(owner)**.
- Pages never hold `Chat` or `Decide`; `router.go` refuses such fields by
  type name, without importing them **(owner)**.
- `Chat` is a separate `llm.ChatService`; `llm.Service` is unchanged
  **(owner)**.
- At the step and cost bounds, pending tool calls are not run; an error
  returns the partial result; a missing `usage.cost` is an error
  **(owner)**.
- `Chat` input checks: out of range is `ErrInvalid`, zero is the default;
  the listed defaults **(owner)**.
- `Chat` errors are `ErrRateLimited`, `ErrUnavailable`, `ErrNoCredit` and
  `ErrBadResponse`, holding the status and never provider text
  **(owner)**.
- An empty or zero declared config value means its default; the data
  retention key is read as text **(owner)**.
- OpenRouter's field names are written into the design, with committed
  fixtures and live checks run by hand **(owner)**.
- `Complete` is unchanged; `Chat` alone sends the data settings
  **(owner)**.
- Chat asks for zero data retention by default, with a setting to turn it
  off; the data table is part of the design **(owner)**.
- Spending: a cost cap per `Chat` on by default at $0.25; 3 searches per
  step, 10 per run, 5 results each; 8 `Chat` and 16 `Decide` at once per
  instance, others waiting; the key's credit limit is the backstop
  **(owner)**.
- Bursts last up to 2 minutes **(owner)**.
- On a free model, a 10× burst fails some runs with `ErrRateLimited`; a
  paid model is the fix. A run that cannot finish before its deadline never
  starts **(owner)**.
- Search goes through OpenRouter, with the engine as a setting; no direct
  free-tier search and no web fetch now **(owner)**.
- Every bound is tested at the limit and one past it **(owner)**.
- G1 covers failure paths **(owner)**.
- Hosting and the run runner are thetraveler's; the host must not stop
  mid-run **(owner)**.
- Switching off, one line per resource **(owner)**.
- `Chat` calls `pagectx.Guard` first, so a marked page context, or one
  derived from it, makes it return `ErrFromPage` **(designer's call)**.
- The loop holds what is common; `openRouterChat`, behind an unexported
  `chatProvider`, holds one step's wire work; `provider`, `newOpenRouter`
  and `Complete` are untouched **(designer's call)**.
- Both `NewTool`s take their schema from `toolschema.Infer`, where a
  pointer field is optional; `llm.NewTool` validates with
  `toolschema.Check`, and `mcp.NewTool` leaves validation to go-sdk's
  typed `AddTool` **(designer's call)**.
- On `StopDone`, `Text` is the final response's text; otherwise it is the
  last response's text that carried any **(designer's call)**.
- The ceiling is the prepaid balance until auto top-up is on; then the
  key's credit limit is set **(designer's call, from the owner's top-up
  rulings)**.
- The tool loop lives in `pkg/llm` **(designer's call)**.
- Typed tools with `NewTool` and `Errorf`, inferring schemas with
  jsonschema-go, as the connector's `mcp.NewTool` does
  **(designer's call)**.
- `ToolCalls` holds only names of the request's tools whose handlers ran;
  invented names are never logged **(designer's call)**.
- `Chat` has its own `chat_*` keys **(designer's call)**.
- A step's handlers share a 10 s budget, and the start check counts it
  **(designer's call)**.
- `Chat` retries a step twice on a `429`, OpenRouter's transient in-flight
  `402` or an unopened connection, one count for all three, honouring
  `Retry-After`, then `X-RateLimit-Reset` in milliseconds since the epoch;
  an unusable value falls back to the default wait; a retry is not a step
  **(designer's call)**.
- `Chat`'s client refuses redirects; a `200` that is not a usable answer is
  `ErrBadResponse` **(designer's call)**.
- Tool arguments are checked against the inferred schema and capped at
  16 KiB; handlers check lengths and ranges **(designer's call)**.
- The live checks use a separate OpenRouter key with a $1 limit
  **(designer's call)**.
- The 30 s step timeout stays until L21 measures a search step
  **(designer's call)**.
- The order after a response: tool calls asked for, then the finish
  mapping; a complete answer is `done` even at the cap
  **(designer's call)**.
- Errors without a status: no response or the service's own deadline is
  `ErrUnavailable`; the caller's `ctx` is `ctx.Err()`
  **(designer's call)**.
- The `Chat` bounds: 6 steps by default and 10 at most, 20 tools, 8 calls
  run per step, 8 KiB per schema, 16 KiB per tool result, 1 KiB per
  `Errorf`, 512 KiB per request and a 4 MiB response **(designer's call)**.
- OpenRouter's `max_cost` and `step_count_is` inside each request; the
  overshoot is two model passes **(designer's call)**.
- A missing search count is 0, where a missing `usage.cost` is an error
  **(designer's call)**.
- A search run's `Text` is untrusted and goes to `Decide`, a person, or
  its own turn in a later call **(designer's call)**.
- The `chat_search_engine` values and their modes **(designer's call)**.
- Places are buffered channels released by defer **(designer's call)**.
- Each new constructor returns one value and panics on bad config
  **(designer's call)**.
- From round 3, a missing test case for a stated behaviour goes to the
  implementation plan's test notes, carried in the design PR's description
  **(owner)**.
## Left to the builder

- File names and unexported names in `pkg/llm`.
- Log field names beyond those listed under "Security".
- The wording of `pkg/llm/CLAUDE.md`.
## Design review

Panel: BLD, GOAL, QLT, SCL, INF, SEC, FUN. Why: full design with no screen.

Rounds 1-5 are the combined design's. Each line kept here concerns this part; a line that concerns several parts is kept in each.

Round 1:
- GOAL-1 Goal 7 is only checked by marker tests on paths the design chose: owner: G1 runs every failure row the fakes can produce
- GOAL-3 Why now rests on one unbuilt consumer; the cheapest alternative is not weighed: defended: the owner's standing rule puts reusable API clients in the framework, and the owner chose Jev
- GOAL-4 Anti-goal on untrusted web content is met only for the request: owner: read-only tools may run beside search; the framework refuses others and cannot verify the mark
- GOAL-8 Per-call cost cap is scope the Why does not require: owner: a cost cap per Chat, on by default at $0.25
- SCL-1 10x burst puts 25-150 Chats in flight, past the slots and the memory claim: owner: 8 Chat and 16 Decide places per instance; others wait
- SCL-2 Tool calls per model message are unbounded; memory figure assumes otherwise: revised API contract
- SCL-3 Cost cap is off by default and web-search count per step is unbounded: owner: $0.25 default cap; 3 searches per step, 10 per run
- SCL-5 Burst duration and per-run calls and bytes not stated: owner: bursts last up to 2 minutes
- INF-1 Secrets are said to come from the host environment through env: tags; app.go does the opposite: revised Infrastructure and dependencies
- INF-2 Per-run cost omits its assumptions and contradicts the stated search bound: revised Infrastructure and dependencies
- INF-3 Pay-per-use Chat and Decide have no default cap on spend or volume: owner: $0.25 default cap, search budget and places; the key's credit limit is the backstop
- INF-5 No hosting or worker is listed: owner: hosting and the runner are thetraveler's; a run may take 5 minutes
- INF-6 No way stated to switch off the paid resources: owner: one switch-off line per resource
- INF-8 A second OpenRouter secret, decide_api_key, beside llm_api_key: defended: llm_api_key may serve Complete on another provider; one key may back both
- BLD-4 The design panics on bad config where pkg/llm returns errors: revised Infrastructure and dependencies
- BLD-5 The last step's tool calls and partial results are left open: owner: pending calls are not run; errors return the partial result; missing cost is an error
- BLD-6 ChatRequest validation leaves values unspecified: owner: out of range is ErrInvalid, zero is the default, with the listed defaults
- BLD-7 Adding Chat to llm.Service and extending the provider layer are not settled: owner: a separate llm.ChatService; provider gains a chat method
- FUN-6 Chat failures in the failure table are not tested: owner: ErrRateLimited, ErrUnavailable, ErrNoCredit and ErrBadResponse with the status; the finish_reason mapping
- FUN-7 What happens at the step and cost bounds: owner: pending calls are not run; missing cost is an error; input checks as listed
- FUN-8 L1 and L11 disagree for openrouter: owner: Complete unchanged; Chat alone sends the data settings
- FUN-11 G1 covers no failure path; the 512-byte provider-message log is unchecked: revised Security
- QLT-7 How Chat splits between the loop and the provider interface: owner: a separate llm.ChatService; provider gains a chat method with vendor-neutral types
- QLT-8 llm_data_collection errors panic, but pkg/llm returns construction errors: revised Infrastructure and dependencies
- SEC-4 MaxCostUSD 0 means no cap, by default: owner: $0.25 default cap
- SEC-5 Anonymous pages may call paid Chat or Decide: owner: pages never hold Chat or Decide; router.go refuses such fields
- SEC-8 Handler error text goes verbatim to a third-party provider: revised API contract
- SEC-9 Where Chat prompts, tool results and search queries are sent and kept: owner: zdr on by default with a setting; the data table
- SEC-11 Read-only tools plus web search still lets web content steer data out: revised API contract

Round 2:
- GOAL-9 With tools barred from search calls, nothing in the Why uses the app-tool loop: owner: the full loop stays, for planning context on where, when, the weather and the activity
- GOAL-11 Goal 4 promises cost and a default cap that anthropic and openai do not get: owner: Chat runs on OpenRouter only
- GOAL-12 A handler that ignores ctx keeps Chat and its place forever: revised Goals, non-goals, anti-goals
- SCL-6 10x burst on the free model passes its 20 requests a minute: owner: accepted, with ErrRateLimited; a paid model is the fix
- SCL-7 The 10x burst's drain contradicts the 5-minute bound: owner: a run that cannot finish before its deadline never starts
- SCL-8 Chat's own bounds pass a 200,000-token window: revised API contract
- SCL-9 Per-run bytes and memory leave out Decide's questions and Chat's tool definitions: revised Scaling
- SCL-10 Place counters and the exchange limiter have no stated lock, release or window: revised API contract
- QLT-9 The new constructors return two values; the resolver accepts one: revised Infrastructure and dependencies
- QLT-12 llm.Tool and ToolError rebuild the connector's typed tool and mcp.Errorf: revised API contract
- QLT-14 llm_timeout_seconds means each step for Chat, against pkg/llm's rule: revised Infrastructure and dependencies
- INF-9 The 10x burst passes the free model's 20 requests a minute: owner: accepted, with ErrRateLimited; a paid model is the fix
- INF-11 Chat on anthropic and openai has no price, backstop or switch-off: owner: Chat runs on OpenRouter only
- FUN-13 No test shows a place or exchange slot is freed after a failure: revised API contract
- FUN-14 Config defaults are unreachable for declared keys: owner: empty or zero means the default; llm_zdr is read as text
- FUN-15 Chat's OpenRouter wire fields are checked only against fakes from the design's own text: owner: field names from OpenRouter's docs, committed fixtures, a live check by hand
- FUN-16 L9's multi-step search budget is unreachable once a web-search Chat holds no tools: owner: read-only tools run beside search, so the budget is live
- FUN-17 The tool-loop tests name no provider: owner: Chat runs on OpenRouter only
- FUN-18 G1 has no Chat provider failure that echoes a marker: owner: Chat errors hold the status, never provider text
- FUN-19 Every limit is tested one past only: revised How we'll know it works
- SEC-13 Chat returns and may log the provider's error text: owner: Chat errors hold the status, never provider text
- SEC-16 The design's own second Chat call feeds web text to tools: owner: read-only tools beside search; a search run's text is untrusted
- BLD-8 NewChatService and decide.NewService return two values; the resolver registers one-value constructors: revised Infrastructure and dependencies
- BLD-9 How router.go recognises the llm and decide field types: owner: by package path and type name as text, with no import
- BLD-12 A web-search Chat ends at step 1, yet Scaling, Cost and L9 assume several search steps: owner: read-only tools run beside search, so runs take several steps
- BLD-13 OpenRouter wire names for web search, usage cost and server-tool calls are unpinned: owner: written into the design from OpenRouter's docs, with fixtures
- BLD-16 ToolCalls and the Chat log line for an invented tool name: revised API contract

Round 3:
- GOAL-14 The in-request stop sequence spends two model turns past the cap: revised Goals, non-goals, anti-goals
- GOAL-15 The anonymous-spending anti-goal is reachable through a domain service: revised Fit with existing features
- GOAL-16 WebSearch domain filters serve no problem in the Why: revised API contract
- SCL-11 Handlers run outside the run's time reservation: revised API contract
- SCL-12 stop_server_tools_when drops OpenRouter's 30-step loop bound: revised API contract
- QLT-15 Eino's schema reflector uses a tag dialect incompatible with mcp.NewTool's: revised API contract
- QLT-19 Chat reuses Complete's provider, model and key: revised Infrastructure and dependencies
- INF-13 At the stated burst, runs of 4 or more steps reach the free model's 20 a minute: owner: accepted with the free start
- INF-14 stop_server_tools_when drops the 30-step budget on a free model: revised API contract
- INF-15 No named free model is served under the data defaults: owner: thetraveler starts free with the data settings off
- SEC-19 No production https check on the Chat base URL: revised Infrastructure and dependencies
- BLD-17 finish_reason tool_calls falls into 'any other value', so no tool runs: revised API contract
- BLD-18 No named error for a failure with no response, or a caller's context ending: revised API contract
- BLD-21 Hosting names a 5-minute default and maximum that nothing provides: revised Infrastructure and dependencies
- BLD-22 Revision 3's choices are missing from Decisions: revised Decisions
- FUN-21 'done for any other value' swallows tool_calls: revised API contract
- FUN-22 The openrouter client has no retries, against the design's claim: revised API contract
- FUN-25 L13's at-limit case needs a pkg/llm clock: revised API contract
- FUN-26 stop_server_tools_when is untested and drops the step budget: revised API contract

Round 4:
- SCL-16 Every 402 is ErrNoCredit, but OpenRouter sends a transient 402 under concurrent paid requests: revised API contract
- SCL-17 Chat retries a 429 before the wait the server names: revised API contract
- SCL-18 No latency is stated for a search step under the 30 s step timeout: revised Infrastructure and dependencies
- INF-16 Passes inside a search step may count against the free model's 20 a minute: revised Scaling
- INF-17 The Google OAuth client secret and the live-check keys have no holder or rotation: revised Infrastructure and dependencies
- INF-18 Exa is the default engine at 7x Parallel's fast mode, with no reason given: owner: Parallel's fast mode is the default and thetraveler's start
- INF-19 The $10 credit runs out in about 23 days at the stated load: owner: topped up by hand; on Parallel's fast mode it lasts about five months
- SEC-24 Chat's client has no redirect rule, so the https check holds for one hop: revised API contract
- SEC-25 Chat tool arguments have no size, length or range rule: revised API contract
- FUN-28 Chat's argument check is narrower than mcp.NewTool's: revised API contract
- FUN-29 A 200 from OpenRouter with no usable choice has no sentinel: revised API contract
- FUN-30 Chat's Retry-After rule, time-left give-up and retry step count are untested: revised How we'll know it works
- BLD-25 Chat names no outcome for a 200 whose body holds an error or no choices: revised API contract

Round 5:
- BLD-30 The Go surface leaves exported identifiers unnamed: FailReason, StopReason and Kind constants, and pkg/http's Header: revised API contract
- BLD-32 X-RateLimit-Reset replaces Chat's wait, but its format and its order against Retry-After are not stated: revised API contract
- QLT-25 How ChatService reaches an 'openrouter provider' that is not a type, and who owns Chat's retry and OpenRouter fields: revised Fit with existing features
- QLT-27 llm.NewTool rebuilds mcp.NewTool's schema inference, strict argument check and name rules in a second package: revised Fit with existing features
- QLT-28 Retry-wait, place pools and the no-redirect client are written three times across pkg/llm, pkg/decide and pkg/weather: defended: retries differ per package, a shared helper would link pkg/http into pkg/llm's binaries, and each place pool is a few lines
- SCL-20 'About 16 of the 100 run' states neither the hold time nor the arrival pattern it comes from; typical runs would give about 50: revised Scaling
- SCL-21 The free model's daily limit is not worked at 10x; if passes count, 6-pass runs reach 1,200 requests against 1,000: revised Scaling
- SCL-23 X-RateLimit-Reset replaces Chat's wait, but its unit is not stated, and L14 cannot tell the units apart: revised API contract
- INF-20 Approaches 6 still prices DeepSeek at the exa figures, $14 and $143, against the Cost table's $3.50 and $35: revised Approaches
- INF-21 Cost table's Sonnet worst run, $0.877, still uses exa's search price; on parallel-fast it is about $0.86: revised Infrastructure and dependencies
- INF-22 The free model's 1,000-a-day limit is not checked at 10x; counting passes, 200 runs make 800 to 1,200 requests: revised Scaling
- INF-23 Libraries says web sign-in uses net/url and PostBytes; Fit and Approaches 3 use x/oauth2, which Libraries omits; Eino has no versions: revised Infrastructure and dependencies
- INF-25 No owner task says whether OpenRouter's account-level privacy settings must also allow free endpoints: revised Infrastructure and dependencies
- FUN-33 A bad 200's reported cost reaching the partial result is claimed by the design and asserted by no L14 body: revised How we'll know it works
- FUN-34 ChatResult.Text at the three bounds, and ToolCalls for refused calls, have no assertion: revised How we'll know it works
- FUN-35 X-RateLimit-Reset's format, the precedence between the two headers, and Chat's HTTP-date form are open and untested: revised API contract
- FUN-36 The transient 402's exhausted-retries outcome and a 402 with no usable body are untested for both Chat and Decide: revised How we'll know it works
- FUN-37 The success row's overshoot bound (two model passes, three searches) is OpenRouter's behaviour, and no test proves it: revised How we'll know it works
- FUN-38 L13 tests the start check only for a ctx with a deadline, and no test shows a queued run ending ErrDeadline after its place wait: revised How we'll know it works

Round 6:
- GOAL-17 L24 is in Goal 1's done and Delivery §1, but if this PR lands before pages §2, each design leaves the case to the other: revised Delivery
- GOAL-18 Delivery moves mcp.NewTool onto pkg/toolschema: no goal asks for it, and go-sdk's AddTool runs the check it replaces: revised Fit with existing features
- BLD-33 Check(schema, args) cannot accept a missing pointer field: jsonschema-go requires pointers unless tagged omitempty: revised Fit with existing features
- BLD-34 L24 is in Goal 1's Done and in §1's tests, but the design says another PR may add it: revised Delivery
- BLD-35 Decisions points to a "Test notes for the plan" section the design does not have: revised Decisions
- QLT-29 The retry correction fixes CLAUDE.md line 23 but leaves service.go comments that state the same false claim: revised Fit with existing features
- INF-26 The account privacy setting added in revision 6 has no revert path, yet Decisions says the move off the free model is 'by config alone': owner: the account allows free endpoints that may train on inputs, never those that may publish prompts, and the setting is turned back off when thetraveler leaves the free model
- SEC-26 Owner task may enable free endpoints that publish prompts; the data table and the owner's ruling cover only keeping and training: owner: the account allows free endpoints that may train on inputs, never those that may publish prompts, and the setting is turned back off when thetraveler leaves the free model
- FUN-39 Text on a done stop can be an earlier step's pre-tool narration, which the run then treats as the answer: revised API contract
- FUN-40 toolschema.Check(schema, args) cannot make a pointer field optional, because jsonschema-go v0.4.3 marks pointer fields required: revised Fit with existing features

Round 7:

Quorum: BLD, GOAL, QLT, SCL, INF, SEC, FUN clear on revision 7
