import { screen } from '@testing-library/react-native';

import { draw } from '../../test/draw';
import { DragHandle, IconButton } from '.';

test.each([
  ['IconButton', <IconButton key="1" icon="edit" label="Edit" id="move-1" onPress={() => {}} />],
  ['DragHandle', <DragHandle key="2" label="Move Breakfast" id="move-1" onPress={() => {}} />],
])('C5 id: %s', async (name, element) => {
  await draw(element);

  expect(screen.getByTestId(`${name}.fill`).props.id).toBe('move-1');
});
