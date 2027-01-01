import { fireEvent, screen } from '@testing-library/react-native';

/** types into an input, as the keyboard would */
export async function typeInto(id: string, text: string): Promise<void> {
  await fireEvent.changeText(screen.getByTestId(id), text);
}

/** the return key of the keyboard */
export async function pressEnter(id: string): Promise<void> {
  await fireEvent(screen.getByTestId(id), 'submitEditing', { nativeEvent: { text: '' } });
}
