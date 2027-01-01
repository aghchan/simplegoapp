import { Platform } from 'react-native';

import { ApiError } from './error';
import { requestLimit, wakingAfter } from './limits';
import type { Session } from './session';
import { createStore, type Store } from './store';

export type SendOptions = {
  signal?: AbortSignal;
  /** the caller reads its `401` itself */
  own401?: boolean;
  /** in place of the session's; `null` sends none. The request then belongs to no session. */
  token?: string | null;
};
export type Send = (request: Request, options?: SendOptions) => Promise<Response>;

const unsent = new WeakSet<object>();

/** Whether this is the `ended` of a request that a signed-out phone refused before sending it, and of no session that ended meanwhile. */
export const wasNeverSent = (error: unknown): boolean => typeof error === 'object' && error !== null && unsent.has(error);

/**
 * The one way a request leaves the kit. `send` rejects with an `ApiError`, or with the caller's own reason when the
 * caller aborts, and never retries. `waking` says whether a request has waited past `wakingAfter`.
 *
 * `origin` is the app's own server, and empty on the web, where that is the page's. A request to any other address gets
 * no credential, and its `401` is an answer like any other: it says nothing of the session. So is the `401` of another
 * address that the app's own server sent the request on to.
 */
export function createSend(session: Session, origin: string): { send: Send; waking: Store<boolean> } {
  const isOwn = (address: string): boolean => new URL(address).origin === new URL(origin || window.location.origin).origin;

  const waking = createStore(false);
  let late = 0;
  const countLate = (change: 1 | -1): void => {
    late += change;
    waking.set(late > 0);
  };

  const send: Send = async (request, { signal, own401 = false, token } = {}) => {
    const { id, token: held, signal: ended } = session.current();
    const belongs = token === undefined;
    const own = isOwn(request.url);
    const init: RequestInit = {};
    if (Platform.OS === 'web') {
      init.credentials = 'same-origin';
    } else if (own) {
      if (belongs && held === undefined) {
        const refusal = new ApiError('ended');
        unsent.add(refusal);
        throw refusal;
      }
      const credential = belongs ? held : token;
      init.headers = new Headers(request.headers);
      if (credential) init.headers.set('Authorization', `Bearer ${credential}`);
    }

    const callers = [signal, request.signal].filter((caller) => !!caller);
    const gone = callers.find((caller) => caller.aborted);
    if (gone) throw gone.reason;

    const controller = new AbortController();
    const undo: (() => void)[] = [];
    // `fetch` may be slow to follow its signal, or its body may, so nothing waits for that
    const stopped = new Promise<never>((_, reject) => {
      const stop = (reason: unknown): void => {
        reject(reason);
        controller.abort();
      };
      const follow = (source: AbortSignal, read: () => unknown): void => {
        const listener = () => stop(read());
        source.addEventListener('abort', listener);
        undo.push(() => source.removeEventListener('abort', listener));
      };
      callers.forEach((caller) => follow(caller, () => caller.reason));
      if (belongs) follow(ended, () => new ApiError('ended'));

      const limit = setTimeout(() => stop(new ApiError('timeout')), requestLimit);
      const patience = setTimeout(() => {
        countLate(1);
        undo.push(() => countLate(-1));
      }, wakingAfter);
      undo.push(() => clearTimeout(limit), () => clearTimeout(patience));
    });

    const ask = async () => {
      try {
        const response = await fetch(request, { ...init, signal: controller.signal });

        return { response, body: await response.text() };
      } catch {
        throw new ApiError('network');
      }
    };

    try {
      const { response, body } = await Promise.race([stopped, ask()]);
      const { status, statusText, headers } = response;
      // a redirect that `fetch` followed may have ended at another host; where the platform names none, it is the one asked
      const theirs = own && (!response.url || isOwn(response.url));
      if (status === 401 && theirs && !own401) {
        if (belongs) session.refuse(id);
        throw new ApiError('ended');
      }
      // a page from the host, and not an answer of this API
      if (status === 200 && body && !/\bjson\b/i.test(headers.get('Content-Type') ?? '')) throw new ApiError('network');

      return new Response(body || null, { status, statusText, headers });
    } finally {
      undo.forEach((run) => run());
    }
  };

  return { send, waking };
}
