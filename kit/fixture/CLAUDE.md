# kit/fixture/ — the kit's own proof

The smallest app that follows the app checklist (docs/superpowers/specs/2026-12-25-app-client-design.md, **The fixture
app**): this repository's browser run (E1 to E6, E8, E9) and, later, the first phone run (H2) are made on it.

- It is never deployed and is no starter: an app's `client/` is built from the checklist, not copied from here.
- Its orders have no owner, so `/` is not a shape to copy.
- The build with no server is the fixture's alone. A phone whose `EXPO_PUBLIC_API_URL` is empty or unset, and a web build
  where it is set and empty, make no client (`src/server.ts`): the layout then draws `/gallery` and `/long-list` and sends
  every other route there. An app always has a server, and the checklist does not offer this.
- `src/web/` is a web-only pair: `check-bundles.mjs` fails unless each export holds its own module alone. An app with a
  web-only screen copies the script into its `check`, with markers of its own.
- Its tests may import `kit/test/` by a relative path; an app cannot.

## Commands

- `EXPO_NO_TELEMETRY=1 pnpm --dir kit/fixture run check` — the types, type-check, lint, jest, both exports and the bundle
  check; `make check-kit` ends with it. The exports are written to `dist/` and `dist-ios/`, which git ignores.
- One test file, from `kit/fixture/`: `env -u AI_AGENT -u CLAUDECODE pnpm exec jest --maxWorkers=2 <file>`.
- `pnpm --dir kit/fixture run types` after a change to `api/v1/openapi.yml`.
- The browser tests, from the repository root, with Postgres and a `local.yml` as README.md says:
  `pnpm --dir kit/fixture run export:web && pnpm --dir kit/fixture run e2e`.

## Adding a route

1. The file in `src/app/`, and its line in `test/fixture.ts`, which loads the route files for jest.
2. Its jest test, one for each state it draws.
3. Its visit in `e2e/harness.e2e.ts`.
4. A flow in `e2e/` when it writes.

## Traps

- `test/fixture.ts` loads the route files anew for each test, so that `src/client.ts` reads the variable of that moment.
  A package the route files and the kit both import must be in its `shared` list, or the files get a second copy whose
  contexts the kit's components never see.
- `e2e/failing/` holds the cases the harness must fail, and no run of `e2e` reads them: `e2e/harness.e2e.ts` starts
  Playwright over each as a process of its own and expects its message. A new check of the harness gets a case there.
- A case that sets its own window stands in `e2e/look.narrow.e2e.ts` or `e2e/look.wide.e2e.ts`: `playwright.config.ts`
  gives each to the project of that window alone, since the other would only run it a second time. Every other file
  runs under both.
- A test that answers an app file `404` on purpose uses Playwright's own `test`: the harness's fails it for that answer.
- A list draws its first ten rows alone under jest: a test reaches a later row through the filter, not by its place.
