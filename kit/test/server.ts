import { act } from 'react';

/**
 * `never`: no answer comes. `stalls`: the headers come and the body does not. `fails`: there is no connection.
 * `from` is the address that answered, after a redirect that `fetch` followed.
 */
export type Answer =
  | { status: number; body?: unknown; type?: string; headers?: Record<string, string>; from?: string }
  | 'never' | 'stalls' | 'fails';

type Reply = Answer | ((request: Request) => Answer | Promise<Answer>);

const { fetch: before } = globalThis;
let unnamed: string[] = [];

afterEach(() => {
  const asked = unnamed;
  unnamed = [];
  globalThis.fetch = before;

  // a route the test gave no answer for is a request it did not expect
  expect(asked).toEqual([]);
});

function respond(answer: Exclude<Answer, 'never' | 'fails'>): Response {
  if (answer === 'stalls') {
    const read = () => new Promise<never>(() => {});

    return Object.assign(new Response(null, { headers: { 'Content-Type': 'application/json' } }), {
      text: read, json: read, blob: read, arrayBuffer: read,
    });
  }
  const { status, body, type = 'application/json', headers, from } = answer;
  const response = body === undefined
    ? new Response(null, { status, headers })
    : new Response(typeof body === 'string' ? body : JSON.stringify(body), {
      status, headers: { 'Content-Type': type, ...headers },
    });
  if (from) Object.defineProperties(response, { url: { value: from }, redirected: { value: true } });

  return response;
}

/** Takes `fetch` until the test ends. A route is a method and a path: `GET /v1/orders`. */
export function fakeServer() {
  // as the real one answers it: empty, with no Content-Type
  const replies: Record<string, Reply> = { 'GET /health': { status: 200 } };
  const received: { route: string; request: Request }[] = [];

  globalThis.fetch = async (input, init) => {
    const request = new Request(input, init);
    const route = `${request.method} ${new URL(request.url).pathname}`;
    received.push({ route, request });
    const reply = replies[route];
    if (!reply) {
      unnamed.push(route);
      throw new TypeError(`no answer for ${route}`);
    }

    const aborted = new Promise<never>((_, reject) => {
      const stop = () => reject(new Error('aborted'));
      if (request.signal.aborted) stop();
      else request.signal.addEventListener('abort', stop);
    });
    const answer = await Promise.race([typeof reply === 'function' ? reply(request) : reply, aborted]);
    if (answer === 'fails') throw new TypeError('Network request failed');

    return answer === 'never' ? aborted : respond(answer);
  };

  const on = (route: string, reply: Reply): void => {
    replies[route] = reply;
  };

  return {
    on,
    /** keeps every request of the route waiting, until what this returns is called with the answer */
    hold: (route: string): ((answer: Answer) => Promise<void>) => {
      let letGo: (answer: Answer) => void;
      const held = new Promise<Answer>((resolve) => {
        letGo = resolve;
      });
      on(route, () => held);

      return (answer) => act(async () => letGo(answer));
    },
    calls: (route?: string): Request[] =>
      received.filter((call) => route === undefined || call.route === route).map(({ request }) => request),
  };
}
