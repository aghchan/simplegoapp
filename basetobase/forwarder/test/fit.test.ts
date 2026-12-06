import { describe, expect, it } from "vitest";
import { DETAIL_MAX, parseVerdict, SUMMARY_MAX, TITLE_MAX } from "../../shared/src/verdict.ts";
import { cut, fitVerdict } from "../src/fit.ts";

const LONE_SURROGATE = /[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/;
const brief = { role: "mainline", prefix: "FUN", headSha: "head58" } as const;
const hazard = (over: Record<string, unknown> = {}) => ({
  id: "FUN-1",
  title: "500 on repeat cancel",
  detail: "POST twice → 500",
  ...over,
});
const verdict = (over: Record<string, unknown> = {}) => ({
  role: "mainline",
  headSha: "head58",
  status: "hazards",
  hazards: [hazard()],
  summary: "Breaks on a repeat cancel.",
  ...over,
});

describe("cut", () => {
  it("keeps text at the bound", () => expect(cut("a".repeat(10), 10)).toBe("a".repeat(10)));

  it("cuts text over the bound to exactly the bound, ending in …", () =>
    expect(cut("a".repeat(11), 10)).toBe(`${"a".repeat(9)}…`));

  it.each([
    ["inside a pair", 8],
    ["after a whole pair", 7],
    ["before a pair", 9],
  ])("never leaves a lone surrogate when the cut lands %s", (_name, start) => {
    const text = "a".repeat(start) + "😀".repeat(3);
    const out = cut(text, 10);
    expect(LONE_SURROGATE.test(out)).toBe(false);
    expect(out.length).toBeLessThanOrEqual(10);
    expect(out.endsWith("…")).toBe(true);
  });
});

describe("fitVerdict", () => {
  it("passes a verdict within every bound through unchanged, cutting nothing", () => {
    const v = verdict();
    expect(fitVerdict(v)).toEqual({ verdict: v, cuts: [] });
  });

  it("keeps fields at exactly their bounds", () => {
    const v = verdict({
      summary: "s".repeat(SUMMARY_MAX),
      hazards: [hazard({ title: "t".repeat(TITLE_MAX), detail: "d".repeat(DETAIL_MAX) })],
    });
    expect(fitVerdict(v)).toEqual({ verdict: v, cuts: [] });
  });

  it("cuts an over-long summary so Dispatch's parser accepts the verdict", () => {
    const v = verdict({ status: "clear", hazards: [], summary: "s".repeat(1500) });
    expect(() => parseVerdict(v, brief)).toThrow("summary must be 1 to 1000 characters");
    const out = fitVerdict(v);
    const summary = (out.verdict as { summary: string }).summary;
    expect(summary).toBe(`${"s".repeat(SUMMARY_MAX - 1)}…`);
    expect(parseVerdict(out.verdict, brief).summary).toBe(summary);
    expect(out.cuts).toEqual(["verdict: summary cut from 1500 to 1000 characters"]);
  });

  it("cuts each over-long hazard title and detail, and names each by index", () => {
    const v = verdict({
      hazards: [
        hazard(),
        hazard({ id: "FUN-2", title: "t".repeat(200), detail: "d".repeat(5000) }),
        hazard({ id: "FUN-3", detail: "e".repeat(4001) }),
      ],
    });
    const out = fitVerdict(v);
    const parsed = parseVerdict(out.verdict, brief);
    expect(parsed.hazards[0]).toEqual(hazard());
    expect(parsed.hazards[1]).toEqual({
      id: "FUN-2",
      title: `${"t".repeat(TITLE_MAX - 1)}…`,
      detail: `${"d".repeat(DETAIL_MAX - 1)}…`,
    });
    expect(parsed.hazards[2]!.detail).toHaveLength(DETAIL_MAX);
    expect(out.cuts).toEqual([
      "verdict: hazards[1].title cut from 200 to 120 characters",
      "verdict: hazards[1].detail cut from 5000 to 4000 characters",
      "verdict: hazards[2].detail cut from 4001 to 4000 characters",
    ]);
  });

  it("reports the length a cut actually kept when it drops half a pair", () => {
    const v = verdict({ summary: "a".repeat(SUMMARY_MAX - 2) + "😀".repeat(3) });
    const out = fitVerdict(v);
    const summary = (out.verdict as { summary: string }).summary;
    expect(LONE_SURROGATE.test(summary)).toBe(false);
    expect(out.cuts).toEqual([
      `verdict: summary cut from ${SUMMARY_MAX + 4} to ${summary.length} characters`,
    ]);
  });

  it("drops a pair a hazard title's cut would split", () => {
    const v = verdict({ hazards: [hazard({ title: "t".repeat(TITLE_MAX - 2) + "😀".repeat(2) })] });
    const out = fitVerdict(v);
    const title = parseVerdict(out.verdict, brief).hazards[0]!.title;
    expect(title).toBe(`${"t".repeat(TITLE_MAX - 2)}…`);
    expect(out.cuts).toEqual([
      `verdict: hazards[0].title cut from ${TITLE_MAX + 2} to ${TITLE_MAX - 1} characters`,
    ]);
  });

  it("never names the cut text, only the field and the lengths", () => {
    const secret = "MARKER-k3v9 ".repeat(100);
    const out = fitVerdict(verdict({ summary: secret, hazards: [hazard({ title: secret })] }));
    expect(out.cuts.join("\n")).not.toContain("MARKER");
  });

  it("keeps every other field, including ones the parser ignores", () => {
    const v = verdict({ summary: "s".repeat(1001), note: "kept", hazards: [hazard({ extra: 1 })] });
    const out = fitVerdict(v).verdict as Record<string, unknown>;
    expect(out.note).toBe("kept");
    expect((out.hazards as Record<string, unknown>[])[0]).toEqual(hazard({ extra: 1 }));
  });

  it("does not change the verdict it was given", () => {
    const v = verdict({ summary: "s".repeat(1001), hazards: [hazard({ title: "t".repeat(121) })] });
    const before = structuredClone(v);
    fitVerdict(v);
    expect(v).toEqual(before);
  });

  it.each([
    ["a verdict that is not an object", "nope"],
    ["null", null],
    ["an array", [verdict()]],
    ["a summary that is not a string", verdict({ summary: 7 })],
    ["an empty summary", verdict({ summary: "" })],
    ["no summary", { ...verdict(), summary: undefined }],
    ["hazards that are not an array", verdict({ hazards: "none" })],
    ["a hazard that is not an object", verdict({ hazards: [null, "x"] })],
    ["a title that is not a string", verdict({ hazards: [hazard({ title: 5 })] })],
  ])("leaves %s for the parser to reject", (_name, v) => {
    expect(fitVerdict(v)).toEqual({ verdict: v, cuts: [] });
  });
});
