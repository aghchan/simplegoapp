import { screen } from '@testing-library/react';

import { listen } from '../../test/browser';
import { pass } from '../../test/clock';
import { broken, clockOf, holdRefresh, now, ok, startDay, waits } from '../../test/data';
import { wakingLine } from './waking';

beforeEach(() => {
  startDay();
  // React reports to the console what a boundary caught
  jest.spyOn(console, 'error').mockImplementation(() => {});
});
afterEach(() => jest.restoreAllMocks());

const status = () => screen.getByTestId('Announcer.status').textContent;

test.each(waits)('K16 the waking line is announced: %s', async (_, draw) => {
  const drawn = await draw();
  expect(status()).toBe('Loading trips…');
  const heard = listen('status');

  await pass(5_000);
  expect([heard, status()]).toEqual([[wakingLine], wakingLine]);
  await drawn.letGo(ok('Rome'));
  expect([heard, status()]).toEqual([[wakingLine], '']);
});

test('K16 a failed refresh, retried, is announced', async () => {
  const drawn = await holdRefresh();
  expect(status()).toBe("Couldn't refresh. Trying again…");
  const heard = listen('status');
  const slow = "Couldn't refresh. Trying again… The server may be waking up.";

  await pass(5_000);
  expect(status()).toBe(slow);
  await drawn.letGo(broken);
  expect(heard).toEqual([slow, `Couldn't refresh. Showing what was loaded at ${clockOf(now)}.`]);
});
