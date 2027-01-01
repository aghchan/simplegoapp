import { useRef, type KeyboardEvent } from 'react';
import { Platform } from 'react-native';

import type { Option } from './types';

/** throws `<component>: duplicate option at <index>`, the place of the second of two options with one value */
export function assertUnique(component: string, options: Option[]): void {
  const seen = new Set<string>();
  options.forEach(({ value }, index) => {
    if (seen.has(value)) throw new Error(`${component}: duplicate option at ${index}`);
    seen.add(value);
  });
}

type OptionKeys = {
  /** Enter and Space */
  choose: () => void;
  /** for each key that moves to another option, how it does */
  moves: Record<string, () => void>;
};

/** whether a key is pressed with none that makes a shortcut of it: Alt and an arrow go back a page */
export const isPlain = ({ altKey, ctrlKey, metaKey, shiftKey }: KeyboardEvent): boolean =>
  !altKey && !ctrlKey && !metaKey && !shiftKey;

/**
 * The props with which an option answers the keyboard, on the web alone. It chooses when the key comes up, and only when
 * the key went down on this option: the Enter that opened a dialog may still be down when focus is on an option, and one
 * that closes it would open it again. react-native-web's own answer knows neither, nor Space on what is no button, so
 * these take the keys before it sees them.
 */
export function useOptionKeys({ choose, moves }: OptionKeys): object {
  const down = useRef<string>(undefined);
  if (Platform.OS !== 'web') return {};

  return {
    onKeyDownCapture: (event: KeyboardEvent) => {
      const { key, repeat } = event;
      const chooses = key === 'Enter' || key === ' ';
      const move = isPlain(event) ? moves[key] : undefined;
      if (!chooses && !move) return;

      // neither the page nor the list scrolls
      event.preventDefault();
      event.stopPropagation();
      if (chooses && !repeat) down.current = key;
      move?.();
    },
    onKeyUp: ({ key }: KeyboardEvent) => {
      if (down.current !== key) return;
      down.current = undefined;
      choose();
    },
  };
}
