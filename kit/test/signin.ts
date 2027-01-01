import { act } from 'react';
import { Platform } from 'react-native';

import { RETURN_ADDRESS, type SignInError } from '../src/client';
import { SignInRoute } from '../src/screens';
import { drawClient } from './client';
import { pass } from './clock';
import { as, check, one, refused } from './person';
import { secureStore, sheet } from './phone';
import { fakeServer } from './server';

/** what the sign-in screen says of each reason */
export const sentences: Record<SignInError, string> = {
  expired: 'That sign-in expired. Try again.',
  denied: "Google didn't finish the sign-in. Try again.",
  unavailable: "Sign-in isn't available right now. Try again in a minute.",
  restart: "The sign-in didn't start. Try again.",
  invalid_request: 'Something went wrong. Try again.',
  not_allowed: "This Google account can't use this app. Sign in with a different account.",
};
export const reasons = Object.entries(sentences) as [SignInError, string][];
export const ended = 'Signed out. Sign in again to carry on.';
export const hereOnly = 'Signed out. Only here. Your other browsers and phones may still be signed in. '
  + 'Sign in and choose Sign out everywhere again.';

/** the person comes back from the sheet, which says why there is no sign-in */
export const failInSheet = async (reason: string): Promise<void> => {
  await sheet.returnTo(`${RETURN_ADDRESS}?error=${reason}`);
  await pass(0);
};

/** the sign-in screen in place, with nothing saved on the phone, after a failed attempt or an ended session */
export async function drawLeft(left: SignInError | 'ended' | 'hereOnly') {
  const server = fakeServer();
  if (left !== 'ended' && left !== 'hereOnly') {
    server.on(check, refused);
    const drawn = await drawClient({
      start: Platform.OS === 'web' ? `/signin?error=${left}` : '/', routes: { signin: SignInRoute },
    });
    await pass(0);
    if (Platform.OS !== 'web') {
      await drawn.press('Button.fill');
      await pass(0);
      await failInSheet(left);
    }

    return { ...drawn, server };
  }

  server.on(check, as(one));
  // the web reads no keychain
  await secureStore.setItemAsync('sga.session', JSON.stringify({ token: 'first', ...one }));
  const drawn = await drawClient();
  await pass(0);
  server.on(check, refused);
  server.on('POST /auth/signout-all', refused);
  await act(async () => (left === 'ended' ? drawn.client.auth.refresh() : drawn.client.auth.signOutEverywhere()));
  await pass(0);

  return { ...drawn, server };
}
