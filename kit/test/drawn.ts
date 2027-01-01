import type { ReactElement } from 'react';

/** what assistive technology gets for a part; `level` is the web's alone */
export type Semantics = { role?: string; name?: string; level?: number; hidden: boolean };

export type Drawn = {
  count(id: string): number;
  text(id: string, index?: number): string;
  style(id: string, name: string, index?: number): string | number | undefined;
  /** the style of what a scroll view scrolls, which can have no id of its own */
  contentStyle(id: string, name: string, index?: number): string | number | undefined;
  /** the colour an icon is drawn in: the part's own, or that of the icon it holds */
  stroke(id: string, index?: number): string | undefined;
  /** the colour of a placeholder: a text input's own, or that of the text a button draws in its place */
  placeholder(id: string, index?: number): string | number | undefined;
  /** the ids of the parts inside a part, in the order they are drawn and read */
  inside(id: string, index?: number): string[];
  semantics(id: string, index?: number): Semantics;
  /** whether a control can take focus; on iOS, whether it is not unavailable, since focus there is the system's */
  focusable(id: string, index?: number): boolean;
  /** every text there is, the document's title and what the inputs hold among them */
  page(): string;
  press(id: string, index?: number): Promise<void>;
  update(element: ReactElement): Promise<void>;
  unmount(): Promise<void>;
};
