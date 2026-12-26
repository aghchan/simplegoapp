import { Link } from 'expo-router';
import { useRef, type ComponentRef, type JSX } from 'react';
import { Linking, Platform, Pressable, Text as NativeText, View, type PressableProps } from 'react-native';

import { assertAppPath } from './appPath';
import { useUI } from './context';
import { hugRoot, hugTarget, type PressState, shade } from './control';
import { useKeepFocus } from './focus';
import { Drawing } from './Icon';
import { icons } from './icons';
import { Text } from './Text';
import { useTokens } from './theme';
import type { IconName } from './types';

export type LinkTarget = { href: string; external?: boolean } | { onPress: () => void };

type Face = {
  label: string;
  part?: 'LinkButton' | 'Header';
  /** an icon before the label */
  leading?: IconName;
  /** the page itself, or a page under it */
  current?: 'page' | 'true';
};

const ids = {
  LinkButton: { root: 'LinkButton.root', fill: 'LinkButton.fill', label: 'LinkButton.label', icon: 'LinkButton.icon' },
  Header: { root: 'Header.item', fill: 'Header.link', label: 'Header.label', icon: 'Header.icon' },
};

/** the props react-native-web's View takes for an `<a>`, which React Native's types do not know */
type Anchor = { href?: string; hrefAttrs?: { target: string; rel: string } };

type LinkFaceProps = Face & { trailing?: IconName } & Anchor & Omit<PressableProps, 'children' | 'style'>;

/** What every link looks like. The router's Link hands its own props to its child, and the rest of them go to the Pressable. */
function LinkFace({ label, part = 'LinkButton', leading, trailing, current, ...rest }: LinkFaceProps): JSX.Element {
  const t = useTokens();
  const ref = useRef<ComponentRef<typeof View>>(null);
  useKeepFocus(ref);
  const id = ids[part];
  const marked = Platform.OS === 'web' ? { 'aria-current': current } : { 'aria-selected': current && true };

  return (
    <View testID={id.root} style={hugRoot}>
      <Pressable
        {...rest}
        {...marked}
        ref={ref}
        testID={id.fill}
        style={(state: PressState) => ({
          ...hugTarget(t, state),
          flexDirection: 'row', alignItems: 'center', gap: t.space[8], paddingVertical: t.space[8],
        })}
      >
        {(state: PressState) => {
          const colour = t.color[shade(state, ['primary', 'primaryHover', 'primaryPressed'])];
          const icon = (name: IconName) => <Drawing testID={id.icon} node={icons[name]} size={t.size.icon} colour={colour} />;

          return (
            <>
              {leading && icon(leading)}
              <NativeText
                testID={id.label}
                style={{
                  ...t.type[part === 'Header' ? 'label' : 'body'],
                  flexShrink: 1, minWidth: 0,
                  fontWeight: current ? t.weight.strong : t.weight.regular,
                  color: current ? t.color.text : colour,
                  textDecorationLine: current ? 'none' : 'underline',
                }}
              >
                {label}
              </NativeText>
              {trailing && icon(trailing)}
            </>
          );
        }}
      </Pressable>
    </View>
  );
}

/** The start is read as text, because a browser reads `https:x.example` as a path of the page's own site. */
function isAddress(href: string): boolean {
  if (!href.startsWith('https://')) return false;
  try {
    // React Native's URL refuses less than a browser's, and gives an address with no host an empty one
    return new URL(href).hostname !== '';
  } catch {
    return false;
  }
}

/** For the kit alone: a link or a text action, whose caller has checked that an internal `href` is an app path. */
export function TextLink({ dismissTo, ...props }: LinkTarget & Face & { dismissTo?: boolean }): JSX.Element {
  if ('onPress' in props) {
    const { onPress, ...face } = props;

    return <LinkFace {...face} role="button" onPress={() => onPress()} />;
  }

  const { href, external, ...face } = props;
  if (!external) return <Link href={href} dismissTo={dismissTo} asChild><LinkFace {...face} /></Link>;
  if (!isAddress(href)) return <Text>{face.label}</Text>;

  return <ExternalLink {...face} href={href} />;
}

/** A link that leaves the app: a plain anchor on the web, and on iOS a press that says so when nothing opens. */
function ExternalLink({ href, ...face }: Face & { href: string }): JSX.Element {
  const { show } = useUI('LinkButton');
  const withdraw = useRef<() => void>(undefined);
  const open = () => {
    // the failure of the last press, which this one may undo
    withdraw.current?.();
    Linking.openURL(href).catch(() => {
      withdraw.current = show({ kind: 'failed', message: "Couldn't open the link." });
    });
  };
  const opens = Platform.OS === 'web' ? { href, hrefAttrs: { target: '_blank', rel: 'noopener noreferrer' } } : { onPress: open };

  return <LinkFace {...face} {...opens} role="link" aria-label={`${face.label}, opens in the browser`} trailing="external" />;
}

/**
 * An action drawn as a link: a link with `href`, a button with `onPress`. An `href` is a path inside the app, and throws
 * when it is not. With `external` it is another site's address, which starts with `https://`; one that is no such
 * address draws the label as plain text.
 */
export function LinkButton(props: { label: string } & LinkTarget): JSX.Element {
  useUI('LinkButton');
  if ('href' in props && !props.external) assertAppPath('LinkButton', props.href);

  return <TextLink {...props} />;
}
