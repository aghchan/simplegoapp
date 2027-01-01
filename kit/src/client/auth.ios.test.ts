import { QueryObserver } from '@tanstack/react-query';
import { createHash } from 'crypto';

import { holdClock, pass } from '../../test/clock';
import {
  as, check, grant, item, leave, one, open, orders, redeem, refused, resolved, saved, signedIn, signIn, two,
  watch, type App,
} from '../../test/person';
import { bringToFront, chain, restart, secureStore, sheet, storage } from '../../test/phone';
import { fakeServer, type Answer } from '../../test/server';
import { unwrap } from './error';
import { signInErrors } from './reasons';
import { RETURN_ADDRESS } from './returnAddress';

const signedOut = { status: 'signedOut', saved: false };
const keeps = { status: 'signedOut', saved: true };
const ended = { error: expect.objectContaining({ name: 'ApiError', kind: 'ended' }) };
const signOut = 'POST /auth/signout';
const routes = { signOut, signOutEverywhere: 'POST /auth/signout-all' } as const;
const code = `${RETURN_ADDRESS}?code=c`;

beforeEach(holdClock);
afterEach(() => jest.restoreAllMocks());

const load = (app: Pick<App, 'api'>) => watch((app.api as any).GET('/orders').then(unwrap));
const trip = (app: Pick<App, 'queries'>): unknown => app.queries.getQueryData(['trip', 1]);
const isEmpty = (app: Pick<App, 'queries'>): boolean => app.queries.getQueryCache().getAll().length === 0;
const paths = (server: ReturnType<typeof fakeServer>): string[] => server.calls().map(({ url }) => new URL(url).pathname);

/** a run with the first person signed in since the last one, and their saved trip */
async function start() {
  const server = fakeServer();
  server.on(check, as(one));
  await leave();

  return { server, app: await open() };
}

/** the same after their session ended: signed out, with the trip saved */
async function startEnded() {
  const { server, app } = await start();
  server.on(check, refused);
  await app.auth.refresh();
  expect(app.auth.getState()).toEqual({ ...keeps, ended: true });

  return { server, app };
}

/** a run on a phone that holds nothing */
async function startEmpty() {
  const server = fakeServer();

  return { server, app: await open() };
}

describe('K8 a stored token', () => {
  test('signed in at once, and checked once the copy is open', async () => {
    const server = fakeServer();
    const answer = server.hold(check);
    await leave();
    const letGo = storage.holdReads();

    const app = await open();
    expect(app.states).toEqual([signedIn()]);
    expect(app.phases).toEqual(['opening']);
    expect(server.calls()).toEqual([]);

    await letGo();
    await pass(0);
    expect(app.phases).toEqual(['opening', 'open']);
    expect(trip(app)).toBe('Paris');
    expect(paths(server)).toEqual(['/auth/session']);
    expect(server.calls()[0].headers.get('Authorization')).toBe('Bearer first');

    await answer(as(one));
    expect(app.states).toEqual([signedIn()]);
  });

  test('a 401 while the copy is being opened', async () => {
    const server = fakeServer();
    server.on(check, refused);
    await leave();
    const letGo = storage.holdReads();
    const app = await open();

    await bringToFront();
    expect(app.auth.getState()).toEqual({ ...keeps, ended: true });
    await letGo();
    await pass(0);
    expect(app.phases).toEqual(['opening', 'open']);
    expect(app.internals.showsSaved()).toBe(true);

    app.queries.setQueryData(['trip', 2], 'Rome');
    await pass(5_000);
    expect(storage.writes()).toEqual([]);
  });

  test('createClient alone sends nothing and opens nothing', async () => {
    const server = fakeServer();
    await leave();

    const { client, internals } = restart();
    await pass(100_000);

    expect(client.auth.getState()).toEqual(signedIn());
    expect(internals.phase.get()).toBe('opening');
    expect(server.calls()).toEqual([]);
    expect(isEmpty(client)).toBe(true);
  });

  test('what loads is saved', async () => {
    const { app } = await start();

    app.queries.setQueryData(['trip', 2], 'Rome');
    await pass(1_000);

    expect(saved()).toHaveLength(2);
  });

  test('an AppRoot mounted twice opens the copy once', async () => {
    const server = fakeServer();
    server.on(check, as(one));
    await leave();
    const { internals } = restart();
    const names = jest.spyOn(jest.requireMock('@react-native-async-storage/async-storage').default, 'getAllKeys');

    internals.attach({ dismissToast: jest.fn(), clearToast: jest.fn(), goHome: jest.fn() })();
    const undo = internals.attach({ dismissToast: jest.fn(), clearToast: jest.fn(), goHome: jest.fn() });
    await pass(0);
    undo();
    await bringToFront();

    expect(names).toHaveBeenCalledTimes(1);
    expect(internals.phase.get()).toBe('open');
    expect(server.calls(check)).toHaveLength(1);
  });
});

describe('K8 no token', () => {
  test('with a subject', async () => {
    const server = fakeServer();
    await leave(one);

    const app = await open();
    app.queries.setQueryData(['trip', 2], 'Rome');
    await pass(5_000);

    expect(app.states).toEqual([keeps]);
    expect(app.phases).toEqual(['opening', 'open']);
    expect(trip(app)).toBe('Paris');
    expect(app.internals.showsSaved()).toBe(true);
    expect(server.calls()).toEqual([]);
    // nothing is saved while signed out
    expect(storage.writes()).toEqual([]);
  });

  test('with no item', async () => {
    const { server, app } = await startEmpty();

    expect(app.states).toEqual([signedOut]);
    expect(app.phases).toEqual(['open']);
    expect(app.internals.showsSaved()).toBe(false);
    expect(server.calls()).toEqual([]);
  });

  test('with a subject and nothing to show', async () => {
    fakeServer();
    await secureStore.setItemAsync('sga.session', JSON.stringify(one));

    const app = await open();

    expect(app.auth.getState()).toEqual(keeps);
    expect(app.internals.showsSaved()).toBe(false);
  });
});

describe('K8 the front', () => {
  test('with a token', async () => {
    const { server, app } = await start();
    const before = app.auth.getState();

    await bringToFront();
    expect(server.calls(check)).toHaveLength(2);
    expect(app.auth.getState()).toBe(before);

    const renamed = { ...one, email: 'new@a.example' };
    server.on(check, as(renamed));
    await bringToFront();
    expect(server.calls(check)).toHaveLength(3);
    expect(app.auth.getState()).toEqual(signedIn(renamed));
    expect(item()).toEqual({ token: 'first', ...renamed });
  });

  test('with no token', async () => {
    const { server, app } = await startEnded();

    await bringToFront();
    await app.auth.refresh();

    expect(server.calls(check)).toHaveLength(2);
  });
});

test.each([['the keychain writes', undefined], ['the keychain write fails', 'write']] as const)('K8 a later 401: %s', async (_, what) => {
  const { server, app } = await start();
  const before = storage.items();
  server.on(check, refused);
  chain.refuse(what);

  await bringToFront();

  expect(app.states).toEqual([signedIn(), { ...keeps, ended: true }]);
  expect(app.internals.showsSaved()).toBe(true);
  expect(trip(app)).toBe('Paris');
  expect(item()).toEqual(what ? { token: 'first', ...one } : one);
  expect(storage.items()).toEqual(before);
  expect(app.shell.dismissToast).toHaveBeenCalledTimes(1);
  expect(app.shell.goHome).not.toHaveBeenCalled();
});

test.each<[string, Answer]>([
  ['a 503', { status: 503 }], ['a network failure', 'fails'], ['a 200 of another shape', { status: 200, body: { subject: 1 } }],
])('K8 other answers: %s', async (_, answer) => {
  const { server, app } = await start();
  const [before, kept, stored] = [app.auth.getState(), chain.item(), storage.items()];
  server.on(check, answer);

  const seen = watch(app.auth.refresh());
  await pass(0);

  expect(seen).toStrictEqual(resolved);
  expect(app.auth.getState()).toBe(before);
  expect(chain.item()).toBe(kept);
  expect(storage.items()).toEqual(stored);
});

describe('K8 the keychain throws at the start', () => {
  async function startLocked() {
    const server = fakeServer();
    await leave();
    const [kept, stored] = [chain.item(), storage.items()];
    chain.refuse('read');
    const app = await open();
    expect(app.states).toEqual([signedOut]);
    expect(app.phases).toEqual(['open']);
    expect(chain.item()).toBe(kept);
    expect(storage.items()).toEqual(stored);
    chain.refuse(undefined);

    return { server, app };
  }

  test('the same person', async () => {
    const { server, app } = await startLocked();

    await signIn(server, app);

    expect(trip(app)).toBe('Paris');
    expect(app.auth.getState()).toEqual(signedIn());
    expect(server.calls(orders)).toEqual([]);
  });

  test('another person', async () => {
    const { server, app } = await startLocked();

    await signIn(server, app, two);

    expect(isEmpty(app)).toBe(true);
    expect(saved()).toEqual([]);
    expect(item()).toEqual({ token: 'second', ...two });
  });
});

describe('K9', () => {
  test('the order', async () => {
    const { server, app } = await startEmpty();
    const wake = server.hold('GET /health');
    server.on(redeem, grant(one, 'second'));

    const seen = watch(app.auth.signIn());
    await pass(0);
    expect(paths(server)).toEqual(['/health']);
    expect(server.calls()[0].headers.get('Authorization')).toBeNull();
    expect(sheet.opened()).toEqual([]);

    await wake({ status: 200 });
    await pass(0);
    expect(sheet.opened()).toEqual([{
      address: expect.stringMatching(/^https:\/\/a\.example\/auth\/app\/start\?challenge=[A-Za-z0-9_-]{43}$/),
      returnAddress: 'exp://app.invalid/auth',
    }]);
    expect(paths(server)).toEqual(['/health']);
    expect(app.auth.getState()).toEqual(signedOut);

    // however long the person takes
    await pass(600_000);
    expect(seen).toStrictEqual({});

    await sheet.returnTo(code);
    await pass(0);
    expect(paths(server)).toEqual(['/health', '/auth/app/token']);
    const [request] = server.calls(redeem);
    const body = await request.json();
    expect(body).toEqual({ code: 'c', verifier: expect.stringMatching(/^[A-Za-z0-9_-]{43}$/) });
    expect(createHash('sha256').update(body.verifier).digest('base64url')).toBe(sheet.opened()[0].address.split('=')[1]);
    expect(request.headers.get('Content-Type')).toBe('application/json');
    expect(request.headers.get('Authorization')).toBeNull();

    expect(seen).toStrictEqual(resolved);
    expect(app.auth.getState()).toEqual(signedIn());
    expect(app.phases).toEqual(['open', 'opening', 'open']);
    expect(app.shell.goHome).not.toHaveBeenCalled();
    expect(item()).toEqual({ token: 'second', ...one });
    server.on(orders, { status: 200, body: {} });
    load(app);
    await pass(0);
    // K1
    expect(server.calls(orders)[0].url).toBe('https://a.example/v1/orders');
    expect(server.calls(orders)[0].headers.get('Authorization')).toBe('Bearer second');
  });

  test('a verifier of its own for each', async () => {
    const { app } = await startEmpty();

    for (let n = 0; n < 2; n += 1) {
      app.auth.signIn();
      await pass(0);
      await sheet.close();
    }

    const [first, second] = sheet.opened().map(({ address }) => address);
    expect(first).not.toBe(second);
  });

  test('where the secrets go', async () => {
    const said = (['log', 'info', 'warn', 'error', 'debug'] as const).map((level) => jest.spyOn(console, level));
    const { server, app } = await startEmpty();
    app.auth.signIn();
    await pass(0);
    server.on(redeem, { status: 503, body: { code: 'unavailable', title: 'the-code' } });
    await sheet.returnTo(`${RETURN_ADDRESS}?code=the-code`);
    await pass(0);
    // the second one, which fails too
    await pass(1_000);
    await pass(0);
    const { verifier } = await server.calls(redeem)[0].json();
    await signIn(server, app, one, 'the-token');
    const messages = [signOut, orders].map(async (route) => {
      server.on(route, { status: 503, body: { code: 'unavailable', detail: 'the-token' } });
      const error = await (route === signOut ? app.auth.signOut() : (app.api as any).GET('/orders').then(unwrap))
        .then(() => undefined, (failure: unknown) => failure);

      return (error as Error).message;
    });

    const told = [
      ...server.calls().map(({ url }) => url),
      ...sheet.opened().map(({ address }) => address),
      ...said.flatMap((spy) => spy.mock.calls.map((call) => JSON.stringify(call))),
      ...await Promise.all(messages),
    ].join('\n');

    expect(told).toContain('503 unavailable');
    [verifier, 'the-code', 'the-token'].forEach((secret) => expect(told).not.toContain(secret));
  });

  test.each([
    ...signInErrors.map((error) => [`?error=${error}`, error] as const),
    ['?error=x', 'unavailable'],
    ['?error=denied&code=c', 'denied'],
    ['', 'unavailable'],
    ['?code=', 'unavailable'],
    ['https://app.invalid/auth?code=c', 'unavailable'],
    ['exp://other', 'unavailable'],
  ] as const)('endings: %s', async (address, reason) => {
    const { server, app } = await startEnded();
    const [kept, stored] = [chain.item(), storage.items()];
    const seen = watch(app.auth.signIn());
    await pass(0);

    await sheet.returnTo(address.includes('://') ? address : RETURN_ADDRESS + address);
    await pass(0);

    expect(seen).toStrictEqual(resolved);
    expect(app.auth.getState()).toEqual({ ...keeps, reason });
    expect(server.calls(redeem)).toEqual([]);
    expect(chain.item()).toBe(kept);
    expect(storage.items()).toEqual(stored);
  });

  // a server with no phone sign-in shows its `401` in the sheet, which the person closes
  test.each(['endings: closed', 'a server with no phone sign-in'])('%s', async () => {
    const { server, app } = await startEmpty();
    const seen = watch(app.auth.signIn());
    await pass(0);

    await sheet.close();
    await pass(0);

    expect(seen).toStrictEqual(resolved);
    expect(app.auth.getState()).toEqual(signedOut);
    expect(paths(server)).toEqual(['/health']);
  });

  test.each<[string, Answer, number]>([
    ['a 503', { status: 503 }, 0], ['a network failure', 'fails', 0], ['a timeout', 'never', 75_000],
  ])('endings: /health, %s', async (_, answer, wait) => {
    const { server, app } = await startEnded();
    server.on('GET /health', answer);

    const seen = watch(app.auth.signIn());
    // what the last session left to say is gone as the attempt starts
    expect(app.auth.getState()).toEqual(keeps);
    await pass(wait);
    await pass(0);

    expect(seen).toStrictEqual(resolved);
    expect(app.auth.getState()).toEqual({ ...keeps, reason: 'unavailable' });
    expect(sheet.opened()).toEqual([]);
  });

  test.each<[string, Answer, string, number]>([
    ['a 400', { status: 400, body: { code: 'invalid' } }, 'expired', 1],
    ['a 503', { status: 503 }, 'unavailable', 2],
    ['a 504', { status: 504 }, 'unavailable', 2],
    ['a 401', refused, 'unavailable', 1],
    ['a 500', { status: 500 }, 'unavailable', 1],
    ['a network failure', 'fails', 'unavailable', 2],
    ['a 200 with no token', as(one), 'unavailable', 1],
  ])('endings: the token route, %s', async (_, answer, reason, sent) => {
    const { server, app } = await startEnded();
    const [kept, stored] = [chain.item(), storage.items()];
    server.on(redeem, answer);

    const seen = watch(app.auth.signIn());
    await pass(0);
    await sheet.returnTo(code);
    await pass(0);
    if (sent === 2) {
      // the one that may pass is asked once more
      expect(seen).toStrictEqual({});
      await pass(1_000);
      await pass(0);
    }

    expect(seen).toStrictEqual(resolved);
    expect(app.auth.getState()).toEqual({ ...keeps, reason });
    expect(server.calls(redeem)).toHaveLength(sent);
    expect(chain.item()).toBe(kept);
    expect(storage.items()).toEqual(stored);
    expect(trip(app)).toBe('Paris');
    await pass(600_000);
    expect(server.calls(redeem)).toHaveLength(sent);
  });

  describe('the token route, asked once more', () => {
    /** a sign-in as far as the token route, which gives each of `answers` in turn */
    async function redeeming(...answers: Answer[]) {
      const { server, app } = await startEmpty();
      server.on(redeem, () => answers.shift() ?? 'fails');
      const seen = watch(app.auth.signIn());
      await pass(0);
      await sheet.returnTo(code);
      await pass(0);

      return { server, app, seen };
    }

    test.each<[string, Answer]>([
      ['a 503', { status: 503, body: { code: 'unavailable' } }], ['a 504', { status: 504 }], ['a dropped connection', 'fails'],
    ])('%s, then the token', async (_, first) => {
      const { server, app, seen } = await redeeming(first, grant(one, 'second'));
      expect(server.calls(redeem)).toHaveLength(1);
      expect(seen).toStrictEqual({});

      await pass(999);
      expect(server.calls(redeem)).toHaveLength(1);
      await pass(1);
      await pass(0);

      expect(seen).toStrictEqual(resolved);
      expect(app.auth.getState()).toEqual(signedIn());
      expect(item()).toEqual({ token: 'second', ...one });
      const [before, again, ...others] = server.calls(redeem);
      expect(others).toEqual([]);
      // the same code and verifier, and still no token of anyone's
      expect(await again.json()).toEqual(await before.json());
      expect(again.headers.get('Authorization')).toBeNull();
    });

    test('a 400 to the second one: start again', async () => {
      const { server, app, seen } = await redeeming({ status: 504 }, { status: 400, body: { code: 'invalid' } });
      await pass(1_000);
      await pass(0);

      expect(seen).toStrictEqual(resolved);
      expect(app.auth.getState()).toEqual({ ...signedOut, reason: 'expired' });
      expect(server.calls(redeem)).toHaveLength(2);
    });

    test('the wait the server names', async () => {
      const { server, app } = await redeeming({ status: 503, headers: { 'Retry-After': '7' } }, grant(one, 'second'));

      await pass(6_999);
      expect(server.calls(redeem)).toHaveLength(1);
      await pass(1);
      await pass(0);

      expect(app.auth.getState()).toEqual(signedIn());
    });

    test('never after the code\'s 60 s', async () => {
      const { server, app } = await startEmpty();
      const answer = server.hold(redeem);
      const seen = watch(app.auth.signIn());
      await pass(0);
      await sheet.returnTo(code);
      await pass(59_001);

      await answer({ status: 503 });
      await pass(0);

      expect(seen).toStrictEqual(resolved);
      expect(app.auth.getState()).toEqual({ ...signedOut, reason: 'unavailable' });
      await pass(600_000);
      expect(server.calls(redeem)).toHaveLength(1);
    });

    test('a first one that gets no answer ends at the request limit, alone', async () => {
      const { server, app, seen } = await redeeming('never');

      await pass(74_999);
      expect(seen).toStrictEqual({});
      await pass(1);
      await pass(0);

      expect(seen).toStrictEqual(resolved);
      expect(app.auth.getState()).toEqual({ ...signedOut, reason: 'unavailable' });
      await pass(600_000);
      expect(server.calls(redeem)).toHaveLength(1);
    });

    test('both end within one request limit', async () => {
      const { server, app, seen } = await redeeming('fails', 'never');
      await pass(1_000);
      expect(server.calls(redeem)).toHaveLength(2);

      await pass(73_999);
      expect(seen).toStrictEqual({});
      await pass(1);
      await pass(0);

      expect(seen).toStrictEqual(resolved);
      expect(app.auth.getState()).toEqual({ ...signedOut, reason: 'unavailable' });
      expect(server.calls(redeem)[1].signal.aborted).toBe(true);
    });
  });

  test('two presses', async () => {
    const { server, app } = await startEmpty();
    server.on(redeem, grant(one, 'second'));

    const seen = [watch(app.auth.signIn()), watch(app.auth.signIn())];
    await pass(0);
    seen.push(watch(app.auth.signIn()));
    await pass(0);
    expect(sheet.opened()).toHaveLength(1);
    await sheet.returnTo(code);
    await pass(0);

    expect(seen).toStrictEqual([resolved, resolved, resolved]);
    expect(paths(server)).toEqual(['/health', '/auth/app/token']);
  });

  test('leaving during /health', async () => {
    const { server, app } = await startEmpty();
    const wake = server.hold('GET /health');
    const seen = watch(app.auth.signIn());
    await pass(0);

    app.internals.leaveSignIn();
    await pass(0);
    expect(server.calls()[0].signal.aborted).toBe(true);
    expect(seen).toStrictEqual(resolved);
    await wake({ status: 200 });
    await pass(0);

    expect(sheet.opened()).toEqual([]);
    expect(app.auth.getState()).toEqual(signedOut);

    // and the next attempt is a new one
    server.on('GET /health', { status: 200 });
    await signIn(server, app);
    expect(app.auth.getState()).toEqual(signedIn());
  });

  test('leaving between /health and the sheet', async () => {
    const { app } = await startEmpty();
    let letGo = (): void => {};
    jest.spyOn(jest.requireMock('expo-crypto'), 'digestStringAsync').mockReturnValue(new Promise((resolve) => {
      letGo = () => resolve('x');
    }));
    const seen = watch(app.auth.signIn());
    await pass(0);

    app.internals.leaveSignIn();
    letGo();
    await pass(0);

    expect(sheet.opened()).toEqual([]);
    expect(seen).toStrictEqual(resolved);
    expect(app.auth.getState()).toEqual(signedOut);
  });

  test('leaving after the sheet', async () => {
    const { server, app } = await startEmpty();
    const answer = server.hold(redeem);
    const seen = watch(app.auth.signIn());
    await pass(0);
    await sheet.returnTo(code);

    app.internals.leaveSignIn();
    await answer(grant(one, 'second'));
    await pass(0);

    expect(seen).toStrictEqual(resolved);
    expect(app.auth.getState()).toEqual(signedIn());
  });
});

describe('K10 another person', () => {
  test('after the first one\'s copy', async () => {
    const { server, app } = await startEnded();
    const atWrite: unknown[] = [];
    const write = secureStore.setItemAsync;
    jest.spyOn(secureStore, 'setItemAsync').mockImplementation((...args) => {
      atWrite.push([saved(), isEmpty(app), app.auth.getState().status, app.internals.phase.get()]);

      return write(...args);
    });
    app.shell.goHome.mockImplementation(() => expect(app.internals.phase.get()).toBe('moving'));
    app.phases.length = 0;

    await signIn(server, app, two);

    expect(app.phases).toEqual(['moving', 'open']);
    expect(atWrite).toEqual([[[], true, 'signedOut', 'moving']]);
    expect(isEmpty(app)).toBe(true);
    expect(app.shell.goHome).toHaveBeenCalledTimes(1);
    expect(app.auth.getState()).toEqual(signedIn(two));
    expect(item()).toEqual({ token: 'second', ...two });

    app.queries.setQueryData(['trip', 1], 'Rome');
    await pass(1_000);
    expect(saved()).toEqual(['sga.cache/user_2/["trip",1]']);
  });

  test('while the first one is signed in', async () => {
    const { server, app } = await start();
    server.on(orders, 'never');
    const seen = load(app);
    app.queries.setQueryData(['trip', 2], 'Oslo');

    await signIn(server, app, two);
    await pass(5_000);

    expect(seen).toStrictEqual(ended);
    expect(app.shell.dismissToast).toHaveBeenCalledTimes(1);
    expect(app.auth.getState()).toEqual(signedIn(two));
    expect(isEmpty(app)).toBe(true);
    expect(saved()).toEqual([]);
  });
});

describe('K10 the same person', () => {
  test('keeps the copy, the cache and the place', async () => {
    const { server, app } = await startEnded();
    const stored = storage.items();
    app.phases.length = 0;

    await signIn(server, app);

    expect(app.phases).toEqual([]);
    expect(trip(app)).toBe('Paris');
    expect(storage.items()).toEqual(stored);
    expect(app.shell.goHome).not.toHaveBeenCalled();
    expect(app.auth.getState()).toEqual(signedIn());
    expect(item()).toEqual({ token: 'second', ...one });
  });
});

test('K11 every query is stale', async () => {
  const { server, app } = await startEnded();
  for (let n = 1; n <= 20; n += 1) app.queries.setQueryData(['order', n], n);
  server.on(orders, { status: 200, body: { n: 1 } });
  const observer = new QueryObserver(app.queries, {
    queryKey: ['order', 7], queryFn: async () => unwrap(await (app.api as any).GET('/orders')),
  });
  const stop = observer.subscribe(() => {});
  await pass(0);
  expect(server.calls(orders)).toEqual([]);

  await signIn(server, app);

  expect(server.calls(orders)).toHaveLength(1);
  expect(app.queries.getQueryData(['order', 7])).toEqual({ n: 1 });
  const stale = app.queries.getQueryCache().getAll().filter((query) => query.state.isInvalidated);
  expect(stale).toHaveLength(20);
  stop();
});

describe('K10 signing out', () => {
  test.each([
    ['signOut', { status: 204 }], ['signOut', refused], ['signOutEverywhere', { status: 204 }],
  ] as const)('%s with %j', async (way, answer) => {
    const { server, app } = await start();
    server.on(routes[way], answer);
    server.on(orders, 'never');
    const seen = load(app);
    await pass(0);

    await app.auth[way]();
    await pass(0);

    expect(item()).toBeNull();
    expect(saved()).toEqual([]);
    expect(isEmpty(app)).toBe(true);
    expect(app.shell.goHome).toHaveBeenCalledTimes(1);
    expect(app.shell.dismissToast).toHaveBeenCalledTimes(1);
    expect(app.states).toEqual([signedIn(), signedOut]);
    expect(seen).toStrictEqual(ended);
    expect(server.calls(routes[way])[0].headers.get('Authorization')).toBe('Bearer first');
  });

  test.each(['its own 401', 'a refresh\'s 401 first'])('signOutEverywhere with %s', async (what) => {
    const { server, app } = await start();
    server.on(routes.signOutEverywhere, what === 'its own 401' ? refused : 'never');
    const seen = watch(app.auth.signOutEverywhere());
    await pass(0);
    server.on(check, refused);
    if (what !== 'its own 401') await app.auth.refresh();
    await pass(0);

    expect(seen).toStrictEqual(resolved);
    expect(app.states).toEqual([signedIn(), { ...signedOut, hereOnly: true }]);
    expect(item()).toBeNull();
    expect(saved()).toEqual([]);
  });

  test('the order', async () => {
    const { server, app } = await start();
    server.on(signOut, { status: 204 });
    const steps: unknown[] = [];
    const look = (step: string) => () => {
      steps.push([step, saved().length, isEmpty(app), item() === null, app.auth.getState().status]);
    };
    const remove = secureStore.deleteItemAsync;
    jest.spyOn(secureStore, 'deleteItemAsync').mockImplementation((name) => {
      look('keychain')();

      return remove(name);
    });
    app.shell.dismissToast.mockImplementation(look('toast'));
    app.shell.goHome.mockImplementation(look('home'));

    await app.auth.signOut();

    expect(steps).toEqual([
      ['toast', 1, false, false, 'signedIn'],
      ['keychain', 0, true, false, 'signedIn'],
      ['home', 0, true, true, 'signedIn'],
    ]);
  });

  test('with a save scheduled', async () => {
    const { server, app } = await start();
    server.on(signOut, { status: 204 });
    app.queries.setQueryData(['trip', 1], 'Rome');

    await app.auth.signOut();
    await pass(5_000);

    expect(saved()).toEqual([]);
  });

  test('signed out with saved data: it sends nothing', async () => {
    const { server, app } = await startEnded();
    const sent = server.calls().length;
    app.shell.dismissToast.mockClear();

    await app.auth.signOut();

    expect(app.shell.dismissToast).toHaveBeenCalledTimes(1);
    expect(app.auth.getState()).toEqual(signedOut);
    expect(item()).toBeNull();
    expect(saved()).toEqual([]);
    expect(isEmpty(app)).toBe(true);
    expect(app.shell.goHome).toHaveBeenCalledTimes(1);
    expect(server.calls()).toHaveLength(sent);
  });

  test('signed out with nothing saved: it does nothing', async () => {
    const { server, app } = await startEmpty();

    await app.auth.signOut();

    expect(app.states).toEqual([signedOut]);
    expect(app.shell.goHome).not.toHaveBeenCalled();
    expect(server.calls()).toEqual([]);
  });
});

test.each((['signOut', 'signOutEverywhere'] as const).flatMap((way) => ([
  ['a 503', { status: 503, body: { code: 'unavailable' } }, 0, { kind: 'answer', status: 503 }],
  ['a timeout', 'never', 75_000, { kind: 'timeout' }],
  ['a network failure', 'fails', 0, { kind: 'network' }],
] as [string, Answer, number, object][]).map(([name, ...rest]) => [way, name, ...rest] as const)))(
  'K10 a sign-out that fails: %s with %s', async (way, _, answer, wait, error) => {
    const { server, app } = await start();
    const [before, kept, stored] = [app.auth.getState(), chain.item(), storage.items()];
    server.on(routes[way], answer);

    const seen = watch(app.auth[way]());
    await pass(0);
    await pass(wait);

    expect(seen).toStrictEqual({ error: expect.objectContaining({ name: 'ApiError', ...error }) });
    expect(app.auth.getState()).toBe(before);
    expect(chain.item()).toBe(kept);
    expect(storage.items()).toEqual(stored);
    expect(trip(app)).toBe('Paris');
    expect(app.shell.goHome).not.toHaveBeenCalled();

    // it is over, so a later ending is not taken for one
    server.on(check, refused);
    await app.auth.refresh();
    expect(app.auth.getState()).toEqual({ ...keeps, ended: true });
  },
);

describe('K10 two at once', () => {
  test('two sign-outs', async () => {
    const { server, app } = await start();
    const answer = server.hold(signOut);
    const seen = [watch(app.auth.signOut()), watch(app.auth.signOut())];
    await pass(0);

    await answer({ status: 204 });
    await pass(0);

    expect(seen).toStrictEqual([resolved, resolved]);
    expect(app.states).toEqual([signedIn(), signedOut]);
    expect(app.shell.goHome).toHaveBeenCalledTimes(1);
  });

  test('neither resolves before the phone is cleared', async () => {
    const { server, app } = await start();
    app.queries.setQueryData(['trip', 1], 'Rome');
    const letGo = storage.holdWrites();
    await pass(1_000);
    const answer = server.hold(signOut);
    const seen = [watch(app.auth.signOut()), watch(app.auth.signOut())];
    await pass(0);

    await answer({ status: 204 });
    await pass(0);
    expect(seen).toStrictEqual([{}, {}]);
    expect(app.auth.getState()).toEqual(signedIn());

    await letGo();
    await pass(0);
    expect(seen).toStrictEqual([resolved, resolved]);
    expect(saved()).toEqual([]);
  });

  test('a refresh whose 401 comes first', async () => {
    const { server, app } = await start();
    server.on(signOut, 'never');
    server.on(check, refused);
    const seen = [watch(app.auth.signOut())];
    await pass(0);
    seen.push(watch(app.auth.refresh()));
    await pass(0);

    expect(seen).toStrictEqual([resolved, resolved]);
    expect(app.states).toEqual([signedIn(), signedOut]);
    expect(item()).toBeNull();
    expect(saved()).toEqual([]);
  });

  test('"Remove saved data" while a sign-in is being stored', async () => {
    const server = fakeServer();
    await leave(one);
    const app = await open();
    server.on(redeem, grant(one, 'second'));
    server.on(signOut, { status: 204 });
    let letGo = (): void => {};
    const write = secureStore.setItemAsync;
    jest.spyOn(secureStore, 'setItemAsync').mockImplementationOnce(async (...args) => {
      await new Promise<void>((resolve) => {
        letGo = resolve;
      });
      await write(...args);
    });
    const entered = watch(app.auth.signIn());
    await pass(0);
    await sheet.returnTo(code);
    await pass(0);

    const left = watch(app.auth.signOut());
    await pass(0);
    expect([entered, left]).toStrictEqual([{}, {}]);
    letGo();
    await pass(0);

    // the one and then the other: the new session is ended, and nothing of it stays
    expect([entered, left]).toStrictEqual([resolved, resolved]);
    expect(server.calls(signOut)[0].headers.get('Authorization')).toBe('Bearer second');
    expect(app.auth.getState()).toEqual(signedOut);
    expect(item()).toBeNull();
    expect(saved()).toEqual([]);
  });
});

test('K10 the keychain keeps the item', async () => {
  const { server, app } = await start();
  server.on(signOut, { status: 204 });
  chain.refuse('delete');

  await app.auth.signOut();

  expect(saved()).toEqual([]);
  expect(app.auth.getState()).toEqual(signedOut);

  server.on(check, refused);
  const next = await open();
  expect(next.states).toEqual([signedIn(), { ...keeps, ended: true }]);
  expect(next.internals.showsSaved()).toBe(false);
});

test('K10 storage refuses the removal', async () => {
  const { server, app } = await start();
  server.on(signOut, { status: 204 });
  storage.refuse('remove');

  await app.auth.signOut();

  expect(app.states).toEqual([signedIn(), keeps]);
  expect(app.shell.goHome).toHaveBeenCalledTimes(1);
  expect(trip(app)).toBe('Paris');
  expect(app.internals.showsSaved()).toBe(true);
  expect(item()).toEqual(one);

  // the same refusal again leaves the screen as it is
  const before = app.auth.getState();
  await app.auth.signOut();
  expect(app.auth.getState()).toBe(before);
  expect(app.shell.goHome).toHaveBeenCalledTimes(1);

  const next = await open();
  expect(next.auth.getState()).toEqual(keeps);
  expect(trip(next)).toBe('Paris');

  storage.refuse(undefined);
  const sent = server.calls().length;
  await next.auth.signOut();
  expect(server.calls()).toHaveLength(sent);
  expect(next.auth.getState()).toEqual(signedOut);
  expect(item()).toBeNull();
  expect(saved()).toEqual([]);
});

test('K10 storage refuses the removal, and the server ended no other session', async () => {
  const { server, app } = await start();
  server.on(routes.signOutEverywhere, refused);
  storage.refuse('remove');

  await app.auth.signOutEverywhere();

  expect(app.auth.getState()).toEqual({ ...keeps, hereOnly: true });
});

describe.each(['read', 'write'] as const)('K13 a %s that never settles, at a sign-out', (what) => {
  /** the first person's sign-out, ended by the limit */
  async function leaveHeld() {
    const { server, app } = await start();
    server.on(signOut, { status: 204 });
    if (what === 'write') app.queries.setQueryData(['trip', 1], 'Rome');
    const letGo = what === 'read' ? storage.holdReads() : storage.holdWrites();
    await pass(1_000);

    const seen = watch(app.auth.signOut());
    await pass(0);
    await pass(9_999);
    expect(seen).toStrictEqual({});
    await pass(1);
    await pass(0);
    expect(seen).toStrictEqual(resolved);

    return { server, app, letGo };
  }

  test('it ends as a removal that storage refuses', async () => {
    const { app } = await leaveHeld();

    expect(app.states).toEqual([signedIn(), keeps]);
    expect(app.shell.goHome).toHaveBeenCalledTimes(1);
    expect(item()).toEqual(one);

    const again = watch(app.auth.signOut());
    await pass(0);
    await pass(10_000);
    expect(again).toStrictEqual(resolved);
    expect(app.auth.getState()).toEqual(keeps);
  });

  test('what storage does later leaves the next person\'s data', async () => {
    const { server, app, letGo } = await leaveHeld();
    server.on(redeem, grant(two, 'second'));
    app.auth.signIn();
    await pass(0);
    await sheet.returnTo(code);
    await pass(10_000);
    await pass(0);
    expect(app.auth.getState()).toEqual(signedIn(two));
    expect(isEmpty(app)).toBe(true);
    app.queries.setQueryData(['trip', 1], 'Oslo');

    await letGo();
    await pass(5_000);

    expect(trip(app)).toBe('Oslo');
    expect(saved()).toContain('sga.cache/user_2/["trip",1]');
  });
});

describe('what an app or a screen throws', () => {
  test('a listener that throws stops nothing, and its error is not lost', async () => {
    const { server, app } = await start();
    server.on(signOut, { status: 204 });
    const stop = app.auth.subscribe(() => {
      throw new Error('listener');
    });
    const seen = watch(app.auth.signOut());
    await pass(0);
    stop();
    await expect(pass(0)).rejects.toThrow('listener');

    expect(seen).toStrictEqual(resolved);
    await signIn(server, app, two);
    expect(app.auth.getState()).toEqual(signedIn(two));
  });

  test('a step that throws does not stop the next sign-in', async () => {
    const { server, app } = await startEnded();
    app.shell.goHome.mockImplementationOnce(() => {
      throw new Error('router');
    });
    await signIn(server, app, two);
    expect(app.auth.getState()).toMatchObject({ status: 'signedOut', reason: 'unavailable' });

    await signIn(server, app, two, 'third');

    expect(app.auth.getState()).toEqual(signedIn(two));
    expect(app.internals.phase.get()).toBe('open');
    expect(item()).toEqual({ token: 'third', ...two });
  });
});

test('K13 killed between the two', async () => {
  const { server, app } = await start();
  server.on(signOut, { status: 204 });
  const removal = jest.spyOn(secureStore, 'deleteItemAsync').mockReturnValue(new Promise(() => {}));
  const seen = watch(app.auth.signOut());
  await pass(0);
  expect(removal).toHaveBeenCalledTimes(1);
  expect(seen).toStrictEqual({});
  expect(saved()).toEqual([]);
  expect(item()).toEqual({ token: 'first', ...one });

  server.on(check, refused);
  const next = await open();

  expect(next.auth.getState()).toEqual({ ...keeps, ended: true });
  expect(saved()).toEqual([]);
  expect(next.internals.showsSaved()).toBe(false);
});

describe('K10 the keychain refuses the new item', () => {
  test.each([['the same person', one], ['another person', two]])('%s', async (_, person) => {
    const { server, app } = await startEnded();
    const stored = storage.items();
    server.on(signOut, 'never');
    chain.refuse('write');

    await signIn(server, app, person);

    const sent = server.calls(signOut);
    expect(sent).toHaveLength(1);
    expect(sent[0].headers.get('Authorization')).toBe('Bearer second');
    expect(app.internals.phase.get()).toBe('open');
    if (person === one) {
      expect(app.auth.getState()).toEqual({ ...keeps, reason: 'unavailable' });
      expect(item()).toEqual(one);
      expect(storage.items()).toEqual(stored);
      expect(app.internals.showsSaved()).toBe(true);
      expect(app.shell.goHome).not.toHaveBeenCalled();
    } else {
      expect(app.auth.getState()).toEqual({ ...signedOut, reason: 'unavailable' });
      expect(item()).toBeNull();
      expect(saved()).toEqual([]);
      expect(isEmpty(app)).toBe(true);
      expect(app.shell.goHome).toHaveBeenCalledTimes(1);
    }

    // the token is forgotten, and nothing is saved
    expect(load(app)).toStrictEqual({});
    app.queries.setQueryData(['trip', 9], 'Oslo');
    await pass(5_000);
    expect(server.calls(orders)).toEqual([]);
    expect(saved().join()).not.toContain('9');
  });

  test('the first sign-in on this phone, with a sign-out that fails', async () => {
    const { server, app } = await startEmpty();
    server.on(signOut, 'fails');
    chain.refuse('write');

    await signIn(server, app);

    expect(app.auth.getState()).toEqual({ ...signedOut, reason: 'unavailable' });
  });
});

test('K10 the keychain refuses the new item of a person who is signed in', async () => {
  const { server, app } = await start();
  server.on(signOut, { status: 204 });
  chain.refuse('write');

  await signIn(server, app);
  app.queries.setQueryData(['trip', 2], 'Rome');
  await pass(5_000);

  expect(app.auth.getState()).toEqual({ ...keeps, reason: 'unavailable' });
  expect(item()).toEqual({ token: 'first', ...one });
  expect(storage.writes()).toEqual([]);
});

describe('K6 the token before', () => {
  test('a 401 after the same person signed in again', async () => {
    const { server, app } = await start();
    const early = server.hold(orders);
    const seen = load(app);
    await pass(0);
    await signIn(server, app);
    const before = app.auth.getState();

    await early(refused);

    expect(seen).toStrictEqual(ended);
    expect(app.auth.getState()).toBe(before);
    expect(item()).toEqual({ token: 'second', ...one });
    expect(app.shell.dismissToast).not.toHaveBeenCalled();
  });

  test('a 401 while the new item is being written', async () => {
    const { server, app } = await start();
    const early = server.hold(orders);
    const seen = load(app);
    await pass(0);
    const write = secureStore.setItemAsync;
    jest.spyOn(secureStore, 'setItemAsync').mockImplementationOnce(async (...args) => {
      await write(...args);
      await early(refused);
    });

    await signIn(server, app);

    expect(seen).toStrictEqual(ended);
    expect(app.auth.getState()).toEqual(signedIn());
    expect(item()).toEqual({ token: 'second', ...one });
  });

  test.each(['a check', 'a sign-out'])('%s sent with it', async (what) => {
    const { server, app } = await start();
    const early = server.hold(what === 'a check' ? check : signOut);
    const seen = watch(what === 'a check' ? app.auth.refresh() : app.auth.signOut());
    await pass(0);
    await signIn(server, app);

    await early(what === 'a check' ? as({ ...one, email: 'old@a.example' }) : { status: 204 });
    await pass(0);

    expect(seen).toStrictEqual(resolved);
    expect(app.auth.getState()).toEqual(signedIn());
    expect(item()).toEqual({ token: 'second', ...one });
    expect(saved()).toHaveLength(1);
  });
});

test('K6 a 401 to the current token ends the session once', async () => {
  const { server, app } = await start();
  const answer = server.hold(orders);
  const seen = [load(app), load(app)];
  await pass(0);

  await answer(refused);

  expect(seen).toStrictEqual([ended, ended]);
  expect(app.states).toEqual([signedIn(), { ...keeps, ended: true }]);
  expect(app.shell.dismissToast).toHaveBeenCalledTimes(1);
});
