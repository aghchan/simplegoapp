import { existsSync, statSync } from 'fs';
import { join } from 'path';

import manifest from '../package.json';

const zones = ['America/Denver', 'Pacific/Auckland'];

/** one sentence for each time zone that the `test` script does not start jest in exactly once */
function checkTestScript(script: string): string[] {
  const starts = script.split(' && ').map((command) => command.match(/^TZ=(\S+) jest\b/)?.[1]);

  return zones.flatMap((zone) => {
    const count = starts.filter((started) => started === zone).length;

    return count === 1 ? [] : [`The test script starts jest ${count} times with TZ=${zone}, in place of once.`];
  });
}

describe('UI7', () => {
  test.each(Object.entries(manifest.exports))('paths: %s', (_, target) => {
    // an entry with conditions names a file for each
    for (const path of typeof target === 'string' ? [target] : Object.values(target)) {
      const file = join(__dirname, '..', path);

      expect(existsSync(file) && statSync(file).isFile()).toBe(true);
    }
  });

  // `require` and the package's own name, so that what resolves the path is what an app has
  test.each([
    ['tokens', () => require('@simplegoapp/kit')],
    ['uiRules', () => require('@simplegoapp/kit/eslint')],
    ['withKit', () => require('@simplegoapp/kit/metro')],
    ['checkInventory', () => require('@simplegoapp/kit/standard-check')],
    ['Gallery', () => require('@simplegoapp/kit/gallery')],
  ])('paths: the one with %s', (name, load) => {
    expect(load()[name]).toBeDefined();
  });

  test('zones', () => {
    expect(checkTestScript(manifest.scripts.test)).toEqual([]);
  });

  test('zones: a script without the second', () => {
    expect(checkTestScript('TZ=America/Denver jest')).toEqual([expect.stringContaining('Pacific/Auckland')]);
  });

  test('zones: the second run not held to the first', () => {
    expect(checkTestScript('TZ=America/Denver jest; TZ=Pacific/Auckland jest DateField.zones')).toEqual([
      expect.stringContaining('Pacific/Auckland'),
    ]);
  });
});
