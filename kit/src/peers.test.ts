import { readFileSync, readdirSync } from 'fs';
import { join, relative } from 'path';

import bundled from 'expo/bundledNativeModules.json';

import expoGo from '../expo-go.json';
import manifest from '../package.json';
import { checkDependencies, checkImports, checkPeers, checkPins } from '../test/peers';

const kit = join(__dirname, '..');
const document = readFileSync(join(kit, 'UI_STANDARD.md'), 'utf8');

function sources(directory: string): Record<string, string> {
  return Object.fromEntries(
    readdirSync(directory, { recursive: true, withFileTypes: true })
      .filter((entry) => entry.isFile() && /\.[jt]sx?$/.test(entry.name))
      .map((entry) => join(entry.parentPath, entry.name))
      .map((path) => [relative(kit, path), readFileSync(path, 'utf8')]),
  );
}

describe('UI5', () => {
  test('K27 the two dependencies', () => {
    expect(checkDependencies(manifest)).toEqual([]);
  });

  test('K27 a third dependency', () => {
    const { 'openapi-fetch': _, ...left } = manifest.dependencies;

    expect(checkDependencies({ dependencies: { ...manifest.dependencies, lodash: '4.17.21' } })).toEqual([
      expect.stringContaining('`lodash`'),
    ]);
    expect(checkDependencies({ dependencies: left })).toEqual([expect.stringContaining('`openapi-fetch`')]);
  });

  test('peers equal the document', () => {
    expect(checkPeers(manifest, document, expoGo)).toEqual([]);
  });

  test('a peer and a row that differ', () => {
    const { expo, ...peers } = manifest.peerDependencies;

    expect(checkPeers({ peerDependencies: peers }, document, expoGo)).toEqual([expect.stringContaining('`expo`')]);
    expect(checkPeers({ peerDependencies: { ...peers, expo: `${expo}0` } }, document, expoGo)).toEqual([
      expect.stringContaining('`expo`'),
    ]);
    expect(checkPeers({ peerDependencies: { ...peers, expo, 'expo-font': '~58.0.0' } }, document, expoGo)).toEqual([
      expect.stringContaining('`expo-font`'),
    ]);
    expect(checkPeers(manifest, '# Nothing', expoGo)).toEqual(['no Peer packages table']);
  });

  test('K27 a peer Expo Go lacks', () => {
    const added = { peerDependencies: { ...manifest.peerDependencies, 'lottie-ios': '~4.5.0' } };
    const row = '\n| `expo` | `~58.1.5` |';
    expect(document.split(row)).toHaveLength(2);

    expect(checkPeers(added, document.replace(row, `${row}\n| \`lottie-ios\` | \`~4.5.0\` |`), expoGo)).toEqual([
      expect.stringMatching(/`lottie-ios`.*Expo Go/),
    ]);
  });

  test('imports are peers', () => {
    const files = sources(join(kit, 'src'));

    expect(Object.keys(files)).toContain('src/ui/tokens.ts');
    expect(checkImports(files, manifest)).toEqual([]);
  });

  test('a dev-only import', () => {
    const text = "import { openURL } from 'expo-linking';";

    expect(checkImports({ 'src/ui/Clock.tsx': text }, manifest)).toEqual([expect.stringMatching(/src\/ui\/Clock\.tsx.*`expo-linking`/)]);
    expect(checkImports({ 'src/ui/Clock.test.tsx': text }, manifest)).toEqual([]);
  });

  test.each(["import { useQuery } from '@tanstack/react-query';", "import createClient from 'openapi-fetch';"])(
    'K27 an import of a dependency: %s',
    (text) => {
      expect(checkImports({ 'src/client/query.ts': text }, manifest)).toEqual([]);
    },
  );

  test.each([
    ["import '@scope/name/deep';", '@scope/name'],
    ["import type { A } from '@scope/name';", '@scope/name'],
    ["import {\n  a,\n  b,\n} from 'name/deep/path';", 'name'],
    ["export { a } from 'name';", 'name'],
    ["export * from 'name';", 'name'],
    ["const load = () => import('name');", 'name'],
    ["const a = <Text>Couldn't</Text>;\nconst b = require('name');", 'name'],
  ])('the form %j', (text, name) => {
    expect(checkImports({ 'src/ui/Clock.tsx': text }, manifest)).toEqual([expect.stringContaining(`\`${name}\``)]);
  });

  test('imports of the kit itself, and of a peer by path', () => {
    const text = "import { tokens } from './tokens';\nimport '../markdown';\nimport { useFocusEffect } from 'expo-router/build/exports';";

    expect(checkImports({ 'src/ui/Clock.tsx': text }, manifest)).toEqual([]);
  });
});

describe('UI6', () => {
  test('pins', () => {
    expect(checkPins(manifest, bundled)).toEqual([]);
  });

  test('a moved pin', () => {
    const moved = { devDependencies: { ...manifest.devDependencies, 'react-native-reanimated': '4.9.0' } };

    expect(checkPins(moved, bundled)).toEqual([expect.stringMatching(/`react-native-reanimated`.*4\.9\.0/)]);
  });
});
