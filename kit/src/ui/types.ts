export type Space = 0 | 4 | 8 | 12 | 16 | 24 | 32 | 48;
export type Option = { value: string; label: string };
export type Action = { label: string; onPress: () => void };
/** `failed` is a failure with no place of its own on the screen; a `done` one with an `action` stays until it is answered */
export type Toast = { message: string; kind?: 'done' | 'failed'; action?: Action };
export type Field = { label: string; error?: string } & ({ disabled?: false } | { disabled: true; disabledReason: string });
export type Value = { value: string; onChange: (value: string) => void };
export type Busy = { busy?: false } | { busy: true; busyLabel: string };
export type IconNode = [tag: string, attributes: Record<string, string>][];
export type IconProps = { size?: 16 | 20 | 24; tone?: 'text' | 'muted' | 'primary' | 'danger'; label?: string };
export type IconName =
  | 'add' | 'close' | 'back' | 'chevronDown' | 'chevronRight' | 'more' | 'edit' | 'delete' | 'check'
  | 'grip' | 'moveUp' | 'moveDown' | 'calendar' | 'clock' | 'error' | 'external';
