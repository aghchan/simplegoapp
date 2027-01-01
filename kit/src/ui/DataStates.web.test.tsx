import { act, screen } from '@testing-library/react';
import { useState } from 'react';

import { drawScreen } from '../../test/app';
import { draw } from '../../test/draw';
import { Button, EmptyState, ErrorState, LoadingState, Screen, UIProvider } from '.';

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

test.each([
  ['the button that takes its place', 'more', () => screen.getByRole('button', { name: 'Loading…' })],
  ['the title, with no id', undefined, () => screen.getByRole('heading', { level: 1 })],
])('ErrorState actionId: focus goes to %s', async (_, id, expected) => {
  const Page = () => {
    const [tried, setTried] = useState(false);

    return (
      <Screen title="Trips">
        {tried
          ? <Button label="Load more" onPress={() => {}} busy busyLabel="Loading…" id={id} />
          : <ErrorState message="Couldn't load more." action={{ label: 'Try again', onPress: () => setTried(true) }} actionId={id} />}
      </Screen>
    );
  };
  const drawn = await drawScreen(<Page />);
  await act(async () => screen.getByRole('button', { name: 'Try again' }).focus());

  await drawn.press('Button.fill');

  expect(document.activeElement).toBe(expected());
});
