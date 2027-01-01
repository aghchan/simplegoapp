import { AccountScreen } from '../src/screens';
import { drawSignedIn } from './client';
import type { Drawn } from './drawn';

export const everywhere = 'Every browser and phone signed in to this account will be signed out.';
export const removal = 'What this app saved on this phone will be removed.';
export const failure = "Couldn't sign out. Try again.";

/** the screen's buttons, and then those of the open dialog */
export const labelsOf = (drawn: Drawn): string[] =>
  Array.from({ length: drawn.count('Button.label') }, (_, index) => drawn.text('Button.label', index));

/** presses the last button with these words, which is an open dialog's own when the one that opened it has them too */
export async function pressLabel(drawn: Drawn, label: string): Promise<void> {
  const index = labelsOf(drawn).lastIndexOf(label);
  if (index < 0) throw new Error(`no button ${label}`);
  await drawn.press('Button.fill', index);
}

/** Account, or an app that has it, with the first person signed in */
export const drawAccount = (start = '/account') => drawSignedIn({ start, routes: { account: AccountScreen } });

/** the dialog that "Sign out everywhere" opens */
export async function drawAsked() {
  const drawn = await drawAccount();
  await pressLabel(drawn, 'Sign out everywhere');

  return drawn;
}
