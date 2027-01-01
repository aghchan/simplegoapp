# App Client Kit: The Client Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `@simplegoapp/kit` gives an app a typed API client with a limit on every request, sign-in on the web and the iPhone, the phone's saved copy, one root component that wires them, the shared screens, `DataView` and `LoadMore`. The repository's `auth` configuration and the other starters' instructions are ready for §2.

**Architecture:**
- `kit/src/client/` draws nothing. Every request leaves through `send`. A `Session` says which requests belong to whom. `auth.web.ts` and `auth.native.ts` are the two sign-ins behind one `Auth`. `saved.native.ts` is the phone's saved copy. `createClient` joins them and keeps what the screens need, beyond the public surface, in `internals.ts`.
- `kit/src/screens/` holds `AppRoot` with the sign-in gate, the shared screens, `DataView` and `LoadMore`, all drawn with `kit/src/ui/` alone.
- Order: 1 the packages and test ground; 2 two changes in `src/ui/`; 3 requests; 4 web sign-in; 5 the saved copy; 6 phone sign-in and the public client; 7 the root and the gate; 8-9 the shared screens; 10-11 data; 12 configuration and the other starters; 13 the guides and the whole run.

**Tech Stack:** Expo SDK 58 (`expo` 58.1.5, React 19.3.0, React Native 0.88.2, `expo-router` 58.1.2); `@tanstack/react-query` 5.108.10; `openapi-fetch` 0.17.0; TypeScript 6.0; jest 30.5.2 with `jest-expo`'s `ios` and `web` presets; pnpm 12.30.1; Go 1.25; bash and curl for `sign-in.sh`.

**Spec:** `docs/superpowers/specs/2026-12-25-app-client-design.md` §1

Read the design beside this plan. A name in bold, such as **`send`**, step 5, is the design's element of that name, and its rules are part of the task that names it. K numbers are the design's tests under "How we'll know it works". Where the two differ the design wins, unless the point is under "Plan rulings" or "Departures from the design".

## Global Constraints

**Scope**
- Delivery's §1 alone. Not here: `withKit`, the harness, `checkApp`, the fixture, `isClick`, main.go, README.md, docs/BEST_PRACTICES.md, the lens blocks, any workflow, `move-sdk`.
- Work in `/home/user/sga-client-s1` on `claude/sleepy-babbage-yagb39-app-client-s1`. Tasks never push and open no pull request; the coordinator does.
- No file under `docs/superpowers/specs/` and no plan already on main changes. This is the pull request's only plan.
- Files outside `kit/` that change: `pnpm-lock.yaml`, `kit_test.go`, `main_test.go`, `config.yml`, `app/memlimit_test.go`, `.basetobase/ci/local.yml`, `.basetobase/ci/sign-in.sh` (new), `.basetobase/patrol/mainline.md`, `.basetobase/CLAUDE.md`.
- H1 to H4 and D0 to D2 are not run. No commit, comment or document says that anything was seen in a browser or on a phone.

**Commits**
- One commit per task, with the message the task gives, ending in exactly these two lines:
  - `Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>`
  - `Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm`
- Never commit `node_modules`.

**Code**
- Read `kit/CLAUDE.md` and `kit/UI_STANDARD.md` first; the traps and the Architecture rules bind. `src/client/` and `src/screens/` are under the screen block of `uiRules`: no `style`, no spread attribute, no lower-case element, from `react-native` only `FlatList`, `SectionList`, `Platform` and, from Task 1, `AppState`.
- Every kit file imports only peers and the two `dependencies`. `.web.ts` and `.native.ts` pairs are imported without the ending.
- No text of a server and no thrown error's message is ever drawn. No token, code, verifier or email is logged.
- Go receivers are named `this`.
- This plan gives signatures, rules, test names and assertions, and no body that those determine. Write the smallest one that passes.

**Tests**
- Test files stand under `kit/src/`; helpers under `kit/test/`. `.web.test.tsx` runs under the web preset, `.ios.test.tsx` under iOS, any other under both. Name each test with its K number first: `K6 a 401 to the current token`.
- Texts are compared whole. Announcements: on the web, the text of `Announcer.status` or `Announcer.alert` (in a dialog, the region Task 2 adds); on iOS, the calls of `AccessibilityInfo.announceForAccessibility`.
- Time is the test's: `holdClock()` and `pass(ms)` from `kit/test/clock`. The query library tells React about a change through a `setTimeout` of 0, so a test that reads the screen after an answer first does `await pass(0)`.
- A clock time is compared with `Intl.DateTimeFormat`'s own output in the test: the space before "PM" differs between Node versions.
- Never skip, disable or weaken a test. See each new test fail for the missing behaviour before writing the code.
- At the end of every kit task, from the worktree root, `<files>` being the test files touched:

```bash
pnpm --filter @simplegoapp/kit run typecheck && pnpm --filter @simplegoapp/kit run lint
cd kit && env -u AI_AGENT -u CLAUDECODE TZ=America/Denver pnpm exec jest --maxWorkers=2 <files>
```

## Plan rulings

Choices the design leaves open, or that a trial run settled. A reviewer may overrule each.

1. **The gate covers the `Stack`; it does not take it away.** `AppRoot` passes the `Stack` a `layout` that draws the gate's screen in place of the navigator's view. Tried on 2026-12-31 under both presets: with the `Stack` itself unmounted the router forgets its place and, on the web, writes `/` into the address bar, which breaks "the same address" after a session ends and "their page back" after `pageshow`. With `layout` every screen unmounts, and the state and the address stay. A nested navigator still loses its place, so while covered `AppRoot` puts back the address it last had open (`useUnstableGlobalHref()`, then `router.replace` when it differs); tried too.
2. **Going home takes the `Stack` away.** For a sign-out and another person's sign-in on the phone, `AppRoot` draws no `Stack`, calls `router.replace('/')` and mounts it again: tried, only `/` is in the tree and there is nothing to go back to.
3. **`pagehide` changes the state inside `flushSync`** (`react-dom`). Tried: a store's change outside it is drawn only after the handler has returned, and the browser may freeze the page before that.
4. **`getState()` is right as soon as `createClient` returns; nothing else happens before `AppRoot` mounts.** On the phone the keychain is read then. The first check, the listeners and the opening of the saved copy start with `Internals.attach`, since `createClient` "makes no request by itself".
5. **`refresh` reads its own `401` too,** beside the two sign-out calls of **`send`**, step 6, since what a check's `401` means depends on whether the page holds a person. Nobody can see the difference.
6. **Clearing at a sign-out** (SEC-22, FUN-18). The order is: storage, then the query cache, then the keychain item, then home and `signedOut`, those two in one step. When storage refuses, the cache stays as it is, the item is written again without its token, and the state is `signedOut` with `saved` true: Account then offers "Remove saved data". When that offer meets the same refusal, the dialog closes and the screen stays as it is. Storage that has not answered within `openLimit` counts as refusing, and what it does later empties nobody's cache.
7. **Opening the saved copy ends within `openLimit`, 10 s, and never rejects** (FUN-15, FUN-19). An item not read by then, or whose read failed, is skipped for that run and stays in storage. A removal of another subject's items that fails is ignored: they are named for that subject, so they are never shown, and the next opening tries again.
8. **The subject in an item's name goes through `encodeURIComponent`,** so that the subject `a` can never match the items of `a/b`. A WorkOS id is the same either way.
9. **`LoadMore` signed out is the "Load more" `Button` disabled with "Sign in to load more."** (UX-17), the shape its no-network state has.
10. **`Button` takes an `id`, and `ErrorState` an `actionId`** (UX-22). `LoadMore` gives both the same one, so focus passes between them by the rule already in `focus.web.ts`.
11. **`WebOnlyScreen` passes `documentTitle="Web only"`,** since lint refuses a computed title with no fixed document title. No browser ever shows it.
12. **In a `ConfirmDialog` that fails after waiting, the message's return is announced before the error line,** so that the error is what a listener is left with.
13. **The app's name falls back to "App"** when `app.json` gives none: `UIProvider` throws on an empty name, and `RootError` must not throw.
14. **`expo-network` reporting no `isConnected` counts as online.**

## Review Focus

Ways this can be wrong with most tests green.

1. **A `401` to an earlier session's request ends the new one.** Test: K6 in Tasks 4 and 6.
2. **The first person's data is drawn, saved or fetched as the second person.** Tests: K7 and K10 in Tasks 4, 6 and 7; K13 in Task 5.
3. **A scheduled save lands after a clearing.** Test: K13, with a write held open (Task 5).
4. **The saved copy goes for a reason that is not the owner's two:** a `401`, a failed refresh, a keychain or storage error. Tests: K8, K12, K14.
5. **The code, the verifier or the token reaches an address, a log or an error.** Test: K9 `where the secrets go` (Task 6).
6. **A press, a dialog or a sheet stays busy with no end.** Tests: K2, K4, K17.
7. **A page Back restored shows the first person for one frame.** Test: K4 `pagehide`, asserted before the handler returns (Task 7).
8. **A sign-out that failed reads as done.** Tests: K7 and K10 with `503`, a timeout and a network failure.

---

### Task 1: The packages, `AppState` and the test ground (K23, K27)

Design: "Infrastructure and dependencies", Packages; **The screen block's imports**; **UI5**.

**Files:**
- Modify: `kit/package.json`, `pnpm-lock.yaml` (by `pnpm install`), `kit/jest.config.js`, `kit/eslint.js`, `kit/test/peers.ts`, `kit/src/peers.test.ts`, `kit/src/uiRules.ios.test.ts`, `kit/UI_STANDARD.md`
- Create: `kit/test/environment.web.js`; test `kit/src/client/ground.test.ts`

**Interfaces — produces:**

```ts
// kit/test/peers.ts, beside what is there
/** one sentence for each dependency that is missing or that the kit may not have */
export function checkDependencies(manifest: Manifest): string[];
// checkImports: a dependency of the manifest passes too. checkPeers: '@playwright/test' joins the two not looked for in Expo Go.
```

`kit/package.json`: `dependencies` `@tanstack/react-query` `5.108.10` and `openapi-fetch` `0.17.0`. Peers and dev dependencies:

| Package | Peer | Dev |
|---|---|---|
| `expo-secure-store` | `~58.0.4` | `~58.0.4` |
| `expo-web-browser` | `~58.1.0` | `~58.1.0` |
| `expo-crypto` | `~58.0.9` | `~58.0.9` |
| `expo-network` | `~58.0.6` | `~58.0.6` |
| `expo-constants` | `~58.0.16` | as it is |
| `@react-native-async-storage/async-storage` | `~2.2.0` | `2.2.0` |
| `@playwright/test` | `~1.66.1` | `1.66.1` |

This set installed under strict peers on 2026-12-31.

- [ ] **Step 1: Write the failing tests.**
  - `peers.test.ts`: `UI5 no dependencies` becomes `K27 the two dependencies`: `checkDependencies(manifest)` is `[]`. `K27 a third dependency`: with `lodash` added, one sentence holding `` `lodash` ``; with `openapi-fetch` left out, one holding `` `openapi-fetch` ``. `K27 an import of a dependency`: `import { useQuery } from '@tanstack/react-query';` and `import createClient from 'openapi-fetch';` in a file each give `[]`. The two cases that use `expo-constants` as a dev-only package use `expo-linking` instead. `K27 a peer Expo Go lacks` is today's case, unchanged.
  - `uiRules.ios.test.ts`: `import { AppState } from 'react-native';` at `S` passes (K23); `import { Alert } from 'react-native';` at `S` joins the failing rows beside the namespace import. `say.screenNative` becomes `Draw with the kit: from react-native a screen imports only FlatList, SectionList, Platform and AppState, by name.`
  - `ground.test.ts`, both presets: `new Request('/v1/orders', { credentials: 'same-origin' })` on the web has the url `http://localhost/v1/orders`; an `openapi-fetch` client given a `fetch` receives a `Request` and returns the body of `new Response('{"a":1}', …)`.
- [ ] **Step 2: Run them.** Expected: `checkDependencies` is not exported; `AppState` reported; `Request is not defined` on the web.
- [ ] **Step 3: Implement.** Under the web preset `Request` and `Response` do not exist. `kit/test/environment.web.js`, which was tried with every existing web test, supplies Node's:

```js
const { createRequire } = require('module');

// jest-expo's own copy: a second one, listed by the kit, could be of another version
const { default: Jsdom } = createRequire(require.resolve('jest-expo/package.json'))('jest-environment-jsdom');

module.exports = class extends Jsdom {
  async setup() {
    await super.setup();
    const { global: page } = this;
    class PageRequest extends Request {
      constructor(input, init) {
        // a browser resolves an address against its page, and Node refuses one that is not whole
        super(typeof input === 'string' ? new URL(input, page.location.href) : input, init);
      }
    }
    Object.assign(page, { Request: PageRequest, Response, Headers, ReadableStream, AbortController, AbortSignal });
  }
};
```

  `jest.config.js` gives the web project `testEnvironment: '<rootDir>/test/environment.web.js'`.
- [ ] **Step 4: The document.** `## Peer packages` gains seven rows; its first paragraph says that the kit brings `@tanstack/react-query` and `openapi-fetch` itself, and that `@playwright/test` runs on a computer alone. `## The screen rule`: `AppState` joins the three names in the table's third row and in "What lint cannot catch" ("the four `react-native` names").
- [ ] **Step 5: Run** the task checks over `peers uiRules ground package`, then the whole web project once (`--selectProjects web`), since its environment changed. Expected: all pass.
- [ ] **Step 6: Commit** `kit: the client's packages, and AppState in the screen rule`.

---

### Task 2: `ConfirmDialog` announces a changed message; an `id` for a button (K26, UX-22)

Design: **`ConfirmDialog`**; the brief's UX-22.

**Files:** Modify `kit/src/ui/ConfirmDialog.tsx`, `kit/src/ui/Button.tsx`, `kit/src/ui/DataStates.tsx`, `kit/UI_STANDARD.md`. Tests: `ConfirmDialog.web.test.tsx`, `ConfirmDialog.ios.test.tsx`, `Button.web.test.tsx`, `DataStates.web.test.tsx`.

**Interfaces — produces:** `Button` gains `id?: string`, on the element that takes focus. `ErrorState` gains `actionId?: string`, the `id` of its action. `ConfirmDialog`'s props stay.

**Rules**
- Web: the message's text stands in a view with `testID="ConfirmDialog.status"` and `role="status"`, there from the opening, with a message or without. iOS draws the same view with no role.
- iOS: `announce(text, false)` when the text changes to another text while the question is drawn: not on opening, not when it is drawn again, not when it goes away. It runs before the error line's (ruling 12).
- `testID="ConfirmDialog.message"` stays on the text, so the size tests hold unchanged.

- [ ] **Step 1: Write the failing tests.**

| Test | Asserts |
|---|---|
| `K26 a changed message` (web), busy and not | `within(dialog).getByRole('status')` holds the new text and is the element that was there on opening; `document.activeElement` is unchanged |
| `K26 opened with no message` (web) | the region is there and empty; the message that arrives is in that same element |
| `K26 a changed message` (iOS), busy and not | calls equal `[[<new text>]]` |
| `K26 no call` (iOS) | opening, drawing again with the same message, and taking the message away: no call |
| `K26 back to the question` (both) | busy with another message, then not busy with the first message and an `error`: web, the region holds the question and `ConfirmDialog.error` holds `Error: <error>`; iOS, the last two calls are the question, then `Error: <error>` |
| `a Button's id` (web) | the element with that id is the `button` |
| `ErrorState actionId` (web) | an `ErrorState` whose focused action is replaced, in one update, by a `Button` with the same `id` inside a `Screen`: focus is on the new button; with no id it is on the title |

- [ ] **Step 2: Run** `ConfirmDialog Button DataStates`. Expected: no `status` role in the dialog; `id` is not a prop.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: The document.** `## Announcements`: a row "A `ConfirmDialog`'s message | when its text changes while the dialog is open | politely"; "except the two error lines" becomes "except the two error lines and a `ConfirmDialog`'s message". `## Overlays`: the sentence on why `DragHandle` and `IconButton` take an `id` names `Button` and `ErrorState`'s action too, with "Load more" as the case.
- [ ] **Step 5: Run** the task checks, `complete`, `sizes` and `looks` with them.
- [ ] **Step 6: Commit** `kit: a dialog's changed message is announced, and a button can keep focus by its id`.

---

### Task 3: Requests: `send`, `ApiError`, `unwrap` and the query defaults (K1, K2, K3, K5)

Design: **Timings and limits**, **`send`**, **`ApiError` and `unwrap`**, **Query defaults**, **`createClient`**, Fails.

**Files:**
- Create in `kit/src/client/`: `limits.ts`, `store.ts`, `error.ts`, `session.ts`, `send.ts`, `origin.ts`, `queries.ts`, `follow.native.ts`, `follow.web.ts`
- Create helpers: `kit/test/server.ts`, `kit/test/phone.ts` (its network and `bringToFront` half); modify `kit/test/setup.ios.ts`
- Test: `send.test.ts`, `error.test.ts`, `origin.test.ts`, `queries.test.tsx`, `queries.ios.test.tsx`

**Interfaces — produces:**

```ts
// limits.ts, in ms
export const requestLimit = 75_000, wakingAfter = 5_000, freshFor = 60_000, saveEvery = 1_000, openLimit = 10_000;
export const retryAfterFailures = [1_000, 2_000];   // two retries

// store.ts
export type Store<T> = { get(): T; set(next: T): void; subscribe(listener: () => void): () => void };
export function createStore<T>(first: T): Store<T>;

// error.ts: Problem, ApiError and unwrap as the design's Package surface has them, and
export function answerError(status: number, headers: Headers, body: unknown): ApiError;

// session.ts: which requests belong to whom
export type Session = {
  begin(token?: string): void;                        // from now on requests belong to a new session
  end(): void;                                        // its token goes, and what it has in flight rejects with `ended`
  current(): { id: object; token?: string; signal: AbortSignal };
  onRefused(handler: () => void): void;               // called, once a session, when a request of the current one gets a 401
};
export function createSession(): Session;             // one is there from the start, with no token

// send.ts
export type SendOptions = {
  signal?: AbortSignal;
  own401?: boolean;                                   // the caller reads its 401 itself
  token?: string | null;                              // in place of the session's; null sends none
};
export type Send = (request: Request, options?: SendOptions) => Promise<Response>;
export function createSend(session: Session): { send: Send; waking: Store<boolean> };

// origin.ts
export function apiOrigin(serverUrl: string): string; // '' on the web; the phone's origin, or it throws

// queries.ts
export function createQueries(): QueryClient;
// follow.*.ts: the phone tells the library of its network and its focus; the web leaves that to the library
export function followDevice(): () => void;

// kit/test/server.ts
export type Answer = { status: number; body?: unknown; type?: string; headers?: Record<string, string> } | 'never' | 'stalls' | 'fails';
export function fakeServer(): {                       // takes globalThis.fetch until the test ends
  on(route: string, answer: Answer | ((request: Request) => Answer | Promise<Answer>)): void;  // 'GET /v1/orders'
  hold(route: string): (answer: Answer) => Promise<void>;                                      // what it returns lets the answer go
  calls(route?: string): Request[];
};
// kit/test/phone.ts
export function setNetwork(online: boolean): Promise<void>;
export function bringToFront(): Promise<void>;
```

**Rules**
- `send` calls the global `fetch` it finds at that moment. It ends the wait, the timer and the listeners on every path, and returns a `Response` whose body it has already read.
- A session with no token on the phone, and no `token` option: `ended`, nothing sent.
- `GET /health` is answered `200`, empty, with no `Content-Type` by `fakeServer` unless a test says otherwise. An unnamed route fails the test.
- `Retry-After` counts when it is a whole number from 1 to 30.
- `apiOrigin` on the phone accepts scheme, host and an optional port; `http` only while `__DEV__`.

- [ ] **Step 1: Write the failing tests.** Presets: both, unless the row says one.

| Test | Asserts |
|---|---|
| `K1 where a call goes` | web: `/v1/orders` on the page's origin, `credentials` `same-origin`, no `Authorization`; iOS: `<serverUrl>/v1/orders` with `Bearer <token>`; `token: null` sends none |
| `K1 an empty 200` | `/health` resolves with status 200 |
| `K1 serverUrl` (iOS) | with `__DEV__` false `http://a.example` throws; `https://a.example/`, `https://a.example/x`, `''` and `a.example` throw always; each with `createClient: serverUrl must be an https origin`; with `__DEV__` true `http://192.168.0.2:8081` passes. Web: `''` passes |
| `K2 no answer`, `K2 a stalled body` | pending at 74,999 ms; at 75,000 rejects with `kind` `timeout` |
| `K2 the caller aborts` | rejects at once |
| `K2 network` | `'fails'` and an HTML `200` each reject with `network` |
| `K5 waking` | false at 4,999 ms, true at 5,000, false when the answer ends; with two waiting, true until the second ends |
| `K6 the session ends` | two requests in flight reject with `ended` on `end()`; a `401` to the current one calls the handler once and rejects with `ended`; a `401` to a request sent before `begin` calls nothing and rejects with `ended`; with `own401` the `401` resolves; iOS with no token: `ended`, no call |
| `K3 unwrap` | the data of a `200`; `undefined` for a `204`; a `404` problem throws `kind` `answer`, `status` 404, `problem.code`, `message` `404 not_found`, with the problem's `detail` nowhere in it; a `503` whose body is no problem has no `problem` |
| `K3 retries` | 3 calls for `503`, `429`, `502`, `504` and `'fails'`, at 0, 1,000 and 3,000 ms; with `Retry-After` 1 and 30, after that many seconds; with 0, 31 and `soon`, as with none; 1 call for `404`, `400` and a timeout |
| `K3 a mutation` | 1 call on `503`; with `onlineManager` offline and `'fails'`, it rejects at once with `network`, is not pending, and sends nothing once online |
| `K3 fresh for` | a second mount at 59 s sends nothing, one at 61 s sends one |
| `K3 the device` (iOS) | with a mounted query 61 s old, `setNetwork(false)` then `setNetwork(true)` sends one request, and `bringToFront()` sends one; `gcTime` is `Infinity` on iOS and 300,000 on the web |

- [ ] **Step 2: Run** `src/client/`. Expected: `Cannot find module './send'`.
- [ ] **Step 3: Implement.** Sources for each default are under the design's **Query defaults**.
- [ ] **Step 4: Run** the task checks.
- [ ] **Step 5: Commit** `kit: every request through one function with a limit, and the query defaults`.

---

### Task 4: Sign-in on the web and the other tabs (K4, K6, K7, without the screens)

Design: **Sign-in on the web**, **The other tabs**, **Another person's sign-in**, **Ending a session**, `AuthState`.

**Files:**
- Create in `kit/src/client/`: `reasons.ts`, `internals.ts`, `auth.web.ts`, `tabs.web.ts`, `page.web.ts`, `flush.web.ts`, `createClient.ts`
- Create `kit/test/browser.ts`; modify `kit/test/setup.web.ts`
- Test: `auth.web.test.ts`, `tabs.web.test.ts`

**Interfaces — produces:**

```ts
// reasons.ts
export const signInErrors = ['expired', 'denied', 'unavailable', 'restart', 'invalid_request', 'not_allowed'] as const;
export type SignInError = (typeof signInErrors)[number];
export function readReason(value: string): SignInError;             // anything else is 'unavailable'

// internals.ts: what the kit's screens use and no app does; src/index.ts never exports it
export type Shell = { dismissToast(): void; goHome(): void };       // goHome: `/`, with nothing behind it (ruling 2)
export type Phase = 'open' | 'opening' | 'moving';                  // opening: the saved copy; moving: another person's sign-in
export type Internals = {
  phase: Store<Phase>;
  waking: Store<boolean>;
  signingIn: Store<boolean>;                                        // an attempt runs, whichever screen started it
  showsSaved(): boolean;                                            // signed out, `saved`, and something to show
  attach(shell: Shell): () => void;                                 // AppRoot mounted (ruling 4); the function undoes it
  leaveSignIn(): void;                                              // ends an attempt whose sheet has not opened; nothing on the web
};
export function keepInternals(client: AppClient<any>, internals: Internals): void;
export function internalsOf(client: AppClient<any>): Internals;

// auth.web.ts, and auth.native.ts in Task 6
export type AuthDeps = { origin: string; send: Send; session: Session; queries: QueryClient };
export function createAuth(deps: AuthDeps): { auth: Auth; internals: Omit<Internals, 'waking'> };

// tabs.web.ts
export type TabMessage = { subject: string } | { ended: 'signout' | 'expired' };
export function openTabs(onMessage: (message: TabMessage) => void): { tell(message: TabMessage): void; close(): void };

// page.web.ts, a module of its own because jsdom's location cannot be spied on
export const page: { assign(address: string): void; replace(address: string): void; path(): string; query(): URLSearchParams };
// flush.web.ts
export function drawNow(change: () => void): void;

// createClient.ts: createClient, AppClient, Auth, AuthState, as the design has them

// kit/test/browser.ts
export const leavePage: () => void;                                 // pagehide, with no act around it
export const restorePage: () => Promise<void>;                      // pageshow with persisted true
export const lookAgain: () => Promise<void>;                        // visibilitychange, visible
export const focusWindow: () => Promise<void>;
```

`setup.web.ts` installs a `BroadcastChannel` fake (same name, every channel but the sender, no delay) and replaces `page`'s `assign` and `replace` with mocks. `src/index.ts` exports nothing new until Task 6: until then an iPhone has no `./auth`.

**Rules**
- The client remembers the subject whose session it holds apart from the state, because `pagehide` leaves it `loading`.
- An attempt starting drops `reason`, `ended` and `hereOnly`. A restoring `pageshow` ends a press with no reason, one whose limit passed while the page was away included; with no press under way it leaves all three. The press's timer is cleared when the press ends (UX-21).
- `signIn`'s promise settles when the press ends; that is what a screen's busy state follows.
- **Ending a session**, in its order: `session.end()`, `dismissToast`, `goHome` for `signout` alone, cache cleared, tabs told, state set. All in one turn. Before `attach` the two shell calls are skipped.
- A tab that was told of an ending does not tell it on.

- [ ] **Step 1: Write the failing tests.** "First" and "second" are two clients on the one channel, each attached to a shell of `jest.fn()`s.

| Test | Asserts |
|---|---|
| `K4 the first check` | `200` → `{ status: 'signedIn', subject, email }`; `401` → `{ status: 'signedOut', saved: false }`; `403`, `503`, `429` with `Retry-After: 1`, a timeout and `'fails'` → `unreachable` |
| `K4 a later check` | from `signedIn` each of those five changes nothing |
| `K4 a retry` | from `unreachable`, `refresh()` gives `loading` before its promise settles; then `unreachable` on a second failure, `signedIn` on a `200` |
| `K4 one request` | three `refresh()` at once send one; `lookAgain`, `focusWindow` and `restorePage` each send one |
| `K4 leaving` | `signedIn`, `leavePage()` → `loading`; `restorePage` with a held check → still `loading`; `200` of the same subject → `signedIn`; `401` → `signedOut` with `ended`; `503` → `unreachable`, and a `401` after that has `ended` too |
| `K4 the press` | `page.assign` was called with `/auth/web/start?return=%2Ftrips%2Fab%3Fkeep%3D1` before `signIn()` returned; on `/signin?return=%2Faccount` with `%2Faccount`; on `/signin` with `%2F`; `signIn('/x')` with `%2Fx` |
| `K4 a press that never leaves` | at 75,000 ms `reason` is `unavailable` and the promise has settled; after `restorePage` there is no `reason`, the promise has settled, and 75 s later there is still none |
| `K4 a page restored with no press under way` | with `ended`, with `hereOnly`, with an address's reason, and with a press's `unavailable`: the state is the same object after `leavePage`, `restorePage` and a `401` |
| `K4 the address's reason` | each of the six, and `nonsense` as `unavailable`, once the check's `401` arrives and not before |
| `K4 a 401 while signed out` | with `ended`, with `hereOnly`, with an address's reason, and with a press's `unavailable`: the state is the same object after `focusWindow` and after `lookAgain`; a `200` then gives `signedIn` |
| `K4 nothing is stored` | `Storage.prototype.setItem` was never called, `document.cookie` is empty |
| `K6 a 401 to the current session` | one ending: `ended` true, no `reason`; the request and two others in flight reject with `ended`; `dismissToast` once; `goHome` never |
| `K7 signing out` | `signOut` with `204` and with `401`, `signOutEverywhere` with `204`: `goHome` called, cache empty, state exactly `{ status: 'signedOut', saved: false }`; the second client ends the same with its server never answering, and sent nothing |
| `K7 a sign-out that fails` | `503`, a timeout and `'fails'`, for either: rejects with the `ApiError`; state, cache and second client unchanged |
| `K7 what ends it meanwhile` | with `signOut` in flight a `{ ended: 'expired' }` message ends it as a sign-out, and its promise resolves; two `signOut()` at once end it once and both resolve |
| `K7 hereOnly` | `signOutEverywhere`'s own `401`; and with it in flight a `refresh`'s `401`, that message, or a `signOut`'s `204`: `hereOnly` true, no `ended` |
| `K7 another person` | a `{ subject }` message of another subject, and a check that returns one: `phase` `moving`, requests in flight reject with `ended`, `dismissToast` called, cache empty, `page.replace('/')`, before any further request is answered |
| `K7 the same person` | a `{ subject }` of its own changes nothing; one that reaches a `signedOut` client sends a check and signs it in |
| `K7 another shape` (tabs) | `null`, `'x'`, `{}`, `{ subject: 1 }`, `{ ended: 'x' }` call nothing |

- [ ] **Step 2: Run** `auth.web tabs.web`. Expected: `Cannot find module './createClient'`.
- [ ] **Step 3: Implement.** **Step 4: Run** the task checks.
- [ ] **Step 5: Commit** `kit: sign-in on the web, and tabs that tell each other`.

---

### Task 5: The keychain item and the saved copy (K11 to K14, at the module)

Design: **The saved copy**; rulings 6 to 8.

**Files:** Create `kit/src/client/keychain.native.ts`, `kit/src/client/saved.native.ts`; extend `kit/test/phone.ts` and `kit/test/setup.ios.ts`. Test: `keychain.ios.test.ts`, `saved.ios.test.ts`.

**Interfaces — produces:**

```ts
// keychain.native.ts: the item `sga.session`, kept WHEN_UNLOCKED_THIS_DEVICE_ONLY
export type Item = { token?: string; subject: string; email: string };
export const keychain: {
  read(): Item | undefined;                  // undefined too when the read throws or the item is not one
  write(item: Item): Promise<boolean>;       // whether the keychain took it
  remove(): Promise<boolean>;
};

// saved.native.ts
export type SavedCopy = {
  open(subject: string): Promise<void>;                 // never rejects
  openFor(): string | undefined;                        // whose copy is open
  save(subject: string): void;                          // saving is on from now
  stop(): Promise<void>;                                // off, once what was scheduled is written
  clear(): Promise<void>;                               // rejects when storage refuses, with the query cache as it was
};
export function createSavedCopy(queries: QueryClient): SavedCopy;

// kit/test/phone.ts
export const chain: { item(): string | null; refuse(what: 'read' | 'write' | 'delete' | undefined): void };
export const storage: {
  items(): Record<string, string>; put(name: string, value: string): void;
  refuse(what: 'read' | 'write' | 'remove' | undefined): void;
  holdWrites(): () => Promise<void>; holdReads(): () => Promise<void>;  // what each returns lets them go
  writes(): string[];                                   // the names written, in order
};
```

**Rules**
- An item is `sga.cache/<encodeURIComponent(subject)>/<queryHash>` holding `{"key":…,"data":…,"updatedAt":…}`. It goes into the cache with `setQueryData(key, data, { updatedAt })`. That write is not saved again.
- Saving listens to the query cache for a query whose data loaded or changed. A failed refresh, a mutation and a query that was removed write nothing.
- A name of another subject is removed; a name that does not start with `sga.cache/` is never touched.

- [ ] **Step 1: Write the failing tests** (iOS).

| Test | Asserts |
|---|---|
| `K8 the item` | written with `WHEN_UNLOCKED_THIS_DEVICE_ONLY` under `sga.session`; a throwing read, `'{'` and `'{"subject":1}'` each read as `undefined`, with nothing removed |
| `K11 a copy opens` | what one `SavedCopy` saved is in a new `QueryClient` after `open`, with its `updatedAt`, 90 days later |
| `K11 saving is off until save()` | data loaded before it writes nothing; data loaded after writes one item with that subject in its name |
| `K11 stop writes what was scheduled` | a change 1 ms before `stop()` is in storage once it resolves |
| `K12 a failed refresh` | the item stays, byte for byte, and `writes()` is unchanged |
| `K12 an unknown query and an extra field` | both open; the unknown one is left in storage |
| `K3 a mutation` | nothing is written |
| `Save every` | one query changed 10 times within 1 s: one write, holding the last; changed again 1 s later: a second; two queries changed at once: one write each |
| `K13 a save scheduled` and `K13 a save being written` | `clear()`, then 5 s: storage holds no `sga.cache/` name; with a write held, `clear()` has not resolved before it is let go |
| `K13 another subject` | `open('b')` removes the items of `a` and of `a/b`, puts none of them in the cache, and leaves a name of another library's |
| `K13 storage refuses the removal` | `clear()` rejects, the query cache still holds its data; `open('b')` resolves and shows nothing of `a` |
| `K14 many and large` | 200 items, and one of 6,000,000 characters, open; a change to one writes that name alone |
| `K14 an item that does not parse` | it is removed, the others open |
| `K14 a full disk` | with writes refused, the cache keeps the new data and storage the old item; allowed again, the next change is written |
| `K14 a read that fails` | with reads refused, `open` resolves, nothing is removed, and a later `SavedCopy` opens them all |
| `K14 a read that never settles` | reads held: `open` resolves at 10,000 ms and not before; what arrives later is not put in the cache; nothing is removed |

- [ ] **Step 2: Run** `keychain saved`. Expected: `Cannot find module`.
- [ ] **Step 3: Implement.** **Step 4: Run** the task checks.
- [ ] **Step 5: Commit** `kit: the phone's saved copy, one item for each query`.

---

### Task 6: Sign-in on the phone, and the public client (K6, K8 to K11, without the screens)

Design: **Sign-in on the phone**, **`RETURN_ADDRESS`**, **Ending a session**, **Another person's sign-in**.

**Files:**
- Create in `kit/src/client/`: `auth.native.ts`, `returnAddress.ts`, `index.ts`; modify `kit/src/index.ts`
- Extend `kit/test/phone.ts` (the sheet, `restart`), `kit/test/setup.ios.ts`
- Test: `auth.ios.test.ts`, `restart.ios.test.ts`

**Interfaces — produces:**

```ts
// returnAddress.ts
export const RETURN_ADDRESS = 'exp://app.invalid/auth';

// client/index.ts, exported by src/index.ts
export { createClient, unwrap, ApiError, RETURN_ADDRESS, useQuery, useInfiniteQuery, useMutation, useQueryClient };
export type { AppClient, Auth, AuthState, Problem, SignInError };

// kit/test/phone.ts
export const sheet: {
  opened(): { address: string; returnAddress: string }[];
  close(): Promise<void>;                               // as the person does
  returnTo(address: string): Promise<void>;
};
/** the app is killed and starts again: every pending timer is dropped, and a new client is made over the same keychain and storage */
export function restart(): { client: AppClient<any>; internals: Internals };
```

The `expo-crypto` fake gives Node's random bytes and a real SHA-256, so a test can check the challenge against the verifier.

**Rules**
- The start, sign-in and ending steps are the design's, in its order; rulings 4 to 7 fill the gaps.
- Step 6 keeps its order: another person's data is gone before the keychain item is written; the item is written before the state changes; saving turns on last.
- While the sheet is open nothing times it. `leaveSignIn()` before it opens aborts `/health` and ends the attempt with no reason; after it has closed it does nothing.
- The sign-out with a token that the keychain refused passes that token to `send` (`token:`), waits for nothing and swallows its failure.
- `signOut` while signed out with `saved` sends nothing.

- [ ] **Step 1: Write the failing tests** (iOS). A is the first person, B another.

| Test | Asserts |
|---|---|
| `K8 a stored token` | `getState()` is `signedIn` as `createClient` returns, nothing sent; `phase` is `opening` until the copy is open, then `open`; then one `GET /auth/session` |
| `K8 no token` | with a subject: `{ status: 'signedOut', saved: true }`; with no item: `saved` false; neither sends |
| `K8 the front` | `bringToFront()` with a token sends one `GET /auth/session`; a `200` with a changed email is in the state and the item; with no token it sends none |
| `K8 a later 401` | state exactly `signedOut`, `saved` true, `ended` true; the item has its subject and no token; storage unchanged; the same state when the keychain write fails |
| `K8 other answers` | `503` and `'fails'` change nothing |
| `K8 the keychain throws at the start` | `signedOut`, `saved` false, storage and item unchanged; A's sign-in then has the trip in the cache with the network off; B's removes it from storage |
| `K9 the order` | `/health` is answered, empty, before the sheet opens, and carries no `Authorization`; the sheet got `<origin>/auth/app/start?challenge=` and 43 characters, and `RETURN_ADDRESS`; the token route got JSON `{ code, verifier }` with the S256 of `verifier` equal to the challenge, `Content-Type` `application/json`, no `Authorization` |
| `K9 where the secrets go` | the verifier, the code and the token are in no address of any request or sheet, no `console` call, and no `ApiError`'s message |
| `K9 endings` | closed: no `reason`; each of the six `error` values; `error=x` → `unavailable`; `https://app.invalid/auth?code=c` and `exp://other` → `unavailable`; no code and no error → `unavailable`; `/health` failing → `unavailable`, no sheet; token route `400` → `expired`, `503` → `unavailable`; after each, `saved` and storage are as before |
| `K9 a server with no phone sign-in` | the sheet is closed on the `401` it shows: signed out with no reason |
| `K9 two presses` | one `/health`, one sheet, both promises settle |
| `K9 leaving` | `leaveSignIn()` during `/health`: no sheet, no reason; while the token route is held: the sign-in ends `signedIn` |
| `K10 another person` | after A's copy: `phase` `moving`; storage holds none of A's when the item for B is written; the cache is empty; `goHome` called once; state is B's; `phase` `open` |
| `K10 the same person` | copy, cache and place kept; `goHome` never |
| `K11 every query is stale` | with 20 saved queries and one mounted, the same person's sign-in sends that one alone |
| `K10 signing out` | `signOut` `204` and `401`, `signOutEverywhere` `204`: no item, no `sga.cache/`, empty cache, `goHome`, state exactly `{ status: 'signedOut', saved: false }`; `signOutEverywhere` `401`, or a `refresh`'s `401` first: the same with `hereOnly` |
| `K10 a sign-out that fails` | `503`, a timeout, `'fails'`, for either: rejects; item, storage and state unchanged |
| `K10 two at once` | two `signOut()`: one ending, both resolve; with a `refresh` in flight whose `401` comes first: cleared, and `signOut` resolves |
| `K10 the keychain keeps the item` | delete refused: storage is empty and the state is `signedOut`; after `restart()` it is `signedIn`, and its `401` gives `signedOut` with `showsSaved()` false |
| `K10 storage refuses the removal` | the state is `signedOut`, `saved` true, neither `ended` nor `reason`; the item has no token; after `restart()` the data is there and `saved` is true; allowed again, `signOut()` sends nothing and clears both |
| `K13 killed between the two` | storage cleared, the item still with its token: after `restart()` and the `401`, storage holds nothing and `showsSaved()` is false |
| `K10 the keychain refuses the new item` | one `POST /auth/signout` with the new token, not waited for; `reason` `unavailable`; for A, item and storage as before and `saved` true; for B, both gone and `saved` false |
| `K6 the token before` | a request sent with A's first token that gets its `401` after A signed in again changes nothing and rejects with `ended` |
| `K11 restarts` | each ends in `restart()` with no network and finds the data: no item at the start, a sign-in and a load; a sign-out, a new sign-in and a load; B's sign-in after A's, with none of A's; an `expired` ending, A's sign-in and a load; a change 1 ms before the `401` |
| `the web is unchanged` (`createClient.web.test.ts`) | `Object.keys` of the kit's index holds the client's names under both presets |

- [ ] **Step 2: Run** `auth.ios restart createClient`. Expected: `Cannot find module './auth'`.
- [ ] **Step 3: Implement**, and export the client from `kit/src/index.ts`.
- [ ] **Step 4: Run** the task checks, `package` and `peers` with them.
- [ ] **Step 5: Commit** `kit: sign-in on the phone, and createClient`.

---

### Task 7: `AppRoot`, the gate, the hooks and the two error screens (K15, K18; K4, K6, K7, K10 drawn)

Design: **`AppRoot`**, **The waking line**, **Hooks**; DSN-12.

**Files:**
- Create in `kit/src/client/`: `context.ts`, `hooks.ts`, exported by its `index.ts`. Create in `kit/src/screens/`: `waking.ts`, `AppRoot.tsx`, `SignIn.tsx` (the title and the button alone; Task 8 completes it), `ScreenError.tsx`, `appName.ts`, `index.ts`; modify `kit/src/index.ts`
- Create `kit/test/client.tsx`; modify `kit/test/router.web.tsx`, `kit/test/router.native.tsx` (`drawApp` also takes a module with `default`, `ErrorBoundary` and `unstable_settings`)
- Modify `kit/UI_STANDARD.md`
- Test, in `kit/src/screens/`: `AppRoot.test.tsx`, `AppRoot.web.test.tsx`, `AppRoot.ios.test.tsx`, `errors.test.tsx`, `hooks.test.tsx`

**Interfaces — produces:**

```ts
export function AppRoot(props: { client: AppClient<any>; links: { href: string; label: string }[] }): JSX.Element;
export function ScreenError(props: ErrorBoundaryProps): JSX.Element;
export function RootError(props: ErrorBoundaryProps): JSX.Element;
export function useAuth(): AuthState & Pick<Auth, 'signIn' | 'signOut' | 'signOutEverywhere'>;
export function useConnection(): { online: boolean; waking: boolean };
export function useFailure(): (error: unknown, message: string, action?: Action) => () => void;

// client/context.ts, internal
export function useClient(name: string): { client: AppClient<any>; internals: Internals; kept: RefObject<string | undefined> };
                                                                    // throws `<name> must be used inside AppRoot`; kept: Task 8

// screens/waking.ts, internal
export const wakingWord = 'Still waiting.';
export const wakingRest = 'The server may be waking up, which can take a minute.';
export const wakingLine = `${wakingWord} ${wakingRest}`;
export function useWaited(active: boolean): boolean;                // true once `active` has held for wakingAfter

// kit/test/client.tsx
export function drawClient(options?: { routes?: Record<string, ComponentType>; start?: string; links?: Link[] }):
  Promise<Drawn & { client: AppClient<any> }>;                      // a real createClient under a root layout as the design writes it
```

**Rules**
- What is drawn is the first row of **`AppRoot`**'s table that applies, from `phase`, the state and `showsSaved()`. The gate's screens go through the `Stack`'s `layout`, and `goHome` takes the `Stack` away: rulings 1 and 2.
- The three "Opening" rows are one mounted `Screen title="Opening"`. The waking line is a new `LoadingState` in the place of the one on screen (another `key`).
- `ThemeProvider` from `expo-router` wraps the `Stack`: `DefaultTheme` with `background` from `useTokens().color.bg`, `dark` by the scheme.
- `AppRoot`'s effect calls `attach({ dismissToast, goHome })` and undoes it on unmount.
- `ScreenError` draws `ErrorState` with "This screen couldn't be shown." and "Try again", which calls `retry`; `RootError` is the same in a `UIProvider` of its own.

- [ ] **Step 1: Write the failing tests.** Links are `[{ href: '/', label: 'Trips' }, { href: '/account', label: 'Account' }]`.

| Test | Asserts |
|---|---|
| `K15 the table` (web) | `loading`: `LoadingState.label` "Checking sign-in…", one level-1 heading "Opening", `document.title` "Opening — Fixture", no `Header.link`; `unreachable`: "Couldn't reach the server." with "Try again"; `signedOut` at `/account`: "Continue with Google", the address still `/account`, no links; `signedIn`: the route, two links |
| `K15 the table` (iOS) | copy opening: "Loading saved data…" under the one heading "Opening", no links; `signedOut` with a saved trip: the route, two links; with `saved` and an empty copy, and with `saved` false: the sign-in screen, no links; `signedIn`: the route, two links |
| `K15 nothing below a closed gate` | in every closed row the route's component was never called, and no request but the check was sent |
| `K15 waking` | web `loading`: at 5 s one `LoadingState` whose label is `wakingLine`, announced once, and the title not announced or focused again |
| `K15 Try again` (web) | the error gives way at once to "Checking sign-in…", then to `wakingLine` at 5 s; a second failure is in `Announcer.alert` again |
| `K15 the links` | without `/`, and without `/account`: throws `AppRoot needs links to / and /account` |
| `K15 outside AppRoot` | the three hooks throw `useAuth must be used inside AppRoot`, `useConnection …`, `useFailure …` |
| `the background` | in light and dark, `useTheme().colors.background` read in a route is `color.bg` |
| `K4 pagehide` (web) | signed in with a typed `TextField` on `/trip?keep=1`: the first person's text is out of the document **when `leavePage()` returns**; still out after `restorePage` with `503`; on the same person's `200` the trip is drawn at the same address and the field is empty |
| `the same address after an ending` (web) | an `expired` ending at `/trip?keep=1`, and at a route of a nested `Stack`: the sign-in screen, `window.location` unchanged |
| `K6 the toast` | a `failed` toast shown through `useFailure` is gone after a `401`; `Announcer.status` and `Announcer.alert` hold nothing of it; the mutation whose request got the `401`, and one that fails afterwards, show none |
| `K7 another person` (web) | the client signed in with a trip and a typed field; the other client signs in as B, `/auth/session` answering `503`: none of A's text in the document at once, and `page.replace('/')` |
| `K10 another person` (iOS) | `/`, a trip and `/signin` on the stack: after B's sign-in no text of A's is in the tree, one `Screen.title`, the path `/`, `router.canGoBack()` false |
| `K7 / K10 a sign-out goes home` | from `/account`: the sign-in screen, the path `/`; signed in again, one screen |
| `K18 a screen that throws` | "Something went wrong" under one `Header.root`, the error's text nowhere; "Try again" draws the screen once it no longer throws; `router.back()` leaves it |
| `K18 a root layout that throws` | the same screen, with no `Header.root` |
| `useFailure` | a failure shows the toast, and the returned function removes it; `ended` shows nothing |
| `K5 useConnection` | `waking` false, true at 5 s with a request held, false after; `online` follows `onlineManager` |

- [ ] **Step 2: Run** `src/screens/`. Expected: `Cannot find module './AppRoot'`.
- [ ] **Step 3: Implement**, and export `./screens` from `kit/src/index.ts`.
- [ ] **Step 4: The document.** `## Shared screens`: its first line no longer counts the screens; a row "Opening" (the three labels, "Couldn't reach the server.", and "Try again"); the Sign in row and the text under the table say that a signed-out `Header` has no links, but on a phone with saved data. `## Words`: the banner word "Still waiting." and its sentence, in the list that says "The kit's four". `## Layout`, the `ThemeProvider` line: `AppRoot` draws it.
- [ ] **Step 5: Run** the task checks.
- [ ] **Step 6: Commit** `kit: AppRoot, its sign-in gate and the error screens`.

---

### Task 8: The sign-in screen and `SignInRoute` (K17, sign-in)

Design: **Shared screens**, Sign in; **Signing in from saved data**.

**Files:** Modify `kit/src/screens/SignIn.tsx`, `kit/src/screens/index.ts`, `kit/UI_STANDARD.md`. Create `kit/src/screens/SignInRoute.tsx`, `kit/src/screens/openSignIn.ts`. Test: `SignIn.test.tsx`, `SignIn.web.test.tsx`, `SignIn.ios.test.tsx`.

**Interfaces — produces:**

```ts
export function SignInRoute(): JSX.Element;
export function SignIn(props: { back?: { href: string } }): JSX.Element;  // the whole screen; AppRoot draws it with no back
export function useOpenSignIn(): () => void;                              // keeps the address in `kept`, then opens /signin
```

**Rules**
- Order: the banner, the button, the waking banner. The button is `primary`; busy label "Signing in…"; with no network disabled with "Signing in needs a connection."
- Busy lasts while `signIn()`'s promise is pending, and is read from `Internals.signingIn`, so a screen opened meanwhile is busy too. The waking banner is `Banner word="Still waiting."` with `wakingRest`: on the web after `useWaited(busy)`, on the iPhone while busy and `useConnection().waking`.
- Banners, first that applies: `reason` → "Couldn't sign in." with the design's sentence for it; `hereOnly` → "Only here. Your other browsers and phones may still be signed in. Sign in and choose Sign out everywhere again." after the word "Signed out."; `ended` → "Signed out." "Sign in again to carry on."
- `SignInRoute` signed in: web, `<Redirect href="/" />`; iPhone, `router.dismissTo(kept ?? '/')`. Unmounted, it calls `leaveSignIn()` and forgets `kept`. The kept address is the whole one, query included (`useUnstableGlobalHref()`); it comes from the router, never from a link.

- [ ] **Step 1: Write the failing tests.** Each waking case asserts the announcement too (**Tests**, above).

| Test | Asserts |
|---|---|
| `K17 each reason` | the six sentences of the design's Sign in row, each after "Couldn't sign in. " |
| `K17 ended`, `K17 hereOnly` | the two "Signed out." banners, whole |
| `K17 a banner leaves` | from each of the eight, the press takes it away; closing the sheet (iOS) or a restoring `pageshow` (web) brings none; a failed attempt brings "Couldn't sign in." and its reason, after `hereOnly` as well |
| `K17 busy` | "Signing in…", one press sends one attempt |
| `K17 waking` (web) | no banner at 4,999 ms, "Still waiting. The server may be waking up, which can take a minute." at 5,000; gone when the press ends |
| `K17 waking` (iOS) | with `/health` held, and with the token route held, it is there and announced at 5 s; with the sheet open for 10 s it is neither |
| `K17 no network` | disabled, the reason under it |
| `K17 a press that never left` (web) | at 75 s "Couldn't sign in. Sign-in isn't available right now. Try again in a minute.", and the button works; after `restorePage` no banner, and none 75 s later |
| `K17 /signin signed in` | web: the path becomes `/`; iOS with nothing kept: `/` |
| `K17 from saved data` (iOS) | `useOpenSignIn()` on `/trips/ab?keep=1` opens `/signin` and sends nothing; "Back" has that address, before an attempt, after a failed one and after a closed one; opened at `/signin` with nothing kept, "Back" is `/`; the header has its links; each reason, busy, waking and no network are drawn here too |
| `K17 the same person` (iOS) | ends on the trip, still the same mounted screen, `/signin` gone |
| `K17 another person` (iOS) | ends at `/` |
| `K17 "Back" during /health` (iOS) | no sheet opens, `/health` was aborted, no banner later |
| `K17 a failed /health` (iOS) | the banner is on `/signin` |
| `K17 leaving after the sheet` (iOS) | the token route held: the person ends signed in where they went; when it fails, the banner is there when `/signin` is next opened |

- [ ] **Step 2: Run** `SignIn`. **Step 3: Implement.**
- [ ] **Step 4: The document.** The Sign in row: the "Signed out." banner with its two messages, the waking banner, and on a phone with saved data "Back" and the header's links.
- [ ] **Step 5: Run** the task checks. **Step 6: Commit** `kit: the sign-in screen, and signing in from saved data`.

---

### Task 9: Account, web only and not found (K17, the rest)

Design: **Shared screens**.

**Files:** Create `kit/src/screens/AccountScreen.tsx`, `WebOnlyScreen.tsx`, `NotFoundScreen.tsx`; modify `kit/src/screens/index.ts`, `kit/UI_STANDARD.md`. Test: `AccountScreen.test.tsx`, `.web.test.tsx`, `.ios.test.tsx`, `fixed.test.tsx`.

**Interfaces — produces:** `AccountScreen(): JSX.Element`; `WebOnlyScreen(props: { title: string; back: { href: string } }): JSX.Element`; `NotFoundScreen(): JSX.Element`.

**Rules**
- The dialogs' titles and messages are the design's. A dialog that is busy for `wakingAfter` has `wakingLine` as its `message`; when the sign-out fails, `busy` ends, the question returns and `error` is "Couldn't sign out. Try again."
- With no dialog (web, "Sign out"): busy "Signing out…", the waking `Banner` under the buttons, a failure through `useFailure`, whose toast the next press removes. Meanwhile "Sign out everywhere" is disabled with "Signing out…".
- No network: both disabled with "Signing out needs a connection."

- [ ] **Step 1: Write the failing tests.**

| Test | Asserts |
|---|---|
| `K17 who` | "Signed in as a@example.test"; with `''`, "Signed in"; no banner in either; two `secondary` buttons in order "Sign out", "Sign out everywhere" |
| `K17 the dialogs` | iOS "Sign out?" "What this app saved on this phone will be removed."; web "Sign out" opens none and posts at once; "Sign out everywhere?" "Every browser and phone signed in to this account will be signed out.", on iOS followed by " What this app saved on this phone will be removed."; each confirm repeats its label with `danger`; "Cancel" sends nothing |
| `K17 busy` | "Signing out…"; web: the other button inert with its reason; a second press sends nothing |
| `K17 waking` | web, no dialog: the banner at 5 s, in `Announcer.status`; in a dialog, both platforms: its message is `wakingLine`, in `ConfirmDialog.status` or announced once |
| `K17 failed in a dialog` | after the waking line: the message is the question again, `ConfirmDialog.error` holds "Error: Couldn't sign out. Try again."; iOS calls end with the question, then the error; the dialog is still open and its button works |
| `K17 failed with no dialog` (web) | the toast "Couldn't sign out. Try again."; pressing "Sign out" again removes it at once; the waking banner is gone |
| `K17 no network` | both disabled with the reason |
| `K17 signed out with saved data` (iOS) | in order: "Signed out", "Sign in" `primary`, "Remove saved data" `secondary`; "Sign in" opens `/signin` and sends nothing; the second opens "Remove saved data?" "You'll need a connection to see it again." with `danger` "Remove saved data"; "Cancel" keeps the data; confirming, with no network, sends nothing and ends on the sign-in screen |
| `K10 a refused removal, drawn` (iOS) | after a sign-out whose storage refuses: `/`, the header's links, and Account with "Remove saved data" |
| `K17 web only` | the title given, "This screen is on the web. Open the app in a browser to use it.", "Back" to `back.href`, no button |
| `K17 not found` | title "Not found", "There's nothing at this address.", "Back" to `/`, no `ErrorState.icon` |

- [ ] **Step 2: Run** `AccountScreen fixed`. **Step 3: Implement.**
- [ ] **Step 4: The document.** The Account row gains the signed-out state; the Web only row keeps its look; a row "Not found". `## Words`: the Account line "Signed out", the label "Remove saved data".
- [ ] **Step 5: Run** the task checks. **Step 6: Commit** `kit: the account, web only and not found screens`.

---

### Task 10: `DataView` (K16; K8, K11, K12, K14 drawn)

Design: **`DataView`**; DSN-13.

**Files:** Create `kit/src/screens/DataView.tsx`; modify `kit/src/screens/index.ts`, `kit/UI_STANDARD.md`. Test: `DataView.test.tsx`, `DataView.web.test.tsx`, `DataView.ios.test.tsx`.

**Interfaces — produces:** `DataView<T>` with the props of the design's **Package surface**.

**Rules**
- The design's table, in its order. "No network" is `useConnection().online` false; "a further page" is `isFetchNextPageError` or `isFetchingNextPage`.
- An error of kind `ended` is no failed refresh: after a new sign-in it draws no "Couldn't refresh.".
- While a retry of "Couldn't refresh." runs, the banner has no action and says "Trying again…"; once `waking`, "Trying again… The server may be waking up."
- The waking line in place of content is a new `LoadingState`.
- The boundary stands below the component that calls `useQuery`, and tries its content again each time `dataUpdatedAt` changes.

- [ ] **Step 1: Write the failing tests.** The query is a real one over `fakeServer`.

| Test | Asserts |
|---|---|
| `K16 row by row` | one case for each row of the table and each variant in its right column: exact text, whether there is an action and its label, whether the data is under it |
| `K16 the first row wins` | a `404` with no network; a `404` signed out (iOS); data signed out with no network: one "Signed out." banner with no action; data, a failed refresh and no network: "Offline." alone |
| `K16 a 404 with data, retried` | "Try again" shows `loading` while the request is held, `wakingLine` at 5 s, then the data |
| `K16 no data, failed` | "Try again" sends one request and draws the data |
| `K16 a failed refresh, retried` | "Couldn't refresh. Trying again…" with no action; at 5 s "Couldn't refresh. Trying again… The server may be waking up.", announced; a second failure brings back "Showing what was loaded at <time>." and "Try again" |
| `K16 refreshing` | the "Refreshing." banner only once `waking`, and not while only a further page loads |
| `K16 what cannot be drawn` | for a `FlatList` row, `children` and `empty.when` each throwing: "This can't be shown right now.", the error's text nowhere; the server then in full, one "Try again" sends one request and draws the data; when that refresh fails, the message and "Try again" are still there |
| `K16 what cannot be drawn, signed out` (iOS) and `…, no network` | the message with "Sign in"; the message with no action, and the data once the network is back |
| `K16 a refresh keeps the list` | the `FlatList`'s mount count is 1 after a good and a failed refresh |
| `K16 the network returns` | no data, no network: nothing sent; online again, the data with no press |
| `K16 Sign in` (iOS) | in the empty state and in the banner: `/signin`, nothing sent |
| `K16 the time` | loaded today: `timeStyle: 'short'` alone; yesterday: `dateStyle: 'medium'` with it |
| `K8 the first screen` (iOS) | a stored token and a saved trip, the check never answered: the trip is drawn |
| `K11 on screen after a restart` (iOS) | no network, 90 days later, and with another `version` in the app's config: the trip under "Offline." |
| `K12 an older shape` (iOS) | a saved item without a field, read by a `select` that accepts it, no network: drawn |
| `K12 a missing field` (iOS) | a saved item a row cannot read, with a network: the refresh's full answer is drawn with no press |
| `K14 a full disk`, `K14 a read that never settles` (iOS) | the data stays on screen; "Loading saved data…" gives way at 10 s |

- [ ] **Step 2: Run** `DataView`. **Step 3: Implement.**
- [ ] **Step 4: The document.** `## Shared screens` gains a table row for `DataView`: what it draws, in one line for each group of rows, and that a data screen is one. `## Words`: "Refreshing.", and "Trying again… The server may be waking up." beside "Trying again…". `## Layout`: "A data screen draws loading, empty and error with …" says that `DataView` draws them, and the banner line names it.
- [ ] **Step 5: Run** the task checks. **Step 6: Commit** `kit: DataView, every state of a data screen`.

---

### Task 11: `LoadMore` (K24)

Design: **`LoadMore`**; rulings 9 and 10; the brief's paged-list note.

**Files:** Create `kit/src/screens/LoadMore.tsx`; modify `kit/src/screens/index.ts`, `kit/UI_STANDARD.md`. Test: `LoadMore.test.tsx`, `LoadMore.web.test.tsx`, `LoadMore.ios.test.tsx`.

**Interfaces — produces:** `LoadMore(props: { query: UseInfiniteQueryResult<unknown, Error> }): JSX.Element | null`.

- [ ] **Step 1: Write the failing tests.** The list is an infinite query over `fakeServer`, inside a `DataView`.

| Test | Asserts |
|---|---|
| `K24 the five states` | no further page: nothing drawn; no network: "Load more" disabled with "Loading more needs a connection."; loading: "Loading…", and at 5 s the waking `Banner`, announced; failed: "Couldn't load more." with "Try again"; else "Load more" |
| `K24 signed out` (iOS) | a further page: disabled with "Sign in to load more."; none: nothing |
| `K24 a further page that fails` | no `Banner.root`, the rows still there, their mount count unchanged; "Try again" sends that page's cursor alone |
| `K24 a refresh of five pages` | exactly 5 requests, the next sent only once the one before is answered |
| `K24 focus` (web) | with focus on "Load more": after the press it is on "Loading…", after the failure on "Try again", after that press on "Loading…" again |

- [ ] **Step 2: Run** `LoadMore`. **Step 3: Implement.**
- [ ] **Step 4: The document.** `## Shared screens`: `LoadMore`'s row. `## Layout`: "A list pages with …" names `LoadMore`, and a failed page is its `ErrorState` in place of a `failed` toast.
- [ ] **Step 5: Run** the task checks. **Step 6: Commit** `kit: LoadMore, the end of a paged list`.

---

### Task 12: The `auth` configuration and the other starters (G6, three files)

Design: **The server's entries**, Does 3; "Infrastructure and dependencies", Config keys; **The other starters**, steps 1 to 3; the row on app/memlimit_test.go.

**Files:** Modify `config.yml`, `.basetobase/ci/local.yml`, `app/memlimit_test.go`, `.basetobase/patrol/mainline.md`, `.basetobase/CLAUDE.md`, `main_test.go`. Create `.basetobase/ci/sign-in.sh` (mode 755).

**Rules**
- Both files gain an `auth:` section with the nine keys of **Config keys**, without the `auth_` prefix, each with its column's value; `app_redirect_uri` is `exp://app.invalid/auth`. `web_secret` is `""` in both. main.go does not change: it ignores a section it has no field for.
- `startProduction` takes the file's `auth` section out of the copy before it adds `productionAuth`. `productionAuth` and the four rows stay.
- `sign-in.sh`: `set -euo pipefail`, curl alone, against `http://localhost:8080` and the fake on `http://localhost:9100`. It sends `GET /auth/web/start?return=/` with `Sec-Fetch-Site: same-origin`, `Sec-Fetch-Mode: navigate`, `Sec-Fetch-Dest: document` and `Sec-Fetch-User: ?1`; follows `Location` to the fake and then to the callback by hand; and carries the flow cookie itself, since it is `Secure` and the address is not https. It prints exactly two lines, `Cookie: __Host-session=<value>` and `Sec-Fetch-Site: same-origin`. An answer that is not the redirect or the cookie it expects: that answer on stderr, exit 1.
- mainline.md stays at 40 lines or fewer, one rule a line. Its start line begins `` `AUTH_WEB_SECRET=$(openssl rand -base64 48) go run . ``. New lines, all under "when main.go lists `auth.NewService`": first `go run ./pkg/auth/authtest/fakeworkos -addr :9100 -client-id client_test`; run `.basetobase/ci/sign-in.sh` and send both headers it prints on every call; a `401` without them is correct; stop the fake at the end with the app.

- [ ] **Step 1: Write the failing test.** `TestOtherStartersSignIn` (main_test.go): the line of mainline.md that holds `go run .` starts its command with that `AUTH_WEB_SECRET=…`; the file names the fake's command and `.basetobase/ci/sign-in.sh`, and has a line with both `401` and `correct`; .basetobase/CLAUDE.md names `ci/sign-in.sh`; the script exists and is executable. README.md's half is §2's.
- [ ] **Step 2: Run** `go test . ./app -run 'TestOtherStarters|TestCIConfig|TestConfigYML|TestD6' -count=1`. Expected: `TestOtherStartersSignIn` fails.
- [ ] **Step 3: Add `auth` to config.yml alone and run again.** Expected: `TestCIConfigTracksConfigYML` fails on the keys, and `TestD6MemoryLimit`'s three production rows on a repeated `auth`. Then finish the change.
- [ ] **Step 4: Try the script in a throwaway copy,** since this repository's server has no sign-in before §2: `mktemp -d` under the scratchpad, `git archive HEAD`, there give main.go an `Auth` section of eight strings, `auth.NewService`, `&auth.Session{}` and `app.WebApp` over a directory holding a one-line `index.html`; a database of your own on localhost:5434; start the fake and the server. Expected: two lines, `GET /auth/session` with them `200`, and with the fake stopped exit 1. Delete the copy and the database, and stop both programs. Do not print the secret. This is a check of the script and not evidence for the pull request: E9 is, in §2 (BLD-18).
- [ ] **Step 5: Run** `go build ./... && go vet ./... && gofmt -l . && go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./... && REQUIRE_POSTGRES=1 go test . ./app -count=1`. Expected: `gofmt` prints nothing, both packages `ok`.
- [ ] **Step 6: Commit** `config: the auth section, and how the other starters sign in`.

---

### Task 13: The guides, the reasons' check and the whole run

Design: **The guides**, Does 1 to 3; the brief's note on `SignInError`.

**Files:** Modify `kit/CLAUDE.md`, `kit_test.go`. Create `kit/src/client/CLAUDE.md`.

- [ ] **Step 1: Write the failing test.** `TestKitSignInReasons` (kit_test.go): with `go/parser` over pkg/auth's files but its tests, collect the values of the `FailReason` constants and the string literals given to `signInPath`. Each must be in the `signInErrors` list of `kit/src/client/reasons.ts`, and that list must be the design's six, in order. Fail when nothing was collected. A server reason the kit lacks would silently read as `unavailable`.
- [ ] **Step 2: See it fail** by taking `not_allowed` out of the list for one run; put it back.
- [ ] **Step 3: `kit/CLAUDE.md`.** `## Architecture rules` gains the six lines of **The guides**, Does 1, word for word. After "Adding a component", one line: a new shared screen or `DataView` state is its code in `src/screens/`, its row in `kit/UI_STANDARD.md` and its K test. The first paragraph names the client and the screens. Traps gains: a change that must be drawn before a browser's handler returns goes through `drawNow`; the gate covers the `Stack` by its `layout`, since a `Stack` that unmounts forgets its place; the query library reports by a timer, so a test does `await pass(0)`.
- [ ] **Step 4: `kit/src/client/CLAUDE.md`,** at most a screenful: everything leaves through `send`; the order in which a session ends, with ruling 6's on the phone; when saving is on; `internals.ts` is the screens' and never an app's; the test helpers in `kit/test/` for the server, the browser and the phone.
- [ ] **Step 5: Read `kit/UI_STANDARD.md` whole** against the design's row on it in "Fit with existing features", and check that each named row, word and rule is there and that no sentence still says otherwise ("The kit's four", "the four screens", "no other dependency").
- [ ] **Step 6: Run everything CI runs.**

```bash
env -u AI_AGENT -u CLAUDECODE make check-kit
go build ./... && go vet ./... && gofmt -l . && go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...
make check-api && REQUIRE_POSTGRES=1 go test ./... -count=1
git status --short && git diff --stat origin/main -- docs/superpowers/specs
```

  Expected: every suite passes, `gofmt` prints nothing, and the last line of output shows no design file and no stray file.
- [ ] **Step 7: Commit** `kit: the client's rules and guides`.

---

## Coverage

**The design's tests**

| Test | Task |
|---|---|
| K1, K2, K3, K5 | 3; K1's `createClient` through 4 and 6; K5's hook 7 |
| K4 | 4; drawn 7, 8 |
| K6 | 3, 4, 6; the toast 7 |
| K7 | 4; drawn 7 |
| K8 | 5, 6; drawn 10 |
| K9 | 6 |
| K10 | 6; drawn 7, 9 |
| K11, K12, K14 | 5, 6; drawn 10 |
| K13 | 5, 6 |
| K15, K18 | 7 |
| K16 | 10 |
| K17 | 8, 9 |
| K23, K27 | 1 |
| K24 | 11 |
| K26 | 2; in use 9 |
| G6, but README.md's half | 12 |

**The lines the design's review handed to the plans, for this part**

| Line | Where |
|---|---|
| FUN-15, FUN-19, FUN-20, UX-19 | ruling 7; Tasks 5, 10 |
| SEC-22, SEC-23, FUN-18, and the K10 and K13 notes on them | ruling 6; Tasks 5, 6, 9 |
| DSN-12, DSN-18 | Task 7, `the background` |
| DSN-13, DSN-19, UX-16 | Task 10, `K16 a failed refresh, retried` |
| DSN-14 | Task 8, `K17 a banner leaves` |
| UX-17 | ruling 9; Task 11 |
| UX-21 | Tasks 4, 8 |
| UX-22 | ruling 10; Tasks 2, 11 |
| QLT-8 | `DataView` and `LoadMore` are in `src/screens/`, so UI3 and the inventory do not see them; their rows are under `## Shared screens` (Tasks 10, 11) |
| BLD-18 | Task 12, Step 4 |
| Test files under `kit/src/`; UI5 where it is | Global Constraints; Task 1 |
| `SignInError` against the server's reasons | Task 13 |
| `pagehide` before the handler returns; `429` on the first check | Tasks 7, 4 |
| `Retry-After` 0, 31, a word, 1, 30 | Task 3 |
| Two sign-outs at once; a timeout and a network failure | Tasks 4, 6 |
| The dialog's message after a failure, and what is announced; the toast that leaves | Tasks 2, 9 |
| `404` with data retried; data that threw, signed out, offline and after a failed retry | Task 10 |
| The write rate; every query stale, one request; five pages, five requests | Tasks 5, 6, 11 |
| The front sends one check; leaving `/signin` after the sheet; a server with no phone sign-in | Tasks 6, 8 |

**Left for a later part**
- §2: BLD-13, BLD-15, BLD-16, BLD-20, BLD-21, BLD-24, INF-9, UX-11, SCL-7, SCL-13, DSN-16, QLT-12 to QLT-16, SEC-27, FUN-21's text, the E, G5, K19 and R1 notes, README.md's half of G6, and running `sign-in.sh` as E9.
- §3: GOAL-19, GOAL-23, GOAL-29, INF-7, INF-8, INF-10, INF-13 to INF-21, SEC-15, SEC-21, SEC-26, SEC-29, SEC-31, FUN-17, BLD-22, BLD-27, the K22 and P notes.
- §4: the E7 note. thetraveler's own: GOAL-21, GOAL-27, GOAL-31, GOAL-33, SCL-8, SCL-15, SEC-28, the H1 and H4 notes.

**Checked by trial runs on 2026-12-31,** in a scratch copy, not committed (Node 22.23.5, pnpm 12.30.1): Task 1's install under strict peers; its web environment with every web test of the kit but the UI5 cases Task 1 rewrites; `openapi-fetch` under both presets; rulings 1, 2 and 3; `ThemeProvider` around the `Stack`; both error boundaries through `drawApp`; `dismissTo` with a query; and that a refetch of five pages is one request at a time. Nothing here ran in a browser or on a device.

## Departures from the design

1. **A sign-out clears the saved copy before it deletes the keychain item,** where **Ending a session**, step 3, names the item first, and step 6 makes `saved` true after `expired` alone. With storage refusing, `saved` is now true after a sign-out too (ruling 6). Reason: settled in the review and handed to this plan (SEC-22, FUN-18).
2. **On the phone the app goes to `/` after the clearing and not before it.** The design's step 3 lists going to `/` first. Reason: the clearing waits on storage, and `/` would be drawn, and would fetch, for a person whose session is over.
3. **Opening the saved copy has a limit, 10 s,** a constant the design's table lacks (ruling 7). Reason: FUN-15 asks that a read that never settles opens the gate, and names no number. **Clearing it has the same limit** (ruling 6), where **The saved copy**, step 4, waits for a write in progress with none. Reason: storage that never answers would keep the sign-out busy, and the token in the keychain, with no end.
4. **The gate covers the `Stack` through its `layout`, and puts a nested route's address back** (ruling 1), where the design's probe drew the sign-in screen "in place of the `Stack`". Reason: the probe started signed out. With a session that ends later, the router loses the address that E5 and K4 ask to keep.
5. **`LoadMore` has a sixth state, "Sign in to load more.",** where its step 1 draws nothing while signed out. Reason: UX-17, settled in the review.
6. **"Couldn't refresh." has a second retry message, "Trying again… The server may be waking up."** Reason: DSN-13, settled in the review.
7. **`Button` gains `id` and `ErrorState` `actionId`,** where the design calls `ConfirmDialog` the `ui` part's one change. Reason: UX-22 needs one `id` on both buttons, and neither had one.
8. **`kit/UI_STANDARD.md` said that a failed "Load more" is a `failed` toast; that line changes.** The notes for this plan say that the document wins where the kit moved on. Here it does not. Reason: **`LoadMore`**, step 4, and K24 ask for an `ErrorState`, and the ruling on UX-22 names its "Try again".
9. **`WebOnlyScreen` has a fixed document title** (ruling 11). Reason: lint, as built, refuses a computed one.
10. **UI5 and its helper are in `kit/src/peers.test.ts` and `kit/test/peers.ts`,** where the design says "a test in `kit/test/`". Reason: as the kit was built, jest reads `src/` alone.
11. **`pnpm-workspace.yaml` and `.gitignore` do not change.** The design's table lists both. Reason: their lines are the fixture's and the generated types', which are §2's.
12. **`refresh` reads its own `401`** (ruling 5), where **`send`**, step 6, allows that to the two sign-out calls. Reason: only the check can tell a first visit from a session that ended.
13. **The toast gains `clear()`, and `kit/UI_STANDARD.md` the rule "A page the browser keeps for Back (web) loses its toast at once",** where the design calls `ConfirmDialog` the `ui` part's one change. Reason: a toast is drawn above the gate, so closing the gate on `pagehide` left its message, which can hold the person's data, on the page the browser keeps (**Sign-in on the web**, step 6), and `dismiss()` leaves with an animation that the browser may freeze.
14. **`send` gives the credential to the app's own origin alone, and only that origin's `401` ends the session,** where **`send`**, steps 1 and 5, speak of every request. A request to another host is sent with no credential, signed out too, and its `401` is an answer; so is the `401` of another host that the app's own server redirected the request to. Reason: a call that overrides `baseUrl` would hand a third party the phone's 30-day token, and a third party's `401` would sign the person out.
15. **The phone sends its code to the token route a second time** after a `503`, a `504` or a dropped connection, where **Sign-in on the phone**, Fails, ends any failure of step 5 as `unavailable` and K9 names a `503` alone. The wait is the first of "Query retries" or the answer's `Retry-After`; the second request is sent only within the code's 60 s, a constant the design's table lacks; and both end within one "Request limit", so a first request that timed out is not repeated. A `503` twice is still `unavailable`. Reason: pkg/auth/CLAUDE.md, "Rules for the phone app", asks for it: after a `504` the code may be spent, and a `400` to the retry says so.
16. **`DataView` has a rule for a query's placeholder data,** which the design's table does not name: it is drawn, with no banner, in the place of `LoadingState` `loading` alone, and for every other row it is no data. Reason: it has no loading time, so the "Offline." and "Refreshing." banners said that it was loaded in 1970, and with no network it would pass for the person's own data.
17. **While saving is on, a query the app removes, or resets to no data, loses its saved item,** where **The saved copy**, step 3, names writes alone and Task 5 says that a removed query writes nothing. A failed refresh still removes nothing, and so does anything while saving is off. A clearing that fails (**The saved copy**, step 4) writes what was scheduled, removals included, where it threw that away. Reason: the item of a query the app had removed, such as a trip the person deleted, was put back in the cache at the next start.
18. **A write pressed on a phone that is signed out over saved data shows a `failed` toast, "Sign in to do this.",** where **Hooks** says that an `ended` error shows nothing and K6 that a request that fails after the `401` leaves no toast. The request that got the `401`, and every other request a session's end cut off, still show nothing, and so does the web. The toast leaves when the person signs in. Reason: the design has no words for this press: **`send`** refuses it unsent as `ended`, so the button did nothing that the person could see.
19. **While a phone clears itself after a sign-out, the person's screens show no failure for the session that ended.** Departures 1 and 2 keep the state `signedIn`, and every screen mounted, from the moment the token goes until storage has answered, which can take the 10 s of departure 3; the design has no such wait, since its **Ending a session** runs in one step. Through it the person sees the design's busy sign-out (**Shared screens**, `AccountScreen`), then the sign-in screen, or what departure 1 says when the clearing fails. So, while the state is `signedIn`: **`DataView`**'s row "No data, any other failure" does not apply to an `ended` error, and its "No data, fetching" row stays; **`LoadMore`**, step 4, does not apply to one, and step 3's busy button stays, which cannot be pressed; and the toast of departure 18 is shown only while the state is `signedOut`, so a write pressed in the wait is refused unsent and shows nothing, as **Hooks** says of every `ended`. The web has no such wait. Reason: the `ended` rejections drew and announced "Couldn't load…" and "Couldn't load more." behind the busy dialog, and a write pressed then left "Sign in to do this." on the sign-in screen, where nothing took it away.
20. **`@types/react-dom` is a `devDependency` of the kit,** which the design's package table does not list. Reason: `flush.web.ts` imports `flushSync` from `react-dom`, and the type check fails without its types. It is not installed by an app.
21. **`TestKitSignInReasons` (kit_test.go) is a Go test the design does not list** (Task 13). Reason: the design has the kit repeat pkg/auth's sign-in reasons by hand; the test fails when the two lists differ, so a reason added on one side is seen.
