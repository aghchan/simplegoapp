// CommonJS, since an app's metro.config.js requires it before anything is compiled.

const http = require('node:http');

/**
 * @typedef {(
 *   request: import('node:http').IncomingMessage,
 *   response: import('node:http').ServerResponse,
 *   next: (error?: unknown) => void,
 * ) => void} Handler
 */

/**
 * Gives an app's Metro configuration a development proxy to its Go server, so that the browser sees one origin as
 * in production. A request whose path matches a pattern of `reservedPaths` goes to `target` and its answer comes
 * back as it is; any other request, and any that asks for an upgrade, is Metro's.
 *
 * @template {{ server?: { enhanceMiddleware?: (middleware: Handler, server: unknown) => Handler } }} Config
 * @param {Config} config  getDefaultConfig(__dirname)
 * @param {{ reservedPaths: string[]; target?: string }} options  target: default 'http://127.0.0.1:8080'
 * @returns {Config & { server: { enhanceMiddleware: (middleware: Handler, server: unknown) => Handler } }}
 */
function withKit(config, options) {
  const { reservedPaths, target = 'http://127.0.0.1:8080' } = options ?? {};
  if (!Array.isArray(reservedPaths)) throw new Error('withKit needs reservedPaths');

  const patterns = reservedPaths.map((pattern) => new RegExp(pattern));
  const { hostname, port } = new URL(target);
  const earlier = config.server?.enhanceMiddleware;

  /** @type {Handler} */
  const proxy = (request, response) => {
    const { method, url: path, rawHeaders: headers } = request;
    const outgoing = http.request({ hostname, port, method, path, headers, agent: false }, (answer) => {
      response.writeHead(answer.statusCode ?? 502, answer.statusMessage, answer.rawHeaders);
      answer.pipe(response);
      // an answer cut off after its head cannot become a 502, so the browser's is cut short too
      answer.on('close', () => {
        if (!answer.complete) response.destroy();
      });
    });

    // a browser that has left is owed nothing more, so the server is asked nothing more
    response.on('close', () => {
      if (!response.writableFinished) outgoing.destroy();
    });
    outgoing.on('error', () => {
      // no 502 for a browser that has left, nor after a head: a reset that comes after the head is reported here too
      if (response.destroyed || response.headersSent) return void response.destroy();

      response.writeHead(502, { 'Content-Type': 'application/problem+json' });
      response.end(JSON.stringify({
        type: 'about:blank', title: 'Bad Gateway', status: 502, code: 'unavailable', detail: `no server at ${target}`,
      }));
    });
    request.pipe(outgoing);
  };

  /** @type {(middleware: Handler, server: unknown) => Handler} */
  const enhanceMiddleware = (middleware, server) => {
    const metro = earlier ? earlier(middleware, server) : middleware;

    return (request, response, next) => {
      const path = (request.url ?? '').split('?')[0];
      const reserved = !request.headers.upgrade && patterns.some((pattern) => pattern.test(path));

      return (reserved ? proxy : metro)(request, response, next);
    };
  };

  return { ...config, server: { ...config.server, enhanceMiddleware } };
}

module.exports = { withKit };
