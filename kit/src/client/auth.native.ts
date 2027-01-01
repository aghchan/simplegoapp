import type { QueryClient } from '@tanstack/react-query';
import { CryptoDigestAlgorithm, CryptoEncoding, digestStringAsync, getRandomBytesAsync } from 'expo-crypto';
import { openAuthSessionAsync } from 'expo-web-browser';
import { AppState } from 'react-native';

import type { Auth, AuthState } from './createClient';
import { answerError, ApiError } from './error';
import type { Internals, Phase, Shell } from './internals';
import { keychain } from './keychain';
import { codeLife, requestLimit, retryAfterFailures } from './limits';
import { isPerson, type Person } from './person';
import { readReason, type SignInError } from './reasons';
import { RETURN_ADDRESS } from './returnAddress';
import { createSavedCopy } from './saved';
import type { Send } from './send';
import type { Session } from './session';
import { createStore } from './store';

export type AuthDeps = { origin: string; send: Send; session: Session; queries: QueryClient };

type Grant = Person & { token: string };

const isGrant = (body: unknown): body is Grant => isPerson(body) && typeof (body as Partial<Grant>).token === 'string';

const inAddress = (base64: string): string => base64.replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, '');

/** the secret the app keeps, and its digest, which the sheet's address carries */
async function createVerifier(): Promise<{ verifier: string; challenge: string }> {
  const verifier = inAddress(btoa(String.fromCharCode(...await getRandomBytesAsync(32))));
  const digest = await digestStringAsync(CryptoDigestAlgorithm.SHA256, verifier, { encoding: CryptoEncoding.BASE64 });

  return { verifier, challenge: inAddress(digest) };
}

function readAnswer(address: string): { code: string } | { reason: SignInError } {
  if (!address.startsWith(RETURN_ADDRESS)) return { reason: 'unavailable' };
  const query = new URL(address).searchParams;
  const [error, code] = [query.get('error'), query.get('code')];
  if (error !== null) return { reason: readReason(error) };

  return code ? { code } : { reason: 'unavailable' };
}

/** Sign-in through the system's sheet, ending in a token that the keychain keeps. */
export function createAuth({ origin, send, session, queries }: AuthDeps): { auth: Auth; internals: Omit<Internals, 'waking'> } {
  const saved = createSavedCopy(queries);
  const stored = keychain.read();
  const state = createStore<AuthState>(stored?.token === undefined
    ? { status: 'signedOut', saved: stored !== undefined }
    : { status: 'signedIn', subject: stored.subject, email: stored.email });
  const phase = createStore<Phase>(stored ? 'opening' : 'open');
  const signingIn = createStore(false);
  let shell: Shell | undefined;
  let attempt: Promise<void> | undefined;
  /** the attempt whose sheet has not opened */
  let waiting: AbortController | undefined;
  /** the sign-outs in flight */
  const leaving = new Set<{ everywhere: boolean }>();
  let turn = Promise.resolve();

  /** What changes both the keychain and storage runs one at a time, so that no two people's steps mix. */
  const inTurn = (job: () => Promise<void>): Promise<void> => {
    const done = turn.then(job);
    // one that throws does not stop those after it
    turn = done.catch(() => {});

    return done;
  };

  const openStored = async (): Promise<void> => {
    if (!stored || phase.get() !== 'opening') return;
    await saved.open(stored.subject);
    // a `401` may have come meanwhile
    if (state.get().status === 'signedIn') saved.save(stored.subject);
    phase.set('open');
  };

  /** The copy goes first: cut off between the two, the phone still knows whose data it holds. */
  const clearPhone = async (): Promise<boolean> => {
    try {
      await saved.clear();
    } catch {
      return false;
    }
    await keychain.remove();

    return true;
  };

  /** `everywhere`: the server has ended every session */
  const end = (cause: 'signout' | 'expired', everywhere = false): void => {
    const before = state.get();
    if (before.status !== 'signedIn') return;
    const person = { subject: before.subject, email: before.email };
    const asked = [...leaving];
    const hereOnly = !everywhere && asked.some((signOut) => signOut.everywhere);

    session.end();
    shell?.dismissToast();
    if (cause === 'expired' && asked.length === 0) {
      void saved.stop();
      void keychain.write(person);
      state.set({ status: 'signedOut', saved: true, ended: true });

      return;
    }
    void inTurn(async () => {
      const cleared = await clearPhone();
      if (!cleared) await keychain.write(person);
      shell?.goHome();
      state.set({ status: 'signedOut', saved: !cleared, ...(hereOnly && { hereOnly: true }) });
    });
  };

  /** signed out, with saved data to remove; when storage refuses, nothing changes */
  const removeSaved = async (): Promise<void> => {
    const before = state.get();
    if (before.status !== 'signedOut' || !before.saved || !await clearPhone()) return;
    shell?.dismissToast();
    shell?.goHome();
    state.set({ status: 'signedOut', saved: false });
  };

  const leave = async (path: string, everywhere: boolean): Promise<void> => {
    await turn;
    if (state.get().status !== 'signedIn') return inTurn(removeSaved);

    const { id } = session.current();
    const signOut = { everywhere };
    leaving.add(signOut);
    try {
      const answer = await send(new Request(`${origin}${path}`, { method: 'POST' }), { own401: true });
      if (answer.status !== 204 && answer.status !== 401) {
        throw answerError(answer.status, answer.headers, await answer.json().catch(() => undefined));
      }
      // a sign-in since then has a session of its own
      if (session.current().id === id) end('signout', everywhere && answer.status === 204);
    } catch (error) {
      // something else ended the session first, which is what was asked for
      if (!(error instanceof ApiError && error.kind === 'ended')) throw error;
    } finally {
      leaving.delete(signOut);
    }
    await turn;
  };

  const refresh = async (): Promise<void> => {
    const before = state.get();
    if (before.status !== 'signedIn') return;
    const { id, token } = session.current();
    try {
      const answer = await send(new Request(`${origin}/auth/session`));
      const body: unknown = answer.ok ? await answer.json() : undefined;
      if (!isPerson(body) || body.subject !== before.subject || session.current().id !== id) return;
      const { subject, email } = body;
      if (email === before.email) return;
      void keychain.write({ token, subject, email });
      state.set({ status: 'signedIn', subject, email });
    } catch {
      // on a `401` `send` has ended the session, and any other failure changes nothing
    }
  };

  const admit = async ({ token, subject, email }: Grant): Promise<void> => {
    const before = state.get();
    const holder = saved.openFor();
    const isOther = holder !== undefined && holder !== subject;
    // the first person's toast, or the one that told a signed-out person to sign in
    if (isOther || before.status === 'signedOut') shell?.dismissToast();
    if (isOther) {
      phase.set('moving');
      session.end();
      queries.clear();
    } else {
      if (holder === undefined) phase.set('opening');
      // from here on a `401` to the token before says nothing
      session.begin();
    }

    if (holder !== subject) await saved.open(subject);
    const taken = await keychain.write({ token, subject, email });
    if (taken) {
      session.begin(token);
      void queries.invalidateQueries();
    } else {
      void send(new Request(`${origin}/auth/signout`, { method: 'POST' }), { token }).catch(() => {});
      void saved.stop();
      if (isOther) await keychain.remove();
    }

    if (isOther) shell?.goHome();
    state.set(taken
      ? { status: 'signedIn', subject, email }
      : {
        status: 'signedOut',
        saved: !isOther && (before.status === 'signedIn' || (before.status === 'signedOut' && before.saved)),
        reason: 'unavailable',
      });
    phase.set('open');
    if (taken) saved.save(subject);
  };

  /**
   * The code for the token. A `503`, a `504` or a connection that dropped is asked once more with the same code, as
   * pkg/auth's rules for the phone app say, while the code lives; a `400` then means that the first one spent it. Both
   * end within one request limit.
   */
  const redeem = async (code: string, verifier: string): Promise<Response> => {
    const started = Date.now();
    const limit = new AbortController();
    const timer = setTimeout(() => limit.abort(new ApiError('timeout')), requestLimit);
    const ask = (): Promise<Response> => send(new Request(`${origin}/auth/app/token`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ code, verifier }),
    }), { token: null, signal: limit.signal });

    try {
      const first = await ask().catch((error: unknown) => error);
      const answered = first instanceof Response;
      const mayPass = answered ? first.status === 503 || first.status === 504 : first instanceof ApiError && first.kind === 'network';
      const named = answered ? answerError(first.status, first.headers, undefined).retryAfter : undefined;
      const wait = named === undefined ? retryAfterFailures[0] : named * 1_000;
      if (!mayPass || Date.now() - started + wait >= codeLife) {
        if (answered) return first;
        throw first;
      }
      await new Promise((resolve) => {
        setTimeout(resolve, wait);
      });

      return await ask();
    } finally {
      clearTimeout(timer);
    }
  };

  /** ends with why it did not work, or with nothing: the person is signed in, or closed the sheet or the screen */
  const enter = async (signal: AbortSignal): Promise<SignInError | undefined> => {
    try {
      // a sleeping server wakes behind the kit's own screen, and not inside an empty sheet
      const health = await send(new Request(`${origin}/health`), { signal, token: null });
      if (!health.ok) return 'unavailable';
      const { verifier, challenge } = await createVerifier();
      if (signal.aborted) return undefined;
      waiting = undefined;
      const result = await openAuthSessionAsync(`${origin}/auth/app/start?challenge=${challenge}`, RETURN_ADDRESS);
      if (result.type !== 'success') return undefined;

      const read = readAnswer(result.url);
      if ('reason' in read) return read.reason;
      const answer = await redeem(read.code, verifier);
      if (!answer.ok) return answer.status === 400 ? 'expired' : 'unavailable';
      const grant: unknown = await answer.json();
      if (!isGrant(grant)) return 'unavailable';
      await inTurn(() => admit(grant));

      return undefined;
    } catch {
      return signal.aborted ? undefined : 'unavailable';
    }
  };

  const say = (reason?: SignInError): void => {
    const before = state.get();
    if (before.status === 'signedOut') state.set({ status: 'signedOut', saved: before.saved, ...(reason && { reason }) });
  };

  const signIn = (): Promise<void> => {
    if (attempt) return attempt;

    const controller = new AbortController();
    waiting = controller;
    signingIn.set(true);
    say();
    attempt = enter(controller.signal).then((reason) => {
      attempt = undefined;
      waiting = undefined;
      signingIn.set(false);
      if (reason) say(reason);
    });

    return attempt;
  };

  const attach = (next: Shell): (() => void) => {
    shell = next;
    const front = AppState.addEventListener('change', (now) => {
      if (now === 'active') void refresh();
    });
    void inTurn(openStored).then(() => {
      if (shell === next) void refresh();
    });

    return () => {
      front.remove();
      shell = undefined;
    };
  };

  if (stored?.token !== undefined) session.begin(stored.token);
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
    internals: {
      phase,
      signingIn,
      showsSaved: () => {
        const now = state.get();

        return now.status === 'signedOut' && now.saved
          && queries.getQueryCache().getAll().some((query) => query.state.data !== undefined);
      },
      attach,
      leaveSignIn: () => waiting?.abort(),
    },
  };
}
