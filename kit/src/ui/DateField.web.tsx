import { useRef, type ChangeEvent, type ComponentRef, type InputHTMLAttributes, type JSX, type RefObject } from 'react';
import { useColorScheme, type View, type ViewStyle } from 'react-native';
// @ts-expect-error react-native-web adds it, and React Native's types do not know it
import { unstable_createElement } from 'react-native';

import { assertRange, componentOf, type DateProps, isValid, type Kind } from './dates';
import { fieldBox, FieldFrame, shownOf, useFieldFocus } from './FieldFrame';
import { useKeepFocus } from './focus';
import { useTokens } from './theme';

type HostView = ComponentRef<typeof View>;
type InputStyle = ViewStyle & { font: string; color: string; colorScheme: 'light' | 'dark'; appearance: 'none' };
type InputProps = Omit<InputHTMLAttributes<HTMLInputElement>, 'style'> & {
  ref: RefObject<HostView | null>; testID: string; style: InputStyle;
};

// an element of the document that takes the styles of a component, and in them the font that TextInput has
const createElement = unstable_createElement as (tag: 'input', props: InputProps) => JSX.Element;

// with no `max` at all, Chrome takes a fifth digit for the year
const last = { date: '9999-12-31', time: undefined };

function BrowserField({ kind, value, onChange, min, max, required, ...field }: DateProps & { kind: Kind }): JSX.Element {
  assertRange(kind, { value, min, max });

  const t = useTokens();
  const colorScheme = useColorScheme() === 'dark' ? 'dark' : 'light';
  const input = useRef<HostView>(null);
  const { label, disabled, error, disabledReason } = shownOf(field);
  const { focused, ...focus } = useFieldFocus(disabled);
  useKeepFocus(input, { disabled });

  const component = componentOf[kind];
  const { fontSize, lineHeight } = t.type.body;

  return (
    <FieldFrame component={component} label={label} error={error} disabledReason={disabledReason}>
      {(ids) => createElement('input', {
        ref: input,
        testID: `${component}.fill`,
        type: kind,
        'aria-labelledby': ids.label,
        'aria-describedby': ids.line,
        'aria-invalid': error ? true : undefined,
        value,
        min: min || undefined,
        max: max || last[kind],
        required,
        disabled,
        onChange: ({ target }: ChangeEvent<HTMLInputElement>) => {
          // What this field would throw on is not passed on, and React puts `value` back. '' is a value not yet complete.
          if (!disabled && (target.value === '' || isValid(kind, target.value))) onChange(target.value);
        },
        ...focus,
        // what one person types is not offered to the next
        autoComplete: 'off',
        style: {
          ...fieldBox(t, { disabled, error, focused }),
          // an input has the browser's own font, look and margins, and a least width that a narrow column would not hold
          font: `${t.weight.regular} ${fontSize}px/${lineHeight}px System`, appearance: 'none', margin: 0, minWidth: 0,
          boxSizing: 'border-box', color: disabled ? t.color.disabledText : t.color.text, colorScheme,
        },
      })}
    </FieldFrame>
  );
}

/**
 * A labelled day, as `YYYY-MM-DD`, or '' for none; it throws on any other `value`, `min` or `max`. Whether the value
 * lies within `min` and `max` is the screen's to check. Its `error` is as `TextField`'s.
 */
export function DateField(props: DateProps): JSX.Element {
  return <BrowserField kind="date" {...props} />;
}

/** A labelled time of day, as `HH:MM` on the 24-hour clock, or '' for none. In all else it is as `DateField`. */
export function TimeField(props: DateProps): JSX.Element {
  return <BrowserField kind="time" {...props} />;
}
