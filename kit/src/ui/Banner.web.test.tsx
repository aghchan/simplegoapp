import { screen } from '@testing-library/react';

import { draw } from '../../test/draw';
import { Banner, UIProvider } from '.';

const heard = () => ['status', 'alert'].map((region) => screen.getByTestId(`Announcer.${region}`).textContent);

test('C11 banner announced', async () => {
  const page = (message?: string) => <UIProvider appName="App"><Banner word="Offline." message={message} /></UIProvider>;
  const drawn = await draw(page());
  expect(heard()).toEqual(['Offline.', '']);

  await drawn.update(page('Showing saved trips.'));
  expect(heard()).toEqual(['Offline. Showing saved trips.', '']);

  await drawn.update(<UIProvider appName="App">{null}</UIProvider>);
  expect(heard()).toEqual(['', '']);
});

test('C11 banner announced: one that leaves keeps the text of a later one', async () => {
  const offline = <Banner key="offline" word="Offline." />;
  const signedOut = <Banner key="signed out" word="Signed out." />;
  const page = (...banners: (typeof offline)[]) => <UIProvider appName="App">{banners}</UIProvider>;
  const drawn = await draw(page(offline));

  await drawn.update(page(offline, signedOut));
  await drawn.update(page(signedOut));

  expect(heard()).toEqual(['Signed out.', '']);
});
