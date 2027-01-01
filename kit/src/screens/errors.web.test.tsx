import { router } from 'expo-router';
import { act } from 'react';

import { holdClock } from '../../test/clock';
import { drawSignedIn } from '../../test/client';
import { page } from '../client/page';
import { Screen, Text } from '../ui';

let thrown: Error | undefined;
const Fragile = () => {
  if (thrown) throw thrown;

  return <Screen title="Trip"><Text>To Paris</Text></Screen>;
};

beforeEach(() => {
  holdClock();
  jest.spyOn(console, 'error').mockImplementation(() => {});
  jest.spyOn(page, 'reload').mockImplementation(() => {});
});
afterEach(() => jest.restoreAllMocks());

describe('K18 a route whose script is gone', () => {
  /** opens a route that throws, then lets it draw: a `retry` would show it */
  const pressTryAgain = async (error: Error) => {
    thrown = error;
    const drawn = await drawSignedIn({ routes: { trip: Fragile } });
    await act(async () => router.push('/trip'));
    const at = drawn.count('Screen.title') - 1;
    expect(drawn.text('Screen.title', at)).toBe('Something went wrong');

    thrown = undefined;
    await drawn.press('Button.fill');

    return drawn.text('Screen.title', at);
  };

  test("the loader's error: one reload and no retry", async () => {
    // what the export's loader rejects with when a script does not load
    const gone = Object.assign(new Error('Loading module /_expo/static/js/web/trip-1.js failed.'), { name: 'AsyncRequireError' });

    expect(await pressTryAgain(gone)).toBe('Something went wrong');
    expect(page.reload).toHaveBeenCalledTimes(1);
  });

  test('another error: one retry and no reload', async () => {
    expect(await pressTryAgain(new Error('the trip of one@a.example'))).toBe('Trip');
    expect(page.reload).toHaveBeenCalledTimes(0);
  });
});
