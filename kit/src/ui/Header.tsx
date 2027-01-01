import { usePathname } from 'expo-router';
import { useLayoutEffect, type JSX } from 'react';
import { Text as NativeText, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { assertAppPath } from './appPath';
import { Row } from './arrange';
import { useUI } from './context';
import { TextLink } from './LinkButton';
import { useLayout, useTokens } from './theme';

/** whether a link is to the page shown, to a page above it, or to neither */
function currentOf(href: string, path: string): 'page' | 'true' | undefined {
  if (href === path) return 'page';

  // `/` is above every page, and would always be current
  return href !== '/' && path.startsWith(`${href}/`) ? 'true' : undefined;
}

/**
 * The bar above the screens, drawn once in the root layout. `links` is a fixed list the app writes, never built from
 * data, and is empty while the person is signed out with no saved data to show.
 */
export function Header({ links }: { links: { href: string; label: string }[] }): JSX.Element {
  const { appName, registerHeader } = useUI('Header');
  links.forEach(({ href }) => assertAppPath('Header', href));

  const t = useTokens();
  const { wide } = useLayout();
  const insets = useSafeAreaInsets();
  const path = usePathname();
  const gutter = wide ? t.layout.gutterWide : t.layout.gutter;

  // before the first paint, so that no Screen is seen with the top inset twice
  useLayoutEffect(() => registerHeader(), [registerHeader]);

  return (
    <View
      testID="Header.root"
      role="banner"
      style={{
        backgroundColor: t.color.bg,
        borderBottomWidth: t.line.border, borderStyle: 'solid', borderBottomColor: t.color.border,
        paddingTop: insets.top + t.space[8], paddingBottom: t.space[8],
        paddingLeft: insets.left + gutter, paddingRight: insets.right + gutter,
      }}
    >
      <Row gap={16}>
        <NativeText testID="Header.name" style={{ ...t.type.label, fontWeight: t.weight.strong, color: t.color.text }}>
          {appName}
        </NativeText>
        <View
          testID="Header.links"
          role="navigation"
          aria-label="Main"
          // the bar is as high with no links as with one line of them
          style={{ minHeight: t.size.target, maxWidth: '100%' }}
        >
          <Row gap={16}>
            {links.map(({ href, label }) => (
              <TextLink key={href} href={href} label={label} part="Header" current={currentOf(href, path)} />
            ))}
          </Row>
        </View>
      </Row>
    </View>
  );
}
