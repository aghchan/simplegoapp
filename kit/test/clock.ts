import { act } from 'react';

/** puts the timers in the test's hands, and leaves alone those that React and the router wait on */
export const holdClock = (): void => {
  jest.useFakeTimers({ doNotFake: ['queueMicrotask', 'nextTick', 'setImmediate'] });
};

export const pass = (ms: number): Promise<void> => act(async () => {
  jest.advanceTimersByTime(ms);
});
