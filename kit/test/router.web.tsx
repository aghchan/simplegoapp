import { act, render, type RenderResult } from '@testing-library/react';
import { ExpoRoot } from 'expo-router/build/ExpoRoot';
import { inMemoryContext } from 'expo-router/build/testing-library/context-stubs';
import type { ComponentType } from 'react';

import { draw } from './draw';
import type { Drawn } from './drawn';

export async function renderApp(routes: Record<string, ComponentType>, start: string): Promise<RenderResult> {
  window.history.replaceState(null, '', start);
  let result: RenderResult | undefined;
  await act(async () => {
    result = render(<ExpoRoot context={inMemoryContext(routes)} location={start} />);
  });
  return result!;
}

/** the whole app at an address, for a test that runs under both presets */
export function drawApp(routes: Record<string, ComponentType>, start: string): Promise<Drawn> {
  window.history.replaceState(null, '', start);

  return draw(<ExpoRoot context={inMemoryContext(routes)} location={start} />);
}
