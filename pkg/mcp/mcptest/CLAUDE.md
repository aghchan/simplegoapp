# pkg/mcp/mcptest

Test support for an app's connector tools. Import it from `_test.go` files
only; it starts servers, sets the process-wide measurement hook and changes
the collector's settings while it runs.

## Acceptance before deploying

An app runs `RequestHeap` over `Heaviest`'s bodies for every tool, as part of
its acceptance, before it deploys, and holds `Heap.Bound()` (2 × 40 ×
`PeakLive` + `Baseline`) to at most 400 MiB. It may add its own bodies as
`given`.

## `Heaviest`

- It first runs startup's `In` checks (`internal/shape`'s `Check`) and fails
  the test with startup's own message on a mistake.
- The body rule: one `values` body per slice and map reached from `In`
  through struct fields, pointers and arrays, each filled with its element's
  smallest valid value up to 8,192 values or 256 KiB, named by a `Path` such
  as `a[0].s`; one `string` body for the first string field, shallowest
  first, filled with `\"`. An `In` with neither gets its smallest valid value
  as `values`. Only a `values` body for a slice or map has a `Path`.
- A slice or map is recorded only if its filled body stays within 32 levels;
  a deeper one gets no body. More than 32 recorded fail the test with
  `mcptest: tool <name> In has more than 32 slices and maps; pass the bodies for it as given`.
- A map key, element or required field that decodes itself, read through
  pointers and arrays, fails the test with
  `mcptest: tool <name> In <path> holds <type>, which decodes itself; pass the bodies for it as given`.
  The app then passes that tool's bodies as `given`. An optional field of
  such a type is left out of the bodies without a failure, so it is not
  measured unless the app passes a body that fills it as `given`.

## `RequestHeap`

- `Heap` holds only `runtime/metrics` figures, which read the same on every
  platform, and no resident set.
- `Baseline`, and so `Bound()`, mean something only for the first
  `RequestHeap` in a process: `/memory/classes/total:bytes` counts mapped
  memory, released or not, and does not fall. Measure an app's tools in a
  test binary of their own, with one call.
- It serves with a discarding logger (`discard`), so its figures leave out
  the per-call log line. That line is written inside the place but is small:
  at most one under 8 KiB per place at a time (an estimate).
- A `Heaviest` body's result is replaced by one at the 256 KiB result cap; a
  `given` body keeps the handler's own. The worst body fills every place:
  8 clients that never read and 32 handlers held to return together. That
  needs answers big enough to stay in their places through 16 KiB socket
  buffers; a worst body whose answer is small fails with
  `mcptest: tool <name> <rule> body: reader places did not reach 8 (<held> held)`,
  and one whose 40 places are never all held with
  `mcptest: tool <name> <rule> body: reader places did not reach 40 (<held> held), <e> of 32 handlers entered`.
  The 32 reading clients read their answers once all 32 handlers have been
  entered, when the 40 places are counted, or once 10 s have passed without;
  the heap goal and the memory from the OS are kept only from the moment the
  count reads 40.
- Every body must reach the handler (`mcptest: tool <name> <rule> body did not reach the handler: status <code>`),
  and the worst body's calls must succeed. A hold armed over calls that
  never reach `Result` cannot fill. A 200 is written only once its call has
  left `Result` or never reached it (a tool error is a 200 too); a call that
  never reaches it leaves the hold short, and the handlers parked there are
  answered by the cut's 504. So when all 32 answers are 200s no handler is
  left waiting. When any is not a 200, `RequestHeap` sends one more call of
  the worst body every 100 ms, up to 32, until the held handlers are
  released, and fails: with the 40-places message when the 40
  were never counted, or with
  `mcptest: tool <name> <rule> body: with every place held, the 32 held calls did not all return a result within 10s`
  when they were. If those calls fail too, the held handlers stay parked and
  the run also reports `mcptest: reader places did not empty (<n> held)`.
  Every request it makes is bounded by 30 s, so a stuck run ends in a
  failure, not a hang.
- When it returns, failed or not, `measure.Current` is nil, the places are
  empty, and its server, issuer and samplers are gone.

## No `t.Parallel`

Do not use `t.Parallel` in a package that calls `RequestHeap`. While it runs,
every connector in the process gets its stand-in result and waits on its
32-result hold, so a test beside it would be measured or hang; a second
`RequestHeap` fails with
`mcptest: RequestHeap is already running in this process; do not use t.Parallel with it`.
`go test` runs each package in its own process, so other packages are not
touched.
