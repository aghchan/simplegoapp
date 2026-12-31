import { useId, useRef, type ComponentRef, type JSX, type RefObject } from 'react';
import { Pressable, Text, View } from 'react-native';

import { hugRoot, hugTarget, type PressState, shade } from './control';
import { useKeepFocus } from './focus';
import { useInert } from './inert';
import { useTokens } from './theme';
import type { Tokens } from './tokens';

type ButtonProps = {
  label: string;
  onPress: () => void;
  variant?: 'primary' | 'secondary' | 'danger';
  /** set on the element, so that focus finds the button, or the one that takes its place, when an update draws it anew */
  id?: string;
} & (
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

type BaseButtonProps = {
  ref?: RefObject<ComponentRef<typeof View> | null>;
  id?: string;
  label: string;
  variant: 'primary' | 'secondary' | 'danger';
  /** it does nothing for the moment, and keeps its place in the Tab order */
  inert?: boolean;
  busy?: boolean;
  disabled?: boolean;
  /** drawn under a disabled button */
  disabledReason?: string;
  onPress: () => void;
};

/** What `Button` draws, for the dialog's "Cancel" too, which is inert with nothing under it that says why. */
export function BaseButton(
  { ref, id, label, variant, inert = false, busy, disabled = false, disabledReason, onPress }: BaseButtonProps,
): JSX.Element {
  const t = useTokens();
  const reasonId = useId();
  const ownRef = useRef<ComponentRef<typeof View>>(null);
  const target = ref ?? ownRef;
  const inertProps = useInert(target, { inert, busy, disabled });
  useKeepFocus(target, { id, disabled });
  const look = disabled || inert ? off(looks[variant]) : looks[variant];
  // React Native's types do not know the attribute, which is the web's
  const described = disabled ? { 'aria-describedby': reasonId } : {};

  return (
    <View testID="Button.root" style={{ gap: t.space[4], ...hugRoot }}>
      <Pressable
        ref={target}
        testID="Button.fill"
        id={id}
        role="button"
        {...described}
        {...inertProps}
        onPress={() => {
          if (!inert) onPress();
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
          {label}
        </Text>
      </Pressable>
      {disabled && (
        <Text
          testID="Button.reason"
          id={reasonId}
          style={{ ...t.type.caption, fontWeight: t.weight.regular, color: t.color.muted }}
        >
          {disabledReason}
        </Text>
      )}
    </View>
  );
}

/**
 * An action with words. While `busy` it keeps focus and does nothing, for a request that is under way; `disabled` is
 * for one that cannot start yet. Given both by untyped code, it is disabled.
 */
export function Button(props: ButtonProps): JSX.Element {
  const { label, onPress, variant = 'secondary', id } = props;
  const shared = { id, variant, onPress };
  if (props.disabled) return <BaseButton {...shared} label={label} disabled disabledReason={props.disabledReason} />;
  if (props.busy) return <BaseButton {...shared} label={props.busyLabel} inert busy />;

  return <BaseButton {...shared} label={label} />;
}
