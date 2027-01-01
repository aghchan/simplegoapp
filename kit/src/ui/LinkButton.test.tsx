import type { ReactElement } from 'react';
import { Linking } from 'react-native';

import { draw } from '../../test/draw';
import { LinkButton, tokens, UIProvider } from '.';
import { TextLink } from './LinkButton';

const provided = (element: ReactElement) => <UIProvider appName="App">{element}</UIProvider>;
let openURL: jest.SpyInstance;

beforeEach(() => {
  openURL = jest.spyOn(Linking, 'openURL').mockReset().mockResolvedValue(undefined);
});

test.each([
  'trips', '//evil.example', 'https://x.example', '/\\evil.example', '/\t/evil.example', '/\n/evil.example', '/(a)//evil.example',
  '/(a)/(b)//evil.example', '/a b', '/a\u007F', '',
])('C6 refused: %j', async (href) => {
  await expect(draw(provided(<LinkButton label="Trips" href={href} />))).rejects.toThrow('LinkButton: href must be an app path');
});

const noAddresses = [
  'javascript:alert(1)', 'http://x.example', 'mailto:a#b', 'tel:123', 'itms-apps://x', 'www.example.com', 'https:x.example',
  'https://', '',
];

async function expectText(href: string): Promise<void> {
  const drawn = await draw(provided(<LinkButton label="Site" href={href} external />));
  await drawn.press('Text');

  expect(drawn.text('Text')).toBe('Site');
  expect(drawn.semantics('Text').role).toBeUndefined();
  expect(drawn.count('LinkButton.fill')).toBe(0);
  expect(openURL).not.toHaveBeenCalled();
}

test.each(noAddresses)('C6 not an address: %j', expectText);

test.each([...noAddresses, 'https://x.example'])('C6 not an address: %j, with a URL that throws', async (href) => {
  const { URL } = globalThis;
  globalThis.URL = class {
    constructor() {
      throw new TypeError('Invalid URL');
    }
  } as unknown as typeof URL;
  try {
    await expectText(href);
  } finally {
    globalThis.URL = URL;
  }
});

test('C6 onPress', async () => {
  const onPress = jest.fn();
  const drawn = await draw(provided(<LinkButton label="Undo" onPress={onPress} />));

  await drawn.press('LinkButton.fill');

  expect(drawn.semantics('LinkButton.fill').role).toBe('button');
  expect(drawn.inside('LinkButton.fill')).toEqual(['LinkButton.label']);
  expect(onPress.mock.calls).toEqual([[]]);
});

test.each([
  ['href', <LinkButton key="1" label="Trips" href="/trips" />], ['onPress', <LinkButton key="2" label="Undo" onPress={() => {}} />],
])('C6 outside: %s', async (_, element) => {
  await expect(draw(element)).rejects.toThrow('LinkButton must be used inside UIProvider');
});

test('a leading icon stands before its label', async () => {
  const drawn = await draw(<TextLink label="Back" href="/" leading="back" />);

  expect(drawn.inside('LinkButton.fill')).toEqual(['LinkButton.icon', 'LinkButton.label']);
});

test("a header's link has the header's parts and the smaller type", async () => {
  const drawn = await draw(<TextLink label="Trips" href="/trips" part="Header" />);

  expect(drawn.text('Header.link')).toBe('Trips');
  expect(drawn.style('Header.label', 'textDecorationLine')).toBe('underline');
  expect(['fontSize', 'lineHeight'].map((name) => drawn.style('Header.label', name))).toEqual([14, 20]);
});

test('the current link is strong and not underlined, in the colour of text', async () => {
  const drawn = await draw(<TextLink label="Trips" href="/trips" part="Header" current="page" />);

  expect(['fontWeight', 'textDecorationLine', 'color'].map((name) => drawn.style('Header.label', name)))
    .toEqual([600, 'none', tokens.light.color.text]);
});
