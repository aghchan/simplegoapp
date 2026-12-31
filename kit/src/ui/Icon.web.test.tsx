import { screen } from '@testing-library/react';

import { draw } from '../../test/draw';
import { createIcon, Icon, tokens } from '.';

const attributes = (element: Element) => Object.fromEntries([...element.attributes].map(({ name, value }) => [name, value]));

test('C3 web draws svg', async () => {
  await draw(<Icon name="error" label="Error" />);
  const svg = screen.getByRole('img', { name: 'Error' });

  expect(svg.tagName).toBe('svg');
  expect(attributes(svg)).toMatchObject({
    viewBox: '0 0 24 24', width: '20', height: '20', fill: 'none', stroke: tokens.light.color.text,
    'stroke-width': '2', 'stroke-linecap': 'round', 'stroke-linejoin': 'round',
  });
  expect([...svg.children].map((child) => child.tagName)).toEqual(['circle', 'line', 'line']);
  expect(attributes(svg.children[1])).toEqual({ x1: '12', x2: '12', y1: '8', y2: '12' });
});

test.each([16, 20, 24] as const)('C3 icon sizes: %d', async (size) => {
  await draw(<Icon name="add" label="Add" size={size} />);

  expect(attributes(screen.getByRole('img'))).toMatchObject({ width: String(size), height: String(size) });
});

test.each(['text', 'muted', 'primary', 'danger'] as const)('C3 icon tones: %s', async (tone) => {
  await draw(<Icon name="add" label="Add" tone={tone} />);

  expect(screen.getByRole('img').getAttribute('stroke')).toBe(tokens.light.color[tone]);
});

test('C3 createIcon draws each tag', async () => {
  const Own = createIcon([
    ['path', { d: 'M5 12h14' }], ['circle', { r: '10' }], ['rect', { rx: '2' }], ['line', { x1: '1' }],
    ['polyline', { points: '1,2 3,4' }], ['polygon', { points: '1,2 3,4' }], ['ellipse', { ry: '2' }],
  ]);
  await draw(<Own label="Own" size={16} tone="primary" />);
  const svg = screen.getByRole('img', { name: 'Own' });

  expect(attributes(svg)).toMatchObject({ width: '16', stroke: tokens.light.color.primary });
  expect([...svg.children].map((child) => [child.tagName, attributes(child)])).toEqual([
    ['path', { d: 'M5 12h14' }], ['circle', { r: '10' }], ['rect', { rx: '2' }], ['line', { x1: '1' }],
    ['polyline', { points: '1,2 3,4' }], ['polygon', { points: '1,2 3,4' }], ['ellipse', { ry: '2' }],
  ]);
});
