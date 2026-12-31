import { act, screen } from '@testing-library/react';
import { useState, type ComponentProps, type ReactElement } from 'react';

import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import { typeInto } from '../../test/typing';
import { DateField, TextField, TimeField, tokens, UIProvider } from '.';

const { type } = tokens.light;
const onChange = jest.fn();
const provided = (element: ReactElement) => <UIProvider appName="App">{element}</UIProvider>;
const input = (component: string) => screen.getByTestId<HTMLInputElement>(`${component}.fill`);
const attributes = (component: string, names: string[]) => names.map((name) => input(component).getAttribute(name));
const locked = { disabled: true, disabledReason: 'Sign in to edit.' } as const;
const day = { label: 'Day', value: '2026-12-25', onChange };
const start = { label: 'Start', value: '09:30', onChange };
const fields = [['DateField', DateField, day, '2026-12-31'], ['TimeField', TimeField, start, '23:15']] as const;

beforeEach(() => onChange.mockReset());

/** a field in a screen that keeps what it is given */
function Kept(props: ComponentProps<typeof DateField>) {
  const [value, setValue] = useState(props.value);

  return (
    <DateField
      {...props}
      value={value}
      onChange={(next) => {
        onChange(next);
        setValue(next);
      }}
    />
  );
}

test('C9 web input: DateField', async () => {
  await draw(provided(<DateField {...day} min="2026-12-01" max="2027-01-31" required />));

  expect(screen.getByLabelText('Day')).toBe(input('DateField'));
  expect(input('DateField').value).toBe('2026-12-25');
  expect(attributes('DateField', ['type', 'min', 'max', 'autocomplete'])).toEqual(['date', '2026-12-01', '2027-01-31', 'off']);
  expect(input('DateField').required).toBe(true);
});

test('C9 web input: TimeField', async () => {
  await draw(provided(<TimeField {...start} min="09:00" max="17:00" />));

  expect(screen.getByLabelText('Start')).toBe(input('TimeField'));
  expect(input('TimeField').value).toBe('09:30');
  expect(attributes('TimeField', ['type', 'min', 'max', 'autocomplete'])).toEqual(['time', '09:00', '17:00', 'off']);
  expect(input('TimeField').required).toBe(false);
});

test.each(fields)('C9 web input: its color-scheme follows the scheme, %s', async (component, Field, props) => {
  const drawn = await draw(provided(<Field {...props} />));
  expect(drawn.style(`${component}.fill`, 'colorScheme')).toBe('light');

  await act(async () => setDevice({ scheme: 'dark' }));

  expect(drawn.style(`${component}.fill`, 'colorScheme')).toBe('dark');
});

test.each(fields)('C9 web input: a change, %s', async (component, Field, props, beyond) => {
  await draw(provided(<Field {...props} max={props.value} />));

  await typeInto(`${component}.fill`, beyond);
  await typeInto(`${component}.fill`, '');

  expect(onChange.mock.calls).toEqual([[beyond], ['']]);
});

test.each(fields)('C9 empty bounds: %s', async (component, Field, props) => {
  await draw(provided(<Field {...props} min="" max="" />));

  expect(attributes(component, ['min', 'max'])).toEqual([null, component === 'DateField' ? '9999-12-31' : null]);
});

test('C9 web font', async () => {
  const drawn = await draw(provided(<><TextField {...day} /><DateField {...day} /><TimeField {...start} /></>));
  const family = (component: string) => getComputedStyle(input(component)).fontFamily;

  expect(family('TextField')).toContain('Roboto');
  expect(['DateField', 'TimeField'].map(family)).toEqual([family('TextField'), family('TextField')]);
  expect(['DateField.fill', 'TimeField.fill'].map((id) => drawn.style(id, 'fontSize')))
    .toEqual([type.body.fontSize, type.body.fontSize]);
});

test('C9 web years: no max', async () => {
  await draw(provided(<><DateField {...day} /><TimeField {...start} /></>));

  expect([...attributes('DateField', ['min', 'max']), ...attributes('TimeField', ['min', 'max'])])
    .toEqual([null, '9999-12-31', null, null]);
});

test('C9 web years: typing one', async () => {
  await draw(provided(<Kept {...day} />));

  await typeInto('DateField.fill', '20261-12-25');
  expect(onChange).not.toHaveBeenCalled();
  expect(input('DateField').value).toBe('2026-12-25');

  await typeInto('DateField.fill', '0002-12-25');
  expect(onChange.mock.calls).toEqual([['0002-12-25']]);
  expect(input('DateField').value).toBe('0002-12-25');
});

test.each(fields)('C9 web error: %s', async (component, Field, props) => {
  const drawn = await draw(provided(<Field {...props} />));
  const description = () => document.getElementById(input(component).getAttribute('aria-describedby')!)!.textContent;
  expect([description(), ...attributes(component, ['aria-invalid'])]).toEqual(['', null]);

  await drawn.update(provided(<Field {...props} error="Choose a later one." />));
  expect([description(), ...attributes(component, ['aria-invalid'])]).toEqual(['Error: Choose a later one.', 'true']);

  await drawn.update(provided(<Field {...props} {...locked} />));
  expect([description(), ...attributes(component, ['aria-invalid'])]).toEqual(['Sign in to edit.', null]);
});

test.each(fields)('C9 disabled: a typed change, %s', async (component, Field, props, beyond) => {
  await draw(provided(<Field {...props} {...locked} />));

  await typeInto(`${component}.fill`, beyond);

  expect(input(component).matches(':disabled')).toBe(true);
  expect(onChange).not.toHaveBeenCalled();
});
