import { join } from 'path';

import { checkApp } from '../app-check';
import { appTree } from '../test/appTree';

const commit = '0123456789abcdef0123456789abcdef01234567';
const other = 'fedcba9876543210fedcba9876543210fedcba98';
const pseudo = 'v0.0.0-20270101000000-0123456789ab';

const manifest = (kit: string): string => JSON.stringify({ dependencies: { '@simplegoapp/kit': kit } });
const kitAt = (ref: string): string => manifest(`github:aghchan/simplegoapp#${ref}&path:/kit`);
const goMod = (version: string): string =>
  `module example.com/app\n\ngo 1.25\n\nrequire (\n\tgithub.com/aghchan/simplegoapp ${version}\n)\n`;

const mustTakeKit =
  '`client/package.json` must take the kit as ' +
  '"@simplegoapp/kit": "github:aghchan/simplegoapp#<commit or tag>&path:/kit".';
const needsPermission = '`.github/workflows/client.yml`: the `client` job needs `permissions: contents: read`.';
const differ = (kit: string, go: string): string =>
  `The kit is at ${kit} and \`go.mod\` is at ${go}: both must name one commit, or one tag.`;
const clientJob = (...lines: string[]): string =>
  ['jobs:', '  client:', '    runs-on: ubuntu-latest', ...lines, ''].join('\n');
const screen = 'export default function Screen() {\n  return null;\n}\n';

describe('K19', () => {
  test('K19 a right tree', () => {
    expect(checkApp(appTree())).toEqual([]);
  });

  test('K19 a right tree: the kit and go.mod at one tag', () => {
    expect(checkApp(appTree({ 'client/package.json': kitAt('v0.3.0'), 'go.mod': goMod('v0.3.0') }))).toEqual([]);
  });

  test('K19 a right tree: no .github directory and no auth.app_redirect_uri', () => {
    expect(checkApp(appTree({ '.github': null, 'config.yml': 'auth:\n    provider: workos\n' }))).toEqual([]);
  });

  test('K19 a right tree: an empty auth.app_redirect_uri, and permissions of the file', () => {
    expect(
      checkApp(
        appTree({
          'config.yml': 'auth:\n    app_redirect_uri: ""\n',
          '.github/workflows/client.yml': `permissions:\n  contents: read\n${clientJob()}`,
        }),
      ),
    ).toEqual([]);
  });

  test('K19 commits that differ', () => {
    expect(checkApp(appTree({ 'client/package.json': kitAt(other) }))).toEqual([differ(other, pseudo)]);
  });

  test('K19 a tag in one and a commit in the other', () => {
    expect(checkApp(appTree({ 'client/package.json': kitAt('v0.3.0') }))).toEqual([differ('v0.3.0', pseudo)]);
    expect(checkApp(appTree({ 'go.mod': goMod('v0.3.0') }))).toEqual([differ(commit, 'v0.3.0')]);
  });

  test('K19 tags that differ', () => {
    expect(checkApp(appTree({ 'client/package.json': kitAt('v0.3.0'), 'go.mod': goMod('v0.3.1') }))).toEqual([
      differ('v0.3.0', 'v0.3.1'),
    ]);
  });

  test('K19 the kit from a workspace', () => {
    expect(checkApp(appTree({ 'client/package.json': manifest('workspace:*') }))).toEqual([mustTakeKit]);
  });

  test('K19 a package.json that is not JSON, and one without the kit', () => {
    expect(checkApp(appTree({ 'client/package.json': '{' }))).toEqual([mustTakeKit]);
    expect(checkApp(appTree({ 'client/package.json': '{"dependencies":{}}' }))).toEqual([mustTakeKit]);
  });

  test('K19 a go.mod without the framework', () => {
    expect(checkApp(appTree({ 'go.mod': 'module github.com/aghchan/simplegoapp/other\n\ngo 1.25\n' }))).toEqual([
      '`go.mod` does not require github.com/aghchan/simplegoapp.',
    ]);
  });

  test('K19 a workflow that names a commit', () => {
    const uses = `jobs:\n  phone:\n    uses: aghchan/simplegoapp/.github/workflows/phone-update.yml@${commit}\n`;

    expect(checkApp(appTree({ '.github/workflows/phone.yml': uses }))).toEqual([
      `\`.github/workflows/phone.yml\` calls aghchan/simplegoapp at \`${commit}\`; it must be \`main\`.`,
    ]);
  });

  test('K19 a client job without its permission', () => {
    expect(checkApp(appTree({ '.github/workflows/client.yml': clientJob() }))).toEqual([needsPermission]);
  });

  test('K19 a client job without its permission: another job has it', () => {
    const workflow = `${clientJob().trimEnd()}\n  other:\n    permissions:\n      contents: read\n`;

    expect(checkApp(appTree({ '.github/workflows/client.yml': workflow }))).toEqual([needsPermission]);
  });

  test('K19 a client job with contents: write', () => {
    expect(
      checkApp(appTree({ '.github/workflows/client.yml': clientJob('    permissions:', '      contents: write') })),
    ).toEqual([needsPermission]);
  });

  test('K19 a client job with another permission beside it', () => {
    expect(
      checkApp(
        appTree({
          '.github/workflows/client.yml': clientJob('    permissions:', '      contents: read', '      actions: write'),
        }),
      ),
    ).toEqual([needsPermission]);
  });

  test('K19 a client job whose own permissions replace the file’s', () => {
    const workflow = `permissions:\n  contents: read\n${clientJob('    permissions: write-all')}`;

    expect(checkApp(appTree({ '.github/workflows/client.yml': workflow }))).toEqual([needsPermission]);
  });

  test('K19 another return address', () => {
    expect(checkApp(appTree({ 'config.yml': 'auth:\n    app_redirect_uri: myapp://auth\n' }))).toEqual([
      '`config.yml`: auth.app_redirect_uri must be exp://app.invalid/auth.',
    ]);
  });

  test('K19 another EXPO_PUBLIC_ name', () => {
    expect(
      checkApp(
        appTree({
          'client/src/client.ts': 'export const key = process.env.EXPO_PUBLIC_KEY ?? process.env.EXPO_PUBLIC_API_URL;\n',
          '.github/workflows/phone.yml': 'env:\n  EXPO_PUBLIC_API_URL_2: https://example.com\n',
        }),
      ),
    ).toEqual([
      '`.github/workflows/phone.yml` names EXPO_PUBLIC_API_URL_2; `EXPO_PUBLIC_API_URL` is the only `EXPO_PUBLIC_` variable.',
      '`client/src/client.ts` names EXPO_PUBLIC_KEY; `EXPO_PUBLIC_API_URL` is the only `EXPO_PUBLIC_` variable.',
    ]);
  });

  test('K19 a route file with a platform ending', () => {
    expect(checkApp(appTree({ 'client/src/app/planner.web.tsx': screen }))).toEqual([
      '`client/src/app/planner.web.tsx`: a route file has no platform ending.',
    ]);
  });

  test.each(['ios', 'android', 'native'])('K19 a route file with a platform ending: .%s, in a directory', (ending) => {
    expect(checkApp(appTree({ [`client/src/app/(tabs)/planner.${ending}.ts`]: screen }))).toEqual([
      `\`client/src/app/(tabs)/planner.${ending}.ts\`: a route file has no platform ending.`,
    ]);
  });

  test('K19 one with a dot', () => {
    expect(checkApp(appTree({ 'client/src/app/a.b.tsx': screen }))).toEqual([
      '`client/src/app/a.b.tsx`: a route file has no dot in its name.',
    ]);
  });

  test.each(['client/package.json', 'go.mod', 'config.yml', 'client/src/app'])('K19 a missing file: %s', (path) => {
    expect(checkApp(appTree({ [path]: null }))).toEqual([`\`${path}\` is missing.`]);
  });

  test('K19 a root that does not exist', () => {
    expect(checkApp(join(appTree(), 'nowhere'))).toEqual([
      '`client/package.json` is missing.',
      '`go.mod` is missing.',
      '`config.yml` is missing.',
      '`client/src/app` is missing.',
    ]);
  });
});
