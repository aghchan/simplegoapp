import { screen, within } from '@testing-library/react';

import { layout } from '../../test/app';
import { drawApp } from '../../test/router';
import { Header, Screen, Text } from '.';

const Page = () => <Screen title="Page"><Text>Breakfast</Text></Screen>;
const header = (
  <Header links={[{ href: '/', label: 'Home' }, { href: '/trip', label: 'Trip' }, { href: '/trips', label: 'Trips' }]} />
);
const routes = {
  _layout: layout(header), index: Page, 'trips/index': Page, 'trips/[id]': Page, 'tripsx/index': Page,
};

test.each([
  ['/trips/12', [null, null, 'true']], ['/trips', [null, null, 'page']], ['/tripsx', [null, null, null]], ['/', ['page', null, null]],
])('C2 current: at %s', async (path, current) => {
  await drawApp(routes, path);
  const links = ['Home', 'Trip', 'Trips'].map((name) => screen.getByRole('link', { name }));

  expect(links.map((link) => link.getAttribute('aria-current'))).toEqual(current);
  expect(links.map((link) => link.hasAttribute('aria-selected'))).toEqual([false, false, false]);
});

test('C2 roles', async () => {
  await drawApp(routes, '/');
  const banner = within(screen.getByRole('banner'));

  expect(within(banner.getByRole('navigation', { name: 'Main' })).getAllByRole('link')).toHaveLength(3);
  expect(banner.getAllByRole('link')).toHaveLength(3);
  expect(banner.getByText('Fixture').closest('a, [role="link"], [role="heading"]')).toBeNull();
});
