import { AccessibilityInfo } from 'react-native';

import { draw } from '../../test/draw';
import { UIProvider } from '.';
import { type UI, useUI } from './context';

test('announce on iOS', async () => {
  let ui: UI | undefined;
  const Caller = () => {
    ui = useUI('Caller');

    return null;
  };
  await draw(<UIProvider appName="App"><Caller /></UIProvider>);
  const speak = jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockClear();

  const withdraw = ui!.announce('Saved.', false);
  expect(speak.mock.calls).toEqual([['Saved.']]);

  ui!.announce('Saved.', true);
  expect(speak.mock.calls).toEqual([['Saved.'], ['Saved.']]);

  withdraw();
  expect(speak).toHaveBeenCalledTimes(2);
});
