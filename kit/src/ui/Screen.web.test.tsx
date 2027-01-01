import { act, screen } from '@testing-library/react';
import { router } from 'expo-router';
import { useState, type ComponentType } from 'react';

import { drawScreen, layout } from '../../test/app';
import { drawApp } from '../../test/router';
import { Button, Screen, Text } from '.';

const copy = <Text>Breakfast</Text>;
const heading = (name: string) => screen.getByRole('heading', { level: 1, name });
let focus: jest.SpyInstance;

beforeEach(() => {
  document.title = '';
  focus = jest.spyOn(HTMLElement.prototype, 'focus').mockClear();
});

/** the arguments of each call that put focus on an element */
const callsOn = (element: HTMLElement) => focus.mock.calls.filter((_, index) => focus.mock.contexts[index] === element);

/** a screen whose title a test changes */
function retitled(first: string): { Titled: ComponentType; retitle: (title: string) => Promise<void> } {
  let set: (title: string) => void;
  const Titled = () => {
    const [title, setTitle] = useState(first);
    set = setTitle;

    return <Screen title={title}><Button label="Save" onPress={() => {}} /></Screen>;
  };

  return { Titled, retitle: (title) => act(async () => set(title)) };
}

test.each([
  [undefined, 'Trips — Fixture'], ['Trip', 'Trip — Fixture'], ['', 'Trips — Fixture'],
])('C1 document title: documentTitle %j', async (documentTitle, expected) => {
  await drawScreen(<Screen title="Trips" documentTitle={documentTitle}>{copy}</Screen>);

  expect(document.title).toBe(expected);
});

test('C1 document title: on another screen and back', async () => {
  const { Titled, retitle } = retitled('Trips');
  await drawApp({ _layout: layout(), index: Titled, 'b/index': () => <Screen title="Rome">{copy}</Screen> }, '/');

  await act(async () => router.push('/b'));
  expect(document.title).toBe('Rome — Fixture');

  await retitle('All trips');
  expect(document.title).toBe('Rome — Fixture');

  await act(async () => router.back());
  expect(document.title).toBe('All trips — Fixture');

  await retitle('My trips');
  expect(document.title).toBe('My trips — Fixture');
});

test('C1 focus', async () => {
  await drawApp({
    _layout: layout(),
    index: () => <Screen title="Trips">{copy}</Screen>,
    'b/index': () => <Screen title="Rome">{copy}</Screen>,
  }, '/');
  const trips = heading('Trips');
  expect(document.activeElement).toBe(trips);
  expect(callsOn(trips)).toEqual([[{ preventScroll: true }]]);

  await act(async () => router.push('/b'));
  expect(document.activeElement).toBe(heading('Rome'));

  await act(async () => router.back());
  expect(document.activeElement).toBe(trips);
  expect(callsOn(trips)).toEqual([[{ preventScroll: true }], [{ preventScroll: true }]]);
  expect(trips.tabIndex).toBe(-1);
  // a width of 0 would not do: a browser ignores it for the `auto` outline it draws itself
  expect(trips.style.outlineStyle).toBe('none');
});

test('C1 focus: a title that changes moves no focus and says nothing', async () => {
  const { Titled, retitle } = retitled('Trip');
  await drawApp({ _layout: layout(), index: Titled }, '/');
  const button = screen.getByRole('button');
  await act(async () => button.focus());

  await retitle('Rome');

  expect(heading('Rome')).toBeTruthy();
  expect(document.activeElement).toBe(button);
  expect(['status', 'alert'].map((role) => screen.getByRole(role).textContent)).toEqual(['', '']);
});

test('C1 back: its address', async () => {
  await drawScreen(<Screen title="Rome" back={{ href: '/trips' }}>{copy}</Screen>);

  expect(screen.getByRole('link', { name: 'Back' }).getAttribute('href')).toBe('/trips');
});

const scrollers = (from: HTMLElement): HTMLElement[] => {
  const above = from.parentElement;
  if (!above) return [];
  const { overflowX, overflowY } = getComputedStyle(above);

  return [...([overflowX, overflowY].some((flow) => /auto|scroll/.test(flow)) ? [above] : []), ...scrollers(above)];
};

test('C1 scroll', async () => {
  await drawScreen(<Screen title="Trips">{copy}</Screen>);
  const found = scrollers(screen.getByTestId('Screen.children'));

  expect(found).toEqual([screen.getByTestId('Screen.content')]);
  expect(getComputedStyle(found[0]).overflowY).toBe('auto');
  expect(getComputedStyle(found[0]).overflowX).toBe('hidden');
});

test('C1 scroll: without it', async () => {
  await drawScreen(<Screen title="Trips" scroll={false}>{copy}</Screen>);

  expect(scrollers(screen.getByTestId('Screen.children'))).toEqual([]);
});
