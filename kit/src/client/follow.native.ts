import { focusManager, onlineManager } from '@tanstack/react-query';
import { addNetworkStateListener, getNetworkStateAsync, type NetworkState } from 'expo-network';
import { AppState } from 'react-native';

/** Tells the query library of the phone's network and of the app coming to the front, until what it returns is called. */
export function followDevice(): () => void {
  let heard = false;
  const read = ({ isConnected }: NetworkState): void => {
    heard = true;
    // a phone that does not say counts as online: a request then finds out
    onlineManager.setOnline(isConnected !== false);
  };
  const network = addNetworkStateListener(read);
  getNetworkStateAsync().then((state) => {
    // a change that came meanwhile is newer
    if (!heard) read(state);
  }, () => {});
  const front = AppState.addEventListener('change', (state) => focusManager.setFocused(state === 'active'));

  return () => {
    heard = true;
    network.remove();
    front.remove();
  };
}
