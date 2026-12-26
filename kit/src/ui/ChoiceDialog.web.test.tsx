import { act, createEvent, fireEvent, screen } from '@testing-library/react';
import { useState, type ComponentProps } from 'react';

import { drawScreen } from '../../test/app';
import { draw } from '../../test/draw';
import { pressKey } from '../../test/enter.web';
import { mockMotion } from '../../test/motion';
import { ChoiceDialog, DragHandle, Screen, tokens, UIProvider } from '.';

type Props = ComponentProps<typeof ChoiceDialog>;

const { color, weight } = tokens.light;
const onChoose = jest.fn();
const onClose = jest.fn();
const days = [{ value: 'a', label: 'Monday' }, { value: 'b', label: 'Tuesday' }, { value: 'c', label: 'Wednesday' }];
const fifty = Array.from({ length: 50 }, (_, index) => ({ value: `${index + 1}`, label: `Day ${index + 1}` }));
const asked = (props: Partial<Props> = {}) => (
  <UIProvider appName="Fixture">
    <button data-testid="outside">Outside</button>
    <ChoiceDialog open title="Move Breakfast" options={days} value="b" onChoose={onChoose} onClose={onClose} {...props} />
  </UIProvider>
);
const option = (name: string) => screen.getByRole('option', { name });
const cancel = () => screen.getByRole('button', { name: 'Cancel' });
const body = () => screen.getByTestId('Dialog.body');
const focused = () => document.activeElement?.textContent;
const press = (key: string) => pressKey(document.activeElement as HTMLElement, key);

beforeEach(() => {
  mockMotion(true);
  onChoose.mockReset();
  onClose.mockReset();
});

afterEach(() => jest.restoreAllMocks());

test.each([['b', 'Tuesday'], [null, 'Monday'], ['z', 'Monday']])('C8 opening: where focus starts with %s', async (value, name) => {
  await draw(asked({ value }));

  expect(document.activeElement).toBe(option(name));
});

test('C8 keys', async () => {
  await draw(asked({ value: null }));
  const walk = async (...keys: string[]) => {
    const seen = [];
    for (const key of keys) {
      await press(key);
      seen.push(focused());
    }

    return seen;
  };

  expect(await walk('ArrowDown', 'ArrowDown', 'ArrowDown')).toEqual(['Tuesday', 'Wednesday', 'Wednesday']);
  expect(await walk('ArrowUp', 'ArrowUp', 'ArrowUp')).toEqual(['Tuesday', 'Monday', 'Monday']);
  expect(await walk('End', 'Home')).toEqual(['Wednesday', 'Monday']);
  expect([onChoose, onClose].map((called) => called.mock.calls.length)).toEqual([0, 0]);
});

test('C8 keys: one that moves focus or chooses scrolls nothing, and the browser keeps its own', async () => {
  await draw(asked({ value: 'c' }));
  // false: the browser's own answer was prevented
  const left = (key: string, held = {}) => {
    const event = createEvent.keyDown(document.activeElement!, { key, ...held });
    act(() => void fireEvent(document.activeElement!, event));

    return !event.defaultPrevented;
  };

  expect(['ArrowDown', 'End', ' '].map((key) => left(key))).toEqual([false, false, false]);
  expect(['ArrowLeft', 'Tab', 'x'].map((key) => left(key))).toEqual([true, true, true]);
  expect(left('ArrowUp', { altKey: true })).toBe(true);
  expect(focused()).toBe('Wednesday');
});

test.each([['Enter'], [' ']])('C8 choosing: the key "%s"', async (key) => {
  await draw(asked());
  await press('ArrowDown');

  await press(key);

  expect([onChoose.mock.calls, onClose.mock.calls]).toEqual([[['c']], [[]]]);
  expect(onChoose.mock.invocationCallOrder[0]).toBeLessThan(onClose.mock.invocationCallOrder[0]);
});

// the Enter that opened the dialog is still down when focus is on an option
test.each([['Enter'], [' ']])('C8 choosing: not by "%s" that was held down before', async (key) => {
  await draw(asked());

  await act(async () => {
    fireEvent.keyDown(option('Tuesday'), { key, repeat: true });
    fireEvent.keyUp(option('Tuesday'), { key });
  });

  expect(onChoose).not.toHaveBeenCalled();
});

test('C8 leaving without choosing: Escape', async () => {
  await draw(asked());

  await press('Escape');

  expect(onClose.mock.calls).toEqual([[]]);
  expect(onChoose).not.toHaveBeenCalled();
});

test('C8 choose once while leaving: the keys', async () => {
  mockMotion(false);
  const drawn = await draw(asked());
  await drawn.update(asked({ open: false }));

  await press('Enter');
  await press('ArrowDown');
  await press('Escape');

  expect(document.activeElement).toBe(option('Tuesday'));
  expect([onChoose, onClose].map((called) => called.mock.calls.length)).toEqual([0, 0]);
});

test('C8 choose once while leaving: opened again, it starts on the chosen option', async () => {
  mockMotion(false);
  const drawn = await draw(asked());
  await press('End');
  await drawn.update(asked({ open: false }));

  await drawn.update(asked({ value: 'a' }));

  expect(document.activeElement).toBe(option('Monday'));
  expect(option('Monday').tabIndex).toBe(0);
});

test('C8 focus: it comes back inside, from "Cancel" to the option that last had it', async () => {
  await draw(asked());
  await press('ArrowDown');
  const leave = () => act(async () => screen.getByTestId('outside').focus());

  await leave();
  expect(document.activeElement).toBe(cancel());

  await leave();
  expect(document.activeElement).toBe(option('Wednesday'));
});

/** a screen whose handle opens the dialog; with `moves`, choosing draws the handle anew in the day it chose */
function Plan({ moves }: { moves: boolean }) {
  const [open, setOpen] = useState(false);
  const [day, setDay] = useState('a');

  return (
    <Screen title="Plan">
      <div key={moves ? day : 'still'}><DragHandle id="move-1" label="Move Breakfast" onPress={() => setOpen(true)} /></div>
      <ChoiceDialog open={open} title="Move Breakfast" options={days} value={day} onChoose={setDay} onClose={() => setOpen(false)} />
    </Screen>
  );
}

test.each([[true, 'remounted'], [false, 'still there']])('C8 focus: the opener, %s: %s', async (moves) => {
  await drawScreen(<Plan moves={moves} />);
  const before = screen.getByRole('button', { name: 'Move Breakfast' });
  await act(async () => before.focus());
  await pressKey(before, 'Enter');
  await press('ArrowDown');

  await press('Enter');

  const after = screen.getByRole('button', { name: 'Move Breakfast' });
  expect(after === before).toBe(!moves);
  expect(document.activeElement).toBe(after);
});

test('C8 roles', async () => {
  const drawn = await draw(asked());
  const list = screen.getByRole('listbox', { name: 'Move Breakfast' });
  const options = screen.getAllByRole('option');

  expect(options.map((found) => list.contains(found))).toEqual([true, true, true]);
  expect(options.map((found) => found.getAttribute('aria-selected'))).toEqual(['false', 'true', 'false']);
  expect(options.map((found) => found.querySelector('svg')?.getAttribute('stroke'))).toEqual([undefined, color.text, undefined]);
  expect([0, 1, 2].map((index) => drawn.style('ChoiceDialog.label', 'fontWeight', index)))
    .toEqual([weight.regular, weight.strong, weight.regular]);
});

test('C8 options: none', async () => {
  await draw(asked({ options: [] }));

  expect(document.activeElement).toBe(cancel());
  expect(screen.queryByRole('listbox')).toBeNull();
});

test('C8 in view', async () => {
  // jsdom has no layout: each option is 44 high, and the body shows 200
  const place = (element: HTMLElement) => {
    const index = fifty.findIndex(({ label }) => element.role === 'option' && element.textContent === label);
    if (index >= 0) return [index * 44, 44];

    return element.dataset.testid === 'Dialog.body' ? [0, 200] : [0, 0];
  };
  jest.spyOn(HTMLElement.prototype, 'offsetTop', 'get').mockImplementation(function read(this: HTMLElement) { return place(this)[0]; });
  jest.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockImplementation(function read(this: HTMLElement) { return place(this)[1]; });
  jest.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function read(this: HTMLElement) {
    return new DOMRect(0, 0, 240, place(this)[1]);
  });

  await draw(asked({ options: fifty, value: '45' }));
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 20));
  });

  expect(body().scrollTop).toBe(45 * 44 - 200);
});

describe('C8 tab order', () => {
  /** what Tab reaches in the dialog, in its order: jsdom moves no focus on Tab */
  const stops = () => [...screen.getByRole('dialog').querySelectorAll<HTMLElement>('*')].filter(({ tabIndex }) => tabIndex >= 0);

  test.each(['with a body that fits', 'with one that overflows'])('%s', async (name) => {
    if (name.endsWith('overflows')) {
      jest.spyOn(Element.prototype, 'clientHeight', 'get').mockReturnValue(200);
      jest.spyOn(Element.prototype, 'scrollHeight', 'get').mockReturnValue(2200);
    }
    await draw(asked({ options: fifty, value: '45' }));
    expect(stops()).toEqual([option('Day 45'), cancel()]);

    await press('ArrowDown');

    expect(document.activeElement).toBe(option('Day 46'));
    expect(stops()).toEqual([option('Day 46'), cancel()]);
    expect(body().hasAttribute('tabindex')).toBe(false);

    await act(async () => cancel().focus());
    expect(stops()).toEqual([option('Day 46'), cancel()]);
  });
});
