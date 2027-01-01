import { act } from 'react';

const open = new Set<Channel>();

/** in place of the browser's `BroadcastChannel`, which jsdom leaves out: it delivers at once */
export class Channel extends EventTarget {
  constructor(readonly name: string) {
    super();
    open.add(this);
  }

  postMessage(data: unknown): void {
    [...open]
      .filter((channel) => channel !== this && channel.name === this.name)
      .forEach((channel) => channel.dispatchEvent(new MessageEvent('message', { data })));
  }

  close(): void {
    open.delete(this);
  }
}

export const resetBrowser = (): void => open.clear();

const turnPage = (type: 'pagehide' | 'pageshow'): void => {
  window.dispatchEvent(Object.assign(new Event(type), { persisted: true }));
};

/** the person leaves the page, and the browser keeps it. No `act` stands around it, so a test sees what the page drew itself. */
export function leavePage(): void {
  const environment = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean };
  const before = environment.IS_REACT_ACT_ENVIRONMENT;
  // React would report each change for the `act` it misses
  environment.IS_REACT_ACT_ENVIRONMENT = false;
  turnPage('pagehide');
  environment.IS_REACT_ACT_ENVIRONMENT = before;
}

/** the person comes Back to the page the browser kept */
export const restorePage = (): Promise<void> => act(async () => turnPage('pageshow'));

/** the tab becomes visible */
export const lookAgain = (): Promise<void> => act(async () => {
  document.dispatchEvent(new Event('visibilitychange'));
});

export const focusWindow = (): Promise<void> => act(async () => {
  window.dispatchEvent(new Event('focus'));
});

/** what one of the page's two live regions is given from now on, in order */
export function listen(name: 'status' | 'alert'): string[] {
  const heard: string[] = [];
  new MutationObserver((changes) => {
    heard.push(...changes.flatMap(({ addedNodes }) => [...addedNodes].map(({ textContent }) => textContent ?? '')));
  }).observe(document.querySelector(`[data-testid="Announcer.${name}"]`)!, { childList: true });

  return heard;
}
