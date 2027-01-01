import type { ComponentRef, RefObject } from 'react';
import type { Text, View } from 'react-native';

type HostView = ComponentRef<typeof View>;

// iOS places VoiceOver's focus itself; what the kit asks of it, Screen asks

export function claimScreen(_: { root: HostView; title: ComponentRef<typeof Text> }): () => void {
  return () => {};
}

export function focusTitle(): void {}

export function focusById(_: string | undefined): void {}

export function focusOpener(_: Element | null): void {}

export function leaveFocus(_: HostView | null): void {}

export function focusControl(_: HostView | null): void {}

export function useReturnFocus(_: boolean): void {}

export function useKeepFocus(_: RefObject<HostView | null>, __: { id?: string; disabled?: boolean } = {}): void {}
