import { onlineManager } from '@tanstack/react-query';
import { act } from 'react';
import { AccessibilityInfo } from 'react-native';

import { pass } from '../../test/clock';
import { broken, clockOf, list, now, startDay } from '../../test/data';
import { drawPages, lookAt, rows } from '../../test/pages';
import { check, refused } from '../../test/person';
import { setNetwork } from '../../test/phone';
import { wakingLine } from './waking';

let speak: jest.SpyInstance;
beforeEach(() => {
  startDay();
  speak = jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockClear();
});
afterEach(() => {
  onlineManager.setOnline(true);
  jest.restoreAllMocks();
});

const signedOut = `Banner: Signed out. Showing what was saved at ${clockOf(now)}.`;

/** a list on screen when the server ends the session */
const drawSignedOut = async (last: number) => {
  const drawn = await drawPages({ last });
  drawn.server.on(check, refused);
  await act(async () => drawn.client.auth.refresh());
  await pass(0);
  expect(drawn.client.auth.getState()).toMatchObject({ status: 'signedOut', saved: true });

  return drawn;
};

describe('K24 signed out', () => {
  const disabled = ['[Load more]', '[Sign in]', ...rows(1), 'reason: Sign in to load more.'];

  test('a further page', async () => {
    const drawn = await drawSignedOut(2);
    expect(lookAt(drawn)).toEqual([signedOut, ...disabled]);
    expect(drawn.focusable('Button.fill')).toBe(false);

    // a network alone would not let them load more, so the reason stays
    await setNetwork(false);
    expect(lookAt(drawn)).toEqual([signedOut, ...disabled.filter((line) => line !== '[Sign in]')]);
  });

  test('no further page', async () => {
    const drawn = await drawSignedOut(1);

    expect(lookAt(drawn)).toEqual([signedOut, '[Sign in]', ...rows(1)]);
  });
});

test('K24 the waking line and a failure are announced', async () => {
  const drawn = await drawPages();
  const answer = drawn.server.hold(list);
  await drawn.press();
  speak.mockClear();
  await pass(5_000);
  await answer(broken);
  await pass(0);

  expect(speak.mock.calls.map(([text]) => text)).toEqual([wakingLine, "Couldn't load more."]);
});
