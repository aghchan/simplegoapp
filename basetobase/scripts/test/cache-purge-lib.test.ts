import { describe, expect, it } from "vitest";
import {
  CHECK_EVERY_MS,
  check,
  CUT_MS,
  isoSeconds,
  isReady,
  isSha,
  LIST_CAP,
  PER_PAGE,
  PurgeFailure,
  readyAt,
  RETRY_WAITS_MS,
  retryWait,
  ROUNDS,
  runPurge,
  show,
  STATUSES,
  STOP_MS,
  TRIES,
  WAIT_MS,
  WINDOW_MS,
  type Answer,
  type Cache,
  type CheckResult,
  type ClassedRun,
  type Hints,
  type Page,
  type PurgeIO,
  type Run,
} from "../src/cache-purge-lib.ts";

const START = Date.parse("2026-12-04T12:00:00Z");
const MIN = 60_000;
// The window a check at START reads, in whole seconds.
const FROM_S = (START - WINDOW_MS) / 1000;
const SPAN_S = WINDOW_MS / 1000;

// M is the commit the purge runs for. CHILD descends from it and the clone already has it; LATER
// descends from it, but only the check's fetch brings it; STRANGER is never known.
const M = "4f7e2a1c9b0d3e5f60718293a4b5c6d7e8f90a1b";
const PARENT = "1a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d";
const CHILD = "9f8e7d6c5b4a39281706f5e4d3c2b1a098f7e6d5";
const LATER = "5d6e7f8091a2b3c4d5e6f708192a3b4c5d6e7f80";
const STRANGER = "0a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d";
const NO_HINTS: Hints = { retryAfter: null, rateRemaining: null, rateReset: null };
// The fake IO holds this as the real one holds GITHUB_TOKEN.
const TOKEN = "ghs_FakeToken0123456789abcdefABCDEF";

// A run as the fake holds it. `created` is the fake's own filter field, which the lib never sees;
// any other field reaches the lib as an API answer's would.
interface FakeRun extends Run {
  created: number;
  displayTitle?: string;
}

// A cache as the fake holds it. `key` reaches the lib as an API answer's would.
interface FakeCache extends Cache {
  key?: string;
}

// An answer, or one made from the fake clock at the moment of the call.
type Scripted<T> = T | ((now: number) => T);

interface Fake {
  io: PurgeIO;
  // The fake clock: it starts at START (or `at`), and each sleep moves it on.
  time: number;
  // Every call, in order, as [method, ...args].
  calls: unknown[][];
  sleeps: number[];
  logs: string[];
  // main's caches: each list reads them as they are, and a delete answered 204 removes one.
  caches: FakeCache[];
  // The lists of the caches answered to their last page so far.
  lists: number;
  // Deletes in flight now, and the most ever in flight at once.
  inFlight: number;
  maxInFlight: number;
  // Answers that replace the next calls of each method, in order.
  script: {
    listRuns: Scripted<Answer<Page<Run>>>[];
    listCaches: Scripted<Answer<Page<Cache>>>[];
    deleteCache: Scripted<Answer<"deleted" | "gone">>[];
    fetchMain: Scripted<boolean>[];
    isAncestor: Scripted<boolean>[];
  };
}

function fakeIO(
  o: {
    runs?: FakeRun[];
    // Descendants of M the clone already has.
    descendants?: string[];
    // Descendants of M that become known when fetchMain runs.
    learnOnFetch?: string[];
    fetchFails?: boolean;
    at?: number;
    // Changes a runs page before it is answered, as a list that shifts between reads.
    editPage?: (page: number, items: Run[]) => Run[];
    caches?: FakeCache[];
    // Runs when list n of the caches answers its last page, before the lib sees that page: what it
    // changes, the next list shows.
    afterList?: Record<number, (caches: FakeCache[]) => void>;
    // Runs before each page of the caches is read, with the number of the list it belongs to: what
    // it changes, that page shows.
    beforePage?: (list: number, page: number, caches: FakeCache[]) => void;
    // The next answers to the deletes of one id, ahead of the default (204 removes a held entry, and
    // one not held is 404, gone). These answers leave the caches as they are.
    deletes?: Record<string, Scripted<Answer<"deleted" | "gone">>[]>;
  } = {},
): Fake {
  const known = new Set(o.descendants ?? []);
  const f: Fake = {
    io: undefined as unknown as PurgeIO,
    time: o.at ?? START,
    calls: [],
    sleeps: [],
    logs: [],
    caches: [...(o.caches ?? [])],
    lists: 0,
    inFlight: 0,
    maxInFlight: 0,
    script: { listRuns: [], listCaches: [], deleteCache: [], fetchMain: [], isAncestor: [] },
  };
  function answer<T>(queue: Scripted<T>[], otherwise: () => T): T {
    if (queue.length === 0) return otherwise();
    const next = queue.shift() as Scripted<T>;
    return typeof next === "function" ? (next as (now: number) => T)(f.time) : next;
  }
  // Newest first, 100 to a page, as the runs list answers; nothing past page 10, as its cap.
  function runsPage(from: string, to: string, page: number): Answer<Page<Run>> {
    if (page > 10) return refused(422);
    const matching = (o.runs ?? [])
      .filter((r) => r.created >= Date.parse(from) && r.created <= Date.parse(to))
      .sort((a, b) => b.created - a.created);
    const items = matching.slice((page - 1) * 100, page * 100).map(({ created, ...rest }) => rest);
    return { kind: "ok", value: { totalCount: matching.length, items: o.editPage ? o.editPage(page, items) : items } };
  }
  // 100 to a page, read as the caches are at the call.
  function cachesPage(page: number): Answer<Page<Cache>> {
    o.beforePage?.(f.lists + 1, page, f.caches);
    const items = f.caches.slice((page - 1) * 100, page * 100).map((c) => ({ ...c }));
    const totalCount = f.caches.length;
    if (items.length < 100) {
      f.lists += 1;
      o.afterList?.[f.lists]?.(f.caches);
    }
    return { kind: "ok", value: { totalCount, items } };
  }
  function removeCache(id: string): Answer<"deleted" | "gone"> {
    const i = f.caches.findIndex((c) => String(c.id) === id);
    if (i === -1) return { kind: "ok", value: "gone" };
    f.caches.splice(i, 1);
    return { kind: "ok", value: "deleted" };
  }
  const io: PurgeIO & { token: string } = {
    token: TOKEN,
    listRuns: async (from, to, page) => {
      f.calls.push(["listRuns", from, to, page]);
      return answer(f.script.listRuns, () => runsPage(from, to, page));
    },
    listCaches: async (page) => {
      f.calls.push(["listCaches", page]);
      return answer(f.script.listCaches, () => cachesPage(page));
    },
    deleteCache: async (id) => {
      f.calls.push(["deleteCache", id]);
      f.inFlight += 1;
      f.maxInFlight = Math.max(f.maxInFlight, f.inFlight);
      // A turn of the event loop, so deletes sent together overlap here.
      await new Promise((resolve) => setImmediate(resolve));
      f.inFlight -= 1;
      return answer(f.script.deleteCache, () =>
        answer<Answer<"deleted" | "gone">>(o.deletes?.[id] ?? [], () => removeCache(id)),
      );
    },
    fetchMain: async () => {
      f.calls.push(["fetchMain"]);
      return answer(f.script.fetchMain, () => {
        if (o.fetchFails) return false;
        for (const sha of o.learnOnFetch ?? []) known.add(sha);
        return true;
      });
    },
    isAncestor: async (ancestor, descendant) => {
      f.calls.push(["isAncestor", ancestor, descendant]);
      return answer(f.script.isAncestor, () => ancestor === M && known.has(descendant));
    },
    now: () => {
      f.calls.push(["now"]);
      return f.time;
    },
    sleep: async (ms) => {
      f.calls.push(["sleep", ms]);
      f.sleeps.push(ms);
      f.time += ms;
    },
    log: (line) => {
      f.calls.push(["log", line]);
      f.logs.push(line);
    },
  };
  f.io = io;
  return f;
}

function run(id: unknown, headSha: unknown, status: unknown, over: Partial<FakeRun> = {}): FakeRun {
  return { id, headSha, status, updatedAt: isoSeconds(START - 60 * MIN), created: START - 120 * MIN, ...over };
}

// n runs created at distinct whole seconds, spread across the window.
function spread(n: number, make: (i: number, created: number) => FakeRun): FakeRun[] {
  return Array.from({ length: n }, (_, i) => make(i, (FROM_S + Math.floor((i * SPAN_S) / n)) * 1000));
}

function refused(status: number, hints: Partial<Hints> = {}): Answer<never> {
  return { kind: "status", status, hints: { ...NO_HINTS, ...hints } };
}

const NETWORK: Answer<never> = { kind: "network" };

function callsTo(f: Fake, method: string): unknown[][] {
  return f.calls.filter(([name]) => name === method);
}

function oldFileIds(r: CheckResult): Set<unknown> {
  return new Set(r.runs.filter((x) => x.oldFile).map((x) => x.id));
}

async function failureOf(p: Promise<unknown>): Promise<unknown> {
  try {
    await p;
  } catch (e) {
    return e;
  }
  throw new Error("expected a failure");
}

describe("constants", () => {
  it("hold the design's numbers", () => {
    expect(WINDOW_MS).toBe(36 * 24 * 60 * MIN);
    expect([WAIT_MS, CUT_MS, CHECK_EVERY_MS, STOP_MS]).toEqual([40 * MIN, 20 * MIN, 5 * MIN, 5 * 60 * MIN]);
    expect([LIST_CAP, PER_PAGE, TRIES, ROUNDS]).toEqual([1000, 100, 3, 3]);
    expect(RETRY_WAITS_MS).toEqual([60_000, 120_000]);
  });

  it("list every status of the REST description's workflow-run-status enum", () => {
    expect(STATUSES).toEqual([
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
    ]);
  });
});

describe("shape checks", () => {
  type Kind = Parameters<typeof show>[0];

  it("isSha takes 40 lowercase hex characters only", () => {
    for (const sha of [M, PARENT, CHILD, LATER, STRANGER]) expect(isSha(sha)).toBe(true);
    for (const v of [M.toUpperCase(), M.slice(0, 39), `${M}0`, `::error::${M.slice(9)}`, 7, null]) {
      expect(isSha(v)).toBe(false);
    }
  });

  const passes: [Kind, unknown, string][] = [
    ["id", 123, "123"],
    ["id", "456", "456"],
    ["sha", M, M],
    ["status", "completed", "completed"],
    ["status", "in_progress", "in_progress"],
    ["time", "2026-12-04T12:00:00Z", "2026-12-04T12:00:00Z"],
    ["time", "2026-12-04T12:00:00.000Z", "2026-12-04T12:00:00.000Z"],
    ["time", "2026-12-04T13:00:00+01:00", "2026-12-04T13:00:00+01:00"],
    ["count", 0, "0"],
    ["count", 1000, "1000"],
  ];
  it.each(passes)("shows %s %j as itself", (kind, v, text) => {
    expect(show(kind, v)).toBe(text);
  });

  const fails: [Kind, unknown][] = [
    ["id", -1],
    ["id", 1.5],
    ["id", ""],
    ["id", "12a"],
    ["id", "::error::x"],
    ["id", [12]],
    ["id", null],
    ["sha", M.toUpperCase()],
    ["sha", M.slice(0, 39)],
    ["sha", 7],
    ["status", "Completed"],
    ["status", "done"],
    ["status", null],
    ["time", "2026-12-04"],
    ["time", "yesterday"],
    ["time", "2026-13-40T00:00:00Z"],
    ["time", "2026-12-04T12:00:00Z\n::error::x"],
    ["time", START],
    ["count", -1],
    ["count", 1.5],
    ["count", Number.NaN],
    ["count", "5"],
  ];
  it.each(fails)("shows %s %j as (unexpected)", (kind, v) => {
    expect(show(kind, v)).toBe("(unexpected)");
  });

  it("isoSeconds writes UTC to the second", () => {
    expect(isoSeconds(Date.parse("2026-10-29T00:00:00.999Z"))).toBe("2026-10-29T00:00:00Z");
    expect(isoSeconds(START - WINDOW_MS)).toBe("2026-10-29T12:00:00Z");
  });
});

describe("readiness", () => {
  it("P1: with no runs, ready 40 minutes after the start, not a minute before", async () => {
    expect(readyAt([], START)).toBe(START + 40 * MIN);

    const early = fakeIO({ at: START + 39 * MIN });
    const r = await check(early.io, M, START);
    expect(r.at).toBe(START + 39 * MIN);
    expect(r.readyAt).toBe(START + 40 * MIN);
    expect(isReady(r)).toBe(false);
    // One clock reading, first: it is the window's end.
    expect(callsTo(early, "now")).toHaveLength(1);
    expect(early.calls[0]).toEqual(["now"]);
    expect(callsTo(early, "listRuns")).toEqual([["listRuns", "2026-10-29T12:00:00Z", "2026-12-04T12:39:00Z", 1]]);

    expect(isReady(await check(fakeIO({ at: START + 40 * MIN }).io, M, START))).toBe(true);
  });

  it.each(["in_progress", "queued", "waiting", "pending", "requested"])(
    "P2: an old-file run %s blocks the purge",
    async (status) => {
      expect(readyAt([{ ...run(1, PARENT, status), oldFile: true }], START)).toBeNull();
      const r = await check(fakeIO({ runs: [run(1, PARENT, status)], at: START + 5 * 60 * MIN }).io, M, START);
      expect(oldFileIds(r)).toEqual(new Set([1]));
      expect(r.readyAt).toBeNull();
      expect(isReady(r)).toBe(false);
    },
  );

  it("P3: a completed old-file run is ready 40 minutes after the later of its finish and the start", async () => {
    const runs = [run(1, PARENT, "completed", { updatedAt: isoSeconds(START + 10 * MIN) })];
    const early = await check(fakeIO({ runs, at: START + 49 * MIN }).io, M, START);
    expect(early.readyAt).toBe(START + 50 * MIN);
    expect(isReady(early)).toBe(false);
    expect(isReady(await check(fakeIO({ runs, at: START + 50 * MIN }).io, M, START))).toBe(true);

    // A finish before the start waits from the start.
    const before: ClassedRun = { ...run(1, PARENT, "completed"), oldFile: true };
    expect(readyAt([before], START)).toBe(START + 40 * MIN);
  });

  it("P4: runs on M and on its descendants are not old-file, whatever their status", async () => {
    const f = fakeIO({
      runs: [run(1, M, "in_progress"), run(2, CHILD, "in_progress", { created: START - 100 * MIN })],
      descendants: [CHILD],
    });
    const r = await check(f.io, M, START);
    expect(oldFileIds(r)).toEqual(new Set());
    expect(r.readyAt).toBe(START + 40 * MIN);
    // M itself needs no git call.
    expect(callsTo(f, "isAncestor")).toEqual([["isAncestor", M, CHILD]]);
  });

  it("P5: classes by ancestry after the fetch, and never hands git a head_sha that is not 40 lowercase hex", async () => {
    const bad = ["::error::x", CHILD.toUpperCase(), CHILD.slice(0, 39)];
    const f = fakeIO({
      runs: [
        run(1, STRANGER, "completed", { created: START - 50 * MIN }),
        ...bad.map((sha, i) => run(2 + i, sha, "completed", { created: START - (40 - i) * MIN })),
        run(5, LATER, "in_progress", { created: START - 10 * MIN }),
      ],
      descendants: [CHILD],
      learnOnFetch: [LATER],
    });
    const r = await check(f.io, M, START);
    expect(oldFileIds(r)).toEqual(new Set([1, 2, 3, 4]));
    expect(r.fetched).toBe(true);
    expect(f.logs).toEqual([]);
    expect(callsTo(f, "isAncestor")).toEqual([
      ["isAncestor", M, LATER],
      ["isAncestor", M, STRANGER],
    ]);
    for (const sha of bad) expect(f.calls.flat()).not.toContain(sha);

    // The list, then the fetch, then the classing.
    const order = f.calls.map(([name, , descendant]) => (name === "isAncestor" ? `isAncestor ${descendant}` : name));
    expect(order.lastIndexOf("listRuns")).toBeLessThan(order.indexOf("fetchMain"));
    expect(order.indexOf("fetchMain")).toBeLessThan(order.indexOf(`isAncestor ${LATER}`));
  });

  it("P6: a run on M's parent is old-file", async () => {
    const r = await check(fakeIO({ runs: [run(1, PARENT, "in_progress")], descendants: [CHILD] }).io, M, START);
    expect(oldFileIds(r)).toEqual(new Set([1]));
    expect(r.readyAt).toBeNull();
  });

  it("P7: a failed fetch is logged once, and the run only it would show stays old-file", async () => {
    const f = fakeIO({ runs: [run(1, LATER, "in_progress")], learnOnFetch: [LATER], fetchFails: true });
    const r = await check(f.io, M, START);
    expect(f.logs).toHaveLength(1);
    expect(f.logs[0]).toMatch(/fetch/);
    expect(r.fetched).toBe(false);
    expect(oldFileIds(r)).toEqual(new Set([1]));
    expect(r.readyAt).toBeNull();
  });

  it("an old-file run whose status is null prints as (unexpected) and blocks", async () => {
    expect(show("status", null)).toBe("(unexpected)");
    const r = await check(fakeIO({ runs: [run(1, PARENT, null)] }).io, M, START);
    expect(oldFileIds(r)).toEqual(new Set([1]));
    expect(r.readyAt).toBeNull();
  });

  it("an old-file run whose updated_at cannot be read blocks", async () => {
    for (const updatedAt of [null, "yesterday", "2026-12-04"]) {
      expect(readyAt([{ ...run(1, PARENT, "completed", { updatedAt }), oldFile: true }], START)).toBeNull();
    }
  });
});

describe("the window's list", () => {
  it("P8: splits 2,500 runs until each part holds at most 1,000, reads each run once, and decides as for the union", async () => {
    const mid = FROM_S + Math.floor(SPAN_S / 2);
    const runs = spread(2_499, (i, created) =>
      i % 10 === 0
        ? run(i + 1, CHILD, "in_progress", { created })
        : run(i + 1, PARENT, "completed", { created, updatedAt: isoSeconds(created + 10 * MIN) }),
    );
    // The newest old-file finish, which sets readyAt.
    runs[1_299] = { ...runs[1_299]!, updatedAt: isoSeconds(START + 15 * MIN) };
    // One run the fake lists on both sides of the first split.
    const twice = run(2_500, PARENT, "completed");
    runs.push({ ...twice, created: mid * 1000 }, { ...twice, created: (mid + 1) * 1000 });

    const f = fakeIO({ runs, descendants: [CHILD] });
    const r = await check(f.io, M, START);

    expect(r.parts.length).toBeGreaterThan(1);
    for (const part of r.parts) {
      expect(part.totalCount).toBeLessThanOrEqual(LIST_CAP);
      expect(part.read).toBe(part.totalCount);
    }
    // The parts cover the window, each starting the second after the one before ends.
    expect(r.parts[0]!.from).toBe(isoSeconds(START - WINDOW_MS));
    expect(r.parts.at(-1)!.to).toBe(isoSeconds(START));
    for (let i = 1; i < r.parts.length; i += 1) {
      expect(Date.parse(r.parts[i]!.from)).toBe(Date.parse(r.parts[i - 1]!.to) + 1000);
    }
    expect(r.parts.map((p) => p.to)).toContain(isoSeconds(mid * 1000));
    expect(r.parts.reduce((sum, p) => sum + p.totalCount, 0)).toBe(2_501);

    expect(r.runs).toHaveLength(2_500);
    expect(new Set(r.runs.map((x) => x.id)).size).toBe(2_500);
    expect(r.runs.filter((x) => x.id === 2_500)).toHaveLength(1);

    const union: ClassedRun[] = runs.slice(0, 2_500).map(({ id, headSha, status, updatedAt }) => ({
      id,
      headSha,
      status,
      updatedAt,
      oldFile: headSha !== CHILD,
    }));
    expect(r.readyAt).toBe(START + 55 * MIN);
    expect(r.readyAt).toBe(readyAt(union, START));
  });

  it("P8: fails when more than 1,000 runs were created in one second", async () => {
    const second = START - 24 * 60 * MIN;
    const runs = Array.from({ length: 1_001 }, (_, i) => run(i + 1, PARENT, "completed", { created: second }));
    const e = await failureOf(check(fakeIO({ runs }).io, M, START));
    expect(e).toBeInstanceOf(PurgeFailure);
    expect((e as Error).message).toContain(isoSeconds(second));
  });

  it("P9: fails when a part's runs read fall short of its total_count", async () => {
    const runs = Array.from({ length: 150 }, (_, i) => run(i + 1, PARENT, "completed", { created: START - (i + 1) * MIN }));
    expect((await check(fakeIO({ runs }).io, M, START)).runs).toHaveLength(150);

    const dropped = fakeIO({ runs, editPage: (page, items) => (page === 2 ? items.slice(1) : items) });
    expect(await failureOf(check(dropped.io, M, START))).toBeInstanceOf(PurgeFailure);

    // A page that shifted: page 2 repeats a run from page 1 in place of one it skips.
    let first: Run[] = [];
    const shifted = fakeIO({
      runs,
      editPage: (page, items) => {
        if (page === 1) first = items;
        return page === 2 ? [first[0]!, ...items.slice(1)] : items;
      },
    });
    expect(await failureOf(check(shifted.io, M, START))).toBeInstanceOf(PurgeFailure);
  });

  it("reads exactly 1,000 runs in pages 1-10 of one range, with no split", async () => {
    const f = fakeIO({ runs: spread(1_000, (i, created) => run(i + 1, PARENT, "completed", { created })) });
    const r = await check(f.io, M, START);
    const [from, to] = [isoSeconds(START - WINDOW_MS), isoSeconds(START)];
    expect(callsTo(f, "listRuns")).toEqual(Array.from({ length: 10 }, (_, i) => ["listRuns", from, to, i + 1]));
    expect(r.parts).toEqual([{ from, to, read: 1_000, totalCount: 1_000 }]);
    expect(r.runs).toHaveLength(1_000);
  });

  it("ends a part once its distinct ids reach its total_count, with no empty page after", async () => {
    const f = fakeIO({ runs: spread(200, (i, created) => run(i + 1, PARENT, "completed", { created })) });
    const r = await check(f.io, M, START);
    expect(callsTo(f, "listRuns").map(([, , , page]) => page)).toEqual([1, 2]);
    expect(r.parts).toEqual([{ from: isoSeconds(START - WINDOW_MS), to: isoSeconds(START), read: 200, totalCount: 200 }]);
  });

  it("never asks past page 10: a part of 1,000 whose tenth page repeats a run was cut", async () => {
    let ninth: Run[] = [];
    const f = fakeIO({
      runs: spread(1_000, (i, created) => run(i + 1, PARENT, "completed", { created })),
      editPage: (page, items) => {
        if (page === 9) ninth = items;
        return page === 10 ? [ninth[0]!, ...items.slice(1)] : items;
      },
    });
    expect(await failureOf(check(f.io, M, START))).toBeInstanceOf(PurgeFailure);
    expect(callsTo(f, "listRuns").map(([, , , page]) => page)).toEqual([1, 2, 3, 4, 5, 6, 7, 8, 9, 10]);
  });

  it("splits a window of 1,001 runs", async () => {
    const f = fakeIO({ runs: spread(1_001, (i, created) => run(i + 1, PARENT, "completed", { created })) });
    const r = await check(f.io, M, START);
    expect(r.parts).toHaveLength(2);
    expect(r.runs).toHaveLength(1_001);
    const ranges = new Set(callsTo(f, "listRuns").map(([, from, to]) => `${from}..${to}`));
    expect(ranges.size).toBe(3);
  });

  it("keeps two runs with no id in two parts: the second, an old-file run in progress, blocks", async () => {
    const runs = spread(1_001, (i, created) => run(i + 1, PARENT, "completed", { created }));
    // The older part is listed first, so its run with no id is read first.
    runs.push(
      run(undefined, PARENT, "completed", { created: (FROM_S + 10) * 1000 }),
      run(undefined, PARENT, "in_progress", { created: START - 10 * MIN }),
    );
    const r = await check(fakeIO({ runs }).io, M, START);
    expect(r.parts).toHaveLength(2);
    for (const part of r.parts) expect(part.read).toBe(part.totalCount);
    expect(r.runs).toHaveLength(1_003);
    expect(r.runs.filter((x) => x.id === undefined).map((x) => x.status)).toEqual(["completed", "in_progress"]);
    expect(r.readyAt).toBeNull();
  });
});

describe("retries", () => {
  const reset = (now: number, seconds: number) => String(now / 1000 + seconds);

  const retried: [string, Scripted<Answer<Page<Run>>>, number[]][] = [
    ["429 with no hints", refused(429), [60_000, 120_000]],
    ["403 with the limit spent, reset 30 s on", (now) => refused(403, { rateRemaining: "0", rateReset: reset(now, 30) }), [30_000, 30_000]],
    ['403 with retry-after "7"', refused(403, { retryAfter: "7" }), [7_000, 7_000]],
    ["500", refused(500), [60_000, 120_000]],
    ["a network failure", NETWORK, [60_000, 120_000]],
  ];

  it.each(retried)("P18: a list answered %s twice is tried again after each wait, then read", async (_, failure, waits) => {
    const f = fakeIO({ runs: [run(1, PARENT, "completed")] });
    f.script.listRuns.push(failure, failure);
    const r = await check(f.io, M, START);
    expect(f.sleeps).toEqual(waits);
    expect(callsTo(f, "listRuns")).toHaveLength(3);
    expect(r.runs.map((x) => x.id)).toEqual([1]);
  });

  it.each(retried)("P18: a list answered %s three times fails after exactly 3 calls", async (_, failure, waits) => {
    const f = fakeIO();
    f.script.listRuns.push(failure, failure, failure);
    expect(await failureOf(check(f.io, M, START))).toBeInstanceOf(PurgeFailure);
    expect(callsTo(f, "listRuns")).toHaveLength(3);
    expect(f.sleeps).toEqual(waits);
  });

  const final: [string, Answer<never>, string][] = [
    ["401", refused(401), "HTTP 401"],
    ["403 with no hints", refused(403), "HTTP 403"],
    ["422", refused(422), "HTTP 422"],
  ];
  it.each(final)("P19: a list answered %s fails after 1 call, with no wait", async (_, answer, text) => {
    const f = fakeIO();
    f.script.listRuns.push(answer);
    const e = await failureOf(check(f.io, M, START));
    expect(e).toBeInstanceOf(PurgeFailure);
    expect((e as Error).message).toContain(text);
    expect(callsTo(f, "listRuns")).toHaveLength(1);
    expect(f.sleeps).toEqual([]);
  });

  const waits: [string, Answer<unknown>, 1 | 2, number | null][] = [
    ["429 with no hints, try 1: 60 s", refused(429), 1, 60_000],
    ["429 with no hints, try 2: 120 s", refused(429), 2, 120_000],
    ["403 with the limit spent, reset 30 s on, try 1: 30 s", refused(403, { rateRemaining: "0", rateReset: reset(START, 30) }), 1, 30_000],
    ["403 with the limit spent, reset 30 s on, try 2: 30 s", refused(403, { rateRemaining: "0", rateReset: reset(START, 30) }), 2, 30_000],
    ['403 with retry-after "7", try 1: 7 s', refused(403, { retryAfter: "7" }), 1, 7_000],
    ['403 with retry-after "7", try 2: 7 s', refused(403, { retryAfter: "7" }), 2, 7_000],
    ["500, try 1: 60 s", refused(500), 1, 60_000],
    ["500, try 2: 120 s", refused(500), 2, 120_000],
    ["503, try 1: 60 s", refused(503), 1, 60_000],
    ["a network failure, try 1: 60 s", NETWORK, 1, 60_000],
    ["a network failure, try 2: 120 s", NETWORK, 2, 120_000],
    ["401: not again", refused(401), 1, null],
    ["403 with no hints: not again", refused(403), 1, null],
    ["403 with requests left: not again", refused(403, { rateRemaining: "1", rateReset: reset(START, 30) }), 1, null],
    ["422: not again", refused(422), 1, null],
    ["a reset 10 s past: 0", refused(403, { rateRemaining: "0", rateReset: reset(START, -10) }), 1, 0],
    ['retry-after "soon", try 1: 60 s', refused(403, { retryAfter: "soon" }), 1, 60_000],
    ['retry-after "soon", try 2: 120 s', refused(403, { retryAfter: "soon" }), 2, 120_000],
    ["a reset that is not whole seconds: 60 s", refused(403, { rateRemaining: "0", rateReset: "soon" }), 1, 60_000],
    ["retry-after before the reset: 7 s", refused(429, { retryAfter: "7", rateRemaining: "0", rateReset: reset(START, 30) }), 1, 7_000],
    ["429 with the limit spent, reset 30 s on: 30 s", refused(429, { rateRemaining: "0", rateReset: reset(START, 30) }), 1, 30_000],
    ["malformed: not again", { kind: "malformed" }, 1, null],
    ["ok: not again", { kind: "ok", value: 1 }, 1, null],
  ];
  it.each(waits)("retryWait: %s", (_, answer, failedTry, wait) => {
    expect(retryWait(answer, failedTry, START)).toBe(wait);
  });
});

describe("the purge driver", () => {
  // With no run holding it, the purge is ready at the check 40 minutes after the start: that time is
  // R, and the cut is 20 minutes before it.
  const R = START + WAIT_MS;
  const CUT = R - CUT_MS;
  // The sleeps between the first check and the one that is ready.
  const WAITS: number[] = Array(WAIT_MS / CHECK_EVERY_MS).fill(CHECK_EVERY_MS);
  const DELETED: Answer<"deleted"> = { kind: "ok", value: "deleted" };
  const PINNED = ["cache-purge: deleted ", "cache-purge: left from before the purge: "];

  function cache(id: unknown, createdAt: unknown, over: Partial<FakeCache> = {}): FakeCache {
    return { id, createdAt, ...over };
  }

  function purge(f: Fake, dryRun?: string): Promise<0 | 1> {
    return runPurge(f.io, { sha: M, dryRun });
  }

  function deleteIds(f: Fake): unknown[] {
    return callsTo(f, "deleteCache").map(([, id]) => id);
  }

  // The index in f.calls of the nth call (1-based) of a method.
  function nthCall(f: Fake, method: string, n: number): number {
    let seen = 0;
    return f.calls.findIndex(([name]) => name === method && (seen += 1) === n);
  }

  function linesWith(f: Fake, ...texts: string[]): string[] {
    return f.logs.filter((line) => texts.some((text) => line.includes(text)));
  }

  it("P10: an old-file run still in progress at 5 hours stops the purge with exit 1 and no cache call", async () => {
    const f = fakeIO({ runs: [run(41, PARENT, "in_progress")] });
    expect(await purge(f)).toBe(1);
    expect(f.time).toBe(START + STOP_MS);
    expect(f.sleeps).toEqual(Array(STOP_MS / CHECK_EVERY_MS).fill(300_000));
    expect(callsTo(f, "listRuns")).toHaveLength(STOP_MS / CHECK_EVERY_MS + 1);
    expect(callsTo(f, "listCaches")).toEqual([]);
    expect(callsTo(f, "deleteCache")).toEqual([]);
    // Each check names it, and so does the stop's list of the runs that block.
    const checks = f.logs.filter((line) => line.startsWith("check "));
    expect(checks).toHaveLength(STOP_MS / CHECK_EVERY_MS + 1);
    for (const line of checks) expect(line).toMatch(/: 41; blocked$/);
    expect(f.logs.at(-1)).toBe(`run 41: head_sha ${PARENT}, old-file, status in_progress, updated_at ${isoSeconds(START - 60 * MIN)}`);
    expect(linesWith(f, ...PINNED)).toEqual([]);
  });

  it("P10: the stop names an old-file run that finished within 40 minutes, or whose finish cannot be read, and no other", async () => {
    const f = fakeIO({
      runs: [
        run(42, PARENT, "completed", { updatedAt: isoSeconds(START + STOP_MS - 10 * MIN) }),
        run(43, STRANGER, "completed", { updatedAt: "yesterday" }),
        run(44, PARENT, "completed"),
        run(45, M, "in_progress"),
      ],
    });
    expect(await purge(f)).toBe(1);
    expect(f.time).toBe(START + STOP_MS);
    const stop = f.logs.findIndex((line) => line.startsWith("Not ready"));
    expect(f.logs.slice(stop + 1)).toEqual([
      `run 42: head_sha ${PARENT}, old-file, status completed, updated_at ${isoSeconds(START + STOP_MS - 10 * MIN)}`,
      `run 43: head_sha ${STRANGER}, old-file, status completed, updated_at (unexpected)`,
    ]);
    expect(callsTo(f, "listCaches")).toEqual([]);
  });

  const badShas: [string, string | undefined][] = [
    ["unset", undefined],
    ['"abc"', "abc"],
    ["40 uppercase hex", M.toUpperCase()],
    ["41 hex", `${M}0`],
  ];
  it.each(badShas)("P11: a sha %s exits 1 with no IO call but its log line", async (_, sha) => {
    const f = fakeIO({ caches: [cache(1, isoSeconds(CUT - MIN))] });
    expect(await runPurge(f.io, { sha, dryRun: undefined })).toBe(1);
    expect(f.logs).toHaveLength(1);
    expect(f.calls).toEqual([["log", f.logs[0]]]);
    if (sha !== undefined) expect(f.logs[0]).not.toContain(sha);
  });

  it.each(["true", "0"])("P11: a dry-run mode %j exits 1 with no IO call but its log line", async (dryRun) => {
    const f = fakeIO({ caches: [cache(1, isoSeconds(CUT - MIN))] });
    expect(await purge(f, dryRun)).toBe(1);
    expect(f.logs).toHaveLength(1);
    expect(f.calls).toEqual([["log", f.logs[0]]]);
  });

  it("P12: lists no cache before the check that is ready, at START + 40 min with no runs; an empty mode purges", async () => {
    const f = fakeIO({ caches: [cache(1, isoSeconds(CUT - MIN))] });
    expect(await purge(f, "")).toBe(0);
    const before = f.calls.slice(0, nthCall(f, "listCaches", 1));
    expect(before.filter(([name]) => name === "sleep")).toEqual(WAITS.map((ms) => ["sleep", ms]));
    const checks = before.filter(([name]) => name === "listRuns");
    expect(checks).toHaveLength(WAITS.length + 1);
    expect(checks.at(-1)).toEqual(["listRuns", isoSeconds(START - WINDOW_MS), isoSeconds(R), 1]);
    expect(before.filter(([name]) => name === "deleteCache")).toEqual([]);
    expect(deleteIds(f)).toEqual(["1"]);
    // The check before it named the time, and was not yet there.
    expect(f.logs.filter((line) => line.startsWith("check ")).slice(-2)).toEqual([
      `check at ${isoSeconds(R - CHECK_EVERY_MS)}: 0 runs read; old-file runs not completed: none; ready at ${isoSeconds(R)}`,
      `check at ${isoSeconds(R)}: 0 runs read; old-file runs not completed: none; ready at ${isoSeconds(R)}`,
    ]);
  });

  it("P12: the evidence comes once, after the check that is ready: M, the parts, every run, then R", async () => {
    const f = fakeIO({
      runs: [run(1, PARENT, "completed"), run(2, CHILD, "in_progress", { created: START - 100 * MIN })],
      descendants: [CHILD],
    });
    expect(await purge(f)).toBe(0);
    const evidence = f.logs.indexOf(`M ${M}`);
    expect(f.logs.slice(evidence - 1, evidence + 6)).toEqual([
      `check at ${isoSeconds(R)}: 2 runs read; old-file runs not completed: none; ready at ${isoSeconds(R)}`,
      `M ${M}`,
      `part ${isoSeconds(START - WINDOW_MS)}..${isoSeconds(R)}: 2 runs read, total_count 2`,
      `run 2: head_sha ${CHILD}, not old-file, status in_progress, updated_at ${isoSeconds(START - 60 * MIN)}`,
      `run 1: head_sha ${PARENT}, old-file, status completed, updated_at ${isoSeconds(START - 60 * MIN)}`,
      `R ${isoSeconds(R)}`,
      `cut ${isoSeconds(CUT)}`,
    ]);
    expect(f.logs.filter((line) => line.startsWith("M "))).toHaveLength(1);
  });

  it("P13: deletes every entry at or before the cut, on every page, one call at a time, and keeps the rest", async () => {
    // 250 entries over three pages, their times shuffled across the pages: minutes -124..125 from
    // the cut, each once.
    const caches = Array.from({ length: 250 }, (_, i) => cache(1_000 + i, isoSeconds(CUT + (((i * 37) % 250) - 124) * MIN)));
    const due = caches.filter((c) => Date.parse(c.createdAt as string) <= CUT);
    const kept = caches.filter((c) => Date.parse(c.createdAt as string) > CUT);
    expect([due.length, kept.length]).toEqual([125, 125]);
    const before = caches.find((c) => c.createdAt === isoSeconds(CUT - MIN))!;
    const after = caches.find((c) => c.createdAt === isoSeconds(CUT + MIN))!;

    const f = fakeIO({ caches });
    expect(await purge(f)).toBe(0);
    expect(new Set(deleteIds(f))).toEqual(new Set(due.map((c) => String(c.id))));
    expect(deleteIds(f)).toHaveLength(125);
    expect(deleteIds(f)).toContain(String(before.id));
    expect(deleteIds(f)).not.toContain(String(after.id));
    expect(f.caches.map((c) => c.id)).toEqual(kept.map((c) => c.id));
    expect(f.maxInFlight).toBe(1);

    // Round 1 reads pages 1-3 before its first delete; the second list reads what is left.
    expect(callsTo(f, "listCaches").map(([, page]) => page)).toEqual([1, 2, 3, 1, 2]);
    expect(nthCall(f, "listCaches", 3)).toBeLessThan(nthCall(f, "deleteCache", 1));
    expect(nthCall(f, "deleteCache", 125)).toBeLessThan(nthCall(f, "listCaches", 4));

    expect(f.logs).toContain(`cache ${before.id}, created_at ${isoSeconds(CUT - MIN)}: deleted`);
    expect(f.logs.slice(-2)).toEqual(["cache-purge: deleted 125", "cache-purge: left from before the purge: 0"]);
    // Only the two pinned lines carry the pinned prefixes; no per-delete line does.
    expect(linesWith(f, ...PINNED)).toHaveLength(2);
  });

  it("an entry created at the cut, written with milliseconds, is deleted, and its line shows that time", async () => {
    const atCut = `${isoSeconds(CUT).slice(0, -1)}.000Z`;
    const f = fakeIO({ caches: [cache(11, atCut)] });
    expect(await purge(f)).toBe(0);
    expect(deleteIds(f)).toEqual(["11"]);
    expect(linesWith(f, "cache 11,")).toEqual([`cache 11, created_at ${atCut}: deleted`]);
  });

  it("P14: a delete answered 404 counts as gone, and the run exits 0", async () => {
    // Another purge deletes the entry between this one's list and its delete.
    const f = fakeIO({
      caches: [cache(12, isoSeconds(CUT - MIN))],
      afterList: { 1: (held) => void held.splice(0, 1) },
    });
    expect(await purge(f)).toBe(0);
    expect(deleteIds(f)).toEqual(["12"]);
    expect(f.logs).toContain(`cache 12, created_at ${isoSeconds(CUT - MIN)}: already gone`);
    expect(f.logs.slice(-2)).toEqual(["cache-purge: deleted 0", "cache-purge: left from before the purge: 0"]);
  });

  it("P15: an entry the first list missed is deleted in round 2, and the run exits 0", async () => {
    const x = cache(14, isoSeconds(CUT - 30 * MIN));
    const f = fakeIO({
      caches: [cache(13, isoSeconds(CUT - MIN))],
      afterList: { 1: (held) => void held.push(x) },
    });
    expect(await purge(f)).toBe(0);
    expect(deleteIds(f)).toEqual(["13", "14"]);
    expect(nthCall(f, "listCaches", 2)).toBeLessThan(nthCall(f, "deleteCache", 2));
    expect(callsTo(f, "listCaches")).toHaveLength(3);
    expect(f.logs.slice(-2)).toEqual(["cache-purge: deleted 2", "cache-purge: left from before the purge: 0"]);
  });

  it("P15: an entry still listed after three rounds of 204s is left after a fourth list, and the run exits 1", async () => {
    const f = fakeIO({ caches: [cache(15, isoSeconds(CUT - MIN))], deletes: { "15": [DELETED, DELETED, DELETED] } });
    expect(await purge(f)).toBe(1);
    expect(callsTo(f, "listCaches")).toHaveLength(ROUNDS + 1);
    expect(deleteIds(f)).toEqual(["15", "15", "15"]);
    expect(nthCall(f, "deleteCache", 3)).toBeLessThan(nthCall(f, "listCaches", 4));
    expect(f.logs.slice(-2)).toEqual(["cache-purge: deleted 3", "cache-purge: left from before the purge: 1"]);
  });

  // The caches list is newest-accessed first, so main's CI restoring an entry moves it to the front.
  const toFront = (held: FakeCache[], i: number) => void held.unshift(...held.splice(i, 1));
  // 150 entries after the cut, then X from before it: two pages, X on the second.
  const afterCut = () => Array.from({ length: 150 }, (_, i) => cache(3_000 + i, isoSeconds(CUT + (i + 1) * MIN)));
  const X = 3_150;
  const x = () => cache(X, isoSeconds(CUT - MIN));

  it("a list that read short when X moved to its front between pages cannot end the purge: the next list deletes X", async () => {
    const f = fakeIO({
      caches: [...afterCut(), x()],
      beforePage: (list, page, held) => {
        if (list === 1 && page === 2) toFront(held, held.length - 1);
      },
    });
    expect(await purge(f)).toBe(0);
    expect(deleteIds(f)).toEqual([String(X)]);
    expect(f.caches.map((c) => c.id)).not.toContain(X);
    expect(f.caches).toHaveLength(150);
    expect(f.lists).toBe(3);
    expect(f.logs.find((line) => line.startsWith("list 1:"))).toMatch(/read short/);
    expect(f.logs.slice(-2)).toEqual(["cache-purge: deleted 1", "cache-purge: left from before the purge: 0"]);
  });

  it("a purge whose every list reads short exits 1 after the fourth list, with neither pinned line", async () => {
    const f = fakeIO({
      caches: [...afterCut(), x()],
      // The same reorder in every list: the last entry moves to the front between pages 1 and 2.
      beforePage: (_list, page, held) => {
        if (page === 2) toFront(held, held.length - 1);
      },
    });
    expect(await purge(f)).toBe(1);
    expect(f.lists).toBe(ROUNDS + 1);
    expect(callsTo(f, "listCaches")).toHaveLength(2 * (ROUNDS + 1));
    // List 2 reads X on its first page, so its round deletes X; every list still reads short.
    expect(deleteIds(f)).toEqual([String(X)]);
    expect(f.logs.filter((line) => /^list [0-9]+:/.test(line))).toHaveLength(ROUNDS + 1);
    for (const line of f.logs.filter((l) => /^list [0-9]+:/.test(l))) expect(line).toMatch(/read short/);
    expect(linesWith(f, ...PINNED)).toEqual([]);
    expect(f.logs.at(-1)).toMatch(/read short/);
  });

  it("a complete list over two pages with nothing at or before the cut ends the purge, and the run exits 0", async () => {
    // An entry whose id is not digits counts once, as read.
    const f = fakeIO({ caches: [...afterCut(), cache("77x", isoSeconds(CUT + MIN))] });
    expect(await purge(f)).toBe(0);
    expect(f.lists).toBe(1);
    expect(callsTo(f, "listCaches").map(([, page]) => page)).toEqual([1, 2]);
    expect(deleteIds(f)).toEqual([]);
    expect(f.logs.slice(-2)).toEqual(["cache-purge: deleted 0", "cache-purge: left from before the purge: 0"]);
  });

  it("P16: an entry created after the cut, between a list and its deletes, is kept, and the run exits 0", async () => {
    const rebuilt = cache(17, isoSeconds(CUT + 5 * MIN));
    const f = fakeIO({
      caches: [cache(16, isoSeconds(CUT - MIN))],
      afterList: { 1: (held) => void held.push(rebuilt) },
    });
    expect(await purge(f)).toBe(0);
    expect(deleteIds(f)).toEqual(["16"]);
    expect(f.caches).toEqual([rebuilt]);
    expect(callsTo(f, "listCaches")).toHaveLength(2);
    expect(f.logs.slice(-2)).toEqual(["cache-purge: deleted 1", "cache-purge: left from before the purge: 0"]);
  });

  const leaks = ["injected", "::error::bad", TOKEN];

  it("P17: a dry run prints no run title, no field that fails its check, and not the token", async () => {
    const bad = "::error::bad";
    const f = fakeIO({
      runs: [
        run(1, PARENT, "completed", { displayTitle: "::error::injected" }),
        run(bad, bad, bad, { updatedAt: bad, displayTitle: "::error::injected", created: START - 90 * MIN }),
      ],
      caches: [cache(21, isoSeconds(CUT - MIN), { key: "::error::injected" })],
    });
    expect(await purge(f, "1")).toBe(0);
    expect(linesWith(f, ...leaks)).toEqual([]);
    expect(f.logs).toContain("run (unexpected): head_sha (unexpected), old-file, status (unexpected), updated_at (unexpected)");
    expect(f.logs).toContain(
      `check at ${isoSeconds(START)}: 2 runs read; old-file runs not completed: (unexpected); blocked`,
    );
  });

  it("P17: a purge prints no cache key, and deletes an entry whose created_at fails its check", async () => {
    const f = fakeIO({
      caches: [
        cache(22, "::error::bad", { key: "::error::injected" }),
        cache(23, isoSeconds(CUT - MIN), { key: "::error::injected" }),
        cache(24, isoSeconds(CUT + MIN), { key: "::error::injected" }),
      ],
    });
    expect(await purge(f)).toBe(0);
    expect(linesWith(f, ...leaks)).toEqual([]);
    expect(deleteIds(f)).toEqual(["22", "23"]);
    expect(f.logs).toContain("cache 22, created_at (unexpected): deleted");
    expect(f.logs.slice(-2)).toEqual(["cache-purge: deleted 2", "cache-purge: left from before the purge: 0"]);
  });

  it("never sends an id that is not digits to deleteCache, and counts it as left when at or before the cut", async () => {
    const f = fakeIO({
      caches: [
        cache("77x", isoSeconds(CUT - MIN)),
        cache([9876], isoSeconds(CUT + MIN)),
        cache(26, isoSeconds(CUT - MIN)),
      ],
    });
    expect(await purge(f)).toBe(1);
    expect(deleteIds(f)).toEqual(["26"]);
    expect(callsTo(f, "listCaches")).toHaveLength(ROUNDS + 1);
    expect(linesWith(f, "77x", "9876")).toEqual([]);
    expect(f.logs.filter((line) => line.startsWith("cache (unexpected),"))).toHaveLength(ROUNDS);
    expect(f.logs.slice(-2)).toEqual(["cache-purge: deleted 1", "cache-purge: left from before the purge: 1"]);
  });

  it("P18: a delete answered 500 three times waits 60 s, then 120 s, and is left for the next round", async () => {
    const f = fakeIO({
      caches: [cache(31, isoSeconds(CUT - MIN))],
      deletes: { "31": [refused(500), refused(500), refused(500)] },
    });
    expect(await purge(f)).toBe(0);
    expect(f.sleeps).toEqual([...WAITS, 60_000, 120_000]);
    expect(deleteIds(f)).toEqual(["31", "31", "31", "31"]);
    expect(nthCall(f, "listCaches", 2)).toBeLessThan(nthCall(f, "deleteCache", 4));
    expect(f.logs).toContain(`cache 31, created_at ${isoSeconds(CUT - MIN)}: left: HTTP 500`);
    expect(f.caches).toEqual([]);
    expect(f.logs.slice(-2)).toEqual(["cache-purge: deleted 1", "cache-purge: left from before the purge: 0"]);
  });

  const once: [string, Answer<never>, string][] = [
    ["401", refused(401), "HTTP 401"],
    ["403 with no hints", refused(403), "HTTP 403"],
    ["422", refused(422), "HTTP 422"],
  ];
  it.each(once)("P19: a delete answered %s is tried once and left for the next round", async (_, answer, text) => {
    const f = fakeIO({ caches: [cache(32, isoSeconds(CUT - MIN))], deletes: { "32": [answer] } });
    expect(await purge(f)).toBe(0);
    expect(f.sleeps).toEqual(WAITS);
    expect(deleteIds(f)).toEqual(["32", "32"]);
    expect(nthCall(f, "listCaches", 2)).toBeLessThan(nthCall(f, "deleteCache", 2));
    expect(f.logs).toContain(`cache 32, created_at ${isoSeconds(CUT - MIN)}: left: ${text}`);
    expect(f.logs.slice(-2)).toEqual(["cache-purge: deleted 1", "cache-purge: left from before the purge: 0"]);
  });

  it("P18: a cache list that fails three times exits 1 and deletes nothing more", async () => {
    const f: Fake = fakeIO({
      caches: [cache(33, isoSeconds(CUT - MIN))],
      afterList: {
        1: (held) => {
          held.push(cache(34, isoSeconds(CUT - 2 * MIN)));
          f.script.listCaches.push(refused(500), refused(500), refused(500));
        },
      },
    });
    expect(await purge(f)).toBe(1);
    expect(deleteIds(f)).toEqual(["33"]);
    expect(callsTo(f, "listCaches")).toHaveLength(4);
    expect(f.sleeps).toEqual([...WAITS, 60_000, 120_000]);
    expect(f.logs.at(-1)).toContain("HTTP 500");
    expect(linesWith(f, ...PINNED)).toEqual([]);
  });

  it("P20: a dry run whose check names a ready time reads once, lists every page of caches, and deletes nothing", async () => {
    const caches = Array.from({ length: 150 }, (_, i) => cache(2_000 + i, isoSeconds(CUT - (i + 1) * MIN)));
    const f = fakeIO({ runs: [run(1, PARENT, "completed")], caches });
    expect(await purge(f, "1")).toBe(0);
    expect(f.sleeps).toEqual([]);
    expect(callsTo(f, "listRuns")).toHaveLength(1);
    expect(callsTo(f, "deleteCache")).toEqual([]);
    expect(callsTo(f, "listCaches").map(([, page]) => page)).toEqual([1, 2]);
    expect(f.logs).toEqual([
      `M ${M}`,
      `part ${isoSeconds(START - WINDOW_MS)}..${isoSeconds(START)}: 1 runs read, total_count 1`,
      `run 1: head_sha ${PARENT}, old-file, status completed, updated_at ${isoSeconds(START - 60 * MIN)}`,
      `check at ${isoSeconds(START)}: 1 runs read; old-file runs not completed: none; ready at ${isoSeconds(R)}`,
      "dry run: 150 caches read on main, total_count 150; none deleted",
    ]);
  });

  it("P20: a dry run whose check is blocked reads once, lists the caches, and deletes nothing", async () => {
    const f = fakeIO({ runs: [run(1, PARENT, "in_progress")], caches: [cache(41, isoSeconds(CUT - MIN))] });
    expect(await purge(f, "1")).toBe(0);
    expect(f.sleeps).toEqual([]);
    expect(callsTo(f, "deleteCache")).toEqual([]);
    expect(callsTo(f, "listCaches")).toEqual([["listCaches", 1]]);
    expect(f.logs).toContain(`run 1: head_sha ${PARENT}, old-file, status in_progress, updated_at ${isoSeconds(START - 60 * MIN)}`);
    expect(f.logs.slice(-2)).toEqual([
      `check at ${isoSeconds(START)}: 1 runs read; old-file runs not completed: 1; blocked`,
      "dry run: 1 caches read on main, total_count 1; none deleted",
    ]);
  });

  const failedReads: [string, (f: Fake) => void, Parameters<typeof fakeIO>[0]][] = [
    ["listCaches answers 401", (f) => f.script.listCaches.push(refused(401)), {}],
    ["listRuns answers 401", (f) => f.script.listRuns.push(refused(401)), {}],
    ["fetchMain fails", () => {}, { fetchFails: true }],
  ];
  it.each(failedReads)("P20: a dry run where %s exits 1, with no sleep and no delete", async (_, script, o) => {
    const f = fakeIO({ ...o, runs: [run(1, PARENT, "completed")], caches: [cache(42, isoSeconds(CUT - MIN))] });
    script(f);
    expect(await purge(f, "1")).toBe(1);
    expect(f.sleeps).toEqual([]);
    expect(callsTo(f, "deleteCache")).toEqual([]);
  });
});
