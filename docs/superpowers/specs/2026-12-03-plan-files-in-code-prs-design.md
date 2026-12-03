# Plan files in code PRs

- Size: short
- Status: in review
- From: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

## What we're building

A code PR may carry the one plan `superpowers:writing-plans` wrote for it. Code in the forwarder checks every file under `docs/superpowers/plans/` and adds a `Plan file:` hazard to Granite Chief's verdict for each one that fails; Granite Chief itself leaves those files alone. It is for whoever builds a design part, and for the owner, who keeps each plan on main beside the code it planned.

## Why

**Problem.** The standard runs design PR merged → `superpowers:writing-plans` → code PRs (plugins/standard/rules.md:8), and writing-plans saves its plan as `docs/superpowers/plans/YYYY-MM-DD-<feature-name>.md` (superpowers 7.0.2 `skills/writing-plans/SKILL.md:16`, read 2026-12-03), on the branch the code PR is cut from. Granite Chief makes work the goal did not ask for, and work outside the named parts, a hazard (.basetobase/patrol/granite-chief.md:3, :17). On PR #26 (connector design §2; https://github.com/aghchan/simplegoapp/pull/26, `gh api repos/aghchan/simplegoapp/pulls/26`, read 2026-12-03) its run on head 8e6fb10 raised one hazard, GOAL-1 "Defend: plan file docs/superpowers/plans/2026-12-03-sign-in.md is outside design §2's Delivery list", despite the PR's justification, so the plan left the PR in 64427ab (Base to Base check runs on 8e6fb10 and 64427ab, `gh api repos/aghchan/simplegoapp/commits/<sha>/check-runs`, read 2026-12-03). That title comes from the challenge-scope rule (granite-chief.md:19) and the stance appended to every patrol prompt (.basetobase/patrol/_verdict.md:5).

No plan has ever passed this check:
- `2026-12-03-deploy-readiness.md` shipped in PR #25, whose diff includes `.basetobase/ci/local.yml` (`gh api repos/aghchan/simplegoapp/pulls/25/files`, read 2026-12-03). `unpatrolledGlobs` covers it (basetobase/config/basetobase.json:27), so its check was neutral, "Not patrolled until M5" (check runs on 15841e9, read 2026-12-03).
- The other four reached main before Granite Chief's template or with it. Three were added on 2026-08-15, 2026-10-20 and 2026-10-21 (86eb71f, ccfc6e3, 503c3e1), before the template's commit 74e0436 on 2026-10-27 (`git log --diff-filter=A` on each file, read 2026-12-03). PR #9 added both the template and system-design-flow.md (ad37391), merged in 2560575 on 2026-10-27 (`gh api repos/aghchan/simplegoapp/pulls/9`, read 2026-12-03), and the patrol reads templates from main (.github/workflows/basetobase-agent.yml:53).

**Why now.** PR #26 is open and showed the hazard; its plan's fate is in "Decisions". Eight more code PRs are queued, each with a plan: connector §3 (2026-11-17-connector-and-sign-in-design.md:1147), weather §1 (2026-11-27-weather-design.md:612), decisions §1 (2026-11-27-decisions-design.md:570), planning loop §1 (2026-11-27-planning-loop-design.md:1137), web sign-in §1 and §2 (2026-11-27-web-sign-in-and-pages-design.md:1022, :1028), and the form and design-shapes §1 PRs (2026-12-01-design-shapes-design.md:506-508).

**Success.** T1-T6 pass in ci and basetobase-ci. H1 passes 3 of 3. After merge, the next code PR that carries a plan has no hazard naming its plan.

## Goals, non-goals, anti-goals

- Goals:
  1. A code PR passes Granite Chief with its one plan file when the plan's header names the PR's one `Design:` line. Done: T1 P1, T3, H1.
  2. Every other file under `docs/superpowers/plans/` in any PR is a `Plan file:` hazard. Done: T1, T3, H2.
  3. rules.md and the code agree. Done: T4, T5.
- Non-goals:
  - Checking a plan's content against the design. The code is held to the design, and the plan is a record.
  - Changing writing-plans.
  - Allowing plans in design PRs. This is now enforced: rule 2 of `planFindings`, pinned by T1.
  - Rewriting the four older plans' `**Spec:**` lines.
  - Patrolling Base to Base's own PRs (basetobase/CLAUDE.md:16).
  - Changing Mainline's or any other role's template.
- Anti-goals:
  - The exception becomes a door that any docs file walks through. Held by rules 4-8 of `planFindings` (one `.md` file directly under plans/, with writing-plans' header) and T1.
  - Authors and the check drift to two forms. Held by T4, which runs rules.md's own forms through `planFindings`, and by T5.
  - A merged plan is rewritten after its PR. Held by rule 3 and T1's edit, delete and rename rows.

## Fit with existing features

Granite Chief leaves plan files to code. Three code elements decide them, and one template line and four author lines go with them.

**`planFindings`** (in `basetobase/shared/src/plans.ts`, new)
- Is: `planFindings(goal: string, changes: {path: string; added: boolean}[], planText: string | undefined): {path: string; reason: string}[]`, pure, with no dependencies, like shared/ as a whole (basetobase/CLAUDE.md:6). The file also exports `PLAN_ROLE = "granite-chief"` and one reason constant per rule.
- Inputs: `goal` is `AgentBrief.goal`: the PR title, a blank line and the description (basetobase/dispatch/src/run/machine.ts:83). `changes` is every path the diff lists, in its order, with `added` true when the diff status is `A` and the path is absent on the base. `planText` is the head text of the one added `.md` directly under plans/ when there is exactly one, else undefined. Goal and plan text are split on `\r?\n`.
- Does: each candidate gets the first reason that applies. The result lists failing files in diff order; empty means every plans/ file passed, or there was none.
  1. Candidates: every changed path under `docs/superpowers/plans/`, at any depth, with any extension and any status.
  2. A changed path under `docs/superpowers/specs/` → every candidate fails: "A PR that changes a design carries no plan file." A design PR carries none, and a code PR may not touch a design (granite-chief.md:15).
  3. Not added → "A plan file already on main is never edited, renamed or deleted; write a new plan." With `--no-renames` a rename is a delete plus an add, so its delete fails here.
  4. Not a `.md` file directly under `docs/superpowers/plans/` → "A plan file is a `.md` file directly under `docs/superpowers/plans/`."
  5. More than one added `.md` directly under plans/ → each of them: "A PR adds at most one plan file."
  6. The goal must hold exactly one line starting `Design:`, and it must match `^Design: (docs/superpowers/specs/\S+\.md)(?: §([1-9]\d*))?\s*$` as a whole line, like `coversOf`'s `For:` regex (shared/src/design.ts:9). Zero lines (a `Fixes:` PR), two lines (even identical) or a malformed line → "A plan file needs exactly one `Design:` line naming a file under `docs/superpowers/specs/`, with or without ` §<n>`."
  7. Line 1 of the plan must match `^# \S.* Implementation Plan$` (GOAL-2 (a)), else "Line 1 of a plan file is `# <name> Implementation Plan`."
  8. The first line starting `**Spec:**` must exist and come before the first line starting `## `, else "A plan file needs a `**Spec:**` line before its first `## ` heading."
  9. That line must start ``**Spec:** `<path>` §<n>`` when the `Design:` line names part n, or ``**Spec:** `<path>` `` when it names none, and what follows must be empty, or a space and then text that, past the spaces, does not start with `§`. Else "The plan's first `**Spec:**` line must name the PR's `Design:` path and part in the form rules.md gives." So `§2` never matches `§20` or `§21`, a no-part line never accepts a plan naming a part (QLT-4 (b)), and a part line never accepts a plan naming none. deploy-readiness.md:11 goes on " (Delivery: …)" after `§1`, and passes.
- Fails: None, because it is pure and total: every input gives a list.
- Bounds: None, because it reads each input once, in memory.
- Applies: every Granite Chief run, through the plan check, and never another role.
- Tests: T1 (one row per rule branch), T4.
- Sources: writing-plans SKILL.md:54-57 (the header) and :67-68 (`**Spec:**`); deploy-readiness.md:1, :11 and a3ae2b3's sign-in.md:1, :11, which already meet rules 7-9.

**The plan check** (in `basetobase/forwarder/src/plans.ts`, new; called by `runClaude` in run.ts)
- Is: `checkPlans(repoDir: string, brief: AgentBrief): Promise<{path: string; reason: string}[]>`.
- Inputs: `repoDir`, the PR checkout at the head with full history (basetobase-agent.yml:58-63, :81), and the brief's `role`, `baseSha`, `headSha` and `goal`.
- Does:
  1. `brief.role` is not `PLAN_ROLE` → [] with no git call.
  2. `git -C <repoDir> diff -z --name-status --no-renames <base>...<head>`, the range Granite Chief reviews (prompt.ts:12; granite-chief.md:4).
  3. For each `A` path under plans/, `git rev-parse --verify --quiet <base>:<path>`: exit 0 means present on the base, and exit 1, silent, means absent. `git cat-file -e` exits 128 both for an absent path and outside a repository, so it cannot tell them apart (git 2.43.0, tried 2026-12-03).
  4. When exactly one added `.md` sits directly under plans/, `git show <head>:<path>` gives `planText`.
  5. `planFindings`.
- Fails: any git exit other than 0, except rev-parse's silent 1 in step 3, → rejects with `plan check failed: <first stderr line, ≤200 chars>`. `runClaude` returns that as the agent's failure, so claude is not started. A failed agent fails the check (basetobase/CLAUDE.md:19; run.ts:230-231), and the owner can retry it (basetobase/CLAUDE.md:27). It is not retried on its own.
- Bounds: one `git diff`, one `git rev-parse` per added plans/ path, and at most one `git show`, each spawned with an argument array, never a shell. The job's 25-minute timeout bounds them (basetobase-agent.yml:36).
- Applies: in `runClaude`, after `readPrompt` (run.ts:184) and before `startClaude` (:192).
- Tests: T2 (against a real repository), T3.
- Sources: run.ts:181-208.

**`withPlanHazards`** (in `basetobase/forwarder/src/plans.ts`, new; called by `report` in run.ts)
- Is: `withPlanHazards(verdict: unknown, findings: {path: string; reason: string}[], prefix: string): unknown`.
- Inputs: the verdict file parsed as JSON (run.ts:465), the plan check's findings, and `brief.prefix` (`GOAL`, basetobase.json:41).
- Does:
  1. No findings → the same verdict, untouched.
  2. A verdict object whose `hazards` is an array → one hazard appended per finding, in order. Id `<prefix>-<k>`, where k is one above the highest numeric id of that prefix (1 when there is none) and then counts up. Title `Plan file: <path>`. Detail `<reason> Raised by the forwarder's plan check (basetobase/shared/src/plans.ts), not by the agent. The form is in plugins/standard/rules.md.` `status` becomes `"hazards"`.
  3. Any other shape → untouched. Dispatch's `parseVerdict` rejects it (shared/src/verdict.ts:56, with `asObject` at :16) and the agent errors (run.ts:417-420), which fails the check anyway.
- Fails: None, because it never throws.
- Bounds: the title is cut to 120 UTF-16 units, ending `…`, as `parseVerdict` counts them (`TITLE_MAX`, verdict.ts:6, checked at :47); the detail stays under 4000 (`DETAIL_MAX`, :7, checked at :48). It never removes or edits an agent hazard.
- Applies: in `report`, after `readVerdict` (run.ts:397) and before `client.verdict` (:411-412). `isClear` then reads the merged verdict, so the job exits 1 as for any hazards verdict (run.ts:415, :231).
- Tests: T2, T3, T6.
- Sources: verdict.ts:39-48 (hazard ids and fields) and :52-77 (`parseVerdict`); run.ts:391-425.

**Template line** (`.basetobase/patrol/granite-chief.md`, before :3, so it binds every rule after it, both blocks and the stance):
```
- Leave every file under `docs/superpowers/plans/` out of every rule here and in the stance: raise no hazard of any title on it, `Defend:` included. Code checks plan files and raises their hazards.
```
The stance is `_verdict.md`, appended to every patrol prompt (.basetobase/CLAUDE.md:4). The line answers :3, :17, :19 and _verdict.md:5 for plan files, which rev 1's exception did not (GOAL-1, BLD-1, QLT-1, FUN-3).

**Author lines** (`plugins/standard/rules.md`, after :12, one imperative per line as plugins/CLAUDE.md:8 requires):
```
Add a plan file only to a code PR with exactly one `Design:` line, never to a design PR: one `.md` file directly under `docs/superpowers/plans/`, the `superpowers:writing-plans` plan for that line.
Keep writing-plans' header in it: line 1 `# <name> Implementation Plan`, and a `**Spec:**` line before the first `## ` heading.
Start that line ``**Spec:** `<path>` §<n>`` for `Design: <path> §<n>`, or ``**Spec:** `<path>` `` for `Design: <path>`, then nothing, or a space and text that does not start with `§`.
Never edit, rename or delete a plan file already on main; write a new plan.
```

| Thing | Change |
|---|---|
| `basetobase/shared/src/plans.ts`, `basetobase/forwarder/src/plans.ts` | New: the three elements, `PLAN_ROLE` and the reasons. |
| `basetobase/forwarder/src/run.ts` | Calls the plan check in `runClaude` and `withPlanHazards` in `report`. |
| Tests | New `basetobase/shared/test/plans.test.ts` (T1, T4) and `basetobase/forwarder/test/plans.test.ts` (T2); `basetobase/forwarder/test/run.test.ts` (T3); `basetobase/shared/test/design.test.ts` and `plugins/standard/standard_test.go` (T5); `basetobase/dispatch/test/machine.test.ts` (T6). |
| `.basetobase/patrol/granite-chief.md` | The template line. 31 non-empty lines become 32, inside the cap of 40 (basetobase/shared/test/design.test.ts:34-37). |
| `plugins/standard/rules.md` | The author lines. 14 lines become 18, inside the cap of 40 (standard_test.go:147). |
| `basetobase/CLAUDE.md:17`, `basetobase/forwarder/CLAUDE.md` | The Patrol bullet names the forwarder's plan check, `PLAN_ROLE` and the two plans.ts files. The forwarder's adds one line: the check runs before claude for Granite Chief, fails as `plan check failed: …`, and only adds hazards. |
| `.basetobase/CLAUDE.md:7` | Granite Chief's summary: it leaves plans/ files to the forwarder's check. |
| `plugins/CLAUDE.md:16`, `plugins/standard/doc.go:1-2` | rules.md's plan form is an interface with shared/src/plans.ts, held by T4: change them together. doc.go's coverage line names it. |
| `docs/BEST_PRACTICES.md:488-490` | One sentence: the code PR may add the plan writing-plans wrote for that part, in the form rules.md gives. |
| `plugins/standard/.claude-plugin/plugin.json` | The version (see "Decisions"). |

Unchanged:
- **Mainline** (.basetobase/patrol/mainline.md) judges behaviour (:2). It did not raise the plan on 8e6fb10 (the Base to Base check run's summary, `gh api repos/aghchan/simplegoapp/commits/8e6fb10/check-runs`, read 2026-12-03).
- **writing-plans.** It already writes the header and a `**Spec:**` line, though in no fixed form (see "Decisions").
- **Dispatch.** No Worker code changes, so no deploy: the forwarder and templates run from main's checkout on each agent job (basetobase-agent.yml:53-57, :75). A `Plan file:` hazard is an ordinary Granite Chief hazard to it, and the bypass still waives only `No approved design` (`NO_DESIGN_TITLE`, shared/src/design.ts:3; `waivable`, dispatch/src/run/machine.ts:707-709).

## API contract

None, because no public endpoint changes. `api/v1/openapi.yml` is untouched.

## Data model and migrations

None, because no table, column or migration changes.

## Scaling

None, because the plan check adds one `git diff`, one `git rev-parse` per added plans/ path and at most one `git show` to each Granite Chief run, on the checkout the job already has. Load, data and concurrency do not change. The extra runs a bad plan causes are in "Infrastructure and dependencies".

## Infrastructure and dependencies

- No new service, library, config key, secret or CI job. git is already on the runner: Granite Chief runs it (granite-chief.md:4).
- Extra runs (INF-3). A bad plan now fails the same way every time, so its fix costs one push. That push starts a run as any push does: two agents (basetobase.json:110), about a minute each. A live Granite Chief job on PR #26 took 74 s end to end (Actions run 47064625055, 08:13:37 to 08:14:51 on 2026-12-03, `gh api repos/aghchan/simplegoapp/actions/runs/47064625055`).
- Runners cost $0: the repo is public (`gh api repos/aghchan/simplegoapp`, read 2026-12-03), and standard GitHub-hosted runners are free in public repositories (https://github.com/github/docs/blob/main/content/billing/concepts/product-billing/github-actions.md, lines 127-129, read 2026-12-03). The agents draw on the owner's flat Claude plan.
- Worst case: each of the 9 queued plan-carrying code PRs (PR #26 and the eight in "Why now") needs one fix push. That is 9 extra runs while the queue drains, 9 × 2 agents × about 1 minute = about 18 agent-minutes, all at $0 in runners.

## Security

Who can open, patrol and merge a PR does not change. What changes:
- The forwarder now reads PR-controlled data, the changed paths and one file's text, in the process that holds the nonce and the OIDC request variables (`FORWARDER_ONLY_ENV`, run.ts:19-23). It only splits and compares strings, spawns git with an argument array, and never runs PR content. It runs before claude, when no PR code has run in the job yet (basetobase-agent.yml:54-75).
- A PR's `.gitattributes` cannot run anything here. `--name-status` runs no diff driver, and `git show` of a blob runs no textconv or filter without `--textconv` or `--filters`. Drivers come from git config, which the PR cannot set: the checkout writes `.git/config`. git's documentation says so: a diff driver, its `textconv` included, is defined in git config, not in `.gitattributes` (https://github.com/git/git/blob/master/Documentation/gitattributes.adoc, lines 769 and 952), and `git show` prints a plain blob's plain contents (https://github.com/git/git/blob/master/Documentation/git-show.adoc, line 27), both read 2026-12-03. With git 2.43.0 on 2026-12-03, a `.gitattributes` naming drivers set in `.git/config` ran them only under `git show --textconv`.
- Hazard titles carry a PR path into the check summary, as agent hazards already carry PR text (_verdict.md:19).
- The check only adds hazards. It never clears or removes one, so it can make a PR fail but never pass. The template line stops the agent raising plan hazards, so a plan passes only through `planFindings`.

## Failure and rollback

- **A false `Plan file:` hazard.** The author fixes the `**Spec:**` line, or moves the plan out as PR #26 did, and pushes. The bypass does not waive it (T6).
- **A false clear.** A plan passes only when `planFindings` passes it ("Security"), and T1 pins its cases.
- **A session on an older plugin version** writes the old free form and gets a hazard (T1's P4 row). Fixing the line clears it.
- **The plan check fails** (a git error). The agent fails with `plan check failed: …`, the check fails, and the owner retries the agent.
- **Runs started before merge** keep the old template and forwarder (.basetobase/CLAUDE.md:11). A push starts a run that has both new ones.
- **Rollback.** Revert in a new PR that raises `plugin.json` again (plugins/CLAUDE.md:12). `ci` and basetobase-ci run the reverted suites, which are the pre-change tests, so the revert needs no test of its own (FUN-8 defended). Plans merged under the rule stay on main, as the plans "Why" lists did.

## How we'll know it works

- **T1** (vitest, new `basetobase/shared/test/plans.test.ts`). A `planFindings` table, one row per rule branch, each failing row checked against its reason constant. Rows keep their rev 1 P id where one exists:
  - P1: 8e6fb10's shape (one added plan, §2, writing-plans' header) → []. P2: the plan says §1. P3: it names another approved design. P4: system-design-flow.md:11's free form. P5: two added plans → both fail. P6: an edit of deploy-readiness.md plus the sign-in plan → only the edit fails. P7: two `Design:` lines.
  - Also: a delete; a rename (the delete fails, and the add then counts); `plans/sub/x.md`; `plans/x.txt`; no `**Spec:**` line; the Spec line after the first `## `; a wrong first Spec line and a right later one (fails); §2 against plan §20 and §21; Design §20 against plan §2; zero `Design:` lines (a `Fixes:` PR); the same `Design:` line twice; a `Design:` line outside specs/; no-part Design and no-part plan → []; no-part Design and plan §1; Design §1 and no-part plan; a spec file changed plus a plan; line 1 not `# … Implementation Plan`; a CRLF plan and a CRLF goal → []; trailing text after a space → []; added but present on the base.
- **T2** (vitest, new `basetobase/forwarder/test/plans.test.ts`).
  - `withPlanHazards`: a clear verdict and one finding → status `hazards`, id GOAL-1; existing GOAL-1 and GOAL-3 → the new one is GOAL-4; no findings → the same object; a verdict with no hazards array, and one that is not an object → unchanged; a 200-character path → a title of 120 characters ending `…`.
  - The plan check against a real temporary repository (git init, commits, a three-dot diff): an added plan is read at the head; a path present on the base counts as not added; a path holding a space and a newline survives `-z`.
- **T3** (vitest, `basetobase/forwarder/test/run.test.ts`, with the fake-claude harness, :14, :85-86).
  - A Granite Chief brief on a repository with a bad plan → the verdict the fake client receives carries the `Plan file:` hazard.
  - A Mainline brief on the same repository → the verdict is untouched. The existing tests' `repoDir` is not a git repository (:35-37), so every Mainline test also shows that no git call is made.
  - A Granite Chief brief whose `repoDir` is not a repository → failure `plan check failed: …`, and claude never started.
- **T4** (vitest, shared/test/plans.test.ts). rules.md and the code agree in behaviour. It reads `plugins/standard/rules.md`, as design.test.ts:5-8 reads across trees, takes its two `**Spec:**` forms and its header form verbatim, fills in a real path and part, builds a plan from each, and checks that `planFindings` returns []. It also checks that each reason constant is not empty. It replaces rev 1's literal-only T3 (FUN-7, GOAL-3).
- **T5** (pins). design.test.ts: granite-chief.md says `docs/superpowers/plans/`, `no hazard of any title` and `` `Defend:` included `` (`Defend:` alone is already at :19). standard_test.go `TestRulesStateTheStandard` (:120): rules.md holds each author line's phrase, the two `**Spec:**` forms and the header form among them, so an edit of rules.md alone, which basetobase-ci skips (basetobase-ci.yml:10), still meets a test in ci. Neither adds a cap assertion: design.test.ts:34-37 and standard_test.go:147 hold the caps (QLT-5).
- **T6** (vitest, `basetobase/dispatch/test/machine.test.ts`, in `describe("bypassDesign")` at :1386, beside "leaves every other hazard standing" at :1467-1480). A Granite Chief hazard titled `Plan file: <path>` stays open after `bypassDesign` (FUN-6).
- **Hand runs H0-H2**, for LLM compliance only; everything else is T1-T6. Each builds the prompt with the branch's `buildPrompt` (prompt.ts:3-17) and templates, runs `claude -p` with run.ts:301-316's flags on Sonnet (basetobase.json:43) in a checkout of the fixture head, then applies the branch's plan check and `withPlanHazards`. The base is b3b4b7a. The goal is PR #26's title and description (read 2026-12-03), without the "The plan file left this PR" bullet.
  - **H0**: main's template on 8e6fb10 → a hazard naming the plan, which reproduces the live GOAL-1. 1 run.
  - **H1**: the new template and check on 8e6fb10 → no hazard of any title names a path under `docs/superpowers/plans/`. 3 runs, and all 3 must pass. Expected status `clear`, since the live run's one hazard was the plan ("Why"); any other hazard goes in the PR with its detail.
  - **H2**: a local commit on 8e6fb10 changes the plan's `**Spec:**` line to §1 → exactly one hazard names the plan, the code's `Plan file:` one; the agent adds none. 1 run.
  - 5 runs in all (1 + 3 + 1), with no reruns. A case that fails stops the PR, and the builder reports it to the owner.
  - Fixture commits are never pushed. Each one's `git format-patch` text goes in the PR description, so anyone can rebuild it on public 8e6fb10 (FUN-1).
  - Credential (INF-2): the building session's own Claude login runs `claude -p`. The CI secret `CLAUDE_CODE_OAUTH_TOKEN` (basetobase-agent.yml:83) is never used or copied.
  - Cost (INF-1): $0 in money beyond the owner's flat Claude plan. The 5 runs draw on its usage limit like five Granite Chief runs (one took 74 s, "Infrastructure and dependencies"). The PR description records each run's `total_cost_usd` and token counts from its `result` line.
- **After merge** (FUN-8). The session that opens the first code PR carrying a plan reads that PR's Base to Base check. A hazard naming the plan, on a plan that meets rules.md, is a bug in this change: the plan leaves that PR, as PR #26's did, and a fix PR follows with a `Fixes:` line naming T1's file. The owner sees that check at merge.

## Approaches

| Option | Trade-off |
|---|---|
| **One plan naming the PR's design and part passes, decided in code (picked, see "Decisions")** | Deterministic and unit-tested (T1). The agent only has to leave plans/ files alone (H1). It costs forwarder code and an instruction the agent must obey. |
| The same rule, decided by the patrol prompt (rev 1) | No code changes. Nondeterministic, tested only by hand, and its committed tests pinned phrases, not behaviour (QLT-2). |
| Plans never go in code PRs | No rule changes. Plans live only in branch history, as a3ae2b3's does now, and main's record of how each part was planned stops. |
| Each design's Delivery lists its plan file | The existing rule (granite-chief.md:17) covers it. A plan's file name is not known at design time, and every design would need edits. |
| All of `docs/superpowers/plans/` is exempt | The simplest rule. Any file there passes, including an unrelated plan or an edit to a merged one. |

## Delivery

- **§1 Plan files in code PRs.** One PR with every file in "Fit with existing features". It ships T1-T6. Its description carries H0-H2 with the fixture patches and costs, and `Design: docs/superpowers/specs/2026-12-03-plan-files-in-code-prs-design.md §1`. It touches `.basetobase/**` and `basetobase/**`, so Base to Base does not patrol it (basetobase.json:27); the owner reviews it at merge. basetobase-ci and ci both run (basetobase-ci.yml:10, ci.yml:7).

## Decisions

- The patrol allows one plan file under `docs/superpowers/plans/` in a code PR when that plan names the same design and part as the PR's `Design:` line **(owner)**, ruled 2026-12-03 ("P2 (a)").
- The plan rule is code in the forwarder, and Granite Chief leaves plans/ files out of every rule **(designer's call)**. Why: code is deterministic and unit-tested (T1-T3), and it cannot raise the live `Defend:` hazard, which came from granite-chief.md:19 and _verdict.md:5 past rev 1's prompt exception (GOAL-1, BLD-1, QLT-1, FUN-3); the forwarder already holds the checkout with full history (the plan check's Inputs). Over: the prompt rule (rev 1), which only hand runs on a nondeterministic model could test (QLT-2). Accepts: forwarder code changes, and an instruction the agent must obey (H1 checks it).
- The forwarder adds the hazards to Granite Chief's verdict, not Dispatch **(designer's call)**. Why: Dispatch has no checkout, and the agent job has one (basetobase-agent.yml:58-63). Over: a Worker-side check reading files through the GitHub API, which needs a deploy and an App call per file. Accepts: the hazard shows under Granite Chief though the agent did not raise it; its detail says so.
- A plan must carry writing-plans' header shape (GOAL-2 (a)) **(designer's call)**. Why: writing-plans requires it (SKILL.md:54-57), both part plans already carry it (deploy-readiness.md:1, :11; a3ae2b3's sign-in.md:1, :11), and it narrows the door. Over: any file with a matching `**Spec:**` line (GOAL-2 (b)), which lets any markdown through as the plan. Accepts: a plan written without writing-plans' header fails until fixed.
- A no-part `Design:` line accepts only a plan naming no part (QLT-4 (b)) **(designer's call)**. Why: the plan's line repeats the PR's own line, and the one whole-design PR so far, #9 (`Design:` with no part, `gh api repos/aghchan/simplegoapp/pulls/9`, read 2026-12-03), shipped a plan naming no part (system-design-flow.md:11). Over: accepting any part under a whole-design line (QLT-4 (a)), which lets one part's plan stand for the whole design. Accepts: a whole-design PR's plan must drop the part its writer had in mind.
- A PR that changes a design carries no plan file: rule 2 of `planFindings` (QLT-3, FUN-5) **(designer's call)**. Why: system-design SKILL.md:71 keeps a design PR to its one file, and a code PR may not touch a design (granite-chief.md:15). Over: leaving it to the design-PR block, which has no rule on other files (granite-chief.md:20-31). Accepts: a plan waits for its design to merge, as rules.md:8 already orders.
- A plan names its design and part with the `**Spec:**` line writing-plans already writes, in the form rules.md gives **(designer's call)**. Why: writing-plans makes every plan carry a `**Spec:**` line naming its spec (SKILL.md:67-68), and both plans written for a part already use this form (deploy-readiness.md:11; a3ae2b3's sign-in.md:11). Over: a separate `Design: <path> §<n>` line in the plan, which repeats the `**Spec:**` line and can disagree with it. Accepts: a plan in another form fails, as system-design-flow.md:11's would (T1's P4), until the author edits the line.
- rules.md requires the form; writing-plans stays as it is **(designer's call)**. Why: writing-plans belongs to the external superpowers plugin, and its header asks only for a path, with no format and no part (writing-plans SKILL.md:67-68), while rules.md:1 makes the standard win where the two differ. Over: patching writing-plans, which this repo does not publish. Accepts: the form depends on authors reading rules.md, which the hook injects at session start (plugins/CLAUDE.md:6).
- One plan per PR, and only on a PR with exactly one `Design:` line **(designer's call)**. Why: the ruling names one plan and "the PR's `Design:` line", and the four PRs with a `Design:` line (#5, #9, #25, #26) each had exactly one (`gh api repos/aghchan/simplegoapp/pulls?state=all`, read 2026-12-03). Two lines fail even when identical, so rule 6 has no merge step. Over: one plan per `Design:` line, which serves a PR delivering parts of several designs (rules.md:12) but adds a matching step for a case that has not come up. Accepts: such a PR's plans stay out of it, as PR #26's did.
- A plan on main is never edited, renamed or deleted, and a later PR adds a new plan instead **(designer's call)**. Why: a merged plan records how its PR was built, as rules.md:14 protects a design; the check's `--no-renames` diff shows a rename as a delete plus an add, so rule 3 catches all three. Over: allowing an edit of a plan that names the same part, which lets a follow-up PR refresh its plan but rewrites a merged PR's record. Accepts: a follow-up PR for a part writes a second dated plan.
- The check runs for Granite Chief only (`PLAN_ROLE`) **(designer's call)**. Why: it alone holds a PR to its parts (granite-chief.md:17); Mainline judges behaviour and let the plan through on 8e6fb10 ("Fit", Unchanged); each patroller keeps to its lens (_verdict.md:2); and only these two roles run (basetobase.json:110). Over: adding the findings to every role's verdict, which repeats one finding per agent. Accepts: the Corduroy template staged-review §2 adds reviews the markdown of every PR that is not docs-only (2026-11-11-staged-review-design.md:301-303), so it may raise hygiene hazards on a plan's text, and its own PR settles that.
- PR #26 re-adds its sign-in plan if §1 is on main when PR #26 is next pushed, after connector revision 9 (19bd97e, on its branch) merges; otherwise PR #26 merges without it, and the plan stays in branch history at a3ae2b3, as its description says (GOAL-4) **(designer's call)**. Why: the plan is not on main, so rule 3 does not bar extending it for revision 9's added work, and neither PR has to wait for the other. Over: holding PR #26 until §1 merges, which ties the sign-in release (v0.5.0, PR #26 description, read 2026-12-03) to this change. Accepts: the sign-in plan stays off main if PR #26 merges first.
- Hand runs check only the agent's compliance **(designer's call)**. Why: everything deterministic is in T1-T6; only whether Sonnet obeys the template line needs a model, and nothing live can run the new template before merge (§1 is unpatrolled, "Delivery"; templates come from main, basetobase-agent.yml:53). Over: live fixture PRs after merge, which start two agents each and leave closed PRs. Accepts: a later model or template change re-checks compliance only through live runs and the after-merge check.
- `plugin.json` takes the next minor version above main's at merge (BLD-2) **(designer's call)**. Why: account sync pulls only new versions (plugins/CLAUDE.md:12); main is 0.1.0 today (plugin.json:3); §1's PR rebases on main and re-reads main's version before merge, so whichever of this, the form design's and design-shapes' code PRs merges first takes 0.2.0, as 2026-12-01-design-shapes-design.md:506-508 already orders its two. Over: a fixed number now, which collides with whichever of the other two lands first. Accepts: if this lands between those two, the second of them takes 0.4.0, not the 0.3.0 its design names.
- The release step: no tag of its own (BLD-2) **(designer's call)**. Why: nothing in this change reaches a consumer through the Go module. The plugin ships by account sync from main (plugins/CLAUDE.md:4, :12), and the template and forwarder run from main ("Fit", Unchanged); basetobase is its own module (basetobase/CLAUDE.md:5), and recruiter imports no package this touches (no `simplegoapp/plugins` import in aghchan/recruiter, read 2026-12-03). The change rides the next tag a code change needs. Over: a patch tag and a recruiter bump, as design-shapes takes (2026-12-01-design-shapes-design.md:605-609), which would release nothing a consumer reads. Accepts: recruiter's pinned tag predates rules.md's new lines, which no recruiter code reads.

## Left to the builder

- The exact reason sentences. The design gives them; the builder may tighten the wording, and T1 pins them by constant.
- The pin phrases T5 uses, as long as each new line has one.
- H-run mechanics, and T1's fixture data (P3's other approved design, the second plan's name in P5).
- Whether §1's PR carries its own plan in the form rules.md gives.

## Design review

Panel: GOAL, BLD, QLT, INF, FUN, SEC. Why: short design; Scaling is None, Security now has content, and it adds no screen.

Round 1:
Pre-check: 8 found, 8 fixed
- GOAL-1 P1 passes while the live "Defend:" hazard on the plan can still fire and fail the check: revised Fit with existing features
- GOAL-2 Any .md file carrying a matching `**Spec:**` line passes as the plan: revised Fit with existing features
- GOAL-3 The no-part form is unpinned and untested, so two forms can drift with T1-T3 green: revised How we'll know it works
- GOAL-4 "Why now" cites PR #26, but never says whether its sign-in plan reaches main: revised Decisions
- BLD-1 P1 and the patrol lines leave the live "Defend:" hazard on the plan unaddressed: revised Fit with existing features
- BLD-2 The builder cannot settle the plugin.json version and the release step: revised Decisions
- QLT-1 The exempted plan can still draw a Defend hazard from line 19 and _verdict.md: revised Fit with existing features
- QLT-2 Deterministic path and header checks placed in an LLM prompt, not in code: revised Approaches
- QLT-3 A PR holding both a design file and a plan file has no stated outcome: revised Fit with existing features
- QLT-4 A plan naming a part when the Design line names none, allowed or hazard: revised Fit with existing features
- QLT-5 T1 and T2 re-assert the 40-line caps the existing tests already enforce: revised How we'll know it works
- INF-1 The P0-P7 Sonnet runs have no unit price, total or cap on reruns: revised How we'll know it works
- INF-2 The credential that runs P0-P7 is not named: revised How we'll know it works
- INF-3 Scaling says None, but each false hazard costs one more live patrol run: revised Infrastructure and dependencies
- FUN-1 Behaviour is proven only by uncommitted hand runs; T1-T3 check strings only: revised How we'll know it works
- FUN-2 P1's expected verdict would pass the exact failure it is meant to cure: revised Fit with existing features
- FUN-3 The :3/:17/:19 exemption for the plan exists only in the design table: revised Fit with existing features
- FUN-4 Rule branches with no P-case, from delete and rename to the no-part forms: revised How we'll know it works
- FUN-5 No rule or test keeps a plan out of a design PR: revised Fit with existing features
- FUN-6 The false-hazard recovery path has no test: revised How we'll know it works
- FUN-7 T3 pins only that the literal appears in both files: revised How we'll know it works
- FUN-8 The after-merge check has no stated action if it fails: revised Failure and rollback

Round 2:
Pre-check: 8 found, 8 fixed
