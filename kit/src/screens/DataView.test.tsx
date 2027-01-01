import { onlineManager } from '@tanstack/react-query';
import { useEffect } from 'react';

import {
  broken, cityOf, clockOf, drawData, failed, gone, holdRefresh, list, loading, look, missing, now, ok, rows, secret,
  setOnline, startDay, trips, undrawable, waits, waking, type Item,
} from '../../test/data';
import { pass } from '../../test/clock';
import type { Answer } from '../../test/server';
import { unwrap, useInfiniteQuery } from '../client';
import { useClient } from '../client/context';
import { Button, Screen, Text } from '../ui';
import { DataView } from '.';

beforeEach(startDay);
afterEach(() => {
  onlineManager.setOnline(true);
  jest.restoreAllMocks();
});

/** React reports to the console what a boundary caught */
const quiet = () => jest.spyOn(console, 'error').mockImplementation(() => {});

const loaded = `Showing what was loaded at ${clockOf(now)}.`;
const offline = "EmptyState: You're offline, and this hasn't been loaded yet. It will load when you're back online.";
const couldNot = [`Banner: Couldn't refresh. ${loaded}`, '[Try again]', 'data: Paris'];
const retrying = ["Banner: Couldn't refresh. Trying again…", 'data: Paris'];

describe('K16 row by row', () => {
  test('a 404, no data', async () => {
    const drawn = await drawData({ answer: gone });

    expect(look(drawn)).toEqual(missing);
  });

  test('a 404, in the screen\'s own words', async () => {
    const drawn = await drawData({ answer: gone, route: trips({ missing: 'This trip was deleted.' }) });
    expect(look(drawn)).toEqual(['ErrorState: This trip was deleted.', '[Try again]']);

    await setOnline(false);
    expect(look(drawn)).toEqual(['EmptyState: This trip was deleted.']);
  });

  test('a 404 over data', async () => {
    const drawn = await drawData();
    await drawn.refresh(gone);

    expect(look(drawn)).toEqual(missing);
  });

  test('no data, no network', async () => {
    const drawn = await drawData({ online: false });

    expect(look(drawn)).toEqual([offline]);
  });

  test('no data, fetching', async () => {
    const drawn = await drawData({ answer: 'never' });
    expect(look(drawn)).toEqual(loading);

    await pass(4_999);
    expect(look(drawn)).toEqual(loading);
    await pass(1);
    expect(look(drawn)).toEqual(waking);
  });

  test('no data, failed', async () => {
    const drawn = await drawData({ answer: broken });

    expect(look(drawn)).toEqual(failed);
  });

  test('data, no network', async () => {
    const drawn = await drawData();
    await setOnline(false);

    expect(look(drawn)).toEqual([`Banner: Offline. ${loaded}`, 'data: Paris']);
    const parts = drawn.inside('Screen.children').filter((part) => ['Banner.root', 'Text'].includes(part));
    expect(parts).toEqual(['Banner.root', 'Text']);
  });

  test('data, the last refresh failed', async () => {
    const drawn = await drawData();
    await drawn.refresh(broken);

    expect(look(drawn)).toEqual(couldNot);
  });

  test('data', async () => {
    const drawn = await drawData();

    expect(look(drawn)).toEqual(['data: Paris']);
  });

  test('data, and nothing in it', async () => {
    const onPress = jest.fn();
    const empty = { when: (items: Item[]) => items.length === 0, message: 'No trips yet.' };
    const plain = await drawData({ answer: ok(), route: trips({ empty }) });
    expect(look(plain)).toEqual(['EmptyState: No trips yet.']);
    await plain.refresh(ok('Paris'));
    expect(look(plain)).toEqual(['data: Paris']);
    await plain.unmount();

    const drawn = await drawData({ answer: ok(), route: trips({ empty: { ...empty, action: { label: 'Create trip', onPress } } }) });
    expect(look(drawn)).toEqual(['EmptyState: No trips yet.', '[Create trip]']);
    await drawn.press('Button.fill');
    expect(onPress).toHaveBeenCalledTimes(1);

    await setOnline(false);
    expect(look(drawn)).toEqual(['EmptyState: No trips yet.', `Banner: Offline. ${loaded}`, '[Create trip]']);
  });
});

describe('K16 the first row wins', () => {
  test.each([['no data', false], ['data', true]])('a 404 and no network: %s', async (_, hasData) => {
    const drawn = await drawData({ answer: hasData ? undefined : gone });
    if (hasData) await drawn.refresh(gone);
    await setOnline(false);

    expect(look(drawn)).toEqual(["EmptyState: This doesn't exist any more."]);
  });

  test('data, a failed refresh and no network', async () => {
    const drawn = await drawData();
    await drawn.refresh(broken);
    await setOnline(false);

    expect(look(drawn)).toEqual([`Banner: Offline. ${loaded}`, 'data: Paris']);
  });
});

test('K16 a 404 with data, retried', async () => {
  const [, draw] = waits.find(([name]) => name === 'a 404 with data')!;
  const drawn = await draw();
  expect(look(drawn)).toEqual(loading);
  await pass(4_999);
  expect(look(drawn)).toEqual(loading);
  await pass(1);
  expect(look(drawn)).toEqual(waking);

  await drawn.letGo(ok('Rome'));
  expect(look(drawn)).toEqual(['data: Rome']);
});

test('K16 no data, failed', async () => {
  const drawn = await drawData({ answer: broken });
  const sent = drawn.server.calls(list).length;
  drawn.server.on(list, ok('Rome'));
  await drawn.tryAgain();

  expect(drawn.server.calls(list)).toHaveLength(sent + 1);
  expect(look(drawn)).toEqual(['data: Rome']);
});

describe('K16 a failed refresh, retried', () => {
  test('a second failure', async () => {
    const drawn = await holdRefresh();
    expect(drawn.server.calls(list)).toHaveLength(3);
    await pass(4_999);
    expect(look(drawn)).toEqual(retrying);
    await pass(1);
    expect(look(drawn)).toEqual(["Banner: Couldn't refresh. Trying again… The server may be waking up.", 'data: Paris']);

    await drawn.letGo(broken);
    expect(look(drawn)).toEqual(couldNot);
  });

  test('a success', async () => {
    const drawn = await holdRefresh();
    await drawn.letGo(ok('Rome'));

    expect(look(drawn)).toEqual(['data: Rome']);
  });
});

test('K16 refreshing', async () => {
  const drawn = await drawData();
  await drawn.refresh('never');
  await pass(4_999);
  expect(look(drawn)).toEqual(['data: Paris']);

  await pass(1);
  expect(look(drawn)).toEqual([`Banner: Refreshing. ${loaded} The server may be waking up.`, 'data: Paris']);
});

describe('K16 placeholder data, which was never loaded', () => {
  const route = trips({ placeholder: [{ city: 'Oslo' }] });

  test('it stands where the loading line would, until the waking line', async () => {
    const drawn = await drawData({ answer: 'never', route });
    expect(look(drawn)).toEqual(['data: Oslo']);

    await pass(4_999);
    expect(look(drawn)).toEqual(['data: Oslo']);
    await pass(1);
    expect(look(drawn)).toEqual(waking);
  });

  test('the data takes its place', async () => {
    const drawn = await drawData({ route });

    expect(look(drawn)).toEqual(['data: Paris']);
  });

  test('with no network it is no data, and no banner gives it a time', async () => {
    const drawn = await drawData({ online: false, route });
    expect(look(drawn)).toEqual([offline]);

    await setOnline(true);
    await pass(0);
    expect(look(drawn)).toEqual(['data: Paris']);
    await setOnline(false);
    expect(look(drawn)).toEqual([`Banner: Offline. ${loaded}`, 'data: Paris']);
  });

  test('a first load that failed', async () => {
    const drawn = await drawData({ answer: broken, route });

    expect(look(drawn)).toEqual(failed);
  });
});

describe('K16 a further page', () => {
  type Page = { cities: string[]; next?: string };

  /** a paged list whose first page is there; `answers` are those of every request after it */
  const drawPaged = async () => {
    const Paged = () => {
      const { api } = useClient('Paged').client;
      const query = useInfiniteQuery({
        queryKey: ['trips'],
        queryFn: async ({ pageParam, signal }) =>
          unwrap<Page>(await api.GET('/trips', { params: { query: { cursor: pageParam } }, signal })),
        initialPageParam: '',
        getNextPageParam: ({ next }: Page) => next,
      });

      return (
        <Screen title="Trips">
          <DataView query={query} loading="Loading trips…" error="Couldn't load your trips.">
            {({ pages }) => <Text>{pages.flatMap(({ cities }) => cities).join(', ')}</Text>}
          </DataView>
          <Button label="More" onPress={() => void query.fetchNextPage()} />
        </Screen>
      );
    };
    const drawn = await drawData({ answer: { status: 200, body: { cities: ['Paris'], next: '2' } }, route: Paged });
    const plain = ['[More]', 'data: Paris'];
    expect(look(drawn)).toEqual(plain);

    return {
      ...drawn,
      plain,
      more: async (answer: Answer) => {
        drawn.server.on(list, answer);
        await drawn.press('Button.fill');
        await pass(0);
      },
    };
  };

  test('loading', async () => {
    const drawn = await drawPaged();
    await drawn.more('never');
    await pass(6_000);

    expect(look(drawn)).toEqual(drawn.plain);
  });

  test.each([['404', gone], ['500', broken]])('that failed: %s', async (_, answer) => {
    const drawn = await drawPaged();
    await drawn.more(answer);

    expect(look(drawn)).toEqual(drawn.plain);
  });

  // the library keeps the page's error while the whole list refreshes, and calls it the refresh's own
  test.each([['404', gone], ['500', broken]])('that failed, and then a refresh: %s', async (_, answer) => {
    const drawn = await drawPaged();
    await drawn.more(answer);
    await drawn.refresh('never');
    expect(look(drawn)).toEqual(drawn.plain);

    await pass(5_000);
    expect(look(drawn)).toEqual([`Banner: Refreshing. ${loaded} The server may be waking up.`, ...drawn.plain]);
    await drawn.refresh(broken);
    expect(look(drawn)).toEqual([`Banner: Couldn't refresh. ${loaded}`, '[More]', '[Try again]', 'data: Paris']);
  });
});

describe.each([
  ['a FlatList row', trips({ children: rows })],
  ['children', trips()],
  ['empty.when', trips({ empty: { when: (items) => cityOf(items[0]) === '', message: 'No trips yet.' } })],
])('K16 what cannot be drawn: %s', (_, route) => {
  const draw = async () => {
    quiet();
    const drawn = await drawData({ answer: ok(undefined), route });
    expect(look(drawn)).toEqual(undrawable);
    expect(drawn.page()).not.toContain(secret);

    return drawn;
  };

  test('the server then answers in full', async () => {
    const drawn = await draw();
    const sent = drawn.server.calls(list).length;
    drawn.server.on(list, ok('Paris'));
    await drawn.tryAgain();

    expect(drawn.server.calls(list)).toHaveLength(sent + 1);
    expect(look(drawn)).toEqual(['data: Paris']);
  });

  test('the refresh fails', async () => {
    const drawn = await draw();
    const letGo = drawn.server.hold(list);
    await drawn.tryAgain();
    expect(look(drawn)).toEqual(loading);
    await letGo(broken);
    await pass(0);

    expect(look(drawn)).toEqual(undrawable);
  });

  test('the server answers the same', async () => {
    const drawn = await draw();
    await drawn.tryAgain();

    expect(look(drawn)).toEqual(undrawable);
    expect(drawn.page()).not.toContain(secret);
  });

  test('data that drew well before', async () => {
    quiet();
    const drawn = await drawData({ route });
    await drawn.refresh(ok(undefined));
    expect(look(drawn)).toEqual(undrawable);

    await drawn.refresh(ok('Rome'));
    expect(look(drawn)).toEqual(['data: Rome']);
  });
});

test('K16 what cannot be drawn, no network', async () => {
  quiet();
  const drawn = await drawData({ answer: ok(undefined) });
  await setOnline(false);
  expect(look(drawn)).toEqual(["EmptyState: This can't be shown right now."]);

  await pass(61_000);
  drawn.server.on(list, ok('Paris'));
  await setOnline(true);
  await pass(0);
  expect(look(drawn)).toEqual(['data: Paris']);
});

test.each(waits)('K16 the waking line: %s', async (_, draw) => {
  quiet();
  const drawn = await draw();
  await pass(4_999);
  expect(look(drawn)).toEqual(loading);

  await pass(1);
  expect(look(drawn)).toEqual(waking);
});

test('K16 a refresh keeps the list', async () => {
  let mounts = 0;
  const List = ({ items }: { items: Item[] }) => {
    useEffect(() => {
      mounts += 1;
    }, []);

    return rows(items);
  };
  const drawn = await drawData({ route: trips({ children: (items) => <List items={items} /> }) });
  await drawn.refresh(ok('Rome'));
  expect(look(drawn)).toEqual(['data: Rome']);
  await drawn.refresh(broken);
  expect(look(drawn)).toEqual([`Banner: Couldn't refresh. ${loaded}`, '[Try again]', 'data: Rome']);
  await drawn.refresh(ok('Oslo'));
  expect(look(drawn)).toEqual(['data: Oslo']);

  expect(mounts).toBe(1);
});

test('K16 the network returns', async () => {
  const drawn = await drawData({ online: false });
  expect(drawn.server.calls(list)).toEqual([]);

  const letGo = drawn.server.hold(list);
  await setOnline(true);
  // no moment of it is a failure
  expect(look(drawn)).toEqual(loading);
  await letGo(ok('Paris'));
  await pass(0);
  expect(look(drawn)).toEqual(['data: Paris']);
});

test('K16 the time', async () => {
  const drawn = await drawData();
  await setOnline(false);
  expect(drawn.text('Banner.text')).toBe(`Offline. Showing what was loaded at ${clockOf(now)}.`);

  jest.setSystemTime(now + 86_400_000);
  drawn.server.on(list, broken);
  // what is a day old is asked for again by itself
  await setOnline(true);
  await pass(0);
  const dated = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(now);
  expect(dated).toContain(new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' }).format(now));
  expect(drawn.text('Banner.text')).toBe(`Couldn't refresh. Showing what was loaded at ${dated}.`);
});
