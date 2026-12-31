import 'expo-router/build/testing-library/mocks';

import { ExpoRoot } from 'expo-router/build/ExpoRoot';
import { inMemoryContext } from 'expo-router/build/testing-library/context-stubs';
import type { ComponentType } from 'react';

import { draw } from './draw';
import type { Drawn } from './drawn';

/** the whole app at an address; `renderRouter` of expo-router would leave the test with fake timers */
export function drawApp(routes: Record<string, ComponentType>, start: string): Promise<Drawn> {
  return draw(<ExpoRoot context={inMemoryContext(routes)} location={start} />);
}
