import { execFile } from "node:child_process";
import { promisify } from "node:util";
import type { AgentBrief } from "../../shared/src/types.ts";
import { errnoCode } from "./errno.ts";
import {
  LOG_PATH_MAX,
  PLAN_DIR,
  PLAN_MAX_BYTES,
  PLAN_ROLE,
  designOf,
  planCandidate,
  planFindings,
  shownPath,
  type Change,
  type Finding,
  type PlanRead,
} from "./plan-rules.ts";

export const MAX_ADDED_PLAN_PATHS = 100;
export const GIT_TIMEOUT_MS = 60_000;
export const DIFF_MAX_BUFFER = 16_777_216;
export const LS_TREE_MAX_BUFFER = 6_291_456;
export const CAT_FILE_MAX_BUFFER = 65_536;

export type PlanCheckOptions = {
  timeoutMs?: number;
  git?: string;
  maxBuffer?: number;
  findings?: typeof planFindings;
};

const run = promisify(execFile);

// Only what git needs: no token or credential of the forwarder reaches a repository's hooks or filters.
export function gitEnv(env: NodeJS.ProcessEnv): NodeJS.ProcessEnv {
  const out: NodeJS.ProcessEnv = {};
  if (env.PATH !== undefined) out.PATH = env.PATH;
  if (env.HOME !== undefined) out.HOME = env.HOME;
  return {
    ...out,
    GIT_CONFIG_NOSYSTEM: "1",
    GIT_CONFIG_GLOBAL: "/dev/null",
    GIT_TERMINAL_PROMPT: "0",
    LC_ALL: "C",
  };
}

class PlanCheckFailure extends Error {}

// The failure's reason, from the error shapes execFile throws: never its message, which can quote a path.
function gitFailure(sub: string, error: unknown): string {
  const e = (error ?? {}) as { code?: unknown; killed?: unknown; signal?: unknown };
  if (e.code === "ERR_CHILD_PROCESS_STDIO_MAXBUFFER") return `git ${sub} output too large`;
  if (e.killed === true) return `git ${sub} timed out`;
  if (typeof e.code === "number") return `git ${sub} exited ${e.code}`;
  if (typeof e.signal === "string" && e.signal !== "") return `git ${sub} exited ${e.signal}`;
  const code = errnoCode(error);
  return code === undefined ? `git ${sub} could not start` : `git ${sub} could not start: ${code}`;
}

function logStderr(sub: string, error: unknown): void {
  const stderr = (error as { stderr?: unknown } | null)?.stderr;
  if (typeof stderr !== "string") return;
  const first = stderr.split("\n")[0]!;
  if (first === "") return;
  console.error(`git ${sub} stderr: ${shownPath(first).slice(0, LOG_PATH_MAX)}`);
}

const DIFF_META = /^:[0-7]{6} ([0-7]{6}) [0-9a-f]+ [0-9a-f]+ ([AMDT])$/;

export async function checkPlans(
  repoDir: string,
  brief: AgentBrief,
  options: PlanCheckOptions = {},
): Promise<{ findings: Finding[] } | { failure: string }> {
  try {
    return { findings: await findingsOf(repoDir, brief, options) };
  } catch (error) {
    return {
      failure: `plan check failed: ${error instanceof PlanCheckFailure ? error.message : "internal"}`,
    };
  }
}

async function findingsOf(
  repoDir: string,
  brief: AgentBrief,
  options: PlanCheckOptions,
): Promise<Finding[]> {
  if (brief.role !== PLAN_ROLE) return [];
  const git = async (args: string[], cap: number): Promise<string> => {
    const sub = args.find((a) => !a.startsWith("-"))!;
    try {
      const { stdout } = await run(
        options.git ?? "git",
        ["-c", "core.fsmonitor=false", "-C", repoDir, ...args],
        {
          env: gitEnv(process.env),
          timeout: options.timeoutMs ?? GIT_TIMEOUT_MS,
          killSignal: "SIGKILL",
          maxBuffer: options.maxBuffer ?? cap,
          encoding: "utf8",
        },
      );
      return stdout;
    } catch (error) {
      logStderr(sub, error);
      throw new PlanCheckFailure(gitFailure(sub, error));
    }
  };

  const fields = (
    await git(
      ["diff", "-z", "--raw", "--no-abbrev", "--no-renames", "--no-ext-diff", "--no-textconv",
        `${brief.baseSha}...${brief.headSha}`],
      DIFF_MAX_BUFFER,
    )
  ).split("\0");
  if (fields[fields.length - 1] === "") fields.pop();
  if (fields.length % 2 !== 0) throw new PlanCheckFailure("git diff output not understood");
  const raw: { path: string; status: string; mode: string }[] = [];
  for (let i = 0; i < fields.length; i += 2) {
    const meta = DIFF_META.exec(fields[i]!);
    if (!meta) throw new PlanCheckFailure("git diff output not understood");
    raw.push({ path: fields[i + 1]!, mode: meta[1]!, status: meta[2]! });
  }
  if (raw.length === 0) return [];

  const addedUnderPlans = raw.filter((r) => r.status === "A" && r.path.startsWith(PLAN_DIR));
  if (addedUnderPlans.length > MAX_ADDED_PLAN_PATHS) {
    throw new PlanCheckFailure("too many added plans/ paths");
  }
  const toList = addedUnderPlans.map((r) => r.path).filter((path) => !path.includes("\ufffd"));
  const onBase = new Set<string>();
  if (toList.length > 0) {
    const listing = await git(
      ["--literal-pathspecs", "ls-tree", "-r", "-z", "--name-only", brief.baseSha, "--", ...toList],
      LS_TREE_MAX_BUFFER,
    );
    for (const path of listing.split("\0")) if (path !== "") onBase.add(path);
  }
  const changes: Change[] = raw.map(({ path, status, mode }) => ({
    path,
    mode,
    added: status === "A" && !onBase.has(path),
  }));

  const candidate = planCandidate(changes);
  let plan: PlanRead | undefined;
  if (candidate !== undefined) {
    const object = `${brief.headSha}:${candidate}`;
    const size = await git(["cat-file", "-s", object], CAT_FILE_MAX_BUFFER);
    if (!/^\d{1,20}\n$/.test(size)) throw new PlanCheckFailure("git cat-file output not understood");
    const bytes = Number(size.trim());
    plan = { path: candidate, bytes };
    if (bytes <= PLAN_MAX_BYTES) {
      plan.text = await git(["show", object], PLAN_MAX_BYTES + 1);
    }
  }
  return (options.findings ?? planFindings)(designOf(brief.goal), changes, plan);
}
