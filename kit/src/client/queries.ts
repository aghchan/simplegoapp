import { QueryClient } from '@tanstack/react-query';
import { Platform } from 'react-native';

import { ApiError } from './error';
import { freshFor, retryAfterFailures } from './limits';

const passing = [429, 502, 503, 504];

const mayPass = (error: unknown): boolean =>
  error instanceof ApiError && (error.kind === 'network' || passing.includes(error.status ?? 0));

/** The app's one `QueryClient`. */
export function createQueries(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: freshFor,
        // dropping a query on the phone would drop its saved copy; the web keeps the library's own five minutes
        gcTime: Platform.OS === 'web' ? undefined : Infinity,
        retry: (failures, error) => failures < retryAfterFailures.length && mayPass(error),
        retryDelay: (failures, error) => {
          // the library asks before it knows whether it retries, so this can be any error
          const retryAfter = error instanceof ApiError ? error.retryAfter : undefined;

          return retryAfter === undefined ? retryAfterFailures[failures] : retryAfter * 1_000;
        },
      },
      // a write with no network fails at once, where the library would send it later, unseen
      mutations: { retry: false, networkMode: 'always' },
    },
  });
}
