// E8: the kit as an app installs it, a packed copy under node_modules and not the workspace's link.
// From anywhere: node kit/fixture/e2e/installed.mjs. It prints "E8 ok", or the step that failed with its output.
import { execFileSync, spawnSync } from 'node:child_process';
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const fixture = path.resolve(import.meta.dirname, '..');
const kit = path.resolve(fixture, '..');
const root = path.resolve(kit, '..');

// a commit of this repository from before the kit: the install of its `kit/` must fail
const noKit = '3080fcd642dcef6c20f7ae6a0e68891c3c0fbb9d';
// what jest itself needs in an app, beside the packages of checklist item 1
const jestPackages = ['jest', 'jest-expo', '@react-native/jest-preset'];
const missing = ['client/package.json', 'go.mod', 'config.yml', 'client/src/app'].map((file) => `\`${file}\` is missing.`);

class Failed extends Error {
  constructor(step, output) {
    super(`E8 failed: ${step}\n${output}`);
  }
}

/** runs the command in the directory; its exit status and everything it printed */
function run(directory, command, ...args) {
  const { status, stdout, stderr, error } = spawnSync(command, args, { cwd: directory, encoding: 'utf8' });

  return { status, output: `${stdout ?? ''}${stderr ?? ''}${error ? `${error.message}\n` : ''}` };
}

function passes(step, directory, command, ...args) {
  const { status, output } = run(directory, command, ...args);
  if (status !== 0) throw new Failed(step, `${command} ${args.join(' ')} exited ${status}\n${output}`);

  return output;
}

const json = (file) => JSON.parse(readFileSync(file, 'utf8'));

function write(directory, name, text) {
  mkdirSync(path.dirname(path.join(directory, name)), { recursive: true });
  writeFileSync(path.join(directory, name), text);
}

/** the kit's committed files alone, as a git address gives them, packed */
function pack(scratch) {
  const copy = path.join(scratch, 'kit');
  const files = execFileSync('git', ['-C', kit, 'ls-files', '-z', '--', '.'], { encoding: 'utf8' }).split('\0');
  for (const file of files.filter(Boolean)) cpSync(path.join(kit, file), path.join(copy, file), { recursive: true });

  passes('packing the kit', copy, 'pnpm', 'pack', '--pack-destination', scratch);

  const { name, version } = json(path.join(copy, 'package.json'));

  return path.join(scratch, `${name.replace('@', '').replace('/', '-')}-${version}.tgz`);
}

/** checklist item 1's packages: the fixture's own, which must hold every kit peer */
function appPackages(step) {
  const { dependencies, devDependencies } = json(path.join(fixture, 'package.json'));
  const packages = { ...dependencies, '@playwright/test': devDependencies['@playwright/test'] };
  const left = Object.keys(json(path.join(kit, 'package.json')).peerDependencies).filter((peer) => !packages[peer]);
  if (left.length > 0) throw new Failed(step, `the fixture's package.json lacks the kit's peers ${left.join(', ')}`);

  return packages;
}

/** a project of its own in the directory, under the root workspace's settings and with no packages of a workspace */
function project(directory, dependencies, devDependencies = {}) {
  const settings = readFileSync(path.join(root, 'pnpm-workspace.yaml'), 'utf8').replace(/^packages:\n(?:[ \t]+.*\n)*/m, '');
  const { packageManager } = json(path.join(root, 'package.json'));

  write(directory, 'pnpm-workspace.yaml', settings);
  write(directory, 'package.json', `${JSON.stringify({ name: 'e8', private: true, packageManager, dependencies, devDependencies }, null, 2)}\n`);
}

// a job sets CI, under which pnpm refuses an install with no lockfile
const install = ['pnpm', 'install', '--no-frozen-lockfile'];

function installed(scratch) {
  const app = path.join(scratch, 'app');
  const packages = { ...appPackages('the app\'s packages'), '@simplegoapp/kit': `file:${pack(scratch)}` };

  project(app, packages);
  passes('the install of checklist item 1\'s packages under strict peers', app, ...install);

  write(app, 'playwright.config.ts', [
    'import { e2eConfig } from \'@simplegoapp/kit/e2e\';',
    '',
    'export default { ...e2eConfig({ root: __dirname, server: \'true\' }), testDir: \'e2e\' };',
    '',
  ].join('\n'));
  write(app, 'e2e/installed.e2e.ts', [
    'import { test } from \'@simplegoapp/kit/e2e\';',
    '',
    'test(\'E8 the harness loads as an app installs it\', () => {});',
    '',
  ].join('\n'));
  const listed = passes('Playwright loads /e2e', app, 'pnpm', 'exec', 'playwright', 'test', '--list');
  if (!listed.includes('E8 the harness loads as an app installs it')) throw new Failed('Playwright lists the test', listed);

  passes('Node loads /metro and /eslint', app, 'node', '-e', 'require(\'@simplegoapp/kit/metro\'); require(\'@simplegoapp/kit/eslint\')');

  const { devDependencies } = json(path.join(fixture, 'package.json'));
  project(app, packages, Object.fromEntries(jestPackages.map((name) => [name, devDependencies[name]])));
  passes('the install of jest beside them', app, ...install);
  write(app, 'jest.config.js', [
    'const { transformIgnorePatterns } = require(\'jest-expo/jest-preset\');',
    '',
    'module.exports = {',
    '  preset: \'jest-expo\',',
    '  testMatch: [\'<rootDir>/app-check.test.ts\'],',
    '  transformIgnorePatterns: transformIgnorePatterns.map((pattern) => pattern.replace(\'(?!(\', \'(?!(@simplegoapp|\')),',
    '};',
    '',
  ].join('\n'));
  write(app, 'app-check.test.ts', [
    'import path from \'node:path\';',
    '',
    'import { checkApp } from \'@simplegoapp/kit/app-check\';',
    '',
    'test(\'E8 checkApp loads as an app installs it\', () => {',
    `  expect(checkApp(path.join(__dirname, 'no-such-app'))).toEqual(${JSON.stringify(missing)});`,
    '});',
    '',
  ].join('\n'));
  passes('jest loads /app-check', app, 'pnpm', 'exec', 'jest', '--ci');

  return packages;
}

function refused(scratch, packages) {
  const step = 'the install of a commit with no kit/ is refused';
  const app = path.join(scratch, 'no-kit');

  project(app, { ...packages, '@simplegoapp/kit': `github:aghchan/simplegoapp#${noKit}&path:/kit` });
  const [command, ...args] = install;
  const { status, output } = run(app, command, ...args);
  if (status === 0) throw new Failed(step, `${install.join(' ')} exited 0\n${output}`);
  // a bare failure is also what a network error gives
  if (!output.includes('ERR_PNPM_INVALID_PATH')) throw new Failed(step, `its output holds no ERR_PNPM_INVALID_PATH\n${output}`);
}

const scratch = mkdtempSync(path.join(tmpdir(), 'e8-'));
try {
  refused(scratch, installed(scratch));
  console.log('E8 ok');
} catch (error) {
  console.error(error instanceof Failed ? error.message : error);
  process.exitCode = 1;
} finally {
  rmSync(scratch, { recursive: true, force: true });
}
