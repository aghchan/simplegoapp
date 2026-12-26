import type { ReactElement } from 'react';

import { draw } from '../../test/draw';
import { mockMotion } from '../../test/motion';
import { DateField, TimeField, UIProvider } from '.';

const onChange = jest.fn();
const provided = (element: ReactElement) => <UIProvider appName="App">{element}</UIProvider>;
const fields = [['DateField', DateField], ['TimeField', TimeField]] as const;
const locked = { disabled: true, disabledReason: 'Sign in to edit.' } as const;

beforeEach(() => {
  mockMotion(true);
  onChange.mockReset();
});

const props = ['value', 'min', 'max'] as const;
const refused = [
  ...['2026-02-30', '12/25/2026', '25:00'].flatMap((text) =>
    props.map((prop) => ['DateField', DateField, prop, text, `DateField: ${prop} must be YYYY-MM-DD`] as const)),
  ...['25:00', '2026-02-30', '12/25/2026'].flatMap((text) =>
    props.map((prop) => ['TimeField', TimeField, prop, text, `TimeField: ${prop} must be HH:MM`] as const)),
];

test.each(refused)('C9 refused: %s %s, %s %s', async (_, Field, prop, text, message) => {
  jest.spyOn(console, 'error').mockImplementation(() => {});

  await expect(draw(provided(<Field label="When" value="" onChange={onChange} {...{ [prop]: text }} />)))
    .rejects.toThrow(new RegExp(`^${message}$`));
});

test('C9 refused: min after max', async () => {
  jest.spyOn(console, 'error').mockImplementation(() => {});
  const props = { label: 'When', value: '', onChange };

  await expect(draw(provided(<DateField {...props} min="2026-12-26" max="2026-12-25" />)))
    .rejects.toThrow(/^DateField: min is after max$/);
  await expect(draw(provided(<TimeField {...props} min="09:01" max="09:00" />))).rejects.toThrow(/^TimeField: min is after max$/);
});

test.each(['0001-01-01', '9999-12-31'])('C9 refused: the year of %s is real', async (value) => {
  const drawn = await draw(provided(<DateField label="Day" value={value} min={value} max={value} onChange={onChange} />));

  expect(drawn.count('DateField.fill')).toBe(1);
});

test.each(fields)('C9 empty bounds: %s', async (component, Field) => {
  const drawn = await draw(provided(<Field label="When" value="" min="" max="" onChange={onChange} />));

  expect(drawn.count(`${component}.fill`)).toBe(1);
});

test.each(fields)('C9 disabled: %s', async (component, Field) => {
  const drawn = await draw(provided(<Field label="When" value="" onChange={onChange} {...locked} error="Choose one." />));

  await drawn.press(`${component}.fill`);

  expect(drawn.count('Dialog.panel')).toBe(0);
  expect(drawn.focusable(`${component}.fill`)).toBe(false);
  expect(onChange).not.toHaveBeenCalled();
  expect([drawn.text(`${component}.reason`), drawn.text(`${component}.error`)]).toEqual(['Sign in to edit.', '']);
});

test('C9 disabled: its types', () => {
  const shared = { label: 'When', value: '', onChange };
  // @ts-expect-error disabled needs a disabledReason
  expect(<DateField {...shared} disabled />).toBeTruthy();
  // @ts-expect-error disabled needs a disabledReason
  expect(<TimeField {...shared} disabled />).toBeTruthy();
  // @ts-expect-error a Screen puts focus on its title
  expect(<DateField {...shared} autoFocus />).toBeTruthy();
  // @ts-expect-error a Screen puts focus on its title
  expect(<TimeField {...shared} autoFocus />).toBeTruthy();
});
