import { MutationObserver, onlineManager, QueryClientProvider, useQuery } from '@tanstack/react-query';
import createClient from 'openapi-fetch';
import { Platform, Text } from 'react-native';

import { holdClock, pass } from '../../test/clock';
import { draw } from '../../test/draw';
import { fakeServer, type Answer } from '../../test/server';
import { unwrap } from './error';
import { createQueries } from './queries';
import { createSend } from './send';
import { createSession } from './session';

type Paths = { '/orders': {
  get: { responses: { 200: { content: { 'application/json': { n: number } } } } };
  post: { responses: { 204: { content?: never } } };
} };

const route = 'GET /v1/orders';

beforeEach(holdClock);
afterEach(() => onlineManager.setOnline(true));

function start(answer?: Answer) {
  const server = fakeServer();
  if (answer) server.on(route, answer);
  const session = createSession();
  session.begin('token');
  const { send } = createSend(session, Platform.OS === 'web' ? '' : 'https://a.example');
  const baseUrl = Platform.OS === 'web' ? '/v1' : 'https://a.example/v1';
  const api = createClient<Paths>({ baseUrl, fetch: (request) => send(request) });
  const queries = createQueries();
  const Orders = () => {
    const { data, status } = useQuery({
      queryKey: ['orders'],
      queryFn: async ({ signal }) => unwrap(await api.GET('/orders', { signal })),
    });

    return <Text testID="Orders">{data ? `n ${data.n}` : status}</Text>;
  };
  const mount = () => draw(<QueryClientProvider client={queries}><Orders /></QueryClientProvider>);

  return { server, api, queries, mount };
}

const problem = (status: number, retryAfter?: string): Answer => ({
  status,
  body: { title: 'x', status, code: 'x' },
  type: 'application/problem+json',
  headers: retryAfter === undefined ? undefined : { 'Retry-After': retryAfter },
});

/** how many requests there were just before and at each of these times */
async function callsAt(server: ReturnType<typeof fakeServer>, times: number[]): Promise<number[][]> {
  const seen = [];
  let now = 0;
  for (const time of times) {
    await pass(time - 1 - now);
    const before = server.calls(route).length;
    await pass(1);
    now = time;
    seen.push([before, server.calls(route).length]);
  }

  return seen;
}

describe('K3 retries', () => {
  const none: [string, Answer][] = [429, 502, 503, 504].map((status) => [`${status}`, problem(status)]);

  test.each<[string, Answer]>([
    ...none, ['a network failure', 'fails'],
    ...['0', '31', 'soon'].map((value): [string, Answer] => [`Retry-After ${value}`, problem(503, value)]),
  ])('after 1 s and 2 s: %s', async (_, answer) => {
    const { server, mount } = start(answer);
    const drawn = await mount();
    expect(server.calls(route)).toHaveLength(1);

    expect(await callsAt(server, [1_000, 3_000])).toEqual([[1, 2], [2, 3]]);
    await pass(60_000);

    expect(server.calls(route)).toHaveLength(3);
    expect(drawn.text('Orders')).toBe('error');
  });

  test.each([1, 30])('after a Retry-After of %d', async (seconds) => {
    const { server, mount } = start(problem(429, `${seconds}`));
    await mount();

    expect(await callsAt(server, [seconds * 1_000, seconds * 2_000])).toEqual([[1, 2], [2, 3]]);
    await pass(60_000);
    expect(server.calls(route)).toHaveLength(3);
  });

  test.each([400, 404, 500])('none after a %d', async (status) => {
    const { server, mount } = start(problem(status));
    const drawn = await mount();
    await pass(60_000);

    expect(server.calls(route)).toHaveLength(1);
    expect(drawn.text('Orders')).toBe('error');
  });

  test('none after a timeout', async () => {
    const { server, mount } = start('never');
    const drawn = await mount();
    await pass(75_000);
    await pass(60_000);

    expect(server.calls(route)).toHaveLength(1);
    expect(drawn.text('Orders')).toBe('error');
  });

  test('none after an error that is not the kit\'s', async () => {
    const { queries } = start();
    const load = jest.fn(() => Promise.reject(null));
    const failed = jest.fn();
    queries.fetchQuery({ queryKey: ['x'], queryFn: load }).catch(failed);
    await pass(60_000);

    expect(load).toHaveBeenCalledTimes(1);
    expect(failed).toHaveBeenCalledTimes(1);
  });
});

describe('K3 a mutation', () => {
  const send = ({ api, queries }: ReturnType<typeof start>) => {
    const mutation = new MutationObserver(queries, { mutationFn: async () => unwrap(await api.POST('/orders')) });
    const failed = jest.fn();
    mutation.mutate().catch(failed);

    return { mutation, failed };
  };

  test('is sent once', async () => {
    const app = start();
    app.server.on('POST /v1/orders', problem(503));
    const { failed } = send(app);
    await pass(60_000);

    expect(app.server.calls()).toHaveLength(1);
    expect(failed).toHaveBeenCalledWith(expect.objectContaining({ kind: 'answer', status: 503 }));
  });

  test('with no network', async () => {
    const app = start({ status: 200, body: { n: 1 } });
    app.server.on('POST /v1/orders', 'fails');
    await app.mount();
    onlineManager.setOnline(false);

    const { mutation, failed } = send(app);
    await pass(0);

    expect(failed).toHaveBeenCalledWith(expect.objectContaining({ kind: 'network' }));
    expect(mutation.getCurrentResult().isPending).toBe(false);

    onlineManager.setOnline(true);
    await pass(60_000);
    expect(app.server.calls('POST /v1/orders')).toHaveLength(1);
  });
});

test('K3 fresh for', async () => {
  const { server, mount } = start({ status: 200, body: { n: 1 } });
  const first = await mount();
  await pass(0);
  expect(first.text('Orders')).toBe('n 1');
  await first.unmount();

  await pass(59_000);
  await (await mount()).unmount();
  expect(server.calls(route)).toHaveLength(1);

  await pass(2_000);
  await mount();
  expect(server.calls(route)).toHaveLength(2);
});

test('K3 how long data is kept', async () => {
  const { queries, mount } = start({ status: 200, body: { n: 1 } });
  await mount();
  await pass(0);

  expect(queries.getQueryCache().find({ queryKey: ['orders'] })?.gcTime).toBe(Platform.OS === 'web' ? 300_000 : Infinity);
});
