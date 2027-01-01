import { signIn, test } from '@simplegoapp/kit/e2e';
import { expect, type BrowserContext, type Page, type Route } from '@playwright/test';

import { ana, ben } from './people';

const orders = '**/v1/orders*';

/** the pages whose orders answer is kept back, each with what lets it go */
const held = new WeakMap<Page, Promise<void>>();

/**
 * Every caller gets the same sample orders from this server, so each page of the context is answered one order named
 * for the person its cookies belong to at that moment, or `401` for nobody.
 */
async function answerOrders(context: BrowserContext): Promise<void> {
  await context.route(orders, async (route: Route) => {
    const page = route.request().frame().page();
    try {
      await held.get(page);
      const session = await context.request.get('/auth/session', { headers: { 'Sec-Fetch-Site': 'same-origin' } });
      if (session.status() === 401) return await route.fulfill({ status: 401 });

      const { email } = await session.json();
      const items = [{ id: `order-of-${email}`, sku: `order of ${email}`, quantity: 1, status: 'pending' }];
      await route.fulfill({ json: { items, next_cursor: '' } });
    } catch {
      // the page left, or the test ended, before its answer
    }
  });
}

/** Keeps that page's next orders answer back until `release()`. */
function holdOrders(page: Page): { release(): void } {
  let release = (): void => {};
  held.set(page, new Promise<void>((resolve) => {
    release = resolve;
  }));

  return {
    release: () => {
      held.delete(page);
      release();
    },
  };
}

function orderOf(page: Page, { email }: { email: string }) {
  return page.getByText(`order of ${email}`, { exact: true });
}

function continueWithGoogle(page: Page) {
  return page.getByRole('button', { name: 'Continue with Google', exact: true });
}

function address(page: Page): string {
  const { pathname, search } = new URL(page.url());
  return pathname + search;
}

test('E5 another person, with no sign-out before them', async ({ page: a, context }) => {
  await answerOrders(context);
  await signIn(a, ana);
  const b = await context.newPage();
  await b.goto('/?keep=1');
  await expect(orderOf(b, ana)).toBeVisible();

  // a first check's 401 tells no tab
  await context.clearCookies();
  await a.reload();
  await expect(continueWithGoogle(a)).toBeVisible();
  await expect(orderOf(b, ana)).toBeVisible();
  expect(address(b)).toBe('/?keep=1');

  const hold = holdOrders(b);
  await signIn(a, ben);

  // while the answer is held back
  await expect(orderOf(b, ana)).toHaveCount(0);
  await expect(b).toHaveURL(new URL('/', a.url()).href);
  await expect(b.getByTestId('LoadingState.label').filter({ hasText: /^Loading orders…$/ })).toBeVisible();
  await expect(orderOf(b, ana)).toHaveCount(0);
  await expect(orderOf(b, ben)).toHaveCount(0);

  hold.release();
  await expect(orderOf(b, ben)).toBeVisible();
  await expect(orderOf(b, ana)).toHaveCount(0);

  await b.goto('/account');
  await expect(b.getByText(`Signed in as ${ben.email}`, { exact: true })).toBeVisible();
});

test('E5 a sign-out', async ({ page: a, context }) => {
  await answerOrders(context);
  await signIn(a, ana);
  await expect(orderOf(a, ana)).toBeVisible();
  const b = await context.newPage();
  await b.goto('/');
  await expect(orderOf(b, ana)).toBeVisible();

  // from before the press, the second page can ask the server nothing
  await b.route('**/auth/session', (route) => route.abort());

  await a.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Account', exact: true }).click();
  await a.getByRole('button', { name: 'Sign out', exact: true }).click();
  await expect(continueWithGoogle(a)).toBeVisible();
  expect(address(a)).toBe('/');

  await a.goBack();
  await expect(continueWithGoogle(a)).toBeVisible();
  await expect(orderOf(a, ana)).toHaveCount(0);

  await expect(continueWithGoogle(b)).toBeVisible();
  await expect(orderOf(b, ana)).toHaveCount(0);
});

test('E5 a sign-out in another browser', async ({ page, context, browser, baseURL }) => {
  await answerOrders(context);
  await signIn(page, ana);
  await page.goto('/?keep=1');
  await expect(orderOf(page, ana)).toBeVisible();

  const other = await browser.newContext({ baseURL });
  try {
    const elsewhere = await other.newPage();
    await signIn(elsewhere, ana);
    await elsewhere.goto('/account');
    await elsewhere.getByRole('button', { name: 'Sign out everywhere', exact: true }).click();
    const dialog = elsewhere.getByRole('dialog', { name: 'Sign out everywhere?', exact: true });
    await expect(dialog).toBeVisible();
    await dialog.getByRole('button', { name: 'Sign out everywhere', exact: true }).click();
    await expect(continueWithGoogle(elsewhere)).toBeVisible();
  } finally {
    await other.close();
  }

  // nothing tells the first browser
  await page.waitForTimeout(2000);
  await expect(orderOf(page, ana)).toBeVisible();
  await expect(continueWithGoogle(page)).toHaveCount(0);

  // the tab comes back into view
  expect(await page.evaluate(() => document.visibilityState)).toBe('visible');
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));

  await expect(continueWithGoogle(page)).toBeVisible();
  await expect(page.getByTestId('Banner.text')).toHaveText('Signed out. Sign in again to carry on.');
  await expect(orderOf(page, ana)).toHaveCount(0);
  expect(address(page)).toBe('/?keep=1');

  await signIn(page, ana);
  await expect(orderOf(page, ana)).toBeVisible();
  expect(address(page)).toBe('/?keep=1');
});
