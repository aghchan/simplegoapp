# Plan files in code PRs

- Size: short
- Status: in review
- From: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

## What we're building

A code PR may carry the one plan `superpowers:writing-plans` wrote for it,
and Granite Chief lets it through when the plan's `**Spec:**` line names
the PR's design and part. It is for whoever builds a design part, and for
the owner, who keeps each plan on main beside the code it planned.

## Why

**Problem.** The standard runs design PR merged → `superpowers:writing-plans`
→ code PRs (plugins/standard/rules.md:8), and writing-plans saves its plan
as `docs/superpowers/plans/YYYY-MM-DD-<feature-name>.md` (superpowers 7.0.2
`skills/writing-plans/SKILL.md:16`, read 2026-12-03), on the branch the code
PR is cut from. Granite Chief makes work the goal did not ask for, and work
outside the named parts, a hazard (.basetobase/patrol/granite-chief.md:3,
:17). On PR #26 (connector design §2; https://github.com/aghchan/simplegoapp/pull/26, `gh api repos/aghchan/simplegoapp/pulls/26`, read 2026-12-03) its run on head 8e6fb10 raised one
hazard, GOAL-1 "Defend: plan file docs/superpowers/plans/2026-12-03-sign-in.md
is outside design §2's Delivery list", despite the PR's justification, so the
plan left the PR in 64427ab (Base to Base check runs on 8e6fb10 and 64427ab,
`gh api repos/aghchan/simplegoapp/commits/<sha>/check-runs`, read 2026-12-03).

No plan has ever passed this check:
- `2026-12-03-deploy-readiness.md` shipped in PR #25, whose diff includes
  `.basetobase/ci/local.yml` (`gh api repos/aghchan/simplegoapp/pulls/25/files`, read 2026-12-03). `unpatrolledGlobs`
  covers it (basetobase/config/basetobase.json:27), so its check was neutral,
  "Not patrolled until M5" (check runs on 15841e9, read 2026-12-03).
- The other four reached main before Granite Chief's template or with it.
  Three were added on 2026-08-15, 2026-10-20 and 2026-10-21 (86eb71f,
  ccfc6e3, 503c3e1), before the template's commit 74e0436 on 2026-10-27
  (`git log --diff-filter=A` on each file, read 2026-12-03). PR #9 added
  both the template and system-design-flow.md (ad37391), merged in 2560575
  on 2026-10-27 (`gh api repos/aghchan/simplegoapp/pulls/9`, read
  2026-12-03), and the patrol reads templates from main
  (.github/workflows/basetobase-agent.yml:53).

**Why now.** PR #26 is open, and the code PRs of connector §3 and the
approved weather, decisions, planning-loop and web sign-in designs come
next. Each of them would hit the same hazard.

**Success.** P1 clears the plan the live run flagged on 8e6fb10, while
P2-P7 each still raise a `Plan file:` hazard. After merge, the next code PR
that carries a plan gets no `Plan file:` hazard.

## Goals, non-goals, anti-goals

- Goals:
  1. A code PR passes Granite Chief with its one plan file when the plan
     names the PR's one `Design:` line. Done: P1.
  2. Every other file under `docs/superpowers/plans/` in a code PR stays a
     hazard: a plan naming another design or part, a plan in the old free
     form, a second plan, an edited plan from main, and a plan on a PR with
     two `Design:` lines. Done: P2-P7.
  3. Authors and the patrol state one form, pinned in both CI suites. Done:
     T1-T3.
- Non-goals:
  - Checking a plan's content against the design. The code is held to the
    design, and the plan is a record.
  - Changing writing-plans.
  - Allowing plans in design PRs (system-design SKILL.md:71 keeps a design
    PR to its one file).
  - Rewriting the four older plans' `**Spec:**` lines.
  - Patrolling Base to Base's own PRs (basetobase/CLAUDE.md:16).
- Anti-goals:
  - The exception becomes a door that any docs file walks through.
  - Authors and the patrol drift to two forms.
  - A merged plan is rewritten after its PR.

## Fit with existing features

**Author lines** (`plugins/standard/rules.md`, after :12):
```
A code PR with one `Design:` line may add one plan file directly under `docs/superpowers/plans/`: the `superpowers:writing-plans` plan for that line.
Start that plan's `**Spec:**` line with ``**Spec:** `<path>` §<n>``, the path and part of the PR's `Design:` line, then a space or the line's end; drop ` §<n>` when the line names no part.
Never edit, rename or delete a plan file already on main; write a new plan instead.
```

**Patrol lines** (`.basetobase/patrol/granite-chief.md`, Code PR block, after :17):
```
- Plan file: a `.md` file directly under `docs/superpowers/plans/` that the diff adds and the base lacks (`git show <base SHA>:<path>` fails). Read it at the head: `git show <head SHA>:<path>`.
- A PR with exactly one `Design:` line and exactly one plan file: when the plan's first `**Spec:**` line starts ``**Spec:** `<path>` §<n>`` with the `Design:` line's path and §<n>, then a space or the line's end (``**Spec:** `<path>` `` alone for a line with no §<n>), the plan is within the goal and the named parts.
- Every other file the diff touches under `docs/superpowers/plans/` → hazard titled "Plan file: <path>".
```

**The shared form** is the literal ``**Spec:** `<path>` §<n>``. It is in both
blocks, and T3 pins it in both files.

| Thing | Change |
|---|---|
| `plugins/standard/rules.md` | The author lines. 14 lines become 17, inside the cap of 40 (standard_test.go:147). |
| `.basetobase/patrol/granite-chief.md` | The patrol lines. 31 non-empty lines become 34, inside the cap of 40 (basetobase/shared/test/design.test.ts:34-37). Lines :3, :17 and :19 still apply to every file that is not the plan. |
| `basetobase/shared/test/design.test.ts` | T1 and T3. |
| `plugins/standard/standard_test.go` | T2 (`TestRulesStateTheStandard`, :120) and T3. The test already reads a file outside the plugin (`rosterPath`, :23). |
| `.basetobase/CLAUDE.md:7`, `basetobase/CLAUDE.md:17` | Granite Chief's summary adds the plan exception and names rules.md as its author side. |
| `plugins/CLAUDE.md:16`, `plugins/standard/doc.go:1-2` | The shared form is an interface with granite-chief.md, like the template's headings: change them together. doc.go's coverage line names it. |
| `docs/BEST_PRACTICES.md:488-490` | One sentence: the code PR may add the plan writing-plans wrote for that part, in the form rules.md gives. |
| `plugins/standard/.claude-plugin/plugin.json` | The version (see "Infrastructure and dependencies"). |

Unchanged:
- **Mainline** (.basetobase/patrol/mainline.md) judges behaviour (:2). It did
  not raise the plan on 8e6fb10 (the Base to Base check run's summary,
  `gh api repos/aghchan/simplegoapp/commits/8e6fb10/check-runs`, read
  2026-12-03).
- **writing-plans.** It already writes a `**Spec:**` line, though in no fixed
  form (see "Decisions").
- **`NO_DESIGN_TITLE`** (basetobase/shared/src/design.ts:3), which the
  bypass matches (basetobase/dispatch/src/run/machine.ts:708): the bypass
  still waives only `No approved design`. No other basetobase code
  changes; the table above lists every file.

## API contract

None, because no public endpoint changes. `api/v1/openapi.yml` is untouched.

## Data model and migrations

None, because no table, column or migration changes.

## Scaling

None, because Granite Chief reads at most one more file per PR, with one
`git show`. Load, data and concurrency do not change.

## Infrastructure and dependencies

- No new service, library, config key, secret or CI job.
- `plugin.json` moves to the next minor version above main's at merge, since
  account sync pulls only new versions (plugins/CLAUDE.md:12). Main is
  0.1.0 today (plugin.json:3). The form design's and design-shapes' code PRs
  claim 0.2.0 and 0.3.0, in either order (design-shapes-design.md:506-508).
- P0-P7 are eight Sonnet patrol runs, each about the size of one live Granite
  Chief run on PR #26. They run once, on the owner's Claude plan.
- The release step (a tag and a recruiter bump) is in "Decisions".

## Security

None, because who can open, patrol and merge a PR does not change. The plan
is markdown that nothing runs, and the patrol already reads every diff file
and the description as data (.basetobase/patrol/_verdict.md:19,
.basetobase/CLAUDE.md:13). The exception covers one added `.md` file whose
header repeats the PR's own `Design:` line.

## Failure and rollback

- **A false `Plan file:` hazard.** The author fixes the `**Spec:**` line, or
  moves the plan out as PR #26 did, and pushes. The bypass does not apply
  (design.ts:3).
- **A false clear.** A stray markdown file reaches main. The owner sees the
  diff at merge, and P2-P7 pin the cases the patrol must catch.
- **A session on an older plugin version** writes the old free form and
  gets a hazard. Fixing the line clears it.
- **Runs started before merge** keep the old template (.basetobase/CLAUDE.md:11).
  A push starts a run that has the new rule.
- **Rollback.** Revert in a new PR that raises `plugin.json` again
  (plugins/CLAUDE.md:12). Plans merged under the rule stay on main, as the
  plans "Why" lists did.

## How we'll know it works

- **T1** (vitest, design.test.ts). granite-chief.md says
  `docs/superpowers/plans/`, `exactly one plan file`, `a space or the line's
  end` and `Plan file: <path>`, and keeps 40 lines or fewer.
- **T2** (go, `TestRulesStateTheStandard`). rules.md holds each author
  line's phrase: `may add one plan file`, `then a space or the line's end`
  and `Never edit, rename or delete a plan file`, and keeps 40 lines or
  fewer.
- **T3** (both suites). The shared form is in rules.md and granite-chief.md.
  design.test.ts reads `../../../plugins/standard/rules.md`, and
  standard_test.go reads `../../.basetobase/patrol/granite-chief.md`.
- **P0-P7, by hand before the PR.** Each run builds the prompt the way the
  forwarder does (`readPrompt`, basetobase/forwarder/src/run.ts:353-364;
  `buildPrompt`, prompt.ts:3-17) from the branch's templates, and runs it
  on Sonnet (basetobase.json:43) in a checkout of the fixture head.
  - The base is b3b4b7a.
  - The goal is PR #26's title and description (read 2026-12-03), without
    the "The plan file left this PR" bullet.
  - The fixtures are local commits on 8e6fb10, which holds a3ae2b3's plan.
    They are never pushed.
  - Expected verdicts:
    - **P0**: 8e6fb10 with main's template raises a hazard on the plan.
      This reproduces the live GOAL-1.
    - **P1**: 8e6fb10 raises no `Plan file:` hazard.
    - **P2**: the plan's line says §1, and **P3**: it names another
      approved design. Each raises one `Plan file:` hazard.
    - **P4**: the line is in system-design-flow.md:11's form, with no
      backticks and no part. It raises one `Plan file:` hazard.
    - **P5**: a second added plan raises a `Plan file:` hazard on each plan.
    - **P6**: an edit to `2026-12-03-deploy-readiness.md` raises a
      `Plan file:` hazard on that file, and none on the sign-in plan.
    - **P7**: the goal gains a second `Design:` line (§3). It raises a
      `Plan file:` hazard.

  P0-P7 run by hand because nothing live can run the new rule before merge
  (see "Decisions"). Each verdict's JSON,
  with its fixture SHA, goes in the PR description.
- **After merge, as evidence and not a gate:** the first code PR that
  carries a plan, and its check with no `Plan file:` hazard.

## Approaches

| Option | Trade-off |
|---|---|
| **One plan naming the PR's design and part passes (picked, owner)** | The plan stays on main beside its code, and anything else under plans/ is still a hazard. It costs two rule blocks that must agree. |
| Plans never go in code PRs | No rule changes. Plans live only in branch history, as a3ae2b3's does now, and main's record of how each part was planned stops. |
| Each design's Delivery lists its plan file | The existing rule (:17) covers it. A plan's file name is not known at design time, and every design would need edits. |
| All of `docs/superpowers/plans/` is exempt | The simplest rule. Any file there passes, including an unrelated plan or an edit to a merged one. |

## Delivery

- **§1 Plan files in code PRs.** One PR with every file in "Fit with
  existing features". It ships T1-T3, and its description carries P0-P7's
  verdicts and `Design: docs/superpowers/specs/2026-12-03-plan-files-in-code-prs-design.md §1`.
  It touches `.basetobase/**`, so Base to Base does not patrol it
  (basetobase.json:27). The owner reviews it at merge.

## Decisions

- The patrol allows one plan file under `docs/superpowers/plans/` in a code PR when that plan names the same design and part as the PR's `Design:` line **(owner)**, ruled 2026-12-03 ("P2 (a)").
- A plan names its design and part with the `**Spec:**` line it already has, in the shared form **(designer's call)**. Why: writing-plans makes every plan start with a `**Spec:**` line naming its spec (writing-plans SKILL.md:54, :67-68), and both plans written for a part already use this exact form (2026-12-03-deploy-readiness.md:11; a3ae2b3's sign-in.md:11). Over: a separate `Design: <path> §<n>` line in the plan, which repeats the `**Spec:**` line and can disagree with it. Accepts: a plan whose line takes another form fails, as the four older ones would (system-design-flow.md:11, base-to-base-m1-skeleton.md:21, -m2-patrol-sweep.md:13, pm-agent-part-a-upstream.md:16). The author then edits the line and pushes.
- rules.md requires the form; writing-plans stays as it is **(designer's call)**. Why: writing-plans belongs to the external superpowers plugin, and its header asks only for a path, with no format and no part (writing-plans SKILL.md:67-68), while rules.md:1 makes the standard win where the two differ. Over: patching writing-plans, which this repo does not publish. Accepts: the form depends on authors reading rules.md, which the hook injects at session start (plugins/CLAUDE.md:6).
- One plan per PR, and only on a PR with exactly one `Design:` line **(designer's call)**. Why: the ruling names one plan and "the PR's `Design:` line", and the four PRs with a `Design:` line (#5, #9, #25, #26) each had exactly one (`gh api repos/aghchan/simplegoapp/pulls?state=all`, read 2026-12-03). Over: one plan per `Design:` line, which serves a PR delivering parts of several designs (rules.md:12) but makes the patrol match several plans for a case that has not come up. Accepts: such a PR's plans stay out of it, as PR #26's did.
- A plan on main is never edited, renamed or deleted, and a later PR adds a new plan instead **(designer's call)**. Why: a merged plan records how its PR was built, as rules.md:14 protects a design. `--no-renames` (granite-chief.md:4) shows a rename as a delete plus an add, so the base-presence test catches all three. Over: allowing an edit of a plan that names the same part, which lets a follow-up PR refresh its plan but rewrites a merged PR's record. Accepts: a follow-up PR for a part writes a second dated plan.
- Only Granite Chief changes **(designer's call)**. Why: it alone holds a PR to its parts (granite-chief.md:17); Mainline judges behaviour (mainline.md:2) and let the plan through on 8e6fb10; each patroller keeps to its lens (_verdict.md:2); and only these two roles run (basetobase.json:110). Over: a plan line in every template, including the Corduroy template staged-review §2 will add, which puts goal fit in lenses that leave it to Granite Chief. Accepts: that Corduroy template reviews the markdown of every PR that is not docs-only (staged-review-design.md:301-303), so it may raise hygiene hazards on a plan's text, and its own PR settles that.
- The rule is stated twice, to authors in rules.md and to the patrol in granite-chief.md, and both CI suites pin the shared form **(designer's call)**. Why: rules.md is the single source of session rules (plugins/CLAUDE.md:6), and the patrol reads only its own template and _verdict.md (run.ts:360-361). One suite is not enough: ci.yml skips a PR whose every file matches `.basetobase/**` (ci.yml:7), and basetobase-ci runs only for its own paths (basetobase-ci.yml:9). Over: the patrol reading rules.md with `git show`, which ties a checker's prompt to wording written for authors. Accepts: two wordings of one rule, held together only by T3.
- The hazard has the fixed title `Plan file: <path>` **(designer's call)**. Why: P2-P7 match on it, and the author sees which rule fired. Over: a free title like other GOAL hazards, which the fixtures could not match mechanically. Accepts: one more fixed title in the template, not tied to code as `NO_DESIGN_TITLE` is.
- The behaviour is tested by hand, on fixtures, before the PR, not on live fixture PRs **(designer's call)**. Why: §1's PR is not patrolled (Delivery), the agent reads templates from main (basetobase-agent.yml:53), and e2e fakes verdicts (e2e/github.ts:173-174), so nothing live can run the new rule before merge. Over: live fixture PRs after merge, which use the real path but start two agents each and leave closed PRs. Accepts: the runs use the forwarder's prompt but not its job, and the first live check is the first code PR with a plan after merge.
- The release step is a patch tag and a recruiter bump, cut only while main holds no merged and untagged connector §2 code; otherwise this change rides v0.5.0 **(designer's call)**. Why: recruiter pins a tag (design-shapes-design.md:605-609), and PR #26 holds v0.5.0 until its revision lands (PR #26 description, read 2026-12-03), so a patch tag cut after PR #26 merges would release the route-clash gap it holds back. Over: always tagging, which could release the gap. Accepts: recruiter may see this change only at v0.5.0.

## Left to the builder

- The exact phrase each T1/T2 pin uses, as long as each new line has one.
- P3's other approved design, and the copied file's name in P5.
- Whether P0-P7 run through `claude -p` with the forwarder's flags
  (run.ts:301-316) or as a Sonnet subagent given the same prompt.
- The version number at merge.
- Whether §1's PR carries its own plan in the shared form.

## Design review

Panel: GOAL, BLD, QLT, INF, FUN. Why: short design; Scaling and Security are None, and it adds no screen.
