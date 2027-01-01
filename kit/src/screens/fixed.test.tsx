import { Platform } from 'react-native';

import { drawSignedIn } from '../../test/client';
import { holdClock } from '../../test/clock';
import { NotFoundScreen, WebOnlyScreen } from '.';

beforeEach(holdClock);

const Notes = () => <WebOnlyScreen title="Notes" back={{ href: '/account' }} />;

test('K17 web only', async () => {
  const drawn = await drawSignedIn({ start: '/notes', routes: { notes: Notes } });

  expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Notes']);
  if (Platform.OS === 'web') expect(document.title).toBe('Web only — Fixture');
  expect([drawn.count('Text'), drawn.text('Text')]).toEqual([1, 'This screen is on the web. Open the app in a browser to use it.']);
  expect([drawn.count('Button.root'), drawn.text('LinkButton.label')]).toEqual([0, 'Back']);

  await drawn.press('LinkButton.fill');
  expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Account']);
});

test('K17 not found', async () => {
  const drawn = await drawSignedIn({ start: '/nowhere', routes: { '+not-found': NotFoundScreen } });

  expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Not found']);
  expect([drawn.count('Text'), drawn.text('Text')]).toEqual([1, "There's nothing at this address."]);
  expect(['ErrorState.icon', 'Button.root'].map(drawn.count)).toEqual([0, 0]);

  expect(drawn.text('LinkButton.label')).toBe('Back');
  await drawn.press('LinkButton.fill');
  expect([drawn.count('Screen.title'), drawn.text('Screen.title')]).toEqual([1, 'Trips']);
});
