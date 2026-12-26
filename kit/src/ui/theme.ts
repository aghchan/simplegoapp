import { useColorScheme, useWindowDimensions } from 'react-native';

import { tokens, type Tokens } from './tokens';

/** The tokens of the device's colour scheme; light when the device names none. */
export function useTokens(): Tokens {
  return useColorScheme() === 'dark' ? tokens.dark : tokens.light;
}

/** Whether the window is wide enough for a wide arrangement. */
export function useLayout(): { wide: boolean } {
  const { width } = useWindowDimensions();

  return { wide: width >= useTokens().layout.wide };
}
