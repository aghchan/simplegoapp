import { act } from 'react';

import { type Device, setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import { tokens, useLayout, useTokens, type Tokens } from '.';

let seen: Tokens[] = [];

function Theme(): null {
  seen.push(useTokens());

  return null;
}

let wide: boolean | undefined;

function Layout(): null {
  wide = useLayout().wide;

  return null;
}

beforeEach(() => {
  seen = [];
  wide = undefined;
});

test.each<[Device['scheme'], 'light' | 'dark']>([
  ['dark', 'dark'], ['light', 'light'], [null, 'light'], [undefined, 'light'],
])('T3 scheme: %s', async (scheme, expected) => {
  setDevice({ scheme });
  await draw(<Theme />);

  expect(seen.at(-1)).toBe(tokens[expected]);
});

test('T3 change', async () => {
  await draw(<Theme />);
  expect(seen.at(-1)).toBe(tokens.light);

  await act(async () => setDevice({ scheme: 'dark' }));

  expect(seen.at(-1)).toBe(tokens.dark);
});

test.each([[639, false], [640, true]])('T4 breakpoint: %d', async (width, expected) => {
  setDevice({ width });
  await draw(<Layout />);

  expect(wide).toBe(expected);
});
