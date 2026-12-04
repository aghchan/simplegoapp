import { describe, expect, it } from "vitest";
import { codeLines, parseWorkflow, readWorkflow, type Workflow } from "../../shared/test/workflow-yaml.ts";

const file = new URL("../../../.github/workflows/basetobase-agent.yml", import.meta.url);
const real = readWorkflow(file);

type Obj = Record<string, unknown>;
const obj = (v: unknown): Obj => (v !== null && typeof v === "object" && !Array.isArray(v) ? (v as Obj) : {});
const steps = (w: Workflow): Obj[] => {
  const s = obj(obj(obj(w.value).jobs).agent).steps;
  return Array.isArray(s) ? s.map(obj) : [];
};

function cacheModeProblems(workflow: Workflow): string[] {
  const found = [...workflow.problems];
  const top = obj(workflow.value);
  if (top["cache-mode"] !== "none") found.push("top-level cache-mode is not the string none");
  for (const [name, job] of Object.entries(obj(top.jobs))) {
    if (Object.hasOwn(obj(job), "cache-mode")) found.push(`job ${name} has its own cache-mode`);
  }
  const lines = codeLines(workflow.text);
  const marked = lines.filter((l) => l.includes("cache-mode"));
  if (marked.length !== 1 || marked[0] !== "cache-mode: none") {
    found.push(`code lines naming cache-mode: ${JSON.stringify(marked)}`);
  } else if (lines.indexOf("cache-mode: none") >= lines.indexOf("jobs:")) {
    found.push("cache-mode: none is not before jobs:");
  }
  return found;
}

function guardProblems(workflow: Workflow): string[] {
  const found = [...workflow.problems];
  const top = obj(workflow.value);
  const list = steps(workflow);
  const first = list[0] ?? {};
  if (first.uses !== "actions/checkout@v6" || obj(first.with).path !== "b2b") {
    found.push("steps[0] is not the b2b checkout");
  }
  const guard = list[1] ?? {};
  const keys = Object.keys(guard).sort().join(",");
  if (keys !== "name,uses" || guard.name !== "Check the cache mode" || guard.uses !== "./b2b/basetobase/forwarder/cache-guard") {
    found.push("steps[1] is not exactly the guard step");
  }
  const envs: unknown[] = [top.env];
  for (const job of Object.values(obj(top.jobs))) {
    envs.push(obj(job).env);
    const s = obj(job).steps;
    if (Array.isArray(s)) for (const step of s) envs.push(obj(step).env);
  }
  if (envs.some((e) => Object.hasOwn(obj(e), "ACTIONS_CACHE_MODE"))) found.push("an env map holds ACTIONS_CACHE_MODE");
  if (codeLines(workflow.text).some((l) => l.includes("ACTIONS_CACHE_MODE"))) found.push("a code line names ACTIONS_CACHE_MODE");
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

const CACHE = "cache-mode: none";
const AGENT = "  agent:";
const GUARD_NAME = "      - name: Check the cache mode";
const GUARD_USES = "        uses: ./b2b/basetobase/forwarder/cache-guard";
const JOB_ENV = "    env:";
const BS = String.fromCharCode(92);

describe("basetobase-agent.yml", () => {
  it("passes both checks and orders its steps", () => {
    expect(cacheModeProblems(real)).toEqual([]);
    expect(guardProblems(real)).toEqual([]);
    const list = steps(real);
    const at = (pick: (s: Obj) => boolean) => list.findIndex(pick);
    const withPath = (p: string) => (s: Obj) => s.uses === "actions/checkout@v6" && obj(s.with).path === p;
    const order = [
      at(withPath("b2b")),
      at((s) => s.uses === "./b2b/basetobase/forwarder/cache-guard"),
      at(withPath("repo")),
      at((s) => s.uses === "actions/setup-go@v6"),
      at((s) => s.run === "exec node b2b/basetobase/forwarder/src/main.ts"),
    ];
    expect(order.every((i) => i >= 0)).toBe(true);
    expect([...order].sort((a, b) => a - b)).toEqual(order);
    const goStep = list[at((s) => s.uses === "actions/setup-go@v6")] ?? {};
    expect(obj(goStep.with).cache).toBe(false);
    const nodeStep = list[at((s) => typeof s.uses === "string" && s.uses.startsWith("actions/setup-node@"))] ?? {};
    expect(obj(nodeStep.with)["package-manager-cache"]).toBe(false);
  });

  const cacheRows: [string, (t: string) => string][] = [
    ["removed", (t) => deleteLine(t, CACHE)],
    ["moved under the job", (t) => insertAfter(deleteLine(t, CACHE), AGENT, "    cache-mode: none")],
    [
      "flow-style in a job",
      (t) => insertAfter(t, "jobs:", '  extra: { runs-on: ubuntu-latest, cache-mode: write, steps: [{ run: "true" }] }'),
    ],
    ["quoted key in the job", (t) => insertAfter(t, AGENT, '    "cache-mode": none')],
    [
      "escaped key in the job",
      (t) => {
        const out = insertAfter(t, AGENT, `    "cache${BS}u002dmode": write`);
        expect(out).toContain(String.fromCharCode(92));
        return out;
      },
    ],
    ["explicit key in the job", (t) => insertAfter(t, AGENT, "    ? cache-mode", "    : write")],
    [
      "anchor and alias",
      (t) => replaceLine(t, AGENT, "  agent: &agent").replace(/\n?$/, "\n  copy: *agent\n"),
    ],
    ["merge key", (t) => insertAfter(t, AGENT, "    <<: { cache-mode: write }")],
    ["repeated", (t) => insertAfter(t, CACHE, CACHE)],
    ["tag", (t) => replaceLine(t, CACHE, "cache-mode: !!str none")],
    ["only a comment", (t) => replaceLine(t, CACHE, "# cache-mode: none")],
    ["value read", (t) => replaceLine(t, CACHE, "cache-mode: read")],
    ["trailing comment", (t) => replaceLine(t, CACHE, "cache-mode: none # no cache")],
  ];
  it.each(cacheRows)("cacheModeProblems fails: %s", (_name, mutate) => {
    const text = mutate(real.text);
    expect(text).not.toBe(real.text);
    expect(cacheModeProblems(parseWorkflow(text))).not.toEqual([]);
  });

  const setupGo = lineOf(real.text, "      - uses: actions/setup-go@v6");
  const beforeSetupGo = real.text.split("\n")[setupGo - 1] ?? "";
  const guardRows: [string, (t: string) => string][] = [
    ["guard deleted", (t) => deleteLine(deleteLine(t, GUARD_NAME), GUARD_USES)],
    [
      "guard after the PR checkout",
      (t) => insertBefore(deleteLine(deleteLine(t, GUARD_NAME), GUARD_USES), beforeSetupGo, GUARD_NAME, GUARD_USES),
    ],
    ["other action", (t) => replaceLine(t, GUARD_USES, "        uses: ./b2b/basetobase/forwarder/other")],
    ["no b2b path", (t) => deleteLine(t, "          path: b2b")],
    ["step before the checkout", (t) => insertAfter(t, "    steps:", "      - run: echo hi")],
    ["if", (t) => insertAfter(t, GUARD_USES, "        if: ${{ false }}")],
    ["continue-on-error", (t) => insertAfter(t, GUARD_USES, "        continue-on-error: true")],
    ["timeout-minutes", (t) => insertAfter(t, GUARD_USES, "        timeout-minutes: 1")],
    ["with", (t) => insertAfter(t, GUARD_USES, "        with:", "          mode: none")],
    ["step env", (t) => insertAfter(t, GUARD_USES, "        env:", "          ACTIONS_CACHE_MODE: none")],
    ["job env", (t) => insertAfter(t, JOB_ENV, "      ACTIONS_CACHE_MODE: none")],
    [
      "workflow env",
      (t) => {
        const at = lineOf(t, CACHE) - 1;
        return edit(t, (l) => void l.splice(at, 0, "env:", "  ACTIONS_CACHE_MODE: none"));
      },
    ],
    [
      "escaped name in the job env",
      (t) => {
        const out = insertAfter(t, JOB_ENV, `      "ACTIONS${BS}u005fCACHE_MODE": none`);
        expect(out).toContain(String.fromCharCode(92));
        return out;
      },
    ],
    [
      "$GITHUB_ENV step",
      (t) => insertBefore(t, GUARD_NAME, '      - run: echo "ACTIONS_CACHE_MODE=none" >> "$GITHUB_ENV"'),
    ],
  ];
  it.each(guardRows)("guardProblems fails: %s", (_name, mutate) => {
    const text = mutate(real.text);
    expect(text).not.toBe(real.text);
    expect(guardProblems(parseWorkflow(text))).not.toEqual([]);
  });
});
