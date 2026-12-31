import { Platform, type ViewStyle } from 'react-native';

import { useTokens } from './theme';
import type { Tokens } from './tokens';

/** the shadow of what floats over the page: a dialog, a toast, an item being dragged */
export function overlayShadow(t: Tokens): ViewStyle {
  const { color, opacity, x, y, blur } = t.shadow.overlay;
  if (Platform.OS !== 'web') {
    // iOS's radius is half of what the web calls the blur; React Native halves it too when it draws a `boxShadow`
    return { shadowColor: color, shadowOpacity: opacity, shadowOffset: { width: x, height: y }, shadowRadius: blur / 2 };
  }
  const alpha = Math.round(opacity * 255).toString(16).padStart(2, '0').toUpperCase();

  return { boxShadow: `${x}px ${y}px ${blur}px ${color}${alpha}` };
}

/**
 * The four looks of a drag, for the app's own drag layer to apply: `item` to what is dragged, `origin` to the place
 * it left, `target` to the container that would take it, `line` to where it would land. `origin` does not hide the
 * item's content: that is an inner view's `opacity: 0`, so that the fill and the border stay.
 */
export function useDragStyles(): { item: ViewStyle; origin: ViewStyle; target: ViewStyle; line: ViewStyle } {
  const t = useTokens();
  const outline: ViewStyle = { outlineWidth: t.line.ring, outlineColor: t.color.primary };

  return {
    // drawn over the item's own border, so that lifting it changes no size
    item: { ...outline, outlineStyle: 'solid', outlineOffset: -t.line.border, ...overlayShadow(t) },
    origin: {
      backgroundColor: t.color.surfaceHover, borderWidth: t.line.border, borderStyle: 'dashed', borderColor: t.color.border,
    },
    target: { ...outline, outlineStyle: 'dashed' },
    line: { height: t.line.ring, backgroundColor: t.color.primary },
  };
}
