import type { UseInfiniteQueryResult } from '@tanstack/react-query';
import { useId, type JSX } from 'react';

import { ApiError, useAuth, useConnection } from '../client';
import { Banner, Button, ErrorState, Stack } from '../ui';
import { useWakingWhile, wakingRest, wakingWord } from './waking';

/**
 * The end of a paged list, as a `FlatList`'s footer or the last thing under the rows: it asks for the next page, one a
 * press. Nothing is drawn after the last page.
 */
export function LoadMore({ query }: { query: UseInfiniteQueryResult<unknown, Error> }): JSX.Element | null {
  const isSignedOut = useAuth().status === 'signedOut';
  const { online } = useConnection();
  // all read here, whatever is drawn: a query tells of a change only in what was read of it
  const { error, hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage } = query;
  // signed in, a page whose session ended is not one that failed: the session is being taken away, and the wait goes on
  const hasEnded = isFetchNextPageError && error instanceof ApiError && error.kind === 'ended';
  const isLoading = (isFetchingNextPage || hasEnded) && online && !isSignedOut;
  const waking = useWakingWhile(isFetchingNextPage && isLoading);
  // the two buttons that take each other's place share it, so that focus passes between them
  const id = useId();

  if (!hasNextPage) return null;

  const label = 'Load more';
  const more = (): void => void fetchNextPage();
  const button = (): JSX.Element => {
    if (isSignedOut) return <Button id={id} label={label} onPress={more} disabled disabledReason="Sign in to load more." />;
    if (!online) {
      return <Button id={id} label={label} onPress={more} disabled disabledReason="Loading more needs a connection." />;
    }
    if (isLoading) return <Button id={id} label={label} onPress={more} busy busyLabel="Loading…" />;

    return <Button id={id} label={label} onPress={more} />;
  };
  if (isFetchNextPageError && !isLoading && online && !isSignedOut) {
    return <ErrorState message="Couldn't load more." action={{ label: 'Try again', onPress: more }} actionId={id} />;
  }

  return (
    <Stack>
      {button()}
      {waking && <Banner word={wakingWord} message={wakingRest} />}
    </Stack>
  );
}
