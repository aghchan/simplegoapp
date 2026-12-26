import { useCallback, useRef, type ComponentRef } from 'react';
import { View, type ViewStyle } from 'react-native';

import type { Announcer, UI } from './context';

// `display: none` would take the regions out of the accessibility tree
const hidden: ViewStyle = { position: 'absolute', top: 0, left: 0, right: 0, opacity: 0, pointerEvents: 'none' };

/** The regions are there before any text, because a region that arrives holding its text is often not read. */
export function useAnnouncer(): Announcer {
  const status = useRef<ComponentRef<typeof View>>(null);
  const alert = useRef<ComponentRef<typeof View>>(null);

  const announce = useCallback<UI['announce']>((text, urgent) => {
    const region = (urgent ? alert : status).current as unknown as HTMLElement | null;
    const node = document.createTextNode(text);
    // emptied first, so that a repeated text is a change and is read again
    region?.replaceChildren();
    region?.append(node);

    // a later text has already taken this node out, and then this does nothing
    return () => node.remove();
  }, []);

  return {
    announce,
    regions: (
      <>
        <View ref={status} role="status" testID="Announcer.status" style={hidden} />
        <View ref={alert} role="alert" testID="Announcer.alert" style={hidden} />
      </>
    ),
  };
}
