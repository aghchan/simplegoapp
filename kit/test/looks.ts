import { Platform } from 'react-native';

import { tokens } from '../src/ui';
import type { Drawn } from './drawn';
import type { Look, Part, Word } from './states';
import type { Subject } from './subjects';

const { line, weight } = tokens.light;

/** the parts a subject draws on the platform the test runs on */
export const partsOf = (subject: Subject): Partial<Record<Part, string>> => subject.parts[Platform.OS === 'web' ? 'web' : 'ios'];

type Comparison = { expected: object; found: object };

const none = [undefined, 'none', 'transparent', '#00000000'];

/** what the drawn parts must have for the look, and what they have, each as one object for a readable failure */
export function compareLook(drawn: Drawn, subject: Subject, look: Look, scheme: 'light' | 'dark'): Comparison {
  const parts = partsOf(subject);
  const { color } = tokens[scheme];
  const expected: Record<string, unknown> = {};
  const found: Record<string, unknown> = {};
  const compare = (name: string, wanted: unknown, has: unknown) => {
    expected[name] = wanted;
    found[name] = has;
  };

  // a part the document sets and the component has none of says nothing about it
  for (const [part, name] of Object.entries(look.colours) as [Part, keyof typeof color][]) {
    const id = parts[part];
    if (id === undefined) continue;
    if (part === 'fill') compare('fill', color[name], drawn.style(id, 'backgroundColor'));
    else if (part === 'placeholder') compare('placeholder', color[name], drawn.placeholder(id));
    else if (part === 'icon') compare('icon', color[name], drawn.stroke(id));
    else if (part === 'border') {
      compare('border', color[name], drawn.style(id, 'borderColor'));
      compare('border width', line.border, drawn.style(id, 'borderWidth'));
    } else compare(part, color[name], drawn.style(id, 'color'));
  }

  const { fill, label, icon } = parts;
  const checks: Record<Word, () => void> = {
    'no fill': () => compare('no fill', true, none.includes(drawn.style(fill!, 'backgroundColor') as string)),
    underlined: () => compare('underlined', 'underline', drawn.style(label!, 'textDecorationLine')),
    'no underline': () => compare('no underline', true, none.includes(drawn.style(label!, 'textDecorationLine') as string)),
    strong: () => compare('strong', weight.strong, drawn.style(label!, 'fontWeight')),
    mark: () => compare('mark', color.text, drawn.stroke(icon!)),
    ring: () => {
      const outline = (name: string) => drawn.style(fill!, name);
      compare('ring', [line.ring, 'solid', color.focus], ['outlineWidth', 'outlineStyle', 'outlineColor'].map(outline));
      // outside the control, or on a full-width row inside its edge
      compare('ring place', true, [line.ringOffset, -line.ring].includes(outline('outlineOffset') as number));
    },
    'not focusable': () => compare('focusable', false, drawn.focusable(fill!)),
  };
  look.words.forEach((word) => checks[word]());

  return { expected, found };
}
