import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import type { ReactElement } from 'react';

import { drawScreen } from '../../test/app';
import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import { enter } from '../../test/enter';
import { compareLook, partsOf } from '../../test/looks';
import { readPairs } from '../../test/standard';
import { drawnLook, readStates, type Part, type State } from '../../test/states';
import { subjects } from '../../test/subjects';
import {
  Banner, Button, ChoiceDialog, ConfirmDialog, EmptyState, ErrorState, Header, Heading, LinkButton, ListRow, LoadingState, Screen,
  Select, Text, TextField, tokens, type Tokens, UIProvider,
} from '.';

const standard = readFileSync(join(__dirname, '../../UI_STANDARD.md'), 'utf8');
const states = readStates(standard);
const looksOf = (row: string) => states.find((entry) => entry.row === row)!.looks;
const provided = (element: ReactElement) => <UIProvider appName="App">{element}</UIProvider>;

const setByProps = ['Rest', 'Disabled', 'Busy', 'Error', 'Chosen', 'Current'] as const;
const cases = subjects.flatMap((subject) => (['light', 'dark'] as const).flatMap((scheme) =>
  [...setByProps, 'Pressed' as const]
    .filter((state) => looksOf(subject.row)[state])
    .map((state) => ({ subject, row: subject.row, scheme, state }))));

test('C16 phrases', () => {
  const table = (cell: string) => [
    '## Component states', '',
    '| Component | Rest | Hover | Pressed | Focus | Disabled | Other |', '|---|---|---|---|---|---|---|',
    `| \`Button\` primary | \`text\` label | ${cell} | none | none | none | none |`,
  ].join('\n');

  expect(states.map(({ row }) => row)).toContain('Button primary');
  expect(() => readStates(table('sparkling fill'))).toThrow('unknown phrase "sparkling fill" in Button primary, Hover');
  expect(() => readStates(table('`sparkle` fill'))).toThrow('unknown phrase "`sparkle` fill" in Button primary, Hover');
  expect(() => readStates(table('as `Buton`'))).toThrow('unknown phrase "as Buton" in Button primary, Hover');
});

test('C16 phrases: a cell that copies another, and one that has no such state', () => {
  const danger = looksOf('Button danger');

  expect(danger.Pressed).toEqual({ colours: { fill: 'dangerHover' }, words: new Set() });
  expect(danger.Disabled).toEqual({ colours: { fill: 'disabledBg', label: 'disabledText' }, words: new Set(['not focusable']) });
  expect(danger.Busy).toEqual({ colours: { fill: 'disabledBg', label: 'disabledText' }, words: new Set() });
  expect(Object.keys(looksOf('IconButton'))).toEqual(['Rest', 'Hover', 'Pressed', 'Focus']);
  expect(states.filter(({ row }) => row === 'TextArea')).toEqual([expect.objectContaining({ component: 'TextArea' })]);
});

test('C16 phrases: overlaps', () => {
  const current = drawnLook(looksOf('Header link'), 'Current', 'Hover');
  const chosen = drawnLook(looksOf('SegmentedControl segment'), 'Chosen', 'Pressed');
  const error = drawnLook(looksOf('TextField'), 'Error', 'Focus');
  const busy = drawnLook(looksOf('Button primary'), 'Busy', 'Hover');

  expect(current)
    .toEqual({ colours: { label: 'text', icon: 'primaryHover' }, words: new Set(['no fill', 'strong', 'no underline']) });
  expect(chosen).toEqual({ colours: { fill: 'bg', label: 'text', border: 'border' }, words: new Set(['strong']) });
  expect([error.colours.border, error.words.has('ring')]).toEqual(['danger', true]);
  expect(busy.colours).toEqual({ fill: 'disabledBg', label: 'disabledText' });
});

test.each(cases)('C16 $state: $row, $scheme', async ({ subject, scheme, state }) => {
  setDevice({ scheme });
  const drawn = await draw(provided(subject.element(state)));
  if (state === 'Pressed') await enter(partsOf(subject).fill!, state);
  const look = state === 'Pressed' ? drawnLook(looksOf(subject.row), 'Rest', state) : drawnLook(looksOf(subject.row), state);

  const { expected, found } = compareLook(drawn, subject, look, scheme);

  expect(found).toEqual(expected);
  Object.values(partsOf(subject)).forEach((id) => expect(drawn.count(id)).toBeGreaterThan(0));
});

test.each(subjects)('C16 pairs: $row', (subject) => {
  const listed = readPairs(standard);
  const looks = looksOf(subject.row);
  const shown = (Object.keys(looks) as State[]).filter((state) => state !== 'Disabled');
  const paired = (Object.keys(partsOf(subject)) as Part[]).filter((part) => part !== 'fill');

  const used = shown.flatMap((state) => {
    const { colours } = drawnLook(looks, state);
    const backs = colours.fill ? [colours.fill] : subject.behind;

    return paired.filter((part) => colours[part]).flatMap((part) => backs.map((back) => `\`${colours[part]}\` on \`${back}\``));
  });

  expect(used).not.toEqual([]);
  expect(used.filter((pair) => !listed.includes(pair))).toEqual([]);
});

const day = { label: 'Day', options: [{ value: 'a', label: 'Monday' }], value: 'a', onChange: () => {} };
const choice = (options: typeof day.options) => (
  <ChoiceDialog open title="Day" options={options} value="a" onChoose={() => {}} onClose={() => {}} />
);
const iconSides: [name: string, element: ReactElement, control: string, order: string[], fills: string | undefined][] = [
  [
    'an external link', <LinkButton label="Airbnb" href="https://x.example" external />,
    'LinkButton.fill', ['LinkButton.label', 'LinkButton.icon'], undefined,
  ],
  ['a Select', <Select {...day} />, 'Select.fill', ['Select.value', 'Select.icon'], 'Select.value'],
  [
    'the chosen option', choice(day.options), 'ChoiceDialog.option', ['ChoiceDialog.label', 'ChoiceDialog.mark'],
    'ChoiceDialog.label',
  ],
  [
    'a ListRow that is a link', <ListRow title="Day 12" detail="Rome" href="/trips/12" />,
    'ListRow.fill', ['ListRow.words', 'ListRow.title', 'ListRow.detail', 'ListRow.icon'], 'ListRow.words',
  ],
];

// `fills`: the part that takes the rest of the width, which puts the icon at the control's end edge
test.each(iconSides.flatMap(([name, ...row]) => (['light', 'dark'] as const).map((scheme) => [name, scheme, ...row] as const)))(
  'C16 icon sides: %s, %s',
  async (_, scheme, element, control, order, fills) => {
    setDevice({ scheme });
    const drawn = await draw(provided(element));

    expect(drawn.inside(control)).toEqual(order);
    expect(['flexDirection', 'alignItems'].map((name) => drawn.style(control, name))).toEqual(['row', 'center']);
    if (fills) expect(['flexGrow', 'flexShrink'].map((name) => drawn.style(fills, name))).toEqual([1, 1]);
  },
);

const question = (
  <ConfirmDialog open title="Delete trip?" message="It has 3 days." confirmLabel="Delete" onConfirm={() => {}} onCancel={() => {}} />
);
const name = { label: 'Name', value: '', onChange: () => {} };
const field = <TextField {...name} />;
const lockedField = <TextField {...name} disabled disabledReason="Sign in to edit." />;
const textColours: [name: string, element: ReactElement, part: string, colour: keyof Tokens['color']][] = [
  [
    'the reason of a disabled button', <Button label="Save" onPress={() => {}} disabled disabledReason="Add a name first." />,
    'Button.reason', 'muted',
  ],
  ["a field's label", field, 'TextField.label', 'text'],
  ['the label of a field in error', <TextField {...name} error="Enter a name." />, 'TextField.label', 'text'],
  ["a field's error line", <TextField {...name} error="Enter a name." />, 'TextField.errorText', 'danger'],
  ['the label of a disabled field', lockedField, 'TextField.label', 'text'],
  ['the reason of a disabled field', lockedField, 'TextField.reason', 'muted'],
  ['a link that is no address', <LinkButton label="Site" href="www.example.com" external />, 'Text', 'text'],
  ['a Heading', <Heading>Days</Heading>, 'Heading', 'text'],
  ["the app's name", <Header links={[]} />, 'Header.name', 'text'],
  ["a dialog's title", question, 'Dialog.title', 'text'],
  ["a ConfirmDialog's message", question, 'ConfirmDialog.message', 'text'],
  ['the label of a disabled Select', <Select {...day} disabled disabledReason="Sign in to edit." />, 'Select.label', 'text'],
  ['a ChoiceDialog with no options', choice([]), 'ChoiceDialog.empty', 'text'],
  ["a ListRow's detail", <ListRow title="Day 12" detail="Rome" onPress={() => {}} />, 'ListRow.detail', 'muted'],
  ["a Banner's text", <Banner word="Offline." />, 'Banner.text', 'bannerText'],
  ["an EmptyState's message", <EmptyState message="No trips yet." />, 'EmptyState.message', 'muted'],
  [
    "an ErrorState's message", <ErrorState message="Couldn't load your trips." action={{ label: 'Try again', onPress: () => {} }} />,
    'ErrorState.message', 'text',
  ],
  ["a LoadingState's label", <LoadingState label="Loading trips…" />, 'LoadingState.label', 'muted'],
];

test.each(textColours.flatMap((row) => (['light', 'dark'] as const).map((scheme) => [...row, scheme] as const)))(
  'C16 text colours: %s',
  async (_, element, part, colour, scheme) => {
    setDevice({ scheme });
    const drawn = await draw(provided(element));

    expect(drawn.style(part, 'color')).toBe(tokens[scheme].color[colour]);
  },
);

test.each(['light', 'dark'] as const)('C16 what the states and a Banner fill or stroke, %s', async (scheme) => {
  setDevice({ scheme });
  const { color } = tokens[scheme];
  const drawn = await draw(provided(
    <>
      <Banner word="Offline." />
      <ErrorState message="Couldn't load your trips." action={{ label: 'Try again', onPress: () => {} }} />
      <LoadingState label="Loading trips…" />
    </>,
  ));

  expect(drawn.style('Banner.root', 'backgroundColor')).toBe(color.bannerBg);
  expect(drawn.stroke('ErrorState.icon')).toBe(color.danger);
  expect(drawn.style('LoadingState.block', 'backgroundColor')).toBe(color.surfaceHover);
});

// a Screen needs a router around it, which the elements above do without
test.each(['light', 'dark'] as const)('C16 text colours: the title of a Screen, %s', async (scheme) => {
  setDevice({ scheme });
  const drawn = await drawScreen(<Screen title="Trips"><Text>Breakfast</Text></Screen>);

  expect(drawn.style('Screen.title', 'color')).toBe(tokens[scheme].color.text);
});
