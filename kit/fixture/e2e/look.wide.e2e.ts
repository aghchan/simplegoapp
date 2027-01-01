import { signIn, test } from '@simplegoapp/kit/e2e';
import { expect } from '@playwright/test';

import { box, button, open, wide } from './looks';
import { ana } from './people';

// The cases of the browser run (look.e2e.ts) that set their own window. playwright.config.ts gives this file to the
// `wide` project alone, whose window it is: under `narrow` each would only run a second time.

for (const colorScheme of ['light', 'dark'] as const) {
  test.describe(colorScheme, () => {
    test.use({ colorScheme });

    test.describe('at 1280', () => {
      test.use({ viewport: wide });

      test('E4 B1 widths at 1280', async ({ page }) => {
        await signIn(page, ana);
        await open(page, '/gallery', 'Gallery');

        const add = button(page, 'Add a day');
        const column = page.getByTestId('Stack').filter({ has: add }).last();
        await expect(column.locator('> *')).toHaveCount(4);
        const { width } = await box(column);
        expect(width).toBeGreaterThan(600);

        expect((await box(add)).width).toBeLessThan(width / 2);
        expect((await box(page.getByLabel('City', { exact: true }))).width).toBe(width);
        expect((await box(column.getByRole('link', { name: 'All trips Opens the first screen', exact: true }))).width).toBe(width);
        expect((await box(button(column, 'A row that is a button'))).width).toBe(width);
      });
    });
  });
}
