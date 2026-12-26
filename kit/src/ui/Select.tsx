import { useId, useRef, useState, type ComponentRef, type JSX, type KeyboardEvent } from 'react';
import { Platform, Pressable, Text, type PressableProps, type View } from 'react-native';

import { ChoiceDialog } from './ChoiceDialog';
import { fieldBox, FieldFrame, shownOf, useFieldFocus } from './FieldFrame';
import { useKeepFocus } from './focus';
import { Drawing } from './Icon';
import { icons } from './icons';
import { assertUnique, isPlain } from './options';
import { useTokens } from './theme';
import type { Field, Option } from './types';

type SelectProps = Field & {
  /** the chosen option's, or null; one that is no option's shows the placeholder */
  value: string | null;
  /** at most 50, each `value` once; past that a design uses a picker screen */
  options: Option[];
  onChange: (value: string) => void;
  placeholder?: string;
};

/** A labelled choice of one from a list, which opens in a dialog. Its `error` is as `TextField`'s. */
export function Select({ value, options, onChange, placeholder = 'Choose…', ...field }: SelectProps): JSX.Element {
  assertUnique('Select', options);

  const t = useTokens();
  const button = useRef<ComponentRef<typeof View>>(null);
  const valueId = useId();
  const [open, setOpen] = useState(false);
  const { label, disabled, error, disabledReason } = shownOf(field);
  const { focused, ...focus } = useFieldFocus(disabled);
  useKeepFocus(button, { disabled });
  if (disabled && open) setOpen(false);

  const chosen = options.find((option) => option.value === value);
  const text = chosen ? chosen.label : placeholder;
  const colour = chosen ? t.color.text : t.color.muted;

  return (
    <FieldFrame component="Select" label={label} error={error} disabledReason={disabledReason}>
      {(ids) => {
        // React Native's types do not know the web's attributes. A button takes no `aria-invalid`: the line describes it.
        const semantics = Platform.OS === 'web'
          ? {
            'aria-haspopup': 'listbox', 'aria-labelledby': `${ids.label} ${valueId}`, 'aria-describedby': ids.line,
            onKeyDown: (event: KeyboardEvent) => {
              if (event.key !== 'ArrowDown' || !isPlain(event)) return;
              // the page does not scroll
              event.preventDefault();
              setOpen(true);
            },
          } as unknown as PressableProps
          : { 'aria-label': label, accessibilityValue: { text } };

        return (
          <>
            <Pressable
              ref={button}
              testID="Select.fill"
              role="button"
              {...semantics}
              {...focus}
              disabled={disabled}
              onPress={() => setOpen(true)}
              style={{ ...fieldBox(t, { disabled, error, focused }), flexDirection: 'row', alignItems: 'center', gap: t.space[8] }}
            >
              <Text
                testID={chosen ? 'Select.value' : 'Select.placeholder'}
                id={valueId}
                style={{
                  ...t.type.body, flexGrow: 1, flexShrink: 1, minWidth: 0,
                  fontWeight: t.weight.regular, color: disabled ? t.color.disabledText : colour,
                }}
              >
                {text}
              </Text>
              <Drawing
                testID="Select.icon"
                node={icons.chevronDown}
                size={t.size.icon}
                colour={disabled ? t.color.disabledText : t.color.muted}
              />
            </Pressable>
            <ChoiceDialog
              open={open}
              title={label}
              options={options}
              value={value}
              onChoose={onChange}
              onClose={() => setOpen(false)}
            />
          </>
        );
      }}
    </FieldFrame>
  );
}
