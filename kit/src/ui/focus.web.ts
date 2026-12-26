import { useLayoutEffect, type ComponentRef, type RefObject } from 'react';
import type { Text, View } from 'react-native';

type HostView = ComponentRef<typeof View>;
type Claimed = { root: HTMLElement; title: HTMLElement };

// the router keeps earlier screens in the document, so the one that has navigation focus says so itself
let focused: Claimed | undefined;

/** the focused screen, claimed in Screen's focus effect; the function it returns gives it up */
export function claimScreen(screen: { root: HostView; title: ComponentRef<typeof Text> }): () => void {
  const claimed = screen as unknown as Claimed;
  focused = claimed;

  return () => {
    // the next screen may have claimed it already
    if (focused === claimed) focused = undefined;
  };
}

/** Focus on the focused screen's title. The page stays where the person had scrolled it. */
export function focusTitle(): void {
  focused?.title.focus({ preventScroll: true });
}

/** the element with this id inside the focused screen, else its title */
export function focusById(id: string | undefined): void {
  // compared as text, because an app's id need not be a valid selector
  const found = id && [...focused?.root.querySelectorAll<HTMLElement>('[id]') ?? []].find((element) => element.id === id);
  if (found) found.focus();
  else focusTitle();
}

/** the opener if it is in the document and in the focused screen, else its id, else the title */
export function focusOpener(opener: Element | null): void {
  if (opener?.isConnected && focused?.root.contains(opener)) (opener as HTMLElement).focus();
  else focusById(opener?.id);
}

/**
 * For a control of the kit's. When it leaves the document, or turns `disabled`, while it holds focus, the browser would
 * put focus on the page's body: it goes to the control that replaces this one, by its id, or to the screen's title.
 */
export function useKeepFocus(ref: RefObject<HostView | null>, { id, disabled }: { id?: string; disabled?: boolean } = {}): void {
  // read while rendering, because by the time an effect runs the browser may have taken the focus away
  const held = ref.current !== null && document.activeElement === (ref.current as unknown as HTMLElement);

  useLayoutEffect(() => {
    // to the title alone: what has this id is the control itself
    if (disabled && held) focusTitle();
    // `held` is that of the render that turned it disabled
  }, [disabled]);

  useLayoutEffect(() => {
    const element = ref.current as unknown as HTMLElement | null;

    return () => {
      if (element === null || document.activeElement !== element) return;
      // here a control that leaves and one that is replaced look the same: what comes next is not in the document yet
      queueMicrotask(() => {
        const lost = document.activeElement === null || document.activeElement === document.body;
        if (!element.isConnected && lost) focusById(id);
      });
    };
  }, [ref, id]);
}
