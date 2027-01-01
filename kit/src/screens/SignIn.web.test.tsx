import { screen } from '@testing-library/react';

import { leavePage, listen, restorePage } from '../../test/browser';
import { drawClient, drawSignedIn } from '../../test/client';
import { holdClock, pass } from '../../test/clock';
import { check, refused } from '../../test/person';
import { fakeServer } from '../../test/server';
import { drawLeft, reasons, sentences } from '../../test/signin';
import { page } from '../client/page';
import { SignInRoute } from '.';
import { wakingLine } from './waking';

beforeEach(holdClock);

const unavailable = `Couldn't sign in. ${sentences.unavailable}`;
const status = () => screen.getByTestId('Announcer.status').textContent;

const drawSignedOut = async () => {
  fakeServer().on(check, refused);
  const drawn = await drawClient({ start: '/account' });
  await pass(0);

  return drawn;
};

describe('K17 a banner leaves', () => {
  const lefts = [...reasons.map(([reason]) => reason), 'ended', 'hereOnly'] as const;

  test.each(lefts)('%s, and the person comes Back', async (left) => {
    const drawn = await drawLeft(left);
    expect(status()).toBe(drawn.text('Banner.text'));

    await drawn.press('Button.fill');
    expect([drawn.count('Banner.root'), status()]).toEqual([0, '']);

    leavePage();
    await restorePage();
    await pass(0);
    expect([drawn.count('Banner.root'), drawn.text('Button.label')]).toEqual([0, 'Continue with Google']);
  });

  test.each(lefts)('%s, and the attempt fails', async (left) => {
    const drawn = await drawLeft(left);
    const heard = listen('status');
    await drawn.press('Button.fill');
    await pass(75_000);

    expect([drawn.count('Banner.root'), drawn.text('Banner.text')]).toEqual([1, unavailable]);
    expect(heard.at(-1)).toBe(unavailable);
  });
});

test('K17 waking', async () => {
  const drawn = await drawSignedOut();
  const heard = listen('status');
  await drawn.press('Button.fill');
  await pass(4_999);
  expect([drawn.count('Banner.root'), heard]).toEqual([0, []]);

  await pass(1);
  expect(wakingLine).toBe('Still waiting. The server may be waking up, which can take a minute.');
  expect([drawn.count('Banner.root'), drawn.text('Banner.text'), status()]).toEqual([1, wakingLine, wakingLine]);
  expect(drawn.inside('Screen.children').filter((part) => /root$/.test(part))).toEqual(['Button.root', 'Banner.root']);

  await restorePage();
  await pass(0);
  expect([drawn.count('Banner.root'), status()]).toEqual([0, '']);
  expect(heard).toEqual([wakingLine]);
});

test('K17 busy', async () => {
  const drawn = await drawSignedOut();
  await drawn.press('Button.fill');
  await drawn.press('Button.fill');

  expect(drawn.text('Button.label')).toBe('Signing in…');
  expect(page.assign).toHaveBeenCalledTimes(1);
});

describe('K17 a press that never left', () => {
  test('ends at the request limit', async () => {
    const drawn = await drawSignedOut();
    await drawn.press('Button.fill');
    await pass(74_999);
    expect(drawn.text('Button.label')).toBe('Signing in…');

    await pass(1);
    expect(unavailable).toBe("Couldn't sign in. Sign-in isn't available right now. Try again in a minute.");
    expect([drawn.count('Banner.root'), drawn.text('Banner.text')]).toEqual([1, unavailable]);
    expect(drawn.text('Button.label')).toBe('Continue with Google');

    await drawn.press('Button.fill');
    expect(page.assign).toHaveBeenCalledTimes(2);
    expect(drawn.count('Banner.root')).toBe(0);
  });

  test('ends when the page is back', async () => {
    const drawn = await drawSignedOut();
    await drawn.press('Button.fill');
    leavePage();
    await restorePage();
    await pass(0);
    expect([drawn.count('Banner.root'), drawn.text('Button.label')]).toEqual([0, 'Continue with Google']);

    await pass(75_000);
    expect(drawn.count('Banner.root')).toBe(0);
    await drawn.press('Button.fill');
    expect(page.assign).toHaveBeenCalledTimes(2);
  });

  test('leaves the next press its whole time', async () => {
    const drawn = await drawSignedOut();
    await drawn.press('Button.fill');
    await restorePage();
    await pass(40_000);
    await drawn.press('Button.fill');
    await pass(74_999);
    expect(drawn.text('Button.label')).toBe('Signing in…');

    await pass(1);
    expect(drawn.text('Banner.text')).toBe(unavailable);
  });
});

test('K17 /signin signed in', async () => {
  const drawn = await drawSignedIn({ start: '/signin?return=%2Faccount', routes: { signin: SignInRoute } });

  expect(window.location.pathname + window.location.search).toBe('/');
  expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Trips']);
});
