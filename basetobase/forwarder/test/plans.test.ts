import { execFileSync, execFile } from "node:child_process";
import { chmodSync } from "node:fs";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { promisify } from "node:util";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AgentBrief } from "../../shared/src/types.ts";
import { SUMMARY_MAX } from "../../shared/src/verdict.ts";
import { PLAN_MAX_BYTES, REASONS, planFindings, type Finding } from "../src/plan-rules.ts";
import {
  CAT_FILE_MAX_BUFFER,
  DIFF_MAX_BUFFER,
  GIT_TIMEOUT_MS,
  LS_TREE_MAX_BUFFER,
  MAX_ADDED_PLAN_PATHS,
  checkPlans,
  gitEnv,
  mergePlanFindings,
  withPlanHazards,
} from "../src/plans.ts";
import { errnoCode } from "../src/errno.ts";

// Stubs execFile through its promisify hook: by default it records the call and runs the real one.
vi.mock("node:child_process", async (importOriginal) => {
  const real = await importOriginal<typeof import("node:child_process")>();
  const { promisify: p } = await import("node:util");
  const realRun = p(real.execFile);
  const custom = vi.fn((file: string, args: string[], options: object) =>
    realRun(file, args, options),
  );
  const execFile = Object.assign((...a: Parameters<typeof real.execFile>) => real.execFile(...a), {
    [p.custom]: custom,
  });
  return { ...real, execFile };
});
const recorder = (execFile as unknown as Record<symbol, ReturnType<typeof vi.fn>>)[
  promisify.custom
]!;

const SPEC = "docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md";
const goal = (...lines: string[]) => ["Connector and sign-in §2", "", ...lines].join("\n");
const PLAN = "docs/superpowers/plans/2026-12-03-sign-in.md";
const CODE = "pkg/auth/auth.go";
const D2 = goal(`Design: ${SPEC} §2`);
const S = (rest: string, path = SPEC) => `**Spec:** \`${path}\`${rest}`;
const T = (spec: string, line1 = "# Sign-in Implementation Plan") =>
  [line1, "", "> **For agentic workers:** steps", "", "**Goal:** g", "", "**Architecture:** a", "",
   "**Tech Stack:** Go", "", spec, "", "## Global Constraints", ""].join("\n");
const GOOD = T(S(' §2 (Delivery: "§2 Connector")'));
const pad = (t: string, n: number) => t + "x".repeat(n - Buffer.byteLength(t));
const fail = (path: string, key: keyof typeof REASONS) => ({ path, reason: REASONS[key] });

const IDENTITY = [
  "-c", "user.name=Plan Check",
  "-c", "user.email=plan-check@example.invalid",
  "-c", "commit.gpgsign=false",
  "-c", "init.defaultBranch=main",
];
const GIT_TEST_ENV = { ...process.env, GIT_CONFIG_GLOBAL: "/dev/null", GIT_CONFIG_NOSYSTEM: "1" };
const git = (dir: string, ...args: string[]) =>
  execFileSync("git", [...IDENTITY, "-C", dir, ...args], { encoding: "utf8", env: GIT_TEST_ENV });

const tempDirs: string[] = [];

async function repo(): Promise<string> {
  const dir = await mkdtemp(join(tmpdir(), "plans-"));
  tempDirs.push(dir);
  git(dir, "init", "-q");
  return dir;
}

async function commit(dir: string, files: Record<string, string | Buffer>): Promise<string> {
  for (const [path, content] of Object.entries(files)) {
    await mkdir(dirname(join(dir, path)), { recursive: true });
    await writeFile(join(dir, path), content);
  }
  git(dir, "add", "--", ...Object.keys(files));
  git(dir, "commit", "-q", "-m", "c", "--allow-empty");
  return git(dir, "rev-parse", "HEAD").trim();
}

type Step = { stdout?: string; stderr?: string; code?: number; sh?: (realGit: string) => string };

async function fakeGit(dir: string, steps: Record<string, Step>) {
  const realGit = execFileSync("sh", ["-c", "command -v git"], { encoding: "utf8" }).trim();
  const calls = join(dir, "fake-calls");
  await writeFile(calls, "");
  const cases: string[] = [];
  for (const [sub, step] of Object.entries(steps)) {
    const out = join(dir, `fake-${sub}.out`);
    const err = join(dir, `fake-${sub}.err`);
    await writeFile(out, step.stdout ?? "");
    await writeFile(err, step.stderr ?? "");
    cases.push(
      step.sh
        ? `  ${sub}) ${step.sh(realGit)} ;;`
        : `  ${sub}) cat '${out}'; cat '${err}' >&2; exit ${step.code ?? 0} ;;`,
    );
  }
  const script = join(dir, "fake-git");
  await writeFile(
    script,
    `#!/bin/sh
sub=""
for a in "$@"; do
  case "$a" in diff|ls-tree|cat-file|show) sub="$a"; break ;; esac
done
echo "$sub" >> '${calls}'
case "$sub" in
${cases.join("\n")}
  *) exec '${realGit}' "$@" ;;
esac
`,
  );
  chmodSync(script, 0o755);
  return {
    git: script,
    calls: async () => (await readFile(calls, "utf8")).split("\n").filter((l) => l !== ""),
  };
}

const graniteBrief = (baseSha: string, headSha: string, goalText = D2): AgentBrief => ({
  role: "granite-chief",
  name: "Granite Chief",
  model: "sonnet",
  prefix: "GOAL",
  goal: goalText,
  prNumber: 26,
  baseSha,
  headSha,
});

// A repository whose base commits CODE (plus `baseFiles`); the head edits CODE plus `headFiles`.
async function pair(
  headFiles: Record<string, string | Buffer>,
  baseFiles: Record<string, string | Buffer> = {},
) {
  const dir = await repo();
  const base = await commit(dir, { [CODE]: "a\n", ...baseFiles });
  const head = await commit(dir, { [CODE]: "b\n", ...headFiles });
  return { dir, base, head };
}

const PLANS = "docs/superpowers/plans/";

beforeEach(() => {
  recorder.mockClear();
});

afterEach(async () => {
  vi.restoreAllMocks();
  await Promise.all(tempDirs.splice(0).map((dir) => rm(dir, { recursive: true, force: true })));
});

describe("gitEnv", () => {
  it("drops the forwarder's secrets", () => {
    const env = gitEnv({
      NONCE: "n",
      ACTIONS_ID_TOKEN_REQUEST_TOKEN: "t",
      ACTIONS_ID_TOKEN_REQUEST_URL: "u",
      CLAUDE_CODE_OAUTH_TOKEN: "c",
    });
    for (const name of [
      "NONCE",
      "ACTIONS_ID_TOKEN_REQUEST_TOKEN",
      "ACTIONS_ID_TOKEN_REQUEST_URL",
      "CLAUDE_CODE_OAUTH_TOKEN",
    ]) {
      expect(env).not.toHaveProperty(name);
    }
  });

  it("keeps PATH and HOME and pins git's config", () => {
    expect(gitEnv({ PATH: "/bin", HOME: "/h", OTHER: "x" })).toEqual({
      PATH: "/bin",
      HOME: "/h",
      GIT_CONFIG_NOSYSTEM: "1",
      GIT_CONFIG_GLOBAL: "/dev/null",
      GIT_TERMINAL_PROMPT: "0",
      LC_ALL: "C",
    });
  });

  it("has no PATH or HOME when the env has none", () => {
    const env = gitEnv({});
    expect(env).not.toHaveProperty("PATH");
    expect(env).not.toHaveProperty("HOME");
  });
});

describe("errnoCode", () => {
  it.each([
    ["an errno error", Object.assign(new Error("x"), { code: "ENOENT" }), "ENOENT"],
    ["a plain error", new Error("x"), undefined],
    ["a string", "x", undefined],
  ])("%s", (_name, error, expected) => {
    expect(errnoCode(error)).toBe(expected);
  });
});

describe("constants", () => {
  it.each([
    ["MAX_ADDED_PLAN_PATHS", MAX_ADDED_PLAN_PATHS, 100],
    ["GIT_TIMEOUT_MS", GIT_TIMEOUT_MS, 60_000],
    ["DIFF_MAX_BUFFER", DIFF_MAX_BUFFER, 16_777_216],
    ["LS_TREE_MAX_BUFFER", LS_TREE_MAX_BUFFER, 6_291_456],
    ["CAT_FILE_MAX_BUFFER", CAT_FILE_MAX_BUFFER, 65_536],
  ])("%s", (_name, actual, expected) => {
    expect(actual).toBe(expected);
  });
});

describe("checkPlans: the role", () => {
  it("does nothing for a Mainline brief", async () => {
    const dir = await repo();
    const fake = await fakeGit(dir, {});
    const brief = { ...graniteBrief("a", "b"), role: "mainline" as const };
    expect(await checkPlans(dir, brief, { git: fake.git })).toEqual({ findings: [] });
    expect(await fake.calls()).toEqual([]);
  });
});

describe("checkPlans: real repositories", () => {
  it("passes a conforming plan and hands the spy the head's file", async () => {
    const { dir, base, head } = await pair({ [PLAN]: GOOD });
    const spy = vi.fn(planFindings);
    expect(await checkPlans(dir, graniteBrief(base, head), { findings: spy })).toEqual({
      findings: [],
    });
    expect(spy.mock.calls[0]![2]).toEqual({
      path: PLAN,
      bytes: Buffer.byteLength(GOOD),
      text: GOOD,
    });
  });

  it("passes exactly 1 MiB", async () => {
    const { dir, base, head } = await pair({ [PLAN]: pad(GOOD, PLAN_MAX_BYTES) });
    expect(await checkPlans(dir, graniteBrief(base, head))).toEqual({ findings: [] });
  });

  it.each([
    ["1 MiB + 1", PLAN_MAX_BYTES + 1],
    ["2 MiB", 2 * PLAN_MAX_BYTES],
  ])("flags %s as tooLarge without reading it", async (_name, size) => {
    const { dir, base, head } = await pair({ [PLAN]: pad(GOOD, size) });
    const fake = await fakeGit(dir, {});
    expect(await checkPlans(dir, graniteBrief(base, head), { git: fake.git })).toEqual({
      findings: [fail(PLAN, "tooLarge")],
    });
    expect(await fake.calls()).not.toContain("show");
  });

  it("passes a path with a space and a newline unchanged to the rules", async () => {
    const path = `${PLANS}a b\nc.md`;
    const { dir, base, head } = await pair({ [path]: GOOD });
    const spy = vi.fn(planFindings);
    expect(await checkPlans(dir, graniteBrief(base, head), { findings: spy })).toEqual({
      findings: [],
    });
    expect(spy.mock.calls[0]![1]).toContainEqual({ path, added: true, mode: "100644" });
  });

  it("flags a gitlink and a symlink as notRegular without reading them", async () => {
    const dir = await repo();
    const base = await commit(dir, { [CODE]: "a\n" });
    const blob = execFileSync("git", ["-C", dir, "hash-object", "-w", "--stdin"], {
      input: "target",
      encoding: "utf8",
      env: GIT_TEST_ENV,
    }).trim();
    for (const [mode, sha] of [["160000", base], ["120000", blob]] as const) {
      git(dir, "reset", "-q", "--hard", base);
      await writeFile(join(dir, CODE), `${mode}\n`);
      git(dir, "add", CODE);
      git(dir, "update-index", "--add", "--cacheinfo", `${mode},${sha},${PLAN}`);
      git(dir, "commit", "-q", "-m", "c");
      const head = git(dir, "rev-parse", "HEAD").trim();
      const fake = await fakeGit(dir, {});
      expect(await checkPlans(dir, graniteBrief(base, head), { git: fake.git })).toEqual({
        findings: [fail(PLAN, "notRegular")],
      });
      const calls = await fake.calls();
      expect(calls).not.toContain("cat-file");
      expect(calls).not.toContain("show");
    }
  });

  it("flags a gitlink as notRegular though the head's .gitmodules sets ignore = all for it", async () => {
    const dir = await repo();
    const base = await commit(dir, { [CODE]: "a\n" });
    await writeFile(join(dir, CODE), "b\n");
    await writeFile(
      join(dir, ".gitmodules"),
      `[submodule "x"]\n\tpath = ${PLAN}\n\turl = https://example.invalid/x.git\n\tignore = all\n`,
    );
    git(dir, "add", CODE, ".gitmodules");
    git(dir, "update-index", "--add", "--cacheinfo", `160000,${base},${PLAN}`);
    git(dir, "commit", "-q", "-m", "c");
    const head = git(dir, "rev-parse", "HEAD").trim();
    expect(await checkPlans(dir, graniteBrief(base, head))).toEqual({
      findings: [fail(PLAN, "notRegular")],
    });
  });

  it("flags a path that is not UTF-8 as notDirectMd, reading nothing further", async () => {
    const dir = await repo();
    const base = await commit(dir, { [CODE]: "a\n" });
    const blob = git(dir, "hash-object", "-w", "--stdin").trim();
    await writeFile(join(dir, CODE), "b\n");
    git(dir, "add", CODE);
    execFileSync(
      "sh",
      [
        "-c",
        "git -C \"$1\" update-index --add --cacheinfo \"100644,$2,docs/superpowers/plans/$(printf '\\377').md\"",
        "sh",
        dir,
        blob,
      ],
      { env: GIT_TEST_ENV },
    );
    git(dir, "commit", "-q", "-m", "c");
    const head = git(dir, "rev-parse", "HEAD").trim();
    const fake = await fakeGit(dir, {});
    expect(await checkPlans(dir, graniteBrief(base, head), { git: fake.git })).toEqual({
      findings: [{ path: "docs/superpowers/plans/\ufffd.md", reason: REASONS.notDirectMd }],
    });
    const calls = await fake.calls();
    for (const sub of ["ls-tree", "cat-file", "show"]) expect(calls).not.toContain(sub);
  });

  it("passes a 1 KiB plan with one 0xFF byte in its body", async () => {
    const body = Buffer.concat([
      Buffer.from(GOOD),
      Buffer.from([0xff]),
      Buffer.from("x".repeat(1000)),
    ]);
    const { dir, base, head } = await pair({ [PLAN]: body });
    expect(await checkPlans(dir, graniteBrief(base, head))).toEqual({ findings: [] });
  });

  it("passes a valid UTF-8 non-ASCII plan name", async () => {
    const { dir, base, head } = await pair({ [`${PLANS}2026-12-05-café.md`]: GOOD });
    expect(await checkPlans(dir, graniteBrief(base, head))).toEqual({ findings: [] });
  });
});

describe("checkPlans: the base tip", () => {
  async function diverged(
    onBase: Record<string, string>,
    onHead: Record<string, string>,
    common: Record<string, string> = {},
  ) {
    const dir = await repo();
    const root = await commit(dir, { [CODE]: "a\n", ...common });
    git(dir, "checkout", "-q", "-b", "head");
    const head = await commit(dir, { [CODE]: "h\n", ...onHead });
    git(dir, "checkout", "-q", "-b", "base", root);
    const base = await commit(dir, { "other.txt": "o\n", ...onBase });
    return { dir, base, head };
  }

  it("treats a path both branches add as a merged plan", async () => {
    const path = `${PLANS}x.md`;
    const { dir, base, head } = await diverged({ [path]: "base\n" }, { [path]: GOOD });
    expect(await checkPlans(dir, graniteBrief(base, head))).toEqual({
      findings: [fail(path, "mergedPlan")],
    });
  });

  it("adds a plan the base tip lacks, with and without a plans/ directory", async () => {
    for (const onBase of [{ [`${PLANS}y.md`]: "y\n" }, {} as Record<string, string>]) {
      const { dir, base, head } = await diverged(onBase, { [PLAN]: GOOD });
      expect(await checkPlans(dir, graniteBrief(base, head))).toEqual({ findings: [] });
    }
  });

  it("counts a file named *.md as added over a base holding a.md", async () => {
    const path = `${PLANS}*.md`;
    const { dir, base, head } = await pair({ [path]: GOOD }, { [`${PLANS}a.md`]: "a\n" });
    expect(await checkPlans(dir, graniteBrief(base, head))).toEqual({ findings: [] });
  });

  it("uses the merge base for the diff", async () => {
    const dir = await repo();
    const root = await commit(dir, { [CODE]: "a\n" });
    git(dir, "checkout", "-q", "-b", "head");
    const head = await commit(dir, { [CODE]: "h\n", [PLAN]: GOOD });
    git(dir, "checkout", "-q", "-b", "base", root);
    const base = await commit(dir, { [`${PLANS}y.md`]: "y\n", "later.go": "l\n" });
    expect(await checkPlans(dir, graniteBrief(base, head))).toEqual({ findings: [] });
  });
});

describe("checkPlans: the ls-tree condition", () => {
  it("skips ls-tree for code only, and for code plus an edit of a merged plan", async () => {
    const code = await pair({});
    const fakeA = await fakeGit(code.dir, {});
    expect(
      await checkPlans(code.dir, graniteBrief(code.base, code.head), { git: fakeA.git }),
    ).toEqual({ findings: [] });
    expect(await fakeA.calls()).not.toContain("ls-tree");

    const merged = await pair({ [PLAN]: `${GOOD}more\n` }, { [PLAN]: GOOD });
    const fakeB = await fakeGit(merged.dir, {});
    expect(
      await checkPlans(merged.dir, graniteBrief(merged.base, merged.head), { git: fakeB.git }),
    ).toEqual({ findings: [fail(PLAN, "mergedPlan")] });
    expect(await fakeB.calls()).not.toContain("ls-tree");
  });

  const many = (n: number) =>
    Object.fromEntries(Array.from({ length: n }, (_, i) => [`${PLANS}p${i}.md`, "p\n"]));

  it("runs one ls-tree for 100 added plans/ paths", async () => {
    const { dir, base, head } = await pair(many(100));
    const OUTCOME_100 = {
      findings: Object.keys(many(100)).sort().map((path) => fail(path, "moreThanOne")),
    };
    const fake = await fakeGit(dir, {});
    expect(await checkPlans(dir, graniteBrief(base, head), { git: fake.git })).toEqual(
      OUTCOME_100,
    );
    expect((await fake.calls()).filter((c) => c === "ls-tree")).toHaveLength(1);
  });

  it("fails on 101 without running ls-tree", async () => {
    const { dir, base, head } = await pair(many(101));
    const fake = await fakeGit(dir, {});
    expect(await checkPlans(dir, graniteBrief(base, head), { git: fake.git })).toEqual({
      failure: "plan check failed: too many added plans/ paths",
    });
    expect(await fake.calls()).not.toContain("ls-tree");
  });
});

describe("checkPlans: an empty diff", () => {
  it("returns no findings when the head equals the base", async () => {
    const dir = await repo();
    const base = await commit(dir, { [CODE]: "a\n" });
    const fake = await fakeGit(dir, {});
    expect(await checkPlans(dir, graniteBrief(base, base), { git: fake.git })).toEqual({
      findings: [],
    });
    expect(await fake.calls()).toEqual(["diff"]);
  });

  it("returns no findings when the diff prints nothing", async () => {
    const dir = await repo();
    const fake = await fakeGit(dir, { diff: {} });
    expect(await checkPlans(dir, graniteBrief("a", "b"), { git: fake.git })).toEqual({
      findings: [],
    });
    expect(await fake.calls()).toEqual(["diff"]);
  });
});

describe("checkPlans: deletes, edits and renames", () => {
  const baseFiles = { [PLAN]: GOOD };
  const mv = (dir: string) => {
    git(dir, "mv", PLAN, `${PLANS}2026-12-05-renamed.md`);
  };

  it("flags a deleted plan alone as planAlone", async () => {
    const dir = await repo();
    const base = await commit(dir, { [CODE]: "a\n", ...baseFiles });
    git(dir, "rm", "-q", PLAN);
    git(dir, "commit", "-q", "-m", "d");
    const head = git(dir, "rev-parse", "HEAD").trim();
    expect(await checkPlans(dir, graniteBrief(base, head))).toEqual({
      findings: [fail(PLAN, "planAlone")],
    });
  });

  it("flags a deleted plan beside a code edit as mergedPlan", async () => {
    const dir = await repo();
    const base = await commit(dir, { [CODE]: "a\n", ...baseFiles });
    git(dir, "rm", "-q", PLAN);
    await writeFile(join(dir, CODE), "b\n");
    git(dir, "add", CODE);
    git(dir, "commit", "-q", "-m", "d");
    const head = git(dir, "rev-parse", "HEAD").trim();
    expect(await checkPlans(dir, graniteBrief(base, head))).toEqual({
      findings: [fail(PLAN, "mergedPlan")],
    });
  });

  it("flags an edited plan beside a code edit as mergedPlan", async () => {
    const { dir, base, head } = await pair({ [PLAN]: `${GOOD}more\n` }, baseFiles);
    expect(await checkPlans(dir, graniteBrief(base, head))).toEqual({
      findings: [fail(PLAN, "mergedPlan")],
    });
  });

  it("flags an unchanged rename beside a code edit as exactly the old path", async () => {
    const dir = await repo();
    const base = await commit(dir, { [CODE]: "a\n", ...baseFiles });
    mv(dir);
    await writeFile(join(dir, CODE), "b\n");
    git(dir, "add", CODE);
    git(dir, "commit", "-q", "-m", "m");
    const head = git(dir, "rev-parse", "HEAD").trim();
    expect(await checkPlans(dir, graniteBrief(base, head))).toEqual({
      findings: [fail(PLAN, "mergedPlan")],
    });
  });

  it("passes a code-only edit", async () => {
    const { dir, base, head } = await pair({}, baseFiles);
    expect(await checkPlans(dir, graniteBrief(base, head))).toEqual({ findings: [] });
  });
});

describe("checkPlans: the default git calls", () => {
  it("runs four calls with the timeout, kill signal, env and buffers", async () => {
    const { dir, base, head } = await pair({ [PLAN]: GOOD });
    expect(await checkPlans(dir, graniteBrief(base, head))).toEqual({ findings: [] });
    const calls = recorder.mock.calls as [string, string[], Record<string, unknown>][];
    expect(calls).toHaveLength(4);
    expect(calls.map((c) => c[2].maxBuffer)).toEqual([
      DIFF_MAX_BUFFER,
      LS_TREE_MAX_BUFFER,
      CAT_FILE_MAX_BUFFER,
      PLAN_MAX_BYTES + 1,
    ]);
    for (const [, args, options] of calls) {
      expect(args.slice(0, 4)).toEqual(["-c", "core.fsmonitor=false", "-C", dir]);
      expect(options.timeout).toBe(GIT_TIMEOUT_MS);
      expect(options.killSignal).toBe("SIGKILL");
      expect(options.env).toEqual(gitEnv(process.env));
    }
    expect(calls[0]![1]).toEqual(
      expect.arrayContaining(["--no-renames", "--no-ext-diff", "--no-textconv"]),
    );
    expect(calls[1]![1]).toContain("--literal-pathspecs");
  });
});

describe("checkPlans: output it does not understand", () => {
  const diffFailure = "plan check failed: git diff output not understood";

  it.each([
    ["an odd field count", ":100644 100644 aa bb M\0a.go\0:100644 100644 aa bb M\0"],
    ["status U", ":100644 100644 aa bb U\0a.go\0"],
    ["mode 10064", ":100644 10064 aa bb M\0a.go\0"],
  ])("rejects a diff with %s", async (_name, stdout) => {
    const dir = await repo();
    const fake = await fakeGit(dir, { diff: { stdout } });
    expect(await checkPlans(dir, graniteBrief("a", "b"), { git: fake.git })).toEqual({
      failure: diffFailure,
    });
  });

  it.each([
    ["abc", "abc\n"],
    ["nothing", ""],
    ["21 digits", `${"1".repeat(21)}\n`],
  ])("rejects cat-file printing %s", async (_name, stdout) => {
    const { dir, base, head } = await pair({ [PLAN]: GOOD });
    const fake = await fakeGit(dir, { "cat-file": { stdout } });
    expect(await checkPlans(dir, graniteBrief(base, head), { git: fake.git })).toEqual({
      failure: "plan check failed: git cat-file output not understood",
    });
    expect(await fake.calls()).not.toContain("show");
  });

  it("treats a cat-file size of 2^64-1 as tooLarge without a show", async () => {
    const { dir, base, head } = await pair({ [PLAN]: GOOD });
    const fake = await fakeGit(dir, { "cat-file": { stdout: "18446744073709551615\n" } });
    expect(await checkPlans(dir, graniteBrief(base, head), { git: fake.git })).toEqual({
      findings: [fail(PLAN, "tooLarge")],
    });
    expect(await fake.calls()).not.toContain("show");
  });
});

describe("checkPlans: internal errors", () => {
  it("maps a throwing findings to internal", async () => {
    const { dir, base, head } = await pair({ [PLAN]: GOOD });
    const findings = () => {
      throw new Error("boom");
    };
    expect(await checkPlans(dir, graniteBrief(base, head), { findings })).toEqual({
      failure: "plan check failed: internal",
    });
  });
});

describe("checkPlans: git's failures", () => {
  const failed = (reason: string) => ({ failure: `plan check failed: ${reason}` });
  const ENTRY = (path: string) => `:100644 100644 ${"a".repeat(40)} ${"b".repeat(40)} A\0${path}\0`;
  const sleeps: Step = { sh: () => "exec sleep 30" };

  it("times out a sleeping git", async () => {
    const dir = await repo();
    const fake = await fakeGit(dir, { diff: sleeps });
    expect(await checkPlans(dir, graniteBrief("a", "b"), { git: fake.git, timeoutMs: 100 })).toEqual(
      failed("git diff timed out"),
    );
  });

  it("kills the timed-out process", async () => {
    const dir = await repo();
    const pidFile = join(dir, "pid");
    const fake = await fakeGit(dir, {
      diff: { sh: () => `echo $$ > '${pidFile}'; exec sleep 30` },
    });
    expect(await checkPlans(dir, graniteBrief("a", "b"), { git: fake.git, timeoutMs: 100 })).toEqual(
      failed("git diff timed out"),
    );
    const pid = Number((await readFile(pidFile, "utf8")).trim());
    let gone = false;
    for (let i = 0; i < 20 && !gone; i++) {
      try {
        process.kill(pid, 0);
        await new Promise((r) => setTimeout(r, 50));
      } catch (error) {
        gone = (error as NodeJS.ErrnoException).code === "ESRCH";
      }
    }
    expect(gone).toBe(true);
  });

  it("names the errno of a git that cannot start", async () => {
    const dir = await repo();
    expect(
      await checkPlans(dir, graniteBrief("a", "b"), { git: join(dir, "no-such-git") }),
    ).toEqual(failed("git diff could not start: ENOENT"));
  });

  it("keeps a code-less spawn error's message out of the reason", async () => {
    const dir = await repo();
    recorder.mockImplementationOnce(() =>
      Promise.reject(new Error("spawn git HEAD:docs/superpowers/plans/secret.md")),
    );
    expect(await checkPlans(dir, graniteBrief("a", "b"))).toEqual(failed("git diff could not start"));
    expect(recorder).toHaveBeenCalledTimes(1);
  });

  it.each(["ls-tree", "cat-file", "show"])("reports git %s exiting 3", async (sub) => {
    const { dir, base, head } = await pair({ [PLAN]: GOOD });
    const fake = await fakeGit(dir, { [sub]: { code: 3 } });
    expect(await checkPlans(dir, graniteBrief(base, head), { git: fake.git })).toEqual(
      failed(`git ${sub} exited 3`),
    );
  });

  it("reports a signal sent from outside", async () => {
    const { dir, base, head } = await pair({ [PLAN]: GOOD });
    const fake = await fakeGit(dir, { "ls-tree": { sh: () => "kill -TERM $$" } });
    expect(await checkPlans(dir, graniteBrief(base, head), { git: fake.git })).toEqual(
      failed("git ls-tree exited SIGTERM"),
    );
  });

  describe("output too large", () => {
    const bytes = (n: number, to = "") => ({ sh: () => `head -c ${n} /dev/zero | tr '\\0' x${to}` });

    it("fails a diff over a small maxBuffer", async () => {
      const { dir, base, head } = await pair({});
      expect(await checkPlans(dir, graniteBrief(base, head), { maxBuffer: 10 })).toEqual(
        failed("git diff output too large"),
      );
    });

    it("parses 8,000 code paths under the diff cap", async () => {
      const dir = await repo();
      const stdout = Array.from({ length: 8000 }, (_, i) =>
        ENTRY(`${"p".repeat(46)}${String(i).padStart(4, "0")}`).replace(" A\0", " M\0"),
      ).join("");
      const fake = await fakeGit(dir, { diff: { stdout } });
      expect(await checkPlans(dir, graniteBrief("a", "b"), { git: fake.git })).toEqual({
        findings: [],
      });
    });

    it("fails a diff of 16,777,217 bytes", async () => {
      const dir = await repo();
      const fake = await fakeGit(dir, { diff: { stdout: "x".repeat(16_777_217) } });
      expect(await checkPlans(dir, graniteBrief("a", "b"), { git: fake.git })).toEqual(
        failed("git diff output too large"),
      );
    });

    it("fails an ls-tree of 6,291,457 bytes and runs nothing after", async () => {
      const { dir, base, head } = await pair({ [PLAN]: GOOD });
      const fake = await fakeGit(dir, { "ls-tree": bytes(6_291_457) });
      expect(await checkPlans(dir, graniteBrief(base, head), { git: fake.git })).toEqual(
        failed("git ls-tree output too large"),
      );
      expect(await fake.calls()).toEqual(["diff", "ls-tree"]);
    });

    it("fails a cat-file of 65,537 bytes without a show", async () => {
      const { dir, base, head } = await pair({ [PLAN]: GOOD });
      const fake = await fakeGit(dir, { "cat-file": { stdout: "1".repeat(65_537) } });
      expect(await checkPlans(dir, graniteBrief(base, head), { git: fake.git })).toEqual(
        failed("git cat-file output too large"),
      );
      expect(await fake.calls()).not.toContain("show");
    });

    it("fails an ls-tree of 6,291,457 bytes on stderr alone", async () => {
      vi.spyOn(console, "error").mockImplementation(() => {});
      const { dir, base, head } = await pair({ [PLAN]: GOOD });
      const fake = await fakeGit(dir, { "ls-tree": bytes(6_291_457, " >&2") });
      expect(await checkPlans(dir, graniteBrief(base, head), { git: fake.git })).toEqual(
        failed("git ls-tree output too large"),
      );
    });

    it("fails a 1 MiB plan holding one 0xFF byte", async () => {
      const body = Buffer.concat([Buffer.from(pad(GOOD, PLAN_MAX_BYTES - 1)), Buffer.from([0xff])]);
      expect(body.length).toBe(PLAN_MAX_BYTES);
      const { dir, base, head } = await pair({ [PLAN]: body });
      expect(await checkPlans(dir, graniteBrief(base, head))).toEqual(
        failed("git show output too large"),
      );
    });
  });

  it("reports E2BIG for a 131,072-byte path", async () => {
    const dir = await repo();
    const path = `${PLANS}${"a".repeat(131_046)}.md`;
    expect(path).toHaveLength(131_072);
    const fake = await fakeGit(dir, { diff: { stdout: ENTRY(path) } });
    expect(await checkPlans(dir, graniteBrief("a", "b"), { git: fake.git })).toEqual(
      failed("git ls-tree could not start: E2BIG"),
    );
  });

  describe("git's stderr line", () => {
    const stderrLines = (spy: { mock: { calls: unknown[][] } }) =>
      spy.mock.calls.map((c) => String(c[0]));

    it("logs one sanitized first line", async () => {
      const dir = await repo();
      const spy = vi.spyOn(console, "error").mockImplementation(() => {});
      const fake = await fakeGit(dir, {
        diff: { stderr: "fatal: docs/superpowers/plans/##[error]x\nsecond line\n", code: 1 },
      });
      await checkPlans(dir, graniteBrief("a", "b"), { git: fake.git });
      const lines = stderrLines(spy);
      expect(lines).toHaveLength(1);
      expect(lines[0]).toMatch(/^git diff stderr: /);
      expect(lines[0]).not.toContain("\n");
      expect(lines[0]).not.toMatch(/^::/);
      expect(lines[0]).not.toContain("##[");
      expect(lines[0]).not.toContain("second line");
    });

    it("cuts a 300-character first line to 200 after shownPath", async () => {
      const dir = await repo();
      const spy = vi.spyOn(console, "error").mockImplementation(() => {});
      const fake = await fakeGit(dir, { diff: { stderr: `${"y".repeat(300)}\n`, code: 1 } });
      await checkPlans(dir, graniteBrief("a", "b"), { git: fake.git });
      const lines = stderrLines(spy);
      expect(lines).toEqual([`git diff stderr: ${JSON.stringify("y".repeat(300)).slice(0, 200)}`]);
    });
  });
});

describe("withPlanHazards and mergePlanFindings", () => {
  const B = { role: "granite-chief" as const, prefix: "GOAL", headSha: "head26" };
  const clear = (over: Record<string, unknown> = {}) => ({
    role: "granite-chief",
    headSha: "head26",
    status: "clear",
    hazards: [] as unknown[],
    summary: "Fits the design.",
    ...over,
  });
  const hz = (id: string) => ({ id, title: "t", detail: "d" });
  const f = (path = PLAN): Finding => ({ path, reason: REASONS.specForm });
  const many = (n: number) => Array.from({ length: n }, (_v, i) => f(`${PLANS}p${i}.md`));
  const rejected = (field: string) => new RegExp(`^plan check: merged verdict rejected: ${field}`);
  const hazardsOf = (v: unknown) => (v as { hazards: { id: string; title: string; detail: string }[] }).hazards;
  const summaryOf = (v: unknown) => (v as { summary: string }).summary;
  const sentence = (n: number) => ` Plan check: ${n} plan file hazard(s) added by the forwarder.`;
  const merged = (verdict: unknown, findings: Finding[]) => {
    const result = mergePlanFindings(verdict, findings, B);
    if (!("verdict" in result)) throw new Error(result.failure);
    return result.verdict;
  };
  const LONE_SURROGATE = /[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/;
  const tail =
    " Raised by the forwarder's plan check (basetobase/forwarder/src/plans.ts), not by the agent. The form is in plugins/standard/rules.md.";

  it("adds one hazard for one finding", () => {
    expect(withPlanHazards(clear(), [f()], B)).toEqual({
      ...clear(),
      status: "hazards",
      hazards: [
        {
          id: "GOAL-1",
          title: 'Plan file: "docs/superpowers/plans/2026-12-03-sign-in.md"',
          detail: `${REASONS.specForm} Path: "docs/superpowers/plans/2026-12-03-sign-in.md".${tail}`,
        },
      ],
      summary: `Fits the design.${sentence(1)}`,
    });
  });

  it("numbers the new hazard after GOAL-1 and GOAL-3", () => {
    const v = clear({ status: "hazards", hazards: [hz("GOAL-1"), hz("GOAL-3")] });
    const out = withPlanHazards(v, [f()], B);
    expect(hazardsOf(out).map((h) => h.id)).toEqual(["GOAL-1", "GOAL-3", "GOAL-4"]);
  });

  it("returns its input for no findings", () => {
    const v = clear();
    expect(withPlanHazards(v, [], B)).toBe(v);
  });

  it.each([
    ["no hazards key", { role: "granite-chief", headSha: "head26", status: "clear", summary: "s" }],
    ["a string", "x"],
    ["null", null],
  ])("returns %s unchanged", (_n, v) => {
    expect(withPlanHazards(v, [f()], B)).toBe(v);
  });

  it.each([
    ["summary 5", clear({ summary: 5 })],
    ["summary null", clear({ summary: null })],
    ["summary missing", (() => { const v = clear(); delete (v as Record<string, unknown>).summary; return v; })()],
    ["hazards a string", clear({ hazards: "x" })],
  ])("rejects %s", (_n, v) => {
    expect(withPlanHazards(v, [f()], B)).toBe(v);
    expect(mergePlanFindings(v, [f()], B)).toEqual({ failure: expect.stringMatching(rejected("(summary|hazards)")) });
  });

  it.each([["null", [null]], ["3", [3]]])("rejects a hazard that is %s", (_n, hazards) => {
    const v = clear({ status: "hazards", hazards });
    expect(() => withPlanHazards(v, [f()], B)).not.toThrow();
    expect(withPlanHazards(v, [f()], B)).toBe(v);
    expect(mergePlanFindings(v, [f()], B)).toEqual({ failure: expect.stringMatching(rejected("hazards\\[0\\]")) });
  });

  it.each([
    ["a 1,001-character summary", clear({ summary: "x".repeat(1001) })],
    ["an empty summary", clear({ summary: "" })],
    ["status bogus", clear({ status: "bogus" })],
  ])("rejects %s", (_n, v) => {
    expect(withPlanHazards(v, [f()], B)).toBe(v);
    expect(mergePlanFindings(v, [f()], B)).toEqual({ failure: expect.stringMatching(rejected("(summary|status)")) });
  });

  it("adds one hazard to 1,000,000", () => {
    const hazards = Array.from({ length: 1_000_000 }, (_v, i) => hz(`GOAL-${i + 1}`));
    const out = hazardsOf(withPlanHazards(clear({ status: "hazards", hazards }), [f()], B));
    expect(out).toHaveLength(1_000_001);
    expect(out[1_000_000]!.id).toBe("GOAL-1000001");
    expect(out[1_000_000]!.title.startsWith("Plan file: ")).toBe(true);
  }, 30_000);

  describe("folding", () => {
    const foldedOf = (out: unknown, more: number) => {
      const hazards = hazardsOf(out);
      expect(hazards.map((h) => h.id)).toEqual(Array.from({ length: 20 }, (_v, i) => `GOAL-${i + 1}`));
      expect(hazards.map((h) => h.title)).toEqual([
        ...Array.from({ length: 19 }, (_v, i) => `Plan file: "${PLANS}p${i}.md"`),
        `Plan file: ${more} more`,
      ]);
    };

    it("adds 20 findings as 20 hazards", () => {
      const out = hazardsOf(withPlanHazards(clear(), many(20), B));
      expect(out).toHaveLength(20);
      expect(out.some((h) => h.title.endsWith("… more") || / more$/.test(h.title))).toBe(false);
    });

    it("folds 21 findings into 19 and one more", () => {
      const verdict = withPlanHazards(clear(), many(21), B);
      foldedOf(verdict, 2);
      const out = hazardsOf(verdict);
      expect(out).toHaveLength(20);
      expect(out[18]!.title).not.toMatch(/ more$/);
      expect(out[19]!.title).toBe("Plan file: 2 more");
      expect(out[19]!.detail).toContain("the job log lists up to 100");
      expect(out[19]!.detail).toBe(
        `2 more plan files fail the plan check; the job log lists up to 100.${tail}`,
      );
    });

    it("counts the hazards added, not the findings, in the summary", () => {
      const out = withPlanHazards(clear(), many(25), B);
      const hazards = hazardsOf(out);
      expect(hazards).toHaveLength(20);
      expect(hazards[19]!.title).toBe("Plan file: 6 more");
      foldedOf(out, 6);
      expect(summaryOf(out)).toContain("Plan check: 20 plan file hazard(s) added by the forwarder.");
    });
  });

  it("leaves its input verdict and findings unchanged and returns a new object", () => {
    const verdict = clear({ status: "hazards", hazards: [hz("GOAL-3")] });
    const findings = many(21);
    const verdictBefore = structuredClone(verdict);
    const findingsBefore = structuredClone(findings);
    const out = withPlanHazards(verdict, findings, B);
    expect(out).not.toBe(verdict);
    expect(hazardsOf(out)).not.toBe(verdict.hazards);
    expect(hazardsOf(out)).toHaveLength(21);
    expect(verdict).toEqual(verdictBefore);
    expect(findings).toEqual(findingsBefore);
  });

  describe("ids", () => {
    const idsAfter = (existing: string[], count = 1) => {
      const v = clear({ status: "hazards", hazards: existing.map(hz) });
      const ids = hazardsOf(withPlanHazards(v, many(count), B)).map((h) => h.id);
      expect(new Set(ids).size).toBe(ids.length);
      return ids;
    };

    it.each([
      ["GOAL-9007199254740993", "GOAL-9007199254740994"],
      ["GOAL-12345678901234567890123", "GOAL-12345678901234567890124"],
      ["GOAL-007", "GOAL-8"],
      ["GOAL-0", "GOAL-1"],
      ["GOAL-999", "GOAL-1000"],
    ])("numbers after %s as %s", (existing, next) => {
      expect(idsAfter([existing]).at(-1)).toBe(next);
    });

    it("counts up across several new hazards", () => {
      expect(idsAfter(["GOAL-9"], 3)).toEqual(["GOAL-9", "GOAL-10", "GOAL-11", "GOAL-12"]);
    });

    it("rejects GOAL-x beside GOAL-2", () => {
      const v = clear({ status: "hazards", hazards: [hz("GOAL-x"), hz("GOAL-2")] });
      expect(withPlanHazards(v, [f()], B)).toBe(v);
      expect(mergePlanFindings(v, [f()], B)).toEqual({ failure: expect.stringMatching(rejected("hazards\\[0\\]")) });
    });

    it("carries a 1,000,000-digit id in under 100 ms", () => {
      const v = clear({ status: "hazards", hazards: [hz(`GOAL-${"9".repeat(1_000_000)}`)] });
      const start = performance.now();
      const out = withPlanHazards(v, [f()], B);
      expect(performance.now() - start).toBeLessThan(100);
      expect(hazardsOf(out)[1]!.id).toBe(`GOAL-1${"0".repeat(1_000_000)}`);
    });
  });

  describe("the agent's extra fields", () => {
    const extra = () =>
      clear({ note: "kept", status: "hazards", hazards: [{ ...hz("GOAL-1"), extra: "kept too" }] });

    it("keeps a top-level field and a hazard field through withPlanHazards", () => {
      const out = withPlanHazards(extra(), [f()], B) as { note: string };
      expect(out.note).toBe("kept");
      expect(hazardsOf(out)[0]).toEqual({ ...hz("GOAL-1"), extra: "kept too" });
      expect(hazardsOf(out)).toHaveLength(2);
    });

    it("keeps them in mergePlanFindings' verdict", () => {
      const out = merged(extra(), [f()]) as { note: string };
      expect(out.note).toBe("kept");
      expect(hazardsOf(out)[0]).toEqual({ ...hz("GOAL-1"), extra: "kept too" });
      expect(hazardsOf(out)[1]!.id).toBe("GOAL-2");
    });
  });

  describe("mergePlanFindings", () => {
    it("returns the verdict holding the plan hazard", () => {
      const out = mergePlanFindings(clear(), [f()], B);
      expect(out).toEqual({ verdict: expect.objectContaining({ status: "hazards" }) });
      expect(hazardsOf((out as { verdict: unknown }).verdict)).toHaveLength(1);
    });

    it.each([
      ["FUN-1", clear({ status: "hazards", hazards: [hz("FUN-1")] })],
      ["GOAL-x", clear({ status: "hazards", hazards: [hz("GOAL-x")] })],
      ["null", clear({ status: "hazards", hazards: [null] })],
      ["3", clear({ status: "hazards", hazards: [3] })],
    ])("rejects an agent hazard %s", (_n, v) => {
      expect(mergePlanFindings(v, [f()], B)).toEqual({ failure: expect.stringMatching(rejected("hazards\\[0\\]")) });
    });
  });

  describe("summaries", () => {
    it("appends the sentence to a short summary", () => {
      expect(summaryOf(merged(clear(), [f()]))).toBe(`Fits the design.${sentence(1)}`);
    });

    it("cuts a 1,000-character summary to exactly 1000", () => {
      const agent = "a".repeat(1000);
      const out = summaryOf(merged(clear({ summary: agent }), [f()]));
      expect(out).toHaveLength(1000);
      const cut = SUMMARY_MAX - sentence(1).length - 1;
      expect(out).toBe(`${agent.slice(0, cut)}…${sentence(1)}`);
    });

    it.each([
      ["inside a pair", 0],
      ["after a whole pair", 1],
    ])("keeps the cut well formed when it lands %s", (_n, shift) => {
      const cut = SUMMARY_MAX - sentence(1).length - 1;
      // the pair starts at cut - 1 (cut lands inside it) or at cut - 2 (cut lands just after it)
      const start = cut - 1 - shift;
      const agent = "a".repeat(start) + "😀".repeat(3) + "b".repeat(1000 - start - 6);
      expect(agent.length).toBe(1000);
      const out = summaryOf(merged(clear({ summary: agent }), [f()]));
      expect(LONE_SURROGATE.test(out)).toBe(false);
      expect(out.length).toBeLessThanOrEqual(1000);
      expect(out).toContain(`…${sentence(1)}`);
      expect(out.endsWith(sentence(1))).toBe(true);
    });
  });

  describe("titles", () => {
    const title = (path: string) => hazardsOf(merged(clear(), [f(path)]))[0]!.title;

    it("has no line break for a path holding a newline", () => {
      expect(title(`${PLANS}a\nb\r.md`)).not.toMatch(/[\n\r]/);
    });

    it("shows U+2028 and U+202E as escapes", () => {
      const t = title(`${PLANS}a\u2028b\u202e.md`);
      expect(t).toContain("\\u2028");
      expect(t).toContain("\\u202e");
    });

    it("has no ##[", () => {
      expect(title(`${PLANS}##[error title=x].md`)).not.toContain("##[");
    });

    it("keeps a 120-character title whole and cuts a 121-character one", () => {
      expect(title("a".repeat(107))).toHaveLength(120);
      expect(title("a".repeat(107))).not.toContain("…");
      const cut = title("a".repeat(108));
      expect(cut).toHaveLength(120);
      expect(cut.endsWith("…")).toBe(true);
    });

    it("cuts a 300-character path to 120", () => {
      const t = title("a".repeat(300));
      expect(t).toHaveLength(120);
      expect(t.endsWith("…")).toBe(true);
    });

    it("shows U+FFFD as an escape", () => {
      expect(title(`${PLANS}\ufffd.md`)).toBe('Plan file: "docs/superpowers/plans/\\ufffd.md"');
    });
  });

  describe("details", () => {
    const detail = (path: string) => hazardsOf(merged(clear(), [f(path)]))[0]!.detail;
    const pathPart = (d: string) => {
      const from = d.indexOf(" Path: ") + " Path: ".length;
      return d.slice(from, d.length - `.${tail}`.length);
    };

    it.each([
      ["2,000 ASCII characters", "a".repeat(2000)],
      ["1,000 of é", "é".repeat(1000)],
    ])("holds a path of %s to 1,300 characters", (_n, path) => {
      const d = detail(path);
      expect(d.length).toBeLessThanOrEqual(1300);
      expect(pathPart(d).endsWith("…")).toBe(true);
      expect(mergePlanFindings(clear(), [f(path)], B)).toEqual({ verdict: expect.anything() });
    });

    it("keeps a 1,000-character path part whole", () => {
      const p = pathPart(detail("a".repeat(998)));
      expect(p).toHaveLength(1000);
      expect(p.endsWith("…")).toBe(false);
    });

    it("cuts a 1,001-character path part to 1,000 ending …", () => {
      const p = pathPart(detail("a".repeat(999)));
      expect(p).toHaveLength(1000);
      expect(p.endsWith("…")).toBe(true);
    });
  });
});
