import { useRef, type ComponentRef, type JSX } from 'react';
import { Pressable, View, type ViewStyle } from 'react-native';

import { hugRoot, hugTarget, type PressState, shade } from './control';
import { useKeepFocus } from './focus';
import { Drawing } from './Icon';
import { icons } from './icons';
import { useTokens } from './theme';
import type { IconName } from './types';

type SquareProps = {
  component: 'IconButton' | 'DragHandle';
  icon: IconName;
  rest: 'text' | 'muted';
  label: string;
  onPress: () => void;
  id?: string;
  style?: ViewStyle;
};

function Square({ component, icon, rest, label, onPress, id, style }: SquareProps): JSX.Element {
  if (label.trim() === '') throw new Error(`${component} needs a label`);

  const t = useTokens();
  const ref = useRef<ComponentRef<typeof View>>(null);
  useKeepFocus(ref, { id });

  return (
    <View testID={`${component}.root`} style={hugRoot}>
      <Pressable
        ref={ref}
        testID={`${component}.fill`}
        id={id}
        role="button"
        aria-label={label}
        onPress={() => onPress()}
        style={(state: PressState) => ({
          ...hugTarget(t, state),
          alignItems: 'center', justifyContent: 'center',
          backgroundColor: shade(state, ['transparent', t.color.surfaceHover, t.color.surfaceHover]),
          ...style,
        })}
      >
        {(state: PressState) => (
          <Drawing
            testID={`${component}.icon`}
            node={icons[icon]}
            size={t.size.icon}
            colour={t.color[shade(state, [rest, 'text', 'text'])]}
          />
        )}
      </Pressable>
    </View>
  );
}

type IconButtonProps = {
  icon: IconName;
  /** its name for a screen reader, since the icon has no words */
  label: string;
  onPress: () => void;
  /** set on the element, so that focus finds the control again when an update draws it anew */
  id?: string;
};

/** An action shown as one icon, for a meaning the icon always has. It is never disabled: leave out one that cannot run. */
export function IconButton({ icon, label, onPress, id }: IconButtonProps): JSX.Element {
  return <Square component="IconButton" icon={icon} rest="text" label={label} onPress={onPress} id={id} />;
}

type DragHandleProps = {
  /** names the item too: "Move Breakfast" */
  label: string;
  /** the way of moving the item without dragging it, such as a ChoiceDialog */
  onPress: () => void;
  /** a stable one for each item, such as `move-<item id>`, so that a moved item's handle takes the focus back */
  id?: string;
};

// a cursor of the web's, which React Native's types do not know
const grab = { cursor: 'grab' } as unknown as ViewStyle;

/** The grip of an item that can be dragged. It drags nothing itself: the app puts its gesture around it. */
export function DragHandle({ label, onPress, id }: DragHandleProps): JSX.Element {
  return <Square component="DragHandle" icon="grip" rest="muted" label={label} onPress={onPress} id={id} style={grab} />;
}
