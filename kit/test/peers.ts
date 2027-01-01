import { preProcessFile } from 'typescript';

import { codeSpans, readTable } from '../src/markdown';

type Manifest = {
  dependencies?: Record<string, string>;
  peerDependencies?: Record<string, string>;
  devDependencies?: Record<string, string>;
};

/** the only packages the kit brings itself */
const allowed = ['@tanstack/react-query', 'openapi-fetch'];

/** they never run on a phone, so Expo Go has no say in them */
const offPhone = ['react-dom', 'react-native-web', '@playwright/test'];

/** one sentence for each dependency that is missing or that the kit may not have */
export function checkDependencies(manifest: Manifest): string[] {
  const names = Object.keys(manifest.dependencies ?? {});

  return [
    ...allowed.filter((name) => !names.includes(name)).map((name) => `\`${name}\` is missing from the dependencies.`),
    ...names.filter((name) => !allowed.includes(name)).map((name) => `\`${name}\` is a dependency the kit may not have.`),
  ];
}

/** one sentence for each peer the document states otherwise, and for each that Expo Go does not bundle */
export function checkPeers(manifest: Manifest, markdown: string, expoGo: string[]): string[] {
  const rows = readTable(markdown, 'Peer packages');
  if (!rows) return ['no Peer packages table'];

  const peers = manifest.peerDependencies ?? {};
  const written = rows.map((row) => [row.Package, row.Range].map((cell = '') => codeSpans(cell).join(' ')));
  const documented = written.map(([name]) => name);

  return [
    ...written
      .filter(([name, range]) => peers[name] !== range)
      .map(([name, range]) => `\`${name}\` is written ${range}, and the manifest has ${peers[name] ?? 'no such peer'}.`),
    ...Object.keys(peers)
      .filter((name) => !documented.includes(name))
      .map((name) => `\`${name}\` is a peer with no row.`),
    ...Object.keys(peers)
      .filter((name) => !offPhone.includes(name) && !expoGo.includes(name))
      .map((name) => `\`${name}\` is a peer that Expo Go does not bundle.`),
  ];
}

const packageOf = (specifier: string): string =>
  specifier.split('/').slice(0, specifier.startsWith('@') ? 2 : 1).join('/');

/**
 * one sentence for each package a file imports, by any form, that is neither a peer nor a dependency; a test file may
 * import anything
 */
export function checkImports(files: Record<string, string>, manifest: Manifest): string[] {
  const installed = Object.keys({ ...manifest.peerDependencies, ...manifest.dependencies });

  return Object.entries(files)
    .filter(([path]) => !/\.test\.tsx?$/.test(path))
    .flatMap(([path, source]) =>
      preProcessFile(source, true, true).importedFiles
        .map(({ fileName }) => fileName)
        .filter((specifier) => !specifier.startsWith('.'))
        .map(packageOf)
        .filter((name) => !installed.includes(name))
        .map((name) => `${path} imports \`${name}\`, which is neither a peer nor a dependency.`));
}

/** one sentence for each dev dependency that is not at the version string the SDK names for it */
export function checkPins(manifest: Manifest, bundled: Record<string, string>): string[] {
  return Object.entries(manifest.devDependencies ?? {})
    .filter(([name, version]) => name in bundled && bundled[name] !== version)
    .map(([name, version]) => `\`${name}\` is at ${version}, and the SDK pins ${bundled[name]}.`);
}
