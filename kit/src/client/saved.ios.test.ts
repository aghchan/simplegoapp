import { holdClock, pass } from '../../test/clock';
import { asyncStorage, storage } from '../../test/phone';
import { createQueries } from './queries';
import { createSavedCopy } from './saved';

beforeEach(holdClock);

/** one run of the app: nothing in memory, and the storage that the runs before it left */
function run() {
  const queries = createQueries();

  return { queries, copy: createSavedCopy(queries) };
}

/** a run in which `subject` is signed in */
async function start(subject = 'a') {
  const app = run();
  await app.copy.open(subject);
  app.copy.save(subject);

  return app;
}

const trip = (n: number): readonly [string, number] => ['trip', n];
const nameOf = (subject: string, key: readonly unknown[]): string => `sga.cache/${subject}/${JSON.stringify(key)}`;
const put = (subject: string, key: readonly unknown[], data: unknown, updatedAt = 1): void =>
  storage.put(nameOf(subject, key), JSON.stringify({ key, data, updatedAt }));
const saved = (): string[] => Object.keys(storage.items()).filter((name) => name.startsWith('sga.cache/'));
const dataOf = (name: string): unknown => JSON.parse(storage.items()[name]).data;

/** whether a promise has settled so far */
function watch(promise: Promise<unknown>): { settled: boolean } {
  const seen = { settled: false };
  const settle = () => {
    seen.settled = true;
  };
  promise.then(settle, settle);

  return seen;
}

describe('K11', () => {
  test('a copy opens 90 days later, with the time it was loaded', async () => {
    const first = await start();
    await first.queries.fetchQuery({ queryKey: trip(1), queryFn: async () => ({ city: 'Rome' }) });
    const loaded = Date.now();
    await pass(1_000);
    expect(JSON.parse(storage.items()[nameOf('a', trip(1))])).toEqual({
      key: trip(1), data: { city: 'Rome' }, updatedAt: loaded,
    });

    jest.setSystemTime(loaded + 90 * 86_400_000);
    const second = run();
    expect(second.copy.openFor()).toBeUndefined();
    await second.copy.open('a');

    expect(second.copy.openFor()).toBe('a');
    expect(second.queries.getQueryData(trip(1))).toEqual({ city: 'Rome' });
    expect(second.queries.getQueryState(trip(1))?.dataUpdatedAt).toBe(loaded);
  });

  test('saving is off until save()', async () => {
    const { queries, copy } = run();
    await copy.open('user/1');
    queries.setQueryData(trip(1), 1);
    await pass(5_000);
    expect(storage.writes()).toEqual([]);

    copy.save('user/1');
    queries.setQueryData(trip(2), 2);
    await pass(1_000);

    expect(storage.writes()).toEqual([nameOf('user%2F1', trip(2))]);
  });

  test('what the copy put in the cache is not saved again', async () => {
    put('a', trip(1), 1);

    await start();
    await pass(5_000);

    expect(storage.writes()).toEqual([]);
  });

  test('stop writes what was scheduled', async () => {
    const { queries, copy } = await start();
    await pass(1_000);
    queries.setQueryData(trip(1), 1);
    await pass(1);

    await copy.stop();
    expect(dataOf(nameOf('a', trip(1)))).toBe(1);

    queries.setQueryData(trip(1), 2);
    await pass(5_000);
    expect(storage.writes()).toHaveLength(1);
    expect(copy.openFor()).toBe('a');
  });

  test('stop waits for a write, and saving goes on after the next save()', async () => {
    const { queries, copy } = await start();
    const letGo = storage.holdWrites();
    queries.setQueryData(trip(1), 1);
    const stopped = watch(copy.stop());
    await pass(5_000);
    expect(stopped.settled).toBe(false);
    await letGo();
    expect(stopped.settled).toBe(true);

    copy.save('a');
    queries.setQueryData(trip(1), 2);
    await pass(1_000);

    expect(dataOf(nameOf('a', trip(1)))).toBe(2);
  });
});

describe('K12', () => {
  test('a failed refresh', async () => {
    const { queries } = await start();
    queries.setQueryData(trip(1), 1);
    await pass(1_000);
    const before = storage.items();

    await expect(queries.fetchQuery({
      queryKey: trip(1), staleTime: 0, queryFn: () => Promise.reject(new Error('no')),
    })).rejects.toThrow('no');
    await pass(5_000);

    expect(queries.getQueryState(trip(1))?.status).toBe('error');
    expect(storage.items()).toEqual(before);
    expect(storage.writes()).toHaveLength(1);
  });

  test('an unknown query and an extra field', async () => {
    put('a', ['gone', { page: 1 }], 'old');
    storage.put(nameOf('a', trip(1)), JSON.stringify({ key: trip(1), data: { n: 1, more: 2 }, updatedAt: 1, by: 'v2' }));
    const before = storage.items();

    const { queries } = await start();

    expect(queries.getQueryData(['gone', { page: 1 }])).toBe('old');
    expect(queries.getQueryData(trip(1))).toEqual({ n: 1, more: 2 });
    expect(storage.items()).toEqual(before);
  });
});

test('K3 a mutation', async () => {
  const { queries } = await start();

  await queries.getMutationCache().build(queries, { mutationFn: async () => 1 }).execute(undefined);
  await pass(5_000);

  expect(storage.writes()).toEqual([]);
});

describe('Save every', () => {
  test('one query that keeps changing', async () => {
    const { queries } = await start();
    const name = nameOf('a', trip(1));

    for (let n = 1; n <= 10; n += 1) {
      queries.setQueryData(trip(1), n);
      await pass(99);
    }
    expect(storage.writes()).toEqual([]);
    await pass(10);
    expect(storage.writes()).toEqual([name]);
    expect(dataOf(name)).toBe(10);

    await pass(1_000);
    queries.setQueryData(trip(1), 11);
    await pass(999);
    expect(storage.writes()).toEqual([name]);
    await pass(1);
    expect(storage.writes()).toEqual([name, name]);
    expect(dataOf(name)).toBe(11);
  });

  test('two queries', async () => {
    const { queries } = await start();

    queries.setQueryData(trip(1), 1);
    queries.setQueryData(trip(2), 2);
    await pass(5_000);

    expect(storage.writes()).toEqual([nameOf('a', trip(1)), nameOf('a', trip(2))]);
  });

  test('a query that was removed', async () => {
    const { queries } = await start();
    queries.setQueryData(trip(1), 1);
    await pass(1_000);

    queries.setQueryData(trip(1), 2);
    queries.removeQueries({ queryKey: trip(1) });
    await pass(5_000);

    expect(storage.writes()).toHaveLength(1);
    expect(saved()).toEqual([]);
  });
});

describe('a query the app removes or empties', () => {
  /** a run with two trips saved */
  async function startSaved() {
    const app = await start();
    app.queries.setQueryData(trip(1), 1);
    app.queries.setQueryData(trip(2), 2);
    await pass(1_000);
    expect(saved()).toEqual([nameOf('a', trip(1)), nameOf('a', trip(2))]);

    return app;
  }

  test.each<[string, (queries: ReturnType<typeof run>['queries']) => void]>([
    ['removed', (queries) => queries.removeQueries({ queryKey: trip(1) })],
    ['reset to no data', (queries) => void queries.resetQueries({ queryKey: trip(1) })],
  ])('%s: its item goes, and it does not come back', async (_, empty) => {
    const { queries } = await startSaved();

    empty(queries);
    await pass(1_000);
    expect(saved()).toEqual([nameOf('a', trip(2))]);

    const next = run();
    await next.copy.open('a');
    expect(next.queries.getQueryData(trip(1))).toBeUndefined();
    expect(next.queries.getQueryData(trip(2))).toBe(2);
  });

  test('removed and loaded again at once', async () => {
    const { queries } = await startSaved();

    queries.removeQueries({ queryKey: trip(1) });
    queries.setQueryData(trip(1), 3);
    await pass(1_000);

    expect(dataOf(nameOf('a', trip(1)))).toBe(3);
  });

  test('stop removes what was scheduled', async () => {
    const { queries, copy } = await startSaved();

    queries.removeQueries({ queryKey: trip(1) });
    await copy.stop();

    expect(saved()).toEqual([nameOf('a', trip(2))]);
  });

  test('with saving off, nothing is removed', async () => {
    const { queries, copy } = await startSaved();
    await copy.stop();

    queries.removeQueries({ queryKey: trip(1) });
    void queries.resetQueries({ queryKey: trip(2) });
    await pass(5_000);

    expect(saved()).toEqual([nameOf('a', trip(1)), nameOf('a', trip(2))]);
  });

  test('a removal that storage refuses', async () => {
    const { queries } = await startSaved();
    storage.refuse('remove');

    queries.removeQueries({ queryKey: trip(1) });
    await pass(1_000);
    queries.setQueryData(trip(2), 4);
    await pass(1_000);

    expect(saved()).toEqual([nameOf('a', trip(1)), nameOf('a', trip(2))]);
    expect(dataOf(nameOf('a', trip(2)))).toBe(4);
  });
});

describe('K13', () => {
  test('a save scheduled', async () => {
    const { queries, copy } = await start();
    storage.put('another library', 'x');
    queries.setQueryData(trip(1), 1);
    await pass(1_000);
    queries.setQueryData(trip(1), 2);

    await copy.clear();
    expect(queries.getQueryCache().getAll()).toEqual([]);
    expect(copy.openFor()).toBeUndefined();
    queries.setQueryData(trip(1), 3);
    await pass(5_000);

    expect(storage.items()).toEqual({ 'another library': 'x' });
  });

  test('a save being written', async () => {
    const { queries, copy } = await start();
    const letGo = storage.holdWrites();
    queries.setQueryData(trip(1), 1);
    await pass(1_000);

    const cleared = watch(copy.clear());
    await pass(5_000);
    expect(cleared.settled).toBe(false);
    expect(queries.getQueryData(trip(1))).toBe(1);
    await letGo();
    expect(cleared.settled).toBe(true);
    await pass(5_000);

    expect(storage.writes()).toHaveLength(1);
    expect(saved()).toEqual([]);
  });

  test.each(['read', 'write', 'removal'])('a %s that never settles', async (what) => {
    const { queries, copy } = await start();
    queries.setQueryData(trip(1), 1);
    if (what !== 'write') await pass(1_000);
    let letGo = async (): Promise<void> => {};
    if (what === 'read') letGo = storage.holdReads();
    if (what === 'write') letGo = storage.holdWrites();
    if (what === 'removal') jest.spyOn(asyncStorage.default, 'multiRemove').mockReturnValueOnce(new Promise(() => {}));
    await pass(1_000);

    const clearing = copy.clear();
    const cleared = watch(clearing);
    await pass(9_999);
    expect(cleared.settled).toBe(false);
    await pass(1);
    expect(cleared.settled).toBe(true);
    await expect(clearing).rejects.toBeDefined();
    expect(queries.getQueryData(trip(1))).toBe(1);

    await letGo();
    await pass(5_000);
    expect(queries.getQueryData(trip(1))).toBe(1);
    expect(copy.openFor()).toBe('a');
    expect(saved()).toEqual([nameOf('a', trip(1))]);
  });

  test('another subject', async () => {
    put('a', trip(1), 'of a');
    put('a%2Fb', trip(2), 'of a/b');
    put('b', trip(3), 'of b');
    storage.put('another library', 'x');

    const { queries } = await start('b');

    expect(queries.getQueryCache().getAll().map(({ state }) => state.data)).toEqual(['of b']);
    expect(Object.keys(storage.items())).toEqual([nameOf('b', trip(3)), 'another library']);
  });

  test('a subject that begins with this one', async () => {
    put('a%2Fb', trip(2), 'of a/b');

    const { queries } = await start('a');

    expect(queries.getQueryCache().getAll()).toEqual([]);
    expect(saved()).toEqual([]);
  });

  test('another subject, with a write of the first still on its way', async () => {
    const { queries, copy } = await start('a');
    const letGo = storage.holdWrites();
    queries.setQueryData(trip(1), 1);
    const stopped = copy.stop();
    queries.clear();

    const opened = copy.open('b');
    await pass(0);
    await letGo();
    await Promise.all([stopped, opened]);

    expect(storage.writes()).toHaveLength(1);
    expect(saved()).toEqual([]);
  });

  test('storage refuses the removal', async () => {
    const { queries, copy } = await start('a');
    queries.setQueryData(trip(1), 'of a');
    await pass(1_000);
    storage.refuse('remove');

    await expect(copy.clear()).rejects.toBeDefined();
    expect(queries.getQueryData(trip(1))).toBe('of a');
    expect(copy.openFor()).toBe('a');

    const next = run();
    await next.copy.open('b');
    expect(next.copy.openFor()).toBe('b');
    expect(next.queries.getQueryCache().getAll()).toEqual([]);
  });

  test.each<[string, () => Promise<void>]>([
    ['refuses', () => Promise.reject(new Error('refused'))],
    ['never answers', () => new Promise(() => {})],
  ])('storage %s the removal, just after the app removed a query', async (_, answer) => {
    const { queries, copy } = await start('a');
    queries.setQueryData(trip(1), 1);
    queries.setQueryData(trip(2), 2);
    await pass(1_000);
    queries.removeQueries({ queryKey: trip(1) });
    queries.setQueryData(trip(2), 3);
    jest.spyOn(asyncStorage.default, 'multiRemove').mockImplementationOnce(answer);

    const clearing = copy.clear();
    const cleared = watch(clearing);
    await pass(0);
    await pass(10_000);
    expect(cleared.settled).toBe(true);
    await expect(clearing).rejects.toBeDefined();
    expect(queries.getQueryData(trip(2))).toBe(3);

    expect(saved()).toEqual([nameOf('a', trip(2))]);
    expect(dataOf(nameOf('a', trip(2)))).toBe(3);
    const next = run();
    await next.copy.open('a');
    expect(next.queries.getQueryData(trip(1))).toBeUndefined();
    expect(next.queries.getQueryData(trip(2))).toBe(3);
  });
});

describe('K14', () => {
  test('many and large', async () => {
    const large = 'x'.repeat(6_000_000);
    for (let n = 1; n <= 200; n += 1) put('a', trip(n), n);
    put('a', ['large'], large);

    const { queries } = await start();
    expect(queries.getQueryCache().getAll()).toHaveLength(201);
    expect(queries.getQueryData(trip(200))).toBe(200);
    expect(queries.getQueryData(['large']) === large).toBe(true);

    queries.setQueryData(trip(7), 'new');
    await pass(5_000);
    expect(storage.writes()).toEqual([nameOf('a', trip(7))]);
  });

  test.each(['{', 'null', '{"data":1,"updatedAt":1}', '{"key":["trip",1],"updatedAt":1}', '{"key":["trip",1],"data":1}'])(
    'an item that does not parse: %s',
    async (text) => {
      storage.put(nameOf('a', trip(1)), text);
      put('a', trip(2), null);

      const { queries } = await start();

      expect(queries.getQueryCache().getAll().map(({ queryKey }) => queryKey)).toEqual([trip(2)]);
      expect(queries.getQueryData(trip(2))).toBeNull();
      expect(saved()).toEqual([nameOf('a', trip(2))]);
    },
  );

  test('a full disk', async () => {
    const { queries } = await start();
    const name = nameOf('a', trip(1));
    queries.setQueryData(trip(1), 1);
    await pass(1_000);

    storage.refuse('write');
    queries.setQueryData(trip(1), 2);
    await pass(5_000);
    expect(queries.getQueryData(trip(1))).toBe(2);
    expect(dataOf(name)).toBe(1);

    storage.refuse(undefined);
    queries.setQueryData(trip(1), 3);
    await pass(1_000);
    expect(dataOf(name)).toBe(3);
  });

  test('data that JSON cannot hold', async () => {
    const { queries, copy } = await start();

    queries.setQueryData(trip(1), 1n);
    queries.setQueryData(trip(2), 2);
    await copy.stop();

    expect(saved()).toEqual([nameOf('a', trip(2))]);
  });

  test('a read that fails', async () => {
    put('a', trip(1), 1);
    put('b', trip(2), 2);
    const before = storage.items();
    storage.refuse('read');

    const first = run();
    await first.copy.open('a');
    expect(first.copy.openFor()).toBe('a');
    expect(first.queries.getQueryCache().getAll()).toEqual([]);
    expect(storage.items()).toEqual(before);

    storage.refuse(undefined);
    const second = run();
    await second.copy.open('a');
    expect(second.queries.getQueryData(trip(1))).toBe(1);
  });

  test('a read of one item that fails', async () => {
    put('a', trip(1), 1);
    put('a', trip(2), 2);
    const second = storage.items()[nameOf('a', trip(2))];
    jest.spyOn(asyncStorage.default, 'getItem')
      .mockRejectedValueOnce(new Error('no'))
      .mockReturnValueOnce(new Promise((resolve) => {
        setTimeout(() => resolve(second), 1_000);
      }));
    const { queries, copy } = run();

    const opened = copy.open('a');
    await pass(0);
    await pass(1_000);
    await opened;

    expect(queries.getQueryCache().getAll().map(({ state }) => state.data)).toEqual([2]);
    expect(saved()).toHaveLength(2);
  });

  test('a read that never settles', async () => {
    put('a', trip(1), 1);
    put('b', trip(2), 2);
    const before = storage.items();
    const letGo = storage.holdReads();
    const { queries, copy } = run();

    const opened = watch(copy.open('a'));
    await pass(9_999);
    expect(opened.settled).toBe(false);
    await pass(1);
    expect(opened.settled).toBe(true);
    expect(copy.openFor()).toBe('a');

    await letGo();
    await pass(5_000);
    expect(queries.getQueryCache().getAll()).toEqual([]);
    expect(storage.items()).toEqual(before);
  });

  test('a read of one item that never settles', async () => {
    put('a', trip(1), 1);
    put('a', trip(2), 2);
    let answer = (_: string): void => {};
    jest.spyOn(asyncStorage.default, 'getItem').mockReturnValueOnce(new Promise((resolve) => {
      answer = resolve;
    }));
    const { queries, copy } = run();

    const opened = watch(copy.open('a'));
    await pass(0);
    expect(opened.settled).toBe(false);
    await pass(10_000);
    expect(opened.settled).toBe(true);
    answer('{');
    await pass(5_000);

    expect(queries.getQueryCache().getAll().map(({ state }) => state.data)).toEqual([2]);
    expect(saved()).toHaveLength(2);
  });
});
