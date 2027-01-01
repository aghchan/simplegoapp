import { onlineManager } from '@tanstack/react-query';
import { act, type ComponentProps, type ReactNode } from 'react';
import { FlatList, Platform } from 'react-native';

import { unwrap, useQuery } from '../src/client';
import { useClient } from '../src/client/context';
import { DataView } from '../src/screens';
import { Screen, Text } from '../src/ui';
import { drawClient } from './client';
import { holdClock, pass } from './clock';
import type { Drawn } from './drawn';
import { as, check, leave, one, type Person } from './person';
import { setNetwork, storage } from './phone';
import type { Route } from './routes';
import { fakeServer, type Answer } from './server';

export const list = 'GET /v1/trips';
export type Item = { city?: string };
export const ok = (...cities: (string | undefined)[]): Answer => ({ status: 200, body: cities.map((city) => ({ city })) });
export const gone: Answer = { status: 404, body: { code: 'not_found' } };
/** one that the query does not try again by itself */
export const broken: Answer = { status: 500, body: { code: 'internal' } };

/** what no screen may show */
export const secret = 'no city for one@a.example';
export function cityOf({ city }: Item): string {
  if (city === undefined) throw new Error(secret);

  return city;
}

const Row = ({ item }: { item: Item }) => <Text>{cityOf(item)}</Text>;
/** the list as rows, each of which reads the city as it is drawn */
export const rows = (items: Item[]): ReactNode => (
  <FlatList
    data={items}
    keyExtractor={(_, index) => `${index}`}
    keyboardShouldPersistTaps="handled"
    renderItem={({ item }) => <Row item={item} />}
  />
);

/** five past four in the afternoon, wherever the test runs, so that no test meets midnight */
export const now = new Date(2027, 2, 5, 16, 5).getTime();
export const startDay = (): void => {
  holdClock();
  jest.setSystemTime(now);
};
export const clockOf = (time: number): string => new Intl.DateTimeFormat(undefined, { timeStyle: 'short' }).format(time);

export const setOnline = (next: boolean): Promise<void> =>
  (Platform.OS === 'web' ? act(async () => onlineManager.setOnline(next)) : setNetwork(next));

type Props = Partial<ComponentProps<typeof DataView<Item[]>>> & {
  select?: (items: Item[]) => Item[];
  /** what the screen shows until the list is loaded */
  placeholder?: Item[];
};

/** a data screen as an app writes one */
export const trips = ({ select, placeholder, ...props }: Props = {}) => function Trips() {
  const { api } = useClient('Trips').client;
  const query = useQuery({
    queryKey: ['trips'],
    queryFn: async ({ signal }) => unwrap<Item[]>(await api.GET('/trips', { signal })),
    select,
    placeholderData: placeholder,
  });

  return (
    <Screen title="Trips">
      <DataView query={query} loading="Loading trips…" error="Couldn't load your trips." {...props}>
        {props.children ?? ((items: Item[]) => <Text>{items.map(cityOf).join(', ')}</Text>)}
      </DataView>
    </Screen>
  );
};

type Options = {
  answer?: Answer;
  /** the answer to who is signed in */
  checked?: Answer;
  online?: boolean;
  route?: Route;
  /** the routes beside it */
  others?: Record<string, Route>;
  /** who the phone's keychain holds: with no token they are signed out */
  person?: Person & { token?: string };
  /** the phone's saved list, and when it was loaded */
  saved?: { cities: (string | undefined)[]; at: number };
};

/** an app whose `/` is a data screen */
export async function drawData({
  answer = ok('Paris'), checked = as(one), online = true, route = trips(), others, person, saved,
}: Options = {}) {
  const server = fakeServer();
  server.on(check, checked);
  server.on(list, answer);
  await leave(person);
  if (saved) {
    const data = saved.cities.map((city) => ({ city }));
    storage.put(`sga.cache/${one.subject}/["trips"]`, JSON.stringify({ key: ['trips'], data, updatedAt: saved.at }));
  }
  if (!online) await setOnline(false);
  const drawn = await drawClient({ routes: { ...others, index: route } });
  await pass(0);
  await pass(0);

  return {
    ...drawn,
    server,
    /** the list is asked for again, as a screen shown again after a minute does */
    refresh: async (next?: Answer): Promise<void> => {
      if (next) server.on(list, next);
      // no two answers come in the same millisecond
      await pass(1);
      await act(async () => void drawn.client.queries.invalidateQueries({ queryKey: ['trips'] }));
      await pass(0);
    },
    /** the one action there is */
    tryAgain: async (): Promise<void> => {
      await pass(1);
      await drawn.press(drawn.count('Button.fill') ? 'Button.fill' : 'LinkButton.fill');
      await pass(0);
    },
  };
}

const words = ['LoadingState.label', 'EmptyState.message', 'ErrorState.message', 'Banner.text'];
const textsOf = (drawn: Drawn, id: string): string[] =>
  Array.from({ length: drawn.count(id) }, (_, index) => drawn.text(id, index));

/** what the screen says, in which component; then its actions, and the data */
export const look = (drawn: Drawn): string[] => [
  ...words.flatMap((id) => textsOf(drawn, id).map((text) => `${id.split('.')[0]}: ${text}`)),
  ...['Button.label', 'LinkButton.label'].flatMap((id) => textsOf(drawn, id).map((label) => `[${label}]`)),
  ...textsOf(drawn, 'Text').map((text) => `data: ${text}`),
];

export const loading = ['LoadingState: Loading trips…'];
export const failed = ["ErrorState: Couldn't load your trips.", '[Try again]'];
export const missing = ["ErrorState: This doesn't exist any more.", '[Try again]'];
export const undrawable = ["ErrorState: This can't be shown right now.", '[Try again]'];
export const waking = ['LoadingState: Still waiting. The server may be waking up, which can take a minute.'];

type Held = Awaited<ReturnType<typeof drawData>> & { letGo(answer: Answer): Promise<void> };

/** a screen whose request waits after a press of "Try again", or from the start */
async function hold(drawn: Awaited<ReturnType<typeof drawData>>): Promise<Held> {
  const answer = drawn.server.hold(list);
  await drawn.tryAgain();

  return {
    ...drawn,
    letGo: async (next) => {
      await answer(next);
      await pass(0);
    },
  };
}

/** every wait that the waking line, in place of the content, can be reached from */
export const waits: [string, () => Promise<Held>][] = [
  ['no data, failed', async () => hold(await drawData({ answer: broken }))],
  ['a 404 with data', async () => {
    const drawn = await drawData();
    await drawn.refresh(gone);

    return hold(drawn);
  }],
  ['what cannot be drawn', async () => hold(await drawData({ answer: ok(undefined) }))],
];

/** data whose refresh failed, with its retry waiting */
export async function holdRefresh(): Promise<Held> {
  const drawn = await drawData();
  await drawn.refresh(broken);

  return hold(drawn);
}
