import { onlineManager } from '@tanstack/react-query';
import { act } from 'react';
import { Platform } from 'react-native';

import { drawClient } from '../../test/client';
import { holdClock, pass } from '../../test/clock';
import { check, refused } from '../../test/person';
import { fakeServer } from '../../test/server';
import { drawLeft, ended, hereOnly, reasons } from '../../test/signin';

beforeEach(holdClock);
afterEach(() => onlineManager.setOnline(true));

test.each(reasons)('K17 each reason: %s', async (reason, sentence) => {
  const drawn = await drawLeft(reason);

  expect([drawn.count('Banner.text'), drawn.text('Banner.text')]).toEqual([1, `Couldn't sign in. ${sentence}`]);
  expect(drawn.text('Screen.title')).toBe('Sign in');
  expect(drawn.inside('Screen.children').filter((part) => /root$/.test(part))).toEqual(['Banner.root', 'Button.root']);
});

test.each([['ended', ended], ['hereOnly', hereOnly]] as const)('K17 %s', async (left, text) => {
  const drawn = await drawLeft(left);

  expect([drawn.count('Banner.text'), drawn.text('Banner.text')]).toEqual([1, text]);
  expect(drawn.count('Header.link')).toBe(0);
});

test('K17 busy', async () => {
  const server = fakeServer();
  server.on(check, refused);
  server.on('GET /health', 'never');
  const drawn = await drawClient();
  await pass(0);
  expect([drawn.text('Button.label'), drawn.count('Banner.root'), drawn.count('Screen.back')]).toEqual(['Continue with Google', 0, 0]);

  await drawn.press('Button.fill');
  expect(drawn.text('Button.label')).toBe('Signing in…');
  await drawn.press('Button.fill');
  await pass(0);

  expect(drawn.text('Button.label')).toBe('Signing in…');
  // the web's one attempt is a navigation: SignIn.web.test.tsx counts it
  expect(server.calls('GET /health')).toHaveLength(Platform.OS === 'web' ? 0 : 1);
});

test('K17 no network', async () => {
  const server = fakeServer();
  server.on(check, refused);
  const drawn = await drawClient();
  await pass(0);
  const sent = server.calls().length;

  await act(async () => onlineManager.setOnline(false));

  expect([drawn.text('Button.label'), drawn.text('Button.reason')]).toEqual(['Continue with Google', 'Signing in needs a connection.']);
  expect(drawn.focusable('Button.fill')).toBe(false);
  await drawn.press('Button.fill');
  expect(server.calls()).toHaveLength(sent);
  expect(drawn.text('Button.label')).toBe('Continue with Google');

  await act(async () => onlineManager.setOnline(true));
  expect([drawn.count('Button.reason'), drawn.focusable('Button.fill')]).toEqual([0, true]);
});
