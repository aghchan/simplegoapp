import { screen } from '@testing-library/react-native';

import { draw } from '../../test/draw';
import { createIcon, Icon } from '.';

type Drawing = { type: string; props: Record<string, unknown>; children: unknown[] };

const drawing = (id: string) => screen.getByTestId(id, { includeHiddenElements: true }) as unknown as Drawing;

test('C3 iOS draws react-native-svg', async () => {
  await draw(<Icon name="error" label="Error" />);
  const svg = drawing('Icon');
  const group = svg.children[0] as Drawing;

  expect(svg.type).toBe('RNSVGSvgView');
  expect(svg.props).toMatchObject({ vbWidth: 24, vbHeight: 24, accessible: true });
  expect(group.props).toMatchObject({ fill: null, strokeWidth: 2, strokeLinecap: 1, strokeLinejoin: 1 });
  expect(group.children.map((child) => (child as Drawing).type)).toEqual(['RNSVGCircle', 'RNSVGLine', 'RNSVGLine']);
});

test.each([[undefined, 20], [16, 16], [20, 20], [24, 24]] as const)('C3 icon sizes: %s', async (size, expected) => {
  const drawn = await draw(<Icon name="add" size={size} />);

  expect(drawn.style('Icon', 'width')).toBe(expected);
  expect(drawn.style('Icon', 'height')).toBe(expected);
});

test('C3 createIcon draws each tag', async () => {
  const Own = createIcon([
    ['path', { d: 'M5 12h14' }], ['circle', { r: '10' }], ['rect', { rx: '2' }], ['line', { x1: '1' }],
    ['polyline', { points: '1,2 3,4' }], ['polygon', { points: '1,2 3,4' }], ['ellipse', { ry: '2' }],
  ]);
  await draw(<Own />);
  const group = drawing('Icon').children[0] as Drawing;

  expect(group.children.map((child) => (child as Drawing).type))
    .toEqual(['RNSVGPath', 'RNSVGCircle', 'RNSVGRect', 'RNSVGLine', 'RNSVGPath', 'RNSVGPath', 'RNSVGEllipse']);
});
