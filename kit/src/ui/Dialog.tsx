import {
  useCallback, useContext, useId, useLayoutEffect, useRef, type ComponentRef, type JSX, type ReactNode, type RefObject,
} from 'react';
import {
  Animated, Keyboard, Modal, Pressable, ScrollView, Text, useWindowDimensions, View, type PressableProps, type ViewStyle,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { Row } from './arrange';
import { DialogContext } from './context';
import { overlayShadow } from './drag';
import { useReturnFocus } from './focus';
import { useScrollStop } from './ring';
import { useTokens } from './theme';
import { usePresence } from './usePresence';

type HostView = ComponentRef<typeof View>;
type Body = ComponentRef<typeof ScrollView>;

type DialogProps = {
  open: boolean;
  title: string;
  /** Escape, a press on the scrim, and iOS's request to close; never called while the dialog leaves */
  onDismiss: () => void;
  /** drawn in a Row, outside the scrolling body */
  buttons: ReactNode;
  body?: {
    ref?: RefObject<Body | null>;
    /** whether it is a Tab stop while it overflows; false for one that moving focus through its options scrolls */
    tabStop?: boolean;
    /** false for a body that takes the panel's inner width, from border to border */
    padded?: boolean;
  };
  children: ReactNode;
};

const whole: ViewStyle = { position: 'absolute', top: 0, right: 0, bottom: 0, left: 0, cursor: 'auto' };

// A Pressable is a Tab stop unless it is told otherwise, and with -1 Modal's focus trap would still put focus on it.
const unfocusable = { tabIndex: null } as unknown as PressableProps;

/** Every dialog of the kit's: a title, a body that scrolls when it must, and buttons that stay in view. */
export function Dialog({ open, title, onDismiss, buttons, body, children }: DialogProps): JSX.Element {
  const t = useTokens();
  const { width, height } = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const { present, live, progress } = usePresence(open);
  const titleId = useId();
  const ownRef = useRef<Body>(null);
  const bodyRef = body?.ref ?? ownRef;
  const stop = useScrollStop(bodyRef, body?.tabStop ?? true);
  // A caller empties its state in the step that closes the dialog, so while it leaves it shows what it last showed.
  const shown = useRef({ title, buttons, children });
  if (open) shown.current = { title, buttons, children };

  // before the dismissal, which on the web takes the focus away from a text field
  useReturnFocus(present);
  useLayoutEffect(() => {
    if (open) Keyboard.dismiss();
  }, [open]);

  if (!present) return <></>;

  const dismiss = () => {
    if (live) onDismiss();
  };

  return (
    <Modal
      visible
      transparent
      animationType="none"
      // iOS takes portrait alone when it is not told, and would turn a phone that is held sideways
      supportedOrientations={['portrait', 'landscape']}
      onRequestClose={dismiss}
      aria-labelledby={titleId}
    >
      <DialogContext value={live}>
        <Animated.View testID="Dialog.root" style={{ flex: 1, opacity: progress }}>
          <Pressable
            testID="Dialog.scrim"
            accessible={false}
            {...unfocusable}
            onPress={dismiss}
            style={{ ...whole, backgroundColor: t.color.scrim }}
          />
          <View
            testID="Dialog.space"
            // a press beside the panel is the scrim's
            pointerEvents="box-none"
            style={{
              flex: 1, alignItems: 'center', justifyContent: 'center', paddingTop: insets.top, paddingBottom: insets.bottom,
            }}
          >
            <View
              testID="Dialog.panel"
              style={{
                width: Math.min(width - 2 * t.space[16], t.layout.overlayMax),
                maxHeight: height - insets.top - insets.bottom - 2 * t.space[24],
                padding: t.space[24], backgroundColor: t.color.bg, borderRadius: t.radius,
                borderWidth: t.line.border, borderStyle: 'solid', borderColor: t.color.border, ...overlayShadow(t),
              }}
            >
              <Text
                testID="Dialog.title"
                id={titleId}
                role="heading"
                aria-level={2}
                style={{ ...t.type.title, fontWeight: t.weight.strong, color: t.color.text, marginBottom: t.space[16] }}
              >
                {shown.current.title}
              </Text>
              <ScrollView
                ref={bodyRef}
                testID="Dialog.body"
                {...stop}
                // as high as what it holds, until the panel is at its greatest height
                style={{
                  flexGrow: 0, flexShrink: 1, ...(body?.padded === false && { marginHorizontal: -t.space[24] }), ...stop.style,
                }}
              >
                {shown.current.children}
              </ScrollView>
              <View testID="Dialog.buttons" style={{ marginTop: t.space[24] }}>
                <Row gap={t.space[8]}>{shown.current.buttons}</Row>
              </View>
            </View>
          </View>
        </Animated.View>
      </DialogContext>
    </Modal>
  );
}

/** Inside a Dialog: wraps a handler so that it does nothing while the dialog leaves, and what it does is done once. */
export function useWhileLive(): <A extends unknown[]>(handler: (...args: A) => void) => (...args: A) => void {
  const live = useContext(DialogContext) === true;

  return useCallback((handler) => (...args) => {
    if (live) handler(...args);
  }, [live]);
}

/**
 * Scrolls a dialog's body, at once, so that a part of it is in view: its end at the body's end, or its start at the
 * body's start when it is the taller. `content` is the one view the body holds.
 */
export function scrollToShow(body: Body | null, content: HostView | null, part: HostView | null): void {
  if (!body || !content) return;

  part?.measureLayout(content, (_x, top, _width, height) => {
    (body as unknown as HostView).measureInWindow((_left, _top, _across, room) => {
      // iOS would scroll past either end
      body.scrollTo({ y: Math.max(0, Math.min(top, top + height - room)), animated: false });
    });
  });
}
