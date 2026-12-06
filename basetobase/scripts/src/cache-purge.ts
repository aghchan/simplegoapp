// CI only, run from basetobase/ by basetobase-cache-purge.yml and by the probe's dry-run job.
// Needs GITHUB_API_URL, GITHUB_REPOSITORY and GITHUB_TOKEN; PURGE_SHA and PURGE_DRY_RUN are optional.
import { createPurgeIO } from "./cache-purge-io.ts";
import { runPurge } from "./cache-purge-lib.ts";

function required(name: string): string {
  const value = process.env[name];
  if (!value) {
    console.log(`::error::${name} is not set.`);
    process.exit(1);
  }
  return value;
}

const io = createPurgeIO({
  apiUrl: required("GITHUB_API_URL"),
  repository: required("GITHUB_REPOSITORY"),
  token: required("GITHUB_TOKEN"),
  dir: process.cwd(),
});
process.exit(await runPurge(io, { sha: process.env.PURGE_SHA, dryRun: process.env.PURGE_DRY_RUN }));
