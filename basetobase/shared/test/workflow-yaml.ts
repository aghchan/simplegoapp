import { readFileSync } from "node:fs";
import { isAlias, isNode, isScalar, parseDocument, visit } from "yaml";

export interface Workflow {
  value: unknown;
  text: string;
  problems: string[];
}

/** Parses workflow text; `problems` lists every parse error or warning and every construct that can hide a key (alias, anchor, tag, merge key). */
export function parseWorkflow(text: string): Workflow {
  const doc = parseDocument(text);
  const problems = [...doc.errors, ...doc.warnings].map((e) => e.message);
  visit(doc, {
    Alias() {
      problems.push("alias");
    },
    Node(_key, node) {
      if (isAlias(node)) return;
      if (isNode(node) && "anchor" in node && node.anchor) problems.push(`anchor ${node.anchor}`);
      if (isNode(node) && node.tag) problems.push(`tag ${node.tag}`);
    },
    Pair(_key, pair) {
      if (isScalar(pair.key) && pair.key.value === "<<") problems.push("merge key");
    },
  });
  return { value: doc.toJS(), text, problems };
}

export function readWorkflow(file: URL): Workflow {
  return parseWorkflow(readFileSync(file, "utf8"));
}

export function codeLines(text: string): string[] {
  return text.split("\n").filter((line) => !line.trimStart().startsWith("#"));
}
