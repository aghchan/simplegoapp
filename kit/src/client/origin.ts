import { Platform } from 'react-native';

/** Where the server is. The web's calls go to the page's own origin, so it is empty there. */
export function apiOrigin(serverUrl: string): string {
  if (Platform.OS === 'web') return '';

  const [, scheme] = /^(https?):\/\/(?:[a-z0-9.-]+|\[[0-9a-f:.]+\])(?::\d+)?$/i.exec(serverUrl) ?? [];
  // a developer's own machine has no certificate
  const allowed = scheme?.toLowerCase() === 'https' || (scheme !== undefined && __DEV__);
  if (!allowed) throw new Error('createClient: serverUrl must be an https origin');

  return serverUrl;
}
