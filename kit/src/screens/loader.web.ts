import { page } from '../client/page';

/**
 * Loads the page anew when `error` is the loader's, and says whether it did. The export's loader rejects with an error
 * named `AsyncRequireError` when a route's script does not load, after a release took the file away, and the router
 * keeps that failure for as long as the page lives: a `retry` would draw it again, and only a new page asks again.
 */
export function reloadFor(error: Error): boolean {
  if (error.name !== 'AsyncRequireError') return false;

  page.reload();
  return true;
}
