import { fireEvent, screen } from '@testing-library/react-native';

export type PickerProps = {
  date: number; displayIOS: string; mode: string; themeVariant: string; accentColor: string;
  timeZoneName?: string; minimumDate?: number; maximumDate?: number;
};

const picker = (component: string) => screen.getByTestId(`${component}.picker`);

/** what the system's picker is given; its dates are in milliseconds */
export const pickerProps = (component: string): PickerProps => picker(component).props as PickerProps;

/** what turning the system's picker does */
export async function turnPicker(component: string, date: Date | number): Promise<void> {
  await fireEvent(picker(component), 'change', { nativeEvent: { timestamp: Number(date), utcOffset: 0 } });
}
