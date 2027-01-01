import { Platform } from 'react-native';

import { holdClock, pass } from '../../test/clock';
import { fakeServer } from '../../test/server';
import { createSend, wasNeverSent } from './send';
import { createSession } from './session';

const phone = Platform.OS !== 'web';
const origin = phone ? 'https://a.example' : 'http://localhost';
const orders = (init?: RequestInit): Request => new Request(`${origin}/v1/orders`, init);
const trips = (): Request => new Request(`${origin}/v1/trips`);

beforeEach(holdClock);

function start() {
  const server = fakeServer();
  const session = createSession();
  // as sign-in does
  const refused = jest.fn(session.end);
  session.onRefused(refused);
  session.begin(phone ? 'first' : undefined);

  return { server, session, refused, ...createSend(session, phone ? origin : '') };
}

/** what a promise has come to so far */
function watch<T>(promise: Promise<T>): { value?: T; error?: unknown } {
  const seen: { value?: T; error?: unknown } = {};
  promise.then((value) => Object.assign(seen, { value }), (error: unknown) => Object.assign(seen, { error }));

  return seen;
}

const failure = (kind: string) => ({ error: expect.objectContaining({ name: 'ApiError', kind }) });

describe('K1 where a call goes', () => {
  test('the address and the credential', async () => {
    const { server, send } = start();
    server.on('GET /v1/orders', { status: 200, body: { a: 1 } });

    const answer = await send(orders({ credentials: 'include', headers: { 'X-Asked': 'yes' } }));

    expect(await answer.json()).toEqual({ a: 1 });
    const [request, ...others] = server.calls();
    expect(others).toEqual([]);
    expect(request.url).toBe(`${origin}/v1/orders`);
    expect(request.headers.get('X-Asked')).toBe('yes');
    expect(request.headers.get('Authorization')).toBe(phone ? 'Bearer first' : null);
    if (!phone) expect(request.credentials).toBe('same-origin');
  });

  test('a token in place of the session\'s, and none', async () => {
    const { server, send } = start();
    server.on('POST /auth/signout', { status: 204 });

    await send(new Request(`${origin}/health`), { token: null });
    await send(new Request(`${origin}/auth/signout`, { method: 'POST' }), { token: 'second' });

    expect(server.calls().map(({ headers }) => headers.get('Authorization'))).toEqual([null, phone ? 'Bearer second' : null]);
  });

  test('the body and the method', async () => {
    const { server, send } = start();
    server.on('POST /v1/orders', { status: 201, body: { id: 'a' } });

    await send(orders({ method: 'POST', body: '{"n":1}', headers: { 'Content-Type': 'application/json' } }));

    const [request] = server.calls('POST /v1/orders');
    expect(await request.text()).toBe('{"n":1}');
    expect(request.headers.get('Content-Type')).toBe('application/json');
  });
});

describe.each([
  ['another host', 'https://other.example'],
  ['another port', `${origin}:8443`],
  ['another scheme', phone ? 'http://a.example' : 'https://localhost'],
])('K1 %s', (_, other) => {
  const elsewhere = (): Request => new Request(`${other}/v1/orders`);

  test('it gets no credential, whichever was asked for', async () => {
    const { server, send } = start();
    server.on('GET /v1/orders', { status: 200, body: {} });

    await send(elsewhere());
    await send(elsewhere(), { token: 'second' });
    await send(orders());

    expect(server.calls().map(({ headers }) => headers.get('Authorization'))).toEqual([null, null, phone ? 'Bearer first' : null]);
    if (!phone) expect(server.calls().map(({ credentials }) => credentials)).toEqual(['same-origin', 'same-origin', 'same-origin']);
  });

  test('its 401 is an answer, and the session goes on', async () => {
    const { server, session, send, refused } = start();
    server.on('GET /v1/orders', { status: 401, body: { code: 'theirs' } });
    const { id } = session.current();

    const answer = await send(elsewhere());

    expect(answer.status).toBe(401);
    expect(await answer.json()).toEqual({ code: 'theirs' });
    expect(refused).not.toHaveBeenCalled();
    expect(session.current().id).toBe(id);
  });

  test('it ends with the session all the same', async () => {
    const { server, session, send } = start();
    server.on('GET /v1/orders', 'never');
    const seen = watch(send(elsewhere()));
    await pass(10);

    session.end();
    await pass(0);

    expect(seen).toEqual(failure('ended'));
  });

  test('signed out, it is sent', async () => {
    const { server, session, send } = start();
    server.on('GET /v1/orders', { status: 200, body: {} });
    session.end();

    expect((await send(elsewhere())).status).toBe(200);
    expect(server.calls()[0].headers.get('Authorization')).toBeNull();
  });
});

test('K1 the server\'s own address, written another way', async () => {
  const { server, send, refused } = start();
  server.on('GET /v1/orders', { status: 401 });

  const seen = watch(send(new Request(phone ? 'HTTPS://A.EXAMPLE:443/v1/orders' : 'http://LOCALHOST:80/v1/orders')));
  await pass(0);

  expect(seen).toEqual(failure('ended'));
  expect(server.calls()[0].headers.get('Authorization')).toBe(phone ? 'Bearer first' : null);
  expect(refused).toHaveBeenCalledTimes(1);
});

describe('K1 the server sends the request on', () => {
  test('to another host, whose 401 is an answer', async () => {
    const { server, session, send, refused } = start();
    server.on('GET /v1/trips', { status: 401, body: { code: 'theirs' }, from: 'https://other.example/elsewhere' });
    const { id } = session.current();

    const answer = await send(trips());

    expect(answer.status).toBe(401);
    expect(await answer.json()).toEqual({ code: 'theirs' });
    expect(refused).not.toHaveBeenCalled();
    expect(session.current().id).toBe(id);
  });

  test('to another of its own addresses, whose 401 ends the session', async () => {
    const { server, send, refused } = start();
    server.on('GET /v1/trips', { status: 401, from: `${origin}/v2/trips` });

    const seen = watch(send(trips()));
    await pass(0);

    expect(seen).toEqual(failure('ended'));
    expect(refused).toHaveBeenCalledTimes(1);
  });
});

test('K1 an empty 200', async () => {
  const { send } = start();

  const answer = await send(new Request(`${origin}/health`), { token: null });

  expect(answer.status).toBe(200);
  expect(await answer.text()).toBe('');
});

test.each([204, 404, 503])('K1 a %d is an answer, with its headers', async (status) => {
  const { server, send } = start();
  server.on('GET /v1/orders', { status, headers: { 'Retry-After': '7' }, ...(status !== 204 && { body: { code: 'x' } }) });

  const answer = await send(orders());

  expect(answer.status).toBe(status);
  expect(answer.headers.get('Retry-After')).toBe('7');
  expect(await answer.text()).toBe(status === 204 ? '' : '{"code":"x"}');
});

test.each([['no answer', 'never'], ['a stalled body', 'stalls']] as const)('K2 %s', async (_, answer) => {
  const { server, send } = start();
  server.on('GET /v1/orders', answer);
  const seen = watch(send(orders()));

  await pass(74_999);
  expect(seen).toEqual({});

  await pass(1);
  expect(seen).toEqual(failure('timeout'));
  expect(server.calls()[0].signal.aborted).toBe(true);
});

test.each(['the request\'s own signal', 'the option'])('K2 the caller aborts, by %s', async (way) => {
  const { server, send, waking } = start();
  server.on('GET /v1/orders', 'stalls');
  const caller = new AbortController();
  const seen = watch(way === 'the option' ? send(orders(), { signal: caller.signal }) : send(orders({ signal: caller.signal })));
  await pass(5_000);
  expect(seen).toEqual({});
  expect(waking.get()).toBe(true);

  const reason = new Error('left the screen');
  caller.abort(reason);
  await pass(0);

  expect(seen.error).toBe(reason);
  expect(server.calls()[0].signal.aborted).toBe(true);
  expect(waking.get()).toBe(false);
});

test('K2 the caller had aborted already', async () => {
  const { server, send } = start();
  const caller = new AbortController();
  const reason = new Error('left the screen');
  caller.abort(reason);

  const seen = watch(send(orders(), { signal: caller.signal }));
  await pass(0);

  expect(seen.error).toBe(reason);
  expect(server.calls()).toEqual([]);
});

test('K2 network', async () => {
  const { server, send } = start();
  server.on('GET /v1/orders', 'fails');
  server.on('GET /v1/trips', { status: 200, body: '<h1>Waking</h1>', type: 'text/html' });

  await expect(send(orders())).rejects.toMatchObject({ name: 'ApiError', kind: 'network' });
  await expect(send(trips())).rejects.toMatchObject({ name: 'ApiError', kind: 'network' });
});

test('K2 nothing is left behind', async () => {
  const { server, send } = start();
  server.on('GET /v1/orders', { status: 200, body: {} });
  server.on('GET /v1/trips', 'fails');
  const { signal } = new AbortController();
  const added = jest.spyOn(signal, 'addEventListener');
  const removed = jest.spyOn(signal, 'removeEventListener');

  await send(orders(), { signal });
  await send(trips(), { signal }).catch(() => {});

  expect(jest.getTimerCount()).toBe(0);
  expect(added).toHaveBeenCalledTimes(2);
  expect(removed.mock.calls.map(([, listener]) => listener)).toEqual(added.mock.calls.map(([, listener]) => listener));
});

describe('K5 waking', () => {
  test('one request', async () => {
    const { server, send, waking } = start();
    const answer = server.hold('GET /v1/orders');
    const heard = jest.fn();
    waking.subscribe(heard);
    watch(send(orders()));

    await pass(4_999);
    expect(waking.get()).toBe(false);
    await pass(1);
    expect(waking.get()).toBe(true);
    await answer({ status: 200, body: {} });
    expect(waking.get()).toBe(false);
    expect(heard).toHaveBeenCalledTimes(2);
  });

  test('two requests', async () => {
    const { server, send, waking } = start();
    const [first, second] = [server.hold('GET /v1/orders'), server.hold('GET /v1/trips')];
    watch(send(orders()));
    watch(send(trips()));
    await pass(5_000);

    await first({ status: 503 });
    expect(waking.get()).toBe(true);
    await second('fails');
    expect(waking.get()).toBe(false);
  });
});

describe('K6 the session ends', () => {
  test('what is in flight', async () => {
    const { server, session, send, refused } = start();
    server.on('GET /v1/orders', 'never');
    server.on('GET /v1/trips', 'stalls');
    const seen = [watch(send(orders())), watch(send(trips()))];
    await pass(10);
    expect(seen).toEqual([{}, {}]);

    session.end();
    await pass(0);

    expect(seen).toEqual([failure('ended'), failure('ended')]);
    expect(session.current().token).toBeUndefined();
    expect(refused).not.toHaveBeenCalled();
  });

  test('a 401 to the current one', async () => {
    const { server, send, refused } = start();
    const answer = server.hold('GET /v1/orders');
    server.on('GET /v1/trips', 'never');
    const seen = [watch(send(orders())), watch(send(orders())), watch(send(trips()))];

    await answer({ status: 401, body: { code: 'unauthorized' } });

    expect(seen).toEqual([failure('ended'), failure('ended'), failure('ended')]);
    expect(refused).toHaveBeenCalledTimes(1);
  });

  test('a second 401, where nothing has ended the session', async () => {
    const { server, session, send } = start();
    const refused = jest.fn();
    session.onRefused(refused);
    server.on('GET /v1/orders', { status: 401 });

    await expect(send(orders())).rejects.toMatchObject({ kind: 'ended' });
    await expect(send(orders())).rejects.toMatchObject({ kind: 'ended' });
    expect(refused).toHaveBeenCalledTimes(1);

    session.begin('second');
    await expect(send(orders())).rejects.toMatchObject({ kind: 'ended' });
    expect(refused).toHaveBeenCalledTimes(2);
  });

  test('a 401 to a request of an earlier session', async () => {
    const { server, session, send, refused } = start();
    const answer = server.hold('GET /v1/orders');
    server.on('GET /v1/trips', 'never');
    const early = watch(send(orders()));
    session.begin('second');
    const late = watch(send(trips()));

    await answer({ status: 401 });

    expect(early).toEqual(failure('ended'));
    expect(late).toEqual({});
    expect(refused).not.toHaveBeenCalled();
    expect(session.current().token).toBe('second');
  });

  test('a 401 the caller reads itself', async () => {
    const { server, send, refused } = start();
    server.on('GET /v1/orders', { status: 401 });

    expect((await send(orders(), { own401: true })).status).toBe(401);
    expect(refused).not.toHaveBeenCalled();
  });

  test('a 401 to a token that is not the session\'s', async () => {
    const { server, send, refused } = start();
    server.on('GET /v1/orders', { status: 401 });

    await expect(send(orders(), { token: 'second' })).rejects.toMatchObject({ kind: 'ended' });
    await expect(send(orders(), { token: null })).rejects.toMatchObject({ kind: 'ended' });
    expect(refused).not.toHaveBeenCalled();
  });

  test('no token', async () => {
    const { server, session, send } = start();
    server.on('GET /v1/orders', { status: 200, body: {} });
    session.end();

    const seen = watch(send(orders()));
    await pass(0);

    // the web cannot know: its cookie is out of a script's sight
    expect(seen).toEqual(phone ? failure('ended') : { value: expect.anything() });
    expect(server.calls()).toHaveLength(phone ? 0 : 1);
    expect(wasNeverSent(seen.error)).toBe(phone);
  });

  test('only a request that was never sent says so', async () => {
    const { server, session, send } = start();
    server.on('GET /v1/orders', 'never');
    server.on('GET /v1/trips', { status: 401 });
    const flying = watch(send(orders()));
    const refusedOne = watch(send(trips()));
    await pass(0);
    session.end();
    await pass(0);

    expect([flying, refusedOne]).toEqual([failure('ended'), failure('ended')]);
    expect([flying.error, refusedOne.error, new Error('x'), undefined].map(wasNeverSent)).toEqual([false, false, false, false]);
  });
});
