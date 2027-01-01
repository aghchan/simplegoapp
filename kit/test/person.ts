import { act } from 'react';

import type { AuthState } from '../src/client/createClient';
import { RETURN_ADDRESS } from '../src/client/returnAddress';
import { pass } from './clock';
import { chain, restart, secureStore, sheet, storage } from './phone';
import type { Answer, fakeServer } from './server';

export type Person = { subject: string; email: string };
export const one: Person = { subject: 'user_1', email: 'one@a.example' };
export const two: Person = { subject: 'user_2', email: 'two@a.example' };
export const signedIn = (person = one) => ({ status: 'signedIn', ...person });

export const check = 'GET /auth/session';
export const redeem = 'POST /auth/app/token';
export const orders = 'GET /v1/orders';
export const refused: Answer = { status: 401, body: { code: 'unauthorized' } };
export const as = (person: Person): Answer => ({ status: 200, body: person });
/** the token route's answer */
export const grant = (person: Person, token: string): Answer => ({
  status: 200, body: { token, ...person, expiresAt: '2027-04-01T00:00:00Z' },
});

/** what the last run left: the item in the keychain, and that person's saved trip */
export const leave = async (left: Person & { token?: string } = { token: 'first', ...one }): Promise<void> => {
  await secureStore.setItemAsync('sga.session', JSON.stringify(left));
  storage.put(`sga.cache/${left.subject}/["trip",1]`, JSON.stringify({ key: ['trip', 1], data: 'Paris', updatedAt: 1 }));
};
export const item = (): object | null => JSON.parse(chain.item() ?? 'null');
/** the names of the kit's own saved items */
export const saved = (): string[] => Object.keys(storage.items()).filter((name) => name.startsWith('sga.cache/'));

const undo: (() => void)[] = [];
afterEach(() => undo.splice(0).forEach((run) => run()));

/** a run of the app, over what the runs before it left, with its `AppRoot` mounted */
export async function open() {
  const { client, internals } = restart();
  const shell = { dismissToast: jest.fn(), clearToast: jest.fn(), goHome: jest.fn() };
  const states: AuthState[] = [client.auth.getState()];
  const phases = [internals.phase.get()];
  undo.push(
    client.auth.subscribe(() => states.push(client.auth.getState())),
    internals.phase.subscribe(() => phases.push(internals.phase.get())),
    internals.attach(shell),
  );
  await pass(0);

  return { ...client, internals, shell, states, phases };
}
export type App = Awaited<ReturnType<typeof open>>;

/** what a promise has come to so far. `toEqual` takes no answer for one of `undefined`: compare it with `toStrictEqual`. */
export function watch<T>(promise: Promise<T>): { value?: T; error?: unknown } {
  const seen: { value?: T; error?: unknown } = {};
  promise.then((value) => Object.assign(seen, { value }), (error: unknown) => Object.assign(seen, { error }));

  return seen;
}
export const resolved = { value: undefined };

/** the person goes through the sheet, and `person` is who the server says they are */
export async function signIn(server: ReturnType<typeof fakeServer>, app: Pick<App, 'auth'>, person = one, token = 'second') {
  server.on(redeem, grant(person, token));
  const seen = await act(async () => watch(app.auth.signIn()));
  await pass(0);
  await sheet.returnTo(`${RETURN_ADDRESS}?code=c`);
  await pass(0);
  expect(seen).toStrictEqual(resolved);
}
