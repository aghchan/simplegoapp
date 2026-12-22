# Review Panel §1: The Panel Eval Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** This repository holds a panel eval: a project skill, six recorded cases, one result file recorded on main (E0), and two Go tests that fail unless the cases keep their shape and the result matches the current contract and Sweep section and meets the pass line.

**Architecture:**
- Everything is data, skill text and the Go tests that hold them. No production code and no plugin text changes.
- The cases and the result live at the repo root in `testdata/panel-eval/`, outside the plugin, and the skill lives in `.claude/skills/panel-eval/`, so none of it ships to other repositories.
- The gate is a pure function, `evalGate`, in `plugins/standard/standard_test.go`. `TestPanelEvalResult` runs it on in-test values and then on the committed `result.json`.
- Tasks 1-3 are files and tests. Task 4 is E0, an eval run by the controlling session. Task 5 is the final verification and the PR.

**Tech Stack:** JSON data files; Markdown skill and CLAUDE.md files; Go standard-library tests in package `standard` (`plugins/standard`); `claude plugin validate --strict`; the Agent tool, on the models main's Sweep section names, for E0; `gh api` REST for the PR.

**Spec:** `docs/superpowers/specs/2026-12-15-review-panel-design.md` §1 (Delivery's "§1 The panel eval": the **Panel eval** block of "Fit with existing features", S6 and E0). Read the design beside this plan. Where the two differ the design wins, unless the point is listed under "Plan rulings".

## Global Constraints

**Branch and PR**
- Work in the worktree `/home/user/sga-panel-eval`, on branch `claude/sleepy-babbage-yagb39-panel-eval`, cut from origin/main at 34d7ef2. This plan file is the branch's first commit. One PR into main.
- The PR touches no file under `docs/superpowers/specs/` and no plan already on main.
- The PR description has exactly one line that starts `Design:`, and it is `Design: docs/superpowers/specs/2026-12-15-review-panel-design.md §1`.
- The PR does exactly the parts the design's §1 names. The complete file list, 13 files:
  - Create `.claude/skills/panel-eval/SKILL.md`
  - Create `testdata/panel-eval/CLAUDE.md`
  - Create `testdata/panel-eval/cases/release-tags-r1.json`, `connector-r2.json`, `plan-files-r1.json`, `release-tags-r2.json`, `design-shapes-q.json`, `connector-q7.json`
  - Create `testdata/panel-eval/result.json`
  - Modify `.gitignore`
  - Modify `plugins/standard/standard_test.go`
  - Modify `plugins/CLAUDE.md`
  - This plan file (the one plan file a code PR may carry, rules.md).
- Unchanged: every file under `plugins/standard/` but `standard_test.go` (`plugin.json` stays at `0.4.0`, `doc.go` stays as it is), every lens, `_challenge.md`, the system-design `SKILL.md`, `rules.md`, and everything under `.basetobase/` and `basetobase/`.
- Apply nothing from the design's other two Delivery parts. This PR changes no contract text, no skill section of the plugin, no lens and no rule.
- `testdata/panel-eval/partial.json` is never committed.

**Commits**
- Every commit ends with these two trailer lines, in this order, and names no other model:
  - `Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>`
  - `Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm`
- Do not push before Task 5.

**Tests**
- `go build ./... && go vet ./... && gofmt -l .` prints nothing; `go test ./... -count=1` passes from the repo root.
- `claude plugin validate . --strict` and `claude plugin validate plugins/standard --strict` both pass (CI job `plugin`).
- `npm test` in `basetobase/` is not run: the diff touches nothing under `basetobase/**` or `.basetobase/**`.

**Text**
- Exact text the design fixes is copied verbatim into the steps below. Copy it from this plan character for character: `≤` is U+2264, quotes are straight.
- Tolerances, verbatim from the design: `recallHoldout` 0.125 (one of the 8 holdout points); `noise` 0.5 per dispatch; `tokens` 10%; mean `duplicates` 7 (revision 10; it was 1 when Tasks 1-4 ran). Token ceiling per invocation: 30,000,000.
- `result.json` and `partial.json` hold scores, never challenge text (design, "Security").

**Go style:** `~/.claude/go-style-CLAUDE.md` owns it. New test code follows the surrounding file: table loops, `t.Errorf` with `%q`, no new dependency beyond the standard library (`crypto/sha256`, `encoding/hex`, `path` and `unicode/utf8` are new imports).

**Who runs which task:** Tasks 1-3 run task by task with a reviewer after each. The controlling session runs Tasks 4 and 5 itself: Task 4 needs the Agent tool, Task 5 opens the PR.

## Plan rulings

Where the design leaves a number or rule open, or its text and the repo differ, this is the call.

1. **E0 is run by the controlling session, in Task 4, after Tasks 1-3 are committed.** Why: it needs the Agent tool and judgement on each return, and a task subagent has neither the tool nor the budget.
2. **E0 runs one copy twice: 76 lens dispatches, estimated at 11.7 M tokens.** The skill's "run `before` too" does not apply. Why: the design's E0 line says "two runs on main, written as both `before` and `after`"; one run is 38 dispatches (7+7+5+7+5+7), and the design's per-dispatch estimate on the six designs gives 5,872,646 a run.
3. **Both `commit` values in E0's result are `git rev-parse origin/main` at run time,** after `git diff --quiet origin/main -- plugins/standard/skills/system-design` shows the branch's copy is main's. Why: the run is "on main", and §1 changes no plugin text.
4. **E0 counts every returned challenge as `blocking`, and `notes` is 0.** Why: main's contract has no `severity` key and holds every challenge to quorum (design, "Why": "Every challenge blocks").
5. **The PR's pass rule for E0: all six cases finished both runs, and `go test ./plugins/standard -run TestPanelEvalResult -count=1` passes on the committed `result.json`. No score floor.** Why: E0 is the baseline, and the design says its gate "passes by construction"; a floor would be a number no section states.
6. **E0's two-run spread is reported in the PR description beside each tolerance; a spread wider than a tolerance is stated there in one line for the owner and does not block the PR.** No run is repeated to narrow it. Why: the design says the spread "is reported beside them" and "there is no re-run to pass".
7. **A lens whose return is not one JSON object in the contract is dispatched once more (Sweep's rule), and the extra dispatch and its tokens are counted. A second bad return stops the invocation; the controller reports it to the owner.** Why: the Sweep rule has no bound, and an eval must not spend without one.
8. **The Sweep prompt is main's, unchanged, with the absolute paths in Task 4.** Nothing tells a lens which checkout to check claims against. Why: the skill says to dispatch "that copy's Sweep"; any added line would differ from what the panel runs. Both sides read alike, so the comparison holds.
9. **The design says "Main is at cd5c581" and that design-shapes §1 is not built. Main is at 34d7ef2 with design-shapes §1 merged (#43) and `plugin.json` at `0.4.0`.** The repo is followed: E0 hashes today's `_challenge.md` and Sweep section, and the design's "First:" step is already done.
10. **No plugin version bump.** Why: the design's Fit row says "§1 does not touch the plugin"; `standard_test.go` is under `plugins/standard/` but is a Go test no session reads. Both `claude plugin validate --strict` runs still happen, because a file under the plugin directory changes and CI runs them.
11. **The design counts the new contract at 35 non-empty lines; its block holds 34. Main's `_challenge.md` also holds 34 today.** Neither figure enters §1: E0 hashes the file's bytes and no test here counts its lines.
12. **The design's byte figures for the six designs are each one byte low** (`git cat-file -s` gives 37,420, 53,738, 17,994, 66,902, 44,381 and 91,471). The case files carry no byte count, and the estimate is the same to three figures.
13. **`.gitignore` is in the PR.** Why: the Fit table's panel-eval row names it, though Delivery's §1 line does not, and the skill writes `partial.json`.
14. **`doc.go` and plugins/CLAUDE.md's coverage line (line 13) are not touched.** Why: Delivery lists "the coverage lines" under the design's next part and only "plugins/CLAUDE.md's eval line" here. `testdata/panel-eval/CLAUDE.md` names the two tests, so the new files are documented where they live.
15. **The eval line is added as the last line of plugins/CLAUDE.md.** Why: the design fixes its text, not its place.
16. **`partial.json`'s shape is fixed in `testdata/panel-eval/CLAUDE.md` (Task 3),** with per-case counts from which a run's totals are summed. Why: the design fixes only its key.
17. **The Sweep section starts at the first line that is exactly `## Sweep`.** A file without one is an error, and a section that ends the file runs to its end. Why: the design says "the `## Sweep` line".
18. **A value exactly at a tolerance passes; the token test is done in integers** (`after*100 > before*110`). Why: the design says "beyond its tolerance", and 0.125 and 0.5 are exact in binary while 1.1 is not.
19. **Checks the design does not name, added because each catches a mistake before it costs an eval run:** a case's `id` equals its file name; unknown JSON keys are refused in cases and in the result; a case's design file exists on the branch; each side of a result holds exactly two runs; each committed run's `dispatches` is at least the cases' lens count (38 today). The design's "Commits are not resolved" stands.
20. **Between Task 2 and Task 4 the subtest `TestPanelEvalResult/committed_result` fails, for want of `result.json`.** Why: the design's failure row says the test "fails until every case has finished", and a skip would let a deleted result pass. Tasks 2 and 3 are verified with the commands their steps give.

## Review Focus

Five ways the tests can pass while the eval is wrong. Each has its test in the task named.

1. **A gate that reads the first run, or the mean, where the design says the lower or the higher of two.** Expected: after's worse run decides, against before's worse run. Test: Task 2's `gate` table has rows where the two runs differ and only the lower (recall) or higher (noise, tokens) one gives the right verdict, and a duplicates row where the mean passes and the higher run alone would fail.
2. **A `result.json` with no runs, or one run, on a side.** A minimum over nothing passes or panics. Expected: a fault, no panic, no comparison. Test: Task 2's rows `one run` and `no runs`.
3. **A value exactly at a tolerance.** One holdout point lost (0.875 to 0.75), noise up by exactly 0.5, tokens up by exactly 10%. Expected: pass. Test: Task 2's `inside` rows sit exactly on each tolerance.
4. **The Sweep section as the file's last section, a file with no `## Sweep`, or a `## Sweeping` heading.** Expected: to the end of the file; an error; an error. Test: Task 2's `sweep section` table.
5. **A case file that names a lens by its prefix (`GOAL`), a design path that climbs out of the specs directory, or a misspelt key.** The eval would fail only after its worktree is made, or silently score nothing. Expected: a fault naming the file. Test: Task 1's `faults` table and the decoder's unknown-key refusal.

---

### Task 1: The six cases and `TestPanelEvalCases` (S6, first half)

**Files:**
- Create: `testdata/panel-eval/cases/release-tags-r1.json`, `connector-r2.json`, `plan-files-r1.json`, `release-tags-r2.json`, `design-shapes-q.json`, `connector-q7.json`
- Test: `plugins/standard/standard_test.go` (new `TestPanelEvalCases`, new helpers and constants)

**Interfaces:**
- Consumes: `lenses(t) []lens` (standard_test.go:282), whose `id` and `prefix` fields give the role ids and challenge prefixes.
- Produces, in `standard_test.go`:
  - Constants `evalDir = "../../testdata/panel-eval"`, `repoRoot = "../.."`, `specsDir = "docs/superpowers/specs/"`, `minHoldoutPoints = 8`, `maxPointChars = 200`.
  - `type evalCase struct` with JSON keys `id`, `design`, `commit` (strings), `lenses` (`[]string`), `split` (string), `known` (`[]evalPoint`); `type evalPoint struct` with keys `point` (string) and `ids` (`[]string`).
  - `func decodeStrict(data []byte, into any) error`: a `json.Decoder` with `DisallowUnknownFields`; an error also when anything follows the first value.
  - `func caseFaults(c evalCase, name string, roster []lens) []string`: one message per broken rule, empty when the case is sound. `name` is the file name without `.json`.
  - `func readCases(t *testing.T) []evalCase`: every `cases/*.json` in name order, decoded strictly; `t.Fatal` on a read or decode error or when there is no file.

- [ ] **Step 1: Write the failing test.** `TestPanelEvalCases` has two subtests.

  `faults`: a table over `caseFaults` with a sound base case (`id` and name `x-r1`, `design` `docs/superpowers/specs/2026-12-01-design-shapes-design.md`, a 40-hex `commit`, `lenses` `["builder","mainline"]`, `split` `train`, one known point with ids `["BLD-1","FUN-2"]`) and one changed field per row. Each row wants no fault, or exactly one fault containing the given word:

  | Row | Change | Wants |
  |---|---|---|
  | sound | none | none |
  | healthy | `known` is `[]` | none |
  | id | name is `y-r1` | `id` |
  | short commit | `commit` is `34d7ef2` | `commit` |
  | upper-case commit | 40 hex digits, one `A` | `commit` |
  | outside specs | `design` is `docs/superpowers/plans/x.md` | `design` |
  | climbing path | `design` is `docs/superpowers/specs/../plans/x.md` | `design` |
  | missing design | `design` is `docs/superpowers/specs/no-such-design.md` | `design` |
  | prefix for a lens | `lenses` is `["GOAL"]`, `known` `[]` | `lenses` |
  | groomer | `lenses` is `["groomer"]`, `known` `[]` | `lenses` |
  | repeated lens | `lenses` is `["builder","mainline","builder"]` | `lenses` |
  | no lens | `lenses` is `[]`, `known` `[]` | `lenses` |
  | split | `split` is `test` | `split` |
  | null known | `known` is nil | `known` |
  | long point | a point of 201 runes | `point` |
  | empty point | a point of `""` | `point` |
  | point with no id | `ids` is `[]` | `ids` |
  | id of an absent lens | ids `["SEC-1"]` | `ids` |
  | malformed id | ids `["BLD1"]` | `ids` |

  `committed`: over `readCases(t)`:
  1. `caseFaults(c, <file stem>, lenses(t))` is empty for every case; print each fault with the file name.
  2. No two cases share an `id`.
  3. For each of `train` and `holdout`: at least one case with `len(known) == 0` and at least one with `len(known) > 0`.
  4. The holdout cases' known points sum to at least `minHoldoutPoints`.

  Also one direct check of `decodeStrict`: `{"id":"a","splits":"train"}` into an `evalCase` is an error, and `{"id":"a"} {"id":"b"}` is an error.

- [ ] **Step 2: Run it.** `go test ./plugins/standard -run TestPanelEvalCases -count=1`. Expected: FAIL to compile, `undefined: caseFaults`.

- [ ] **Step 3: Write the helpers.** `caseFaults` applies these rules. Each rule gives at most one message per case, with its word in it:
  - `id`: equals `name`.
  - `commit`: matches `^[0-9a-f]{40}$`.
  - `design`: starts with `specsDir`, ends `.md`, equals `path.Clean` of itself, and `filepath.Join(repoRoot, design)` is a file.
  - `lenses`: not empty, no value twice, each the `id` of a `roster` entry.
  - `split`: `train` or `holdout`.
  - `known`: not nil.
  - `point`: 1 to `maxPointChars` runes (`utf8.RuneCountInString`).
  - `ids`: not empty; each matches `^([A-Z]+)-[0-9]+$` and its prefix is the `prefix` of one of the case's own lenses.

- [ ] **Step 4: Run the `faults` subtest.** `go test ./plugins/standard -run 'TestPanelEvalCases/faults' -count=1`. Expected: PASS.

- [ ] **Step 5: Write the six case files.** Two-space indent, keys in the order `id`, `design`, `commit`, `lenses`, `split`, `known`, one trailing newline. `plan-files-r1.json`, whole:

```json
{
  "id": "plan-files-r1",
  "design": "docs/superpowers/specs/2026-12-03-plan-files-in-code-prs-design.md",
  "commit": "5601618c1516dd4a773688c336eb68b21c64d533",
  "lenses": ["granite-chief", "builder", "corduroy", "gold-coast", "mainline"],
  "split": "holdout",
  "known": [
    {"point": "a Defend hazard still fires on the plan", "ids": ["GOAL-1", "BLD-1", "QLT-1"]},
    {"point": "any .md with a Spec line passes", "ids": ["GOAL-2"]},
    {"point": "a design-and-plan PR has no outcome", "ids": ["QLT-3"]},
    {"point": "nothing keeps a plan out of a design PR", "ids": ["FUN-5"]}
  ]
}
```

  The other five, in the same form. "All seven" is `["builder", "granite-chief", "corduroy", "summit-six", "gold-coast", "kt-22", "mainline"]`; "the five" is the `lenses` value above. `known` is the design's case-table cell for that id, one entry per point between semicolons, the point's words as `point` and the ids in its brackets as `ids`; a healthy case has `"known": []`.

  | File | `design` (under `docs/superpowers/specs/`) | `commit` | `lenses` | `split` | Known points |
  |---|---|---|---|---|---|
  | `release-tags-r1.json` | `2026-12-03-release-tags-design.md` | `69a1f001e2cc58a54bd939db0c3f01a698718c93` | all seven | `train` | 5 |
  | `connector-r2.json` | `2026-11-17-connector-and-sign-in-design.md` | `71d640257445ad12e405951f6fc9db65dae8f3fa` | all seven | `train` | 4 |
  | `release-tags-r2.json` | `2026-12-03-release-tags-design.md` | `5a328e941539a357d210bb84d2f5a5c32132b23e` | all seven | `holdout` | 4 |
  | `design-shapes-q.json` | `2026-12-01-design-shapes-design.md` | `897c677fe711df8d91d78f1d81d5d42b05f99c57` | the five | `train` | 0 |
  | `connector-q7.json` | `2026-11-17-connector-and-sign-in-design.md` | `609ec7375dbfe9d0e4c6e80cd599b84cf7aa3ecc` | all seven | `holdout` | 0 |

  The full commits were resolved on 2026-12-21 from the design's 12-hex prefixes; `71d640257445` needs the design's `git fetch origin '+refs/pull/*/head:refs/remotes/pr/*'` first.

- [ ] **Step 6: Run the package.** `go test ./plugins/standard -count=1`. Expected: PASS. Then `python3 -c "import json,glob;print(sum(len(json.load(open(f))['lenses']) for f in glob.glob('testdata/panel-eval/cases/*.json')))"`. Expected: `38`.

- [ ] **Step 7: Commit.**

```bash
git add testdata/panel-eval/cases plugins/standard/standard_test.go
git commit -m "test: the panel eval's six cases and TestPanelEvalCases" -m "Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm"
```

### Task 2: The gate and `TestPanelEvalResult` (S6, second half)

**Files:**
- Test: `plugins/standard/standard_test.go` (new `TestPanelEvalResult`, new helpers and constants)

**Interfaces:**
- Consumes: `readCases`, `decodeStrict`, `evalDir` (Task 1); `skillPath`, `lensDir`, `challengeFile` (standard_test.go:18).
- Produces, in `standard_test.go`:
  - Constants `evalRuns = 2`, `recallTolerance = 0.125`, `noiseTolerance = 0.5`, `tokenTolerancePercent = 10`, `duplicateTolerance = 7.0`.
  - `type evalRun struct` with JSON keys `recallTrain`, `recallHoldout`, `noise` (`float64`), `duplicates`, `tokens`, `dispatches`, `blocking`, `notes` (`int`).
  - `type evalSide struct` with keys `commit` (string) and `runs` (`[]evalRun`).
  - `type evalResult struct` with keys `hashes` (a struct with string keys `contract` and `sweep`), `before` and `after` (`evalSide`).
  - `func sweepSection(skill string) (string, error)`: the lines from the first line that is exactly `## Sweep` up to but excluding the next line starting `## `, each with its newline; an error when no line is `## Sweep`.
  - `func evalHashes() (contract, sweep string, err error)`: lower-case hex SHA-256 of the whole of `lenses/_challenge.md`, and of `sweepSection` of `SKILL.md`, both as on disk.
  - `func evalGate(result evalResult, contract, sweep string) []string`: one message per failure, empty when the result passes.
  - The hash failure message is exactly `hashes differ: want {"contract":"<contract>","sweep":"<sweep>"}`; Task 3's skill and Task 4 read the expected hashes from it.

- [ ] **Step 1: Write the failing test.** `TestPanelEvalResult` has three subtests.

  `sweep section`: a table over `sweepSection`:

  | Input | Wants |
  |---|---|
  | `"# T\n\n## Sweep\n- a\n\n## Answer\n- b\n"` | `"## Sweep\n- a\n\n"` |
  | `"## Sweep\n- a\n"` | `"## Sweep\n- a\n"` |
  | `"## Sweep\n- a"` | `"## Sweep\n- a"` |
  | `"## Sweep\n### Sub\n- a\n## B\n"` | `"## Sweep\n### Sub\n- a\n"` |
  | `"## Sweeping\n- a\n"` | an error |
  | `"## Answer\n- b\n"` | an error |

  `gate`: a table over `evalGate`. The base result has hashes `c` and `s` (the gate is called with `"c"` and `"s"`), two 40-hex commits, and on both sides two runs of `{recallTrain: 1, recallHoldout: 0.875, noise: 2, duplicates: 2, tokens: 1_000_000, dispatches: 38, blocking: 40, notes: 0}`. Each row changes the base through a `func(*evalResult)` and wants no fault, or exactly one fault containing the given word. Runs are written (first, second):

  | Row | Change | Wants |
  |---|---|---|
  | identical | none | none |
  | recall inside | after `recallHoldout` (0.75, 1) | none |
  | recall outside | after `recallHoldout` (0.625, 1) | `recallHoldout` |
  | recall, before's lower run | before (0.875, 0.5), after (0.375, 0.375) | none |
  | recall, after's second run | after (1, 0.625) | `recallHoldout` |
  | noise inside | after `noise` (2.5, 1) | none |
  | noise outside | after `noise` (2.75, 1) | `noise` |
  | noise, after's second run | after `noise` (1, 2.75) | `noise` |
  | noise, before's higher run | before (2, 3), after (3.5, 3.5) | none |
  | tokens inside | after `tokens` (1_100_000, 900_000) | none |
  | tokens outside | after `tokens` (1_100_001, 900_000) | `tokens` |
  | duplicates inside | after `duplicates` (9, 9) | none |
  | duplicates inside, uneven | after `duplicates` (10, 8) | none |
  | duplicates outside | after `duplicates` (10, 9) | `duplicates` |
  | better everywhere | after `recallHoldout` (1, 1), `noise` (0, 0), `tokens` (1, 1), `duplicates` (0, 0) | none |
  | contract hash | `hashes.contract` is `x` | `hashes differ: want {"contract":"c","sweep":"s"}` |
  | sweep hash | `hashes.sweep` is `x` | `hashes differ` |
  | one run | after has one run | `runs` |
  | no runs | before has no runs | `runs` |
  | three runs | after has three runs | `runs` |
  | short commit | `after.commit` is `34d7ef2` | `commit` |
  | recall above 1 | after `recallHoldout` (1.5, 1) | `recallHoldout` |
  | negative tokens | after `tokens` (-1, 1) | `tokens` |
  | no dispatch | after `dispatches` (0, 38) | `dispatches` |

  `committed result`:
  1. `evalHashes()` returns no error.
  2. Read `result.json` under `evalDir`. On an error: `t.Fatalf` with the error and the line `hashes: want {"contract":"<contract>","sweep":"<sweep>"}`, so the expected hashes print before any result exists.
  3. `decodeStrict` it into an `evalResult`; a decode error is fatal.
  4. Every message of `evalGate(result, contract, sweep)` is a `t.Error`.
  5. Each run on each side has `dispatches` at least the sum of `len(c.lenses)` over `readCases(t)`.

- [ ] **Step 2: Run it.** `go test ./plugins/standard -run TestPanelEvalResult -count=1`. Expected: FAIL to compile, `undefined: evalGate`.

- [ ] **Step 3: Write `sweepSection` and `evalHashes`.** Split with `strings.SplitAfter(skill, "\n")` and compare each line without its trailing `\n`.

- [ ] **Step 4: Write `evalGate`.** In this order:
  1. Shape, for each side by name: `commit` matches `^[0-9a-f]{40}$`; `len(runs) == evalRuns`; in each run, `recallTrain` and `recallHoldout` are within 0 and 1, `noise`, `duplicates`, `blocking` and `notes` are not negative, and `tokens` and `dispatches` are at least 1. Each message names the side and the key. With any shape fault, return here: nothing is compared.
  2. Hashes: when either differs from the arguments, the one message in Interfaces.
  3. `recallHoldout`: fault when after's lower is below before's lower minus `recallTolerance`.
  4. `noise`: fault when after's higher is above before's higher plus `noiseTolerance`.
  5. `tokens`: fault when `afterHigher*100 > beforeHigher*(100+tokenTolerancePercent)`.
  6. `duplicates`: fault when after's mean is above before's mean plus `duplicateTolerance`.

  Each comparison's message names the key and both figures.

- [ ] **Step 5: Run the two green subtests.** `go test ./plugins/standard -run 'TestPanelEvalResult/(sweep_section|gate)' -count=1`. Expected: PASS.

- [ ] **Step 6: Run the third and read the hashes.** `go test ./plugins/standard -run 'TestPanelEvalResult/committed_result' -count=1`. Expected: FAIL, `result.json: no such file or directory`, with `hashes: want {"contract":"306b16bf85b9e6cc24b93b36eb2a143e6ea015fe11e5e9c447b2b31e441390b3","sweep":"e3eaae5f1cfd4f44293295634702b2b9b23fc08570f22174b02a7c54bef5c18e"}`. Those are the hashes of the text at 34d7ef2; `sha256sum plugins/standard/skills/system-design/lenses/_challenge.md` gives the first. This one failure stands until Task 4 (ruling 20).

- [ ] **Step 7: Run the rest.** `go test ./plugins/standard -count=1 2>&1 | grep -E '^(--- FAIL|ok|FAIL)'`. Expected: the only `--- FAIL` lines are `TestPanelEvalResult` and `TestPanelEvalResult/committed_result`. `go vet ./plugins/standard && gofmt -l plugins/standard` prints nothing.

- [ ] **Step 8: Commit.**

```bash
git add plugins/standard/standard_test.go
git commit -m "test: the panel eval's gate and TestPanelEvalResult" -m "Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm"
```

### Task 3: The skill, the eval's CLAUDE.md, the ignore line and the eval line

**Files:**
- Create: `.claude/skills/panel-eval/SKILL.md`
- Create: `testdata/panel-eval/CLAUDE.md`
- Modify: `.gitignore` (one line added at the end)
- Modify: `plugins/CLAUDE.md` (one line added at the end)

**Interfaces:**
- Consumes: the test names and the hash message of Task 2; the case shape of Task 1.
- Produces: the skill Task 4 follows, and `partial.json`'s shape.

- [ ] **Step 1: Create `.claude/skills/panel-eval/SKILL.md`** with exactly these 26 lines, the design's whole text:

````
---
name: panel-eval
description: Use before opening a PR that changes `_challenge.md` or the system-design skill's Sweep section, and optionally for a change to one lens, to score the panel's sweep before and after on recorded designs.
---

## Run
- Cases: `testdata/panel-eval/cases/*.json`. Result: `testdata/panel-eval/result.json`.
- `after`: the branch's `plugins/standard/`. `before`: origin/main's, in a worktree in your scratch directory.
- When `result.json`'s hashes equal origin/main's contract and Sweep section, reuse its `after` runs as `before`; otherwise run `before` too.
- Before starting, state the dispatches and the token estimate. Before each case's batch, stop when the tokens so far plus that batch's estimate pass 30,000,000.
- Score case by case, keeping each finished case's scores in `testdata/panel-eval/partial.json` (git-ignored), keyed by the two hashes, each side's commit and a sha256 over the files under `cases/` in name order, bytes as on disk. An invocation stopped by the usage limit, the ceiling or a failed fetch resumes at the next unfinished case. Write `result.json` only when every case has finished.
- Per case, add a worktree of its `commit` in your scratch directory; a commit that cannot be fetched stops the invocation. Remove each worktree after.
- Per case and copy, twice: dispatch that copy's Sweep for the case's `lenses`, on the case's design in its worktree, with `Revision: 1. Round: 1. Changed: all.`
- Never answer, revise or record.

## Score, per run
- Recall: a known point is caught when any returned challenge names its defect; recall is caught over known, for holdout and train cases separately.
- Noise: returned challenges, of any severity, per lens dispatch on healthy cases.
- Duplicates: returned challenges that repeat another lens's challenge on the same defect in the same case.
- Tokens: the Agent tool's reported total.
- Count `blocking` and `note` challenges; report them, never compare them.
- Holdout cases: read only their scores; never change a lens from their challenges.

## Record
- Overwrite `result.json`, with the hashes that `go test ./plugins/standard -run TestPanelEvalResult` prints when they differ, and commit it in the PR.
- Put the before and after table in the PR description.
````

- [ ] **Step 2: Check it against the design.** `diff <(sed -n '196,221p' docs/superpowers/specs/2026-12-15-review-panel-design.md) .claude/skills/panel-eval/SKILL.md`. Expected: no output.

- [ ] **Step 3: Create `testdata/panel-eval/CLAUDE.md`** with exactly this text:

````
# testdata/panel-eval/ — the panel eval's cases and result

- The project skill `.claude/skills/panel-eval/SKILL.md` runs the eval. `TestPanelEvalCases` and `TestPanelEvalResult` in `plugins/standard/standard_test.go` hold these files. Design: docs/superpowers/specs/2026-12-15-review-panel-design.md, "Panel eval".
- These files sit at the repo root, outside the plugin, so they do not ship: the cases are this repository's history.

## Cases

- A case, `cases/<id>.json`: `{"id":"<id>","design":"<path under docs/superpowers/specs/>","commit":"<40-hex>","lenses":["<role id>"],"split":"train"|"holdout","known":[{"point":"<≤200 chars>","ids":["<id>"]}]}`. The file is named after its `id`. A healthy case has `"known":[]`.
- `commit`: the newest commit whose record holds `Round <r-1>:` and not `Round <r>:` (no round at all when r is 1). Find it with `git log --all` after `git fetch origin '+refs/pull/*/head:refs/remotes/pr/*'`. The test does not resolve commits: CI checks out one.
- `lenses`: the role ids of that round's lenses, read from the prefixes of its challenges.
- Every case runs as revision 1, round 1, with `Changed: all`, so before and after read alike.
- Known points are challenges closed `revised` or `owner` that meet the contract's blocking line. Same-round repeats count as one point.
- Each split keeps a healthy case and a known case, and the holdout keeps at least 8 known points: the recall tolerance is one point of 8.
- Holdout cases: read only their scores; never change a lens from their challenges.

## Result

- `result.json`: `{"hashes":{"contract":"<sha256 of _challenge.md>","sweep":"<sha256 of SKILL.md's Sweep section>"},"before":{"commit":"<40-hex>","runs":[<run>,<run>]},"after":{"commit":"<40-hex>","runs":[<run>,<run>]}}`.
- A run is one pass of every case: `{"recallTrain":<0-1>,"recallHoldout":<0-1>,"noise":<number>,"duplicates":<int>,"tokens":<int>,"dispatches":<int>,"blocking":<int>,"notes":<int>}`.
- A run's totals, from its cases: each recall is caught points over known points, summed over that split's cases; `noise` is the challenges returned on healthy cases over the lens dispatches on healthy cases; the other five are sums over every case.
- `dispatches` counts every Agent call, a lens dispatched again included. Under a contract with no `severity`, every challenge counts as `blocking`.
- The result holds scores, never challenge text.
- Hashes are SHA-256 over bytes as on disk: the whole of `plugins/standard/skills/system-design/lenses/_challenge.md`; for the Sweep section, the lines of `plugins/standard/skills/system-design/SKILL.md` from the `## Sweep` line up to but excluding the next line starting `## `, each with its newline.
- `go test ./plugins/standard -run TestPanelEvalResult` prints the expected hashes when they differ or when there is no result.
- The gate fails on a hash that differs, or when, beyond its tolerance: after's lower `recallHoldout` is below before's lower one (0.125); after's higher `noise` is above before's higher one (0.5); after's higher `tokens` is above before's higher one (10%); after's mean `duplicates` is above before's mean (7). A value at its tolerance passes.
- The test also refuses a result with an unknown key, a commit that is not 40 lower-case hex digits, a side without exactly two runs, or a run with `tokens` or `dispatches` below 1.
- A failing gate means revise the change; there is no re-run to pass.

## partial.json

- `partial.json` is git-ignored and holds an unfinished invocation: `{"key":{"contract":"<sha256>","sweep":"<sha256>","before":"<40-hex>","after":"<40-hex>","cases":"<sha256>"},"cases":{"<id>":{"before":[<score>,<score>],"after":[<score>,<score>]}}}`.
- A score is one case in one run: `{"caught":<int>,"known":<int>,"challenges":<int>,"duplicates":<int>,"tokens":<int>,"dispatches":<int>,"blocking":<int>,"notes":<int>}`.
- `key.cases`: a sha256 over the files under `cases/` in name order, bytes as on disk: `LC_ALL=C; cat testdata/panel-eval/cases/*.json | sha256sum`.
- A key that differs in any part, as after a case edit, discards the file.
- A case has finished when every side being run is present. When `before` reuses the committed result's `after` runs, `before` is not run: write no `before` scores.

## When to rerun

- A PR that changes `_challenge.md` or the system-design skill's Sweep section commits a new `result.json` from the skill; a change to one lens may.
- Changes to Answer, Re-check and Quorum are checked by the next design's record, not here.
- A changed, added or removed case needs a new `result.json` from a full invocation.
````

- [ ] **Step 4: Add the ignore line.** Append to `.gitignore` as its last line: `testdata/panel-eval/partial.json`. Check: `touch testdata/panel-eval/partial.json && git status --short testdata/ && rm testdata/panel-eval/partial.json`. Expected: `partial.json` is not listed.

- [ ] **Step 5: Add the eval line.** Append to `plugins/CLAUDE.md` as its last line, verbatim:

```
- A PR that changes `_challenge.md` or the system-design skill's Sweep section commits a new `testdata/panel-eval/result.json` from the project skill `panel-eval`; a change to one lens may.
```

- [ ] **Step 6: Check nothing else moved.** `git status --short`. Expected: exactly `?? .claude/`, `?? testdata/panel-eval/CLAUDE.md`, ` M .gitignore`, ` M plugins/CLAUDE.md`. `go test ./plugins/standard -count=1 2>&1 | grep -E '^--- FAIL'`. Expected: the same two lines as Task 2, Step 7.

- [ ] **Step 7: Commit.**

```bash
git add .claude/skills/panel-eval/SKILL.md testdata/panel-eval/CLAUDE.md .gitignore plugins/CLAUDE.md
git commit -m "docs: the panel-eval skill, its data's CLAUDE.md and the eval line" -m "Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm"
```

### Task 4: E0, the first `result.json` (controlling session)

**Files:**
- Create: `testdata/panel-eval/result.json`
- Local only, never committed: `testdata/panel-eval/partial.json`

**Interfaces:**
- Consumes: the skill and `partial.json`'s shape (Task 3), the six cases (Task 1), the hash message (Task 2).
- Produces: `result.json` in the design's schema, with `before` equal to `after`; the E0 table and spread for the PR description.

Follow `.claude/skills/panel-eval/SKILL.md` with the rulings above. E0 in figures:

| | |
|---|---|
| Who | the controlling session; lens subagents through the Agent tool |
| Copy run | one: the branch's `plugins/standard/`, which is main's (ruling 3) |
| Runs | 2 |
| Lens dispatches | 76 (38 a run), plus any lens dispatched again |
| Estimate | 11,745,292 tokens (5,872,646 a run), under the 30,000,000 ceiling |
| Estimate per case, both runs | release-tags-r1 2.10 M; connector-r2 2.16 M; plan-files-r1 1.45 M; release-tags-r2 2.21 M; design-shapes-q 1.52 M; connector-q7 2.29 M |
| Pass rule | rulings 5 and 6 |

- [ ] **Step 1: Check the ground.**
  - `git fetch origin main '+refs/pull/*/head:refs/remotes/pr/*'`. A failed fetch stops here.
  - `git diff --quiet origin/main -- plugins/standard/skills/system-design && echo same`. Expected: `same`. If main's text has moved, rebase the branch onto origin/main first.
  - `git rev-parse origin/main`: the `commit` for both sides.
  - `go test ./plugins/standard -run 'TestPanelEvalResult/committed_result' -count=1`: take both hashes from its `hashes: want` line.
  - No PR is waiting on a patrol review (design, "Failure and rollback": the eval shares the five-hour usage limit).

- [ ] **Step 2: State the cost.** Before the first dispatch, say in the session: 76 lens dispatches, an estimate of 11.7 M tokens, a ceiling of 30 M.

- [ ] **Step 3: Start or resume `partial.json`.** Its key is the two hashes, `origin/main`'s commit as both `before` and `after`, and the cases' sha256 (the command is in `testdata/panel-eval/CLAUDE.md`). A file whose key matches is resumed at its next unfinished case; one whose key differs is discarded.

- [ ] **Step 4: Run each case, in the design's table order.** Before a case's batch, stop if the tokens so far plus that case's estimate pass 30,000,000. Then, for case `<id>`:
  1. `git worktree add --detach <scratch>/panel-eval/<id> <commit>`, in the session's scratch directory.
  2. Twice, once per run: dispatch one Agent tool subagent per role id in the case's `lenses`, all in one message, each on the model main's Sweep section names for that lens, with the prompt `Sweep. Revision: 1. Round: 1. Lens: /home/user/sga-panel-eval/plugins/standard/skills/system-design/lenses/<role id>.md. Contract: /home/user/sga-panel-eval/plugins/standard/skills/system-design/lenses/_challenge.md. Design: <scratch>/panel-eval/<id>/<design>. Changed: all. Next id: <PREFIX>-1. Return only the JSON object.` `<PREFIX>` is on line 2 of the lens file.
  3. Apply Sweep's two return rules as main states them, bounded by ruling 7.
  4. Score each run by the skill's "Score, per run", into one score per run: `caught` of `known` points; `challenges` returned; `duplicates`; `tokens` as the Agent tool reports them, summed; `dispatches`; `blocking` equal to `challenges` and `notes` 0 (ruling 4).
  5. Write the two scores under the case's `after` in `partial.json`, and copy them to its `before`.
  6. `git worktree remove <scratch>/panel-eval/<id>`.
  7. Never answer, revise or record a challenge, and change no lens from what a holdout case returned.

  An invocation stopped by the usage limit, the ceiling or a failed fetch is taken up again from Step 3 in a later turn.

- [ ] **Step 5: Write `result.json`,** only when all six cases have finished. Sum each run's totals as `testdata/panel-eval/CLAUDE.md` states: `recallTrain` over 9 known points, `recallHoldout` over 8, `noise` over the 12 healthy-case dispatches plus any repeats. `before` and `after` are the same two runs and the same commit. Two-space indent, one trailing newline.

- [ ] **Step 6: Run the gate.** `go test ./plugins/standard -count=1`. Expected: PASS, with no `--- FAIL` line: the red window of ruling 20 closes here.

- [ ] **Step 7: Note the spread.** For each gated key, the difference between the two runs beside its tolerance: `recallHoldout` against 0.125, `noise` against 0.5, `tokens` against 10% of the higher run, `duplicates` against 1 (the tolerance when E0 ran; revision 10 makes it 7). Keep the table for Task 5. A spread wider than its tolerance is one more line there (ruling 6); it changes nothing in this step.

- [ ] **Step 8: Commit.**

```bash
git status --short   # expect only: ?? testdata/panel-eval/result.json
git add testdata/panel-eval/result.json
git commit -m "test: E0, the panel eval's first result, two runs on main" -m "Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm"
```

### Task 5: Full verification, then the PR (controlling session)

**Files:**
- None changed.

**Interfaces:**
- Consumes: the branch as Tasks 1-4 left it; the E0 table and spread from Task 4.
- Produces: the PR.

- [ ] **Step 1: Build, vet, format.** `go build ./... && go vet ./... && gofmt -l .`. Expected: exit 0 and no output.

- [ ] **Step 2: Test.** `go test ./... -count=1` from the repo root. Expected: `ok` or `no test files` for every package; datastore tests self-skip.

- [ ] **Step 3: Validate the plugin.** `claude plugin validate . --strict` and `claude plugin validate plugins/standard --strict`. Expected: both report the manifest valid, exit 0. `git diff origin/main...HEAD -- plugins/standard/.claude-plugin/plugin.json` prints nothing: the version stays `0.4.0` (ruling 10).

- [ ] **Step 4: Check the file list.** `git diff --name-only origin/main...HEAD | sort`. Expected: exactly these 13 lines.

```
.claude/skills/panel-eval/SKILL.md
.gitignore
docs/superpowers/plans/2026-12-21-review-panel-s1.md
plugins/CLAUDE.md
plugins/standard/standard_test.go
testdata/panel-eval/CLAUDE.md
testdata/panel-eval/cases/connector-q7.json
testdata/panel-eval/cases/connector-r2.json
testdata/panel-eval/cases/design-shapes-q.json
testdata/panel-eval/cases/plan-files-r1.json
testdata/panel-eval/cases/release-tags-r1.json
testdata/panel-eval/cases/release-tags-r2.json
testdata/panel-eval/result.json
```

  `git diff --name-only origin/main...HEAD -- docs/superpowers/specs` prints nothing, and `git log origin/main..HEAD --format=%B | grep -c '^Claude-Session: '` equals the number of commits.

- [ ] **Step 5: Open the PR** with `gh api` REST. Title: `Review panel §1: the panel eval`. The description holds:
  - the `Design:` line from Global Constraints, the only line that starts `Design:`;
  - under "E0": the before and after table (the two runs, each key; before equals after), the dispatches and tokens spent against the estimate, and the spread table from Task 4, Step 7, with any spread wider than its tolerance stated in one line;
  - the sentence from the design: the numbers are Claude's record of the run, and the test cannot check that the run took place;
  - the results of Steps 1-3.

  No challenge text goes in the description.

- [ ] **Step 6: Before merging,** read this plan file against rules.md's plan lines and post what was checked as a PR comment (rules.md). No tag and no release step follow: the design's "Infrastructure and dependencies" says no module tag, and this part raises no plugin version.

---

## Self-review

- **Coverage.** Delivery §1: the skill (Task 3), `testdata/panel-eval/CLAUDE.md` (Task 3), the six cases (Task 1), E0's `result.json` (Task 4), `TestPanelEvalCases` (Task 1), `TestPanelEvalResult` against main's text (Tasks 2 and 4), plugins/CLAUDE.md's eval line (Task 3). The Fit row's `.gitignore` line (Task 3). S6: case shape, splits and the 8 holdout points (Task 1); the gate as a function, a row just inside and just outside each of the four tolerances, a hash mismatch, and the committed result as one more case (Task 2). E0 (Task 4). The failure rows for the ceiling, the usage limit and a failed fetch (Task 4, Steps 1, 3 and 4). E1 and every other test id belong to later parts.
- **Names.** `evalDir`, `repoRoot`, `specsDir`, `evalCase`, `evalPoint`, `decodeStrict`, `caseFaults` and `readCases` are defined in Task 1; `evalRun`, `evalSide`, `evalResult`, `sweepSection`, `evalHashes` and `evalGate` in Task 2. Task 2 uses `readCases` and `decodeStrict`; Task 4 uses the score shape of Task 3 and the `hashes: want` line of Task 2.
- **Not built here.** No script that runs the eval, no CI step that resolves case commits, no pin on the skill's text beyond Task 3's one diff, no score floor, no plugin text and no version: each is a decision of the design or a ruling above.
