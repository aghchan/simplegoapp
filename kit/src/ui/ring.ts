import { useState } from 'react';
import { Platform, type FocusEvent, type ViewStyle } from 'react-native';

import { useTokens } from './theme';
import type { Tokens } from './tokens';

/** the focus ring of a control, clear of its edge */
export function controlRing(t: Tokens): ViewStyle {
  return { outlineWidth: t.line.ring, outlineStyle: 'solid', outlineColor: t.color.focus, outlineOffset: t.line.ringOffset };
}

/** the focus ring of a full-width row or a scrolling region, inside its edge, where nothing clips it */
export function rowRing(t: Tokens): ViewStyle {
  return { ...controlRing(t), outlineOffset: -t.line.ring };
}

type RegionRing = { onFocus: (event: FocusEvent) => void; onBlur: () => void; style: ViewStyle };

/** the ring of a scrolling region that is a Tab stop: there only when the region itself was focused from the keyboard */
export function useRegionRing(): RegionRing {
  const t = useTokens();
  const [shown, setShown] = useState(false);

  return {
    // the focus of a control inside bubbles here, and then the region does not match
    onFocus: ({ currentTarget }) => {
      setShown(Platform.OS === 'web' && (currentTarget as unknown as HTMLElement).matches(':focus-visible'));
    },
    onBlur: () => setShown(false),
    // 0 keeps the browser from drawing an outline of its own
    style: shown ? rowRing(t) : { outlineWidth: 0 },
  };
}
