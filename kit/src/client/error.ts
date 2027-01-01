/** the body of an answer that is no success, as pkg/http/apierror writes it */
export type Problem = {
  title: string;
  status: number;
  code: string;
  detail?: string;
  type?: string;
  instance?: string;
};

type Details = { status?: number; problem?: Problem; retryAfter?: number };

/**
 * The one error a query, a mutation and a screen see.
 * - `answer`: the server refused, with `status`, and with `problem` when it said why
 * - `timeout`: no whole answer within the request limit
 * - `network`: no answer of this API at all
 * - `ended`: the session was over first
 */
export class ApiError extends Error {
  kind: 'answer' | 'timeout' | 'network' | 'ended';
  status?: number;
  problem?: Problem;
  /** in seconds, when the server named a wait of 1 to 30 */
  retryAfter?: number;

  constructor(kind: ApiError['kind'], { status, problem, retryAfter }: Details = {}) {
    // never the server's `detail`, which may hold what a person typed
    super(kind === 'answer' ? [status, problem?.code].filter((part) => part !== undefined).join(' ') : kind);
    this.name = 'ApiError';
    this.kind = kind;
    this.status = status;
    this.problem = problem;
    this.retryAfter = retryAfter;
  }
}

const isProblem = (body: unknown): body is Problem =>
  typeof body === 'object' && body !== null && typeof (body as Partial<Problem>).code === 'string';

function readRetryAfter(value: string | null): number | undefined {
  const seconds = /^\d+$/.test(value ?? '') ? Number(value) : 0;

  return seconds >= 1 && seconds <= 30 ? seconds : undefined;
}

/** `body` is what the answer held, parsed when it was JSON */
export function answerError(status: number, headers: Headers, body: unknown): ApiError {
  return new ApiError('answer', {
    status,
    problem: isProblem(body) ? body : undefined,
    retryAfter: readRetryAfter(headers.get('Retry-After')),
  });
}

/** The data of what `api.GET(…)` and its siblings resolve with, and `undefined` for an empty success; else it throws. */
export function unwrap<T>({ data, error, response }: { data?: T; error?: unknown; response: Response }): T {
  if (!response.ok) throw answerError(response.status, response.headers, error);

  return data as T;
}
