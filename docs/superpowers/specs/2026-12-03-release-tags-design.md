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
(`workflow_dispatch`) with a version, a commit and a dry-run flag. A Go
program checks them (**release program**) and pushes an annotated semver tag
on that commit. It is for the Claude sessions that build the framework,
which start it through the REST API, and for the owner, who can also start
it from the Actions tab.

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

**The premise, checked before merge.** A session must reach the dispatch
path through its proxy. On 2026-12-03 this design's session sent
`POST repos/aghchan/simplegoapp/actions/workflows/does-not-exist.yml/dispatches`.
It reached GitHub, which answered 404, not a proxy refusal. The same session
read a run's jobs and annotations through REST (run 47064625055, job
144108347884).

**Success.** R1–R24 pass in `ci`, none skipped. After §1 merges, a Claude
session tags v0.4.0 at b3b4b7a through the workflow with no owner step (L2).
Success is L2 passing. If L1 or L2 cannot run from a session, §1 is not done
and this design reopens. The owner's click is never a silent fallback for
them.

## Goals, non-goals, anti-goals

- Goals:
  1. A dispatch with `dry_run` false whose checks pass pushes an annotated
     tag on the commit. Done: R2, L2.
  2. Each failed check refuses with its message and creates no tag. Done:
     R3–R12, R16, R18.
  3. A dry run runs every check and creates nothing. Done: R1, R14, L1.
  4. A Claude session can start a run and read its result through REST.
     Done: the premise in "Why", L1–L3.
  5. The procedure is written here, and recruiter's flow points at it.
     Done: §1, §2, R23.
  6. Every run ends in exactly one outcome, and a `release failed` outcome
     says what origin holds. Done: R13, R17, R19–R22, R24.
- Non-goals:
  - GitHub Releases, release notes and changelogs.
  - Pre-release versions (`-rc.1`).
  - v2 and above, which need a `/v2` module path (go.mod:1). Step 2
    refuses them.
  - Tagging on merge.
  - A tag ruleset: a repository setting, outside this design.
  - Bumping consumers automatically.
  - thetraveler's flow, since that repo has no commits yet (2026-12-03).
- Anti-goals:
  - a tag on a commit that is not on main, has no green `ci` run, or is out
    of order;
  - the workflow moving or deleting a tag;
  - a refused run that leaves a tag on origin, or an outcome that misstates
    what origin holds;
  - a caller getting power over tags that its own access does not already
    give (see "Security").

## Fit with existing features

| Thing | Change | Existing callers see |
|---|---|---|
| New `.github/workflows/release.yml` | **release.yml** below | Nothing: it runs only on dispatch. |
| New `internal/release/main.go` and the rest of package `main` | **release program**, **Git** and **RunsReader** below | — |
| New `internal/release/*_test.go` | **release tests** below | `ci`'s `go test ./... -count=1 -race` (ci.yml:21) runs them. |
| New `internal/release/CLAUDE.md` | **internal/release/CLAUDE.md** below | — |
| `CLAUDE.md` | **CLAUDE.md "Releases"** below | — |
| `docs/BEST_PRACTICES.md` §1 | **BEST_PRACTICES.md §1** below | A reader of the layout finds `internal/`. |
| `ci.yml` | Unchanged. Its paths-ignore (ci.yml:5, :7) covers only Base to Base files, so it runs on the new files. Step 12 reads its push runs. | Unchanged. |
| `basetobase-*.yml` | Unchanged. Their concurrency groups (basetobase-agent.yml:30, basetobase-ci.yml:20, basetobase-trail-names.yml:21) differ from `release`. | Unchanged. |
| Existing tags | Read, never changed. v0.1.0–v0.2.7 are lightweight. v0.3.0 and v0.3.1 are annotated by the owner. All are on main's history (`git cat-file`, `git merge-base --is-ancestor`, 2026-12-03). Steps 8–11 read both kinds, peeled to their commit. | Unchanged. |
| recruiter `CLAUDE.md:28` | **recruiter CLAUDE.md:28** below. | recruiter sessions dispatch the workflow instead of pushing a tag. |
| Plan files: docs/superpowers/plans/2026-08-16-pm-agent-part-a-upstream.md:1125 and 2026-12-03-deploy-readiness.md:165 | Not edited. Plan files are history and are never edited; they keep their manual tag steps. The current procedure is CLAUDE.md "Releases", and deploy-readiness's "tag the merge commit v0.4.0" is done by dispatching the workflow. | — |

There is no duplication. No release tooling exists: no Makefile target
(Makefile:1-10), no workflow that writes tags (.github/workflows/) and no
`internal/` directory.

**release.yml** (in `.github/workflows/release.yml`)
- Is: the file below, in the style of basetobase-agent.yml:1-31.
  ```yaml
  # Tags a commit on main as a release of this Go module. Started by hand
  # (workflow_dispatch) from the Actions tab or the REST API. Procedure:
  # CLAUDE.md "Releases". Checks: internal/release.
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
        - uses: actions/checkout@d23441a48e516b6c34aea4fa41551a30e30af803 # v6.1.0
          with:
            fetch-depth: 0
        - uses: actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16 # v6.5.0
          with:
            go-version-file: go.mod
        - run: go run ./internal/release
          env:
            VERSION: ${{ inputs.version }}
            COMMIT: ${{ inputs.commit }}
            DRY_RUN: ${{ inputs.dry_run }}
            GITHUB_TOKEN: ${{ github.token }}
  ```
- Inputs: the dispatch's `ref` and three inputs, all checked by the
  **release program**. The inputs reach it only through `env`, never as
  `${{ }}` inside `run:`.
- Does:
  1. checks out main's full history, with the token persisted for
     `git push`, as basetobase-trail-names.yml:38 and :74 rely on;
  2. installs go.mod's Go as ci.yml:13-15 does, with setup-go's cache on,
     its default (action.yml:15-17 at v6.5.0, the commit pinned above,
     https://github.com/actions/setup-go/blob/v6.5.0/action.yml, read
     2026-12-03). A run restores only caches made on its own branch
     or on the default branch, and a pull request's caches stay on its
     merge ref
     (gh-docs:actions/reference/workflows-and-actions/dependency-caching#restrictions-for-accessing-a-cache),
     so a run on main restores only main's;
  3. runs the **release program**.
- Fails:
  - The program's exit 1 fails the run (L3).
  - A dispatch while one run holds the group and another is pending
    cancels the pending run (Scaling's Concurrency bullet) (L4).
- Bounds: 5 minutes, for a checkout of a 1.14 MiB pack
  (`git count-objects -vH`, 2026-12-03), setup-go, a build of one package
  that imports only the standard library, one fetch, one REST read and one
  push. setup-go took 19 s, 20 s and 26 s in `ci`'s verify jobs
  144043513435, 144073704913 and 144068629245 on 2026-12-03, and
  `go build ./...` of the whole module 2–3 s in the same jobs (step
  timings from `actions/runs/<id>/jobs`).
- Applies: only to `workflow_dispatch`. The workflow must be on the default
  branch to be dispatched (gh-docs:actions/reference/workflows-and-actions/events-that-trigger-workflows#workflow_dispatch).
- Tests:
  - R15 pins its risky properties.
  - L1 and L2 run it.
  - L3 shows a refusal failing the run.
  - L4 shows a pending run cancelled.

  The checkout, setup-go, the run and the cancelling are GitHub's
  behaviour, which no committed test can run. So they have live checks.
- Sources: as cited. How each action's SHA was found is in "Infrastructure
  and dependencies".

**release program** (in `internal/release`, package `main`)
- Is: a Go program, run as `go run ./internal/release`.
  - `main.go` holds the package comment and `main`. `main` reads the
    environment with `readInputs(os.Getenv)`, builds the real **Git** and
    **RunsReader**, calls `run`, prints the outcome's line and exits with
    its code.
  - `run(ctx, inputs, git Git, gh RunsReader) outcome` does the steps
    below in order. Each step returns a refusal, a failure or nothing, so
    `run` returns exactly one outcome by construction.
  - The package's other files hold the steps, the parsed version and
    `escape`.

  The four outcomes, each one annotation line on stdout:

  | Outcome | Line | Exit |
  |---|---|---|
  | Refusal | `::error title=release refused::<message>` | 1 |
  | Failure | `::error title=release failed::<message>` | 1 |
  | Dry run | `::notice title=release dry run::would tag <version> at <commit>` | 0 |
  | Release | `::notice title=released::tagged <version> at <commit>; next: go get github.com/aghchan/simplegoapp@<version> in each consumer` | 0 |

  - Every outcome line goes through one function, `escape`. In the message
    it writes `%` as `%25`, CR as `%0D` and LF as `%0A`. In the title it
    also writes `:` as `%3A` and `,` as `%2C`. These are the runner's
    rules (https://github.com/actions/runner/blob/main/src/Runner.Common/ActionCommand.cs
    lines 18-32, and
    https://github.com/actions/toolkit/blob/main/packages/core/src/command.ts
    lines 103-117, read 2026-12-03 from raw.githubusercontent.com). The
    annotation commands are
    gh-docs:actions/reference/workflows-and-actions/workflow-commands, which
    does not state the escaping.
  - Every SHA in a message is the full 40 characters.
  - Before the outcome, the program writes `ok: <check>` progress lines that
    name the check, never a value. It writes no step summary. The commit's
    subject appears only in the tag message.
  - Annotations can be read through REST
    (`check-runs/<job id>/annotations`, read 2026-12-03 for job
    144108347884).
- Inputs, from the environment:
  - `VERSION`, `COMMIT`, `DRY_RUN` and `GITHUB_TOKEN`, from
    **release.yml**.
  - `GITHUB_ACTOR`, `GITHUB_TRIGGERING_ACTOR`, `GITHUB_REPOSITORY_OWNER`,
    `GITHUB_REF`, `GITHUB_REPOSITORY`, `GITHUB_SERVER_URL`,
    `GITHUB_API_URL` and `GITHUB_RUN_ID`, set by the runner
    (gh-docs:actions/reference/workflows-and-actions/variables#default-environment-variables).

  `VERSION` and `COMMIT` appear in a message only after their shape checks
  (steps 2–3). `GITHUB_REF` appears in step 4's message as given, escaped
  like every value. The actors and the token never appear.
- Does, in order, stopping at the first refusal or failure:
  1. **Caller.** `GITHUB_ACTOR` and `GITHUB_TRIGGERING_ACTOR` must both
     equal `GITHUB_REPOSITORY_OWNER`. Otherwise: "release runs only for the
     repository owner". "Security" says why.
  2. **Version shape.** `VERSION` must match
     `^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`, and each part
     must parse with `strconv.ParseUint(part, 10, 64)`. Otherwise, an
     overflow included: "version is not vMAJOR.MINOR.PATCH". Then the major
     must be 0 or 1. Otherwise: "v2 and above need a /v2 module path
     (go.mod:1)". A name that matches and parses is *release-shaped*.
  3. **Commit shape.** `COMMIT` must match `^[0-9a-f]{40}$`. Otherwise:
     "commit is not a full 40-character lowercase SHA".
  4. **Branch.** `GITHUB_REF` must be `refs/heads/main`. Otherwise: "the
     release runs on main, not <GITHUB_REF>".
  5. **Fetch.** `Fetch`. If it fails: "could not fetch main and tags from
     origin".
  6. **Known commit.** `ObjectType(<commit>)` must be `commit`. A tag
     object, tree or blob SHA, or an unknown SHA: "<commit> is not a commit
     in this repository".
  7. **On main.** If `IsAncestor(<commit>, origin/main)` is false: "commit
     <commit> is not on main's history".
  8. **New version.** If `TagCommit(<version>)` finds the tag: "<version>
     already exists at <its commit>", the tag peeled to its commit.
  9. **Untagged commit.** If `TagsAt(<commit>)` holds a release-shaped tag:
     "commit <commit> already carries <tag>". Other `v*` names on the
     commit are ignored.
  10. **Successor.** `Tags()` lists every `v*` tag with its commit,
      lightweight and annotated alike, in one call. The latest is the
      release-shaped tag with the highest major, then minor, then patch,
      compared as numbers. The version must be its next patch, minor or
      major. Otherwise: "<version> does not follow <latest>; the next
      version is <list>". The list holds only the successors whose major is
      0 or 1: with latest v1.2.3 it is "v1.2.4 or v1.3.0". With no
      release-shaped tag, steps 10 and 11 are skipped.
  11. **Newer commit.** If `IsAncestor(<latest's commit>, <commit>)` is
      false: "commit <commit> is not newer than <latest> (<latest's
      commit>)".
  12. **ci green.** `Runs(<commit>)`, then:
      - an error: "could not read ci's runs for <commit>";
      - `total_count` above 100: "more than 100 ci push runs on <commit>";
      - no run: "no ci push run on <commit>";
      - the newest run by `created_at` is not `completed`: "ci on <commit>
        is <status>; dispatch again when it ends";
      - its conclusion is not `success`: "ci on <commit> concluded
        <conclusion>: <html_url>". A null conclusion is not success and is
        written `null`.
  13. **Dry run.** If `DRY_RUN` is anything but the exact string `false`,
      return the dry-run outcome.
  14. **Tag.** `Tag(<version>, <commit>, <message>)`. The message is
      `<version>: <subject>`, a blank line, then
      `Released by <run URL> for <GITHUB_REPOSITORY_OWNER>.` The run URL is
      `<GITHUB_SERVER_URL>/<GITHUB_REPOSITORY>/actions/runs/<GITHUB_RUN_ID>`
      (gh-docs variables, as above). The subject is `Subject(<commit>)` cut
      to 200 characters, or `(no subject)` when it is empty.
  15. **Push.** `Push(<version>)`, never with `--force`. Its error is kept
      for step 16.
  16. **Verify**, after either push result. `RemoteTag(<version>)`:
      - origin has it at the commit: the release outcome. If step 15
        reported an error, the message reads `tagged <version> at <commit>;
        push reported an error, but origin has <version> at <commit>; next:
        go get github.com/aghchan/simplegoapp@<version> in each consumer`.
      - origin lacks it: failure, "push of <version> failed".
      - origin has it at another commit: failure, "origin's <version>
        points at <other>, not <commit>".
      - `RemoteTag` fails: failure, "could not verify origin's <version>;
        check `git ls-remote --tags origin <version> '<version>^{}'`".

  Any other error from **Git**, an exit its table gives no meaning, is a
  failure: "git failed at <step>; see the log", naming the step in lower
  case (for step 14, "git failed at tag; see the log"). git's own error is
  above it in the log. R22 tests step 14 and R24 steps 6–11 and 15.
- Fails: each refusal and failure above. Nothing is retried. Steps 1–13
  write nothing to origin.
- Bounds:
  - The shapes bound `VERSION` and `COMMIT`. `ParseUint` bounds each part
    to 64 bits, so no compare wraps, and a tag whose part overflows is not
    release-shaped.
  - One REST read per run, against `GITHUB_TOKEN`'s 1,000 requests per hour
    per repository (gh-docs:rest/using-the-rest-api/rate-limits-for-the-rest-api).
  - `per_page=100` covers every `ci` push run of one commit. `ci` runs on
    push to main only (ci.yml:3-4), and a re-run is another attempt of the
    same run (`run_attempt`, in the REST description under Sources). So a
    commit has one push run per push of it as main's head. When
    `total_count` says otherwise, step 12 refuses rather than guess.
  - Steps 9 and 10 make one git call each, whatever the number of tags.
  - The subject is at most 200 characters.
  - The job's 5 minutes bound every git and HTTP call.
- Applies: every run, dry or not.
- Tests:

  | Step | Test |
  |---|---|
  | 1 | R18 |
  | 2 | R3 |
  | 3 | R4 |
  | 4 | R5 |
  | 5 | R16 |
  | 6 | R6; a git failure R24 |
  | 7 | R7; a git failure R24 |
  | 8 | R8; a git failure R24 |
  | 9 | R9; a git failure R24 |
  | 10 | R10; a git failure R24 |
  | 11 | R11; a git failure R24 |
  | 12 | R1 (the request) and R12 |
  | 13 | R1 and R14 |
  | 14 | R2; a git failure R22 |
  | 15 | R2; its failure R13 and R19; a git failure R24 |
  | 16 | R2, R13, R17, R19, R20 and R21 |
  | `escape` | R5's escaping rows |

  Every test asserts its outcome line exactly.
- Sources: the run list takes `head_sha` and `event`, and its response
  requires `total_count` and `workflow_runs`; a run has a nullable
  `conclusion` and a `run_attempt`, "higher if the workflow was re-run"
  (https://raw.githubusercontent.com/github/rest-api-description/main/descriptions/api.github.com/api.github.com.json,
  read 2026-12-03). b3b4b7a's `ci` push run 47054290662 read back `success`
  through them.

**Git** (in `internal/release`, the interface `run` uses for git)
- Is: an interface. The real one runs
  `exec.CommandContext(ctx, "git", args...)` in the working directory, an
  argument array with no shell, and passes git's stderr to the log. Its
  methods and the git each runs:

  | Method | git |
  |---|---|
  | `Fetch()` | `fetch --force origin +refs/heads/main:refs/remotes/origin/main +refs/tags/*:refs/tags/*` |
  | `ObjectType(sha)` | `cat-file -t <sha>`; a failed lookup reads as "not a commit" |
  | `IsAncestor(a, b)` | `merge-base --is-ancestor <a> <b>`: exit 0 is true, 1 is false |
  | `TagCommit(name)` | `rev-parse --verify --quiet refs/tags/<name>^{commit}`: exit 1 means no such tag |
  | `TagsAt(commit)` | `tag --points-at <commit> --list v*` |
  | `Tags()` | `for-each-ref --format=%(refname:strip=2) %(objectname) %(*objectname) refs/tags/v*`: a tag's commit is the third field, or the second for a lightweight tag |
  | `Subject(commit)` | `log -1 --format=%s <commit>` |
  | `Tag(version, commit, message)` | `-c user.name=github-actions[bot] -c user.email=41898282+github-actions[bot]@users.noreply.github.com tag -a --cleanup=verbatim -F - <version> <commit>`, the message on stdin |
  | `Push(version)` | `push origin refs/tags/<version>` |
  | `RemoteTag(version)` | `ls-remote --tags origin refs/tags/<version> refs/tags/<version>^{}`: the commit is the `^{}` line's SHA, or the tag line's for a lightweight tag; no line means origin lacks it |

- Inputs: values that passed their shape checks, so no argument starts
  with `-`. The message goes on stdin, never in an argument.
- Does: one git process per call.
- Fails: a non-zero exit that its row does not give a meaning returns an
  error, which `run` turns into its step's refusal or "git failed at"
  (R22, R24).
- Bounds: one process per call. `TagsAt` and `Tags()` are one call each,
  whatever the tag count.
- Applies: every run. Tests wrap it to inject one failure.
- Tests: R1–R22 and R24 run the real git. R20, R21, R22 and R24 wrap
  `Push`, `RemoteTag`, `Tag` and the methods of steps 6–11.
- Sources:
  - `ls-remote` with only `refs/tags/<version>` prints the tag object's
    line and no `^{}` line: `git ls-remote --tags origin refs/tags/v0.3.1`
    printed only `23e4289…`. With both patterns it also printed
    `05ce205…^{}`, v0.3.1's commit (git 2.43.0, against origin,
    2026-12-03). A missing tag printed nothing with exit 0, and an
    unreachable origin exited 128.
  - `cat-file -t` printed `tag` for v0.3.1's tag object, `tree` for a tree,
    and failed with exit 128 for an unknown SHA. `--points-at` listed both
    an annotated and a lightweight tag on one commit. `--cleanup=verbatim`
    kept a subject starting with `#`. A push of an existing tag without
    `--force` was rejected, "the tag already exists in the remote" (git
    2.43.0, run locally 2026-12-03).
  - The identity is basetobase-trail-names.yml:68-69's.

**RunsReader** (in `internal/release`, the interface `run` uses for `ci`'s
runs)
- Is: an interface with `Runs(ctx, commit) (runs, error)`. `runs` holds
  `total_count` and, per run, `status`, `conclusion` (nullable),
  `created_at` and `html_url`. The real one sends one GET over `net/http`
  to `<GITHUB_API_URL>/repos/<GITHUB_REPOSITORY>/actions/workflows/ci.yml/runs?head_sha=<commit>&event=push&per_page=100`,
  with `Authorization: Bearer <GITHUB_TOKEN>` and
  `Accept: application/vnd.github+json`. It uses no `gh` and no `jq`.
- Inputs: the commit after step 6; `GITHUB_API_URL`, `GITHUB_REPOSITORY`
  and `GITHUB_TOKEN` from the environment. Tests set `GITHUB_API_URL` to
  an `httptest` server.
- Does: sends the request and decodes the body with `encoding/json`.
- Fails: a request error, a status other than 200, a body that does not
  decode, or a missing or null `workflow_runs` returns an error. Step 12
  refuses with "could not read ci's runs". Nothing is retried.
- Bounds: one request per run, within the job's 5 minutes.
- Applies: step 12 only.
- Tests: R1 checks the request; R12 the errors and the runs.
- Sources: the REST description, as in **release program** Sources;
  `GITHUB_API_URL` is a runner variable (gh-docs variables, as above).

**release tests** (in `internal/release/*_test.go`)
- Is: Go tests R1–R24 in package `main`, one test function per R id. They
  run the real `git` with `os/exec`, as
  plugins/standard/standard_test.go:36-57 runs its hook. They serve the
  runs JSON with `net/http/httptest`, and parse YAML with
  `gopkg.in/yaml.v3` for R15.
- Inputs: the fixture, built afresh in `t.TempDir()` for each test.
  - A bare `origin` whose `main` holds commits A ← B ← C, with an annotated
    `v0.3.1` on A, and a branch commit S off B that is not on main.
  - A clone of it as the working directory.
  - An `httptest` server that answers the runs path with the test's JSON
    and logs each request's path, query and `Authorization` header.
  - The runner's variables, with `GITHUB_REF=refs/heads/main`, the same
    login in `GITHUB_REPOSITORY_OWNER`, `GITHUB_ACTOR` and
    `GITHUB_TRIGGERING_ACTOR`, and `GITHUB_API_URL` at the server.
  - Variants, each named by its test: no tags (R10); `v0.3.1` on B (R11);
    `v0.9.0` on A and `v0.10.0` on B (R10); `v0.4.0-rc.1`, `v1.0.0-beta`
    and `v0.3` on C (R9, R10); a lightweight `v0.3.2` on B (R10); `v1.2.3`
    on B (R3, R10); a rejecting `pre-receive` hook (R13); an unreachable
    origin (R16); and a `post-receive` hook that moves the tag (R17).
- Does: per test or table row:
  1. builds the fixture;
  2. builds the inputs with `readInputs` from a map of the test's
     variables;
  3. calls `run` once, with the real **Git** or a wrapper that injects one
     failure, and the real **RunsReader**;
  4. asserts what "How we'll know it works" lists.
- Fails: a test that needs `git` skips, naming it, only when the `CI`
  variable is unset. With `CI` set, as on every runner
  (gh-docs:actions/reference/workflows-and-actions/variables, `CI` "Always
  set to `true`"), a missing `git` fails the test. `go` is always there.
  Any other failure fails `go test`.
- Bounds: no network beyond the loopback server, since origin is a local
  path. Every file stays under `t.TempDir()`.
- Applies: `go test ./...`, in `ci` and locally.
- Tests: None, because it is the tests. A wrong fixture shows as an R test
  failing against the program.
- Sources: as cited.

**CLAUDE.md "Releases"** (in `CLAUDE.md`, after "Commands", CLAUDE.md:10-15)
- Is: the section below.
```
## Releases

Consumers (recruiter; thetraveler next) take this module by semver tag.
Release through the `release` workflow (.github/workflows/release.yml); its
checks are the program in internal/release.

0. One release at a time: read
   `actions/workflows/release.yml/runs?status=queued`, then `?status=pending`
   and `?status=in_progress`. Wait until all three are empty, polling as in
   step 3.
1. Wait for `ci`'s push run on the commit to succeed.
2. Dry run: `gh api repos/aghchan/simplegoapp/actions/workflows/release.yml/dispatches
   -f ref=main -f 'inputs[version]=vX.Y.Z' -f 'inputs[commit]=<full SHA>'
   -F return_run_details=true`.
3. Poll `actions/runs/<workflow_run_id>` every 10 s until `completed`, for
   at most 10 minutes; past that, stop and report the run URL to the owner.
   Then read `check-runs/<job id>/annotations` (job ids from
   `actions/runs/<id>/jobs`): a `would tag` notice, or a `release refused`
   error naming the check.
4. Release: step 2 with `-f 'inputs[dry_run]=false'` added, then step 3.
   Its notice reads `tagged vX.Y.Z at <SHA>`.
5. Bump each consumer in the same session (recruiter CLAUDE.md, "Where code lives").

- A `cancelled` run may have pushed its tag before the cancel. Run
  `git ls-remote --tags origin vX.Y.Z 'vX.Y.Z^{}'` first: a `^{}` line at
  the commit means it is released; no output means dispatch again.
- If the session's proxy refuses one of these paths, the owner uses the
  Actions tab's "Run workflow" with the same inputs.
- Never move or delete a tag. A bad release is fixed by the next patch,
  carrying a `retract` directive for it.
```
- Inputs: the version and the full SHA the reader puts in place of `vX.Y.Z`
  and `<full SHA>`.
- Does: gives a session or the owner the order of a release: check the
  group is idle, wait for `ci`, dry run, read the run, release, bump the
  consumers.
- Fails:
  - A command that does not work as written: L1 runs steps 2–3 and L2
    runs step 4, verbatim. R23 ties its input names to **release.yml**.
  - A reader who skips step 1 gets step 12's refusal (R12).
  - A reader who skips step 0 can lose a pending run to a cancel (L4). The
    `cancelled` rule covers that run.
- Bounds: about 30 lines. A session's polling is bounded by step 3; its call
  count is in "Scaling".
- Applies: every release once §1 has merged.
- Tests: R23, L1, L2 and L4.
- Sources:
  - `return_run_details` returns `workflow_run_id`, `run_url` and
    `html_url`, and the run list's `status` filter takes `queued`,
    `pending` and `in_progress` (the REST description above, read
    2026-12-03). A run waiting on its concurrency group is `pending`
    (gh-docs:actions/reference/workflows-and-actions/workflow-syntax#concurrency).
    The same status reads on `ci.yml` worked through `gh api` on
    2026-12-03.
  - `gh api` builds nested fields with `key[subkey]=value` (`gh api --help`,
    gh 2.89.0, read locally 2026-12-03).
  - GitHub's own example passes a boolean input as a string field,
    `-f tags=false`
    (gh-docs:actions/reference/workflows-and-actions/events-that-trigger-workflows#workflow_dispatch).
    That the REST call accepts the string `false` for `dry_run` is
    unverified until L2; "How we'll know it works" says what happens if
    not.
  - The runs, jobs and annotations paths were read through `gh api` on
    2026-12-03.
  - The `ls-remote` patterns are **Git**'s Sources.
  - `retract`: https://go.dev/ref/mod#go-mod-file-retract (see "Failure and
    rollback").

**internal/release/CLAUDE.md** (in `internal/release/CLAUDE.md`)
- Is: five lines, in the style of .basetobase/CLAUDE.md:10:
  ```
  - Inputs reach the program through `env` only, never `${{ }}` in `run:`.
  - Print an input only after its shape check; every outcome line goes through `escape`.
  - Each check has one message and one R test.
  - Never add `--force` or a delete path to the push; R19 fails if you do.
  - Bump the pinned action SHAs in release.yml by hand: no Dependabot runs here.
  ```
- Inputs: None, because it is guidance for whoever edits the directory.
- Does: holds what an editor of the program needs, as CLAUDE.md:35-36 asks
  of every directory that embodies a pattern.
- Fails: None, because nothing runs it. A breach of its first line fails
  R15, of its second R3 or R5, and of its fourth R19.
- Bounds: five lines, one rule per line.
- Applies: any change under `internal/release/` or to `release.yml`.
- Tests: None committed, because it is prose. R3, R5, R15 and R19 pin the
  behaviours its lines protect.
- Sources: as cited.

**BEST_PRACTICES.md §1** (in `docs/BEST_PRACTICES.md`, "Rules of thumb",
after :43-44)
- Is: one bullet:
  ```
  - `internal/` holds this repo's own tooling, such as `internal/release`,
    the release program. App code never imports it, and Go's internal rule
    keeps other modules from importing it.
  ```
- Inputs: None, because it is prose.
- Does: tells a reader of the layout where `internal/` fits.
- Fails: None, because nothing runs it.
- Bounds: three lines.
- Applies: readers of §1.
- Tests: None, because it is prose.
- Sources: §1 (BEST_PRACTICES.md:15-44) lists only main.go, config.yml,
  app/, domain/ and pkg/. Go's rule: "Code in or below a directory named
  "internal" is importable only by code in the directory tree rooted at the
  parent of "internal"" (`go help gopath`, "Internal Directories", go
  1.25.0, read locally 2026-12-03).

**recruiter CLAUDE.md:28** (in aghchan/recruiter, `CLAUDE.md` line 28, step 2
of its upstream flow)
- Is: one line replaced, with the wording in Delivery §2. It is today
  `2. Tag it: \`git tag vX.Y.Z && git push origin vX.Y.Z\`.`
  (recruiter CLAUDE.md:28).
- Inputs: None, because it is prose. The reader fills in `vX.Y.Z` and the
  merge commit.
- Does: sends a recruiter session to this repo's `CLAUDE.md` "Releases"
  instead of to a tag push that its proxy refuses.
- Fails: None that runs, because nothing executes it. If "Releases" is
  renamed, the line points at nothing. §2 lands after §1, so the target
  exists when the line does.
- Bounds: one line, and the only change in its commit.
- Applies: a recruiter session releasing a simplegoapp change, once §1 has
  merged.
- Tests: None committed, because it is prose in another repo. Delivery §1's
  last step, recruiter's bump to v0.4.0 by this flow, uses it once.
- Sources: recruiter CLAUDE.md:26-31 (the flow) and Delivery §2 (the new
  wording).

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
  - The first month adds the live checks' 6 runs (L3, L1 and L2 one each,
    L4 three), so 16, or 19 with L4's repeat.
  - At 10x, 100 to 190 runs a month.
- **Cost.** At most 5 runner-minutes a run, the job's cap (**release.yml**
  Bounds), at $0 in this public repository ("Infrastructure and
  dependencies"). So $0 a month, and $0 at 10x.
  - The measured parts of a run are at most 36 s: in `ci`'s slowest verify
    job, 144068629245, set up job 1 s, checkout 6 s, setup-go 26 s and
    `go build ./...` 3 s (step timings from `actions/jobs/<id>`, read
    2026-12-03). The git calls, the REST read and the push are unmeasured,
    so the cap is the bound.
  - 5 minutes × 19 runs is 95 minutes a month, and × 190 at 10x is 950.
- **Hot path.** The caller's polling (CLAUDE.md "Releases").
  - "Every 10 s" is a choice: 60 reads cover the longest wait and cost far
    less than the owner's 5,000 an hour. "At most 10 minutes" is the job's
    5-minute cap (**release.yml** Bounds) plus up to 5 minutes pending
    behind a run that holds the group (see Concurrency).
  - Each dispatch costs its caller 3 status reads (step 0), 1 dispatch, at
    most 60 run reads (every 10 s for 10 minutes), 1 jobs read and 1
    annotations read: 66 calls. Waiting at step 0 adds at most 3 × 60
    reads, so 246 at worst. A release is two dispatches.
  - A session sends at most 3 reads every 10 s (while waiting at step 0),
    so at most 1,080 calls an hour, against the owner's 5,000
    (gh-docs:rest/using-the-rest-api/rate-limits-for-the-rest-api).
  - Inside the run: one REST read, one fetch and one push.
- **Tags.** 12 on origin today (`gh api repos/aghchan/simplegoapp/tags`,
  2026-12-03; 13 in this clone, with its local `v0.4.0`). We assume 4 a
  month: the 12 tags and the 3 queued releases are 15 over 110 days
  (2026-08-15 to 2026-12-03, 3.6 months), 4.2 a month. The history is a
  burst of 12 in four days and nothing since, so this is an assumption,
  not a forecast. That gives about 60 within a year (12 + 4 × 12). Steps 9 and 10
  list tags in one git call each, so a run's git calls do not grow with the
  tag count.
- **Concurrency.**
  - **release.yml**'s `concurrency` lets one run hold the group. One more
    run waits as pending. A newer dispatch cancels the pending one and
    takes its place, and pending order is not guaranteed
    (gh-docs:actions/reference/workflows-and-actions/workflow-syntax#concurrency).
  - So the procedure is one release at a time. The successor check refuses
    an out-of-order run in any case.
- **Check-then-write.** Step 8 checks the tag, then step 15 pushes it. The
  push without `--force` is the guard: git refuses to replace a tag on the
  remote (**Git** Sources), and step 16 then names the other commit (R19).
- **What breaks first.** A dispatch while one run holds the group and
  another is pending. The pending run is cancelled, which is visible as
  `cancelled`, and it makes no tag (L4). CLAUDE.md "Releases" step 0 keeps
  a session out of a busy group, and its `cancelled` rule covers a run
  that was lost.

## Infrastructure and dependencies

| Item | Version or source | Cost |
|---|---|---|
| GitHub Actions, `ubuntu-latest` | Already used by every workflow here (ci.yml:10) | $0: this repo is public (REST, 2026-12-03), and standard hosted runners are free in public repositories (gh-docs:billing/concepts/product-billing/github-actions, "Included compute usage and storage"). If it went private, minutes would meter against the owner's plan: $12 a month included on GitHub Free and $18 on Pro, at $0.006 a minute for a standard Linux runner (same page). The first month's 95 minutes would cost $0.57, and 950 at 10x $5.70, inside either amount. The workflow is revisited if the visibility changes. |
| `actions/checkout` | Pinned in **release.yml**: the commit of v6.1.0, which `v6` also points at (`git ls-remote https://github.com/actions/checkout 'refs/tags/v6*'`, 2026-12-03; this session's proxy refuses `gh api` for that repository). Pinned by SHA because the job holds `contents: write` and writes permanent refs. The repo has no dependabot.yml (.github/ holds only workflows/, 2026-12-03), so bumps are by hand (**internal/release/CLAUDE.md**). | $0 |
| `actions/setup-go` | Pinned in **release.yml**: the commit of v6.5.0, which `v6` also points at (the same read on https://github.com/actions/setup-go). Pinned and bumped as checkout. | $0 |
| Go | go.mod:3's `go 1.25.0`, installed by setup-go from `go-version-file` | $0 |
| `git` | The image's, and the only tool the program takes from it: Git 2.56.1 on `ubuntu-latest`, Ubuntu 26.04 image 20261122.9.1 (https://github.com/actions/runner-images/blob/main/README.md and https://github.com/actions/runner-images/blob/main/images/ubuntu/Ubuntu2604-Readme.md, read 2026-12-03 from raw.githubusercontent.com). The git commands it runs are the **Git** table's. The R tests run them on the same image in `ci`, so a git change that breaks the program fails `ci` first. | $0 |
| `gopkg.in/yaml.v3` | v3.0.1, already a dependency (go.mod:19), for R15 | $0 |
| `GITHUB_TOKEN` | Minted per job by GitHub, so there is no secret to hold or rotate (gh-docs:actions/concepts/security/github_token) | $0 |
| GitHub REST API | The program: GET `actions/workflows/ci.yml/runs`, within `GITHUB_TOKEN`'s 1,000 requests per hour per repository. Sessions: GET `actions/workflows/release.yml/runs?status=…`, POST `actions/workflows/release.yml/dispatches`, GET `actions/runs/<id>`, `actions/runs/<id>/jobs` and `check-runs/<job id>/annotations`, within the owner's 5,000 an hour (gh-docs:rest/using-the-rest-api/rate-limits-for-the-rest-api). Call counts are in "Scaling". | $0 |
| The session's GitHub proxy | It allows some Actions paths and refuses others: `actions/permissions` answered 403, "not permitted through this proxy" (2026-12-03). Its allow-list is held by the claude.ai session environment, outside this repo. The dispatch path and the runs, jobs and annotations reads got through ("Why"). If a path is refused later, CLAUDE.md "Releases" has the fallback. | $0 |
| Repository settings | Actions is enabled (`ci` push run 47054290662, 2026-12-03). The workflow token can get `contents: write`: trail-names asks for it (basetobase-trail-names.yml:17-19), and its bot pushed branch `basetobase/trail-names` (PR #15, head 367e260 by `github-actions[bot]`, 2026-11-30). No ruleset exists (`gh api repos/aghchan/simplegoapp/rulesets` → `[]`, 2026-12-03). Fork PR workflows from outside contributors wait for approval, a standing rule (basetobase/CLAUDE.md:63); the setting itself cannot be read here (`actions/permissions` → 403). | $0 |

There are no new config keys or secrets. Rollback is deleting the workflow
file, which costs nothing.

## Security

- **Callers.**
  - Anyone with write access to the repository can dispatch
    (gh-docs:actions/how-tos/manage-workflow-runs/manually-run-a-workflow).
    So can an App installation token with `actions: write` alone: github/docs
    src/github-apps/data/fpt-2022-11-28/server-to-server-permissions.json
    puts `POST .../actions/workflows/{workflow_id}/dispatches` under
    `actions` write with no other permission (read 2026-12-03).
  - Step 1 lets a run go on only when `GITHUB_ACTOR` and
    `GITHUB_TRIGGERING_ACTOR` both equal `GITHUB_REPOSITORY_OWNER`,
    `aghchan`. GitHub sets all three; a dispatcher cannot.
  - The owner passes. So do Claude sessions, whose token is the owner's:
    `gh api user` gives login `aghchan`, type `User`, with repository
    permission `admin` (2026-12-03). Three earlier `workflow_dispatch` runs
    list `aghchan` as both actor and triggering actor (runs 39920710611,
    41514658416 and 41521345199). L1 checks that a session's dispatch reads
    the same.
  - Base to Base's Dispatch App is refused. It holds `actions: write` and
    `contents: read` (basetobase/scripts/src/setup-lib.ts:30-33), and its
    runs carry `base-to-base[bot]` as both actors (run 47064625055). A
    re-run it starts of the owner's run keeps `github.actor` but makes the
    App the triggering actor (gh-docs:actions/reference/workflows-and-actions/contexts,
    the `github.actor` row), so step 1 refuses that too.
  - Workflow tokens are refused. A `GITHUB_TOKEN` dispatch always creates a
    run (gh-docs:actions/concepts/security/github_token), and its actor is
    `github-actions[bot]`, as run 41525211233 (2026-11-02) shows for a
    pull request from that token's branch `basetobase/trail-names`. ci.yml
    is unchanged.
  - Base to Base's agent runs cannot dispatch at all. They get only
    `contents: read` and `id-token: write` (basetobase-agent.yml:25-27).
- **No new power.** Only the owner's own identity gets past step 1, and the
  owner can already push tags. The App and workflow tokens gain nothing,
  because step 1 refuses them. The App picks the dispatched ref
  (basetobase/dispatch/src/github/client.ts:156-159), but it cannot
  create one (Callers), so it can only pick refs a writer pushed. A writer's branch can carry any workflow that requests
  `contents: write`, because permissions are taken from the workflow file
  (gh-docs:actions/reference/workflows-and-actions/workflow-syntax#permissions).
  That is power a writer already has. The checks guard against mistakes,
  not against a hostile writer.
- **Token.** `GITHUB_TOKEN` has only **release.yml**'s `permissions`: the
  first pushes the tag and the second reads `ci`'s runs. Every other
  permission is `none`, because unspecified permissions are set to none
  (gh-docs:actions/reference/workflows-and-actions/workflow-syntax#permissions).
  No secret is added.
- **Inputs at the edge.**
  - Inputs reach the program through `env`, so no input is spliced into
    shell, and **Git** runs git with an argument array.
  - `version` and `commit` are bounded by their shapes and `ParseUint`
    (steps 2–3), and `dry_run` is a boolean.
  - A refusal for a bad shape names the input but never its value. Every
    other value in an annotation, `GITHUB_REF` included, goes through
    `escape` (**release program** Is), so none can end the line or start a
    workflow command (R5).
  - There is no step summary, so no value reaches a Markdown surface. The
    commit subject goes only into the tag message.
- **Concurrency group.** The group `release` spans the repository, so any
  workflow can join it ("Scaling"). A fork pull request's workflow could
  join it to cancel or replace a pending release. So the standing rule that
  fork PR workflows from outside contributors wait for approval
  (basetobase/CLAUDE.md:63) is a dependency ("Infrastructure and
  dependencies"). Anyone with `actions: write`, the App included, can also
  cancel a run (`POST .../actions/runs/{run_id}/cancel`, `actions` write,
  same permissions file). A cancel between push and verify leaves a correct
  tag under a `cancelled` run ("Failure and rollback").
- **Personal data.** Everything in the tag message (step 14) is already
  public on this public repository. No token is printed: the program sends
  `GITHUB_TOKEN` only in its request's `Authorization` header.
- **Rate limit.** None of ours. Dispatch needs write access, and GitHub's
  API limits apply.

## Failure and rollback

- **The dispatch is refused** by GitHub or a session's proxy: no run, no
  tag. The proxy let a dispatch through on 2026-12-03 ("Why"). For a later
  release, CLAUDE.md "Releases" gives the owner's click as the fallback.
  For L1 and L2, a refusal reopens this design ("Why").
- **GitHub's API or `ci`'s state** is unreadable: step 12 refuses (fails
  closed).
- **The push fails** (network, permission, tag already there): step 16
  reads origin and reports what it holds. A ref update on origin is all or
  nothing, and the runner's local tag goes with the runner.
- **The push lands but reports an error**, for example when the connection
  drops after origin updated the ref: step 16 finds the tag at the commit
  and reports the release, noting the error (R20).
- **Origin's tag points elsewhere**: another writer's tag won the race
  (R19), or a hook moved it (R17). The run fails naming both commits, and
  origin keeps the other tag. The caller reports it, and the owner decides.
- **Step 16 cannot read origin** (R21): the run fails with "could not
  verify", and the caller runs the command it names.
- **A cancel between push and verify** (a writer, the App or a fork's
  workflow; see "Security"): the tag is on origin and the run reads
  `cancelled`, with no annotation. CLAUDE.md "Releases" reads `ls-remote`
  before dispatching again. A second dispatch would be refused by step 8,
  which names the tag's commit.
- **A wrong tag.** A version is an immutable snapshot, and retracted
  versions stay on module proxies (https://go.dev/ref/mod#versions and
  #go-mod-file-retract, read 2026-12-03 from golang/website
  `_content/ref/mod.md`). That proxy.golang.org keeps every fetched version
  is the owner's premise; proxy.golang.org is unreachable here. So prevention
  is the checks (steps 1–12), the `dry_run` default, and an explicit SHA.
  The cure is the next patch with a `retract` directive. The workflow has
  no path that moves or deletes a tag.
- **A bad release of the workflow.** Revert §1. Tags already made stay
  valid, and the owner's hand flow still works.

## How we'll know it works

**Committed tests**: R1–R24 in `internal/release/*_test.go`, run by `ci`
(ci.yml:21). None skips in `ci` (**release tests** Fails). The fixture and
its variants are **release tests**' Inputs.

Every test that does not end in a dry run or a release asserts:
- the exit code;
- the exact annotation line;
- origin's tags (`git ls-remote --tags`).

The tests:
- **R1.** `v0.4.0` at C with `DRY_RUN=true` and a successful run → exit 0,
  the dry-run line with C's full SHA, and no `v0.4.0` on origin. The
  server's log shows one request for
  `/repos/<repo>/actions/workflows/ci.yml/runs?head_sha=<C>&event=push&per_page=100`
  with `Authorization: Bearer <test token>`.
- **R2.** The same with `DRY_RUN=false` → exit 0 and the release line.
  Origin's `v0.4.0` is a tag object (`git cat-file -t`) that peels to C.
  Its tagger and message are those of step 14, filled in for C and the
  test's variables. Variants of C's subject: empty → `(no subject)`; 300
  characters → its first 200; one that starts with `#` and holds a
  backtick and a `|` → kept as written.
- **R3.** Version shape. "version is not vMAJOR.MINOR.PATCH" for each of
  `""`, `0.4.0`, `v0.4`, `v0.4.0-rc.1`, `v0.4.0+b`, `v01.4.0`, `"v0.4.0 "`,
  `"v0.4.0\n::warning::x"` and `v0.3.18446744073709551618`, and the output
  does not contain the raw value. In the `v1.2.3` variant, `v2.0.0` at C →
  "v2 and above need a /v2 module path (go.mod:1)".
- **R4.** Commit shape. Refused for 7 hex characters, 39 hex characters,
  40 uppercase hex characters and 40 non-hex characters.
- **R5.** `GITHUB_REF=refs/heads/x` → refused, naming the ref. Escaping row:
  `GITHUB_REF` holding `%0A`, a backtick and `<img>` → the line holds
  `%250A`, the backtick and `<img>` as text, on one line. A `GITHUB_REF`
  holding CR → the line holds `%0D`. No outcome's title holds `:` or `,`,
  so two rows call `escape` itself: a title `a:b,c` → `a%3Ab%2Cc`, and the
  same text as a message → unchanged.
- **R6.** "<sha> is not a commit in this repository" for an unknown SHA,
  v0.3.1's tag-object SHA, C's tree SHA and a blob SHA.
- **R7.** S → "not on main's history".
- **R8.** `v0.3.1` at C → "v0.3.1 already exists at <A>".
- **R9.** `v0.3.2` at A → "already carries v0.3.1". In the variant with
  `v0.4.0-rc.1`, `v1.0.0-beta` and `v0.3` on C, `v0.4.0` at C passes to the
  dry-run line.
- **R10.** Successor:
  - accepted as dry runs: `v0.3.2`, `v0.4.0`, `v1.0.0`;
  - refused, listing those three: `v0.5.0`, `v0.2.9`, `v0.40.0`;
  - with no tags, `v0.1.0` is accepted;
  - with `v0.9.0` and `v0.10.0`, `v0.10.1` is accepted and `v0.9.1` is
    refused as not following v0.10.0;
  - with `v0.4.0-rc.1`, `v1.0.0-beta` and `v0.3`, the latest is still
    v0.3.1;
  - with a lightweight `v0.3.2` on B, `v0.3.3` is accepted;
  - with `v1.2.3`, `v1.4.0` is refused, "the next version is v1.2.4 or
    v1.3.0".
- **R11.** A fixture with `v0.3.1` on B, and `v0.4.0` at A → "not newer
  than v0.3.1 (<B>)".
- **R12.** `ci`. Each is refused with its message:
  - no runs;
  - newest run `in_progress`;
  - newest run `completed`/`failure`, naming its `html_url`;
  - an older success and a newer failure (the newest wins);
  - newest run `completed` with a null conclusion;
  - `total_count` 101;
  - "could not read ci's runs" for: the server closed, a 500, a body that
    is not JSON, `{"message":"Not Found"}`, and `"workflow_runs": null`.
- **R13.** Origin with a `pre-receive` hook that rejects every tag →
  "push of v0.4.0 failed", and no tag on origin.
- **R14.** `DRY_RUN` set to `true`, `""`, `False`, `0` or `no` → the
  dry-run line and no tag. Only `false` tags (R2).
- **R15.** `.github/workflows/release.yml`, parsed with yaml.v3:
  - `on` holds only `workflow_dispatch`;
  - its inputs are `version`, `commit` and `dry_run`, with the types and
    `required` flags of **release.yml**, and `dry_run` defaults to `true`;
  - `permissions` is exactly `contents: write` and `actions: read`;
  - the `concurrency` group is `release`;
  - checkout has `fetch-depth: 0`;
  - the run step is `go run ./internal/release`, and no `run:` holds `${{`;
  - its `env` maps `VERSION`, `COMMIT` and `DRY_RUN` from the inputs and
    `GITHUB_TOKEN` from `github.token`;
  - every `uses:` is pinned to a 40-hex SHA.

  It asserts no description strings.
- **R16.** Origin's URL set to a path that does not exist, after the clone
  → "could not fetch main and tags from origin", and no request in the
  server's log.
- **R17.** Origin with a `post-receive` hook that moves `v0.4.0` to B, and
  `v0.4.0` at C with `DRY_RUN=false` → "origin's v0.4.0 points at <B>, not
  <C>". Origin keeps `v0.4.0` at B.
- **R18.** Caller. "release runs only for the repository owner", and no
  request in the server's log, when `GITHUB_ACTOR` and
  `GITHUB_TRIGGERING_ACTOR` are `base-to-base[bot]`; when only the
  triggering actor is `base-to-base[bot]` (an App's re-run); and when both
  are `github-actions[bot]` (a workflow token's dispatch).
- **R19.** Force regression. While answering step 12's request, the server
  creates `v0.4.0` at B in origin. `v0.4.0` at C with `DRY_RUN=false` →
  "origin's v0.4.0 points at <B>, not <C>", and origin keeps B. The test
  fails the moment `--force` is added to the push.
- **R20.** A **Git** wrapper whose `Push` pushes, then returns an error →
  exit 0 and the release line with "push reported an error, but origin has
  v0.4.0 at <C>". Origin has `v0.4.0` at C.
- **R21.** A wrapper whose `RemoteTag` fails after the push → "could not
  verify origin's v0.4.0; check …". Origin has `v0.4.0` at C.
- **R22.** A wrapper whose `Tag` fails → "git failed at tag; see the log",
  and no tag on origin.
- **R24.** Git failing at a step. One table-driven test, one row per step
  that calls git and has no test of its own: a **Git** wrapper returns an
  error that the **Git** table gives no meaning, from that step's method
  (6 `ObjectType`, 7 `IsAncestor`, 8 `TagCommit`, 9 `TagsAt`, 10 `Tags`,
  11 `IsAncestor`). Each row → "git failed at <step>; see the log", with
  the step's lower-case name (`known commit`, `on main`, `new version`,
  `untagged commit`, `successor`, `newer commit`), and no tag on origin.
  Row 15 wraps `Push` the same way: its error goes to step 16, so the row
  asserts step 16's message, "push of v0.4.0 failed" (R22 does step 14).
- **R23.** CLAUDE.md's "Releases" section, parsed with no network: every
  `inputs[<name>]` in its commands is an input of release.yml; the dry-run
  command (step 2) has no `inputs[dry_run]`; the release command (step 4)
  adds exactly `inputs[dry_run]=false`.

**Live checks**, after §1 merges, because the workflow must be on main to
be dispatched. They run in the order L3, L1, L4, L2, and §1 is done only
when L2 passes ("Why").
- **L3.** A dry run of `v0.6.0` at
  b3b4b7abc2dd5490598676573e04ce6ea8958859 is refused with "v0.6.0 does not
  follow v0.3.1; the next version is v0.3.2, v0.4.0 or v1.0.0". This shows
  a refusal surfacing through REST.
- **L1.** A dry run of `v0.4.0` at that SHA returns 200 with a
  `workflow_run_id` (`return_run_details`, in the REST description at
  https://raw.githubusercontent.com/github/rest-api-description/main/descriptions/api.github.com/api.github.com.json,
  read 2026-12-03). The run lists `aghchan` as actor and triggering actor,
  and its annotation reads "would tag v0.4.0 at
  b3b4b7abc2dd5490598676573e04ce6ea8958859".
- **L4.** Three dry runs of `v0.4.0` at that SHA, dispatched within 10
  seconds → the second ends `cancelled`, the first and third succeed, and
  origin has no `v0.4.0`. If the first ends before the third is dispatched,
  none is cancelled and the check is repeated once. If the repeat also
  cancels nothing, L4 is recorded as inconclusive, not failed.
- **L2.** The real run: annotation "tagged v0.4.0 at
  b3b4b7abc2dd5490598676573e04ce6ea8958859".
  `git ls-remote --tags origin v0.4.0 'v0.4.0^{}'` prints the tag and its
  `^{}` line at b3b4b7a. recruiter's
  `go get github.com/aghchan/simplegoapp@v0.4.0` succeeds (connector design
  C2, :1055).

**If L2 fails**, Success is unmet until it passes:
- REST answers 422 to the string `false`: no run. The session reports it,
  and the design reopens (to try `-F 'inputs[dry_run]=false'`, a JSON
  boolean).
- The run becomes a dry run: the same.
- The bot's push is refused: the run reads `release failed` (step 16), and
  the owner decides.

**The evidence a reviewer sees.**
- The `go test -v ./internal/release` output, attached to the §1 PR,
  showing each R id as its own test, each passed and none skipped.
- For L1–L4: the run URLs, their conclusions and annotations, and the
  `ls-remote` output, posted as a comment on the §1 PR.

## Approaches

1. **Picked (owner): a dispatched workflow that tags with `GITHUB_TOKEN`**,
   with its checks in a tested Go program. A session needs only REST
   dispatch.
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

- **§1 Release workflow** (this repo, one PR): `release.yml`, the
  `internal/release` program and its tests, `internal/release/CLAUDE.md`,
  `CLAUDE.md` "Releases" and the BEST_PRACTICES.md §1 line. Tests R1–R24.
  After it merges: L3, L1, L4 and L2, then recruiter's bump to v0.4.0 by
  its flow.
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
- The checks are a Go program, `go run ./internal/release`, not a bash
  script **(designer's call)**. Why: version parts compare as typed
  integers, where bash wraps (`echo $((18446744073709551618))` printed 2,
  bash 5.2.21, 2026-12-03); JSON decodes without `jq`; every step returns
  an error, so a run ends in exactly one outcome; and tests inject fakes
  instead of a fake `gh` on `PATH`. Over: bash (revision 1), which is
  shorter for git plumbing. Accepts: a setup-go step and a longer job,
  still under the 5-minute bound (**release.yml** Bounds).
- The program lives in `internal/release` **(designer's call)**. Why:
  `go test ./...` skips directories starting with "." (`go help packages`,
  go 1.25.0), so code under `.github/` would go untested, and
  plugins/standard sets the precedent of a tested tooling package
  (plugins/CLAUDE.md:13). Over: inline `run:` in the YAML, one file fewer
  but testable only by a live dispatch. Accepts: a `main` package in the
  published module, which `internal/` keeps other modules from importing
  (**BEST_PRACTICES.md §1**).
- Step 1 lets only the repository owner release **(designer's call)**.
  Why: the Dispatch App can dispatch but cannot write contents
  ("Security", Callers), so without the check release.yml would give it
  tag power its access does not.
  Over: naming the App as a release caller and having the owner accept it,
  which keeps the App able to release but makes its Worker key a release
  credential. Accepts: no other writer can release; adding one means
  editing step 1.
- Step 2 refuses a major above 1 **(designer's call)**. Why: go.mod:1 has
  no `/v2`, so a v2 tag is not a usable version of this module, and a
  pushed tag is permanent ("Failure and rollback"). Over: allowing v2 with
  a module-path change, which no consumer asks for. Accepts: a v2 needs a
  change to step 2 and go.mod.
- The version must be the next patch, minor or major of the latest tag
  **(designer's call)**. Why: it catches typos (`v0.40.0`) and skips
  (`v0.6.0` before `v0.5.0`) that "above the latest" lets through, and the
  queued releases go strictly in order (connector design :1121-1158). Over:
  any version above the latest, which allows a deliberate skip but leaves a
  typo permanent. Accepts: no back-port on an older line (v0.3.2 after
  v0.4.0), and a deliberate skip needs a program change.
- The commit must be newer than the latest tag's commit and carry no
  release-shaped tag **(designer's call)**. Why: v0.5.0 on a commit older
  than v0.4.0 drops v0.4.0's changes for anyone upgrading, and a second tag
  on one commit is usually a copied SHA. Over: checking only "on main",
  which is one check fewer. Accepts: an older commit can never be released.
- The `ci` check is the newest `ci` push run on the commit, and the program
  refuses rather than waits **(designer's call)**. Why: other workflows'
  dispatched runs attach to main's head. b3b4b7a carries four failed
  `basetobase-agent` runs while its `ci` run succeeded (REST, 2026-12-03),
  so "every check green" would refuse every release. A waiting job would
  hold the group. Over: polling `ci` inside the job, which saves a
  re-dispatch right after a merge but blocks other releases for `ci`'s
  length. Accepts: a commit with no `ci` run (Base to Base files only,
  ci.yml:5) cannot be tagged, and the caller re-dispatches after `ci` ends.
- The tag is annotated, with the identity and message of step 14
  **(designer's call)**. Why: it records which run made the release and for
  whom, as v0.3.0 and v0.3.1 carry a message. Over: lightweight like
  v0.1.0–v0.2.7, one command fewer but with no record. Accepts: the tagger
  is the Actions bot, not the owner.
- Step 16 reads origin after either push result **(designer's call)**. Why:
  a push can report an error after origin updated the ref, and a "release
  failed" outcome would then hide a tag. Over: verifying only after a
  successful push (revision 1), one `ls-remote` fewer on a failure.
  Accepts: one more git call per failed push.
- The outcome is one annotation, with no step summary **(designer's
  call)**. Why: callers read annotations (CLAUDE.md "Releases" step 3), the
  run page shows the same annotations, and a summary is Markdown that a
  pull request title in the subject could break. Over: a summary with the
  subject, which shows what was tagged on the run page but needs a Markdown
  escape and its tests. Accepts: the run page does not show the subject;
  the tag message does.
- `GITHUB_TOKEN` with only **release.yml**'s `permissions`
  **(designer's call)**. Why: the push and the run read need nothing more,
  and trail-names already pushes with `contents: write`
  (basetobase-trail-names.yml:17-18). Over: a personal access token or App
  token, which could start tag-triggered workflows (none exist) but is a
  secret to hold and rotate. Accepts: the tag push starts no workflow
  (gh-docs:actions/concepts/security/github_token).
- Both actions are pinned by full commit SHA, with the version in a comment
  **(designer's call)**. Why: the job holds `contents: write` and writes
  permanent refs, and a moved major tag would run new code with that power.
  Over: `@v6` like every other workflow here (ci.yml:12-13), which follows
  fixes by itself but trusts whatever v6 points at. Accepts: bumps by hand,
  with no Dependabot, and two pinning styles in the repo.
- R15 asserts only the workflow's risky properties **(designer's call)**.
  Why: a test that copies the whole file fails on harmless edits
  (descriptions, the timeout) and must change in step with it. Over:
  pinning the whole file, which also catches an input rename; R23 catches
  a rename where it breaks callers, in CLAUDE.md's commands. Accepts: a
  description or timeout change passes with no test noticing.
- A test that needs `git` skips only when `CI` is unset **(designer's
  call)**. Why: `ci` runs `go test` without `-v` (ci.yml:21), so a skip
  there would pass green with no release test run. Over: requiring `git`
  everywhere, which fails a local run on a machine without it. Accepts: a
  local run without `git` skips; `ci` never does.
- One `release` concurrency group with the default queue
  **(designer's call)**. Why: pending order is not guaranteed ("Scaling"),
  and the procedure runs one release at a time. Over: `queue: max`, which
  lets up to 100 runs wait, first in first out by the time each started
  waiting, not the time it was dispatched, and "ordering is not guaranteed"
  (https://raw.githubusercontent.com/github/docs/main/data/reusables/actions/actions-group-concurrency.md
  lines 15-18 and 26, read 2026-12-03; the `actions-nga` gate there is
  `fpt: '*'` in data/features/actions-nga.yml). Two dispatches could so run
  v0.6.0 before v0.5.0, and the run would then refuse v0.5.0. Accepts: a
  third dispatch cancels the pending one.
- The program stops at the first refusal **(designer's call)**. Why: later
  checks depend on earlier ones (no ancestry check for an unknown commit),
  and one message per run is what the tests pin. Over: reporting every
  failure at once, which saves a round trip but needs a rule for dependent
  checks. Accepts: two faults take two dispatches.
- The procedure lives in `CLAUDE.md` "Releases" **(designer's call)**. Why:
  every session in this repo reads CLAUDE.md, while BEST_PRACTICES.md is
  app conventions (its §1–§9). Over: a BEST_PRACTICES §10, which is read on
  demand. Accepts: CLAUDE.md grows by about 30 lines.
- recruiter's change is its own part, §2, in recruiter **(designer's
  call)**. Why: it lives in another repository and points at §1's text.
  Over: leaving recruiter's step 2 as is, which keeps sending sessions to a
  tag push they cannot make. Accepts: one commit in a second repository.

**Owner questions**
- Tag ruleset on `refs/tags/v*` restricting updates and deletions, creation
  open, so the workflow is unaffected (proposal: yes; a session can create
  it through `POST repos/aghchan/simplegoapp/rulesets` once the owner
  agrees).

## Left to the builder

- The wording of the `ok:` progress lines, which name checks only.
- The file split inside `internal/release` and its helpers' names, as long
  as `main.go`, `run`, **Git** and **RunsReader** keep their roles.
- How the test server and the fixture helpers are built.

## Design review

Panel: GOAL, BLD, QLT, SCL, INF, SEC, FUN. Why: full design: a workflow that writes permanent release tags, at full length, with no screen.

Round 1:
Pre-check: 12 found, 12 fixed
- GOAL-1 The Success line and goal 4 rest only on post-merge live checks that gate nothing, and their premise can be checked before merge: revised Why
- GOAL-2 The Dispatch App has actions write but only contents read, so release.yml gives it tag power: the anti-goal is reachable: revised Security
- GOAL-3 A push can report failure after the ref landed, leaving a tag on origin under a 'release failed' outcome, and step 15 never checks that case: revised Fit with existing features
- GOAL-4 The tag-ruleset non-goal cites 'an owner question below' that does not exist, so the reach of the anti-goal 'a tag moved or deleted' is open
- GOAL-5 Step 9 accepts and suggests v2.0.0 once the latest is v1.x, although v2 and above is a non-goal and the tag is permanent: revised Fit with existing features
- GOAL-6 No goal asks for the step summary or for the commit subject in it: revised Fit with existing features
- BLD-1 Free choice of tag parsing allows bash integer wraparound to pass the successor check: revised Fit with existing features
- BLD-2 Which commit a tag 'points at', and how SHAs appear in messages, is not stated for steps 7-10: revised Fit with existing features
- BLD-3 Step-summary line format for the dry-run and release outcomes is undefined: revised Fit with existing features
- QLT-1 Bash plus Go-driven fake-gh harness chosen without weighing a Go program: revised Fit with existing features
- QLT-2 New top-level internal/ directory has no stated home in the repo's layout: revised Fit with existing features
- QLT-3 Other places that prescribe the manual tag-and-push flow are not listed or ruled on: revised Fit with existing features
- QLT-4 R15 mirrors release.yml in a second place, so every workflow edit needs two matching edits: revised How we'll know it works
- SCL-1 Hot path 'None' omits the caller's polling calls; no interval or wait bound: revised Scaling
- SCL-2 `per_page=100` bound rests on commit count, and `total_count` is never checked: revised Fit with existing features
- SCL-3 Tag count at 10x and per-tag work in steps 4, 8, 9 and 10 are not stated: revised Scaling
- SCL-4 A pending real release can be cancelled by any later dispatch, guarded only by prose: revised Fit with existing features
- INF-1 No monthly total, and the 10-run load omits the live checks: revised Scaling
- INF-2 Free-tier limits and the private-repo case are unstated: revised Infrastructure and dependencies
- INF-3 Repo-level Actions settings and the tag ruleset are not listed dependencies: revised Infrastructure and dependencies
- INF-4 actions/checkout@v6 is a floating version in a write-token job: revised Infrastructure and dependencies
- INF-5 Script's minimum git, jq and gh versions are not stated: revised Infrastructure and dependencies
- INF-6 GitHub REST API and the session proxy are runtime dependencies the table omits: revised Infrastructure and dependencies
- SEC-1 Dispatch App has actions: write but contents: read; release.yml gives it tag creation, against the anti-goal: revised Security
- SEC-2 Callers omits workflow tokens; ci.yml declares no permissions and the repo's default token permission is unread: revised Security
- SEC-3 The tag-ruleset "owner question below" does not exist; no ruleset protects tags, so nothing enforces the anti-goal
- SEC-4 Version shape has no size bound; bash integers wrap, so an oversized component can pass the successor check: revised Fit with existing features
- SEC-5 Commit subject, GITHUB_REF and tag names go unescaped into the Markdown step summary; a backtick breaks the span: revised Security
- SEC-6 Any workflow, including a fork PR's, can join group `release` and cancel a release; fork-approval setting unread: revised Security
- FUN-1 Anti-goal 'a tag moved or deleted' rests on a no-force push that no committed test would catch regressing: revised How we'll know it works
- FUN-2 R10 cannot fail for a wrong tag sort or for a missing shape filter: revised How we'll know it works
- FUN-3 A COMMIT that is the SHA of a tag object is untested, and step 15 would misreport the release: revised Fit with existing features
- FUN-4 Outcome when step 13's `git tag` or step 15's `ls-remote` itself fails is undefined: revised Fit with existing features
- FUN-5 Failure tests assert less than refusal tests: R13 and R17 skip the exact line and summary, and R12 never exercises a jq failure: revised How we'll know it works
- FUN-6 R-tests skip silently when a tool is missing, and ci's output cannot show 'none skipped': revised How we'll know it works
- FUN-7 L2 is irreversible and the sole proof of two unverified facts, with no stated path if either fails; L4's repeat has no stated end: revised How we'll know it works
- FUN-8 The CLAUDE.md commands that Goals 4 and 5 depend on are checked only once, by hand, and can drift from release.yml: revised How we'll know it works
- FUN-9 Summary line behaviour for odd commit subjects is open: revised Fit with existing features

Round 2:
Pre-check: 11 found, 11 fixed
