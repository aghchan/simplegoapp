import AsyncStorage from '@react-native-async-storage/async-storage';
import type { QueryClient, QueryKey } from '@tanstack/react-query';

import { openLimit, saveEvery } from './limits';

/** The phone's copy of the query cache: one item for each query, with its subject in the item's name. */
export type SavedCopy = {
  /** puts the subject's items in the cache and removes every other subject's; it ends within `openLimit` and never rejects */
  open(subject: string): Promise<void>;
  /** whose copy is open */
  openFor(): string | undefined;
  /** from now on, what loads or changes is saved as the subject's, and a query removed or reset to no data loses its item */
  save(subject: string): void;
  /** saving is off, and ends once what was scheduled is written */
  stop(): Promise<void>;
  /**
   * removes every item and empties the cache; when storage refuses, or takes longer than `openLimit`, it rejects with the
   * cache as it was, and what was scheduled is written
   */
  clear(): Promise<void>;
};

type Saved = { key: QueryKey; data: unknown; updatedAt: number };

const prefix = 'sga.cache/';
// encoded, so that the subject `a` never matches the items of `a/b`
const prefixOf = (subject: string): string => `${prefix}${encodeURIComponent(subject)}/`;

const savedNames = async (): Promise<string[]> =>
  (await AsyncStorage.getAllKeys()).filter((name) => name.startsWith(prefix));

/** for a removal that the next opening can make as well */
const tryToRemove = (names: string[]): Promise<void> => AsyncStorage.multiRemove(names).catch(() => {});

function parse(text: string): Saved | undefined {
  try {
    const { key, data, updatedAt } = JSON.parse(text) as Partial<Saved>;

    return Array.isArray(key) && data !== undefined && typeof updatedAt === 'number' ? { key, data, updatedAt } : undefined;
  } catch {
    return undefined;
  }
}

/** Gives storage `openLimit`, and tells whether `work` ended in it. What is late asks `isOver`, and changes nothing more. */
async function within(work: (isOver: () => boolean) => Promise<void>): Promise<boolean> {
  let over = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const limit = new Promise<false>((resolve) => {
    timer = setTimeout(() => resolve(false), openLimit);
  });
  try {
    return await Promise.race([work(() => over).then(() => true), limit]);
  } finally {
    clearTimeout(timer);
    over = true;
  }
}

export function createSavedCopy(queries: QueryClient): SavedCopy {
  const cache = queries.getQueryCache();
  /** the queries that changed since their last write, by hash */
  const scheduled = new Map<string, { timer: ReturnType<typeof setTimeout>; write: () => void }>();
  const writing = new Set<Promise<void>>();
  let opened: string | undefined;
  let stopListening = (): void => {};

  const put = async (subject: string, hash: string): Promise<void> => {
    const query = cache.get(hash);
    const name = prefixOf(subject) + hash;
    // the app removed the query, or reset it to nothing: left in storage, it would be back at the next start
    if (query?.state.data === undefined) return tryToRemove([name]);
    const { data, dataUpdatedAt: updatedAt } = query.state;
    try {
      await AsyncStorage.setItem(
        name,
        JSON.stringify({ key: query.queryKey, data, updatedAt } satisfies Saved),
      );
    } catch {
      // the item before it stays, and the query's next change tries again
    }
  };

  const schedule = (subject: string, hash: string): void => {
    if (scheduled.has(hash)) return;
    const write = (): void => {
      scheduled.delete(hash);
      const written = put(subject, hash).finally(() => writing.delete(written));
      writing.add(written);
    };
    scheduled.set(hash, { timer: setTimeout(write, saveEvery), write });
  };

  /** turns saving off, and hands over the writes that were scheduled */
  const halt = (): (() => void)[] => {
    stopListening();
    const left = [...scheduled.values()];
    scheduled.clear();
    left.forEach(({ timer }) => clearTimeout(timer));

    return left.map(({ write }) => write);
  };

  const stop = async (): Promise<void> => {
    halt().forEach((write) => write());
    await Promise.all(writing);
  };

  const fill = async (subject: string, isOver: () => boolean): Promise<void> => {
    // a write still on its way would land after the removal
    await stop();
    const names = await savedNames();
    if (isOver()) return;

    const own = prefixOf(subject);
    await tryToRemove(names.filter((name) => !name.startsWith(own)));
    // one read for each, so that one that fails or never ends takes no other with it
    await Promise.allSettled(names.filter((name) => name.startsWith(own)).map(async (name) => {
      const text = await AsyncStorage.getItem(name);
      if (isOver() || text === null) return;
      const item = parse(text);
      if (item) queries.setQueryData(item.key, item.data, { updatedAt: item.updatedAt });
      else await tryToRemove([name]);
    }));
  };

  return {
    open: async (subject) => {
      opened = undefined;
      // what storage did not give in time, or refused, is skipped for this run
      await within((isOver) => fill(subject, isOver)).catch(() => {});
      opened = subject;
    },
    openFor: () => opened,
    save: (subject) => {
      stopListening();
      stopListening = cache.subscribe((event) => {
        const { query } = event;
        const loaded = event.type === 'updated' && event.action.type === 'success';
        // `setState` is what a reset does; a query that is only loading, or that failed, has lost nothing
        const emptied = event.type === 'removed'
          || (event.type === 'updated' && event.action.type === 'setState' && query.state.data === undefined);
        if (loaded || emptied) schedule(subject, query.queryHash);
      });
    },
    stop,
    clear: async () => {
      const left = halt();
      try {
        const cleared = await within(async (isOver) => {
          await Promise.all(writing);
          if (isOver()) return;
          const names = await savedNames();
          if (!isOver()) await AsyncStorage.multiRemove(names);
        });
        if (!cleared) throw new Error('storage did not answer in time');
      } catch (error) {
        // the copy stays, so it is still owed what was scheduled: a removal dropped here would be back at the next start
        left.forEach((write) => write());
        throw error;
      }
      queries.clear();
      opened = undefined;
    },
  };
}
