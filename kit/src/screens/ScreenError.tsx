import type { ErrorBoundaryProps } from 'expo-router';
import type { JSX } from 'react';

import { ErrorState, Screen, UIProvider } from '../ui';
import { appName } from './appName';
import { reloadFor } from './loader';

/** What stands in place of a screen that threw. The error's own text is never shown. */
export function ScreenError({ error, retry }: ErrorBoundaryProps): JSX.Element {
  const tryAgain = () => {
    if (!reloadFor(error)) void retry();
  };

  return (
    <Screen title="Something went wrong">
      <ErrorState message="This screen couldn't be shown." action={{ label: 'Try again', onPress: tryAgain }} />
    </Screen>
  );
}

/** The same for a root layout that threw, whose `UIProvider` and `Header` went with it. */
export function RootError({ error, retry }: ErrorBoundaryProps): JSX.Element {
  return <UIProvider appName={appName()}><ScreenError error={error} retry={retry} /></UIProvider>;
}
