import { screen } from '@testing-library/react-native';

import { draw } from '../../test/draw';
import { SegmentedControl, UIProvider } from '.';

const onChange = jest.fn();
const days = [{ value: 'a', label: 'Monday' }, { value: 'b', label: 'Tuesday' }, { value: 'c', label: 'Wednesday' }];
const control = (value: string) => (
  <UIProvider appName="Fixture"><SegmentedControl label="Which day" options={days} value={value} onChange={onChange} /></UIProvider>
);

test('C10 iOS', async () => {
  const drawn = await draw(control('a'));
  const chosen = () => screen.getAllByRole('button', { selected: true }).map(({ props }) => props.accessibilityLabel);

  expect(screen.getAllByRole('button').map(({ props }) => props.accessibilityLabel)).toEqual(['Monday', 'Tuesday', 'Wednesday']);
  expect(chosen()).toEqual(['Monday']);
  expect(screen.getAllByRole('button', { selected: false })).toHaveLength(2);
  expect(screen.getByTestId('SegmentedControl.track').props.accessible).toBeUndefined();
  expect(JSON.stringify(screen.toJSON())).not.toContain('Which day');

  await drawn.press('SegmentedControl.segment', 1);
  expect(onChange.mock.calls).toEqual([['b']]);

  await drawn.update(control('b'));
  expect(chosen()).toEqual(['Tuesday']);
});
