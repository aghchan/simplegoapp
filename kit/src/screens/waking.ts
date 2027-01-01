import { useEffect, useState } from 'react';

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
