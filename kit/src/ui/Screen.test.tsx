import { router } from 'expo-router';
import { act, useEffect } from 'react';
import { Platform } from 'react-native';

import { drawScreen, layout } from '../../test/app';
import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import type { Drawn } from '../../test/drawn';
import { setInsets } from '../../test/mocks';
import { drawApp } from '../../test/router';
import { Screen, Text, tokens } from '.';

const { layout: sizes, space, type, weight } = tokens.light;
const copy = <Text>Breakfast</Text>;

/** what holds the page's padding is a scroll view's content, or without one a view */
const page = (drawn: Drawn, scroll: boolean, name: string) => drawn[scroll ? 'contentStyle' : 'style']('Screen.content', name);

test('C1 title', async () => {
  const drawn = await drawScreen(<Screen title="Trips">{copy}</Screen>);

  expect(drawn.count('Screen.title')).toBe(1);
  expect(drawn.text('Screen.title')).toBe('Trips');
  expect(drawn.semantics('Screen.title').role).toBe('heading');
  if (Platform.OS === 'web') expect(drawn.semantics('Screen.title').level).toBe(1);
  expect(['fontSize', 'lineHeight', 'fontWeight'].map((name) => drawn.style('Screen.title', name)))
    .toEqual([type.heading.fontSize, type.heading.lineHeight, weight.strong]);
});

test('C1 title: an empty one', async () => {
  await expect(drawScreen(<Screen title="">{copy}</Screen>)).rejects.toThrow('Screen needs a title');
});

test('C1 title: outside the provider', async () => {
  await expect(draw(<Screen title="Trips">{copy}</Screen>)).rejects.toThrow('Screen must be used inside UIProvider');
});

test.each(['light', 'dark'] as const)('C1 fill: %s', async (scheme) => {
  setDevice({ scheme });
  const drawn = await drawScreen(<Screen title="Trips">{copy}</Screen>);

  expect(drawn.style('Screen.root', 'backgroundColor')).toBe(tokens[scheme].color.bg);
});

test('C1 back', async () => {
  const drawn = await drawScreen(<Screen title="Rome" back={{ href: '/trips' }}>{copy}</Screen>);
  const parts = drawn.inside('Screen.root');

  expect(drawn.text('LinkButton.fill')).toBe('Back');
  expect(drawn.semantics('LinkButton.fill').role).toBe('link');
  expect(drawn.inside('LinkButton.fill')).toEqual(['LinkButton.icon', 'LinkButton.label']);
  expect(parts.indexOf('LinkButton.fill')).toBeGreaterThan(-1);
  expect(parts.indexOf('LinkButton.fill')).toBeLessThan(parts.indexOf('Screen.title'));
});

test('C1 back: none', async () => {
  const drawn = await drawScreen(<Screen title="Trips">{copy}</Screen>);

  expect(drawn.count('Screen.back')).toBe(0);
});

test.each(['/\\evil.example', '/(a)//evil.example'])('C1 back refused: %s', async (href) => {
  await expect(drawScreen(<Screen title="Rome" back={{ href }}>{copy}</Screen>))
    .rejects.toThrow('Screen: href must be an app path');
});

/** a parent and its child, with the count of the parent's mounts */
function family() {
  const mounted = jest.fn();
  const Parent = () => {
    useEffect(() => mounted(), []);

    return <Screen title="Trips"><Text>All trips</Text></Screen>;
  };
  const Child = () => <Screen title="Rome" back={{ href: '/trips' }}>{copy}</Screen>;

  return { mounted, routes: { _layout: layout(), 'trips/index': Parent, 'trips/[id]': Child } };
}

test('C1 back in the stack', async () => {
  const { mounted, routes } = family();
  const drawn = await drawApp(routes, '/trips');
  await act(async () => router.push('/trips/1'));
  expect(drawn.count('Screen.title')).toBe(2);

  await drawn.press('LinkButton.fill');

  expect(drawn.count('Screen.title')).toBe(1);
  expect(drawn.text('Screen.title')).toBe('Trips');
  expect(mounted).toHaveBeenCalledTimes(1);
  expect(router.canGoBack()).toBe(false);
});

test('C1 back in the stack: opened fresh at the child', async () => {
  const { mounted, routes } = family();
  const drawn = await drawApp(routes, '/trips/1');
  expect(mounted).not.toHaveBeenCalled();

  await drawn.press('LinkButton.fill');

  expect(drawn.count('Screen.title')).toBe(1);
  expect(drawn.text('Screen.title')).toBe('Trips');
  expect(router.canGoBack()).toBe(false);
});

test.each([true, false])('C1 insets and gaps: scroll %s', async (scroll) => {
  setInsets({ top: 47, left: 59, bottom: 34 });
  const drawn = await drawScreen(<Screen title="Rome" back={{ href: '/trips' }} scroll={scroll}>{copy}{copy}</Screen>);

  expect(drawn.style('Screen.root', 'paddingTop')).toBe(47);
  expect(['paddingTop', 'paddingLeft', 'paddingRight', 'paddingBottom'].map((name) => page(drawn, scroll, name)))
    .toEqual([space[24], 59 + sizes.gutter, sizes.gutter, scroll ? space[32] + 34 : 34]);
  expect(drawn.style('Screen.back', 'marginBottom')).toBe(space[8]);
  expect(drawn.style('Screen.title', 'marginBottom')).toBe(space[24]);
  expect(drawn.style('Screen.children', 'gap')).toBe(space[16]);
  expect(drawn.inside('Screen.children')).toEqual(['Text', 'Text']);
});

test('C1 insets and gaps: the right side', async () => {
  setInsets({ right: 59 });
  const drawn = await drawScreen(<Screen title="Rome">{copy}</Screen>);

  expect(page(drawn, true, 'paddingRight')).toBe(59 + sizes.gutter);
});

test('C1 width', async () => {
  const text = await drawScreen(<Screen title="Trips">{copy}</Screen>);

  expect(['maxWidth', 'width', 'alignSelf'].map((name) => text.style('Screen.column', name)))
    .toEqual([sizes.textMax, '100%', 'center']);
});

test('C1 width: full', async () => {
  const full = await drawScreen(<Screen title="Trips" width="full">{copy}</Screen>);

  expect([undefined, 'none']).toContain(full.style('Screen.column', 'maxWidth'));
});

test.each([[500, 16], [1000, 24]])('C1 width: the gutter at %i', async (width, gutter) => {
  setDevice({ width });
  const drawn = await drawScreen(<Screen title="Trips">{copy}</Screen>);

  expect(['paddingLeft', 'paddingRight'].map((name) => page(drawn, true, name))).toEqual([gutter, gutter]);
});

test('C18 widths: the column a Screen gives its children', async () => {
  const drawn = await drawScreen(<Screen title="Trips">{copy}</Screen>);

  for (const part of ['Screen.column', 'Screen.children']) {
    expect([undefined, 'normal', 'stretch']).toContain(drawn.style(part, 'alignItems'));
  }
});
