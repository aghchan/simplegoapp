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
