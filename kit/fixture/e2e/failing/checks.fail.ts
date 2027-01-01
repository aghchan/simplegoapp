import { readdirSync, readFileSync, statSync } from 'node:fs';
import path from 'node:path';

import { signIn, test } from '@simplegoapp/kit/e2e';
import { expect } from '@playwright/test';

import { ana } from '../people';

// Each case does the one thing the harness must fail a test for, and is green without the harness.

const scripts = path.resolve(__dirname, '../../dist/_expo/static/js/web');

test.beforeEach(async ({ page }) => {
  await signIn(page, ana);
  await page.goto('/gallery');
  await expect(page.getByRole('heading', { name: 'Gallery', exact: true })).toBeVisible();
});

test('a policy violation', async ({ page }) => {
  await page.evaluate(() => new Promise((resolve) => {
    document.addEventListener('securitypolicyviolation', resolve);
    const script = document.createElement('script');
    script.textContent = 'window.ranInline = true';
    document.body.append(script);
  }));
});

test('a page error', async ({ page }) => {
  const thrown = page.waitForEvent('pageerror');
  await page.evaluate(() => {
    setTimeout(() => { throw new Error('thrown-by-the-case'); }, 0);
  });
  await thrown;
});

test('a missing file', async ({ page }) => {
  await page.route('**/_expo/static/js/web/gallery-*.js', (route) => route.fulfill({ status: 404, body: '' }));
  const answered = page.waitForResponse((response) => response.status() === 404);
  await page.reload();
  await answered;
});

test('a first load over the budget', async ({ page }) => {
  const [largest] = readdirSync(scripts).sort((one, other) => statSync(path.join(scripts, other)).size - statSync(path.join(scripts, one)).size);
  const body = `${readFileSync(path.join(scripts, largest), 'utf8')}\n//${'x'.repeat(2_000_000)}`;

  await page.route(`**/_expo/static/js/web/${largest}`, (route) => route.fulfill({ contentType: 'text/javascript', body }));
  await page.reload();
  await expect(page.getByRole('heading', { name: 'Gallery', exact: true })).toBeVisible();
});
