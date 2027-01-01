import { QueryClientProvider } from '@tanstack/react-query';
import { DefaultTheme, router, Stack, ThemeProvider, useUnstableGlobalHref } from 'expo-router';
import { useEffect, useMemo, useRef, useState, type JSX, type RefObject } from 'react';
import { Platform } from 'react-native';

import { useAuth, useConnection, type AppClient } from '../client';
import { ClientContext, useClient } from '../client/context';
import { useStore } from '../client/hooks';
import { internalsOf } from '../client/internals';
import { ErrorState, Header, LoadingState, Screen, tokens, UIProvider, useTokens } from '../ui';
import { useUI } from '../ui/context';
import { appName } from './appName';
import { SignIn } from './SignIn';
import { wakingLine } from './waking';

type Links = { href: string; label: string }[];

/**
 * The whole content of an app's root layout: what every kit component and hook needs around it, the `Header`, and the
 * screens, none of which is mounted before the person may see it. `links` are the header's, with `/` and `/account`.
 */
export function AppRoot({ client, links }: { client: AppClient<any>; links: Links }): JSX.Element {
  // Expo Go has no Back button of its own, so a phone with no link home could end on a screen with no way out
  if (['/', '/account'].some((needed) => !links.some(({ href }) => href === needed))) {
    throw new Error('AppRoot needs links to / and /account');
  }

  const kept = useRef<string>(undefined);
  const held = useMemo(() => ({ client, internals: internalsOf(client), kept }), [client]);

  return (
    <UIProvider appName={appName()}>
      <QueryClientProvider client={client.queries}>
        <ClientContext value={held}><Gate links={links} /></ClientContext>
      </QueryClientProvider>
    </UIProvider>
  );
}

/** The header, and under it the screens, or what stands in front of them while the person may not see them. */
function Gate({ links }: { links: Links }): JSX.Element {
  const { internals } = useClient('AppRoot');
  const phase = useStore(internals.phase);
  const { status } = useAuth();
  const { dismiss, clear } = useUI('AppRoot');
  const theme = useRouterTheme();
  const isOpen = phase === 'open' && (status === 'signedIn' || internals.showsSaved());
  const left = useAddressLeft(isOpen);
  const [goesHome, setGoesHome] = useState(false);

  useEffect(
    () => internals.attach({ dismissToast: dismiss, clearToast: clear, goHome: () => setGoesHome(true) }),
    [internals, dismiss, clear],
  );
  useEffect(() => {
    if (!goesHome) return;
    left.current = undefined;
    router.replace('/');
    setGoesHome(false);
  }, [goesHome, left]);

  const cover = phase === 'open' && status === 'signedOut' ? <SignIn /> : <Opening failed={status === 'unreachable'} />;
  // Covered and not taken away: without its Stack the router forgets the address, and every screen behind the current
  // one. Going home is where it should, so there the Stack is away for a moment.
  const screens = !goesHome && (
    <Stack screenOptions={{ headerShown: false }} layout={({ children }) => <>{isOpen ? children : cover}</>} />
  );

  return (
    <>
      <Header links={isOpen ? links : []} />
      <ThemeProvider value={theme}>{screens}</ThemeProvider>
    </>
  );
}

/** the colour the router draws behind a screen, which shows while one slides over another */
function useRouterTheme(): typeof DefaultTheme {
  const t = useTokens();

  return useMemo(() => ({
    ...DefaultTheme, dark: t === tokens.dark, colors: { ...DefaultTheme.colors, background: t.color.bg },
  }), [t]);
}

/**
 * Puts the address back when the gate closes. A navigator inside the app's own forgets its place as it unmounts, and the
 * router then changes the address. What is returned is the address to put back, if there is one.
 */
function useAddressLeft(isOpen: boolean): RefObject<string | undefined> {
  const address = useUnstableGlobalHref();
  const left = useRef<string>(undefined);

  useEffect(() => {
    if (isOpen) {
      left.current = address;

      return undefined;
    }
    if (left.current !== undefined && left.current !== address) {
      router.replace(left.current);
      left.current = undefined;
    }
    // the router's change comes with the closing; a later one is the browser's Back, and stays
    const timer = setTimeout(() => {
      left.current = undefined;
    });

    return () => clearTimeout(timer);
  }, [isOpen, address]);

  return left;
}

/** While it is not known who is signed in, or their saved data is not there yet. It stays mounted, so its title is read once. */
function Opening({ failed }: { failed: boolean }): JSX.Element {
  const { client } = useClient('AppRoot');
  const { waking } = useConnection();
  const checking = waking ? wakingLine : 'Checking sign-in…';
  const label = Platform.OS === 'web' ? checking : 'Loading saved data…';

  return (
    <Screen title="Opening">
      {failed
        ? (
          <ErrorState
            message="Couldn't reach the server."
            action={{ label: 'Try again', onPress: () => void client.auth.refresh() }}
          />
        )
        // a new one for each label, since it is announced when it appears
        : <LoadingState key={label} label={label} />}
    </Screen>
  );
}
