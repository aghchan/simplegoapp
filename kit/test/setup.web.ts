import { resetDevice } from './device';
import { setInsets } from './mocks';

jest.mock('react-native-web/dist/exports/useColorScheme', () => jest.requireActual('./mocks').colorScheme);
jest.mock('react-native-web/dist/exports/useWindowDimensions', () => jest.requireActual('./mocks').windowDimensions);
jest.mock('react-native-safe-area-context', () => jest.requireActual('./mocks').safeArea());

class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}
(globalThis as { ResizeObserver?: unknown }).ResizeObserver = ResizeObserverStub;
process.env.EXPO_ROUTER_IMPORT_MODE = 'sync';

beforeEach(() => {
  resetDevice();
  setInsets({});
});
