import { spawnSync } from 'child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'fs';
import { tmpdir } from 'os';
import { join } from 'path';

const fixture = join(__dirname, '..');
const script = join(fixture, 'check-bundles.mjs');
const web = 'sga-fixture-web-only-7d1c';
const plain = 'sga-fixture-plain-4b9e';

const made: string[] = [];
afterEach(() => made.splice(0).forEach((directory) => rmSync(directory, { recursive: true, force: true })));

/** the script over two made-up exports, each a bundle in a folder of its own beside a file with no marker */
function check(webBundle: string, iosBundle: string) {
  const root = mkdtempSync(join(tmpdir(), 'sga-bundles-'));
  made.push(root);
  for (const [directory, bundle] of [['dist', webBundle], ['dist-ios', iosBundle]]) {
    mkdirSync(join(root, directory, '_expo/static/js'), { recursive: true });
    writeFileSync(join(root, directory, 'metadata.json'), '{}');
    // a compiled bundle is not text: the marker stands among bytes that are no character
    writeFileSync(
      join(root, directory, '_expo/static/js/entry.hbc'),
      Buffer.concat([Buffer.from([0xc6, 0x1f, 0xbc, 0x03, 0x00]), Buffer.from(bundle), Buffer.from([0x00, 0xff])]),
    );
  }
  const { status, stdout, stderr } = spawnSync(process.execPath, [script], { cwd: root, encoding: 'utf8' });

  return { status, said: `${stdout}${stderr}`.trim() };
}

test('E6 a right pair', () => {
  expect(check(`var a="${web}";`, `var b="${plain}";`)).toEqual({ status: 0, said: '' });
});

test('E6 the web marker missing from the web export', () => {
  expect(check('var a="";', `var b="${plain}";`))
    .toEqual({ status: 1, said: 'the web-only marker is not in the web export' });
});

test('E6 the web marker in the iPhone bundle', () => {
  expect(check(`var a="${web}";`, `var a="${web}";var b="${plain}";`))
    .toEqual({ status: 1, said: 'the web-only marker is in the iPhone bundle' });
});

test('E6 the plain marker missing from the iPhone bundle', () => {
  expect(check(`var a="${web}";`, 'var b="";'))
    .toEqual({ status: 1, said: 'the plain marker is not in the iPhone bundle' });
});

test('E6 the directories it is given', () => {
  const root = mkdtempSync(join(tmpdir(), 'sga-bundles-'));
  made.push(root);
  writeFileSync(join(root, 'a.js'), web);
  writeFileSync(join(root, 'b.hbc'), plain);
  mkdirSync(join(root, 'w'));
  mkdirSync(join(root, 'i'));
  const none = spawnSync(process.execPath, [script, 'w', 'i'], { cwd: root, encoding: 'utf8' });
  expect([none.status, none.stderr.trim()]).toEqual([1, 'the web-only marker is not in the web export']);

  writeFileSync(join(root, 'w/a.js'), web);
  writeFileSync(join(root, 'i/b.hbc'), plain);
  expect(spawnSync(process.execPath, [script, 'w', 'i'], { cwd: root, encoding: 'utf8' }).status).toBe(0);
});

test("E6 the markers are the modules'", () => {
  const count = (file: string, marker: string): number =>
    readFileSync(join(fixture, 'src/web', file), 'utf8').split(marker).length - 1;

  expect([count('WebOnly.web.tsx', web), count('WebOnly.web.tsx', plain)]).toEqual([1, 0]);
  expect([count('WebOnly.tsx', plain), count('WebOnly.tsx', web)]).toEqual([1, 0]);
});
