import { holdClock, pass } from '../../test/clock';
import type { Drawn } from '../../test/drawn';
import { as, check, leave, one, orders } from '../../test/person';
import { drawApp } from '../../test/router';
import { fakeServer, type Answer } from '../../test/server';

import { startFixture } from '../test/fixture';

beforeEach(holdClock);

const order = { id: 'o1', sku: 'widget', quantity: 2, status: 'pending' };
const page = (next: string, ...items: object[]): Answer => ({ status: 200, body: { items, next_cursor: next } });
const broken: Answer = { status: 500, body: { code: 'internal' } };

/** the fixture at `/`, its person signed in; the orders are answered by what the test gave the server */
async function open(answer?: Answer) {
  const server = fakeServer();
  server.on(check, as(one));
  if (answer) server.on(orders, answer);
  else server.hold(orders);
  // the web reads no keychain
  await leave();
  // a phone's createClient throws on an empty one
  process.env.EXPO_PUBLIC_API_URL = 'https://fixture.example';
  const drawn = await drawApp(startFixture(), '/');
  await pass(0);
  await pass(0);

  return { drawn, server };
}

const asked = (server: ReturnType<typeof fakeServer>): string[] =>
  server.calls(orders).map(({ url }) => new URL(url).search);
const labels = (drawn: Drawn): string[] =>
  Array.from({ length: drawn.count('Button.label') }, (_, index) => drawn.text('Button.label', index));

test('fixture orders: loading', async () => {
  const { drawn } = await open();

  expect(drawn.text('Screen.title')).toBe('Orders');
  expect(drawn.text('LoadingState.label')).toBe('Loading orders…');
});

test('fixture orders: a failure', async () => {
  const { drawn } = await open(broken);

  expect(drawn.text('ErrorState.message')).toBe("Couldn't load your orders.");
  expect(labels(drawn)).toEqual(['Try again']);
});

test('fixture orders: none', async () => {
  const { drawn } = await open(page(''));

  expect(drawn.text('EmptyState.message')).toBe('No orders yet.');
  expect(labels(drawn)).toEqual([]);
});

test('fixture orders: a page', async () => {
  const { drawn, server } = await open(page('c1', order));

  expect(asked(server)).toEqual(['?limit=20']);
  expect(drawn.count('ListRow.fill')).toBe(1);
  expect(drawn.text('ListRow.title')).toBe('widget');
  expect(drawn.text('ListRow.detail')).toBe('2 · pending');
  expect(labels(drawn)).toEqual(['Load more']);

  server.on(orders, page('', { ...order, id: 'o2', sku: 'gadget' }));
  await drawn.press('Button.fill');
  await pass(0);

  expect(asked(server)).toEqual(['?limit=20', '?limit=20&cursor=c1']);
  expect(drawn.count('ListRow.fill')).toBe(2);
  expect(drawn.text('ListRow.title', 1)).toBe('gadget');
  expect(labels(drawn)).toEqual([]);
});

test('fixture orders: an empty next_cursor', async () => {
  const { drawn } = await open(page('', order));

  expect(drawn.text('ListRow.title')).toBe('widget');
  expect(labels(drawn)).toEqual([]);
});

test('fixture: the header has its four links', async () => {
  const { drawn } = await open(page(''));

  expect(Array.from({ length: drawn.count('Header.label') }, (_, index) => drawn.text('Header.label', index)))
    .toEqual(['Orders', 'Account', 'Gallery', 'Long list']);
});
