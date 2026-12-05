// The cache purge's decisions (basetobase-cache-purge): wait until no agent run of an older workflow
// file can still save a cache, then delete main's caches from before then. Side effects come in
// through PurgeIO, so the tests drive the real sequence; scripts/src/cache-purge-io.ts wires GitHub's
// REST API and git to it.

// A run created before the window has completed and cannot run again: GitHub cancels a run at 35
// days, and a re-run must start within 30 days of the first.
export const WINDOW_MS = 36 * 24 * 60 * 60_000;
// Dispatch's 30-minute agent timeout, plus 10 minutes for its alarm to land late.
export const WAIT_MS = 40 * 60_000;
// The cut is R minus this: 20 minutes on each side of the wait absorb skew between the runner's
// clock and GitHub's.
export const CUT_MS = 20 * 60_000;
export const CHECK_EVERY_MS = 5 * 60_000;
export const STOP_MS = 5 * 60 * 60_000;
// The runs list serves at most this many results for one filter.
export const LIST_CAP = 1000;
export const PER_PAGE = 100;
export const TRIES = 3;
export const RETRY_WAITS_MS: readonly [number, number] = [60_000, 120_000];
export const ROUNDS = 3;
// The REST description's workflow-run-status enum: the only list of statuses it gives, since a run's
// own `status` is a bare nullable string.
export const STATUSES: readonly string[] = [
  "completed",
  "action_required",
  "cancelled",
  "failure",
  "neutral",
  "skipped",
  "stale",
  "success",
  "timed_out",
  "in_progress",
  "queued",
  "requested",
  "waiting",
  "pending",
];

// A refused call's retry-after, x-ratelimit-remaining and x-ratelimit-reset headers, raw.
export interface Hints {
  retryAfter: string | null;
  rateRemaining: string | null;
  rateReset: string | null;
}

// `status` is an HTTP status the call does not expect; `malformed`, an expected one whose body could
// not be read.
export type Answer<T> =
  | { kind: "ok"; value: T }
  | { kind: "status"; status: number; hints: Hints }
  | { kind: "network" }
  | { kind: "malformed" };

// Raw API data: a field reaches a log line, git or a URL only after its shape check.
export interface Run {
  id: unknown;
  headSha: unknown;
  status: unknown;
  updatedAt: unknown;
}

export interface Cache {
  id: unknown;
  createdAt: unknown;
}

export interface Page<T> {
  totalCount: number;
  items: T[];
}

export interface PurgeIO {
  // The agent workflow's runs on main created from..to, both UTC to the second.
  listRuns(from: string, to: string, page: number): Promise<Answer<Page<Run>>>;
  // main's caches.
  listCaches(page: number): Promise<Answer<Page<Cache>>>;
  // 204 is deleted, 404 gone.
  deleteCache(id: string): Promise<Answer<"deleted" | "gone">>;
  // True when `git fetch origin main` exits 0.
  fetchMain(): Promise<boolean>;
  // `git merge-base --is-ancestor`: false for a commit the clone does not have.
  isAncestor(ancestor: string, descendant: string): Promise<boolean>;
  now(): number;
  sleep(ms: number): Promise<void>;
  log(line: string): void;
}

// Ends the program with exit 1. Its message carries program text and shown values, never an API body.
export class PurgeFailure extends Error {}

export function isSha(v: unknown): v is string {
  return typeof v === "string" && /^[0-9a-f]{40}$/.test(v);
}

const TIME = /^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?(Z|[+-][0-9]{2}:[0-9]{2})$/;

function isTime(v: unknown): v is string {
  return typeof v === "string" && TIME.test(v) && !Number.isNaN(Date.parse(v));
}

const CHECKS = {
  id: (v: unknown) => (typeof v === "number" || typeof v === "string") && /^[0-9]+$/.test(String(v)),
  sha: isSha,
  status: (v: unknown) => typeof v === "string" && STATUSES.includes(v),
  time: isTime,
  count: (v: unknown) => typeof v === "number" && Number.isInteger(v) && v >= 0,
};

// A value as text once it passes its shape check. The runner reads workflow commands on stdout, so
// nothing a workflow or the API chose is printed as it came.
export function show(kind: "id" | "sha" | "status" | "time" | "count", v: unknown): string {
  return CHECKS[kind](v) ? String(v) : "(unexpected)";
}

export function isoSeconds(ms: number): string {
  return `${new Date(Math.floor(ms / 1000) * 1000).toISOString().slice(0, 19)}Z`;
}

const WHOLE = /^[0-9]+$/;

// How long to wait before trying a call again after its try `failedTry` answered `answer`, by
// GitHub's rate-limit guidance; null means not again. A header that is not whole seconds falls back
// to the fixed waits, and a reset already past waits 0.
export function retryWait(answer: Answer<unknown>, failedTry: 1 | 2, now: number): number | null {
  if (answer.kind === "ok" || answer.kind === "malformed") return null;
  if (answer.kind === "status") {
    const { status, hints } = answer;
    const limited = status === 403 && (hints.rateRemaining === "0" || hints.retryAfter !== null);
    if (status !== 429 && !(status >= 500 && status <= 599) && !limited) return null;
    if (hints.retryAfter !== null && WHOLE.test(hints.retryAfter)) return Number(hints.retryAfter) * 1000;
    if (hints.rateRemaining === "0" && hints.rateReset !== null && WHOLE.test(hints.rateReset)) {
      return Math.max(0, Number(hints.rateReset) * 1000 - now);
    }
  }
  return failedTry === 1 ? RETRY_WAITS_MS[0] : RETRY_WAITS_MS[1];
}

// Every REST call goes through here.
async function withRetries<T>(io: PurgeIO, call: () => Promise<Answer<T>>): Promise<Answer<T>> {
  for (let tried = 1; ; tried += 1) {
    const answer = await call();
    if (answer.kind === "ok" || tried >= TRIES) return answer;
    const wait = retryWait(answer, tried as 1 | 2, io.now());
    if (wait === null) return answer;
    await io.sleep(wait);
  }
}

function failure(answer: Exclude<Answer<unknown>, { kind: "ok" }>): string {
  if (answer.kind === "status") return `HTTP ${show("count", answer.status)}`;
  return answer.kind === "network" ? "a network failure" : "an answer it could not read";
}

// Old-file: the run's commit is neither M nor a descendant of it, so the run took a workflow file
// from before M.
export interface ClassedRun extends Run {
  oldFile: boolean;
}

// One range of the window as read: the distinct runs read, and the largest total_count its pages
// reported.
export interface Part {
  from: string;
  to: string;
  read: number;
  totalCount: number;
}

export interface CheckResult {
  // The check's one clock reading: the window's end, the time compared with readyAt, and R when ready.
  at: number;
  parts: Part[];
  runs: ClassedRun[];
  fetched: boolean;
  readyAt: number | null;
}

// 40 minutes after the later of the start and the newest old-file finish. Null while an old-file run
// is not completed, or its finish cannot be read, since then nothing starts the 40 minutes.
export function readyAt(runs: ClassedRun[], start: number): number | null {
  let latest = start;
  for (const run of runs) {
    if (!run.oldFile) continue;
    if (run.status !== "completed" || !isTime(run.updatedAt)) return null;
    latest = Math.max(latest, Date.parse(run.updatedAt));
  }
  return latest + WAIT_MS;
}

export function isReady(r: CheckResult): boolean {
  return r.readyAt !== null && r.at >= r.readyAt;
}

// Lists every agent run on main created in the window, then fetches main, then classes each run
// against M. A failed fetch leaves the commits it would bring unknown, so it can only block.
export async function check(io: PurgeIO, m: string, start: number): Promise<CheckResult> {
  // One clock reading per check. Old-file runs were all created before the start, so a later reading
  // would add none.
  const at = io.now();
  const parts: Part[] = [];
  const listed: Listed = { runs: [], ids: new Set() };
  await listRange(io, Math.floor((start - WINDOW_MS) / 1000), Math.floor(at / 1000), parts, listed);
  const fetched = await io.fetchMain();
  if (!fetched) io.log("git fetch origin main failed; runs are classed against the commits this clone has.");
  const runs: ClassedRun[] = [];
  for (const { id, headSha, status, updatedAt } of listed.runs) {
    // A head_sha reaches git's argv only after its shape check.
    const oldFile = !isSha(headSha) || (headSha !== m && !(await io.isAncestor(m, headSha)));
    runs.push({ id, headSha, status, updatedAt, oldFile });
  }
  return { at, parts, runs, fetched, readyAt: readyAt(runs, start) };
}

// The runs read across the parts. Two answers are one run only when their id passes its check and
// matches: a run whose id fails it is kept each time it is read, so it never hides another run.
interface Listed {
  runs: Run[];
  ids: Set<unknown>;
}

// Lists the runs created from..to, in whole seconds, both inclusive, into `listed`. The list serves
// at most LIST_CAP results, so a range whose first page reports more is split in halves.
async function listRange(
  io: PurgeIO,
  from: number,
  to: number,
  parts: Part[],
  listed: Listed,
): Promise<void> {
  const range = { from: isoSeconds(from * 1000), to: isoSeconds(to * 1000) };
  // Distinct ids, so a page that shifted and repeats one run in place of another reads short.
  const ids = new Set<unknown>();
  let totalCount = 0;
  for (let page = 1; ; page += 1) {
    const answer = await withRetries(io, () => io.listRuns(range.from, range.to, page));
    if (answer.kind !== "ok") {
      throw new PurgeFailure(
        `Listing the agent runs created ${range.from}..${range.to}, page ${page}, failed: ${failure(answer)}.`,
      );
    }
    const { value } = answer;
    if (page === 1 && value.totalCount > LIST_CAP) {
      if (from === to) {
        throw new PurgeFailure(
          `More than ${LIST_CAP} agent runs (${show("count", value.totalCount)}) were created in the one ` +
            `second ${range.from}, which cannot be split.`,
        );
      }
      const mid = from + Math.floor((to - from) / 2);
      await listRange(io, from, mid, parts, listed);
      await listRange(io, mid + 1, to, parts, listed);
      return;
    }
    totalCount = Math.max(totalCount, value.totalCount);
    for (const run of value.items) {
      ids.add(run.id);
      if (!CHECKS.id(run.id)) {
        listed.runs.push(run);
      } else if (!listed.ids.has(run.id)) {
        listed.ids.add(run.id);
        listed.runs.push(run);
      }
    }
    // Page LIST_CAP / PER_PAGE is the last the list serves: a part still short there was cut.
    if (value.items.length < PER_PAGE || ids.size >= totalCount || page * PER_PAGE >= LIST_CAP) break;
  }
  if (ids.size < totalCount) {
    throw new PurgeFailure(
      `The agent runs list for ${range.from}..${range.to} was cut: ${show("count", ids.size)} runs read ` +
        `of the ${show("count", totalCount)} it reported.`,
    );
  }
  parts.push({ ...range, read: ids.size, totalCount });
}

// The program: refuse what it cannot read, then wait for readiness and purge, or in a dry run read
// once and delete nothing. Every outcome is the exit code.
export async function runPurge(
  io: PurgeIO,
  env: { sha: string | undefined; dryRun: string | undefined },
): Promise<0 | 1> {
  const { sha, dryRun } = env;
  if (!isSha(sha)) {
    io.log("PURGE_SHA is not 40 lowercase hex characters; nothing was read or deleted.");
    return 1;
  }
  // A mode the program cannot read must not fall through to a real purge.
  if (dryRun !== undefined && dryRun !== "" && dryRun !== "1") {
    io.log("PURGE_DRY_RUN is set, but neither empty nor 1; nothing was read or deleted.");
    return 1;
  }
  try {
    return dryRun === "1" ? await dryRunOnce(io, sha) : await waitAndPurge(io, sha);
  } catch (e) {
    if (!(e instanceof PurgeFailure)) throw e;
    io.log(e.message);
    return 1;
  }
}

async function waitAndPurge(io: PurgeIO, m: string): Promise<0 | 1> {
  const start = io.now();
  for (;;) {
    const r = await check(io, m, start);
    io.log(checkLine(r));
    if (isReady(r)) {
      logEvidence(io, m, r);
      io.log(`R ${show("time", isoSeconds(r.at))}`);
      return purge(io, r.at - CUT_MS);
    }
    if (r.at - start >= STOP_MS) {
      const blocking = r.runs.filter((run) => blocks(run, r.at));
      io.log(`Not ready ${STOP_MS / 3_600_000} hours after the start. The runs that block:`);
      for (const run of blocking) io.log(runLine(run));
      return 1;
    }
    await io.sleep(CHECK_EVERY_MS);
  }
}

// A dry run's one check is at its start, so it is never ready; its verdict names the ready time, or
// says blocked. It exists to show the reads work, so a failed fetch fails it.
async function dryRunOnce(io: PurgeIO, m: string): Promise<0 | 1> {
  const r = await check(io, m, io.now());
  logEvidence(io, m, r);
  io.log(checkLine(r));
  const caches = await listAllCaches(io);
  io.log(
    `dry run: ${show("count", caches.items.length)} caches read on main, ` +
      `total_count ${show("count", caches.totalCount)}; none deleted`,
  );
  return r.fetched ? 0 : 1;
}

// An old-file run blocks while it is not completed, or until 40 minutes after its finish; a finish
// that cannot be read blocks, as in readyAt.
function blocks(run: ClassedRun, at: number): boolean {
  if (!run.oldFile) return false;
  if (run.status !== "completed" || !isTime(run.updatedAt)) return true;
  return Date.parse(run.updatedAt) + WAIT_MS > at;
}

function checkLine(r: CheckResult): string {
  const open = r.runs.filter((run) => run.oldFile && run.status !== "completed").map((run) => show("id", run.id));
  const verdict = r.readyAt === null ? "blocked" : `ready at ${show("time", isoSeconds(r.readyAt))}`;
  return (
    `check at ${show("time", isoSeconds(r.at))}: ${show("count", r.runs.length)} runs read; ` +
    `old-file runs not completed: ${open.join(", ") || "none"}; ${verdict}`
  );
}

// M, each part of the window, then every run.
function logEvidence(io: PurgeIO, m: string, r: CheckResult): void {
  io.log(`M ${show("sha", m)}`);
  for (const p of r.parts) {
    io.log(
      `part ${show("time", p.from)}..${show("time", p.to)}: ${show("count", p.read)} runs read, ` +
        `total_count ${show("count", p.totalCount)}`,
    );
  }
  for (const run of r.runs) io.log(runLine(run));
}

function runLine(run: ClassedRun): string {
  return (
    `run ${show("id", run.id)}: head_sha ${show("sha", run.headSha)}, ` +
    `${run.oldFile ? "old-file" : "not old-file"}, status ${show("status", run.status)}, ` +
    `updated_at ${show("time", run.updatedAt)}`
  );
}

// An entry that cannot be shown to postdate the cut may be an old-file run's save.
function beforeCut(c: Cache, cut: number): boolean {
  return !isTime(c.createdAt) || Date.parse(c.createdAt) <= cut;
}

// Rounds: each lists every page, then deletes what it listed from at or before the cut. After the
// last round's deletes, one more list decides. A list that read short may have missed an entry, so
// it cannot end the purge, and the list that decides must not be short.
async function purge(io: PurgeIO, cut: number): Promise<0 | 1> {
  io.log(`cut ${show("time", isoSeconds(cut))}`);
  let deleted = 0;
  for (let list = 1; ; list += 1) {
    const caches = await listAllCaches(io);
    const due = caches.items.filter((c) => beforeCut(c, cut));
    const short = caches.read < caches.totalCount;
    io.log(
      `list ${list}: ${show("count", caches.items.length)} caches read, total_count ` +
        `${show("count", caches.totalCount)}, ${show("count", due.length)} at or before the cut` +
        (short ? `; read short, ${show("count", caches.read)} distinct` : ""),
    );
    if (short && list > ROUNDS) {
      throw new PurgeFailure(
        `The last list of main's caches read short: ${show("count", caches.read)} distinct entries read ` +
          `of the ${show("count", caches.totalCount)} it reported.`,
      );
    }
    if ((due.length === 0 && !short) || list > ROUNDS) {
      io.log(`cache-purge: deleted ${show("count", deleted)}`);
      io.log(`cache-purge: left from before the purge: ${show("count", due.length)}`);
      return due.length === 0 ? 0 : 1;
    }
    for (const c of due) {
      if (await deleteOne(io, c)) deleted += 1;
    }
  }
}

// True only for a delete answered 204. A failure is logged and the entry left for the next list.
async function deleteOne(io: PurgeIO, c: Cache): Promise<boolean> {
  const entry = `cache ${show("id", c.id)}, created_at ${show("time", c.createdAt)}`;
  // An id reaches a URL path only after its shape check.
  if (!CHECKS.id(c.id)) {
    io.log(`${entry}: left, since its id is not digits`);
    return false;
  }
  const answer = await withRetries(io, () => io.deleteCache(String(c.id)));
  if (answer.kind !== "ok") {
    io.log(`${entry}: left: ${failure(answer)}`);
    return false;
  }
  io.log(`${entry}: ${answer.value === "deleted" ? "deleted" : "already gone"}`);
  return answer.value === "deleted";
}

// One list of main's caches. `read` counts its distinct entries: an id that passes its check once
// however often it was read, and an entry whose id fails it once per read.
interface CacheList extends Page<Cache> {
  read: number;
}

// main's caches, every page, until one holds fewer than PER_PAGE; totalCount is the largest any page
// reported. The list is newest-accessed first, so an entry restored between two page reads moves to
// a page already read: the list repeats one entry in place of the one it misses, and its distinct
// entries read short of that totalCount.
async function listAllCaches(io: PurgeIO): Promise<CacheList> {
  const items: Cache[] = [];
  // Keyed as text, so 7 and "7" count once and a repeat cannot pass for another entry.
  const ids = new Set<string>();
  let unchecked = 0;
  let totalCount = 0;
  for (let page = 1; ; page += 1) {
    const answer = await withRetries(io, () => io.listCaches(page));
    if (answer.kind !== "ok") {
      throw new PurgeFailure(`Listing main's caches, page ${page}, failed: ${failure(answer)}.`);
    }
    for (const c of answer.value.items) {
      if (CHECKS.id(c.id)) ids.add(String(c.id));
      else unchecked += 1;
    }
    items.push(...answer.value.items);
    totalCount = Math.max(totalCount, answer.value.totalCount);
    if (answer.value.items.length < PER_PAGE) return { totalCount, items, read: ids.size + unchecked };
  }
}
