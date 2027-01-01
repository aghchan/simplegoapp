import { execFile } from 'node:child_process';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import path from 'node:path';

import { signIn, test } from '@simplegoapp/kit/e2e';
import { test as unwatched, expect, type Page } from '@playwright/test';

import { ana } from './people';

const fixture = path.resolve(__dirname, '..');
const dist = path.join(fixture, 'dist');
const routes = [
  { path: '/', title: 'Orders' },
  { path: '/account', title: 'Account' },
  { path: '/gallery', title: 'Gallery' },
  { path: '/long-list', title: 'Long list' },
  { path: '/web-only', title: 'Web only screen' },
  { path: '/broken', title: 'Something went wrong' },
  // a person who is signed in has no sign-in screen
  { path: '/signin', title: 'Orders' },
  { path: '/nowhere', title: 'Not found' },
];

/** Runs Playwright over one of the configurations in `failing/`, as a process of its own. */
function failing(config: string, ...more: string[]): Promise<{ code: number; output: string }> {
  const cli = require.resolve('@playwright/test/cli');
  const args = [cli, 'test', '-c', `e2e/failing/${config}`, '--reporter=line', '--trace', 'off', ...more];

  return new Promise((resolve) => {
    execFile(process.execPath, args, { cwd: fixture, timeout: 120_000 }, (error, stdout, stderr) => {
      resolve({ code: error ? Number(error.code ?? 1) : 0, output: stdout + stderr });
    });
  });
}

function heading(page: Page, title: string) {
  return page.getByRole('heading', { name: title, exact: true });
}

function exportFiles(directory = dist): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const file = path.join(directory, entry.name);
    return entry.isDirectory() ? exportFiles(file) : [file];
  });
}

/** the addresses index.html names: what a page fetches at once, before any code of the app runs */
function firstWave(origin: string): Set<string> {
  const named = readFileSync(path.join(dist, 'index.html'), 'utf8').matchAll(/\s(?:src|href)\s*=\s*["']([^"']+)["']/g);
  return new Set(Array.from(named, ([, address]) => new URL(address, origin).href));
}

test.describe('the harness', () => {
  test.setTimeout(120_000);

  for (const [name, message] of [
    ['a policy violation', /E2E: content security policy violation: \S/],
    ['a page error', /E2E: page error: thrown-by-the-case/],
    ['a missing file', /E2E: http:\/\/localhost:8080\/_expo\/static\/js\/web\/\S+\.js answered 404/],
    ['a first load over the budget', /E2E: first load is \d+ bytes, over 1875000/],
  ] as const) {
    test(`E3 the harness fails on ${name}`, async () => {
      const { code, output } = await failing('playwright.config.ts', '-g', name);

      expect(output).toMatch(message);
      expect(output).toContain('1 failed');
      expect(code).toBe(1);
    });
  }

  test('E3 the harness fails on a server that never answers', async () => {
    const started = Date.now();
    const { code, output } = await failing('stuck.config.ts');

    expect(output).toContain('stuck-line-5c1');
    expect(code).not.toBe(0);
    expect(Date.now() - started).toBeLessThan(30_000);
  });
});

test('E4 a case that sets its own window runs under one project', async () => {
  const cli = require.resolve('@playwright/test/cli');
  const output = await new Promise<string>((resolve) => {
    execFile(process.execPath, [cli, 'test', '--list'], { cwd: fixture, timeout: 60_000 }, (_, stdout, stderr) => resolve(stdout + stderr));
  });
  const cases = (project: string, file: string): number =>
    output.split('\n').filter((line) => line.includes(`[${project}] › ${file}:`)).length;

  // each case once in light and once in dark
  expect({ narrow: cases('narrow', 'look.narrow.e2e.ts'), wide: cases('wide', 'look.narrow.e2e.ts') }).toEqual({ narrow: 10, wide: 0 });
  expect({ narrow: cases('narrow', 'look.wide.e2e.ts'), wide: cases('wide', 'look.wide.e2e.ts') }).toEqual({ narrow: 0, wide: 2 });
  // and every other file under both
  expect(cases('narrow', 'look.e2e.ts')).toBeGreaterThan(0);
  expect(cases('wide', 'look.e2e.ts')).toBe(cases('narrow', 'look.e2e.ts'));
});

test('E3 every route is clean', async ({ page, baseURL }) => {
  const origin = new URL(baseURL!).origin;
  const first = firstWave(origin);
  await signIn(page, ana);

  const elsewhere: string[] = [];
  page.context().on('request', (request) => {
    if (new URL(request.url()).origin !== origin) elsewhere.push(request.url());
  });

  for (const route of routes) {
    const after: Promise<string>[] = [];
    const listed = (response: import('@playwright/test').Response) => {
      const { pathname } = new URL(response.url());
      if (response.request().resourceType() === 'document' || first.has(response.url())) return;

      // a 304 has no body: the file was fetched on an earlier route
      after.push(response.body().then((body) => body.length, () => 0).then((bytes) => `${pathname} (${response.status()}, ${bytes} bytes)`));
    };
    page.on('response', listed);
    await page.goto(route.path);
    await expect(heading(page, route.title)).toBeVisible();
    await page.waitForLoadState('networkidle');
    page.off('response', listed);
    console.log(`E3 ${route.path} fetched after its first load: ${(await Promise.all(after)).join(', ') || 'nothing'}`);

    const stores = await page.evaluate(async () => ({
      local: localStorage.length,
      session: sessionStorage.length,
      indexed: (await indexedDB.databases()).length,
      cookie: document.cookie,
    }));
    expect(stores, route.path).toEqual({ local: 0, session: 0, indexed: 0, cookie: '' });
  }

  expect(elsewhere).toEqual([]);

  const files = exportFiles();
  const bytes = files.reduce((sum, file) => sum + statSync(file).size, 0);
  const load = test.info().annotations.find(({ type }) => type === 'first-load')?.description;
  expect(load).toMatch(/^\d+ of 1875000 bytes, \d+ files$/);
  console.log(`E3 first load: ${load}; the export: ${files.length} files, ${bytes} bytes`);
});

// Playwright's own `test`: the harness fails a test whose page was answered a 404, as the case above shows
unwatched('E3 a route whose script is gone', async ({ page }) => {
  const script = '**/_expo/static/js/web/long-list-*.js';
  const gone = async () => {
    await page.goto('/');
    await page.route(script, (route) => route.fulfill({ status: 404, contentType: 'application/problem+json', body: '{}' }));
    await page.getByRole('link', { name: 'Long list' }).click();
    await expect(heading(page, 'Something went wrong')).toBeVisible();
    await page.unroute(script);
  };

  await signIn(page, ana);

  await gone();
  await page.reload();
  await expect(heading(page, 'Long list')).toBeVisible();

  await gone();
  await page.getByRole('button', { name: 'Try again' }).click();
  await expect(heading(page, 'Long list')).toBeVisible();
});
