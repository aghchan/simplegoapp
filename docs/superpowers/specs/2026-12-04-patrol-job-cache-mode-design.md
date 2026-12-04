# Patrol job cache access: none

- Size: short
- Status: in review
- From: the plan-files design review, SEC-13 (raised as pre-existing and left to its own design); https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

## What we're building

A workflow-level `cache-mode: none` in `.github/workflows/basetobase-agent.yml`, and a guard step that fails the job unless the runner reports that mode, so every patrol agent job runs with no GitHub Actions cache access. It protects the trusted builds that restore caches from main's scope ("Why").

## Why

Every patrolled PR is the owner's own same-repo PR (basetobase/dispatch/src/github/webhook.ts:92-94, basetobase/dispatch/src/reconcile/cron.ts:59-65; the refresh bot's PRs touch only unpatrolled files, basetobase/dispatch/src/reconcile/pr.ts:138-147), and most are written by Claude sessions. Main has not accepted their code yet: a session's unreviewed edits, a dependency the PR's go.mod or package.json pulls in, or PR content that steers the agent into running something. Patrol exists because that code is not yet trusted.

The agent job checks out the PR's head (basetobase-agent.yml:61) into the directory the forwarder hands the agent (:75, :81), and the agent runs that code (:64 says so). Dispatch dispatches the job on the default branch (basetobase/dispatch/src/run/do.ts:482), and `workflow_dispatch` may write caches in that branch's scope (https://github.com/github/docs/blob/main/content/actions/reference/workflows-and-actions/dependency-caching.md, :268-270, read 2026-12-04); with `cache-mode` omitted, a trusted trigger gets `write` (same file, :306). `cache: false` and `package-manager-cache: false` (basetobase-agent.yml:68, :72) only stop those two actions from caching, so the job restores no cache today; the job's token keeps write. Code in the job has passwordless sudo (https://github.com/github/docs/blob/main/content/actions/reference/runners/github-hosted-runners.md, :80, read 2026-12-04), so nothing inside the runner keeps that token from it. A cache it saved in main's scope would be restored by ci.yml's `setup-go` (ci.yml:13-15, caching on by default) on every later push and pull request, since runs restore the default branch's caches (dependency-caching.md:243). The patrol job is the only path from unaccepted code into main's scope ("Goals, non-goals, anti-goals").

Why now: the plan-files review surfaced it, and the plan-files and release-tags work adds agent runs. Success: the pre-merge run in "How we'll know it works" logs `cache mode: none`, the test pins the workflow, and every agent job after the merge logs the same line.

## Goals, non-goals, anti-goals

Goal: every agent job runs, with cache access none, enforced by GitHub's scoped cache tokens (dependency-caching.md:291) and shown by the guard step's log line.

Non-goal: the other workflows. Their `pull_request` runs write caches only to the PR's merge ref (dependency-caching.md:247). Their runs that may write main's scope run main's own files: ci.yml's push to main (ci.yml:3-4), basetobase-ci.yml's push to main and `workflow_dispatch` (basetobase-ci.yml:3-4, :12), and basetobase-trail-names.yml's schedule and `workflow_dispatch` (basetobase-trail-names.yml:13, :16). A `workflow_dispatch` on another branch writes only that branch's scope, which main's runs cannot restore (dependency-caching.md:243-245). Only the agent job runs unaccepted code on main's ref.

Anti-goal: a patrol job that no longer starts. The pre-merge run catches it before main carries the change.

## Fit with existing features

- basetobase-agent.yml: gains the key at the top, with a comment saying why, and a guard step right after the two checkouts (:54, :58), before setup-go, that logs exactly `cache mode: <ACTIONS_CACHE_MODE>` and fails the job unless the value is `none`. The comment at :64 is reworded to say the two flags keep those actions from trying a cache the workflow already denies.
- Dispatch dispatches the workflow as before (`dispatchWorkflow`, basetobase/dispatch/src/github/client.ts:156, called at do.ts:482), with the same inputs; the forwarder is unchanged.
- basetobase/CLAUDE.md:38, the Agent jobs bullet, gains one clause: the workflow sets `cache-mode: none` because the job runs PR code, a guard step checks it, and agent-workflow.test.ts pins both.
- The job restores no cache today ("Why"), so its runs see no change but the guard step's line.

## API contract

None, because no endpoint changes.

## Data model and migrations

None, because no table changes.

## Scaling

None, because the job's load is unchanged but for one short guard step, and it uses no cache today ("Why").

## Infrastructure and dependencies

- `cache-mode` is a github.com workflow key (https://github.com/github/docs/blob/main/data/features/actions-cache-mode.yml, `fpt: '*'`, read 2026-12-04; syntax at https://github.com/github/docs/blob/main/content/actions/reference/workflows-and-actions/workflow-syntax.md, :421-439, read 2026-12-04).
- The guard step uses `actions/github-script@v9`, pinned by major like the workflow's other actions (`actions/checkout@v6`, :54). It is a JavaScript action (`using: node24`, https://github.com/actions/github-script/blob/v9/action.yml, read 2026-12-04), so the runner gives it `ACTIONS_CACHE_MODE`, which `run` steps do not get (dependency-caching.md:318). The `v9` tag exists (`git ls-remote https://github.com/actions/github-script`, read 2026-12-04). Its token input defaults to the job's own `contents: read` token, and the script makes no API call.
- No new service, secret or cost. The guard step's time is measured on the pre-merge run and posted with it ("How we'll know it works").

## Security

- Callers are unchanged: Dispatch's App dispatches the job, and its permissions stay `contents: read` and `id-token: write` (basetobase-agent.yml:25-27). Cache access goes from `write` to `none` (dependency-caching.md:311).
- The guard step runs main's workflow text before the agent starts, and it reads only an environment variable.
- What this does not cover: code with sudo can still read the job's runtime token. The barrier is that token's server-side scope (dependency-caching.md:291), which this design takes from GitHub's docs and does not test; the guard shows the mode the runner granted.
- Jobs already running at the merge keep the old file. §1 merges only when no agent job is in flight: `gh api 'repos/aghchan/simplegoapp/actions/workflows/basetobase-agent.yml/runs?status=in_progress'` and the same with `status=queued` both read `total_count` 0 just before the merge. A GitHub re-run of an older job reaches PR code only if Dispatch answers its brief, and Dispatch answers 410 once that agent is done (basetobase/CLAUDE.md:36); the owner's retries dispatch a fresh run, which uses the new file (basetobase/CLAUDE.md:27).
- No secret or personal data moves.

## Failure and rollback

- GitHub refuses the key: the pre-merge run fails to start, and nothing has shipped.
- After the merge, a refused dispatch becomes the agent's failure `dispatch failed: <message>` (do.ts:479-492), which fails the check and shows on the dashboard.
- The guard fails (the mode is not `none`, or GitHub stops setting `ACTIONS_CACHE_MODE`): every agent job fails loudly. A skipped cache step never fails a job (workflow-syntax.md:439), so only the guard can.
- The fix for either is a PR to basetobase-agent.yml, which gets the neutral check ("Delivery"), then the owner's retry of the failed agents (basetobase/CLAUDE.md:27).
- A revert of §1 brings back `write` for PR code. The owner accepts that risk for as long as the revert stands; the revert PR's description says so and names the follow-up, a fix PR that restores the key.

## How we'll know it works

- **Test** (basetobase/shared/test/agent-workflow.test.ts, following config.test.ts's readFileSync and regex form, basetobase/shared/test/config.test.ts:37-55, picked up by basetobase/vitest.config.ts:10). A helper, `cacheModeProblems(text)`, takes every line that holds `cache-mode` and is not a comment, and returns a problem unless there is exactly one, `cache-mode: none` at column 0 before `jobs:`. Rows that must give a problem: the line removed; the line moved under `jobs.agent`; a flow-style `{ cache-mode: write }` in a job; the line present only as a comment; the value `read`. The real file gives none. The test also asserts that the guard step's `uses: actions/github-script@v9` comes before the forwarder's `exec node` step (basetobase-agent.yml:75), and that `cache: false` and `package-manager-cache: false` are present. basetobase-ci runs it on the PR, since its `pull_request` paths include `.github/workflows/basetobase-*.yml` (basetobase-ci.yml:10).
- **Pre-merge run.** With the owner's approval, given at sign-off, the builder dispatches basetobase-agent.yml on the §1 branch, with run_id `cache-mode-check`, agent_id `check`, a random nonce and the PR head as sha. Expected: the run starts, so GitHub accepts the key; the guard logs `cache mode: none` and passes; the forwarder is refused its brief and the job fails there. The refusal is harmless: an unknown run has no stored state, so `authorize` finds nothing and `brief` and `failure` answer forbidden without writing (do.ts:262-280, basetobase/dispatch/src/routes/agent.ts:57-60, :88-93). The OIDC check accepts any ref of this workflow (basetobase/dispatch/src/auth/oidc.ts:18-28), so the refusal is the unknown run, not the branch. The failure-report step's call is refused too, and that step is `continue-on-error` (basetobase-agent.yml:89-91). The run's link, the guard's line and the guard step's duration are posted on the §1 PR before merge.
- **After merge.** The builder posts the first patrol job's guard line on the §1 PR.

## Approaches

- Workflow-level `none` (picked): it binds every job the workflow has or gains.
- Job-level `none` on `agent`: the same today, but a job added later would default to `write`.
- `read`: lets the job restore main's caches, which it does not need, and which a later job could start trusting.

## Delivery

§1: one code PR with the key and its comment, the guard step, the reworded :64 comment, the basetobase/CLAUDE.md clause and the test. Its files are unpatrolled (basetobase/config/basetobase.json:27), so it gets the neutral check; basetobase-ci's tests gate it. The pre-merge run comes before merge, and §1 merges only when no agent job is in flight ("Security").

## Decisions

- `cache-mode: none` at the workflow level **(designer's call)**. Why: the job runs unaccepted code under a trusted trigger on main's ref, so least privilege is no cache access, and the workflow level covers jobs added later. Over: job-level `none`, which a new job would silently skip. Accepts: no job in this workflow can use a cache without editing this line.
- `cache: false` and `package-manager-cache: false` stay, pinned by the test **(designer's call)**. Why: they keep the two actions from attempting a cache step the token refuses, and stay correct if the key is ever removed. Over: removing them as redundant. Accepts: two lines that repeat the key's effect.
- The guard fails the job rather than warning **(designer's call)**. Why: it is the only check that runs on every job, and a warning in a log nobody reads protects nothing. Over: logging the mode without failing. Accepts: if GitHub ever stops setting `ACTIONS_CACHE_MODE`, every agent job fails until a fix PR.
- A pre-merge dispatch on the §1 branch **(designer's call)**. Why: it is the only way to see GitHub accept the key before main carries it, since the job runs only by dispatch and Dispatch dispatches it on main ("Why"). Over: detecting a refusal after the merge and reverting, which fails every agent job meanwhile. Accepts: one failed throwaway run and two refused calls to Dispatch.
- Rollback is a revert, which reopens `write` while it stands **(designer's call)**. Why: the pre-merge run leaves only a guard or dispatch failure after the merge, and a revert is the fastest way back to running agents. Over: dispatching the agent workflow on a dedicated non-default ref, so any cache it wrote landed outside main's scope (dependency-caching.md:243-245), which is a Dispatch change and a branch kept equal to main. Accepts: while a revert stands, agent jobs have cache write again, and the revert PR names the fix PR that ends it ("Failure and rollback").
- The rule is recorded in basetobase/CLAUDE.md as well as the comment and the test **(designer's call)**. Why: that file is where the agent jobs' rules live (:38), and a session extending the workflow reads it first. Over: the comment and the test alone. Accepts: one more place to keep in step.

## Left to the builder

The wording of the comments, the guard's script and its failure message, and the test names.

## Design review

Panel: GOAL, BLD, QLT, INF, SEC, FUN. Why: a short design whose Fit, Infrastructure, Security and How we'll know it works sections are not None; Scaling is None.

Round 1:
Pre-check: 7 found, 7 fixed
- GOAL-1 Why names no source of hostile code, but Dispatch runs agent jobs only on the owner's own same-repo PRs, so doing nothing is unrebutted: revised Why
- GOAL-2 Non-goal's reason is false: ci.yml and basetobase-ci run PR code on pull_request, not only main's code: revised Goals, non-goals, anti-goals
- GOAL-3 Anti-goal can land on main with the goal and the gate green: nothing tests GitHub's acceptance of the key before merge: revised How we'll know it works
- QLT-1 Non-goal claims other workflows run only main's code; two run PR code: revised Goals, non-goals, anti-goals
- QLT-2 Where the new workflow test lives and why it is a text-line test: revised How we'll know it works
- QLT-3 No decision on recording the invariant in the directory's CLAUDE.md: revised Fit with existing features
- QLT-4 Two cache-off flags kept beside a workflow-level key that makes them inert: revised Decisions
- SEC-1 Non-goal rests on a false fact: ci.yml and basetobase-ci.yml run pull request code: revised Goals, non-goals, anti-goals
- SEC-2 Agent runs dispatched before the merge, and GitHub re-runs of them, keep cache write in main's scope: revised Security
- SEC-3 Rollback by revert restores cache write for PR code, with no stated acceptance or end date: revised Failure and rollback
- FUN-1 No committed or live check proves the agent job's cache access is actually none: revised How we'll know it works
- FUN-2 The test is a line-match on YAML and can pass while the key is inert: revised How we'll know it works
- FUN-3 The live post-merge evidence has no trigger, owner or deadline: revised How we'll know it works
- FUN-4 Rollback and the 'GitHub refuses the key' failure are asserted, not tested or sourced: revised Failure and rollback
- FUN-5 Other cache paths in the job are not enumerated: revised Security
- FUN-6 Keeping `cache: false` and `package-manager-cache: false` removes the only observable difference and is untested: revised Decisions

Round 2:
Pre-check: 8 found, 7 fixed (the eighth read the round-1 challenge lines as pre-check findings)
