import { createContext, useContext, type RefObject } from 'react';

import type { AppClient } from './createClient';
import type { Internals } from './internals';

type Held = {
  client: AppClient<any>;
  internals: Internals;
  /** the address that "Sign in" was pressed on, while `/signin` is open */
  kept: RefObject<string | undefined>;
};

/** `AppRoot` gives it its value */
export const ClientContext = createContext<Held | undefined>(undefined);

/** throws `<name> must be used inside AppRoot` */
export function useClient(name: string): Held {
  const held = useContext(ClientContext);
  if (!held) throw new Error(`${name} must be used inside AppRoot`);

  return held;
}
