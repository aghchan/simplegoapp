import { act, fireEvent, screen } from '@testing-library/react-native';
import { AccessibilityInfo, DeviceEventEmitter } from 'react-native';

import { drawScreen } from '../../test/app';
import { Screen, Text } from '.';

const copy = <Text>Breakfast</Text>;
const { measureInWindow } = jest.requireActual<{ default: { measureInWindow: jest.Mock } }>(
  '@react-native/jest-preset/jest/MockNativeMethods',
).default;
type Measured = (x: number, y: number, width: number, height: number) => void;

afterEach(() => measureInWindow.mockReset());

const scrollViews = () => screen.root!.queryAll(({ type }) => type === 'RCTScrollView');

test('C1 focus', async () => {
  const send = jest.spyOn(AccessibilityInfo, 'sendAccessibilityEvent').mockClear();
  await drawScreen(<Screen title="Trips">{copy}</Screen>);
  const title = screen.getByTestId('Screen.title');

  expect(title.props.accessibilityRole).toBe('header');
  expect(send).toHaveBeenCalledTimes(1);
  const [handle, event] = send.mock.calls[0] as unknown as [{ props: { testID: string } }, string];
  expect([handle.props.testID, event]).toEqual(['Screen.title', 'focus']);
});

test('C1 back: its name', async () => {
  await drawScreen(<Screen title="Rome" back={{ href: '/trips' }}>{copy}</Screen>);

  expect(screen.getByRole('link', { name: 'Back' }).props.href).toBe('/trips');
});

test('C1 scroll', async () => {
  await drawScreen(<Screen title="Trips">{copy}</Screen>);
  const views = scrollViews();

  expect(views).toHaveLength(1);
  expect(views[0].props.horizontal).toBeFalsy();
  expect(views[0].queryAll(({ props }) => props.testID === 'Screen.children')).toHaveLength(1);
});

test('C1 scroll: without it', async () => {
  await drawScreen(<Screen title="Trips" scroll={false}>{copy}</Screen>);

  expect(scrollViews()).toHaveLength(0);
  expect(screen.getByTestId('Screen.room').queryAll(({ props }) => props.testID === 'Screen.children')).toHaveLength(1);
});

test('C1 keyboard props', async () => {
  await drawScreen(<Screen title="Trips">{copy}</Screen>);

  expect(scrollViews()[0].props).toMatchObject({
    automaticallyAdjustKeyboardInsets: true, keyboardShouldPersistTaps: 'handled', keyboardDismissMode: 'interactive',
  });
});

const place = (y: number, height: number) =>
  measureInWindow.mockImplementation((measured: Measured) => measured(0, y, 320, height));
const keyboard = (event: string, screenY: number) => act(async () => {
  DeviceEventEmitter.emit(event, { endCoordinates: { screenX: 0, screenY, width: 320, height: 300 } });
});
const lay = () => fireEvent(screen.getByTestId('Screen.room'), 'layout', { nativeEvent: { layout: {} } });

test('C1 keyboard room', async () => {
  place(168, 642);
  const drawn = await drawScreen(<Screen title="Trips" scroll={false}>{copy}</Screen>);
  const room = () => drawn.style('Screen.room', 'paddingBottom');
  await lay();
  expect(room()).toBe(0);

  await keyboard('keyboardWillShow', 544);
  expect(room()).toBe(266);

  place(168, 622);
  await lay();
  expect(room()).toBe(246);

  await keyboard('keyboardWillHide', 844);
  expect(room()).toBe(0);
  await lay();
  expect(room()).toBe(0);
});

test('C1 keyboard room: nothing listens once the screen has gone', async () => {
  const listening = () => ['keyboardWillShow', 'keyboardWillHide'].map((event) => DeviceEventEmitter.listenerCount(event));
  const drawn = await drawScreen(<Screen title="Trips" scroll={false}>{copy}</Screen>);
  // the toast's and the room's
  expect(listening()).toEqual([2, 2]);

  await drawn.unmount();

  expect(listening()).toEqual([0, 0]);
});

test.each([0, 900])('C1 keyboard room: a top edge of %i', async (screenY) => {
  place(168, 642);
  const drawn = await drawScreen(<Screen title="Trips" scroll={false}>{copy}</Screen>);

  await keyboard('keyboardWillShow', screenY);

  expect(drawn.style('Screen.room', 'paddingBottom')).toBe(0);
});

test('C1 keyboard room: a measurement that comes after the keyboard has gone', async () => {
  let answer: Measured | undefined;
  measureInWindow.mockImplementation((measured: Measured) => {
    answer = measured;
  });
  const drawn = await drawScreen(<Screen title="Trips" scroll={false}>{copy}</Screen>);
  await keyboard('keyboardWillShow', 544);
  await keyboard('keyboardWillHide', 844);

  await act(async () => answer!(0, 168, 320, 642));

  expect(drawn.style('Screen.room', 'paddingBottom')).toBe(0);
});
