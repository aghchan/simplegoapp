import { act } from 'react';

import { useToast } from '../src/ui';

type Toaster = ReturnType<typeof useToast>;
export type Shown = Parameters<Toaster['show']>[0];

let toaster: Toaster;

/** draws nothing, and gives the functions below the toast of the UIProvider it is in */
export function ToastCaller(): null {
  toaster = useToast();

  return null;
}

/** shows a toast; the function it gives removes that toast */
export async function show(toast: Shown): Promise<() => Promise<void>> {
  let remove: () => void;
  await act(async () => {
    remove = toaster.show(toast);
  });

  return () => act(async () => remove());
}

export const dismiss = (): Promise<void> => act(async () => toaster.dismiss());
