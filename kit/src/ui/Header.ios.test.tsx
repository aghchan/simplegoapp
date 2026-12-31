import { screen } from '@testing-library/react-native';

import { layout } from '../../test/app';
import { drawApp } from '../../test/router';
import { Header, Screen, Text } from '.';

const Page = () => <Screen title="Page"><Text>Breakfast</Text></Screen>;
const header = (
  <Header links={[{ href: '/', label: 'Home' }, { href: '/trip', label: 'Trip' }, { href: '/trips', label: 'Trips' }]} />
);

test.each(['/trips/12', '/trips'])('C2 current: at %s', async (path) => {
  await drawApp({ _layout: layout(header), 'trips/index': Page, 'trips/[id]': Page }, path);

  expect(['Home', 'Trip', 'Trips'].map((name) => screen.getByRole('link', { name }).props.accessibilityState?.selected))
    .toEqual([undefined, undefined, true]);
});
