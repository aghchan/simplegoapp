import { execFileSync } from "node:child_process";
import { chmodSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer, type IncomingHttpHeaders, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { createPurgeIO } from "../src/cache-purge-io.ts";
import { runPurge } from "../src/cache-purge-lib.ts";

const TOKEN = "ghp_secrettoken0123456789";
const RUNS_PATH = "/repos/o/r/actions/workflows/basetobase-agent.yml/runs";
const CACHES_PATH = "/repos/o/r/actions/caches";

interface Recorded {
  method: string;
  path: string;
  query: URLSearchParams;
  headers: IncomingHttpHeaders;
}
interface Reply {
  status: number;
  body?: unknown;
  headers?: Record<string, string>;
  // Promise a body, send half of it, then drop the socket.
  cut?: boolean;
  // A body sent as is, not JSON-encoded.
  raw?: string;
}

let server: Server;
let apiUrl = "";
let requests: Recorded[] = [];
// Each test sets what the server answers; the default is an empty list for each path.
let reply: (r: Recorded) => Reply = () => ({ status: 404 });

beforeAll(async () => {
  server = createServer((req, res) => {
    const url = new URL(req.url ?? "/", "http://127.0.0.1");
    const rec: Recorded = {
      method: req.method ?? "",
      path: decodeURIComponent(url.pathname),
      query: url.searchParams,
      headers: req.headers,
    };
    requests.push(rec);
    const r = reply(rec);
    if (r.cut) {
      res.writeHead(200, { "content-type": "application/json", "content-length": "500" });
      res.write('{"total_count": 1, "actions_caches": [');
      setTimeout(() => res.socket?.destroy(), 20);
      return;
    }
    res.writeHead(r.status, { "content-type": "application/json", ...r.headers });
    res.end(r.raw ?? (r.body === undefined ? "" : JSON.stringify(r.body)));
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  apiUrl = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});

afterAll(async () => {
  await new Promise<void>((resolve) => server.close(() => resolve()));
});

afterEach(() => {
  requests = [];
  reply = () => ({ status: 404 });
  vi.unstubAllEnvs();
});

// A real origin and a clone of it: origin holds P, then M on main, and branch `other` from P with D.
const roots: string[] = [];
afterAll(() => {
  for (const r of roots) rmSync(r, { recursive: true, force: true });
});
const git = (cwd: string, ...args: string[]) =>
  execFileSync("git", ["-c", "user.name=t", "-c", "user.email=t@t", ...args], { cwd, encoding: "utf8" }).trim();

function makeRepos() {
  const root = mkdtempSync(join(tmpdir(), "b2b-purge-io-"));
  roots.push(root);
  const origin = join(root, "origin");
  const clone = join(root, "clone");
  execFileSync("git", ["init", "--quiet", "-b", "main", origin]);
  const commit = (name: string) => {
    writeFileSync(join(origin, name), name);
    git(origin, "add", name);
    git(origin, "commit", "--quiet", "-m", name);
    return git(origin, "rev-parse", "HEAD");
  };
  const p = commit("p");
  git(origin, "checkout", "--quiet", "-b", "other");
  const d = commit("d");
  git(origin, "checkout", "--quiet", "main");
  const m = commit("m");
  execFileSync("git", ["clone", "--quiet", origin, clone]);
  return { origin, clone, p, d, m, commitOnMain: () => commit("c") };
}

const seen = (i: number): Recorded => {
  const r = requests[i];
  if (!r) throw new Error(`no request ${i}`);
  return r;
};

const io = (dir: string, extra: { apiUrl?: string; log?: (l: string) => void } = {}) =>
  createPurgeIO({ apiUrl, repository: "o/r", token: TOKEN, dir, ...extra });

describe("listRuns", () => {
  it("IO1: sends the documented request and maps only the used fields", async () => {
    reply = () => ({
      status: 200,
      body: {
        total_count: 1,
        workflow_runs: [
          { id: 7, head_sha: "a".repeat(40), status: "completed", updated_at: "2026-12-01T00:00:00Z", display_title: "::error::x" },
        ],
      },
    });
    const a = await io(tmpdir()).listRuns("2026-10-29T00:00:00Z", "2026-12-04T12:00:00Z", 2);
    expect(requests).toHaveLength(1);
    const req = seen(0);
    expect(req.method).toBe("GET");
    expect(req.path).toBe(RUNS_PATH);
    expect(Object.fromEntries(req.query)).toEqual({
      branch: "main",
      created: "2026-10-29T00:00:00Z..2026-12-04T12:00:00Z",
      per_page: "100",
      page: "2",
    });
    expect(req.headers.authorization).toBe(`Bearer ${TOKEN}`);
    expect(req.headers.accept).toBe("application/vnd.github+json");
    expect(req.headers["x-github-api-version"]).toBe("2022-11-28");
    expect(a).toEqual({
      kind: "ok",
      value: {
        totalCount: 1,
        items: [{ id: 7, headSha: "a".repeat(40), status: "completed", updatedAt: "2026-12-01T00:00:00Z" }],
      },
    });
    expect(JSON.stringify(a)).not.toContain("display_title");
    expect(JSON.stringify(a)).not.toContain("::error::");
  });

  it("IO2: a count without its array is malformed, a count of 0 without one is an empty page", async () => {
    reply = () => ({ status: 200, body: { total_count: 3 } });
    expect(await io(tmpdir()).listRuns("a", "b", 1)).toEqual({ kind: "malformed" });
    expect(await io(tmpdir()).listCaches(1)).toEqual({ kind: "malformed" });
    reply = () => ({ status: 200, body: { total_count: 0 } });
    expect(await io(tmpdir()).listRuns("a", "b", 1)).toEqual({ kind: "ok", value: { totalCount: 0, items: [] } });
    expect(await io(tmpdir()).listCaches(1)).toEqual({ kind: "ok", value: { totalCount: 0, items: [] } });
  });

  it("IO2: a bad total_count or an unreadable body is malformed", async () => {
    for (const body of [{ total_count: -1, workflow_runs: [] }, { total_count: 1.5, workflow_runs: [] }, { total_count: "1", workflow_runs: [] }, {}]) {
      reply = () => ({ status: 200, body });
      expect(await io(tmpdir()).listRuns("a", "b", 1)).toEqual({ kind: "malformed" });
    }
    reply = () => ({ status: 200 });
    expect(await io(tmpdir()).listRuns("a", "b", 1)).toEqual({ kind: "malformed" });
  });

  it("a complete 200 that is not JSON is malformed", async () => {
    reply = () => ({ status: 200, raw: "not json {" });
    expect(await io(tmpdir()).listCaches(1)).toEqual({ kind: "malformed" });
  });

  it("a 200 cut off mid-body is a network failure, so it is retried", async () => {
    reply = () => ({ status: 200, cut: true });
    expect(await io(tmpdir()).listCaches(1)).toEqual({ kind: "network" });
    expect(await io(tmpdir()).listRuns("a", "b", 1)).toEqual({ kind: "network" });
  });
});

describe("listCaches", () => {
  it("IO3: asks for main's caches and maps id and created_at", async () => {
    reply = () => ({
      status: 200,
      body: { total_count: 1, actions_caches: [{ id: 5, created_at: "2026-12-01T00:00:00Z", key: "secret-key" }] },
    });
    const a = await io(tmpdir()).listCaches(1);
    expect(seen(0).path).toBe(CACHES_PATH);
    expect(Object.fromEntries(seen(0).query)).toEqual({ ref: "refs/heads/main", per_page: "100", page: "1" });
    expect(a).toEqual({ kind: "ok", value: { totalCount: 1, items: [{ id: 5, createdAt: "2026-12-01T00:00:00Z" }] } });
    expect(JSON.stringify(a)).not.toContain("secret-key");
  });
});

describe("deleteCache", () => {
  it("IO4: 204 is deleted, 404 gone, anything else a status", async () => {
    const statuses: Array<[number, unknown]> = [
      [204, { kind: "ok", value: "deleted" }],
      [404, { kind: "ok", value: "gone" }],
      [500, { kind: "status", status: 500, hints: { retryAfter: null, rateRemaining: null, rateReset: null } }],
    ];
    for (const [status, want] of statuses) {
      requests = [];
      reply = () => ({ status });
      expect(await io(tmpdir()).deleteCache("42")).toEqual(want);
      expect(seen(0).method).toBe("DELETE");
      expect(seen(0).path).toBe("/repos/o/r/actions/caches/42");
      expect(seen(0).headers.authorization).toBe(`Bearer ${TOKEN}`);
    }
  });

  it("IO5: a refusal carries its rate-limit hints raw", async () => {
    reply = () => ({
      status: 403,
      body: { message: "rate limited" },
      headers: { "retry-after": "7", "x-ratelimit-remaining": "0", "x-ratelimit-reset": "1700000000" },
    });
    const hints = { retryAfter: "7", rateRemaining: "0", rateReset: "1700000000" };
    expect(await io(tmpdir()).listCaches(1)).toEqual({ kind: "status", status: 403, hints });
    expect(await io(tmpdir()).deleteCache("1")).toEqual({ kind: "status", status: 403, hints });
  });
});

describe("git", () => {
  it("IO6: isAncestor sees a commit only after fetchMain", async () => {
    const r = makeRepos();
    const c = r.commitOnMain();
    const pio = io(r.clone);
    expect(await pio.isAncestor(r.m, c)).toBe(false);
    expect(await pio.fetchMain()).toBe(true);
    expect(await pio.isAncestor(r.m, c)).toBe(true);
    expect(await pio.isAncestor(r.m, r.d)).toBe(false);
  });

  it("fetchMain is false when the fetch fails", async () => {
    const root = mkdtempSync(join(tmpdir(), "b2b-purge-io-"));
    roots.push(root);
    expect(await io(root).fetchMain()).toBe(false);
  });

  it("IO8: git runs with only PATH, HOME and GIT_TERMINAL_PROMPT", async () => {
    const r = makeRepos();
    const root = mkdtempSync(join(tmpdir(), "b2b-purge-shim-"));
    roots.push(root);
    const realGit = execFileSync("which", ["git"], { encoding: "utf8" }).trim();
    const record = join(root, "env.jsonl");
    writeFileSync(
      join(root, "git"),
      `#!${process.execPath}\n` +
        `const fs = require("node:fs");\n` +
        `fs.appendFileSync(${JSON.stringify(record)}, JSON.stringify(Object.keys(process.env).sort()) + "\\n");\n` +
        `const res = require("node:child_process").spawnSync(${JSON.stringify(realGit)}, process.argv.slice(2), { stdio: "inherit" });\n` +
        `process.exit(res.status ?? 1);\n`,
    );
    chmodSync(join(root, "git"), 0o755);
    vi.stubEnv("GITHUB_TOKEN", TOKEN);
    vi.stubEnv("PATH", `${root}:${process.env.PATH}`);
    const pio = io(r.clone);
    expect(await pio.fetchMain()).toBe(true);
    expect(await pio.isAncestor(r.p, r.m)).toBe(true);
    const lines = readFileSync(record, "utf8").trim().split("\n");
    expect(lines).toHaveLength(2);
    for (const line of lines) expect(JSON.parse(line)).toEqual(["GIT_TERMINAL_PROMPT", "HOME", "PATH"]);
  });
});

describe("through runPurge", () => {
  it("IO7: a dry run reads both lists and nothing leaks the token", async () => {
    const r = makeRepos();
    reply = (q) =>
      q.path === RUNS_PATH
        ? { status: 200, body: { total_count: 0 } }
        : { status: 200, body: { total_count: 1, actions_caches: [{ id: 9, created_at: "2026-12-01T00:00:00Z" }] } };
    const lines: string[] = [];
    const pio = io(r.clone, { log: (l) => lines.push(l) });
    const code = await runPurge(pio, { sha: r.m, dryRun: "1" });
    expect(code).toBe(0);
    expect(lines.some((l) => l.startsWith("dry run: 1 caches read on main"))).toBe(true);
    expect(requests.map((q) => q.method)).not.toContain("DELETE");
    expect(requests.map((q) => q.path)).toEqual([RUNS_PATH, CACHES_PATH]);
    for (const l of lines) expect(l).not.toContain(TOKEN);
  });

  it("IO7: a closed port is a network answer, with no token in it", async () => {
    const closed = createServer();
    await new Promise<void>((resolve) => closed.listen(0, "127.0.0.1", resolve));
    const port = (closed.address() as AddressInfo).port;
    await new Promise<void>((resolve) => closed.close(() => resolve()));
    const lines: string[] = [];
    const a = await io(tmpdir(), { apiUrl: `http://127.0.0.1:${port}`, log: (l) => lines.push(l) }).listRuns("a", "b", 1);
    expect(a).toEqual({ kind: "network" });
    expect(JSON.stringify(a)).not.toContain(TOKEN);
    expect(lines).toEqual([]);
  });
});
