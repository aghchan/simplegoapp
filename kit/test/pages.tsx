import { useEffect } from 'react';
import { FlatList } from 'react-native';

import { unwrap, useInfiniteQuery } from '../src/client';
import { useClient } from '../src/client/context';
import { DataView, LoadMore } from '../src/screens';
import { Screen, Text } from '../src/ui';
import { pass } from './clock';
import { drawData, list, look } from './data';
import type { Drawn } from './drawn';
import type { Answer } from './server';

type Page = { cities: string[]; next?: string };

/** page `cursor` of `last`, and the cursor of the one after it */
const pageOf = (cursor: number, last: number): Answer => ({
  status: 200, body: { cities: [`City ${cursor}`], next: cursor < last ? `${cursor + 1}` : undefined },
});
const cursorOf = (request: Request): number => Number(new URL(request.url).searchParams.get('cursor'));

/** an app whose `/` is a paged list of `last` pages with one city each, `loaded` of them on screen */
export async function drawPages({ last = 5, loaded = 1 }: { last?: number; loaded?: number } = {}) {
  let mounted = 0;
  const Row = ({ city }: { city: string }) => {
    useEffect(() => {
      mounted += 1;
    }, []);

    return <Text>{city}</Text>;
  };
  const Trips = () => {
    const { api } = useClient('Trips').client;
    const query = useInfiniteQuery({
      queryKey: ['trips'],
      queryFn: async ({ pageParam, signal }) =>
        unwrap<Page>(await api.GET('/trips', { params: { query: { cursor: pageParam } }, signal })),
      initialPageParam: '1',
      getNextPageParam: ({ next }: Page) => next,
    });

    return (
      <Screen title="Trips" scroll={false}>
        <DataView query={query} loading="Loading trips…" error="Couldn't load your trips.">
          {({ pages }) => (
            <FlatList
              data={pages.flatMap(({ cities }) => cities)}
              keyExtractor={(city) => city}
              keyboardShouldPersistTaps="handled"
              renderItem={({ item }) => <Row city={item} />}
              ListFooterComponent={<LoadMore query={query} />}
            />
          )}
        </DataView>
      </Screen>
    );
  };
  const drawn = await drawData({ answer: pageOf(1, last), route: Trips });
  const answerAll = (): void => drawn.server.on(list, (request) => pageOf(cursorOf(request), last));
  const press = async (): Promise<void> => {
    await drawn.press('Button.fill');
    await pass(0);
  };
  answerAll();
  for (let page = 1; page < loaded; page += 1) await press();

  return {
    ...drawn,
    pageOf: (cursor: number): Answer => pageOf(cursor, last),
    /** the server answers every page again */
    answerAll,
    /** the one button under the rows */
    press,
    /** the page each request asked for, in order */
    asked: (): number[] => drawn.server.calls(list).map(cursorOf),
    /** how many rows have been mounted since the start */
    mounts: (): number => mounted,
  };
}

/** what the screen says, and why a button is disabled */
export const lookAt = (drawn: Drawn): string[] => [
  ...look(drawn), ...(drawn.count('Button.reason') ? [`reason: ${drawn.text('Button.reason')}`] : []),
];

export const rows = (count: number): string[] => Array.from({ length: count }, (_, index) => `data: City ${index + 1}`);
