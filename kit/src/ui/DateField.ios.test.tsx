import { screen } from '@testing-library/react-native';
import { useState, type ComponentProps } from 'react';
import { Keyboard } from 'react-native';

import { holdClock } from '../../test/clock';
import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import type { Drawn } from '../../test/drawn';
import { mockMotion } from '../../test/motion';
import { pickerProps, turnPicker } from '../../test/picker';
import { DateField, TimeField, tokens, UIProvider } from '.';

type Props = ComponentProps<typeof DateField>;

const { color, space } = tokens.light;
const onChange = jest.fn();
const names = ['DateField', 'TimeField'] as const;
const Fields = { DateField, TimeField };
const filled = { DateField: '2026-12-25', TimeField: '09:30' };
const locked = { disabled: true, disabledReason: 'Sign in to edit.' } as const;

/** a field in a screen that keeps what it is given */
function Kept({ name, ...props }: { name: (typeof names)[number] } & Partial<Props>) {
  const [value, setValue] = useState(props.value ?? filled[name]);
  const Field = Fields[name];

  return (
    <Field
      {...{ label: 'When', ...props } as Props}
      value={value}
      onChange={(next) => {
        onChange(next);
        setValue(next);
      }}
    />
  );
}

const when = (name: (typeof names)[number], props: Partial<Props> = {}) => (
  <UIProvider appName="Fixture"><Kept name={name} {...props} /></UIProvider>
);

async function open(name: (typeof names)[number], props: Partial<Props> = {}): Promise<Drawn> {
  const drawn = await draw(when(name, props));
  await drawn.press(`${name}.fill`);

  return drawn;
}

const buttons = (drawn: Drawn) => Array.from({ length: drawn.count('Button.label') }, (_, index) => drawn.text('Button.label', index));
const pressButton = (drawn: Drawn, label: string) => drawn.press('Button.fill', buttons(drawn).indexOf(label));
const exposed = (name: string) => screen.getByTestId(`${name}.fill`).props.accessibilityValue.text;
/** a day as the picker is given it; the month is counted from 0 */
const dateAt = (year: number, month: number, day: number) => new Date(year, month, day, 12, 1);
/** a time as the picker is given it, on the day that stands for every time */
const timeAt = (hour: number, minute = 0) => Date.UTC(1970, 0, 2, hour, minute);
const plain = (text: string) => text.replace(/\s/g, ' ');

beforeEach(() => {
  mockMotion(true);
  holdClock();
  jest.setSystemTime(new Date(2027, 2, 10, 21, 30));
  onChange.mockReset();
});

afterEach(() => jest.useRealTimers());

test.each(names)('C9 iOS opening: %s', async (name) => {
  const dismiss = jest.spyOn(Keyboard, 'dismiss').mockClear();
  const drawn = await draw(when(name));
  expect([drawn.count('Dialog.panel'), dismiss.mock.calls.length]).toEqual([0, 0]);

  await drawn.press(`${name}.fill`);

  expect(drawn.text('Dialog.title')).toBe('When');
  expect(dismiss).toHaveBeenCalledTimes(1);
  const date = name === 'DateField';
  expect(pickerProps(name)).toMatchObject({
    mode: date ? 'date' : 'time', displayIOS: date ? 'inline' : 'spinner', themeVariant: 'light', accentColor: color.primary,
  });
  expect(pickerProps(name).timeZoneName).toBe(date ? undefined : 'UTC');
  // the row reaches from border to border
  expect(['marginLeft', 'marginRight'].map((side) => drawn.style('Dialog.body', side))).toEqual([-space[24], -space[24]]);
  expect(['paddingLeft', 'paddingRight'].map((side) => drawn.contentStyle('Dialog.body', side) ?? 0)).toEqual([0, 0]);
});

test.each(names)('C9 iOS opening: in dark, %s', async (name) => {
  setDevice({ scheme: 'dark' });

  await open(name);

  expect(pickerProps(name)).toMatchObject({ themeVariant: 'dark', accentColor: tokens.dark.color.primary });
});

test('C9 iOS opening: the bounds', async () => {
  const day = await open('DateField', { min: '2026-12-01', max: '2027-01-31' });
  expect([pickerProps('DateField').minimumDate, pickerProps('DateField').maximumDate])
    .toEqual([dateAt(2026, 11, 1).getTime(), dateAt(2027, 0, 31).getTime()]);
  await day.unmount();

  await open('TimeField', { min: '09:00', max: '17:00' });
  expect([pickerProps('TimeField').minimumDate, pickerProps('TimeField').maximumDate])
    .toEqual([timeAt(9), timeAt(17)]);
});

// datetimepicker's iOS code sets no date that is 0 ms, its default, and reads a bound of 0 as none
test('C9 iOS midnight is not 0 ms, as a value and as a bound', async () => {
  const drawn = await open('TimeField', { value: '00:00', min: '00:00', max: '00:00' });

  const { date, minimumDate, maximumDate } = pickerProps('TimeField');
  for (const given of [date, minimumDate, maximumDate]) {
    expect(given).not.toBe(0);
    expect(new Date(given!).toISOString()).toContain('T00:00:00.000Z');
  }
  await pressButton(drawn, 'Done');
  expect(onChange.mock.calls).toEqual([['00:00']]);
});

test.each(names)('C9 empty bounds: %s', async (name) => {
  await open(name, { min: '', max: '' });

  expect([pickerProps(name).minimumDate, pickerProps(name).maximumDate]).toEqual([undefined, undefined]);
});

test.each(names)('C9 iOS buttons: their order and looks, %s', async (name) => {
  const drawn = await open(name);

  expect(buttons(drawn)).toEqual(['Cancel', 'Clear', 'Done']);
  expect([0, 1, 2].map((index) => drawn.style('Button.fill', 'backgroundColor', index)))
    .toEqual([color.surface, color.surface, color.primary]);
});

test.each([
  ['DateField', dateAt(2027, 0, 2), '2027-01-02'], ['TimeField', new Date(timeAt(18, 5)), '18:05'],
] as const)('C9 iOS buttons: Done, %s', async (name, turned, value) => {
  const drawn = await open(name);

  await turnPicker(name, turned);
  // the picker is given back what it was turned to
  expect(pickerProps(name).date).toBe(turned.getTime());
  expect(onChange).not.toHaveBeenCalled();
  await pressButton(drawn, 'Done');

  expect(onChange.mock.calls).toEqual([[value]]);
  expect(drawn.count('Dialog.panel')).toBe(0);
});

test.each(names.flatMap((name) => ['Cancel', 'the scrim'].map((how) => [how, name] as const)))(
  'C9 iOS buttons: %s, %s',
  async (how, name) => {
    const drawn = await open(name);
    const before = pickerProps(name).date;
    await turnPicker(name, before + 60 * 60 * 1000);

    if (how === 'Cancel') await pressButton(drawn, 'Cancel');
    else await drawn.press('Dialog.scrim');

    expect(onChange).not.toHaveBeenCalled();
    expect(drawn.count('Dialog.panel')).toBe(0);
    // what the picker was turned to is forgotten
    await drawn.press(`${name}.fill`);
    expect(pickerProps(name).date).toBe(before);
  },
);

test.each(names)('C9 iOS buttons: Clear, %s', async (name) => {
  const drawn = await open(name);

  await pressButton(drawn, 'Clear');

  expect(onChange.mock.calls).toEqual([['']]);
  expect(drawn.count('Dialog.panel')).toBe(0);
  expect(drawn.text(`${name}.placeholder`)).toBe('Choose…');
});

test.each(names.flatMap((name) => [[name, { required: true }], [name, { value: '' }]] as const))(
  'C9 iOS buttons: no Clear, %s %j',
  async (name, props) => {
    expect(buttons(await open(name, props))).toEqual(['Cancel', 'Done']);
  },
);

test('C9 iOS buttons: a dialog that is leaving does nothing', async () => {
  mockMotion(false);
  const drawn = await open('DateField');
  await pressButton(drawn, 'Done');
  expect(drawn.count('Dialog.panel')).toBe(1);

  await turnPicker('DateField', dateAt(2027, 0, 2));
  for (const label of ['Done', 'Clear', 'Cancel']) await pressButton(drawn, label);

  expect(onChange.mock.calls).toEqual([['2026-12-25']]);
  expect(pickerProps('DateField').date).toBe(dateAt(2026, 11, 25).getTime());
});

test.each<[name: (typeof names)[number], props: Partial<Props>, opensOn: string]>([
  ['DateField', { value: '' }, '2027-03-10'],
  ['DateField', { value: '', min: '2027-06-01' }, '2027-06-01'],
  ['DateField', { value: '', max: '2026-06-01' }, '2026-06-01'],
  ['DateField', { value: '2026-12-25', min: '2027-01-01' }, '2027-01-01'],
  ['DateField', { value: '2026-12-25', max: '2026-12-01' }, '2026-12-01'],
  ['TimeField', { value: '' }, '12:00'],
  ['TimeField', { value: '', min: '14:00' }, '14:00'],
  ['TimeField', { value: '', max: '09:00' }, '09:00'],
  ['TimeField', { value: '09:30', min: '10:00' }, '10:00'],
  ['TimeField', { value: '09:30', max: '08:00' }, '08:00'],
])('C9 iOS where it opens: %s %j', async (name, props, opensOn) => {
  const drawn = await draw(when(name, props));
  const shown = { DateField: 'Dec 25, 2026', TimeField: '9:30 AM' }[name];
  // as given, whatever the bounds are
  expect(plain(exposed(name))).toBe(props.value ? shown : 'Choose…');

  await drawn.press(`${name}.fill`);

  const [year, month, day] = opensOn.split('-').map(Number);
  const [hour, minute] = opensOn.split(':').map(Number);
  expect(pickerProps(name).date).toBe(
    name === 'DateField' ? dateAt(year, month - 1, day).getTime() : timeAt(hour, minute),
  );
  await pressButton(drawn, 'Done');
  expect(onChange.mock.calls).toEqual([[opensOn]]);
});

test('C9 iOS year 99', async () => {
  const drawn = await draw(when('DateField', { value: '0099-12-25' }));
  expect(drawn.text('DateField.value')).toBe('Dec 25, 99');

  await drawn.press('DateField.fill');
  expect(new Date(pickerProps('DateField').date).getFullYear()).toBe(99);
  await pressButton(drawn, 'Done');
  await drawn.press('DateField.fill');
  await turnPicker('DateField', pickerProps('DateField').date);
  await pressButton(drawn, 'Done');

  expect(onChange.mock.calls).toEqual([['0099-12-25'], ['0099-12-25']]);
});

test.each([
  ['DateField', 'Dec 25, 2026', dateAt(2027, 0, 2), 'Jan 2, 2027'],
  ['TimeField', '9:30 AM', new Date(timeAt(18, 5)), '6:05 PM'],
] as const)('C9 iOS exposes: %s', async (name, before, turned, after) => {
  const drawn = await draw(when(name));
  const field = screen.getByRole('button', { name: 'When' });
  expect(field).toBe(screen.getByTestId(`${name}.fill`));
  expect(field.props.accessibilityLabel).toBe('When');
  expect(plain(exposed(name))).toBe(before);
  expect(drawn.text(`${name}.value`)).toBe(exposed(name));
  expect(drawn.inside(`${name}.fill`)).toEqual([`${name}.value`, `${name}.icon`]);
  expect(drawn.stroke(`${name}.icon`)).toBe(color.muted);
  // the text takes the rest of the width, so the icon is at the end edge
  expect(['flexGrow', 'flexShrink'].map((part) => drawn.style(`${name}.value`, part))).toEqual([1, 1]);

  await drawn.press(`${name}.fill`);
  await turnPicker(name, turned);
  await pressButton(drawn, 'Done');

  expect(plain(exposed(name))).toBe(after);
  expect(drawn.text(`${name}.value`)).toBe(exposed(name));
});

test.each(names)('C9 iOS exposes: empty, %s', async (name) => {
  const drawn = await draw(when(name, { value: '' }));

  expect(screen.getByRole('button', { name: 'When' }).props.accessibilityValue.text).toBe('Choose…');
  expect([drawn.count(`${name}.value`), drawn.text(`${name}.placeholder`)]).toEqual([0, 'Choose…']);
});

test.each(names)('C9 disabled: while its dialog is open, %s', async (name) => {
  const drawn = await open(name);

  await drawn.update(when(name, locked));
  expect(drawn.count('Dialog.panel')).toBe(0);

  await drawn.update(when(name));
  expect(drawn.count('Dialog.panel')).toBe(0);
  expect(onChange).not.toHaveBeenCalled();
});
