import type { ViewStyle } from 'react-native';

import { controlRing } from './ring';
import type { Tokens } from './tokens';

/** what a Pressable tells its style; the web alone knows the last two */
export type PressState = { pressed: boolean; hovered?: boolean; focused?: boolean };

/** the value of the look a control has now: a press shows over a hover */
export const shade = <const T>({ pressed, hovered }: PressState, [rest, hover, press]: readonly [T, T, T]): T => {
  if (pressed) return press;

  return hovered ? hover : rest;
};

/** The root of a control that hugs its content. It has no `alignSelf`, which would undo the centring of a Row. */
export const hugRoot: ViewStyle = { maxWidth: '100%' };

/** the pressable inside that root: as wide as its content, and at least the smallest target */
export function hugTarget(t: Tokens, { focused }: PressState): ViewStyle {
  return {
    alignSelf: 'flex-start', maxWidth: '100%', minHeight: t.size.target, minWidth: t.size.target, borderRadius: t.radius,
    ...(focused && controlRing(t)),
  };
}
