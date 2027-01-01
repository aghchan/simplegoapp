import { Text, useColorScheme, useWindowDimensions } from 'react-native';
import { SafeAreaProvider, useSafeAreaInsets } from 'react-native-safe-area-context';

import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import { setInsets } from '../../test/mocks';

function Probe(): React.JSX.Element {
  const text = `${useColorScheme()} ${useWindowDimensions().width} ${useSafeAreaInsets().top}`;

  return <Text testID="Probe" style={{ fontSize: 14, lineHeight: 20, color: '#FFFFFF', borderColor: '#0F111599', borderWidth: 1 }}>{text}</Text>;
}

test('the device a test sets', async () => {
  setInsets({ top: 47 });
  setDevice({ scheme: 'dark', width: 1000 });
  const drawn = await draw(<SafeAreaProvider><Probe /></SafeAreaProvider>);

  expect(drawn.text('Probe')).toBe('dark 1000 47');
  expect(['fontSize', 'lineHeight', 'color', 'borderColor', 'borderWidth'].map((name) => drawn.style('Probe', name)))
    .toEqual([14, 20, '#FFFFFF', '#0F111599', 1]);
});

test('starts again for each test', async () => {
  const drawn = await draw(<SafeAreaProvider><Probe /></SafeAreaProvider>);

  expect(drawn.text('Probe')).toBe('light 320 0');
});
