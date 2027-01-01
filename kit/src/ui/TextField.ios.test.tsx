import { act, fireEvent, screen } from '@testing-library/react-native';
import type { ReactElement } from 'react';
import { AccessibilityInfo } from 'react-native';

import { draw } from '../../test/draw';
import { TextArea, TextField, tokens, UIProvider } from '.';

const onChange = jest.fn();
const name = { label: 'Name', value: '', onChange };
const locked = { disabled: true, disabledReason: 'Sign in to edit.' } as const;
const provided = (element: ReactElement) => <UIProvider appName="App">{element}</UIProvider>;
const both = [['TextField', TextField], ['TextArea', TextArea]] as const;

test.each(both)('C7 label: it names the %s', async (component, Field) => {
  await draw(provided(<Field {...name} placeholder="Trip to Rome" />));

  expect(screen.getByLabelText('Name')).toBe(screen.getByTestId(`${component}.fill`));
});

test.each(both)('C7 input: maxLength, %s', async (component, Field) => {
  await draw(provided(<Field {...name} maxLength={80} />));

  expect(screen.getByTestId(`${component}.fill`).props.maxLength).toBe(80);
});

test.each(both)('C7 attributes: %s', async (component, Field) => {
  await draw(provided(<Field {...name} />));

  expect(screen.getByTestId(`${component}.fill`).props.spellCheck).toBe(false);
});

// what the return key does is the input's: a line of its own, or the end of typing
test.each([['TextField', TextField, true], ['TextArea', TextArea, false]] as const)(
  'C7 input: the return key of a %s',
  async (component, Field, closes) => {
    await draw(provided(<Field {...name} />));

    expect(screen.getByTestId(`${component}.fill`).props).toMatchObject({ blurOnSubmit: closes, multiline: !closes });
  },
);

test.each(both)('C7 announced: %s', async (_, Field) => {
  const announce = jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockClear();
  const drawn = await draw(provided(<Field {...name} />));
  expect(announce).not.toHaveBeenCalled();

  await drawn.update(provided(<Field {...name} error="Enter a name." />));
  await drawn.update(provided(<Field {...name} value="R" error="Enter a name." />));
  expect(announce.mock.calls).toEqual([['Error: Enter a name.']]);

  await drawn.update(provided(<Field {...name} error="Use fewer letters." />));
  expect(announce.mock.calls.slice(1)).toEqual([['Error: Use fewer letters.']]);

  await drawn.update(provided(<Field {...name} />));
  expect(announce).toHaveBeenCalledTimes(2);
  await drawn.update(provided(<Field {...name} error="Use fewer letters." />));
  expect(announce.mock.calls.slice(2)).toEqual([['Error: Use fewer letters.']]);
});

test.each(both)('C7 announced: not the error of a disabled %s', async (_, Field) => {
  const announce = jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockClear();

  await draw(provided(<Field {...name} {...locked} error="Enter a name." />));

  expect(announce).not.toHaveBeenCalled();
});

test('C7 disabled', async () => {
  const onSubmit = jest.fn();
  await draw(provided(<TextField {...name} {...locked} onSubmit={onSubmit} />));
  const { props } = screen.getByTestId('TextField.fill');

  // fireEvent passes over what is not editable, so this asks the handlers themselves
  await act(async () => {
    props.onChangeText?.('Rome');
    props.onSubmitEditing?.({ nativeEvent: { text: 'Rome' } });
  });

  expect(props.editable).toBe(false);
  expect(onChange).not.toHaveBeenCalled();
  expect(onSubmit).not.toHaveBeenCalled();
});

test('a field with focus looks as it does at rest: the ring is the web\'s', async () => {
  const drawn = await draw(provided(<TextField {...name} />));

  await fireEvent(screen.getByTestId('TextField.fill'), 'focus', { nativeEvent: {} });

  expect(drawn.style('TextField.fill', 'borderColor')).toBe(tokens.light.color.border);
  expect(drawn.style('TextField.fill', 'outlineWidth')).toBeUndefined();
});
