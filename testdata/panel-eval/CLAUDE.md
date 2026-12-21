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
- The gate fails on a hash that differs, or when, beyond its tolerance: after's lower `recallHoldout` is below before's lower one (0.125); after's higher `noise` is above before's higher one (0.5); after's higher `tokens` is above before's higher one (10%); after's mean `duplicates` is above before's mean (1). A value at its tolerance passes.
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
