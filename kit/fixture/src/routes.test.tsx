import { Platform } from 'react-native';

import { holdClock, pass } from '../../test/clock';
import type { Drawn } from '../../test/drawn';
import { as, check, leave, one } from '../../test/person';
import { drawApp } from '../../test/router';
import { fakeServer } from '../../test/server';
import { typeInto } from '../../test/typing';

import { startFixture } from '../test/fixture';

beforeEach(holdClock);
afterEach(() => jest.restoreAllMocks());

/** the fixture at an address, its person signed in; no route here may ask the server for more */
async function open(start: string) {
  const server = fakeServer();
  server.on(check, as(one));
  // the web reads no keychain
  await leave();
  // a phone's createClient throws on an empty one
  process.env.EXPO_PUBLIC_API_URL = 'https://fixture.example';
  const drawn = await drawApp(startFixture(), start);
  await pass(0);
  await pass(0);

  return { drawn, server };
}

const texts = (drawn: Drawn, part: string): string[] =>
  Array.from({ length: drawn.count(part) }, (_, index) => drawn.text(part, index));


test('fixture /gallery', async () => {
  const { drawn } = await open('/gallery');

  expect(texts(drawn, 'Screen.title')).toEqual(['Gallery']);
});

test('fixture /broken', async () => {
  // React reports what the boundary caught
  jest.spyOn(console, 'error').mockImplementation(() => {});
  const { drawn } = await open('/broken');

  expect(texts(drawn, 'Screen.title')).toEqual(['Something went wrong']);
  expect(drawn.text('ErrorState.message')).toBe("This screen couldn't be shown.");
  expect(drawn.inside('Header.root')).toContain('Header.links');
  expect(texts(drawn, 'Header.label')).toEqual(['Orders', 'Account', 'Gallery', 'Long list']);
  expect(drawn.count('DateField.root')).toBe(0);
  expect(drawn.page()).not.toContain('Day');
  expect(drawn.page()).not.toContain('not-a-date');
});

test('fixture /long-list', async () => {
  const { drawn, server } = await open('/long-list');
  const sent = server.calls().length;

  expect(texts(drawn, 'Screen.title')).toEqual(['Long list']);
  expect(drawn.text('TextField.label')).toBe('Filter');
  expect(drawn.text('ListRow.title')).toBe('Row 1');
  expect(texts(drawn, 'Button.label')).toEqual(['Load more']);

  // a list draws its first rows alone, so the filter brings the one looked for among them
  await typeInto('TextField.fill', 'Row 51');
  expect(texts(drawn, 'ListRow.title')).toEqual(['Row 51']);
  await typeInto('TextField.fill', 'Row 52');
  expect(texts(drawn, 'ListRow.title')).toEqual([]);

  await drawn.press('Button.fill');
  await pass(0);

  expect(texts(drawn, 'ListRow.title')).toEqual(['Row 52']);
  await typeInto('TextField.fill', 'Row 102');
  expect(texts(drawn, 'ListRow.title')).toEqual(['Row 102']);
  await typeInto('TextField.fill', 'Row 103');
  expect(texts(drawn, 'ListRow.title')).toEqual([]);
  expect(server.calls()).toHaveLength(sent);
});

test('fixture /web-only', async () => {
  const { drawn } = await open('/web-only');

  expect(texts(drawn, 'Screen.title')).toEqual(['Web only screen']);
  if (Platform.OS === 'web') {
    expect(texts(drawn, 'Text')).toEqual(['sga-fixture-web-only-7d1c']);
  } else {
    expect(texts(drawn, 'Text')).toEqual([
      'This screen is on the web. Open the app in a browser to use it.', 'sga-fixture-plain-4b9e',
    ]);
    expect(drawn.page()).not.toContain('sga-fixture-web-only-7d1c');
  }
});
