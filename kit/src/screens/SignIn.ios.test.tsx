import { onlineManager } from '@tanstack/react-query';
import { router, Stack, useLocalSearchParams, useUnstableGlobalHref } from 'expo-router';
import { act } from 'react';
import { AccessibilityInfo } from 'react-native';

import { drawClient, drawSignedIn, Trip, trip } from '../../test/client';
import { holdClock, pass } from '../../test/clock';
import { as, check, grant, leave, one, redeem, refused, two } from '../../test/person';
import { setNetwork, sheet } from '../../test/phone';
import { fakeServer } from '../../test/server';
import { drawLeft, ended, failInSheet, reasons, sentences } from '../../test/signin';
import { typeInto } from '../../test/typing';
import { RETURN_ADDRESS } from '../client';
import { Button, Screen } from '../ui';
import { SignInRoute } from '.';
import { useOpenSignIn } from './openSignIn';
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

const unavailable = `Couldn't sign in. ${sentences.unavailable}`;
const spoken = (): string[] => speak.mock.calls.map(([text]) => text);
const from = '/trips/ab?keep=1';

let address = '';
function Address() {
  address = useUnstableGlobalHref();

  return null;
}

/** a trip with a "Sign in", as `DataView` and Account have one */
function OpenTrip() {
  useLocalSearchParams();
  const openSignIn = useOpenSignIn();

  return <><Trip /><Button label="Sign in" onPress={openSignIn} /><Address /></>;
}

const routes = {
  index: () => <Screen title="Trips"><Address /></Screen>,
  'trips/_layout': () => <Stack screenOptions={{ headerShown: false }} />,
  'trips/[id]': OpenTrip,
  signin: () => <><SignInRoute /><Address /></>,
  account: () => <Address />,
};

/** signed out with a saved trip, at an address */
async function drawSaved(start: string) {
  const server = fakeServer();
  server.on(check, as(one));
  server.on(trip, { status: 200, body: '"Rome"' });
  await leave(one);
  const drawn = await drawClient({ start: '/', routes });
  await pass(0);
  // as the person goes there, with `/` behind it
  if (start !== '/') await act(async () => router.push(start as '/'));
  /** of several screens, the one on top is the last */
  const top = (id: string): string => drawn.text(id, drawn.count(id) - 1);
  const press = (id: string): Promise<void> => drawn.press(id, drawn.count(id) - 1);

  return { ...drawn, server, top, press, pressAt: drawn.press };
}

/** the sign-in screen that "Sign in" on a trip opens */
async function drawFromTrip() {
  const drawn = await drawSaved(from);
  await typeInto('TextField.fill', 'with Ana');
  await drawn.press('Button.fill');
  await pass(0);
  expect(drawn.top('Screen.title')).toBe('Sign in');

  return drawn;
}

/** the sign-in screen in place, with nothing saved */
async function drawInPlace() {
  const server = fakeServer();
  const drawn = await drawClient();
  await pass(0);

  return { ...drawn, server, top: drawn.text, press: drawn.press };
}

const places = [['in place', drawInPlace], ['from saved data', drawFromTrip]] as const;

const enter = async (drawn: { press(id: string): Promise<void> }): Promise<void> => {
  await drawn.press('Button.fill');
  await pass(0);
};
const finish = async (): Promise<void> => {
  await sheet.returnTo(`${RETURN_ADDRESS}?code=c`);
  await pass(0);
};

describe('K17 a banner leaves', () => {
  const lefts = [...reasons.map(([reason]) => reason), 'ended', 'hereOnly'] as const;

  test.each(lefts)('%s, and the sheet is closed', async (left) => {
    const drawn = await drawLeft(left);
    expect(drawn.count('Banner.root')).toBe(1);

    await drawn.press('Button.fill');
    expect(drawn.count('Banner.root')).toBe(0);
    await pass(0);
    await sheet.close();
    await pass(0);
    expect([drawn.count('Banner.root'), drawn.text('Button.label')]).toEqual([0, 'Continue with Google']);
  });

  test.each(lefts)('%s, and the attempt fails', async (left) => {
    const drawn = await drawLeft(left);
    await enter(drawn);
    speak.mockClear();
    await failInSheet('denied');

    const banner = `Couldn't sign in. ${sentences.denied}`;
    expect([drawn.count('Banner.root'), drawn.text('Banner.text'), spoken()]).toEqual([1, banner, [banner]]);
  });
});

describe.each(places)('K17 %s', (_, draw) => {
  test.each(reasons)('each reason: %s', async (reason, sentence) => {
    const drawn = await draw();
    await enter(drawn);
    await failInSheet(reason);

    expect([drawn.count('Banner.text'), drawn.top('Banner.text')]).toEqual([1, `Couldn't sign in. ${sentence}`]);
    expect(drawn.top('Button.label')).toBe('Continue with Google');
  });

  test('busy', async () => {
    const drawn = await draw();
    drawn.server.on('GET /health', 'never');
    await enter(drawn);
    await enter(drawn);

    expect(drawn.top('Button.label')).toBe('Signing in…');
    expect(drawn.server.calls('GET /health')).toHaveLength(1);
  });

  test.each(['GET /health', redeem])('waking: %s held', async (route) => {
    const drawn = await draw();
    const answer = drawn.server.hold(route);
    await enter(drawn);
    if (route === redeem) await finish();
    speak.mockClear();
    await pass(4_999);
    expect([drawn.count('Banner.root'), spoken()]).toEqual([0, []]);

    await pass(1);
    expect([drawn.count('Banner.root'), drawn.top('Banner.text'), spoken()]).toEqual([1, wakingLine, [wakingLine]]);

    await answer({ status: 503 });
    await pass(0);
    if (route === redeem) {
      // the code is sent once more, and the attempt goes on until that answer
      expect(drawn.top('Button.label')).toBe('Signing in…');
      await pass(1_000);
      await pass(0);
      expect(drawn.server.calls(redeem)).toHaveLength(2);
    }
    expect([drawn.count('Banner.root'), drawn.top('Banner.text')]).toEqual([1, unavailable]);
    expect(drawn.top('Button.label')).toBe('Continue with Google');
  });

  test('waking: not in the sheet', async () => {
    const drawn = await draw();
    await enter(drawn);
    speak.mockClear();
    await pass(10_000);

    expect(sheet.opened()).toHaveLength(1);
    expect([drawn.count('Banner.root'), spoken(), drawn.top('Button.label')]).toEqual([0, [], 'Signing in…']);
  });

  test('no network', async () => {
    const drawn = await draw();
    await setNetwork(false);

    expect([drawn.top('Button.label'), drawn.top('Button.reason')]).toEqual(['Continue with Google', 'Signing in needs a connection.']);
    await enter(drawn);
    expect(drawn.server.calls()).toEqual([]);
  });
});

test.each([['signed out with a saved trip', one], ['signed in', { token: 'first', ...one }]])(
  'K17 /signin, opened by itself: %s',
  async (name, person) => {
    fakeServer().on(check, as(one));
    await leave(person);
    const drawn = await drawClient({ start: '/signin', routes });
    await pass(0);
    const index = drawn.count('Screen.title') - 1;
    if (name === 'signed in') {
      expect([index, drawn.text('Screen.title')]).toEqual([0, 'Trips']);

      return;
    }

    expect(drawn.text('Screen.title', index)).toBe('Sign in');
    await drawn.press('LinkButton.fill');
    expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Trips']);
  },
);

describe('K17 from saved data', () => {
  test('it opens, and sends nothing', async () => {
    const drawn = await drawFromTrip();

    expect(address).toBe('/signin');
    expect(drawn.server.calls()).toEqual([]);
    expect([0, 1].map((index) => drawn.text('Header.link', index))).toEqual(['Trips', 'Account']);
    expect([drawn.count('Header.link'), drawn.count('Banner.root')]).toEqual([2, 0]);
  });

  test('it opens with no network', async () => {
    const drawn = await drawSaved(from);
    await setNetwork(false);
    await drawn.press('Button.fill');

    expect([address, drawn.top('Button.reason')]).toEqual(['/signin', 'Signing in needs a connection.']);
  });

  test('a session that ended', async () => {
    const drawn = await drawSignedIn({ routes });
    drawn.server.on(check, refused);
    await act(async () => drawn.client.auth.refresh());
    await act(async () => router.push('/signin'));

    expect(drawn.text('Banner.text')).toBe(ended);
  });

  test.each(['before an attempt', 'after a failed one', 'after a closed one'])('"Back" %s', async (when) => {
    const drawn = await drawFromTrip();
    if (when !== 'before an attempt') await enter(drawn);
    if (when === 'after a failed one') await failInSheet('denied');
    if (when === 'after a closed one') await sheet.close();

    expect([drawn.count('LinkButton.label'), drawn.text('LinkButton.label')]).toEqual([1, 'Back']);
    await drawn.press('LinkButton.fill');
    expect(address).toBe(from);
    expect([drawn.top('Screen.title'), drawn.page().includes('with Ana')]).toEqual(['Trip', true]);
    expect(drawn.page()).not.toContain('Continue with Google');
  });

  test('a place is kept until /signin is left', async () => {
    const drawn = await drawFromTrip();
    await drawn.pressAt('Header.link', 1);
    expect(address).toBe('/account');
    await act(async () => router.back());
    expect(address).toBe('/signin');

    await drawn.press('LinkButton.fill');
    expect(address).toBe('/');
  });
});

test.each(['/trips/a%20b?q=x%20y%26z', '/trips/50%25', '/trips/caf%C3%A9'])('K17 "Back" to an escaped address: %s', async (start) => {
  const drawn = await drawSaved(start);
  await typeInto('TextField.fill', 'with Ana');
  const before = address;
  await drawn.press('Button.fill');
  expect(drawn.top('Screen.title')).toBe('Sign in');
  await drawn.press('LinkButton.fill');

  expect([address, drawn.top('Screen.title')]).toEqual([before, 'Trip']);
  expect(drawn.page()).toContain('with Ana');
});

test('K17 the same person', async () => {
  const drawn = await drawFromTrip();
  drawn.server.on(redeem, grant(one, 'second'));
  await enter(drawn);
  await finish();

  expect(address).toBe(from);
  expect(drawn.page()).toMatch(/To Rome.*with Ana/);
  expect(drawn.page()).not.toMatch(/Continue with Google|Signing in/);
  await act(async () => router.back());
  expect(address).toBe('/');
});

test('K17 another person', async () => {
  const drawn = await drawFromTrip();
  drawn.server.on(check, as(two));
  drawn.server.on(redeem, grant(two, 'second'));
  await enter(drawn);
  await finish();

  expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Trips']);
  expect(router.canGoBack()).toBe(false);
  expect(drawn.page()).not.toMatch(/Paris|with Ana/);
});

const ways = [
  ['"Back"', (drawn: { press(id: string): Promise<void> }) => drawn.press('LinkButton.fill')],
  // this one leaves `/signin` mounted, behind the screen it opens
  ['a header link', (drawn: { press(id: string): Promise<void> }) => drawn.press('Header.link')],
] as const;

test.each(ways)('K17 %s during /health', async (_, go) => {
  const drawn = await drawFromTrip();
  const answer = drawn.server.hold('GET /health');
  await enter(drawn);
  await go(drawn);
  await pass(0);
  expect(address).not.toBe('/signin');
  expect(drawn.server.calls('GET /health')[0].signal.aborted).toBe(true);

  await answer({ status: 200 });
  await pass(0);
  expect(sheet.opened()).toEqual([]);
  await act(async () => router.push('/signin'));
  await pass(0);
  expect([drawn.top('Screen.title'), drawn.count('Banner.root')]).toEqual(['Sign in', 0]);
});

test('K17 a failed /health', async () => {
  const drawn = await drawFromTrip();
  drawn.server.on('GET /health', { status: 503 });
  await enter(drawn);

  expect(address).toBe('/signin');
  expect([drawn.count('Banner.root'), drawn.text('Banner.text')]).toEqual([1, unavailable]);
  expect(sheet.opened()).toEqual([]);
});

describe.each(ways)('K17 leaving after the sheet, by %s', (_, go) => {
  const leaveHeld = async () => {
    const drawn = await drawFromTrip();
    const answer = drawn.server.hold(redeem);
    await enter(drawn);
    await finish();
    await go(drawn);
    await pass(0);
    const where = address;
    expect(where).not.toBe('/signin');

    return { drawn, answer, where };
  };

  test('signed in where they are', async () => {
    const { drawn, answer, where } = await leaveHeld();
    await answer(grant(one, 'second'));
    await pass(0);

    expect(drawn.client.auth.getState()).toMatchObject({ status: 'signedIn', subject: one.subject });
    expect(address).toBe(where);
  });

  test('/signin opened again meanwhile', async () => {
    const { drawn, answer } = await leaveHeld();
    await act(async () => router.push('/signin'));
    expect(drawn.top('Button.label')).toBe('Signing in…');
    await pass(5_000);
    expect(drawn.top('Banner.text')).toBe(wakingLine);

    await answer({ status: 400 });
    await pass(0);
    expect([drawn.top('Button.label'), drawn.top('Banner.text')])
      .toEqual(['Continue with Google', `Couldn't sign in. ${sentences.expired}`]);
  });

  test('a failure waits on /signin', async () => {
    const { drawn, answer, where } = await leaveHeld();
    await answer({ status: 400 });
    await pass(0);
    expect(address).toBe(where);

    await act(async () => router.push('/signin'));
    expect(drawn.top('Banner.text')).toBe(`Couldn't sign in. ${sentences.expired}`);
  });
});
