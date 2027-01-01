import { onlineManager } from '@tanstack/react-query';
import { useCallback, useSyncExternalStore } from 'react';

import { useToast } from '../ui';
import type { Action } from '../ui/types';
import { useClient } from './context';
import type { Auth, AuthState } from './createClient';
import { ApiError } from './error';
import { wasNeverSent } from './send';
import type { Store } from './store';

export const useStore = <T>({ subscribe, get }: Pick<Store<T>, 'subscribe' | 'get'>): T => useSyncExternalStore(subscribe, get);

/** who is signed in, and what the person can do about it */
export function useAuth(): AuthState & Pick<Auth, 'signIn' | 'signOut' | 'signOutEverywhere'> {
  const { subscribe, getState, signIn, signOut, signOutEverywhere } = useClient('useAuth').client.auth;

  return { ...useStore({ subscribe, get: getState }), signIn, signOut, signOutEverywhere };
}

const network = {
  subscribe: (listener: () => void) => onlineManager.subscribe(listener),
  get: () => onlineManager.isOnline(),
};

/** `online`: the device has a network. `waking`: a request has waited so long that the server may be waking up. */
export function useConnection(): { online: boolean; waking: boolean } {
  const { waking } = useClient('useConnection').internals;

  return { online: useStore(network), waking: useStore(waking) };
}

/**
 * For an action that failed and has no place of its own on the screen: it shows the screen's `message`, and the function
 * it returns removes it. A request that ended with the session shows nothing. One that a phone never sent, because
 * nobody is signed in over its saved data, shows the kit's own sentence in the screen's place, and no action. While the
 * state is still `signedIn` the phone is clearing itself after a sign-out, and that one shows nothing either.
 */
export function useFailure(): (error: unknown, message: string, action?: Action) => () => void {
  const { getState } = useClient('useFailure').client.auth;
  const { show } = useToast();

  return useCallback((error, message, action) => {
    if (wasNeverSent(error) && getState().status === 'signedOut') return show({ message: 'Sign in to do this.', kind: 'failed' });
    if (error instanceof ApiError && error.kind === 'ended') return () => {};

    return show({ message, kind: 'failed', action });
  }, [show, getState]);
}
