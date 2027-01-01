import { useTheme } from 'expo-router';

import { holdClock } from '../../test/clock';
import { drawSignedIn, links } from '../../test/client';
import { setDevice } from '../../test/device';
import { setAppConfig } from '../../test/mocks';
import { serverUrl } from '../../test/phone';
import { drawApp } from '../../test/router';
import { createClient } from '../client';
import { tokens } from '../ui';
import { AppRoot } from '.';

beforeEach(holdClock);
afterEach(() => jest.restoreAllMocks());

test.each(['/', '/account'])('K15 the links: without %s', async (missing) => {
  jest.spyOn(console, 'error').mockImplementation(() => {});
  const client = createClient<any>({ serverUrl });
  const _layout = () => <AppRoot client={client} links={links.filter(({ href }) => href !== missing)} />;

  await expect(drawApp({ _layout, index: () => null }, '/')).rejects.toThrow(/^AppRoot needs links to \/ and \/account$/);
});

test.each(['light', 'dark'] as const)('the background: %s', async (scheme) => {
  setDevice({ scheme });
  let theme: ReturnType<typeof useTheme> | undefined;
  const index = () => {
    theme = useTheme();

    return null;
  };
  await drawSignedIn({ routes: { index } });

  expect([theme?.colors.background, theme?.dark]).toEqual([tokens[scheme].color.bg, scheme === 'dark']);
});

test.each([['Trips of one', 'Trips of one'], [undefined, 'App'], [' ', 'App']])('the name in app.json: %j', async (name, drawnAs) => {
  setAppConfig({ name });
  const drawn = await drawSignedIn();

  expect(drawn.text('Header.name')).toBe(drawnAs);
});
