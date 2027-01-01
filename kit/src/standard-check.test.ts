import { readFileSync } from 'fs';
import { join } from 'path';

import { checkInventory } from './standard-check';

const document = readFileSync(join(__dirname, '../UI_STANDARD.md'), 'utf8');

const kitExports = [
  'UIProvider', 'Screen', 'Header', 'Heading', 'Text', 'Icon', 'Button', 'IconButton', 'DragHandle', 'LinkButton',
  'TextField', 'TextArea', 'Select', 'DateField', 'TimeField', 'SegmentedControl', 'Card', 'ListRow', 'Banner', 'Stack',
  'Row', 'Columns', 'ConfirmDialog', 'ChoiceDialog', 'EmptyState', 'ErrorState', 'LoadingState',
];

function addendum(components: string[], states: string[]): string {
  return [
    '# An addendum',
    '',
    '## Components',
    '',
    '| Component | For | Interactive |',
    '|---|---|---|',
    ...components,
    '',
    '## Component states',
    '',
    '| Component | Rest | Hover | Pressed | Focus | Disabled | Other |',
    '|---|---|---|---|---|---|---|',
    ...states.map((cell) => `| ${cell} | \`bg\` fill | none | none | ring | none | none |`),
  ].join('\n');
}

const dayColumn = '| `DayColumn` | a day of `Card`s | yes |';
const travelLine = '| `TravelLine` | the way between two stops | no |';

function without(line: RegExp): string {
  const kept = document.split('\n').filter((row) => !line.test(row));
  expect(kept).toHaveLength(document.split('\n').length - 1);

  return kept.join('\n');
}

describe('UI4', () => {
  test('a full addendum', () => {
    const text = addendum([dayColumn, travelLine], ['`DayColumn`']);

    expect(checkInventory(text, ['DayColumn', 'TravelLine', 'helper'])).toEqual([]);
  });

  test('an export with no row', () => {
    expect(checkInventory(addendum([dayColumn], ['`DayColumn`']), ['DayColumn', 'TravelLine'])).toEqual([
      expect.stringContaining('`TravelLine`'),
    ]);
  });

  test('a row with no export', () => {
    expect(checkInventory(addendum([dayColumn, travelLine], ['`DayColumn`']), ['DayColumn'])).toEqual([
      expect.stringContaining('`TravelLine`'),
    ]);
  });

  test('an interactive row with no states row', () => {
    expect(checkInventory(addendum([dayColumn, travelLine], []), ['DayColumn', 'TravelLine'])).toEqual([
      expect.stringContaining('`DayColumn`'),
    ]);
  });

  test('no states table', () => {
    const [components] = addendum([dayColumn], []).split('## Component states');

    expect(checkInventory(components, ['DayColumn'])).toEqual([expect.stringContaining('`DayColumn`')]);
  });

  test('whole names only', () => {
    const rows = ['| `Button` | an action | yes |', '| `IconButton` | an action as an icon | yes |'];

    expect(checkInventory(addendum(rows, ['`IconButton`']), ['Button', 'IconButton'])).toEqual([
      expect.stringContaining('`Button`'),
    ]);
  });

  test('a first cell with several names', () => {
    const names = ['TextField', 'TextArea', 'Button'];
    const rows = names.map((name) => `| \`${name}\` | a control | yes |`);

    expect(checkInventory(addendum(rows, ['`TextField`, `TextArea`', '`Button` primary']), names)).toEqual([]);
  });

  test('two components in one row', () => {
    const rows = ['| `DayColumn`, `TravelLine` | a day | no |'];

    expect(checkInventory(addendum(rows, []), ['DayColumn', 'TravelLine'])).toContain(
      'Components row 1 must name one component',
    );
  });

  test('a row with no name in backticks', () => {
    expect(checkInventory(addendum([dayColumn, '| TravelLine | a line | no |'], ['`DayColumn`']), ['DayColumn'])).toEqual([
      'Components row 2 must name one component',
    ]);
  });

  test('Interactive of Yes', () => {
    const rows = ['| `DayColumn` | a day | Yes |'];

    expect(checkInventory(addendum(rows, ['`DayColumn`']), ['DayColumn'])).toContain(
      'Components row 1: Interactive must be yes or no',
    );
  });

  test('no table', () => {
    expect(checkInventory('# An addendum\n\n## Components\n\nNone yet.', ['DayColumn'])).toEqual(['no Components table']);
  });
});

describe('UI3 fixtures', () => {
  test('the document as it stands', () => {
    expect(kitExports).toHaveLength(27);
    expect(checkInventory(document, kitExports)).toEqual([]);
  });

  test('one export added', () => {
    expect(checkInventory(document, [...kitExports, 'Tabs'])).toEqual([expect.stringContaining('`Tabs`')]);
  });

  test("one row's export taken away", () => {
    expect(checkInventory(document, kitExports.filter((name) => name !== 'Card'))).toEqual([
      expect.stringContaining('`Card`'),
    ]);
  });

  test('the `Header` link row taken away', () => {
    expect(checkInventory(without(/^\| `Header` link \|/), kitExports)).toEqual([expect.stringContaining('`Header`')]);
  });
});
