import { act } from '@testing-library/react-native';
import { AccessibilityInfo, DeviceEventEmitter } from 'react-native';

import { draw } from '../../test/draw';
import { setInsets } from '../../test/mocks';
import { dismiss, show, ToastCaller } from '../../test/toast';
import { UIProvider } from '.';

const drawToasts = () => draw(<UIProvider appName="Fixture"><ToastCaller /></UIProvider>);
const keyboard = (event: string, height: number) => act(async () => {
  DeviceEventEmitter.emit(event, { endCoordinates: { screenX: 0, screenY: 844 - height, width: 390, height } });
});

test('C14 announced', async () => {
  const speak = jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockClear();
  await drawToasts();

  await show({ message: 'Trip saved' });
  await show({ message: 'Trip saved' });
  await show({ message: "Couldn't save the trip.", kind: 'failed' });
  // dropped, so it is not read
  await show({ message: 'Trip saved' });
  await dismiss();

  expect(speak.mock.calls).toEqual([['Trip saved'], ['Trip saved'], ["Error: Couldn't save the trip."]]);
});

test('C14 keyboard', async () => {
  setInsets({ bottom: 34 });
  const drawn = await drawToasts();
  const bottom = () => drawn.style('Toast.panel', 'bottom');
  await show({ message: 'Trip deleted', kind: 'failed' });
  expect(bottom()).toBe(50);

  await keyboard('keyboardWillShow', 300);
  expect(bottom()).toBe(316);

  await keyboard('keyboardWillHide', 0);
  expect(bottom()).toBe(50);
});

test('C14 keyboard: nothing listens once the app has gone', async () => {
  const listening = () => ['keyboardWillShow', 'keyboardWillHide'].map((event) => DeviceEventEmitter.listenerCount(event));
  const drawn = await drawToasts();
  expect(listening()).toEqual([1, 1]);

  await drawn.unmount();

  expect(listening()).toEqual([0, 0]);
});

test('C14 keyboard: open before the toast', async () => {
  setInsets({ bottom: 34 });
  const drawn = await drawToasts();
  await keyboard('keyboardWillShow', 300);

  await show({ message: 'Trip saved' });

  expect(drawn.style('Toast.panel', 'bottom')).toBe(316);
});
