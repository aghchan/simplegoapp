import { act, screen } from '@testing-library/react';

import { draw } from '../../test/draw';
import { pressKey } from '../../test/enter.web';
import { Button } from '.';

const onPress = jest.fn();
const live = <Button label="Save" onPress={onPress} />;
const busy = <Button label="Save" onPress={onPress} busy busyLabel="Saving…" />;
const disabled = <Button label="Save" onPress={onPress} disabled disabledReason="Add a name first." />;

const button = () => screen.getByRole('button');
const said = () => ['aria-disabled', 'aria-busy', 'disabled'].map((name) => button().getAttribute(name));

beforeEach(() => onPress.mockClear());

test.each(['Enter', ' '])('C4 press: the key %j', async (key) => {
  await draw(live);

  await pressKey(screen.getByRole('button', { name: 'Save' }), key);

  expect(onPress).toHaveBeenCalledTimes(1);
});

test('C4 disabled', async () => {
  await draw(disabled);
  const reason = document.getElementById(button().getAttribute('aria-describedby')!);

  expect(button().tabIndex).not.toBe(0);
  expect((button() as HTMLButtonElement).disabled).toBe(true);
  expect(reason?.textContent).toBe('Add a name first.');
});

test('C4 disabled: a live button and a busy one are described by nothing', async () => {
  const drawn = await draw(live);
  expect(button().hasAttribute('aria-describedby')).toBe(false);

  await drawn.update(busy);
  expect(button().hasAttribute('aria-describedby')).toBe(false);
});

test('C4 busy', async () => {
  const drawn = await draw(live);
  const pressed = button();
  await act(async () => pressed.focus());

  // the second render hands React's props to the element again
  for (const element of [busy, <Button label="Save" onPress={() => onPress()} busy busyLabel="Saving…" />]) {
    await drawn.update(element);
    expect(screen.getByRole('button', { name: 'Saving…' })).toBe(pressed);
    expect(said()).toEqual(['true', 'true', null]);
    expect(pressed.tabIndex).toBe(0);
    expect(document.activeElement).toBe(pressed);
  }

  await drawn.press('Button.fill');
  await pressKey(pressed, 'Enter');
  await pressKey(pressed, ' ');
  expect(onPress).not.toHaveBeenCalled();
});

test('C4 busy from its first render', async () => {
  await draw(busy);

  expect(said()).toEqual(['true', 'true', null]);
});

test('C4 live again', async () => {
  const drawn = await draw(busy);

  await drawn.update(live);

  expect(said()).toEqual([null, null, null]);
});

test('C4 busy, disabled, busy, live', async () => {
  const drawn = await draw(busy);
  const seen = [said()];
  for (const element of [disabled, busy, live]) {
    await drawn.update(element);
    seen.push(said());
  }

  expect(seen).toEqual([['true', 'true', null], ['true', null, ''], ['true', 'true', null], [null, null, null]]);
});

test("a Button's id", async () => {
  await draw(<Button label="Save" onPress={onPress} id="save" />);

  expect(document.getElementById('save')).toBe(button());
});
