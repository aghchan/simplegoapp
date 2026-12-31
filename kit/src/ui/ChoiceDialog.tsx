import {
  useContext, useEffect, useLayoutEffect, useRef, useState, type ComponentRef, type JSX, type RefObject,
} from 'react';
import { Platform, Pressable, Text, View, type PressableProps, type ScrollView, type ViewProps } from 'react-native';

import { BaseButton } from './Button';
import { DialogContext } from './context';
import { type PressState, shade } from './control';
import { Dialog, scrollToShow, useWhileLive } from './Dialog';
import { focusControl } from './focus';
import { Drawing } from './Icon';
import { icons } from './icons';
import { assertUnique, useOptionKeys } from './options';
import { rowRing } from './ring';
import { useTokens } from './theme';
import type { Option } from './types';

type HostView = ComponentRef<typeof View>;

const web = Platform.OS === 'web';

type ChoiceDialogProps = {
  open: boolean;
  title: string;
  /** at most 50, each `value` once; past that a design uses a picker screen */
  options: Option[];
  /** the chosen option's, or null; one that is no option's marks none */
  value: string | null;
  /** called before `onClose` */
  onChoose: (value: string) => void;
  /** close it: after a choice too */
  onClose: () => void;
};

/** A list to choose one from: what a `Select` opens, and by itself a way to move an item without dragging it. */
export function ChoiceDialog({ open, title, options, value, onChoose, onClose }: ChoiceDialogProps): JSX.Element {
  assertUnique('ChoiceDialog', options);

  const body = useRef<ComponentRef<typeof ScrollView>>(null);
  const stop = useRef<HostView>(null);
  const cancel = useRef<HostView>(null);
  // the option an arrow key went to; until one has, the list's Tab stop is the chosen option, else the first
  const [moved, setMoved] = useState<string>();
  const [wasOpen, setWasOpen] = useState(open);
  if (wasOpen !== open) {
    setWasOpen(open);
    setMoved(undefined);
  }
  const placeOf = (wanted: string | null | undefined) => options.findIndex((option) => option.value === wanted);
  const stopIndex = [placeOf(moved), placeOf(value), 0].find((index) => index >= 0)!;

  // after the Dialog's own effects, which note where focus came from
  useLayoutEffect(() => {
    if (open) focusControl(stop.current ?? cancel.current);
  }, [open]);
  // once the option can take focus: only the Tab stop can
  useLayoutEffect(() => {
    if (moved !== undefined) focusControl(stop.current);
  }, [moved]);

  return (
    <Dialog
      open={open}
      title={title}
      onDismiss={() => onClose()}
      body={{ ref: body, tabStop: false }}
      buttons={<Cancel ref={cancel} onPress={onClose} />}
    >
      <Choices
        body={body}
        stop={stop}
        title={title}
        options={options}
        value={value}
        stopIndex={stopIndex}
        onMove={setMoved}
        onChoose={(chosen) => {
          onChoose(chosen);
          onClose();
        }}
      />
    </Dialog>
  );
}

function Cancel({ ref, onPress }: { ref: RefObject<HostView | null>; onPress: () => void }): JSX.Element {
  const whileLive = useWhileLive();

  return <BaseButton ref={ref} label="Cancel" variant="secondary" onPress={whileLive(() => onPress())} />;
}

type ChoicesProps = {
  body: RefObject<ComponentRef<typeof ScrollView> | null>;
  /** where the option that is the Tab stop is put */
  stop: RefObject<HostView | null>;
  title: string;
  options: Option[];
  value: string | null;
  stopIndex: number;
  onMove: (value: string) => void;
  onChoose: (value: string) => void;
};

function Choices({ body, stop, title, options, value, stopIndex, onMove, onChoose }: ChoicesProps): JSX.Element {
  const t = useTokens();
  const whileLive = useWhileLive();
  const live = useContext(DialogContext);
  const content = useRef<HostView>(null);
  // here and not beside `open`, because on iOS an open dialog can have to wait before its list is there
  useEffect(() => {
    if (live) scrollToShow(body.current, content.current, stop.current);
  }, [live, body, stop]);
  const last = options.length - 1;
  // React Native's types do not know the role
  const semantics = web ? { role: 'listbox', 'aria-label': title } as unknown as ViewProps : {};
  const moveTo = (index: number) => whileLive(() => onMove(options[Math.max(0, Math.min(last, index))].value));

  if (options.length === 0) {
    return (
      <Text testID="ChoiceDialog.empty" style={{ ...t.type.body, fontWeight: t.weight.regular, color: t.color.text }}>
        Nothing to choose.
      </Text>
    );
  }

  return (
    <View ref={content} testID="ChoiceDialog.list" {...semantics}>
      {options.map((option, index) => (
        <Choice
          key={option.value}
          ref={index === stopIndex ? stop : undefined}
          label={option.label}
          chosen={option.value === value}
          isStop={index === stopIndex}
          moves={{ ArrowDown: moveTo(index + 1), ArrowUp: moveTo(index - 1), Home: moveTo(0), End: moveTo(last) }}
          onChoose={whileLive(() => onChoose(option.value))}
        />
      ))}
    </View>
  );
}

type ChoiceProps = {
  ref?: RefObject<HostView | null>;
  label: string;
  chosen: boolean;
  isStop: boolean;
  moves: Record<string, () => void>;
  onChoose: () => void;
};

function Choice({ ref, label, chosen, isStop, moves, onChoose }: ChoiceProps): JSX.Element {
  const t = useTokens();
  const keys = useOptionKeys({ choose: onChoose, moves });
  // An option that is not the Tab stop takes no focus at all: with -1, Modal's focus trap would put focus on the first
  // option when Tab leaves "Cancel", and not on the one that last had it.
  const semantics = web
    ? { role: 'option', tabIndex: isStop ? 0 : null } as unknown as PressableProps
    : { role: 'button' as const, 'aria-label': label };

  return (
    <Pressable
      ref={ref}
      testID="ChoiceDialog.option"
      {...semantics}
      {...keys}
      aria-selected={chosen}
      onPress={() => onChoose()}
      style={(state: PressState) => ({
        flexDirection: 'row', alignItems: 'center', gap: t.space[8], minHeight: t.size.target,
        paddingVertical: t.space[8], paddingHorizontal: t.space[12],
        backgroundColor: t.color[shade(state, ['bg', 'surfaceHover', 'surfaceHover'])],
        ...(state.focused && rowRing(t)),
      })}
    >
      <Text
        testID="ChoiceDialog.label"
        style={{
          ...t.type.body, flexGrow: 1, flexShrink: 1, minWidth: 0,
          fontWeight: chosen ? t.weight.strong : t.weight.regular, color: t.color.text,
        }}
      >
        {label}
      </Text>
      {/* there on every option, so that choosing one never wraps its label anew */}
      <View testID="ChoiceDialog.mark" style={{ width: t.size.icon }}>
        {chosen && <Drawing node={icons.check} size={t.size.icon} colour={t.color.text} />}
      </View>
    </Pressable>
  );
}
