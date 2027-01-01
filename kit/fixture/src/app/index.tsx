import { DataView, ListRow, LoadMore, Screen, unwrap, useInfiniteQuery } from '@simplegoapp/kit';
import type { JSX } from 'react';
import { FlatList } from 'react-native';

import { client } from '../client';

/** This repository's sample orders, 20 to a page. They have no owner, so the list is not a shape to copy. */
export default function Orders(): JSX.Element {
  const query = useInfiniteQuery({
    queryKey: ['orders'],
    // the layout mounts this screen only where there is a client
    queryFn: async ({ pageParam, signal }) =>
      unwrap(await client!.api.GET('/orders', { params: { query: { limit: 20, cursor: pageParam } }, signal })),
    initialPageParam: undefined as string | undefined,
    // the server ends the list with an empty cursor
    getNextPageParam: ({ next_cursor }) => next_cursor || undefined,
  });

  return (
    <Screen title="Orders" scroll={false}>
      <DataView
        query={query}
        loading="Loading orders…"
        error="Couldn't load your orders."
        empty={{ when: ({ pages }) => pages.every(({ items }) => items.length === 0), message: 'No orders yet.' }}
      >
        {({ pages }) => (
          <FlatList
            data={pages.flatMap(({ items }) => items)}
            keyExtractor={({ id }) => id}
            keyboardShouldPersistTaps="handled"
            renderItem={({ item }) => (
              <ListRow title={item.sku} detail={`${item.quantity} · ${item.status}`} onPress={() => {}} />
            )}
            ListFooterComponent={<LoadMore query={query} />}
          />
        )}
      </DataView>
    </Screen>
  );
}
