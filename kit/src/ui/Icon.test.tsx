import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { draw } from '../../test/draw';
import { codeSpans, readTable } from '../markdown';
import { createIcon, Icon, type IconName } from '.';
import { icons } from './icons';
import type { IconNode } from './types';

const names = Object.keys(icons) as IconName[];

test('C3 icon: hidden without a label, an image with one', async () => {
  const drawn = await draw(<><Icon name="error" /><Icon name="error" label="Error" /></>);

  expect(drawn.semantics('Icon', 0)).toMatchObject({ role: undefined, name: undefined, hidden: true });
  expect(drawn.semantics('Icon', 1)).toMatchObject({ role: expect.stringMatching(/^(img|image)$/), name: 'Error', hidden: false });
});

test.each(names)('C3 icon: %s renders', async (name) => {
  const drawn = await draw(<Icon name={name} />);

  expect(drawn.count('Icon')).toBe(1);
});

test("C3 the document's icons", () => {
  const rows = readTable(readFileSync(join(__dirname, '../../UI_STANDARD.md'), 'utf8'), 'Icons');

  expect(rows?.flatMap((row) => codeSpans(row.Name)).sort()).toEqual([...names].sort());
});

test.each<[string, IconNode, string]>([
  ['script', [['script', {}]], 'createIcon: unknown tag script'],
  ['constructor', [['constructor', {}]], 'createIcon: unknown tag constructor'],
  ['fill', [['path', { d: 'M0 0', fill: 'url(https://x.example/a.svg#b)' }]], 'createIcon: unknown attribute fill'],
  ['href', [['path', { href: 'https://x.example' }]], 'createIcon: unknown attribute href'],
  ['style', [['circle', { style: 'fill: red' }]], 'createIcon: unknown attribute style'],
  ['onClick', [['rect', { onClick: 'x()' }]], 'createIcon: unknown attribute onClick'],
  ['a later part', [['path', { d: 'M0 0' }], ['script', {}]], 'createIcon: unknown tag script'],
])('C3 createIcon refuses: %s', (_, node, message) => {
  expect(() => createIcon(node)).toThrow(new Error(message));
});

test('C3 createIcon refuses nothing else', async () => {
  const All = createIcon([
    ['path', { d: 'M5 12h14' }],
    ['circle', { cx: '12', cy: '12', r: '10' }],
    ['rect', { x: '3', y: '3', width: '18', height: '18', rx: '2', ry: '2' }],
    ['line', { x1: '1', y1: '2', x2: '3', y2: '4' }],
    ['polyline', { points: '1,2 3,4' }],
    ['polygon', { points: '1,2 3,4 5,6' }],
    ['ellipse', { cx: '12', cy: '12', rx: '4', ry: '2' }],
  ]);
  const drawn = await draw(<All label="All" />);

  expect(drawn.semantics('Icon')).toMatchObject({ name: 'All', hidden: false });
});
