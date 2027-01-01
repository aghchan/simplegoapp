import { router } from 'expo-router';
import { act } from 'react';

import { holdClock } from '../../test/clock';
import { drawSignedIn } from '../../test/client';
import { drawApp } from '../../test/router';
import { Header, Screen, Text, UIProvider } from '../ui';
import { RootError } from '.';

const secret = 'the trip of one@a.example';
let broken: boolean;
const Fragile = () => {
  if (broken) throw new Error(secret);

  return <Screen title="Trip"><Text>To Paris</Text></Screen>;
};

beforeEach(() => {
  holdClock();
  broken = true;
  jest.spyOn(console, 'error').mockImplementation(() => {});
});
afterEach(() => jest.restoreAllMocks());

describe('K18 a screen that throws', () => {
  const open = async () => {
    const drawn = await drawSignedIn({ routes: { trip: Fragile } });
    await act(async () => router.push('/trip'));
    const at = drawn.count('Screen.title') - 1;
    expect(drawn.text('Screen.title', at)).toBe('Something went wrong');

    return { drawn, at };
  };

  test('what it draws', async () => {
    const { drawn } = await open();

    expect([drawn.text('ErrorState.message'), drawn.text('Button.label')])
      .toEqual(["This screen couldn't be shown.", 'Try again']);
    expect([drawn.count('Header.root'), drawn.count('Header.link')]).toEqual([1, 2]);
    expect(drawn.page()).not.toContain(secret);
  });

  test('Try again', async () => {
    const { drawn, at } = await open();

    await drawn.press('Button.fill');
    expect(drawn.text('Screen.title', at)).toBe('Something went wrong');

    broken = false;
    await drawn.press('Button.fill');
    expect(drawn.text('Screen.title', at)).toBe('Trip');
    expect(drawn.count('ErrorState.message')).toBe(0);
  });

  test('going back', async () => {
    const { drawn } = await open();

    await act(async () => router.back());

    expect(drawn.count('ErrorState.message')).toBe(0);
    expect(drawn.text('Screen.title')).toBe('Trips');
  });
});

test('K18 a root layout that throws', async () => {
  const Layout = () => {
    if (broken) throw new Error(secret);

    return <UIProvider appName="Fixture"><Header links={[]} /></UIProvider>;
  };
  const drawn = await drawApp({ _layout: { default: Layout, ErrorBoundary: RootError }, index: () => null }, '/');

  expect([drawn.text('Screen.title'), drawn.text('ErrorState.message'), drawn.text('Button.label')])
    .toEqual(['Something went wrong', "This screen couldn't be shown.", 'Try again']);
  expect(drawn.count('Header.root')).toBe(0);
  expect(drawn.page()).not.toContain(secret);

  broken = false;
  await drawn.press('Button.fill');
  expect([drawn.count('Header.root'), drawn.count('Screen.title')]).toEqual([1, 0]);
});
