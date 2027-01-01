import type { QueryClient } from '@tanstack/react-query';
import createApi, { type Client } from 'openapi-fetch';

import { createAuth } from './auth';
import { followDevice } from './follow';
import { keepInternals } from './internals';
import { apiOrigin } from './origin';
import { createQueries } from './queries';
import type { SignInError } from './reasons';
import { createSend } from './send';
import { createSession } from './session';

/**
 * - `loading`, on the web alone: the first check of who is signed in runs, a retry of it, or the check of a page the
 *   browser kept
 * - `unreachable`, on the web alone: that check got no usable answer
 * - `signedOut`: `saved` says that this phone shows the last person's data, `ended` that a `401` ended the session,
 *   `hereOnly` that "Sign out everywhere" ended this session and perhaps no other, and `reason` why the last sign-in
 *   did not work
 */
export type AuthState =
  | { status: 'loading' }
  | { status: 'unreachable' }
  | { status: 'signedOut'; saved: boolean; ended?: true; hereOnly?: true; reason?: SignInError }
  | { status: 'signedIn'; subject: string; email: string };

export interface Auth {
  getState(): AuthState;
  subscribe(listener: () => void): () => void;
  /** asks the server who is signed in */
  refresh(): Promise<void>;
  /** ends with the attempt, whatever came of it; `returnPath`, on the web alone, is where the person comes back to */
  signIn(returnPath?: string): Promise<void>;
  /** rejects with the `ApiError` when the server did not do it, and nothing has changed then */
  signOut(): Promise<void>;
  signOutEverywhere(): Promise<void>;
}

export interface AppClient<Paths extends {}> {
  api: Client<Paths>;
  auth: Auth;
  queries: QueryClient;
}

/** An app's one client. It makes no request by itself. `serverUrl` is the phone's: the web asks the page's own origin. */
export function createClient<Paths extends {}>({ serverUrl }: { serverUrl: string }): AppClient<Paths> {
  const origin = apiOrigin(serverUrl);
  const session = createSession();
  const { send, waking } = createSend(session, origin);
  const queries = createQueries();
  const api = createApi<Paths>({ baseUrl: `${origin}/v1`, fetch: (request) => send(request) });
  const { auth, internals } = createAuth({ origin, send, session, queries });
  const client = { api, auth, queries };

  keepInternals(client, {
    ...internals,
    waking,
    attach: (shell) => {
      const unfollow = followDevice();
      const detach = internals.attach(shell);

      return () => {
        detach();
        unfollow();
      };
    },
  });

  return client;
}
