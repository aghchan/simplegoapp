import { execFileSync, execFile } from "node:child_process";
import { chmodSync } from "node:fs";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { promisify } from "node:util";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AgentBrief } from "../../shared/src/types.ts";
import { PLAN_MAX_BYTES, REASONS, planFindings } from "../src/plan-rules.ts";
import {
  CAT_FILE_MAX_BUFFER,
  DIFF_MAX_BUFFER,
  GIT_TIMEOUT_MS,
  LS_TREE_MAX_BUFFER,
  MAX_ADDED_PLAN_PATHS,
  checkPlans,
  gitEnv,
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

type Step = { stdout?: string; stderr?: string; code?: number };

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
    cases.push(`  ${sub}) cat '${out}'; cat '${err}' >&2; exit ${step.code ?? 0} ;;`);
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
