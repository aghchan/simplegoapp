import { router } from 'expo-router';
import { act } from 'react';
import { AccessibilityInfo } from 'react-native';

import { drawClient, drawSignedIn, Trip, trip } from '../../test/client';
import { holdClock, pass } from '../../test/clock';
import { as, check, grant, leave, one, redeem, refused, signIn, two } from '../../test/person';
import { secureStore, sheet, storage } from '../../test/phone';
import { fakeServer } from '../../test/server';
import { show, ToastCaller } from '../../test/toast';
import { RETURN_ADDRESS } from '../client';

beforeEach(holdClock);
afterEach(() => jest.restoreAllMocks());

const linksOf = (drawn: { count(id: string): number; text(id: string, index?: number): string }): string[] =>
  Array.from({ length: drawn.count('Header.link') }, (_, index) => drawn.text('Header.link', index));
const both = ['Trips', 'Account'];

describe('K15 the table', () => {
  test('the copy is being opened', async () => {
    const server = fakeServer();
    server.on(check, as(one));
    await leave();
    const letGo = storage.holdReads();
    const index = jest.fn(() => null);
    const drawn = await drawClient({ routes: { index } });
    await pass(6_000);

    expect(drawn.text('LoadingState.label')).toBe('Loading saved data…');
    expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Opening']);
    expect([drawn.count('Header.root'), linksOf(drawn)]).toEqual([1, []]);
    expect(index).not.toHaveBeenCalled();
    expect(server.calls()).toEqual([]);

    await letGo();
    await pass(0);
    expect(index).toHaveBeenCalled();
  });

  test('the copy is being opened by a first sign-in', async () => {
    const server = fakeServer();
    server.on(redeem, grant(one, 'second'));
    const drawn = await drawClient();
    await pass(0);
    await drawn.press('Button.fill');
    await pass(0);
    const letGo = storage.holdReads();
    await sheet.returnTo(`${RETURN_ADDRESS}?code=c`);
    await pass(0);

    expect([drawn.text('Screen.title'), drawn.text('LoadingState.label')]).toEqual(['Opening', 'Loading saved data…']);
    expect([drawn.count('Screen.title'), linksOf(drawn)]).toEqual([1, []]);

    await letGo();
    await pass(0);
    expect([drawn.text('Screen.title'), linksOf(drawn)]).toEqual(['Trips', both]);
  });

  test('signed out with a saved trip', async () => {
    fakeServer();
    await leave(one);
    const drawn = await drawClient({ routes: { index: Trip } });
    await pass(0);

    expect(drawn.text('Text')).toBe('To Paris');
    expect(linksOf(drawn)).toEqual(both);
  });

  test.each([['saved, and an empty copy', one], ['nothing saved', undefined]])('signed out: %s', async (_, person) => {
    const server = fakeServer();
    if (person) await secureStore.setItemAsync('sga.session', JSON.stringify(person));
    const index = jest.fn(() => null);
    const drawn = await drawClient({ routes: { index } });
    await pass(0);

    expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Sign in']);
    expect(drawn.text('Button.label')).toBe('Continue with Google');
    expect(linksOf(drawn)).toEqual([]);
    expect(index).not.toHaveBeenCalled();
    expect(server.calls()).toEqual([]);
  });

  test('signed in, with no check answered', async () => {
    fakeServer().on(check, 'never');
    await leave();
    const drawn = await drawClient();
    await pass(0);

    expect(drawn.text('Screen.title')).toBe('Trips');
    expect(linksOf(drawn)).toEqual(both);
  });
});

test('K10 another person', async () => {
  const server = fakeServer();
  await leave(one);
  const drawn = await drawClient({ routes: { trip: () => <><Trip /><ToastCaller /></>, signin: () => null } });
  await pass(0);
  await act(async () => router.push('/trip'));
  await act(async () => router.push('/signin'));
  await show({ message: "Couldn't rename Paris.", kind: 'failed' });
  expect(drawn.page()).toContain('To Paris');
  expect(drawn.count('Toast.message')).toBe(1);
  const speak = jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockClear();

  await signIn(server, drawn.client, two);
  await pass(200);

  expect(drawn.count('Toast.message')).toBe(0);
  expect(speak.mock.calls).toEqual([['Loading saved data…']]);
  expect(drawn.page()).not.toContain('Paris');
  // the only screen there is, and it is that of `/`
  expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Trips']);
  expect(router.canGoBack()).toBe(false);
  expect(server.calls(trip)).toEqual([]);
});

test('K10 the same person keeps the place', async () => {
  const server = fakeServer();
  server.on(trip, { status: 200, body: '"Rome"' });
  await leave(one);
  const drawn = await drawClient({ routes: { trip: Trip } });
  await pass(0);
  await act(async () => router.push('/trip'));

  await signIn(server, drawn.client);
  await pass(0);

  expect(drawn.page()).toContain('To Rome');
  expect(router.canGoBack()).toBe(true);
});

test.each(['signOut', 'signOutEverywhere'] as const)('K10 a sign-out goes home: %s', async (action) => {
  const drawn = await drawSignedIn({ routes: { trip: Trip } });
  await act(async () => router.push('/trip'));
  await act(async () => router.push('/account'));
  await pass(0);
  const loads = drawn.server.calls(trip).length;
  drawn.server.on('POST /auth/signout', { status: 204 });
  drawn.server.on('POST /auth/signout-all', { status: 204 });

  await act(async () => drawn.client.auth[action]());
  await pass(0);
  expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Sign in']);
  expect(linksOf(drawn)).toEqual([]);

  await signIn(drawn.server, drawn.client);
  await pass(0);
  expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Trips']);
  expect(router.canGoBack()).toBe(false);
  expect(drawn.server.calls(trip)).toHaveLength(loads);
});

test('K8 an ending with saved data keeps the screen', async () => {
  const drawn = await drawSignedIn({ routes: { trip: Trip } });
  await act(async () => router.push('/trip'));
  await pass(0);
  drawn.server.on(check, refused);

  await act(async () => drawn.client.auth.refresh());
  await pass(0);

  expect(drawn.client.auth.getState()).toMatchObject({ status: 'signedOut', saved: true });
  expect(drawn.page()).toContain('To Paris');
  expect(linksOf(drawn)).toEqual(both);
});
