import { readFileSync } from 'fs';
import { join } from 'path';

import { drawScreen } from '../../test/app';
import { lint } from '../../test/lint';
import { Gallery } from './Gallery';

test('G1 lint', async () => {
  const text = readFileSync(join(__dirname, 'Gallery.tsx'), 'utf8');

  expect(await lint(text, 'src/gallery/Gallery.tsx')).toEqual([]);
});

test('G1 overlays: the first DateField opens a dialog with "Clear"', async () => {
  const drawn = await drawScreen(<Gallery />);
  const before = drawn.count('Button.label');

  await drawn.press('DateField.fill');

  expect(drawn.count('DateField.picker')).toBe(1);
  const labels = Array.from({ length: drawn.count('Button.label') }, (_, index) => drawn.text('Button.label', index));
  expect(drawn.count('Button.label')).toBe(before + 3);
  expect(labels).toEqual(expect.arrayContaining(['Cancel', 'Clear', 'Done']));
});
