# pkg/webapp — a web app's export, served from memory

`New(dist, production, log)` reads an Expo web export once, at startup, and
returns the `http.Handler` that serves it. The handler decides nothing about
routes, methods or callers: whoever mounts it sends it only the requests the
web app answers. It reads no cookie.

## What it keeps

Every regular file, by its path within `dist`, with its content type and its
`ETag` (the first 32 hex characters of the bytes' SHA-256, in quotes). Never a
symlink, nor a file under a path segment that starts with `.`, and it logs no
file it skips. pnpm keeps packages under `.pnpm` and an export copies that name
into an asset's path, so an image or font from a package would be missing: a
client keeps its own copy of what it shows. Nothing on disk is read after
startup, so a new export needs a restart, and a path that leaves
`dist` names no file.

- Over 32 MiB (33,554,432 bytes) or 10,000 files, `New` panics and names the
  bound. Skipped files count toward neither.
- Without a regular `index.html`, `dist` is not an export: production panics;
  elsewhere one log line, and every answer is `503` `web app not built`. This
  is checked before anything else is read, so a `dist` that points at a
  working directory publishes nothing and never meets a bound.
- `app.WebApp: web export loaded` logs `files` and `bytes` once.

## What it answers

The path names a kept file: that file. It names none and its last segment
holds a `.`: the `404` problem, so a stale asset never gets HTML. Otherwise
`index.html`, `200`: the client's router reads the path.

`http.ServeContent` writes from the kept bytes, so no request copies a file
and `If-None-Match` gets a `304`. `Range` is ignored and the whole file sent:
`ServeContent`'s own `416` is plain text and drops `Cache-Control`. Nothing is
compressed; that is the host's to do.

The server's 15 s `WriteTimeout` (app/app.go) cuts a slower download, and a
retry starts from the first byte. At 1 Mbit/s that is 1,875,000 bytes for all
the files a page fetches at once, added together, so a client tests its export
against that number or relies on a host that compresses or buffers. Nothing
here checks or logs it.

## Headers on every answer, problems included

- `Content-Security-Policy`: everything from the app's own origin only.
  `script-src` is `'self'` and one `'sha256-…'` for each `<script>` of
  `index.html` with no `src`, computed at startup, so an inline script that is
  not in the export does not run. Styles stay `'unsafe-inline'`: whether
  react-native-web and the export's own `<style>` load without it is not
  verified, and a policy that blanks the app is worse. Injected CSS still has
  nowhere to send anything: `img-src`, `font-src` and `connect-src` name no
  other origin.
- `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`,
  `Cache-Control: no-cache` (a browser asks again each time, and the `ETag`
  makes that cheap). `ETag` on a file only.

## Content types

From the table in `webapp.go`, by lower-cased extension, never the system's:
`html`, `js`, `css`, `json`, `map`, `txt`, `svg`, `png`, `jpg`, `jpeg`, `gif`,
`webp`, `ico`, `woff`, `woff2`, `ttf`, `otf`, `wasm`. Anything else is
`application/octet-stream`, which `nosniff` keeps a browser from running: add
a new kind of asset to the table and to `TestV2Types`.

## Memory

The export is live for the life of the process, and Go's heap goal counts live
bytes twice. In an app with `app.MCP` too, `Heap.Bound()`
(`pkg/mcp/mcptest`) plus twice the export's bytes is at most 400 MiB. The
bytes are in the `web export loaded` line.
