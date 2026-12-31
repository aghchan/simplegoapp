import { useContext, useEffect, useLayoutEffect, useRef, type ComponentRef, type RefObject } from 'react';
import type { Text, View } from 'react-native';

import { DialogContext } from './context';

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

const dialogOf = (element: Element | null): Element | null => element?.closest('[aria-modal="true"]') ?? null;

/** Moves focus, but not out of an open dialog, which keeps the focus it has: when it closes, it sends it on itself. */
function moveFocus(element: HTMLElement, ...options: [FocusOptions?]): void {
  const holder = dialogOf(document.activeElement);
  // Modal's focus trap would take it back, and put it on whichever end of the dialog it picks
  if (!holder || holder.contains(element)) element.focus(...options);
}

/** a browser ignores a call that would focus a disabled control, and leaves focus on the page's body */
const takesFocus = (element: Element): boolean => !element.matches(':disabled');

/** Focus on the focused screen's title. The page stays where the person had scrolled it. */
export function focusTitle(): void {
  // a dialog that closes in the step of a navigation asks for it after the new screen has
  if (focused && document.activeElement !== focused.title) moveFocus(focused.title, { preventScroll: true });
}

/** the element with this id inside the focused screen, else its title */
export function focusById(id: string | undefined): void {
  // compared as text, because an app's id need not be a valid selector
  const found = id && [...focused?.root.querySelectorAll<HTMLElement>('[id]') ?? []]
    .find((element) => element.id === id && takesFocus(element));
  if (found) moveFocus(found);
  else focusTitle();
}

/** the opener if it is in the document and in the focused screen, and not disabled, else its id, else the title */
export function focusOpener(opener: Element | null): void {
  // a plain focus on the title would scroll the page to its top
  if (opener && opener === focused?.title) focusTitle();
  else if (opener?.isConnected && focused?.root.contains(opener) && takesFocus(opener)) moveFocus(opener as HTMLElement);
  else focusById(opener?.id);
}

/** For a part of the page that is about to go: when it holds focus, focus goes to the title. */
export function leaveFocus(part: HostView | null): void {
  if ((part as unknown as HTMLElement | null)?.contains(document.activeElement)) focusTitle();
}

/** Where a dialog's focus starts. */
export function focusControl(control: HostView | null): void {
  (control as unknown as HTMLElement | null)?.focus();
}

/**
 * A dialog that is open or leaving. `openers`: what had focus when it was first drawn, then the openers of the dialog that
 * was there already, so the last is what started the flow.
 */
type Drawn = { openers: (Element | null)[] };

/** in the order they opened */
let dialogs: Drawn[] = [];

/** Focus once a dialog has gone: to its opener in a dialog that is still there, else to what started the flow. */
function returnFocus({ openers }: Drawn): void {
  const inside = openers.find((opener) => opener?.isConnected && dialogOf(opener) && takesFocus(opener));
  if (inside) moveFocus(inside as HTMLElement);
  // another dialog that is still there holds the focus, and sends it on when it goes
  else if (dialogs.length === 0) focusOpener(openers.at(-1) ?? null);
}

/** For a dialog: notes what has focus when it is first drawn, and sends focus there, or to what stands in, once it has gone. */
export function useReturnFocus(present: boolean): void {
  const drawn = useRef<Drawn>(undefined);

  useLayoutEffect(() => {
    // a Suspense boundary that hid the dialog runs this anew when it shows it again, but not the effect below
    if (!present || drawn.current) return;
    drawn.current = { openers: [document.activeElement, ...dialogs.at(-1)?.openers ?? []] };
    dialogs = [...dialogs, drawn.current];
  }, [present]);

  useEffect(() => {
    if (!present) return undefined;

    return () => {
      const gone = drawn.current!;
      drawn.current = undefined;
      // After every effect of the update: Modal's focus trap has let go, a new screen has claimed the focus, and a dialog
      // that opened in the step that closed this one has taken over its openers.
      queueMicrotask(() => {
        dialogs = dialogs.filter((dialog) => dialog !== gone);
        returnFocus(gone);
      });
    };
  }, [present]);
}

/**
 * For a control of the kit's. When it leaves the document, or turns `disabled`, while it holds focus, the browser would
 * put focus on the page's body: it goes to the control that replaces this one, by its id, or to the screen's title.
 * Inside a dialog it does nothing: the dialog holds focus, and sends it on when it closes.
 */
export function useKeepFocus(ref: RefObject<HostView | null>, { id, disabled }: { id?: string; disabled?: boolean } = {}): void {
  const inDialog = useContext(DialogContext) !== undefined;
  // read while rendering, because by the time an effect runs the browser may have taken the focus away
  const held = ref.current !== null && document.activeElement === (ref.current as unknown as HTMLElement);

  useLayoutEffect(() => {
    // to the title alone: what has this id is the control itself
    if (disabled && held && !inDialog) focusTitle();
    // `held` is that of the render that turned it disabled
  }, [disabled]);

  useLayoutEffect(() => {
    if (inDialog) return undefined;
    const element = ref.current as unknown as HTMLElement | null;

    return () => {
      if (element === null || document.activeElement !== element) return;
      // here a control that leaves and one that is replaced look the same: what comes next is not in the document yet
      queueMicrotask(() => {
        const lost = document.activeElement === null || document.activeElement === document.body;
        if (!element.isConnected && lost) focusById(id);
      });
    };
  }, [ref, id, inDialog]);
}
