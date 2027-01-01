# Audit Changes: The Standard Plugin's Edits Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Three wording edits to files that Claude sessions read, and one plugin release, land word for word as the design gives them: the system-design skill sends only a `blocking` `unspecified` to the owner (E3), rules.md's one 90-word line about the code review becomes four lines that keep every rule (E4), the plugin house style allows a rule its reason (E5a), and the plugin goes from 0.8.0 to 0.8.1 (V). Tests AC2, AC3, AC4 and AC7 hold them.

**Architecture:**
- No Go product code changes. Every edit is to a Markdown file or `plugin.json` under `plugins/`, and each is held by a test in `plugins/standard/standard_test.go`, the Go package that `go test ./plugins/...` runs.
- `rules.md` is injected whole into every session by the plugin's session-start hook, so a word lost there is lost for every session. `SKILL.md` is read by the session that writes a design.
- Order: 1 the skill's line (E3, AC2); 2 rules.md's line (E4, AC3); 3 the house style and the release (E5a, AC7, V, AC4), then the whole run. The version goes last because it releases the other three.

**Tech Stack:** Go 1.25 (`testing`, `slices`, `strings`; no new import); Markdown; `@anthropic-ai/claude-code@2.1.311` for `plugin validate`; Node 24 and vitest for the `basetobase/` tests that read rules.md.

**Spec:** `docs/superpowers/specs/2027-01-01-audit-changes-design.md` §1

Read the design beside this plan. E, V and AC numbers are the design's rows under "What we're building" and its tests under "How we'll know it works". Where the two differ the design wins, unless the point is under "Plan rulings" or "Departures from the design".

## Global Constraints

**Scope**
- Delivery's §1 alone: rows E3, E4, E5a and V, tests AC2, AC3, AC4 and AC7. Not here: E1, E2, E5b, E6a, E6b, AC1 and AC8, which are §2's.
- The pull request changes exactly these files and this plan: `plugins/standard/skills/system-design/SKILL.md`, `plugins/standard/rules.md`, `plugins/CLAUDE.md`, `plugins/standard/.claude-plugin/plugin.json`, `plugins/standard/standard_test.go`.
- Nothing under `.basetobase/` or `basetobase/` changes: a pull request that touches either is not patrolled by Base to Base, and the patrol is the owner's merge gate for this part. If a test outside `plugins/` fails because of text this part changes, stop and report it to the coordinator; do not edit the file.
- No file under `docs/superpowers/specs/` changes. No plan already on `origin/main` changes. This file is this pull request's only plan.
- Work in `/home/user/sga-audit-s1` on `claude/sleepy-babbage-yagb39-audit-s1`. Tasks never push and open no pull request; the coordinator does.
- Out of scope, by the design's non-goals: `_challenge.md`, every lens, SKILL.md's Sweep section, `review/block.md`, `REVIEW.md`. No panel-eval run is owed, since E3 is in the skill's Answer section.

**The texts**
- Each new line is copied from this plan byte for byte. The design's table wraps some of them in double backticks; those marks are the table's and are not part of the line.
- SKILL.md's lines start `- `. rules.md's lines have no mark in front. No line is wrapped, and no line gains trailing space.
- Nothing else in a changed file moves: SKILL.md goes from 110 lines to 111, rules.md from 21 to 24, plugins/CLAUDE.md stays 19.

**Commits**
- One commit per task, with the message the task gives, ending in exactly these two lines:
  - `Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>`
  - `Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm`

**Code**
- Follow the test file as it stands: `t.Errorf` with the path and the missing text, `slices.Contains` over the file's lines for a whole line. `plugins/CLAUDE.md` binds the directory.
- This plan gives test names, assertions and exact strings, and no body that those determine.

**Tests**
- Never skip, disable or weaken a test. Every substring `TestRulesStateTheStandard` pins today stays in its list. See each new assertion fail before making the edit it holds.
- Throwaway copies live in a folder of your own from `mktemp -d` under `/tmp/claude-0/s/240283663892/scratchpad`. Other jobs share this machine (4 CPUs).
- Postgres 16 is on `localhost:5434` (user `postgres`, database `simplegoapp_test`); only Task 3's whole run needs it. If it is down: `su postgres -c "/usr/lib/postgresql/16/bin/pg_ctl -D /var/lib/postgresql/16/pg5434 -o '-p 5434' -l /var/lib/postgresql/16/pg5434.log start"`.

## Plan rulings

Choices the design leaves open. A reviewer may overrule each.

1. **AC7's test is `TestHouseStyleLine`,** and each test holds its lines inline, as the file's other tests do ("Left to the builder").
2. **AC2's two lines join the pinned list of `TestSkillReferences` right after the entry that starts ``Answer each `testNotes` line``,** the order they have in SKILL.md ("Left to the builder").
3. **AC3 also asserts that E4's four lines sit one after another, in the design's order.** The third line says "beneath that line", which means the `Review:` line of the second; apart or reordered, each would still pass a whole-line check and the third would point at nothing.
4. **The version is exactly `0.8.1`.** AC4 passes for any version above 0.8.0, and the design's review declined a test pinned to 0.8.1, so the number is checked by reading the diff (Task 3, Step 5; Review Focus 3).

## Review Focus

Ways this can be wrong with every test green.

1. **A word of rules.md's old line 13 lost or changed outside the pinned lines.** The four lines are pinned whole, so this shows only as a change elsewhere in the file: `git diff origin/main -- plugins/standard/rules.md` must show one line removed and four added, nothing more.
2. **SKILL.md's neighbours moved.** The `note` lines above E3 (today's lines 44 and 45) and the ``- `flaw` or `defend` `` line below it stay where they are; the diff shows one line removed and two added.
3. **The version is not `0.8.1`,** or `versionFloor` is not `"0.8.0"`.
4. **A file outside the five is in the diff,** above all one under `.basetobase/` or `basetobase/`, which would take the patrol off the pull request.
5. **A changed test that no longer holds what it held:** a substring dropped from `TestRulesStateTheStandard`'s list, or a pinned line dropped from `TestSkillReferences`.

---

### Task 1: Only a blocking `unspecified` goes to the owner (E3, AC2)

Design: row E3; "Why", E3; "Fit with existing features", the SKILL.md line; "Security", E3; the anti-goal "a `blocking` question settled without the owner".

**Files:** Modify `plugins/standard/standard_test.go` (`TestSkillReferences`), `plugins/standard/skills/system-design/SKILL.md` (line 47, under `## Answer`).

**Interfaces:** none new. The two lines, each a whole line of SKILL.md:

```text
- A `blocking` `unspecified`: never guess. Make it an owner question with your proposed answer and its reason.
- An `unspecified` `note`: settle it as a **(designer's call)** in "Decisions", or close it `noted: <reason>`.
```

They replace the one line ``- `unspecified`: never guess. Make it an owner question with your proposed answer and its reason.``

- [ ] **Step 1: Write the failing test** (AC2), in `TestSkillReferences`.
  - Add the two lines, without their leading `- `, to the list of texts that the test requires as whole lines (plan ruling 2).
  - After that loop, assert that no line of the skill starts with ``- `unspecified`: never guess``; the error says that the skill keeps the line that sends every `unspecified` to the owner.
- [ ] **Step 2: Run** `go test ./plugins/standard -run TestSkillReferences -count=1`. Expected: FAIL, with two "lacks the whole line" errors and the error of the old line.
- [ ] **Step 3: Edit SKILL.md.** Replace line 47 with the two lines. Nothing else changes: a note that the second line closes as a designer's call ends its record line `: revised Decisions`, the ending the skill already has.
- [ ] **Step 4: Run** `go test ./plugins/... -count=1 && gofmt -l plugins && wc -l plugins/standard/skills/system-design/SKILL.md`. Expected: `ok`, nothing from `gofmt`, 111 lines. `TestPanelEvalResult` passes unchanged, which shows the Sweep section's bytes did not move.
- [ ] **Step 5: Commit** `standard: only a blocking unspecified goes to the owner`.

---

### Task 2: rules.md's code-review line becomes four (E4, AC3)

Design: row E4 and the paragraph under the table; "Why", E4; "Fit with existing features", the rules.md line; "Security", last line; the anti-goal "a rule of rules.md:13 lost or changed in the split"; BLD-2; the test note on AC3.

**Files:** Modify `plugins/standard/standard_test.go` (`TestRulesStateTheStandard`), `plugins/standard/rules.md` (line 13).

**Interfaces:** none new. The four lines, each a whole line of rules.md, in this order, in place of line 13 (the line that starts `Before opening a code PR`):

```text
Before opening a code PR, run `/code-review high` on its branch, and fix or answer each Important finding.
Put `Review: /code-review high, <n> Important, <m> Nit` in the description, zeros included, or `Review: not run: <reason>` when it cannot run.
Answer each unfixed Important beneath that line by file:line and kind only, never quoting a secret, token or personal data value.
A real Important of the access-control, secret, personal-data or caller-input kind is fixed before the PR opens; one the code disproves is answered only with the file:line that disproves it.
```

Against the old line the split adds "and" before "fix" and "that line" after "beneath", drops the "and" before "put" and the "and" before "one the code disproves", and starts three sentences where a comma or a semicolon stood. Every other word is the old line's.

- [ ] **Step 1: Write the failing test** (AC3), in `TestRulesStateTheStandard`. The six substrings of the code review that the test pins today stay in its list.
  - Split rules.md into lines. Each of the four lines is a whole line of the file.
  - The four sit one after another in the order above (plan ruling 3): the index of the first is found, and the next three lines equal the second, third and fourth.
  - No line holds `fix or answer each Important finding, and put`; the error says that rules.md keeps the code review as one line.
- [ ] **Step 2: Run** `go test ./plugins/standard -run TestRulesStateTheStandard -count=1`. Expected: FAIL, four missing lines and the old line's error.
- [ ] **Step 3: Edit rules.md.** Replace line 13 with the four lines. The file still ends with one newline.
- [ ] **Step 4: Run** `go test ./plugins/... -count=1 && gofmt -l plugins && wc -l plugins/standard/rules.md && git diff --stat origin/main -- plugins/standard/rules.md`. Expected: `ok` (the hook tests read the new file, and `TestRulesHaveNoControlCharacters` passes), nothing from `gofmt`, 24 lines, and 4 insertions with 1 deletion.
- [ ] **Step 5: Run the tests outside `plugins/` that read rules.md** (AC6; `basetobase-ci.yml` runs on a change to this file). In a scratch copy, so that no `node_modules` lands in the worktree:

```bash
D=$(mktemp -d -p /tmp/claude-0/s/240283663892/scratchpad) && git archive HEAD | tar -x -C "$D"
cp plugins/standard/rules.md "$D/plugins/standard/rules.md"
(cd "$D/basetobase" && npm ci --no-audit --no-fund && npm run typecheck --if-present && npm test); rm -rf "$D"
```

  Expected: every suite passes; `forwarder/test/plan-rules.test.ts` reads only the `**Spec:**` forms and the plan header, which did not change. If `npm test` cannot build the dashboard here, run `npx vitest run` in its place and say so in the report. A failure that the new lines cause is reported to the coordinator, not fixed under `basetobase/`.
- [ ] **Step 6: Commit** `standard: the code-review rule is four lines`.

---

### Task 3: A rule may carry its reason, and version 0.8.1 (E5a, AC7, V, AC4)

Design: rows E5a and V; "Why", E5; "Fit with existing features", the lines on `plugins/CLAUDE.md` and `plugin.json`; "Decisions", the version and floor of row V; "Failure and rollback", the §1 line; the test notes on AC4 and on AC7.

**Files:** Modify `plugins/standard/standard_test.go` (a new test, and `versionFloor`), `plugins/CLAUDE.md` (line 8), `plugins/standard/.claude-plugin/plugin.json` (`version`).

**Interfaces**
- `func TestHouseStyleLine(t *testing.T)`, new, in `plugins/standard/standard_test.go`. It reads `plugins/CLAUDE.md` through the file's `fileLines(t, "plugins/CLAUDE.md")`.
- `versionFloor = "0.8.0"` (today `"0.7.0"`).
- `plugins/CLAUDE.md` line 8, whole, after the edit:

```text
- House style binds every agent-read file (`rules.md`, `SKILL.md`, `precheck.md`, the lenses, `_challenge.md`): one imperative rule per line, with its reason in a short clause where the rule would look arbitrary without it. No preamble, hedging or politeness.
```

  Against today's line: "one imperative rule per line. No preamble, rationale, hedging or politeness." becomes "one imperative rule per line, with its reason in a short clause where the rule would look arbitrary without it. No preamble, hedging or politeness."
- `plugin.json`: `"version": "0.8.1"` (today `"0.8.0"`). No other key changes.

- [ ] **Step 1: Write the failing tests.**
  - `TestHouseStyleLine` (AC7): `plugins/CLAUDE.md` holds the line above as a whole line, and no line of the file holds `rationale, hedging`.
  - AC4: `versionFloor` becomes `"0.8.0"`. `TestPrecheck` then requires the manifest's version to be above it.
- [ ] **Step 2: Run** `go test ./plugins/standard -run 'TestHouseStyleLine|TestPrecheck' -count=1`. Expected: both FAIL, `TestPrecheck` with `version "0.8.0" above "0.8.0" = false`.
- [ ] **Step 3: Edit `plugins/CLAUDE.md` line 8 and `plugin.json`'s version.**
- [ ] **Step 4: Run what CI runs.**

```bash
go build ./... && go vet ./... && gofmt -l . && go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...
make check-api && REQUIRE_POSTGRES=1 go test ./... -count=1
npx -y @anthropic-ai/claude-code@2.1.311 plugin validate . --strict
npx -y @anthropic-ai/claude-code@2.1.311 plugin validate plugins/standard --strict
```

  Expected: `gofmt` prints nothing; every package `ok` (AC5); each validate ends `Validation passed` (AC6; the first also prints a note about the README's install line, which is on main today and fails nothing). The tests look for Postgres on `localhost:5434` themselves; if it is down, start it as Global Constraints says, and never run without `REQUIRE_POSTGRES=1`. Name in the report any command that could not run, with the reason.
- [ ] **Step 5: Read the whole diff against the design's table.**

```bash
git diff --stat origin/main && git diff origin/main -- plugins ':!plugins/standard/standard_test.go'
```

  Expected: five files under `plugins/` and this plan, nothing under `.basetobase/`, `basetobase/` or `docs/superpowers/specs/`. SKILL.md: 1 line out, 2 in. rules.md: 1 out, 4 in. plugins/CLAUDE.md: 1 out, 1 in. plugin.json: `0.8.0` to `0.8.1`. Each added line equals its row of "What we're building" character for character.
- [ ] **Step 6: Commit** `standard: a rule may carry its reason; version 0.8.1`.
- [ ] **Step 7: Report** to the coordinator: the result of each command of Step 4 and of Task 2's Step 5, any that could not run, and these lines for the pull request's description: `Design: docs/superpowers/specs/2027-01-01-audit-changes-design.md §1`; that a revert of this part must also raise the plugin version above the reverted one (to `0.8.2`), since account sync pulls only new versions; and that no test runs a session against the new wording.

---

## Coverage

**The design's tests**

| Test | Task |
|---|---|
| AC2 | 1 |
| AC3 | 2 |
| AC4, AC7 | 3 |
| AC5 (`go test ./... -count=1`) | 3, Step 4; the plugin's package in every task |
| AC6 (`npm test` in `basetobase/`; `plugin validate --strict`, twice) | 2, Step 5; 3, Step 4 |
| AC1, AC8 | §2 |

**The design's rows**

| Row | Task |
|---|---|
| E3, and the `: revised Decisions` ending | 1 |
| E4, and the paragraph that lists its changed words | 2 |
| E5a | 3 |
| V: version `0.8.1`, floor `0.8.0` | 3 |
| E1, E2, E5b, E6a, E6b | §2 |

**Other lines of the design, for this part**

| Line | Where |
|---|---|
| Anti-goal: a `blocking` question settled without the owner | Task 1: the first line is pinned whole, and the skill's line "Answer every `blocking` challenge…" stays pinned |
| Anti-goal: a rule of rules.md:13 lost or changed | Task 2: four whole lines, the six old substrings kept; Review Focus 1 |
| rules.md's cap of 40 lines (24 after) | held by `TestRulesStateTheStandard` as it stands; Task 2, Step 4 |
| No panel-eval run owed | Task 1, Step 4 |
| Failure and rollback: a revert of §1 needs version 0.8.2; no test runs the revert (FUN-5) | Task 3, Step 7 |
| "It touches only `plugins/`, so Base to Base patrols it" | Global Constraints; Task 3, Step 5; Review Focus 4 |
| The description's `Design:` line | Task 3, Step 7; the coordinator opens the pull request |
| Left to the builder: AC7's test name, constants or a table, the order in the pinned list | plan rulings 1 and 2 |
| Left to the builder: which part opens first | the coordinator's; neither part depends on the other |

**The lines the design's review handed to the plans**

| Line | Where |
|---|---|
| BLD-2 | Task 2, Interfaces: the words the split adds and drops |
| Test note on AC3 (the old single line is gone) | Task 2, Step 1 |
| Test note on AC4 (exactly 0.8.1 is read in the diff) | plan ruling 4; Task 3, Step 5 |
| Test note for AC7 | Task 3, Step 1 |
| BLD-4 | Nothing to build. Decided at sign-off under the owner's delegation, recorded by the coordinator: the two risks "Security" accepts stand as designer's calls. The one in this part is that an `unspecified` a lens rated `note` can close `noted:` without being pointed out to the owner (SEC-3). |
| QLT-3 | §2: it is about the lines of `.basetobase/patrol/mainline.md` that AC1 pins. E4's lines are the design's, pinned whole by AC3, and are not split further here. |
| GOAL-9, SCL-3, FUN-7; the test notes on AC1 | §2 |

**Tried before this plan was written.** In a throwaway copy of `origin/main` (758c9cd) with the four rows applied and no test changed: `go test ./plugins/... -count=1` passed, both `plugin validate --strict` runs ended "Validation passed", `npm ci` in `basetobase/` installed, and `forwarder/test/plan-rules.test.ts` and `shared/test/config.test.ts` passed under vitest. SKILL.md had 111 lines and rules.md 24. No text that this part changes is quoted outside `plugins/` and `docs/` (searched for "never guess", "fix or answer each Important" and "rationale, hedging"; the last is also in `.basetobase/CLAUDE.md`, which is §2's row E5b and is not read by any test today). Not tried: the new assertions themselves, and `npm test` whole.

## Departures from the design

1. **AC3 asserts the order of E4's four lines as well as their presence** (plan ruling 3). The design's AC3 asks for the four as whole lines and for the old line's absence. Reason: the third line's "beneath that line" has a meaning only right under the second; the assertion adds to the test and takes nothing from it.

No row, string or file of the design is changed, and the design is not stale against main for this part: 758c9cd differs from be53c76, the commit its line numbers cite, by the design file alone.
