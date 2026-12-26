import { fireEvent, render, screen } from '@testing-library/react-native';
import type { ReactElement } from 'react';
import { StyleSheet, type ViewStyle } from 'react-native';

import type { Drawn } from './drawn';

const wider: Record<string, string[]> = {
  paddingTop: ['paddingVertical', 'padding'], paddingBottom: ['paddingVertical', 'padding'],
  paddingLeft: ['paddingHorizontal', 'padding'], paddingRight: ['paddingHorizontal', 'padding'],
};

export async function draw(element: ReactElement): Promise<Drawn> {
  await render(element);
  const node = (id: string, index: number) => {
    const found = screen.queryAllByTestId(id, { includeHiddenElements: true })[index];
    if (!found) throw new Error(`no part ${id} at ${index}`);

    return found;
  };

  return {
    count: (id) => screen.queryAllByTestId(id, { includeHiddenElements: true }).length,
    text: (id, index = 0) => {
      const drawn = node(id, index);
      const read = (from: unknown): string =>
        typeof from === 'string' ? from : ((from as { children?: unknown[] }).children ?? []).map(read).join('');

      return read(drawn);
    },
    style: (id, name, index = 0) => {
      const flat = (StyleSheet.flatten(node(id, index).props.style as ViewStyle) ?? {}) as Record<string, string | number>;

      return [name, ...(wider[name] ?? [])].map((key) => flat[key]).find((found) => found !== undefined);
    },
    press: async (id, index = 0) => {
      await fireEvent.press(node(id, index));
    },
    update: async (next) => {
      await screen.rerender(next);
    },
    unmount: async () => {
      await screen.unmount();
    },
  };
}
