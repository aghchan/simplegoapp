import type { ComponentRef, RefObject } from 'react';
import type { PressableProps, View } from 'react-native';

type State = { inert: boolean; busy?: boolean; disabled?: boolean };

/** The props of a Pressable that does nothing: for the moment when `inert`, and out of reach when `disabled`. */
export function useInert(
  _: RefObject<ComponentRef<typeof View> | null>,
  { inert, busy, disabled }: State,
): Partial<PressableProps> {
  if (disabled) return { disabled };

  return { 'aria-disabled': inert || undefined, 'aria-busy': busy || undefined };
}
