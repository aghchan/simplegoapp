import { onlineManager } from '@tanstack/react-query';
import { act } from 'react';

import { drawAccount, drawAsked, everywhere, failure, labelsOf, pressLabel } from '../../test/account';
import { holdClock, pass } from '../../test/clock';
import { as, check, one } from '../../test/person';
import { tokens } from '../ui';
import { wakingLine } from './waking';

beforeEach(holdClock);
afterEach(() => onlineManager.setOnline(true));

const all = 'POST /auth/signout-all';

test.each([['a@example.test', 'Signed in as a@example.test'], ['', 'Signed in']])('K17 who: "%s"', async (email, line) => {
  const drawn = await drawAccount();
  drawn.server.on(check, as({ ...one, email }));
  await act(async () => drawn.client.auth.refresh());

  expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Account']);
  expect([drawn.count('Text'), drawn.text('Text'), drawn.count('Banner.root')]).toEqual([1, line, 0]);
  expect(labelsOf(drawn)).toEqual(['Sign out', 'Sign out everywhere']);
  const { surface } = tokens.light.color;
  expect([0, 1].map((index) => drawn.style('Button.fill', 'backgroundColor', index))).toEqual([surface, surface]);
  expect(drawn.inside('Screen.children').filter((part) => /^Text$|^Stack$|root$/.test(part)))
    .toEqual(['Text', 'Stack', 'Button.root', 'Button.root']);
});

describe('K17 the dialogs: Sign out everywhere', () => {
  test('"Cancel" sends nothing', async () => {
    const drawn = await drawAsked();
    const sent = drawn.server.calls().length;
    expect(drawn.text('Dialog.title')).toBe('Sign out everywhere?');
    expect(labelsOf(drawn)).toEqual(['Sign out', 'Sign out everywhere', 'Cancel', 'Sign out everywhere']);
    expect(drawn.style('Button.fill', 'backgroundColor', 3)).toBe(tokens.light.color.danger);

    await pressLabel(drawn, 'Cancel');
    await pass(200);

    expect(drawn.count('Dialog.root')).toBe(0);
    expect(drawn.server.calls()).toHaveLength(sent);
  });

  test('confirmed', async () => {
    const drawn = await drawAsked();
    drawn.server.on(all, { status: 204 });
    await pressLabel(drawn, 'Sign out everywhere');
    await pass(200);

    expect(drawn.server.calls(all)).toHaveLength(1);
    expect([drawn.count('Screen.title'), drawn.text('Screen.title'), drawn.count('Dialog.root')]).toEqual([1, 'Sign in', 0]);
  });
});

test('K17 busy in a dialog', async () => {
  const drawn = await drawAsked();
  const answer = drawn.server.hold(all);
  await pressLabel(drawn, 'Sign out everywhere');

  expect(labelsOf(drawn)).toEqual(['Sign out', 'Sign out everywhere', 'Cancel', 'Signing out…']);
  await pressLabel(drawn, 'Signing out…');
  await pressLabel(drawn, 'Cancel');
  expect([drawn.count('Dialog.root'), drawn.server.calls(all).length]).toEqual([1, 1]);

  await answer({ status: 204 });
  await pass(0);
  expect(drawn.text('Screen.title')).toBe('Sign in');
});

test.each([['503', { status: 503 }], ['no network', 'fails'], ['timeout', 'never']] as const)(
  'K17 failed in a dialog: %s',
  async (name, reply) => {
    const drawn = await drawAsked();
    const question = drawn.text('ConfirmDialog.message');
    expect(question.startsWith(everywhere)).toBe(true);
    const answer = drawn.server.hold(all);
    await pressLabel(drawn, 'Sign out everywhere');
    await pass(5_000);
    expect(drawn.text('ConfirmDialog.message')).toBe(wakingLine);

    if (name === 'timeout') await pass(70_000);
    else await answer(reply);
    await pass(0);

    expect(drawn.text('ConfirmDialog.message')).toBe(question);
    expect(drawn.text('ConfirmDialog.error')).toBe(`Error: ${failure}`);
    expect([drawn.count('Toast.message'), drawn.count('Banner.root')]).toEqual([0, 0]);
    expect(labelsOf(drawn)).toEqual(['Sign out', 'Sign out everywhere', 'Cancel', 'Sign out everywhere']);

    drawn.server.on(all, { status: 204 });
    await pressLabel(drawn, 'Sign out everywhere');
    await pass(0);
    expect([drawn.server.calls(all).length, drawn.text('Screen.title')]).toEqual([2, 'Sign in']);
  },
);

test('K17 a question asked again has no error', async () => {
  const drawn = await drawAsked();
  drawn.server.on(all, { status: 503 });
  await pressLabel(drawn, 'Sign out everywhere');
  await pass(0);
  expect(drawn.text('ConfirmDialog.error')).toBe(`Error: ${failure}`);
  await pressLabel(drawn, 'Cancel');
  await pass(200);

  await pressLabel(drawn, 'Sign out everywhere');

  expect([drawn.count('Dialog.root'), drawn.text('ConfirmDialog.error')]).toEqual([1, '']);
});

test('K17 no network', async () => {
  const drawn = await drawAccount();
  const sent = drawn.server.calls().length;
  await act(async () => onlineManager.setOnline(false));

  expect(labelsOf(drawn)).toEqual(['Sign out', 'Sign out everywhere']);
  for (const index of [0, 1]) {
    expect(drawn.text('Button.reason', index)).toBe('Signing out needs a connection.');
    expect(drawn.focusable('Button.fill', index)).toBe(false);
    await drawn.press('Button.fill', index);
  }
  expect([drawn.count('Dialog.root'), drawn.server.calls().length]).toEqual([0, sent]);

  await act(async () => onlineManager.setOnline(true));
  expect(drawn.count('Button.reason')).toBe(0);
});
