import { AppRoot, Header, ScreenError, UIProvider } from '@simplegoapp/kit';
import { Redirect, Stack, usePathname, useSegments } from 'expo-router';
import type { JSX } from 'react';

import { expo } from '../../app.json';
import { client } from '../client';

export { RootError as ErrorBoundary } from '@simplegoapp/kit';

export const unstable_settings = { screenErrorBoundary: ScreenError };

const shown = [{ href: '/gallery', label: 'Gallery' }, { href: '/long-list', label: 'Long list' }];
const links = [{ href: '/', label: 'Orders' }, { href: '/account', label: 'Account' }, ...shown];

export default function Layout(): JSX.Element {
  return client ? <AppRoot client={client} links={links} /> : <NoServer />;
}

/** The fixture's alone: the two screens that need no client, for a build with no server. No other screen is mounted. */
function NoServer(): JSX.Element {
  const path = usePathname();
  const [segment] = useSegments();
  const isOpen = segment === '+not-found' || shown.some(({ href }) => href === path);

  return (
    <UIProvider appName={expo.name}>
      <Header links={shown} />
      <Stack
        screenOptions={{ headerShown: false }}
        layout={({ children }) => <>{isOpen ? children : <Redirect href="/gallery" />}</>}
      />
    </UIProvider>
  );
}
