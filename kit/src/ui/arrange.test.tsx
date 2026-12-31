import { act, useState } from 'react';
import { View } from 'react-native';

import { drawScreen } from '../../test/app';
import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import { mockMotion } from '../../test/motion';
import { typeInto } from '../../test/typing';
import { Card, Columns, Row, Screen, Select, Stack, Text, TextField, tokens } from '.';
import { controlRing } from './ring';

const { color, layout } = tokens.light;
const items = (count: number) => Array.from({ length: count }, (_, index) => <Text key={index}>{`Item ${index}`}</Text>);

test.each([
  ['Stack', <Stack gap={24}>{null}</Stack>, 24], ['Stack', <Stack>{null}</Stack>, 16],
  ['Row', <Row gap={12}>{null}</Row>, 12], ['Row', <Row>{null}</Row>, 8],
])('C12 gaps: %s', async (id, element, gap) => {
  const drawn = await draw(element);

  expect(drawn.style(id, 'gap')).toBe(gap);
});

test('C12 gaps: off the scale', () => {
  // @ts-expect-error a gap is a step of the spacing scale
  expect(<Stack gap={5}>{null}</Stack>).toBeTruthy();
  // @ts-expect-error a gap is a step of the spacing scale
  expect(<Row gap={5}>{null}</Row>).toBeTruthy();
});

test('C12 directions', async () => {
  const drawn = await draw(<><Stack>{null}</Stack><Row>{null}</Row></>);

  expect(drawn.style('Stack', 'flexDirection')).toBe('column');
  expect([undefined, 'stretch']).toContain(drawn.style('Stack', 'alignItems'));
  expect(['flexDirection', 'alignItems', 'flexWrap'].map((name) => drawn.style('Row', name))).toEqual(['row', 'center', 'wrap']);
});

test('C12 directions: a group in a Row wraps its text and does not run out of it', async () => {
  const drawn = await draw(<Row><Stack>{null}</Stack><Row>{null}</Row></Row>);

  expect(drawn.style('Stack', 'maxWidth')).toBe('100%');
  expect(drawn.style('Row', 'maxWidth', 1)).toBe('100%');
});

test.each([
  [undefined, 'flex-start'], ['start', 'flex-start'], ['center', 'center'], ['between', 'space-between'],
] as const)('C12 directions: align %s', async (align, expected) => {
  const drawn = await draw(<Row align={align}>{null}</Row>);

  expect(drawn.style('Row', 'justifyContent')).toBe(expected);
});

test.each([320, 1000])('C12 past the ceiling: %d px', async (width) => {
  setDevice({ width });
  const drawn = await draw(<><Columns label="Days">{items(32)}</Columns><Stack>{items(51)}</Stack></>);

  expect(drawn.count('Columns.child')).toBe(32);
  expect(drawn.count('Text')).toBe(32 + 51);
});

test('C12 wide columns', async () => {
  setDevice({ width: 1000 });
  const drawn = await draw(<Columns label="Days">{items(3)}</Columns>);

  const sides = ['Top', 'Bottom', 'Left', 'Right'];

  expect(['flexDirection', 'gap', 'flexGrow', 'flexBasis'].map((name) => drawn.contentStyle('Columns', name)))
    .toEqual(['row', 16, 1, 0]);
  expect(sides.map((side) => drawn.contentStyle('Columns', `padding${side}`))).toEqual([4, 4, 4, 4]);
  expect(sides.map((side) => drawn.style('Columns', `margin${side}`))).toEqual([-4, -4, -4, -4]);
  // the row scrolls only once its columns, at their narrowest, do not fit
  expect(drawn.contentStyle('Columns', 'minWidth')).toBe(3 * layout.columnMin + 2 * 16 + 2 * 4);
  for (const index of [0, 1, 2]) {
    expect(['minWidth', 'maxWidth', 'flexGrow', 'flexBasis'].map((name) => drawn.style('Columns.child', name, index)))
      .toEqual([layout.columnMin, layout.columnMax, 1, 0]);
  }
});

test('C12 narrow columns', async () => {
  setDevice({ width: 500 });
  const drawn = await draw(<Columns label="Days">{items(3)}</Columns>);

  expect(['flexDirection', 'gap'].map((name) => drawn.contentStyle('Columns', name))).toEqual(['column', 24]);
  // what the region has for the ring of a control at its edge moves nothing: the margin takes the padding back
  expect([drawn.contentStyle('Columns', 'paddingLeft'), drawn.style('Columns', 'marginLeft')]).toEqual([4, -4]);
  expect(drawn.text('Columns')).toBe('Item 0Item 1Item 2');
  expect(drawn.semantics('Columns')).toMatchObject({ role: undefined, name: undefined });
  for (const name of ['minWidth', 'maxWidth', 'width']) {
    expect([undefined, 0, 'none', 'auto']).toContain(drawn.style('Columns.child', name));
  }
});

test('C12 a column that changes place keeps its state', async () => {
  setDevice({ width: 1000 });
  const Day = ({ first }: { first: string }) => <Text>{useState(first)[0]}</Text>;
  const board = (days: string[]) => <Columns label="Days">{days.map((day) => <Day key={day} first={`${days.indexOf(day)}`} />)}</Columns>;
  const drawn = await draw(board(['a', 'b']));

  await drawn.update(board(['b', 'a']));

  expect(drawn.text('Columns')).toBe('10');
});

test('C12 crossing the breakpoint: what is typed and an open dialog stay', async () => {
  mockMotion(true);
  const Day = () => {
    const [name, setName] = useState('');

    return (
      <>
        <TextField label="Name" value={name} onChange={setName} />
        <Text>{`Typed: ${name}`}</Text>
        <Select label="Meal" options={[{ value: 'a', label: 'Lunch' }]} value={null} onChange={() => {}} />
      </>
    );
  };
  const drawn = await drawScreen(<Screen title="Trip" width="full"><Columns label="Days"><Day /></Columns></Screen>);
  await typeInto('TextField.fill', 'Rome');
  await drawn.press('Select.fill');

  for (const width of [900, 320]) {
    await act(async () => setDevice({ width }));

    expect(drawn.text('Columns')).toContain('Typed: Rome');
    expect(drawn.count('Dialog.panel')).toBe(1);
    expect(drawn.contentStyle('Columns', 'flexDirection')).toBe(width === 900 ? 'row' : 'column');
  }
});

test('C12 a child that is not there takes no column', async () => {
  setDevice({ width: 1000 });
  const drawn = await draw(<Columns label="Days">{null}<Text>One</Text>{false}</Columns>);

  expect(drawn.count('Columns.child')).toBe(1);
});

test('C11 card', async () => {
  const drawn = await draw(<><Card><Text>One</Text></Card><Card padding={12}><Text>Two</Text></Card></>);

  expect(['backgroundColor', 'borderWidth', 'borderStyle', 'borderColor', 'borderRadius', 'paddingTop', 'paddingLeft']
    .map((name) => drawn.style('Card', name))).toEqual([color.bg, 1, 'solid', color.border, 8, 16, 16]);
  expect(['paddingTop', 'paddingLeft'].map((name) => drawn.style('Card', name, 1))).toEqual([12, 12]);
  expect(drawn.semantics('Card').role).toBeUndefined();
  expect([undefined, 'stretch']).toContain(drawn.style('Card', 'alignItems'));
  for (const name of ['alignSelf', 'maxWidth', 'width']) {
    expect([undefined, 'auto', 'none']).toContain(drawn.style('Card', name));
  }
});

test("a control's ring stands outside it", async () => {
  const drawn = await draw(<View testID="Control" style={controlRing(tokens.light)} />);

  expect(['outlineWidth', 'outlineStyle', 'outlineColor', 'outlineOffset'].map((name) => drawn.style('Control', name)))
    .toEqual([2, 'solid', color.focus, 2]);
});
