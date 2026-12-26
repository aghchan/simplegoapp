import { Stack } from 'expo-router';
import type { ComponentType, ReactElement } from 'react';

import { UIProvider } from '../src/ui';
import type { Drawn } from './drawn';
import { drawApp } from './router';

/** a root layout as an app writes it: the provider, a Header if there is one, and the screens */
export const layout = (header?: ReactElement): ComponentType => () => (
  <UIProvider appName="Fixture">
    {header}
    <Stack screenOptions={{ headerShown: false }} />
  </UIProvider>
);

/** one screen, which needs a router around it to know when it has focus */
export const drawScreen = (screen: ReactElement, header?: ReactElement): Promise<Drawn> =>
  drawApp({ _layout: layout(header), index: () => screen }, '/');
