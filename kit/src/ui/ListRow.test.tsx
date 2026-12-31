import type { ReactElement } from 'react';

import { draw } from '../../test/draw';
import { drawApp } from '../../test/router';
import { ListRow, Text, tokens, UIProvider } from '.';

const { color, line, size, type } = tokens.light;
const provided = (element: ReactElement) => <UIProvider appName="App">{element}</UIProvider>;
const press = () => {};

test('C11 row as a link', async () => {
  const drawn = await draw(provided(<ListRow title="Day 12" detail="Rome" href="/trips/12" />));

  expect(drawn.semantics('ListRow.fill').role).toBe('link');
  expect(drawn.inside('ListRow.fill')).toEqual(['ListRow.words', 'ListRow.title', 'ListRow.detail', 'ListRow.icon']);
  expect(['flexDirection', 'alignItems'].map((name) => drawn.style('ListRow.fill', name))).toEqual(['row', 'center']);
  expect(drawn.stroke('ListRow.icon')).toBe(color.muted);
  // the words beside it say what the row is
  expect(drawn.semantics('ListRow.icon').hidden).toBe(true);
});

test('C11 row as a link: a press goes there', async () => {
  const drawn = await drawApp({
    index: () => provided(<ListRow title="Day 12" href="/trips" />),
    trips: () => <Text>All trips</Text>,
  }, '/');

  await drawn.press('ListRow.fill');

  expect(drawn.text('Text')).toBe('All trips');
});

test('C11 row as a link: refused', async () => {
  await expect(draw(provided(<ListRow title="Day 12" href="/\evil.example" />)))
    .rejects.toThrow('ListRow: href must be an app path');
});

test('C11 row as a button', async () => {
  const onPress = jest.fn();
  const drawn = await draw(provided(<ListRow title="Day 12" detail="Rome" onPress={onPress} />));

  await drawn.press('ListRow.fill');

  expect(onPress.mock.calls).toEqual([[]]);
  expect(drawn.semantics('ListRow.fill').role).toBe('button');
  expect(drawn.inside('ListRow.fill')).toEqual(['ListRow.words', 'ListRow.title', 'ListRow.detail']);
  expect(['ListRow.title', 'ListRow.detail'].map((part) => drawn.text(part))).toEqual(['Day 12', 'Rome']);
  expect(['fontSize', 'lineHeight', 'color'].map((name) => drawn.style('ListRow.detail', name)))
    .toEqual([type.caption.fontSize, type.caption.lineHeight, color.muted]);
});

test.each([undefined, ''])('C11 row: the detail %j draws none', async (detail) => {
  const drawn = await draw(provided(<ListRow title="Day 12" detail={detail} onPress={press} />));

  expect(drawn.count('ListRow.detail')).toBe(0);
});

test('C11 row: the line under it', async () => {
  const drawn = await draw(provided(<ListRow title="Day 12" onPress={press} />));

  expect(['borderBottomWidth', 'borderBottomColor'].map((name) => drawn.style('ListRow.fill', name)))
    .toEqual([line.border, color.border]);
  expect(drawn.style('ListRow.fill', 'borderTopWidth') ?? 0).toBe(0);
  expect(drawn.style('ListRow.fill', 'minHeight')).toBe(size.target);
});

test('C11 row: neither a link nor a button is a type error', () => {
  // @ts-expect-error a row leads somewhere
  expect(<ListRow title="Day 12" />).toBeTruthy();
});
