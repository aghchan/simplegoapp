import { act, type ReactElement, useState } from 'react';
import { AccessibilityInfo, Easing, Platform } from 'react-native';

import { drawScreen } from '../../test/app';
import { holdClock, pass } from '../../test/clock';
import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import type { Drawn } from '../../test/drawn';
import { lay } from '../../test/lay';
import { setInsets } from '../../test/mocks';
import { mockMotion, recordTimings } from '../../test/motion';
import { floating, shadowOf } from '../../test/shadow';
import { dismiss, show, type Shown, ToastCaller } from '../../test/toast';
import { Button, Screen, Text, tokens, UIProvider, useToast } from '.';
import { useUI } from './context';

const { layout, line, motion, radius, space, time, type, weight } = tokens.light;
const onPress = jest.fn();
const undo = { label: 'Undo', onPress };
const saved: Shown = { message: 'Trip saved' };
const deleted: Shown = { message: 'Trip deleted', action: undo };
const failed: Shown = { message: "Couldn't save the trip.", kind: 'failed' };
let speak: jest.SpyInstance;

const drawToasts = (children?: ReactElement) => draw(<UIProvider appName="Fixture"><ToastCaller />{children}</UIProvider>);
/** the message on screen, or none */
const message = (drawn: Drawn) => (drawn.count('Toast.panel') ? drawn.text('Toast.message') : undefined);
/** what a screen reader was last given */
const said = (drawn: Drawn) => (Platform.OS === 'web'
  ? `${drawn.text('Announcer.status')}${drawn.text('Announcer.alert')}`
  : speak.mock.calls.at(-1)?.[0]);
const styles = (drawn: Drawn, part: string, names: string[]) => names.map((name) => drawn.style(part, name));

beforeEach(() => {
  mockMotion(true);
  holdClock();
  onPress.mockReset();
  speak = jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockClear();
});

afterEach(() => jest.useRealTimers());

test('C14 a done toast leaves', async () => {
  mockMotion(false);
  const drawn = await drawToasts();
  await show(saved);

  await pass(time.toast);
  await pass(motion.exit - 1);
  expect(message(drawn)).toBe('Trip saved');

  await pass(1);
  expect(message(drawn)).toBeUndefined();
});

test('C14 a done toast leaves: with motion reduced', async () => {
  const drawn = await drawToasts();
  await show(saved);
  expect(styles(drawn, 'Toast.panel', ['opacity'])).toEqual([1]);

  await pass(time.toast - 1);
  expect(message(drawn)).toBe('Trip saved');

  await pass(1);
  expect(message(drawn)).toBeUndefined();
});

test('C14 motion: it comes into sight and goes out of it', async () => {
  mockMotion(false);
  const drawn = await drawToasts();
  const started = recordTimings();

  await show(failed);
  expect(started).toEqual([[1, 200, Easing.bezier(0, 0, 0.2, 1)(0.5)]]);
  await pass(motion.enter);
  // the web's is at its end already; jest has nothing that moves iOS's, which shows where it starts
  expect(styles(drawn, 'Toast.panel', ['opacity', 'transform'])).toEqual(Platform.OS === 'web'
    ? [1, 'translateY(0px)']
    : [0, [{ translateY: 8 }]]);

  await dismiss();
  expect(started.slice(1)).toEqual([[0, 150, Easing.bezier(0.4, 0, 1, 1)(0.5)]]);
  if (Platform.OS === 'web') expect(drawn.style('Toast.panel', 'transform')).toBe('translateY(8px)');
});

test.each([['a done toast with an action', deleted], ['a failed one', failed]])('C14 what stays: %s', async (_, toast) => {
  const drawn = await drawToasts();
  await show(toast);

  await pass(60_000);
  expect(message(drawn)).toBe(toast.message);
  expect(drawn.semantics('IconButton.fill').name).toBe('Dismiss');

  await drawn.press('IconButton.fill');
  expect(message(drawn)).toBeUndefined();
  expect(onPress).not.toHaveBeenCalled();
});

test('C14 what stays: a plain done toast has no "Dismiss"', async () => {
  const drawn = await drawToasts();
  await show(saved);

  expect(['Toast.controls', 'Toast.dismiss', 'Toast.action'].map((part) => drawn.count(part))).toEqual([0, 0, 0]);
});

test('C14 action', async () => {
  mockMotion(false);
  const drawn = await drawToasts();
  await show(deleted);
  expect([drawn.text('Toast.action'), drawn.semantics('LinkButton.fill').role]).toEqual(['Undo', 'button']);

  await drawn.press('LinkButton.fill');
  expect(onPress.mock.calls).toEqual([[]]);
  expect(message(drawn)).toBe('Trip deleted');

  await drawn.press('LinkButton.fill');
  await drawn.press('IconButton.fill');
  expect(onPress).toHaveBeenCalledTimes(1);

  await pass(motion.exit);
  expect(message(drawn)).toBeUndefined();
});

test('C14 done replaces done', async () => {
  const drawn = await drawToasts();
  await show(saved);
  await pass(4000);

  await show({ message: 'Day saved' });
  expect(message(drawn)).toBe('Day saved');

  await pass(1200);
  expect(message(drawn)).toBe('Day saved');
  await pass(time.toast - 1200);
  expect(message(drawn)).toBeUndefined();
});

test('C14 failed replaces done', async () => {
  mockMotion(false);
  const drawn = await drawToasts();
  await show(saved);
  await pass(4000);

  await show(failed);
  await pass(time.toast);
  await pass(motion.exit * 2);

  expect(message(drawn)).toBe(failed.message);
});

test.each([['an "Undo" toast', deleted], ['a failed one', failed]])('C14 dropped: over %s', async (_, staying) => {
  const drawn = await drawToasts();
  await show(staying);
  speak.mockClear();

  const remove = await show(saved);
  expect(message(drawn)).toBe(staying.message);
  if (Platform.OS === 'ios') expect(speak).not.toHaveBeenCalled();

  await remove();
  expect(message(drawn)).toBe(staying.message);
});

test('C14 a staying toast replaces', async () => {
  const drawn = await drawToasts();
  await show(deleted);

  await show(failed);
  expect(message(drawn)).toBe(failed.message);
  expect(drawn.count('LinkButton.fill')).toBe(0);

  const again = jest.fn();
  await show({ ...failed, action: { label: 'Try again', onPress: again } });
  await drawn.press('LinkButton.fill');
  expect(again).toHaveBeenCalledTimes(1);
  expect(onPress).not.toHaveBeenCalled();
});

test('C14 after dismiss', async () => {
  const drawn = await drawToasts();
  await show(failed);

  await dismiss();
  expect(message(drawn)).toBeUndefined();

  await show(saved);
  expect(message(drawn)).toBe('Trip saved');
  expect(said(drawn)).toBe('Trip saved');
});

test.each(['showing', 'on its way out'])('C14 cleared: %s', async (when) => {
  mockMotion(false);
  let clear = () => {};
  const Caller = () => {
    ({ clear } = useUI('Caller'));

    return null;
  };
  const drawn = await drawToasts(<Caller />);
  await show(failed);
  if (when === 'on its way out') await dismiss();
  expect(message(drawn)).toBe(failed.message);

  await act(async () => clear());
  expect(message(drawn)).toBeUndefined();
  if (Platform.OS === 'web') expect(said(drawn)).toBe('');

  // what is left of its exit takes nothing away
  await show(deleted);
  await pass(motion.exit);
  expect(message(drawn)).toBe(deleted.message);
});

test('C14 the function of show', async () => {
  const drawn = await drawToasts();
  const first = await show(failed);
  await first();
  expect(message(drawn)).toBeUndefined();

  const second = await show(failed);
  await show({ message: "Couldn't delete the trip.", kind: 'failed' });
  await second();
  await first();

  expect(message(drawn)).toBe("Couldn't delete the trip.");
});

test('C14 shown while one leaves', async () => {
  mockMotion(false);
  const drawn = await drawToasts();
  await show(failed);
  await dismiss();
  await pass(motion.exit - 1);

  await show(saved);
  expect(message(drawn)).toBe('Trip saved');

  // the exit of the first takes nothing away, and the second has its own time
  await pass(time.toast - 1);
  expect(message(drawn)).toBe('Trip saved');
  await pass(1);
  await pass(motion.exit);
  expect(message(drawn)).toBeUndefined();
});

test.each([['a plain done toast', saved, 'Trip saved'], ['a failed one', failed, `Error: ${failed.message}`]])(
  'C14 shown by an action: %s',
  async (_, next, spoken) => {
    mockMotion(false);
    const Page = () => {
      const toast = useToast();
      const action = { label: 'Undo', onPress: () => toast.show(next) };

      return <Button label="Delete" onPress={() => toast.show({ message: 'Trip deleted', action })} />;
    };
    const drawn = await drawToasts(<Page />);
    await drawn.press('Button.fill');

    await drawn.press('LinkButton.fill');
    expect(message(drawn)).toBe(next.message);
    expect(said(drawn)).toBe(spoken);

    await pass(motion.exit * 2);
    expect(message(drawn)).toBe(next.message);
  },
);

test('C14 shown by an action: one that throws', async () => {
  const drawn = await drawToasts();
  const thrown = jest.fn();
  // jsdom reports what a handler throws on the window
  const report = (event: Event) => {
    event.preventDefault();
    thrown();
  };
  if (Platform.OS === 'web') window.addEventListener('error', report);
  await show({ message: 'Trip deleted', action: { label: 'Undo', onPress: () => { throw new Error('no undo'); } } });

  await drawn.press('LinkButton.fill').catch(thrown);
  await act(async () => {});
  if (Platform.OS === 'web') window.removeEventListener('error', report);

  expect(thrown).toHaveBeenCalled();
  expect(message(drawn)).toBeUndefined();
});

test.each(['light', 'dark'] as const)('C14 look: %s', async (scheme) => {
  setDevice({ scheme, width: 1000 });
  const { color } = tokens[scheme];
  const drawn = await drawToasts();
  await show(deleted);

  expect(styles(drawn, 'Toast.panel', ['backgroundColor', 'borderColor', 'borderWidth', 'borderStyle', 'borderRadius']))
    .toEqual([color.surface, color.border, line.border, 'solid', radius]);
  expect(styles(drawn, 'Toast.panel', ['paddingTop', 'paddingBottom', 'paddingLeft', 'paddingRight']))
    .toEqual([space[12], space[12], space[16], space[16]]);
  expect(shadowOf(drawn, 'Toast.panel')).toEqual(floating(scheme));
  expect(styles(drawn, 'Toast.message', ['color', 'fontSize', 'lineHeight', 'fontWeight']))
    .toEqual([color.text, type.body.fontSize, type.body.lineHeight, weight.regular]);
  expect(drawn.style('Toast.scroll', 'borderRadius') ?? 0).toBe(0);
  expect(['Toast.parts', 'Toast.row', 'Toast.controls'].map((part) => drawn.style(part, 'gap'))).toEqual([space[8], space[8], space[8]]);
  expect(drawn.count('Toast.icon')).toBe(0);

  await show(failed);
  const parts = drawn.inside('Toast.panel');
  expect(drawn.stroke('Toast.icon')).toBe(color.danger);
  expect(drawn.semantics('Toast.icon')).toMatchObject({ name: 'Error', hidden: false });
  expect(parts.indexOf('Toast.icon')).toBeGreaterThan(-1);
  expect(parts.indexOf('Toast.icon')).toBeLessThan(parts.indexOf('Toast.message'));
});

test.each([[320, 288], [512, 480], [1000, 480]])('C14 look: the width at %i', async (width, expected) => {
  setDevice({ width });
  const drawn = await drawToasts();
  await show(saved);

  expect(styles(drawn, 'Toast.panel', ['position', 'left', 'width'])).toEqual(['absolute', (width - expected) / 2, expected]);
  expect(expected).toBe(Math.min(width - 2 * space[16], layout.overlayMax));
});

test('C14 look: 16 from the safe area', async () => {
  setInsets({ bottom: 34 });
  const drawn = await drawToasts();
  await show(saved);

  expect(drawn.style('Toast.panel', 'bottom')).toBe(50);
});

test('C14 narrow with an action', async () => {
  const drawn = await drawToasts();
  await show({ ...failed, action: undo });
  const order = [
    'Toast.parts', 'Toast.row', 'Toast.icon', 'Toast.scroll', 'Toast.message', 'Toast.controls', 'Toast.action', 'Toast.dismiss',
  ];
  const drawnParts = () => drawn.inside('Toast.panel').filter((part) => part.startsWith('Toast'));

  // the action's row is under the message, which gives way before the row does
  expect(drawnParts()).toEqual(order);
  expect(drawn.inside('Toast.row')).toEqual(['Toast.icon', 'Toast.scroll', 'Toast.message']);
  expect(styles(drawn, 'Toast.parts', ['flexDirection', 'alignItems', 'gap'])).toEqual(['column', 'stretch', space[8]]);
  expect(styles(drawn, 'Toast.row', ['flexGrow', 'flexShrink'])).toEqual([0, 1]);
  expect(styles(drawn, 'Toast.controls', ['flexDirection', 'justifyContent', 'gap', 'flexShrink']))
    .toEqual(['row', 'space-between', space[8], 0]);

  await act(async () => setDevice({ width: 1000 }));
  expect(drawnParts()).toEqual(order);
  expect(styles(drawn, 'Toast.parts', ['flexDirection', 'alignItems', 'gap'])).toEqual(['row', 'center', space[8]]);
  // the message takes the width that is left, and is as high as the row
  expect(styles(drawn, 'Toast.row', ['flexDirection', 'flexGrow', 'flexShrink', 'flexBasis', 'alignSelf']))
    .toEqual(['row', 1, 1, 0, 'stretch']);
});

test('C14 narrow with an action: without one "Dismiss" stays beside the message', async () => {
  const drawn = await drawToasts();
  await show(failed);

  expect(drawn.style('Toast.parts', 'flexDirection')).toBe('row');
  expect(drawn.inside('Toast.controls')[0]).toBe('Toast.dismiss');
  expect(drawn.count('Toast.action')).toBe(0);
});

test.each([320, 1000])('C14 a long message: at %i', async (width) => {
  setDevice({ width });
  const drawn = await drawToasts();
  await show({ message: 'a'.repeat(1000), kind: 'failed', action: undo });

  expect(drawn.style('Toast.panel', 'maxHeight')).toBe(320);
  expect(drawn.inside('Toast.scroll')).toEqual(['Toast.message']);
  expect(drawn.text('Toast.message')).toHaveLength(1000);
  // what gives way at the greatest height is the row, and in it the message alone, which is as high as the row
  expect([drawn.style('Toast.parts', 'flexShrink'), drawn.style('Toast.row', 'flexShrink')]).toEqual([1, 1]);
  expect(drawn.style('Toast.scroll', 'alignSelf')).toBe('stretch');
});

test.each([true, false])('C14 room: scroll %s', async (scroll) => {
  mockMotion(false);
  const drawn = await drawScreen(<Screen title="Trips" scroll={scroll}><ToastCaller /><Text>Breakfast</Text></Screen>);
  expect(drawn.count('Screen.toastRoom')).toBe(0);
  await show(failed);

  await lay('Toast.panel', 80);

  expect(drawn.style('Screen.toastRoom', 'height')).toBe(96);
  await lay('Toast.panel', 120);
  expect(drawn.style('Screen.toastRoom', 'height')).toBe(136);
  const content = drawn.inside('Screen.content');
  expect(content.indexOf('Screen.toastRoom')).toBeGreaterThan(content.lastIndexOf('Text'));
  // the group has the gap of 16, and what holds the spacer has none
  expect(drawn.inside('Screen.children')).not.toContain('Screen.toastRoom');
  if (!scroll) expect(drawn.inside('Screen.room')).toContain('Screen.toastRoom');
  expect([undefined, 'normal']).toContain(drawn.style(scroll ? 'Screen.column' : 'Screen.room', 'gap'));

  await dismiss();
  await pass(motion.exit);
  expect(drawn.count('Screen.toastRoom')).toBe(0);
});

test('C14 room: a Screen that comes while a toast shows', async () => {
  const Late = () => {
    const [there, setThere] = useState(false);

    return there
      ? <Screen title="Rome"><Text>Breakfast</Text></Screen>
      : <><ToastCaller /><Button label="Open" onPress={() => setThere(true)} /></>;
  };
  const drawn = await drawScreen(<Late />);
  await show(failed);
  await lay('Toast.panel', 80);

  await drawn.press('Button.fill');

  expect(drawn.style('Screen.toastRoom', 'height')).toBe(96);
});

test('C14 renders', async () => {
  const caller = jest.fn();
  const screen = jest.fn();
  const seen = new Set<unknown>();
  const Page = () => {
    seen.add(useToast());
    caller();

    return <Text>Breakfast</Text>;
  };
  // Screen reads it each time it renders
  const back = {
    get href() {
      screen();

      return '/trips';
    },
  };
  const drawn = await drawScreen(<Screen title="Rome" back={back}><Page /><ToastCaller /></Screen>);
  const before = [caller, screen].map((called) => called.mock.calls.length);
  expect(Math.min(...before)).toBeGreaterThan(0);

  await show(saved);
  await lay('Toast.panel', 80);
  expect(drawn.count('Screen.toastRoom')).toBe(1);
  await show(failed);
  await dismiss();

  expect([caller, screen].map((called) => called.mock.calls.length)).toEqual(before);
  expect(seen.size).toBe(1);
});

test('C14 outside', async () => {
  await expect(draw(<ToastCaller />)).rejects.toThrow('useToast must be used inside UIProvider');
});

test('a toast shown once the app has gone is shown nowhere and throws nothing', async () => {
  const drawn = await drawToasts();
  await drawn.unmount();

  const remove = await show(failed);

  await expect(remove()).resolves.toBeUndefined();
  await expect(dismiss()).resolves.toBeUndefined();
});
