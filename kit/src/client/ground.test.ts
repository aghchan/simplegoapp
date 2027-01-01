import createClient from 'openapi-fetch';
import { Platform } from 'react-native';

type Paths = { '/v1/orders': { get: { responses: { 200: { content: { 'application/json': { a: number } } } } } } };

describe('the test ground', () => {
  test('the address of a request', () => {
    // a phone has no page for an address to start from
    const address = Platform.OS === 'web' ? '/v1/orders' : 'http://localhost/v1/orders';

    expect(new Request(address, { credentials: 'same-origin' }).url).toBe('http://localhost/v1/orders');
  });

  test('a request of openapi-fetch, and its answer', async () => {
    const answer = new Response('{"a":1}', { headers: { 'Content-Type': 'application/json' } });
    const fetch = jest.fn(async (_: Request) => answer);
    const client = createClient<Paths>({ baseUrl: 'http://localhost', fetch });

    const { data } = await client.GET('/v1/orders');

    expect(data).toEqual({ a: 1 });
    expect(fetch).toHaveBeenCalledTimes(1);
    expect(fetch.mock.calls[0][0]).toBeInstanceOf(Request);
    expect(fetch.mock.calls[0][0].url).toBe('http://localhost/v1/orders');
  });
});
