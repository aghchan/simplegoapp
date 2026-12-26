import { Platform, View } from 'react-native';

import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import { tokens, useDragStyles } from '.';

const looks = ['item', 'origin', 'target', 'line'] as const;
let styles: ReturnType<typeof useDragStyles>;

function Looks(): React.JSX.Element {
  styles = useDragStyles();

  return <>{looks.map((look) => <View key={look} testID={look} style={styles[look]} />)}</>;
}

test.each(['light', 'dark'] as const)('C17 looks: %s', async (scheme) => {
  setDevice({ scheme });
  const { color } = tokens[scheme];
  const drawn = await draw(<Looks />);
  const read = (look: string, ...names: string[]) => names.map((name) => drawn.style(look, name));

  // it is drawn over the item's own border, so lifting an item moves nothing inside it
  expect(read('item', 'outlineWidth', 'outlineStyle', 'outlineColor', 'outlineOffset')).toEqual([2, 'solid', color.primary, -1]);
  const { shadowColor, shadowOpacity, shadowOffset, shadowRadius, boxShadow } = styles.item;
  if (Platform.OS === 'web') {
    expect(boxShadow).toBe(`0px 8px 24px ${scheme === 'light' ? '#0F11152E' : '#0F111500'}`);
    expect([shadowColor, shadowOpacity, shadowOffset, shadowRadius]).toEqual([undefined, undefined, undefined, undefined]);
  } else {
    expect([shadowColor, shadowOpacity, shadowOffset, shadowRadius])
      .toEqual(['#0F1115', scheme === 'light' ? 0.18 : 0, { width: 0, height: 8 }, 12]);
    expect(boxShadow).toBeUndefined();
  }
  expect(read('origin', 'backgroundColor', 'borderWidth', 'borderStyle', 'borderColor'))
    .toEqual([color.surfaceHover, 1, 'dashed', color.border]);
  expect(read('target', 'outlineWidth', 'outlineStyle', 'outlineColor')).toEqual([2, 'dashed', color.primary]);
  expect(read('line', 'height', 'backgroundColor')).toEqual([2, color.primary]);
  for (const look of looks) expect(Object.keys(styles[look]).filter((name) => /^border.*radius$/i.test(name))).toEqual([]);
});
