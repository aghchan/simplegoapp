import type { ReactElement } from 'react';

import { draw } from '../../test/draw';
import { pressEnter, typeInto } from '../../test/typing';
import { Stack, TextArea, TextField, tokens, UIProvider } from '.';

const { color, type, weight } = tokens.light;
const onChange = jest.fn();
const onSubmit = jest.fn();
const name = { label: 'Name', value: '', onChange };
const locked = { disabled: true, disabledReason: 'Sign in to edit.' } as const;
const provided = (element: ReactElement) => <UIProvider appName="App">{element}</UIProvider>;
const both = [['TextField', TextField], ['TextArea', TextArea]] as const;

beforeEach(() => {
  onChange.mockClear();
  onSubmit.mockClear();
});

test.each(both)('C7 label: %s', async (component, Field) => {
  const label = `${component}.label`;
  const drawn = await draw(provided(<Field {...name} />));
  const look = () => ['fontSize', 'lineHeight', 'fontWeight', 'color'].map((part) => drawn.style(label, part));
  const expected = [type.label.fontSize, type.label.lineHeight, weight.strong, color.text];

  expect(drawn.text(label)).toBe('Name');
  expect(drawn.inside(`${component}.root`).slice(0, 2)).toEqual([label, `${component}.fill`]);
  expect(drawn.style(label, 'marginBottom')).toBe(4);
  expect(look()).toEqual(expected);

  await drawn.update(provided(<Field {...name} error="Enter a name." />));
  expect(look()).toEqual(expected);

  await drawn.update(provided(<Field {...name} {...locked} />));
  expect(look()).toEqual(expected);
});

test.each(both)('C7 input: a change to a %s', async (component, Field) => {
  await draw(provided(<Field {...name} />));

  await typeInto(`${component}.fill`, 'Rome');

  expect(onChange.mock.calls).toEqual([['Rome']]);
});

test('C7 input: Enter', async () => {
  const drawn = await draw(provided(<TextField {...name} onSubmit={onSubmit} />));
  await pressEnter('TextField.fill');
  expect(onSubmit.mock.calls).toEqual([[]]);

  await drawn.update(provided(<TextField {...name} />));
  await pressEnter('TextField.fill');
  expect(onSubmit).toHaveBeenCalledTimes(1);

  // @ts-expect-error Enter adds a line to a TextArea, so it submits nothing
  await drawn.update(provided(<TextArea {...name} onSubmit={onSubmit} />));
  await pressEnter('TextArea.fill');
  expect(onSubmit).toHaveBeenCalledTimes(1);
  expect(onChange).not.toHaveBeenCalled();
});

test.each(both)('C7 the empty line: %s', async (component, Field) => {
  const [root, line, text] = ['root', 'error', 'errorText'].map((part) => `${component}.${part}`);
  const drawn = await draw(provided(<Stack><Field {...name} /><Field {...name} error="Enter a name." /></Stack>));
  const room = (part: string, index: number) =>
    ['gap', 'marginTop', 'marginBottom', 'paddingTop', 'paddingBottom', 'minHeight', 'height']
      .map((property) => drawn.style(part, property, index))
      .filter((value) => value !== undefined && value !== 0 && value !== 'auto' && value !== 'normal');

  expect(drawn.inside(line, 0)).toEqual([]);
  expect(drawn.text(line, 0)).toBe('');
  expect(room(line, 0)).toEqual([]);

  expect(drawn.inside(line, 1)).toEqual([text]);
  expect(drawn.style(line, 'marginTop', 1)).toBe(4);

  expect(drawn.style('Stack', 'gap')).toBe(16);
  expect([room(root, 0), room(root, 1)]).toEqual([[], []]);
});

test.each(both)('C7 the empty line: an empty error is none, %s', async (component, Field) => {
  const drawn = await draw(provided(<Field {...name} error="" />));

  expect(drawn.text(`${component}.error`)).toBe('');
  expect(drawn.style(`${component}.fill`, 'borderColor')).toBe(color.border);
});

test.each([[undefined, 90], [2, 66], [8, 210], [1, 66], [20, 210]])('C7 rows: %s', async (rows, height) => {
  const drawn = await draw(provided(<TextArea {...name} rows={rows} />));

  expect(drawn.style('TextArea.fill', 'height')).toBe(height);
});

test.each(both)('C7 disabled: %s', async (component, Field) => {
  const [fill, reason, line] = ['fill', 'reason', 'error'].map((part) => `${component}.${part}`);
  const props = { ...name, ...locked, ...(component === 'TextField' && { onSubmit }) };
  const drawn = await draw(provided(<Field {...props} />));

  await typeInto(fill, 'Rome');
  await pressEnter(fill);

  expect(onChange).not.toHaveBeenCalled();
  expect(onSubmit).not.toHaveBeenCalled();
  expect(drawn.focusable(fill)).toBe(false);
  expect(drawn.text(reason)).toBe('Sign in to edit.');
  expect(['fontSize', 'lineHeight', 'color', 'marginTop'].map((part) => drawn.style(reason, part)))
    .toEqual([type.caption.fontSize, type.caption.lineHeight, color.muted, 4]);

  await drawn.update(provided(<Field {...props} error="Enter a name." />));
  expect(drawn.text(reason)).toBe('Sign in to edit.');
  expect(drawn.text(line)).toBe('');
  expect(drawn.style(fill, 'borderColor')).toBe(color.disabledText);

  await drawn.update(provided(<Field {...name} error="Enter a name." />));
  expect(drawn.count(reason)).toBe(0);
  expect(drawn.text(line)).toBe('Error: Enter a name.');
  expect(drawn.focusable(fill)).toBe(true);
});

test('C7 types', async () => {
  // @ts-expect-error disabled needs a disabledReason
  const field = <TextField {...name} disabled />;
  // @ts-expect-error disabled needs a disabledReason
  const area = <TextArea {...name} disabled />;
  // @ts-expect-error a Screen puts focus on its title
  expect(<TextField {...name} autoFocus />).toBeTruthy();
  // @ts-expect-error a Screen puts focus on its title
  expect(<TextArea {...name} autoFocus />).toBeTruthy();

  // untyped code that gives no reason
  const drawn = await draw(provided(<>{field}{area}</>));
  expect(['TextField.fill', 'TextArea.fill'].map((part) => drawn.focusable(part))).toEqual([false, false]);
  expect(['TextField.reason', 'TextArea.reason'].map((part) => drawn.count(part))).toEqual([0, 0]);
});
