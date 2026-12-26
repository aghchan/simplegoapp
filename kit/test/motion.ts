import { act } from 'react';
import { AccessibilityInfo } from 'react-native';

type Listener = (reduced: boolean) => void;
type Motion = { query: jest.SpyInstance; listen: jest.SpyInstance; change(reduced: boolean): Promise<void> };

const { isReduceMotionEnabled, addEventListener } = AccessibilityInfo;

// the iOS preset's functions are mocks already, and spyOn would change those for the rest of the file
beforeEach(() => {
  Object.assign(AccessibilityInfo, {
    isReduceMotionEnabled: () => isReduceMotionEnabled(),
    addEventListener: (...args: Parameters<typeof addEventListener>) => addEventListener(...args),
  });
});

const answers = {
  pending: () => new Promise<boolean>(() => {}),
  rejects: () => Promise.reject(new Error('no answer')),
};

/** the device's reduced-motion setting, for the test that calls it */
export function mockMotion(answer: boolean | 'pending' | 'rejects'): Motion {
  const listeners = new Set<Listener>();
  const query = jest.spyOn(AccessibilityInfo, 'isReduceMotionEnabled')
    .mockImplementation(typeof answer === 'boolean' ? () => Promise.resolve(answer) : answers[answer]);
  const listen = jest.spyOn(AccessibilityInfo, 'addEventListener').mockImplementation(((_: string, listener: Listener) => {
    listeners.add(listener);

    return { remove: () => listeners.delete(listener) };
  }) as unknown as typeof addEventListener);

  return {
    query,
    listen,
    change: async (reduced) => {
      await act(async () => {
        listeners.forEach((listener) => listener(reduced));
      });
    },
  };
}
