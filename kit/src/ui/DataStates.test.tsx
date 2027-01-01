import type { ReactElement } from 'react';

import { draw } from '../../test/draw';
import { EmptyState, ErrorState, LoadingState, tokens, UIProvider } from '.';

const { color, radius, size, type, weight } = tokens.light;
const onPress = jest.fn();
const retry = { label: 'Try again', onPress };
const drawState = (element: ReactElement) => draw(<UIProvider appName="App">{element}</UIProvider>);

beforeEach(() => onPress.mockReset());

test.each([
  ['EmptyState', <EmptyState message="No trips yet." action={retry} />],
  ['ErrorState', <ErrorState message="Couldn't load your trips." action={retry} />],
])('C15 actions: %s', async (_, element) => {
  const drawn = await drawState(element);

  await drawn.press('Button.fill');

  expect(onPress.mock.calls).toEqual([[]]);
  expect(drawn.text('Button.label')).toBe('Try again');
  // the look of a secondary one
  expect(['backgroundColor', 'borderColor'].map((name) => drawn.style('Button.fill', name))).toEqual([color.surface, color.border]);
});

test('C15 actions: an EmptyState can have none, and an ErrorState cannot', async () => {
  const drawn = await drawState(<EmptyState message="No trips yet." />);

  expect(drawn.count('Button.fill')).toBe(0);
  // @ts-expect-error an error always offers a next step
  expect(<ErrorState message="Couldn't load your trips." />).toBeTruthy();
});

const looks: [part: string, element: ReactElement, words: string, colour: string, order: string[]][] = [
  [
    'EmptyState.message', <EmptyState message="No trips yet." action={retry} />, 'No trips yet.', color.muted,
    ['EmptyState.message', 'Button.root'],
  ],
  [
    'ErrorState.message', <ErrorState message="Couldn't load your trips." action={retry} />, "Couldn't load your trips.", color.text,
    ['ErrorState.icon', 'ErrorState.message', 'Button.root'],
  ],
  [
    'LoadingState.label', <LoadingState label="Loading trips…" rows={1} />, 'Loading trips…', color.muted,
    ['LoadingState.label', 'LoadingState.block'],
  ],
];

test.each(looks)('C15 look: %s', async (part, element, words, colour, order) => {
  const drawn = await drawState(element);

  expect(drawn.text(part)).toBe(words);
  expect(['fontSize', 'lineHeight', 'fontWeight', 'color'].map((name) => drawn.style(part, name)))
    .toEqual([type.body.fontSize, type.body.lineHeight, weight.regular, colour]);
  expect(['flexDirection', 'gap'].map((name) => drawn.style('Stack', name))).toEqual(['column', 16]);
  expect(drawn.inside('Stack').filter((id) => order.includes(id))).toEqual(order);
});

test('C15 look: the icon of an error', async () => {
  const drawn = await drawState(<ErrorState message="Couldn't load your trips." action={retry} />);

  expect(drawn.stroke('ErrorState.icon')).toBe(color.danger);
  expect(drawn.semantics('ErrorState.icon').hidden).toBe(true);
});

test.each([[undefined, 3], [0, 1], [50, 10], [5, 5]])('C15 blocks: %s rows', async (rows, count) => {
  const drawn = await drawState(<LoadingState label="Loading trips…" rows={rows} />);

  expect(drawn.count('LoadingState.block')).toBe(count);
  for (let index = 0; index < count; index += 1) {
    expect(['height', 'backgroundColor', 'borderRadius'].map((name) => drawn.style('LoadingState.block', name, index)))
      .toEqual([size.target, color.surfaceHover, radius]);
  }
  expect(drawn.inside('Stack', 1)).toEqual(Array(count).fill('LoadingState.block'));
  expect(drawn.style('Stack', 'gap', 1)).toBe(8);
});
