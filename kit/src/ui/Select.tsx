import { useId, useState, type JSX, type KeyboardEvent } from 'react';
import type { PressableProps } from 'react-native';

import { ChoiceDialog } from './ChoiceDialog';
import { FieldButton } from './FieldButton';
import { FieldFrame, shownOf } from './FieldFrame';
import { icons } from './icons';
import { assertUnique, isPlain } from './options';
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

  const valueId = useId();
  const [open, setOpen] = useState(false);
  const { label, disabled, error, disabledReason } = shownOf(field);
  if (disabled && open) setOpen(false);

  const chosen = options.find((option) => option.value === value);

  return (
    <FieldFrame component="Select" label={label} error={error} disabledReason={disabledReason}>
      {(ids) => (
        <>
          <FieldButton
            component="Select"
            label={label}
            text={chosen ? chosen.label : placeholder}
            empty={!chosen}
            icon={icons.chevronDown}
            disabled={disabled}
            error={error}
            onPress={() => setOpen(true)}
            // React Native's types do not know the web's attributes. A button takes no `aria-invalid`: the line describes it.
            web={{
              'aria-haspopup': 'listbox', 'aria-labelledby': `${ids.label} ${valueId}`, 'aria-describedby': ids.line,
              onKeyDown: (event: KeyboardEvent) => {
                if (event.key !== 'ArrowDown' || !isPlain(event)) return;
                // the page does not scroll
                event.preventDefault();
                setOpen(true);
              },
            } as unknown as PressableProps}
            textId={valueId}
          />
          <ChoiceDialog
            open={open}
            title={label}
            options={options}
            value={value}
            onChoose={onChange}
            onClose={() => setOpen(false)}
          />
        </>
      )}
    </FieldFrame>
  );
}
