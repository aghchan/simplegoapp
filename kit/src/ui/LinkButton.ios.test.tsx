import { act, fireEvent, screen } from '@testing-library/react-native';
import { renderRouter } from 'expo-router/testing-library';
import type { ReactElement } from 'react';
import { Linking } from 'react-native';

import { draw } from '../../test/draw';
import { mockMotion } from '../../test/motion';
import { LinkButton, Text, UIProvider } from '.';
import { TextLink } from './LinkButton';

const provided = (element: ReactElement) => <UIProvider appName="App">{element}</UIProvider>;
const external = provided(<LinkButton label="Airbnb" href="https://x.example" external />);
const link = () => screen.getByRole('link');
let openURL: jest.SpyInstance;

beforeEach(() => {
  openURL = jest.spyOn(Linking, 'openURL').mockReset().mockResolvedValue(undefined);
});

test('C6 internal: a press goes there', async () => {
  await renderRouter({
    index: () => provided(<LinkButton label="Trips" href="/trips" />),
    trips: () => <Text>All trips</Text>,
  }, { initialUrl: '/' });
  // renderRouter leaves the rest of the file with fake ones
  jest.useRealTimers();

  await fireEvent.press(screen.getByRole('link', { name: 'Trips' }));

  expect(screen.getByText('All trips')).toBeTruthy();
  expect(openURL).not.toHaveBeenCalled();
});

test('C6 external', async () => {
  const drawn = await draw(external);

  await fireEvent.press(screen.getByRole('link', { name: 'Airbnb, opens in the browser' }));

  expect(openURL.mock.calls).toEqual([['https://x.example']]);
  expect(drawn.inside('LinkButton.fill')).toEqual(['LinkButton.label', 'LinkButton.icon']);
});

test('C6 external: a link that will not open leaves no rejection', async () => {
  const unhandled = jest.fn();
  process.on('unhandledRejection', unhandled);
  openURL.mockRejectedValue(new Error('no app'));
  await draw(external);

  await fireEvent.press(link());
  // Node reports a rejection nobody took once the microtasks have run
  await new Promise((resolve) => setTimeout(resolve, 0));
  process.off('unhandledRejection', unhandled);

  expect(openURL).toHaveBeenCalledTimes(1);
  expect(unhandled).not.toHaveBeenCalled();
});

test('C6 a link that will not open', async () => {
  mockMotion(true);
  openURL.mockRejectedValueOnce(new Error('no app'));
  const drawn = await draw(external);

  await fireEvent.press(link());
  expect(drawn.count('Toast.panel')).toBe(1);
  expect(drawn.text('Toast.message')).toBe("Couldn't open the link.");
  expect([drawn.count('Toast.icon'), drawn.count('Toast.action')]).toEqual([1, 0]);

  let open: () => void = () => {};
  openURL.mockImplementationOnce(() => new Promise<void>((resolve) => {
    open = resolve;
  }));
  await fireEvent.press(link());
  // it goes before the link is asked for again, and not when that has opened
  expect(drawn.count('Toast.panel')).toBe(0);
  expect(openURL).toHaveBeenCalledTimes(2);

  await act(async () => open());
  expect(drawn.count('Toast.panel')).toBe(0);
});

test('C6 unmounted before the rejection', async () => {
  const unhandled = jest.fn();
  process.on('unhandledRejection', unhandled);
  let refuse: (reason: Error) => void = () => {};
  openURL.mockImplementationOnce(() => new Promise<void>((_, reject) => {
    refuse = reject;
  }));
  const drawn = await draw(external);
  await fireEvent.press(link());
  await drawn.update(provided(<Text>Breakfast</Text>));

  await act(async () => {
    refuse(new Error('no app'));
    // Node reports a rejection nobody took once the microtasks have run
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
  process.off('unhandledRejection', unhandled);

  expect(drawn.count('Toast.panel')).toBe(1);
  expect(drawn.text('Toast.message')).toBe("Couldn't open the link.");
  expect(unhandled).not.toHaveBeenCalled();
});

// jest runs Node's URL, and React Native's own takes `https://` without a word
test.each([['https://', 0], ['https://x.example', 1]])("C6 not an address: %s, by React Native's URL", async (href, links) => {
  const { URL } = globalThis;
  globalThis.URL = jest.requireActual<{ URL: typeof URL }>('react-native/Libraries/Blob/URL').URL;
  try {
    const drawn = await draw(provided(<LinkButton label="Site" href={href} external />));

    expect(drawn.count('LinkButton.fill')).toBe(links);
  } finally {
    globalThis.URL = URL;
  }
});

test('the current link is selected, and another is not', async () => {
  const drawn = await draw(<TextLink label="Trips" href="/trips" part="Header" current="true" />);
  expect(screen.getByRole('link', { selected: true })).toBe(link());

  await drawn.update(<TextLink label="Trips" href="/trips" part="Header" />);
  expect(link().props.accessibilityState?.selected).toBeUndefined();
});
