import { screen } from '@testing-library/react';

import { draw } from '../../test/draw';
import { EmptyState, ErrorState, LoadingState, UIProvider } from '.';

const heard = () => ['status', 'alert'].map((region) => screen.getByTestId(`Announcer.${region}`).textContent);

test.each([
  ['ErrorState', <ErrorState message="Couldn't load your trips." action={{ label: 'Try again', onPress: () => {} }} />,
    ['', "Couldn't load your trips."]],
  ['LoadingState', <LoadingState label="Loading trips…" />, ['Loading trips…', '']],
  ['EmptyState', <EmptyState message="No trips yet." />, ['', '']],
])('C15 announced: %s', async (_, element, texts) => {
  const drawn = await draw(<UIProvider appName="App">{element}</UIProvider>);
  expect(heard()).toEqual(texts);

  await drawn.update(<UIProvider appName="App">{null}</UIProvider>);
  expect(heard()).toEqual(['', '']);
});

test("C15 look: the icon's size", async () => {
  await draw(
    <UIProvider appName="App"><ErrorState message="No." action={{ label: 'Try again', onPress: () => {} }} /></UIProvider>,
  );

  expect(['width', 'height'].map((name) => screen.getByTestId('ErrorState.icon').getAttribute(name))).toEqual(['20', '20']);
});
