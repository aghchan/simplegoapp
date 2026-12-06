import { DETAIL_MAX, SUMMARY_MAX, TITLE_MAX } from "../../shared/src/verdict.ts";

// At most `max` UTF-16 units: over it, the first `max − 1` and an ellipsis, with a pair the cut
// would split dropped whole.
export function cut(text: string, max: number): string {
  if (text.length <= max) return text;
  let kept = text.slice(0, max - 1);
  if (/[\ud800-\udbff]$/.test(kept)) kept = kept.slice(0, -1);
  return `${kept}…`;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

// Cuts the agent's over-long summary, hazard titles and hazard details to the bounds Dispatch's
// parser enforces, so an agent that wrote too much still delivers its review. Anything else the
// parser would refuse is left as it is, for the parser to refuse. `cuts` names each field and its
// lengths, never its text: agent output is untrusted.
export function fitVerdict(verdict: unknown): { verdict: unknown; cuts: string[] } {
  if (!isRecord(verdict)) return { verdict, cuts: [] };
  const cuts: string[] = [];
  const fit = (fields: Record<string, unknown>, key: string, path: string, max: number) => {
    const value = fields[key];
    if (typeof value !== "string" || value.length <= max) return fields;
    const kept = cut(value, max);
    cuts.push(`verdict: ${path} cut from ${value.length} to ${kept.length} characters`);
    return { ...fields, [key]: kept };
  };

  let out = verdict;
  if (Array.isArray(verdict.hazards)) {
    const hazards = verdict.hazards.map((hazard, i) => {
      if (!isRecord(hazard)) return hazard;
      const titled = fit(hazard, "title", `hazards[${i}].title`, TITLE_MAX);
      return fit(titled, "detail", `hazards[${i}].detail`, DETAIL_MAX);
    });
    if (cuts.length > 0) out = { ...out, hazards };
  }
  out = fit(out, "summary", "summary", SUMMARY_MAX);
  return { verdict: out, cuts };
}
