// Every rule here is one of ESLint's own, so an app needs no plugin to spread it.
// ESLint replaces a rule's options as a whole, so each config below states all of its own.

/** @typedef {{ selector: string, message: string }} Restriction */

const colour = '(#([0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})$|(rgb|hsl)a?\\()';
const colourName = '^(color|\\w*Color|boxShadow|background|border|outline)$';
const sizeName = `^(${[
  '(margin|padding|inset)([A-Z]\\w*)?', 'gap', 'rowGap', 'columnGap', 'fontSize', 'lineHeight', 'fontWeight', 'letterSpacing',
  'border([A-Z]\\w*)?(Radius|Width)', 'outlineWidth', 'outlineOffset', 'width', 'height', '(min|max)(Width|Height)', 'flexBasis',
  'top', 'left', 'right', 'bottom', 'start', 'end', 'shadowRadius', 'shadowOpacity', 'translateX', 'translateY', 'duration',
].join('|')})$`;
const packages = '^(expo-router|react-native|react-native-web|react-native-svg)';
const outside = ['fetch', 'XMLHttpRequest', 'WebSocket', 'EventSource', 'localStorage', 'sessionStorage', 'indexedDB'];
const iconTags = ['svg', 'path', 'circle', 'rect', 'line', 'polyline', 'polygon', 'ellipse'];
const appTags = ['a', 'input', 'textarea', 'select', 'form'];

/** @type {(name: string) => string} a property of an object literal, its name quoted or not */
const property = (name) =>
  `ObjectExpression > Property:matches([computed=false][key.name=/${name}/], [key.value=/${name}/])`;

/** @type {(name: string) => string} */
const attribute = (name) => `JSXAttribute[name.name=/${name}/]`;

/** @type {(source: string, name: string) => string} */
const named = (source, name) =>
  `ImportDeclaration[source.value='${source}'] > ImportSpecifier:matches([imported.name=/${name}/], [imported.value=/${name}/])`;

/** @type {(name: string) => string} a member of any object, dotted or in brackets */
const member = (name) => `MemberExpression:matches([computed=false][property.name=/${name}/], [property.value=/${name}/])`;

/**
 * `document`, and `window.document`, each as it is, under a type assertion or a non-null mark, and under two of them
 * @type {(object: string) => string}
 */
const on = (object) => `:matches(${['object', 'object.expression', 'object.expression.expression']
  .flatMap((path) => [`[${path}.name=/${object}/]`, `[${path}.property.name=/${object}/]`]).join(', ')})`;

/**
 * The literals written as the value of a property or an attribute: the value itself, a branch of
 * a conditional, an operand of a logical expression, and each of the three under a type assertion.
 * A conditional's test is no value, and a literal deeper than these is left to code review.
 * @type {(values: string[], literals: string[]) => string}
 */
const written = (values, literals) => {
  const literal = `:matches(${literals.join(', ')})`;
  const asserted = ':matches(TSAsExpression, TSSatisfiesExpression, TSTypeAssertion)';

  return values
    .flatMap((value) => [value, `${value}:matches(ConditionalExpression) > :not(.test)`, `${value}:matches(LogicalExpression) > *`])
    .flatMap((place) => [`${place}${literal}`, `${place}${asserted} > ${literal}.expression`])
    .join(', ');
};

/** @type {(name: string, value?: string) => string} an attribute whose value is a string literal */
const literalAttribute = (name, value = '^') =>
  `JSXAttribute[name.name='${name}']:matches([value.value=/${value}/], [value.expression.value=/${value}/])`;

const title = {
  selector: `AssignmentExpression > ${member('^title$')}${on('^document$')}.left`,
  message: 'Set the document title with the title or documentTitle of Screen.',
};

const colourString = {
  selector: [
    `Literal[value=/^${colour}/i]`,
    `TemplateLiteral[expressions.length=0][quasis.0.value.cooked=/^${colour}/i]`,
    // a function's arguments may be filled in, and it is a colour all the same
    'TemplateLiteral[expressions.length!=0][quasis.0.value.cooked=/^(rgb|hsl)a?\\(/i]',
  ].join(', '),
  message: 'Take colours from useTokens() in place of a colour written out.',
};

const namedColour = {
  selector: written(
    [
      `${property(colourName)} > .value`,
      `${attribute(colourName)} > .value`,
      `${attribute(colourName)} > JSXExpressionContainer > .expression`,
    ],
    // a colour string is reported above, whatever holds it
    [`Literal[value=/^(?!${colour})/i]`, `TemplateLiteral[expressions.length=0][quasis.0.value.cooked=/^(?!${colour})/i]`],
  ),
  message: 'Take the value of a colour, a border or a shadow from useTokens() in place of a string.',
};

const number = {
  selector: written([`${property(sizeName)} > .value`], [
    'Literal[raw=/^(?=.*[1-9])[0-9.]/]',
    'Literal[value=/^-?(?=[0-9.]*[1-9])[0-9.]+[a-z]*$/i]',
    "UnaryExpression[operator='-'][argument.raw=/^(?=.*[1-9])[0-9.]/]",
  ]),
  message: 'Take sizes, weights and durations from useTokens().',
};

/** @type {Restriction[]} */
const everywhere = [
  {
    selector: `ImportDeclaration[source.value=/${packages}\\u002F/]`,
    message: 'Import from the package itself, not from a path inside it.',
  },
  {
    selector: ['ExportNamedDeclaration[source.value=X]', 'ExportAllDeclaration[source.value=X]', 'ImportExpression[source.value=X]',
      'ImportExpression[source.quasis.0.value.cooked=X]', "CallExpression[callee.name='require'][arguments.0.value=X]",
      "CallExpression[callee.name='require'][arguments.0.quasis.0.value.cooked=X]", 'TSExternalModuleReference[expression.value=X]',
    ].join(', ').replaceAll('X', () => `/${packages}(\\u002F|$)/`),
    message: 'Reach this package with a plain import at the top of the file.',
  },
  {
    selector: "JSXElement[openingElement.name.name='Row'] "
      + 'JSXOpeningElement[name.name=/^(TextField|TextArea|Select|DateField|TimeField)$/]',
    message: 'Put the field in a Stack or in Columns: a field takes the full width and is never in a Row.',
  },
  { selector: attribute('^dangerouslySetInnerHTML$'), message: 'Drop dangerouslySetInnerHTML: draw the text with Text.' },
  {
    selector: `JSXOpeningElement[name.name='Screen']${['title', 'documentTitle']
      // Screen takes an empty documentTitle for none, and falls back to the title
      .map((name) => `:not(:has(> ${literalAttribute(name, name === 'title' ? '^' : '\\S')}))`).join('')}`
      // Screen prefers a documentTitle to the title, a computed one too. Beside a spread, the spread's own error reports it.
      + ", JSXOpeningElement[name.name='Screen']:not(:has(> JSXSpreadAttribute))"
      + `:has(> JSXAttribute[name.name='documentTitle']:not(${literalAttribute('documentTitle', '\\S')}))`,
    message: 'Give Screen a documentTitle written as a string: a computed title would put its data in the browser\'s history.',
  },
];

/** @type {Restriction[]} */
const inScreens = [
  {
    selector: attribute('(^s|S)tyle$'),
    message: 'Drop the style: a screen styles nothing. Use a kit component, or one of the app\'s own from src/ui/.',
  },
  { selector: 'JSXSpreadAttribute', message: 'Write each prop out in place of the spread, which can carry a style.' },
  {
    selector: property('(?<!^(date|time))Style$'),
    message: 'Drop the style option: a screen styles nothing, and the bar is the kit\'s Header.',
  },
  {
    selector: [
      named('react-native', '^(?!(FlatList|SectionList|Platform|AppState)$)'),
      "ImportDeclaration[source.value='react-native'] > :matches(ImportDefaultSpecifier, ImportNamespaceSpecifier)",
    ].join(', '),
    message: 'Draw with the kit: from react-native a screen imports only FlatList, SectionList, Platform and AppState, by name.',
  },
  {
    selector: 'ImportDeclaration[source.value=/^react-native-(web|svg)$/]',
    message: 'Draw with the kit: a screen imports nothing from react-native-web or react-native-svg.',
  },
  { selector: 'JSXOpeningElement[name.name=/^[a-z]/]', message: 'Draw with a kit component in place of this element.' },
  { selector: attribute('^horizontal$'), message: 'Drop horizontal: a screen never scrolls sideways. Use Columns.' },
  { selector: named('expo-router', '^Link$'), message: 'Use LinkButton or ListRow with an href in place of Link.' },
  title,
  {
    selector: `JSXOpeningElement[name.name=/^(FlatList|SectionList)$/]:not(:has(> ${literalAttribute('keyboardShouldPersistTaps', '^handled$')}))`,
    message: 'Give the list keyboardShouldPersistTaps="handled", so that the first press acts while the keyboard is open.',
  },
];

const outsideMessage = 'Keep requests, stores and cookies out of src/ui/: pass the data in as props.';
const imageMessage = 'Draw an icon with Icon or createIcon in place of an image, whose address is a request.';
const leaveMessage = 'Keep open and location out of src/ui/: LinkButton and ListRow check an address before they open it.';
const shareMessage = 'Keep sharing out of src/ui/: a component hands no text to another app.';

/** @type {Restriction[]} */
const inComponents = [
  { selector: property('^fontFamily$'), message: 'Drop fontFamily: the font is the system font.' },
  {
    selector: [
      `:has(> :matches(${['title', 'documentTitle'].map((name) => literalAttribute(name)).join(', ')}) ~ JSXSpreadAttribute)`,
      // the spread can hold a documentTitle, which Screen prefers to the title; a computed title is reported above
      `:has(> JSXSpreadAttribute):has(> ${literalAttribute('title')}):not(:has(> ${literalAttribute('documentTitle', '\\S')}))`,
    ].map((form) => `JSXOpeningElement[name.name='Screen']${form}`).join(', '),
    message: 'Write the title and the documentTitle of Screen after the spread, which could put its own data in their place.',
  },
  { selector: attribute('^allowFontScaling$'), message: 'Drop allowFontScaling: text follows the person\'s own text size.' },
  {
    selector: `${member(`^(${outside.join('|')}|sendBeacon|cookie)$`)}, ${named('react-native', '^Settings$')}`,
    message: outsideMessage,
  },
  { selector: `${member('^share$')}${on('^navigator$')}, ${named('react-native', '^Share$')}`, message: shareMessage },
  {
    selector: [
      member('^(Image|ImageBackground)$'),
      'JSXOpeningElement[name.property.name=/^(Image|ImageBackground)$/]',
      named('react-native', '^(Image|ImageBackground)$'),
    ].join(', '),
    message: imageMessage,
  },
  {
    selector: `JSXOpeningElement[name.name=/^(?!(${[...iconTags, ...appTags].join('|')})$)[a-z]/]`,
    message: 'Draw with View, Text and Pressable, or an icon\'s svg tags, in place of this element.',
  },
  { selector: property('[bB]ackgroundImage$'), message: 'Drop the background image: fill with a colour from useTokens().' },
  { selector: 'Literal[value=/url\\(/i], TemplateElement[value.raw=/url\\(/i]', message: 'Drop url(): it makes a request.' },
  { selector: `${member('^(open|location)$')}${on('^(window|globalThis|self|document)$')}`, message: leaveMessage },
];

/** @type {Restriction[]} what the kit's own components do, so that an app's need not */
const inAppComponents = [
  {
    selector: named('expo-router', '^(Link|Redirect|router|useRouter)$'),
    message: 'Use LinkButton or ListRow with an href, or the back of Screen, in place of the router.',
  },
  { selector: named('react-native', '^TextInput$'), message: 'Use TextField or TextArea in place of TextInput.' },
  {
    selector: `${named('react-native', '^Linking$')}, ImportDeclaration[source.value=/^(expo-linking|expo-web-browser)(\\u002F|$)/]`,
    message: 'Use LinkButton with external to open an address.',
  },
  {
    selector: `JSXOpeningElement[name.name=/^(${appTags.join('|')})$/]`,
    message: 'Use LinkButton for a link, and the kit\'s fields and buttons for input, in place of this element.',
  },
  {
    selector: `JSXOpeningElement[name.name=/^(View|Text|Pressable)$/] > ${attribute('^href$')}`,
    message: 'Use LinkButton or ListRow for a link: an href here is not checked.',
  },
  title,
];

const tests = '**/*.test.{ts,tsx}';

/** @type {(files: string[], restrictions: Restriction[]) => import('eslint').Linter.Config} */
const components = (files, restrictions) => ({
  files,
  ignores: [tests],
  rules: {
    'no-restricted-syntax': ['error', ...restrictions],
    'no-restricted-globals': [
      'error',
      ...outside.map((name) => ({ name, message: outsideMessage })),
      { name: 'Image', message: imageMessage },
      { name: 'open', message: leaveMessage },
      { name: 'location', message: leaveMessage },
    ],
    'no-console': 'error',
  },
});

const componentFiles = ['src/ui/**/*.{ts,tsx}'];
// a node list's width, height and x are drawing coordinates, which syntax cannot tell from a style's
const iconFiles = ['src/ui/icons.ts'];

/**
 * Holds an app's screens and its own components to UI_STANDARD.md, as far as syntax shows it.
 * The config that spreads it supplies the TypeScript parser.
 * @type {import('eslint').Linter.Config[]}
 */
const uiRules = [
  {
    files: ['src/**/*.{ts,tsx}', 'app/**/*.{ts,tsx}'],
    ignores: ['src/ui/**', tests],
    rules: { 'no-restricted-syntax': ['error', ...everywhere, colourString, namedColour, ...inScreens] },
  },
  components(componentFiles, [...everywhere, colourString, namedColour, ...inComponents, ...inAppComponents, number]),
  components(iconFiles, [...everywhere, colourString, namedColour, ...inComponents, ...inAppComponents]),
];

/**
 * For the kit's own config alone, after `uiRules`: the kit's components hold the links, the inputs
 * and the document title that an app's may not, and its tokens file holds the values.
 * @type {import('eslint').Linter.Config[]}
 */
const kitOverrides = [
  components(componentFiles, [...everywhere, colourString, namedColour, ...inComponents, number]),
  components(iconFiles, [...everywhere, colourString, namedColour, ...inComponents]),
  components(['src/ui/tokens.ts'], [...everywhere, ...inComponents]),
];

module.exports = { uiRules, kitOverrides };
