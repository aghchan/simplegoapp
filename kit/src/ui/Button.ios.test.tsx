import { act, screen } from '@testing-library/react-native';

import { draw } from '../../test/draw';
import { Button } from '.';

const onPress = jest.fn();
const live = <Button label="Save" onPress={onPress} />;
const busy = <Button label="Save" onPress={onPress} busy busyLabel="Saving…" />;
const disabled = <Button label="Save" onPress={onPress} disabled disabledReason="Add a name first." />;

const fill = () => screen.getByTestId('Button.fill');
const said = () => [fill().props.accessibilityState?.disabled ?? false, fill().props.accessibilityState?.busy ?? false];

beforeEach(() => onPress.mockClear());

test('C4 busy', async () => {
  await draw(busy);
  expect(screen.getByRole('button', { name: 'Saving…', disabled: true, busy: true })).toBe(fill());

  // fireEvent passes over what is unavailable, and a tap of VoiceOver's does not
  await act(async () => fill().props.onClick({}));

  expect(onPress).not.toHaveBeenCalled();
});

test('C4 live again', async () => {
  const drawn = await draw(busy);
  await drawn.update(live);
  expect(said()).toEqual([false, false]);

  await act(async () => fill().props.onClick({}));

  expect(onPress).toHaveBeenCalledTimes(1);
});

test('C4 disabled', async () => {
  await draw(disabled);

  expect(said()).toEqual([true, false]);
});
