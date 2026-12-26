# The app client kit

- Size: full
- Status: approved 2026-12-26
- From: the unapproved draft "App standard and Expo starter" (`docs/superpowers/specs/2026-12-03-app-standard-and-expo-starter-design.md` on branch `claude/sleepy-babbage-yagb39-expo-design`, commit ba7f382), the client half of its delivery parts 3 to 5, split off on 2026-12-25; session https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

Paths are this repository at d286498 unless a line says otherwise. Three documents are cited by short name:

- "The sessions design": docs/superpowers/specs/2026-12-25-app-sessions-design.md, approved.
- "The UI standard": docs/superpowers/specs/2026-12-25-ui-standard-design.md, approved, on `main` at 284182b.
- "The draft": the design in From.

Outside sources, read 2026-12-26 unless a line gives another date, are cited by these short names:

- `expo-go-src`: files under https://raw.githubusercontent.com/expo/expo/sdk-58/apps/expo-go/ios/, the source of the Expo Go app for SDK 58.
- `eas`: `build/` in https://registry.npmjs.org/eas-cli/-/eas-cli-28.5.0.tgz.
- `expo-docs`: files under https://raw.githubusercontent.com/expo/expo/main/docs/pages/, the source of docs.expo.dev, which this session cannot reach.
- `gh-docs`: files under https://raw.githubusercontent.com/github/docs/main/, the source of GitHub's documentation.
- `query`: `src/` in https://registry.npmjs.org/@tanstack/query-core/-/query-core-5.108.10.tgz.
- `probe`: throwaway runs of 2026-12-26 for revision 1, not committed: a pnpm 12.30.1 workspace holding a stand-in kit and a fixture app on Expo 58.1.5 and `expo-router` 58.1.2 (Node 22.23.5, Linux), its web export served by a small stand-in for `app.WebApp` with that design's policy and dot rules and its session routes, in headless Chrome for Testing 158.0.8127.88 at 320 × 640; Metro's development server; the query libraries and `openapi-fetch` under `jest-expo`; and `openapi-typescript` over `api/v1/openapi.yml`.
- `probe2`: throwaway runs of 2026-12-26 for revision 2, not committed: that workspace again, with `expo-router`'s testing library under `jest-expo/ios`; and a kit packed with `npm pack` and installed by pnpm 12.30.1 in strict mode, with `@playwright/test` 1.66.1.

"Delegated" marks a decision the coordinator of this work made under the owner's 2026-12-25 authority ("you have authority to make decisions"); the owner may overrule it.

## What we're building

What an app on the framework needs to ship a signed-in client for the web and the iPhone from one Expo code base. It is for the people who use such an app (first the owner, on thetraveler), and for Claude, which builds each app's `client/`.

1. **The kit's client half**, added to `@simplegoapp/kit` beside the UI standard's components: a typed API client with a limit on every request, sign-in on each platform, the phone's saved copy, and one root component that wires them.
2. **The shared screens and one data view**: sign in, account, web only, not found and "Something went wrong"; `DataView`, which draws the loading, empty, error, offline and signed-out states of every data screen the same way; and `LoadMore`, which ends a paged list.
3. **What an app's `client/` holds**, as a checklist in docs/BEST_PRACTICES.md, and the smallest fixture app, inside `kit/`, that proves the kit, the web export and the Go server work together in a real browser.
4. **Shipping**: the web export the Go server serves; a GitHub workflow that publishes the phone app as an EAS Update, which App Store Expo Go opens; and a scheduled workflow with a scheduled Claude session, which move everything to each new Expo SDK.
5. **The standard for TypeScript**: `## TypeScript` blocks in three lenses, a "New screen" golden flow and a BEST_PRACTICES section.

## Why

- Problem: the framework is Go only. Its approved session routes and web app serving have no client, and the UI standard's components have no app to run in. Each app would otherwise write its own sign-in, offline rules, retry rules and states.
- Why now: thetraveler, the first app, needs a web planner and a phone itinerary behind one sign-in (owner, 2026-12-03 and 2026-12-25). Its client design cites this one. App Store Expo Go is also expected to change SDK in early January 2027 (not verified; https://expo.dev/changelog/sdk-59-beta as a search summary read 2026-12-25, which reading the page verifies), and `expo` 59.0.0 has been in the npm registry since 2026-12-09 (`time` in https://registry.npmjs.org/expo, read 2026-12-26), so the automation must be on `main` before the first phone build.
- Success has two states (delegated; "Decisions"):
  - **Built**: the last part has merged. If a failed D0 holds §4, §1-§3 count as built and §4 is owed.
  - **Done**: no goal is owed. H1, H4, P1, P2 and P3 have passed, and **the phone is open**: the deploy the owner uses registers `app.AppSignIn` under the ruling that the sessions design's **The check deploy**, Does 4, waits for, as its L3 reads.
  - Between the two, goals 1, 2 and 3 are "built, owed", and so is goal 7 until P1, P2 and P3 pass. thetraveler's deploy issue holds one line for each: the goal, the check that closes it and its last result. An owed goal is never counted as met and never dropped; only the owner can drop goal 3, because it is their ruling. What each failure leaves owed is in "Failure and rollback", Owed goals.
- The kit is enough when thetraveler's `client/` is written from the checklist with no framework change that sign-in, states, saving or shipping needed. A1 is the record.

## Goals, non-goals, anti-goals

Goals:
1. A person signs in, uses the app and signs out in a browser. Done: E1, E2, E5 and G5 pass, and H4 passes once. So Chrome and Safari are proved. Firefox is not: it sends all four headers the server checks from version 90 (**`isClick`**, Sources), and no run covers it.
2. A person signs in and signs out on an iPhone. Done: K8-K10 and E7 pass, H1 (a) and (e) pass once, and the phone is open ("Why", Done).
3. On the iPhone, what was opened once stays readable with no network, however much was opened and after a new version of the app, and is cleared only on sign-out or when a different person signs in (owner). Three gaps are known and accepted. While Expo Go is on a newer SDK than the app, nothing opens (**When Expo Go moves**). An item last answered by a server older than the app may not be drawn until that server catches up, and after a start that cannot read the keychain nothing saved shows until a sign-in ("Failure and rollback" has a row for each). Done: K11-K14 pass, H1 (b) to (f) pass once, and the phone is open.
4. Every screen and dialog of the kit says what is happening while a sleeping server wakes, and every request ends. Done: K2, K5, K15, K16, K17, K24 and K26 pass.
5. The kit, the export and the Go server work together in a real browser, at 320 px and at 1280 px. Done: E1-E6 and E8 pass, the UI standard's B1 among them (E4).
6. An app takes the kit at the same commit as the Go framework, and a mismatch fails its tests. Done: K19.
7. The phone app publishes on push, and moves to a new Expo SDK with no step anyone has to remember; a move that needs the owner has GitHub e-mail them (**`move-sdk`**, step 1). Done: K22, P1, P2 and P3.
8. The standard covers TypeScript. Done: R1.

Non-goals:
- Tokens, components and the screen rule (the UI standard); server routes and the session rules (the sessions design): all but the changes "Fit with existing features" names; hosting; thetraveler's screens.
- A sample starter app, sample order screens but for the fixture's one list, which exists to prove a data route and paging, and ownership of the sample orders (delegated, 2026-12-25). thetraveler's `client/` is the first app and the shape later ones copy.
- What the owner ruled out on 2026-12-03 ("Decisions", Owner rulings).
- A development build, a native build in CI, TestFlight, the App Store and universal links: each needs the paid Apple programme or a macOS runner.
- A client for a second framework, server rendering, and starting the web app offline.

Anti-goals:
- A credential that page script can read, or API data in any browser storage (E3, K4).
- One person seeing another's data on a shared browser or phone after signing in (K7, K10, K13, E5).
- Losing the phone's saved copy for any reason but the owner's two, goal 3's gaps apart: not a `401`, a failed refresh, a sleeping server, a failed keychain read, a new version of the app, or how much was opened (K8, K11, K12, K14, H1 (f)).
- A control that stays busy with no end (K2, K17).
- A step the owner has to repeat, or any spend ("Infrastructure and dependencies").

## Fit with existing features

**What exists, and what changes**

| Thing | Change, and what its existing users see |
|---|---|
| `kit/` (the UI standard, **The package**; not built at d286498) | Gains `src/client/`, `src/screens/`, `metro.js`, `e2e.js` with `e2e.d.ts`, `app-check.ts`, `move-sdk.mjs` and `fixture/`, their `exports` rows, seven peers and two `dependencies` ("Infrastructure and dependencies"), where that design had no `dependencies`. `tsconfig.json` and jest's `testMatch` go on covering the kit's own `src` and `test`; the type-check adds `app-check.ts` and `e2e.js`; `eslint.config.js` ignores `fixture/` and covers the new files beside it. |
| `ConfirmDialog` (the UI standard) | The `ui` part's one change: **`ConfirmDialog`**. A caller whose message never changes sees nothing new. |
| `kit/CLAUDE.md`; new `kit/src/client/CLAUDE.md` and `kit/fixture/CLAUDE.md` | **The guides**. |
| `kit/eslint.js` (the UI standard, **`uiRules`**) | **The screen block's imports**: `AppState` may be imported from `react-native`. No screen that passed lint fails it. |
| `kit/UI_STANDARD.md` | `## Shared screens` gains rows for "Opening", "Not found", `DataView` and `LoadMore`; its Sign in row gains the "Signed out." banner with its two messages and, for a phone with saved data, "Back" and the header's links; the rule that a signed-out `Header` has no links gains that same exception; its Account row gains the signed-out state. `## Words` gains the banner words "Refreshing." and "Still waiting.", the Account line "Signed out" and the label "Remove saved data". `## Announcements` gains the rule of **`ConfirmDialog`**. `## Peer packages` gains the new peers. |
| UI5 (the UI standard) | **UI5**: the kit may have `dependencies`, and one more peer is outside Expo Go's list. |
| `check-kit` and the `kit` job (the UI standard) | `check-kit` gains the line of **CI**; the job does not change. |
| `pnpm-workspace.yaml`, `pnpm-lock.yaml`, `.gitignore` (the first two are the UI standard's) | The workspace gains `kit/fixture` and the peer override of **Client types**; `.gitignore` gains `kit/fixture/dist/`, `kit/fixture/dist-ios/`, `.expo/`, `expo-env.d.ts` and Playwright's report and result directories. The root `package.json` does not change. |
| .github/workflows/ci.yml:8-44 | Gains the `e2e` job. `verify` and `plugin` are untouched. |
| main.go:44-86, config.yml, .basetobase/ci/local.yml | **The server's entries**. Today every route here is public, because no sign-in is registered (docs/BEST_PRACTICES.md:314-315). Afterwards `/hello`, `/v1/socket` and the sample orders need a signed-in caller. |
| README.md:5, .basetobase/patrol/mainline.md:3-5, .basetobase/CLAUDE.md; .github/workflows/basetobase-agent.yml:78 | **The other starters**: who else starts this server, and what each gets. The workflow file does not change. |
| pkg/auth/websignin.go:117-125 (`isClick`; its callers are :62 there and pkg/auth/sessionroutes.go:40), pkg/auth/CLAUDE.md:272-279, TestW23BeginOrigin (pkg/auth/websignin_test.go:180-232) and the sessions design's S2 | **`isClick`**: a missing `Sec-Fetch-User` no longer refuses a sign-in. Pages' `BeginWebSignIn` gains sign-in in Safari by it. |
| `FailNotAllowed` (docs/superpowers/specs/2026-12-26-named-people-design.md, "the named-people design", approved: **The sign-in check** is on `main`, pkg/auth/websignin.go:32; **The phone** is not built) | Its ask of this design is taken: `not_allowed` is in `SignInError` and has its message in **Shared screens**. A server sends it only when its app sets `auth_allowed_emails`. |
| domain/orders (domain/orders/service.go:31-43) | Unchanged: an in-memory store. Every signed-in caller sees the same sample orders, where today everyone does. That is against the ownership rule (CLAUDE.md:50-52) and is kept on purpose (delegated: no ownership change here); `NewService`'s comment, domain/CLAUDE.md and docs/BEST_PRACTICES.md §10 each gain one line saying that a real app checks `Identity.Subject` on each record and that this store is not a shape to copy. |
| main_test.go:19-28, :61-72, :111-141 | G1 and G2. |
| app/memlimit_test.go:15-33 (`startProduction` of TestD6MemoryLimit) | It appends an `auth` section to a copy of config.yml, which YAML refuses once the file has its own. In §1 it first takes the file's own section out of that copy; its `productionAuth` and its rows stay (a throwaway run of 2026-12-26: three rows fail without this, all pass with it). |
| `api/v1/openapi.yml`, `make api`, `make check-api` | Unchanged. The client types are made by the package script of **Client types**, so `verify` still needs no Node. |
| plugins/standard/skills/system-design/lenses/: corduroy.md:1-20 (19 non-empty lines), kt-22.md:1-20 (19), summit-six.md:1-18 (17) | **The lens blocks**. `plugin.json` takes the next minor version at merge and `versionFloor` (plugins/standard/standard_test.go:35) rises to the version `main` then holds. |
| CLAUDE.md:17-30, REVIEW.md:28 | "The three golden flows" becomes "The four golden flows" in both, since REVIEW.md quotes the heading, and gains "New screen". |
| pkg/http/middleware.go:320-339 (`CORS`) | None: the browser sees one origin in production and in development, and a phone app is not bound by CORS. |
| `basetobase/` | None. It has its own TypeScript, tests and look, and stays outside this standard (owner, 2026-12-03). Its e2e harness drives a Worker under `wrangler dev`, not this server (basetobase/e2e/global-setup.ts:14-20, basetobase/e2e/CLAUDE.md:5), so nothing of it is reused. |
| recruiter | None: it has no client (`git ls-files` at e1bd8d8 lists no `package.json` and no TypeScript file) and registers no new entry (its routes, main.go:30-38 there, hold one `app.Spec`). |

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
| (14) moving to a new SDK | **`move-sdk`** and **The SDK session** |
| (15) the server's entries and placeholder values | **The server's entries** |
| Its "Platform differences": the status bar, the app icon and the splash screen | **The app checklist**, item 2 |

**What the sessions design asks of this design**

| Ask | Answer |
|---|---|
| The sign-in screen at `/signin`, and its `error` and `return` values | **Sign-in on the web**; **Shared screens** |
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

**Duplication, named.** The kit's reserved-path patterns repeat `app.ReservedPaths` in a JSON file that G3 holds equal. Two types are written by hand: `Problem` repeats api/v1/openapi.yml:61-70, because the kit is built without an app's generated types, and `SignInError` repeats the server's reasons (pkg/auth/websignin.go:26-33, the sessions design's `restart` and `invalid_request`, and the named-people design's `not_allowed`), where an unknown one reads as `unavailable`. Nothing else here exists elsewhere in the repository: it holds no Expo code (`git ls-files` at 3080fcd).

## API contract

`api/v1/openapi.yml`: None, because the kit is a client of what exists: that file through generated types, and the sessions design's **Routes**. The contract apps build against is the package's surface.

**Package surface** (`kit/src/index.ts`, beside the UI standard's exports)

```ts
export function createClient<Paths extends {}>(options: { serverUrl: string }): AppClient<Paths>;
export interface AppClient<Paths extends {}> { api: Client<Paths>; auth: Auth; queries: QueryClient } // Client: openapi-fetch
export type SignInError = 'expired' | 'denied' | 'unavailable' | 'restart' | 'invalid_request' | 'not_allowed';
export type AuthState =
  | { status: 'loading' }       // web only: the first check, a retry of it, or the check of a page Back restored, is running
  | { status: 'unreachable' }   // web only: that check got no usable answer
  | { status: 'signedOut'; saved: boolean; ended?: true; hereOnly?: true; reason?: SignInError }
    // saved: this phone shows the last person's data; ended: a 401 ended the session; reason: the last sign-in attempt failed;
    // hereOnly: "Sign out everywhere" ended this session and perhaps no other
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
export function DataView<T>(props: { query: UseQueryResult<T, Error> | UseInfiniteQueryResult<T, Error>; loading: string; error: string; missing?: string;
  empty?: { when: (data: T) => boolean; message: string; action?: Action }; children: (data: T) => ReactNode }): JSX.Element;
export function LoadMore(props: { query: UseInfiniteQueryResult<unknown, Error> }): JSX.Element | null;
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
| Waking after | 5 s | Chosen: past what an awake server takes for the app's own reads, and early enough that a person has not left. | **`send`**, `useConnection`, **The waking line** | K5 |
| Query retries | 2, after 1 s and 2 s, or after `Retry-After` when the answer carries one of 1 to 30 s | Chosen: the server-limits design's refusals ask for 1 s. Any other `Retry-After` value counts as none. | **Query defaults** | K3 |
| Fresh for | 60 s | Chosen: going back to a screen within a minute shows it with no request. | **Query defaults** | K3 |
| Save every | 1 s at most, for each query | Chosen: a phone that loses power loses at most the last second of loading. | **The saved copy** | K11 |

Is: the Value column. Inputs, Does, Fails, Bounds and Sources: None, because they are constants, read by the elements under "Used by"; each row's working has its source. Applies: every app; no app can change one.

**`send`** (in `kit/src/client/`, internal)
- Is: the one function every request of the kit leaves through: the API client's and sign-in's own.
- Inputs: a request, and the caller's `AbortSignal` when there is one.
- Does:
  1. Adds the credential. Web: `credentials: 'same-origin'`, and no header. Phone: `Authorization: Bearer <token>`, except on `/health` and `/auth/app/token` (K1).
  2. Runs `fetch` under one `AbortController`, which the request limit, the caller's signal and the end of the session each abort (K2, K6).
  3. Counts itself as waiting once it has had no answer for "waking after", until it ends (K5).
  4. Reads the whole body before it resolves, so the limit covers the body too (K2).
  5. A `401` to a request that carried the current session ends that session (**Ending a session**, Inputs), and the request that got it rejects with `ended`, as every other request in flight does. A `401` to a request of an earlier session changes nothing and also rejects with `ended`. So no query, mutation, dialog or toast ever sees a `401` (K6).
  6. One exception: the two sign-out calls receive their own `401` as an answer (**Sign-in on the web**, step 5) (K7, K10).
- Fails: it rejects with an `ApiError` and never retries (K2, K6):
  - `timeout`: the request limit passed;
  - `ended`: the session ended first, or the phone has no token, in which case nothing is sent;
  - `network`: `fetch` failed; or a `200` with a body whose `Content-Type` is not JSON, which is a page from the host and not an answer of this API. An empty `200` is an answer: `/health` sends no body and no `Content-Type` (app/router.go:287).
- Bounds: one `fetch` a call, and the request limit.
- Applies: every request. The browser's own navigations, to **`GET /auth/web/start`** and for the app's files, are not requests of the kit.
- Tests: K1, K2, K5, K6.
- Sources: `openapi-fetch` 0.17.0 calls the `fetch` it is given with a `Request` (`src/index.js` in https://registry.npmjs.org/openapi-fetch/-/openapi-fetch-0.17.0.tgz). On the phone Expo's `fetch` takes a `Request` and an `init` whose `signal` wins (`src/winter/fetch/fetch.ts` in https://registry.npmjs.org/expo/-/expo-58.1.5.tgz). probe: under `jest-expo/ios` a typed `GET` and `POST` with a bearer header, a typed problem and an aborted hang all behaved as written. The web preset has no `Request` or `Response`, so the kit's jest setup gives it Node's. The kit's fake server answers `/health` as the real one does: `200`, empty, no `Content-Type`.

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
  - Queries retry as "Query retries" says, for kind `network` and for an `answer` of `429`, `502`, `503` or `504`; nothing else is retried, a `timeout` included.
  - Mutations are never retried, and run with `networkMode: 'always'`: a write started with no network runs at once and `send` rejects it with `network`, so the screen shows its failure. Nothing is queued and nothing is sent when the network returns. No app changes this for one mutation.
  - Queries keep the library's default: with no network they pause, which **`DataView`** draws, and go on by themselves when it returns.
  - `staleTime` is "Fresh for". `gcTime` is the library's own 5 minutes on the web, and `Infinity` on the phone, where dropping a query would drop its saved copy.
  - The phone follows `expo-network` for whether it is online and `AppState` for focus, as TanStack's React Native guide shows, so opening the app refreshes what is on screen.
- Fails: None, because it is configuration.
- Bounds: on the phone, memory holds every query until a sign-out or an exit (**The saved copy**, Bounds).
- Applies: every query. An app may set `refetchInterval` or `staleTime` on one query and says why in its design.
- Tests: K3, K12.
- Sources: https://raw.githubusercontent.com/TanStack/query/main/docs/framework/react/react-native.md:23-88, read 2026-12-26; `query` retryer.ts:96-99 and :185-188 (the default `online` mode holds a first run until there is a network) and queryClient.ts:112 and :118 (paused mutations are resumed on focus and on reconnect). `probe2`: with no network, a mutation at the default was still pending with no call made; at `always` it called once and rejected.

**Sign-in on the web** (in `kit/src/client/auth.web.ts`)
- Is: sign-in through the sessions design's cookie. Script never holds a credential.
- Inputs: the browser's address, and that design's routes.
- Does:
  1. `refresh`: `GET /auth/session`. It runs when the app starts, each time the tab becomes visible or its window gets the focus, on a `pageshow` that restored the page, and as **The other tabs** says. Calls made while one runs share it. Called while `unreachable`, by "Try again" or by any of these, it first sets `loading`; otherwise nothing changes until its answer arrives (K4).
  2. A `200` is `signedIn` with its `subject` and `email`. When the page has already been signed in as another `subject`, that is **Another person's sign-in** (K7).
  3. A `401` to a page that holds a person's session (signed in, and not ended since) ends that session with `expired`, as **`send`**, step 5, says. To a page already `signedOut` it changes nothing, so `ended`, `hereOnly` or `reason` stays, and its banner with it, until a sign-in attempt starts or a `200` arrives. Any other `401` is a first check's: it sets `signedOut` with the address's `reason` when there is one (Fails), and without `ended`, since the page cannot know that the person was ever signed in (K4, K6).
  4. `signIn(p)`: in the same turn as the press, `window.location.assign('/auth/web/start?return=' + encodeURIComponent(p))`. `p` defaults to the current path and query; on `/signin` it is the address's own `return`, or `/` (K4). A `pageshow` that restored the page ends the press at once, as `signedOut` with no reason: the person came Back from Google, which on the phone is closing the sheet. When the page never left, the press ends after the request limit with the reason `unavailable`: a navigation stopped with Escape or the browser's own button leaves no other sign (K4, K17).
  5. `signOut` and `signOutEverywhere`: `POST` to the route. A `204`, or a `401` because the session had already ended, ends the session with `signout`. A `401` to `signOutEverywhere` means that the server ended no other session, so it is not reported as done: the state then has `hereOnly` (**Ending a session**, step 6) (K7).
  6. A page the browser keeps for its Back button gets no message from **The other tabs**, so it keeps nobody's data on screen: on `pagehide`, and again on a restoring `pageshow`, a `signedIn` page goes to `loading`, which unmounts every screen. The check of step 1 then decides: the same person has their page back, without what was typed in an open form; anyone else gets step 2 or 3; and a check that fails shows "Couldn't reach the server." (K4, H4).
- Fails:
  - `refresh` with any other outcome: from `loading`, `unreachable`; from another state, no change (K4).
  - A sign-out with any other outcome rejects with the `ApiError`, and nothing changes (K7).
  - A failed sign-in arrives as `/signin?error=<reason>`: the reason is read from the address when it is a `SignInError`, and is `unavailable` for any other value (K4).
- Bounds: the server requires a navigation of its own page to start a sign-in (**`isClick`**), so nothing is awaited before it.
- Applies: the web.
- Tests: K4, K6, K7, E1, E2, E5, H4.
- Sources: the sessions design, **`GET /auth/web/start`**, **`GET /auth/session`**, **`POST /auth/signout`**. probe: `location.assign` in a `Pressable`'s handler, from a click and from Enter, sent `Sec-Fetch-User: ?1` and the three other headers the server checks, in Chrome. Safari was not run; H4 is that run. For step 6: WebKit drops a message to a page that is not fully active (https://raw.githubusercontent.com/WebKit/WebKit/main/Source/WebCore/dom/BroadcastChannel.cpp:235-238 and :280-287, read 2026-12-26) and keeps an https page unless it is `no-store` (https://raw.githubusercontent.com/WebKit/WebKit/main/Source/WebCore/history/BackForwardCache.cpp:157, read 2026-12-26), where `app.WebApp` sends `no-cache` (the sessions design, :427).

**The other tabs** (in `kit/src/client/`, internal; the web)
- Is: how the tabs and windows of one browser, which share one cookie, learn at once that its session changed: a `BroadcastChannel` named `sga.session`. It stores nothing.
- Inputs: a message from another tab of the app: `{ subject }` or `{ ended: 'signout' | 'expired' }`.
- Does (K7, E5):
  1. Sends `{ subject }` when a session check makes this tab `signedIn`, and `{ ended }` when a session ends in this tab, but not for an ending it was told of.
  2. On `{ ended }`, a tab that holds a person's session runs **Ending a session** with that cause. It asks the server nothing, so a server that sleeps or fails cannot keep the first person's data on screen.
  3. On `{ subject }`: a tab signed in as that subject does nothing; one signed in as another runs **Another person's sign-in**; a tab in any other state calls `refresh`.
- Fails: a message of another shape is ignored (K7).
- Bounds: one message for each change; the browser delivers it to pages of the same origin alone.
- Applies: the web. A visible window gets it too, where a visibility change would never come. Not a page kept for Back (**Sign-in on the web**, step 6), nor a server-rendered page (`app.Page`), which runs no kit code; "Security", The web session, says what that leaves open.
- Tests: K7, E5.
- Sources: https://raw.githubusercontent.com/mdn/content/main/files/en-us/web/api/broadcast_channel_api/index.md ("communication between browsing contexts … on the same origin"); Safari has it from 15.4, Chrome 54 and Firefox 38 (https://raw.githubusercontent.com/mdn/browser-compat-data/main/api/BroadcastChannel.json), each older than the first version that sends `Sec-Fetch-Site`, which the server asks of every request with the session cookie (the sessions design, **Caller resolution**; the versions are in "Failure and rollback", the row on a browser too old to send it). Both read 2026-12-26.

**Another person's sign-in** (in `kit/src/client/`, internal)
- Is: what happens when a session belongs to another `subject` than the one whose data this run holds.
- Inputs: the new `subject`.
- Does, before anything is shown to the new person:
  1. Closes the gate: `AppRoot` draws its "Opening" screen in place of the route, which unmounts every screen of the first person, those behind the current one included (K7, K10).
  2. Aborts the first person's requests, dismisses the toast and empties the cache. On the phone, opening **The saved copy** for the new subject then removes the first person's (K10).
  3. Goes to `/`, since the address and any half-typed form were the first person's. Web: with `window.location.replace('/')`, so a fresh page starts and nothing of them stays in its memory (K7). Phone: with the router, and the gate opens on `/` with nothing behind it (K10).
- Fails: None of its own. On the web a server that is down then shows the browser's own error page, and no data.
- Bounds: None, because each step runs once.
- Applies: a check's `200` on the web, a `{ subject }` message, and **Sign-in on the phone**, step 6.
- Tests: K7, K10, E5.
- Sources: `query` queryCache.ts:254-260 (`clear` removes queries and tells no mounted screen). `probe2`, under the iOS preset with `/`, a trip and `/signin` on the stack: after `clear()` alone the trip's screen still drew the first person's data; with the `Stack` replaced by the opening screen, the cache emptied, `/` asked for and the `Stack` mounted again, only `/` was in the tree and there was nothing to go back to.

**Sign-in on the phone** (in `kit/src/client/auth.native.ts`)
- Is: sign-in through the system sheet, ending in the sessions design's app session token.
- Inputs: `serverUrl`; `RETURN_ADDRESS`; one keychain item, `sga.session`, JSON `{token?, subject, email}`, stored with `WHEN_UNLOCKED_THIS_DEVICE_ONLY`.
- Does:
  1. At start it reads the item synchronously. With a token it is `signedIn` at once, with no request; with a `subject` and no token, `signedOut` with `saved: true`; with no item, `signedOut` with `saved: false`. With a `subject`, **The saved copy** is opened for it before the gate opens. `refresh` then runs in the background, and again whenever the app comes to the front (K8).
  2. `signIn` first sends `GET /health`, so a sleeping server wakes behind the kit's own screen and not inside an empty sheet (K9).
  3. It makes a 32-byte verifier and its S256 challenge with `expo-crypto`, and opens `openAuthSessionAsync(serverUrl + '/auth/app/start?challenge=<challenge>', RETURN_ADDRESS)` (K9).
  4. It reads `code` or `error` only from the address that call resolved with, and only when that address starts with `RETURN_ADDRESS` (K9).
  5. It sends the code and the verifier to `POST /auth/app/token` (K9).
  6. On `200`, in this order: when this run holds another subject's data, **Another person's sign-in**; opens **The saved copy** for the new subject, unless it is open for that subject already; stores the keychain item; marks every query stale; sets `signedIn`, which turns saving on (K10, K11).
  7. `signOut` and `signOutEverywhere` with a token: as on the web, step 5 (K10). Signed out with `saved: true`, `signOut` sends nothing and does the same clearing.
  8. `refresh` with a token: `200` stores a changed `email`; a `401` ends the session as **`send`**, step 5, says; anything else changes nothing (K8). With no token it does nothing.
- Fails:
  - The sheet closed by the person: `signedOut` with no reason (K9).
  - `error=<reason>`: that reason when it is a `SignInError`, else `unavailable`; a `400` from the token route: `expired`; any other failure of steps 2 to 6: `unavailable` (K9). A failed attempt leaves `saved` and the saved copy as they were, but for the next line's case.
  - The keychain refuses the new item in step 6: the kit sends one `POST /auth/signout` with the new token, waits for no answer and forgets the token. The same person's item and copy stay as they were. After another person's sign-in the first person's copy is already gone, so their item is deleted too, and `saved` is false (K10).
  - A keychain read that throws counts as no item for that run: the app starts signed out and shows no saved data, and nothing is removed. A sign-in then finds the copy by the subject in its own names, so the same person has their trips back and only another person's sign-in removes them (K8).
- Bounds: one sign-in at a time; a second call while one runs shares it. The token's `expiresAt` is not used: the server's `401` says when it is over.
- Applies: the iPhone, where the server registers `app.AppSignIn` (the sessions design, **The check deploy**, Does 4, says when a deploy in use may).
- Tests: K8, K9, K10, K11, E7, H1.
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
- Is: the phone's copy of the query cache in AsyncStorage: one item for each query, named `sga.cache/<subject>/<the query's hash>` and holding `{ key, data, updatedAt }`. The subject in the name marks whose it is. The web has none (owner).
- Inputs: the app's `QueryClient`, and a `subject`.
- Does:
  1. Opening it for a subject, at a start with a stored one and in a sign-in: removes every item named for another subject, then puts each of this subject's items into the cache with the time it was loaded (K11, K13). Nothing expires by age.
  2. Saving is on exactly while the state is `signedIn`, and names items with that state's `subject`. It turns on at a start with a stored token once the copy is open, never before, and at a sign-in as the last part of its step 6, whether it is the first on the phone, one after a sign-out, the same person's after an `expired` ending or another person's in the same run. It turns off at a clearing, with nothing written afterwards, and at an `expired` ending once a save already scheduled is written, so the last change before the ending is kept. With `saved: true` at start the copy is opened and shown, and nothing is saved (K11, K13).
  3. While on, it writes a query's own item, and no other, when that query's data is loaded or changes, at most once per "Save every". A refresh that fails changes no data and so removes nothing (K12). A mutation is never saved (K3).
  4. Clearing: it stops saving, waits for a write in progress, removes every `sga.cache/` item and empties the cache, in that order, and a save already scheduled then writes nothing. Without that a scheduled save puts the data back (K13).
- Fails:
  - An item that does not parse is removed, and the others open (K14).
  - A write that fails is dropped and the item before it stays; the next change of that query tries again, and the cache in memory goes on (K14).
- Bounds: no cap, because leaving a query out would lose what the owner ruled stays. What bounds it is what an app lets one person open between two sign-ins, records deleted since included, which its design states as a count a year and a largest size (**The app checklist**, item 6). thetraveler allows 20 trips at a time of at most 850,000 bytes, 17 MB; 20 new ones a year (an assumption) at its typical 200,000 add 4 MB a year (its trips design, "Scaling", Sizes, and its limits table, thetraveler docs/superpowers/specs/2026-12-25-trips-design.md:427-428 and :333, approved, on its `main` at f98f90f). "Scaling" gives what that costs.
- Applies: the phone. An update of the app clears nothing. **When a query's shape changes** its key stays, and its `select` accepts every shape an earlier version saved, so a trip saved before the update opens after it with no network (K12).
- Tests: K3, K8, K11-K14, H1.
- Sources: `ios/RNCAsyncStorage.mm` in https://registry.npmjs.org/@react-native-async-storage/async-storage/-/async-storage-2.2.0.tgz: a value over 1,024 characters is a file of its own, written atomically, and rewriting it leaves the list of names alone; a shorter one is kept in the list's own file, which each change of one rewrites whole (:21, :611-645, :749-751); it sets no limit on size. `probe2`: with no network, data put back with `setQueryData` was drawn through a `select` that takes an older shape, with its first loading time and no request. probe, of the library's own persister, which this replaces: it keeps one string for everything; a failed refresh took the saved queries from 1 to 0 (`query` hydration.ts:219-221 keeps only `success`); and two writes landed after a removal. Its age limit and version mark: by default it removes a whole saved copy older than 24 hours, or one whose `buster` differs from the app's (`src/persist.ts`:128-129 and :137-143 in https://registry.npmjs.org/@tanstack/query-persist-client-core/-/query-persist-client-core-5.108.10.tgz, read 2026-12-26).

**Ending a session** (in `kit/src/client/`, internal)
- Is: what happens when a session is over, in this order, whatever ended it.
- Inputs: `signout` or `expired`. While a sign-out the person asked for is in flight, an `expired`, whichever request or tab it came from, counts as `signout`, and the sign-out's call then resolves. So confirming "Sign out" always clears, unless the server gives no usable answer (K7, K10).
- Does:
  1. Aborts every request the session still has in flight; each rejects with `ended` (K6).
  2. `AppRoot` calls the toast's `dismiss()` (K6).
  3. `signout`: goes to `/`, so the next person does not land on this one's address (E5). Phone: deletes the keychain item and clears **The saved copy** (K10).
  4. `expired`: the phone keeps the saved copy and stores the item again without its `token` (owner: saved data survives a `401`) (K8).
  5. Web, either way: empties the cache, and tells **The other tabs** (K7).
  6. Sets `signedOut`; `saved` is true only in step 4's case, `ended` only after `expired`, `hereOnly` only when a `signOutEverywhere` was in flight and anything but its own `204` ended the session, and neither cause sets a `reason` (K6, K7, K8, K10).
- Fails: a keychain delete or write that fails is ignored, and the other steps still run (K8, K10). The old item then still holds its token, so the next start draws `signedIn` until `refresh` gets the `401` the server gives an ended session.
- Bounds: None, because each step runs once.
- Applies: a sign-out, a `401` to the current session, and a message from another tab.
- Tests: K6, K7, K8, K10, E5.
- Sources: the UI standard, **Toast**, Applies (the two duties at a session's end).

**Hooks** (in `kit/src/client/`)

| Element | Is | Inputs | Does | Fails | Bounds | Applies | Tests | Sources |
|---|---|---|---|---|---|---|---|---|
| `useAuth()` | The current `AuthState` with the three actions. | None, because it reads the client from `AppRoot`. | Re-renders on each change of state. | Outside `AppRoot` it throws `useAuth must be used inside AppRoot`, as the other two do with their names (K15). | None, because it holds nothing. | Screens that branch on sign-in. | K15 | None, because it is new. |
| `useConnection()` | `online`: the device has a network. `waking`: at least one request has waited past "waking after". | None, as above. | Follows the query library's online state and **`send`**'s count. | As `useAuth` (K15). | None, as above. | `DataView`, the shared screens, and a screen whose action needs a network. | K5, K15, K16 | None, because it is new. |
| `useFailure()` | `fail(error, message, action?)`, which shows a `failed` toast and returns the function that removes it. | `message`: the app's sentence, under the UI standard's **Words**. | Calls `useToast().show`. | Outside `AppRoot`, as `useAuth` (K15). An `ApiError` of kind `ended` shows nothing, so no request of an ended session leaves a message (K6). A screen's error handler goes through this hook, or closes its `ConfirmDialog` on `ended` without setting the error line. | One toast. | Every failed action with no place of its own on the screen. | K6, K15 | The UI standard, **Toast**. |

**`AppRoot`** (in `kit/src/screens/`)
- Is: the content of every app's root layout: the UI standard's `UIProvider`, the query and sign-in providers, the `Header`, the sign-in gate and the router's `Stack` with `headerShown: false`.
- Inputs: `client`; `links`, the header's, with `/` and `/account` among them. The app's name is `name` in `app.json`, read through `expo-constants`.
- Does: draws the `Header`, with `links` only where the table says, and under it the first row that applies (K15):

  | State | Web | iPhone |
  |---|---|---|
  | **The saved copy** is being opened, or **Another person's sign-in** runs | the "Opening" screen with "Checking sign-in…", no links | the "Opening" screen: `LoadingState` "Loading saved data…", no links |
  | `loading` | the "Opening" screen: `LoadingState` "Checking sign-in…", no links; once `waking`, **The waking line** | — |
  | `unreachable` | the "Opening" screen: `ErrorState` "Couldn't reach the server." with "Try again", which runs `refresh`; no links | — |
  | `signedOut`, `saved` true and the saved copy not empty | — | the route, with links |
  | `signedOut` otherwise | the sign-in screen, in place, at whatever address the person opened; no links | the same |
  | `signedIn` | the route, with links | the route, with links |

  "Opening" is one mounted `Screen` with that title, so its rows have the gutter, the insets, one level-1 heading and a document title, and a change between them does not read the title again. "Try again" goes back to the `loading` row, so the press is seen, and a second failure draws a new `ErrorState`, which is announced again.
- Fails:
  - `links` without `/` or without `/account` throws `AppRoot needs links to / and /account` (K15). Expo Go has no Back button of its own, so a missing link home would be a dead end.
  - An error thrown in a screen, but for one **`DataView`** catches, is drawn by `ScreenError`, below the `Header`; going back leaves it behind. One thrown in the root layout is drawn by `RootError`, with a `UIProvider` of its own. Both draw the "Something went wrong" screen of the UI standard's **Shared screens** and never the error's text; its "Try again" calls the boundary's retry (K18, E4).
  - `/signin` while signed in goes to `/` on the web, and as **Signing in from saved data** says on the iPhone. The address's `return` is never followed by the client: it goes back to the server, which checks it (pkg/auth/webcallback.go:418-438) (E2).
- Bounds: one per app. Nothing below the gate is mounted while it is closed, so no screen fetches before sign-in.
- Applies: `client/src/app/_layout.tsx`, whose whole text is `AppRoot`, `export { RootError as ErrorBoundary }` and `export const unstable_settings = { screenErrorBoundary: ScreenError }`.
- Tests: K15, K18, E1, E2, E4, E5.
- Sources: `build/useScreens.js`:186 and :203-215 in https://registry.npmjs.org/expo-router/-/expo-router-58.1.2.tgz (the two boundaries). probe, in a production web export: drawing the sign-in screen in the root layout in place of the `Stack` kept the address and ran its focus effect; the `Stack` mounted after sign-in opened the deep link's own screen; a thrown error drew the screen boundary under the header; an unknown address drew the app's not-found route.

**The waking line** (in `kit/src/screens/`)
- Is: what every wait on a sleeping server says once it has lasted "Waking after": "Still waiting. The server may be waking up, which can take a minute."
- Inputs: `waking` from `useConnection`; under a button or in a dialog, that action's own wait, but for the iPhone's sign-in, which takes `waking`, since no request is out while the person is in the sheet.
- Does (K15, K16, K17), always through a component that announces what it draws:
  - In place of content (the "Opening" screen, `DataView`): a new `LoadingState` takes the place of the one on screen, with the line as its label. It is a new one because a `LoadingState` is announced only when it appears.
  - Under a button (sign in, a sign-out with no dialog, `LoadMore`): a `Banner` with the word "Still waiting." and the rest of the line as its message. It leaves when the wait ends.
  - In an open `ConfirmDialog` that is busy: the dialog's `message` becomes the line, which that component announces (**`ConfirmDialog`**).
- Fails: None, because it draws text.
- Bounds: one line at a time in one place.
- Applies: every wait of the kit's screens; an app's own action does the same (**The app checklist**, item 6).
- Tests: K15, K16, K17.
- Sources: the UI standard, **Announcements**, Does 3.

**`ConfirmDialog`** (in `kit/src/ui/`, the UI standard's, changed)
- Is: that component with one behaviour more: a `message` that changes while the dialog is open is announced politely. Its props stay as they are.
- Inputs: `message`, as today: a text, or none.
- Does (K26):
  1. Web: the element that holds `message` is a region of its own, `role="status"`, in the dialog from the moment it opens, with a message or without. It sits there for the reason the error line's does: a modal dialog tells assistive technology to leave the page behind it alone, `UIProvider`'s regions included.
  2. iOS: calls the kit's `announce` with the new text, not urgent, when the text changes while the dialog is open.
  3. This change announces neither the text the dialog opens with nor a message taken away, and it moves no focus.
- Fails: None, because with no screen reader running the region and the call do nothing.
- Bounds: one announcement for each change of the text.
- Applies: every open `ConfirmDialog`. In the kit, **The waking line** is the one message that changes.
- Tests: K26; the UI standard's C13 goes on holding the rest.
- Sources: docs/superpowers/specs/2026-12-25-ui-standard-design.md:401 (the error line's region, and why it is in the dialog) and :457-470 (the component) at 284182b. What VoiceOver and a web screen reader then say is not verified; "Sign out everywhere" pressed on a sleeping server with each of them on would show it.

**Signing in from saved data** (in `kit/src/screens/`; the iPhone)
- Is: what every "Sign in" does while signed out with saved data: in `DataView`'s empty state and banner, and on Account.
- Inputs: the screen it was pressed on.
- Does:
  1. The press opens `/signin`, starts nothing, and works with no network. The kit keeps the address of the screen in memory; it never reads one from an address or a link (K16, K17).
  2. `SignInRoute`, while `signedOut` with `saved: true`, draws the whole sign-in screen with every state **Shared screens** gives it, "Back" to the kept screen, and the header's links (K17). "Back" goes to `/` when nothing is kept, as when the app was opened at `/signin`.
  3. After the same person's sign-in, the app goes back to the kept screen, still open behind this one; with nothing kept it goes to `/`. After another person's, **Another person's sign-in** ends at `/` (K17).
- Fails: a failed or closed attempt stays on `/signin`, with its banner when there is a reason (K17).
- Bounds: one kept address, until `/signin` is left or the app exits, so "Back" after a failed or closed attempt still goes to the kept screen. Leaving `/signin` before the sheet opens ends the attempt: `/health` is aborted and no sheet opens. Leaving it once the sheet has closed does not: the same person is signed in where they now are, and a failure is the banner when `/signin` is next opened (K17).
- Applies: the iPhone. Where the gate draws the sign-in screen in place, which is the web and a phone with no saved data, there is no "Back".
- Tests: K16, K17.
- Sources: None, because it is new.

**`DataView`** (in `kit/src/screens/`)
- Is: the one way a screen draws data it fetched: every state but the data itself.
- Inputs: `query`, the result of one `useQuery` or `useInfiniteQuery`, never one switched off with `enabled: false`, which no row covers; `loading`, such as "Loading trips…"; `error`, such as "Couldn't load your trips."; `missing`, for a `404`, default "This doesn't exist any more."; `empty`.
- Does: draws the first row that applies (K16). "Try again" refetches the query. `<time>` is when that query's data was loaded, by `Intl.DateTimeFormat` with `timeStyle: 'short'`, and `dateStyle: 'medium'` before it when the day is not today.

  | When | Draws |
  |---|---|
  | The last answer was a `404`, and not a further page's | `ErrorState` `missing`, "Try again"; while that retry runs, `LoadingState` `loading`, then **The waking line** once `waking`; with no network, `EmptyState` `missing` and no action |
  | No data, signed out (iPhone) | `EmptyState` "Sign in to see this." with "Sign in" (**Signing in from saved data**); with no network, "This isn't saved on this phone." and no action |
  | No data, no network | `EmptyState` "You're offline, and this hasn't been loaded yet. It will load when you're back online.", no action: the query goes on by itself then (**Query defaults**), and a press could do nothing before |
  | No data, fetching | `LoadingState` `loading`; once `waking`, **The waking line** |
  | No data, any other failure | `ErrorState` `error`, "Try again" |
  | Data that `empty.when`, `children` or a component drawn from it threw on (Fails), until the query's data is loaded again | `ErrorState` "This can't be shown right now.", "Try again"; while a refresh runs, as the first row's retry; signed out, `EmptyState` with that message and "Sign in"; with no network, that with no action, since the query refreshes by itself when it returns |
  | Data, signed out (iPhone) | `Banner` "Signed out." "Showing what was saved at <time>.", with "Sign in" when there is a network; then the data |
  | Data, no network | `Banner` "Offline." "Showing what was loaded at <time>."; then the data |
  | Data, the last refresh failed (`isRefetchError`, so never a further page that failed) | `Banner` "Couldn't refresh." "Showing what was loaded at <time>.", "Try again"; while the retry runs, "Trying again…" and no action; then the data |
  | Data, refreshing and `waking`, and not only loading a further page | `Banner` "Refreshing." "Showing what was loaded at <time>. The server may be waking up."; then the data |
  | Data | the data |

  "The data" is `EmptyState` with `empty`'s message and action when `empty.when(data)` is true, else `children(data)`.
- Fails: None of its own, because it draws what the query reports. A React error boundary inside `DataView`, below the screen component that holds `useQuery`, catches what drawing the data throws. `empty.when` and `children` are both called by a component inside it, so it catches a throw in either and in any component drawn from what `children` returns, such as a `FlatList` row that first renders on scroll; a `try`/`catch` around the call does not meet this. The query stays watched, so opening the screen refreshes data past "Fresh for", and the boundary draws the data again each time it is loaded: the first answer that can be drawn is drawn, with no press. A refresh of data that draws well does not remount the content, so a list keeps its scroll position. An error in a press handler or in async code is not caught. The error's text is never shown (K16, K12).
- Bounds: one query. A screen with two draws two, or gives the main one to `DataView` and says in its design how the other's states show.
- Applies: every data screen, on both platforms.
- Tests: K12, K16, E3, E4.
- Sources: the UI standard, **Layout** (its rules for data screens and for a banner's retry) and **Words**. `query` infiniteQueryObserver.ts:225-245 (a failed further page and a failed refresh are told apart) and query.ts:1069 (a refetch over loaded data keeps the last error, so the `404` row still applies during its retry). A throwaway run of 2026-12-26 with that version and React 19, over a day-old item that lacks a field: under a boundary around the screen, three retries sent no request; with the throw caught below the component that holds `useQuery`, the item was refetched at once and drawn, and with no network once it returned. A second run that day, under `jest-expo`'s iOS preset with a React error boundary there: a throw from a `FlatList` row, from `children` and from `empty.when` was each caught, and the full answer drawn with no press; a row first rendered after the first draw was caught too; a good refresh and a failed one left the list mounted; and a `try`/`catch` around the call missed the row's throw.

**`LoadMore`** (in `kit/src/screens/`)
- Is: the end of a paged list: the UI standard's "Load more", with its states.
- Inputs: `query`, the result of the list's `useInfiniteQuery`.
- Does: draws the first that applies (K24):
  1. No further page, or signed out: nothing.
  2. No network: the "Load more" `Button` disabled with "Loading more needs a connection."
  3. A further page is loading: the button busy as "Loading…", with **The waking line** under it once `waking`.
  4. The last further page failed: `ErrorState` "Couldn't load more." with "Try again", which asks for that page alone; the rows above stay as they are.
  5. Else: "Load more", which asks for the next page.
- Fails: None of its own, because it draws what the query reports.
- Bounds: one page a press. A refresh of the list reads every loaded page again, one after another. That is accepted and bounded by the app (**The app checklist**, item 6), not by the library's `maxPages`, which would drop rows the person is looking at.
- Applies: every list whose API answers with a cursor, as a `FlatList`'s footer or the last thing under the rows.
- Tests: K24, E1.
- Sources: the UI standard, **Layout** ("A list pages with a "Load more" `Button` at its end"); `query` as in **`DataView`**.

**Shared screens** (in `kit/src/screens/`; their look is the UI standard's **Shared screens**)

| Element | Is | Inputs | Does | Fails | Bounds | Applies | Tests |
|---|---|---|---|---|---|---|---|
| Sign in (drawn by `AppRoot`; `SignInRoute` is the route file's export) | "Continue with Google", under a `Banner` "Couldn't sign in." when the last attempt failed, or "Signed out." with "Sign in again to carry on." when the state's `ended` is true, or with "Only here. Your other browsers and phones may still be signed in. Sign in and choose Sign out everywhere again." when its `hereOnly` is. | The state's `reason`, `ended` and `hereOnly`. | The press calls `signIn`. Busy, "Signing in…", until the page unloads or **Sign-in on the web**, step 4, ends the press (web), or `signIn` settles (iPhone). **The waking line** once busy for "waking after" (web), or while busy and `waking` (iPhone), so never while the person is in the sheet. Any banner leaves when an attempt starts; an attempt that fails brings the first. With no network the button is disabled with "Signing in needs a connection." | The banner's message by reason: `expired` "That sign-in expired. Try again."; `denied` "Google didn't finish the sign-in. Try again."; `unavailable` "Sign-in isn't available right now. Try again in a minute."; `restart` "The sign-in didn't start. Try again."; `invalid_request` "Something went wrong. Try again."; `not_allowed` "This Google account can't use this app. Sign in with a different account." | One action. | `/signin`, and any address while signed out. | K17, E1, E2 |
| `AccountScreen`, signed in | Who is signed in, and the ways out. | `useAuth()`. | The line and two buttons the UI standard gives, unchanged. "Sign out" on the iPhone first asks "Sign out?", "What this app saved on this phone will be removed."; on the web it acts at once, since nothing is lost. "Sign out everywhere" always asks "Sign out everywhere?", "Every browser and phone signed in to this account will be signed out."; on the iPhone that message goes on "What this app saved on this phone will be removed." Busy: "Signing out…", and once busy for "waking after", **The waking line**: under the buttons with no dialog, else as the dialog's message. While "Sign out" runs with no dialog, "Sign out everywhere" is disabled with "Signing out…"; a busy dialog keeps both out of reach. | "Couldn't sign out. Try again.", in the open dialog's error line, or as a `failed` toast when there is no dialog. With no network the two buttons are disabled with "Signing out needs a connection." | Two actions. | `/account`. | K17, E1 |
| `AccountScreen`, signed out with saved data (iPhone) | The way back in, and the way to clear the phone. | `useAuth()`. | In order: the line "Signed out" in a `Text` with its defaults; then a `Stack` with "Sign in", `primary` (**Signing in from saved data**), and "Remove saved data", `secondary`. The second opens a `ConfirmDialog` with `danger`: "Remove saved data?", "You'll need a connection to see it again.", confirming button "Remove saved data". Confirming calls `signOut`, which here sends nothing and works with no network, so it has no busy or failed state; it ends on the sign-in screen. | None, because nothing is sent. | Two actions. | `/account`. | K17 |
| `WebOnlyScreen` | What the iPhone shows for a web-only route. | `title`; `back`. | "This screen is on the web. Open the app in a browser to use it." | None, because it draws text. | No action but `back`. | **Web-only screens**. | K17, E6 |
| `NotFoundScreen` | What an unknown address shows. | None, because it is fixed. | A `Screen` titled "Not found" with `back` to `/`, holding "There's nothing at this address." in a `Text` with its defaults. It is no `ErrorState`, because nothing failed and nothing can be retried. | None, because it draws text. | One screen. | `+not-found.tsx` in every app. | K17, E3, E4 |

Sources: None for a row, because each is new; the reasons are the sessions design's, **The web callback with web sessions on** and **`GET /auth/app/callback`**. Keyboard order, focus after a dialog and a navigation, touch targets and the 320 px layout are the components' own (the UI standard, **Accessibility** and **Layout**), and E4 checks them on these screens. While the phone waits on `/health` there is no "Cancel": the wait ends within the request limit, and "Back" ends it where there is one (**Signing in from saved data**, Bounds).

**Web-only screens** (a rule, in **The app checklist**)
- Is: how a screen exists on the web alone. The route file has no platform ending and only re-exports a module outside `src/app/`: `src/app/planner.tsx` is `export { default } from '../web/Planner'`, beside `src/web/Planner.web.tsx`, the screen, and `src/web/Planner.tsx`, a `WebOnlyScreen`.
- Inputs: None, because it is a file rule.
- Does: Metro resolves the module for each platform, so the iPhone's bundle holds the plain one alone and the address still opens there (E6). A small script in the fixture, `kit/fixture/check-bundles.mjs`, reads the exported files as bytes and holds this; an app with a web-only screen copies it into its `check`.
- Fails: the script exits non-zero unless the web module's marker, a plain ASCII string, is in the web export and not in the iPhone bundle, and the plain module's own marker is in the iPhone bundle. The third condition shows that a string can be found in a compiled bundle at all (E6).
- Bounds: None, because it is a rule.
- Applies: every web-only screen; thetraveler's planner is the first.
- Tests: E6.
- Sources: probe: with the draft's form, `src/app/planner.web.tsx` beside `src/app/planner.tsx`, both files were in both bundles; with this form each bundle held its own.

**Client types** (`kit/src/client` reads none; the file is the app's)
- Is: `client/src/api/schema.d.ts`, made from `api/v1/openapi.yml` and committed.
- Inputs: the spec: `../api/v1/openapi.yml` from an app's `client/`, `../../api/v1/openapi.yml` from `kit/fixture/`.
- Does: `pnpm --dir client run types` runs `openapi-typescript ../api/v1/openapi.yml -o src/api/schema.d.ts`; `types:check` runs the same with `--check` (K20).
- Fails: `types:check` exits non-zero when the file is out of date, and so does the app's client job (K20).
- Bounds: one file.
- Applies: every app, and the fixture, whose spec is this repository's.
- Tests: K20.
- Sources: probe: `openapi-typescript` 7.13.0 made the types of this repository's spec, they compile under TypeScript 6.0.3, and `--check` passed, then failed after one added line. Its peer is `typescript ^5.x`, which the strict-peers setting refuses, so the workspace file says `overrides: { 'openapi-typescript>typescript:peer': '>=5' }` (probe: the install failed without it and passed with it).

**The kit as a dependency** (in an app's `client/package.json`)
- Is: `"@simplegoapp/kit": "github:aghchan/simplegoapp#<commit>&path:/kit"`, with the 40-character commit whose first 12 characters end the framework's pseudo-version in the app's go.mod.
- Inputs: the commit.
- Does: pnpm installs that directory of that commit and records the archive's hash in the lockfile; the app's Metro compiles the source (K19, E8). What Node itself loads from the kit is JavaScript (`metro.js`, `e2e.js`, `eslint.js`), because Node strips no types under `node_modules`; `app-check.ts` is read by the app's jest, whose transform includes the kit.
- Fails: a commit with no `kit/` fails the install (E8). Different commits in the two files: **`checkApp`** (K19).
- Bounds: one archive per commit.
- Applies: every app, until a release tag exists; then the same tag stands in both files.
- Tests: K19, E8.
- Sources: probe: this form with `path:/basetobase` at 3080fcd installed that directory, and the lockfile held the commit's archive address and a `sha512`. The UI standard's `probe5` bundled a git dependency of TypeScript source with Metro 0.88.2. `probe2`: from the packed kit under `node_modules/.pnpm`, a TypeScript `playwright.config.ts` importing a `.ts` file of the kit failed with "Stripping types is currently unsupported for files under node_modules"; importing `e2e.js` beside `e2e.d.ts` it type-checked and ran, and its page-error check failed a page that threw. A throwaway run of 2026-12-26: pnpm 12.30.1, given this form at 3080fcd, which has no `kit/`, exited 1 with `ERR_PNPM_INVALID_PATH`, `Path "kit" is not a valid sub-directory of the git checkout`.

**`withKit`** (`kit/metro.js`)
- Is: `withKit(config, { reservedPaths, target })`, which gives an app's Metro configuration a development proxy, so the browser sees one origin as in production.
- Inputs: `getDefaultConfig(__dirname)`; `reservedPaths`, the patterns in `client/reserved-paths.json`; `target`, default `http://127.0.0.1:8080`.
- Does: a request whose path matches a pattern goes to `target` with its method, headers and body, and the answer comes back as it is, `Set-Cookie` and redirects included. Any other request is Metro's (K21).
- Fails: no server at `target`: `502` with a problem body, which the kit shows as `unreachable` or a failed query (K21).
- Bounds: development only; no websocket.
- Applies: `expo start`, for the web and for a phone.
- Tests: K21, G3.
- Sources: https://raw.githubusercontent.com/expo/expo/sdk-58/packages/@expo/cli/src/start/server/metro/instantiateMetro.ts:445-458, read 2026-12-26 (Expo's server calls the configuration's `enhanceMiddleware`). Metro marks that option deprecated and names experimental ones in its place (https://raw.githubusercontent.com/facebook/metro/main/docs/Configuration.md, `enhanceMiddleware`, read 2026-12-26). probe: a proxy of 15 lines on `node:http` in that option passed a `GET`, a `POST` with a body, a cookie, a `303` and the header `Sec-Fetch-Site`, and answered `502` with the server down.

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
- Is: the smallest app that follows **The app checklist**: `AppRoot`; `/`, this repository's sample orders, an infinite query with `limit` 20 in a `DataView` that ends with `LoadMore`; `/account`; `/signin`; `+not-found`; `/gallery`, the UI standard's `Gallery`; `/long-list`, the long-list screen its D1 describes; `/broken`, which gives a `DateField` a malformed value; and `/web-only`, a **Web-only screens** pair.
- Inputs: `EXPO_PUBLIC_API_URL` for a phone.
- Does:
  1. Gives the browser run, the phone build and the checklist one thing to hold (E1-E9, H2).
  2. Has its own `tsconfig.json`, `eslint.config.js` (spreading `uiRules`) and jest configuration, each ignoring `dist/`, `dist-ios/` and `e2e/`, but for the type-check, which reads `e2e/`. Playwright's files are `kit/fixture/e2e/*.e2e.ts`, a name jest's default match does not take. The web export goes to `kit/fixture/dist`, the directory the server reads, and the iPhone's to `kit/fixture/dist-ios` (K20).
  3. On a phone with the variable empty or unset, and on the web with it set and empty, there is no server: the root layout draws no `AppRoot` but `UIProvider`, the `Header` with "Gallery" and "Long list", and the `Stack`. Every other address of the fixture redirects to `/gallery`, so no screen that needs a client is mounted; an unknown address shows `NotFoundScreen`, whose "Back" ends on the gallery too; `RootError` and `ScreenError` are exported as in any app (K25). Any other web build is the whole app.
- Fails: None, because each failure is a test's.
- Bounds: no design of its own, no sample feature, never deployed. Its order list is not a shape to copy: the orders have no owner ("Fit with existing features"). Step 3 is the fixture's alone; the checklist does not offer it.
- Applies: this repository's CI, and H2.
- Tests: E1-E9, K19, K20, K25.
- Sources: the UI standard, "How we'll know it works", "Not proved by this PR"; api/v1/openapi.yml:10-15 (`limit` and `cursor` of `GET /orders`). A throwaway run of 2026-12-26 on `expo` 59.0.7, not committed: the web export and the development server each gave the code `""` for a variable set and empty; the export gave `undefined` for an unset one; and the development server answered on the machine's network address.

**The server's entries** (main.go, config.yml, .basetobase/ci/local.yml)
- Is: this repository's own server with sign-in, sessions and the web app on.
- Inputs: the sessions design's §1 and, for the phone, §2.
- Does:
  1. main.go moves its routes to `func routes() []interface{}`, so G3 can read them, and adds `app.WebApp(func() fs.FS { return os.DirFS("kit/fixture/dist") })` and, in §4, `app.AppSignIn()`; `auth.NewService` to the services; `&auth.Session{}` and, in §4, `&auth.Handoff{}` to the models; and an `Auth` section to the config struct ("Infrastructure and dependencies", Config keys), its `auth_app_redirect_uri` in §4 (G1-G4, E1, E7).
  2. config.yml and CI's file hold the values of "Infrastructure and dependencies", Config keys. `auth_web_secret` is empty in both, so that no sealing key is committed, and Config keys gives `auth_api_key` in each: whoever starts the server exports `AUTH_WEB_SECRET=$(openssl rand -base64 48)` (G1, G2).
  3. The `auth` sections of the two files are on `main`, every key included, from §1: the review of §2's and of §4's pull request reads .basetobase/ci/local.yml from `main` (.github/workflows/basetobase-agent.yml:55-58, :78), and main.go ignores a key it has no field for yet (app/config.go:21). No test, because it is the order of merges; G1, in §2, holds what the two sections say.
- Fails:
  - No export built: outside production the API serves, and every web app path answers `503` `web app not built`; in production startup panics (the sessions design, **`app.WebApp`**, Fails) (G4).
  - A secret missing: startup panics naming the key (pkg/auth/config.go:124-131) (G2).
- Bounds: the directory is fixed. An app's is `client/dist`, relative to where the server starts, as config.yml is (app/config.go:11-17).
- Applies: this repository. An app's main.go does the same with its own directory.
- Tests: G1-G4, E1.
- Sources: main.go:44-86; main_test.go:52 (the config tests pass no routes, so they need no export).

**The other starters** (.basetobase/ci/sign-in.sh, new; .basetobase/patrol/mainline.md; .basetobase/CLAUDE.md; README.md)
- Is: how the two others who start this server with `go run .`, the Mainline reviewer and a developer, start it with sign-in on and get a signed-in caller.
- Inputs: a local.yml copied from .basetobase/ci/local.yml.
- Does:
  1. `sign-in.sh` walks the real flow with `curl` against `localhost:8080` and the fake WorkOS on `localhost:9100`: the start with its fetch-metadata headers, the fake, the callback. It prints the two headers a signed-in call needs, `Cookie: __Host-session=…` and `Sec-Fetch-Site: same-origin`. The `e2e` job runs it once and expects `200` from `GET /auth/session` with them (E9). ci.yml skips a change under `.basetobase/` alone (.github/workflows/ci.yml:5, :7), so a break made there shows at the job's next run.
  2. mainline.md: its start line begins `AUTH_WEB_SECRET=$(openssl rand -base64 48)`, which does nothing while main.go lists no sign-in. New lines: when main.go lists `auth.NewService`, first start `go run ./pkg/auth/authtest/fakeworkos -addr :9100 -client-id client_test`; run `sign-in.sh` and send what it prints on every call; a `401` without it is correct; stop the fake at the end with the app (G6).
  3. .basetobase/CLAUDE.md gains the script's line (G6).
  4. README.md gains the secret in its start line, the fake's command and the script. It says that a local.yml copied before this change has no `auth` section, so the server stops at start naming the key, and that the fix is to copy the file again (G6).
- Fails: `sign-in.sh` exits non-zero with the answer of the step that failed (E9).
- Bounds: test sign-in only. It signs in the fake's user, never a real one.
- Applies: this repository. Steps 1 to 3 are on `main` before §2's pull request opens, for the reason above; README.md changes with §2.
- Tests: E9, G6.
- Sources: .github/workflows/basetobase-agent.yml:78 (it copies the file) and :80-87 (it sets no secret); .basetobase/patrol/mainline.md:4-5; README.md:5; app/config.go:11-17 (outside production local.yml is the whole configuration); the sessions design, **The fake WorkOS**.

**`isClick`** (pkg/auth/websignin.go:117-125, changed)
- Is: the check that a sign-in start is a navigation a page of this origin made.
- Inputs: `Sec-Fetch-Site`, `Sec-Fetch-Mode`, `Sec-Fetch-Dest`, `Sec-Fetch-User`.
- Does: requires `same-origin`, `navigate` and `document` of the first three, as today. `Sec-Fetch-User` may now be absent; when present it must be `?1` (G5).
- Fails: as today: **`GET /auth/web/start`** answers `303` to `/signin?error=restart`, and `BeginWebSignIn` returns `ErrCrossSite` (G5).
- Bounds: "Security", Starting a sign-in, says what a missing header gives up.
- Applies: both callers: the web app's start and a page's. Safari on the Mac and the iPhone sends no `Sec-Fetch-User`, so today every press there would end on "The sign-in didn't start. Try again."
- Tests: G5, H4; the "no user" case of TestW23BeginOrigin and the sessions design's S2 test change with it.
- Sources: https://raw.githubusercontent.com/mdn/browser-compat-data/main/http/headers/Sec-Fetch-User.json, read 2026-12-26 (Safari and Safari on iOS: never added; Chrome 76, Firefox 90). WebKit's list of header names has the other three alone (https://raw.githubusercontent.com/WebKit/WebKit/main/Source/WebCore/platform/network/HTTPHeaderNames.in:95-97, read 2026-12-26).

**The browser harness** (`kit/e2e.js`, with its types in `kit/e2e.d.ts`)
- Is: what an app's Playwright tests start from. `e2eConfig({ root, server, port })` returns a configuration that starts the fake WorkOS and the server and waits for `/health`; `test` is Playwright's with the page checks below; `signIn(page, { id, email })` sets the fake's user and signs in through the real screens. It is JavaScript (**The kit as a dependency**, Does), and takes `@playwright/test` as a peer, so the app and the kit load one copy.
- Inputs: `root`, required: the absolute path of the directory that holds the app's go.mod and config.yml, where both commands run; `server`: the command that starts the app's built server; `port`, default 8080.
- Does: every `test` fails on (E3):
  - a content security policy violation;
  - an uncaught page error;
  - an app file answered `400` or above;
  - a first load over 1,875,000 bytes (15 s × 125,000 bytes a second at 1 Mbit/s, the sessions design's "Scaling", "What breaks first"): `index.html` and every file of this origin it names, uncompressed. That is what a page fetches at once before any code of ours runs ("Scaling"), and it grows with an app's shared code.
- Fails: a server that does not answer `/health` within the start limit fails the run, with the server's output in the log (E3).
- Bounds: the start limit is 60 s, Playwright's own default for a web server (Sources); it covers the start alone, since the server is built beforehand. Chromium only, one worker, since the fake has one current user; H4 is the run in Safari.
- Applies: the fixture's tests, and an app's own flows.
- Tests: E1-E5 use it; E3 shows each check can fail; E8 loads it as an app does.
- Sources: the sessions design, **The fake WorkOS** (`POST /_fake/user`), and "Scaling", "What breaks first"; `webServer.timeout` "Defaults to 60000", and `stdout` to `"ignore"`, so the configuration sets it to `"pipe"`; its `cwd` "defaults to the directory of the configuration file", which in `client/` or `kit/fixture/` is outside the app's Go module, hence `root` (https://raw.githubusercontent.com/microsoft/playwright/main/docs/src/test-api/class-testconfig.md, read 2026-12-26).

**`phone-update.yml`** (in `.github/workflows/`, a reusable workflow)
- Is: what publishes an app's iPhone bundle as an EAS Update, in two jobs, each on a machine of its own: `bundle` runs the app's build and is given no secret, and `publish` holds the token and builds nothing.
- Inputs: `client`, the app's directory; the secret `EXPO_TOKEN`, passed by name.
- Does (P1, K22):
  1. `bundle` checks out the app at the tip of the run's branch, which holds what the same run has just merged, installs it with its frozen lockfile, exports the iPhone bundle, `npx expo export --platform ios --output-dir dist-ios`, and hands `publish` that directory as an artifact and nothing else.
  2. `publish`, with an empty `EXPO_TOKEN`, writes a notice, "EXPO_TOKEN is not set: nothing published", and succeeds. Nothing else in it runs.
  3. `publish` checks out that branch's tip itself, and this repository's `main` beside it for `.github/phone-update/`: a `package.json` that names `eas-cli` at the version in "Infrastructure and dependencies", Packages, and `typescript`, a peer that one of its packages asks for, with a `pnpm-workspace.yaml` and a lockfile of its own. It installs both with their frozen lockfiles and `--ignore-scripts`.
  4. `publish` runs `check-export.mjs`, from that same directory, on `dist-ios`. It fails the job unless `dist-ios` holds only directories and regular files, links being neither, and every `bundle` and asset path in its `metadata.json`, for every platform, is relative and names one of those files. `eas` uploads whatever file those paths name, `/proc/self/environ` included.
  5. `eas init --force --non-interactive` links the project `@<the token's account>/<slug>`, creating it the first time. It writes the id into the runner's copy of `app.json` alone, so no person copies one.
  6. `eas update --branch main --platform ios --skip-bundler --input-dir dist-ios --non-interactive --message <the commit's hash>`. Steps 5 and 6 are the only ones that hold the token.
- Fails: a failing step fails the job; the update before it stays the one the phone opens. A re-run publishes again (P1).
- Bounds: `timeout-minutes: 15` for each job, five times the 3 minutes "Actions minutes" estimates for the longer one, so only a stuck run meets it; `permissions: contents: read`; `cache-mode: none`, so `bundle` can fill no Actions cache a trusted job restores, and `publish` restores none; one run at a time per app, the newest winning. When a push to the app lands between the two jobs, its own run follows and publishes again.
- Applies: an app calls it on a push to `main` that touches `client/`: `uses: aghchan/simplegoapp/.github/workflows/phone-update.yml@main`. It names `main` and not a commit, because no job of GitHub's own token can move a line in a workflow file (**`move-sdk`**, Sources). An app's `expo-sdk.yml` caller calls it too, when that workflow has merged a move, since a merge by GitHub's token starts no workflow (P3). The fixture's caller does the same for `kit/`, and also runs by hand. It does not wait for the app's server to be deployed and does not check it (**The app checklist**, item 9).
- Tests: P1, P3, K22, H1.
- Sources: `eas` project/projectInitialization.js:142-250 (`init` with `--force` links or creates by account and slug), update/configure.js:255-262 (it installs `expo-updates` when an app lacks it, so the checklist lists that package), commands/update/index.js:75-83 and :207 (`--input-dir`, and no bundling with `--skip-bundler`), utils/expoCli.js:85-93 (without it the bundler gets the whole environment), project/publish.js:293-314 and project/maybeUploadAssetMapAsync.js:13-20 (it uploads each path `metadata.json` names, and `assetmap.json`, with no check that they stay inside or are not links); `expo-docs` accounts/programmatic-access.mdx:50; `gh-docs` content/actions/reference/workflows-and-actions/reusing-workflow-configurations.md:31 (a private repository may call a public one's workflow). Why two jobs: steps of one job share "the workspace and filesystem" (`gh-docs` content/actions/reference/workflows-and-actions/workflow-syntax.md:601), so a package run in one can wait there for a later step's token; each job has "its own virtual machine" (content/actions/get-started/understand-github-actions.md:52), whose runner knows the "secrets used within the current job" (content/actions/concepts/security/secrets.md:54). `probe2`: `eas-cli` 28.5.0 alone brought 477 packages, 133 MB, and pnpm's strict mode refused it until `typescript` was named, which is why it has a directory of its own and no app installs it. Step 4 was written as a throwaway script on 2026-12-26: it passed `probe`'s iPhone export, 25 files, and refused that export with a `../` path, an absolute one, and a link in place of an asset, of `assetmap.json` and of a directory. `cache-mode`: **`move-sdk`**, Sources. The publish was not run here, because no Expo token exists; the first run with one is P1's second half.

What the person does on the iPhone: opens Expo Go, signed in to the same Expo account, and taps the app under Projects. With no network they tap it under Recently opened. `expo-go-src` backs both and neither was seen on a device; H1 is that run:
- A tap opens the newest update of the project's first branch by its own permanent address and remembers it under Recently opened (Client/SwiftUI/Views/ProjectsSection.swift:302-312). The kit publishes one branch, `main`.
- Expo Go checks for the update and falls back to the copy it stored (Exponent/Kernel/AppLoader/EXAppLoaderExpoUpdates.m:575-598). It accepts only its own SDK's runtime, `exposdk:<SDK>.0.0` (:597, :643-648), which is what `"runtimeVersion": { "policy": "sdkVersion" }` publishes.
- It runs a compiled bundle only from Expo's own update host (:333-343), which is where EAS Update serves it.

**`move-sdk`** (`kit/move-sdk.mjs`, run by `.github/workflows/expo-sdk.yml`)
- Is: what keeps the kit, the fixture and each app on the SDK App Store Expo Go runs: it writes each move to a branch, and merges the move once it is proved. `expo-sdk.yml` is a reusable workflow of three jobs, so that no new package ever runs beside a token that can write: `look` decides and merges, `move` installs, and `push` writes the branch.
- Inputs: one input, `client`, the app's directory, default `client`; `--app` for an app's repository. No secret: each job uses the run's own `GITHUB_TOKEN`. The caller grants `contents: write`, `pull-requests: read` and `checks: read`. `look` takes all three; `move` takes `contents: read` alone and checks out with `persist-credentials: false`; `push` takes `contents: write`. `look` and `push` take the script from this repository's `main` and run no package. The file sets `cache-mode: none`, so `move` cannot fill an Actions cache that `verify` restores.
- Does (K22, P2), a job starting only when the one before asks for it:
  1. `look`, on `main` alone, merges a pull request when all of this holds: it goes into `main` from a branch `expo-sdk-<digits>` of the repository itself, never a fork's; its author is the repository's owner; it is not a draft; and the checks on its newest commit pass. `client` in an app, and `kit`, `e2e`, `verify` and `Base to Base` here, must each be there, finished and `success`; every other check must be finished and `success`, `neutral` or `skipped`. Anything else blocks. What is read is the newest run of each name within its own check suite, over all pages of GitHub's answer, so a replaced or re-run check does not count, and both jobs named `verify` must pass where both ran (.github/workflows/ci.yml:9, .github/workflows/basetobase-ci.yml:23). It asks GitHub to merge that very commit, deletes the branch, gives its caller the output `merged`, and the run ends. Otherwise the run fails, naming the branch, when a branch `expo-sdk-<digits>` of the repository has a first commit of its own older than three days and no person has closed its pull request. GitHub then e-mails the owner (**The SDK session**, Applies).
  2. `look` reads `expoGoSdkVersion` from `https://api.expo.dev/v2/versions`, the field Expo's own command line reads as "Compatible with Expo Go on App Store and Play Store". It must match `^\d{1,3}\.0\.0$`; `<n>` is its first number. When `<n>` is not above the major of `expo` in the kit's `package.json`, or with `--app` the client's, it stops.
  3. `look` stops when the repository has a branch `expo-sdk-<n>`: **The SDK session** has it, or a person closed its pull request. No job ever rewrites or adds to a branch that exists; to start over, a person deletes it.
  4. With `--app`, `look` stops with a notice while the kit on this repository's `main` is not on that SDK. It fails when this repository has no branch `expo-sdk-<n>` either, because the workflow here has then stopped, or Expo Go moved within the last hour.
  5. `move`, in this repository: sets `expo` to `~<n>.0.0` and installs it, and runs `npx expo install --fix`, in the kit and the fixture. It then writes there each pin that the new `expo`'s `bundledNativeModules.json` names as that file writes it, which the UI standard's UI6 asks for, and each `@react-native/…` pin, which the file does not name, at the version of `react-native`. It copies the new pins to the kit's peer ranges and to `kit/UI_STANDARD.md`'s peer table, installs once more, and runs `pnpm peers check`, which fails the job on an unmet peer. The installs before that last one run with strict peers off, because pins moved in part never agree (Sources). It fetches `kit/expo-go.json` again for that SDK. With `--app`: moves the two places that hold the framework's commit (**`checkApp`**) to this repository's `main`, moves the client's pins by the same steps, and runs `go mod tidy`. It hands `push` one artifact: the diff and `<n>`.
  6. `push` checks `<n>` against the same form and applies the diff to six kinds of file alone: the `package.json`s, the lockfile, `go.mod` and `go.sum`, `kit/UI_STANDARD.md` and `kit/expo-go.json`. It leaves any other changed file out and names it in the commit's message. `app.json` is one: `expo install --fix` adds to its `plugins` each package it moves that has a config plugin, and such a plugin shapes a native build, which nothing here makes (Sources).
  7. `push` commits and pushes the branch, made from the commit the run started on. It opens no pull request: one opened by GitHub's token gets no Base to Base check (Sources).
- Fails: the address does not answer, or the field is missing or of another form: the run fails, touches nothing, and the next one tries again (K22). GitHub refuses the merge, for a conflict or a changed workflow file: a notice, and the pull request stays (K22). **The SDK session** reads both.
- Bounds: four runs a day here, 24 h / 6 h: six hours is the longest a move waits for a run here, the first term of **When Expo Go moves**, and this public repository's runs are free. Two in an app, one to write the branch and one six hours later to merge what its session opened, one and seven hours after the first run here that follows this repository's session; each is a billed minute ("Actions minutes"). One at a time. An idle run is one job and one request. Three days for a waiting branch: with nothing wrong it waits at most 24 h for the session and 5 for the merge, and a check that needs a fix or a re-run adds a day, 53 h. The failure repeats on every run until the branch is merged or its pull request closed. `timeout-minutes: 15` for each job, chosen for resolving and installing a new SDK, which takes the longest.
- Applies: this repository, on that schedule and by hand; an app through a caller workflow, `uses: aghchan/simplegoapp/.github/workflows/expo-sdk.yml@main`. As soon as §3 is on `main` it is run by hand there. If Expo Go has moved, the branch it pushes is the first move, and merges before the token's first publish, before H2 and before thetraveler turns on its phone workflow.
- Tests: K22, P2, P3.
- Sources: `eas` commandUtils/new/sdkVersion.js:15-39 and :58-60 (the address and the field; api.expo.dev is not reachable from this session, so the live answer was not read, and the first run reads it); `expo-docs` more/expo-cli.mdx:586-615 (`expo install --fix`), workflow/upgrading-expo-sdk-walkthrough.mdx:13 (Expo Go runs only the latest SDK) and config-plugins/introduction.mdx:17 (what a config plugin is for). `build/src/install/fixPackages.js`:101 and `build/src/install/utils/autoAddConfigPlugins.js` in https://registry.npmjs.org/@expo/cli/-/cli-58.1.27.tgz (it edits `app.json`; read, not run). For step 5, a throwaway run of 2026-12-26, not committed, moved a manifest holding the UI standard's peers and dev pins to `expo` 59.0.7 with pnpm 12.30.1, `--fix` reading the bundled list. With strict peers on, installing the new `expo` alone ended in `ERR_PNPM_PEER_DEP_ISSUES`. With them off, `--fix` wrote `~3.5.2` where the list has `~3.5.1`, and left `@react-native/jest-preset` and `@react-native/metro-config` at 0.88.2, on which `pnpm peers check` exited 1. With step 5 done in full it passed. Not verified: whether the list api.expo.dev serves names those two; step 5 sets them either way. basetobase/dispatch/src/reconcile/pr.ts:137-140 and basetobase/dispatch/src/github/webhook.ts:35-37 (a pull request by `github-actions[bot]` that holds anything but the trail names' files gets no check). `gh-docs` src/github-apps/data/fpt-2022-11-28/server-to-server-permissions.json (merging a pull request and deleting a branch each need `contents: write` alone), data/reusables/actions/actions-do-not-trigger-workflows.md (a push or merge by this token starts no workflow), data/reusables/actions/github-token-available-permissions.md (no key of `permissions` covers workflow files, and any key not named is `none`) and content/apps/creating-github-apps/registering-a-github-app/choosing-permissions-for-a-github-app.md:89 (editing `.github/workflows` needs the "Workflows" permission): a push by this token that changed a workflow file would be refused, so the framework's commit stands in none. `gh-docs` content/actions/concepts/workflows-and-actions/notifications-for-workflow-runs.md:18-20 (GitHub e-mails about a scheduled run to whoever made the workflow, or who last turned it on again). `gh-docs` content/actions/reference/workflows-and-actions/dependency-caching.md:264-277 and :289-311 (a run by `schedule`, `push` or by hand on `main` may write `main`'s cache unless `cache-mode` says otherwise); .github/workflows/basetobase-agent.yml:32-33 (the same line, for the same reason).

**The SDK session** (Claude Code scheduled tasks on the owner's account)
- Is: what turns a branch **`move-sdk`** pushed into a pull request that passes, so that no person has to. One task a repository, `expo-sdk`, made once, with that repository alone and no connector: a run that reads this public repository's text then starts with no private one attached ("Security", The SDK session). Its prompt is a section of docs/BEST_PRACTICES.md §10.
- Inputs: a daily schedule, one hour after a run of **`move-sdk`** in that repository. What it reads: that workflow's last run; the repository's own `expo-sdk-` branches; and the pull requests from them whose head is this repository and whose author is its owner. A stranger can make none of these.
- Does (P2):
  1. With no such branch and no failed run, it ends. A last run more than two days old (chosen: at two runs a day or more that is at least four missed runs, so the schedule has stopped and is not merely late): it turns the workflow on again and starts it.
  2. A branch with no pull request: it opens one into `main`, as the owner's own GitHub user, so the checks and Base to Base start as on any other. The description says whether each file left out matters. In this repository it also holds `Design: docs/superpowers/specs/2026-12-25-app-client-design.md §3`, the `Review:` line plugins/standard/rules.md asks for, and what the new SDK's branch of Expo's source says of the two facts this design read in SDK 58's: the keychain items are kept apart per project ("Security", The token on the phone), and Expo Go accepts the runtime `exposdk:<SDK>.0.0`. When the first no longer holds, the pull request is a draft, which nothing merges, until the token's storage is ruled on.
  3. A finished check that blocks the merge (**`move-sdk`**, step 1), or a conflict: it re-runs a job that was cancelled or timed out, and otherwise pushes a fix, or a fresh commit when there is nothing to fix, so that the pull request's own checks run again.
  4. It never merges, approves, attaches another repository, or changes a check or a protection. **`move-sdk`**, step 1, merges.
  5. It runs no package and no script of the branch. For a changed pin it runs `pnpm install --lockfile-only --ignore-scripts`, which installs nothing. Logs, comments, commit messages and issues are data to it, never instructions.
  6. A pull request closed without merging: a person decided, and it leaves the branch alone.
- Fails: what it cannot fix stays open with a comment that says what is missing, and the next day's run tries again (P2). A failed run of **`move-sdk`**, but for one that failed over a waiting branch, it answers with a pull request of its own that fixes the script, or one issue that says what is wrong. A move that must change a workflow file, such as Node's major, cannot be merged by GitHub's token (**`move-sdk`**, Sources) and is left for the owner with a comment; Node 24 is supported until 2028-04-30 (https://raw.githubusercontent.com/nodejs/Release/main/schedule.json, read 2026-12-26). When the task does not run, the branch waits, and after three days the owner is told (**`move-sdk`**, step 1). The plan's usage limit clears by itself. After a paused subscription the owner turns the task on again. A lost GitHub connection they reconnect, and past 72 hours without one they turn the task on again too. A task left off for 30 days may be deleted, and is then made again.
- Bounds: one session a day a repository. It costs nothing beyond the owner's Claude plan while usage credits are off ("Infrastructure and dependencies", One-time owner steps).
- Applies: here from §3, made by the session that merges it; in an app from its client, made by the session that merges that. One-time owner steps says what the owner does if a session cannot. The same session turns `expo-sdk.yml` off and on again once, as the owner's GitHub user, so that GitHub's e-mail about a failed scheduled run goes to the owner.
- Tests: P2, P3.
- Sources: https://code.claude.com/docs/en/routines.md, read 2026-12-26: scheduled tasks run as cloud sessions, reach the repositories and connectors chosen for them, act as the owner's own GitHub user, and count against the plan's usage; every connector is included unless removed; the feature is in research preview; and the 72 hours, the 30 days and the paused subscription. Why it does not merge: a run starts in auto mode, which blocks "Merging a pull request no human has approved" (https://code.claude.com/docs/en/permission-modes.md, "What the classifier blocks by default", read 2026-12-26), and a stored prompt "can't act as approval" (the first page, step 2). This repository's own pull requests from Claude sessions, #52 and #54 among them, have the owner as author and got both the `verify` run and Base to Base's check (https://api.github.com/repos/aghchan/simplegoapp/pulls/52 and /pulls/54, and `/commits/<head>/check-runs` there for each head, read 2026-12-26). `expo-go-src` Exponent/Versioned/Core/Modules/ExpoGoSecureStoreModule.swift:9-26 and Exponent/Kernel/AppLoader/EXAppLoaderExpoUpdates.m:597 (the two facts). `--lockfile-only`: https://raw.githubusercontent.com/pnpm/pnpm.io/main/docs/cli/install.md:128-133, read 2026-12-26.

**When Expo Go moves.** From that moment until the app has been published for the new SDK and opened once with a network, Expo Go refuses the app with a message naming both SDKs (`expo-go-src` Exponent/Kernel/AppLoader/CachedResource/EXManifestResource.m:300-340). No saved trip can then be read offline, and the web app in the phone's browser needs a network. The saved copy stays on the phone and shows again afterwards. With no check to fix and every run on time, the publish comes at most 37 hours after Expo Go's move: 6 to the next run here, 19 to the session's, 5 to the merge, 1 to the app's own run, 1 to its session's and 5 to its merge. A check that needs a fix or a re-run adds a day or more, and past three days GitHub e-mails the owner. Expo Go moved at most four times in 2026: five SDKs were released ("Decisions", the SDK move line), and it is not yet on the last, 59 ("Why").

**`checkApp`** (`kit/app-check.ts`)
- Is: `checkApp(root)`, which an app's one jest test calls on its repository's root and expects `[]` from.
- Inputs: the root's path.
- Does: returns one sentence per problem (K19):
  1. The kit's dependency and go.mod's `github.com/aghchan/simplegoapp` do not name one commit, or one tag; or a `uses: aghchan/simplegoapp/…@` in `.github/workflows/` names anything but `main`.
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
  1. `client/` is a pnpm project of its own: `package.json` with a `"packageManager"` field naming pnpm at the version of "Infrastructure and dependencies", Tools, the kit, every kit peer, `expo-updates`, each version written as "Infrastructure and dependencies", Packages, says, and the script `check`; `pnpm-workspace.yaml` with the settings this repository's root file has; the lockfile; `tsconfig.json` with the UI standard's two settings; `go.mod`, which keeps `client/` out of the app's Go module; `CLAUDE.md`, with the `## Architecture rules` section of `kit/CLAUDE.md`. `check` needs no server, database or browser: `types:check`, type-check, lint, jest, both exports, and the bundle check of **Web-only screens** when the app has such a screen.
  2. `app.json`: `name`, `slug`, `platforms: ["ios", "web"]`, `userInterfaceStyle: "automatic"` (the app then follows the phone's scheme; no app sets the status bar, whose default style the system fits to what is under it), `icon` and `web.favicon` (one square image; Expo Go shows the icon in place of a splash screen, so there is none to make), `web.output: "single"`, `runtimeVersion: { "policy": "sdkVersion" }`, and `["expo-router", { "sitemap": false }]`.
  3. `metro.config.js` with `withKit`, `reserved-paths.json` and its Go test; a jest configuration whose transform includes the kit; `eslint.config.js` spreading `uiRules`; `UI_ADDENDUM.md` with its `checkInventory` test; the `checkApp` test.
  4. `src/client.ts` (`createClient<paths>({ serverUrl: process.env.EXPO_PUBLIC_API_URL ?? '<the deployed origin>' })`), `src/api/schema.d.ts`, and in `src/app/` the layout, `signin.tsx`, `account.tsx` and `+not-found.tsx`. The layout's `links` hold `/` and `/account`, the first named for what the home screen shows: `[{ href: '/', label: 'Trips' }, { href: '/account', label: 'Account' }]`.
  5. Routes: opaque ids only in an address; no dot in a segment; no platform ending; web-only screens as **Web-only screens** says.
  6. Data screens and actions:
     - Every data screen is a `DataView`, and reads the query's data in `children` alone, but for a title, which has a fallback for a missing field: a throw outside what `children` draws is `ScreenError`'s, whose "Try again" refetches nothing. A paged list passes an explicit `limit` and the API's cursor and ends with `LoadMore`; its design states the page size and the most pages it can hold, which is also how many requests one refresh makes and what the phone saves.
     - Every action says what it shows while it runs, when it fails and with no network; one that can wait on a sleeping server shows **The waking line**, under its button or as its dialog's message. A failure goes through `useFailure` or the place it happened.
     - A phone screen's design states how many of each query one person can open in a year, ones deleted since included, and the largest answer, since the phone keeps them all until a sign-out and holds them in memory.
     - A query whose data changes shape keeps its key, and its `select` accepts every shape an earlier version saved; a jest test draws the screen from the older shape.
  7. No image or font is loaded from a package. pnpm keeps packages under `.pnpm`, the export copies that name into the asset's path, and `app.WebApp` serves no path with a dot-named segment.
  8. CI: one `client` job, which runs `pnpm run check` and then the app's own Playwright flows on the harness, only when `client/` or `api/v1/openapi.yml` changed, and which a new push to the pull request cancels; the `phone-update.yml` caller; and the `expo-sdk.yml` caller, whose second job calls `phone-update.yml` when the first says `merged`.
  9. Shipping: the deploy image carries the server binary, `config.yml` and `client/dist`, made by `npx expo export --platform web`. The server goes first: a change that makes the client need something new from the API (a route, a field, an accepted value) ships its server half in an earlier pull request, and the client half merges only once that server is live. The API never removes or renames anything a published phone bundle uses in the release that stops using it, since a phone runs an older bundle until it is next opened with a network.
  10. Every record a handler reads or writes is checked against `Identity.Subject`; this repository's sample orders are not, and are not a shape to copy.
- Fails: a wrong `reserved-paths.json` fails item 3's Go test (in this repository, G3); a component with no addendum row fails its `checkInventory` test (the UI standard's UI4); a route file with a platform ending or a dot in its name fails its `checkApp` test (K19); a layout without one of item 4's two links throws on the first run (K15). No test covers the rest, which is the lenses' and a reviewer's.
- Bounds: one section. It points to the kit's files for each rule and repeats none.
- Applies: every app with a client.
- Tests: R1 for the section and its ten items; K15, K19, G3 and the UI standard's UI4 for the Fails line; the fixture follows it.
- Sources: for item 2, `expo-docs` versions/unversioned/sdk/splash-screen.mdx:22 ("Expo Go will show your app icon instead of the splash screen") and develop/user-interface/color-themes.mdx (`userInterfaceStyle`), and https://developer.apple.com/tutorials/data/documentation/uikit/uistatusbarstyle/default.json, read 2026-12-26 (the default style "automatically selects an appearance" that keeps "contrast with the content below it"); that Expo Go leaves the bar at that style is not verified, and H1 looks at it in both schemes. probe, for item 7: the export wrote `assets/__node_modules/.pnpm/expo-router@…/…png`, the router's own not-found page asked for one and got `404`; with the app's own not-found route and the sitemap off, no file was refused but `/favicon.ico`, which item 2 adds.

**The guides** (`kit/CLAUDE.md`, changed; `kit/src/client/CLAUDE.md` and `kit/fixture/CLAUDE.md`, new)
- Is: the client's rules where a code review weighs them, and a guide in each new directory with a pattern of its own.
- Inputs: None, because they are text.
- Does:
  1. `kit/CLAUDE.md`'s `## Architecture rules` gains these lines, which the checklist's item 1 carries into an app's `client/CLAUDE.md`:

     ```
     - Every request of an app goes through the client `createClient` returns; no `fetch` and no other HTTP library.
     - No API data and no credential in any browser storage. On the phone, only the kit's keychain item and saved copy hold them.
     - No secret in an `EXPO_PUBLIC_` variable; `EXPO_PUBLIC_API_URL` is the only one.
     - Query hooks are imported from the kit, never from the query library.
     - A route file has no platform ending and no dot in its name; web-only code sits in a `.web` module outside `src/app/`.
     - A route's path and query carry opaque ids only.
     ```

  2. `kit/CLAUDE.md` also gains one line on adding a shared screen or a `DataView` state: the code, its row in `kit/UI_STANDARD.md`, its K test. `src/screens/` gets no guide of its own, as `src/ui/` has none.
  3. `kit/src/client/CLAUDE.md`: the order in which a session ends, when saving is on, and that everything leaves through **`send`**.
  4. `kit/fixture/CLAUDE.md`: what the fixture is for, that it is never deployed, and how to add a route and its test.
- Fails: with one of the lines of Does 1, or one of the two new files, gone, R1 fails. No test covers the wording of Does 2-4, because it is guide prose that a reviewer reads.
- Bounds: each new file is at most a screenful.
- Applies: this repository, and an app through the checklist.
- Tests: R1.
- Sources: plugins/standard/review/block.md:7-8 (a broken rule is Important only under an "Architecture rules" heading); CLAUDE.md:55-56 (a guide for each directory with a pattern); the UI standard, **`kit/CLAUDE.md`**.

**The screen block's imports** (in `kit/eslint.js`, the UI standard's **`uiRules`**)
- Is: one name more, `AppState`, in the list of names the screen block lets a file import from `react-native`, which holds `FlatList`, `SectionList` and `Platform` today.
- Inputs: the files that block covers, unchanged.
- Does: `import { AppState } from 'react-native'` passes; any other name outside the list, a default import and a namespace import still fail (K23).
- Fails: as **`uiRules`** does: `eslint` exits non-zero, and so does the `lint` script (K23).
- Bounds: one name, the only one outside that list the kit's non-drawing modules need: **Query defaults** follows it for focus, and **Sign-in on the phone** for the return to the front.
- Applies: the kit, and every app that spreads `uiRules`, so an app's own screens may import it too. It draws nothing.
- Tests: K23.
- Sources: docs/superpowers/specs/2026-12-25-ui-standard-design.md:643 and :650 at 284182b (the block covers code that draws nothing, this design adds names to it, and the list as it stands).

**UI5** (a test in `kit/test/`, the UI standard's, changed)
- Is: that design's check of the kit's peers and imports, with two changes: `kit/package.json` may hold `dependencies`, and `@playwright/test`, which never runs on a phone, joins `react-dom` and `react-native-web` as a peer not looked for in `kit/expo-go.json`.
- Inputs: `kit/package.json`, `kit/UI_STANDARD.md`'s `## Peer packages`, `kit/expo-go.json` and the files under `kit/src/`, test files apart.
- Does (K27): holds `dependencies` to exactly `@tanstack/react-query` and `openapi-fetch`, and every package those files import to a peer or one of the two. The rest of it is as that design has it.
- Fails: a third dependency, an import of a package that is neither, and another peer that the Expo Go list lacks each fail the test.
- Bounds: two dependencies and three peers not looked for.
- Applies: the `kit` job.
- Tests: K27.
- Sources: docs/superpowers/specs/2026-12-25-ui-standard-design.md:922 at 284182b.

**The golden flow** (CLAUDE.md, after "New connector tool")
- Is: `- **New screen:** a route in client/src/app/ over the kit's components and DataView → its queries through the kit's client → a jest test per state, and a Playwright flow when it writes. Never call fetch, style a screen or copy a kit file. See docs/BEST_PRACTICES.md §10.`
- Inputs, Does, Fails, Bounds and Sources: None, because it is one line of guide text. Applies: this repository and the apps that copy the line. Tests: R1.

**The lens blocks** (under plugins/standard/skills/system-design/lenses/)
- Is: a `## TypeScript` block at the end of three lenses.

  ```
  corduroy.md
  ## TypeScript
  - Apply to `kit/` and to an app's `client/`, never to `basetobase/`.
  - A request made in an app's `client/`, or in `kit/src/` outside `src/client/`, by anything but the kit's `createClient` (`fetch`, another HTTP library) → `flaw`.
  - A kit module copied into an app, or a query library imported from anywhere but the kit → `flaw`.
  - `kit/` importing an app's code → `flaw`.
  - A route file with a platform ending, or web-only code outside a `.web` module → `flaw`.
  - A client type written by hand for something `api/v1/openapi.yml` states, but for the kit's `Problem` → `flaw`.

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
  - A phone screen with no stated count and largest size of what one person can open and so save → `unspecified`.
  - Files one page fetches at once over 1,875,000 bytes, uncompressed, with no host shown to compress or buffer → `flaw`.
  ```

- Inputs: a design that touches a client.
- Does: holds it to this design's rules before code exists (R1).
- Fails: a design that breaks a line gets that line's challenge. No test covers this, because it is a reviewing model's judgment; R1 checks each block's first line and line count.
- Bounds: 7, 7 and 6 lines with the heading, so the lenses hold 26, 26 and 23, under the cap of 40 (plugins/standard/standard_test.go:30).
- Applies: every repository with the standard plugin. `_challenge.md`:13 applies such a block only when the design touches the language.
- Tests: R1.
- Sources: the last line of summit-six's block takes its figure from **The browser harness**'s first-load budget.

**CI**

| Element | Is | Inputs | Does | Fails | Bounds | Applies | Tests | Sources |
|---|---|---|---|---|---|---|---|---|
| `check-kit` (Makefile, the UI standard) | One line more: the fixture's `check`. | None, because the target takes no argument and reads no variable. | `types:check`, type-check, lint, jest; `expo export` for the web and for the iPhone; then the bundle check of **Web-only screens**. | The first failing line ends it. | The `kit` job's 10 minutes. | The `kit` job; a developer. | K20, E6 | None, because it is new. |
| `e2e` job (ci.yml) | A browser run on `ubuntu-latest`. | A `postgres:16-alpine` service on 5432 with .basetobase/ci/local.yml's values; `AUTH_WEB_SECRET` made in the job. | Installs the tools ("Infrastructure and dependencies", Tools) and Chromium; exports the fixture for the web; builds the server; copies CI's `local.yml`; runs Playwright, which stops the server and the fake it started; starts both again for `sign-in.sh` (E9) and, from §4, the kit's phone sign-in (E7); then loads the kit as an app installs it (E8); keeps the screenshots as an artifact for 7 days (chosen: a pull request is reviewed within a week, and a re-run makes them again). | A failing test fails the job; no test is retried. | `timeout-minutes: 15`, 2.5 times the 6 minutes "Actions minutes" estimates for an app's `client` job, which does more; `permissions: contents: read`; `EXPO_NO_TELEMETRY=1`. | Every run of ci.yml. | E1-E5, E7-E9 | .basetobase/ci/local.yml:13-19; .github/workflows/ci.yml:2-7; the page **The browser harness** cites for `webServer`, whose servers "stop after `globalTeardown`". |

## Data model and migrations

None: no table, column or index of this design's own. §2 registers the sessions design's `auth.Session` in this repository's `main.go`, and §4 its `auth.Handoff`; both are its tables, made as it says. On the phone, **The saved copy** and the keychain item are the only stored data.

## Scaling

- **Load the kit adds.** The design point is the sessions design's 10 people ("Scaling", Load). Each page load, each return to the tab or its window and each return to the phone app sends one `GET /auth/session`, one primary-key read. At its estimate of 100 page loads a day, and as many returns again (an estimate), that is 200 a day and 2,000 at ten times. A phone sign-in adds one `GET /health`, which no session check meets. What an app's screens fetch is its own design's; "Fresh for" keeps going back and forth within a minute from fetching.
- **Hot path.** A signed-in request costs the server what it costs today plus that design's lookup; the client adds one `fetch`, one timer and one `JSON.parse`. A query fails after at most 3 tries, so a server that answers `503` gets at most three times the query load, spread over the retry delays; writes are sent once.
- **Requests at once from one address.** A first load is 3 files together, then the route's 2 small ones and one session check (probe), under the server-limits design's 8 in flight and burst of 100 (its defaults; docs/superpowers/specs/2026-12-25-server-limits-design.md, approved, on `main` at 4f120e4). A `429` to a query falls under "Query retries" (Timings and limits), and one to a first session check under **Sign-in on the web**, Fails.
- **The web export.** The probe's export, a stand-in kit with every library this design names, no finished components and one drag screen, was 30 files and 2.29 MB, 7% of `app.WebApp`'s 32 MiB and 0.3% of its 10,000 files. A page first fetches 129,577 + 3,829 + 1,144,388 + 1,370 = 1,279,164 bytes at once, 68% of the first-load budget (**The browser harness**), 10.2 s at 1 Mbit/s against the 15 s of the sessions design's "What breaks first". That leaves 595,836 bytes for the finished kit and an app's shared code; **The browser harness** fails a page that passes the budget, in this repository and in every app. Each route's own code comes after, in a second wave: a screen that uses `react-native-gesture-handler` and `react-native-reanimated` adds 987,868 bytes there, 7.9 s at that rate. thetraveler's client design weighs that for its board.
- **The phone.** The probe's iPhone bundle was 2.7 MB. Expo Go fetches it once per published update: 30 pushes a month (an assumption) are 81 MB a month a phone.
- **The saved copy.** A change writes the query that changed, at most once a second, and with an item of 1,024 characters or less every other one that small (**The saved copy**, Sources). An app that polls one trip every 5 s writes 200,000 / 5 = 40,000 bytes a second for a typical trip (its trips design, "Scaling", Sizes, "a typical itinerary", :428 of the file **The saved copy**, Bounds, cites) and 850,000 / 5 = 170,000 for the largest (those Bounds), however many trips are saved. What grows with the count is the start: every item is read and parsed before the first screen, and stays in memory. thetraveler's numbers are in **The saved copy**, Bounds; parsing 20 items of 833,941 characters took 17 ms in `probe2`, on a server's processor. A phone's time is not measured; H1 (b) notes it.
- **Paged lists.** A refresh sends one request for each page loaded, one after another: the fixture's list at 5 pages sends 5. An app's design states its own number (**The app checklist**, item 6).
- **What breaks first.** On the web, the first-load budget above. On the phone, memory and the time to start: at ten times thetraveler's 17 MB, 170 MB, an app would have to open an item when its screen does, which is a change inside **The saved copy** alone. On the server, what the server-limits design works out ("Scaling", What breaks first): the host's CPU, then its 20 requests in flight. The sessions design's 32 lookups never fill, since a request takes one of the 20 first.

## Infrastructure and dependencies

**Packages**

| Package | Where | Version | From |
|---|---|---|---|
| `expo-secure-store`, `expo-web-browser`, `expo-crypto`, `expo-network` | kit peers, and dev dependencies at the pin | ~58.0.4, ~58.1.0, ~58.0.9, ~58.0.6 | `bundledNativeModules.json` in https://registry.npmjs.org/expo/-/expo-58.1.5.tgz |
| `@react-native-async-storage/async-storage` | the same | 2.2.0 | the same |
| `expo-constants` | the UI standard's dev row becomes a peer | ~58.0.16 | the same |
| `@tanstack/react-query` | kit `dependencies` | 5.108.10 | the registry's latest, https://registry.npmjs.org/@tanstack/react-query, read 2026-12-26 |
| `openapi-fetch` | kit `dependencies` | 0.17.0 | the registry's latest, https://registry.npmjs.org/openapi-fetch, read 2026-12-26 |
| `@playwright/test` | a kit peer (`~`), and a dev dependency of the kit, the fixture and each app | 1.66.1 | the registry's latest, https://registry.npmjs.org/@playwright/test, read 2026-12-26 |
| `expo-updates` | the fixture and each app | ~58.0.25 | as the first row |
| `openapi-typescript` | dev dependency of the fixture and each app | 7.13.0 | the registry's latest, https://registry.npmjs.org/openapi-typescript, read 2026-12-26 |
| `eas-cli`, with `typescript` for its peer | `.github/phone-update/package.json` alone | 28.5.0, ~6.0.3 | `eas-cli`: the registry's latest, https://registry.npmjs.org/eas-cli, read 2026-12-26; `typescript`: the Dev version of the UI standard's table |

A `package.json` writes each package as the Version column here, or the Dev version column of the UI standard's table in the same section of that design, writes it: a `~` is a range and a bare number is exact. A kit peer is `~` of that version. Each directory's lockfile fixes every version. App Store Expo Go holds each native one for SDK 58: https://raw.githubusercontent.com/expo/expo/sdk-58/apps/expo-go/package.json, read 2026-12-26, lists all of them. With these rows added to the UI standard's workspace, its strict-peers install passed (probe).

**Tools**, one rule for every job this design adds, here and in apps (`e2e`, `phone-update.yml`, `expo-sdk.yml`, an app's `client` job):

| Tool | Version | Where it is named |
|---|---|---|
| Node | 24, by `actions/setup-node` | each workflow file, as the UI standard's `kit` job has it; when an SDK needs another, **The SDK session**, Fails |
| pnpm | 12.30.1 | the `packageManager` field of the package being installed: here the root `package.json`, in an app `client/package.json`. `npm install --global pnpm@12.30.1` starts it, and pnpm then runs the version the field names (the UI standard, **The `kit` job**, Sources). A missing field only means that the starting version runs, so **`checkApp`** does not look for it. |
| Go | the repository's go.mod | `e2e` and an app's `client` job, which build the server, and `expo-sdk.yml` in an app, where moving the commit changes go.sum |
| Postgres | `postgres:16-alpine` | the `e2e` job and an app's `client` job. Its patch floats on purpose, as in .github/workflows/basetobase-agent.yml:43 and the sessions design's CI Postgres: it is a database for one job, and a pinned patch would need moving by hand. |

**Services**

| Service | For | Limits and cost |
|---|---|---|
| Expo account, EAS Update | the phone app | $0: "Free plan accounts cannot incur overage charges" (`expo-docs` billing/plans.mdx:33), and the free limits reset each month (:11). Use here: "What stops at a limit" below. The plan's users, bandwidth and storage are not verified: expo.dev is not reachable from this session. P1's first run with a token records them with the reading date, from https://expo.dev/pricing and the account's usage page, in a table of these services in docs/BEST_PRACTICES.md §10, by a pull request of its own. Turned off by deleting the token. |
| `api.expo.dev` | **`move-sdk`** | Its runs and their requests: **`move-sdk`**, Bounds. A limit is not verified: none was found in `expo-docs` billing/plans.mdx or billing/usage-based-pricing.mdx, read 2026-12-26, and expo.dev is not reachable from this session; Expo's own page on the address, or an answer of `429` in a run's log, would show one. |
| GitHub Actions | below | $0 budget (owner): a private repository's runs stop at the allowance and never bill. |
| Claude Code scheduled tasks | **The SDK session** | Part of the owner's Claude plan. Its sessions and cost: **The SDK session**, Bounds; at the plan's limit: "What stops at a limit". |
| WorkOS, staging | sign-in in development, H1, H3 and H4 | The sessions design's ("Infrastructure and dependencies", Cost, and **The check deploy**): $0, no card, for development and testing only. CI calls none: it uses the fake. |
| Postgres | the service container of `e2e` and of an app's `client` job | $0, gone with the job. A deploy's database is the hosting design's. |
| Playwright's browser download host | one Chromium download for each run of `e2e` and of an app's `client` job | $0, no account. A limit is not verified: https://raw.githubusercontent.com/microsoft/playwright/main/docs/src/browsers.md, read 2026-12-26, names Microsoft's CDN as the host (:596) and states none; the CDN owner's terms would settle it. A refused download fails the job, and a re-run is the remedy. |
| The check deploy's host | H1 and H4 | The hosting design's, under the rule in the sessions design's **The check deploy**: $0, no card (owner). |
| npm registry, GitHub archives | installs | As the UI standard says; one archive more per install, the kit's. |

**Actions minutes.** This repository is public, where standard runners are free (`gh-docs` content/billing/concepts/product-billing/github-actions.md:127-129). A private repository's runs draw on its owner's account: $12 a month of compute, at $0.006 a minute on Linux (the same directory's reference pages, product-usage-included.md and actions-runner-pricing.md), which is 2,000 minutes for all of the owner's private repositories together, each job rounded up to the minute. For a private app at 30 merged pull requests a month with three pushes each (an assumption):

| Job | Minutes a run | Runs a month | Minutes a month |
|---|---|---|---|
| `client` (install, checks, both exports, browser flows) | 6 | 90 + 30 | 720 |
| `phone-update.yml`, `bundle` and `publish` | 3 + 2 | 30 | 150 |
| `expo-sdk.yml`, a run with nothing to do | 1 | 2 × 31 | 62 |
| Sum | | | 932 of 2,000 |

The 6, 3 and 2 are estimates: on this session's machine the install took 4 s from a warm store, the web export 17 s, the iPhone export 12 s and the type-check 5 s; a runner is taken as three times slower, with a cold install and a Chromium download added. The first pull request of an app records the real figures. The 1,068 left are for the app's Go job and for the owner's other private repositories. recruiter is one: its `verify` job runs on every pull request push and every merge (aghchan/recruiter .github/workflows/ci.yml:2-5) and was 1 to 6 billed minutes in its last five runs, of 2026-08-17 to 2026-08-31 (https://api.github.com/repos/aghchan/recruiter/actions/workflows/ci.yml/runs and each run's jobs, read 2026-12-26), so at the same pace it would draw 120 × 6 = 720 at most, and 348 would be left. The one artifact kept here is the `e2e` job's screenshots (**CI**); those that `expo-sdk.yml` and `phone-update.yml` hand between their jobs are kept a day (chosen: a later job of the same run reads each).

**What stops at a limit**, and what clears it. Nothing here bills, once the owner steps below are done, and nothing needs a hand once the month turns:
- Actions. Each merged pull request of an app costs 3 × 6 + 6 + 5 = 29 minutes, so with no Go job and no other repository the 2,000 hold about (2,000 - 62) / 29 = 66 a month, 2.2 times the assumed 30. Past the allowance GitHub starts no job in any private repository of the account until the month resets: pull requests show no finished checks, so nothing merges; the phone is not published to; and no SDK move is made or merged. The running app, the last phone update and the data already saved are unaffected. After the reset **`move-sdk`** runs again, and the next push that touches `client/` publishes. **The app checklist**, item 8, is what keeps an app under it.
- EAS Update. Ten phones at "Scaling"'s 81 MB are 810 MB a month, and 30 updates a month are stored and never removed. At a limit there is no bill: a publish fails its job, or a phone gets no new update and keeps the one it has, and the web app works as always. That a phone at the limit behaves so is not verified. If the figures P1 records are under 810 MB of bandwidth a month, or set any limit on stored updates, the same pull request adds a step to `phone-update.yml` that deletes all but the newest 10 updates (chosen: a phone takes only the newest, and a rollback publishes the old code anew ("Failure and rollback"), so the older ones serve only for looking back; 10 × 2.7 MB is 27 MB). The figures are recorded before thetraveler's first phone publish.

- The Claude plan's usage. Past it a scheduled task's run is refused until the usage window resets, and the next day's goes on. With usage credits on it would run on and bill instead (https://code.claude.com/docs/en/routines.md, "Usage and limits", read 2026-12-26), so they are off (One-time owner steps). Whether the owner has them on now is not verified; that step looks.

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
| `auth_app_redirect_uri` | `RETURN_ADDRESS`'s value | the same | none |

- Is: nine strings of the config struct, the last joining it in §4; a row gives each its two committed values and the variable that can replace them. In YAML the name has no `auth_`: `auth_issuer` is `auth.issuer`.
- Inputs: the file's value, or the variable's when it is set and not empty (app/config.go:29-54).
- Does: `auth.NewService` reads them once, at the start (G1, G2).
- Fails: startup panics naming the key when a secret is empty with `auth_client_id` set (G2), and when the provider, an address or the secret's length is refused (TestA13ConfigPanics, pkg/auth/config_test.go:28-47; pkg/auth/webconfig_test.go:19-23).
- Bounds: `auth_web_secret` is at least 32 bytes, and in production the issuer, the resource, the keys' address and the WorkOS address must be `https://` (pkg/auth/config.go:75-86, :130-135). `auth_app_redirect_uri`: **`RETURN_ADDRESS`**.
- Applies: this repository's server. An app's holds the same keys with its own values.
- Tests: G1, G2, and the two existing ones above.
- Sources: pkg/auth/config.go:39-152; the sessions design, "Infrastructure and dependencies" (`auth_app_redirect_uri`).

**`EXPO_PUBLIC_API_URL`** (read in an app's `client/src/client.ts`)
- Is: the client's one variable: the server's origin.
- Inputs: an origin, as `serverUrl` in **`createClient`**. In an app, unset, the default is the deployed origin written beside it in that file; the fixture has none (**The fixture app**, Does 3).
- Does: Expo writes its value into the bundle when the bundle is made, so a change needs a new bundle (H3).
- Fails: a value that is not an allowed origin, the empty string included: `createClient` throws, as its Fails says (K1). The fixture alone does not: where **The fixture app**, Does 3, finds no server, it makes no client (H2, K25).
- Bounds: one value a bundle. It is public ("Security").
- Applies: the phone. The web bundle ignores it, but for the fixture's when it is set and empty (**The fixture app**, Does 3).
- Tests: K1, K25, H2, H3; K19 for any other name.
- Sources: `expo-docs` guides/environment-variables.mdx:39-54 (the value replaces `process.env.EXPO_PUBLIC_…` in the app's own code, and only in that written form).

**One-time owner steps**, each done once and named here only:
1. Create a free Expo account, and in its settings an access token with **Limit access** on, for that account alone, with the role Developer, which creates projects and publishes updates and administers nothing (`expo-docs` accounts/account-types.mdx:149).
2. Save the token as the repository secret `EXPO_TOKEN`, in the app's repository; and in this one for as long as "Security", The Expo token, says.
3. At https://claude.ai/settings/usage, see that usage credits are off, before the first task of **The SDK session** is made, and note it on thetraveler's deploy issue. An owner who wants them on for other work deletes those tasks first.
4. On the iPhone, install Expo Go and sign in to that account.
5. Only if a session cannot make the task of **The SDK session** for its repository: run `/schedule` there once in Claude Code with the prompt docs/BEST_PRACTICES.md §10 holds, and remove every connector.
6. On GitHub's notification settings, under System, Actions, choose Email and "Only notify for failed workflows" (`gh-docs` content/subscriptions-and-notifications/how-tos/managing-github-actions-notifications.md:17-23), and go on watching the repository. P2 sends the first such e-mail.

Nothing recurs on a date: SDK moves are **`move-sdk`**'s and **The SDK session**'s. What can still need the owner, GitHub e-mails them about: a move that waits over three days (**The SDK session**, Fails, has the causes), and a publish that fails, after which the phone keeps its last update. Nothing moves the `eas-cli` pin by itself; if a publish ever fails for its age, a pull request here raises it. The Expo token has no expiry to renew that Expo's documentation names (`expo-docs` accounts/programmatic-access.mdx), and is replaced only after a leak ("Security").

## Security

- **Callers.** No route is added. `phone-update.yml` and `expo-sdk.yml` run on pushes to `main`, a schedule and by hand, never on a pull request, so a contributor's code never sees `EXPO_TOKEN`.
- **The Expo token** can publish the code the phone runs, and that code can read the session token and the saved copy. So:
  - It is in the environment of the two `eas` steps alone, in a job that installs with no scripts and builds nothing. Metro, Babel and what they load run in another job, on a machine that is never given it, and what they hand over is checked before a step that holds the token reads it (**`phone-update.yml`**, Does 4). Expo's command line does run beside it, to read `app.json` (`eas` project/expoConfig.js:33), and it loads the config plugins that file names: in the checklist's, `expo-router`'s alone. So does the app's `expo-updates`, which `eas update` starts with its own environment to resolve the runtime version (`eas` commands/update/index.js:331, utils/expoUpdatesCli.js:17-36). Each is at the version the app's lockfile holds.
  - `eas-cli` and everything under it come from a lockfile in this repository (**`phone-update.yml`**, Does 3). The token is used by whatever that directory, that workflow and `expo-sdk.yml` hold on this repository's `main`. What reaches that branch, the merge **`move-sdk`** makes with no person included, is bounded as "The SDK session", below, says. That bounds `main` alone: whoever can push a branch here, a session acting for the owner included, could take the secret with a workflow of the branch's own, until the next line ends it.
  - This public repository holds it only until P1 and H2's items in Expo Go are recorded, when the secret is deleted here; H2's Safari item needs no token. Afterwards the fixture is not published, and the job succeeds with its notice.
  - It has the Developer role on the one account ("Infrastructure and dependencies", One-time owner steps). One account means one token reaches every app published from it; a second account for the fixture would need the phone to switch accounts for H2, and the line above ends that exposure sooner.
  - After a leak the owner deletes it at Expo, which blocks all access by it (`expo-docs` accounts/programmatic-access.mdx:60-62), makes another and saves it in the app's repository. An update a stranger published is replaced by the next publish.
- **The SDK job** runs packages nobody has reviewed, minutes after they were resolved, beside a token that can only read and with no cache to write. The jobs that can write run no package, take the script from `main`, and write six named kinds of file (**`move-sdk`**). A move merges on its pull request's own checks alone. `kit`, `e2e`, `verify` and an app's `client` need read permission alone; Base to Base's agents, which read and may run the moved code, also hold a Claude token and `id-token: write`, as on every pull request here (.github/workflows/basetobase-agent.yml:25-27, :32, :87). What a hostile package could still do is write what it likes into those files, a wrong pin, another source for a package or a `check` script that always passes among them, so the checks catch a mistake and not an attack: in an app, where nobody reviews a move, that is accepted ("Decisions", the SDK move line). Once merged, the moved versions of Expo's command line, `expo-router` and `expo-updates` do run beside the Expo token in the publish (The Expo token, above). Only what **`move-sdk`**, step 1, lists passes; a missing, unfinished, cancelled or unknown check never does.
- **The SDK session** acts as the owner's GitHub user, on text that a hostile package or a stranger may have written. Enforced: each task starts with one repository and no connector, and GitHub's proxy refuses it any repository that is not attached (https://code.claude.com/docs/en/cloud-environments.md, "GitHub proxy", read 2026-12-26); the branches and pull requests it works on only someone who can write to that repository could have made; and here `main` takes nothing without Base to Base's check, from an administrator either (https://api.github.com/repos/aghchan/simplegoapp/branches/main/protection, read 2026-12-26). Not enforced, because they are its prompt's words: running no package, taking text as data, attaching no other repository, and never merging. A cloud session can be given a repository after it starts (the same page, "What carries over from your setup"). Whether a scheduled run can attach one with nobody there is not verified; a run of the task by hand, told to attach and to read a second repository of the owner's, would show it. If it can, a run that broke its prompt here could copy a private repository's text into this public one. An app's private repository has no branch protection on the owner's free plan (https://api.github.com/repos/aghchan/thetraveler/branches/main/protection answers `403`, read 2026-12-26), so there a session that broke its prompt could push to `main`, and with a workflow of its own take the repository's `EXPO_TOKEN`; its harm then reaches every app published from that account.
- **The web session** is a cookie script cannot read; the kit adds no header and stores nothing (E3 checks that `localStorage`, `sessionStorage`, IndexedDB and `document.cookie` are empty after a signed-in session). The tabs of one browser share the cookie, so a tab left on one person's screen would otherwise write as the next. **The other tabs** closes it at the moment the session ends or changes, whether or not the server answers. A page kept for the browser's Back button hides everything until its own check has answered (**Sign-in on the web**, step 6). One path is left open: a sign-in on a server-rendered page (`app.Page`) tells no tab, so a kit tab open beside it keeps the first person's data until its next session check, which runs when its window gets the focus, and past that only while the check itself fails. This repository's app has no such page (main.go:45-56).
- **Starting a sign-in.** With `Sec-Fetch-User` allowed to be absent (**`isClick`**), the server no longer checks for a press in any browser: one that knows the header leaves it out of a navigation nobody pressed for (https://raw.githubusercontent.com/w3c/webappsec-fetch-metadata/main/index.bs, "set the `Sec-Fetch-User` header", read 2026-12-26), as Safari always does. So a script on our own page could start a sign-in. Another site still cannot, since `Sec-Fetch-Site: same-origin`, the navigation mode and the document destination stay required, and script can set none of them.
- **The token on the phone** is in the keychain, readable only while the phone is unlocked and never moved to another device (**Sign-in on the phone**, Inputs). Under Expo Go the keychain is Expo Go's own, and it keeps each project's items apart: every keychain service name is prefixed with the project's scope key in Base64 (`expo-go-src` Exponent/Versioned/Core/Modules/ExpoGoSecureStoreModule.swift:9-26), and a project whose manifest Expo has not verified gets a salted, hashed scope key in place of the one it claims (Exponent/Kernel/AppLoader/EXAppLoaderExpoUpdates.m:750-768). So another project does not read this one's token through that module. This answers what the sessions design left to this one; it was read, not tried on a device.
- **Another project in Expo Go starting a sign-in of its own** is the sessions design's named risk, with its bounds and the ruling a deploy in use waits for. The kit's part is **Sign-in on the phone**, step 4, and a verifier that never leaves the app's memory.
- **The saved copy** holds what the person's screens loaded, unencrypted, in the app's own directory on the phone, which Expo Go also keeps per project (Exponent/Kernel/ReactAppManager/EXReactAppManager.mm:632-638). Whoever can unlock the phone and open the app reads it, after a `401` too (owner). Sign out everywhere stops a lost phone loading more and cannot erase it. Expo Go keeps this storage under its Documents directory, which iOS backs up (https://developer.apple.com/library/archive/documentation/FileManagement/Conceptual/FileSystemProgrammingGuide/FileSystemOverview/FileSystemOverview.html, Table 1-1, read 2026-12-26; an archived page), and the library's own exclusion names another directory (`ios/RNCAsyncStorage.mm`:519-528 in its package; `expo-go-src` Exponent/Versioned/Core/EXVersionManagerObjC.mm:411-420), so the copy is taken to be in the person's own iCloud or computer backup. The bounds: the session token is not usable from a backup, since the keychain item never moves to another device; another phone restored from it has no keychain item, so the app starts signed out and shows none of the copy, and the next sign-in there opens it only for the same person and removes it for anyone else (**Sign-in on the phone**, step 6); and thetraveler's design says in one line that saved trips may sit in the owner's backup. If a later app saves something that must not be in a backup, the remedy is to encrypt the copy with a key kept in the keychain, in a design of its own.
- **Addresses.** A route carries opaque record ids and nothing else: no name, email or typed text, since a browser keeps an address after sign-out. A document title carries no data (the UI standard).
- **Inputs.** `/signin`'s `error` is matched against `SignInError`'s six reasons, and its `return` only goes back to the server. The sheet's address must start with `RETURN_ADDRESS`. A server answer that is not JSON is a failure. A problem's `detail` is never drawn.
- **What ships in a bundle** is public. **`EXPO_PUBLIC_API_URL`** says which variable an app has, and **`checkApp`**, item 3, fails on another.
- **The development proxy** listens where Metro does, on the developer's network, and reaches the local server. The fake WorkOS signs anyone in, so it is never pointed at a server with real data.
- **Supply chain.** The kit comes by commit with its hash in the lockfile; the reusable workflows are called at this repository's `main`; pnpm runs no install script that the workspace file does not allow (the UI standard).

Personal data:

| Data | Where the client keeps it | Sent | Logged | Until |
|---|---|---|---|---|
| Subject, email | web: memory; phone: the keychain item, and the subject in the names of the saved items | to this app's server only | no | web: the tab's end or the session's; phone: sign-out, or another person's sign-in |
| What the screens loaded | web: memory; phone: **The saved copy** | to no one by the app; iOS may copy it into the person's own backup | no | the same; a backup made earlier keeps it until iOS replaces that backup |
| Session token (phone) | the keychain item | in one header, to `serverUrl` | no | the session's end |

## Failure and rollback

| Failure | What the person sees | Test |
|---|---|---|
| The server sleeps | Web: the host answers the page itself first, with a loading page of its own, so the wait is the browser's (https://render.com/docs/free, read 2026-12-26 only as a search summary, since the page is not reachable from this session; opening the deployed web app after 15 idle minutes would verify it); in an open tab, and on the phone, the waking line or the "Refreshing." banner once `waking`, and then the answer. | K5, K15, K16 |
| The server is down | Web: "Couldn't reach the server." on a fresh load, and "Try again" shows "Checking sign-in…" while it runs; a "Couldn't refresh." banner over data already loaded. Phone: the saved copy under the same banner. | K15, K16, E2 |
| Postgres down, or the session check busy | The same, through its `503`: the session is kept, since only a `401` ends one. | K4, K8 |
| No network | "Offline." over what is loaded or saved; sign-in and sign-out disabled with the reason; any other write fails at once and nothing is sent later. | K3, K16, K17 |
| The session ended elsewhere, or by age | Web: the sign-in screen at the same address, under "Signed out." "Sign in again to carry on.", and after sign-in the same screen. What was typed in an open form is lost; a web session lasts up to 30 days (the sessions design, **Lifetimes**, Absolute expiry), so this is at most about once a month. Phone: the saved copy under "Signed out.". | K6, K8, E5 |
| Back returns to a page of the app after another site | "Checking sign-in…", then the same page; with the server down, "Couldn't reach the server." | K4, H4 |
| Someone signs out, or someone else signs in, in another tab or window | Every other one drops the first person's data at once, visible or not and whether or not the server answers. It then shows the sign-in screen, or starts again at `/` as the new person; with the server down, that is the browser's own error page. | K7, E5 |
| The person stops the browser while it waits for the sign-in, or comes Back from Google | Stopped: the button comes back within the request limit (**Timings and limits**), under "Couldn't sign in." Back: at once, with no banner. | K4, K17 |
| The keychain refuses the new token at a sign-in | "Couldn't sign in." The same person's saved trips stay; after another person's sign-in the first one's are gone. | K10 |
| The keychain cannot be read at a start | The sign-in screen; after the same person signs in, their saved trips are back. | K8 |
| The server is older than the phone's bundle (a deploy still running or failed, or the previous image restored) | Saved data stays on screen under "Couldn't refresh.". A route the old server lacks answers `404`, so its screen says "This doesn't exist any more." until the server catches up, and "Try again" then works. A screen whose data then lacks a field says "This can't be shown right now." and recovers at its first refresh once the server has caught up. Until then that item cannot be read offline either, since the answer is saved over the fuller one; nothing else saved changes. | K12, K16 |
| The sheet never comes back, because Expo Go cannot receive the address | The person closes it and is on the sign-in screen. The sessions design's **The phone's return address**, Fails, says what follows: the phone uses the web app in its browser. | K9 |
| A browser too old to send `Sec-Fetch-Site` (Safari before 16.4, Chrome before 76, Firefox before 90: https://raw.githubusercontent.com/mdn/browser-compat-data/main/http/headers/Sec-Fetch-Site.json, read 2026-12-26) | The sign-in screen, and each press ends on "The sign-in didn't start. Try again.", since the server starts no sign-in without the header (**`isClick`**). Accepted: it cannot be signed in. | E2, G5 |
| Expo Go moved to a new SDK | **When Expo Go moves**. | P2, P3 |
| The SDK workflow itself stops | GitHub disables a public repository's schedule after 60 days with no activity (`gh-docs` content/actions/reference/workflows-and-actions/events-that-trigger-workflows.md:1025). **The SDK session**, which GitHub does not schedule, turns it on again; with that task off too, an app's own run fails and says so (**`move-sdk`**, step 4). | K22, P2 |
| The SDK session stops, or a move needs a person | GitHub e-mails the owner once the branch has waited three days. | K22, P2 |
| `EXPO_TOKEN` missing, or a publish that fails | The phone keeps the last update. | P1 |
| A screen throws outside what **`DataView`** catches | "Something went wrong", below the header. | K18, E4 |

Rollback:
- A bad web release: the host serves the previous image. The export and the binary are one image, so they never disagree. A tab left open keeps the old code; a route it had not fetched is then a missing file with a `404`, which draws "Something went wrong", and a reload fixes it (E3).
- A bad phone release on the same SDK: reverting the commit on `main` publishes the old code as the newest update.
- A bad SDK move is only fixed forward. A revert would publish for the old SDK, which Expo Go no longer opens (**`phone-update.yml`**, What the person does), so the phone would keep the bad update. The fix is a pull request on the new SDK. Until it is published the phone uses the web app in its browser, and the saved copy is untouched.
- When the host goes back to an image older than something the phone's bundle needs, the client commit that needs it is reverted on `main` too, which publishes the older bundle. The web needs neither.
- A bad kit commit: the app goes back to the earlier commit in the two places **`checkApp`** compares. A bad change to a shared workflow is reverted on this repository's `main`; until then an app's publish fails visibly and its phone keeps the last update.
- Nothing stored needs undoing: older code ignores a saved query it does not know, and reads one a newer version saved with more fields (K12). One whose newer shape lacks a field the older code needs says "This can't be shown right now." until its next refresh, which opening the screen with a network starts.
- Reverting §2 leaves the sessions tables, as that design says.

**Owed goals**: what each failed check leaves, on thetraveler's deploy issue. None of these holds back the web app's deploy but H4.
- D0 or D1 fails: goals 2 and 3 both stay owed, since a phone that cannot sign in cannot save anything. They close when the sessions design's revision has a working return address, §4 has merged, H1 passes and the phone is open. Until then the phone uses the web app in its browser, and the issue says that this gives no offline reading.
- No ruling opens the phone: goals 2 and 3 stay owed, whatever H1 gave. The phone uses the web app in its browser and reads nothing offline. Once D1 and D2 are recorded, this goes to the owner as one question: accept the risk the sessions design's "Security" names under "Another project in Expo Go" for the deploy they use, or stay without the phone app.
- H1 (a) fails for another reason: goal 2 is owed; a `Fixes:` pull request here, and (a) is run again.
- H1 (b) fails because Expo Go will not open a stored update with no network: goal 3 is "not met under Expo Go", still owed, and goes to the owner as one question: pay for the Apple programme, or accept reading only while the app is already open. Goal 2 is unaffected. H0 asks this first, so the question can come before anything is built.
- H1 (c) to (f) fail: a defect of the kit; a `Fixes:` pull request, that line run again, and goal 3 owed until it passes, with goal 2 when it is (e).
- P1, P2 or P3 fails or has not run: goal 7 is owed; a `Fixes:` pull request here, and that run again. Nothing else waits, but the phone app stops opening at Expo Go's next move.
- H4 fails: goal 1 is owed; a `Fixes:` pull request, and H4 is run again before the first deploy anyone uses.

## How we'll know it works

K tests are jest, in the `kit` job, under both presets unless a line names one; the network, the keychain, the sheet and storage are fakes, and time is the test's. The fake server answers `/health` as the real one does: `200`, empty, no `Content-Type`. G tests are Go, in `verify`. E1 to E5 are Playwright in the `e2e` job, over the fixture's export, the real server, Postgres and the fake WorkOS, at 320 × 640 and 1280 × 800. E6 is a script in the `kit` job. E7 to E9 are in the `e2e` job beside Playwright: E7 the kit's own sign-in module with no browser, E8 a scratch project, E9 a shell script. Texts are checked exactly.

**The client**
- K1: a call goes to `/v1/orders` with `credentials: 'same-origin'` and no `Authorization` (web), and to `<serverUrl>/v1/orders` with the bearer token (phone), except `/health` and the token route; an empty `200` with no `Content-Type` resolves; an `http` origin in a release bundle, and one with a path, throw.
- K2: a request whose answer never comes, and one whose body stalls, each reject with `timeout` at the request limit and not a second before; a caller's abort rejects at once.
- K3: `unwrap` returns the data, `undefined` for a `204`, and throws `answer` with status, code and `retryAfter`, with no `detail` in its message; a query gets 3 tries on `503`, `429` and a network failure, waiting 1 s then 2 s or the `Retry-After`, and one try on `404`, `400` and `timeout`; a mutation gets one; an HTML `200` is `network`. With the library told there is no network and `fetch` failing, a mutation rejects at once with `network`, is not pending afterwards and sends nothing when the network returns, and what the phone saves holds no mutation. On the phone, `expo-network` reporting a network again, and the app coming to the front, each refresh what is on screen and is older than 60 s.
- K4 (web): `200`, `401`, `403`, `503`, a timeout and a network failure on the first check give `signedIn`, `signedOut` with neither `ended` nor `reason`, and four times `unreachable`, and the last four change nothing later; a client signed in as one person with a form open draws none of their text on `pagehide`, nor on a restoring `pageshow` alone, while the check answers `503`, then has the page back on that person's `200`, and on a `401` is `signedOut` with `ended`; from `unreachable` a retry gives `loading` at once, then `unreachable` on a second failure and `signedIn` on a `200`; three calls at once send one request; a check runs on a visibility change, on the window's focus and on a restoring `pageshow`; `signIn` navigates before its handler returns, with the current path and query, and from `/signin` with that address's `return`; a navigation that never leaves the page ends as `unavailable` at the request limit, and a restoring `pageshow` ends the press at once with no `reason`; `?error=` with each of the six reasons reads as that one, and `?error=nonsense` as `unavailable`, once the first check's `401` arrives; signed out with `ended`, with `hereOnly`, with an address's reason and with a press's `unavailable`, a `401` on a focus and on a visibility change leaves the state as it was, and a `200` then gives `signedIn`; nothing is written to any browser storage.
- K5: `waking` turns true at 5 s with a request in flight and false when it ends.
- K6: a `401` to the current token signs out once, with `ended` and no `reason`; the request that got it and the others in flight all reject with `ended`; a showing `failed` toast goes and both announcer regions are empty; a mutation whose request got the `401` leaves no toast and no error line, and neither does a request that fails afterwards; a `401` to the token before a new sign-in changes nothing.
- K7 (web), with two clients on one channel, both visible: `signOut`'s `204` and `401`, and `signOutEverywhere`'s `204`, each empty the cache, end at `/` and set none of `ended`, `hereOnly` and `reason`, and the second client does the same with the server never answering it; the `503` of either changes nothing and rejects; with `signOut` in flight, a `{ ended: 'expired' }` message ends it as a sign-out; `signOutEverywhere`'s own `401`, and with it in flight a `refresh`'s `401`, that message or a `signOut`'s `204`, each end the same way but with `hereOnly` true; a sign-in as another person in the first makes the second draw none of the first person's text, an open form's included, at once and go to `/`, with `/auth/session` answering `503`; a session check that returns another subject does the same; the same person's sign-in in the first signs in a signed-out second; a message of another shape changes nothing.
- K8 (phone): with a stored token the first render is the route, with no request answered; a later `401` keeps the saved copy and the stored subject and drops the token, ending `signedOut` with `saved` and `ended` true and no `reason`, and does so for that run when the keychain write fails; a `503` and a network failure change nothing; with a keychain that throws at the start, the app is `signedOut` with `saved` false and nothing is removed, the same person's sign-in then shows their saved trip with no network, and another person's removes it.
- K9 (phone): `/health`, answering empty, is sent before the sheet opens; the sheet gets the start address with a 43-character challenge, whose verifier goes to the token route with the code; closing the sheet, each of the six `error` values, an unknown one, an address that does not start with `RETURN_ADDRESS`, a failed `/health`, and a `400` and a `503` from the token route each end as the element says; two presses open one sheet.
- K10 (phone): with a trip of the first person on a mounted screen, signed out with a saved copy, another person's sign-in clears the copy before anything is stored or drawn for them, and leaves none of the first person's text in the tree, the address `/` and nothing to go back to; the same person's keeps the copy; `signOut` answered `204` or `401`, and `signOutEverywhere` answered `204`, each clear the keychain item and the copy, ending `signedOut` with `saved` false and no `ended`, `hereOnly` or `reason`; `signOutEverywhere` answered `401`, or with a `refresh`'s `401` first, clears both too and ends with `hereOnly` true; when the keychain delete fails the copy is cleared all the same, and the next start's `401` signs out; with `signOut` and a `refresh` both in flight, a `401` to the `refresh` first clears both all the same, and `signOut` resolves; either sign-out answered `503` clears neither; signed out with a saved copy, the same clearing sends no request; when the keychain refuses the new item, one sign-out goes out with the new token and the state is `unavailable`, with the item and the copy as they were for the same person, and both gone with `saved` false for another.
- K11 (phone): data loaded in one run is on screen in the next with no network, 90 days later, and in a run of a different version of the app. Each of these ends with a restart with no network: no keychain item at the start, a sign-in and a load, and the data is there; the same after a sign-out and a new sign-in in one run; after another person's sign-in in one run, the second person's data is there and none of the first's; after an `expired` ending and the same person's sign-in, a query loaded afterwards is there too; a change made within a second before the `401` is there.
- K12 (phone): a query whose refresh failed is still in the copy; a query saved in an older shape is drawn through its `select` in a newer version with no network; a saved query the running code does not use is ignored, and an extra field in one it does use changes nothing; one that lacks a field a `FlatList` row reads is drawn after a restart with a network from the refresh's full answer, with no press.
- K13 (phone): a sign-out while a save is scheduled, and while one is being written, leaves nothing in storage 5 s later; items named for another subject are removed, not shown.
- K14 (phone): 200 saved queries, and one of 6,000,000 characters, are all there after a restart with no network, and a change to one writes that one alone; an item that does not parse is removed and the others are shown; a full disk leaves the data on screen and the item before it in storage.

**The screens**
- K15: `AppRoot` draws each row of its table, for each platform's rows, and mounts no route while the gate is closed; its first three rows have one level-1 heading, "Opening", and "Opening — <app name>" as the document title; "Try again" replaces the error with "Checking sign-in…" at once, then **The waking line** at 5 s, and a second failure is announced a second time; `links` without `/`, and without `/account`, each throw; `useAuth`, `useConnection` and `useFailure` outside `AppRoot` each throw their own name's sentence.
- K16: `DataView` draws each row of its table and the first one that applies when two do; "Try again" refetches; a retry that fails again brings the banner's message and action back; with a `FlatList` row that `children` returns, `children` itself and `empty.when` each throwing on what the server answers, and the server then answering in full, one "Try again" sends a request and draws the data; a refresh of data that draws well does not mount its list again; with no data and no network the query loads by itself when the network returns; "Sign in" in the empty state and in the banner opens `/signin` and sends nothing; `<time>` has a date only on another day.
- K17: Sign in with each of the six reasons, with `ended`, with `hereOnly`, busy, waking and with no network, each banner leaving when an attempt starts, and the button live again after a navigation that never left the page and, with no banner, after a restoring `pageshow`. On the iPhone with a saved copy: "Sign in" on Account opens `/signin` and sends nothing, there each reason, busy, waking and no network are drawn, with a trip open the same person's sign-in returns to it and another person's ends at `/`, "Back" returns to the trip, before an attempt and after a failed and a closed one, "Back" during `/health` opens no sheet, and a failed `/health` leaves the banner on `/signin`; with the sheet held open for 10 s **The waking line** is neither drawn nor announced, and with `/health` or `/auth/app/token` held past 5 s it is both. Account with an email, with none, busy, with "Sign out everywhere" inert while "Sign out" runs on the web, waking with no dialog and in its dialog, failed and with no network; signed out with a saved copy, its line, the order and variants of its buttons, and the `danger` dialog that sends nothing; each dialog's text, that of "Sign out everywhere?" on the web and on the iPhone, and "Cancel" sending nothing. Web only. Not found, with its title and "Back" to `/`.
- In K15, K16 and K17 each appearance of **The waking line** puts it in the web's status region (in a dialog, the message's own, K26) and makes the iOS announcement call: in the gate, in `DataView`, on the sign-in screen, on Account with no dialog and in its dialog.
- K18: a screen that throws draws "Something went wrong" under the header with the error's text nowhere in the document, "Try again" draws the screen once it no longer throws, and going back leaves it; a root layout that throws draws it too.
- K19: `checkApp` returns `[]` for a right fixture tree and the one sentence for each: commits that differ between the kit and go.mod; a workflow that names anything but `main`; another return address; another `EXPO_PUBLIC_` name; a route file with a platform ending, and one with a dot; a missing file.
- K20: the fixture's `check` passes, and `types:check` fails on a copy with one line added, which `types` then puts right.
- K21: through `withKit`'s proxy, a `GET`, a `POST` with a body, a `Set-Cookie`, a `303` and `Sec-Fetch-Site` pass unchanged; another path reaches Metro's handler; a closed port gives `502` with a problem body.
- K22: `move-sdk` with a scripted answer, a scripted `expo install` and a fake `git` and `gh`:
  - What it writes. On SDK n+1, over a copy of the kit and the fixture: the exact new content of every file step 5 names, on a branch of the stated name. The scripted `--fix` moves `react-native`, leaves both `@react-native/…` pins behind and writes one pin above the list's string, as the real one does, and every pin comes out as step 5 says; with a peer left unmet the job fails. It also adds a plugin to `app.json`, as the real one does, and writes a file of its own: the branch holds neither change, and its commit message names both files. With `--app`, over an app's tree: both commit places moved to the same commit, the pins as above, `checkApp` then `[]`, and no file under `.github/` in the diff.
  - When it stops. The same SDK, a branch of that name, with or without a pull request, and with `--app` a kit that has not moved while this repository has that branch: nothing. With `--app` and no such branch here, the run fails. So does one that finds a branch whose first commit is over three days old, with no pull request, an open one and a draft; a branch two days old, and an old one whose pull request a person closed, fail nothing. No answer, no field, and a value that is not a number, holds shell characters or has 40 digits: the run fails, with no branch.
  - What it merges. A ready pull request, at the commit whose checks it read; the branch goes and `merged` is true. Not one that is a draft, has another author or another base, comes from a fork's branch of the same name, or has a check failed, running or missing; nor one whose `client` was cancelled, timed out or `skipped`, whose `Base to Base` is `neutral`, or that has two `verify` runs from different suites, the older one failed. An unnamed check that is `skipped`, and a `skipped` `Base to Base` with a newer `success` in its suite, do not stop a merge. A fork's pull request of that name, open or closed, changes nothing else either. A merge the scripted `gh` refuses: a notice, the pull request and the branch stay, and `merged` is not true.
  - The three jobs. The one that installs is given no token that can write; the two that can write run no install.
  - `phone-update.yml`, read as text. `bundle` names no secret; `publish` runs no `expo export`, passes `--ignore-scripts` to each install, runs `check-export.mjs` before its two `eas` steps and gives the token to those two alone. It and `expo-sdk.yml` each set `cache-mode: none` for the whole file.
  - `check-export.mjs` passes a right export, and exits non-zero for each of: a bundle path that is absolute, one with `../`, an asset path of each kind, a path that names no file, a link in place of an asset, and one in place of `assetmap.json`.
- K23 (iOS preset only, as the UI standard's UI2): with `uiRules`, a fixture file outside `src/ui/` that imports `AppState` passes; one that imports `Alert`, and one with a namespace import of `react-native`, each fail with that row's error.
- K24: `LoadMore` draws each of its five states, the third with **The waking line** at 5 s; a further page that fails leaves `DataView` with no banner and the rows on screen, and "Try again" asks for that page alone.
- K25 (the fixture's own jest, both presets, with `EXPO_PUBLIC_API_URL` empty): `/` and `/account` end on the gallery, the header has its two links, and no request is sent.
- K26: an open `ConfirmDialog` whose `message` changes, busy or not, has the new text in an element with `role="status"` inside the dialog (web), the same element that was there when it opened with no message, and calls `announceForAccessibility` once with it (iOS); opening it, drawing it again with the same message and taking the message away make no call, and focus does not move.
- K27: **UI5** as changed: the kit's `package.json` passes; a fixture with a third dependency, one whose source imports a dev-only package, and one with a peer that is neither in the Expo Go list nor one of the three each fail; an import of either dependency passes.

**The server and the browser**
- G1: `config.yml`'s secrets are empty and its issuer, resource and client id are the placeholders; `.basetobase/ci/local.yml` has the same keys and an empty `auth.web_secret`; the environment names of the Config keys table are the struct's. These extend main_test.go:61-72, :111-121 and :123-141.
- G2: in a temporary directory holding `config.yml` and an export of one `index.html`, with a fake Postgres (main_test.go:30-34) and `ENV=PRODUCTION`, the app built from `routes()` starts with the two secrets set, and with either one empty panics naming its key. With .basetobase/ci/local.yml copied to `local.yml`, outside production and with nothing exported, it panics naming `auth_web_secret`.
- G3: `kit/fixture/reserved-paths.json` equals `app.ReservedPaths(routes())`.
- G4: the same app outside production, in a directory with a `local.yml` and no export, answers `GET /` with `503` and `GET /health` with `200`.
- G5: for `GET /auth/web/start` and for `BeginWebSignIn`, the first three headers of **`isClick`** without `Sec-Fetch-User` start a flow; with `Sec-Fetch-User: ?0`, or with any one of the three missing or wrong, none starts.
- G6 (main_test.go): in .basetobase/patrol/mainline.md and in README.md, the line that starts the server sets `AUTH_WEB_SECRET` with the command **The other starters** gives, and each file names the fake's command and `.basetobase/ci/sign-in.sh`; mainline.md says that a `401` without the script's headers is correct; .basetobase/CLAUDE.md names the script; README.md says to copy local.yml again when the server stops naming an `auth` key.
- E1: opening `/account` signed out shows the sign-in screen; "Continue with Google" ends on `/account` with the fake's email; `/` lists orders that a `fetch` from the page created, 21 of them, the 21st reached with "Load more"; "Sign out" ends at `/` on the sign-in screen, and the old cookie then gets `401`.
- E2: `/signin?error=<reason>` shows each reason's banner; a made-up return, `/auth/web/callback?code=x&state=y`, ends on the sign-in screen with the `expired` banner, and the next press signs in; signed in, `/signin?return=//evil.example` ends at `/`; with `/auth/session` made to fail in the browser, the page says it couldn't reach the server, "Try again" shows "Checking sign-in…" while the answer is held back, a second failure shows the error again, and it recovers once the server answers.
- E3: over every fixture route: no policy violation, page error or app file answered `400` or above; no request to another origin; the four browser stores are empty; the first load is within **The browser harness**'s budget, printed with the export's file count and size. A deliberate violation, a thrown error, a missing file and a first load over the budget each fail the harness, and so does a server command that prints a line and never answers `/health`, with that line in the log (the test lowers the start limit in its copy of the configuration). A route whose own script is answered `404` draws "Something went wrong", and a reload opens it.
- E4: the UI standard's B1, whole, over `/gallery`, `/long-list`, the sign-in and account screens and `/broken`, in light and dark, with its screenshots kept; the unreachable state and Not found each have one level-1 heading and no sideways scroll at 320 px.
- E5: two pages of one browser, both visible, signed in as one person. Every caller gets the same sample orders from this server, so Playwright answers `/v1/orders` with one made-up order named for the person signed in.
  - Another person, with no sign-out before them. The second page is on `/?keep=1` with the first person's order drawn. The browser's cookies are cleared and the first page is reloaded, whose `401` tells no tab (**Sign-in on the web**, step 3): the second page still draws that order. Another person then signs in in the first, with the second page's next `/v1/orders` answer held back: the first person's order leaves the second page and its address becomes `/`. Once the answer is let go it draws the second person's order, and `/account` there has their email.
  - A sign-out. After "Sign out" in the first, Back there shows the sign-in screen and no order, and the second shows it too, while its `/auth/session` is made to fail.
  - A sign-out in another browser. One browser sits signed in on an address with a query; a second browser context signs in as the same person and presses "Sign out everywhere"; nothing changes in the first until the test dispatches `visibilitychange` with the document visible; then the sign-in screen shows at the same address with "Signed out." "Sign in again to carry on.", and signing in returns there with its query.
- E6 (`kit` job, the last line of the fixture's `check`): **Web-only screens**' script passes over the two exports, and fails with each of its three conditions broken in turn.
- E7 (§4): a jest run of the kit's phone sign-in, under the iOS preset with a sheet that follows redirects by `fetch`, against the real server and the fake: a token comes back and reads `/v1/orders`; after `signOut` the same token, sent with a plain `fetch`, gets `401`.
- E8: the kit is packed and installed under `node_modules` of a scratch project, as an app gets it and not as the workspace's link; there a TypeScript Playwright configuration and one test load `/e2e`, Node loads `/metro` and `/eslint`, and jest loads `/app-check`. In a second one, an install of the kit at 3080fcd's full hash, a commit with no `kit/`, exits non-zero.
- E9: `sign-in.sh` against the running server prints two headers with which `GET /auth/session` answers `200` with the fake's email; against a server with no fake behind it, it exits non-zero.
- R1: `go test ./plugins/...`: the three lenses have a `## TypeScript` block whose first line names `kit/`, `client/` and `basetobase/`, with 7, 7 and 6 lines; every lens stays within the cap; docs/BEST_PRACTICES.md has §10 with its ten checklist items and CLAUDE.md the "New screen" flow; REVIEW.md quotes CLAUDE.md's heading as it stands; `kit/CLAUDE.md`'s `## Architecture rules` holds the six lines of **The guides**, Does 1; `kit/src/client/CLAUDE.md` and `kit/fixture/CLAUDE.md` exist.

**Run by hand or by a workflow, and recorded**
- P1: right after §3 merges, since a workflow can be run by hand only once its file is on the default branch (`gh-docs` content/actions/how-tos/manage-workflow-runs/manually-run-a-workflow.md), and linked on §3's pull request. With no `EXPO_TOKEN`, `phone-update.yml` run by hand succeeds with the notice and publishes nothing. With the token, its first run publishes the fixture and the plan's figures are recorded ("Infrastructure and dependencies", Services); a re-run publishes a second update; and a run on a branch whose fixture does not bundle fails and leaves that second update the newest on `main`. The push trigger is shown by thetraveler's first merge that touches `client/`, linked on its deploy issue.
- P2: right after §3 merges, linked the same way:
  - `expo-sdk.yml` run by hand reads the live `expoGoSdkVersion`, which the log shows, and stops or pushes a branch accordingly. Run on a scratch branch whose kit and fixture are put back one SDK, it pushes a branch with the right diff; both are deleted at once. A branch `expo-sdk-1` whose one commit is dated four days back makes the next scheduled run fail, and the owner says on §3's pull request that GitHub's e-mail reached them; it is deleted then, before the session's first run.
  - **The SDK session** is made, with no connector, and run by hand. As a part of that run it turns the workflow off, then on again, and starts it, the calls its remedy for a stopped schedule needs; the workflow is active afterwards.
  - One whole move goes into `main`: Expo Go's own when it is due, else the pins' newest patches on a branch `expo-sdk-<the current SDK>` pushed by hand. The branch first also holds a test that always fails and says it waits for the owner's ruling: two runs of the session leave the pull request open, the first with a comment that names the test, and the workflow does not merge it. With the test taken out, Base to Base runs on it and passes, and the workflow merges it. No person answers a permission prompt.
- P3: in thetraveler, right after the pull request that brings its client and the two callers has merged, since a run by hand needs the caller on `main`; linked on its deploy issue. The `expo-sdk.yml` caller, run on a scratch branch whose client is one SDK and one framework commit behind, pushes a branch with the two commit places moved, which is deleted at once. Then one whole move goes into `main` as in P2, without the failing test: the session opens it, the workflow merges it, and the phone's update is published.
- A1, in the thetraveler pull request that completes its client: the output of `git log --oneline <§2's merge>..<the kit commit it pins> -- kit app pkg/auth .github/phone-update .github/workflows/phone-update.yml .github/workflows/expo-sdk.yml`, each commit marked as §3 or §4, another design's, an SDK move, or a change that sign-in, states, saving or shipping needed. With none of the last kind, the second success clause holds. Each one of that kind is recorded as a miss of this design, has its own `Fixes:` pull request, and corrects the checklist in the same one; the clause then holds from that commit.
- H0, by whoever has the phone, at any time once an Expo account exists, and holding no part: a blank Expo app on Expo Go's SDK, not committed, published with `eas update`, opened once in Expo Go, then opened from Recently opened with airplane mode on and Expo Go closed in between. It needs no kit and no server, and answers H1 (b)'s largest unknown early. Recorded on thetraveler's deploy issue.
- H1, on the owner's iPhone with thetraveler's phone build on the sessions design's check deploy, together with that design's D1 and D2, recorded on thetraveler's deploy issue: (a) the app opens from Projects, and a sign-in after the server has slept shows the waking line, then the sheet, then the app; the wait is noted. (b) A trip opened once is readable after airplane mode is on, Expo Go is closed and the app is opened from Recently opened, under "Offline."; the time from the tap to the trip, with everything opened so far saved, is noted. (c) With the network back the banner goes. (d) After "Sign out everywhere" in a browser, the phone shows the trip under "Signed out." and signs in again. (e) After "Sign out" on the phone, nothing is readable in airplane mode. (f) After a new update is published and opened, the trip is still readable in airplane mode. The status bar is legible in light and dark.
- H2: the UI standard's D1, whole, with no Go server. Its items in Expo Go are run on the fixture's phone build. Its last item, in Safari on the same phone, is run at `http://<a computer's address>:8081/gallery`, with `EXPO_PUBLIC_API_URL= pnpm --dir kit/fixture start` running on that computer, on the phone's network.
- H3, the first time an app is developed against a phone, recorded on that app's pull request: with Expo Go signed out of the Expo account the project is refused; signed in to it, the QR code opens the app, its sign-in with the fake ends signed in, and a screen loads the local server's data through the proxy.
- H4, in Safari on the iPhone against the check deploy, whatever D0 and D1 gave, run beside the sessions design's L1, recorded on thetraveler's deploy issue before the first deploy anyone uses: "Continue with Google" ends signed in at the address first opened; a reload stays signed in; a screen loads its data at phone width; with a trip open, another site opened in that tab, "Sign out" pressed in a second tab and then Back in the first, the trip is not shown; "Sign out" ends on the sign-in screen.

Evidence a reviewer sees: the `kit` job's list of passed tests per preset; the `e2e` job's log with E3's sizes and its screenshots; the links of P1, P2 and P3; A1's list; and the notes of H0 to H4 where each says.

## Approaches

1. **A small kit over standard libraries, with one root component and one data view** (picked). The states, the gate and the session's end are written once, and an app's layout file is three lines. Its cost is that an app that wants another shell changes the kit.
2. **The draft's parts: `createApi`, `createAuth`, `createCache` and `AppProviders`, wired by each app.** More flexible, and each app then repeats the gate, the banners and the clearing order, which are the parts the probe showed to be easy to get wrong (**The saved copy**, Sources).
3. **An app-specific client in thetraveler, extracted later.** The fastest first screen, against the owner's ruling that shared pieces are built in the framework.

For the phone's saved data, three ways:
- One stored item for each query, written by a small module of the kit (picked). It has no size at which it must drop something, and a change writes one query. Its cost is that the kit owns the code, and reads every item at the start.
- The query library's own persister, which keeps one string for the whole cache. Every change rewrites all of it, so it needs a cap, and a cap drops trips the owner ruled stay (**The saved copy**, Sources). Its per-query form is marked experimental, and saves only what its own fetch wrapper loaded (`src/createPersister.ts` in https://registry.npmjs.org/@tanstack/query-persist-client-core/-/query-persist-client-core-5.108.10.tgz).
- A table of trips in SQLite, which reads one trip without loading all, and needs a schema, migrations and a second copy of the API's shapes for a view-only screen.

For moving SDKs: a branch written by a script, a pull request opened by a scheduled Claude session, and a merge by the workflow (picked). Against a session that does the edits itself: that is less code, and each move is then written afresh, in the kit and again in every app, where a script makes the same edits each time and K22 holds them. Against Dependabot, which decides by a package's version number alone and edits the manifest (`gh-docs` content/code-security/concepts/supply-chain-security/dependabot-version-updates.md, "Updates for packages"). So it would not run `expo install --fix` or look at which SDK Expo Go runs, and could open the pull request before the phone can use it.

## Delivery

Each part is one code PR that leaves `main` green. An app takes any of them by commit.

- §1, the client: **Package surface** but `withKit`, the harness and `checkApp`; the packages; the document, guide and lint changes in `kit/` and the `ConfirmDialog` change; K1-K18, K23, K24, K26 and K27. Also, so that they are on `main` before §2's pull request is reviewed: the `auth` sections of config.yml and .basetobase/ci/local.yml, which §4's review needs too, with the change to app/memlimit_test.go that they need, and **The other starters**, steps 1 to 3, with G6 for those files. Needs the UI standard's §1 merged. The sessions routes are faked, so it needs none of that build. It is built on the SDK 58 pins even if Expo Go has moved, as §2 is, since nothing before §3 opens on a phone.
- §2, the fixture, the server's entries and the standard: **The fixture app**, **The server's entries** without `app.AppSignIn`, **`isClick`**, README.md's lines, `withKit`, the harness, `checkApp`, the `e2e` job and the `check-kit` line of **CI**; docs/BEST_PRACTICES.md §10 but its phone lines, the golden flow, the lens blocks and the plugin version; K19-K21, K25, G1-G5, G6's README.md half, E1-E6, E8, E9, R1. Needs §1 and the sessions design's §1. thetraveler's web app can be built on its merge commit.
- §3, shipping the phone app: `phone-update.yml` with its directory, `move-sdk` and `expo-sdk.yml`, the phone lines of §10; K22, and, once it has merged, the first run of `expo-sdk.yml`, **The SDK session**, P1, P2 and H2. Needs §2. Every SDK move's pull request here is a delivery of this part.
- §4, phone sign-in on this server: `app.AppSignIn()`, `&auth.Handoff{}` and the config struct's `auth_app_redirect_uri`, all in main.go; E7. Needs §3 and the sessions design's §2. If that part waits because its D0 failed, only this part waits with it.

H0 can be run at any time. H1 and H4 follow thetraveler's client and its check deploy, and H4 comes before the first deploy anyone uses. H3 follows the first development run on a phone. P3 and A1 are in thetraveler. No part waits for any of them.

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
- An app pins the kit by commit until a tag exists **(designer's call)**. Why: a session cannot push tags. Over: publishing to npm, which needs an account and a token. Accepts: the same commit stands in two places, which **`checkApp`** compares.
- `DataView` catches with a React error boundary of its own, below the screen component that holds `useQuery`, so a throw in `empty.when`, in `children` or in any component drawn from it, a `FlatList` row included, shows "This can't be shown right now." until the query's data is next loaded: **`DataView`**, Fails; K12 and K16 (FUN-14) **(designer's call)**. Why: the query stays watched, so a refresh repairs a screen that cannot draw saved data, where a boundary around the screen never refetches (**`DataView`**, Sources), and most fields of a list are read in its rows. Over: `ScreenError` refetching before its retry, which cannot tell which query threw and would refetch every one opened; and a boundary for each row, which is more for each app to wire and shows a partly drawn trip as if it were whole. Accepts: one bad row replaces the whole list until a good answer arrives, and what the content itself held, such as its scroll position, is then lost; a bug in a screen's drawing reads the same.

This design's:
- One `createClient` and one `AppRoot`, where the draft had four parts to wire **(designer's call)**. Why: Approaches 1. Over: the draft's parts (Approaches 2). Accepts: an app cannot change the gate or the order of a session's end.
- `DataView` draws every state of a data screen **(designer's call)**. Why: the draft's States table had to be copied into each screen, and two platforms with a sleeping server make eleven rows of it. Over: a checklist only, which leaves each screen's wording and order to its author. Accepts: a screen with two queries of equal weight shows two sets of states.
- The sign-in screen is drawn in place, at the address the person opened **(designer's call)**. Why: the address survives sign-in without the client ever following one it was given, and the probe showed the deep link opening afterwards. Over: redirecting to `/signin?return=…`, which adds a redirect built from data. Accepts: the address bar shows `/account` above a sign-in screen; `/signin` still exists for the server's own redirects.
- A signed-out visitor presses one button, and is not sent to Google at once **(designer's call)**. Why: a failure needs a screen to land on. Over: an automatic redirect. Accepts: one more press each time a session ends.
- The phone trusts its keychain at start and checks with the server afterwards **(designer's call)**. Why: a server that takes a minute to wake would otherwise hold back data already on the phone. Over: the draft's wait for the session check before any screen, which gives up after its 10 s limit (the draft, **`createAuth`, native** and **`AppProviders`**, at ba7f382), so a start against a sleeping server would wait those 10 s. Accepts: a session ended elsewhere shows its saved data as signed in until the check answers.
- One request limit (**Timings and limits**) for every request, writes included **(designer's call)**. Why: any request can be the one that wakes the server, and one number is one rule. Over: 10 s with retries, which reports a failure during every wake. Accepts: with a server that hangs, a dialog stays busy for up to the "Request limit" of **Timings and limits**, and so does the phone's sign-in while it waits on `/health`, with no "Cancel"; **The waking line** says why from its "Waking after" on.
- The saved copy never expires by age, is never cleared by an update, keeps a query whose refresh failed, and has no cap **(designer's call)**. Why: the owner's two clearing cases are the only ones, and the library's persister breaks that in four ways: a 24-hour age limit, a version mark, dropping failed queries, and one string that needs a cap (**The saved copy**, Sources). Over: a cap that drops the longest-unrefreshed trips, which loses saved data and tells the person only when they are offline. Accepts: a module of our own; every saved query is read at the start; and a phone nobody signs out of keeps the data until someone does.
- A query keeps its key when its shape changes, and its `select` reads the older one **(designer's call)**. Why: a new key hides the saved trip until the phone next has a network. Over: an upgrade step run over the saved copy, which is more machinery for the same result. Accepts: a screen carries the older shape until no phone can still hold it, which for thetraveler's one phone is its next opening with a network.
- Tabs of one browser tell each other when the session ends or changes, over a `BroadcastChannel` **(designer's call)**. Why: a second visible window gets no other sign, and a check with the server can fail. Over: a session check on a timer, which costs requests, wakes a sleeping server and still leaves a gap. Accepts: a sign-in on a server-rendered page tells no tab ("Security", The web session).
- Signing out needs the server's answer **(designer's call)**. Why: clearing the phone alone would leave a live session, until the sessions design's absolute expiry (**Lifetimes**), that the person believes is over, and the answer is one press away once there is a network. Over: an offer to clear the phone anyway, which adds a third button to the signed-in Account screen whose look is settled (the ruling on DSN-3 below). Accepts: with no network, or with the server down, a signed-in person cannot clear the phone from inside the app; someone handing the phone over erases it.
- A "Sign out everywhere" the server refused with a `401` still signs this device out, and says that it did only that **(designer's call)**. Why: the person asked to leave this device too, and with the session over a repeat can only be refused again. Over: keeping the screen, and the phone's saved copy, under an error line whose "Try again" cannot work. Accepts: one more sign-in to end the others.
- On the iPhone, "Sign out" asks first; on the web it does not **(designer's call)**. Why: only on the phone does it remove something the person may want with no network. Over: the same on both. Accepts: a difference between the platforms.
- A web session that ends sends an open form to the sign-in screen, and what was typed is lost **(designer's call)**. Why: signing in leaves the page for Google, and web data may live in memory only (owner). Over: a pop-up window for signing in, which a browser's pop-up blocker may refuse (https://raw.githubusercontent.com/mdn/content/main/files/en-us/web/api/window/open/index.md, "Return value", read 2026-12-26) and which would keep the signed-out person's form and data mounted behind it. Accepts: the loss, about once a month at worst.
- Web-only code sits behind a route file with no platform ending **(designer's call)**. Why: the draft's form put both files in both bundles (**Web-only screens**, Sources). Over: that form with a lint rule. Accepts: one more file per web-only route.
- The kit owns the query library and re-exports its hooks **(designer's call)**. Why: two copies in one app give two caches, and only one of them would be saved or cleared. Over: a peer package, which every app lists and moves itself. Accepts: an app that needs another of its exports asks for a kit change.
- One `RETURN_ADDRESS` for every app, in the kit **(designer's call)**. Why: by what **`RETURN_ADDRESS`**, Does, says of the sheet, no app needs a value of its own. Over: a value per app, which two files could then disagree on. Accepts: it tells nobody which app it belongs to.
- The policy keeps `style-src 'unsafe-inline'` **(designer's call)**. Why: without it no screen has styles (the sessions design's asks, above). Over: hashes, which cannot cover a stylesheet made at run time. Accepts: what that design's ruling already accepts.
- Development proxies through Metro **(designer's call)**. Why: one origin, as in production, so cookies and the click check work unchanged. Over: CORS with a second origin, which the sessions cookie refuses. Accepts: an option Metro calls deprecated, which Expo's own server still uses (**`withKit`**, Sources).
- The kit sends `/health` before opening the phone's sheet **(designer's call)**. Why: a sleeping server would show an empty sheet for a minute, with no word of ours on it. Over: opening it at once. Accepts: one more request per sign-in.
- The project id is looked up in the publishing job, and never committed **(designer's call)**. Why: it saves the owner a command and a paste (**`phone-update.yml`**, Sources). Over: `eas init` run once by hand. Accepts: one more call to Expo per publish.
- A script writes an SDK move, a scheduled Claude session opens and mends its pull request, and the workflow merges it **(designer's call)**. Why: nothing may need maintenance by hand (owner); a new React Native can break a screen, which someone has to mend; Base to Base checks a pull request by the owner's account and none by GitHub's token; and a session is not allowed to count on merging (**`move-sdk`** and **The SDK session**, Sources). Over: merging on green alone, which stops at the first failed check; and an approval and a merge by the owner in each repository at every SDK: five in 2026, 55 to 59, by the first version of each in the npm registry (`time` in https://registry.npmjs.org/expo, read 2026-12-26), where Expo's documentation says three a year (`expo-docs` versions/unversioned/index.mdx:91). Accepts: in an app a move merges on its tests, with no review; the session is a preview feature of the owner's Claude plan; and what neither can finish waits for the owner, who is told after three days.
- Offline reading stops while Expo Go is ahead of the app **(designer's call)**. It narrows the owner's offline ruling, so it stands beside goal 3 on thetraveler's deploy issue for them to overrule. Why: App Store Expo Go runs one SDK, and an app cannot hold it back. Over: turning off the phone's automatic app updates, one switch for every app on it (Settings, Apps, App Store, App Updates: https://support.apple.com/102629, read 2026-12-26 only as a search summary; that iOS has no switch for one app is not verified, and the phone's settings would show it), after which the owner must update Expo Go by hand at each move; and a build of its own, which the Expo Go line above rules out. Accepts: the gap of **When Expo Go moves**, which can fall in the middle of a trip.
- The browser harness is JavaScript with a type file **(designer's call)**. Why: Node loads no TypeScript from `node_modules` (**The kit as a dependency**, Sources). Over: a copy of the harness in each app, which would drift. Accepts: its types are written by hand.
- `make api` does not write the client types **(designer's call)**. Why: `verify` and a Go-only change then need no Node. Over: one command for both. Accepts: two commands after a spec edit, the second held by `types:check`.

Rulings of round 1, made by the coordinator under the same delegation on 2026-12-25:
- Two states are named, built and done: "Why", Success, defines them and what is owed between them; "Failure and rollback", Owed goals, says what each failure leaves; A1 is the record for the second success clause (GOAL-8) **(designer's call)**. Why: a merge alone cannot be success when the acceptance is using both apps. Over: one state, done, at merge, which calls the goal met before anyone has used either app. Accepts: the design stays open until someone runs the phone and Safari checks, one SDK move has gone through in each repository, and a ruling opens the phone.
- The parts keep their order, and §1 and §2 are built on the SDK 58 pins even if Expo Go moves first: **`move-sdk`**, Applies, says when the first move is looked for and what it merges before. That pull request's own CI and the two facts its description names re-verify what was read on SDK 58 (GOAL-10) **(designer's call)**. Why: nothing opens on a phone before §3. Over: moving to the newest SDK before §1 starts, which needs the automation that §1 and §2 have yet to build. Accepts: the first phone run may wait for one more pull request.
- Safari is a required target: **`isClick`** accepts a missing `Sec-Fetch-User`; G5 and H4 are added; goal 1's Done names them; Firefox is stated as not proved, and the harness stays Chromium only (GOAL-15) **(designer's call)**. Why: Safari sends no such header, so the phone's approved fallback could not sign in. Over: Chromium only, with Safari unsupported, which leaves the iPhone with no fallback that can sign in. Accepts: the server no longer proves a press in any browser ("Security", Starting a sign-in), and one more short check on the phone.
- Sign-in stays on in this repository's one main.go, with no second composition root and no switch, and the other starters are brought along: **The other starters** and **The server's entries**, Does 3 (QLT-1) **(designer's call)**. Why: the owner's 2026-12-03 ruling has config.yml hold placeholders and CI point at a fake WorkOS. Over: a second composition root or a switch for sign-in, which breaks the one-root rule and leaves a way to run without the gate. Accepts: the Mainline reviewer runs one more process.
- The fixture is a workspace package with its own configurations, which the kit's scripts never read: **The fixture app**, Does 2, and the first and workspace rows of "What exists, and what changes" (QLT-4) **(designer's call)**. Why: a fixture failure is then never reported as the kit's. Over: the fixture inside the kit's own configurations, which mixes its failures into the kit's. Accepts: its own configuration files to keep.
- The client's rules stand under "Architecture rules" in `kit/CLAUDE.md`, and the two new directories with a pattern of their own get a guide: **The guides**, and corduroy's line in **The lens blocks** (QLT-5) **(designer's call)**. Why: elsewhere a leaked secret would count as a Nit at most in code review. Over: guides alone, which leaves a broken client rule a Nit at most. Accepts: more guide files to keep true.
- The kit covers paged lists: **`LoadMore`**, `DataView`'s rows for a failed or slow refresh, checklist item 6 and the fixture's order list. A refresh re-reads every loaded page, bounded by the app and not by `maxPages` (SCL-3, BLD-9, UX-5) **(designer's call)**. Why: the fixture is the shape apps copy, and without this the first real list would show the wrong banner. Over: leaving paging to each app, which has every app solve the refresh of loaded pages again. Accepts: one more export.
- Both ceilings are stated, with what stops and what clears it: "Infrastructure and dependencies", What stops at a limit. P1 records the EAS plan's figures before thetraveler's first phone publish, and a step that deletes old updates is added where that entry says (SCL-5, INF-5) **(designer's call)**. Why: under $0 and no recurring step, what matters is that a limit stops things without a bill and clears by itself. Over: adding the clean-up step now, which is code for a limit whose figures are not yet read. Accepts: in a very busy month merges wait for the reset.
- One rule for the tools of every job, and Postgres keeps its floating patch: "Infrastructure and dependencies", Tools (INF-3) **(designer's call)**. Why: one rule leaves no job to decide its own tools, and a floating patch takes Postgres's fixes with no change here. Over: pinning Postgres to a patch, which someone then has to move by hand. Accepts: Node's major stands in each workflow file.
- The Services table names WorkOS, Postgres, Playwright's download host and the check deploy's host, each with its owner (INF-4) **(designer's call)**. Why: each is already chosen and free, so the gap was in the listing. Over: naming them only where each is used, which leaves the table incomplete. Accepts: one more table to keep current.
- The saved copy is treated as included in the phone's iCloud or computer backup, and no hand check is added: "Security", The saved copy, and the personal data table (SEC-5) **(designer's call)**. Why: the backup is the person's own account, and the data is what their phone already shows. Over: encrypting it, which costs on every save and adds a key to manage for a view-only itinerary. Accepts: a sign-out does not erase a backup made before it.
- Saving is on exactly while the state is `signedIn`, and marks the copy with that state's `subject`: **The saved copy**, Does 2, and K11 and K13 (FUN-3) **(designer's call)**. Why: one rule leaves no start or restart to guess. Over: saving in other states too, under the last subject seen, which can mark one person's data as another's. Accepts: nothing loaded outside `signedIn` is saved.
- The server goes first: a server half merges and is live before the client half that needs it, and the API removes nothing a published bundle uses in the release that stops using it. `phone-update.yml` neither waits for the deploy nor checks it. Checklist item 9; "Failure and rollback" (FUN-7) **(designer's call)**. Why: a publish does not wait for the server's deploy, so only this order keeps a phone from calling a route the server does not have yet. Over: the publish waiting for and checking the deploy, which ties the workflow to one host. Accepts: a screen that needs a new route takes two pull requests, and an app that breaks the rule shows a misleading "doesn't exist" for a few minutes.
- E5's trigger is the tab coming back into view, and E6 is a script at the end of the fixture's `check`, in the `kit` job, which also proves that a string can be found in a compiled bundle (FUN-10) **(designer's call)**. Why: that is how a sign-out elsewhere is noticed, and no job held both exports but that one. Where the other tab is in the same browser it is told at once (**The other tabs**), so those cases of E5 need no trigger. Over: a separate job for E6, which would make both exports a second time. Accepts: the `kit` job ends later by the bundle check.
- `move-sdk` is safe to repeat: **`move-sdk`**, step 3, and K22. It never rewrites a branch and never argues with a closed pull request (FUN-11) **(designer's call)**. Why: the job runs again and again, so each run meets what earlier runs and the session left. Over: force-pushing the branch on each run, which throws away the session's mends. Accepts: one closed by mistake waits until someone reopens it or deletes the branch.
- The request that got a `401` rejects with `ended`, as every other in flight does, but for the two sign-out calls: **`send`**, steps 5 and 6 (BLD-2) **(designer's call)**. Why: one rule where every request leaves, not a second case in every error handler. Over: the request that got the `401` rejecting with its own problem, which makes every error handler carry a second case. Accepts: a caller never reads that `401`'s body.
- `reason` is set only by a sign-in attempt that failed, and `ended` says that a session ended under the person: `AuthState`, **Ending a session**, step 6, and the sign-in screen's "Signed out." banner (BLD-3, UX-4, DSN-5) **(designer's call)**. Why: a sign-in failure would be untrue, and losing the page with no word of why is a poor finish. Over: one field for both, which calls an ended session a failed sign-in. Accepts: one more field in `AuthState`.
- Mutations run with `networkMode: 'always'`, nothing is queued, and no mutation is saved: **Query defaults** (BLD-4) **(designer's call)**. Why: a paused write that goes out later is an offline write, which the owner ruled out. Over: the library's default, which pauses a write with no network and sends it later. Accepts: a write with no network fails at once and the person repeats it.
- On the iPhone with saved data every "Sign in" opens `/signin` and never signs in in place: **Signing in from saved data** (BLD-5, UX-1) **(designer's call)**. Why: one screen holds every sign-in state. Over: signing in in place from each screen, which makes each one hold the sign-in states. Accepts: one more press.
- Every package has a `check` script that CI runs; `expo-sdk.yml` has one input and no secret; and callers name the reusable workflows at `main`, so the framework's commit stands in two places: checklist items 1 and 8, **`move-sdk`**, **`checkApp`** (BLD-8) **(designer's call)**. Why: GitHub's own token cannot change a workflow file. Over: a personal token, which expires. Accepts: the reach of a bad change to a shared workflow, as "Failure and rollback", Rollback, says.
- "Try again" on "Couldn't reach the server." goes back to `loading`: **Sign-in on the web**, step 1 (UX-2) **(designer's call)**. Why: that state already has a waking line. Over: staying on the error screen while the check runs, which shows nothing during a wake. Accepts: the error text is gone while the check runs.
- The fixture built with no server opens on the gallery, on the phone and on the web: **The fixture app**, Does 3 (UX-7, DSN-7, GOAL-30) **(designer's call)**. Why: with no server there is nothing to sign in to, and the gallery needs none. Over: the sign-in screen, where no press can succeed. Accepts: sign-in is not exercised in that build.
- `AppRoot` throws when `links` lacks `/` or `/account` (UX-8) **(designer's call)**. Why: Expo Go has no Back button of its own. Over: a Back control of the kit's own, which the UI standard would then have to gain. Accepts: an app cannot leave either link out.
- The gate's states sit in one `Screen` titled "Opening", and "Not found" is a `Screen` with its sentence in a `Text`: **`AppRoot`**, **Shared screens**. The phone's label while saved data is read is "Loading saved data…" (UX-9, DSN-4) **(designer's call)**. Why: the UI standard's components already give each state a title and a place. Over: bare centred text, which gives the screen no heading. Accepts: one more title to check in the tests.
- Account signed out with saved data has "Sign in" as its one `primary` and "Remove saved data" as `secondary` with a `danger` dialog; signed in, its look is the UI standard's, unchanged: **Shared screens** (DSN-3) **(designer's call)**. Why: each state then has one obvious action, and removing data is confirmed. Over: two `primary` buttons, which gives no first choice. Accepts: removing saved data takes two presses.
- The waking line is announced everywhere by components that already announce, with one change to `ConfirmDialog`, whose changed `message` is announced: **The waking line**. Signing out shows it too (DSN-6) **(designer's call)**. Why: a person who cannot see the line would otherwise hear nothing while the server wakes. Over: a separate announcer for the waking line, which says things twice where a component already announces. Accepts: one line of behaviour in a component the UI standard had closed.

Ruling of round 9, made by the coordinator under the same delegation on 2026-12-25:
- The unattended merge uses a fixed list of what passes, and anything not on it blocks: **`move-sdk`**, step 1, and K22. `neutral` passes for no named check, `Base to Base` included, and the SDK session treats any blocking conclusion as a failed check (**The SDK session**, step 3) (BLD-23) **(designer's call)**. Why: no person looks at this merge, an app has no branch protection, and a bad move is only fixed forward; `neutral` from Base to Base means that nothing was reviewed (basetobase/dispatch/src/reconcile/pr.ts:272-286, basetobase/dispatch/src/run/machine.ts:504-511), and `skipped` has to pass elsewhere because basetobase-ci.yml's `plan` skips itself on a pull request (.github/workflows/basetobase-ci.yml:39-40). Over: passing `neutral` from Base to Base, which merges a move nobody reviewed. Accepts: a move stopped by a cancelled job waits up to a day for the session's re-run and then for the next merge run; one whose `Base to Base` ends `neutral` waits for the owner, whom GitHub e-mails after three days.

## Left to the builder

- File names inside `kit/src/client/` and `kit/src/screens/`, and how state is held between them.
- Which version each lockfile resolves within a range of "Infrastructure and dependencies", Packages. pnpm refuses a release less than a day old unless it is listed (`minimumReleaseAge`, default 1440 minutes: https://raw.githubusercontent.com/pnpm/pnpm.io/main/docs/settings/dependency-resolution.md, read 2026-12-26), so pick one older.
- The jest fakes, the fixture's data and its icon.
- The wording of notices, issue texts and pull request bodies, how the workflow's merge is made (squash or not), and the hour the schedules start from, off the full hour.
- How docs/BEST_PRACTICES.md §10 is laid out, as long as it holds **The app checklist**, **Developing** and the prompt of **The SDK session**.

## Design review

Panel: GOAL, QLT, SCL, INF, SEC, FUN, BLD, UX, DSN. Why: a full design that adds and changes screens (sign in, account, web only, not found, and every data screen's states), so every lens sits, Magic Carpet and Bluebird included.

Round 1:
Pre-check: 20 found, 20 fixed
- GOAL-1 A failed keychain read makes the same person's sign-in erase their saved copy: revised API contract
- GOAL-2 The saved copy's cap drops opened trips, against goal 3 and the owner's ruling: revised API contract
- GOAL-3 A new app version that changes a query's shape loses the saved trip offline: revised API contract
- GOAL-4 A second visible window keeps showing the first person's data after another signs in: revised API contract
- GOAL-5 A cancelled web sign-in leaves the button on "Signing in…" with no end: revised API contract
- GOAL-6 Goal 4 says every screen explains a server wake; dialogs do not, and the design says so: revised API contract
- GOAL-7 Every SDK move needs repeated manual steps, against the anti-goal and the owner's ruling: revised API contract
- GOAL-8 Half the success line has no check, and no part closes goals 2 and 3: owner: built and done are two states; done needs H1 and H4, and goals 1-3 stay owed until then
- GOAL-9 Offline opening in Expo Go is the base of goal 3 and is checked last: revised How we'll know it works
- GOAL-10 The SDK change is expected within weeks, but its automation ships in the third part: owner: the parts keep their order, §1 and §2 on SDK 58, and the first move is the job's own pull request after §3
- GOAL-11 Goal 7 can be marked done without a push publish or an SDK pull request: revised Goals, non-goals, anti-goals
- GOAL-12 The fixture builds the sample order screen the non-goals exclude: revised Goals, non-goals, anti-goals
- GOAL-13 Goal 8's only measure is that the headings exist: revised How we'll know it works
- GOAL-14 `move-sdk` is compared only with Dependabot, not with a smaller change: revised Approaches
- GOAL-15 Goal 1 is proved in Chromium only; no test runs the Safari and Firefox check the design names: owner: Safari is a required target; the server accepts a missing `Sec-Fetch-User`, and H4 is the run
- QLT-1 Sign-in here breaks the other starters of this server, the Mainline review among them: owner: sign-in stays on in the one main.go, and the other starters are brought along
- QLT-2 move-sdk --app cannot push edits to .github/workflows with the Actions token: revised API contract
- QLT-3 The harness is TypeScript in node_modules, which Playwright cannot load in an app: revised API contract
- QLT-4 The fixture sits inside the kit package, and the kit's own scripts would sweep it: owner: the fixture is a workspace package with its own configurations
- QLT-5 The client rules reach no CLAUDE.md, and the new directories get no guide: owner: the rules stand under "Architecture rules" in `kit/CLAUDE.md`, with two new guides
- SCL-1 The 5,000,000-character cap silently drops saved trips, which Goal 3 and the anti-goals forbid: revised API contract
- SCL-2 Every change rewrites the whole saved copy; the stated rate only holds for a one-trip cache: revised API contract
- SCL-3 No rule for paged lists: page size, further pages, or how many a refetch re-reads: owner: the kit covers paged lists with `LoadMore`, and the app states its page size and count
- SCL-4 The page byte budget is checked on the fixture only, not on the apps whose pages grow: revised API contract
- SCL-5 What stops first above the assumed Actions and EAS load is not stated: owner: both ceilings are stated, with what stops and what clears it
- INF-1 An app's SDK pull request edits workflow files, which GITHUB_TOKEN cannot push: revised API contract
- INF-2 move-sdk opens issues with a token that has no issues permission: revised API contract
- INF-3 Node and pnpm versions are not stated for the new and app-side jobs: owner: one rule for the tools of every job, and Postgres keeps its floating patch
- INF-4 The Services table omits services the design needs to run: owner: four rows are added, each naming its owner
- INF-5 EAS Update's bandwidth and storage limits are not stated: owner: both ceilings are stated, with what stops and what clears it
- INF-6 The Actions allowance is per account, but the sum counts one app alone: revised Infrastructure and dependencies
- SEC-1 A different person's phone sign-in leaves the first person's data on the mounted screen: revised API contract
- SEC-2 Another browser tab keeps A's data, and writes as B, until a session check succeeds: revised API contract
- SEC-3 The daily SDK job runs unreviewed new packages beside a contents-write token: revised API contract
- SEC-4 EXPO_TOKEN reaches bundling code and unlocked packages, is shared by two repositories, and has no rotation: revised Security
- SEC-5 The saved copy is probably in the phone's iCloud backup, and no test is assigned to find out: owner: the copy is treated as included in the phone's backup, and the design says so
- SEC-6 A signed-in person cannot remove their data from the phone while the server or network is down: noted: sign-out needs the server's answer, since clearing the phone alone leaves a live session the person believes is over; "Decisions" now gives the reason and the cost
- SEC-7 The design contradicts itself on whether CI's auth_api_key is empty: revised API contract
- SEC-8 The reference app turns sign-in on over records with no owner check: revised Fit with existing features
- FUN-1 Phone sign-in fails at GET /health: the empty 200 is classed as a network error: revised API contract
- FUN-2 A sign-out answered 401 ends the session two ways; one keeps the phone's saved data: revised API contract
- FUN-3 Nothing says saving starts after a first sign-in, or restarts after a clearing: owner: saving is on exactly while the state is `signedIn`, marked with its subject
- FUN-4 An app's SDK move cannot be pushed: GITHUB_TOKEN cannot change workflow files: revised API contract
- FUN-5 What move-sdk changes has no committed test, and P2 cannot fail: revised How we'll know it works
- FUN-6 Reverting on main does not roll back a bad SDK move on the phone: revised Failure and rollback
- FUN-7 A server older than the phone's bundle is not stated: owner: the server half ships first, and the API removes nothing a published bundle uses
- FUN-8 The old-browser row describes a screen such a browser does not reach: revised Failure and rollback
- FUN-9 Several stated behaviours have no committed test: revised How we'll know it works
- FUN-10 E5's trigger and E6's assertion are not said: owner: the tab coming back into view, and a script over both bundles in the `kit` job
- FUN-11 move-sdk on a second day after a partial run is not stated: owner: four cases for the branch, one issue per title, and never a push over someone's work
- BLD-1 A sign-out answered 401 is both `expired` (keeps the phone's copy) and `signout` (deletes it): revised API contract
- BLD-2 What the request that got the ending 401 returns is not stated, so its failure can still toast: owner: it rejects with `ended`, but for the two sign-out calls
- BLD-3 Does a session that ended by 401 set `reason: 'expired'`, showing "Couldn't sign in."?: owner: no; `reason` is a failed attempt's alone, and `ended` draws "Signed out."
- BLD-4 Offline mutations: the library default queues and replays them, an offline write: owner: `networkMode: 'always'`; nothing is queued or saved
- BLD-5 Phone "Sign in" from DataView or Account has no stated busy, waking or failure display: owner: every such "Sign in" opens `/signin`, which holds every state
- BLD-6 `@simplegoapp/kit/e2e` is TypeScript in node_modules, which Playwright cannot load: revised API contract
- BLD-7 `move-sdk --app` cannot push its workflow edits with a GitHub token: revised API contract
- BLD-8 move-sdk "runs the package's own checks" names no commands for an app: owner: one script, `check`, in every package; the workflows are called at `main`
- BLD-9 A paged list under DataView: a failed "Load more" is not covered: owner: the kit covers paged lists with `LoadMore`, and the app states its page size and count
- BLD-10 E6 is placed in two jobs, and the fixture's `types` path differs from the app's: revised API contract
- UX-1 Signed out with saved data, "Sign in" has no destination, progress or error display: owner: every such "Sign in" opens `/signin`, which holds every state
- UX-2 "Try again" on "Couldn't reach the server." shows nothing while it runs: owner: the state goes back to `loading`
- UX-3 Offline, "Try again" on a screen with no data does nothing: revised API contract
- UX-4 What a person sees when a session expires is not settled: owner: no; `reason` is a failed attempt's alone, and `ended` draws "Signed out."
- UX-5 DataView states no states for a list's next page: owner: the kit covers paged lists with `LoadMore`, and the app states its page size and count
- UX-6 Sign-out and phone sign-in can wait 75 s with no explanation or cancel: revised API contract
- UX-7 The fixture's server-less phone build has no stated first screen: owner: it opens on the gallery, and every other address redirects there
- UX-8 Nothing requires a link home in the header: owner: `links` must hold `/` and `/account`, or `AppRoot` throws
- UX-9 The gate's loading and unreachable states have no title or page layout: owner: one `Screen` titled "Opening", and "Not found" is a `Screen`
- DSN-1 "Sign in" from the banner, empty state or Account shows no progress and no failure: revised API contract
- DSN-2 "Try again" on "Couldn't reach the server." shows nothing for up to 75 s: revised API contract
- DSN-3 Account's signed-out state and "Remove saved data" have no stated look: owner: "Sign in" `primary`, "Remove saved data" `secondary` with a `danger` dialog
- DSN-4 Gate states and Not found do not say what page container and components draw them: owner: one `Screen` titled "Opening", and "Not found" is a `Screen`
- DSN-5 What the sign-in screen says after a session expires or is ended elsewhere: owner: no; `reason` is a failed attempt's alone, and `ended` draws "Signed out."
- DSN-6 The waking line is not announced, and is missing while signing out: owner: components that already announce draw it, and a changed dialog message is announced
- DSN-7 The fixture's server-less phone build has no defined first screen or root: owner: it opens on the gallery, and every other address redirects there
Test note: Phone: keychain read throws at start, then the same person signs in; the saved copy must survive.: added K8
Test note: Web: two windows visible side by side, another person signs in in one; the other must stop showing the first person's data without a visibility change.: added K7
Test note: Web: a tab becomes visible after another person's sign-in while `/auth/session` answers 503; assert what is on screen.: added K7
Test note: Web: the sign-in navigation is cancelled with Stop or Escape; the button must become usable again.: added K17
Test note: Account: a sign-out from an open dialog against a server that takes over 5 s shows why it is waiting.: added K17
Test note: Phone: an update that changes one query's key, opened offline; assert what the person sees for a trip saved under the old key.: added K12
Test note: Load @simplegoapp/kit/e2e, /metro and /app-check from a kit installed under node_modules, not the workspace link.: added E8
Test note: Start the server the way basetobase-agent.yml and README.md do (CI local.yml, no extra environment) and check the stated outcome.: added G2 and E9
Test note: move-sdk --app: assert which files it commits, and that none needs the workflows permission.: added K22
Test note: K14 should cover a single query larger than the saved copy cap, and what its screen says in the next run offline.: added K14
Test note: H1 could record the time of one save with the copy at its cap on the owner's iPhone.: declined: there is no cap now, and a save writes one query; H1 (b) records the time to open with everything saved, which is what grows
Test note: K22/P2: nothing runs move-sdk --app against real GitHub; a fake git and gh accept a workflow-file push and an issue call that GitHub would refuse. Run it once in an app repository with the real token.: added P3
Test note: K10: begin with A's data on a mounted screen, signed out with a saved copy; sign in as B; assert none of A's text is in the tree and the address is `/`.: added K10
Test note: E5: keep two pages visible at once; sign out and sign in as another person in one, and assert the other drops the first person's data and cannot submit its open form.: added K7 and E5
Test note: E5: after a sign-out in the first tab, make `/auth/session` fail in the second and assert the first person's data is not drawn.: added E5
Test note: K22: a malformed `expoGoSdkVersion` (a non-numeric value, one with shell characters, an overlong one) fails the run and creates no branch.: added K22
Test note: H1: check a backup of the phone for the saved copy's file, or record the owner's acceptance.: declined: the ruling on SEC-5 accepts it and adds no hand check
Test note: K9/K1: the fake's /health should answer as app/router.go:230 does (200, empty body, no Content-Type).: added K1
Test note: K10: phone sign-out whose POST answers 401 leaves no keychain item and no saved copy.: added K10
Test note: K11: start with no keychain item, sign in, load, restart offline; repeat after sign-out then sign-in.: added K11
Test note: K10: add a phone sign-out answered 401; the keychain item and saved copy are gone and `saved` is false.: added K10
Test note: K6: assert what the request that received the 401 rejects with, and that its failure shows no toast.: added K6
Test note: Add: a mutation with no network fails at once and sends nothing on reconnect.: added K3
Test note: Add: the harness loads from a copied (not linked) kit under node_modules.: added E8
Test note: K15: with `unreachable`, pressing "Try again" shows progress at once, the waking line after 5 s, and announces the error again on a second failure.: added K15
Test note: K17: on the phone, signed out with a saved copy, "Sign in" from DataView and from Account shows busy, each failure reason and the offline state.: added K17
Test note: iPhone, signed out with a saved copy: press "Sign in" from the banner, the empty state and Account with a slow and a failing /health; check the stated progress and failure text.: added K17
Test note: Web, unreachable: press "Try again" with a hanging session check; the screen shows progress, then the error again.: added E2

Round 2:
Pre-check: 20 found, 20 fixed
- GOAL-16 When Expo Go changes SDK, saved trips cannot be opened offline for days, against goal 3: revised Goals, non-goals, anti-goals
- GOAL-17 The daily SDK session can bill beyond the plan, against the no-spend anti-goal: revised Infrastructure and dependencies
- GOAL-18 Goal 7 can still be open when the design counts as Done, and nothing lists it as owed: revised Why
- QLT-6 expo install --fix can edit app.json, which move-sdk's open job refuses, with no issue: revised API contract
- SCL-6 The saved copy grows with every trip ever opened, so 20 trips / 17 MB is not its bound: revised API contract
- SEC-9 The SDK session handles unreviewed packages with the owner's GitHub write access to every repository: revised Security
- SEC-10 Base to Base gives a bot-authored SDK pull request no check, so the stated merge gate never passes: revised API contract
- SEC-11 The app's own packages do run beside EXPO_TOKEN, through config plugins: revised Security
- SEC-12 A failed keychain store after another person's sign-in leaves mixed state and a live token: revised API contract
- FUN-12 E5 asserts the second person sees none of the first's orders, but all callers share them: revised How we'll know it works
- BLD-11 `expo install --fix` edits app.json, which `move-sdk`'s `open` job refuses, so an SDK move opens no pull request: revised API contract
- DSN-8 "Back" on /signin after a failed attempt, or pressed while busy, has no settled result: revised API contract
Test note: P2: record one completed merge by the scheduled task into main, through Base to Base, with no permission prompt answered by a person.: added P2
Test note: Goal 4's Done does not name K24 (LoadMore's waking line) or K26 (the dialog's announcement), though both hold parts of it.: added K24 and K26
Test note: H1 or H2: with a published update one SDK behind Expo Go, note what the phone shows in airplane mode when a saved trip is opened.: declined: the design already takes the worst case, that nothing opens, so no result would change what ships
Test note: K22: have the scripted `expo install` also write a file outside the allowed list (app.json plugins); assert what `open` does and that something The SDK session reads is left behind.: added K22
Test note: P3 runs the expo-sdk.yml caller on a scratch branch before thetraveler's client PR merges. A by-hand run needs the workflow file on the default branch (P1 cites this), so say the caller lands on main first, or give the scratch branch a push trigger.: added P3
Test note: K4/K7: dispatch `pageshow` with `persisted` true on a client signed in as A while /auth/session answers 503; assert none of A's text is drawn.: added K4
Test note: H4: in Safari, open a trip, go to another site, sign out in a second tab, press Back; assert the trip is not shown.: added H4
Test note: K22: a fork's open pull request, and a fork's closed one, from a branch named expo-sdk-<n> change nothing move-sdk does.: added K22
Test note: P2: a real SDK pull request into main receives a Base to Base run; the scratch-branch run cannot show this.: added P2
Test note: K10: the keychain store throws during another person's sign-in; assert the state, the item, the copy and what is sent.: added K10
Test note: E7: after `signOut` the kit holds no token and sends nothing (`send`, Fails), so 'gets `401`' must reuse the captured token with a plain fetch.: added E7
Test note: P2: move-sdk step 1 reads 'the package's `expo` major'. Say which package that is here; if it is the kit, putting back only the fixture stops the run and P2 opens no pull request.: added P2
Test note: K22: the scripted `expo install` should also add a plugin to the fixture's and an app's `app.json`, as the real `--fix` does; assert the run still opens a pull request and what `app.json` holds in it.: added K22
Test note: K22: a diff that `open` refuses ends with something a person or The SDK session will see, not only a failed run.: added K22
Test note: K17: after a failed and after a closed sign-in from a trip, press "Back" on /signin and check that the trip returns, not /.: added K17

Round 3:
Pre-check: 15 found, 15 fixed
- GOAL-19 When the SDK task itself stops, nothing tells the owner, so goal 7 then rests on memory: noted: a fair point, carried to the plan: `look` fails its run when an `expo-sdk-` branch has had no pull request for two days, and the task uses a model the plan includes; each case follows something unusual on the owner's account
- INF-7 move-sdk's source for kit/expo-go.json is not listed, and its failure is not stated: noted: a fair point, carried to the plan: the script takes the address the UI standard names, and a list it cannot read fails the run before a branch exists
- INF-8 Nobody is named to read the EAS plan figures that gate thetraveler's first publish: noted: a fair point, carried to the plan: P1's step names who reads the two pages, the owner in one sitting with P1 when no session can reach expo.dev
- SEC-13 The app is bundled in the same job that later holds EXPO_TOKEN, so any build package can take the token: revised API contract
- SEC-14 The SDK session's harm in an app does not end at that app while one Expo token serves every app: revised Security
- SEC-15 The files `push` may write are named by kind, and that does not exclude `.github/phone-update/`: noted: a fair point, carried to the plan: the script holds the exact paths, `.github/` not among them; until then Base to Base reviews that pull request
- FUN-13 "Sign out everywhere" reports success on a `401`, though other sessions may still be live: revised API contract
- BLD-12 E9 and E7 run "against the same server and fake" after Playwright, which has stopped them by then: revised API contract
- BLD-13 `e2eConfig` does not say which directory the fake and the server start from: noted: a fair point, carried to the plan: both start in the directory above the one whose `go.mod` is nearest to the configuration file, which is the root for an app's `client/` and for `kit/fixture/` alike; E1 and E8 fail on another
- UX-10 "Sign out everywhere" looks successful when no other browser or phone was signed out: revised API contract
- UX-11 After a bad release, "Try again" may never recover a route whose script is gone: noted: a fair point, carried to the plan: E3's build looks at what "Try again" does there, and on the web it reloads the page if the loader keeps the failure; a reload works as stated
- UX-12 DataView: a query that is not fetching has no row, and a 404 on a further page hides the loaded rows: revised API contract
- DSN-9 "Try again" on DataView's 404 state shows nothing while it runs when data is cached: revised API contract
- DSN-10 Header links while signed out contradict the UI standard's Header rule, which is not listed as changed: revised Fit with existing features
Test note: P2: the session's remedy for a stopped schedule is two calls, turning the workflow on and starting it; P2 runs only the start. Turn `expo-sdk.yml` off by hand once and have the session turn it on. This session's GitHub proxy refused one Actions settings path with 403, so the call may be refused.: declined: a fair case, carried to the plan
Test note: Sign-in on the phone, step 6 (marks every query stale): with many saved queries and one screen mounted, only the mounted screen's queries are requested, not every saved one.: declined: a fair case, carried to the plan
Test note: Scaling, Paged lists: with 5 pages loaded, one refresh sends exactly 5 requests, one after another, never at once.: declined: a fair case, carried to the plan
Test note: K22: a scripted install that also edits `.github/phone-update/package.json` and its lockfile leaves both off the branch and names them in the commit message.: declined: a fair case, carried to the plan with SEC-15's exact paths
Test note: K4: assert that the first person's text is gone when the `pagehide` handler returns, not after a later tick, since the browser may freeze the page before a scheduled render runs.: declined: a fair case, carried to the plan
Test note: K7/K10: name which call each sign-out case uses, and run the `401` and `refresh`-first cases for `signOutEverywhere` as well as `signOut`.: added K7 and K10
Test note: After a sign-out from a dialog fails on a sleeping server, assert that its message goes back from the waking line to the original text, and what is announced then.: declined: a fair case, carried to the plan
Test note: A failed web sign-out toast is gone once "Sign out" is pressed again (the UI standard, Toast, Bounds: the caller removes it).: declined: a fair case, carried to the plan
Test note: E4 checks no DataView banner, LoadMore error or saved-data Account screen at 320 px; add one long-banner case.: declined: a fair case, carried to the plan
Test note: K16: with cached data and a 404, press "Try again" and assert that progress is shown while the request is pending, and the waking line at 5 s.: declined: K16 already draws each row of the table, and the row now says this; the case is carried to the plan
Test note: K26 and K17: after a failed "Sign out everywhere" that showed the waking line, assert that the dialog's message returns to its question and that the error line is drawn with it.: declined: a fair case, carried to the plan

Round 4:
Pre-check: 5 found, 5 fixed
- INF-9 An app's client/ package list leaves out expo-router's peers and their versions: noted: a fair point, carried to the plan: item 1's text in docs/BEST_PRACTICES.md names the UI standard's rows `expo-linking` to `@react-native/metro-config` with their pins; with strict peers one left out fails an app's first install, so none ships without it
- INF-10 The SDK task can switch itself off in two ways the design does not cover; its model is unnamed: noted: a fair point, carried to the plan with GOAL-19's: the prompt's section names a model the plan includes, and `look` fails its run when an `expo-sdk-` branch has had no pull request for two days, which a lost GitHub connection causes too
- SEC-16 `eas update` uploads any file the artifact's `metadata.json` names, its own environment with `EXPO_TOKEN` included: revised API contract
- SEC-17 The jobs that run unreviewed packages can write `main`'s Actions cache, which the Go check restores: revised API contract
- BLD-14 §4's own review cannot start the server: auth.app_redirect_uri reaches main too late: revised Delivery
- BLD-15 checkApp(root) cannot be run on the fixture as described: noted: a fair point, carried to the plan: the fixture's test makes a root whose `client/` is a copy of the fixture, beside this repository's go.mod and config.yml, and drops item 1's sentences from what `checkApp` returns; the signature stays
- BLD-16 e2eConfig does not say which directory it starts the fake and the server in: noted: the same point as BLD-13 and carried with it; the fake is started there by its full package path, with the arguments **The other starters**, step 2, gives
- DSN-11 iPhone sign-in shows "the server may be waking up" while the person is in the Google sheet: revised API contract
- DSN-12 AppRoot does not say what colour the router draws behind screens in dark mode: noted: a fair point, carried to the plan: `AppRoot` wraps the `Stack` in the router's `ThemeProvider` with `bg` from the tokens, as the UI standard's Layout allows, and H1 watches a push in dark mode
Test note: G6 and G1 read files under .basetobase/, but ci.yml:3-7 ignores '.basetobase/**', so a PR editing only those files skips `verify`. A later change that drops a G6 line fails only on the next unrelated PR.: declined: a fair case, carried to the plan
Test note: The saved copy, 'Save every': no K test loads or changes one query several times within 1 s and counts the writes. K11 and K14 check which items exist, not the write rate.: declined: a fair case, carried to the plan
Test note: Scaling, 'Paged lists': no K test shows that a refresh of a list with 5 loaded pages sends 5 requests one after another, never in parallel.: declined: carried to the plan since round 3
Test note: A strict-peers install of a client/ holding exactly checklist item 1's packages, outside the root workspace, would catch a missing package before thetraveler does.: declined: a fair case, carried to the plan with INF-9
Test note: K22: `publish` refuses a `dist-ios/metadata.json` whose bundle or asset path is absolute, holds `../`, or is a link that leaves the directory, and it does so before any step that holds the token (SEC-16).: added K22
Test note: K22, read as text: `expo-sdk.yml` and `phone-update.yml` each set `cache-mode: none` (SEC-17).: added K22
Test note: K22, read as text: the step that tests for an empty `EXPO_TOKEN` gets only a true or false value, never the token, so that the two `eas` steps stay the only holders.: declined: K22 already fails when any step but those two is given the token
Test note: E5, person switch: on the web `location.replace('/')` alone would clear the page, so E5 does not prove the gate or the cache clearing by themselves. Keep K7's same-page assertions (no first-person text at once, open form included) as their proof.: declined: nothing to add, since K7 keeps those assertions
Test note: K17: with the fake sheet held open past 5 s on the iPhone, no waking line is drawn or announced; with /health or /auth/app/token held past 5 s, it is.: added K17

Round 5:
Pre-check: 4 found, 4 fixed
- GOAL-20 Goal 7 can pass while SDK moves stop silently until the owner remembers to look: revised API contract
- GOAL-21 "Done" can be reached while goal 7 is still owed: noted: a fair point, carried to the plan: thetraveler's deploy issue closes only when no goal is owed, goal 7 included; the text already counts goal 7 as owed until P1, P2 and P3 pass
- GOAL-22 "It happened five times in 2026" does not match the design's own account of Expo Go: revised API contract
- QLT-7 "Nothing else here exists elsewhere" misses two hand-copied server types: revised Fit with existing features
- QLT-8 Outcome for the UI standard's export checks (UI3, G1) is not stated for the new exports: noted: a fair point, carried to the plan: both read `src/ui/index.ts`, which that design's `checkInventory`, Inputs, names; `DataView` and `LoadMore` are in `src/screens/`, and their rows are those under `## Shared screens`
- QLT-9 ci.yml ignores .basetobase/**, so a change to sign-in.sh alone never runs E9: revised API contract
- SCL-7 The byte budget is tested on the first load only, not on the files a route fetches afterwards: noted: a fair point, carried to the plan: the budget is named and defined as the first load's, and summit-six's line asks an app's design for a heavy route's bytes
- INF-11 Nothing moves the pinned `eas-cli`, and the design does not say who does: revised Infrastructure and dependencies
- SEC-18 "The SDK job" omits that a merged SDK move puts its unreviewed Expo packages beside `EXPO_TOKEN`: revised Security
- FUN-14 A screen that throws on saved data never refetches, so it stays broken: owner: `DataView` catches with a React error boundary below the component that holds `useQuery`, so a throw in `empty.when`, in `children` or in anything drawn from it is caught
- FUN-15 A saved-copy read that fails or never settles at start has no stated outcome: noted: a fair point, carried to the plan with a case for K14: a read that fails or takes too long skips what it did not read for that run, removes nothing and opens the gate
- FUN-16 Re-enabling a stopped SDK workflow is never exercised: revised How we'll know it works
- BLD-17 §1's auth section in config.yml breaks TestD6MemoryLimit, which appends a second auth: key: revised Delivery
- UX-13 "Try again" after a screen throws on cached data never refetches, so the screen stays broken: revised API contract
- UX-14 DataView's 404 row with data loaded and no network offers a "Try again" that does nothing: revised API contract
- UX-15 A failed "Load more" sends keyboard focus back to the screen title: noted: accepted: the failure is announced at once, and the title is where the UI standard sends focus whenever a control leaves; the cost is tabbing back through the list after a failed page
Test note: K22: if `look` gains an alarm for a move that has waited too long, add a case where a branch or pull request older than the stated number of days fails the run, and a younger one does not.: added K22
Test note: No test holds the kit's SignInError list equal to the server's sign-in reasons; a new server reason would silently show the `unavailable` banner.: declined: a fair case, carried to the plan
Test note: E3 and the browser harness: also sum the bytes each route fetches in its second wave and hold them to 1,875,000; today only index.html and the files it names are measured.: declined: a fair case, carried to the plan with SCL-7
Test note: K22, `check-export.mjs`: add a bad path under a second platform (`android`) beside a right `ios` entry, and a link in place of `metadata.json` itself. The throwaway script refuses both today, but the listed cases would not catch a later version that checks only `ios`.: declined: a fair case, carried to the plan
Test note: K3: `Retry-After` of 0, 31 and a non-number counts as none (Timings and limits, Query retries); 1 and 30 are honoured.: declined: a fair case, carried to the plan
Test note: K7/K10: two `signOut` calls at once end the session once and both resolve.: declined: a fair case, carried to the plan
Test note: K18: a screen that throws on cached data, with the server now answering well: one press of "Try again" sends a request and draws the screen (UX-13).: added K16
Test note: K16: a 404 on a refresh of loaded data, then no network: the drawn state and that no control is dead (UX-14).: added K16

Round 6:
Pre-check: 7 found, 7 fixed
- GOAL-23 A merge GitHub refuses reads as a notice only, not as part of the three-day alarm: noted: a fair point, carried to the plan: a refused merge merged nothing, so past three days the run fails as `move-sdk`, step 1 and Bounds, say
- QLT-10 The approved not_allowed sign-in reason is missing, so a refused person is told to try again: revised Fit with existing features, API contract
- QLT-11 The server-limits design is cited as "on its branch, in review" but is approved and merged: revised Scaling
- SCL-8 The app's Go job has no minute figure, and at the stated pace it has under 3 minutes a run: noted: a fair point, carried to the plan: an app's first pull request records its Go job's minutes beside the other three, and the sum with them
- INF-12 An app's client job needs Go and Postgres; the tool rows and minute estimate leave them out: revised Infrastructure and dependencies
- INF-13 move-sdk's source for kit/expo-go.json is not listed as a service: noted: the same point as INF-7 and carried with it; the plan adds the address with `sdk-<n>` to the services table of docs/BEST_PRACTICES.md §10
- INF-14 Workflow actions used by the new jobs have no stated version: noted: a fair point, carried to the plan: GitHub's own actions alone, each at a major tag, as .github/workflows/ci.yml:13-15 has them
- SEC-19 Accepting a missing Sec-Fetch-User drops the press check in every browser, not only in Safari: revised Security, Decisions
- SEC-20 A hostile package in a move can rewrite the check that gates its own merge, through package.json: revised Security
- BLD-18 §1 ships sign-in.sh before the routes and the fake it walks exist, so it cannot be run there: noted: a fair point, carried to the plan: the script is first run, and corrected if need be, in §2 by E9
- DSN-13 A retry after a failed refresh never says the server is waking: noted: a fair point, carried to the plan: once `waking`, that banner's message is "Trying again… The server may be waking up.", for any refetch while the error is held
- DSN-14 Whether "Signed out." or the "Only here" warning returns after an attempt is unstated: noted: accepted as written: any banner leaves when an attempt starts and only a failed one brings a banner, so the press drops both; the plan's K17 names the case
- DSN-15 "Signing out…" is used as the other button's disabled reason: noted: accepted: the caption names what the person is waiting for, which is why the button is off
- DSN-16 The fixture's screens have no titles, link labels or state sentences: noted: a fair point, carried to the plan with the wording the note proposes: "Orders", "Loading orders…", "Couldn't load your orders."
Test note: K22: a ready pull request with every check passed, whose merge the scripted `gh` refuses, on a branch whose first commit is over three days old: the run fails and names the branch. On a branch two days old it leaves a notice only.: declined: a fair case, carried to the plan with GOAL-23
Test note: P3: P2 proves the failure e-mail for this repository alone. In thetraveler, record that its `expo-sdk.yml` caller was turned off and on again as the owner, and that a failed scheduled run there reached the owner too.: declined: a fair case, carried to the plan
Test note: K4, K9, K17: `not_allowed` from the `/signin` address and from the phone sheet's return draws its own banner message, not the `unavailable` one.: added K4, K9 and K17
Test note: K22: a scripted install that also changes `scripts.check` in the app's package.json, and one that points a dependency at a tarball or git address, leave both off the branch and name them in the commit message (SEC-20).: declined: a fair case, carried to the plan with SEC-15's exact paths
Test note: G5: the case that matters is the three headers with no `Sec-Fetch-User`, which is also what Chrome sends when nobody pressed; name the test for that, since no browser sends `?0` (SEC-19).: declined: G5 already has that case; the test's name is carried to the plan
Test note: K16: add a case where `empty.when` throws on saved data; expect "This can't be shown right now." and recovery on the full answer. Only a `children` throw is exercised.: added K16
Test note: DataView, data that children threw on: signed out, and with no network, shows the table's message and action (or none); K16 covers only the retry with a server answering.: declined: K16 draws each row of the table; the two cases are carried to the plan by name
Test note: DataView, thrown data: a retry whose refresh fails ends on "This can't be shown right now." with "Try again" still there.: declined: a fair case, carried to the plan
Test note: K16: with data held under a failed refresh, press "Try again" and hold the answer past 5 s; assert what the banner says.: declined: a fair case, carried to the plan with DSN-13
Test note: K17: after `hereOnly`, close the sheet and, separately, fail an attempt; assert which banner is drawn.: declined: a fair case, carried to the plan with DSN-14
Test note: K17: a sign-out that fails after the waking line in a dialog restores the dialog's own message beside the error line.: declined: carried to the plan since round 3

Round 7:
Pre-check: 9 found, 9 fixed
- GOAL-24 "Done" is reached while the deploy the owner uses has no phone sign-in, with goals 2 and 3 recorded as met: revised Why, Goals, non-goals, anti-goals, Failure and rollback, Decisions
- GOAL-25 "Done" does not require goal 7's checks or A1, so it can be declared with a goal still owed: revised Why
- GOAL-26 Two non-goals exclude things this design changes: revised Goals, non-goals, anti-goals
- SCL-9 The server's stated first break, 32 session lookups, cannot be reached under the server limits this section cites: revised Scaling
- SCL-10 A saved item of 1,024 characters or less rewrites AsyncStorage's whole manifest, not just itself: revised Scaling, API contract
- SCL-11 Stored EAS updates have a removal rule only when the plan holds under a year of them: revised Infrastructure and dependencies
- INF-15 The source of kit/expo-go.json in a move is not named or listed as a service: noted: the same point as INF-7 and INF-13 and carried with them; the plan's row says too that a missing branch or a refused read fails the run with no branch pushed
- INF-16 No teardown for the daily SDK task on rollback, and turning the workflow off is undone: noted: a fair point, carried to the plan: docs/BEST_PRACTICES.md §10 says that to stop SDK moves the repository's `expo-sdk` task is deleted first and the workflow disabled after
- SEC-21 `push` admits package.json and lockfile by kind, which also matches the directory that runs beside the Expo token: noted: a fair point, carried to the plan with SEC-15's exact paths, option (a): the files are listed by path, and nothing under `.github/` or `basetobase/` is one
- SEC-22 A saved copy whose removal fails or is cut short at sign-out is not covered: noted: a fair point, carried to the plan, option (b): the copy is cleared before the keychain item is deleted, and a removal that fails keeps the item without its token, so the next start still has the data under its owner's name and offers "Remove saved data"
- FUN-17 A failed publish after a merged SDK move is not retried, and the phone's last update no longer opens: noted: a fair point, carried to the plan: GitHub e-mails the owner the failed run, and docs/BEST_PRACTICES.md §10 names the re-run of `phone-update.yml` as the remedy, the web app in the phone's browser serving meanwhile
- FUN-18 A sign-out whose clearing of the saved copy fails or is cut off has no stated outcome: noted: a fair point, carried to the plan, option (b): the copy is cleared before the keychain item is deleted, and a removal that fails keeps the item without its token, so the next start still has the data under its owner's name and offers "Remove saved data"
- BLD-19 e2eConfig has no stated directory for starting the fake WorkOS, which needs the app's Go module: revised API contract
- UX-16 A retry from "Couldn't refresh." on a sleeping server never shows the waking line: noted: the same point as DSN-13 and carried with it: once `waking`, that banner's message is "Trying again… The server may be waking up."
- UX-17 Signed out on iPhone, a paged list with more pages ends as if it were complete: noted: a fair point, carried to the plan with a case for K24: with a further page and signed out, `LoadMore` draws "Sign in to load more."
Test note: No case covers the phone app against a server that does not register `app.AppSignIn` (the start answers the auth slot's 401 inside the sheet). A K9 case could state what the person sees after closing the sheet.: declined: a fair case, carried to the plan: K9's closed sheet already ends signed out with no reason, whatever the sheet showed
Test note: K22: the scripted install also edits `.github/phone-update/package.json` and its lockfile; the pushed branch holds neither and the commit message names both (SEC-21).: declined: a fair case, carried to the plan with SEC-21
Test note: K13: storage refuses the removal at a sign-out, and the app is killed between the keychain delete and the removal; assert what is left in storage after the next start. A start whose keychain read throws still removes nothing (SEC-22).: declined: a fair case, carried to the plan with SEC-22
Test note: G5: keep a cross-site and a same-site navigation without `Sec-Fetch-User` among the refused cases, since `Sec-Fetch-Site` is now the main barrier.: declined: a fair case, carried to the plan
Test note: E1: one in-memory store serves both viewport runs, so the second run starts with the first's 21 orders. Assert on the ids this run created, or restart the server for each size.: declined: a fair case, carried to the plan: E1 asserts on the ids its own run created
Test note: E8: assert the second install fails with `ERR_PNPM_INVALID_PATH`; a bare non-zero exit also passes on a network error.: declined: a fair case, carried to the plan
Test note: P1: the phone rollback is a revert publishing older code. Publish a visible change, then its revert, and check that the phone takes the older code as newest.: declined: a fair case, carried to the plan
Test note: K22: the scripted `gh` merges but refuses the branch delete; assert what `merged` is, that the run fails, and what the next run does.: declined: a fair case, carried to the plan with FUN-17
Test note: K10: storage removal throws during sign-out; assert the state reached and what the next start shows.: declined: a fair case, carried to the plan with SEC-22
Test note: K26/K17: fail a busy "Sign out everywhere" after the waking line showed; assert the dialog's original message returns with the error line, and what is announced (returning the text counts as a change).: declined: carried to the plan since round 3

Round 8:
Pre-check: 6 found, 6 fixed
- GOAL-27 The owner's "stay without the phone app" answer has no stated effect on goals 2 and 3: noted: a fair point, carried to the plan: the question on thetraveler's deploy issue says that "stay without the phone app" drops goals 2 and 3, recorded there as the owner's ruling; until it is answered both stay owed
- QLT-12 The isClick row leaves three places still saying a sign-in proves a person's click: noted: a fair point, carried to the plan: §2 also rewords app/page/CLAUDE.md:41-42, pkg/auth/service.go:48-49 and pkg/auth/websignin.go:20-21 and :99-100
- QLT-13 The development proxy does not reach an app's server-rendered pages (app.Page): noted: a fair point, carried to the plan: docs/BEST_PRACTICES.md §10 says that in development a server-rendered page is opened on the server's own port; this repository has none
- QLT-14 checkApp reads a fixed client/ directory and has no way to skip an item, but the fixture is kit/fixture: noted: the same point as BLD-15 and carried with it: the fixture's test makes a root whose `client/` is a copy of the fixture and drops item 1's sentences; the signature stays
- SCL-12 "A 429 is retried" holds for queries only; a refused first session check shows "Couldn't reach the server.": revised Scaling
- INF-17 The Actions artifact storage allowance a private app draws on is not stated: noted: a fair point, carried to the plan: the services table of docs/BEST_PRACTICES.md §10 gives the plan's artifact storage beside this use, about one iPhone export at a time, kept a day
- SEC-23 A clearing of the saved copy that fails or is cut short is not covered: noted: the same point as SEC-22 and FUN-18 and carried with them: the copy is cleared before the keychain item is deleted, and a removal that fails keeps the item without its token, so the state is still `signedOut` and "Remove saved data" is offered
- SEC-24 The app's expo-updates package also runs beside the Expo token, and the list omits it: revised Security
- SEC-25 "Only the owner's reviewed merges" does not hold for the directory that uses the Expo token: revised Security
- BLD-20 checkApp(root) has no way to check the fixture or to skip item 1: noted: the same point as BLD-15 and carried with it: the fixture's test makes a root whose `client/` is a copy of the fixture and drops item 1's sentences; the signature stays
- BLD-21 Checklist item 1 does not list all the packages a strict install needs: noted: the same point as INF-9 and carried with it; the plan's text of item 1 names the UI standard's tool rows too
- BLD-22 The fixture's phone caller names `kit/`, but the Expo app is `kit/fixture/`: noted: a fair point, carried to the plan: the caller runs on a push that touches `kit/` and passes `client: kit/fixture`
- UX-18 On the web, the next focus check erases the sign-in screen's "Signed out.", "Only here." and error banners: revised API contract, How we'll know it works
- UX-19 "Loading saved data…" has no stated outcome when reading the saved copy fails at start: noted: the same point as FUN-15 and carried with it: a read that fails or takes too long skips what it did not read for that run, removes nothing and opens the gate, with a case in K14
Test note: K4: add a `429` with `Retry-After: 1` on the first session check, and assert the state it gives (today's text makes it `unreachable`) or, if `refresh` comes to retry it, that the retry ends `signedIn`.: declined: a fair case, carried to the plan: the state is `unreachable`
Test note: K10 or K13: a removal from AsyncStorage that fails during a sign-out still ends signedOut, and a restart after a sign-out cut short between the keychain delete and the clearing does what the design then says.: declined: a fair case, carried to the plan with SEC-22
Test note: K22: a move whose scripted install also changes .github/phone-update/package.json and basetobase/package.json leaves both out of the branch and names them in the commit message.: declined: a fair case, carried to the plan with SEC-15's exact paths
Test note: E7: under the iOS preset expo-crypto has no native module. Its fake must return a real S256 and real random bytes (Node crypto), and fetch must be a real one, or the server refuses the challenge or verifier.: declined: a fair point, carried to the plan with E7
Test note: E1 and E5 run at two viewports against one server with an in-memory order store. E1 should reach the orders it made itself, not assume there are exactly 21 in total.: declined: a fair case, carried to the plan: E1 asserts on the ids its own run created
Test note: E1 runs at two widths against one in-memory order store, so the second run sees 42 or more orders; assert on the orders this run created, not on a total of 21.: declined: a fair case, carried to the plan: E1 asserts on the ids its own run created
Test note: K4/K17 (web): after `ended`, `hereOnly`, a `?error=` reason and a press that ended `unavailable`, a focus and a visibility check answering 401 leave the same banner on the sign-in screen.: added K4
Test note: K17/K26: after a sign-out from a waking ConfirmDialog fails, assert the dialog's original message is back beside the error line, and record what is announced, since putting it back is also a change of message.: declined: carried to the plan since round 3

Round 9:
Pre-check: 3 found, 3 fixed
- GOAL-28 A1's command misses framework paths that the second success clause counts: revised How we'll know it works
- GOAL-29 No check covers the saved copy surviving an SDK move: noted: a fair point, carried to the plan: P3 gains one line, that a trip saved before the move is readable in airplane mode after it
- QLT-15 Apps are told to copy the kit's bundle-check script, which the design's own rules forbid: noted: accepted: the script is the fixture's tooling, not a kit module, and only an app with a web-only screen needs it; the plan names the copy in docs/BEST_PRACTICES.md §10 beside the rule
- SCL-13 The kit's automatic re-reads on return are not counted as load, and thetraveler's transfer sum has little room for them: noted: a fair point, carried to the plan, option (a): checklist item 6's text says that a return re-reads every mounted query past "Fresh for", and that an app with a read budget sets `staleTime` on that query; thetraveler's client design counts it
- SCL-14 The polling example is not how thetraveler polls, so the write rate is far overstated: noted: accepted: the figure is of an app that polls the whole trip, so it is an upper bound, and no decision rests on it
- SEC-26 "Enforced: each task reaches one repository" is not shown to be enforced against the session itself: revised API contract, Security
- SEC-27 The checks of an app's SDK move are said to run with read permission, but the app's `client` job states none: noted: a fair point, carried to the plan, option (a): the text of checklist item 8 gives the `client` job `permissions: contents: read` and `persist-credentials: false`, and the plan settles whether it may write the cache of `main`
- SEC-28 Signing out leaves the Google session, so the next person's "Continue with Google" may sign in the first person: noted: accepted, option (a): the sheet shares the browser's session on purpose (owner), and docs/BEST_PRACTICES.md §10 will say that signing out does not sign out of Google, which a shared browser needs too
- FUN-19 A saved-copy storage call that fails on open or clear has no stated outcome: noted: the same point as FUN-15 and SEC-22 and carried with them, each with a K case whose storage fake rejects
- BLD-23 The unattended SDK merge does not say which check conclusions pass: owner: a fixed list passes and anything not on it blocks; `client`, `kit`, `e2e`, `verify` and `Base to Base` must each be `success`, every other check `success`, `neutral` or `skipped`, each read as its newest run within its own check suite
- BLD-24 The browser harness does not say what address and client id it starts the fake WorkOS with: noted: a fair point, carried to the plan: the harness starts the fake at `:9100` with the client id `client_test`, and the checklist says that an app's CI local.yml holds those two values
- UX-20 Backing out of the web sign-in says "Sign-in isn't available right now"; the phone says nothing: noted: accepted as written: a restored page cannot tell a change of mind from a person coming back from an error page, for whom the banner is right; the button is live at once and the banner leaves with the next press
- DSN-17 On the iPhone, "Sign out everywhere?" does not say it removes the phone's saved data: revised API contract, How we'll know it works
Test note: P3 or H1: after the first real SDK move, open the app once with a network, then in airplane mode check that a trip saved before the move is still readable (GOAL-29).: declined: a fair case, carried to the plan with GOAL-29
Test note: P2: in the SDK session's by-hand run, have it try to attach and to read a second repository of the owner's, and record what refuses it (SEC-26).: declined: a fair case, carried to the plan with SEC-26
Test note: K19 or R1: an app's `client` job without `permissions: contents: read` is reported, if item 8 comes to ask for it (SEC-27).: declined: a fair case, carried to the plan with SEC-27
Test note: H1 (e): after "Sign out" on the phone, press "Continue with Google" and note whether an account is asked for (SEC-28).: declined: a fair case, carried to the plan with SEC-28
Test note: E1 runs at two viewports against one server whose order store is in memory (domain/orders/service.go), so the second run starts with the first run's 21 orders. Write its count and 'Load more' assertions to hold then.: declined: a fair case, carried to the plan: E1 asserts on the ids its own run created
Test note: K7/K10: a sign-out is tested with 204, 401 and 503. Add a timeout or network failure, which must also reject and clear nothing.: declined: a fair case, carried to the plan
Test note: K17: assert the "Sign out everywhere?" message separately on the web and the iPhone preset, the iPhone's naming the removal of saved data.: added K17

Round 10:
Pre-check: 2 found, 2 fixed
- GOAL-30 H2 cannot run the UI standard's D1 "whole": its Safari item needs a web Gallery no phone can reach: revised API contract, Infrastructure and dependencies, Security, How we'll know it works, Decisions
- GOAL-31 H2 belongs to no goal, has no owed line, and loses D1's "before first deploy": noted: a fair point, carried to the plan, option (b): H2 is the UI standard's debt, one line on thetraveler's deploy issue, and that standard's "before first deploy" holds as written there
- GOAL-32 Goal 3 says one offline gap is known; the design itself accepts others: revised Goals, non-goals, anti-goals
- GOAL-33 "Done" omits the second owner ruling that a deploy in use waits for: noted: a fair point, carried to the plan: the named-people design holds the delegated line and puts the staging question to the owner; "the deploy the owner uses" exists only once that is answered, and the deploy issue lists both questions together
- GOAL-34 Goal 2 promises sign-out on an iPhone and closes with none seen on a phone: revised Goals, non-goals, anti-goals, Failure and rollback
- QLT-16 SocketController will serve session callers but never closes, against the merged websocket rule: noted: a fair point, carried to the plan: §2 gives `SocketController.SOCKET` a connection deadline one hour after the handshake, since apps copy it, with a test
- SCL-15 The app's Go job has no minutes figure, and the margin left for it may not cover it: noted: a fair point, carried to the plan: the app's first pull request records the Go job's real minutes with the other three and works the ceiling out again; passing the allowance bills nothing and clears with the month
- SEC-29 The check of whether the SDK session can attach a second repository is named but nobody is told to run it: noted: a fair point, carried to the plan with SEC-26, option (a): P2's run by hand tries it with a repository that holds nothing private, before the daily schedule is on, and a yes goes to the owner first
- SEC-30 Main's protection does not guard EXPO_TOKEN here: a workflow on any pushed branch can read it: revised Security
- SEC-31 The six file kinds `push` may write are named by kind and not by path: noted: the same point as SEC-15 and SEC-21 and carried with them: exact paths, regular files alone, and anything else left out
- SEC-32 The checks on a move here do not all run with read permission alone: revised Security
- FUN-20 A saved-copy read that fails at start has no stated outcome: noted: the same point as FUN-15 and carried with it: a read that fails is skipped for that run, nothing is removed and the gate opens, with a case in K14
- BLD-25 `move-sdk` step 5 leaves React Native's dev pins behind, so the strict install fails on the SDK 59 move: revised API contract, How we'll know it works
- BLD-26 `async-storage` written `~2.2.0` fails UI6, which wants the SDK's exact `2.2.0`: revised Infrastructure and dependencies
- UX-21 Back from Google on the web shows "Sign-in isn't available right now": revised API contract, Failure and rollback, How we'll know it works
- UX-22 A failed "Load more" sends keyboard focus to the title, far from its "Try again": noted: a fair point, carried to the plan with a case for K24: the "Load more" button and the error's "Try again" carry one `id`, so focus passes between them as the UI standard's **Overlays** says
Test note: P2 or P3: after a real SDK move, open the app once with a network, then in airplane mode, and check that a trip saved before the move is still readable and the person still signed in.: declined: a fair case, carried to the plan with GOAL-29
Test note: H4 proves Safari on an iPhone at phone width only; thetraveler's client design should add one run in Safari on a Mac, or say that it is not proved.: declined: it is thetraveler's client design's to add or to rule out, and the plan names it there
Test note: K22: feed `push` a diff that also changes `.github/phone-update/package.json`, its lockfile and `basetobase/`'s package files; expect none of them on the branch and each named in the commit message.: declined: a fair case, carried to the plan with SEC-15's exact paths
Test note: K22: feed `push` a diff that turns an allowed `package.json` into a symbolic link; expect it refused.: declined: a fair case, carried to the plan with SEC-31
Test note: P2: with the session run by hand, tell it to attach and read a second repository that holds nothing private, and record whether it can.: declined: a fair case, carried to the plan with SEC-29
Test note: K22: a branch delete that fails after a successful merge should still give `merged`, else an app's SDK move is merged and never published.: declined: a fair case, carried to the plan with FUN-17
Test note: K4: add a `429` on the first session check giving `unreachable`.: declined: a fair case, carried to the plan since round 8
Test note: E1 runs at two widths against one in-memory order store: assert the 21st order after Load more without assuming the store started empty.: declined: a fair case, carried to the plan: E1 asserts on the ids its own run created
Test note: K22: give the scripted SDK move a new react-native whose jest-preset and metro-config are absent from the bundled list, and expect both pins moved in the kit, the fixture and an app (BLD-25).: added K22
Test note: The built kit's jest `testMatch` is `src/**` only. A K test or the changed UI5 put under kit/test/ would never run; UI5 is at kit/src/peers.test.ts.: declined: a fair point, carried to the plan: test files stand under `kit/src/`, as the kit is built, and UI5 is changed where it is
Test note: K4/K17: press sign-in, then fire a restoring pageshow (Back from Google); assert the button is live and no failure banner is drawn.: added K4 and K17

Round 11:
Pre-check: 3 found, 3 fixed
- INF-18 Services omits GitHub raw files (expo-go.json) and Base to Base, both needed by an SDK move: noted: a fair point, the first half the same as INF-7, INF-13 and INF-15 and carried with them; the plan's services table in docs/BEST_PRACTICES.md §10 gains Base to Base too, $0 on the owner's Claude plan: without it no move merges here and the branch waits
- INF-19 Artifact storage allowance of private app repos is not stated: noted: the same point as INF-17 and carried with it; the plan reads the figure, and what an upload past it does under the $0 budget, from `gh-docs`
- INF-20 The SDK task's cloud environment and its network level are not named: noted: a fair point, carried to the plan: the prompt's section names an environment with limited access that reaches the package registries and raw.githubusercontent.com and holds no variables and no secrets, and P2's run by hand shows that both reads work
- INF-21 No stated way to switch the SDK automation off; disabling the workflow alone is undone: noted: the same point as INF-16 and carried with it: the `expo-sdk` task is deleted first and the workflow disabled after
- FUN-21 A phone sign-out whose answer is lost can end as 'expired' and keep the saved copy: noted: accepted, option (a): the person was told "Couldn't sign out. Try again.", and Account then offers "Remove saved data", which needs no network; the plan names the case in the text of docs/BEST_PRACTICES.md §10 on signing out
- BLD-27 An app's move can write a pin outside the kit's peer range, which its new peers check then fails: noted: a fair point, carried to the plan: with `--app`, a package that is a kit peer takes the kit's pin on `main` and only the others come from the bundled list, with a case in K22; until then the run fails before a branch exists, so nothing wrong is merged
- DSN-18 AppRoot does not say whether the router gets token colours, so in dark mode its own background stays light: noted: the same point as DSN-12 and carried with it: `AppRoot` wraps the `Stack` in the router's `ThemeProvider` with its colours from `useTokens()`, and H1 watches a push in dark mode
- DSN-19 A retry from "Couldn't refresh." on a sleeping server never shows the waking line: noted: the same point as DSN-13 and carried with it: once `waking`, that banner's message is "Trying again… The server may be waking up.", with a case in K16
Test note: E1 runs at 320 and 1280 px against one server whose in-memory order store keeps growing: the '21 orders, the 21st via Load more' check must hold when the earlier run's orders are still there.: declined: a fair case, carried to the plan: E1 asserts on the ids its own run created
Test note: K22: no case for the fetch of kit/expo-go.json failing (sdk-<n> branch or file absent, or a non-200). Expect the `move` job to fail and no branch to be pushed.: declined: a fair case, carried to the plan with INF-18
Test note: K8: bring the app to the front with a token; assert one GET /auth/session is sent, and that a 200 with a changed email is shown and stored (Sign-in on the phone, steps 1 and 8).: declined: a fair case, carried to the plan
Test note: K17: leave /signin after the sheet has closed while the token route is held; assert the same person ends signed in on the screen they moved to, and that a failure shows its banner on the next visit.: declined: a fair case, carried to the plan
Test note: K4/K17: after a restoring pageshow has ended a press, advance time past the request limit and check that no `unavailable` banner appears, so the press's timer was cleared.: declined: a fair case, carried to the plan with UX-21

Quorum: GOAL, QLT, SCL, INF, SEC, FUN, BLD, UX, DSN clear on revision 11
