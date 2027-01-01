import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'fs';
import { tmpdir } from 'os';
import { dirname, join } from 'path';

const commit = '0123456789abcdef0123456789abcdef01234567';
const screen = 'export default function Screen() {\n  return null;\n}\n';

const right: Record<string, string> = {
  'go.mod': [
    'module example.com/app',
    '',
    'go 1.25',
    '',
    'require github.com/aghchan/simplegoapp v0.0.0-20270101000000-0123456789ab',
    '',
  ].join('\n'),
  'config.yml': ['auth:', '    provider: workos', '    app_redirect_uri: exp://app.invalid/auth', ''].join('\n'),
  'client/package.json': `${JSON.stringify(
    { name: 'client', dependencies: { '@simplegoapp/kit': `github:aghchan/simplegoapp#${commit}&path:/kit` } },
    null,
    2,
  )}\n`,
  'client/src/client.ts': 'export const serverUrl = process.env.EXPO_PUBLIC_API_URL;\n',
  'client/src/app/_layout.tsx': screen,
  'client/src/app/index.tsx': screen,
  'client/src/app/+not-found.tsx': screen,
  'client/src/app/[id].tsx': screen,
  'client/src/app/(tabs)/index.tsx': screen,
  '.github/workflows/client.yml': [
    'name: client',
    'on: [pull_request]',
    'jobs:',
    '  client:',
    '    runs-on: ubuntu-latest',
    '    permissions:',
    '      contents: read',
    '    steps:',
    '      - run: pnpm --dir client run check',
    '',
  ].join('\n'),
  '.github/workflows/phone.yml': [
    'name: phone',
    'on:',
    '  push:',
    '    branches: [main]',
    'jobs:',
    '  phone:',
    '    uses: aghchan/simplegoapp/.github/workflows/phone-update.yml@main',
    '',
  ].join('\n'),
};

/**
 * Writes a right app tree into a new temporary directory, with changes applied, and returns its root.
 * A change of null removes the file, or the directory, at that path.
 */
export function appTree(changes: Record<string, string | null> = {}): string {
  const root = mkdtempSync(join(tmpdir(), 'app-tree-'));

  for (const [path, text] of Object.entries({ ...right, ...changes })) {
    if (text === null) continue;
    mkdirSync(dirname(join(root, path)), { recursive: true });
    writeFileSync(join(root, path), text);
  }
  for (const [path, text] of Object.entries(changes)) {
    if (text === null) rmSync(join(root, path), { recursive: true, force: true });
  }

  return root;
}
