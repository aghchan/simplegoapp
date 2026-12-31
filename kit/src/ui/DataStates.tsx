import type { JSX } from 'react';
import { Text, View } from 'react-native';

import { Stack } from './arrange';
import { Button } from './Button';
import { useAnnounced } from './context';
import { Drawing } from './Icon';
import { icons } from './icons';
import { useTokens } from './theme';
import type { Action } from './types';

function Message({ part, tone, children }: { part: string; tone: 'text' | 'muted'; children: string }): JSX.Element {
  const t = useTokens();

  return <Text testID={part} style={{ ...t.type.body, fontWeight: t.weight.regular, color: t.color[tone] }}>{children}</Text>;
}

/** What a data screen shows when there is nothing yet, with the way to a first one. */
export function EmptyState({ message, action }: { message: string; action?: Action }): JSX.Element {
  return (
    <Stack>
      <Message part="EmptyState.message" tone="muted">{message}</Message>
      {action && <Button label={action.label} onPress={action.onPress} />}
    </Stack>
  );
}

type ErrorStateProps = {
  message: string;
  action: Action;
  /** the `id` of the action's button, so that focus passes to a `Button` with the same one that takes its place */
  actionId?: string;
};

/** What a data screen shows when it could not load, announced at once. Its `action` is "Try again", or a way back. */
export function ErrorState({ message, action, actionId }: ErrorStateProps): JSX.Element {
  const t = useTokens();
  useAnnounced(message, true);

  return (
    <Stack>
      <Drawing testID="ErrorState.icon" node={icons.error} size={t.size.icon} colour={t.color.danger} />
      <Message part="ErrorState.message" tone="text">{message}</Message>
      <Button label={action.label} onPress={action.onPress} id={actionId} />
    </Stack>
  );
}

const fewest = 1;
const most = 10;

/** What a data screen shows while it loads: `label` says what is on its way, and `rows`, 1 to 10, stand in for it. */
export function LoadingState({ label, rows = 3 }: { label: string; rows?: number }): JSX.Element {
  const t = useTokens();
  const shown = Math.min(most, Math.max(fewest, rows));
  useAnnounced(label, false);

  return (
    <Stack>
      <Message part="LoadingState.label" tone="muted">{label}</Message>
      <Stack gap={8}>
        {Array.from({ length: shown }, (_, index) => (
          <View
            key={index}
            testID="LoadingState.block"
            style={{ height: t.size.target, borderRadius: t.radius, backgroundColor: t.color.surfaceHover }}
          />
        ))}
      </Stack>
    </Stack>
  );
}
