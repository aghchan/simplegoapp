# forwarder/cache-guard/ — the agent job's cache guard

- A local action (`node24`, `main.ts`) that fails the job unless `ACTIONS_CACHE_MODE` is exactly `none`. Its first stdout line is `cache mode: <value>` (`(unset)` only when the variable is absent, never when empty); a failure adds one `::error::` line and exits 1.
- The workflow sets `cache-mode: none` because the agent job runs PR code. The guard step sits right after the `b2b` checkout. Nothing in the workflow sets `ACTIONS_CACHE_MODE`: never add it, in `env:` or through `$GITHUB_ENV`.
- `main.ts` imports `node:` built-ins only (none today): it runs with no install.
- `forwarder/test/cache-guard.test.ts` and `forwarder/test/agent-workflow.test.ts` pin it.
- The probe's source and results are on the §1 PR (#30), for a re-run.
- A push that changes the agent workflow runs the purge; the session that merged it follows that run (`scripts/CLAUDE.md`).
- A rollback removes the key, the guard step, and the guard's files and tests, but keeps the purge workflow and program, so the fix's push purges again.
