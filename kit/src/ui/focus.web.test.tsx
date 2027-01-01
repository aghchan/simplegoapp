import { act, screen } from '@testing-library/react';
import { router } from 'expo-router';
import { useState, type ReactElement } from 'react';

import { drawScreen, layout } from '../../test/app';
import { drawApp } from '../../test/router';
import {
  Banner, Button, DateField, DragHandle, ErrorState, Header, IconButton, LinkButton, ListRow, LoadingState, Screen, SegmentedControl,
  Select, Text, TextArea, TextField, TimeField,
} from '.';
import { focusById, focusOpener } from './focus';

const press = () => {};
const title = () => screen.getByRole('heading', { level: 1 });
let focus: jest.SpyInstance;

/** the arguments of each call that put focus on an element since the test began to listen */
const callsOn = (element: HTMLElement) => focus.mock.calls.filter((_, index) => focus.mock.contexts[index] === element);

/** a screen that shows one thing and then another */
async function drawSwap(before: ReactElement, after: ReactElement | null): Promise<() => Promise<void>> {
  let swap: () => void;
  const Swapping = () => {
    const [swapped, setSwapped] = useState(false);
    swap = () => setSwapped(true);

    return swapped ? after : before;
  };
  await drawScreen(<Screen title="Trips"><Swapping /></Screen>);

  return () => act(async () => swap());
}

async function hold(part: string): Promise<HTMLElement> {
  const [control] = screen.getAllByTestId(part);
  await act(async () => control.focus());
  expect(document.activeElement).toBe(control);
  focus = jest.spyOn(HTMLElement.prototype, 'focus').mockClear();

  return control;
}

const name = { label: 'Name', value: 'Rome', onChange: press };
const locked = { disabled: true, disabledReason: 'Sign in to edit.' } as const;
const day = { label: 'Day', options: [{ value: 'a', label: 'Monday' }, { value: 'b', label: 'Tuesday' }], value: 'a', onChange: press };
const date = { label: 'Day', value: '2026-12-25', onChange: press };
const time = { label: 'Start', value: '09:30', onChange: press };
const retry = { label: 'Try again', onPress: press };
const save = <Button label="Save" onPress={press} />;

test.each<[name: string, part: string, before: ReactElement, after: ReactElement | null]>([
  ['Button', 'Button.fill', save, null],
  ['IconButton', 'IconButton.fill', <IconButton key="1" icon="edit" label="Edit" id="edit" onPress={press} />, null],
  ['DragHandle', 'DragHandle.fill', <DragHandle key="1" label="Move Breakfast" id="move-1" onPress={press} />, null],
  ['LinkButton', 'LinkButton.fill', <LinkButton key="1" label="Trips" href="/trips" />, null],
  ['LinkButton, an action', 'LinkButton.fill', <LinkButton key="1" label="Undo" onPress={press} />, null],
  ['LinkButton, external', 'LinkButton.fill', <LinkButton key="1" label="Airbnb" href="https://x.example" external />, null],
  ['Button turned disabled', 'Button.fill', save, <Button label="Save" onPress={press} disabled disabledReason="Add a name first." />],
  ['TextField', 'TextField.fill', <TextField key="1" {...name} />, null],
  ['TextArea', 'TextArea.fill', <TextArea key="1" {...name} />, null],
  ['TextField turned disabled', 'TextField.fill', <TextField key="1" {...name} />, <TextField key="1" {...name} {...locked} />],
  ['TextArea turned disabled', 'TextArea.fill', <TextArea key="1" {...name} />, <TextArea key="1" {...name} {...locked} />],
  ['Select', 'Select.fill', <Select key="1" {...day} />, null],
  ['Select turned disabled', 'Select.fill', <Select key="1" {...day} />, <Select key="1" {...day} {...locked} />],
  ['DateField', 'DateField.fill', <DateField key="1" {...date} />, null],
  ['DateField turned disabled', 'DateField.fill', <DateField key="1" {...date} />, <DateField key="1" {...date} {...locked} />],
  ['TimeField', 'TimeField.fill', <TimeField key="1" {...time} />, null],
  ['TimeField turned disabled', 'TimeField.fill', <TimeField key="1" {...time} />, <TimeField key="1" {...time} {...locked} />],
  ['a segment', 'SegmentedControl.segment', <SegmentedControl key="1" {...day} />, null],
  ['ListRow', 'ListRow.fill', <ListRow key="1" title="Day 12" href="/trips/12" />, null],
  ['ListRow, a button', 'ListRow.fill', <ListRow key="1" title="Day 12" onPress={press} />, null],
  [
    "an ErrorState's action", 'Button.fill', <ErrorState key="1" message="Couldn't load your trips." action={retry} />,
    <LoadingState key="2" label="Loading trips…" />,
  ],
  ["a Banner's action", 'LinkButton.fill', <Banner key="1" word="Offline." action={retry} />, null],
  [
    "a Banner's action, which the Banner drops", 'LinkButton.fill', <Banner key="1" word="Couldn't refresh." action={retry} />,
    <Banner key="1" word="Couldn't refresh." message="Trying again…" />,
  ],
])('C4 focus when a control leaves: %s', async (_, part, before, after) => {
  const swap = await drawSwap(before, after);
  await hold(part);

  await swap();

  expect(document.activeElement).toBe(title());
  expect(callsOn(title())).toEqual([[{ preventScroll: true }]]);
});

test('C4 focus when a control leaves: one of the Header', async () => {
  let signOut: () => void;
  const Bar = () => {
    const [links, setLinks] = useState([{ href: '/', label: 'Home' }]);
    signOut = () => setLinks([]);

    return <Header links={links} />;
  };
  await drawScreen(<Screen title="Trips"><Text>Breakfast</Text></Screen>, <Bar />);
  await hold('Header.link');

  await act(async () => signOut());

  expect(document.activeElement).toBe(title());
});

test('C4 focus when a control leaves: one that has no focus moves none', async () => {
  const swap = await drawSwap(<><DragHandle label="Move" onPress={press} />{save}</>, <><Text>Moved</Text>{save}</>);
  const button = await hold('Button.fill');

  await swap();

  expect(document.activeElement).toBe(button);
  expect(focus).not.toHaveBeenCalled();
});

test('C4 focus when a control leaves: focus that something else took stays there', async () => {
  const swap = await drawSwap(save, <input data-testid="taken" ref={(element) => element?.focus()} />);
  await hold('Button.fill');

  await swap();

  expect(document.activeElement).toBe(screen.getByTestId('taken'));
});

test('C4 focus when a control leaves: one that stays keeps its focus, with a new id too', async () => {
  const swap = await drawSwap(
    <DragHandle label="Move Breakfast" id="move-1" onPress={press} />, <DragHandle label="Move Lunch" id="move-2" onPress={press} />,
  );
  const handle = await hold('DragHandle.fill');

  await swap();

  expect(handle.id).toBe('move-2');
  expect(document.activeElement).toBe(handle);
  expect(focus).not.toHaveBeenCalled();
});

test('C4 focus when a control leaves: a busy button that turns disabled', async () => {
  const swap = await drawSwap(
    <Button label="Save" onPress={press} busy busyLabel="Saving…" />,
    <Button label="Save" onPress={press} disabled disabledReason="Add a name first." />,
  );
  await hold('Button.fill');

  await swap();

  expect(document.activeElement).toBe(title());
});

test('C5 a moved handle', async () => {
  const handle = <DragHandle label="Move Breakfast" id="move-1" onPress={press} />;
  const swap = await drawSwap(<div key="monday">{handle}</div>, <div key="tuesday">{handle}</div>);
  const before = await hold('DragHandle.fill');

  await swap();

  const after = screen.getByTestId('DragHandle.fill');
  expect(after).not.toBe(before);
  expect(document.activeElement).toBe(after);
  // a plain call, which brings the item into view in its new place
  expect(callsOn(after)).toEqual([[]]);
});

test('C5 a moved handle: what has its id now is disabled', async () => {
  const swap = await drawSwap(
    <div key="monday"><IconButton icon="edit" label="Edit" id="edit" onPress={press} /></div>,
    // an app's own, because the kit disables no control that takes an id
    <div key="tuesday"><button data-testid="disabled" id="edit" disabled>Edit</button></div>,
  );
  await hold('IconButton.fill');

  await swap();

  // jsdom would focus it, which a browser does not
  expect(callsOn(screen.getByTestId('disabled'))).toEqual([]);
  expect(document.activeElement).toBe(title());
});

test('an id is looked up in the focused screen alone', async () => {
  const handle = <DragHandle label="Move Breakfast" id="move-1" onPress={press} />;
  await drawApp({
    _layout: layout(),
    index: () => <Screen title="Trips">{handle}</Screen>,
    'b/index': () => <Screen title="Rome">{handle}</Screen>,
  }, '/');
  await act(async () => router.push('/b'));
  const [behind, front] = screen.getAllByTestId('DragHandle.fill');

  await act(async () => focusById('move-1'));
  expect(document.activeElement).toBe(front);

  await act(async () => focusOpener(behind));
  expect(document.activeElement).toBe(front);

  await act(async () => focusById('no "such" id'));
  expect(document.activeElement).toBe(screen.getByText('Rome'));
});

test('an opener that is still there gets the focus back, and one that has gone leaves it to the title', async () => {
  await drawScreen(<Screen title="Trips">{save}</Screen>);
  const button = screen.getByTestId('Button.fill');

  await act(async () => focusOpener(button));
  expect(document.activeElement).toBe(button);

  for (const opener of [document.createElement('button'), null]) {
    await act(async () => button.focus());
    await act(async () => focusOpener(opener));
    expect(document.activeElement).toBe(title());
  }
});

test('an opener that is the title gets the focus back with no scroll', async () => {
  await drawScreen(<Screen title="Trips">{save}</Screen>);
  await hold('Button.fill');

  await act(async () => focusOpener(title()));

  expect(document.activeElement).toBe(title());
  expect(callsOn(title())).toEqual([[{ preventScroll: true }]]);
});

test('a title that has the focus is not given it again', async () => {
  await drawScreen(<Screen title="Trips">{save}</Screen>);
  focus = jest.spyOn(HTMLElement.prototype, 'focus').mockClear();

  await act(async () => focusOpener(null));

  expect(document.activeElement).toBe(title());
  expect(focus).not.toHaveBeenCalled();
});
