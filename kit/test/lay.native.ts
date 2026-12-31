import { fireEvent, screen } from '@testing-library/react-native';

/** says how high a part is, as the device would */
export async function lay(id: string, height: number): Promise<void> {
  await fireEvent(screen.getByTestId(id), 'layout', { nativeEvent: { layout: { x: 0, y: 0, width: 0, height } } });
}
