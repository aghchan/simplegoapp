import type { Route } from '../../test/routes';

// what the fixture's files import, as this test run already holds it: a second copy of any would share nothing with the first
const shared = ['@simplegoapp/kit', '@simplegoapp/kit/gallery', 'expo-router', 'react', 'react-native'].map((name) => [name, jest.requireActual(name)] as const);

/**
 * The fixture's route files, loaded as an app's start loads them: its client is made anew, over what the keychain
 * holds and with the `EXPO_PUBLIC_API_URL` of that moment. The kit under them is the one the test's helpers use.
 */
export function startFixture(): Record<string, Route> {
  let routes: Record<string, Route> = {};
  shared.forEach(([name, loaded]) => jest.doMock(name, () => loaded));
  jest.isolateModules(() => {
    routes = {
      _layout: require('../src/app/_layout'),
      index: require('../src/app/index'),
      account: require('../src/app/account'),
      signin: require('../src/app/signin'),
      gallery: require('../src/app/gallery'),
      'long-list': require('../src/app/long-list'),
      broken: require('../src/app/broken'),
      'web-only': require('../src/app/web-only'),
      '+not-found': require('../src/app/+not-found'),
    };
  });
  shared.forEach(([name]) => jest.dontMock(name));

  return routes;
}
