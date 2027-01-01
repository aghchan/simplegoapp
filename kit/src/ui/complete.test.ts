import { readFileSync } from 'fs';
import { join } from 'path';

import { Platform } from 'react-native';

import { sizeRows } from '../../test/sizes';
import { type Part, readStates, type State } from '../../test/states';
import { subjects } from '../../test/subjects';
import { codeSpans, readTable } from '../markdown';
import { checkInventory } from '../standard-check';
import * as ui from '.';

const standard = readFileSync(join(__dirname, '../../UI_STANDARD.md'), 'utf8');
const web = Platform.OS === 'web';
const states = readStates(standard);
const sorted = (names: Iterable<string>) => [...new Set(names)].sort();

describe('UI3', () => {
  test('inventory', () => {
    expect(checkInventory(standard, Object.keys(ui))).toEqual([]);
    expect(Object.keys(ui).filter((name) => /^[A-Z]/.test(name))).toHaveLength(27);
  });

  test('interactive', () => {
    const interactive = readTable(standard, 'Components')!
      .filter((row) => row.Interactive === 'yes')
      .flatMap((row) => codeSpans(row.Component));

    expect(sorted(interactive)).toEqual(sorted(states.map(({ component }) => component)));
  });
});

/** what a row's cells name and the component does not draw; on the web the browser draws the inside of its own inputs */
const notDrawn: Record<string, Part[]> = {
  'Header link': ['icon'], TextField: ['icon'], TextArea: ['icon'],
  ...(web && { DateField: ['placeholder', 'icon'], TimeField: ['placeholder', 'icon'] }),
};
const byProps: State[] = ['Disabled', 'Busy', 'Error', 'Chosen', 'Current'];

describe('completeness: Component states', () => {
  test('a subject for each row, and a row for each subject', () => {
    const rows = states.map(({ row }) => row);

    expect(new Set(rows).size).toBe(rows.length);
    expect(sorted(subjects.map(({ row }) => row))).toEqual(sorted(rows));
  });

  test.each(states)('$row: its states and its parts', ({ row, looks }) => {
    const own = subjects.filter((subject) => subject.row === row);
    const named = Object.values(looks).flatMap(({ colours, words }) =>
      [...Object.keys(colours), ...(words.has('no fill') ? ['fill'] : []), ...(words.has('mark') ? ['icon'] : [])]);
    const drawn = own.flatMap(({ parts }) => Object.keys(parts[web ? 'web' : 'ios']));

    expect(sorted([...drawn, ...(notDrawn[row] ?? [])])).toEqual(sorted(named));
    for (const state of byProps.filter((name) => looks[name])) {
      // a subject that did not know the state would draw it as Rest
      own.forEach(({ element }) => expect([state, element(state)]).not.toEqual([state, element('Rest')]));
    }
  });
});

const fields = ['TextField', 'TextArea', 'Select', 'DateField', 'TimeField'];
const each = (part: string) => fields.map((field) => `${field}.${part}`);
/** the value and the placeholder of a field: a text input draws both itself, and so does the browser's own date input */
const values = ['TextField.fill', 'TextArea.fill', 'Select.value', 'Select.placeholder']
  .concat(...['DateField', 'TimeField'].map((field) => (web ? [`${field}.fill`] : [`${field}.value`, `${field}.placeholder`])));

// the document's four rule lists, as parts: what one component draws of another is named after both
const lists = {
  'Type sizes': [
    'Screen.title', 'Button.label', 'Header.name', ...each('label'),
    'Button.reason', ...each('errorText'), ...each('reason'), 'ListRow.detail', 'Text',
    'Heading', 'Dialog.title',
    'SegmentedControl.label', 'Header.label',
    ...values, 'ListRow.title', 'ChoiceDialog.label', 'ChoiceDialog.empty', 'LinkButton.label', 'Banner.text',
    'Banner: LinkButton.label', 'Toast.message', 'Toast: LinkButton.label', 'ConfirmDialog.message', 'EmptyState.message',
    'ErrorState.message', 'LoadingState.label',
  ],
  Corners: [
    'Button.fill', 'IconButton.fill', 'DragHandle.fill', 'LinkButton.fill', 'Header.link', ...each('fill'),
    'SegmentedControl.track', 'SegmentedControl.segment', 'Card', 'Banner.root', 'Dialog.panel', 'Toast.panel', 'LoadingState.block',
    'ListRow.fill', 'ChoiceDialog.option', 'Header.root', 'Columns', 'Dialog.body', 'Toast.scroll',
  ],
  Widths: [
    'Button.fill', 'LinkButton.fill', 'IconButton.fill', 'DragHandle.fill',
    ...each('root'), ...each('fill'), 'SegmentedControl.track', 'ListRow.fill', 'ChoiceDialog.list', 'ChoiceDialog.option', 'Card',
    'Banner.root', 'LoadingState.block',
    // a Header link hugs as every link does
    'Header.link',
  ],
  Padding: [
    'Button.fill', ...each('fill'), 'ChoiceDialog.option', 'ListRow.fill', 'SegmentedControl.track', 'SegmentedControl.segment',
    'LinkButton.fill', 'Header.link', 'Banner.root', 'Toast.panel', 'IconButton.fill', 'DragHandle.fill', 'LoadingState.block',
    'Card', 'Header.root',
  ],
  'Padding, 8 beside an icon and none between segments': [
    'LinkButton.fill', 'Select.fill', ...(web ? [] : ['DateField.fill', 'TimeField.fill']), 'ChoiceDialog.option', 'ListRow.fill',
    'Banner.root', 'SegmentedControl.track',
  ],
};

describe('completeness: sizes', () => {
  const named = (partsOf: (row: (typeof sizeRows)[number]) => object | string[] | undefined) => sizeRows.flatMap((row) => {
    const parts = partsOf(row) ?? [];
    const [owner] = row.name.split(' ');

    return (Array.isArray(parts) ? parts : Object.keys(parts))
      .map((part: string) => (part.split('.')[0] === owner ? part : `${owner}: ${part}`));
  });
  const table: Record<keyof typeof lists, string[]> = {
    'Type sizes': named(({ text }) => text),
    Corners: named(({ corners }) => corners),
    Widths: named(({ width }) => width && ('hugs' in width ? [width.hugs] : width.fills)),
    Padding: named(({ padding }) => padding),
    'Padding, 8 beside an icon and none between segments': named(({ gap }) => gap),
  };

  test.each(Object.keys(lists) as (keyof typeof lists)[])('%s', (list) => {
    expect(sorted(table[list])).toEqual(sorted(lists[list]));
  });

  test('a touch target for each control', () => {
    const controls = sizeRows.filter(({ target }) => target).map(({ name }) => name.split(' ')[0]);

    expect(sorted(controls)).toEqual(sorted(states.map(({ component }) => component)));
  });
});
