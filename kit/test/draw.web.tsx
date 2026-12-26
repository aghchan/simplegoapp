import { act, fireEvent, render } from '@testing-library/react';
import type { ReactElement } from 'react';

import type { Drawn } from './drawn';

const names: Record<string, string> = {
  borderColor: 'border-top-color', borderWidth: 'border-top-width', borderStyle: 'border-top-style',
  borderRadius: 'border-top-left-radius',
};

function value(text: string): string | number | undefined {
  if (text === '') return undefined;
  if (/^-?[\d.]+(px)?$/.test(text)) return parseFloat(text);
  const colour = text.match(/^rgba?\((\d+), (\d+), (\d+)(?:, ([\d.]+))?\)$/);
  if (!colour) return text;
  const [, r, g, b, a] = colour;
  const channels = [r, g, b].map(Number);
  if (a !== undefined) channels.push(Math.round(Number(a) * 255));

  return `#${channels.map((c) => c.toString(16).padStart(2, '0')).join('')}`.toUpperCase();
}

export async function draw(element: ReactElement): Promise<Drawn> {
  const result = render(element);
  await act(async () => {});
  const all = (id: string) => [...document.querySelectorAll<HTMLElement>(`[data-testid="${id}"]`)];
  const node = (id: string, index: number) => {
    const found = all(id)[index];
    if (!found) throw new Error(`no part ${id} at ${index}`);

    return found;
  };

  return {
    count: (id) => all(id).length,
    text: (id, index = 0) => node(id, index).textContent ?? '',
    style: (id, name, index = 0) => {
      const property = names[name] ?? name.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`);
      const drawn = node(id, index);

      return value(drawn.style.getPropertyValue(property) || getComputedStyle(drawn).getPropertyValue(property));
    },
    press: async (id, index = 0) => {
      await act(async () => {
        fireEvent.click(node(id, index));
      });
    },
    update: async (next) => {
      result.rerender(next);
      await act(async () => {});
    },
    unmount: async () => {
      result.unmount();
      await act(async () => {});
    },
  };
}
