import { join } from 'path';

import { ESLint, type Linter } from 'eslint';
import tseslint from 'typescript-eslint';

import { uiRules } from '../eslint';

const kit = join(__dirname, '..');

const parser: Linter.Config = {
  files: ['**/*.{ts,tsx}'],
  languageOptions: { parser: tseslint.parser as Linter.Parser, parserOptions: { ecmaFeatures: { jsx: true } } },
};
/** the config of an app that spreads `uiRules` and has no rules of its own */
const appConfig = [parser, ...uiRules];
const linters = new Map<Linter.Config[], ESLint>();

/** the messages of what lint reports, sorted; for the iOS project alone, because ESLint does not run under jsdom */
export async function lint(text: string, filePath: string, config: Linter.Config[] = appConfig): Promise<string[]> {
  const linter = linters.get(config) ?? new ESLint({ cwd: kit, overrideConfigFile: true, overrideConfig: config });
  linters.set(config, linter);
  const [{ messages }] = await linter.lintText(text, { filePath: join(kit, filePath) });

  return messages.map(({ message, severity }) => (severity === 2 ? message : `only a warning: ${message}`)).sort();
}
