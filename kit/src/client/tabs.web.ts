export type TabMessage = { subject: string } | { ended: 'signout' | 'expired' };

function read(data: unknown): TabMessage | undefined {
  const { subject, ended } = (data ?? {}) as Record<string, unknown>;
  if (typeof subject === 'string') return { subject };

  return ended === 'signout' || ended === 'expired' ? { ended } : undefined;
}

/** The app's tabs and windows in one browser, which share one cookie. `tell` reaches the others, never this one. */
export function openTabs(onMessage: (message: TabMessage) => void): { tell(message: TabMessage): void; close(): void } {
  const channel = new BroadcastChannel('sga.session');
  channel.addEventListener('message', ({ data }) => {
    const message = read(data);
    if (message) onMessage(message);
  });

  return {
    tell: (message) => channel.postMessage(message),
    close: () => channel.close(),
  };
}
