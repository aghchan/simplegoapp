import { fireEvent, screen } from '@testing-library/react-native';

import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import { Columns, Text } from '.';

const board = <Columns label="Days"><Text>One</Text></Columns>;

test('C12 wide columns: it scrolls sideways, and a tap on a control acts while the keyboard is open', async () => {
  setDevice({ width: 1000 });
  await draw(board);

  expect(screen.getByTestId('Columns').props).toMatchObject({ horizontal: true, keyboardShouldPersistTaps: 'handled' });
});

// a field's focus event bubbles to the region, and no element here has `matches`
test('C12 wide columns: focus inside draws no ring', async () => {
  setDevice({ width: 1000 });
  const drawn = await draw(board);

  await fireEvent(screen.getByTestId('Columns'), 'focus', { currentTarget: {} });

  expect(drawn.style('Columns', 'outlineWidth')).toBe(0);
});

test('C12 narrow columns: no sideways scroll', async () => {
  setDevice({ width: 500 });
  await draw(board);

  expect(screen.getByTestId('Columns').props.horizontal).toBeUndefined();
});
