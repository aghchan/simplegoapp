import type { NetworkState } from 'expo-network';
import { act } from 'react';
import type { AppStateStatus } from 'react-native';

type Listener<T> = (event: T) => void;

function createSource<T>() {
  const listeners = new Set<Listener<T>>();

  return {
    tell: (event: T): void => [...listeners].forEach((listener) => listener(event)),
    listen: (listener: Listener<T>) => {
      listeners.add(listener);

      return { remove: () => void listeners.delete(listener) };
    },
  };
}

const networks = createSource<NetworkState>();
const states = createSource<AppStateStatus>();
let online = true;

/** in place of `expo-network` */
export const network = {
  getNetworkStateAsync: async (): Promise<NetworkState> => ({ isConnected: online }),
  addNetworkStateListener: networks.listen,
};

/** in place of React Native's own */
export const appState = {
  __esModule: true,
  default: {
    currentState: 'active',
    addEventListener: (type: string, listener: Listener<AppStateStatus>) =>
      (type === 'change' ? states.listen(listener) : { remove: () => {} }),
  },
};

export function resetPhone(): void {
  online = true;
}

export const setNetwork = (next: boolean): Promise<void> => act(async () => {
  online = next;
  networks.tell({ isConnected: next });
});

/** the person leaves the app and comes back to it */
export const bringToFront = (): Promise<void> => act(async () => {
  (['inactive', 'background', 'inactive', 'active'] as const).forEach(states.tell);
});
