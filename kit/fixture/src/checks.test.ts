import { execFileSync, spawnSync } from 'child_process';
import { cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'fs';
import { tmpdir } from 'os';
import { dirname, join } from 'path';

import { checkApp } from '@simplegoapp/kit/app-check';
import { checkInventory } from '@simplegoapp/kit/standard-check';
import { Platform } from 'react-native';

import manifest from '../package.json';

const fixture = join(__dirname, '..');
const repository = join(fixture, '../..');
const spec = 'api/v1/openapi.yml';
const types = 'src/api/schema.d.ts';
const left = ['node_modules', 'dist', 'dist-ios', '.e2e'];

const made: string[] = [];
afterEach(() => made.splice(0).forEach((directory) => rmSync(directory, { recursive: true, force: true })));

function temporary(): string {
  const directory = mkdtempSync(join(tmpdir(), 'sga-fixture-'));
  made.push(directory);

  return directory;
}

/** a package script of the fixture, run in `directory` by this Node, since a test has no pnpm to call */
function run(script: 'types' | 'types:check', directory: string): number | null {
  const [command, ...rest] = manifest.scripts[script].split(' ');
  expect(command).toBe('openapi-typescript');
  const cli = join(dirname(require.resolve('openapi-typescript/package.json')), 'bin/cli.js');

  return spawnSync(process.execPath, [cli, ...rest], { cwd: directory, encoding: 'utf8' }).status;
}

test('K19 the fixture as an app', () => {
  const root = temporary();
  cpSync(fixture, join(root, 'client'), {
    recursive: true,
    filter: (path) => !left.some((name) => path === join(fixture, name)),
  });
  for (const file of ['go.mod', 'config.yml']) cpSync(join(repository, file), join(root, file));
  expect(existsSync(join(root, 'client/src/app/_layout.tsx'))).toBe(true);
  expect(existsSync(join(root, 'client/node_modules'))).toBe(false);

  // the fixture takes the kit from this workspace, and this repository is the framework: item 1's two sentences
  expect(checkApp(root)).toEqual([
    '`client/package.json` must take the kit as "@simplegoapp/kit": "github:aghchan/simplegoapp#<commit or tag>&path:/kit".',
    '`go.mod` does not require github.com/aghchan/simplegoapp.',
  ]);
});

test("UI4 the fixture's inventory", () => {
  expect(existsSync(join(fixture, 'src/ui'))).toBe(false);

  expect(checkInventory(readFileSync(join(fixture, 'UI_ADDENDUM.md'), 'utf8'), [])).toEqual([]);
});

// a second run of a process that draws nothing would prove nothing more
if (Platform.OS === 'ios') {
  test('K20 the types are current', () => {
    const made = join(temporary(), 'schema.d.ts');
    const cli = join(dirname(require.resolve('openapi-typescript/package.json')), 'bin/cli.js');
    execFileSync(process.execPath, [cli, join(repository, spec), '-o', made], { encoding: 'utf8' });

    expect(readFileSync(made, 'utf8')).toBe(readFileSync(join(fixture, types), 'utf8'));
  });

  test('K20 types:check fails on one added line, and types puts it right', () => {
    const root = temporary();
    const copy = join(root, 'kit/fixture');
    const committed = readFileSync(join(fixture, types), 'utf8');
    mkdirSync(join(root, dirname(spec)), { recursive: true });
    mkdirSync(join(copy, dirname(types)), { recursive: true });
    cpSync(join(repository, spec), join(root, spec));
    writeFileSync(join(copy, types), committed);
    expect(run('types:check', copy)).toBe(0);

    writeFileSync(join(copy, types), `${committed}export type Added = string;\n`);
    expect(run('types:check', copy)).not.toBe(0);
    expect(readFileSync(join(copy, types), 'utf8')).not.toBe(committed);

    expect(run('types', copy)).toBe(0);
    expect(readFileSync(join(copy, types), 'utf8')).toBe(committed);
    expect(run('types:check', copy)).toBe(0);
    // four runs of a command-line tool, which a busy computer stretches past jest's 5 s
  }, 30_000);
}
