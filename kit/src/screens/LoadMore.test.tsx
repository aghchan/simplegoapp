import { onlineManager } from '@tanstack/react-query';
import { act } from 'react';

import { pass } from '../../test/clock';
import { broken, clockOf, gone, list, now, setOnline, startDay } from '../../test/data';
import { drawPages, lookAt, rows } from '../../test/pages';
import type { Answer } from '../../test/server';
import { wakingLine } from './waking';

beforeEach(startDay);
afterEach(() => onlineManager.setOnline(true));

const offline = [
  `Banner: Offline. Showing what was loaded at ${clockOf(now)}.`,
  '[Load more]', ...rows(1), 'reason: Loading more needs a connection.',
];
const failed = ["ErrorState: Couldn't load more.", '[Try again]'];

describe('K24 the five states', () => {
  test('no further page', async () => {
    const drawn = await drawPages({ last: 1 });

    expect(lookAt(drawn)).toEqual(rows(1));
    expect(drawn.count('Button.root')).toBe(0);
  });

  test('the last page', async () => {
    const drawn = await drawPages({ last: 2, loaded: 2 });

    expect(lookAt(drawn)).toEqual(rows(2));
  });

  test('no network', async () => {
    const drawn = await drawPages();
    await setOnline(false);

    expect(lookAt(drawn)).toEqual(offline);
    expect(drawn.focusable('Button.fill')).toBe(false);
  });

  test('no network, after a failure', async () => {
    const drawn = await drawPages();
    drawn.server.on(list, broken);
    await drawn.press();
    await setOnline(false);

    expect(lookAt(drawn)).toEqual(offline);
  });

  test('loading', async () => {
    const drawn = await drawPages();
    const answer = drawn.server.hold(list);
    await drawn.press();
    expect(lookAt(drawn)).toEqual(['[Loading…]', ...rows(1)]);

    await pass(4_999);
    expect(lookAt(drawn)).toEqual(['[Loading…]', ...rows(1)]);
    await pass(1);
    expect(lookAt(drawn)).toEqual([`Banner: ${wakingLine}`, '[Loading…]', ...rows(1)]);
    const parts = drawn.inside('Screen.children').filter((part) => ['Text', 'Button.root', 'Banner.root'].includes(part));
    expect(parts).toEqual(['Text', 'Button.root', 'Banner.root']);

    await answer(drawn.pageOf(2));
    await pass(0);
    expect(lookAt(drawn)).toEqual(['[Load more]', ...rows(2)]);
  });

  test('loading, and pressed again', async () => {
    const drawn = await drawPages();
    drawn.server.hold(list);
    await drawn.press();
    await drawn.press();

    expect(drawn.asked()).toEqual([1, 2]);
  });

  test.each<[string, Answer]>([['404', gone], ['500', broken]])('failed: %s', async (_, answer) => {
    const drawn = await drawPages();
    drawn.server.on(list, answer);
    await drawn.press();

    expect(lookAt(drawn)).toEqual([...failed, ...rows(1)]);
  });

  test('a further page', async () => {
    const drawn = await drawPages();
    expect(lookAt(drawn)).toEqual(['[Load more]', ...rows(1)]);
    await drawn.press();

    expect(drawn.asked()).toEqual([1, 2]);
    expect(lookAt(drawn)).toEqual(['[Load more]', ...rows(2)]);
  });
});

test('K24 a further page that fails', async () => {
  const drawn = await drawPages({ loaded: 2 });
  expect(drawn.mounts()).toBe(2);
  drawn.server.on(list, broken);
  await drawn.press();
  expect(drawn.count('Banner.root')).toBe(0);
  expect(lookAt(drawn)).toEqual([...failed, ...rows(2)]);
  expect(drawn.mounts()).toBe(2);

  drawn.answerAll();
  await drawn.press();
  expect(drawn.asked()).toEqual([1, 2, 3, 3]);
  expect(lookAt(drawn)).toEqual(['[Load more]', ...rows(3)]);
  expect(drawn.mounts()).toBe(3);
});

test('K24 a refresh of five pages', async () => {
  const drawn = await drawPages({ last: 6, loaded: 5 });
  const before = drawn.asked().length;
  const held: ((answer: Answer) => void)[] = [];
  drawn.server.on(list, () => new Promise((resolve) => held.push(resolve)));
  await drawn.refresh();

  for (const page of [1, 2, 3, 4, 5]) {
    await pass(100);
    expect(drawn.asked().slice(before)).toEqual([1, 2, 3, 4, 5].slice(0, page));
    await act(async () => held[page - 1](drawn.pageOf(page)));
  }
  await pass(100);
  expect(drawn.asked().slice(before)).toEqual([1, 2, 3, 4, 5]);
  expect(lookAt(drawn)).toEqual(['[Load more]', ...rows(5)]);
  expect(drawn.mounts()).toBe(5);
});
