import { setFlagsFromString } from 'node:v8';
import { runInNewContext } from 'node:vm';

import { act, fireEvent, screen } from '@testing-library/react';
import { router } from 'expo-router';
import { useState } from 'react';

import { drawScreen, layout } from '../../test/app';
import { holdClock, pass } from '../../test/clock';
import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import { mockMotion } from '../../test/motion';
import { drawApp } from '../../test/router';
import { dismiss, show, type Shown, ToastCaller } from '../../test/toast';
import { Button, ConfirmDialog, Header, Screen, Text, tokens, UIProvider, useToast } from '.';

const { color, motion, time } = tokens.light;
const saved: Shown = { message: 'Trip saved' };
const failed: Shown = { message: "Couldn't save the trip.", kind: 'failed' };
const deleted = (onPress = () => {}): Shown => ({ message: 'Trip deleted', action: { label: 'Undo', onPress } });
const drawToasts = () => draw(<UIProvider appName="Fixture"><ToastCaller /></UIProvider>);
const part = (id: string) => screen.getByTestId(id);
const panel = () => screen.queryByTestId('Toast.panel');
const button = (name: string) => screen.getByRole('button', { name });
const title = () => screen.getByRole('heading', { level: 1 });
const heard = () => ['status', 'alert'].map((region) => part(`Announcer.${region}`).textContent);
const click = (element: HTMLElement) => act(async () => {
  // a browser moves focus on the press, before the click
  element.focus();
  fireEvent.click(element);
});
const comesBefore = (first: Element, second: Element) =>
  (first.compareDocumentPosition(second) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;

/** listens from now on: the arguments of each call that put focus on an element */
function listen(): (element: HTMLElement) => unknown[][] {
  const focus = jest.spyOn(HTMLElement.prototype, 'focus').mockClear();

  return (element) => focus.mock.calls.filter((_, index) => focus.mock.contexts[index] === element);
}

const page = <Screen title="Trips"><ToastCaller /><Button label="Save" onPress={() => {}} /></Screen>;

beforeEach(() => {
  mockMotion(true);
  holdClock();
});

afterEach(() => {
  jest.restoreAllMocks();
  jest.useRealTimers();
});

test('C14 paused by the pointer', async () => {
  mockMotion(false);
  await drawToasts();
  await show(saved);
  await pass(4000);

  await act(async () => fireEvent.pointerEnter(panel()!));
  await pass(56_000);
  expect(panel()).not.toBeNull();

  await act(async () => fireEvent.pointerLeave(panel()!));
  await pass(900);
  expect(panel()).not.toBeNull();
  await pass(100);
  await pass(motion.exit);
  expect(panel()).toBeNull();
});

test('C14 paused by the pointer: a toast dismissed under it does not hold the next one', async () => {
  await drawToasts();
  await show(failed);
  await act(async () => fireEvent.pointerEnter(panel()!));
  await click(button('Dismiss'));

  await show(saved);
  await pass(time.toast);

  expect(panel()).toBeNull();
});

test('C14 paused by the pointer: one that takes its place under it is held, and then has its whole time', async () => {
  await drawToasts();
  await show(saved);
  await pass(4000);
  await act(async () => fireEvent.pointerEnter(panel()!));

  await show({ message: 'Day saved' });
  await pass(60_000);
  expect(part('Toast.message').textContent).toBe('Day saved');

  await act(async () => fireEvent.pointerLeave(panel()!));
  await pass(time.toast - 1);
  expect(panel()).not.toBeNull();
  await pass(1);
  expect(panel()).toBeNull();
});

test('C14 before the handler', async () => {
  mockMotion(false);
  await drawScreen(page);
  const found: unknown[] = [];
  await show(deleted(() => found.push(...heard(), document.activeElement)));
  expect(heard()).toEqual(['Trip deleted', '']);

  await click(button('Undo'));

  expect(found).toEqual(['', '', title()]);
});

test('C14 regions', async () => {
  mockMotion(false);
  await drawToasts();
  expect(heard()).toEqual(['', '']);

  await show(saved);
  expect(heard()).toEqual(['Trip saved', '']);

  await pass(time.toast);
  expect(heard()).toEqual(['', '']);

  await show(failed);
  expect(heard()).toEqual(['', `Error: ${failed.message}`]);

  await click(button('Dismiss'));
  expect(heard()).toEqual(['', '']);

  await show(saved);
  await show(failed);
  expect(heard()).toEqual(['', `Error: ${failed.message}`]);

  await dismiss();
  expect(heard()).toEqual(['', '']);
});

test('C14 regions: the same text twice', async () => {
  await drawToasts();
  await show(saved);
  const changes: number[][] = [];
  const observer = new MutationObserver((records) => {
    changes.push(...records.map((record) => [record.removedNodes.length, record.addedNodes.length]));
  });
  observer.observe(part('Announcer.status'), { childList: true, characterData: true, subtree: true });

  await show(saved);

  expect(changes).toEqual([[1, 0], [0, 1]]);
  expect(heard()).toEqual(['Trip saved', '']);
});

test.each([['of the same urgency', "Couldn't delete the trip."], ['with the same words', failed.message]])(
  'C14 regions: replaced by one %s',
  async (_, message) => {
    mockMotion(false);
    await drawToasts();
    const first = await show(failed);

    await show({ message, kind: 'failed' });
    await first();
    await pass(motion.exit * 2);

    expect(heard()).toEqual(['', `Error: ${message}`]);
  },
);

test('C14 regions: what is seen has no live role of its own', async () => {
  await drawToasts();
  await show(failed);

  expect(panel()!.closest('[role], [aria-live]')).toBeNull();
  expect(panel()!.querySelector('[role="alert"], [role="status"], [aria-live]')).toBeNull();
});

/** jsdom has no layout, so a test says how high the message is */
function overflow(scrollHeight: number): void {
  jest.spyOn(Element.prototype, 'clientHeight', 'get').mockReturnValue(200);
  jest.spyOn(Element.prototype, 'scrollHeight', 'get').mockReturnValue(scrollHeight);
}

test('C14 a long message', async () => {
  overflow(400);
  const drawn = await drawToasts();
  await show({ ...failed, message: 'a'.repeat(1000) });
  const region = part('Toast.scroll');
  const ring = () => ['outlineWidth', 'outlineStyle', 'outlineColor', 'outlineOffset'].map((name) => drawn.style('Toast.scroll', name));
  expect(region.tabIndex).toBe(0);
  expect(getComputedStyle(region).overflowY).toBe('auto');
  expect(drawn.style('Toast.scroll', 'outlineWidth')).toBe(0);

  jest.spyOn(region, 'matches').mockImplementation((selector) => selector === ':focus-visible');
  await act(async () => region.focus());

  expect(ring()).toEqual([2, 'solid', color.focus, -2]);
});

test('C14 a long message: one that fits is no Tab stop', async () => {
  overflow(200);
  await drawToasts();
  await show(failed);

  expect(part('Toast.scroll').hasAttribute('tabindex')).toBe(false);
});

test('C14 place', async () => {
  await drawScreen(page, <Header links={[{ href: '/', label: 'Home' }]} />);
  const save = button('Save');
  await act(async () => save.focus());

  await show(failed);

  expect(comesBefore(panel()!, screen.getByRole('banner'))).toBe(true);
  expect(document.activeElement).toBe(save);
  await dismiss();
  expect(document.activeElement).toBe(save);
});

test.each<[string, (showing: () => Promise<void>) => Promise<void>]>([
  ['Dismiss', () => click(button('Dismiss'))],
  ['dismiss()', () => dismiss()],
  ['the function of show', (remove) => remove()],
  ['a toast that replaces it', async () => {
    await show(failed);
  }],
])('C14 place: focus goes to the title: %s', async (_, leave) => {
  await drawScreen(page);
  const remove = await show(deleted());
  await act(async () => button('Dismiss').focus());
  const callsOn = listen();

  await leave(remove);

  expect(document.activeElement).toBe(title());
  expect(callsOn(title())).toEqual([[{ preventScroll: true }]]);
});

test('C14 place: focus goes to the title from a long message whose time is up', async () => {
  overflow(400);
  await drawScreen(page);
  await show(saved);
  await act(async () => part('Toast.scroll').focus());

  await pass(time.toast);

  expect(panel()).toBeNull();
  expect(document.activeElement).toBe(title());
});

test.each(['Undo', 'Dismiss'])('C14 narrow with an action: "%s" keeps its focus when the window crosses the breakpoint', async (name) => {
  await drawScreen(page);
  await show(deleted());
  const control = button(name);
  await act(async () => control.focus());

  for (const width of [900, 320]) {
    await act(async () => setDevice({ width }));

    expect(button(name)).toBe(control);
    expect(document.activeElement).toBe(control);
  }
});

test('C14 navigation', async () => {
  await drawApp({
    _layout: layout(),
    index: () => page,
    'b/index': () => <Screen title="Rome"><Text>Breakfast</Text></Screen>,
  }, '/');
  await show(saved);
  await pass(2000);

  await act(async () => router.push('/b'));
  expect(part('Toast.message').textContent).toBe('Trip saved');

  await pass(time.toast - 2001);
  expect(panel()).not.toBeNull();
  await pass(1);
  expect(panel()).toBeNull();
});

test('C13 over a toast', async () => {
  const drawn = await drawToasts();
  await show(failed);

  await drawn.update(
    <UIProvider appName="Fixture">
      <ToastCaller />
      <ConfirmDialog open title="Delete trip?" confirmLabel="Delete" onConfirm={() => {}} onCancel={() => {}} />
    </UIProvider>,
  );

  const dialog = screen.getByRole('dialog');
  const root = part('Announcer.status').parentElement!;
  expect(root.contains(panel())).toBe(true);
  expect(root.contains(dialog)).toBe(false);
  expect(comesBefore(panel()!, dialog)).toBe(true);
  const order = Number(getComputedStyle(panel()!).zIndex);
  // over the page, whose parts are at 0, and under a dialog
  expect(order).toBeGreaterThan(0);
  expect(order).toBeLessThan(9999);
});

test("C13 a dialog's end shows a toast", async () => {
  mockMotion(false);
  const Page = () => {
    const [open, setOpen] = useState(true);
    const toast = useToast();
    const confirm = () => {
      setOpen(false);
      toast.show(deleted());
    };

    return (
      <Screen title="Trips">
        <ConfirmDialog open={open} title="Delete trip?" confirmLabel="Delete" onConfirm={confirm} onCancel={() => {}} />
      </Screen>
    );
  };
  await drawScreen(<Page />);

  await click(button('Delete'));
  await pass(motion.exit);

  expect(screen.queryByRole('dialog')).toBeNull();
  expect(heard()).toEqual(['Trip deleted', '']);
  expect(panel()).not.toBeNull();
});

test('a toast that has left is held nowhere, nor its announced words, nor what its action closes over', async () => {
  mockMotion(false);
  await drawToasts();
  const held = await (async () => {
    const onPress = () => {};
    await show(deleted(onPress));

    return { action: new WeakRef(onPress), words: new WeakRef(part('Announcer.status').firstChild!) };
  })();
  await dismiss();
  await pass(motion.exit);
  jest.useRealTimers();
  setFlagsFromString('--expose-gc');
  const collect = runInNewContext('gc') as () => void;

  // a WeakRef holds what it refers to until the turn it was made in is over
  await new Promise((resolve) => setTimeout(resolve, 0));
  collect();

  expect(held.action.deref()).toBeUndefined();
  // not the node itself, which a failure would print in full
  expect(held.words.deref()?.textContent).toBeUndefined();
});
