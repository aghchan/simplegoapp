# The UI standard

How every screen built on `@simplegoapp/kit` looks and behaves, on the web and on a phone; this copy matches the kit it is installed with.

## Tokens

Every colour, size, duration and easing a screen uses is one of these. A component reads them with `useTokens()`, and nothing else writes a value.

These differ between light and dark:

| Token | Light | Dark |
|---|---|---|
| `color.bg` | `#FFFFFF` | `#0F1115` |
| `color.surface` | `#F4F5F7` | `#1A1D23` |
| `color.surfaceHover` | `#E9ECF0` | `#252932` |
| `color.text` | `#1A1D21` | `#E8EAED` |
| `color.muted` | `#555E69` | `#A7AFB9` |
| `color.border` | `#7B848F` | `#6B7480` |
| `color.primary` | `#1D5BC9` | `#8AB4FF` |
| `color.primaryHover` | `#174AA6` | `#A9C8FF` |
| `color.primaryPressed` | `#123B85` | `#C6DAFF` |
| `color.onPrimary` | `#FFFFFF` | `#0F1115` |
| `color.danger` | `#B42318` | `#FF8F85` |
| `color.dangerHover` | `#8F1C13` | `#FFB0A8` |
| `color.onDanger` | `#FFFFFF` | `#0F1115` |
| `color.focus` | `#1D5BC9` | `#8AB4FF` |
| `color.bannerBg` | `#FFF3CD` | `#3B2F00` |
| `color.bannerText` | `#5C4400` | `#FFE08A` |
| `color.disabledBg` | `#E4E7EB` | `#2A2E35` |
| `color.disabledText` | `#5E6772` | `#A7AFB9` |
| `color.scrim` | `#0F111599` | `#000000B3` |
| `shadow.overlay.opacity` | `0.18` | `0` |

These are the same in both:

| Token | Value |
|---|---|
| `type.caption.fontSize` | `13` |
| `type.caption.lineHeight` | `18` |
| `type.label.fontSize` | `14` |
| `type.label.lineHeight` | `20` |
| `type.body.fontSize` | `16` |
| `type.body.lineHeight` | `24` |
| `type.title.fontSize` | `20` |
| `type.title.lineHeight` | `28` |
| `type.heading.fontSize` | `24` |
| `type.heading.lineHeight` | `32` |
| `weight.regular` | `400` |
| `weight.strong` | `600` |
| `space.4` | `4` |
| `space.8` | `8` |
| `space.12` | `12` |
| `space.16` | `16` |
| `space.24` | `24` |
| `space.32` | `32` |
| `space.48` | `48` |
| `radius` | `8` |
| `line.border` | `1` |
| `line.ring` | `2` |
| `line.ringOffset` | `2` |
| `size.target` | `44` |
| `size.iconSmall` | `16` |
| `size.icon` | `20` |
| `size.iconLarge` | `24` |
| `layout.gutter` | `16` |
| `layout.gutterWide` | `24` |
| `layout.textMax` | `720` |
| `layout.columnMin` | `280` |
| `layout.columnMax` | `400` |
| `layout.wide` | `640` |
| `layout.overlayMax` | `480` |
| `shadow.overlay.color` | `#0F1115` |
| `shadow.overlay.x` | `0` |
| `shadow.overlay.y` | `8` |
| `shadow.overlay.blur` | `24` |
| `motion.enter` | `200` |
| `motion.exit` | `150` |
| `motion.move` | `200` |
| `motion.shift` | `8` |
| `motion.easeOut` | `0, 0, 0.2, 1` |
| `motion.easeIn` | `0.4, 0, 1, 1` |
| `motion.easeInOut` | `0.4, 0, 0.2, 1` |
| `time.toast` | `5000` |

Sizes and distances are in px, `motion.enter`, `motion.exit`, `motion.move` and `time.toast` in ms, and an easing is the four control numbers of a cubic bezier.

- **Light and dark follow the device.** There is no theme switch.
- **The font is the system font.** No font file is loaded, there is no `font` token, and lint forbids `fontFamily`.
- **Type.** An entry uses React Native's style names, so `...t.type.body` spreads into a style.
- **Spacing.** `space` is keyed by its value: `t.space[12]` is 12.
- **`color.scrim`.** Its last two digits are its opacity: 60% in light and 70% in dark.
- **The focus ring** is `line.ring` wide, solid `color.focus`, `line.ringOffset` outside the component.
- **`size.target`** is the smallest touch target. A `size.icon` icon sits in it with 12 on each side; `size.iconSmall` goes beside `caption` and `label` text, `size.iconLarge` beside a title.
- **`layout.gutter`** is the side margin below `layout.wide`, and `layout.gutterWide` the one from it up.
- **`layout.wide`** is the narrowest window that holds two columns: 2 × 280 + 16 + 2 × 24 = 624, taken up to 640.
- **`layout.columnMin`** is the widest column that a 320 px window shows whole: 320 − 2 × 16 = 288. **`layout.columnMax`** stops a wide column from stranding short lines of card text.
- **`layout.textMax`** caps a single column. **`layout.overlayMax`** caps an overlay, which leaves about 58 characters to a line of body text.
- **The overlay's shadow** is for light only: in dark it would not show on `color.bg`.
- **Motion.** An overlay is usable within a quarter of a second, and leaves faster than it came. Entering slows to a stop (`motion.easeOut`), leaving speeds up (`motion.easeIn`), and a move does both (`motion.easeInOut`). `motion.shift` is how far a toast travels as it enters, short enough that it starts inside the window.
- **`time.toast`** is long enough to read two lines.

## Contrast pairs

Each ratio is WCAG 2.x's, (L1 + 0.05) / (L2 + 0.05) from relative luminance, and its floor is 4.5 for text and 3 for borders, icons and focus rings; ratios are compared with their floors unrounded, and printed to two decimal places.

| Pair | Used by | Floor | Light | Dark |
|---|---|---|---|---|
| `text` on `bg` / `surface` / `surfaceHover` | copy, field values, rows, secondary buttons, toasts | 4.5 | 16.91 / 15.50 / 14.27 | 15.68 / 14.01 / 12.08 |
| `muted` on `bg` / `surface` / `surfaceHover` | details, placeholders, reasons, icons | 4.5 | 6.58 / 6.03 / 5.55 | 8.53 / 7.62 / 6.57 |
| `onPrimary` on `primary` / `primaryHover` / `primaryPressed` | primary button | 4.5 | 6.19 / 8.18 / 10.55 | 9.05 / 11.15 / 13.38 |
| `onDanger` on `danger` / `dangerHover` | danger button | 4.5 | 6.57 / 8.96 | 8.57 / 10.82 |
| `primary` on `bg` / `surface` / `surfaceHover` | links and their icons; drag outlines (floor 3) | 4.5 | 6.19 / 5.68 / 5.22 | 9.05 / 8.08 / 6.97 |
| `primaryHover` on `bg` / `surface` | hovered link | 4.5 | 8.18 / 7.50 | 11.15 / 9.96 |
| `primaryPressed` on `bg` / `surface` | pressed link | 4.5 | 10.55 / 9.67 | 13.38 / 11.96 |
| `danger` on `bg` / `surface` | error line; error border, and the `error` icon of a failed toast and of `ErrorState` (floor 3) | 4.5 | 6.57 / 6.03 | 8.57 / 7.65 |
| `bannerText` on `bannerBg` | banner | 4.5 | 8.31 | 10.22 |
| `primary` / `primaryHover` / `primaryPressed` on `bannerBg` | banner action | 4.5 | 5.59 / 7.38 / 9.52 | 6.31 / 7.78 / 9.34 |
| `disabledText` on `disabledBg` | disabled and busy controls: their label, value, placeholder, icon and border | 4.5 (an inactive control is exempt; kept, because a busy one stays focusable) | 4.63 | 6.15 |
| `border` on `bg` / `surface` / `surfaceHover` | fields, cards, secondary buttons, overlays, row lines | 3 | 3.79 / 3.48 / 3.20 | 3.99 / 3.57 / 3.08 |
| `focus` on `bg` / `surface` / `surfaceHover` / `bannerBg` | focus ring, on whatever is behind the control | 3 | 6.19 / 5.68 / 5.22 / 5.59 | 9.05 / 8.08 / 6.97 / 6.31 |
| A dialog's edge against the scrimmed page: its `bg` fill (light), its `border` (dark), over `scrim` on `bg` | dialogs | 3 | 4.94 | 4.30 |

`surface` on `bg` (1.09 and 1.12: the `text` row's `bg` ratio over its `surface` ratio, 16.91 / 15.50 and 15.68 / 14.01) and `surfaceHover` on `bg` (1.19 and 1.30, by the same division: 16.91 / 14.27 and 15.68 / 12.08) carry no meaning by themselves. A `surface` fill is a secondary button's or a toast's, which a `border` bounds, or a segmented track's, whose segments are labelled. Every hovered control also has a border, a label or an icon that meets its floor, and `LoadingState`'s blocks are decoration beside its label.

## Components

One row for each component the kit exports. A screen is built from these, from the app's own (`## App components`), and from nothing else that draws.

| Component | For | Interactive |
|---|---|---|
| `UIProvider` | the app's root, once: what every kit component shares, the toast included | no |
| `Screen` | every screen: its title, its "Back" link, its margins and its scrolling | no |
| `Header` | the bar above the screens: the app's name and its main links | yes |
| `Heading` | the title of a section or a column | no |
| `Text` | all copy | no |
| `Icon` | one icon of `## Icons` | no |
| `Button` | an action with words | yes |
| `IconButton` | an action shown as one icon that `## Icons` gives a meaning | yes |
| `DragHandle` | the grip of an item that can be moved | yes |
| `LinkButton` | navigation, and the action of a banner or a toast | yes |
| `TextField` | one line of typed text | yes |
| `TextArea` | typed notes, 2 to 8 lines high | yes |
| `Select` | one choice from a list, in a form | yes |
| `DateField` | a calendar day | yes |
| `TimeField` | a time of day | yes |
| `SegmentedControl` | switching a view or a filter between 2 to 4 options that are all visible | yes |
| `Card` | grouped content; an app's item components build on it | no |
| `ListRow` | a row that leads somewhere | yes |
| `Banner` | a status line that stays while its condition holds | no |
| `Stack` | things one under another | no |
| `Row` | things side by side, wrapping when they do not fit | no |
| `Columns` | a board: columns side by side, one under another in a narrow window | no |
| `ConfirmDialog` | a question before an action that destroys data or cannot be reversed | no |
| `ChoiceDialog` | the list a `Select` opens; also a way to move an item without dragging it | yes |
| `EmptyState` | a data screen with nothing to show | no |
| `ErrorState` | a data screen that failed to load | no |
| `LoadingState` | a data screen that is loading | no |

- A `danger` button's label names the destructive action ("Delete trip"). The label is the second cue beside the colour.
- At four segments, a `SegmentedControl` label is one short word.
- `Header`'s `links` are a fixed list the app writes, never built from data.
- "The five fields", in the rules below, are `TextField`, `TextArea`, `Select`, `DateField` and `TimeField`.
- A screen never passes one `DateField`'s or `TimeField`'s typed value as another's `min` or `max`, because a browser sends partial years such as 0002 while a year is typed and a field throws when its `min` is after its `max`: the screen compares the two values itself and shows an `error`.

### Type sizes

Some parts have a size of their own:

- `Screen`'s title is `type.heading`, strong.
- A `Button`'s label, a field's label and the `Header`'s app name are `type.label`, strong.
- A field's error line, a disabled control's reason and a `ListRow`'s `detail` are `type.caption`.
- `Text` is the size its `variant` names, `type.body` by default.

Every other part takes its size from these three rules, in an app component too:

1. `type.title`, strong: a `Heading` and a dialog's title.
2. `type.label`: a `SegmentedControl` segment and a `Header` link.
3. `type.body`: everything else. That is a field's value and placeholder (the web's date and time inputs included), a `ListRow`'s `title`, a `ChoiceDialog` option and "Nothing to choose.", a `LinkButton`, a `Banner`'s text and action, a toast's message and action, a `ConfirmDialog`'s message, and the messages of `EmptyState`, `ErrorState` and `LoadingState`.

The weight is `regular` unless this section or `## Component states` says strong.

### Corners

Which parts take the `radius` token, in an app component too:

1. `radius` on all four corners: `Button`, `IconButton`, `DragHandle`, `LinkButton` (a `Header` link included), the five fields, the `SegmentedControl` track and each of its segments, `Card`, `Banner`, a dialog's panel, the toast, and each `LoadingState` block.
2. Square: `ListRow`, a `ChoiceDialog` option, the `Header` bar, a `Columns` region, a dialog's scrolling body and a toast's scrolling message.
3. The focus ring and a drag outline follow the corner of what they surround. `useDragStyles()` returns no radius of its own, and its `line` is square.

So a bordered or filled thing of an app's that stands alone takes `radius`, and a full-width row is square. The insides of the date and time pickers keep the platform's corners.

### Widths

How wide a control is, at every window width and in an app component too:

1. Hug, start aligned: `Button`, `LinkButton`, `IconButton` and `DragHandle`. Each is as wide as its content, at least `size.target`, and at most the width of its container, where a long label wraps. This holds in a `Stack`, a `Screen`, a `Card`, a state component and a dialog's buttons, the stacked ones included.
2. Fill the column: the five fields, `SegmentedControl`, `ListRow`, a `ChoiceDialog` option, `Card`, `Banner` and `LoadingState`'s blocks.
3. In a `Row` nothing stretches: each child takes its content's width, and `Row` still centres it across the row. The five fields do not go in a `Row`, at any depth. A start and an end time are two fields, one under the other, and a button that goes with a field sits under it.

So that hugging does not break `Row`'s centring, the pressable hugs inside the component's own root, and the component sets no `alignSelf` on that root. The root's `maxWidth` is `'100%'`: without it a long label in a narrow `Row` runs out of the row instead of wrapping. A disabled `Button`'s reason line uses the width of the root, so in a column it has the full width.

### Padding

The space inside a control, in an app component too. Vertical first, then horizontal, each a step of the spacing scale:

1. 8 by 16: `Button`.
2. 8 by 12: the five fields, a `ChoiceDialog` option and `ListRow`.
3. 8 by 8: a `SegmentedControl` segment. The track has none, and no gap between segments.
4. 8 by 0: `LinkButton`, a `Header` link included, so its label lines up with the text above it. In one narrower than `size.target` the label sits at the start.
5. 12 by 16: `Banner`, as the toast has. Its action sits 8 after its text, and under it when both do not fit on a line.
6. None: `IconButton` and `DragHandle`, whose icon is centred in the square; `LoadingState`'s blocks.
7. 8 between a label or a value and the icon beside it, in every one of these.

`Card`'s padding is 16, or 12 when it asks for that. The `Header`'s is 8 above and below, and `layout.gutter` or `layout.gutterWide` at each side, plus the safe area at the top and the sides. A dialog's and the toast's are in `## Overlays`.

Why 8 vertically: one line then needs at most 24 + 2 × 8 + 2 × 1 of border = 42 px, under `size.target`, so every one-line control is exactly 44 px high, with a border or without.

### Icon sides

Which side of its text an icon stands on, in an app component too:

1. Before the text: `back`, and a failed toast's `error` icon. `ErrorState`'s `error` icon stands above its message.
2. After the text: every other icon drawn beside text.
   - `external` follows its label directly, because a link hugs its content.
   - `Select`'s `chevronDown`, the iOS date and time fields' `calendar` and `clock`, `ListRow`'s `chevronRight` and the chosen option's `check` sit at the control's end edge, inside its padding. The text takes the rest of the width and wraps there.
3. An icon at the end edge is centred on the control's height, on a `ListRow` with a `detail` and on wrapped text too.
4. An option that is not chosen draws no `check` and keeps the mark's width free, so choosing never re-wraps a label.

### Text colours

Text is `color.text` unless this section or `## Component states` gives another colour, in an app component too. That covers:

- a field's label, which stays `text` when the field is disabled or in error;
- `Screen`'s title, a `Heading` and a dialog's title;
- the `Header`'s app name;
- a `ConfirmDialog`'s message and "Nothing to choose.";
- a toast's message;
- `ErrorState`'s message.

These are `muted`: `EmptyState`'s message, `LoadingState`'s label, a `ListRow`'s `detail`, a disabled control's reason, and a `Text` whose `tone` is `muted`. An error line is `danger`, and a `Banner`'s text is `bannerText`.

## Component states

Colours are `color.` tokens. Hover and focus exist on the web only. Each cell is a list of phrases in a fixed form:

- `` `<colour>` <part> `` sets that part's colour. The parts are fill, label, icon, value, placeholder and border; a border is `line.border` wide.
- `no fill`, `underlined`, `no underline`, `strong`, `mark`, `ring` and `not focusable` are fixed words. `strong` is `weight.strong`. `mark` is the `check` icon in `text`, the label's colour. `ring` is the focus ring of `## Tokens`; on a full-width row it is drawn inside the row, where an outside ring would be clipped.
- `as <row>` or `as <column>` copies that cell. `none` means the component has no such state. In Other, the word before the colon names the look.
- A part that a cell does not set keeps its Rest value. A phrase for a part that a component does not draw says nothing about it: a `TextField` has no icon, nor has a `Header` link.

| Component | Rest | Hover | Pressed | Focus | Disabled | Other |
|---|---|---|---|---|---|---|
| `Button` primary | `primary` fill, `onPrimary` label | `primaryHover` fill | `primaryPressed` fill | ring | `disabledBg` fill, `disabledText` label, not focusable | Busy: `disabledBg` fill, `disabledText` label |
| `Button` secondary | `surface` fill, `text` label, `border` border | `surfaceHover` fill | as Hover | ring | `disabledBg` fill, `disabledText` label, `disabledText` border, not focusable | Busy: `disabledBg` fill, `disabledText` label, `disabledText` border |
| `Button` danger | `danger` fill, `onDanger` label | `dangerHover` fill | as Hover | ring | as `Button` primary | as `Button` primary |
| `IconButton` | no fill, `text` icon | `surfaceHover` fill | as Hover | ring | none | none |
| `DragHandle` | no fill, `muted` icon | `surfaceHover` fill, `text` icon | as Hover | ring | none | none |
| `LinkButton` | no fill, `primary` label, `primary` icon, underlined | `primaryHover` label, `primaryHover` icon | `primaryPressed` label, `primaryPressed` icon | ring | none | none |
| `Header` link | as `LinkButton` | as `LinkButton` | as `LinkButton` | ring | none | Current: `text` label, strong, no underline |
| `TextField`, `TextArea`, `Select`, `DateField`, `TimeField` | `bg` fill, `border` border, `text` value, `muted` placeholder, `muted` icon | none | none | `focus` border, ring | `disabledBg` fill, `disabledText` value, `disabledText` placeholder, `disabledText` icon, `disabledText` border, not focusable | Error: `danger` border |
| `ChoiceDialog` option | `bg` fill, `text` label | `surfaceHover` fill | as Hover | ring | none | Chosen: mark, strong |
| `SegmentedControl` segment | no fill, `text` label | `surfaceHover` fill | as Hover | ring | none | Chosen: `bg` fill, `border` border, strong |
| `ListRow` | `bg` fill, `text` label, `muted` icon | `surfaceHover` fill | as Hover | ring | none | none |

A control with `no fill` draws on what is behind it: `bg`, or `surface` for a segment on its track and a link on a toast. A field in error also shows its error line, and a disabled field or button its reason.

The icons are `Select`'s `chevronDown`, the iOS date and time fields' `calendar` and `clock`, `ListRow`'s `chevronRight`, and a link's `back` or `external`, which changes with its label. All are drawn at `size.icon`, as is `ErrorState`'s. That a link's icon follows hover and press is internal to the kit: an `Icon`'s `tone` has no value for it, and an app component that wants it builds on `LinkButton`.

A disabled or busy control draws its border, and a disabled field its placeholder and icon, in `disabledText`, so every part of it is the one pair `## Contrast pairs` lists for `disabledBg`. Kept from Rest, a `border` border on `disabledBg` would be 3.06 in light and 2.88 in dark, under the floor of 3 in dark, and a busy button stays focusable.

When states overlap:

1. Disabled and Busy win over everything.
2. A look in the Other column (Error, Chosen, Current) wins over Hover, Pressed and the Focus column's border, which then change only the parts that look does not set.
3. The ring is always added on top.

So a focused field with an error keeps its `danger` border and gains the ring; a chosen segment keeps its `bg` fill and border on hover and press; the current `Header` link stays `text`, strong and not underlined on hover and press; and a chosen `ChoiceDialog` option takes the `surfaceHover` fill on hover and keeps its mark and weight.

## Overlays

| Overlay | Where | Panel | Behind it | Enters and leaves |
|---|---|---|---|---|
| `ConfirmDialog`, `ChoiceDialog`, the iOS date and time dialog | Centred between the top and bottom safe-area insets. Width: the smaller of the window less 2 × 16 and `layout.overlayMax` (288 px in a 320 px window). Height: at most the window less those two insets less 2 × 24 (592 px in a 640 px window with no insets, as on the web), so the title never sits under the iOS status bar. | `bg` fill, 1 px `border`, padding 24, `shadow.overlay`. In order: the title, a level-2 heading in `type.title` strong; 16; the body; 24; the buttons, 8 apart. | `scrim` over the whole window; the page behind neither scrolls nor takes focus | Opacity, over `motion.enter` with `easeOut` and `motion.exit` with `easeIn` |
| Toast | Bottom centre, 16 from the window's edges and the safe area, and 16 above the iOS keyboard while it is open; width as a dialog's. Height: at most half the window's. Under any dialog. | `surface` fill, 1 px `border`, padding 12 by 16, `shadow.overlay`. Its parts are 8 apart, in order: the `error` icon of a `failed` one, the message, the action, and "Dismiss" on one that stays (a `failed` one, or one with an action). A plain `done` one leaves after `time.toast`. At the maximum height the message alone scrolls vertically; the icon, the action and "Dismiss" sit outside the scrolling part and stay in view. | Nothing: the page stays usable | Opacity and `motion.shift` upward, same durations |

- **A dialog is React Native's `Modal`** on both platforms, with `animationType="none"`: the kit animates the scrim and the panel inside it with the durations above and keeps the `Modal` visible until the exit has run, because the web `Modal`'s own animations run a fixed 250 ms. On the web `Modal` gives `role="dialog"`, `aria-modal`, the focus trap and Escape; the kit names the dialog by its title. iOS shows one `Modal` at a time, so there a dialog that opens while another is up, or is still leaving, shows by itself once that one has gone, and one that opens on a screen that another screen covers shows when the person is back on its own. A toast is not a `Modal`.
- **A toast with an action, in a narrow window,** has the action on its own row under the message, with "Dismiss" at that row's end edge.
- **A page the browser keeps for Back (web)** loses its toast at once, with no exit, as the person leaves it: the browser may keep the page as it was drawn then, and the message can hold that person's data.
- **Tall content.** In every dialog the title and the buttons stay put. The body between them (the message and error line, the option list, or the picker) scrolls vertically once the panel reaches its maximum height. On the web the body takes `tabIndex=0` while it overflows, so the keyboard can scroll it, and so does a toast's message while it overflows; focused from the keyboard, each draws the ring that `## Accessibility` gives a scrolling region. `ChoiceDialog`'s body never takes one: moving focus through its options scrolls it. When a `ConfirmDialog`'s error line goes from empty to holding text, or its text changes, the body scrolls at once, with no animation, so that the line is in view; of a line taller than the body the start shows. The line is empty while busy, so a second failure scrolls again. This holds on both platforms and moves no focus.
- **Focus when a dialog closes (web).** `Modal` puts focus back on the opener only while the opener is still in the document. The kit sends focus to the first of these that exists: the opener, if it is still in the document and inside the focused screen; the element inside the focused screen whose `id` equals the opener's; the current screen's title. So when a dialog closes as part of a navigation, focus ends on the new screen's title, though the navigator may keep the opener's screen mounted. The second is why `DragHandle`, `IconButton`, `Button` and `ErrorState`'s action (its `actionId`) take an `id`: after a move, the remounted item's handle has the same one, and "Load more" and the "Try again" that takes its place when it fails share one, so focus passes between them by the rule below. A dialog that opens while another is open or leaving returns focus to its opener in that dialog while that is still there; if only that control has gone, focus stays inside the dialog that is still open; once no dialog is left, focus goes to what opened the first one, by the three steps above, through any number of dialogs. On iOS, where VoiceOver lands after a `Modal` closes is the system's.
- **Focus when a control leaves (web).** When a kit control (a `Button`, `IconButton`, `DragHandle`, `LinkButton`, `ListRow`, a field or a segment) leaves the document while it holds focus, or turns `disabled` while it holds focus, the kit sends focus to the first of these that exists: another element inside the focused screen with that control's `id`; the current screen's title. Focus is never left on the page's body. This covers `ErrorState`'s "Try again", a `Banner` action that clears, a move button at the end of its range, the last "Load more", and an opener that goes after its dialog has closed. A control inside a dialog follows the rule above. An app component's own focusable element is covered only when it is built on a kit control; otherwise its design states where focus lands. On iOS the landing place is the system's, as for a dialog.
- **The keyboard.** No kit dialog holds a text input, and opening any dialog calls `Keyboard.dismiss()`. A later dialog that holds a field states its keyboard rule in its own kit design.
- **Focus on a title (web).** Wherever the kit moves focus to a screen's title (the two rules above, a toast that leaves while it holds focus, and a screen that is navigated to), it calls `focus({ preventScroll: true })`. The title is part of the scrolled content, and a plain `focus()` scrolls its target into view. So "Dismiss", "Undo", the last "Load more" and a confirmed delete leave the person where they were. An opener, or an element found by its `id`, gets a plain `focus()`, which leaves an element already in view where it is and scrolls to one that is not, so a moved item's handle is seen in its new place.
- **The iOS picker's width.** The picker's row has no side padding; the title and the buttons keep 24. The picker therefore gets the panel's inner width, the panel less its two 1 px borders: 320 − 2 × 16 − 2 × 1 = 286 pt in a 320 pt window, and 375 − 32 − 2 = 341 pt at 375 pt. Whether the inline calendar and the time wheels fit has not been checked on a device. If the calendar is clipped, the date picker changes to `display: 'spinner'`, a one-line kit change.

## Drag looks

`useDragStyles()` returns these four, and the app's drag layer applies them:

| Look | Drawn as |
|---|---|
| `item`, the thing being dragged | Its own fill, a 2 px solid `primary` outline in place of its border, and `shadow.overlay` |
| `origin`, the place it left | `surfaceHover` fill, 1 px dashed `border`; the app hides the item's content, keeping its size |
| `target`, the container that would take it | A 2 px dashed `primary` outline |
| `line`, where it would land | A 2 px `primary` bar across the container |

Solid against dashed, and the shadow, tell them apart without colour. `origin` carries only the fill and the border, because one style on the item cannot hide its content and keep them. While an item is the origin, the app's drag layer keeps the item's size and hides its content on an inner view with `opacity: 0`, which the screen rule passes.

## Icons

An icon keeps its one meaning everywhere.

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

## Layout

- A window is narrow below `layout.wide` and wide from it. There is one breakpoint.
- Every screen is a `Screen`. `width="text"` holds one column at most `layout.textMax` wide, centred. `width="full"` uses the whole window and is for a screen that holds `Columns`. The side margin is `layout.gutter` when narrow and `layout.gutterWide` when wide.
- `Stack`, `Row` and `Columns` make every arrangement, with gaps from the spacing scale. A `Screen` puts 16 between its own children. `Card` adds no gap of its own, so a card with more than one part holds a `Stack` or a `Row`. A field goes in a `Stack`, a `Screen` or a `Columns` column, never in a `Row` (Widths, under `## Components`).
- In a narrow window a `Columns` screen shows its columns one under another. A screen that should show one column at a time puts a `SegmentedControl` (2 to 4 columns), a `Select` (5 to 50) or the picker screen described under Counts below (more) above and renders the chosen one; its own design says so.
- The page never scrolls sideways, at any width. The one thing that may is a `Columns` region in a wide window. In a narrow window nothing does.
- Every touch target is at least `size.target` high and wide.
- A screen has one title, which `Screen` draws, and at most one `primary` `Button`. A dialog's confirming button does not count against the screen. The kit's `Gallery`, which shows every variant, is exempt.
- Each screen's design states the one thing the screen is for. No screen is a dead end: each has the `Header` or `Screen`'s `back`, which is the one place a back action goes. The one exception is the screen after an error in the root layout, which has neither.
- A layout file (`_layout.tsx`) draws from `expo-router` only `Stack`, `Slot` and `Redirect`. Every `Stack` sets `headerShown: false` in its `screenOptions` and no screen turns it back on, because `Header` and `Screen` draw the bar and the title, and the router would otherwise draw a bar and a level-1 heading of its own. A layout file passes no option that styles or draws (a header, a tint, a background). The router's own drawn parts (`Tabs`, a drawer, native tabs, its header and toolbar parts) are not used: `Header` holds the main links. One more router component is allowed, in the root layout only: `ThemeProvider`, with its colours taken from `useTokens()`. `AppRoot` draws it, so an app's root layout need not. It draws nothing itself; it gives the router the colour of the background behind each screen. Hooks and `router` draw nothing and are not limited by this line.
- Long text wraps. Nothing is cut off with an ellipsis.
- A data screen draws what it fetched inside a `DataView` (`## Shared screens`), which draws loading, empty and error with `LoadingState`, `EmptyState` and `ErrorState`. An `ErrorState` always carries an action: "Try again", or a way back. With data already showing, a failed refresh keeps the data under a `Banner`, which `DataView` draws too.
- A screen whose `title` shows data passes its kind word, the same fixed string as its `documentTitle`, as `title` whenever the data has no text for it: while loading, on error, and when the data's own name is empty (`title={trip?.name || 'Trip'}` with `documentTitle="Trip"`).
- When the action a `Banner` reports on starts again, the screen changes or removes the `Banner`, so a second failure is seen and announced. If something else on the screen shows the progress (the sign-in button's busy label), the screen removes the `Banner` when the attempt starts. If nothing else does (a refresh with data showing, as `DataView` draws it), the screen keeps the `Banner`, drops its action and sets its message to "Trying again…", so it reads "Couldn't refresh. Trying again…", and once the retry has waited 5 s to "Trying again… The server may be waking up."; on a second failure the message and the action come back; on success the `Banner` leaves.
- A list pages with a "Load more" `Button` at its end, which `LoadMore` (`## Shared screens`) draws. While it runs, the button is busy with "Loading…" and the rows stay. A failure is `LoadMore`'s `ErrorState` in the button's place, "Couldn't load more." with "Try again", which asks for that page alone.
- The result of an action shows where it happened when there is such a place (a field's error line, a dialog's error line, the changed content itself). A failure with no such place is a `failed` toast. A success is a `done` toast only when the screen already shows the outcome or the toast carries an action, because a plain one is dropped while a toast that stays is showing; a success that shows nowhere else is a `Banner`, which the screen removes when the next action starts. A toast that stays is a `failed` one, or one with an action.
- An action that destroys data always asks first with a `ConfirmDialog`. A toast's "Undo" is an extra, for an action the person could also reverse by hand; it is never the only way back, because a later toast replaces it.
- Leaving a form asks nothing, because unsaved typing is not stored data. A form's own design may keep a draft.
- `onSubmit`, which Enter in a `TextField` calls, does nothing while the screen's submit is busy. The field does not know that it is, so the screen checks.
- **Counts.** A `Select` or a `ChoiceDialog` holds at most 50 options, a `Stack` or a list filled from data at most 50 children, and a `Columns` at most 31 columns. The kit draws every one and throws past none of these, so an app's design states the largest count each can reach, and for a list its page size and the most rows it can hold after "Load more". Past a ceiling:
  - a list or a `Stack` is a `FlatList` in a `Screen` with `scroll={false}`, with "Load more" at its end;
  - `Columns` shows one column at a time;
  - a `Select` or a `ChoiceDialog` is a picker screen. In place of the field stands a `ListRow` whose `title` is the field's label and whose `detail` is the current choice. It, or the control that would have opened the dialog, opens a `Screen` with `scroll={false}` holding a `FlatList` of `ListRow`s, one per option. Pressing one makes the choice and goes back, and the chosen one's `detail` reads "Chosen".
- The iOS keyboard never hides the focused field or the action after it: `Screen` sees to that, and a screen's `FlatList` or `SectionList` sets `keyboardShouldPersistTaps="handled"`. That is about the keyboard only. A toast sits just above the keyboard, where the focused field is scrolled to, so one that stays can cover it until the person scrolls the field clear, which `Screen` always leaves room for, or presses "Dismiss".
- A toast with an action, in a narrow window, has the action under the message.
- Gaps between the parts of a screen, a dialog, a field, a state component and a toast are fixed inside the components, all from the spacing scale.

Questions the first design that meets them settles:

- **A picker screen, past 50 options.** How its `ListRow` shows the field's error and its disabled reason; what a fresh load of the picker screen does; and where focus lands on return. An empty choice there reads "Choose…".
- **A form taller than a window, with a field in error out of view after a submit.** Whether the kit scrolls to the first field in error, or the screen repeats the failure beside the button.

## Motion

- Three things animate: an overlay entering and leaving (`Modal`'s own animation is off); a dragged item following the pointer; and the other items making room for it, a transform over `motion.move` with `easeInOut`.
- Nothing else does: hover, press and focus changes are instant, `LoadingState` is still, and a screen change is the navigator's own.
- Every duration comes from `useMotion()`. With reduced motion on, overlays appear and leave at once and items jump to their new places; a dragged item still follows the pointer, which is the person's own movement.

## Accessibility

- **Contrast.** Every pair in `## Contrast pairs` meets its floor.
- **Meaning never rides on colour alone.** An error has its line, starting "Error:". A banner starts with its word. The current header link is `strong` and not underlined. A chosen option has the `check` icon and a chosen segment its border, each with weight `strong`. A failed toast differs from a done one by the `error` icon, whose name is "Error". A disabled button or field has its reason under it, and a busy button its busy label.
- **Every control has a name:** a `Button`'s label; the required `label` of `IconButton`, `DragHandle` and `Columns`; a segment's option label; a field's label; a dialog's title. `SegmentedControl`'s own `label` is a web name only. A field drawn as a button (`Select`, and `DateField` and `TimeField` on iOS) also exposes its value, which is exactly the text it draws.
- **Web keyboard.** Tab reaches every control in this order: the toast when one shows, then the `Header`, then the screen top to bottom, its "Back" link first. Enter and Space press. The ring shows on the focused control. After a navigation focus is on the screen's title. A dialog holds focus and closes on Escape. Where focus goes when a dialog closes, or when a focused control leaves, is in `## Overlays`.
- **A scrolling region that is a Tab stop** (a wide `Columns`, a dialog's body or a toast's message while it overflows) draws the same ring, `line.ring` wide in `color.focus`, in place of the browser's outline and inside its edge, where it is not clipped. It shows only when focus came from the keyboard (`:focus-visible`), so a click on a board's background draws nothing. These regions are not controls, so they have no row in `## Component states`.
- **iOS.** VoiceOver reads in the same order, each control's label is its text or its `label`, and a field's value is its accessibility value. A chosen segment, a chosen option and the current `Header` link carry iOS's selected state, from `aria-selected`. After a navigation `Screen` sends VoiceOver's focus to the title.
- **Text that appears without focus moving** (an error line, a toast, a banner, an error or loading state) is announced on both platforms (`## Announcements`).
- **Font scaling stays on.** Sizes in `## Tokens` are at the default setting, and layouts wrap.
- **Motion** honours the device's reduced-motion setting (`## Motion`).

## Announcements

A screen reader is told about text that appears without focus moving. Politely means read at the next pause; at once means it interrupts.

| What | When | How |
|---|---|---|
| A `done` toast | when it shows | politely |
| A `failed` toast | when it shows, as `Error: <message>` | at once |
| `Banner` | when it appears, and when its text changes | politely |
| `ErrorState` | when it appears | at once |
| `LoadingState`, its label | when it appears | politely |
| A field's error line | when it goes from empty to holding text, and when its text changes | politely |
| A `ConfirmDialog`'s message | when its text changes while the dialog is open | politely |
| A `ConfirmDialog`'s error line | when it goes from empty to holding text, and when its text changes | at once |

- A text leaves with what announced it: a toast's when the toast leaves or is replaced, a `Banner`'s, an `ErrorState`'s or a `LoadingState`'s when it unmounts. No announced text outlives what announced it.
- Nothing is read twice: what is drawn carries no live role of its own, except the two error lines and a `ConfirmDialog`'s message, which are their own regions on the web: an error line sits beside what it describes, and an open dialog tells a screen reader to leave the page behind it alone, the app's own regions included.
- An error that keeps the same words is announced once. A screen that wants it read again after a second submit clears `error` when the submit starts.
- When two parts of a screen appear in the same update at the same urgency, only the later one is read, so a screen shows one of them or puts both facts in one message.
- An app component announces through a kit component. The kit exports no way to announce by itself.

## Words

- Labels are in sentence case and name their action: "Create trip", never "OK" or "Submit".
- Fixed words: "Cancel", "Done", "Clear", "Dismiss", "Back", "Try again", "Trying again…" (a `Banner`'s message during a retry), "Trying again… The server may be waking up." (the same, once the retry has waited 5 s), "Load more", "Loading…" (the busy label of "Load more"), "Undo", "Choose…" (an empty choice or date), "Error" (the name of the `error` icon on a failed toast), "Couldn't open the link." (the toast of an external link that would not open on iOS), "Chosen" (the current choice on a picker screen), "Something went wrong" and "This screen couldn't be shown." (the title and the message of the screen an error boundary draws).
- A busy label ends with "…": "Signing in…".
- A `disabledReason` and a `busyLabel` are never empty. Without the words, colour alone would mark the control.
- A field error is drawn as `Error: <the screen's sentence>`.
- A banner word ends with a full stop. The kit's six: "Offline." (the device has no network), "Still waiting." (a request has had no answer for 5 s; the message after it is "The server may be waking up, which can take a minute."), "Signed out.", "Couldn't refresh." (the network is up and the server did not answer), "Refreshing." (data is showing and its refresh has had no answer for 5 s; the message after it says when the data was loaded, and then "The server may be waking up."), "Couldn't sign in." (the last sign-in attempt failed; the message after it gives the reason). An app's own words go in its addendum.
- Sign-in words: "Sign in" (the screen's title, and any action that starts sign-in), "Continue with Google" (the sign-in screen's button), "Sign out", "Sign out everywhere", "Signed in as `<email>`", "Signed in" (the Account line when there is no email), "Signed out" (the Account line on a phone that still shows saved data), "Remove saved data" (that screen's button, which clears the phone), "Sign in to do this." (the `failed` toast of an action pressed on such a phone: `useFailure` shows it in place of the screen's sentence, with no action, and it leaves when the person signs in; while the phone is still clearing itself after a sign-out, the person is not yet signed out, and such an action shows nothing).
- The web document title is `<documentTitle or title> — <app name>`. It names the kind of screen ("Trip"), never the person's data, because a browser keeps it in its history after sign-out: a screen whose `title` shows data (a trip's name) passes a fixed `documentTitle`.
- A toast's message is one sentence the app writes, at most 60 characters with any data in it counted, and never a server's raw text. It makes sense away from the screen it came from: "Trip deleted", not "Deleted".
- Dates and times are drawn by `Intl.DateTimeFormat` in the device's locale: `dateStyle: 'medium'`, `timeStyle: 'short'`.

## Platform differences

- Hover, the focus ring, the document title, Escape, `aria-` attributes (except `aria-selected`, `aria-disabled` and `aria-busy`, which React Native turns into iOS accessibility state) and the two hidden regions that announce text are the web's; VoiceOver labels, values and order, `announceForAccessibility`, the focus event after a navigation and `Screen`'s keyboard handling are iOS's.
- A date or a time is chosen in the browser's own picker on the web, and in the system picker inside a kit dialog on iOS.
- An external link opens a new tab on the web and the system browser on iOS.
- The shadow is `boxShadow` on the web and the `shadow` props on iOS, where `shadowRadius` is half of `shadow.overlay.blur`.
- The iOS status bar, the app icon and the splash screen are not this standard's.

## Shared screens

The look of the screens that apps have in common:

| Screen | Title | Content, in order | Buttons |
|---|---|---|---|
| Opening | "Opening" | What stands in front of every screen until it is known what the person may see, with no links in the `Header`. A `LoadingState` labelled "Checking sign-in…" on the web, and "Loading saved data…" on a phone; on the web a new one takes its place once the check has waited 5 s, labelled "Still waiting. The server may be waking up, which can take a minute." When the check got no answer, an `ErrorState` with the message "Couldn't reach the server." in its place. The screen stays mounted through all of these, so its title is read once. | "Try again", `ErrorState`'s own `secondary` action: the check runs again. |
| Sign in | "Sign in" | In this order: a `Banner` with what the last attempt or session left to say, when there is something; the button; a `Banner` "Still waiting. The server may be waking up, which can take a minute." once an attempt has waited 5 s, but not while the person is in a phone's sign-in sheet. The first is "Couldn't sign in." and the reason when the last attempt failed; "Signed out." with "Sign in again to carry on." when the server ended the session; or "Signed out." with "Only here. Your other browsers and phones may still be signed in. Sign in and choose Sign out everywhere again." when "Sign out everywhere" ended this session and perhaps no other. It leaves when an attempt starts, and only a failed one brings one back. The `Header` shows the app name and no links. On a phone with saved data the screen is opened from "Sign in" on another one: it then has "Back" to that screen, and the `Header` has its links. | "Continue with Google": the screen's one `primary`; busy label "Signing in…"; with no network disabled with "Signing in needs a connection." |
| Account | "Account" | "Signed in as `<email>`", or "Signed in" when the email is empty, in a `Text` with its defaults; then the two buttons in a `Stack`; then, with no dialog open, a `Banner` "Still waiting. The server may be waking up, which can take a minute." once a sign-out has waited 5 s. On a phone that still shows the last person's saved data, signed out: the line "Signed out" in a `Text` with its defaults, then the two buttons of that state in a `Stack`. The screen is for seeing who is signed in and signing out. | "Sign out" and "Sign out everywhere", both `secondary`: leaving is never the emphasised path, so the screen has no `primary`. A phone asks before each, and the web before "Sign out everywhere" alone. Each confirming dialog's button repeats the label, as `danger`. Busy label "Signing out…"; once a sign-out has waited 5 s the open dialog's message is the "Still waiting." text. While "Sign out" runs with no dialog, "Sign out everywhere" is disabled with "Signing out…"; with no network both are disabled with "Signing out needs a connection." A disabled reason sits under its button. "Couldn't sign out. Try again." is the dialog's error line, or a `failed` toast when there is no dialog. Signed out with saved data: "Sign in", the `primary`, which opens the sign-in screen; then "Remove saved data", `secondary`, which asks first. |
| A data screen, through `DataView` | the screen's own title | The first of these that applies. The last answer was a `404`: an `ErrorState` with the screen's sentence, or "This doesn't exist any more." Nothing loaded: a `LoadingState` with the screen's label; an `ErrorState` with the screen's sentence when that failed, but never for a request that ended with its session while the person is signed in, as while a phone clears itself after a sign-out: the `LoadingState` stays; an `EmptyState` with no network, "You're offline, and this hasn't been loaded yet. It will load when you're back online.", or signed out on a phone, "Sign in to see this.", or both, "This isn't saved on this phone." A query's placeholder data was never loaded: it is drawn, under no `Banner`, only where the `LoadingState` with the screen's label would be, and every other row here reads as with nothing loaded. Data that cannot be drawn: an `ErrorState` "This can't be shown right now." until it is loaded again. Data: the content, or the screen's `EmptyState` when there is nothing in it, under at most one `Banner`: "Signed out." with "Showing what was saved at `<time>`."; "Offline." with "Showing what was loaded at `<time>`."; "Couldn't refresh." with the same message; or "Refreshing." with that message and "The server may be waking up." once a refresh has waited 5 s. Where a `LoadingState` has waited 5 s, a new one takes its place, labelled "Still waiting. The server may be waking up, which can take a minute." With no network the `404` and the data that cannot be drawn are an `EmptyState` with the same words and no button. So is the data that cannot be drawn when signed out, with "Sign in". `<time>` has a date only when it is not today's. | "Try again", on each `ErrorState` and on "Couldn't refresh.": the data is asked for again, and the button leaves while it is. "Sign in", signed out with a network, in the `EmptyState` and on the `Banner`: it opens the sign-in screen. |
| The end of a paged list, through `LoadMore` | none: it is a `FlatList`'s footer, or the last thing under the rows | Nothing after the last page. While there is a further one: the button; under it a `Banner` "Still waiting. The server may be waking up, which can take a minute." once a page has waited 5 s; or, when that page failed, an `ErrorState` "Couldn't load more." in the button's place. A page that ended with its session while the person is signed in has not failed: the button stays busy. The rows stay through all of these, and the `DataView` around them draws no `Banner` for a further page. | "Load more", `secondary`: the next page, one a press; busy label "Loading…"; disabled with "Loading more needs a connection." with no network, and with "Sign in to load more." signed out on a phone. "Try again", on the `ErrorState`: that page alone. |
| Web only (iOS) | the screen's own title | "This screen is on the web. Open the app in a browser to use it." in a `Text` with its defaults (`body`, tone `text`). | None: the way back is `Screen`'s `back`. |
| Not found | "Not found" | "There's nothing at this address." in a `Text` with its defaults. It is no `ErrorState`, because nothing failed and nothing can be retried. | None: the way back is `Screen`'s `back`, to `/`. |
| Something went wrong | "Something went wrong" | An `ErrorState` with the message "This screen couldn't be shown." It never shows the thrown error's message. The `Header` stays above it, except for an error thrown in the root layout itself, which takes the `Header` with it. | "Try again", `ErrorState`'s own `secondary` action: it calls the error boundary's retry. On the web, when the error is that a route's script did not load, it loads the page anew instead: the router keeps that failure for as long as the page lives. |

While the person is signed out the `Header` has no links, but for a phone that still shows the last person's saved data: its screens are open to them, and so are the links.

The email is empty when the sign-in answer held no usable one: the sign-in goes on, and the session answers with an empty string. The screen then gives no reason and draws no `Banner`, and the two buttons are unchanged.

The gaps are `Screen`'s and `Stack`'s: in Sign in the `Banner` and the button are 16 apart, and in Account so are the "Signed in" line and the `Stack` of buttons. No screen here adds an outer `Stack`.

## The screen rule

A screen draws only with the kit's components, the app's own, and the few names below, and styles nothing itself. `uiRules`, from `@simplegoapp/kit/eslint`, is the ESLint config that holds this. An app spreads it into the `eslint.config.js` of its client package, which supplies the TypeScript parser.

- The screen block covers `src/**/*.{ts,tsx}` outside `src/ui/`, and `app/**/*.{ts,tsx}`. It also holds the code there that draws nothing, such as an API client or a cache.
- The component block covers `src/ui/**/*.{ts,tsx}`. Its number error skips a file named `icons.ts` directly under `src/ui/`, because a node list's `width`, `height` and `x` are drawing coordinates.
- Neither covers `*.test.ts` or `*.test.tsx`.

Each of these is an error:

| Block | Error |
|---|---|
| Screen | A JSX attribute named `style`, or ending in `Style`; a spread attribute (`{...props}`) on any element |
| Screen | A property of an object literal whose name, quoted or not, ends in `Style`, except `dateStyle` and `timeStyle`, which `## Words` prescribes for `Intl.DateTimeFormat`. A property named exactly `style` is not matched, because `Intl.NumberFormat` takes `style: 'currency'` |
| Screen | A name imported from `react-native` other than `FlatList`, `SectionList`, `Platform` or `AppState`; a default or namespace import of it; any import of `react-native-web` or `react-native-svg` |
| Screen | A lower-case JSX element (`<div>`); the attribute `horizontal` |
| Screen | `Link` imported from `expo-router`; an assignment to `document.title` |
| Screen | A `FlatList` or `SectionList` without `keyboardShouldPersistTaps="handled"` |
| Component | A number other than 0, bare, quoted or negative, or a quoted number followed by a unit (`'13px'`, `'1rem'`, `'200ms'`; `'100%'` and `'auto'` pass), written as the value of a property named `margin…`, `padding…`, `gap`, `rowGap`, `columnGap`, `fontSize`, `lineHeight`, `fontWeight`, `letterSpacing`, `border…Radius`, `border…Width`, `outlineWidth`, `outlineOffset`, `width`, `height`, `min…` or `max…` of those two, `flexBasis`, `top`, `left`, `right`, `bottom`, `start`, `end`, `inset…`, `shadowRadius`, `shadowOpacity`, `translateX`, `translateY` or `duration`, whether or not the property's name is quoted |
| Component | A `fontFamily` property; the attribute `allowFontScaling`; a `console` call |
| Component | The globals `fetch`, `XMLHttpRequest`, `WebSocket`, `EventSource`, `localStorage`, `sessionStorage` and `indexedDB`; a member of any object named one of those, `sendBeacon` or `cookie` (`window.fetch`, `globalThis.localStorage`, `navigator.sendBeacon`, `document.cookie`, `window['fetch']`); `navigator.share`; `Image`, `ImageBackground`, `Share` (hands text to another app) or `Settings` (a persistent store on iOS) imported from `react-native`; `Image` or `ImageBackground` as a member of any object (`window.Image`, `<Animated.Image>`), and the global `Image` (`new Image()`); a lower-case JSX element other than `svg`, an icon's seven tags (`path`, `circle`, `rect`, `line`, `polyline`, `polygon` and `ellipse`) and the five of the "app files only" row, which bans `<img>` and `<iframe>` among others |
| Component | A property named `backgroundImage` or ending in `BackgroundImage`, whatever its value; a string or template that contains `url(`; the globals `open` and `location`, bare or as a member of `window`, `globalThis`, `self` or `document` (`window.open(x)`, `location.assign(x)`) |
| Component, app files only | `Link`, `Redirect`, `router` or `useRouter` imported from `expo-router` (`usePathname` passes); `TextInput` or `Linking` imported from `react-native`; any import from `expo-linking` or `expo-web-browser`; the elements `<a>`, `<input>`, `<textarea>`, `<select>` and `<form>`; an `href` attribute on `View`, `Text` or `Pressable`; an assignment to `document.title` |
| Component | A `Screen` with a spread attribute after a string-literal `title` or `documentTitle`, which the spread could replace with data; a `Screen` with a spread attribute and a string-literal `title` but no string-literal `documentTitle`, which the spread could supply and which wins over the title (an empty one counts as none). A spread passes when a string-literal `documentTitle` comes after it and neither attribute comes before it |
| Both | Any import from a path under `expo-router/`, `react-native/`, `react-native-web/` or `react-native-svg/` (`expo-router/link`, `expo-router/head`, `expo-router/js-tabs`, `react-native/Libraries/Image/Image`). An `export … from`, a `require()` or an `import()` of one of those four packages or of a path under one: each reaches a name without the import the other rows read |
| Both | A `TextField`, `TextArea`, `Select`, `DateField` or `TimeField` element anywhere inside a `Row` element in the same file (Widths, rule 3) |
| Both | A string or template that is a colour: `#` and 3, 4, 6 or 8 hex digits, or one starting `rgb(`, `rgba(`, `hsl(` or `hsla(` |
| Both | A string, or a template with no `${}`, as the value of a property or attribute named `color`, ending in `Color`, or named `boxShadow`, `background`, `border` or `outline`. This is what fails `color: 'red'` |
| Both | The attribute `dangerouslySetInnerHTML` |
| Both | A `Screen` whose `title` is not a string literal and that has no string-literal `documentTitle`; a `Screen` with a `documentTitle` that is anything but a string literal, whatever its `title`, because it wins over the title. An empty or blank one counts as none, and is an error of its own. In `src/ui/` this holds a component that wraps `Screen` and passes a title through |

The number error, and both blocks' error on a named colour, also match a literal that is a direct branch of a conditional (`wide ? 13 : 16`) or a direct operand of a logical expression (`c ?? 'red'`, `wide && 13`) written as the property's or attribute's value, and one under a type assertion there (`'red' as const`, `13 as number`, `13 satisfies number`). They match the branches and never the test, so `n === 13 ? t.space[12] : 0` passes; 0, `'100%'` and `'auto'` pass as a branch too.

The kit holds itself to the same rule, with two exceptions: `src/ui/tokens.ts` may hold colours and numbers, and the kit's own `src/ui/` draws the links and the inputs that the "app files only" row keeps out of an app.

What lint cannot catch, and who does. The design lens is the standard plugin's reviewer of a design's screens, and the UX lens its reviewer of a design's flows and words; `/code-review` reads a code PR's diff.

| Passes lint | Caught by |
|---|---|
| Kit components arranged badly: two competing actions, the key information last | The design lens, on the screen's design; screenshots in a browser |
| A value passed through a variable or arithmetic before it reaches a style (`const pad = 13`), or a literal in a conditional nested inside another expression (`pad + (wide ? 13 : 16)`) | `/code-review` on the code PR, and the design lens reading the addendum's states |
| A `Stack` without `headerShown: false`, a navigator that draws its own bar, or a style option passed through a variable | The design lens; `/code-review`; a count of each screen's level-1 headings in a browser |
| A component imported into a screen from a package other than the kit, the app's `src/ui/` or the four `react-native` names | The design lens, where a screen built from anything else is a flaw; `/code-review`, where the package is a new line in `package.json` |
| A colour or a size written inside a longer string (`padding: '13px 16px'`), a size written as a template, or either under a property name the errors do not list | `/code-review`; in the kit, its tests compare what is drawn with the tokens |
| In `src/ui/`: a spring, which takes no duration; an animation with none written, which React Native's `timing` runs for 500 ms; an easing with its numbers written out (`Easing.bezier(0.1, 0.7, 0.3, 1)`) | `/code-review`; in the kit, its tests time the overlays |
| A style object written in `src/ui/icons.ts`, where the number error is off | `/code-review` |
| In `src/ui/`: a third-party component that brings its own look, or a primitive used to rebuild what a kit component already does (an app's own dialog on `Modal`) | The design lens, which asks why the kit's component or a kit change does not do; `/code-review`, where a package is a new line in `package.json` |
| A `Screen` imported under another name, which the title error does not see | `/code-review` |
| An app component that holds a field, placed in a `Row`; a field or a `Row` imported under another name | The design lens; `/code-review` |
| A client source file in a root directory other than `src/` or `app/`, or one ending in `.js` or `.jsx`, which Expo Router also takes as a route: neither block covers it | The design lens, on the file layout a design states; `/code-review` |
| A screen or a layout file that calls `router.push` or `router.replace`, draws a `Redirect`, sets `location` or calls `window.open`, with an address taken from data (the screen block also holds the sign-in client, which has to leave the page); `document` or `window` reached through a variable; a banned name reached through a namespace import (`<R.Link>`) or taken out of an object (`const { Image: I } = Animated`); a banned element, or a `style` in a screen, passed through `createElement` (`createElement(FlatList, { style: { padding: 13 } })`) | `/code-review` |
| In `src/ui/`: a browser or system call that stores, copies, shares or sends and that no error names, `ActionSheetIOS`'s share sheet, `navigator.clipboard`, `cookieStore` and `caches` among them | `/code-review`; no kit component uses one |
| A request, a store or an image reached through another package (an HTTP client, a storage module, an image component) | `/code-review`; in the kit, a test holds every import to `## Peer packages` and the two packages the kit brings itself |
| An app component with a wrong row, or a colour pair that is not in `## Contrast pairs` | The design lens, which works out each pair; `checkInventory` catches only a missing row |
| Real layout: wrapping at 320 px, 44 px boxes, sideways scroll | A run in a browser |
| The Tab order across a whole screen; VoiceOver on a device | The UX lens on the design; a run in a browser; a run on a device |

Where a row names `/code-review`, the breach is Important when the rule stands under "Architecture rules" in the package's CLAUDE.md, and an Important finding is fixed or answered before the PR opens. It is still a reviewer reading a diff, not a check that always fires.

## App paths

Every `href` inside the app (`LinkButton`'s, `ListRow`'s, a `Header` link's and `Screen`'s `back`) is an app path, on both platforms: a string that

- starts with `/`;
- holds no backslash, no space, no character below U+0020 and no U+007F;
- and has no `//` before its first `?` or `#`.

Any other string throws `<Component>: href must be an app path`, and nothing is drawn. Starting with one `/` is not enough: a browser reads `\` as `/` and drops tabs and newlines when it parses a URL, and Expo Router removes group segments such as `(a)`, so `/\evil.example`, `/<tab>/evil.example` and `/(a)//evil.example` each start with one `/` and still point at another site.

It is a rule about the string only. It does not ask the router whether the path exists. An external link is `LinkButton` with `external`, whose `href` starts with `https://`; one that does not, or does not parse, is drawn as plain text.

## App components

How an app adds what the kit lacks. An app holds its own components in `src/ui/` of its client package, exported from `src/ui/index.ts`, and writes them into `UI_ADDENDUM.md` beside that package's `eslint.config.js`.

- **The addendum** has a `## Components` table (columns Component, For, Interactive, which is `yes` or `no`) and a `## Component states` table with the columns of this document's, each interactive component in the first cell of at least one row. A component is named in backticks, one to a row of `## Components`. It may add icons (a `## Icons` table, drawn with `createIcon`), banner words, and any colour pair its components use that `## Contrast pairs` lacks, with the ratios.
- **The check.** `checkInventory(markdown, exported)`, from `@simplegoapp/kit/standard-check`, returns one sentence for each place where the addendum and the names `src/ui/index.ts` exports disagree, and `[]` for none. An app's test runs it.
- **Values and looks.** An app component takes every colour, size, gap, duration and breakpoint, and every look, from `useTokens()`, `useMotion()`, `useLayout()`, `useDragStyles()` and the kit's components. Its text follows Type sizes, its corners Corners, its controls Widths, the space inside them Padding, its icons Icon sides and its text's colour Text colours, all under `## Components`.
- **What it is built from.** That list limits where values and looks come from, not elements: a file under `src/ui/` may be built on React Native's primitives (`View`, `Pressable`, `Text`, `Modal`, `ScrollView`, `Animated` and the like) and on a gesture or animation primitive that draws nothing of its own, within the component block of `## The screen rule`. A third-party component that brings its own look is still out.
- **Navigation and typing.** It navigates only through `LinkButton` or `ListRow`, or by calling an `onPress` that the screen passes in, and it takes typed text only through the kit's fields. So `## App paths`, and the fields' `autocomplete="off"`, which asks a browser not to offer what one person typed to the next, hold for it too.
- **It adds no token.** A new colour, size or duration is a change to the kit.
- **What belongs in the kit instead.** A component any app could use, or one that does a kit component's job. A change to the kit is a framework change with its own design, short when it adds one component, icon or token, and that design adds the entry to this document.

The kit's own `src/ui/` follows the same rule against this document, except that it draws the links and the inputs itself.

## Peer packages

An app installs these beside the kit, which brings `@tanstack/react-query` and `openapi-fetch` itself and has no other dependency. Each range takes a later patch: of the version Expo SDK 58 pins, or for `@playwright/test`, which the SDK does not pin, of the kit's own. Every one with native code is in the App Store's Expo Go for that SDK; `react-dom` and `react-native-web` are the web's alone, and `@playwright/test` runs on a computer alone.

| Package | Range |
|---|---|
| `expo` | `~58.1.5` |
| `react` | `~19.3.0` |
| `react-dom` | `~19.3.0` |
| `react-native` | `~0.88.2` |
| `react-native-web` | `~0.21.4` |
| `expo-router` | `~58.1.2` |
| `react-native-safe-area-context` | `~5.11.1` |
| `react-native-svg` | `~15.16.0` |
| `@react-native-community/datetimepicker` | `~9.2.1` |
| `expo-secure-store` | `~58.0.4` |
| `expo-web-browser` | `~58.1.0` |
| `expo-crypto` | `~58.0.9` |
| `expo-network` | `~58.0.6` |
| `expo-constants` | `~58.0.16` |
| `@react-native-async-storage/async-storage` | `~2.2.0` |
| `@playwright/test` | `~1.66.1` |
