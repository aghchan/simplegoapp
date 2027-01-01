import { Platform } from 'react-native';

import { holdClock, pass } from '../../test/clock';
import type { Drawn } from '../../test/drawn';
import { check } from '../../test/person';
import { drawApp } from '../../test/router';
import { fakeServer } from '../../test/server';

import { startFixture } from '../test/fixture';

const { fetch: before } = globalThis;
const { EXPO_PUBLIC_API_URL: set } = process.env;
let sent: string[];

beforeEach(() => {
  holdClock();
  sent = [];
  globalThis.fetch = async (input) => {
    sent.push(new Request(input).url);
    throw new TypeError('the build with no server sent a request');
  };
});
afterEach(() => {
  globalThis.fetch = before;
  if (set === undefined) delete process.env.EXPO_PUBLIC_API_URL;
  else process.env.EXPO_PUBLIC_API_URL = set;

  expect(sent).toEqual([]);
});

/** the fixture at an address, built with the variable set and empty */
async function open(start: string): Promise<Drawn> {
  process.env.EXPO_PUBLIC_API_URL = '';
  const drawn = await drawApp(startFixture(), start);
  await pass(0);

  return drawn;
}

const texts = (drawn: Drawn, part: string): string[] =>
  Array.from({ length: drawn.count(part) }, (_, index) => drawn.text(part, index));

test.each(['/', '/account', '/signin', '/broken', '/web-only'])('K25 %s ends on the gallery', async (start) => {
  const drawn = await open(start);

  expect(texts(drawn, 'Screen.title')).toEqual(['Gallery']);
  if (Platform.OS === 'web') expect(drawn.semantics('Screen.title').level).toBe(1);
});

test('K25 the header has its two links', async () => {
  const drawn = await open('/');

  expect(texts(drawn, 'Header.label')).toEqual(['Gallery', 'Long list']);
});

test('K25 /long-list opens', async () => {
  const drawn = await open('/long-list');

  expect(texts(drawn, 'Screen.title')).toEqual(['Long list']);
  expect(texts(drawn, 'Header.label')).toEqual(['Gallery', 'Long list']);
});

test('K25 an unknown address', async () => {
  const drawn = await open('/nowhere');

  expect(texts(drawn, 'Screen.title')).toEqual(['Not found']);
  expect(texts(drawn, 'Header.label')).toEqual(['Gallery', 'Long list']);

  await drawn.press('LinkButton.fill');
  await pass(0);

  expect(texts(drawn, 'Screen.title').at(-1)).toBe('Gallery');
});

test('K25 no request is sent', async () => {
  const drawn = await open('/');
  await pass(60_000);

  expect(drawn.text('Screen.title')).toBe('Gallery');
  expect(sent).toEqual([]);
});

test('K25 the variable unset', async () => {
  // the web's whole app asks who is signed in, and that request is this test's own
  const server = fakeServer();
  server.hold(check);
  delete process.env.EXPO_PUBLIC_API_URL;
  const drawn = await drawApp(startFixture(), '/');
  await pass(0);

  if (Platform.OS === 'web') {
    expect(drawn.text('LoadingState.label')).toBe('Checking sign-in…');
    expect(server.calls().map(({ method, url }) => `${method} ${new URL(url).pathname}`)).toEqual(['GET /auth/session']);
  } else {
    expect(texts(drawn, 'Screen.title')).toEqual(['Gallery']);
    expect(texts(drawn, 'Header.label')).toEqual(['Gallery', 'Long list']);
    expect(server.calls()).toEqual([]);
  }
});
