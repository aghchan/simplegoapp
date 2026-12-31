/**
 * Throws `<component>: href must be an app path` unless `href` is a path inside the app. One leading slash is not
 * enough: a browser reads `\` as `/` and drops tabs and newlines, and the router drops groups such as `(a)`, so
 * each of those can hide the `//` that starts another site's address.
 */
export function assertAppPath(component: string, href: string): void {
  const [path] = href.split(/[?#]/, 1);
  if (!path.startsWith('/') || path.includes('//') || /[\\\u0000-\u0020\u007F]/.test(href)) {
    throw new Error(`${component}: href must be an app path`);
  }
}
