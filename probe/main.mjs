// The cache-mode probe (docs/superpowers/specs/2026-12-04-patrol-job-cache-mode-design.md,
// "How we'll know it works"). It clears the client-side mode so the save reaches the cache
// service, and prints which answer the service gave. It always exits 0: a failed step means
// the checkout, the npm install or node24's start failed.
import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { saveCache } from "@actions/cache";

const mode = process.env.ACTIONS_CACHE_MODE;
console.log(`probe: mode ${mode === undefined ? "(unset)" : mode}`);
console.log(`probe: service ${process.env.ACTIONS_CACHE_SERVICE_V2 ? "v2" : "v1"}`);
delete process.env.ACTIONS_CACHE_MODE;

const workspace = process.env.GITHUB_WORKSPACE;
process.chdir(workspace);
const file = "cache-probe.txt";
writeFileSync(join(workspace, file), `cache probe ${process.env.GITHUB_RUN_ID}\n`);

try {
  const id = await saveCache([file], `cache-probe-${process.env.GITHUB_RUN_ID}`);
  if (typeof id === "number" && id > 0) console.log(`probe: saved ${id}`);
  else if (id === -1) console.log("probe: refused");
  else console.log(`probe: unexpected ${String(id)}`);
} catch (error) {
  console.log(`probe: error ${error?.name}: ${error?.message}`);
}
process.exit(0);
