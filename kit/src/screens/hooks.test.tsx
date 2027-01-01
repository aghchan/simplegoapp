import { onlineManager } from '@tanstack/react-query';
import { act } from 'react';
import { Platform } from 'react-native';

import { holdClock, pass } from '../../test/clock';
import { drawSignedIn } from '../../test/client';
import { draw } from '../../test/draw';
import { check, one, orders, refused, signedIn, watch } from '../../test/person';
import { ApiError, unwrap, useAuth, useConnection, useFailure, useMutation, type AppClient } from '../client';
import { Text, UIProvider } from '../ui';
import { useWaited } from './waking';

beforeEach(holdClock);
afterEach(() => {
  onlineManager.setOnline(true);
  jest.restoreAllMocks();
});

const load = (client: AppClient<any>) => (client.api as any).GET('/orders').then(unwrap);

test.each([['useAuth', useAuth], ['useConnection', useConnection], ['useFailure', useFailure]])(
  'K15 outside AppRoot: %s',
  async (name, hook: () => unknown) => {
    jest.spyOn(console, 'error').mockImplementation(() => {});
    const Caller = () => {
      hook();

      return null;
    };
    const message = `${name} must be used inside AppRoot`;

    await expect(draw(<Caller />)).rejects.toThrow(message);
    await expect(draw(<UIProvider appName="Fixture"><Caller /></UIProvider>)).rejects.toThrow(message);
  },
);

test('K15 useAuth', async () => {
  const seen: ReturnType<typeof useAuth>[] = [];
  const index = () => {
    const auth = useAuth();
    seen.push(auth);

    return null;
  };
  const { client, server } = await drawSignedIn({ routes: { index } });

  expect(seen.at(-1)).toEqual({
    ...signedIn(), signIn: client.auth.signIn, signOut: client.auth.signOut, signOutEverywhere: client.auth.signOutEverywhere,
  });

  server.on(check, { status: 200, body: { ...one, email: 'new@a.example' } });
  await act(async () => client.auth.refresh());
  expect(seen.at(-1)).toMatchObject({ email: 'new@a.example' });
});

test('K5 useConnection', async () => {
  let connection: ReturnType<typeof useConnection> | undefined;
  const index = () => {
    connection = useConnection();

    return null;
  };
  const { client, server } = await drawSignedIn({ routes: { index } });
  expect(connection).toEqual({ online: true, waking: false });

  const answer = server.hold(orders);
  watch(load(client));
  await pass(4_999);
  expect(connection).toEqual({ online: true, waking: false });
  await pass(1);
  expect(connection).toEqual({ online: true, waking: true });
  await answer({ status: 200, body: {} });
  expect(connection).toEqual({ online: true, waking: false });

  await act(async () => onlineManager.setOnline(false));
  expect(connection).toEqual({ online: false, waking: false });
});

/** a route with the hook in hand */
async function drawFailing() {
  let fail!: ReturnType<typeof useFailure>;
  let save!: () => Promise<unknown>;
  const index = () => {
    fail = useFailure();
    const { mutateAsync } = useMutation({
      mutationFn: () => load(drawn.client),
      onError: (error) => void fail(error, "Couldn't save the trip."),
    });
    save = mutateAsync;

    return <Text>Breakfast</Text>;
  };
  const drawn = await drawSignedIn({ routes: { index } });

  return { ...drawn, fail: (...args: Parameters<typeof fail>) => fail(...args), save: () => save() };
}

describe('useFailure', () => {
  test('a failure, and its removal', async () => {
    const drawn = await drawFailing();
    const onPress = jest.fn();
    let remove = () => {};
    await act(async () => {
      remove = drawn.fail(new ApiError('network'), "Couldn't save the trip.", { label: 'Try again', onPress });
    });

    expect(drawn.text('Toast.message')).toBe("Couldn't save the trip.");
    expect(drawn.count('Toast.icon')).toBe(1);
    await drawn.press('LinkButton.fill');
    expect(onPress).toHaveBeenCalledTimes(1);
    await pass(200);
    expect(drawn.count('Toast.message')).toBe(0);

    await act(async () => {
      remove = drawn.fail(new Error('x'), "Couldn't save the trip.");
    });
    expect(drawn.count('Toast.message')).toBe(1);
    await act(async () => remove());
    await pass(200);
    expect(drawn.count('Toast.message')).toBe(0);
  });

  test('a session that ended', async () => {
    const drawn = await drawFailing();

    await act(async () => drawn.fail(new ApiError('ended'), "Couldn't save the trip.")());

    expect(drawn.count('Toast.message')).toBe(0);
  });
});

test('K6 the toast', async () => {
  const drawn = await drawFailing();
  drawn.server.on(orders, { status: 503 });
  const press = () => act(async () => watch(drawn.save()));
  await press();
  await pass(0);
  expect(drawn.text('Toast.message')).toBe("Couldn't save the trip.");
  const regions = () => (Platform.OS === 'web' ? ['status', 'alert'].map((name) => drawn.text(`Announcer.${name}`)).join() : '');

  drawn.server.on(orders, refused);
  const seen = await press();
  await pass(0);
  await pass(200);

  expect(seen.error).toMatchObject({ kind: 'ended' });
  expect(drawn.client.auth.getState()).toMatchObject({ status: 'signedOut', ended: true });
  expect(drawn.count('Toast.message')).toBe(0);
  expect(regions()).not.toContain("Couldn't save");

  const later = await press();
  await pass(0);
  await pass(200);
  expect(later.error).toMatchObject({ kind: 'ended' });
  expect(drawn.count('Toast.message')).toBe(0);
  expect(regions()).not.toContain("Couldn't save");
});

test('a wait is long once it has lasted five seconds, and the next one starts anew', async () => {
  const Wait = ({ active }: { active: boolean }) => <Text>{useWaited(active) ? 'long' : 'short'}</Text>;
  const wait = (active: boolean) => <UIProvider appName="Fixture"><Wait active={active} /></UIProvider>;
  const drawn = await draw(wait(false));
  await pass(6_000);
  expect(drawn.text('Text')).toBe('short');

  await drawn.update(wait(true));
  await pass(4_999);
  expect(drawn.text('Text')).toBe('short');
  await pass(1);
  expect(drawn.text('Text')).toBe('long');

  await drawn.update(wait(false));
  expect(drawn.text('Text')).toBe('short');
  await drawn.update(wait(true));
  expect(drawn.text('Text')).toBe('short');
});
