import { focusWindow, leavePage, lookAgain, restorePage } from '../../test/browser';
import { holdClock, pass } from '../../test/clock';
import { fakeServer, type Answer } from '../../test/server';
import { createClient, type AppClient } from './createClient';
import { unwrap } from './error';
import { internalsOf } from './internals';
import { page } from './page';
import { signInErrors } from './reasons';

type Paths = { '/orders': { get: { responses: { 200: { content: { 'application/json': { n: number } } } } } } };

const check = 'GET /auth/session';
const orders = 'GET /v1/orders';
const one = { subject: 'user_1', email: 'one@a.example' };
const two = { subject: 'user_2', email: 'two@a.example' };
const as = (person: typeof one): Answer => ({ status: 200, body: person });
const signedIn = (person = one) => ({ status: 'signedIn', ...person });
const signedOut = { status: 'signedOut', saved: false };
const refused: Answer = { status: 401, body: { code: 'unauthorized' } };
const ended = { error: expect.objectContaining({ name: 'ApiError', kind: 'ended' }) };
/** every outcome of a check that says nothing of who is signed in, and how long it takes */
const unusable: [string, Answer, number][] = [
  ['a 403', { status: 403, body: { code: 'forbidden' } }, 0],
  ['a 503', { status: 503 }, 0],
  ['a 429', { status: 429, headers: { 'Retry-After': '1' } }, 0],
  ['a timeout', 'never', 75_000],
  ['a network failure', 'fails', 0],
  ['a 200 of another shape', { status: 200, body: { subject: 1 } }, 0],
];

const undo: (() => void)[] = [];

beforeEach(() => {
  holdClock();
  window.history.replaceState(null, '', '/');
});
afterEach(() => undo.splice(0).forEach((run) => run()));

/** one tab: a client whose `AppRoot` is mounted */
function openTab() {
  const client = createClient<Paths>({ serverUrl: '' });
  const internals = internalsOf(client);
  const shell = { dismissToast: jest.fn(), clearToast: jest.fn(), goHome: jest.fn() };
  const states = [client.auth.getState()];
  undo.push(client.auth.subscribe(() => states.push(client.auth.getState())), internals.attach(shell));

  return { ...client, internals, shell, states };
}

/** a tab whose first check has its answer */
async function start(answer: Answer = as(one)) {
  const server = fakeServer();
  server.on(check, answer);
  const first = openTab();
  await pass(0);

  return { server, first };
}

/** two tabs signed in as one person, each with data of theirs; from then on the server never answers a check */
async function startTwo() {
  const { server, first } = await start();
  const second = openTab();
  await pass(0);
  [first, second].forEach((tab) => {
    expect(tab.auth.getState()).toEqual(signedIn());
    tab.queries.setQueryData(['trip'], 'Paris');
  });
  server.on(check, 'never');
  const sent = server.calls().length;

  return { server, first, second, since: () => server.calls().slice(sent) };
}

/** what a promise has come to so far. `toEqual` takes no answer for one of `undefined`: compare it with `toStrictEqual`. */
function watch<T>(promise: Promise<T>): { value?: T; error?: unknown } {
  const seen: { value?: T; error?: unknown } = {};
  promise.then((value) => Object.assign(seen, { value }), (error: unknown) => Object.assign(seen, { error }));

  return seen;
}

const load = (client: Pick<AppClient<Paths>, 'api'>) => watch(client.api.GET('/orders').then(unwrap));
const resolved = { value: undefined };
const isEmpty = (tab: Pick<AppClient<Paths>, 'queries'>): boolean => tab.queries.getQueryCache().getAll().length === 0;
/** what another tab of the app says */
const hear = async (message: unknown): Promise<void> => {
  new BroadcastChannel('sga.session').postMessage(message);
  await pass(0);
};

describe('K1 createClient', () => {
  test('makes no request by itself', async () => {
    const server = fakeServer();

    const { auth } = createClient({ serverUrl: '' });
    await pass(100_000);

    expect(auth.getState()).toEqual({ status: 'loading' });
    expect(server.calls()).toEqual([]);
  });

  test('a call of the API', async () => {
    const { server, first } = await start();
    server.on(orders, { status: 200, body: { n: 1 } });

    expect(unwrap(await first.api.GET('/orders'))).toEqual({ n: 1 });
    expect(server.calls(orders)[0].url).toBe('http://localhost/v1/orders');
    expect(server.calls(orders)[0].credentials).toBe('same-origin');
  });

  test('a client that is not the kit\'s', () => {
    expect(() => internalsOf({} as AppClient<Paths>)).toThrow('this client was not made by createClient');
  });
});

describe('K4 the first check', () => {
  test('a 200', async () => {
    const { first } = await start();

    expect(first.states).toEqual([{ status: 'loading' }, signedIn()]);
  });

  test('a 401', async () => {
    const { first } = await start(refused);

    expect(first.states).toEqual([{ status: 'loading' }, signedOut]);
    expect(first.shell.goHome).not.toHaveBeenCalled();
  });

  test.each(unusable)('%s', async (_, answer, wait) => {
    const { first } = await start(answer);
    await pass(wait);

    expect(first.states).toEqual([{ status: 'loading' }, { status: 'unreachable' }]);
  });
});

test.each(unusable)('K4 a later check: %s', async (_, answer, wait) => {
  const { server, first } = await start();
  const before = first.auth.getState();
  server.on(check, answer);

  const seen = watch(first.auth.refresh());
  await pass(wait);

  expect(seen).toStrictEqual(resolved);
  expect(first.auth.getState()).toBe(before);
});

test('K4 a later check with the same answer, and with a new email', async () => {
  const { server, first } = await start();
  const before = first.auth.getState();

  await focusWindow();
  expect(first.auth.getState()).toBe(before);

  server.on(check, as({ ...one, email: 'new@a.example' }));
  await focusWindow();
  expect(first.auth.getState()).toEqual(signedIn({ ...one, email: 'new@a.example' }));
});

describe('K4 a retry', () => {
  test('refresh', async () => {
    const { server, first } = await start('fails');
    const answer = server.hold(check);

    const seen = watch(first.auth.refresh());
    expect(first.auth.getState()).toEqual({ status: 'loading' });
    await pass(0);
    expect(seen).toStrictEqual({});
    await answer({ status: 503 });
    expect(seen).toStrictEqual(resolved);
    expect(first.auth.getState()).toEqual({ status: 'unreachable' });

    server.on(check, as(one));
    await first.auth.refresh();
    expect(first.states).toEqual([
      { status: 'loading' }, { status: 'unreachable' },
      { status: 'loading' }, { status: 'unreachable' },
      { status: 'loading' }, signedIn(),
    ]);
  });

  test.each([['focusWindow', focusWindow], ['lookAgain', lookAgain], ['restorePage', restorePage]])('%s', async (_, run) => {
    const { server, first } = await start('fails');
    server.on(check, as(one));

    await run();

    expect(first.states).toEqual([{ status: 'loading' }, { status: 'unreachable' }, { status: 'loading' }, signedIn()]);
  });
});

describe('K4 one request', () => {
  test('three calls at once', async () => {
    const { server, first } = await start();

    const seen = [1, 2, 3].map(() => watch(first.auth.refresh()));
    await pass(0);

    expect(seen).toStrictEqual([resolved, resolved, resolved]);
    expect(server.calls(check)).toHaveLength(2);
  });

  test.each([
    ['lookAgain', lookAgain],
    ['focusWindow', focusWindow],
    ['restorePage', restorePage],
  ])('%s', async (_, run) => {
    const { server } = await start();

    await run();
    expect(server.calls(check)).toHaveLength(2);
    await run();
    expect(server.calls(check)).toHaveLength(3);
  });

  test('a tab that goes out of view, and a page shown for the first time', async () => {
    const { server } = await start();
    const view = jest.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden');

    await lookAgain();
    view.mockRestore();
    window.dispatchEvent(Object.assign(new Event('pageshow'), { persisted: false }));
    await pass(0);

    expect(server.calls(check)).toHaveLength(1);
  });

  test('once AppRoot is gone', async () => {
    const { server, first } = await start();
    undo.splice(0).forEach((run) => run());

    await lookAgain();
    await focusWindow();
    await restorePage();
    await hear({ ended: 'signout' });
    leavePage();

    expect(server.calls(check)).toHaveLength(1);
    expect(first.auth.getState()).toEqual(signedIn());
  });
});

describe('K4 leaving', () => {
  /** signed in, left and restored, with the check waiting */
  async function leave() {
    const { server, first } = await start();
    leavePage();
    expect(first.auth.getState()).toEqual({ status: 'loading' });
    const answer = server.hold(check);
    await restorePage();
    expect(first.auth.getState()).toEqual({ status: 'loading' });

    return { server, first, answer };
  }

  test('the same person', async () => {
    const { first, answer } = await leave();
    first.queries.setQueryData(['trip'], 'Paris');

    await answer(as(one));

    expect(first.auth.getState()).toEqual(signedIn());
    expect(first.queries.getQueryData(['trip'])).toBe('Paris');
  });

  test('another person', async () => {
    const { first, answer } = await leave();
    first.queries.setQueryData(['trip'], 'Paris');

    await answer(as(two));

    expect(first.internals.phase.get()).toBe('moving');
    expect(isEmpty(first)).toBe(true);
    expect(page.replace).toHaveBeenCalledWith('/');
  });

  test('a 401', async () => {
    const { first, answer } = await leave();

    await answer(refused);

    expect(first.auth.getState()).toEqual({ ...signedOut, ended: true });
  });

  test('a 503, and then a 401', async () => {
    const { server, first, answer } = await leave();

    await answer({ status: 503 });
    expect(first.auth.getState()).toEqual({ status: 'unreachable' });

    server.on(check, refused);
    await first.auth.refresh();
    expect(first.auth.getState()).toEqual({ ...signedOut, ended: true });
  });

  test('the sign-out of another tab, before the check\'s answer', async () => {
    const { first, answer } = await leave();

    await hear({ ended: 'signout' });
    expect(first.auth.getState()).toEqual(signedOut);

    await answer(as(one));
    expect(first.auth.getState()).toEqual(signedOut);
  });

  test('a check sent before the page was left decides nothing', async () => {
    const { server, first } = await start();
    const early = server.hold(check);
    const seen = watch(first.auth.refresh());
    leavePage();
    const late = server.hold(check);
    await restorePage();
    expect(server.calls(check)).toHaveLength(3);

    await early(as(one));
    expect(first.auth.getState()).toEqual({ status: 'loading' });
    expect(seen).toStrictEqual(resolved);

    await late(as(two));
    expect(first.internals.phase.get()).toBe('moving');
  });

  test('a page that is not signed in', async () => {
    const { first } = await start('fails');

    leavePage();

    expect(first.auth.getState()).toEqual({ status: 'unreachable' });
  });
});

const startAt = (returnPath: string): string => `/auth/web/start?return=${returnPath}`;

test.each([
  ['/trips/ab?keep=1', undefined, '%2Ftrips%2Fab%3Fkeep%3D1'],
  ['/trips/ab', undefined, '%2Ftrips%2Fab'],
  ['/signin?return=%2Faccount', undefined, '%2Faccount'],
  ['/signin?error=denied&return=%2Ftrips%2Fab%3Fkeep%3D1', undefined, '%2Ftrips%2Fab%3Fkeep%3D1'],
  ['/signin', undefined, '%2F'],
  ['/signin?return=', undefined, '%2F'],
  ['/trips/ab', '/x', '%2Fx'],
])('K4 the press at %s with %p', async (address, returnPath, expected) => {
  window.history.replaceState(null, '', address);
  const { first } = await start(refused);

  const seen = watch(first.auth.signIn(returnPath));

  expect(page.assign).toHaveBeenCalledWith(startAt(expected));
  await pass(74_999);
  expect(seen).toStrictEqual({});
});

describe('K4 a press that never leaves', () => {
  test('the limit', async () => {
    const { first } = await start(refused);
    const seen = watch(first.auth.signIn());
    await pass(74_999);
    expect(first.auth.getState()).toEqual(signedOut);

    await pass(1);

    expect(seen).toStrictEqual(resolved);
    expect(first.auth.getState()).toEqual({ ...signedOut, reason: 'unavailable' });

    first.auth.signIn();
    expect(first.auth.getState()).toEqual(signedOut);
    expect(page.assign).toHaveBeenCalledTimes(2);
  });

  test('a page restored', async () => {
    const { first } = await start(refused);
    const seen = watch(first.auth.signIn());
    await pass(10);
    leavePage();

    await restorePage();
    expect(seen).toStrictEqual(resolved);
    expect(first.auth.getState()).toEqual(signedOut);

    await pass(75_000);
    expect(first.auth.getState()).toEqual(signedOut);
  });

  test('a page restored after the limit', async () => {
    const { first } = await start(refused);
    const seen = watch(first.auth.signIn());
    leavePage();
    await pass(75_000);

    await restorePage();
    expect(seen).toStrictEqual(resolved);
    expect(first.auth.getState()).toEqual(signedOut);

    // back on the page, a press that never leaves is told of again
    first.auth.signIn();
    await pass(75_000);
    expect(first.auth.getState()).toEqual({ ...signedOut, reason: 'unavailable' });
  });

  test('the limit of a press that ended is not the next one\'s', async () => {
    const { first } = await start(refused);
    first.auth.signIn();
    await pass(10_000);
    await restorePage();
    const seen = watch(first.auth.signIn());

    await pass(74_999);
    expect(seen).toStrictEqual({});
    expect(first.auth.getState()).toEqual(signedOut);

    await pass(1);
    expect(seen).toStrictEqual(resolved);
  });

  test('two presses', async () => {
    const { first } = await start(refused);

    const seen = [watch(first.auth.signIn()), watch(first.auth.signIn())];
    expect(page.assign).toHaveBeenCalledTimes(1);
    await pass(75_000);

    expect(seen).toStrictEqual([resolved, resolved]);
  });

  test('a sign-in in another tab', async () => {
    const { server, first } = await start(refused);
    const seen = watch(first.auth.signIn());
    server.on(check, as(one));

    await hear({ subject: one.subject });
    expect(seen).toStrictEqual(resolved);

    await pass(75_000);
    expect(first.auth.getState()).toEqual(signedIn());
    expect(jest.getTimerCount()).toBe(0);
  });
});

describe('K4 the address\'s reason', () => {
  test.each([...signInErrors.map((error) => [error, error] as const), ['nonsense', 'unavailable']] as const)('%s', async (error, reason) => {
    window.history.replaceState(null, '', `/signin?error=${error}`);
    const server = fakeServer();
    const answer = server.hold(check);
    const first = openTab();
    await pass(0);
    expect(first.auth.getState()).toEqual({ status: 'loading' });

    await answer(refused);

    expect(first.states).toEqual([{ status: 'loading' }, { ...signedOut, reason }]);
  });

  test('the same words at an address of the app\'s own', async () => {
    window.history.replaceState(null, '', '/trips?error=denied');
    const { first } = await start(refused);

    expect(first.auth.getState()).toEqual(signedOut);
  });
});

const lefts: [string, object][] = [
  ['ended', { ended: true }],
  ['hereOnly', { hereOnly: true }],
  ['an address\'s reason', { reason: 'denied' }],
  ['a press\'s', { reason: 'unavailable' }],
];

/** a tab signed out with something left to say, and no press under way; each later check gets a `401` */
async function startLeft(what: string, shown: object) {
  if (what === 'an address\'s reason') window.history.replaceState(null, '', '/signin?error=denied');
  const { server, first } = await start('reason' in shown ? refused : as(one));
  server.on(check, refused);
  server.on('POST /auth/signout-all', refused);
  if (what === 'ended') await first.auth.refresh();
  if (what === 'hereOnly') await first.auth.signOutEverywhere();
  if (what === 'a press\'s') {
    first.auth.signIn();
    await pass(75_000);
  }
  const before = first.auth.getState();
  expect(before).toEqual({ ...signedOut, ...shown });

  return { server, first, before };
}

test.each(lefts)('K4 a 401 while signed out, with %s', async (what, shown) => {
  const { server, first, before } = await startLeft(what, shown);
  const sent = server.calls(check).length;

  await focusWindow();
  await lookAgain();
  expect(server.calls(check)).toHaveLength(sent + 2);
  expect(first.auth.getState()).toBe(before);

  server.on(check, as(one));
  await focusWindow();
  expect(first.auth.getState()).toEqual(signedIn());
});

test.each(lefts)('K4 a page restored with no press under way, with %s', async (what, shown) => {
  const { server, first, before } = await startLeft(what, shown);
  const sent = server.calls(check).length;

  leavePage();
  await restorePage();
  await pass(0);

  expect(server.calls(check)).toHaveLength(sent + 1);
  expect(first.auth.getState()).toBe(before);
});

test('K4 nothing is stored', async () => {
  const stored = jest.spyOn(Storage.prototype, 'setItem');
  const { server, first } = await start();
  server.on('POST /auth/signout', { status: 204 });

  await first.auth.signOut();
  first.auth.signIn();
  server.on(check, as(one));
  await focusWindow();

  expect(first.auth.getState()).toEqual(signedIn());
  expect(stored).not.toHaveBeenCalled();
  expect(document.cookie).toBe('');
});

describe('K6 a 401 to the current session', () => {
  test('one ending', async () => {
    const { server, first, second, since } = await startTwo();
    const answer = server.hold(orders);
    const seen = [load(first), load(first), load(first)];
    await pass(0);
    const before = first.states.length;

    await answer(refused);

    expect(seen).toStrictEqual([ended, ended, ended]);
    expect(first.states.slice(before)).toEqual([{ ...signedOut, ended: true }]);
    expect(first.shell.dismissToast).toHaveBeenCalledTimes(1);
    expect(first.shell.goHome).not.toHaveBeenCalled();
    expect(isEmpty(first)).toBe(true);
    expect(second.auth.getState()).toEqual({ ...signedOut, ended: true });
    expect(since()).toHaveLength(3);
  });

  test('a check in flight', async () => {
    const { server, first } = await start();
    const held = server.hold(check);
    const seen = watch(first.auth.refresh());
    server.on(orders, refused);

    expect(load(first)).toStrictEqual({});
    await pass(0);
    expect(seen).toStrictEqual(resolved);
    expect(first.auth.getState()).toEqual({ ...signedOut, ended: true });

    // a check asked for afterwards is a new one
    server.on(check, as(one));
    await first.auth.refresh();
    expect(first.auth.getState()).toEqual(signedIn());
    await held(refused);
    expect(first.auth.getState()).toEqual(signedIn());
  });

  test('a request sent before a new sign-in', async () => {
    const { server, first } = await start();
    const early = server.hold(orders);
    const seen = load(first);
    await pass(0);
    await hear({ ended: 'expired' });
    await first.auth.refresh();
    expect(first.auth.getState()).toEqual(signedIn());

    await early(refused);

    expect(seen).toStrictEqual(ended);
    expect(first.auth.getState()).toEqual(signedIn());
  });

  test('the next session ends too', async () => {
    const { server, first } = await start(refused);
    server.on(orders, refused);
    // while signed out it ends nothing
    load(first);
    await pass(0);
    expect(first.auth.getState()).toEqual(signedOut);
    expect(first.shell.dismissToast).not.toHaveBeenCalled();

    server.on(check, as(one));
    await first.auth.refresh();
    load(first);
    await pass(0);

    expect(first.auth.getState()).toEqual({ ...signedOut, ended: true });
  });
});

const routes = { signOut: 'POST /auth/signout', signOutEverywhere: 'POST /auth/signout-all' } as const;

describe('K7 signing out', () => {
  test.each([
    ['signOut', { status: 204 }],
    ['signOut', refused],
    ['signOutEverywhere', { status: 204 }],
  ] as const)('%s with %j', async (way, answer) => {
    const { server, first, second, since } = await startTwo();
    server.on(routes[way], answer);
    server.on(orders, 'never');
    const seen = load(second);

    await first.auth[way]();
    await pass(0);

    [first, second].forEach((tab) => {
      expect(tab.auth.getState()).toEqual(signedOut);
      expect(tab.shell.dismissToast).toHaveBeenCalledTimes(1);
      expect(tab.shell.goHome).toHaveBeenCalledTimes(1);
      expect(isEmpty(tab)).toBe(true);
    });
    expect(seen).toStrictEqual(ended);
    // the second tab's own request, and the first's sign-out
    expect(since().map(({ url }) => new URL(url).pathname)).toEqual(['/v1/orders', routes[way].slice(5)]);
  });

  test('the order', async () => {
    const { server, first } = await start();
    first.queries.setQueryData(['trip'], 'Paris');
    server.on(routes.signOut, { status: 204 });
    const steps: string[] = [];
    const look = (step: string) => () => {
      steps.push(`${step}, ${first.auth.getState().status}, ${isEmpty(first) ? 'empty' : 'full'}`);
    };
    first.shell.dismissToast.mockImplementation(look('toast'));
    first.shell.goHome.mockImplementation(look('home'));
    const other = new BroadcastChannel('sga.session');
    other.addEventListener('message', look('tabs'));

    await first.auth.signOut();

    expect(steps).toEqual(['toast, signedIn, full', 'home, signedIn, full', 'tabs, signedIn, empty']);
  });

  test('a tab that was told does not tell it on', async () => {
    await start();
    const heard = jest.fn();
    new BroadcastChannel('sga.session').addEventListener('message', heard);

    new BroadcastChannel('sga.session').postMessage({ ended: 'signout' });

    expect(heard).toHaveBeenCalledTimes(1);
  });
});

test.each((['signOut', 'signOutEverywhere'] as const).flatMap((way) => ([
  ['a 503', { status: 503, body: { code: 'unavailable' } }, 0, { kind: 'answer', status: 503, problem: { code: 'unavailable' } }],
  ['a timeout', 'never', 75_000, { kind: 'timeout' }],
  ['a network failure', 'fails', 0, { kind: 'network' }],
] as [string, Answer, number, object][]).map(([name, ...rest]) => [way, name, ...rest] as const)))(
  'K7 a sign-out that fails: %s with %s', async (way, _, answer, wait, error) => {
    const { server, first, second } = await startTwo();
    const before = [first, second].map((tab) => tab.auth.getState());
    server.on(routes[way], answer);

    const seen = watch(first.auth[way]());
    await pass(wait);

    expect(seen).toStrictEqual({ error: expect.objectContaining({ name: 'ApiError', ...error }) });
    [first, second].forEach((tab, index) => {
      expect(tab.auth.getState()).toBe(before[index]);
      expect(tab.queries.getQueryData(['trip'])).toBe('Paris');
      expect(tab.shell.goHome).not.toHaveBeenCalled();
    });

    // it is over, so a later ending is not taken for one
    await hear({ ended: 'expired' });
    expect(first.auth.getState()).toEqual({ ...signedOut, ended: true });
  },
);

describe('K7 what ends it meanwhile', () => {
  test('a message', async () => {
    const { server, first } = await start();
    server.on(routes.signOut, 'never');
    const seen = watch(first.auth.signOut());
    await pass(0);

    await hear({ ended: 'expired' });

    expect(seen).toStrictEqual(resolved);
    expect(first.auth.getState()).toEqual(signedOut);
    expect(first.shell.goHome).toHaveBeenCalledTimes(1);
  });

  test('a 401 to another request', async () => {
    const { server, first, second } = await startTwo();
    server.on(routes.signOut, 'never');
    server.on(orders, refused);
    const seen = watch(first.auth.signOut());

    load(first);
    await pass(0);

    expect(seen).toStrictEqual(resolved);
    [first, second].forEach((tab) => expect(tab.auth.getState()).toEqual(signedOut));
  });

  test('two at once', async () => {
    const { server, first } = await start();
    const answer = server.hold(routes.signOut);
    const seen = [watch(first.auth.signOut()), watch(first.auth.signOut())];
    await pass(0);

    await answer({ status: 204 });

    expect(seen).toStrictEqual([resolved, resolved]);
    expect(first.shell.goHome).toHaveBeenCalledTimes(1);
    expect(first.auth.getState()).toEqual(signedOut);
  });
});

describe('K7 hereOnly', () => {
  const hereOnly = { ...signedOut, hereOnly: true };

  test('its own 401', async () => {
    const { server, first, second } = await startTwo();
    server.on(routes.signOutEverywhere, refused);

    await first.auth.signOutEverywhere();

    expect(first.auth.getState()).toEqual(hereOnly);
    expect(first.shell.goHome).toHaveBeenCalledTimes(1);
    expect(second.auth.getState()).toEqual(signedOut);
  });

  test.each(['a refresh\'s 401', 'a message', 'a signOut\'s 204'])('%s', async (what) => {
    const { server, first } = await start();
    server.on(routes.signOutEverywhere, 'never');
    const seen = watch(first.auth.signOutEverywhere());
    await pass(0);

    server.on(check, refused);
    server.on(routes.signOut, { status: 204 });
    if (what === 'a refresh\'s 401') await first.auth.refresh();
    if (what === 'a message') await hear({ ended: 'expired' });
    if (what === 'a signOut\'s 204') await first.auth.signOut();
    await pass(0);

    expect(seen).toStrictEqual(resolved);
    expect(first.auth.getState()).toEqual(hereOnly);
    expect(first.shell.goHome).toHaveBeenCalledTimes(1);
  });

  test('not with a signOut in flight and its own 204', async () => {
    const { server, first } = await start();
    server.on(routes.signOut, 'never');
    server.on(routes.signOutEverywhere, { status: 204 });
    const seen = watch(first.auth.signOut());

    await first.auth.signOutEverywhere();
    await pass(0);

    expect(seen).toStrictEqual(resolved);
    expect(first.auth.getState()).toEqual(signedOut);
  });
});

describe('K7 another person', () => {
  test.each(['a message', 'a check'])('by %s', async (what) => {
    const { server, first } = await start();
    first.queries.setQueryData(['trip'], 'Paris');
    server.on(orders, 'never');
    server.on(check, what === 'a check' ? as(two) : 'never');
    const seen = [load(first), load(first)];
    await pass(0);
    const sent = server.calls().length;

    if (what === 'a check') await focusWindow();
    else new BroadcastChannel('sga.session').postMessage({ subject: two.subject });

    expect(first.internals.phase.get()).toBe('moving');
    expect(first.shell.dismissToast).toHaveBeenCalledTimes(1);
    expect(first.shell.goHome).not.toHaveBeenCalled();
    expect(isEmpty(first)).toBe(true);
    expect(page.replace).toHaveBeenCalledTimes(1);
    expect(page.replace).toHaveBeenCalledWith('/');
    expect(first.auth.getState()).not.toMatchObject({ status: 'signedIn' });
    await pass(0);
    expect(seen).toStrictEqual([ended, ended]);
    expect(server.calls()).toHaveLength(sent + (what === 'a check' ? 1 : 0));

    // the page is on its way out, and nothing opens the gate again
    server.on(check, as(two));
    await focusWindow();
    await hear({ subject: one.subject });
    await hear({ ended: 'signout' });
    expect(first.internals.phase.get()).toBe('moving');
    expect(page.replace).toHaveBeenCalledTimes(1);
    expect(first.auth.getState()).toEqual({ status: 'loading' });
  });

  test('by a message to a page that lost the server', async () => {
    const { server, first } = await start();
    leavePage();
    server.on(check, 'fails');
    await restorePage();
    expect(first.auth.getState()).toEqual({ status: 'unreachable' });

    await hear({ subject: two.subject });

    expect(first.internals.phase.get()).toBe('moving');
    expect(page.replace).toHaveBeenCalledWith('/');
  });

  test.each([
    ['expired', 'a check'],
    ['expired', 'a message'],
    ['signed out', 'a message'],
  ])('to a page whose session had %s, by %s', async (how, what) => {
    const { server, first } = await start();
    window.history.replaceState(null, '', '/trips/of-one');
    if (how === 'expired') {
      server.on(check, refused);
      await focusWindow();
      expect(first.auth.getState()).toEqual({ ...signedOut, ended: true });
    } else {
      server.on('POST /auth/signout', { status: 204 });
      await first.auth.signOut();
      expect(first.auth.getState()).toEqual(signedOut);
    }

    server.on(check, as(two));
    if (what === 'a check') await focusWindow();
    else await hear({ subject: two.subject });

    expect(first.internals.phase.get()).toBe('moving');
    expect(page.replace).toHaveBeenCalledTimes(1);
    expect(page.replace).toHaveBeenCalledWith('/');
    expect(first.states).not.toContainEqual(signedIn(two));
    expect(first.auth.getState()).toEqual({ status: 'loading' });
  });

  test('the first person, back in a page whose session had expired, stays', async () => {
    const { server, first } = await start();
    window.history.replaceState(null, '', '/trips/of-one');
    server.on(check, refused);
    await focusWindow();

    server.on(check, as(one));
    await focusWindow();

    expect(first.auth.getState()).toEqual(signedIn());
    expect(first.internals.phase.get()).toBe('open');
    expect(page.replace).not.toHaveBeenCalled();
  });

  test('the gate closes before anything else', async () => {
    const { first } = await start();
    first.shell.dismissToast.mockImplementation(() => expect(first.internals.phase.get()).toBe('moving'));

    await hear({ subject: two.subject });

    expect(first.shell.dismissToast).toHaveBeenCalledTimes(1);
  });
});

describe('K7 the same person', () => {
  test('a tab signed in as them', async () => {
    const { server, first } = await start();
    const before = first.auth.getState();

    await hear({ subject: one.subject });

    expect(first.auth.getState()).toBe(before);
    expect(server.calls()).toHaveLength(1);
  });

  test('a signed-out tab, when the other one signs in', async () => {
    const { server, first } = await start(refused);
    const second = openTab();
    await pass(0);
    server.on(check, as(one));

    await first.auth.refresh();
    await pass(0);

    expect(second.auth.getState()).toEqual(signedIn());
    // two first checks, the first tab's and the one it set off
    expect(server.calls(check)).toHaveLength(4);
  });

  test('a check that was sent before the message is asked again', async () => {
    const { server, first } = await start(refused);
    const early = server.hold(check);
    const seen = watch(first.auth.refresh());
    await pass(0);

    await hear({ subject: two.subject });
    expect(server.calls(check)).toHaveLength(2);
    server.on(check, as(two));
    await early(as(one));

    expect(first.states).not.toContainEqual(signedIn());
    expect(first.auth.getState()).toEqual(signedIn(two));
    expect(seen).toStrictEqual(resolved);
  });
});

test('K7 the sign-out of another tab, before the first check\'s answer', async () => {
  const server = fakeServer();
  const answer = server.hold(check);
  const first = openTab();
  await pass(0);

  await hear({ ended: 'signout' });
  server.on(check, refused);
  // sent before the sign-out, so it says nothing of who is signed in now
  await answer(as(one));
  await pass(0);

  expect(server.calls(check)).toHaveLength(2);
  expect(first.states).toEqual([{ status: 'loading' }, signedOut]);
});
