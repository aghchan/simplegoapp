import type { ReactElement } from 'react';

export type Drawn = {
  count(id: string): number;
  text(id: string, index?: number): string;
  style(id: string, name: string, index?: number): string | number | undefined;
  press(id: string, index?: number): Promise<void>;
  update(element: ReactElement): Promise<void>;
  unmount(): Promise<void>;
};
