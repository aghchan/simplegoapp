import type { JSX } from 'react';

import { Screen, Text } from '../ui';

/** What an app's `+not-found` route draws. Nothing failed and nothing can be retried, so it is no `ErrorState`. */
export function NotFoundScreen(): JSX.Element {
  return <Screen title="Not found" back={{ href: '/' }}><Text>{"There's nothing at this address."}</Text></Screen>;
}
