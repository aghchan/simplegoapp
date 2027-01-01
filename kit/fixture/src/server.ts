import { Platform } from 'react-native';

const url = process.env.EXPO_PUBLIC_API_URL;

/**
 * Whether this build has a server. A phone needs the variable; the web's server is the page's own origin, so a web build
 * has none only when the variable is set and empty, which is how the gallery is served to a phone's browser.
 */
export const hasServer = Platform.OS === 'web' ? url !== '' : Boolean(url);
