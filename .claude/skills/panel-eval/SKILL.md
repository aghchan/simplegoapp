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
