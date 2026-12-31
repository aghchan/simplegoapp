import type { ComponentProps } from 'react';
import { Keyboard } from 'react-native';

import { holdClock, pass } from '../../test/clock';
import { draw } from '../../test/draw';
import { mockMotion } from '../../test/motion';
import { ChoiceDialog, tokens, UIProvider } from '.';

type Props = ComponentProps<typeof ChoiceDialog>;

const { motion, size, space } = tokens.light;
const onChoose = jest.fn();
const onClose = jest.fn();
const days = [{ value: 'a', label: 'Monday' }, { value: 'b', label: 'Tuesday' }, { value: 'c', label: 'Wednesday' }];
const asked = (props: Partial<Props> = {}) => (
  <UIProvider appName="Fixture">
    <ChoiceDialog open title="Move Breakfast" options={days} value="b" onChoose={onChoose} onClose={onClose} {...props} />
  </UIProvider>
);

beforeEach(() => {
  mockMotion(true);
  onChoose.mockReset();
  onClose.mockReset();
});

afterEach(() => jest.useRealTimers());

test('C8 opening: a ChoiceDialog', async () => {
  const dismiss = jest.spyOn(Keyboard, 'dismiss').mockClear();
  const drawn = await draw(asked({ open: false }));
  expect([drawn.count('Dialog.panel'), dismiss.mock.calls.length]).toEqual([0, 0]);

  await drawn.update(asked());

  expect(dismiss).toHaveBeenCalledTimes(1);
  expect(drawn.text('Dialog.title')).toBe('Move Breakfast');
  expect([0, 1, 2].map((index) => drawn.text('ChoiceDialog.label', index))).toEqual(['Monday', 'Tuesday', 'Wednesday']);
  expect(drawn.inside('Dialog.buttons').filter((part) => part === 'Button.fill')).toHaveLength(1);
  expect(drawn.text('Button.fill')).toBe('Cancel');
  expect(drawn.style('Button.fill', 'backgroundColor')).toBe(tokens.light.color.surface);
});

test('C8 choosing: onChoose runs before onClose', async () => {
  const drawn = await draw(asked());

  await drawn.press('ChoiceDialog.option', 2);

  expect([onChoose.mock.calls, onClose.mock.calls]).toEqual([[['c']], [[]]]);
  expect(onChoose.mock.invocationCallOrder[0]).toBeLessThan(onClose.mock.invocationCallOrder[0]);
});

test.each(['Button.fill', 'Dialog.scrim'])('C8 leaving without choosing: a ChoiceDialog, %s', async (part) => {
  const drawn = await draw(asked());

  await drawn.press(part);

  expect(onClose.mock.calls).toEqual([[]]);
  expect(onChoose).not.toHaveBeenCalled();
});

test('C8 choose once while leaving', async () => {
  mockMotion(false);
  holdClock();
  const drawn = await draw(asked());
  await drawn.press('ChoiceDialog.option', 0);
  await drawn.update(asked({ open: false, value: 'a' }));
  await pass(motion.exit - 1);

  await drawn.press('ChoiceDialog.option', 2);
  await drawn.press('Button.fill');
  await drawn.press('Dialog.scrim');

  expect(drawn.count('Dialog.panel')).toBe(1);
  expect([onChoose.mock.calls, onClose.mock.calls]).toEqual([[['a']], [[]]]);

  await pass(1);
  expect(drawn.count('Dialog.panel')).toBe(0);
});

describe('C8 options', () => {
  const twice = [days[0], days[1], days[0]];

  test.each([true, false])('one value twice, open: %s', async (open) => {
    jest.spyOn(console, 'error').mockImplementation(() => {});

    await expect(draw(asked({ open, options: twice }))).rejects.toThrow(/^ChoiceDialog: duplicate option at 2$/);
  });

  test('none', async () => {
    const { color, type, weight } = tokens.light;
    const drawn = await draw(asked({ options: [] }));

    expect(drawn.count('ChoiceDialog.option')).toBe(0);
    expect(drawn.text('ChoiceDialog.empty')).toBe('Nothing to choose.');
    expect(['fontSize', 'lineHeight', 'fontWeight', 'color'].map((name) => drawn.style('ChoiceDialog.empty', name)))
      .toEqual([type.body.fontSize, type.body.lineHeight, weight.regular, color.text]);
  });

  test('more than the ceiling', async () => {
    const drawn = await draw(asked({ options: Array.from({ length: 51 }, (_, index) => ({ value: `${index}`, label: `Day ${index}` })) }));

    expect(drawn.count('ChoiceDialog.option')).toBe(51);
  });

  test('a value that is none of them', async () => {
    const drawn = await draw(asked({ value: 'z' }));

    expect([0, 1, 2].map((index) => drawn.inside('ChoiceDialog.mark', index))).toEqual([[], [], []]);
    expect([0, 1, 2].map((index) => drawn.stroke('ChoiceDialog.mark', index))).toEqual([undefined, undefined, undefined]);
  });
});

test('C8 mark', async () => {
  const drawn = await draw(asked());

  // the chosen one draws its icon in the same room
  for (const index of [0, 1, 2]) {
    expect(drawn.inside('ChoiceDialog.option', index)).toEqual(['ChoiceDialog.label', 'ChoiceDialog.mark']);
    expect(drawn.style('ChoiceDialog.mark', 'width', index)).toBe(size.icon);
    expect(drawn.style('ChoiceDialog.option', 'gap', index)).toBe(space[8]);
    expect(['flexGrow', 'flexShrink'].map((name) => drawn.style('ChoiceDialog.label', name, index))).toEqual([1, 1]);
  }
  expect([0, 1, 2].map((index) => drawn.stroke('ChoiceDialog.mark', index))).toEqual([undefined, tokens.light.color.text, undefined]);
});
