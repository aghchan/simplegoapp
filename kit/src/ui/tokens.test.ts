import { readFileSync } from 'fs';
import { join } from 'path';

import { checkContrast, checkTokens, flatten } from '../../test/standard';
import { readTable } from '../markdown';
import { tokens, type Tokens } from '.';

const document = readFileSync(join(__dirname, '../../UI_STANDARD.md'), 'utf8');

function withLight(color: Record<string, string>): { light: Tokens; dark: Tokens } {
  return { ...tokens, light: { ...tokens.light, color: { ...tokens.light.color, ...color } } };
}

function changed(from: string, to: string): string {
  expect(document.split(from)).toHaveLength(2);

  return document.replace(from, to);
}

describe('T1', () => {
  test('colour values', () => {
    for (const scheme of [tokens.light, tokens.dark]) {
      for (const value of Object.values(scheme.color)) expect(value).toMatch(/^#([0-9A-F]{6}|[0-9A-F]{8})$/);
    }
  });

  test('same keys', () => {
    expect(Object.keys(flatten(tokens.light))).toEqual(Object.keys(flatten(tokens.dark)));
  });

  test('shared values', () => {
    const shared = (scheme: Tokens) =>
      Object.entries(flatten(scheme)).filter(([name]) => !name.startsWith('color.') && name !== 'shadow.overlay.opacity');

    expect(shared(tokens.light)).toHaveLength(46);
    expect(shared(tokens.light)).toEqual(shared(tokens.dark));
  });
});

describe('T2', () => {
  test('pairs', () => {
    expect(checkContrast(document, tokens)).toEqual([]);
  });

  test('every fixed pair is read', () => {
    expect(readTable(document, 'Contrast pairs')).toHaveLength(14);
  });

  test('a colour below its floor', () => {
    const problems = checkContrast(document, withLight({ muted: '#8A939E' }));

    expect(problems.filter((problem) => problem.includes('`muted` on `bg`'))).toEqual([
      expect.stringMatching(/3\.11.*below.*4\.5/),
    ]);
  });

  test('a wrong printed ratio', () => {
    expect(checkContrast(changed('16.91 / 15.50 / 14.27', '16.92 / 15.50 / 14.27'), tokens)).toEqual([
      expect.stringContaining('16.92'),
    ]);
  });

  test('a wrong printed scrim ratio', () => {
    expect(checkContrast(changed('| 4.94 | 4.30 |', '| 4.95 | 4.30 |'), tokens)).toEqual([
      expect.stringContaining('4.95'),
    ]);
  });

  test('a row that cannot be read', () => {
    expect(checkContrast(changed('| `bannerText` on `bannerBg` |', '| `bannerWords` on `bannerBg` |'), tokens)).toEqual([
      expect.stringContaining('`bannerWords`'),
    ]);
    expect(checkContrast(changed('16.91 / 15.50 / 14.27', '16.91 / 15.50'), tokens)).toHaveLength(1);
    expect(checkContrast('# Nothing', tokens)).toEqual(['no Contrast pairs table']);
  });
});

describe('UI1', () => {
  test("the document's tokens", () => {
    expect(checkTokens(document, tokens)).toEqual([]);
  });

  test('a changed value', () => {
    expect(checkTokens(changed('| `color.primary` | `#1D5BC9` |', '| `color.primary` | `#1D5BC8` |'), tokens)).toEqual([
      expect.stringContaining('`color.primary`'),
    ]);
  });

  test('a token the document lacks', () => {
    expect(checkTokens(document, withLight({ extra: '#000000' }))).toEqual([expect.stringContaining('`color.extra`')]);
  });

  test('a row with no token', () => {
    expect(checkTokens(changed('| `radius` | `8` |', '| `radius` | `8` |\n| `radiusLarge` | `16` |'), tokens)).toEqual([
      expect.stringContaining('`radiusLarge`'),
    ]);
  });

  test('a token written twice', () => {
    expect(checkTokens(changed('| `radius` | `8` |', '| `radius` | `9` |\n| `radius` | `8` |'), tokens)).toEqual([
      expect.stringContaining('`radius`'),
    ]);
  });
});
