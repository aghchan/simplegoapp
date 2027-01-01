import type { ReactElement } from 'react';

import { draw } from '../../test/draw';
import { Button, tokens, UIProvider } from '.';

const { color, type } = tokens.light;
const provided = (element: ReactElement) => <UIProvider appName="App">{element}</UIProvider>;

test('C4 press', async () => {
  const onPress = jest.fn();
  const drawn = await draw(provided(<Button label="Save" onPress={onPress} />));

  await drawn.press('Button.fill');

  expect(drawn.text('Button.fill')).toBe('Save');
  expect(drawn.semantics('Button.fill').role).toBe('button');
  expect(onPress.mock.calls).toEqual([[]]);
});

test('C4 disabled', async () => {
  const onPress = jest.fn();
  const drawn = await draw(provided(<Button label="Save" onPress={onPress} disabled disabledReason="Add a name first." />));

  await drawn.press('Button.fill');

  expect(onPress).not.toHaveBeenCalled();
  expect(drawn.inside('Button.root')).toEqual(['Button.fill', 'Button.label', 'Button.reason']);
  expect(drawn.text('Button.reason')).toBe('Add a name first.');
  expect(drawn.style('Button.root', 'gap')).toBe(4);
  expect(['fontSize', 'lineHeight', 'color'].map((name) => drawn.style('Button.reason', name)))
    .toEqual([type.caption.fontSize, type.caption.lineHeight, color.muted]);
});

test('C4 busy', async () => {
  const onPress = jest.fn();
  const drawn = await draw(provided(<Button label="Save" onPress={onPress} busy busyLabel="Saving…" />));

  await drawn.press('Button.fill');

  expect(drawn.text('Button.root')).toBe('Saving…');
  expect(drawn.count('Button.reason')).toBe(0);
  expect(onPress).not.toHaveBeenCalled();
});

test('C4 live again', async () => {
  const onPress = jest.fn();
  const drawn = await draw(provided(<Button label="Save" onPress={onPress} busy busyLabel="Saving…" />));
  await drawn.update(provided(<Button label="Save" onPress={onPress} />));

  await drawn.press('Button.fill');

  expect(drawn.text('Button.root')).toBe('Save');
  expect(drawn.focusable('Button.fill')).toBe(true);
  expect(onPress).toHaveBeenCalledTimes(1);
});

test('C4 types', async () => {
  const onPress = jest.fn();
  // @ts-expect-error busy needs a busyLabel
  expect(<Button label="Save" onPress={onPress} busy />).toBeTruthy();
  // @ts-expect-error disabled needs a disabledReason
  expect(<Button label="Save" onPress={onPress} disabled />).toBeTruthy();
  // @ts-expect-error untyped code that gives no reason
  const bare = await draw(provided(<Button label="Save" onPress={onPress} disabled />));
  expect(bare.focusable('Button.fill')).toBe(false);
  await bare.unmount();
  // @ts-expect-error a button is never disabled and busy
  const forced = <Button label="Save" onPress={onPress} disabled disabledReason="Add a name first." busy busyLabel="Saving…" />;
  const drawn = await draw(provided(forced));

  await drawn.press('Button.fill');

  expect(drawn.text('Button.label')).toBe('Save');
  expect(drawn.text('Button.reason')).toBe('Add a name first.');
  expect(drawn.focusable('Button.fill')).toBe(false);
  expect(onPress).not.toHaveBeenCalled();
});
