import { onlineManager } from '@tanstack/react-query';
import { useUnstableGlobalHref } from 'expo-router';
import { act } from 'react';
import { AccessibilityInfo } from 'react-native';

import { drawClient } from '../../test/client';
import { pass } from '../../test/clock';
import {
  broken, clockOf, drawData, gone, holdRefresh, list, look, missing, now, ok, rows, startDay, trips, waits,
} from '../../test/data';
import { setAppConfig } from '../../test/mocks';
import { check, one, refused, signedIn, signIn } from '../../test/person';
import { restart, setNetwork, storage } from '../../test/phone';
import { SignInRoute } from '.';
import { wakingLine } from './waking';

let speak: jest.SpyInstance;
beforeEach(() => {
  startDay();
  speak = jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockClear();
  // React reports to the console what a boundary caught
  jest.spyOn(console, 'error').mockImplementation(() => {});
});
afterEach(() => {
  onlineManager.setOnline(true);
  jest.restoreAllMocks();
});

const spoken = (): string[] => speak.mock.calls.map(([text]) => text);
const hour = 3_600_000;
const day = 24 * hour;
const dated = (time: number): string =>
  new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(time);
const savedAt = `Showing what was saved at ${clockOf(now - hour)}.`;
const saved = { cities: ['Paris'], at: now - hour };
const signInFirst = ['EmptyState: Sign in to see this.', '[Sign in]'];

describe('K16 row by row, signed out', () => {
  test('no data', async () => {
    const drawn = await drawData({ person: one });
    expect(look(drawn)).toEqual(signInFirst);

    await setNetwork(false);
    expect(look(drawn)).toEqual(["EmptyState: This isn't saved on this phone."]);
    expect(drawn.server.calls()).toEqual([]);
  });

  test('data', async () => {
    const drawn = await drawData({ person: one, saved });

    expect(look(drawn)).toEqual([`Banner: Signed out. ${savedAt}`, '[Sign in]', 'data: Paris']);
    expect(drawn.server.calls()).toEqual([]);
  });
});

describe('K16 the first row wins', () => {
  test.each([['no data', undefined], ['data', ok('Paris')]])('a 404, signed out: %s', async (_, answer) => {
    const drawn = await drawData({ answer: answer ?? gone });
    if (answer) await drawn.refresh(gone);
    drawn.server.on(check, refused);
    await act(async () => drawn.client.auth.refresh());
    await pass(0);

    expect(drawn.client.auth.getState()).toMatchObject({ status: 'signedOut', saved: true });
    expect(look(drawn)).toEqual(missing);
  });

  test('data, signed out, with no network', async () => {
    const drawn = await drawData({ person: one, saved, online: false });

    expect(look(drawn)).toEqual([`Banner: Signed out. ${savedAt}`, 'data: Paris']);
  });
});

test('K16 what cannot be drawn, signed out', async () => {
  const drawn = await drawData({ person: one, saved: { cities: [undefined], at: now - hour } });
  expect(look(drawn)).toEqual(["EmptyState: This can't be shown right now.", '[Sign in]']);

  await setNetwork(false);
  expect(look(drawn)).toEqual(["EmptyState: This can't be shown right now."]);
});

test.each([['the empty state', undefined], ['the banner', saved], ['what cannot be drawn', { cities: [undefined], at: now }]])(
  'K16 Sign in: %s',
  async (_, left) => {
    let address = '';
    const Trips = trips();
    const route = () => {
      address = useUnstableGlobalHref();

      return <Trips />;
    };
    const drawn = await drawData({ person: one, saved: left, route, others: { signin: SignInRoute } });
    expect(address).toBe('/');
    await drawn.tryAgain();

    expect(address).toBe('/signin');
    expect(drawn.text('Screen.title', drawn.count('Screen.title') - 1)).toBe('Sign in');
    expect(drawn.server.calls()).toEqual([]);
  },
);

test.each(waits)('K16 the waking line is announced: %s', async (_, draw) => {
  const drawn = await draw();
  speak.mockClear();

  await pass(5_000);
  expect(spoken()).toEqual([wakingLine]);
  await drawn.letGo(ok('Rome'));
  expect(spoken()).toEqual([wakingLine]);
});

test('K16 a failed refresh, retried, is announced', async () => {
  const drawn = await holdRefresh();
  expect(spoken().at(-1)).toBe("Couldn't refresh. Trying again…");
  speak.mockClear();

  await pass(5_000);
  await drawn.letGo(broken);
  expect(spoken()).toEqual([
    "Couldn't refresh. Trying again… The server may be waking up.",
    `Couldn't refresh. Showing what was loaded at ${clockOf(now)}.`,
  ]);
});

// the error that an ended session leaves on a query says nothing of the next one's refresh
test.each([
  ['a refresh\'s 401', async () => {
    const drawn = await drawData();
    await drawn.refresh(refused);

    return { drawn, at: now };
  }],
  ['a start signed out', async () => ({ drawn: await drawData({ person: one, saved }), at: now - hour })],
])('K16 signed in again after %s', async (_, draw) => {
  const { drawn, at } = await draw();
  expect(drawn.client.auth.getState()).toMatchObject({ status: 'signedOut', saved: true });
  const answer = drawn.server.hold(list);
  speak.mockClear();

  await signIn(drawn.server, drawn.client);
  await pass(0);
  expect(drawn.client.auth.getState()).toEqual(signedIn());
  expect([look(drawn), spoken()]).toEqual([['data: Paris'], []]);

  await pass(5_000);
  expect(look(drawn)).toEqual([
    `Banner: Refreshing. Showing what was loaded at ${clockOf(at)}. The server may be waking up.`, 'data: Paris',
  ]);
  await answer(ok('Rome'));
  await pass(0);
  expect(look(drawn)).toEqual(['data: Rome']);
});

test('K8 the first screen', async () => {
  const drawn = await drawData({ answer: 'never', saved, checked: 'never' });

  expect(drawn.server.calls(check)).toHaveLength(1);
  expect(look(drawn)).toEqual(['data: Paris']);
});

test('K11 on screen after a restart', async () => {
  const first = await drawData();
  await pass(1_000);
  await first.unmount();
  restart();
  jest.setSystemTime(now + 90 * day);
  setAppConfig({ name: 'Fixture', version: '2.0.0' });
  await setNetwork(false);

  const drawn = await drawClient({ routes: { index: trips() } });
  await pass(0);

  expect(look(drawn)).toEqual([`Banner: Offline. Showing what was loaded at ${dated(now)}.`, 'data: Paris']);
});

test('K12 an older shape', async () => {
  const select = (items: { city?: string }[]) => items.map(({ city = 'Somewhere' }) => ({ city }));
  const drawn = await drawData({ online: false, saved: { cities: [undefined], at: now - hour }, route: trips({ select }) });

  expect(look(drawn)).toEqual([`Banner: Offline. Showing what was loaded at ${clockOf(now - hour)}.`, 'data: Somewhere']);
});

test('K12 a missing field', async () => {
  const drawn = await drawData({ saved: { cities: [undefined], at: now - hour }, route: trips({ children: rows }) });

  expect(look(drawn)).toEqual(['data: Paris']);
  expect(drawn.server.calls(list)).toHaveLength(1);
  // the saved one was tried, and the refresh that followed it by itself was waited for
  expect(spoken()).toContain('Loading trips…');
  expect(spoken()).not.toContain("This can't be shown right now.");
});

test('K14 a full disk', async () => {
  storage.refuse('write');
  const drawn = await drawData();
  await pass(2_000);

  expect(storage.writes()).toEqual([]);
  expect(look(drawn)).toEqual(['data: Paris']);
});

test('K14 a read that never settles', async () => {
  storage.holdReads();
  const drawn = await drawData({ saved });
  await pass(9_999);
  expect([drawn.text('Screen.title'), look(drawn)]).toEqual(['Opening', ['LoadingState: Loading saved data…']]);

  await pass(1);
  await pass(0);
  expect([drawn.text('Screen.title'), look(drawn)]).toEqual(['Trips', ['data: Paris']]);
  expect(drawn.server.calls(list)).toHaveLength(1);
});
