import { describe, expect, it } from "vitest";
import { parseWorkflow, readWorkflow, type Workflow } from "../../shared/test/workflow-yaml.ts";

const file = new URL("../../../.github/workflows/basetobase-cache-purge.yml", import.meta.url);
const real = readWorkflow(file);

type Obj = Record<string, unknown>;
const obj = (v: unknown): Obj => (v !== null && typeof v === "object" && !Array.isArray(v) ? (v as Obj) : {});
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

const CHECKOUT = "actions/checkout@d23441a48e516b6c34aea4fa41551a30e30af803";
const SETUP_NODE = "actions/setup-node@249970729cb0ef3589644e2896645e5dc5ba9c38";
// The run step's whole environment: no other name, so PURGE_DRY_RUN is never set, and M is the
// commit pushed.
const RUN_ENV = { GITHUB_TOKEN: "${{ secrets.GITHUB_TOKEN }}", PURGE_SHA: "${{ github.sha }}" };
const byKey = (v: unknown) => Object.entries(obj(v)).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0));

function purgeWorkflowProblems(workflow: Workflow): string[] {
  const found = [...workflow.problems];
  const top = obj(workflow.value);
  const on = top.on;
  if (on === null || typeof on !== "object" || Array.isArray(on) || !same(Object.keys(on), ["push"])) {
    found.push("on is not a map whose only key is push");
  } else {
    const push = obj(obj(on).push);
    if (!same(push.branches, ["main"])) found.push("push branches are not exactly main");
    const paths = [
      ".github/workflows/basetobase-agent.yml",
      ".github/workflows/basetobase-cache-purge.yml",
      "basetobase/scripts/src/cache-purge*.ts",
    ];
    if (!same(push.paths, paths)) found.push("push paths are not exactly the three");
    if (!same(Object.keys(push).sort(), ["branches", "paths"])) found.push("push has keys besides branches and paths");
  }
  if (!same(top.permissions, { actions: "write", contents: "read" })) found.push("permissions are not actions write, contents read");
  if (top["cache-mode"] !== "none") found.push("top-level cache-mode is not the string none");
  if (Object.hasOwn(top, "concurrency")) found.push("top level has concurrency");
  // The run step's env is the purge's only environment: one at a wider level reaches it too.
  if (Object.hasOwn(top, "env")) found.push("top level has env");
  const jobs = obj(top.jobs);
  if (!same(Object.keys(jobs), ["purge"])) found.push("jobs is not exactly purge");
  for (const [name, job] of Object.entries(jobs)) {
    if (Object.hasOwn(obj(job), "permissions")) found.push(`job ${name} has permissions`);
    if (Object.hasOwn(obj(job), "cache-mode")) found.push(`job ${name} has its own cache-mode`);
    if (Object.hasOwn(obj(job), "concurrency")) found.push(`job ${name} has concurrency`);
    if (Object.hasOwn(obj(job), "env")) found.push(`job ${name} has env`);
  }
  const purge = obj(jobs.purge);
  if (purge["timeout-minutes"] !== 330) found.push("timeout-minutes is not 330");
  const steps = list(purge.steps).map(obj);
  const uses = steps.flatMap((s) => (typeof s.uses === "string" ? [s.uses] : []));
  if (!same(uses, [CHECKOUT, SETUP_NODE])) found.push("uses are not exactly the two pins");
  const lines = workflow.text.split("\n");
  if (!lines.some((l) => l.includes(`uses: ${CHECKOUT} # v6.1.0`))) found.push("checkout line lacks # v6.1.0");
  if (!lines.some((l) => l.includes(`uses: ${SETUP_NODE} # v6.5.0`))) found.push("setup-node line lacks # v6.5.0");
  const withOf = (name: string) => obj(steps.find((s) => s.uses === name)?.with);
  const checkout = withOf(CHECKOUT);
  if (checkout["fetch-depth"] !== 0 || checkout["persist-credentials"] !== false) {
    found.push("checkout is not fetch-depth 0 with persist-credentials false");
  }
  const runs = steps.filter((s) => Object.hasOwn(s, "run"));
  if (runs.length !== 1 || runs[0]?.run !== "node scripts/src/cache-purge.ts") found.push("the one run step is not the purge");
  if (!same(byKey(runs[0]?.env), byKey(RUN_ENV))) found.push("run env is not exactly GITHUB_TOKEN and PURGE_SHA, with their values");
  return found;
}

const lineOf = (text: string, exact: string): number => {
  const at = text.split("\n").flatMap((l, i) => (l === exact ? [i] : []));
  if (at.length !== 1) throw new Error(`expected one line equal to ${JSON.stringify(exact)}, found ${at.length}`);
  return at[0] ?? -1;
};
const edit = (text: string, f: (lines: string[]) => void): string => {
  const lines = text.split("\n");
  f(lines);
  return lines.join("\n");
};
const insertAfter = (text: string, exact: string, ...add: string[]) =>
  edit(text, (l) => l.splice(lineOf(text, exact) + 1, 0, ...add));
const insertBefore = (text: string, exact: string, ...add: string[]) =>
  edit(text, (l) => l.splice(lineOf(text, exact), 0, ...add));
const deleteLine = (text: string, exact: string) => edit(text, (l) => void l.splice(lineOf(text, exact), 1));
const replaceLine = (text: string, exact: string, to: string) => edit(text, (l) => void (l[lineOf(text, exact)] = to));

const BS = String.fromCharCode(92);
const ON = "on:";
const PURGE = "  purge:";
const PATHS_LAST = "      - basetobase/scripts/src/cache-purge*.ts";
const PERMISSIONS = ["permissions:", "  actions: write", "  contents: read"];
const CHECKOUT_LINE = `      - uses: ${CHECKOUT} # v6.1.0`;
const PURGE_SHA = "          PURGE_SHA: ${{ github.sha }}";

describe("basetobase-cache-purge.yml", () => {
  it("passes its checks", () => {
    expect(purgeWorkflowProblems(real)).toEqual([]);
  });

  const rows: [string, (t: string) => string][] = [
    ["workflow_dispatch", (t) => insertAfter(t, ON, "  workflow_dispatch:")],
    ["pull_request", (t) => insertAfter(t, ON, "  pull_request:")],
    [
      "escaped event",
      (t) => {
        const out = insertAfter(t, ON, `  "workflow${BS}u005fdispatch":`);
        expect(out).toContain(`${BS}u005fdispatch`);
        return out;
      },
    ],
    [
      "plain string",
      (t) => {
        const at = lineOf(t, ON);
        const end = lineOf(t, PERMISSIONS[0] ?? "");
        return edit(t, (l) => void l.splice(at, end - at, "on: push"));
      },
    ],
    ["fourth path", (t) => insertAfter(t, PATHS_LAST, "      - basetobase/scripts/src/ci-exec.ts")],
    [
      "write-all",
      (t) => {
        const at = lineOf(t, PERMISSIONS[0] ?? "");
        return edit(t, (l) => void l.splice(at, PERMISSIONS.length, "permissions: write-all"));
      },
    ],
    ["contents: write", (t) => replaceLine(t, "  contents: read", "  contents: write")],
    ["job permissions", (t) => insertAfter(t, PURGE, "    permissions:", "      actions: write")],
    ["key removed", (t) => deleteLine(t, "cache-mode: none")],
    ["job key", (t) => insertAfter(t, PURGE, "    cache-mode: write")],
    ["concurrency", (t) => insertBefore(t, "jobs:", "concurrency: basetobase-cache-purge")],
    ["unpinned", (t) => replaceLine(t, CHECKOUT_LINE, "      - uses: actions/checkout@v6")],
    ["timeout", (t) => replaceLine(t, "    timeout-minutes: 330", "    timeout-minutes: 360")],
    ["dry run", (t) => insertAfter(t, PURGE_SHA, '          PURGE_DRY_RUN: "1"')],
    ["workflow env", (t) => insertBefore(t, "jobs:", "env:", '  PURGE_DRY_RUN: "1"')],
    ["job env", (t) => insertAfter(t, PURGE, "    env:", '      PURGE_DRY_RUN: "1"')],
    ["sha before the push", (t) => replaceLine(t, PURGE_SHA, "          PURGE_SHA: ${{ github.event.before }}")],
  ];
  it.each(rows)("purgeWorkflowProblems fails: %s", (_name, mutate) => {
    const text = mutate(real.text);
    expect(text).not.toBe(real.text);
    expect(purgeWorkflowProblems(parseWorkflow(text))).not.toEqual([]);
  });
});
