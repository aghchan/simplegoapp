import { AppRoot, ScreenError } from '@simplegoapp/kit';
import type { JSX } from 'react';

import { client } from '../client';

export { RootError as ErrorBoundary } from '@simplegoapp/kit';

export const unstable_settings = { screenErrorBoundary: ScreenError };

const links = [{ href: '/', label: 'Orders' }, { href: '/account', label: 'Account' }];

export default function Layout(): JSX.Element {
  return <AppRoot client={client} links={links} />;
}
