# pkg/pagectx — the page mark

`Mark` says "this request is a page's or the sign-in callback's"; paid calls
refuse it. `Guard(ctx)` returns `ErrFromPage` on a marked context or any
context derived from one, `context.WithoutCancel` children included, and nil
otherwise.

## The logged path

`WithLogPath(ctx, path)` stores the one path that log lines and problems may
show for a request (a page's route template, never the real URL); `LogPath`
returns it, and `ok` means a logged path is set. An empty path returns `ctx`
unchanged. It is independent of the mark: a logged path alone never makes
`Guard` refuse.

- Only `Handler()`'s `logPathMW` sets it.
- `pkg/http`'s log sites and `apierror.Write` read it.

## Rules

- A package that makes a paid call calls `pagectx.Guard(ctx)` before anything
  else, and declares `var ErrFromPage = pagectx.ErrFromPage`, so one
  `errors.Is` answers for every such package.
- `pagectx` imports only `context` and `errors`. `pkg/http`, `apierror` and the
  paid packages read it without importing each other; keep it a leaf.
- Only `router.go` marks a context (§2 of the web sign-in and pages design).
  Handlers never call `Mark`.
