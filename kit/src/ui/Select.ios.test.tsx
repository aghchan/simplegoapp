import { screen } from '@testing-library/react-native';

import { draw } from '../../test/draw';
import { mockMotion } from '../../test/motion';
import { Select, UIProvider } from '.';

const days = [{ value: 'a', label: 'Monday' }, { value: 'b', label: 'Tuesday' }];

test.each([['b', 'Tuesday'], [null, 'Choose…']])('C8 what the field exposes: %s', async (value, text) => {
  mockMotion(true);
  await draw(<UIProvider appName="Fixture"><Select label="Day" options={days} value={value} onChange={() => {}} /></UIProvider>);

  const field = screen.getByRole('button');

  expect(field).toBe(screen.getByTestId('Select.fill'));
  expect(field.props.accessibilityLabel).toBe('Day');
  expect(field.props.accessibilityValue.text).toBe(text);
});
