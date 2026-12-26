import type { JSX } from 'react';
import { Text, View } from 'react-native';

import { useAnnounced } from './context';
import { LinkButton } from './LinkButton';
import { useTokens } from './theme';
import type { Action } from './types';

type BannerProps = {
  /** what holds, as a sentence of its own: it ends with a full stop */
  word: string;
  message?: string;
  action?: Action;
};

/**
 * A line that stays while its condition holds. It is announced when it appears and when its text changes, so a screen
 * whose `action` starts again removes it or changes its `message`: a second failure is then heard too.
 */
export function Banner({ word, message, action }: BannerProps): JSX.Element {
  const t = useTokens();
  const text = message ? `${word} ${message}` : word;
  useAnnounced(text, false);

  return (
    <View
      testID="Banner.root"
      style={{
        // the action goes under the text when both do not fit on a line
        flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: t.space[8],
        paddingVertical: t.space[12], paddingHorizontal: t.space[16], borderRadius: t.radius, backgroundColor: t.color.bannerBg,
      }}
    >
      <Text
        testID="Banner.text"
        style={{ ...t.type.body, fontWeight: t.weight.regular, color: t.color.bannerText, flexShrink: 1, minWidth: 0 }}
      >
        {text}
      </Text>
      {action && (
        <View testID="Banner.action" style={{ maxWidth: '100%' }}><LinkButton label={action.label} onPress={action.onPress} /></View>
      )}
    </View>
  );
}
