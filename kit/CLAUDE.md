# kit/ — `@simplegoapp/kit`

The TypeScript package apps build their Expo screens from, on the web and iOS, shipped as source: tokens, components and
lint rules; the client, `src/client/`, which makes every request and signs people in (its guide is
`kit/src/client/CLAUDE.md`); and the shared screens, `src/screens/`, with `AppRoot`, `DataView` and `LoadMore`. The look,
the states and the rules of a screen are in `kit/UI_STANDARD.md`; read it first.

Three entry points stand beside `src/` and draw nothing: `metro.js` (`withKit`, the development proxy to an app's Go
server), `app-check.ts` (`checkApp`, which an app's jest test runs over its own files) and `e2e.js` (the browser
harness). `fixture/` is the smallest app that follows the app checklist, and the kit's own proof in a browser; its guide
is `kit/fixture/CLAUDE.md`.

## Commands

- `make check-kit` — install, type-check, lint and every test, then the fixture's `check`, from the repository root
  (CI runs this)
- `EXPO_NO_TELEMETRY=1 pnpm --dir kit/fixture run check` — the fixture alone: its types, type-check, lint, jest, both
  exports and the bundle check
- One test file, from `kit/`: `env -u AI_AGENT -u CLAUDECODE TZ=America/Denver pnpm exec jest --maxWorkers=2 <file>`.
  `env -u` matters: jest 30 prints only totals when it detects an AI agent, and lists each test otherwise.
- A file ending `.web.test.tsx` runs under the web preset only, `.ios.test.tsx` under iOS only, any other under both.

## Adding a component

1. The component in `src/ui/`, with a `testID` of `<Component>.<part>` on each part it draws, and its export in
   `src/ui/index.ts`.
2. Its row in the document's `## Components`, its parts in the size and colour lists under that table and, when it is
   interactive, its rows in `## Component states`.
3. Its subject in `test/subjects.tsx` when it is interactive, its sizes in `test/sizes.tsx`, and its parts in the lists
   of `src/ui/complete.test.ts`, which fails while any of these is missing.
4. Its own tests beside it, each seen to fail first.
5. Its place in the `Gallery`, in each state a prop sets.

A new shared screen or `DataView` state is its code in `src/screens/`, its row in `kit/UI_STANDARD.md` and its K test.

## Traps

- Styles are plain objects, never `StyleSheet.create`: jsdom misreads sizes and weights from the class rules that makes,
  so the size tests could not read them.
- An overlay leaves on a timer of `motion.exit` (`usePresence`), never on an animation's completion callback: under jest
  the web's `Animated` ends at once, so a callback would remove it immediately.
- A web test sends keys with `pressKey` from `test/enter`: jsdom leaves out the click a browser makes for Enter or Space.
- A change that must be drawn before a browser's handler returns (`pagehide`) goes through `drawNow`: React draws any other
  after it, and the browser may freeze the page first.
- `AppRoot`'s gate covers the `Stack` through its `layout` and never unmounts it to hide a screen: a `Stack` that unmounts
  forgets its place, and on the web the address with it.
- The query library reports a change by a timer, so a test that reads the screen after an answer first does `await pass(0)`.
- `e2e.js`, the browser harness an app's Playwright tests start from, is under `files` in tsconfig.json and not under
  `include`: there the compiler drops it for `e2e.d.ts` of the same name, and checks nothing of it. Its tests are the
  fixture's, `kit/fixture/e2e/harness.e2e.ts`, which need a browser.

## Architecture rules
- In `src/ui/`, every colour, size, gap, weight, duration and easing comes from the tokens, however it is written: inside a longer string, a template, a variable or arithmetic. An animation always states its duration, so none is a spring. `src/ui/icons.ts` holds node lists and no styles.
- A screen draws only with the kit's components, the app's `src/ui/`, and the `react-native` and router names the screen rule allows, under whatever name they are imported.
- A screen whose title shows data passes a fixed `documentTitle`.
- Every `Stack` navigator sets `headerShown: false`, and no layout file passes an option that styles or draws.
- Nothing in `src/ui/` makes a request, stores, logs, copies or shares anything, or loads an image, by any package or platform call.
- An address taken from data leaves a screen only through `LinkButton` or `ListRow`, never through `router`, `Redirect`, `location` or `window.open`.
- Client source is `.ts` or `.tsx`, under `src/` or a root `app/` only.
- Every request of an app goes through the client `createClient` returns; no `fetch` and no other HTTP library.
- No API data and no credential in any browser storage. On the phone, only the kit's keychain item and saved copy hold them.
- No secret in an `EXPO_PUBLIC_` variable; `EXPO_PUBLIC_API_URL` is the only one.
- Query hooks are imported from the kit, never from the query library.
- A route file has no platform ending and no dot in its name; web-only code sits in a `.web` module outside `src/app/`.
- A route's path and query carry opaque ids only.
