import type { ReactElement } from 'react';
import { Platform } from 'react-native';

import { draw } from '../../test/draw';
import {
  Banner, Button, Card, ChoiceDialog, ConfirmDialog, DateField, DragHandle, EmptyState, ErrorState, Header, IconButton, LinkButton,
  ListRow, LoadingState, SegmentedControl, Select, Text, TextArea, TextField, TimeField, tokens, type Tokens, UIProvider,
} from '.';

const { size, space, type, weight } = tokens.light;
const press = () => {};
const days = [{ value: 'a', label: 'Monday' }, { value: 'b', label: 'Tuesday' }];

type Row = {
  name: string;
  element: ReactElement;
  root: string;
  /** the element that is pressed, and whether it has a smallest width beside its smallest height */
  target?: { part: string; square: boolean };
  /** a control that hugs its content, or one that fills its column */
  width: { hugs: string } | { fills: string[] };
  text?: Record<string, [size: keyof Tokens['type'], weight: 'regular' | 'strong']>;
  corners: Record<string, 8 | 0>;
  padding: Record<string, [vertical: number, horizontal: number]>;
  /** the space between a label and the icon beside it */
  gap?: Record<string, number>;
};

/** a date or a time: the browser's own input on the web, and on iOS a button that holds its value and an icon */
const dateRow = (name: 'DateField' | 'TimeField'): Row => {
  const Field = name === 'DateField' ? DateField : TimeField;
  const web = Platform.OS === 'web';

  return {
    name,
    element: <Field label="When" value={name === 'DateField' ? '2026-12-25' : '09:30'} onChange={press} error="Choose another." />,
    root: `${name}.root`,
    target: { part: `${name}.fill`, square: false },
    width: { fills: [`${name}.root`, `${name}.fill`] },
    text: {
      [`${name}.label`]: ['label', 'strong'], [`${name}.${web ? 'fill' : 'value'}`]: ['body', 'regular'],
      [`${name}.errorText`]: ['caption', 'regular'],
    },
    corners: { [`${name}.fill`]: 8 },
    padding: { [`${name}.fill`]: [8, 12] },
    ...(!web && { gap: { [`${name}.fill`]: 8 } }),
  };
};

/** the four rule lists of the document's `## Components`, as values */
const rows: Row[] = [
  {
    name: 'Button',
    element: <Button label="Save" onPress={press} disabled disabledReason="Add a name first." />,
    root: 'Button.root',
    target: { part: 'Button.fill', square: true },
    width: { hugs: 'Button.fill' },
    text: { 'Button.label': ['label', 'strong'], 'Button.reason': ['caption', 'regular'] },
    corners: { 'Button.fill': 8 },
    padding: { 'Button.fill': [8, 16] },
  },
  {
    name: 'IconButton',
    element: <IconButton icon="edit" label="Edit" onPress={press} />,
    root: 'IconButton.root',
    target: { part: 'IconButton.fill', square: true },
    width: { hugs: 'IconButton.fill' },
    corners: { 'IconButton.fill': 8 },
    padding: { 'IconButton.fill': [0, 0] },
  },
  {
    name: 'DragHandle',
    element: <DragHandle label="Move Breakfast" onPress={press} />,
    root: 'DragHandle.root',
    target: { part: 'DragHandle.fill', square: true },
    width: { hugs: 'DragHandle.fill' },
    corners: { 'DragHandle.fill': 8 },
    padding: { 'DragHandle.fill': [0, 0] },
  },
  {
    name: 'LinkButton',
    element: <LinkButton label="Airbnb" href="https://x.example" external />,
    root: 'LinkButton.root',
    target: { part: 'LinkButton.fill', square: true },
    width: { hugs: 'LinkButton.fill' },
    text: { 'LinkButton.label': ['body', 'regular'] },
    corners: { 'LinkButton.fill': 8 },
    padding: { 'LinkButton.fill': [8, 0] },
    gap: { 'LinkButton.fill': 8 },
  },
  {
    name: 'Header link',
    element: <Header links={[{ href: '/trips', label: 'Trips' }]} />,
    root: 'Header.item',
    target: { part: 'Header.link', square: true },
    width: { hugs: 'Header.link' },
    text: { 'Header.name': ['label', 'strong'], 'Header.label': ['label', 'regular'] },
    corners: { 'Header.link': 8, 'Header.root': 0 },
    padding: { 'Header.link': [8, 0], 'Header.root': [8, 16] },
  },
  {
    name: 'Card',
    element: <Card><Text>Breakfast</Text></Card>,
    root: 'Card',
    width: { fills: ['Card'] },
    corners: { Card: 8 },
    padding: { Card: [16, 16] },
  },
  {
    name: 'TextField',
    element: <TextField label="Name" value="Rome" onChange={press} error="Enter a name." />,
    root: 'TextField.root',
    target: { part: 'TextField.fill', square: false },
    width: { fills: ['TextField.root', 'TextField.fill'] },
    text: { 'TextField.label': ['label', 'strong'], 'TextField.fill': ['body', 'regular'], 'TextField.errorText': ['caption', 'regular'] },
    corners: { 'TextField.fill': 8 },
    padding: { 'TextField.fill': [8, 12] },
  },
  {
    name: 'TextArea',
    element: <TextArea label="Name" value="Rome" onChange={press} error="Enter a name." />,
    root: 'TextArea.root',
    target: { part: 'TextArea.fill', square: false },
    width: { fills: ['TextArea.root', 'TextArea.fill'] },
    text: { 'TextArea.label': ['label', 'strong'], 'TextArea.fill': ['body', 'regular'], 'TextArea.errorText': ['caption', 'regular'] },
    corners: { 'TextArea.fill': 8 },
    padding: { 'TextArea.fill': [8, 12] },
  },
  {
    name: 'Select',
    element: <Select label="Day" options={days} value="a" onChange={press} error="Choose a day." />,
    root: 'Select.root',
    target: { part: 'Select.fill', square: false },
    width: { fills: ['Select.root', 'Select.fill'] },
    text: { 'Select.label': ['label', 'strong'], 'Select.value': ['body', 'regular'], 'Select.errorText': ['caption', 'regular'] },
    corners: { 'Select.fill': 8 },
    padding: { 'Select.fill': [8, 12] },
    gap: { 'Select.fill': 8 },
  },
  dateRow('DateField'),
  dateRow('TimeField'),
  {
    name: 'ChoiceDialog option',
    element: <ChoiceDialog open title="Day" options={days} value="b" onChoose={press} onClose={press} />,
    root: 'ChoiceDialog.option',
    target: { part: 'ChoiceDialog.option', square: false },
    width: { fills: ['ChoiceDialog.list', 'ChoiceDialog.option'] },
    text: { 'ChoiceDialog.label': ['body', 'regular'] },
    corners: { 'ChoiceDialog.option': 0 },
    padding: { 'ChoiceDialog.option': [8, 12] },
    gap: { 'ChoiceDialog.option': 8 },
  },
  {
    name: 'SegmentedControl segment',
    element: <SegmentedControl label="Day" options={days} value="b" onChange={press} />,
    root: 'SegmentedControl.track',
    target: { part: 'SegmentedControl.segment', square: true },
    width: { fills: ['SegmentedControl.track'] },
    text: { 'SegmentedControl.label': ['label', 'regular'] },
    corners: { 'SegmentedControl.track': 8, 'SegmentedControl.segment': 8 },
    padding: { 'SegmentedControl.track': [0, 0], 'SegmentedControl.segment': [8, 8] },
  },
  {
    name: 'ListRow',
    element: <ListRow title="Day 12" detail="Rome" href="/trips/12" />,
    root: 'ListRow.fill',
    target: { part: 'ListRow.fill', square: false },
    width: { fills: ['ListRow.fill'] },
    text: { 'ListRow.title': ['body', 'regular'], 'ListRow.detail': ['caption', 'regular'] },
    corners: { 'ListRow.fill': 0 },
    padding: { 'ListRow.fill': [8, 12] },
    gap: { 'ListRow.fill': 8 },
  },
  {
    name: 'Banner',
    element: <Banner word="Offline." message="Showing saved trips." action={{ label: 'Try again', onPress: press }} />,
    root: 'Banner.root',
    width: { fills: ['Banner.root'] },
    text: { 'Banner.text': ['body', 'regular'], 'LinkButton.label': ['body', 'regular'] },
    corners: { 'Banner.root': 8 },
    padding: { 'Banner.root': [12, 16] },
    gap: { 'Banner.root': 8 },
  },
  {
    name: 'LoadingState',
    element: <LoadingState label="Loading trips…" />,
    root: 'LoadingState.block',
    width: { fills: ['LoadingState.block'] },
    text: { 'LoadingState.label': ['body', 'regular'] },
    corners: { 'LoadingState.block': 8 },
    padding: { 'LoadingState.block': [0, 0] },
  },
];

const drawRow = ({ element }: Row) => draw(<UIProvider appName="App">{element}</UIProvider>);
const unset = [undefined, 0, 'none', 'auto', 'normal'];

test.each(rows.filter(({ target }) => target))('C18 targets: $name', async (row) => {
  const drawn = await drawRow(row);
  const { part, square } = row.target!;

  expect(drawn.style(part, 'minHeight')).toBe(size.target);
  if (square) expect(drawn.style(part, 'minWidth')).toBe(size.target);
});

test.each(rows.filter(({ text }) => text))('C18 type sizes: $name', async (row) => {
  const drawn = await drawRow(row);

  for (const [part, [of, strength]] of Object.entries(row.text!)) {
    expect([part, ...['fontSize', 'lineHeight', 'fontWeight'].map((name) => drawn.style(part, name))])
      .toEqual([part, type[of].fontSize, type[of].lineHeight, weight[strength]]);
  }
});

test.each(rows)('C18 corners: $name', async (row) => {
  const drawn = await drawRow(row);

  for (const [part, radius] of Object.entries(row.corners)) {
    expect([part, drawn.style(part, 'borderRadius') ?? 0]).toEqual([part, radius]);
  }
});

test.each(rows)('C18 widths: $name', async (row) => {
  const drawn = await drawRow(row);

  if ('hugs' in row.width) {
    const { hugs } = row.width;
    expect(['alignSelf', 'maxWidth'].map((name) => drawn.style(hugs, name))).toEqual(['flex-start', '100%']);
    expect(drawn.style(row.root, 'maxWidth')).toBe('100%');
  } else {
    for (const part of row.width.fills) {
      expect([...unset, 'stretch']).toContain(drawn.style(part, 'alignSelf'));
      expect(unset).toContain(drawn.style(part, 'maxWidth'));
      expect([...unset, '100%']).toContain(drawn.style(part, 'width'));
    }
  }
  // nothing grows along a Row, or keeps its place across one
  for (const name of ['alignSelf', 'flex', 'flexGrow', 'width']) {
    expect([name, unset.includes(drawn.style(row.root, name) as string)]).toEqual([name, true]);
  }
});

test.each(rows)('C18 padding: $name', async (row) => {
  const drawn = await drawRow(row);

  for (const [part, [vertical, horizontal]] of Object.entries(row.padding)) {
    expect([part, ...['paddingTop', 'paddingBottom', 'paddingLeft', 'paddingRight'].map((name) => drawn.style(part, name) ?? 0)])
      .toEqual([part, vertical, vertical, horizontal, horizontal]);
  }
  for (const [part, gap] of Object.entries(row.gap ?? {})) expect([part, drawn.style(part, 'gap')]).toEqual([part, gap]);
});

test('C18 padding: the reason stands 4 under its button', async () => {
  const drawn = await drawRow(rows[0]);

  expect(drawn.style('Button.root', 'gap')).toBe(space[4]);
});

test.each([
  ['EmptyState', <EmptyState message="No trips yet." />],
  ['ErrorState', <ErrorState message="Couldn't load your trips." action={{ label: 'Try again', onPress: press }} />],
])('C18 type sizes: the message of %s', async (name, element) => {
  const drawn = await draw(<UIProvider appName="App">{element}</UIProvider>);

  expect(['fontSize', 'lineHeight', 'fontWeight'].map((style) => drawn.style(`${name}.message`, style)))
    .toEqual([type.body.fontSize, type.body.lineHeight, weight.regular]);
});

test('C18 a dialog', async () => {
  const drawn = await draw(
    <UIProvider appName="App">
      <ConfirmDialog open title="Delete trip?" message="It has 3 days." confirmLabel="Delete" onConfirm={press} onCancel={press} />
    </UIProvider>,
  );
  const sizes = (part: string) => ['fontSize', 'lineHeight', 'fontWeight'].map((name) => drawn.style(part, name));

  expect(sizes('Dialog.title')).toEqual([type.title.fontSize, type.title.lineHeight, weight.strong]);
  expect(sizes('ConfirmDialog.message')).toEqual([type.body.fontSize, type.body.lineHeight, weight.regular]);
  expect(['Dialog.panel', 'Dialog.body'].map((part) => drawn.style(part, 'borderRadius') ?? 0)).toEqual([8, 0]);
  expect([...unset, 'stretch']).toContain(drawn.style('Dialog.body', 'alignItems'));
  expect([...unset, 'stretch']).toContain(drawn.contentStyle('Dialog.body', 'alignItems'));
});
