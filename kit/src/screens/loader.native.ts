/** A phone's bundle is one file, so no error is the loader's. */
export function reloadFor(_error: Error): boolean {
  return false;
}
