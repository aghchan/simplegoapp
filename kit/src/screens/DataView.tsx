import type { UseInfiniteQueryResult, UseQueryResult } from '@tanstack/react-query';
import { Component, type ComponentProps, type JSX, type ReactNode } from 'react';

import { ApiError, useAuth, useConnection } from '../client';
import { Banner, EmptyState, ErrorState, LoadingState } from '../ui';
import type { Action } from '../ui/types';
import { useOpenSignIn } from './openSignIn';
import { useWakingWhile, wakingLine } from './waking';

type ContentProps<T> = {
  /** what stands in the data's place when `when` says that there is nothing in it */
  empty?: { when: (data: T) => boolean; message: string; action?: Action };
  children: (data: T) => ReactNode;
};

type DataViewProps<T> = ContentProps<T> & {
  /** the result of one `useQuery` or `useInfiniteQuery`, never one that is switched off */
  query: UseQueryResult<T, Error> | UseInfiniteQueryResult<T, Error>;
  /** such as "Loading trips…" */
  loading: string;
  /** such as "Couldn't load your trips." */
  error: string;
  /** what a `404` says */
  missing?: string;
};

const undrawable = "This can't be shown right now.";
const offline = "You're offline, and this hasn't been loaded yet. It will load when you're back online.";

/** The library keeps a further page's error while the whole list refreshes next, and calls it the refresh's own by then. */
const pageErrors = new WeakSet<Error>();

/** How a screen draws what it fetched: the data, and every state that stands before it, in its place or over it. */
export function DataView<T>({
  query, loading, error: failure, missing = "This doesn't exist any more.", empty, children,
}: DataViewProps<T>): JSX.Element {
  const isSignedOut = useAuth().status === 'signedOut';
  const { online } = useConnection();
  const openSignIn = useOpenSignIn();
  // all read here, whatever is drawn: a query tells of a change only in what was read of it
  const { data, dataUpdatedAt, error, isError, isFetching, isPlaceholderData, isRefetchError, refetch } = query;
  const { isFetchNextPageError = false, isFetchingNextPage = false } = query as Partial<UseInfiniteQueryResult>;
  const waking = useWakingWhile(isFetching);

  if (error instanceof Error && isFetchNextPageError && !isFetching) pageErrors.add(error);
  const isPageError = isFetchNextPageError || (error instanceof Error && pageErrors.has(error));

  // a request that ended with its session says nothing of the one the person is in now
  const hasEnded = error instanceof ApiError && error.kind === 'ended';
  const failedToRefresh = isRefetchError && !isPageError && !hasEnded;

  const signIn: Action = { label: 'Sign in', onPress: openSignIn };
  const tryAgain: Action = { label: 'Try again', onPress: () => void refetch() };
  const waitingLabel = waking ? wakingLine : loading;
  // a new one for each label, since it is announced when it appears
  const waiting = <LoadingState key={waitingLabel} label={waitingLabel} />;

  if (error instanceof ApiError && error.status === 404 && !isPageError) {
    if (!online) return <EmptyState message={missing} />;

    return isFetching ? waiting : <ErrorState message={missing} action={tryAgain} />;
  }

  // placeholder data was never loaded: it is drawn where the plain loading line would be, and is no data for any other row
  const forLoading = isPlaceholderData && !isSignedOut && online && !waking;
  if (data === undefined || (isPlaceholderData && !forLoading)) {
    if (isSignedOut) {
      return online
        ? <EmptyState message="Sign in to see this." action={signIn} />
        : <EmptyState message="This isn't saved on this phone." />;
    }
    if (!online) return <EmptyState message={offline} />;

    // signed in, a session that ended is being taken away, as a sign-out's is while the phone is cleared: the wait goes on
    return isError && !isFetching && !hasEnded ? <ErrorState message={failure} action={tryAgain} /> : waiting;
  }

  const inItsPlace = (): JSX.Element => {
    if (!online) return <EmptyState message={undrawable} />;
    if (isSignedOut) return <EmptyState message={undrawable} action={signIn} />;

    return isFetching ? waiting : <ErrorState message={undrawable} action={tryAgain} />;
  };
  const over = (): ComponentProps<typeof Banner> | undefined => {
    const time = timeOf(dataUpdatedAt);
    const loaded = `Showing what was loaded at ${time}.`;
    if (isSignedOut) {
      return { word: 'Signed out.', message: `Showing what was saved at ${time}.`, action: online ? signIn : undefined };
    }
    if (!online) return { word: 'Offline.', message: loaded };
    if (failedToRefresh) {
      const word = "Couldn't refresh.";
      if (!isFetching) return { word, message: loaded, action: tryAgain };

      return { word, message: waking ? 'Trying again… The server may be waking up.' : 'Trying again…' };
    }
    if (isFetching && !isFetchingNextPage && waking) {
      return { word: 'Refreshing.', message: `${loaded} The server may be waking up.` };
    }

    return undefined;
  };
  const banner = isPlaceholderData ? undefined : over();

  return (
    <Boundary loadedAt={dataUpdatedAt} fallback={inItsPlace()}>
      {banner && <Banner word={banner.word} message={banner.message} action={banner.action} />}
      <Content data={data} empty={empty}>{children}</Content>
    </Boundary>
  );
}

/** the time alone for today, and the date with it for any other day */
function timeOf(loadedAt: number): string {
  const isToday = new Date(loadedAt).toDateString() === new Date().toDateString();

  return new Intl.DateTimeFormat(undefined, { dateStyle: isToday ? undefined : 'medium', timeStyle: 'short' }).format(loadedAt);
}

/** It calls `when` and `children` itself, so that the boundary above it catches what either throws. */
function Content<T>({ data, empty, children }: ContentProps<T> & { data: T }): JSX.Element {
  if (empty?.when(data)) return <EmptyState message={empty.message} action={empty.action} />;

  return <>{children(data)}</>;
}

type BoundaryProps = { loadedAt: number; fallback: ReactNode; children: ReactNode };
type BoundaryState = { threw: boolean; at?: number };

/** Draws `fallback` once something in it threw, and its children again each time the data is loaded again. */
class Boundary extends Component<BoundaryProps, BoundaryState> {
  state: BoundaryState = { threw: false };

  static getDerivedStateFromError(): BoundaryState {
    // the props, which say what data this was, are not known here
    return { threw: true, at: undefined };
  }

  static getDerivedStateFromProps({ loadedAt }: BoundaryProps, { threw, at }: BoundaryState): BoundaryState | null {
    if (!threw || at === loadedAt) return null;

    return at === undefined ? { threw, at: loadedAt } : { threw: false, at: undefined };
  }

  render(): ReactNode {
    return this.state.threw ? this.props.fallback : this.props.children;
  }
}
