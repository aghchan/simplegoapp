import type { ReactNode } from 'react';

import { drawScreen } from '../../test/app';
import { setDevice } from '../../test/device';
import type { Drawn } from '../../test/drawn';
import { mockMotion } from '../../test/motion';
import * as ui from '../ui';
import { Gallery } from './Gallery';

type Props = Record<string, unknown>;
type Component = (props: Props) => ReactNode;

/** what each component the kit exports was given, once for each time it was rendered */
const mockRenders: Record<string, Props[]> = {};

// The kit's own files import each other and not `../ui`, so a component inside another is not counted.
jest.mock('../ui', () => {
  const actual = jest.requireActual<Record<string, unknown>>('../ui');
  const counted = (name: string, component: Component): Component => (props) => {
    (mockRenders[name] ??= []).push(props);

    return component(props);
  };

  return Object.fromEntries([
    ['__esModule', true],
    ...Object.entries(actual).map(([name, exported]) => [
      name, /^[A-Z]/.test(name) ? counted(name, exported as Component) : exported,
    ]),
  ]);
});

const texts = (drawn: Drawn, part: string) => Array.from({ length: drawn.count(part) }, (_, index) => drawn.text(part, index));
const pressButton = (drawn: Drawn, label: string) => {
  const places = texts(drawn, 'Button.label').flatMap((text, index) => (text === label ? [index] : []));
  expect([label, places.length]).toEqual([label, 1]);

  return drawn.press('Button.fill', places[0]);
};
const openFifty = (drawn: Drawn) => drawn.press('Select.fill', texts(drawn, 'Select.label').indexOf('One of fifty'));

beforeEach(() => {
  mockMotion(true);
  Object.keys(mockRenders).forEach((name) => delete mockRenders[name]);
});

test.each(['light', 'dark'] as const)('G1 renders: %s', async (scheme) => {
  setDevice({ scheme });
  const complain = jest.spyOn(console, 'error').mockClear();

  const drawn = await drawScreen(<Gallery />);

  expect(drawn.text('Screen.title')).toBe('Gallery');
  expect(complain).not.toHaveBeenCalled();
});

test('G1 every export', async () => {
  const components = Object.keys(ui).filter((name) => /^[A-Z]/.test(name) && !['UIProvider', 'Header'].includes(name));
  const drawn = await drawScreen(<Gallery />);
  for (const label of ['Open confirm', 'Open long confirm', 'Open choices', 'Show done', 'Show undo', 'Show failed']) {
    await pressButton(drawn, label);
  }
  await openFifty(drawn);

  expect(components).toHaveLength(25);
  expect(components.filter((name) => !mockRenders[name])).toEqual([]);
});

test('G1 states: buttons', async () => {
  await drawScreen(<Gallery />);

  const shown = mockRenders.Button.map(({ variant = 'secondary', disabled, busy }) =>
    `${variant} ${[disabled && 'disabled', busy && 'busy'].filter(Boolean).join() || 'at rest'}`);
  expect([...new Set(shown)].sort()).toEqual([
    'danger at rest', 'danger busy', 'danger disabled',
    'primary at rest', 'primary busy', 'primary disabled',
    'secondary at rest', 'secondary busy', 'secondary disabled',
  ]);
});

test.each(['TextField', 'TextArea', 'Select', 'DateField', 'TimeField'])('G1 states: %s', async (name) => {
  const drawn = await drawScreen(<Gallery />);

  expect(mockRenders[name].some(({ error, disabled }) => !error && !disabled)).toBe(true);
  expect(texts(drawn, `${name}.errorText`)).toEqual([expect.stringMatching(/^Error: ./)]);
  expect(texts(drawn, `${name}.reason`)).toEqual([expect.stringMatching(/./)]);
});

test('G1 states: a chosen segment, and the three kinds of link', async () => {
  const drawn = await drawScreen(<Gallery />);

  const weights = texts(drawn, 'SegmentedControl.label')
    .map((_, index) => drawn.style('SegmentedControl.label', 'fontWeight', index));
  expect(weights.filter((weight) => weight === ui.tokens.light.weight.strong)).toHaveLength(1);
  const kinds = mockRenders.LinkButton.map(({ external, onPress }) => (external ? 'external' : onPress ? 'action' : 'internal'));
  expect(new Set(kinds)).toEqual(new Set(['internal', 'external', 'action']));
});

test('G1 overlays: a confirm, and the toast after it', async () => {
  const drawn = await drawScreen(<Gallery />);
  await pressButton(drawn, 'Open confirm');
  expect([drawn.count('Dialog.panel'), drawn.count('ConfirmDialog.message')]).toEqual([1, 1]);

  await pressButton(drawn, 'Delete trip');

  expect(drawn.count('Dialog.panel')).toBe(0);
  expect(texts(drawn, 'Toast.message')).toEqual(['Trip deleted']);
  expect(texts(drawn, 'Toast.action')).toEqual(['Undo']);
});

test('G1 overlays: a long confirm, whose failure shows', async () => {
  const drawn = await drawScreen(<Gallery />);
  await pressButton(drawn, 'Open long confirm');
  // a wide window shows about 55 characters on each of its 33 lines
  expect(drawn.text('ConfirmDialog.message').length).toBeGreaterThan(3 * 33 * 55);
  expect(drawn.count('ConfirmDialog.errorText')).toBe(0);

  await pressButton(drawn, 'Delete all days');

  expect(drawn.count('Dialog.panel')).toBe(1);
  expect(drawn.text('ConfirmDialog.error')).toMatch(/^Error: ./);
});

test('G1 overlays: choices', async () => {
  const drawn = await drawScreen(<Gallery />);

  await pressButton(drawn, 'Open choices');

  expect(drawn.count('Dialog.panel')).toBe(1);
  expect(drawn.count('ChoiceDialog.option')).toBeGreaterThan(1);
});

test('G1 overlays: a choice that opens a confirm', async () => {
  const drawn = await drawScreen(<Gallery />);
  await pressButton(drawn, 'Open actions');
  expect(drawn.text('Dialog.title')).toBe('Trip to Rome');

  await drawn.press('ChoiceDialog.option', texts(drawn, 'ChoiceDialog.label').indexOf('Delete trip'));

  expect(drawn.count('Dialog.panel')).toBe(1);
  expect(drawn.text('Dialog.title')).toBe('Delete trip?');
});

test('G1 overlays: one of fifty', async () => {
  const drawn = await drawScreen(<Gallery />);

  await openFifty(drawn);

  const chosen = texts(drawn, 'ChoiceDialog.option')
    .flatMap((_, index) => (drawn.stroke('ChoiceDialog.mark', index) === undefined ? [] : [index]));
  expect(drawn.text('Dialog.title')).toBe('One of fifty');
  expect(drawn.count('ChoiceDialog.option')).toBe(50);
  expect(chosen).toEqual([44]);
});

test.each([
  ['Show done', { action: 0, dismiss: 0, icon: 0 }],
  ['Show undo', { action: 1, dismiss: 1, icon: 0 }],
  ['Show failed', { action: 1, dismiss: 1, icon: 1 }],
])('G1 overlays: %s', async (label, parts) => {
  const drawn = await drawScreen(<Gallery />);
  expect(drawn.count('Toast.panel')).toBe(0);

  await pressButton(drawn, label);

  expect(drawn.count('Toast.panel')).toBe(1);
  const { action, dismiss, icon } = parts;
  expect(['action', 'dismiss', 'icon'].map((part) => drawn.count(`Toast.${part}`))).toEqual([action, dismiss, icon]);
  if (action) expect(drawn.text('Toast.action')).toBe(icon ? 'Try again' : 'Undo');
  if (icon) expect(drawn.text('Toast.message')).toHaveLength(60);
});

test('G1 what the browser run and the device run need', async () => {
  const drawn = await drawScreen(<Gallery />);

  // a button whose ring touches the edge of the region that scrolls
  expect(drawn.inside('Columns').filter((part) => part.endsWith('.root') || part === 'Heading' || part === 'Text')[0]).toBe('Button.root');
  // a button after the notes at the foot of the page
  const page = drawn.inside('Screen.children').filter((part) => part.endsWith('.fill'));
  expect(page.slice(-2)).toEqual(['TextArea.fill', 'Button.fill']);
});
