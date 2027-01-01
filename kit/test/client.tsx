import { useState } from 'react';

import { createClient, unwrap, useQuery, type AppClient } from '../src/client';
import { useClient } from '../src/client/context';
import { AppRoot, RootError, ScreenError } from '../src/screens';
import { Screen, Text, TextField } from '../src/ui';
import { pass } from './clock';
import type { Drawn } from './drawn';
import { as, check, leave, one } from './person';
import { serverUrl } from './phone';
import { drawApp } from './router';
import type { Route } from './routes';
import { fakeServer } from './server';

export const links = [{ href: '/', label: 'Trips' }, { href: '/account', label: 'Account' }];

const own: Record<string, Route> = {
  index: () => <Screen title="Trips"><Text>All trips</Text></Screen>,
  account: () => <Screen title="Account"><Text>Who is signed in</Text></Screen>,
};

type Options = { routes?: Record<string, Route>; start?: string; links?: { href: string; label: string }[] };

/** a whole app, its client real and its root layout as an app writes it; `routes` are beside `/` and `/account`, or in their place */
export async function drawClient(options: Options = {}): Promise<Drawn & { client: AppClient<any> }> {
  const client = createClient<any>({ serverUrl });
  const _layout: Route = {
    default: () => <AppRoot client={client} links={options.links ?? links} />,
    ErrorBoundary: RootError,
    unstable_settings: { screenErrorBoundary: ScreenError },
  };
  const drawn = await drawApp({ _layout, ...own, ...options.routes }, options.start ?? '/');

  return { ...drawn, client };
}

export const trip = 'GET /v1/trip';

/** a screen with a person's data and a field of theirs; on the phone its query is the one that `leave` saved */
export function Trip() {
  const { api } = useClient('Trip').client;
  const { data } = useQuery({
    queryKey: ['trip', 1],
    queryFn: async ({ signal }) => unwrap<string>(await api.GET('/trip', { signal })),
  });
  const [note, setNote] = useState('');

  return (
    <Screen title="Trip">
      <Text>{`To ${data}`}</Text>
      <TextField label="Note" value={note} onChange={setNote} />
    </Screen>
  );
}

/** the first person's run of the app, its first check answered */
export async function drawSignedIn(options?: Options) {
  const server = fakeServer();
  server.on(check, as(one));
  server.on(trip, { status: 200, body: '"Paris"' });
  // the web reads no keychain
  await leave();
  const drawn = await drawClient(options);
  await pass(0);

  return { ...drawn, server };
}
