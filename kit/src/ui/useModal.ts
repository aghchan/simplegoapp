import { useIsFocused } from 'expo-router';
import { useCallback, useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react';
import { Platform, type Animated } from 'react-native';

import { useUI, type UI } from './context';
import { useTokens } from './theme';
import { usePresence } from './usePresence';

// iOS presents one Modal at a time, and React Native takes a second to be up although it never appeared. The web's stack.
const takesTurns = Platform.OS === 'ios';

/** The dialogs that are open, in the order they opened. It is apart from React's state, as the toast's height is. */
export function createDialogTurns(): UI['dialogTurns'] {
  let turns: object[] = [];
  const listeners = new Set<() => void>();
  const set = (next: object[]) => {
    turns = next;
    listeners.forEach((listener) => listener());
  };

  return {
    first: () => turns[0],
    join: (dialog) => {
      if (!turns.includes(dialog)) set([...turns, dialog]);
    },
    leave: (dialog) => {
      if (turns.includes(dialog)) set(turns.filter((other) => other !== dialog));
    },
    subscribe: (listener) => {
      listeners.add(listener);

      return () => listeners.delete(listener);
    },
  };
}

/** Whether the screen this is on is the one on show: true outside every screen, where `useIsFocused` only throws. */
function useScreenShows(): boolean {
  try {
    return useIsFocused();
  } catch {
    return true;
  }
}

type ModalState = {
  /** whether the Modal is in the tree at all */
  mounted: boolean;
  /** the Modal's `visible`; `live` and `progress` are as `usePresence`'s */
  visible: boolean;
  live: boolean;
  progress: Animated.Value;
  /** the Modal's `onDismiss` */
  onDismiss: () => void;
};

/**
 * How a dialog's Modal comes and goes. On iOS an open dialog waits, unmounted, until those that opened before it have
 * been dismissed. It joins them only while its screen has focus: iOS presents nothing from a screen that another covers,
 * so there it would hold the turn unseen. One that is up when its screen is covered stays up, and keeps its turn. A Modal
 * that has left is kept with `visible` false until iOS says it has gone, because one that unmounts is told nothing.
 */
export function useModal(open: boolean): ModalState {
  const { dialogTurns: turns } = useUI('Dialog');
  const { exit } = useTokens().motion;
  const [me] = useState(() => ({}));
  const isFirst = () => turns.first() === me;
  const mine = useSyncExternalStore(turns.subscribe, isFirst, isFirst) || !takesTurns;
  const shows = useScreenShows() || !takesTurns;
  const [dismissing, setDismissing] = useState(false);
  const [wasPresent, setWasPresent] = useState(false);
  const { present, live, progress } = usePresence(open && mine && !dismissing && (shows || wasPresent));
  if (wasPresent !== present) {
    setWasPresent(present);
    setDismissing(takesTurns && !present);
  }

  const mounted = present || dismissing;
  const onDismiss = useCallback(() => {
    turns.leave(me);
    setDismissing(false);
  }, [turns, me]);

  // one that opens again while iOS dismisses it takes a new turn, after those that wait
  useLayoutEffect(() => {
    if (!takesTurns || dismissing) return;
    if (open && shows) turns.join(me);
    else if (!present) turns.leave(me);
  }, [open, shows, present, dismissing, turns, me]);

  // A Modal that was never up is never dismissed, and must not hold up the rest. The dismissal has no animation, so this
  // is ample time for it.
  useEffect(() => {
    if (!dismissing) return undefined;
    const timer = setTimeout(onDismiss, exit);

    return () => clearTimeout(timer);
  }, [dismissing, exit, onDismiss]);

  const holds = useRef(false);
  const leaving = useRef<ReturnType<typeof setTimeout>>(undefined);
  useLayoutEffect(() => {
    holds.current = takesTurns && mounted;
  }, [mounted]);
  useLayoutEffect(() => {
    // an Activity that is hidden and shown again runs these anew, on the dialog that was there
    clearTimeout(leaving.current);

    return () => {
      if (holds.current) leaving.current = setTimeout(() => turns.leave(me), exit);
      else turns.leave(me);
    };
  }, [turns, me, exit]);

  return { mounted, visible: present, live, progress, onDismiss };
}
