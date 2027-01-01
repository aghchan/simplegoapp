// @ts-check
// JavaScript, since Node loads no TypeScript from node_modules: an app's playwright.config.ts requires this as it is.

const path = require('node:path');

const { expect, test: base } = require('@playwright/test');

/** the fake WorkOS, where an app's `auth` section points outside production */
const fake = 'http://localhost:9100';

/** 15 s at 1 Mbit/s: what a page may fetch at once, before any code of the app runs */
const budget = 1_875_000;

const appFiles = ['document', 'script', 'stylesheet', 'image', 'font'];

/** @type {typeof import('./e2e').e2eConfig} */
const e2eConfig = (options) => {
  const { root, server, port = 8080 } = options ?? {};
  if (typeof root !== 'string' || !path.isAbsolute(root)) throw new Error('e2eConfig needs root, an absolute path');
  if (!server) throw new Error('e2eConfig needs server');

  // set where the installed Chromium is another Playwright's; CI leaves it unset
  const executablePath = process.env.E2E_CHROMIUM;
  const started = { cwd: root, timeout: 60_000, stdout: /** @type {const} */ ('pipe'), stderr: /** @type {const} */ ('pipe'), reuseExistingServer: false };

  return {
    testMatch: '**/*.e2e.ts',
    // the fake has one current user
    workers: 1,
    fullyParallel: false,
    retries: 0,
    use: { baseURL: `http://localhost:${port}`, launchOptions: executablePath ? { executablePath } : {} },
    projects: [
      { name: 'narrow', use: { browserName: 'chromium', viewport: { width: 320, height: 640 } } },
      { name: 'wide', use: { browserName: 'chromium', viewport: { width: 1280, height: 800 } } },
    ],
    webServer: [
      {
        ...started,
        command: 'go run github.com/aghchan/simplegoapp/pkg/auth/authtest/fakeworkos -addr :9100 -client-id client_test',
        // the fake has no address that answers a bare GET with less: Playwright takes any answer under 404 as a start
        url: `${fake}/user_management/authorize`,
      },
      { ...started, command: server, url: `http://localhost:${port}/health` },
    ],
  };
};

/** the addresses of its own origin that a document names in a `src` or an `href` */
function namedBy(/** @type {string} */ text, /** @type {string} */ address) {
  const names = new Set();
  for (const [, value] of text.matchAll(/\s(?:src|href)\s*=\s*["']([^"']*)["']/g)) {
    const named = URL.parse(value, address);
    if (named && named.origin === new URL(address).origin && named.href !== address) names.add(named.href);
  }

  return [...names];
}

/**
 * Watches every page of a context, and says at the test's end what failed first.
 *
 * @param {import('@playwright/test').BrowserContext} context
 * @param {string} origin  the app's
 * @param {import('@playwright/test').TestInfo} testInfo
 */
async function watch(context, origin, testInfo) {
  /** @type {string[]} */
  const violations = [];
  /** @type {string[]} */
  const errors = [];
  /** @type {string[]} */
  const answers = [];
  /** what each address was answered, in uncompressed bytes @type {Map<string, number>} */
  const sizes = new Map();
  /** what each document names @type {Map<string, string[]>} */
  const documents = new Map();
  /** @type {Set<Promise<void>>} */
  const pending = new Set();
  const annotation = { type: 'first-load', description: '' };

  const keep = (/** @type {Promise<void>} */ work) => {
    const kept = work.catch(() => {}).finally(() => pending.delete(kept));
    pending.add(kept);
  };

  /** the largest first load so far, which the annotation says while the test runs */
  const firstLoad = () => {
    let largest = 0;
    for (const [address, names] of documents) {
      const bytes = [address, ...names].reduce((sum, name) => sum + (sizes.get(name) ?? 0), 0);
      if (bytes < largest) continue;

      largest = bytes;
      annotation.description = `${bytes} of ${budget} bytes, ${names.length + 1} files`;
    }
    if (documents.size > 0 && !testInfo.annotations.includes(annotation)) testInfo.annotations.push(annotation);

    return largest;
  };

  /** a named file the pages were not seen to be answered, a favicon for one, is asked for here */
  const ask = async (/** @type {string} */ name) => {
    const answer = await context.request.get(name);
    if (answer.status() >= 400) answers.push(`${name} answered ${answer.status()}`);
    else if (!sizes.has(name)) sizes.set(name, (await answer.body()).length);
    firstLoad();
  };

  await context.exposeBinding('__e2eViolation', (_source, /** @type {string} */ report) => void violations.push(report));
  await context.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (event) => {
      /** @type {any} */ (window).__e2eViolation(`${event.effectiveDirective} blocked ${event.blockedURI}`);
    });
  });
  context.on('weberror', (thrown) => errors.push(thrown.error().message));
  context.on('response', (response) => {
    const address = response.url();
    const request = response.request();
    if (new URL(address).origin !== origin || !appFiles.includes(request.resourceType())) return;

    if (response.status() >= 400) answers.push(`${address} answered ${response.status()}`);
    // a 304 has no body, and leaves what the address was answered before
    if (response.status() !== 200) return;

    keep(response.body().then((body) => {
      sizes.set(address, body.length);
      if (request.resourceType() === 'document' && request.isNavigationRequest() && !request.frame().parentFrame()) {
        const names = namedBy(body.toString(), address);
        documents.set(address, names);
        names.forEach((name) => keep(ask(name)));
      }
      firstLoad();
    }));
  });

  return async () => {
    while (pending.size > 0) await Promise.all(pending);
    const bytes = firstLoad();

    if (violations.length > 0) return `E2E: content security policy violation: ${violations[0]}`;
    if (errors.length > 0) return `E2E: page error: ${errors[0]}`;
    if (answers.length > 0) return `E2E: ${answers[0]}`;

    return bytes > budget ? `E2E: first load is ${bytes} bytes, over ${budget}` : undefined;
  };
}

/** @type {typeof import('./e2e').test} */
const test = base.extend({
  context: async ({ context, baseURL }, use, testInfo) => {
    const failed = await watch(context, new URL(baseURL ?? '').origin, testInfo);
    await use(context);

    const failure = await failed();
    if (failure) throw new Error(failure);
  },
});

/** @type {typeof import('./e2e').signIn} */
const signIn = async (page, user) => {
  const { id, email } = user;
  const set = await page.request.post(`${fake}/_fake/user`, { data: { id, email } });
  expect(set.status(), 'the fake WorkOS takes the user').toBe(204);

  if (page.url() === 'about:blank') await page.goto('/');
  await page.getByRole('button', { name: 'Continue with Google' }).click();

  const account = page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Account' });
  const banner = page.getByTestId('Banner.text').filter({ hasText: "Couldn't sign in." });
  await expect(account.or(banner)).toBeVisible();
  if (await banner.isVisible()) throw new Error(await banner.innerText());
};

module.exports = { e2eConfig, test, signIn };
