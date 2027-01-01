import { DateField, Screen } from '@simplegoapp/kit';
import type { JSX } from 'react';

/** A screen that throws as it is drawn, for the run that looks at `ScreenError`: a `DateField` refuses a value that is no day. */
export default function Broken(): JSX.Element {
  return <Screen title="Broken"><DateField label="Day" value="not-a-date" onChange={() => {}} /></Screen>;
}
