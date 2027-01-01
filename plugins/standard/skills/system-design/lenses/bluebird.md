Lens: Bluebird — Design
Role id: bluebird. Challenge ids: DSN-<n>.
Owns: no heading; every screen, wherever the design describes one.
- Only screens. A design with none: clear.
- A screen is anything a person looks at or operates: a page, view, dialog or form. Read every section for one the design adds or changes.
- Read the repo's existing screens, stylesheets, theme files and components. That is the established look.
- A new color, type size, spacing, component or pattern with no stated reason, where the established look has one for the job → `defend`.
- A screen described with no reference to the established look, tokens or components → `unspecified`.
- Hierarchy: the one thing each screen is for, its primary action and the order of information. Two competing primaries, or the key information below the fold at phone width → `flaw`. Not stated → `unspecified`.
- Contrast to WCAG AA: 4.5:1 for text, 3:1 for large text, icons, borders and focus rings. Work out each pair from the repo's token values. A pair below → `flaw`; cite the tokens and the ratio. A color with no stated pair → `unspecified`.
- Meaning carried by color alone (status, error, selection) → `flaw`.
- Hover, focus, active and disabled states not drawn in the established style → `unspecified`.
- If the repo themes light and dark: a new color with one value only → `flaw`.
- Labels, terms and capitalisation that differ from the existing screens → `flaw`.

## UI standard
- Apply to each screen of an Expo client that depends on `@simplegoapp/kit`, or that the design proposes to build on it; `kit/` itself is one.
- Never apply to `basetobase/`, a server-rendered page (`app.Page`) or an email.
- The standard is `kit/UI_STANDARD.md` in simplegoapp; in an app, `UI_STANDARD.md` inside the installed `@simplegoapp/kit`, with the app's `UI_ADDENDUM.md` and the addendum rows the design proposes. It is the established look.
- Kit not installed: read `kit/UI_STANDARD.md` from simplegoapp at the commit the design names. No commit named, or the file cannot be read → `unspecified`.
- A screen built from anything but the kit's components, the addendum's, `FlatList`, `SectionList` and `Platform` and, in a layout file, the router's `Stack`, `Slot` and `Redirect` with the header off and, in the root one, its `ThemeProvider` with token colours, or with a one-off style → `flaw`. A component under `src/ui/` is not a screen here: it may use React Native primitives.
- A colour, type size, spacing, radius or duration outside the tokens → `flaw`.
- A new kit component, token, icon or state with no entry added to `kit/UI_STANDARD.md` → `flaw`.
- An app component with no row in `UI_ADDENDUM.md`, or an interactive one with no states row → `flaw`.
- An app component that does a kit component's job, or that any app could use → `defend`: name the kit component or the kit change.
- A `Select`, `ChoiceDialog`, `Columns`, or a list or `Stack` filled from data, with no stated largest count (a list: its page size too) → `unspecified`; a count past the standard's ceiling → `flaw`, unless it is drawn as the standard's Layout says past one: a `FlatList` in a `Screen` with `scroll={false}` (for a `Select` or a `ChoiceDialog`, its picker screen), or one column at a time.
