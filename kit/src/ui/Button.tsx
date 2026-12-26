import { useId, useRef, type ComponentRef, type JSX } from 'react';
import { Pressable, Text, View } from 'react-native';

import { hugRoot, hugTarget, type PressState, shade } from './control';
import { useKeepFocus } from './focus';
import { useInert } from './inert';
import { useTokens } from './theme';
import type { Tokens } from './tokens';

type ButtonProps = { label: string; onPress: () => void; variant?: 'primary' | 'secondary' | 'danger' } & (
  | { disabled?: false; busy?: false }
  | {
    disabled: true;
    /** what the person can do about it, drawn under the button; never empty */
    disabledReason: string;
    busy?: false;
  }
  | {
    busy: true;
    /** what is happening, in the label's place; never empty */
    busyLabel: string;
    disabled?: false;
  }
);

type Colour = keyof Tokens['color'];
type Look = { fill: readonly [rest: Colour, hover: Colour, press: Colour]; label: Colour; edge?: Colour };

const looks: Record<'primary' | 'secondary' | 'danger', Look> = {
  primary: { fill: ['primary', 'primaryHover', 'primaryPressed'], label: 'onPrimary' },
  secondary: { fill: ['surface', 'surfaceHover', 'surfaceHover'], label: 'text', edge: 'border' },
  danger: { fill: ['danger', 'dangerHover', 'dangerHover'], label: 'onDanger' },
};

const off = (look: Look): Look => ({
  fill: ['disabledBg', 'disabledBg', 'disabledBg'], label: 'disabledText', edge: look.edge && 'disabledText',
});

/**
 * An action with words. While `busy` it keeps focus and does nothing, for a request that is under way; `disabled` is
 * for one that cannot start yet. Given both by untyped code, it is disabled.
 */
export function Button(props: ButtonProps): JSX.Element {
  const { label, onPress, variant = 'secondary' } = props;
  const t = useTokens();
  const reasonId = useId();
  const ref = useRef<ComponentRef<typeof View>>(null);
  const disabled = props.disabled === true;
  const busy = props.busy === true && !disabled;
  const inert = useInert(ref, { inert: busy, busy, disabled });
  useKeepFocus(ref, { disabled });
  const look = disabled || busy ? off(looks[variant]) : looks[variant];
  // React Native's types do not know the attribute, which is the web's
  const described = disabled ? { 'aria-describedby': reasonId } : {};

  return (
    <View testID="Button.root" style={{ gap: t.space[4], ...hugRoot }}>
      <Pressable
        ref={ref}
        testID="Button.fill"
        role="button"
        {...described}
        {...inert}
        onPress={() => {
          if (!busy) onPress();
        }}
        style={(state: PressState) => ({
          ...hugTarget(t, state),
          alignItems: 'center', justifyContent: 'center', paddingVertical: t.space[8], paddingHorizontal: t.space[16],
          backgroundColor: t.color[shade(state, look.fill)],
          ...(look.edge && { borderWidth: t.line.border, borderStyle: 'solid', borderColor: t.color[look.edge] }),
        })}
      >
        <Text
          testID="Button.label"
          style={{
            ...t.type.label, fontWeight: t.weight.strong, color: t.color[look.label], textAlign: 'center',
            // a word wider than the button breaks in place of running out of it
            maxWidth: '100%',
          }}
        >
          {busy ? props.busyLabel : label}
        </Text>
      </Pressable>
      {disabled && (
        <Text
          testID="Button.reason"
          id={reasonId}
          style={{ ...t.type.caption, fontWeight: t.weight.regular, color: t.color.muted }}
        >
          {props.disabledReason}
        </Text>
      )}
    </View>
  );
}
