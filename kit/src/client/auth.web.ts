import type { QueryClient } from '@tanstack/react-query';

import type { Auth, AuthState } from './createClient';
import { answerError, ApiError } from './error';
import { drawNow } from './flush';
import type { Internals, Phase, Shell } from './internals';
import { requestLimit } from './limits';
import { page } from './page';
import { isPerson, type Person } from './person';
import { readReason, type SignInError } from './reasons';
import type { Send } from './send';
import type { Session } from './session';
import { createStore } from './store';
import { openTabs, type TabMessage } from './tabs';

export type AuthDeps = { origin: string; send: Send; session: Session; queries: QueryClient };

const signedOut = { status: 'signedOut', saved: false } as const;

function returnAddress(): string {
  const [path, query] = [page.path(), page.query()];
  if (path === '/signin') return query.get('return') || '/';

  return [path, query.toString()].filter(Boolean).join('?');
}

/** what it returns ends it */
function listen(target: EventTarget, type: string, listener: (event: Event) => void): () => void {
  target.addEventListener(type, listener);

  return () => target.removeEventListener(type, listener);
}

/** Sign-in by the server's cookie, which no script sees. */
export function createAuth({ origin, send, session, queries }: AuthDeps): { auth: Auth; internals: Omit<Internals, 'waking'> } {
  const state = createStore<AuthState>({ status: 'loading' });
  const phase = createStore<Phase>('open');
  const signingIn = createStore(false);
  /** whose session and data this page holds. The state does not always say: a page kept for Back is `loading`. */
  let holder: string | undefined;
  /** who this page was last signed in as. Nothing forgets it: the address and the page itself stay theirs. */
  let last: string | undefined;
  let shell: Shell | undefined;
  let tabs: ReturnType<typeof openTabs> | undefined;
  let checking: { settled: Promise<void>; drop(): void } | undefined;
  /** another tab spoke since the running check was sent */
  let outdated = false;
  let press: { ended: Promise<void>; end(reason?: SignInError): void } | undefined;
  /** the person has left the page, which the browser may keep for Back */
  let away = false;
  /** the sign-outs in flight */
  const leaving = new Set<{ everywhere: boolean }>();

  const dropCheck = (): void => {
    checking?.drop();
    checking = undefined;
  };

  /** `told`: by another tab. `everywhere`: the server has ended every session. */
  const end = (cause: 'signout' | 'expired', { told = false, everywhere = false } = {}): void => {
    if (holder === undefined) return;
    const asked = [...leaving];
    const ended = asked.length > 0 ? 'signout' : cause;
    const hereOnly = !everywhere && asked.some((signOut) => signOut.everywhere);

    holder = undefined;
    dropCheck();
    session.end();
    shell?.dismissToast();
    if (ended === 'signout') shell?.goHome();
    queries.clear();
    if (!told) tabs?.tell({ ended });
    state.set({ ...signedOut, ...(ended === 'expired' && { ended: true }), ...(hereOnly && { hereOnly: true }) });
  };

  /** another person's sign-in: a fresh page starts, so nothing of the first stays in this one's memory */
  const move = (): void => {
    phase.set('moving');
    holder = undefined;
    dropCheck();
    state.set({ status: 'loading' });
    session.end();
    shell?.dismissToast();
    queries.clear();
    page.replace('/');
  };

  const admit = ({ subject, email }: Person): void => {
    if (last !== undefined && last !== subject) return move();

    press?.end();
    if (holder === undefined) session.begin();
    holder = subject;
    last = subject;
    const before = state.get();
    if (before.status === 'signedIn' && before.email === email) return;
    state.set({ status: 'signedIn', subject, email });
    if (before.status !== 'signedIn') tabs?.tell({ subject });
  };

  const refuse = (): void => {
    if (holder !== undefined) return end('expired');
    if (state.get().status === 'signedOut') return;

    const error = page.path() === '/signin' ? page.query().get('error') : null;
    state.set(error === null ? signedOut : { ...signedOut, reason: readReason(error) });
  };

  /** who the server says is signed in, `nobody`, or nothing when the answer does not say */
  const ask = async (signal: AbortSignal): Promise<Person | 'nobody' | undefined> => {
    try {
      const answer = await send(new Request(`${origin}/auth/session`), { signal, own401: true });
      if (answer.status === 401) return 'nobody';
      const body: unknown = answer.ok ? await answer.json() : undefined;

      return isPerson(body) ? body : undefined;
    } catch {
      return undefined;
    }
  };

  const check = async (signal: AbortSignal): Promise<void> => {
    let answer;
    do {
      outdated = false;
      answer = await ask(signal);
      if (signal.aborted) return;
    } while (outdated);

    checking = undefined;
    if (answer === 'nobody') refuse();
    else if (answer) admit(answer);
    else if (state.get().status === 'loading') state.set({ status: 'unreachable' });
  };

  const refresh = async (): Promise<void> => {
    // the page is on its way out
    if (phase.get() === 'moving') return;
    if (state.get().status === 'unreachable') state.set({ status: 'loading' });
    if (!checking) {
      const controller = new AbortController();
      checking = { settled: check(controller.signal), drop: () => controller.abort() };
    }
    await checking.settled;
  };

  const signIn = (returnPath = returnAddress()): Promise<void> => {
    if (press) return press.ended;

    let settle = (): void => {};
    const ended = new Promise<void>((resolve) => {
      settle = resolve;
    });
    // a navigation that the person stopped leaves no other sign; one that left the page did not fail
    const limit = setTimeout(() => press?.end(away ? undefined : 'unavailable'), requestLimit);
    press = {
      ended,
      end: (reason) => {
        clearTimeout(limit);
        press = undefined;
        signingIn.set(false);
        if (reason && state.get().status === 'signedOut') state.set({ ...signedOut, reason });
        settle();
      },
    };
    signingIn.set(true);
    // what the last attempt or session left to say has been read
    if (state.get().status === 'signedOut') state.set(signedOut);
    // in the turn of the press: the server asks for a navigation that a person made
    page.assign(`${origin}/auth/web/start?return=${encodeURIComponent(returnPath)}`);

    return ended;
  };

  const leave = async (path: string, everywhere: boolean): Promise<void> => {
    const signOut = { everywhere };
    leaving.add(signOut);
    try {
      const answer = await send(new Request(`${origin}${path}`, { method: 'POST' }), { own401: true });
      if (answer.status !== 204 && answer.status !== 401) {
        throw answerError(answer.status, answer.headers, await answer.json().catch(() => undefined));
      }
      end('signout', { everywhere: everywhere && answer.status === 204 });
    } catch (error) {
      // something else ended the session first, which is what was asked for
      if (!(error instanceof ApiError && error.kind === 'ended')) throw error;
    } finally {
      leaving.delete(signOut);
    }
  };

  const hear = (message: TabMessage): void => {
    if ('ended' in message) {
      outdated = true;
      end(message.ended, { told: true });
    } else if (holder !== undefined && holder !== message.subject) {
      move();
    } else if (state.get().status !== 'signedIn') {
      outdated = true;
      void refresh();
    }
  };

  /** A page the browser keeps for Back hears no other tab, so it keeps nobody's data on screen. */
  const hide = (): void => {
    away = true;
    dropCheck();
    drawNow(() => {
      shell?.clearToast();
      if (state.get().status === 'signedIn') state.set({ status: 'loading' });
    });
  };

  const restore = (): void => {
    hide();
    away = false;
    press?.end();
    void refresh();
  };

  const attach = (next: Shell): (() => void) => {
    shell = next;
    tabs = openTabs(hear);
    const undo = [
      tabs.close,
      listen(window, 'pagehide', hide),
      listen(window, 'pageshow', (event) => {
        if ((event as PageTransitionEvent).persisted) restore();
      }),
      listen(window, 'focus', () => void refresh()),
      listen(document, 'visibilitychange', () => {
        if (document.visibilityState === 'visible') void refresh();
      }),
    ];
    void refresh();

    return () => {
      undo.forEach((run) => run());
      tabs = undefined;
      shell = undefined;
    };
  };

  session.onRefused(() => end('expired'));

  return {
    auth: {
      getState: state.get,
      subscribe: state.subscribe,
      refresh,
      signIn,
      signOut: () => leave('/auth/signout', false),
      signOutEverywhere: () => leave('/auth/signout-all', true),
    },
    internals: { phase, signingIn, showsSaved: () => false, attach, leaveSignIn: () => {} },
  };
}
