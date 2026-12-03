# Release tags — Design

- Size: full
- Status: in review
- From: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

GitHub docs are cited as `gh-docs:<path>`: https://docs.github.com/en/<path>,
read 2026-12-03 from its source,
raw.githubusercontent.com/github/docs/main/content/<path>.md, because
docs.github.com is unreachable from this environment. REST facts about this
repo were read through `gh api` on 2026-12-03.

## What we're building

A `release` GitHub Actions workflow in this repo. It is started by hand
(`workflow_dispatch`) with a version, a commit and a dry-run flag. It checks
them (**release.sh**) and pushes an annotated semver tag on that commit. It
is for the Claude sessions that build the framework, which start it through
the REST API, and for the owner, who can also start it from the Actions tab.

## Why

**Problem.** Consumers take this module by semver tag. recruiter pins v0.3.1
(recruiter go.mod:6), and its flow's step 2 is
`git tag vX.Y.Z && git push origin vX.Y.Z` (recruiter CLAUDE.md:26-31).
Claude sessions cannot push tags because their git proxy refuses them
(owner, 2026-12-03). This clone holds a lightweight `v0.4.0` on b3b4b7a
that origin does not (`git show-ref` and `git ls-remote --tags origin`,
2026-12-03). So every release waits on the owner.

**Why now.** Three releases are queued: v0.4.0 at b3b4b7a, then v0.5.0 and
v0.6.0
(docs/superpowers/specs/2026-11-17-connector-and-sign-in-design.md:1121-1158).
thetraveler requires v0.6.0 (same design, :1158).

**Success.** R1–R17 pass in `ci`. After §1 merges, a Claude session tags
v0.4.0 at b3b4b7a through the workflow with no owner step (L2).

## Goals, non-goals, anti-goals

- Goals:
  1. A dispatch with `dry_run` false whose checks pass pushes an annotated
     tag on the commit. Done: R2, L2.
  2. Each failed check refuses with its message and creates no tag. Done:
     R3–R13, R16.
  3. A dry run runs every check and creates nothing. Done: R1, R14, L1.
  4. A Claude session can start a run and read its result through REST.
     Done: L1–L3.
  5. The procedure is written here, and recruiter's flow points at it.
     Done: §1, §2.
- Non-goals:
  - GitHub Releases, release notes and changelogs.
  - Pre-release versions (`-rc.1`).
  - v2 and above, which need a `/v2` module path (go.mod:1).
  - Tagging on merge.
  - A tag ruleset, which is a repository setting (an owner question below).
  - Bumping consumers automatically.
  - thetraveler's flow, since that repo has no commits yet (2026-12-03).
- Anti-goals:
  - a tag on a commit that is not on main, has no green `ci` run, or is out
    of order;
  - a tag moved or deleted;
  - a refused run, or a run whose push failed, that leaves a tag on origin;
  - a caller getting power over tags that write access does not already
    give (see "Security").

## Fit with existing features

| Thing | Change | Existing callers see |
|---|---|---|
| New `.github/workflows/release.yml` | **release.yml** below | Nothing: it runs only on dispatch. |
| New `internal/release/release.sh` | **release.sh** below | — |
| New `internal/release/doc.go`, `release_test.go` | **doc.go** and **release_test.go** below. | `ci`'s `go test ./... -count=1 -race` (ci.yml:21) runs them. |
| New `internal/release/CLAUDE.md` | **internal/release/CLAUDE.md** below. | — |
| `CLAUDE.md` | **CLAUDE.md "Releases"** below. | — |
| `ci.yml` | Unchanged. Its paths-ignore (ci.yml:5, :7) covers only Base to Base files, so it runs on the new files. **release.sh** reads its push runs. | Unchanged. |
| `basetobase-*.yml` | Unchanged. Their concurrency groups (basetobase-agent.yml:30, basetobase-ci.yml:20, basetobase-trail-names.yml:21) differ from `release`. | Unchanged. |
| Existing tags | Read, never changed. v0.1.0–v0.2.7 are lightweight. v0.3.0 and v0.3.1 are annotated by the owner. All are on main's history (`git cat-file`, `git merge-base --is-ancestor`, 2026-12-03). | Unchanged. |
| recruiter `CLAUDE.md:28` | Step 2 now points here (§2). | recruiter sessions dispatch the workflow instead of pushing a tag. |
| docs/superpowers/plans/2026-12-03-deploy-readiness.md:165 | Not edited. Its "tag the merge commit v0.4.0" step is done by dispatching the workflow. | — |

There is no duplication. No release tooling exists: no Makefile target
(Makefile:1-10) and no workflow that writes tags (.github/workflows/).

**release.yml** (in `.github/workflows/release.yml`)
- Is: the file below, in the style of basetobase-agent.yml:1-31.
  ```yaml
  # Tags a commit on main as a release of this Go module. Started by hand
  # (workflow_dispatch) from the Actions tab or the REST API. Procedure:
  # CLAUDE.md "Releases". Checks: internal/release/release.sh.
  name: release
  run-name: release ${{ inputs.version }} at ${{ inputs.commit }} · dry_run ${{ inputs.dry_run }}
  on:
    workflow_dispatch:
      inputs:
        version:
          description: Version to tag, vMAJOR.MINOR.PATCH
          required: true
          type: string
        commit:
          description: Full 40-character SHA of a commit on main
          required: true
          type: string
        dry_run:
          description: Run every check and tag nothing
          required: false
          default: true
          type: boolean
  permissions:
    contents: write
    actions: read
  concurrency:
    group: release
    cancel-in-progress: false
  jobs:
    release:
      runs-on: ubuntu-latest
      timeout-minutes: 5
      steps:
        - uses: actions/checkout@v6
          with:
            fetch-depth: 0
        - run: bash internal/release/release.sh
          env:
            VERSION: ${{ inputs.version }}
            COMMIT: ${{ inputs.commit }}
            DRY_RUN: ${{ inputs.dry_run }}
            GH_TOKEN: ${{ github.token }}
  ```
- Inputs: the dispatch's `ref` and three inputs, all checked by
  **release.sh**. The inputs reach the script only through `env`, never as
  `${{ }}` inside `run:`.
- Does: checks out main's full history, with the token persisted for
  `git push` as basetobase-trail-names.yml:38 and :74 rely on, then runs
  **release.sh**.
- Fails:
  - A failing script fails the run (L3).
  - A second dispatch while one run is pending cancels the pending run
    (see "Scaling") (L4).
- Bounds: 5 minutes for a checkout of a 1.14 MiB pack
  (`git count-objects -vH`, 2026-12-03), one REST read and one push.
- Applies: only to `workflow_dispatch`. The workflow must be on the default
  branch to be dispatched (gh-docs:actions/reference/workflows-and-actions/events-that-trigger-workflows#workflow_dispatch).
- Tests:
  - R15 pins the file.
  - L1 and L2 run it.
  - L3 shows a failing script failing the run.
  - L4 shows a pending run cancelled.

  The checkout, the run and the cancelling are GitHub's behaviour, which no
  committed test can run. So they have live checks.
- Sources: as cited.

**release.sh** (in `internal/release/release.sh`)
- Is: a bash script run with `set -euo pipefail`. It writes progress as
  `ok: <check>` lines. It ends in exactly one of these four outcomes:
  - Refusal: `::error title=release refused::<message>`, exit 1.
  - Push failure: `::error title=release failed::<message>`, exit 1.
  - Dry run: `::notice title=release dry run::would tag <version> at <commit>`,
    exit 0.
  - Release: `::notice title=released::tagged <version> at <commit>; next: go get github.com/aghchan/simplegoapp@<version> in each consumer`,
    exit 0.

  Every outcome line is also written to `$GITHUB_STEP_SUMMARY` as a list
  item. The dry-run and release summary lines also give the commit's
  subject in a code span. Annotations can be read through REST
  (`check-runs/<job id>/annotations`, read 2026-12-03 on a run of this
  repo).
- Inputs:
  - `VERSION`, `COMMIT` and `DRY_RUN`, from the workflow.
  - `GITHUB_REF`, `GITHUB_REPOSITORY`, `GITHUB_ACTOR`, `GITHUB_SERVER_URL`,
    `GITHUB_RUN_ID` and `GITHUB_STEP_SUMMARY`, set by the runner.
  - `GH_TOKEN`, for `gh`.

  `VERSION` and `COMMIT` are printed only after they pass their shape
  checks (steps 1–2). `GITHUB_REF` is printed as is, because it cannot carry
  a workflow command:
  - The runner sets it to the dispatched ref, which exists.
  - git refuses ref names that hold a colon, a space or a newline.
    `git check-ref-format` rejected `refs/heads/a:b`, `refs/heads/a b` and a
    name with a newline (git 2.43.0, run locally 2026-12-03).
- Does, in order, stopping at the first refusal:
  1. **Version shape.** `VERSION` must match
     `^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`. Otherwise:
     "version is not vMAJOR.MINOR.PATCH".
  2. **Commit shape.** `COMMIT` must match `^[0-9a-f]{40}$`. Otherwise:
     "commit is not a full 40-character lowercase SHA".
  3. **Branch.** `GITHUB_REF` must be `refs/heads/main`. Otherwise: "the
     release runs on main, not <GITHUB_REF>".
  4. **Fetch.** `git fetch --force origin
     '+refs/heads/main:refs/remotes/origin/main' '+refs/tags/*:refs/tags/*'`.
     If it fails: "could not fetch main and tags from origin".
  5. **Known commit.** If `git cat-file -e <commit>^{commit}` fails:
     "commit <commit> is not in this repository".
  6. **On main.** If `git merge-base --is-ancestor <commit> origin/main`
     fails: "commit <commit> is not on main's history".
  7. **New version.** If `refs/tags/<version>` exists: "<version> already
     exists at <its commit>".
  8. **Untagged commit.** If a `v*` tag already points at the commit:
     "commit <commit> already carries <tag>".
  9. **Successor.** The latest version is the highest tag of step 1's shape,
     compared by major, minor and patch. The version must be the next patch,
     minor or major of the latest. Otherwise: "<version> does not follow
     <latest>; the next version is <patch>, <minor> or <major>". With no
     such tag, steps 9 and 10 are skipped.
  10. **Newer commit.** If `git merge-base --is-ancestor <latest's commit>
      <commit>` fails: "commit <commit> is not newer than <latest>
      (<latest's commit>)".
  11. **ci green.** Read `gh api
      "repos/$GITHUB_REPOSITORY/actions/workflows/ci.yml/runs?head_sha=<commit>&event=push&per_page=100"`
      and take its newest run by `created_at`, with `jq`.
      - `gh` or `jq` fails: "could not read ci's runs for <commit>".
      - No run: "no ci push run on <commit>".
      - Status not `completed`: "ci on <commit> is <status>; dispatch again
        when it ends".
      - Conclusion not `success`: "ci on <commit> concluded <conclusion>:
        <html_url>".
  12. **Dry run.** If `DRY_RUN` is anything but the exact string `false`,
      print the dry-run outcome and exit 0.
  13. **Tag.** `git tag -a <version> <commit>` as
      `github-actions[bot] <41898282+github-actions[bot]@users.noreply.github.com>`,
      the identity at basetobase-trail-names.yml:68-69. The message is
      `<version>: <commit subject>`, a blank line, then
      `Released by <run URL>, dispatched by <GITHUB_ACTOR>.`
  14. **Push.** `git push origin refs/tags/<version>`, never with `--force`.
      If it fails: release failed, "push of <version> failed", with git's
      own error above it in the log.
  15. **Verify.** The peeled `^{}` line of
      `git ls-remote --tags origin refs/tags/<version>` must equal the
      commit. Otherwise: release failed, "origin's <version> does not
      point at <commit>". On success, print the release outcome.
- Fails: each refusal and failure above. Nothing is retried. Steps 1–12
  write nothing to origin.
- Bounds:
  - The shapes bound `VERSION` and `COMMIT`.
  - One REST read per run, against `GITHUB_TOKEN`'s 1,000 requests per hour
    per repository (gh-docs:rest/using-the-rest-api/rate-limits-for-the-rest-api).
  - `per_page=100` covers every push run of one commit, since main has 199
    commits in all (`git rev-list --count`, 2026-12-03).
- Applies: every run, dry or not.
- Tests:

  | Step | Test |
  |---|---|
  | 1 | R3 |
  | 2 | R4 |
  | 3 | R5 |
  | 4 | R16 |
  | 5 | R6 |
  | 6 | R7 |
  | 7 | R8 |
  | 8 | R9 |
  | 9 | R10 |
  | 10 | R11 |
  | 11 | R12 |
  | 12 | R1 and R14 |
  | 13 | R2 |
  | 14 | R2; its failure R13 |
  | 15 | R2; its failure R17 |

  The outcomes and their summary lines are tested by R1, R2 and every
  refusal test's assertions.
- Sources: the `ci` run list filters on `head_sha` and `event`. The REST
  description lists both parameters
  (https://raw.githubusercontent.com/github/rest-api-description/main/descriptions/api.github.com/api.github.com.json,
  read 2026-12-03). b3b4b7a's `ci` push run 47054290662 read back `success`
  through them.

**doc.go** (in `internal/release/doc.go`)
- Is: two lines of package comment and the clause, in the shape of
  plugins/standard/doc.go:1-3:
  ```go
  // Package release holds the tests for the release workflow:
  // internal/release/release.sh and .github/workflows/release.yml.
  package release
  ```
- Inputs: None, because it only declares the package.
- Does: makes `internal/release` a Go package, so `go test ./...`
  (ci.yml:21) runs **release_test.go**. A directory under `.github/` would
  be skipped, because the go tool ignores names that begin with "."
  (`go help packages`, go 1.25.0, read locally 2026-12-03).
- Fails: None, because it holds no code. A syntax error fails `ci`'s
  `go build ./...` (ci.yml:16).
- Bounds: None, because it is three lines.
- Applies: every `go test ./...`.
- Tests: R1–R17 appearing in the `go test` output (see "How we'll know it
  works").
- Sources: as cited.

**release_test.go** (in `internal/release/release_test.go`)
- Is: Go tests R1–R17 in package `release`. They use `os/exec`, as
  plugins/standard/standard_test.go:36-57 runs its hook, and
  `gopkg.in/yaml.v3` for R15.
- Inputs: the fixture, built afresh in `t.TempDir()` for each test.
  - A bare `origin` whose `main` holds commits A ← B ← C, with an annotated
    `v0.3.1` on A, and a branch commit S off B that is not on main.
  - A clone of it as the working directory.
  - A fake `gh` first on `PATH`. It prints the runs JSON from a file the
    test writes, or exits 1, and logs its arguments.
  - The runner's variables set, with `GITHUB_REF=refs/heads/main` and
    `GITHUB_STEP_SUMMARY` pointing at a temporary file.
  - Variants, each named by its test: no tags (R10), `v0.3.1` on B (R11),
    a rejecting `pre-receive` hook (R13), an unreachable origin (R16), and
    a `post-receive` hook that moves the tag (R17).
- Does: per test or table row:
  1. builds the fixture;
  2. runs `bash release.sh` once with the test's variables;
  3. asserts the exit code, the outcome line, the summary file and origin's
     tags (`git ls-remote --tags`).
- Fails: a test that runs release.sh skips, naming the tool, when `git`,
  `bash` or `jq` is missing. Any other failure fails `go test`.
- Bounds: no network, since origin is a local path and `gh` is a fake.
  Every file stays under `t.TempDir()`.
- Applies: `go test ./...`, in `ci` and locally.
- Tests: None, because it is the tests. A wrong fixture shows as an R test
  failing against the script.
- Sources: as cited.

**CLAUDE.md "Releases"** (in `CLAUDE.md`, after "Commands", CLAUDE.md:10-15)
- Is: the section below.
```
## Releases

Consumers (recruiter; thetraveler next) take this module by semver tag.
Release through the `release` workflow (.github/workflows/release.yml); its
checks are internal/release/release.sh.

1. Wait for `ci`'s push run on the commit to succeed.
2. Dry run: `gh api repos/aghchan/simplegoapp/actions/workflows/release.yml/dispatches
   -f ref=main -f 'inputs[version]=vX.Y.Z' -f 'inputs[commit]=<full SHA>'
   -F return_run_details=true`.
3. Poll `actions/runs/<workflow_run_id>` until `completed`, then read
   `check-runs/<job id>/annotations` (job ids from `actions/runs/<id>/jobs`):
   a `would tag` notice, or a `release refused` error naming the check.
4. Release: step 2 with `-f 'inputs[dry_run]=false'` added; its notice reads
   `tagged vX.Y.Z at <SHA>`.
5. Bump each consumer in the same session (recruiter CLAUDE.md, "Where code lives").

- One release at a time: dispatch the next after the last run has ended.
- Never move or delete a tag. A bad release is fixed by the next patch,
  carrying a `retract` directive for it.
```
- Inputs: the version and the full SHA the reader puts in place of `vX.Y.Z`
  and `<full SHA>`.
- Does: gives a session or the owner the order of a release: wait for
  `ci`, dry run, read the run, release, bump the consumers.
- Fails:
  - A command that does not work as written: L1 runs steps 2–3 and L2
    runs step 4, verbatim.
  - A reader who skips step 1 gets step 11's refusal (R12).
  - A reader who dispatches two releases at once loses the pending one
    (L4).
- Bounds: about 20 lines.
- Applies: every release once §1 has merged. The owner may also use the
  Actions tab's "Run workflow" with the same inputs.
- Tests: L1, L2 and L4. No committed test, because it is prose; R15 pins
  the workflow it names.
- Sources:
  - `return_run_details` returns `workflow_run_id`, `run_url` and
    `html_url` (the REST description above, read 2026-12-03).
  - `gh api` builds nested fields with `key[subkey]=value` (`gh api --help`,
    gh 2.89.0, read locally 2026-12-03).
  - GitHub's own example passes a boolean input as a string field,
    `-f tags=false`
    (gh-docs:actions/reference/workflows-and-actions/events-that-trigger-workflows#workflow_dispatch).
    That the REST call accepts the string `false` for `dry_run` is
    unverified until L2. If it did not, step 12 would make the run a dry
    run.
  - The runs, jobs and annotations paths were read through `gh api` on
    2026-12-03.
  - `retract`: https://go.dev/ref/mod#go-mod-file-retract (see "Failure and
    rollback").

**internal/release/CLAUDE.md** (in `internal/release/CLAUDE.md`)
- Is: five lines, in the style of .basetobase/CLAUDE.md:10:
  ```
  - Inputs reach release.sh through `env` only.
  - Print VERSION or COMMIT only after its shape check.
  - Each check has one message and one test in release_test.go.
  - Never add `--force` or a delete path to the push.
  - Change release.yml and R15 together.
  ```
- Inputs: None, because it is guidance for whoever edits the directory.
- Does: holds what an editor of the script needs, as CLAUDE.md:35-36 asks
  of every directory that embodies a pattern.
- Fails: None, because nothing runs it.
  - A breach of its first line fails R15, and a breach of its second
    fails R3.
  - A breach of its fourth is caught only in review, because step 7
    refuses an existing tag before any push.
- Bounds: five lines, one rule per line.
- Applies: any change under `internal/release/` or to `release.yml`.
- Tests: None committed, because it is prose. R3 and R15 pin the
  behaviours its first two lines protect.
- Sources: as cited.

## API contract

None, because no HTTP endpoint changes. The workflow's inputs are its
interface (**release.yml**).

## Data model and migrations

None, because no table changes. A tag is a git ref on origin.

## Scaling

- **Load.**
  - 12 tags were made from 2026-08-15 to 2026-08-18, then none until
    2026-12-03 (`git log` on the tags, 2026-12-03), and 3 releases are
    queued.
  - We plan for 10 runs a month: 3 releases, each with a dry run and a real
    run, plus up to 4 refused tries.
  - At 10x, 100 runs a month is one REST read each, far below the rate
    limit in **release.sh** Bounds.
- **Hot path.** None. One run costs one checkout, one REST GET and one push
  of a tag object.
- **Concurrency.**
  - **release.yml**'s `concurrency` lets one run hold the group. One more
    run waits as pending. A newer dispatch cancels the pending one and
    takes its place, and pending order is not guaranteed
    (gh-docs:actions/reference/workflows-and-actions/workflow-syntax#concurrency).
  - So the procedure is one release at a time. The successor check refuses
    an out-of-order run in any case.
- **Check-then-write.** Step 7 checks the tag, then step 14 pushes it. The
  push without `--force` is the guard: git refuses to replace a tag on the
  remote ("rejected … (already exists)", checked locally with git 2.43.0 on
  2026-12-03).
- **What breaks first.** A dispatch while one run holds the group and
  another is pending. The pending run is cancelled, which is visible as
  `cancelled`, and it makes no tag (L4).

## Infrastructure and dependencies

| Item | Version or source | Cost |
|---|---|---|
| GitHub Actions, `ubuntu-latest` | Already used by every workflow here (ci.yml:10) | $0: standard hosted runners are free in public repositories (gh-docs:billing/concepts/product-billing/github-actions). This repo is public (REST, 2026-12-03). |
| `actions/checkout` | `@v6`, as ci.yml:12 and basetobase-trail-names.yml:38 | $0 |
| `gh`, `jq`, `git`, `bash` | Preinstalled. `ubuntu-latest` is Ubuntu 26.04, whose image 20261122.9.1 lists Bash 5.3.9, Git 2.56.1, jq 1.8.1 and GitHub CLI 2.105.0 (https://github.com/actions/runner-images/blob/main/README.md and https://github.com/actions/runner-images/blob/main/images/ubuntu/Ubuntu2604-Readme.md, read 2026-12-03 from raw.githubusercontent.com). `gh` is already used at basetobase-trail-names.yml:83-86, and `jq` at basetobase-agent.yml:106. Locally, the tests skip as **release_test.go** says. | $0 |
| `gopkg.in/yaml.v3` | v3.0.1, already a dependency (go.mod:19), for R15 | $0 |
| `GITHUB_TOKEN` | Minted per job by GitHub, so there is no secret to hold or rotate (gh-docs:actions/concepts/security/github_token) | $0 |

There are no new config keys or secrets. Rollback is deleting the workflow
file, which costs nothing.

## Security

- **Callers.**
  - Anyone with write access to the repository can dispatch
    (gh-docs:actions/how-tos/manage-workflow-runs/manually-run-a-workflow).
    Today that is the owner and the tokens acting for him: the Claude
    sessions, whose token has repository permission `admin` (REST,
    2026-12-03), and Base to Base's Dispatch App.
  - Dispatch's code dispatches only `basetobase-agent.yml`
    (basetobase/dispatch/src/github/client.ts:156-159,
    basetobase/dispatch/src/run/do.ts:482, basetobase/wrangler.jsonc:47).
  - Base to Base's agent runs, which run pull request code, cannot
    dispatch. They get only `contents: read` and `id-token: write`
    (basetobase-agent.yml:25-27).
- **No new power.** A writer can already make tags. The owner pushes them,
  and a pushed branch can carry a workflow that requests `contents: write`,
  because permissions are taken from the workflow file
  (gh-docs:actions/reference/workflows-and-actions/workflow-syntax#permissions).
  The checks guard against mistakes, not against a hostile writer. Step 3
  stops a dispatch on a branch whose copy of the files differs.
- **Token.** `GITHUB_TOKEN` has only **release.yml**'s `permissions`: the
  first pushes the tag and the second reads `ci`'s runs. Every other
  permission is `none`, because unspecified permissions are set to none
  (gh-docs:actions/reference/workflows-and-actions/workflow-syntax#permissions).
  No secret is added.
- **Inputs at the edge.**
  - Inputs reach the script through `env`, so no input is spliced into
    shell.
  - `version` and `commit` are bounded by their shapes (steps 1–2), and
    `dry_run` is a boolean.
  - A refusal for a bad shape names the input but never its value, so no
    raw `version` or `commit` reaches the log or an annotation as a workflow
    command. `GITHUB_REF` is the one value printed unchecked, for the reason
    in **release.sh** Inputs. The commit subject goes only to the step
    summary and the tag message, never to an annotation.
- **Personal data.** Everything in the tag message (**release.sh** step
  13) is already public on this public repository. No token is printed:
  `gh` reads `GH_TOKEN` from the environment.
- **Rate limit.** None of ours. Dispatch needs write access, and GitHub's
  API limits apply.

## Failure and rollback

- **The dispatch is refused** by GitHub or a session's proxy. No run, no
  tag. That the proxy allows the POST is the owner's statement and is
  unverified here; L1 proves it. Fallback: the owner clicks "Run workflow"
  with the same inputs.
- **GitHub's API or `ci`'s state** is unreadable: step 11 refuses (fails
  closed).
- **The push fails** (network, permission, tag already there): step 14.
  Origin is unchanged, since a ref update is all or nothing, and the
  runner's local tag goes with the runner. That `GITHUB_TOKEN` may push a
  tag is unverified until L2. It pushes branches here already
  (basetobase-trail-names.yml:74; commit 3458730 is by
  `github-actions[bot]`).
- **Partial: the tag is pushed but step 15 fails.** The run reads `failure`
  with the tag on origin. A re-dispatch is refused by step 7, whose
  message names the commit the tag points at, so the caller sees whether
  it is the intended one.
- **A wrong tag.** A version is an immutable snapshot, and retracted
  versions stay on module proxies (https://go.dev/ref/mod#versions and
  #go-mod-file-retract, read 2026-12-03 from golang/website
  `_content/ref/mod.md`). That proxy.golang.org keeps every fetched version
  is the owner's premise; proxy.golang.org is unreachable here. So prevention
  is the checks (steps 1–11), the `dry_run` default, and an explicit SHA.
  The cure is the next patch with a `retract` directive. The workflow has
  no path that moves or deletes a tag.
- **A bad release of the workflow.** Revert §1. Tags already made stay
  valid, and the owner's hand flow still works.

## How we'll know it works

**Committed tests**, in `internal/release/release_test.go`, run by `ci`
(ci.yml:21).

The fixture and its variants are **release_test.go**'s Inputs.

Each refusal test asserts:
- exit 1;
- the exact `::error` line;
- the same line in the summary;
- origin's tags unchanged (`git ls-remote --tags`).

The tests:
- **R1.** `v0.4.0` at C with `DRY_RUN=true` and a successful run → exit 0,
  the dry-run notice, no `v0.4.0` on origin. The summary's dry-run line
  holds C's subject in a code span. The fake's log shows
  `actions/workflows/ci.yml/runs?head_sha=<C>&event=push&per_page=100`.
- **R2.** The same with `DRY_RUN=false` → exit 0 and the release notice.
  The summary's release line holds C's subject in a code span. Origin's
  `v0.4.0` is a tag object (`git cat-file -t`) that peels to C. Its tagger
  and message are those of **release.sh** step 13, filled in for C and the
  test's run variables.
- **R3.** Version shape. Refused, and the output does not contain the raw
  value, for each of `""`, `0.4.0`, `v0.4`, `v0.4.0-rc.1`, `v0.4.0+b`,
  `v01.4.0`, `"v0.4.0 "` and `"v0.4.0\n::warning::x"`.
- **R4.** Commit shape. Refused for 7 hex characters, 39 hex characters,
  40 uppercase hex characters and 40 non-hex characters.
- **R5.** `GITHUB_REF=refs/heads/x` → refused, naming the ref.
- **R6.** A well-formed SHA not in the repository → refused.
- **R7.** S → "not on main's history".
- **R8.** `v0.3.1` at C → "already exists at <A>".
- **R9.** `v0.3.2` at A → "already carries v0.3.1".
- **R10.** Successor:
  - accepted as dry runs: `v0.3.2`, `v0.4.0`, `v1.0.0`;
  - refused, listing those three: `v0.5.0`, `v0.2.9`, `v0.40.0`, `v2.0.0`;
  - in a fixture with no tags, `v0.1.0` is accepted.
- **R11.** A fixture with `v0.3.1` on B, and `v0.4.0` at A → "not newer
  than v0.3.1".
- **R12.** `ci`. Each of these is refused with its message:
  - no runs;
  - newest run `in_progress`;
  - newest run `completed`/`failure`, naming its `html_url`;
  - an older success and a newer failure (the newest wins);
  - the fake `gh` exiting 1.
- **R13.** Origin with a `pre-receive` hook that rejects every tag →
  `release failed`, exit 1, and no tag on origin.
- **R14.** `DRY_RUN` set to `true`, `""`, `False`, `0` or `no` → the
  dry-run notice and no tag. Only `false` tags (R2).
- **R15.** `.github/workflows/release.yml`, parsed with yaml.v3:
  - `on` holds only `workflow_dispatch`, with the three inputs, types,
    `required` flags and the `dry_run` default as in **release.yml**;
  - `permissions` and `concurrency` are exactly **release.yml**'s;
  - checkout has `fetch-depth: 0`;
  - the script step's `run` is `bash internal/release/release.sh` and holds
    no `${{`;
  - its `env` maps `VERSION`, `COMMIT` and `DRY_RUN` from the inputs.
- **R16.** Origin's URL set to a path that does not exist, after the clone
  → "could not fetch main and tags from origin", and no `gh` call in the
  fake's log.
- **R17.** Origin with a `post-receive` hook that moves `v0.4.0` to B, and
  `v0.4.0` at C with `DRY_RUN=false` → `release failed`, "origin's v0.4.0
  does not point at <C>", exit 1. Origin keeps `v0.4.0` at B. This is the
  partial case in "Failure and rollback".

**Live checks**, after §1 merges, in the order L3, L1, L4, L2. They are
evidence, not a gate, posted as a comment on the §1 PR.
- **L3.** A dry run of `v0.6.0` at
  b3b4b7abc2dd5490598676573e04ce6ea8958859 is refused with "does not follow
  v0.3.1; the next version is v0.3.2, v0.4.0 or v1.0.0". This shows a
  refusal surfacing through REST.
- **L1.** A dry run of `v0.4.0` at that SHA returns 200 with a
  `workflow_run_id` (`return_run_details`, in the REST description at
  https://raw.githubusercontent.com/github/rest-api-description/main/descriptions/api.github.com/api.github.com.json,
  read 2026-12-03), and its annotation reads "would tag v0.4.0 at
  b3b4b7a…".
- **L4.** Three dry runs of `v0.4.0` at that SHA, dispatched within 10
  seconds → the second ends `cancelled`, the first and third succeed, and
  origin has no `v0.4.0`. If the first ends before the third is dispatched,
  none is cancelled and the check is repeated once.
- **L2.** The real run: annotation "tagged v0.4.0 at b3b4b7a…".
  `git ls-remote --tags origin v0.4.0` prints the tag and its `^{}` line at
  b3b4b7a. recruiter's `go get github.com/aghchan/simplegoapp@v0.4.0`
  succeeds (connector design C2, :1055).

**The evidence a reviewer sees.**
- The `go test -v` output naming R1–R17, each passed and none skipped.
- For L1–L4: the run URLs, their conclusions and annotations, and the
  `ls-remote` output.

## Approaches

1. **Picked (owner): a dispatched workflow that tags with `GITHUB_TOKEN`**,
   with its checks in a tested script. A session needs only REST dispatch.
2. **The session makes the tag through REST** (`POST git/tags` and
   `POST git/refs`). No new file. But every session repeats the checks by
   hand, nothing is tested, and whether the proxy allows those writes is
   unverified. A GET of `git/refs/tags/v0.3.1` worked on 2026-12-03.
3. **Tag on every push to main**, taking the version from a file. 9 of
   main's last 12 first-parent commits touch only
   `docs/superpowers/specs/` (`git diff-tree`, 2026-12-03). Every merge
   would need a skip rule, and the version bump would move into each PR.
4. **release-please or goreleaser.** Release PRs, changelogs and archives
   that a module consumer never reads, plus a third-party action holding
   `contents: write`.

## Delivery

- **§1 Release workflow** (this repo, one PR): `release.yml`, the four
  `internal/release` files, and `CLAUDE.md` "Releases". Tests R1–R17.
  After it merges: L3, L1, L4 and L2, then recruiter's bump to v0.4.0 by its
  flow.
- **§2 recruiter's flow** (aghchan/recruiter, after §1 merges, because it
  points at §1's section): recruiter CLAUDE.md:28 becomes
  `2. Release it: run simplegoapp's \`release\` workflow for vX.Y.Z at the merge commit, dry run first (simplegoapp CLAUDE.md, "Releases"); wait for its \`tagged\` notice.`
  This is the only change in that commit, which names this design and §2.

v0.5.0 and v0.6.0 are released through the workflow as connector §2 and §3
merge.

## Decisions

- **(owner)** A small hand-started GitHub Action tags a merge commit, and a
  Claude session can start it through REST. Ruling "P1 (b)", 2026-12-03.
- Both `version` and `commit` are required, and the commit is a full SHA
  **(designer's call)**. Why: main moves under a session (8 merges from
  2026-12-02 to 2026-12-03, `git log`), and `ci`'s run list filters on a
  full `head_sha`. Over: defaulting to main's head, which saves a lookup but
  can tag a commit that merged after the caller checked. Accepts: callers
  look up 40 characters.
- `dry_run` is a boolean defaulting to true, and only the exact string
  `false` tags **(designer's call)**. Why: a fetched tag is permanent
  ("Failure and rollback"), so a dispatch that omits the flag must change
  nothing. Over: defaulting to false, which saves one input per release but
  makes a test or a slip a permanent tag. Accepts: every release names
  `dry_run=false`.
- The version must be the next patch, minor or major of the latest tag
  **(designer's call)**. Why: it catches typos (`v0.40.0`) and skips
  (`v0.6.0` before `v0.5.0`) that "above the latest" lets through, and the
  queued releases go strictly in order (connector design :1121-1158). Over:
  any version above the latest, which allows a deliberate skip but leaves a
  typo permanent. Accepts: no back-port on an older line (v0.3.2 after
  v0.4.0), and a deliberate skip needs a script change.
- The commit must be newer than the latest tag's commit and carry no `v*`
  tag **(designer's call)**. Why: v0.5.0 on a commit older than v0.4.0 drops
  v0.4.0's changes for anyone upgrading, and a second tag on one commit is
  usually a copied SHA. Over: checking only "on main", which is one check
  fewer. Accepts: an older commit can never be released.
- The `ci` check is the newest `ci` push run on the commit, and the script
  refuses rather than waits **(designer's call)**. Why: other workflows'
  dispatched runs attach to main's head. b3b4b7a carries four failed
  `basetobase-agent` runs while its `ci` run succeeded (REST, 2026-12-03),
  so "every check green" would refuse every release. A waiting job would
  hold the group. Over: polling `ci` inside the job, which saves a
  re-dispatch right after a merge but blocks other releases for `ci`'s
  length. Accepts: a commit with no `ci` run (Base to Base files only,
  ci.yml:5) cannot be tagged, and the caller re-dispatches after `ci` ends.
- The tag is annotated, with the identity and message of **release.sh**
  step 13 **(designer's call)**. Why: it records which run made the
  release, as v0.3.0 and v0.3.1 carry a message. Over: lightweight like
  v0.1.0–v0.2.7, one command fewer but with no record. Accepts: the tagger
  is the Actions bot, not the owner.
- `GITHUB_TOKEN` with only **release.yml**'s `permissions`
  **(designer's call)**. Why: the push and the run read need nothing more,
  and trail-names already pushes with `contents: write`
  (basetobase-trail-names.yml:17-18). Over: a personal access token or App
  token, which could start tag-triggered workflows (none exist) but is a
  secret to hold and rotate. Accepts: the tag push starts no workflow
  (gh-docs:actions/concepts/security/github_token).
- The checks live in `internal/release/release.sh`, tested from Go
  **(designer's call)**. Why: `go test ./...` skips directories starting
  with "." (`go help packages`), so a script under `.github/` would go
  untested, and plugins/standard sets the precedent (plugins/CLAUDE.md:13).
  Over: inline `run:` in the YAML, one file fewer but testable only by a
  live dispatch. Accepts: a test-only package in the published module.
- One `release` concurrency group with the default queue
  **(designer's call)**. Why: pending order is not guaranteed ("Scaling"),
  and the procedure runs one release at a time. Over: `queue: max`, which
  lets dispatches wait but could run v0.6.0 before v0.5.0 and then refuse
  v0.5.0. Accepts: a third dispatch cancels the pending one.
- The script stops at the first refusal **(designer's call)**. Why: later
  checks depend on earlier ones (no ancestry check for an unknown commit),
  and one message per run is what the tests pin. Over: reporting every
  failure at once, which saves a round trip but needs a rule for dependent
  checks. Accepts: two faults take two dispatches.
- `actions/checkout@v6` by major tag **(designer's call)**. Why: every
  workflow here pins that way, including trail-names' `contents: write`
  job (basetobase-trail-names.yml:38). Over: a commit-SHA pin, which stops a
  moved action tag from running with write access but needs hand bumps and
  breaks the repo's one style. Accepts: trusting the v6 tag.
- The procedure lives in `CLAUDE.md` "Releases" **(designer's call)**. Why:
  every session in this repo reads CLAUDE.md, while BEST_PRACTICES.md is
  app conventions (its §1–§9). Over: a BEST_PRACTICES §10, which is read on
  demand. Accepts: CLAUDE.md grows by about 20 lines.
- recruiter's change is its own part, §2, in recruiter **(designer's
  call)**. Why: it lives in another repository and points at §1's text.
  Over: leaving recruiter's step 2 as is, which keeps sending sessions to a
  tag push they cannot make. Accepts: one commit in a second repository.

## Left to the builder

- The wording of the `ok:` progress lines.
- How the script sorts and splits tags, as long as R10 passes.
- The fake `gh`'s form and the test helpers' names.

## Design review

Panel: GOAL, BLD, QLT, SCL, INF, SEC, FUN. Why: full design: a workflow that writes permanent release tags, at full length, with no screen.
