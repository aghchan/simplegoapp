import { execFileSync } from "node:child_process";
import { EventEmitter } from "node:events";
import { chmodSync, existsSync } from "node:fs";
import { mkdir, mkdtemp, readFile, realpath, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AgentBrief, AgentEvent } from "../../shared/src/types.ts";
import { createBatcher } from "../src/batcher.ts";
import { createDispatchClient, DispatchError } from "../src/client.ts";
import type { DispatchClient } from "../src/client.ts";
import { shownPath, planFindings } from "../src/plan-rules.ts";
import type { Finding } from "../src/plan-rules.ts";
import { buildPrompt } from "../src/prompt.ts";
import { runAgent } from "../src/run.ts";

const fixtures = new URL("./fixtures/", import.meta.url);
const fakeClaude = new URL("fake-claude.mjs", fixtures).pathname;
const brief: AgentBrief = {
  role: "mainline",
  name: "Mainline",
  model: "sonnet",
  prefix: "FUN",
  goal: "orders: add cancel endpoint",
  prNumber: 58,
  baseSha: "base58",
  headSha: "head58",
};

let root: string;
let workDir: string;
let repoDir: string;
let templatesDir: string;
let errors: string[];

beforeEach(async () => {
  root = await mkdtemp(join(tmpdir(), "b2b-run-"));
  workDir = join(root, "work");
  repoDir = join(root, "repo");
  templatesDir = join(root, "templates");
  await mkdir(repoDir);
  await mkdir(join(templatesDir, ".basetobase", "patrol"), { recursive: true });
  await writeFile(join(templatesDir, ".basetobase", "patrol", "mainline.md"), "MAINLINE ROLE\n");
  await writeFile(join(templatesDir, ".basetobase", "patrol", "granite-chief.md"), "GRANITE CHIEF ROLE\n");
  await writeFile(join(templatesDir, ".basetobase", "patrol", "_verdict.md"), "VERDICT RULES\n");
  errors = [];
  vi.spyOn(console, "error").mockImplementation((line: string) => void errors.push(line));
  vi.stubEnv("FAKE_VERDICT_DIR", workDir);
});

afterEach(async () => {
  vi.unstubAllEnvs();
  vi.restoreAllMocks();
  await rm(root, { recursive: true, force: true });
});

function recorder(over: Partial<DispatchClient> = {}) {
  const c = {
    order: [] as string[],
    events: [] as AgentEvent[][],
    verdicts: [] as unknown[],
    failures: [] as string[],
    transcripts: [] as string[],
  };
  const client: DispatchClient = {
    brief: async () => brief,
    events: async (batch) => void (c.order.push("events"), c.events.push(batch)),
    verdict: async (v) => void (c.order.push("verdict"), c.verdicts.push(v)),
    failure: async (reason) => void (c.order.push("failure"), c.failures.push(reason)),
    transcript: async (path) =>
      void (c.order.push("transcript"), c.transcripts.push(await readFile(path, "utf8"))),
    ...over,
  };
  return { c, client };
}

type RunOptions = Parameters<typeof runAgent>[0];
type Verdict =
  | "valid"
  | "hazards"
  | "none"
  | "broken"
  | "extra"
  | "long"
  | "otherprefix"
  | "badid"
  | "nullhazard";

function start(
  verdict: Verdict,
  env: Record<string, string> = {},
  client = recorder().client,
  extra: Partial<RunOptions> = {},
) {
  vi.stubEnv("FAKE_VERDICT", verdict);
  for (const [name, value] of Object.entries(env)) vi.stubEnv(name, value);
  return runAgent({
    client,
    claudeBin: process.execPath,
    claudeArgs: [fakeClaude],
    repoDir,
    templatesDir,
    workDir,
    retryDelaysMs: [1, 1],
    ...extra,
  });
}

async function run(
  verdict: Verdict,
  env: Record<string, string> = {},
  over: Partial<DispatchClient> = {},
  extra: Partial<RunOptions> = {},
) {
  const r = recorder(over);
  const code = await start(verdict, env, r.client, extra);
  return { ...r, code };
}

// Rejects with `error` for the first `failures` calls, then resolves to `result`.
function flaky<R>(failures: number, error: Error, result: R) {
  const calls = { count: 0 };
  const fn = async (..._args: unknown[]) => {
    if (calls.count++ < failures) throw error;
    return result;
  };
  return { calls, fn };
}

const unavailable = (what: string) => new DispatchError(`${what} → 503`, 503);
// Dispatch's 410 names the agent's status there, which the job's exit follows.
const gone = (what: string, agent?: string) => {
  const answer = JSON.stringify({ error: "no longer wanted", agent });
  return new DispatchError(`${what} → 410: ${answer}`, 410, agent);
};
const unwantedLine = (what: string, agent?: string) =>
  `Dispatch has this agent as ${agent ?? "unknown"} and no longer wants reports: ${gone(what, agent).message}`;
const never = () => new Promise<never>(() => {});
const quickBatches = {
  batcher: (send: (b: AgentEvent[]) => Promise<void>) => createBatcher(send, { intervalMs: 5 }),
};

async function until(check: () => boolean): Promise<void> {
  const giveUpAt = Date.now() + 4000;
  while (!check()) {
    if (Date.now() > giveUpAt) throw new Error("condition not met within 4000 ms");
    await new Promise((resolve) => setTimeout(resolve, 5));
  }
}

function alive(pid: number): boolean {
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
}


const IDENTITY = [
  "-c", "user.name=Plan Check",
  "-c", "user.email=plan-check@example.invalid",
  "-c", "commit.gpgsign=false",
  "-c", "init.defaultBranch=main",
];
const GIT_TEST_ENV = { ...process.env, GIT_CONFIG_GLOBAL: "/dev/null", GIT_CONFIG_NOSYSTEM: "1" };
const git = (dir: string, ...args: string[]) =>
  execFileSync("git", [...IDENTITY, "-C", dir, ...args], { encoding: "utf8", env: GIT_TEST_ENV });

const SPEC = "docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md";
const CODE = "pkg/auth/auth.go";
const PLAN = "docs/superpowers/plans/2026-12-03-sign-in.md";
const T = (spec: string) =>
  ["# Sign-in Implementation Plan", "", "> **For agentic workers:** steps", "", "**Goal:** g", "",
   "**Architecture:** a", "", "**Tech Stack:** Go", "", spec, "", "## Global Constraints", ""].join("\n");
const GOOD_PLAN = T(`**Spec:** \`${SPEC}\` §2 (Delivery: "§2 Connector")`);
const BAD_PLAN = T(`**Spec:** \`${SPEC}\` §1 (Delivery: "§2 Connector")`);
const DESIGN_GOAL = `Connector and sign-in §2\n\nDesign: ${SPEC} §2`;
const FIXES_GOAL = "Fix sign-in\n\nFixes: pkg/auth/auth_test.go";

let repoCount = 0;

// A repository whose base commits CODE; the head edits it and adds `plan`.
async function planRepo(plan?: { path: string; text: string }) {
  const dir = join(root, `plan-repo-${repoCount++}`);
  await mkdir(join(dir, "pkg", "auth"), { recursive: true });
  git(dir, "init", "-q");
  await writeFile(join(dir, CODE), "a\n");
  git(dir, "add", "-A");
  git(dir, "commit", "-q", "-m", "base");
  const baseSha = git(dir, "rev-parse", "HEAD").trim();
  await writeFile(join(dir, CODE), "b\n");
  if (plan) {
    await mkdir(dirname(join(dir, plan.path)), { recursive: true });
    await writeFile(join(dir, plan.path), plan.text);
  }
  git(dir, "add", "-A");
  git(dir, "commit", "-q", "-m", "head");
  return { dir, baseSha, headSha: git(dir, "rev-parse", "HEAD").trim() };
}

const graniteBrief = (r: { baseSha: string; headSha: string }, goal: string): AgentBrief => ({
  role: "granite-chief",
  name: "Granite Chief",
  model: "sonnet",
  prefix: "GOAL",
  goal,
  prNumber: 26,
  baseSha: r.baseSha,
  headSha: r.headSha,
});

const realGit = () => execFileSync("sh", ["-c", "command -v git"], { encoding: "utf8" }).trim();

// A fake git that records each subcommand and runs the real one.
async function loggingGit(dir: string) {
  const calls = join(dir, "git-calls");
  await writeFile(calls, "");
  const script = join(dir, "logging-git");
  await writeFile(script, `#!/bin/sh
for a in "$@"; do
  case "$a" in diff|ls-tree|cat-file|show) echo "$a" >> '${calls}'; break ;; esac
done
exec '${realGit()}' "$@"
`);
  chmodSync(script, 0o755);
  return {
    git: script,
    calls: async () => (await readFile(calls, "utf8")).split("\n").filter((l) => l !== ""),
  };
}

// One Granite Chief run on `r`; the stdout lines are returned beside the recorder.
async function planRun(
  r: { dir: string; baseSha: string; headSha: string },
  goal: string,
  planCheck: RunOptions["planCheck"] = {},
  env: Record<string, string> = {},
  verdict: Verdict = "valid",
  over: Partial<DispatchClient> = {},
) {
  const logs: string[] = [];
  vi.spyOn(console, "log").mockImplementation((line: string) => void logs.push(line));
  const o = recorder({ brief: async () => graniteBrief(r, goal), ...over });
  const code = await start(verdict, env, o.client, { repoDir: r.dir, planCheck });
  return { ...o, code, logs, plans: logs.filter((l) => l.startsWith("plan check:")) };
}

const readPid = async (file: string) => Number(await readFile(file, "utf8"));
const streamText = () => readFile(new URL("stream.jsonl", fixtures), "utf8");

describe("runAgent", () => {
  describe("the plan check", () => {
    it.each([
      ["a code-only PR", undefined, FIXES_GOAL],
      ["a conforming plan", { path: PLAN, text: GOOD_PLAN }, DESIGN_GOAL],
    ])("passes %s, logs 0 findings and runs claude after it", async (_name, plan, goal) => {
      const r = await planRepo(plan);
      const logging = await loggingGit(r.dir);
      const o = await planRun(r, goal, { git: logging.git });
      expect(o.code).toBe(0);
      expect(o.c.verdicts[0]).toEqual({
        role: "granite-chief",
        headSha: r.headSha,
        status: "clear",
        hazards: [],
        summary: "Works.",
      });
      expect(o.plans).toEqual(["plan check: 0 findings"]);
      expect(o.c.events.flat().filter((e) => e.text.startsWith("plan check:"))).toEqual([]);
      expect(await logging.calls()).toContain("diff");
      const first = (prefix: string) => o.logs.findIndex((l) => l.startsWith(prefix));
      expect(first("plan check:")).toBeGreaterThanOrEqual(0);
      expect(first("plan check:")).toBeLessThan(first("claude: "));
    });

    it("fails the job without starting claude when the directory is not a repository", async () => {
      const pidFile = join(root, "pid");
      const o = await planRun(
        { dir: repoDir, baseSha: "base58", headSha: "head58" },
        FIXES_GOAL,
        {},
        { FAKE_PID_FILE: pidFile },
      );
      expect(o.code).toBe(1);
      expect(o.c.failures[0]).toMatch(/^plan check failed: git diff exited [1-9]\d*$/);
      expect(existsSync(pidFile)).toBe(false);
    });

    it("stops at a cancel: claude never starts and nothing more is sent", async () => {
      const r = await planRepo({ path: PLAN, text: GOOD_PLAN });
      const started = join(root, "started");
      const release = join(root, "release");
      const exits = join(root, "exits");
      const pidFile = join(root, "pid");
      const script = join(root, "slow-git");
      await writeFile(script, `#!/bin/sh
sub=""
for a in "$@"; do
  case "$a" in diff|ls-tree|cat-file|show) sub="$a"; break ;; esac
done
touch '${started}'
while [ ! -e '${release}' ]; do sleep 0.05; done
'${realGit()}' "$@"
rc=$?
echo "$sub" >> '${exits}'
exit $rc
`);
      chmodSync(script, 0o755);
      let sawFindings = false;
      const signals = new EventEmitter();
      const o = recorder({ brief: async () => graniteBrief(r, DESIGN_GOAL) });
      vi.stubEnv("FAKE_PID_FILE", pidFile);
      const running = start("valid", {}, o.client, {
        repoDir: r.dir,
        signals,
        planCheck: {
          git: script,
          findings: (...args) => {
            sawFindings = true;
            return planFindings(...args);
          },
        },
      });
      await until(() => existsSync(started));
      signals.emit("SIGTERM");
      expect(await running).toBe(1);
      expect(o.c.failures).toEqual(["job cancelled"]);
      await writeFile(release, "");
      const giveUpAt = Date.now() + 5000;
      const exited = async () =>
        (await readFile(exits, "utf8").catch(() => "")).split("\n").includes("show");
      while (!((await exited()) && sawFindings) && Date.now() < giveUpAt) {
        await new Promise((resolve) => setTimeout(resolve, 20));
      }
      expect(await exited()).toBe(true);
      expect(sawFindings).toBe(true);
      await new Promise((resolve) => setTimeout(resolve, 1000));
      expect(existsSync(pidFile)).toBe(false);
      expect(o.c.events.flat()).toEqual([]);
      expect(existsSync(join(workDir, "verdict.json"))).toBe(false);
    }, 15000);

    it.each(["docs/superpowers/plans/a\nb.md", "docs/superpowers/plans/##[error title=x].md"])(
      "keeps a hostile path (%j) to one safe log line and one event",
      async (path) => {
        const r = await planRepo({ path, text: BAD_PLAN });
        const o = await planRun(r, DESIGN_GOAL);
        expect(o.plans).toHaveLength(1);
        for (const line of o.plans) {
          expect(line).not.toContain("\n");
          expect(line).not.toContain("##[");
          expect(line.startsWith("::")).toBe(false);
        }
        const events = o.c.events.flat().filter((e) => e.text.startsWith("plan check:"));
        expect(events).toEqual([
          expect.objectContaining({ kind: "system", text: "plan check: 1 finding(s)" }),
        ]);
      },
    );

    it("logs the first 100 findings, then how many more", async () => {
      const r = await planRepo({ path: PLAN, text: GOOD_PLAN });
      const findings: Finding[] = [
        { path: "p".repeat(300), reason: "r" },
        ...Array.from({ length: 100 }, (_, i) => ({ path: `p${i + 1}`, reason: "r" })),
      ];
      const o = await planRun(r, DESIGN_GOAL, { findings: () => findings });
      expect(o.plans).toHaveLength(101);
      expect(o.plans[0]).toBe(`plan check: ${shownPath("p".repeat(300)).slice(0, 200)}: r`);
      expect(o.plans.slice(1, 100)).toEqual(
        Array.from({ length: 99 }, (_, i) => `plan check: ${shownPath(`p${i + 1}`)}: r`),
      );
      expect(o.plans[100]).toBe("plan check: 1 more");
      expect(o.c.events.flat().filter((e) => e.text.startsWith("plan check:"))).toEqual([
        expect.objectContaining({ text: "plan check: 101 finding(s)" }),
      ]);
    });

    describe("the merged verdict", () => {
      const PLAN_HAZARD = {
        id: "GOAL-1",
        title: `Plan file: "${PLAN}"`,
        detail:
          `The plan's first \`**Spec:**\` line must name the PR's \`Design:\` path and part in the form rules.md gives. Path: "${PLAN}". ` +
          "Raised by the forwarder's plan check (basetobase/forwarder/src/plans.ts), not by the agent. The form is in plugins/standard/rules.md.",
      };
      const MERGED = {
        role: "granite-chief",
        status: "hazards",
        hazards: [PLAN_HAZARD],
        summary: "Works. Plan check: 1 plan file hazard(s) added by the forwarder.",
        note: "kept",
      };

      it("posts the agent's verdict with the plan hazard added, its extra fields kept", async () => {
        const r = await planRepo({ path: PLAN, text: BAD_PLAN });
        const o = await planRun(r, DESIGN_GOAL, {}, {}, "extra");
        expect(o.c.verdicts).toEqual([{ ...MERGED, headSha: r.headSha }]);
        expect(o.logs).toContain("reported: verdict hazards");
        expect(o.logs).toContain(`  GOAL-1 Plan file: "${PLAN}"`);
        expect(o.code).toBe(1);
      });

      it("cuts an over-long summary before merging, so the plan hazard still lands", async () => {
        const r = await planRepo({ path: PLAN, text: BAD_PLAN });
        const o = await planRun(r, DESIGN_GOAL, {}, {}, "long");
        expect(o.c.failures).toEqual([]);
        const sentence = " Plan check: 1 plan file hazard(s) added by the forwarder.";
        const cut = 1000 - sentence.length - 1;
        expect(o.c.verdicts).toEqual([
          {
            role: "granite-chief",
            headSha: r.headSha,
            status: "hazards",
            hazards: [PLAN_HAZARD],
            summary: `${"s".repeat(cut)}…${sentence}`,
          },
        ]);
        expect(o.logs).toContain("verdict: summary cut from 1500 to 1000 characters");
      });

      it("sends the same merged verdict on every retry", async () => {
        const r = await planRepo({ path: PLAN, text: BAD_PLAN });
        const seen: unknown[] = [];
        const o = await planRun(r, DESIGN_GOAL, {}, {}, "extra", {
          verdict: async (v) => {
            seen.push(structuredClone(v));
            if (seen.length === 1) throw unavailable("verdict");
          },
        });
        expect(seen).toHaveLength(2);
        expect(seen[1]).toEqual(seen[0]);
        const sent = seen[1] as { hazards: { id: string; title: string }[] };
        expect(sent.hazards.filter((h) => h.title.startsWith("Plan file:"))).toHaveLength(1);
        expect(new Set(sent.hazards.map((h) => h.id)).size).toBe(sent.hazards.length);
        expect(o.code).toBe(1);
      });

      it("leaves a verdict alone when no plan finding exists, whatever prefix it uses", async () => {
        const r = await planRepo();
        const logging = await loggingGit(r.dir);
        const o = await planRun(r, FIXES_GOAL, { git: logging.git }, {}, "otherprefix");
        expect(o.c.verdicts[0]).toEqual({
          role: "granite-chief",
          headSha: r.headSha,
          status: "hazards",
          hazards: [{ id: "OTHER-1", title: "Another prefix", detail: "Not this agent's prefix" }],
          summary: "Works.",
        });
        expect(await logging.calls()).toContain("diff");
      });

      it("still counts a 422 on an unmerged verdict as reported", async () => {
        const r = await planRepo();
        const o = await planRun(r, FIXES_GOAL, {}, {}, "otherprefix", {
          verdict: async () =>
            Promise.reject(
              new DispatchError(
                'POST /agent/verdict → 422: {"error":"status must be clear or hazards"}',
                422,
              ),
            ),
        });
        expect(errors).toEqual([
          'verdict rejected: POST /agent/verdict → 422: {"error":"status must be clear or hazards"}',
        ]);
        expect(o.code).toBe(1);
      });

      it("posts a mainline verdict as read, whatever the repository holds", async () => {
        const r = await planRepo({ path: PLAN, text: BAD_PLAN });
        const { c } = await run("valid", {}, {}, { repoDir: r.dir });
        expect(c.verdicts[0]).toEqual({
          role: "mainline",
          headSha: "head58",
          status: "clear",
          hazards: [],
          summary: "Works.",
        });
      });

      it("sends a 413 once, and reports no failure", async () => {
        const r = await planRepo({ path: PLAN, text: BAD_PLAN });
        const calls: unknown[] = [];
        const o = await planRun(r, DESIGN_GOAL, {}, {}, "valid", {
          verdict: async (v) => {
            calls.push(v);
            throw new DispatchError("POST /agent/verdict → 413", 413);
          },
        });
        expect(calls).toHaveLength(1);
        expect((calls[0] as { hazards: { title: string }[] }).hazards[0]?.title).toBe(`Plan file: "${PLAN}"`);
        expect(o.c.failures).toEqual([]);
        expect(o.code).toBe(1);
      });

      it("reports claude's failure and sends no verdict", async () => {
        const r = await planRepo({ path: PLAN, text: BAD_PLAN });
        const o = await planRun(r, DESIGN_GOAL, {}, { FAKE_EXIT: "1" }, "valid");
        expect(o.c.failures).toEqual(["claude exited 1"]);
        expect(o.c.verdicts).toEqual([]);
        expect(o.plans[0]).toMatch(/^plan check: /);
      });

      it.each(["badid", "nullhazard"] as const)(
        "fails the job when the merge rejects the %s verdict",
        async (verdict) => {
          const r = await planRepo({ path: PLAN, text: BAD_PLAN });
          const o = await planRun(r, DESIGN_GOAL, {}, {}, verdict);
          expect(o.c.failures[0]).toMatch(/^plan check: merged verdict rejected: hazards\[0\]/);
          expect(o.c.verdicts).toEqual([]);
          expect(o.code).toBe(1);
        },
      );
    });
  });

  it("streams events in order and posts the verdict", async () => {
    const { c, code } = await run("valid");
    expect(code).toBe(0);
    expect(c.events.flat().map((e) => e.seq)).toEqual([...Array(c.events.flat().length).keys()]);
    expect(c.verdicts[0]).toMatchObject({ role: "mainline", status: "clear" });
    expect(c.transcripts).toHaveLength(1);
    expect(c.failures).toEqual([]);
  });

  // Dispatch drops an event whose seq it already holds for the agent: a re-run numbering from 0
  // again would lose its first events.
  it("numbers a re-run's events from (attempt − 1) × 1 000 000", async () => {
    const { c } = await run("valid", {}, {}, { runAttempt: "3" });
    const seqs = c.events.flat().map((e) => e.seq);
    expect(seqs.length).toBeGreaterThan(0);
    expect(seqs).toEqual(seqs.map((_, i) => 2_000_000 + i));
  });

  it.each(["1", "", "0", "-2", "1.5", "two"])(
    "numbers events from 0 for run attempt %j",
    async (runAttempt) => {
      const { c } = await run("valid", {}, {}, { runAttempt });
      expect(c.events.flat()[0]?.seq).toBe(0);
    },
  );

  it("maps the stream, keeps the raw transcript, and reports events, then transcript, then verdict", async () => {
    const { c } = await run("valid");
    expect(c.events.flat().map((e) => [e.kind, e.text])).toEqual([
      ["system", "session started · model test-model"],
      ["say", "Starting the app."],
      ["tool", "Bash go run ."],
      ["tool_result", "listening on :8080"],
      ["error", "curl: (7) Failed to connect to localhost port 8080"],
      ["done", "success · 12 turns · 84s"],
    ]);
    expect(c.events.flat().every((e) => Number.isFinite(e.ts) && e.ts > 1.7e12)).toBe(true);
    expect(c.transcripts[0]).toBe(await readFile(new URL("stream.jsonl", fixtures), "utf8"));
    expect(c.order).toEqual([...c.events.map(() => "events"), "transcript", "verdict"]);
  });

  it("starts claude headless in the repo and gives it the prompt on stdin", async () => {
    const argsFile = join(root, "args.json");
    await run("valid", { FAKE_ARGS_FILE: argsFile });
    const seen = JSON.parse(await readFile(argsFile, "utf8"));
    expect(seen.argv).toEqual([
      "-p",
      "--output-format",
      "stream-json",
      "--verbose",
      "--model",
      "sonnet",
      "--setting-sources",
      "user",
      "--strict-mcp-config",
      "--dangerously-skip-permissions",
    ]);
    expect(seen.stdin).toBe(
      buildPrompt(brief, "MAINLINE ROLE", "VERDICT RULES", join(workDir, "verdict.json")),
    );
    expect(seen.cwd).toBe(await realpath(repoDir));
  });

  it("hands claude a prompt too large for argv intact", async () => {
    const argsFile = join(root, "args.json");
    const big = { ...brief, goal: "漢字 ".repeat(60_000) };
    const { c, code } = await run(
      "valid",
      { FAKE_ARGS_FILE: argsFile },
      { brief: async () => big },
    );
    const prompt = buildPrompt(
      big,
      "MAINLINE ROLE",
      "VERDICT RULES",
      join(workDir, "verdict.json"),
    );
    const seen = JSON.parse(await readFile(argsFile, "utf8"));
    expect(Buffer.byteLength(prompt)).toBeGreaterThan(200_000);
    expect(seen.stdin).toBe(prompt);
    expect(seen.argv.join(" ")).not.toContain("漢");
    expect(code).toBe(0);
    expect(c.verdicts).toHaveLength(1);
  });

  it("reports a missing verdict", async () => {
    const { c } = await run("none");
    expect(c.failures).toEqual(["no verdict written"]);
    expect(c.verdicts).toEqual([]);
  });

  it("reports unparseable verdict", async () => {
    const { c } = await run("broken");
    expect(c.failures).toEqual(["verdict is not JSON"]);
    expect(c.verdicts).toEqual([]);
  });

  it("reports a non-zero exit", async () => {
    const { c, code } = await run("valid", { FAKE_EXIT: "3" });
    expect(c.failures).toEqual(["claude exited 3"]);
    expect(c.verdicts).toEqual([]);
    expect(code).toBe(1);
  });

  it("sends stderr lines as system events", async () => {
    const { c } = await run("valid", { FAKE_STDERR: "warning: slow disk" });
    expect(c.events.flat()).toContainEqual(
      expect.objectContaining({ kind: "system", text: "warning: slow disk" }),
    );
  });

  it("writes the brief, claude's stderr and the outcome to the job log", async () => {
    const logs: string[] = [];
    vi.spyOn(console, "log").mockImplementation((line: string) => void logs.push(line));
    await run("valid", { FAKE_STDERR: "disk full", FAKE_EXIT: "1" });
    expect(logs[0]).toMatch(/^brief: Mainline reviewing \S+$/);
    expect(errors).toContain("claude: disk full");
    expect(logs).toContain("reported: failure · claude exited 1");
  });

  it("names a rejected Claude token as the failure", async () => {
    const { c, code } = await run("none", {
      FAKE_STDERR: "Failed to authenticate. API Error: 401 OAuth access token is invalid.",
      FAKE_EXIT: "1",
    });
    expect(c.failures).toEqual([
      "Claude token rejected: renew the CLAUDE_CODE_OAUTH_TOKEN repo secret with `claude setup-token`",
    ]);
    expect(code).toBe(1);
  });

  it("cuts an over-long summary to Dispatch's bound, logs the cut and still reports the verdict", async () => {
    const logs: string[] = [];
    vi.spyOn(console, "log").mockImplementation((line: string) => void logs.push(line));
    const { c, code } = await run("long");
    expect(c.failures).toEqual([]);
    expect(c.verdicts).toEqual([
      { role: "mainline", headSha: "head58", status: "clear", hazards: [], summary: `${"s".repeat(999)}…` },
    ]);
    expect(logs).toContain("verdict: summary cut from 1500 to 1000 characters");
    expect(code).toBe(0);
  });

  it("logs the verdict status once reported", async () => {
    const logs: string[] = [];
    vi.spyOn(console, "log").mockImplementation((line: string) => void logs.push(line));
    await run("valid");
    expect(logs).toContain("reported: verdict clear");
    expect(logs).toContain("  summary: Works.");
  });

  it("passes the job only for a clear verdict", async () => {
    expect((await run("valid")).code).toBe(0);
    expect((await run("hazards")).code).toBe(1);
  });

  it("logs only claude's final result line, not its failed tool calls", async () => {
    const logs: string[] = [];
    vi.spyOn(console, "log").mockImplementation((line: string) => void logs.push(line));
    await run("valid");
    expect(logs.filter((line) => line.startsWith("claude: "))).toEqual([
      expect.stringMatching(/^claude: success · /),
    ]);
  });

  it("lists each hazard in the job log", async () => {
    const logs: string[] = [];
    vi.spyOn(console, "log").mockImplementation((line: string) => void logs.push(line));
    const { code } = await run("hazards");
    expect(logs).toContain("reported: verdict hazards");
    expect(code).toBe(1);
    expect(logs).toContain("  FUN-1 README omits the database the app needs");
  });

  it("parses a JSON line that arrives in two chunks", async () => {
    const whole = await run("valid");
    const split = await run("valid", { FAKE_SPLIT: "1" });
    expect(split.c.events.flat().map((e) => [e.kind, e.text])).toEqual(
      whole.c.events.flat().map((e) => [e.kind, e.text]),
    );
    expect(split.c.transcripts[0]).toBe(whole.c.transcripts[0]);
  });

  it("reports unreadable templates without starting claude", async () => {
    await rm(join(templatesDir, ".basetobase", "patrol", "_verdict.md"));
    const argsFile = join(root, "args.json");
    const { c, code } = await run("valid", { FAKE_ARGS_FILE: argsFile });
    expect(c.failures).toEqual(["cannot read agent templates"]);
    expect(code).toBe(1);
    await expect(readFile(argsFile)).rejects.toThrow();
  });

  it("reports a claude binary that cannot start", async () => {
    const r = recorder();
    const code = await runAgent({
      client: r.client,
      claudeBin: join(root, "no-such-claude"),
      repoDir,
      templatesDir,
      workDir,
    });
    expect(r.c.failures).toEqual(["cannot start claude: ENOENT"]);
    expect(code).toBe(1);
  });

  it.each([
    ["a NUL in the binary name", { claudeBin: "claude\0" }, "ERR_INVALID_ARG_VALUE"],
    ["arguments over the kernel limit", { claudeArgs: ["x".repeat(2_000_000)] }, "E2BIG"],
  ])("reports a spawn that throws (%s) without the prompt", async (_name, extra, reason) => {
    const { c, code } = await run("valid", {}, {}, extra);
    expect(c.failures).toEqual([`cannot start claude: ${reason}`]);
    expect(code).toBe(1);
  });

  it("reports a work directory that cannot be created", async () => {
    await writeFile(join(root, "blocker"), "");
    const { c, code } = await run("valid", {}, {}, { workDir: join(root, "blocker", "work") });
    expect(c.failures).toEqual(["cannot start claude: ENOTDIR"]);
    expect(c.verdicts).toEqual([]);
    expect(code).toBe(1);
  });

  describe("the brief", () => {
    it("is retried when Dispatch is unavailable", async () => {
      const briefAfterOutage = flaky(2, unavailable("GET /agent/brief"), brief);
      const { c, code } = await run("valid", {}, { brief: briefAfterOutage.fn });
      expect(briefAfterOutage.calls.count).toBe(3);
      expect(c.verdicts).toHaveLength(1);
      expect(code).toBe(0);
      expect(errors).toEqual([
        "fetching the brief failed, retrying in 1 ms: GET /agent/brief → 503",
        "fetching the brief failed, retrying in 1 ms: GET /agent/brief → 503",
      ]);
    });

    it("gives up with 1 once the retry schedule is used up", async () => {
      const outage = flaky(Infinity, unavailable("GET /agent/brief"), brief);
      const { c, code } = await run("valid", {}, { brief: outage.fn });
      expect(code).toBe(1);
      expect(outage.calls.count).toBe(3);
      expect(c.order).toEqual([]);
      expect(errors.at(-1)).toBe("fetching the brief failed: GET /agent/brief → 503");
    });

    // A re-run of a finished agent's job, or a job that started after its run was stopped.
    it.each([
      ["clear", 0],
      ["stopped", 0],
      ["hazards", 1],
      ["error", 1],
      ["running", 1],
      [undefined, 1],
    ])("is refused with the agent %s in Dispatch: exit %i, nothing else sent", async (agent, exitCode) => {
      const argsFile = join(root, "args.json");
      const refused = flaky(Infinity, gone("GET /agent/brief", agent), brief);
      const { c, code } = await run("valid", { FAKE_ARGS_FILE: argsFile }, { brief: refused.fn });
      expect(code).toBe(exitCode);
      expect(refused.calls.count).toBe(1);
      expect(c.order).toEqual([]);
      await expect(readFile(argsFile)).rejects.toThrow();
      expect(errors).toEqual([
        `Dispatch has this agent as ${agent ?? "unknown"} and no longer wants it; a re-run reviews ` +
          `nothing, push to the pull request for a new run: ${gone("GET /agent/brief", agent).message}`,
      ]);
    });

    it("fails without retrying when Dispatch refuses the nonce", async () => {
      const refused = flaky(
        Infinity,
        new DispatchError("GET /agent/brief → 403: forbidden", 403),
        brief,
      );
      const { c, code } = await run("valid", {}, { brief: refused.fn });
      expect(code).toBe(1);
      expect(refused.calls.count).toBe(1);
      expect(c.order).toEqual([]);
      expect(errors).toEqual(["fetching the brief failed: GET /agent/brief → 403: forbidden"]);
    });

    it("is not retried after another permanent answer", async () => {
      const refused = flaky(Infinity, new DispatchError("GET /agent/brief → 401", 401), brief);
      const { code } = await run("valid", {}, { brief: refused.fn });
      expect(code).toBe(1);
      expect(refused.calls.count).toBe(1);
    });
  });

  describe("when Dispatch misbehaves", () => {
    it("returns 1 after still reporting the outcome when the events cannot be drained", async () => {
      const calls: number[] = [];
      const { c, code } = await run(
        "valid",
        {},
        {
          events: async (batch) => {
            calls.push(batch.length);
            throw new Error("POST /agent/events failed: fetch failed");
          },
        },
        {
          batcher: (send: (b: AgentEvent[]) => Promise<void>) =>
            createBatcher(send, { intervalMs: 5, retryDelaysMs: [5], closeTimeoutMs: 100 }),
        },
      );
      expect(code).toBe(1);
      expect(calls.length).toBeGreaterThan(1);
      expect(c.transcripts).toHaveLength(1);
      expect(c.verdicts).toHaveLength(1);
      expect(errors.at(-1)).toBe("events not delivered: event queue not drained within 100 ms");
      const attempts = calls.length;
      await new Promise((resolve) => setTimeout(resolve, 60));
      expect(calls).toHaveLength(attempts);
    });

    it("drops a batch Dispatch rejects for good and finishes normally", async () => {
      const { c, code } = await run(
        "valid",
        {},
        {
          events: async () =>
            Promise.reject(new DispatchError("POST /agent/events → 400: bad", 400)),
        },
      );
      expect(code).toBe(0);
      expect(c.verdicts).toHaveLength(1);
      expect(errors).toEqual(["dropped 6 events: POST /agent/events → 400: bad"]);
    });

    it("still posts the verdict when the transcript upload fails", async () => {
      const { c, code } = await run(
        "valid",
        {},
        {
          transcript: async () =>
            Promise.reject(new DispatchError("PUT /agent/transcript → 413", 413)),
        },
      );
      expect(code).toBe(0);
      expect(c.verdicts).toHaveLength(1);
      expect(errors).toEqual(["uploading the transcript failed: PUT /agent/transcript → 413"]);
    });

    it("still posts the failure when the transcript upload fails", async () => {
      const { c } = await run(
        "none",
        {},
        {
          transcript: async () =>
            Promise.reject(new DispatchError("PUT /agent/transcript → 413", 413)),
        },
      );
      expect(c.failures).toEqual(["no verdict written"]);
    });

    it("counts a 422 on the verdict as reported, and fails the job", async () => {
      const { c, code } = await run(
        "valid",
        {},
        {
          verdict: async () =>
            Promise.reject(
              new DispatchError(
                'POST /agent/verdict → 422: {"error":"status must be clear or hazards"}',
                422,
              ),
            ),
        },
      );
      expect(code).toBe(1);
      expect(c.failures).toEqual([]);
      expect(errors).toEqual([
        'verdict rejected: POST /agent/verdict → 422: {"error":"status must be clear or hazards"}',
      ]);
    });

    it("returns 1 when another verdict error means Dispatch has not heard", async () => {
      const refused = flaky(
        Infinity,
        new DispatchError("POST /agent/verdict → 403: forbidden", 403),
        undefined,
      );
      const { c, code } = await run("valid", {}, { verdict: refused.fn });
      expect(code).toBe(1);
      expect(refused.calls.count).toBe(1);
      expect(c.failures).toEqual([]);
      expect(errors).toEqual([
        "reporting the verdict failed: POST /agent/verdict → 403: forbidden",
      ]);
    });

    it("retries a verdict that gets a 503", async () => {
      const busy = flaky(1, unavailable("POST /agent/verdict"), undefined);
      const { c, code } = await run("valid", {}, { verdict: busy.fn });
      expect(code).toBe(0);
      expect(busy.calls.count).toBe(2);
      expect(c.failures).toEqual([]);
      expect(errors).toEqual([
        "reporting the verdict failed, retrying in 1 ms: POST /agent/verdict → 503",
      ]);
    });

    it("returns 1 when the verdict keeps getting a 503", async () => {
      const busy = flaky(Infinity, unavailable("POST /agent/verdict"), undefined);
      const { code } = await run("valid", {}, { verdict: busy.fn });
      expect(code).toBe(1);
      expect(busy.calls.count).toBe(3);
      expect(errors.at(-1)).toBe("reporting the verdict failed: POST /agent/verdict → 503");
    });

    it("retries a failure report after a network error", async () => {
      const down = flaky(1, new Error("POST /agent/failure failed: fetch failed"), undefined);
      const { code } = await run("none", {}, { failure: down.fn });
      expect(code).toBe(1);
      expect(down.calls.count).toBe(2);
    });

    it("returns 1 when the failure report is not accepted", async () => {
      const down = flaky(
        Infinity,
        new Error("POST /agent/failure failed: fetch failed"),
        undefined,
      );
      const { code } = await run("none", {}, { failure: down.fn });
      expect(code).toBe(1);
      expect(down.calls.count).toBe(3);
      expect(errors.at(-1)).toBe(
        "reporting the failure failed: POST /agent/failure failed: fetch failed",
      );
    });
  });

  describe("when Dispatch no longer wants reports", () => {
    it("stops claude on a 410 for events, sends nothing more, uploads the transcript, exits 0 for a stopped agent", async () => {
      const pidFile = join(root, "pid");
      let eventCalls = 0;
      const { c, code } = await run(
        "valid",
        { FAKE_HANG: "1", FAKE_PID_FILE: pidFile },
        {
          events: async () => {
            eventCalls++;
            throw gone("POST /agent/events", "stopped");
          },
        },
        quickBatches,
      );
      expect(code).toBe(0);
      expect(eventCalls).toBe(1);
      expect(c.verdicts).toEqual([]);
      expect(c.failures).toEqual([]);
      expect(c.transcripts).toEqual([await streamText()]);
      expect(errors).toEqual([unwantedLine("POST /agent/events", "stopped")]);
      expect(alive(await readPid(pidFile))).toBe(false);
    });

    // Dispatch's own deadline failed the agent while the job was still working.
    it("exits 1 on a 410 for events once Dispatch has failed the agent", async () => {
      const pidFile = join(root, "pid");
      const { c, code } = await run(
        "valid",
        { FAKE_HANG: "1", FAKE_PID_FILE: pidFile },
        { events: async () => Promise.reject(gone("POST /agent/events", "error")) },
        quickBatches,
      );
      expect(code).toBe(1);
      expect(c.order).toEqual(["transcript"]);
      expect(errors).toEqual([unwantedLine("POST /agent/events", "error")]);
      expect(alive(await readPid(pidFile))).toBe(false);
    });

    it("exits 1 on a 410 that does not name the agent's status", async () => {
      const { c, code } = await run(
        "valid",
        {},
        { events: async () => Promise.reject(gone("POST /agent/events")) },
      );
      expect(code).toBe(1);
      expect(c.order).toEqual(["transcript"]);
      expect(errors).toEqual([unwantedLine("POST /agent/events")]);
    });

    it("kills claude with SIGKILL when it ignores SIGTERM past the grace period", async () => {
      const pidFile = join(root, "pid");
      const { c, code } = await run(
        "valid",
        { FAKE_HANG: "1", FAKE_IGNORE_TERM: "1", FAKE_PID_FILE: pidFile },
        { events: async () => Promise.reject(gone("POST /agent/events", "stopped")) },
        { ...quickBatches, killGraceMs: 50 },
      );
      expect(code).toBe(0);
      expect(c.transcripts).toHaveLength(1);
      expect(alive(await readPid(pidFile))).toBe(false);
    });

    it("skips the verdict after a 410 for events that drain once claude has exited", async () => {
      const { c, code } = await run(
        "valid",
        {},
        { events: async () => Promise.reject(gone("POST /agent/events", "stopped")) },
      );
      expect(code).toBe(0);
      expect(c.order).toEqual(["transcript"]);
      expect(errors).toEqual([unwantedLine("POST /agent/events", "stopped")]);
    });

    // The first answer was lost, so Dispatch most likely has this very verdict, and says which.
    it.each([
      ["valid", "clear", 0],
      ["hazards", "hazards", 1],
      ["valid", "error", 1],
    ] as const)(
      "exits by Dispatch's status on a 410 for a retried verdict (%s verdict, agent %s): %i",
      async (verdict, agent, exitCode) => {
        let verdictCalls = 0;
        const { c, code } = await run(
          verdict,
          {},
          {
            verdict: async () => {
              verdictCalls++;
              throw verdictCalls === 1
                ? unavailable("POST /agent/verdict")
                : gone("POST /agent/verdict", agent);
            },
          },
        );
        expect(code).toBe(exitCode);
        expect(verdictCalls).toBe(2);
        expect(c.failures).toEqual([]);
        expect(errors).toEqual([
          "reporting the verdict failed, retrying in 1 ms: POST /agent/verdict → 503",
          unwantedLine("POST /agent/verdict", agent),
        ]);
      },
    );

    it.each([
      ["error", 1],
      ["stopped", 0],
    ])("exits by Dispatch's status on a 410 for the failure report (agent %s): %i", async (agent, exitCode) => {
      const { code } = await run(
        "none",
        {},
        { failure: async () => Promise.reject(gone("POST /agent/failure", agent)) },
      );
      expect(code).toBe(exitCode);
      expect(errors).toEqual([unwantedLine("POST /agent/failure", agent)]);
    });

    it("still exits 1 when a cancel's failure report gets a 410", async () => {
      const signals = new EventEmitter();
      const r = recorder({
        failure: async () => Promise.reject(gone("POST /agent/failure", "stopped")),
      });
      const running = start("valid", { FAKE_HANG: "1" }, r.client, { ...quickBatches, signals });
      await until(() => r.c.events.length > 0);
      signals.emit("SIGTERM");
      expect(await running).toBe(1);
      expect(errors).toEqual([
        "SIGTERM received: stopping claude",
        unwantedLine("POST /agent/failure", "stopped"),
      ]);
    });
  });

  describe("the deadline", () => {
    it("stops claude, reports the overrun, uploads the transcript and exits 1", async () => {
      const pidFile = join(root, "pid");
      const { c, code } = await run(
        "valid",
        { FAKE_HANG: "1", FAKE_PID_FILE: pidFile },
        {},
        { deadlineMs: 300 },
      );
      expect(code).toBe(1);
      expect(c.failures).toEqual(["claude ran past 20 min"]);
      expect(c.verdicts).toEqual([]);
      expect(c.order.slice(-2)).toEqual(["transcript", "failure"]);
      expect(c.transcripts).toEqual([await streamText()]);
      expect(errors).toEqual(["claude ran past 20 min: stopping it"]);
      expect(alive(await readPid(pidFile))).toBe(false);
    });

    it("does not touch a claude that finishes in time", async () => {
      const { c, code } = await run("valid", {}, {}, { deadlineMs: 60_000 });
      expect(code).toBe(0);
      expect(c.verdicts).toHaveLength(1);
      expect(errors).toEqual([]);
    });
  });

  describe("a signal", () => {
    let signals: EventEmitter;

    beforeEach(() => {
      signals = new EventEmitter();
    });

    it.each(["SIGINT", "SIGTERM"])(
      "(%s) stops claude, uploads the transcript, reports the cancel and exits 1",
      async (name) => {
        const r = recorder();
        const pidFile = join(root, "pid");
        const running = start("valid", { FAKE_HANG: "1", FAKE_PID_FILE: pidFile }, r.client, {
          ...quickBatches,
          signals,
        });
        await until(() => r.c.events.length > 0);
        expect(signals.listenerCount(name)).toBe(1);
        signals.emit(name);
        expect(await running).toBe(1);
        expect(r.c.failures).toEqual(["job cancelled"]);
        expect(r.c.verdicts).toEqual([]);
        expect(r.c.order.slice(-2)).toEqual(["transcript", "failure"]);
        expect(r.c.transcripts).toEqual([await streamText()]);
        expect(errors).toEqual([`${name} received: stopping claude`]);
        expect(alive(await readPid(pidFile))).toBe(false);
        expect(signals.listenerCount("SIGINT") + signals.listenerCount("SIGTERM")).toBe(0);
      },
    );

    it("reports job cancelled, not claude's exit, when claude died of the same signal", async () => {
      const pidFile = join(root, "pid");
      const r = recorder();
      const running = start("valid", { FAKE_HANG: "1", FAKE_PID_FILE: pidFile }, r.client, {
        ...quickBatches,
        signals,
      });
      await until(() => r.c.events.length > 0);
      process.kill(await readPid(pidFile), "SIGTERM");
      signals.emit("SIGTERM");
      expect(await running).toBe(1);
      expect(r.c.failures).toEqual(["job cancelled"]);
    });

    it("reports job cancelled when it arrives after claude's exit was seen", async () => {
      const pidFile = join(root, "pid");
      let uploads = 0;
      const r = recorder({
        transcript: async () => {
          uploads++;
          return never();
        },
      });
      const running = start("valid", { FAKE_HANG: "1", FAKE_PID_FILE: pidFile }, r.client, {
        ...quickBatches,
        signals,
        cancelStepMs: 50,
      });
      await until(() => r.c.events.length > 0);
      process.kill(await readPid(pidFile), "SIGTERM");
      await until(() => uploads > 0);
      signals.emit("SIGTERM");
      expect(await running).toBe(1);
      expect(uploads).toBe(1);
      expect(r.c.failures).toEqual(["job cancelled"]);
      expect(r.c.verdicts).toEqual([]);
    });

    it("finishes within its bounded steps when claude and Dispatch do not answer", async () => {
      const r = recorder({ transcript: never, failure: never });
      const running = start("valid", { FAKE_HANG: "1", FAKE_IGNORE_TERM: "1" }, r.client, {
        ...quickBatches,
        signals,
        cancelStepMs: 100,
      });
      await until(() => r.c.events.length > 0);
      const signalledAt = Date.now();
      signals.emit("SIGINT");
      expect(await running).toBe(1);
      expect(Date.now() - signalledAt).toBeLessThan(1000);
      expect(errors).toEqual([
        "SIGINT received: stopping claude",
        "waiting for claude to exit: gave up after 100 ms",
        "uploading the transcript: gave up after 100 ms",
        "reporting the failure: gave up after 100 ms",
      ]);
    });

    it("exits at once on a second signal and kills claude", async () => {
      const pidFile = join(root, "pid");
      const r = recorder({ transcript: never, failure: never });
      const running = start(
        "valid",
        { FAKE_HANG: "1", FAKE_IGNORE_TERM: "1", FAKE_PID_FILE: pidFile },
        r.client,
        { ...quickBatches, signals, cancelStepMs: 60_000 },
      );
      await until(() => r.c.events.length > 0);
      signals.emit("SIGINT");
      signals.emit("SIGTERM");
      expect(await running).toBe(1);
      const pid = await readPid(pidFile);
      await until(() => !alive(pid));
      expect(signals.listenerCount("SIGINT") + signals.listenerCount("SIGTERM")).toBe(0);
    });
  });

  describe("secrets", () => {
    const secrets = {
      NONCE: "nonce-secret-0123",
      ACTIONS_ID_TOKEN_REQUEST_TOKEN: "request-secret-4567",
      ACTIONS_ID_TOKEN_REQUEST_URL: "https://actions.test/idtoken?x=1",
      CLAUDE_CODE_OAUTH_TOKEN: "oauth-secret-8901",
    };

    it("keeps them away from claude, the events and the transcript", async () => {
      const { c } = await run("valid", { ...secrets, FAKE_LEAK: "1" });
      const leak = c.events.flat().find((e) => e.text.startsWith("env "));
      expect(leak?.text).toBe("env undefined undefined [redacted]");
      const everything = JSON.stringify([c.events, c.transcripts, c.verdicts, errors]);
      for (const secret of Object.values(secrets)) expect(everything).not.toContain(secret);
      expect(c.transcripts[0]).toContain("env undefined undefined [redacted]");
    });

    it("keeps them out of stderr when every call to Dispatch fails", async () => {
      for (const [name, value] of Object.entries(secrets)) vi.stubEnv(name, value);
      const answers: Record<string, Response> = {
        "/agent/events": new Response("bad", { status: 400 }),
        "/agent/transcript": new Response(null, { status: 413 }),
        "/agent/verdict": Response.json({ error: "role must be mainline" }, { status: 422 }),
      };
      const client = createDispatchClient({
        baseUrl: "https://dispatch.test",
        runId: "run-1",
        agentId: "mainline-sweep-0",
        nonce: secrets.NONCE,
        token: async () => "oidc-secret-2345",
        fetch: async (input) => {
          const url = new URL(String(input));
          if (url.pathname === "/agent/brief") return Response.json(brief);
          return (answers[url.pathname] ?? new Response(null, { status: 500 })).clone();
        },
      });
      expect(await start("valid", { FAKE_LEAK: "1" }, client)).toBe(1);
      expect(errors.length).toBeGreaterThanOrEqual(3);
      for (const secret of [...Object.values(secrets), "oidc-secret-2345"]) {
        expect(errors.join("\n")).not.toContain(secret);
      }
    });
  });
});
