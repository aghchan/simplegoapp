import { onlineManager } from '@tanstack/react-query';
import { router } from 'expo-router';
import { act } from 'react';
import { AccessibilityInfo } from 'react-native';

import { labelsOf, pressLabel } from '../../test/account';
import { pass } from '../../test/clock';
import { drawData, list, loading, look, startDay, trips } from '../../test/data';
import { drawPages, lookAt, rows } from '../../test/pages';
import { check, grant, item, one, redeem, refused, resolved, saved, two, watch } from '../../test/person';
import { sheet, storage } from '../../test/phone';
import type { Answer } from '../../test/server';
import { unwrap, useFailure, useMutation } from '../client';
import { useClient } from '../client/context';
import { openLimit } from '../client/limits';
import { RETURN_ADDRESS } from '../client/returnAddress';
import { Button, Screen } from '../ui';
import { AccountScreen } from '.';

let speak: jest.SpyInstance;
beforeEach(() => {
  startDay();
  speak = jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockClear();
});
afterEach(() => {
  onlineManager.setOnline(true);
  jest.restoreAllMocks();
});

const spoken = (): string[] => speak.mock.calls.map(([text]) => text);
const done: Answer = { status: 204 };
const routes = { signOut: 'POST /auth/signout', signOutEverywhere: 'POST /auth/signout-all' };
type Way = keyof typeof routes;
const signInScreen = [1, 'Sign in'];
type Data = Awaited<ReturnType<typeof drawData>>;
const titles = (drawn: Data) => [drawn.count('Screen.title'), drawn.text('Screen.title')];

/**
 * The server ends the session and the phone's storage does not answer yet: what the person sees from here is the wait
 * for the clearing. What is returned lets storage answer.
 */
async function leaveHeld(drawn: Data, way: Way = 'signOut') {
  drawn.server.on(routes[way], done);
  const letGo = storage.holdReads();
  speak.mockClear();
  const seen = await act(async () => watch(drawn.client.auth[way]()));
  await pass(0);
  // the token is gone, and the person is not yet signed out
  expect(drawn.client.auth.getState()).toMatchObject({ status: 'signedIn' });
  expect(seen).toEqual({});

  return { seen, letGo };
}

describe.each(['signOut', 'signOutEverywhere'] as const)('K10 while the phone is cleared after %s', (way) => {
  test('a screen with no data goes on waiting, and says nothing', async () => {
    const drawn = await drawData({ answer: 'never' });
    expect(look(drawn)).toEqual(loading);

    const { seen, letGo } = await leaveHeld(drawn, way);
    expect([look(drawn), spoken(), drawn.count('Toast.message')]).toEqual([loading, [], 0]);

    await letGo();
    await pass(0);
    expect([seen, titles(drawn), saved(), item()]).toEqual([resolved, signInScreen, [], null]);
    expect(spoken()).not.toContain("Couldn't load your trips.");
  });

  test('a further page goes on loading, and says nothing', async () => {
    const drawn = await drawPages();
    drawn.server.on(list, 'never');
    await drawn.press();
    const busy = ['[Loading…]', ...rows(1)];
    expect(lookAt(drawn)).toEqual(busy);

    const { letGo } = await leaveHeld(drawn, way);
    expect([lookAt(drawn), spoken()]).toEqual([busy, []]);
    expect(drawn.focusable('Button.fill')).toBe(false);

    await letGo();
    await pass(0);
    expect(titles(drawn)).toEqual(signInScreen);
    expect(spoken()).not.toContain("Couldn't load more.");
  });
});

/** a screen with one write, and what its handler got */
function saving() {
  const seen: unknown[] = [];
  const route = () => {
    const { api } = useClient('Save').client;
    const fail = useFailure();
    const { mutate } = useMutation({
      mutationFn: async () => unwrap(await api.POST('/trips', {})),
      onError: (error) => {
        seen.push(error);
        fail(error, "Couldn't save the trip.");
      },
    });

    return <Screen title="Trips"><Button label="Save" onPress={() => mutate()} /></Screen>;
  };

  return { route, seen };
}

test('K10 a write pressed while the phone is cleared is not sent, and leaves no toast', async () => {
  const { route, seen } = saving();
  const drawn = await drawData({ route });
  const { letGo } = await leaveHeld(drawn);

  await drawn.press('Button.fill');
  await pass(0);
  expect(seen).toEqual([expect.objectContaining({ name: 'ApiError', kind: 'ended' })]);
  expect([drawn.server.calls('POST /v1/trips'), drawn.count('Toast.message'), spoken()]).toEqual([[], 0, []]);

  await letGo();
  await pass(200);
  expect([titles(drawn), drawn.count('Toast.message')]).toEqual([signInScreen, 0]);
});

test('K10 a 401 under a sign-out that waits: the same wait', async () => {
  const drawn = await drawData({ answer: 'never' });
  const answer = drawn.server.hold('POST /auth/signout');
  const seen = await act(async () => watch(drawn.client.auth.signOut()));
  const letGo = storage.holdReads();
  speak.mockClear();
  drawn.server.on(check, refused);
  await act(async () => drawn.client.auth.refresh());
  await pass(0);

  expect(drawn.client.auth.getState()).toMatchObject({ status: 'signedIn' });
  expect([look(drawn), spoken(), drawn.count('Toast.message')]).toEqual([loading, [], 0]);

  await letGo();
  await pass(0);
  expect([seen, titles(drawn), drawn.client.auth.getState()])
    .toEqual([resolved, signInScreen, { status: 'signedOut', saved: false }]);
  await answer(done);
});

test('K10 the busy sign-out stays until the phone is cleared', async () => {
  const drawn = await drawData({ answer: 'never', others: { account: AccountScreen } });
  await act(async () => router.push('/account'));
  await pass(0);
  drawn.server.on('POST /auth/signout', done);
  await pressLabel(drawn, 'Sign out');
  const letGo = storage.holdReads();
  speak.mockClear();
  await pressLabel(drawn, 'Sign out');
  await pass(0);

  expect(drawn.server.calls('POST /auth/signout')).toHaveLength(1);
  expect(labelsOf(drawn).slice(-2)).toEqual(['Cancel', 'Signing out…']);
  // the screen behind the dialog
  expect([look(drawn).filter((line) => !line.startsWith('[')), drawn.count('ErrorState.message')])
    .toEqual([[...loading, 'data: Signed in as one@a.example'], 0]);
  expect(spoken().filter((text) => text !== 'Signing out…')).toEqual([]);

  await letGo();
  await pass(0);
  expect(titles(drawn)).toEqual(signInScreen);
});

test('K10 a clearing that fails ends signed out over the saved data, with nothing left from the wait', async () => {
  const { route, seen } = saving();
  const drawn = await drawData({ answer: 'never', others: { save: route } });
  const { seen: left } = await leaveHeld(drawn);
  await act(async () => router.push('/save'));
  await pass(0);
  await drawn.press('Button.fill');
  await pass(openLimit - 1);
  expect(drawn.client.auth.getState()).toMatchObject({ status: 'signedIn' });
  expect([seen.length, drawn.count('Toast.message'), drawn.count('ErrorState.message')]).toEqual([1, 0, 0]);

  await pass(1);
  await pass(0);
  expect([left, drawn.client.auth.getState(), item()]).toEqual([resolved, { status: 'signedOut', saved: true }, one]);
  expect(saved()).toHaveLength(1);
  // home, which has nothing of its own saved
  expect([titles(drawn), look(drawn)]).toEqual([[1, 'Trips'], ['EmptyState: Sign in to see this.', '[Sign in]']]);
  expect(drawn.count('Toast.message')).toBe(0);
  expect(spoken()).not.toContain("Couldn't load your trips.");
});

test('K10 another person signs in over a session: the gate, and nothing of the first', async () => {
  const { route, seen } = saving();
  const drawn = await drawData({ answer: 'never', others: { save: route } });
  drawn.server.on(redeem, grant(two, 'second'));
  const attempt = await act(async () => watch(drawn.client.auth.signIn()));
  await pass(0);
  const letGo = storage.holdReads();
  speak.mockClear();
  await sheet.returnTo(`${RETURN_ADDRESS}?code=c`);
  await pass(0);

  expect([titles(drawn), look(drawn)]).toEqual([[1, 'Opening'], ['LoadingState: Loading saved data…']]);
  expect([spoken(), drawn.count('Toast.message'), drawn.count('Button.fill'), seen]).toEqual([['Loading saved data…'], 0, 0, []]);

  await letGo();
  await pass(0);
  expect([attempt, drawn.client.auth.getState()]).toEqual([resolved, { status: 'signedIn', ...two }]);
  expect(look(drawn)).toEqual(loading);
  expect(spoken()).not.toContain("Couldn't load your trips.");
});

test('a list the person can read goes on as it is while the phone is cleared', async () => {
  const drawn = await drawData({ route: trips() });
  const before = look(drawn);
  drawn.server.on(list, 'never');
  await drawn.refresh();

  const { letGo } = await leaveHeld(drawn);
  expect([look(drawn), spoken()]).toEqual([before, []]);
  await letGo();
});
