import { answerError, ApiError, unwrap } from './error';

const problem = { title: 'Not Found', status: 404, code: 'not_found', detail: 'no order of alice@example.com' };

function thrown(run: () => unknown): ApiError {
  try {
    run();
  } catch (error) {
    expect(error).toBeInstanceOf(ApiError);

    return error as ApiError;
  }
  throw new Error('nothing was thrown');
}

const answer = (status: number, headers?: Record<string, string>): Response => new Response(null, { status, headers });

describe('K3 unwrap', () => {
  test('the data of a 200', () => {
    expect(unwrap({ data: { id: 'a' }, response: answer(200) })).toEqual({ id: 'a' });
  });

  test('nothing for a 204', () => {
    expect(unwrap({ data: undefined, response: answer(204) })).toBeUndefined();
  });

  test('a problem', () => {
    const error = thrown(() => unwrap({ error: problem, response: answer(404) }));

    expect(error).toMatchObject({ name: 'ApiError', kind: 'answer', status: 404, message: '404 not_found' });
    expect(error.problem).toEqual(problem);
    expect(error.retryAfter).toBeUndefined();
    expect(`${error}`).not.toContain('alice');
  });

  test.each([['<h1>Down</h1>'], [undefined], [null], [{ code: 503 }], [{ title: 'Down' }]])(
    'a body that is no problem: %j',
    (body) => {
      const error = thrown(() => unwrap({ error: body, response: answer(503) }));

      expect(error).toMatchObject({ kind: 'answer', status: 503, message: '503' });
      expect(error.problem).toBeUndefined();
    },
  );

  test.each([['1', 1], ['30', 30], ['0', undefined], ['31', undefined], ['1.5', undefined], ['soon', undefined], ['', undefined]])(
    'a Retry-After of %j',
    (value, seconds) => {
      const headers = { 'Retry-After': value };

      expect(thrown(() => unwrap({ error: problem, response: answer(429, headers) })).retryAfter).toBe(seconds);
      expect(answerError(429, new Headers(headers), problem).retryAfter).toBe(seconds);
    },
  );
});
