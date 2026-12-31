import { screen } from '@testing-library/react-native';
import { AccessibilityInfo } from 'react-native';

import { draw } from '../../test/draw';
import { EmptyState, ErrorState, LoadingState, UIProvider } from '.';

const error = <ErrorState message="Couldn't load your trips." action={{ label: 'Try again', onPress: () => {} }} />;

test.each([
  ['ErrorState', error, [["Couldn't load your trips."]]],
  ['LoadingState', <LoadingState label="Loading trips…" />, [['Loading trips…']]],
  ['EmptyState', <EmptyState message="No trips yet." />, []],
])('C15 announced: %s', async (_, element, calls) => {
  const speak = jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockClear();
  const drawn = await draw(<UIProvider appName="App">{element}</UIProvider>);

  await drawn.unmount();

  expect(speak.mock.calls).toEqual(calls);
});

test("C15 look: the icon's size", async () => {
  await draw(<UIProvider appName="App">{error}</UIProvider>);

  const { width, height } = screen.getByTestId('ErrorState.icon', { includeHiddenElements: true }).props;
  expect([width, height].map(Number)).toEqual([20, 20]);
});
