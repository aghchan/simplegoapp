const cells = (line: string): string[] =>
  line.trim().replace(/^\|/, '').replace(/(?<!\\)\|$/, '').split(/(?<!\\)\|/).map((cell) => cell.trim().replace(/\\\|/g, '|'));

const isDivider = (line: string | undefined): boolean =>
  line !== undefined && cells(line).every((cell) => /^:?-+:?$/.test(cell));

/** the rows of the index-th table under `## <heading>`, keyed by header cell; undefined with no such table */
export function readTable(markdown: string, heading: string, index = 0): Record<string, string>[] | undefined {
  const lines = markdown.split(/\r?\n/);
  const start = lines.findIndex((line) => line.trimEnd() === `## ${heading}`);
  if (start < 0) return undefined;

  const tables: string[][] = [];
  let open = false;
  for (const line of lines.slice(start + 1)) {
    if (/^##? /.test(line)) break;
    const isRow = line.trimStart().startsWith('|');
    if (isRow && !open) tables.push([]);
    if (isRow) tables[tables.length - 1].push(line);
    open = isRow;
  }

  const table = tables.filter(([, divider]) => isDivider(divider))[index];
  if (!table) return undefined;
  const [header, , ...rows] = table;

  return rows.map((row) => {
    const values = cells(row);

    return Object.fromEntries(cells(header).map((name, column) => [name, values[column] ?? '']));
  });
}

/** the backticked words of a cell, in order */
export function codeSpans(cell: string): string[] {
  return [...cell.matchAll(/`([^`]+)`/g)].map(([, words]) => words);
}
