import { useRef, useState, type ComponentRef, type JSX } from 'react';
import { Platform, TextInput, type TextStyle } from 'react-native';

import { fieldBox, FieldFrame, shownOf } from './FieldFrame';
import { useKeepFocus } from './focus';
import { useTokens } from './theme';
import type { Field, Value } from './types';

type InputProps = Field & Value & { placeholder?: string; maxLength?: number };

type TextFieldProps = InputProps & {
  /** Enter. A screen makes it do nothing while its submit is busy, because the field does not know that it is. */
  onSubmit?: () => void;
};

type TextAreaProps = InputProps & {
  /** how many lines show, 2 to 8; longer text scrolls */
  rows?: number;
};

type BaseInputProps = {
  component: 'TextField' | 'TextArea';
  field: InputProps;
  multiline?: boolean;
  onSubmit?: () => void;
  style?: TextStyle;
};

function BaseInput({ component, field, multiline = false, onSubmit, style }: BaseInputProps): JSX.Element {
  const t = useTokens();
  const input = useRef<ComponentRef<typeof TextInput>>(null);
  const [focused, setFocused] = useState(false);
  const { value, onChange, placeholder, maxLength } = field;
  const { label, disabled, error, disabledReason } = shownOf(field);
  const web = Platform.OS === 'web';
  useKeepFocus(input, { disabled });
  // a browser that takes the focus from a disabled input need not say so
  if (disabled && focused) setFocused(false);

  return (
    <FieldFrame component={component} label={label} error={error} disabledReason={disabledReason}>
      {(ids) => {
        // React Native's types do not know two of these attributes, which are the web's
        const described = { 'aria-labelledby': ids.label, 'aria-describedby': ids.line, 'aria-invalid': error ? true : undefined };

        return (
          <TextInput
            ref={input}
            testID={`${component}.fill`}
            {...(web ? described : { 'aria-label': label })}
            value={value}
            placeholder={placeholder}
            placeholderTextColor={disabled ? t.color.disabledText : t.color.muted}
            maxLength={maxLength}
            multiline={multiline}
            // react-native-web turns `aria-disabled` into the native `disabled`, which takes an input out of the Tab order
            editable={!disabled}
            aria-disabled={disabled || undefined}
            onChangeText={disabled ? undefined : (text) => onChange(text)}
            onSubmitEditing={disabled || !onSubmit ? undefined : () => onSubmit()}
            // on iOS the return key puts the keyboard away; on the web Enter would leave focus on the page's body
            blurOnSubmit={!multiline && !web}
            onFocus={() => setFocused(web)}
            onBlur={() => setFocused(false)}
            // what one person types is not offered to the next
            autoComplete="off"
            // some browsers send what is typed to a service that checks it
            spellCheck={false}
            style={{
              ...t.type.body, fontWeight: t.weight.regular, color: disabled ? t.color.disabledText : t.color.text,
              ...fieldBox(t, { disabled, error, focused }), ...style,
            }}
          />
        );
      }}
    </FieldFrame>
  );
}

/**
 * A labelled line of typed text. `error` is the screen's sentence, with no "Error:" before it. The same words are
 * announced once: to have them read again, clear `error` when the submit starts.
 */
export function TextField({ onSubmit, ...field }: TextFieldProps): JSX.Element {
  return <BaseInput component="TextField" field={field} onSubmit={onSubmit} />;
}

const fewest = 2;
const most = 8;

/** Labelled notes of several lines, in which Enter adds a line. Its `error` is as `TextField`'s. */
export function TextArea({ rows = 3, ...field }: TextAreaProps): JSX.Element {
  const t = useTokens();
  const shown = Math.min(most, Math.max(fewest, rows));
  const height = shown * t.type.body.lineHeight + 2 * t.space[8] + 2 * t.line.border;

  return <BaseInput component="TextArea" field={field} multiline style={{ height }} />;
}
