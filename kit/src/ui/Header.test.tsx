import { act, useState } from 'react';

import { drawScreen } from '../../test/app';
import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import { setInsets } from '../../test/mocks';
import { Header, Screen, Text, tokens, UIProvider } from '.';

const { layout, line, size, space } = tokens.light;
const links = [{ href: '/', label: 'Home' }, { href: '/trips', label: 'Trips' }];
const page = <Screen title="Trips"><Text>Breakfast</Text></Screen>;

test('C2 name and links', async () => {
  const drawn = await draw(<UIProvider appName="Fixture"><Header links={links} /></UIProvider>);

  expect(drawn.text('Header.name')).toBe('Fixture');
  expect(drawn.inside('Header.root').filter((part) => ['Header.name', 'Header.link'].includes(part)))
    .toEqual(['Header.name', 'Header.link', 'Header.link']);
  expect([0, 1].map((index) => drawn.text('Header.link', index))).toEqual(['Home', 'Trips']);
  expect([0, 1].map((index) => drawn.style('Row', 'gap', index))).toEqual([space[16], space[16]]);
});

test('C2 insets', async () => {
  setInsets({ top: 47, left: 59, right: 21, bottom: 34 });
  const drawn = await drawScreen(page, <Header links={links} />);

  expect(['paddingTop', 'paddingBottom', 'paddingLeft', 'paddingRight'].map((name) => drawn.style('Header.root', name)))
    .toEqual([47 + space[8], space[8], 59 + layout.gutter, 21 + layout.gutter]);
  expect(drawn.style('Screen.root', 'paddingTop') ?? 0).toBe(0);
  expect(['paddingLeft', 'paddingRight', 'paddingBottom'].map((name) => drawn.contentStyle('Screen.content', name)))
    .toEqual([59 + layout.gutter, 21 + layout.gutter, space[32] + 34]);
});

test('C2 insets: the gutter of a wide window', async () => {
  setDevice({ width: 1000 });
  const drawn = await draw(<UIProvider appName="Fixture"><Header links={links} /></UIProvider>);

  expect(drawn.style('Header.root', 'paddingLeft')).toBe(layout.gutterWide);
});

test('C2 insets: the Screen has its top inset back once the Header has gone', async () => {
  setInsets({ top: 47 });
  let remove: () => void;
  const Leaving = () => {
    const [shown, setShown] = useState(true);
    remove = () => setShown(false);

    return shown && <Header links={links} />;
  };
  const drawn = await drawScreen(page, <Leaving />);
  expect(drawn.style('Screen.root', 'paddingTop') ?? 0).toBe(0);

  await act(async () => remove());

  expect(drawn.count('Header.root')).toBe(0);
  expect(drawn.style('Screen.root', 'paddingTop')).toBe(47);
});

test.each(['light', 'dark'] as const)('C2 place and fill: %s', async (scheme) => {
  setDevice({ scheme });
  const drawn = await drawScreen(page, <Header links={links} />);
  const { color } = tokens[scheme];

  expect(drawn.count('Header.root')).toBe(1);
  expect(drawn.inside('Screen.root')).toContain('Screen.content');
  expect(drawn.inside('Screen.root')).not.toContain('Header.root');
  expect(drawn.style('Header.root', 'backgroundColor')).toBe(color.bg);
  expect(['borderBottomWidth', 'borderBottomColor'].map((name) => drawn.style('Header.root', name)))
    .toEqual([line.border, color.border]);
});

test('C2 place and fill: as high as a target with no links', async () => {
  const drawn = await draw(<UIProvider appName="Fixture"><Header links={[]} /></UIProvider>);

  expect(drawn.count('Header.link')).toBe(0);
  expect(drawn.style('Header.links', 'minHeight')).toBe(size.target);
});

test('C2 refused', async () => {
  await expect(draw(<UIProvider appName="Fixture"><Header links={[{ href: '/\\evil.example', label: 'Trips' }]} /></UIProvider>))
    .rejects.toThrow('Header: href must be an app path');
});

test('C2 refused: outside the provider', async () => {
  await expect(draw(<Header links={links} />)).rejects.toThrow('Header must be used inside UIProvider');
});
