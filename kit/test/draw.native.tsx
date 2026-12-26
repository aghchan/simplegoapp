import { fireEvent, isHiddenFromAccessibility, render, screen } from '@testing-library/react-native';
import type { ReactElement } from 'react';
import { StyleSheet, type ViewStyle } from 'react-native';

import type { Drawn } from './drawn';

const wider: Record<string, string[]> = {
  marginTop: ['marginVertical', 'margin'], marginBottom: ['marginVertical', 'margin'],
  marginLeft: ['marginHorizontal', 'margin'], marginRight: ['marginHorizontal', 'margin'],
  paddingTop: ['paddingVertical', 'padding'], paddingBottom: ['paddingVertical', 'padding'],
  paddingLeft: ['paddingHorizontal', 'padding'], paddingRight: ['paddingHorizontal', 'padding'],
};

function readStyle(style: unknown, name: string): string | number | undefined {
  const flat = (StyleSheet.flatten(style as ViewStyle) ?? {}) as Record<string, string | number>;

  return [name, ...(wider[name] ?? [])].map((key) => flat[key]).find((found) => found !== undefined);
}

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
    style: (id, name, index = 0) => readStyle(node(id, index).props.style, name),
    contentStyle: (id, name, index = 0) => readStyle(node(id, index).props.contentContainerStyle, name),
    semantics: (id, index = 0) => {
      const drawn = node(id, index);
      const { role, accessibilityRole = role, accessibilityLabel } = drawn.props;

      return {
        role: accessibilityRole === 'header' ? 'heading' : accessibilityRole,
        name: accessibilityLabel,
        hidden: isHiddenFromAccessibility(drawn),
      };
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
