import { Platform } from 'react-native';

import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import { Heading, Text, tokens } from '.';

const { type } = tokens.light;

test.each(['caption', 'label', 'body', 'title'] as const)('C3 variants: %s', async (variant) => {
  const drawn = await draw(<Text variant={variant}>Copy</Text>);

  expect(drawn.text('Text')).toBe('Copy');
  expect({ fontSize: drawn.style('Text', 'fontSize'), lineHeight: drawn.style('Text', 'lineHeight') }).toEqual(type[variant]);
});

test('C3 variants: the defaults', async () => {
  const drawn = await draw(<Text>Copy</Text>);

  expect(['fontSize', 'lineHeight', 'fontWeight', 'color'].map((name) => drawn.style('Text', name)))
    .toEqual([16, 24, 400, tokens.light.color.text]);
});

test('C3 variants: weight and tone', async () => {
  setDevice({ scheme: 'dark' });
  const drawn = await draw(<Text weight="strong" tone="muted">Copy</Text>);

  expect(drawn.style('Text', 'fontWeight')).toBe(600);
  expect(drawn.style('Text', 'color')).toBe(tokens.dark.color.muted);
});

test('C3 no danger tone', () => {
  // @ts-expect-error an error is drawn by the part that reports it, which adds a word or an icon
  expect(<Text tone="danger">Copy</Text>).toBeTruthy();
});

test('C3 heading', async () => {
  const drawn = await draw(<Heading>Day 1</Heading>);

  expect(drawn.text('Heading')).toBe('Day 1');
  expect(drawn.semantics('Heading')).toMatchObject({ role: 'heading', ...(Platform.OS === 'web' ? { level: 2 } : {}), hidden: false });
  expect(['fontSize', 'lineHeight', 'fontWeight', 'color'].map((name) => drawn.style('Heading', name)))
    .toEqual([20, 28, 600, tokens.light.color.text]);
});
