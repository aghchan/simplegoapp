import { act, fireEvent, screen } from '@testing-library/react';

import { pressKey } from './enter.web';

/** types into an input, as the browser would */
export async function typeInto(id: string, text: string): Promise<void> {
  await act(async () => {
    fireEvent.change(screen.getByTestId(id), { target: { value: text } });
  });
}

export async function pressEnter(id: string): Promise<void> {
  await pressKey(screen.getByTestId(id), 'Enter');
}
