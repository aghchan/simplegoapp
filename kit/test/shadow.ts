import { Platform } from 'react-native';

import type { Drawn } from './drawn';

/** the shadow a part has: the web's `boxShadow`, and iOS's four props */
export const shadowOf = (drawn: Drawn, part: string): unknown[] =>
  (Platform.OS === 'web' ? ['boxShadow'] : ['shadowColor', 'shadowOpacity', 'shadowOffset', 'shadowRadius'])
    .map((name) => drawn.style(part, name));

/** the shadow of a dialog and a toast, by the values of the document's `## Tokens` */
export const floating = (scheme: 'light' | 'dark'): unknown[] => (Platform.OS === 'web'
  ? [`0px 8px 24px ${scheme === 'light' ? '#0F11152E' : '#0F111500'}`]
  // iOS's radius is half of the blur that the web would call the same shadow
  : ['#0F1115', scheme === 'light' ? 0.18 : 0, { width: 0, height: 8 }, 12]);
