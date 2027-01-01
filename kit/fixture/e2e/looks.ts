import { expect, type Locator, type Page, type TestInfo } from '@playwright/test';

// What the look files share: look.e2e.ts, which both projects run, and the two that one project runs alone.

export const narrow = { width: 320, height: 640 };
export const wide = { width: 1280, height: 800 };

/** the level-1 headings a screen may have */
export const headings = 1;

export type Box = { left: number; top: number; right: number; bottom: number; width: number; height: number };

export function heading(page: Page, title: string): Locator {
  return page.getByRole('heading', { name: title, exact: true, level: 1 });
}

export function button(within: Page | Locator, name: string): Locator {
  return within.getByRole('button', { name, exact: true });
}

export async function open(page: Page, path: string, title: string): Promise<void> {
  await page.goto(path);
  await expect(heading(page, title)).toBeVisible();
}

/** Keeps a picture of the page, or of one part of it, under `test-results/`, and attaches it to the test. */
export async function keep(of: Page | Locator, testInfo: TestInfo, screen: string, scheme: 'light' | 'dark'): Promise<void> {
  const name = `${screen}-${scheme}.png`;
  const path = testInfo.outputPath(name);
  await of.screenshot({ path });
  await testInfo.attach(name, { path, contentType: 'image/png' });
}

/** how far the document reaches past the window, sideways: 0 when nothing scrolls that way */
export function sideways(page: Page): Promise<number> {
  return page.evaluate(() => Math.max(document.documentElement.scrollWidth - window.innerWidth, 0));
}

export function box(of: Locator): Promise<Box> {
  return of.evaluate((element) => {
    const { left, top, right, bottom, width, height } = element.getBoundingClientRect();
    return { left, top, right, bottom, width, height };
  });
}

/** whether the whole of `inner` is inside `outer`, to half a pixel */
export function holds(outer: Box, inner: Box): boolean {
  return inner.left >= outer.left - 0.5 && inner.top >= outer.top - 0.5
    && inner.right <= outer.right + 0.5 && inner.bottom <= outer.bottom + 0.5;
}

export async function windowBox(page: Page): Promise<Box> {
  const { width, height } = await page.evaluate(() => ({ width: window.innerWidth, height: window.innerHeight }));
  return { left: 0, top: 0, right: width, bottom: height, width, height };
}

/** the part of the screen in view that scrolls down */
export function scroller(page: Page): Locator {
  return page.getByTestId('Screen.root').filter({ visible: true }).locator('*').filter({ visible: true })
    .and(page.locator('[data-e4-scrolls]'));
}

/** Marks what scrolls down on the screen in view, so that `scroller` finds it, and puts it at its end. */
export async function scrollScreenToEnd(page: Page): Promise<number> {
  await page.evaluate(() => {
    for (const element of document.querySelectorAll<HTMLElement>('[data-testid="Screen.root"] *')) {
      const scrolls = element.checkVisibility() && /auto|scroll/.test(getComputedStyle(element).overflowY)
        && element.scrollHeight > element.clientHeight;
      element.toggleAttribute('data-e4-scrolls', scrolls);
    }
  });
  await expect(scroller(page)).toHaveCount(1);

  return scroller(page).evaluate((element) => {
    element.scrollTop = element.scrollHeight;
    return element.scrollTop;
  });
}
