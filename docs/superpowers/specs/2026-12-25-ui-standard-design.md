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
- `lucide`: https://registry.npmjs.org/lucide-react-native/-/lucide-react-native-1.96.0.tgz.
- `template`: https://registry.npmjs.org/expo-template-default/-/expo-template-default-58.0.41.tgz.
- `wcag`: files under https://raw.githubusercontent.com/w3c/wcag/main/.
- `probe`: a throwaway pnpm workspace built and run that day (Node 22.23.5, pnpm 12.30.1, Linux) with the versions under "Infrastructure and dependencies". It is not committed; its findings are recorded only here.

## What we're building

One written UI standard that every app's screens follow, and the package that carries it. It is for the people who use an app built on the framework (first the owner, on thetraveler), for Claude, which builds every screen, and for the design lens, which reviews every design that adds one.

1. **The package.** `kit/`, the package `@simplegoapp/kit`, in a pnpm workspace at the repository root. It ships TypeScript source for Expo: the web and iOS from one code base. This design creates the package and its `ui` part: the tokens and 26 components.
2. **The document.** `kit/UI_STANDARD.md`: the tokens, the contrast pairs, the components and their states, the icons, and the rules for layout, motion, accessibility, words and platforms.
3. **The checks.** Lint rules (`uiRules`) that fail a screen with a one-off style and a component with a colour or size that is not a token; tests that the document equals the code; contrast recomputed from the tokens; a behaviour test per component; and a `## UI standard` block in the design lens.
4. **CI.** A `kit` job: install, type-check, lint, and the tests under the web and iOS presets.

## Why

**Problem.** The owner ruled that every app's screens follow one written design standard, "so all ui elements are consistent" (2026-12-03). Nothing in the framework draws a client screen: the repository holds no `kit/` or `client/` file (`git ls-files` at 5e1ebaf), and its only TypeScript is `basetobase/`, which the owner kept outside ("Decisions"). Without the standard, each screen would choose its own colours, sizes, states and words.

**Why now.** thetraveler's planner and itinerary are the next screens to be designed, and the app client design (in review) builds its sign-in, account and sample screens from these components.

**Success.** On the code PR the `kit` job passes with every test in "How we'll know it works"; the document's tables equal the tokens and the exports (UI1, UI3); every colour pair meets its floor (T2); a fixture screen with a one-off style and a fixture component with a literal colour both fail lint (UI2).

## Goals, non-goals, anti-goals

Goals:

1. One token set, with a light and a dark value for every colour, is the only source of colour, type, spacing, radius, line width, shadow, motion and layout widths. Done: T1, UI1, UI2.
2. Every colour pair the standard uses meets its WCAG floor in both schemes. Done: T2.
3. The kit exports the components in **Components**, each with its states, keyboard behaviour and accessible name. Done: UI3, C1-C17.
4. A screen with a one-off style fails lint. Done: UI2.
5. An app can add a component without a framework change, and that component is held to the same tokens and the same duty to write down its states. Done: UI2 (the component rules), UI4, R1.
6. The three answers the draft left open are settled: the dialog's fill and backdrop (**Overlays**), a current-page state for header links (**Component states**), and motion (**Motion**). Done: C2, C13, T5.
7. The kit runs in App Store Expo Go and on the web: it needs no native module outside Expo Go's SDK 58 set. Done: UI5, and every C test runs under both presets.
8. Every design that adds or changes a screen is reviewed against the standard. Done: R1.

Non-goals:

- The kit's non-visual parts (API client, sign-in, saved cache, providers), the shared screens' code and data, the starter app, the web export, EAS Update and the TypeScript rules of the other lenses: the app client design.
- Drag-and-drop behaviour. The kit gives the handle and the looks; the app that needs dragging builds it.
- thetraveler's own components (a day column, a stop card, a travel line).
- Android, and a theme switch (owner, "Decisions").
- `basetobase/`, the server-rendered pages and recruiter's brief email (owner, "Decisions").
- A browser or device run of the components. No app exists to run them in until the app client design's starter; "How we'll know it works" says what that run must measure.
- Custom fonts, right-to-left layout, translation, charts and maps.

Anti-goals:

- The document and the code disagreeing (UI1, UI3 prevent it).
- A colour pair below its floor in either scheme (T2).
- Meaning carried by colour alone in a kit component (**Accessibility** names the second cue for each; C2, C7, C8, C10 check them).
- A native module in the kit that App Store Expo Go does not bundle (UI5).
- A recurring manual step for the owner, or any spend ("Infrastructure and dependencies").

## Fit with existing features

**What exists, and what changes**

| Thing | Change, and what its existing users see |
|---|---|
| Repository root | New `package.json` (private, its `"packageManager"` naming the pnpm version **the `kit` job** installs), `pnpm-workspace.yaml` (`packages: [kit]`, and `allowBuilds` under "Security") and `pnpm-lock.yaml`. `node_modules/` is already ignored (.gitignore:1). |
| `kit/` | New. It carries its own `kit/go.mod` (`module github.com/aghchan/simplegoapp/kit`), as `basetobase/` does to stay out of `go ./...` and module zips (basetobase/CLAUDE.md:5, basetobase/go.mod:1). An app that requires the framework's Go module downloads no kit file. |
| Go build and tests | Unchanged. The `verify` job (.github/workflows/ci.yml:9-21) never installs Node packages. After a local `pnpm install`, `go list ./...` still lists only Go packages: pnpm keeps every package's files under `node_modules/.pnpm`, a dot directory Go skips (probe: a module with this workspace installed listed one package, while `node_modules/.pnpm/flatted@3.6.1/node_modules/flatted/golang/pkg/flatted/flatted.go` existed). |
| `.github/workflows/ci.yml` | Gains **the `kit` job**. `verify` and `plugin` (:9-30) and the triggers (:2-7) are unchanged. |
| `Makefile` (:1-10) | Gains **`check-kit`**. `api`, `check-api` and `test` are unchanged. |
| `plugins/standard/skills/system-design/lenses/bluebird.md` (14 non-empty lines) | Gains **the design lens block**. |
| `plugins/standard/.claude-plugin/plugin.json` (:3, `0.6.0`) | The minor version rises above main's at merge, since account sync pulls only new versions (plugins/CLAUDE.md:12). |
| `plugins/standard/standard_test.go`, `plugins/standard/doc.go` (:1-8), `plugins/CLAUDE.md` (:13) | R1, and the coverage lines name the block. |
| `CLAUDE.md` (root; :10-15, :50-51) | The commands gain `make check-kit`; a line points to `kit/CLAUDE.md`, the new directory's guide. |
| `basetobase/` | Untouched and outside the workspace: it is its own npm package with its own lockfile and CI job (.github/workflows/basetobase-ci.yml:25-33). Its dashboard keeps its own look (basetobase/dashboard/src/theme.css, basetobase/dashboard/src/components/ActionButton.tsx). |
| Server-rendered pages (app/page/CLAUDE.md:1-8) | Untouched; outside the standard. |
| The app client design (in review) | Adds the kit's other parts to this package and builds its screens from **Components**. It wraps `UIProvider`, builds the three shared screens to **Shared screens**, spreads `uiRules` in the starter, and runs the browser checks named under "How we'll know it works". |

Duplication: none. No Go code and no existing TypeScript draws an Expo component; the dashboard's components are React DOM with CSS and stay as they are (owner).

**The draft's open challenge lines in this scope** (its review record closed none of them):

| Line | Answered by |
|---|---|
| DSN-3 secondary button border on its hover fill | **Contrast pairs**: `border` on `surfaceHover`, 3.20 and 3.08 |
| DSN-4 colours with no token or pair | **Tokens** (`scrim`), **Overlays**, and a pair in **Contrast pairs** for every fill a component draws on |
| DSN-5 button variants and the one primary on three screens | **Shared screens** |
| DSN-6 no current-page state | **Component states**, `Header` link |
| DSN-7 where the disabled reason goes at 320 px | **Components**, `Button`: under the button |
| DSN-8 sign-in and sign-out wording | **Words** |
| UX-4 `ConfirmDialog` after Confirm, on failure, on iOS, at 320 px | **Components**, `ConfirmDialog`; **Overlays** |
| UX-3 and UX-8, the look only (a confirming dialog; the busy button) | **Components**, `ConfirmDialog` and `Button`; the flow is the app client design's |
| FUN-12, the keyboard and focus rules | C1-C14 |
| BLD-7 (the `Tokens` type, the app name), BLD-9 (the pnpm steps), QLT-8 (the module boundary), INF-3 (Node and pnpm versions), each as far as the kit goes | **Package surface**, `UIProvider`, **the `kit` job**, `kit/go.mod` above |

UX-2, UX-5, UX-6 and UX-7 are about the starter's order screens and belong to the app client design.

**The package** (in `kit/`)
- Is: `kit/package.json` with `"name": "@simplegoapp/kit"`, `"version": "0.0.0"`, `"private": true`, `"main": "src/index.ts"`, `"sideEffects": false`, and `"exports"` for `.` (`src/index.ts`), `./eslint` (`eslint.js`), `./standard-check` (`src/standard-check.ts`), `./gallery` (`src/gallery/Gallery.tsx`) and `./UI_STANDARD.md`. It has no `dependencies`; its `peerDependencies` and `devDependencies` are the rows of "Infrastructure and dependencies". Beside it: `tsconfig.json` extending `expo/tsconfig.base`, `jest.config.js` with one project per preset (`jest-expo/ios`, `jest-expo/web`), `eslint.config.js`, `CLAUDE.md`, `UI_STANDARD.md`, and `go.mod`.
- Inputs: None, because it is configuration.
- Does: ships source, not builds; the app's Metro and jest-expo compile it. Platform files use Metro's `.web.tsx` and `.native.tsx` endings. Scripts: `typecheck` (`tsc --noEmit`), `lint` (`eslint .`), `test` (`jest`).
- Fails: a type error, a lint error or a failed test fails its script, and so the `kit` job.
- Bounds: two findings of the probe shape the config. TypeScript 6 loads no `@types` package unless `"types"` names it, so `tsconfig.json` sets `"types": ["jest"]`; and `tsc` resolves `./Icon` to `Icon.native.tsx` or `Icon.web.tsx` only with `"moduleSuffixes": [".native", ".web", ""]`.
- Applies: this repository. How an app installs it from git and compiles it is the app client design's.
- Tests: J1.
- Sources: `template` `package.json` (TypeScript `~6.0.3`) and `tsconfig.json`; probe (both presets ran a TypeScript component test from this layout; `tsc` passed with the two settings and failed without them).

**Package surface** (`kit/src/ui/index.ts`, re-exported by `kit/src/index.ts`). Props beyond these are in "Left to the builder".

```ts
type Space = 0 | 4 | 8 | 12 | 16 | 24 | 32 | 48;
type Option = { value: string; label: string };
type Action = { label: string; onPress: () => void };
type Field = { label: string; error?: string; disabled?: boolean };
type Value = { value: string; onChange: (value: string) => void };
type IconNode = [tag: string, attributes: Record<string, string>][];
type IconProps = { size?: 16 | 20 | 24; tone?: 'text' | 'muted' | 'primary' | 'danger'; label?: string };

export type Tokens = { /* the shape of Tokens, below */ };
export type IconName = /* the names of Icons, below */;
export const tokens: { light: Tokens; dark: Tokens };
export function useTokens(): Tokens;
export function useLayout(): { wide: boolean };
export function useMotion(): { enter: number; exit: number; move: number };
export function useToast(): { show(toast: { message: string; kind?: 'done' | 'failed'; action?: Action }): void; dismiss(): void };
export function useDragStyles(): { item: ViewStyle; origin: ViewStyle; target: ViewStyle; line: ViewStyle };
export function createIcon(node: IconNode): (props: IconProps) => JSX.Element;
export function UIProvider(props: { appName: string; children: ReactNode }): JSX.Element;

export function Screen(props: { title: string; width?: 'text' | 'full'; scroll?: boolean; children: ReactNode }): JSX.Element;
export function Header(props: { links: { href: string; label: string }[] }): JSX.Element;
export function Heading(props: { children: string }): JSX.Element;
export function Text(props: { variant?: 'caption' | 'label' | 'body' | 'title'; weight?: 'regular' | 'strong'; tone?: 'text' | 'muted' | 'danger'; children: ReactNode }): JSX.Element;
export function Icon(props: { name: IconName } & IconProps): JSX.Element;
export function Button(props: { label: string; onPress: () => void; variant?: 'primary' | 'secondary' | 'danger' }
  & ({ disabled?: false } | { disabled: true; disabledReason: string })
  & ({ busy?: false } | { busy: true; busyLabel: string })): JSX.Element;
export function IconButton(props: { icon: IconName; label: string; onPress: () => void }): JSX.Element;
export function DragHandle(props: { label: string; onPress: () => void }): JSX.Element;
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
  busy?: boolean; busyLabel?: string; error?: string; onConfirm: () => void; onCancel: () => void }): JSX.Element;
export function ChoiceDialog(props: { open: boolean; title: string; options: Option[]; value: string | null;
  onChoose: (value: string) => void; onClose: () => void }): JSX.Element;
export function EmptyState(props: { message: string; action?: Action }): JSX.Element;
export function ErrorState(props: { message: string; action?: Action }): JSX.Element;
export function LoadingState(props: { label: string; rows?: number }): JSX.Element;

// @simplegoapp/kit/eslint          export const uiRules: Linter.Config[];
// @simplegoapp/kit/standard-check  export function checkInventory(markdown: string, exported: string[]): string[];
// @simplegoapp/kit/gallery         export function Gallery(): JSX.Element;
```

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
| Font | the system font | No font file is loaded. |
| `type.caption`, `label`, `body`, `title`, `heading` | 13/18, 14/20, 16/24, 20/28, 24/32 (size/line height, px) | The draft's scale. |
| `weight.regular`, `weight.strong` | 400, 600 | The draft's. |
| `space` | 4, 8, 12, 16, 24, 32, 48 | The draft's scale. |
| `radius` | 8 | The draft's one value. |
| `line.border`, `line.ring`, `line.ringOffset` | 1, 2, 2 | The draft's border and focus ring: 2 px solid `color.focus`, 2 px outside the component. |
| `size.target` | 44 | The smallest touch target (`wcag` understanding/21/target-size-enhanced.html:14). |
| `size.iconSmall`, `size.icon`, `size.iconLarge` | 16, 20, 24 | 20 sits in a 44 px target with 12 px around it; 16 beside `caption` and `label` text; 24 beside a title. |
| `layout.gutter`, `layout.gutterWide` | 16, 24 | The side margin below and from `layout.wide`. |
| `layout.textMax` | 720 | The draft's cap on a single column. |
| `layout.columnMin`, `layout.columnMax` | 280, 400 | 280 is the widest column a 320 px window shows whole: 320 − 2 × 16 = 288. 400 is chosen: wider columns leave short lines of card text stranded. |
| `layout.wide` | 640 | The narrowest window that holds two columns: 2 × 280 + 16 + 2 × 24 = 624. |
| `layout.overlayMax` | 480 | Chosen for line length: 480 − 2 × 24 of padding leaves 432 px of text, about 58 characters at roughly 7.5 px each in 16 px type. |
| `shadow.overlay` | colour `#0F1115`, opacity 0.18 light and 0 dark, 0 across, 8 down, 24 blur | The draft's overlay shadow; dark has none, since it would not show on `bg`. |
| `motion.enter`, `motion.exit`, `motion.move` | 200, 150, 200 ms | Chosen: an overlay is usable within a quarter of a second, and leaves faster than it came. |
| `motion.shift` | 8 px | How far a toast travels as it enters. Chosen: one step of the spacing scale, and half of the 16 px **Overlays** keeps between a toast and the window's edge, so the toast starts inside the window. |
| `motion.easeOut`, `easeIn`, `easeInOut` | cubic-bezier (0, 0, 0.2, 1), (0.4, 0, 1, 1), (0.4, 0, 0.2, 1) | Entering slows to a stop, leaving speeds up, a move does both. |
| `time.toast` | 5000 ms | Chosen: long enough to read two lines; **Components**, Toast, says which toasts it applies to. |

Only `color` and `shadow.overlay.opacity` differ between the schemes.

**Contrast pairs** (WCAG 2.x contrast ratio, (L1 + 0.05) / (L2 + 0.05), from relative luminance; recomputed 2026-12-25 from **Tokens** with a script of the `wcag` formula, and T2 recomputes them from the code). Floors: 4.5 for text, 3 for borders, icons and focus rings; ratios are compared unrounded.

| Pair | Used by | Floor | Light | Dark |
|---|---|---|---|---|
| `text` on `bg` / `surface` / `surfaceHover` | copy, field values, rows, secondary buttons, toasts | 4.5 | 16.91 / 15.50 / 14.27 | 15.68 / 14.01 / 12.08 |
| `muted` on `bg` / `surface` / `surfaceHover` | details, placeholders, reasons, icons | 4.5 | 6.58 / 6.03 / 5.55 | 8.53 / 7.62 / 6.57 |
| `onPrimary` on `primary` / `primaryHover` / `primaryPressed` | primary button | 4.5 | 6.19 / 8.18 / 10.55 | 9.05 / 11.15 / 13.38 |
| `onDanger` on `danger` / `dangerHover` | danger button | 4.5 | 6.57 / 8.96 | 8.57 / 10.82 |
| `primary` on `bg` / `surface` / `surfaceHover` | links; drag outlines (floor 3) | 4.5 | 6.19 / 5.68 / 5.22 | 9.05 / 8.08 / 6.97 |
| `primaryHover` on `bg` / `surface` | hovered link | 4.5 | 8.18 / 7.50 | 11.15 / 9.96 |
| `primaryPressed` on `bg` / `surface` | pressed link | 4.5 | 10.55 / 9.67 | 13.38 / 11.96 |
| `danger` on `bg` / `surface` | error line; error border (floor 3) | 4.5 | 6.57 / 6.03 | 8.57 / 7.65 |
| `bannerText` on `bannerBg` | banner | 4.5 | 8.31 | 10.22 |
| `primary` / `primaryHover` / `primaryPressed` on `bannerBg` | banner action | 4.5 | 5.59 / 7.38 / 9.52 | 6.31 / 7.78 / 9.34 |
| `disabledText` on `disabledBg` | disabled and busy controls | none (inactive controls are exempt); kept at 4.5 | 4.63 | 6.15 |
| `border` on `bg` / `surface` / `surfaceHover` | fields, cards, secondary buttons, overlays, row lines | 3 | 3.79 / 3.48 / 3.20 | 3.99 / 3.57 / 3.08 |
| `focus` on `bg` / `surface` / `surfaceHover` / `bannerBg` | focus ring, on whatever is behind the control | 3 | 6.19 / 5.68 / 5.22 / 5.59 | 9.05 / 8.08 / 6.97 / 6.31 |
| A dialog's edge against the scrimmed page: its `bg` fill (light), its `border` (dark), over `scrim` on `bg` | dialogs | 3 | 4.95 | 4.30 |

`surfaceHover` on `bg` (1.19 and 1.30) carries no meaning by itself: every hovered control also has a border, a label or an icon that meets its floor, and `LoadingState`'s blocks are decoration beside its label.

Sources: `wcag` guidelines/terms/20/relative-luminance.html:9-15 and guidelines/terms/20/contrast-ratio.html:3 (the formula); guidelines/sc/20/contrast-minimum.html:7 (4.5) and :25 (inactive components are exempt); understanding/21/non-text-contrast.html:14 and :45 (3, and inactive controls); understanding/20/contrast-minimum.html:69-71 (no rounding).

**Components** (in `kit/src/ui/`). Sources: None for a row that cites nothing, because the component is new; a row that rests on an outside fact cites it in place. Colours are `color.` tokens.

| Element | Is | Inputs | Does | Fails | Bounds | Applies | Tests |
|---|---|---|---|---|---|---|---|
| `tokens`, `useTokens()` | **Tokens** as one typed object per scheme; the hook returns the device's. | The scheme from `useColorScheme()`. | Returns `tokens.dark` for `'dark'` and `tokens.light` for anything else; re-renders when the scheme changes. | None, because an unknown scheme gives light. | The rows of **Tokens**. | Every component, kit or app. | T1, T3 |
| `useLayout()` | Whether the window is wide. | The width from `useWindowDimensions()`. | `wide` is true at or above `layout.wide`. | None, because every width maps to a value. | One breakpoint. | `Screen`, `Columns`, and an app component whose arrangement changes with width. | T4 |
| `useMotion()` | The three durations in ms. | `AccessibilityInfo.isReduceMotionEnabled()` once on mount, and its `reduceMotionChanged` event (`rnw` exports/AccessibilityInfo/index.js:22-25, :74-77). | Returns `motion.enter`, `motion.exit` and `motion.move`; all three are 0 while the device asks for reduced motion, and until the first answer arrives. | A query that rejects leaves all three at 0. | Three numbers. | Every animation, kit or app. | T5 |
| `UIProvider` | The root every kit screen needs: the app name, the safe-area provider of `react-native-safe-area-context`, and the one toast. | `appName`: at least one character after trimming. | Renders `children`, then the toast above them. | An empty `appName` throws `UIProvider needs an appName`. `Screen` and `useToast` outside it throw `<name> must be used inside UIProvider`. | One toast. | Once, at the app's root. | C1, C14 |
| `Screen` | The page container: `bg` fill, the safe-area insets, the gutter and width of **Layout**, and the screen's title as its one level-1 heading, in `type.heading` strong. | `title`: not empty. `width`: `text` (default) or `full`. `scroll`: default true; false for a screen whose content is a `FlatList`. | Sets the web document title to `<title> — <appName>` whenever the title changes. Draws the title with `tabIndex=-1` and moves focus to it each time the screen gains navigation focus (`useFocusEffect`, `router` build/exports.d.ts:21), the first load included; the title draws no ring. Scrolls down the page when `scroll` is true; never sideways. | An empty `title` throws `Screen needs a title`. | One title. | Every screen. | C1 |
| `Header` | The app name (`type.label` strong, not a link) and the app's main links in a `Row`, with a 1 px `border` line under it. Web: a `banner` holding a `navigation` named "Main". | `links`: any number; each `href` an app path, as `LinkButton`'s. | Gives the link whose `href` equals the current path (`usePathname`, `router` build/exports.d.ts:2) `aria-current="page"`, and one whose `href` is a whole-segment prefix of it `aria-current="true"`; both draw the Other column of **Component states**. `/` is current only when it is the whole path. | As `LinkButton` for a bad `href`. | None enforced: links wrap onto further rows. | Above the screens, in the app's root layout; `links={[]}` while signed out. | C2 |
| `Heading` | A section title: level 2, `type.title` strong. | `children`: text. | Renders a heading with `aria-level` 2. | None, because it renders props only. | One level; level 1 is `Screen`'s. | Sections and columns. | C3 |
| `Text` | Copy. | `variant` default `body`; `weight` default `regular`; `tone` default `text`. | Draws the variant's size and line height, the weight, and the tone's colour. Font scaling stays on. | None, because each prop is a closed union. | The five type rows. | All copy. | C3 |
| `Icon`, `createIcon` | One icon of **Icons** on a 24-unit grid, 2-unit stroke, round caps and joins, no fill: `react-native-svg` elements on iOS, plain `<svg>` elements on the web. `createIcon` draws an app's own node list the same way. | `size` default 20; `tone` default `text`. A node's tag is `path`, `circle`, `rect`, `line`, `polyline`, `polygon` or `ellipse`. | Without `label` the icon is hidden from assistive technology; with one it is an image named by it. | `createIcon` with another tag throws `createIcon: unknown tag <tag>`. | 20 kit icons. | Inside components; an app's icons through `createIcon`, listed in its addendum. | C3 |
| `Button` | The action control. | `variant` default `secondary`. `disabled: true` needs `disabledReason`, and `busy: true` needs `busyLabel`: a type error otherwise. | Draws its **Component states** row, at least `size.target` high, label in `type.label` strong, named by its label. Web: `role="button"`; Enter and Space press it (`rnw` modules/usePressEvents/PressResponder.js:137-142). Disabled: not focusable, `onPress` never runs, and `disabledReason` shows under the button in `type.caption` `muted`, tied to it by `aria-describedby`. Busy: shows `busyLabel`, stays focusable and keeps focus, sets `aria-disabled` and `aria-busy`, and `onPress` never runs. | None, because it renders props only. | A long label wraps and the button grows. | Every action with words. | C4, C16 |
| `IconButton` | An action shown as one icon. | `label`: at least one character after trimming. | A `size.target` square with the icon at `size.icon`, named by `label`. It has no disabled state: an action that cannot run is not drawn. | An empty `label` throws `IconButton needs a label`. | Only for a meaning in **Icons**; any other action is a `Button`. | Close, dismiss, add, edit, delete, more, move. | C5, C16 |
| `DragHandle` | The grip that says an item can be moved. | `label`, as `IconButton`'s, naming the item: "Move Breakfast". | Draws the `grip` icon in a `size.target` square; web cursor `grab`. A press, Enter or Space calls `onPress`, which the app wires to its way of moving without dragging (a `ChoiceDialog`). The app attaches its own drag gesture around the handle. | An empty `label` throws `DragHandle needs a label`. | No drag behaviour. | An item that can be dragged. | C5, C16 |
| `LinkButton` | A text-styled action: a link with `href`, a button with `onPress`. | `href` without `external`: starts with exactly one `/`. With `external`: parses as a URL whose scheme is `https:`. | Internal: Expo Router's `Link`, an `<a href>` on the web. External: opens outside the app (`target="_blank"` and `rel="noopener noreferrer"` on the web, `router` build/link/useLinkHooks.d.ts:27 and :53; `Linking.openURL` on iOS), draws the `external` icon after the label, and its name ends ", opens in the browser". With `onPress`: `role="button"`. At least `size.target` high. | An internal `href` that does not start with exactly one `/` throws `LinkButton: href must be an app path`. An external `href` that is not https draws the label as plain text with no link. | A long label wraps. | Navigation, "Try again", banner and toast actions. | C6, C16 |
| `TextField` | A labelled one-line input. | `maxLength`: a positive integer handed to the input; none by default. | The label sits above in `type.label` strong and names the input. `size.target` high. With `error`: `Error: <error>` under it in `type.caption` `danger`, announced politely, with `aria-invalid` and the Other column of **Component states**. Enter calls `onSubmit`. | None, because validation is the screen's. | One line. | Forms. | C7, C16 |
| `TextArea` | A labelled multi-line input. | `rows`: 2 to 8, default 3; a value outside is clamped. | As `TextField`, `rows` × 24 + 2 × 12 px high (3 rows: 96); longer text scrolls inside it. Enter adds a line. | None, because validation is the screen's. | `rows` lines visible. Chosen: 2 is the fewest that is not a `TextField`; 8 rows are 8 × 24 + 2 × 12 = 216 px, a third of the 640 px height of the narrow window "How we'll know it works" names (640 / 3 = 213); the default 3 shows a note of two or three lines whole. | Notes. | C7, C16 |
| `Select` | A labelled choose-one field. | `value`: an option's `value`, or `null`. `options`: each `value` once. `placeholder` default "Choose…". | Shows the chosen option's label, or the placeholder in `muted`, and the `chevronDown` icon. Web: `role="button"` with `aria-haspopup="listbox"`. A press, Enter, Space or ArrowDown opens a `ChoiceDialog` titled with `label`; choosing calls `onChange` once. `error` and `disabled` as `TextField`. | Two options with one `value` throw `Select: duplicate option at <index>`. A `value` that matches no option shows the placeholder. | Draws every option ("Scaling"). | Forms. | C8, C16 |
| `ChoiceDialog` | The list a `Select` opens, also usable by itself. | `options` and `value` as `Select`'s. | An **Overlays** dialog: the title, a `listbox` of the options, then "Cancel". Focus starts on the chosen option, else the first. ArrowUp and ArrowDown move and stop at the ends; Home and End jump; Enter, Space or a press calls `onChoose(value)` and then `onClose`. Escape, "Cancel" and a press on the scrim call `onClose` only. The chosen option has the `check` icon, weight `strong` and `aria-selected`. With no options it shows "Nothing to choose." | As `Select` for a duplicate. | The list scrolls inside the panel. No type-ahead. | Under `Select`; opened from a `DragHandle` or an `IconButton` to move an item without dragging. | C8, C16 |
| `DateField`, `TimeField` | A labelled date or time held as a string: `YYYY-MM-DD`, or `HH:MM` on the 24-hour clock; `''` is none. | `value`, `min`, `max`: that form and a real date or time. `required` default false. | Web: an `<input type="date">` or `<input type="time">` drawn as a field, with `min`, `max`, `required` and `color-scheme` set; the browser draws the picker and gives its keyboard; each change calls `onChange` with the input's value, `''` while it is incomplete. iOS: a field showing the value through `Intl.DateTimeFormat` (`dateStyle: 'medium'`, or `timeStyle: 'short'`); a press opens an **Overlays** dialog holding the system picker (`display` `inline` for a date and `spinner` for a time, `themeVariant` the scheme, `accentColor` `primary`, `minimumDate`, `maximumDate`; `dtp` src/index.d.ts:7, :73, :80, :139, :144), with "Cancel", "Done", and "Clear" unless `required` or already empty; "Done" calls `onChange`. A date is a calendar day: it is built and read in the device's time zone at noon, never through UTC. | A `value`, `min` or `max` not in the form throws `DateField: <prop> must be YYYY-MM-DD` or `TimeField: <prop> must be HH:MM`. On the web a typed value outside `min` to `max` still reaches `onChange`: validation is the screen's. | One value. | Forms. | C9, C16 |
| `SegmentedControl` | Choose one of a few options that are all visible. | `options`: 2 to 4, each `value` once. `value`: one of them. `label` names the group and is not drawn. | A `surface` track of equal segments, each at least `size.target` high. Web: a `radiogroup` of `radio`s; Tab reaches the chosen segment; the arrow keys move and choose, wrapping. A press chooses. | Fewer than 2 or more than 4 options throw `SegmentedControl takes 2 to 4 options`. A `value` that is no option throws `SegmentedControl: value is not an option`. | 4, because at 320 px the track is 320 − 2 × 16 = 288 px, 72 px a segment. | Switching a view or a filter. | C10, C16 |
| `Card` | A surface that groups content. | `padding`: 16 (default) or 12. | `bg` fill, 1 px `border`, `radius`. It is not pressable: what opens its subject is a control inside it. | None, because it only draws. | None, because it only draws. | Grouped content; an app's item components build on it. | C11 |
| `ListRow` | A row that leads somewhere. | `href`, as `LinkButton`'s internal one, or `onPress`. | `title` in `type.body`, `detail` under it in `type.caption` `muted`, a 1 px `border` line under the row, at least `size.target` high. With `href` it is a link and draws `chevronRight`; with `onPress` it is a button. | As `LinkButton` for a bad `href`. | Text wraps. | Lists. | C11, C16 |
| `Banner` | A status line that stays while its condition holds. | `word`: ends with a full stop (**Words**). | `bannerBg` fill, `bannerText` text, `radius`, `role="status"`. Its text is `<word> <message>`, so it never depends on its colour; the action follows as a `LinkButton`. | None, because it renders props only. | Wraps. | Offline, signed out, could not refresh, and an app's own conditions. | C11 |
| `Stack`, `Row` | A vertical and a horizontal group. | `gap`: default 16 for `Stack`, 8 for `Row`. `align` (`Row`): `start` (default), `center` or `between`. | `Stack`: children one under another. `Row`: children side by side, centred across the row, wrapping onto further lines. | A gap off the scale is a type error. | The spacing scale. | Every arrangement. | C12 |
| `Columns` | Columns side by side that become one column in a narrow window. | `label` names the region. One child per column. | Wide: a row; each child is `layout.columnMin` to `layout.columnMax` wide, the children share spare width equally, 16 apart; when they do not fit, the row scrolls sideways inside itself, and it is a `region` named `label` with `tabIndex=0`, so the arrow keys scroll it. Narrow: the children one under another in source order, 24 apart, full width. | None, because it only lays out. | Draws every child ("Scaling"). | Boards. | C12 |
| `ConfirmDialog` | A modal question with "Cancel" and one confirming button. | `danger` and `busy` default false. | An **Overlays** dialog: `title`, `message`, then "Cancel" (`secondary`) and `confirmLabel` (`primary`, or `danger` with `danger`), in a `Row` that stacks them in that order when they do not fit. Focus starts on "Cancel". Confirming calls `onConfirm` once and the dialog stays open: the caller sets `busy` (the button shows `busyLabel`; both buttons, Escape and the scrim do nothing), then closes it, or sets `error`, drawn as `Error: <error>` above the buttons and announced, with the buttons live again. Escape, "Cancel" and a press on the scrim call `onCancel`. | None, because the caller owns the outcome. | Two actions. | Destructive or irreversible actions. | C13 |
| Toast (`useToast`) | The result of an action that has no place of its own on the screen. | `kind` default `done`. | `show` draws one toast (**Overlays**) and replaces any other. `done` with no action: `role="status"`, leaves after `time.toast`, with the timer paused while the pointer is over it. `done` with an action, and every `failed`: stays until its action, its "Dismiss" `IconButton` or the next toast; `failed` is `role="alert"`. When a toast leaves while it holds focus, focus moves to the screen's title. | Outside `UIProvider` it throws (`UIProvider` row). | One at a time. A `done` toast with no action only repeats what the screen already shows. | After a move, a save, a delete with "Undo", a failed action. | C14 |
| `EmptyState`, `ErrorState`, `LoadingState` | What a data screen shows when it has nothing to show. | `rows`: 1 to 10, default 3; a value outside is clamped. | `EmptyState`: the message in `muted`, then the action as a `secondary` `Button`. `ErrorState`: the `error` icon, the message, the action; `role="alert"`. `LoadingState`: the label in `muted` over `rows` still blocks of `surfaceHover`, each `size.target` high; `role="status"`, named by the label. | None, because they render props only. | One message each. `rows` is chosen: 10 blocks are 10 × 44 = 440 px before the gaps between them, most of the 640 px height of the narrow window "How we'll know it works" names, so more would sit below its edge; the default 3 is the fewest that reads as a list still to come. | Every data screen. | C15 |
| `useDragStyles()` | The four **Drag looks** as style objects for the current scheme. | None, because it reads the tokens. | Returns `item`, `origin`, `target` and `line`. | None, because it only reads. | Four looks. | An app's drag layer. | C17 |
| `Gallery` | One screen showing every component in every state of **Component states**, and a button that opens each overlay. | None, because it takes no props. | Built only from the kit's exports, under the screen rule. | None, because it renders fixed content. | One screen. | A development route in an app; the app client design mounts and photographs it. | G1 |

**Component states.** Colours are `color.` tokens. "Ring" is the focus ring of **Tokens**; on a full-width row it is drawn inside the row, where an outside ring would be clipped. Hover and focus exist on the web only.

| Component | Rest | Hover | Pressed | Focus | Disabled | Other |
|---|---|---|---|---|---|---|
| `Button` primary | `primary` fill, `onPrimary` label | `primaryHover` fill | `primaryPressed` fill | ring | `disabledBg` fill, `disabledText` label, not focusable | Busy: the Disabled look, focusable |
| `Button` secondary | `surface` fill, `text` label, 1 px `border` | `surfaceHover` fill | `surfaceHover` fill | ring | as primary | as primary |
| `Button` danger | `danger` fill, `onDanger` label | `dangerHover` fill | `dangerHover` fill | ring | as primary | as primary |
| `IconButton` | no fill, `text` icon | `surfaceHover` fill | `surfaceHover` fill | ring | none | none |
| `DragHandle` | no fill, `muted` icon | `surfaceHover` fill, `text` icon | as Hover | ring | none | none |
| `LinkButton` | `primary` label, underlined | `primaryHover` label | `primaryPressed` label | ring | none | none |
| `Header` link | as `LinkButton` | as `LinkButton` | as `LinkButton` | ring | none | Current: `text` label, weight `strong`, no underline |
| `TextField`, `TextArea`, `Select`, `DateField`, `TimeField` | `bg` fill, 1 px `border`, `text` value, `muted` placeholder | none | none | `focus` border and ring | `disabledBg` fill, `disabledText` value, not focusable | Error: `danger` border and the error line |
| `ChoiceDialog` option | `bg` fill, `text` label | `surfaceHover` fill | `surfaceHover` fill | ring | none | Chosen: `check` icon, weight `strong` |
| `SegmentedControl` segment | no fill on the `surface` track, `text` label | `surfaceHover` fill | `surfaceHover` fill | ring | none | Chosen: `bg` fill, 1 px `border`, weight `strong` |
| `ListRow` | `bg` fill | `surfaceHover` fill | `surfaceHover` fill | ring | none | none |

**Overlays**

| Overlay | Where | Panel | Behind it | Enters and leaves |
|---|---|---|---|---|
| `ConfirmDialog`, `ChoiceDialog`, the iOS date and time dialog | Centred. Width: the smaller of the window less 2 × 16 and `layout.overlayMax` (288 px in a 320 px window). Height: at most the window less 2 × 24. | `bg` fill, 1 px `border`, `radius`, padding 24, `shadow.overlay`; the title as a level-2 heading | `scrim` over the whole window; the page behind neither scrolls nor takes focus | Opacity, over `motion.enter` with `easeOut` and `motion.exit` with `easeIn` |
| Toast | Bottom centre, 16 from the window's edges and the safe area; width as a dialog's. Under any dialog. | `surface` fill, 1 px `border`, `radius`, padding 12 by 16, `shadow.overlay` | Nothing: the page stays usable | Opacity and `motion.shift` upward, same durations |

A dialog is React Native's `Modal` on both platforms. On the web that gives `role="dialog"`, `aria-modal`, the focus trap, Escape, and focus back on the opener when it closes (`rnw` exports/Modal/ModalContent.js:34-59, exports/Modal/ModalFocusTrap.js:142-152); the kit names the dialog by its title. A toast is not a `Modal`.

**Drag looks** (what `useDragStyles()` returns; the app's drag layer applies them)

| Look | Drawn as |
|---|---|
| `item`, the thing being dragged | Its own fill, a 2 px solid `primary` outline in place of its border, and `shadow.overlay` |
| `origin`, the place it left | `surfaceHover` fill, 1 px dashed `border`, its content hidden |
| `target`, the container that would take it | A 2 px dashed `primary` outline |
| `line`, where it would land | A 2 px `primary` bar across the container |

Solid against dashed, and the shadow, tell them apart without colour.

**Icons** (`kit/src/ui/icons.ts`: one node list per name, copied from `lucide` `dist/esm/icons/<Lucide icon>.mjs`, `__iconData.node`; `lucide`'s `LICENSE`, ISC with an MIT notice for the icons it took from Feather, is copied whole to `kit/src/ui/icons.LICENSE`)

| Name | Means | Lucide icon |
|---|---|---|
| `add` | add or create | `plus` |
| `close` | close or dismiss | `x` |
| `back` | go back | `arrow-left` |
| `chevronDown` | opens a list | `chevron-down` |
| `chevronRight` | leads somewhere | `chevron-right` |
| `more` | more actions | `ellipsis` |
| `edit` | edit | `pencil` |
| `delete` | delete | `trash-2` |
| `check` | chosen | `check` |
| `grip` | can be moved | `grip-vertical` |
| `moveUp`, `moveDown` | move earlier, move later | `arrow-up`, `arrow-down` |
| `calendar`, `clock` | a date, a time | `calendar`, `clock` |
| `search` | search | `search` |
| `info`, `warning`, `error` | information, a warning, a failure | `info`, `triangle-alert`, `circle-alert` |
| `external` | opens outside the app | `external-link` |
| `refresh` | load again | `refresh-cw` |

An icon keeps its one meaning everywhere.

**Layout**
- A window is narrow below `layout.wide` and wide from it. There is one breakpoint.
- Every screen is a `Screen`. `width="text"` holds one column at most `layout.textMax` wide, centred. `width="full"` uses the whole window and is for a screen that holds `Columns`. The side margin is `layout.gutter` when narrow and `layout.gutterWide` when wide.
- `Stack`, `Row` and `Columns` make every arrangement, with gaps from the spacing scale.
- Narrow: a `Columns` screen shows its columns one under another. A screen that should show one column at a time puts a `SegmentedControl` (2 to 4 columns) or a `Select` (more) above and renders the chosen one; its own design says so.
- Sideways scrolling: the page never scrolls sideways, at any width. The one thing that may is a `Columns` region in a wide window. In a narrow window nothing does.
- Every touch target is at least `size.target` square.
- A screen has one title, which `Screen` draws, and at most one `primary` `Button`. A dialog's confirming button does not count against the screen.
- Each screen's design states the one thing the screen is for. No screen is a dead end: each has the `Header` or a back action.
- Long text wraps. Nothing is cut off with an ellipsis.
- A data screen draws loading, empty and error with `LoadingState`, `EmptyState` and `ErrorState`. With data already showing, a failed refresh keeps the data under a `Banner`.
- A list pages with a "Load more" `Button` at its end.
- The result of an action shows where it happened when there is such a place (a field's error line, a dialog's error line); otherwise in a toast.
- A destructive action asks first with a `ConfirmDialog`, or is undone from its toast's "Undo".

**Motion**
- Three things animate: an overlay entering and leaving (**Overlays**); a dragged item following the pointer; and the other items making room for it, a transform over `motion.move` with `easeInOut`.
- Nothing else does: hover, press and focus changes are instant, `LoadingState` is still, and a screen change is the navigator's own.
- Every duration comes from `useMotion()`. With reduced motion on, overlays appear and leave at once and items jump to their new places; a dragged item still follows the pointer, which is the person's own movement.

**Accessibility**
- Contrast: every pair in **Contrast pairs** meets its floor.
- Meaning never rides on colour alone (`wcag` guidelines/sc/20/use-of-color.html:7-8). An error has its line, starting "Error:". A banner starts with its word. The current header link is `strong` and not underlined. A chosen option has the `check` icon and a chosen segment its border, each with weight `strong`. A failed toast differs from a done one by its words and by staying.
- Every control has a name: a `Button`'s label; the required `label` of `IconButton`, `DragHandle`, `SegmentedControl` and `Columns`; a field's label; a dialog's title.
- Web keyboard: Tab reaches every control in visual order: the `Header`, then the screen top to bottom. Enter and Space press. The ring shows on the focused control. After a navigation focus is on the screen's title. A dialog holds focus, closes on Escape and returns focus to what opened it.
- iOS: VoiceOver reads in the same order, and each control's label is its text or its `label`.
- Font scaling stays on; sizes in **Tokens** are at the default setting, and layouts wrap.
- Motion honours the device's reduced-motion setting (**Motion**).

**Words**
- Labels are in sentence case and name their action: "Create trip", never "OK" or "Submit".
- Fixed words: "Cancel", "Done", "Clear", "Dismiss", "Back", "Try again", "Load more", "Undo".
- A busy label ends with "…": "Signing in…".
- A field error is drawn as `Error: <the screen's sentence>`.
- A banner word ends with a full stop. The kit's three: "Offline." (the device has no network), "Signed out.", "Couldn't refresh." (the network is up and the server did not answer). An app's own words go in its addendum.
- Sign-in words: "Sign in" (the screen's title, and any action that starts sign-in), "Continue with Google" (the sign-in screen's button), "Sign out", "Sign out everywhere", "Signed in as <email>".
- The web title of a screen is `<Screen> — <app name>`.
- Dates and times are drawn by `Intl.DateTimeFormat` in the device's locale: `dateStyle: 'medium'`, `timeStyle: 'short'`.

**Platform differences**
- Hover, the focus ring, the document title, Escape and `aria-` attributes are the web's; VoiceOver labels and order are iOS's.
- A date or a time is chosen in the browser's own picker on the web, and in the system picker inside a kit dialog on iOS.
- An external link opens a new tab on the web and the system browser on iOS.
- The shadow is `boxShadow` on the web and the `shadow` props on iOS.
- The iOS status bar, the app icon and the splash screen are the app client design's.

**Shared screens** (the look of the three screens the app client design builds in `kit/src/screens/`; their data, their navigation and their exact state text are that design's)

| Screen | Title | Content, in order | Buttons |
|---|---|---|---|
| Sign in | "Sign in" | A `Banner` with the reason, when the last attempt failed; then the button. The `Header` shows the app name only. | "Continue with Google": the screen's one `primary`; busy label "Signing in…" |
| Account | "Account" | "Signed in as <email>" in `body`; then the two buttons in a `Stack`. The screen is for seeing who is signed in and signing out. | "Sign out" and "Sign out everywhere", both `secondary`: leaving is never the emphasised path, so the screen has no `primary`. Each confirming dialog's button repeats the label, as `danger`. A disabled reason sits under its button. |
| Web only (iOS) | the screen's own title | One sentence saying the screen is on the web. | "Back", `secondary` |

**`uiRules`** (`kit/eslint.js`, exported as `@simplegoapp/kit/eslint`)
- Is: an ESLint flat config of two blocks, built only from ESLint's core rules `no-restricted-syntax`, `no-restricted-globals` and `no-console`, so it needs no plugin. Its file patterns are relative to the package whose `eslint.config.js` spreads it; that config supplies the TypeScript parser.
- Inputs: the screen block covers `src/**/*.{ts,tsx}` outside `src/ui/`; the component block covers `src/ui/**/*.{ts,tsx}`. Neither covers `*.test.ts` or `*.test.tsx`.
- Does: each of these is an error.

  | Block | Error |
  |---|---|
  | Screen | A JSX attribute named `style`, or ending in `Style` |
  | Screen | A name imported from `react-native` other than `FlatList`, `SectionList` or `Platform`; a default or namespace import of it; any import of `react-native-web` or `react-native-svg` |
  | Screen | A lower-case JSX element (`<div>`); the attribute `horizontal` |
  | Component | A number other than 0, bare or quoted, written as the value of a style property named `margin…`, `padding…`, `gap`, `rowGap`, `columnGap`, `fontSize`, `lineHeight`, `fontWeight`, `border…Radius`, `border…Width`, `outlineWidth`, `outlineOffset`, `width`, `height`, `min…` or `max…` of those two, or `duration` |
  | Component | A `fontFamily` property; the attribute `allowFontScaling`; a `console` call; the globals `fetch`, `XMLHttpRequest`, `WebSocket`, `localStorage`, `sessionStorage` and `indexedDB` |
  | Both | A string or template that is a colour: `#` and 3, 4, 6 or 8 hex digits, or one starting `rgb(`, `rgba(`, `hsl(` or `hsla(` |
  | Both | The attribute `dangerouslySetInnerHTML` |

  The kit's own `eslint.config.js` spreads `uiRules`, so `kit/src/ui/` is held to the component block and `kit/src/gallery/` to the screen block; it turns the colour and number errors off for `src/ui/tokens.ts` alone.
- Fails: `eslint` exits non-zero, which fails the `lint` script.
- Bounds: syntax only; **What lint cannot catch** lists what passes it.
- Applies: the kit, and every app that spreads it (the app client design holds the starter to that).
- Tests: UI2.
- Sources: probe. ESLint 10.17.0 with typescript-eslint 8.77.0's parser reported each error above on fixture files, and passed `'#trip-12'`, `margin: 0`, `flex: 1`, `opacity: 0.5`, `width: '100%'` and values read from a tokens object.

**What lint cannot catch**

| Passes lint | Caught by |
|---|---|
| Kit components arranged badly: two competing actions, the key information last | The design lens, on the screen's design; the browser run's screenshots |
| A value passed through a variable or arithmetic before it reaches a style (`const pad = 13`) | `/code-review` on the code PR (rules.md:13), and the design lens reading the addendum's states |
| An app component with a wrong row, or a colour pair that is not in **Contrast pairs** | The design lens (bluebird.md:10 works out each pair); UI4 catches only a missing row |
| Real layout: wrapping at 320 px, 44 px boxes, sideways scroll | The browser run named under "How we'll know it works" |
| The Tab order across a whole screen; VoiceOver on a device | The UX lens on the design; the browser run; the first device run, which the app client design names |

**App components** (the rule, written into `kit/UI_STANDARD.md`)
- Is: how an app adds what the kit lacks. An app holds its own components in `src/ui/` of its client package, exported from `src/ui/index.ts`, and writes them into `UI_ADDENDUM.md` beside that package's `eslint.config.js`.
- Inputs: the addendum has a `## Components` table (columns Component, For, Interactive `yes` or `no`) and a `## Component states` table with the columns of this design's, each interactive component in the first cell of at least one row. It may add icons (a `## Icons` table, drawn with `createIcon`), banner words, and any colour pair its components use that **Contrast pairs** lacks, with the ratios.
- Does: an app component draws only from `useTokens()`, `useMotion()`, `useLayout()`, `useDragStyles()` and the kit's components, under `uiRules`' component block. It adds no token: a new colour, size or duration is a change to the kit. A component any app could use, or one that does a kit component's job, goes into the kit instead. A change to the kit is a framework change with its own design (rules.md:2), short when it adds one component, icon or token, and that design adds the entry to `kit/UI_STANDARD.md`.
- Fails: a literal colour or size fails lint (UI2); a component with no addendum row fails the app's `checkInventory` test (UI4); a generic component kept in an app, or a wrong row, is the design lens's to challenge (R1).
- Bounds: one directory and one file per app.
- Applies: every app that depends on the kit. The kit's own `src/ui/` follows the same rule against `kit/UI_STANDARD.md`.
- Tests: UI2, UI4, R1.
- Sources: None, because it is new.

**`checkInventory`** (`kit/src/standard-check.ts`, exported as `@simplegoapp/kit/standard-check`)
- Is: `checkInventory(markdown: string, exported: string[]): string[]`, the check behind UI3 that an app's test runs on its addendum.
- Inputs: `markdown`, the text of a standard or an addendum; `exported`, the names a `src/ui/index.ts` exports. It considers the names that start with a capital letter.
- Does: returns one sentence per problem, and `[]` for none: a considered name with no row in `## Components`; a row there that names no export; a row marked Interactive `yes` whose name is in no first cell of `## Component states`.
- Fails: a `markdown` with no `## Components` table returns the one problem `no Components table`. It never throws.
- Bounds: reads the two tables only; it cannot tell whether a row is true.
- Applies: the kit's UI3, and an app's own test over `UI_ADDENDUM.md`.
- Tests: UI3, UI4.
- Sources: None, because it is new.

**`kit/UI_STANDARD.md`**
- Is: the written standard, one Markdown file shipped in the package, so an app reads the copy that matches the kit it installed. Its sections, in order: `## Tokens` (the colour table, and one table of every other token by its dotted name and value), `## Contrast pairs`, `## Components` (Component, For, Interactive: one row per capitalised export, which is the 26 components and `UIProvider`; Interactive is `yes` for exactly the components named in **Component states**), `## Component states`, `## Overlays`, `## Drag looks`, `## Icons`, `## Layout`, `## Motion`, `## Accessibility`, `## Words`, `## Platform differences`, `## Shared screens`, `## The screen rule` (the errors of **`uiRules`** and **What lint cannot catch**), `## App components`, `## Peer packages` (the peer rows of "Infrastructure and dependencies").
- Inputs: this design's elements of the same names, whose tables and rules it repeats.
- Does: gives builders and the design lens one place to read the look. Its rule lists are held as follows: **Layout** by UI2 (styles, sideways scrolling), C1, C12 and the lenses; **Motion** by T5; **Accessibility** by T2 and C1-C14; **Words** by C4, C7, C9, C11 and C13, and the design lens for an app's own labels. `kit/CLAUDE.md` points to it and says what adding a component takes: the component, its rows here, its test, its place in the `Gallery`.
- Fails: a token, component, state row, icon or peer package in the code that the document does not match fails UI1, UI3 or UI5.
- Bounds: one file.
- Applies: every app on the kit.
- Tests: UI1, UI3, UI5.
- Sources: None, because it is new.

**The design lens block** (appended to `plugins/standard/skills/system-design/lenses/bluebird.md`)
- Is: these lines.

  ```
  ## UI standard
  - Apply in simplegoapp and in a repo that depends on `@simplegoapp/kit`.
  - The standard is `kit/UI_STANDARD.md` in simplegoapp; in an app, `UI_STANDARD.md` inside the installed `@simplegoapp/kit`, with the app's `UI_ADDENDUM.md`. It is the established look.
  - The standard cannot be read because the kit is not installed → `unspecified`.
  - A screen built from anything but the kit's components and the addendum's, or with a one-off style → `flaw`.
  - A colour, type size, spacing, radius or duration outside the tokens → `flaw`.
  - A new kit component, token, icon or state with no entry added to `kit/UI_STANDARD.md` → `flaw`.
  - An app component with no row in `UI_ADDENDUM.md`, or an interactive one with no states row → `flaw`.
  - An app component that does a kit component's job, or that any app could use → `defend`: name the kit component or the kit change.
  ```
- Inputs: the design under review and the standard.
- Does: holds every design that adds or changes a screen to the standard before code exists; UI2 holds the code after.
- Fails: a design that breaks a line gets that line's challenge.
- Bounds: 9 non-empty lines; the lens grows from 14 to 23, within the cap of 40 (plugins/standard/standard_test.go:30, :414-415). The contract's rule on `## <Language>` blocks (plugins/standard/skills/system-design/lenses/_challenge.md:13) does not switch this block off: its first line says when it applies.
- Applies: every repository with the standard plugin.
- Tests: R1.
- Sources: plugins/standard/skills/system-design/lenses/bluebird.md:1-14.

**The `kit` job** (in `.github/workflows/ci.yml`)
- Is: a third job beside `verify` and `plugin`: `runs-on: ubuntu-latest`, `timeout-minutes: 10`, `permissions: contents: read`.
- Inputs: the triggers ci.yml already has (:2-7). No secret and no service.
- Does: `actions/checkout@v6`; `actions/setup-node@v6` with `node-version: 24`, as `plugin` does (:26-28); `npm install --global pnpm@12.30.1`; then `make check-kit`, as `verify` runs `make check-api` (:20).
- Fails: any step failing fails the job, as a failed `verify` does. **`check-kit`**'s Fails says how its lines fail.
- Bounds: the `timeout-minutes` of Is, a chosen cap. On its own machine the probe's cold install brought 824 packages (577 MB of `node_modules`) and its three-test jest run under both presets took 8 s; the full suite's time on a runner is first known from the PR's run.
- Applies: every push to `main` and every pull request that ci.yml runs for.
- Tests: J1.
- Sources: .github/workflows/ci.yml:2-30. Node 24 is within Expo's range (`"node": "^22.13.0 || ^24.3.0 || ^26.0.0 || >=27.0.0"`, `package.json` in the `sdk` tarball). pnpm 12.30.1 is the registry's latest, published 2026-12-17 (`dist-tags.latest` and `time` in https://registry.npmjs.org/pnpm, read 2026-12-25). pnpm runs the version `packageManager` names whichever pnpm starts it (probe: `npx pnpm@12.29.0 install` ran as 12.30.1).

**`check-kit`** (in `Makefile`)
- Is: a fourth phony target, named on the `.PHONY` line beside `api`, `check-api` and `test` (Makefile:1). Its recipe is four lines: `pnpm install --frozen-lockfile`, `pnpm --filter @simplegoapp/kit run typecheck`, `pnpm --filter @simplegoapp/kit run lint` and `pnpm --filter @simplegoapp/kit run test`, the scripts of **The package**.
- Inputs: None, because it reads no variable and takes no argument. It expects Node and `pnpm` on the path; **the `kit` job** installs both before it calls the target.
- Does: runs the four lines in that order from the repository root; `make` stops at the first that fails.
- Fails: a failing line ends `make` with a non-zero status, and nothing is retried. A lockfile that does not match a `package.json` fails the first line, and so does a dependency with an install script that `allowBuilds` does not name ("Security"). With no `pnpm` on the path the first line fails.
- Bounds: None, because it sets no limit of its own; in CI the job's timeout bounds it.
- Applies: the `kit` job, and a developer's machine before a push, as `check-api` serves both (Makefile:6-7, .github/workflows/ci.yml:20). It is no prerequisite of `test`, so `make test` stays Go-only and needs no Node.
- Tests: J1.
- Sources: Makefile:1-10; .github/workflows/ci.yml:20.

## API contract

None: the design adds no HTTP endpoint and changes nothing in `api/v1/openapi.yml`. The contract apps build against is the package's exported surface, specified under "Fit with existing features" (**Package surface**, **Components**).

## Data model and migrations

None: no table, column or index. The kit's `ui` part keeps nothing between renders but one toast, the scheme, the window width and the reduced-motion answer, all in memory.

## Scaling

- **Requests, rows and payloads: none.** The `ui` part makes no network call and stores nothing; lint forbids `fetch` and browser storage in `src/ui/` (**`uiRules`**).
- **Size.** 19 colours in two schemes, 26 components, 20 icons, one document. Each is a table row that UI1 and UI3 check, so growth shows as a row in a design.
- **Cost of a render.** `useTokens()` re-renders its callers when the device's scheme changes. `useLayout()` re-renders its callers on each window resize event; in the kit those are `Screen` and `Columns`.
- **What grows with data, and what breaks first.** `ChoiceDialog` draws one row per option, and `Columns` and `Stack` draw every child; none is virtualised. They are meant for tens of items. thetraveler's first use is a trip's days, 8 for the acceptance trip the owner set: "a Colorado trip from Christmas to New Year" (owner, 2026-12-04), read here as 25 December to 1 January inclusive, 7 days of December and 1 of January. At ten times that nothing fails; a dialog of several hundred options opens slowly (not measured: no app exists to measure in). A long data list belongs in a `FlatList` inside a `Screen` with `scroll={false}`, which the screen rule allows.
- **Timers and memory.** At most one toast and one timer exist; a burst of `show` calls leaves the last.
- **CI.** One more job per CI run, held to the timeout **the `kit` job** sets, at $0 while the repository is public ("Infrastructure and dependencies"). Ten times the pull requests cost the same.
- **Bundle bytes.** Not measured, for the same reason. The kit adds no package to a web build beyond what an Expo Router app already ships (`react-native-web`, `expo-router`, `react-native-safe-area-context`; `template` `package.json`). The app client design's web export is the first place the bytes can be read.

## Infrastructure and dependencies

No service, queue, bucket, database, secret or config key.

| Package | Version | Kind | Version from |
|---|---|---|---|
| `expo` | 58.1.5 | peer | `sdk` (the tarball's own version) |
| `react`, `react-dom` | 19.3.0 | peer | `sdk` :103-104 |
| `react-native` | 0.88.2 | peer | `sdk` :105 |
| `react-native-web` | ~0.21.4 | peer | `sdk` :106 |
| `expo-router` | ~58.1.2 | peer | `sdk` :79 |
| `react-native-safe-area-context` | ~5.11.1 | peer | `sdk` :114 |
| `react-native-svg` | 15.16.0 | peer | `sdk` :115 |
| `@react-native-community/datetimepicker` | 9.2.1 | peer | `sdk` :8 |
| `jest-expo` | ~58.0.18 | dev | `sdk` :101 |
| `jest`, `@types/jest` | 30.5.2, 30.0.0 | dev | `jest-expo` 58.0.18 accepts `^29.0.0 \|\| ^30.0.0` (registry) |
| `@react-native/jest-preset` | 0.88.2 | dev | `jest-expo`'s peer `^0.88.2` (registry) |
| `@testing-library/react-native`, `test-renderer` | 14.1.1, 1.3.4 | dev | registry latest; its peers are `react >=19.0.0` and `test-renderer ^1.0.0` |
| `@testing-library/react`, `@testing-library/dom` | 16.3.3, 10.4.2 | dev | registry latest; the web preset's tests query the DOM |
| `typescript`, `@types/react` | ~6.0.3, ~19.3.0 | dev | `template` `package.json` |
| `eslint` | 10.17.0 | dev | registry latest |
| `typescript-eslint` | 8.77.0 | dev | registry latest; its peer is `typescript >=4.8.4 <6.1.0`, which rules out TypeScript 7.1.2, the registry's latest |

- Each peer is a dev dependency too, at the same version, so the kit's tests run. `pnpm-lock.yaml` fixes every version exactly, the transitive ones included. Registry facts are from `https://registry.npmjs.org/<package>`, read 2026-12-25.
- The native peers are in App Store Expo Go for SDK 58: `expo-go` lists `@react-native-community/datetimepicker` 9.2.1 (:18), `expo-router` (:71), `react` (:90), `react-native` (:91), `react-native-safe-area-context` (:97) and `react-native-svg` (:99). `react-dom` and `react-native-web` are web-only and hold no native code.
- When Expo Go moves to a new SDK, the peer rows move with it, in the SDK upgrade that the app client design's rule opens.
- Tools: Node and pnpm, at the versions **the `kit` job** installs; its Sources say where each version comes from.
- Cost: $0 a month. Standard GitHub-hosted runners are free in public repositories (https://raw.githubusercontent.com/github/docs/main/content/billing/concepts/product-billing/github-actions.md:127-129, read 2026-12-25), and this repository is public (`gh api repos/aghchan/simplegoapp` answered `"private": false` on 2026-12-25). Were it made private, each run would draw at most **the `kit` job**'s timeout from the account's allowance; the Actions budget is $0 (owner), so runs would stop at the allowance and never bill.
- The npm registry is read without an account, once for each package of a cold install (the count is in **the `kit` job**'s Bounds). Its limits on anonymous installs are not verified: no published figure was read; npm's registry policy pages would verify it. A refused install fails the job and is re-run.
- Nothing to switch off on rollback: the job leaves with the revert.

## Security

- **Callers.** None: no route, message or job. The `kit` job runs on GitHub's runner with a read-only token and no secret.
- **Inputs.** Props, from the app's own code and from data it passes on.
  - Text is drawn as text. The kit never parses HTML, and lint forbids `dangerouslySetInnerHTML` in screens and components (**`uiRules`**).
  - `LinkButton` is the only component that navigates. An internal `href` must be an app path, and an external one must be https; a `javascript:`, `data:` or other scheme never becomes a link, and an external link carries `noopener noreferrer`, so the opened site learns neither the app's window nor the address of the screen it came from (**Components**, `LinkButton`).
  - `DateField` and `TimeField` accept one string form and throw on any other.
  - `createIcon` accepts seven tag names and draws geometry only; it has no way to carry script or a link.
- **Secrets.** None added, none read.
- **Personal data.** The `ui` part stores none, logs none (`console` is a lint error in `src/ui/`) and sends none (`fetch` and its relatives are lint errors there). A toast's message and a field's value live in memory until they leave the screen.
- **Supply chain.** Installs use `--frozen-lockfile`. pnpm 12 runs no dependency's install script unless `pnpm-workspace.yaml` allows it, and fails the install on one it was not told about (probe: `ERR_PNPM_IGNORED_BUILDS` for `@parcel/watcher@2.6.0`, a dependency of jest). The workspace sets `allowBuilds: { '@parcel/watcher': false }`; jest ran in the probe with that script denied. A new dependency that wants to run a script therefore stops CI until a person decides.
- **The web page's policy.** The kit loads no font, image or script, from its own origin or another, and adds no `<style>` element of its own. What `react-native-web` injects is for the web-serving design's content security policy to allow.
- **Licence.** The icon shapes are Lucide's; `kit/src/ui/icons.LICENSE` carries the notice their licence requires (**Icons**).

## Failure and rollback

- **No run-time dependency can be down.** The kit fetches nothing: the font is the system's and the icons are in the source.
- **The scheme is unknown:** light (`useTokens()`).
- **The reduced-motion answer is late, or never comes:** no motion (`useMotion()`).
- **A programming error** (no `UIProvider`, an empty required label, a malformed date string, too many segments): the component throws the message **Components** gives, in development and in production alike. The app's error boundary, which the app client design owns, decides what the person sees; C1, C5, C6, C9 and C10 hold the messages.
- **Bad data in an external link:** the label is drawn as text and nothing is opened (C6).
- **A peer package is missing in an app:** the app's install warns and its bundle fails to build; nothing reaches a person.
- **Expo Go moves to SDK 59:** the iPhone path stops until the peers move, and the web app keeps working; the rule and its automation are the app client design's.
- **The registry or GitHub is down:** the job fails and is re-run. Nothing deployed depends on the job.
- **A bad release.** The code PR is reverted: no data, schema or config exists to undo. An app pins the kit by commit ("Decisions"), so it is unaffected until it moves its pin, and goes back by restoring the old one. Reverting the lens block also raises `plugin.json`'s version again, for the reason its row in **What exists, and what changes** gives. No test runs a revert: it is `git revert`, with nothing of the design's own to exercise.

## How we'll know it works

All are committed in the code PR. Kit tests are jest under both presets (`jest-expo/ios` with `@testing-library/react-native`, `jest-expo/web` with `@testing-library/react`) unless a line names one. Each test is seen to fail once with its behaviour removed before it is trusted.

**Tokens and the document**
- T1. Every `color` value is `#` and 6 or 8 hex digits; `tokens.light` and `tokens.dark` have the same keys; every value outside `color` and `shadow.overlay.opacity` is equal in both.
- T2. Every pair in `kit/UI_STANDARD.md`'s contrast table is recomputed from `tokens`, unrounded, and meets its floor in both schemes; the scrim pair is computed after blending. A copy of the tokens with light `muted` set to `#8A939E` (3.11 on `bg`) fails it.
- T3. `useTokens()` returns `tokens.dark` for `'dark'`, `tokens.light` for `'light'`, `null` and `undefined`, and re-renders when the mocked scheme changes.
- T4. `useLayout().wide` is false at 639 and true at 640.
- T5. `useMotion()` is all zeros before the mocked query answers and while it answers true, the token values when it answers false, flips on a `reduceMotionChanged` event, and stays zero when the query rejects.
- UI1. Flattened to dotted names, `tokens.light` and `tokens.dark` equal the document's token tables, name for name and value for value. A fixture document with `primary`'s light value changed fails, and so does a fixture token the document lacks.
- UI3. `checkInventory` over the document and the kit's exports returns `[]`; the document's icon table names exactly the keys of `icons.ts`. A fixture export with no row, a fixture row with no export, and a fixture interactive row with no states row each return one problem.
- UI4. `checkInventory` over a fixture addendum and fixture exports: a full addendum returns `[]`; a missing row, a missing states row and a text with no Components table each return their problem.
- UI5. `kit/package.json` has no `dependencies`, and its `peerDependencies` are exactly the document's `## Peer packages` rows, name and version.

**Lint**
- UI2. ESLint with `uiRules` over fixture files placed under `src/` and `src/ui/`: one fixture per row of **`uiRules`**' table fails with that row's error and no other. A screen built from kit components with a `FlatList`, and a component styled only from `useTokens()` with `margin: 0`, `flex: 1`, `opacity: 0.5`, `width: '100%'` and the string `'#trip-12'`, both pass. `kit/src/ui/tokens.ts` passes only with the kit's own override.

**Components**, each against its **Components** row; C16 covers the looks
- C1. `Screen`: one level-1 heading with the title; the web document title is `<title> — <appName>` and follows a changed title; focus is on the title after the screen gains focus; an empty title, an empty `appName`, and `Screen` outside `UIProvider` each throw their message.
- C2. `Header` at `/trips/12` with links `/` and `/trips`: `/trips` has `aria-current="true"` and the Current look, `/` has neither; at `/trips` it has `aria-current="page"`; the app name is not a link.
- C3. `Text` draws each variant's size and line height from `tokens`; `Heading` has level 2; an `Icon` with no label is hidden from the accessibility tree and one with a label is an image of that name; every `IconName` renders; `createIcon` with tag `script` throws.
- C4. `Button`: Enter and Space call `onPress` on the web; disabled, it cannot take focus, a press calls nothing, and its reason is the element `aria-describedby` names; busy, it shows `busyLabel`, keeps focus, and a press calls nothing.
- C5. `IconButton` and `DragHandle` are named by `label`, throw on an empty or blank one, and call `onPress` on a press and on Enter.
- C6. `LinkButton`: `/trips` renders an `<a href="/trips">` on the web; `trips`, `//evil.example` and `https://x.example` without `external` throw; `https://x.example` with `external` has `target="_blank"`, `rel="noopener noreferrer"` and a name ending ", opens in the browser" on the web, and calls `Linking.openURL` on iOS; `javascript:alert(1)` and `http://x.example` with `external` render text and no link; with `onPress` it is a button.
- C7. `TextField`: the label names the input; with `error` the line reads `Error: <error>` and the input has `aria-invalid`; Enter calls `onSubmit`. `TextArea`: Enter does not; `rows` 1 and 20 draw as 2 and 8.
- C8. `Select` and `ChoiceDialog` on the web: ArrowDown on the field opens the dialog with focus on the chosen option; ArrowDown, End and Home move focus and stop at the ends; Enter calls `onChange` once with the focused option and closes; Escape, "Cancel" and the scrim close with no call; the chosen option has `aria-selected` and the `check` icon; duplicate values throw; an unknown `value` shows the placeholder; no options shows "Nothing to choose." On iOS a press opens it and a press on an option chooses.
- C9. `DateField` and `TimeField`. Web: the input has the type, `min`, `max` and `required`, and a change event calls `onChange` with its value. iOS: a press opens the dialog; "Done" calls `onChange` with the picked value; "Cancel" calls nothing; "Clear" calls `onChange('')` and is absent with `required`. Both: `2026-02-30`, `25:00` and `12/25/2026` throw the message for the prop they were passed as. With the process time zone `America/Denver`, `2027-03-14` and `2026-11-01` (days its clocks change) go into the iOS picker and come back unchanged.
- C10. `SegmentedControl` on the web: a `radiogroup` named by `label`; ArrowRight chooses the next segment and wraps from the last; only the chosen segment is in the Tab order; 1 and 5 options, and a `value` that is no option, throw.
- C11. `Card` has no button role. `ListRow` with `href` is a link with the `chevronRight` icon, and with `onPress` a button. `Banner` has `role="status"` and text starting with its word.
- C12. `Stack` and `Row` put the given gap between children. `Columns` at 1000 px is a row inside a `region` named by `label` with `tabIndex=0`; at 500 px it is a column with no region and no `tabIndex`.
- C13. `ConfirmDialog`: opens with focus on "Cancel" and a dialog named by its title; Escape, "Cancel" and the scrim each call `onCancel` once and never `onConfirm`; the confirming button calls `onConfirm` once; with `busy`, the button shows `busyLabel` and a second press, Escape and the scrim call nothing; with `error`, the line reads `Error: <error>` and the buttons work; with `danger` the button is the danger variant.
- C14. Toast, with fake timers: a `done` toast has `role="status"` and is gone 5000 ms plus `motion.exit` later; with the pointer over it, it is still there, and it leaves after the pointer does; a `done` toast with an action, and a `failed` one (`role="alert"`), are still there after 60 s and leave on "Dismiss"; a second `show` replaces the first, whose action can no longer be pressed; `useToast` outside `UIProvider` throws.
- C15. `EmptyState` draws its action as a secondary button; `ErrorState` has `role="alert"`; `LoadingState` has `role="status"`, is named by its label, and draws 3 blocks by default, 1 for `rows={0}` and 10 for `rows={50}`.
- C16. For every row of **Component states**, in light and in dark, the rendered style of each state equals the row's tokens.
- C17. `useDragStyles()` returns the four **Drag looks**, in light and in dark.
- G1. `Gallery` renders in light and in dark with no thrown error and no `console.error`, and its file passes the screen block of `uiRules`.

**The standard and the repository**
- R1. `go test ./plugins/...`: `bluebird.md` has a `## UI standard` heading whose block names `kit/UI_STANDARD.md`, `UI_ADDENDUM.md` and `@simplegoapp/kit`, and every lens stays within the line cap (the existing `TestLensStyle`).
- V1. A root Go test: `kit/go.mod` exists and declares `module github.com/aghchan/simplegoapp/kit`.
- J1. The `kit` job passes on the code PR, and `verify` and `plugin` pass unchanged.

**Evidence a reviewer sees.** The `kit` job's log: the type-check, the lint run, and jest's list of passed tests per preset. The document's tables in the PR diff, to read against **Tokens**, **Contrast pairs** and **Component states** here.

**Not proved by this PR, and where it is.** jsdom has no layout and no test here runs on a device, so three things are unproved until an app exists: that no screen scrolls sideways at 320 px, that every button and link box is at least 44 × 44 px, and how the components look. The app client design's web end-to-end job must run them on the `Gallery` and on its own screens, at 320 × 640 (the narrow width **Tokens** works from) and 1280 × 800 (a wide window that holds four 280 px columns), in light and dark: `document.documentElement.scrollWidth` no greater than the window's width, every button and link box at least 44 × 44, the Tab order, and screenshots kept as the job's artifact. Until that job exists, C16's style assertions (`size.target` as each control's minimum height) are the only evidence of size.

## Approaches

1. **The kit draws its own components from tokens, with a written standard, lint and a lens block.** Picked: the inventory stays small enough for a test to hold the document equal to the code, every colour pair is computed, and a screen cannot style itself.
2. **A component library** (React Native Paper, Tamagui or gluestack-ui), themed with the tokens. It brings more components, among them menus and pickers. Its look, states, keyboard behaviour and native dependencies are its own: each would have to be checked against Expo Go's set at every SDK, and its inventory is too large to write down row by row. Not evaluated beyond that; rejected within the owner's ruling that the look is one written standard.
3. **Token-checked styles in screens** (utility classes, or `StyleSheet` fed by tokens, with lint on the values). Fewer components to build. Each screen would then decide its own states, focus, names and words, which is the inconsistency the ruling is against.

## Delivery

- §1: one code PR, with a `Design:` line for this file. It ships the root workspace files; `kit/` (`package.json`, `go.mod`, the configs, `CLAUDE.md`, `UI_STANDARD.md`, `eslint.js`, `src/index.ts`, `src/ui/`, `src/standard-check.ts`, `src/gallery/`, the tests and their fixtures); the `kit` job and `make check-kit`; the lens block with R1, the plugin version, and the coverage lines of `doc.go` and `plugins/CLAUDE.md`; V1; and the root `CLAUDE.md` lines.
- It needs nothing merged first, and nothing in it depends on the app sessions design.
- After it, in their own designs: the app client design (which needs §1 merged) and thetraveler's client design (which writes the first `UI_ADDENDUM.md`).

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
- The standard lives in the kit as `kit/UI_STANDARD.md` **(designer's call)**. Why: it travels at the same commit as the tokens it describes, and UI1 and UI3 compare the two inside one package. Over: the standard plugin, which syncs per account and so could show an app on an older kit a newer standard. Accepts: in an app the lens can read it only once the kit is installed, and says `unspecified` otherwise.
- ESLint enforces the rule, in two blocks: screens may not style, and components may style only from tokens **(designer's call)**. Why: a rule that fails CI holds where review by eye drifts, and an app's own components need to draw, which the draft's single screen rule would forbid. Over: one rule for everything, which leaves an app no place for a day column. Accepts: lint is syntax only (**What lint cannot catch**).
- An app keeps its own components in `src/ui/`, written into `UI_ADDENDUM.md`; anything generic goes into the kit through a framework design **(designer's call)**. Why: thetraveler needs a day column, a stop card and a travel line at once, and a framework design for each app-only piece would put every app's needs into the kit. Over: the draft's rule that every new component goes into the kit, which makes the kit a union of all apps. Accepts: whether a component is generic is a judgment the design lens makes, not a test.
- An app adds no token **(designer's call)**. Why: one token set is what makes two apps look alike, and T2 can only vouch for pairs it knows. Over: per-app token files, which let each app drift. Accepts: an app that needs a new colour waits for a kit change.
- A dialog's panel is `bg` with a 1 px `border` and the overlay shadow, over a `scrim` of 60% (light) and 70% (dark) **(designer's call)**. Why: every text pair on `bg` is already in **Contrast pairs**, and the panel's edge reaches 4.95 and 4.30 against the scrimmed page. Over: a `surface` panel, whose light fill is 1.09 from `bg` and adds a pair for every control inside it. Accepts: one new colour token.
- The current header link is `text`, weight `strong`, not underlined, with `aria-current` **(designer's call)**. Why: it differs from the other links by weight and underline as well as colour. Over: a coloured bar under the link, which is colour and position only and needs a new pair. Accepts: the current link looks like plain strong text and is still a link.
- Only overlays and dragging animate, with durations from tokens that are zero under reduced motion **(designer's call)**. Why: these are the two places where motion says where something came from or went. Over: transitions on hover and press, which add a duration to every state row and nothing a person needs. Accepts: state changes are abrupt.
- One breakpoint at 640 px; columns stack below it; only a `Columns` region in a wide window scrolls sideways **(designer's call)**. Why: the working is in **Tokens**, and the web app at phone width is the phone's fallback, so nothing may depend on sideways scrolling there. Over: a snapping horizontal board on the phone, which hides columns off-screen and fights the browser's back gesture. Accepts: a long board is a long page on a phone unless its design shows one column at a time.
- `Select` opens a list the kit draws in a dialog, on both platforms **(designer's call)**. Why: in Chrome a closed `<select>` changes value and fires `change` on each arrow key (a second probe, 2026-12-25: headless Chrome for Testing 158.0.8127.88 on Linux; ArrowDown, ArrowDown, ArrowUp on a focused three-option `<select>` gave the second, third and second values, with a `change` event each time), so a select wired to "move this stop" would move it at every key press; the kit's list chooses only on Enter, and the same list opens from a `DragHandle`. Chromium's code does this on every system but macOS, where the arrow keys open the list (https://raw.githubusercontent.com/chromium/chromium/main/third_party/blink/renderer/core/html/forms/select_type.cc:386-390 and :406-426, read 2026-12-25). Firefox and Safari are not verified; the same probe run in each would verify them. Over: the browser's `<select>`, which is less code and has that fault in Chrome at least. Accepts: in a wide window the list opens centred, not under the field, and has no type-ahead.
- Dates and times use the platform's picker: the browser's input on the web, the system picker in a kit dialog on iOS **(designer's call)**. Why: a calendar and a clock with locale, keyboard and screen-reader support are more than the kit should draw, and both pickers exist without a module outside Expo Go's set. Over: a typed text field, which needs no picker and is poor on a phone. Accepts: the open picker has the platform's look, and the two platforms differ.
- Icons are a closed set of 20, with shapes copied from Lucide and drawn by the kit **(designer's call)**. Why: the kit then has no run-time dependency for icons, and the web needs no SVG library at all. Over: depending on `lucide-react-native`, whose per-icon files are `.mjs` that jest-expo 58's transform (`\.[jt]sx?$`) does not compile (probe: both presets failed to load `lucide-react-native/icons/plus`); and `@expo/vector-icons`, which Expo's own guide says "will be deprecated and is not recommended" (https://raw.githubusercontent.com/expo/expo/sdk-58/docs/pages/guides/icons.mdx:12, read 2026-12-25). Accepts: a new kit icon is copied by hand, with the licence file kept.
- The web draws icons as plain `<svg>` elements and iOS with `react-native-svg` **(designer's call)**. Why: `react-native-svg` 15.16.0's web code imports `@react-native/assets-registry/registry`, a package React Native 0.88.2 no longer installs (probe: the web preset failed on that import). Over: adding that package as a dependency to satisfy an import the kit does not need. Accepts: two short icon files, one per platform.
- `SegmentedControl` is a radio group of 2 to 4 **(designer's call)**. Why: it chooses a value, whether that value is a view or a filter, and four is the most whose segments keep the width `SegmentedControl`'s Bounds works out for the narrowest window. Over: tabs, which also need a panel tied to each tab. Accepts: a screen with five views uses a `Select`.
- A `done` toast with no action leaves after `time.toast`; one with an action, and every failure, stays until dismissed; one toast shows at a time **(designer's call)**. Why: a message that disappears must not be the only place its news is, and an "Undo" that vanishes cannot be reached by keyboard in time. Over: every toast timing out, which is the common pattern and fails both. Accepts: an unread failure stays on screen.
- `Card` is not pressable **(designer's call)**. Why: a pressable card with a button inside is a control inside a control, which assistive technology cannot operate. Over: a pressable variant with a rule against controls inside, which nothing would enforce. Accepts: opening a card's subject takes a link or a button in it.
- A disabled button is not focusable and shows its reason under it; a busy one keeps focus **(designer's call)**. Why: under the button the reason has the full width at 320 px, and a button that turned unfocusable when pressed would drop the keyboard's place. Over: the draft's reason beside the button, which has no room at 320 px. Accepts: disabled and busy share one look and differ in focus.
- `Screen` draws the title itself **(designer's call)**. Why: one title per screen, equal to the document title and focused after navigation, then holds by construction. Over: the draft's separate `Heading` child, which a screen can omit or repeat. Accepts: nothing can sit on the title's row.
- A component throws on a programming error, in production too **(designer's call)**. Why: a control with no name or a field holding a malformed date is wrong on screen, and a silent fallback would let the person save over good data. Over: a fallback with a warning, which hides the fault. Accepts: bad data reaching `DateField` ends in the app's error boundary.
- The overlay keeps its 1 px `border` in both schemes, and the light scheme adds the shadow **(designer's call)**. Why: a toast is `surface` on `bg`, 1.09 apart in light, so the border is what bounds it. Over: the draft's shadow in light and outline in dark only, which leaves a light toast with a shadow as its only edge. Accepts: light overlays carry both a line and a shadow.
- The workspace is at the repository root, and `kit/` has its own `go.mod` **(designer's call)**. Why: the app client design adds `client/` to the same workspace, and the nested module keeps kit files out of the Go module that apps download, as `basetobase/` already does. Over: a workspace inside `kit/`, which `client/` could not join. Accepts: three small Node files at the root.
- Versions are SDK 58's pins for what the SDK pins and the registry's newest compatible release for the tools, fixed by the lockfile **(designer's call)**. Why: App Store Expo Go runs exactly one SDK (Expo Go "only supports the latest SDK version and previous versions are no longer supported", https://raw.githubusercontent.com/expo/expo/sdk-58/docs/pages/workflow/upgrading-expo-sdk-walkthrough.mdx:13, read 2026-12-25), and the Gold Coast lens refuses a floating version (plugins/standard/skills/system-design/lenses/gold-coast.md:7). Over: Expo's `~` ranges with no lockfile, which let an untested patch in. Accepts: every upgrade is a PR.
- CI installs pnpm with `npm install --global` **(designer's call)**. Why: it needs no third-party action, and pnpm then runs the version `packageManager` names. Over: Corepack, which Node stops shipping from v25 (https://raw.githubusercontent.com/nodejs/node/v24.x/doc/api/corepack.md, "Corepack will no longer be distributed starting with Node.js v25", read 2026-12-25). Accepts: the pnpm version is written in the workflow and in `package.json`.
- The `Gallery` ships in the kit **(designer's call)**. Why: consistency is judged by eye in the end, and one screen holding every component and state gives the lens, the owner and the browser run a single thing to look at; it is also the fixture that proves a screen can be built under the screen rule. Over: screenshots of each app's screens only, which show a component in whichever states that app happens to reach. Accepts: one more file to keep in step, which G1 does.
- This PR runs no browser and no device **(designer's call)**. Why: both need a built app, and the first one is the app client design's starter. Over: a small Expo app inside `kit/` only to host the `Gallery`, which would duplicate the starter's export and Playwright setup. Accepts: layout at 320 px and the look itself stay unproved until that design's job runs.
- `checkInventory` is exported for apps **(designer's call)**. Why: it is the function UI3 already needs, and an app's addendum then fails a test when a component has no row. Over: leaving addenda to the lens alone, which reads designs, not code. Accepts: one more exported entry point.

## Left to the builder

- Props beyond **Package surface** (`testID`, `autoFocus`, keyboard type), where they change no state, name or word the standard fixes.
- The files inside `kit/src/ui/`, and how the platform files are split.
- Padding inside a control, from the spacing scale, where **Components** fixes no number.
- How an overlay's opacity and shift are animated (React Native's `Animated` or another core API), given the durations and curves of **Tokens**.
- The exact ESLint selectors, given UI2's fixtures.
- How C16 puts a component into its hover and pressed states under each preset.
- The arrangement of the `Gallery`, and the wording of `kit/CLAUDE.md` and of the prose in `kit/UI_STANDARD.md` around this design's tables.

## Design review

Panel: BLD, GOAL, QLT, SCL, INF, SEC, FUN, UX, DSN. Why: a full design that sets the building blocks of every screen and the look of the three shared screens, so every lens sits, Magic Carpet and Bluebird included.
