import { act, type ComponentProps } from 'react';
import { Easing, Keyboard, Platform } from 'react-native';

import { drawScreen } from '../../test/app';
import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import type { Drawn } from '../../test/drawn';
import { setInsets } from '../../test/mocks';
import { mockMotion, recordTimings } from '../../test/motion';
import { floating, shadowOf } from '../../test/shadow';
import { ConfirmDialog, Screen, Text, tokens, UIProvider } from '.';

type Props = ComponentProps<typeof ConfirmDialog>;

const { color, line, motion, radius, space, type } = tokens.light;
const onConfirm = jest.fn();
const onCancel = jest.fn();
const cancel = 0;
const confirm = 1;

const asked = (props: Partial<Props> = {}) => {
  const all = { open: true, title: 'Delete trip?', message: 'It has 3 days.', confirmLabel: 'Delete', onConfirm, onCancel, ...props };

  return <UIProvider appName="Fixture"><ConfirmDialog {...all as Props} /></UIProvider>;
};
const styles = (drawn: Drawn, part: string, names: string[], index = 0) => names.map((name) => drawn.style(part, name, index));
const looks = (drawn: Drawn, index: number) => [
  drawn.style('Button.fill', 'backgroundColor', index), drawn.style('Button.label', 'color', index),
];
const pass = (ms: number) => act(async () => jest.advanceTimersByTime(ms));

/** motion on, and the timers in the test's hands */
function movingClock(): void {
  mockMotion(false);
  jest.useFakeTimers({ doNotFake: ['queueMicrotask', 'nextTick', 'setImmediate'] });
}

beforeEach(() => {
  mockMotion(true);
  onConfirm.mockReset();
  onCancel.mockReset();
});

afterEach(() => jest.useRealTimers());

test('C13 opening', async () => {
  const dismiss = jest.spyOn(Keyboard, 'dismiss').mockClear();
  const drawn = await draw(asked({ open: false }));
  expect(dismiss).not.toHaveBeenCalled();
  expect(drawn.count('Dialog.panel')).toBe(0);

  await drawn.update(asked());
  await drawn.update(asked({ error: 'No network.' }));

  expect(dismiss).toHaveBeenCalledTimes(1);
  expect(drawn.text('Dialog.title')).toBe('Delete trip?');
  expect(drawn.semantics('Dialog.title').role).toBe('heading');
  if (Platform.OS === 'web') expect(drawn.semantics('Dialog.title').level).toBe(2);
  expect(drawn.text('ConfirmDialog.message')).toBe('It has 3 days.');
  expect([drawn.text('Button.fill', cancel), drawn.text('Button.fill', confirm)]).toEqual(['Cancel', 'Delete']);
});

test.each([[320, 288], [512, 480], [1000, 480]])('C13 geometry: the width at %i', async (width, expected) => {
  setDevice({ width });
  const drawn = await draw(asked());

  expect(drawn.style('Dialog.panel', 'width')).toBe(expected);
});

test('C13 geometry', async () => {
  const drawn = await draw(asked());
  const body = drawn.inside('Dialog.body');

  expect(styles(drawn, 'Dialog.panel', ['paddingTop', 'paddingRight', 'paddingBottom', 'paddingLeft'])).toEqual([24, 24, 24, 24]);
  expect(drawn.style('Dialog.title', 'marginBottom')).toBe(space[16]);
  expect(drawn.style('Dialog.buttons', 'marginTop')).toBe(space[24]);
  expect(drawn.inside('Dialog.buttons')[0]).toBe('Row');
  expect(drawn.style('Row', 'gap')).toBe(space[8]);
  expect(body).toContain('ConfirmDialog.message');
  expect(body).not.toContain('Button.fill');
  expect(drawn.inside('Dialog.buttons').filter((part) => part === 'Button.fill')).toHaveLength(2);
  // the body alone gives way when the panel is at its greatest height
  expect(styles(drawn, 'Dialog.body', ['flexGrow', 'flexShrink'])).toEqual([0, 1]);
  expect(drawn.style('Dialog.panel', 'maxHeight')).toBe(592);
});

test('C13 geometry: inside the safe area', async () => {
  setInsets({ top: 47, bottom: 34 });
  const drawn = await draw(asked());

  expect(drawn.style('Dialog.panel', 'maxHeight')).toBe(511);
  expect(styles(drawn, 'Dialog.space', ['paddingTop', 'paddingBottom'])).toEqual([47, 34]);
  expect(styles(drawn, 'Dialog.space', ['alignItems', 'justifyContent'])).toEqual(['center', 'center']);
});

test.each(['light', 'dark'] as const)('C13 colours: %s', async (scheme) => {
  setDevice({ scheme });
  const drawn = await draw(asked());
  const { color: colours } = tokens[scheme];

  expect(styles(drawn, 'Dialog.panel', ['backgroundColor', 'borderColor', 'borderWidth', 'borderStyle', 'borderRadius']))
    .toEqual([colours.bg, colours.border, line.border, 'solid', radius]);
  expect(shadowOf(drawn, 'Dialog.panel')).toEqual(floating(scheme));
  expect(drawn.style('Dialog.scrim', 'backgroundColor')).toBe(colours.scrim);
  expect(styles(drawn, 'Dialog.scrim', ['position', 'top', 'right', 'bottom', 'left'])).toEqual(['absolute', 0, 0, 0, 0]);
});

test.each([['Button.fill', cancel], ['Dialog.scrim', 0]])('C13 closing: %s', async (part, index) => {
  const drawn = await draw(asked());

  await drawn.press(part, index);

  expect(onCancel.mock.calls).toEqual([[]]);
  expect(onConfirm).not.toHaveBeenCalled();
});

test('C13 closing: a press on the panel', async () => {
  const drawn = await draw(asked());

  if (Platform.OS === 'web') await drawn.press('Dialog.panel');

  expect(drawn.inside('Dialog.scrim')).toEqual([]);
  expect(onCancel).not.toHaveBeenCalled();
});

test('C13 closing: the confirming button', async () => {
  const drawn = await draw(asked());

  await drawn.press('Button.fill', confirm);

  expect(onConfirm.mock.calls).toEqual([[]]);
  expect(onCancel).not.toHaveBeenCalled();
  expect(drawn.count('Dialog.panel')).toBe(1);
});

test('C13 closing: the looks of the two buttons', async () => {
  const drawn = await draw(asked());
  expect([looks(drawn, cancel), looks(drawn, confirm)]).toEqual([[color.surface, color.text], [color.primary, color.onPrimary]]);

  await drawn.update(asked({ danger: true }));
  expect([looks(drawn, cancel), looks(drawn, confirm)]).toEqual([[color.surface, color.text], [color.danger, color.onDanger]]);
});

test('C13 busy', async () => {
  const drawn = await draw(asked({ busy: true, busyLabel: 'Deleting…' }));

  expect([drawn.text('Button.fill', cancel), drawn.text('Button.fill', confirm)]).toEqual(['Cancel', 'Deleting…']);
  for (const index of [cancel, confirm]) expect(looks(drawn, index)).toEqual([color.disabledBg, color.disabledText]);
  expect(drawn.style('Button.fill', 'borderColor', cancel)).toBe(color.disabledText);
  expect(drawn.count('Button.reason')).toBe(0);

  await drawn.press('Button.fill', cancel);
  await drawn.press('Button.fill', confirm);
  await drawn.press('Dialog.scrim');

  expect(onConfirm).not.toHaveBeenCalled();
  expect(onCancel).not.toHaveBeenCalled();
});

test('C13 busy: its types', () => {
  // @ts-expect-error busy needs a busyLabel
  expect(<ConfirmDialog open title="Delete trip?" confirmLabel="Delete" onConfirm={onConfirm} onCancel={onCancel} busy />).toBeTruthy();
});

test('C13 error', async () => {
  const drawn = await draw(asked());
  const height = ['marginTop', 'paddingTop', 'paddingBottom', 'minHeight', 'height'];
  expect(drawn.inside('Dialog.body')).toContain('ConfirmDialog.error');
  expect(drawn.text('ConfirmDialog.error')).toBe('');
  expect(drawn.count('ConfirmDialog.errorText')).toBe(0);
  for (const found of styles(drawn, 'ConfirmDialog.error', height)) expect([undefined, 0, 'auto']).toContain(found);

  await drawn.update(asked({ error: 'No network.' }));

  expect(drawn.text('ConfirmDialog.error')).toBe('Error: No network.');
  expect(drawn.style('ConfirmDialog.error', 'marginTop')).toBe(space[16]);
  expect(styles(drawn, 'ConfirmDialog.errorText', ['fontSize', 'lineHeight', 'color']))
    .toEqual([type.caption.fontSize, type.caption.lineHeight, color.danger]);
  await drawn.press('Button.fill', confirm);
  await drawn.press('Button.fill', cancel);
  expect([onConfirm, onCancel].map((called) => called.mock.calls.length)).toEqual([1, 1]);
});

test('C13 error: with no message it is what the body starts with', async () => {
  const drawn = await draw(asked({ message: undefined, error: 'No network.' }));

  expect(drawn.count('ConfirmDialog.message')).toBe(0);
  expect([undefined, 0]).toContain(drawn.style('ConfirmDialog.error', 'marginTop'));
});

test('C13 the same error twice', async () => {
  const drawn = await draw(asked({ error: 'No network.' }));

  await drawn.update(asked({ error: 'No network.', busy: true, busyLabel: 'Deleting…' }));
  expect(drawn.text('ConfirmDialog.error')).toBe('');

  await drawn.update(asked({ error: 'No network.' }));
  expect(drawn.text('ConfirmDialog.error')).toBe('Error: No network.');
});

test('C13 motion', async () => {
  movingClock();
  const drawn = await draw(asked());

  await drawn.update(asked({ open: false }));
  await pass(motion.exit - 1);
  expect(drawn.count('Dialog.panel')).toBe(1);

  await pass(1);
  expect(drawn.count('Dialog.panel')).toBe(0);
});

test('C13 motion: it comes into sight and goes out of it', async () => {
  movingClock();
  const drawn = await draw(asked({ open: false }));
  const started = recordTimings();

  await drawn.update(asked());
  expect(started).toEqual([[1, 200, Easing.bezier(0, 0, 0.2, 1)(0.5)]]);
  await pass(motion.enter);
  // iOS's own side moves the opacity, and jest has none
  if (Platform.OS === 'web') expect(drawn.style('Dialog.root', 'opacity')).toBe(1);

  await drawn.update(asked({ open: false }));
  expect(started.slice(1)).toEqual([[0, 150, Easing.bezier(0.4, 0, 1, 1)(0.5)]]);
});

test('C13 motion: reduced', async () => {
  const drawn = await draw(asked({ open: false }));
  jest.useFakeTimers({ doNotFake: ['queueMicrotask', 'nextTick', 'setImmediate'] });

  await drawn.update(asked());
  expect(drawn.count('Dialog.panel')).toBe(1);
  expect(drawn.style('Dialog.root', 'opacity')).toBe(1);

  await drawn.update(asked({ open: false }));
  expect(drawn.count('Dialog.panel')).toBe(0);
});

test('C13 confirm once while leaving', async () => {
  movingClock();
  const drawn = await draw(asked());
  await drawn.press('Button.fill', confirm);
  await drawn.update(asked({ open: false }));

  await drawn.press('Button.fill', confirm);
  await drawn.press('Button.fill', cancel);
  await drawn.press('Dialog.scrim');

  expect(drawn.count('Dialog.panel')).toBe(1);
  expect(onConfirm).toHaveBeenCalledTimes(1);
  expect(onCancel).not.toHaveBeenCalled();
});

test('C13 what a leaving dialog shows is what it showed', async () => {
  movingClock();
  const drawn = await draw(asked({ error: 'No network.', busy: true, busyLabel: 'Deleting…' }));

  // the caller's trip has gone, and the error of the first attempt was never cleared
  await drawn.update(asked({ open: false, title: '', error: 'No network.' }));

  expect(drawn.text('Dialog.title')).toBe('Delete trip?');
  expect(drawn.text('Button.fill', confirm)).toBe('Deleting…');
  expect(drawn.text('ConfirmDialog.error')).toBe('');
});

test('C13 reopened while leaving', async () => {
  movingClock();
  const drawn = await draw(asked());
  await drawn.update(asked({ open: false }));
  await pass(motion.exit - 1);

  await drawn.update(asked());
  await pass(motion.exit * 2);

  expect(drawn.count('Dialog.panel')).toBe(1);
  await drawn.press('Button.fill', confirm);
  await drawn.press('Button.fill', cancel);
  expect([onConfirm, onCancel].map((called) => called.mock.calls.length)).toEqual([1, 1]);
});

test('C13 reopened while leaving: closed again, it has its whole exit', async () => {
  movingClock();
  const drawn = await draw(asked());
  await drawn.update(asked({ open: false }));
  await pass(motion.exit - 1);
  await drawn.update(asked());
  await drawn.update(asked({ open: false }));

  await pass(motion.exit - 1);
  expect(drawn.count('Dialog.panel')).toBe(1);

  await pass(1);
  expect(drawn.count('Dialog.panel')).toBe(0);
});

test('C1 beside a closed dialog', async () => {
  const drawn = await drawScreen(
    <Screen title="Trips">
      <Text>Breakfast</Text>
      <ConfirmDialog open={false} title="Delete trip?" confirmLabel="Delete" onConfirm={onConfirm} onCancel={onCancel} />
    </Screen>,
  );

  expect(drawn.inside('Screen.children')).toEqual(['Text']);
  expect(drawn.count('Dialog.panel')).toBe(0);
});
