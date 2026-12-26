import { codeSpans, readTable } from './markdown';

const isComponent = (name: string): boolean => /^[A-Z]/.test(name);

const firstCellNames = (row: Record<string, string>): string[] =>
  codeSpans(Object.values(row)[0] ?? '').filter(isComponent);

/**
 * One sentence for each place where a standard's or an addendum's tables and the components
 * a `src/ui/index.ts` exports disagree, and `[]` for none. It cannot tell whether a row is true.
 */
export function checkInventory(markdown: string, exported: string[]): string[] {
  const rows = readTable(markdown, 'Components');
  if (!rows) return ['no Components table'];

  const components = exported.filter(isComponent);
  const named = rows.flatMap(firstCellNames);
  const withStates = (readTable(markdown, 'Component states') ?? []).flatMap(firstCellNames);

  return [
    ...rows.flatMap((row, index) => [
      ...(firstCellNames(row).length === 1 ? [] : [`Components row ${index + 1} must name one component`]),
      ...(['yes', 'no'].includes(row.Interactive) ? [] : [`Components row ${index + 1}: Interactive must be yes or no`]),
    ]),
    ...components
      .filter((name) => !named.includes(name))
      .map((name) => `\`${name}\` is exported and has no row in Components`),
    ...named
      .filter((name) => !components.includes(name))
      .map((name) => `\`${name}\` has a row in Components and is not exported`),
    ...rows
      .filter((row) => row.Interactive === 'yes')
      .flatMap(firstCellNames)
      .filter((name) => !withStates.includes(name))
      .map((name) => `\`${name}\` is interactive and has no row in Component states`),
  ];
}
