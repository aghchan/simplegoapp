import { Screen, Text } from '@simplegoapp/kit';
import type { JSX } from 'react';

/** The web's screen. Its text is the marker `check-bundles.mjs` looks for: in the web export, and not in the iPhone's. */
export default function WebOnly(): JSX.Element {
  return <Screen title="Web only screen"><Text>sga-fixture-web-only-7d1c</Text></Screen>;
}
