import { router, useUnstableGlobalHref } from 'expo-router';

import { useClient } from '../client/context';

/**
 * What every "Sign in" does on a phone with saved data: it opens `/signin`, starts nothing, and keeps the address it was
 * pressed on, which is where "Back" and the sign-in go.
 */
export function useOpenSignIn(): () => void {
  const { kept } = useClient('useOpenSignIn');
  const address = useUnstableGlobalHref();

  return () => {
    // the router gives the path unescaped, which no link takes
    kept.current = address.replace(/^[^?#]*/, (path) => encodeURI(path));
    router.push('/signin');
  };
}
