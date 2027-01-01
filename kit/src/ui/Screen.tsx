import { useFocusEffect } from 'expo-router';
import { useCallback, useRef, type ComponentRef, type JSX, type ReactNode } from 'react';
import {
  AccessibilityInfo, Platform, ScrollView, Text as NativeText, View, type TextProps, type TextStyle, type ViewStyle,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { assertAppPath } from './appPath';
import { useUI } from './context';
import { claimScreen, focusTitle } from './focus';
import { KeyboardRoom } from './KeyboardRoom';
import { TextLink } from './LinkButton';
import { useLayout, useTokens } from './theme';
import { ToastRoom } from './Toast';

type ScreenProps = {
  /** the page's one level-1 heading; never empty, so pass the screen's kind word while its data has no name */
  title: string;
  /** a fixed word for the browser's title, when `title` shows data: history and shared screens keep what stands there */
  documentTitle?: string;
  /** the parent screen, which is not always the one the person came from; "Back" works on a fresh load too */
  back?: { href: string };
  /** `text` is one column for reading; `full` is the whole window, for `Columns` */
  width?: 'text' | 'full';
  /** false for a screen whose content is a `FlatList`, which scrolls itself */
  scroll?: boolean;
  children: ReactNode;
};

// each platform's name for a title; the web's is also where the kit puts focus, without a Tab stop
const heading = Platform.select<TextProps>({
  web: { role: 'heading', 'aria-level': 1, tabIndex: -1 } as TextProps,
  default: { accessibilityRole: 'header' },
});

// Focus comes here by itself, and a ring would say that there is something to press. It is the style that takes the
// browser's outline away, not a width of 0, and React Native's types do not know this one.
const bare = Platform.select({ web: { outlineStyle: 'none' }, default: {} }) as TextStyle;

/** The page container: its margins, its title, its "Back" link and its scrolling. Its children stand 16 apart. */
export function Screen({ title, documentTitle, back, width = 'text', scroll = true, children }: ScreenProps): JSX.Element {
  const { appName, hasHeader } = useUI('Screen');
  if (title === '') throw new Error('Screen needs a title');
  if (back) assertAppPath('Screen', back.href);

  const t = useTokens();
  const { wide } = useLayout();
  const insets = useSafeAreaInsets();
  const rootRef = useRef<ComponentRef<typeof View>>(null);
  const titleRef = useRef<ComponentRef<typeof NativeText>>(null);
  const tabTitle = `${documentTitle || title} — ${appName}`;

  // apart from the effect below, so that a title that changes moves no focus
  useFocusEffect(useCallback(() => {
    const release = claimScreen({ root: rootRef.current!, title: titleRef.current! });
    focusTitle();
    if (Platform.OS !== 'web') AccessibilityInfo.sendAccessibilityEvent(titleRef.current!, 'focus');

    return release;
  }, []));
  useFocusEffect(useCallback(() => {
    if (Platform.OS === 'web') document.title = tabTitle;
  }, [tabTitle]));

  const gutter = wide ? t.layout.gutterWide : t.layout.gutter;
  const fills: ViewStyle | undefined = scroll ? undefined : { flex: 1 };
  const page: ViewStyle = {
    paddingTop: t.space[24], paddingLeft: insets.left + gutter, paddingRight: insets.right + gutter,
    paddingBottom: scroll ? t.space[32] + insets.bottom : insets.bottom,
  };
  const group = <View testID="Screen.children" style={{ gap: t.space[16], ...fills }}>{children}</View>;
  const column = (
    <View
      testID="Screen.column"
      style={{ width: '100%', alignSelf: 'center', ...(width === 'text' && { maxWidth: t.layout.textMax }), ...fills }}
    >
      {back && (
        <View testID="Screen.back" style={{ marginBottom: t.space[8] }}>
          <TextLink label="Back" href={back.href} leading="back" dismissTo />
        </View>
      )}
      <NativeText
        ref={titleRef}
        testID="Screen.title"
        {...heading}
        style={{
          ...t.type.heading, fontWeight: t.weight.strong, color: t.color.text, marginBottom: t.space[24],
          ...bare,
        }}
      >
        {title}
      </NativeText>
      {/* outside the group, whose gap would make the room larger than the toast needs */}
      {scroll ? <>{group}<ToastRoom /></> : <KeyboardRoom>{group}<ToastRoom /></KeyboardRoom>}
    </View>
  );

  return (
    <View
      ref={rootRef}
      testID="Screen.root"
      // outside what scrolls, so that no text runs under the status bar
      style={{ flex: 1, backgroundColor: t.color.bg, paddingTop: hasHeader ? 0 : insets.top }}
    >
      {scroll
        ? (
          <ScrollView
            testID="Screen.content"
            automaticallyAdjustKeyboardInsets
            keyboardShouldPersistTaps="handled"
            keyboardDismissMode="interactive"
            contentContainerStyle={page}
          >
            {column}
          </ScrollView>
        )
        : <View testID="Screen.content" style={{ ...fills, ...page }}>{column}</View>}
    </View>
  );
}
