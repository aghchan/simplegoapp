import { act, fireEvent, render } from '@testing-library/react';
import type { ReactElement } from 'react';

import type { Drawn } from './drawn';

const names: Record<string, string> = {
  borderColor: 'border-top-color', borderWidth: 'border-top-width', borderStyle: 'border-top-style',
  borderRadius: 'border-top-left-radius',
  // react-native-web writes the shorthand, and jsdom reads no longhand out of it
  textDecorationLine: 'text-decoration',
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

function readStyle(drawn: HTMLElement, name: string): string | number | undefined {
  const property = names[name] ?? name.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`);

  return value(drawn.style.getPropertyValue(property) || getComputedStyle(drawn).getPropertyValue(property));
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
    style: (id, name, index = 0) => readStyle(node(id, index), name),
    contentStyle: (id, name, index = 0) => readStyle(node(id, index).firstElementChild as HTMLElement, name),
    stroke: (id, index = 0) => {
      const drawn = node(id, index);

      return (drawn.matches('svg') ? drawn : drawn.querySelector('svg'))?.getAttribute('stroke') ?? undefined;
    },
    placeholder: (id, index = 0) => {
      const drawn = node(id, index);
      // react-native-web hands the colour to its `::placeholder` rule in a property of its own
      const own = drawn.style.getPropertyValue('--placeholderTextColor') || undefined;

      return own ?? (drawn.matches('input, textarea') ? undefined : readStyle(drawn, 'color'));
    },
    inside: (id, index = 0) =>
      [...node(id, index).querySelectorAll<HTMLElement>('[data-testid]')].map((part) => part.dataset.testid!),
    focusable: (id, index = 0) => node(id, index).tabIndex >= 0 && !node(id, index).matches(':disabled'),
    semantics: (id, index = 0) => {
      const drawn = node(id, index);
      const level = drawn.getAttribute('aria-level');

      return {
        role: drawn.getAttribute('role') ?? undefined,
        name: drawn.getAttribute('aria-label') ?? undefined,
        level: level === null ? undefined : Number(level),
        hidden: drawn.closest('[aria-hidden="true"]') !== null,
      };
    },
    page: () => [document.documentElement.textContent, ...[...document.querySelectorAll('input')].map(({ value: typed }) => typed)].join(' '),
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
