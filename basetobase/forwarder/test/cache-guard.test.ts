import { spawnSync } from "node:child_process";
import { existsSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterAll, describe, expect, it } from "vitest";
import { readWorkflow } from "../../shared/test/workflow-yaml.ts";

const dir = new URL("../cache-guard/", import.meta.url);
const action = readWorkflow(new URL("action.yml", dir));
const runs = (action.value as { runs?: { using?: unknown; main?: unknown } }).runs ?? {};
const cwd = mkdtempSync(join(tmpdir(), "cache-guard-"));
afterAll(() => rmSync(cwd, { recursive: true, force: true }));

describe("cache-guard action.yml", () => {
  it("is a node24 action running main.ts", () => {
    expect(action.problems).toEqual([]);
    expect(runs.using).toBe("node24");
    expect(runs.main).toBe("main.ts");
  });

  it("names a main file that exists", () => {
    expect(existsSync(new URL(String(runs.main), dir))).toBe(true);
  });
});

function run(mode: string | undefined) {
  const env = { ...process.env };
  delete env.ACTIONS_CACHE_MODE;
  if (mode !== undefined) env.ACTIONS_CACHE_MODE = mode;
  const main = fileURLToPath(new URL(String(runs.main), dir));
  const result = spawnSync(process.execPath, [main], { cwd, env, encoding: "utf8" });
  return { status: result.status, lines: result.stdout.split("\n") };
}

describe("cache-guard main.ts", () => {
  it("passes for exactly none", () => {
    const r = run("none");
    expect(r.status).toBe(0);
    expect(r.lines[0]).toBe("cache mode: none");
  });

  const failing: [string, string | undefined, string][] = [
    ["read", "read", "cache mode: read"],
    ["write", "write", "cache mode: write"],
    ["write-only", "write-only", "cache mode: write-only"],
    ["empty", "", "cache mode: "],
    ["None", "None", "cache mode: None"],
    [" none", " none", "cache mode:  none"],
    ["unset", undefined, "cache mode: (unset)"],
  ];
  it.each(failing)("fails for %s", (_label, mode, first) => {
    const r = run(mode);
    expect(r.status).toBe(1);
    expect(r.lines[0]).toBe(first);
    expect(r.lines.some((l) => l.startsWith("::error::"))).toBe(true);
  });
});
