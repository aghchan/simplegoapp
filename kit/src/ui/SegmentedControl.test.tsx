import type { ComponentProps } from 'react';

import { draw } from '../../test/draw';
import { SegmentedControl, tokens, UIProvider } from '.';

type Props = ComponentProps<typeof SegmentedControl>;

const { color, line } = tokens.light;
const days = ['a', 'b', 'c', 'd', 'e'].map((value) => ({ value, label: `Day ${value}` }));
const control = (props: Partial<Props> = {}) => (
  <UIProvider appName="Fixture">
    <SegmentedControl label="View" options={days.slice(0, 3)} value="a" onChange={() => {}} {...props} />
  </UIProvider>
);

test.each<[why: string, props: Partial<Props>, message: RegExp]>([
  ['one option', { options: days.slice(0, 1) }, /^SegmentedControl takes 2 to 4 options$/],
  ['five options', { options: days }, /^SegmentedControl takes 2 to 4 options$/],
  ['one value twice', { options: [days[0], days[1], days[0]] }, /^SegmentedControl: duplicate option at 2$/],
  ['a value that is no option', { value: 'z' }, /^SegmentedControl: value is not an option$/],
])('C10 refused: %s', async (_, props, message) => {
  jest.spyOn(console, 'error').mockImplementation(() => {});

  await expect(draw(control(props))).rejects.toThrow(message);
});

test.each([2, 4])('C10 refused: not %i options', async (count) => {
  const drawn = await draw(control({ options: days.slice(0, count) }));

  expect(drawn.count('SegmentedControl.segment')).toBe(count);
});

test('C10 the track, and segments that are as wide as each other', async () => {
  const drawn = await draw(control());
  const segments = (name: string) => [0, 1, 2].map((index) => drawn.style('SegmentedControl.segment', name, index));

  expect(['backgroundColor', 'flexDirection'].map((name) => drawn.style('SegmentedControl.track', name))).toEqual([color.surface, 'row']);
  expect([undefined, 0, 'normal']).toContain(drawn.style('SegmentedControl.track', 'gap'));
  expect([segments('flexGrow'), segments('flexBasis')]).toEqual([[1, 1, 1], [0, 0, 0]]);
  // a chosen one is no larger than the others, so choosing moves no label
  expect(segments('borderWidth')).toEqual([line.border, line.border, line.border]);
  expect(segments('borderColor')).toEqual([color.border, color.surface, color.surface]);
});
