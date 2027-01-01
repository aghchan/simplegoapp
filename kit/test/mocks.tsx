import type * as Constants from 'expo-constants';
import type { ReactNode } from 'react';
import type * as SafeArea from 'react-native-safe-area-context';

import { useDevice } from './device';

export const insets = { top: 0, right: 0, bottom: 0, left: 0 };

export function setInsets(next: Partial<typeof insets>): void {
  Object.assign(insets, { top: 0, right: 0, bottom: 0, left: 0 }, next);
}

export const colorScheme = { __esModule: true, default: () => useDevice().scheme };

export const windowDimensions = {
  __esModule: true,
  default: () => {
    const { width, height } = useDevice();

    return { width, height, scale: 1, fontScale: 1 };
  },
};

export function safeArea(): object {
  const actual = jest.requireActual<typeof SafeArea>('react-native-safe-area-context');
  const frame = { x: 0, y: 0, width: 320, height: 640 };

  return {
    ...actual,
    useSafeAreaInsets: () => ({ ...insets }),
    SafeAreaProvider: ({ children }: { children?: ReactNode }) => (
      <actual.SafeAreaProvider initialMetrics={{ insets: { ...insets }, frame }}>{children}</actual.SafeAreaProvider>
    ),
  };
}

/** of `app.json`: the name, which the kit reads, and the version, which must change nothing */
export const appConfig: { name?: string; version?: string } = {};

export function setAppConfig(next: typeof appConfig): void {
  Object.assign(appConfig, { name: undefined, version: undefined }, next);
}

export function constants(): object {
  const actual = jest.requireActual<typeof Constants>('expo-constants');

  return { ...actual, __esModule: true, default: Object.create(actual.default, { expoConfig: { get: () => appConfig } }) };
}
