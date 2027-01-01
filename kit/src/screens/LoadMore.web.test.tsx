import { act, screen } from '@testing-library/react';

import { listen } from '../../test/browser';
import { pass } from '../../test/clock';
import { broken, list, startDay } from '../../test/data';
import { drawPages } from '../../test/pages';
import { wakingLine } from './waking';

beforeEach(startDay);

const regions = () => ['status', 'alert'].map((name) => screen.getByTestId(`Announcer.${name}`).textContent);

test('K24 the waking line and a failure are announced', async () => {
  const drawn = await drawPages();
  const answer = drawn.server.hold(list);
  await drawn.press();
  const heard = listen('status');
  await pass(5_000);
  expect(heard).toEqual([wakingLine]);

  await answer(broken);
  await pass(0);
  expect(regions()).toEqual(['', "Couldn't load more."]);
});

test('K24 focus', async () => {
  const drawn = await drawPages({ last: 2 });
  const focused = () => [document.activeElement?.getAttribute('data-testid'), document.activeElement?.textContent];
  const press = async () => {
    const answer = drawn.server.hold(list);
    await drawn.press();

    return async (next: Parameters<typeof answer>[0]) => {
      await answer(next);
      await pass(0);
    };
  };
  act(() => screen.getByTestId('Button.fill').focus());
  expect(focused()).toEqual(['Button.fill', 'Load more']);

  const fail = await press();
  expect(focused()).toEqual(['Button.fill', 'Loading…']);
  await fail(broken);
  expect(focused()).toEqual(['Button.fill', 'Try again']);
  const succeed = await press();
  expect(focused()).toEqual(['Button.fill', 'Loading…']);

  // nothing stands in the button's place after the last page
  await succeed(drawn.pageOf(2));
  expect(focused()).toEqual(['Screen.title', 'Trips']);
});
