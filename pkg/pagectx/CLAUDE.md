# pkg/pagectx — the page mark and the logged path

`Mark` says "this request is a page's or the sign-in callback's"; paid calls
refuse it. `WithLogPath` carries the route pattern a request logs under. The
two are independent and both survive `context.WithoutCancel`.

## Rules

- A package that makes a paid call calls `pagectx.Guard(ctx)` before anything
  else, and declares `var ErrFromPage = pagectx.ErrFromPage`, so one
  `errors.Is` answers for every such package.
- `pagectx` imports only `context` and `errors`. `pkg/http`, `apierror` and the
  paid packages read it without importing each other; keep it a leaf.
- Only `router.go` marks a context (§2 of the web sign-in and pages design).
  Handlers never call `Mark`.
