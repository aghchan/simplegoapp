import { useContext, useEffect, useLayoutEffect, useRef, type ComponentRef, type JSX, type RefObject } from 'react';
import { Platform, Text, View, type ScrollView } from 'react-native';

import { BaseButton } from './Button';
import { DialogContext, useAnnounced, useUI } from './context';
import { Dialog, scrollToShow, useWhileLive } from './Dialog';
import { focusControl } from './focus';
import { useTokens } from './theme';
import type { Busy } from './types';

type HostView = ComponentRef<typeof View>;

type ConfirmDialogProps = {
  open: boolean;
  title: string;
  message?: string;
  confirmLabel: string;
  /** for an action that destroys data */
  danger?: boolean;
  /** why the action failed, with no "Error:" before it: set it when the action fails, and clear it on closing */
  error?: string;
  /** the dialog stays open: set `busy`, and then close it or set `error` */
  onConfirm: () => void;
  onCancel: () => void;
} & Busy;

/**
 * A question with "Cancel" and one confirming button, asked before an action that destroys data or cannot be reversed.
 * While `busy` nothing closes it, "Cancel" included, so `busy` is only for a request that has a timeout.
 */
export function ConfirmDialog(props: ConfirmDialogProps): JSX.Element {
  const { open, title, message, confirmLabel, danger = false, error, onConfirm, onCancel } = props;
  const busyLabel = props.busy ? props.busyLabel : undefined;
  const busy = props.busy === true;
  const body = useRef<ComponentRef<typeof ScrollView>>(null);
  const cancel = useRef<HostView>(null);

  // after the Dialog's own effects, which note where focus came from
  useLayoutEffect(() => {
    if (open) focusControl(cancel.current);
  }, [open]);

  return (
    <Dialog
      open={open}
      title={title}
      onDismiss={() => {
        if (!busy) onCancel();
      }}
      body={{ ref: body }}
      buttons={(
        <Buttons
          cancel={cancel}
          label={busyLabel ?? confirmLabel}
          danger={danger}
          busy={busy}
          onConfirm={onConfirm}
          onCancel={onCancel}
        />
      )}
    >
      {/* empty while busy, so that a second failure with the same words is a change and is announced */}
      <Question body={body} message={message} error={error && !busy ? `Error: ${error}` : undefined} />
    </Dialog>
  );
}

type ButtonsProps = {
  cancel: RefObject<HostView | null>;
  label: string;
  danger: boolean;
  busy: boolean;
  onConfirm: () => void;
  onCancel: () => void;
};

function Buttons({ cancel, label, danger, busy, onConfirm, onCancel }: ButtonsProps): JSX.Element {
  const whileLive = useWhileLive();

  return (
    <>
      <BaseButton ref={cancel} label="Cancel" variant="secondary" inert={busy} onPress={whileLive(() => onCancel())} />
      <BaseButton
        label={label}
        variant={danger ? 'danger' : 'primary'}
        inert={busy}
        busy={busy}
        onPress={whileLive(() => onConfirm())}
      />
    </>
  );
}

/** On iOS, reads a message that changes while the dialog is open: not the one it opens with, and not one that goes away. */
function useChangedMessage(message = ''): void {
  const { announce } = useUI('ConfirmDialog');
  const open = useContext(DialogContext) === true;
  // undefined until the dialog has opened, and again once it leaves
  const last = useRef<string>(undefined);

  useEffect(() => {
    const before = last.current;
    last.current = open ? message : undefined;
    // on the web the message is in a region of its own
    if (Platform.OS === 'web' || !open || before === undefined) return;
    if (message && message !== before) announce(message, false);
  }, [announce, open, message]);
}

type QuestionProps = { body: RefObject<ComponentRef<typeof ScrollView> | null>; message?: string; error?: string };

function Question({ body, message, error }: QuestionProps): JSX.Element {
  const t = useTokens();
  const content = useRef<HostView>(null);
  const line = useRef<HostView>(null);
  // before the error's, so that the error is what a listener is left with when both change
  useChangedMessage(message);
  // on the web the line is a region of its own
  useAnnounced(Platform.OS === 'web' ? undefined : error, true);
  useEffect(() => {
    if (error) scrollToShow(body.current, content.current, line.current);
  }, [error, body]);

  return (
    <View ref={content}>
      {/* Both regions are there before any text, because one that arrives holding its text is often not read. They are
          views, since iOS gives an empty text the height of a line. */}
      <View testID="ConfirmDialog.status" role={Platform.OS === 'web' ? 'status' : undefined}>
        {message ? (
          <Text testID="ConfirmDialog.message" style={{ ...t.type.body, fontWeight: t.weight.regular, color: t.color.text }}>
            {message}
          </Text>
        ) : null}
      </View>
      <View ref={line} testID="ConfirmDialog.error" role="alert" style={error && message ? { marginTop: t.space[16] } : {}}>
        {error ? (
          <Text
            testID="ConfirmDialog.errorText"
            style={{ ...t.type.caption, fontWeight: t.weight.regular, color: t.color.danger }}
          >
            {error}
          </Text>
        ) : null}
      </View>
    </View>
  );
}
