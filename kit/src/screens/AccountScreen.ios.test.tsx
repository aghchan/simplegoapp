import { onlineManager } from '@tanstack/react-query';
import { router, useUnstableGlobalHref } from 'expo-router';
import { act } from 'react';
import { AccessibilityInfo } from 'react-native';

import { drawAccount, drawAsked, everywhere, failure, labelsOf, pressLabel, removal } from '../../test/account';
import { drawClient } from '../../test/client';
import { holdClock, pass } from '../../test/clock';
import type { Drawn } from '../../test/drawn';
import { item, leave, one, saved } from '../../test/person';
import { setNetwork, storage } from '../../test/phone';
import { fakeServer } from '../../test/server';
import { tokens } from '../ui';
import { AccountScreen, SignInRoute } from '.';
import { wakingLine } from './waking';

let speak: jest.SpyInstance;
beforeEach(() => {
  holdClock();
  speak = jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockClear();
});
afterEach(() => {
  onlineManager.setOnline(true);
  jest.restoreAllMocks();
});

const out = 'POST /auth/signout';
const all = 'POST /auth/signout-all';
const spoken = (): string[] => speak.mock.calls.map(([text]) => text);

let address = '';
function Address() {
  address = useUnstableGlobalHref();

  return null;
}

const routes = {
  account: () => <><AccountScreen /><Address /></>,
  signin: () => <><SignInRoute /><Address /></>,
};

/** signed out, with the first person's trip saved */
async function drawSaved() {
  const server = fakeServer();
  await leave(one);
  const drawn = await drawClient({ start: '/account', routes });
  await pass(0);

  return { ...drawn, server };
}

const top = (drawn: Drawn, id: string): string => drawn.text(id, drawn.count(id) - 1);

describe('K17 the dialogs', () => {
  test('Sign out', async () => {
    const drawn = await drawAccount();
    drawn.server.on(out, { status: 204 });
    await pressLabel(drawn, 'Sign out');
    expect([drawn.text('Dialog.title'), drawn.text('ConfirmDialog.message')]).toEqual(['Sign out?', removal]);
    expect(labelsOf(drawn)).toEqual(['Sign out', 'Sign out everywhere', 'Cancel', 'Sign out']);
    expect(drawn.style('Button.fill', 'backgroundColor', 3)).toBe(tokens.light.color.danger);

    await pressLabel(drawn, 'Cancel');
    await pass(200);
    expect([drawn.count('Dialog.root'), drawn.server.calls(out).length]).toEqual([0, 0]);

    await pressLabel(drawn, 'Sign out');
    await pressLabel(drawn, 'Sign out');
    await pass(0);
    expect([drawn.server.calls(out).length, drawn.server.calls(all).length]).toEqual([1, 0]);
    expect([drawn.count('Screen.title'), drawn.text('Screen.title'), saved()]).toEqual([1, 'Sign in', []]);
  });

  test('Sign out everywhere', async () => {
    const drawn = await drawAsked();

    expect(drawn.text('ConfirmDialog.message')).toBe(`${everywhere} ${removal}`);
  });
});

test.each([['Sign out', out], ['Sign out everywhere', all]])('K17 waking, and failed in a dialog: %s', async (label, route) => {
  const drawn = await drawAccount();
  await pressLabel(drawn, label);
  const question = drawn.text('ConfirmDialog.message');
  const answer = drawn.server.hold(route);
  speak.mockClear();
  await pressLabel(drawn, label);
  await pass(4_999);
  expect(spoken()).toEqual([]);

  await pass(1);
  expect([drawn.text('ConfirmDialog.message'), drawn.count('Banner.root'), spoken()]).toEqual([wakingLine, 0, [wakingLine]]);

  await answer({ status: 503 });
  await pass(0);
  // the error last, so that it is what a listener is left with
  expect(spoken()).toEqual([wakingLine, question, `Error: ${failure}`]);
  expect([drawn.text('ConfirmDialog.error'), drawn.count('Toast.message')]).toEqual([`Error: ${failure}`, 0]);
});

describe('K17 signed out with saved data', () => {
  test('what it draws', async () => {
    const drawn = await drawSaved();

    expect([drawn.text('Screen.title'), drawn.count('Text'), drawn.text('Text')]).toEqual(['Account', 1, 'Signed out']);
    expect(labelsOf(drawn)).toEqual(['Sign in', 'Remove saved data']);
    const { primary, surface } = tokens.light.color;
    expect([0, 1].map((index) => drawn.style('Button.fill', 'backgroundColor', index))).toEqual([primary, surface]);
    expect(drawn.inside('Screen.children').filter((part) => /^Text$|^Stack$|root$/.test(part)))
      .toEqual(['Text', 'Stack', 'Button.root', 'Button.root']);
  });

  test('"Sign in"', async () => {
    const drawn = await drawSaved();
    await pressLabel(drawn, 'Sign in');
    await pass(0);

    expect([address, top(drawn, 'Screen.title'), drawn.server.calls()]).toEqual(['/signin', 'Sign in', []]);
    await drawn.press('LinkButton.fill');
    expect(address).toBe('/account');
  });

  test('"Remove saved data"', async () => {
    const drawn = await drawSaved();
    await setNetwork(false);
    const before = saved();
    expect(before).toHaveLength(1);

    await pressLabel(drawn, 'Remove saved data');
    expect([drawn.text('Dialog.title'), drawn.text('ConfirmDialog.message')])
      .toEqual(['Remove saved data?', "You'll need a connection to see it again."]);
    expect(labelsOf(drawn)).toEqual(['Sign in', 'Remove saved data', 'Cancel', 'Remove saved data']);
    expect(drawn.style('Button.fill', 'backgroundColor', 3)).toBe(tokens.light.color.danger);

    await pressLabel(drawn, 'Cancel');
    await pass(200);
    expect([drawn.count('Dialog.root'), saved(), item()]).toEqual([0, before, one]);

    await pressLabel(drawn, 'Remove saved data');
    await pressLabel(drawn, 'Remove saved data');
    await pass(200);
    expect([saved(), item(), drawn.server.calls()]).toEqual([[], null, []]);
    expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Sign in']);
    expect([drawn.count('Dialog.root'), drawn.count('Header.link')]).toEqual([0, 0]);
  });
});

test('K10 a refused removal, drawn', async () => {
  const drawn = await drawAccount();
  drawn.server.on(out, { status: 204 });
  // what a screen of theirs has loaded, which the phone goes on showing
  await act(async () => drawn.client.queries.setQueryData(['trip', 1], 'Paris'));
  storage.refuse('remove');
  await pressLabel(drawn, 'Sign out');
  await pressLabel(drawn, 'Sign out');
  await pass(200);

  expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Trips']);
  expect([drawn.count('Header.link'), router.canGoBack()]).toEqual([2, false]);
  await act(async () => router.push('/account'));
  expect(labelsOf(drawn)).toEqual(['Sign in', 'Remove saved data']);

  await pressLabel(drawn, 'Remove saved data');
  await pressLabel(drawn, 'Remove saved data');
  await pass(200);
  expect([drawn.count('Dialog.root'), top(drawn, 'Screen.title'), labelsOf(drawn)])
    .toEqual([0, 'Account', ['Sign in', 'Remove saved data']]);
  expect(saved()).toHaveLength(1);
});
