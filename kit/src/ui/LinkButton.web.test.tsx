import { act, screen } from '@testing-library/react';
import { router } from 'expo-router';
import type { ReactElement } from 'react';

import { draw } from '../../test/draw';
import { pressKey } from '../../test/enter.web';
import { renderApp } from '../../test/router.web';
import { LinkButton, Text, UIProvider } from '.';
import { TextLink } from './LinkButton';

const provided = (element: ReactElement) => <UIProvider appName="App">{element}</UIProvider>;
const link = () => screen.getByRole('link') as HTMLAnchorElement;

test.each(['/trips', '/trips/12?next=//x'])('C6 internal: %s', async (href) => {
  await draw(provided(<LinkButton label="Trips" href={href} />));

  expect(link().tagName).toBe('A');
  expect(link().getAttribute('href')).toBe(href);
  expect(link().hasAttribute('target')).toBe(false);
  expect(screen.getByRole('link', { name: 'Trips' })).toBe(link());
});

test('C6 internal: Enter goes there once', async () => {
  await renderApp({
    index: () => provided(<LinkButton label="Trips" href="/trips" />),
    trips: () => <Text>All trips</Text>,
  }, '/');

  await pressKey(link(), 'Enter');

  expect(screen.getByText('All trips')).toBeTruthy();
  await act(async () => router.back());
  expect(link()).toBeTruthy();
  expect(router.canGoBack()).toBe(false);
});

test.each(['/(?)//evil.example', '/(a)/(b)/evil.example'])('C6 groups: %s', async (href) => {
  await draw(provided(<LinkButton label="Trips" href={href} />));

  expect(new URL(link().getAttribute('href')!, 'https://app.example').origin).toBe('https://app.example');
});

test('C6 external', async () => {
  const drawn = await draw(provided(<LinkButton label="Airbnb" href="https://x.example" external />));

  expect(['href', 'target', 'rel'].map((name) => link().getAttribute(name)))
    .toEqual(['https://x.example', '_blank', 'noopener noreferrer']);
  expect(screen.getByRole('link', { name: 'Airbnb, opens in the browser' })).toBe(link());
  expect(drawn.text('LinkButton.fill')).toBe('Airbnb');
  expect(drawn.inside('LinkButton.fill')).toEqual(['LinkButton.label', 'LinkButton.icon']);
});

test.each(['Enter', ' '])('C6 onPress: the key %j', async (key) => {
  const onPress = jest.fn();
  await draw(provided(<LinkButton label="Undo" onPress={onPress} />));

  await pressKey(screen.getByRole('button', { name: 'Undo' }), key);

  expect(onPress).toHaveBeenCalledTimes(1);
});

test.each(['page', 'true'] as const)('the current link says %s, and nothing says selected', async (current) => {
  await draw(<TextLink label="Trips" href="/trips" part="Header" current={current} />);

  expect(link().getAttribute('aria-current')).toBe(current);
  expect(link().hasAttribute('aria-selected')).toBe(false);
});
