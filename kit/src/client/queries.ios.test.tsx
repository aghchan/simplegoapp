import { focusManager, onlineManager, QueryClientProvider, useQuery } from '@tanstack/react-query';

import { holdClock, pass } from '../../test/clock';
import { draw } from '../../test/draw';
import { bringToFront, network, restart, returnToFront, sendToBack, setNetwork } from '../../test/phone';
import { followDevice } from './follow';
import { createQueries } from './queries';

beforeEach(holdClock);
afterEach(() => {
  onlineManager.setOnline(true);
  focusManager.setFocused(undefined);
});

/** a query on screen, with data 61 s old, and a client that follows the phone */
async function start() {
  const load = jest.fn(async () => 1);
  const Orders = () => {
    useQuery({ queryKey: ['orders'], queryFn: load });

    return null;
  };
  const stop = followDevice();
  await draw(<QueryClientProvider client={createQueries()}><Orders /></QueryClientProvider>);
  await pass(61_000);
  expect(load).toHaveBeenCalledTimes(1);

  return { load, stop };
}

describe('K3 the device', () => {
  test('a network again', async () => {
    const { load, stop } = await start();

    await setNetwork(false);
    expect(onlineManager.isOnline()).toBe(false);
    expect(load).toHaveBeenCalledTimes(1);
    await setNetwork(true);
    expect(load).toHaveBeenCalledTimes(2);
    stop();
  });

  test('the app comes to the front', async () => {
    const { load, stop } = await start();

    await sendToBack();
    expect(focusManager.isFocused()).toBe(false);
    expect(load).toHaveBeenCalledTimes(1);
    await returnToFront();
    expect(focusManager.isFocused()).toBe(true);
    expect(load).toHaveBeenCalledTimes(2);
    // what is fresh is not asked for again
    await bringToFront();
    expect(load).toHaveBeenCalledTimes(2);
    stop();
  });

  test('the network at the start', async () => {
    await setNetwork(false);
    const stop = followDevice();
    await pass(0);

    expect(onlineManager.isOnline()).toBe(false);
    stop();
  });

  test('a change that comes before the first reading', async () => {
    let read: (state: { isConnected: boolean }) => void;
    jest.spyOn(network, 'getNetworkStateAsync').mockReturnValueOnce(new Promise((resolve) => {
      read = resolve;
    }));
    const stop = followDevice();

    await setNetwork(false);
    read!({ isConnected: true });
    await pass(0);

    expect(onlineManager.isOnline()).toBe(false);
    stop();
  });

  test.each<[string, () => Promise<object>, boolean]>([
    ['says nothing of the network, and counts as online', () => Promise.resolve({}), true],
    ['fails, and changes nothing', () => Promise.reject(new Error('no module')), false],
  ])('a first reading that %s', async (_, reading, online) => {
    onlineManager.setOnline(false);
    jest.spyOn(network, 'getNetworkStateAsync').mockImplementationOnce(reading);
    const stop = followDevice();
    await pass(0);

    expect(onlineManager.isOnline()).toBe(online);
    stop();
  });

  test('once stopped', async () => {
    followDevice()();
    focusManager.setFocused(false);

    await setNetwork(false);
    await bringToFront();

    expect(onlineManager.isOnline()).toBe(true);
    expect(focusManager.isFocused()).toBe(false);
  });

  test('a first reading that comes once stopped', async () => {
    let read: (state: { isConnected: boolean }) => void;
    jest.spyOn(network, 'getNetworkStateAsync').mockReturnValueOnce(new Promise((resolve) => {
      read = resolve;
    }));
    followDevice()();

    read!({ isConnected: false });
    await pass(0);

    expect(onlineManager.isOnline()).toBe(true);
  });

  test('a client follows it while its AppRoot is mounted, and no longer', async () => {
    const detach = restart().internals.attach({ dismissToast: jest.fn(), clearToast: jest.fn(), goHome: jest.fn() });
    await setNetwork(false);
    expect(onlineManager.isOnline()).toBe(false);
    await setNetwork(true);

    detach();
    await setNetwork(false);

    expect(onlineManager.isOnline()).toBe(true);
  });
});
