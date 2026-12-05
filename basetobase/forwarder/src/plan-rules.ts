import type { RoleId } from "../../shared/src/config.ts";

export const PLAN_ROLE: RoleId = "granite-chief";
export const PLAN_DIR = "docs/superpowers/plans/";
export const PLAN_MAX_BYTES = 1_048_576;
export const MAX_PLAN_HAZARDS = 20;
export const MAX_LOGGED_FINDINGS = 100;
export const LOG_PATH_MAX = 200;
export const DETAIL_PATH_MAX = 1000;

const SPEC_DIR = "docs/superpowers/specs/";

export const REASONS = {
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
};

export type Design = { path: string; part?: string } | { reason: string };

const DESIGN_LINE = new RegExp(`^Design: (${SPEC_DIR}\\S+\\.md)(?: §([1-9]\\d*))?\\s*$`);

export function designOf(goal: string): Design {
  const lines = goal.split(/\r?\n/).filter((line) => line.startsWith("Design:"));
  const match = lines.length === 1 ? DESIGN_LINE.exec(lines[0]!) : null;
  if (!match) return { reason: REASONS.designLine };
  return match[2] === undefined ? { path: match[1]! } : { path: match[1]!, part: match[2] };
}

export function shownPath(path: string): string {
  return JSON.stringify(path).replace(
    /[#\u0000-\u001f\u007f-\uffff]/g,
    (c) => `\\u${c.charCodeAt(0).toString(16).padStart(4, "0")}`,
  );
}

export type Change = { path: string; added: boolean; mode: string };
export type PlanRead = { path: string; bytes: number; text?: string };
export type Finding = { path: string; reason: string };

type Screened = { path: string; reason?: string };

function screen(changes: Change[]): Screened[] {
  const screened: Screened[] = changes
    .filter((change) => change.path.startsWith(PLAN_DIR))
    .map(({ path, added, mode }) => {
      if (!added) return { path, reason: REASONS.mergedPlan };
      if (mode !== "100644" && mode !== "100755") return { path, reason: REASONS.notRegular };
      if (!/^[^/]+\.md$/.test(path.slice(PLAN_DIR.length)) || path.includes("\ufffd")) {
        return { path, reason: REASONS.notDirectMd };
      }
      return { path };
    });
  const left = screened.filter((entry) => entry.reason === undefined);
  if (left.length > 1) for (const entry of left) entry.reason = REASONS.moreThanOne;
  return screened;
}

const candidateOf = (screened: Screened[]) =>
  screened.find((entry) => entry.reason === undefined)?.path;

export function planCandidate(changes: Change[]): string | undefined {
  return candidateOf(screen(changes));
}

function textReason(design: Exclude<Design, { reason: string }>, text: string): string | undefined {
  const lines = text.split(/\r?\n/);
  if (lines[lines.length - 1] === "") lines.pop();
  const line1 = (lines[0] ?? "").replace(/[ \t]+$/, "");
  if (!/^# \S.* Implementation Plan$/.test(line1)) return REASONS.line1;
  const specAt = lines.findIndex((line) => line.startsWith("**Spec:**"));
  const headingAt = lines.findIndex((line) => line.startsWith("## "));
  if (specAt === -1 || (headingAt !== -1 && headingAt < specAt)) return REASONS.noSpec;
  const spec = lines[specAt]!.replace(/[ \t]+$/, "");
  const prefix = `**Spec:** \`${design.path}\`${design.part === undefined ? "" : ` §${design.part}`}`;
  if (!spec.startsWith(prefix)) return REASONS.specForm;
  const rest = spec.slice(prefix.length);
  if (rest === "" || (rest.startsWith(" ") && !rest.replace(/^ +/, "").startsWith("§"))) {
    return undefined;
  }
  return REASONS.specForm;
}

export function planFindings(
  design: Design,
  changes: Change[],
  plan: PlanRead | undefined,
): Finding[] {
  const screened = screen(changes);
  if (
    plan?.path !== candidateOf(screened) ||
    (plan !== undefined && plan.bytes <= PLAN_MAX_BYTES && typeof plan.text !== "string")
  ) {
    throw new Error("plan does not describe the candidate");
  }
  const every = (reason: string): Finding[] => screened.map(({ path }) => ({ path, reason }));
  if (changes.some((change) => change.path.startsWith(SPEC_DIR))) return every(REASONS.designChanged);
  if (changes.every((change) => change.path.startsWith(PLAN_DIR))) return every(REASONS.planAlone);
  const findings: Finding[] = [];
  for (const { path, reason } of screened) {
    let found = reason;
    if (found === undefined && plan !== undefined) {
      if (plan.bytes > PLAN_MAX_BYTES) found = REASONS.tooLarge;
      else if ("reason" in design) found = design.reason;
      else found = textReason(design, plan.text!);
    }
    if (found !== undefined) findings.push({ path, reason: found });
  }
  return findings;
}
