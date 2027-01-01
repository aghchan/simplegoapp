import type { JSX, ReactNode } from 'react';
import { Text as NativeText } from 'react-native';

import { useTokens } from './theme';

type TextProps = {
  variant?: 'caption' | 'label' | 'body' | 'title';
  weight?: 'regular' | 'strong';
  tone?: 'text' | 'muted';
  children: ReactNode;
};

/** Copy. It has no `danger` tone: an error is drawn by the part that reports it, which adds a word or an icon to the colour. */
export function Text({ variant = 'body', weight = 'regular', tone = 'text', children }: TextProps): JSX.Element {
  const t = useTokens();

  return (
    <NativeText testID="Text" style={{ ...t.type[variant], fontWeight: t.weight[weight], color: t.color[tone] }}>
      {children}
    </NativeText>
  );
}

/** The title of a section or a column: level 2, because level 1 is the title that `Screen` draws. */
export function Heading({ children }: { children: string }): JSX.Element {
  const t = useTokens();

  return (
    <NativeText
      testID="Heading"
      role="heading"
      aria-level={2}
      style={{ ...t.type.title, fontWeight: t.weight.strong, color: t.color.text }}
    >
      {children}
    </NativeText>
  );
}
