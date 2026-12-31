import { act, fireEvent, screen } from '@testing-library/react';
import { useState } from 'react';

import { draw } from '../../test/draw';
import { pressKey } from '../../test/enter.web';
import { SegmentedControl, UIProvider } from '.';

const onChange = jest.fn();
const days = [{ value: 'a', label: 'Monday' }, { value: 'b', label: 'Tuesday' }, { value: 'c', label: 'Wednesday' }];

function View({ start }: { start: string }) {
  const [value, setValue] = useState(start);

  return (
    <SegmentedControl
      label="Day"
      options={days}
      value={value}
      onChange={(next) => {
        onChange(next);
        setValue(next);
      }}
    />
  );
}

const drawView = (start: string) => draw(<UIProvider appName="Fixture"><View start={start} /></UIProvider>);
const segment = (name: string) => screen.getByRole('radio', { name });
const each = (attribute: string) => screen.getAllByRole('radio').map((found) => found.getAttribute(attribute));

beforeEach(() => onChange.mockReset());

test('C10 roles', async () => {
  await drawView('b');

  expect(screen.getByRole('radiogroup', { name: 'Day' })).toBe(screen.getByTestId('SegmentedControl.track'));
  expect(screen.getAllByRole('radio').map((found) => found.textContent)).toEqual(['Monday', 'Tuesday', 'Wednesday']);
  expect(each('aria-checked')).toEqual(['false', 'true', 'false']);
  expect(each('aria-selected')).toEqual([null, null, null]);
  expect(each('tabindex')).toEqual(['-1', '0', '-1']);
});

test('C10 choosing: a click', async () => {
  await drawView('a');

  await act(async () => void fireEvent.click(segment('Wednesday')));

  expect(onChange.mock.calls).toEqual([['c']]);
  expect(each('aria-checked')).toEqual(['false', 'false', 'true']);
});

test.each([
  ['a', 'ArrowRight', 'b', 'Tuesday'], ['b', 'ArrowLeft', 'a', 'Monday'],
  ['c', 'ArrowRight', 'a', 'Monday'], ['a', 'ArrowLeft', 'c', 'Wednesday'],
  ['a', 'ArrowDown', 'b', 'Tuesday'], ['a', 'ArrowUp', 'c', 'Wednesday'],
])('C10 choosing: from %s, %s', async (start, key, value, name) => {
  await drawView(start);
  const from = document.querySelector<HTMLElement>('[role="radio"][tabindex="0"]')!;
  await act(async () => from.focus());

  await pressKey(from, key);

  expect(onChange.mock.calls).toEqual([[value]]);
  expect(document.activeElement).toBe(segment(name));
  expect(segment(name).tabIndex).toBe(0);
});

test('C10 choosing: an arrow scrolls no page, and one the browser has a use for is left to it', async () => {
  await drawView('a');

  // true: nothing prevented the browser's own answer
  expect(fireEvent.keyDown(segment('Monday'), { key: 'ArrowLeft', altKey: true })).toBe(true);
  expect(fireEvent.keyDown(segment('Monday'), { key: 'Tab' })).toBe(true);
  expect(onChange).not.toHaveBeenCalled();
  expect(fireEvent.keyDown(segment('Monday'), { key: 'ArrowDown' })).toBe(false);
});

test.each([['Enter'], [' ']])('C10 choosing: the key "%s"', async (key) => {
  await drawView('a');

  await pressKey(segment('Tuesday'), key);

  expect(onChange.mock.calls).toEqual([['b']]);
});
