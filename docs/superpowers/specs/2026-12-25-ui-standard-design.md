# The UI standard and the kit's components

- Size: full
- Status: in review
- From: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm. The look carries over from the unapproved draft "App standard and Expo starter" (branch `claude/sleepy-babbage-yagb39-expo-design`, commit ba7f382, docs/superpowers/specs/2026-12-03-app-standard-and-expo-starter-design.md), which three designs now split ("Decisions").

Outside sources, all read 2026-12-25, are cited by these short names:

- `sdk`: `bundledNativeModules.json` in https://registry.npmjs.org/expo/-/expo-58.1.5.tgz, the versions Expo SDK 58 pins.
- `expo-go`: https://raw.githubusercontent.com/expo/expo/sdk-58/apps/expo-go/package.json, what the Expo Go app is built from.
- `rnw`: `src/` in https://registry.npmjs.org/react-native-web/-/react-native-web-0.21.4.tgz.
- `router`: https://registry.npmjs.org/expo-router/-/expo-router-58.1.2.tgz.
- `dtp`: https://registry.npmjs.org/@react-native-community/datetimepicker/-/datetimepicker-9.2.1.tgz.
- `rn`: https://registry.npmjs.org/react-native/-/react-native-0.88.2.tgz.
- `lucide`: https://registry.npmjs.org/lucide-react-native/-/lucide-react-native-1.96.0.tgz.
- `template`: https://registry.npmjs.org/expo-template-default/-/expo-template-default-58.0.41.tgz.
- `wcag`: files under https://raw.githubusercontent.com/w3c/wcag/main/.
- `aria`: https://raw.githubusercontent.com/w3c/aria/main/index.html, the source of the WAI-ARIA editor's draft.
- `mdn`: files under https://raw.githubusercontent.com/mdn/content/main/files/en-us/, the source of MDN's pages.
- `probe`: a throwaway pnpm workspace built and run that day (Node 22.23.5, pnpm 12.30.1, Linux) with the versions under "Infrastructure and dependencies". It is not committed; its findings are recorded only here.
- `probe2`: a second throwaway run made the same day for the answers to review round 1: ESLint 10.17.0 with typescript-eslint 8.77.0's parser over new fixture files, and Node 22.23.5's URL parser with `expo-router` 58.1.2's own `build/matchers.js`. It is not committed either.
- `probe3`: a third throwaway run made the same day for the answers to review round 2: the same ESLint and parser over further fixture files; jest 30.5.2 under both `jest-expo` 58.0.18 presets on Node 22.23.5, started with a `TZ`; and the same `build/matchers.js`. It is not committed either.
- `chrome`: a throwaway run made the same day in headless Chrome for Testing 158.0.8127.88 on Linux, driven by Playwright: arrow keys pressed on a focused, closed, three-option `<select>`. It is not committed either.

## What we're building

One written UI standard that every app's screens follow, and the package that carries it. It is for the people who use an app built on the framework (first the owner, on thetraveler), for Claude, which builds every screen, and for the design lens, which reviews every design that adds one.

1. **The package.** `kit/`, the package `@simplegoapp/kit`, in a pnpm workspace at the repository root. It ships TypeScript source for Expo: the web and iOS from one code base. This design creates the package and its `ui` part: the tokens and 26 components.
2. **The document.** `kit/UI_STANDARD.md`: the tokens, the contrast pairs, the components and their states, the icons, and the rules for layout, motion, accessibility, words and platforms.
3. **The checks.** Lint rules (`uiRules`) that fail a screen that styles itself and a component that writes a colour or a size outside the tokens, as far as syntax shows it; tests that the document equals the code; contrast recomputed from the tokens; a behaviour test per component; and a `## UI standard` block in the design lens.
4. **CI.** A `kit` job: install, type-check, lint, and the tests under the web and iOS presets.

## Why

**Problem.** The owner ruled that every app's screens follow one written design standard, "so all ui elements are consistent" (2026-12-03). Nothing in the framework draws a client screen: the repository holds no `kit/` or `client/` file (`git ls-files` at 5e1ebaf), and its only TypeScript is `basetobase/`, which the owner kept outside ("Decisions"). Without the standard, each screen would choose its own colours, sizes, states and words.

**Why now.** thetraveler's planner and itinerary are the next screens to be designed, and the app client design (in review) builds its sign-in, account and sample screens from these components.

**Success.** On the code PR the `kit` job passes with every test in "How we'll know it works"; the document's tables equal the tokens and the exports (UI1, UI3); every colour pair meets its floor (T2); a fixture screen with a one-off style and a fixture component with a literal colour both fail lint (UI2).

## Goals, non-goals, anti-goals

Goals:

1. One token set, with a light and a dark value for every colour, is the only source of colour, type, spacing, radius, line width, shadow, motion and layout widths. Lint holds that as far as syntax shows it; **What lint cannot catch** names what passes and what catches it. Done: T1, UI1, UI2.
2. Every colour pair the standard uses meets its WCAG floor in both schemes. Done: T2.
3. The kit exports the components in **Components**, each with its states, keyboard behaviour, accessible name and touch-target size. Done: UI3, C1-C18.
4. A screen that passes a style, spreads props onto an element or imports a drawing primitive fails lint. Done: UI2. What syntax cannot show (a styled component from another package, among others) is listed in **What lint cannot catch** with what catches it.
5. An app can add a component without a framework change, and that component is held to the same tokens and the same duty to write down its states. Done: UI2 (the component rules), UI4, R1; the app's own `checkInventory` test is the app client design's to add (**What exists, and what changes**).
6. The three answers the draft left open are settled: the dialog's fill and backdrop (**Overlays**), a current-page state for header links (**Component states**), and motion (**Motion**). Done: C2, C13, C14, T5.
7. The kit runs in App Store Expo Go and on the web: it needs no native module outside Expo Go's SDK 58 set. Done: UI5, UI6, and the C tests, which run under both presets except where a line names one (the web's keyboard, focus and document title have no iOS counterpart).
8. Every design that adds or changes an Expo client screen can be reviewed against the standard, an app's first client design included. Done: R1, which holds the block's wording in the lens. That a lens then applies it is the panel's own behaviour, which no test here runs.

Non-goals:

- The kit's non-visual parts (API client, sign-in, saved cache, providers), the shared screens' code and data, the starter app, the web export, EAS Update and the TypeScript rules of the other lenses: the app client design.
- Drag-and-drop behaviour. The kit gives the handle and the looks; the app that needs dragging builds it.
- thetraveler's own components (a day column, a stop card, a travel line).
- Android, and a theme switch (owner, "Decisions").
- `basetobase/`, the server-rendered pages and recruiter's brief email (owner, "Decisions").
- A browser or device run of the components. No app exists to run them in until the app client design's starter; "How we'll know it works" says what that run must measure.
- Custom fonts, right-to-left layout, translation, charts and maps.

Anti-goals:

- The document and the code disagreeing on a token, a component or icon name, a state's look, a contrast pair or a peer package (UI1, UI3, C16, T2 and UI5 prevent it). The document's Overlays and Drag looks tables and its rule lists are prose that no test reads; **`kit/UI_STANDARD.md`**'s Bounds says who reads them.
- A colour pair below its floor in either scheme (T2 for every listed pair; C16 holds every pair a state draws to the list).
- Meaning carried by colour alone in a kit component (**Accessibility** names the second cue for each; C2, C7, C8, C10 and C14 check them).
- A native module in the kit that App Store Expo Go does not bundle (UI5, against a committed copy of Expo Go's list).
- A recurring manual step for the owner, or any spend ("Infrastructure and dependencies").

## Fit with existing features

**What exists, and what changes**

| Thing | Change, and what its existing users see |
|---|---|
| Repository root | New `package.json` (private, its `"packageManager"` naming the pnpm version **the `kit` job** installs), `pnpm-workspace.yaml` (`packages: [kit]`, the two peer settings of **No automatic peers** under "Infrastructure and dependencies", and `allowBuilds` under "Security") and `pnpm-lock.yaml`. `node_modules/` is already ignored (.gitignore:1). |
| `kit/` | New. It carries its own `kit/go.mod` (`module github.com/aghchan/simplegoapp/kit`), as `basetobase/` does to stay out of `go ./...` and module zips (basetobase/CLAUDE.md:5, basetobase/go.mod:1). An app that requires the framework's Go module downloads no kit file. |
| Go build and tests | Unchanged. The `verify` job (.github/workflows/ci.yml:9-21) never installs Node packages. After a local `pnpm install`, `go list ./...` still lists only Go packages: pnpm keeps every package's files under `node_modules/.pnpm`, a dot directory Go skips (probe: a module with this workspace installed listed one package, while `node_modules/.pnpm/flatted@3.6.1/node_modules/flatted/golang/pkg/flatted/flatted.go` existed). |
| `.github/workflows/ci.yml` | Gains **the `kit` job**. `verify` and `plugin` (:9-30) and the triggers (:2-7) are unchanged. |
| `Makefile` (:1-10) | Gains **`check-kit`**. `api`, `check-api` and `test` are unchanged. |
| `plugins/standard/skills/system-design/lenses/bluebird.md` (14 non-empty lines) | Gains **the design lens block**. A design whose screens are all in `basetobase/`, server-rendered pages or email is reviewed as before: the block's second line keeps it off them. |
| `plugins/standard/.claude-plugin/plugin.json` (:3, `0.6.0`) | The minor version rises above main's at merge, since account sync pulls only new versions (plugins/CLAUDE.md:12). `versionFloor` (plugins/standard/standard_test.go:35, `0.1.0`) rises to `0.6.0`, so the manifest test that is already there (:982-983) fails a version that did not rise. |
| `plugins/standard/standard_test.go`, `plugins/standard/doc.go` (:1-8), `plugins/CLAUDE.md` (:13) | R1, and the coverage lines name the block. |
| `CLAUDE.md` (root; :10-15, :50-51) | The commands gain `make check-kit`; a line points to `kit/CLAUDE.md`, the new directory's guide. |
| `basetobase/` | Untouched and outside the workspace: it is its own npm package with its own lockfile and CI job (.github/workflows/basetobase-ci.yml:25-33). Its dashboard keeps its own look: its colours and fonts are CSS variables (basetobase/dashboard/src/theme.css:1-34), and its components are React DOM elements styled by class (basetobase/package.json:25-26; basetobase/dashboard/src/components/ActionButton.tsx:36, with `.btn` at basetobase/dashboard/src/theme.css:411). |
| Server-rendered pages (app/page/CLAUDE.md:1-8) | Untouched; outside the standard. |
| The app client design (in review) | Adds the kit's other parts to this package and builds its screens from **Components**. This design asks eight things of it: it wraps `UIProvider`; it builds the three shared screens to **Shared screens**; it spreads `uiRules` in the starter and gives the starter a `checkInventory` test over its addendum; it includes the kit in the app's Metro and jest transforms, with the two `tsconfig` settings of **The package**; its API client times out every request (**`ConfirmDialog`**, Fails); its sign-out calls `useToast().dismiss()` (**Toast**, Applies); it states which identifiers its URL paths carry, since this design's rule covers titles only ("Security"); and it makes the browser run and the first device run named under "How we'll know it works". |

Duplication: none. No Go code draws an Expo component, and the only TypeScript is the dashboard's ("Why"), which imports neither `react-native` nor `expo` (`git grep` over `basetobase/` at 5e1ebaf found neither). What its components are is in the `basetobase/` row above; they stay as they are (owner).

**The draft's open challenge lines in this scope** (its review record closed none of them):

| Line | Answered by |
|---|---|
| DSN-3 secondary button border on its hover fill | **Contrast pairs**: `border` on `surfaceHover`, 3.20 and 3.08 |
| DSN-4 colours with no token or pair | **Tokens** (`scrim`), **Overlays**, and a pair in **Contrast pairs** for every fill a component draws on |
| DSN-5 button variants and the one primary on three screens | **Shared screens** |
| DSN-6 no current-page state | **Component states**, `Header` link |
| DSN-7 where the disabled reason goes at 320 px | **Components**, `Button`: under the button |
| DSN-8 sign-in and sign-out wording | **Words** |
| UX-4 `ConfirmDialog` after Confirm, on failure, on iOS, at 320 px | **`ConfirmDialog`**; **Overlays** |
| UX-3 and UX-8, the look only (a confirming dialog; the busy button) | **`ConfirmDialog`**; **Components**, `Button`; the flow is the app client design's |
| FUN-12, the keyboard and focus rules | C1-C14 |
| BLD-7 (the `Tokens` type, the app name), BLD-9 (the pnpm steps), QLT-8 (the module boundary), INF-3 (Node and pnpm versions), each as far as the kit goes | **Package surface**, `UIProvider`, **the `kit` job**, `kit/go.mod` above |

UX-2, UX-5, UX-6 and UX-7 are about the starter's order screens and belong to the app client design.

**The package** (in `kit/`)
- Is: `kit/package.json` with `"name": "@simplegoapp/kit"`, `"version": "0.0.0"`, `"private": true`, `"main": "src/index.ts"`, `"sideEffects": false`, and `"exports"` for `.` (`src/index.ts`), `./eslint` (`eslint.js`), `./standard-check` (`src/standard-check.ts`), `./gallery` (`src/gallery/Gallery.tsx`) and `./UI_STANDARD.md`. It has no `dependencies`; its `peerDependencies` and `devDependencies` are the rows of "Infrastructure and dependencies". Beside it: `tsconfig.json` extending `expo/tsconfig.base`, `jest.config.js` with one project per preset (`jest-expo/ios`, `jest-expo/web`), `eslint.config.js`, `CLAUDE.md`, `UI_STANDARD.md`, `expo-go.json` (UI5) and `go.mod`.
- Inputs: None, because it is configuration.
- Does: ships source, not builds ("Decisions"); the app's Metro and jest-expo compile it. Platform files use Metro's `.web.tsx` and `.native.tsx` endings. Scripts: `typecheck` (`tsc --noEmit`), `lint` (`eslint .`) and `test`, which is `TZ=America/Denver jest && TZ=Pacific/Auckland jest DateField.zones`: the whole suite in one time zone, then the one file `src/ui/DateField.zones.test.tsx` in a second (C9).
- Fails: a type error, a lint error or a failed test fails its script, and so the `kit` job.
- Bounds: two findings of the probe shape the config. TypeScript 6 loads no `@types` package unless `"types"` names it, so `tsconfig.json` sets `"types": ["jest", "node"]`: the tests that read the document and `package.json` (UI1, UI3, UI5-UI7) need Node's types. And `tsc` resolves `./Icon` to `Icon.native.tsx` or `Icon.web.tsx` only with `"moduleSuffixes": [".native", ".web", ""]`. A third finding, of probe3, shapes the `test` script: a test cannot change its own time zone, so the zone is set before the process starts. The script is POSIX shell, which the runner and macOS both have.
- Applies: this repository. How an app installs it from git and compiles it is the app client design's.
- Tests: J1, and UI7 for the `exports` paths and the `test` script.
- Sources: `template` `package.json` (TypeScript `~6.0.3`) and `tsconfig.json`; probe (both presets ran a TypeScript component test from this layout; `tsc` passed with `"types": ["jest"]` and the suffixes, and failed without them). `tsc` with `node` added to `"types"` was not run; J1's type-check proves it. probe3, under both presets: in a run started with `TZ=UTC`, assigning `process.env.TZ = 'Pacific/Auckland'` inside a test left `getTimezoneOffset()` at 0; a run started with `TZ=America/Denver` gave 420 at noon on 2027-03-13 and on 2026-11-01, and 360 on 2027-03-14 and on 2026-10-31; one started with `TZ=Pacific/Auckland` gave −780 at noon on 2027-01-15, which was 2027-01-14T23:00Z. Jest's worker processes had the zone of the run, with two workers and in band.

**Package surface** (`kit/src/ui/index.ts`, re-exported by `kit/src/index.ts`). Props beyond these are in "Left to the builder".

```ts
type Space = 0 | 4 | 8 | 12 | 16 | 24 | 32 | 48;
type Option = { value: string; label: string };
type Action = { label: string; onPress: () => void };
type Field = { label: string; error?: string; disabled?: boolean };
type Value = { value: string; onChange: (value: string) => void };
type Busy = { busy?: false } | { busy: true; busyLabel: string };
type IconNode = [tag: string, attributes: Record<string, string>][];
type IconProps = { size?: 16 | 20 | 24; tone?: 'text' | 'muted' | 'primary' | 'danger'; label?: string };

export type Tokens = {
  color: Record<'bg'|'surface'|'surfaceHover'|'text'|'muted'|'border'|'primary'|'primaryHover'|'primaryPressed'|'onPrimary'|'danger'|'dangerHover'|'onDanger'|'focus'|'bannerBg'|'bannerText'|'disabledBg'|'disabledText'|'scrim', string>; // '#RRGGBB' or '#RRGGBBAA'
  type: Record<'caption'|'label'|'body'|'title'|'heading', { fontSize: number; lineHeight: number }>;
  weight: { regular: 400; strong: 600 };
  space: { 4: 4; 8: 8; 12: 12; 16: 16; 24: 24; 32: 32; 48: 48 };
  radius: number;
  line: { border: number; ring: number; ringOffset: number };
  size: { target: number; iconSmall: number; icon: number; iconLarge: number };
  layout: { gutter: number; gutterWide: number; textMax: number; columnMin: number; columnMax: number; wide: number; overlayMax: number };
  shadow: { overlay: { color: string; opacity: number; x: number; y: number; blur: number } };
  motion: { enter: number; exit: number; move: number; shift: number;
    easeOut: readonly [number, number, number, number]; easeIn: readonly [number, number, number, number]; easeInOut: readonly [number, number, number, number] };
  time: { toast: number };
};
export type IconName = 'add' | 'close' | 'back' | 'chevronDown' | 'chevronRight' | 'more' | 'edit' | 'delete' | 'check'
  | 'grip' | 'moveUp' | 'moveDown' | 'calendar' | 'clock' | 'error' | 'external';
export const tokens: { light: Tokens; dark: Tokens };
export function useTokens(): Tokens;
export function useLayout(): { wide: boolean };
export function useMotion(): { enter: number; exit: number; move: number };
export function useToast(): { show(toast: { message: string; kind?: 'done' | 'failed'; action?: Action }): void; dismiss(): void };
export function useDragStyles(): { item: ViewStyle; origin: ViewStyle; target: ViewStyle; line: ViewStyle };
export function createIcon(node: IconNode): (props: IconProps) => JSX.Element;
export function UIProvider(props: { appName: string; children: ReactNode }): JSX.Element;

export function Screen(props: { title: string; documentTitle?: string; back?: { href: string }; width?: 'text' | 'full';
  scroll?: boolean; children: ReactNode }): JSX.Element;
export function Header(props: { links: { href: string; label: string }[] }): JSX.Element;
export function Heading(props: { children: string }): JSX.Element;
export function Text(props: { variant?: 'caption' | 'label' | 'body' | 'title'; weight?: 'regular' | 'strong'; tone?: 'text' | 'muted' | 'danger'; children: ReactNode }): JSX.Element;
export function Icon(props: { name: IconName } & IconProps): JSX.Element;
export function Button(props: { label: string; onPress: () => void; variant?: 'primary' | 'secondary' | 'danger' }
  & ({ disabled?: false; busy?: false }
    | { disabled: true; disabledReason: string; busy?: false }
    | { busy: true; busyLabel: string; disabled?: false })): JSX.Element;
export function IconButton(props: { icon: IconName; label: string; onPress: () => void; id?: string }): JSX.Element;
export function DragHandle(props: { label: string; onPress: () => void; id?: string }): JSX.Element;
export function LinkButton(props: { label: string } & ({ href: string; external?: boolean } | { onPress: () => void })): JSX.Element;
export function TextField(props: Field & Value & { placeholder?: string; maxLength?: number; onSubmit?: () => void }): JSX.Element;
export function TextArea(props: Field & Value & { placeholder?: string; maxLength?: number; rows?: number }): JSX.Element;
export function Select(props: Field & { value: string | null; options: Option[]; onChange: (value: string) => void; placeholder?: string }): JSX.Element;
export function DateField(props: Field & Value & { min?: string; max?: string; required?: boolean }): JSX.Element;
export function TimeField(props: Field & Value & { min?: string; max?: string; required?: boolean }): JSX.Element;
export function SegmentedControl(props: { label: string; value: string; options: Option[]; onChange: (value: string) => void }): JSX.Element;
export function Card(props: { padding?: 12 | 16; children: ReactNode }): JSX.Element;
export function ListRow(props: { title: string; detail?: string } & ({ href: string } | { onPress: () => void })): JSX.Element;
export function Banner(props: { word: string; message?: string; action?: Action }): JSX.Element;
export function Stack(props: { gap?: Space; children: ReactNode }): JSX.Element;
export function Row(props: { gap?: Space; align?: 'start' | 'center' | 'between'; children: ReactNode }): JSX.Element;
export function Columns(props: { label: string; children: ReactNode }): JSX.Element;
export function ConfirmDialog(props: { open: boolean; title: string; message?: string; confirmLabel: string; danger?: boolean;
  error?: string; onConfirm: () => void; onCancel: () => void } & Busy): JSX.Element;
export function ChoiceDialog(props: { open: boolean; title: string; options: Option[]; value: string | null;
  onChoose: (value: string) => void; onClose: () => void }): JSX.Element;
export function EmptyState(props: { message: string; action?: Action }): JSX.Element;
export function ErrorState(props: { message: string; action: Action }): JSX.Element;
export function LoadingState(props: { label: string; rows?: number }): JSX.Element;

// @simplegoapp/kit/eslint          export const uiRules: Linter.Config[];
// @simplegoapp/kit/standard-check  export function checkInventory(markdown: string, exported: string[]): string[];
// @simplegoapp/kit/gallery         export function Gallery(): JSX.Element;
```

The `Tokens` type is public API: app components read it, so renaming a member is a breaking change for every app ("Decisions").

- `space` is keyed by its value (`t.space[12]`), matching the `Space` type that `Stack` and `Row` take. 0 is in `Space` and is not a member of `space`.
- A `type` entry uses React Native's style names, so `...t.type.body` spreads into a style.
- Weights are numbers.
- An easing is the four control numbers `[x1, y1, x2, y2]`; a component turns them into `Easing.bezier(...)` or a `cubic-bezier()` string.
- The Font row of **Tokens** is prose: there is no `font` member, and lint forbids `fontFamily`.

**Tokens** (`kit/src/ui/tokens.ts`, the only file where a colour value or a size is written). Light and dark follow the device; there is no theme switch (owner).

| `color.` | Light | Dark |
|---|---|---|
| `bg` | `#FFFFFF` | `#0F1115` |
| `surface` | `#F4F5F7` | `#1A1D23` |
| `surfaceHover` | `#E9ECF0` | `#252932` |
| `text` | `#1A1D21` | `#E8EAED` |
| `muted` | `#555E69` | `#A7AFB9` |
| `border` | `#7B848F` | `#6B7480` |
| `primary` | `#1D5BC9` | `#8AB4FF` |
| `primaryHover` | `#174AA6` | `#A9C8FF` |
| `primaryPressed` | `#123B85` | `#C6DAFF` |
| `onPrimary` | `#FFFFFF` | `#0F1115` |
| `danger` | `#B42318` | `#FF8F85` |
| `dangerHover` | `#8F1C13` | `#FFB0A8` |
| `onDanger` | `#FFFFFF` | `#0F1115` |
| `focus` | `#1D5BC9` | `#8AB4FF` |
| `bannerBg` | `#FFF3CD` | `#3B2F00` |
| `bannerText` | `#5C4400` | `#FFE08A` |
| `disabledBg` | `#E4E7EB` | `#2A2E35` |
| `disabledText` | `#5E6772` | `#A7AFB9` |
| `scrim` | `#0F111599` | `#000000B3` |

The first 18 are the draft's. `scrim` is new: the last two digits are the opacity, 0x99 / 255 = 60% and 0xB3 / 255 = 70%.

| Token | Value | Working or reason |
|---|---|---|
| Font | the system font | No font file is loaded, and `Tokens` has no `font` member. |
| `type.caption`, `type.label`, `type.body`, `type.title`, `type.heading` | `fontSize`/`lineHeight` 13/18, 14/20, 16/24, 20/28, 24/32 px | The draft's scale. |
| `weight.regular`, `weight.strong` | 400, 600 | The draft's. |
| `space.4` to `space.48` | 4, 8, 12, 16, 24, 32, 48, each keyed by its value | The draft's scale. |
| `radius` | 8 | The draft's one value. |
| `line.border`, `line.ring`, `line.ringOffset` | 1, 2, 2 | The draft's border and focus ring: 2 px solid `color.focus`, 2 px outside the component. |
| `size.target` | 44 | The smallest touch target (`wcag` understanding/21/target-size-enhanced.html:14). |
| `size.iconSmall`, `size.icon`, `size.iconLarge` | 16, 20, 24 | 20 sits in a 44 px target with 12 px around it; 16 beside `caption` and `label` text; 24 beside a title. |
| `layout.gutter`, `layout.gutterWide` | 16, 24 | The side margin below and from `layout.wide`. |
| `layout.textMax` | 720 | The draft's cap on a single column. |
| `layout.columnMin`, `layout.columnMax` | 280, 400 | 280 is the widest column a 320 px window shows whole: 320 − 2 × 16 = 288. 400 is chosen: wider columns leave short lines of card text stranded. |
| `layout.wide` | 640 | The narrowest window that holds two columns: 2 × 280 + 16 + 2 × 24 = 624. |
| `layout.overlayMax` | 480 | Chosen for line length: 480 − 2 × 24 of padding leaves 432 px of text, about 58 characters at roughly 7.5 px each in 16 px type. |
| `shadow.overlay.color`, `.opacity`, `.x`, `.y`, `.blur` | `#0F1115`; 0.18 light and 0 dark; 0; 8; 24 | The draft's overlay shadow; dark has none, since it would not show on `bg`. |
| `motion.enter`, `motion.exit`, `motion.move` | 200, 150, 200 ms | Chosen: an overlay is usable within a quarter of a second, and leaves faster than it came. |
| `motion.shift` | 8 px | How far a toast travels as it enters. Chosen: one step of the spacing scale, and half of the 16 px **Overlays** keeps between a toast and the window's edge, so the toast starts inside the window. |
| `motion.easeOut`, `motion.easeIn`, `motion.easeInOut` | 0, 0, 0.2, 1; 0.4, 0, 1, 1; 0.4, 0, 0.2, 1 (the four control numbers of a cubic bezier) | Entering slows to a stop, leaving speeds up, a move does both. |
| `time.toast` | 5000 ms | Chosen: long enough to read two lines; **Components**, Toast, says which toasts it applies to. |

Only `color` and `shadow.overlay.opacity` differ between the schemes, which is why **`kit/UI_STANDARD.md`** writes the tokens as two tables.

**Contrast pairs** (WCAG 2.x contrast ratio, (L1 + 0.05) / (L2 + 0.05), from relative luminance; recomputed 2026-12-25 from **Tokens** with a script of the `wcag` formula, and T2 recomputes them from the code). Floors: 4.5 for text, 3 for borders, icons and focus rings; ratios are compared with their floors unrounded and printed to two decimal places.

| Pair | Used by | Floor | Light | Dark |
|---|---|---|---|---|
| `text` on `bg` / `surface` / `surfaceHover` | copy, field values, rows, secondary buttons, toasts | 4.5 | 16.91 / 15.50 / 14.27 | 15.68 / 14.01 / 12.08 |
| `muted` on `bg` / `surface` / `surfaceHover` | details, placeholders, reasons, icons | 4.5 | 6.58 / 6.03 / 5.55 | 8.53 / 7.62 / 6.57 |
| `onPrimary` on `primary` / `primaryHover` / `primaryPressed` | primary button | 4.5 | 6.19 / 8.18 / 10.55 | 9.05 / 11.15 / 13.38 |
| `onDanger` on `danger` / `dangerHover` | danger button | 4.5 | 6.57 / 8.96 | 8.57 / 10.82 |
| `primary` on `bg` / `surface` / `surfaceHover` | links; drag outlines (floor 3) | 4.5 | 6.19 / 5.68 / 5.22 | 9.05 / 8.08 / 6.97 |
| `primaryHover` on `bg` / `surface` | hovered link | 4.5 | 8.18 / 7.50 | 11.15 / 9.96 |
| `primaryPressed` on `bg` / `surface` | pressed link | 4.5 | 10.55 / 9.67 | 13.38 / 11.96 |
| `danger` on `bg` / `surface` | error line; error border and the failed toast's icon (floor 3) | 4.5 | 6.57 / 6.03 | 8.57 / 7.65 |
| `bannerText` on `bannerBg` | banner | 4.5 | 8.31 | 10.22 |
| `primary` / `primaryHover` / `primaryPressed` on `bannerBg` | banner action | 4.5 | 5.59 / 7.38 / 9.52 | 6.31 / 7.78 / 9.34 |
| `disabledText` on `disabledBg` | disabled and busy controls: their label, value and border | 4.5 (an inactive control is exempt; kept, because a busy one stays focusable) | 4.63 | 6.15 |
| `border` on `bg` / `surface` / `surfaceHover` | fields, cards, secondary buttons, overlays, row lines | 3 | 3.79 / 3.48 / 3.20 | 3.99 / 3.57 / 3.08 |
| `focus` on `bg` / `surface` / `surfaceHover` / `bannerBg` | focus ring, on whatever is behind the control | 3 | 6.19 / 5.68 / 5.22 / 5.59 | 9.05 / 8.08 / 6.97 / 6.31 |
| A dialog's edge against the scrimmed page: its `bg` fill (light), its `border` (dark), over `scrim` on `bg` | dialogs | 3 | 4.95 | 4.30 |

`surface` on `bg` (1.09 and 1.12: the `text` row's `bg` ratio over its `surface` ratio, 16.91 / 15.50 and 15.68 / 14.01) and `surfaceHover` on `bg` (1.19 and 1.30, by the same division: 16.91 / 14.27 and 15.68 / 12.08) carry no meaning by themselves. A `surface` fill is a secondary button's or a toast's, which a `border` bounds, or a segmented track's, whose segments are labelled. Every hovered control also has a border, a label or an icon that meets its floor, and `LoadingState`'s blocks are decoration beside its label.

Sources: `wcag` guidelines/terms/20/relative-luminance.html:9-15 and guidelines/terms/20/contrast-ratio.html:3 (the formula); guidelines/sc/20/contrast-minimum.html:7 (4.5) and :25 (inactive components are exempt); understanding/21/non-text-contrast.html:14 and :45 (3, and inactive controls); understanding/20/contrast-minimum.html:69-71 (no rounding).

**Components** (in `kit/src/ui/`). Sources: None for a row that cites nothing, because the component is new; a row that rests on an outside fact cites it in place. Colours are `color.` tokens. `Screen`, `Header`, `DateField` and `TimeField`, `ConfirmDialog` and the toast are too long for a row; each follows the table in the element shape, with **App paths** and **Announcements**, which several rows share.

| Element | Is | Inputs | Does | Fails | Bounds | Applies | Tests |
|---|---|---|---|---|---|---|---|
| `tokens`, `useTokens()` | **Tokens** as one typed object per scheme; the hook returns the device's. | The scheme from `useColorScheme()`. | Returns `tokens.dark` for `'dark'` and `tokens.light` for anything else; re-renders when the scheme changes. | None, because an unknown scheme gives light. | The rows of **Tokens**. | Every component, kit or app. | T1, T3 |
| `useLayout()` | Whether the window is wide. | The width from `useWindowDimensions()`. | `wide` is true at or above `layout.wide`. | None, because every width maps to a value. | One breakpoint. | `Screen`, `Header`, `Columns`, and an app component whose arrangement changes with width. | T4 |
| `useMotion()` | The three durations in ms, read from `UIProvider`. | The answer `UIProvider` holds. It makes the one `AccessibilityInfo.isReduceMotionEnabled()` query when it mounts and holds the one `reduceMotionChanged` listener (`rnw` exports/AccessibilityInfo/index.js:20-31, :76-91). | Returns `motion.enter`, `motion.exit` and `motion.move`; all three are 0 while the device asks for reduced motion, and until the first answer arrives. A caller mounted later has the answer at once. | A query that rejects leaves all three at 0. Outside `UIProvider` it throws `useMotion must be used inside UIProvider`. | One query and one listener, however many callers. Where the web has no `window.matchMedia`, as under jsdom, the listener call returns nothing (`rnw` same file :78-80), and `UIProvider` then has nothing to remove. | Every animation, kit or app. | T5 |
| `UIProvider` | The root every kit screen needs: the app name, the safe-area provider of `react-native-safe-area-context`, the reduced-motion answer, whether a `Header` is mounted, the announcer (**Announcements**) and the one toast. | `appName`: at least one character after trimming. | Renders the toast, then `children`: the toast comes first in the document and is still drawn at the bottom (**Overlays**). The context value that `Screen`, `Header` and `useToast` read (the app name, `show`, `dismiss`, the `Header` flag) keeps one identity except when a `Header` mounts or unmounts. The current toast is state of the toast's own component, so showing or dismissing one re-renders no `Screen` and no `useToast` caller. | An empty `appName` throws `UIProvider needs an appName`. `Screen`, `Header`, `useToast` and `useMotion` outside it throw `<name> must be used inside UIProvider`. | One toast; one reduced-motion query and listener. | Once, at the app's root. | C1, C14, T5 |
| `Heading` | A section title: level 2, `type.title` strong. | `children`: text. | Renders a heading with `aria-level` 2. | None, because it renders props only. | One level; level 1 is `Screen`'s. | Sections and columns. | C3 |
| `Text` | Copy. | `variant` default `body`; `weight` default `regular`; `tone` default `text`. | Draws the variant's size and line height, the weight, and the tone's colour. Font scaling stays on. | None, because each prop is a closed union. | The five type rows. | All copy. | C3 |
| `Icon`, `createIcon` | One icon of **Icons** on a 24-unit grid, 2-unit stroke, round caps and joins, no fill: `react-native-svg` elements on iOS, plain `<svg>` elements on the web. `createIcon` draws an app's own node list the same way. | `size` default 20; `tone` default `text`. A node's tag is `path`, `circle`, `rect`, `line`, `polyline`, `polygon` or `ellipse`. Its attributes are among `d`, `cx`, `cy`, `r`, `rx`, `ry`, `x`, `y`, `x1`, `y1`, `x2`, `y2`, `width`, `height` and `points`. | Without `label` the icon is hidden from assistive technology; with one it is an image named by it. | `createIcon` with another tag throws `createIcon: unknown tag <tag>`, and with another attribute `createIcon: unknown attribute <name>`. | 16 kit icons. Seven tags and fifteen attributes, all geometry. | Inside components; an app's icons through `createIcon`, listed in its addendum. | C3 |
| `Button` | The action control. | `variant` default `secondary`. `disabled: true` needs `disabledReason`, `busy: true` needs `busyLabel`, and the two are never passed together: each is a type error, from one three-way union. | Draws its **Component states** row, at least `size.target` high and wide, label in `type.label` strong, named by its label. Web: `role="button"`; Enter and Space press it (`rnw` modules/usePressEvents/PressResponder.js:137-142). Disabled: not focusable, `onPress` never runs, and `disabledReason` shows 4 under the button in `type.caption` `muted`, tied to it by `aria-describedby`. Busy: shows `busyLabel`, stays focusable and keeps focus, sets `aria-disabled` and `aria-busy`, and `onPress` never runs. If both reach it at run time, disabled wins. | None, because it renders props only. | A long label wraps and the button grows. | Every action with words. | C4, C16, C18 |
| `IconButton` | An action shown as one icon. | `label`: at least one character after trimming. `id`: optional, set on the element so focus can find it again (**Overlays**). | A `size.target` square with the icon at `size.icon`, named by `label`. It has no disabled state: an action that cannot run is not drawn. | An empty `label` throws `IconButton needs a label`. | Only for a meaning in **Icons**; any other action is a `Button`. | Close, dismiss, add, edit, delete, more, and moving an item one place earlier or later. | C5, C16, C18 |
| `DragHandle` | The grip that says an item can be moved. | `label`, as `IconButton`'s, naming the item: "Move Breakfast". `id`: optional. An app gives a movable item's handle a stable one (`move-<item id>`), so the handle of a moved, remounted item takes focus back (**Overlays**). | Draws the `grip` icon in a `size.target` square; web cursor `grab`. A press, Enter or Space calls `onPress`, which the app wires to its way of moving without dragging (a `ChoiceDialog`). The app attaches its own drag gesture around the handle. | An empty `label` throws `DragHandle needs a label`. | No drag behaviour. | An item that can be dragged. | C5, C16, C18 |
| `LinkButton` | A text-styled action: a link with `href`, a button with `onPress`. | `href` without `external`: an app path (**App paths**). With `external`: parses as a URL whose scheme is `https:`. | Internal: Expo Router's `Link`, an `<a href>` on the web. External: opens outside the app (`target="_blank"` and `rel="noopener noreferrer"` on the web, `router` build/link/useLinkHooks.d.ts:27 and :53; `Linking.openURL` on iOS), draws the `external` icon after the label, and its name ends ", opens in the browser". With `onPress`: `role="button"`. At least `size.target` high and wide. | A bad internal `href` throws (**App paths**). An external `href` that is not https draws the label as plain text with no link. | A long label wraps. | Navigation, and banner and toast actions, their "Try again" included. | C6, C16, C18 |
| `TextField` | A labelled one-line input. | `maxLength`: a positive integer handed to the input; none by default. | The label sits 4 above the input in `type.label` strong and names it. `size.target` high. The error line sits 4 under the input; it is in the document whenever the field is, and empty until there is an error. On the web the input's `aria-describedby` names that line, so an error is the input's description (`rnw` modules/createDOMProps/index.js:219-223). With `error` it reads `Error: <error>` in `type.caption` `danger` and is announced (**Announcements**), and the input has `aria-invalid` and the Error look of **Component states**. Enter calls `onSubmit`. | None, because validation is the screen's. | One line. An `error` that keeps the same words is announced once: the field cannot tell that a form was submitted again. A screen that wants it read again clears `error` when the submit starts, and the line going from empty to the same words is announced. | Forms. | C7, C16, C18 |
| `TextArea` | A labelled multi-line input. | `rows`: 2 to 8, default 3; a value outside is clamped. | As `TextField`, `rows` × 24 + 2 × 12 px high (3 rows: 96); longer text scrolls inside it. Enter adds a line. | None, because validation is the screen's. | `rows` lines visible. Chosen: 2 is the fewest that is not a `TextField`; 8 rows are 8 × 24 + 2 × 12 = 216 px, a third of the 640 px height of the narrow window "How we'll know it works" names (640 / 3 = 213); the default 3 shows a note of two or three lines whole. | Notes. | C7, C16, C18 |
| `Select` | A labelled choose-one field. | `value`: an option's `value`, or `null`. `options`: each `value` once. `placeholder` default "Choose…". | Shows the chosen option's label, or the placeholder in `muted`, and the `chevronDown` icon, and exposes that text as its value. Web: `role="button"` with `aria-haspopup="listbox"`; its `aria-labelledby` lists the label's id and then the value element's id, so its name is `<label> <the text it shows>`, and it has no `aria-label`. iOS: `accessibilityRole="button"`, `accessibilityLabel` the `label`, and `accessibilityValue={{ text }}` the text it shows. A press, Enter, Space or ArrowDown opens a `ChoiceDialog` titled with `label`; choosing calls `onChange` once. `error` and `disabled` as `TextField`, but the button carries no `aria-invalid`, which the button role does not support: the error reaches it as its description. Sources: `rnw` modules/createDOMProps/index.js:24-26 and :288-292 (an id list becomes `aria-labelledby`); `rn` Libraries/Components/View/ViewAccessibility.js:224-229 (`aria-labelledby` is `@platform android`), :192-212 and :400 (`accessibilityValue` and its `text`); `aria` :2136-2142 (the button role supports `aria-disabled`, `aria-haspopup`, `aria-expanded` and `aria-pressed`) and :14154 (`aria-invalid` as a global state is deprecated). What a screen reader then says is not verified here; the first device run checks it. | Two options with one `value` throw `Select: duplicate option at <index>`. A `value` that matches no option shows the placeholder. | At most 50 options ("Scaling"); it draws every one. | Forms. | C8, C16, C18 |
| `ChoiceDialog` | The list a `Select` opens, also usable by itself. | `options` and `value` as `Select`'s. | An **Overlays** dialog: the title, a `listbox` of the options as its body, then "Cancel" (`secondary`). Each option is at least `size.target` high. Focus starts on the chosen option, else the first, and when the dialog opens its body is scrolled so that the chosen option is in view, on both platforms. ArrowUp and ArrowDown move and stop at the ends; Home and End jump; Enter, Space or a press calls `onChoose(value)` and then `onClose`. Escape, "Cancel" and a press on the scrim call `onClose` only. The chosen option has the `check` icon, weight `strong` and `aria-selected`. With no options it shows "Nothing to choose." | As `Select` for a duplicate. | At most 50 options ("Scaling"). No type-ahead. | Under `Select`; opened from a `DragHandle` or an `IconButton` to move an item without dragging. | C8, C16, C18; B1 and D1 for the chosen option in view |
| `SegmentedControl` | Choose one of a few options that are all visible. | `options`: 2 to 4, each `value` once. `value`: one of them. `label` names the group and is not drawn. | A `surface` track of equal segments, each at least `size.target` high and wide. A press chooses, on both platforms. Web: a `radiogroup` of `radio`s; Tab reaches the chosen segment; the arrow keys move and choose, wrapping. | Fewer than 2 or more than 4 options throw `SegmentedControl takes 2 to 4 options`. A `value` that is no option throws `SegmentedControl: value is not an option`. | 4, because at 320 px the track is 320 − 2 × 16 = 288 px, 72 px a segment. | Switching a view or a filter. | C10, C16, C18 |
| `Card` | A surface that groups content. | `padding`: 16 (default) or 12. | `bg` fill, 1 px `border`, `radius`. It is not pressable: what opens its subject is a control inside it. | None, because it only draws. | None, because it only draws. | Grouped content; an app's item components build on it. | C11 |
| `ListRow` | A row that leads somewhere. | `href`, an app path (**App paths**), or `onPress`. | `title` in `type.body`, `detail` under it in `type.caption` `muted`, a 1 px `border` line under the row, at least `size.target` high. With `href` it is a link and draws `chevronRight`; with `onPress` it is a button. | A bad `href` throws (**App paths**). | Text wraps. | Lists. | C11, C16, C18 |
| `Banner` | A status line that stays while its condition holds. | `word`: ends with a full stop (**Words**). | `bannerBg` fill, `bannerText` text, `radius`. Its text is `<word> <message>`, so it never depends on its colour; the action follows as a `LinkButton`. It is announced politely when it appears and when its text changes (**Announcements**). | None, because it renders props only. | Wraps. | Offline, signed out, could not refresh, a failed sign-in, and an app's own conditions. | C11 |
| `Stack`, `Row` | A vertical and a horizontal group. | `gap`: default 16 for `Stack`, 8 for `Row`. `align` (`Row`): `start` (default), `center` or `between`. | `Stack`: children one under another. `Row`: children side by side, centred across the row, wrapping onto further lines; `align` places them along the row: from its start, in its centre, or with the spare width between them. | A gap off the scale is a type error. | The spacing scale. | Every arrangement. | C12 |
| `Columns` | Columns side by side that become one column in a narrow window. | `label` names the region. One child per column. | Wide: a row; each child is `layout.columnMin` to `layout.columnMax` wide, the children share spare width equally, 16 apart; when they do not fit, the row scrolls sideways inside itself, and it is a `region` named `label` with `tabIndex=0`, so the arrow keys scroll it. Narrow: the children one under another in source order, 24 apart, full width. | None, because it only lays out. | At most 31 children ("Scaling"); it draws every one. | Boards. | C12 |
| `EmptyState`, `ErrorState`, `LoadingState` | What a data screen shows when it has nothing to show. | `ErrorState`'s `action` is required. `rows`: 1 to 10, default 3; a value outside is clamped. | `EmptyState`: the message in `muted`, then the action as a `secondary` `Button`. `ErrorState`: the `error` icon, the message, then its action as a `secondary` `Button`; it is announced at once. `LoadingState`: the label in `muted`, then `rows` still blocks of `surfaceHover`, each `size.target` high and 8 apart; the label is announced politely. The parts of each are 16 apart. Announcing is **Announcements**'. | None thrown, because they render props only; an `ErrorState` with no `action` is a type error, so an error always offers a next step. | One message each. `rows` is chosen: 10 blocks are 10 × 44 = 440 px before the gaps between them, most of the 640 px height of the narrow window "How we'll know it works" names, so more would sit below its edge; the default 3 is the fewest that reads as a list still to come. | Every data screen. | C15 |
| `useDragStyles()` | The four **Drag looks** as style objects for the current scheme. | None, because it reads the tokens. | Returns `item`, `origin`, `target` and `line`. | None, because it only reads. | Four looks. | An app's drag layer. | C17 |
| `Gallery` | One screen showing every component a `Screen` can hold, in each state a prop sets (rest, disabled, busy, error, chosen), and a button that opens each overlay: a `ConfirmDialog`, one with a long message, a `ChoiceDialog`, a 50-option `Select` whose 45th option is chosen (near the end, so opening it has to scroll), a `done` toast, one with an action and a `failed` one. | None, because it takes no props. | Built only from the kit's exports, under the screen rule. It does not show Hover, Pressed or Focus, which no prop sets: C16 holds their styles, and the browser run reaches them with the pointer and the keyboard. It does not draw `Header`, which lives in the root layout: the app's own header shows the Current look. | None, because it renders fixed content. | One screen. It is exempt from **Layout**'s one-`primary` rule, since it shows every variant. | A development route in an app; the app client design mounts and photographs it. | G1 |

**App paths** (in `kit/src/ui/`; one internal function, not exported)
- Is: the one check of whether an `href` is a path inside the app. Every component that takes an internal `href` calls it: `LinkButton`, `ListRow`, `Header` and `Screen` (for `back`).
- Inputs: a string.
- Does: accepts a string that starts with `/`; holds no backslash, no space, no character below U+0020 and no U+007F; and has no `//` before its first `?` or `#`.
- Fails: any other string throws `<Component>: href must be an app path`, and nothing is drawn.
- Bounds: a string rule, the same on both platforms; it does not ask the router. Starting with one `/` is not enough. A browser reads `\` as `/` and drops tabs and newlines when it parses a URL, and Expo Router removes group segments such as `(a)` before it writes the `<a href>`, so `/\evil.example`, `/<tab>/evil.example` and `/(a)//evil.example` each start with one `/` and still point at another site. A plain click on such a link goes to the router, but a modified click, a middle click and "open in new tab" are the browser's.
- Applies: every internal `href` in the kit. An external link is `LinkButton`'s own rule.
- Tests: C6 (the rule), and C1, C2 and C11 (one bad `href` each on `Screen`'s `back`, `Header` and `ListRow`).
- Sources: `router` build/link/useLinkToPathProps.js:65 and build/matchers.js:143-162. probe2: Node's WHATWG URL parser resolved `/\evil.example`, `/<tab>/evil.example` and `/<newline>/evil.example` against `https://app.example` to `https://evil.example/`, and the router's `stripGroupSegmentsFromPath` turned `/(a)//evil.example` into `//evil.example`. Of the 2,613,660 strings of up to 6 characters that start with `/` over a 19-character alphabet (`/ \ ( ) a . : ? # @ % ,`, tab, newline, carriage return, space, U+007F, U+00A0, U+2028), 366,963 passed the rule, and every one resolved to `https://app.example` both as written and after the router's stripping.

**Announcements** (in `kit/src/ui/`; one internal function `announce(text, urgent)`, reached through `UIProvider`; it returns a function that withdraws the text)
- Is: how the kit tells a screen reader about text that appears without focus moving.
- Inputs: the text; `urgent` false (read at the next pause) or true (read at once).
- Does:
  1. iOS: calls `AccessibilityInfo.announceForAccessibility(text)`.
  2. Web: `UIProvider` renders two regions from its first render, before any text: one `role="status"` and one `role="alert"`, both empty, not drawn, and in the accessibility tree. `announce` clears the one for its urgency and then sets its text, so a repeated message is read again. The function it returns empties that region, unless a later announcement has replaced the text. On iOS it does nothing.
  3. Callers: the toast (`done` politely; `failed` at once, as `Error: <message>`); `Banner`, politely, when it appears and when its text changes; `ErrorState`, at once, when it appears; `LoadingState`, politely, its label when it appears. Their visible elements carry no live role of their own, so nothing is read twice. Each withdraws its text when it leaves: the toast when it leaves or is replaced, the other three when they unmount. No announced text outlives what announced it.
  4. Two error lines are their own regions, because each sits beside what it describes: a field's (`aria-live="polite"`, in the document whenever the field is) and a `ConfirmDialog`'s (`role="alert"`, in the dialog from the moment it opens, because a modal dialog tells assistive technology to leave the page behind it alone). On iOS each calls `announce` with `Error: <error>` when its line goes from empty to holding text, and when its text changes.
- Fails: None, because with no screen reader running the call and the regions do nothing.
- Bounds: two regions per app, each holding at most the latest text of its urgency. It is not exported: an app component announces through a kit component, or a kit change adds the export.
- Applies: the kit's components.
- Tests: C7, C11, C13, C14, C15.
- Sources: `rn` Libraries/Components/View/ViewAccessibility.js:232-239 (`accessibilityLiveRegion` is `@platform android`, so iOS needs the call) and Libraries/Components/AccessibilityInfo/AccessibilityInfo.js:456-462; `rnw` exports/AccessibilityInfo/index.js:101 (the web's `announceForAccessibility` is empty, hence the regions); `wcag` techniques/aria/ARIA22.html:50 (the container has its role before the message occurs) and techniques/aria/ARIA19.html:14 (the container "must be present in the DOM on page load for the error message to be spoken by most screen readers"); `mdn` web/accessibility/aria/reference/roles/alert_role/index.md:33 (an alert added already holding its message "generally does not lead to an announcement"). What VoiceOver and a web screen reader then say is not verified here; "Not proved by this PR" names the check.

**`Screen`** (in `kit/src/ui/`)
- Is: the page container: `bg` fill, the safe-area insets, the gutter and width of **Layout**, an optional "Back" link, and the screen's title as its one level-1 heading in `type.heading` strong. **Package surface** types its props.
- Inputs: `title`: not empty. `documentTitle`: default `title`; an empty one counts as absent. `back.href`: an app path (**App paths**) that names the parent screen. `width`: `text` (default) or `full`. `scroll`: default true; false for a screen whose content is a `FlatList`.
- Does:
  1. Insets. Applies the left, right and bottom safe-area insets always, and the top inset only when no `Header` is mounted, which it reads from `UIProvider`.
  2. Gaps. 24 under the top inset or the `Header`; the "Back" row when `back` is given; 8; the title; 24; the children; then 32 plus the bottom inset. With `scroll={false}` the title stays put and the children run down to the bottom inset.
  3. Back. `back` draws a `LinkButton` labelled "Back", with the `back` icon before the label, to `back.href`. It names the parent screen, not history, so it works on a fresh load. On the web it is first in the Tab order after the `Header`.
  4. Focus. Each time the screen gains navigation focus (`useFocusEffect`), the first load included, it moves web focus to the title, drawn with `tabIndex=-1` and no ring. On iOS the title has `accessibilityRole="header"`, and the same effect calls `AccessibilityInfo.sendAccessibilityEvent(<the title>, 'focus')`.
  5. Document title (web). That effect also sets the document title to `<documentTitle or title> — <appName>`. A changed title sets it again only while the screen is focused; an unfocused screen never writes it.
  6. Keyboard (iOS). With `scroll`, its scroll view sets `automaticallyAdjustKeyboardInsets` (the focused field and what follows it can be scrolled above the keyboard), `keyboardShouldPersistTaps="handled"` (a tap on a control acts on the first press, and a tap on empty space dismisses the keyboard) and `keyboardDismissMode="interactive"` (a drag dismisses it). With `scroll={false}` it wraps its children in `KeyboardAvoidingView` with `behavior="padding"`, so the list ends at the keyboard. On the web the browser's own behaviour stands.
  7. Room for a toast. With `scroll`, while a toast shows, a spacer as tall as the toast plus 16 ends the content, so the last content can be scrolled clear. The spacer alone reads the toast's height; `Screen` does not re-render. With `scroll={false}` nothing is reserved.
  8. Scrolls down the page when `scroll` is true; never sideways.
- Fails: an empty `title` throws `Screen needs a title`. Outside `UIProvider` it throws (`UIProvider` row). A bad `back.href` throws (**App paths**).
- Bounds: one title and one "Back". The gaps are steps of the spacing scale. Nothing can sit on the title's row. What the keyboard and VoiceOver then do on a device is not verified here; "Not proved by this PR" names the checks.
- Applies: every screen.
- Tests: C1; C14 for the spacer of step 7; B1 for step 8's "never sideways", which needs a browser's layout.
- Sources: `router` build/exports.d.ts:21 (`useFocusEffect`). `rn` Libraries/Components/AccessibilityInfo/AccessibilityInfo.js:441-451 (`sendAccessibilityEvent`; :431 marks `setAccessibilityFocus` deprecated in its favour); `rnw` exports/AccessibilityInfo/index.js has no `sendAccessibilityEvent`, so the call is made on iOS only. `rn` Libraries/Components/ScrollView/ScrollView.js:224, :568 and :585 (the three props) and Libraries/Components/Keyboard/KeyboardAvoidingView.js:33.

**`Header`** (in `kit/src/ui/`)
- Is: the bar above the screens: the app name (`type.label` strong, not a link) and the app's main links in a `Row`, 16 apart. `bg` fill across the whole window, with a 1 px `border` line under it. Web: a `banner` holding a `navigation` named "Main".
- Inputs: `links`: any number; each `href` an app path (**App paths**).
- Does:
  1. Padding. Top: the top safe-area inset plus 8. Bottom: 8. Each side: that side's inset plus `layout.gutter` (narrow) or `layout.gutterWide` (wide). Its content is at least `size.target` high.
  2. Registers with `UIProvider` while it is mounted, so `Screen` leaves the top inset to it.
  3. Sits outside the screen's scroll: only a `Screen`'s own content scrolls, so the `Header` stays at the top.
  4. Gives the link whose `href` equals the current path (`usePathname`) `aria-current="page"`, and one whose `href` is a whole-segment prefix of it `aria-current="true"`; both draw the Current look of **Component states**. `/` is current only when it is the whole path.
- Fails: a bad `href` throws (**App paths**). Outside `UIProvider` it throws (`UIProvider` row).
- Bounds: None enforced on the links: they wrap onto further rows. In a wide window its content starts at the gutter, so it is not aligned with a centred `layout.textMax` column ("Decisions").
- Applies: once, above the screens, in the app's root layout; `links={[]}` while signed out. Never inside a `Screen`.
- Tests: C2, C16, C18; B1 for step 3's staying at the top, which needs a browser's layout.
- Sources: `router` build/exports.d.ts:2 (`usePathname`).

**`DateField`, `TimeField`** (in `kit/src/ui/`)
- Is: a labelled date or time held as a string: `YYYY-MM-DD`, or `HH:MM` on the 24-hour clock; `''` is none.
- Inputs: `value`, `min`, `max`: that form and a real date or time, with `min` not after `max`. `required` default false.
- Does:
  1. Web: an `<input type="date">` or `<input type="time">` drawn as a field, with `min`, `max`, `required` and `color-scheme` set. The browser draws the picker, its hint for an empty field and its keyboard, and exposes the input's value; the label names it. Each change calls `onChange` with the input's value, `''` while it is incomplete.
  2. iOS, the field: shows the value through `Intl.DateTimeFormat` (`dateStyle: 'medium'`, or `timeStyle: 'short'`) with the `calendar` or `clock` icon in `muted`. Empty, it shows "Choose…" in `muted`, the word `Select` uses. It is a button that exposes the text it shows as its value, as `Select` does on iOS: `accessibilityRole="button"`, `accessibilityLabel` the `label`, and `accessibilityValue={{ text }}` the formatted value or "Choose…".
  3. iOS, a press: opens an **Overlays** dialog titled with `label`. Its body is the system picker (`display` `inline` for a date and `spinner` for a time, `themeVariant` the scheme, `accentColor` `primary`, `minimumDate`, `maximumDate`). Its buttons are "Cancel" (`secondary`), "Clear" (`secondary`; absent when `required` or when the field is empty) and "Done" (`primary`), in that order, in a `Row` that stacks them in that order when they do not fit.
  4. Where the picker opens. With a value: on that value, clamped into `min`..`max`; the field still shows the value as given, and validation is the screen's. Empty date: today in the device's time zone, clamped (so `min` when today is earlier, `max` when later). Empty time: 12:00, clamped.
  5. "Done" always calls `onChange` once with the value the picker shows, whether or not the person moved it. "Clear" calls `onChange('')`. "Cancel" and a press on the scrim call nothing. Each closes the dialog.
  6. A date is a calendar day: it is built and read in the device's time zone at noon, never through UTC. A time has no day in the device's zone: it is built as that `HH:MM` on 1970-01-01 in UTC, the picker and the field's `Intl.DateTimeFormat` are both given the time zone `UTC` (`timeZoneName`), and the value is read back with the UTC getters, so no daylight-saving gap can shift it.
  7. `error` and `disabled` as `TextField`, the web input's `aria-describedby` and `aria-invalid` included.
- Fails: a `value`, `min` or `max` not in the form throws `DateField: <prop> must be YYYY-MM-DD` or `TimeField: <prop> must be HH:MM`. `min` later than `max` throws `DateField: min is after max` or `TimeField: min is after max`. On the web a typed value outside `min` to `max` still reaches `onChange`: validation is the screen's.
- Bounds: one value. Whether the inline calendar fits the dialog is a device check (**Overlays**).
- Applies: forms, on both platforms.
- Tests: C9, C16, C18.
- Sources: `dtp` src/index.d.ts:7 (the iOS display kinds), :73, :80, :98 (`timeZoneName`), :139, :144 and :149. `accentColor` "has no effect for display 'spinner'" (:137), so the time wheels keep the system's colour. The `Select` row cites what the iOS button's label and value rest on.

**`ConfirmDialog`** (in `kit/src/ui/`)
- Is: a modal question with "Cancel" and one confirming button.
- Inputs: `danger` default false. `busy: true` needs `busyLabel`, by the union `Button` uses: a type error otherwise.
- Does:
  1. An **Overlays** dialog: `title`; a body holding `message` and the error line; then "Cancel" (`secondary`) and `confirmLabel` (`primary`, or `danger` with `danger`), in a `Row` that stacks them in that order when they do not fit. Focus starts on "Cancel".
  2. Confirming calls `onConfirm` once and the dialog stays open. The caller then sets `busy`, and afterwards closes the dialog or sets `error`.
  3. Busy: the confirming button shows `busyLabel` in its Busy look. "Cancel" draws the Disabled look, stays in the Tab order with `aria-disabled`, and shows no reason line: the busy label beside it is the reason. Both buttons, Escape and the scrim do nothing. The error line is empty while busy, whatever `error` holds, so a second failure with the same words is announced when busy ends. The dialog draws this itself; `Button`'s public rule that `disabled` needs a `disabledReason` is unchanged.
  4. `error`: the error line reads `Error: <error>` in `type.caption` `danger`, 16 under the message, and is announced (**Announcements**); the buttons are live again.
  5. Not busy: Escape, "Cancel" and a press on the scrim call `onCancel`.
- Fails: None thrown, because the caller owns the outcome. A request that never returns: the kit adds no timer and "Cancel" stays inert while busy, so the duty is the caller's. `busy` is set only for a request that has a timeout, and the caller ends it by closing the dialog or setting `error`.
- Bounds: two actions.
- Applies: every action that destroys data (**Layout**), and other irreversible ones.
- Tests: C13.
- Sources: None, because it is new; **Overlays** cites what `Modal` gives it.

**Toast** (`useToast`, in `kit/src/ui/`)
- Is: the result of an action that has no place of its own on the screen. `useToast()` returns `show` and `dismiss`, as **Package surface** types them.
- Inputs: `kind` default `done`.
- Does:
  1. `show` draws one toast (**Overlays**): the message, then the action as a `LinkButton`, then a "Dismiss" `IconButton` (`close`) on every toast that stays, 8 apart. A `failed` toast draws the `error` icon in tone `danger`, named "Error", before its message; a `done` toast draws no icon.
  2. Which toasts stay. A `done` toast with no action leaves after `time.toast`, with the timer paused while the pointer is over it. A `done` toast with an action, and every `failed` one, stays until its action, its "Dismiss" or a toast that replaces it.
  3. Replacing. A toast that stays replaces whatever is showing. A `done` toast with no action replaces only another of its kind; while a toast that stays is showing it is dropped, since it only repeats what the screen already shows. A `show` that replaces a timed toast clears its timer, so the first toast's timer never removes the second.
  4. Announcing. Each shown toast is announced (**Announcements**). Showing one never moves focus.
  5. Navigation. The toast belongs to `UIProvider`, so it survives navigation, and a timed one keeps its timer.
  6. Leaving. When a toast leaves while it holds focus, focus moves to the current screen's title. A toast that leaves or is replaced withdraws its announced text (**Announcements**).
  7. iOS keyboard. From `keyboardWillShow` to `keyboardWillHide` it sits 16 above the keyboard, whose height is the event's `endCoordinates.height`.
- Fails: `useToast` outside `UIProvider` throws (`UIProvider` row).
- Bounds: one at a time, and at most one timer. A `done` toast with no action only repeats what the screen already shows. A message must make sense away from the screen it came from. A replaced toast's action is gone, so "Undo" is never the only way back from a loss (**Layout**). The kit does not know which action a toast came from, so a `failed` toast would outlive a retry that succeeds by another route, whose `done` toast is dropped (step 3). The duty is the caller's: a caller whose last attempt at an action ended in a `failed` toast calls `dismiss()` when that action starts again by any route but the toast's own. `dismiss()` removes whatever toast is showing.
- Applies: after a move, a save, a delete that offers "Undo", a failed action. The app calls `dismiss()` when the person signs out, so no message outlives the session; the app client design's sign-out does it (**What exists, and what changes**).
- Tests: C14.
- Sources: `rn` Libraries/Components/Keyboard/Keyboard.js:58 and :60 (`keyboardWillShow` and `keyboardWillHide`) and :28-36 (`endCoordinates.height`).

**Component states.** Colours are `color.` tokens. Hover and focus exist on the web only. Each cell is a list of phrases in a fixed form, and C16 reads its expectations from this table as `kit/UI_STANDARD.md` repeats it:

- `` `<colour>` <part> `` sets that part's colour. The parts are fill, label, icon, value, placeholder and border; a border is `line.border` wide.
- `no fill`, `underlined`, `no underline`, `strong`, `mark`, `ring` and `not focusable` are fixed words. `strong` is `weight.strong`. `mark` is the `check` icon. `ring` is the focus ring of **Tokens**; on a full-width row it is drawn inside the row, where an outside ring would be clipped.
- `as <row>` or `as <column>` copies that cell. `none` means the component has no such state. In Other, the word before the colon names the look.
- A part that a cell does not set keeps its Rest value.

| Component | Rest | Hover | Pressed | Focus | Disabled | Other |
|---|---|---|---|---|---|---|
| `Button` primary | `primary` fill, `onPrimary` label | `primaryHover` fill | `primaryPressed` fill | ring | `disabledBg` fill, `disabledText` label, not focusable | Busy: `disabledBg` fill, `disabledText` label |
| `Button` secondary | `surface` fill, `text` label, `border` border | `surfaceHover` fill | as Hover | ring | `disabledBg` fill, `disabledText` label, `disabledText` border, not focusable | Busy: `disabledBg` fill, `disabledText` label, `disabledText` border |
| `Button` danger | `danger` fill, `onDanger` label | `dangerHover` fill | as Hover | ring | as `Button` primary | as `Button` primary |
| `IconButton` | no fill, `text` icon | `surfaceHover` fill | as Hover | ring | none | none |
| `DragHandle` | no fill, `muted` icon | `surfaceHover` fill, `text` icon | as Hover | ring | none | none |
| `LinkButton` | no fill, `primary` label, underlined | `primaryHover` label | `primaryPressed` label | ring | none | none |
| `Header` link | as `LinkButton` | as `LinkButton` | as `LinkButton` | ring | none | Current: `text` label, strong, no underline |
| `TextField`, `TextArea`, `Select`, `DateField`, `TimeField` | `bg` fill, `border` border, `text` value, `muted` placeholder | none | none | `focus` border, ring | `disabledBg` fill, `disabledText` value, `disabledText` border, not focusable | Error: `danger` border |
| `ChoiceDialog` option | `bg` fill, `text` label | `surfaceHover` fill | as Hover | ring | none | Chosen: mark, strong |
| `SegmentedControl` segment | no fill, `text` label | `surfaceHover` fill | as Hover | ring | none | Chosen: `bg` fill, `border` border, strong |
| `ListRow` | `bg` fill, `text` label | `surfaceHover` fill | as Hover | ring | none | none |

A control with `no fill` draws on what is behind it: `bg`, or `surface` for a segment on its track and a link on a toast. A field in error also shows its error line (`TextField` row).

A disabled or busy control that has a border draws it in `disabledText`, so every part of it is the one pair **Contrast pairs** lists for `disabledBg`. Kept from Rest, a `border` border on `disabledBg` would be 3.06 in light and 2.88 in dark (the **Contrast pairs** formula on **Tokens**' values), under the floor of 3 in dark, and a busy button stays focusable.

When states overlap:

1. Disabled and Busy win over everything.
2. A look in the Other column (Error, Chosen, Current) wins over Hover, Pressed and the Focus column's border, which then change only the parts that look does not set.
3. The ring is always added on top.

So a focused field with an error keeps its `danger` border and gains the ring; a chosen segment keeps its `bg` fill and border on hover and press; the current `Header` link stays `text`, strong and not underlined on hover and press; and a chosen `ChoiceDialog` option takes the `surfaceHover` fill on hover and keeps its mark and weight.

**Overlays**

| Overlay | Where | Panel | Behind it | Enters and leaves |
|---|---|---|---|---|
| `ConfirmDialog`, `ChoiceDialog`, the iOS date and time dialog | Centred. Width: the smaller of the window less 2 × 16 and `layout.overlayMax` (288 px in a 320 px window). Height: at most the window less 2 × 24 (592 px in a 640 px window). | `bg` fill, 1 px `border`, `radius`, padding 24, `shadow.overlay`. In order: the title, a level-2 heading; 16; the body; 24; the buttons, 8 apart. | `scrim` over the whole window; the page behind neither scrolls nor takes focus | Opacity, over `motion.enter` with `easeOut` and `motion.exit` with `easeIn` |
| Toast | Bottom centre, 16 from the window's edges and the safe area, and 16 above the iOS keyboard while it is open; width as a dialog's. Under any dialog. | `surface` fill, 1 px `border`, `radius`, padding 12 by 16, `shadow.overlay`. Its parts are 8 apart (**Toast**). | Nothing: the page stays usable | Opacity and `motion.shift` upward, same durations |

- **`Modal`.** A dialog is React Native's `Modal` on both platforms, with `animationType="none"`: the kit animates the scrim and the panel inside it with the durations above and keeps the `Modal` visible until the exit has run, because the web `Modal`'s own animations run a fixed 250 ms. On the web `Modal` gives `role="dialog"`, `aria-modal`, the focus trap and Escape; the kit names the dialog by its title. A toast is not a `Modal`.
- **Tall content.** In every dialog the title and the buttons stay put. The body between them (the message and error line, the option list, or the picker) scrolls vertically once the panel reaches its maximum height. On the web the body takes `tabIndex=0` while it overflows, so the keyboard can scroll it.
- **Focus when a dialog closes (web).** `Modal` puts focus back on the opener only while the opener is still in the document. The kit sends focus to the first of these that exists: the opener, if it is still in the document; the element whose `id` equals the opener's; the current screen's title, as for a toast. The second is why `DragHandle` and `IconButton` take an `id`: after a move, the remounted item's handle has the same one. On iOS, where VoiceOver lands after a `Modal` closes is the system's; it is not verified, and "Not proved by this PR" names the check.
- **The keyboard.** No kit dialog holds a text input, and opening any dialog calls `Keyboard.dismiss()`. A later dialog that holds a field states its keyboard rule in its own kit design.
- **The iOS picker's width.** The picker's row has no side padding; the title and the buttons keep 24. The picker therefore gets the panel's inner width, the panel less its two 1 px borders: 320 − 2 × 16 − 2 × 1 = 286 pt in a 320 pt window, and 375 − 32 − 2 = 341 pt at 375 pt. That the inline calendar and the time wheels fit is not verified here: it is a named check of the first device run ("Not proved by this PR"). If the calendar is clipped, the date picker changes to `display: 'spinner'`, a one-line kit change.

Sources: `rnw` exports/Modal/ModalAnimation.js:15 (250 ms), exports/Modal/ModalContent.js:34-59 (Escape, `aria-modal`, the role) and exports/Modal/ModalFocusTrap.js:142-153 (focus returns only when `document.contains` the opener); `rn` Libraries/Components/Keyboard/Keyboard.js:124-126.

**Drag looks** (what `useDragStyles()` returns; the app's drag layer applies them)

| Look | Drawn as |
|---|---|
| `item`, the thing being dragged | Its own fill, a 2 px solid `primary` outline in place of its border, and `shadow.overlay` |
| `origin`, the place it left | `surfaceHover` fill, 1 px dashed `border`, its content hidden |
| `target`, the container that would take it | A 2 px dashed `primary` outline |
| `line`, where it would land | A 2 px `primary` bar across the container |

Solid against dashed, and the shadow, tell them apart without colour.

**Icons** (`kit/src/ui/icons.ts`: one node list per name, copied from `lucide` `dist/esm/icons/<Lucide icon>.mjs`, `__iconData.node`, keeping each entry's tag and geometry attributes and leaving out Lucide's `key`; `lucide`'s `LICENSE`, ISC with an MIT notice for the icons it took from Feather, is copied whole to `kit/src/ui/icons.LICENSE`)

| Name | Means | Drawn by | Lucide icon |
|---|---|---|---|
| `add` | add or create | `IconButton` | `plus` |
| `close` | close or dismiss | `IconButton`; the toast's "Dismiss" | `x` |
| `back` | go back | `Screen`'s "Back" | `arrow-left` |
| `chevronDown` | opens a list | `Select` | `chevron-down` |
| `chevronRight` | leads somewhere | `ListRow` | `chevron-right` |
| `more` | more actions | `IconButton` | `ellipsis` |
| `edit` | edit | `IconButton` | `pencil` |
| `delete` | delete | `IconButton` | `trash-2` |
| `check` | chosen | the chosen `ChoiceDialog` option | `check` |
| `grip` | can be moved | `DragHandle` | `grip-vertical` |
| `moveUp`, `moveDown` | move one place earlier, one place later | `IconButton` | `arrow-up`, `arrow-down` |
| `calendar`, `clock` | a date, a time | `DateField` and `TimeField` on iOS | `calendar`, `clock` |
| `error` | a failure | `ErrorState`; a `failed` toast | `circle-alert` |
| `external` | opens outside the app | an external `LinkButton` | `external-link` |

An icon keeps its one meaning everywhere. The set is the 16 that something draws; four of the first draft's (`search`, `info`, `warning`, `refresh`) had no use and are left out, and a later one arrives by a short kit design (**App components**). The 16 node lists use the tags `path`, `circle` and `rect`, and the attributes `d`, `cx`, `cy`, `r`, `x`, `y`, `width`, `height` and `rx` (read from the `lucide` files).

**Layout**
- A window is narrow below `layout.wide` and wide from it. There is one breakpoint.
- Every screen is a `Screen`. `width="text"` holds one column at most `layout.textMax` wide, centred. `width="full"` uses the whole window and is for a screen that holds `Columns`. The side margin is `layout.gutter` when narrow and `layout.gutterWide` when wide.
- `Stack`, `Row` and `Columns` make every arrangement, with gaps from the spacing scale.
- Narrow: a `Columns` screen shows its columns one under another. A screen that should show one column at a time puts a `SegmentedControl` (2 to 4 columns) or a `Select` (more) above and renders the chosen one; its own design says so.
- Sideways scrolling: the page never scrolls sideways, at any width. The one thing that may is a `Columns` region in a wide window. In a narrow window nothing does.
- Every touch target is at least `size.target` high and wide (C18).
- A screen has one title, which `Screen` draws, and at most one `primary` `Button`. A dialog's confirming button does not count against the screen. The `Gallery` is exempt.
- Each screen's design states the one thing the screen is for. No screen is a dead end: each has the `Header` or `Screen`'s `back`, which is the one place a back action goes.
- Long text wraps. Nothing is cut off with an ellipsis.
- A data screen draws loading, empty and error with `LoadingState`, `EmptyState` and `ErrorState`. An `ErrorState` always carries an action: "Try again", or a way back. With data already showing, a failed refresh keeps the data under a `Banner`.
- A list pages with a "Load more" `Button` at its end.
- The result of an action shows where it happened when there is such a place (a field's error line, a dialog's error line); otherwise in a toast.
- An action that destroys data always asks first with a `ConfirmDialog`. A toast's "Undo" is an extra, for an action the person could also reverse by hand; it is never the only way back, because a later toast replaces it (**Toast**).
- Counts. `Select`, `ChoiceDialog` and `Columns` each have a ceiling ("Scaling"). An app's design states the largest count each can reach; past a ceiling the screen is a `Screen` with `scroll={false}` holding a `FlatList`, which the screen rule allows, or shows one column at a time.
- The iOS keyboard never hides the focused field or the action after it: `Screen` sees to that, and a screen's `FlatList` or `SectionList` sets `keyboardShouldPersistTaps="handled"` (**`uiRules`**).
- Gaps between the parts of a screen, a dialog, a field, a state component and a toast are fixed in their elements, all from the spacing scale.

**Motion**
- Three things animate: an overlay entering and leaving (**Overlays**; `Modal`'s own animation is off); a dragged item following the pointer; and the other items making room for it, a transform over `motion.move` with `easeInOut`.
- Nothing else does: hover, press and focus changes are instant, `LoadingState` is still, and a screen change is the navigator's own.
- Every duration comes from `useMotion()`. With reduced motion on, overlays appear and leave at once and items jump to their new places; a dragged item still follows the pointer, which is the person's own movement.

**Accessibility**
- Contrast: every pair in **Contrast pairs** meets its floor.
- Meaning never rides on colour alone (`wcag` guidelines/sc/20/use-of-color.html:7-8). An error has its line, starting "Error:". A banner starts with its word. The current header link is `strong` and not underlined. A chosen option has the `check` icon and a chosen segment its border, each with weight `strong`. A failed toast differs from a done one by the `error` icon, whose name is "Error".
- Every control has a name: a `Button`'s label; the required `label` of `IconButton`, `DragHandle`, `SegmentedControl` and `Columns`; a field's label; a dialog's title. A field drawn as a button (`Select`, and `DateField` and `TimeField` on iOS) also exposes its value, which is exactly the text it draws.
- Web keyboard: Tab reaches every control in this order: the toast when one shows, then the `Header`, then the screen top to bottom, its "Back" link first. Enter and Space press. The ring shows on the focused control. After a navigation focus is on the screen's title. A dialog holds focus, closes on Escape, and on closing sends focus to its opener or the next target **Overlays** names.
- iOS: VoiceOver reads in the same order, each control's label is its text or its `label`, and a field's value is its accessibility value. After a navigation `Screen` sends VoiceOver's focus to the title.
- Text that appears without focus moving (an error line, a toast, a banner, an error or loading state) is announced on both platforms (**Announcements**).
- Font scaling stays on; sizes in **Tokens** are at the default setting, and layouts wrap.
- Motion honours the device's reduced-motion setting (**Motion**).

**Words**
- Labels are in sentence case and name their action: "Create trip", never "OK" or "Submit".
- Fixed words: "Cancel", "Done", "Clear", "Dismiss", "Back", "Try again", "Load more", "Undo", "Choose…" (an empty choice or date), "Error" (the name of the `error` icon on a failed toast).
- A busy label ends with "…": "Signing in…".
- A field error is drawn as `Error: <the screen's sentence>`.
- A banner word ends with a full stop. The kit's four: "Offline." (the device has no network), "Signed out.", "Couldn't refresh." (the network is up and the server did not answer), "Couldn't sign in." (the last sign-in attempt failed; the message after it gives the reason). An app's own words go in its addendum.
- Sign-in words: "Sign in" (the screen's title, and any action that starts sign-in), "Continue with Google" (the sign-in screen's button), "Sign out", "Sign out everywhere", "Signed in as <email>".
- The web document title is `<documentTitle or title> — <app name>`. It names the kind of screen ("Trip"), never the person's data: a screen whose `title` shows data (a trip's name) passes a fixed `documentTitle` ("Security").
- A toast's message makes sense away from the screen it came from: "Trip deleted", not "Deleted".
- Dates and times are drawn by `Intl.DateTimeFormat` in the device's locale: `dateStyle: 'medium'`, `timeStyle: 'short'`.

**Platform differences**
- Hover, the focus ring, the document title, Escape, `aria-` attributes and the two announcer regions are the web's; VoiceOver labels, values and order, `announceForAccessibility`, the focus event after a navigation and `Screen`'s keyboard handling are iOS's.
- A date or a time is chosen in the browser's own picker on the web, and in the system picker inside a kit dialog on iOS.
- An external link opens a new tab on the web and the system browser on iOS.
- The shadow is `boxShadow` on the web and the `shadow` props on iOS.
- The iOS status bar, the app icon and the splash screen are the app client design's.

**Shared screens** (the look of the three screens the app client design builds in `kit/src/screens/`; their data, their navigation and their exact state text are that design's)

| Screen | Title | Content, in order | Buttons |
|---|---|---|---|
| Sign in | "Sign in" | A `Banner` with the word "Couldn't sign in." and the reason, when the last attempt failed; then the button. The `Header` shows the app name only. | "Continue with Google": the screen's one `primary`; busy label "Signing in…" |
| Account | "Account" | "Signed in as <email>" in `body`; then the two buttons in a `Stack`. The screen is for seeing who is signed in and signing out. | "Sign out" and "Sign out everywhere", both `secondary`: leaving is never the emphasised path, so the screen has no `primary`. Each confirming dialog's button repeats the label, as `danger`. A disabled reason sits under its button. |
| Web only (iOS) | the screen's own title | One sentence saying the screen is on the web. | None: the way back is `Screen`'s `back`. |

**`uiRules`** (`kit/eslint.js`, exported as `@simplegoapp/kit/eslint`)
- Is: an ESLint flat config of two blocks, built only from ESLint's core rules `no-restricted-syntax`, `no-restricted-globals` and `no-console`, so it needs no plugin. Its file patterns are relative to the package whose `eslint.config.js` spreads it; that config supplies the TypeScript parser.
- Inputs: the screen block covers `src/**/*.{ts,tsx}` outside `src/ui/`; the component block covers `src/ui/**/*.{ts,tsx}`. Neither covers `*.test.ts` or `*.test.tsx`. The component block's number error skips a file named `icons.ts` directly under `src/ui/`, in the kit and in an app: a node list's `width`, `height` and `x` are drawing coordinates, and syntax cannot tell them from a style's.
- Does: each of these is an error.

  | Block | Error |
  |---|---|
  | Screen | A JSX attribute named `style`, or ending in `Style`; a spread attribute (`{...props}`) on any element |
  | Screen | A name imported from `react-native` other than `FlatList`, `SectionList` or `Platform`; a default or namespace import of it; any import of `react-native-web` or `react-native-svg` |
  | Screen | A lower-case JSX element (`<div>`); the attribute `horizontal` |
  | Screen | A `FlatList` or `SectionList` without `keyboardShouldPersistTaps="handled"` |
  | Component | A number other than 0, bare, quoted or negative, or a quoted number followed by a unit (`'13px'`, `'1rem'`, `'200ms'`; `'100%'` and `'auto'` pass), written as the value of a property named `margin…`, `padding…`, `gap`, `rowGap`, `columnGap`, `fontSize`, `lineHeight`, `fontWeight`, `letterSpacing`, `border…Radius`, `border…Width`, `outlineWidth`, `outlineOffset`, `width`, `height`, `min…` or `max…` of those two, `flexBasis`, `top`, `left`, `right`, `bottom`, `start`, `end`, `inset…`, `shadowRadius`, `shadowOpacity`, `translateX`, `translateY` or `duration`, whether or not the property's name is quoted |
  | Component | A `fontFamily` property; the attribute `allowFontScaling`; a `console` call |
  | Component | The globals `fetch`, `XMLHttpRequest`, `WebSocket`, `EventSource`, `localStorage`, `sessionStorage` and `indexedDB`; a member of any object named one of those, `sendBeacon` or `cookie` (`window.fetch`, `globalThis.localStorage`, `navigator.sendBeacon`, `document.cookie`, `window['fetch']`); `Image` or `ImageBackground` imported from `react-native` |
  | Both | A string or template that is a colour: `#` and 3, 4, 6 or 8 hex digits, or one starting `rgb(`, `rgba(`, `hsl(` or `hsla(` |
  | Both | A string, or a template with no `${}`, as the value of a property or attribute named `color`, ending in `Color`, or named `boxShadow`, `background`, `border` or `outline`. This is what fails `color: 'red'` |
  | Both | The attribute `dangerouslySetInnerHTML` |
  | Both | A `Screen` whose `title` is not a string literal and that has no string-literal `documentTitle`. In `src/ui/` this holds a component that wraps `Screen` and passes a title through |

  The kit's own `eslint.config.js` spreads `uiRules`, so `kit/src/ui/` is held to the component block and `kit/src/gallery/` to the screen block; it turns the three colour and number errors off for `src/ui/tokens.ts` alone.
- Fails: `eslint` exits non-zero, which fails the `lint` script.
- Bounds: syntax only; **What lint cannot catch** lists what passes it.
- Applies: the kit, and every app that spreads it (the app client design holds the starter to that).
- Tests: UI2.
- Sources: probe: ESLint 10.17.0 with typescript-eslint 8.77.0's parser reported the first draft's errors on fixture files, and passed `'#trip-12'`, `margin: 0`, `flex: 1`, `opacity: 0.5`, `width: '100%'` and values read from a tokens object. probe2, same versions, reported each of these: a spread carrying a `style`; a list with no `keyboardShouldPersistTaps` and one with `"always"`; a `Screen` with a computed `title` and no `documentTitle`, or a computed one; `color: 'red'`, a template `` `white` ``, a quoted `'borderColor': 'black'`, `boxShadow: '0 8px 24px #000'` and the attribute `accentColor="blue"`; `top: 13`, `marginTop: -4`, a quoted `'padding': 13`, `letterSpacing`, `flexBasis`, `shadowRadius`, `insetInlineStart` and `translateY` with numbers; `window.fetch`, `window['fetch']`, `globalThis.localStorage`, `navigator.sendBeacon`, `document.cookie`, `new EventSource(...)` and an imported `Image`. A Lucide `rect` node (`width: '18'`) failed the number error in a file of another name and passed in `src/ui/icons.ts`. It passed a list with `"handled"`, a literal title, a computed title with a literal `documentTitle`, `backgroundColor` set from a token or `undefined`, a `boxShadow` template built from tokens, and `fill="none"`. probe3, same versions, reported in `src/ui/`: `padding: '13px'`, `fontSize: '1rem'`, `marginTop: '-4px'`, `duration: '200ms'` and `shadowOpacity: 0.3`; and a `Screen` with a computed `title` and no `documentTitle`, or a computed one. It passed, in `src/ui/`: a component that imports `View` and `Pressable` from `react-native` and applies a `useDragStyles()` look; `width: '100%'`, `height: 'auto'`, `flexBasis: '50%'`, `shadowOpacity: 0` and `shadowOpacity` read from a token; a `Screen` with a computed `title` and a literal `documentTitle`; and, as **What lint cannot catch** records, `padding: '13px 16px'` and a template `` `13px` ``.

**What lint cannot catch**

| Passes lint | Caught by |
|---|---|
| Kit components arranged badly: two competing actions, the key information last | The design lens, on the screen's design; the browser run's screenshots |
| A value passed through a variable or arithmetic before it reaches a style (`const pad = 13`) | `/code-review` on the code PR (rules.md:13), and the design lens reading the addendum's states |
| A component imported into a screen from a package other than the kit, the app's `src/ui/` or the three `react-native` names | The design lens block, where a screen built from anything else is a `flaw`; `/code-review`, where the package is a new line in `package.json` |
| A colour or a size written inside a longer string (`padding: '13px 16px'`), a size written as a template, or either under a property name the errors do not list | `/code-review`; in the kit, C13, C14, C16 and C17 compare what is drawn with the tokens |
| A style object written in `src/ui/icons.ts`, where the number error is off | `/code-review` |
| In `src/ui/`: a third-party component that brings its own look, or a primitive used to rebuild what a kit component already does (an app's own dialog on `Modal`) | The design lens block, whose line on a kit component's job is a `defend`; `/code-review`, where a package is a new line in `package.json` |
| A `Screen` imported under another name, which the title error does not see | `/code-review` |
| A request, a store or an image reached through another package (an HTTP client, a storage module, an image component) | `/code-review`; in the kit, UI5 holds every import to a peer, and the kit has no `dependencies` |
| An app component with a wrong row, or a colour pair that is not in **Contrast pairs** | The design lens (bluebird.md:10 works out each pair); UI4 catches only a missing row |
| Real layout: wrapping at 320 px, 44 px boxes, sideways scroll | The browser run named under "How we'll know it works" |
| The Tab order across a whole screen; VoiceOver on a device | The UX lens on the design; the browser run; the first device run, which the app client design names |

**App components** (the rule, written into `kit/UI_STANDARD.md`)
- Is: how an app adds what the kit lacks. An app holds its own components in `src/ui/` of its client package, exported from `src/ui/index.ts`, and writes them into `UI_ADDENDUM.md` beside that package's `eslint.config.js`.
- Inputs: the addendum has a `## Components` table (columns Component, For, Interactive `yes` or `no`) and a `## Component states` table with the columns of this design's, each interactive component in the first cell of at least one row. It may add icons (a `## Icons` table, drawn with `createIcon`), banner words, and any colour pair its components use that **Contrast pairs** lacks, with the ratios.
- Does: an app component takes every colour, size, gap, duration and breakpoint, and every look, from `useTokens()`, `useMotion()`, `useLayout()`, `useDragStyles()` and the kit's components. That list limits where a component's values and looks come from, not the elements it is built from: a file under `src/ui/`, in the kit or in an app, may be built on React Native's primitives (`View`, `Pressable`, `Text`, `Modal`, `ScrollView`, `Animated` and the like) and on a gesture or animation primitive that draws nothing of its own, within `uiRules`' component block. A third-party component that brings its own look is still out. It adds no token: a new colour, size or duration is a change to the kit. A component any app could use, or one that does a kit component's job, goes into the kit instead. A change to the kit is a framework change with its own design (rules.md:2), short when it adds one component, icon or token, and that design adds the entry to `kit/UI_STANDARD.md`.
- Fails: a literal colour or size fails lint (UI2); a component with no addendum row fails the app's `checkInventory` test (UI4); a generic component kept in an app, or a wrong row, is the design lens's to challenge (R1).
- Bounds: one directory and one file per app.
- Applies: every app that depends on the kit. The kit's own `src/ui/` follows the same rule against `kit/UI_STANDARD.md`.
- Tests: UI2, UI4, R1.
- Sources: None, because it is new.

**`checkInventory`** (`kit/src/standard-check.ts`, exported as `@simplegoapp/kit/standard-check`)
- Is: `checkInventory(markdown: string, exported: string[]): string[]`, the check behind UI3 that an app's test runs on its addendum.
- Inputs: `markdown`, the text of a standard or an addendum; `exported`, the names a `src/ui/index.ts` exports. It considers the names that start with a capital letter.
- Does: returns one sentence per problem, and `[]` for none.
  1. How a cell names a component: the names in a table cell are its backticked words (code spans) that start with a capital letter, each matched whole against an export name. `` `IconButton` `` never satisfies `Button`.
  2. A row of `## Components` must hold exactly one such name in its first cell; otherwise the problem is `Components row <n> must name one component`. Its Interactive cell must be `yes` or `no`; otherwise `Components row <n>: Interactive must be yes or no`.
  3. A first cell of `## Component states` may name several: `` `Button` primary `` names `Button`, and `` `TextField`, `TextArea` `` names both. Only first cells count.
  4. The problems: a considered name with no row in `## Components`; a row there that names no export; a row marked Interactive `yes` whose name is in no first cell of `## Component states`.
- Fails: a `markdown` with no `## Components` table returns the one problem `no Components table`. It never throws.
- Bounds: reads the two tables only; it cannot tell whether a row is true.
- Applies: the kit's UI3, and an app's own test over `UI_ADDENDUM.md`.
- Tests: UI3, UI4.
- Sources: None, because it is new.

**`kit/UI_STANDARD.md`**
- Is: the written standard, one Markdown file shipped in the package, so an app reads the copy that matches the kit it installed. Its sections, in order: `## Tokens`, `## Contrast pairs`, `## Components` (Component, For, Interactive: one row per capitalised export, which is the 26 components and `UIProvider`; Interactive is `yes` for exactly the components named in **Component states**), `## Component states`, `## Overlays`, `## Drag looks`, `## Icons`, `## Layout`, `## Motion`, `## Accessibility`, `## Announcements`, `## Words`, `## Platform differences`, `## Shared screens`, `## The screen rule` (the errors of **`uiRules`** and **What lint cannot catch**), `## App paths`, `## App components`, `## Peer packages` (the peer rows of "Infrastructure and dependencies", name and range).
  - `## Tokens` has two tables. Per scheme (Token, Light, Dark): every `color.*` row and `shadow.overlay.opacity`. Same in both (Token, Value): every other dotted name; an easing is written as its four numbers, comma-separated.
  - `## Component states` keeps the phrase form **Component states** defines, and `## Contrast pairs` prints each ratio to two decimal places.
- Inputs: this design's elements of the same names, whose tables and rules it repeats.
- Does: gives builders and the design lens one place to read the look. Its rule lists are held as follows: **Layout** by UI2 (styles, sideways scrolling), C1, C12, C18 and the lenses; **Motion** by T5, C13 and C14; **Accessibility** by T2 and C1-C16; **Words** by C4, C7, C9, C11, C13 and C14, and the design lens for an app's own labels. `kit/CLAUDE.md` points to it and says what adding a component takes: the component, its rows here, its test, its place in the `Gallery`.
- Fails: a token (UI1), a component or icon name (UI3), a state cell (C16), a contrast ratio or a pair a state uses (T2, C16), or a peer package (UI5) in the code that the document does not match fails that test.
- Bounds: one file. `## Overlays`, `## Drag looks` and the rule lists are prose that no test reads: C13, C14 and C17 hold the code to values written in the tests, and a reviewer reads those sections against this design in the PR diff.
- Applies: every app on the kit.
- Tests: UI1, UI3, UI5, T2, C16.
- Sources: None, because it is new.

**The design lens block** (appended to `plugins/standard/skills/system-design/lenses/bluebird.md`)
- Is: these lines.

  ```
  ## UI standard
  - Apply to each screen of an Expo client that depends on `@simplegoapp/kit`, or that the design proposes to build on it; `kit/` itself is one.
  - Never apply to `basetobase/`, a server-rendered page (`app.Page`) or an email.
  - The standard is `kit/UI_STANDARD.md` in simplegoapp; in an app, `UI_STANDARD.md` inside the installed `@simplegoapp/kit`, with the app's `UI_ADDENDUM.md` and the addendum rows the design proposes. It is the established look.
  - Kit not installed: read `kit/UI_STANDARD.md` from simplegoapp at the commit the design names. No commit named, or the file cannot be read → `unspecified`.
  - A screen built from anything but the kit's components, the addendum's, `FlatList`, `SectionList` and `Platform`, or with a one-off style → `flaw`. A component under `src/ui/` is not a screen here: it may use React Native primitives.
  - A colour, type size, spacing, radius or duration outside the tokens → `flaw`.
  - A new kit component, token, icon or state with no entry added to `kit/UI_STANDARD.md` → `flaw`.
  - An app component with no row in `UI_ADDENDUM.md`, or an interactive one with no states row → `flaw`.
  - An app component that does a kit component's job, or that any app could use → `defend`: name the kit component or the kit change.
  - A `Select`, `ChoiceDialog` or `Columns` with no stated largest count → `unspecified`; a count past the standard's ceiling → `flaw`.
  ```

- Inputs: the design under review and the standard. Before an app installs the kit, the lens reads the standard from simplegoapp at the commit the app's design names as its pin ("Decisions"): the repository is public ("Infrastructure and dependencies"), so `https://raw.githubusercontent.com/aghchan/simplegoapp/<commit>/kit/UI_STANDARD.md` serves it.
- Does: holds every design that adds or changes an Expo client screen to the standard before code exists, an app's first client design included; UI2 holds the code after. It leaves the dashboard, the server-rendered pages and email as they were reviewed before (owner, "Decisions"). A component under `src/ui/`, a later kit dialog built on `Modal` included, is not held by the built-from line; the block's token, entry, addendum-row and kit's-job lines still hold it.
- Fails: a design that breaks a line gets that line's challenge.
- Bounds: 11 non-empty lines; the lens grows from 14 to 25, within the cap of 40 (plugins/standard/standard_test.go:30, :414-415). The contract's rule on `## <Language>` blocks (plugins/standard/skills/system-design/lenses/_challenge.md:13) does not switch this block off: its first two lines say when it applies.
- Applies: every repository with the standard plugin.
- Tests: R1.
- Sources: plugins/standard/skills/system-design/lenses/bluebird.md:1-14; :5 defines a screen as "a page, view, dialog or form", which is why the block names its exclusions. thetraveler's `origin/main` at c752763 holds only `.gitignore`, `CLAUDE.md` and `README.md` (`git ls-tree`, 2026-12-25), so its first client design is written before any kit is installed.

**The `kit` job** (in `.github/workflows/ci.yml`)
- Is: a third job beside `verify` and `plugin`: `runs-on: ubuntu-latest`, `timeout-minutes: 10`, `permissions: contents: read`.
- Inputs: the triggers ci.yml already has (:2-7). No secret and no service.
- Does: `actions/checkout@v6`; `actions/setup-node@v6` with `node-version: 24`, as `plugin` does (:26-28); `npm install --global pnpm@12.30.1`; then `make check-kit`, as `verify` runs `make check-api` (:20).
- Fails: any step failing fails the job, as a failed `verify` does. **`check-kit`**'s Fails says how its lines fail.
- Bounds: the `timeout-minutes` of Is, a chosen cap. With the rows of "Infrastructure and dependencies" and automatic peers off, a cold install left 903 package directories under `node_modules/.pnpm`, 590 MB (the coordinator's strict-mode install, 2026-12-25; the lockfile the code PR commits gives the final count). The probe's three-test jest run under both presets took 8 s on its own machine; the full suite's time on a runner is first known from the PR's run.
- Applies: every push to `main` and every pull request that ci.yml runs for.
- Tests: J1.
- Sources: .github/workflows/ci.yml:2-30. Node 24 is within Expo's range (`"node": "^22.13.0 || ^24.3.0 || ^26.0.0 || >=27.0.0"`, `package.json` in the `sdk` tarball). pnpm 12.30.1 is the registry's latest, published 2026-12-17 (`dist-tags.latest` and `time` in https://registry.npmjs.org/pnpm, read 2026-12-25). pnpm runs the version `packageManager` names whichever pnpm starts it (probe: `npx pnpm@12.29.0 install` ran as 12.30.1).

**`check-kit`** (in `Makefile`)
- Is: a fourth phony target, named on the `.PHONY` line beside `api`, `check-api` and `test` (Makefile:1). Its recipe is four lines: `pnpm install --frozen-lockfile`, `pnpm --filter @simplegoapp/kit run typecheck`, `pnpm --filter @simplegoapp/kit run lint` and `pnpm --filter @simplegoapp/kit run test`, the scripts of **The package**.
- Inputs: None, because it reads no variable and takes no argument. It expects Node and `pnpm` on the path; **the `kit` job** installs both before it calls the target.
- Does: runs the four lines in that order from the repository root; `make` stops at the first that fails.
- Fails: a failing line ends `make` with a non-zero status, and nothing is retried. A lockfile that does not match a `package.json` fails the first line, and so do a dependency with an install script that `allowBuilds` does not name ("Security") and a peer that no row of "Infrastructure and dependencies" supplies. With no `pnpm` on the path the first line fails.
- Bounds: None, because it sets no limit of its own; in CI the job's timeout bounds it.
- Applies: the `kit` job, and a developer's machine before a push, as `check-api` serves both (Makefile:6-7, .github/workflows/ci.yml:20). It is no prerequisite of `test`, so `make test` stays Go-only and needs no Node.
- Tests: J1.
- Sources: Makefile:1-10; .github/workflows/ci.yml:20.

## API contract

None: the design adds no HTTP endpoint and changes nothing in `api/v1/openapi.yml`. The contract apps build against is the package's exported surface, specified under "Fit with existing features" (**Package surface**, **Components**).

## Data model and migrations

None: no table, column or index. The kit's `ui` part keeps nothing between renders but one toast, the scheme, the window width, the reduced-motion answer and whether a `Header` is mounted, all in memory.

## Scaling

- **Requests, rows and payloads: none.** The `ui` part makes no network call and stores nothing; lint forbids `fetch` and browser storage in `src/ui/` (**`uiRules`**).
- **Size.** 19 colours in two schemes, 26 components, 16 icons, one document. Each is a table row that UI1 and UI3 check, so growth shows as a row in a design.
- **Cost of a render.** `useTokens()` re-renders its callers when the device's scheme changes. `useLayout()` re-renders its callers on each window resize event; in the kit those are `Screen`, `Header` and `Columns`. `useMotion()` costs one query and one listener however many callers there are, because `UIProvider` holds both: a drag layer whose every item calls it makes one native query, not one per item, and an overlay mounted later starts with the answer. T5 mounts 80 callers, an illustrative count that no design sets: the acceptance trip's 8 days (below) at 10 stops a day, 8 × 10. Showing or dismissing a toast re-renders no `Screen` and no `useToast` caller, because the context value they read keeps its identity (`UIProvider` row); the toast itself and each scrolling `Screen`'s spacer re-render.
- **What grows with data, and what breaks first.** `ChoiceDialog` draws one row per option, and `Columns` and `Stack` draw every child; none is virtualised, and no virtualised list is added.
  - The ceilings: a `Select` or a `ChoiceDialog` holds at most 50 options, and a `Columns` at most 31 children. Both numbers are chosen, not measured. 50 rows of 44 px are 2,200 px, about 3.7 heights of the 592 px panel in a 320 × 640 window (2,200 / 592). 31 is one column per day of the longest month.
  - The kit does not throw past them (C8, C12): a count that comes from data must never crash a screen. They are a design duty: **Layout** says what a screen does past a ceiling, and **the design lens block** holds a design to it.
  - thetraveler's first use is a trip's days, 8 for the acceptance trip the owner set: "a Colorado trip from Christmas to New Year" (owner, 2026-12-04), read here as 25 December to 1 January inclusive, 7 days of December and 1 of January. That is far below both.
  - What gives first is the time a long `ChoiceDialog` takes to open. It is not measured here, because no app exists to measure in: the `Gallery` holds a 50-option `Select`, and the app client design's browser run records how long it takes to open ("Not proved by this PR").
- **Timers and memory.** **Toast**'s Bounds give the most toasts and timers that exist, and its step 3 says what becomes of a replaced toast's timer (C14).
- **CI.** One more job per CI run, held to the timeout **the `kit` job** sets, at $0 while the repository is public ("Infrastructure and dependencies"). Ten times the pull requests cost the same.
- **Bundle bytes.** Not measured, for the same reason. The kit adds no package to a web build beyond what an Expo Router app already ships (`react-native-web`, `expo-router`, `react-native-safe-area-context`; `template` `package.json`). The app client design's web export is the first place the bytes can be read.

## Infrastructure and dependencies

No service, queue, bucket, database, secret or config key.

| Package | Peer range | Dev version | Dev version from |
|---|---|---|---|
| `expo` | ~58.1.5 | 58.1.5 | `sdk` (the tarball's own version) |
| `react`, `react-dom` | ~19.3.0 | 19.3.0 | `sdk` :103-104 |
| `react-native` | ~0.88.2 | 0.88.2 | `sdk` :105 |
| `react-native-web` | ~0.21.4 | ~0.21.4 | `sdk` :106 |
| `expo-router` | ~58.1.2 | ~58.1.2 | `sdk` :79 |
| `react-native-safe-area-context` | ~5.11.1 | ~5.11.1 | `sdk` :114 |
| `react-native-svg` | ~15.16.0 | 15.16.0 | `sdk` :115 |
| `@react-native-community/datetimepicker` | ~9.2.1 | 9.2.1 | `sdk` :8 |
| `expo-linking` | not a peer | ~58.0.18 | `sdk` :61 |
| `expo-constants` | not a peer | ~58.0.16 | `sdk` :39 |
| `react-native-screens` | not a peer | ~4.31.0 | `sdk` :113 |
| `react-native-gesture-handler` | not a peer | ~3.3.0 | `sdk` :107 |
| `react-native-reanimated` | not a peer | 4.7.1 | `sdk` :112 |
| `react-native-worklets` | not a peer | 0.13.3 | `sdk` :111 |
| `@react-native/metro-config` | not a peer | 0.88.2 | React Native's own version |
| `jest-expo` | not a peer | ~58.0.18 | `sdk` :101 |
| `jest`, `@types/jest` | not a peer | 30.5.2, 30.0.0 | `jest-expo` 58.0.18 accepts `^29.0.0 \|\| ^30.0.0` (registry) |
| `@react-native/jest-preset` | not a peer | 0.88.2 | `jest-expo`'s peer `^0.88.2` (registry) |
| `@testing-library/react-native`, `test-renderer` | not a peer | 14.1.1, 1.3.4 | registry latest; its peers are `react >=19.0.0` and `test-renderer ^1.0.0` |
| `@testing-library/react`, `@testing-library/dom` | not a peer | 16.3.3, 10.4.2 | registry latest; the web preset's tests query the DOM |
| `typescript`, `@types/react` | not a peer | ~6.0.3, ~19.3.0 | `template` `package.json` |
| `@types/node` | not a peer | 24.19.5 | the registry's newest 24.x, the Node major **the `kit` job** runs; the tests read files |
| `eslint` | not a peer | 10.17.0 | registry latest |
| `typescript-eslint` | not a peer | 8.77.0 | registry latest; its peer is `typescript >=4.8.4 <6.1.0`, which rules out TypeScript 7.1.2, the registry's latest |

- **Peers.** Each peer range is `~` of the SDK's pin, so an app takes a later patch of that pin without a kit change ("Decisions"). Each peer is a dev dependency too, at the string the SDK names, so the kit's tests run on the pins; UI6 holds every dev dependency the SDK names to its string. `pnpm-lock.yaml` fixes every version exactly, the transitive ones included. Registry facts are from `https://registry.npmjs.org/<package>`, read 2026-12-25.
- **No automatic peers.** `pnpm-workspace.yaml` sets `autoInstallPeers: false` and `strictPeerDependencies: true`. The seven rows from `expo-linking` to `@react-native/metro-config` are peers of `expo-router` and of its `react-native-drawer-layout` dependency; the kit imports none of them, and they are not kit peers. A new unlisted peer fails the install until a row is added.
  - With automatic peers on, the lockfile resolved `react-native-gesture-handler` 3.5.2, `react-native-reanimated` 4.9.0, `react-native-worklets` 0.15.0 and `@react-native/metro-config` 0.89.1, against the SDK's ~3.3.0, 4.7.1, 0.13.3 and 0.88.2 (the infrastructure lens's install in review round 1, which the coordinator reproduced, both 2026-12-25).
  - With the two settings and the seven rows, `pnpm install` passed in strict mode and resolved 3.3.0, 4.7.1, 0.13.3 and 0.88.2 (the coordinator's install, same day, exact peers).
  - Not rerun on that install: jest, the `@types/node` row and the `~` peer ranges. The builder's J1 proves all three.
- **Expo Go.** The native peers are in App Store Expo Go for SDK 58: `expo-go` lists `@react-native-community/datetimepicker` 9.2.1 (:18), `expo-router` (:71), `react` (:90), `react-native` (:91), `react-native-safe-area-context` (:97) and `react-native-svg` (:99). `react-dom` and `react-native-web` are web-only and hold no native code. `kit/expo-go.json` is a committed copy of the package names under `dependencies` in `expo-go`, and UI5 holds every other kit peer to it.
- When Expo Go moves to a new SDK, the peer rows, the dev rows and `kit/expo-go.json` move with it, in the SDK upgrade that the app client design's rule opens.

- Tools: Node and pnpm, at the versions **the `kit` job** installs; its Sources say where each version comes from.
- Cost: $0 a month. Standard GitHub-hosted runners are free in public repositories (https://raw.githubusercontent.com/github/docs/main/content/billing/concepts/product-billing/github-actions.md:127-129, read 2026-12-25), and this repository is public (`gh api repos/aghchan/simplegoapp` answered `"private": false` on 2026-12-25). Were it made private, each run would draw at most **the `kit` job**'s timeout from the account's allowance; the Actions budget is $0 (owner), so runs would stop at the allowance and never bill.
- The npm registry is read without an account, once for each package of a cold install (the count is in **the `kit` job**'s Bounds). Its limits on anonymous installs are not verified: no published figure was read; npm's registry policy pages would verify it. A refused install fails the job and is re-run.
- Nothing to switch off on rollback: the job leaves with the revert.

## Security

- **Callers.** None: no route, message or job. The `kit` job runs on GitHub's runner with a read-only token and no secret.
- **Inputs.** Props, from the app's own code and from data it passes on.
  - Text is drawn as text. The kit never parses HTML, and lint forbids `dangerouslySetInnerHTML` in screens and components (**`uiRules`**).
  - Four components take an internal `href`: `LinkButton`, `ListRow`, `Header` and `Screen` (for `back`). They share the one check of **App paths**, so an `href` built from data cannot point outside the app's origin. C6 holds the rule, and C1, C2 and C11 give each of the other three a bad `href`.
  - Only `LinkButton` takes an external `href`, which must be https. A `javascript:`, `data:` or other scheme never becomes a link, and an external link carries `noopener noreferrer`, so the opened site learns neither the app's window nor the address of the screen it came from (**Components**, `LinkButton`).
  - `DateField` and `TimeField` accept one string form and throw on any other.
  - `createIcon` accepts seven tag names and fifteen geometry attributes and throws on any other (**Components**, `Icon`). None of the fifteen takes a `url(...)` reference, as `fill`, `filter`, `mask` and `clip-path` do (`mdn`, under web/svg/reference/attribute/: fill/index.md:400, filter/index.md:32, mask/index.md:59 and clip-path/index.md:58, each an example whose value is `url(#…)`), so a node list cannot carry script, a link or a reference to another document (C3).
- **Secrets.** None added, none read.
- **Personal data.** The `ui` part stores none, logs none and sends none, as far as lint can show. **`uiRules`**' component block forbids the logging, request, storage and image routes its rows list. **What lint cannot catch** lists the routes that pass, a request made through another package among them. A toast's message and a field's value live in memory until they leave the screen. On the web an announced text also sits in one of the two hidden regions, which are mounted at the app's root; it is withdrawn when the toast, banner or state that announced it leaves (**Announcements**), and the app dismisses the toast on sign-out (**Toast**, Applies). So an announced text does not outlive what announced it, and no toast outlives the session, on a shared computer too.
- **The document title.** A browser keeps a visited page's title in its history (`mdn` mozilla/add-ons/webextensions/api/history/historyitem/index.md:9 and :19-20: a history item holds "The title of the page"), and a page has no call that removes one: the `History` interface it is given moves through the tab's own entries and adds or replaces one (`mdn` web/api/history/index.md:32-47, its whole list of methods). So a title outlives sign-out, on a shared computer too; the owner ruled that the web app keeps API data in the tab's memory only. So the document title never carries data from the API. It names the kind of screen (**Words**); a `Screen` whose `title` shows data passes a fixed `documentTitle`; and lint fails a computed `title` with no literal `documentTitle`, in a screen and in a component under `src/ui/` (UI2). This covers titles only: which identifiers a URL path carries is the app client design's to state (its row in **What exists, and what changes**).
- **Supply chain.** Installs use `--frozen-lockfile`. pnpm 12 runs no dependency's install script unless `pnpm-workspace.yaml` allows it, and fails the install on one it was not told about (probe: `ERR_PNPM_IGNORED_BUILDS` for `@parcel/watcher@2.6.0`, a dependency of jest). The workspace sets `allowBuilds: { '@parcel/watcher': false }`; jest ran in the probe with that script denied. A new dependency that wants to run a script therefore stops CI until a person decides. With automatic peers off, nothing is installed that "Infrastructure and dependencies" does not name or a named package does not depend on.
- **The web page's policy.** The kit loads no font, image or script, from its own origin or another, and adds no `<style>` element of its own. What `react-native-web` injects is for the web-serving design's content security policy to allow.
- **Licence.** The icon shapes are Lucide's; `kit/src/ui/icons.LICENSE` carries the notice their licence requires (**Icons**).

## Failure and rollback

- **No run-time dependency can be down.** The kit fetches nothing: the font is the system's and the icons are in the source.
- **The scheme is unknown:** light (`useTokens()`).
- **The reduced-motion answer is late, or never comes:** no motion (`useMotion()`).
- **A programming error**, which is every case an element's Fails says throws: the component throws the message that line gives, in development and in production alike. The app's error boundary, which the app client design owns, decides what the person sees; each element's Tests name the test that holds its message.
- **A confirmed request never returns.** A busy `ConfirmDialog` has no way out by design, so the bound is the request's: the caller sets `busy` only for a request with a timeout, and ends it by closing the dialog or setting `error` (**`ConfirmDialog`**, Fails). A caller that breaks the duty holds the person until they reload.
- **A dialog's opener is gone when it closes** (a deleted row, a moved item): focus goes to the element with the opener's `id`, else to the screen's title (**Overlays**).
- **A second toast arrives while one that stays is showing:** a toast that only confirms is dropped; one that stays replaces the first, whose action is then gone. No data depends on it, because an action that destroys data asked first (**Layout**).
- **A retry succeeds while its failure toast is still showing:** the caller dismissed that toast when the retry started (**Toast**, Bounds); a caller that breaks the duty leaves a stale failure on screen until it is dismissed.
- **More options or columns than the ceiling:** nothing throws; the dialog opens slowly or the board scrolls far ("Scaling").
- **Bad data in an external link:** the label is drawn as text and nothing is opened (C6).
- **A peer package is missing in an app:** the app's install warns and its bundle fails to build; nothing reaches a person.
- **A dependency gains a peer no row supplies:** the install fails in strict mode, and so the job, until a row is added.
- **Expo Go moves to SDK 59:** the iPhone path stops until the peers move, and the web app keeps working; the rule and its automation are the app client design's.
- **The registry or GitHub is down:** the job fails and is re-run. Nothing deployed depends on the job.
- **A bad release.** The code PR is reverted: no data, schema or config exists to undo. An app pins the kit by commit ("Decisions"), so it is unaffected until it moves its pin, and goes back by restoring the old one. Reverting the lens block also raises `plugin.json`'s version again, for the reason its row in **What exists, and what changes** gives. No test runs a revert: it is `git revert`, with nothing of the design's own to exercise.

## How we'll know it works

All are committed in the code PR. Kit tests are jest under both presets (`jest-expo/ios` with `@testing-library/react-native`, `jest-expo/web` with `@testing-library/react`) unless a line names one. Each test is seen to fail once with its behaviour removed before it is trusted.

**Tokens and the document**
- T1. Every `color` value is `#` and 6 or 8 hex digits; `tokens.light` and `tokens.dark` have the same keys; every value outside `color` and `shadow.overlay.opacity` is equal in both.
- T2. Every pair in `kit/UI_STANDARD.md`'s contrast table is recomputed from `tokens`, unrounded, and meets its floor in both schemes; the scrim pair is computed after blending; each ratio the table prints equals the recomputed one to two decimal places. A copy of the tokens with light `muted` set to `#8A939E` (3.11 on `bg`) fails it, and so does a fixture table with one printed ratio changed.
- T3. `useTokens()` returns `tokens.dark` for `'dark'`, `tokens.light` for `'light'`, `null` and `undefined`, and re-renders when the mocked scheme changes.
- T4. `useLayout().wide` is false at 639 and true at 640.
- T5. `useMotion()` under `UIProvider` is all zeros before the mocked query answers and while it answers true, the token values when it answers false, flips on a `reduceMotionChanged` event, and stays zero when the query rejects. With 80 callers mounted ("Scaling" says where the count comes from) the query is called once and one listener is added; with two callers mounted and one then unmounted, a change event still reaches the other. Outside `UIProvider` it throws. Web preset, nothing mocked (jsdom has no `matchMedia`): `UIProvider` mounts and unmounts without throwing.
- UI1. Flattened to dotted names, `tokens.light` equals the document's Light column plus its same-in-both table, and `tokens.dark` its Dark column plus that table, name for name and value for value. A fixture document with `primary`'s light value changed fails, and so does a fixture token the document lacks.
- UI3. `checkInventory` over the document and the kit's exports returns `[]`; the document's icon table names exactly the keys of `icons.ts`. A fixture export with no row, a fixture row with no export, a fixture interactive row with no states row, and an interactive `Button` whose only states row is `` `IconButton` `` each return one problem.
- UI4. `checkInventory` over a fixture addendum and fixture exports: a full addendum returns `[]`; a missing row, a missing states row, a `Button` whose only states row is `` `IconButton` ``, a Components row that names two components, an Interactive cell of `Yes`, and a text with no Components table each return their problem.
- UI5. `kit/package.json` has no `dependencies`; its `peerDependencies` are exactly the document's `## Peer packages` rows, name and range; every peer but `react-dom` and `react-native-web` is a name in `kit/expo-go.json`; and every package a file under `kit/src/` imports, test files apart, is a peer. A fixture peer the list lacks and a fixture import of a dev-only package each fail.
- UI6. Every `devDependencies` entry that the installed `expo/bundledNativeModules.json` names has exactly the version string it names. A fixture with `react-native-reanimated` at `4.9.0` fails.
- UI7. Every path in `kit/package.json`'s `exports` names a file that exists, and the files behind `.`, `./eslint`, `./standard-check` and `./gallery` export `tokens`, `uiRules`, `checkInventory` and `Gallery`. Its `test` script starts jest once with `TZ=America/Denver` and once with `TZ=Pacific/Auckland`; a fixture `package.json` whose script lacks the second fails.

**Lint**
- UI2. ESLint with `uiRules` over fixture files placed under `src/` and `src/ui/`: one fixture for each banned name and each form in **`uiRules`**' table fails with that row's error and no other. Among them: a spread carrying a `style` on a `FlatList`; `color: 'red'` in a screen and in a component; `top: 13` and `marginTop: -4`; `window.fetch`, `navigator.sendBeacon` and `globalThis.localStorage`; a list without `keyboardShouldPersistTaps="handled"`; a `Screen` with a computed `title` and no literal `documentTitle`, in a screen and in a component under `src/ui/`; and, in a component, `padding: '13px'` and `shadowOpacity: 0.3`. A screen built from kit components with a `FlatList` that sets `keyboardShouldPersistTaps="handled"` passes. So does a component that imports `View` and `Pressable` from `react-native`, applies a `useDragStyles()` look, and is styled only from `useTokens()` with `margin: 0`, `flex: 1`, `opacity: 0.5`, `width: '100%'` and the string `'#trip-12'`. A Lucide `rect` node passes in `src/ui/icons.ts` and fails in a file of another name. `kit/src/ui/tokens.ts` passes only with the kit's own override.

**Components**, each against its element; C16 covers the looks and C18 the sizes
- C1. `Screen`.
  - Title: one level-1 heading with the title; an empty title, an empty `appName`, and `Screen` outside `UIProvider` each throw their message.
  - Document title (web): `<title> — <appName>`; `documentTitle` wins over `title`; after going to a second screen and back it is the first screen's again; a title change on the unfocused screen leaves it alone.
  - Focus: on the title after the screen gains focus (web). iOS: the title has the header role, and `sendAccessibilityEvent` is called with it and `'focus'`.
  - Back: with `back`, a link named "Back" with that `href` precedes the title; a bad `back.href` throws.
  - Insets and gaps, with mocked insets of top 47 and left 59 and no `Header`: it applies top 47, left 59 and the bottom inset; the gaps (24, 8, 24, 32) equal `tokens`' steps; `width="text"` caps at `layout.textMax`; the gutter is 16 at 500 px and 24 at 1000 px.
  - Scroll: with `scroll` the children are inside one scroll view, which is not `horizontal`.
  - Keyboard (iOS): the scroll view has the three props; with `scroll={false}` the children are inside the avoiding view and there is no scroll view.
- C2. `Header` at `/trips/12` with links `/` and `/trips`: `/trips` has `aria-current="true"` and the Current look, `/` has neither; at `/trips` it has `aria-current="page"`; the app name is not a link; on the web it is a `banner` holding a `navigation` named "Main". With insets of top 47 and left 59 its top padding is 47 + 8 and its left padding 59 plus the gutter, and a `Screen` under it adds no top inset but still the side and bottom ones. Mounted above a scrolling `Screen`, as a root layout mounts it, it is outside that `Screen`'s scroll view. Its fill is `color.bg` in light and in dark. A link with the `href` `/\evil.example` throws, and so does a `Header` outside `UIProvider`.
- C3. `Text` draws each variant's size and line height from `tokens`; `Heading` has level 2; an `Icon` with no label is hidden from the accessibility tree and one with a label is an image of that name; every `IconName` renders; `createIcon` with tag `script` throws, and so does one with the attribute `fill` set to `url(https://x.example/a.svg#b)`.
- C4. `Button`: Enter and Space call `onPress` on the web; disabled, it cannot take focus, a press calls nothing, and its reason is the element `aria-describedby` names; busy, it shows `busyLabel`, keeps focus, and a press calls nothing; `busy` with no `busyLabel`, and `disabled` with `busy`, are type errors (`@ts-expect-error` lines); given both at run time it is disabled.
- C5. `IconButton` and `DragHandle` are named by `label`, throw on an empty or blank one, call `onPress` on a press and on Enter, and carry a given `id`.
- C6. `LinkButton`: `/trips` renders an `<a href="/trips">` on the web. Without `external`, each of `trips`, `//evil.example`, `https://x.example`, `/\evil.example`, `/<tab>/evil.example`, `/<newline>/evil.example`, `/(a)//evil.example` and `/a b` throws; `/trips/12?next=//x` passes, and so does `/(?)//evil.example`, whose rendered `<a href>` resolves against the page's address to the app's own origin (the router strips groups from the path only, before the `?`; probe3: `stripGroupSegmentsFromPath` left it unchanged, and it resolved to the path `/(` on `https://app.example`). `https://x.example` with `external` has `target="_blank"`, `rel="noopener noreferrer"`, the `external` icon and a name ending ", opens in the browser" on the web, and calls `Linking.openURL` on iOS; `javascript:alert(1)` and `http://x.example` with `external` render text and no link; with `onPress` it is a button.
- C7. `TextField`: the label names the input; `maxLength` reaches the input; the error line is in the document before any error, with `aria-live="polite"` on the web, and the input's `aria-describedby` names it; with `error` it reads `Error: <error>` and the input has `aria-invalid`; on iOS `announceForAccessibility` is called with `Error: <error>` when the error appears and when it changes, once while `error` keeps the same words, and again after `error` is cleared and set to the same words; Enter calls `onSubmit`. `TextArea`: Enter does not; `rows` 1 and 20 draw as 2 and 8.
- C8. `Select` and `ChoiceDialog` on the web: ArrowDown on the field opens the dialog with focus on the chosen option; ArrowDown, End and Home move focus and stop at the ends; Enter calls `onChange` once with the focused option, and `onChoose` runs before `onClose`; Escape, "Cancel" and the scrim close with no call; focusing an element outside the open dialog puts focus back inside it; after closing, focus is on the `Select`. With the opener remounted under the same `id` while the dialog was open, focus is on the new element; with the opener still present, on it. The chosen option has `aria-selected` and the `check` icon; duplicate values throw; an unknown `value` shows the placeholder; no options shows "Nothing to choose." On iOS a press opens it and a press on an option chooses. A `ChoiceDialog` with 51 options renders all 51 and throws nothing.
  - What the field exposes. Web: a `Select` labelled "Day" has the accessible name "Day <option label>" with a value and "Day Choose…" with `null`; after choosing, focus is on it and its name carries the new label; with `error` its accessible description is `Error: <error>` and it has no `aria-invalid`. iOS: its `accessibilityLabel` is "Day" and its `accessibilityValue.text` is the option's label, or "Choose…".
- C9. `DateField` and `TimeField`.
  - Web: the input has the type, `min`, `max` and `required`, and a change event calls `onChange` with its value, one outside `min` to `max` included; with `error` the input's accessible description is the error line.
  - iOS, with a faked clock: a press opens the dialog; "Done" calls `onChange` with the picked value; "Cancel" calls nothing; "Clear" calls `onChange('')` and is absent with `required`. An empty field reads "Choose…". An empty `DateField` whose `min` is after today opens on `min`, and "Done" untouched calls `onChange(min)`. An empty `TimeField` opens on 12:00, and "Done" untouched calls `onChange('12:00')`. Each field's `accessibilityLabel` is its `label`, and its `accessibilityValue.text` is the formatted value, "Choose…" when empty, and the picked value's text after "Done".
  - Both: `2026-02-30`, `25:00` and `12/25/2026` throw the message for the prop they were passed as; `min` after `max` throws.
  - Time zones (iOS preset), through the picker and back unchanged. These cases are one file, `src/ui/DateField.zones.test.tsx`, and the zone is set where the `test` script starts jest (**The package**), never inside a test. The file's first test fails unless `process.env.TZ` is one of the two zones, so a run with no zone fails it; each zone's cases run only under that zone and first assert its offset, so a zone that did not take effect fails. With `America/Denver` (`getTimezoneOffset()` is 420 at noon on 2027-03-13 and 360 on 2027-03-14): the dates `2027-03-14` and `2026-11-01`, days its clocks change, and, with the clock on 2027-03-14, the time `02:30`. With `Pacific/Auckland` (−780 at noon on 2027-01-15): the date `2027-01-15`, where local noon is the day before in UTC.
- C10. `SegmentedControl`. Web: a `radiogroup` named by `label`; ArrowRight chooses the next segment and wraps from the last; only the chosen segment is in the Tab order. iOS: a press on a segment calls `onChange` once with its value. Both: 1 and 5 options, and a `value` that is no option, throw.
- C11. `Card` has no button role. `ListRow` with `href` is a link with the `chevronRight` icon, and with `onPress` a button; with the `href` `/\evil.example` it throws. `Banner`'s text starts with its word; mounting it, and changing its message, puts its text in the status region on the web and calls `announceForAccessibility` on iOS; unmounting it empties the status region.
- C12. `Stack` and `Row` put the given gap between children, and a `gap` of 5 is a type error (an `@ts-expect-error` line). `Stack` is a column. `Row` is a row with `alignItems: 'center'` and `flexWrap: 'wrap'`, and its `align` values `start`, `center` and `between` give `justifyContent` `flex-start`, `center` and `space-between`. `Columns` at 1000 px is a row inside a `region` named by `label` with `tabIndex=0`; at 500 px it is a column with no region and no `tabIndex`. A `Columns` with 32 children renders all 32 and throws nothing.
- C13. `ConfirmDialog`.
  - Opening: focus is on "Cancel", the dialog is named by its title, and `Keyboard.dismiss` is called. Its width cap is `layout.overlayMax`; the gaps (16, 24, 8) equal `tokens`' steps; the buttons are outside the scrolling body. In light and in dark, the panel's fill, border and shadow equal `color.bg`, `color.border` and `shadow.overlay`, and the layer behind it is `color.scrim`.
  - Closing: Escape, "Cancel" and the scrim each call `onCancel` once and never `onConfirm`; the confirming button calls `onConfirm` once; with `danger` it is the danger variant.
  - Busy: the button shows `busyLabel`; "Cancel" has the Disabled look and `aria-disabled`, is still in the Tab order and has no reason line; a second press, "Cancel", Escape and the scrim call nothing. `busy` with no `busyLabel` is a type error.
  - Error: the error line is in the dialog before any error, with `role="alert"` on the web; with `error` it reads `Error: <error>`, the buttons work, and on iOS `announceForAccessibility` is called with it. A second failure with the same words: with `error` unchanged, setting `busy` empties the line and clearing `busy` sets it again, which on iOS is a second `announceForAccessibility` call.
  - Focus (web): focusing an element outside the open dialog puts focus back inside; after closing, focus is on the opener; with the opener unmounted in `onConfirm`, focus is on the screen's title.
  - Motion, with fake timers: with the reduced-motion mock answering false, a closed dialog is still present just before `motion.exit` has passed and gone after it; with it answering true, the dialog appears and leaves with no timer advanced.
- C14. Toast, with fake timers.
  - Timing, with the reduced-motion mock answering false: a `done` toast is still there just before `time.toast` plus `motion.exit` has passed, and gone after it; with the pointer over it, it is still there, and it leaves after the pointer does. A `done` toast with an action, and a `failed` one, are still there after 60 s and leave on "Dismiss". With the mock answering true, a toast appears at once and is gone when `time.toast` has passed.
  - Replacing: a second `done` toast shown at 4000 ms is still there at 5200 ms, so the first timer did not remove it. A `done` toast with no action, shown while one with "Undo" or a `failed` one is showing, is dropped. A toast that stays replaces the one showing, whose action can no longer be pressed. After `dismiss()` removes a `failed` toast, a `done` toast with no action is shown and announced.
  - Look and announcing: a `failed` toast has the `error` icon named "Error" and a `done` one has none. In light and in dark, the toast panel's fill and border equal `color.surface` and `color.border`. Web: at `UIProvider`'s first render, before any toast, the status region and the alert region are both in the document and empty. Showing a `done` toast puts its message in the status region, and a `failed` one puts `Error: <message>` in the alert region; the same `done` message shown a second time empties the status region and then sets that text again, which a `MutationObserver` on the region sees as two changes. Once a toast has left, been dismissed or been replaced, neither region holds its text. On iOS each `show` calls `announceForAccessibility`, the repeated one included.
  - Place (web): the toast precedes the `Header` in the Tab order; showing it moves no focus; when it leaves while focused, focus is on the screen's title. A toast shown on one screen is still present after a navigation. A scrolling `Screen`'s spacer appears with the toast and leaves with it.
  - Keyboard (iOS), with a mocked bottom inset of 34: after a mocked `keyboardWillShow` event whose `endCoordinates.height` is 300, the toast's bottom offset is 300 + 16; after `keyboardWillHide` it is 34 + 16 again.
  - Renders: a `Screen` and a `useToast` caller render the same number of times before and after `show` and `dismiss`. `useToast` outside `UIProvider` throws.
- C15. `EmptyState` and `ErrorState` each draw their action as a secondary button; mounting an `ErrorState` puts its message in the alert region, and a `LoadingState` its label in the status region (iOS: `announceForAccessibility`), and unmounting each empties its region; `LoadingState` draws 3 blocks by default, 1 for `rows={0}` and 10 for `rows={50}`.
- C16. The test reads `kit/UI_STANDARD.md`'s `## Component states` table. The Hover and Focus columns are checked under `jest-expo/web` only, where those states exist; the other columns under both presets. For every row, in light and in dark, the rendered style of each state equals what the cell's phrases say; a phrase the test does not know fails it. Four overlaps, by the precedence rule: a focused field with an error; the chosen segment hovered and pressed; the current `Header` link hovered and pressed; a chosen `ChoiceDialog` option hovered. Outside the Disabled column, every part's colour and the fill it is drawn on form a pair that the document's `## Contrast pairs` table lists; a `no fill` part is checked on `bg` and on `surface`.
- C17. `useDragStyles()` returns the four **Drag looks**, in light and in dark.
- C18. Under both presets, the style of each of these has `minHeight` equal to `tokens.*.size.target`: `Button`, `IconButton`, `DragHandle`, `LinkButton`, a `Header` link, each field, a `ChoiceDialog` option, a segment, `ListRow`. Each of `Button`, `IconButton`, `DragHandle`, `LinkButton`, a `Header` link and a segment has `minWidth` equal to it too.
- G1. `Gallery` renders in light and in dark with no thrown error and no `console.error`, and its file passes the screen block of `uiRules`. With the kit's exports wrapped to count renders, every capitalised export but `UIProvider` and `Header` is rendered at least once; a `Button` of each variant is there at rest, disabled and busy, and a field with an error and one disabled; pressing each of its overlay buttons opens that overlay, and the opened 50-option `Select` draws 50 options, the 45th chosen.

**The standard and the repository**
- R1. `go test ./plugins/...`: `bluebird.md` has a `## UI standard` heading; the block's first line names `@simplegoapp/kit` and a design that proposes to build on it; its second names `basetobase/`, `app.Page` and email; the block names `kit/UI_STANDARD.md`, `UI_ADDENDUM.md` and `src/ui/`; every lens stays within the line cap (the existing `TestLensStyle`); and `versionFloor` is `0.6.0`, so the manifest test fails a plugin version that did not rise.
- V1. A root Go test: `kit/go.mod` exists and declares `module github.com/aghchan/simplegoapp/kit`.
- J1. The `kit` job passes on the code PR, and `verify` and `plugin` pass unchanged.

**Evidence a reviewer sees.** The `kit` job's log: the type-check, the lint run, and jest's list of passed tests per preset, with the zones file's second run after it. The document's tables in the PR diff, to read against **Tokens**, **Contrast pairs**, **Component states**, **Overlays** and **Drag looks** here.

**Not proved by this PR, and where it is.** jsdom has no layout, and no test here runs in a browser or on a device. C18 asserts each control's minimum size as a style, not as a measured box. Two later runs prove the rest, and the app client design names both.

- **The browser run** (B1), that design's web end-to-end job, on the `Gallery` and on its own screens, at 320 × 640 (the narrow width **Tokens** works from) and 1280 × 800 (a wide window that holds four 280 px columns), in light and dark:
  - `document.documentElement.scrollWidth` is no greater than the window's width;
  - with a screen scrolled to its end, the `Header` is still at the top of the window;
  - every button and link box is at least 44 × 44;
  - the Tab order, and Hover, Pressed and Focus reached with the pointer and the keyboard;
  - at 320 × 640 the buttons of the `Gallery`'s long-message `ConfirmDialog` are inside the window;
  - how long the 50-option `Select` takes to open, recorded, and that it opens with its chosen 45th option in view;
  - screenshots kept as the job's artifact.
- **The first device run** (D1), on the owner's iPhone in Expo Go, before first deploy:
  - the inline calendar shows all seven weekday columns and a Saturday can be picked (**Overlays** says what changes if not);
  - on the `Gallery`, a `TextArea` at the foot of a form and the button after it are reachable with the keyboard open, and the button acts on the first tap;
  - with VoiceOver on: after a navigation the title is read; after a dialog closes, where focus lands is noted; a toast, a banner and a field's error are spoken; a `Select` and a `DateField` are read with their label and their value, empty and after choosing;
  - on the `Gallery`, the 50-option `Select`, whose 45th option is chosen, opens with that option in view;
  - with VoiceOver on, in Safari on the same phone: a toast, a banner and an error state of the web `Gallery` are spoken, and its `Select` is read with its label and its value, empty and after choosing. This is the one check here of what a web screen reader says.

## Approaches

1. **The kit draws its own components from tokens, with a written standard, lint and a lens block.** Picked: the inventory stays small enough for a test to hold the document equal to the code, every colour pair is computed, and a screen cannot style itself.
2. **A component library** (React Native Paper, Tamagui or gluestack-ui), themed with the tokens. It brings more components, among them menus and pickers. Its look, states, keyboard behaviour and native dependencies are its own: each would have to be checked against Expo Go's set at every SDK, and its inventory is too large to write down row by row. Not evaluated beyond that; rejected within the owner's ruling that the look is one written standard.
3. **Token-checked styles in screens** (utility classes, or `StyleSheet` fed by tokens, with lint on the values). Fewer components to build. Each screen would then decide its own states, focus, names and words, which is the inconsistency the ruling is against.

## Delivery

- §1: one code PR, with a `Design:` line for this file. It ships the root workspace files; `kit/` (`package.json`, `go.mod`, the configs, `CLAUDE.md`, `UI_STANDARD.md`, `expo-go.json`, `eslint.js`, `src/index.ts`, `src/ui/`, `src/standard-check.ts`, `src/gallery/`, the tests and their fixtures); the `kit` job and `make check-kit`; the lens block with R1, the plugin version and `versionFloor`, and the coverage lines of `doc.go` and `plugins/CLAUDE.md`; V1; and the root `CLAUDE.md` lines.
- It needs nothing merged first, and nothing in it depends on the app sessions design.
- After it, in their own designs: the app client design (which needs §1 merged, and carries what **What exists, and what changes** asks of it) and thetraveler's client design (which names the kit commit it pins, so the lens can read the standard, and writes the first `UI_ADDENDUM.md`).

## Decisions

- Every app's screens follow one written UI standard, so that all UI elements are consistent: tokens, the component inventory and each component's states, layout rules, and the rule that a screen uses only the kit's components and tokens, with no one-off styles **(owner, 2026-12-03)**.
- The starter's own look, not the dashboard's; light and dark follow the device; no theme switch **(owner, 2026-12-03)**.
- `basetobase/`, the server-rendered pages and recruiter's brief email stay outside the standard **(owner, 2026-12-03)**.
- One Expo app for the web and iOS; Android is a non-goal **(owner, 2026-12-03)**.
- Shared pieces are built in the framework, so other apps reuse them **(owner)**.
- Nothing may need a recurring manual step from the owner, and nothing may cost money; the GitHub Actions budget is $0 **(owner)**.
- The iPhone runs the app in App Store Expo Go, so the kit uses only modules Expo Go bundles **(designer's call)**. Why: the coordinator decided it on 2026-12-25 under the owner's delegation, because the owner has no paid Apple Developer account and wants the phone app now. Over: a development build, which needs that account or a weekly rebuild from the owner's Mac: for an account with no developer programme membership, the profiles that let an app be installed on a device "will expire 7 days from issuance", and the app must then be rebuilt and reinstalled (https://developer.apple.com/help/account/basics/about-your-developer-account, "Enable a personal team in Xcode", read 2026-12-25). Accepts: the kit's native peers are limited to `expo-go`'s list and must move when Expo Go changes SDK.
- The draft is split into three designs, and this one owns the look **(designer's call)**. Why: the coordinator decided it on 2026-12-25 under the same delegation; the draft reached 3,849 lines with one review round and no quorum. Over: one design, which did not converge. Accepts: this design names what the app client design must do with its parts ("Fit with existing features").
- An app depends on the kit by the framework's commit hash until a release tag exists **(designer's call)**. Why: the coordinator decided it on 2026-12-25 under the same delegation, since a session cannot push tags. Over: a published npm package, which needs an account and a token in CI. Accepts: how an app installs it is proved only in the app client design.
- The kit draws its own components from the tokens, not from a component library **(designer's call)**. Why: see Approaches 1. Over: a component library, which brings a look and native dependencies of its own (Approaches 2). Accepts: the kit owns and tests 26 components.
- The standard lives in the kit as `kit/UI_STANDARD.md` **(designer's call)**. Why: it travels at the same commit as the tokens it describes, and UI1 and UI3 compare the two inside one package. Over: the standard plugin, which syncs per account and so could show an app on an older kit a newer standard. Accepts: before an app installs the kit, the lens reads it from simplegoapp at the commit the app's design names, and says `unspecified` when none is named.
- ESLint enforces the rule, in two blocks: screens may not style, and components may style only from tokens **(designer's call)**. Why: a rule that fails CI holds where review by eye drifts, and an app's own components need to draw, which the draft's single screen rule would forbid. Over: one rule for everything, which leaves an app no place for a day column. Accepts: lint is syntax only (**What lint cannot catch**).
- An app keeps its own components in `src/ui/`, written into `UI_ADDENDUM.md`; anything generic goes into the kit through a framework design **(designer's call)**. Why: thetraveler needs a day column, a stop card and a travel line at once, and a framework design for each app-only piece would put every app's needs into the kit. Over: the draft's rule that every new component goes into the kit, which makes the kit a union of all apps. Accepts: whether a component is generic is a judgment the design lens makes, not a test.
- An app adds no token **(designer's call)**. Why: one token set is what makes two apps look alike, and T2 can only vouch for pairs it knows. Over: per-app token files, which let each app drift. Accepts: an app that needs a new colour waits for a kit change.
- A dialog's panel is `bg` with a 1 px `border` and the overlay shadow, over a `scrim` of 60% (light) and 70% (dark) **(designer's call)**. Why: every text pair on `bg` is already in **Contrast pairs**, and the panel's edge reaches 4.95 and 4.30 against the scrimmed page. Over: a `surface` panel, whose light fill is 1.09 from `bg` (the note under **Contrast pairs**) and adds a pair for every control inside it. Accepts: one new colour token.
- The current header link is `text`, weight `strong`, not underlined, with `aria-current` **(designer's call)**. Why: it differs from the other links by weight and underline as well as colour. Over: a coloured bar under the link, which is colour and position only and needs a new pair. Accepts: the current link looks like plain strong text and is still a link.
- Only overlays and dragging animate, with durations from tokens that are zero under reduced motion **(designer's call)**. Why: these are the two places where motion says where something came from or went. Over: transitions on hover and press, which add a duration to every state row and nothing a person needs. Accepts: state changes are abrupt.
- One breakpoint at 640 px; columns stack below it; only a `Columns` region in a wide window scrolls sideways **(designer's call)**. Why: the working is in **Tokens**, and the web app at phone width is the phone's fallback, so nothing may depend on sideways scrolling there. Over: a snapping horizontal board on the phone, which hides columns off-screen. That a sideways swipe on it would also compete with a phone browser's own swipe to go back is the designer's expectation, not verified; swiping such a board from its left edge in Safari on the phone would verify it. Accepts: a long board is a long page on a phone unless its design shows one column at a time.
- `Select` opens a list the kit draws in a dialog, on both platforms **(designer's call)**. Why: in Chrome a closed `<select>` changes value and fires `change` on each arrow key (`chrome`: ArrowDown, ArrowDown, ArrowUp gave the second, third and second values, with a `change` event each time), so a select wired to "move this stop" would move it at every key press; in the kit's list an arrow key only moves focus, and what chooses is in the `ChoiceDialog` row of **Components**; the same list opens from a `DragHandle`. Chromium's code does this on every system but macOS, where the arrow keys open the list (https://raw.githubusercontent.com/chromium/chromium/main/third_party/blink/renderer/core/html/forms/select_type.cc:386-390 and :406-426, read 2026-12-25). Firefox and Safari are not verified; the `chrome` run made in each would verify them. Over: the browser's `<select>`, which is less code and has that fault in Chrome at least. Accepts: in a wide window the list opens centred, not under the field, and has no type-ahead.
- Dates and times use the platform's picker, on both platforms from the first release: the browser's input on the web, the system picker in a kit dialog on iOS **(designer's call)**. Why: the coordinator set the inventory on 2026-12-25 under the owner's delegation, asking for date and time fields that work in Expo Go and on the web; a kit component works on both platforms (goal 7), and a `DateField` drawn only on the web would be the one export that fails in Expo Go, found on the phone; a calendar and a clock with locale, keyboard and screen-reader support are more than the kit should draw, and both pickers exist without a module outside Expo Go's set (`expo-go` :18). Over: the web input alone until an iOS screen first edits a date, which saves the native peer and the iOS path for now and leaves that broken export; and a typed text field, which needs no picker and is poor on a phone. Accepts: the open picker has the platform's look, the two platforms differ, and the kit carries a native peer and an iOS path that no screen named today uses, since thetraveler's phone is view-only (owner).
- Icons are a closed set of 16, each drawn by something the kit ships, with shapes copied from Lucide and drawn by the kit **(designer's call)**. Why: the kit then has no run-time dependency for icons, and the web needs no SVG library at all. Over: depending on `lucide-react-native`, whose per-icon files are `.mjs` that jest-expo 58's transform (`\.[jt]sx?$`) does not compile (probe: both presets failed to load `lucide-react-native/icons/plus`); and `@expo/vector-icons`, which Expo's own guide says "will be deprecated and is not recommended" (https://raw.githubusercontent.com/expo/expo/sdk-58/docs/pages/guides/icons.mdx:12, read 2026-12-25). Accepts: a new kit icon is copied by hand, with the licence file kept.
- The web draws icons as plain `<svg>` elements and iOS with `react-native-svg` **(designer's call)**. Why: `react-native-svg` 15.16.0's web code imports `@react-native/assets-registry/registry`, a package React Native 0.88.2 no longer installs (probe: the web preset failed on that import). Over: adding that package as a dependency to satisfy an import the kit does not need. Accepts: two short icon files, one per platform.
- `SegmentedControl` is a radio group of 2 to 4 **(designer's call)**. Why: it chooses a value, whether that value is a view or a filter, and four is the most whose segments keep the width `SegmentedControl`'s Bounds works out for the narrowest window. Over: tabs, which also need a panel tied to each tab. Accepts: a screen with five views uses a `Select`.
- A `done` toast with no action leaves after `time.toast`; one with an action, and every failure, stays until it is dismissed or replaced; one toast shows at a time, and a toast that only confirms never replaces one that stays **(designer's call)**. Why: a message that disappears must not be the only place its news is, an "Undo" that vanishes cannot be reached by keyboard in time, and a confirmation must not wipe out a failure nobody has read. Over: every toast timing out, which is the common pattern and fails the first two; and a queue of toasts, which shows a result late, after the screen has moved on. Accepts: an unread failure stays on screen until a newer failure or an undoable result replaces it, and a replaced toast's action is gone.
- `Card` is not pressable **(designer's call)**. Why: a pressable card would be a `button` on the web, as a `ListRow` with `onPress` is, and the button role's children are presentational: a browser should not expose them through the accessibility API (`aria` :1283-1288 for the rule, :2168-2169 for the button role). A button inside the card would then not reach a screen reader. iOS is not verified; a button nested in a pressable view, tried with VoiceOver, would verify it. Over: a pressable variant with a rule against controls inside, which nothing would enforce. Accepts: opening a card's subject takes a link or a button in it.
- A disabled button is not focusable and shows its reason under it; a busy one keeps focus **(designer's call)**. Why: under the button the reason has the full width at 320 px, and a button that turned unfocusable when pressed would drop the keyboard's place. Over: the draft's reason beside the button, which has no room at 320 px. Accepts: disabled and busy share one look and differ in focus.
- `Screen` draws the title itself **(designer's call)**. Why: one title per screen, equal to the document title and focused after navigation, then holds by construction. Over: the draft's separate `Heading` child, which a screen can omit or repeat. Accepts: nothing can sit on the title's row.
- A component throws on a programming error, in production too **(designer's call)**. Why: a control with no name or a field holding a malformed date is wrong on screen, and a silent fallback would let the person save over good data. Over: a fallback with a warning, which hides the fault. Accepts: bad data reaching `DateField` ends in the app's error boundary.
- The overlay keeps its 1 px `border` in both schemes, and the light scheme adds the shadow **(designer's call)**. Why: a toast is `surface` on `bg`, 1.09 apart in light (the note under **Contrast pairs**), so the border is what bounds it. Over: the draft's shadow in light and outline in dark only, which leaves a light toast with a shadow as its only edge. Accepts: light overlays carry both a line and a shadow.
- The workspace is at the repository root, and `kit/` has its own `go.mod` **(designer's call)**. Why: the app client design adds `client/` to the same workspace, and the nested module keeps kit files out of the Go module that apps download, as `basetobase/` already does. Over: a workspace inside `kit/`, which `client/` could not join. Accepts: three small Node files at the root.
- Versions are SDK 58's pins for what the SDK pins and the registry's newest compatible release for the tools, fixed by the lockfile **(designer's call)**. Why: App Store Expo Go runs exactly one SDK (Expo Go "only supports the latest SDK version and previous versions are no longer supported", https://raw.githubusercontent.com/expo/expo/sdk-58/docs/pages/workflow/upgrading-expo-sdk-walkthrough.mdx:13, read 2026-12-25), and the Gold Coast lens refuses a floating version (plugins/standard/skills/system-design/lenses/gold-coast.md:7). Over: Expo's `~` ranges with no lockfile, which let an untested patch in. Accepts: every upgrade is a PR.
- CI installs pnpm with `npm install --global` **(designer's call)**. Why: it needs no third-party action, and pnpm then runs the version `packageManager` names. Over: Corepack, which Node stops shipping from v25 (https://raw.githubusercontent.com/nodejs/node/v24.x/doc/api/corepack.md, "Corepack will no longer be distributed starting with Node.js v25", read 2026-12-25). Accepts: the pnpm version is written in the workflow and in `package.json`.
- The `Gallery` ships in the kit **(designer's call)**. Why: consistency is judged by eye in the end, and one screen holding every component, in each state a prop sets, gives the lens, the owner and the browser run a single thing to look at; it is also the fixture that proves a screen can be built under the screen rule. Over: screenshots of each app's screens only, which show a component in whichever states that app happens to reach. Accepts: one more file to keep in step, which G1 does.
- This PR runs no browser and no device **(designer's call)**. Why: both need a built app, and the first one is the app client design's starter. Over: a small Expo app inside `kit/` only to host the `Gallery`, which would duplicate the starter's export and Playwright setup. Accepts: layout at 320 px and the look itself stay unproved until that design's job runs.
- `checkInventory` is exported for apps **(designer's call)**. Why: it is the function UI3 already needs, and an app's addendum then fails a test when a component has no row. Over: leaving addenda to the lens alone, which reads designs, not code. Accepts: one more exported entry point.

- The `Gallery` shows the states a prop sets, and leaves Hover, Pressed and Focus to C16 and the browser run **(designer's call)**. Why: no exported prop forces those three and the screen rule bans the `style` an imitation would need, so the first wording, "every state", could not be built; G1 now counts what the `Gallery` renders, where it used to pass an empty one. Over: a kit-internal prop that forces a state, which puts a test hook into every interactive component and lets the `Gallery` show what no app can build. Accepts: screenshots show those three states only where the browser run hovers, presses and tabs.
- An action that destroys data always asks first with a `ConfirmDialog`, and a toast's "Undo" is an extra **(designer's call)**. Why: one toast shows at a time, so the next result replaces an "Undo"; were "Undo" the only protection, deleting two things in a row would destroy the first with neither a question nor a way back. Over: holding the delete back until its toast leaves, which makes every delete a deferred request that has to survive navigation, a reload and a sleeping server. Accepts: one more press before each delete.
- Text that appears without focus moving is announced through one announcer: two regions that are in the document before any text on the web, and `announceForAccessibility` on iOS **(designer's call)**. Why: iOS has no live-region prop (`rn` Libraries/Components/View/ViewAccessibility.js:232-239), so the first draft's roles were silent in VoiceOver; and on the web a region added already holding its text is often not read (**Announcements**, Sources). Over: `role="status"` and `role="alert"` on each toast, banner and state as it mounts, which is what the first draft had. Accepts: what a screen reader then says is proved only on the device, and an app component cannot announce except through a kit component.
- An internal `href` is checked as a string: no backslash, no space or control character, no `//` in its path **(designer's call)**. Why: "starts with exactly one `/`" let `/\evil.example` through to another site, and of 2,613,660 probed strings none that passes the new rule leaves the origin (**App paths**, Sources). Over: resolving the `href` and comparing origins, which needs the router's own group stripping, an internal function, and a base address that iOS does not have. Accepts: a path that holds a space or a backslash must be percent-encoded by its caller.
- C16 reads each state's look from the document's table, whose cells keep a fixed phrase form; the Overlays and Drag looks tables stay prose **(designer's call)**. Why: builders and the design lens read the document as the established look, and a test with its own copy of the table would let the two drift with CI green. Over: a typed table of looks in the code from which the components draw and the document is generated, which adds a generator and makes the document a build output. Accepts: state cells must keep the phrase form, and two tables and the rule lists are still held by review.
- Lint lists what it cannot see; the screen block has no allow-list of import sources **(designer's call)**. Why: a screen imports the app's own modules, the kit and data hooks, so a list of permitted packages would differ by app and be edited with each new dependency. Over: an allow-list, which would make `uiRules` a function of each app's package list. Accepts: a styled component from another package passes lint, and the lens block and code review catch it (**What lint cannot catch**).
- The number error skips `src/ui/icons.ts` **(designer's call)**. Why: a Lucide node such as `["rect", { width: "18", height: "18" }]` is a style-shaped object to a syntax rule, so without the exemption the kit's own lint fails on its icons (probe2). Over: narrowing the error to objects passed to `StyleSheet.create` or `style=`, which lets a style object held in a variable pass in every file. Accepts: a style written in that one file passes lint.
- The lens block applies to Expo client screens, and reads the standard at the kit commit a design names when the kit is not installed yet **(designer's call)**. Why: an app's first client design is written before its repository depends on the kit, so the first wording switched the block off exactly there, and its "Apply in simplegoapp" switched it on for the dashboard and the server pages the owner kept outside. Over: a copy of the standard inside the plugin, which syncs per account and could show an app a newer standard than its kit. Accepts: a first client design must name the kit commit, and the lens must be able to fetch one file from GitHub.
- UI5 holds the kit's peers to `kit/expo-go.json`, a committed copy of Expo Go's dependency names, and the kit's imports to its peers **(designer's call)**. Why: a peer list that equals the document proves nothing about Expo Go, and a module Expo Go lacks would first fail on the owner's phone. Over: fetching Expo Go's list in CI, which makes every run depend on GitHub's raw host. Accepts: the copy is made again at each SDK upgrade, and a stale copy is only as good as the day it was made.
- The kit's `peerDependencies` are patch ranges (`~`) of SDK 58's pins, and its `devDependencies` are the pins themselves **(designer's call)**. Why: the Expo template asks for `expo` `~58.1.5` (`template` `package.json`:13), so an app takes SDK patches as they come; with exact peers each patch would leave it with an unmet peer until a framework PR moved the kit. The kit's own tests still run on the exact pins, through the lockfile and UI6. Over: exact peers, which make every Expo or React Native patch a kit change. Accepts: an app can run the kit on a patch that the kit's tests have not run on.
- A disabled or busy control that has a border draws it in `disabledText` **(designer's call)**. Why: kept from Rest, a busy secondary button's `border` on `disabledBg` falls under the floor of 3 in dark (**Component states**), and a busy button stays focusable, so it is not plainly the inactive control WCAG exempts; `disabledText` on `disabledBg` is already a listed pair (**Contrast pairs**). Over: exempting Busy from C16's pair check as Disabled is, which changes no look and leaves a focusable control with a border under the floor. Accepts: a disabled or busy control's border stands out more than a live one's, 4.63 and 6.15 against the 3.48 and 3.57 of `border` on `surface`.
- A caller dismisses its own `failed` toast when the action starts again by a route other than the toast's action **(designer's call)**. Why: the kit cannot tell which action a toast came from, and a success dropped behind a stale "Error:" tells the person the opposite of what happened. Over: letting a `done` toast replace a `failed` one from the same action, which needs a key on every `show` call to say which action is the same. Accepts: a caller that forgets leaves the stale failure up until it is dismissed, and `dismiss()` removes whatever toast is showing, an unrelated one included.
- An announced text is withdrawn when the toast, banner or state that announced it leaves, and the app dismisses the toast on sign-out **(designer's call)**. Why: the two regions are mounted at the app's root, so a text left in one would stay in the document through navigation and sign-out, where the next person at a shared computer could read it. Over: emptying a region a fixed time after it is set, which needs a timer and a delay that nobody has measured against how long a screen reader takes to reach a queued message. Accepts: `announce` returns a function that its four callers must call, the sign-out duty is the app client design's, and whether a text withdrawn soon after it was set is still read is part of what the device run's Safari check hears (D1).
- C9's time-zone cases run in a jest that was started in each zone: the `test` script runs the suite with `TZ=America/Denver` and the zones file again with `TZ=Pacific/Auckland` **(designer's call)**. Why: a test cannot change its own zone (probe3, **The package**, Sources), so on a runner in UTC a picker that read a date through UTC would pass; the two zones sit on either side of UTC, so each catches one of the two ways to go through it. Over: passing the zone into `DateField` as a parameter the test controls, which adds a prop or a date library that the product does not need. Accepts: the `test` script is POSIX shell, and a `jest` started with no zone fails the zones file by design.

The lines below that begin "delegated 2026-12-25:" are designer's calls that the coordinator of this work made that day, answering review rounds 1 and 2 under the owner's delegation ("you have authority to make decisions"). The owner may overrule any of them. The review record ends the challenges they answer with `owner:`, because that delegation is what closed them.

- delegated 2026-12-25: the `Tokens` type is the one written in **Package surface**: spacing keyed by its value, type entries in React Native's style names, weights as numbers, an easing as four numbers, and no `font` member; `kit/UI_STANDARD.md` writes the tokens as a per-scheme table and a same-in-both table **(designer's call)**. Why: app components read this object, so its member names are public API, and UI1 needs one written form to compare with; a value-keyed step is the number `Stack` and `Row` already take as `gap`, and a style-named type entry spreads into a style. Over: named steps and sizes (`space.md`, `type.body.size`), which read well and need a second mapping to the `Space` numbers and to style names wherever a component uses them. Accepts: renaming a member later is a breaking change for every app.
- delegated 2026-12-25: the `Header` takes the top safe-area inset, and `Screen` takes it only when no `Header` is mounted, which it learns from `UIProvider`; the `Header`'s fill, padding and place are in its element **(designer's call)**. Why: as first written the app name would draw under the iPhone status bar and `Screen` would add the inset a second time, and no app could repair it, because the screen rule bans `style`. Over: drawing the `Header` inside `Screen`, where every screen would pass the links and the `Header` would scroll away with the page. Accepts: in a wide window the `Header`'s content is not aligned with a centred 720 px text column.
- delegated 2026-12-25: an empty iOS `DateField` or `TimeField` reads "Choose…"; its picker opens on today or on 12:00, clamped into `min`..`max`; "Done" always sends what the picker shows; `min` after `max` throws; and a time is built on 1970-01-01 in UTC (**`DateField`, `TimeField`**) **(designer's call)**. Why: the starting value is what gets saved when someone presses "Done" without touching the picker, so it cannot be a builder's guess; today clamped into range opens a trip's picker on the trip; 12:00 is the same in every run, and the current time is not. Over: a "Done" that stays disabled until the person moves the picker, which saves nothing by accident and makes the value the picker opens on the one value they cannot choose without moving away and back. Accepts: a time picker opens at noon even late in the evening.
- delegated 2026-12-25: `ConfirmDialog` takes `Button`'s busy union; while busy its "Cancel" draws the Disabled look with no reason line and stays in the Tab order; a `Button` cannot be given `disabled` and `busy` together, and disabled wins at run time **(designer's call)**. Why: the union removes a busy button with no words, and a live-looking "Cancel" that does nothing would mislead. Over: an optional `busyLabel` that falls back to `confirmLabel`, with "Cancel" hidden while busy, which leaves a busy button that reads like a live one and moves the confirming button when its neighbour goes. Accepts: the dialog draws a look that `Button`'s public props cannot ask for.
- delegated 2026-12-25: the kit puts no timer on a busy `ConfirmDialog` and its "Cancel" stays inert; the caller sets `busy` only for a request that has a timeout **(designer's call)**. Why: only the request knows whether it is still running, and the timeout this design asks of the app client design's API client already ends it (**What exists, and what changes**); a kit timer would be a second, guessed bound. Over: a "Cancel" that works while busy, which could report as cancelled a delete that then completes, and that is worse than waiting. Accepts: a caller that breaks the duty holds the person until they reload.
- delegated 2026-12-25: when a dialog closes on the web, focus goes to its opener, else to the element with the opener's `id`, else to the screen's title; `DragHandle` and `IconButton` take an optional `id` (**Overlays**) **(designer's call)**. Why: react-native-web restores focus only while the opener is still in the document (**Overlays**, Sources), so with no rule a keyboard user would restart from the top of the page after every delete or move. Over: the screen's title as the only fallback, which needs no `id` prop and sends a keyboard user who has just moved an item to the top of the screen, away from that item. Accepts: one optional prop on two components; on iOS the landing place is the system's and is not verified.
- delegated 2026-12-25: in every dialog the title and the buttons stay put and the body between them scrolls (**Overlays**) **(designer's call)**. Why: the buttons are how a person leaves a dialog, so they stay in view however long the body grows at a large font size. Over: the whole panel scrolling as one, which is one scroll region fewer and puts the buttons below the fold under a long message. Accepts: a scrolling region inside a dialog.
- delegated 2026-12-25: the iOS picker's row has no side padding; whether the calendar fits is a named check of the first device run; a clipped calendar changes the date picker to `display: 'spinner'` **(designer's call)**. Why: the fit cannot be measured without a device, full width is the most room the dialog can give, and device-only checks run before first deploy. Over: `display: 'spinner'` for a date from the start, which gives up the month grid before anyone has seen whether it fits. Accepts: the fit is unproved until that run.
- delegated 2026-12-25: `ErrorState`'s action and `ChoiceDialog`'s "Cancel" are `secondary` `Button`s; the iOS date and time dialog draws "Cancel" and "Clear" as `secondary` and "Done" as `primary`; `LinkButton` is for navigation and for banner and toast actions; and the gaps of `Screen`, the dialogs, the fields, the state components and the toast are fixed steps of the spacing scale, each in its element **(designer's call)**. Why: an error state fills a data screen and its recovery is the main action there, as the empty state's is; variants and gaps left to the builder would give each dialog and screen its own rhythm, which is the inconsistency the owner's ruling is against. Over: `ErrorState`'s action as a `LinkButton`, as a banner's and a toast's is, which makes the one recovery on a full screen its least prominent control. Accepts: a later change to one of these numbers is a kit change.
- delegated 2026-12-25: `Screen` sets the web document title each time it gains navigation focus, and on a title change only while it is focused **(designer's call)**. Why: a stack navigator keeps earlier screens mounted, so several `Screen`s hold a title at once and only the focused one is the screen the tab shows. Over: setting it whenever `title` changes, which leaves the tab on the later screen's title after going back and lets a background screen overwrite the current one when its data loads. Accepts: no cost beyond the focus effect `Screen` already runs to focus its title.
- delegated 2026-12-25: `checkInventory` reads a cell's names as its backticked words that start with a capital letter, each matched whole (**`checkInventory`**) **(designer's call)**. Why: apps write their addenda to this rule and their tests fail by it, so it is written here and not left to the code. Over: matching a name anywhere in a cell's text, which needs no backticks and lets `IconButton` satisfy `Button`. Accepts: a name written without backticks is not seen.
- delegated 2026-12-25: the workspace uses pnpm **(designer's call)**. Why: the coordinator fixed it in this design's brief. pnpm 12 runs no dependency's install script unless the workspace allows it ("Security"); it keeps packages under `node_modules/.pnpm`, a dot directory the Go tool skips (probe, **What exists, and what changes**); and a package can import only what it declares, so a missing kit peer shows in the kit, not first in an app. Over: npm workspaces, npm being what `basetobase/` installs with, as one package (basetobase/package-lock.json:3; basetobase/package.json declares no `workspaces`). npm installs into `node_modules` at the workspace root, at its top level by default, so no dot directory stands between the packages and the Go tool, and it runs the scripts in packages' `package.json` files unless `ignore-scripts` is set, whose default is `false` (https://raw.githubusercontent.com/npm/cli/latest/docs/lib/content/using-npm/workspaces.md:40-46; https://raw.githubusercontent.com/npm/cli/latest/workspaces/config/lib/definitions/definitions.js:1276-1282 for `install-strategy`, default `hoisted`, and :1057-1061 for `ignore-scripts`; both read 2026-12-25). Whether `go list ./...` would then list Go files shipped inside npm packages was not tested. Accepts: two package managers in one repository, and a CI step that installs pnpm.
- delegated 2026-12-25: the kit ships TypeScript source, not a build **(designer's call)**. Why: the coordinator fixed it in the same brief. An app pins the kit by commit, and a git dependency has no publish step where a build could run; the app's Metro and jest-expo already compile TypeScript and choose the `.web` and `.native` files. Over: a compiled `dist/` with declarations, which needs either committed build output or an install-time script, which pnpm blocks. Accepts: every app must include the kit in its Metro and jest transforms, with the two `tsconfig` settings the probe found; both are the app client design's to carry.
- delegated 2026-12-25: a `Select` or a `ChoiceDialog` holds at most 50 options and a `Columns` at most 31 children; the kit does not throw past them, and an app's design states the largest count each can reach ("Scaling") **(designer's call)**. Why: "tens" is not a limit a design can be held to, and the two numbers have their working in "Scaling". Over: a kit that throws past a ceiling, which makes the limit a test and turns a long trip into a crashed screen. Accepts: the ceilings rest on judgement until the browser run measures the 50-option `Select`, and the lens holds them, not a test.
- delegated 2026-12-25: `UIProvider` makes the one reduced-motion query and holds the one listener, and the context value that `Screen` and `useToast` read keeps its identity when a toast shows or leaves **(designer's call)**. Why: a drag layer calls `useMotion()` once per item, and a caller mounted in the middle of a drag must not start at zero duration; showing a toast should cost the toast's own render and no screen's. Over: a query and a listener in each `useMotion()` caller, and the current toast in the context value, which needs no provider for motion, makes a native query for every item of a drag layer, and re-renders every screen on each toast. Accepts: `useMotion()` needs the provider, which every kit screen already has.
- delegated 2026-12-25: `pnpm-workspace.yaml` turns automatic peer installation off and strict peers on, the dependency table names the seven packages the tests need at the SDK's pins, and UI6 holds every SDK-pinned dev dependency to its pin ("Infrastructure and dependencies") **(designer's call)**. Why: thetraveler's drag layer will use these libraries in Expo Go, and this design's own decision on versions holds the kit to the SDK's pins. Over: automatic peers left on, which needs no extra rows and resolved four libraries past the SDK's pins (**No automatic peers**). Accepts: seven more rows to move at each SDK upgrade, and a new unlisted peer fails the install until a row is added.
- delegated 2026-12-25: the document title never carries data from the API: `Screen` takes `documentTitle`, a screen whose `title` shows data passes a fixed one, and lint fails a computed `title` without it ("Security") **(designer's call)**. Why: the owner ruled that the web app keeps API data in the tab's memory only, and a browser keeps a document title in its history after sign-out ("Security"); a security property is not traded for a nicer tab label. Over: the screen's `title` as the document title on every screen, which is one prop and one lint error fewer and leaves a trip's or a person's name in browser history. Accepts: one prop and one lint error, and the tab reads "Trip — thetraveler" where the page heading shows the trip's name.
- delegated 2026-12-25: the kit owns the iOS keyboard with React Native's core only: `Screen`'s scroll props and avoiding view, `Keyboard.dismiss()` when a dialog opens, a toast that sits above the keyboard, and a lint error for a list without `keyboardShouldPersistTaps="handled"` **(designer's call)**. Why: only the kit can keep a covered field or button reachable while the screen rule forbids `ScrollView`, `KeyboardAvoidingView` and `style` in screens; core APIs add no native peer to track against Expo Go. Over: letting screens import `ScrollView` and `KeyboardAvoidingView`, which opens the screen rule to two more drawing primitives and leaves each screen to get the keyboard right by itself. Accepts: jest asserts the props and the toast's offset only, and the behaviour is proved on the device.
- delegated 2026-12-25: the toast comes first in the web's Tab order, a scrolling `Screen` reserves room for it, and it survives navigation (**Toast**) **(designer's call)**. Why: a toast often carries the one action that matters next ("Undo", "Try again"), so its distance from the keyboard's place must not grow with the rows on the screen; a toast that stays must not hide "Load more" at 320 px; and a delete normally leaves its screen, so an "Undo" that died on navigation would be useless. Over: the toast last in the document, where it is drawn, which matches what the eye sees and, after a delete has put focus on the screen's title, puts "Undo" behind every row. Accepts: the toast's place in the Tab order differs from where it is drawn.
- delegated 2026-12-25: after a navigation on iOS `Screen` sends VoiceOver's focus to the title, and a back action is `Screen`'s `back`, a link to the parent screen above the title (**`Screen`**) **(designer's call)**. Why: `tabIndex` is the web's, so without the accessibility event a VoiceOver user is not told the screen changed; an iPhone has no browser back button, and the title's row is closed to other content. Over: a back action that steps back in history, which needs no `href` and has nowhere to go on a screen opened from a link or a fresh load. Accepts: one more `Screen` prop, and the Web only screen's "Back" becomes a link.
- delegated 2026-12-25: a `failed` toast draws the `error` icon in `danger`, named "Error", before its message, and a `done` toast draws none **(designer's call)**. Why: the words are the caller's and a `done` toast with an action also stays, so neither marks a failure; the `error` icon already means failure in `ErrorState`, and it adds no token and no pair. Over: a `danger` border on a failed toast, which is colour alone, against **Accessibility**'s rule on meaning. Accepts: a failed toast's message loses the width of the icon and its gap.
- delegated 2026-12-25: when states overlap, Disabled and Busy win, then a look of the Other column, then Hover and Pressed, and the ring is always added (**Component states**) **(designer's call)**. Why: the table gives one look per column and C16 tested one state at a time, so overlaps were the builder's guess; one rule covers app components too. Over: a row in **Component states** for each combination, which spells every overlap out and multiplies the table, in the kit and in every addendum. Accepts: a field in error keeps its `danger` border under focus, so the `focus` border colour is not seen on it.
- delegated 2026-12-25: the sign-in failure banner's word is "Couldn't sign in.", the kit's fourth banner word (**Words**) **(designer's call)**. Why: `Banner` requires a word and none of the first three names a failed sign-in. Over: leaving the word to each app's addendum, which gives the one shared sign-in screen a different word in each app. Accepts: the message after it is the app client design's text.
- delegated 2026-12-25: a file under `src/ui/`, in the kit or in an app, may be built on React Native's primitives (`View`, `Pressable`, `Text`, `Modal`, `ScrollView`, `Animated` and the like) and on a gesture or animation primitive that draws nothing of its own, within `uiRules`' component block; the list in **App components** limits where a component's values and looks come from, not the elements it is built from, and the lens block's built-from line does not apply to a component under `src/ui/` **(designer's call)**. Why: the owner's ruling is that screens carry no one-off styles, and components are where drawing happens: the lint decision above lets components style from tokens, and the component block bans only `Image` and `ImageBackground` from `react-native`. Read literally, the list contradicted that: `useDragStyles()` returns `ViewStyle` objects and no component in **Package surface** takes a `style`, so an app's drag layer had nothing to apply them to, and thetraveler's planner needs one. The lens counts a dialog or a form as a screen (plugins/standard/skills/system-design/lenses/bluebird.md:5), so a later kit dialog on `Modal` would have drawn a `flaw`. Over: the literal reading, under which `useDragStyles()` has nothing to be applied to and the kit's own 26 components cannot be drawn; and a `style` prop on kit components, which reopens one-off styles in screens. Accepts: an app component can rebuild on a primitive what a kit component already does (its own dialog on `Modal`); lint cannot see that, and the block's line on a kit component's job is what catches it.
- delegated 2026-12-25: a field drawn as a button exposes exactly the text it draws as its value (the chosen option's label, the formatted date or time, or "Choose…" when empty), in each platform's own slot: on the web `Select`'s `aria-labelledby` lists its label and then its value, and on iOS `Select`, `DateField` and `TimeField` carry the label as `accessibilityLabel` and the text as `accessibilityValue`. On the web the control of each of the five fields names its error line with `aria-describedby`, and `Select`'s button carries no `aria-invalid`. No prop changes **(designer's call)**. Why: as first written the field's label replaced the button's content as its name, so a screen reader was given "Day" and never the chosen day. On the web `aria-labelledby` builds the name from the text on screen, so it cannot drift from what is drawn. On iOS that attribute is not available, and `accessibilityValue`'s `text` is the system's slot for a value, read after a label that stays the same for tests. The button role does not support `aria-invalid`, so the error reaches `Select` as its description, and `aria-describedby` on all five keeps "`error` as `TextField`" one rule; the kit already uses it for `Button`'s reason. The `Select` row cites the source of each of these. Over: one string holding label and value as the name on both platforms, which is one mechanism and makes the name change with every choice. Accepts: two mechanisms, one per platform; the web name has no pause between label and value; what VoiceOver actually says is proved only on the device run (D1).

## Left to the builder

- Props beyond **Package surface** (`testID`, `autoFocus`, keyboard type), where they change no state, name or word the standard fixes.
- The files inside `kit/src/ui/`, and how the platform files are split.
- Padding inside a control, from the spacing scale, where **Components** fixes no number.
- How an overlay's opacity and shift are animated (React Native's `Animated` or another core API), given the durations and curves of **Tokens**.
- The exact ESLint selectors, given UI2's fixtures.
- How C16 puts a component into its hover and pressed states under each preset, how it parses the document's cells, and how G1 counts what the `Gallery` renders.
- How the two announcer regions are kept out of sight and in the accessibility tree.
- How a test file that names one preset is kept out of the other project.
- The arrangement of the `Gallery`, and the wording of `kit/CLAUDE.md` and of the prose in `kit/UI_STANDARD.md` around this design's tables.

## Design review

Panel: BLD, GOAL, QLT, SCL, INF, SEC, FUN, UX, DSN. Why: a full design that sets the building blocks of every screen and the look of the three shared screens, so every lens sits, Magic Carpet and Bluebird included.

Round 1:
Pre-check: 8 found, 8 fixed
- BLD-1 The public Tokens type has no field names or value shapes: owner: the `Tokens` type is the one written in Package surface, and the document writes the tokens as two tables
- BLD-2 Gallery cannot show every component state using only the kit's exports: revised Fit with existing features
- BLD-3 Header and Screen: who takes the top safe-area inset is not said: owner: the `Header` takes the top safe-area inset, and `Screen` takes it only when no `Header` is mounted
- BLD-4 iOS date and time dialog has no starting value for an empty field: owner: an empty iOS field reads "Choose…", its picker opens on today or 12:00 clamped into range, "Done" sends what it shows, and a time is built in UTC
- BLD-5 Busy states: the Cancel look, an optional busyLabel, and disabled plus busy: owner: five dialog rulings: `ConfirmDialog` takes `Button`'s busy union with a disabled-looking "Cancel"; the caller bounds `busy` with a request timeout; on closing, focus goes to the opener, the element with its `id` or the screen's title; a dialog's body scrolls while its buttons stay; the iOS picker's fit is a named device check
- BLD-6 The control that draws ErrorState's action is not named: owner: `ErrorState`'s action is a `secondary` `Button`, the dialog buttons have named variants, and the gaps are fixed steps of the spacing scale
- BLD-7 Web document title after returning to a screen that stayed mounted: owner: `Screen` sets the document title each time it gains navigation focus, and on a title change only while focused
- BLD-8 checkInventory does not say how a table cell names a component: owner: a cell names a component by a backticked word that starts with a capital letter, matched whole
- BLD-9 Choosing pnpm and shipping unbuilt source are not listed as decisions: owner: Decisions records why the workspace uses pnpm and why the kit ships source
- GOAL-1 The lens block does not apply to an app's first screen design, so goal 8 misses it: revised Fit with existing features
- GOAL-2 The lens block holds the server-rendered pages and the dashboard to a standard the non-goals exclude them from: revised Fit with existing features
- GOAL-3 Named colours and spread styles pass lint, so goals 1, 4 and 5 are not met by UI2: revised Fit with existing features
- GOAL-4 The document and the code can disagree on states, overlays and drag looks with every test green: revised How we'll know it works
- GOAL-5 The iOS date and time pickers serve no named screen: the phone app is view-only: defended: the coordinator's brief fixed date and time fields on both platforms under the owner's delegation, and a kit export must work on both; Decisions now says no named iOS screen edits a date today
- GOAL-6 UI5 does not test the Expo Go claim that goal 7 and an anti-goal rest on: revised How we'll know it works
- GOAL-7 Seven of the 20 icons have no stated use: revised Fit with existing features
- GOAL-8 Goal 7's "every C test runs under both presets" contradicts the C tests: revised Goals, non-goals, anti-goals
- QLT-1 Lens block applies the kit standard to screens the owner excluded (basetobase, server pages): revised Fit with existing features
- SCL-1 No stated ceiling for the options and columns that are all drawn: owner: at most 50 options and 31 columns, stated in Scaling and in the standard; the kit does not throw past them, and an app's design states its largest counts
- SCL-2 Per-caller cost of useMotion and re-renders caused by a toast are not stated: owner: `UIProvider` holds the one reduced-motion query and listener, and showing a toast re-renders no `Screen`
- INF-1 Unlisted peers are auto-installed, three of them off Expo SDK 58's pins: owner: automatic peers are off, seven dev rows sit at the SDK's pins, and UI6 holds every SDK-pinned dev dependency to its pin
- INF-2 Exact peer versions make every Expo or React Native patch a kit change: revised Infrastructure and dependencies
- SEC-1 The internal href check lets a link leave the app: `/\evil.example` passes: revised Fit with existing features
- SEC-2 "LinkButton is the only component that navigates" is not true of the design: revised Security
- SEC-3 `createIcon` checks tags but not attributes, so "no way to carry script or a link" is unproved: revised Fit with existing features
- SEC-4 The lint behind "sends none" and "stores none" misses other routes, and the design does not list them: revised Fit with existing features
- SEC-5 A screen title with personal data reaches the document title and browser history; Security does not say so: owner: the document title never carries data from the API; `Screen` takes `documentTitle`, and lint fails a computed `title` without it
- FUN-1 No listed test asserts the 44 px touch target
- FUN-2 G1 passes an empty Gallery, and hover, pressed and focus cannot be shown from the exports: revised Fit with existing features
- FUN-3 Focus return, the dialog focus trap and toast focus have no test: revised How we'll know it works
- FUN-4 No test proves an overlay uses useMotion() or appears at once under reduced motion: revised How we'll know it works
- FUN-5 Most of UI_STANDARD.md is never compared with the code: revised How we'll know it works
- FUN-6 UI2 leaves most lint bans untested, and named colours and window.fetch pass: revised How we'll know it works
- FUN-7 The component number ban hits the copied Lucide nodes, so lint and J1 cannot both hold: revised Fit with existing features
- FUN-8 `/\evil.example` passes the internal href rule and resolves to another site; C6 omits it: revised Fit with existing features
- FUN-9 UI5 cannot detect a native module that Expo Go does not bundle: revised How we'll know it works
- FUN-10 A hung confirm and a vanished dialog opener are not stated: owner: five dialog rulings: `ConfirmDialog` takes `Button`'s busy union with a disabled-looking "Cancel"; the caller bounds `busy` with a request timeout; on closing, focus goes to the opener, the element with its `id` or the screen's title; a dialog's body scrolls while its buttons stay; the iOS picker's fit is a named device check
- FUN-11 R1 does not show designs get reviewed, and nothing tests the plugin version bump: revised How we'll know it works
- FUN-12 C9's Denver-only case passes a picker that reads the date through UTC: revised How we'll know it works
- FUN-13 Several stated behaviours have no assertion: revised How we'll know it works
- UX-1 A second toast destroys the only Undo for a destructive action: revised Fit with existing features
- UX-2 The Header has no iOS safe-area inset, width or fill rule: owner: the `Header` takes the top safe-area inset, and `Screen` takes it only when no `Header` is mounted
- UX-3 No rule for the iOS on-screen keyboard covering fields and buttons: owner: the kit owns the iOS keyboard with React Native's core only: `Screen`'s scroll props and avoiding view, `Keyboard.dismiss()` when a dialog opens, and a toast that sits above the keyboard
- UX-4 Errors, toasts and banners are silent in VoiceOver: revised Fit with existing features
- UX-5 Focus is undefined when a dialog's opener no longer exists: owner: five dialog rulings: `ConfirmDialog` takes `Button`'s busy union with a disabled-looking "Cancel"; the caller bounds `busy` with a request timeout; on closing, focus goes to the opener, the element with its `id` or the screen's title; a dialog's body scrolls while its buttons stay; the iOS picker's fit is a named device check
- UX-6 The Gallery cannot show hover, pressed or focus states as specified: revised Fit with existing features
- UX-7 The iOS inline date picker may not fit a phone-width dialog: owner: five dialog rulings: `ConfirmDialog` takes `Button`'s busy union with a disabled-looking "Cancel"; the caller bounds `busy` with a request timeout; on closing, focus goes to the opener, the element with its `id` or the screen's title; a dialog's body scrolls while its buttons stay; the iOS picker's fit is a named device check
- UX-8 ErrorState allows an error with no next action: revised Fit with existing features
- UX-9 Where the toast sits in Tab order, and what it covers: owner: the toast comes first in the web's Tab order, a scrolling `Screen` reserves room for it, and it survives navigation
- UX-10 ConfirmDialog: busy without a label, no exit while busy, tall content: owner: five dialog rulings: `ConfirmDialog` takes `Button`'s busy union with a disabled-looking "Cancel"; the caller bounds `busy` with a request timeout; on closing, focus goes to the opener, the element with its `id` or the screen's title; a dialog's body scrolls while its buttons stay; the iOS picker's fit is a named device check
- UX-11 The iOS DateField and TimeField empty state is not stated: owner: an empty iOS field reads "Choose…", its picker opens on today or 12:00 clamped into range, "Done" sends what it shows, and a time is built in UTC
- UX-12 LinkButton guarantees only a 44 px height, not a 44 px square: revised Fit with existing features
- UX-13 iOS focus after navigation and back placement are not stated: owner: on iOS `Screen` sends VoiceOver's focus to the title after a navigation, and a back action is `Screen`'s `back`
- DSN-1 Header has no fill, gutter or safe-area inset: owner: the `Header` takes the top safe-area inset, and `Screen` takes it only when no `Header` is mounted
- DSN-2 Gallery cannot show hover, pressed or focus states from the kit's exports: revised Fit with existing features
- DSN-3 A failed toast looks the same as a done toast that has an action: owner: a `failed` toast draws the `error` icon in `danger`, named "Error", and a `done` toast draws none
- DSN-4 Combined states have no stated look: owner: Disabled and Busy win, then a look of the Other column, then Hover and Pressed, and the ring is always added
- DSN-5 Button variants and vertical spacing are unstated in several places: owner: `ErrorState`'s action is a `secondary` `Button`, the dialog buttons have named variants, and the gaps are fixed steps of the spacing scale
- DSN-6 Dialog overflow and the iOS inline date picker's width at phone size are unsettled: owner: five dialog rulings: `ConfirmDialog` takes `Button`'s busy union with a disabled-looking "Cancel"; the caller bounds `busy` with a request timeout; on closing, focus goes to the opener, the element with its `id` or the screen's title; a dialog's body scrolls while its buttons stay; the iOS picker's fit is a named device check
- DSN-7 Sign-in failure banner has no banner word: owner: the word is "Couldn't sign in.", the kit's fourth banner word
- DSN-8 Lens block flags FlatList screens that the standard allows: revised Fit with existing features
Test note: C1: go from screen A to B and back; assert the web title is A's again.: added C1
Test note: C13: with busy, assert Cancel's look and that busy without busyLabel cannot happen or has a stated label.: added C13
Test note: C9 iOS: open an empty field and press Done without moving the picker; assert the exact value sent.: added C9
Test note: typecheck: tsconfig sets types ["jest"] only; tests that read files need Node types, and @types/node is not in the package table.: added J1
Test note: UI2: add fixtures for a named colour (`color: 'red'`), a spread `style` on `FlatList`, and `top: 13`.: added UI2
Test note: C10: add an iOS case where a press on a segment calls `onChange` once with its value.: added C10
Test note: R1: check the block's applies-when line and its exclusions, not only the three names.: added R1
Test note: C14: with fake timers, show a done toast, show a second at 4000 ms, and check the second is still there at 5200 ms. This holds 'At most one toast and one timer exist': the first timer must not remove the second toast.: added C14
Test note: C6: add `/\evil.example`, `/<tab>/evil.example`, `/<newline>/evil.example` and `/(a)//evil.example` as internal hrefs; each must throw.: added C6
Test note: C2 and C11: give `Header` and `ListRow` a bad href each and expect the LinkButton refusal.: added C2
Test note: C3: call `createIcon` with an allowed tag and a non-geometry attribute, such as `fill` set to `url(https://x.example/a.svg#b)`, and assert the refusal if attributes are restricted.: added C3
Test note: UI2: add component fixtures for `window.fetch`, `navigator.sendBeacon` and `globalThis.localStorage` if the lint is extended.: added UI2
Test note: react-native-web 0.21.4 AccessibilityInfo keys listeners by the handler's source text, so two useMotion() instances can remove each other's; test two mounted, one unmounted, then a change.: added T5
Test note: Without window.matchMedia (jsdom), the web addEventListener returns undefined; test useMotion() unmounting unmocked under the web preset.: added T5
Test note: No test imports @simplegoapp/kit, ./eslint, ./standard-check or ./gallery by package name; add one so a wrong exports path fails CI.: added UI7
Test note: checkInventory: an Interactive cell that is neither yes nor no (for example `Yes`) should return a problem, not skip the states check.: added UI4
Test note: Header and Screen with a non-zero top inset: the inset is applied once.: added C2
Test note: iOS: AccessibilityInfo.announceForAccessibility is called for field error, dialog error and toast.: added C7
Test note: ConfirmDialog whose opener is removed: focus lands on the stated target.: added C13
Test note: Toast with Undo followed by another toast: the stated outcome for the first action.: added C14
Test note: iOS keyboard open: the last field and submit button stay reachable (device run).: declined: no jest test can open a keyboard or measure what it covers; C1 asserts the props, and the first device run makes this check ("Not proved by this PR")
Test note: C2: with a top safe-area inset, the Header clears it and the Screen below adds no second top inset; in dark the Header's fill is color.bg.: added C2
Test note: C16: cover error+focus on fields and hover on the chosen segment and current header link once precedence is stated.: added C16

Round 2:
Pre-check: 11 found, 11 fixed
- GOAL-9 Goal 6's Done tests do not check the dialog's fill or backdrop: revised How we'll know it works
- GOAL-10 Two size and shadow routes pass lint and are not in "What lint cannot catch": revised Fit with existing features
- QLT-2 Not said whether components in src/ui may use React Native primitives such as View: owner: a file under `src/ui/` may be built on React Native's primitives within the component block; the list in App components limits where values and looks come from, and the lens block's built-from line does not apply to a component under `src/ui/`
- SEC-6 Announced text stays in the hidden web regions after its toast or banner is gone, sign-out included: revised Security
- SEC-7 The document title lint does not cover a `Screen` used inside an app's `src/ui/`: revised Fit with existing features
- FUN-14 C9's time-zone cases cannot set a zone inside jest, so in CI they cannot fail
- UX-14 A screen reader may not hear the value of Select, DateField or TimeField: owner: a field drawn as a button exposes the text it draws as its value, by `aria-labelledby` on the web and `accessibilityValue` on iOS, and on the web each field's control names its error line with `aria-describedby`
- UX-15 A stale failure toast outlives a successful retry, and the success is dropped: revised Fit with existing features
- DSN-9 Busy secondary button draws an unlisted pair, `border` on `disabledBg`, at 2.88:1 in dark
Test note: G1: assert that the opened 50-option Select draws 50 options. The browser run times that list, and G1 as written passes with a shorter one.: added G1
Test note: C13: in light and dark, the panel's fill, border and shadow and the layer behind it equal color.bg, color.border, shadow.overlay and color.scrim.: added C13
Test note: C14: in light and dark, the toast panel's fill and border equal color.surface and color.border.: added C14
Test note: UI2: component fixtures for padding: '13px' and shadowOpacity: 0.3, if the number error is extended.: added UI2
Test note: C14: if the regions are emptied after an announcement, assert that the status and alert regions are empty once the toast has left.: added C14
Test note: UI2: add a component fixture under src/ui/ that renders `Screen` with a computed `title` and no literal `documentTitle`, if that error is extended to the component block.: added UI2
Test note: C6: add `/(?)//evil.example` as a passing case whose rendered `<a href>` still resolves to the app's origin; it pins the router's query-first group stripping across SDK upgrades.: added C6
Test note: C16 names no preset, yet Hover and Focus exist on the web only: say that those two columns are checked under jest-expo/web.: added C16
Test note: Scaling says a count past a ceiling never throws; add a case rendering a 51-option ChoiceDialog and a 32-child Columns without an error.: added C8
Test note: A field or ConfirmDialog retried with the same error text: assert it is announced again (the caller may not clear `error` while busy, so the text never changes).: added C7
Test note: ChoiceDialog on iOS with 31 or 50 options and a chosen value near the end: check on the device run that the chosen option can be seen on opening.: added D1
