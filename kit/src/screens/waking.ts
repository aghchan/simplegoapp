import { useEffect, useState } from 'react';

import { useConnection } from '../client';
import { wakingAfter } from '../client/limits';

export const wakingWord = 'Still waiting.';
export const wakingRest = 'The server may be waking up, which can take a minute.';
/** what every wait on a sleeping server says once it has lasted `wakingAfter` */
export const wakingLine = `${wakingWord} ${wakingRest}`;

/** true once `active` has held for `wakingAfter` */
export function useWaited(active: boolean): boolean {
  const [waited, setWaited] = useState(false);

  useEffect(() => {
    if (!active) return undefined;
    const timer = setTimeout(() => setWaited(true), wakingAfter);

    return () => {
      clearTimeout(timer);
      setWaited(false);
    };
  }, [active]);

  return active && waited;
}

/**
 * True from the moment the server seems to be waking up, until `active` ends. A request stops counting a moment before
 * its answer is drawn, and between two tries, and the words before the line would be read out again there.
 */
export function useWakingWhile(active: boolean): boolean {
  const { waking } = useConnection();
  const [held, setHeld] = useState(false);
  const isLong = active && (held || waking);
  if (isLong !== held) setHeld(isLong);

  return isLong;
}
