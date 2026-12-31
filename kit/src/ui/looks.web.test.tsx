import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import { enter } from '../../test/enter';
import { compareLook, partsOf } from '../../test/looks';
import { drawnLook, readStates } from '../../test/states';
import { subjects } from '../../test/subjects';
import { ListRow, UIProvider } from '.';

const states = readStates(readFileSync(join(__dirname, '../../UI_STANDARD.md'), 'utf8'));
const sets = ['Rest', 'Busy', 'Error', 'Chosen', 'Current'] as const;
const enters = ['Hover', 'Pressed', 'Focus'] as const;

// looks.test.tsx has Pressed at Rest, which iOS has too
const cases = subjects.flatMap((subject) => {
  const { looks } = states.find(({ row }) => row === subject.row)!;

  return sets.flatMap((set) => enters.flatMap((entered) => (['light', 'dark'] as const)
    .filter(() => looks[set] && looks[entered] && !(set === 'Rest' && entered === 'Pressed'))
    .map((scheme) => ({ subject, row: subject.row, looks, set, entered, scheme }))));
});

test.each(cases)('C16 $entered: $row, $set, $scheme', async ({ subject, looks, set, entered, scheme }) => {
  setDevice({ scheme });
  const drawn = await draw(<UIProvider appName="App">{subject.element(set)}</UIProvider>);
  await enter(partsOf(subject).fill!, entered);

  const { expected, found } = compareLook(drawn, subject, drawnLook(looks, set, entered), scheme);

  expect(found).toEqual(expected);
});

test("C16 Focus: a ListRow's ring is inside it", async () => {
  const drawn = await draw(<UIProvider appName="App"><ListRow title="Day 12" href="/trips/12" /></UIProvider>);
  await enter('ListRow.fill', 'Focus');

  expect(['outlineWidth', 'outlineOffset'].map((name) => drawn.style('ListRow.fill', name))).toEqual([2, -2]);
});
