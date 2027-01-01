import { Children, isValidElement, useLayoutEffect, useRef, type ComponentRef, type JSX, type ReactNode } from 'react';
import { Platform, ScrollView, View, type ViewStyle } from 'react-native';

import { useRegionRing } from './ring';
import { useLayout, useTokens } from './theme';
import type { Space } from './types';

// on the web a group in a Row would otherwise be as wide as its longest line, and run out of the Row
const held: ViewStyle = { maxWidth: '100%' };

/** Things one under another. */
export function Stack({ gap, children }: { gap?: Space; children: ReactNode }): JSX.Element {
  const t = useTokens();

  return <View testID="Stack" style={{ flexDirection: 'column', gap: gap ?? t.space[16], ...held }}>{children}</View>;
}

const justify = { start: 'flex-start', center: 'center', between: 'space-between' } as const;

type RowProps = { gap?: Space; align?: 'start' | 'center' | 'between'; children: ReactNode };

/** Things side by side, wrapping when they do not fit. `align` places them along the row. */
export function Row({ gap, align = 'start', children }: RowProps): JSX.Element {
  const t = useTokens();

  return (
    <View
      testID="Row"
      style={{
        flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', justifyContent: justify[align],
        gap: gap ?? t.space[8], ...held,
      }}
    >
      {children}
    </View>
  );
}

/** A surface that groups content. What opens its subject is a control inside it: the card itself is not pressable. */
export function Card({ padding, children }: { padding?: 12 | 16; children: ReactNode }): JSX.Element {
  const t = useTokens();

  return (
    <View
      testID="Card"
      style={{
        backgroundColor: t.color.bg, borderWidth: t.line.border, borderStyle: 'solid', borderColor: t.color.border,
        borderRadius: t.radius, padding: padding ?? t.space[16],
      }}
    >
      {children}
    </View>
  );
}

/** Columns side by side, one child each, which become one column in a narrow window. `label` names the region that scrolls. */
export function Columns({ label, children }: { label: string; children: ReactNode }): JSX.Element {
  const t = useTokens();
  const { wide } = useLayout();
  const ring = useRegionRing();
  const scroll = useRef<ComponentRef<typeof ScrollView>>(null);
  useLayoutEffect(() => {
    // iOS keeps how far it was scrolled, and one column that does not scroll would stay off to the side
    if (!wide) scroll.current?.scrollTo({ x: 0, y: 0, animated: false });
    if (Platform.OS !== 'web') return;

    // on the element itself: given the role as a prop, react-native-web draws a `<section>` in place of the `<div>`
    const element = scroll.current as unknown as HTMLElement;
    if (wide) element.setAttribute('role', 'region');
    else element.removeAttribute('role');
  }, [wide]);

  const { columnMin, columnMax } = t.layout;
  const column: ViewStyle = wide ? { flexGrow: 1, flexBasis: 0, minWidth: columnMin, maxWidth: columnMax } : {};
  const columns = Children.toArray(children).map((child, index) => (
    // the child's own key, so that a column that changes place keeps its state
    <View key={isValidElement(child) ? child.key : index} testID="Columns.child" style={column}>{child}</View>
  ));

  // the region clips at its edge, so it is wider than its columns by the focus ring of a control that touches it
  const room = t.line.ring + t.line.ringOffset;
  const gap = t.space[16];

  // one scroll view at every width, narrow too, where nothing scrolls: another element in its place would mount every
  // column again when a phone is turned, and what was typed in it, its open dialog and its focus would go
  return (
    <ScrollView
      ref={scroll}
      horizontal={wide}
      // the web's would keep a finger on it from scrolling the page, and there `overflow` does it
      scrollEnabled={wide || Platform.OS === 'web'}
      // iOS answers a tap on the status bar only while one scroll view alone asks for it, and that is the Screen's
      scrollsToTop={false}
      testID="Columns"
      {...(wide && { 'aria-label': label, tabIndex: 0 })}
      keyboardShouldPersistTaps="handled"
      onFocus={ring.onFocus}
      onBlur={ring.onBlur}
      // as tall as its columns: a scroll view otherwise shrinks with its parent, and clips them
      style={{ flexGrow: 0, flexShrink: 0, margin: -room, ...(wide ? ring.style : { overflow: 'visible' }) }}
      contentContainerStyle={wide
        ? {
          flexDirection: 'row', gap, padding: room, flexGrow: 1, flexBasis: 0,
          // the columns shrink to this before the row scrolls
          minWidth: columns.length * columnMin + Math.max(columns.length - 1, 0) * gap + 2 * room,
        }
        : { flexDirection: 'column', gap: t.space[24], padding: room }}
    >
      {columns}
    </ScrollView>
  );
}
