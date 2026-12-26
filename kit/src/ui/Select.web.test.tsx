import { act, fireEvent, screen } from '@testing-library/react';
import { useState, type ComponentProps } from 'react';
import { Keyboard } from 'react-native';

import { drawScreen } from '../../test/app';
import { draw } from '../../test/draw';
import { enter, pressKey } from '../../test/enter.web';
import { mockMotion } from '../../test/motion';
import { Screen, Select, UIProvider } from '.';

type Props = ComponentProps<typeof Select>;

const onChange = jest.fn();
const days = [{ value: 'a', label: 'Monday' }, { value: 'b', label: 'Tuesday' }, { value: 'c', label: 'Wednesday' }];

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
const field = () => screen.getByTestId('Select.fill');
const option = (name: string) => screen.getByRole('option', { name });
const press = (key: string) => pressKey(document.activeElement as HTMLElement, key);
/** the text the field's `aria-describedby` leads to */
const description = () => document.getElementById(field().getAttribute('aria-describedby')!)!.textContent;

beforeEach(() => {
  mockMotion(true);
  onChange.mockReset();
});

test.each([['Enter', 'b', 'Tuesday'], [' ', 'b', 'Tuesday'], ['ArrowDown', 'b', 'Tuesday'], ['ArrowDown', null, 'Monday']])(
  'C8 opening: the key "%s", with the value %s',
  async (key, value, name) => {
    const dismiss = jest.spyOn(Keyboard, 'dismiss').mockClear();
    await draw(day({ value }));
    await act(async () => field().focus());

    await press(key);

    expect(screen.getByRole('dialog', { name: 'Day' })).toBeTruthy();
    expect(document.activeElement).toBe(option(name));
    expect(dismiss).toHaveBeenCalledTimes(1);
    expect(onChange).not.toHaveBeenCalled();
  },
);

test('C8 opening: ArrowDown scrolls no page, and another key opens nothing', async () => {
  await draw(day());

  // true: nothing prevented the browser's own answer
  expect(fireEvent.keyDown(field(), { key: 'ArrowUp' })).toBe(true);
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(fireEvent.keyDown(field(), { key: 'ArrowDown' })).toBe(false);
  expect(screen.getByRole('dialog')).toBeTruthy();
});

test('C8 opening: Alt and ArrowDown is left to the browser', async () => {
  await draw(day());

  expect(fireEvent.keyDown(field(), { key: 'ArrowDown', altKey: true })).toBe(true);

  expect(screen.queryByRole('dialog')).toBeNull();
});

test.each([['Enter'], [' '], ['click']])('C8 choosing: %s', async (how) => {
  await drawScreen(<Screen title="Trip"><Day /></Screen>);
  await act(async () => field().focus());
  await press('ArrowDown');
  await press('ArrowDown');

  if (how === 'click') await act(async () => void fireEvent.click(option('Wednesday')));
  else await press(how);

  expect(onChange.mock.calls).toEqual([['c']]);
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(document.activeElement).toBe(field());
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Day Wednesday' }));
});

test('C8 leaving without choosing: Escape', async () => {
  await drawScreen(<Screen title="Trip"><Day /></Screen>);
  await act(async () => field().focus());
  await press('ArrowDown');
  await press('End');

  await press('Escape');

  expect(screen.queryByRole('dialog')).toBeNull();
  expect(onChange).not.toHaveBeenCalled();
  expect(document.activeElement).toBe(field());
});

test('C8 what the field exposes', async () => {
  const drawn = await draw(day());
  expect(screen.getByRole('button', { name: 'Day Tuesday' })).toBe(field());
  expect([field().hasAttribute('aria-label'), field().getAttribute('aria-haspopup')]).toEqual([false, 'listbox']);
  expect(description()).toBe('');

  await drawn.update(day({ value: null, error: 'Choose a day.' }));

  expect(screen.getByRole('button', { name: 'Day Choose…' })).toBe(field());
  expect(description()).toBe('Error: Choose a day.');
  expect(field().hasAttribute('aria-invalid')).toBe(false);
});

test('C8 disabled: the reason is the description, and ArrowDown opens nothing', async () => {
  await draw(day({ disabled: true, disabledReason: 'Sign in to edit.' }));

  await pressKey(field(), 'ArrowDown');

  expect(screen.queryByRole('dialog')).toBeNull();
  expect(description()).toBe('Sign in to edit.');
  expect(field().matches(':disabled')).toBe(true);
});

test('C8 disabled: a field that comes back has no ring left from before', async () => {
  const drawn = await draw(day());
  await enter('Select.fill', 'Focus');
  expect(drawn.style('Select.fill', 'outlineWidth')).toBe(2);

  // a browser that takes the focus from a disabled control need not say so
  await drawn.update(day({ disabled: true, disabledReason: 'Sign in to edit.' }));
  await drawn.update(day());

  expect(drawn.style('Select.fill', 'outlineWidth')).not.toBe(2);
});
