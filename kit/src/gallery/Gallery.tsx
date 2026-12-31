import { useState, type JSX } from 'react';

import {
  Banner, Button, Card, ChoiceDialog, Columns, ConfirmDialog, DateField, DragHandle, EmptyState, ErrorState, Heading, Icon, IconButton,
  type IconName, LinkButton, ListRow, LoadingState, Row, Screen, SegmentedControl, Select, Stack, Text, TextArea, TextField, TimeField,
  useToast,
} from '../ui';

const icons: IconName[] = [
  'add', 'close', 'back', 'chevronDown', 'chevronRight', 'more', 'edit', 'delete', 'check', 'grip', 'moveUp', 'moveDown', 'calendar',
  'clock', 'error', 'external',
];

const buttons = [
  { variant: 'primary', label: 'Save trip', busyLabel: 'Saving…' },
  { variant: 'secondary', label: 'Copy trip', busyLabel: 'Copying…' },
  { variant: 'danger', label: 'Delete day', busyLabel: 'Deleting…' },
] as const;

const days = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday'].map((label) => ({ value: label, label }));
const views = ['Day', 'Week', 'Month', 'Map'].map((label) => ({ value: label, label }));
const stops = Array.from({ length: 50 }, (_, index) => ({ value: `${index + 1}`, label: `Stop ${index + 1}` }));
const signIn = 'Sign in to edit.';

// several windows of text, at the widest a dialog gets too
const everyDay = Array.from({ length: 90 }, (_, index) => `Day ${index + 1} goes, with every stop, note and booking link that it holds.`)
  .join(' ');

/**
 * Every component a `Screen` can hold, in each state a prop sets, and a button that opens each overlay. An app mounts
 * it at a development route, under its own `Header`.
 */
export function Gallery(): JSX.Element {
  return (
    <Screen title="Gallery" width="full" back={{ href: '/' }}>
      <Copy />
      <Controls />
      <Board />
      <Fields />
      <States />
      <Overlays />
      <Notes />
    </Screen>
  );
}

function Copy(): JSX.Element {
  return (
    <Stack>
      <Heading>Text and icons</Heading>
      <Text variant="title">Title</Text>
      <Text>Body</Text>
      <Text weight="strong">Body, strong</Text>
      <Text tone="muted">Body, muted</Text>
      <Text variant="label">Label</Text>
      <Text variant="caption">Caption</Text>
      <Row>{icons.map((name) => <Icon key={name} name={name} label={name} />)}</Row>
      <Row>
        <Icon name="calendar" size={16} />
        <Icon name="calendar" size={24} />
        <Icon name="calendar" tone="muted" />
        <Icon name="calendar" tone="primary" />
        <Icon name="calendar" tone="danger" />
      </Row>
    </Stack>
  );
}

function Controls(): JSX.Element {
  const [presses, setPresses] = useState(0);
  const [name, setName] = useState('Rome');
  const [view, setView] = useState('Week');
  const press = () => setPresses((count) => count + 1);

  return (
    <Stack>
      <Heading>Controls</Heading>
      <Text tone="muted">{`Presses: ${presses}`}</Text>
      {buttons.map(({ variant, label, busyLabel }) => (
        <Row key={variant}>
          <Button label={label} variant={variant} onPress={press} />
          <Button label={label} variant={variant} onPress={press} busy busyLabel={busyLabel} />
          <Button label={label} variant={variant} onPress={press} disabled disabledReason={signIn} />
        </Row>
      ))}
      <Row align="between">
        <IconButton icon="edit" label="Edit trip" onPress={press} />
        <DragHandle label="Move trip" onPress={press} />
      </Row>
      <LinkButton label="Home" href="/" />
      <LinkButton label="Example site" href="https://example.com" external />
      <LinkButton label="Count a press" onPress={press} />
      <SegmentedControl label="View" options={views} value={view} onChange={setView} />
      {/* one of each width a column gives: a button hugs its label, and a field and a row fill it */}
      <Stack>
        <Button label="Add a day" onPress={press} />
        <TextField label="City" value={name} onChange={setName} />
        <ListRow title="All trips" detail="Opens the first screen" href="/" />
        <ListRow title="A row that is a button" onPress={press} />
      </Stack>
    </Stack>
  );
}

function Board(): JSX.Element {
  const [adds, setAdds] = useState(0);
  const add = () => setAdds((count) => count + 1);

  return (
    <Stack>
      <Heading>Cards and columns</Heading>
      <Card><Text>A card</Text></Card>
      {/* more columns than most windows hold, so that they scroll; the first starts with a control, at the region's edge */}
      <Columns label="Days">
        {days.map(({ label }) => (
          <Stack key={label} gap={12}>
            <Button label={`Add to ${label}`} onPress={add} />
            <Heading>{label}</Heading>
            <Card padding={12}>
              <Row align="between">
                <Text>Breakfast</Text>
                <Row gap={0}>
                  <IconButton icon="moveDown" label={`Move Breakfast on ${label} later`} onPress={add} />
                  <DragHandle label={`Move Breakfast on ${label}`} onPress={add} />
                </Row>
              </Row>
            </Card>
          </Stack>
        ))}
      </Columns>
      <Row align="center"><Text tone="muted">{`Added: ${adds}`}</Text></Row>
    </Stack>
  );
}

function Fields(): JSX.Element {
  const [trip, setTrip] = useState('');
  const [plan, setPlan] = useState('');
  const [day, setDay] = useState<string | null>(null);
  const [other, setOther] = useState<string | null>(null);
  const [stop, setStop] = useState<string | null>('45');
  const [start, setStart] = useState('2026-12-25');
  const [end, setEnd] = useState('');
  const [leave, setLeave] = useState('09:30');
  const [arrive, setArrive] = useState('');
  const keep = () => {};

  return (
    <Stack>
      <Heading>Fields</Heading>
      <DateField label="Start day" value={start} onChange={setStart} />
      <DateField label="End day" value={end} onChange={setEnd} min="2026-12-25" error={end ? undefined : 'Choose an end day.'} />
      <DateField label="Booked day" value="2026-12-25" onChange={keep} disabled disabledReason={signIn} />
      <TimeField label="Leaves at" value={leave} onChange={setLeave} required />
      <TimeField label="Arrives at" value={arrive} onChange={setArrive} error={arrive ? undefined : 'Choose a time.'} />
      <TimeField label="Booked time" value="18:00" onChange={keep} disabled disabledReason={signIn} />
      <Select label="Day of the week" options={days} value={day} onChange={setDay} />
      <Select label="Rest day" options={days} value={other} onChange={setOther} error={other ? undefined : 'Choose a rest day.'} />
      <Select label="Booked day of the week" options={days} value="Monday" onChange={keep} disabled disabledReason={signIn} />
      <Select label="One of fifty" options={stops} value={stop} onChange={setStop} />
      <TextField
        label="Trip name"
        value={trip}
        onChange={setTrip}
        placeholder="Trip to Rome"
        error={trip ? undefined : 'Enter a trip name.'}
      />
      <TextField label="Booked name" value="" onChange={keep} placeholder="Trip to Rome" disabled disabledReason={signIn} />
      <TextArea label="Plan" value={plan} onChange={setPlan} rows={2} error={plan ? undefined : 'Enter a plan.'} />
      <TextArea label="Booked plan" value="Two nights by the river" onChange={keep} rows={2} disabled disabledReason={signIn} />
    </Stack>
  );
}

function States(): JSX.Element {
  const [trying, setTrying] = useState(false);
  const again = { label: 'Try again', onPress: () => setTrying(true) };

  return (
    <Stack>
      <Heading>What a data screen shows</Heading>
      <LoadingState label="Loading trips…" />
      <EmptyState message="No trips yet." />
      <EmptyState message="No days yet." action={{ label: 'Load days', onPress: () => setTrying(true) }} />
      {trying ? <LoadingState label="Loading days…" rows={1} /> : <ErrorState message="Couldn't load your days." action={again} />}
      <Banner word="Offline." message="Showing saved trips." />
      {/* the last of the polite announcements, which is the one that is read when they come together */}
      <Banner
        word="Couldn't refresh."
        message={trying ? 'Trying again…' : 'Showing saved trips.'}
        action={trying ? undefined : again}
      />
      <Button label="Fail again" onPress={() => setTrying(false)} />
    </Stack>
  );
}

function Overlays(): JSX.Element {
  const { show } = useToast();
  const [open, setOpen] = useState<'confirm' | 'long' | 'choices' | 'actions'>();
  const [error, setError] = useState<string>();
  const [day, setDay] = useState('Tuesday');
  const close = () => {
    setOpen(undefined);
    setError(undefined);
  };
  const showUndo = () => {
    show({ message: 'Trip deleted', action: { label: 'Undo', onPress: () => show({ message: 'Trip restored' }) } });
  };

  return (
    <Stack>
      <Heading>Overlays</Heading>
      <Row>
        <Button label="Open confirm" onPress={() => setOpen('confirm')} />
        <Button label="Open long confirm" onPress={() => setOpen('long')} />
        <Button label="Open choices" onPress={() => setOpen('choices')} />
        <Button label="Open actions" onPress={() => setOpen('actions')} />
        <Button label="Show done" onPress={() => show({ message: 'Trip saved' })} />
        <Button label="Show undo" onPress={showUndo} />
      </Row>
      <ConfirmDialog
        open={open === 'confirm'}
        title="Delete trip?"
        message="It has 3 days."
        confirmLabel="Delete trip"
        danger
        onConfirm={() => {
          close();
          showUndo();
        }}
        onCancel={close}
      />
      <ConfirmDialog
        open={open === 'long'}
        title="Delete all days?"
        message={everyDay}
        confirmLabel="Delete all days"
        danger
        error={error}
        onConfirm={() => setError("Couldn't delete the days.")}
        onCancel={close}
      />
      <ChoiceDialog open={open === 'choices'} title="Move Breakfast" options={days} value={day} onChoose={setDay} onClose={close} />
      {/* a choice that opens another dialog in the step that closes this one */}
      <ChoiceDialog
        open={open === 'actions'}
        title="Trip to Rome"
        options={[{ value: 'copy', label: 'Copy trip' }, { value: 'delete', label: 'Delete trip' }]}
        value={null}
        onChoose={(action) => {
          if (action === 'delete') setOpen('confirm');
        }}
        onClose={() => setOpen((now) => (now === 'actions' ? undefined : now))}
      />
    </Stack>
  );
}

/** the foot of a form: with the keyboard open, the field, the button after it and the toast it shows meet in one place */
function Notes(): JSX.Element {
  const { show } = useToast();
  const [notes, setNotes] = useState('');
  const showFailed = () => {
    show({
      kind: 'failed',
      // as long as a toast's message may be
      message: "Couldn't save your trip to Rome because you are now offline.",
      action: { label: 'Try again', onPress: () => show({ message: 'Trip saved' }) },
    });
  };

  return (
    <Stack>
      <Heading>The foot of a form</Heading>
      <TextArea label="Notes" value={notes} onChange={setNotes} placeholder="What to remember" />
      <Button label="Show failed" onPress={showFailed} />
    </Stack>
  );
}
