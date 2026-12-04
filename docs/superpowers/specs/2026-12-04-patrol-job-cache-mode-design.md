# Patrol job cache access: none

- Size: short
- Status: in review
- From: the plan-files design review, SEC-13 (raised as pre-existing and left to its own design); https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

## What we're building

One workflow-level line, `cache-mode: none`, in `.github/workflows/basetobase-agent.yml`, so the patrol agent job can neither restore nor save GitHub Actions caches. It protects the trusted builds that restore caches from main's scope ("Why").

## Why

The agent job checks out the pull request's head (basetobase-agent.yml:61) into the directory the forwarder hands the agent (:75, :81), and the agent runs that code (:64 says so). Its trigger, `workflow_dispatch`, is one that may write caches in the default branch's scope (https://github.com/github/docs/blob/main/content/actions/reference/workflows-and-actions/dependency-caching.md, :268-270, read 2026-12-04), and with `cache-mode` omitted a trusted trigger gets `write` (same file, :306). `cache: false` and `package-manager-cache: false` (basetobase-agent.yml:68, :72) only stop those two actions from caching, so the job restores no cache today; the job's token keeps write. Code in the job has passwordless sudo (https://github.com/github/docs/blob/main/content/actions/reference/runners/github-hosted-runners.md, :80, read 2026-12-04), so nothing inside the runner keeps that token from it. A cache it saved in main's scope would be restored by ci.yml's `setup-go` (ci.yml:13-15, caching on by default) on every later push and pull request. Success: the line is on main, a test pins it, and the next patrol job after the merge starts and reaches the forwarder.

## Goals, non-goals, anti-goals

Goal: the agent job's token has no cache access, enforced by GitHub's scoped cache tokens (https://github.com/github/docs/blob/main/content/actions/reference/workflows-and-actions/dependency-caching.md, :291, read 2026-12-04). Non-goal: the other workflows, which run only main's code. Anti-goal: a patrol job that no longer starts.

## Fit with existing features

basetobase-agent.yml gains the key; Dispatch dispatches it as before (`dispatchWorkflow`, basetobase/dispatch/src/github/client.ts:156), with the same inputs, and the forwarder is unchanged. The job restores no cache today ("Why"), so its runs see no change.

## API contract

None, because no endpoint changes.

## Data model and migrations

None, because no table changes.

## Scaling

None, because the job's load is unchanged and it uses no cache today ("Why").

## Infrastructure and dependencies

No new service, library, secret or cost. `cache-mode` is a github.com workflow key (https://github.com/github/docs/blob/main/data/features/actions-cache-mode.yml, `fpt: '*'`, read 2026-12-04; syntax at https://github.com/github/docs/blob/main/content/actions/reference/workflows-and-actions/workflow-syntax.md, :421-439, read 2026-12-04).

## Security

Callers are unchanged: Dispatch's App dispatches the job, and its permissions stay `contents: read` and `id-token: write` (basetobase-agent.yml:25-27). The change narrows the job's cache access from `write` to `none` (https://github.com/github/docs/blob/main/content/actions/reference/workflows-and-actions/dependency-caching.md, :311, read 2026-12-04). No secret or personal data moves.

## Failure and rollback

If GitHub refused the key, the workflow would not run, every agent would fail, and the check would fail; the fix is a revert of §1, after which the owner retries the failed agents (basetobase/CLAUDE.md:27). A skipped cache step never fails a job (https://github.com/github/docs/blob/main/content/actions/reference/workflows-and-actions/workflow-syntax.md, :439, read 2026-12-04).

## How we'll know it works

basetobase/forwarder/test/workflow.test.ts reads basetobase-agent.yml and asserts a top-level `cache-mode: none` line and no indented `cache-mode:` line (no job override); basetobase-ci runs it on the PR, since its `pull_request` paths include `.github/workflows/basetobase-*.yml` (basetobase-ci.yml:10), and vitest picks it up (basetobase/vitest.config.ts:9). Live evidence, posted on the §1 PR: the first patrol run after the merge, with its agent job's link, reaching the forwarder.

## Approaches

Workflow-level `none` (picked): it binds every job the workflow has or gains. Job-level `none` on `agent`: the same today, but a job added later would default to `write`. `read`: lets the job restore main's caches, which it does not need, and which a later job could start trusting.

## Delivery

§1: one code PR with the line, a comment above it saying why, and the test. Its files are unpatrolled (basetobase/config/basetobase.json:27), so it gets the neutral check; basetobase-ci's tests gate it.

## Decisions

- `cache-mode: none` at the workflow level **(designer's call)**. Why: the job runs pull request code under a trusted trigger, so least privilege is no cache access, and the workflow level covers jobs added later. Over: job-level `none`, which a new job would silently skip. Accepts: no job in this workflow can ever use a cache without editing this line.
- `cache: false` and `package-manager-cache: false` stay **(designer's call)**. Why: they keep the two actions ("Why") from attempting a cache step the token refuses, and stay correct if the key is ever removed. Over: removing them as redundant. Accepts: two lines that repeat the key's effect.

## Left to the builder

The test's wording and the comment's wording.

## Design review

Panel: GOAL, BLD, QLT, INF, SEC, FUN. Why: a short design whose Fit, Infrastructure, Security and How we'll know it works sections are not None; Scaling is None.

Round 1:
Pre-check: 7 found, 7 fixed
