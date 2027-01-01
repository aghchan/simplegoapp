import { act, screen } from '@testing-library/react';
import { Pressable } from 'react-native';

import { drawScreen } from '../../test/app';
import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import { Columns, Screen, Text, TextField, tokens } from '.';

const board = <Columns label="Days"><Text>One</Text><Pressable testID="inside" /></Columns>;

/** jsdom does not know how focus came, so a test says it */
function focus(element: HTMLElement, fromKeyboard: boolean): Promise<void> {
  jest.spyOn(element, 'matches').mockImplementation((selector) => selector === ':focus-visible' && fromKeyboard);

  return act(async () => element.focus());
}

test('C12 the region', async () => {
  setDevice({ width: 1000 });
  const drawn = await draw(board);
  const region = screen.getByRole('region', { name: 'Days' });
  const ring = () => ['outlineWidth', 'outlineStyle', 'outlineColor', 'outlineOffset'].map((name) => drawn.style('Columns', name));

  expect(region).toBe(screen.getByTestId('Columns'));
  expect(region.tabIndex).toBe(0);
  expect(getComputedStyle(region).overflowX).toBe('auto');
  expect(drawn.style('Columns', 'outlineWidth')).toBe(0);

  await focus(region, true);
  expect(document.activeElement).toBe(region);
  expect(ring()).toEqual([2, 'solid', tokens.light.color.focus, -2]);

  await act(async () => region.blur());
  expect(drawn.style('Columns', 'outlineWidth')).toBe(0);
});

test('C12 the region: no ring when a pointer focused it', async () => {
  setDevice({ width: 1000 });
  const drawn = await draw(board);

  await focus(screen.getByRole('region'), false);

  expect(document.activeElement).toBe(screen.getByRole('region'));
  expect(drawn.style('Columns', 'outlineWidth')).toBe(0);
});

test('C12 the region: no ring for the focus of a control inside it', async () => {
  setDevice({ width: 1000 });
  const drawn = await draw(board);

  await focus(screen.getByTestId('inside'), true);

  expect(document.activeElement).toBe(screen.getByTestId('inside'));
  expect(drawn.style('Columns', 'outlineWidth')).toBe(0);
});

test('C12 crossing the breakpoint: a field keeps its focus', async () => {
  await drawScreen(
    <Screen title="Trip" width="full"><Columns label="Days"><TextField label="Name" value="" onChange={() => {}} /></Columns></Screen>,
  );
  const input = screen.getByRole('textbox');
  await act(async () => input.focus());

  for (const width of [900, 320]) {
    await act(async () => setDevice({ width }));

    expect(screen.getByRole('textbox')).toBe(input);
    expect(document.activeElement).toBe(input);
  }
});

test('C12 crossing the breakpoint: it is a region only while it is wide', async () => {
  setDevice({ width: 900 });
  await draw(board);
  expect(screen.getByRole('region', { name: 'Days' })).toBe(screen.getByTestId('Columns'));

  await act(async () => setDevice({ width: 320 }));
  expect(screen.queryByRole('region')).toBeNull();

  await act(async () => setDevice({ width: 900 }));
  expect(screen.getByRole('region', { name: 'Days' })).toBe(screen.getByTestId('Columns'));
});

test('C12 narrow columns: no region, no Tab stop and no sideways scroll', async () => {
  setDevice({ width: 500 });
  await draw(board);
  const columns = screen.getByTestId('Columns');

  expect(screen.queryByRole('region')).toBeNull();
  expect(columns.hasAttribute('tabindex')).toBe(false);
  expect(columns.hasAttribute('aria-label')).toBe(false);
  expect([getComputedStyle(columns).overflowX, getComputedStyle(columns).overflowY]).toEqual(['visible', 'visible']);
  // a finger on it scrolls the page; jsdom does not know the property, so this reads the class that sets it
  expect(columns.className).not.toMatch(/touchAction/);
});
