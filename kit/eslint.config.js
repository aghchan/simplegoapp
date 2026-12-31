const tseslint = require('typescript-eslint');

const { kitOverrides, uiRules } = require('./eslint');

module.exports = [
  {
    files: ['**/*.{ts,tsx}'],
    languageOptions: { parser: tseslint.parser, parserOptions: { ecmaFeatures: { jsx: true } } },
  },
  ...uiRules,
  ...kitOverrides,
];
