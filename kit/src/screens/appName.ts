import Constants from 'expo-constants';

/** `name` in the app's `app.json`. It is never blank, which `UIProvider` refuses: the screen for an error must not throw. */
export const appName = (): string => Constants.expoConfig?.name?.trim() || 'App';
