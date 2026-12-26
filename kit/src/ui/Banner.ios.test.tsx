import { AccessibilityInfo } from 'react-native';

import { draw } from '../../test/draw';
import { Banner, UIProvider } from '.';

test('C11 banner announced', async () => {
  const speak = jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockClear();
  const page = (props: Omit<Parameters<typeof Banner>[0], 'word'>) => (
    <UIProvider appName="App"><Banner word="Offline." {...props} /></UIProvider>
  );
  const drawn = await draw(page({ action: { label: 'Try again', onPress: () => {} } }));
  expect(speak.mock.calls).toEqual([['Offline.']]);

  await drawn.update(page({ message: 'Trying again…' }));
  // the text is the same, so there is nothing new to read
  await drawn.update(page({ message: 'Trying again…', action: { label: 'Try again', onPress: () => {} } }));
  await drawn.unmount();

  expect(speak.mock.calls).toEqual([['Offline.'], ['Offline. Trying again…']]);
});
