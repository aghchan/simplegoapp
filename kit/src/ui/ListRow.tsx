import { Link } from 'expo-router';
import { useRef, type ComponentRef, type JSX } from 'react';
import { Pressable, Text, View, type PressableProps } from 'react-native';

import { assertAppPath } from './appPath';
import { type PressState, shade } from './control';
import { useKeepFocus } from './focus';
import { Drawing } from './Icon';
import { icons } from './icons';
import { rowRing } from './ring';
import { useTokens } from './theme';

type RowWords = { title: string; detail?: string };

/** What a row looks like. The router's Link hands its own props to its child, and they go on to the Pressable. */
function RowFace(
  { title, detail, leads = false, ...rest }: RowWords & { leads?: boolean } & Omit<PressableProps, 'children' | 'style'>,
): JSX.Element {
  const t = useTokens();
  const ref = useRef<ComponentRef<typeof View>>(null);
  useKeepFocus(ref);

  return (
    <Pressable
      {...rest}
      ref={ref}
      testID="ListRow.fill"
      style={(state: PressState) => ({
        flexDirection: 'row', alignItems: 'center', gap: t.space[8], minHeight: t.size.target,
        paddingVertical: t.space[8], paddingHorizontal: t.space[12],
        borderBottomWidth: t.line.border, borderStyle: 'solid', borderBottomColor: t.color.border,
        backgroundColor: t.color[shade(state, ['bg', 'surfaceHover', 'surfaceHover'])],
        ...(state.focused && rowRing(t)),
      })}
    >
      <View testID="ListRow.words" style={{ flexGrow: 1, flexShrink: 1, minWidth: 0 }}>
        <Text testID="ListRow.title" style={{ ...t.type.body, fontWeight: t.weight.regular, color: t.color.text }}>{title}</Text>
        {detail ? (
          <Text testID="ListRow.detail" style={{ ...t.type.caption, fontWeight: t.weight.regular, color: t.color.muted }}>
            {detail}
          </Text>
        ) : null}
      </View>
      {leads && <Drawing testID="ListRow.icon" node={icons.chevronRight} size={t.size.icon} colour={t.color.muted} />}
    </Pressable>
  );
}

/**
 * A row that leads somewhere: a link with `href`, which is a path inside the app and throws when it is not, or a button
 * with `onPress`.
 */
export function ListRow(props: RowWords & ({ href: string } | { onPress: () => void })): JSX.Element {
  const { title, detail } = props;
  if ('onPress' in props) {
    const { onPress } = props;

    return <RowFace title={title} detail={detail} role="button" onPress={() => onPress()} />;
  }
  assertAppPath('ListRow', props.href);

  return <Link href={props.href} asChild><RowFace title={title} detail={detail} leads /></Link>;
}
