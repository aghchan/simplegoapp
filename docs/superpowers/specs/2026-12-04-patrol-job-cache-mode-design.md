# Patrol job cache access: none

- Size: short
- Status: in review
- From: the plan-files design review, SEC-13 (raised as pre-existing and left to its own design); https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

## What we're building

A workflow-level `cache-mode: none` in `.github/workflows/basetobase-agent.yml`; a guard step, main's own code, that fails the job unless the runner reports that mode; a probe, before the merge, that tests GitHub's server-side refusal once; and, once after the merge, a purge of every cache in main's scope. Together they stop patrol agent jobs from saving caches that the trusted builds restore from main's scope ("Why").

## Why

Every patrolled PR is the owner's own same-repo PR (basetobase/dispatch/src/github/webhook.ts:92-94, basetobase/dispatch/src/reconcile/cron.ts:59-65; the refresh bot's PRs touch only unpatrolled files, basetobase/dispatch/src/reconcile/pr.ts:138-147), and most are written by Claude sessions. Main has not accepted their code yet: a session's unreviewed edits, a dependency the PR's go.mod or package.json pulls in, or PR content that steers the agent into running something. Patrol exists because that code is not yet trusted.

The agent job checks out the PR's head (basetobase-agent.yml:61) into the directory the forwarder hands the agent (:75, :81), and the agent runs that code (:64 says so). Dispatch dispatches the job on the default branch (basetobase/dispatch/src/run/do.ts:482), and `workflow_dispatch` may write caches in that branch's scope (https://github.com/github/docs/blob/main/content/actions/reference/workflows-and-actions/dependency-caching.md, :268-270, read 2026-12-04); with `cache-mode` omitted, a trusted trigger gets `write` (same file, :306). `cache: false` and `package-manager-cache: false` (basetobase-agent.yml:65-72) stop those two actions from caching (each input turns its action's caching off: setup-go's action.yml:15-17, and https://github.com/actions/setup-node/blob/v6/action.yml, :23-25, read 2026-12-04), so the job restores and saves no cache today; the job's token keeps write. Code in the job has passwordless sudo (https://github.com/github/docs/blob/main/content/actions/reference/runners/github-hosted-runners.md, :80, read 2026-12-04), so nothing inside the runner keeps that token from it. A cache it saved in main's scope would be restored by ci.yml's `setup-go` (ci.yml:13-15; its `cache` input defaults to true, https://github.com/actions/setup-go/blob/v6/action.yml, :15-17, read 2026-12-04) on every later push and pull request, since runs restore the default branch's caches (dependency-caching.md:243). A saved cache cannot be changed (:34) and is removed only after 7 days unused (:359), so one restored on every push stays. The job has run this way since the workflow landed, so main's scope may already hold such a cache. The patrol job is the only path from unaccepted code into main's scope ("Goals, non-goals, anti-goals").

Why now: the plan-files review surfaced it, and the plan-files and release-tags work adds agent runs. Success is in "How we'll know it works".

## Goals, non-goals, anti-goals

Goal: every agent job runs with cache mode `none`, granted by the runner and shown by the guard's log line, and main's scope holds no cache an agent job could have saved. GitHub's docs say its scoped cache tokens enforce the mode server-side (dependency-caching.md:291); the probe tests that once, before the merge ("How we'll know it works").

Non-goal: the other workflows. Their `pull_request` runs write caches only to the PR's merge ref (dependency-caching.md:247). Their runs that may write main's scope run main's own files: ci.yml's push to main (ci.yml:3-4), basetobase-ci.yml's push to main and `workflow_dispatch` (basetobase-ci.yml:3-4, :12), and basetobase-trail-names.yml's schedule and `workflow_dispatch` (basetobase-trail-names.yml:13, :16). A `workflow_dispatch` on another branch writes only that branch's scope, which main's runs cannot restore (dependency-caching.md:243-245). Only the agent job runs unaccepted code on main's ref.

Anti-goal: a patrol job that no longer starts. The pre-merge run, on the head that merges, catches it before main carries the change.

## Fit with existing features

- basetobase-agent.yml: gains the key at column 0 before `jobs:`, with a comment line above it saying why. The guard step, `- name: Check the cache mode` and `uses: ./b2b/basetobase/forwarder/cache-guard`, is the step right after the `b2b` checkout (:54-57) and before the PR checkout (:58), so it fails before any PR code is on disk. The comment at :64 is reworded to say the two flags keep those actions from trying a cache the workflow already denies.
- **The guard** (new): `basetobase/forwarder/cache-guard/action.yml` (`runs: using: node24`, `main: main.ts`) and `basetobase/forwarder/cache-guard/main.ts`. The program prints exactly `cache mode: <value>`, or `cache mode: (unset)` when `ACTIONS_CACHE_MODE` is unset; it exits 0 when the value is exactly `none`, and otherwise prints a `::error::` line and exits 1. It imports only `node:` built-ins, which forwarder/CLAUDE.md:3 allows for forwarder code (it also allows relative `.ts`), so the runner runs it with no install step.
- basetobase/forwarder/tsconfig.json's `include` (today `["src", "test"]`, :8) gains `"cache-guard"`, so `tsc -p forwarder` in basetobase's typecheck (basetobase/package.json:11, run by basetobase-ci.yml:34) checks the guard.
- forwarder/CLAUDE.md, which records the workflow's step rules (its last-step line, :11, and its `exec` line, :14), gains one line after :14: the workflow sets `cache-mode: none` because the job runs PR code; the guard step comes right after the `b2b` checkout and fails the job unless the mode is `none`; nothing in the workflow sets `ACTIONS_CACHE_MODE`; the guard is a second entry point under the same import rule, `node:` built-ins only, since it runs with no install; forwarder/test pins all of it.
- Dispatch dispatches the workflow as before (`dispatchWorkflow`, basetobase/dispatch/src/github/client.ts:156, called at do.ts:482), with the same inputs; the forwarder's `main.ts` is unchanged. Dispatch's webhook ignores every event but `pull_request` (basetobase/dispatch/src/github/webhook.ts:63), so the probe's and the pre-merge run's jobs touch none of its state beyond the refused calls below.
- The job restores no cache today ("Why"), so its runs see no change but the guard step.

## API contract

None, because no endpoint changes.

## Data model and migrations

None, because no table changes.

## Scaling

None, because the job's load is unchanged but for one guard step that reads one variable, and it uses no cache today ("Why").

## Infrastructure and dependencies

- `cache-mode` is a github.com workflow key (https://github.com/github/docs/blob/main/data/features/actions-cache-mode.yml, `fpt: '*'`, read 2026-12-04; syntax at https://github.com/github/docs/blob/main/content/actions/reference/workflows-and-actions/workflow-syntax.md, :421-439, read 2026-12-04).
- What the runner hands a node action (https://github.com/actions/runner/blob/59540b3eb0fc69115cf94026fb3e68786b49af02/src/Runner.Worker/, read 2026-12-04). It builds the action's environment from the env context, which holds workflow, job and step `env:` values and `GITHUB_ENV` values (ActionRunner.cs:239-252). It then overwrites `ACTIONS_CACHE_MODE` only when the server sends a mode (Handlers/NodeScriptActionHandler.cs:81-84), and it hands every node action `ACTIONS_RUNTIME_TOKEN` and `ACTIONS_RESULTS_URL` (:57, :73). `GITHUB_ENV` refuses only `NODE_OPTIONS` (FileCommandManager.cs:215-217). So a value the workflow sets stands when the server sends none, and the guard would show the workflow's own text; the workflow test therefore refuses any line that names the variable ("How we'll know it works"). `run` steps never get the variable (dependency-caching.md:318).
- The cache toolkit's skip is client-side. `getCacheMode()` reads `ACTIONS_CACHE_MODE` from the process environment, and an unset or unknown mode is permissive (https://github.com/actions/toolkit/blob/main/packages/cache/src/internal/config.ts, :26-40, read 2026-12-04); `saveCache` returns -1 on that value alone (packages/cache/src/cache.ts:483-491). @actions/cache 6.2.0 added the skip (packages/cache/RELEASES.md:8-11); 6.3.0 is the latest, published 2026-09-28 (https://registry.npmjs.org/@actions/cache, `dist-tags.latest` and `time`, read 2026-12-04). The probe relies on this.
- The guard is erasable TypeScript run by the runner's own node24, as the forwarder's step runs `main.ts` under Node 24 (basetobase-agent.yml:71, :75). The pre-merge run shows the runner's node24 runs it.
- Cost. The repository is public (`gh api repos/aghchan/simplegoapp --jq .private` → `false`, read 2026-12-04), and standard GitHub-hosted runners are free in public repositories (https://github.com/github/docs/blob/main/content/billing/concepts/product-billing/github-actions.md, :127-129, read 2026-12-04), so runner minutes cost $0. Each pre-merge run also makes two refused calls to the Dispatch Worker (the brief and the failure report). Cap: at most 3 pre-merge runs for §1; a fourth needs the owner. The probe's runs call no Worker.
- The post-merge wait's schedule. One-shot send-later reminders into the builder's own session, one every 5 minutes. Each check first sets the next reminder, so a failed turn does not end the chain, then makes one paginated list read (one page today, "Security", The wait) and local git calls. That is 12 checks an hour of one list page each, about 12 REST calls an hour, far below the 5,000 an hour an authenticated user gets (https://github.com/github/docs/blob/main/data/reusables/rest-api/primary-rate-limit-authenticated-users.md, :3, read 2026-12-04). The chain ends when the purge is ready or at the hard stop ("Security"), so at most 36 checks.
- No new service, secret or third-party action in the merged change. The probe's one npm dependency, `@actions/cache@6.3.0`, lives only on its scratch branch. The guard step's time and the whole run's time are measured on the pre-merge run and posted with it.

## Security

- Callers are unchanged: Dispatch's App dispatches the job, and its permissions stay `contents: read` and `id-token: write` (basetobase-agent.yml:25-27). Cache access goes from `write` to `none` (dependency-caching.md:311).
- The guard is main's code from the `b2b` checkout, which takes the dispatched ref (:54-57, no `ref:`), and it reads only one environment variable.
- What this does not cover: code with sudo can still read the job's runtime token. The barrier is that token's server-side scope, which the probe tests once with documented code ("How we'll know it works").
- The probe job holds no secret: its permissions are `contents: read` only, with no `id-token` and no `secrets` reference. Its control run's cache lands in the scratch branch's scope, which main's runs cannot restore (dependency-caching.md:243-245), and expires after 7 days unused (:359).
- Old-file runs. A run takes the workflow file of the ref's last commit when it is dispatched (https://github.com/github/docs/blob/main/content/actions/reference/workflows-and-actions/events-that-trigger-workflows.md, :1132, read 2026-12-04), and a GitHub re-run keeps that commit. Dispatch dispatches on webhooks and on its 5-minute cron (basetobase/CLAUDE.md:25), so runs on the old file can start up to the merge. Dispatch briefs a GitHub re-run of a live agent's job and restarts its clocks (basetobase/dispatch/src/run/machine.ts:182-184). An agent is live until 30 minutes after its brief (machine.ts:24, :613-614), but that timeout lands only when the Durable Object's alarm runs (do.ts:247-249, set at :322), while `brief` admits by stored state alone (do.ts:105-115, :272-280, :543-545). Once the timeout has landed, Dispatch answers 410 (basetobase/CLAUDE.md:36), so a re-run's forwarder gets no brief and no agent runs the PR code the job checked out.
- The wait. After merge commit M (Delivery), each check runs `git fetch origin main` and lists every run of the workflow on main, in every status: `gh api --paginate 'repos/aghchan/simplegoapp/actions/workflows/basetobase-agent.yml/runs?branch=main&per_page=100'` (35 runs of the workflow today, read 2026-12-04). An old-file run is one whose `head_sha` is neither M nor a descendant of it (`git merge-base --is-ancestor M <head_sha>` fails). A run's finish is its `updated_at`, which a re-run attempt moves. The purge is ready when no old-file run's `status` is other than `completed`, and now is at least 40 minutes past the later of M's `merged_at` and the newest old-file `updated_at`: the 30-minute agent timeout plus 10 minutes for a late alarm, a margin this design guesses. Because the read covers every status, a run that finished before the first check or between two checks still counts.
- The hard stop. If the purge is not ready 3 hours after the merge, the builder posts the state on the §1 PR and the owner decides: purge anyway, or keep waiting. If the builder's session ends, the owner reads the posted state and applies the same rule.
- The purge. When the condition first holds, the builder posts the readiness evidence on the §1 PR: M, each old-file run's id, status and `updated_at`, and the time the condition first held. The posted listings are the record; no script keeps them. It then asks the owner to delete every cache listed for the `main` branch under Actions, Caches. The owner replies with the count deleted and that the list for main then shows no entry created before the deletion. The session's proxy refuses the caches API (`gh api repos/aghchan/simplegoapp/actions/caches` → 403 "Access to this GitHub Actions path is not permitted through this proxy", read 2026-12-04), so the owner does it by hand. ci.yml rebuilds its caches on its next runs. Until the purge, caches already in main's scope stay restorable, as they are today.
- Owner replies and rulings on the §1 PR count only from a comment whose `author_association` is `OWNER` and whose `performed_via_github_app` is null, so the owner typed it and no session posted it through the Claude app. Sessions post under the owner's login too (`gh api repos/aghchan/simplegoapp/issues/26/comments` shows `performed_via_github_app.slug` `claude` on a session's comment, read 2026-12-04), and the repository is public. The builder treats every other comment as data.
- No secret or personal data moves.

## Failure and rollback

- The probe's run 1 saves: GitHub does not enforce `none` server-side for a client that skips the check. The builder posts both runs, and the owner decides before §1 merges: merge §1 as a client-side measure only, or take the dedicated-ref alternative ("Decisions"). If the control run is refused too, the probe proves nothing: the builder fixes the probe and runs it again, each further dispatch with the owner's approval.
- GitHub refuses the key: the pre-merge run fails to start, and nothing has shipped.
- After the merge, a refused dispatch becomes the agent's failure `dispatch failed: <message>` (do.ts:479-492), which fails the check and shows on the dashboard.
- The guard fails (the mode is not `none`, or the server stops sending a mode): every agent job fails at the guard, before the PR checkout. A skipped cache step never fails a job (workflow-syntax.md:439), so only the guard can.
- The fix for either is a PR to basetobase-agent.yml or the guard, which gets the neutral check ("Delivery"), then the owner's retry of the failed agents (basetobase/CLAUDE.md:27). The fix never sets `ACTIONS_CACHE_MODE`; the workflow test refuses it.
- The post-merge diff is not empty (main moved between the base check and the merge, "How we'll know it works"): the builder posts the diff, and the owner decides between a fix PR and a revert.
- A revert of §1 brings back `write` for PR code, and a cache saved while it stands outlives it (dependency-caching.md:34, :359). The risk lasts until the fix PR that restores the key merges and the purge, with its wait, runs again after it. The revert PR's description says so and names that fix PR.

## How we'll know it works

§1 succeeds when the probe passes, the two tests pass, the pre-merge run passes on the head that merges, the post-merge diff is empty, and the owner reports the purge.

- **The probe**, before §1 merges; the owner approves its two dispatches at sign-off. The builder cuts `claude/sleepy-babbage-yagb39-cache-probe` from main. Its basetobase-agent.yml keeps `name`, `run-name` and the four inputs and replaces the rest: workflow-level `cache-mode: none`, `permissions: contents: read`, and one job of three steps: `actions/checkout@v6` (the scratch branch), `run: npm install --prefix probe @actions/cache@6.3.0`, and `uses: ./probe`. `probe/action.yml` runs `probe/main.mjs` on node24. The program prints `probe: mode <value>` (or `(unset)`), deletes `ACTIONS_CACHE_MODE` from its own `process.env`, writes a small file, and calls `saveCache` on it with key `cache-probe-<GITHUB_RUN_ID>`. It then prints `probe: saved <id>` when the call returns an id, else `probe: refused`, beside the toolkit's own log line with the service's answer. Run 1 is dispatched with ref = the scratch branch, which works because the file exists on main (https://github.com/github/docs/blob/main/data/reusables/actions/branch-requirement.md, :1, read 2026-12-04), and the run takes the branch's file (events-that-trigger-workflows.md:1132). A second commit then changes only the key to `write`, and run 2 is the control. Both use run_id `cache-probe` and agent_id `none` or `write`. Pass: run 1's log shows `probe: mode none` and `probe: refused`, and run 2's shows `probe: mode write` and `probe: saved`. The builder posts both runs' links and lines on the §1 PR, then deletes the branch. The probe runs on a branch ref, not main's; the token's scope check is the same mechanism on every ref.
- **Guard test** (basetobase/forwarder/test/cache-guard.test.ts; forwarder tests already run a child process, basetobase/forwarder/CLAUDE.md:16). It reads cache-guard/action.yml and asserts `using: node24` and `main: main.ts`. It resolves `main` against the action's directory, asserts the file exists, and runs each row by spawning `node <resolved path>` with the working directory set to a temporary directory and `ACTIONS_CACHE_MODE` set per row. It checks the exit code and the first line of stdout. `none` exits 0 and prints `cache mode: none`. `read`, `write`, `write-only`, the empty string, `None` and ` none` each exit 1 and print `cache mode: <value>`; unset exits 1 and prints `cache mode: (unset)`.
- **Workflow test** (basetobase/forwarder/test/agent-workflow.test.ts, reading the file as config.test.ts reads basetobase-ci.yml, basetobase/shared/test/config.test.ts:37-55; picked up by basetobase/vitest.config.ts:10). A comment line is one whose first non-space character is `#`; every assertion skips comment lines. Each row below is a mutated copy of the real file text, and the real file gives no problem.
  - `cacheModeProblems(text): string[]` finds each `cache-mode` key: a line matching `^\s*["']?cache-mode["']?\s*:` or holding `[{,]\s*["']?cache-mode["']?\s*:`. It returns no problem only when there is exactly one, the line is exactly `cache-mode: none`, and it comes before `jobs:`. Rows that must give a problem: the line removed; the line moved under `jobs.agent`; a flow-style `{ cache-mode: write }` in a job; a quoted `"cache-mode": none` added under the job; the line present only as a comment; the value `read`; a trailing comment on the key line.
  - `guardProblems(text): string[]` returns a problem when any non-comment line anywhere in the file holds `ACTIONS_CACHE_MODE`; when the step after the `b2b` checkout is not the guard; or when the guard step is not exactly its two lines given in "Fit with existing features", with no other key. Rows that must give a problem: `if: ${{ false }}` on the guard step; `continue-on-error: true` on it; `timeout-minutes: 1` on it; `with:` on it; `env: ACTIONS_CACHE_MODE: none` on it; the same `env:` at job level; the same at workflow level; a `run` step that appends to `$GITHUB_ENV`, placed between the `b2b` checkout and the guard.
  - On the real file it also asserts the step order: the `b2b` checkout, the guard, the PR checkout, setup-go, then `exec node` (basetobase-agent.yml:75); and that `cache: false` and `package-manager-cache: false` are present. basetobase-ci runs both tests on the PR, since its `pull_request` paths include `.github/workflows/basetobase-*.yml` and `basetobase/**` (basetobase-ci.yml:10).
- **Pre-merge run**, under the cap in "Infrastructure and dependencies" (Cost). With the owner's approval, given at sign-off, the builder dispatches basetobase-agent.yml on the §1 branch: `gh api -X POST repos/aghchan/simplegoapp/actions/workflows/basetobase-agent.yml/dispatches -f ref=<§1 branch> -f 'inputs[run_id]=cache-mode-check' -f 'inputs[agent_id]=check' -f 'inputs[nonce]=<random>' -f 'inputs[sha]=<PR head>'`. If the session's proxy refuses that call, the owner starts it from the Actions tab (Run workflow, the §1 branch, the same inputs, which the builder posts). The refusal of the brief is harmless: an unknown run has no stored state, so `authorize` finds nothing and `brief` and `failure` answer forbidden without writing (do.ts:262-280, basetobase/dispatch/src/routes/agent.ts:57-60, :88-93). The OIDC check accepts any ref of this workflow (basetobase/dispatch/src/auth/oidc.ts:18-28), and Dispatch's run ids are UUIDs (pr.ts:150), so `cache-mode-check` names no real run.
  - Finding the run: `gh api 'repos/aghchan/simplegoapp/actions/workflows/basetobase-agent.yml/runs?event=workflow_dispatch&branch=<§1 branch>&head_sha=<PR head>'`, the newest whose `display_title` is `Base to Base · cache-mode-check · check` (basetobase-agent.yml:5). Its jobs come from `gh api repos/aghchan/simplegoapp/actions/runs/<id>/jobs`, and the job's log from `gh api repos/aghchan/simplegoapp/actions/jobs/<job_id>/logs`.
  - Pass: the step `Check the cache mode` is `success` and the log holds `cache mode: none`; the step `Run exec node b2b/basetobase/forwarder/src/main.ts` is `failure` and the log holds `GET /agent/brief → 403`. Client errors carry the method, path and Dispatch's answer (basetobase/forwarder/src/client.ts:81-82, forwarder/CLAUDE.md:15), and a brief 403 exits 1 (forwarder/CLAUDE.md:8). The failure-report step's call is refused too, and that step is `continue-on-error` (basetobase-agent.yml:89-91). Any other outcome means do not merge: the builder posts it and fixes the cause. The builder posts the run's link, the guard's line, the guard step's duration and the whole run's duration on the §1 PR.
- **The merging head.** Just before the merge, the builder checks that the run's `head_sha` equals the PR's head sha, then runs `git fetch origin main` and `git merge-base --is-ancestor origin/main <PR head>`. A miss means the branch is updated and pushed, and a new pre-merge run follows, which counts toward the cap. The builder merges with `gh api -X PUT repos/aghchan/simplegoapp/pulls/<n>/merge -f merge_method=squash -f sha=<PR head>`, so GitHub refuses with 409 if the head moved (https://github.com/github/rest-api-description/blob/main/descriptions/api.github.com/api.github.com.yaml, :77332, :77370-77371, read 2026-12-04). M is `merge_commit_sha` from `gh api repos/aghchan/simplegoapp/pulls/<n>`. After `git fetch origin main`, `git diff --quiet <PR head> M -- .github/workflows/basetobase-agent.yml basetobase/forwarder/cache-guard` must succeed, which shows main did not move under those files between the base check and the merge.
- **The purge** is reported on the §1 PR by the builder's readiness evidence and the owner's count ("Security").

## Approaches

- Workflow-level `none` (picked): it binds every job the workflow has or gains.
- Job-level `none` on `agent`: the same today, but a job added later would default to `write`.
- `read`: lets the job restore main's caches, which it does not need, and which a later job could start trusting.

The guard's vehicle:
- A local node24 action in forwarder/ (picked): main's own code, tested by running it.
- `actions/github-script@v9` with an inline script: a third-party action on a moving tag in a job holding `id-token: write`, an API client the script never uses, and logic no test can run.
- No guard, relying on the key, the workflow test and the pre-merge run: they cover the file and one run, but a change on GitHub's side (the key ignored, or a default that differs) would go unseen on every later job.

## Delivery

First, the probe, on its scratch branch, with the owner's approval ("How we'll know it works").

§1: one code PR with the key and its comment, the guard step, the guard's action.yml and main.ts, the tsconfig `include` entry, the reworded :64 comment, the forwarder/CLAUDE.md line and both tests. Its files are unpatrolled (basetobase/config/basetobase.json:27), so it gets the neutral check; basetobase-ci's tests gate it. Order: the pre-merge run on the merging head; the builder squash-merges, as #17-#25 were (each is one commit on main whose first line ends with its PR number, `git log origin/main`, read 2026-12-04) and as the owner's standing rule in the session named in "From" has it merge green PRs it opened; the post-merge diff; the wait; the owner's purge ("Security").

## Decisions

- `cache-mode: none` at the workflow level **(designer's call)**. Why: the job runs unaccepted code under a trusted trigger on main's ref, so least privilege is no cache access, and the workflow level covers jobs added later. Over: job-level `none`, which a new job would silently skip. Accepts: no job in this workflow can use a cache without editing this line.
- `cache: false` and `package-manager-cache: false` stay, pinned by the test **(designer's call)**. Why: they keep the two actions from attempting a cache step the token refuses, and stay correct if the key is ever removed. Over: removing them as redundant. Accepts: two lines that repeat the key's effect.
- The guard fails the job rather than warning **(designer's call)**. Why: the workflow test covers the file; only the guard sees, on every job, the mode the runner grants, and a warning in a log nobody reads protects nothing. Over: logging the mode without failing. Accepts: if the server ever stops sending a mode, every agent job fails until a fix PR.
- The guard is a local action in forwarder/cache-guard/, run right after the `b2b` checkout **(designer's call)**. Why: it is main's code, a test runs its pass and fail paths and pins its action.yml, the typecheck covers it, and it adds no third-party action to a job that can mint an OIDC token. Over: `actions/github-script@v9` inline ("Approaches"). Accepts: an action directory, one more entry in forwarder/tsconfig.json, and that the runner's node24 running TypeScript is shown by the pre-merge run, not by a test.
- A probe of GitHub's server-side refusal before the merge **(designer's call; the owner approves its two dispatches at sign-off)**. Why: the barrier this design leans on is the token's server-side scope, and the toolkit's skip reads only the process environment (Infrastructure), so documented code with the variable deleted tests the server directly. Over: taking GitHub's docs on trust (dependency-caching.md:291). Accepts: a scratch branch, a throwaway action with one npm dependency, two dispatches, and a test on a branch ref, not main's.
- A pre-merge dispatch on the §1 branch, on the head that merges **(designer's call)**. Why: it is the only way to see GitHub accept the key before main carries it, since the job runs only by dispatch and Dispatch dispatches it on main ("Why"), and a run on an older head proves nothing about the file that merges. Over: detecting a refusal after the merge and reverting, which fails every agent job meanwhile. Accepts: the failed throwaway runs that Infrastructure (Cost) caps, and two refused calls to Dispatch each.
- One purge of main's caches after the merge, by the owner **(designer's call; the owner approves it at sign-off)**. Why: runs on the old file can start up to the merge, a GitHub re-run can repeat one while its agent is live ("Security"), and caches saved before this change may exist; deleting main's caches once those runs are over removes all of them. Over: a check that no agent job is in flight just before the merge, which leaves a gap before the merge and misses re-runs. Accepts: ci.yml's next runs on main and on PRs build without a cache once; the owner deletes the caches by hand, since the session's proxy refuses that API; and caches already in main's scope stay restorable until then.
- The wait is driven by one-shot reminders into the builder's session **(designer's call)**. Why: the builder holds the merge's context, each check sets the next reminder before it reads, so one failed turn does not end the chain, and the hard stop ("Security") hands the call to the owner. Over: the owner polling by hand, which needs them present for the hour after the merge. Accepts: the short turns of the builder's session that Infrastructure counts.
- Rollback is a revert, which reopens `write` while it stands **(designer's call)**. Why: the pre-merge run leaves only a guard or dispatch failure after the merge, and a revert is the fastest way back to running agents. Over: dispatching the agent workflow on a dedicated non-default ref, so any cache it wrote landed outside main's scope (dependency-caching.md:243-245), which is a Dispatch change and a branch kept equal to main. Accepts: the risk lasts until the fix PR merges and the purge runs again ("Failure and rollback").
- The rule is recorded in forwarder/CLAUDE.md as well as the comment and the tests **(designer's call)**. Why: that file holds the workflow's step rules and the guard's code, and a session changing the workflow's steps reads it. Over: a clause in basetobase/CLAUDE.md:38's Agent jobs bullet, which would split the step rules across two files. Accepts: one more place to keep in step.

## Left to the builder

The wording of the comments, of the guard's `::error::` line and of the probe's commit messages, and the test names.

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
- INF-1 Throwaway pre-merge runs consume runner minutes and Worker calls with no stated price or cap: revised Infrastructure and dependencies
- INF-2 The post-merge wait is a 5-minute poll with no named driver, bound or fallback, and Infrastructure does not list it: revised Infrastructure and dependencies
- QLT-8 The 'No guard' rejection says a dropped mode goes unseen, but the design's own text test already catches it: revised Approaches
- QLT-9 The action reaches its program through '../src', which is undocumented, and no test covers action.yml: revised Fit with existing features
- QLT-10 forwarder/CLAUDE.md:3 does not ask for 'imports nothing': revised Fit with existing features
- BLD-5 The purge's 30-minute clock has no start when no old-file run is seen unfinished, and 'finished' names no field: revised Security
- BLD-6 'Merge commit M' is undefined for a repo that allows squash, merge and rebase merges, and the purge test depends on M: revised How we'll know it works
- BLD-7 Pre-merge run: the run id, the step names, the base check and the merge call are each left to a guess: revised How we'll know it works
- FUN-8 Pre-merge run: the run is not identified, the red-by-design pass test cannot fail for its reason, the check-to-merge gap is open: revised How we'll know it works
- FUN-10 The no-probe decision rests on a false reason: a probe needs no undocumented protocol, only an unset env var: revised Decisions
- FUN-12 The guard action's wiring (action.yml to cache-guard.ts) has no committed test, so a later PR can stop every patrol job: revised How we'll know it works
- FUN-13 The workflow test pins the guard step's presence and order, not that it can fail the job; a neutered or env-spoofed guard passes every committed test: revised How we'll know it works
- FUN-14 The purge wait and the purge's result are checked only by hand: no readiness evidence is posted and the owner's count cannot show the Goal holds: revised Security
- SEC-2 Agent runs dispatched before the merge, and GitHub re-runs of them, keep cache write in main's scope: revised Security
- SEC-5 The guard can pass on the workflow's own env: the runner overwrites ACTIONS_CACHE_MODE only when the server sends a mode: revised Infrastructure and dependencies
- SEC-6 No probe of the token scope, on a false premise: the toolkit's skip reads the env, so a probe needs only documented code: revised Decisions

Round 4:
Pre-check: 12 found, 12 fixed
