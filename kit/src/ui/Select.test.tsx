import { useState, type ComponentProps } from 'react';
import { Keyboard } from 'react-native';

import { draw } from '../../test/draw';
import { mockMotion } from '../../test/motion';
import { Select, tokens, UIProvider } from '.';

type Props = ComponentProps<typeof Select>;

const { color, type } = tokens.light;
const onChange = jest.fn();
const days = [{ value: 'a', label: 'Monday' }, { value: 'b', label: 'Tuesday' }, { value: 'c', label: 'Wednesday' }];
const locked = { disabled: true, disabledReason: 'Sign in to edit.' } as const;

function Day(props: Partial<Props>) {
  const [value, setValue] = useState<string | null>('b');
  const all = { label: 'Day', options: days, value, ...props };

  return (
    <Select
      {...all as Props}
      onChange={(next) => {
        onChange(next);
        setValue(next);
      }}
    />
  );
}

const day = (props: Partial<Props> = {}) => <UIProvider appName="Fixture"><Day {...props} /></UIProvider>;

beforeEach(() => {
  mockMotion(true);
  onChange.mockReset();
});

test('C8 opening: a press', async () => {
  const dismiss = jest.spyOn(Keyboard, 'dismiss').mockClear();
  const drawn = await draw(day());
  expect([drawn.count('Dialog.panel'), dismiss.mock.calls.length]).toEqual([0, 0]);

  await drawn.press('Select.fill');

  expect(drawn.text('Dialog.title')).toBe('Day');
  expect(drawn.count('ChoiceDialog.option')).toBe(3);
  expect(dismiss).toHaveBeenCalledTimes(1);
});

test('C8 choosing', async () => {
  const drawn = await draw(day());
  await drawn.press('Select.fill');

  await drawn.press('ChoiceDialog.option', 2);

  expect(onChange.mock.calls).toEqual([['c']]);
  expect(drawn.count('Dialog.panel')).toBe(0);
  expect(drawn.text('Select.value')).toBe('Wednesday');
});

test.each(['Button.fill', 'Dialog.scrim'])('C8 leaving without choosing: %s', async (part) => {
  const drawn = await draw(day());
  await drawn.press('Select.fill');

  await drawn.press(part);

  expect(drawn.count('Dialog.panel')).toBe(0);
  expect(onChange).not.toHaveBeenCalled();
});

test('C8 options: one value twice', async () => {
  jest.spyOn(console, 'error').mockImplementation(() => {});

  await expect(draw(day({ options: [days[0], days[1], days[0]] }))).rejects.toThrow(/^Select: duplicate option at 2$/);
});

test.each([['z', undefined, 'Choose…'], [null, undefined, 'Choose…'], [null, 'Any day', 'Any day']])(
  'C8 options: the value %s with the placeholder %s',
  async (value, placeholder, shown) => {
    const drawn = await draw(day({ value, placeholder }));

    expect([drawn.count('Select.value'), drawn.text('Select.placeholder')]).toEqual([0, shown]);
    expect(['color', 'fontSize', 'lineHeight'].map((name) => drawn.style('Select.placeholder', name)))
      .toEqual([color.muted, type.body.fontSize, type.body.lineHeight]);
  },
);

test('C8 disabled', async () => {
  const drawn = await draw(day({ ...locked, error: 'Choose a day.' }));

  await drawn.press('Select.fill');

  expect(drawn.count('Dialog.panel')).toBe(0);
  expect(drawn.focusable('Select.fill')).toBe(false);
  expect([drawn.text('Select.reason'), drawn.text('Select.error')]).toEqual(['Sign in to edit.', '']);
});

test('C8 disabled: while its dialog is open', async () => {
  const drawn = await draw(day());
  await drawn.press('Select.fill');

  await drawn.update(day(locked));
  expect(drawn.count('Dialog.panel')).toBe(0);

  await drawn.update(day());
  expect(drawn.count('Dialog.panel')).toBe(0);
});

test('C8 disabled: its types', () => {
  const props = { label: 'Day', options: days, value: null, onChange };
  // @ts-expect-error disabled needs a disabledReason
  expect(<Select {...props} disabled />).toBeTruthy();
  // @ts-expect-error a Screen puts focus on its title
  expect(<Select {...props} autoFocus />).toBeTruthy();
});
