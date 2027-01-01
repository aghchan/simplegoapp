import { signIn, test } from '@simplegoapp/kit/e2e';
import { expect, type Browser, type Page, type Request } from '@playwright/test';

import { ana } from './people';

const sentences = {
  expired: 'That sign-in expired. Try again.',
  denied: "Google didn't finish the sign-in. Try again.",
  unavailable: "Sign-in isn't available right now. Try again in a minute.",
  restart: "The sign-in didn't start. Try again.",
  invalid_request: 'Something went wrong. Try again.',
  not_allowed: "This Google account can't use this app. Sign in with a different account.",
};

function continueWithGoogle(page: Page) {
  return page.getByRole('button', { name: 'Continue with Google', exact: true });
}

function banner(page: Page) {
  return page.getByTestId('Banner.text');
}

function heading(page: Page, title: string) {
  return page.getByRole('heading', { name: title, exact: true });
}

function address(page: Page): string {
  const { pathname, search } = new URL(page.url());
  return pathname + search;
}

type Kept = Awaited<ReturnType<ReturnType<Page['context']>['cookies']>>;

/** What `GET /auth/session` answers a context of its own that holds these cookies. Nothing of them is printed. */
async function sessionStatus(browser: Browser, cookies: Kept): Promise<number> {
  const context = await browser.newContext({ extraHTTPHeaders: { 'Sec-Fetch-Site': 'same-origin' } });
  try {
    await context.addCookies(cookies);
    return (await context.request.get('/auth/session')).status();
  } finally {
    await context.close();
  }
}

test('E1 sign in, the orders, sign out', async ({ page, browser }, testInfo) => {
  test.setTimeout(120_000);

  // 1
  await page.goto('/account');
  await expect(continueWithGoogle(page)).toBeVisible();
  expect(address(page)).toBe('/account');

  // 2
  await signIn(page, ana);
  await expect(page).toHaveURL(/\/account$/);
  await expect(page.getByText(`Signed in as ${ana.email}`, { exact: true })).toBeVisible();

  // 3: both sizes write to one store, so the run's orders are told by a sku of their own
  const skus = Array.from({ length: 21 }, (_, n) => `e1-${testInfo.project.name}-${Date.now()}-${n + 1}`);
  const made = await page.evaluate(async (all) => {
    const answers: { status: number; id: string }[] = [];
    for (const sku of all) {
      const answer = await fetch('/v1/orders', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ sku, quantity: 1 }),
      });
      answers.push({ status: answer.status, id: answer.status === 201 ? (await answer.json()).id : '' });
    }

    return answers;
  }, skus);
  expect(made.map(({ status }) => status)).toEqual(skus.map(() => 201));
  const ids = made.map(({ id }) => id);
  expect(new Set(ids).size).toBe(21);

  // 4
  const isList = (request: Request) => request.method() === 'GET' && new URL(request.url()).pathname === '/v1/orders';
  const asked: URL[] = [];
  page.on('request', (request) => {
    if (isList(request)) asked.push(new URL(request.url()));
  });
  const first = page.getByText(skus[0], { exact: true });
  const last = page.getByText(skus[20], { exact: true });
  const more = page.getByRole('button', { name: 'Load more', exact: true });

  const opened = page.waitForResponse((response) => isList(response.request()));
  await page.goto('/');
  let before: { items: { id: string }[]; next_cursor: string } = await (await opened).json();
  await expect(heading(page, 'Orders')).toBeVisible();
  await expect(more).toBeVisible();
  await expect(last).toHaveCount(0);
  expect(before.items.map(({ id }) => id)).not.toContain(ids[20]);

  let sawFirst = await first.count() > 0;
  let presses = 0;
  while (before.next_cursor) {
    expect(presses, 'presses of "Load more"').toBeLessThan(40);
    const count = asked.length;
    const answered = page.waitForResponse((response) => isList(response.request()));
    await more.click();
    presses += 1;

    const answer = await answered;
    const { searchParams } = new URL(answer.url());
    expect(searchParams.get('limit')).toBe('20');
    expect(searchParams.get('cursor')).toBe(before.next_cursor);
    before = await answer.json();

    // the button is busy under another name until the page is drawn, and gone after the last
    await expect(more).toHaveCount(before.next_cursor ? 1 : 0);
    expect(asked.length - count, 'requests of one press').toBe(1);
    sawFirst ||= await first.count() > 0;
  }
  expect(presses).toBeGreaterThan(0);
  await expect(more).toHaveCount(0);
  await last.scrollIntoViewIfNeeded();
  await expect(last).toBeVisible();
  expect(sawFirst, "the first of this run's orders was drawn").toBe(true);

  // 5
  await page.goto('/account');
  const kept = await page.context().cookies();
  expect(await sessionStatus(browser, kept)).toBe(200);

  await page.getByRole('button', { name: 'Sign out', exact: true }).click();
  await expect(continueWithGoogle(page)).toBeVisible();
  expect(address(page)).toBe('/');
  expect(await sessionStatus(browser, kept)).toBe(401);
});

test("E2 each reason's banner", async ({ page }) => {
  for (const [reason, sentence] of [...Object.entries(sentences), ['nonsense', sentences.unavailable]]) {
    await test.step(reason, async () => {
      await page.goto(`/signin?error=${reason}`);

      await expect(banner(page)).toHaveText(`Couldn't sign in. ${sentence}`);
      await expect(continueWithGoogle(page)).toBeVisible();
    });
  }
});

test('E2 a made-up return', async ({ page }) => {
  await page.goto('/auth/web/callback?code=x&state=y');

  await expect(banner(page)).toHaveText(`Couldn't sign in. ${sentences.expired}`);
  await expect(continueWithGoogle(page)).toBeVisible();

  await signIn(page, ana);
  await expect(banner(page)).toHaveCount(0);
});

test('E2 a return to another site', async ({ page, baseURL }) => {
  await signIn(page, ana);

  await page.goto('/signin?return=//evil.example');

  await expect(heading(page, 'Orders')).toBeVisible();
  expect(page.url()).toBe(`${new URL(baseURL!).origin}/`);
});

test('E2 the server cannot be reached', async ({ page }) => {
  const session = '**/auth/session';
  const unreachable = page.getByTestId('ErrorState.message').filter({ hasText: /^Couldn't reach the server\.$/ });
  const tryAgain = page.getByRole('button', { name: 'Try again', exact: true });
  const checking = page.getByTestId('LoadingState.label').filter({ hasText: /^Checking sign-in…$/ });

  await page.route(session, (route) => route.abort());
  await page.goto('/');
  await expect(unreachable).toBeVisible();
  await expect(tryAgain).toBeVisible();

  // the next answer is held back
  let release = (): void => {};
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.unroute(session);
  await page.route(session, async (route) => {
    await held;
    await route.abort();
  });
  await tryAgain.click();
  await expect(checking).toBeVisible();
  await expect(unreachable).toHaveCount(0);

  release();
  await expect(unreachable).toBeVisible();
  await expect(checking).toHaveCount(0);

  await page.unroute(session);
  await tryAgain.click();
  await expect(continueWithGoogle(page)).toBeVisible();
  await expect(unreachable).toHaveCount(0);
});
