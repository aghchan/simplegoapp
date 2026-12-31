import { act, createEvent, fireEvent } from '@testing-library/react';

const part = (id: string, index: number): HTMLElement => {
  const found = document.querySelectorAll<HTMLElement>(`[data-testid="${id}"]`)[index];
  if (!found) throw new Error(`no part ${id} at ${index}`);

  return found;
};

// react-native-web shows a press 50 ms after it starts
const pressDelay = 60;

const enters: Record<'Hover' | 'Pressed' | 'Focus', (element: HTMLElement) => void | Promise<void>> = {
  // it listens for one or the other, by what the browser has
  Hover: (element) => {
    fireEvent.pointerEnter(element);
    fireEvent.mouseEnter(element);
  },
  Pressed: (element) => {
    fireEvent.mouseDown(element);

    return new Promise((resolve) => setTimeout(resolve, pressDelay));
  },
  Focus: (element) => element.focus(),
};

/** puts a part into a state that no prop sets */
export async function enter(id: string, state: 'Hover' | 'Pressed' | 'Focus', index = 0): Promise<void> {
  await act(async () => enters[state](part(id, index)));
}

/** a key as a browser sends it: jsdom leaves out the click with which a browser presses a button or follows a link */
export async function pressKey(element: HTMLElement, key: string): Promise<void> {
  const clicks = { BUTTON: ['Enter', ' '], A: ['Enter'] }[element.tagName] ?? [];
  await act(async () => {
    const down = createEvent.keyDown(element, { key });
    const up = createEvent.keyUp(element, { key });
    fireEvent(element, down);
    fireEvent(element, up);
    if (clicks.includes(key) && !down.defaultPrevented && !up.defaultPrevented) fireEvent.click(element);
  });
}
