import { act, fireEvent, screen } from '@testing-library/react-native';
import { ScrollView } from 'react-native';

import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import { Columns, Text } from '.';

const board = <Columns label="Days"><Text>One</Text></Columns>;

test('C12 wide columns: it scrolls sideways, and a tap on a control acts while the keyboard is open', async () => {
  setDevice({ width: 1000 });
  await draw(board);

  expect(screen.getByTestId('Columns').props).toMatchObject({
    horizontal: true, scrollEnabled: true, keyboardShouldPersistTaps: 'handled',
  });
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

  // a drag on it is the page's, and so is a tap on the status bar
  expect(screen.getByTestId('Columns').props).toMatchObject({ horizontal: false, scrollEnabled: false, scrollsToTop: false });
});

test('C12 crossing the breakpoint: a board that was scrolled is not left off to the side', async () => {
  setDevice({ width: 1000 });
  await draw(board);
  const scrollTo = (ScrollView.prototype.scrollTo as unknown as jest.Mock).mockClear();

  await act(async () => setDevice({ width: 500 }));

  expect(scrollTo.mock.calls).toEqual([[{ x: 0, y: 0, animated: false }]]);
});
