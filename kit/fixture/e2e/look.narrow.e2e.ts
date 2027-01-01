import { signIn, test } from '@simplegoapp/kit/e2e';
import { expect } from '@playwright/test';

import { box, button, headings, holds, keep, narrow, open, scrollScreenToEnd, sideways, windowBox } from './looks';
import { ana } from './people';

// The cases of the browser run (look.e2e.ts) that set their own window. playwright.config.ts gives this file to the
// `narrow` project alone, whose window it is: under `wide` each would only run a second time.

for (const colorScheme of ['light', 'dark'] as const) {
  test.describe(colorScheme, () => {
    test.use({ colorScheme });

    test.describe('at 320', () => {
      test.use({ viewport: narrow });

      test('E4 B1 the long confirm at 320', async ({ page }) => {
        await signIn(page, ana);
        await open(page, '/gallery', 'Gallery');
        await button(page, 'Open long confirm').click();

        const dialog = page.getByRole('dialog', { name: 'Delete all days?', exact: true });
        const confirm = button(dialog, 'Delete all days');
        await expect(confirm).toBeVisible();
        const all = await windowBox(page);
        expect(holds(all, await box(button(dialog, 'Cancel')))).toBe(true);
        expect(holds(all, await box(confirm))).toBe(true);

        await confirm.click();
        const error = dialog.getByTestId('ConfirmDialog.errorText');
        await expect(error).toHaveText("Error: Couldn't delete the days.");
        await expect(error).toBeInViewport({ ratio: 1 });
        expect(holds(all, await box(error))).toBe(true);
        // and inside the part of the dialog that scrolls
        expect(holds(await box(dialog.getByTestId('Dialog.body')), await box(error))).toBe(true);
        expect(holds(all, await box(button(dialog, 'Cancel')))).toBe(true);
        expect(holds(all, await box(confirm))).toBe(true);
        expect(await sideways(page)).toBe(0);
      });

      test('E4 B1 the toasts at 320', async ({ page }, testInfo) => {
        await signIn(page, ana);
        await open(page, '/gallery', 'Gallery');
        const panel = page.getByTestId('Toast.panel');
        const message = page.getByTestId('Toast.message');
        const all = await windowBox(page);

        await button(page, 'Show undo').click();
        await expect(message).toHaveText('Trip deleted');
        await expect(button(panel, 'Undo')).toBeInViewport({ ratio: 1 });
        await expect(panel).toHaveCSS('opacity', '1');
        expect(holds(all, await box(panel))).toBe(true);
        await keep(page, testInfo, 'toast-undo', colorScheme);
        await button(panel, 'Dismiss').click();
        await expect(panel).toHaveCount(0);

        await scrollScreenToEnd(page);
        await button(page, 'Show failed').click();
        await expect(message).toHaveText("Couldn't save your trip to Rome because you are now offline.");
        expect((await message.innerText()).length).toBe(60);
        await expect(button(panel, 'Try again')).toBeInViewport({ ratio: 1 });
        await expect(button(panel, 'Dismiss')).toBeInViewport({ ratio: 1 });
        await expect(panel).toHaveCSS('opacity', '1');
        expect(holds(all, await box(panel))).toBe(true);
        expect(await sideways(page)).toBe(0);
        await keep(page, testInfo, 'toast-failed', colorScheme);
      });

      test('E4 unreachable at 320', async ({ page }, testInfo) => {
        await page.route('**/auth/session', (route) => route.abort());
        await page.goto('/');

        await expect(page.getByTestId('ErrorState.message')).toHaveText("Couldn't reach the server.");
        await expect(page.getByRole('heading', { level: 1 })).toHaveCount(headings);
        await expect(page.getByRole('heading', { level: 1 })).toHaveText('Opening');
        await expect(button(page, 'Try again')).toBeInViewport({ ratio: 1 });
        expect(await sideways(page)).toBe(0);
        await keep(page, testInfo, 'unreachable', colorScheme);
      });

      test('E4 not found at 320', async ({ page }, testInfo) => {
        await signIn(page, ana);
        await open(page, '/nowhere', 'Not found');

        await expect(page.getByRole('heading', { level: 1 })).toHaveCount(headings);
        await expect(page.getByText("There's nothing at this address.", { exact: true })).toBeVisible();
        expect(await sideways(page)).toBe(0);
        await keep(page, testInfo, 'not-found', colorScheme);
      });

      test('E4 a long banner at 320', async ({ page }, testInfo) => {
        await signIn(page, ana);
        // the page's clock, so that the orders are old enough to be asked for again; the first answer is made here, since
        // the server's store may hold none
        await page.clock.install();
        let isDown = false;
        await page.route('**/v1/orders*', (route) => (isDown
          ? route.fulfill({
            status: 503,
            contentType: 'application/problem+json',
            body: JSON.stringify({ type: 'about:blank', title: 'Service Unavailable', status: 503 }),
          })
          : route.fulfill({ json: { items: [{ id: 'e4-1', sku: 'e4 order 1', quantity: 1, status: 'pending' }], next_cursor: '' } })));
        await open(page, '/', 'Orders');
        await expect(page.getByText('e4 order 1', { exact: true })).toBeVisible();

        isDown = true;
        await page.clock.fastForward(61_000);
        // the window's focus: the query library asks again for what is no longer fresh
        await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange', { bubbles: true })));

        const banner = page.getByTestId('Banner.root');
        const again = button(banner, 'Try again');
        // each failed try waits before the next
        await expect(async () => {
          await page.clock.fastForward(10_000);
          await expect(again).toBeVisible({ timeout: 500 });
        }).toPass();
        await expect(page.getByTestId('Banner.text')).toHaveText(/^Couldn't refresh\. Showing what was loaded at \S.*\.$/);

        const all = await windowBox(page);
        expect(holds(all, await box(banner))).toBe(true);
        expect(holds(all, await box(again))).toBe(true);
        await expect(again).toBeInViewport({ ratio: 1 });
        await expect(page.getByText('e4 order 1', { exact: true })).toBeVisible();
        expect(await sideways(page)).toBe(0);
        await keep(page, testInfo, 'long-banner', colorScheme);
      });
    });
  });
}
