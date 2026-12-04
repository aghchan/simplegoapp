# Patrol job cache access: none

- Size: short
- Status: in review
- From: the plan-files design review, SEC-13 (raised as pre-existing and left to its own design); https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

## What we're building

A workflow-level `cache-mode: none` in `.github/workflows/basetobase-agent.yml`; a guard step, main's own code, that fails the job unless the runner reports that mode; and, once after the merge, a purge of every cache in main's scope. Together they stop patrol agent jobs from saving caches that the trusted builds restore from main's scope ("Why").

## Why

Every patrolled PR is the owner's own same-repo PR (basetobase/dispatch/src/github/webhook.ts:92-94, basetobase/dispatch/src/reconcile/cron.ts:59-65; the refresh bot's PRs touch only unpatrolled files, basetobase/dispatch/src/reconcile/pr.ts:138-147), and most are written by Claude sessions. Main has not accepted their code yet: a session's unreviewed edits, a dependency the PR's go.mod or package.json pulls in, or PR content that steers the agent into running something. Patrol exists because that code is not yet trusted.

The agent job checks out the PR's head (basetobase-agent.yml:61) into the directory the forwarder hands the agent (:75, :81), and the agent runs that code (:64 says so). Dispatch dispatches the job on the default branch (basetobase/dispatch/src/run/do.ts:482), and `workflow_dispatch` may write caches in that branch's scope (https://github.com/github/docs/blob/main/content/actions/reference/workflows-and-actions/dependency-caching.md, :268-270, read 2026-12-04); with `cache-mode` omitted, a trusted trigger gets `write` (same file, :306). `cache: false` and `package-manager-cache: false` (basetobase-agent.yml:65-72) stop those two actions from caching, so the job restores and saves no cache today; the job's token keeps write. Code in the job has passwordless sudo (https://github.com/github/docs/blob/main/content/actions/reference/runners/github-hosted-runners.md, :80, read 2026-12-04), so nothing inside the runner keeps that token from it. A cache it saved in main's scope would be restored by ci.yml's `setup-go` (ci.yml:13-15, caching on by default) on every later push and pull request, since runs restore the default branch's caches (dependency-caching.md:243). A saved cache cannot be changed (:34) and is removed only after 7 days unused (:359), so one restored on every push stays. The job has run this way since the workflow landed, so main's scope may already hold such a cache. The patrol job is the only path from unaccepted code into main's scope ("Goals, non-goals, anti-goals").

Why now: the plan-files review surfaced it, and the plan-files and release-tags work adds agent runs. Success is in "How we'll know it works".

## Goals, non-goals, anti-goals

Goal: every agent job runs with cache mode `none`, granted by the runner and shown by the guard's log line, and main's scope holds no cache an agent job could have saved. GitHub's docs say its scoped cache tokens enforce the mode server-side (dependency-caching.md:291); this design does not test that ("Decisions").

Non-goal: the other workflows. Their `pull_request` runs write caches only to the PR's merge ref (dependency-caching.md:247). Their runs that may write main's scope run main's own files: ci.yml's push to main (ci.yml:3-4), basetobase-ci.yml's push to main and `workflow_dispatch` (basetobase-ci.yml:3-4, :12), and basetobase-trail-names.yml's schedule and `workflow_dispatch` (basetobase-trail-names.yml:13, :16). A `workflow_dispatch` on another branch writes only that branch's scope, which main's runs cannot restore (dependency-caching.md:243-245). Only the agent job runs unaccepted code on main's ref.

Anti-goal: a patrol job that no longer starts. The pre-merge run, on the head that merges, catches it before main carries the change.

## Fit with existing features

- basetobase-agent.yml: gains the key at column 0 before `jobs:`, with a comment line above it saying why. A guard step, `uses: ./b2b/basetobase/forwarder/cache-guard`, goes right after the `b2b` checkout (:54-57) and before the PR checkout (:58), so it fails before any PR code is on disk. The comment at :64 is reworded to say the two flags keep those actions from trying a cache the workflow already denies.
- **The guard** (new): `basetobase/forwarder/cache-guard/action.yml` (`runs: using: node24, main: ../src/cache-guard.ts`) and `basetobase/forwarder/src/cache-guard.ts`. The program prints exactly `cache mode: <value>`, or `cache mode: (unset)` when `ACTIONS_CACHE_MODE` is unset; it exits 0 when the value is exactly `none`, and otherwise prints a `::error::` line and exits 1. It imports nothing, as forwarder/CLAUDE.md:3 asks of forwarder code, so the action needs no install step.
- forwarder/CLAUDE.md, which records the workflow's step rules (its `exec` and last-step lines), gains one line: the workflow sets `cache-mode: none` because the job runs PR code; the guard step runs before the PR checkout and fails the job unless the mode is `none`; forwarder/test pins both.
- Dispatch dispatches the workflow as before (`dispatchWorkflow`, basetobase/dispatch/src/github/client.ts:156, called at do.ts:482), with the same inputs; the forwarder's `main.ts` is unchanged.
- The job restores no cache today ("Why"), so its runs see no change but the guard step.

## API contract

None, because no endpoint changes.

## Data model and migrations

None, because no table changes.

## Scaling

None, because the job's load is unchanged but for one guard step that reads one variable, and it uses no cache today ("Why").

## Infrastructure and dependencies

- `cache-mode` is a github.com workflow key (https://github.com/github/docs/blob/main/data/features/actions-cache-mode.yml, `fpt: '*'`, read 2026-12-04; syntax at https://github.com/github/docs/blob/main/content/actions/reference/workflows-and-actions/workflow-syntax.md, :421-439, read 2026-12-04).
- The runner sets `ACTIONS_CACHE_MODE` for every node action, local ones included, when the server sends a mode, and leaves it unset otherwise; it runs an action's `main` from the action's directory joined with that path, so `../src/cache-guard.ts` resolves (https://github.com/actions/runner/blob/59540b3eb0fc69115cf94026fb3e68786b49af02/src/Runner.Worker/Handlers/NodeScriptActionHandler.cs, :81-84 and :117-118, read 2026-12-04). `run` steps never get the variable (dependency-caching.md:318).
- The guard is erasable TypeScript run by the runner's own node24, as the forwarder's step runs `main.ts` under Node 24 (basetobase-agent.yml:71, :75). The pre-merge run shows the runner's node24 runs it.
- No new service, secret or third-party action. The guard step's time is measured on the pre-merge run and posted with it.

## Security

- Callers are unchanged: Dispatch's App dispatches the job, and its permissions stay `contents: read` and `id-token: write` (basetobase-agent.yml:25-27). Cache access goes from `write` to `none` (dependency-caching.md:311).
- The guard is main's code from the `b2b` checkout, which takes the dispatched ref (:54-57, no `ref:`), and it reads only one environment variable.
- What this does not cover: code with sudo can still read the job's runtime token. The barrier is that token's server-side scope, taken from GitHub's docs ("Goals, non-goals, anti-goals").
- Old-file runs. A run takes the workflow file of the ref's last commit when it is dispatched (https://github.com/github/docs/blob/main/content/actions/reference/workflows-and-actions/events-that-trigger-workflows.md, :1132, read 2026-12-04), and a GitHub re-run keeps that commit. Dispatch dispatches on webhooks and on its 5-minute cron (basetobase/CLAUDE.md:25), so runs on the old file can start up to the merge. Dispatch briefs a GitHub re-run of a live agent's job and restarts its clocks (basetobase/dispatch/src/run/machine.ts:182-184); an agent is live until 30 minutes after its brief (machine.ts:24, :613-614), and after that Dispatch answers 410 (basetobase/CLAUDE.md:36), so a re-run gets no PR code. So the purge waits: after merge commit M, the builder reads the workflow's runs in each unfinished status (`gh api --paginate 'repos/aghchan/simplegoapp/actions/workflows/basetobase-agent.yml/runs?status=<s>&per_page=100'` for `in_progress`, `queued`, `requested`, `waiting` and `pending`) every 5 minutes. An old-file run is one whose `head_sha` is neither M nor a descendant of it (`git merge-base --is-ancestor M <head_sha>`). The purge is ready when no old-file run is unfinished and 30 minutes have passed since the last one finished.
- The purge. The builder then asks the owner, on the §1 PR, to delete every cache listed for the `main` branch under Actions, Caches, and the owner replies with the count. The session's proxy refuses the caches API (`gh api repos/aghchan/simplegoapp/actions/caches` → 403 "Access to this GitHub Actions path is not permitted through this proxy", read 2026-12-04), so the owner does it by hand. ci.yml rebuilds its caches on its next runs.
- No secret or personal data moves.

## Failure and rollback

- GitHub refuses the key: the pre-merge run fails to start, and nothing has shipped.
- After the merge, a refused dispatch becomes the agent's failure `dispatch failed: <message>` (do.ts:479-492), which fails the check and shows on the dashboard.
- The guard fails (the mode is not `none`, or GitHub stops setting `ACTIONS_CACHE_MODE`): every agent job fails at the guard, before the PR checkout. A skipped cache step never fails a job (workflow-syntax.md:439), so only the guard can.
- The fix for either is a PR to basetobase-agent.yml or the guard, which gets the neutral check ("Delivery"), then the owner's retry of the failed agents (basetobase/CLAUDE.md:27).
- A revert of §1 brings back `write` for PR code, and a cache saved while it stands outlives it (dependency-caching.md:34, :359). The risk lasts until the fix PR that restores the key merges and the purge, with its wait, runs again after it. The revert PR's description says so and names that fix PR.

## How we'll know it works

§1 succeeds when the two tests pass, the pre-merge run passes on the head that merges, and the owner reports the purge.

- **Guard test** (basetobase/forwarder/test/cache-guard.test.ts; forwarder tests already run a child process, basetobase/forwarder/CLAUDE.md:16). It runs `node src/cache-guard.ts` with `ACTIONS_CACHE_MODE` set per row and checks the exit code and the first line of stdout. `none` exits 0 and prints `cache mode: none`. `read`, `write`, `write-only`, the empty string, `None` and ` none` each exit 1 and print `cache mode: <value>`; unset exits 1 and prints `cache mode: (unset)`.
- **Workflow test** (basetobase/forwarder/test/agent-workflow.test.ts, reading the file as config.test.ts reads basetobase-ci.yml, basetobase/shared/test/config.test.ts:37-55; picked up by basetobase/vitest.config.ts:10). A comment line is one whose first non-space character is `#`; every assertion skips comment lines. A helper, `cacheModeProblems(text): string[]`, finds each `cache-mode` key: a line matching `^\s*["']?cache-mode["']?\s*:` or holding `[{,]\s*["']?cache-mode["']?\s*:`. It returns no problem only when there is exactly one, the line is exactly `cache-mode: none`, and it comes before `jobs:`. Rows that must give a problem: the line removed; the line moved under `jobs.agent`; a flow-style `{ cache-mode: write }` in a job; a quoted `"cache-mode": none` added under the job; the line present only as a comment; the value `read`; a trailing comment on the key line. The real file gives none. The test also asserts the step order on the real file: the `b2b` checkout, then `uses: ./b2b/basetobase/forwarder/cache-guard`, then the PR checkout, then setup-go, then `exec node` (basetobase-agent.yml:75); and that `cache: false` and `package-manager-cache: false` are present. basetobase-ci runs both tests on the PR, since its `pull_request` paths include `.github/workflows/basetobase-*.yml` and `basetobase/**` (basetobase-ci.yml:10).
- **Pre-merge run.** With the owner's approval, given at sign-off, the builder dispatches basetobase-agent.yml on the §1 branch from its session (`gh api -X POST repos/aghchan/simplegoapp/actions/workflows/basetobase-agent.yml/dispatches`, with run_id `cache-mode-check`, agent_id `check`, a random nonce and the PR head as sha). If the session's proxy refuses that call, the owner starts it from the Actions tab (Run workflow, the §1 branch, the same inputs, which the builder posts). The refusal of the brief is harmless: an unknown run has no stored state, so `authorize` finds nothing and `brief` and `failure` answer forbidden without writing (do.ts:262-280, basetobase/dispatch/src/routes/agent.ts:57-60, :88-93). The OIDC check accepts any ref of this workflow (basetobase/dispatch/src/auth/oidc.ts:18-28), and Dispatch's run ids are UUIDs (basetobase/dispatch/src/reconcile/pr.ts:150), so `cache-mode-check` names no real run. It passes when the run's jobs (`gh api repos/aghchan/simplegoapp/actions/runs/<id>/jobs`) show the guard step `success` with `cache mode: none` in the job's log, and the forwarder step `failure` on the refused brief (a brief 403 exits 1, basetobase/forwarder/CLAUDE.md:8). The failure-report step's call is refused too, and that step is `continue-on-error` (basetobase-agent.yml:89-91). Any other outcome (no run, the guard failing, a failure before the forwarder step) means do not merge: the builder posts it and fixes the cause. The run's link, the guard's line and the guard step's duration are posted on the §1 PR.
- **The merging head.** Just before the merge, the builder reads the run's `head_sha` (`gh api repos/aghchan/simplegoapp/actions/runs/<id>`); it must equal the PR's head sha, and the PR's base must be main's tip. A later push, or main moving, means a new pre-merge run.
- **The purge** is reported on the §1 PR by the owner's count ("Security").

## Approaches

- Workflow-level `none` (picked): it binds every job the workflow has or gains.
- Job-level `none` on `agent`: the same today, but a job added later would default to `write`.
- `read`: lets the job restore main's caches, which it does not need, and which a later job could start trusting.

The guard's vehicle:
- A local node24 action in forwarder/ (picked): main's own code, tested by running it.
- `actions/github-script@v9` with an inline script: a third-party action on a moving tag in a job holding `id-token: write`, an API client the script never uses, and logic no test can run.
- No guard, relying on the pre-merge run: a later change that drops the mode would go unseen.

## Delivery

§1: one code PR with the key and its comment, the guard step, the guard's action and program, the reworded :64 comment, the forwarder/CLAUDE.md line and both tests. Its files are unpatrolled (basetobase/config/basetobase.json:27), so it gets the neutral check; basetobase-ci's tests gate it. Order: the pre-merge run on the merging head; the builder merges; the wait; the owner's purge ("Security").

## Decisions

- `cache-mode: none` at the workflow level **(designer's call)**. Why: the job runs unaccepted code under a trusted trigger on main's ref, so least privilege is no cache access, and the workflow level covers jobs added later. Over: job-level `none`, which a new job would silently skip. Accepts: no job in this workflow can use a cache without editing this line.
- `cache: false` and `package-manager-cache: false` stay, pinned by the test **(designer's call)**. Why: they keep the two actions from attempting a cache step the token refuses, and stay correct if the key is ever removed. Over: removing them as redundant. Accepts: two lines that repeat the key's effect.
- The guard fails the job rather than warning **(designer's call)**. Why: it is the only check that runs on every job, and a warning in a log nobody reads protects nothing. Over: logging the mode without failing. Accepts: if GitHub ever stops setting `ACTIONS_CACHE_MODE`, every agent job fails until a fix PR.
- The guard is a local action in forwarder/, run before the PR checkout **(designer's call)**. Why: it is main's code from the `b2b` checkout, a test runs its pass and fail paths, and it adds no third-party action to a job that can mint an OIDC token. Over: `actions/github-script@v9` inline, or pinned to a commit ("Approaches"). Accepts: an action directory and one more program in forwarder/, and that the runner's node24 running TypeScript is shown by the pre-merge run, not by a test.
- A pre-merge dispatch on the §1 branch, on the head that merges **(designer's call)**. Why: it is the only way to see GitHub accept the key before main carries it, since the job runs only by dispatch and Dispatch dispatches it on main ("Why"), and a run on an older head proves nothing about the file that merges. Over: detecting a refusal after the merge and reverting, which fails every agent job meanwhile. Accepts: one failed throwaway run per push, and two refused calls to Dispatch each.
- One purge of main's caches after the merge, by the owner **(designer's call; the owner approves it at sign-off)**. Why: runs on the old file can start up to the merge, a GitHub re-run can repeat one while its agent is live ("Security"), and caches saved before this change may exist; deleting main's caches once those runs are over removes all of them. Over: a check that no agent job is in flight just before the merge, which leaves a gap before the merge and misses re-runs. Accepts: ci.yml's next runs on main and on PRs build without a cache once, and the owner deletes the caches by hand, since the session's proxy refuses that API.
- No probe of GitHub's server-side enforcement **(designer's call)**. Why: under `none` the cache toolkit skips the call itself (dependency-caching.md:315), so a probe would have to call the cache service's own protocol, which GitHub does not document. Over: a one-off probe run on a throwaway branch. Accepts: the server side rests on GitHub's docs (dependency-caching.md:291), and the Goal says so.
- Rollback is a revert, which reopens `write` while it stands **(designer's call)**. Why: the pre-merge run leaves only a guard or dispatch failure after the merge, and a revert is the fastest way back to running agents. Over: dispatching the agent workflow on a dedicated non-default ref, so any cache it wrote landed outside main's scope (dependency-caching.md:243-245), which is a Dispatch change and a branch kept equal to main. Accepts: the risk lasts until the fix PR merges and the purge runs again ("Failure and rollback").
- The rule is recorded in forwarder/CLAUDE.md as well as the comment and the tests **(designer's call)**. Why: that file holds the workflow's step rules and the guard's code, and a session changing the workflow's steps reads it. Over: a clause in basetobase/CLAUDE.md:38's Agent jobs bullet, which would split the step rules across two files. Accepts: one more place to keep in step.

## Left to the builder

The wording of the comments and of the guard's `::error::` line, and the test names.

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
- GOAL-4 The pre-merge run is not tied to the commit that merges, so a later push can land a workflow GitHub never accepted: revised How we'll know it works
- BLD-1 Test matcher on `cache-mode` lines is open, and the builder-written guard text can trip it: revised How we'll know it works
- BLD-2 Merge gate checks two statuses, names no merger, and leaves a dispatch window open: revised Security
- BLD-3 Post-merge evidence step has no trigger, bound or fallback: revised How we'll know it works
- BLD-4 The guard's vehicle, actions/github-script@v9, is chosen in Infrastructure but not listed as a decision: revised Decisions
- QLT-2 Test moved to shared/test, whose files each test a shared/src module; the workflow-step invariants live in forwarder: revised How we'll know it works
- QLT-5 CLAUDE.md clause says the test pins the guard; the test pins only a `uses:` line and its order: revised Fit with existing features
- QLT-6 The guard's wording is left to the builder, but the test counts every non-comment line holding `cache-mode`: revised How we'll know it works
- QLT-7 Guard mechanism (inline github-script) picked with no alternative in Approaches or Decisions: revised Approaches
- SEC-2 Agent runs dispatched before the merge, and GitHub re-runs of them, keep cache write in main's scope: revised Security
- SEC-3 The revert's accepted risk is said to end with the revert, but caches saved meanwhile persist in main's scope: revised Failure and rollback
- SEC-4 Caches agent jobs may already have saved in main's scope stay restorable after §1, and nothing purges them: revised Security
- FUN-7 The guard's fail-closed behaviour is untested: only its position is pinned and the pre-merge run shows the pass path: revised How we'll know it works
- FUN-8 Pre-merge run: dispatch credential, freshness after later pushes, and the pass criterion for a run that is red by design are not stated: revised How we'll know it works
- FUN-9 cacheModeProblems counts any non-comment line holding 'cache-mode', which collides with guard wording left to the builder: revised How we'll know it works
- FUN-10 Server-side enforcement, the thing the Goal names, is taken from docs although a cheap probe exists: revised Goals, non-goals, anti-goals
- FUN-11 Merge-time in-flight check: the gap between check and merge, and the statuses it reads, are unstated: revised Security

Round 3:
Pre-check: 5 found, 4 fixed (the fifth read a stale local copy of github-hosted-runners.md; the live file's :80 states passwordless sudo)
