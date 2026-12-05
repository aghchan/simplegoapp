import { describe, expect, it } from "vitest";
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
  shownPath,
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
