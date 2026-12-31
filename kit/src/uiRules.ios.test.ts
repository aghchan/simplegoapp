import type { Linter } from 'eslint';

import { lint } from '../test/lint';

const kitConfig: Linter.Config[] = require('../eslint.config.js');

const S = 'src/Trip.tsx';
const R = 'app/index.tsx';
const C = 'src/ui/DayColumn.tsx';

const say = {
  style: 'Drop the style: a screen styles nothing. Use a kit component, or one of the app\'s own from src/ui/.',
  spread: 'Write each prop out in place of the spread, which can carry a style.',
  styleOption: 'Drop the style option: a screen styles nothing, and the bar is the kit\'s Header.',
  screenNative: 'Draw with the kit: from react-native a screen imports only FlatList, SectionList, Platform and AppState, by name.',
  screenDrawing: 'Draw with the kit: a screen imports nothing from react-native-web or react-native-svg.',
  screenElement: 'Draw with a kit component in place of this element.',
  horizontal: 'Drop horizontal: a screen never scrolls sideways. Use Columns.',
  link: 'Use LinkButton or ListRow with an href in place of Link.',
  title: 'Set the document title with the title or documentTitle of Screen.',
  taps: 'Give the list keyboardShouldPersistTaps="handled", so that the first press acts while the keyboard is open.',
  number: 'Take sizes, weights and durations from useTokens().',
  font: 'Drop fontFamily: the font is the system font.',
  scaling: 'Drop allowFontScaling: text follows the person\'s own text size.',
  console: 'Unexpected console statement.',
  outside: 'Keep requests, stores and cookies out of src/ui/: pass the data in as props.',
  share: 'Keep sharing out of src/ui/: a component hands no text to another app.',
  image: 'Draw an icon with Icon or createIcon in place of an image, whose address is a request.',
  element: 'Draw with View, Text and Pressable, or an icon\'s svg tags, in place of this element.',
  backgroundImage: 'Drop the background image: fill with a colour from useTokens().',
  url: 'Drop url(): it makes a request.',
  leave: 'Keep open and location out of src/ui/: LinkButton and ListRow check an address before they open it.',
  appRouter: 'Use LinkButton or ListRow with an href, or the back of Screen, in place of the router.',
  appInput: 'Use TextField or TextArea in place of TextInput.',
  appLinking: 'Use LinkButton with external to open an address.',
  appElement: 'Use LinkButton for a link, and the kit\'s fields and buttons for input, in place of this element.',
  appHref: 'Use LinkButton or ListRow for a link: an href here is not checked.',
  path: 'Import from the package itself, not from a path inside it.',
  indirect: 'Reach this package with a plain import at the top of the file.',
  fieldInRow: 'Put the field in a Stack or in Columns: a field takes the full width and is never in a Row.',
  colour: 'Take colours from useTokens() in place of a colour written out.',
  namedColour: 'Take the value of a colour, a border or a shadow from useTokens() in place of a string.',
  html: 'Drop dangerouslySetInnerHTML: draw the text with Text.',
  titleSpread: 'Write the title and the documentTitle of Screen after the spread, which could put its own data in their place.',
  screenTitle: 'Give Screen a documentTitle written as a string: a computed title would put its data in the browser\'s history.',
};

const object = (properties: string): string => `const drawn = { ${properties} };`;
const both = (text: string, message: string): [string, string, string][] => [[text, S, message], [text, C, message]];
const rows = (path: string, message: string, texts: string[]): [string, string, string][] =>
  texts.map((text) => [text, path, message]);

const failing: Record<string, [text: string, path: string, message: string][]> = {
  'styles in a screen': [
    ['<Card style={x} />;', S, say.style],
    ['<Card style={x} />;', R, say.style],
    ['<FlatList contentContainerStyle={x} keyboardShouldPersistTaps="handled" />;', S, say.style],
    ['const p = { style: { flex: 1 } }; <FlatList {...p} keyboardShouldPersistTaps="handled" />;', S, say.spread],
    ['<Stack screenOptions={{ headerStyle: { height: 60 } }} />;', S, say.styleOption],
    ["<Stack.Screen options={{ 'contentStyle': x }} />;", S, say.styleOption],
  ],
  'imports in a screen': [
    ["import { View } from 'react-native';", S, say.screenNative],
    ["import { FlatList, View } from 'react-native';", S, say.screenNative],
    ["import { 'View' as V } from 'react-native';", S, say.screenNative],
    ["import RN from 'react-native';", S, say.screenNative],
    ["import * as RN from 'react-native';", S, say.screenNative],
    ["import { Alert } from 'react-native';", S, say.screenNative],
    ["import { View } from 'react-native-web';", S, say.screenDrawing],
    ["import 'react-native-web';", S, say.screenDrawing],
    ["import Svg from 'react-native-svg';", S, say.screenDrawing],
    ["import { Link } from 'expo-router';", S, say.link],
  ],
  'elements in a screen': [
    ['<div />;', S, say.screenElement],
    ['<a href="/trips" />;', S, say.screenElement],
    ['<FlatList horizontal keyboardShouldPersistTaps="handled" />;', S, say.horizontal],
    ['<FlatList />;', S, say.taps],
    ['<SectionList keyboardShouldPersistTaps="always" />;', S, say.taps],
    ['<FlatList ListEmptyComponent={<FlatList keyboardShouldPersistTaps="handled" />} />;', S, say.taps],
  ],
  'both blocks': [
    ...["import Link from 'expo-router/link';", "import Image from 'react-native/Libraries/Image/Image';",
      "import View from 'react-native-web/dist/exports/View';", "import 'react-native-svg/css';",
    ].flatMap((text) => both(text, say.path)),
    ...["export { View } from 'react-native';", "export * from 'expo-router';", "export { Link } from 'expo-router/link';",
      "const { View } = require('react-native');", 'const { View } = require(`react-native`);',
      "import RN = require('react-native');", "const loaded = import('react-native');",
      "const loaded = import('react-native-svg/css');", "export * from 'react-native-web';",
    ].flatMap((text) => both(text, say.indirect)),
    ...['document.title = x;', "document['title'] = x;", 'window.document.title = x;'].flatMap((text) => both(text, say.title)),
    ...["'#1D5BC9'", "'#fff'", "'#ffff'", "'#1D5BC980'", '`#fff`', '`rgba(0,0,0,1)`', '`rgb(${r}, 0, 0)`', "'hsl(0 0% 0%)'",
      "'hsla(0, 0%, 0%, 1)'", "'RGB(0, 0, 0)'",
    ].flatMap((value) => both(`const c = ${value};`, say.colour)),
    ...both(object("color: '#fff'"), say.colour),
    ...["color: 'red'", 'color: `red`', "'borderColor': 'black'", "boxShadow: '0 8px 24px #000'", "background: 'red'",
      "border: '1px solid'", "outline: '2px solid'",
    ].flatMap((property) => both(object(property), say.namedColour)),
    ...['<Mark tintColor="blue" />;', "<Mark tintColor={'blue'} />;", "<Mark tintColor={on ? 'red' : c} />;"]
      .flatMap((text) => both(text, say.namedColour)),
    ...both('<Note dangerouslySetInnerHTML={x} />;', say.html),
    ...['(document as any).title = x;', 'document!.title = x;', '(window as any).document.title = x;', 'window.document!.title = x;',
    ].flatMap((text) => both(text, say.title)),
    // an empty documentTitle counts as none, and the browser's title is then the computed one
    ...['<Screen title={t} />;', '<Screen title={t} documentTitle={d} />;', '<Screen title={`${t}`} />;',
      '<Screen title={t} documentTitle="" />;', "<Screen title={t} documentTitle={''} />;",
    ].flatMap((text) => both(text, say.screenTitle)),
    // Screen prefers a documentTitle to the title, so a written title is no guard
    ...['<Screen title="Trip" documentTitle={trip.name} />;', '<Screen documentTitle={trip.name} title="Trip" />;',
      '<Screen title="Trip" documentTitle={`${t}`} />;', '<Screen title="Trip" documentTitle={on ? \'Trip\' : t} />;',
      '<Screen title="Trip" documentTitle="" />;', '<Screen title="Trip" documentTitle=" " />;', '<Screen title="Trip" documentTitle />;',
      '<Screen title={t} documentTitle="Trip" documentTitle={t} />;',
    ].flatMap((text) => both(text, say.screenTitle)),
    ...['TextField', 'TextArea', 'Select', 'DateField', 'TimeField']
      .flatMap((field) => both(`<Row><${field} label="Name" /></Row>;`, say.fieldInRow)),
    ...['<Row><Stack><TextField label="Name" /></Stack></Row>;', '<Row>{on && <TextField label="Name" />}</Row>;',
      '<Row>{on ? <TextField label="Name" /> : null}</Row>;', '<Row>{names.map((n) => <TextField key={n} label={n} />)}</Row>;',
    ].flatMap((text) => both(text, say.fieldInRow)),
  ],
  'numbers': rows(C, say.number, [
    ...['top: 13', 'marginTop: -4', "'padding': 13", "padding: '13'", "padding: '13px'", "marginTop: '-4px'", "fontSize: '1rem'",
      "duration: '200ms'", 'shadowOpacity: 0.3', 'shadowOpacity: .3', "fontWeight: '600'", 'translateY: 8',
      'padding: wide ? 13 : t.space[16]', 'padding: wide ? t.space[16] : 13', 'marginTop: wide ? -4 : 0',
      "padding: wide ? '13px' : 0", 'width: wide && 13', 'width: given ?? 13', 'padding: 13 as number', 'marginTop: -4 as number',
      'padding: 13 satisfies number', "fontWeight: '600' as const", 'padding: wide ? 13 as number : 0',
    ],
    ...['margin', 'marginInlineStart', 'padding', 'paddingHorizontal', 'gap', 'rowGap', 'columnGap', 'fontSize', 'lineHeight',
      'fontWeight', 'letterSpacing', 'borderRadius', 'borderTopLeftRadius', 'borderWidth', 'borderTopWidth', 'outlineWidth',
      'outlineOffset', 'width', 'height', 'minWidth', 'maxWidth', 'minHeight', 'maxHeight', 'flexBasis', 'top', 'left', 'right',
      'bottom', 'start', 'end', 'inset', 'insetInlineStart', 'shadowRadius', 'shadowOpacity', 'translateX', 'translateY', 'duration',
    ].map((name) => `${name}: 44`),
  ].map(object)),
  'named colours': rows(C, say.namedColour, [
    "color: on ? 'red' : c", "color: c ?? 'red'", "color: 'red' as const", "color: on ? 'red' as const : c",
  ].map(object)),
  'drawing': [
    [object('fontFamily: x'), C, say.font],
    ['<Text allowFontScaling={false} />;', C, say.scaling],
    [object('backgroundImage: x'), C, say.backgroundImage],
    [object('experimental_backgroundImage: `linear-gradient(${a})`'), C, say.backgroundImage],
    ...rows(C, say.url, ["const fill = 'url(x.png)';", 'const fill = `url(${u})`;', 'const fill = `${a} url(x.png)`;']),
    ...rows(C, say.element, ['<img src={u} />;', '<iframe />;', '<div />;']),
    ...rows(C, say.image, ['new Image();', 'new window.Image();', "import { Image } from 'react-native';",
      "import { ImageBackground } from 'react-native';", '<Animated.Image source={{ uri: u }} />;',
      '<Animated.Image source={{ uri: u }}></Animated.Image>;', 'const Drawn = Animated.Image;',
    ]),
    ...rows(C, say.indirect, ["export { Image } from 'react-native';", "const { Image } = require('react-native');"]),
    ["import Image from 'react-native/Libraries/Image/Image';", C, say.path],
  ],
  'leaving, storing, sending': [
    ...rows(C, say.outside, ['fetch(u);', 'new XMLHttpRequest();', 'new WebSocket(u);', 'new EventSource(u);',
      'localStorage.getItem(k);', 'sessionStorage.getItem(k);', 'indexedDB.open(k);', 'window.fetch(u);', "window['fetch'](u);",
      'navigator.sendBeacon(u);', 'globalThis.localStorage;', 'document.cookie;', "import { Settings } from 'react-native';",
    ]),
    ['console.log(x);', C, say.console],
    ['navigator.share(x);', C, say.share],
    ["import { Share } from 'react-native';", C, say.share],
    ...rows(C, say.leave, ['open(u);', 'window.open(u);', "window['open'](u);", 'self.open(u);', 'globalThis.open(u);',
      'location.assign(u);', 'window.location.href = u;', 'document.location = u;', '(window as any).open(u);', 'window!.open(u);',
      '(window as unknown as Opener).open(u);', '(window satisfies Window).open(u);', '(window as Window).location.href = u;',
    ]),
    ['(navigator as any).share(x);', C, say.share],
  ],
  'a spread over the title of a Screen': rows(C, say.titleSpread, [
    '<Screen title="Trips" {...props} />;', '<Screen title={t} documentTitle="Trip" {...props} />;',
    // the spread can hold a documentTitle, which Screen prefers to the title
    '<Screen {...props} title="Trips" />;', '<Screen {...props} title="Trips" documentTitle="" />;',
    '<Screen {...props} title="Trips" documentTitle={d} />;',
  ]),
  'app files only': [
    ...rows(C, say.appRouter, ['Link', 'Redirect', 'router', 'useRouter'].map((name) => `import { ${name} } from 'expo-router';`)),
    ["import { TextInput } from 'react-native';", C, say.appInput],
    ...rows(C, say.appLinking, ["import { Linking } from 'react-native';", "import * as Linking from 'expo-linking';",
      "import { openBrowserAsync } from 'expo-web-browser';",
    ]),
    ...rows(C, say.appElement, ['a', 'input', 'textarea', 'select', 'form'].map((tag) => `<${tag} />;`)),
    ...rows(C, say.appHref, ['View', 'Text', 'Pressable'].map((name) => `<${name} href={u} />;`)),
  ],
};

const kitScreen = `
  import { FlatList, Platform, SectionList } from 'react-native';
  import { Button, ListRow, Screen } from '@simplegoapp/kit';

  export default function Trips({ trips }) {
    return (
      <Screen title="Trips" scroll={false}>
        <FlatList
          data={trips}
          keyboardShouldPersistTaps="handled"
          renderItem={({ item }) => <ListRow title={item.name} href={item.path} />}
        />
        <SectionList sections={[]} keyboardShouldPersistTaps={'handled'} />
        <Button label={Platform.OS === 'web' ? 'Add trip' : 'Add'} variant="primary" onPress={add} />
      </Screen>
    );
  }`;

const kitComponent = `
  import { Pressable, View } from 'react-native';
  import { useDragStyles, useTokens } from '@simplegoapp/kit';

  export function DayColumn({ dragging }) {
    const t = useTokens();
    const drag = useDragStyles();

    return (
      <View nativeID={'#trip-12'} style={[{ margin: 0, flex: 1, opacity: 0.5, width: '100%', height: 'auto' }, dragging && drag.lifted]}>
        <Pressable style={{ padding: t.space[12], backgroundColor: t.color.surface, boxShadow: \`0 \${t.line.ring}px \${t.color.focus}\` }} />
      </View>
    );
  }`;

const passing: Record<string, [text: string, path: string][]> = {
  'in a screen': [
    [kitScreen, S],
    [kitScreen, R],
    ['<Stack screenOptions={{ headerShown: false }} />;', S],
    [object("dateStyle: 'medium', timeStyle: 'short'"), S],
    [object("style: 'currency'"), S],
    ['<Stack><TextField label="Name" /><Row><Button label="Save" /></Row></Stack>;', S],
    ['<Columns><TextField label="Name" /></Columns>;', S],
    ['<Screen title={t} documentTitle="Trip" />;', S],
    ['<Screen title="Trip details" documentTitle="Trip" />;', S],
    ["<Screen title=\"Trip details\" documentTitle={'Trip'} />;", S],
    ['<Screen title="Trip"><Note documentTitle={t} /></Screen>;', S],
  ],
  'K23 the state of the app, in a screen': [
    ["import { AppState } from 'react-native';", S],
  ],
  'in a component': [
    [kitComponent, C],
    ['<Animated.View style={x} />;', C],
    [object('padding: wide ? t.space[12] : t.space[16]'), C],
    [object('padding: n === 13 ? t.space[12] : 0'), C],
    [object("width: wide ? '50%' : 'auto', marginTop: -t.space[4], padding: 0 as number, top: '0'"), C],
    [object("color: k === 'red' ? t.color.danger : undefined"), C],
    [object('start: true, end: false'), C],
    ['<svg width="24" fill="none"><path d="M3 3" /><rect x="3" width="18" height="18" /></svg>;', C],
    ["import { usePathname } from 'expo-router';", C],
    ['const Panel = ({ open }) => <Modal visible={open} />; <Panel open={x} />; props.open; props.location;', C],
    ['<Screen title={t} documentTitle="Trip" />;', C],
    ['<Screen title="Trip details" documentTitle="Trip" />;', C],
    ['<Screen {...props} documentTitle="Trip" />;', C],
    ['<Screen {...props} title="Trips" documentTitle="Trips" />;', C],
  ],
  'elsewhere': [
    ["export const nodes = [['rect', { x: '3', width: '18', height: '18' }]];", 'src/ui/icons.ts'],
    ['<Card style={{ padding: 13 }} />;', 'src/Trip.test.tsx'],
    ['<View style={{ padding: 13 }} />;', 'src/ui/DayColumn.web.test.tsx'],
  ],
};

const uncaught: [text: string, path: string][] = [
  ['createElement(FlatList, { style: { padding: 13 } });', S],
  ['<Redirect href={next} />;', S],
  ['<Redirect href={next} />;', 'app/_layout.tsx'],
  ['router.push(next);', S],
  ['Animated.spring(v, { toValue: 1 });', C],
  ['Animated.timing(v, { toValue: 1 });', C],
  ['Easing.bezier(0.1, 0.7, 0.3, 1);', C],
  ["import { ActionSheetIOS } from 'react-native';", C],
  ['navigator.clipboard.writeText(x);', C],
  ['cookieStore.set(a, b);', C],
  ['caches.open(a);', C],
  [object("padding: '13px 16px'"), C],
  [object('padding: `13px`'), C],
  ['const { Image: I } = Animated;', C],
  ["createElement('img');", C],
];

describe('UI2', () => {
  describe.each(Object.entries(failing))('fails: %s', (_, cases) => {
    test.each(cases)('%s at %s', async (text, path, message) => {
      expect(await lint(text, path)).toEqual([expect.stringContaining(message)]);
    });
  });

  test('both branches of a conditional', async () => {
    expect(await lint(object('padding: wide ? 13 : 16'), C)).toEqual([say.number, say.number]);
  });

  test('a node list outside icons.ts', async () => {
    const text = "export const nodes = [['rect', { x: '3', width: '18', height: '18' }]];";

    expect(await lint(text, 'src/ui/shapes.ts')).toEqual([say.number, say.number]);
  });

  describe.each(Object.entries(passing))('passes: %s', (_, cases) => {
    test.each(cases)('%s at %s', async (text, path) => {
      expect(await lint(text, path)).toEqual([]);
    });
  });

  describe('what lint cannot catch', () => {
    test.each(uncaught)('%s at %s', async (text, path) => {
      expect(await lint(text, path)).toEqual([]);
    });
  });

  describe("under the kit's own config", () => {
    test('the tokens file may hold colours and sizes', async () => {
      const text = object("text: '#1A1D21', color: 'red', width: 44");

      expect(await lint(text, 'src/ui/tokens.ts', kitConfig)).toEqual([]);
      expect(await lint(text, 'src/ui/tokens.ts')).toEqual([say.colour, say.namedColour, say.number].sort());
      expect(await lint(text, 'src/ui/Card.tsx', kitConfig)).toHaveLength(3);
      expect(await lint('fetch(u);', 'src/ui/tokens.ts', kitConfig)).toEqual([expect.stringContaining(say.outside)]);
    });

    test('the icons file may hold node lists', async () => {
      expect(await lint(object("x: '3', width: '18'"), 'src/ui/icons.ts', kitConfig)).toEqual([]);
      expect(await lint(object("color: 'red'"), 'src/ui/icons.ts', kitConfig)).toEqual([say.namedColour]);
    });

    test('a component may hold links, inputs and the document title', async () => {
      const text = `
        import { Link } from 'expo-router';
        import { TextInput } from 'react-native';
        <input type="date" />;
        document.title = x;`;

      expect(await lint(text, 'src/ui/Screen.tsx', kitConfig)).toEqual([]);
      expect(await lint('<img src={u} />;', 'src/ui/Screen.tsx', kitConfig)).toEqual([say.element]);
    });

    test('the gallery is a screen', async () => {
      expect(await lint('<Card style={x} />;', 'src/gallery/index.tsx', kitConfig)).toEqual([say.style]);
    });
  });
});
