import {
  useEffect, useImperativeHandle, useLayoutEffect, useMemo, useRef, useState, useSyncExternalStore, type ComponentRef,
  type JSX, type Ref, type RefObject,
} from 'react';
import { Animated, Keyboard, ScrollView, Text, useWindowDimensions, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { useUI, type UI } from './context';
import { leaveFocus } from './focus';
import { Drawing } from './Icon';
import { IconButton } from './IconButton';
import { icons } from './icons';
import { LinkButton } from './LinkButton';
import { overlayPanel } from './overlay';
import { useScrollStop } from './ring';
import { useLayout, useTokens } from './theme';
import type { Toast } from './types';
import { usePresence } from './usePresence';

/**
 * Short reports on an action. `show` draws one, and the function it returns removes that one and no other. A `done`
 * toast with no action leaves by itself, and is dropped while a toast that stays is showing. `dismiss` removes
 * whatever is showing. Both functions stay the same ones for good.
 */
export function useToast(): { show(toast: Toast): () => void; dismiss(): void } {
  const { show, dismiss } = useUI('useToast');

  return useMemo(() => ({ show, dismiss }), [show, dismiss]);
}

export type ToastHeight = UI['toastHeight'] & { set(height: number): void };

/** The height of the toast on screen, 0 with none. It is apart from React's state, so that only what reads it re-renders. */
export function createToastHeight(): ToastHeight {
  let height = 0;
  const listeners = new Set<() => void>();

  return {
    get: () => height,
    set: (next) => {
      height = next;
      listeners.forEach((listener) => listener());
    },
    subscribe: (listener) => {
      listeners.add(listener);

      return () => listeners.delete(listener);
    },
  };
}

/** The room a Screen leaves at its end, so that its last content can be scrolled clear of the toast. */
export function ToastRoom(): JSX.Element | null {
  const { toastHeight } = useUI('Screen');
  const t = useTokens();
  const height = useSyncExternalStore(toastHeight.subscribe, toastHeight.get, toastHeight.get);

  return height === 0 ? null : <View testID="Screen.toastRoom" style={{ height: height + t.space[16] }} />;
}

/** one call of `show`; its `id` tells it from another with the same words */
type Shown = Toast & { id: number; stays: boolean };

/** Draws the one toast there can be. What is showing is this component's state, so nothing else re-renders with it. */
export function Toaster({ ref, height }: { ref: Ref<Pick<UI, 'show' | 'dismiss' | 'clear'>>; height: ToastHeight }): JSX.Element | null {
  const { announce } = useUI('Toast');
  // a new object each time, so that `clear` draws anew when what it clears is already leaving
  const [{ toast }, setDrawn] = useState<{ toast?: Shown }>({});
  const { present, progress } = usePresence(toast !== undefined);
  // what `toast` will be once React has rendered: two calls in one step must know of each other
  const showing = useRef<Shown>(undefined);
  const withdraw = useRef<() => void>(undefined);
  const panel = useRef<ComponentRef<typeof View>>(null);
  const keyboard = useKeyboardHeight();
  // while it leaves it shows what it last showed
  const last = useRef<Shown>(undefined);
  if (toast) last.current = toast;
  // once it has left the screen its words, which can be a person's, are held no longer
  useEffect(() => {
    if (!present) last.current = undefined;
  }, [present]);

  const [{ show, dismiss, clear, remove }] = useState(() => {
    let id = 0;
    /** takes away what is showing, its announced text and its focus, before anything else runs */
    const put = (next: Shown | undefined) => {
      withdraw.current?.();
      leaveFocus(panel.current);
      showing.current = next;
      setDrawn({ toast: next });
    };
    /** whether it was still showing */
    const remove = (shown: Shown): boolean => {
      if (showing.current !== shown) return false;
      put(undefined);

      return true;
    };

    return {
      remove,
      show: ({ message, kind, action }: Toast) => {
        const stays = kind === 'failed' || action !== undefined;
        // the screen already shows what a dropped one says
        if (!stays && showing.current?.stays) return () => {};
        const next: Shown = { message, kind, action, stays, id: id += 1 };
        put(next);

        return () => void remove(next);
      },
      dismiss: () => {
        if (showing.current) put(undefined);
      },
      clear: () => {
        put(undefined);
        last.current = undefined;
      },
    };
  });
  useImperativeHandle(ref, () => ({ show, dismiss, clear }), [show, dismiss, clear]);

  useEffect(() => {
    if (!toast) return undefined;
    const failed = toast.kind === 'failed';
    withdraw.current = announce(failed ? `Error: ${toast.message}` : toast.message, failed);

    return () => {
      withdraw.current?.();
      // the web's holds the announced words
      withdraw.current = undefined;
    };
  }, [toast, announce]);

  if (!present || !last.current) return null;

  return <Panel ref={panel} toast={last.current} progress={progress} keyboard={keyboard} height={height} remove={remove} />;
}

/** the height of the open iOS keyboard, and 0 while it is closed */
function useKeyboardHeight(): number {
  const [height, setHeight] = useState(0);

  useEffect(() => {
    const listeners = [
      Keyboard.addListener('keyboardWillShow', ({ endCoordinates }) => setHeight(endCoordinates.height)),
      Keyboard.addListener('keyboardWillHide', () => setHeight(0)),
    ];

    return () => listeners.forEach((listener) => listener.remove());
  }, []);

  return height;
}

type ContentProps = { toast: Shown; remove: (toast: Shown) => boolean };
type PanelProps = ContentProps & {
  ref: RefObject<ComponentRef<typeof View> | null>;
  progress: Animated.Value;
  keyboard: number;
  height: ToastHeight;
};

/** It is there only while a toast is drawn, so that a pointer that was over one toast is not taken to be over a later one. */
function Panel({ ref, toast, remove, progress, keyboard, height }: PanelProps): JSX.Element {
  const t = useTokens();
  const window = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const [held, setHeld] = useState(false);
  const panel = overlayPanel(t, window.width);

  useLayoutEffect(() => () => height.set(0), [height]);

  return (
    <Animated.View
      ref={ref}
      testID="Toast.panel"
      onLayout={({ nativeEvent }) => height.set(nativeEvent.layout.height)}
      onPointerEnter={() => setHeld(true)}
      onPointerLeave={() => setHeld(false)}
      style={{
        // first in the document and drawn over the page, but under a dialog
        position: 'absolute', zIndex: 1,
        left: (window.width - panel.width) / 2, bottom: (keyboard || insets.bottom) + t.space[16],
        maxHeight: window.height / 2, paddingVertical: t.space[12], paddingHorizontal: t.space[16],
        backgroundColor: t.color.surface, ...panel,
        opacity: progress,
        transform: [{ translateY: progress.interpolate({ inputRange: [0, 1], outputRange: [t.motion.shift, 0] }) }],
      }}
    >
      {/* drawn anew for each toast, so that no press or focus meant for one lands on the action of the next */}
      <Content key={toast.id} toast={toast} remove={remove} held={held} />
    </Animated.View>
  );
}

function Content({ toast, remove, held }: ContentProps & { held: boolean }): JSX.Element {
  const { message, kind, action, stays } = toast;
  const t = useTokens();
  const { wide } = useLayout();
  const scroll = useRef<ComponentRef<typeof ScrollView>>(null);
  const stop = useScrollStop(scroll);
  const left = useRef(t.time.toast);

  useEffect(() => {
    if (stays || held) return undefined;
    const from = performance.now();
    const timer = setTimeout(() => remove(toast), left.current);

    return () => {
      clearTimeout(timer);
      left.current -= performance.now() - from;
    };
  }, [toast, stays, held, remove]);

  const act = () => {
    // removed first, so that what the action shows finds no toast up; and a press while it leaves does nothing
    if (remove(toast)) action?.onPress();
  };
  // in a narrow window an action beside the message would leave it a column of a few words
  const under = action !== undefined && !wide;

  // the parts keep their places in the tree at every width, so that a control that has focus keeps it
  return (
    <View
      testID="Toast.parts"
      style={{ flexDirection: under ? 'column' : 'row', alignItems: under ? 'stretch' : 'center', gap: t.space[8], flexShrink: 1 }}
    >
      <View
        testID="Toast.row"
        style={{
          flexDirection: 'row', alignItems: 'center', gap: t.space[8], flexShrink: 1,
          ...(under ? { flexGrow: 0 } : { flexGrow: 1, flexBasis: 0, alignSelf: 'stretch' }),
        }}
      >
        {kind === 'failed' && (
          <Drawing testID="Toast.icon" node={icons.error} size={t.size.icon} colour={t.color.danger} label="Error" />
        )}
        <ScrollView
          ref={scroll}
          testID="Toast.scroll"
          {...stop}
          // as high as the row, which is what gives way when the panel is at its greatest height
          style={{ flexGrow: 1, flexShrink: 1, flexBasis: 0, alignSelf: 'stretch', ...stop.style }}
          contentContainerStyle={{ flexGrow: 1, justifyContent: 'center' }}
        >
          <Text testID="Toast.message" style={{ ...t.type.body, fontWeight: t.weight.regular, color: t.color.text }}>
            {message}
          </Text>
        </ScrollView>
      </View>
      {stays && (
        <View
          testID="Toast.controls"
          style={{
            flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: t.space[8], flexShrink: under ? 0 : 1,
          }}
        >
          {action && <View testID="Toast.action" style={{ flexShrink: 1 }}><LinkButton label={action.label} onPress={act} /></View>}
          <View testID="Toast.dismiss"><IconButton icon="close" label="Dismiss" onPress={() => void remove(toast)} /></View>
        </View>
      )}
    </View>
  );
}
