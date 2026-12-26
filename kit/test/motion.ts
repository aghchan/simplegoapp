import { act } from 'react';
import { AccessibilityInfo, Animated } from 'react-native';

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

const { timing } = Animated;

/**
 * Each animation started from now on: where it goes, for how long, and how far its easing is at half of the time.
 * Under jest none moves by itself, so this is what shows that one was started.
 */
export function recordTimings(): [toValue: unknown, duration: number | undefined, halfway: number | undefined][] {
  const started: ReturnType<typeof recordTimings> = [];
  jest.spyOn(Animated, 'timing').mockImplementation((value, config) => {
    const animation = timing(value, config);

    return {
      ...animation,
      start: (done) => {
        started.push([config.toValue, config.duration, config.easing?.(0.5)]);
        animation.start(done);
      },
    };
  });

  return started;
}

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
