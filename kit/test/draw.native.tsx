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

type Host = { props: Record<string, any>; children: (Host | string)[] };

const parts = (host: Host): Host[] =>
  host.children.flatMap((child) => (typeof child === 'string' ? [] : [child, ...parts(child)]));

/** react-native-svg holds a colour as the number 0xAARRGGBB, on the group inside the svg */
function strokeOf(host: Host): string | undefined {
  const payload = parts(host).map(({ props }) => props.stroke?.payload).find((found) => found !== undefined);

  return payload === undefined ? undefined : `#${(payload & 0xffffff).toString(16).padStart(6, '0')}`.toUpperCase();
}

const textsOf = (host: Host): string =>
  [host.props.value ?? '', ...host.children.map((child) => (typeof child === 'string' ? child : textsOf(child)))].join(' ');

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
    stroke: (id, index = 0) => strokeOf(node(id, index) as Host),
    placeholder: (id, index = 0) => node(id, index).props.placeholderTextColor ?? readStyle(node(id, index).props.style, 'color'),
    inside: (id, index = 0) =>
      parts(node(id, index) as Host).map(({ props }) => props.testID).filter((part) => part !== undefined),
    focusable: (id, index = 0) => {
      const { accessibilityState, editable } = node(id, index).props;

      return !accessibilityState?.disabled && editable !== false;
    },
    semantics: (id, index = 0) => {
      const drawn = node(id, index);
      const { role, accessibilityRole = role, accessibilityLabel } = drawn.props;

      return {
        role: accessibilityRole === 'header' ? 'heading' : accessibilityRole,
        name: accessibilityLabel,
        hidden: isHiddenFromAccessibility(drawn),
      };
    },
    page: () => textsOf(screen.container as Host),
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
