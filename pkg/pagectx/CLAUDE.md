# pkg/pagectx — the page mark

`Mark` says "this request is a page's or the sign-in callback's"; paid calls
refuse it. `Guard(ctx)` returns `ErrFromPage` on a marked context or any
context derived from one, `context.WithoutCancel` children included, and nil
otherwise.

## Rules

- A package that makes a paid call calls `pagectx.Guard(ctx)` before anything
  else, and declares `var ErrFromPage = pagectx.ErrFromPage`, so one
  `errors.Is` answers for every such package.
- `pagectx` imports only `context` and `errors`. `pkg/http`, `apierror` and the
  paid packages read it without importing each other; keep it a leaf.
- Only `router.go` marks a context (§2 of the web sign-in and pages design).
  Handlers never call `Mark`.
