import { useCallback, useEffect, useMemo, useRef, useState, type JSX, type ReactNode } from 'react';
import { AccessibilityInfo } from 'react-native';
import { SafeAreaProvider } from 'react-native-safe-area-context';

import { useAnnouncer } from './Announcer';
import { MotionContext, UIContext, type UI } from './context';
import { createToastHeight, Toaster } from './Toast';
import { createDialogTurns } from './useModal';

/** false until the device answers, and for good if it never does */
function useMoves(): boolean {
  const [reduced, setReduced] = useState<boolean>();

  useEffect(() => {
    // the web returns nothing where it has no matchMedia
    const listener: { remove(): void } | undefined = AccessibilityInfo.addEventListener('reduceMotionChanged', setReduced);
    // a change that came first is newer than this answer
    AccessibilityInfo.isReduceMotionEnabled().then((answer) => setReduced((known) => known ?? answer), () => {});

    return () => listener?.remove();
  }, []);

  return reduced === false;
}

/** The root every kit component needs, once, around the whole app. `appName` holds at least one character that is not a space. */
export function UIProvider({ appName, children }: { appName: string; children: ReactNode }): JSX.Element {
  if (appName.trim() === '') throw new Error('UIProvider needs an appName');

  const moves = useMoves();
  const { announce, regions } = useAnnouncer();
  // a count, because one screen's Header can mount before the last one's has left
  const [headers, setHeaders] = useState(0);
  const hasHeader = headers > 0;
  const registerHeader = useCallback(() => {
    setHeaders((count) => count + 1);

    return () => setHeaders((count) => count - 1);
  }, []);
  const toaster = useRef<Pick<UI, 'show' | 'dismiss' | 'clear'>>(null);
  const [toastHeight] = useState(createToastHeight);
  const [dialogTurns] = useState(createDialogTurns);
  const toasts = useMemo<Pick<UI, 'show' | 'dismiss' | 'clear' | 'toastHeight'>>(() => ({
    // a request can finish after the app has gone, and then there is nothing to show it on
    show: (toast) => toaster.current?.show(toast) ?? (() => {}),
    dismiss: () => toaster.current?.dismiss(),
    clear: () => toaster.current?.clear(),
    toastHeight,
  }), [toastHeight]);
  const ui = useMemo<UI>(
    () => ({ appName, hasHeader, registerHeader, announce, dialogTurns, ...toasts }),
    [appName, hasHeader, registerHeader, announce, dialogTurns, toasts],
  );

  return (
    <UIContext value={ui}>
      <MotionContext value={moves}>
        <SafeAreaProvider>
          {/* first, so that Tab reaches it before the page */}
          <Toaster ref={toaster} height={toastHeight} />
          {children}
        </SafeAreaProvider>
        {regions}
      </MotionContext>
    </UIContext>
  );
}
