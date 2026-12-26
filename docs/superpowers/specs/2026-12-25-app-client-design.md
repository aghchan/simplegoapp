# The app client kit

- Size: full
- Status: in review
- From: the unapproved draft "App standard and Expo starter" (`docs/superpowers/specs/2026-12-03-app-standard-and-expo-starter-design.md` on branch `claude/sleepy-babbage-yagb39-expo-design`, commit ba7f382), the client half of its delivery parts 3 to 5, split off on 2026-12-25; session https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

Paths are this repository at 3080fcd unless a line says otherwise. Three documents are cited by short name:

- "The sessions design": docs/superpowers/specs/2026-12-25-app-sessions-design.md, approved.
- "The UI standard": docs/superpowers/specs/2026-12-25-ui-standard-design.md, approved, on `main` at 284182b.
- "The draft": the design in From.

Outside sources, read 2026-12-26 unless a line gives another date, are cited by these short names:

- `expo-go-src`: files under https://raw.githubusercontent.com/expo/expo/sdk-58/apps/expo-go/ios/, the source of the Expo Go app for SDK 58.
- `eas`: `build/` in https://registry.npmjs.org/eas-cli/-/eas-cli-28.5.0.tgz.
- `expo-docs`: files under https://raw.githubusercontent.com/expo/expo/main/docs/pages/, the source of docs.expo.dev, which this session cannot reach.
- `gh-docs`: files under https://raw.githubusercontent.com/github/docs/main/, the source of GitHub's documentation.
- `query`: `src/` in https://registry.npmjs.org/@tanstack/query-core/-/query-core-5.108.10.tgz.
- `probe`: throwaway runs of 2026-12-26, not committed: a pnpm 12.30.1 workspace holding a stand-in kit and a fixture app on Expo 58.1.5 and `expo-router` 58.1.2 (Node 22.23.5, Linux), its web export served by a small stand-in for `app.WebApp` with that design's policy and dot rules and its session routes, in headless Chrome for Testing 158.0.8127.88 at 320 × 640; Metro's development server; the query libraries and `openapi-fetch` under `jest-expo`; and `openapi-typescript` over `api/v1/openapi.yml`.

"Delegated" marks a decision the coordinator of this work made under the owner's 2026-12-25 authority ("you have authority to make decisions"); the owner may overrule it.

## What we're building

What an app on the framework needs to ship a signed-in client for the web and the iPhone from one Expo code base. It is for the people who use such an app (first the owner, on thetraveler), and for Claude, which builds each app's `client/`.

1. **The kit's client half**, added to `@simplegoapp/kit` beside the UI standard's components: a typed API client with a limit on every request, sign-in on each platform, the phone's saved copy, and one root component that wires them.
2. **The shared screens and one data view**: sign in, account, web only, not found and "Something went wrong"; and `DataView`, which draws the loading, empty, error, offline and signed-out states of every data screen the same way.
3. **What an app's `client/` holds**, as a checklist in docs/BEST_PRACTICES.md, and the smallest fixture app, inside `kit/`, that proves the kit, the web export and the Go server work together in a real browser.
4. **Shipping**: the web export the Go server serves; a GitHub workflow that publishes the phone app as an EAS Update, which App Store Expo Go opens; and a daily check that opens the pull request moving everything to a new Expo SDK.
5. **The standard for TypeScript**: `## TypeScript` blocks in three lenses, a "New screen" golden flow and a BEST_PRACTICES section.

## Why

- Problem: the framework is Go only. Its approved session routes and web app serving have no client, and the UI standard's components have no app to run in. Each app would otherwise write its own sign-in, offline rules, retry rules and states.
- Why now: thetraveler, the first app, needs a web planner and a phone itinerary behind one sign-in (owner, 2026-12-03 and 2026-12-25). Its client design cites this one. App Store Expo Go is also expected to change SDK in early January 2027 (not verified; https://expo.dev/changelog/sdk-59-beta as a search summary read 2026-12-25, which reading the page verifies), so the automation of part 4 is needed within weeks.
- Success: every CI test under "How we'll know it works" passes; and thetraveler's `client/` can be written from the checklist with no framework change for sign-in, states, saving or shipping. H1 then shows the phone half on a real iPhone.

## Goals, non-goals, anti-goals

Goals:
1. A person signs in, uses the app and signs out in a browser. Done: E1, E2 and E5 pass.
2. A person signs in and signs out on an iPhone. Done: K8-K10 and E7 pass, and H1 (a) passes once.
3. On the iPhone, what was opened once stays readable with no network, and is cleared only on sign-out or when a different person signs in (owner). Done: K11-K14 pass, and H1 (b) to (f) pass once.
4. Every screen says what is happening while a sleeping server wakes, and every request ends. Done: K2, K5, K15 and K16 pass.
5. The kit, the export and the Go server work together in a real browser, at 320 px and at 1280 px. Done: E1-E6 pass, the UI standard's B1 among them (E4).
6. An app takes the kit at the same commit as the Go framework, and a mismatch fails its tests. Done: K19.
7. The phone app publishes on push, and moves to a new Expo SDK by a pull request nobody has to remember. Done: P1 and P2.
8. The standard covers TypeScript. Done: R1.

Non-goals:
- Tokens, components and the screen rule (the UI standard); server routes and the session rules (the sessions design); hosting; thetraveler's screens.
- A sample starter app, sample order screens, and ownership of the sample orders (delegated, 2026-12-25). thetraveler's `client/` is the first app and the shape later ones copy.
- Android, push notifications, a theme switch, offline writes, any sign-in but Google, and keeping web data between visits (owner, 2026-12-03).
- A development build, a native build in CI, TestFlight, the App Store and universal links: each needs the paid Apple programme or a macOS runner.
- A client for a second framework, server rendering, and starting the web app offline.

Anti-goals:
- A credential that page script can read, or API data in any browser storage (E3, K4).
- One person seeing another's data on a shared browser or phone after signing in (K7, K10, K13).
- Losing the phone's saved copy for any reason but the owner's two: not a `401`, a failed refresh, a sleeping server or a new version of the app (K11, K12, H1 (f)).
- A control that stays busy with no end (K2).
- A step the owner has to repeat, or any spend ("Infrastructure and dependencies").

## Fit with existing features

**What exists, and what changes**

| Thing | Change, and what its existing users see |
|---|---|
| `kit/` (the UI standard, **The package**; not built at 3080fcd) | Gains `src/client/`, `src/screens/`, `metro.js`, `e2e.ts`, `app-check.ts`, `move-sdk.mjs` and `fixture/`, their `exports` rows, five native peers, one more Expo peer and four `dependencies` ("Infrastructure and dependencies"), where that design had no `dependencies`. The `ui` part does not change. |
| `kit/eslint.js` (the UI standard, **`uiRules`**) | **The screen block's imports**: `AppState` may be imported from `react-native`. No screen that passed lint fails it. |
| `kit/UI_STANDARD.md` | `## Shared screens` gains the rows of **Shared screens** here that the UI standard lacks, and `DataView`; `## Words` gains the banner word "Refreshing." and the label "Remove saved data"; `## Peer packages` gains the new peers. |
| UI5 (the UI standard) | "The kit's imports to its peers" becomes its peers and its `dependencies`. |
| `check-kit` and the `kit` job (the UI standard) | `check-kit` gains the lines of **CI**; the job does not change. |
| .github/workflows/ci.yml:8-30 | Gains the `e2e` job. `verify` and `plugin` are untouched. |
| main.go:44-86, config.yml, .basetobase/ci/local.yml | **The server's entries**. Today every route here is public, because no sign-in is registered (docs/BEST_PRACTICES.md:296-301). Afterwards `/hello`, `/v1/socket` and the sample orders need a signed-in caller. |
| domain/orders (domain/orders/service.go:31-43) | Unchanged: an in-memory store. Every signed-in caller sees the same sample orders, where today everyone does. That is against the ownership rule (CLAUDE.md:45-47) and is kept on purpose (delegated: no ownership change here); `NewService`'s comment gains one line saying a real app checks `Identity.Subject` on each record. |
| main_test.go:19-28, :61-72, :111-141 | G1 and G2. |
| `api/v1/openapi.yml`, `make api`, `make check-api` | Unchanged. The client types are made by a target of their own, so `verify` still needs no Node. |
| plugins/standard: corduroy.md (19 non-empty lines), kt-22.md (19), summit-six.md (17) | **The lens blocks**. `plugin.json` takes the next minor version at merge and `versionFloor` (plugins/standard/standard_test.go:35) rises to the version `main` then holds. |
| CLAUDE.md:17-29, REVIEW.md:28 | "The three golden flows" becomes "The four golden flows" in both, since REVIEW.md quotes the heading, and gains "New screen". |
| pkg/http/middleware.go:320-339 (`CORS`) | None: the browser sees one origin in production and in development, and a phone app is not bound by CORS. |
| `basetobase/` | None. It has its own TypeScript, tests and look, and stays outside this standard (owner, 2026-12-03). Its e2e harness (basetobase/e2e) drives a Worker, not this server, so nothing of it is reused. |
| recruiter | None: it has no client and registers no new entry. |

**What the UI standard asks of this design** (its **What exists, and what changes**, the app client row), by its numbers:

| Ask | Answer |
|---|---|
| (1) `UIProvider`; (3) layout files; (12) error boundaries | **`AppRoot`** |
| (2) the shared screens, with a test of Account with and without an email | **Shared screens**; K17 |
| (4) `uiRules` and a `checkInventory` test; (13) the `## Architecture rules` section in `client/CLAUDE.md` | **The app checklist**; the fixture app does both |
| (5) the kit in an app's Metro and jest transforms | **`withKit`** and **The app checklist** |
| (6) a limit on every request | **`send`** |
| (7) no toast outlives the session | **Ending a session**, step 2, and `useFailure` in **Hooks**; K6 |
| (8) which identifiers URL paths carry | "Security", Addresses |
| (9) names added to the screen block | **The screen block's imports** |
| (10) the retry rule of the "Couldn't refresh." banner | **`DataView`** |
| (11) the browser run B1 and the first device run D1, over the `Gallery` and a long list | **The fixture app**; E4; H2 |
| (14) moving to a new SDK | **`move-sdk`** |
| (15) the server's entries and placeholder values | **The server's entries** |
| Its "Platform differences": the status bar, the app icon and the splash screen | **The app checklist**, item 2 |

**What the sessions design asks of this design**

| Ask | Answer |
|---|---|
| The sign-in screen at `/signin`, and its `error` and `return` values | **`AppRoot`**; **Shared screens** |
| No dot in a route's last segment | **The app checklist**, item 5 |
| Whether the export loads without `'unsafe-inline'` styles | It does not, so the policy stays as it is (probe: with style hashes alone Chrome refused `react-native-web`'s own stylesheet, which it makes at run time, and every screen lost its styles). The follow-up that design left open is closed. |
| The export's files and bytes, and what a page fetches at once | "Scaling" |
| Where the token is kept under Expo Go, with a source | "Security", The token on the phone |
| A code read only from the address the app's own sheet call resolved with | **Sign-in on the phone**, step 4 |
| One phone build for D1 | thetraveler's, published by **`phone-update.yml`**; H1 |

**The draft's open challenge lines in this scope** (its record closed none of them):

| Line | Answered by |
|---|---|
| GOAL-2, FUN-14 the kit's commit against go.mod's, a copied kit | **`checkApp`**; K19 |
| GOAL-3 the git dependency's form was never run | **The kit as a dependency**, Sources |
| GOAL-7 goals whose tests missed the shared screens and the docs | Goals 1, 2, 5 and 8 |
| QLT-8 module boundary | `kit/go.mod` (the UI standard) covers the fixture; an app's `client/` gets its own (**The app checklist**, item 1) |
| QLT-10, BLD-10 reserved paths in two languages | **`withKit`**; G3 |
| BLD-2, INF-2 `web.dir` never applied, and unlisted keys | No such key: **The server's entries** passes a fixed directory |
| BLD-7 incomplete surface | **Package surface** |
| BLD-9 the pnpm and type-generation steps | **Client types**; **CI** |
| SCL-8, UX-7 the saved copy: unbounded memory, a silently frozen copy, a row that opens to nothing | **The saved copy**; **`DataView`** |
| INF-1, INF-3, INF-4, INF-5, INF-6 CI's needs, pins, minutes, limits | "Infrastructure and dependencies"; there is no macOS runner now |
| INF-7 how the export ships | **The app checklist**, item 9 |
| SEC-6 a sealing key in a committed file | **The server's entries**: none is committed |
| SEC-7, SEC-9, SEC-11 backups and caches, `return`, `EXPO_PUBLIC_` and IndexedDB | "Security"; **The lens blocks** |
| FUN-12 exact state text and focus untested | K15-K18, E4 |
| UX-2 "Offline." when only the server is down | **`DataView`**: "Offline." means the device has no network |
| UX-3, UX-8 sign-out silently deleting the offline copy; the sign-in screen's extra click and busy state | **Shared screens**; "Decisions" |

UX-5, UX-6 and QLT-7 are about the order screens and orders ownership, which are out of scope.

**Duplication, named.** The kit's reserved-path patterns repeat `app.ReservedPaths` in a JSON file that G3 holds equal. Nothing else here exists elsewhere in the repository: it holds no Expo code (`git ls-files` at 3080fcd).

## API contract

`api/v1/openapi.yml`: None, because the kit is a client of what exists: that file through generated types, and the sessions design's **Routes**. The contract apps build against is the package's surface.

**Package surface** (`kit/src/index.ts`, beside the UI standard's exports)

```ts
export function createClient<Paths extends {}>(options: { serverUrl: string }): AppClient<Paths>;
export interface AppClient<Paths extends {}> { api: Client<Paths>; auth: Auth; queries: QueryClient } // Client: openapi-fetch
export type SignInError = 'expired' | 'denied' | 'unavailable' | 'restart' | 'invalid_request';
export type AuthState =
  | { status: 'loading' }                                          // web only: the first check is running
  | { status: 'unreachable' }                                      // web only: the first check got no usable answer
  | { status: 'signedOut'; saved: boolean; reason?: SignInError }  // saved: this phone holds the last person's data
  | { status: 'signedIn'; subject: string; email: string };
export interface Auth {
  getState(): AuthState;
  subscribe(listener: () => void): () => void;
  refresh(): Promise<void>;
  signIn(returnPath?: string): Promise<void>;   // returnPath: web only
  signOut(): Promise<void>;
  signOutEverywhere(): Promise<void>;
}

export type Problem = { title: string; status: number; code: string; detail?: string; type?: string; instance?: string };
export class ApiError extends Error { kind: 'answer' | 'timeout' | 'network' | 'ended'; status?: number; problem?: Problem; retryAfter?: number }
export function unwrap<T>(answer: { data?: T; error?: unknown; response: Response }): T;

export function AppRoot(props: { client: AppClient<any>; links: { href: string; label: string }[] }): JSX.Element;
export function ScreenError(props: ErrorBoundaryProps): JSX.Element;   // ErrorBoundaryProps: expo-router
export function RootError(props: ErrorBoundaryProps): JSX.Element;
export function DataView<T>(props: { query: UseQueryResult<T, Error>; loading: string; error: string; missing?: string;
  empty?: { when: (data: T) => boolean; message: string; action?: Action }; children: (data: T) => ReactNode }): JSX.Element;
export function SignInRoute(): JSX.Element;
export function AccountScreen(): JSX.Element;
export function WebOnlyScreen(props: { title: string; back: { href: string } }): JSX.Element;
export function NotFoundScreen(): JSX.Element;

export function useAuth(): AuthState & Pick<Auth, 'signIn' | 'signOut' | 'signOutEverywhere'>;
export function useConnection(): { online: boolean; waking: boolean };
export function useFailure(): (error: unknown, message: string, action?: Action) => () => void;
export { useQuery, useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query';
export const RETURN_ADDRESS: string;

// @simplegoapp/kit/metro      withKit(config, { reservedPaths: string[]; target?: string })   CommonJS
// @simplegoapp/kit/e2e        e2eConfig(options), test, signIn(page, user)
// @simplegoapp/kit/app-check  checkApp(root: string): string[]
```

**`createClient`** (in `kit/src/client/`)
- Is: the one constructor an app calls, once, at module scope in `client/src/client.ts`.
- Inputs: `Paths`, the generated `paths` type (**Client types**). `serverUrl`: the server's origin, such as `https://thetraveler.example`; the phone uses it and the web ignores it, since its calls are same-origin.
- Does:
  1. Makes `api`, an `openapi-fetch` client whose `baseUrl` is `/v1` on the web and `<serverUrl>/v1` on the phone, and whose `fetch` is **`send`** (K1).
  2. Makes `auth` (**Sign-in on the web**, **Sign-in on the phone**) and `queries` with **Query defaults** (K3).
- Fails: on the phone, a `serverUrl` that is not an origin (scheme, host, optional port and nothing after), or that is not `https://` outside a development bundle, throws `createClient: serverUrl must be an https origin` (K1).
- Bounds: one client per app. It makes no request by itself.
- Applies: every app.
- Tests: K1, K3.
- Sources: main.go:49 (the API's base is `/v1`). Web output is one `index.html` with no server rendering, so module scope never runs in Node (the sessions design, **`app.WebApp`**, Sources).

**Timings and limits** (constants in `kit/src/client/limits.ts`)

| Constant | Value | Working | Used by | Tests |
|---|---|---|---|---|
| Request limit | 75 s | A sleeping free host takes about 60 s to wake (as a search summary of https://render.com/docs/free read 2026-12-25, not verified; H1 records the real time), the server's own budget for a request is 10 s (app/app.go:28), and 5 s are margin. | **`send`** | K2 |
| Waking after | 5 s | Chosen: past what an awake server takes for the app's own reads, and early enough that a person has not left. | **`send`**, `useConnection` | K5 |
| Query retries | 2, after 1 s and 2 s, or after `Retry-After` when the answer carries one of 1 to 30 s | Chosen: the server-limits design's refusals ask for 1 s. Any other `Retry-After` value counts as none. | **Query defaults** | K3 |
| Fresh for | 60 s | Chosen: going back to a screen within a minute shows it with no request. | **Query defaults** | K3 |
| Save every | 1 s at most | The persister's own default (`throttleTime = 1000`, `src/index.ts` in https://registry.npmjs.org/@tanstack/query-async-storage-persister/-/query-async-storage-persister-5.108.10.tgz). | **The saved copy** | K11 |
| Saved copy cap | 5,000,000 characters | 25 of thetraveler's typical itinerary answers at 200,000 bytes, or 5 of its largest at 850,000 (its trips design, "Scaling", Sizes, thetraveler docs/superpowers/specs/2026-12-25-trips-design.md:427-428 on that design's branch, in review). | **The saved copy** | K14 |

Inputs, Fails, Bounds and Sources: None, because they are constants; each row's working has its source. Applies: every app; no app can change one.

**`send`** (in `kit/src/client/`, internal)
- Is: the one function every request of the kit leaves through: the API client's and sign-in's own.
- Inputs: a request, and the caller's `AbortSignal` when there is one.
- Does:
  1. Adds the credential. Web: `credentials: 'same-origin'`, and no header. Phone: `Authorization: Bearer <token>`, except on `/health` and `/auth/app/token` (K1).
  2. Runs `fetch` under one `AbortController`, which the request limit, the caller's signal and the end of the session each abort (K2, K6).
  3. Counts itself as waiting once it has had no answer for "waking after", until it ends (K5).
  4. Reads the whole body before it resolves, so the limit covers the body too (K2).
  5. A `401` to a request that carried the current session ends that session with `expired` (**Ending a session**). A `401` to an older token changes nothing (K6).
- Fails: it rejects with an `ApiError` and never retries (K2, K6):
  - `timeout`: the request limit passed;
  - `ended`: the session ended first, or the phone has no token, in which case nothing is sent;
  - `network`: `fetch` failed; or a `200` whose `Content-Type` is not JSON, which is a page from the host and not an answer of this API.
- Bounds: one `fetch` a call, and the request limit.
- Applies: every request. The browser's own navigations, to **`GET /auth/web/start`** and for the app's files, are not requests of the kit.
- Tests: K1, K2, K5, K6.
- Sources: `openapi-fetch` 0.17.0 calls the `fetch` it is given with a `Request` (`src/index.js` in https://registry.npmjs.org/openapi-fetch/-/openapi-fetch-0.17.0.tgz). On the phone Expo's `fetch` takes a `Request` and an `init` whose `signal` wins (`src/winter/fetch/fetch.ts` in https://registry.npmjs.org/expo/-/expo-58.1.5.tgz). probe: under `jest-expo/ios` a typed `GET` and `POST` with a bearer header, a typed problem and an aborted hang all behaved as written. The web preset has no `Request` or `Response`, so the kit's jest setup gives it Node's.

**`ApiError` and `unwrap`** (in `kit/src/client/`)
- Is: the one error type screens and queries see, and the function that turns an `openapi-fetch` answer into data or that error.
- Inputs: what `api.GET(…)` and its siblings resolve with.
- Does: returns `data` for a `2xx`, `undefined` for an empty one (K3).
- Fails: any other status throws an `ApiError` of kind `answer` with `status`, `problem` when the body is one (an object with a string `code`), and `retryAfter` in seconds. Its `message` is `<status> <code>` and never the server's `detail` (K3).
- Bounds: None, because it holds one answer.
- Applies: every query and mutation function: `queryFn: async ({ signal }) => unwrap(await api.GET('/trips', { signal }))`.
- Tests: K3.
- Sources: api/v1/openapi.yml:61-70 (`Problem`); pkg/http/apierror/apierror.go:19-42 (the codes).

**Query defaults** (in `kit/src/client/`)
- Is: the options of the app's one `QueryClient`.
- Inputs: None, because they are fixed.
- Does (K3):
  - Queries retry as "Query retries" says, for kind `network` and for an `answer` of `429`, `502`, `503` or `504`; nothing else is retried, a `timeout` included. Mutations are never retried.
  - `staleTime` is "Fresh for". `gcTime` is the library's own 5 minutes on the web, and `Infinity` on the phone, where dropping a query would drop its saved copy.
  - The phone follows `expo-network` for whether it is online and `AppState` for focus, as TanStack's React Native guide shows, so opening the app refreshes what is on screen.
- Fails: None, because it is configuration.
- Bounds: on the phone, memory holds every query until a sign-out or an exit; what is restored is under the saved copy's cap.
- Applies: every query. An app may set `refetchInterval` or `staleTime` on one query and says why in its design.
- Tests: K3, K12.
- Sources: https://raw.githubusercontent.com/TanStack/query/main/docs/framework/react/react-native.md:23-88; https://raw.githubusercontent.com/TanStack/query/main/docs/framework/react/plugins/persistQueryClient.md:16-24 (`gcTime` must be at least the saved copy's age, and a finite one stops at about 24 days).

**Sign-in on the web** (in `kit/src/client/auth.web.ts`)
- Is: sign-in through the sessions design's cookie. Script never holds a credential.
- Inputs: the browser's address, and that design's routes.
- Does:
  1. `refresh`: `GET /auth/session`. `200` is `signedIn` with its `subject` and `email`; `401` is `signedOut`. It runs when the app starts, each time the tab becomes visible, and on a `pageshow` that restored the page. Calls made while one runs share it (K4).
  2. A `200` with another `subject` than the one signed in reloads the page, so nothing of the first person stays in memory (K7).
  3. `signIn(p)`: in the same turn as the press, `window.location.assign('/auth/web/start?return=' + encodeURIComponent(p))`. `p` defaults to the current path and query; on `/signin` it is the address's own `return`, or `/` (K4).
  4. `signOut` and `signOutEverywhere`: `POST` to the route. A `204`, or a `401` because the session had already ended, ends the session with `signout` (K7).
- Fails:
  - `refresh` with any other outcome: from `loading`, `unreachable`; from another state, no change (K4).
  - A sign-out with any other outcome rejects with the `ApiError`, and nothing changes (K7).
  - A failed sign-in arrives as `/signin?error=<reason>`: the reason is read from the address when it is a `SignInError`, and is `unavailable` for any other value (K4).
- Bounds: the server requires a real click to start a sign-in (pkg/auth/websignin.go:101-107), so nothing is awaited before the navigation.
- Applies: the web.
- Tests: K4, K7, E1, E2, E5.
- Sources: the sessions design, **`GET /auth/web/start`**, **`GET /auth/session`**, **`POST /auth/signout`**. probe: `location.assign` in a `Pressable`'s handler, from a click and from Enter, sent `Sec-Fetch-User: ?1` and the three other headers the server checks. Firefox and Safari were not run; the same press in each verifies them.

**Sign-in on the phone** (in `kit/src/client/auth.native.ts`)
- Is: sign-in through the system sheet, ending in the sessions design's app session token.
- Inputs: `serverUrl`; `RETURN_ADDRESS`; one keychain item, `sga.session`, JSON `{token?, subject, email}`, stored with `WHEN_UNLOCKED_THIS_DEVICE_ONLY`.
- Does:
  1. At start it reads the item synchronously. With a token it is `signedIn` at once, with no request; with a `subject` and no token, `signedOut` with `saved: true`; with no item, `signedOut` with `saved: false`. `refresh` then runs in the background, and again whenever the app comes to the front (K8).
  2. `signIn` first sends `GET /health`, so a sleeping server wakes behind the kit's own screen and not inside an empty sheet (K9).
  3. It makes a 32-byte verifier and its S256 challenge with `expo-crypto`, and opens `openAuthSessionAsync(serverUrl + '/auth/app/start?challenge=<challenge>', RETURN_ADDRESS)` (K9).
  4. It reads `code` or `error` only from the address that call resolved with, and only when that address starts with `RETURN_ADDRESS` (K9).
  5. It sends the code and the verifier to `POST /auth/app/token` (K9).
  6. On `200`, when the stored `subject` differs or there is none, it clears the saved copy first. Then it stores the item, marks every query stale and sets `signedIn` (K10).
  7. `signOut` and `signOutEverywhere` with a token: as on the web, step 4 (K10). Signed out with `saved: true`, `signOut` sends nothing and does the same clearing.
  8. `refresh` with a token: `200` stores a changed `email`; a `401` ends the session as **`send`**, step 5, says; anything else changes nothing (K8). With no token it does nothing.
- Fails:
  - The sheet closed by the person: `signedOut` with no reason (K9).
  - `error=<reason>`: that reason when it is a `SignInError`, else `unavailable`; a `400` from the token route: `expired`; any other failure of steps 2 to 6: `unavailable` (K9).
  - A keychain read that throws counts as no item for that run: nothing is restored and nothing is cleared, until the next sign-in clears as step 6 says (K8).
- Bounds: one sign-in at a time; a second call while one runs shares it. The token's `expiresAt` is not used: the server's `401` says when it is over.
- Applies: the iPhone, where the server registers `app.AppSignIn` (the sessions design, **The check deploy**, Does 4, says when a deploy in use may).
- Tests: K8, K9, K10, E7, H1.
- Sources: the sessions design, **`GET /auth/app/start`**, **`POST /auth/app/token`**, **The phone's return address**. `getItem` is synchronous (`build/SecureStore.d.ts`:170 in https://registry.npmjs.org/expo-secure-store/-/expo-secure-store-58.0.4.tgz).

**`RETURN_ADDRESS`** (in `kit/src/client/`)
- Is: `exp://app.invalid/auth`, the value every app's `auth_app_redirect_uri` holds.
- Inputs: None, because it is a constant.
- Does: names an address the sheet can hand back to Expo Go. It is matched by scheme and never loaded, so one value serves every app (K9).
- Fails: a server configured with another value: `signIn` ends `unavailable` when the address does not start with it (K9), and **`checkApp`** fails first (K19).
- Bounds: 22 characters, under that key's 200 bytes; no query, no fragment.
- Applies: while apps run in Expo Go. An app with its own scheme or a universal link needs a kit change.
- Tests: K9, K19, G2, H1.
- Sources: the sessions design, **The phone's return address**, which names what is not verified and D0, the check that settles it. `exp` is a scheme Expo Go registers (`expo-go-src` Exponent/Supporting/Info.plist:55).

**The saved copy** (in `kit/src/client/saved.native.ts`)
- Is: the phone's copy of the query cache, one string in AsyncStorage under `sga.cache`, marked with the subject it belongs to. The web has none (owner).
- Inputs: the app's `QueryClient`, and the `subject` in the keychain item.
- Does:
  1. At start, with a `subject`: reads the string and loads it into the cache when its mark is that subject; a copy with another mark is removed (K11, K13). It never expires by age.
  2. From then on it saves when the cache changes, at most once per "Save every" (K11).
  3. It saves every query that holds data, as a successful one, whether or not its last refresh failed. The library's own rule keeps only queries whose last fetch succeeded, so one failed refresh would drop a trip from the copy (K12).
  4. Clearing: it stops saving, waits for a write in progress, removes the string and empties the cache, in that order, and a save already scheduled then writes nothing. Without that a scheduled save puts the data back (K13).
- Fails:
  - A string that does not parse is removed, and the app starts with none (K14).
  - A write that fails is dropped, and the next change tries again; the cache in memory goes on (K14).
  - Over the cap: whole queries are left out, the longest-unrefreshed first, until it fits (K14).
- Bounds: the cap, one string. A 5,008,308-character copy took 13 ms to serialise in the probe, on a server's processor; a phone's time is not measured.
- Applies: the phone. A change to the shape a query saves changes that query's key, so an old copy is never read as the new shape; an update of the app clears nothing.
- Tests: K11-K14, H1.
- Sources: `query` hydration.ts:219-221 (only `success` is kept) and query.ts:1015 (a failed refetch with data sets `error`). probe: with the library's defaults a failed refresh took the saved queries from 1 to 0; two writes landed after a removal; and a 90-day-old copy was restored with its age limit off.

**Ending a session** (in `kit/src/client/`, internal)
- Is: what happens when a session is over, in this order, whatever ended it.
- Inputs: `signout` or `expired`.
- Does:
  1. Aborts every request the session still has in flight; each rejects with `ended` (K6).
  2. `AppRoot` calls the toast's `dismiss()` (K6).
  3. `signout`: goes to `/`, so the next person does not land on this one's address (E5). Phone: deletes the keychain item and clears **The saved copy** (K10).
  4. `expired`: the phone keeps the saved copy and stores the item again without its `token` (owner: saved data survives a `401`) (K8).
  5. Web, either way: empties the cache (K7).
  6. Sets `signedOut`; `saved` is true only in step 4's case (K7, K8, K10).
- Fails: a keychain delete or write that fails is ignored, and the other steps still run (K8, K10). The old item then still holds its token, so the next start draws `signedIn` until `refresh` gets the `401` the server gives an ended session.
- Bounds: None, because each step runs once.
- Applies: a sign-out, and a `401` to the current session.
- Tests: K6, K7, K8, K10, E5.
- Sources: the UI standard, **Toast**, Applies (the two duties at a session's end).

**Hooks** (in `kit/src/client/`)

| Element | Is | Inputs | Does | Fails | Bounds | Applies | Tests | Sources |
|---|---|---|---|---|---|---|---|---|
| `useAuth()` | The current `AuthState` with the three actions. | None, because it reads the client from `AppRoot`. | Re-renders on each change of state. | Outside `AppRoot` it throws `useAuth must be used inside AppRoot`, as the other two do with their names. | None, because it holds nothing. | Screens that branch on sign-in. | K15 | None, because it is new. |
| `useConnection()` | `online`: the device has a network. `waking`: at least one request has waited past "waking after". | None, as above. | Follows the query library's online state and **`send`**'s count. | As `useAuth`. | None, as above. | `DataView`, the shared screens, and a screen whose action needs a network. | K5, K16 | None, because it is new. |
| `useFailure()` | `fail(error, message, action?)`, which shows a `failed` toast and returns the function that removes it. | `message`: the app's sentence, under the UI standard's **Words**. | Calls `useToast().show`. | An `ApiError` of kind `ended` shows nothing, so no request of an ended session leaves a message. | One toast. | Every failed action with no place of its own on the screen. | K6 | The UI standard, **Toast**. |

**`AppRoot`** (in `kit/src/screens/`)
- Is: the content of every app's root layout: the UI standard's `UIProvider`, the query and sign-in providers, the `Header`, the sign-in gate and the router's `Stack` with `headerShown: false`.
- Inputs: `client`; `links`, the header's, `/account` among them. The app's name is `name` in `app.json`, read through `expo-constants`.
- Does: draws the `Header`, with `links` only where the table says, and under it the first row that applies (K15):

  | State | Web | iPhone |
  |---|---|---|
  | The saved copy is being read | — | `LoadingState` "Opening…", no links |
  | `loading` | `LoadingState` "Checking sign-in…", no links; once `waking`, its label is the waking line | — |
  | `unreachable` | `ErrorState` "Couldn't reach the server." with "Try again", which runs `refresh`; no links | — |
  | `signedOut`, `saved` true and the saved copy not empty | — | the route, with links |
  | `signedOut` otherwise | the sign-in screen, in place, at whatever address the person opened; no links | the same |
  | `signedIn` | the route, with links | the route, with links |

  The waking line, wherever this design names it: "Still waiting. The server may be waking up, which can take a minute."
- Fails:
  - An error thrown in a screen is drawn by `ScreenError`, below the `Header`; going back leaves it behind. One thrown in the root layout is drawn by `RootError`, with a `UIProvider` of its own. Both draw the "Something went wrong" screen of the UI standard's **Shared screens** and never the error's text (K18, E4).
  - `/signin` while signed in goes to `/`. The address's `return` is never followed by the client: it goes back to the server, which checks it (pkg/auth/webcallback.go:314-334) (E2).
- Bounds: one per app. Nothing below the gate is mounted while it is closed, so no screen fetches before sign-in.
- Applies: `client/src/app/_layout.tsx`, whose whole text is `AppRoot`, `export { RootError as ErrorBoundary }` and `export const unstable_settings = { screenErrorBoundary: ScreenError }`.
- Tests: K15, K18, E1, E2, E4, E5.
- Sources: `build/useScreens.js`:186 and :203-215 in https://registry.npmjs.org/expo-router/-/expo-router-58.1.2.tgz (the two boundaries). probe, in a production web export: drawing the sign-in screen in the root layout in place of the `Stack` kept the address and ran its focus effect; the `Stack` mounted after sign-in opened the deep link's own screen; a thrown error drew the screen boundary under the header; an unknown address drew the app's not-found route.

**`DataView`** (in `kit/src/screens/`)
- Is: the one way a screen draws data it fetched: every state but the data itself.
- Inputs: `query`, one query's result; `loading`, such as "Loading trips…"; `error`, such as "Couldn't load your trips."; `missing`, for a `404`, default "This doesn't exist any more."; `empty`.
- Does: draws the first row that applies (K16). "Try again" refetches the query. `<time>` is when that query's data was loaded, by `Intl.DateTimeFormat` with `timeStyle: 'short'`, and `dateStyle: 'medium'` before it when the day is not today.

  | When | Draws |
  |---|---|
  | The last answer was a `404` | `ErrorState` `missing`, "Try again" |
  | No data, signed out (iPhone) | `EmptyState` "Sign in to see this." with "Sign in"; with no network, "This isn't saved on this phone." and no action |
  | No data, fetching | `LoadingState` `loading`; once `waking`, the waking line |
  | No data, no network | `ErrorState` "You're offline, and this hasn't been loaded yet.", "Try again" |
  | No data, any other failure | `ErrorState` `error`, "Try again" |
  | Data, signed out (iPhone) | `Banner` "Signed out." "Showing what was saved at <time>.", with "Sign in" when there is a network; then the data |
  | Data, no network | `Banner` "Offline." "Showing what was loaded at <time>."; then the data |
  | Data, the last refresh failed | `Banner` "Couldn't refresh." "Showing what was loaded at <time>.", "Try again"; while the retry runs, "Trying again…" and no action; then the data |
  | Data, refreshing and `waking` | `Banner` "Refreshing." "Showing what was loaded at <time>. The server may be waking up."; then the data |
  | Data | the data |

  "The data" is `EmptyState` with `empty`'s message and action when `empty.when(data)` is true, else `children(data)`.
- Fails: None of its own, because it draws what the query reports. An error thrown by `children` is `ScreenError`'s.
- Bounds: one query. A screen with two draws two, or gives the main one to `DataView` and says in its design how the other's states show.
- Applies: every data screen, on both platforms.
- Tests: K16, E3, E4.
- Sources: the UI standard, **Layout** (its rules for data screens and for a banner's retry) and **Words**.

**Shared screens** (in `kit/src/screens/`; their look is the UI standard's **Shared screens**)

| Element | Is | Inputs | Does | Fails | Bounds | Applies | Tests |
|---|---|---|---|---|---|---|---|
| Sign in (drawn by `AppRoot`; `SignInRoute` is the route file's export) | "Continue with Google", with a `Banner` "Couldn't sign in." when the last attempt failed. | The state's `reason`. | The press calls `signIn`. Busy, "Signing in…", until the page unloads (web; a `pageshow` that restored the page ends it) or `signIn` settles (iPhone). Once busy for "waking after", the waking line shows under the button. The banner leaves when an attempt starts. With no network the button is disabled with "Signing in needs a connection." | The banner's message by reason: `expired` "That sign-in expired. Try again."; `denied` "Google didn't finish the sign-in. Try again."; `unavailable` "Sign-in isn't available right now. Try again in a minute."; `restart` "The sign-in didn't start. Try again."; `invalid_request` "Something went wrong. Try again." | One action. | `/signin`, and any address while signed out. | K17, E1, E2 |
| `AccountScreen` | Who is signed in, and the ways out. | `useAuth()`. | Signed in: the line and two buttons the UI standard gives. "Sign out" on the iPhone first asks "Sign out?", "What this app saved on this phone will be removed."; on the web it acts at once, since nothing is lost. "Sign out everywhere" always asks "Sign out everywhere?", "Every browser and phone signed in to this account will be signed out." Busy: "Signing out…". Signed out with a saved copy (iPhone): the line "Signed out", then "Sign in" and "Remove saved data", which asks "Remove saved data?", "You'll need a connection to see it again." | A failed sign-out: "Couldn't sign out. Try again.", in the open dialog's error line, or as a `failed` toast when there is no dialog. With no network the two sign-out buttons are disabled with "Signing out needs a connection." | Two actions. | `/account`. | K17, E1 |
| `WebOnlyScreen` | What the iPhone shows for a web-only route. | `title`; `back`. | "This screen is on the web. Open the app in a browser to use it." | None, because it draws text. | No action but `back`. | **Web-only screens**. | K17, E6 |
| `NotFoundScreen` | What an unknown address shows. | None, because it is fixed. | Title "Not found", "There's nothing at this address.", `back` to `/`. | None, because it draws text. | One screen. | `+not-found.tsx` in every app. | K17, E3 |

Sources: None for a row, because each is new; the reasons are the sessions design's, **The web callback with web sessions on** and **`GET /auth/app/callback`**. Keyboard order, focus after a dialog and a navigation, touch targets and the 320 px layout are the components' own (the UI standard, **Accessibility** and **Layout**), and E4 checks them on these screens.

**Web-only screens** (a rule, in **The app checklist**)
- Is: how a screen exists on the web alone. The route file has no platform ending and only re-exports a module outside `src/app/`: `src/app/planner.tsx` is `export { default } from '../web/Planner'`, beside `src/web/Planner.web.tsx`, the screen, and `src/web/Planner.tsx`, a `WebOnlyScreen`.
- Inputs: None, because it is a file rule.
- Does: Metro resolves the module for each platform, so the iPhone's bundle holds the plain one alone and the address still opens there (E6).
- Fails: a web-only module in the iPhone's bundle fails E6, in the fixture and in an app that copies the check.
- Bounds: None, because it is a rule.
- Applies: every web-only screen; thetraveler's planner is the first.
- Tests: E6.
- Sources: probe: with the draft's form, `src/app/planner.web.tsx` beside `src/app/planner.tsx`, both files were in both bundles; with this form each bundle held its own.

**Client types** (`kit/src/client` reads none; the file is the app's)
- Is: `client/src/api/schema.d.ts`, made from `api/v1/openapi.yml` and committed.
- Inputs: the spec.
- Does: `pnpm --dir client run types` runs `openapi-typescript ../api/v1/openapi.yml -o src/api/schema.d.ts`; `types:check` runs the same with `--check` (K20).
- Fails: `types:check` exits non-zero when the file is out of date, and so does the app's client job (K20).
- Bounds: one file.
- Applies: every app, and the fixture, whose spec is this repository's.
- Tests: K20.
- Sources: probe: `openapi-typescript` 7.13.0 made the types of this repository's spec, they compile under TypeScript 6.0.3, and `--check` passed, then failed after one added line. Its peer is `typescript ^5.x`, which the strict-peers setting refuses, so the workspace file says `overrides: { 'openapi-typescript>typescript:peer': '>=5' }` (probe: the install failed without it and passed with it).

**The kit as a dependency** (in an app's `client/package.json`)
- Is: `"@simplegoapp/kit": "github:aghchan/simplegoapp#<commit>&path:/kit"`, with the 40-character commit whose first 12 characters end the framework's pseudo-version in the app's go.mod.
- Inputs: the commit.
- Does: pnpm installs that directory of that commit and records the archive's hash in the lockfile; the app's Metro compiles the source (K19).
- Fails: a commit with no `kit/` fails the install. Different commits in the two files: **`checkApp`**.
- Bounds: one archive per commit.
- Applies: every app, until a release tag exists; then the same tag stands in both files.
- Tests: K19.
- Sources: probe: this form with `path:/basetobase` at 3080fcd installed that directory, and the lockfile held the commit's archive address and a `sha512`. The UI standard's `probe5` bundled a git dependency of TypeScript source with Metro 0.88.2.

**`withKit`** (`kit/metro.js`)
- Is: `withKit(config, { reservedPaths, target })`, which gives an app's Metro configuration a development proxy, so the browser sees one origin as in production.
- Inputs: `getDefaultConfig(__dirname)`; `reservedPaths`, the patterns in `client/reserved-paths.json`; `target`, default `http://127.0.0.1:8080`.
- Does: a request whose path matches a pattern goes to `target` with its method, headers and body, and the answer comes back as it is, `Set-Cookie` and redirects included. Any other request is Metro's (K21).
- Fails: no server at `target`: `502` with a problem body, which the kit shows as `unreachable` or a failed query (K21).
- Bounds: development only; no websocket.
- Applies: `expo start`, for the web and for a phone.
- Tests: K21, G3.
- Sources: `packages/@expo/cli/src/start/server/metro/instantiateMetro.ts`:445-458 in the `sdk-58` branch of github.com/expo/expo (Expo's server calls the configuration's `enhanceMiddleware`). Metro marks that option deprecated and names experimental ones in its place (https://raw.githubusercontent.com/facebook/metro/main/docs/Configuration.md, `enhanceMiddleware`, read 2026-12-26). probe: a proxy of 15 lines on `node:http` in that option passed a `GET`, a `POST` with a body, a cookie, a `303` and the header `Sec-Fetch-Site`, and answered `502` with the server down.

`reserved-paths.json` is `app.ReservedPaths` of the app's routes. A Go test in the app compares the two and prints the right content when they differ (G3).

**Developing** (a section of docs/BEST_PRACTICES.md §10)
- Is: how the app runs against a local server.
- Inputs: `local.yml`, with the server on `:8080`.
- Does:
  1. Web: `auth.resource` is `http://localhost:8081`; `pnpm --dir client start`, then `http://localhost:8081` in Chrome or Firefox. Sign-in uses WorkOS staging, with that origin's callback among its redirects, or the fake: `go run github.com/aghchan/simplegoapp/pkg/auth/authtest/fakeworkos` with `auth.workos_base_url: http://localhost:9100` (K21, E1).
  2. Phone, on the same network: `EXPO_PUBLIC_API_URL=http://<this computer's address>:8081 pnpm --dir client start`, the QR code opened in Expo Go, and the fake with both keys on that address. Google sign-in on the phone needs an https server, so it is tried against a deploy, by setting the variable to its origin (H3).
- Fails: Expo Go on an iPhone refuses a development project unless it and the Expo command line are signed in to the same Expo account (H3).
- Bounds: None, because it is a guide.
- Applies: development.
- Tests: K21 for the proxy, E1 for the fake, H3 for the phone.
- Sources: the sessions design, **The session cookie**, Sources (a `Secure` cookie on `http://localhost` in Chrome and Firefox; Safari not verified); `expo-docs` troubleshooting/expo-go-sign-in-required.mdx, "Why this happens"; `expo-go-src` Exponent/Supporting/Info.plist:108-111 (Expo Go allows http). The phone path was not run on a device; H3 verifies it.

**The fixture app** (`kit/fixture/`, a package of the root workspace)
- Is: the smallest app that follows **The app checklist**: `AppRoot`; `/`, this repository's sample orders in a `DataView`; `/account`; `/signin`; `+not-found`; `/gallery`, the UI standard's `Gallery`; `/long-list`, the long-list screen its D1 describes; `/broken`, which gives a `DateField` a malformed value; and `/web-only`, a **Web-only screens** pair.
- Inputs: `EXPO_PUBLIC_API_URL` for a phone.
- Does: gives the browser run, the phone build and the checklist one thing to hold (E1-E7, H2). A phone build with that variable empty has no server, so its layout makes no client, skips the gate and links to `/gallery` and `/long-list` alone.
- Fails: None, because each failure is a test's.
- Bounds: no design of its own, no sample feature, never deployed.
- Applies: this repository's CI, and H2.
- Tests: E1-E7, K19, K20.
- Sources: the UI standard, "How we'll know it works", "Not proved by this PR".

**The server's entries** (main.go, config.yml, .basetobase/ci/local.yml)
- Is: this repository's own server with sign-in, sessions and the web app on.
- Inputs: the sessions design's §1 and, for the phone, §2.
- Does:
  1. main.go moves its routes to `func routes() []interface{}`, so G3 can read them, and adds `app.WebApp(func() fs.FS { return os.DirFS("kit/fixture/dist") })` and, in §4, `app.AppSignIn()`; `auth.NewService` to the services; `&auth.Session{}` and, in §4, `&auth.Handoff{}` to the models; and an `Auth` section to the config struct ("Infrastructure and dependencies", Config keys) (G1-G4, E1, E7).
  2. config.yml holds the placeholders of that table: they pass the format checks and fail at the first sign-in (owner, 2026-12-03). The two secrets are empty there and in CI's file. Each job that starts the server exports `AUTH_WEB_SECRET=$(openssl rand -base64 48)`, so no sealing key is committed (G1, G2).
- Fails:
  - No export built: outside production the API serves, and every web app path answers `503` `web app not built`; in production startup panics (the sessions design, **`app.WebApp`**, Fails) (G4).
  - A secret missing: startup panics naming the key (pkg/auth/config.go:121-128) (G2).
- Bounds: the directory is fixed. An app's is `client/dist`, relative to where the server starts, as config.yml is (app/config.go:11-17).
- Applies: this repository. An app's main.go does the same with its own directory.
- Tests: G1-G4, E1.
- Sources: main.go:44-86; main_test.go:52 (the config tests pass no routes, so they need no export).

**The browser harness** (`kit/e2e.ts`)
- Is: what an app's Playwright tests start from. `e2eConfig({ server, port })` returns a configuration that starts the fake WorkOS and the server and waits for `/health`; `test` is Playwright's with the page checks below; `signIn(page, { id, email })` sets the fake's user and signs in through the real screens.
- Inputs: `server`: the command that starts the app's built server; `port`, default 8080.
- Does: every `test` fails on a content security policy violation, an uncaught page error, or an app file answered `400` or above (E3).
- Fails: a server that does not answer `/health` within the start limit fails the run, with the server's output in the log (E3).
- Bounds: the start limit is 60 s, Playwright's own default for a web server (Sources); it covers the start alone, since the server is built beforehand. Chromium only, one worker, since the fake has one current user.
- Applies: the fixture's tests, and an app's own flows.
- Tests: E1-E5 use it; E3 shows each check can fail.
- Sources: the sessions design, **The fake WorkOS** (`POST /_fake/user`); `webServer.timeout` "Defaults to 60000", and `stdout` to `"ignore"`, so the configuration sets it to `"pipe"` (https://raw.githubusercontent.com/microsoft/playwright/main/docs/src/test-api/class-testconfig.md, read 2026-12-26).

**`phone-update.yml`** (in `.github/workflows/`, a reusable workflow)
- Is: a job that publishes an app's iPhone bundle as an EAS Update.
- Inputs: `client`, the app's directory; the secret `EXPO_TOKEN`, passed by name.
- Does (P1):
  1. With an empty `EXPO_TOKEN` it writes a notice, "EXPO_TOKEN is not set: nothing published", and succeeds. Nothing else runs.
  2. Checks out, installs with the frozen lockfile.
  3. `eas init --force --non-interactive` links the project `@<the token's account>/<slug>`, creating it the first time. It writes the id into the runner's copy of `app.json` alone, so no person copies one.
  4. `eas update --branch main --platform ios --non-interactive --message <the commit's hash>`, with `eas-cli` at the version in "Infrastructure and dependencies", Packages.
- Fails: a failing step fails the job; the update before it stays the one the phone opens. A re-run publishes again (P1).
- Bounds: `timeout-minutes: 15`, five times the 3 minutes "Actions minutes" estimates, so only a stuck run meets it; `permissions: contents: read`; one run at a time per app, the newest winning.
- Applies: an app calls it on a push to `main` that touches `client/`, by commit: `uses: aghchan/simplegoapp/.github/workflows/phone-update.yml@<the kit's commit>`. The fixture's caller also runs by hand.
- Tests: P1, H1.
- Sources: `eas` project/projectInitialization.js:142-250 (`init` with `--force` links or creates by account and slug), update/configure.js:255-262 (it installs `expo-updates` when an app lacks it, so the checklist lists that package); `expo-docs` accounts/programmatic-access.mdx:50; `gh-docs` content/actions/reference/workflows-and-actions/reusing-workflow-configurations.md:31 (a private repository may call a public one's workflow). Not run here, because no Expo token exists; the first run with one is P1's second half.

What the person does on the iPhone: opens Expo Go, signed in to the same Expo account, and taps the app under Projects. With no network they tap it under Recently opened. `expo-go-src` backs both and neither was seen on a device; H1 is that run:
- A tap opens the newest update of the project's first branch by its own permanent address and remembers it under Recently opened (Client/SwiftUI/Views/ProjectsSection.swift:302-312). The kit publishes one branch, `main`.
- Expo Go checks for the update and falls back to the copy it stored (Exponent/Kernel/AppLoader/EXAppLoaderExpoUpdates.m:575-598). It accepts only its own SDK's runtime, `exposdk:<SDK>.0.0` (:597, :643-648), which is what `"runtimeVersion": { "policy": "sdkVersion" }` publishes.
- It runs a compiled bundle only from Expo's own update host (:333-343), which is where EAS Update serves it.

**`move-sdk`** (`kit/move-sdk.mjs`, run by `.github/workflows/expo-sdk.yml`)
- Is: the daily check that keeps the kit, the fixture and each app on the SDK App Store Expo Go runs.
- Inputs: the package directory, and `--app` for an app's repository; a GitHub token that may write contents and pull requests.
- Does (P2):
  1. Reads `expoGoSdkVersion` from `https://api.expo.dev/v2/versions`, the field Expo's own command line reads as "Compatible with Expo Go on App Store and Play Store". When it is not above the package's `expo` major, it stops.
  2. When a pull request from `expo-sdk-<n>` is open, it stops.
  3. In this repository: sets `expo` to `~<n>.0.0`, runs `npx expo install --fix`, copies the new pins to the kit's peer ranges and to `kit/UI_STANDARD.md`'s peer table, and fetches `kit/expo-go.json` again for that SDK.
  4. With `--app`: when the kit on this repository's `main` is on that SDK, moves the three places that hold the framework's commit (**`checkApp`**) and runs the same install. When it is not yet, it opens one issue saying so, unless one is open, and stops.
  5. Runs the package's own checks, pushes the branch and opens the pull request, whose description gives each check's result, passed or failed, and, in this repository, the line `Design: docs/superpowers/specs/2026-12-25-app-client-design.md §3`.
- Fails: the address does not answer, or the field is missing: the run fails and the next day's tries again (K22). A failed check still opens the pull request, so the work that is left is seen (K22). A repository that forbids workflows to open one: it opens an issue with the branch's name (K22).
- Bounds: one request a day, one open pull request per SDK. It merges nothing.
- Applies: this repository, daily and by hand; an app through a caller workflow, as `phone-update.yml` is called.
- Tests: P2, K22.
- Sources: `eas` commandUtils/new/sdkVersion.js:15-39 and :58-60 (the address and the field; api.expo.dev is not reachable from this session, so the live answer was not read, and the first run reads it); `expo-docs` more/expo-cli.mdx:586-615 (`expo install --fix`); `expo-docs` workflow/upgrading-expo-sdk-walkthrough.mdx:13 (Expo Go runs only the latest SDK).

Until the pull requests are merged, Expo Go refuses the app with a message naming both SDKs (`expo-go-src` Exponent/Kernel/AppLoader/CachedResource/EXManifestResource.m:300-340), and the web app in the phone's browser works as always. The saved copy stays on the phone and shows again after the move.

**`checkApp`** (`kit/app-check.ts`)
- Is: `checkApp(root)`, which an app's one jest test calls on its repository's root and expects `[]` from.
- Inputs: the root's path.
- Does: returns one sentence per problem (K19):
  1. The kit's dependency, go.mod's `github.com/aghchan/simplegoapp` and each `uses: aghchan/simplegoapp/…@` in `.github/workflows/` do not name one commit, or one tag.
  2. `config.yml`'s `auth.app_redirect_uri` is set and is not `RETURN_ADDRESS`.
  3. A file under `client/src/` or a workflow names an `EXPO_PUBLIC_` variable other than `EXPO_PUBLIC_API_URL`.
  4. A route file under `client/src/app/` has a platform ending, or a dot in its name before the ending.
- Fails: a missing file is one of the sentences; it never throws.
- Bounds: reads text; it runs nothing.
- Applies: every app. The fixture's test skips item 1, since it is in this workspace.
- Tests: K19.
- Sources: None, because it is new.

**The app checklist** (docs/BEST_PRACTICES.md, new §10 "App clients (TypeScript)")
- Is: what an app's `client/` holds, and what each screen owes.
- Inputs: None, because it is text.
- Does: lists:
  1. `client/` is a pnpm project of its own: `package.json` with the kit, every kit peer, `expo-updates` and exact versions; `pnpm-workspace.yaml` with the settings this repository's root file has; the lockfile; `tsconfig.json` with the UI standard's two settings; `go.mod`, which keeps `client/` out of the app's Go module; `CLAUDE.md`, with the `## Architecture rules` section of `kit/CLAUDE.md`.
  2. `app.json`: `name`, `slug`, `platforms: ["ios", "web"]`, `userInterfaceStyle: "automatic"` (the status bar then follows the scheme, as the system draws it), `icon` and `web.favicon` (one square image; Expo Go draws its own splash screen), `web.output: "single"`, `runtimeVersion: { "policy": "sdkVersion" }`, and `["expo-router", { "sitemap": false }]`.
  3. `metro.config.js` with `withKit`, `reserved-paths.json` and its Go test; a jest configuration whose transform includes the kit; `eslint.config.js` spreading `uiRules`; `UI_ADDENDUM.md` with its `checkInventory` test; the `checkApp` test.
  4. `src/client.ts` (`createClient<paths>({ serverUrl: process.env.EXPO_PUBLIC_API_URL ?? '<the deployed origin>' })`), `src/api/schema.d.ts`, and in `src/app/` the layout, `signin.tsx`, `account.tsx` and `+not-found.tsx`.
  5. Routes: opaque ids only in an address; no dot in a segment; no platform ending; web-only screens as **Web-only screens** says.
  6. Every data screen is a `DataView`; every action says what it shows while it runs, when it fails and with no network; a failure goes through `useFailure` or the place it happened; a query whose saved shape changes gets a new key.
  7. No image or font is loaded from a package. pnpm keeps packages under `.pnpm`, the export copies that name into the asset's path, and `app.WebApp` serves no path with a dot-named segment.
  8. CI: one `client` job (types check, type-check, lint, jest, both exports, the app's own Playwright flows on the harness), the `phone-update.yml` caller and the `expo-sdk.yml` caller.
  9. The deploy image carries the server binary, `config.yml` and `client/dist`, made by `npx expo export --platform web`.
- Fails: items 3, 4 and 5 fail a test in the app; the others are the lenses' and a reviewer's.
- Bounds: one section. It points to the kit's files for each rule and repeats none.
- Applies: every app with a client.
- Tests: R1 for the section's presence; the fixture follows it.
- Sources: probe, for item 7: the export wrote `assets/__node_modules/.pnpm/expo-router@…/…png`, the router's own not-found page asked for one and got `404`; with the app's own not-found route and the sitemap off, no file was refused but `/favicon.ico`, which item 2 adds.

**The screen block's imports** (in `kit/eslint.js`, the UI standard's **`uiRules`**)
- Is: one name more, `AppState`, in the list of names the screen block lets a file import from `react-native`, which holds `FlatList`, `SectionList` and `Platform` today.
- Inputs: the files that block covers, unchanged.
- Does: `import { AppState } from 'react-native'` passes; any other name outside the list, a default import and a namespace import still fail (K23).
- Fails: as **`uiRules`** does: `eslint` exits non-zero, and so does the `lint` script (K23).
- Bounds: one name, the only one outside that list the kit's non-drawing modules need: **Query defaults** follows it for focus, and **Sign-in on the phone** for the return to the front.
- Applies: the kit, and every app that spreads `uiRules`, so an app's own screens may import it too. It draws nothing.
- Tests: K23.
- Sources: docs/superpowers/specs/2026-12-25-ui-standard-design.md:643 and :650 at 284182b (the block covers code that draws nothing, this design adds names to it, and the list as it stands).

**The golden flow** (CLAUDE.md, after "New connector tool")
- Is: `- **New screen:** a route in client/src/app/ over the kit's components and DataView → its queries through the kit's client → a jest test per state, and a Playwright flow when it writes. Never call fetch, style a screen or copy a kit file. See docs/BEST_PRACTICES.md §10.`
- Inputs, Does, Fails, Bounds and Sources: None, because it is one line of guide text. Applies: this repository and the apps that copy the line. Tests: R1.

**The lens blocks** (under plugins/standard/skills/system-design/lenses/)
- Is: a `## TypeScript` block at the end of three lenses.

  ```
  corduroy.md
  ## TypeScript
  - Apply to `kit/` and to an app's `client/`, never to `basetobase/`.
  - A request made outside the kit's `createClient` (`fetch`, another HTTP library) → `flaw`.
  - A kit module copied into an app, or a query library imported from anywhere but the kit → `flaw`.
  - `kit/` importing an app's code → `flaw`.
  - A route file with a platform ending, or web-only code outside a `.web` module → `flaw`.
  - A client type written by hand for something `api/v1/openapi.yml` states → `flaw`.

  kt-22.md
  ## TypeScript
  - Apply to `kit/` and to an app's `client/`, never to `basetobase/`.
  - API data or a credential in browser storage (`localStorage`, `sessionStorage`, IndexedDB, a cookie script sets) → `flaw`.
  - On the phone, a session token outside the kit's keychain item, or API data saved outside the kit's saved copy → `flaw`.
  - A secret in an `EXPO_PUBLIC_` variable, which ships in the bundle → `flaw`.
  - A name, an email or typed text in a route's path or query → `flaw`; an opaque id is not one.
  - A sign-in code read from a link that opened the app → `flaw`.

  summit-six.md
  ## TypeScript
  - Apply to `kit/` and to an app's `client/`, never to `basetobase/`.
  - A screen whose queries have no stated number, answer size and refetch interval → `unspecified`.
  - A list read without the API's cursor and a page size → `flaw`.
  - What a phone saves at 10x past the kit's saved copy cap → `flaw`.
  - Files one page fetches at once over 1,875,000 bytes, uncompressed, with no host shown to compress or buffer → `flaw`.
  ```

- Inputs: a design that touches a client.
- Does: holds it to this design's rules before code exists (R1).
- Fails: a design that breaks a line gets that line's challenge.
- Bounds: 7, 7 and 6 lines with the heading, so the lenses hold 26, 26 and 23, under the cap of 40 (plugins/standard/standard_test.go:30).
- Applies: every repository with the standard plugin. `_challenge.md`:13 applies such a block only when the design touches the language.
- Tests: R1.
- Sources: the sessions design, "Scaling", "What breaks first" (1,875,000 bytes).

**CI**

| Element | Is | Inputs | Does | Fails | Bounds | Applies | Tests | Sources |
|---|---|---|---|---|---|---|---|---|
| `check-kit` (Makefile, the UI standard) | Five lines more. | None, because the target takes no argument and reads no variable. | For the fixture: `types:check`, type-check, lint, jest; and `expo export` for the web and for the iPhone. | The first failing line ends it. | The `kit` job's 10 minutes. | The `kit` job; a developer. | K20, E6 | None, because it is new. |
| `e2e` job (ci.yml) | A browser run on `ubuntu-latest`. | A `postgres:16-alpine` service on 5432 with .basetobase/ci/local.yml's values; `AUTH_WEB_SECRET` made in the job. | Installs Node, pnpm, Go and Chromium; exports the fixture; builds the server; copies CI's `local.yml`; runs Playwright; keeps the screenshots as an artifact for 7 days (chosen: a pull request is reviewed within a week, and a re-run makes them again). | A failing test fails the job; no test is retried. | `timeout-minutes: 15`, 2.5 times the 6 minutes "Actions minutes" estimates for an app's `client` job, which does more; `permissions: contents: read`; `EXPO_NO_TELEMETRY=1`. | Every run of ci.yml. | E1-E7 | .basetobase/ci/local.yml:13-19; .github/workflows/ci.yml:2-7. |

## Data model and migrations

None: no table, column or index of this design's own. §2 registers the sessions design's `auth.Session` in this repository's `main.go`, and §4 its `auth.Handoff`; both are its tables, made as it says. On the phone, **The saved copy** and the keychain item are the only stored data.

## Scaling

- **Load the kit adds.** The design point is the sessions design's 10 people ("Scaling", Load). Each page load, each return to the tab and each return to the phone app sends one `GET /auth/session`, one primary-key read. At its estimate of 100 page loads a day, and as many returns again (an estimate), that is 200 a day and 2,000 at ten times. A phone sign-in adds one `GET /health`, which no session check meets. What an app's screens fetch is its own design's; "Fresh for" keeps going back and forth within a minute from fetching.
- **Hot path.** A signed-in request costs the server what it costs today plus that design's lookup; the client adds one `fetch`, one timer and one `JSON.parse`. A query fails after at most 3 tries, so a server that answers `503` gets at most three times the query load, spread over the retry delays; writes are sent once.
- **Requests at once from one address.** A first load is 3 files together, then the route's 2 small ones and one session check (probe), under the server-limits design's 8 in flight and burst of 100 (its defaults; docs/superpowers/specs/2026-12-25-server-limits-design.md, on its branch, in review). A `429` is retried after its `Retry-After`.
- **The web export.** The probe's export, a stand-in kit with every library this design names, no finished components and one drag screen, was 30 files and 2.29 MB, 7% of `app.WebApp`'s 32 MiB and 0.3% of its 10,000 files. A page first fetches 129,577 + 3,829 + 1,144,388 + 1,370 = 1,279,164 bytes at once, 68% of the 1,875,000 the sessions design gives ("What breaks first"), 10.2 s at 1 Mbit/s against its 15 s. That leaves 595,836 bytes for the finished kit and an app's shared code; E3 fails a page that passes the budget. Each route's own code comes after, in a second wave: a screen that uses `react-native-gesture-handler` and `react-native-reanimated` adds 987,868 bytes there, 7.9 s at that rate. thetraveler's client design weighs that for its board.
- **The phone.** The probe's iPhone bundle was 2.7 MB. Expo Go fetches it once per published update: 30 pushes a month (an assumption) are 81 MB a month a phone.
- **The saved copy.** Bounded by its cap. Every change to the cache writes the whole string, at most once a second, so an app that polls one trip every 5 s writes at that pace while the answer changes and also when only a fetch time does: at 200,000 bytes, 40,000 bytes a second. At the cap it is 5 MB each write, which is what gives first on a phone: 25 typical trips, one of them polled.
- **What breaks first.** On the web, the first-wave budget above. On the phone, the write above. On the server, the sessions design's 32 lookups, which this design loads as the first line says.

## Infrastructure and dependencies

**Packages**

| Package | Where | Version | From |
|---|---|---|---|
| `expo-secure-store`, `expo-web-browser`, `expo-crypto`, `expo-network` | kit peers, and dev dependencies at the pin | ~58.0.4, ~58.1.0, ~58.0.9, ~58.0.6 | `bundledNativeModules.json` in https://registry.npmjs.org/expo/-/expo-58.1.5.tgz |
| `@react-native-async-storage/async-storage` | the same | ~2.2.0 | the same |
| `expo-constants` | the UI standard's dev row becomes a peer | ~58.0.16 | the same |
| `@tanstack/react-query`, `@tanstack/react-query-persist-client`, `@tanstack/query-async-storage-persister` | kit `dependencies` | 5.108.10 | the registry's latest, read 2026-12-26 |
| `openapi-fetch` | kit `dependencies` | 0.17.0 | the same |
| `expo-updates` | the fixture and each app | ~58.0.25 | as the first row |
| `openapi-typescript`, `@playwright/test` | dev dependencies of the fixture and each app | 7.13.0, 1.66.1 | the registry's latest, read 2026-12-26 |
| `eas-cli` | run by `phone-update.yml` | 28.5.0 | the same |

The lockfile fixes every version. App Store Expo Go holds each native one for SDK 58: https://raw.githubusercontent.com/expo/expo/sdk-58/apps/expo-go/package.json lists all of them. With these rows added to the UI standard's workspace, its strict-peers install passed (probe).

**Services**

| Service | For | Limits and cost |
|---|---|---|
| Expo account, EAS Update | the phone app | $0: "Free plan accounts cannot incur overage charges" (`expo-docs` billing/plans.mdx, "Plans"). The free plan's 1,000 monthly users is a search summary of https://expo.dev/pricing read 2026-12-25, not verified; reading that page verifies it and the bandwidth it includes. Use here: one or a few phones, and the bytes in "Scaling". Turned off by deleting the token. |
| `api.expo.dev` | the daily SDK check | One request a day a repository; no published limit was found. |
| GitHub Actions | below | $0 budget (owner): a private repository's runs stop at the allowance and never bill. |
| npm registry, GitHub archives | installs | As the UI standard says; one archive more per install, the kit's. |

**Actions minutes.** This repository is public, where standard runners are free (`gh-docs` content/billing/concepts/product-billing/github-actions.md:127-129). A private app's account has $12 a month of compute, at $0.006 a minute on Linux (the same directory's reference pages, product-usage-included.md and actions-runner-pricing.md), which is 2,000 minutes, each job rounded up to the minute. For a private app at 30 merged pull requests a month with three pushes each (an assumption):

| Job | Minutes a run | Runs a month | Minutes a month |
|---|---|---|---|
| `client` (install, checks, both exports, browser flows) | 6 | 90 + 30 | 720 |
| `phone-update.yml` | 3 | 30 | 90 |
| `expo-sdk.yml`, a day with nothing to do | 1 | 31 | 31 |
| Sum | | | 841 of 2,000 |

The 6 and 3 are estimates: on this session's machine the install took 4 s from a warm store, the web export 17 s, the iPhone export 12 s and the type-check 5 s; a runner is taken as three times slower, with a cold install and a Chromium download added. The first pull request of an app records the real figures. The 1,159 left are for the app's Go job. The one artifact here is the `e2e` job's screenshots (**CI**).

**Config keys** (main.go's new `Auth` section, YAML `auth.*`; the sessions and connector designs own what each key means)

| Key | config.yml | .basetobase/ci/local.yml | Environment variable |
|---|---|---|---|
| `auth_provider` | `workos` | `workos` | none |
| `auth_issuer` | `https://replace-me.invalid` | `http://localhost:9100` | `AUTH_ISSUER` |
| `auth_resource` | `https://replace-me.invalid` | `http://localhost:8080` | `AUTH_RESOURCE` |
| `auth_jwks_url` | empty | empty | `AUTH_JWKS_URL` |
| `auth_client_id` | `client_REPLACE_ME` | `client_test` | `AUTH_CLIENT_ID` |
| `auth_workos_base_url` | empty | `http://localhost:9100` | none |
| `auth_api_key` | empty | `ci-placeholder` | `AUTH_API_KEY` |
| `auth_web_secret` | empty | empty | `AUTH_WEB_SECRET` |
| `auth_app_redirect_uri` (§4) | `RETURN_ADDRESS`'s value | the same | none |

**`EXPO_PUBLIC_API_URL`** (read in an app's `client/src/client.ts`)
- Is: the client's one variable: the server's origin.
- Inputs: an origin, as `serverUrl` in **`createClient`**. Unset, the default is the deployed origin written beside it in that file.
- Does: Expo writes its value into the bundle when the bundle is made, so a change needs a new bundle (H3).
- Fails: a value that is not an allowed origin, the empty string included: `createClient` throws, as its Fails says (K1). The fixture alone takes an empty one, and makes no client then (**The fixture app**) (H2).
- Bounds: one value a bundle. It is public ("Security").
- Applies: the phone. The web bundle ignores it.
- Tests: K1, H2, H3; K19 for any other name.
- Sources: `expo-docs` guides/environment-variables.mdx:39-54 (the value replaces `process.env.EXPO_PUBLIC_…` in the app's own code, and only in that written form).

**One-time owner steps**, each done once and named here only:
1. Create a free Expo account, and in its settings an access token limited to that account, with a role that may create projects. (With one that may not, the publishing job's first run fails and says so.)
2. Save the token as the repository secret `EXPO_TOKEN`, in the app's repository, and in this one for H2.
3. In both repositories, Settings, Actions, General: allow GitHub Actions to create and approve pull requests. It is off by default for a personal account's repositories (`gh-docs` content/repositories/managing-your-repositorys-settings-and-features/enabling-features-for-your-repository/managing-github-actions-settings-for-a-repository.md:112-117).
4. On the iPhone, install Expo Go and sign in to that account.

Nothing recurs. An SDK pull request is merged as any other is; its checks have run in the job that opened it, and GitHub starts the pull request's own runs once someone with write access approves them (`gh-docs` data/reusables/actions/actions-do-not-trigger-workflows.md).

## Security

- **Callers.** No route is added. `phone-update.yml` and `expo-sdk.yml` run on pushes to `main`, a schedule and by hand, never on a pull request, so a contributor's code never sees `EXPO_TOKEN`. The Expo token reaches the environment of the two EAS steps only.
- **The web session** is a cookie script cannot read; the kit adds no header and stores nothing (E3 checks that `localStorage`, `sessionStorage`, IndexedDB and `document.cookie` are empty after a signed-in session).
- **The token on the phone** is in the keychain, readable only while the phone is unlocked and never moved to another device (**Sign-in on the phone**, Inputs). Under Expo Go the keychain is Expo Go's own, and it keeps each project's items apart: every keychain service name is prefixed with the project's scope key in Base64 (`expo-go-src` Exponent/Versioned/Core/Modules/ExpoGoSecureStoreModule.swift:9-26), and a project whose manifest Expo has not verified gets a salted, hashed scope key in place of the one it claims (Exponent/Kernel/AppLoader/EXAppLoaderExpoUpdates.m:750-768). So another project does not read this one's token through that module. This answers what the sessions design left to this one; it was read, not tried on a device.
- **Another project in Expo Go starting a sign-in of its own** is the sessions design's named risk, with its bounds and the ruling a deploy in use waits for. The kit's part is **Sign-in on the phone**, step 4, and a verifier that never leaves the app's memory.
- **The saved copy** holds what the person's screens loaded, unencrypted, in the app's own directory on the phone, which Expo Go also keeps per project (Exponent/Kernel/ReactAppManager/EXReactAppManager.mm:632-638). Whoever can unlock the phone and open the app reads it, after a `401` too (owner). Sign out everywhere stops a lost phone loading more and cannot erase it. The storage library excludes its own directory from iCloud backup by default (`ios/RNCAsyncStorage.mm`:519-528 in https://registry.npmjs.org/@react-native-async-storage/async-storage/-/async-storage-2.2.0.tgz); that the exclusion covers the directory Expo Go gives it is not verified, and looking for the file in a backup of the phone verifies it.
- **Addresses.** A route carries opaque record ids and nothing else: no name, email or typed text, since a browser keeps an address after sign-out. A document title carries no data (the UI standard).
- **Inputs.** `/signin`'s `error` is matched against the five reasons, and its `return` only goes back to the server. The sheet's address must start with `RETURN_ADDRESS`. A server answer that is not JSON is a failure. A problem's `detail` is never drawn.
- **What ships in a bundle** is public. **`EXPO_PUBLIC_API_URL`** says which variable an app has, and **`checkApp`**, item 3, fails on another.
- **The development proxy** listens where Metro does, on the developer's network, and reaches the local server. The fake WorkOS signs anyone in, so it is never pointed at a server with real data.
- **Supply chain.** The kit comes by commit with its hash in the lockfile; the reusable workflows are called by the same commit; pnpm runs no install script that the workspace file does not allow (the UI standard).

Personal data:

| Data | Where the client keeps it | Sent | Logged | Until |
|---|---|---|---|---|
| Subject, email | web: memory; phone: the keychain item | to this app's server only | no | web: the tab's end or the session's; phone: sign-out, or another person's sign-in |
| What the screens loaded | web: memory; phone: **The saved copy** | no | no | the same |
| Session token (phone) | the keychain item | in one header, to `serverUrl` | no | the session's end |

## Failure and rollback

| Failure | What the person sees | Test |
|---|---|---|
| The server sleeps | Web: the host answers the page itself first, so the wait is the browser's; in an open tab, and on the phone, the waking line or the "Refreshing." banner once `waking`, and then the answer. | K5, K15, K16 |
| The server is down | Web: "Couldn't reach the server." on a fresh load; a "Couldn't refresh." banner over data already loaded. Phone: the saved copy under the same banner. | K15, K16, E2 |
| Postgres down, or the session check busy | The same, through its `503`: the session is kept, since only a `401` ends one. | K4, K8 |
| No network | "Offline." over what is loaded or saved; sign-in and sign-out disabled with the reason. | K16, K17 |
| The session ended elsewhere, or by age | Web: the sign-in screen at the same address, and after sign-in the same screen. What was typed in an open form is lost; a web session lasts up to 30 days, so this is at most about once a month. Phone: the saved copy under "Signed out.". | K6, K8, E5 |
| Someone else signs in, in another tab | The first tab reloads as the new person when it is next looked at. | K7, E5 |
| The sheet never comes back, because Expo Go cannot receive the address | The person closes it and is on the sign-in screen. The sessions design's **The phone's return address**, Fails, says what follows: the phone uses the web app in its browser. | K9 |
| A browser too old to send `Sec-Fetch-Site` (Safari before 16.4, Chrome before 76, Firefox before 90: https://raw.githubusercontent.com/mdn/browser-compat-data/main/http/headers/Sec-Fetch-Site.json, read 2026-12-26) | "Couldn't reach the server.", since the server refuses its cookie with `403`. Accepted: it cannot be signed in. | K4 |
| Expo Go moved to a new SDK | **`move-sdk`**, after its Sources. | P2 |
| The daily check itself stops | GitHub disables a public repository's schedule after 60 days with no activity (`gh-docs` content/actions/reference/workflows-and-actions/events-that-trigger-workflows.md:1025). A private app's is not, and its own run opens an issue when the kit has not moved. | K22 |
| `EXPO_TOKEN` missing, or a publish that fails | The phone keeps the last update. | P1 |
| A screen throws | "Something went wrong", below the header. | K18, E4 |

Rollback:
- A bad web release: the host serves the previous image. The export and the binary are one image, so they never disagree. A tab left open keeps the old code; a route it had not fetched is then a missing file with a `404`, which draws "Something went wrong", and a reload fixes it.
- A bad phone release: reverting the commit on `main` publishes the old code as the newest update.
- A bad kit commit: the app goes back to the earlier commit in the three places **`checkApp`** compares.
- Nothing stored needs undoing: the saved copy is read by query key, so older code ignores a key it does not know (K12).
- Reverting §2 leaves the sessions tables, as that design says.

## How we'll know it works

K tests are jest, in the `kit` job, under both presets unless a line names one; the network, the keychain, the sheet and storage are fakes, and time is the test's. G tests are Go, in `verify`. E tests are Playwright in the `e2e` job, over the fixture's export, the real server, Postgres and the fake WorkOS, at 320 × 640 and 1280 × 800. Texts are checked exactly.

**The client**
- K1: a call goes to `/v1/orders` with `credentials: 'same-origin'` and no `Authorization` (web), and to `<serverUrl>/v1/orders` with the bearer token (phone), except `/health` and the token route; an `http` origin in a release bundle, and one with a path, throw.
- K2: a request whose answer never comes, and one whose body stalls, each reject with `timeout` at 75 s and not at 74; a caller's abort rejects at once.
- K3: `unwrap` returns the data, `undefined` for a `204`, and throws `answer` with status, code and `retryAfter`, with no `detail` in its message; a query gets 3 tries on `503`, `429` and a network failure, waiting 1 s then 2 s or the `Retry-After`, and one try on `404`, `400` and `timeout`; a mutation gets one; an HTML `200` is `network`.
- K4 (web): `200`, `401`, `403`, `503`, a timeout and a network failure on the first check give `signedIn`, `signedOut` and four times `unreachable`, and the last four change nothing later; three calls at once send one request; `signIn` navigates before its handler returns, with the current path and query, and from `/signin` with that address's `return`; `?error=nonsense` reads as `unavailable`; nothing is written to any browser storage.
- K5: `waking` turns true at 5 s with a request in flight and false when it ends.
- K6: a `401` to the current token signs out once, rejects the other requests in flight with `ended`, removes a showing `failed` toast and empties both announcer regions; a request that fails afterwards shows none; a `401` to the token before a new sign-in changes nothing.
- K7 (web): a sign-out's `204` and `401` empty the cache and end at `/`; its `503` changes nothing and rejects; a session check that returns another subject reloads the page.
- K8 (phone): with a stored token the first render is the route, with no request answered; a later `401` keeps the saved copy and the stored subject and drops the token, ending `signedOut` with `saved` true, and does so for that run when the keychain write fails; a `503` and a network failure change nothing; a keychain that throws gives `signedOut` and removes nothing.
- K9 (phone): `/health` is sent before the sheet opens; the sheet gets the start address with a 43-character challenge, whose verifier goes to the token route with the code; closing the sheet, each `error` value, an unknown one, an address that does not start with `RETURN_ADDRESS`, a failed `/health`, and a `400` and a `503` from the token route each end as the element says; two presses open one sheet.
- K10 (phone): a different person's sign-in clears the saved copy before anything is stored or drawn for them; the same person's keeps it; a sign-out clears the keychain item and the copy, ending `signedOut` with `saved` false; when the keychain delete fails the copy is cleared all the same, and the next start's `401` signs out; a refused sign-out clears neither; signed out with a saved copy, the same clearing sends no request.
- K11 (phone): data loaded in one run is on screen in the next with no network, 90 days later, and in a run of a different version of the app.
- K12 (phone): a query whose refresh failed is still in the copy; a key the running code does not use is ignored.
- K13 (phone): a sign-out while a save is scheduled, and while one is being written, leaves nothing in storage 5 s later; a copy marked with another subject is removed, not shown.
- K14 (phone): a copy over the cap is saved without the longest-unrefreshed queries; a copy that does not parse is removed and the app starts; a full disk leaves the data on screen.

**The screens**
- K15: `AppRoot` draws each row of its table, for each platform's rows, and mounts no route while the gate is closed.
- K16: `DataView` draws each row of its table and the first one that applies when two do; "Try again" refetches; a retry that fails again brings the banner's message and action back; `<time>` has a date only on another day.
- K17: Sign in with each reason, busy, waking and with no network; Account with an email, with none, signed out with a saved copy, busy, failed and with no network; each dialog's text, and "Cancel" sending nothing; Web only; Not found.
- K18: a screen that throws draws "Something went wrong" under the header with the error's text nowhere in the document, and going back leaves it; a root layout that throws draws it too.
- K19: `checkApp` returns `[]` for a right fixture tree and the one sentence for each: commits that differ between the kit and go.mod, and between either and a workflow; another return address; another `EXPO_PUBLIC_` name; a route file with a platform ending, and one with a dot; a missing file.
- K20: the fixture's `types:check`, type-check and lint pass, and `types:check` fails on a copy with one line added, which `types` then puts right.
- K21: through `withKit`'s proxy, a `GET`, a `POST` with a body, a `Set-Cookie`, a `303` and `Sec-Fetch-Site` pass unchanged; another path reaches Metro's handler; a closed port gives `502` with a problem body.
- K22: `move-sdk` with a scripted answer and a fake `git` and `gh`: nothing on the same SDK, on an open pull request, on no answer and on an answer without the field, and the last two also fail the run; one pull request on a newer SDK, with a failed check named in it; one issue with the branch's name when `gh` is refused the pull request; with `--app`, one issue while the kit has not moved.
- K23 (iOS preset only, as the UI standard's UI2): with `uiRules`, a fixture file outside `src/ui/` that imports `AppState` passes; one that imports `Alert`, and one with a namespace import of `react-native`, each fail with that row's error.

**The server and the browser**
- G1: `config.yml`'s secrets are empty and its issuer, resource and client id are the placeholders; `.basetobase/ci/local.yml` has the same keys and an empty `auth.web_secret`; the environment names of the Config keys table are the struct's. These extend main_test.go:61-72, :111-121 and :123-141.
- G2: in a temporary directory holding `config.yml` and an export of one `index.html`, with a fake Postgres (main_test.go:30-34) and `ENV=PRODUCTION`, the app built from `routes()` starts with the two secrets set, and with either one empty panics naming its key.
- G3: `kit/fixture/reserved-paths.json` equals `app.ReservedPaths(routes())`.
- G4: the same app outside production, in a directory with a `local.yml` and no export, answers `GET /` with `503` and `GET /health` with `200`.
- E1: opening `/account` signed out shows the sign-in screen; "Continue with Google" ends on `/account` with the fake's email; `/` lists an order that a `fetch` from the page created; "Sign out" ends at `/` on the sign-in screen, and the old cookie then gets `401`.
- E2: `/signin?error=<reason>` shows each reason's banner; a made-up return, `/auth/web/callback?code=x&state=y`, ends on the sign-in screen with the `expired` banner, and the next press signs in; signed in, `/signin?return=//evil.example` ends at `/`; with `/auth/session` made to fail in the browser, the page says it couldn't reach the server, and "Try again" recovers once it answers.
- E3: over every fixture route: no policy violation, page error or app file answered `400` or above; no request to another origin; the four browser stores are empty; the bytes a page fetches at once are at most 1,875,000, printed with the export's file count and size; a deliberate violation, a thrown error and a missing file each fail the harness, and so does a server command that prints a line and never answers `/health`, with that line in the log (the test lowers the start limit in its copy of the configuration).
- E4: the UI standard's B1, whole, over `/gallery`, `/long-list`, the sign-in and account screens and `/broken`, in light and dark, with its screenshots kept.
- E5: after a sign-out, Back shows the sign-in screen and no order; a second tab made visible after a sign-out in the first shows it too, and after another person's sign-in shows that person's email; a sign-out everywhere from another browser brings the sign-in screen at the same address, and signing in returns there with its query.
- E6: the iPhone bundle does not hold the marker string of `/web-only`'s web module, and the web export does.
- E7 (§4): the kit's phone sign-in, under the iOS preset with a sheet that follows redirects by `fetch`, against the real server and the fake: a token comes back, reads `/v1/orders`, and gets `401` after `signOut`.
- R1: `go test ./plugins/...`: the three lenses have a `## TypeScript` block whose first line names `kit/`, `client/` and `basetobase/`; every lens stays within the cap; docs/BEST_PRACTICES.md has §10 and CLAUDE.md the "New screen" flow; REVIEW.md quotes CLAUDE.md's heading as it stands.

**Run by hand or by a workflow, and recorded**
- P1: `phone-update.yml` run by hand on §3's branch with no `EXPO_TOKEN` succeeds with the notice and publishes nothing, linked in the pull request; its first run with the token publishes the fixture, linked on the same pull request afterwards, with two more: a re-run, which publishes a second update, and a run on a branch whose fixture does not bundle, which fails and leaves that second update the newest on `main`.
- P2: `expo-sdk.yml` run by hand reads the live `expoGoSdkVersion` and stops or opens a pull request accordingly, linked in §3's pull request.
- H1, on the owner's iPhone with thetraveler's phone build on the sessions design's check deploy, together with that design's D1 and D2, recorded on thetraveler's deploy issue: (a) the app opens from Projects, and a sign-in after the server has slept shows the waking line, then the sheet, then the app; the wait is noted. (b) A trip opened once is readable after airplane mode is on, Expo Go is closed and the app is opened from Recently opened, under "Offline.". (c) With the network back the banner goes. (d) After "Sign out everywhere" in a browser, the phone shows the trip under "Signed out." and signs in again. (e) After "Sign out" on the phone, nothing is readable in airplane mode. (f) After a new update is published and opened, the trip is still readable in airplane mode. The status bar is legible in light and dark.
- H2: the UI standard's D1, whole, on the fixture's phone build, which needs no server.
- H3, the first time an app is developed against a phone, recorded on that app's pull request: with Expo Go signed out of the Expo account the project is refused; signed in to it, the QR code opens the app, its sign-in with the fake ends signed in, and a screen loads the local server's data through the proxy.

If H1 (b) fails because Expo Go will not open a stored update with no network, the owner's offline ruling is not met by Expo Go; it is recorded there, and the remedy is a build of its own, which needs the paid Apple programme and so the owner. Nothing in the kit changes.

Evidence a reviewer sees: the `kit` job's list of passed tests per preset; the `e2e` job's log with E3's sizes and its screenshots; the links of P1 and P2; and the notes of H1, H2 and H3 where each says.

## Approaches

1. **A small kit over standard libraries, with one root component and one data view** (picked). The states, the gate and the session's end are written once, and an app's layout file is three lines. Its cost is that an app that wants another shell changes the kit.
2. **The draft's parts: `createApi`, `createAuth`, `createCache` and `AppProviders`, wired by each app.** More flexible, and each app then repeats the gate, the banners and the clearing order, which are the parts the probe showed to be easy to get wrong (**The saved copy**, Sources).
3. **An app-specific client in thetraveler, extracted later.** The fastest first screen, against the owner's ruling that shared pieces are built in the framework.

For the phone's saved data: the query library's saved cache (picked), against a table of trips in SQLite, which reads one trip without loading all, and needs a schema, migrations and a second copy of the API's shapes for a view-only screen.

For moving SDKs: a pull request opened by a daily job (picked), against Dependabot, which decides by a package's version number alone and edits the manifest (`gh-docs` content/code-security/concepts/supply-chain-security/dependabot-version-updates.md, "Updates for packages"). So it would not run `expo install --fix` or look at which SDK Expo Go runs, and could open the pull request before the phone can use it.

## Delivery

Each part is one code PR that leaves `main` green. An app takes any of them by commit.

- §1, the client: **Package surface** but `withKit`, the harness and `checkApp`; the packages; the document and lint changes in `kit/`; K1-K18 and K23. Needs the UI standard's §1 merged. The sessions routes are faked, so it needs none of that build.
- §2, the fixture, the server's entries and the standard: **The fixture app**, **The server's entries** without `app.AppSignIn`, `withKit`, the harness, `checkApp`, the `e2e` job and the `check-kit` lines; docs/BEST_PRACTICES.md §10 but its phone lines, the golden flow, the lens blocks and the plugin version; K19-K21, G1-G4, E1-E6, R1. Needs §1 and the sessions design's §1. thetraveler's web app can be built on its merge commit.
- §3, shipping the phone app: `phone-update.yml`, `move-sdk` and `expo-sdk.yml`, the phone lines of §10; K22, P1, P2 and H2. Needs §2. Every SDK pull request that `move-sdk` opens here is a delivery of this part.
- §4, phone sign-in on this server: `app.AppSignIn()`, `&auth.Handoff{}` and `auth_app_redirect_uri` in main.go and the config files; E7. Needs §3 and the sessions design's §2. If that part waits because its D0 failed, only this part waits with it.

H1 follows thetraveler's client and its check deploy. H3 follows the first development run on a phone. No part waits for either.

## Decisions

Owner rulings:
- One Expo app for the web and iOS; the web holds the planner; the iPhone is view-only and works offline **(owner, 2026-12-03)**.
- Web data lives in the tab's memory only, with nothing in IndexedDB or any browser storage **(owner, 2026-12-03)**.
- On the iPhone, saved data survives a `401` and is cleared only on sign-out or a different person's sign-in **(owner, 2026-12-03)**.
- Google is the only sign-in; Account shows the email and nothing else about the person **(owner, 2026-12-03)**.
- No Android, push, theme switch, offline writes or web data between visits **(owner, 2026-12-03)**.
- `config.yml` holds placeholder sign-in values that pass startup and fail at the first sign-in **(owner, 2026-12-03)**.
- `basetobase/` stays outside the TypeScript standard **(owner, 2026-12-03)**.
- Shared pieces are built in the framework; nothing needs maintenance by hand; no paid service and no card; the Actions budget is $0 **(owner)**.

Made by the coordinator under the owner's 2026-12-25 delegation, not the owner's own:
- The iPhone runs the app in App Store Expo Go from an EAS Update published on push **(designer's call)**. Why: the owner has no paid Apple account and wants the phone app now. Over: a build of its own, which needs that account or a rebuild every 7 days (https://developer.apple.com/support/compare-memberships/, "Enable a personal team in Xcode", read 2026-12-26). Accepts: the app must follow Expo Go's SDK within days, and Expo Go can refuse it until it has.
- The starter app is deferred, and the sample orders keep no owner **(designer's call)**. Why: thetraveler's `client/` is the first app and shows the shape on real records. Over: sample screens with owned orders, which only a second app would read. Accepts: with sign-in on, this repository's sample data is shared by everyone signed in ("Fit with existing features").
- An app pins the kit by commit until a tag exists **(designer's call)**. Why: a session cannot push tags. Over: publishing to npm, which needs an account and a token. Accepts: the same commit stands in up to three places, which **`checkApp`** compares.

This design's:
- One `createClient` and one `AppRoot`, where the draft had four parts to wire **(designer's call)**. Why: Approaches 1. Over: the draft's parts (Approaches 2). Accepts: an app cannot change the gate or the order of a session's end.
- `DataView` draws every state of a data screen **(designer's call)**. Why: the draft's States table had to be copied into each screen, and two platforms with a sleeping server make ten rows of it. Over: a checklist only, which leaves each screen's wording and order to its author. Accepts: a screen with two queries of equal weight shows two sets of states.
- The sign-in screen is drawn in place, at the address the person opened **(designer's call)**. Why: the address survives sign-in without the client ever following one it was given, and the probe showed the deep link opening afterwards. Over: redirecting to `/signin?return=…`, which adds a redirect built from data. Accepts: the address bar shows `/account` above a sign-in screen; `/signin` still exists for the server's own redirects.
- A signed-out visitor presses one button, and is not sent to Google at once **(designer's call)**. Why: the server refuses a start no person clicked, and a failure needs a screen to land on. Over: an automatic redirect. Accepts: one more press each time a session ends.
- The phone trusts its keychain at start and checks with the server afterwards **(designer's call)**. Why: a server that takes a minute to wake would otherwise hold back data already on the phone. Over: the draft's wait for the session check, 10 s at best. Accepts: a session ended elsewhere shows its saved data as signed in until the check answers.
- One limit of 75 s for every request, writes included **(designer's call)**. Why: any request can be the one that wakes the server, and one number is one rule. Over: 10 s with retries, which reports a failure during every wake. Accepts: with a server that hangs, a dialog can stay busy for 75 s, under the waking line's explanation only where a screen draws one.
- The saved copy never expires by age, is never cleared by an update, and keeps a query whose refresh failed **(designer's call)**. Why: the owner's two clearing cases are the only ones, and the libraries' defaults break that in three ways: a 24-hour age limit, a version mark, and dropping failed queries (**The saved copy**, Sources). Over: the draft's 90 days and build mark. Accepts: a phone nobody signs out of keeps the data until someone does.
- On the iPhone, "Sign out" asks first; on the web it does not **(designer's call)**. Why: only on the phone does it remove something the person may want with no network. Over: the same on both. Accepts: a difference between the platforms.
- A web session that ends sends an open form to the sign-in screen, and what was typed is lost **(designer's call)**. Why: signing in leaves the page for Google, and web data may live in memory only (owner). Over: a pop-up window for signing in, which phone browsers block and the server's click check does not cover. Accepts: the loss, about once a month at worst.
- Web-only code sits behind a route file with no platform ending **(designer's call)**. Why: the draft's form put both files in both bundles (**Web-only screens**, Sources). Over: that form with a lint rule. Accepts: one more file per web-only route.
- The kit owns the query library and re-exports its hooks **(designer's call)**. Why: two copies in one app give two caches, and only one of them would be saved or cleared. Over: a peer package, which every app lists and moves itself. Accepts: an app that needs another of its exports asks for a kit change.
- One `RETURN_ADDRESS` for every app, in the kit **(designer's call)**. Why: the sheet matches the scheme alone and never loads the address. Over: a value per app, which two files could then disagree on. Accepts: it tells nobody which app it belongs to.
- The policy keeps `style-src 'unsafe-inline'` **(designer's call)**. Why: without it no screen has styles (the sessions design's asks, above). Over: hashes, which cannot cover a stylesheet made at run time. Accepts: what that design's ruling already accepts.
- Development proxies through Metro **(designer's call)**. Why: one origin, as in production, so cookies and the click check work unchanged. Over: CORS with a second origin, which the sessions cookie refuses. Accepts: an option Metro calls deprecated, which Expo's own server still uses (**`withKit`**, Sources).
- The kit sends `/health` before opening the phone's sheet **(designer's call)**. Why: a sleeping server would show an empty sheet for a minute, with no word of ours on it. Over: opening it at once. Accepts: one more request per sign-in.
- The project id is looked up in the publishing job, and never committed **(designer's call)**. Why: it saves the owner a command and a paste (**`phone-update.yml`**, Sources). Over: `eas init` run once by hand. Accepts: one more call to Expo per publish.
- An SDK move arrives as a pull request that a person or a Claude session merges **(designer's call)**. Why: a new React Native can break a screen that no test covers, and every change here passes the same gate. Over: merging on green, which needs no one. Accepts: the phone app stays refused by Expo Go until the merge, and until the app's own pull request the next day.
- `make api` does not write the client types **(designer's call)**. Why: `verify` and a Go-only change then need no Node. Over: one command for both. Accepts: two commands after a spec edit, the second held by `types:check`.

## Left to the builder

- File names inside `kit/src/client/` and `kit/src/screens/`, and how state is held between them.
- Patch versions, within the ranges above; the lockfile fixes them. pnpm refuses a release less than a day old unless it is listed (`minimumReleaseAge`, default 1440 minutes: https://raw.githubusercontent.com/pnpm/pnpm.io/main/docs/settings/dependency-resolution.md, read 2026-12-26), so pick one older.
- The jest fakes, the fixture's data and its icon.
- The wording of notices, issue texts and pull request bodies, and the hour of the daily check, off the full hour.
- Whether E7 runs in the `e2e` job as a jest run or as a small script around the kit's module.
- How docs/BEST_PRACTICES.md §10 is laid out, as long as it holds **The app checklist** and **Developing**.

## Design review

Panel: GOAL, QLT, SCL, INF, SEC, FUN, BLD, UX, DSN. Why: a full design that adds and changes screens (sign in, account, web only, not found, and every data screen's states), so every lens sits, Magic Carpet and Bluebird included.
