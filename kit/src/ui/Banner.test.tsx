import { draw } from '../../test/draw';
import { Banner, UIProvider } from '.';

const onPress = jest.fn();
const drawBanner = (props: Parameters<typeof Banner>[0]) =>
  draw(<UIProvider appName="App"><Banner {...props} /></UIProvider>);

beforeEach(() => onPress.mockReset());

test('C11 banner', async () => {
  const drawn = await drawBanner({
    word: 'Offline.', message: 'Showing saved trips.', action: { label: 'Try again', onPress },
  });

  expect(drawn.text('Banner.text')).toBe('Offline. Showing saved trips.');
  expect(drawn.inside('Banner.root'))
    .toEqual(['Banner.text', 'Banner.action', 'LinkButton.root', 'LinkButton.fill', 'LinkButton.label']);
  expect(drawn.text('LinkButton.label')).toBe('Try again');
  // the action goes under the text when both do not fit on a line
  expect(['flexDirection', 'flexWrap', 'gap'].map((name) => drawn.style('Banner.root', name))).toEqual(['row', 'wrap', 8]);

  await drawn.press('LinkButton.fill');
  expect(onPress.mock.calls).toEqual([[]]);
});

test.each([undefined, ''])('C11 banner: its word alone, with the message %j', async (message) => {
  const drawn = await drawBanner({ word: 'Offline.', message });

  expect(drawn.text('Banner.text')).toBe('Offline.');
  expect(drawn.inside('Banner.root')).toEqual(['Banner.text']);
});

test('C11 banner: what is drawn is no live region', async () => {
  const drawn = await drawBanner({ word: 'Offline.' });

  expect([drawn.semantics('Banner.root').role, drawn.semantics('Banner.text').role]).toEqual([undefined, undefined]);
});
