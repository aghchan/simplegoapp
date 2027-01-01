import { page } from '../src/client/page';
import { Channel, resetBrowser } from './browser';
import { resetDevice } from './device';
import { setAppConfig, setInsets } from './mocks';

jest.mock('react-native-web/dist/exports/useColorScheme', () => jest.requireActual('./mocks').colorScheme);
jest.mock('react-native-web/dist/exports/useWindowDimensions', () => jest.requireActual('./mocks').windowDimensions);
jest.mock('react-native-safe-area-context', () => jest.requireActual('./mocks').safeArea());
jest.mock('expo-constants', () => jest.requireActual('./mocks').constants());

class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}
(globalThis as { ResizeObserver?: unknown }).ResizeObserver = ResizeObserverStub;
(globalThis as { BroadcastChannel?: unknown }).BroadcastChannel = Channel;
process.env.EXPO_ROUTER_IMPORT_MODE = 'sync';

/**
 * A move through the browser's history ends after two turns of jsdom's timers, and the router does not wait for it: a
 * test that moved is not over until then, or the late `popstate` would land in the next one.
 */
const { setTimeout: turn } = window;
const go = window.history.go.bind(window.history);
let moved = false;
window.history.go = (delta) => {
  moved = true;
  go(delta);
};

afterEach(async () => {
  if (!moved) return;
  moved = false;
  for (let turns = 0; turns < 2; turns += 1) await new Promise<void>((resolve) => turn(resolve, 0));
});

beforeEach(() => {
  resetDevice();
  setInsets({});
  setAppConfig({ name: 'Fixture' });
  resetBrowser();
  // jsdom cannot leave its page
  page.assign = jest.fn();
  page.replace = jest.fn();
});
