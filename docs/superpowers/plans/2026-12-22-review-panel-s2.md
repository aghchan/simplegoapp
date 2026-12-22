# Review Panel §2: The Panel Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The design panel repeats itself less: one owning lens per template heading, a severity on every challenge, re-checks scoped to open blocking challenges, a closing sweep before quorum and a round cap, with a panel-eval result showing it is no worse than main's panel.

**Architecture:**
- Everything is skill text, the tests that pin it, one patrol template line and one recorded eval result. No production code changes.
- The design holds the whole new text of the contract, seven SKILL.md sections and every changed lens line. Tasks copy it from the design by line range and prove the copy with a command.
- Tasks 1-5 are text and tests. Task 6 is E1, an eval run by the controlling session. Task 7 is the final verification and the PR.

**Tech Stack:** Markdown skill files; Go standard-library tests in package `standard` (`plugins/standard`); vitest in `basetobase/`; `claude plugin validate --strict`; the Agent tool, on the models the Sweep section names, for E1; `gh api` REST for the PR.

**Spec:** `docs/superpowers/specs/2026-12-15-review-panel-design.md` §2 (Delivery's "§2 The panel": the **Overlaps removed**, **Contract**, **Skill sections** and **Lens changes** blocks of "Fit with existing features", S1-S5 and E1). Read the design beside this plan. Where the two differ the design wins, unless the point is listed under "Plan rulings".

## Global Constraints

**Branch and PR**
- Work in the worktree `/home/user/sga-panel-s2`, on branch `claude/sleepy-babbage-yagb39-panel-s2`, cut from origin/main at ccd7623. This plan file is the branch's first commit and the PR's only plan file.
- One PR into main, titled `Review panel §2: the panel`. Its description has exactly one line that starts `Design:`, and it is `Design: docs/superpowers/specs/2026-12-15-review-panel-design.md §2`.
- No file under `docs/superpowers/specs/` changes, and no plan file already on main changes.
- The complete file list, 20 files:
  - This plan file
  - `plugins/standard/skills/system-design/SKILL.md`, `plugins/standard/skills/system-design/template.md`
  - `plugins/standard/skills/system-design/lenses/`: `_challenge.md`, `bluebird.md`, `builder.md`, `corduroy.md`, `gold-coast.md`, `granite-chief.md`, `kt-22.md`, `magic-carpet.md`, `mainline.md`, `summit-six.md`
  - `plugins/standard/standard_test.go`, `plugins/standard/doc.go`, `plugins/standard/.claude-plugin/plugin.json`, `plugins/CLAUDE.md`
  - `.basetobase/patrol/granite-chief.md`, `basetobase/shared/test/design.test.ts`
  - `testdata/panel-eval/result.json`
- Apply nothing from the design's other two Delivery parts. `rules.md`, `precheck.md`, `.claude/skills/panel-eval/`, `testdata/panel-eval/CLAUDE.md` and the six cases do not change.
- `testdata/panel-eval/partial.json` is never committed.

**Commits**
- Every commit message ends with these two lines, in this order:
  - `Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>`
  - `Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm`
- Do not push before Task 7.

**Text**
- Where a step names design lines, copy them from the design character for character: `→` is U+2192, `≤` is U+2264, quotes are straight. Never retype them from this plan. Run the step's check.
- In the commands below, `$D` is `docs/superpowers/specs/2026-12-15-review-panel-design.md`, `$K` is `plugins/standard/skills/system-design/SKILL.md` and `$L` is `plugins/standard/skills/system-design/lenses`. Set them first; run from the worktree root, in bash.
- `_challenge.md` and each lens stay within 40 non-empty lines; each rule is one line.

**Tests**
- **The red window.** From Task 3's commit until Task 6's, the subtest `TestPanelEvalResult/committed_result` fails with `hashes differ`, because the committed result was recorded on main's text. It is the only failure allowed, and only Task 6 closes it. Never edit the hashes in `result.json` by hand.
- Every other test passes at the end of every task.

**Go style:** `~/.claude/go-style-CLAUDE.md` owns it. New test code follows the surrounding file: table loops, `t.Errorf` with `%q`, no new import.

**Who runs which task:** Tasks 1-5 run task by task with a reviewer after each. The controlling session runs Tasks 6 and 7 itself: Task 6 needs the Agent tool, Task 7 opens the PR.

## Plan rulings

Where the design leaves a choice open, or its text and the repo differ, this is the call.

1. **`Owns:` is inserted as line 3; today's line 3 stays and moves down.** Why: the Fit table says each lens "gains an `Owns:` line as line 3". Cost if wrong: replacing today's line 3 would silently drop a criterion from every lens.
2. **"New line after line 3" (summit-six, gold-coast) means after today's line 3, not after the `Owns:` line.** Why: "Lens changes" says its line numbers are today's. Cost if wrong: two bullets in the other order; no change in meaning.
3. **builder.md line 6 loses its last sentence, "A wrong one breaks a caller, the contract or the data."** Why: the design says the line "ends" with the two new sentences straight after "to extend.". Cost if wrong: a sentence of reasoning is lost, no criterion.
4. **The "Lens changes" list is followed, not the Fit table's "seven change".** Six lenses change lines besides gaining `Owns:`; granite-chief.md gains `Owns:` only. Cost if wrong: none found, as the list gives granite-chief no other line.
5. **S2's absence check ignores case.** The design's string starts `Re-attack`, and main's contract holds `re-attack` in lower case (_challenge.md:14), so the literal check already passes on main and cannot fail. Cost if wrong: none; the new contract holds neither form.
6. **S1 also pins the text that takes over each removed overlap, and the absence of builder's "Every section but "Design review" is yours".** Why: S1 as written passes when a criterion is deleted and its keeper never changed, and that builder sentence contradicts its `Owns:` line. Cost if wrong: a few more strings to move when a lens is reworded.
7. **S4 also pins design lines 129, 163, 178 and 179, and the absence of `Test notes: <JSON>` and `Test notes for the plan`.** Why: goal 1's ownership line, goal 3's "its own challenges" and the record endings the patrol reads have no other test. Cost if wrong: four more pinned lines.
8. **The model rule is checked as one occurrence of `on Opus` in SKILL.md, inside Sweep's pinned dispatch line.** Why: Re-check now says "on Sweep's models", so today's count of two whole model lines no longer applies. Cost if wrong: a later line naming Opus must update the test.
9. **Template sample order: the `noted:` line goes after the `owner:` line, and the two `Test note:` lines after `withdrawn`, with no leading dash.** Why: the order of the endings in the Record section, and its test-note form has no dash. Cost if wrong: order only.
10. **The patrol line lists `noted:` after `owner:` and before `withdrawn`.** Same reason and cost. `Test note:` lines need no patrol rule, because the patrol's line covers only `- <id> <title>` lines.
11. **The version becomes `0.5.0`, the next minor above main's `0.4.0`.** If main's version has moved by Task 7, take the next minor above it. `marketplace.json` holds no version and does not change; `versionFloor` stays. Cost if wrong: account sync pulls nothing until the next bump.
12. **Coverage lines.** The design cites `doc.go:1-4`; the comment is lines 1-6 today. plugins/CLAUDE.md:13 is right. Line 15 of plugins/CLAUDE.md also gains one sentence on `Owns:`, because a lens without one now fails a test. Cost if wrong: one extra sentence.
13. **Other stale design references, none affecting an edit:** "Main is at 34d7ef2" (it is ccd7623; no plugin text changed between them, only `standard_test.go`), and S4's "SKILL.md:48's absence", which means the old revision rule checked at standard_test.go:549. That check stays.
14. **Task order puts the contract third and SKILL.md fourth.** Why: it keeps the red window as short as the text allows. Cost if wrong: none; one PR carries both.
15. **E1 reuses main's committed `after` runs as `before`, with `before.commit` 34d7ef2fed5e4e24b07038e953f819059e2c1fc1,** the commit those runs were made on. Task 6 also checks that no lens file differs between that commit and origin/main, because the hashes do not cover the lenses. Cost if wrong: 11.7 M more tokens for a fresh `before`.
16. **E1 scores as E0 did: the controlling session dispatches the lenses, and one scorer subagent per case returns scores only.** `tokens` and `dispatches` count lens dispatches, not scorers, as in E0. Why: a different method would move the numbers for reasons other than the panel, and the holdout rule bars reading holdout challenges. Cost if wrong: `before` and `after` are not comparable.
17. **A return outside the contract is dispatched once more, counted; a second bad return stops the invocation for the owner.** Under the new contract that includes a challenge with no `severity`, or a `status` that disagrees with the severities. One that lacks only `testNotes` is read with it empty. Why: §1's plan bounded the retry this way. Cost if wrong: a stopped run that resumes from `partial.json`.
18. **The text is final before E1.** The controlling session reviews the whole branch diff before Task 6. An edit after E1 to any lens, `_challenge.md` or the Sweep section voids the result, although the hashes cover only the last two. Why: otherwise the PR would report scores of text it does not ship. Cost if wrong: one repeated invocation, 11.7 M.
19. **If the gate fails, stop and take the scores to the owner.** The text under test is the approved design's own, so revising it is a design revision through its own loop, in its own PR. No case is re-run to pass. Cost if wrong: §2 waits.

## Review Focus

Five ways this can go wrong with the design's tests green. Each has its check in the task named.

1. **An overlap is removed and its keeper never gained the wording.** Nobody then checks a secret's holder, or a bound only `openapi.yml` states. Expected: the keeper's new text is present. Test: Task 1's `kept` table.
2. **The absence check for the old re-attack line can never fail.** Expected: it fails on main's text. Test: Task 3 compares in lower case, and its red step shows the failure.
3. **A record that ends a line `: noted: <reason>`, as the skill says, is refused by the patrol as an open challenge.** Expected: skill, template and patrol accept the same ending. Test: the same text is pinned in Task 2 (template and patrol) and Task 4 (Record).
4. **The re-check prompt still carries the round's test notes, or a lens is sent every lens's challenges.** Expected: only its own challenges. Test: Task 4 pins design lines 162 and 163 and the absence of `Test notes: <JSON>`.
5. **An E1 return with no `severity`, or `clear` beside a blocking challenge, is scored as if sound.** Expected: dispatched again. Check: Task 6, Step 4, and its sum check `blocking + notes = challenges` in every case.

---

### Task 1: One owning lens per heading (S1)

**Files:**
- Modify: the nine lenses in `plugins/standard/skills/system-design/lenses/` (not `_challenge.md`)
- Test: `plugins/standard/standard_test.go` (new `TestSectionOwners`, after `TestLensStyle`)

**Interfaces:**
- Consumes: `lenses(t)`, `readLens(t, file)`, `quoted`, `templatePath` (all in `standard_test.go`).
- Produces: a line starting `Owns:` as line 3 of every lens; Tasks 3 and 4's text names it.

- [ ] **Step 1: Write the failing test.** `TestSectionOwners` has three subtests.

  `owners`: for every lens of `lenses(t)`:
  - exactly one line starts `Owns:`, and it is the file's third line;
  - collect the `quoted` matches on it. For `magic-carpet` and `bluebird` there are none. For the other seven, each match adds one to that heading's count.
  - Then every `## ` heading of the template except `Design review` has a count of exactly 1, and no other string has a count.

  `removed`: each text is absent from its file:

  | File | Text |
  |---|---|
  | `summit-six.md` | ``stated only in `openapi.yml` `` (without the trailing space) |
  | `summit-six.md` | `a payload with no size bound` |
  | `gold-coast.md` | `A secret with no named source, holder or rotation path` |
  | `corduroy.md` | `table and config key` |
  | `corduroy.md` | `"Approaches" and "API contract"` |
  | `kt-22.md` | `no stated type` |
  | `mainline.md` | `Behaviour left open` |
  | `builder.md` | `Every section but "Design review" is yours` |

  `kept`: each text is present in its file:

  | File | Text |
  |---|---|
  | `kt-22.md` | ``A constraint only `openapi.yml` states, with no controller check named`` |
  | `kt-22.md` | `A secret with no named source, holder or rotation path` |
  | `kt-22.md` | `no stated bound, format and size limit at the edge` |
  | `gold-coast.md` | `they add, change or read that` |
  | `builder.md` | `an endpoint, field or table that rebuilds one the repo has` |
  | `builder.md` | `a field with no type or required flag` |
  | `builder.md` | `status code, ordering, column, nullability` |

- [ ] **Step 2: Run it.** `go test ./plugins/standard -run TestSectionOwners -count=1`. Expected: FAIL in all three subtests: no `Owns:` line in any lens, all eight removed texts present, and five of the seven kept texts absent (builder's last two are on main).

- [ ] **Step 3: Edit the nine lenses** as design lines 185-193 state, with rulings 1-4. All line numbers there are today's, so work from the bottom of each file up. Two lines are given in part:
  - `builder.md` line 6: today's text up to and including "which of two existing things to extend.", then `Config keys are gold-coast's; secrets are kt-22's.`
  - `kt-22.md` line 8: the first sentence stays; only the second is replaced.

- [ ] **Step 4: Check the text against the design.**

```bash
git diff -U0 -- $L | grep '^+[^+]' | cut -c2- | while IFS= read -r l; do
  sed -n 185,193p $D | grep -qF -- "$l" || printf '%s\n' "$l"; done
git diff --numstat -- $L
```

  Expected: the loop prints exactly two lines, builder.md's `- Guesses that matter: …` and kt-22.md's `- A secret in source, …` (the two given in part). The numstat, added/removed: bluebird 1/0, builder 4/2, corduroy 3/2, gold-coast 4/3, granite-chief 1/0, kt-22 4/3, magic-carpet 1/0, mainline 3/1, summit-six 3/2.

- [ ] **Step 5: Run the package.** `go test ./plugins/standard -count=1`. Expected: PASS. The contract and Sweep section have not moved, so the eval result still matches.

- [ ] **Step 6: Commit** the nine lenses and `standard_test.go`: `feat: each template heading has one owning lens`.

### Task 2: The `noted:` ending in the template and the patrol (S3, S5)

**Files:**
- Modify: `plugins/standard/skills/system-design/template.md` (after lines 100 and 101)
- Modify: `.basetobase/patrol/granite-chief.md` (line 30)
- Test: `plugins/standard/standard_test.go` (`TestTemplateSections`), `basetobase/shared/test/design.test.ts` (the second `it.each`, lines 20-37)

**Interfaces:**
- Consumes: nothing.
- Produces: the ending `: noted: <reason>` and the two `Test note:` forms, which Task 4's Record section states in the same words.

- [ ] **Step 1: Write the failing tests.**
  - In `TestTemplateSections`, beside the `countLine` check, assert the template holds each of these as a whole line:

```go
"- <id> <title>: noted: <reason>",
"Test note: <text>: added <test id>",
"Test note: <text>: declined: <reason>",
```

  - In `design.test.ts`, add to the second `it.each` list: `` "`: noted: <reason>`" ``, with the comment `// a note closes on the author's one-line answer (the system-design skill's Record section)`.

- [ ] **Step 2: Run them.** `go test ./plugins/standard -run TestTemplateSections -count=1`, expected: FAIL on the three lines. `(cd basetobase && npm ci && npx vitest run shared/test/design.test.ts)`, expected: 1 failed, the `noted:` row.

- [ ] **Step 3: Edit the template sample.** Insert `- <id> <title>: noted: <reason>` after line 100 (the `owner:` line), and the two `Test note:` lines after line 101 (the `withdrawn` line), before the blank line. No heading changes.

- [ ] **Step 4: Edit the patrol line.** In line 30, ``, `: owner: <ruling>` or `: withdrawn`.`` becomes ``, `: owner: <ruling>`, `: noted: <reason>` or `: withdrawn`.`` Nothing else on the line changes. Check: `grep -c . .basetobase/patrol/granite-chief.md` prints `33`.

- [ ] **Step 5: Run both again.** `go test ./plugins/standard -count=1` and `(cd basetobase && npx vitest run shared/test/design.test.ts)`. Expected: PASS, the second with 29 tests.

- [ ] **Step 6: Commit** the four files: `feat: the design record accepts noted: endings and test notes`.

### Task 3: The contract (S2)

**Files:**
- Modify: `plugins/standard/skills/system-design/lenses/_challenge.md` (whole file)
- Test: `plugins/standard/standard_test.go` (`TestChallengeContract`, lines 390-424)

**Interfaces:**
- Consumes: the lenses' `Owns:` lines (Task 1).
- Produces: `"severity":"<blocking|note>"` on a challenge, which Task 4's text and Task 6's scoring read. The red window opens here.

- [ ] **Step 1: Change the test.**
  - Drop the five pins at lines 410-414 and their comment.
  - Rewrite the comment above `"testNotes":`: the author answers each line in the round it comes back (SKILL.md).
  - Add `` `"severity":"<blocking|note>"` ``, and these contract lines, copied whole from the design: line 89 (severity), line 95 and line 96 (the two `From round 3` lines).
  - Replace the absence check with one on `strings.ToLower(contract)` for `re-attack every section of your lens on each revision` (ruling 5).
  - Every other pin stays.

- [ ] **Step 2: Run it.** `go test ./plugins/standard -run TestChallengeContract -count=1`. Expected: FAIL on the four new strings and on the old re-attack line.

- [ ] **Step 3: Replace the file** with design lines 81-115: `sed -n 81,115p $D > $L/_challenge.md`.

- [ ] **Step 4: Check it.** `diff <(sed -n 81,115p $D) $L/_challenge.md` prints nothing; `head -1` starts `Stance: adversarial.` and `tail -1` is `- Do not edit the design, commit or push.`; `grep -c .` prints `34`; `sha256sum` starts `feaac0bbbfa8e53d`.

- [ ] **Step 5: Run the package.** `go test ./plugins/standard -count=1 2>&1 | grep -E '^ *--- FAIL'`. Expected: exactly `TestPanelEvalResult` and `TestPanelEvalResult/committed_result` (the red window).

- [ ] **Step 6: Commit** the two files: `feat: challenge severity and owned headings in the contract`.

### Task 4: The skill's seven sections (S4)

**Files:**
- Modify: `plugins/standard/skills/system-design/SKILL.md`: Files, Sweep, Answer, Owner questions, Re-check, Quorum, Record; and Sign-off's line 91 removed
- Test: `plugins/standard/standard_test.go` (`TestSkillReferences`, lines 446-613)

**Interfaces:**
- Consumes: the contract's `severity` and `testNotes` (Task 3), the endings (Task 2).
- Produces: the Sweep section that Task 6 runs and `evalHashes` hashes.

- [ ] **Step 1: Change the test.** In the whole-line list (lines 522-544), whose entries are the lines without their leading `- `:
  - Replace four, with the design's line: the model line (526) by design line 132; `` `Changed` for a lens `` (529) by 135; the `testNotes`-absent line (530) by 138; the re-check prompt (539) by 162.
  - Drop two: `` `Test notes`: every … `` (540) and `Put the quorum round's …` (542).
  - Add, from the design: 129 (owners), 142 (repeat), 143 and 144 (notes), 145 (test note), 149 (round cap), 161 (re-check dispatch), 163 (own challenges), 167 (closing sweep), 168 (quorum), 178 (endings), 179 (test-note endings).
  - Every other entry stays: its wording is the same in the new sections or sits in a section that does not change.

  Then:
  - Replace the `modelLine` count (552-555) with `strings.Count(body, "on Opus") == 1` (ruling 8).
  - Assert `body` contains none of `open challenges or not`, `Test notes: <JSON>`, `Test notes for the plan`.
  - In the prompt loop, drop the `Test notes: <JSON>.` condition (571-573). The two-prompt count and its three required fields stay.
  - The absence check at 549, the section-order check at 556 and the panel-line checks stay.

- [ ] **Step 2: Run it.** `go test ./plugins/standard -run TestSkillReferences -count=1`. Expected: FAIL on the 16 replaced or added lines, the `on Opus` count (2) and the three absences.

- [ ] **Step 3: Replace the seven sections** with their blocks in design lines 123-181. Each section keeps its place in the file: `## Pre-check` stays between Owner questions and Re-check, and one blank line separates sections. Delete Sign-off's line 91 (`- Put the quorum round's …`). Change nothing else.

- [ ] **Step 4: Check it.**

```bash
sec() { awk -v h="## $1" '$0==h{p=1;print;next} /^## /{p=0} p&&NF'; }
for s in Files Sweep Answer "Owner questions" Re-check Quorum Record; do
  diff <(sed -n 123,181p $D | sec "$s") <(sec "$s" < $K) && echo "same $s"; done
for s in "Size and panel" Draft Pre-check Sign-off Revisions "After a bypass"; do
  diff <(git show origin/main:$K | sec "$s") <(sec "$s" < $K) && echo "kept $s"; done
awk '/^## Sweep$/{p=1;print;next} /^## /{p=0} p' $K | sha256sum
```

  Expected: seven `same` lines; five `kept` lines, with Sign-off showing one removed line and no other difference; a hash that starts `af31246d718b056f`.

- [ ] **Step 5: Run the package.** As Task 3, Step 5. Expected: the same two failures only.

- [ ] **Step 6: Commit** the two files: `feat: scoped re-checks, a closing sweep and a round cap in the design loop`.

### Task 5: The coverage lines and the version

**Files:**
- Modify: `plugins/standard/doc.go` (lines 1-6), `plugins/CLAUDE.md` (lines 13 and 15), `plugins/standard/.claude-plugin/plugin.json` (line 3)

**Interfaces:**
- Consumes: the test names of Tasks 1-4 and §1's `TestPanelEvalCases` and `TestPanelEvalResult`.
- Produces: the finished text of the branch.

- [ ] **Step 1: Rewrite `doc.go`'s comment.**

```go
// Package standard holds the tests for the standard plugin: its session-start hook, rules.md, the
// design template's headings, shapes, rules and record endings, the lenses' heads and the one owner
// of each heading, the challenge contract, the pre-check's checklist (precheck.md) against its
// fixtures in testdata/precheck at the repo root, the panel eval's cases and result in
// testdata/panel-eval at the repo root, and the skill's paths and pinned lines; rules.md's plan form
// is held with basetobase/forwarder/src/plan-rules.ts by basetobase/forwarder/test/plan-rules.test.ts.
```

- [ ] **Step 2: Edit `plugins/CLAUDE.md`.**
  - Line 13: ``the template's headings, shapes, rules and `Panel:` line, the lens heads and line caps`` becomes ``the template's headings, shapes, rules, record endings and `Panel:` line, the lens heads, `Owns:` lines and line caps``; and ``so they do not ship), and the skill's paths`` becomes ``so they do not ship), the panel eval's cases and result (`testdata/panel-eval/`, there for the same reason), and the skill's paths``.
  - Line 15 gains at its end: ``Its third starts `Owns:` and quotes the template headings it owns; each heading but "Design review" has exactly one owner, and `magic-carpet` and `bluebird` own none.``

- [ ] **Step 3: Set the version** to `"0.5.0"` (ruling 11).

- [ ] **Step 4: Check.** `go vet ./plugins/standard && gofmt -l plugins/standard` prints nothing; `go test ./plugins/standard -count=1` fails only as in Task 3, Step 5; `claude plugin validate . --strict` and `claude plugin validate plugins/standard --strict` both pass.

- [ ] **Step 5: Commit** the three files: `docs: standard 0.5.0, and the coverage lines name the owners and the panel eval`.

### Task 6: E1, the new `result.json` (controlling session, not a task subagent)

**Files:**
- Modify: `testdata/panel-eval/result.json`
- Local only, never committed: `testdata/panel-eval/partial.json`

**Interfaces:**
- Consumes: `.claude/skills/panel-eval/SKILL.md`, the schemas in `testdata/panel-eval/CLAUDE.md`, the branch's committed plugin text.
- Produces: the committed result and the table for the PR description.

Follow the skill with rulings 15-19. E1 in figures:

| | |
|---|---|
| Sides run | `after` only, 2 runs; `before` is main's committed `after` runs |
| Lens dispatches | 76 (38 a run), plus any lens dispatched again |
| Estimate (design, "Scaling") | 11.7 M tokens, 5.9 M a run; E0 spent 9,566,269 on the same 76 |
| Ceiling | 30,000,000 tokens |
| Estimate per case, both runs | release-tags-r1 2.10 M; connector-r2 2.16 M; plan-files-r1 1.45 M; release-tags-r2 2.21 M; design-shapes-q 1.52 M; connector-q7 2.29 M |

What passes, from main's runs and the tolerances:

| Key | `before` | `after` passes when |
|---|---|---|
| `recallHoldout` | 0.625, 0.75 | the lower run is at least 0.5 |
| `noise` | 5.33, 5.67 | the higher run is at most 74 challenges over 12 dispatches (6.17) |
| `tokens` | 4,757,962 and 4,808,307 | the higher run is at most 5,289,137 |
| `duplicates` | 34, 27 | the two runs sum to at most 75 (mean 37.5) |

- [ ] **Step 1: Check the ground.**
  - The whole branch diff has been reviewed and `git status --short` is empty (ruling 18).
  - `git fetch origin main '+refs/pull/*/head:refs/remotes/pr/*'`. A failed fetch stops here. If main has moved, merge it now, not after the run.
  - `before` can be reused: `git show origin/main:$L/_challenge.md | sha256sum` starts `306b16bf85b9e6cc`; `git show origin/main:$K | awk '/^## Sweep$/{p=1;print;next} /^## /{p=0} p' | sha256sum` starts `e3eaae5f1cfd4f44`; both equal `hashes` in the committed `result.json`; and `git diff --quiet 34d7ef2 origin/main -- plugins/standard/skills/system-design && echo same` prints `same`. If any fails, run `before` too, as the skill says: 152 dispatches, an estimate of 23.5 M.
  - `git rev-parse HEAD` is `after.commit`.
  - No PR is waiting on a patrol review (design, "Failure and rollback": the eval shares the five-hour usage limit).

- [ ] **Step 2: State the cost** in the session before the first dispatch: 76 dispatches, 11.7 M estimated, 30 M ceiling.

- [ ] **Step 3: Start or resume `partial.json`.** Its key: the two new hashes from `go test ./plugins/standard -run 'TestPanelEvalResult/committed_result' -count=1` (they start `feaac0bb` and `af31246d`), `before` 34d7ef2fed5e4e24b07038e953f819059e2c1fc1, `after` from Step 1, and the cases' sha256. A matching key resumes at the next unfinished case; a different one discards the file.

- [ ] **Step 4: Run each case, in the design's table order.** Before a case, stop if the tokens so far plus its estimate pass 30,000,000. Then, for case `<id>`:
  1. `git worktree add --detach <scratch>/panel-eval/<id> <commit>`.
  2. Twice: dispatch one subagent per role id in the case's `lenses`, all in one message, `granite-chief` and `kt-22` on Opus and the rest on Sonnet, with the prompt `Sweep. Revision: 1. Round: 1. Lens: <worktree>/<lens path>. Contract: <worktree>/<contract path>. Design: <scratch>/panel-eval/<id>/<design>. Changed: all. Next id: <PREFIX>-1. Return only the JSON object.` `<worktree>` is `/home/user/sga-panel-s2`; `<PREFIX>` is on the lens's line 2. Add nothing else to the prompt.
  3. Check each return against the contract and dispatch again as ruling 17 says.
  4. Have one scorer subagent score both runs by the skill's "Score, per run", from the returns and the case file. It returns the two scores and no challenge text. In each, `blocking + notes` equals `challenges`.
  5. Write the scores under the case's `after` in `partial.json`; write no `before`.
  6. `git worktree remove <scratch>/panel-eval/<id>`.

  Never answer, revise or record a challenge, and never change a lens from what a holdout case returned. A stopped invocation resumes from Step 3.

- [ ] **Step 5: Write `result.json`,** only when all six cases have finished: the two new hashes; `before` is the committed file's `after` side, unchanged; `after` is the commit from Step 1 and the two new runs, summed as `testdata/panel-eval/CLAUDE.md` states (`recallTrain` over 9 points, `recallHoldout` over 8, `noise` over the 12 healthy-case dispatches plus any repeats). Two-space indent, one trailing newline.

- [ ] **Step 6: Run the gate.** `go test ./plugins/standard -count=1`. Expected: PASS with no `--- FAIL`: the red window closes. If a gate message appears, follow ruling 19: do not run again, do not edit a score, do not commit.

- [ ] **Step 7: Commit** `testdata/panel-eval/result.json` alone: `test: E1, the panel eval on the new contract and sweep`.

### Task 7: Full verification, then the PR (controlling session)

**Files:** none changed, unless main's plugin version has moved (ruling 11).

**Interfaces:**
- Consumes: the branch as Tasks 1-6 left it.
- Produces: the PR.

- [ ] **Step 1: Go.** `go build ./... && go vet ./... && gofmt -l .` exits 0 with no output. `go test ./... -count=1`: `ok` or `no test files` for every package; datastore tests self-skip.

- [ ] **Step 2: basetobase.** `(cd basetobase && npm ci && npm run typecheck && npm test)`. Expected: PASS (basetobase-ci runs these on this diff).

- [ ] **Step 3: The plugin.** `claude plugin validate . --strict` and `claude plugin validate plugins/standard --strict` both pass. `git fetch origin main && git show origin/main:plugins/standard/.claude-plugin/plugin.json` still shows a version below ours.

- [ ] **Step 4: The file list.** `git diff --name-only origin/main...HEAD | sort`. Expected: exactly these 20 lines.

```
.basetobase/patrol/granite-chief.md
basetobase/shared/test/design.test.ts
docs/superpowers/plans/2026-12-22-review-panel-s2.md
plugins/CLAUDE.md
plugins/standard/.claude-plugin/plugin.json
plugins/standard/doc.go
plugins/standard/skills/system-design/SKILL.md
plugins/standard/skills/system-design/lenses/_challenge.md
plugins/standard/skills/system-design/lenses/bluebird.md
plugins/standard/skills/system-design/lenses/builder.md
plugins/standard/skills/system-design/lenses/corduroy.md
plugins/standard/skills/system-design/lenses/gold-coast.md
plugins/standard/skills/system-design/lenses/granite-chief.md
plugins/standard/skills/system-design/lenses/kt-22.md
plugins/standard/skills/system-design/lenses/magic-carpet.md
plugins/standard/skills/system-design/lenses/mainline.md
plugins/standard/skills/system-design/lenses/summit-six.md
plugins/standard/skills/system-design/template.md
plugins/standard/standard_test.go
testdata/panel-eval/result.json
```

  `git diff --stat <after.commit>..HEAD -- plugins/standard/skills` prints nothing (ruling 18), and `git log --no-merges origin/main..HEAD --format=%B | grep -c '^Claude-Session: '` equals the number of non-merge commits.

- [ ] **Step 5: Open the PR** with `gh api` REST, titled `Review panel §2: the panel`. The description holds:
  - the `Design:` line from Global Constraints, the only line that starts `Design:`;
  - what changes, in a line each for the lenses, the contract, the skill sections, the record endings and the version;
  - under "E1": a before and after table with both runs of each side for all eight keys, the gate's four comparisons beside their tolerances, and the dispatches (repeats counted) and tokens spent against the estimate and the ceiling;
  - that `before` is main's committed runs, reused because main's text had not changed;
  - the sentence: the numbers are Claude's record of the run, and the test cannot check that the run took place;
  - that the gate shows "no worse" only, and the gain is judged on the next full design's record (design, "Success");
  - the results of Steps 1-3 and the rulings a reviewer may overrule: 3, 5, 6, 7 and 12.

  No challenge text goes in the description.

- [ ] **Step 6: Before merging,** read this plan file against rules.md's plan lines and post what was checked as a PR comment (rules.md). No tag follows: the design's "Infrastructure and dependencies" says no module tag.

---

## Self-review

- **Coverage.** Delivery §2: `_challenge.md` (Task 3), the SKILL.md sections and the cut Sign-off line (Task 4), the nine lenses and the removed overlaps (Task 1), the template's sample lines, the patrol ending and its pin (Task 2), S1 (Task 1), S2 (Task 3), S3 and S5 (Task 2), S4 (Task 4), the coverage lines and the bump (Task 5), E1 (Task 6), both validate runs (Tasks 5 and 7). The design PR's test notes concern S7 and S8, which are not in this part. "Evidence after merge" belongs to the next full design's PR.
- **Names.** The one new test is `TestSectionOwners`; no new helper or constant is needed. The ending `: noted: <reason>` reads the same in Tasks 2 and 4.
- **Checked by a trial run on 2026-12-22,** in a scratch copy of the worktree: the lens numstat and the two partly given lines, the section diffs, both hashes, the 34 and 33 line counts, and which existing pins fail.
- **Not built here.** No replay of the loop's behaviour, no hash over the lens files, no change to the eval's cases, skill or tolerances: each is a decision of the design.
