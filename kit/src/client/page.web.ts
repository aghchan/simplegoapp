/** The browser's address. It is a module of its own because jsdom's `location` cannot be replaced in a test. */
export const page = {
  assign: (address: string): void => window.location.assign(address),
  replace: (address: string): void => window.location.replace(address),
  path: (): string => window.location.pathname,
  query: (): URLSearchParams => new URLSearchParams(window.location.search),
};
