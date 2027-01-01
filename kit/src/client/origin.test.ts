import { Platform } from 'react-native';

import { apiOrigin } from './origin';

const bundle = globalThis as { __DEV__?: boolean };
const { __DEV__: before } = bundle;

afterEach(() => {
  bundle.__DEV__ = before;
});

const refused = 'createClient: serverUrl must be an https origin';

if (Platform.OS === 'web') {
  test.each(['', 'https://a.example', 'http://a.example/x'])('K1 serverUrl is not used on the web: %j', (serverUrl) => {
    expect(apiOrigin(serverUrl)).toBe('');
  });
} else {
  describe('K1 serverUrl', () => {
    test.each([true, false])('an https origin, with __DEV__ %s', (development) => {
      bundle.__DEV__ = development;

      expect(apiOrigin('https://a.example')).toBe('https://a.example');
      expect(apiOrigin('https://a.example:8443')).toBe('https://a.example:8443');
    });

    test('an http origin', () => {
      bundle.__DEV__ = true;
      expect(apiOrigin('http://192.168.0.2:8081')).toBe('http://192.168.0.2:8081');

      bundle.__DEV__ = false;
      expect(() => apiOrigin('http://a.example')).toThrow(new Error(refused));
    });

    test.each([true, false])('what is no origin, with __DEV__ %s', (development) => {
      bundle.__DEV__ = development;

      const addresses = [
        'https://a.example/', 'https://a.example/x', 'https://a.example?x', 'https://a.example#x', 'https://b@a.example',
        'https://a.example:', 'https://', 'ftp://a.example', 'a.example', '', ' https://a.example', 'https://a.example\n',
      ];
      for (const address of addresses) expect(() => apiOrigin(address)).toThrow(new Error(refused));
    });
  });
}
