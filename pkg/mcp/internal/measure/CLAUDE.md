# pkg/mcp/internal/measure

The one hook `mcptest.RequestHeap` uses to measure a connector's memory: it
holds tool results until a set number are in, and replaces them with a stand-in.

- `Current` (`atomic.Pointer[Hook]`) is nil in production. `RequestHeap` alone
  sets it, with `CompareAndSwap(nil, h)`, before it builds its handler; it
  clears it with `Store(nil)` once the reader and slot counters read zero, and
  again in `t.Cleanup` so a failed run clears it. A swap that finds it set
  fails the test (no `t.Parallel` beside `RequestHeap`).
- `NewHandler` registers its reader count with `SetReaders` (first
  registration kept). The call wrapper loads `Current` once per call: `Enter`
  after the slot is taken and before the handler, `Result` after a successful
  marshal of `Out` and before the 262,144-byte check. Errors and panics never
  reach `Result`, so a `Hold` is armed only over tools whose calls succeed.
  A second `Hold` while one is pending panics
  (`measure: Hold while a hold is pending`).
- Imports one way: `pkg/mcp` and `mcptest` import `measure`; `measure` imports
  only `sync` and `sync/atomic`.
- Production pays one atomic load and a nil check per tool call. A second hook
  needs its own design; do not add one here.
