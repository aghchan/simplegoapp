import { readTable } from '../src/markdown';
import { tokens, type Tokens } from '../src/ui';

const parts = ['fill', 'label', 'icon', 'value', 'placeholder', 'border'] as const;
const words = ['no fill', 'underlined', 'no underline', 'strong', 'mark', 'ring', 'not focusable'] as const;
const columns = ['Rest', 'Hover', 'Pressed', 'Focus', 'Disabled'] as const;
const others = ['Busy', 'Error', 'Chosen', 'Current'] as const;

export type Part = (typeof parts)[number];
export type Word = (typeof words)[number];
export type State = (typeof columns)[number] | (typeof others)[number];
export type Look = { colours: Partial<Record<Part, keyof Tokens['color']>>; words: Set<Word> };
export type Looks = Partial<Record<State, Look>>;

const isOneOf = <T extends string>(list: readonly T[], word: string): word is T => (list as readonly string[]).includes(word);
const plain = (cell: string): string => cell.replaceAll('`', '');

/**
 * The document's `## Component states`: one entry per component and row, its `as …` cells resolved and a state
 * it does not have left out. A look holds what its own cell sets, and `drawnLook` lays it over Rest.
 */
export function readStates(markdown: string): { row: string; component: string; looks: Looks }[] {
  const rows = readTable(markdown, 'Component states');
  if (!rows) throw new Error('no Component states table');

  /** the cell itself, or the one it copies */
  const resolve = (row: Record<string, string>, column: string, seen: string[] = []): string => {
    const cell = row[column];
    const place = `${plain(row.Component)}, ${column}`;
    const [, copied] = plain(cell).match(/^as (.+)$/) ?? [];
    if (copied === undefined) return cell;
    if (seen.includes(place)) throw new Error(`${place} copies itself`);
    if (copied in row) return resolve(row, copied, [...seen, place]);
    const other = rows.find((candidate) => plain(candidate.Component) === copied);
    if (!other) throw new Error(`unknown phrase "${plain(cell)}" in ${place}`);

    return resolve(other, column, [...seen, place]);
  };

  const readLook = (cell: string, place: string): Look => {
    const look: Look = { colours: {}, words: new Set() };
    for (const phrase of cell.split(', ')) {
      const [, colour, part] = phrase.match(/^`(\w+)` (\w+)$/) ?? [];
      if (isOneOf(words, phrase)) look.words.add(phrase);
      else if (part !== undefined && isOneOf(parts, part) && colour in tokens.light.color) {
        look.colours[part] = colour as keyof Tokens['color'];
      }
      else throw new Error(`unknown phrase "${phrase}" in ${place}`);
    }

    return look;
  };

  return rows.flatMap((row) => {
    const place = plain(row.Component);
    const looks: Looks = {};
    for (const column of columns) {
      const cell = resolve(row, column);
      if (cell !== 'none') looks[column] = readLook(cell, `${place}, ${column}`);
    }
    const other = resolve(row, 'Other');
    if (other !== 'none') {
      const [, name, cell] = other.match(/^(\w+): (.+)$/) ?? [];
      if (name === undefined || !isOneOf(others, name)) throw new Error(`unknown phrase "${other}" in ${place}, Other`);
      looks[name] = readLook(cell, `${place}, Other`);
    }

    // one row can name several components, and `Button` primary names one with a variant
    return place.split(', ').map((name) => ({ row: name, component: name.split(' ')[0], looks }));
  });
}

function lay(under: Look, over: Look): Look {
  const look: Look = { colours: { ...under.colours, ...over.colours }, words: new Set([...under.words, ...over.words]) };
  if (over.colours.fill) look.words.delete('no fill');
  if (over.words.has('no fill')) delete look.colours.fill;
  if (over.words.has('no underline')) look.words.delete('underlined');

  return look;
}

/** What is drawn in a state a prop sets, and in one a pointer or the keyboard adds to it: the document's rules on overlaps. */
export function drawnLook(looks: Looks, set: State, entered?: State): Look {
  const wins = set === 'Disabled' || set === 'Busy';
  const layers = [wins ? undefined : entered, set].flatMap((state) => (state && state !== 'Rest' ? [looks[state]!] : []));
  const look = layers.reduce(lay, looks.Rest!);
  // the ring is always added on top
  if (entered === 'Focus') look.words.add('ring');

  return look;
}
