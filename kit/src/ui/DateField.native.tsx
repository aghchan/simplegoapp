import DateTimePicker from '@react-native-community/datetimepicker';
import { useState, type JSX } from 'react';
import { useColorScheme } from 'react-native';

import { BaseButton } from './Button';
import { assertRange, componentOf, type DateProps, fromDate, type Kind, opensOn, toDate } from './dates';
import { Dialog, useWhileLive } from './Dialog';
import { FieldButton } from './FieldButton';
import { FieldFrame, shownOf } from './FieldFrame';
import { icons } from './icons';
import { useTokens } from './theme';

type Look = { icon: 'calendar' | 'clock'; display: 'inline' | 'spinner'; format: Intl.DateTimeFormatOptions; timeZone?: string };

const looks: Record<Kind, Look> = {
  date: { icon: 'calendar', display: 'inline', format: { dateStyle: 'medium' } },
  time: { icon: 'clock', display: 'spinner', format: { timeStyle: 'short', timeZone: 'UTC' }, timeZone: 'UTC' },
};

function PickedField({ kind, value, onChange, min, max, required, ...field }: DateProps & { kind: Kind }): JSX.Element {
  assertRange(kind, { value, min, max });

  // what the picker shows; undefined while the dialog is closed
  const [picked, setPicked] = useState<string>();
  const { label, disabled, error, disabledReason } = shownOf(field);
  if (disabled && picked !== undefined) setPicked(undefined);

  const component = componentOf[kind];
  const { icon, format } = looks[kind];
  const close = () => setPicked(undefined);
  const send = (next: string) => {
    onChange(next);
    close();
  };

  return (
    <FieldFrame component={component} label={label} error={error} disabledReason={disabledReason}>
      {() => (
        <>
          <FieldButton
            component={component}
            label={label}
            text={value ? new Intl.DateTimeFormat(undefined, format).format(toDate(kind, value)) : 'Choose…'}
            empty={!value}
            icon={icons[icon]}
            disabled={disabled}
            error={error}
            onPress={() => setPicked(opensOn(kind, value, new Date(), min, max))}
          />
          <Dialog
            open={picked !== undefined}
            title={label}
            onDismiss={close}
            body={{ padded: false }}
            buttons={picked !== undefined && (
              <Buttons onCancel={close} onClear={required || !value ? undefined : () => send('')} onDone={() => send(picked)} />
            )}
          >
            {picked !== undefined && <Picker kind={kind} shown={picked} min={min} max={max} onTurn={setPicked} />}
          </Dialog>
        </>
      )}
    </FieldFrame>
  );
}

type PickerProps = { kind: Kind; shown: string; min?: string; max?: string; onTurn: (text: string) => void };

/** the system's own picker */
function Picker({ kind, shown, min, max, onTurn }: PickerProps): JSX.Element {
  const t = useTokens();
  const scheme = useColorScheme() === 'dark' ? 'dark' : 'light';
  const whileLive = useWhileLive();
  const { display, timeZone } = looks[kind];

  return (
    <DateTimePicker
      testID={`${componentOf[kind]}.picker`}
      mode={kind}
      display={display}
      value={toDate(kind, shown)}
      minimumDate={min ? toDate(kind, min) : undefined}
      maximumDate={max ? toDate(kind, max) : undefined}
      timeZoneName={timeZone}
      themeVariant={scheme}
      // the time wheels keep the system's colour
      accentColor={t.color.primary}
      onValueChange={whileLive((_, date) => onTurn(fromDate(kind, date)))}
    />
  );
}

type ButtonsProps = { onCancel: () => void; onClear?: () => void; onDone: () => void };

function Buttons({ onCancel, onClear, onDone }: ButtonsProps): JSX.Element {
  const whileLive = useWhileLive();

  return (
    <>
      <BaseButton label="Cancel" variant="secondary" onPress={whileLive(onCancel)} />
      {onClear && <BaseButton label="Clear" variant="secondary" onPress={whileLive(onClear)} />}
      <BaseButton label="Done" variant="primary" onPress={whileLive(onDone)} />
    </>
  );
}

/**
 * A labelled day, as `YYYY-MM-DD`, or '' for none; it throws on any other `value`, `min` or `max`. Whether the value
 * lies within `min` and `max` is the screen's to check. Its `error` is as `TextField`'s.
 */
export function DateField(props: DateProps): JSX.Element {
  return <PickedField kind="date" {...props} />;
}

/** A labelled time of day, as `HH:MM` on the 24-hour clock, or '' for none. In all else it is as `DateField`. */
export function TimeField(props: DateProps): JSX.Element {
  return <PickedField kind="time" {...props} />;
}
