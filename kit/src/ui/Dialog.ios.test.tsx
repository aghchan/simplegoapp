import { act, screen } from '@testing-library/react-native';
import { router } from 'expo-router';
import { Activity, StrictMode, useState, type ReactElement } from 'react';
import { Easing, ScrollView } from 'react-native';

import { layout } from '../../test/app';
import { holdClock, pass } from '../../test/clock';
import { draw } from '../../test/draw';
import { mockMotion, recordTimings } from '../../test/motion';
import { drawApp } from '../../test/router';
import { ChoiceDialog, ConfirmDialog, tokens, UIProvider } from '.';

// The preset's own Modal draws nothing once `visible` is false. React Native's keeps its host until iOS has dismissed it.
jest.mock('react-native/Libraries/Modal/Modal', () => jest.requireActual('react-native/Libraries/Modal/Modal'));

const { motion } = tokens.light;
const nothing = () => {};

const confirm = (title: string, open: boolean) => (
  <ConfirmDialog key={title} open={open} title={title} confirmLabel="Delete" onConfirm={nothing} onCancel={nothing} />
);
const app = (...dialogs: (ReactElement | false)[]) => <UIProvider appName="Fixture">{dialogs}</UIProvider>;
const hosts = () => screen.root?.queryAll(({ type }) => type === 'ModalHostView') ?? [];
/** each Modal that iOS holds: the title in it, and whether it is asked to be up */
const modals = () => hosts().map((host) => [
  host.queryAll(({ props }) => props.testID === 'Dialog.title')[0].children[0], host.props.visible,
]);
/** iOS reports that it has dismissed the only Modal there is */
const dismissed = () => act(async () => hosts()[0].props.onDismiss());

beforeEach(() => {
  mockMotion(false);
  holdClock();
});

afterEach(() => {
  jest.useRealTimers();
  jest.restoreAllMocks();
});

test('C13 one after another: opened in the step that closes the first', async () => {
  const drawn = await draw(app(confirm('First', true), confirm('Second', false)));
  await drawn.update(app(confirm('First', false), confirm('Second', true)));
  await pass(motion.exit - 1);
  expect(modals()).toEqual([['First', true]]);
  const started = recordTimings();

  await pass(1);
  expect(modals()).toEqual([['First', false]]);
  expect(started).toEqual([]);

  await dismissed();
  expect(modals()).toEqual([['Second', true]]);
  expect(started).toEqual([[1, motion.enter, Easing.bezier(...motion.easeOut)(0.5)]]);
});

test('C13 one after another: with motion reduced', async () => {
  mockMotion(true);
  const drawn = await draw(app(confirm('First', true), confirm('Second', false)));

  await drawn.update(app(confirm('First', false), confirm('Second', true)));
  expect(modals()).toEqual([['First', false]]);

  await dismissed();
  expect(modals()).toEqual([['Second', true]]);
});

test('C13 one after another: closed while it waits, it never shows', async () => {
  const drawn = await draw(app(confirm('First', true), confirm('Second', false), confirm('Third', false)));
  await drawn.update(app(confirm('First', false), confirm('Second', true), confirm('Third', false)));
  await pass(motion.exit);

  await drawn.update(app(confirm('First', false), confirm('Second', false), confirm('Third', false)));
  await dismissed();
  expect(modals()).toEqual([]);
  await pass(motion.exit * 2);
  expect(modals()).toEqual([]);

  await drawn.update(app(confirm('First', false), confirm('Second', false), confirm('Third', true)));
  expect(modals()).toEqual([['Third', true]]);
});

test('C13 one after another: two open at once keep the order they opened in', async () => {
  const drawn = await draw(app(confirm('First', false), confirm('Second', true), confirm('Third', false)));
  await drawn.update(app(confirm('First', true), confirm('Second', true), confirm('Third', false)));
  await drawn.update(app(confirm('First', true), confirm('Second', true), confirm('Third', true)));
  await pass(motion.exit * 2);
  expect(modals()).toEqual([['Second', true]]);

  await drawn.update(app(confirm('First', true), confirm('Second', false), confirm('Third', true)));
  await pass(motion.exit);
  await dismissed();
  expect(modals()).toEqual([['First', true]]);

  await drawn.update(app(confirm('First', false), confirm('Second', false), confirm('Third', true)));
  await pass(motion.exit);
  await dismissed();
  expect(modals()).toEqual([['Third', true]]);
});

test('C13 one after another: a dismissal that iOS never reports holds nothing up for good', async () => {
  const drawn = await draw(app(confirm('First', true), confirm('Second', false)));
  await drawn.update(app(confirm('First', false), confirm('Second', true)));
  await pass(motion.exit);

  await pass(motion.exit - 1);
  expect(modals()).toEqual([['First', false]]);

  await pass(1);
  expect(modals()).toEqual([['Second', true]]);
});

test('C13 one after another: the first unmounts while it is open', async () => {
  const drawn = await draw(app(confirm('First', true), confirm('Second', true)));

  await drawn.update(app(false, confirm('Second', true)));
  await pass(motion.exit - 1);
  expect(modals()).toEqual([]);

  await pass(1);
  expect(modals()).toEqual([['Second', true]]);
});

test('C13 one after another: one that unmounts while it waits takes no turn', async () => {
  const drawn = await draw(app(confirm('First', true), confirm('Second', true), confirm('Third', true)));
  await drawn.update(app(confirm('First', false), false, confirm('Third', true)));
  await pass(motion.exit);

  await dismissed();

  expect(modals()).toEqual([['Third', true]]);
});

test('C13 one after another: opened again before iOS has dismissed it, it comes back', async () => {
  const drawn = await draw(app(confirm('First', true)));
  await drawn.update(app(confirm('First', false)));
  await pass(motion.exit);

  await drawn.update(app(confirm('First', true)));
  expect(modals()).toEqual([['First', false]]);
  await dismissed();
  await pass(motion.exit * 2);

  expect(modals()).toEqual([['First', true]]);
});

test('C13 one after another: in strict mode, which mounts everything twice', async () => {
  // React Native's own Animated finds its view in a way that strict mode reports
  jest.spyOn(console, 'error').mockImplementation(() => {});
  const strict = (...dialogs: ReactElement[]) => <StrictMode>{app(...dialogs)}</StrictMode>;
  const drawn = await draw(strict(confirm('First', true), confirm('Second', true)));
  await pass(motion.exit * 2);
  expect(modals()).toEqual([['First', true]]);

  await drawn.update(strict(confirm('First', false), confirm('Second', true)));
  await pass(motion.exit);
  // strict mode has told React Native's Modal that it unmounted, so this one goes with no report of its dismissal
  expect(modals()).toEqual([]);
  await pass(motion.exit);
  expect(modals()).toEqual([['Second', true]]);

  await pass(motion.exit * 2);
  expect(modals()).toEqual([['Second', true]]);
});

test('C13 one after another: hidden and shown again at once, it stays', async () => {
  const shown = (mode: 'hidden' | 'visible') => app(<Activity key="activity" mode={mode}>{confirm('First', true)}</Activity>);
  const drawn = await draw(shown('visible'));

  await drawn.update(shown('hidden'));
  await drawn.update(shown('visible'));

  // had its turn been taken away, it would leave, and then be dismissed
  await pass(motion.exit);
  await pass(motion.exit);
  expect(modals()).toEqual([['First', true]]);
});

/** opens or closes the dialog of that title, wherever `Asks` has drawn it */
const set: Record<string, (open: boolean) => void> = {};
const change = (title: string, open: boolean) => act(async () => set[title](open));
const go = (move: () => void) => act(async () => move());

function Asks({ titles }: { titles: string[] }) {
  const [open, setOpen] = useState<string[]>([]);
  titles.forEach((title) => {
    set[title] = (opens) => setOpen((now) => (opens ? [...now, title] : now.filter((other) => other !== title)));
  });

  return titles.map((title) => confirm(title, open.includes(title)));
}

/** two screens, one of which covers the other once it is pushed, and a dialog that belongs to neither */
const twoScreens = {
  _layout: layout(<Asks titles={['Layout']} />),
  index: () => <Asks titles={['A1', 'A2']} />,
  b: () => <Asks titles={['B']} />,
};

test('C13 one after another: one that opens on a covered screen waits there, and holds nothing up', async () => {
  await drawApp(twoScreens, '/');
  await go(() => router.push('/b'));

  await change('A1', true);
  await change('B', true);
  expect(modals()).toEqual([['B', true]]);

  await change('B', false);
  await pass(motion.exit);
  await dismissed();
  expect(modals()).toEqual([]);

  await go(() => router.back());
  expect(modals()).toEqual([['A1', true]]);
});

test('C13 one after another: one that is up when its screen is covered stays, and keeps its turn', async () => {
  await drawApp(twoScreens, '/');
  await change('A1', true);

  await go(() => router.push('/b'));
  await change('B', true);
  await pass(motion.exit * 2);
  expect(modals()).toEqual([['A1', true]]);

  await change('A1', false);
  await pass(motion.exit);
  await dismissed();
  expect(modals()).toEqual([['B', true]]);
});

test('C13 one after another: one that waits when its screen is covered gives up its place', async () => {
  await drawApp(twoScreens, '/');
  await change('A1', true);
  await change('A2', true);
  await go(() => router.push('/b'));
  await change('B', true);

  await change('A1', false);
  await pass(motion.exit);
  await dismissed();
  expect(modals()).toEqual([['B', true]]);

  await change('B', false);
  await pass(motion.exit);
  await dismissed();
  await go(() => router.back());
  expect(modals()).toEqual([['A2', true]]);
});

test('C13 one after another: covered in the step that would give it the turn, it does not show', async () => {
  await drawApp(twoScreens, '/');
  await change('A1', true);
  await change('A2', true);
  await change('A1', false);
  await pass(motion.exit);

  await act(async () => {
    router.push('/b');
    hosts()[0].props.onDismiss();
  });
  await pass(motion.exit * 2);
  await change('B', true);

  expect(modals()).toEqual([['B', true]]);
});

test('C13 one after another: one in the layout belongs to no screen, and opens over any', async () => {
  await drawApp(twoScreens, '/');
  await go(() => router.push('/b'));

  await change('Layout', true);

  expect(modals()).toEqual([['Layout', true]]);
});

test('C8 in view: a list that had to wait', async () => {
  type Measured = (x: number, y: number, width: number, height: number) => void;
  const { measureLayout, measureInWindow } = jest.requireActual<{ default: Record<'measureLayout' | 'measureInWindow', jest.Mock> }>(
    '@react-native/jest-preset/jest/MockNativeMethods',
  ).default;
  measureLayout.mockImplementation((_: unknown, measured: Measured) => measured(0, 400, 240, 44));
  measureInWindow.mockImplementation((measured: Measured) => measured(16, 100, 240, 200));
  const scrollTo = (ScrollView.prototype.scrollTo as unknown as jest.Mock).mockClear();
  const options = [{ value: 'a', label: 'Monday' }, { value: 'b', label: 'Tuesday' }];
  const choice = (open: boolean) => (
    <ChoiceDialog key="choice" open={open} title="Day" options={options} value="b" onChoose={nothing} onClose={nothing} />
  );
  const drawn = await draw(app(confirm('First', true), choice(false)));
  await drawn.update(app(confirm('First', false), choice(true)));
  await pass(motion.exit);
  expect(scrollTo).not.toHaveBeenCalled();

  await dismissed();

  expect(scrollTo.mock.calls).toEqual([[{ y: 244, animated: false }]]);
});
