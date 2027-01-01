import { useLayoutEffect, type ComponentRef, type RefObject } from 'react';
import type { PressableProps, View } from 'react-native';

type State = { inert: boolean; busy?: boolean; disabled?: boolean };

/**
 * The props of a Pressable that does nothing: for the moment when `inert`, and out of reach when `disabled`.
 * react-native-web turns `aria-disabled` into the native `disabled`, with which a browser takes the focus away, so an
 * inert control gets the attribute on its element instead.
 */
export function useInert(
  ref: RefObject<ComponentRef<typeof View> | null>,
  { inert, busy, disabled }: State,
): Partial<PressableProps> {
  useLayoutEffect(() => {
    const element = ref.current as unknown as HTMLElement | null;
    if (inert) element?.setAttribute('aria-disabled', 'true');
    // while it is disabled the attribute is React's
    else if (!disabled) element?.removeAttribute('aria-disabled');
  }, [ref, inert, disabled]);

  return disabled ? { disabled } : { 'aria-busy': busy || undefined };
}
