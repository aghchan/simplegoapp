import { useRef, type ComponentRef, type JSX } from 'react';
import { Platform, Pressable, Text, type PressableProps, type View } from 'react-native';

import { fieldBox, useFieldFocus } from './FieldFrame';
import { useKeepFocus } from './focus';
import { Drawing } from './Icon';
import { useTokens } from './theme';
import type { IconNode } from './types';

type FieldButtonProps = {
  component: string;
  label: string;
  /** the value as it is read, or the words that stand where there is none */
  text: string;
  /** whether there is no value */
  empty: boolean;
  icon: IconNode;
  disabled: boolean;
  error?: string;
  onPress: () => void;
  /** the web's name, description and keys; iOS is given the label, and the text as the value */
  web?: PressableProps;
  /** the id of the text, for a name on the web that holds it */
  textId?: string;
};

/** The control of a field that is drawn as a button: what it exposes as its value is the text it draws. */
export function FieldButton(
  { component, label, text, empty, icon, disabled, error, onPress, web, textId }: FieldButtonProps,
): JSX.Element {
  const t = useTokens();
  const button = useRef<ComponentRef<typeof View>>(null);
  const { focused, ...focus } = useFieldFocus(disabled);
  useKeepFocus(button, { disabled });
  const colour = empty ? t.color.muted : t.color.text;

  return (
    <Pressable
      ref={button}
      testID={`${component}.fill`}
      role="button"
      {...(Platform.OS === 'web' ? web : { 'aria-label': label, accessibilityValue: { text } })}
      {...focus}
      disabled={disabled}
      onPress={() => onPress()}
      style={{ ...fieldBox(t, { disabled, error, focused }), flexDirection: 'row', alignItems: 'center', gap: t.space[8] }}
    >
      <Text
        testID={`${component}.${empty ? 'placeholder' : 'value'}`}
        id={textId}
        style={{
          ...t.type.body, flexGrow: 1, flexShrink: 1, minWidth: 0,
          fontWeight: t.weight.regular, color: disabled ? t.color.disabledText : colour,
        }}
      >
        {text}
      </Text>
      <Drawing
        testID={`${component}.icon`}
        node={icon}
        size={t.size.icon}
        colour={disabled ? t.color.disabledText : t.color.muted}
      />
    </Pressable>
  );
}
