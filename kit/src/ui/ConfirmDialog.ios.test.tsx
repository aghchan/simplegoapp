import { act, screen } from '@testing-library/react-native';
import type { ComponentProps } from 'react';
import { AccessibilityInfo, ScrollView } from 'react-native';

import { holdClock, pass } from '../../test/clock';
import { draw } from '../../test/draw';
import { mockMotion } from '../../test/motion';
import { ConfirmDialog, tokens, UIProvider } from '.';

type Props = ComponentProps<typeof ConfirmDialog>;
type Measured = (x: number, y: number, width: number, height: number) => void;

const { measureLayout, measureInWindow } = jest.requireActual<{ default: Record<'measureLayout' | 'measureInWindow', jest.Mock> }>(
  '@react-native/jest-preset/jest/MockNativeMethods',
).default;
const onConfirm = jest.fn();
const onCancel = jest.fn();
const busy = { busy: true, busyLabel: 'Deleting…' };
const asked = (props: Partial<Props> = {}) => {
  const all = { open: true, title: 'Delete trip?', message: 'It has 3 days.', confirmLabel: 'Delete', onConfirm, onCancel, ...props };

  return <UIProvider appName="Fixture"><ConfirmDialog {...all as Props} /></UIProvider>;
};
const scrollTo = ScrollView.prototype.scrollTo as unknown as jest.Mock;

beforeEach(() => {
  mockMotion(true);
  [onConfirm, onCancel, measureLayout, measureInWindow].forEach((mock) => mock.mockReset());
});

afterEach(() => jest.useRealTimers());

/** where the error line is in the body's content, and how high the line and the body are */
function place(y: number, line: number, body: number): void {
  measureLayout.mockImplementation((_: unknown, measured: Measured) => measured(0, y, 240, line));
  measureInWindow.mockImplementation((measured: Measured) => measured(16, 100, 240, body));
}

test('C13 busy', async () => {
  await draw(asked(busy));
  const buttons = screen.getAllByRole('button', { disabled: true });
  expect(buttons).toHaveLength(2);

  // fireEvent passes over what is unavailable, and a tap of VoiceOver's does not
  for (const button of buttons) await act(async () => button.props.onClick({}));

  expect(onConfirm).not.toHaveBeenCalled();
  expect(onCancel).not.toHaveBeenCalled();
});

test('C13 busy: the scrim is no element of VoiceOver\'s', async () => {
  await draw(asked());

  expect(screen.getByTestId('Dialog.scrim').props.accessible).toBe(false);
});

test('C13 geometry: a phone held sideways stays so', async () => {
  await draw(asked());

  expect(screen.root!.queryAll(({ type }) => type === 'Modal')[0].props.supportedOrientations).toEqual(['portrait', 'landscape']);
});

test('C13 closing: the system asks', async () => {
  const drawn = await draw(asked());
  const ask = () => act(async () => screen.root!.queryAll(({ type }) => type === 'Modal')[0].props.onRequestClose());

  await ask();
  expect(onCancel.mock.calls).toEqual([[]]);

  await drawn.update(asked(busy));
  await ask();
  expect(onCancel).toHaveBeenCalledTimes(1);
});

test('C13 the same error twice', async () => {
  const announce = jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockClear();
  place(400, 18, 200);
  const drawn = await draw(asked());
  expect(announce).not.toHaveBeenCalled();
  scrollTo.mockClear();

  await drawn.update(asked({ error: 'No network.' }));
  await drawn.update(asked({ error: 'No network.', danger: true }));
  expect(announce.mock.calls).toEqual([['Error: No network.']]);
  expect(scrollTo.mock.calls).toEqual([[{ y: 218, animated: false }]]);

  await drawn.update(asked({ error: 'No network.', ...busy }));
  expect(announce).toHaveBeenCalledTimes(1);

  await drawn.update(asked({ error: 'No network.' }));
  expect(announce.mock.calls).toEqual([['Error: No network.'], ['Error: No network.']]);
  expect(scrollTo).toHaveBeenCalledTimes(2);
});

test.each([
  ['a line taller than the body', 40, 300, 200, 40],
  ['a body that does not scroll', 40, 18, 200, 0],
])('C13 error: the scroll to %s', async (_, y, line, body, expected) => {
  place(y, line, body);
  const drawn = await draw(asked());
  scrollTo.mockClear();

  await drawn.update(asked({ error: 'No network.' }));

  expect(scrollTo.mock.calls).toEqual([[{ y: expected, animated: false }]]);
});

const waking = 'Still waiting.';
const listen = () => jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockClear();

test.each([['busy', busy], ['not busy', {}]])('K26 a changed message: %s', async (_, props) => {
  const announce = listen();
  const drawn = await draw(asked());

  await drawn.update(asked({ ...props, message: waking }));

  expect(announce.mock.calls).toEqual([[waking]]);
});

test('K26 opened with no message', async () => {
  const announce = listen();
  const drawn = await draw(asked({ message: undefined }));
  expect(drawn.text('ConfirmDialog.status')).toBe('');
  expect(drawn.semantics('ConfirmDialog.status').role).toBeUndefined();

  await drawn.update(asked({ message: waking }));

  expect(announce.mock.calls).toEqual([[waking]]);
});

test('K26 no call', async () => {
  const announce = listen();
  const drawn = await draw(asked());

  await drawn.update(asked({ danger: true }));
  await drawn.update(asked({ message: undefined }));

  expect(announce).not.toHaveBeenCalled();
});

test('K26 no call: opened again while it leaves, with another question', async () => {
  mockMotion(false);
  holdClock();
  const announce = listen();
  const drawn = await draw(asked());
  await drawn.update(asked({ open: false }));
  await pass(tokens.light.motion.exit - 1);

  await drawn.update(asked({ message: 'It has 5 days.' }));

  expect(drawn.text('ConfirmDialog.message')).toBe('It has 5 days.');
  expect(announce).not.toHaveBeenCalled();
});

test('K26 back to the question', async () => {
  const announce = listen();
  const drawn = await draw(asked());
  await drawn.update(asked({ ...busy, message: waking }));

  await drawn.update(asked({ error: 'No network.' }));

  // the error last, so that it is what a listener is left with
  expect(announce.mock.calls).toEqual([[waking], ['It has 3 days.'], ['Error: No network.']]);
});
