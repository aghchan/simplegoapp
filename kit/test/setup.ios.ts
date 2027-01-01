import { resetDevice } from './device';
import { setAppConfig, setInsets } from './mocks';
import { resetPhone } from './phone';

jest.mock('react-native/Libraries/Utilities/useColorScheme', () => jest.requireActual('./mocks').colorScheme);
jest.mock('react-native/Libraries/Utilities/useWindowDimensions', () => jest.requireActual('./mocks').windowDimensions);
jest.mock('react-native-safe-area-context', () => jest.requireActual('./mocks').safeArea());
jest.mock('expo-constants', () => jest.requireActual('./mocks').constants());
jest.mock('react-native/Libraries/Modal/Modal', () => jest.requireActual('./modal'));
jest.mock('react-native/Libraries/AppState/AppState', () => jest.requireActual('./phone').appState);
jest.mock('expo-network', () => jest.requireActual('./phone').network);
jest.mock('expo-secure-store', () => jest.requireActual('./phone').secureStore);
jest.mock('expo-crypto', () => jest.requireActual('./phone').expoCrypto);
jest.mock('expo-web-browser', () => jest.requireActual('./phone').webBrowser);
jest.mock('@react-native-async-storage/async-storage', () => jest.requireActual('./phone').asyncStorage);

process.env.EXPO_ROUTER_IMPORT_MODE = 'sync';

beforeEach(() => {
  resetDevice();
  setInsets({});
  setAppConfig({ name: 'Fixture' });
  resetPhone();
});
