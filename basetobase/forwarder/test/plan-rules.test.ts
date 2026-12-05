import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { config } from "../../shared/src/config.ts";
import {
  DETAIL_PATH_MAX,
  LOG_PATH_MAX,
  MAX_LOGGED_FINDINGS,
  MAX_PLAN_HAZARDS,
  PLAN_DIR,
  PLAN_MAX_BYTES,
  PLAN_ROLE,
  REASONS,
  designOf,
  planCandidate,
  planFindings,
  shownPath,
  type Change,
  type Finding,
} from "../src/plan-rules.ts";

const SPEC = "docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md";
const goal = (...lines: string[]) => ["Connector and sign-in §2", "", ...lines].join("\n");

describe("constants", () => {
  it("pins the reasons", () => {
    expect(REASONS).toEqual({
      designChanged: "A PR that changes a design carries no plan file.",
      planAlone: "A plan file rides with the code it planned.",
      mergedPlan: "A plan file already on main is never edited, renamed or deleted; write a new plan.",
      notRegular: "A plan file is a regular file.",
      notDirectMd: "A plan file is a `.md` file directly under `docs/superpowers/plans/`.",
      moreThanOne: "A PR adds at most one plan file.",
      tooLarge: "A plan file is at most 1 MiB.",
      designLine:
        "A plan file needs exactly one `Design:` line naming a file under `docs/superpowers/specs/`, with or without ` §<n>`.",
      line1: "Line 1 of a plan file is `# <name> Implementation Plan`.",
      noSpec: "A plan file needs a `**Spec:**` line before its first `## ` heading.",
      specForm:
        "The plan's first `**Spec:**` line must name the PR's `Design:` path and part in the form rules.md gives.",
    });
  });

  it.each([
    ["PLAN_ROLE", PLAN_ROLE, "granite-chief"],
    ["PLAN_DIR", PLAN_DIR, "docs/superpowers/plans/"],
    ["PLAN_MAX_BYTES", PLAN_MAX_BYTES, 1_048_576],
    ["MAX_PLAN_HAZARDS", MAX_PLAN_HAZARDS, 20],
    ["MAX_LOGGED_FINDINGS", MAX_LOGGED_FINDINGS, 100],
    ["LOG_PATH_MAX", LOG_PATH_MAX, 200],
    ["DETAIL_PATH_MAX", DETAIL_PATH_MAX, 1000],
  ])("%s", (_name, actual, expected) => {
    expect(actual).toBe(expected);
  });
});

describe("designOf", () => {
  const bad = { reason: REASONS.designLine };

  it.each([
    ["path and part", goal(`Design: ${SPEC} §2`), { path: SPEC, part: "2" }],
    ["trailing spaces", goal(`Design: ${SPEC} §2  `), { path: SPEC, part: "2" }],
    ["CRLF", "Connector\r\n\r\nDesign: " + SPEC + " §2\r\n", { path: SPEC, part: "2" }],
    [
      "huge part",
      goal(`Design: ${SPEC} §99999999999999999999`),
      { path: SPEC, part: "99999999999999999999" },
    ],
    [
      "indented line beside a valid one",
      goal(` Design: ${SPEC} §2`, `Design: ${SPEC} §2`),
      { path: SPEC, part: "2" },
    ],
    [
      "lower-case line beside a valid one",
      goal(`design: ${SPEC} §2`, `Design: ${SPEC} §2`),
      { path: SPEC, part: "2" },
    ],
  ])("accepts %s", (_name, g, expected) => {
    expect(designOf(g)).toStrictEqual(expected);
  });

  it("returns no part key when none is named", () => {
    expect(designOf(goal(`Design: ${SPEC}`))).toStrictEqual({ path: SPEC });
  });

  it.each([
    ["zero lines", goal("Fixes: pkg/auth/auth_test.go")],
    ["two identical lines", goal(`Design: ${SPEC} §2`, `Design: ${SPEC} §2`)],
    ["valid beside malformed", goal(`Design: ${SPEC} §2`, "Design: nowhere")],
    ["plans path", goal("Design: docs/superpowers/plans/x.md")],
    ["part zero", goal(`Design: ${SPEC} §0`)],
    ["trailing words", goal(`Design: ${SPEC} §2 and more`)],
    ["title counts", `Design: ${SPEC} §1\n\nDesign: ${SPEC} §2`],
    ["indented alone", goal(` Design: ${SPEC} §2`)],
    ["lower-case alone", goal(`design: ${SPEC} §2`)],
  ])("rejects %s", (_name, g) => {
    expect(designOf(g)).toStrictEqual(bad);
  });
});

describe("shownPath", () => {
  it.each([
    ["docs/superpowers/plans/a.md", '"docs/superpowers/plans/a.md"'],
    ["a\nb", '"a\\nb"'],
    ["##[x", '"\\u0023\\u0023[x"'],
    ["\u2028\u202e", '"\\u2028\\u202e"'],
    ["\u00e9", '"\\u00e9"'],
    ['a"b\\c\x7f\ud800#', '"a\\"b\\\\c\\u007f\\ud800\\u0023"'],
  ])("shows %j", (input, expected) => {
    expect(shownPath(input)).toBe(expected);
  });

  it("is printable ASCII for every code unit", () => {
    for (let i = 0; i <= 0xffff; i++) {
      expect(shownPath(String.fromCharCode(i))).toMatch(/^[\x20-\x22\x24-\x7e]+$/);
    }
  });
});

const PLAN = "docs/superpowers/plans/2026-12-03-sign-in.md";
const EXTRA = "docs/superpowers/plans/2026-12-03-sign-in-extra.md";
const CODE = "pkg/auth/auth.go";
const add = (path: string, mode = "100644"): Change => ({ path, added: true, mode });
const edit = (path: string): Change => ({ path, added: false, mode: "100644" });
const del = (path: string): Change => ({ path, added: false, mode: "000000" });
const D2 = goal(`Design: ${SPEC} §2`);
const S = (rest: string, path = SPEC) => `**Spec:** \`${path}\`${rest}`;
// writing-plans' header, the Spec line at line 11 as in 8e6fb10's plan
const T = (spec: string, line1 = "# Sign-in Implementation Plan") =>
  [line1, "", "> **For agentic workers:** steps", "", "**Goal:** g", "", "**Architecture:** a", "",
   "**Tech Stack:** Go", "", spec, "", "## Global Constraints", ""].join("\n");
const GOOD = T(S(' §2 (Delivery: "§2 Connector")'));
const pad = (t: string, n: number) => t + "x".repeat(n - Buffer.byteLength(t));
// Reads the candidate as the plan check does: its byte size, and its text within the cap.
function check(goalText: string, changes: Change[], text = GOOD, bytes = Buffer.byteLength(text)) {
  const path = planCandidate(changes);
  const plan = path === undefined ? undefined
    : { path, bytes, ...(bytes <= PLAN_MAX_BYTES ? { text } : {}) };
  return planFindings(designOf(goalText), changes, plan);
}
const fail = (path: string, key: keyof typeof REASONS) => ({ path, reason: REASONS[key] });
const P = "docs/superpowers/plans/";
const WEATHER = "docs/superpowers/specs/2026-11-27-weather-design.md";
const FLOW = "docs/superpowers/specs/2026-10-24-system-design-flow-design.md";

describe("planFindings", () => {
  const withCode = [add(CODE), add(PLAN)];

  it.each([
    ["P1", D2, withCode, GOOD, []],
    ["P2", D2, withCode, T(S(" §1")), [fail(PLAN, "specForm")]],
    ["P3", D2, withCode, T(S(" §1", WEATHER)), [fail(PLAN, "specForm")]],
    [
      "P4",
      goal(`Design: ${FLOW}`),
      [add(CODE), add(`${P}2026-10-24-system-design-flow.md`)],
      T(`**Spec:** ${FLOW} (approved 2026-10-24).`, "# System Design Before Code Implementation Plan"),
      [fail(`${P}2026-10-24-system-design-flow.md`, "specForm")],
    ],
    [
      "P6",
      D2,
      [add(CODE), edit(`${P}2026-12-03-deploy-readiness.md`), add(PLAN)],
      GOOD,
      [fail(`${P}2026-12-03-deploy-readiness.md`, "mergedPlan")],
    ],
    [
      "P7",
      goal(`Design: ${SPEC} §2`, `Design: ${SPEC} §3`),
      withCode,
      GOOD,
      [fail(PLAN, "designLine")],
    ],
    ["plan alone", D2, [add(PLAN)], GOOD, [fail(PLAN, "planAlone")]],
    [
      "title Design:",
      `Design: ${SPEC} §2\n\nDesign: ${SPEC} §2`,
      withCode,
      GOOD,
      [fail(PLAN, "designLine")],
    ],
    ["delete beside code", D2, [edit(CODE), del(PLAN)], GOOD, [fail(PLAN, "mergedPlan")]],
    [
      "git mv beside code",
      D2,
      [edit(CODE), del(PLAN), add(`${P}2026-12-05-sign-in.md`)],
      GOOD,
      [fail(PLAN, "mergedPlan")],
    ],
    ["delete only", D2, [del(PLAN)], GOOD, [fail(PLAN, "planAlone")]],
    ["gitlink", D2, [add(CODE), add(PLAN, "160000")], GOOD, [fail(PLAN, "notRegular")]],
    ["symlink", D2, [add(CODE), add(PLAN, "120000")], GOOD, [fail(PLAN, "notRegular")]],
    ["executable", D2, [add(CODE), add(PLAN, "100755")], GOOD, []],
    [
      "depth",
      D2,
      [add(CODE), add(`${P}sub/x.md`)],
      GOOD,
      [fail(`${P}sub/x.md`, "notDirectMd")],
    ],
    [
      "extension",
      D2,
      [add(CODE), add(`${P}x.txt`)],
      GOOD,
      [fail(`${P}x.txt`, "notDirectMd")],
    ],
    ["1 MiB", D2, withCode, pad(GOOD, 1_048_576), []],
    ["empty plan", D2, withCode, "", [fail(PLAN, "line1")]],
    ["no Spec", D2, withCode, T(""), [fail(PLAN, "noSpec")]],
    [
      "Spec after ##",
      D2,
      withCode,
      ["# Sign-in Implementation Plan", "", "## Global Constraints", "", S(" §2"), ""].join("\n"),
      [fail(PLAN, "noSpec")],
    ],
    ["wrong first, right later", D2, withCode, T(S(" §1") + "\n" + S(" §2")), [fail(PLAN, "specForm")]],
    ["§20", D2, withCode, T(S(" §20")), [fail(PLAN, "specForm")]],
    ["§21", D2, withCode, T(S(" §21")), [fail(PLAN, "specForm")]],
    [
      "Design §20 vs §2",
      goal(`Design: ${SPEC} §20`),
      withCode,
      T(S(" §2")),
      [fail(PLAN, "specForm")],
    ],
    ["no part both", goal(`Design: ${SPEC}`), withCode, T(S("")), []],
    ["no part vs §1", goal(`Design: ${SPEC}`), withCode, T(S(" §1")), [fail(PLAN, "specForm")]],
    ["§1 vs no part", goal(`Design: ${SPEC} §1`), withCode, T(S("")), [fail(PLAN, "specForm")]],
    [
      "spec changed",
      D2,
      [edit(SPEC), add(CODE), add(PLAN)],
      GOOD,
      [fail(PLAN, "designChanged")],
    ],
    ["bad line 1", D2, withCode, T(S(" §2"), "# Sign-in plan"), [fail(PLAN, "line1")]],
    ["CRLF", D2, withCode, GOOD.replaceAll("\n", "\r\n"), []],
    ["no final newline", D2, withCode, GOOD.trimEnd(), []],
    [
      "lone CR in line 1",
      D2,
      withCode,
      T(S(" §2"), "# Sign-in\r Implementation Plan"),
      [fail(PLAN, "line1")],
    ],
    ["tail after a space", D2, withCode, T(S(" §2 (Delivery: x)")), []],
    ["two spaces, part", D2, withCode, T(S(" §2  §1")), [fail(PLAN, "specForm")]],
    [
      "two spaces, no part",
      goal(`Design: ${SPEC}`),
      withCode,
      T(S("  §1")),
      [fail(PLAN, "specForm")],
    ],
    ["glued .", D2, withCode, T(S(" §2.")), [fail(PLAN, "specForm")]],
    ["glued ,", D2, withCode, T(S(" §2,")), [fail(PLAN, "specForm")]],
    ["glued §3", D2, withCode, T(S(" §2§3")), [fail(PLAN, "specForm")]],
    ["glued x", D2, withCode, T(S(" §2x")), [fail(PLAN, "specForm")]],
    ["glued tab", D2, withCode, T(S(" §2\tx")), [fail(PLAN, "specForm")]],
    ["glued, no part", goal(`Design: ${SPEC}`), withCode, T(S(".")), [fail(PLAN, "specForm")]],
    [
      "added but on base",
      D2,
      [add(CODE), { path: PLAN, added: false, mode: "100644" }],
      GOOD,
      [fail(PLAN, "mergedPlan")],
    ],
    [
      "huge part",
      goal(`Design: ${SPEC} §99999999999999999999`),
      withCode,
      T(S(" §99999999999999999999")),
      [],
    ],
    ["Fixes: code only", goal("Fixes: pkg/auth/auth_test.go"), [edit(CODE)], GOOD, []],
    [
      "no ## heading at all",
      D2,
      withCode,
      ["# Sign-in Implementation Plan", "", S(" §2"), ""].join("\n"),
      [],
    ],
    [
      "rule 4 over 6",
      D2,
      [add(CODE), edit(`${P}x.txt`)],
      GOOD,
      [fail(`${P}x.txt`, "mergedPlan")],
    ],
    [
      "rule 5 over 6",
      D2,
      [add(CODE), add(`${P}sub/x.md`, "120000")],
      GOOD,
      [fail(`${P}sub/x.md`, "notRegular")],
    ],
    ["README", D2, [edit("README.md"), add(PLAN)], GOOD, []],
    ["nothing", D2, [], GOOD, []],
    ["X.MD", D2, [add(CODE), add(`${P}X.MD`)], GOOD, [fail(`${P}X.MD`, "notDirectMd")]],
    ["bare .md", D2, [add(CODE), add(`${P}.md`)], GOOD, [fail(`${P}.md`, "notDirectMd")]],
    [
      "U+FFFD",
      D2,
      [add(CODE), add(`${P}\ufffd.md`)],
      GOOD,
      [fail(`${P}\ufffd.md`, "notDirectMd")],
    ],
    ["no name", D2, withCode, T(S(" §2"), "# Implementation Plan"), [fail(PLAN, "line1")]],
    ["BOM", D2, withCode, "\ufeff" + GOOD, [fail(PLAN, "line1")]],
    ["blank after line 1", D2, withCode, T(S(" §2"), "# Sign-in Implementation Plan "), []],
    ["blank after §2", D2, withCode, T(S(" §2 ")), []],
    ["two blanks after §2", D2, withCode, T(S(" §2  ")), []],
    ["tab after §2", D2, withCode, T(S(" §2\t")), []],
    ["order 3 over 4", D2, [edit(PLAN)], GOOD, [fail(PLAN, "planAlone")]],
    [
      "order 2 over 4",
      D2,
      [del(PLAN), edit(SPEC)],
      GOOD,
      [fail(PLAN, "designChanged")],
    ],
    [
      "Review Focus 3, txt",
      D2,
      [add(CODE), add(PLAN), add(`${P}notes.txt`)],
      GOOD,
      [fail(`${P}notes.txt`, "notDirectMd")],
    ],
    [
      "Review Focus 3, symlink",
      D2,
      [add(CODE), add(PLAN), add(`${P}link.md`, "120000")],
      GOOD,
      [fail(`${P}link.md`, "notRegular")],
    ],
  ] satisfies [string, string, Change[], string, Finding[]][])(
    "%s",
    (_name, g, changes, text, expected) => {
      expect(check(g, changes, text)).toEqual(expected);
    },
  );

  it("P5: two added plans each fail moreThanOne", () => {
    expect(check(D2, [add(CODE), add(PLAN), add(EXTRA)])).toEqual([
      fail(PLAN, "moreThanOne"),
      fail(EXTRA, "moreThanOne"),
    ]);
  });

  it("over 1 MiB", () => {
    expect(check(D2, withCode, GOOD, 1_048_577)).toEqual([fail(PLAN, "tooLarge")]);
  });

  it("order 8 over 9", () => {
    expect(check("Design: nowhere", withCode, GOOD, 1_048_577)).toEqual([fail(PLAN, "tooLarge")]);
  });

  it.each(["120000", "160000"])("order 5 over 9, mode %s", (mode) => {
    expect(check("Design: nowhere", [add(CODE), add(PLAN, mode)])).toEqual([
      fail(PLAN, "notRegular"),
    ]);
  });

  it.each([
    ["a plan for another path", { path: CODE, bytes: 1, text: "x" }],
    ["no plan", undefined],
    ["no text within the cap", { path: PLAN, bytes: 10 }],
    ["no text at the cap", { path: PLAN, bytes: 1_048_576 }],
  ])("throws on %s", (_name, plan) => {
    expect(() => planFindings(designOf(D2), withCode, plan)).toThrow(
      /does not describe the candidate/,
    );
  });

  it("throws on a plan with no candidate", () => {
    expect(() =>
      planFindings(designOf(D2), [edit(CODE)], { path: PLAN, bytes: 1, text: "x" }),
    ).toThrow(/does not describe the candidate/);
  });
});

describe("planCandidate", () => {
  it("names the one added plan", () => {
    expect(planCandidate([add(CODE), add(PLAN)])).toBe(PLAN);
  });

  it("names none for two", () => {
    expect(planCandidate([add(CODE), add(PLAN), add(EXTRA)])).toBeUndefined();
  });

  it("skips a merged plan", () => {
    expect(
      planCandidate([add(CODE), edit(`${P}2026-12-03-deploy-readiness.md`), add(PLAN)]),
    ).toBe(PLAN);
  });
});

describe("roster", () => {
  it("holds the plan role", () => {
    expect(config.roster.map((e) => e.id)).toContain(PLAN_ROLE);
  });
});

describe("rules.md's plan form (T4)", () => {
  const rules = readFileSync(new URL("../../../plugins/standard/rules.md", import.meta.url), "utf8");
  const specForms = [...rules.matchAll(/``(.+?)``/g)]
    .map((match) => match[1]!)
    .filter((span) => span.includes("**Spec:**"));
  const headerForm = rules.match(/`([^`]*Implementation Plan[^`]*)`/)?.[1];
  const design = "docs/superpowers/specs/2026-12-03-example-design.md";
  const fill = (form: string) =>
    form.replaceAll("<path>", design).replaceAll("<n>", "2").replaceAll("<name>", "Example");

  it("gives at least two spec forms and a header form", () => {
    expect(specForms.length).toBeGreaterThanOrEqual(2);
    expect(headerForm).toBeDefined();
  });

  it.each([0, 1])("passes spec form %i through planFindings, bare and with a suffix", (i) => {
    const form = specForms[i]!;
    const withPart = form.includes("<n>");
    const goalText = goal(`Design: ${design}${withPart ? " §2" : ""}`);
    const designOfGoal = designOf(goalText);
    for (const suffix of ["", " (Delivery: example)"]) {
      const text = `${fill(headerForm!)}\n\n${fill(form)}${suffix}\n\n## Global Constraints\n`;
      const path = "docs/superpowers/plans/2026-12-03-example.md";
      const plan = { path, bytes: Buffer.byteLength(text), text };
      expect(planFindings(designOfGoal, [add("pkg/example/example.go"), add(path)], plan)).toEqual([]);
    }
  });

  it("holds no empty reason", () => {
    for (const reason of Object.values(REASONS)) expect(reason).not.toBe("");
  });
});
