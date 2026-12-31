import type { ComponentProps } from 'react';

import { holdClock } from '../../test/clock';
import { draw } from '../../test/draw';
import { mockMotion } from '../../test/motion';
import { pickerProps, turnPicker } from '../../test/picker';
import { DateField, TimeField, UIProvider } from '.';

// jest is started in each zone by the package's `test` script, because a test cannot change its own
const inDenver = process.env.TZ === 'America/Denver';
const inAuckland = process.env.TZ === 'Pacific/Auckland';

beforeEach(() => {
  mockMotion(true);
  holdClock();
});

afterEach(() => jest.useRealTimers());

/** what "Done" sends for a value, with the picker left alone, and then with it turned to the moment it already shows */
async function throughThePicker(name: 'DateField' | 'TimeField', value: string): Promise<string[]> {
  const onChange = jest.fn();
  const Field: (props: ComponentProps<typeof DateField>) => ReturnType<typeof DateField> = { DateField, TimeField }[name];
  const drawn = await draw(<UIProvider appName="Fixture"><Field label="When" value={value} required onChange={onChange} /></UIProvider>);

  await drawn.press(`${name}.fill`);
  await drawn.press('Button.fill', 1);
  await drawn.press(`${name}.fill`);
  await turnPicker(name, pickerProps(name).date);
  await drawn.press('Button.fill', 1);

  return onChange.mock.calls.flat();
}

test('the zone is one of the two', () => {
  expect(['America/Denver', 'Pacific/Auckland']).toContain(process.env.TZ);
});

if (inDenver) {
  describe('Denver', () => {
    test('its clocks change', () => {
      expect(new Date(2027, 2, 13, 12).getTimezoneOffset()).toBe(420);
      expect(new Date(2027, 2, 14, 12).getTimezoneOffset()).toBe(360);
    });

    test.each(['2027-03-14', '2026-11-01'])('a day they change on: %s', async (value) => {
      expect(await throughThePicker('DateField', value)).toEqual([value, value]);
    });

    test('a time that the day has not', async () => {
      jest.setSystemTime(new Date(2027, 2, 14, 12));

      expect(await throughThePicker('TimeField', '02:30')).toEqual(['02:30', '02:30']);
    });
  });
}

if (inAuckland) {
  describe('Auckland', () => {
    test('its noon is the day before in UTC', () => {
      expect(new Date(2027, 0, 15, 12).getTimezoneOffset()).toBe(-780);
    });

    test('a day', async () => {
      expect(await throughThePicker('DateField', '2027-01-15')).toEqual(['2027-01-15', '2027-01-15']);
    });

    test('the day whose noon is 0 ms, which the picker takes for no date and for no bound', async () => {
      const day = '1970-01-01';
      expect(new Date(1970, 0, 1, 12).getTime()).toBe(0);
      expect(await throughThePicker('DateField', day)).toEqual([day, day]);

      const drawn = await draw(
        <UIProvider appName="Fixture"><DateField label="When" value={day} min={day} max={day} onChange={jest.fn()} /></UIProvider>,
      );
      await drawn.press('DateField.fill');

      const { date, minimumDate, maximumDate } = pickerProps('DateField');
      expect([date, minimumDate, maximumDate]).toEqual([60_000, 60_000, 60_000]);
    });
  });
}
