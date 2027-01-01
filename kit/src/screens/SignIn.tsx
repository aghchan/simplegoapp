import type { JSX } from 'react';
import { Platform } from 'react-native';

import { useAuth, useConnection, type AuthState, type SignInError } from '../client';
import { useClient } from '../client/context';
import { useStore } from '../client/hooks';
import { Banner, Button, Screen } from '../ui';
import { useWaited, wakingRest, wakingWord } from './waking';

const sentences: Record<SignInError, string> = {
  expired: 'That sign-in expired. Try again.',
  denied: "Google didn't finish the sign-in. Try again.",
  unavailable: "Sign-in isn't available right now. Try again in a minute.",
  restart: "The sign-in didn't start. Try again.",
  invalid_request: 'Something went wrong. Try again.',
  not_allowed: "This Google account can't use this app. Sign in with a different account.",
};

/** what the last attempt or session left to say; an attempt that starts takes it out of the state */
function leftToSay(state: AuthState): { word: string; message: string } | undefined {
  if (state.status !== 'signedOut') return undefined;
  if (state.reason) return { word: "Couldn't sign in.", message: sentences[state.reason] };
  if (state.hereOnly) {
    return {
      word: 'Signed out.',
      message: 'Only here. Your other browsers and phones may still be signed in. Sign in and choose Sign out everywhere again.',
    };
  }

  return state.ended && { word: 'Signed out.', message: 'Sign in again to carry on.' };
}

/** The whole sign-in screen, with a `back` where there is somewhere to go without signing in. */
export function SignIn({ back }: { back?: { href: string } }): JSX.Element {
  const { signIn, ...state } = useAuth();
  const { online, waking } = useConnection();
  // the attempt's and not this screen's: the person can leave, and come back while it runs
  const busy = useStore(useClient('SignIn').internals.signingIn);
  const waited = useWaited(busy);
  // the phone asks the server itself, and nothing of it is out while the person is in the sheet
  const isLong = Platform.OS === 'web' ? waited : busy && waking;
  const left = leftToSay(state);

  return (
    <Screen title="Sign in" back={back}>
      {left && <Banner word={left.word} message={left.message} />}
      <SignInButton busy={busy} online={online} onPress={() => void signIn()} />
      {isLong && !left && <Banner word={wakingWord} message={wakingRest} />}
    </Screen>
  );
}

function SignInButton({ busy, online, onPress }: { busy: boolean; online: boolean; onPress: () => void }): JSX.Element {
  const label = 'Continue with Google';
  if (busy) return <Button label={label} variant="primary" onPress={onPress} busy busyLabel="Signing in…" />;
  if (online) return <Button label={label} variant="primary" onPress={onPress} />;

  return <Button label={label} variant="primary" onPress={onPress} disabled disabledReason="Signing in needs a connection." />;
}
