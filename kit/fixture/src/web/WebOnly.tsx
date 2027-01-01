import { Text, WebOnlyScreen } from '@simplegoapp/kit';
import type { JSX } from 'react';

/** What a phone shows at the address. Its own marker shows `check-bundles.mjs` that a string can be found in the iPhone's bundle. */
export default function WebOnly(): JSX.Element {
  return (
    <>
      <WebOnlyScreen title="Web only screen" back={{ href: '/' }} />
      <Text>sga-fixture-plain-4b9e</Text>
    </>
  );
}
