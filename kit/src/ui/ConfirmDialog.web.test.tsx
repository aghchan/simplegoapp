import { act, fireEvent, screen, within } from '@testing-library/react';
import { router } from 'expo-router';
import { use, useState, type ComponentProps } from 'react';

import { drawScreen, layout } from '../../test/app';
import { holdClock, pass } from '../../test/clock';
import { draw } from '../../test/draw';
import { mockMotion } from '../../test/motion';
import { drawApp } from '../../test/router';
import { Button, ChoiceDialog, ConfirmDialog, DragHandle, Screen, Text, tokens, UIProvider } from '.';

type Props = ComponentProps<typeof ConfirmDialog>;

const { color, motion } = tokens.light;
const onConfirm = jest.fn();
const onCancel = jest.fn();
const busy = { busy: true, busyLabel: 'Deleting…' };
const asked = (props: Partial<Props> = {}) => {
  const all = { open: true, title: 'Delete trip?', message: 'It has 3 days.', confirmLabel: 'Delete', onConfirm, onCancel, ...props };

  return <UIProvider appName="Fixture"><ConfirmDialog {...all as Props} /></UIProvider>;
};
const button = (name: string) => screen.getByRole<HTMLButtonElement>('button', { name });
const part = (id: string) => screen.getByTestId(id);
const title = (name: string) => screen.getByRole('heading', { level: 1, name });
const escape = () => act(async () => {
  fireEvent.keyDown(document.activeElement!, { key: 'Escape' });
  fireEvent.keyUp(document.activeElement!, { key: 'Escape' });
});
const click = (element: HTMLElement) => act(async () => {
  // a browser moves focus on the press, before the click
  element.focus();
  fireEvent.click(element);
});

type TripsProps = { confirmed?: () => void; opener?: 'removed' | 'disabled'; shown?: boolean };

/**
 * a screen with a button that opens the dialog; `confirmed` runs in the same step that closes it, and `opener` says what
 * that step does to the button; `shown` has the dialog open from the start
 */
function Trips({ confirmed, opener, shown = false }: TripsProps) {
  const [open, setOpen] = useState(shown);
  const [after, setAfter] = useState<TripsProps['opener']>();

  return (
    <Screen title="Trips">
      <Button label="Save" onPress={() => {}} />
      {after === undefined && <Button key="opener" label="Remove" onPress={() => setOpen(true)} />}
      {after === 'disabled' && <Button key="opener" label="Remove" onPress={() => {}} disabled disabledReason="Nothing to remove." />}
      <ConfirmDialog
        open={open}
        title="Delete trip?"
        confirmLabel="Delete"
        onCancel={() => setOpen(false)}
        onConfirm={() => {
          confirmed?.();
          setOpen(false);
          setAfter(opener);
        }}
      />
    </Screen>
  );
}

/** listens from now on: the arguments of each call that put focus on an element */
function listen(): (element: HTMLElement) => unknown[][] {
  const focus = jest.spyOn(HTMLElement.prototype, 'focus').mockClear();

  return (element) => focus.mock.calls.filter((_, index) => focus.mock.contexts[index] === element);
}

beforeEach(() => {
  mockMotion(true);
  onConfirm.mockReset();
  onCancel.mockReset();
});

afterEach(() => {
  jest.restoreAllMocks();
  jest.useRealTimers();
});

test('C13 opening', async () => {
  await draw(asked());

  expect(screen.getByRole('dialog', { name: 'Delete trip?' }).getAttribute('aria-modal')).toBe('true');
  expect(document.activeElement).toBe(button('Cancel'));
  // -1 would do no good: the focus trap would still put focus there
  expect(part('Dialog.scrim').hasAttribute('tabindex')).toBe(false);
});

test('C13 closing: a press beside the panel reaches the scrim', async () => {
  await draw(asked());

  expect(getComputedStyle(part('Dialog.space')).pointerEvents).toBe('none');
  expect(getComputedStyle(part('Dialog.panel')).pointerEvents).toBe('auto');
});

test('C13 closing: Escape', async () => {
  await draw(asked());

  await escape();

  expect(onCancel.mock.calls).toEqual([[]]);
  expect(onConfirm).not.toHaveBeenCalled();
});

test('C13 busy', async () => {
  const drawn = await draw(asked());
  const confirming = button('Delete');
  await act(async () => confirming.focus());

  await drawn.update(asked(busy));

  expect(document.activeElement).toBe(confirming);
  for (const name of ['Cancel', 'Deleting…']) {
    expect([button(name).getAttribute('aria-disabled'), button(name).disabled, button(name).tabIndex]).toEqual(['true', false, 0]);
    await click(button(name));
  }
  expect([button('Cancel'), confirming].map((found) => found.getAttribute('aria-busy'))).toEqual([null, 'true']);
  await escape();
  expect(onConfirm).not.toHaveBeenCalled();
  expect(onCancel).not.toHaveBeenCalled();

  await drawn.update(asked());
  for (const name of ['Cancel', 'Delete']) expect(button(name).hasAttribute('aria-disabled')).toBe(false);
});

test('C13 error', async () => {
  // jsdom has no layout: the line stands 400 down in the content, is 18 high, and the body shows 200
  const sizes: Record<string, [top: number, height: number]> = { 'ConfirmDialog.error': [400, 18], 'Dialog.body': [0, 200] };
  const size = (index: 0 | 1) => function read(this: HTMLElement) {
    return sizes[this.dataset.testid ?? '']?.[index] ?? 0;
  };
  jest.spyOn(HTMLElement.prototype, 'offsetTop', 'get').mockImplementation(size(0));
  jest.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockImplementation(size(1));
  jest.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function read(this: HTMLElement) {
    return new DOMRect(0, 0, 240, sizes[this.dataset.testid ?? '']?.[1] ?? 0);
  });
  const settled = () => act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 20));
  });
  const drawn = await draw(asked());
  const line = part('Dialog.body').querySelector('[role="alert"]')!;
  const body = part('Dialog.body');
  expect(line.childNodes).toHaveLength(0);
  const focused = document.activeElement;

  await drawn.update(asked({ error: 'No network.' }));
  await settled();

  expect(line.textContent).toBe('Error: No network.');
  expect(body.scrollTop).toBe(218);
  expect(document.activeElement).toBe(focused);
  // it is its own region, so the app's says nothing beside it
  expect(part('Announcer.alert').textContent).toBe('');

  body.scrollTop = 0;
  await drawn.update(asked({ error: 'No network.', ...busy }));
  await settled();
  expect([line.textContent, body.scrollTop]).toEqual(['', 0]);

  await drawn.update(asked({ error: 'No network.' }));
  await settled();
  expect([line.textContent, body.scrollTop]).toEqual(['Error: No network.', 218]);
});

const region = () => within(screen.getByRole('dialog')).getByRole('status');
const waking = 'Still waiting.';

test.each([['busy', busy], ['not busy', {}]])('K26 a changed message: %s', async (_, props) => {
  const drawn = await draw(asked());
  const opened = region();
  expect(opened.textContent).toBe('It has 3 days.');
  const focused = document.activeElement;

  await drawn.update(asked({ ...props, message: waking }));

  expect(region()).toBe(opened);
  expect(opened.textContent).toBe(waking);
  expect(document.activeElement).toBe(focused);
  // it is its own region, so the app's says nothing beside it
  expect(part('Announcer.status').textContent).toBe('');
});

test('K26 opened with no message', async () => {
  const drawn = await draw(asked({ message: undefined }));
  const opened = region();
  expect(opened.childNodes).toHaveLength(0);

  await drawn.update(asked({ message: waking }));

  expect(region()).toBe(opened);
  expect(opened.textContent).toBe(waking);
});

test('K26 back to the question', async () => {
  const drawn = await draw(asked());
  await drawn.update(asked({ ...busy, message: waking }));

  await drawn.update(asked({ error: 'No network.' }));

  expect(region().textContent).toBe('It has 3 days.');
  expect(part('ConfirmDialog.error').textContent).toBe('Error: No network.');
});

test('C13 focus', async () => {
  await drawScreen(<Trips />);
  await click(button('Remove'));
  expect(document.activeElement).toBe(button('Cancel'));

  await act(async () => part('Screen.root').querySelector<HTMLElement>('button')!.focus());
  expect(screen.getByRole('dialog').contains(document.activeElement)).toBe(true);
  expect(document.activeElement).not.toBe(part('Dialog.scrim'));

  await escape();
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(document.activeElement).toBe(button('Remove'));
});

test.each(['Delete', 'Cancel'])('C13 focus: the opener, once, after %s', async (pressed) => {
  await drawScreen(<Trips />);
  const opener = button('Remove');
  await click(opener);
  const callsOn = listen();

  await click(button(pressed));

  expect(document.activeElement).toBe(opener);
  expect(callsOn(opener)).toEqual([[]]);
  expect(callsOn(title('Trips'))).toEqual([]);
});

test('C13 focus: the opener has gone', async () => {
  await drawScreen(<Trips opener="removed" />);
  await click(button('Remove'));
  const callsOn = listen();

  await click(button('Delete'));

  expect(document.activeElement).toBe(title('Trips'));
  expect(callsOn(title('Trips'))).toEqual([[{ preventScroll: true }]]);
});

// jsdom would focus a disabled button, which a browser does not, so what counts is that nothing asks for it
test('C13 focus: the opener has turned disabled', async () => {
  await drawScreen(<Trips opener="disabled" />);
  const opener = button('Remove');
  await click(opener);
  const callsOn = listen();

  await click(button('Delete'));

  expect([opener.isConnected, opener.disabled]).toEqual([true, true]);
  expect(callsOn(opener)).toEqual([]);
  expect(document.activeElement).toBe(title('Trips'));
});

test('C13 focus: a dialog that is open when its screen is first drawn', async () => {
  await drawScreen(<Trips shown />);
  expect(document.activeElement).toBe(button('Cancel'));

  await escape();

  expect(document.activeElement).toBe(title('Trips'));
});

test('C13 focus: a dialog that opens in the step that closes another', async () => {
  const Page = () => {
    const [asks, setAsks] = useState<'trip' | 'days'>();
    const shared = { confirmLabel: 'Delete', onCancel: () => setAsks(undefined) };

    return (
      <Screen title="Trips">
        <Button label="Remove" onPress={() => setAsks('trip')} />
        <ConfirmDialog {...shared} open={asks === 'trip'} title="Delete trip?" onConfirm={() => setAsks('days')} />
        <ConfirmDialog {...shared} open={asks === 'days'} title="Delete its days?" onConfirm={onConfirm} />
      </Screen>
    );
  };
  await drawScreen(<Page />);
  await click(button('Remove'));

  await click(button('Delete'));

  expect(screen.getByRole('dialog', { name: 'Delete its days?' })).toBeTruthy();
  expect(document.activeElement).toBe(button('Cancel'));
});

test('C13 focus: a dialog that is taken away while open', async () => {
  let take: () => void;
  const Page = () => {
    const [state, setState] = useState<'shut' | 'open' | 'taken'>('shut');
    take = () => setState('taken');

    return (
      <Screen title="Trips">
        <Button label="Remove" onPress={() => setState('open')} />
        {state === 'open' && <ConfirmDialog open title="Delete trip?" confirmLabel="Delete" onConfirm={onConfirm} onCancel={onCancel} />}
      </Screen>
    );
  };
  await drawScreen(<Page />);
  await click(button('Remove'));
  expect(document.activeElement).toBe(button('Cancel'));

  await act(async () => take());

  expect(document.activeElement).toBe(button('Remove'));
});

type Step = 'actions' | 'trip' | 'days';

/**
 * a screen whose handle opens a list, whose option opens a question, whose "Delete" opens another: each in the step that
 * closes the one before, or the last over the first question, which `stays`; what ends the flow `moves` the handle
 */
function Flow({ stays = false, moves = false }: { stays?: boolean; moves?: boolean }) {
  const [steps, setSteps] = useState<Step[]>([]);
  const [day, setDay] = useState('monday');
  const back = () => setSteps((all) => (stays ? all.slice(0, -1) : []));
  const end = () => {
    back();
    if (moves) setDay('tuesday');
  };

  return (
    <Screen title="Trips">
      <div key={day}><DragHandle id="move-1" label="Actions" onPress={() => setSteps(['actions'])} /></div>
      <ChoiceDialog
        open={steps.includes('actions')}
        title="Actions"
        options={[{ value: 'delete', label: 'Delete trip' }]}
        value={null}
        onChoose={() => setSteps(['trip'])}
        onClose={() => setSteps((all) => all.filter((step) => step !== 'actions'))}
      />
      <ConfirmDialog
        open={steps.includes('trip')}
        title="Delete trip?"
        confirmLabel="Delete trip"
        onConfirm={() => setSteps(stays ? ['trip', 'days'] : ['days'])}
        onCancel={end}
      />
      <ConfirmDialog open={steps.includes('days')} title="Delete its days?" confirmLabel="Delete days" onConfirm={end} onCancel={end} />
    </Screen>
  );
}

describe.each([['reduced', true], ['on', false]])('C13 focus through several dialogs, motion %s', (_, reduced) => {
  /** draws the flow, opens its list and chooses, which opens the first question */
  async function start(props: Parameters<typeof Flow>[0] = {}): Promise<HTMLElement> {
    mockMotion(reduced);
    await drawScreen(<Flow {...props} />);
    holdClock();
    const opener = button('Actions');
    await click(opener);
    await click(screen.getByRole('option', { name: 'Delete trip' }));

    return opener;
  }
  const settle = () => pass(motion.exit);

  test.each(['has gone', 'is leaving'])('two, the second closed when the first %s', async (first) => {
    const opener = await start();
    if (first === 'has gone') await settle();
    const callsOn = listen();

    // the first has a "Cancel" too
    await click(within(screen.getByRole('dialog', { name: 'Delete trip?' })).getByRole('button', { name: 'Cancel' }));
    await settle();

    expect(screen.queryByRole('dialog')).toBeNull();
    expect(document.activeElement).toBe(opener);
    expect(callsOn(opener)).toEqual([[]]);
    expect(callsOn(title('Trips'))).toEqual([]);
  });

  test('two, and a handle that has moved', async () => {
    const opener = await start({ moves: true });
    await settle();

    await click(button('Cancel'));
    await settle();

    expect(opener.isConnected).toBe(false);
    expect(document.activeElement).toBe(button('Actions'));
  });

  test('three', async () => {
    const opener = await start();
    await click(button('Delete trip'));
    await settle();

    await click(button('Delete days'));
    await settle();

    expect(document.activeElement).toBe(opener);
  });

  test('one over another that stays open', async () => {
    const opener = await start({ stays: true });
    await settle();
    const first = button('Delete trip');
    await click(first);
    expect(document.activeElement?.closest('[role="dialog"]')).toBe(screen.getByRole('dialog', { name: 'Delete its days?' }));
    const callsOn = listen();

    await escape();
    await settle();

    expect(document.activeElement).toBe(first);
    expect(callsOn(opener)).toEqual([]);

    await escape();
    await settle();

    expect(document.activeElement).toBe(opener);
  });
});

const Plan = ({ text }: { text: Promise<string> }) => <Text>{use(text)}</Text>;

/** a screen with two buttons, each with its dialog; "Delete" in the first suspends the screen, and `closes` that dialog too */
function Suspending({ plan, closes }: { plan: Promise<string>; closes: boolean }) {
  const [asks, setAsks] = useState<'trip' | 'days'>();
  const [reads, setReads] = useState(false);
  const shared = { confirmLabel: 'Delete', onCancel: () => setAsks(undefined) };

  return (
    <Screen title="Trips">
      <Button label="Remove" onPress={() => setAsks('trip')} />
      <Button label="Clear days" onPress={() => setAsks('days')} />
      {reads && <Plan text={plan} />}
      <ConfirmDialog
        {...shared}
        open={asks === 'trip'}
        title="Delete trip?"
        onConfirm={() => {
          setReads(true);
          if (closes) setAsks(undefined);
        }}
      />
      <ConfirmDialog {...shared} open={asks === 'days'} title="Delete its days?" onConfirm={onConfirm} />
    </Screen>
  );
}

test.each<[when: string, motionIs: string, closes: boolean, reduced: boolean]>([
  ['while a dialog is open', 'reduced', false, true], ['while a dialog is open', 'on', false, false],
  ['in the step that closes a dialog', 'reduced', true, true], ['in the step that closes a dialog', 'on', true, false],
])('C13 focus: a screen that suspends %s, motion %s', async (_, __, closes, reduced) => {
  mockMotion(reduced);
  let arrive: (text: string) => void;
  const plan = new Promise<string>((resolve) => {
    arrive = resolve;
  });
  await drawScreen(<Suspending plan={plan} closes={closes} />);
  holdClock();
  const opener = button('Remove');
  await click(opener);

  await click(button('Delete'));
  // the router's boundary hides the screen, and shows the same one again
  expect(opener.closest('[style*="display: none"]')).not.toBeNull();
  await act(async () => arrive('Breakfast'));
  expect(opener.closest('[style*="display: none"]')).toBeNull();
  if (!closes) await click(button('Cancel'));
  await pass(motion.exit);

  expect(screen.queryByRole('dialog')).toBeNull();
  expect(document.activeElement).toBe(opener);

  // nothing of the first dialog is left to keep a later one from sending focus back
  const later = button('Clear days');
  await click(later);
  await click(button('Cancel'));
  await pass(motion.exit);

  expect(document.activeElement).toBe(later);
});

test('C13 focus: a dialog over one that stays open, whose control has gone', async () => {
  const Page = () => {
    const [options, setOptions] = useState([{ value: 'a', label: 'Monday' }, { value: 'b', label: 'Tuesday' }]);
    const [asks, setAsks] = useState(false);

    return (
      <Screen title="Trips">
        <ChoiceDialog open title="Days" options={options} value="b" onChoose={() => setAsks(true)} onClose={() => {}} />
        <ConfirmDialog
          open={asks}
          title="Delete Tuesday?"
          confirmLabel="Delete"
          onCancel={onCancel}
          onConfirm={() => {
            setOptions(options.slice(0, 1));
            setAsks(false);
          }}
        />
      </Screen>
    );
  };
  await drawScreen(<Page />);
  await click(screen.getByRole('option', { name: 'Tuesday' }));
  const callsOn = listen();

  await click(button('Delete'));

  expect(screen.getByRole('dialog', { name: 'Days' }).contains(document.activeElement)).toBe(true);
  // the page under an open dialog is not touched, not for a moment either
  expect(callsOn(screen.getByText('Trips'))).toEqual([]);
});

const trips = {
  _layout: layout(),
  index: () => <Trips confirmed={() => router.push('/b')} />,
  'b/index': () => <Screen title="Rome"><Text>Breakfast</Text></Screen>,
};

test('C13 focus after a navigation closes the dialog', async () => {
  await drawApp(trips, '/');
  const opener = button('Remove');
  await click(opener);
  const callsOn = listen();

  await click(button('Delete'));

  expect(opener.isConnected).toBe(true);
  expect(document.activeElement).toBe(title('Rome'));
  expect(callsOn(title('Rome'))).toEqual([[{ preventScroll: true }]]);
});

test('C13 focus after a navigation closes the dialog: with motion on', async () => {
  mockMotion(false);
  await drawApp(trips, '/');
  const opener = button('Remove');
  await click(opener);
  jest.useFakeTimers({ doNotFake: ['queueMicrotask', 'nextTick', 'setImmediate'] });
  const callsOn = listen();

  await click(button('Delete'));
  await act(async () => jest.advanceTimersByTime(motion.exit));

  expect(screen.queryByRole('dialog')).toBeNull();
  expect(document.activeElement).toBe(screen.getByText('Rome'));
  // focus never passes over the screen that was left
  expect(callsOn(opener)).toEqual([]);
});

/** jsdom has no layout, so a test says how high the body's content is */
function overflow(scrollHeight: number): void {
  jest.spyOn(Element.prototype, 'clientHeight', 'get').mockReturnValue(200);
  jest.spyOn(Element.prototype, 'scrollHeight', 'get').mockReturnValue(scrollHeight);
}

test('C13 a tall body', async () => {
  overflow(400);
  const drawn = await draw(asked());
  const body = part('Dialog.body');
  const ring = () => ['outlineWidth', 'outlineStyle', 'outlineColor', 'outlineOffset'].map((name) => drawn.style('Dialog.body', name));
  expect(body.tabIndex).toBe(0);
  expect(getComputedStyle(body).overflowY).toBe('auto');
  expect(drawn.style('Dialog.body', 'outlineWidth')).toBe(0);
  expect(document.activeElement).toBe(button('Cancel'));

  jest.spyOn(body, 'matches').mockImplementation((selector) => selector === ':focus-visible');
  await act(async () => body.focus());

  expect(document.activeElement).toBe(body);
  expect(ring()).toEqual([2, 'solid', color.focus, -2]);
});

test('C13 a tall body: one that fits is no Tab stop', async () => {
  overflow(200);
  await draw(asked());

  expect(part('Dialog.body').hasAttribute('tabindex')).toBe(false);
});

test('C13 confirm once while leaving: Escape', async () => {
  mockMotion(false);
  const drawn = await draw(asked());
  await drawn.update(asked({ open: false }));
  expect(screen.getByRole('dialog')).toBeTruthy();

  await escape();

  expect(onCancel).not.toHaveBeenCalled();
});

test('C13 two at once: a dialog opened in the step that closes another does not wait for it', async () => {
  mockMotion(false);
  const two = (first: boolean) => (
    <UIProvider appName="Fixture">
      <ConfirmDialog open={first} title="First" confirmLabel="Delete" onConfirm={onConfirm} onCancel={onCancel} />
      <ConfirmDialog open={!first} title="Second" confirmLabel="Delete" onConfirm={onConfirm} onCancel={onCancel} />
    </UIProvider>
  );
  const drawn = await draw(two(true));

  await drawn.update(two(false));

  expect([drawn.text('Dialog.title', 0), drawn.text('Dialog.title', 1)]).toEqual(['First', 'Second']);
});
