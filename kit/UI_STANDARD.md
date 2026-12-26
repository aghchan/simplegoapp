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
