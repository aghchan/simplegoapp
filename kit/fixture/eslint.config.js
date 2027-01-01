const { uiRules } = require('@simplegoapp/kit/eslint');
const tseslint = require('typescript-eslint');

module.exports = [
  { ignores: ['dist/', 'dist-ios/', 'e2e/'] },
  {
    files: ['**/*.{ts,tsx}'],
    languageOptions: { parser: tseslint.parser, parserOptions: { ecmaFeatures: { jsx: true } } },
  },
  ...uiRules,
];
