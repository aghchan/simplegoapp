import { fireEvent, screen } from '@testing-library/react-native';

/** puts a part into a state that no prop sets; iOS has only the one */
export async function enter(id: string, state: 'Hover' | 'Pressed' | 'Focus', index = 0): Promise<void> {
  if (state !== 'Pressed') throw new Error(`iOS has no ${state}`);
  const found = screen.queryAllByTestId(id, { includeHiddenElements: true })[index];
  if (!found) throw new Error(`no part ${id} at ${index}`);

  await fireEvent(found, 'responderGrant', {
    persist: () => {},
    currentTarget: { measure: () => {} },
    nativeEvent: { pageX: 0, pageY: 0, timestamp: 0 },
  });
}
