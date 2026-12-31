import { resetDevice } from './device';
import { setInsets } from './mocks';

jest.mock('react-native/Libraries/Utilities/useColorScheme', () => jest.requireActual('./mocks').colorScheme);
jest.mock('react-native/Libraries/Utilities/useWindowDimensions', () => jest.requireActual('./mocks').windowDimensions);
jest.mock('react-native-safe-area-context', () => jest.requireActual('./mocks').safeArea());
jest.mock('react-native/Libraries/Modal/Modal', () => jest.requireActual('./modal'));

process.env.EXPO_ROUTER_IMPORT_MODE = 'sync';

beforeEach(() => {
  resetDevice();
  setInsets({});
});
