import { Redirect, router, useIsFocused } from 'expo-router';
import { useEffect, type JSX } from 'react';
import { Platform } from 'react-native';

import { useAuth } from '../client';
import { useClient } from '../client/context';
import { SignIn } from './SignIn';

/**
 * The route file of `/signin`, where the server sends a failed sign-in of the web, and where a phone with saved data
 * signs in. Everywhere else `AppRoot` draws the screen in place.
 */
export function SignInRoute(): JSX.Element {
  const { internals, kept } = useClient('SignInRoute');
  const isSignedIn = useAuth().status === 'signedIn';
  // a link in the header opens its screen over this one, which stays mounted and is left all the same
  const isFocused = useIsFocused();

  useEffect(() => {
    if (!isFocused) return undefined;

    return () => {
      internals.leaveSignIn();
      kept.current = undefined;
    };
  }, [isFocused, internals, kept]);
  useEffect(() => {
    // to the screen that is still open behind this one
    if (Platform.OS !== 'web' && isFocused && isSignedIn) router.dismissTo(kept.current ?? '/');
  }, [isFocused, isSignedIn, kept]);

  if (!isSignedIn) return <SignIn back={{ href: kept.current ?? '/' }} />;

  return Platform.OS === 'web' ? <Redirect href="/" /> : <></>;
}
