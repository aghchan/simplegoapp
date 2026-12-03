# Release tags — Design

- Size: full
- Status: in review
- From: https://claude.ai/code/session_012U8BKMDCPmZpReTXvAzVWm

GitHub docs are cited as `gh-docs:<path>`: https://docs.github.com/en/<path>,
read 2026-12-03 from its source,
raw.githubusercontent.com/github/docs/main/content/<path>.md, because
docs.github.com is unreachable from this environment. Line numbers are the
source file's. Files outside `content/` are cited as `github/docs <path>`,
read the same way. REST facts about this repo were read through `gh api` on
2026-12-03.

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
144108347884). The 404 shows the path is open, not that the session's token
holds `actions: write`; L3 shows that first ("Infrastructure and
dependencies", the sessions' credential).

**Success.** R1–R27 pass in `ci`, none skipped. Then, after §1 merges, a
Claude session runs L3, L1 and L2 with no owner step, and all three pass,
in the order and under the gate rule of "How we'll know it works", Live
checks. The owner's click is never a silent fallback for them.

## Goals, non-goals, anti-goals

- Goals:
  1. A dispatch with `dry_run` false whose checks pass pushes an annotated
     tag on the commit. Done: R2, L2.
  2. Each failed check refuses with its message and creates no tag. Done:
     R3–R12, R18, R27.
  3. A dry run runs every check and creates nothing. Done: R1, R14, L1.
  4. A Claude session can start a run and read its result through REST.
     Done: the premise in "Why", L3, L1 and L2.
  5. The procedure is written here, and recruiter's flow points at it.
     Done: §1, §2, R23.
  6. Every run of the program ends in exactly one outcome line, and no
     outcome misstates what origin holds. Done: R13, R16, R17, R19–R22,
     R24–R26. A workflow run that ends before the program prints its line
     (a cancel, the job's timeout, a lost runner) is covered by CLAUDE.md
     "Releases"'s no-outcome rule.
- Non-goals:
  - GitHub Releases, release notes and changelogs.
  - Pre-release versions (`-rc.1`).
  - v2 and above, which need a `/v2` module path (go.mod:1). Step 3
    refuses them.
  - Tagging on merge.
  - A tag ruleset: a repository setting, outside this design.
  - Bumping consumers automatically.
  - thetraveler's flow, since that repo has no commits yet (2026-12-03).
- Anti-goals:
  - the workflow tagging a commit that is not on main or has no green `ci`
    run, or tagging out of order against the tags origin held at its fetch
    ("Scaling", Check-then-write);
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
| New `internal/release/*_test.go` | **release tests** below | `ci`'s `go test ./... -count=1 -race` (ci.yml:21) runs them, with the fixture builds counted in **release tests** Bounds. |
| New `internal/release/CLAUDE.md` | **internal/release/CLAUDE.md** below | — |
| `CLAUDE.md` | **CLAUDE.md "Releases"** below | — |
| `docs/BEST_PRACTICES.md` §1 | **BEST_PRACTICES.md §1** below | A reader of the layout finds `internal/`. |
| `ci.yml` | Unchanged. Its paths-ignore (ci.yml:5, :7) covers only Base to Base files, so it runs on the new files. Step 13 reads its push runs, and R27 pins its name and push trigger. | Unchanged. |
| `basetobase-*.yml` | Unchanged. Their concurrency groups (basetobase-agent.yml:30, basetobase-ci.yml:20, basetobase-trail-names.yml:21) differ from `release`. Agent runs can write main's Actions cache; release.yml reads no cache ("Security"). | Unchanged. |
| Existing tags | Read, never changed. v0.1.0–v0.2.7 are lightweight. v0.3.0 and v0.3.1 are annotated by the owner. All are on main's history (`git cat-file`, `git merge-base --is-ancestor`, 2026-12-03). Steps 9–12 read both kinds, peeled to their commit. | Unchanged. |
| recruiter `CLAUDE.md:28` | **recruiter CLAUDE.md:28** below. | recruiter sessions dispatch the workflow instead of pushing a tag. |
| Plan files with a tag step: docs/superpowers/plans/2026-08-16-pm-agent-part-a-upstream.md:1125 and 2026-12-03-deploy-readiness.md:165 | Not edited. The one unexecuted tag step is deploy-readiness.md:165 (Task 6 Step 3, tag the merge commit v0.4.0). This design's L2 tags v0.4.0, so after L2 no session executes it. The other plan's tag step is executed history. CLAUDE.md "Releases", loaded into every session here, governs any later tag. | — |

There is no duplication. No release tooling exists: no Makefile target
(Makefile:1-10), no workflow that writes tags and no `internal/`
directory. `grep -rnE 'git tag|git push' .github/workflows/` (2026-12-03)
finds one line: basetobase-trail-names.yml:74, `git push --force origin
"$BRANCH"`, which pushes a branch, not a tag. No `git tag` line exists.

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
  # No Actions cache: runs of pull request code can write main's (internal/release/CLAUDE.md).
  cache-mode: none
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
            cache: false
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
  2. installs go.mod's Go as ci.yml:13-15 does, with setup-go's cache off.
     Its default is on (action.yml:15-17 at v6.5.0, the commit pinned
     above, https://github.com/actions/setup-go/blob/v6.5.0/action.yml,
     read 2026-12-03 from raw.githubusercontent.com), so `cache: false`
     skips its restore and save. The workflow's `cache-mode: none` gives
     the job's token no cache access at all ("Security", Go cache, has the
     working and the lines);
  3. runs the **release program**.
- Fails:
  - The program's exit 1 fails the run (L3).
  - A dispatch while one run holds the group and another is pending
    cancels the pending run (Scaling's Concurrency bullet) (L4).
  - A run that outlives `timeout-minutes` is cancelled with no outcome
    line ("Failure and rollback"). The program's own deadlines end it
    first (**release program** Bounds). No committed test, because the job
    timeout is GitHub's behaviour; R26 keeps the program inside it.
- Bounds: 5 minutes, for a checkout of a 1.14 MiB pack
  (`git count-objects -vH`, 2026-12-03), setup-go, a cold build of one
  package that imports only the standard library, one fetch, one REST read,
  one push and one `ls-remote`. setup-go took 19 s, 20 s and 26 s in
  `ci`'s verify jobs 144043513435, 144073704913 and 144068629245 on
  2026-12-03 (step timings from `actions/runs/<id>/jobs`). The cold build
  is in "Scaling", Cost.
- Applies: only to `workflow_dispatch`. The workflow must be on the default
  branch to be dispatched (gh-docs:actions/reference/workflows-and-actions/events-that-trigger-workflows#workflow_dispatch).
- Tests:
  - R15 pins its risky properties, the cache settings included.
  - R25 runs the program with the names of its `env` block.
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
    environment once with `readInputs(os.Getenv)`. It builds the real
    **Git** with `newGit(dir)` for its working directory and the real
    **RunsReader** with
    `newRunsReader(&http.Client{Timeout: httpTimeout}, apiURL, repo, token)`
    from those inputs. It calls `run` with a context that ends
    `runDeadline` from now, prints the outcome's line on stdout and exits with the
    outcome's code. stdout is the stream the runner reads workflow commands
    from (gh-docs:actions/reference/workflows-and-actions/workflow-commands
    line 59).
  - `readInputs(getenv func(string) string) inputs` returns the raw
    strings, empty for an unset variable. It checks nothing; the steps do.
  - `run(ctx, in inputs, git Git, gh RunsReader) outcome` does the steps
    below in order. Each step returns a refusal, a failure or nothing, so
    `run` returns exactly one outcome by construction.
  - The package's other files hold the steps, the parsed version, the
    successor list and `escape`.

  The four outcomes, each one annotation line on stdout:

  | Outcome | Line | Exit |
  |---|---|---|
  | Refusal, from an input or policy check | `::error title=release refused::<message>` | 1 |
  | Failure, from a git, network or runner error | `::error title=release failed::<message>` | 1 |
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
  - Every `release failed` message names origin's state. Steps 1–15 write
    nothing to origin, so a failure there ends with or holds
    `origin unchanged`. Step 17's messages say what `ls-remote` showed, or
    that it could not be read.
  - Before the outcome, the program writes `ok: <check>` progress lines that
    name the check, never a value. It writes no step summary. The commit's
    subject appears only in the tag message.
  - Annotations can be read through REST
    (`check-runs/<job id>/annotations`, read 2026-12-03 for job
    144108347884).
- Inputs, from the environment, read once by `readInputs`:
  - `VERSION`, `COMMIT`, `DRY_RUN` and `GITHUB_TOKEN`, from
    **release.yml**.
  - `GITHUB_ACTOR`, `GITHUB_TRIGGERING_ACTOR`, `GITHUB_REPOSITORY_OWNER`,
    `GITHUB_REF`, `GITHUB_REPOSITORY`, `GITHUB_SERVER_URL`,
    `GITHUB_API_URL` and `GITHUB_RUN_ID`, set by the runner
    (gh-docs:actions/reference/workflows-and-actions/variables#default-environment-variables).

  `VERSION` and `COMMIT` appear in a message only after their shape checks
  (steps 3–4). `GITHUB_REF` appears in step 5's message as given, escaped
  like every value. The actors and the token never appear. Step 2 names an
  empty variable, never a value.
- Does, in order, stopping at the first refusal or failure:
  1. **Caller.** Refused, "release runs only for the repository owner",
     when `GITHUB_REPOSITORY_OWNER` is empty, when `GITHUB_ACTOR` or
     `GITHUB_TRIGGERING_ACTOR` is empty, or when either actor differs from
     the owner. "Security" says why.
  2. **Runner environment.** Failed, "runner variable <NAME> is empty;
     release.yml or the runner sets it; origin unchanged", naming the first
     empty one of `GITHUB_REPOSITORY`, `GITHUB_TOKEN`, `GITHUB_API_URL`,
     `GITHUB_SERVER_URL` and `GITHUB_RUN_ID`. Steps 13 and 15 use them, so
     none reaches a request or a tag message empty.
  3. **Version shape.** `VERSION` must match
     `^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`, and each part
     must parse with `strconv.ParseUint(part, 10, 64)`. Otherwise, an
     overflow included: "version is not vMAJOR.MINOR.PATCH". Then the major
     must be 0 or 1. Otherwise: "v2 and above need a /v2 module path
     (go.mod:1)". A name that matches, parses and has a major of 0 or 1 is
     *release-shaped*. Steps 10–12 skip every other tag name, so a tag
     with a major of 2 or more is skipped like one whose part overflows.
  4. **Commit shape.** `COMMIT` must match `^[0-9a-f]{40}$`. Otherwise:
     "commit is not a full 40-character lowercase SHA".
  5. **Branch.** `GITHUB_REF` must be `refs/heads/main`. Otherwise: "the
     release runs on main, not <GITHUB_REF>".
  6. **Fetch.** `Fetch`. If it fails: failed, "could not fetch main and
     tags from origin; origin unchanged".
  7. **Known commit.** `ObjectType(<commit>)` must find a `commit`.
     Refused, "<commit> is not a commit in this repository", for an
     unknown object, a tag object, a tree or a blob.
  8. **On main.** If `IsAncestor(<commit>, origin/main)` is false: "commit
     <commit> is not on main's history".
  9. **New version.** If `TagCommit(<version>)` finds the tag: "<version>
     already exists at <its commit>", the tag peeled to its commit.
  10. **Untagged commit.** If `TagsAt(<commit>)` holds a release-shaped
      tag: "commit <commit> already carries <tag>", naming the highest when
      it holds several. Other `v*` names on the commit are ignored.
  11. **Successor.** `Tags()` lists every `v*` tag with its commit,
      lightweight and annotated alike, in one call. The latest is the
      release-shaped tag with the highest major, then minor, then patch,
      compared as numbers. Its successors are the next patch (patch + 1),
      the next minor (minor + 1, patch 0) and the next major (major + 1,
      minor and patch 0), keeping only those whose major is 0 or 1 and
      none of whose parts passes 18446744073709551615 (`math.MaxUint64`).
      The version must be one of them. Otherwise: "<version> does not
      follow <latest>; the next version is <list>". The list is `a` for one
      successor, `a or b` for two and `a, b or c` for three, in the order
      above: after v0.3.1 it is "v0.3.2, v0.4.0 or v1.0.0", after v1.2.3
      "v1.2.4 or v1.3.0". With no successor the message is "<version> does
      not follow <latest>; no next version exists after <latest>". With no
      release-shaped tag, steps 11 and 12 are skipped.
  12. **Newer commit.** If `IsAncestor(<latest's commit>, <commit>)` is
      false: "commit <commit> is not newer than <latest> (<latest's
      commit>)".
  13. **ci green.** `Runs(<commit>)`, then:
      - an error: failed, "could not read ci's runs for <commit>; origin
        unchanged";
      - `total_count` above 100: "more than 100 ci push runs on <commit>";
      - no run: "no ci push run on <commit>";
      - the newest run by `created_at` is not `completed`: "ci on <commit>
        is <status>; dispatch again when it ends";
      - its conclusion is not `success`: "ci on <commit> concluded
        <conclusion>: <html_url>". A null conclusion is not success and is
        written `null`.
  14. **Dry run.** If `DRY_RUN` is anything but the exact string `false`,
      return the dry-run outcome.
  15. **Tag.** `Subject(<commit>)` gives the subject. It is trimmed of
      surrounding whitespace, made valid UTF-8 (`strings.ToValidUTF8`,
      writing U+FFFD), then `(no subject)` if empty, or else cut to its
      first 200 runes. The message is these bytes, ending with exactly one
      `\n`:
      ```
      <version>: <subject>

      Released by <run URL> for <GITHUB_REPOSITORY_OWNER>.
      ```
      The run URL is
      `<GITHUB_SERVER_URL>/<GITHUB_REPOSITORY>/actions/runs/<GITHUB_RUN_ID>`
      (gh-docs variables, as above). Then `Tag(<version>, <commit>,
      <message>)`, and `TagObject(<version>)` reads the SHA of the tag
      object this run created, for step 17.
  16. **Push.** `Push(<version>)`, never with `--force`. Its error is kept
      for step 17.
  17. **Verify**, after either push result, on a fresh `verifyDeadline`
      context taken from `context.Background()`, so it still reports when step 16 used up
      the run's deadline. `RemoteTag(<version>)` gives origin's ref object
      and its commit:
      - this run's tag object, at the commit: the release outcome. If step
        16 reported an error, the message reads `tagged <version> at
        <commit>; push reported an error, but origin has <version> at
        <commit>; next: go get github.com/aghchan/simplegoapp@<version> in
        each consumer`.
      - another object at the commit: failure, "origin's <version> points
        at <commit> but is not this run's tag; origin keeps it".
      - another commit: failure, "origin's <version> points at <other>, not
        <commit>".
      - no tag: failure, "push of <version> failed; origin has no
        <version>".
      - `RemoteTag` fails: failure, "could not verify origin's <version>;
        check `git ls-remote --tags origin <version> '<version>^{}'`".

  Any other error from **Git** in steps 7–12 and 15, an exit its table
  gives no meaning, is a failure: "git failed at <step>; origin unchanged;
  see the log", naming the step in lower case (for step 15, "git failed at
  tag; origin unchanged; see the log"). git's own error is above it in the
  log. A stalled call ends at its deadline (Bounds) with an error, which
  gives its step's message as any other error would.
- Fails: each refusal and failure above. Nothing is retried: R12 asserts
  exactly one request in the server's log on each failure row, and R16
  exactly one `Fetch` call. Steps 1–15 write nothing to origin (each
  refusal and failure test asserts origin's tags, "How we'll know it
  works"); step 15 writes only the runner's local tag.
- Bounds:
  - The shapes bound `VERSION` and `COMMIT`. `ParseUint` bounds each part
    to 64 bits, and no successor past `math.MaxUint64` is computed, so no
    compare or increment wraps. A tag whose part overflows is not
    release-shaped.
  - One REST read per run, against `GITHUB_TOKEN`'s 1,000 requests per hour
    per repository (gh-docs:rest/using-the-rest-api/rate-limits-for-the-rest-api).
  - `per_page=100` covers every `ci` push run of one commit. `ci` runs on
    push to main only (ci.yml:3-4), and a re-run is another attempt of the
    same run (`run_attempt`, in the REST description under Sources). So a
    commit has one push run per push of it as main's head. When
    `total_count` says otherwise, step 13 refuses rather than guess.
  - The REST body is read through `io.LimitReader` at 4 MiB; a longer body
    is step 13's "could not read" failure. One run object is 13,669 bytes
    (R1's request for b3b4b7a, read by the SCL reviewer through `gh api`,
    2026-12-03), so 100 runs are about 1.4 MB.
  - Steps 10 and 11 make one git call each, whatever the number of tags.
  - The subject is at most 200 runes.
  - Deadlines. All four are chosen caps. Only the setup and the cold build
    are measured, at about 46 s ("Scaling", Cost); the git calls, the REST
    read and the push are not.
    - `runDeadline`, 4 minutes, set by `main` for `run`: it leaves 254 s of
      the job's 5 minutes after the measured 46 s.
    - `gitDeadline`, 60 s a git call, derived from the context the **Git**
      is given: well inside `runDeadline`, so a stalled call ends before it.
    - `httpTimeout`, 30 s, the HTTP client's timeout: well inside
      `runDeadline`, for one read of at most 4 MiB.
    - `verifyDeadline`, 30 s from `context.Background()`, for step 17: well
      inside `runDeadline`, and fresh so that step 17 still reports after
      step 16 used up the run's.

    So one stalled call ends within 60 s, and the 4 minutes bound several.
    Only stalls that use the whole 4 minutes, then a slow step 17, can reach
    the job's timeout, and that run ends with no outcome line ("Failure and
    rollback").
- Applies: every run, dry or not.
- Tests:

  | Step | Test |
  |---|---|
  | 1 | R18 |
  | 2 | R18 |
  | 3 | R3 |
  | 4 | R4 |
  | 5 | R5 |
  | 6 | R16; a stall R26 |
  | 7 | R6; a git failure R24 |
  | 8 | R7; a git failure R24 |
  | 9 | R8; a git failure R24 |
  | 10 | R9; a git failure R24 |
  | 11 | R10; a git failure R24 |
  | 12 | R11; a git failure R24 |
  | 13 | R1 (the request), R12 and R27 (the workflow it reads); a stall R26 |
  | 14 | R1 and R14 |
  | 15 | R2; git failures R22 and R24 |
  | 16 | R2; its failure R13 and R19; a git failure R24; a stall R26 |
  | 17 | R2, R13, R17, R19, R20 and R21 |
  | `main` | R25 |
  | `escape` | R5's escaping rows |

  Every test asserts its outcome line exactly.
- Sources: the run list takes `head_sha` and `event`, and its response
  requires `total_count` and `workflow_runs`; a run has a nullable
  `conclusion` and a `run_attempt`, "higher if the workflow was re-run"
  (https://raw.githubusercontent.com/github/rest-api-description/main/descriptions/api.github.com/api.github.com.json,
  read 2026-12-03). b3b4b7a's `ci` push run 47054290662 read back `success`
  through them.

**Git** (in `internal/release`, the interface `run` uses for git)
- Is: an interface. Every method takes `ctx` first. The real one, built
  with `newGit(dir string)`, runs `exec.CommandContext(ctx, "git", args...)`
  with `cmd.Dir` set to `dir`, an argument array with no shell, and passes
  git's stderr to the log. Each call gets a `gitDeadline` context (**release
  program** Bounds, Deadlines) derived from the one it is given, and `cmd.WaitDelay` is set so a killed git's children
  cannot hold `Wait` open (`go doc os/exec.Cmd`, go 1.25.0, read locally
  2026-12-03). Tests pass the clone's directory, so none changes the
  process's working directory, and tests may run in parallel. Its methods
  and the git each runs:

  | Method | git |
  |---|---|
  | `Fetch(ctx)` | `fetch --force origin +refs/heads/main:refs/remotes/origin/main +refs/tags/*:refs/tags/*` |
  | `ObjectType(ctx, sha) (typ string, found bool, err error)` | `cat-file -t <sha>`: exit 0 gives the type, found; exit 128 is an unknown object, not found and no error; any other exit, or git failing to start, is an error |
  | `IsAncestor(ctx, a, b)` | `merge-base --is-ancestor <a> <b>`: exit 0 is true, 1 is false |
  | `TagCommit(ctx, name)` | `rev-parse --verify --quiet refs/tags/<name>^{commit}`: exit 1 means no such tag |
  | `TagsAt(ctx, commit)` | `tag --points-at <commit> --list v*` |
  | `Tags(ctx)` | `for-each-ref --format=%(refname:strip=2) %(objectname) %(*objectname) refs/tags/v*`: a tag's commit is the third field, or the second for a lightweight tag |
  | `Subject(ctx, commit)` | `log -1 --format=%s <commit>` |
  | `Tag(ctx, version, commit, message)` | `tag -a --cleanup=verbatim -F - <version> <commit>`, the message on stdin, with `GIT_COMMITTER_NAME=github-actions[bot]` and `GIT_COMMITTER_EMAIL=41898282+github-actions[bot]@users.noreply.github.com` in its environment |
  | `TagObject(ctx, name)` | `rev-parse --verify refs/tags/<name>`: the tag object's SHA |
  | `Push(ctx, version)` | `push origin refs/tags/<version>` |
  | `RemoteTag(ctx, version) (object, commit string, err error)` | `ls-remote --tags origin refs/tags/<version> refs/tags/<version>^{}`: the object is the tag line's SHA; the commit is the `^{}` line's SHA, or the tag line's for a lightweight tag; no line means origin lacks it, and both are empty |

- Inputs: values that passed their shape checks, so no argument starts
  with `-`. The message goes on stdin, never in an argument.
- Does: one git process per call.
- Fails: a non-zero exit that its row does not give a meaning, a failure to
  start, or a deadline returns an error, which `run` turns into its step's
  failure (R22, R24, R26).
- Bounds: one process per call, each within `gitDeadline` (**release
  program** Bounds, Deadlines). `TagsAt` and `Tags()`
  are one call each, whatever the tag count. A real run starts 12 git
  processes; three of them (`Fetch`, `Push`, `RemoteTag`) reach origin. A
  dry run starts 7.
- Applies: every run. Tests wrap it to inject one failure or one stall.
- Tests: every test that calls `run` or the program runs the real git. R20,
  R21, R22, R24 and R26 wrap `Push`, `RemoteTag`, `Tag`, `Subject`,
  `TagObject`, `Fetch` and the methods of steps 7–12.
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
  - For a lightweight tag, `ls-remote` with both patterns printed only the
    tag line, the commit's SHA. `rev-parse --verify refs/tags/<name>`
    printed an annotated tag's object SHA. With `GIT_COMMITTER_NAME` set in
    the environment, `-c user.name=…` did not change a new tag's tagger,
    and setting the name and email in the environment did (git 2.43.0, run
    locally 2026-12-03). The test fixture sets that variable (**release
    tests**), so `Tag` sets its identity the same way.
  - The identity is basetobase-trail-names.yml:68-69's.

**RunsReader** (in `internal/release`, the interface `run` uses for `ci`'s
runs)
- Is: an interface with `Runs(ctx, commit) (runs, error)`. `runs` holds
  `total_count` and, per run, `status`, `conclusion` (nullable),
  `created_at` and `html_url`. The real one, built with
  `newRunsReader(client *http.Client, apiURL, repo, token string)`, sends
  one GET with that client to
  `<apiURL>/repos/<repo>/actions/workflows/ci.yml/runs?head_sha=<commit>&event=push&per_page=100`,
  with `Authorization: Bearer <token>` and
  `Accept: application/vnd.github+json`. It uses no `gh` and no `jq`.
- Inputs: the commit after step 7. `main` passes `GITHUB_API_URL`,
  `GITHUB_REPOSITORY`, `GITHUB_TOKEN` and a client with `httpTimeout`.
  Tests pass an `httptest` server's URL, and R26 a client with a short
  timeout.
- Does: sends the request, reads the body through `io.LimitReader` at
  4 MiB, and decodes it with `encoding/json`.
- Fails: a request error or timeout, a status other than 200, a body over
  4 MiB or one that does not decode, or a missing or null `workflow_runs`
  returns an error. Step 13 fails with "could not read ci's runs for
  <commit>; origin unchanged". Nothing is retried (R12).
- Bounds: one request per run, within `httpTimeout` (**release program**
  Bounds, Deadlines) and 4 MiB.
- Applies: step 13 only.
- Tests: R1 checks the request; R12 the errors and the runs; R26 a server
  that never answers; R27 the workflow it names.
- Sources: the REST description, as in **release program** Sources;
  `GITHUB_API_URL` is a runner variable (gh-docs variables, as above).

**release tests** (in `internal/release/*_test.go`)
- Is: Go tests R1–R27 in package `main`, one test function per R id. They
  run the real `git` with `os/exec`, as
  plugins/standard/standard_test.go:36-57 runs its hook. They serve the
  runs JSON with `net/http/httptest`, and parse YAML with
  `gopkg.in/yaml.v3` for R15, R25 and R27.
- Inputs:
  - `TestMain` isolates git from the machine: `GIT_CONFIG_NOSYSTEM=1`,
    `GIT_CONFIG_GLOBAL` at an empty file, and fixed `GIT_AUTHOR_NAME`,
    `GIT_AUTHOR_EMAIL`, `GIT_AUTHOR_DATE`, `GIT_COMMITTER_NAME`,
    `GIT_COMMITTER_EMAIL` and `GIT_COMMITTER_DATE`. The program's git
    calls inherit them.
  - A bare `origin` whose `main` holds commits A ← B ← C, with an annotated
    `v0.3.1` on A, and a branch commit S off B that is not on main.
  - A clone of it, whose directory is passed to `newGit`.
  - An `httptest` server that answers the runs path with the row's JSON
    and logs each request's path, query and `Authorization` header.
  - The runner's variables, with `GITHUB_REF=refs/heads/main`, the same
    login in `GITHUB_REPOSITORY_OWNER`, `GITHUB_ACTOR` and
    `GITHUB_TRIGGERING_ACTOR`, and `GITHUB_API_URL` at the server.
  - Variants, each named by its test: no tags (R10); `v0.3.1` on B (R11);
    `v0.9.0` and `v0.10.0` on B (R9, R10); `v0.4.0-rc.1`, `v1.0.0-beta`,
    `v0.3` and `v2.0.0` on C (R9, R10); a lightweight `v0.3.2` on B (R10);
    `v1.2.3` on B (R3, R10); `v0.3.18446744073709551615` on B (R10); a
    `pre-receive` hook that rejects every tag (R13); an unreachable origin
    (R16); and a `post-receive` hook that runs
    `git update-ref refs/tags/v0.4.0 <B>`, a lightweight rival (R17).
  - Hooks are `#!/bin/sh` scripts written with mode 0755; `sh` is on
    `ubuntu-latest`.
- Does: per test or table row:
  1. takes its fixture. A row that ends before step 15, or runs with
     `DRY_RUN` other than `false`, writes nothing a later row would see: a
     fetch from an unchanged origin moves no ref. So those rows share one
     fixture per variant, built once with `sync.Once` under a directory
     `TestMain` makes and removes, and run one after another. A row that
     reaches step 15 with `DRY_RUN=false` builds its own under
     `t.TempDir()`, because step 15 writes a local tag and most such rows
     push. Tests that share no fixture call `t.Parallel()`;
  2. builds the inputs with `readInputs` from a map of the row's
     variables;
  3. calls `run` once with a `runDeadline` context (R26: a short one), the real
     **Git** or a wrapper that injects one failure or stall, and the real
     **RunsReader**; R25 runs the built program instead;
  4. asserts what "How we'll know it works" lists.
- Fails: a test that needs `git` skips, naming it, only when the `CI`
  variable is unset. With `CI` set, as on every runner
  (gh-docs:actions/reference/workflows-and-actions/variables, `CI` "Always
  set to `true`"), a missing `git` fails the test. `go` is always there.
  Any other failure fails `go test`.
- Bounds:
  - No network beyond the loopback server, since origin is a local path.
    Every file stays under the shared directory or `t.TempDir()`.
  - 28 fixture builds: 9 shared (the base and eight read-only variants)
    and 19 rows that build their own (R2 seven, R13, R17, R19 two, R20,
    R21, R22, R24 three, R25 one, R26 one). One build of this shape took
    0.46 s (the SCL reviewer's local measure, 2026-12-03), so 28 take
    about 13 s run one after another (28 × 0.46 s = 12.9 s), and
    `t.Parallel()` overlaps the 19.
  - A fresh build per row would be 105 builds, one for each row that runs
    the program: R1 1, R2 7, R3 10, R4 4, R5 3, R6 4, R7 1, R8 1, R9 3,
    R10 18, R11 1, R12 12, R13 1, R14 5, R16 1, R17 1, R18 12, R19 2,
    R20 1, R21 1, R22 1, R24 9, R25 3 and R26 3. R15, R23 and R27 read
    files, and two rows each of R5 and R10 call `escape` or the successor
    list directly. 105 × 0.46 s is about 48 s. `ci`'s test
    step took 76 s, 79 s and 101 s (`go test ./... -count=1 -race`, jobs
    144043513435, 144073704913 and 144068629245, step timings,
    2026-12-03).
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

0. One release at a time: read `actions/workflows/release.yml/runs?per_page=10`
   every 30 s until every run's `status` is `completed`, for at most 10
   minutes; past that, stop and report to the owner.
1. Wait for `ci`'s push run on the commit to succeed.
2. Dry run: `gh api repos/aghchan/simplegoapp/actions/workflows/release.yml/dispatches
   -f ref=main -f 'inputs[version]=vX.Y.Z' -f 'inputs[commit]=<full SHA>'
   -F return_run_details=true`.
3. Poll `actions/runs/<workflow_run_id>` every 10 s until `completed`, for
   at most 10 minutes; past that, stop and report the run URL to the owner.
   Then read `check-runs/<job id>/annotations` (job ids from
   `actions/runs/<id>/jobs`): a `would tag` notice, a `release refused`
   error naming the check, or a `release failed` error saying what origin
   holds.
4. Release: step 2 with `-f 'inputs[dry_run]=false'` added, then step 3.
   Its notice reads `tagged vX.Y.Z at <SHA>`.
5. Bump each consumer in the same session (recruiter CLAUDE.md, "Where code lives").

- A completed run with no annotation titled `release…` (cancelled, timed
  out, runner lost) may have pushed its tag before it ended. Run
  `git ls-remote --tags origin vX.Y.Z 'vX.Y.Z^{}'` before anything else: a
  `^{}` line at the commit means it is released; no output means dispatch
  again.
- On a 403 or 429 from GitHub's rate limit, stop and report to the owner.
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
  - A command that does not work as written: L3 runs step 0 first, L1 runs
    steps 2–3 and L2 runs step 4, verbatim. R23 ties its input names to
    **release.yml**.
  - A reader who skips step 1 gets step 13's refusal (R12).
  - A reader who skips step 0 can lose a pending run to a cancel (L4). The
    no-outcome rule covers that run.
- Bounds: about 35 lines. A session's polling is bounded by steps 0 and 3;
  its call count is in "Scaling".
- Applies: every release once §1 has merged.
- Tests: R23, L3, L1, L2 and L4.
- Sources:
  - `return_run_details` returns `workflow_run_id`, `run_url` and
    `html_url` (the REST description above, read 2026-12-03). The run list
    returns the newest runs first: `actions/workflows/ci.yml/runs?per_page=10`
    read back ten runs, newest `created_at` first, through `gh api` on
    2026-12-03. A run waiting on its concurrency group is `pending`
    (gh-docs:actions/reference/workflows-and-actions/workflow-syntax#concurrency),
    so step 0 waits for it.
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
  - A 403 or 429 is how GitHub answers a request past the rate limit
    (gh-docs:rest/using-the-rest-api/rate-limits-for-the-rest-api line 110).
  - The `ls-remote` patterns are **Git**'s Sources.
  - `retract`: https://go.dev/ref/mod#go-mod-file-retract (see "Failure and
    rollback").

**internal/release/CLAUDE.md** (in `internal/release/CLAUDE.md`)
- Is: the file below, in the style of pkg/linear/CLAUDE.md:1-8 (a title,
  what the package is, then its contracts):
  ```
  # internal/release — the release program

  This repo's own tooling, run by .github/workflows/release.yml. It is not
  framework code: the Service pattern and the composition-root rule
  (CLAUDE.md:22-24 and :33-34, docs/BEST_PRACTICES.md:43-44) govern app code
  built on the framework, not this program. `main` reads the environment
  once and builds the real types with `newGit(dir)` and
  `newRunsReader(client, apiURL, repo, token)`.

  ## Invariants

  - `run` returns exactly one of four outcomes, each with a fixed line and exit code: refused 1, failed 1, dry run 0, released 0.
  - Steps before the push write nothing to origin; every `release failed` line names origin's state.
  - Nothing is retried.
  - Verify runs after either push result, on its own context.
  - Deadlines are the constants `runDeadline`, `gitDeadline`, `httpTimeout` and `verifyDeadline` in main.go. Keep release.yml's `timeout-minutes` above `runDeadline` plus setup.
  - Never turn the Actions cache on: release.yml keeps `cache-mode: none` and setup-go's `cache: false`.
  - Inputs reach the program through `env` only, never `${{ }}` in `run:`.
  - Print an input only after its shape check; every outcome line goes through `escape`.
  - Never add `--force` or a delete path to the push; R19 fails if you do.
  - Step 13 reads ci.yml's push runs on main; R27 fails if ci.yml's name or push trigger changes.
  - Bump the pinned action SHAs in release.yml by hand: no Dependabot runs here.

  ## Adding a step

  - Give it one message and one R test.
  - Document each new `Git` method's git command and exit meanings on the method.
  - Add its R24 row with the step's lower-case name.
  - Add its row to the step → test table in `run`'s comment.
  - When the inputs change, change CLAUDE.md "Releases" and R23 with them.
  ```
- Inputs: None, because it is guidance for whoever edits the directory.
- Does: holds what an editor of the program needs, as CLAUDE.md:35-36 asks
  of every directory that embodies a pattern. The **Git** table and the
  step → test table above live on in the code, as `Git`'s method comments
  and `run`'s comment, so the checklist points at them.
- Fails: None, because nothing runs it. A breach of its rules fails R15
  (`env`, the cache settings), R3 or R5 (`escape`), R19 (`--force`) or R27
  (ci.yml).
- Bounds: about 30 lines, one rule per bullet.
- Applies: any change under `internal/release/` or to `release.yml`.
- Tests: None committed, because it is prose. R3, R5, R15, R19, R26 and R27
  pin the behaviours its lines protect.
- Sources: as cited.

**BEST_PRACTICES.md §1** (in `docs/BEST_PRACTICES.md`, "Rules of thumb",
after :43-44)
- Is: one bullet:
  ```
  - `internal/` holds this repo's own tooling; app code and consumers never
    use it. `internal/release` is the release program.
  ```
- Inputs: None, because it is prose.
- Does: tells a reader of the layout where `internal/` fits.
- Fails: None, because nothing runs it.
- Bounds: two lines.
- Applies: readers of §1.
- Tests: None, because it is prose.
- Sources: §1 (BEST_PRACTICES.md:15-44) lists only main.go, config.yml,
  app/, domain/ and pkg/.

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
  - The measured parts of a run are about 46 s. In `ci`'s slowest verify
    job, 144068629245, set up job took 1 s, checkout 6 s and setup-go 26 s
    (step timings from `actions/jobs/<id>`, read 2026-12-03). With the
    cache off, the program builds cold: a standard-library program
    importing net/http, os/exec, encoding/json, regexp and strconv took
    about 12.5 s cold (the SEC reviewer's local measure, go 1.24.7,
    2026-12-03), where `ci`'s warm `go build ./...` took 3 s. The git
    calls, the REST read and the push are unmeasured, so the cap is the
    bound.
  - 5 minutes × 19 runs is 95 minutes a month, and × 190 at 10x is 950.
- **Hot path.** The caller's polling (CLAUDE.md "Releases").
  - Step 0 reads one run list every 30 s, for at most 10 minutes: 1 read
    when the group is idle, at most 20 when it waits. Step 3 polls the
    session's own run every 10 s, for at most 10 minutes: at most 60
    reads. "At most 10 minutes" is the job's 5-minute cap (**release.yml**
    Bounds) plus up to 5 minutes pending behind a run that holds the group
    (see Concurrency).
  - A dispatch costs its caller at most 20 step-0 reads, 1 dispatch, 60
    run reads, 1 jobs read and 1 annotations read: 83 calls, or 64 when
    the group is idle. A release is two dispatches.
  - A session polling its run sends 6 calls a minute, 360 an hour. A
    session waiting at step 0 sends 2 a minute, 120 an hour.
  - The limit is per user: every session and tool on the same token draws
    on one budget ("All of these requests count towards your personal rate
    limit", github/docs data/reusables/rest-api/primary-rate-limit-authenticated-users.md
    line 3). This session's token reads `core.limit` 15000
    (`gh api rate_limit`, 2026-12-03). N sessions waiting at step 0 cost
    120 × N calls an hour, plus 360 for the session whose run holds the
    group. 10 waiters cost 1,560 an hour, about 10% of 15,000, and the
    budget runs out only past 120 waiters. The same budget pays for
    everything else those sessions do, so a 403 or 429 stops the caller,
    who reports to the owner (CLAUDE.md "Releases").
  - Inside a run: four outbound calls (the fetch, one REST read, the push
    and step 17's `ls-remote`, which runs after a push error too) and 12
    git processes in all (**Git** Bounds). The REST body is at most 4 MiB
    (**release program** Bounds).
- **Tags.** 12 on origin today (`gh api repos/aghchan/simplegoapp/tags`,
  2026-12-03; 13 in this clone, with its local `v0.4.0`). We assume 4 a
  month: the 12 tags and the 3 queued releases are 15 over 110 days
  (2026-08-15 to 2026-12-03, 3.6 months), 4.2 a month. The history is a
  burst of 12 in four days and nothing since, so this is an assumption,
  not a forecast. That gives about 60 within a year (12 + 4 × 12). Steps 10
  and 11 list tags in one git call each, so a run's git calls do not grow
  with the tag count.
- **Concurrency.**
  - **release.yml**'s `concurrency` lets one run hold the group. One more
    run waits as pending. A newer dispatch cancels the pending one and
    takes its place, and pending order is not guaranteed
    (gh-docs:actions/reference/workflows-and-actions/workflow-syntax#concurrency).
  - So the procedure is one release at a time. The successor check refuses
    an out-of-order run in any case.
- **Check-then-write.** Step 9 checks the tag name, then step 16 pushes it.
  The push without `--force` guards the name: git refuses to replace a tag
  on the remote (**Git** Sources), and step 17 then says what origin holds
  (R19). Steps 11 and 12 read the tags of step 6's fetch. Another writer,
  such as the owner's hand flow, could push a higher tag between step 6 and
  step 16, a window of seconds, and this run's tag would land below it.
  The workflow's own runs cannot do this to each other (Concurrency), and
  the window is accepted ("Decisions").
- **What breaks first.** A dispatch while one run holds the group and
  another is pending. The pending run is cancelled, which is visible as
  `cancelled`, and it makes no tag (L4). CLAUDE.md "Releases" step 0 keeps
  a session out of a busy group, and its no-outcome rule covers a run
  that was lost.

## Infrastructure and dependencies

| Item | Version or source | Cost |
|---|---|---|
| GitHub Actions, `ubuntu-latest` | Already used by every workflow here (ci.yml:10) | $0: this repo is public (REST, 2026-12-03), and standard hosted runners are free in public repositories (gh-docs:billing/concepts/product-billing/github-actions, "Included compute usage and storage"). If it went private, minutes would meter against the owner's plan: $12 a month included on GitHub Free and $18 on Pro, at $0.006 a minute for a standard Linux runner (same page). The first month's 95 minutes would cost $0.57, and 950 at 10x $5.70, inside either amount. The workflow is revisited if the visibility changes. |
| `actions/checkout` | Pinned in **release.yml**: the commit of v6.1.0, which `v6` also points at (`git ls-remote https://github.com/actions/checkout 'refs/tags/v6*'`, 2026-12-03; this session's proxy refuses `gh api` for that repository). Pinned by SHA because the job holds `contents: write` and writes permanent refs. The repo has no dependabot.yml (.github/ holds only workflows/, 2026-12-03), so bumps are by hand (**internal/release/CLAUDE.md**). | $0 |
| `actions/setup-go` | Pinned in **release.yml**: the commit of v6.5.0, which `v6` also points at (the same read on https://github.com/actions/setup-go). Pinned and bumped as checkout. Its cache is off ("Security"). | $0 |
| Actions cache | Not used: release.yml sets `cache-mode: none` and setup-go's `cache: false`. So the repository's 10 GB cache allowance (gh-docs:billing/concepts/product-billing/github-actions line 51) and its usage, which this session cannot read (`actions/cache/usage` → 403, 2026-12-03), do not bear on a release. The cost is a cold build ("Scaling", Cost). | $0 |
| Go | go.mod:3's `go 1.25.0`, installed by setup-go from `go-version-file` | $0 |
| `git` | The image's, and the only tool the program takes from it: Git 2.56.1 on `ubuntu-latest`, Ubuntu 26.04 image 20261122.9.1 (https://github.com/actions/runner-images/blob/main/README.md and https://github.com/actions/runner-images/blob/main/images/ubuntu/Ubuntu2604-Readme.md, read 2026-12-03 from raw.githubusercontent.com). The git commands it runs are the **Git** table's. The R tests run them on the same image in `ci`, so a git change that breaks the program fails `ci` first. | $0 |
| `gopkg.in/yaml.v3` | v3.0.1, already a dependency (go.mod:19), for R15, R25 and R27 | $0 |
| `GITHUB_TOKEN` | Minted per job by GitHub, so there is no secret to hold or rotate (gh-docs:actions/concepts/security/github_token) | $0 |
| The sessions' GitHub credential | A GitHub App user access token held through the claude.ai GitHub connection, outside this design: `gh api -i user` shows an `X-Oauth-Client-Id` and empty `X-Oauth-Scopes`, and `gh api rate_limit` gives `core.limit` 15000 (2026-12-03). Its holder and rotation are that connection's. Its requests are attributed to `aghchan`, and it can reach only what both the App and the user may (gh-docs:apps/creating-github-apps/authenticating-with-a-github-app/authenticating-with-a-github-app-on-behalf-of-a-user lines 20 and 32-35), so the user's `admin` does not show that it holds `actions: write`. L3, the first dispatch and a gate, shows it first: a missing permission stops §1 before any tag. | $0 |
| GitHub REST API | The program: GET `actions/workflows/ci.yml/runs`, within `GITHUB_TOKEN`'s 1,000 requests per hour per repository. Sessions: GET `actions/workflows/release.yml/runs?per_page=10`, POST `actions/workflows/release.yml/dispatches`, GET `actions/runs/<id>`, `actions/runs/<id>/jobs` and `check-runs/<job id>/annotations`, within the per-user limit of the sessions' credential. Call counts and the limit are in "Scaling". | $0 |
| The session's GitHub proxy | It allows some Actions paths and refuses others: `actions/permissions` answered 403, "not permitted through this proxy" (2026-12-03). Its allow-list is held by the claude.ai session environment, outside this repo. The dispatch path and the runs, jobs and annotations reads got through ("Why"). If a path is refused later, CLAUDE.md "Releases" has the fallback. | $0 |
| Repository settings | Actions is enabled (`ci` push run 47054290662, 2026-12-03). The workflow token can get `contents: write`: trail-names asks for it (basetobase-trail-names.yml:17-19), and its bot pushed branch `basetobase/trail-names` (PR #15, head 367e260 by `github-actions[bot]`, 2026-11-30). No ruleset exists (`gh api repos/aghchan/simplegoapp/rulesets` → `[]`, 2026-12-03). The fork pull request approval setting cannot be read here (`actions/permissions` and `actions/permissions/fork-pr-contributor-approval` → 403, 2026-12-03); nothing here depends on it ("Security"), and its recommended value is an owner question ("Decisions"). | $0 |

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
    `aghchan`, and none of the three is empty. GitHub sets all three; a
    dispatcher cannot.
  - The owner passes. So do Claude sessions, whose token acts for the
    owner: `gh api user` gives login `aghchan`, type `User`, with
    repository permission `admin` (2026-12-03), and an App user token's
    requests are attributed to its user ("Infrastructure and
    dependencies"). Three earlier `workflow_dispatch` runs list `aghchan`
    as both actor and triggering actor (runs 39920710611, 41514658416 and
    41521345199). L1 checks that a session's dispatch reads the same.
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
  create one (Callers), so it can only pick refs a writer pushed. A
  writer's branch can carry any workflow that requests `contents: write`,
  because permissions are taken from the workflow file
  (gh-docs:actions/reference/workflows-and-actions/workflow-syntax#permissions).
  That is power a writer already has. The checks guard against mistakes,
  not against a hostile writer.
- **Token.** `GITHUB_TOKEN` has only **release.yml**'s `permissions`: the
  first pushes the tag and the second reads `ci`'s runs. Every other
  permission is `none`, because unspecified permissions are set to none
  (gh-docs:actions/reference/workflows-and-actions/workflow-syntax#permissions).
  No secret is added.
- **Go cache.** main's Actions cache scope is written by runs of pull
  request code, so the release job restores nothing from it.
  - The path: `basetobase-agent` runs are `workflow_dispatch` on main
    (basetobase/dispatch/src/run/do.ts:482 passes the default branch; run
    47064625055 reads `head_branch` main) and run a pull request's code
    before it merges (basetobase-agent.yml:58-63 checks out the head SHA;
    :64, "The agent runs pull request code; a cache it saved would be
    restored by trusted builds"). A `workflow_dispatch` run may create
    caches in the default branch's scope
    (gh-docs:actions/reference/workflows-and-actions/dependency-caching
    lines 268-275), and with `cache-mode` omitted a trusted trigger gets
    write access (same page, line 306). The agent's `cache: false` (:68)
    stops only setup-go's own save. Cache contents are not signed or
    verified, and an extracted cache may change files a run later executes
    (same page, line 345). A poisoned Go cache would run its code with this
    job's `contents: write` token, past every check.
  - The guard: setup-go's `cache: false` skips its restore, and the
    workflow's `cache-mode: none` gives the job's token no restore and no
    save, enforced with scoped cache tokens (same page, lines 287-298, and
    the same directory's workflow-syntax lines 421-432).
    `cache-mode` is documented for github.com (github/docs
    data/features/actions-cache-mode.yml lines 4-6, `fpt: '*'`). R15
    asserts both, and internal/release/CLAUDE.md forbids turning the cache
    on.
- **Inputs at the edge.**
  - Inputs reach the program through `env`, so no input is spliced into
    shell, and **Git** runs git with an argument array.
  - `version` and `commit` are bounded by their shapes and `ParseUint`
    (steps 3–4), and `dry_run` is a boolean.
  - A refusal for a bad shape names the input but never its value. Every
    other value in an annotation, `GITHUB_REF` included, goes through
    `escape` (**release program** Is), so none can end the line or start a
    workflow command (R5).
  - There is no step summary, so no value reaches a Markdown surface. The
    commit subject goes only into the tag message.
- **Concurrency group.** The group `release` spans the repository, so any
  workflow can join it ("Scaling"), a fork pull request's included.
  - GitHub's setting "Approval for running fork pull request workflows from
    contributors" (Settings → Actions → General) decides which fork pull
    requests run without approval. Its options are "Require approval for
    first-time contributors who are new to GitHub", "Require approval for
    first-time contributors" and "Require approval for all external
    contributors"; by default first-time contributors need approval
    (gh-docs:repositories/managing-your-repositorys-settings-and-features/enabling-features-for-your-repository/managing-github-actions-settings-for-a-repository
    lines 61-70; github/docs
    data/reusables/actions/workflows-from-public-fork-setting.md lines 1-7
    and data/reusables/actions/workflow-run-approve-public-fork.md line 8).
    The recommended value is "Require approval for all external
    contributors", an optional owner question ("Decisions");
    basetobase/CLAUDE.md:63 already asks for approval.
  - The design's safety does not depend on it. A fork workflow in group
    `release` can at most cancel a run, and a cancel never leaves a wrong
    tag: before step 16 there is no tag, and after it the tag passed every
    check, which CLAUDE.md "Releases"'s no-outcome rule finds.
  - Anyone with `actions: write`, the App included, can also cancel a run
    (`POST .../actions/runs/{run_id}/cancel`, `actions` write, same
    permissions file), with the same result ("Failure and rollback").
- **Personal data.** Everything in the tag message (step 15) is already
  public on this public repository. No token is printed: the program sends
  `GITHUB_TOKEN` only in its request's `Authorization` header.
- **Rate limit.** None of ours. Dispatch needs write access, and GitHub's
  API limits apply.

## Failure and rollback

- **The dispatch is refused** by GitHub or a session's proxy: no run, no
  tag. The proxy let a dispatch through on 2026-12-03 ("Why"). For a later
  release, CLAUDE.md "Releases" gives the owner's click as the fallback.
  For L3, L1 and L2, a refusal reopens this design ("How we'll know it
  works", Live checks).
- **GitHub's API or `ci`'s state** is unreadable: step 13 fails, "could not
  read ci's runs", and tags nothing (fails closed).
- **A call stalls**: its deadline ends it (**release program** Bounds), and
  its step's failure line says what origin holds. Step 17 still runs (R26).
- **The push fails** (network, permission, tag already there): step 17
  reads origin and reports what it holds. A ref update on origin is all or
  nothing, and the runner's local tag goes with the runner.
- **The push lands but reports an error**, for example when the connection
  drops after origin updated the ref: step 17 finds this run's tag at the
  commit and reports the release, noting the error (R20).
- **Origin's tag is not this run's**: another writer's tag won the race,
  elsewhere or at the same commit (R19), or a hook moved it (R17). The run
  fails naming what origin holds, and origin keeps the other tag. The
  caller reports it, and the owner decides.
- **Step 17 cannot read origin** (R21): the run fails with "could not
  verify", and the caller runs the command it names.
- **A run ends with no outcome line**: a cancel (a writer, the App or a
  fork's workflow; see "Security"), the job's 5-minute timeout (GitHub
  cancels the job, gh-docs:actions/reference/workflows-and-actions/workflow-syntax
  lines 1240-1242), or a lost runner. A pending run that is cancelled never
  started. If the end came after step 16, the tag is on origin. CLAUDE.md
  "Releases"'s no-outcome rule reads `ls-remote` before dispatching again,
  and a second dispatch would be refused by step 9, which names the tag's
  commit.
- **A wrong tag.** A version is an immutable snapshot, and retracted
  versions stay on module proxies (https://go.dev/ref/mod#versions and
  #go-mod-file-retract, read 2026-12-03 from golang/website
  `_content/ref/mod.md`). That proxy.golang.org keeps every fetched version
  is the owner's premise; proxy.golang.org is unreachable here. So prevention
  is the checks (steps 1–13), the `dry_run` default, and an explicit SHA.
  The cure is the next patch with a `retract` directive. The workflow has
  no path that moves or deletes a tag.
- **recruiter's `go get` fails after L2's tag**: "If L2 fails" gives the
  retry and the forward fix.
- **A bad release of the workflow.** Revert §1. Tags already made stay
  valid, and the owner's hand flow still works.

## How we'll know it works

**Committed tests**: R1–R27 in `internal/release/*_test.go`, run by `ci`
(ci.yml:21). None skips in `ci` (**release tests** Fails). The fixture and
its variants are **release tests**' Inputs.

Every test that does not end in a dry run or a release asserts:
- the exit code;
- the exact annotation line;
- origin's tags (`git ls-remote --tags`).

The tests:
- **R1.** `v0.4.0` at C with `DRY_RUN=true` and a successful run → exit 0,
  the dry-run line with C's full SHA, and no `v0.4.0` on origin. The
  server's log shows one request, the one **RunsReader** defines for C and
  the test's `GITHUB_REPOSITORY`, with `Authorization: Bearer <test token>`.
- **R2.** The same with `DRY_RUN=false` → exit 0 and the release line.
  Origin's `v0.4.0` is a tag object (`git cat-file -t`) that peels to C.
  Its tagger is the identity of the **Git** table's Tag row, name and
  email, and its message is step 15's bytes, filled in for C and the test's
  variables, ending in one `\n`. Variants of C's subject, each in its own
  fixture:
  - empty → `(no subject)`;
  - 300 ASCII characters → its first 200;
  - one that starts with `#` and holds a backtick and a `|` → kept as
    written;
  - 250 two-byte runes (`é`) → its first 200 runes, valid UTF-8;
  - padded: two spaces, U+00A0, `fix: y`, U+00A0 (bytes
    `20 20 c2 a0 66 69 78 3a 20 79 c2 a0`) → the message's first line is
    `v0.4.0: fix: y` (bytes `76 30 2e 34 2e 30 3a 20 66 69 78 3a 20 79`);
  - invalid UTF-8: `bad`, the raw byte 0xFF, `subject` (bytes
    `62 61 64 ff 73 75 62 6a 65 63 74`) → the first line is `v0.4.0: bad`,
    U+FFFD, `subject` (bytes
    `76 30 2e 34 2e 30 3a 20 62 61 64 ef bf bd 73 75 62 6a 65 63 74`).

  `git log -1 --format=%s` keeps the padding's leading spaces and U+00A0
  and the 0xFF byte, so the program's trim and `strings.ToValidUTF8` do the
  work. `git commit` and `git commit-tree` turn a raw 0xFF into U+00FF, so
  the fixture builds the invalid commit with `git hash-object -t commit -w`
  (git 2.43.0, run locally 2026-12-03).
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
- **R6.** "<sha> is not a commit in this repository" for an unknown SHA
  (`cat-file` exit 128, the real git), v0.3.1's tag-object SHA, C's tree
  SHA and a blob SHA.
- **R7.** S → "commit <S> is not on main's history".
- **R8.** `v0.3.1` at C → "v0.3.1 already exists at <A>".
- **R9.** `v0.3.2` at A → "commit <A> already carries v0.3.1". In the
  variant with `v0.9.0` and `v0.10.0` on B, `v0.10.1` at B → "commit <B>
  already carries v0.10.0", the higher by number. In the variant with
  `v0.4.0-rc.1`, `v1.0.0-beta`, `v0.3` and `v2.0.0` on C, `v0.4.0` at C
  passes to the dry-run line.
- **R10.** Successor, at C unless named:
  - accepted as dry runs: `v0.3.2`, `v0.4.0`, `v1.0.0`;
  - refused, "<version> does not follow v0.3.1; the next version is
    v0.3.2, v0.4.0 or v1.0.0": `v0.5.0`, `v0.2.9`, `v0.40.0`, `v0.4.1`,
    `v0.3.3`, `v1.0.1`, `v1.1.0`;
  - with no tags, `v0.1.0` is accepted;
  - with `v0.9.0` and `v0.10.0`, `v0.10.1` is accepted and `v0.9.1` is
    refused as not following v0.10.0;
  - with `v0.4.0-rc.1`, `v1.0.0-beta`, `v0.3` and `v2.0.0`, the latest is
    still v0.3.1;
  - with a lightweight `v0.3.2` on B, `v0.3.3` is accepted;
  - with `v1.2.3`, `v1.4.0` is refused, "the next version is v1.2.4 or
    v1.3.0";
  - with `v0.3.18446744073709551615`, `v0.4.0` is accepted and `v0.5.0` is
    refused, "v0.5.0 does not follow v0.3.18446744073709551615; the next
    version is v0.4.0 or v1.0.0";
  - two rows call the successor list itself: after
    `v1.18446744073709551615.0` it is `v1.18446744073709551615.1`, one
    item; after `v1.18446744073709551615.18446744073709551615` the message
    ends "no next version exists after
    v1.18446744073709551615.18446744073709551615".
- **R11.** A fixture with `v0.3.1` on B, and `v0.4.0` at A → "commit <A>
  is not newer than v0.3.1 (<B>)".
- **R12.** `ci`. Each is refused with its message:
  - no runs;
  - newest run `in_progress`;
  - newest run `completed`/`failure`, naming its `html_url`;
  - an older success and a newer failure (the newest wins);
  - newest run `completed` with a null conclusion;
  - `total_count` 101.

  Each of these fails with "could not read ci's runs for <C>; origin
  unchanged": the server closing the connection after it logs the request,
  a 500, a body that is not JSON, `{"message":"Not Found"}`,
  `"workflow_runs": null`, and a body of 4 MiB and one byte.

  On every row of both lists the server's log shows exactly one request, so
  nothing is retried.
- **R13.** Origin with a `pre-receive` hook that rejects every tag →
  "push of v0.4.0 failed; origin has no v0.4.0", and no tag on origin.
- **R14.** `DRY_RUN` set to `true`, `""`, `False`, `0` or `no` → the
  dry-run line and no tag. Only `false` tags (R2).
- **R15.** `.github/workflows/release.yml`, parsed with yaml.v3:
  - `on` holds only `workflow_dispatch`;
  - its inputs are `version`, `commit` and `dry_run`, with the types and
    `required` flags of **release.yml**, and `dry_run` defaults to `true`;
  - `permissions` is exactly `contents: write` and `actions: read`;
  - `cache-mode` is `none`;
  - the `concurrency` group is `release`;
  - checkout has `fetch-depth: 0`;
  - setup-go has `cache: false`;
  - the run step is `go run ./internal/release`, and no `run:` holds `${{`;
  - its `env` maps `VERSION`, `COMMIT` and `DRY_RUN` from the inputs and
    `GITHUB_TOKEN` from `github.token`;
  - every `uses:` is pinned to a 40-hex SHA.

  It asserts no description strings.
- **R16.** Origin's URL set to a path that does not exist, after the clone
  → "could not fetch main and tags from origin; origin unchanged", and no
  request in the server's log. A **Git** wrapper counts exactly one `Fetch`
  call, so the fetch is not retried.
- **R17.** Origin with a `post-receive` hook that runs
  `git update-ref refs/tags/v0.4.0 <B>`, and `v0.4.0` at C with
  `DRY_RUN=false` → "origin's v0.4.0 points at <B>, not <C>". Origin keeps
  a lightweight `v0.4.0` at B, so `RemoteTag`'s lightweight path is the
  one tested.
- **R18.** Caller and runner environment, with no request in the server's
  log. "release runs only for the repository owner" when:
  - `GITHUB_ACTOR` and `GITHUB_TRIGGERING_ACTOR` are `base-to-base[bot]`;
  - only the triggering actor is `base-to-base[bot]` (an App's re-run);
  - both are `github-actions[bot]` (a workflow token's dispatch);
  - all three actor variables are unset;
  - the owner is empty and both actors are set;
  - `GITHUB_ACTOR` is unset;
  - `GITHUB_TRIGGERING_ACTOR` is unset.

  One table row per runner variable, `GITHUB_REPOSITORY`, `GITHUB_TOKEN`,
  `GITHUB_API_URL`, `GITHUB_SERVER_URL` and `GITHUB_RUN_ID`, unset → "runner
  variable <NAME> is empty; release.yml or the runner sets it; origin
  unchanged".
- **R19.** Force regression. While answering step 13's request, the server
  creates an annotated `v0.4.0` at B in origin. `v0.4.0` at C with
  `DRY_RUN=false` → "origin's v0.4.0 points at <B>, not <C>", and origin
  keeps B. Variant: the rival is an annotated `v0.4.0` at C itself →
  "origin's v0.4.0 points at <C> but is not this run's tag; origin keeps
  it", exit 1, and origin keeps the rival's tag object. Both fail the
  moment `--force` is added to the push.
- **R20.** A **Git** wrapper whose `Push` pushes, then returns an error →
  exit 0 and the release line with "push reported an error, but origin has
  v0.4.0 at <C>". Origin has `v0.4.0` at C.
- **R21.** A wrapper whose `RemoteTag` fails after the push → "could not
  verify origin's v0.4.0; check …". Origin has `v0.4.0` at C.
- **R22.** A wrapper whose `Tag` fails → "git failed at tag; origin
  unchanged; see the log", and no tag on origin.
- **R23.** CLAUDE.md's "Releases" section, parsed with no network: every
  `inputs[<name>]` in its commands is an input of release.yml; the dry-run
  command (step 2) has no `inputs[dry_run]`; the release command (step 4)
  adds exactly `inputs[dry_run]=false`.
- **R24.** Git failing at a step. One table-driven test, one row per git
  call with no test of its own: a **Git** wrapper returns an error that the
  **Git** table gives no meaning, from that call. Rows 7 `ObjectType`, 8
  `IsAncestor`, 9 `TagCommit`, 10 `TagsAt`, 11 `Tags` and 12 `IsAncestor`
  → "git failed at <step>; origin unchanged; see the log", with the step's
  lower-case name (`known commit`, `on main`, `new version`,
  `untagged commit`, `successor`, `newer commit`). Rows 15 `Subject` and 15
  `TagObject`, with `DRY_RUN=false` → "git failed at tag; origin
  unchanged; see the log". Each leaves no tag on origin. Row 16 wraps
  `Push` the same way: its error goes to step 17, so the row asserts "push
  of v0.4.0 failed; origin has no v0.4.0" (R22 does `Tag`).
- **R25.** The program as a process. The test builds it with
  `go build -o <tmp>/release ./internal/release` from the module root and
  runs it in the clone. Its environment holds the names of release.yml's
  `env` block, parsed as R15 parses it, each with the test's value for its
  expression, plus the runner's variables and `TestMain`'s git isolation.
  Cases: `v0.6.0` at C → exit 1, with the refusal line as the last line of
  stdout, the stream the runner reads workflow commands from (**release
  program** Is); `v0.4.0` at C as a dry run → exit 0 and the dry-run line;
  `v0.4.0` at C with `DRY_RUN=false`, in its own fixture → exit 0, the
  release line, and `v0.4.0` on origin.
- **R26.** Deadlines, each row with a short deadline or timeout and exit 1:
  - a `Fetch` wrapper that blocks until its context ends, under a short
    `run` deadline → "could not fetch main and tags from origin; origin
    unchanged";
  - a server that never answers, with a client of short timeout → "could
    not read ci's runs for <C>; origin unchanged";
  - with `DRY_RUN=false`, a `Push` wrapper that blocks past `run`'s
    deadline without pushing → step 17 still runs on its own context and
    gives "push of v0.4.0 failed; origin has no v0.4.0".
- **R27.** `.github/workflows/ci.yml`, parsed with yaml.v3: the file
  exists, its `name` is `ci`, and `on.push.branches` holds `main`, the
  workflow and event step 13's request names (**RunsReader**).

**Live checks**, after §1 merges, because the workflow must be on main to
be dispatched. They run in the order L3, L1, L4, L2. L3 and L1 are gates:
either failing stops the session before L2, §1 is not done, and the design
reopens. L4 runs before L2 because its dry runs need `v0.4.0` absent; it is
evidence only, and the session goes on to L2 whatever it shows. §1 is done
when L2 passes (Success, in "Why").
- **L3.** The first dispatch, through CLAUDE.md "Releases" steps 0–3: a dry
  run of `v0.6.0` at b3b4b7abc2dd5490598676573e04ce6ea8958859 is refused
  with "v0.6.0 does not follow v0.3.1; the next version is v0.3.2, v0.4.0
  or v1.0.0", and the run fails. This shows that the sessions' credential
  can dispatch, that GitHub accepts release.yml, `cache-mode` included, and
  that a refusal surfaces through REST.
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
- The bot's push is refused: the run reads `release failed` (step 17), and
  the owner decides.
- The tag exists and recruiter's `go get …@v0.4.0` fails: retry every 5
  minutes for 30 minutes (module proxy lag). If it still fails and the
  cause is in the tagged commit, §1's Success is unmet: the fix ships
  forward as v0.4.1 through the workflow, with `retract v0.4.0` in go.mod,
  and the design reopens.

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
   `POST git/refs`: the first makes a tag object and does not create the
   ref, the second makes the ref (operations `git/create-tag` and
   `git/create-ref` in
   https://raw.githubusercontent.com/github/rest-api-description/main/descriptions/api.github.com/api.github.com.json,
   and https://raw.githubusercontent.com/github/docs/main/content/rest/git/tags.md
   and refs.md, line 19 of each, read 2026-12-03). No new file. But every session repeats the checks by
   hand, nothing is tested, and whether the proxy allows those writes is
   unverified. A GET of `git/refs/tags/v0.3.1` worked on 2026-12-03.
3. **Tag on every push to main**, taking the version from a file. 9 of
   main's last 12 first-parent commits touch only
   `docs/superpowers/specs/` (`git diff-tree`, 2026-12-03). Every merge
   would need a skip rule, and the version bump would move into each PR.
4. **release-please or goreleaser.** release-please keeps a Release PR and
   a changelog, then tags and makes a GitHub Release
   (https://raw.githubusercontent.com/googleapis/release-please/main/README.md
   lines 8-13 and 29-33). A module consumer takes a tag and needs neither.
   Each has a third-party action that holds `contents: write`:
   release-please-action's example asks for it with `issues: write` and
   `pull-requests: write`
   (https://raw.githubusercontent.com/googleapis/release-please-action/main/README.md
   lines 17-20), and goreleaser-action's asks for `contents: write`
   (https://raw.githubusercontent.com/goreleaser/goreleaser-action/master/README.md
   lines 50-51). All read 2026-12-03.

## Delivery

- **§1 Release workflow** (this repo, one PR): `release.yml`, the
  `internal/release` program and its tests, `internal/release/CLAUDE.md`,
  `CLAUDE.md` "Releases" and the BEST_PRACTICES.md §1 line. Tests R1–R27.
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
- Versions are parsed and compared with the standard library
  **(designer's call)**. Why: the successors need the numbers (patch + 1),
  so parsing is required anyway, and comparing parsed triples is a few
  lines; the standard library alone keeps third-party code out of a job
  that holds `contents: write`. Over: golang.org/x/mod/semver (go.mod:122,
  indirect today), which compares digit strings of any length (`compareInt`,
  semver.go:322-337), also accepts `vMAJOR` and `vMAJOR.MINOR` (:20-22) and
  prerelease and build suffixes (:9-17), and has no successor function, so
  the parse is still needed (https://raw.githubusercontent.com/golang/mod/v0.37.0/semver/semver.go,
  the version in go.mod:122, read 2026-12-03). Accepts: the overflow rows the parse needs (R3,
  R10).
- The program lives in `internal/release` **(designer's call)**. Why: it is
  this repo's own tooling, not part of the framework's API. `go test ./...`
  skips directories starting with "." (`go help packages`, go 1.25.0), so
  code under `.github/` would go untested, and plugins/standard sets the
  precedent of a tested tooling package (plugins/CLAUDE.md:13). Over:
  `cmd/release`, which would read as a binary shipped to consumers; `pkg/`,
  which holds reusable services (BEST_PRACTICES.md:37-38) and would wrap
  one GET in the Service pattern; and inline `run:` in the YAML, testable
  only by a live dispatch. Accepts: a new top-level directory with its own
  §1 bullet (**BEST_PRACTICES.md §1**).
- Step 1 lets only the repository owner release **(designer's call)**.
  Why: the Dispatch App can dispatch but cannot write contents
  ("Security", Callers), so without the check release.yml would give it
  tag power its access does not.
  Over: naming the App as a release caller and having the owner accept it,
  which keeps the App able to release but makes its Worker key a release
  credential. Accepts: no other writer can release; adding one means
  editing step 1.
- Step 3 refuses a major above 1 **(designer's call)**. Why: go.mod:1 has
  no `/v2`, so a v2 tag is not a usable version of this module, and a
  pushed tag is permanent ("Failure and rollback"). Over: allowing v2 with
  a module-path change, which no consumer asks for. Accepts: a v2 needs a
  change to step 3 and go.mod.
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
- The check-then-write window is accepted **(designer's call)**. Why: the
  window from step 6's fetch to step 16's push is seconds long, and the
  only other tag writer is the owner's hand flow; the anti-goal covers what
  the workflow writes. Over: running `Fetch` and steps 9–12 again just
  before step 15, which narrows the window but never closes it. Accepts: a
  tag hand-pushed in that window can leave tags out of order; the
  tag-ruleset owner question does not change that.
- The `ci` check is the newest `ci` push run on the commit, and the program
  refuses rather than waits **(designer's call)**. Why: other workflows'
  dispatched runs attach to main's head. b3b4b7a carries four failed
  `basetobase-agent` runs while its `ci` run succeeded (REST, 2026-12-03),
  so "every check green" would refuse every release. A waiting job would
  hold the group. Over: polling `ci` inside the job, which saves a
  re-dispatch right after a merge but blocks other releases for `ci`'s
  length. Accepts: a commit with no `ci` run (Base to Base files only,
  ci.yml:5) cannot be tagged, and the caller re-dispatches after `ci` ends.
- Step 13 refuses above 100 runs **(designer's call)**. Why: a commit has
  one push run per push of it as main's head (**release program** Bounds),
  so a count above 100 means that assumption broke. Over: paging with
  `page=2`, which handles any count but adds a loop for a case that should
  not occur. Accepts: such a commit cannot be released until the owner
  looks.
- Nothing is retried **(designer's call)**. Why: a failed fetch or REST
  read ends the run with a line saying origin is unchanged, and a dispatch
  is cheap to repeat; a retry loop adds timing paths the deadlines must
  then cover. Over: a bounded retry of the fetch and the REST read, which
  rides out a blip. Accepts: a release fails on a network blip, and the
  caller dispatches again.
- `timeout-minutes: 5`, with the program's `runDeadline` inside it
  **(designer's call)**. Why: the measured parts of a run are about 46 s
  ("Scaling", Cost), and a deadline under the job's cap ends a stalled call
  with a `release failed` line instead of a silent kill. Over: GitHub's
  default of 360 minutes (gh-docs:actions/reference/workflows-and-actions/workflow-syntax
  line 1242), which lets a hung call hold the group for hours. Accepts: a
  run that stalls through the whole deadline can still meet the job's
  timeout ("Failure and rollback").
- The tag is annotated, with the identity and message of step 15
  **(designer's call)**. Why: it records which run made the release and for
  whom, as v0.3.0 and v0.3.1 carry a message. Over: lightweight like
  v0.1.0–v0.2.7, one command fewer but with no record. Accepts: the tagger
  is the Actions bot, not the owner.
- Step 17 reads origin after either push result **(designer's call)**. Why:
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
- The release job uses no Actions cache **(designer's call)**. Why: main's
  cache scope is written by agent runs that execute pull request code
  ("Security", Go cache), and this job holds `contents: write`. Over:
  trusting main's cache and setting agent jobs to `cache-mode: read`, which
  keeps a warm build but edits workflows outside this design and still
  trusts every other writer of main's cache. Accepts: a cold build, about
  12.5 s a run ("Scaling", Cost).
- Both actions are pinned by full commit SHA, with the version in a comment
  **(designer's call)**. Why: the job holds `contents: write` and writes
  permanent refs, and a moved major tag would run new code with that power.
  Over: `@v6` like every other workflow here (ci.yml:12-13), which follows
  fixes by itself but trusts whatever v6 points at. Accepts: bumps by hand,
  with no Dependabot, and two pinning styles in the repo.
- R15 asserts only the workflow's risky properties **(designer's call)**.
  Why: a test that copies the whole file fails on harmless edits
  (descriptions, the run name) and must change in step with it. Over:
  pinning the whole file, which also catches an input rename; R23 catches
  a rename where it breaks callers, in CLAUDE.md's commands. Accepts: a
  description or timeout change passes with no test noticing;
  internal/release/CLAUDE.md ties the timeout to the deadlines.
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
- `cancel-in-progress: false` **(designer's call)**. Why: cancelling a
  running release can stop it between push and verify, leaving a tag with
  no outcome line. Over: cancelling the running release for the newest
  dispatch, which hands the newest caller the group at once. Accepts: a
  newer dispatch waits as pending ("Scaling", Concurrency).
- The program stops at the first refusal or failure **(designer's call)**.
  Why: later checks depend on earlier ones (no ancestry check for an
  unknown commit), and one message per run is what the tests pin. Over:
  reporting every failure at once, which saves a round trip but needs a
  rule for dependent checks. Accepts: two faults take two dispatches.
- The procedure lives in `CLAUDE.md` "Releases" **(designer's call)**. Why:
  every session in this repo reads CLAUDE.md, while BEST_PRACTICES.md is
  app conventions (its §1–§9). Over: a BEST_PRACTICES §10, which is read on
  demand. Accepts: CLAUDE.md grows by about 35 lines.
- recruiter's change is its own part, §2, in recruiter **(designer's
  call)**. Why: it lives in another repository and points at §1's text.
  Over: leaving recruiter's step 2 as is, which keeps sending sessions to a
  tag push they cannot make. Accepts: one commit in a second repository.

**Owner questions**
- Tag ruleset on `refs/tags/v*` restricting updates and deletions, creation
  open, so the workflow is unaffected (proposal: yes; a session can create
  it through `POST repos/aghchan/simplegoapp/rulesets` once the owner
  agrees).
- Set fork PR workflow approval to require approval for all external
  contributors (recommended; nothing here depends on it).

## Left to the builder

- The wording of the `ok:` progress lines, which name checks only.
- The file split inside `internal/release` and its helpers' names, as long
  as `main.go`, `readInputs`, `run`, **Git** and **RunsReader** keep their
  roles and the constructors keep their parameters.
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
- GOAL-7 Goal 6 fails as written: cancelled or timed-out runs end with no outcome; R21, R22, R24 do not state origin: revised Goals, non-goals, anti-goals
- GOAL-8 Success is 'L2 passing', yet goals 3 and 4 need L1 and L3; a failed L3 or L1 has no stated effect on §1 or on L2: revised Why
- BLD-4 readInputs has no stated behaviour for unset or empty variables, and step 1 passes when both sides are empty: revised Fit with existing features
- BLD-5 ObjectType's exit-code meaning contradicts the Git table's general rule and R24 row 6; Git methods carry no ctx: revised Fit with existing features
- BLD-6 Two refusal messages have an open term: the tag named at step 9 and the version list at step 10: revised Fit with existing features
- BLD-7 The tag message's exact bytes are open: trailing newline, and the 200-character cut by runes or bytes: revised Fit with existing features
- BLD-8 Choices made in the program are not listed in Decisions: no retries, refuse above 100 runs, the 5-minute cap: revised Decisions
- QLT-3 Plan-file rule is asserted without a repo basis, and deploy-readiness Task 6 step 3 is still a live instruction: revised Fit with existing features
- QLT-5 Version parsing, comparison and successor logic are hand-rolled although golang.org/x/mod/semver is already in the module graph: revised Decisions
- QLT-6 Real Git and RunsReader have no named constructor or working directory, and the Service pattern and composition-root rule are not scoped for the new main: revised Fit with existing features
- QLT-7 internal/ placement is justified by an import rule that cannot apply to a main package; cmd/ and pkg/ are not weighed: revised Decisions
- QLT-8 Step 12 hard-codes ci.yml's filename and push trigger, and no test or CLAUDE.md line pins that coupling: revised How we'll know it works
- QLT-9 internal/release/CLAUDE.md omits the invariants the design calls load-bearing, so it does not give the context to extend the package: revised Fit with existing features
- SCL-5 The 5,000-an-hour budget is per user; the call math counts one session, not the sessions that share it: revised Scaling
- SCL-6 The check-then-write guard covers only the same tag name; a tag pushed by another writer between step 5 and step 15 breaks 'next version' and 'newer commit': revised Scaling
- SCL-7 Hot path cost inside the run omits step 16's origin read and any response size bound: revised Scaling
- SCL-8 No per-call deadline: a hung git or HTTP call runs until the 5-minute job kill, which gives no outcome line: revised Fit with existing features
- SCL-9 A fresh fixture per test and table row adds an unstated amount to ci's 76 to 101 s test step on every push and PR: revised Fit with existing features
- INF-3 Fork-PR approval is a listed dependency with no setting name, required value or read-back: revised Security
- INF-7 The sessions' GitHub credential has no named source, holder, scope or rotation, and the 5,000/hour figure does not match what a session sees: revised Infrastructure and dependencies
- INF-8 The polling budget is counted for one session; the REST limit is per user and shared by every session: revised Scaling
- INF-9 setup-go's cache is on, but its storage limit and the repository's current usage are unstated: revised Fit with existing features
- SEC-7 release.yml restores main's Go cache in its contents: write job, and agent jobs that run PR code can write that cache: revised Security
- FUN-10 `main`, `readInputs` on the real environment, stdout printing and the exit code are covered by no committed test: revised How we'll know it works
- FUN-11 R18 never tests empty or unset actor variables, and an equality check passes when all three are empty: revised How we'll know it works
- FUN-12 R10 does not pin what "next minor" and "next major" mean, and R3 skips the uint64 boundary that Bounds claims is safe: revised How we'll know it works
- FUN-13 The fixture's git identity and git configuration are not named, so the tests depend on the machine they run on: revised Fit with existing features
- FUN-14 A hung git or REST call ends the run with no outcome line, against goal 6, and no test covers it: revised Failure and rollback
- FUN-15 Step 16's lightweight-tag path and a rival tag at the same commit are untested; R17 and R19 do not say how the rival tag is made: revised How we'll know it works
- FUN-16 Goal 6 requires a `release failed` outcome to say what origin holds, but the git-error messages say nothing about origin, and R22 and R24 assert only the test's view of origin: revised Fit with existing features
- FUN-17 Step 14 calls `Subject` and `Tag`, but only `Tag` failing is tested; the 200-character cut is untested for multi-byte text; ObjectType swallows real git errors: revised Fit with existing features
- FUN-18 L2 includes recruiter's `go get`, but what happens when the tag exists and `go get` fails is not stated: revised How we'll know it works

Round 3:
Pre-check: 13 found, 13 fixed
