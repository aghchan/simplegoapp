import { createHash, randomBytes } from 'crypto';
import type { NetworkState } from 'expo-network';
import { act } from 'react';
import type { AppStateStatus } from 'react-native';

import type { AppClient } from '../src/client/createClient';
import type { Internals } from '../src/client/internals';

type Listener<T> = (event: T) => void;

function createSource<T>() {
  const listeners = new Set<Listener<T>>();

  return {
    tell: (event: T): void => [...listeners].forEach((listener) => listener(event)),
    listen: (listener: Listener<T>) => {
      listeners.add(listener);

      return { remove: () => void listeners.delete(listener) };
    },
    forget: (): void => listeners.clear(),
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

const keychain = new Map<string, string>();
let chainRefuses: 'read' | 'write' | 'delete' | undefined;

const askChain = (what: 'read' | 'write' | 'delete'): void => {
  if (chainRefuses === what) throw new Error(`the keychain refused a ${what}`);
};

/** in place of `expo-secure-store` */
export const secureStore = {
  WHEN_UNLOCKED_THIS_DEVICE_ONLY: 'this device only',
  getItem: (name: string): string | null => {
    askChain('read');

    return keychain.get(name) ?? null;
  },
  setItemAsync: async (name: string, value: string, _options?: object): Promise<void> => {
    askChain('write');
    keychain.set(name, value);
  },
  deleteItemAsync: async (name: string): Promise<void> => {
    askChain('delete');
    keychain.delete(name);
  },
};

/** the kit's item in the keychain */
export const chain = {
  item: (): string | null => keychain.get('sga.session') ?? null,
  refuse: (what: typeof chainRefuses): void => {
    chainRefuses = what;
  },
};

const stored = new Map<string, string>();
const written: string[] = [];
const holds: { read?: Promise<void>; write?: Promise<void> } = {};
let storageRefuses: 'read' | 'write' | 'remove' | undefined;

async function askStorage(what: 'read' | 'write' | 'remove'): Promise<void> {
  if (what !== 'remove') await holds[what];
  if (storageRefuses === what) throw new Error(`storage refused a ${what}`);
}

/** in place of `@react-native-async-storage/async-storage`, with what the kit calls */
export const asyncStorage = {
  __esModule: true,
  default: {
    getAllKeys: async (): Promise<readonly string[]> => {
      await askStorage('read');

      return [...stored.keys()];
    },
    getItem: async (name: string): Promise<string | null> => {
      await askStorage('read');

      return stored.get(name) ?? null;
    },
    setItem: async (name: string, value: string): Promise<void> => {
      await askStorage('write');
      stored.set(name, value);
      written.push(name);
    },
    multiRemove: async (names: readonly string[]): Promise<void> => {
      await askStorage('remove');
      names.forEach((name) => stored.delete(name));
    },
  },
};

function hold(what: 'read' | 'write'): () => Promise<void> {
  let letGo = (): void => {};
  holds[what] = new Promise((resolve) => {
    letGo = resolve;
  });

  return () => act(async () => {
    holds[what] = undefined;
    letGo();
  });
}

export const storage = {
  items: (): Record<string, string> => Object.fromEntries(stored),
  put: (name: string, value: string): void => void stored.set(name, value),
  refuse: (what: typeof storageRefuses): void => {
    storageRefuses = what;
  },
  /** what each returns lets them go */
  holdWrites: () => hold('write'),
  holdReads: () => hold('read'),
  /** the names written, in order */
  writes: (): string[] => [...written],
};

/** in place of `expo-crypto` */
export const expoCrypto = {
  CryptoDigestAlgorithm: { SHA256: 'SHA-256' },
  CryptoEncoding: { BASE64: 'base64' },
  getRandomBytesAsync: async (count: number): Promise<Uint8Array> => new Uint8Array(randomBytes(count)),
  digestStringAsync: async (algorithm: string, text: string, { encoding }: { encoding: 'base64' }): Promise<string> =>
    createHash(algorithm).update(text).digest(encoding),
};

type SheetResult = { type: 'cancel' } | { type: 'success'; url: string };

const opened: { address: string; returnAddress: string }[] = [];
let endSheet: ((result: SheetResult) => void) | undefined;

/** in place of `expo-web-browser` */
export const webBrowser = {
  openAuthSessionAsync: async (address: string, returnAddress: string): Promise<SheetResult> => {
    if (endSheet) throw new Error('a sheet is open already');
    opened.push({ address, returnAddress });

    return new Promise((resolve) => {
      endSheet = resolve;
    });
  },
};

const finishSheet = (result: SheetResult): Promise<void> => act(async () => {
  if (!endSheet) throw new Error('no sheet is open');
  endSheet(result);
  endSheet = undefined;
});

/** the system's sign-in sheet */
export const sheet = {
  opened: () => [...opened],
  /** as the person does */
  close: (): Promise<void> => finishSheet({ type: 'cancel' }),
  returnTo: (url: string): Promise<void> => finishSheet({ type: 'success', url }),
};

/** where the phone's server is */
export const serverUrl = 'https://a.example';

/** The app is killed and starts again: nothing of the last run goes on, and a new client has its keychain and storage. */
export function restart(): { client: AppClient<any>; internals: Internals } {
  jest.clearAllTimers();
  networks.forget();
  states.forget();
  endSheet = undefined;
  // read here, since these import what this file stands in for
  const { createClient } = jest.requireActual<typeof import('../src/client/createClient')>('../src/client/createClient');
  const { internalsOf } = jest.requireActual<typeof import('../src/client/internals')>('../src/client/internals');
  const client = createClient<any>({ serverUrl });

  return { client, internals: internalsOf(client) };
}

export function resetPhone(): void {
  online = true;
  keychain.clear();
  chainRefuses = undefined;
  stored.clear();
  written.length = 0;
  holds.read = undefined;
  holds.write = undefined;
  storageRefuses = undefined;
  opened.length = 0;
  endSheet = undefined;
}

export const setNetwork = (next: boolean): Promise<void> => act(async () => {
  online = next;
  networks.tell({ isConnected: next });
});

const turn = (...next: AppStateStatus[]): Promise<void> => act(async () => next.forEach(states.tell));
export const sendToBack = (): Promise<void> => turn('inactive', 'background');
export const returnToFront = (): Promise<void> => turn('inactive', 'active');
/** the person leaves the app and comes back to it */
export const bringToFront = (): Promise<void> => turn('inactive', 'background', 'inactive', 'active');
