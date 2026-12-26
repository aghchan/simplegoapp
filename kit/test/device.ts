import { useSyncExternalStore } from 'react';

export type Device = { scheme: 'light' | 'dark' | null | undefined; width: number; height: number };

const initial: Device = { scheme: 'light', width: 320, height: 640 };
let device = initial;
const listeners = new Set<() => void>();

export function setDevice(next: Partial<Device>): void {
  device = { ...device, ...next };
  listeners.forEach((listener) => listener());
}

export function resetDevice(): void {
  setDevice(initial);
}

export function useDevice(): Device {
  return useSyncExternalStore((listener) => {
    listeners.add(listener);

    return () => listeners.delete(listener);
  }, () => device);
}
