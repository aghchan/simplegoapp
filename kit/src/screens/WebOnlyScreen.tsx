import type { JSX } from 'react';

import { Screen, Text } from '../ui';

/** What a phone shows at an address whose screen is the web's alone. `title` is that screen's own. */
export function WebOnlyScreen({ title, back }: { title: string; back: { href: string } }): JSX.Element {
  return (
    // no browser draws it, so the document's title is there for the screen rule alone
    <Screen title={title} documentTitle="Web only" back={back}>
      <Text>This screen is on the web. Open the app in a browser to use it.</Text>
    </Screen>
  );
}
