import { useId, useState, type JSX, type ReactNode } from 'react';
import { Platform, Text, View, type ViewStyle } from 'react-native';

import { useAnnounced } from './context';
import { controlRing } from './ring';
import { useTokens } from './theme';
import type { Tokens } from './tokens';
import type { Field } from './types';

type Shown = { label: string; disabled: boolean; error?: string; disabledReason?: string };

/** What a field shows of its props: disabled, its reason and never its error; and an empty `error` is none. */
export function shownOf(field: Field): Shown {
  const { label } = field;
  if (field.disabled) return { label, disabled: true, disabledReason: field.disabledReason };

  return { label, disabled: false, error: field.error || undefined };
}

type FieldFocus = { focused: boolean; onFocus: () => void; onBlur: () => void };

/** whether the control of a field draws its focus, which the web's alone does, and the handlers that keep it so */
export function useFieldFocus(disabled: boolean): FieldFocus {
  const [focused, setFocused] = useState(false);
  // a browser that takes the focus from a disabled control need not say so
  if (disabled && focused) setFocused(false);

  return { focused, onFocus: () => setFocused(Platform.OS === 'web'), onBlur: () => setFocused(false) };
}

/** the box of a field; `focused` is the web's alone */
export function fieldBox(t: Tokens, { disabled, error, focused }: { disabled: boolean; error?: string; focused: boolean }): ViewStyle {
  const rest = focused ? t.color.focus : t.color.border;
  const edge = error ? t.color.danger : rest;

  return {
    minHeight: t.size.target, paddingVertical: t.space[8], paddingHorizontal: t.space[12], borderRadius: t.radius,
    borderWidth: t.line.border, borderStyle: 'solid', borderColor: disabled ? t.color.disabledText : edge,
    backgroundColor: disabled ? t.color.disabledBg : t.color.bg,
    ...(focused && controlRing(t)),
  };
}

type FieldFrameProps = {
  component: string;
  label: string;
  error?: string;
  disabledReason?: string;
  /** draws the control, given the id of the label and that of the line which describes it now */
  children: (ids: { label: string; line: string }) => ReactNode;
};

/** the label, the control, and the line under it: the error, or the reason of a disabled field */
export function FieldFrame({ component, label, error, disabledReason, children }: FieldFrameProps): JSX.Element {
  const t = useTokens();
  const id = useId();
  const ids = { label: `${id}label`, error: `${id}error`, reason: `${id}reason` };
  const line = error && `Error: ${error}`;
  const caption = { ...t.type.caption, fontWeight: t.weight.regular };
  // on the web the line is a region of its own
  useAnnounced(Platform.OS === 'web' ? undefined : line, false);

  return (
    <View testID={`${component}.root`}>
      <Text
        testID={`${component}.label`}
        id={ids.label}
        style={{ ...t.type.label, fontWeight: t.weight.strong, color: t.color.text, marginBottom: t.space[4] }}
      >
        {label}
      </Text>
      {children({ label: ids.label, line: disabledReason ? ids.reason : ids.error })}
      {/* There before any error, because a region that arrives holding its text is often not read. It is a view, since
          iOS gives an empty text the height of a line. */}
      <View testID={`${component}.error`} id={ids.error} aria-live="polite" style={line ? { marginTop: t.space[4] } : {}}>
        {line ? <Text testID={`${component}.errorText`} style={{ ...caption, color: t.color.danger }}>{line}</Text> : null}
      </View>
      {disabledReason ? (
        <Text testID={`${component}.reason`} id={ids.reason} style={{ ...caption, color: t.color.muted, marginTop: t.space[4] }}>
          {disabledReason}
        </Text>
      ) : null}
    </View>
  );
}
