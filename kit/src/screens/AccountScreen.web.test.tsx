import { screen } from '@testing-library/react';
import { router } from 'expo-router';
import { act } from 'react';

import { drawAccount, drawAsked, everywhere, failure, labelsOf, pressLabel } from '../../test/account';
import { listen } from '../../test/browser';
import { holdClock, pass } from '../../test/clock';
import { wakingLine } from './waking';

beforeEach(holdClock);

const out = 'POST /auth/signout';
const all = 'POST /auth/signout-all';
const region = (name: string) => screen.getByTestId(name).textContent;

test('K17 the dialogs', async () => {
  const drawn = await drawAsked();
  expect(drawn.text('ConfirmDialog.message')).toBe(everywhere);
  await pressLabel(drawn, 'Cancel');
  await pass(200);

  drawn.server.on(out, { status: 204 });
  await pressLabel(drawn, 'Sign out');
  expect([drawn.count('Dialog.root'), drawn.server.calls(out).length]).toEqual([0, 1]);
  await pass(0);
  expect([drawn.count('Screen.title'), drawn.text('Screen.title'), window.location.pathname]).toEqual([1, 'Sign in', '/']);
});

test('K17 busy', async () => {
  const drawn = await drawAccount();
  const answer = drawn.server.hold(out);
  await pressLabel(drawn, 'Sign out');

  expect(labelsOf(drawn)).toEqual(['Signing out…', 'Sign out everywhere']);
  expect([drawn.count('Button.reason'), drawn.text('Button.reason')]).toEqual([1, 'Signing out…']);
  expect([0, 1].map((index) => drawn.focusable('Button.fill', index))).toEqual([true, false]);
  await pressLabel(drawn, 'Signing out…');
  await pressLabel(drawn, 'Sign out everywhere');
  expect([drawn.count('Dialog.root'), drawn.server.calls(out).length, drawn.server.calls(all).length]).toEqual([0, 1, 0]);

  await answer({ status: 503 });
  await pass(0);
  expect([labelsOf(drawn), drawn.count('Button.reason')]).toEqual([['Sign out', 'Sign out everywhere'], 0]);
});

test('K17 waking', async () => {
  const drawn = await drawAccount();
  const heard = listen('status');
  drawn.server.on(out, 'never');
  await pressLabel(drawn, 'Sign out');
  await pass(4_999);
  expect([drawn.count('Banner.root'), heard]).toEqual([0, []]);

  await pass(1);
  expect([drawn.count('Banner.root'), drawn.text('Banner.text'), region('Announcer.status')]).toEqual([1, wakingLine, wakingLine]);
  expect(drawn.inside('Screen.children').filter((part) => /^Stack$|root$/.test(part)))
    .toEqual(['Stack', 'Button.root', 'Button.root', 'Banner.root']);
  await pass(0);
  expect(heard).toEqual([wakingLine]);
});

test('K17 waking in a dialog', async () => {
  const drawn = await drawAsked();
  const heard = listen('status');
  drawn.server.on(all, 'never');
  await pressLabel(drawn, 'Sign out everywhere');
  await pass(4_999);
  expect(region('ConfirmDialog.status')).toBe(everywhere);

  await pass(1);
  expect(region('ConfirmDialog.status')).toBe(wakingLine);
  await pass(0);
  expect([drawn.count('Banner.root'), heard]).toEqual([0, []]);
});

test('K17 failed with no dialog', async () => {
  const drawn = await drawAccount();
  const answer = drawn.server.hold(out);
  await pressLabel(drawn, 'Sign out');
  await pass(5_000);
  expect(drawn.count('Banner.root')).toBe(1);

  await answer({ status: 503 });
  await pass(0);
  expect([drawn.text('Toast.message'), region('Announcer.alert')]).toEqual([failure, `Error: ${failure}`]);
  expect([drawn.count('Banner.root'), region('Announcer.status'), drawn.count('Dialog.root')]).toEqual([0, '', 0]);

  drawn.server.on(out, 'never');
  await pressLabel(drawn, 'Sign out');
  expect(region('Announcer.alert')).toBe('');
  await pass(200);
  expect([drawn.count('Toast.message'), drawn.server.calls(out).length]).toEqual([0, 2]);
});

test('K17 the toast leaves when the other question is asked', async () => {
  const drawn = await drawAccount();
  drawn.server.on(out, 'fails');
  await pressLabel(drawn, 'Sign out');
  await pass(0);
  expect(drawn.text('Toast.message')).toBe(failure);

  await pressLabel(drawn, 'Sign out everywhere');
  await pass(200);

  expect([drawn.count('Dialog.root'), drawn.count('Toast.message')]).toEqual([1, 0]);
});

test('K17 failed once its dialog has gone, with the browser\'s Back', async () => {
  const drawn = await drawAccount('/');
  await act(async () => router.push('/account'));
  await pressLabel(drawn, 'Sign out everywhere');
  const answer = drawn.server.hold(all);
  await pressLabel(drawn, 'Sign out everywhere');
  await act(async () => router.back());
  expect([drawn.count('Dialog.root'), drawn.text('Screen.title')]).toEqual([0, 'Trips']);

  await answer({ status: 503 });
  await pass(0);

  expect(drawn.text('Toast.message')).toBe(failure);
});

test('K17 "Sign out" keeps focus through an attempt', async () => {
  const drawn = await drawAccount();
  const answer = drawn.server.hold(out);
  const button = screen.getAllByTestId('Button.fill')[0];
  await act(async () => button.focus());
  await pressLabel(drawn, 'Sign out');
  expect([button.textContent, document.activeElement === button]).toEqual(['Signing out…', true]);

  await answer({ status: 503 });
  await pass(0);
  expect([button.textContent, document.activeElement === button]).toEqual(['Sign out', true]);
});
