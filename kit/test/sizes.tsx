import { useEffect, type ReactElement } from 'react';
import { Platform } from 'react-native';

import {
  Banner, Button, Card, ChoiceDialog, Columns, ConfirmDialog, DateField, DragHandle, EmptyState, ErrorState, Header, Heading,
  IconButton, LinkButton, ListRow, LoadingState, Screen, SegmentedControl, Select, Text, TextArea, TextField, TimeField, type Tokens,
  useToast,
} from '../src/ui';

const press = () => {};
const days = [{ value: 'a', label: 'Monday' }, { value: 'b', label: 'Tuesday' }];

export type SizeRow = {
  name: string;
  element: ReactElement;
  /** what it needs around it to be drawn: a router, or a wide window */
  needs?: 'router' | 'wide';
  /** the element that is pressed, and whether it has a smallest width beside its smallest height */
  target?: { part: string; square: boolean };
  /** a control that hugs its content, or one that fills its column */
  width?: { root: string } & ({ hugs: string } | { fills: string[] });
  text?: Record<string, [size: keyof Tokens['type'], weight: 'regular' | 'strong']>;
  corners?: Record<string, 8 | 0>;
  padding?: Record<string, [vertical: number, horizontal: number]>;
  /** the space between a label and the icon beside it */
  gap?: Record<string, number>;
};

/** a date or a time: the browser's own input on the web, and on iOS a button that holds its value and an icon */
const dateRow = (name: 'DateField' | 'TimeField'): SizeRow => {
  const Field = name === 'DateField' ? DateField : TimeField;
  const web = Platform.OS === 'web';

  return {
    name,
    element: <Field label="When" value={name === 'DateField' ? '2026-12-25' : '09:30'} onChange={press} error="Choose another." />,
    target: { part: `${name}.fill`, square: false },
    width: { root: `${name}.root`, fills: [`${name}.root`, `${name}.fill`] },
    text: {
      [`${name}.label`]: ['label', 'strong'], [`${name}.${web ? 'fill' : 'value'}`]: ['body', 'regular'],
      [`${name}.errorText`]: ['caption', 'regular'],
    },
    corners: { [`${name}.fill`]: 8 },
    padding: { [`${name}.fill`]: [8, 12] },
    ...(!web && { gap: { [`${name}.fill`]: 8 } }),
  };
};

const locked = { label: 'Name', onChange: press, disabled: true, disabledReason: 'Sign in to edit.' } as const;
/** a field that is empty and disabled: the reason under it, and the placeholder of one whose value is a text of its own */
const emptyRow = (name: string, element: ReactElement, placeholder?: boolean): SizeRow => ({
  name: `${name} that is empty and disabled`,
  element,
  text: { [`${name}.reason`]: ['caption', 'regular'], ...(placeholder && { [`${name}.placeholder`]: ['body', 'regular'] }) },
});

function FailedToast(): null {
  const { show } = useToast();
  useEffect(() => show({ kind: 'failed', message: "Couldn't save the trip.", action: { label: 'Try again', onPress: press } }), [show]);

  return null;
}

const question = (
  <ConfirmDialog open title="Delete trip?" message="It has 3 days." confirmLabel="Delete" onConfirm={press} onCancel={press} />
);

/** the four rule lists of the document's `## Components`, as values */
export const sizeRows: SizeRow[] = [
  {
    name: 'Button',
    element: <Button label="Save" onPress={press} disabled disabledReason="Add a name first." />,
    target: { part: 'Button.fill', square: true },
    width: { root: 'Button.root', hugs: 'Button.fill' },
    text: { 'Button.label': ['label', 'strong'], 'Button.reason': ['caption', 'regular'] },
    corners: { 'Button.fill': 8 },
    padding: { 'Button.fill': [8, 16] },
  },
  {
    name: 'IconButton',
    element: <IconButton icon="edit" label="Edit" onPress={press} />,
    target: { part: 'IconButton.fill', square: true },
    width: { root: 'IconButton.root', hugs: 'IconButton.fill' },
    corners: { 'IconButton.fill': 8 },
    padding: { 'IconButton.fill': [0, 0] },
  },
  {
    name: 'DragHandle',
    element: <DragHandle label="Move Breakfast" onPress={press} />,
    target: { part: 'DragHandle.fill', square: true },
    width: { root: 'DragHandle.root', hugs: 'DragHandle.fill' },
    corners: { 'DragHandle.fill': 8 },
    padding: { 'DragHandle.fill': [0, 0] },
  },
  {
    name: 'LinkButton',
    element: <LinkButton label="Airbnb" href="https://x.example" external />,
    target: { part: 'LinkButton.fill', square: true },
    width: { root: 'LinkButton.root', hugs: 'LinkButton.fill' },
    text: { 'LinkButton.label': ['body', 'regular'] },
    corners: { 'LinkButton.fill': 8 },
    padding: { 'LinkButton.fill': [8, 0] },
    gap: { 'LinkButton.fill': 8 },
  },
  {
    name: 'Header link',
    element: <Header links={[{ href: '/trips', label: 'Trips' }]} />,
    target: { part: 'Header.link', square: true },
    width: { root: 'Header.item', hugs: 'Header.link' },
    text: { 'Header.name': ['label', 'strong'], 'Header.label': ['label', 'regular'] },
    corners: { 'Header.link': 8, 'Header.root': 0 },
    padding: { 'Header.link': [8, 0], 'Header.root': [8, 16] },
  },
  {
    name: 'Card',
    element: <Card><Text>Breakfast</Text></Card>,
    width: { root: 'Card', fills: ['Card'] },
    corners: { Card: 8 },
    padding: { Card: [16, 16] },
  },
  {
    name: 'TextField',
    element: <TextField label="Name" value="Rome" onChange={press} error="Enter a name." />,
    target: { part: 'TextField.fill', square: false },
    width: { root: 'TextField.root', fills: ['TextField.root', 'TextField.fill'] },
    text: { 'TextField.label': ['label', 'strong'], 'TextField.fill': ['body', 'regular'], 'TextField.errorText': ['caption', 'regular'] },
    corners: { 'TextField.fill': 8 },
    padding: { 'TextField.fill': [8, 12] },
  },
  {
    name: 'TextArea',
    element: <TextArea label="Name" value="Rome" onChange={press} error="Enter a name." />,
    target: { part: 'TextArea.fill', square: false },
    width: { root: 'TextArea.root', fills: ['TextArea.root', 'TextArea.fill'] },
    text: { 'TextArea.label': ['label', 'strong'], 'TextArea.fill': ['body', 'regular'], 'TextArea.errorText': ['caption', 'regular'] },
    corners: { 'TextArea.fill': 8 },
    padding: { 'TextArea.fill': [8, 12] },
  },
  {
    name: 'Select',
    element: <Select label="Day" options={days} value="a" onChange={press} error="Choose a day." />,
    target: { part: 'Select.fill', square: false },
    width: { root: 'Select.root', fills: ['Select.root', 'Select.fill'] },
    text: { 'Select.label': ['label', 'strong'], 'Select.value': ['body', 'regular'], 'Select.errorText': ['caption', 'regular'] },
    corners: { 'Select.fill': 8 },
    padding: { 'Select.fill': [8, 12] },
    gap: { 'Select.fill': 8 },
  },
  dateRow('DateField'),
  dateRow('TimeField'),
  emptyRow('TextField', <TextField {...locked} value="" />),
  emptyRow('TextArea', <TextArea {...locked} value="" />),
  emptyRow('Select', <Select {...locked} options={days} value={null} />, true),
  emptyRow('DateField', <DateField {...locked} value="" />, Platform.OS !== 'web'),
  emptyRow('TimeField', <TimeField {...locked} value="" />, Platform.OS !== 'web'),
  {
    name: 'ChoiceDialog option',
    element: <ChoiceDialog open title="Day" options={days} value="b" onChoose={press} onClose={press} />,
    target: { part: 'ChoiceDialog.option', square: false },
    width: { root: 'ChoiceDialog.option', fills: ['ChoiceDialog.list', 'ChoiceDialog.option'] },
    text: { 'ChoiceDialog.label': ['body', 'regular'] },
    corners: { 'ChoiceDialog.option': 0 },
    padding: { 'ChoiceDialog.option': [8, 12] },
    gap: { 'ChoiceDialog.option': 8 },
  },
  {
    name: 'SegmentedControl segment',
    element: <SegmentedControl label="Day" options={days} value="b" onChange={press} />,
    target: { part: 'SegmentedControl.segment', square: true },
    width: { root: 'SegmentedControl.track', fills: ['SegmentedControl.track'] },
    text: { 'SegmentedControl.label': ['label', 'regular'] },
    corners: { 'SegmentedControl.track': 8, 'SegmentedControl.segment': 8 },
    padding: { 'SegmentedControl.track': [0, 0], 'SegmentedControl.segment': [8, 8] },
    gap: { 'SegmentedControl.track': 0 },
  },
  {
    name: 'ListRow',
    element: <ListRow title="Day 12" detail="Rome" href="/trips/12" />,
    target: { part: 'ListRow.fill', square: false },
    width: { root: 'ListRow.fill', fills: ['ListRow.fill'] },
    text: { 'ListRow.title': ['body', 'regular'], 'ListRow.detail': ['caption', 'regular'] },
    corners: { 'ListRow.fill': 0 },
    padding: { 'ListRow.fill': [8, 12] },
    gap: { 'ListRow.fill': 8 },
  },
  {
    name: 'Banner',
    element: <Banner word="Offline." message="Showing saved trips." action={{ label: 'Try again', onPress: press }} />,
    width: { root: 'Banner.root', fills: ['Banner.root'] },
    text: { 'Banner.text': ['body', 'regular'], 'LinkButton.label': ['body', 'regular'] },
    corners: { 'Banner.root': 8 },
    padding: { 'Banner.root': [12, 16] },
    gap: { 'Banner.root': 8 },
  },
  {
    name: 'LoadingState',
    element: <LoadingState label="Loading trips…" />,
    width: { root: 'LoadingState.block', fills: ['LoadingState.block'] },
    text: { 'LoadingState.label': ['body', 'regular'] },
    corners: { 'LoadingState.block': 8 },
    padding: { 'LoadingState.block': [0, 0] },
  },
  {
    name: 'EmptyState',
    element: <EmptyState message="No trips yet." />,
    text: { 'EmptyState.message': ['body', 'regular'] },
  },
  {
    name: 'ErrorState',
    element: <ErrorState message="Couldn't load your trips." action={{ label: 'Try again', onPress: press }} />,
    text: { 'ErrorState.message': ['body', 'regular'] },
  },
  {
    name: 'ChoiceDialog with no options',
    element: <ChoiceDialog open title="Day" options={[]} value={null} onChoose={press} onClose={press} />,
    text: { 'ChoiceDialog.empty': ['body', 'regular'] },
  },
  {
    name: 'Dialog',
    element: question,
    text: { 'Dialog.title': ['title', 'strong'] },
    corners: { 'Dialog.panel': 8, 'Dialog.body': 0 },
  },
  { name: 'ConfirmDialog', element: question, text: { 'ConfirmDialog.message': ['body', 'regular'] } },
  {
    name: 'Toast',
    element: <FailedToast />,
    text: { 'Toast.message': ['body', 'regular'], 'LinkButton.label': ['body', 'regular'] },
    corners: { 'Toast.panel': 8, 'Toast.scroll': 0 },
    padding: { 'Toast.panel': [12, 16] },
  },
  { name: 'Screen', element: <Screen title="Trips">{null}</Screen>, needs: 'router', text: { 'Screen.title': ['heading', 'strong'] } },
  { name: 'Heading', element: <Heading>Days</Heading>, text: { Heading: ['title', 'strong'] } },
  { name: 'Text', element: <Text>Breakfast</Text>, text: { Text: ['body', 'regular'] } },
  { name: 'Columns', element: <Columns label="Days"><Text>Breakfast</Text></Columns>, needs: 'wide', corners: { Columns: 0 } },
];
