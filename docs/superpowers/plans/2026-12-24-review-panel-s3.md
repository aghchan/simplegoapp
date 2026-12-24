# Review Panel §3: Code Review Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Claude runs `/code-review high` before it opens any code PR and reports the counts in a `Review:` line, steered by a standard block that the plugin holds and this repository's root `REVIEW.md` carries byte for byte.

**Architecture:**
- Everything is text and the tests that pin it: one line in `rules.md`, which the session-start hook sends to every session; the block, `plugins/standard/review/block.md`; and the root `REVIEW.md`, which `/code-review` reads. No production code changes.
- The design holds the whole text of all three. Tasks copy it from the design by line number and prove the copy with a command.
- Tasks 1-3 are text and tests. Task 4 is the verification, the first `/code-review high` under the new rule, and the PR.

**Tech Stack:** Markdown; Go standard-library tests in package `standard` (`plugins/standard`); vitest in `basetobase/`; `claude plugin validate --strict`; Claude Code's `/code-review` (v2.1.333 or later to follow `REVIEW.md`); `gh api` REST for the PR.

**Spec:** `docs/superpowers/specs/2026-12-15-review-panel-design.md` §3 (Delivery's "§3 Code review": the **Review block** of "Fit with existing features", S7 and S8). Read the design beside this plan. Where the two differ the design wins, unless the point is listed under "Plan rulings".

## Global Constraints

**Branch and PR**
- Work in the worktree `/home/user/sga-panel-s3`, on branch `claude/sleepy-babbage-yagb39-panel-s3`, cut from origin/main at 97ccd1d. This plan file is the branch's first commit and the PR's only plan file.
- One PR into main, titled `Review panel §3: code review`. Its description has exactly one line that starts `Design:`, and it is `Design: docs/superpowers/specs/2026-12-15-review-panel-design.md §3`. It has exactly one line that starts `Review:` (Task 4).
- No file under `docs/superpowers/specs/` changes, and no plan file already on main changes.
- The complete file list, 8 files:
  - This plan file
  - `REVIEW.md` (new, at the repository root), `plugins/standard/review/block.md` (new)
  - `plugins/standard/rules.md`, `plugins/standard/standard_test.go`, `plugins/standard/doc.go`, `plugins/standard/.claude-plugin/plugin.json`, `plugins/CLAUDE.md`
- Apply nothing from the design's other two Delivery parts, and none of its follow-ups. Nothing under `plugins/standard/skills/`, `testdata/`, `.basetobase/` or `basetobase/` changes.

**Commits**
- Every commit message ends with these two lines, in this order:
  - `Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>`
  - `Claude-Session: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm`
- Do not push before Task 4.

**Text**
- Copy the design's text with the step's command. Never retype it, and never reword it: a wording problem in it is a design revision.
- In the commands below, `$D` is `docs/superpowers/specs/2026-12-15-review-panel-design.md` and `$B` is `plugins/standard/review/block.md`. Set them first; run from the worktree root, in bash.
- `rules.md` stays within 40 lines, one rule per line, with no control character but the newline.

**Tests:** every test passes at the end of every task. New test code follows the surrounding file: `t.Errorf` with `%q` and no new import. `~/.claude/go-style-CLAUDE.md` owns Go style.

**Who runs which task:** Tasks 1-3 run task by task with a reviewer after each. The controlling session runs Task 4 itself.

## Plan rulings

Where the design leaves a choice open, or its text and the repo differ, this is the call.

1. **The coverage lines are part of §3.** Why: Delivery's §3 line does not list them, but the Fit table says `doc.go` and `plugins/CLAUDE.md` "name the new files", and §3 adds the two new files. Cost if wrong: two files more in the PR.
2. **`plugins/CLAUDE.md` changes in two places: line 13 (coverage) and line 5 (the plugin layout).** Line 13 also says the block and its copy change together. Why: line 5 lists every file of the plugin, and the design's rule that a block change edits both files has no other home an editor of the plugin reads. Cost if wrong: one path and one parenthesis.
3. **S7's first pin becomes ``run `/code-review high` on its branch``.** Why: S7's `/code-review high` is also inside its second pin, so it can never fail alone. The longer text contains it. Cost if wrong: a longer string to move when the line is reworded.
4. **S7's fifth pin becomes `secret, personal-data or caller-input kind is fixed before the PR opens`.** Why: PR #45's test note asks for it; S7's own `is fixed before the PR opens` stays green when a kind is dropped. Cost if wrong: as ruling 3.
5. **`TestReviewBlock` also pins the caller-input bullet, design line 253, as a whole line.** Why: PR #45's other test note; S8 compares the block with its copy, so deleting the bullet from both stays green. Cost if wrong: one string to move with a block change.
6. **`REVIEW.md` ends with the `## This repository` line and one newline, with no blank line between that heading and its line.** Why: the design gives blank lines everywhere else and none there, and the block's own headings have none. Cost if wrong: one blank line.
7. **S8 checks what the design says and no more: `REVIEW.md`'s title and its `## This repository` line are proved by Task 2's hash, not by a test.** Why: those lines belong to each repository, and a cloned app will change them. Cost if wrong: a later edit to them goes unnoticed by CI.
8. **The version becomes `0.6.0`, the next minor above main's `0.5.0`.** If main's version has moved by Task 4, take the next minor above it. `marketplace.json` holds no version and does not change; `versionFloor` stays. Cost if wrong: account sync pulls nothing until the next bump.
9. **This PR's own review is not steered by `REVIEW.md`, so the controlling session sorts its findings by the branch's `block.md`.** Why: the design says `REVIEW.md` is read from the default branch, and main has none yet. Cost if wrong: a finding counted under the other word.
10. **`<n>` and `<m>` count the findings the review reported, fixed ones included; `<m>` is 0 when it reported no nit.** The command is `/code-review high` with no other flag, even where the running version leaves nits out by default. Why: the rule asks for the review's counts and names the command. Cost if wrong: a count that needs one sentence of explanation.
11. **One review per PR. A fix made after it is read by the controlling session and re-verified, not reviewed again.** Why: the design's "Scaling" says one review per code PR. Cost if wrong: a fix that carries a new bug reaches the patrol unread by `/code-review`.
12. **A finding against text the design gives is not fixed here.** It is answered under `Review:`; if it is a real Important of the access-control, secret, personal-data or caller-input kind, stop and take it to the owner before opening the PR. Why: a code PR never changes the design's text. Cost if wrong: §3 waits for a design revision.
13. **This PR is not one of the "first five code PRs after §3 merges".** It needs no token figure; give one if the session reports it. Why: the design counts from the merge. Cost if wrong: one figure missing.
14. **Stale design references, none affecting an edit:** "Main is at ccd7623" (it is 97ccd1d, with §2 merged), and `doc.go:1-4` (the comment is lines 1-6). "After line 12" of `rules.md`, 20 lines becoming 21, and "The three golden flows" in CLAUDE.md all hold on main.

## Review Focus

Five ways this can go wrong with the design's own tests green. Each has its check in the task named.

1. **A finding kind is dropped from the block and its copy together.** Expected: a test fails. Test: Task 2's pin on design line 253, and Step 8's first edit.
2. **`caller-input` is dropped from the `rules.md` line, so an injection hole may be answered in a public description instead of fixed.** Expected: a test fails. Test: Task 1's fifth pin.
3. **`block.md` is edited and `REVIEW.md` is not.** Expected: a test fails. Test: Task 2, Step 8's second edit.
4. **The new `rules.md` line breaks the hook's JSON or the plan-form text beside it.** Expected: both still hold. Test: `TestSessionStartEmitsRules` and `TestRulesHaveNoControlCharacters` (Task 1, Step 5), and `basetobase/forwarder/test/plan-rules.test.ts` (Task 4, Step 2).
5. **The PR that adds the rule breaks it: no `Review:` line, or an answer that quotes a secret or describes an open hole.** Expected: one `Review:` line, answers by file:line and kind only. Check: Task 4, Steps 5-7.

---

### Task 1: The code-review rule (S7)

**Files:**
- Modify: `plugins/standard/rules.md` (one line after line 12)
- Test: `plugins/standard/standard_test.go` (`TestRulesStateTheStandard`)

**Interfaces:**
- Consumes: nothing.
- Produces: the `Review:` line's form, which Task 4 writes in the PR description.

- [ ] **Step 1: Write the failing test.** In `TestRulesStateTheStandard`, add to the end of the list, after `"Before merging a PR that adds or changes a file under",` (rulings 3 and 4):

```go
		// the code review before a PR opens, and the form of its `Review:` line
		"run `/code-review high` on its branch",
		"`Review: /code-review high, <n> Important, <m> Nit`",
		"`Review: not run: <reason>`",
		"by file:line and kind only, never quoting a secret, token or personal data value",
		"secret, personal-data or caller-input kind is fixed before the PR opens",
		"answered only with the file:line that disproves it",
```

- [ ] **Step 2: Run it.** `go test ./plugins/standard -run TestRulesStateTheStandard -count=1`. Expected: FAIL with six `rules.md lacks` lines, one per new string.

- [ ] **Step 3: Add the line.** Design line 273 holds it between double backticks.

```bash
sed -n 273p $D | sed 's/^.* after line 12: ``//; s/``$//' > /tmp/s3-rule-line
sha256sum /tmp/s3-rule-line
sed -i '12r /tmp/s3-rule-line' plugins/standard/rules.md
```

  Expected: the hash starts `45d13d990902302d`. If it does not, do not run the last command.

- [ ] **Step 4: Check it.**

```bash
git diff --numstat -- plugins/standard/rules.md
sed -n 12p plugins/standard/rules.md | cut -c1-19
sed -n 13p plugins/standard/rules.md | cmp - /tmp/s3-rule-line && echo same
wc -l < plugins/standard/rules.md
rm /tmp/s3-rule-line
```

  Expected: `1	0	plugins/standard/rules.md`; `Open a code PR with`; `same`; `21`.

- [ ] **Step 5: Run the package.** `go test ./plugins/standard -count=1`. Expected: PASS.

- [ ] **Step 6: Commit** the two files: `feat: /code-review high before every code PR`.

### Task 2: The review block and `REVIEW.md` (S8)

**Files:**
- Create: `plugins/standard/review/block.md`, `REVIEW.md` (repository root)
- Test: `plugins/standard/standard_test.go` (new `TestReviewBlock`, between `TestRulesHaveNoControlCharacters` and `TestTemplateSections`)

**Interfaces:**
- Consumes: nothing.
- Produces: the two files Task 3's coverage lines name; the block Task 4 sorts findings by.

- [ ] **Step 1: Write the failing test.** Add to the first group of the `const` block, after `versionFloor`:

```go
	blockPath     = "review/block.md"
	reviewPath    = "../../REVIEW.md"
```

  Add the test, with `DESIGN_LINE_253` as written here:

```go
func TestReviewBlock(t *testing.T) {
	data, err := os.ReadFile(blockPath)
	if err != nil {
		t.Fatal(err)
	}
	block := string(data)

	if want := "<!-- standard:review-block v1"; !strings.HasPrefix(block, want) {
		t.Errorf("%s does not start %q", blockPath, want)
	}
	if want := "<!-- /standard:review-block -->\n"; !strings.HasSuffix(block, want) {
		t.Errorf("%s does not end %q", blockPath, want)
	}
	// deleted from the block and its copy alike, this line would leave them equal
	if want := "\nDESIGN_LINE_253\n"; !strings.Contains(block, want) {
		t.Errorf("%s lacks the line %q", blockPath, want)
	}

	review, err := os.ReadFile(reviewPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(review), block) {
		t.Errorf("%s does not hold %s byte for byte", reviewPath, blockPath)
	}
}
```

  Then put the design's line in:

```bash
sed -i "s|DESIGN_LINE_253|$(sed -n 253p $D)|" plugins/standard/standard_test.go
grep -cF -- "\"\\n$(sed -n 253p $D)\\n\"" plugins/standard/standard_test.go
gofmt -l plugins/standard
```

  Expected: `1`, and nothing from `gofmt`.

- [ ] **Step 2: Run it.** `go test ./plugins/standard -run TestReviewBlock -count=1`. Expected: FAIL, `open review/block.md: no such file or directory`.

- [ ] **Step 3: Create the block** from design lines 248-270, the lines between the fences.

```bash
mkdir -p plugins/standard/review
sed -n 248,270p $D > $B
diff <(sed -n 248,270p $D) $B && echo same
wc -l < $B; sha256sum $B
```

  Expected: `same`; `23`; a hash that starts `b606a6a413bb2270`.

- [ ] **Step 4: Run it again.** Same command as Step 2. Expected: FAIL, now `open ../../REVIEW.md: no such file or directory`.

- [ ] **Step 5: Create `REVIEW.md`** as design line 272 states; its last line comes from that design line (ruling 6).

```bash
{ printf '# Review instructions\n\n'; cat $B; printf '\n## This repository\n'
  sed -n 272p $D | grep -o -- '- A public API route.*three golden flows")\.'; } > REVIEW.md
diff REVIEW.md $B
wc -l < REVIEW.md; sha256sum REVIEW.md
```

  Expected: `diff` prints two hunks and no other: `1,2d0` (the title and a blank line) and `26,28d23` (a blank line, `## This repository` and its one line); `28`; a hash that starts `9a3aec1902d96004`.

- [ ] **Step 6: Run the package.** `go test ./plugins/standard -count=1`. Expected: PASS.

- [ ] **Step 7: Commit** the three files: `feat: the standard review block and this repository's REVIEW.md`.

- [ ] **Step 8: Show the test can fail.** Make each edit alone, run `go test ./plugins/standard -run TestReviewBlock -count=1`, and undo it with `git checkout -- REVIEW.md $B`:
  - `sed -i '/^- Input a caller controls/d' REVIEW.md $B`. Expected: FAIL, `review/block.md lacks the line`, and nothing about byte for byte.
  - `sed -i 's/at most three Nits/at most four Nits/' $B`. Expected: FAIL, `../../REVIEW.md does not hold review/block.md byte for byte`.

  Afterwards `git status --short` is empty. Nothing to commit.

### Task 3: The coverage lines and the version

**Files:**
- Modify: `plugins/standard/doc.go` (lines 1-6), `plugins/CLAUDE.md` (lines 5 and 13), `plugins/standard/.claude-plugin/plugin.json` (line 3)

**Interfaces:**
- Consumes: the file names of Task 2.
- Produces: the finished text of the branch.

No test reads these lines, so there is no red step.

- [ ] **Step 1: Rewrite `doc.go`'s comment.** The `package standard` line stays.

```go
// Package standard holds the tests for the standard plugin: its session-start hook, rules.md, the
// code review block (review/block.md) and its copy in REVIEW.md at the repo root, the design
// template's headings, shapes, rules and record endings, the lenses' heads and the one owner of each
// heading, the challenge contract, the pre-check's checklist (precheck.md) against its fixtures in
// testdata/precheck at the repo root, the panel eval's cases and result in testdata/panel-eval at the
// repo root, and the skill's paths and pinned lines; rules.md's plan form is held with
// basetobase/forwarder/src/plan-rules.ts by basetobase/forwarder/test/plan-rules.test.ts.
```

- [ ] **Step 2: Edit `plugins/CLAUDE.md`** (ruling 2).
  - Line 5: ``` `rules.md`, `skills/<name>/SKILL.md`. ``` becomes ``` `rules.md`, `review/block.md`, `skills/<name>/SKILL.md`. ```
  - Line 13: ``covers the hook, `rules.md`, the template's`` becomes ``covers the hook, `rules.md`, `review/block.md` and its byte-for-byte copy in the root `REVIEW.md` (change them together), the template's``.

- [ ] **Step 3: Set the version** to `"0.6.0"` (ruling 8).

- [ ] **Step 4: Check.**
  - `git diff --numstat`. Expected, added/removed: `plugins/CLAUDE.md` 2/2, `plugin.json` 1/1, `doc.go` 6/5.
  - `go vet ./plugins/standard && gofmt -l plugins/standard` prints nothing; `go test ./plugins/standard -count=1` passes.
  - `claude plugin validate . --strict` and `claude plugin validate plugins/standard --strict` each end `Validation passed`. Their notes on a README install line, a LICENSE and an icon are on main too and do not change the verdict.

- [ ] **Step 5: Commit** the three files: `docs: standard 0.6.0, and the coverage lines name the review block`.

### Task 4: Verification, the code review, then the PR (controlling session)

**Files:** none changed, unless main's plugin version has moved (ruling 8) or the review finds something to fix.

**Interfaces:**
- Consumes: the branch as Tasks 1-3 left it; `rules.md`'s new line 13; `block.md`.
- Produces: the PR.

- [ ] **Step 1: Go.** `git fetch origin main`; if main has moved, merge it first. `go build ./... && go vet ./... && gofmt -l .` exits 0 with no output. `go test ./... -count=1`: `ok` or `no test files` for every package; datastore tests self-skip.

- [ ] **Step 2: basetobase.** `(cd basetobase && npm ci && npm run typecheck && npm test)`. Expected: PASS, 46 files and 2299 tests on 97ccd1d (basetobase-ci runs these, because `rules.md` changes).

- [ ] **Step 3: The plugin.** `claude plugin validate . --strict` and `claude plugin validate plugins/standard --strict` both pass. `git show origin/main:plugins/standard/.claude-plugin/plugin.json` still shows a version below ours.

- [ ] **Step 4: The file list.** `git status --short` prints nothing. `git diff --name-only origin/main...HEAD | sort`. Expected: exactly these 8 lines.

```
REVIEW.md
docs/superpowers/plans/2026-12-24-review-panel-s3.md
plugins/CLAUDE.md
plugins/standard/.claude-plugin/plugin.json
plugins/standard/doc.go
plugins/standard/review/block.md
plugins/standard/rules.md
plugins/standard/standard_test.go
```

  `git log --no-merges origin/main..HEAD --format=%B | grep -c '^Claude-Session: '` equals `git rev-list --no-merges --count origin/main..HEAD`.

- [ ] **Step 5: Run the review,** before the PR opens. `claude --version` is 2.1.333 or later. Run `/code-review high` on the branch, with no other flag.
  - Sort each finding as Important or Nit by `block.md` (ruling 9), and note the two counts as reported (ruling 10).
  - Check each Important against the code. Fix a real one, except in the design's own text (ruling 12), in a commit `fix: <what>` that stays within Step 4's file list. A real Important of the access-control, secret, personal-data or caller-input kind is always fixed before the PR opens.
  - After any fix, read its diff and repeat Steps 1-4. Do not run the review again (ruling 11).

- [ ] **Step 6: Write the `Review:` line,** in the form `rules.md` line 13 gives, zeros included:
  - `Review: /code-review high, <n> Important, <m> Nit`, or
  - `Review: not run: <reason>` when the command is missing or fails. The PR still opens.

  Beneath it, one line per unfixed Important: its file:line and kind, and the file:line that disproves it when the code does. Never quote a secret, token or personal data value, and never describe an open hole.

- [ ] **Step 7: Open the PR.** Write the description to a file in your scratch directory. It holds:
  - the `Design:` line from Global Constraints;
  - the `Review:` line and its answers from Step 6;
  - what changes, in a line each for the rule, the block, `REVIEW.md`, the tests and the version;
  - that `REVIEW.md` is read from the default branch, so it steers reviews from the next PR on, and other accounts get the rule at their next plugin sync;
  - the results of Steps 1-3, and the rulings a reviewer may overrule: 1, 2, 3, 6, 9, 10 and 11.

```bash
grep -c '^Design:' <body file>; grep -c '^Review:' <body file>
git push -u origin claude/sleepy-babbage-yagb39-panel-s3
gh api repos/aghchan/simplegoapp/pulls -f title='Review panel §3: code review' \
  -f head=claude/sleepy-babbage-yagb39-panel-s3 -f base=main -F body=@<body file> --jq .html_url
```

  Expected: `1` and `1` before anything is pushed; then the PR's URL.

- [ ] **Step 8: Before merging,** read this plan file against `rules.md`'s plan lines (14-19 once Task 1 lands): line 1 and the `**Spec:**` line, one new `.md` file directly under `docs/superpowers/plans/` and under 1 MiB, no plan on main changed, no secret, token or personal data, no step outside §3. Do not merge on a breach. Post what was checked as a PR comment with `gh api repos/aghchan/simplegoapp/issues/<number>/comments -F body=@<comment file>`. No tag follows: the design's "Infrastructure and dependencies" says no module tag.

---

## Self-review

- **Coverage.** Delivery §3: the `rules.md` line and S7 (Task 1), `review/block.md`, the root `REVIEW.md` and S8 (Task 2), the minor bump and the Fit table's coverage lines (Task 3), both validate runs (Tasks 3 and 4). PR #45's two test notes: the caller-input bullet (Task 2, Step 1) and the `caller-input` kind in the rule (Task 1, Step 1). "Evidence after merge" belongs to later PRs.
- **Names.** The one new test is `TestReviewBlock`; the new constants are `blockPath` and `reviewPath`.
- **Checked by a trial run on 2026-12-24,** in a scratch clone since deleted: every command and expected output of Tasks 1-3, both of Task 2's failing edits, and Task 4's Steps 1-3. The review and the PR were not tried.
- **Not built here.** No refresh of the block in other repositories, no hook, no patrol change, no check that a PR carries a `Review:` line: each is a decision of the design.
