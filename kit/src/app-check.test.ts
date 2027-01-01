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

  test('K19 a right tree: comments', () => {
    expect(
      checkApp(
        appTree({
          'config.yml': 'auth: # sign-in\n    app_redirect_uri: exp://app.invalid/auth # fixed\n',
          '.github/workflows/client.yml': [
            'jobs:',
            '  client: # the app\'s check',
            '    permissions: # least',
            '      contents: read # and no more',
            '    steps:',
            '      # uses: aghchan/simplegoapp/.github/workflows/client.yml@v1',
            '      - run: pnpm --dir client run check',
            '',
          ].join('\n'),
        }),
      ),
    ).toEqual([]);
  });

  test('K19 a right tree: keys in quotes', () => {
    expect(
      checkApp(
        appTree({
          'config.yml': '"auth":\n    \'app_redirect_uri\': "exp://app.invalid/auth"\n',
          '.github/workflows/client.yml': `"permissions":\n  contents: read\n"jobs":\n  'client':\n    runs-on: ubuntu-latest\n`,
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

  test.each([
    ['another case', 'uses: Aghchan/SimpleGoApp/.github/workflows/phone-update.yml@v1'],
    ['a key in quotes', '"uses": aghchan/simplegoapp/.github/workflows/phone-update.yml@v1'],
    ['a value in quotes and a comment', 'uses: \'aghchan/simplegoapp/.github/workflows/phone-update.yml@v1\' # main'],
  ])('K19 a workflow that names a tag: %s', (_, line) => {
    expect(checkApp(appTree({ '.github/workflows/phone.yml': `jobs:\n  phone:\n    ${line}\n` }))).toEqual([
      '`.github/workflows/phone.yml` calls aghchan/simplegoapp at `v1`; it must be `main`.',
    ]);
  });

  test.each([
    ['a comma', 'main,evil'],
    ['a brace', 'main}x'],
    ['a comma at its end', 'main,'],
  ])('K19 a workflow that names a branch whose name starts with main: %s', (_, ref) => {
    const uses = `jobs:\n  phone:\n    uses: aghchan/simplegoapp/.github/workflows/phone-update.yml@${ref}\n`;

    expect(checkApp(appTree({ '.github/workflows/phone.yml': uses }))).toEqual([
      `\`.github/workflows/phone.yml\` calls aghchan/simplegoapp at \`${ref}\`; it must be \`main\`.`,
    ]);
  });

  test.each([
    ['alone', '{uses: aghchan/simplegoapp/.github/workflows/phone-update.yml@main}'],
    ['before another key', '{uses: aghchan/simplegoapp/.github/workflows/phone-update.yml@main, secrets: inherit}'],
  ])('K19 a right tree: a call at main on one line, %s', (_, job) => {
    expect(checkApp(appTree({ '.github/workflows/phone.yml': `jobs:\n  phone: ${job}\n` }))).toEqual([]);
  });

  test('K19 a workflow that names a tag: on one line', () => {
    const uses = 'jobs:\n  phone: {uses: aghchan/simplegoapp/.github/workflows/phone-update.yml@v1, secrets: inherit}\n';

    expect(checkApp(appTree({ '.github/workflows/phone.yml': uses }))).toEqual([
      '`.github/workflows/phone.yml` calls aghchan/simplegoapp at `v1`; it must be `main`.',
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

  test.each([
    ['the job', `jobs:\n  client: {runs-on: ubuntu-latest, permissions: {contents: write}}\n`],
    ['the jobs', `jobs: {client: {runs-on: ubuntu-latest, permissions: {contents: write}}}\n`],
  ])('K19 a client job that cannot be read: %s on one line', (_, jobs) => {
    const workflow = `permissions:\n  contents: read\n${jobs}`;

    expect(checkApp(appTree({ '.github/workflows/client.yml': workflow }))).toEqual([
      '`.github/workflows/client.yml`: write `jobs` and the `client` job as blocks, a key to a line.',
    ]);
  });

  test.each([
    ['the file on one line', '{permissions: {contents: read}, jobs: {client: {permissions: {contents: write}}}}\n'],
    ['the file on one line, after a marker', '---\n{jobs: {client: {permissions: {contents: write}}}}\n'],
    ['jobs as a `?` key', 'permissions:\n  contents: read\n? jobs\n: client:\n    permissions:\n      contents: write\n'],
    ['the job as a `?` key', 'permissions:\n  contents: read\njobs:\n  ? client\n  : permissions:\n      contents: write\n'],
    ['its permissions as a `?` key', `permissions:\n  contents: read\n${clientJob('    ? permissions', '    : write-all')}`],
  ])('K19 a client job that cannot be read: %s', (_, workflow) => {
    expect(checkApp(appTree({ '.github/workflows/client.yml': workflow }))).toEqual([
      '`.github/workflows/client.yml`: write `jobs` and the `client` job as blocks, a key to a line.',
    ]);
  });

  test.each([
    ['the job’s', clientJob('    permissions: { contents: read }')],
    ['the job’s, in quotes and without spaces', clientJob('    "permissions": {contents: read}')],
    ['the file’s', `permissions: {contents: read}\n${clientJob()}`],
    ['the job’s, on the line after the key', clientJob('    permissions:', '      { contents: read }')],
    ['the job’s, over the file’s', `permissions: write-all\n${clientJob('    permissions: { contents: read }')}`],
  ])('K19 a right tree: permissions on one line, %s', (_, workflow) => {
    expect(checkApp(appTree({ '.github/workflows/client.yml': workflow }))).toEqual([]);
  });

  test.each([
    ['contents: write', clientJob('    permissions: { contents: write }')],
    ['nothing', clientJob('    permissions: {}')],
    ['another beside it', clientJob('    permissions: { contents: read, packages: write }')],
    ['contents: write, the file’s', `permissions: { contents: write }\n${clientJob()}`],
    ['contents: write on the line after the key', clientJob('    permissions:', '      { contents: write }')],
    ['contents: read behind an anchor', clientJob('    permissions: &p { contents: read }')],
  ])('K19 a client job without its permission: permissions on one line with %s', (_, workflow) => {
    expect(checkApp(appTree({ '.github/workflows/client.yml': workflow }))).toEqual([needsPermission]);
  });

  test.each([
    ['the job’s name', 'jobs:\n  "cli\\u0065nt":\n    permissions: write-all\n'],
    ['`jobs`', '"j\\x6fbs":\n  client:\n    permissions: write-all\n'],
    ['a merge key', 'x: &base\n  permissions: write-all\njobs:\n  client:\n    "\\x3c<": *base\n'],
    ['its permissions', clientJob('    "p\\x65rmissions": write-all')],
  ])('K19 a client job that cannot be read: %s in quotes with an escape', (_, jobs) => {
    const workflow = `permissions:\n  contents: read\n${jobs}`;

    expect(checkApp(appTree({ '.github/workflows/client.yml': workflow }))).toEqual([
      '`.github/workflows/client.yml`: write `jobs` and the `client` job as blocks, a key to a line.',
    ]);
  });

  test.each([
    ['`auth`', '"\\x61uth":\n    app_redirect_uri: myapp://auth\n'],
    ['the key', 'auth:\n    "app_redirect\\x5furi": myapp://auth\n'],
  ])('K19 an auth section that cannot be read: %s in quotes with an escape', (_, config) => {
    expect(checkApp(appTree({ 'config.yml': config }))).toEqual([
      '`config.yml`: write `auth` as a block, a key to a line.',
    ]);
  });

  test('K19 a right tree: an escape in a quoted value, and in a key under another job', () => {
    const workflow = [
      'permissions:',
      '  contents: read',
      '"name": "a\\tb"',
      'jobs:',
      '  client:',
      '    "name": "c\\x6cient"',
      '    runs-on: ubuntu-latest',
      '  other:',
      '    "runs\\x2don": ubuntu-latest',
      '',
    ].join('\n');

    expect(checkApp(appTree({ '.github/workflows/client.yml': workflow }))).toEqual([]);
  });

  test('K19 a client job with contents: write: its name in quotes', () => {
    const workflow = 'jobs:\n  "client":\n    permissions:\n      contents: write\n';

    expect(checkApp(appTree({ '.github/workflows/client.yml': workflow }))).toEqual([needsPermission]);
  });

  test.each([
    ['its key in quotes', 'auth:\n    "app_redirect_uri": myapp://auth\n'],
    ['auth in quotes', '\'auth\':\n    app_redirect_uri: "myapp://auth"\n'],
    ['a space before the colon', 'auth :\n    app_redirect_uri : myapp://auth\n'],
  ])('K19 another return address: %s', (_, config) => {
    expect(checkApp(appTree({ 'config.yml': config }))).toEqual([
      '`config.yml`: auth.app_redirect_uri must be exp://app.invalid/auth.',
    ]);
  });

  test('K19 an auth section that cannot be read: on one line', () => {
    expect(checkApp(appTree({ 'config.yml': 'auth: {app_redirect_uri: "myapp://auth"}\n' }))).toEqual([
      '`config.yml`: write `auth` as a block, a key to a line.',
    ]);
  });

  test.each([
    ['the file on one line', '{auth: {app_redirect_uri: "myapp://auth"}}\n'],
    ['the file on one line, after a marker', '---\n{auth: {app_redirect_uri: "myapp://auth"}}\n'],
    ['the key as a `?` key', 'auth:\n    ? app_redirect_uri\n    : myapp://auth\n'],
    ['auth as a `?` key', '? auth\n: app_redirect_uri: myapp://auth\n'],
  ])('K19 an auth section that cannot be read: %s', (_, config) => {
    expect(checkApp(appTree({ 'config.yml': config }))).toEqual([
      '`config.yml`: write `auth` as a block, a key to a line.',
    ]);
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

  test.each(['js', 'jsx', 'mjs', 'cjs', 'json', 'env'])('K19 another EXPO_PUBLIC_ name: in a .%s file', (ending) => {
    expect(checkApp(appTree({ [`client/src/lib/keys.${ending}`]: 'process.env.EXPO_PUBLIC_SECRET' }))).toEqual([
      `\`client/src/lib/keys.${ending}\` names EXPO_PUBLIC_SECRET; \`EXPO_PUBLIC_API_URL\` is the only \`EXPO_PUBLIC_\` variable.`,
    ]);
  });

  test.each(['EXPO_PUBLIC_apiKey', 'EXPO_PUBLIC_API_URLkey', 'EXPO_PUBLIC_API_URL$'])('K19 another EXPO_PUBLIC_ name: %s', (name) => {
    expect(checkApp(appTree({ 'client/src/client.ts': `export const key = process.env.${name};\n` }))).toEqual([
      `\`client/src/client.ts\` names ${name}; \`EXPO_PUBLIC_API_URL\` is the only \`EXPO_PUBLIC_\` variable.`,
    ]);
  });

  test.each([
    ['a hyphen', "process.env['EXPO_PUBLIC_API_URL-key']", 'EXPO_PUBLIC_API_URL-key'],
    ['a dot', 'process.env["EXPO_PUBLIC_API_URL.key"]', 'EXPO_PUBLIC_API_URL.key'],
    ['a space, and spaces around it', "process.env[ 'EXPO_PUBLIC_API_URL key' ]", 'EXPO_PUBLIC_API_URL key'],
    ['a letter outside ASCII', 'process.env.EXPO_PUBLIC_API_URL\u00e9', 'EXPO_PUBLIC_API_URL\u00e9'],
    ['only a letter outside ASCII', 'process.env.EXPO_PUBLIC_\u00e9', 'EXPO_PUBLIC_\u00e9'],
  ])('K19 another EXPO_PUBLIC_ name: one that goes on with %s', (_, read, name) => {
    expect(checkApp(appTree({ 'client/src/client.ts': `export const key = ${read};\n` }))).toEqual([
      `\`client/src/client.ts\` names ${name}; \`EXPO_PUBLIC_API_URL\` is the only \`EXPO_PUBLIC_\` variable.`,
    ]);
  });

  test('K19 a right tree: the one name, however it is read or written about', () => {
    const source = [
      "export const a = process.env['EXPO_PUBLIC_API_URL'];",
      'export const b = process.env.EXPO_PUBLIC_API_URL?.trim() ?? process.env.EXPO_PUBLIC_API_URL!.length;',
      "if (!a) throw new Error('EXPO_PUBLIC_API_URL is not set: see `EXPO_PUBLIC_API_URL`, in client/.env');",
      '',
    ].join('\n');

    expect(checkApp(appTree({ 'client/src/client.ts': source }))).toEqual([]);
  });

  test('K19 a right tree: a workflow with the one name before another variable', () => {
    const workflow = [
      'jobs:',
      '  phone:',
      '    runs-on: ubuntu-latest',
      '    steps:',
      '      - run: curl "$EXPO_PUBLIC_API_URL$HEALTH" "${EXPO_PUBLIC_API_URL}/health" \'$EXPO_PUBLIC_API_URL-x\'',
      '',
    ].join('\n');

    expect(checkApp(appTree({ '.github/workflows/phone.yml': workflow }))).toEqual([]);
  });

  test.each([
    ['the mapping on the marker’s line', '--- {auth: {app_redirect_uri: "myapp://auth"}}\n'],
    ['the mapping on the line after its key', 'auth:\n  {app_redirect_uri: "myapp://auth"}\n'],
    ['the mapping behind an anchor', 'auth: &a {app_redirect_uri: "myapp://auth"}\n'],
    ['the mapping behind a tag', 'auth: !!map {app_redirect_uri: "myapp://auth"}\n'],
    ['the mapping behind an anchor, on the line after its key', 'auth: &a\n  {app_redirect_uri: "myapp://auth"}\n'],
    ['the file as a mapping behind a tag', '!!map {auth: {app_redirect_uri: "myapp://auth"}}\n'],
    ['the file as a mapping behind a directive, a marker and an anchor', '%YAML 1.2\n---\n&a\n{auth: {app_redirect_uri: "myapp://auth"}}\n'],
  ])('K19 an auth section that cannot be read: %s', (_, config) => {
    expect(checkApp(appTree({ 'config.yml': config }))).toEqual([
      '`config.yml`: write `auth` as a block, a key to a line.',
    ]);
  });

  const top = 'permissions:\n  contents: read\n';

  test.each([
    ['the job', `${top}x: &base\n  permissions: write-all\njobs:\n  client: *base\n`],
    ['the job, on the line after its key', `${top}x: &base\n  permissions: write-all\njobs:\n  client:\n    *base\n`],
    ['the jobs', `${top}x: &all\n  client:\n    permissions: write-all\njobs: *all\n`],
    ['the jobs, on the line after their key', `${top}x: &all\n  client:\n    permissions: write-all\njobs:\n  *all\n`],
    ['its permissions', `${top}x: &p\n  contents: write\n${clientJob('    permissions: *p')}`],
    ['its permissions, on the line after their key', `${top}x: &p\n  contents: write\n${clientJob('    permissions:', '      *p')}`],
    ['the file’s permissions', `x: &p write-all\npermissions: *p\n${clientJob()}`],
    ['a merge key in the job', `${top}x: &base\n  permissions: write-all\n${clientJob('    <<: *base')}`],
    ['a merge key in quotes in the job', `${top}x: &base\n  permissions: write-all\n${clientJob('    "<<": *base')}`],
    ['a merge key among the jobs', `${top}x: &all\n  client:\n    permissions: write-all\njobs:\n  <<: *all\n`],
    ['a merge key at the top', `${top}x: &all\n  jobs:\n    client:\n      permissions: write-all\n<<: *all\n`],
    ['jobs behind an anchor of the key', `${top}&k jobs:\n  client:\n    permissions: write-all\n`],
    ['the job behind a tag of the key', `${top}jobs:\n  !!str client:\n    permissions: write-all\n`],
    ['the job under a key that is an alias', `${top}x: &k client\njobs:\n  *k :\n    permissions: write-all\n`],
  ])('K19 a client job that cannot be read: an alias, %s', (_, workflow) => {
    expect(checkApp(appTree({ '.github/workflows/client.yml': workflow }))).toEqual([
      '`.github/workflows/client.yml`: write `jobs` and the `client` job as blocks, a key to a line.',
    ]);
  });

  test('K19 a right tree: an anchor that a job other than `client` repeats', () => {
    const workflow = [
      'jobs:',
      '  client: &base',
      '    runs-on: ubuntu-latest',
      '    permissions:',
      '      contents: read',
      '  other: *base',
      '',
    ].join('\n');

    expect(checkApp(appTree({ '.github/workflows/client.yml': workflow }))).toEqual([]);
  });

  test.each([
    ['auth', 'shared: &shared\n    app_redirect_uri: myapp://auth\nauth: *shared\n'],
    ['auth, on the line after its key', 'shared: &shared\n    app_redirect_uri: myapp://auth\nauth:\n    *shared\n'],
    ['the address', 'address: &address myapp://auth\nauth:\n    app_redirect_uri: *address\n'],
    ['the address, on the line after its key', 'address: &address myapp://auth\nauth:\n    app_redirect_uri:\n        *address\n'],
    ['a merge key in auth', 'shared: &shared\n    app_redirect_uri: myapp://auth\nauth:\n    <<: *shared\n'],
    ['a merge key at the top', 'shared: &shared\n    auth:\n        app_redirect_uri: myapp://auth\n<<: *shared\n'],
    ['auth behind an anchor of the key', '&k auth:\n    app_redirect_uri: myapp://auth\n'],
    ['the address on the line after its key', 'auth:\n    app_redirect_uri:\n        myapp://auth\n'],
  ])('K19 an auth section that cannot be read: an alias, %s', (_, config) => {
    expect(checkApp(appTree({ 'config.yml': config }))).toEqual([
      '`config.yml`: write `auth` as a block, a key to a line.',
    ]);
  });

  test('K19 a right tree: auth behind an anchor and a tag, as a block', () => {
    const config = '---\nauth: &a !!map\n    app_redirect_uri: exp://app.invalid/auth\n';

    expect(checkApp(appTree({ 'config.yml': config }))).toEqual([]);
  });

  test.each([
    ['the file on the marker’s line', '--- {jobs: {client: {permissions: {contents: write}}}}\n'],
    ['the file behind a tag', '!!map {jobs: {client: {permissions: {contents: write}}}}\n'],
    ['jobs behind an anchor', 'jobs: &a {client: {permissions: {contents: write}}}\n'],
    ['jobs behind a tag', 'jobs: !!map {client: {permissions: {contents: write}}}\n'],
    ['jobs on the line after its key', 'jobs:\n  {client: {permissions: {contents: write}}}\n'],
    ['the job behind an anchor', 'jobs:\n  client: &a {permissions: {contents: write}}\n'],
    ['the job on the line after its key', 'jobs:\n  client:\n    {permissions: {contents: write}}\n'],
  ])('K19 a client job that cannot be read: %s', (_, jobs) => {
    const workflow = jobs.startsWith('jobs') ? `permissions:\n  contents: read\n${jobs}` : jobs;

    expect(checkApp(appTree({ '.github/workflows/client.yml': workflow }))).toEqual([
      '`.github/workflows/client.yml`: write `jobs` and the `client` job as blocks, a key to a line.',
    ]);
  });

  test('K19 a right tree: strings that start with the one name and are no key of process.env', () => {
    const source = [
      "export const messages = ['sign in first', 'EXPO_PUBLIC_API_URL is not set'];",
      "export const one = ['EXPO_PUBLIC_API_URL is not set'];",
      "export const table: Record<string, string> = { 'EXPO_PUBLIC_API_URL is not set': 'x' };",
      "export const found = table['EXPO_PUBLIC_API_URL is not set'];",
      "export const told = `set EXPO_PUBLIC_API_URL's value in client/.env`;",
      '',
    ].join('\n');

    expect(checkApp(appTree({ 'client/src/client.ts': source }))).toEqual([]);
  });

  test.each([
    ['its key in parentheses', "process.env[('EXPO_PUBLIC_API_URL-key')]", 'EXPO_PUBLIC_API_URL-key'],
    ['a comment after its key', "process.env['EXPO_PUBLIC_API_URL-key' /* c */]", 'EXPO_PUBLIC_API_URL-key'],
    ['a comment before its key', "process.env[// c\n  'EXPO_PUBLIC_API_URL-key']", 'EXPO_PUBLIC_API_URL-key'],
    ['the other kind of quote in its key', 'process.env["EXPO_PUBLIC_API_URL\'s"]', "EXPO_PUBLIC_API_URL's"],
    ['a quote behind a backslash in its key', "process.env['EXPO_PUBLIC_API_URL\\'s']", "EXPO_PUBLIC_API_URL\\'s"],
    ['an escape in its identifier', 'process.env.EXPO_PUBLIC_API_URL\\u0041', 'EXPO_PUBLIC_API_URLA'],
    ['an escape in braces in its identifier', 'process.env.EXPO_PUBLIC_API_URL\\u{41}', 'EXPO_PUBLIC_API_URLA'],
    ['an escape in its prefix, as a key', "process.env['\\u0045XPO_PUBLIC_X']", 'EXPO_PUBLIC_X'],
    ['an escape in its prefix, as an identifier', 'process.env.EXPO_PUBLI\\u0043_X', 'EXPO_PUBLIC_X'],
    ['a two-digit escape in its key', "process.env['EXPO_PUBLIC_\\x58-y']", 'EXPO_PUBLIC_X-y'],
    ['env as a key itself', "process['env']['EXPO_PUBLIC_API_URL-key']", 'EXPO_PUBLIC_API_URL-key'],
    ['a question mark before its key', "process.env?.['EXPO_PUBLIC_API_URL-key']", 'EXPO_PUBLIC_API_URL-key'],
  ])('K19 another EXPO_PUBLIC_ name: one written with %s', (_, read, name) => {
    expect(checkApp(appTree({ 'client/src/client.ts': `export const key = ${read};\n` }))).toEqual([
      `\`client/src/client.ts\` names ${name}; \`EXPO_PUBLIC_API_URL\` is the only \`EXPO_PUBLIC_\` variable.`,
    ]);
  });

  test.each([
    ['a shell variable', 'EXPO_PUBLIC_$NAME'],
    ['a shell variable in braces', 'EXPO_PUBLIC_${NAME}'],
    ['a command', 'EXPO_PUBLIC_$(name)'],
    ['an expression', 'EXPO_PUBLIC_${{ matrix.name }}'],
  ])('K19 another EXPO_PUBLIC_ name: one a workflow builds from %s', (_, name) => {
    const workflow = `jobs:\n  phone:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo "${name}=x" >> "$GITHUB_ENV"\n`;

    expect(checkApp(appTree({ '.github/workflows/phone.yml': workflow }))).toEqual([
      `\`.github/workflows/phone.yml\` names ${name}; \`EXPO_PUBLIC_API_URL\` is the only \`EXPO_PUBLIC_\` variable.`,
    ]);
  });

  test('K19 a right tree: a workflow that searches for the prefix', () => {
    const workflow = [
      'jobs:',
      '  phone:',
      '    runs-on: ubuntu-latest',
      '    steps:',
      '      - run: grep -rE "EXPO_PUBLIC_$|EXPO_PUBLIC_" client/dist # every EXPO_PUBLIC_ name',
      '',
    ].join('\n');

    expect(checkApp(appTree({ '.github/workflows/phone.yml': workflow }))).toEqual([]);
  });

  test.each([
    ['a comma, in quotes on one line', '{uses: "aghchan/simplegoapp/.github/workflows/phone-update.yml@main,evil"}', 'main,evil'],
    ['a brace, in quotes on one line', "{uses: 'aghchan/simplegoapp/.github/workflows/phone-update.yml@main}x', secrets: inherit}", 'main}x'],
    ['a comma, on its own line of a job on several', '{\n    uses: aghchan/simplegoapp/.github/workflows/phone-update.yml@main,evil,\n    secrets: inherit\n  }', 'main,evil,'],
    ['a number sign', '\n    uses: aghchan/simplegoapp/.github/workflows/phone-update.yml@main#x', 'main#x'],
    ['a number sign, in quotes', '\n    uses: "aghchan/simplegoapp/.github/workflows/phone-update.yml@main#x"', 'main#x'],
  ])('K19 a workflow that names a branch whose name starts with main: %s', (_, job, ref) => {
    expect(checkApp(appTree({ '.github/workflows/phone.yml': `jobs:\n  phone: ${job}\n` }))).toEqual([
      `\`.github/workflows/phone.yml\` calls aghchan/simplegoapp at \`${ref}\`; it must be \`main\`.`,
    ]);
  });

  test.each([
    ['before another key', '{\n    uses: aghchan/simplegoapp/.github/workflows/phone-update.yml@main,\n    secrets: inherit\n  }'],
    ['as the last key', '{\n    secrets: inherit,\n    uses: aghchan/simplegoapp/.github/workflows/phone-update.yml@main}'],
    ['in quotes', '{\n    uses: "aghchan/simplegoapp/.github/workflows/phone-update.yml@main",\n    secrets: inherit\n  }'],
  ])('K19 a right tree: a call at main in a job on several lines, %s', (_, job) => {
    expect(checkApp(appTree({ '.github/workflows/phone.yml': `jobs:\n  phone: ${job}\n` }))).toEqual([]);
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

  test.each([
    ['a.b/index.tsx', ['a.b']],
    ['(tabs)/a.b/[id].tsx', ['(tabs)/a.b']],
    ['a.b/c.d/index.tsx', ['a.b', 'a.b/c.d']],
    ['planner.web/index.tsx', ['planner.web']],
    ['.hidden/index.tsx', ['.hidden']],
    ['[id].b/index.tsx', ['[id].b']],
  ])('K19 a route directory with a dot: %s', (path, directories) => {
    expect(checkApp(appTree({ [`client/src/app/${path}`]: screen }))).toEqual(
      directories.map((directory) => `\`client/src/app/${directory}\`: a route directory has no dot in its name.`),
    );
  });

  test('K19 a route directory with a dot: once for all its files, after the files’ own', () => {
    expect(
      checkApp(appTree({ 'client/src/app/a.b/index.tsx': screen, 'client/src/app/a.b/c.d.web.tsx': screen })),
    ).toEqual([
      '`client/src/app/a.b/c.d.web.tsx`: a route file has no platform ending.',
      '`client/src/app/a.b/c.d.web.tsx`: a route file has no dot in its name.',
      '`client/src/app/a.b`: a route directory has no dot in its name.',
    ]);
  });

  test('K19 a right tree: the dots of a segment that takes the rest of an address', () => {
    expect(
      checkApp(
        appTree({
          'client/src/app/[...rest].tsx': screen,
          'client/src/app/[...parts]/index.tsx': screen,
          'client/src/app/(a.b)/[id]/index.tsx': screen,
        }),
      ),
    ).toEqual([]);
  });

  test('K19 a segment that takes the rest of an address, with a platform ending or a dot', () => {
    expect(
      checkApp(appTree({ 'client/src/app/[...rest].web.tsx': screen, 'client/src/app/[...rest].b.tsx': screen })),
    ).toEqual([
      '`client/src/app/[...rest].web.tsx`: a route file has no platform ending.',
      '`client/src/app/[...rest].b.tsx`: a route file has no dot in its name.',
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
