import { createContext, useContext, useEffect, type ReactNode } from 'react';

import { useTokens } from './theme';
import type { Toast } from './types';

export type UI = {
  appName: string;
  hasHeader: boolean;
  /** called by a mounted Header; the function it returns unregisters it */
  registerHeader(): () => void;
  /** reads text to a screen reader; the function it returns withdraws it, unless a later text of its urgency replaced it */
  announce(text: string, urgent: boolean): () => void;
  /** shows a toast; the function it returns removes that toast, and does nothing once it has gone */
  show(toast: Toast): () => void;
  /** removes whatever toast is showing */
  dismiss(): void;
  /** takes the toast off the screen with no animation, one that was already leaving too */
  clear(): void;
  /** the height of the toast on screen, 0 with none; for the room a Screen leaves, which alone re-renders with it */
  toastHeight: { get(): number; subscribe(listener: () => void): () => void };
  /** whose Modal may be up on iOS: the first one's; each dialog is known by an object of its own */
  dialogTurns: {
    first(): object | undefined;
    join(dialog: object): void;
    leave(dialog: object): void;
    subscribe(listener: () => void): () => void;
  };
};

/** what each platform's announcer gives UIProvider: the function, and what it needs drawn */
export type Announcer = { announce: UI['announce']; regions: ReactNode };

export const UIContext = createContext<UI | undefined>(undefined);

/** Whether things may move. It is apart from `UI`, so that the device's answer re-renders only what animates. */
export const MotionContext = createContext<boolean | undefined>(undefined);

/** Inside a dialog, whether it is open: false while it leaves. Undefined outside every dialog. */
export const DialogContext = createContext<boolean | undefined>(undefined);

function inside<T>(name: string, value: T | undefined): T {
  if (value === undefined) throw new Error(`${name} must be used inside UIProvider`);

  return value;
}

/** throws `<name> must be used inside UIProvider` */
export function useUI(name: string): UI {
  return inside(name, useContext(UIContext));
}

/** The durations in ms: all 0 while the device asks for reduced motion, and until it has answered. */
export function useMotion(): { enter: number; exit: number; move: number } {
  const moves = inside('useMotion', useContext(MotionContext));
  const { enter, exit, move } = useTokens().motion;

  return moves ? { enter, exit, move } : { enter: 0, exit: 0, move: 0 };
}

/** announces text while the caller is mounted, again when it changes, and withdraws it on unmount; undefined is silence */
export function useAnnounced(text: string | undefined, urgent: boolean): void {
  const { announce } = useUI('useAnnounced');

  useEffect(() => (text === undefined ? undefined : announce(text, urgent)), [announce, text, urgent]);
}
