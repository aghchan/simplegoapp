import { createRef, useState, type ComponentRef, type JSX, type RefObject } from 'react';
import { Platform, Pressable, Text, View, type PressableProps } from 'react-native';

import { type PressState, shade } from './control';
import { focusControl, useKeepFocus } from './focus';
import { assertUnique, useOptionKeys } from './options';
import { controlRing } from './ring';
import { useTokens } from './theme';
import type { Option } from './types';

type HostView = ComponentRef<typeof View>;

const fewest = 2;
const most = 4;
const web = Platform.OS === 'web';

type SegmentedControlProps = {
  /** Names the group on the web alone, and is not drawn: where the options do not explain themselves, put a Heading above. */
  label: string;
  /** the chosen option's */
  value: string;
  /** 2 to 4, each `value` once; at four, a label is one short word */
  options: Option[];
  onChange: (value: string) => void;
};

/** One choice of a few that are all in view, for switching a view or a filter. */
export function SegmentedControl({ label, value, options, onChange }: SegmentedControlProps): JSX.Element {
  if (options.length < fewest || options.length > most) throw new Error('SegmentedControl takes 2 to 4 options');
  assertUnique('SegmentedControl', options);
  if (!options.some((option) => option.value === value)) throw new Error('SegmentedControl: value is not an option');

  const t = useTokens();
  const [segments] = useState(() => Array.from({ length: most }, () => createRef<HostView>()));
  const moveTo = (index: number) => () => {
    const next = (index + options.length) % options.length;
    focusControl(segments[next].current);
    onChange(options[next].value);
  };

  return (
    <View
      testID="SegmentedControl.track"
      {...(web && { role: 'radiogroup', 'aria-label': label })}
      style={{ flexDirection: 'row', borderRadius: t.radius, backgroundColor: t.color.surface }}
    >
      {options.map((option, index) => {
        const [before, after] = [moveTo(index - 1), moveTo(index + 1)];

        return (
          <Segment
            key={option.value}
            ref={segments[index]}
            label={option.label}
            chosen={option.value === value}
            moves={{ ArrowLeft: before, ArrowUp: before, ArrowRight: after, ArrowDown: after }}
            onChoose={() => onChange(option.value)}
          />
        );
      })}
    </View>
  );
}

type SegmentProps = {
  ref: RefObject<HostView | null>;
  label: string;
  chosen: boolean;
  moves: Record<string, () => void>;
  onChoose: () => void;
};

function Segment({ ref, label, chosen, moves, onChoose }: SegmentProps): JSX.Element {
  const t = useTokens();
  const keys = useOptionKeys({ choose: onChoose, moves });
  useKeepFocus(ref);
  const semantics: PressableProps = web
    ? { role: 'radio', 'aria-checked': chosen, tabIndex: chosen ? 0 : -1 }
    // iOS has no radio button of its own, and says "selected" of any control
    : { role: 'button', 'aria-label': label, 'aria-selected': chosen };

  return (
    <Pressable
      ref={ref}
      testID="SegmentedControl.segment"
      {...semantics}
      {...keys}
      onPress={() => onChoose()}
      style={(state: PressState) => ({
        flexGrow: 1, flexBasis: 0, minWidth: t.size.target, minHeight: t.size.target,
        alignItems: 'center', justifyContent: 'center', padding: t.space[8], borderRadius: t.radius,
        // there on every segment, so that choosing one moves no label, and out of sight on one that is not chosen
        borderWidth: t.line.border, borderStyle: 'solid',
        borderColor: t.color[chosen ? 'border' : shade(state, ['surface', 'surfaceHover', 'surfaceHover'])],
        backgroundColor: chosen ? t.color.bg : shade(state, ['transparent', t.color.surfaceHover, t.color.surfaceHover]),
        // the segment after it would be drawn over its ring
        ...(state.focused && { ...controlRing(t), zIndex: 1 }),
      })}
    >
      <Text
        testID="SegmentedControl.label"
        style={{
          ...t.type.label, fontWeight: chosen ? t.weight.strong : t.weight.regular, color: t.color.text, textAlign: 'center',
          // a word wider than the segment breaks in place of running out of it
          maxWidth: '100%',
        }}
      >
        {label}
      </Text>
    </Pressable>
  );
}
