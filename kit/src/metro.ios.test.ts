import { createServer, request, type IncomingMessage, type Server, type ServerResponse } from 'http';
import type { AddressInfo } from 'net';

import { withKit } from '../metro';

type Handler = (request: IncomingMessage, response: ServerResponse, next: (error?: unknown) => void) => void;
type Got = { method?: string; address?: string; headers: IncomingMessage['headers']; body: string };
type Answer = { status: number; headers: string[]; body: string };

const reservedPaths = ['^/v[0-9]+(/|$)', '^/auth/', '^/\\.well-known/', '^/health(/|$)'];

const metro: Handler = (_, response) => {
  response.end('metro');
};

let servers: Server[] = [];
let got: Got[] = [];
/** the requests the target was still answering when their connection closed */
let left: string[] = [];

afterEach(async () => {
  const open = servers;
  servers = [];
  got = [];
  left = [];
  await Promise.all(
    open.map((server) => new Promise((done) => {
      server.close(done);
      // a test that failed may have left one open
      server.closeAllConnections();
    })),
  );
});

/** waits until `met`, for 2 s at most, so a case that fails ends */
async function until(met: () => boolean): Promise<void> {
  const end = Date.now() + 2000;
  while (!met() && Date.now() < end) await new Promise((done) => setTimeout(done, 5));
}

/** starts a server on a free port of this computer and gives its address */
async function listen(handler: (request: IncomingMessage, response: ServerResponse) => void): Promise<string> {
  const server = createServer(handler);
  servers.push(server);
  await new Promise<void>((done) => server.listen(0, '127.0.0.1', done));

  return `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
}

/** the Go server's stand-in: it records each request and answers as its path says */
function target(): Promise<string> {
  return listen((incoming, response) => {
    const chunks: Buffer[] = [];
    incoming.on('data', (chunk: Buffer) => chunks.push(chunk));
    incoming.on('end', () => {
      const { method, url: address, headers } = incoming;
      got.push({ method, address, headers, body: Buffer.concat(chunks).toString() });

      if (address === '/v1/cut' || address === '/v1/reset') {
        response.writeHead(200, { 'Content-Length': '1000' });
        response.write('{"d', () => (address === '/v1/cut' ? response.destroy() : incoming.socket.resetAndDestroy()));
      } else if (address === '/v1/late') {
        // the head and a part of the body reach the proxy first, and the reset a moment after them
        response.writeHead(200, { 'Content-Length': '1000' });
        response.write('{"d', () => setTimeout(() => incoming.socket.resetAndDestroy(), 100));
      } else if (address === '/v1/never') {
        response.on('close', () => left.push(address));
      } else if (method === 'POST') {
        response.writeHead(201, { Location: '/v1/orders/1' }).end('{"id":"1"}');
      } else if (address?.startsWith('/auth/callback')) {
        response.writeHead(303, { Location: '/signin?error=restart' }).end();
      } else {
        response.writeHead(200, ['Content-Type', 'application/json', 'Set-Cookie', 'a=1; Path=/', 'Set-Cookie', 'b=2; Path=/']);
        response.end('{"data":[]}');
      }
    });
  });
}

/** Metro's stand-in, with the proxy to `to` in front of it */
function proxy(to: string, config: Parameters<typeof withKit>[0] = {}): Promise<string> {
  const handler = withKit(config, { reservedPaths, target: to }).server!.enhanceMiddleware!(metro, undefined);

  return listen((incoming, response) => handler(incoming, response, () => response.writeHead(404).end()));
}

function ask(origin: string, path: string, options: { method?: string; headers?: Record<string, string>; body?: string } = {}) {
  return new Promise<Answer>((done, fail) => {
    const { method = 'GET', headers, body } = options;
    const outgoing = request(origin + path, { method, headers, agent: false }, (response) => {
      const chunks: Buffer[] = [];
      response.on('data', (chunk: Buffer) => chunks.push(chunk));
      response.on('end', () => {
        done({ status: response.statusCode!, headers: response.rawHeaders, body: Buffer.concat(chunks).toString() });
      });
    });
    outgoing.on('error', fail);
    outgoing.end(body);
  });
}

/** each value of one header of an answer, in the order sent */
function header(answer: Answer, name: string): string[] {
  return answer.headers.flatMap((value, index) =>
    index % 2 === 1 && answer.headers[index - 1].toLowerCase() === name ? [value] : []);
}

describe('withKit', () => {
  test('K21 a GET passes unchanged', async () => {
    const origin = await proxy(await target());

    const answer = await ask(origin, '/v1/orders?limit=20', { headers: { 'Sec-Fetch-Site': 'same-origin', Cookie: 'a=b' } });

    expect(got).toHaveLength(1);
    expect(got[0]).toMatchObject({ method: 'GET', address: '/v1/orders?limit=20', body: '' });
    expect(got[0].headers['sec-fetch-site']).toBe('same-origin');
    expect(got[0].headers.cookie).toBe('a=b');
    expect(answer.status).toBe(200);
    expect(answer.body).toBe('{"data":[]}');
    expect(header(answer, 'content-type')).toEqual(['application/json']);
    expect(header(answer, 'set-cookie')).toEqual(['a=1; Path=/', 'b=2; Path=/']);
  });

  test('K21 a POST with a body', async () => {
    const origin = await proxy(await target());
    const body = '{"sku":"a","quantity":1}';

    const answer = await ask(origin, '/v1/orders', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body });

    expect(got).toHaveLength(1);
    expect(got[0]).toMatchObject({ method: 'POST', address: '/v1/orders', body });
    expect(got[0].headers['content-type']).toBe('application/json');
    expect(answer.status).toBe(201);
    expect(header(answer, 'location')).toEqual(['/v1/orders/1']);
    expect(answer.body).toBe('{"id":"1"}');
  });

  test('K21 a 303 is not followed', async () => {
    const origin = await proxy(await target());

    const answer = await ask(origin, '/auth/callback?code=c&state=s');

    expect(answer.status).toBe(303);
    expect(header(answer, 'location')).toEqual(['/signin?error=restart']);
    expect(got.map(({ address }) => address)).toEqual(['/auth/callback?code=c&state=s']);
  });

  test('K21 another path is Metro\'s', async () => {
    const origin = await proxy(await target());

    for (const path of ['/', '/index.bundle?platform=web', '/healthy', '/orders?next=/v1/orders']) {
      expect(await ask(origin, path)).toMatchObject({ status: 200, body: 'metro' });
    }
    expect(got).toEqual([]);

    for (const path of ['/health', '/auth/session', '/.well-known/x', '/health?x=1', '/v1?x=1']) {
      expect((await ask(origin, path)).body).toBe('{"data":[]}');
    }
    expect(got.map(({ address }) => address)).toEqual(['/health', '/auth/session', '/.well-known/x', '/health?x=1', '/v1?x=1']);
  });

  test.each(['/v1/cut', '/v1/reset', '/v1/late'])('K21 an answer cut off after its head: %s', async (path) => {
    const origin = await proxy(await target());

    const cut = await new Promise<{ status?: number; body: string; ended: boolean } | 'still open'>((done) => {
      const outgoing = request(origin + path, { agent: false }, (response) => {
        let body = '';
        response.on('data', (chunk: Buffer) => (body += chunk.toString()));
        response.on('error', () => {});
        response.on('close', () => done({ status: response.statusCode, body, ended: response.complete }));
      });
      outgoing.on('error', () => done({ body: '', ended: false }));
      outgoing.end();
      const limit = setTimeout(() => {
        done('still open');
        outgoing.destroy();
      }, 2000);
      outgoing.on('close', () => clearTimeout(limit));
    });

    expect(cut).toEqual({ status: 200, body: '{"d', ended: false });
    expect((await ask(origin, '/health')).body).toBe('{"data":[]}');
  });

  test('K21 a browser that leaves', async () => {
    const origin = await proxy(await target());

    const outgoing = request(`${origin}/v1/never`, { method: 'POST', agent: false });
    outgoing.on('error', () => {});
    outgoing.end('{}');
    await until(() => got.length > 0);
    expect(left).toEqual([]);
    outgoing.destroy();
    await until(() => left.length > 0);

    expect(left).toEqual(['/v1/never']);
    expect((await ask(origin, '/health')).body).toBe('{"data":[]}');
  });

  test('K21 a request with Upgrade is Metro\'s', async () => {
    const origin = await proxy(await target());

    const answer = await ask(origin, '/v1/socket', { headers: { Upgrade: 'websocket' } });

    expect(answer).toMatchObject({ status: 200, body: 'metro' });
    expect(got).toEqual([]);
  });

  test('K21 a closed port', async () => {
    const closed = await target();
    await new Promise((done) => servers.pop()!.close(done));
    const origin = await proxy(closed);

    const answer = await ask(origin, '/v1/orders');

    expect(answer.status).toBe(502);
    expect(header(answer, 'content-type')).toEqual(['application/problem+json']);
    expect(JSON.parse(answer.body)).toEqual({
      type: 'about:blank', title: 'Bad Gateway', status: 502, code: 'unavailable', detail: `no server at ${closed}`,
    });
  });

  test('K21 an enhanceMiddleware already there still runs', async () => {
    const earlier = (middleware: Handler): Handler => (incoming, response, next) => {
      response.setHeader('X-Earlier', '1');
      middleware(incoming, response, next);
    };
    const config = { projectRoot: '/app', server: { port: 8081, enhanceMiddleware: earlier } };
    const made = withKit(config, { reservedPaths, target: await target() });

    expect(config.server.enhanceMiddleware).toBe(earlier);
    expect(made).toMatchObject({ projectRoot: '/app', server: { port: 8081 } });

    const handler = made.server.enhanceMiddleware(metro, undefined);
    const origin = await listen((incoming, response) => handler(incoming, response, () => response.end()));

    const answer = await ask(origin, '/');

    expect(answer.body).toBe('metro');
    expect(header(answer, 'x-earlier')).toEqual(['1']);
    expect((await ask(origin, '/health')).body).toBe('{"data":[]}');
  });

  test.each([
    ['none', {}],
    ['a string', { reservedPaths: '^/v1/' }],
  ])('K21 no reservedPaths throws: %s', (_, options) => {
    expect(() => withKit({}, options as unknown as { reservedPaths: string[] })).toThrow(new Error('withKit needs reservedPaths'));
  });
});
