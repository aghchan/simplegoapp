import { act } from '@testing-library/react';

type Laid = HTMLElement & { __reactLayoutHandler?: (event: object) => void };

/** says how high a part is, as the browser would: jsdom has no layout, and react-native-web keeps `onLayout` on the element */
export async function lay(id: string, height: number): Promise<void> {
  const found = document.querySelector<Laid>(`[data-testid="${id}"]`);
  if (!found?.__reactLayoutHandler) throw new Error(`no part ${id} that asks for its layout`);

  await act(async () => found.__reactLayoutHandler!({ nativeEvent: { layout: { x: 0, y: 0, width: 0, height } } }));
}
