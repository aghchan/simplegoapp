import { useEffect, useLayoutEffect, useState } from 'react';
import { Animated, Easing, Platform } from 'react-native';

import { useMotion } from './context';
import { useTokens } from './theme';

/**
 * How an overlay comes and goes. `present`: it is still drawn; `live`: it is open, so its presses act; `progress`:
 * from 0, out of sight, to 1. What takes it away is a timer and not the end of the animation, which a device may never
 * report; with no exit time it leaves in the update that closes it.
 */
export function usePresence(open: boolean): { present: boolean; live: boolean; progress: Animated.Value } {
  const { enter, exit } = useMotion();
  const { easeOut, easeIn } = useTokens().motion;
  const [progress] = useState(() => new Animated.Value(0));
  const [wasOpen, setWasOpen] = useState(open);
  const [leaving, setLeaving] = useState(false);
  if (wasOpen !== open) {
    setWasOpen(open);
    setLeaving(!open && exit > 0);
  }

  useEffect(() => {
    if (!leaving) return undefined;
    const timer = setTimeout(() => setLeaving(false), exit);

    return () => clearTimeout(timer);
  }, [leaving, exit]);

  // before the first paint, so that with no motion it is never seen half there
  useLayoutEffect(() => {
    const [toValue, duration, curve] = open ? [1, enter, easeOut] as const : [0, exit, easeIn] as const;
    if (duration === 0) progress.setValue(toValue);
    else {
      Animated.timing(progress, {
        toValue, duration, easing: Easing.bezier(...curve), useNativeDriver: Platform.OS !== 'web',
      }).start();
    }
  }, [open, enter, exit, easeOut, easeIn, progress]);

  return { present: open || leaving, live: open, progress };
}
