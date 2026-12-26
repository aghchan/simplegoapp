import { useCallback, useEffect, useMemo, useState, type JSX, type ReactNode } from 'react';
import { AccessibilityInfo } from 'react-native';
import { SafeAreaProvider } from 'react-native-safe-area-context';

import { useAnnouncer } from './Announcer';
import { MotionContext, UIContext, type UI } from './context';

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
  const ui = useMemo<UI>(() => ({ appName, hasHeader, registerHeader, announce }), [appName, hasHeader, registerHeader, announce]);

  return (
    <UIContext value={ui}>
      <MotionContext value={moves}>
        <SafeAreaProvider>{children}</SafeAreaProvider>
        {regions}
      </MotionContext>
    </UIContext>
  );
}
