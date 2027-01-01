import { screen } from '@testing-library/react';
import { useLayoutEffect } from 'react';

import { draw } from '../../test/draw';
import { UIProvider } from '.';
import { type UI, useAnnounced, useUI } from './context';

let ui: UI;

function Caller(): null {
  ui = useUI('Caller');

  return null;
}

function Announced({ text, urgent = false }: { text?: string; urgent?: boolean }): null {
  useAnnounced(text, urgent);

  return null;
}

const region = (role: 'status' | 'alert') => screen.getByRole(role);

test('T5 no matchMedia', async () => {
  expect(window.matchMedia).toBeUndefined();

  const drawn = await draw(<UIProvider appName="App">{null}</UIProvider>);

  await expect(drawn.unmount()).resolves.toBeUndefined();
});

test('the regions', async () => {
  const first: (string | null)[][] = [];
  const Watcher = () => {
    useLayoutEffect(() => {
      first.push([...document.querySelectorAll('[role="status"], [role="alert"]')].map((found) => found.getAttribute('role')));
    }, []);

    return null;
  };
  await draw(<UIProvider appName="App"><Watcher /></UIProvider>);

  expect(first).toEqual([['status', 'alert']]);
  // a role query passes over what is out of the accessibility tree
  for (const role of ['status', 'alert'] as const) {
    expect(region(role).childNodes).toHaveLength(0);
    expect(getComputedStyle(region(role)).opacity).toBe('0');
    expect(getComputedStyle(region(role)).position).toBe('absolute');
    expect(region(role).dataset.testid).toBe(`Announcer.${role}`);
  }
});

test.each([['status', 'alert', false], ['alert', 'status', true]] as const)('announce: %s', async (role, other, urgent) => {
  await draw(<UIProvider appName="App"><Caller /></UIProvider>);

  const withdraw = ui.announce('Saved.', urgent);
  expect(region(role).textContent).toBe('Saved.');
  expect(region(other).textContent).toBe('');

  withdraw();
  expect(region(role).textContent).toBe('');

  // the later text is the same, so its words alone cannot tell the two apart
  const late = ui.announce('Saved.', urgent);
  ui.announce('Saved.', urgent);
  late();
  expect(region(role).textContent).toBe('Saved.');
});

test('announce again', async () => {
  await draw(<UIProvider appName="App"><Caller /></UIProvider>);
  ui.announce('Saved.', false);
  const observer = new MutationObserver(() => {});
  observer.observe(region('status'), { childList: true, characterData: true, subtree: true });

  ui.announce('Saved.', false);

  expect(observer.takeRecords().map((change) => [change.removedNodes.length, change.addedNodes.length])).toEqual([[1, 0], [0, 1]]);
  expect(region('status').textContent).toBe('Saved.');
});

test('announce keeps its text when the provider renders again, and is safe once it has gone', async () => {
  const drawn = await draw(<UIProvider appName="App"><Caller /></UIProvider>);
  const withdraw = ui.announce('Saved.', false);

  await drawn.update(<UIProvider appName="Other"><Caller /></UIProvider>);
  expect(region('status').textContent).toBe('Saved.');

  await drawn.unmount();
  expect(withdraw).not.toThrow();
  expect(() => ui.announce('Saved.', false)()).not.toThrow();
});

test('useAnnounced', async () => {
  const drawn = await draw(<UIProvider appName="App"><Announced /></UIProvider>);
  expect(region('status').textContent).toBe('');

  await drawn.update(<UIProvider appName="App"><Announced text="Offline." /></UIProvider>);
  expect(region('status').textContent).toBe('Offline.');

  await drawn.update(<UIProvider appName="App"><Announced text="Trying again…" /></UIProvider>);
  expect(region('status').textContent).toBe('Trying again…');

  await drawn.update(<UIProvider appName="App"><Announced text="Failed." urgent /></UIProvider>);
  expect(region('status').textContent).toBe('');
  expect(region('alert').textContent).toBe('Failed.');

  await drawn.update(<UIProvider appName="App">{null}</UIProvider>);
  expect(region('alert').textContent).toBe('');
});
