import type { ReactElement } from 'react';

import { Button, DragHandle, Header, IconButton, LinkButton, TextArea, TextField } from '../src/ui';
import type { Part, State } from './states';

export type Subject = {
  /** its row in the document's `## Component states`, without the backticks */
  row: string;
  /** what a part with `no fill` is drawn on */
  behind: ('bg' | 'surface')[];
  /** the id of every part it draws there; `fill` is the pressable */
  parts: { ios: Partial<Record<Part, string>>; web: Partial<Record<Part, string>> };
  /** Hover, Pressed and Focus return the Rest element */
  element(state: State): ReactElement;
};

const both = (parts: Partial<Record<Part, string>>): Subject['parts'] => ({ ios: parts, web: parts });
const press = () => {};

const button = (variant: 'primary' | 'secondary' | 'danger', bordered: boolean): Subject => ({
  row: `Button ${variant}`,
  behind: ['bg', 'surface'],
  parts: both({ fill: 'Button.fill', label: 'Button.label', ...(bordered && { border: 'Button.fill' }) }),
  element: (state) => {
    const props = { label: 'Save', variant, onPress: press };
    if (state === 'Disabled') return <Button {...props} disabled disabledReason="Add a name first." />;
    if (state === 'Busy') return <Button {...props} busy busyLabel="Saving…" />;

    return <Button {...props} />;
  },
});

// one subject for a field that is empty and one for a field that is filled: a text input is its own fill and value
const textInput = (row: 'TextField' | 'TextArea', part: 'placeholder' | 'value'): Subject => ({
  row,
  behind: ['bg', 'surface'],
  parts: both({ fill: `${row}.fill`, border: `${row}.fill`, [part]: `${row}.fill` }),
  element: (state) => {
    const Field = row === 'TextField' ? TextField : TextArea;
    const props = { label: 'Name', placeholder: 'Trip to Rome', value: part === 'value' ? 'Rome' : '', onChange: press };
    if (state === 'Disabled') return <Field {...props} disabled disabledReason="Sign in to edit." />;

    return <Field {...props} error={state === 'Error' ? 'Enter a name.' : undefined} />;
  },
});

export const subjects: Subject[] = [
  button('primary', false),
  button('secondary', true),
  button('danger', false),
  {
    row: 'IconButton',
    behind: ['bg', 'surface'],
    parts: both({ fill: 'IconButton.fill', icon: 'IconButton.icon' }),
    element: () => <IconButton icon="edit" label="Edit" onPress={press} />,
  },
  {
    row: 'DragHandle',
    behind: ['bg', 'surface'],
    parts: both({ fill: 'DragHandle.fill', icon: 'DragHandle.icon' }),
    element: () => <DragHandle label="Move Breakfast" onPress={press} />,
  },
  {
    row: 'LinkButton',
    behind: ['bg', 'surface'],
    parts: both({ fill: 'LinkButton.fill', label: 'LinkButton.label', icon: 'LinkButton.icon' }),
    element: () => <LinkButton label="Airbnb" href="https://x.example" external />,
  },
  {
    row: 'Header link',
    behind: ['bg'],
    parts: both({ fill: 'Header.link', label: 'Header.label' }),
    // with no router around it the path is `/`
    element: (state) => <Header links={[{ href: state === 'Current' ? '/' : '/trips', label: 'Trips' }]} />,
  },
  textInput('TextField', 'placeholder'),
  textInput('TextField', 'value'),
  textInput('TextArea', 'placeholder'),
  textInput('TextArea', 'value'),
];
