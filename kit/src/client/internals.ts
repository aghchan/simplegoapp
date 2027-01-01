import type { AppClient } from './createClient';
import type { Store } from './store';

/** what the client needs of `AppRoot` */
export type Shell = {
  dismissToast(): void;
  /** with no animation, so that the next drawing has nothing of it */
  clearToast(): void;
  /** to `/`, with nothing behind it */
  goHome(): void;
};

/** `opening`: the saved copy is being opened. `moving`: another person is signing in. */
export type Phase = 'open' | 'opening' | 'moving';

/** What the kit's own screens use of a client and no app does, so the package does not export it. */
export type Internals = {
  phase: Store<Phase>;
  waking: Store<boolean>;
  /** an attempt to sign in is under way, whichever screen started it */
  signingIn: Store<boolean>;
  /** signed out, with saved data to show */
  showsSaved(): boolean;
  /** `AppRoot` is mounted: the first check and the listeners start, until what this returns is called */
  attach(shell: Shell): () => void;
  /** ends a sign-in whose sheet has not opened; the web has none */
  leaveSignIn(): void;
};

const kept = new WeakMap<object, Internals>();

export const keepInternals = (client: AppClient<any>, internals: Internals): void => void kept.set(client, internals);

export function internalsOf(client: AppClient<any>): Internals {
  const internals = kept.get(client);
  if (!internals) throw new Error('this client was not made by createClient');

  return internals;
}
