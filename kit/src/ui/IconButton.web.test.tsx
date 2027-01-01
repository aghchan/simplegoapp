import { screen } from '@testing-library/react';

import { draw } from '../../test/draw';
import { pressKey } from '../../test/enter.web';
import { DragHandle, IconButton } from '.';

const onPress = jest.fn();
const controls = [
  ['IconButton', <IconButton key="1" icon="edit" label="Edit" id="move-1" onPress={onPress} />, 'pointer'],
  ['DragHandle', <DragHandle key="2" label="Move Breakfast" id="move-1" onPress={onPress} />, 'grab'],
] as const;

beforeEach(() => onPress.mockClear());

test.each(controls)('C5 press: %s, Enter', async (_, element) => {
  await draw(element);

  await pressKey(screen.getByRole('button'), 'Enter');

  expect(onPress).toHaveBeenCalledTimes(1);
});

test.each(controls)('C5 id: %s', async (name, element) => {
  await draw(element);

  expect(document.getElementById('move-1')).toBe(screen.getByTestId(`${name}.fill`));
});

test.each(controls)('C5 cursor: %s', async (name, element, cursor) => {
  const drawn = await draw(element);

  expect(drawn.style(`${name}.fill`, 'cursor')).toBe(cursor);
});
