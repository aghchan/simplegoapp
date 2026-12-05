// The purge's real IO: GitHub's REST API through fetch, git through ci-exec.ts. It logs nothing itself.
import { isAncestor, run } from "./ci-exec.ts";
import type { Answer, Cache, Hints, PurgeIO, Run } from "./cache-purge-lib.ts";

export interface PurgeIOOptions {
  apiUrl: string;
  repository: string;
  token: string;
  dir: string;
  log?: (line: string) => void;
}

const REQUEST_TIMEOUT_MS = 30_000;
const PER_PAGE = "100";

type Send = { kind: "response"; status: number; headers: Headers; text: string } | { kind: "network" };

export function createPurgeIO(o: PurgeIOOptions): PurgeIO {
  const repo = `repos/${o.repository}`;
  // git sees PATH, HOME and no prompt, never the token.
  const env: NodeJS.ProcessEnv = { GIT_TERMINAL_PROMPT: "0" };
  if (process.env.PATH !== undefined) env.PATH = process.env.PATH;
  if (process.env.HOME !== undefined) env.HOME = process.env.HOME;
  const git = { cwd: o.dir, env };

  async function send(method: "GET" | "DELETE", path: string, query?: URLSearchParams): Promise<Send> {
    const url = `${o.apiUrl.replace(/\/+$/, "")}/${path}${query ? `?${query}` : ""}`;
    try {
      const res = await fetch(url, {
        method,
        headers: {
          Authorization: `Bearer ${o.token}`,
          Accept: "application/vnd.github+json",
          "X-GitHub-Api-Version": "2022-11-28",
        },
        signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
      });
      // A 200's body is read here, inside the try, so a transport failure or the timeout mid-body is
      // `network`. Any other answer is judged by its status alone.
      const text = res.status === 200 ? await res.text() : "";
      return { kind: "response", status: res.status, headers: res.headers, text };
    } catch {
      return { kind: "network" };
    }
  }

  function refused(r: Extract<Send, { kind: "response" }>): Answer<never> {
    const hints: Hints = {
      retryAfter: r.headers.get("retry-after"),
      rateRemaining: r.headers.get("x-ratelimit-remaining"),
      rateReset: r.headers.get("x-ratelimit-reset"),
    };
    return { kind: "status", status: r.status, hints };
  }

  async function list<T>(
    path: string,
    query: URLSearchParams,
    field: "workflow_runs" | "actions_caches",
    map: (item: Record<string, unknown>) => T,
  ): Promise<Answer<{ totalCount: number; items: T[] }>> {
    const r = await send("GET", path, query);
    if (r.kind === "network") return r;
    if (r.status !== 200) return refused(r);
    let body: unknown;
    try {
      body = JSON.parse(r.text);
    } catch {
      return { kind: "malformed" };
    }
    const b = body as Record<string, unknown> | null;
    const count = b?.total_count;
    if (typeof count !== "number" || !Number.isInteger(count) || count < 0) return { kind: "malformed" };
    const items = b?.[field];
    if (items === undefined && count === 0) return { kind: "ok", value: { totalCount: 0, items: [] } };
    if (!Array.isArray(items)) return { kind: "malformed" };
    const rows = items.map((i) => map((i ?? {}) as Record<string, unknown>));
    return { kind: "ok", value: { totalCount: count, items: rows } };
  }

  return {
    listRuns: (from, to, page) =>
      list<Run>(
        `${repo}/actions/workflows/basetobase-agent.yml/runs`,
        new URLSearchParams({
          branch: "main",
          created: `${from}..${to}`,
          per_page: PER_PAGE,
          page: String(page),
        }),
        "workflow_runs",
        (i) => ({ id: i.id, headSha: i.head_sha, status: i.status, updatedAt: i.updated_at }),
      ),
    listCaches: (page) =>
      list<Cache>(
        `${repo}/actions/caches`,
        new URLSearchParams({ ref: "refs/heads/main", per_page: PER_PAGE, page: String(page) }),
        "actions_caches",
        (i) => ({ id: i.id, createdAt: i.created_at }),
      ),
    async deleteCache(id) {
      const r = await send("DELETE", `${repo}/actions/caches/${id}`);
      if (r.kind === "network") return r;
      if (r.status === 204) return { kind: "ok", value: "deleted" };
      if (r.status === 404) return { kind: "ok", value: "gone" };
      return refused(r);
    },
    fetchMain: async () => (await run("git", ["fetch", "--quiet", "origin", "main"], true, git)).status === 0,
    isAncestor: (ancestor, descendant) => isAncestor(ancestor, descendant, git),
    now: Date.now,
    sleep: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
    log: o.log ?? console.log,
  };
}
