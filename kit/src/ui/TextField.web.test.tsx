import { act, fireEvent, screen } from '@testing-library/react';
import type { ReactElement } from 'react';

import { draw } from '../../test/draw';
import { enter } from '../../test/enter';
import { TextArea, TextField, tokens, UIProvider } from '.';

const { color, type } = tokens.light;
const onChange = jest.fn();
const name = { label: 'Name', value: '', onChange };
const locked = { disabled: true, disabledReason: 'Sign in to edit.' } as const;
const provided = (element: ReactElement) => <UIProvider appName="App">{element}</UIProvider>;
const both = [['TextField', TextField], ['TextArea', TextArea]] as const;

/** the text an input's `aria-describedby` leads to */
const description = (input: HTMLElement) =>
  input.getAttribute('aria-describedby')!.split(' ').map((id) => document.getElementById(id)!.textContent).join(' ');

test.each(both)('C7 label: it names the %s', async (component, Field) => {
  await draw(provided(<><Field {...name} /><Field {...name} label="Notes" placeholder="Anything" /></>));

  expect([screen.getByRole('textbox', { name: 'Name' }), screen.getByRole('textbox', { name: 'Notes' })])
    .toEqual(screen.getAllByTestId(`${component}.fill`));
});

test.each(both)('C7 input: maxLength, %s', async (_, Field) => {
  await draw(provided(<><Field {...name} maxLength={80} /><Field {...name} label="Notes" /></>));

  expect(screen.getAllByRole('textbox').map((input) => input.getAttribute('maxlength'))).toEqual(['80', null]);
});

test('C7 input: Enter leaves focus in a TextField, and the line it adds to a TextArea is the browser\'s', async () => {
  const onSubmit = jest.fn();
  await draw(provided(<><TextField {...name} onSubmit={onSubmit} /><TextArea {...name} label="Notes" /></>));
  const [field, area] = screen.getAllByRole('textbox');
  await act(async () => field.focus());

  await act(async () => {
    fireEvent.keyDown(field, { key: 'Enter' });
    // react-native-web takes the focus away in a timer
    await new Promise((resolve) => setTimeout(resolve, 10));
  });

  expect(onSubmit).toHaveBeenCalledTimes(1);
  expect(document.activeElement).toBe(field);
  // true: nothing prevented it
  expect(fireEvent.keyDown(area, { key: 'Enter' })).toBe(true);
});

test('C7 input: Enter that ends a composition submits nothing', async () => {
  const onSubmit = jest.fn();
  await draw(provided(<TextField {...name} onSubmit={onSubmit} />));

  fireEvent.keyDown(screen.getByRole('textbox'), { key: 'Enter', isComposing: true });

  expect(onSubmit).not.toHaveBeenCalled();
});

test.each(both)('C7 attributes: %s', async (_, Field) => {
  await draw(provided(<Field {...name} />));
  const input = screen.getByRole('textbox');

  expect(['autocomplete', 'spellcheck'].map((attribute) => input.getAttribute(attribute))).toEqual(['off', 'false']);
});

test.each(both)('C7 error line: %s', async (component, Field) => {
  const drawn = await draw(provided(<Field {...name} />));
  const input = screen.getByRole('textbox');
  const line = screen.getByTestId(`${component}.error`);
  expect(line.getAttribute('aria-live')).toBe('polite');
  expect(line.textContent).toBe('');
  expect(input.getAttribute('aria-describedby')).toBe(line.id);
  expect(input.getAttribute('aria-invalid')).toBeNull();

  await drawn.update(provided(<Field {...name} error="Enter a name." />));

  // the same element, because a region that arrives holding its text is often not read
  expect(screen.getByTestId(`${component}.error`)).toBe(line);
  expect(line.textContent).toBe('Error: Enter a name.');
  expect(description(input)).toBe('Error: Enter a name.');
  expect(input.getAttribute('aria-invalid')).toBe('true');
  expect(['fontSize', 'lineHeight', 'color'].map((part) => drawn.style(`${component}.errorText`, part)))
    .toEqual([type.caption.fontSize, type.caption.lineHeight, color.danger]);
  // the line is a region of its own, so the kit's two stay out of it
  expect(['Announcer.status', 'Announcer.alert'].map((id) => drawn.text(id))).toEqual(['', '']);
});

test.each(both)('C7 disabled: the reason is the description, %s', async (component, Field) => {
  await draw(provided(<Field {...name} {...locked} error="Enter a name." />));
  const input = screen.getByTestId(`${component}.fill`);

  expect(description(input)).toBe('Sign in to edit.');
  expect(input.getAttribute('aria-invalid')).toBeNull();
  expect(input.matches(':disabled')).toBe(true);
});

test('C7 disabled: a field that comes back has no ring left from before', async () => {
  const drawn = await draw(provided(<TextField {...name} />));
  await enter('TextField.fill', 'Focus');
  expect(drawn.style('TextField.fill', 'outlineWidth')).toBe(2);

  // a browser that takes the focus from a disabled input need not say so
  await drawn.update(provided(<TextField {...name} {...locked} />));
  await drawn.update(provided(<TextField {...name} />));

  expect(drawn.style('TextField.fill', 'borderColor')).toBe(color.border);
  expect(drawn.style('TextField.fill', 'outlineWidth')).not.toBe(2);
});
