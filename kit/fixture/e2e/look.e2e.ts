import { signIn, test } from '@simplegoapp/kit/e2e';
import { expect, type Locator, type Page, type TestInfo } from '@playwright/test';

import { ana } from './people';

// The UI standard's browser run (B1) and the app client design's own cases (E4), in headless Chromium. Nothing here is
// evidence of a phone or of Safari.

const narrow = { width: 320, height: 640 };
const wide = { width: 1280, height: 800 };

/** the level-1 headings a screen may have */
const headings = 1;
/** the smallest box of a button or a link, each way */
const target = 44;
/** from the press to focus on the chosen option of the 50-option `Select`; a failure changes the kit, never the number */
const selectLimit = 500;

/** the screens B1 is made over; the first is drawn for a person who is signed out */
const screens = [
  { name: 'signin', path: '/signin', title: 'Sign in' },
  { name: 'gallery', path: '/gallery', title: 'Gallery' },
  { name: 'long-list', path: '/long-list', title: 'Long list' },
  { name: 'account', path: '/account', title: 'Account' },
  { name: 'broken', path: '/broken', title: 'Something went wrong' },
] as const;

type Shown = (typeof screens)[number];
type Box = { left: number; top: number; right: number; bottom: number; width: number; height: number };

function heading(page: Page, title: string): Locator {
  return page.getByRole('heading', { name: title, exact: true, level: 1 });
}

function button(within: Page | Locator, name: string): Locator {
  return within.getByRole('button', { name, exact: true });
}

async function open(page: Page, path: string, title: string): Promise<void> {
  await page.goto(path);
  await expect(heading(page, title)).toBeVisible();
}

/** Opens each screen in turn, the sign-in screen before the sign-in, and calls `check` on it. */
async function eachScreen(page: Page, check: (screen: Shown) => Promise<void>): Promise<void> {
  for (const screen of screens) {
    await open(page, screen.path, screen.title);
    await check(screen);
    if (screen.name === 'signin') await signIn(page, ana);
  }
}

/** Keeps a picture of the page, or of one part of it, under `test-results/`, and attaches it to the test. */
async function keep(of: Page | Locator, testInfo: TestInfo, screen: string, scheme: 'light' | 'dark'): Promise<void> {
  const name = `${screen}-${scheme}.png`;
  const path = testInfo.outputPath(name);
  await of.screenshot({ path });
  await testInfo.attach(name, { path, contentType: 'image/png' });
}

/** how far the document reaches past the window, sideways: 0 when nothing scrolls that way */
function sideways(page: Page): Promise<number> {
  return page.evaluate(() => Math.max(document.documentElement.scrollWidth - window.innerWidth, 0));
}

function box(of: Locator): Promise<Box> {
  return of.evaluate((element) => {
    const { left, top, right, bottom, width, height } = element.getBoundingClientRect();
    return { left, top, right, bottom, width, height };
  });
}

/** whether the whole of `inner` is inside `outer`, to half a pixel */
function holds(outer: Box, inner: Box): boolean {
  return inner.left >= outer.left - 0.5 && inner.top >= outer.top - 0.5
    && inner.right <= outer.right + 0.5 && inner.bottom <= outer.bottom + 0.5;
}

async function windowBox(page: Page): Promise<Box> {
  const { width, height } = await page.evaluate(() => ({ width: window.innerWidth, height: window.innerHeight }));
  return { left: 0, top: 0, right: width, bottom: height, width, height };
}

/** Scrolls the window, and everything on the page that scrolls down, to its end. Answers how many of them moved. */
function scrollToEnd(page: Page): Promise<number> {
  return page.evaluate(() => {
    window.scrollTo(0, document.documentElement.scrollHeight);
    let moved = window.scrollY > 0 ? 1 : 0;
    for (const element of document.querySelectorAll<HTMLElement>('body *')) {
      if (!element.checkVisibility() || !/auto|scroll/.test(getComputedStyle(element).overflowY)) continue;

      element.scrollTop = element.scrollHeight;
      if (element.scrollTop > 0) moved += 1;
    }

    return moved;
  });
}

/** the part of the screen in view that scrolls down */
function scroller(page: Page): Locator {
  return page.getByTestId('Screen.root').filter({ visible: true }).locator('*').filter({ visible: true })
    .and(page.locator('[data-e4-scrolls]'));
}

/** Marks what scrolls down on the screen in view, so that `scroller` finds it, and puts it at its end. */
async function scrollScreenToEnd(page: Page): Promise<number> {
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

/** The end of a list that draws its rows as it is scrolled: where two scrolls in a row leave it. */
async function settleAtEnd(page: Page): Promise<number> {
  let end = -1;
  await expect(async () => {
    const before = end;
    end = await scrollScreenToEnd(page);
    await page.waitForTimeout(250);
    expect(await scrollTop(page)).toBe(before);
  }).toPass();

  return end;
}

function scrollTop(page: Page): Promise<number> {
  return scroller(page).evaluate((element) => element.scrollTop);
}

function title(page: Page): Locator {
  return page.getByTestId('Screen.title').filter({ visible: true });
}

/** Keeps every answer of `address` back until `release()`. */
async function hold(page: Page, address: string): Promise<{ release(): void }> {
  let release = (): void => {};
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(address, async (route) => {
    await gate;
    await route.continue().catch(() => {});
  });

  return { release };
}

/** what a control looks like now: the colours and the outline of it and of all it holds */
function look(control: Locator): Promise<string> {
  return control.evaluate((element) => [element, ...element.querySelectorAll('*')].map((part) => {
    const { backgroundColor, color, outlineStyle, outlineWidth, outlineColor } = getComputedStyle(part);
    return [backgroundColor, color, outlineStyle, outlineWidth, outlineColor].join(' ');
  }).join(' | '));
}

/** the focused control's box with its ring: the outline and the gap before it */
function ringBox(page: Page): Promise<Box & { ring: number }> {
  return page.evaluate(() => {
    const focused = document.activeElement!;
    const { outlineStyle, outlineWidth, outlineOffset } = getComputedStyle(focused);
    const ring = outlineStyle === 'none' ? 0 : parseFloat(outlineWidth);
    const reach = ring + parseFloat(outlineOffset);
    const { left, top, right, bottom } = focused.getBoundingClientRect();

    return {
      ring, left: left - reach, top: top - reach, right: right + reach, bottom: bottom + reach,
      width: right - left + 2 * reach, height: bottom - top + 2 * reach,
    };
  });
}

/** Presses Tab from the title to the end of the page, and answers what took focus, beside what the document holds. */
async function tabThrough(page: Page): Promise<{ took: string[]; holds: string[] }> {
  const stops = await page.evaluate(() => {
    const nameOf = (element: HTMLElement): string => [
      element.getAttribute('role') ?? element.tagName.toLowerCase(),
      element.getAttribute('aria-label') ?? element.innerText.trim().replace(/\s+/g, ' ')
        ?? '',
    ].join(' ').trim();
    const start = [...document.querySelectorAll<HTMLElement>('[data-testid="Screen.title"]')].find((element) => element.checkVisibility())!;
    const all = [...document.querySelectorAll<HTMLElement>('a[href], button, input, select, textarea, [tabindex]')]
      .filter((element) => element.tabIndex >= 0 && !element.matches(':disabled') && element.checkVisibility()
        && (start.compareDocumentPosition(element) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0);
    Object.assign(window, { e4Stops: all, e4NameOf: nameOf });

    return all.map((element, index) => `${index} ${nameOf(element)}`);
  });

  const took: string[] = [];
  // a date or a time input is several presses long
  for (let presses = 0; presses < stops.length * 6; presses += 1) {
    await page.keyboard.press('Tab');
    const now = await page.evaluate(() => {
      const { e4Stops, e4NameOf } = window as unknown as { e4Stops: Element[]; e4NameOf: (element: Element) => string };
      const focused = document.activeElement!;
      const index = e4Stops.indexOf(focused);

      return { index, name: `${index} ${e4NameOf(focused)}` };
    });
    if (took.at(-1) === now.name) continue;
    // past the last, focus leaves the screen: for the browser's own bar, and then the page's start
    if (now.index === -1 && took.length >= stops.length) break;

    took.push(now.name);
    if (took.length > stops.length) break;
  }

  return { took, holds: stops };
}

for (const colorScheme of ['light', 'dark'] as const) {
  test.describe(colorScheme, () => {
    test.use({ colorScheme });

    test('E4 B1 no sideways scroll', async ({ page }, testInfo) => {
      await eachScreen(page, async ({ name }) => {
        expect(await sideways(page), name).toBe(0);
        // the scheme this run asked for is the one that was drawn
        const isDark = await page.getByTestId('Screen.root').filter({ visible: true }).evaluate((root) => {
          const [red, green, blue] = getComputedStyle(root).backgroundColor.match(/\d+/g)!.map(Number);
          return red + green + blue < 3 * 128;
        });
        expect(isDark, name).toBe(colorScheme === 'dark');
        await keep(page, testInfo, name, colorScheme);
      });
    });

    test('E4 B1 the header stays at the top', async ({ page }) => {
      await eachScreen(page, async ({ name }) => {
        const moved = await scrollToEnd(page);
        // the Gallery and the long list are longer than either window
        if (name === 'gallery' || name === 'long-list') expect(moved, name).toBeGreaterThan(0);

        expect((await box(page.getByTestId('Header.root'))).top, name).toBe(0);
        expect(await page.evaluate(() => window.scrollY), name).toBe(0);
      });
    });

    test('E4 B1 the scroll position is kept', async ({ page }) => {
      await signIn(page, ana);

      // the Gallery, a toast and the browser's Back
      await open(page, '/gallery', 'Gallery');
      const end = await scrollScreenToEnd(page);
      expect(end).toBeGreaterThan(0);

      await button(page, 'Show failed').click();
      await expect(page.getByTestId('Toast.message')).toHaveText("Couldn't save your trip to Rome because you are now offline.");
      await button(page, 'Dismiss').click();
      await expect(page.getByTestId('Toast.message')).toHaveCount(0);
      expect(await scrollTop(page)).toBe(end);
      await expect(title(page)).toBeFocused();

      await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Account', exact: true }).click();
      await expect(heading(page, 'Account')).toBeVisible();
      await page.goBack();
      await expect(heading(page, 'Gallery')).toBeVisible();
      expect(await scrollTop(page)).toBe(end);
      await expect(title(page)).toBeFocused();

      // "Back": the Gallery's leads to the orders, and no screen's leads to the Gallery, so the list is the scrolled screen.
      // Its rows are answered here: an order made on the server would stay in the store the other files read.
      const items = Array.from({ length: 30 }, (_, n) => ({ id: `e4-${n + 1}`, sku: `e4 order ${n + 1}`, quantity: 1, status: 'pending' }));
      await page.route('**/v1/orders*', (route) => route.fulfill({ json: { items, next_cursor: '' } }));

      await open(page, '/', 'Orders');
      const listEnd = await settleAtEnd(page);
      await expect(page.getByText('e4 order 30', { exact: true })).toBeInViewport();
      expect(listEnd).toBeGreaterThan(0);

      await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Gallery', exact: true }).click();
      await expect(heading(page, 'Gallery')).toBeVisible();
      await page.getByRole('link', { name: 'Back', exact: true }).click();
      await expect(heading(page, 'Orders')).toBeVisible();
      expect(await scrollTop(page)).toBe(listEnd);
      await expect(title(page)).toBeFocused();
    });

    test('E4 B1 the long list scrolls inside itself', async ({ page }) => {
      await signIn(page, ana);
      await open(page, '/long-list', 'Long list');

      const more = button(page, 'Load more');
      // the list draws its rows as it is scrolled, so its end moves until the last row is there
      await expect(async () => {
        expect(await scrollScreenToEnd(page)).toBeGreaterThan(0);
        await expect(page.getByText('Row 51', { exact: true })).toBeInViewport({ timeout: 500 });
        await expect(more).toBeInViewport({ ratio: 1, timeout: 500 });
      }).toPass();

      const page1 = await page.evaluate(() => ({ height: document.documentElement.scrollHeight, window: window.innerHeight, y: window.scrollY }));
      expect(page1.height).toBeLessThanOrEqual(page1.window);
      expect(page1.y).toBe(0);
      expect(await sideways(page)).toBe(0);

      // and with twice the rows
      await more.click();
      await expect(async () => {
        await scrollScreenToEnd(page);
        await expect(page.getByText('Row 102', { exact: true })).toBeInViewport({ timeout: 500 });
        await expect(more).toBeInViewport({ ratio: 1, timeout: 500 });
      }).toPass();
      expect(await page.evaluate(() => document.documentElement.scrollHeight)).toBeLessThanOrEqual(page1.window);
    });

    test('E4 B1 one level-1 heading', async ({ page }) => {
      await eachScreen(page, async ({ name, title: words }) => {
        const all = page.getByRole('heading', { level: 1 });
        await expect(all, name).toHaveCount(headings);
        await expect(all.first(), name).toHaveText(words);
        if (name !== 'broken') return;

        // drawn by ScreenError, under the app's header, with nothing of what threw
        const header = await box(page.getByTestId('Header.root'));
        expect((await box(all.first())).top).toBeGreaterThanOrEqual(header.bottom);
        expect(await page.content()).not.toContain('DateField');
      });
    });

    test('E4 B1 every button and link box is at least 44 by 44', async ({ page }) => {
      await eachScreen(page, async ({ name }) => {
        const small = await page.evaluate((least) => {
          const boxes = [...document.querySelectorAll<HTMLElement>('button, [role="button"], a[href], [role="link"]')];

          return boxes.filter((element) => element.checkVisibility()).flatMap((element) => {
            const { width, height } = element.getBoundingClientRect();
            const words = element.getAttribute('aria-label') ?? element.innerText.trim();
            return width >= least && height >= least ? [] : [`${words}: ${width} by ${height}`];
          });
        }, target);
        expect(small, name).toEqual([]);

        const count = await page.locator('button, [role="button"], a[href], [role="link"]').filter({ visible: true }).count();
        expect(count, name).toBeGreaterThan(0);
      });
    });

    test('E4 B1 the keyboard', async ({ page }) => {
      await signIn(page, ana);
      await open(page, '/gallery', 'Gallery');
      const isWide = page.viewportSize()!.width >= wide.width;

      // Hover, Pressed and Focus, on the first live button
      const save = button(page, 'Save trip').first();
      await page.mouse.move(1, 320);
      const rest = await look(save);
      await save.hover();
      const hovered = await look(save);
      expect(hovered).not.toBe(rest);
      await page.mouse.down();
      const pressed = await look(save);
      expect(pressed).not.toBe(hovered);
      expect(pressed).not.toBe(rest);
      await page.mouse.up();
      await page.mouse.move(1, 320);

      // from the text before it, so that the focus is the keyboard's
      await page.getByText('Presses: 1', { exact: true }).click();
      await expect(save).not.toBeFocused();
      await page.keyboard.press('Tab');
      await expect(save).toBeFocused();
      const focused = await look(save);
      expect(focused).not.toBe(rest);
      expect((await ringBox(page)).ring).toBeGreaterThan(0);

      // the Tab order is the document's
      await title(page).focus();
      const { took, holds: stops } = await tabThrough(page);
      expect(stops.length).toBeGreaterThan(40);
      expect(took).toEqual(stops);

      // a ChoiceDialog's list and "Cancel"
      await button(page, 'Open choices').focus();
      await page.keyboard.press('Enter');
      const choices = page.getByRole('dialog', { name: 'Move Breakfast', exact: true });
      const option = (name: string): Locator => choices.getByRole('option', { name, exact: true });
      await expect(option('Tuesday')).toBeFocused();
      await expect(option('Tuesday')).toHaveAttribute('aria-selected', 'true');
      await page.keyboard.press('ArrowDown');
      await expect(option('Wednesday')).toBeFocused();
      await page.keyboard.press('Tab');
      await expect(button(choices, 'Cancel')).toBeFocused();
      await page.keyboard.press('Shift+Tab');
      await expect(option('Wednesday')).toBeFocused();
      await page.keyboard.press('End');
      await expect(option('Friday')).toBeFocused();
      await page.keyboard.press('Home');
      await expect(option('Monday')).toBeFocused();
      await page.keyboard.press('Tab');
      await page.keyboard.press('Enter');
      await expect(choices).toHaveCount(0);
      await expect(button(page, 'Open choices')).toBeFocused();

      // the columns: in a wide window a region the keyboard scrolls, with a ring of its own
      await page.getByText('A card', { exact: true }).click();
      await page.keyboard.press('Tab');
      const region = page.getByRole('region', { name: 'Days', exact: true });
      if (isWide) {
        await expect(region).toBeFocused();
        expect((await ringBox(page)).ring).toBeGreaterThan(0);
        expect(holds(await windowBox(page), await ringBox(page))).toBe(true);
        await page.keyboard.press('Tab');
      } else {
        await expect(region).toHaveCount(0);
      }

      // the button at the top left of the first column, with the whole of its ring (DSN-23)
      const first = button(page, 'Add to Monday');
      await expect(first).toBeFocused();
      const ring = await ringBox(page);
      expect(ring.ring).toBeGreaterThan(0);
      expect(holds(await windowBox(page), ring)).toBe(true);
      // the region clips at its edge, and narrow there is none: the ring is then clear of the screen's own edge
      const clips = isWide ? region : page.getByTestId('Screen.content').filter({ visible: true });
      expect(holds(await box(clips), ring)).toBe(true);
    });

    test('E4 B1 a confirming button keeps focus while busy', async ({ page }) => {
      await signIn(page, ana);
      await open(page, '/account', 'Account');
      const held = await hold(page, '**/auth/signout-all');

      await button(page, 'Sign out everywhere').focus();
      await page.keyboard.press('Enter');
      const dialog = page.getByRole('dialog', { name: 'Sign out everywhere?', exact: true });
      await expect(dialog).toBeVisible();
      const confirm = button(dialog, 'Sign out everywhere');
      for (let presses = 0; presses < 4 && !await confirm.evaluate((element) => element === document.activeElement); presses += 1) {
        await page.keyboard.press('Tab');
      }
      await expect(confirm).toBeFocused();
      await page.keyboard.press('Enter');

      const busy = dialog.locator('[aria-busy="true"]');
      await expect(busy).toHaveText('Signing out…');
      await expect(busy).toHaveAttribute('aria-disabled', 'true');
      await expect(busy).toBeFocused();

      held.release();
      await expect(button(page, 'Continue with Google')).toBeVisible();
    });

    test('E4 B1 the 50-option Select', async ({ page }, testInfo) => {
      await signIn(page, ana);
      await open(page, '/gallery', 'Gallery');

      // the page's own clock, from the press to the focus
      await page.evaluate(() => {
        const timed: { pressed?: number; opened?: number } = {};
        Object.assign(window, { e4Timed: timed });
        document.addEventListener('click', () => {
          timed.pressed ??= performance.now();
        }, { capture: true, once: true });
        document.addEventListener('focusin', () => {
          const focused = document.activeElement;
          if (timed.pressed === undefined || timed.opened !== undefined || focused?.getAttribute('role') !== 'option') return;
          if (focused.getAttribute('aria-selected') === 'true') timed.opened = performance.now() - timed.pressed;
        });
      });
      await button(page, 'One of fifty Stop 45').click();

      const dialog = page.getByRole('dialog', { name: 'One of fifty', exact: true });
      const chosen = dialog.getByRole('option', { name: 'Stop 45', exact: true });
      await expect(chosen).toBeFocused();
      const took = await page.evaluate(() => (window as unknown as { e4Timed: { opened?: number } }).e4Timed.opened ?? Infinity);
      const line = `the 50-option Select took ${Math.round(took)} ms from the press to focus on its 45th option`;
      console.log(`E4 ${line} (${testInfo.project.name}, ${colorScheme}; the limit is ${selectLimit} ms)`);
      testInfo.annotations.push({ type: 'select-open', description: line });

      await expect(dialog.getByRole('option')).toHaveCount(50);
      await expect(chosen).toHaveAttribute('aria-selected', 'true');
      await expect(chosen).toBeInViewport({ ratio: 1 });
      expect(holds(await box(dialog.getByTestId('Dialog.body')), await box(chosen))).toBe(true);
      expect(took).toBeLessThanOrEqual(selectLimit);
    });

    test('E4 B1 the current link', async ({ page }, testInfo) => {
      await signIn(page, ana);
      await open(page, '/gallery', 'Gallery');

      const current = page.getByRole('navigation', { name: 'Main' }).locator('[aria-current]');
      await expect(current).toHaveCount(1);
      await expect(current).toHaveText('Gallery');
      await expect(current).toHaveAttribute('aria-current', 'page');
      await expect(page.getByTestId('Header.name')).toBeInViewport({ ratio: 1 });
      await keep(page.getByTestId('Header.root'), testInfo, 'header', colorScheme);
    });

    test("E4 B1 the date field's font", async ({ page }) => {
      await signIn(page, ana);
      await open(page, '/gallery', 'Gallery');

      const font = (input: Locator): Promise<string> => input.evaluate((element) => getComputedStyle(element).fontFamily);
      const text = page.getByLabel('City', { exact: true });
      const date = page.getByLabel('Start day', { exact: true });
      const time = page.getByLabel('Leaves at', { exact: true });
      expect(await text.evaluate((element) => element instanceof HTMLInputElement && element.type)).toBe('text');
      await expect(date).toHaveAttribute('type', 'date');
      await expect(time).toHaveAttribute('type', 'time');

      expect(await font(text)).not.toBe('');
      expect(await font(date)).toBe(await font(text));
      expect(await font(time)).toBe(await font(text));
    });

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
