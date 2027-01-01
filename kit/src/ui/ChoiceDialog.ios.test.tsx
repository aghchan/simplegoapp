import { screen } from '@testing-library/react-native';
import { ScrollView } from 'react-native';

import { draw } from '../../test/draw';
import { mockMotion } from '../../test/motion';
import { ChoiceDialog, UIProvider } from '.';

type Measured = (x: number, y: number, width: number, height: number) => void;

const { measureLayout, measureInWindow } = jest.requireActual<{ default: Record<'measureLayout' | 'measureInWindow', jest.Mock> }>(
  '@react-native/jest-preset/jest/MockNativeMethods',
).default;
const press = () => {};
const days = [{ value: 'a', label: 'Monday' }, { value: 'b', label: 'Tuesday' }, { value: 'c', label: 'Wednesday' }];

beforeEach(() => {
  mockMotion(true);
  [measureLayout, measureInWindow].forEach((mock) => mock.mockReset());
});

test('C8 roles', async () => {
  await draw(
    <UIProvider appName="Fixture"><ChoiceDialog open title="Day" options={days} value="b" onChoose={press} onClose={press} /></UIProvider>,
  );

  expect(screen.getAllByRole('button', { name: /day$/ }).map(({ props }) => props.accessibilityLabel))
    .toEqual(['Monday', 'Tuesday', 'Wednesday']);
  expect(screen.getAllByRole('button', { selected: true })).toEqual([screen.getByRole('button', { name: 'Tuesday' })]);
  expect(screen.getAllByRole('button', { name: /day$/, selected: false })).toHaveLength(2);
});

test('C8 in view', async () => {
  const scrollTo = (ScrollView.prototype.scrollTo as unknown as jest.Mock).mockClear();
  const fifty = Array.from({ length: 50 }, (_, index) => ({ value: `${index + 1}`, label: `Day ${index + 1}` }));
  measureLayout.mockImplementation((_: unknown, measured: Measured) => measured(0, 44 * 44, 240, 44));
  measureInWindow.mockImplementation((measured: Measured) => measured(16, 100, 240, 200));
  const element = (open: boolean) => (
    <UIProvider appName="Fixture">
      <ChoiceDialog open={open} title="Day" options={fifty} value="45" onChoose={press} onClose={press} />
    </UIProvider>
  );
  const drawn = await draw(element(false));
  expect(scrollTo).not.toHaveBeenCalled();

  await drawn.update(element(true));

  // what was measured is the chosen option
  expect(measureLayout.mock.contexts.map(({ props }) => [props.testID, props.accessibilityLabel]))
    .toEqual([['ChoiceDialog.option', 'Day 45']]);
  expect(scrollTo.mock.calls).toEqual([[{ y: 45 * 44 - 200, animated: false }]]);
});
