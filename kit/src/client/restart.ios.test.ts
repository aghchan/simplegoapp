import { holdClock, pass } from '../../test/clock';
import { as, check, leave, one, open, refused, saved, signedIn, signIn, two, type App } from '../../test/person';
import { setNetwork } from '../../test/phone';
import { fakeServer } from '../../test/server';

beforeEach(holdClock);

const load = async (app: App, n: number, data: string): Promise<void> => {
  await app.queries.fetchQuery({ queryKey: ['trip', n], queryFn: async () => data });
  await pass(1_000);
};

/** the app is killed, and starts again with no network */
async function startAgain(server: ReturnType<typeof fakeServer>): Promise<App> {
  server.on(check, 'fails');
  await setNetwork(false);

  return open();
}

const trips = (app: App): unknown[] =>
  app.queries.getQueryCache().getAll().map(({ queryKey, state }) => [queryKey[1], state.data]).sort();

describe('K11 restarts', () => {
  test('a first sign-in and a load', async () => {
    const server = fakeServer();
    const app = await open();
    await signIn(server, app);
    await load(app, 1, 'Paris');

    const next = await startAgain(server);

    expect(next.auth.getState()).toEqual(signedIn());
    expect(trips(next)).toEqual([[1, 'Paris']]);
  });

  test('a sign-out, a new sign-in and a load', async () => {
    const server = fakeServer();
    server.on(check, as(one));
    server.on('POST /auth/signout', { status: 204 });
    await leave();
    const app = await open();
    await app.auth.signOut();
    await signIn(server, app);
    await load(app, 2, 'Rome');

    const next = await startAgain(server);

    expect(next.auth.getState()).toEqual(signedIn());
    expect(trips(next)).toEqual([[2, 'Rome']]);
  });

  test('another person\'s sign-in', async () => {
    const server = fakeServer();
    const app = await open();
    await signIn(server, app);
    await load(app, 1, 'Paris');
    server.on(check, refused);
    await app.auth.refresh();
    await signIn(server, app, two, 'third');
    await load(app, 2, 'Rome');

    const next = await startAgain(server);

    expect(next.auth.getState()).toEqual(signedIn(two));
    expect(trips(next)).toEqual([[2, 'Rome']]);
    expect(saved()).toHaveLength(1);
  });

  test('an expired ending, the same person\'s sign-in and a load', async () => {
    const server = fakeServer();
    server.on(check, refused);
    await leave();
    const app = await open();
    expect(app.auth.getState()).toMatchObject({ status: 'signedOut', ended: true });
    await signIn(server, app);
    await load(app, 2, 'Rome');

    const next = await startAgain(server);

    expect(next.auth.getState()).toEqual(signedIn());
    expect(trips(next)).toEqual([[1, 'Paris'], [2, 'Rome']]);
  });

  test('a change 1 ms before the 401', async () => {
    const server = fakeServer();
    server.on(check, as(one));
    await leave();
    const app = await open();
    app.queries.setQueryData(['trip', 1], 'Rome');
    await pass(1);
    server.on(check, refused);
    await app.auth.refresh();
    await pass(0);

    const next = await startAgain(server);

    expect(next.auth.getState()).toEqual({ status: 'signedOut', saved: true });
    expect(trips(next)).toEqual([[1, 'Rome']]);
  });
});
