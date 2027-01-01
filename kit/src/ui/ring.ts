import { useCallback, useLayoutEffect, useState, type ComponentRef, type RefObject } from 'react';
import { Platform, type FocusEvent, type ScrollView, type ViewStyle } from 'react-native';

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

type ScrollStop = Partial<RegionRing> & { style: ViewStyle; tabIndex?: 0; onLayout?: () => void; onContentSizeChange?: () => void };

/**
 * The props of a scroll view that the keyboard can scroll: on the web it is a Tab stop, with that ring, while what it
 * holds overflows it. With `stops` false it never is one.
 */
export function useScrollStop(ref: RefObject<ComponentRef<typeof ScrollView> | null>, stops = true): ScrollStop {
  const ring = useRegionRing();
  const [overflows, setOverflows] = useState(false);
  const measured = Platform.OS === 'web' && stops;
  const measure = useCallback(() => {
    const element = ref.current as unknown as HTMLElement | null;
    setOverflows(element !== null && element.scrollHeight > element.clientHeight);
  }, [ref]);

  // after every render too, because the observers below answer only once the page has been drawn
  useLayoutEffect(() => {
    if (measured) measure();
  });

  if (!measured) return { style: {} };

  return { onLayout: measure, onContentSizeChange: measure, ...(overflows ? { tabIndex: 0, ...ring } : { style: {} }) };
}
