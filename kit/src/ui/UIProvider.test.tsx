import { act, useContext } from 'react';
import { SafeAreaInsetsContext } from 'react-native-safe-area-context';

import { draw } from '../../test/draw';
import { setInsets } from '../../test/mocks';
import { mockMotion } from '../../test/motion';
import { tokens, UIProvider, useMotion } from '.';
import { type UI, useUI } from './context';

type Durations = ReturnType<typeof useMotion>;

const still: Durations = { enter: 0, exit: 0, move: 0 };
const { enter, exit, move } = tokens.light.motion;
const moving: Durations = { enter, exit, move };

function Caller({ seen }: { seen: Durations[] }): null {
  seen.push(useMotion());

  return null;
}

test('T5 pending', async () => {
  mockMotion('pending');
  const seen: Durations[] = [];
  await draw(<UIProvider appName="App"><Caller seen={seen} /></UIProvider>);

  expect(seen.at(-1)).toEqual(still);
});

test.each([[true, still], [false, { enter: 200, exit: 150, move: 200 }]])('T5 answers: %s', async (reduced, expected) => {
  mockMotion(reduced);
  const seen: Durations[] = [];
  await draw(<UIProvider appName="App"><Caller seen={seen} /></UIProvider>);

  expect(seen[0]).toEqual(still);
  expect(seen.at(-1)).toEqual(expected);
});

test('T5 change', async () => {
  const motion = mockMotion(false);
  const seen: Durations[] = [];
  await draw(<UIProvider appName="App"><Caller seen={seen} /></UIProvider>);
  expect(seen.at(-1)).toEqual(moving);

  await motion.change(true);
  expect(seen.at(-1)).toEqual(still);

  await motion.change(false);
  expect(seen.at(-1)).toEqual(moving);
});

test('T5 a change before the answer: the older answer does not undo it', async () => {
  const motion = mockMotion('pending');
  let answer: (reduced: boolean) => void = () => {};
  motion.query.mockImplementation(() => new Promise<boolean>((resolve) => {
    answer = resolve;
  }));
  const seen: Durations[] = [];
  await draw(<UIProvider appName="App"><Caller seen={seen} /></UIProvider>);

  await motion.change(true);
  await act(async () => answer(false));

  expect(seen.at(-1)).toEqual(still);
});

test('T5 rejects', async () => {
  const unhandled = jest.fn();
  process.on('unhandledRejection', unhandled);
  mockMotion('rejects');
  const seen: Durations[] = [];
  await draw(<UIProvider appName="App"><Caller seen={seen} /></UIProvider>);
  // Node reports a rejection nobody took once the microtasks have run
  await new Promise((resolve) => setTimeout(resolve, 0));
  process.off('unhandledRejection', unhandled);

  expect(seen.at(-1)).toEqual(still);
  expect(unhandled).not.toHaveBeenCalled();
});

test('T5 80 callers', async () => {
  const motion = mockMotion(false);
  const seen: Durations[] = [];
  await draw(<UIProvider appName="App">{Array.from({ length: 80 }, (_, index) => <Caller key={index} seen={seen} />)}</UIProvider>);

  expect(seen.slice(-80)).toEqual(Array.from({ length: 80 }, () => moving));
  expect(motion.query).toHaveBeenCalledTimes(1);
  expect(motion.listen).toHaveBeenCalledTimes(1);
});

test('T5 one unmounts', async () => {
  const motion = mockMotion(false);
  const first: Durations[] = [];
  const second: Durations[] = [];
  const drawn = await draw(<UIProvider appName="App"><Caller key="a" seen={first} /><Caller key="b" seen={second} /></UIProvider>);
  await drawn.update(<UIProvider appName="App"><Caller key="b" seen={second} /></UIProvider>);
  const renders = first.length;

  await motion.change(true);

  expect(second.at(-1)).toEqual(still);
  expect(first).toHaveLength(renders);
});

test('T5 a later caller', async () => {
  mockMotion(false);
  const seen: Durations[] = [];
  const drawn = await draw(<UIProvider appName="App">{null}</UIProvider>);
  await drawn.update(<UIProvider appName="App"><Caller seen={seen} /></UIProvider>);

  expect(seen[0]).toEqual(moving);
});

test('T5 outside', async () => {
  await expect(draw(<Caller seen={[]} />)).rejects.toThrow('useMotion must be used inside UIProvider');
});

test('unmounting removes the listener', async () => {
  const motion = mockMotion(false);
  const drawn = await draw(<UIProvider appName="App">{null}</UIProvider>);
  const remove = jest.spyOn(motion.listen.mock.results[0].value, 'remove');

  await drawn.unmount();

  expect(remove).toHaveBeenCalledTimes(1);
});

test.each([[''], ['  ']])('an empty appName: %j', async (appName) => {
  await expect(draw(<UIProvider appName={appName}>{null}</UIProvider>)).rejects.toThrow('UIProvider needs an appName');
});

test('the safe area', async () => {
  setInsets({ top: 47 });
  const tops: (number | undefined)[] = [];
  const Inset = () => {
    tops.push(useContext(SafeAreaInsetsContext)?.top);

    return null;
  };
  await draw(<UIProvider appName="App"><Inset /></UIProvider>);

  // the first render's, because on the web the real provider then measures jsdom, which has no insets
  expect(tops[0]).toBe(47);
});

test('the shared value changes only with a Header', async () => {
  const motion = mockMotion(false);
  const seen: UI[] = [];
  const Reader = () => {
    seen.push(useUI('Reader'));

    return null;
  };
  const drawn = await draw(<UIProvider appName="App"><Reader /></UIProvider>);
  await motion.change(true);
  await drawn.update(<UIProvider appName="App"><Reader /></UIProvider>);
  expect(new Set(seen).size).toBe(1);
  expect(seen[0]).toMatchObject({ appName: 'App', hasHeader: false });

  const leave: (() => void)[] = [];
  await act(async () => {
    leave.push(seen[0].registerHeader());
  });
  expect(seen.at(-1)?.hasHeader).toBe(true);

  // one screen's Header mounts before the last one's has left
  await act(async () => {
    leave.push(seen[0].registerHeader());
  });
  await act(async () => leave[0]());
  expect(seen.at(-1)?.hasHeader).toBe(true);
  expect(new Set(seen).size).toBe(2);

  await act(async () => leave[1]());
  expect(seen.at(-1)?.hasHeader).toBe(false);
});

test('useUI outside', async () => {
  const Header = () => {
    useUI('Header');

    return null;
  };

  await expect(draw(<Header />)).rejects.toThrow('Header must be used inside UIProvider');
});
