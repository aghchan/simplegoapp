import type { ViewStyle } from 'react-native';

import { overlayShadow } from './drag';
import type { Tokens } from './tokens';

/** what the panel of every overlay has: its width in a window, its corners, its border and its shadow */
export function overlayPanel(t: Tokens, windowWidth: number): ViewStyle & { width: number } {
  return {
    ...overlayShadow(t), width: Math.min(windowWidth - 2 * t.space[16], t.layout.overlayMax),
    borderRadius: t.radius, borderWidth: t.line.border, borderStyle: 'solid', borderColor: t.color.border,
  };
}
