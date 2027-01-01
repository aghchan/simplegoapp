import { codeSpans, readTable } from '../src/markdown';
import type { Tokens } from '../src/ui';

type Schemes = { light: Tokens; dark: Tokens };

export function flatten(tokens: Tokens): Record<string, string> {
  const entries = (value: unknown, name: string): [string, string][] => {
    if (Array.isArray(value)) return [[name, value.join(', ')]];
    if (typeof value !== 'object' || value === null) return [[name, String(value)]];

    return Object.entries(value).flatMap(([key, inner]) => entries(inner, name ? `${name}.${key}` : key));
  };

  return Object.fromEntries(entries(tokens, ''));
}

/** one sentence for each name whose values differ, or that only one side has */
export function checkTokens(markdown: string, tokens: Schemes): string[] {
  const perScheme = readTable(markdown, 'Tokens', 0);
  const same = readTable(markdown, 'Tokens', 1);
  if (!perScheme || !same) return ['Tokens must have two tables'];

  const rows = [
    ...perScheme.map((row) => [row.Token, row.Light, row.Dark]),
    ...same.map((row) => [row.Token, row.Value, row.Value]),
  ].map((row) => row.map((cell = '') => codeSpans(cell).join(' ')));
  const written = new Map(rows.map(([name, light, dark]) => [name, { light, dark }]));
  const repeated = rows.map(([name]) => name).filter((name, index, names) => names.indexOf(name) !== index);
  const light = flatten(tokens.light);
  const dark = flatten(tokens.dark);

  return [
    ...repeated.map((name) => `\`${name}\` has more than one row.`),
    ...[...new Set([...written.keys(), ...Object.keys(light), ...Object.keys(dark)])].flatMap((name) => {
      const row = written.get(name);
      if (!row) return [`\`${name}\` is a token with no row.`];
      if (!(name in light) || !(name in dark)) return [`\`${name}\` has a row and is not a token of both schemes.`];
      if (row.light === light[name] && row.dark === dark[name]) return [];

      return [`\`${name}\` is written ${row.light} and ${row.dark}, and the tokens hold ${light[name]} and ${dark[name]}.`];
    }),
  ];
}

const channels = (color: string): number[] => (color.slice(1).match(/../g) ?? []).map((pair) => parseInt(pair, 16));

function luminance(rgb: number[]): number {
  const [r, g, b] = rgb.map((channel) => {
    const part = channel / 255;

    return part <= 0.04045 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4;
  });

  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function ratio(a: number[], b: number[]): number {
  const [darker, lighter] = [luminance(a), luminance(b)].sort((x, y) => x - y);

  return (lighter + 0.05) / (darker + 0.05);
}

/** unrounded, because WCAG compares a ratio with its floor before any rounding */
export function contrast(foreground: string, background: string): number {
  return ratio(channels(foreground), channels(background));
}

function blend(over: string, under: string): number[] {
  const [r, g, b, alpha] = channels(over);
  const below = channels(under);

  return [r, g, b].map((channel, index) => (channel * alpha + below[index] * (255 - alpha)) / 255);
}

type Pair = { name: string; ratio: (color: Record<string, string>) => number };

/** the pairs a cell names, in the order its ratios are printed */
function pairs(cell: string, isDark: boolean): Pair[] {
  if (codeSpans(cell).includes('scrim')) {
    const edge = isDark ? 'border' : 'bg';

    return [{ name: `\`${edge}\` on \`scrim\` over \`bg\``, ratio: (color) => ratio(channels(color[edge]), blend(color.scrim, color.bg)) }];
  }
  const [fronts, backs] = cell.split(' on ').map(codeSpans);

  return fronts.flatMap((front) => (backs ?? []).map((back) => ({
    name: `\`${front}\` on \`${back}\``, ratio: (color) => contrast(color[front], color[back]),
  })));
}

/** each pair the document lists, as `` `text` on `bg` `` */
export function readPairs(markdown: string): string[] {
  return (readTable(markdown, 'Contrast pairs') ?? []).flatMap((row) => pairs(row.Pair, false)).map(({ name }) => name);
}

function checkRow(row: Record<string, string>, column: 'Light' | 'Dark', tokens: Schemes): string[] {
  const color = tokens[column === 'Light' ? 'light' : 'dark'].color;

  const named = pairs(row.Pair, column === 'Dark');
  const printed = row[column].split(' / ');
  if (named.length === 0 || named.length !== printed.length) {
    return [`${column}: the row ${row.Pair} names ${named.length} pairs and prints ${printed.length} ratios.`];
  }

  const floor = parseFloat(row.Floor);

  return named.flatMap((pair, index) => {
    const found = pair.ratio(color);
    if (!(found >= floor)) return [`${column}: ${pair.name} is ${found.toFixed(2)}, below its floor of ${floor}.`];
    if (found.toFixed(2) !== printed[index]) return [`${column}: ${pair.name} is ${found.toFixed(2)}, printed ${printed[index]}.`];

    return [];
  });
}

/** one sentence for each pair that is under its floor or printed wrong, and for each row that cannot be read */
export function checkContrast(markdown: string, tokens: Schemes): string[] {
  const rows = readTable(markdown, 'Contrast pairs');
  if (!rows) return ['no Contrast pairs table'];

  return rows.flatMap((row) => {
    const unknown = codeSpans(row.Pair).filter((name) => !(name in tokens.light.color));
    if (unknown.length > 0) return [`\`${unknown.join('`, `')}\` is no colour, in the row ${row.Pair}.`];

    return (['Light', 'Dark'] as const).flatMap((column) => checkRow(row, column, tokens));
  });
}
