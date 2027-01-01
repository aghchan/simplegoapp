import { screen } from '@testing-library/react';
import { router, Stack, useLocalSearchParams } from 'expo-router';
import { act } from 'react';

import { focusWindow, leavePage, listen, restorePage } from '../../test/browser';
import { drawClient, drawSignedIn, Trip, trip } from '../../test/client';
import { holdClock, pass } from '../../test/clock';
import { mockMotion } from '../../test/motion';
import { as, check, one, refused, two } from '../../test/person';
import { fakeServer } from '../../test/server';
import { dismiss, show, ToastCaller } from '../../test/toast';
import { typeInto } from '../../test/typing';
import { page } from '../client/page';
import { wakingLine } from './waking';

beforeEach(holdClock);
afterEach(() => jest.restoreAllMocks());

const region = (name: 'status' | 'alert') => screen.getByTestId(`Announcer.${name}`);
const headings = () => screen.getAllByRole('heading', { level: 1 }).map(({ textContent }) => textContent);
const address = () => window.location.pathname + window.location.search;

/** a route that must not be drawn, at `/account` */
function closed() {
  const Route = jest.fn(() => null);

  return { Route, options: { start: '/account', routes: { account: Route } } };
}

describe('K15 the table', () => {
  test('loading', async () => {
    const server = fakeServer();
    const held = server.hold(check);
    const { Route, options } = closed();
    const drawn = await drawClient(options);

    expect(drawn.text('LoadingState.label')).toBe('Checking sign-in…');
    expect(headings()).toEqual(['Opening']);
    expect(document.title).toBe('Opening — Fixture');
    expect([drawn.count('Header.root'), drawn.count('Header.link')]).toEqual([1, 0]);
    expect(address()).toBe('/account');
    // K15 nothing below a closed gate
    expect(Route).not.toHaveBeenCalled();
    expect(server.calls()).toHaveLength(1);

    await held(as(one));
    await pass(0);
    expect(Route).toHaveBeenCalled();
  });

  test('unreachable', async () => {
    const server = fakeServer();
    server.on(check, { status: 503 });
    const { Route, options } = closed();
    const drawn = await drawClient(options);
    await pass(0);

    expect([drawn.text('ErrorState.message'), drawn.text('Button.label')]).toEqual(["Couldn't reach the server.", 'Try again']);
    expect(headings()).toEqual(['Opening']);
    expect(document.title).toBe('Opening — Fixture');
    expect(drawn.count('Header.link')).toBe(0);
    expect(Route).not.toHaveBeenCalled();
    expect(server.calls()).toHaveLength(1);
  });

  test('signed out', async () => {
    const server = fakeServer();
    server.on(check, refused);
    const { Route, options } = closed();
    const drawn = await drawClient(options);
    await pass(0);

    expect(headings()).toEqual(['Sign in']);
    expect(drawn.text('Button.label')).toBe('Continue with Google');
    expect(address()).toBe('/account');
    expect(drawn.count('Header.link')).toBe(0);
    expect(Route).not.toHaveBeenCalled();
    expect(server.calls()).toHaveLength(1);

    await drawn.press('Button.fill');
    expect(page.assign).toHaveBeenCalledWith(expect.stringContaining('/auth/web/start?return=%2Faccount'));
  });

  test('signed in', async () => {
    const drawn = await drawSignedIn({ start: '/account' });

    expect(headings()).toEqual(['Account']);
    expect([0, 1].map((index) => drawn.text('Header.link', index))).toEqual(['Trips', 'Account']);
    expect(drawn.count('Header.link')).toBe(2);
  });
});

test('K15 waking', async () => {
  const focus = jest.spyOn(HTMLElement.prototype, 'focus').mockClear();
  fakeServer().on(check, 'never');
  const drawn = await drawClient();
  const title = screen.getByTestId('Screen.title');
  const label = screen.getByTestId('LoadingState.label');
  const heard = listen('status');
  await pass(4_999);
  expect(drawn.text('LoadingState.label')).toBe('Checking sign-in…');
  expect(heard).toEqual([]);

  await pass(1);

  expect(wakingLine).toBe('Still waiting. The server may be waking up, which can take a minute.');
  expect([drawn.count('LoadingState.label'), drawn.text('LoadingState.label')]).toEqual([1, wakingLine]);
  expect(screen.getByTestId('LoadingState.label')).not.toBe(label);
  expect(heard).toEqual([wakingLine]);
  expect(screen.getByTestId('Screen.title')).toBe(title);
  expect(focus.mock.contexts.filter((element) => element === title)).toHaveLength(1);
});

test('K15 Try again', async () => {
  const server = fakeServer();
  server.on(check, { status: 503 });
  const drawn = await drawClient();
  await pass(0);
  const heard = listen('alert');
  expect(region('alert').textContent).toBe("Couldn't reach the server.");

  const held = server.hold(check);
  await drawn.press('Button.fill');
  expect([drawn.count('ErrorState.message'), drawn.text('LoadingState.label')]).toEqual([0, 'Checking sign-in…']);
  expect(region('alert').textContent).toBe('');
  await pass(5_000);
  expect(drawn.text('LoadingState.label')).toBe(wakingLine);

  await held({ status: 503 });
  await pass(0);
  expect(drawn.text('ErrorState.message')).toBe("Couldn't reach the server.");
  expect(heard).toEqual(["Couldn't reach the server."]);
  expect(region('alert').textContent).toBe("Couldn't reach the server.");
});

const nested = {
  'trips/_layout': () => <Stack screenOptions={{ headerShown: false }} />,
  'trips/index': () => null,
  'trips/[id]': () => {
    useLocalSearchParams();

    return <Trip />;
  },
};

describe('K4 pagehide', () => {
  test.each(['/trip?keep=1', '/trips/ab?keep=1'])('%s', async (start) => {
    const drawn = await drawSignedIn({ start, routes: { trip: Trip, ...nested } });
    await pass(0);
    await typeInto('TextField.fill', 'with Ana');
    expect(drawn.page()).toMatch(/To Paris.*with Ana/);

    leavePage();
    // before anything else has run
    expect(drawn.page()).not.toMatch(/Paris|with Ana/);
    expect(headings()).toEqual(['Opening']);

    drawn.server.on(check, { status: 503 });
    await restorePage();
    await pass(0);
    expect(drawn.page()).not.toMatch(/Paris|with Ana/);
    expect(drawn.text('ErrorState.message')).toBe("Couldn't reach the server.");

    drawn.server.on(check, as(one));
    await drawn.press('Button.fill');
    await pass(0);
    expect(drawn.text('Text', 0)).toBe('To Paris');
    expect(screen.getByTestId<HTMLInputElement>('TextField.fill').value).toBe('');
    expect(address()).toBe(start);
  });

  test.each(['showing', 'on its way out', 'shown once the page was left'])('a toast %s', async (when) => {
    // without this a toast has no way out to wait for
    mockMotion(false);
    const drawn = await drawSignedIn({ routes: { index: () => <ToastCaller /> } });
    const fail = () => show({ message: "Couldn't save Paris.", kind: 'failed' });
    await fail();
    if (when === 'on its way out') await dismiss();
    expect(drawn.page()).toContain('Paris');

    leavePage();
    // before anything else has run
    expect(drawn.page()).not.toContain('Paris');
    expect(drawn.count('Toast.panel')).toBe(0);

    if (when === 'shown once the page was left') await fail();
    drawn.server.on(check, { status: 503 });
    await restorePage();
    expect(drawn.page()).not.toContain('Paris');
    await pass(0);
    expect(drawn.text('ErrorState.message')).toBe("Couldn't reach the server.");
    expect(drawn.page()).not.toContain('Paris');
  });
});

describe('the same address after an ending', () => {
  test.each(['/trip?keep=1', '/trips/ab?keep=1'])('%s', async (start) => {
    const drawn = await drawSignedIn({ start, routes: { trip: Trip, ...nested } });
    await pass(0);
    expect(drawn.text('Text')).toBe('To Paris');

    drawn.server.on(check, refused);
    await focusWindow();
    await pass(0);
    expect(headings()).toEqual(['Sign in']);
    expect(address()).toBe(start);

    drawn.server.on(check, as(one));
    await focusWindow();
    await pass(0);
    expect(headings()).toEqual(['Trip']);
    expect(address()).toBe(start);
    expect(page.replace).not.toHaveBeenCalled();
  });

  // the address was the first person's, so the next person gets a fresh page at `/` and never this screen
  test('another person after it', async () => {
    const drawn = await drawSignedIn({ start: '/trip?keep=1', routes: { trip: Trip, ...nested } });
    await pass(0);
    drawn.server.on(check, refused);
    await focusWindow();
    await pass(0);
    expect(headings()).toEqual(['Sign in']);

    drawn.server.on(check, as(two));
    await focusWindow();
    await pass(0);
    expect(headings()).toEqual(['Opening']);
    expect(drawn.page()).not.toContain('Paris');
    expect(page.replace).toHaveBeenCalledTimes(1);
    expect(page.replace).toHaveBeenCalledWith('/');
  });

  test('the browser\'s Back still moves', async () => {
    const drawn = await drawSignedIn({ routes: { trip: Trip } });
    await act(async () => router.push('/trip?keep=1'));
    drawn.server.on(check, refused);
    await focusWindow();
    await pass(0);
    expect(headings()).toEqual(['Sign in']);
    expect(address()).toBe('/trip?keep=1');
    await pass(100);

    // jsdom moves through its history on timers, which the test's clock would hold
    jest.useRealTimers();
    await act(() => new Promise((resolve) => {
      window.addEventListener('popstate', resolve, { once: true });
      window.history.back();
    }));

    expect(address()).toBe('/');
    expect(headings()).toEqual(['Sign in']);
  });
});

test('K7 another person', async () => {
  const drawn = await drawSignedIn({ start: '/trip?keep=1', routes: { trip: Trip } });
  await pass(0);
  await typeInto('TextField.fill', 'with Ana');
  expect(drawn.page()).toMatch(/To Paris.*with Ana/);
  const sent = drawn.server.calls().length;

  // as another tab says it, with no answer from the server
  drawn.server.on(check, { status: 503 });
  await act(async () => new BroadcastChannel('sga.session').postMessage({ subject: two.subject }));

  expect(drawn.page()).not.toMatch(/Paris|with Ana|one@/);
  expect(page.replace).toHaveBeenCalledWith('/');
  expect(drawn.text('LoadingState.label')).toBe('Checking sign-in…');
  expect(drawn.count('Header.link')).toBe(0);
  expect(drawn.server.calls()).toHaveLength(sent);
});

test('K7 a sign-out goes home', async () => {
  const drawn = await drawSignedIn({ start: '/trip?keep=1', routes: { trip: Trip } });
  await act(async () => router.push('/account'));
  drawn.server.on('POST /auth/signout', { status: 204 });
  const loads = drawn.server.calls(trip).length;

  await act(async () => drawn.client.auth.signOut());
  await pass(0);
  expect(headings()).toEqual(['Sign in']);
  expect(address()).toBe('/');

  await focusWindow();
  await pass(0);
  expect(headings()).toEqual(['Trips']);
  expect([drawn.count('Screen.title'), router.canGoBack()]).toEqual([1, false]);
  expect(drawn.server.calls(trip)).toHaveLength(loads);
});
